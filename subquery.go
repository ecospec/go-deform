package deform

import (
	"fmt"
	"strconv"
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
	meta    Meta
	cte     bool
	columns []ast.Node
	names   []string
	err     error
}

func NewCTE(name string) *SubBuilder {
	return &SubBuilder{name: name, meta: namedQueryMeta(name), cte: true, err: validateSubIdent(name, "subquery name")}
}
func NewSub(alias string) *SubBuilder {
	return &SubBuilder{name: alias, meta: namedQueryMeta(alias), err: validateSubIdent(alias, "subquery name")}
}
func NewLateral(alias string) *SubBuilder { return NewSub(alias) }

func namedQueryMeta(name string) Meta {
	return newMeta(ast.TableIdent{UID: nextTableUID(), Name: name, SchemaExplicit: true})
}

func namedQueryMetaShared(name string) Meta {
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
	meta := b.meta
	if meta.meta == nil {
		meta = namedQueryMeta(b.name)
		b.meta = meta
	}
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
	meta := b.meta
	if meta.meta == nil {
		meta = namedQueryMeta(b.name)
	}
	return &SubQuery{
		SelectQuery: &SelectQuery[struct{}]{plan: &selectPlan[struct{}]{columns: ast.CloneSlice(b.columns)}, from: norm},
		Meta:        meta,
		cte:         b.cte,
		err:         err,
	}
}

// SubQuery is a dialect-independent SELECT, optionally named as a CTE or table.
type SubQuery struct {
	*SelectQuery[struct{}]
	Meta
	cte          bool
	materialized string
	err          error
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
	if q.materialized != "" {
		return fmt.Errorf("deform: %s is only valid for CTEs", q.materialized)
	}
	w.WriteByte('(')
	w.Append(q)
	w.WriteString(") AS ")
	w.WriteValidatedIdent(name)
	return nil
}
func (*SubQuery) cteRecursive() bool { return false }
func (q *SubQuery) Materialized() *SubQuery {
	if q == nil {
		return &SubQuery{err: fmt.Errorf("deform: nil subquery")}
	}
	return with(q, func(clone *SubQuery) { clone.materialized = "MATERIALIZED" })
}
func (q *SubQuery) NotMaterialized() *SubQuery {
	if q == nil {
		return &SubQuery{err: fmt.Errorf("deform: nil subquery")}
	}
	return with(q, func(clone *SubQuery) { clone.materialized = "NOT MATERIALIZED" })
}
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
	if q.materialized != "" && w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	name := q.TableAST().Name
	if err := validateSubIdent(name, "CTE name"); err != nil {
		return err
	}
	w.WriteValidatedIdent(name)
	w.WriteString(" AS ")
	if q.materialized != "" {
		w.WriteString(q.materialized)
		w.WriteByte(' ')
	}
	w.WriteByte('(')
	w.Append(q)
	w.WriteByte(')')
	return nil
}

