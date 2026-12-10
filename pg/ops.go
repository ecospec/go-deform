package pg

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// TypedColRef is satisfied by deform.Col[V], deform.NullCol[V], and deform.JSONCol[T].
type TypedColRef[V any] interface {
	deform.Expr[V]
	deform.ColumnRef
}

// ---------------------------------------------------------------------------
// Comparison & Truth Predicates
// ---------------------------------------------------------------------------

func Eq[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("=", unwrapExpr(lhs), valNode(rhs))
}

func Ne[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("<>", unwrapExpr(lhs), valNode(rhs))
}

func Gt[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr(">", unwrapExpr(lhs), valNode(rhs))
}

func Gte[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr(">=", unwrapExpr(lhs), valNode(rhs))
}

func Lt[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("<", unwrapExpr(lhs), valNode(rhs))
}

func Lte[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("<=", unwrapExpr(lhs), valNode(rhs))
}

func EqExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("=", unwrapExpr(lhs), unwrapExpr(rhs))
}

func NeExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("<>", unwrapExpr(lhs), unwrapExpr(rhs))
}

func GtExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr(">", unwrapExpr(lhs), unwrapExpr(rhs))
}

func GteExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr(">=", unwrapExpr(lhs), unwrapExpr(rhs))
}

func LtExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("<", unwrapExpr(lhs), unwrapExpr(rhs))
}

func LteExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("<=", unwrapExpr(lhs), unwrapExpr(rhs))
}

func IsNull[V any](expr deform.Expr[V]) deform.BoolExpr {
	return postfixBoolExpr(unwrapExpr(expr), " IS NULL")
}

func IsNotNull[V any](expr deform.Expr[V]) deform.BoolExpr {
	return postfixBoolExpr(unwrapExpr(expr), " IS NOT NULL")
}

func IsTrue(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS TRUE")
}

func IsNotTrue(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS NOT TRUE")
}

func IsFalse(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS FALSE")
}

func IsNotFalse(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS NOT FALSE")
}

func IsUnknown(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS UNKNOWN")
}

func IsNotUnknown(expr ast.Node) deform.BoolExpr {
	return postfixBoolExpr(sanitizeASTNode(expr), " IS NOT UNKNOWN")
}

func IsDistinctFrom[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("IS DISTINCT FROM", unwrapExpr(lhs), valNode(rhs))
}

func IsNotDistinctFrom[V any](lhs deform.Expr[V], rhs V) deform.BoolExpr {
	return boolOpExpr("IS NOT DISTINCT FROM", unwrapExpr(lhs), valNode(rhs))
}

func IsDistinctFromExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("IS DISTINCT FROM", unwrapExpr(lhs), unwrapExpr(rhs))
}

func IsNotDistinctFromExpr[V any](lhs, rhs deform.Expr[V]) deform.BoolExpr {
	return boolOpExpr("IS NOT DISTINCT FROM", unwrapExpr(lhs), unwrapExpr(rhs))
}

func InArray[V any](lhs deform.Expr[V], values []V) deform.BoolExpr {
	return deform.ExprFromNode[V](unwrapExpr(lhs)).In(values...)
}

func NotInArray[V any](lhs deform.Expr[V], values []V) deform.BoolExpr {
	return deform.ExprFromNode[V](unwrapExpr(lhs)).NotIn(values...)
}

func InSub[V any](lhs deform.Expr[V], q deform.ColSubquery[V]) deform.BoolExpr {
	return deform.ExprFromNode[V](unwrapExpr(lhs)).InSub(q)
}

func NotInSub[V any](lhs deform.Expr[V], q deform.ColSubquery[V]) deform.BoolExpr {
	return deform.ExprFromNode[V](unwrapExpr(lhs)).NotInSub(q)
}

func Exists(sub ast.Node) deform.BoolExpr    { return deform.Exists(sub) }
func NotExists(sub ast.Node) deform.BoolExpr { return deform.NotExists(sub) }

func betweenCond(lhs ast.Node, kw string, lo, hi ast.Node) deform.BoolExpr {
	cl, clo, chi := sanitizeASTNode(lhs), sanitizeASTNode(lo), sanitizeASTNode(hi)
	return deform.BoolFromNode(&customASTNode{
		kind:         "between:" + kw,
		children:     []ast.Node{cl, clo, chi},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendOperand(w, cl); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(kw)
			w.WriteByte(' ')
			if err := deform.AppendOperand(w, clo); err != nil {
				return err
			}
			w.WriteString(" AND ")
			return deform.AppendOperand(w, chi)
		},
	})
}

