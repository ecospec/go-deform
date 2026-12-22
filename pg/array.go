package pg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/internal/pgbridge"
)

// ---------------------------------------------------------------------------
// PostgreSQL Array Functions
// ---------------------------------------------------------------------------

func ArrayAppend[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_APPEND", unwrapExpr(arr), unwrapExpr(elem))
}

func ArrayCat[T any](a, b deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_CAT", unwrapExpr(a), unwrapExpr(b))
}

func ArrayDims(arr deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("ARRAY_DIMS", sanitizeASTNode(arr))
}

func ArrayFill[T any](val deform.Expr[T], dims deform.Node, lowerBounds ...deform.Node) deform.ScalarExpr[Array[T]] {
	if len(lowerBounds) > 1 {
		return errorExpr[Array[T]](fmt.Errorf("pg: ArrayFill accepts at most 1 lower_bounds argument"))
	}
	args := []ast.Node{unwrapExpr(val), sanitizeASTNode(dims)}
	if len(lowerBounds) == 1 {
		args = append(args, sanitizeASTNode(lowerBounds[0]))
	}
	return funcExpr[Array[T]]("ARRAY_FILL", args...)
}

func ArrayLength(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("ARRAY_LENGTH", sanitizeASTNode(arr), sanitizeASTNode(dim))
}

func ArrayLower(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("ARRAY_LOWER", sanitizeASTNode(arr), sanitizeASTNode(dim))
}

func ArrayNDims(arr deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("ARRAY_NDIMS", sanitizeASTNode(arr))
}

func ArrayPosition[T any](arr deform.Expr[Array[T]], elem deform.Expr[T], start ...deform.Node) deform.ScalarExpr[int64] {
	if len(start) > 1 {
		return errorExpr[int64](fmt.Errorf("pg: ArrayPosition accepts at most 1 start argument"))
	}
	args := []ast.Node{unwrapExpr(arr), unwrapExpr(elem)}
	if len(start) == 1 {
		args = append(args, sanitizeASTNode(start[0]))
	}
	return funcExpr[int64]("ARRAY_POSITION", args...)
}

func ArrayPositions[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[int64]] {
	return funcExpr[Array[int64]]("ARRAY_POSITIONS", unwrapExpr(arr), unwrapExpr(elem))
}

func ArrayPrepend[T any](elem deform.Expr[T], arr deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_PREPEND", unwrapExpr(elem), unwrapExpr(arr))
}

func ArrayRemove[T any](arr deform.Expr[Array[T]], elem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_REMOVE", unwrapExpr(arr), unwrapExpr(elem))
}

func ArrayReplace[T any](arr deform.Expr[Array[T]], oldElem, newElem deform.Expr[T]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_REPLACE", unwrapExpr(arr), unwrapExpr(oldElem), unwrapExpr(newElem))
}

func ArraySample[T any](arr deform.Expr[Array[T]], n deform.Node) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_SAMPLE", unwrapExpr(arr), sanitizeASTNode(n))
}

func ArrayShuffle[T any](arr deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("ARRAY_SHUFFLE", unwrapExpr(arr))
}

// ArraySort emits ARRAY_SORT(arr [, descending [, nulls_first]]) (PostgreSQL 18+).
func ArraySort[T any](arr deform.Expr[Array[T]], opts ...deform.Node) deform.ScalarExpr[Array[T]] {
	if len(opts) > 2 {
		return errorExpr[Array[T]](fmt.Errorf("pg: ArraySort accepts at most 2 optional boolean arguments (descending, nulls_first)"))
	}
	args := make([]ast.Node, 1+len(opts))
	args[0] = unwrapExpr(arr)
	for i, o := range opts {
		args[i+1] = sanitizeASTNode(o)
	}
	return funcExpr[Array[T]]("ARRAY_SORT", args...)
}

func ArrayToString(arr deform.Node, sep deform.Expr[string], nullStr ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(nullStr) > 1 {
		return errorExpr[string](fmt.Errorf("pg: ArrayToString accepts at most 1 null_string argument"))
	}
	args := []ast.Node{sanitizeASTNode(arr), unwrapExpr(sep)}
	if len(nullStr) == 1 {
		args = append(args, unwrapExpr(nullStr[0]))
	}
	return funcExpr[string]("ARRAY_TO_STRING", args...)
}

func ArrayUpper(arr, dim deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("ARRAY_UPPER", sanitizeASTNode(arr), sanitizeASTNode(dim))
}

func Cardinality(arr deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("CARDINALITY", sanitizeASTNode(arr))
}

