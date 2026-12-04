package deform

import (
	"fmt"
	"strings"
	"unique"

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
		if cte == nil || cte.tableSource() == nil {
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

func NewCTE(name string) *SubBuilder {
	return &SubBuilder{name: name, cte: true, err: validateSubIdent(name, "subquery name")}
}
func NewSub(alias string) *SubBuilder {
	return &SubBuilder{name: alias, err: validateSubIdent(alias, "subquery name")}
}
func NewLateral(alias string) *SubBuilder { return NewSub(alias) }

func namedQueryMeta(name string) Meta {
	return newMeta(ast.TableIdent{Name: name, SchemaExplicit: true})
}

func validateSubIdent(name, kind string) error {
	if strings.IndexByte(name, 0) >= 0 {
		return errNULIdentifier
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("deform: %s must be nonempty", kind)
	}
	return nil
}

func (b *SubBuilder) Col[V any](expr Expr[V]) Col[V] {
	var out Col[V]
	if b == nil {
		return out
	}
	out.setColumn(b.colInfo(expr))
	return out
}

func (b *SubBuilder) ColAs[V any](expr Expr[V], alias string) Col[V] {
	var out Col[V]
	if b == nil {
		return out
	}
	out.setColumn(b.colAsInfo(expr, alias))
	return out
}

// NullCol registers a named column on the subquery/CTE as a nullable NullCol[V] handle.
func (b *SubBuilder) NullCol[V any](expr Expr[V]) NullCol[V] {
	var out NullCol[V]
	if b == nil {
		return out
	}
	out.setColumn(b.colInfo(expr))
	return out
}

// NullColAs registers an aliased expression on the subquery/CTE as a nullable NullCol[V] handle.
func (b *SubBuilder) NullColAs[V any](expr Expr[V], alias string) NullCol[V] {
	var out NullCol[V]
	if b == nil {
		return out
	}
	out.setColumn(b.colAsInfo(expr, alias))
	return out
}

func (b *SubBuilder) colInfo[V any](expr Expr[V]) columnMeta {
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		if b.err == nil {
			b.err = err
		}
		return b.registerInfo(errorNode{b.err}, "")
	}
	// Column values expose metadata; setColumn itself has a pointer receiver.
	col, ok := expr.(interface{ columnInfo() columnMeta })
	if !ok || col.columnInfo().name == "" || col.columnInfo().override != nil {
		if b.err == nil {
			b.err = fmt.Errorf("deform: Col requires a named column; use ColAs for expressions")
		}
		return b.colAsInfo(expr, "")
	}
	return b.registerInfo(unwrapped, col.columnInfo().name)
}

func (b *SubBuilder) colAsInfo[V any](expr Expr[V], alias string) columnMeta {
	unwrapped, err := unwrapExpr(expr)
	if err != nil && b.err == nil {
		b.err = err
	}
	return b.registerInfo(ScalarExpr[V]{node: unwrapped}.As(alias), alias)
}

func (b *SubBuilder) registerInfo(expr ast.Node, name string) columnMeta {
	if b.err == nil {
		if err := validateSubIdent(b.name, "subquery name"); err != nil {
			b.err = err
		} else if err := validateSubIdent(name, "subquery column name"); err != nil {
			b.err = err
		}
	}
	for _, existing := range b.names {
		if existing == name {
			if b.err == nil {
				b.err = fmt.Errorf("deform: duplicate subquery column %q", name)
			}
		}
	}
	b.columns = append(ast.CloneSlice(b.columns), expr)
	b.names = append(ast.CloneSlice(b.names), name)
	meta := namedQueryMeta(b.name)
	info := columnMeta{
		ident:          meta.TableAST(),
		handle:         meta.TableHandle(),
		name:           name,
		quotedDouble:   ast.QuoteIdent('"', name),
		quotedBacktick: ast.QuoteIdent('`', name),
	}
	if b.err != nil {
		err := b.err
		info.override = errorNode{err: err}
	}
	return info
}

func (b *SubBuilder) From(src TableSource) *SubQuery {
	if b == nil {
		return &SubQuery{err: fmt.Errorf("deform: nil subquery builder")}
	}
	err := b.err
	if err == nil {
		err = validateSubIdent(b.name, "subquery name")
	}
	norm := normalizeSource(src)
	if err == nil && norm == nil {
		err = fmt.Errorf("deform: subquery FROM requires a table source")
	}
	return &SubQuery{
		SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: ast.CloneSlice(b.columns)}, from: norm},
		Meta:        namedQueryMeta(b.name),
		cte:         b.cte,
		err:         err,
	}
}