func Between[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "BETWEEN", valNode(lo), valNode(hi))
}

func NotBetween[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "NOT BETWEEN", valNode(lo), valNode(hi))
}

func BetweenSymmetric[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "BETWEEN SYMMETRIC", valNode(lo), valNode(hi))
}

func NotBetweenSymmetric[V any](expr deform.Expr[V], lo, hi V) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "NOT BETWEEN SYMMETRIC", valNode(lo), valNode(hi))
}

func BetweenExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "BETWEEN", unwrapExpr(lo), unwrapExpr(hi))
}

func NotBetweenExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "NOT BETWEEN", unwrapExpr(lo), unwrapExpr(hi))
}

func BetweenSymmetricExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "BETWEEN SYMMETRIC", unwrapExpr(lo), unwrapExpr(hi))
}

func NotBetweenSymmetricExpr[V any](expr, lo, hi deform.Expr[V]) deform.BoolExpr {
	return betweenCond(unwrapExpr(expr), "NOT BETWEEN SYMMETRIC", unwrapExpr(lo), unwrapExpr(hi))
}

// ---------------------------------------------------------------------------
// Pattern Matching
// ---------------------------------------------------------------------------

func validateEscapeChar(escape string) error {
	if utf8.RuneCountInString(escape) != 1 || strings.IndexByte(escape, 0) >= 0 {
		return errInvalidEscape
	}
	return nil
}

func patternEscaped(lhs ast.Node, kw string, pattern ast.Node, escape string) deform.BoolExpr {
	if err := validateEscapeChar(escape); err != nil {
		return errorBool(err)
	}
	cl, cp := sanitizeASTNode(lhs), sanitizeASTNode(pattern)
	return deform.BoolFromNode(&customASTNode{
		kind:         "pattern_esc:" + kw,
		key:          escape,
		children:     []ast.Node{cl, cp},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendOperand(w, cl); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(kw)
			w.WriteByte(' ')
			if err := deform.AppendOperand(w, cp); err != nil {
				return err
			}
			w.WriteString(" ESCAPE ")
			return ast.WriteSingleQuotedLiteral(w, escape)
		},
	})
}

func Like(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("LIKE", unwrapExpr(lhs), valNode(pattern))
}

func NotLike(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("NOT LIKE", unwrapExpr(lhs), valNode(pattern))
}

func ILike(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("ILIKE", unwrapExpr(lhs), valNode(pattern))
}

func NotILike(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("NOT ILIKE", unwrapExpr(lhs), valNode(pattern))
}

func LikeEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "LIKE", valNode(pattern), escape)
}

func NotLikeEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "NOT LIKE", valNode(pattern), escape)
}

func ILikeEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "ILIKE", valNode(pattern), escape)
}

func NotILikeEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "NOT ILIKE", valNode(pattern), escape)
}

func SimilarTo(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("SIMILAR TO", unwrapExpr(lhs), valNode(pattern))
}

func NotSimilarTo(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("NOT SIMILAR TO", unwrapExpr(lhs), valNode(pattern))
}

func SimilarToEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "SIMILAR TO", valNode(pattern), escape)
}

func NotSimilarToEscaped(lhs deform.Expr[string], pattern, escape string) deform.BoolExpr {
	return patternEscaped(unwrapExpr(lhs), "NOT SIMILAR TO", valNode(pattern), escape)
}

func RegexMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("~", unwrapExpr(lhs), valNode(pattern))
}

func RegexIMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("~*", unwrapExpr(lhs), valNode(pattern))
}

func RegexNotMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("!~", unwrapExpr(lhs), valNode(pattern))
}

func RegexNotIMatch(lhs deform.Expr[string], pattern string) deform.BoolExpr {
	return boolOpExpr("!~*", unwrapExpr(lhs), valNode(pattern))
}

func RegexMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return boolOpExpr("~", unwrapExpr(lhs), unwrapExpr(pattern))
}

func RegexIMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return boolOpExpr("~*", unwrapExpr(lhs), unwrapExpr(pattern))
}

func RegexNotMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return boolOpExpr("!~", unwrapExpr(lhs), unwrapExpr(pattern))
}

func RegexNotIMatchExpr(lhs, pattern deform.Expr[string]) deform.BoolExpr {
	return boolOpExpr("!~*", unwrapExpr(lhs), unwrapExpr(pattern))
}

