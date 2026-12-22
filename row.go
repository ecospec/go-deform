package deform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"sync"
	"time"

	"github.com/ecospec/go-deform/internal/ast"
)

type rowMode uint8

const (
	modePlan rowMode = iota
	modeScan
)

const inlineScanCols = 16

type scanSlot interface {
	reset()
	scanTarget() any
	setMeta(*columnMeta)
}

var nonColumnMeta columnMeta

type valueSlot[V any] struct {
	value V
	meta  *columnMeta
}

func (s *valueSlot[V]) reset()                { var zero V; s.value = zero }
func (s *valueSlot[V]) scanTarget() any       { return &s.value }
func (s *valueSlot[V]) setMeta(m *columnMeta) { s.meta = m }

// slotFactory values are zero-size slotOf[V]{} stamps; storing one in an
// interface does not allocate, unlike a closure capturing the generic dictionary.
type slotFactory interface {
	bind(s *scanState) (slot scanSlot, target any, needsReset bool)
}
type slotOf[V any] struct{}

func (slotOf[V]) bind(s *scanState) (scanSlot, any, bool) {
	switch any((*V)(nil)).(type) {
	case *int64:
		if s.nInt64 < len(s.int64Buf) {
			slot := &s.int64Buf[s.nInt64]
			s.nInt64++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[int64])
		return slot, &slot.value, false
	case *int32:
		if s.nInt32 < len(s.int32Buf) {
			slot := &s.int32Buf[s.nInt32]
			s.nInt32++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[int32])
		return slot, &slot.value, false
	case *string:
		if s.nString < len(s.stringBuf) {
			slot := &s.stringBuf[s.nString]
			s.nString++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[string])
		return slot, &slot.value, false
	case *float64:
		if s.nFloat64 < len(s.float64Buf) {
			slot := &s.float64Buf[s.nFloat64]
			s.nFloat64++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[float64])
		return slot, &slot.value, false
	case *bool:
		if s.nBool < len(s.boolBuf) {
			slot := &s.boolBuf[s.nBool]
			s.nBool++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[bool])
		return slot, &slot.value, false
	case *int:
		if s.nInt < len(s.intBuf) {
			slot := &s.intBuf[s.nInt]
			s.nInt++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[int])
		return slot, &slot.value, false
	case *time.Time:
		if s.nTime < len(s.timeBuf) {
			slot := &s.timeBuf[s.nTime]
			s.nTime++
			return slot, &slot.value, true
		}
		slot := new(valueSlot[time.Time])
		return slot, &slot.value, true
	case *sql.Null[string]:
		if s.nNullStr < len(s.nullStrBuf) {
			slot := &s.nullStrBuf[s.nNullStr]
			s.nNullStr++
			return slot, &slot.value, true
		}
		slot := new(valueSlot[sql.Null[string]])
		return slot, &slot.value, true
	case *sql.Null[int64]:
		if s.nNullI64 < len(s.nullI64Buf) {
			slot := &s.nullI64Buf[s.nNullI64]
			s.nNullI64++
			return slot, &slot.value, true
		}
		slot := new(valueSlot[sql.Null[int64]])
		return slot, &slot.value, true
	}
	slot := new(valueSlot[V])
	return slot, &slot.value, true
}

// Row records reads during planning, then replays the same typed reads per row.
// The constructor must read the same slots in the same order on every call.
// Expressions built inside it are rebuilt and compared for every row, so build
// costly ones, subqueries in particular, outside the constructor.
type Row struct {
	mode      rowMode
	exprs     []ast.Node
	factories []slotFactory
	expected  []ast.Node
	slots     []scanSlot
	slotIdx   int
	err       error
	client    *Client
	planned   []slotSQL // lazily rendered expected expressions
}

type slotSQL struct {
	rendered bool
	sql      string
	args     []any
	err      error
}

// IsPlanning reports whether Row is currently running in projection-planning mode.
func (r *Row) IsPlanning() bool {
	return r == nil || r.mode == modePlan
}

