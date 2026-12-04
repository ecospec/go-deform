package deform

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

// NoOpCond is an absent condition, omitted by boolean combinators and WHERE.
type NoOpCond struct{}

func (NoOpCond) boolNode()                   {}
func (NoOpCond) AppendSQL(*ast.Writer) error { return nil }
func isNoOp(cond BoolExpr) bool {
	switch cond.(type) {
	case nil, NoOpCond, *NoOpCond:
		return true
	default:
		return false
	}
}

type staticSQL string

func (s staticSQL) AppendSQL(w *ast.Writer) error { w.WriteString(string(s)); return nil }

type staticBoolSQL string

func (staticBoolSQL) boolNode()                       {}
func (s staticBoolSQL) AppendSQL(w *ast.Writer) error { w.WriteString(string(s)); return nil }

// Raw fragments need grouping when used as operands, but interpolate verbatim.
func appendOperand(w *ast.Writer, node ast.Node) error {
	switch n := node.(type) {
	case *columnMeta:
		if n == nil {
			return nil
		}
		if n.override != nil {
			return appendOperand(w, n.override)
		}
		w.WriteColumnRefFast(n.ident, n.handle, n.name, n.quotedDouble, n.quotedBacktick)
		return nil
	case *cmpValNode:
		return n.AppendSQL(w)
	case *cmpNode:
		return n.AppendSQL(w)
	case *cond2Node:
		return n.AppendSQL(w)
	case *cond3Node:
		return n.AppendSQL(w)
	case rawNode:
		return n.appendOperandSQL(w)
	}
	if operand, ok := node.(interface{ appendOperandSQL(*ast.Writer) error }); ok {
		return operand.appendOperandSQL(w)
	}
	return node.AppendSQL(w)
}

type cmpNode struct {
	lhs ast.Node
	op  string
	rhs ast.Node
}

func (*cmpNode) boolNode() {}
func (n *cmpNode) AppendSQL(w *ast.Writer) error {
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	return appendOperand(w, n.rhs)
}

type cmpValNode struct {
	lhs ast.Node
	op  string
	val any
}

func (*cmpValNode) boolNode() {}
func (n *cmpValNode) AppendSQL(w *ast.Writer) error {
	w.Check(appendOperand(w, n.lhs))
	w.WriteString(n.op)
	w.AddArg(n.val)
	return nil
}

func compare(lhs ast.Node, op string, rhs ast.Node) BoolExpr {
	return &cmpNode{lhs: lhs, op: op, rhs: rhs}
}

func compareVal(lhs ast.Node, op string, val any) BoolExpr {
	return &cmpValNode{lhs: lhs, op: op, val: val}
}

type cond2Node struct {
	op   string
	a, b BoolExpr
}

func (*cond2Node) boolNode() {}
func (n *cond2Node) AppendSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Check(appendOperand(w, n.a))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.b))
	w.WriteByte(')')
	return nil
}

type cond3Node struct {
	op      string
	a, b, c BoolExpr
}

func (*cond3Node) boolNode() {}
func (n *cond3Node) AppendSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Check(appendOperand(w, n.a))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.b))
	w.WriteString(n.op)
	w.Check(appendOperand(w, n.c))
	w.WriteByte(')')
	return nil
}

type condListNode struct {
	op    string
	conds []BoolExpr
}

func (*condListNode) boolNode() {}
func (n *condListNode) AppendSQL(w *ast.Writer) error {
	w.WriteByte('(')
	for i, c := range n.conds {
		if i > 0 {
			w.WriteString(n.op)
		}
		w.Check(appendOperand(w, c))
	}
	w.WriteByte(')')
	return nil
}

func combineCond(op string, a, b BoolExpr) BoolExpr {
	if isNoOp(a) {
		if isNoOp(b) {
			return NoOpCond{}
		}
		return b
	}
	if isNoOp(b) {
		return a
	}
	return &cond2Node{op: op, a: a, b: b}
}

