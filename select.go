package deform

import (
	"context"
	"errors"
	"fmt"
	"iter"

	"github.com/ecospec/go-deform/internal/ast"
)

var (
	errNilQuery    = errors.New("deform: nil query")
	errNilMapper   = errors.New("deform: Select requires a non-nil mapper function")
	errMissingFrom = errors.New("deform: FROM requires a table source")
)

var nilSelectExtra = &selectExtra{err: errNilQuery}

func nilSelectQuery[R any]() *SelectQuery[R] {
	return &SelectQuery[R]{extra: nilSelectExtra}
}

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
	dedupeCols  bool
	err         error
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
	hasFrom   bool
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
	if fn == nil || (c != nil && (len(c.withCTEs) > 0 || c.err != nil)) {
		extra = &selectExtra{}
		if c != nil {
			extra.ctes = ast.CloneSlice(c.withCTEs)
			extra.err = c.err
		}
		if fn == nil {
			if extra.err == nil {
				extra.err = errNilMapper
			}
			return &SelectQuery[R]{client: c, extra: extra}
		}
	}
	return &SelectQuery[R]{client: c, plan: newSelectPlan(fn), extra: extra}
}

func (c *Client) SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return ColQuery[V]{}.wrap(c.Select(func(r *Row) V { return r.Get(expr) }))
}

//go:noinline
func appendSelectJoin(joins []selectJoin, kind string, source TableSource, on BoolExpr) []selectJoin {
	return append(ast.CloneSlice(joins), selectJoin{kind: kind, source: source, on: on})
}

func (q *SelectQuery[R]) From(source TableSource) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.from = normalizeSource(source)
		clone.hasFrom = true
	})
}

//go:noinline
func appendSanitizedNodes(base, extra []ast.Node) []ast.Node {
	if len(extra) == 0 {
		return ast.CloneSlice(base)
	}
	out := make([]ast.Node, len(base), len(base)+len(extra))
	copy(out, base)
	for _, e := range extra {
		out = append(out, sanitizeNode(e))
	}
	return out
}

func (q *SelectQuery[R]) join(kind string, source TableSource, on BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.joins = appendSelectJoin(clone.joins, kind, normalizeSource(source), on)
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
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.where = combineCond(" AND ", clone.where, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) OrWhere(conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.where = combineCond(" OR ", clone.where, joinConditions(" OR ", conds))
	})
}
func (q *SelectQuery[R]) WhereIf(ok bool, conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	clone := *q
	if ok {
		clone.where = combineCond(" AND ", clone.where, joinConditions(" AND ", conds))
	}
	return &clone
}
func (q *SelectQuery[R]) GroupBy(exprs ...ast.Node) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.groups = appendSanitizedNodes(clone.groups, exprs)
	})
}
func (q *SelectQuery[R]) Having(conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.having = combineCond(" AND ", clone.having, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) OrderBy(orders ...OrderExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) { clone.orders = append(ast.CloneSlice(clone.orders), orders...) })
}
func (q *SelectQuery[R]) Limit(n int) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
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
	if q == nil {
		return nilSelectQuery[R]()
	}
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
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.limit, clone.hasLimit = 0, false
		e := q.cloneExtra()
		e.limitExpr = unwrapExprNode(n)
		clone.extra = e
	})
}
func (q *SelectQuery[R]) OffsetExpr(n Expr[int]) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.offset, clone.hasOffset = 0, false
		e := q.cloneExtra()
		e.offsetExpr = unwrapExprNode(n)
		clone.extra = e
	})
}
func (q *SelectQuery[R]) Distinct() *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.distinct, e.distinctOn = true, nil
		clone.extra = e
	})
}
func (q *SelectQuery[R]) DistinctOn(exprs ...ast.Node) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := clone.cloneExtra()
		e.distinctOn = appendSanitizedNodes(e.distinctOn, exprs)
		clone.extra = e
	})
}
func (q *SelectQuery[R]) ForUpdate() *SelectQuery[R] {
	return q.setLock("FOR UPDATE")
}
func (q *SelectQuery[R]) ForUpdateSkipLocked() *SelectQuery[R] {
	return q.setLock("FOR UPDATE SKIP LOCKED")
}
func (q *SelectQuery[R]) ForUpdateNoWait() *SelectQuery[R] {
	return q.setLock("FOR UPDATE NOWAIT")
}
func (q *SelectQuery[R]) ForShare() *SelectQuery[R] {
	return q.setLock("FOR SHARE")
}
func (q *SelectQuery[R]) setLock(lock string) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.lock = lock
		clone.extra = e
	})
}

func (q *SelectQuery[R]) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	if q.extra != nil && q.extra.err != nil {
		return "", nil, q.extra.err
	}
	if q.client == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	if q.client.err != nil {
		return "", nil, q.client.err
	}
	if q.client.dialect == nil {
		return "", nil, fmt.Errorf("deform: query has no dialect configured")
	}
	return ast.CompileWithSchema(q.client.dialect, q.client.schemaOverride, q)
}

