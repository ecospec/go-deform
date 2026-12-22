package pg

import (
	"fmt"
	"slices"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Standard & PostgreSQL 17/18 Aggregate Functions
// ---------------------------------------------------------------------------

// AnyValue emits ANY_VALUE(expr) (PostgreSQL 16+).
func AnyValue[V any](expr deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("ANY_VALUE", unwrapExpr(expr))
}

func ArrayAgg[V any](expr deform.Expr[V]) deform.AggExpr[Array[V]] {
	return deform.NewAggExpr[Array[V]]("ARRAY_AGG", unwrapExpr(expr))
}

func BitAndAgg[V any](expr deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("BIT_AND", unwrapExpr(expr))
}

func BitOrAgg[V any](expr deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("BIT_OR", unwrapExpr(expr))
}

func BitXorAgg[V any](expr deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("BIT_XOR", unwrapExpr(expr))
}

func BoolAnd(expr deform.Expr[bool]) deform.AggExpr[bool] {
	return deform.NewAggExpr[bool]("BOOL_AND", unwrapExpr(expr))
}

func BoolOr(expr deform.Expr[bool]) deform.AggExpr[bool] {
	return deform.NewAggExpr[bool]("BOOL_OR", unwrapExpr(expr))
}

func Every(expr deform.Expr[bool]) deform.AggExpr[bool] {
	return deform.NewAggExpr[bool]("EVERY", unwrapExpr(expr))
}

func Corr[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("CORR", unwrapExpr(y), unwrapExpr(x))
}

func CovarPop[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("COVAR_POP", unwrapExpr(y), unwrapExpr(x))
}

func CovarSamp[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("COVAR_SAMP", unwrapExpr(y), unwrapExpr(x))
}

func JSONAgg(expr deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSON_AGG", sanitizeASTNode(expr))
}

func JSONAggStrict(expr deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSON_AGG_STRICT", sanitizeASTNode(expr))
}

func JSONBAgg(expr deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSONB_AGG", sanitizeASTNode(expr))
}

func JSONBAggStrict(expr deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSONB_AGG_STRICT", sanitizeASTNode(expr))
}

func JSONObjectAgg(key, val deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSON_OBJECT_AGG", sanitizeASTNode(key), sanitizeASTNode(val))
}

func JSONObjectAggStrict(key, val deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSON_OBJECT_AGG_STRICT", sanitizeASTNode(key), sanitizeASTNode(val))
}

func JSONBObjectAgg(key, val deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSONB_OBJECT_AGG", sanitizeASTNode(key), sanitizeASTNode(val))
}

func JSONBObjectAggStrict(key, val deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSONB_OBJECT_AGG_STRICT", sanitizeASTNode(key), sanitizeASTNode(val))
}

// JSONArrayAgg emits PostgreSQL 17 SQL/JSON JSON_ARRAYAGG(expr).
func JSONArrayAgg(expr deform.Node) deform.AggExpr[RawJSON] {
	return deform.NewAggExpr[RawJSON]("JSON_ARRAYAGG", sanitizeASTNode(expr))
}

// JSONObjectAggSQL emits PostgreSQL 17 SQL/JSON JSON_OBJECTAGG(key VALUE val).
func JSONObjectAggSQL(key, val deform.Node) deform.AggExpr[RawJSON] {
	ck, cv := sanitizeASTNode(key), sanitizeASTNode(val)
	kv := &customASTNode{
		kind:     "json_objectagg_kv",
		children: []ast.Node{ck, cv},
		appendFn: func(w *ast.Writer) error {
			if err := appendOperand(w, ck); err != nil {
				return err
			}
			w.WriteString(" VALUE ")
			return appendNode(w, cv)
		},
	}
	return deform.NewAggExpr[RawJSON]("JSON_OBJECTAGG", kv)
}

func RangeAgg[T any](expr deform.Node) deform.AggExpr[Multirange[T]] {
	return deform.NewAggExpr[Multirange[T]]("RANGE_AGG", sanitizeASTNode(expr))
}

func RangeIntersectAgg[V any](expr deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("RANGE_INTERSECT_AGG", unwrapExpr(expr))
}

func RegrAvgX[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_AVGX", unwrapExpr(y), unwrapExpr(x))
}

func RegrAvgY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_AVGY", unwrapExpr(y), unwrapExpr(x))
}

