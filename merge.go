package deform

import (
	"context"
	"fmt"

	"github.com/ecospec/go-deform/internal/ast"
)

type mergeMatchKind uint8

const (
	mergeMatched mergeMatchKind = iota
	mergeNotMatched
	mergeNotMatchedBySource
)

type mergeActionKind uint8

const (
	mergeActionDoNothing mergeActionKind = iota
	mergeActionDelete
	mergeActionUpdate
	mergeActionInsert
	mergeActionInsertDefault
)

type mergeClause struct {
	match   mergeMatchKind
	hasCond bool
	cond    BoolExpr
	action  mergeActionKind
	head    *setLink
	setLen  int
}

// MergeQuery is an immutable PostgreSQL 17+ MERGE statement builder.
type MergeQuery struct {
	writeBase
	using   TableSource
	on      BoolExpr
	clauses []mergeClause
}

func nilMergeQuery() *MergeQuery {
	return &MergeQuery{writeBase: writeBase{err: errNilQuery}}
}

func (c *Client) Merge(target TableSource) *MergeQuery {
	return &MergeQuery{writeBase: c.newWrite(target, true)}
}

func (q *MergeQuery) isNil() bool          { return q == nil }
func (*MergeQuery) writeOp() OperationKind { return OpMerge }
func (q *MergeQuery) writeChunks() ([]ast.Node, error) {
	if q == nil {
		return nil, errNilQuery
	}
	if q.err != nil {
		return nil, q.err
	}
	if q.client != nil && q.client.err != nil {
		return nil, q.client.err
	}
	return []ast.Node{q}, nil
}
func (q *MergeQuery) registerTables(w *ast.Writer) {
	registerWriteTables(w, q.table, q.using, nil)
}

func (q *MergeQuery) Using(source TableSource, on BoolExpr) *MergeQuery {
	if q == nil {
		return nilMergeQuery()
	}
	norm := normalizeSource(source)
	return with(q, func(clone *MergeQuery) {
		clone.using = norm
		clone.on = on
		if norm == nil && clone.err == nil {
			clone.err = fmt.Errorf("deform: MERGE USING requires a table source")
		}
	})
}

func (q *MergeQuery) appendClause(clause mergeClause, err error) *MergeQuery {
	if q == nil {
		return nilMergeQuery()
	}
	return with(q, func(clone *MergeQuery) {
		if clone.err == nil && err != nil {
			clone.err = err
		}
		clone.clauses = append(ast.CloneSlice(clone.clauses), clause)
	})
}

// MergeWhenMatched chooses the action for a MATCHED or NOT MATCHED BY SOURCE branch.
type MergeWhenMatched struct {
	query   *MergeQuery
	match   mergeMatchKind
	hasCond bool
	cond    BoolExpr
}

func (q *MergeQuery) WhenMatched() *MergeWhenMatched {
	return &MergeWhenMatched{query: q, match: mergeMatched}
}
func (q *MergeQuery) WhenMatchedAnd(cond BoolExpr) *MergeWhenMatched {
	return &MergeWhenMatched{query: q, match: mergeMatched, hasCond: true, cond: cond}
}
func (q *MergeQuery) WhenNotMatchedBySource() *MergeWhenMatched {
	return &MergeWhenMatched{query: q, match: mergeNotMatchedBySource}
}
func (q *MergeQuery) WhenNotMatchedBySourceAnd(cond BoolExpr) *MergeWhenMatched {
	return &MergeWhenMatched{query: q, match: mergeNotMatchedBySource, hasCond: true, cond: cond}
}

func (m *MergeWhenMatched) Delete() *MergeQuery {
	if m == nil || m.query == nil {
		return nilMergeQuery()
	}
	return m.query.appendClause(mergeClause{match: m.match, hasCond: m.hasCond, cond: m.cond, action: mergeActionDelete}, nil)
}
func (m *MergeWhenMatched) DoNothing() *MergeQuery {
	if m == nil || m.query == nil {
		return nilMergeQuery()
	}
	return m.query.appendClause(mergeClause{match: m.match, hasCond: m.hasCond, cond: m.cond, action: mergeActionDoNothing}, nil)
}
func (m *MergeWhenMatched) Update() *MergeUpdate {
	if m == nil || m.query == nil {
		return &MergeUpdate{query: nilMergeQuery(), err: errNilQuery}
	}
	return &MergeUpdate{query: m.query, match: m.match, hasCond: m.hasCond, cond: m.cond, err: m.query.err}
}

