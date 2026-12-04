package deform

import (
	"fmt"

	"github.com/go-deform/deform/internal/ast"
)

type selectSetOp struct {
	kind  string
	query ast.Node
}

func (q *SelectQuery[R]) setOperation(kind string, other *SelectQuery[R]) *SelectQuery[R] {
	clone := *q
	if len(q.orders) > 0 || q.hasLimit || q.hasOffset || q.lock != "" {
		left := *q
		left.ctes = nil
		clone.leftWrapped = ast.NodeFunc(func(w *ast.Writer) error {
			w.WriteString("SELECT * FROM (")
			if err := left.AppendSQL(w); err != nil {
				return err
			}
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, "_deform_set")
			return nil
		})
		clone.setOps = nil
		clone.orders, clone.lock = nil, ""
		clone.limit, clone.offset = 0, 0
		clone.hasLimit, clone.hasOffset = false, false
	}
	clone.setOps = append(ast.CloneSlice(clone.setOps), selectSetOp{kind: kind, query: ast.NodeFunc(func(w *ast.Writer) error {
		if other == nil {
			return fmt.Errorf("deform: set operation requires a query")
		}
		if len(q.columns) != len(other.columns) {
			return fmt.Errorf("deform: set operands must project the same number of columns")
		}
		// A derived table keeps operand-local ordering/paging valid on SQLite as well.
		wrap := len(other.ctes) > 0 || len(other.setOps) > 0 || len(other.orders) > 0 || other.hasLimit || other.hasOffset || other.lock != ""
		if wrap {
			w.WriteString("SELECT * FROM (")
		}
		if err := other.AppendSQL(w); err != nil {
			return err
		}
		if wrap {
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, "_deform_set")
		}
		return nil
	})})
	return &clone
}

func (q *SelectQuery[R]) appendSetSQL(w *ast.Writer, n int) error {
	if n == 0 {
		if q.leftWrapped != nil {
			return q.leftWrapped.AppendSQL(w)
		}
		return q.appendSelectBody(w)
	}
	op := q.setOps[n-1]
	// Preserve fluent left association where INTERSECT would otherwise bind tighter.
	wrap := false
	if op.kind == "INTERSECT" {
		for _, prior := range q.setOps[:n-1] {
			if prior.kind != "INTERSECT" {
				wrap = true
				break
			}
		}
	}
	if wrap {
		w.WriteString("SELECT * FROM (")
	}
	if err := q.appendSetSQL(w, n-1); err != nil {
		return err
	}
	if wrap {
		w.WriteString(") AS ")
		w.Dialect().WriteIdent(w, "_deform_set")
	}
	w.WriteByte(' ')
	w.WriteString(op.kind)
	w.WriteByte(' ')
	return op.query.AppendSQL(w)
}

// Compound ORDER BY addresses output columns, not tables inside the operands.
func (q *SelectQuery[R]) appendOrders(w *ast.Writer) error {
	if len(q.setOps) == 0 {
		return appendSQLList(w, q.orders)
	}
	for i, order := range q.orders {
		if i > 0 {
			w.WriteString(", ")
		}
		if expr, ok := order.expr.(interface{ orderColumn() (string, bool) }); ok {
			if name, plain := expr.orderColumn(); plain {
				order.expr = ast.NodeFunc(func(w *ast.Writer) error { w.Dialect().WriteIdent(w, name); return nil })
			}
		}
		if err := order.AppendSQL(w); err != nil {
			return err
		}
	}
	return nil
}
func (e ScalarExpr[V]) orderColumn() (string, bool) {
	col, ok := e.node.(*columnMeta)
	if !ok || col == nil {
		return "", false
	}
	return col.name, col.override == nil && col.name != ""
}

func (q *SelectQuery[R]) Union(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("UNION", other)
}
func (q *SelectQuery[R]) UnionAll(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("UNION ALL", other)
}
func (q *SelectQuery[R]) Intersect(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("INTERSECT", other)
}
func (q *SelectQuery[R]) Except(other *SelectQuery[R]) *SelectQuery[R] {
	return q.setOperation("EXCEPT", other)
}
func (q *ColQuery[V]) setOperation(kind string, other *ColQuery[V]) *ColQuery[V] {
	var operand *SelectQuery[V]
	if other != nil {
		operand = other.SelectQuery
	}
	return &ColQuery[V]{q.SelectQuery.setOperation(kind, operand)}
}
func (q *ColQuery[V]) Union(other *ColQuery[V]) *ColQuery[V] { return q.setOperation("UNION", other) }
func (q *ColQuery[V]) UnionAll(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("UNION ALL", other)
}
func (q *ColQuery[V]) Intersect(other *ColQuery[V]) *ColQuery[V] {
	return q.setOperation("INTERSECT", other)
}
func (q *ColQuery[V]) Except(other *ColQuery[V]) *ColQuery[V] { return q.setOperation("EXCEPT", other) }