func And(conds ...BoolExpr) BoolExpr { return joinConditions(" AND ", conds) }
func Or(conds ...BoolExpr) BoolExpr  { return joinConditions(" OR ", conds) }
func joinConditions(op string, conds []BoolExpr) BoolExpr {
	var c0, c1, c2 BoolExpr
	n := 0
	for _, c := range conds {
		if isNoOp(c) {
			continue
		}
		switch n {
		case 0:
			c0 = c
		case 1:
			c1 = c
		case 2:
			c2 = c
		}
		n++
	}
	switch n {
	case 0:
		return NoOpCond{}
	case 1:
		return c0
	case 2:
		return &cond2Node{op: op, a: c0, b: c1}
	case 3:
		return &cond3Node{op: op, a: c0, b: c1, c: c2}
	}
	filtered := make([]BoolExpr, 0, n)
	for _, c := range conds {
		if !isNoOp(c) {
			filtered = append(filtered, c)
		}
	}
	return &condListNode{op: op, conds: filtered}
}

type notNode struct{ cond BoolExpr }

func (*notNode) boolNode() {}
func (n *notNode) AppendSQL(w *ast.Writer) error {
	w.WriteString("NOT (")
	w.Append(n.cond)
	w.WriteByte(')')
	return nil
}

func Not(cond BoolExpr) BoolExpr {
	if isNoOp(cond) {
		return NoOpCond{}
	}
	return &notNode{cond: cond}
}

func True() BoolExpr  { return staticBoolSQL("1 = 1") }
func False() BoolExpr { return staticBoolSQL("1 = 0") }

type argNode struct{ val any }

func (a *argNode) AppendSQL(w *ast.Writer) error { w.AddArg(a.val); return nil }

func Val[V any](v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: &argNode{val: v}}
}

type coalesceNode struct{ args []ast.Node }

func (c coalesceNode) AppendSQL(w *ast.Writer) error {
	if len(c.args) == 0 {
		return fmt.Errorf("deform: COALESCE requires an expression")
	}
	return callNode{name: "COALESCE", args: c.args}.AppendSQL(w)
}

func Coalesce[V any](exprs ...Expr[V]) ScalarExpr[V] {
	nodes := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		nodes[i] = e
	}
	return ScalarExpr[V]{node: coalesceNode{args: nodes}}
}
func CoalesceVal[V any](expr Expr[V], fallback V) ScalarExpr[V] { return Coalesce(expr, Val(fallback)) }
func NullIf[V any](lhs, rhs Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: callNode{name: "NULLIF", args: []ast.Node{lhs, rhs}}}
}
func CastFloat[V any](expr Expr[V]) ScalarExpr[float64] {
	return ScalarExpr[float64]{node: castNode{expr: expr, pg: "DOUBLE PRECISION", my: "DOUBLE", sq: "REAL"}}
}
func CastInt[V any](expr Expr[V]) ScalarExpr[int64] {
	return ScalarExpr[int64]{node: castNode{expr: expr, pg: "BIGINT", my: "SIGNED", sq: "INTEGER"}}
}
func CastText[V any](expr Expr[V]) ScalarExpr[string] {
	return ScalarExpr[string]{node: castNode{expr: expr, pg: "TEXT", my: "CHAR", sq: "TEXT"}}
}

type callNode struct {
	name string
	args []ast.Node
}

func (c callNode) AppendSQL(w *ast.Writer) error {
	w.WriteString(c.name)
	w.WriteByte('(')
	for i, e := range c.args {
		if i > 0 {
			w.WriteString(", ")
		}
		w.Append(e)
	}
	w.WriteByte(')')
	return nil
}

type castNode struct {
	expr       ast.Node
	pg, my, sq string
}