// SetErr records a row-level validation or hydration error during scanning.
// It is a no-op during planning and retains the first non-nil error.
func (r *Row) SetErr(err error) {
	if r == nil || r.mode == modePlan || err == nil {
		return
	}
	if r.err == nil {
		r.err = err
	}
}

func sameSlotExpr(planned, actual ast.Node) bool {
	if planned == nil || actual == nil {
		return planned == nil && actual == nil
	}
	switch p := planned.(type) {
	case *columnMeta:
		a, ok := actual.(*columnMeta)
		if !ok {
			return false
		}
		if p == a {
			return true
		}
		if p == nil || a == nil {
			return false
		}
		if p.override != nil || a.override != nil {
			return sameOrderNode(p.override, a.override)
		}
		return p.handle == a.handle && p.name == a.name
	case *aliasNode:
		a, ok := actual.(*aliasNode)
		if !ok {
			return false
		}
		return p == a || (p != nil && a != nil && p.alias == a.alias && sameOrderNode(p.expr, a.expr))
	case *aggregateNode:
		a, ok := actual.(*aggregateNode)
		return ok && (p == a || sameOrderNode(p, a))
	case *jsonPathNode:
		a, ok := actual.(*jsonPathNode)
		return ok && (p == a || sameOrderNode(p, a))
	case staticSQL:
		a, ok := actual.(staticSQL)
		return ok && p == a
	case paramNode:
		a, ok := actual.(paramNode)
		return ok && p == a
	}
	return sameOrderNode(planned, actual)
}

// sameSlotSQL compares a slot by the SQL it renders. Subqueries built inside the
// constructor hold closures and fresh table identities, so they are never
// structurally equal to the planned ones.
func (r *Row) sameSlotSQL(idx int, actual ast.Node) bool {
	if r.client == nil {
		return false
	}
	if r.planned == nil {
		r.planned = make([]slotSQL, len(r.expected))
	}
	d, schema := r.client.dialect, r.client.schemaOverride
	p := &r.planned[idx]
	if !p.rendered {
		p.sql, p.args, p.err = ast.CompileDetached(d, schema, r.expected[idx])
		p.rendered = true
	}
	if p.err != nil {
		return false
	}
	sql, args, err := ast.CompileDetached(d, schema, actual)
	return err == nil && sql == p.sql && sameArg(args, p.args)
}

// selectPlan holds the immutable projection and scan slot blueprint produced
// once during Select planning, keeping SelectQuery itself small to clone.
type selectPlan[R any] struct {
	fn         func(*Row) R
	columns    []ast.Node
	factories  []slotFactory
	exprBuf    [4]ast.Node
	factoryBuf [4]slotFactory
}

var planRowPool = sync.Pool{New: func() any {
	return &Row{mode: modePlan}
}}

func newSelectPlan[R any](fn func(*Row) R) *selectPlan[R] {
	p := &selectPlan[R]{fn: fn}
	r := planRowPool.Get().(*Row)
	r.mode = modePlan
	r.err = nil
	r.exprs, r.factories = p.exprBuf[:0], p.factoryBuf[:0]
	fn(r)
	p.columns, p.factories = r.exprs, r.factories
	r.exprs, r.factories = nil, nil
	planRowPool.Put(r)
	return p
}

// planRow backs ReturningQuery projections with inline storage.
type planRow struct {
	Row
	exprBuf    [4]ast.Node
	factoryBuf [4]slotFactory
}

func newPlan[R any](fn func(*Row) R) *Row {
	if fn == nil {
		r := &planRow{Row: Row{mode: modePlan, err: errors.New("deform: Returning requires a non-nil mapper function")}}
		return &r.Row
	}
	p := &planRow{Row: Row{mode: modePlan}}
	p.exprs, p.factories = p.exprBuf[:0], p.factoryBuf[:0]
	fn(&p.Row)
	return &p.Row
}

