package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// The functions in this file stand in FROM. shape is a struct that embeds deform.Derived; its fields
// name the output columns in order.

// RecordTable writes call AS name (column type, ...), for a function that returns record: dblink,
// jsonb_to_recordset. A function that declares its columns takes deform.FuncTable; PostgreSQL rejects the
// types there.
func RecordTable[S deform.Shape](name string, shape S, call deform.Node) S {
	return deform.FuncTable(name, shape, db.Postfix("AS RECORD", call))
}

// UnnestTable writes unnest(arrays) AS name (columns): one row per position, one column per array.
func UnnestTable[S deform.Shape](name string, shape S, arrays ...deform.Node) S {
	return deform.FuncTable(name, shape, db.CallRows("UNNEST", build.List(arrays)))
}

// UnnestWithOrdinality writes unnest(arrays) WITH ORDINALITY AS name (columns); the last column counts from 1.
func UnnestWithOrdinality[S deform.Shape](name string, shape S, arrays ...deform.Node) S {
	return deform.FuncTable(name, shape, db.Postfix("WITH ORDINALITY", db.CallRows("UNNEST", build.List(arrays))))
}

// GenerateSeriesTable writes generate_series(start, stop, step) AS name (column).
func GenerateSeriesTable[S deform.Shape](name string, shape S, start, stop deform.Node, step ...deform.Node) S {
	return deform.FuncTable(name, shape, db.CallRows("GENERATE_SERIES", start, stop, build.List(step)))
}

// GenerateSubscriptsTable writes generate_subscripts(arr, dim, reverse) AS name (column).
func GenerateSubscriptsTable[S deform.Shape](name string, shape S, arr, dim deform.Node, reverse ...deform.Expr[bool]) S {
	return deform.FuncTable(name, shape, db.CallRows("GENERATE_SUBSCRIPTS", arr, dim, build.List(reverse)))
}

// RowsFrom writes ROWS FROM (funcs) AS name (columns): the functions side by side.
func RowsFrom[S deform.Shape](name string, shape S, funcs ...deform.Node) S {
	return deform.FuncTable(name, shape, db.Call("ROWS FROM", build.List(funcs)))
}

// JSONTable writes JSON_TABLE(context, path COLUMNS (...)) AS name. args are JSONTableColumn and
// SQLJSONOption values; the fields of shape read the columns by name.
func JSONTable[S deform.Shape](name string, shape S, context deform.Node, path string, args ...any) S {
	var cols []JSONTableColumn
	var rest []any
	for _, a := range args {
		if c, ok := a.(JSONTableColumn); ok {
			cols = append(cols, c)
			continue
		}
		rest = append(rest, a)
	}
	return deform.FuncTable(name, shape, db.Syntax("JSON_TABLE", context, ir.Literal(path), jsonColumns(cols), sqlJSONArgs(rest)))
}

// XMLTable writes XMLTABLE(rowXPath PASSING xml COLUMNS cols) AS name; the fields of shape read the columns by name.
func XMLTable[S deform.Shape](name string, shape S, rowXPath string, xml deform.Node, cols []XMLTableColumn, opts ...XMLTableOption) S {
	nodes := make([]*ir.Node, len(cols))
	for i, c := range cols {
		nodes[i] = c.n
	}
	return deform.FuncTable(name, shape, db.Syntax("XMLTABLE", ir.Literal(rowXPath), db.Keyword("PASSING"), xml, collect(opts), db.Call("COLUMNS", nodes)))
}