func StringToArray(str, sep deform.Expr[string], nullStr ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	if len(nullStr) > 1 {
		return errorExpr[Array[string]](fmt.Errorf("pg: StringToArray accepts at most 1 null_string argument"))
	}
	args := []ast.Node{unwrapExpr(str), unwrapExpr(sep)}
	if len(nullStr) == 1 {
		args = append(args, unwrapExpr(nullStr[0]))
	}
	return funcExpr[Array[string]]("STRING_TO_ARRAY", args...)
}

func TrimArray[T any](arr deform.Expr[Array[T]], n deform.Node) deform.ScalarExpr[Array[T]] {
	return funcExpr[Array[T]]("TRIM_ARRAY", unwrapExpr(arr), sanitizeASTNode(n))
}

func Unnest[T any](arr deform.Expr[Array[T]]) deform.ScalarExpr[T] {
	return funcExpr[T]("UNNEST", unwrapExpr(arr))
}

// ---------------------------------------------------------------------------
// PostgreSQL Array Operators, Quantifiers, Subscripts & Literals
// ---------------------------------------------------------------------------

func ArrayContains(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("@>", lhs, rhs)
}

func ArrayContained(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("<@", lhs, rhs)
}

func ArrayOverlaps(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("&&", lhs, rhs)
}

func ArrayConcat[T any](lhs, rhs deform.Expr[Array[T]]) deform.ScalarExpr[Array[T]] {
	return opExpr[Array[T]]("||", unwrapExpr(lhs), unwrapExpr(rhs))
}

func pgEmptyBoolCond(emptySQL string, nodes ...ast.Node) deform.BoolExpr {
	return deform.BoolFromNode(&customASTNode{
		kind:     "pg_empty_bool",
		key:      emptySQL,
		children: nodes,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			for _, n := range nodes {
				if _, _, err := ast.Compile(w.Dialect(), n); err != nil {
					return err
				}
			}
			w.WriteString(emptySQL)
			return nil
		},
	})
}

