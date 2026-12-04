package deform

import (
	"fmt"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

// WithSource is a named query that can appear in a WITH clause.
type WithSource interface {
	TableSource
	cteRecursive() bool
	appendCTEDef(*ast.Writer) error
}

func appendCTEs(w *ast.Writer, ctes []WithSource) error {
	if len(ctes) == 0 {
		return nil
	}
	recursive := false
	for _, cte := range ctes {
		if cte == nil {
			return fmt.Errorf("deform: nil CTE")
		}
		recursive = recursive || cte.cteRecursive()
	}
	w.WriteString("WITH ")
	if recursive {
		w.WriteString("RECURSIVE ")
	}
	for i, cte := range ctes {
		if i > 0 {
			w.WriteString(", ")
		}
		w.Check(cte.appendCTEDef(w))
	}
	w.WriteByte(' ')
	return nil
}

// SubBuilder collects columns; From snapshots the registered projection.
type SubBuilder struct {
	name    string
	cte     bool
	columns []ast.Node
	names   []string
	err     error
}

func NewCTE(name string) *SubBuilder      { return &SubBuilder{name: name, cte: true} }
func NewSub(alias string) *SubBuilder     { return &SubBuilder{name: alias} }
func NewLateral(alias string) *SubBuilder { return NewSub(alias) }

func namedQueryMeta(name string) Meta {
	return newMeta(ast.TableIdent{Name: name, SchemaExplicit: true})
}

func (b *SubBuilder) Col[V any](expr Expr[V]) Col[V] {
	// Column values expose metadata; setColumn itself has a pointer receiver.
	col, ok := expr.(interface{ columnInfo() columnMeta })
	if !ok || col.columnInfo().name == "" || col.columnInfo().override != nil {
		b.err = fmt.Errorf("deform: Col requires a named column; use ColAs for expressions")
		return b.ColAs(expr, "")
	}
	return b.register(expr, col.columnInfo().name)
}

func (b *SubBuilder) ColAs[V any](expr Expr[V], alias string) Col[V] {
	return b.register(ScalarExpr[V]{node: expr}.As(alias), alias)
}

func (b *SubBuilder) register[V any](expr Expr[V], name string) Col[V] {
	if b.err == nil && (strings.TrimSpace(b.name) == "" || strings.TrimSpace(name) == "") {
		b.err = fmt.Errorf("deform: subquery and column names must be nonempty")
	}
	for _, existing := range b.names {
		if existing == name {
			b.err = fmt.Errorf("deform: duplicate subquery column %q", name)
		}
	}
	b.columns = append(ast.CloneSlice(b.columns), expr)
	b.names = append(ast.CloneSlice(b.names), name)
	meta := namedQueryMeta(b.name)
	var result Col[V]
	info := columnMeta{
		ident:          meta.TableAST(),
		handle:         meta.TableHandle(),
		name:           name,
		quotedDouble:   ast.QuoteIdent('"', name),
		quotedBacktick: ast.QuoteIdent('`', name),
	}
	if b.err != nil {
		err := b.err
		info.override = ast.NodeFunc(func(*ast.Writer) error { return err })
	}
	result.setColumn(info)
	return result
}

func (b *SubBuilder) From(src TableSource) *SubQuery {
	return &SubQuery{
		SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: ast.CloneSlice(b.columns)}, from: normalizeSource(src)},
		Meta:        namedQueryMeta(b.name),
		cte:         b.cte,
		err:         b.err,
	}
}

// SubQuery is a dialect-independent SELECT, optionally named as a CTE or table.
type SubQuery struct {
	*SelectQuery[struct{}]
	Meta
	cte bool
	err error
}

func (q *SubQuery) tableSource() TableSource { return q }
func (q *SubQuery) AppendSQL(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	return q.SelectQuery.AppendSQL(w)
}
func (q *SubQuery) AppendTableSQL(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	name := q.TableAST().Name
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("deform: derived table requires an alias")
	}
	if q.cte {
		w.Dialect().WriteIdent(w, name)
		return nil
	}
	w.WriteByte('(')
	w.Append(q)
	w.WriteString(") AS ")
	w.Dialect().WriteIdent(w, name)
	return nil
}
func (*SubQuery) cteRecursive() bool { return false }
func (q *SubQuery) appendCTEDef(w *ast.Writer) error {
	if !q.cte {
		return fmt.Errorf("deform: WITH requires NewCTE, not a derived table")
	}
	w.Dialect().WriteIdent(w, q.TableAST().Name)
	w.WriteString(" AS (")
	w.Append(q)
	w.WriteByte(')')
	return nil
}

func SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return (&Client{}).SelectCol(expr)
}
func SubSelect(exprs ...ast.Node) *SubQuery {
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: append(ast.CloneSlice([]ast.Node(nil)), exprs...)}}}
}

type scalarSubNode struct{ q ast.Node }

func (n *scalarSubNode) AppendSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Append(n.q)
	w.WriteByte(')')
	return nil
}

type existsNode struct {
	sub    ast.Node
	negate bool
}

func (*existsNode) boolNode() {}
func (n *existsNode) AppendSQL(w *ast.Writer) error {
	if n.negate {
		w.WriteString("NOT ")
	}
	w.WriteString("EXISTS (")
	w.Append(n.sub)
	w.WriteByte(')')
	return nil
}

func SubSelectOne() *SubQuery {
	return SubSelect(staticSQL("1"))
}
func Scalar[V any](q ColSubquery[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &scalarSubNode{q: q}}
}
func Exists(sub ast.Node) BoolExpr    { return &existsNode{sub: sub} }
func NotExists(sub ast.Node) BoolExpr { return &existsNode{sub: sub, negate: true} }

// RecursiveCTEBuilder collects the anchor columns and is a recursive table reference.
type RecursiveCTEBuilder struct {
	Meta
	anchor SubBuilder
}

func NewRecursiveCTE(name string) *RecursiveCTEBuilder {
	return &RecursiveCTEBuilder{Meta: namedQueryMeta(name), anchor: *NewCTE(name)}
}
func (b *RecursiveCTEBuilder) AnchorCol[V any](expr Expr[V]) Col[V] { return b.anchor.Col(expr) }
func (b *RecursiveCTEBuilder) AnchorColAs[V any](expr Expr[V], alias string) Col[V] {
	return b.anchor.ColAs(expr, alias)
}
func (b *RecursiveCTEBuilder) AnchorFrom(src TableSource) *RecursiveAnchorBuilder {
	return &RecursiveAnchorBuilder{query: b.anchor.From(src), names: ast.CloneSlice(b.anchor.names)}
}

type RecursiveAnchorBuilder struct {
	query *SubQuery
	names []string
}

func (b *RecursiveAnchorBuilder) UnionAll(fn func(*RecursiveStep) *SubQuery) *RecursiveCTE {
	return b.union("UNION ALL", fn)
}
func (b *RecursiveAnchorBuilder) Union(fn func(*RecursiveStep) *SubQuery) *RecursiveCTE {
	return b.union("UNION", fn)
}
func (b *RecursiveAnchorBuilder) union(kind string, fn func(*RecursiveStep) *SubQuery) *RecursiveCTE {
	step := &RecursiveStep{meta: b.query.Meta, names: ast.CloneSlice(b.names), columns: make([]ast.Node, len(b.names))}
	var recursive *SubQuery
	if fn != nil {
		recursive = fn(step)
	}
	err := step.err
	if recursive == nil {
		err = fmt.Errorf("deform: recursive step requires a query")
	}
	for i, expr := range step.columns {
		if expr == nil {
			err = fmt.Errorf("deform: recursive step missing column %q", step.names[i])
		}
	}
	if recursive != nil {
		clone := *recursive
		query := *recursive.SelectQuery
		query.plan = &selectPlan[struct{}]{columns: ast.CloneSlice(step.columns)}
		clone.SelectQuery = &query
		recursive = &clone
	}
	return &RecursiveCTE{Meta: b.query.Meta, anchor: b.query, recursive: recursive, kind: kind, err: err}
}

// RecursiveStep maps next values to the anchor registration order.
type RecursiveStep struct {
	meta    Meta
	names   []string
	columns []ast.Node
	err     error
}

func (s *RecursiveStep) Next[V any](target Col[V], expr Expr[V]) {
	info := target.columnInfo()
	if info.handle != s.meta.TableHandle() {
		s.err = fmt.Errorf("deform: recursive target is not an anchor column")
		return
	}
	for i, name := range s.names {
		if name != info.name {
			continue
		}
		if s.columns[i] != nil {
			s.err = fmt.Errorf("deform: duplicate recursive target %q", name)
			return
		}
		// CloneSlice protects appends; replacing a registered slot needs a fresh backing array.
		columns := append(ast.CloneSlice([]ast.Node(nil)), s.columns...)
		columns[i] = expr
		s.columns = columns
		return
	}
	s.err = fmt.Errorf("deform: unknown recursive target %q", info.name)
}
func (s *RecursiveStep) From(src TableSource) *SubQuery {
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: ast.CloneSlice(s.columns)}, from: normalizeSource(src)}, err: s.err}
}

