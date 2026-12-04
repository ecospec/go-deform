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

// SelectQuery is immutable; each builder call returns an independent query.
type SelectQuery[R any] struct {
	client                        *Client
	ctes                          []WithSource
	leftWrapped                   ast.Node
	setOps                        []selectSetOp
	fn                            func(*Row) R
	columns                       []ast.Node
	factories                     []slotFactory
	from                          TableSource
	joins                         []selectJoin
	where, having                 BoolExpr
	groups, distinctOn            []ast.Node
	orders                        []OrderExpr
	limit, offset                 int
	hasLimit, hasOffset, distinct bool
	lock                          string
}

func (c *Client) Select[R any](fn func(*Row) R) *SelectQuery[R] {
	plan := newPlan(fn)
	return &SelectQuery[R]{client: c, ctes: ast.CloneSlice(c.withCTEs), fn: fn, columns: plan.exprs, factories: plan.factories}
}

func (c *Client) SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return ColQuery[V]{}.wrap(c.Select(func(r *Row) V { return r.Get(expr) }))
}

func (q *SelectQuery[R]) From(source TableSource) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.from = source })
}
func (q *SelectQuery[R]) join(kind string, source TableSource, on BoolExpr) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) {
		clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind: kind, source: source, on: on})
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
	return with(q, func(clone *SelectQuery[R]) { clone.limit, clone.hasLimit = n, true })
}
func (q *SelectQuery[R]) Offset(n int) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.offset, clone.hasOffset = n, true })
}
func (q *SelectQuery[R]) Distinct() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.distinct, clone.distinctOn = true, nil })
}
func (q *SelectQuery[R]) DistinctOn(exprs ...ast.Node) *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.distinctOn = append(ast.CloneSlice(q.distinctOn), exprs...) })
}
func (q *SelectQuery[R]) ForUpdate() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.lock = "FOR UPDATE" })
}
func (q *SelectQuery[R]) ForShare() *SelectQuery[R] {
	return with(q, func(clone *SelectQuery[R]) { clone.lock = "FOR SHARE" })
}

func (q *SelectQuery[R]) ToSQL() (string, []any, error) {
	if q.client == nil || q.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(q.client.dialect, q.client.schemaOverride, q)
}

func (q *SelectQuery[R]) AppendSQL(w *ast.Writer) error {
	defer w.PopScope(w.PushScope())
	w.Check(appendCTEs(w, q.ctes))
	w.Check(q.appendSetSQL(w, len(q.setOps)))
	return q.appendSelectTail(w)
}

func (q *SelectQuery[R]) appendSelectBody(w *ast.Writer) error {
	if len(q.columns) == 0 {
		return fmt.Errorf("deform: SELECT requires a projection")
	}
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	if len(q.distinctOn) > 0 && w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if q.lock != "" && w.Dialect().Name() == "sqlite" {
		return ErrUnsupportedByDialect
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
	if len(q.distinctOn) > 0 {
		w.WriteString("DISTINCT ON (")
		w.Check(appendSQLList(w, q.distinctOn))
		w.WriteString(") ")
	} else if q.distinct {
		w.WriteString("DISTINCT ")
	}
	w.Check(appendSQLList(w, q.columns))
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
	if q.lock != "" && w.Dialect().Name() == "sqlite" {
		return ErrUnsupportedByDialect
	}
	if len(q.orders) > 0 {
		w.WriteString(" ORDER BY ")
		w.Check(q.appendOrders(w))
	}
	if q.hasLimit {
		w.WriteString(" LIMIT ")
		w.WriteInt(q.limit)
	} else if q.hasOffset {
		switch w.Dialect().Name() {
		case "sqlite":
			w.WriteString(" LIMIT -1")
		case "mysql":
			w.WriteString(" LIMIT 18446744073709551615")
		}
	}
	if q.hasOffset {
		w.WriteString(" OFFSET ")
		w.WriteInt(q.offset)
	}
	if q.lock != "" {
		w.WriteByte(' ')
		w.WriteString(q.lock)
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
	return cur.open(ctx, q.client, exec, OpSelect, q.from, query, args, inTx, q.factories)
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
	return scanAll(&cur, q.fn, capHint)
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
	return scanOne(&cur, q.fn)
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
	return scanIter(&cur, q.fn, yield)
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
func (c chain[R, S, P]) Limit(n int) P  { return c.wrap(c.SelectQuery.Limit(n)) }
func (c chain[R, S, P]) Offset(n int) P { return c.wrap(c.SelectQuery.Offset(n)) }
func (c chain[R, S, P]) Distinct() P    { return c.wrap(c.SelectQuery.Distinct()) }
func (c chain[R, S, P]) DistinctOn(exprs ...ast.Node) P {
	return c.wrap(c.SelectQuery.DistinctOn(exprs...))
}
func (c chain[R, S, P]) ForUpdate() P { return c.wrap(c.SelectQuery.ForUpdate()) }
func (c chain[R, S, P]) ForShare() P  { return c.wrap(c.SelectQuery.ForShare()) }