func RegrCount[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[int64] {
	return deform.NewAggExpr[int64]("REGR_COUNT", unwrapExpr(y), unwrapExpr(x))
}

func RegrIntercept[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_INTERCEPT", unwrapExpr(y), unwrapExpr(x))
}

func RegrR2[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_R2", unwrapExpr(y), unwrapExpr(x))
}

func RegrSlope[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_SLOPE", unwrapExpr(y), unwrapExpr(x))
}

func RegrSXX[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_SXX", unwrapExpr(y), unwrapExpr(x))
}

func RegrSXY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_SXY", unwrapExpr(y), unwrapExpr(x))
}

func RegrSYY[Y, X any](y deform.Expr[Y], x deform.Expr[X]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("REGR_SYY", unwrapExpr(y), unwrapExpr(x))
}

func Stddev[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("STDDEV", unwrapExpr(expr))
}

func StddevPop[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("STDDEV_POP", unwrapExpr(expr))
}

func StddevSamp[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("STDDEV_SAMP", unwrapExpr(expr))
}

func StringAgg[V any](expr deform.Expr[V], delimiter deform.Expr[V]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("STRING_AGG", unwrapExpr(expr), unwrapExpr(delimiter))
}

func VarPop[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("VAR_POP", unwrapExpr(expr))
}

func VarSamp[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("VAR_SAMP", unwrapExpr(expr))
}

func Variance[V any](expr deform.Expr[V]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("VARIANCE", unwrapExpr(expr))
}

func XMLAgg(expr deform.Expr[XML]) deform.AggExpr[XML] {
	return deform.NewAggExpr[XML]("XMLAGG", unwrapExpr(expr))
}

// ---------------------------------------------------------------------------
// Ordered-Set & Hypothetical-Set Aggregates
// ---------------------------------------------------------------------------

// ModeAgg represents an immutable PostgreSQL MODE() ordered-set aggregate
// waiting for .WithinGroup(...) to specify its ORDER BY expression.
type ModeAgg[V any] struct {
	filter deform.BoolExpr
}

// Mode starts PostgreSQL's zero-argument ordered-set aggregate MODE() WITHIN GROUP (ORDER BY ...).
func Mode[V any]() ModeAgg[V] {
	return ModeAgg[V]{}
}

func isNoOpCond(cond deform.BoolExpr) bool {
	switch cond.(type) {
	case deform.NoOpCond, *deform.NoOpCond:
		return true
	}
	return false
}

// Filter attaches a FILTER (WHERE ...) predicate to MODE().
func (m ModeAgg[V]) Filter(cond deform.BoolExpr) ModeAgg[V] {
	if isNoOpCond(cond) {
		return ModeAgg[V]{}
	}
	return ModeAgg[V]{filter: cond}
}

// WithinGroup completes MODE() WITHIN GROUP (ORDER BY ...).
func (m ModeAgg[V]) WithinGroup(orders ...deform.OrderExpr) deform.ScalarExpr[V] {
	if len(orders) == 0 {
		return errorExpr[V](fmt.Errorf("pg: MODE() WITHIN GROUP requires at least one order expression"))
	}
	clonedOrders := slices.Clone(orders)
	return deform.ExprFromNode[V](&modeWithinNode{
		orders: clonedOrders,
		filter: m.filter,
	})
}

type modeWithinNode struct {
	orders []deform.OrderExpr
	filter deform.BoolExpr
}

func (n *modeWithinNode) AppendSQL(w *ast.Writer) error {
	if n == nil || len(n.orders) == 0 {
		return fmt.Errorf("pg: MODE() WITHIN GROUP requires at least one order expression")
	}
	w.WriteString("MODE() WITHIN GROUP (ORDER BY ")
	for i, o := range n.orders {
		if i > 0 {
			w.WriteString(", ")
		}
		if err := o.AppendSQL(w); err != nil {
			return err
		}
	}
	w.WriteByte(')')
	if n.filter != nil && !isNoOpCond(n.filter) {
		if !w.Dialect().SupportsFilterClause() {
			return deform.ErrUnsupportedByDialect
		}
		w.WriteString(" FILTER (WHERE ")
		if err := appendNode(w, n.filter); err != nil {
			return err
		}
		w.WriteByte(')')
	}
	return nil
}

func (n *modeWithinNode) ContainsAggregate(string) bool { return n != nil }

func (n *modeWithinNode) SameOrderNode(other ast.Node) bool {
	o, ok := other.(*modeWithinNode)
	if !ok || n == nil || o == nil || len(n.orders) != len(o.orders) {
		return false
	}
	for i := range n.orders {
		if !sameOrderChild(n.orders[i], o.orders[i]) {
			return false
		}
	}
	return sameOrderChild(n.filter, o.filter)
}