type RecursiveCTE struct {
	Meta
	anchor, recursive *SubQuery
	kind              string
	err               error
}

func (*RecursiveCTE) cteRecursive() bool { return true }
func (q *RecursiveCTE) appendCTEDef(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	w.Dialect().WriteIdent(w, q.TableAST().Name)
	w.WriteString(" AS (")
	w.Append(q.anchor)
	w.WriteByte(' ')
	w.WriteString(q.kind)
	w.WriteByte(' ')
	w.Append(q.recursive)
	w.WriteByte(')')
	return nil
}

func (q *SubQuery) with(s *SelectQuery[struct{}]) *SubQuery {
	return with(q, func(clone *SubQuery) { clone.SelectQuery = s })
}
func (q *SubQuery) From(src TableSource) *SubQuery { return q.with(q.SelectQuery.From(src)) }
func (q *SubQuery) Join(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.Join(src, on))
}
func (q *SubQuery) LeftJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.LeftJoin(src, on))
}
func (q *SubQuery) RightJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.RightJoin(src, on))
}
func (q *SubQuery) FullJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.FullJoin(src, on))
}
func (q *SubQuery) CrossJoin(src TableSource) *SubQuery { return q.with(q.SelectQuery.CrossJoin(src)) }
func (q *SubQuery) JoinLateral(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.JoinLateral(src, on))
}
func (q *SubQuery) LeftJoinLateral(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.LeftJoinLateral(src, on))
}
func (q *SubQuery) Where(conds ...BoolExpr) *SubQuery { return q.with(q.SelectQuery.Where(conds...)) }
func (q *SubQuery) OrWhere(conds ...BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.OrWhere(conds...))
}
func (q *SubQuery) WhereIf(ok bool, conds ...BoolExpr) *SubQuery {
	return q.with(q.SelectQuery.WhereIf(ok, conds...))
}
func (q *SubQuery) GroupBy(exprs ...ast.Node) *SubQuery {
	return q.with(q.SelectQuery.GroupBy(exprs...))
}
func (q *SubQuery) Having(conds ...BoolExpr) *SubQuery { return q.with(q.SelectQuery.Having(conds...)) }
func (q *SubQuery) OrderBy(orders ...OrderExpr) *SubQuery {
	return q.with(q.SelectQuery.OrderBy(orders...))
}
func (q *SubQuery) Limit(n int) *SubQuery  { return q.with(q.SelectQuery.Limit(n)) }
func (q *SubQuery) Offset(n int) *SubQuery { return q.with(q.SelectQuery.Offset(n)) }
func (q *SubQuery) Distinct() *SubQuery    { return q.with(q.SelectQuery.Distinct()) }
func (q *SubQuery) DistinctOn(exprs ...ast.Node) *SubQuery {
	return q.with(q.SelectQuery.DistinctOn(exprs...))
}

func (b *RecursiveAnchorBuilder) with(q *SubQuery) *RecursiveAnchorBuilder {
	return with(b, func(clone *RecursiveAnchorBuilder) { clone.query = q })
}
func (b *RecursiveAnchorBuilder) Join(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.Join(src, on))
}
func (b *RecursiveAnchorBuilder) LeftJoin(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.LeftJoin(src, on))
}
func (b *RecursiveAnchorBuilder) Where(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.Where(conds...))
}
func (b *RecursiveAnchorBuilder) OrWhere(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.OrWhere(conds...))
}
func (b *RecursiveAnchorBuilder) WhereIf(ok bool, conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.WhereIf(ok, conds...))
}
func (b *RecursiveAnchorBuilder) GroupBy(exprs ...ast.Node) *RecursiveAnchorBuilder {
	return b.with(b.query.GroupBy(exprs...))
}
func (b *RecursiveAnchorBuilder) Having(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.query.Having(conds...))
}
func (b *RecursiveAnchorBuilder) Distinct() *RecursiveAnchorBuilder {
	return b.with(b.query.Distinct())
}
