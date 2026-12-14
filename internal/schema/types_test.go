package schema

import (
	"errors"
	"testing"
)

func TestNormalizeType(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		// Integer types
		{"INT", "integer"},
		{"int", "integer"},
		{"INT4", "integer"},
		{"INTEGER", "integer"},
		{"INT8", "bigint"},
		{"BIGINT", "bigint"},
		{"INT2", "smallint"},
		{"SMALLINT", "smallint"},
		{"pg_catalog.int4", "integer"},

		// Boolean types
		{"BOOL", "boolean"},
		{"BOOLEAN", "boolean"},

		// Character types
		{"VARCHAR(100)", "varchar(100)"},
		{"VARCHAR(200)", "varchar(200)"},
		{"CHARACTER VARYING(100)", "varchar(100)"},
		{"varchar", "varchar"},
		{"CHARACTER VARYING", "varchar"},
		{"CHAR(10)", "char(10)"},
		{"CHARACTER(10)", "char(10)"},
		{"bpchar(10)", "char(10)"},
		{"CHAR", "char(1)"}, // PostgreSQL: CHAR means CHAR(1)
		{"TEXT", "text"},

		// Numeric types
		{"DECIMAL", "numeric"},
		{"NUMERIC", "numeric"},
		{"DECIMAL(10,2)", "numeric(10,2)"},
		{"NUMERIC(10,2)", "numeric(10,2)"},
		{"NUMERIC(10)", "numeric(10,0)"}, // same type as numeric(10,0)
		{"NUMERIC(10,0)", "numeric(10,0)"},
		{"REAL", "real"},
		{"FLOAT4", "real"},
		{"FLOAT8", "double precision"},
		{"DOUBLE PRECISION", "double precision"},

		// Case and whitespace
		{"integer", "integer"},
		{"InTeGeR", "integer"},
		{"  integer  ", "integer"},
		{"\tvarchar ( 100 )\n", "varchar(100)"},
		{"double    precision", "double precision"},
		{"numeric( 10 , 2 )", "numeric(10,2)"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := NormalizeType(tt.input)
			if err != nil {
				t.Fatalf("NormalizeType(%q) error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("NormalizeType(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestNormalizeTypeErrors(t *testing.T) {
	tests := []struct {
		input   string
		wantErr error
	}{
		// Empty and malformed
		{"", ErrInvalidType},
		{"   ", ErrInvalidType},
		{"varchar(", ErrInvalidType},
		{"varchar(10", ErrInvalidType},
		{"integer)", ErrInvalidType},
		{"varchar('a')", ErrInvalidType},
		{"varchar(1.5)", ErrInvalidType},
		{"123", ErrInvalidType},

		// Out-of-range modifiers
		{"VARCHAR(-10)", ErrInvalidType},
		{"VARCHAR(0)", ErrInvalidType},
		{"VARCHAR(10485761)", ErrInvalidType},
		{"CHAR(0)", ErrInvalidType},
		{"NUMERIC(0)", ErrInvalidType},
		{"NUMERIC(1001)", ErrInvalidType},
		{"NUMERIC(10,1001)", ErrInvalidType},
		{"NUMERIC(10,2,3)", ErrInvalidType},
		{"VARCHAR(10,2)", ErrInvalidType},

		// Modifiers on types that take none
		{"int4(5)", ErrInvalidType},
		{"text(10)", ErrInvalidType},
		{"bool(1)", ErrInvalidType},

		// bpchar without a length is unbounded, not char(1)
		{"bpchar", ErrInvalidType},

		// Input that escapes the parsing wrapper
		{"integer DEFAULT 1", ErrInvalidType},
		{"integer NOT NULL", ErrInvalidType},
		{"integer PRIMARY KEY", ErrInvalidType},
		{"text COLLATE \"C\"", ErrInvalidType},
		{"integer, d text", ErrInvalidType},
		{"integer) INHERITS (x", ErrInvalidType},
		{"integer); DROP TABLE users; CREATE TABLE x (y int", ErrInvalidType},

		// Valid PostgreSQL, but not supported by Diffo
		{"UNKNOWN_TYPE", ErrUnsupportedType},
		{"timestamp", ErrUnsupportedType},
		{"uuid", ErrUnsupportedType},
		{"jsonb", ErrUnsupportedType},
		{"integer[]", ErrUnsupportedType},
		{"varchar(10)[]", ErrUnsupportedType},
		{`"INT4"`, ErrUnsupportedType}, // quoted: case-sensitive name, no such type
		{"public.int4", ErrUnsupportedType},
		{"myschema.mytype", ErrUnsupportedType},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := NormalizeType(tt.input)
			if err == nil {
				t.Fatalf("NormalizeType(%q) = %q, want error %v", tt.input, got, tt.wantErr)
			}
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("NormalizeType(%q) error = %v, want %v", tt.input, err, tt.wantErr)
			}
		})
	}
}

// Equivalent spellings must produce identical output, or the diff engine
// will report changes that aren't there.
func TestNormalizeTypeEquivalence(t *testing.T) {
	groups := [][]string{
		{"INT", "INT4", "INTEGER", "int4", "pg_catalog.int4"},
		{"INT8", "BIGINT"},
		{"INT2", "SMALLINT"},
		{"BOOL", "BOOLEAN"},
		{"VARCHAR(100)", "CHARACTER VARYING(100)", "varchar ( 100 )"},
		{"CHAR(10)", "CHARACTER(10)", "bpchar(10)"},
		{"DECIMAL(10,2)", "NUMERIC(10,2)"},
		{"NUMERIC(10)", "NUMERIC(10,0)", "DECIMAL(10)"},
		{"REAL", "FLOAT4"},
		{"FLOAT8", "DOUBLE PRECISION"},
	}
	for _, group := range groups {
		first, err := NormalizeType(group[0])
		if err != nil {
			t.Fatalf("NormalizeType(%q) error: %v", group[0], err)
		}
		for _, in := range group[1:] {
			got, err := NormalizeType(in)
			if err != nil {
				t.Fatalf("NormalizeType(%q) error: %v", in, err)
			}
			if got != first {
				t.Errorf("NormalizeType(%q) = %q, but NormalizeType(%q) = %q", in, got, group[0], first)
			}
		}
	}
}

// Different modifiers are different types and must not collapse together.
func TestNormalizeTypeModifiersDistinct(t *testing.T) {
	pairs := [][2]string{
		{"VARCHAR(100)", "VARCHAR(200)"},
		{"VARCHAR(100)", "VARCHAR"},
		{"NUMERIC(10,2)", "NUMERIC(10,3)"},
		{"NUMERIC(10,2)", "NUMERIC(12,2)"},
		{"NUMERIC(10,2)", "NUMERIC"},
		{"CHAR(1)", "CHAR(2)"},
		{"REAL", "DOUBLE PRECISION"},
	}
	for _, p := range pairs {
		a, err := NormalizeType(p[0])
		if err != nil {
			t.Fatalf("NormalizeType(%q) error: %v", p[0], err)
		}
		b, err := NormalizeType(p[1])
		if err != nil {
			t.Fatalf("NormalizeType(%q) error: %v", p[1], err)
		}
		if a == b {
			t.Errorf("NormalizeType(%q) and NormalizeType(%q) both = %q", p[0], p[1], a)
		}
	}
}

// AddTable re-checks stored types by normalizing them again, so canonical
// output must normalize to itself.
func TestNormalizeTypeIdempotent(t *testing.T) {
	inputs := []string{
		"INT", "BIGINT", "SMALLINT", "BOOL", "TEXT",
		"VARCHAR", "VARCHAR(100)", "CHAR", "CHAR(10)",
		"NUMERIC", "NUMERIC(10)", "NUMERIC(10,2)", "REAL", "DOUBLE PRECISION",
	}
	for _, in := range inputs {
		once, err := NormalizeType(in)
		if err != nil {
			t.Fatalf("NormalizeType(%q) error: %v", in, err)
		}
		twice, err := NormalizeType(once)
		if err != nil {
			t.Fatalf("NormalizeType(%q) (canonical of %q) error: %v", once, in, err)
		}
		if twice != once {
			t.Errorf("NormalizeType(%q) = %q, but NormalizeType(%q) = %q", in, once, once, twice)
		}
	}
}
