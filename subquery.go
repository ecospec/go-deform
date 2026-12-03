package deform

import (
	"fmt"
	"strings"
	"unique"

	"github.com/go-deform/deform/internal/ast"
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
		if err := cte.appendCTEDef(w); err != nil {
			return err
		}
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
	ident := ast.TableIdent{Name: name, SchemaExplicit: true}
	return Meta{ident: ident, handle: unique.Make(ident)}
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
	info := columnMeta{ident: meta.ident, handle: meta.handle, name: name}
	if b.err != nil {
		err := b.err
		info.override = ast.NodeFunc(func(*ast.Writer) error { return err })
	}
	result.setColumn(info)
	return result
}

func (b *SubBuilder) From(src TableSource) *SubQuery {
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{columns: ast.CloneSlice(b.columns), from: src}, Meta: namedQueryMeta(b.name), cte: b.cte, err: b.err}
}

// SubQuery is a dialect-independent SELECT, optionally named as a CTE or table.
type SubQuery struct {
	*SelectQuery[struct{}]
	Meta
	cte bool
	err error
}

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
	if strings.TrimSpace(q.ident.Name) == "" {
		return fmt.Errorf("deform: derived table requires an alias")
	}
	if q.cte {
		w.Dialect().WriteIdent(w, q.ident.Name)
		return nil
	}
	w.WriteByte('(')
	if err := q.AppendSQL(w); err != nil {
		return err
	}
	w.WriteString(") AS ")
	w.Dialect().WriteIdent(w, q.ident.Name)
	return nil
}
func (*SubQuery) cteRecursive() bool { return false }
func (q *SubQuery) appendCTEDef(w *ast.Writer) error {
	if !q.cte {
		return fmt.Errorf("deform: WITH requires NewCTE, not a derived table")
	}
	w.Dialect().WriteIdent(w, q.ident.Name)
	w.WriteString(" AS (")
	if err := q.AppendSQL(w); err != nil {
		return err
	}
	w.WriteByte(')')
	return nil
}

func SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return (&Client{}).SelectCol(expr)
}
func SubSelect(exprs ...ast.Node) *SubQuery {
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{columns: append(ast.CloneSlice([]ast.Node(nil)), exprs...)}}
}
func SubSelectOne() *SubQuery {
	return SubSelect(ast.NodeFunc(func(w *ast.Writer) error { w.WriteString("1"); return nil }))
}
func Scalar[V any](q ColSubquery[V]) ScalarExpr[V] {
	return ScalarExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteByte('(')
		if err := q.AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
		return nil
	})}
}
func Exists(sub ast.Node) BoolExpr    { return exists(sub, false) }
func NotExists(sub ast.Node) BoolExpr { return exists(sub, true) }
func exists(sub ast.Node, negate bool) BoolExpr {
	return boolSQL(func(w *ast.Writer) error {
		if negate {
			w.WriteString("NOT ")
		}
		w.WriteString("EXISTS (")
		if err := sub.AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
		return nil
	})
}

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
		query.columns = ast.CloneSlice(step.columns)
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
	if info.handle != s.meta.handle {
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
	return &SubQuery{SelectQuery: &SelectQuery[struct{}]{columns: ast.CloneSlice(s.columns), from: src}, err: s.err}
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
	w.Dialect().WriteIdent(w, q.ident.Name)
	w.WriteString(" AS (")
	if err := q.anchor.AppendSQL(w); err != nil {
		return err
	}
	w.WriteByte(' ')
	w.WriteString(q.kind)
	w.WriteByte(' ')
	if err := q.recursive.AppendSQL(w); err != nil {
		return err
	}
	w.WriteByte(')')
	return nil
}

func (q *SubQuery) From(src TableSource) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.From(src)
	return &clone
}

func (q *SubQuery) Join(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Join(src, on)
	return &clone
}

func (b *RecursiveAnchorBuilder) Join(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.Join(src, on)
	return &clone
}

func (q *SubQuery) LeftJoin(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.LeftJoin(src, on)
	return &clone
}

func (b *RecursiveAnchorBuilder) LeftJoin(src TableSource, on BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.LeftJoin(src, on)
	return &clone
}

func (q *SubQuery) RightJoin(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.RightJoin(src, on)
	return &clone
}

func (q *SubQuery) FullJoin(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.FullJoin(src, on)
	return &clone
}

func (q *SubQuery) CrossJoin(src TableSource) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.CrossJoin(src)
	return &clone
}

func (q *SubQuery) JoinLateral(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.JoinLateral(src, on)
	return &clone
}

func (q *SubQuery) LeftJoinLateral(src TableSource, on BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.LeftJoinLateral(src, on)
	return &clone
}

func (q *SubQuery) Where(conds ...BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Where(conds...)
	return &clone
}

func (b *RecursiveAnchorBuilder) Where(conds ...BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.Where(conds...)
	return &clone
}

func (q *SubQuery) OrWhere(conds ...BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.OrWhere(conds...)
	return &clone
}

func (b *RecursiveAnchorBuilder) OrWhere(conds ...BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.OrWhere(conds...)
	return &clone
}

func (q *SubQuery) WhereIf(ok bool, conds ...BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.WhereIf(ok, conds...)
	return &clone
}

func (b *RecursiveAnchorBuilder) WhereIf(ok bool, conds ...BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.WhereIf(ok, conds...)
	return &clone
}

func (q *SubQuery) GroupBy(exprs ...ast.Node) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.GroupBy(exprs...)
	return &clone
}

func (b *RecursiveAnchorBuilder) GroupBy(exprs ...ast.Node) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.GroupBy(exprs...)
	return &clone
}

func (q *SubQuery) Having(conds ...BoolExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Having(conds...)
	return &clone
}

func (b *RecursiveAnchorBuilder) Having(conds ...BoolExpr) *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.Having(conds...)
	return &clone
}

func (q *SubQuery) OrderBy(orders ...OrderExpr) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.OrderBy(orders...)
	return &clone
}

func (q *SubQuery) Limit(n int) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Limit(n)
	return &clone
}

func (q *SubQuery) Offset(n int) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Offset(n)
	return &clone
}

func (q *SubQuery) Distinct() *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.Distinct()
	return &clone
}

func (b *RecursiveAnchorBuilder) Distinct() *RecursiveAnchorBuilder {
	clone := *b
	clone.query = b.query.Distinct()
	return &clone
}

func (q *SubQuery) DistinctOn(exprs ...ast.Node) *SubQuery {
	clone := *q
	clone.SelectQuery = q.SelectQuery.DistinctOn(exprs...)
	return &clone
}
