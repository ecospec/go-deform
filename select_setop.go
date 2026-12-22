package deform

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

type selectSetOp struct {
	kind  string
	query ast.Node
	cols  []ast.Node
}

func (q *SelectQuery[R]) setOperation(kind string, other *SelectQuery[R]) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	clone := *q
	e := q.cloneExtra()
	if len(q.orders) > 0 || q.hasLimit || q.hasOffset || e.limitExpr != nil || e.offsetExpr != nil || e.hasFetch || e.lock != "" {
		left := *q
		if left.plan != nil {
			lp := *left.plan
			lp.columns = dedupeDerivedColumns(left.cols())
			left.plan = &lp
		}
		if left.extra != nil {
			le := *left.extra
			le.ctes = nil
			le.dedupeCols = true
			left.extra = &le
		} else {
			left.extra = &selectExtra{dedupeCols: true}
		}
		e.leftWrapped = ast.NodeFunc(func(w *ast.Writer) error {
			w.WriteString("SELECT * FROM (")
			w.Append(&left)
			w.WriteString(") AS ")
			w.WriteValidatedIdent("_deform_set")
			return nil
		})
		e.setOps = nil
		e.windows = nil
		e.limitExpr, e.offsetExpr = nil, nil
		e.hasFetch, e.fetchCount, e.fetchWithTies = false, 0, false
		e.lock, e.lockTables, e.lockWait = "", nil, ""
		clone.orders = nil
		clone.limit, clone.offset = 0, 0
		clone.hasLimit, clone.hasOffset = false, false
	}
	var otherCols []ast.Node
	if other != nil {
		otherCols = other.cols()
	}
	e.setOps = append(ast.CloneSlice(e.setOps), selectSetOp{kind: kind, cols: otherCols, query: ast.NodeFunc(func(w *ast.Writer) error {
		if other == nil {
			return fmt.Errorf("deform: set operation requires a query")
		}
		if other.extra != nil && other.extra.err != nil {
			return other.extra.err
		}
		if len(q.cols()) != len(other.cols()) {
			return fmt.Errorf("deform: set operands must project the same number of columns")
		}
		// A derived table keeps operand-local ordering/paging valid on SQLite as well.
		oe := other.extra
		wrap := len(other.orders) > 0 || other.hasLimit || other.hasOffset || (oe != nil && (len(oe.ctes) > 0 || len(oe.setOps) > 0 || oe.limitExpr != nil || oe.offsetExpr != nil || oe.hasFetch || oe.lock != ""))
		if wrap {
			wrappedOther := *other
			if wrappedOther.plan != nil {
				wp := *wrappedOther.plan
				wp.columns = dedupeDerivedColumns(other.cols())
				wrappedOther.plan = &wp
			}
			we := wrappedOther.cloneExtra()
			we.dedupeCols = true
			wrappedOther.extra = we
			w.WriteString("SELECT * FROM (")
			w.Append(&wrappedOther)
			w.WriteString(") AS ")
			w.WriteValidatedIdent("_deform_set")
			return nil
		}
		w.ColumnsInferred = true
		return other.AppendSQL(w)
	})})
	clone.extra = e
	return &clone
}

func (q *SelectQuery[R]) appendSetSQL(w *ast.Writer, n int, dedupe, inferred bool) error {
	if n == 0 {
		if q.extra != nil && q.extra.leftWrapped != nil {
			return q.extra.leftWrapped.AppendSQL(w)
		}
		return q.appendSelectBodyMode(w, dedupe, inferred)
	}
	setOps := q.extra.setOps
	op := setOps[n-1]
	if w.Dialect().Name() == "sqlite" {
		switch op.kind {
		case "INTERSECT ALL", "EXCEPT ALL", "UNION DISTINCT", "INTERSECT DISTINCT", "EXCEPT DISTINCT":
			return ErrUnsupportedByDialect
		}
	}
	// Preserve fluent left association where INTERSECT would otherwise bind tighter.
	wrap := false
	if strings.HasPrefix(op.kind, "INTERSECT") {
		for _, prior := range setOps[:n-1] {
			if !strings.HasPrefix(prior.kind, "INTERSECT") {
				wrap = true
				break
			}
		}
	}
	if wrap {
		w.WriteString("SELECT * FROM (")
	}
	w.Check(q.appendSetSQL(w, n-1, dedupe || wrap, inferred))
	if wrap {
		w.WriteString(") AS ")
		w.WriteValidatedIdent("_deform_set")
	}
	w.WriteByte(' ')
	w.WriteString(op.kind)
	w.WriteByte(' ')
	return op.query.AppendSQL(w)
}

