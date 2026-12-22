package ast

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"unique"
)

var (
	errNilASTNode     = errors.New("deform: nil SQL node")
	errNULIdentByte   = errors.New("deform: identifier cannot contain NUL byte")
	errNULLiteralByte = errors.New("deform: string literal cannot contain NUL byte")
)

var dollarPlaceholders = [65]string{
	"", "$1", "$2", "$3", "$4", "$5", "$6", "$7", "$8",
	"$9", "$10", "$11", "$12", "$13", "$14", "$15", "$16",
	"$17", "$18", "$19", "$20", "$21", "$22", "$23", "$24",
	"$25", "$26", "$27", "$28", "$29", "$30", "$31", "$32",
	"$33", "$34", "$35", "$36", "$37", "$38", "$39", "$40",
	"$41", "$42", "$43", "$44", "$45", "$46", "$47", "$48",
	"$49", "$50", "$51", "$52", "$53", "$54", "$55", "$56",
	"$57", "$58", "$59", "$60", "$61", "$62", "$63", "$64",
}

// WriteDollarPlaceholder writes a PostgreSQL-style $N placeholder.
func WriteDollarPlaceholder(w *Writer, index int) {
	if index > 0 && index < len(dollarPlaceholders) {
		w.buf = append(w.buf, dollarPlaceholders[index]...)
		return
	}
	w.buf = append(w.buf, '$')
	w.buf = strconv.AppendInt(w.buf, int64(index), 10)
}

var writerPool = sync.Pool{New: func() any {
	return &Writer{buf: make([]byte, 0, 256)}
}}

// Writer belongs to one compilation. Register all tables before emitting columns.
type Writer struct {
	buf               []byte
	args              []any
	dialect           DialectSpec
	quoteChar         byte
	placeholderStyle  PlaceholderStyle
	identityQualifier bool
	normalizer        ArgNormalizer
	tables            []tableEntry // scope stack; the last entry for a name wins
	unqualifiedCols   bool
	hasCollision      bool
	detached          bool
	err               error
	gen               uint32 // bumped whenever column qualification may change
	ref               refCache
	// SchemaOverride supplies a default for tables with no explicit schema.
	SchemaOverride string
	// ColumnsInferred tells the next SELECT that its column types come from an
	// INSERT target or a preceding set operand; the SELECT clears it on entry.
	ColumnsInferred bool
}

// refCache remembers where the previous column's table qualifier was written,
// so consecutive columns of one table copy those bytes instead of re-resolving.
type refCache struct {
	handle     unique.Handle[TableIdent]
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
	hasCollision    bool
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
func (w *Writer) Append(n Node) {
	if n == nil {
		w.Check(errNilASTNode)
		return
	}
	w.Check(n.AppendSQL(w))
}
func (w *Writer) Check(err error) {
	if err != nil && w.err == nil {
		w.err = err
	}
}
func (w *Writer) Err() error { return w.err }

// Detached reports whether CompileDetached is rendering outside a statement.
func (w *Writer) Detached() bool { return w.detached }

// DiscardAfter runs fn inside the writer's active dialect and table scope, keeps
// any recorded error, and rolls back emitted SQL bytes and bound arguments.
func (w *Writer) DiscardAfter(fn func() error) error {
	bufLen, argsLen := len(w.buf), len(w.args)
	hadErr := w.err != nil
	err := fn()
	w.Check(err)
	if w.err != nil && !hadErr {
		return w.err
	}
	w.buf = w.buf[:bufLen]
	clear(w.args[argsLen:])
	w.args = w.args[:argsLen]
	w.ref = refCache{}
	return err
}

func (w *Writer) AddArg(v any) {
	if w.normalizer != nil {
		v = w.normalizer.NormalizeArg(v)
	}
	w.args = append(w.args, v)
	switch w.placeholderStyle {
	case PlaceholderDollar:
		n := len(w.args)
		if n < len(dollarPlaceholders) {
			w.buf = append(w.buf, dollarPlaceholders[n]...)
			return
		}
		w.buf = append(w.buf, '$')
		w.buf = strconv.AppendInt(w.buf, int64(n), 10)
	case PlaceholderQuestion:
		w.buf = append(w.buf, '?')
	default:
		w.dialect.WritePlaceholder(w, len(w.args))
	}
}

func (w *Writer) writeIdent(ident string) {
	if w.quoteChar != 0 {
		w.WriteQuoted(w.quoteChar, ident)
		return
	}
	w.dialect.WriteIdent(w, ident)
}

// WriteValidatedIdent writes a pre-validated identifier (guaranteed NUL-free).
func (w *Writer) WriteValidatedIdent(ident string) {
	if w.quoteChar != 0 {
		w.WriteValidatedQuoted(w.quoteChar, ident)
		return
	}
	w.dialect.WriteIdent(w, ident)
}

// WritePreQuoted writes a pre-quoted identifier matching the active dialect's
// quote character, falling back to WriteIdent if unavailable.
func (w *Writer) WritePreQuoted(raw, quotedDouble, quotedBacktick string) {
	switch w.quoteChar {
	case '"':
		if quotedDouble != "" {
			w.buf = append(w.buf, quotedDouble...)
			return
		}
	case '`':
		if quotedBacktick != "" {
			w.buf = append(w.buf, quotedBacktick...)
			return
		}
	}
	w.dialect.WriteIdent(w, raw)
}

func (w *Writer) ResolveSchema(schema string) string {
	if schema != "" {
		return schema
	}
	return w.SchemaOverride
}

// ResolveTableSchema applies the 3-tier schema precedence:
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
	if w.identityQualifier && w.quoteChar != 0 {
		if schema != "" {
			w.WriteQuoted(w.quoteChar, schema)
			w.buf = append(w.buf, '.')
		}
		w.WriteQuoted(w.quoteChar, ident.Name)
		if ident.Alias != "" {
			w.buf = append(w.buf, " AS "...)
			w.WriteQuoted(w.quoteChar, ident.Alias)
		}
		return
	}
	prev := w.SchemaOverride
	w.SchemaOverride = ""
	w.dialect.WriteTableRef(w, schema, ident.Name, ident.Alias)
	w.SchemaOverride = prev
}

