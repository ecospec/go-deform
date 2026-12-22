package deform

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"unique"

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
	kind      string
	source    TableSource
	on        BoolExpr
	usingCols []string
	omitOn    bool
	err       error
}

type selectWindow struct {
	name string
	spec WindowSpec
}

type selectExtra struct {
	ctes          []WithSource
	leftWrapped   ast.Node
	setOps        []selectSetOp
	distinctOn    []ast.Node
	windows       []selectWindow
	limitExpr     ast.Node
	offsetExpr    ast.Node
	lock          string
	lockTables    []ast.TableIdent
	lockWait      string
	distinct      bool
	dedupeCols    bool
	hasFetch      bool
	fetchCount    int
	fetchWithTies bool
	err           error
}

type lateralSource struct {
	inner TableSource
}

func (s lateralSource) TableAST() ast.TableIdent {
	if s.inner == nil {
		return ast.TableIdent{}
	}
	return s.inner.TableAST()
}

func (s lateralSource) TableHandle() unique.Handle[ast.TableIdent] {
	if s.inner == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return s.inner.TableHandle()
}

func (s lateralSource) AppendTableSQL(w *ast.Writer) error {
	if s.inner == nil {
		return errMissingFrom
	}
	if w.Dialect().Name() == "sqlite" {
		return ErrUnsupportedByDialect
	}
	w.WriteString("LATERAL ")
	return s.inner.AppendTableSQL(w)
}

func (s lateralSource) tableSource() TableSource {
	if s.inner == nil {
		return nil
	}
	return s
}

// LockMode selects a SQL row-locking strength for FOR ... clauses.
type LockMode string

const (
	LockUpdate      LockMode = "FOR UPDATE"
	LockNoKeyUpdate LockMode = "FOR NO KEY UPDATE"
	LockShare       LockMode = "FOR SHARE"
	LockKeyShare    LockMode = "FOR KEY SHARE"
)

type lockConfig struct {
	tables []ast.TableIdent
	wait   string
	err    error
}

// LockOption configures table targets or wait behavior for SelectQuery.ForLock.
type LockOption func(*lockConfig)

// Of restricts row locking to the specified tables/aliases (unqualified names).
func Of(tables ...TableSource) LockOption {
	return func(c *lockConfig) {
		if len(tables) == 0 {
			c.err = fmt.Errorf("deform: lock OF requires at least one table")
			return
		}
		out := make([]ast.TableIdent, len(tables))
		for i, t := range tables {
			norm := normalizeSource(t)
			if norm == nil {
				c.err = fmt.Errorf("deform: lock OF table cannot be nil")
				return
			}
			ident := norm.TableAST()
			name := ident.Alias
			if name == "" {
				name = ident.Name
			}
			if err := validateSubIdent(name, "lock OF table name"); err != nil {
				c.err = err
				return
			}
			out[i] = ident
		}
		c.tables = append(c.tables, out...)
	}
}

// NoWait fails immediately instead of waiting for locked rows (NOWAIT).
func NoWait() LockOption {
	return func(c *lockConfig) {
		if c.wait != "" && c.wait != "NOWAIT" {
			c.err = fmt.Errorf("deform: cannot combine NOWAIT and SKIP LOCKED")
			return
		}
		c.wait = "NOWAIT"
	}
}

// SkipLocked skips rows already locked by another transaction (SKIP LOCKED).
func SkipLocked() LockOption {
	return func(c *lockConfig) {
		if c.wait != "" && c.wait != "SKIP LOCKED" {
			c.err = fmt.Errorf("deform: cannot combine NOWAIT and SKIP LOCKED")
			return
		}
		c.wait = "SKIP LOCKED"
	}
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
	return ColQuery[V]{}.wrap(c.Select(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) }))
}

func (q *SelectQuery[R]) hasSetOps() bool {
	return q.extra != nil && len(q.extra.setOps) > 0
}

