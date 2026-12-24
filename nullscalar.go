package deform

import "github.com/ecospec/go-deform/internal/ir"

// NullScalarExpr is an expression that can be NULL; Row.Get reads it as *T.
type NullScalarExpr[T any] struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (e NullScalarExpr[T]) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(e.n) }
func (NullScalarExpr[T]) exprOf(T)                                 {}
func (e NullScalarExpr[T]) readAs(r *Row) *T                       { return readPtr[T](r, e.n) }
func (e NullScalarExpr[T]) IRConflictTarget() ir.OpaqueClause      { return ir.SealClause(exprTarget(e.n)) }

// IRWrap gives satellite packages a result with the nullability of this operand.
func (NullScalarExpr[T]) IRWrap(n ir.OpaqueNode) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.Open(n)}
}

// Null writes the expression unchanged and reads it as *T.
func (e NullScalarExpr[T]) Null() NullScalarExpr[T] { return NullScalarExpr[T]{e.n} }

// NotNull writes the expression unchanged and reads it as T; a NULL fails when read.
func (e NullScalarExpr[T]) NotNull[_ lazy[T]]() ScalarExpr[T] { return ScalarExpr[T]{asserted(e.n)} }

// Asc writes e ASC.
func (e NullScalarExpr[T]) Asc() OrderExpr { return order(ir.OpAsc, e.n) }

// Desc writes e DESC.
func (e NullScalarExpr[T]) Desc() OrderExpr { return order(ir.OpDesc, e.n) }

// IsNull writes e IS NULL.
func (e NullScalarExpr[T]) IsNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNull, e.n) }

// IsNotNull writes e IS NOT NULL.
func (e NullScalarExpr[T]) IsNotNull[_ lazy[T]]() BoolExpr { return nullTest(ir.OpIsNotNull, e.n) }

// InExpr writes e IN (x1, x2, ...). Without operands nothing was given, as with In and an empty slice.
func (e NullScalarExpr[T]) InExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr {
	return given(len(xs) > 0, cond(ir.OpIn, prepend(e.n, ir.NodesOf(xs...))...))
}

// NotInExpr writes e NOT IN (x1, x2, ...). Without operands nothing was given, as with NotIn and an empty slice.
func (e NullScalarExpr[T]) NotInExpr[_ lazy[T]](xs ...Expr[T]) BoolExpr {
	return given(len(xs) > 0, cond(ir.OpNotIn, prepend(e.n, ir.NodesOf(xs...))...))
}

// In writes e IN (...) from a slice, or e IN (SELECT ...) from a one-column query.
func (e NullScalarExpr[T]) In[SliceOrQuery interface {
	~[]T | *SelectQuery[T] | *SelectQuery[*T]
}](sliceOrQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpIn, e.n, sliceOrQuery)
}

// NotIn writes e NOT IN (...); a query whose column can be NULL does not compile.
func (e NullScalarExpr[T]) NotIn[SliceOrQuery interface{ ~[]T | *SelectQuery[T] }](sliceOrNonNullQuery SliceOrQuery) BoolExpr {
	return inSet(ir.OpNotIn, e.n, sliceOrNonNullQuery)
}

// Eq writes e = v.
func (e NullScalarExpr[T]) Eq[_ lazy[T]](v T) BoolExpr { return cond(ir.OpEq, e.n, ir.Param(v)) }

// EqExpr writes e = x.
func (e NullScalarExpr[T]) EqExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpEq, e.n, ir.NodeOf(x))
}

// Neq writes e <> v.
func (e NullScalarExpr[T]) Neq[_ lazy[T]](v T) BoolExpr { return cond(ir.OpNeq, e.n, ir.Param(v)) }

// NeqExpr writes e <> x.
func (e NullScalarExpr[T]) NeqExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpNeq, e.n, ir.NodeOf(x))
}

// Gt writes e > v.
func (e NullScalarExpr[T]) Gt[_ lazy[T]](v T) BoolExpr { return cond(ir.OpGt, e.n, ir.Param(v)) }