func (r *Row) read[V any](expr ast.Node) V {
	if idx := r.slotIdx; idx < len(r.slots) {
		if slot, ok := r.slots[idx].(*valueSlot[V]); ok {
			if idx >= len(r.expected) || sameSlotExpr(r.expected[idx], expr) || r.sameSlotSQL(idx, expr) {
				r.slotIdx = idx + 1
				return slot.value
			}
		}
	}
	if r.mode == modePlan {
		r.exprs = append(r.exprs, expr)
		r.factories = append(r.factories, slotOf[V]{})
	} else if r.err == nil {
		r.err = fmt.Errorf("%w: slot %d does not match planned projection", ErrInconsistentRowRead, r.slotIdx)
	}
	var zero V
	return zero
}

//go:noinline
func getSlow[V any](r *Row, expr NonNullExpr[V]) V {
	return r.read[V](unwrapExprNode(expr))
}

func (r *Row) Get[V any](expr NonNullExpr[V]) V {
	if idx := r.slotIdx; idx < len(r.slots) {
		if slot, ok := r.slots[idx].(*valueSlot[V]); ok {
			if col, ok := expr.(Col[V]); ok && slot.meta == col.meta {
				r.slotIdx = idx + 1
				return slot.value
			}
		}
	}
	return getSlow[V](r, expr)
}

// GetMap reads expr and transforms it via fn during scanning; fn is never called during planning.
func (r *Row) GetMap[Raw, Out any](expr NonNullExpr[Raw], fn func(Raw) (Out, error)) Out {
	if r.mode == modePlan {
		if fn == nil {
			r.exprs = append(r.exprs, errorNode{err: errors.New("deform: GetMap requires a non-nil mapper function")})
		} else {
			r.exprs = append(r.exprs, unwrapExprNode(expr))
		}
		r.factories = append(r.factories, slotOf[Raw]{})
		var zero Out
		return zero
	}
	raw := r.Get(expr)
	if r.err != nil {
		var zero Out
		return zero
	}
	if fn == nil {
		r.SetErr(errors.New("deform: GetMap requires a non-nil mapper function"))
		var zero Out
		return zero
	}
	out, err := fn(raw)
	if err != nil {
		r.SetErr(err)
		var zero Out
		return zero
	}
	return out
}

// GetPtrMap reads a nullable expression as *Raw and transforms it via fn during scanning;
// fn is never called during planning.
func (r *Row) GetPtrMap[Raw, Out any](expr Expr[Raw], fn func(*Raw) (Out, error)) Out {
	node := unwrapExprNode(expr)
	if r.mode == modePlan {
		if fn == nil {
			r.exprs = append(r.exprs, errorNode{err: errors.New("deform: GetPtrMap requires a non-nil mapper function")})
		} else {
			r.exprs = append(r.exprs, node)
		}
		r.factories = append(r.factories, slotOf[sql.Null[Raw]]{})
		var zero Out
		return zero
	}
	v := r.read[sql.Null[Raw]](node)
	if r.err != nil {
		var zero Out
		return zero
	}
	if fn == nil {
		r.SetErr(errors.New("deform: GetPtrMap requires a non-nil mapper function"))
		var zero Out
		return zero
	}
	var ptr *Raw
	if v.Valid {
		ptr = new(v.V)
	}
	out, err := fn(ptr)
	if err != nil {
		r.SetErr(err)
		var zero Out
		return zero
	}
	return out
}

func (r *Row) GetPtr[V any](expr Expr[V]) *V {
	v := r.read[sql.Null[V]](unwrapExprNode(expr))
	if !v.Valid {
		return nil
	}
	return new(v.V)
}

func (r *Row) GetNull[V any](expr Expr[V]) sql.Null[V] {
	return r.read[sql.Null[V]](unwrapExprNode(expr))
}

func (r *Row) GetJSON[T any](col JSONCol[T]) T { return r.read[JSON[T]](col.meta).V }

func (r *Row) GetJSONPtr[T any](col JSONCol[T]) *T {
	j := r.read[JSON[T]](col.meta)
	if !j.Valid {
		return nil
	}
	return new(j.V)
}