// SubQuery is a dialect-independent SELECT, optionally named as a CTE or table.
type SubQuery struct {
	*SelectQuery[struct{}]
	Meta
	cte bool
	err error
}

func (q *SubQuery) isNil() bool { return q == nil }
func (q *SubQuery) tableSource() TableSource {
	if q == nil {
		return nil
	}
	return q
}
func (q *SubQuery) TableAST() ast.TableIdent {
	if q == nil {
		return ast.TableIdent{}
	}
	return q.Meta.TableAST()
}
func (q *SubQuery) TableHandle() unique.Handle[ast.TableIdent] {
	if q == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return q.Meta.TableHandle()
}
func (q *SubQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil subquery")
	}
	if q.err != nil {
		return q.err
	}
	if q.SelectQuery == nil {
		return fmt.Errorf("deform: nil subquery")
	}
	return q.SelectQuery.AppendSQL(w)
}
func (q *SubQuery) AppendTableSQL(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil subquery")
	}
	if q.err != nil {
		return q.err
	}
	name := q.TableAST().Name
	if err := validateSubIdent(name, "derived table alias"); err != nil {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("deform: derived table requires an alias")
		}
		return err
	}
	if q.cte {
		w.WriteValidatedIdent(name)
		return nil
	}
	w.WriteByte('(')
	w.Append(q)
	w.WriteString(") AS ")
	w.WriteValidatedIdent(name)
	return nil
}
func (*SubQuery) cteRecursive() bool { return false }
func (q *SubQuery) appendCTEDef(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil CTE")
	}
	if q.err != nil {
		return q.err
	}
	if !q.cte {
		return fmt.Errorf("deform: WITH requires NewCTE, not a derived table")
	}
	name := q.TableAST().Name
	if err := validateSubIdent(name, "CTE name"); err != nil {
		return err
	}
	w.WriteValidatedIdent(name)
	w.WriteString(" AS (")
	w.Append(q)
	w.WriteByte(')')
	return nil
}

func SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return (&Client{}).SelectCol(expr)
}
func SubSelect(exprs ...ast.Node) *SubQuery {
	cols := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		cols[i] = sanitizeNode(e)
	}
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: cols}}}
}

type scalarSubNode struct{ q ast.Node }

func (n *scalarSubNode) AppendSQL(w *ast.Writer) error {
	if n == nil || n.q == nil {
		return fmt.Errorf("deform: nil scalar subquery")
	}
	w.WriteByte('(')
	w.Check(appendNode(w, n.q))
	w.WriteByte(')')
	return nil
}

type existsNode struct {
	sub    ast.Node
	negate bool
}

func (*existsNode) boolNode() {}
func (n *existsNode) AppendSQL(w *ast.Writer) error {
	if n == nil || n.sub == nil {
		return fmt.Errorf("deform: nil EXISTS subquery")
	}
	if n.negate {
		w.WriteString("NOT ")
	}
	w.WriteString("EXISTS (")
	w.Check(appendNode(w, n.sub))
	w.WriteByte(')')
	return nil
}

func unwrapSubquery[V any](q ColSubquery[V]) ast.Node {
	if q == nil {
		return errorNode{err: fmt.Errorf("deform: nil scalar subquery")}
	}
	if cq, ok := any(q).(*ColQuery[V]); ok {
		if cq == nil || cq.SelectQuery == nil {
			return errorNode{err: fmt.Errorf("deform: nil scalar subquery")}
		}
		return cq.SelectQuery
	}
	if isNilUnknown(q) {
		return errorNode{err: fmt.Errorf("deform: nil scalar subquery")}
	}
	return q
}

func SubSelectOne() *SubQuery {
	return SubSelect(staticSQL("1"))
}
func Scalar[V any](q ColSubquery[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: &scalarSubNode{q: unwrapSubquery(q)}}
}
func Exists(sub ast.Node) BoolExpr    { return &existsNode{sub: sanitizeNode(sub)} }
func NotExists(sub ast.Node) BoolExpr { return &existsNode{sub: sanitizeNode(sub), negate: true} }

// RecursiveCTEBuilder collects the anchor columns and is a recursive table reference.
type RecursiveCTEBuilder struct {
	Meta
	anchor SubBuilder
	err    error
}

