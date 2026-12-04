package deform

import (
	"context"
	"fmt"
	"iter"

	"github.com/ecospec/go-deform/internal/ast"
)

type selectJoin struct {
	kind   string
	source TableSource
	on     BoolExpr
}

type selectExtra struct {
	ctes        []WithSource
	leftWrapped ast.Node
	setOps      []selectSetOp
	distinctOn  []ast.Node
	limitExpr   ast.Node
	offsetExpr  ast.Node
	lock        string
	distinct    bool
}

// SelectQuery is immutable; each builder call returns an independent query.
// Rarely used clauses live behind extra so common queries stay compact to clone.
type SelectQuery[R any] struct {
	client    *Client
	plan      *selectPlan[R]
	from      TableSource
	joins     []selectJoin
	where     BoolExpr
	groups    []ast.Node
	having    BoolExpr
	orders    []OrderExpr
	extra     *selectExtra
	limit     int
	offset    int
	hasLimit  bool
	hasOffset bool
}

func (q *SelectQuery[R]) cloneExtra() *selectExtra {
	if q.extra == nil {
		return &selectExtra{}
	}
	e := *q.extra
	return &e
}

func (q *SelectQuery[R]) cols() []ast.Node {
	if q.plan == nil {
		return nil
	}
	return q.plan.columns
}

func (c *Client) Select[R any](fn func(*Row) R) *SelectQuery[R] {
	var extra *selectExtra
	if len(c.withCTEs) > 0 {
		extra = &selectExtra{ctes: ast.CloneSlice(c.withCTEs)}
	}
	return &SelectQuery[R]{client: c, plan: newSelectPlan(fn), extra: extra}
}

func (c *Client) SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return ColQuery[V]{}.wrap(c.Select(func(r *Row) V { return r.Get(expr) }))
}

func (q *SelectQuery[R]) From(source TableSource) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.from = normalizeSource(source) })
}
func (q *SelectQuery[R]) join(kind string, source TableSource, on BoolExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind: kind, source: normalizeSource(source), on: on})
	})
}
func (q *SelectQuery[R]) Join(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("JOIN", source, on)
}
func (q *SelectQuery[R]) LeftJoin(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("LEFT JOIN", source, on)
}
func (q *SelectQuery[R]) RightJoin(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("RIGHT JOIN", source, on)
}
func (q *SelectQuery[R]) FullJoin(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("FULL JOIN", source, on)
}
func (q *SelectQuery[R]) CrossJoin(source TableSource) *SelectQuery[R] {
	return q.join("CROSS JOIN", source, nil)
}
func (q *SelectQuery[R]) Where(conds ...BoolExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) OrWhere(conds ...BoolExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.where = combineCond(" OR ", q.where, joinConditions(" OR ", conds)) })
}
func (q *SelectQuery[R]) WhereIf(ok bool, conds ...BoolExpr) *SelectQuery[R] {
	clone := *q
	if ok {
		clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds))
	}
	return &clone
}
func (q *SelectQuery[R]) GroupBy(exprs ...ast.Node) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.groups = append(ast.CloneSlice(q.groups), exprs...) })
}
func (q *SelectQuery[R]) Having(conds ...BoolExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.having = combineCond(" AND ", q.having, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) OrderBy(orders ...OrderExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.orders = append(ast.CloneSlice(q.orders), orders...) })
}
func (q *SelectQuery[R]) Limit(n int) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.limit, clone.hasLimit = n, true
		if clone.extra != nil && clone.extra.limitExpr != nil {
			e := q.cloneExtra()
			e.limitExpr = nil
			clone.extra = e
		}
	})
}
func (q *SelectQuery[R]) Offset(n int) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.offset, clone.hasOffset = n, true
		if clone.extra != nil && clone.extra.offsetExpr != nil {
			e := q.cloneExtra()
			e.offsetExpr = nil
			clone.extra = e
		}
	})
}
func (q *SelectQuery[R]) LimitExpr(n Expr[int]) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.limit, clone.hasLimit = 0, false
		e := q.cloneExtra()
		e.limitExpr = n
		clone.extra = e
	})
}
func (q *SelectQuery[R]) OffsetExpr(n Expr[int]) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.offset, clone.hasOffset = 0, false
		e := q.cloneExtra()
		e.offsetExpr = n
		clone.extra = e
	})
}
func (q *SelectQuery[R]) Distinct() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.distinct, e.distinctOn = true, nil
		clone.extra = e
	})
}
func (q *SelectQuery[R]) DistinctOn(exprs ...ast.Node) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.distinctOn = append(ast.CloneSlice(e.distinctOn), exprs...)
		clone.extra = e
	})
}
func (q *SelectQuery[R]) ForUpdate() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.lock = "FOR UPDATE"
		clone.extra = e
	})
}
func (q *SelectQuery[R]) ForShare() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.lock = "FOR SHARE"
		clone.extra = e
	})
}

