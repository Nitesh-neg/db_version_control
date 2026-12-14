package schema

import (
	"errors"
	"slices"
	"testing"
)

// --- Test A: Schema ---

func TestNewSchemaIsEmpty(t *testing.T) {
	s := NewSchema()
	if s.Tables == nil {
		t.Fatal("NewSchema: Tables map is nil")
	}
	if len(s.Tables) != 0 {
		t.Errorf("NewSchema: got %d tables, want 0", len(s.Tables))
	}
	if names := s.TableNames(); names == nil || len(names) != 0 {
		t.Errorf("TableNames() = %#v, want empty non-nil slice", names)
	}
}

func TestZeroValueSchema(t *testing.T) {
	var s Schema // nil map
	if _, ok := s.Table("users"); ok {
		t.Error("Table on zero-value schema: found a table")
	}
	if names := s.TableNames(); len(names) != 0 {
		t.Errorf("TableNames() = %v, want empty", names)
	}
	if err := s.AddTable(NewTable("users")); err != nil {
		t.Fatalf("AddTable on zero-value schema: %v", err)
	}
	if _, ok := s.Table("users"); !ok {
		t.Error("table not found after AddTable on zero-value schema")
	}
}

func TestAddAndGetTable(t *testing.T) {
	s := NewSchema()
	users := NewTable("users")
	mustAddColumn(t, &users, "id", "INT")
	if err := s.AddTable(users); err != nil {
		t.Fatalf("AddTable: %v", err)
	}

	got, ok := s.Table("users")
	if !ok {
		t.Fatal("Table(users): not found")
	}
	if got.Name != "users" {
		t.Errorf("Name = %q, want users", got.Name)
	}
	if c, ok := got.Column("id"); !ok || c.Type != "integer" {
		t.Errorf("Column(id) = %+v, %v; want integer, true", c, ok)
	}
}

func TestGetMissingTable(t *testing.T) {
	s := NewSchema()
	mustAddTable(t, s, NewTable("users"))
	got, ok := s.Table("orders")
	if ok {
		t.Errorf("Table(orders) found %+v, want not found", got)
	}
	if got.Name != "" || got.Columns != nil {
		t.Errorf("Table(orders) = %+v, want zero Table", got)
	}
}

func TestAddDuplicateTable(t *testing.T) {
	s := NewSchema()
	first := NewTable("users")
	mustAddColumn(t, &first, "id", "integer")
	mustAddTable(t, s, first)

	second := NewTable("users")
	mustAddColumn(t, &second, "email", "text")
	err := s.AddTable(second)
	if !errors.Is(err, ErrDuplicateTable) {
		t.Fatalf("AddTable(duplicate) error = %v, want ErrDuplicateTable", err)
	}

	// The original table must be untouched.
	got, _ := s.Table("users")
	if _, ok := got.Column("email"); ok {
		t.Error("duplicate AddTable overwrote the existing table")
	}
	if _, ok := got.Column("id"); !ok {
		t.Error("original column lost after duplicate AddTable")
	}
}

