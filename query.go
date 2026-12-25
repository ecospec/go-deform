package deform

import (
	"context"
	"database/sql"
	"iter"
	"reflect"
	"strings"

	"github.com/ecospec/go-deform/internal/ir"
)

// Statement is one SQL statement; it renders to exactly one.
type Statement interface {
	TriggerBody
	IRStmt() ir.OpaqueStmt
}

// RowsOf is a statement that returns rows read as T.
type RowsOf[T any] interface {
	Statement
	rowsOf(T)
}

// SelectQuery is a SELECT whose rows are read as T.
type SelectQuery[T any] struct{ s *ir.Stmt }

// Select writes SELECT with the expressions fn reads.
func Select[T any](fn func(*Row) T) *SelectQuery[T] {
	return &SelectQuery[T]{selectStmt(rowFunc(fn))}
}

// SelectCol writes SELECT e.
func SelectCol[R any](e Readable[R]) *SelectQuery[R] {
	return &SelectQuery[R]{selectStmt(rowFunc(e.readAs))}
}

// Cols writes SELECT with the fields of a column struct; As turns the query into a relation.
func Cols[S columnStruct](s S) *SelectQuery[S] {
	q := selectStmt(ir.Projection{Kind: ir.ProjShape, Shape: s, Outs: outputs(s)})
	q.Err = checkShape("Cols", s)
	return &SelectQuery[S]{q}
}

// From writes FROM s without a select list; use it with Exists, Insert(...).Select and Select.
func From(s Source) *SelectQuery[struct{}] {
	return &SelectQuery[struct{}]{selectStmt(ir.Projection{}).With(relClause("FROM", s))}
}

func selectStmt(p ir.Projection) *ir.Stmt {
	s := ir.NewStmt("SELECT")
	s.Proj = p
	return s
}

// rowFunc keeps fn and a way to call it without knowing T.
func rowFunc[T any](fn func(*Row) T) ir.Projection {
	return ir.Projection{Kind: ir.ProjFunc, Func: fn, Run: func(row any) any { return fn(row.(*Row)) }}
}

func outputs(s any) []ir.Out {
	var outs []ir.Out
	eachField(reflect.ValueOf(s), func(sf reflect.StructField, v any) {
		c, ok := v.(Column)
		if !ok {
			return
		}
		n := ir.NodeOf(c)
		_, tagOpts, _ := strings.Cut(sf.Tag.Get("db"), ",")
		o := ir.Out{Name: columnName(sf, c), Tag: tagOpts, Path: sf.Tag.Get("path"), Node: n, Nullable: c.Info().Nullable}
		if n != nil {
			o.Type = n.Type()
		}
		outs = append(outs, o)
	})
	return outs
}

// IRStmt is the bridge to the internal statement.
func (q *SelectQuery[T]) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes SelectQuery satisfy TriggerBody via Statement.
func (q *SelectQuery[T]) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRRel gives the query as an unnamed relation. It is not a Source: As must name it first.
func (q *SelectQuery[T]) IRRel() ir.OpaqueRel {
	return ir.SealRel(&ir.Rel{ID: ir.RelID{Kind: ir.RelDerived, Body: q.s}, Outs: q.s.Proj.Outs})
}

func (*SelectQuery[T]) rowsOf(T)  {}
func (*SelectQuery[T]) anyQuery() {}

// As names the query and gives its columns: (SELECT ...) AS name, or name AS (SELECT ...) inside With.
func (q *SelectQuery[T]) As[S shapeOf[T]](name string) T {
	rel := ir.OpenRel(q.IRRel())
	rel.ID.Name = name
	if q.s.Proj.Kind != ir.ProjShape {
		rel.Err = &reason{"deform: SELECT: a query with a row function has no named columns (As); write the columns with Cols", ErrShape}
	}
	shape, _ := q.s.Proj.Shape.(T)
	return rebind(shape, rel)
}

// Select replaces the select list and keeps every other clause.
func (q *SelectQuery[T]) Select[U any](fn func(*Row) U) *SelectQuery[U] {
	return &SelectQuery[U]{project(q.s, rowFunc(fn))}
}

// SelectCol replaces the select list with e and keeps every other clause.
func (q *SelectQuery[T]) SelectCol[R any](e Readable[R]) *SelectQuery[R] {
	return &SelectQuery[R]{project(q.s, rowFunc(e.readAs))}
}