// WriteTableIdentFast emits a validated table reference with pre-quoted strings,
// avoiding NUL/quote scans on the hot path while honoring 3-tier schema precedence.
func (w *Writer) WriteTableIdentFast(ident TableIdent, schemaDouble, schemaBacktick, nameDouble, nameBacktick, aliasDouble, aliasBacktick string) {
	schema := w.ResolveTableSchema(ident)
	if w.quoteChar != 0 {
		if w.identityQualifier {
			if schema != "" {
				if ident.SchemaExplicit || w.SchemaOverride == "" {
					w.WritePreQuoted(schema, schemaDouble, schemaBacktick)
				} else {
					w.WriteValidatedQuoted(w.quoteChar, schema)
				}
				w.buf = append(w.buf, '.')
			}
			w.WritePreQuoted(ident.Name, nameDouble, nameBacktick)
			if ident.Alias != "" {
				w.buf = append(w.buf, " AS "...)
				w.WritePreQuoted(ident.Alias, aliasDouble, aliasBacktick)
			}
			return
		}
		qSchema, qTable := w.dialect.TableQualifier(schema, ident.Name)
		if qSchema != "" {
			if qSchema == ident.Schema && (ident.SchemaExplicit || w.SchemaOverride == "") {
				w.WritePreQuoted(qSchema, schemaDouble, schemaBacktick)
			} else {
				w.WriteValidatedQuoted(w.quoteChar, qSchema)
			}
			w.buf = append(w.buf, '.')
		}
		if qTable == ident.Name {
			w.WritePreQuoted(ident.Name, nameDouble, nameBacktick)
		} else {
			w.WriteValidatedQuoted(w.quoteChar, qTable)
		}
		if ident.Alias != "" {
			w.buf = append(w.buf, " AS "...)
			w.WritePreQuoted(ident.Alias, aliasDouble, aliasBacktick)
		}
		return
	}
	prev := w.SchemaOverride
	w.SchemaOverride = ""
	w.dialect.WriteTableRef(w, schema, ident.Name, ident.Alias)
	w.SchemaOverride = prev
}

// PushScope isolates inner table registrations from leaking outward while
// inheriting outer scope collisions for correlated subqueries.
func (w *Writer) PushScope() Scope {
	w.gen++
	prev := Scope{tables: len(w.tables), unqualifiedCols: w.unqualifiedCols, hasCollision: w.hasCollision}
	w.unqualifiedCols = false
	return prev
}

