package lite

import (
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

// VirtualTable marks a struct as a virtual table; tag `table:"name"`.
type VirtualTable struct{ deform.UpdatableView }

// IRRelKind says which kind of relation the marker declares.
func (VirtualTable) IRRelKind() ir.RelKind { return ir.RelVirtualTable }

func (VirtualTable) virtual() {}

// AnyVirtualTable is a struct that embeds VirtualTable.
type AnyVirtualTable interface {
	deform.Target
	virtual()
}

// Module is the module of a virtual table with its arguments.
type Module struct{ c ir.Clause }

// NewModule writes USING name (columns, args): the columns come from the model, an argument is constant SQL text.
func NewModule(name string, args ...sqltext.Constant_orUseUnsafeSQL) Module {
	m := Module{db.Clause("USING", db.Name(name))}
	for _, a := range args {
		m = m.with(db.Keyword(string(a)))
	}
	return m
}

func (m Module) with(args ...any) Module {
	m.c.Nodes = append(m.c.Nodes[:len(m.c.Nodes):len(m.c.Nodes)], build.Nodes(args...)...)
	return m
}

// FTS5 writes USING fts5 (columns), with the columns taken from the model.
func FTS5() Module { return NewModule("fts5") }

// Content writes content='t', content_rowid='rowid': the text stays in t and the index holds only words.
func (m Module) Content(t deform.Table, rowid deform.Column) Module {
	return m.with(db.Syntax("content=", t), db.Syntax("content_rowid=", rowid))
}

// Tokenize writes tokenize='spec', such as "unicode61 remove_diacritics 2".
func (m Module) Tokenize(spec string) Module {
	return m.with(db.Syntax("tokenize=", ir.Literal(spec)))
}

// Prefix writes prefix='2 3': indexes for searches by the first ns characters.
func (m Module) Prefix(ns ...int) Module { return m.with(db.Syntax("prefix=", build.Fixed(ns))) }

// NewVirtualTable binds the columns of a model to the virtual table named in its tag.
func NewVirtualTable[S AnyVirtualTable](v S, m Module) S {
	v = deform.NewExternal(v)
	table := ir.OpenRel(v.IRRel()).Of
	table.Options = append(table.Options, m.c)
	return v
}

// CreateVirtualTable writes CREATE VIRTUAL TABLE v USING module (...).
func CreateVirtualTable(v AnyVirtualTable) *deform.CreateStmt {
	return deform.IRCreateFromStmt(db.Stmt("CREATE VIRTUAL TABLE", db.Clause("VIRTUAL TABLE", v)))
}

// DropVirtualTable writes DROP TABLE v.
func DropVirtualTable(v AnyVirtualTable) *deform.DropStmt {
	rel := ir.OpenRel(v.IRRel())
	c := db.Clause("TABLE")
	if rel != nil {
		c.Objs = []*ir.Object{{Kind: ir.ObjectTable, Name: rel.ID.Name, Owner: rel}}
	}
	return deform.IRDropFromStmt(db.Stmt("DROP TABLE", c))
}

// FTSCommand writes INSERT INTO v (v) VALUES (command), such as rebuild or optimize.
func FTSCommand(v AnyVirtualTable, command string) deform.Statement {
	return db.Stmt("INSERT FTS COMMAND", db.Clause("INTO", v, command))
}

// Match writes v MATCH query, with the query language of the module.
func Match(v AnyVirtualTable, query string) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("MATCH", v, query))
}

// MatchText writes v MATCH query for text a user typed: query is the text with every word in double quotes, so no
// character of it is an operator. Text without a word matches nothing; FTS5 itself would report a syntax error.
func MatchText(v AnyVirtualTable, text string) deform.BoolExpr {
	words := strings.Fields(text)
	if len(words) == 0 {
		return deform.False()
	}
	for i, w := range words {
		words[i] = `"` + strings.ReplaceAll(w, `"`, `""`) + `"`
	}
	return Match(v, strings.Join(words, " "))
}

// BM25 writes bm25(v, weights): a smaller number is a better match.
func BM25(v AnyVirtualTable, weights ...float64) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](build.Never(db.Call("bm25", v, build.Values(weights))))
}

// Highlight writes highlight(v, column, open, close): the text of a column with every match marked. Columns count from 0.
func Highlight(v AnyVirtualTable, column int, open, close string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("highlight", v, column, open, close))
}

// Snippet writes snippet(v, column, open, close, ellipsis, tokens): the part of the text with most matches.
// Column -1 lets SQLite choose.
func Snippet(v AnyVirtualTable, column int, open, close, ellipsis string, tokens int) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("snippet", v, column, open, close, ellipsis, tokens))
}