func (q *SelectQuery[R]) ToSQL() (string, []any, error) {
	if q.client == nil || q.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(q.client.dialect, q.client.schemaOverride, q)
}

func (q *SelectQuery[R]) AppendSQL(w *ast.Writer) error {
	scope := w.PushScope()
	if e := q.extra; e != nil {
		w.Check(appendCTEs(w, e.ctes))
		w.Check(q.appendSetSQL(w, len(e.setOps)))
	} else {
		w.Check(q.appendSelectBody(w))
	}
	err := q.appendSelectTail(w)
	w.PopScope(scope)
	return err
}

func (q *SelectQuery[R]) appendSelectBody(w *ast.Writer) error {
	cols := q.cols()
	if len(cols) == 0 {
		return fmt.Errorf("deform: SELECT requires a projection")
	}
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	e := q.extra
	if e != nil {
		if len(e.distinctOn) > 0 && w.Dialect().Name() != "postgresql" {
			return ErrUnsupportedByDialect
		}
		if e.lock != "" && w.Dialect().Name() == "sqlite" {
			return ErrUnsupportedByDialect
		}
	}
	if q.from != nil {
		w.RegisterTable(q.from.TableAST())
	}
	for _, join := range q.joins {
		if join.source == nil {
			return fmt.Errorf("deform: JOIN requires a table source")
		}
		if (join.kind == "FULL JOIN" && w.Dialect().Name() == "mysql") || ((join.kind == "JOIN LATERAL" || join.kind == "LEFT JOIN LATERAL") && w.Dialect().Name() == "sqlite") {
			return ErrUnsupportedByDialect
		}
		w.RegisterTable(join.source.TableAST())
	}
	w.WriteString("SELECT ")
	if e != nil {
		if len(e.distinctOn) > 0 {
			w.WriteString("DISTINCT ON (")
			w.Check(appendSQLList(w, e.distinctOn))
			w.WriteString(") ")
		} else if e.distinct {
			w.WriteString("DISTINCT ")
		}
	}
	w.Check(appendSQLList(w, cols))
	if q.from != nil {
		w.WriteString(" FROM ")
		w.Check(q.from.AppendTableSQL(w))
	}
	for _, join := range q.joins {
		w.WriteByte(' ')
		w.WriteString(join.kind)
		w.WriteByte(' ')
		w.Check(join.source.AppendTableSQL(w))
		if join.kind != "CROSS JOIN" {
			w.WriteString(" ON ")
			on := join.on
			if isNoOp(on) {
				on = True()
			}
			w.Append(on)
		}
	}
	if !isNoOp(q.where) {
		w.WriteString(" WHERE ")
		w.Append(q.where)
	}
	if len(q.groups) > 0 {
		w.WriteString(" GROUP BY ")
		w.Check(appendSQLList(w, q.groups))
	}
	if !isNoOp(q.having) {
		w.WriteString(" HAVING ")
		w.Append(q.having)
	}
	return nil
}

