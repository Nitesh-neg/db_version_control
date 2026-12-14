# Diffo — Design

Version control for PostgreSQL schemas. Each commit stores a structured snapshot of the schema; migration SQL is generated from the diff between two snapshots; branches merge three-way on the schema model, not on SQL text.

Written in Go. Postgres-backed store for production, in-memory store for tests. Exposed through a CLI, with an HTTP API on top.

## Core idea

- **Version the meaning:** the source of truth is the canonical schema model, not SQL text.
- **Generate the mechanism:** migrations (up and down) are derived from `diff(A, B)`.
- **Merge on meaning:** conflicts are about schema objects (tables, columns, indexes, enums), not lines.

## Architecture

```
          CLI (diffo ...)        HTTP API
                 \                 /
                  ▼               ▼
        ┌───────────────────────────────────┐
        │   Service layer (commit, branch,  │
        │   log, diff, merge use cases)     │
        └───────────────────────────────────┘
          │        │        │         │
          ▼        ▼        ▼         ▼
       Parser    Diff    Migration   Merge engine ──► Diff
     (DDL→model) engine  generator   (3-way)
          │        │        │         │
          └────────┴────┬───┴─────────┘
                        ▼
                  Schema model (canonical, pure data)
                        ▲
        ┌───────────────┴──────────────┐
        │  Store interface             │
        │  ├─ in-memory (tests)        │
        │  └─ Postgres (production)    │
        └──────────────────────────────┘
```

## Components

### 1. Schema model
The canonical in-memory schema: tables, columns (normalized types, e.g. `int4` → `integer`), constraints (PK, UNIQUE, FK, CHECK), indexes, enums. Pure data. Each object has a stable **identity key**:

| Object     | Identity key        |
|------------|---------------------|
| Table      | table name          |
| Column     | (table, column)     |
| Constraint | (table, constraint) |
| Index      | index name          |
| Enum       | enum name           |

Everything else depends on this model.

### 2. DDL parser + applier
`apply(snapshot A, ddl) → snapshot B`. Parses raw DDL with `pg_query_go` (Postgres's own parser, via libpg_query) into an AST, then interprets each statement against the model in-process. Unsupported statements fail with a clear error and are never silently ignored.

### 3. Diff engine
`diff(A, B) → []Change`. Typed, deterministic, ordered changes: `CreateTable`, `DropTable`, `AddColumn`, `DropColumn`, `AlterColumnType`, `AlterColumnNullability`, `AlterColumnDefault`, `AddConstraint`, `DropConstraint`, `CreateIndex`, `DropIndex`, `CreateEnum`, `AddEnumValue`, `DropEnum`, ...

### 4. Migration generator
`[]Change → SQL`. Up migration = `generate(diff(A, B))`; down migration = `generate(diff(B, A))`. Statements are ordered by dependency (e.g. create the enum before the column that uses it; drop FKs before the referenced table). A down migration cannot restore dropped data. It restores structure only.

### 5. Store
Interface with two implementations: in-memory (tests) and Postgres (production).

- **Commit:** `id`, `parent_ids` (1 normally, 2 for merges, 0 for root), `snapshot`, `up_sql`, `down_sql`, `message`, `author`, `created_at`. Immutable once written.
- **Branch:** `name → commit id`. Updated only by **compare-and-swap** (expected old tip → new tip), so concurrent commits to the same branch cannot silently overwrite each other; the loser gets a conflict error and retries.

### 6. History / DAG
- `log(commit)`: walk parent links.
- `mergeBase(a, b)`: lowest common ancestor in the commit DAG.

### 7. Merge engine
1. `base = mergeBase(ours, theirs)`
2. `dOurs = diff(base, ours)`, `dTheirs = diff(base, theirs)`
3. Changes touching the same identity key in incompatible ways are **conflicts**, for example:
   - same column, different types on each branch
   - same index name, different definitions (or different tables)
   - one branch drops a table, the other modifies it
4. Identical changes on both sides are not conflicts.
5. If there are no conflicts, apply both change sets to `base`, giving the merged snapshot. This creates a merge commit with two parents, and its migration is `diff(ours, merged)`.
6. If there are conflicts, return them as structured data and change nothing.

### 8. Service layer, CLI, HTTP API
The service layer holds the use cases and depends only on the Store interface and the pure components. The CLI and HTTP API are thin adapters over it.

## Core flows

**Commit**: load the snapshot at the branch tip → parse + apply the DDL → new snapshot → diff → generate up/down SQL → save the commit → CAS the branch ref.

**Diff any two commits**: `diff(snapshotA, snapshotB)`; no SQL text involved.

**Merge**: as in component 7.

## Decisions

| # | Decision | Choice | Why |
|---|----------|--------|-----|
| 1 | How DDL becomes a snapshot | Interpret the `pg_query_go` AST in-process | Fast, no database needed in tests, full control. Cost: only the DDL we implement is supported. Rejected: running the DDL on a scratch Postgres and introspecting the catalog (needs a live database for every commit and test). |
| 2 | Commit IDs | Content hash (SHA-256 over the canonical snapshot, parent ids, and metadata) | Deterministic and tamper-evident, like Git. Requires a canonical serialization of the snapshot. Rejected: random UUIDs. |
| 3 | Snapshot storage | Full snapshot per commit | Schemas are small; every commit is self-contained; reads are trivial. Rejected: deltas (save space but every read must reconstruct). |
| 4 | v1 object scope | Tables, columns, PK / UNIQUE / FK / CHECK constraints, indexes, enums; single namespace (`public`) | Covers the article's use cases. Views, functions, triggers, sequences beyond serial/identity, and multiple schemas are out of scope. |
| 5 | Renames | Treated as drop + add in v1 | A diff cannot tell a rename from drop+add without a hint. Known limitation; generated migrations for a rename would lose data. |
| 6 | Applying migrations to a target DB | Out of scope for v1. Diffo generates SQL only | Keeps the core focused on modeling, diffing, and merging. |
| 7 | Branch ref updates | Compare-and-swap | Prevents lost updates when two commits race on one branch. |
| 8 | Model collections | `map[string]Table` and `map[string]Column` keyed by name; sorted-name methods (`TableNames`, `ColumnNames`) for deterministic iteration | Lookup by identity key is O(1); sorting gives determinism for hashing and diff output. Consequence: column declaration order is not stored (see known limitations). |
| 9 | Column identity | `ColumnID(table, column)` = `"table.column"`; no stored IDs | Identity is derived from names, so the same column matches across snapshots. |
| 10 | Type normalization | Done in the model: `Table.AddColumn` stores only the output of `NormalizeType`, parsed with `pg_query_go` | Equivalent spellings (`INT4`, `INTEGER`) are equal values, so the diff never sees false changes. |
| 11 | Duplicate names | `AddTable` / `AddColumn` return `ErrDuplicateTable` / `ErrDuplicateColumn` and leave the model unchanged | Matches PostgreSQL, which rejects duplicate tables and columns. |

## Build order

1. Schema model
2. DDL parser + applier
3. Diff engine
4. Migration generator
5. In-memory store: commits and branches
6. CLI
7. Merge-base
8. Merge engine
9. Postgres store
10. HTTP API

Within each component: simplest working version → next capability → important edge cases → concurrency/failure → performance.

## Known limitations (v1)
- Renames show up as drop + add.
- Down migrations restore structure, not data.
- Only the DDL subset in decision 4 is supported; anything else is rejected with an error.
- Column declaration order is not stored (decision 8): generated `CREATE TABLE` statements will list columns alphabetically.