type scanState struct {
	row        Row
	slotBuf    [inlineScanCols]scanSlot
	destBuf    [inlineScanCols]any
	resetBuf   [inlineScanCols]scanSlot
	int64Buf   [inlineScanCols]valueSlot[int64]
	int32Buf   [inlineScanCols]valueSlot[int32]
	stringBuf  [inlineScanCols]valueSlot[string]
	float64Buf [inlineScanCols]valueSlot[float64]
	boolBuf    [inlineScanCols]valueSlot[bool]
	intBuf     [inlineScanCols]valueSlot[int]
	timeBuf    [inlineScanCols]valueSlot[time.Time]
	nullStrBuf [inlineScanCols]valueSlot[sql.Null[string]]
	nullI64Buf [inlineScanCols]valueSlot[sql.Null[int64]]
	nInt64     int
	nInt32     int
	nString    int
	nFloat64   int
	nBool      int
	nInt       int
	nTime      int
	nNullStr   int
	nNullI64   int
	nReset     int
}

var scanStatePool = sync.Pool{New: func() any {
	return &scanState{row: Row{mode: modeScan}}
}}

func acquireScanState(factories []slotFactory, expected []ast.Node) (*scanState, []any, []scanSlot) {
	s := scanStatePool.Get().(*scanState)
	n := len(factories)
	var slots []scanSlot
	var dest []any
	if n <= len(s.slotBuf) {
		slots = s.slotBuf[:n]
		dest = s.destBuf[:n]
	} else {
		slots = make([]scanSlot, n)
		dest = make([]any, n)
	}
	resetSlots := s.resetBuf[:0]
	for i, factory := range factories {
		slot, target, needsReset := factory.bind(s)
		meta := &nonColumnMeta
		if i < len(expected) {
			if cm, ok := expected[i].(*columnMeta); ok && cm != nil {
				meta = cm
			}
		}
		slot.setMeta(meta)
		slots[i] = slot
		dest[i] = target
		if needsReset {
			resetSlots = append(resetSlots, slot)
		}
	}
	s.nReset = len(resetSlots)
	s.row = Row{mode: modeScan, slots: slots, expected: expected}
	return s, dest, resetSlots
}

func (s *scanState) release() {
	n := min(len(s.row.slots), len(s.slotBuf))
	clear(s.slotBuf[:n])
	clear(s.destBuf[:n])
	clear(s.resetBuf[:min(s.nReset, len(s.resetBuf))])
	clear(s.stringBuf[:s.nString])
	clear(s.int64Buf[:s.nInt64])
	clear(s.int32Buf[:s.nInt32])
	clear(s.float64Buf[:s.nFloat64])
	clear(s.boolBuf[:s.nBool])
	clear(s.intBuf[:s.nInt])
	clear(s.timeBuf[:s.nTime])
	clear(s.nullStrBuf[:s.nNullStr])
	clear(s.nullI64Buf[:s.nNullI64])
	s.nInt64, s.nInt32, s.nString, s.nFloat64, s.nBool, s.nInt, s.nTime, s.nNullStr, s.nNullI64, s.nReset = 0, 0, 0, 0, 0, 0, 0, 0, 0, 0
	s.row = Row{mode: modeScan}
	scanStatePool.Put(s)
}

type rowCursor struct {
	ctx        context.Context
	rows       Rows
	closeStmt  PreparedStmt
	txRoot     *txRoot
	state      *scanState
	dest       []any
	resetSlots []scanSlot
	after      func(HookResult)
	count      int64
}

func (cur *rowCursor) open(ctx context.Context, c *Client, exec Executor, root *txRoot, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory, columns []ast.Node) error {
	if err := root.acquire(); err != nil {
		return err
	}
	return cur.openAcquired(ctx, c, exec, root, op, target, query, args, inTx, factories, columns)
}

func (cur *rowCursor) openAcquired(ctx context.Context, c *Client, exec Executor, root *txRoot, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory, columns []ast.Node) error {
	transferred := false
	defer func() {
		if !transferred {
			root.release()
		}
	}()
	if len(c.hooks) > 0 {
		ctx, cur.after = runHooks(ctx, c.hooks, newHookInfo(c, op, target, query, args, inTx))
	}
	preCanceled := ctx != nil && ctx.Err() != nil
	rows, err := exec.QueryContext(ctx, query, args...)
	if err != nil {
		root.observeExecErr(ctx, err, preCanceled)
		if cur.after != nil {
			cur.after(HookResult{Err: err})
			cur.after = nil
		}
		return err
	}
	cur.ctx = ctx
	cur.rows = rows
	cur.state, cur.dest, cur.resetSlots = acquireScanState(factories, columns)
	cur.state.row.client = c
	cur.txRoot = root
	transferred = true
	return nil
}

