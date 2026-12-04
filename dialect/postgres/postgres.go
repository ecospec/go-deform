// Package postgres implements the PostgreSQL dialect.
package postgres

import (
	"encoding/json/v2"
	"strings"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/ast"
)

type postgres struct{}

func New() dialect.Dialect                                            { return postgres{} }
func (postgres) Name() string                                         { return "postgresql" }
func (postgres) SupportsReturning() bool                              { return true }
func (postgres) SupportsDeleteUsing() bool                            { return true }
func (postgres) SupportsFilterClause() bool                           { return true }
func (postgres) SupportsILike() bool                                  { return true }
func (postgres) MySQLUseLegacyValues() bool                           { return false }
func (postgres) TableQualifier(schema, table string) (string, string) { return schema, table }
func (postgres) QuoteChar() byte                                      { return '"' }
func (postgres) PlaceholderStyle() ast.PlaceholderStyle               { return ast.PlaceholderDollar }
func (postgres) IdentityQualifier() bool                              { return true }

func (postgres) WriteIdent(w *ast.Writer, ident string) { w.WriteQuoted('"', ident) }

func (postgres) WritePlaceholder(w *ast.Writer, index int) {
	ast.WriteDollarPlaceholder(w, index)
}

func (d postgres) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	ast.WriteQualifiedTable(w, d, schema, table, alias)
}

func (postgres) WriteJSONPath(w *ast.Writer, col ast.Node, path string, kind ast.JSONValueKind) error {
	var buf [8]string
	parts, err := ast.JSONPathPartsInto(path, kind, &buf)
	if err != nil {
		return err
	}
	w.WriteByte('(')
	w.Append(col)
	if kind == ast.JSONRaw {
		w.WriteString(" #> '{")
	} else {
		w.WriteString(" #>> '{")
	}
	for i, part := range parts {
		if i > 0 {
			w.WriteByte(',')
		}
		// PostgreSQL array input treats unquoted NULL as a null array element.
		if strings.EqualFold(part, "null") {
			w.WriteByte('"')
			w.WriteString(part)
			w.WriteByte('"')
		} else {
			w.WriteString(part)
		}
	}
	w.WriteString("}')")
	switch kind {
	case ast.JSONInt:
		w.WriteString("::bigint")
	case ast.JSONFloat:
		w.WriteString("::double precision")
	case ast.JSONBool:
		w.WriteString("::boolean")
	}
	return nil
}

func (postgres) WriteJSONContains(w *ast.Writer, col ast.Node, val any) error {
	data, err := json.Marshal(val)
	if err != nil {
		return err
	}
	w.WriteByte('(')
	w.Append(col)
	w.WriteString(" @> ")
	w.AddArg(string(data))
	w.WriteByte(')')
	return nil
}