// MergeUpdate collects column assignments for a MERGE ... THEN UPDATE SET branch.
type MergeUpdate struct {
	query   *MergeQuery
	match   mergeMatchKind
	hasCond bool
	cond    BoolExpr
	head    *setLink
	setLen  int
	err     error
}

func (u *MergeUpdate) setVal(col *columnMeta, val any) *MergeUpdate {
	if u == nil || u.query == nil {
		return &MergeUpdate{query: nilMergeQuery(), err: errNilQuery}
	}
	clone := *u
	if clone.err != nil {
		return &clone
	}
	if clone.err = u.query.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: u.head, col: col, rhs: val}
		clone.setLen++
	}
	return &clone
}
func (u *MergeUpdate) setExpr(col *columnMeta, expr ast.Node) *MergeUpdate {
	if u == nil || u.query == nil {
		return &MergeUpdate{query: nilMergeQuery(), err: errNilQuery}
	}
	clone := *u
	if clone.err != nil {
		return &clone
	}
	if expr == nil {
		clone.err = fmt.Errorf("deform: assignment requires an expression")
		return &clone
	}
	if clone.err = u.query.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: u.head, col: col, rhs: expr, isExpr: true}
		clone.setLen++
	}
	return &clone
}
func (u *MergeUpdate) Set[V any](col WritableCol[V], val V) *MergeUpdate {
	return u.setVal(writableColMeta(col), val)
}
func (u *MergeUpdate) SetOpt[V any](col WritableCol[V], ptr *V) *MergeUpdate {
	if u == nil || u.query == nil {
		return &MergeUpdate{query: nilMergeQuery(), err: errNilQuery}
	}
	if ptr != nil {
		return u.setVal(writableColMeta(col), *ptr)
	}
	clone := *u
	if clone.err == nil {
		clone.err = u.query.checkMeta(writableColMeta(col))
	}
	return &clone
}
func (u *MergeUpdate) SetNull(col NullableCol) *MergeUpdate {
	return u.setExpr(colMeta(col), nullValue())
}
func (u *MergeUpdate) SetPtr[V any](col NullableTypedCol[V], ptr *V) *MergeUpdate {
	if ptr == nil {
		return u.setExpr(writableColMeta(col), nullValue())
	}
	return u.setVal(writableColMeta(col), *ptr)
}
func (u *MergeUpdate) SetJSON[T any](col JSONCol[T], val T) *MergeUpdate {
	return u.setVal(col.meta, NewJSON(val))
}
func (u *MergeUpdate) SetExpr[V any](col WritableCol[V], expr Expr[V]) *MergeUpdate {
	if u == nil || u.query == nil {
		return &MergeUpdate{query: nilMergeQuery(), err: errNilQuery}
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		clone := *u
		if clone.err == nil {
			clone.err = err
		}
		return &clone
	}
	return u.setExpr(writableColMeta(col), unwrapped)
}
func (u *MergeUpdate) Done() *MergeQuery {
	if u == nil || u.query == nil {
		return nilMergeQuery()
	}
	err := u.err
	if err == nil && u.setLen == 0 {
		err = ErrEmptyUpdateSet
	}
	return u.query.appendClause(mergeClause{
		match:   u.match,
		hasCond: u.hasCond,
		cond:    u.cond,
		action:  mergeActionUpdate,
		head:    u.head,
		setLen:  u.setLen,
	}, err)
}

// MergeWhenNotMatched chooses the action for a NOT MATCHED [BY TARGET] branch.
type MergeWhenNotMatched struct {
	query   *MergeQuery
	hasCond bool
	cond    BoolExpr
}

func (q *MergeQuery) WhenNotMatched() *MergeWhenNotMatched {
	return &MergeWhenNotMatched{query: q}
}
func (q *MergeQuery) WhenNotMatchedAnd(cond BoolExpr) *MergeWhenNotMatched {
	return &MergeWhenNotMatched{query: q, hasCond: true, cond: cond}
}

