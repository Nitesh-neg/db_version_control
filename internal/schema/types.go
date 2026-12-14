package schema

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	pg "github.com/pganalyze/pg_query_go/v6"
	"google.golang.org/protobuf/proto"
)

// Errors returned by NormalizeType. Use errors.Is to test for them.
var (
	// ErrInvalidType: the input is not a syntactically valid type declaration,
	// or its modifiers are out of range.
	ErrInvalidType = errors.New("invalid type declaration")
	// ErrUnsupportedType: a valid PostgreSQL type that Diffo does not support yet.
	ErrUnsupportedType = errors.New("unsupported type")
)

// modKind says which type modifiers (the "(...)" part) a type accepts.
type modKind int

const (
	modsNone    modKind = iota // integer, boolean, text, ...
	modsLength                 // varchar(n), char(n)
	modsNumeric                // numeric(p) or numeric(p,s)
)

// typeSpec is how one PostgreSQL internal type maps to Diffo's canonical form.
type typeSpec struct {
	canonical      string
	mods           modKind
	lengthRequired bool // modsLength only: a bare name without a length is rejected
}

// Limits enforced by PostgreSQL itself.
const (
	maxCharLength       = 10485760 // varchar / char
	maxNumericPrecision = 1000
)

// typeRegistry maps the type name that PostgreSQL's parser produces (its
// internal name, e.g. "int4" for INTEGER) to Diffo's canonical spelling.
// SQL-standard aliases (INT, DECIMAL, DOUBLE PRECISION, ...) never appear
// here: the parser has already translated them into these internal names.
var typeRegistry = map[string]typeSpec{
	"int2":    {canonical: "smallint"},
	"int4":    {canonical: "integer"},
	"int8":    {canonical: "bigint"},
	"bool":    {canonical: "boolean"},
	"text":    {canonical: "text"},
	"varchar": {canonical: "varchar", mods: modsLength},
	// CHAR / CHARACTER are parsed as bpchar, and the parser adds length 1
	// when none is given. A bare "bpchar" typed by name has no length and
	// means unlimited, which is a different type, so it is rejected.
	"bpchar":  {canonical: "char", mods: modsLength, lengthRequired: true},
	"numeric": {canonical: "numeric", mods: modsNumeric},
	"float4":  {canonical: "real"},
	"float8":  {canonical: "double precision"},
}

// NormalizeType returns Diffo's canonical spelling of a PostgreSQL column type
// declaration, e.g. "INT4" -> "integer", "DECIMAL(10,2)" -> "numeric(10,2)".
//
// The input is parsed by PostgreSQL's own parser (via pg_query_go), so case,
// whitespace and SQL-standard aliases are handled exactly as PostgreSQL does.
// Invalid declarations return ErrInvalidType; valid but unsupported types
// (including arrays) return ErrUnsupportedType.
func NormalizeType(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", fmt.Errorf("%w: empty input", ErrInvalidType)
	}

	tn, err := parseTypeName(input)
	if err != nil {
		return "", err
	}

	name, err := internalName(tn)
	if err != nil {
		return "", err
	}
	spec, ok := typeRegistry[name]
	if !ok {
		return "", fmt.Errorf("%w: %q", ErrUnsupportedType, input)
	}
	if len(tn.GetArrayBounds()) > 0 {
		return "", fmt.Errorf("%w: arrays are not supported: %q", ErrUnsupportedType, input)
	}

	mods, err := typmodInts(tn)
	if err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrInvalidType, input, err)
	}
	if err := checkMods(spec, mods); err != nil {
		return "", fmt.Errorf("%w: %q: %v", ErrInvalidType, input, err)
	}
	return format(spec, mods), nil
}

// The parser has no entry point for a bare type, so the input is parsed as
// the type of a column in a throwaway CREATE TABLE.
const (
	wrapperPrefix = "CREATE TABLE t (c "
	wrapperSuffix = ")"
)

// wrapperTemplate is the parse tree of the wrapper around a known-good type,
// with the type removed. Every input's tree must match it exactly (apart
// from the type), which rejects input that escapes the wrapper, such as
// "integer DEFAULT 1", "integer, d text" or "integer) INHERITS (x".
var wrapperTemplate = sync.OnceValues(func() (*pg.ParseResult, error) {
	tree, err := pg.Parse(wrapperPrefix + "integer" + wrapperSuffix)
	if err != nil {
		return nil, err
	}
	col := columnDef(tree)
	if col == nil {
		return nil, errors.New("schema: unexpected parse tree for wrapper template")
	}
	col.TypeName = nil
	return tree, nil
})

