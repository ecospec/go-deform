package ast

import (
	"maps"
	"strconv"
	"strings"
	"sync"
)

var writerPool = sync.Pool{New: func() any {
	return &Writer{buf: make([]byte, 0, 256)}
}}

// Writer belongs to one compilation. Register all tables before emitting columns.
type Writer struct {
	buf             []byte
	args            []any
	dialect         DialectSpec
	tables          map[string]tableSchemas
	unqualifiedCols bool
	err             error
	// SchemaOverride supplies a default for tables with no explicit schema.
	SchemaOverride string
}

type tableSchemas struct {
	schema    string
	collision bool
}

func (w *Writer) Dialect() DialectSpec { return w.dialect }
func (w *Writer) WriteString(s string) { w.buf = append(w.buf, s...) }
func (w *Writer) WriteInt(n int)       { w.buf = strconv.AppendInt(w.buf, int64(n), 10) }
func (w *Writer) WriteByte(b byte) error {
	w.buf = append(w.buf, b)
	return nil
}

// Emitters record child failures with Append or Check instead of returning at
// every step; Compile reports the first recorded error and discards the output.
func (w *Writer) Append(n Node) { w.Check(n.AppendSQL(w)) }
func (w *Writer) Check(err error) {
	if err != nil && w.err == nil {
		w.err = err
	}
}
func (w *Writer) Err() error { return w.err }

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

// ResolveTableSchema applies the spec's 3-tier schema precedence:
// InSchema (SchemaExplicit) > client.WithSchema (SchemaOverride) > Meta schema.
func (w *Writer) ResolveTableSchema(ident TableIdent) string {
	if ident.SchemaExplicit {
		return ident.Schema
	}
	if w.SchemaOverride != "" {
		return w.SchemaOverride
	}
	return ident.Schema
}

// WriteTableIdent emits a table reference using 3-tier schema precedence.
func (w *Writer) WriteTableIdent(ident TableIdent) {
	schema := w.ResolveTableSchema(ident)
	prev := w.SchemaOverride
	w.SchemaOverride = ""
	w.dialect.WriteTableRef(w, schema, ident.Name, ident.Alias)
	w.SchemaOverride = prev
}

// PushScope isolates inner table registrations from leaking outward while
// inheriting outer scope collisions for correlated subqueries.
func (w *Writer) PushScope() func() {
	prev := w.tables
	prevUnqual := w.unqualifiedCols
	w.tables = maps.Clone(prev)
	w.unqualifiedCols = false
	return func() {
		w.tables = prev
		w.unqualifiedCols = prevUnqual
	}
}

// PushUnqualifiedColumns forces column references in the current clause (such
// as SQLite RETURNING) to emit bare column names without table or schema prefixes.
func (w *Writer) PushUnqualifiedColumns() func() {
	prev := w.unqualifiedCols
	w.unqualifiedCols = true
	return func() { w.unqualifiedCols = prev }
}

func (w *Writer) RegisterTable(ident TableIdent) {
	if ident.Alias != "" {
		return
	}
	schema, table := w.dialect.TableQualifier(w.ResolveTableSchema(ident), ident.Name)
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
	if w.unqualifiedCols {
		w.dialect.WriteIdent(w, col)
		return
	}
	if ident.Alias != "" {
		w.dialect.WriteIdent(w, ident.Alias)
	} else {
		schema, table := w.dialect.TableQualifier(w.ResolveTableSchema(ident), ident.Name)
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
	w.Check(root.AppendSQL(w))
	if w.err != nil {
		return "", nil, w.err
	}
	return string(w.buf), w.args, nil
}

func (w *Writer) release() {
	w.args = nil // The returned argument slice belongs to the caller, never the pool.
	w.dialect = nil
	w.SchemaOverride = ""
	w.unqualifiedCols = false
	w.err = nil
	clear(w.tables)
	if cap(w.buf) > 65536 {
		w.buf = nil
		return
	}
	w.buf = w.buf[:0]
	writerPool.Put(w)
}

// WriteQuoted writes ident between q bytes, doubling any embedded q.
func (w *Writer) WriteQuoted(q byte, ident string) {
	w.buf = append(w.buf, q)
	for {
		i := strings.IndexByte(ident, q)
		if i < 0 {
			break
		}
		w.buf = append(append(w.buf, ident[:i+1]...), q)
		ident = ident[i+1:]
	}
	w.buf = append(append(w.buf, ident...), q)
}

// WriteQualifiedTable is the WriteTableRef shared by dialects: the resolved schema
// and name pass through TableQualifier, then an optional alias follows.
func WriteQualifiedTable(w *Writer, d DialectSpec, schema, table, alias string) {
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