func PercentileCont(fraction deform.Expr[float64]) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("PERCENTILE_CONT", unwrapExpr(fraction))
}

func PercentileContArray(fractions deform.Expr[Array[float64]]) deform.AggExpr[Array[float64]] {
	return deform.NewAggExpr[Array[float64]]("PERCENTILE_CONT", unwrapExpr(fractions))
}

func PercentileDisc[V any](fraction deform.Expr[float64]) deform.AggExpr[V] {
	return deform.NewAggExpr[V]("PERCENTILE_DISC", unwrapExpr(fraction))
}

func PercentileDiscArray[V any](fractions deform.Expr[Array[float64]]) deform.AggExpr[Array[V]] {
	return deform.NewAggExpr[Array[V]]("PERCENTILE_DISC", unwrapExpr(fractions))
}

// RankWithin emits RANK(args...) for use with .WithinGroup(orders...).
func RankWithin(args ...deform.Node) deform.AggExpr[int64] {
	return deform.NewAggExpr[int64]("RANK", args...)
}

// DenseRankWithin emits DENSE_RANK(args...) for use with .WithinGroup(orders...).
func DenseRankWithin(args ...deform.Node) deform.AggExpr[int64] {
	return deform.NewAggExpr[int64]("DENSE_RANK", args...)
}

// PercentRankWithin emits PERCENT_RANK(args...) for use with .WithinGroup(orders...).
func PercentRankWithin(args ...deform.Node) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("PERCENT_RANK", args...)
}

// CumeDistWithin emits CUME_DIST(args...) for use with .WithinGroup(orders...).
func CumeDistWithin(args ...deform.Node) deform.AggExpr[float64] {
	return deform.NewAggExpr[float64]("CUME_DIST", args...)
}

// ---------------------------------------------------------------------------
// GROUPING SETS, ROLLUP, CUBE & GROUPING()
// ---------------------------------------------------------------------------

// Grouping emits GROUPING(expr1, ...) returning the bitmask of ungrouped columns.
func Grouping(exprs ...deform.Node) deform.ScalarExpr[int64] {
	if len(exprs) == 0 {
		return errorExpr[int64](fmt.Errorf("pg: GROUPING requires at least one expression"))
	}
	return funcExpr[int64]("GROUPING", exprs...)
}

// GroupingSets emits GROUPING SETS ((...), (...), ()) for SelectQuery.GroupBy.
func GroupingSets(sets ...[]deform.Node) deform.ScalarExpr[any] {
	if len(sets) == 0 {
		return errorExpr[any](fmt.Errorf("pg: GroupingSets requires at least one set"))
	}
	cleanSets := make([][]ast.Node, len(sets))
	var children []ast.Node
	for i, s := range sets {
		row := make([]ast.Node, len(s))
		for j, e := range s {
			c := sanitizeASTNode(e)
			row[j] = c
			children = append(children, c)
		}
		cleanSets[i] = row
	}
	lengths := make([]int, len(cleanSets))
	for i, s := range cleanSets {
		lengths[i] = len(s)
	}
	return deform.ExprFromNode[any](&customASTNode{
		kind:     "grouping_sets",
		key:      lengths,
		children: children,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("GROUPING SETS (")
			for i, set := range cleanSets {
				if i > 0 {
					w.WriteString(", ")
				}
				w.WriteByte('(')
				for j, expr := range set {
					if j > 0 {
						w.WriteString(", ")
					}
					if err := appendNode(w, expr); err != nil {
						return err
					}
				}
				w.WriteByte(')')
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func groupingCallNode(kw string, exprs []ast.Node) deform.ScalarExpr[any] {
	if len(exprs) == 0 {
		return errorExpr[any](fmt.Errorf("pg: %s requires at least one expression", kw))
	}
	clean := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		clean[i] = sanitizeASTNode(e)
	}
	return deform.ExprFromNode[any](&customASTNode{
		kind:     "grouping_" + kw,
		children: clean,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString(kw)
			w.WriteByte('(')
			for i, e := range clean {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := appendNode(w, e); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// Rollup emits ROLLUP(expr1, ...) for SelectQuery.GroupBy.
func Rollup(exprs ...deform.Node) deform.ScalarExpr[any] {
	return groupingCallNode("ROLLUP", exprs)
}

// Cube emits CUBE(expr1, ...) for SelectQuery.GroupBy.
func Cube(exprs ...deform.Node) deform.ScalarExpr[any] {
	return groupingCallNode("CUBE", exprs)
}