func (cur *rowCursor) openStmtAcquired(ctx context.Context, c *Client, stmt PreparedStmt, closeAfter bool, root *txRoot, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory, columns []ast.Node) error {
	transferred := false
	defer func() {
		if !transferred {
			if closeAfter && stmt != nil {
				_ = stmt.Close()
			}
			root.release()
		}
	}()
	if len(c.hooks) > 0 {
		ctx, cur.after = runHooks(ctx, c.hooks, newHookInfo(c, op, target, query, args, inTx))
	}
	preCanceled := ctx != nil && ctx.Err() != nil
	rows, err := stmt.QueryContext(ctx, args...)
	if err != nil {
		root.observeExecErr(ctx, err, preCanceled)
		if closeAfter {
			err = errors.Join(err, stmt.Close())
			stmt = nil
		}
		if cur.after != nil {
			cur.after(HookResult{Err: err})
			cur.after = nil
		}
		return err
	}
	cur.ctx = ctx
	cur.rows = rows
	if closeAfter {
		cur.closeStmt = stmt
	}
	cur.state, cur.dest, cur.resetSlots = acquireScanState(factories, columns)
	cur.state.row.client = c
	cur.txRoot = root
	transferred = true
	return nil
}

func (cur *rowCursor) close(errp *error, requireRow bool) {
	if cur.state != nil {
		cur.state.release()
		cur.state = nil
	}
	if cur.rows != nil {
		if cerr := cur.rows.Close(); cerr != nil {
			*errp = errors.Join(*errp, cerr)
		}
		cur.rows = nil
	}
	if cur.closeStmt != nil {
		if cerr := cur.closeStmt.Close(); cerr != nil {
			*errp = errors.Join(*errp, cerr)
		}
		cur.closeStmt = nil
	}
	if cur.txRoot != nil {
		if *errp != nil {
			cur.txRoot.observeExecErr(cur.ctx, *errp, false)
		}
		cur.txRoot.release()
		cur.txRoot = nil
	}
	if requireRow && cur.count == 0 && *errp == nil {
		*errp = ErrNoRows
	}
	if cur.after != nil {
		cur.after(HookResult{Rows: cur.count, Err: *errp})
		cur.after = nil
	}
}

func (cur *rowCursor) finish(errp *error, requireRow bool) {
	if r := recover(); r != nil {
		*errp = panicError(r)
		cur.close(errp, requireRow)
		panic(r)
	}
	cur.close(errp, requireRow)
}

func oneOrNil[R any](v R, err error) (R, bool, error) {
	if errors.Is(err, ErrNoRows) {
		var zero R
		return zero, false, nil
	}
	if err != nil {
		var zero R
		return zero, false, err
	}
	return v, true, nil
}

