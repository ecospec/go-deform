package deform

import "github.com/ecospec/go-deform/internal/ir"

// With writes WITH name AS (...) for every relation.
func (q *SelectQuery[T]) With[_ lazy[T]](ctes ...Source) *SelectQuery[T] {
	return chain(q, relClause("WITH", ctes...))
}

// From writes FROM s.
func (q *SelectQuery[T]) From[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("FROM", s))
}

// FromLateral writes FROM LATERAL s.
func (q *SelectQuery[T]) FromLateral[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("FROM LATERAL", s))
}

// Join writes JOIN s ON on.
func (q *SelectQuery[T]) Join[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("JOIN", s, on))
}

// LeftJoin writes LEFT JOIN s ON on.
func (q *SelectQuery[T]) LeftJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("LEFT JOIN", s, on))
}

// RightJoin writes RIGHT JOIN s ON on.
func (q *SelectQuery[T]) RightJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("RIGHT JOIN", s, on))
}

// FullJoin writes FULL JOIN s ON on.
func (q *SelectQuery[T]) FullJoin[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("FULL JOIN", s, on))
}

// JoinLateral writes JOIN LATERAL s ON on.
func (q *SelectQuery[T]) JoinLateral[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("JOIN LATERAL", s, on))
}

// LeftJoinLateral writes LEFT JOIN LATERAL s ON on.
func (q *SelectQuery[T]) LeftJoinLateral[_ lazy[T]](s Source, on BoolExpr) *SelectQuery[T] {
	return chain(q, joinClause("LEFT JOIN LATERAL", s, on))
}

// CrossJoin writes CROSS JOIN s.
func (q *SelectQuery[T]) CrossJoin[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("CROSS JOIN", s))
}

// CrossJoinLateral writes CROSS JOIN LATERAL s.
func (q *SelectQuery[T]) CrossJoinLateral[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("CROSS JOIN LATERAL", s))
}

// NaturalJoin writes NATURAL JOIN s.
func (q *SelectQuery[T]) NaturalJoin[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("NATURAL JOIN", s))
}

// NaturalLeftJoin writes NATURAL LEFT JOIN s.
func (q *SelectQuery[T]) NaturalLeftJoin[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("NATURAL LEFT JOIN", s))
}

// NaturalRightJoin writes NATURAL RIGHT JOIN s.
func (q *SelectQuery[T]) NaturalRightJoin[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("NATURAL RIGHT JOIN", s))
}

// NaturalFullJoin writes NATURAL FULL JOIN s.
func (q *SelectQuery[T]) NaturalFullJoin[_ lazy[T]](s Source) *SelectQuery[T] {
	return chain(q, relClause("NATURAL FULL JOIN", s))
}

// JoinUsing writes JOIN s USING (cols).
func (q *SelectQuery[T]) JoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T] {
	return chain(q, usingClause("JOIN", s, cols))
}

// LeftJoinUsing writes LEFT JOIN s USING (cols).
func (q *SelectQuery[T]) LeftJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T] {
	return chain(q, usingClause("LEFT JOIN", s, cols))
}

// RightJoinUsing writes RIGHT JOIN s USING (cols).
func (q *SelectQuery[T]) RightJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T] {
	return chain(q, usingClause("RIGHT JOIN", s, cols))
}

// FullJoinUsing writes FULL JOIN s USING (cols).
func (q *SelectQuery[T]) FullJoinUsing[_ lazy[T]](s Source, cols ...Column) *SelectQuery[T] {
	return chain(q, usingClause("FULL JOIN", s, cols))
}

// Where writes WHERE, joining the conditions of all calls with AND.
func (q *SelectQuery[T]) Where[_ lazy[T]](conds ...BoolExpr) *SelectQuery[T] {
	return chain(q, nodeClause("WHERE", conds...))
}

// GroupBy writes GROUP BY es.
func (q *SelectQuery[T]) GroupBy[_ lazy[T]](es ...Node) *SelectQuery[T] {
	return chain(q, nodeClause("GROUP BY", es...))
}

// Having writes HAVING, joining the conditions with AND.
func (q *SelectQuery[T]) Having[_ lazy[T]](conds ...BoolExpr) *SelectQuery[T] {
	return chain(q, nodeClause("HAVING", conds...))
}

// Window writes WINDOW name AS (...) for every definition.
func (q *SelectQuery[T]) Window[_ lazy[T]](ws ...*WindowDef) *SelectQuery[T] {
	return chain(q, windowClause(ws))
}

// Distinct writes SELECT DISTINCT.
func (q *SelectQuery[T]) Distinct[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("DISTINCT"))
}

// DistinctOn writes SELECT DISTINCT ON (es).
func (q *SelectQuery[T]) DistinctOn[_ lazy[T]](es ...Node) *SelectQuery[T] {
	return chain(q, nodeClause("DISTINCT ON", es...))
}