func (q *SelectQuery[R]) appendSelectTail(w *ast.Writer) error {
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	var lock string
	var limitExpr, offsetExpr ast.Node
	if e := q.extra; e != nil {
		lock, limitExpr, offsetExpr = e.lock, e.limitExpr, e.offsetExpr
	}
	if lock != "" && w.Dialect().Name() == "sqlite" {
		return ErrUnsupportedByDialect
	}
	if len(q.orders) > 0 {
		w.WriteString(" ORDER BY ")
		w.Check(q.appendOrders(w))
	}
	if limitExpr != nil {
		w.WriteString(" LIMIT ")
		w.Append(limitExpr)
	} else if q.hasLimit {
		w.WriteString(" LIMIT ")
		w.WriteInt(q.limit)
	} else if q.hasOffset || offsetExpr != nil {
		switch w.Dialect().Name() {
		case "sqlite":
			w.WriteString(" LIMIT -1")
		case "mysql":
			w.WriteString(" LIMIT 18446744073709551615")
		}
	}
	if offsetExpr != nil {
		w.WriteString(" OFFSET ")
		w.Append(offsetExpr)
	} else if q.hasOffset {
		w.WriteString(" OFFSET ")
		w.WriteInt(q.offset)
	}
	if lock != "" {
		w.WriteByte(' ')
		w.WriteString(lock)
	}
	return nil
}

func appendSQLList[N ast.Node](w *ast.Writer, nodes []N) error {
	for i, node := range nodes {
		if i > 0 {
			w.WriteString(", ")
		}
		w.Check(node.AppendSQL(w))
	}
	return nil
}

func (q *SelectQuery[R]) open(ctx context.Context, cur *rowCursor) error {
	if q.client == nil {
		return ErrNoExecutor
	}
	exec, inTx := q.client.resolveExecutor(ctx)
	if exec == nil {
		return ErrNoExecutor
	}
	query, args, err := q.ToSQL()
	if err != nil {
		return err
	}
	return cur.open(ctx, q.client, exec, OpSelect, q.from, query, args, inTx, q.plan.factories)
}

func (q *SelectQuery[R]) All(ctx context.Context) (values []R, err error) {
	var cur rowCursor
	if err = q.open(ctx, &cur); err != nil {
		return nil, err
	}
	defer func() {
		cur.close(&err, false)
		if err != nil {
			values = nil
		}
	}()
	capHint := 0
	if q.hasLimit && q.limit > 0 {
		capHint = min(q.limit, 1024)
	}
	return scanAll(&cur, q.plan.fn, capHint)
}

func (q *SelectQuery[R]) One(ctx context.Context) (R, error) {
	if !q.hasLimit {
		q = q.Limit(1)
	}
	return q.readOneRow(ctx)
}

func (q *SelectQuery[R]) readOneRow(ctx context.Context) (value R, err error) {
	var cur rowCursor
	if err = q.open(ctx, &cur); err != nil {
		var zero R
		return zero, err
	}
	defer func() {
		cur.close(&err, true)
		if err != nil {
			var zero R
			value = zero
		}
	}()
	return scanOne(&cur, q.plan.fn)
}