func pgSliceQuantifier[V any](op, quant, emptySQL string, col deform.Expr[V], vals []V) deform.BoolExpr {
	cl := unwrapExpr(col)
	if len(vals) == 0 {
		return pgEmptyBoolCond(emptySQL, cl)
	}
	cloned := slices.Clone(vals)
	arr := Array[V](cloned)
	sqlType := pgbridge.ColSQLType(col)
	return deform.BoolFromNode(&customASTNode{
		kind:         "pg_slice_quant:" + op + ":" + quant,
		key:          [2]any{cloned, sqlType},
		children:     []ast.Node{cl},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			if err := appendOperand(w, cl); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(op)
			w.WriteByte(' ')
			w.WriteString(quant)
			w.WriteByte('(')
			w.AddArg(arr)
			if sqlType != "" {
				w.WriteString("::")
				w.WriteString(sqlType)
				w.WriteString("[]")
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// EqAny emits PostgreSQL `col = ANY($1::<type>[])` (or `col = ANY($1)` without type metadata).
// An empty vals slice emits FALSE to avoid SQL three-valued logic issues.
func EqAny[V any](col deform.Expr[V], vals []V) deform.BoolExpr {
	return pgSliceQuantifier("=", "ANY", "FALSE", col, vals)
}

// EqAnyExpr emits PostgreSQL `col = ANY(arr)` with a PostgreSQL dialect guard.
func EqAnyExpr[V any](col deform.Expr[V], arr deform.Expr[Array[V]]) deform.BoolExpr {
	cl, cr := unwrapExpr(col), unwrapExpr(arr)
	return deform.BoolFromNode(&customASTNode{
		kind:         "pg_eq_any_expr",
		children:     []ast.Node{cl, cr},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			if err := appendOperand(w, cl); err != nil {
				return err
			}
			w.WriteString(" = ANY(")
			if err := appendNode(w, cr); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// NeqAll emits PostgreSQL `col <> ALL($1::<type>[])` (or `col <> ALL($1)` without type metadata).
// An empty vals slice emits TRUE.
func NeqAll[V any](col deform.Expr[V], vals []V) deform.BoolExpr {
	return pgSliceQuantifier("<>", "ALL", "TRUE", col, vals)
}

func arrayQuantifier(op, quant string, lhs, rhs ast.Node) deform.BoolExpr {
	var validOp string
	var err error
	upper := strings.ToUpper(strings.TrimSpace(op))
	switch upper {
	case "LIKE", "NOT LIKE", "ILIKE", "NOT ILIKE":
		validOp = upper
	default:
		validOp, err = validateSafePGOperator(op)
	}
	if err != nil {
		return errorBool(err)
	}
	cl, cr := sanitizeASTNode(lhs), sanitizeASTNode(rhs)
	return deform.BoolFromNode(&customASTNode{
		kind:         "quant:" + validOp + ":" + quant,
		children:     []ast.Node{cl, cr},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := appendOperand(w, cl); err != nil {
				return err
			}
			w.WriteByte(' ')
			w.WriteString(validOp)
			w.WriteByte(' ')
			w.WriteString(quant)
			w.WriteString(" (")
			if err := appendNode(w, cr); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func EqAnyArray[V any](lhs deform.Expr[V], arr deform.Node) deform.BoolExpr {
	return arrayQuantifier("=", "ANY", unwrapExpr(lhs), arr)
}

func NeqAllArray[V any](lhs deform.Expr[V], arr deform.Node) deform.BoolExpr {
	return arrayQuantifier("<>", "ALL", unwrapExpr(lhs), arr)
}

func OpAnyArray(op string, lhs, arr deform.Node) deform.BoolExpr {
	return arrayQuantifier(op, "ANY", lhs, arr)
}

func OpAllArray(op string, lhs, arr deform.Node) deform.BoolExpr {
	return arrayQuantifier(op, "ALL", lhs, arr)
}

func OpAnySub(op string, lhs, sub deform.Node) deform.BoolExpr {
	return arrayQuantifier(op, "ANY", lhs, sub)
}

func OpAllSub(op string, lhs, sub deform.Node) deform.BoolExpr {
	return arrayQuantifier(op, "ALL", lhs, sub)
}

func writeArrayTarget(w *ast.Writer, arrExpr any, arrNode ast.Node) error {
	if _, isCol := arrExpr.(deform.ColumnRef); isCol {
		return appendNode(w, arrNode)
	}
	w.WriteByte('(')
	if err := appendNode(w, arrNode); err != nil {
		return err
	}
	w.WriteByte(')')
	return nil
}

// ArrayAt emits arr[idx] (parenthesizing non-column array expressions as required by PostgreSQL).
func ArrayAt[T any](arr deform.Expr[Array[T]], idx deform.Node) deform.ScalarExpr[T] {
	ca, ci := unwrapExpr(arr), sanitizeASTNode(idx)
	return deform.ExprFromNode[T](&customASTNode{
		kind:     "array_at",
		children: []ast.Node{ca, ci},
		appendFn: func(w *ast.Writer) error {
			if err := writeArrayTarget(w, arr, ca); err != nil {
				return err
			}
			w.WriteByte('[')
			if err := appendNode(w, ci); err != nil {
				return err
			}
			w.WriteByte(']')
			return nil
		},
	})
}

// ArraySlice emits arr[lo:hi]. Either lo or hi may be nil to omit that bound (arr[:hi] / arr[lo:] / arr[:]).
func ArraySlice[T any](arr deform.Expr[Array[T]], lo, hi deform.Node) deform.ScalarExpr[Array[T]] {
	ca := unwrapExpr(arr)
	children := []ast.Node{ca}
	var clo, chi ast.Node
	hasLo, hasHi := lo != nil, hi != nil
	if hasLo {
		clo = sanitizeASTNode(lo)
		children = append(children, clo)
	}
	if hasHi {
		chi = sanitizeASTNode(hi)
		children = append(children, chi)
	}
	return deform.ExprFromNode[Array[T]](&customASTNode{
		kind:     "array_slice",
		key:      [2]bool{hasLo, hasHi},
		children: children,
		appendFn: func(w *ast.Writer) error {
			if err := writeArrayTarget(w, arr, ca); err != nil {
				return err
			}
			w.WriteByte('[')
			if hasLo {
				if err := appendNode(w, clo); err != nil {
					return err
				}
			}
			w.WriteByte(':')
			if hasHi {
				if err := appendNode(w, chi); err != nil {
					return err
				}
			}
			w.WriteByte(']')
			return nil
		},
	})
}

// ArrayLiteral emits PostgreSQL ARRAY[elem1, elem2, ...].
func ArrayLiteral[T any](elems ...deform.Node) deform.ScalarExpr[Array[T]] {
	clean := make([]ast.Node, len(elems))
	for i, e := range elems {
		clean[i] = sanitizeASTNode(e)
	}
	return deform.ExprFromNode[Array[T]](&customASTNode{
		kind:     "array_literal",
		children: clean,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("ARRAY[")
			for i, e := range clean {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := appendNode(w, e); err != nil {
					return err
				}
			}
			w.WriteByte(']')
			return nil
		},
	})
}
