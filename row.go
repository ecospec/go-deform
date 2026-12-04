package deform

import (
	"context"
	"database/sql"
	"errors"
	"iter"
	"sync"

	"github.com/ecospec/go-deform/internal/ast"
)

type rowMode uint8

const (
	modePlan rowMode = iota
	modeScan
)

const inlineScanCols = 8

type scanSlot interface {
	reset()
	scanTarget() any
}

type valueSlot[V any] struct{ value V }

func (s *valueSlot[V]) reset()          { var zero V; s.value = zero }
func (s *valueSlot[V]) scanTarget() any { return &s.value }

// slotFactory values are zero-size slotOf[V]{} stamps; storing one in an
// interface does not allocate, unlike a closure capturing the generic dictionary.
type slotFactory interface {
	bind(s *scanState) (slot scanSlot, target any, needsReset bool)
}
type slotOf[V any] struct{}

func (slotOf[V]) bind(s *scanState) (scanSlot, any, bool) {
	// Exact built-in primitives cannot implement sql.Scanner and are always
	// overwritten (or errored on NULL) by Rows.Scan, so they skip per-row reset.
	switch any((*V)(nil)).(type) {
	case *int64:
		if s.nInt64 < len(s.int64Buf) {
			slot := &s.int64Buf[s.nInt64]
			s.nInt64++
			return slot, &slot.value, false
		}
		slot := new(valueSlot[int64])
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
	}
	slot := new(valueSlot[V])
	return slot, &slot.value, true
}

// Row records reads during planning, then replays the same typed reads per row.
// The constructor must read the same slots in the same order on every call.
type Row struct {
	mode      rowMode
	exprs     []ast.Node
	factories []slotFactory
	slots     []scanSlot
	slotIdx   int
	err       error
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
			r.slotIdx = idx + 1
			return slot.value
		}
	}
	if r.mode == modePlan {
		r.exprs = append(r.exprs, expr)
		r.factories = append(r.factories, slotOf[V]{})
	} else {
		r.err = ErrInconsistentRowRead
	}
	var zero V
	return zero
}

func (r *Row) Get[V any](expr Expr[V]) V {
	if idx := r.slotIdx; idx < len(r.slots) {
		if slot, ok := r.slots[idx].(*valueSlot[V]); ok {
			r.slotIdx = idx + 1
			return slot.value
		}
	}
	if r.mode == modePlan {
		r.exprs = append(r.exprs, unwrapExprNode(expr))
		r.factories = append(r.factories, slotOf[V]{})
	} else {
		r.err = ErrInconsistentRowRead
	}
	var zero V
	return zero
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
	stringBuf  [inlineScanCols]valueSlot[string]
	float64Buf [inlineScanCols]valueSlot[float64]
	boolBuf    [inlineScanCols]valueSlot[bool]
	intBuf     [inlineScanCols]valueSlot[int]
	nInt64     int
	nString    int
	nFloat64   int
	nBool      int
	nInt       int
	nReset     int
}

var scanStatePool = sync.Pool{New: func() any {
	return &scanState{row: Row{mode: modeScan}}
}}

func acquireScanState(factories []slotFactory) (*scanState, []any, []scanSlot) {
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
		slots[i] = slot
		dest[i] = target
		if needsReset {
			resetSlots = append(resetSlots, slot)
		}
	}
	s.nReset = len(resetSlots)
	s.row = Row{mode: modeScan, slots: slots}
	return s, dest, resetSlots
}

func (s *scanState) release() {
	n := min(len(s.row.slots), len(s.slotBuf))
	clear(s.slotBuf[:n])
	clear(s.destBuf[:n])
	clear(s.resetBuf[:min(s.nReset, len(s.resetBuf))])
	clear(s.stringBuf[:s.nString])
	clear(s.int64Buf[:s.nInt64])
	clear(s.float64Buf[:s.nFloat64])
	clear(s.boolBuf[:s.nBool])
	clear(s.intBuf[:s.nInt])
	s.nInt64, s.nString, s.nFloat64, s.nBool, s.nInt, s.nReset = 0, 0, 0, 0, 0, 0
	s.row = Row{mode: modeScan}
	scanStatePool.Put(s)
}

type rowCursor struct {
	rows       Rows
	closeStmt  PreparedStmt
	state      *scanState
	dest       []any
	resetSlots []scanSlot
	after      func(HookResult)
	count      int64
}

func (cur *rowCursor) open(ctx context.Context, c *Client, exec Executor, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory) error {
	if len(c.hooks) > 0 {
		ctx, cur.after = runHooks(ctx, c.hooks, newHookInfo(c, op, target, query, args, inTx))
	}
	rows, err := exec.QueryContext(ctx, query, args...)
	if err != nil {
		if cur.after != nil {
			cur.after(HookResult{Err: err})
			cur.after = nil
		}
		return err
	}
	cur.rows = rows
	cur.state, cur.dest, cur.resetSlots = acquireScanState(factories)
	return nil
}

func (cur *rowCursor) openStmt(ctx context.Context, c *Client, stmt PreparedStmt, closeAfter bool, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory) error {
	if len(c.hooks) > 0 {
		ctx, cur.after = runHooks(ctx, c.hooks, newHookInfo(c, op, target, query, args, inTx))
	}
	rows, err := stmt.QueryContext(ctx, args...)
	if err != nil {
		if closeAfter {
			err = errors.Join(err, stmt.Close())
		}
		if cur.after != nil {
			cur.after(HookResult{Err: err})
			cur.after = nil
		}
		return err
	}
	cur.rows = rows
	if closeAfter {
		cur.closeStmt = stmt
	}
	cur.state, cur.dest, cur.resetSlots = acquireScanState(factories)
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
		if err = rows.Scan(dest...); err != nil {
			return nil, err
		}
		value := fn(r)
		if r.err != nil || r.slotIdx != nSlots {
			return nil, ErrInconsistentRowRead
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
	if err = cur.rows.Scan(cur.dest...); err != nil {
		return zero, err
	}
	value = fn(r)
	if r.err != nil || r.slotIdx != len(r.slots) {
		return zero, ErrInconsistentRowRead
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
		if err = rows.Scan(dest...); err != nil {
			return false, err
		}
		value := fn(r)
		if r.err != nil || r.slotIdx != nSlots {
			return false, ErrInconsistentRowRead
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
func scanRows[R any](ctx context.Context, c *Client, exec Executor, op OperationKind, target TableSource, query string, args []any, inTx bool, factories []slotFactory, fn func(*Row) R, yield func(R) bool, requireRow bool) (err error) {
	if fn == nil {
		return errors.New("deform: query requires a non-nil mapper function")
	}
	var cur rowCursor
	if err = cur.open(ctx, c, exec, op, target, query, args, inTx, factories); err != nil {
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
		if err = rows.Scan(dest...); err != nil {
			return err
		}
		value := fn(r)
		if r.err != nil || r.slotIdx != nSlots {
			return ErrInconsistentRowRead
		}
		cur.count++
		if !yield(value) {
			break
		}
	}
	return rows.Err()
}
