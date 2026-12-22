// Package sqlite implements the SQLite dialect.
package sqlite

import (
	"database/sql"
	"time"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/ast"
)

type SchemaMode uint8

const (
	SchemaIgnore SchemaMode = iota
	SchemaAsAttached
)

const sqliteTimeLayout = "2006-01-02 15:04:05.999999999"

type sqlite struct {
	schemaMode      SchemaMode
	preserveTimeArg bool
}
type Option func(*sqlite)

func WithSchemaMode(mode SchemaMode) Option { return func(d *sqlite) { d.schemaMode = mode } }

// WithPreserveTimeArg disables UTC SQLite string normalization for time.Time
// bind parameters, passing raw time.Time values straight to the driver.
func WithPreserveTimeArg() Option { return func(d *sqlite) { d.preserveTimeArg = true } }

func New(opts ...Option) dialect.Dialect {
	d := &sqlite{}
	for _, opt := range opts {
		if opt != nil {
			opt(d)
		}
	}
	return d
}

func (*sqlite) Name() string               { return "sqlite" }
func (*sqlite) SupportsReturning() bool    { return true }
func (*sqlite) SupportsDeleteUsing() bool  { return false }
func (*sqlite) SupportsFilterClause() bool { return true }
func (*sqlite) SupportsILike() bool        { return false }
func (*sqlite) MySQLUseLegacyValues() bool { return false }

func (d *sqlite) TableQualifier(schema, table string) (string, string) {
	if d.schemaMode == SchemaAsAttached {
		return schema, table
	}
	return "", table
}

func (*sqlite) QuoteChar() byte                        { return '"' }
func (*sqlite) PlaceholderStyle() ast.PlaceholderStyle { return ast.PlaceholderQuestion }
func (d *sqlite) IdentityQualifier() bool              { return d.schemaMode == SchemaAsAttached }

// NormalizeArg converts time.Time values to SQLite's canonical UTC text layout
// ("2006-01-02 15:04:05.999999999") so Go non-UTC zones and driver defaults
// compare and roundtrip consistently against SQLite CURRENT_TIMESTAMP.
func (d *sqlite) NormalizeArg(v any) any {
	if d.preserveTimeArg {
		return v
	}
	switch t := v.(type) {
	case time.Time:
		return t.UTC().Format(sqliteTimeLayout)
	case *time.Time:
		if t == nil {
			return nil
		}
		return t.UTC().Format(sqliteTimeLayout)
	case sql.NullTime:
		if !t.Valid {
			return nil
		}
		return t.Time.UTC().Format(sqliteTimeLayout)
	case sql.Null[time.Time]:
		if !t.Valid {
			return nil
		}
		return t.V.UTC().Format(sqliteTimeLayout)
	}
	return v
}

func (*sqlite) WriteIdent(w *ast.Writer, ident string) { w.WriteQuoted('"', ident) }

func (*sqlite) WritePlaceholder(w *ast.Writer, _ int) { w.WriteByte('?') }

func (d *sqlite) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	ast.WriteQualifiedTable(w, d, schema, table, alias)
}

func (*sqlite) WriteJSONPath(w *ast.Writer, col ast.Node, path string, kind ast.JSONValueKind) error {
	if err := ast.ValidateJSONPath(path, kind); err != nil {
		return err
	}
	if kind == ast.JSONRaw {
		// json_extract converts JSON strings and booleans to SQL scalars.
		w.WriteByte('(')
		w.Append(col)
		w.WriteString(" -> '")
		w.WriteString(path)
		w.WriteString("')")
		return nil
	}
	w.WriteString("CAST(")
	w.WriteString("json_extract(")
	w.Append(col)
	w.WriteString(", '")
	w.WriteString(path)
	w.WriteString("')")
	switch kind {
	case ast.JSONText:
		w.WriteString(" AS TEXT)")
	case ast.JSONInt, ast.JSONBool:
		w.WriteString(" AS INTEGER)")
	case ast.JSONFloat:
		w.WriteString(" AS REAL)")
	}
	return nil
}

func (*sqlite) WriteJSONContains(*ast.Writer, ast.Node, any) error {
	return ast.ErrUnsupportedByDialect
}
