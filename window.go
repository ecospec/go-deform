package deform

import (
	"fmt"
	"math"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

// AggExpr is a typed aggregate, optionally filtered or used over a window.
type AggExpr[V any] struct {
	ScalarExpr[V]
}

func aggregate[V any](name string, expr ast.Node, distinct bool) AggExpr[V] {
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: &aggregateNode{name: name, expr: expr, distinct: distinct}}}
}
func Count[V any](expr Expr[V]) AggExpr[int64] {
	return aggregate[int64]("COUNT", unwrapExprNode(expr), false)
}
func CountAll() AggExpr[int64] {
	return AggExpr[int64]{ScalarExpr: ScalarExpr[int64]{node: &aggregateNode{name: "COUNT", allowStar: true}}}
}
func CountDistinct[V any](expr Expr[V]) AggExpr[int64] {
	return aggregate[int64]("COUNT", unwrapExprNode(expr), true)
}
func Sum[V any](expr Expr[V]) AggExpr[V] { return aggregate[V]("SUM", unwrapExprNode(expr), false) }
func Avg[V any](expr Expr[V]) AggExpr[float64] {
	return aggregate[float64]("AVG", unwrapExprNode(expr), false)
}
func Min[V any](expr Expr[V]) AggExpr[V] { return aggregate[V]("MIN", unwrapExprNode(expr), false) }
func Max[V any](expr Expr[V]) AggExpr[V] { return aggregate[V]("MAX", unwrapExprNode(expr), false) }
func (a AggExpr[V]) Filter(cond BoolExpr) AggExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: errorNode{errNilExpr}}}
	}
	n := agg.clone()
	n.filter = cond
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: n}}
}
func (a AggExpr[V]) Distinct() AggExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: errorNode{errNilExpr}}}
	}
	n := agg.clone()
	if n.err == nil && n.allowStar {
		n.err = fmt.Errorf("deform: COUNT(*) cannot be combined with DISTINCT")
	}
	n.distinct = true
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: n}}
}
func (a AggExpr[V]) OrderBy(orders ...OrderExpr) AggExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: errorNode{errNilExpr}}}
	}
	n := agg.clone()
	n.orders = append(n.orders, orders...)
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: n}}
}
func (a AggExpr[V]) WithinGroup(orders ...OrderExpr) ScalarExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return ScalarExpr[V]{node: errorNode{errNilExpr}}
	}
	n := agg.clone()
	if n.err == nil {
		switch {
		case len(orders) == 0:
			n.err = fmt.Errorf("deform: WITHIN GROUP requires at least one order expression")
		case n.distinct:
			n.err = fmt.Errorf("deform: WITHIN GROUP cannot be combined with DISTINCT")
		case len(n.orders) > 0:
			n.err = fmt.Errorf("deform: WITHIN GROUP cannot be combined with aggregate ORDER BY")
		case n.allowStar:
			n.err = fmt.Errorf("deform: WITHIN GROUP cannot be used with COUNT(*)")
		default:
			n.withinGroup = append(n.withinGroup, orders...)
		}
	}
	return ScalarExpr[V]{node: n}
}
func (a AggExpr[V]) Over(spec WindowSpec) ScalarExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return ScalarExpr[V]{node: errorNode{errNilExpr}}
	}
	return ScalarExpr[V]{node: overNode{expr: agg, spec: spec}}
}
func (a AggExpr[V]) OverNamed(windowName string) ScalarExpr[V] {
	agg, ok := a.node.(*aggregateNode)
	if !ok || agg == nil {
		return ScalarExpr[V]{node: errorNode{errNilExpr}}
	}
	if err := validateSubIdent(windowName, "window name"); err != nil {
		return ScalarExpr[V]{node: errorNode{err: err}}
	}
	return ScalarExpr[V]{node: overNamedNode{expr: agg, name: windowName}}
}

type aggregateNode struct {
	name        string
	expr        ast.Node
	args        []ast.Node
	allowStar   bool
	distinct    bool
	orders      []OrderExpr
	withinGroup []OrderExpr
	filter      BoolExpr
	err         error
}

func (a *aggregateNode) clone() *aggregateNode {
	n := *a
	n.args = ast.CloneSlice(a.args)
	n.orders = ast.CloneSlice(a.orders)
	n.withinGroup = ast.CloneSlice(a.withinGroup)
	return &n
}

func (a *aggregateNode) containsAggregate(string) bool { return a != nil }

func isMySQLFilterRewriteAgg(name string) bool {
	switch strings.ToUpper(name) {
	case "COUNT", "SUM", "AVG", "MIN", "MAX", "GROUP_CONCAT":
		return true
	}
	return false
}