// parseTypeName parses input as a type and returns pg_query's TypeName node.
func parseTypeName(input string) (*pg.TypeName, error) {
	tree, err := pg.Parse(wrapperPrefix + input + wrapperSuffix)
	if err != nil {
		return nil, fmt.Errorf("%w: %q: %v", ErrInvalidType, input, err)
	}
	col := columnDef(tree)
	if col == nil || col.GetTypeName() == nil {
		return nil, fmt.Errorf("%w: %q is not a single type", ErrInvalidType, input)
	}
	tn := col.TypeName

	template, err := wrapperTemplate()
	if err != nil {
		return nil, err
	}
	col.TypeName = nil // compare everything except the type itself
	if !proto.Equal(tree, template) {
		return nil, fmt.Errorf("%w: %q is not a single type", ErrInvalidType, input)
	}
	if tn.GetSetof() || tn.GetPctType() {
		return nil, fmt.Errorf("%w: %q is not a plain type", ErrInvalidType, input)
	}
	return tn, nil
}

// columnDef returns the single column of a single CREATE TABLE, or nil.
func columnDef(tree *pg.ParseResult) *pg.ColumnDef {
	stmts := tree.GetStmts()
	if len(stmts) != 1 {
		return nil
	}
	elts := stmts[0].GetStmt().GetCreateStmt().GetTableElts()
	if len(elts) != 1 {
		return nil
	}
	return elts[0].GetColumnDef()
}

// internalName returns the type's unqualified internal name. The parser
// qualifies SQL-standard types with pg_catalog (INTEGER -> pg_catalog.int4)
// but not names typed directly (int4), so both forms are accepted. Any other
// schema is a user-defined type, which is unsupported.
func internalName(tn *pg.TypeName) (string, error) {
	var parts []string
	for _, n := range tn.GetNames() {
		s := n.GetString_()
		if s == nil {
			return "", fmt.Errorf("%w: unexpected type name node", ErrInvalidType)
		}
		parts = append(parts, s.GetSval())
	}
	switch {
	case len(parts) == 1:
		return parts[0], nil
	case len(parts) == 2 && parts[0] == "pg_catalog":
		return parts[1], nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedType, strings.Join(parts, "."))
	}
}

// typmodInts extracts the type modifiers, e.g. [10 2] for numeric(10,2).
// The grammar allows arbitrary expressions there; only integer constants are
// accepted.
func typmodInts(tn *pg.TypeName) ([]int, error) {
	var mods []int
	for _, n := range tn.GetTypmods() {
		c := n.GetAConst()
		if c == nil || c.GetIval() == nil {
			return nil, errors.New("type modifiers must be integer constants")
		}
		mods = append(mods, int(c.GetIval().GetIval()))
	}
	return mods, nil
}

// checkMods enforces the modifier rules of the type, using PostgreSQL's limits.
func checkMods(spec typeSpec, mods []int) error {
	switch spec.mods {
	case modsNone:
		if len(mods) > 0 {
			return fmt.Errorf("%s does not take modifiers", spec.canonical)
		}
	case modsLength:
		if len(mods) == 0 {
			if spec.lengthRequired {
				return fmt.Errorf("%s requires a length", spec.canonical)
			}
			return nil
		}
		if len(mods) > 1 {
			return fmt.Errorf("%s takes one modifier", spec.canonical)
		}
		if mods[0] < 1 || mods[0] > maxCharLength {
			return fmt.Errorf("length for %s must be between 1 and %d", spec.canonical, maxCharLength)
		}
	case modsNumeric:
		if len(mods) > 2 {
			return errors.New("numeric takes at most two modifiers")
		}
		if len(mods) >= 1 && (mods[0] < 1 || mods[0] > maxNumericPrecision) {
			return fmt.Errorf("numeric precision must be between 1 and %d", maxNumericPrecision)
		}
		// Since PostgreSQL 15 the scale may exceed the precision; a negative
		// scale cannot get here because the grammar rejects it.
		if len(mods) == 2 && mods[1] > maxNumericPrecision {
			return fmt.Errorf("numeric scale must be between 0 and %d", maxNumericPrecision)
		}
	}
	return nil
}

// format renders the canonical spelling. numeric(p) is written numeric(p,0),
// because PostgreSQL treats them as the same type.
func format(spec typeSpec, mods []int) string {
	switch {
	case len(mods) == 0:
		return spec.canonical
	case spec.mods == modsNumeric && len(mods) == 1:
		return fmt.Sprintf("%s(%d,0)", spec.canonical, mods[0])
	case len(mods) == 1:
		return fmt.Sprintf("%s(%d)", spec.canonical, mods[0])
	default:
		return fmt.Sprintf("%s(%d,%d)", spec.canonical, mods[0], mods[1])
	}
}
