package deform

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/go-deform/deform/internal/ast"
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
	factories                     []func() scanSlot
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
	plan := &Row{mode: modePlan}
	fn(plan)
	return &SelectQuery[R]{client: c, ctes: ast.CloneSlice(c.withCTEs), fn: fn, columns: plan.exprs, factories: plan.factories}
}

func (c *Client) SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return &ColQuery[V]{c.Select(func(r *Row) V { return r.Get(expr) })}
}

func (q *SelectQuery[R]) From(source TableSource) *SelectQuery[R] {
	clone := *q
	clone.from = source
	return &clone
}
func (q *SelectQuery[R]) join(kind string, source TableSource, on BoolExpr) *SelectQuery[R] {
	clone := *q
	clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind: kind, source: source, on: on})
	return &clone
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
	clone := *q
	clone.where = And(q.where, And(conds...))
	return &clone
}
func (q *SelectQuery[R]) OrWhere(conds ...BoolExpr) *SelectQuery[R] {
	clone := *q
	clone.where = Or(q.where, Or(conds...))
	return &clone
}
func (q *SelectQuery[R]) WhereIf(ok bool, conds ...BoolExpr) *SelectQuery[R] {
	clone := *q
	if ok {
		clone.where = And(q.where, And(conds...))
	}
	return &clone
}
func (q *SelectQuery[R]) GroupBy(exprs ...ast.Node) *SelectQuery[R] {
	clone := *q
	clone.groups = append(ast.CloneSlice(q.groups), exprs...)
	return &clone
}
func (q *SelectQuery[R]) Having(conds ...BoolExpr) *SelectQuery[R] {
	clone := *q
	clone.having = And(q.having, And(conds...))
	return &clone
}
func (q *SelectQuery[R]) OrderBy(orders ...OrderExpr) *SelectQuery[R] {
	clone := *q
	clone.orders = append(ast.CloneSlice(q.orders), orders...)
	return &clone
}
func (q *SelectQuery[R]) Limit(n int) *SelectQuery[R] {
	clone := *q
	clone.limit, clone.hasLimit = n, true
	return &clone
}
func (q *SelectQuery[R]) Offset(n int) *SelectQuery[R] {
	clone := *q
	clone.offset, clone.hasOffset = n, true
	return &clone
}
func (q *SelectQuery[R]) Distinct() *SelectQuery[R] {
	clone := *q
	clone.distinct, clone.distinctOn = true, nil
	return &clone
}
func (q *SelectQuery[R]) DistinctOn(exprs ...ast.Node) *SelectQuery[R] {
	clone := *q
	clone.distinctOn = append(ast.CloneSlice(q.distinctOn), exprs...)
	return &clone
}
func (q *SelectQuery[R]) ForUpdate() *SelectQuery[R] {
	clone := *q
	clone.lock = "FOR UPDATE"
	return &clone
}
func (q *SelectQuery[R]) ForShare() *SelectQuery[R] {
	clone := *q
	clone.lock = "FOR SHARE"
	return &clone
}

func (q *SelectQuery[R]) ToSQL() (string, []any, error) {
	if q.client == nil || q.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(q.client.dialect, q.client.schemaOverride, q)
}

func (q *SelectQuery[R]) AppendSQL(w *ast.Writer) error {
	defer w.PushScope()()
	if err := appendCTEs(w, q.ctes); err != nil {
		return err
	}
	if err := q.appendSetSQL(w, len(q.setOps)); err != nil {
		return err
	}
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
		if err := appendSQLList(w, q.distinctOn); err != nil {
			return err
		}
		w.WriteString(") ")
	} else if q.distinct {
		w.WriteString("DISTINCT ")
	}
	if err := appendSQLList(w, q.columns); err != nil {
		return err
	}
	if q.from != nil {
		w.WriteString(" FROM ")
		if err := q.from.AppendTableSQL(w); err != nil {
			return err
		}
	}
	for _, join := range q.joins {
		w.WriteByte(' ')
		w.WriteString(join.kind)
		w.WriteByte(' ')
		if err := join.source.AppendTableSQL(w); err != nil {
			return err
		}
		if join.kind != "CROSS JOIN" {
			w.WriteString(" ON ")
			on := join.on
			if isNoOp(on) {
				on = True()
			}
			if err := on.AppendSQL(w); err != nil {
				return err
			}
		}
	}
	if !isNoOp(q.where) {
		w.WriteString(" WHERE ")
		if err := q.where.AppendSQL(w); err != nil {
			return err
		}
	}
	if len(q.groups) > 0 {
		w.WriteString(" GROUP BY ")
		if err := appendSQLList(w, q.groups); err != nil {
			return err
		}
	}
	if !isNoOp(q.having) {
		w.WriteString(" HAVING ")
		if err := q.having.AppendSQL(w); err != nil {
			return err
		}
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
		if err := q.appendOrders(w); err != nil {
			return err
		}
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
		if err := node.AppendSQL(w); err != nil {
			return err
		}
	}
	return nil
}

