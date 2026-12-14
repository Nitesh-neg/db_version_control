package schema

import (
	"errors"
	"fmt"
	"slices"
)

// ErrDuplicateColumn is returned when a column name already exists in a table.
var ErrDuplicateColumn = errors.New("duplicate column")

// Table is a table: its name and its columns, keyed by column name.
// The map is the single source of truth; use ColumnNames for a
// deterministic order.
type Table struct {
	Name    string
	Columns map[string]Column
}

// NewTable returns an empty table with its column map initialized.
func NewTable(name string) Table {
	return Table{Name: name, Columns: make(map[string]Column)}
}

// AddColumn normalizes rawType and adds the column. It fails if the name is
// empty, the name already exists, or the type is invalid or unsupported;
// on failure the table is unchanged.
func (t *Table) AddColumn(name, rawType string) error {
	if name == "" {
		return fmt.Errorf("table %q: column name must not be empty", t.Name)
	}
	if _, exists := t.Columns[name]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateColumn, ColumnID(t.Name, name))
	}
	typ, err := NormalizeType(rawType)
	if err != nil {
		return fmt.Errorf("column %q: %w", ColumnID(t.Name, name), err)
	}
	if t.Columns == nil {
		t.Columns = make(map[string]Column)
	}
	t.Columns[name] = Column{Name: name, Type: typ}
	return nil
}

// Column returns the named column and whether it exists.
func (t Table) Column(name string) (Column, bool) {
	c, ok := t.Columns[name]
	return c, ok
}

// ColumnNames returns the column names in sorted (alphabetical) order.
func (t Table) ColumnNames() []string {
	return sortedKeys(t.Columns)
}

// validate checks the invariants AddColumn maintains, for tables that were
// built by hand instead of through AddColumn.
func (t Table) validate() error {
	if t.Name == "" {
		return errors.New("table name must not be empty")
	}
	for key, c := range t.Columns {
		if key != c.Name {
			return fmt.Errorf("table %q: column stored under key %q has name %q", t.Name, key, c.Name)
		}
		canonical, err := NormalizeType(c.Type)
		if err != nil {
			return fmt.Errorf("column %q: %w", ColumnID(t.Name, key), err)
		}
		if canonical != c.Type {
			return fmt.Errorf("column %q: type %q is not canonical (want %q)", ColumnID(t.Name, key), c.Type, canonical)
		}
	}
	return nil
}

// sortedKeys returns a map's keys in sorted order; never nil.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