// GtExpr writes e > x.
func (e NullScalarExpr[T]) GtExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpGt, e.n, ir.NodeOf(x))
}

// Gte writes e >= v.
func (e NullScalarExpr[T]) Gte[_ lazy[T]](v T) BoolExpr { return cond(ir.OpGte, e.n, ir.Param(v)) }

// GteExpr writes e >= x.
func (e NullScalarExpr[T]) GteExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpGte, e.n, ir.NodeOf(x))
}

// Lt writes e < v.
func (e NullScalarExpr[T]) Lt[_ lazy[T]](v T) BoolExpr { return cond(ir.OpLt, e.n, ir.Param(v)) }

// LtExpr writes e < x.
func (e NullScalarExpr[T]) LtExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpLt, e.n, ir.NodeOf(x))
}

// Lte writes e <= v.
func (e NullScalarExpr[T]) Lte[_ lazy[T]](v T) BoolExpr { return cond(ir.OpLte, e.n, ir.Param(v)) }

// LteExpr writes e <= x.
func (e NullScalarExpr[T]) LteExpr[E Expr[T]](x E) BoolExpr {
	return cond(ir.OpLte, e.n, ir.NodeOf(x))
}

// Between writes e BETWEEN lo AND hi.
func (e NullScalarExpr[T]) Between[_ lazy[T]](lo, hi T) BoolExpr {
	return cond(ir.OpBetween, e.n, ir.Param(lo), ir.Param(hi))
}

// BetweenExpr writes e BETWEEN lo AND hi, both expressions.
func (e NullScalarExpr[T]) BetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr {
	return cond(ir.OpBetween, e.n, ir.NodeOf(lo), ir.NodeOf(hi))
}

// NotBetween writes e NOT BETWEEN lo AND hi.
func (e NullScalarExpr[T]) NotBetween[_ lazy[T]](lo, hi T) BoolExpr {
	return cond(ir.OpNotBetween, e.n, ir.Param(lo), ir.Param(hi))
}

// NotBetweenExpr writes e NOT BETWEEN lo AND hi, both expressions.
func (e NullScalarExpr[T]) NotBetweenExpr[A, B Expr[T]](lo A, hi B) BoolExpr {
	return cond(ir.OpNotBetween, e.n, ir.NodeOf(lo), ir.NodeOf(hi))
}

// IsDistinctFrom writes e IS DISTINCT FROM v.
func (e NullScalarExpr[T]) IsDistinctFrom[_ lazy[T]](v T) BoolExpr {
	return never(ir.OpIsDistinctFrom, e.n, ir.Param(v))
}

// IsDistinctFromPtr writes e IS DISTINCT FROM v, with nil as NULL.
func (e NullScalarExpr[T]) IsDistinctFromPtr[_ lazy[T]](p *T) BoolExpr {
	return never(ir.OpIsDistinctFrom, e.n, paramPtr(p))
}

// IsDistinctFromExpr writes e IS DISTINCT FROM x.
func (e NullScalarExpr[T]) IsDistinctFromExpr[E Expr[T]](x E) BoolExpr {
	return never(ir.OpIsDistinctFrom, e.n, ir.NodeOf(x))
}

// IsNotDistinctFrom writes e IS NOT DISTINCT FROM v.
func (e NullScalarExpr[T]) IsNotDistinctFrom[_ lazy[T]](v T) BoolExpr {
	return never(ir.OpIsNotDistinctFrom, e.n, ir.Param(v))
}

// IsNotDistinctFromPtr writes e IS NOT DISTINCT FROM v, with nil as NULL.
func (e NullScalarExpr[T]) IsNotDistinctFromPtr[_ lazy[T]](p *T) BoolExpr {
	return never(ir.OpIsNotDistinctFrom, e.n, paramPtr(p))
}

// IsNotDistinctFromExpr writes e IS NOT DISTINCT FROM x.
func (e NullScalarExpr[T]) IsNotDistinctFromExpr[E Expr[T]](x E) BoolExpr {
	return never(ir.OpIsNotDistinctFrom, e.n, ir.NodeOf(x))
}