func (c castNode) AppendSQL(w *ast.Writer) error {
	w.WriteString("CAST(")
	w.Append(c.expr)
	typ := c.pg
	switch w.Dialect().Name() {
	case "mysql":
		typ = c.my
	case "sqlite":
		typ = c.sq
	}
	w.WriteString(" AS ")
	w.WriteString(typ)
	w.WriteByte(')')
	return nil
}

type caseBranch[V any] struct {
	cond BoolExpr
	then Expr[V]
}

// CaseBuilder is immutable: When returns an independent branch of the CASE.
type CaseBuilder[V any] struct{ branches []caseBranch[V] }

type caseNode[V any] struct {
	branches  []caseBranch[V]
	otherwise Expr[V]
}

func (c *caseNode[V]) AppendSQL(w *ast.Writer) error {
	w.WriteString("CASE")
	for _, branch := range c.branches {
		w.WriteString(" WHEN ")
		cond := branch.cond
		if isNoOp(cond) {
			cond = True()
		}
		w.Append(cond)
		w.WriteString(" THEN ")
		w.Append(branch.then)
	}
	if c.otherwise != nil {
		w.WriteString(" ELSE ")
		w.Append(c.otherwise)
	}
	w.WriteString(" END")
	return nil
}

func When[V any](cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	return &CaseBuilder[V]{branches: []caseBranch[V]{{cond: cond, then: then}}}
}
func (b *CaseBuilder[V]) When(cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	return &CaseBuilder[V]{branches: append(ast.CloneSlice(b.branches), caseBranch[V]{cond: cond, then: then})}
}
func (b *CaseBuilder[V]) Else(expr Expr[V]) ScalarExpr[V] { return b.end(expr) }
func (b *CaseBuilder[V]) End() ScalarExpr[V]              { return b.end(nil) }
func (b *CaseBuilder[V]) end(otherwise Expr[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &caseNode[V]{branches: b.branches, otherwise: otherwise}}
}

// Raw interpolates nodes and tables, binds ordinary values, and escapes ?? as ?.
func Raw[V any](tpl string, args ...any) ScalarExpr[V] {
	return ScalarExpr[V]{node: rawNode{tpl: tpl, args: slices.Clone(args)}}
}
func RawCond(tpl string, args ...any) BoolExpr {
	return rawCondition{rawNode{tpl: tpl, args: slices.Clone(args)}}
}

type rawCondition struct{ rawNode }

func (rawCondition) boolNode() {}

type rawNode struct {
	tpl  string
	args []any
}

func (r rawNode) appendOperandSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Check(r.AppendSQL(w))
	w.WriteByte(')')
	return nil
}

func (r rawNode) AppendSQL(w *ast.Writer) error {
	count := 0
	for i := 0; i < len(r.tpl); i++ {
		if r.tpl[i] != '?' {
			continue
		}
		if i+1 < len(r.tpl) && r.tpl[i+1] == '?' {
			i++
		} else {
			count++
		}
	}
	if count != len(r.args) {
		return ErrRawArgMismatch
	}
	argIndex := 0
	for i := 0; i < len(r.tpl); i++ {
		if r.tpl[i] != '?' {
			w.WriteByte(r.tpl[i])
			continue
		}
		if i+1 < len(r.tpl) && r.tpl[i+1] == '?' {
			w.WriteByte('?')
			i++
			continue
		}
		switch arg := r.args[argIndex].(type) {
		case *SubQuery:
			if arg.cte || strings.TrimSpace(arg.TableAST().Name) != "" {
				w.Check(arg.AppendTableSQL(w))
			} else {
				w.Append(arg)
			}
		case ast.Node:
			w.Append(arg)
		case TableSource:
			w.Check(arg.AppendTableSQL(w))
		default:
			w.AddArg(arg)
		}
		argIndex++
	}
	return nil
}

// with returns an edited copy of an immutable builder.
func with[T any](q *T, edit func(*T)) *T {
	clone := *q
	edit(&clone)
	return &clone
}