func (q *SelectQuery[R]) All(ctx context.Context) ([]R, error) {
	var values []R
	err := q.read(ctx, func(v R) bool { values = append(values, v); return true }, false)
	if err != nil {
		return nil, err
	}
	return values, nil
}

func (q *SelectQuery[R]) One(ctx context.Context) (R, error) {
	if !q.hasLimit {
		q = q.Limit(1)
	}
	var value R
	err := q.read(ctx, func(v R) bool { value = v; return false }, true)
	if err != nil {
		var zero R
		return zero, err
	}
	return value, nil
}

func (q *SelectQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		stopped := false
		err := q.read(ctx, func(v R) bool { stopped = !yield(v, nil); return !stopped }, false)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

func (q *SelectQuery[R]) read(ctx context.Context, yield func(R) bool, requireRow bool) (err error) {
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
	info := &HookInfo{Operation: OpSelect, Dialect: q.client.dialect.Name(), SQL: query, Args: args, InTx: inTx}
	if q.from != nil {
		ident := q.from.TableAST()
		info.Schema, info.Table = ident.Schema, ident.Name
		if !ident.SchemaExplicit && q.client.schemaOverride != "" {
			info.Schema = q.client.schemaOverride
		}
	}
	ctx, after := runHooks(ctx, q.client.hooks, info)
	var rows Rows
	var count int64
	defer func() {
		if rows != nil {
			err = errors.Join(err, rows.Close())
		}
		if requireRow && count == 0 && err == nil {
			err = ErrNoRows
		}
		after(HookResult{Rows: count, Err: err})
	}()
	rows, err = exec.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	r := &Row{mode: modeScan, slots: make([]scanSlot, len(q.factories))}
	dest := make([]any, len(r.slots))
	for i, factory := range q.factories {
		r.slots[i] = factory()
		dest[i] = r.slots[i].scanTarget()
	}
	for rows.Next() {
		for _, slot := range r.slots {
			slot.reset()
		}
		r.slotIdx, r.err = 0, nil
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		value := q.fn(r)
		if r.err != nil || r.slotIdx != len(r.slots) {
			return ErrInconsistentRowRead
		}
		count++
		if !yield(value) {
			break
		}
	}
	return rows.Err()
}

// ColQuery also serves as a typed, single-column subquery.
type ColQuery[V any] struct{ *SelectQuery[V] }

func (*ColQuery[V]) colSubqueryType(V)                 {}
func (q *ColQuery[V]) From(s TableSource) *ColQuery[V] { return &ColQuery[V]{q.SelectQuery.From(s)} }
func (q *ColQuery[V]) Join(s TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.Join(s, on)}
}
func (q *ColQuery[V]) LeftJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.LeftJoin(s, on)}
}
func (q *ColQuery[V]) RightJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.RightJoin(s, on)}
}
func (q *ColQuery[V]) FullJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.FullJoin(s, on)}
}
func (q *ColQuery[V]) CrossJoin(s TableSource) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.CrossJoin(s)}
}
func (q *ColQuery[V]) Where(conds ...BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.Where(conds...)}
}
func (q *ColQuery[V]) OrWhere(conds ...BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.OrWhere(conds...)}
}
func (q *ColQuery[V]) WhereIf(ok bool, conds ...BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.WhereIf(ok, conds...)}
}
func (q *ColQuery[V]) GroupBy(exprs ...ast.Node) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.GroupBy(exprs...)}
}
func (q *ColQuery[V]) Having(conds ...BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.Having(conds...)}
}
func (q *ColQuery[V]) OrderBy(orders ...OrderExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.OrderBy(orders...)}
}
func (q *ColQuery[V]) Limit(n int) *ColQuery[V]  { return &ColQuery[V]{q.SelectQuery.Limit(n)} }
func (q *ColQuery[V]) Offset(n int) *ColQuery[V] { return &ColQuery[V]{q.SelectQuery.Offset(n)} }
func (q *ColQuery[V]) Distinct() *ColQuery[V]    { return &ColQuery[V]{q.SelectQuery.Distinct()} }
func (q *ColQuery[V]) DistinctOn(exprs ...ast.Node) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.DistinctOn(exprs...)}
}
func (q *ColQuery[V]) ForUpdate() *ColQuery[V] { return &ColQuery[V]{q.SelectQuery.ForUpdate()} }
func (q *ColQuery[V]) ForShare() *ColQuery[V]  { return &ColQuery[V]{q.SelectQuery.ForShare()} }

func (q *SelectQuery[R]) JoinLateral(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("JOIN LATERAL", source, on)
}
func (q *SelectQuery[R]) LeftJoinLateral(source TableSource, on BoolExpr) *SelectQuery[R] {
	return q.join("LEFT JOIN LATERAL", source, on)
}
func (q *ColQuery[V]) JoinLateral(source TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.JoinLateral(source, on)}
}
func (q *ColQuery[V]) LeftJoinLateral(source TableSource, on BoolExpr) *ColQuery[V] {
	return &ColQuery[V]{q.SelectQuery.LeftJoinLateral(source, on)}
}
