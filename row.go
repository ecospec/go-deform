package deform

import (
	"context"
	"database/sql"
	"errors"
	"iter"

	"github.com/ecospec/go-deform/internal/ast"
)

type rowMode uint8

const (
	modePlan rowMode = iota
	modeScan
)

type scanSlot interface {
	reset()
	scanTarget() any
}

type valueSlot[V any] struct{ value V }

// slotFactory values are zero-size slotOf[V]{} stamps; storing one in an
// interface does not allocate, unlike a closure capturing the generic dictionary.
type slotFactory interface{ newSlot() scanSlot }
type slotOf[V any] struct{}

func (slotOf[V]) newSlot() scanSlot { return new(valueSlot[V]) }

func (s *valueSlot[V]) reset()          { var zero V; s.value = zero }
func (s *valueSlot[V]) scanTarget() any { return &s.value }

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

// planRow backs typical projections with inline storage, so planning a
// projection of up to eight columns costs a single allocation.
type planRow struct {
	Row
	exprBuf    [8]ast.Node
	factoryBuf [8]slotFactory
}

func newPlan[R any](fn func(*Row) R) *Row {
	p := &planRow{Row: Row{mode: modePlan}}
	p.exprs, p.factories = p.exprBuf[:0], p.factoryBuf[:0]
	fn(&p.Row)
	return &p.Row
}

func (r *Row) read[V any](expr ast.Node) V {
	var zero V
	if r.mode == modePlan {
		r.exprs = append(r.exprs, expr)
		r.factories = append(r.factories, slotOf[V]{})
		return zero
	}
	if r.slotIdx >= len(r.slots) {
		r.err = ErrInconsistentRowRead
		return zero
	}
	slot, ok := r.slots[r.slotIdx].(*valueSlot[V])
	r.slotIdx++
	if !ok {
		r.err = ErrInconsistentRowRead
		return zero
	}
	return slot.value
}

func (r *Row) Get[V any](expr Expr[V]) V { return r.read[V](expr) }

func (r *Row) GetPtr[V any](expr Expr[V]) *V {
	v := r.read[sql.Null[V]](expr)
	if !v.Valid {
		return nil
	}
	return new(v.V)
}

func (r *Row) GetNull[V any](expr Expr[V]) sql.Null[V] { return r.read[sql.Null[V]](expr) }

func (r *Row) GetJSON[T any](col JSONCol[T]) T { return r.read[JSON[T]](col).V }

func (r *Row) GetJSONPtr[T any](col JSONCol[T]) *T {
	j := r.read[JSON[T]](col)
	if !j.Valid {
		return nil
	}
	return new(j.V)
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
func scanRows[R any](ctx context.Context, c *Client, exec Executor, info *HookInfo, factories []slotFactory, fn func(*Row) R, yield func(R) bool, requireRow bool) (err error) {
	ctx, after := runHooks(ctx, c.hooks, info)
	var rows Rows
	var count int64
	defer func() {
		if rows != nil {
			err = errors.Join(err, rows.Close())
		}
		if requireRow && count == 0 && err == nil {
			err = ErrNoRows
		}
		after(HookResult{Rows: count, Err: err})
	}()
	rows, err = exec.QueryContext(ctx, info.SQL, info.Args...)
	if err != nil {
		return err
	}
	r := &Row{mode: modeScan, slots: make([]scanSlot, len(factories))}
	dest := make([]any, len(r.slots))
	for i, factory := range factories {
		r.slots[i] = factory.newSlot()
		dest[i] = r.slots[i].scanTarget()
	}
	for rows.Next() {
		for _, slot := range r.slots {
			slot.reset()
		}
		r.slotIdx, r.err = 0, nil
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		value := fn(r)
		if r.err != nil || r.slotIdx != len(r.slots) {
			return ErrInconsistentRowRead
		}
		count++
		if !yield(value) {
			break
		}
	}
	return rows.Err()
}
