// Package schema is Diffo's canonical, in-memory model of a PostgreSQL
// schema. It is pure data: no database connections, no I/O.
package schema

import (
	"errors"
	"fmt"
)

// ErrDuplicateTable is returned when a table name already exists in a schema.
var ErrDuplicateTable = errors.New("duplicate table")

// Schema is a whole database schema at one point in time: its tables, keyed
// by table name. The map is the single source of truth; use TableNames for a
// deterministic order. The zero value is ready to use.
type Schema struct {
	Tables map[string]Table
}

// NewSchema returns an empty schema with its table map initialized.
func NewSchema() *Schema {
	return &Schema{Tables: make(map[string]Table)}
}

// AddTable adds t to the schema. It fails if the name already exists or if t
// breaks the model's invariants (empty name, column keys that don't match
// column names, non-canonical types); on failure the schema is unchanged.
//
// The schema stores t by value, but t.Columns is a map, so the schema and
// the caller share the same column map after this call.
func (s *Schema) AddTable(t Table) error {
	if err := t.validate(); err != nil {
		return err
	}
	if _, exists := s.Tables[t.Name]; exists {
		return fmt.Errorf("%w: %q", ErrDuplicateTable, t.Name)
	}
	if t.Columns == nil {
		t.Columns = make(map[string]Column)
	}
	if s.Tables == nil {
		s.Tables = make(map[string]Table)
	}
	s.Tables[t.Name] = t
	return nil
}

// Table returns the named table and whether it exists.
func (s *Schema) Table(name string) (Table, bool) {
	t, ok := s.Tables[name]
	return t, ok
}

// TableNames returns the table names in sorted order.
func (s *Schema) TableNames() []string {
	return sortedKeys(s.Tables)
}