// PopScope drops registrations made since the matching PushScope.
func (w *Writer) PopScope(s Scope) {
	w.gen++
	if len(w.tables) > s.tables {
		clear(w.tables[s.tables:])
		w.tables = w.tables[:s.tables]
	}
	w.unqualifiedCols = s.unqualifiedCols
	w.hasCollision = s.hasCollision
}

// PushUnqualifiedColumns forces column references in the current clause (such
// as SQLite RETURNING) to emit bare column names without table or schema prefixes.
func (w *Writer) PushUnqualifiedColumns() Scope {
	w.gen++
	prev := Scope{tables: len(w.tables), unqualifiedCols: w.unqualifiedCols, hasCollision: w.hasCollision}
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
	schema, table := w.ResolveTableSchema(ident), ident.Name
	if !w.identityQualifier {
		schema, table = w.dialect.TableQualifier(schema, table)
	}
	w.gen++
	if len(w.tables) == 0 {
		w.tables = append(w.tables, tableEntry{name: table, schema: schema})
		return
	}
	seen, ok := w.lookupTable(table)
	switch {
	case !ok:
		w.tables = append(w.tables, tableEntry{name: table, schema: schema})
	case seen.schema != schema && !seen.collision:
		// Shadow rather than mutate so an enclosing scope keeps its own view.
		seen.collision = true
		w.hasCollision = true
		w.tables = append(w.tables, seen)
	}
}

func (w *Writer) writeTableQualifierValidated(ident TableIdent) {
	if ident.Alias != "" {
		w.WriteValidatedIdent(ident.Alias)
	} else {
		schema, table := w.ResolveTableSchema(ident), ident.Name
		if !w.identityQualifier {
			schema, table = w.dialect.TableQualifier(schema, table)
		}
		if schema != "" && (w.hasCollision || w.detached) {
			if seen, _ := w.lookupTable(table); seen.collision || w.detached {
				w.WriteValidatedIdent(schema)
				w.buf = append(w.buf, '.')
			}
		}
		w.WriteValidatedIdent(table)
	}
	w.buf = append(w.buf, '.')
}

func (w *Writer) writeTableQualifier(ident TableIdent) {
	if ident.Alias != "" {
		w.writeIdent(ident.Alias)
	} else {
		schema, table := w.ResolveTableSchema(ident), ident.Name
		if !w.identityQualifier {
			schema, table = w.dialect.TableQualifier(schema, table)
		}
		if schema != "" && (w.hasCollision || w.detached) {
			if seen, _ := w.lookupTable(table); seen.collision || w.detached {
				w.writeIdent(schema)
				w.buf = append(w.buf, '.')
			}
		}
		w.writeIdent(table)
	}
	w.buf = append(w.buf, '.')
}

func (w *Writer) WriteColumnRef(ident TableIdent, col string) {
	if w.unqualifiedCols {
		w.writeIdent(col)
		return
	}
	if c := &w.ref; c.gen == w.gen && c.ident == ident && c.override == w.SchemaOverride && c.end > c.start {
		w.buf = append(w.buf, w.buf[c.start:c.end]...)
	} else {
		start := len(w.buf)
		w.writeTableQualifier(ident)
		*c = refCache{ident: ident, override: w.SchemaOverride, gen: w.gen, start: start, end: len(w.buf)}
	}
	w.writeIdent(col)
}

// WriteColumnRefFast uses the interned table handle for O(1) cache comparison
// and pre-quoted column names to skip identifier scanning on hot paths.
func (w *Writer) WriteColumnRefFast(ident TableIdent, handle unique.Handle[TableIdent], col, quotedDouble, quotedBacktick string) {
	if w.unqualifiedCols {
		w.WritePreQuoted(col, quotedDouble, quotedBacktick)
		return
	}
	var zeroHandle unique.Handle[TableIdent]
	if c := &w.ref; c.gen == w.gen && handle != zeroHandle && c.handle == handle && c.override == w.SchemaOverride && c.end > c.start {
		w.buf = append(w.buf, w.buf[c.start:c.end]...)
	} else {
		start := len(w.buf)
		w.writeTableQualifierValidated(ident)
		*c = refCache{handle: handle, ident: ident, override: w.SchemaOverride, gen: w.gen, start: start, end: len(w.buf)}
	}
	w.WritePreQuoted(col, quotedDouble, quotedBacktick)
}