func patternQuantifier(lhs deform.Expr[string], op, quant string, patterns []string) deform.BoolExpr {
	cl := unwrapExpr(lhs)
	cloned := slices.Clone(patterns)
	arr := Array[string](cloned)
	return deform.BoolFromNode(&customASTNode{
		kind:         "pattern_quant:" + op + ":" + quant,
		key:          cloned,
		children:     []ast.Node{cl},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendOperand(w, cl); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(op)
			w.WriteByte(' ')
			w.WriteString(quant)
			w.WriteString(" (")
			w.AddArg(arr)
			w.WriteByte(')')
			return nil
		},
	})
}

func LikeAny(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return patternQuantifier(lhs, "LIKE", "ANY", patterns)
}

func LikeAll(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return patternQuantifier(lhs, "LIKE", "ALL", patterns)
}

func ILikeAny(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return patternQuantifier(lhs, "ILIKE", "ANY", patterns)
}

func ILikeAll(lhs deform.Expr[string], patterns []string) deform.BoolExpr {
	return patternQuantifier(lhs, "ILIKE", "ALL", patterns)
}

// ---------------------------------------------------------------------------
// Logical Combinators
// ---------------------------------------------------------------------------

func And(conds ...deform.BoolExpr) deform.BoolExpr { return deform.And(conds...) }
func Or(conds ...deform.BoolExpr) deform.BoolExpr  { return deform.Or(conds...) }
func Not(cond deform.BoolExpr) deform.BoolExpr     { return deform.Not(cond) }

// ---------------------------------------------------------------------------
// Arithmetic & Bitwise Operators
// ---------------------------------------------------------------------------

