// Package mysql implements the MySQL dialect.
package mysql

import (
	"encoding/json/v2"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/ast"
)

type SchemaMode uint8

const (
	SchemaIgnore SchemaMode = iota
	SchemaAsDatabase
	SchemaAsPrefix
)

type mysql struct {
	schemaMode   SchemaMode
	legacyValues bool
}

type Option func(*mysql)

func WithSchemaMode(mode SchemaMode) Option { return func(d *mysql) { d.schemaMode = mode } }
func WithLegacyValuesFunc() Option          { return func(d *mysql) { d.legacyValues = true } }

func New(opts ...Option) dialect.Dialect {
	d := &mysql{}
	for _, opt := range opts {
		opt(d)
	}
	return d
}

func (*mysql) Name() string                 { return "mysql" }
func (*mysql) SupportsReturning() bool      { return false }
func (*mysql) SupportsDeleteUsing() bool    { return true }
func (*mysql) SupportsFilterClause() bool   { return false }
func (*mysql) SupportsILike() bool          { return false }
func (d *mysql) MySQLUseLegacyValues() bool { return d.legacyValues }

func (d *mysql) TableQualifier(schema, table string) (string, string) {
	switch d.schemaMode {
	case SchemaAsDatabase:
		return schema, table
	case SchemaAsPrefix:
		if schema != "" {
			return "", schema + "_" + table
		}
	}
	return "", table
}

func (*mysql) QuoteChar() byte                        { return '`' }
func (*mysql) PlaceholderStyle() ast.PlaceholderStyle { return ast.PlaceholderQuestion }
func (d *mysql) IdentityQualifier() bool              { return d.schemaMode == SchemaAsDatabase }

func (*mysql) WriteIdent(w *ast.Writer, ident string) { w.WriteQuoted('`', ident) }

func (*mysql) WritePlaceholder(w *ast.Writer, _ int) { w.WriteByte('?') }

func (d *mysql) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	ast.WriteQualifiedTable(w, d, schema, table, alias)
}

func (*mysql) WriteJSONPath(w *ast.Writer, col ast.Node, path string, kind ast.JSONValueKind) error {
	if _, err := ast.JSONPathParts(path, kind); err != nil {
		return err
	}
	if kind == ast.JSONInt || kind == ast.JSONFloat || kind == ast.JSONBool {
		w.WriteString("CAST(")
	}
	// Keep booleans as JSON: converting the string "true" to SIGNED yields zero.
	if kind != ast.JSONRaw && kind != ast.JSONBool {
		w.WriteString("JSON_UNQUOTE(")
	}
	w.WriteString("JSON_EXTRACT(")
	w.Append(col)
	w.WriteString(", '")
	w.WriteString(path)
	w.WriteString("')")
	if kind != ast.JSONRaw && kind != ast.JSONBool {
		w.WriteByte(')')
	}
	switch kind {
	case ast.JSONInt, ast.JSONBool:
		w.WriteString(" AS SIGNED)")
	case ast.JSONFloat:
		w.WriteString(" AS DOUBLE)")
	}
	return nil
}

func (*mysql) WriteJSONContains(w *ast.Writer, col ast.Node, val any) error {
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	w.WriteString("JSON_CONTAINS(")
	w.Append(col)
	w.WriteString(", ")
	w.AddArg(string(data))
	w.WriteByte(')')
	return nil
}