func (q *SelectQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		stopped, err := q.iterRun(ctx, yield)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

func (q *SelectQuery[R]) iterRun(ctx context.Context, yield func(R, error) bool) (stopped bool, err error) {
	var cur rowCursor
	if err = q.open(ctx, &cur); err != nil {
		return false, err
	}
	defer cur.close(&err, false)
	return scanIter(&cur, q.plan.fn, yield)
}

// ColQuery also serves as a typed, single-column subquery.
type ColQuery[V any] struct {
	chain[V, ColQuery[V], *ColQuery[V]]
}

func (*ColQuery[V]) colSubqueryType(V)            {}
func (q *ColQuery[V]) setQuery(s *SelectQuery[V]) { q.SelectQuery = s }
func (q *SelectQuery[R]) JoinLateral(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("JOIN LATERAL", source, on)
}
func (q *SelectQuery[R]) LeftJoinLateral(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("LEFT JOIN LATERAL", source, on)
}

// chain re-exposes SelectQuery's builder methods on a wrapper type P (*S), so
// wrappers such as ColQuery and TupleNQuery keep their own type through a chain.
type chain[R, S any, P interface {
	*S
	setQuery(*SelectQuery[R])
}] struct{ *SelectQuery[R] }

func (c chain[R, S, P]) wrap(q *SelectQuery[R]) P {
	var s S
	p := P(&s)
	p.setQuery(q)
	return p
}
func (c chain[R, S, P]) From(s TableSource) P              { return c.wrap(c.SelectQuery.From(s)) }
func (c chain[R, S, P]) Join(s TableSource, on BoolExpr) P { return c.wrap(c.SelectQuery.Join(s, on)) }
func (c chain[R, S, P]) LeftJoin(s TableSource, on BoolExpr) P {
	return c.wrap(c.SelectQuery.LeftJoin(s, on))
}
func (c chain[R, S, P]) RightJoin(s TableSource, on BoolExpr) P {
	return c.wrap(c.SelectQuery.RightJoin(s, on))
}
func (c chain[R, S, P]) FullJoin(s TableSource, on BoolExpr) P {
	return c.wrap(c.SelectQuery.FullJoin(s, on))
}
func (c chain[R, S, P]) CrossJoin(s TableSource) P { return c.wrap(c.SelectQuery.CrossJoin(s)) }
func (c chain[R, S, P]) JoinLateral(source TableSource, on BoolExpr) P {
	return c.wrap(c.SelectQuery.JoinLateral(source, on))
}
func (c chain[R, S, P]) LeftJoinLateral(source TableSource, on BoolExpr) P {
	return c.wrap(c.SelectQuery.LeftJoinLateral(source, on))
}
func (c chain[R, S, P]) Where(conds ...BoolExpr) P   { return c.wrap(c.SelectQuery.Where(conds...)) }
func (c chain[R, S, P]) OrWhere(conds ...BoolExpr) P { return c.wrap(c.SelectQuery.OrWhere(conds...)) }
func (c chain[R, S, P]) WhereIf(ok bool, conds ...BoolExpr) P {
	return c.wrap(c.SelectQuery.WhereIf(ok, conds...))
}
func (c chain[R, S, P]) GroupBy(exprs ...ast.Node) P { return c.wrap(c.SelectQuery.GroupBy(exprs...)) }
func (c chain[R, S, P]) Having(conds ...BoolExpr) P  { return c.wrap(c.SelectQuery.Having(conds...)) }
func (c chain[R, S, P]) OrderBy(orders ...OrderExpr) P {
	return c.wrap(c.SelectQuery.OrderBy(orders...))
}
func (c chain[R, S, P]) Limit(n int) P            { return c.wrap(c.SelectQuery.Limit(n)) }
func (c chain[R, S, P]) Offset(n int) P           { return c.wrap(c.SelectQuery.Offset(n)) }
func (c chain[R, S, P]) LimitExpr(n Expr[int]) P  { return c.wrap(c.SelectQuery.LimitExpr(n)) }
func (c chain[R, S, P]) OffsetExpr(n Expr[int]) P { return c.wrap(c.SelectQuery.OffsetExpr(n)) }
func (c chain[R, S, P]) Distinct() P              { return c.wrap(c.SelectQuery.Distinct()) }
func (c chain[R, S, P]) DistinctOn(exprs ...ast.Node) P {
	return c.wrap(c.SelectQuery.DistinctOn(exprs...))
}
func (c chain[R, S, P]) ForUpdate() P { return c.wrap(c.SelectQuery.ForUpdate()) }
func (c chain[R, S, P]) ForShare() P  { return c.wrap(c.SelectQuery.ForShare()) }