// Like writes e LIKE pattern. On PostgreSQL ToSQL refuses an operand that is not text, as the server would; MySQL and
// SQLite convert it.
func (e NullScalarExpr[T]) Like[_ lazy[T]](pattern string) BoolExpr {
	return given(pattern != "", cond(ir.OpLike, e.n, ir.Param(pattern)))
}

// NotLike writes e NOT LIKE pattern.
func (e NullScalarExpr[T]) NotLike[_ lazy[T]](pattern string) BoolExpr {
	return given(pattern != "", cond(ir.OpNotLike, e.n, ir.Param(pattern)))
}

// ILike writes e ILIKE pattern.
func (e NullScalarExpr[T]) ILike[_ lazy[T]](pattern string) BoolExpr {
	return given(pattern != "", cond(ir.OpILike, e.n, ir.Param(pattern)))
}

// NotILike writes e NOT ILIKE pattern.
func (e NullScalarExpr[T]) NotILike[_ lazy[T]](pattern string) BoolExpr {
	return given(pattern != "", cond(ir.OpNotILike, e.n, ir.Param(pattern)))
}

// LikeEscaped writes e LIKE pattern ESCAPE escape.
func (e NullScalarExpr[T]) LikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr {
	return given(pattern != "", cond(ir.OpLike, e.n, ir.Param(pattern), ir.Literal(escape)))
}

// NotLikeEscaped writes e NOT LIKE pattern ESCAPE escape.
func (e NullScalarExpr[T]) NotLikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr {
	return given(pattern != "", cond(ir.OpNotLike, e.n, ir.Param(pattern), ir.Literal(escape)))
}

// ILikeEscaped writes e ILIKE pattern ESCAPE escape.
func (e NullScalarExpr[T]) ILikeEscaped[_ lazy[T]](pattern, escape string) BoolExpr {
	return given(pattern != "", cond(ir.OpILike, e.n, ir.Param(pattern), ir.Literal(escape)))
}

// LikeContains writes e LIKE '%s%' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) LikeContains[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpLike, e.n, ir.Param("%"+EscapeLike(s)+"%"), ir.Literal("!")))
}

// LikePrefix writes e LIKE 's%' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) LikePrefix[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpLike, e.n, ir.Param(EscapeLike(s)+"%"), ir.Literal("!")))
}

// LikeSuffix writes e LIKE '%s' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) LikeSuffix[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpLike, e.n, ir.Param("%"+EscapeLike(s)), ir.Literal("!")))
}

// ILikeContains writes e ILIKE '%s%' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) ILikeContains[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpILike, e.n, ir.Param("%"+EscapeLike(s)+"%"), ir.Literal("!")))
}

// ILikePrefix writes e ILIKE 's%' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) ILikePrefix[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpILike, e.n, ir.Param(EscapeLike(s)+"%"), ir.Literal("!")))
}

// ILikeSuffix writes e ILIKE '%s' ESCAPE '!', with s escaped.
func (e NullScalarExpr[T]) ILikeSuffix[_ lazy[T]](s string) BoolExpr {
	return given(s != "", cond(ir.OpILike, e.n, ir.Param("%"+EscapeLike(s)), ir.Literal("!")))
}

// LikeExpr writes e LIKE x.
func (e NullScalarExpr[T]) LikeExpr[_ lazy[T]](x Expr[string]) BoolExpr {
	return likeExpr(ir.OpLike, e.n, x)
}

// NotLikeExpr writes e NOT LIKE x.
func (e NullScalarExpr[T]) NotLikeExpr[_ lazy[T]](x Expr[string]) BoolExpr {
	return likeExpr(ir.OpNotLike, e.n, x)
}

// ILikeExpr writes e ILIKE x.
func (e NullScalarExpr[T]) ILikeExpr[_ lazy[T]](x Expr[string]) BoolExpr {
	return likeExpr(ir.OpILike, e.n, x)
}

