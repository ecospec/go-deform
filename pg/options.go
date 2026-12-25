package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// words collects the keywords and operands an option adds.
type words struct{ nodes []*ir.Node }

func (w *words) add(args ...any) { w.nodes = append(w.nodes, build.Nodes(args...)...) }

func collect[O ~func(*words)](opts []O) []*ir.Node {
	w := &words{}
	for _, opt := range opts {
		opt(w)
	}
	return w.nodes
}

func keywords(text string, args ...any) func(*words) {
	return func(w *words) { w.add(append([]any{db.Keyword(text)}, args...)...) }
}

// IntervalArg is one named argument of make_interval.
type IntervalArg struct{ n *ir.Node }

func intervalArgs(args []IntervalArg) []*ir.Node {
	nodes := make([]*ir.Node, len(args))
	for i, a := range args {
		nodes[i] = a.n
	}
	return nodes
}

func intervalIntArg(param string, v any) IntervalArg {
	nodes := build.Nodes(v)
	var n *ir.Node
	if len(nodes) > 0 {
		n = nodes[0]
	}
	if n != nil && (n.Type() == nil || n.Type().Names[0] != "integer") {
		cast := ir.NewNode(ir.OpCast, ir.NullIfAnyArg, n)
		cast.SetType(&ir.TypeRecord{Names: [3]string{"integer", "SIGNED", "INTEGER"}, Kind: ir.KindNumber})
		n = cast
	}
	return IntervalArg{db.Prefix(param, n)}
}

// IntervalYears writes years => v.
func IntervalYears(v any) IntervalArg { return intervalIntArg("years =>", v) }

// IntervalMonths writes months => v.
func IntervalMonths(v any) IntervalArg { return intervalIntArg("months =>", v) }

// IntervalWeeks writes weeks => v.
func IntervalWeeks(v any) IntervalArg { return intervalIntArg("weeks =>", v) }

// IntervalDays writes days => v.
func IntervalDays(v any) IntervalArg { return intervalIntArg("days =>", v) }

// IntervalHours writes hours => v.
func IntervalHours(v any) IntervalArg { return intervalIntArg("hours =>", v) }

// IntervalMins writes mins => v.
func IntervalMins(v any) IntervalArg { return intervalIntArg("mins =>", v) }

// IntervalSecs writes secs => v.
func IntervalSecs(v any) IntervalArg { return IntervalArg{db.Prefix("secs =>", v)} }

// IsJSONOption is a phrase of IS JSON.
type IsJSONOption func(*words)

func isJSONWords(opts []IsJSONOption) []*ir.Node { return collect(opts) }

// IsJSONNot writes IS NOT JSON.
func IsJSONNot() IsJSONOption { return keywords("NOT") }

// IsJSONValue writes VALUE.
func IsJSONValue() IsJSONOption { return keywords("VALUE") }

// IsJSONArray writes ARRAY.
func IsJSONArray() IsJSONOption { return keywords("ARRAY") }

// IsJSONObject writes OBJECT.
func IsJSONObject() IsJSONOption { return keywords("OBJECT") }

// IsJSONScalar writes SCALAR.
func IsJSONScalar() IsJSONOption { return keywords("SCALAR") }

// IsJSONWithUniqueKeys writes WITH UNIQUE KEYS.
func IsJSONWithUniqueKeys() IsJSONOption { return keywords("WITH UNIQUE KEYS") }

// IsJSONWithoutUniqueKeys writes WITHOUT UNIQUE KEYS.
func IsJSONWithoutUniqueKeys() IsJSONOption { return keywords("WITHOUT UNIQUE KEYS") }

// SQLJSONOption is a phrase of the SQL/JSON functions and of JSON_TABLE.
type SQLJSONOption func(*words)

func sqlJSONNodes(opts []SQLJSONOption) []*ir.Node { return collect(opts) }

// sqlJSONArgs takes values, expressions, pairs and options in the order they are written.
func sqlJSONArgs(args []any) []*ir.Node {
	w := &words{}
	for _, a := range args {
		switch x := a.(type) {
		case SQLJSONOption:
			x(w)
		case JSONPair:
			w.add(x.Key, db.Keyword(":"), x.Val)
		default:
			w.add(a)
		}
	}
	return w.nodes
}

// JSONPassing writes PASSING val AS name.
func JSONPassing(name string, val any) SQLJSONOption {
	return keywords("PASSING", val, db.Keyword("AS"), db.Name(name))
}

// JSONReturning writes RETURNING pgType.
func JSONReturning(pgType Type) SQLJSONOption { return keywords("RETURNING " + string(pgType)) }

// JSONNullOnNull writes NULL ON NULL.
func JSONNullOnNull() SQLJSONOption { return keywords("NULL ON NULL") }

// JSONAbsentOnNull writes ABSENT ON NULL.
func JSONAbsentOnNull() SQLJSONOption { return keywords("ABSENT ON NULL") }

// JSONWithUniqueKeys writes WITH UNIQUE KEYS.
func JSONWithUniqueKeys() SQLJSONOption { return keywords("WITH UNIQUE KEYS") }

// JSONWithoutUniqueKeys writes WITHOUT UNIQUE KEYS.
func JSONWithoutUniqueKeys() SQLJSONOption { return keywords("WITHOUT UNIQUE KEYS") }