func (a *aggregateNode) AppendSQL(w *ast.Writer) error {
	if a == nil {
		return errNilExpr
	}
	if a.err != nil {
		return a.err
	}
	if a.name == "" || (!a.allowStar && a.expr == nil && len(a.args) == 0) {
		return errNilExpr
	}
	w.WriteString(a.name)
	w.WriteByte('(')
	if a.distinct {
		w.WriteString("DISTINCT ")
	}
	filtered := !isNoOp(a.filter)
	rewrite := filtered && !w.Dialect().SupportsFilterClause() && isMySQLFilterRewriteAgg(a.name) && len(a.withinGroup) == 0 && len(a.orders) == 0 && len(a.args) <= 1
	if rewrite {
		w.WriteString("CASE WHEN ")
		w.Check(appendNode(w, a.filter))
		w.WriteString(" THEN ")
	}
	if a.allowStar && a.expr == nil && len(a.args) == 0 {
		if rewrite {
			w.WriteString("1")
		} else {
			w.WriteByte('*')
		}
	} else if len(a.args) > 0 {
		for i, arg := range a.args {
			if i > 0 {
				w.WriteString(", ")
			}
			w.Check(appendNode(w, arg))
		}
	} else {
		w.Check(appendNode(w, a.expr))
	}
	if rewrite {
		w.WriteString(" END")
	}
	if len(a.orders) > 0 {
		w.WriteString(" ORDER BY ")
		w.Check(appendSQLList(w, a.orders))
	}
	w.WriteByte(')')
	if len(a.withinGroup) > 0 {
		w.WriteString(" WITHIN GROUP (ORDER BY ")
		w.Check(appendSQLList(w, a.withinGroup))
		w.WriteByte(')')
	}
	if filtered && !rewrite {
		if !w.Dialect().SupportsFilterClause() {
			return ErrUnsupportedByDialect
		}
		w.WriteString(" FILTER (WHERE ")
		w.Check(appendNode(w, a.filter))
		w.WriteByte(')')
	}
	return nil
}

// WindowFuncExpr requires Over or OverNamed to supply its window specification.
type WindowFuncExpr[V any] struct{ node ast.Node }

func (f WindowFuncExpr[V]) Over(spec WindowSpec) ScalarExpr[V] {
	if f.node == nil || isNilUnknown(f.node) {
		return ScalarExpr[V]{node: errorNode{errNilExpr}}
	}
	return ScalarExpr[V]{node: overNode{expr: f.node, spec: spec}}
}
func (f WindowFuncExpr[V]) OverNamed(windowName string) ScalarExpr[V] {
	if f.node == nil || isNilUnknown(f.node) {
		return ScalarExpr[V]{node: errorNode{errNilExpr}}
	}
	if err := validateSubIdent(windowName, "window name"); err != nil {
		return ScalarExpr[V]{node: errorNode{err: err}}
	}
	return ScalarExpr[V]{node: overNamedNode{expr: f.node, name: windowName}}
}
func RowNumber() WindowFuncExpr[int64] {
	return WindowFuncExpr[int64]{node: callNode{name: "ROW_NUMBER"}}
}
func Rank() WindowFuncExpr[int64] { return WindowFuncExpr[int64]{node: callNode{name: "RANK"}} }
func DenseRank() WindowFuncExpr[int64] {
	return WindowFuncExpr[int64]{node: callNode{name: "DENSE_RANK"}}
}
func Lag[V any](expr Expr[V], offset int) WindowFuncExpr[V] { return offsetWindow("LAG", expr, offset) }
func Lead[V any](expr Expr[V], offset int) WindowFuncExpr[V] {
	return offsetWindow("LEAD", expr, offset)
}
func offsetWindow[V any](name string, expr Expr[V], offset int) WindowFuncExpr[V] {
	if offset < 0 {
		return WindowFuncExpr[V]{node: errorNode{err: fmt.Errorf("deform: %s offset must be nonnegative", name)}}
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		return WindowFuncExpr[V]{node: errorNode{err: err}}
	}
	return WindowFuncExpr[V]{node: callNode{name: name, args: []ast.Node{unwrapped, &argNode{val: offset}}}}
}

type overNode struct {
	expr ast.Node
	spec WindowSpec
}

func (o overNode) containsAggregate(d string) bool {
	for _, p := range o.spec.partitions {
		if hasAggregateNode(p, d) {
			return true
		}
	}
	for _, ord := range o.spec.orders {
		if hasAggregateNode(ord.expr, d) {
			return true
		}
	}
	return false
}

func (o overNode) AppendSQL(w *ast.Writer) error {
	if o.expr == nil {
		return errNilExpr
	}
	w.Check(appendNode(w, o.expr))
	w.WriteString(" OVER (")
	w.Check(o.spec.AppendSQL(w))
	w.WriteByte(')')
	return nil
}

type overNamedNode struct {
	expr ast.Node
	name string
}

func (o overNamedNode) AppendSQL(w *ast.Writer) error {
	if o.expr == nil {
		return errNilExpr
	}
	if err := validateSubIdent(o.name, "window name"); err != nil {
		return err
	}
	w.Check(appendNode(w, o.expr))
	w.WriteString(" OVER ")
	w.WriteValidatedIdent(o.name)
	return nil
}

// FrameBound is a signed row/range offset, with reserved unbounded endpoints.
type FrameBound int64