func scanAll[R any](cur *rowCursor, fn func(*Row) R, capHint int) (values []R, err error) {
	defer cur.finish(&err, false)
	if capHint > 0 {
		values = make([]R, 0, capHint)
	}
	r := &cur.state.row
	rows, dest, resetSlots := cur.rows, cur.dest, cur.resetSlots
	nSlots := len(r.slots)
	for rows.Next() {
		if len(resetSlots) > 0 {
			for _, slot := range resetSlots {
				slot.reset()
			}
		}
		r.slotIdx = 0
		r.err = nil
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		value := fn(r)
		if r.err != nil {
			return nil, r.err
		}
		if r.slotIdx != nSlots {
			return nil, fmt.Errorf("%w: planned %d slots, read %d", ErrInconsistentRowRead, nSlots, r.slotIdx)
		}
		cur.count++
		values = append(values, value)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	cur.close(&err, false)
	if err != nil {
		return nil, err
	}
	return values, nil
}

func scanOne[R any](cur *rowCursor, fn func(*Row) R) (value R, err error) {
	defer cur.finish(&err, true)
	var zero R
	r := &cur.state.row
	if !cur.rows.Next() {
		return zero, cur.rows.Err()
	}
	if len(cur.resetSlots) > 0 {
		for _, slot := range cur.resetSlots {
			slot.reset()
		}
	}
	r.slotIdx = 0
	r.err = nil
	if err = cur.rows.Scan(cur.dest...); err != nil {
		return zero, err
	}
	value = fn(r)
	if r.err != nil {
		return zero, r.err
	}
	if r.slotIdx != len(r.slots) {
		return zero, fmt.Errorf("%w: planned %d slots, read %d", ErrInconsistentRowRead, len(r.slots), r.slotIdx)
	}
	cur.count++
	if err = cur.rows.Err(); err != nil {
		return zero, err
	}
	cur.close(&err, true)
	if err != nil {
		return zero, err
	}
	return value, nil
}

func scanIter[R any](cur *rowCursor, fn func(*Row) R, yield func(R, error) bool) (stopped bool, err error) {
	defer cur.finish(&err, false)
	r := &cur.state.row
	rows, dest, resetSlots := cur.rows, cur.dest, cur.resetSlots
	nSlots := len(r.slots)
	for rows.Next() {
		if len(resetSlots) > 0 {
			for _, slot := range resetSlots {
				slot.reset()
			}
		}
		r.slotIdx = 0
		r.err = nil
		if err = rows.Scan(dest...); err != nil {
			return false, err
		}
		value := fn(r)
		if r.err != nil {
			return false, r.err
		}
		if r.slotIdx != nSlots {
			return false, fmt.Errorf("%w: planned %d slots, read %d", ErrInconsistentRowRead, nSlots, r.slotIdx)
		}
		cur.count++
		if !yield(value, nil) {
			return true, rows.Err()
		}
	}
	return false, rows.Err()
}

// rowReader streams mapped rows to yield; requireRow turns an empty result into ErrNoRows.
type rowReader[R any] func(ctx context.Context, yield func(R) bool, requireRow bool) error

func readAll[R any](ctx context.Context, read rowReader[R]) ([]R, error) {
	var values []R
	if err := read(ctx, func(v R) bool { values = append(values, v); return true }, false); err != nil {
		return nil, err
	}
	return values, nil
}

func readOne[R any](ctx context.Context, read rowReader[R]) (R, error) {
	var value R
	if err := read(ctx, func(v R) bool { value = v; return false }, true); err != nil {
		var zero R
		return zero, err
	}
	return value, nil
}

func readIter[R any](ctx context.Context, read rowReader[R]) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		stopped := false
		err := read(ctx, func(v R) bool { stopped = !yield(v, nil); return !stopped }, false)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

// scanRows executes a planned projection and replays fn over typed scan slots.
func scanRows[R any](ctx context.Context, c *Client, exec Executor, root *txRoot, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory, columns []ast.Node, fn func(*Row) R, yield func(R) bool, requireRow bool) (err error) {
	if fn == nil {
		return errors.New("deform: query requires a non-nil mapper function")
	}
	var cur rowCursor
	if err = cur.open(ctx, c, exec, root, op, target, query, args, inTx, factories, columns); err != nil {
		return err
	}
	defer cur.finish(&err, requireRow)
	r := &cur.state.row
	rows, dest, resetSlots := cur.rows, cur.dest, cur.resetSlots
	nSlots := len(r.slots)
	for rows.Next() {
		if len(resetSlots) > 0 {
			for _, slot := range resetSlots {
				slot.reset()
			}
		}
		r.slotIdx = 0
		r.err = nil
		if err = rows.Scan(dest...); err != nil {
			return err
		}
		value := fn(r)
		if r.err != nil {
			return r.err
		}
		if r.slotIdx != nSlots {
			return fmt.Errorf("%w: planned %d slots, read %d", ErrInconsistentRowRead, nSlots, r.slotIdx)
		}
		cur.count++
		if !yield(value) {
			break
		}
	}
	return rows.Err()
}
