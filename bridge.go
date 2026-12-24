package deform

// The functions that start with IR build values for the packages pg, my, lite and fn. Their arguments are types of
// internal/ir, so no other module can call them.

import (
	"strings"

	"github.com/ecospec/go-deform/internal/ir"
)

// ExprFromNode reads a node as an expression that is never NULL.
func ExprFromNode[T any](n Node) ScalarExpr[T] { return ScalarExpr[T]{typedNode[T](n)} }

// IRNullExprFromNode reads a node as an expression that can be NULL.
func IRNullExprFromNode[T any](n Node) NullScalarExpr[T] { return NullScalarExpr[T]{typedNode[T](n)} }

// BoolFromNode reads a node as a condition.
func BoolFromNode(n Node) BoolExpr { return BoolExpr{ir.NodeOf(n)} }

// OrderFromNode writes n dir nulls, e.g. n DESC NULLS LAST.
func OrderFromNode(n Node, dir, nulls string) OrderExpr {
	o := OrderExpr{ir.NodeOf(n)}
	switch strings.ToUpper(dir) {
	case "ASC":
		o = order(ir.OpAsc, o.n)
	case "DESC":
		o = order(ir.OpDesc, o.n)
	}
	switch strings.ToUpper(nulls) {
	case "NULLS FIRST":
		o = o.NullsFirst()
	case "NULLS LAST":
		o = o.NullsLast()
	}
	return o
}

// NewAggExpr writes the aggregate name(args), never NULL.
func NewAggExpr[T any](name string, args ...Node) AggExpr[T] {
	n := ir.NewCall(ir.AllDatabases, name, ir.NullNever, ir.NodesOf(args...)...)
	n.SetFlag(ir.FlagAggregate)
	return AggExpr[T]{ExprFromNode[T](n)}
}

// IRAggFromNode reads a node as an aggregate that is never NULL, such as COUNT(*).
func IRAggFromNode[T any](n Node) AggExpr[T] { return AggExpr[T]{ExprFromNode[T](n)} }

// IRNullAggFromNode reads a node as an aggregate that is NULL for an empty group.
func IRNullAggFromNode[T any](n Node) NullAggExpr[T] { return NullAggExpr[T]{IRNullExprFromNode[T](n)} }

// WindowFuncFromNode reads a node as a window function; Over must follow.
func WindowFuncFromNode[T any](n Node) WindowFuncExpr[T] { return WindowFuncExpr[T]{typedNode[T](n)} }

// IRNullWindowFuncFromNode reads a node as a window function that can be NULL.
func IRNullWindowFuncFromNode[T any](n Node) NullWindowFuncExpr[T] {
	return NullWindowFuncExpr[T]{typedNode[T](n)}
}

// IRModifySource attaches a phrase to this reference of s and keeps its Go type.
func IRModifySource[S Source](s S, m ir.OpaqueModifier) S {
	r := relOf(s)
	return rebind(s, r.With(ir.OpenModifier(m)))
}

// IRCreateFromStmt reads a statement as a CREATE statement of a satellite package.
func IRCreateFromStmt(s Statement) *CreateStmt { return &CreateStmt{ir.OpenStmt(s.IRStmt())} }

// IRDropFromStmt reads a statement as a DROP statement of a satellite package.
func IRDropFromStmt(s Statement) *DropStmt { return &DropStmt{ir.OpenStmt(s.IRStmt())} }

// IRRowsFromStmt reads the rows of a statement of a satellite package with fn. The result has no All of its own,
// because no client is attached to it: db.All, db.One and db.Iter take it.
func IRRowsFromStmt[T any](s Statement, fn func(*Row) T) RowsOf[T] {
	return returning(ir.OpenStmt(s.IRStmt()), fn)
}

// typedNode gives a node the type record of T without touching a shared one.
func typedNode[T any](n Node) *ir.Node {
	src := ir.NodeOf(n)
	if src == nil || src.Type() != nil {
		return src
	}
	c := src.Clone()
	c.SetType(typeRecord[T]())
	return c
}