func Compile(d DialectSpec, root Node) (string, []any, error) {
	return CompileWithSchema(d, "", root)
}

func CompileWithSchema(d DialectSpec, schemaOverride string, root Node) (string, []any, error) {
	return compile(d, schemaOverride, root, false)
}

// CompileDetached renders an expression apart from its statement, so that equal
// output means equal expressions: compiled-query parameters stay symbolic, and
// columns are schema-qualified because no FROM clause registers their tables.
func CompileDetached(d DialectSpec, schemaOverride string, expr Node) (string, []any, error) {
	return compile(d, schemaOverride, expr, true)
}

func compile(d DialectSpec, schemaOverride string, root Node, detached bool) (string, []any, error) {
	if schemaOverride != "" && strings.IndexByte(schemaOverride, 0) >= 0 {
		return "", nil, errNULIdentByte
	}
	w := writerPool.Get().(*Writer)
	w.dialect = d
	if fast, ok := d.(DialectFast); ok {
		w.quoteChar = fast.QuoteChar()
		w.placeholderStyle = fast.PlaceholderStyle()
		w.identityQualifier = fast.IdentityQualifier()
	}
	if norm, ok := d.(ArgNormalizer); ok {
		w.normalizer = norm
	}
	w.SchemaOverride = schemaOverride
	w.detached = detached
	w.Check(root.AppendSQL(w))
	if w.err != nil {
		err := w.err
		w.release()
		return "", nil, err
	}
	// Arguments accumulate in pooled scratch space; the caller gets an exact copy.
	var args []any
	if len(w.args) > 0 {
		args = make([]any, len(w.args))
		copy(args, w.args)
	}
	sql := string(w.buf)
	w.release()
	return sql, args, nil
}

func (w *Writer) release() {
	clear(w.args)
	w.args = w.args[:0]
	w.dialect = nil
	w.quoteChar = 0
	w.placeholderStyle = PlaceholderCustom
	w.identityQualifier = false
	w.normalizer = nil
	w.SchemaOverride = ""
	w.unqualifiedCols = false
	w.hasCollision = false
	w.detached = false
	w.ColumnsInferred = false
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

// QuoteIdent returns ident wrapped in q bytes, doubling any embedded q.
func QuoteIdent(q byte, ident string) string {
	if strings.IndexByte(ident, q) < 0 {
		b := make([]byte, len(ident)+2)
		b[0] = q
		copy(b[1:], ident)
		b[len(ident)+1] = q
		return string(b)
	}
	var b strings.Builder
	b.Grow(len(ident) + 4)
	b.WriteByte(q)
	for {
		i := strings.IndexByte(ident, q)
		if i < 0 {
			break
		}
		b.WriteString(ident[:i+1])
		b.WriteByte(q)
		ident = ident[i+1:]
	}
	b.WriteString(ident)
	b.WriteByte(q)
	return b.String()
}

// WriteQuoted writes ident between q bytes, doubling any embedded q.
func (w *Writer) WriteQuoted(q byte, ident string) {
	if strings.IndexByte(ident, 0) >= 0 {
		w.Check(errNULIdentByte)
		return
	}
	w.WriteValidatedQuoted(q, ident)
}

// WriteValidatedQuoted writes a pre-validated NUL-free ident between q bytes,
// doubling any embedded q.
func (w *Writer) WriteValidatedQuoted(q byte, ident string) {
	if strings.IndexByte(ident, q) < 0 {
		w.buf = append(w.buf, q)
		w.buf = append(w.buf, ident...)
		w.buf = append(w.buf, q)
		return
	}
	w.writeQuotedEscaped(q, ident)
}

func (w *Writer) writeQuotedEscaped(q byte, ident string) {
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
		w.writeIdent(schema)
		w.buf = append(w.buf, '.')
	}
	w.writeIdent(table)
	if alias != "" {
		w.buf = append(w.buf, " AS "...)
		w.writeIdent(alias)
	}
}

// WriteSingleQuotedLiteral writes s as a single-quoted SQL string literal,
// escaping internal single quotes by doubling them and rejecting NUL bytes.
func WriteSingleQuotedLiteral(w *Writer, s string) error {
	if w == nil {
		return errNilASTNode
	}
	if strings.IndexByte(s, 0) >= 0 {
		return errNULLiteralByte
	}
	w.WriteValidatedQuoted('\'', s)
	return nil
}