func (q *SelectQuery[R]) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	if q.extra != nil && q.extra.err != nil {
		return q.extra.err
	}
	scope := w.PushScope()
	if e := q.extra; e != nil {
		w.Check(appendCTEs(w, e.ctes))
		w.Check(q.appendSetSQL(w, len(e.setOps), e.dedupeCols || (len(e.setOps) > 0 && len(q.orders) > 0)))
	} else {
		w.Check(q.appendSelectBodyMode(w, false))
	}
	err := q.appendSelectTail(w)
	w.PopScope(scope)
	return err
}

func (q *SelectQuery[R]) appendSelectBody(w *ast.Writer) error {
	return q.appendSelectBodyMode(w, q.extra != nil && q.extra.dedupeCols)
}

func (q *SelectQuery[R]) appendSelectBodyMode(w *ast.Writer, dedupe bool) error {
	if q == nil {
		return errNilQuery
	}
	if q.extra != nil && q.extra.err != nil {
		return q.extra.err
	}
	cols := q.cols()
	if len(cols) == 0 {
		return fmt.Errorf("deform: SELECT requires a projection")
	}
	if dedupe || (q.extra != nil && q.extra.dedupeCols) {
		cols = dedupeDerivedColumns(cols)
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
	if q.hasFrom && q.from == nil {
		return errMissingFrom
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
			w.Check(appendNode(w, on))
		}
	}
	if !isNoOp(q.where) {
		w.WriteString(" WHERE ")
		w.Check(appendNode(w, q.where))
	}
	if len(q.groups) > 0 {
		w.WriteString(" GROUP BY ")
		w.Check(appendSQLList(w, q.groups))
	}
	if !isNoOp(q.having) {
		w.WriteString(" HAVING ")
		w.Check(appendNode(w, q.having))
	}
	return nil
}

