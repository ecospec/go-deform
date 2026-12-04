package deform

import (
	"fmt"
	"slices"
	"strings"

	"github.com/go-deform/deform/internal/ast"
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

type boolSQL func(*ast.Writer) error

func (boolSQL) boolNode()                       {}
func (b boolSQL) AppendSQL(w *ast.Writer) error { return b(w) }

// Raw fragments need grouping when used as operands, but interpolate verbatim.
func appendOperand(w *ast.Writer, node ast.Node) error {
	if operand, ok := node.(interface{ appendOperandSQL(*ast.Writer) error }); ok {
		return operand.appendOperandSQL(w)
	}
	return node.AppendSQL(w)
}

func compare(lhs ast.Node, op string, rhs ast.Node) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if err := appendOperand(w, lhs); err != nil {
			return err
		}
		w.WriteString(op)
		return appendOperand(w, rhs)
	})
}

func And(conds ...BoolExpr) BoolExpr { return joinConditions(" AND ", conds) }
func Or(conds ...BoolExpr) BoolExpr  { return joinConditions(" OR ", conds) }
func joinConditions(op string, conds []BoolExpr) BoolExpr {
	filtered := make([]BoolExpr, 0, len(conds))
	for _, c := range conds {
		if !isNoOp(c) {
			filtered = append(filtered, c)
		}
	}
	if len(filtered) == 0 {
		return NoOpCond{}
	}
	if len(filtered) == 1 {
		return filtered[0]
	}
	return boolSQL(func(w *ast.Writer) error {
		w.WriteByte('(')
		for i, c := range filtered {
			if i > 0 {
				w.WriteString(op)
			}
			if err := appendOperand(w, c); err != nil {
				return err
			}
		}
		w.WriteByte(')')
		return nil
	})
}
func Not(cond BoolExpr) BoolExpr {
	if isNoOp(cond) {
		return NoOpCond{}
	}
	return boolSQL(func(w *ast.Writer) error {
		w.WriteString("NOT (")
		if err := cond.AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
		return nil
	})
}
func True() BoolExpr {
	return boolSQL(func(w *ast.Writer) error { w.WriteString("1 = 1"); return nil })
}
func False() BoolExpr {
	return boolSQL(func(w *ast.Writer) error { w.WriteString("1 = 0"); return nil })
}

func Val[V any](v V) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error { w.AddArg(v); return nil })}
}
func Coalesce[V any](exprs ...Expr[V]) ScalarExpr[V] {
	nodes := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		nodes[i] = e
	}
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		if len(nodes) == 0 {
			return fmt.Errorf("deform: COALESCE requires an expression")
		}
		return callNode{name: "COALESCE", args: nodes}.AppendSQL(w)
	})}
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
		if err := e.AppendSQL(w); err != nil {
			return err
		}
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
	if err := c.expr.AppendSQL(w); err != nil {
		return err
	}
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

func When[V any](cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	return &CaseBuilder[V]{branches: []caseBranch[V]{{cond: cond, then: then}}}
}
func (b *CaseBuilder[V]) When(cond BoolExpr, then Expr[V]) *CaseBuilder[V] {
	return &CaseBuilder[V]{branches: append(ast.CloneSlice(b.branches), caseBranch[V]{cond: cond, then: then})}
}
func (b *CaseBuilder[V]) Else(expr Expr[V]) ScalarExpr[V] { return b.end(expr) }
func (b *CaseBuilder[V]) End() ScalarExpr[V]              { return b.end(nil) }
func (b *CaseBuilder[V]) end(otherwise Expr[V]) ScalarExpr[V] {
	branches := b.branches
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteString("CASE")
		for _, branch := range branches {
			w.WriteString(" WHEN ")
			cond := branch.cond
			if isNoOp(cond) {
				cond = True()
			}
			if err := cond.AppendSQL(w); err != nil {
				return err
			}
			w.WriteString(" THEN ")
			if err := branch.then.AppendSQL(w); err != nil {
				return err
			}
		}
		if otherwise != nil {
			w.WriteString(" ELSE ")
			if err := otherwise.AppendSQL(w); err != nil {
				return err
			}
		}
		w.WriteString(" END")
		return nil
	})}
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
	if err := r.AppendSQL(w); err != nil {
		return err
	}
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
			if arg.cte || strings.TrimSpace(arg.ident.Name) != "" {
				if err := arg.AppendTableSQL(w); err != nil {
					return err
				}
			} else if err := arg.AppendSQL(w); err != nil {
				return err
			}
		case ast.Node:
			if err := arg.AppendSQL(w); err != nil {
				return err
			}
		case TableSource:
			if err := arg.AppendTableSQL(w); err != nil {
				return err
			}
		default:
			w.AddArg(arg)
		}
		argIndex++
	}
	return nil
}