func TestAddInvalidTable(t *testing.T) {
	tests := []struct {
		name  string
		table Table
	}{
		{"empty name", Table{Name: ""}},
		{"key does not match column name", Table{Name: "t", Columns: map[string]Column{"a": {Name: "b", Type: "integer"}}}},
		{"non-canonical type", Table{Name: "t", Columns: map[string]Column{"a": {Name: "a", Type: "INT4"}}}},
		{"unsupported type", Table{Name: "t", Columns: map[string]Column{"a": {Name: "a", Type: "uuid"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewSchema()
			if err := s.AddTable(tt.table); err == nil {
				t.Fatal("AddTable: got nil error")
			}
			if len(s.Tables) != 0 {
				t.Errorf("schema changed after failed AddTable: %v", s.Tables)
			}
		})
	}
}

func TestAddTableWithNilColumns(t *testing.T) {
	s := NewSchema()
	mustAddTable(t, s, Table{Name: "users"}) // Columns is nil
	got, _ := s.Table("users")
	if got.Columns == nil {
		t.Error("AddTable stored a table with a nil Columns map")
	}
}

func TestTableNamesSorted(t *testing.T) {
	s := NewSchema()
	for _, name := range []string{"orders", "users", "accounts", "products"} {
		mustAddTable(t, s, NewTable(name))
	}
	want := []string{"accounts", "orders", "products", "users"}
	for range 20 { // map order is random; repeat to catch accidental reliance on it
		if got := s.TableNames(); !slices.Equal(got, want) {
			t.Fatalf("TableNames() = %v, want %v", got, want)
		}
	}
}

// --- Test B: Table ---

func TestNewTableIsEmpty(t *testing.T) {
	tbl := NewTable("users")
	if tbl.Name != "users" {
		t.Errorf("Name = %q, want users", tbl.Name)
	}
	if tbl.Columns == nil {
		t.Fatal("NewTable: Columns map is nil")
	}
	if names := tbl.ColumnNames(); names == nil || len(names) != 0 {
		t.Errorf("ColumnNames() = %#v, want empty non-nil slice", names)
	}
}

func TestZeroValueTable(t *testing.T) {
	tbl := Table{Name: "users"} // nil map
	if _, ok := tbl.Column("id"); ok {
		t.Error("Column on zero-value table: found a column")
	}
	if err := tbl.AddColumn("id", "integer"); err != nil {
		t.Fatalf("AddColumn on nil Columns map: %v", err)
	}
	if _, ok := tbl.Column("id"); !ok {
		t.Error("column not found after AddColumn on zero-value table")
	}
}

func TestAddAndGetColumn(t *testing.T) {
	tbl := NewTable("users")
	mustAddColumn(t, &tbl, "name", "CHARACTER VARYING(100)")

	c, ok := tbl.Column("name")
	if !ok {
		t.Fatal("Column(name): not found")
	}
	want := Column{Name: "name", Type: "varchar(100)"}
	if c != want {
		t.Errorf("Column(name) = %+v, want %+v", c, want)
	}
}

func TestGetMissingColumn(t *testing.T) {
	tbl := NewTable("users")
	mustAddColumn(t, &tbl, "id", "integer")
	c, ok := tbl.Column("email")
	if ok {
		t.Errorf("Column(email) found %+v, want not found", c)
	}
	if c != (Column{}) {
		t.Errorf("Column(email) = %+v, want zero Column", c)
	}
}

func TestAddDuplicateColumn(t *testing.T) {
	tbl := NewTable("users")
	mustAddColumn(t, &tbl, "id", "integer")

	err := tbl.AddColumn("id", "bigint")
	if !errors.Is(err, ErrDuplicateColumn) {
		t.Fatalf("AddColumn(duplicate) error = %v, want ErrDuplicateColumn", err)
	}
	if c, _ := tbl.Column("id"); c.Type != "integer" {
		t.Errorf("duplicate AddColumn changed the type to %q", c.Type)
	}
}

func TestAddColumnInvalid(t *testing.T) {
	tests := []struct {
		name, column, typ string
		wantErr           error
	}{
		{"empty column name", "", "integer", nil},
		{"invalid type", "id", "varchar(0)", ErrInvalidType},
		{"unsupported type", "id", "uuid", ErrUnsupportedType},
		{"empty type", "id", "", ErrInvalidType},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tbl := NewTable("users")
			err := tbl.AddColumn(tt.column, tt.typ)
			if err == nil {
				t.Fatal("AddColumn: got nil error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("AddColumn error = %v, want %v", err, tt.wantErr)
			}
			if len(tbl.Columns) != 0 {
				t.Errorf("table changed after failed AddColumn: %v", tbl.Columns)
			}
		})
	}
}

func TestColumnNamesSorted(t *testing.T) {
	tbl := NewTable("users")
	for _, name := range []string{"name", "id", "salary", "email"} {
		mustAddColumn(t, &tbl, name, "text")
	}
	want := []string{"email", "id", "name", "salary"}
	for range 20 {
		if got := tbl.ColumnNames(); !slices.Equal(got, want) {
			t.Fatalf("ColumnNames() = %v, want %v", got, want)
		}
	}
}

// --- Test C: Column identity ---

func TestColumnID(t *testing.T) {
	users := ColumnID("users", "id")
	orders := ColumnID("orders", "id")
	if users != "users.id" {
		t.Errorf(`ColumnID("users", "id") = %q, want "users.id"`, users)
	}
	if orders != "orders.id" {
		t.Errorf(`ColumnID("orders", "id") = %q, want "orders.id"`, orders)
	}
	if users == orders {
		t.Error("same column name in different tables produced the same identity")
	}
}

// --- Test E: Integration ---

func TestSchemaIntegration(t *testing.T) {
	s := NewSchema()

	users := NewTable("users")
	mustAddColumn(t, &users, "id", "INT4")
	mustAddColumn(t, &users, "name", "CHARACTER VARYING(100)")
	mustAddColumn(t, &users, "salary", "DECIMAL(10,2)")
	mustAddTable(t, s, users)

	orders := NewTable("orders")
	mustAddColumn(t, &orders, "id", "INT8")
	mustAddColumn(t, &orders, "amount", "numeric(12, 2)")
	mustAddTable(t, s, orders)

	if got, want := s.TableNames(), []string{"orders", "users"}; !slices.Equal(got, want) {
		t.Errorf("TableNames() = %v, want %v", got, want)
	}

	want := map[string]map[string]string{
		"users":  {"id": "integer", "name": "varchar(100)", "salary": "numeric(10,2)"},
		"orders": {"id": "bigint", "amount": "numeric(12,2)"},
	}
	for tableName, columns := range want {
		tbl, ok := s.Table(tableName)
		if !ok {
			t.Fatalf("table %q missing", tableName)
		}
		if len(tbl.Columns) != len(columns) {
			t.Errorf("table %q has %d columns, want %d", tableName, len(tbl.Columns), len(columns))
		}
		for colName, wantType := range columns {
			c, ok := tbl.Column(colName)
			if !ok {
				t.Errorf("column %q missing", ColumnID(tableName, colName))
				continue
			}
			if c.Type != wantType {
				t.Errorf("column %q type = %q, want %q", ColumnID(tableName, colName), c.Type, wantType)
			}
		}
	}

	// Same column name in two tables: two separate columns.
	u, _ := s.Table("users")
	o, _ := s.Table("orders")
	if u.Columns["id"].Type == o.Columns["id"].Type {
		t.Error("users.id and orders.id should have different types in this fixture")
	}

	if got, want := u.ColumnNames(), []string{"id", "name", "salary"}; !slices.Equal(got, want) {
		t.Errorf("users ColumnNames() = %v, want %v", got, want)
	}
	if got, want := o.ColumnNames(), []string{"amount", "id"}; !slices.Equal(got, want) {
		t.Errorf("orders ColumnNames() = %v, want %v", got, want)
	}
}

// --- helpers ---

func mustAddColumn(t *testing.T, tbl *Table, name, typ string) {
	t.Helper()
	if err := tbl.AddColumn(name, typ); err != nil {
		t.Fatalf("AddColumn(%q, %q): %v", name, typ, err)
	}
}

func mustAddTable(t *testing.T, s *Schema, tbl Table) {
	t.Helper()
	if err := s.AddTable(tbl); err != nil {
		t.Fatalf("AddTable(%q): %v", tbl.Name, err)
	}
}