func NewRecursiveCTE(name string) *RecursiveCTEBuilder {
	return &RecursiveCTEBuilder{
		Meta:   namedQueryMeta(name),
		anchor: *NewCTE(name),
		err:    validateSubIdent(name, "recursive CTE name"),
	}
}
func (b *RecursiveCTEBuilder) tableSource() TableSource {
	if b == nil {
		return nil
	}
	return b
}
func (b *RecursiveCTEBuilder) TableAST() ast.TableIdent {
	if b == nil || b.err != nil {
		return ast.TableIdent{}
	}
	return b.Meta.TableAST()
}
func (b *RecursiveCTEBuilder) TableHandle() unique.Handle[ast.TableIdent] {
	if b == nil || b.err != nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return b.Meta.TableHandle()
}
func (b *RecursiveCTEBuilder) AppendTableSQL(w *ast.Writer) error {
	if b == nil {
		return fmt.Errorf("deform: nil recursive CTE")
	}
	if b.err != nil {
		return b.err
	}
	return b.Meta.AppendTableSQL(w)
}
func (b *RecursiveCTEBuilder) AnchorCol[V any](expr Expr[V]) Col[V] {
	if b == nil {
		var zero Col[V]
		return zero
	}
	return b.anchor.Col(expr)
}
func (b *RecursiveCTEBuilder) AnchorColAs[V any](expr Expr[V], alias string) Col[V] {
	if b == nil {
		var zero Col[V]
		return zero
	}
	return b.anchor.ColAs(expr, alias)
}
func (b *RecursiveCTEBuilder) AnchorFrom(src TableSource) *RecursiveAnchorBuilder {
	if b == nil {
		return &RecursiveAnchorBuilder{query: &SubQuery{err: fmt.Errorf("deform: nil recursive CTE builder")}}
	}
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
	if b == nil || b.query == nil {
		return &RecursiveCTE{err: fmt.Errorf("deform: nil recursive anchor")}
	}
	step := &RecursiveStep{meta: b.query.Meta, names: ast.CloneSlice(b.names), columns: make([]ast.Node, len(b.names))}
	var recursive *SubQuery
	if fn != nil {
		recursive = fn(step)
	}
	err := b.query.err
	if err == nil {
		err = step.err
	}
	if err == nil && recursive == nil {
		err = fmt.Errorf("deform: recursive step requires a query")
	}
	if err == nil && recursive.err != nil {
		err = recursive.err
	}
	for i, expr := range step.columns {
		if expr == nil {
			if err == nil {
				err = fmt.Errorf("deform: recursive step missing column %q", step.names[i])
			}
		}
	}
	if recursive != nil && recursive.SelectQuery != nil {
		clone := *recursive
		query := *recursive.SelectQuery
		query.plan = &selectPlan[struct{}]{columns: ast.CloneSlice(step.columns)}
		clone.SelectQuery = &query
		recursive = &clone
	} else if err == nil {
		err = fmt.Errorf("deform: recursive step requires a query")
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
	if s == nil {
		return
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		if s.err == nil {
			s.err = err
		}
		return
	}
	info := target.columnInfo()
	if info.handle == (unique.Handle[ast.TableIdent]{}) || info.handle != s.meta.TableHandle() {
		if s.err == nil {
			s.err = fmt.Errorf("deform: recursive target is not an anchor column")
		}
		return
	}
	for i, name := range s.names {
		if name != info.name {
			continue
		}
		if s.columns[i] != nil {
			if s.err == nil {
				s.err = fmt.Errorf("deform: duplicate recursive target %q", name)
			}
			return
		}
		// CloneSlice protects appends; replacing a registered slot needs a fresh backing array.
		columns := append(ast.CloneSlice([]ast.Node(nil)), s.columns...)
		columns[i] = unwrapped
		s.columns = columns
		return
	}
	if s.err == nil {
		s.err = fmt.Errorf("deform: unknown recursive target %q", info.name)
	}
}
func (s *RecursiveStep) From(src TableSource) *SubQuery {
	if s == nil {
		return &SubQuery{err: fmt.Errorf("deform: nil recursive step")}
	}
	err := s.err
	norm := normalizeSource(src)
	if err == nil && norm == nil {
		err = fmt.Errorf("deform: recursive step FROM requires a table source")
	}
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: ast.CloneSlice(s.columns)}, from: norm}, err: err}
}

type RecursiveCTE struct {
	Meta
	anchor, recursive *SubQuery
	kind              string
	err               error
}