// JSONWrapper writes the wrapper phrase of JSON_QUERY, such as WITH CONDITIONAL WRAPPER.
func JSONWrapper(wrapper string) SQLJSONOption { return keywords(wrapper) }

// JSONQuotes writes KEEP QUOTES or OMIT QUOTES.
func JSONQuotes(quotes string) SQLJSONOption { return keywords(quotes) }

// JSONOnEmpty writes behavior ON EMPTY; DEFAULT takes one value.
func JSONOnEmpty(behavior string, def ...any) SQLJSONOption {
	return keywords(behavior, append(def[:len(def):len(def)], db.Keyword("ON EMPTY"))...)
}

// JSONOnError writes behavior ON ERROR; DEFAULT takes one value.
func JSONOnError(behavior string, def ...any) SQLJSONOption {
	return keywords(behavior, append(def[:len(def):len(def)], db.Keyword("ON ERROR"))...)
}

// JSONPair is one key: value of JSONObject.
type JSONPair struct{ Key, Val deform.Node }

// JSONKV writes key: val.
func JSONKV(key, val deform.Node) JSONPair { return JSONPair{key, val} }

// JTPath writes PATH path.
func JTPath(path string) SQLJSONOption { return keywords("PATH", ir.Literal(path)) }

// JSONTableColumn is one column of JSON_TABLE.
type JSONTableColumn struct{ n *ir.Node }

// JTForOrdinality writes colName FOR ORDINALITY.
func JTForOrdinality(colName string) JSONTableColumn {
	return JSONTableColumn{db.Syntax("", db.Name(colName), db.Keyword("FOR ORDINALITY"))}
}

// JTColumn writes colName pgType opts.
func JTColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn {
	return JSONTableColumn{db.Syntax("", db.Name(colName), db.Keyword(string(pgType)), collect(opts))}
}

// JTExistsColumn writes colName pgType EXISTS opts.
func JTExistsColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn {
	return JSONTableColumn{db.Syntax("", db.Name(colName), db.Keyword(string(pgType)+" EXISTS"), collect(opts))}
}

// JTNested writes NESTED PATH path COLUMNS (cols).
func JTNested(path string, cols ...JSONTableColumn) JSONTableColumn {
	return JSONTableColumn{db.Syntax("NESTED PATH", ir.Literal(path), jsonColumns(cols))}
}

func jsonColumns(cols []JSONTableColumn) *ir.Node {
	nodes := make([]*ir.Node, len(cols))
	for i, c := range cols {
		nodes[i] = c.n
	}
	return db.Call("COLUMNS", nodes)
}

// XMLAttr is one attribute of XMLELEMENT or one element of XMLFOREST.
type XMLAttr struct {
	Name string
	Val  deform.Node
}

func xmlAttrs(attrs []XMLAttr) []*ir.Node {
	nodes := make([]*ir.Node, len(attrs))
	for i, a := range attrs {
		nodes[i] = db.Syntax("", a.Val, db.Keyword("AS"), db.Name(a.Name))
	}
	return nodes
}

// XMLTableColOption is a phrase of one XMLTABLE column.
type XMLTableColOption func(*words)

// XMLColDefault writes DEFAULT val.
func XMLColDefault(val any) XMLTableColOption { return keywords("DEFAULT", val) }

// XMLColNotNull writes NOT NULL.
func XMLColNotNull() XMLTableColOption { return keywords("NOT NULL") }

// XMLColNull writes NULL.
func XMLColNull() XMLTableColOption { return keywords("NULL") }

// XMLColByRef writes BY REF.
func XMLColByRef() XMLTableColOption { return keywords("BY REF") }

// XMLColByValue writes BY VALUE.
func XMLColByValue() XMLTableColOption { return keywords("BY VALUE") }

// XMLTableColumn is one column of XMLTABLE.
type XMLTableColumn struct{ n *ir.Node }

// XMLTableOrdinality writes name FOR ORDINALITY.
func XMLTableOrdinality(name string) XMLTableColumn {
	return XMLTableColumn{db.Syntax("", db.Name(name), db.Keyword("FOR ORDINALITY"))}
}

// XMLTableCol writes name pgType PATH path opts.
func XMLTableCol(name string, pgType Type, path string, opts ...XMLTableColOption) XMLTableColumn {
	return XMLTableColumn{db.Syntax("", db.Name(name), db.Keyword(string(pgType)+" PATH"), ir.Literal(path), collect(opts))}
}

// XMLTableOption is a phrase of XMLTABLE.
type XMLTableOption func(*words)

// XMLNamespace writes uri AS prefix inside XMLNAMESPACES.
func XMLNamespace(uri, prefix string) XMLTableOption {
	return keywords("XMLNAMESPACES", ir.Literal(uri), db.Keyword("AS"), db.Name(prefix))
}

// XMLDefaultNamespace writes DEFAULT uri inside XMLNAMESPACES.
func XMLDefaultNamespace(uri string) XMLTableOption {
	return keywords("XMLNAMESPACES DEFAULT", ir.Literal(uri))
}

// XMLPassing writes PASSING val.
func XMLPassing(val any) XMLTableOption { return keywords("PASSING", val) }

// XMLPassingByRef writes PASSING BY REF.
func XMLPassingByRef() XMLTableOption { return keywords("PASSING BY REF") }

// XMLPassingByValue writes PASSING BY VALUE.
func XMLPassingByValue() XMLTableOption { return keywords("PASSING BY VALUE") }
