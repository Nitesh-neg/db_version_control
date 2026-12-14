package schema

// Column is one column of a table. Type always holds the canonical form
// produced by NormalizeType; Table.AddColumn guarantees this.
//
// A column has no ID of its own: its identity is (table name, column name),
// see ColumnID.
type Column struct {
	Name string
	Type string
}

// ColumnID returns the identity of a column across snapshots, e.g.
// ColumnID("users", "id") = "users.id". The diff and merge engines use it to
// match the same column in two schemas.
func ColumnID(tableName, columnName string) string {
	return tableName + "." + columnName
}