func (q *RecursiveCTE) isNil() bool { return q == nil }
func (q *RecursiveCTE) tableSource() TableSource {
	if q == nil {
		return nil
	}
	return q
}
func (q *RecursiveCTE) TableAST() ast.TableIdent {
	if q == nil {
		return ast.TableIdent{}
	}
	return q.Meta.TableAST()
}
func (q *RecursiveCTE) TableHandle() unique.Handle[ast.TableIdent] {
	if q == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return q.Meta.TableHandle()
}
func (q *RecursiveCTE) AppendTableSQL(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil recursive CTE")
	}
	if q.err != nil {
		return q.err
	}
	return q.Meta.AppendTableSQL(w)
}
func (*RecursiveCTE) cteRecursive() bool { return true }
func (q *RecursiveCTE) appendCTEDef(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil recursive CTE")
	}
	if q.err != nil {
		return q.err
	}
	name := q.TableAST().Name
	if err := validateSubIdent(name, "recursive CTE name"); err != nil {
		return err
	}
	w.WriteValidatedIdent(name)
	w.WriteString(" AS (")
	w.Append(q.anchor)
	w.WriteByte(' ')
	w.WriteString(q.kind)
	w.WriteByte(' ')
	w.Append(q.recursive)
	w.WriteByte(')')
	return nil
}

func (q *SubQuery) base() *SelectQuery[struct{}] {
	if q == nil {
		return nil
	}
	return q.SelectQuery
}
func (q *SubQuery) with(s *SelectQuery[struct{}]) *SubQuery {
	if q == nil {
		return &SubQuery{err: fmt.Errorf("deform: nil subquery")}
	}
	return with(q, func(clone *SubQuery) { clone.SelectQuery = s })
}
func (q *SubQuery) From(src TableSource) *SubQuery { return q.with(q.base().From(src)) }
func (q *SubQuery) Join(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().Join(src, on))
}
func (q *SubQuery) LeftJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().LeftJoin(src, on))
}
func (q *SubQuery) RightJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().RightJoin(src, on))
}
func (q *SubQuery) FullJoin(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().FullJoin(src, on))
}
func (q *SubQuery) CrossJoin(src TableSource) *SubQuery { return q.with(q.base().CrossJoin(src)) }
func (q *SubQuery) JoinLateral(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().JoinLateral(src, on))
}
func (q *SubQuery) LeftJoinLateral(src TableSource, on BoolExpr) *SubQuery {
	return q.with(q.base().LeftJoinLateral(src, on))
}
func (q *SubQuery) Where(conds ...BoolExpr) *SubQuery   { return q.with(q.base().Where(conds...)) }
func (q *SubQuery) OrWhere(conds ...BoolExpr) *SubQuery { return q.with(q.base().OrWhere(conds...)) }
func (q *SubQuery) WhereIf(ok bool, conds ...BoolExpr) *SubQuery {
	return q.with(q.base().WhereIf(ok, conds...))
}
func (q *SubQuery) GroupBy(exprs ...ast.Node) *SubQuery {
	return q.with(q.base().GroupBy(exprs...))
}
func (q *SubQuery) Having(conds ...BoolExpr) *SubQuery { return q.with(q.base().Having(conds...)) }
func (q *SubQuery) OrderBy(orders ...OrderExpr) *SubQuery {
	return q.with(q.base().OrderBy(orders...))
}
func (q *SubQuery) Limit(n int) *SubQuery  { return q.with(q.base().Limit(n)) }
func (q *SubQuery) Offset(n int) *SubQuery { return q.with(q.base().Offset(n)) }
func (q *SubQuery) Distinct() *SubQuery    { return q.with(q.base().Distinct()) }
func (q *SubQuery) DistinctOn(exprs ...ast.Node) *SubQuery {
	return q.with(q.base().DistinctOn(exprs...))
}

func (b *RecursiveAnchorBuilder) baseQuery() *SubQuery {
	if b == nil {
		return nil
	}
	return b.query
}
func (b *RecursiveAnchorBuilder) with(q *SubQuery) *RecursiveAnchorBuilder {
	if b == nil {
		return &RecursiveAnchorBuilder{query: q}
	}
	return with(b, func(clone *RecursiveAnchorBuilder) { clone.query = q })
}
func (b *RecursiveAnchorBuilder) Join(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Join(src, on))
}
func (b *RecursiveAnchorBuilder) LeftJoin(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().LeftJoin(src, on))
}
func (b *RecursiveAnchorBuilder) Where(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Where(conds...))
}
func (b *RecursiveAnchorBuilder) OrWhere(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().OrWhere(conds...))
}
func (b *RecursiveAnchorBuilder) WhereIf(ok bool, conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().WhereIf(ok, conds...))
}
func (b *RecursiveAnchorBuilder) GroupBy(exprs ...ast.Node) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().GroupBy(exprs...))
}
func (b *RecursiveAnchorBuilder) Having(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Having(conds...))
}
func (b *RecursiveAnchorBuilder) Distinct() *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Distinct())
}
