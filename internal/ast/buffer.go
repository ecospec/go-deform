package ast

import (
	"strings"
	"sync"
)

var writerPool = sync.Pool{New: func() any {
	return &Writer{buf: make([]byte, 0, 256)}
}}

// Writer belongs to one compilation. Register all tables before emitting columns.
type Writer struct {
	buf     []byte
	args    []any
	dialect DialectSpec
	tables  map[string]tableSchemas
	// SchemaOverride supplies a default for tables with no explicit schema.
	SchemaOverride string
}

type tableSchemas struct {
	schema    string
	collision bool
}

func (w *Writer) Dialect() DialectSpec { return w.dialect }
func (w *Writer) WriteString(s string) { w.buf = append(w.buf, s...) }
func (w *Writer) WriteByte(b byte) error {
	w.buf = append(w.buf, b)
	return nil
}

func (w *Writer) AddArg(v any) {
	w.args = append(w.args, v)
	w.dialect.WritePlaceholder(w, len(w.args))
}

func (w *Writer) ResolveSchema(schema string) string {
	if schema != "" {
		return schema
	}
	return w.SchemaOverride
}

func (w *Writer) RegisterTable(ident TableIdent) {
	if ident.Alias != "" {
		return
	}
	schema, table := w.dialect.TableQualifier(w.ResolveSchema(ident.Schema), ident.Name)
	// Case folding conservatively also disambiguates case-insensitive dialects.
	table = strings.ToLower(table)
	if w.tables == nil {
		w.tables = make(map[string]tableSchemas)
	}
	seen, ok := w.tables[table]
	if !ok {
		seen.schema = schema
	} else if seen.schema != schema {
		seen.collision = true
	}
	w.tables[table] = seen
}

func (w *Writer) WriteColumnRef(ident TableIdent, col string) {
	if ident.Alias != "" {
		w.dialect.WriteIdent(w, ident.Alias)
	} else {
		schema, table := w.dialect.TableQualifier(w.ResolveSchema(ident.Schema), ident.Name)
		if schema != "" && w.tables[strings.ToLower(table)].collision {
			w.dialect.WriteIdent(w, schema)
			w.WriteByte('.')
		}
		w.dialect.WriteIdent(w, table)
	}
	w.WriteByte('.')
	w.dialect.WriteIdent(w, col)
}

func Compile(d DialectSpec, root Node) (string, []any, error) {
	return CompileWithSchema(d, "", root)
}

func CompileWithSchema(d DialectSpec, schemaOverride string, root Node) (string, []any, error) {
	w := writerPool.Get().(*Writer)
	w.dialect = d
	w.SchemaOverride = schemaOverride
	defer w.release()
	if err := root.AppendSQL(w); err != nil {
		return "", nil, err
	}
	return string(w.buf), w.args, nil
}

func (w *Writer) release() {
	w.args = nil // The returned argument slice belongs to the caller, never the pool.
	w.dialect = nil
	w.SchemaOverride = ""
	clear(w.tables)
	if cap(w.buf) > 65536 {
		w.buf = nil
		return
	}
	w.buf = w.buf[:0]
	writerPool.Put(w)
}