func (q *SelectQuery[R]) appendSelectTail(w *ast.Writer) error {
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	var lock string
	var limitExpr, offsetExpr ast.Node
	hasSetOps := false
	if e := q.extra; e != nil {
		lock, limitExpr, offsetExpr = e.lock, e.limitExpr, e.offsetExpr
		hasSetOps = len(e.setOps) > 0
	}
	if lock != "" && (w.Dialect().Name() == "sqlite" || hasSetOps) {
		return ErrUnsupportedByDialect
	}
	if len(q.orders) > 0 {
		w.WriteString(" ORDER BY ")
		w.Check(q.appendOrders(w))
	}
	if limitExpr != nil {
		w.WriteString(" LIMIT ")
		w.Check(appendNode(w, limitExpr))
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
		w.Check(appendNode(w, offsetExpr))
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
	isOrder := false
	switch any((*N)(nil)).(type) {
	case *OrderExpr:
		isOrder = true
	}
	for i, node := range nodes {
		if i > 0 {
			w.WriteString(", ")
		}
		if isOrder {
			w.Check(node.AppendSQL(w))
		} else {
			w.Check(appendNode(w, node))
		}
	}
	return nil
}

func (q *SelectQuery[R]) open(ctx context.Context, cur *rowCursor) error {
	if ctx == nil {
		return errNilContext
	}
	if q == nil {
		return errNilQuery
	}
	if q.extra != nil && q.extra.err != nil {
		return q.extra.err
	}
	if q.client == nil {
		return ErrNoExecutor
	}
	if q.client.err != nil {
		return q.client.err
	}
	exec, inTx := q.client.resolveExecutor(ctx)
	if exec == nil {
		return ErrNoExecutor
	}
	query, args, err := q.ToSQL()
	if err != nil {
		return err
	}
	if q.plan == nil {
		return fmt.Errorf("deform: query has no scan plan")
	}
	return cur.open(ctx, q.client, exec, OpSelect, q.from, query, args, inTx, q.plan.factories)
}

func panicError(r any) error {
	if err, ok := r.(error); ok && err != nil {
		return err
	}
	return fmt.Errorf("deform: panic: %v", r)
}

func (q *SelectQuery[R]) All(ctx context.Context) ([]R, error) {
	var cur rowCursor
	if err := q.open(ctx, &cur); err != nil {
		return nil, err
	}
	capHint := 0
	if q.hasLimit && q.limit > 0 {
		capHint = min(q.limit, 1024)
	}
	return scanAll(&cur, q.plan.fn, capHint)
}

func (q *SelectQuery[R]) One(ctx context.Context) (R, error) {
	if q == nil {
		var zero R
		return zero, errNilQuery
	}
	if !q.hasLimit && (q.extra == nil || q.extra.limitExpr == nil) {
		q = q.Limit(1)
	}
	return q.readOneRow(ctx)
}

// OneOrNil returns (zero, false, nil) when the query matches no rows.
func (q *SelectQuery[R]) OneOrNil(ctx context.Context) (R, bool, error) {
	return oneOrNil(q.One(ctx))
}

func (q *SelectQuery[R]) readOneRow(ctx context.Context) (R, error) {
	var cur rowCursor
	if err := q.open(ctx, &cur); err != nil {
		var zero R
		return zero, err
	}
	return scanOne(&cur, q.plan.fn)
}

func (q *SelectQuery[R]) Iter(ctx context.Context) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		if q == nil {
			var zero R
			yield(zero, errNilQuery)
			return
		}
		var cur rowCursor
		if err := q.open(ctx, &cur); err != nil {
			var zero R
			yield(zero, err)
			return
		}
		stopped, err := scanIter(&cur, q.plan.fn, yield)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

// ColQuery also serves as a typed, single-column subquery.
type ColQuery[V any] struct {
	chain[V, ColQuery[V], *ColQuery[V]]
}

func (q *ColQuery[V]) isNil() bool                { return q == nil || q.SelectQuery == nil }
func (*ColQuery[V]) colSubqueryType(V)            {}
func (q *ColQuery[V]) setQuery(s *SelectQuery[V]) { q.SelectQuery = s }
func (q *ColQuery[V]) base() *SelectQuery[V] {
	if q == nil || q.SelectQuery == nil {
		return nilSelectQuery[V]()
	}
	return q.SelectQuery
}
func (q *ColQuery[V]) AppendSQL(w *ast.Writer) error            { return q.base().AppendSQL(w) }
func (q *ColQuery[V]) ToSQL() (string, []any, error)            { return q.base().ToSQL() }
func (q *ColQuery[V]) ToCountSQL() (string, []any, error)       { return q.base().ToCountSQL() }
func (q *ColQuery[V]) Count(ctx context.Context) (int64, error) { return q.base().Count(ctx) }
func (q *ColQuery[V]) Page(ctx context.Context, page, pageSize int) (Page[V], error) {
	return q.base().Page(ctx, page, pageSize)
}
func (q *ColQuery[V]) Exists(ctx context.Context) (bool, error)      { return q.base().Exists(ctx) }
func (q *ColQuery[V]) All(ctx context.Context) ([]V, error)          { return q.base().All(ctx) }
func (q *ColQuery[V]) One(ctx context.Context) (V, error)            { return q.base().One(ctx) }
func (q *ColQuery[V]) OneOrNil(ctx context.Context) (V, bool, error) { return q.base().OneOrNil(ctx) }
func (q *ColQuery[V]) Iter(ctx context.Context) iter.Seq2[V, error]  { return q.base().Iter(ctx) }
func (q *ColQuery[V]) From(s TableSource) *ColQuery[V]               { return (ColQuery[V]{}).wrap(q.base().From(s)) }
func (q *ColQuery[V]) Join(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().Join(s, on))
}
func (q *ColQuery[V]) LeftJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().LeftJoin(s, on))
}
func (q *ColQuery[V]) RightJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().RightJoin(s, on))
}
func (q *ColQuery[V]) FullJoin(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().FullJoin(s, on))
}
func (q *ColQuery[V]) CrossJoin(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().CrossJoin(s))
}
func (q *ColQuery[V]) JoinLateral(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().JoinLateral(s, on))
}
func (q *ColQuery[V]) LeftJoinLateral(s TableSource, on BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().LeftJoinLateral(s, on))
}
func (q *ColQuery[V]) Where(conds ...BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().Where(conds...))
}
func (q *ColQuery[V]) OrWhere(conds ...BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().OrWhere(conds...))
}
func (q *ColQuery[V]) WhereIf(ok bool, conds ...BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().WhereIf(ok, conds...))
}
func (q *ColQuery[V]) GroupBy(exprs ...ast.Node) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().GroupBy(exprs...))
}
func (q *ColQuery[V]) Having(conds ...BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().Having(conds...))
}
func (q *ColQuery[V]) OrderBy(orders ...OrderExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().OrderBy(orders...))
}
func (q *ColQuery[V]) Limit(n int) *ColQuery[V]  { return (ColQuery[V]{}).wrap(q.base().Limit(n)) }
func (q *ColQuery[V]) Offset(n int) *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().Offset(n)) }
func (q *ColQuery[V]) LimitExpr(n Expr[int]) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().LimitExpr(n))
}
func (q *ColQuery[V]) OffsetExpr(n Expr[int]) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().OffsetExpr(n))
}
func (q *ColQuery[V]) Distinct() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().Distinct()) }
func (q *ColQuery[V]) DistinctOn(exprs ...ast.Node) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().DistinctOn(exprs...))
}
func (q *ColQuery[V]) ForUpdate() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().ForUpdate()) }
func (q *ColQuery[V]) ForUpdateSkipLocked() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForUpdateSkipLocked())
}
func (q *ColQuery[V]) ForUpdateNoWait() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForUpdateNoWait())
}
func (q *ColQuery[V]) ForShare() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().ForShare()) }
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