func (m *MergeWhenNotMatched) InsertDefaultValues() *MergeQuery {
	if m == nil || m.query == nil {
		return nilMergeQuery()
	}
	return m.query.appendClause(mergeClause{match: mergeNotMatched, hasCond: m.hasCond, cond: m.cond, action: mergeActionInsertDefault}, nil)
}
func (m *MergeWhenNotMatched) DoNothing() *MergeQuery {
	if m == nil || m.query == nil {
		return nilMergeQuery()
	}
	return m.query.appendClause(mergeClause{match: mergeNotMatched, hasCond: m.hasCond, cond: m.cond, action: mergeActionDoNothing}, nil)
}
func (m *MergeWhenNotMatched) Insert() *MergeInsert {
	if m == nil || m.query == nil {
		return &MergeInsert{query: nilMergeQuery(), err: errNilQuery}
	}
	return &MergeInsert{query: m.query, hasCond: m.hasCond, cond: m.cond, err: m.query.err}
}

// MergeInsert collects column assignments for a MERGE ... THEN INSERT branch.
type MergeInsert struct {
	query   *MergeQuery
	hasCond bool
	cond    BoolExpr
	head    *setLink
	setLen  int
	err     error
}

func (ins *MergeInsert) setVal(col *columnMeta, val any) *MergeInsert {
	if ins == nil || ins.query == nil {
		return &MergeInsert{query: nilMergeQuery(), err: errNilQuery}
	}
	clone := *ins
	if clone.err != nil {
		return &clone
	}
	if clone.err = ins.query.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: ins.head, col: col, rhs: val}
		clone.setLen++
	}
	return &clone
}
func (ins *MergeInsert) setExpr(col *columnMeta, expr ast.Node) *MergeInsert {
	if ins == nil || ins.query == nil {
		return &MergeInsert{query: nilMergeQuery(), err: errNilQuery}
	}
	clone := *ins
	if clone.err != nil {
		return &clone
	}
	if expr == nil {
		clone.err = fmt.Errorf("deform: assignment requires an expression")
		return &clone
	}
	if clone.err = ins.query.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: ins.head, col: col, rhs: expr, isExpr: true}
		clone.setLen++
	}
	return &clone
}
func (ins *MergeInsert) Set[V any](col WritableCol[V], val V) *MergeInsert {
	return ins.setVal(writableColMeta(col), val)
}
func (ins *MergeInsert) SetOpt[V any](col WritableCol[V], ptr *V) *MergeInsert {
	if ins == nil || ins.query == nil {
		return &MergeInsert{query: nilMergeQuery(), err: errNilQuery}
	}
	if ptr != nil {
		return ins.setVal(writableColMeta(col), *ptr)
	}
	clone := *ins
	if clone.err == nil {
		clone.err = ins.query.checkMeta(writableColMeta(col))
	}
	return &clone
}
func (ins *MergeInsert) SetNull(col NullableCol) *MergeInsert {
	return ins.setExpr(colMeta(col), nullValue())
}
func (ins *MergeInsert) SetPtr[V any](col NullableTypedCol[V], ptr *V) *MergeInsert {
	if ptr == nil {
		return ins.setExpr(writableColMeta(col), nullValue())
	}
	return ins.setVal(writableColMeta(col), *ptr)
}
func (ins *MergeInsert) SetJSON[T any](col JSONCol[T], val T) *MergeInsert {
	return ins.setVal(col.meta, NewJSON(val))
}
func (ins *MergeInsert) SetExpr[V any](col WritableCol[V], expr Expr[V]) *MergeInsert {
	if ins == nil || ins.query == nil {
		return &MergeInsert{query: nilMergeQuery(), err: errNilQuery}
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		clone := *ins
		if clone.err == nil {
			clone.err = err
		}
		return &clone
	}
	return ins.setExpr(writableColMeta(col), unwrapped)
}
func (ins *MergeInsert) Done() *MergeQuery {
	if ins == nil || ins.query == nil {
		return nilMergeQuery()
	}
	err := ins.err
	if err == nil && ins.setLen == 0 {
		err = ErrEmptyValues
	}
	return ins.query.appendClause(mergeClause{
		match:   mergeNotMatched,
		hasCond: ins.hasCond,
		cond:    ins.cond,
		action:  mergeActionInsert,
		head:    ins.head,
		setLen:  ins.setLen,
	}, err)
}