func SelectCol[V any](expr Expr[V]) *ColQuery[V] {
	return (&Client{}).SelectCol(expr)
}
func SubSelect(exprs ...Node) *SubQuery {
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
func Exists(sub Node) BoolExpr    { return &existsNode{sub: sanitizeNode(sub)} }
func NotExists(sub Node) BoolExpr { return &existsNode{sub: sanitizeNode(sub), negate: true} }

// RecursiveCTEBuilder collects the anchor columns and is a recursive table reference.
type RecursiveCTEBuilder struct {
	Meta
	anchor SubBuilder
	err    error
}

func NewRecursiveCTE(name string) *RecursiveCTEBuilder {
	anchor := *NewCTE(name)
	return &RecursiveCTEBuilder{
		Meta:   anchor.meta,
		anchor: anchor,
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

type recursiveSearch struct {
	mode   string // "BREADTH" or "DEPTH"
	cols   []string
	seqCol string
}

type recursiveCycle struct {
	cols       []string
	markCol    string
	cycleVal   any
	defaultVal any
	pathCol    string
}

type RecursiveCTE struct {
	Meta
	anchor, recursive *SubQuery
	kind              string
	materialized      string
	search            *recursiveSearch
	cycle             *recursiveCycle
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

func (q *RecursiveCTE) Materialized() *RecursiveCTE {
	if q == nil {
		return &RecursiveCTE{err: fmt.Errorf("deform: nil recursive CTE")}
	}
	return with(q, func(clone *RecursiveCTE) { clone.materialized = "MATERIALIZED" })
}
func (q *RecursiveCTE) NotMaterialized() *RecursiveCTE {
	if q == nil {
		return &RecursiveCTE{err: fmt.Errorf("deform: nil recursive CTE")}
	}
	return with(q, func(clone *RecursiveCTE) { clone.materialized = "NOT MATERIALIZED" })
}

type RecursiveSearchBuilder struct {
	cte  *RecursiveCTE
	mode string
	cols []string
	err  error
}

func (q *RecursiveCTE) searchBuilder(mode string, cols []ColumnRef) *RecursiveSearchBuilder {
	names, err := validateRecursiveCols(q, cols, "SEARCH")
	return &RecursiveSearchBuilder{cte: q, mode: mode, cols: names, err: err}
}

func (q *RecursiveCTE) SearchBreadthFirst(cols ...ColumnRef) *RecursiveSearchBuilder {
	return q.searchBuilder("BREADTH", cols)
}
func (q *RecursiveCTE) SearchDepthFirst(cols ...ColumnRef) *RecursiveSearchBuilder {
	return q.searchBuilder("DEPTH", cols)
}
func (b *RecursiveSearchBuilder) Set(seqCol string) *RecursiveCTE {
	if b == nil || b.cte == nil {
		return &RecursiveCTE{err: fmt.Errorf("deform: nil recursive CTE")}
	}
	if b.err != nil {
		return with(b.cte, func(clone *RecursiveCTE) { clone.err = b.err })
	}
	if err := validateSubIdent(seqCol, "SEARCH sequence column"); err != nil {
		return with(b.cte, func(clone *RecursiveCTE) { clone.err = err })
	}
	return with(b.cte, func(clone *RecursiveCTE) {
		clone.search = &recursiveSearch{
			mode:   b.mode,
			cols:   ast.CloneSlice(b.cols),
			seqCol: seqCol,
		}
	})
}

type RecursiveCycleBuilder struct {
	cte  *RecursiveCTE
	cols []string
	err  error
}

type RecursiveCycleUsing struct {
	cte        *RecursiveCTE
	cols       []string
	markCol    string
	cycleVal   any
	defaultVal any
	err        error
}

func (q *RecursiveCTE) Cycle(cols ...ColumnRef) *RecursiveCycleBuilder {
	names, err := validateRecursiveCols(q, cols, "CYCLE")
	return &RecursiveCycleBuilder{cte: q, cols: names, err: err}
}

func (b *RecursiveCycleBuilder) Set(markCol string, cycleVal, defaultVal any) *RecursiveCycleUsing {
	if b == nil || b.cte == nil {
		return &RecursiveCycleUsing{err: fmt.Errorf("deform: nil recursive CTE")}
	}
	if b.err != nil {
		return &RecursiveCycleUsing{cte: b.cte, err: b.err}
	}
	if err := validateSubIdent(markCol, "CYCLE mark column"); err != nil {
		return &RecursiveCycleUsing{cte: b.cte, err: err}
	}
	if err := validateCycleLiteral(cycleVal); err != nil {
		return &RecursiveCycleUsing{cte: b.cte, err: err}
	}
	if err := validateCycleLiteral(defaultVal); err != nil {
		return &RecursiveCycleUsing{cte: b.cte, err: err}
	}
	return &RecursiveCycleUsing{
		cte:        b.cte,
		cols:       b.cols,
		markCol:    markCol,
		cycleVal:   cycleVal,
		defaultVal: defaultVal,
	}
}

func (u *RecursiveCycleUsing) Using(pathCol string) *RecursiveCTE {
	if u == nil || u.cte == nil {
		return &RecursiveCTE{err: fmt.Errorf("deform: nil recursive CTE")}
	}
	if u.err != nil {
		return with(u.cte, func(clone *RecursiveCTE) { clone.err = u.err })
	}
	if err := validateSubIdent(pathCol, "CYCLE path column"); err != nil {
		return with(u.cte, func(clone *RecursiveCTE) { clone.err = err })
	}
	if pathCol == u.markCol {
		return with(u.cte, func(clone *RecursiveCTE) {
			clone.err = fmt.Errorf("deform: CYCLE mark and path columns must differ")
		})
	}
	return with(u.cte, func(clone *RecursiveCTE) {
		clone.cycle = &recursiveCycle{
			cols:       ast.CloneSlice(u.cols),
			markCol:    u.markCol,
			cycleVal:   u.cycleVal,
			defaultVal: u.defaultVal,
			pathCol:    pathCol,
		}
	})
}

func validateRecursiveCols(q *RecursiveCTE, cols []ColumnRef, kind string) ([]string, error) {
	if q == nil {
		return nil, fmt.Errorf("deform: nil recursive CTE")
	}
	if q.err != nil {
		return nil, q.err
	}
	if len(cols) == 0 {
		return nil, fmt.Errorf("deform: %s requires at least one column", kind)
	}
	names := make([]string, len(cols))
	for i, col := range cols {
		m := colMeta(col)
		if m == nil || m.override != nil || m.name == "" || m.handle != q.TableHandle() {
			return nil, fmt.Errorf("deform: %s column must belong to the recursive CTE", kind)
		}
		names[i] = m.name
	}
	return names, nil
}

func validateCycleLiteral(v any) error {
	switch val := v.(type) {
	case bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64:
		return nil
	case string:
		if strings.IndexByte(val, 0) >= 0 {
			return fmt.Errorf("deform: string literal cannot contain NUL byte")
		}
		return nil
	default:
		return fmt.Errorf("deform: CYCLE value must be bool, integer, or string literal (got %T)", v)
	}
}

func writeCycleLiteral(w *ast.Writer, v any) error {
	switch val := v.(type) {
	case bool:
		if val {
			w.WriteString("TRUE")
		} else {
			w.WriteString("FALSE")
		}
		return nil
	case string:
		return ast.WriteSingleQuotedLiteral(w, val)
	case int:
		w.WriteString(strconv.FormatInt(int64(val), 10))
		return nil
	case int8:
		w.WriteString(strconv.FormatInt(int64(val), 10))
		return nil
	case int16:
		w.WriteString(strconv.FormatInt(int64(val), 10))
		return nil
	case int32:
		w.WriteString(strconv.FormatInt(int64(val), 10))
		return nil
	case int64:
		w.WriteString(strconv.FormatInt(val, 10))
		return nil
	case uint:
		w.WriteString(strconv.FormatUint(uint64(val), 10))
		return nil
	case uint8:
		w.WriteString(strconv.FormatUint(uint64(val), 10))
		return nil
	case uint16:
		w.WriteString(strconv.FormatUint(uint64(val), 10))
		return nil
	case uint32:
		w.WriteString(strconv.FormatUint(uint64(val), 10))
		return nil
	case uint64:
		w.WriteString(strconv.FormatUint(val, 10))
		return nil
	default:
		return fmt.Errorf("deform: CYCLE value must be bool, integer, or string literal (got %T)", v)
	}
}

func (q *RecursiveCTE) appendCTEDef(w *ast.Writer) error {
	if q == nil {
		return fmt.Errorf("deform: nil recursive CTE")
	}
	if q.err != nil {
		return q.err
	}
	if (q.materialized != "" || q.search != nil || q.cycle != nil) && w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	name := q.TableAST().Name
	if err := validateSubIdent(name, "recursive CTE name"); err != nil {
		return err
	}
	w.WriteValidatedIdent(name)
	w.WriteString(" AS ")
	if q.materialized != "" {
		w.WriteString(q.materialized)
		w.WriteByte(' ')
	}
	w.WriteByte('(')
	w.Append(q.anchor)
	w.WriteByte(' ')
	w.WriteString(q.kind)
	w.WriteByte(' ')
	w.ColumnsInferred = true
	w.Append(q.recursive)
	w.WriteByte(')')
	if q.search != nil {
		w.WriteString(" SEARCH ")
		w.WriteString(q.search.mode)
		w.WriteString(" FIRST BY ")
		for i, col := range q.search.cols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteValidatedIdent(col)
		}
		w.WriteString(" SET ")
		w.WriteValidatedIdent(q.search.seqCol)
	}
	if q.cycle != nil {
		w.WriteString(" CYCLE ")
		for i, col := range q.cycle.cols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteValidatedIdent(col)
		}
		w.WriteString(" SET ")
		w.WriteValidatedIdent(q.cycle.markCol)
		w.WriteString(" TO ")
		if err := writeCycleLiteral(w, q.cycle.cycleVal); err != nil {
			return err
		}
		w.WriteString(" DEFAULT ")
		if err := writeCycleLiteral(w, q.cycle.defaultVal); err != nil {
			return err
		}
		w.WriteString(" USING ")
		w.WriteValidatedIdent(q.cycle.pathCol)
	}
	return nil
}

// ReturningCTE represents a PostgreSQL writable CTE: WITH name AS (INSERT/UPDATE/DELETE/MERGE ... RETURNING ...).
type ReturningCTE struct {
	Meta
	name string
	node ast.Node
	cols []ast.Node
	err  error
}

// NewReturningCTE wraps a single-statement ReturningQuery as a writable CTE.
func NewReturningCTE[R any](name string, q *ReturningQuery[R]) *ReturningCTE {
	err := validateSubIdent(name, "CTE name")
	var node ast.Node
	var cols []ast.Node
	if err == nil {
		if q == nil {
			err = errNilQuery
		} else if q.err != nil {
			err = q.err
		} else if q.query == nil || q.query.isNil() {
			err = errNilQuery
		} else if len(q.columns) == 0 {
			err = fmt.Errorf("deform: RETURNING CTE requires a projection")
		} else {
			chunks, chunkErr := q.query.writeChunks()
			if chunkErr != nil {
				err = chunkErr
			} else if len(chunks) != 1 {
				err = fmt.Errorf("deform: writable CTE requires a single-statement query (got %d chunks)", len(chunks))
			} else {
				chunk := chunks[0]
				cols = ast.CloneSlice(q.columns)
				node = ast.NodeFunc(func(w *ast.Writer) error { return q.appendQuery(w, chunk) })
			}
		}
	}
	return &ReturningCTE{
		Meta: namedQueryMeta(name),
		name: name,
		node: node,
		cols: cols,
		err:  err,
	}
}

func (c *ReturningCTE) isNil() bool { return c == nil }
func (c *ReturningCTE) tableSource() TableSource {
	if c == nil {
		return nil
	}
	return c
}
func (c *ReturningCTE) TableAST() ast.TableIdent {
	if c == nil {
		return ast.TableIdent{}
	}
	return c.Meta.TableAST()
}
func (c *ReturningCTE) TableHandle() unique.Handle[ast.TableIdent] {
	if c == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return c.Meta.TableHandle()
}
func (c *ReturningCTE) AppendTableSQL(w *ast.Writer) error {
	if c == nil {
		return fmt.Errorf("deform: nil returning CTE")
	}
	if c.err != nil {
		return c.err
	}
	return c.Meta.AppendTableSQL(w)
}
func (*ReturningCTE) cteRecursive() bool { return false }
func (c *ReturningCTE) appendCTEDef(w *ast.Writer) error {
	if c == nil {
		return fmt.Errorf("deform: nil returning CTE")
	}
	if c.err != nil {
		return c.err
	}
	if w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if err := validateSubIdent(c.name, "CTE name"); err != nil {
		return err
	}
	w.WriteValidatedIdent(c.name)
	w.WriteString(" AS (")
	w.Append(c.node)
	w.WriteByte(')')
	return nil
}

func (c *ReturningCTE) lookupColMeta(target string, err error) columnMeta {
	if c == nil {
		return columnMeta{override: errorNode{err: fmt.Errorf("deform: nil returning CTE")}}
	}
	if err == nil && c.err != nil {
		err = c.err
	}
	if err == nil {
		found := false
		for _, proj := range c.cols {
			name, _, _, ok := projectedColInfo(proj)
			if ok && name == target {
				found = true
				break
			}
		}
		if !found {
			err = fmt.Errorf("deform: returning CTE %q has no projected column %q", c.name, target)
		}
	}
	info := columnMeta{
		ident:          c.Meta.TableAST(),
		handle:         c.Meta.TableHandle(),
		name:           target,
		quotedDouble:   ast.QuoteIdent('"', target),
		quotedBacktick: ast.QuoteIdent('`', target),
	}
	if err != nil {
		info.override = errorNode{err: err}
	}
	return info
}

func (c *ReturningCTE) Col[V any](col WritableCol[V]) Col[V] {
	var out Col[V]
	m := writableColMeta(col)
	if m == nil || m.override != nil || m.name == "" {
		out.setColumn(c.lookupColMeta("", fmt.Errorf("deform: Col requires a named column; use ColAs for aliases")))
		return out
	}
	out.setColumn(c.lookupColMeta(m.name, nil))
	return out
}

func (c *ReturningCTE) NullCol[V any](col WritableCol[V]) NullCol[V] {
	var out NullCol[V]
	m := writableColMeta(col)
	if m == nil || m.override != nil || m.name == "" {
		out.setColumn(c.lookupColMeta("", fmt.Errorf("deform: NullCol requires a named column; use NullColAs for aliases")))
		return out
	}
	out.setColumn(c.lookupColMeta(m.name, nil))
	return out
}

func (c *ReturningCTE) ColAs[V any](alias string) Col[V] {
	var out Col[V]
	out.setColumn(c.lookupColMeta(alias, validateSubIdent(alias, "CTE column alias")))
	return out
}

func (c *ReturningCTE) NullColAs[V any](alias string) NullCol[V] {
	var out NullCol[V]
	out.setColumn(c.lookupColMeta(alias, validateSubIdent(alias, "CTE column alias")))
	return out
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
func (q *SubQuery) FromLateral(src TableSource) *SubQuery {
	return q.with(q.base().FromLateral(src))
}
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
func (q *SubQuery) CrossJoinLateral(src TableSource) *SubQuery {
	return q.with(q.base().CrossJoinLateral(src))
}
func (q *SubQuery) NaturalJoin(src TableSource) *SubQuery {
	return q.with(q.base().NaturalJoin(src))
}
func (q *SubQuery) NaturalLeftJoin(src TableSource) *SubQuery {
	return q.with(q.base().NaturalLeftJoin(src))
}
func (q *SubQuery) NaturalRightJoin(src TableSource) *SubQuery {
	return q.with(q.base().NaturalRightJoin(src))
}
func (q *SubQuery) NaturalFullJoin(src TableSource) *SubQuery {
	return q.with(q.base().NaturalFullJoin(src))
}
func (q *SubQuery) JoinUsing(src TableSource, cols ...string) *SubQuery {
	return q.with(q.base().JoinUsing(src, cols...))
}
func (q *SubQuery) LeftJoinUsing(src TableSource, cols ...string) *SubQuery {
	return q.with(q.base().LeftJoinUsing(src, cols...))
}
func (q *SubQuery) RightJoinUsing(src TableSource, cols ...string) *SubQuery {
	return q.with(q.base().RightJoinUsing(src, cols...))
}
func (q *SubQuery) FullJoinUsing(src TableSource, cols ...string) *SubQuery {
	return q.with(q.base().FullJoinUsing(src, cols...))
}
func (q *SubQuery) Where(conds ...BoolExpr) *SubQuery   { return q.with(q.base().Where(conds...)) }
func (q *SubQuery) OrWhere(conds ...BoolExpr) *SubQuery { return q.with(q.base().OrWhere(conds...)) }
func (q *SubQuery) WhereIf(ok bool, conds ...BoolExpr) *SubQuery {
	return q.with(q.base().WhereIf(ok, conds...))
}
func (q *SubQuery) GroupBy(exprs ...Node) *SubQuery {
	return q.with(q.base().GroupBy(exprs...))
}
func (q *SubQuery) Having(conds ...BoolExpr) *SubQuery { return q.with(q.base().Having(conds...)) }
func (q *SubQuery) Window(name string, spec WindowSpec) *SubQuery {
	return q.with(q.base().Window(name, spec))
}
func (q *SubQuery) OrderBy(orders ...OrderExpr) *SubQuery {
	return q.with(q.base().OrderBy(orders...))
}
func (q *SubQuery) Limit(n int) *SubQuery      { return q.with(q.base().Limit(n)) }
func (q *SubQuery) Offset(n int) *SubQuery     { return q.with(q.base().Offset(n)) }
func (q *SubQuery) FetchFirst(n int) *SubQuery { return q.with(q.base().FetchFirst(n)) }
func (q *SubQuery) FetchFirstWithTies(n int) *SubQuery {
	return q.with(q.base().FetchFirstWithTies(n))
}
func (q *SubQuery) Distinct() *SubQuery { return q.with(q.base().Distinct()) }
func (q *SubQuery) DistinctOn(exprs ...Node) *SubQuery {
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
func (b *RecursiveAnchorBuilder) GroupBy(exprs ...Node) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().GroupBy(exprs...))
}
func (b *RecursiveAnchorBuilder) Having(conds ...BoolExpr) *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Having(conds...))
}
func (b *RecursiveAnchorBuilder) Distinct() *RecursiveAnchorBuilder {
	return b.with(b.baseQuery().Distinct())
}
