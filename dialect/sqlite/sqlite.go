// Package sqlite implements the SQLite dialect.
package sqlite

import (
	"strings"

	"github.com/go-deform/deform/dialect"
	"github.com/go-deform/deform/internal/ast"
)

type SchemaMode uint8

const (
	SchemaIgnore SchemaMode = iota
	SchemaAsAttached
)

type sqlite struct{ schemaMode SchemaMode }
type Option func(*sqlite)

func WithSchemaMode(mode SchemaMode) Option { return func(d *sqlite) { d.schemaMode = mode } }

func New(opts ...Option) dialect.Dialect {
	d := &sqlite{}
	for _, opt := range opts {
		opt(d)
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

func (*sqlite) WriteIdent(w *ast.Writer, ident string) {
	w.WriteByte('"')
	w.WriteString(strings.ReplaceAll(ident, `"`, `""`))
	w.WriteByte('"')
}

func (*sqlite) WritePlaceholder(w *ast.Writer, _ int) { w.WriteByte('?') }

func (d *sqlite) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	schema, table = d.TableQualifier(w.ResolveSchema(schema), table)
	if schema != "" {
		d.WriteIdent(w, schema)
		w.WriteByte('.')
	}
	d.WriteIdent(w, table)
	if alias != "" {
		w.WriteString(" AS ")
		d.WriteIdent(w, alias)
	}
}

func (*sqlite) WriteJSONPath(w *ast.Writer, col ast.Node, path string, kind ast.JSONValueKind) error {
	if _, err := ast.JSONPathParts(path, kind); err != nil {
		return err
	}
	if kind == ast.JSONRaw {
		// json_extract converts JSON strings and booleans to SQL scalars.
		w.WriteByte('(')
		if err := col.AppendSQL(w); err != nil {
			return err
		}
		w.WriteString(" -> '")
		w.WriteString(path)
		w.WriteString("')")
		return nil
	}
	w.WriteString("CAST(")
	w.WriteString("json_extract(")
	if err := col.AppendSQL(w); err != nil {
		return err
	}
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