func (q *MergeQuery) ToSQL() (string, []any, error) {
	if q == nil {
		return "", nil, errNilQuery
	}
	return compileWrite(q.writeBase, q)
}
func (q *MergeQuery) Exec(ctx context.Context) (Result, error) {
	if q == nil {
		return zeroResult{}, errNilQuery
	}
	return execWrite(ctx, q)
}
func (q *MergeQuery) Returning[R any](fn func(*Row) R) *ReturningQuery[R] {
	return newReturning(q, fn)
}
func (q *MergeQuery) ReturningCol[V any](expr Expr[V]) *ReturningQuery[V] {
	return q.Returning(func(r *Row) V { return r.read[V](unwrapExprNode(expr)) })
}
func (q *MergeQuery) ReturningWith[R any](fn func(*Row) R, oldAlias, newAlias string) *ReturningQuery[R] {
	return newReturningWith(q, fn, oldAlias, newAlias)
}

func (q *MergeQuery) AppendSQL(w *ast.Writer) error {
	if q == nil {
		return errNilQuery
	}
	if q.err != nil {
		return q.err
	}
	if w.Dialect().Name() != "postgresql" {
		return ErrUnsupportedByDialect
	}
	if q.table == nil {
		return fmt.Errorf("deform: MERGE requires a target table")
	}
	if q.using == nil {
		return fmt.Errorf("deform: MERGE USING requires a table source")
	}
	if isNoOp(q.on) {
		return fmt.Errorf("deform: MERGE requires an ON join condition")
	}
	if len(q.clauses) == 0 {
		return fmt.Errorf("deform: MERGE requires at least one WHEN clause")
	}
	scope := w.PushScope()
	w.Check(appendCTEs(w, q.ctes()))
	q.registerTables(w)
	w.WriteString("MERGE INTO ")
	w.Check(q.table.AppendTableSQL(w))
	w.WriteString(" USING ")
	w.Check(q.using.AppendTableSQL(w))
	w.WriteString(" ON ")
	w.Check(appendNode(w, q.on))
	for _, cl := range q.clauses {
		switch cl.match {
		case mergeMatched:
			w.WriteString(" WHEN MATCHED")
		case mergeNotMatched:
			w.WriteString(" WHEN NOT MATCHED")
		case mergeNotMatchedBySource:
			w.WriteString(" WHEN NOT MATCHED BY SOURCE")
		}
		if cl.hasCond {
			if isNoOp(cl.cond) {
				w.PopScope(scope)
				return fmt.Errorf("deform: MERGE WHEN ... AND requires a non-empty condition; use WhenMatched/WhenNotMatched for an unconditional branch")
			}
			w.WriteString(" AND ")
			w.Check(appendNode(w, cl.cond))
		}
		w.WriteString(" THEN ")
		switch cl.action {
		case mergeActionDoNothing:
			w.WriteString("DO NOTHING")
		case mergeActionDelete:
			w.WriteString("DELETE")
		case mergeActionUpdate:
			w.WriteString("UPDATE SET ")
			w.Check(appendSetLinks(w, cl.head, cl.setLen, false, false))
		case mergeActionInsertDefault:
			w.WriteString("INSERT DEFAULT VALUES")
		case mergeActionInsert:
			var linkBuf [16]*setLink
			links := collectSetLinks(cl.head, cl.setLen, &linkBuf)
			w.WriteString("INSERT (")
			for i, link := range links {
				if i > 0 {
					w.WriteString(", ")
				}
				link.col.writeName(w)
			}
			w.WriteString(") VALUES (")
			for i, link := range links {
				if i > 0 {
					w.WriteString(", ")
				}
				if !link.isExpr {
					w.AddArg(link.rhs)
				} else if expr, ok := link.rhs.(ast.Node); ok && expr != nil {
					w.Check(appendNode(w, expr))
				} else {
					w.PopScope(scope)
					return fmt.Errorf("deform: assignment requires an expression")
				}
			}
			w.WriteByte(')')
		}
	}
	w.PopScope(scope)
	return w.Err()
}
