// Package postgres implements the PostgreSQL dialect.
package postgres

import (
	"encoding/json/v2"
	"strconv"
	"strings"

	"github.com/go-deform/deform/dialect"
	"github.com/go-deform/deform/internal/ast"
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

func (postgres) WriteIdent(w *ast.Writer, ident string) {
	w.WriteByte('"')
	w.WriteString(strings.ReplaceAll(ident, `"`, `""`))
	w.WriteByte('"')
}

func (postgres) WritePlaceholder(w *ast.Writer, index int) {
	w.WriteByte('$')
	w.WriteString(strconv.Itoa(index))
}

func (d postgres) WriteTableRef(w *ast.Writer, schema, table, alias string) {
	if schema = w.ResolveSchema(schema); schema != "" {
		d.WriteIdent(w, schema)
		w.WriteByte('.')
	}
	d.WriteIdent(w, table)
	if alias != "" {
		w.WriteString(" AS ")
		d.WriteIdent(w, alias)
	}
}

func (postgres) WriteJSONPath(w *ast.Writer, col ast.Node, path string, kind ast.JSONValueKind) error {
	parts, err := ast.JSONPathParts(path, kind)
	if err != nil {
		return err
	}
	for i, part := range parts {
		// PostgreSQL array input treats unquoted NULL as a null array element.
		if strings.EqualFold(part, "null") {
			parts[i] = `"` + part + `"`
		}
	}
	w.WriteByte('(')
	if err := col.AppendSQL(w); err != nil {
		return err
	}
	if kind == ast.JSONRaw {
		w.WriteString(" #> '{")
	} else {
		w.WriteString(" #>> '{")
	}
	w.WriteString(strings.Join(parts, ","))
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
	if err := col.AppendSQL(w); err != nil {
		return err
	}
	w.WriteString(" @> ")
	w.AddArg(string(data))
	w.WriteByte(')')
	return nil
}