// OrderBy writes ORDER BY orders.
func (q *SelectQuery[T]) OrderBy[_ lazy[T]](orders ...OrderExpr) *SelectQuery[T] {
	return chain(q, nodeClause("ORDER BY", orders...))
}

// Limit writes LIMIT n. A negative n is ErrOperandType, because SQLite would read it as no limit; the same holds for
// Offset, FetchFirst and FetchFirstWithTies, and for LimitExpr and OffsetExpr with a bare bound value. What another
// expression gives is not checked.
func (q *SelectQuery[T]) Limit[_ lazy[T]](n int) *SelectQuery[T] {
	return chain(q, valueClause("LIMIT", n))
}

// Offset writes OFFSET n.
func (q *SelectQuery[T]) Offset[_ lazy[T]](n int) *SelectQuery[T] {
	return chain(q, valueClause("OFFSET", n))
}

// LimitExpr writes LIMIT n with an expression.
func (q *SelectQuery[T]) LimitExpr[_ lazy[T]](n Expr[int]) *SelectQuery[T] {
	return chain(q, nodeClause("LIMIT", n))
}

// OffsetExpr writes OFFSET n with an expression.
func (q *SelectQuery[T]) OffsetExpr[_ lazy[T]](n Expr[int]) *SelectQuery[T] {
	return chain(q, nodeClause("OFFSET", n))
}

// FetchFirst writes FETCH FIRST n ROWS ONLY.
func (q *SelectQuery[T]) FetchFirst[_ lazy[T]](n int) *SelectQuery[T] {
	return chain(q, valueClause("FETCH FIRST", n))
}

// FetchFirstWithTies writes FETCH FIRST n ROWS WITH TIES.
func (q *SelectQuery[T]) FetchFirstWithTies[_ lazy[T]](n int) *SelectQuery[T] {
	return chain(q, valueClause("FETCH FIRST WITH TIES", n))
}

// ForUpdate writes FOR UPDATE.
func (q *SelectQuery[T]) ForUpdate[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("FOR UPDATE"))
}

// ForNoKeyUpdate writes FOR NO KEY UPDATE.
func (q *SelectQuery[T]) ForNoKeyUpdate[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("FOR NO KEY UPDATE"))
}

// ForShare writes FOR SHARE.
func (q *SelectQuery[T]) ForShare[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("FOR SHARE"))
}

// ForKeyShare writes FOR KEY SHARE.
func (q *SelectQuery[T]) ForKeyShare[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("FOR KEY SHARE"))
}

// SkipLocked writes SKIP LOCKED after the latest row lock.
func (q *SelectQuery[T]) SkipLocked[_ lazy[T]]() *SelectQuery[T] {
	return chain(q, ir.Phrase("SKIP LOCKED"))
}

// NoWait writes NOWAIT after the latest row lock.
func (q *SelectQuery[T]) NoWait[_ lazy[T]]() *SelectQuery[T] { return chain(q, ir.Phrase("NOWAIT")) }

// Of writes OF ts after the latest row lock.
func (q *SelectQuery[T]) Of[_ lazy[T]](ts ...Source) *SelectQuery[T] {
	return chain(q, relClause("OF", ts...))
}

// Union writes q UNION o; both sides have the same row type. When a side has a row function, the names and Go types of
// the columns must be the same on both sides, and so must the rows the two functions build from zero values; otherwise
// ToSQL gives ErrShape. The row function of q reads the whole result. This holds for all six set operations. After
// one of them only OrderBy, Limit, Offset and FetchFirst are allowed.
func (q *SelectQuery[T]) Union[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("UNION", q.s, o.s)}
}

// UnionAll writes q UNION ALL o; both sides have the same row type.
func (q *SelectQuery[T]) UnionAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("UNION ALL", q.s, o.s)}
}

// Intersect writes q INTERSECT o; both sides have the same row type.
func (q *SelectQuery[T]) Intersect[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("INTERSECT", q.s, o.s)}
}

// IntersectAll writes q INTERSECT ALL o; both sides have the same row type.
func (q *SelectQuery[T]) IntersectAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("INTERSECT ALL", q.s, o.s)}
}

// Except writes q EXCEPT o; both sides have the same row type.
func (q *SelectQuery[T]) Except[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("EXCEPT", q.s, o.s)}
}

// ExceptAll writes q EXCEPT ALL o; both sides have the same row type.
func (q *SelectQuery[T]) ExceptAll[_ lazy[T]](o *SelectQuery[T]) *SelectQuery[T] {
	return &SelectQuery[T]{setOperation("EXCEPT ALL", q.s, o.s)}
}

// Ext writes clauses only one database has.
func (q *SelectQuery[T]) Ext[_ lazy[T]](cs ...SelectClause) *SelectQuery[T] {
	return chain(q, selectClauses(cs)...)
}

// AllowUnscoped writes nothing; it lets ts appear without their required condition.
func (q *SelectQuery[T]) AllowUnscoped[_ lazy[T]](ts ...Source) *SelectQuery[T] {
	return &SelectQuery[T]{allowUnscoped(q.s, ts)}
}
