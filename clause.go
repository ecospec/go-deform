package deform

import "github.com/ecospec/go-deform/internal/ir"

// SelectClause is a clause of SELECT only one database has.
type SelectClause interface{ IRSelectClause() ir.OpaqueClause }

// InsertClause is a clause of INSERT only one database has.
type InsertClause interface{ IRInsertClause() ir.OpaqueClause }

// UpdateClause is a clause of UPDATE only one database has.
type UpdateClause interface{ IRUpdateClause() ir.OpaqueClause }

// DeleteClause is a clause of DELETE only one database has.
type DeleteClause interface{ IRDeleteClause() ir.OpaqueClause }

// MergeClause is a clause of MERGE only one database has.
type MergeClause interface{ IRMergeClause() ir.OpaqueClause }

// WriteClause fits INSERT, UPDATE, DELETE and MERGE.
type WriteClause interface {
	InsertClause
	UpdateClause
	DeleteClause
	MergeClause
}

// DDLClause is a clause of a DDL statement only one database has.
type DDLClause interface{ IRDDLClause() ir.OpaqueClause }

func chain[T any](q *SelectQuery[T], cs ...ir.Clause) *SelectQuery[T] {
	return &SelectQuery[T]{q.s.With(cs...)}
}

func relClause(phrase string, ss ...Source) ir.Clause {
	c := ir.Phrase(phrase)
	for _, s := range ss {
		c.Rels = append(c.Rels, ir.OpenRel(s.IRRel()))
	}
	return c
}

func joinClause(phrase string, s Source, on BoolExpr) ir.Clause {
	c := relClause(phrase, s)
	c.Nodes = []*ir.Node{on.n}
	return c
}

func usingClause(phrase string, s Source, cols []Column) ir.Clause {
	c := relClause(phrase, s)
	c.Phrase += " USING"
	c.Nodes = ir.NodesOf(cols...)
	return c
}

func nodeClause[N Node](phrase string, ns ...N) ir.Clause {
	c := ir.Phrase(phrase)
	c.Nodes = ir.NodesOf(ns...)
	return c
}

func valueClause(phrase string, v any) ir.Clause {
	c := ir.Phrase(phrase)
	c.Nodes = []*ir.Node{ir.Param(v)}
	return c
}

func nameClause(phrase, name string) ir.Clause {
	c := ir.Phrase(phrase)
	n := ir.NewNode(ir.OpIdent, ir.NullNever)
	n.SetVal([]string{name})
	c.Nodes = []*ir.Node{n}
	return c
}

func objClause(phrase string, objs ...*ir.Object) ir.Clause {
	c := ir.Phrase(phrase)
	c.Objs = objs
	return c
}

func windowClause(ws []*WindowDef) ir.Clause {
	c := ir.Phrase("WINDOW")
	for _, w := range ws {
		c.Nodes = append(c.Nodes, named(ir.OpWindow, w.name, w.spec.parts...))
	}
	return c
}

func selectClauses(cs []SelectClause) []ir.Clause { return bridged(cs, SelectClause.IRSelectClause) }
func insertClauses(cs []InsertClause) []ir.Clause { return bridged(cs, InsertClause.IRInsertClause) }
func updateClauses(cs []UpdateClause) []ir.Clause { return bridged(cs, UpdateClause.IRUpdateClause) }
func deleteClauses(cs []DeleteClause) []ir.Clause { return bridged(cs, DeleteClause.IRDeleteClause) }
func ddlClauses(cs []DDLClause) []ir.Clause       { return bridged(cs, DDLClause.IRDDLClause) }

func bridged[C any](cs []C, read func(C) ir.OpaqueClause) []ir.Clause {
	out := make([]ir.Clause, len(cs))
	for i, c := range cs {
		out[i] = ir.OpenClause(read(c))
	}
	return out
}

func setOperation(form ir.FormID, a, b *ir.Stmt) *ir.Stmt {
	return &ir.Stmt{Form: form, Clauses: []ir.Clause{{DBs: ir.AllDatabases, Stmts: []*ir.Stmt{a, b}}}, Proj: a.Proj, Attr: a.Attr, Client: a.Client}
}

func allowUnscoped(s *ir.Stmt, ts []Source) *ir.Stmt {
	return s.Edit(func(a *ir.Attrs) {
		a.AllowUnscoped = append(a.AllowUnscoped[:len(a.AllowUnscoped):len(a.AllowUnscoped)], relClause("", ts...).Rels...)
	})
}
