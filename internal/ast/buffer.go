package ast

import (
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
	tables          []tableEntry // scope stack; the last entry for a name wins
	unqualifiedCols bool
	err             error
	gen             uint32 // bumped whenever column qualification may change
	ref             refCache
	// SchemaOverride supplies a default for tables with no explicit schema.
	SchemaOverride string
}

// refCache remembers where the previous column's table qualifier was written,
// so consecutive columns of one table copy those bytes instead of re-resolving.
type refCache struct {
	ident      TableIdent
	override   string
	gen        uint32
	start, end int
}

type tableEntry struct {
	name, schema string
	collision    bool
}

// Scope is the saved state restored by PopScope.
type Scope struct {
	tables          int
	unqualifiedCols bool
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
func (w *Writer) PushScope() Scope {
	w.gen++
	prev := Scope{tables: len(w.tables), unqualifiedCols: w.unqualifiedCols}
	w.unqualifiedCols = false
	return prev
}

// PopScope drops registrations made since the matching PushScope.
func (w *Writer) PopScope(s Scope) {
	w.gen++
	clear(w.tables[s.tables:])
	w.tables = w.tables[:s.tables]
	w.unqualifiedCols = s.unqualifiedCols
}

// PushUnqualifiedColumns forces column references in the current clause (such
// as SQLite RETURNING) to emit bare column names without table or schema prefixes.
func (w *Writer) PushUnqualifiedColumns() Scope {
	w.gen++
	prev := Scope{tables: len(w.tables), unqualifiedCols: w.unqualifiedCols}
	w.unqualifiedCols = true
	return prev
}

// lookupTable finds the innermost registration; case folding conservatively
// also disambiguates case-insensitive dialects.
func (w *Writer) lookupTable(table string) (tableEntry, bool) {
	for i := len(w.tables) - 1; i >= 0; i-- {
		if strings.EqualFold(w.tables[i].name, table) {
			return w.tables[i], true
		}
	}
	return tableEntry{}, false
}

func (w *Writer) RegisterTable(ident TableIdent) {
	if ident.Alias != "" {
		return
	}
	schema, table := w.dialect.TableQualifier(w.ResolveTableSchema(ident), ident.Name)
	seen, ok := w.lookupTable(table)
	w.gen++
	switch {
	case !ok:
		w.tables = append(w.tables, tableEntry{name: table, schema: schema})
	case seen.schema != schema && !seen.collision:
		// Shadow rather than mutate so an enclosing scope keeps its own view.
		seen.collision = true
		w.tables = append(w.tables, seen)
	}
}

func (w *Writer) WriteColumnRef(ident TableIdent, col string) {
	if w.unqualifiedCols {
		w.dialect.WriteIdent(w, col)
		return
	}
	if c := &w.ref; c.gen == w.gen && c.ident == ident && c.override == w.SchemaOverride && c.end > c.start {
		w.buf = append(w.buf, w.buf[c.start:c.end]...)
	} else {
		start := len(w.buf)
		if ident.Alias != "" {
			w.dialect.WriteIdent(w, ident.Alias)
		} else {
			schema, table := w.dialect.TableQualifier(w.ResolveTableSchema(ident), ident.Name)
			if seen, _ := w.lookupTable(table); schema != "" && seen.collision {
				w.dialect.WriteIdent(w, schema)
				w.WriteByte('.')
			}
			w.dialect.WriteIdent(w, table)
		}
		w.WriteByte('.')
		*c = refCache{ident: ident, override: w.SchemaOverride, gen: w.gen, start: start, end: len(w.buf)}
	}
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
	// Arguments accumulate in pooled scratch space; the caller gets an exact copy.
	var args []any
	if len(w.args) > 0 {
		args = make([]any, len(w.args))
		copy(args, w.args)
	}
	return string(w.buf), args, nil
}

func (w *Writer) release() {
	clear(w.args)
	w.args = w.args[:0]
	w.dialect = nil
	w.SchemaOverride = ""
	w.unqualifiedCols = false
	w.err = nil
	w.ref = refCache{}
	clear(w.tables)
	w.tables = w.tables[:0]
	if cap(w.buf) > 65536 || cap(w.args) > 4096 {
		w.buf, w.args = nil, nil // let oversized scratch space be collected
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