//go:noinline
func afterSetOpExtra(existing *selectExtra, clause string) *selectExtra {
	var e selectExtra
	if existing != nil {
		e = *existing
	}
	if e.err == nil {
		e.err = fmt.Errorf("deform: cannot apply %s after set operation; wrap as subquery", clause)
	}
	return &e
}

//go:noinline
func (q *SelectQuery[R]) rejectAfterSetOp(clause string) *SelectQuery[R] {
	clone := *q
	clone.extra = afterSetOpExtra(clone.extra, clause)
	return &clone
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
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "From")
			return
		}
		clone.from = normalizeSource(source)
		clone.hasFrom = true
	})
}

func (q *SelectQuery[R]) FromLateral(source TableSource) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp("FromLateral")
	}
	norm := normalizeSource(source)
	return with(q, func(clone *SelectQuery[R]) {
		if norm == nil {
			clone.from = nil
		} else {
			clone.from = lateralSource{inner: norm}
		}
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
	if q.hasSetOps() {
		return q.rejectAfterSetOp(kind)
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
	return q.joinOmitOn("CROSS JOIN", source)
}
func (q *SelectQuery[R]) joinOmitOn(kind string, source TableSource) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp(kind)
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.joins = append(ast.CloneSlice(clone.joins), selectJoin{kind: kind, source: normalizeSource(source), omitOn: true})
	})
}
func (q *SelectQuery[R]) CrossJoinLateral(source TableSource) *SelectQuery[R] {
	return q.joinOmitOn("CROSS JOIN LATERAL", source)
}
func (q *SelectQuery[R]) NaturalJoin(source TableSource) *SelectQuery[R] {
	return q.joinOmitOn("NATURAL JOIN", source)
}
func (q *SelectQuery[R]) NaturalLeftJoin(source TableSource) *SelectQuery[R] {
	return q.joinOmitOn("NATURAL LEFT JOIN", source)
}
func (q *SelectQuery[R]) NaturalRightJoin(source TableSource) *SelectQuery[R] {
	return q.joinOmitOn("NATURAL RIGHT JOIN", source)
}
func (q *SelectQuery[R]) NaturalFullJoin(source TableSource) *SelectQuery[R] {
	return q.joinOmitOn("NATURAL FULL JOIN", source)
}
func (q *SelectQuery[R]) joinUsing(kind string, source TableSource, cols []string) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp(kind + " USING")
	}
	var err error
	if len(cols) == 0 {
		err = fmt.Errorf("deform: %s USING requires at least one column", kind)
	} else {
		for _, col := range cols {
			if cerr := validateSubIdent(col, "JOIN USING column"); cerr != nil {
				err = cerr
				break
			}
		}
	}
	clonedCols := slices.Clone(cols)
	return with(q, func(clone *SelectQuery[R]) {
		clone.joins = append(ast.CloneSlice(clone.joins), selectJoin{
			kind:      kind,
			source:    normalizeSource(source),
			usingCols: clonedCols,
			err:       err,
		})
	})
}
func (q *SelectQuery[R]) JoinUsing(source TableSource, cols ...string) *SelectQuery[R] {
	return q.joinUsing("JOIN", source, cols)
}
func (q *SelectQuery[R]) LeftJoinUsing(source TableSource, cols ...string) *SelectQuery[R] {
	return q.joinUsing("LEFT JOIN", source, cols)
}
func (q *SelectQuery[R]) RightJoinUsing(source TableSource, cols ...string) *SelectQuery[R] {
	return q.joinUsing("RIGHT JOIN", source, cols)
}
func (q *SelectQuery[R]) FullJoinUsing(source TableSource, cols ...string) *SelectQuery[R] {
	return q.joinUsing("FULL JOIN", source, cols)
}
func (q *SelectQuery[R]) Where(conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "Where")
			return
		}
		clone.where = combineCond(" AND ", clone.where, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) OrWhere(conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "OrWhere")
			return
		}
		clone.where = combineCond(" OR ", clone.where, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) WhereIf(ok bool, conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "WhereIf")
			return
		}
		if ok {
			clone.where = combineCond(" AND ", clone.where, joinConditions(" AND ", conds))
		}
	})
}
func (q *SelectQuery[R]) GroupBy(exprs ...Node) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "GroupBy")
			return
		}
		clone.groups = appendSanitizedNodes(clone.groups, exprs)
	})
}
func (q *SelectQuery[R]) Having(conds ...BoolExpr) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		if clone.hasSetOps() {
			clone.extra = afterSetOpExtra(clone.extra, "Having")
			return
		}
		clone.having = combineCond(" AND ", clone.having, joinConditions(" AND ", conds))
	})
}
func (q *SelectQuery[R]) Window(name string, spec WindowSpec) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp("Window")
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := clone.cloneExtra()
		if e.err == nil {
			if err := validateSubIdent(name, "window name"); err != nil {
				e.err = err
			} else {
				for _, existing := range e.windows {
					if existing.name == name {
						e.err = fmt.Errorf("deform: duplicate window name %q", name)
						break
					}
				}
			}
		}
		if e.err == nil {
			e.windows = append(ast.CloneSlice(e.windows), selectWindow{name: name, spec: spec})
		}
		clone.extra = e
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
		if clone.extra != nil && (clone.extra.limitExpr != nil || clone.extra.hasFetch) {
			e := q.cloneExtra()
			e.limitExpr = nil
			e.hasFetch, e.fetchCount, e.fetchWithTies = false, 0, false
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
		e.hasFetch, e.fetchCount, e.fetchWithTies = false, 0, false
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
func (q *SelectQuery[R]) FetchFirst(n int) *SelectQuery[R] {
	return q.setFetch(n, false)
}
func (q *SelectQuery[R]) FetchFirstWithTies(n int) *SelectQuery[R] {
	return q.setFetch(n, true)
}
func (q *SelectQuery[R]) setFetch(n int, withTies bool) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		clone.limit, clone.hasLimit = 0, false
		e := q.cloneExtra()
		e.limitExpr = nil
		e.hasFetch = true
		e.fetchCount = n
		e.fetchWithTies = withTies
		clone.extra = e
	})
}
func (q *SelectQuery[R]) Distinct() *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp("Distinct")
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.distinct, e.distinctOn = true, nil
		clone.extra = e
	})
}
func (q *SelectQuery[R]) DistinctOn(exprs ...Node) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	if q.hasSetOps() {
		return q.rejectAfterSetOp("DistinctOn")
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := clone.cloneExtra()
		e.distinctOn = appendSanitizedNodes(e.distinctOn, exprs)
		clone.extra = e
	})
}
func (q *SelectQuery[R]) ForUpdate() *SelectQuery[R] {
	return q.setLock("FOR UPDATE", "")
}
func (q *SelectQuery[R]) ForUpdateSkipLocked() *SelectQuery[R] {
	return q.setLock("FOR UPDATE", "SKIP LOCKED")
}
func (q *SelectQuery[R]) ForUpdateNoWait() *SelectQuery[R] {
	return q.setLock("FOR UPDATE", "NOWAIT")
}
func (q *SelectQuery[R]) ForNoKeyUpdate() *SelectQuery[R] {
	return q.setLock("FOR NO KEY UPDATE", "")
}
func (q *SelectQuery[R]) ForNoKeyUpdateSkipLocked() *SelectQuery[R] {
	return q.setLock("FOR NO KEY UPDATE", "SKIP LOCKED")
}
func (q *SelectQuery[R]) ForNoKeyUpdateNoWait() *SelectQuery[R] {
	return q.setLock("FOR NO KEY UPDATE", "NOWAIT")
}
func (q *SelectQuery[R]) ForShare() *SelectQuery[R] {
	return q.setLock("FOR SHARE", "")
}
func (q *SelectQuery[R]) ForShareSkipLocked() *SelectQuery[R] {
	return q.setLock("FOR SHARE", "SKIP LOCKED")
}
func (q *SelectQuery[R]) ForShareNoWait() *SelectQuery[R] {
	return q.setLock("FOR SHARE", "NOWAIT")
}
func (q *SelectQuery[R]) ForKeyShare() *SelectQuery[R] {
	return q.setLock("FOR KEY SHARE", "")
}
func (q *SelectQuery[R]) ForKeyShareSkipLocked() *SelectQuery[R] {
	return q.setLock("FOR KEY SHARE", "SKIP LOCKED")
}
func (q *SelectQuery[R]) ForKeyShareNoWait() *SelectQuery[R] {
	return q.setLock("FOR KEY SHARE", "NOWAIT")
}
func (q *SelectQuery[R]) ForLock(mode LockMode, opts ...LockOption) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	var cfg lockConfig
	switch mode {
	case LockUpdate, LockNoKeyUpdate, LockShare, LockKeyShare:
	default:
		cfg.err = fmt.Errorf("deform: invalid lock mode %q", mode)
	}
	if cfg.err == nil {
		for _, opt := range opts {
			if opt != nil {
				opt(&cfg)
				if cfg.err != nil {
					break
				}
			}
		}
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		if cfg.err != nil {
			if e.err == nil {
				e.err = cfg.err
			}
			clone.extra = e
			return
		}
		e.lock = string(mode)
		e.lockTables = ast.CloneSlice(cfg.tables)
		e.lockWait = cfg.wait
		clone.extra = e
	})
}
func (q *SelectQuery[R]) setLock(lock, wait string) *SelectQuery[R] {
	if q == nil {
		return nilSelectQuery[R]()
	}
	return with(q, func(clone *SelectQuery[R]) {
		e := q.cloneExtra()
		e.lock = lock
		e.lockTables = nil
		e.lockWait = wait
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
	inferred := w.ColumnsInferred
	w.ColumnsInferred = false
	scope := w.PushScope()
	if e := q.extra; e != nil {
		w.Check(appendCTEs(w, e.ctes))
		w.Check(q.appendSetSQL(w, len(e.setOps), e.dedupeCols || (len(e.setOps) > 0 && len(q.orders) > 0), inferred))
	} else {
		w.Check(q.appendSelectBodyMode(w, false, inferred))
	}
	err := q.appendSelectTail(w)
	w.PopScope(scope)
	return err
}

func (q *SelectQuery[R]) appendSelectBody(w *ast.Writer) error {
	return q.appendSelectBodyMode(w, q.extra != nil && q.extra.dedupeCols, false)
}

func (q *SelectQuery[R]) appendSelectBodyMode(w *ast.Writer, dedupe, inferred bool) error {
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
	if w.Dialect().Name() == "postgresql" {
		// Set operands resolve their column types among themselves first.
		if q.hasSetOps() {
			cols = typedColumns(cols, q.extra.setOps[0].cols)
		} else if !inferred {
			cols = typedColumns(cols, nil)
		}
	}
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	e := q.extra
	if e != nil {
		if len(e.distinctOn) > 0 && w.Dialect().Name() != "postgresql" {
			return ErrUnsupportedByDialect
		}
		if e.lock != "" {
			d := w.Dialect().Name()
			if d == "sqlite" || (d == "mysql" && (e.lock == string(LockNoKeyUpdate) || e.lock == string(LockKeyShare))) {
				return ErrUnsupportedByDialect
			}
		}
		if e.hasFetch {
			if e.fetchCount < 0 {
				return fmt.Errorf("deform: FETCH FIRST count must be nonnegative")
			}
			if w.Dialect().Name() != "postgresql" {
				return ErrUnsupportedByDialect
			}
			if e.fetchWithTies && len(q.orders) == 0 {
				return fmt.Errorf("deform: FETCH FIRST ... WITH TIES requires ORDER BY")
			}
		}
	}
	if q.hasFrom && q.from == nil {
		return errMissingFrom
	}
	if q.from != nil {
		w.RegisterTable(q.from.TableAST())
	}
	for _, join := range q.joins {
		if join.err != nil {
			return join.err
		}
		if join.source == nil {
			return fmt.Errorf("deform: JOIN requires a table source")
		}
		switch join.kind {
		case "FULL JOIN", "NATURAL FULL JOIN":
			if w.Dialect().Name() == "mysql" {
				return ErrUnsupportedByDialect
			}
		case "JOIN LATERAL", "LEFT JOIN LATERAL", "CROSS JOIN LATERAL":
			if w.Dialect().Name() == "sqlite" {
				return ErrUnsupportedByDialect
			}
		}
		w.RegisterTable(join.source.TableAST())
	}
	w.WriteString("SELECT ")
	if e != nil {
		if len(e.distinctOn) > 0 {
			w.WriteString("DISTINCT ON (")
			for i, expr := range e.distinctOn {
				if i > 0 {
					w.WriteString(", ")
				}
				w.Check(appendNode(w, orderTarget(q.cols(), expr)))
			}
			w.WriteString(") ")
		} else if e.distinct {
			w.WriteString("DISTINCT ")
		}
	}
	w.Check(appendProjection(w, cols))
	if q.from != nil {
		w.WriteString(" FROM ")
		w.Check(q.from.AppendTableSQL(w))
	}
	for _, join := range q.joins {
		w.WriteByte(' ')
		w.WriteString(join.kind)
		w.WriteByte(' ')
		w.Check(join.source.AppendTableSQL(w))
		if len(join.usingCols) > 0 {
			w.WriteString(" USING (")
			for i, col := range join.usingCols {
				if i > 0 {
					w.WriteString(", ")
				}
				w.WriteValidatedIdent(col)
			}
			w.WriteByte(')')
		} else if !join.omitOn {
			if isNoOp(join.on) {
				return fmt.Errorf("deform: %s requires a non-empty ON condition; use CrossJoin or deform.True() for an unconditional join", join.kind)
			}
			w.WriteString(" ON ")
			w.Check(appendNode(w, join.on))
		}
	}
	if !isNoOp(q.where) {
		w.WriteString(" WHERE ")
		w.Check(appendNode(w, q.where))
	}
	if len(q.groups) > 0 {
		w.WriteString(" GROUP BY ")
		for i, group := range q.groups {
			if i > 0 {
				w.WriteString(", ")
			}
			// A name would resolve to an input column first, and repeating the
			// expression would bind new parameters that PostgreSQL cannot match.
			if pos := projectedAlias(q.cols(), group); pos > 0 {
				w.WriteInt(pos)
			} else {
				w.Check(appendNode(w, group))
			}
		}
	}
	if !isNoOp(q.having) {
		w.WriteString(" HAVING ")
		w.Check(appendNode(w, q.having))
	}
	if e != nil && len(e.windows) > 0 {
		w.WriteString(" WINDOW ")
		for i, win := range e.windows {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteValidatedIdent(win.name)
			w.WriteString(" AS (")
			w.Check(win.spec.AppendSQL(w))
			w.WriteByte(')')
		}
	}
	return nil
}

func (q *SelectQuery[R]) appendSelectTail(w *ast.Writer) error {
	if (q.hasLimit && q.limit < 0) || (q.hasOffset && q.offset < 0) {
		return fmt.Errorf("deform: LIMIT and OFFSET must be nonnegative")
	}
	var lock, lockWait string
	var lockTables []ast.TableIdent
	var limitExpr, offsetExpr ast.Node
	var hasFetch, fetchWithTies bool
	var fetchCount int
	hasSetOps := false
	if e := q.extra; e != nil {
		lock, lockTables, lockWait = e.lock, e.lockTables, e.lockWait
		limitExpr, offsetExpr = e.limitExpr, e.offsetExpr
		hasFetch, fetchCount, fetchWithTies = e.hasFetch, e.fetchCount, e.fetchWithTies
		hasSetOps = len(e.setOps) > 0
	}
	if hasFetch {
		if fetchCount < 0 {
			return fmt.Errorf("deform: FETCH FIRST count must be nonnegative")
		}
		if w.Dialect().Name() != "postgresql" {
			return ErrUnsupportedByDialect
		}
		if fetchWithTies && len(q.orders) == 0 {
			return fmt.Errorf("deform: FETCH FIRST ... WITH TIES requires ORDER BY")
		}
	}
	if lock != "" {
		d := w.Dialect().Name()
		if d == "sqlite" || hasSetOps || (d == "mysql" && (lock == string(LockNoKeyUpdate) || lock == string(LockKeyShare))) {
			return ErrUnsupportedByDialect
		}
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
	if hasFetch {
		w.WriteString(" FETCH FIRST ")
		w.WriteInt(fetchCount)
		if fetchWithTies {
			w.WriteString(" ROWS WITH TIES")
		} else {
			w.WriteString(" ROWS ONLY")
		}
	}
	if lock != "" {
		w.WriteByte(' ')
		w.WriteString(lock)
		if len(lockTables) > 0 {
			w.WriteString(" OF ")
			for i, ident := range lockTables {
				if i > 0 {
					w.WriteString(", ")
				}
				name := ident.Alias
				if name == "" {
					_, name = w.Dialect().TableQualifier(w.ResolveTableSchema(ident), ident.Name)
				}
				w.WriteValidatedIdent(name)
			}
		}
		if lockWait != "" {
			w.WriteByte(' ')
			w.WriteString(lockWait)
		}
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

// appendProjection renders output columns, the only place aliases are declared.
func appendProjection(w *ast.Writer, cols []ast.Node) error {
	for i, col := range cols {
		if i > 0 {
			w.WriteString(", ")
		}
		w.Check(appendProjected(w, col))
	}
	return nil
}

func appendProjected(w *ast.Writer, col ast.Node) error {
	switch c := unwrapProjectionNode(col).(type) {
	case *aliasNode:
		if c == nil {
			return errNilExpr
		}
		w.Check(appendNode(w, c.expr))
		w.WriteString(" AS ")
		c.appendName(w)
		return nil
	case *derivedAliasNode:
		if c == nil {
			return errNilExpr
		}
		w.Check(appendNode(w, c.expr))
		w.WriteString(" AS ")
		w.WriteValidatedIdent(c.alias)
		return nil
	}
	return appendNode(w, col)
}

// projectedAlias returns the 1-based position of the output column declared by
// the aliased expression n, or 0 when its name is not projected unambiguously.
func projectedAlias(cols []ast.Node, n ast.Node) int {
	alias, ok := unwrapProjectionNode(n).(*aliasNode)
	if !ok || alias == nil {
		return 0
	}
	pos := 0
	for i, col := range cols {
		name, _, _, named := projectedColInfo(col)
		if !named || !strings.EqualFold(name, alias.alias) {
			continue
		}
		c, declared := unwrapProjectionNode(col).(*aliasNode)
		if pos > 0 || !declared || (c != alias && !sameOrderNode(c, alias)) {
			return 0
		}
		pos = i + 1
	}
	return pos
}

// aliasRef refers to an output column by its declared alias.
type aliasRef struct{ alias *aliasNode }

func (r aliasRef) AppendSQL(w *ast.Writer) error { r.alias.appendName(w); return nil }

// orderTarget resolves an ORDER BY or DISTINCT ON expression to the output column
// it aliases, so the row order matches the projected value.
func orderTarget(cols []ast.Node, n ast.Node) ast.Node {
	if projectedAlias(cols, n) == 0 {
		return n
	}
	return aliasRef{unwrapProjectionNode(n).(*aliasNode)}
}

func (q *SelectQuery[R]) lockAccess() execAccess {
	if q == nil || q.extra == nil || q.extra.lock == "" {
		return accessRead
	}
	switch LockMode(q.extra.lock) {
	case LockShare, LockKeyShare:
		return accessSharedLock
	default:
		return accessExclusiveLock
	}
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
	if q.client.dialect == nil {
		return ErrNoExecutor
	}
	// Compile SQL before resolveExec so dialect checks (e.g. SQLite FOR UPDATE ->
	// ErrUnsupportedByDialect) always precede transaction/executor lock checks.
	query, args, err := q.ToSQL()
	if err != nil {
		return err
	}
	exec, root, inTx, err := q.client.resolveExec(ctx, q.lockAccess())
	if err != nil {
		return err
	}
	if q.plan == nil {
		return fmt.Errorf("deform: query has no scan plan")
	}
	return cur.open(ctx, q.client, exec, root, OpSelect, q.from, query, args, inTx, q.plan.factories, q.plan.columns)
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
	if !q.hasLimit && (q.extra == nil || (q.extra.limitExpr == nil && !q.extra.hasFetch)) {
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
func (*ColQuery[V]) nonNullExpr()                 {}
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
func (q *ColQuery[V]) FromLateral(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().FromLateral(s))
}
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
func (q *ColQuery[V]) CrossJoinLateral(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().CrossJoinLateral(s))
}
func (q *ColQuery[V]) NaturalJoin(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().NaturalJoin(s))
}
func (q *ColQuery[V]) NaturalLeftJoin(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().NaturalLeftJoin(s))
}
func (q *ColQuery[V]) NaturalRightJoin(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().NaturalRightJoin(s))
}
func (q *ColQuery[V]) NaturalFullJoin(s TableSource) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().NaturalFullJoin(s))
}
func (q *ColQuery[V]) JoinUsing(s TableSource, cols ...string) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().JoinUsing(s, cols...))
}
func (q *ColQuery[V]) LeftJoinUsing(s TableSource, cols ...string) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().LeftJoinUsing(s, cols...))
}
func (q *ColQuery[V]) RightJoinUsing(s TableSource, cols ...string) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().RightJoinUsing(s, cols...))
}
func (q *ColQuery[V]) FullJoinUsing(s TableSource, cols ...string) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().FullJoinUsing(s, cols...))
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
func (q *ColQuery[V]) GroupBy(exprs ...Node) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().GroupBy(exprs...))
}
func (q *ColQuery[V]) Having(conds ...BoolExpr) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().Having(conds...))
}
func (q *ColQuery[V]) Window(name string, spec WindowSpec) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().Window(name, spec))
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
func (q *ColQuery[V]) FetchFirst(n int) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().FetchFirst(n))
}
func (q *ColQuery[V]) FetchFirstWithTies(n int) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().FetchFirstWithTies(n))
}
func (q *ColQuery[V]) Distinct() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().Distinct()) }
func (q *ColQuery[V]) DistinctOn(exprs ...Node) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().DistinctOn(exprs...))
}
func (q *ColQuery[V]) ForUpdate() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().ForUpdate()) }
func (q *ColQuery[V]) ForUpdateSkipLocked() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForUpdateSkipLocked())
}
func (q *ColQuery[V]) ForUpdateNoWait() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForUpdateNoWait())
}
func (q *ColQuery[V]) ForNoKeyUpdate() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForNoKeyUpdate())
}
func (q *ColQuery[V]) ForNoKeyUpdateSkipLocked() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForNoKeyUpdateSkipLocked())
}
func (q *ColQuery[V]) ForNoKeyUpdateNoWait() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForNoKeyUpdateNoWait())
}
func (q *ColQuery[V]) ForShare() *ColQuery[V] { return (ColQuery[V]{}).wrap(q.base().ForShare()) }
func (q *ColQuery[V]) ForShareSkipLocked() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForShareSkipLocked())
}
func (q *ColQuery[V]) ForShareNoWait() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForShareNoWait())
}
func (q *ColQuery[V]) ForKeyShare() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForKeyShare())
}
func (q *ColQuery[V]) ForKeyShareSkipLocked() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForKeyShareSkipLocked())
}
func (q *ColQuery[V]) ForKeyShareNoWait() *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForKeyShareNoWait())
}
func (q *ColQuery[V]) ForLock(mode LockMode, opts ...LockOption) *ColQuery[V] {
	return (ColQuery[V]{}).wrap(q.base().ForLock(mode, opts...))
}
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