// Compound ORDER BY addresses output columns, not tables inside the operands.
func (q *SelectQuery[R]) appendOrders(w *ast.Writer) error {
	if q.extra == nil || len(q.extra.setOps) == 0 {
		for i, order := range q.orders {
			if i > 0 {
				w.WriteString(", ")
			}
			order.expr = orderTarget(q.cols(), order.expr)
			w.Check(order.AppendSQL(w))
		}
		return nil
	}
	cols := dedupeDerivedColumns(q.cols())
	for i, order := range q.orders {
		if i > 0 {
			w.WriteString(", ")
		}
		o := order
		if name, ord, ok := compoundOrderTarget(cols, order.expr); ok {
			if ord > 0 {
				o.expr = ast.NodeFunc(func(w *ast.Writer) error { w.WriteInt(ord); return nil })
			} else {
				o.expr = ast.NodeFunc(func(w *ast.Writer) error { w.WriteValidatedIdent(name); return nil })
			}
		}
		w.Check(o.AppendSQL(w))
	}
	return nil
}

func sameArg(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return reflect.DeepEqual(a, b)
}

func sameBoolSlice(a, b []BoolExpr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameOrderNode(a[i], b[i]) {
			return false
		}
	}
	return true
}

func sameNodeSlice(a, b []ast.Node) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameOrderNode(a[i], b[i]) {
			return false
		}
	}
	return true
}

func sameOrderSlice(a, b []OrderExpr) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].direction != b[i].direction || a[i].nulls != b[i].nulls || a[i].usingOp != b[i].usingOp || !sameOrderNode(a[i].expr, b[i].expr) {
			return false
		}
	}
	return true
}