const (
	UnboundedPreceding FrameBound = math.MinInt64
	invalidFrameBound  FrameBound = math.MinInt64 + 1
	CurrentRow         FrameBound = 0
	UnboundedFollowing FrameBound = math.MaxInt64
)

func Preceding(n int) FrameBound {
	if n < 0 || int64(n) >= math.MaxInt64-1 {
		return invalidFrameBound
	}
	return -FrameBound(n)
}
func Following(n int) FrameBound {
	if n < 0 || int64(n) >= math.MaxInt64-1 {
		return invalidFrameBound
	}
	return FrameBound(n)
}
func (b FrameBound) AppendSQL(w *ast.Writer) error {
	switch b {
	case invalidFrameBound:
		return fmt.Errorf("deform: invalid frame offset")
	case UnboundedPreceding:
		w.WriteString("UNBOUNDED PRECEDING")
	case UnboundedFollowing:
		w.WriteString("UNBOUNDED FOLLOWING")
	case CurrentRow:
		w.WriteString("CURRENT ROW")
	default:
		if b < 0 {
			w.WriteInt(int(-b))
			w.WriteString(" PRECEDING")
		} else {
			w.WriteInt(int(b))
			w.WriteString(" FOLLOWING")
		}
	}
	return nil
}

// WindowSpec is a copy-on-write window definition.
type WindowSpec struct {
	partitions []ast.Node
	orders     []OrderExpr
	frame      string
	start, end FrameBound
	exclude    string
	inherit    string
	hasInherit bool
}

func Window() WindowSpec                   { return WindowSpec{} }
func PartitionBy(exprs ...Node) WindowSpec { return Window().PartitionBy(exprs...) }
func (s WindowSpec) PartitionBy(exprs ...Node) WindowSpec {
	base := ast.CloneSlice(s.partitions)
	for _, e := range exprs {
		base = append(base, sanitizeNode(e))
	}
	s.partitions = base
	return s
}
func (s WindowSpec) OrderBy(orders ...OrderExpr) WindowSpec {
	s.orders = append(ast.CloneSlice(s.orders), orders...)
	return s
}
func (s WindowSpec) RowsBetween(start, end FrameBound) WindowSpec {
	s.frame = "ROWS"
	s.start, s.end = start, end
	return s
}
func (s WindowSpec) RangeBetween(start, end FrameBound) WindowSpec {
	s.frame = "RANGE"
	s.start, s.end = start, end
	return s
}
func (s WindowSpec) GroupsBetween(start, end FrameBound) WindowSpec {
	s.frame = "GROUPS"
	s.start, s.end = start, end
	return s
}
func (s WindowSpec) ExcludeCurrentRow() WindowSpec {
	s.exclude = "EXCLUDE CURRENT ROW"
	return s
}
func (s WindowSpec) ExcludeGroup() WindowSpec {
	s.exclude = "EXCLUDE GROUP"
	return s
}
func (s WindowSpec) ExcludeTies() WindowSpec {
	s.exclude = "EXCLUDE TIES"
	return s
}
func (s WindowSpec) ExcludeNoOthers() WindowSpec {
	s.exclude = "EXCLUDE NO OTHERS"
	return s
}
func (s WindowSpec) Inherit(baseName string) WindowSpec {
	s.inherit = baseName
	s.hasInherit = true
	return s
}
func (s WindowSpec) AppendSQL(w *ast.Writer) error {
	if s.hasInherit {
		if err := validateSubIdent(s.inherit, "window name"); err != nil {
			return err
		}
	}
	if s.exclude != "" && s.frame == "" {
		return fmt.Errorf("deform: window %s requires a frame clause", s.exclude)
	}
	if s.frame != "" && (s.start == invalidFrameBound || s.end == invalidFrameBound) {
		return fmt.Errorf("deform: invalid frame offset")
	}
	if s.frame != "" && (s.start > s.end || s.start == UnboundedFollowing || s.end == UnboundedPreceding) {
		return fmt.Errorf("deform: invalid window frame")
	}
	wrote := false
	if s.hasInherit {
		w.WriteValidatedIdent(s.inherit)
		wrote = true
	}
	if len(s.partitions) > 0 {
		if wrote {
			w.WriteByte(' ')
		}
		w.WriteString("PARTITION BY ")
		for i, e := range s.partitions {
			if i > 0 {
				w.WriteString(", ")
			}
			w.Check(appendNode(w, e))
		}
		wrote = true
	}
	if len(s.orders) > 0 {
		if wrote {
			w.WriteByte(' ')
		}
		w.WriteString("ORDER BY ")
		for i, o := range s.orders {
			if i > 0 {
				w.WriteString(", ")
			}
			w.Check(o.AppendSQL(w))
		}
		wrote = true
	}
	if s.frame != "" {
		if wrote {
			w.WriteByte(' ')
		}
		w.WriteString(s.frame)
		w.WriteString(" BETWEEN ")
		w.Check(s.start.AppendSQL(w))
		w.WriteString(" AND ")
		w.Check(s.end.AppendSQL(w))
		if s.exclude != "" {
			w.WriteByte(' ')
			w.WriteString(s.exclude)
		}
	}
	return nil
}