func Add[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("+", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Sub[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("-", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Mul[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("*", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Div[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("/", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Mod[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("%", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Pow[A, B any](lhs deform.Expr[A], rhs deform.Expr[B]) deform.ScalarExpr[float64] {
	return opExpr[float64]("^", unwrapExpr(lhs), unwrapExpr(rhs))
}

func Neg[V any](expr deform.Expr[V]) deform.ScalarExpr[V] {
	return prefixOpExpr[V]("-", unwrapExpr(expr))
}

func SqrtOp[V any](expr deform.Expr[V]) deform.ScalarExpr[float64] {
	return prefixOpExpr[float64]("|/ ", unwrapExpr(expr))
}

func CbrtOp[V any](expr deform.Expr[V]) deform.ScalarExpr[float64] {
	return prefixOpExpr[float64]("||/ ", unwrapExpr(expr))
}

func BitAnd[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("&", unwrapExpr(lhs), unwrapExpr(rhs))
}

func BitOr[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("|", unwrapExpr(lhs), unwrapExpr(rhs))
}

func BitXor[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return opExpr[V]("#", unwrapExpr(lhs), unwrapExpr(rhs))
}

func BitNot[V any](expr deform.Expr[V]) deform.ScalarExpr[V] {
	return prefixOpExpr[V]("~", unwrapExpr(expr))
}

func ShiftLeft[V, S any](lhs deform.Expr[V], shift deform.Expr[S]) deform.ScalarExpr[V] {
	return opExpr[V]("<<", unwrapExpr(lhs), unwrapExpr(shift))
}

func ShiftRight[V, S any](lhs deform.Expr[V], shift deform.Expr[S]) deform.ScalarExpr[V] {
	return opExpr[V](">>", unwrapExpr(lhs), unwrapExpr(shift))
}

// ---------------------------------------------------------------------------
// String Concatenation & Collation
// ---------------------------------------------------------------------------

// ConcatOp emits PostgreSQL || concatenation across exprs.
func ConcatOp(exprs ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(exprs) == 0 {
		return errorExpr[string](fmt.Errorf("pg: ConcatOp requires at least one expression"))
	}
	nodes := unwrapExprs(exprs)
	if len(nodes) == 1 {
		return deform.ExprFromNode[string](nodes[0])
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:         "concat_op",
		children:     nodes,
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			for i, n := range nodes {
				if i > 0 {
					w.WriteString(" || ")
				}
				if err := deform.AppendOperand(w, n); err != nil {
					return err
				}
			}
			return nil
		},
	})
}

// Collate emits (expr COLLATE "collation").
func Collate[V any](expr deform.Expr[V], collation string) deform.ScalarExpr[V] {
	if err := validatePGIdent(collation); err != nil {
		return errorExpr[V](fmt.Errorf("pg: invalid collation: %w", err))
	}
	cn := unwrapExpr(expr)
	return deform.ExprFromNode[V](&customASTNode{
		kind:         "collate",
		key:          collation,
		children:     []ast.Node{cn},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendOperand(w, cn); err != nil {
				return err
			}
			w.WriteString(" COLLATE ")
			w.Dialect().WriteIdent(w, collation)
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// Temporal Operators (AT TIME ZONE, OVERLAPS)
// ---------------------------------------------------------------------------

func AtTimeZone(expr ast.Node, tz string) deform.ScalarExpr[time.Time] {
	return AtTimeZoneExpr(expr, deform.Val(tz))
}

func AtTimeZoneExpr(expr ast.Node, tz deform.Expr[string]) deform.ScalarExpr[time.Time] {
	ce := sanitizeASTNode(expr)
	ctz := unwrapExpr(tz)
	return deform.ExprFromNode[time.Time](&customASTNode{
		kind:         "at_time_zone",
		children:     []ast.Node{ce, ctz},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := deform.AppendOperand(w, ce); err != nil {
				return err
			}
			w.WriteString(" AT TIME ZONE ")
			return deform.AppendOperand(w, ctz)
		},
	})
}

func Overlaps(start1, end1, start2, end2 ast.Node) deform.BoolExpr {
	s1, e1 := sanitizeASTNode(start1), sanitizeASTNode(end1)
	s2, e2 := sanitizeASTNode(start2), sanitizeASTNode(end2)
	return deform.BoolFromNode(&customASTNode{
		kind:         "overlaps",
		children:     []ast.Node{s1, e1, s2, e2},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			w.WriteByte('(')
			if err := deform.AppendNode(w, s1); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := deform.AppendNode(w, e1); err != nil {
				return err
			}
			w.WriteString(") OVERLAPS (")
			if err := deform.AppendNode(w, s2); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := deform.AppendNode(w, e2); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// ROW Constructors & Tuple Comparisons
// ---------------------------------------------------------------------------

// RowExpr represents a PostgreSQL ROW(expr1, expr2, ...) tuple constructor.
type RowExpr struct {
	nodes []ast.Node
	err   error
}

// Row constructs a PostgreSQL ROW(...) tuple expression.
func Row(exprs ...ast.Node) RowExpr {
	if len(exprs) == 0 {
		return RowExpr{err: fmt.Errorf("pg: ROW requires at least one expression")}
	}
	clean := make([]ast.Node, len(exprs))
	for i, e := range exprs {
		clean[i] = sanitizeASTNode(e)
	}
	return RowExpr{nodes: clean}
}

func (r RowExpr) AppendSQL(w *ast.Writer) error {
	if r.err != nil {
		return r.err
	}
	if len(r.nodes) == 0 {
		return fmt.Errorf("pg: ROW requires at least one expression")
	}
	w.WriteString("ROW(")
	for i, n := range r.nodes {
		if i > 0 {
			w.WriteString(", ")
		}
		if err := deform.AppendNode(w, n); err != nil {
			return err
		}
	}
	w.WriteByte(')')
	return nil
}

func (r RowExpr) AppendOperandSQL(w *ast.Writer) error {
	return r.AppendSQL(w)
}

func (r RowExpr) ContainsAggregate(d string) bool {
	return childrenContainAggregate(r.nodes, d)
}

func (r RowExpr) SameOrderNode(other ast.Node) bool {
	o, ok := other.(RowExpr)
	if !ok {
		return false
	}
	return sameOrderSlice(r.nodes, o.nodes) &&
		((r.err == nil && o.err == nil) || (r.err != nil && o.err != nil && r.err.Error() == o.err.Error()))
}

func rowCmp(op string, lhs, rhs RowExpr) deform.BoolExpr {
	if lhs.err != nil {
		return errorBool(lhs.err)
	}
	if rhs.err != nil {
		return errorBool(rhs.err)
	}
	if len(lhs.nodes) != len(rhs.nodes) {
		return errorBool(fmt.Errorf("pg: ROW comparison arity mismatch (%d vs %d)", len(lhs.nodes), len(rhs.nodes)))
	}
	return boolOpExpr(op, lhs, rhs)
}

func RowEq(lhs, rhs RowExpr) deform.BoolExpr  { return rowCmp("=", lhs, rhs) }
func RowNe(lhs, rhs RowExpr) deform.BoolExpr  { return rowCmp("<>", lhs, rhs) }
func RowLt(lhs, rhs RowExpr) deform.BoolExpr  { return rowCmp("<", lhs, rhs) }
func RowLte(lhs, rhs RowExpr) deform.BoolExpr { return rowCmp("<=", lhs, rhs) }
func RowGt(lhs, rhs RowExpr) deform.BoolExpr  { return rowCmp(">", lhs, rhs) }
func RowGte(lhs, rhs RowExpr) deform.BoolExpr { return rowCmp(">=", lhs, rhs) }

func RowIn(lhs RowExpr, rhs ...RowExpr) deform.BoolExpr {
	return rowInList(lhs, false, rhs)
}

func RowNotIn(lhs RowExpr, rhs ...RowExpr) deform.BoolExpr {
	return rowInList(lhs, true, rhs)
}

func rowInList(lhs RowExpr, negate bool, rhs []RowExpr) deform.BoolExpr {
	if lhs.err != nil {
		return errorBool(lhs.err)
	}
	if len(rhs) == 0 {
		if negate {
			return deform.True()
		}
		return deform.False()
	}
	children := make([]ast.Node, 1+len(rhs))
	children[0] = lhs
	for i, r := range rhs {
		if r.err != nil {
			return errorBool(r.err)
		}
		if len(r.nodes) != len(lhs.nodes) {
			return errorBool(fmt.Errorf("pg: ROW IN arity mismatch (%d vs %d)", len(lhs.nodes), len(r.nodes)))
		}
		children[i+1] = r
	}
	kw := "IN"
	if negate {
		kw = "NOT IN"
	}
	return deform.BoolFromNode(&customASTNode{
		kind:         "row_" + kw,
		children:     children,
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := lhs.AppendSQL(w); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(kw)
			w.WriteString(" (")
			for i, r := range rhs {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := r.AppendSQL(w); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func RowInSub(lhs RowExpr, sub ast.Node) deform.BoolExpr {
	if lhs.err != nil {
		return errorBool(lhs.err)
	}
	cs := sanitizeASTNode(sub)
	return deform.BoolFromNode(&customASTNode{
		kind:         "row_in_sub",
		children:     []ast.Node{lhs, cs},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := lhs.AppendSQL(w); err != nil {
				return err
			}
			w.WriteString(" IN (")
			if err := deform.AppendNode(w, cs); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func RowNotInSub(lhs RowExpr, sub ast.Node) deform.BoolExpr {
	if lhs.err != nil {
		return errorBool(lhs.err)
	}
	cs := sanitizeASTNode(sub)
	return deform.BoolFromNode(&customASTNode{
		kind:         "row_not_in_sub",
		children:     []ast.Node{lhs, cs},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := lhs.AppendSQL(w); err != nil {
				return err
			}
			w.WriteString(" NOT IN (")
			if err := deform.AppendNode(w, cs); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// Safe Custom Operator (SafeOp / SafeBoolOp)
// ---------------------------------------------------------------------------

func isPGOperatorChar(b byte) bool {
	switch b {
	case '+', '-', '*', '/', '<', '>', '=', '~', '!', '@', '#', '%', '^', '&', '|', '`', '?':
		return true
	}
	return false
}

func validatePGOperatorToken(tok string) error {
	if tok == "" || len(tok) > 63 {
		return fmt.Errorf("%w: operator token %q", errInvalidOp, tok)
	}
	if strings.Contains(tok, "--") || strings.Contains(tok, "/*") || strings.Contains(tok, "*/") {
		return fmt.Errorf("%w: comment sequence in operator %q", errInvalidOp, tok)
	}
	for i := 0; i < len(tok); i++ {
		if !isPGOperatorChar(tok[i]) {
			return fmt.Errorf("%w: disallowed character %q in operator %q", errInvalidOp, tok[i], tok)
		}
	}
	return nil
}

func validateSafePGOperator(raw string) (string, error) {
	if raw == "" || strings.IndexByte(raw, 0) >= 0 {
		return "", fmt.Errorf("%w: empty or NUL operator", errInvalidOp)
	}
	if strings.ContainsAny(raw, " \t\n\r';\\") || strings.Contains(raw, "--") || strings.Contains(raw, "/*") || strings.Contains(raw, "*/") {
		return "", fmt.Errorf("%w: unsafe characters in operator %q", errInvalidOp, raw)
	}
	if len(raw) > 10 && strings.EqualFold(raw[:9], "OPERATOR(") && raw[len(raw)-1] == ')' {
		inner := raw[9 : len(raw)-1]
		if inner == "" {
			return "", fmt.Errorf("%w: empty OPERATOR()", errInvalidOp)
		}
		if strings.HasPrefix(inner, "\"") {
			rest, ok := parseTypeIdentSegment(inner)
			if !ok || !strings.HasPrefix(rest, ".") {
				return "", fmt.Errorf("%w: invalid schema in %q", errInvalidOp, raw)
			}
			if err := validatePGOperatorToken(rest[1:]); err != nil {
				return "", err
			}
			return "OPERATOR(" + inner + ")", nil
		}
		if dot := strings.IndexByte(inner, '.'); dot >= 0 {
			schema := inner[:dot]
			opTok := inner[dot+1:]
			if !isValidUnquotedTypeIdent(schema) {
				return "", fmt.Errorf("%w: invalid schema %q in %q", errInvalidOp, schema, raw)
			}
			if err := validatePGOperatorToken(opTok); err != nil {
				return "", err
			}
			return "OPERATOR(" + inner + ")", nil
		}
		if err := validatePGOperatorToken(inner); err != nil {
			return "", err
		}
		return "OPERATOR(" + inner + ")", nil
	}
	if err := validatePGOperatorToken(raw); err != nil {
		return "", err
	}
	return raw, nil
}

// SafeOp emits a validated binary PostgreSQL operator expression (lhs <op> rhs),
// supporting standard operator tokens and schema-qualified OPERATOR(schema.op).
func SafeOp[V any](op string, lhs, rhs ast.Node) deform.ScalarExpr[V] {
	validOp, err := validateSafePGOperator(op)
	if err != nil {
		return errorExpr[V](err)
	}
	return opExpr[V](validOp, lhs, rhs)
}

// SafeBoolOp is like SafeOp but returns a deform.BoolExpr.
func SafeBoolOp(op string, lhs, rhs ast.Node) deform.BoolExpr {
	validOp, err := validateSafePGOperator(op)
	if err != nil {
		return errorBool(err)
	}
	return boolOpExpr(validOp, lhs, rhs)
}

// ---------------------------------------------------------------------------
// PG18 RETURNING OLD / NEW Helpers
// ---------------------------------------------------------------------------

func returningAliasCol[V any](alias string, col TypedColRef[V]) deform.ScalarExpr[V] {
	if err := validatePGIdent(alias); err != nil {
		return errorExpr[V](fmt.Errorf("pg: invalid RETURNING alias: %w", err))
	}
	colName, ok := deform.ColMetaName(col)
	if !ok {
		return errorExpr[V](fmt.Errorf("pg: invalid or uninitialized column for RETURNING %s", alias))
	}
	return deform.ExprFromNode[V](&customASTNode{
		kind:         "returning_alias_col",
		key:          [2]string{alias, colName},
		operandParen: false,
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, alias)
			w.WriteByte('.')
			w.Dialect().WriteIdent(w, colName)
			return nil
		},
	})
}

// Old references the pre-modification row value ("old"."col") in PostgreSQL 18 RETURNING.
func Old[V any](col TypedColRef[V]) deform.ScalarExpr[V] {
	return returningAliasCol("old", col)
}

// New references the post-modification row value ("new"."col") in PostgreSQL 18 RETURNING.
func New[V any](col TypedColRef[V]) deform.ScalarExpr[V] {
	return returningAliasCol("new", col)
}

// OldAlias references a custom-aliased OLD row ("alias"."col") in PostgreSQL 18 ReturningWith.
func OldAlias[V any](alias string, col TypedColRef[V]) deform.ScalarExpr[V] {
	return returningAliasCol(alias, col)
}

// NewAlias references a custom-aliased NEW row ("alias"."col") in PostgreSQL 18 ReturningWith.
func NewAlias[V any](alias string, col TypedColRef[V]) deform.ScalarExpr[V] {
	return returningAliasCol(alias, col)
}

// ---------------------------------------------------------------------------
// Raw SQL Template Tag (pg.SQL / pg.SQLCond)
// ---------------------------------------------------------------------------

// SQL builds a typed expression from a SQL template using ? placeholders.
func SQL[V any](tpl string, args ...any) deform.ScalarExpr[V] {
	return deform.Raw[V](tpl, args...)
}

// SQLCond builds a boolean predicate from a SQL template using ? placeholders.
func SQLCond(tpl string, args ...any) deform.BoolExpr {
	return deform.RawCond(tpl, args...)
}