func sameOrderNode(a, b ast.Node) bool {
	a, b = unwrapProjectionNode(a), unwrapProjectionNode(b)
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	switch va := a.(type) {
	case *columnMeta:
		vb, ok := b.(*columnMeta)
		return ok && va != nil && vb != nil && va.handle == vb.handle && va.name == vb.name && sameOrderNode(va.override, vb.override)
	case *aliasNode:
		vb, ok := b.(*aliasNode)
		return ok && va != nil && vb != nil && va.alias == vb.alias && sameOrderNode(va.expr, vb.expr)
	case *derivedAliasNode:
		vb, ok := b.(*derivedAliasNode)
		return ok && va != nil && vb != nil && va.alias == vb.alias && sameOrderNode(va.expr, vb.expr)
	case *arithNode:
		vb, ok := b.(*arithNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.lhs, vb.lhs) && sameOrderNode(va.rhs, vb.rhs)
	case *arithValNode:
		vb, ok := b.(*arithValNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameArg(va.val, vb.val) && sameOrderNode(va.lhs, vb.lhs)
	case *argNode:
		vb, ok := b.(*argNode)
		return ok && va != nil && vb != nil && sameArg(va.val, vb.val)
	case staticSQL:
		vb, ok := b.(staticSQL)
		return ok && va == vb
	case staticBoolSQL:
		vb, ok := b.(staticBoolSQL)
		return ok && va == vb
	case NoOpCond:
		_, ok := b.(NoOpCond)
		return ok
	case rawNode:
		vb, ok := b.(rawNode)
		return ok && va.tpl == vb.tpl && len(va.args) == len(vb.args) && func() bool {
			for i := range va.args {
				na, okA := va.args[i].(ast.Node)
				nb, okB := vb.args[i].(ast.Node)
				if okA || okB {
					if !okA || !okB || !sameOrderNode(na, nb) {
						return false
					}
				} else if !sameArg(va.args[i], vb.args[i]) {
					return false
				}
			}
			return true
		}()
	case rawCondition:
		vb, ok := b.(rawCondition)
		return ok && sameOrderNode(va.rawNode, vb.rawNode)
	case castNode:
		vb, ok := b.(castNode)
		return ok && va.pg == vb.pg && va.my == vb.my && va.sq == vb.sq && sameOrderNode(va.expr, vb.expr)
	case castBoolNode:
		vb, ok := b.(castBoolNode)
		return ok && va.kind == vb.kind && sameOrderNode(va.expr, vb.expr)
	case callNode:
		vb, ok := b.(callNode)
		return ok && va.name == vb.name && sameNodeSlice(va.args, vb.args)
	case coalesceNode:
		vb, ok := b.(coalesceNode)
		return ok && sameNodeSlice(va.args, vb.args)
	case *aggregateNode:
		vb, ok := b.(*aggregateNode)
		return ok && va != nil && vb != nil && va.name == vb.name && va.allowStar == vb.allowStar && va.distinct == vb.distinct &&
			sameOrderNode(va.expr, vb.expr) && sameNodeSlice(va.args, vb.args) &&
			sameOrderSlice(va.orders, vb.orders) && sameOrderSlice(va.withinGroup, vb.withinGroup) &&
			sameOrderNode(va.filter, vb.filter)
	case overNode:
		vb, ok := b.(overNode)
		return ok && va.spec.frame == vb.spec.frame && va.spec.start == vb.spec.start && va.spec.end == vb.spec.end &&
			va.spec.exclude == vb.spec.exclude && va.spec.inherit == vb.spec.inherit && va.spec.hasInherit == vb.spec.hasInherit &&
			sameNodeSlice(va.spec.partitions, vb.spec.partitions) && sameOrderSlice(va.spec.orders, vb.spec.orders) && sameOrderNode(va.expr, vb.expr)
	case overNamedNode:
		vb, ok := b.(overNamedNode)
		return ok && va.name == vb.name && sameOrderNode(va.expr, vb.expr)
	case OrderExpr:
		vb, ok := b.(OrderExpr)
		return ok && va.direction == vb.direction && va.nulls == vb.nulls && va.usingOp == vb.usingOp && sameOrderNode(va.expr, vb.expr)
	case *OrderExpr:
		vb, ok := b.(*OrderExpr)
		return ok && va != nil && vb != nil && va.direction == vb.direction && va.nulls == vb.nulls && va.usingOp == vb.usingOp && sameOrderNode(va.expr, vb.expr)
	case *jsonPathNode:
		vb, ok := b.(*jsonPathNode)
		return ok && va != nil && vb != nil && va.path == vb.path && va.kind == vb.kind && sameOrderNode(va.col, vb.col)
	case *cmpNode:
		vb, ok := b.(*cmpNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.lhs, vb.lhs) && sameOrderNode(va.rhs, vb.rhs)
	case *cmpValNode:
		vb, ok := b.(*cmpValNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameArg(va.val, vb.val) && sameOrderNode(va.lhs, vb.lhs)
	case *cond2Node:
		vb, ok := b.(*cond2Node)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.a, vb.a) && sameOrderNode(va.b, vb.b)
	case *cond3Node:
		vb, ok := b.(*cond3Node)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.a, vb.a) && sameOrderNode(va.b, vb.b) && sameOrderNode(va.c, vb.c)
	case *notNode:
		vb, ok := b.(*notNode)
		return ok && va != nil && vb != nil && sameOrderNode(va.cond, vb.cond)
	case *condListNode:
		vb, ok := b.(*condListNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameBoolSlice(va.conds, vb.conds)
	case *betweenNode:
		vb, ok := b.(*betweenNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameArg(va.lo, vb.lo) && sameArg(va.hi, vb.hi) && sameOrderNode(va.lhs, vb.lhs)
	case *betweenExprNode:
		vb, ok := b.(*betweenExprNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.lhs, vb.lhs) && sameOrderNode(va.lo, vb.lo) && sameOrderNode(va.hi, vb.hi)
	case *postfixNode:
		vb, ok := b.(*postfixNode)
		return ok && va != nil && vb != nil && va.op == vb.op && sameOrderNode(va.lhs, vb.lhs)
	case *distinctNode:
		vb, ok := b.(*distinctNode)
		return ok && va != nil && vb != nil && va.negate == vb.negate && sameArg(va.val, vb.val) && sameOrderNode(va.lhs, vb.lhs)
	case *inSubNode:
		vb, ok := b.(*inSubNode)
		return ok && va != nil && vb != nil && va.negate == vb.negate && sameOrderNode(va.lhs, vb.lhs) && sameOrderNode(va.sub, vb.sub)
	case *ilikeNode:
		vb, ok := b.(*ilikeNode)
		return ok && va != nil && vb != nil && va.pattern == vb.pattern && sameOrderNode(va.lhs, vb.lhs)
	case *ilikeExprNode:
		vb, ok := b.(*ilikeExprNode)
		return ok && va != nil && vb != nil && sameOrderNode(va.lhs, vb.lhs) && sameOrderNode(va.pattern, vb.pattern)
	case *likeEscapedNode:
		vb, ok := b.(*likeEscapedNode)
		return ok && va != nil && vb != nil && va.pattern == vb.pattern && va.escape == vb.escape && va.negate == vb.negate && va.ilike == vb.ilike && sameOrderNode(va.lhs, vb.lhs)
	case *jsonContainsNode:
		vb, ok := b.(*jsonContainsNode)
		return ok && va != nil && vb != nil && sameOrderNode(va.col, vb.col) && sameArg(va.val, vb.val)
	case *scalarSubNode:
		vb, ok := b.(*scalarSubNode)
		return ok && va != nil && vb != nil && sameOrderNode(va.q, vb.q)
	case *existsNode:
		vb, ok := b.(*existsNode)
		return ok && va != nil && vb != nil && va.negate == vb.negate && sameOrderNode(va.sub, vb.sub)
	case paramNode:
		vb, ok := b.(paramNode)
		return ok && va == vb
	case interface{ sameOrderNode(ast.Node) bool }:
		return va.sameOrderNode(b)
	case ast.SameOrderNode:
		return va.SameOrderNode(b)
	}
	return sameArg(a, b)
}

func compoundOrderTarget(cols []ast.Node, expr ast.Node) (name string, ordinal int, ok bool) {
	expr = unwrapProjectionNode(expr)
	switch v := expr.(type) {
	case *aliasNode:
		if v == nil || v.alias == "" {
			return "", 0, false
		}
		for _, c := range cols {
			if p, ok := unwrapProjectionNode(c).(*aliasNode); ok && p != nil && strings.EqualFold(p.alias, v.alias) {
				if sameOrderNode(p.expr, v.expr) {
					return p.alias, 0, true
				}
			}
		}
		for _, c := range cols {
			if p, ok := unwrapProjectionNode(c).(*derivedAliasNode); ok && p != nil && strings.EqualFold(p.origAlias, v.alias) {
				if sameOrderNode(p.expr, v.expr) {
					return p.alias, 0, true
				}
			}
		}
		return v.alias, 0, true
	case *derivedAliasNode:
		if v == nil || v.alias == "" {
			return "", 0, false
		}
		return v.alias, 0, true
	case *columnMeta:
		if v == nil || v.override != nil || v.name == "" {
			return "", 0, false
		}
		var matchedAlias string
		matches := 0
		for _, c := range cols {
			unwrapped := unwrapProjectionNode(c)
			switch p := unwrapped.(type) {
			case *derivedAliasNode:
				if col, ok := p.inner.(*columnMeta); ok && col != nil && col.handle == v.handle && col.name == v.name {
					matchedAlias = p.alias
					matches++
				}
			case *aliasNode:
				if col, ok := unwrapProjectionNode(p.expr).(*columnMeta); ok && col != nil && col.handle == v.handle && col.name == v.name {
					matchedAlias = p.alias
					matches++
				}
			}
		}
		if matches == 1 && matchedAlias != "" {
			return matchedAlias, 0, true
		}
		return v.name, 0, true
	default:
		// 1-based ordinal fallback only for unaliased non-column computed expressions matching cols[i].
		if expr == nil {
			return "", 0, false
		}
		for i, c := range cols {
			unwrapped := unwrapProjectionNode(c)
			if p, isAlias := unwrapped.(*derivedAliasNode); isAlias && p != nil {
				if sameOrderNode(p.expr, expr) {
					if p.alias != "" {
						return p.alias, 0, true
					}
					return "", i + 1, true
				}
				continue
			}
			if p, isAlias := unwrapped.(*aliasNode); isAlias && p != nil {
				if sameOrderNode(p.expr, expr) && p.alias != "" {
					return p.alias, 0, true
				}
				continue
			}
			if sameOrderNode(unwrapped, expr) {
				return "", i + 1, true
			}
		}
		return "", 0, false
	}
}

func (q *SelectQuery[R]) Union(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("UNION", other)
}
func (q *SelectQuery[R]) UnionAll(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("UNION ALL", other)
}
func (q *SelectQuery[R]) UnionDistinct(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("UNION DISTINCT", other)
}
func (q *SelectQuery[R]) Intersect(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("INTERSECT", other)
}
func (q *SelectQuery[R]) IntersectAll(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("INTERSECT ALL", other)
}
func (q *SelectQuery[R]) IntersectDistinct(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("INTERSECT DISTINCT", other)
}
func (q *SelectQuery[R]) Except(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("EXCEPT", other)
}
func (q *SelectQuery[R]) ExceptAll(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("EXCEPT ALL", other)
}
func (q *SelectQuery[R]) ExceptDistinct(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("EXCEPT DISTINCT", other)
}
func (q *ColQuery[V]) setOperation(kind string, other *ColQuery[V]) *ColQuery[V] {
	var base *SelectQuery[V]
	if q != nil {
		base = q.SelectQuery
	} else {
		base = nilSelectQuery[V]()
	}
	var operand *SelectQuery[V]
	if other != nil {
		operand = other.SelectQuery
	}
	return (ColQuery[V]{}).wrap(base.setOperation(kind, operand))
}
func (q *ColQuery[V]) Union(other *ColQuery[V]) *ColQuery[V] { return q.setOperation("UNION", other) }
func (q *ColQuery[V]) UnionAll(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("UNION ALL", other)
}
func (q *ColQuery[V]) UnionDistinct(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("UNION DISTINCT", other)
}
func (q *ColQuery[V]) Intersect(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("INTERSECT", other)
}
func (q *ColQuery[V]) IntersectAll(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("INTERSECT ALL", other)
}
func (q *ColQuery[V]) IntersectDistinct(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("INTERSECT DISTINCT", other)
}
func (q *ColQuery[V]) Except(other *ColQuery[V]) *ColQuery[V] { return q.setOperation("EXCEPT", other) }
func (q *ColQuery[V]) ExceptAll(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("EXCEPT ALL", other)
}
func (q *ColQuery[V]) ExceptDistinct(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("EXCEPT DISTINCT", other)
}
