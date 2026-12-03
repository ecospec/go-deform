package deform

import (
	"fmt"
	"math"

	"github.com/go-deform/deform/internal/ast"
)

// AggExpr is a typed aggregate, optionally filtered or used over a window.
type AggExpr[V any] struct {
	ScalarExpr[V]
	agg aggregateNode
}

func aggregate[V any](name string, expr ast.Node, distinct bool) AggExpr[V] {
	node := aggregateNode{name: name, expr: expr, distinct: distinct}
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: node}, agg: node}
}
func Count[V any](expr Expr[V]) AggExpr[int64]         { return aggregate[int64]("COUNT", expr, false) }
func CountAll() AggExpr[int64]                         { return aggregate[int64]("COUNT", nil, false) }
func CountDistinct[V any](expr Expr[V]) AggExpr[int64] { return aggregate[int64]("COUNT", expr, true) }
func Sum[V any](expr Expr[V]) AggExpr[V]               { return aggregate[V]("SUM", expr, false) }
func Avg[V any](expr Expr[V]) AggExpr[float64]         { return aggregate[float64]("AVG", expr, false) }
func Min[V any](expr Expr[V]) AggExpr[V]               { return aggregate[V]("MIN", expr, false) }
func Max[V any](expr Expr[V]) AggExpr[V]               { return aggregate[V]("MAX", expr, false) }
func (a AggExpr[V]) Filter(cond BoolExpr) AggExpr[V] {
	a.agg.filter = cond
	a.ScalarExpr = ScalarExpr[V]{node: a.agg}
	return a
}
func (a AggExpr[V]) Over(spec WindowSpec) ScalarExpr[V] {
	return ScalarExpr[V]{node: overNode{expr: a, spec: spec}}
}

type aggregateNode struct {
	name     string
	expr     ast.Node
	distinct bool
	filter   BoolExpr
}

func (a aggregateNode) AppendSQL(w *ast.Writer) error {
	w.WriteString(a.name)
	w.WriteByte('(')
	if a.distinct {
		w.WriteString("DISTINCT ")
	}
	filtered := !isNoOp(a.filter)
	rewrite := filtered && !w.Dialect().SupportsFilterClause()
	if rewrite {
		w.WriteString("CASE WHEN ")
		if err := a.filter.AppendSQL(w); err != nil {
			return err
		}
		w.WriteString(" THEN ")
	}
	if a.expr == nil {
		if rewrite {
			w.WriteString("1")
		} else {
			w.WriteByte('*')
		}
	} else if err := a.expr.AppendSQL(w); err != nil {
		return err
	}
	if rewrite {
		w.WriteString(" END")
	}
	w.WriteByte(')')
	if filtered && !rewrite {
		w.WriteString(" FILTER (WHERE ")
		if err := a.filter.AppendSQL(w); err != nil {
			return err
		}
		w.WriteByte(')')
	}
	return nil
}

// WindowFuncExpr requires Over to supply its window specification.
type WindowFuncExpr[V any] struct{ node ast.Node }

func (f WindowFuncExpr[V]) Over(spec WindowSpec) ScalarExpr[V] {
	return ScalarExpr[V]{node: overNode{expr: f.node, spec: spec}}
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
	return WindowFuncExpr[V]{node: ast.NodeFunc(func(w *ast.Writer) error {
		if offset < 0 {
			return fmt.Errorf("deform: %s offset must be nonnegative", name)
		}
		return callNode{name: name, args: []ast.Node{expr, Val(offset)}}.AppendSQL(w)
	})}
}

type overNode struct {
	expr ast.Node
	spec WindowSpec
}

func (o overNode) AppendSQL(w *ast.Writer) error {
	if err := o.expr.AppendSQL(w); err != nil {
		return err
	}
	w.WriteString(" OVER (")
	if err := o.spec.AppendSQL(w); err != nil {
		return err
	}
	w.WriteByte(')')
	return nil
}

// FrameBound is a signed row/range offset, with reserved unbounded endpoints.
type FrameBound int64

const (
	UnboundedPreceding FrameBound = math.MinInt64
	CurrentRow         FrameBound = 0
	UnboundedFollowing FrameBound = math.MaxInt64
)

func Preceding(n int) FrameBound {
	if n < 0 || int64(n) == math.MaxInt64 {
		panic("deform: invalid frame offset")
	}
	return -FrameBound(n)
}
func Following(n int) FrameBound {
	if n < 0 || int64(n) == math.MaxInt64 {
		panic("deform: invalid frame offset")
	}
	return FrameBound(n)
}
func (b FrameBound) AppendSQL(w *ast.Writer) error {
	switch b {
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
}

func Window() WindowSpec                       { return WindowSpec{} }
func PartitionBy(exprs ...ast.Node) WindowSpec { return Window().PartitionBy(exprs...) }
func (s WindowSpec) PartitionBy(exprs ...ast.Node) WindowSpec {
	s.partitions = append(ast.CloneSlice(s.partitions), exprs...)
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
func (s WindowSpec) AppendSQL(w *ast.Writer) error {
	if s.frame != "" && (s.start > s.end || s.start == UnboundedFollowing || s.end == UnboundedPreceding) {
		return fmt.Errorf("deform: invalid window frame")
	}
	if len(s.partitions) > 0 {
		w.WriteString("PARTITION BY ")
		for i, e := range s.partitions {
			if i > 0 {
				w.WriteString(", ")
			}
			if err := e.AppendSQL(w); err != nil {
				return err
			}
		}
	}
	if len(s.orders) > 0 {
		if len(s.partitions) > 0 {
			w.WriteByte(' ')
		}
		w.WriteString("ORDER BY ")
		for i, o := range s.orders {
			if i > 0 {
				w.WriteString(", ")
			}
			if err := o.AppendSQL(w); err != nil {
				return err
			}
		}
	}
	if s.frame != "" {
		if len(s.partitions) > 0 || len(s.orders) > 0 {
			w.WriteByte(' ')
		}
		w.WriteString(s.frame)
		w.WriteString(" BETWEEN ")
		s.start.AppendSQL(w)
		w.WriteString(" AND ")
		s.end.AppendSQL(w)
	}
	return nil
}