// Cols replaces the select list with the fields of a column struct and keeps every other clause.
func (q *SelectQuery[T]) Cols[S columnStruct](s S) *SelectQuery[S] {
	st := project(q.s, ir.Projection{Kind: ir.ProjShape, Shape: s, Outs: outputs(s)})
	if err := checkShape("Cols", s); err != nil && st.Err == nil {
		st.Err = err
	}
	return &SelectQuery[S]{st}
}

func project(s *ir.Stmt, p ir.Projection) *ir.Stmt {
	c := *s
	c.Proj = p
	return &c
}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *SelectQuery[T]) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// ToCountSQL returns the SQL text Count sends.
func (q *SelectQuery[T]) ToCountSQL[_ lazy[T]]() (string, []any, error) {
	return buildCountStmt(q.s, stmtClient(q.s))
}

// All runs the query and returns every row.
func (q *SelectQuery[T]) All[_ lazy[T]](ctx context.Context) ([]T, error) {
	c := stmtClient(q.s)
	if c == nil {
		return nil, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return nil, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	var out []T
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, false, false, func(row *Row) {
		if out == nil {
			out = make([]T, 0, 8)
		}
		if fn != nil {
			out = append(out, fn(row))
		} else {
			typed, _ := plan.run(row).(T)
			out = append(out, typed)
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// One runs the query and returns its only row; no row is ErrNoRows, more than one is ErrMultipleRows. Before sending,
// OrderBy without Limit or FetchFirst is ErrAmbiguousResult: write Limit(1) for the first row. A query that reads from
// a statement that writes follows the rule of RowStmt.One.
func (q *SelectQuery[T]) One[_ lazy[T]](ctx context.Context) (T, error) {
	var out T
	c := stmtClient(q.s)
	if c == nil {
		return out, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return out, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, true, true, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
	}); err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}

// OneOrNil runs the query and reports whether there was a row; more than one is ErrMultipleRows. It checks what One
// checks before sending.
func (q *SelectQuery[T]) OneOrNil[_ lazy[T]](ctx context.Context) (T, bool, error) {
	var out T
	c := stmtClient(q.s)
	if c == nil {
		return out, false, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return out, false, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	found := false
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, true, false, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
		found = true
	}); err != nil {
		var zero T
		return zero, false, err
	}
	return out, found, nil
}

// Iter runs the query and yields rows one by one.
func (q *SelectQuery[T]) Iter[_ lazy[T]](ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		c := stmtClient(q.s)
		if c == nil {
			yield(zero, ErrNoExecutor)
			return
		}
		rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
		if err != nil {
			yield(zero, err)
			return
		}
		fn, _ := q.s.Proj.Func.(func(*Row) T)
		iterStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, func(row *Row) (bool, error) {
			var val T
			if fn != nil {
				val = fn(row)
			} else {
				val, _ = plan.run(row).(T)
			}
			if err := row.end(); err != nil {
				return false, err
			}
			return yield(val, nil), nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

// Count runs the query without ORDER BY, LIMIT, OFFSET and FETCH FIRST and with COUNT(*) as its select list; a query that
// has anything but plain columns there, or DISTINCT, DISTINCT ON, GROUP BY, HAVING or a set operation, is counted as a
// derived table.
func (q *SelectQuery[T]) Count[_ lazy[T]](ctx context.Context) (int64, error) {
	c := stmtClient(q.s)
	if c == nil {
		return 0, ErrNoExecutor
	}
	sqlText, args, err := buildCountStmt(q.s, c)
	if err != nil {
		return 0, err
	}
	return execCount(ctx, c, sqlText, args)
}

// Exists runs SELECT EXISTS (query), the same text as SelectCol(deform.Exists(q)): the select list stays as it is,
// and a query without one gets SELECT 1.
func (q *SelectQuery[T]) Exists[_ lazy[T]](ctx context.Context) (bool, error) {
	c := stmtClient(q.s)
	if c == nil {
		return false, ErrNoExecutor
	}
	sqlText, args, err := buildExistsStmt(q.s, c)
	if err != nil {
		return false, err
	}
	return execExists(ctx, c, sqlText, args)
}

// Page runs Count and then the query with LIMIT and OFFSET; page starts at 1.
func (q *SelectQuery[T]) Page[_ lazy[T]](ctx context.Context, page, pageSize int) (Page[T], error) {
	var out Page[T]
	if page < 1 {
		return out, &reason{"deform: Page requires page >= 1", ErrOperandType}
	}
	if pageSize < 1 {
		return out, &reason{"deform: Page requires pageSize >= 1", ErrOperandType}
	}
	total, err := q.Count(ctx)
	if err != nil {
		return out, err
	}
	items, err := q.Limit(pageSize).Offset((page - 1) * pageSize).All(ctx)
	if err != nil {
		return out, err
	}
	return Page[T]{Total: total, Items: items, Page: page, PageSize: pageSize}, nil
}

// Page is one page of rows and the total number of rows.
type Page[T any] struct {
	Total    int64
	Items    []T
	Page     int
	PageSize int
}

// RowStmt is any statement except SELECT that returns rows: RETURNING, raw SQL, CALL, SHOW.
type RowStmt[T any] struct{ s *ir.Stmt }

// IRStmt is the bridge to the internal statement.
func (q *RowStmt[T]) IRStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }

// IRTriggerStmt makes RowStmt satisfy TriggerBody via Statement.
func (q *RowStmt[T]) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(q.s) }
func (*RowStmt[T]) rowsOf(T)                       {}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *RowStmt[T]) ToSQL() (string, []any, error) { return stmtToSQL(q.s) }

// All runs the statement and returns every row.
func (q *RowStmt[T]) All[_ lazy[T]](ctx context.Context) ([]T, error) {
	c := stmtClient(q.s)
	if c == nil {
		return nil, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return nil, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	var out []T
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, false, false, func(row *Row) {
		if out == nil {
			out = make([]T, 0, 8)
		}
		if fn != nil {
			out = append(out, fn(row))
		} else {
			typed, _ := plan.run(row).(T)
			out = append(out, typed)
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// One runs the statement and returns its only row. A statement that writes must show that it returns at most one:
// a single Insert, a condition that names the primary key or a declared unique key, or Limit(1). Otherwise it is
// ErrShape and nothing is sent; use All inside WithinTx and count the rows. Raw statements are not checked.
func (q *RowStmt[T]) One[_ lazy[T]](ctx context.Context) (T, error) {
	var out T
	c := stmtClient(q.s)
	if c == nil {
		return out, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return out, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, true, true, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
	}); err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}

// OneOrNil runs the statement and reports whether there was a row. It checks what One checks before sending.
func (q *RowStmt[T]) OneOrNil[_ lazy[T]](ctx context.Context) (T, bool, error) {
	var out T
	c := stmtClient(q.s)
	if c == nil {
		return out, false, ErrNoExecutor
	}
	rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
	if err != nil {
		return out, false, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) T)
	found := false
	if err := runStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, true, false, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
		found = true
	}); err != nil {
		var zero T
		return zero, false, err
	}
	return out, found, nil
}

// Iter runs the statement and yields rows one by one.
func (q *RowStmt[T]) Iter[_ lazy[T]](ctx context.Context) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		c := stmtClient(q.s)
		if c == nil {
			yield(zero, ErrNoExecutor)
			return
		}
		rend, plan, _, hasSec, err := renderStatement(c, q.s, false)
		if err != nil {
			yield(zero, err)
			return
		}
		fn, _ := q.s.Proj.Func.(func(*Row) T)
		iterStmtRows(ctx, c, q.s, rend, plan, hasSec, nil, func(row *Row) (bool, error) {
			var val T
			if fn != nil {
				val = fn(row)
			} else {
				val, _ = plan.run(row).(T)
			}
			if err := row.end(); err != nil {
				return false, err
			}
			return yield(val, nil), nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

func returning[T any](s *ir.Stmt, fn func(*Row) T) *RowStmt[T] {
	p := rowFunc(fn)
	p.Sets = s.Proj.Sets
	return &RowStmt[T]{project(s, p)}
}

func returningCol[R any](s *ir.Stmt, e Readable[R]) *RowStmt[R] {
	p := rowFunc(e.readAs)
	p.Sets = s.Proj.Sets
	return &RowStmt[R]{project(s, p)}
}

func returningAs[S shapeStruct](s *ir.Stmt, name string, shape S) S {
	outs := outputs(shape)
	body := project(s, ir.Projection{Kind: ir.ProjShape, Shape: shape, Outs: outs, Sets: s.Proj.Sets})
	return shaped("ReturningAs", shape, &ir.Rel{ID: ir.RelID{Kind: ir.RelDerived, Name: name, Body: body}, Outs: outs})
}

// Row is the argument of a row function.
type Row struct {
	planning      bool
	nullableDepth int
	dialect       *ir.Dialect
	// Planning fills cols and reads; every row of one run reuses the slots in reads. Two runs never share them, so a
	// compiled query, which renders once, still plans for each run.
	cols  []*ir.Node    // the select list
	reads []plannedRead // in the order of the row function, the key of Nullable and the terms of Cursor included
	next  int           // index of the next read of the current row
	err   error
}

// Get reads e: T when it is never NULL, *T when it can be.
func (r *Row) Get[R any](e Readable[R]) R { return e.readAs(r) }

// GetPtr reads e as *T, with nil for NULL.
func (r *Row) GetPtr[T any](e Expr[T]) (p *T) { return readPtr[T](r, ir.NodeOf(e)) }

// GetNull reads e as sql.Null[T], without an allocation per row.
func (r *Row) GetNull[T any](e Expr[T]) (v sql.Null[T]) {
	s := slotFor[T](r, ir.NodeOf(e))
	return sql.Null[T]{V: s.Value, Valid: !s.Null}
}

// GetMap reads e and converts it with fn; an error from fn ends the query. Planning does not call fn, and neither does
// a row whose read has failed.
func (r *Row) GetMap[R, O any](e Readable[R], fn func(R) (O, error)) (v O) {
	raw := r.Get(e)
	if r.planning || r.err != nil {
		return v
	}
	v, err := fn(raw)
	r.fail(err)
	return v
}

// Nullable reads one side of an outer join: nil when key is NULL, otherwise the result of fn.
// The key is a NOT NULL column of that side; a nullable column does not compile, and an expression that is not a
// column is ErrShape.
func (r *Row) Nullable[K, T any](key NonNullExpr[K], fn func(*Row) T) *T {
	at, present := r.readKey(ir.NodeOf(key))
	if !present {
		return nil
	}
	if r.planning {
		r.nullableDepth++
		v := fn(r)
		r.nullableDepth--
		r.endBlock(at)
		return &v
	}
	v := fn(r)
	r.endBlock(at)
	return &v
}

// readKey reads the key of a Nullable block, without a type: only NULL matters. When it is NULL the reads of the block
// are skipped.
func (r *Row) readKey(n *ir.Node) (at int, present bool) {
	at = r.next
	if r.planning {
		if n != nil && n.Op() != ir.OpColumn {
			r.fail(&reason{"deform: the key of a joined row is not a column (Nullable); pass a NOT NULL column of that side", ErrShape})
		}
		at = len(r.reads)
		r.plan(n, new(nullSlot))
		return at, true
	}
	null, ok := r.take(n).(*nullSlot)
	if !ok {
		r.mismatch(n)
		return at, false
	}
	if *null {
		r.next = r.reads[at].end
		return at, false
	}
	r.next++
	return at, true
}

func (r *Row) endBlock(at int) {
	if r.planning {
		r.reads[at].end = len(r.reads)
	}
}

// readTerm reads one term of an ordering for Keyset.Cursor: nil for NULL. A column that the row function has read
// already is not selected again.
func (r *Row) readTerm(n *ir.Node) any {
	for n != nil && (n.Op() == ir.OpAsc || n.Op() == ir.OpDesc || n.Op() == ir.OpNullsFirst || n.Op() == ir.OpNullsLast) {
		n = n.X()
	}
	if r.planning {
		s := &valueSlot[any]{}
		for _, p := range r.reads {
			if sameRead(p.node, n) {
				r.reads = append(r.reads, plannedRead{node: n, slot: s, col: p.col})
				return nil
			}
		}
		r.plan(n, s)
		return nil
	}
	return slotFor[any](r, n).Value // nil for NULL
}

// SetErr ends the query with err. The first error stays; planning ignores it.
func (r *Row) SetErr(err error) {
	if !r.planning {
		r.fail(err)
	}
}

func (r *Row) fail(err error) {
	if r.err == nil {
		r.err = err
	}
}

// IsPlanning reports whether the row function runs only to find out what it reads.
func (r *Row) IsPlanning() bool { return r.planning }
