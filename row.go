package deform

import (
	"database/sql"

	"github.com/go-deform/deform/internal/ast"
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

func (s *valueSlot[V]) reset()          { var zero V; s.value = zero }
func (s *valueSlot[V]) scanTarget() any { return &s.value }

// Row records reads during planning, then replays the same typed reads per row.
// The constructor must read the same slots in the same order on every call.
type Row struct {
	mode      rowMode
	exprs     []ast.Node
	factories []func() scanSlot
	slots     []scanSlot
	slotIdx   int
	err       error
}

func (r *Row) read[V any](expr ast.Node) V {
	var zero V
	if r.mode == modePlan {
		r.exprs = append(r.exprs, expr)
		r.factories = append(r.factories, func() scanSlot { return new(valueSlot[V]) })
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