// Add writes e + v.
func (e NullScalarExpr[T]) Add[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpAdd, ir.NullIfAnyArg, e.n, ir.Param(v))}
}

// AddExpr writes e + x; the result can be NULL.
func (e NullScalarExpr[T]) AddExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpAdd, ir.NullIfAnyArg, e.n, ir.NodeOf(x))}
}

// Sub writes e - v.
func (e NullScalarExpr[T]) Sub[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpSub, ir.NullIfAnyArg, e.n, ir.Param(v))}
}

// SubExpr writes e - x; the result can be NULL.
func (e NullScalarExpr[T]) SubExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpSub, ir.NullIfAnyArg, e.n, ir.NodeOf(x))}
}

// Mul writes e * v.
func (e NullScalarExpr[T]) Mul[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpMul, ir.NullIfAnyArg, e.n, ir.Param(v))}
}

// MulExpr writes e * x; the result can be NULL.
func (e NullScalarExpr[T]) MulExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpMul, ir.NullIfAnyArg, e.n, ir.NodeOf(x))}
}

// Div writes e / v. ToSQL refuses two integers: use IntDiv, or Cast one side. A decimal e is written
// CAST(e AS REAL) on SQLite, which divides whole numbers as integers.
func (e NullScalarExpr[T]) Div[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpDiv, ir.NullAlways, e.n, ir.Param(v))}
}

// DivExpr writes e / x; the result can be NULL.
func (e NullScalarExpr[T]) DivExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpDiv, ir.NullAlways, e.n, ir.NodeOf(x))}
}

// IntDiv writes the division of e by v without its fraction, rounded toward zero: div(e, v) on PostgreSQL, e DIV v on
// MySQL, CAST(e / v AS INTEGER) on SQLite. None of them asks what the server made of e: SUM of a bigint is numeric on
// PostgreSQL, where a bare / would keep the fraction. ToSQL refuses decimals and floats on SQLite, where the division
// itself is inexact.
func (e NullScalarExpr[T]) IntDiv[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpIntDiv, ir.NullAlways, e.n, ir.Param(v))}
}

// IntDivExpr writes the division of e by x without its fraction, like IntDiv; the result can be NULL.
func (e NullScalarExpr[T]) IntDivExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpIntDiv, ir.NullAlways, e.n, ir.NodeOf(x))}
}

// Mod writes e % v. ToSQL refuses fractions on SQLite, which drops them before it divides.
func (e NullScalarExpr[T]) Mod[_ lazy[T]](v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpMod, ir.NullAlways, e.n, ir.Param(v))}
}

// ModExpr writes e % x; the result can be NULL.
func (e NullScalarExpr[T]) ModExpr[E Expr[T]](x E) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpMod, ir.NullAlways, e.n, ir.NodeOf(x))}
}

// Cast writes CAST(e AS type), with the type name taken from the record of U.
func (e NullScalarExpr[T]) Cast[U any]() NullScalarExpr[U] {
	return NullScalarExpr[U]{castNode(e.n, typeRecord[U]())}
}

// CastAs writes CAST(e AS t), with the type name given here.
func (e NullScalarExpr[T]) CastAs[U any](t SQLType) NullScalarExpr[U] {
	return NullScalarExpr[U]{castNode(e.n, t.record(typeRecord[U]().Go))}
}

// ReadAs writes the expression unchanged and reads it as another Go type.
func (e NullScalarExpr[T]) ReadAs[U any]() NullScalarExpr[U] {
	return NullScalarExpr[U]{retyped(e.n, typeRecord[U]())}
}

// Collate writes e COLLATE name.
func (e NullScalarExpr[T]) Collate[_ lazy[T]](name string) NullScalarExpr[T] {
	return NullScalarExpr[T]{named(ir.OpCollate, name, e.n)}
}

// As writes e AS name and gives a column of that name.
func (e NullScalarExpr[T]) As[_ lazy[T]](name string) NullCol[T] {
	return NullCol[T]{NullScalarExpr[T]{named(ir.OpAlias, name, e.n)}}
}
