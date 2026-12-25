package deform

import (
	"reflect"

	"github.com/ecospec/go-deform/internal/ir"
)

func cond(op ir.Op, args ...*ir.Node) BoolExpr {
	return BoolExpr{ir.NewNode(op, ir.NullIfAnyArg, args...)}
}

func never(op ir.Op, args ...*ir.Node) BoolExpr {
	return BoolExpr{ir.NewNode(op, ir.NullNever, args...)}
}

// nullTest is IS NULL and IS NOT NULL, which take an operand of any type.
func nullTest(op ir.Op, n *ir.Node) BoolExpr {
	test := never(op, n)
	test.n.SetFlag(test.n.Flag() | ir.FlagTypeFromArgs)
	return test
}

func order(op ir.Op, n *ir.Node) OrderExpr { return OrderExpr{ir.NewNode(op, ir.NullIfAnyArg, n)} }

func named(op ir.Op, name string, args ...*ir.Node) *ir.Node {
	n := ir.NewNode(op, ir.NullIfAnyArg, args...)
	n.SetName(name)
	return n
}

func prepend(n *ir.Node, rest []*ir.Node) []*ir.Node { return append([]*ir.Node{n}, rest...) }

func paramPtr[T any](p *T) *ir.Node {
	if p == nil {
		return ir.NewNode(ir.OpNull, ir.NullAlways)
	}
	return ir.Param(*p)
}

func asserted(n *ir.Node) *ir.Node { return ir.NewNode(ir.OpReadAs, ir.NullByUserWord, n) }

func typeRecord[T any]() *ir.TypeRecord { return ir.TypeOf(reflect.TypeFor[T]()) }

func castNode(n *ir.Node, t *ir.TypeRecord) *ir.Node {
	c := ir.NewNode(ir.OpCast, ir.NullIfAnyArg, n)
	c.SetType(t)
	c.SetKind(t.Kind)
	return c
}

func retyped(n *ir.Node, t *ir.TypeRecord) *ir.Node {
	c := ir.NewNode(ir.OpReadAs, ir.NullIfAnyArg, n)
	c.SetType(t)
	c.SetKind(t.Kind)
	return c
}

// inSet takes a slice or a query; an empty slice gives nothing to compare with. It asks a non-generic interface, never a generic type.
func inSet(op ir.Op, n *ir.Node, sliceOrQuery any) BoolExpr {
	if q, ok := sliceOrQuery.(Statement); ok {
		return cond(op, n, queryNode(q))
	}
	var args []*ir.Node
	switch xs := sliceOrQuery.(type) {
	case []int64:
		args = make([]*ir.Node, 1+len(xs))
		args[0] = n
		if len(xs) > 0 {
			nodes := make([]ir.Node, len(xs))
			for i, x := range xs {
				nodes[i] = *ir.Param(x)
				args[1+i] = &nodes[i]
			}
		}
		return given(len(xs) > 0, cond(op, args...))
	case []int:
		args = make([]*ir.Node, 1+len(xs))
		args[0] = n
		if len(xs) > 0 {
			nodes := make([]ir.Node, len(xs))
			for i, x := range xs {
				nodes[i] = *ir.Param(x)
				args[1+i] = &nodes[i]
			}
		}
		return given(len(xs) > 0, cond(op, args...))
	case []int32:
		args = make([]*ir.Node, 1+len(xs))
		args[0] = n
		if len(xs) > 0 {
			nodes := make([]ir.Node, len(xs))
			for i, x := range xs {
				nodes[i] = *ir.Param(x)
				args[1+i] = &nodes[i]
			}
		}
		return given(len(xs) > 0, cond(op, args...))
	case []string:
		args = make([]*ir.Node, 1+len(xs))
		args[0] = n
		if len(xs) > 0 {
			nodes := make([]ir.Node, len(xs))
			for i, x := range xs {
				nodes[i] = *ir.Param(x)
				args[1+i] = &nodes[i]
			}
		}
		return given(len(xs) > 0, cond(op, args...))
	}
	v := reflect.ValueOf(sliceOrQuery)
	args = make([]*ir.Node, 1+v.Len())
	args[0] = n
	if n != nil && n.Op() == ir.OpTuple {
		arity := n.NumArgs()
		for i := range v.Len() {
			el := v.Index(i)
			ps := make([]*ir.Node, arity)
			for j := range arity {
				ps[j] = ir.Param(el.Field(j).Interface())
			}
			args[1+i] = rowValue(ps...)
		}
		return given(v.Len() > 0, cond(op, args...))
	}
	for i := range v.Len() {
		args[1+i] = ir.Param(v.Index(i).Interface())
	}
	return given(v.Len() > 0, cond(op, args...))
}

// likeExpr marks deform.Val(""): a pattern without characters is the same nothing as an empty Go string.
func likeExpr(op ir.Op, n *ir.Node, pattern Expr[string]) BoolExpr {
	p := ir.NodeOf(pattern)
	return given(!p.EmptyValue(), cond(op, n, p))
}

func queryNode(s Statement) *ir.Node {
	n := ir.NewNode(ir.OpSubquery, ir.NullIfNoRow)
	n.SetVal(ir.OpenStmt(s.IRStmt()))
	return n
}

func exprTarget(n *ir.Node) ir.Clause {
	return ir.Clause{DBs: ir.PostgreSQL | ir.SQLite, Nodes: []*ir.Node{n}}
}

func invalidObject(o *ir.Object) *ir.Node {
	n := ir.NewNode(ir.OpInvalid, ir.NullNever)
	n.SetVal(o)
	return n
}

// templateArgs turns the arguments of a raw template into nodes: expressions, relations, statements, values. A handle
// or declaration object (including GoneObject, *IndexSpec, pg.Sequence and pg.TriggerFunc) becomes OpInvalid, which
// ToSQL answers with ErrRawArgMismatch: whether its name takes a schema depends on the statement, so the caller writes Ident.
func templateArgs(args []any) []*ir.Node {
	nodes := make([]*ir.Node, len(args))
	for i, a := range args {
		switch x := a.(type) {
		case Node:
			nodes[i] = ir.NodeOf(x)
		case Statement:
			nodes[i] = queryNode(x)
		case Source:
			nodes[i] = ir.NewNode(ir.OpRelation, ir.NullNever)
			nodes[i].SetRel(ir.OpenRel(x.IRRel()))
		case handle:
			nodes[i] = invalidObject(ir.OpenObject(x.IRObject()))
		case GoneObject:
			nodes[i] = invalidObject(x.o)
		case *IndexSpec:
			var o *ir.Object
			if x != nil {
				o = x.o
			}
			nodes[i] = invalidObject(o)
		case interface{ IRFunctionDef() ir.OpaqueObject }:
			nodes[i] = invalidObject(ir.OpenObject(x.IRFunctionDef()))
		case interface{ IRGrantObject() ir.OpaqueObject }:
			nodes[i] = invalidObject(ir.OpenObject(x.IRGrantObject()))
		default:
			nodes[i] = ir.Param(a)
		}
	}
	return nodes
}
