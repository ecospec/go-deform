package deform

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ecospec/go-deform/internal/ir"
)

func init() {
	ir.CheckRowFuncFn = checkRowFuncImpl
}

// cell is a slot without its type, as the code that reads a result row sees it. n is the expression the value comes
// from: it says what the type of the slot cannot, that the text is a JSON document.
type cell interface {
	scan(src any, n *ir.Node) error
}

// valueSlot holds one cell of a result row as a T, so Row.Get returns the value without boxing it in an any. Every
// value type that has a column builds one; it is the only type besides the expressions and columns that a column of T
// may bring in, and the guard tests of examples/compile-cost say so.
type valueSlot[T any] struct {
	Value T
	Null  bool
}

// scan stores what the driver returned; nil is NULL. Whether NULL is an error depends on how the slot is read.
func (s *valueSlot[T]) scan(src any, n *ir.Node) error {
	var zero T
	s.Value, s.Null = zero, src == nil
	if s.Null {
		return nil
	}
	return decodeInto(&s.Value, src, n)
}

// nullSlot only remembers whether the cell was NULL: the key of Row.Nullable.
type nullSlot bool

func (s *nullSlot) scan(src any, _ *ir.Node) error { *s = src == nil; return nil }

// rawScanner collects one driver column value without passing *any directly to rows.Scan.
// Native pgx delivers pgtype.Numeric for *any instead of the normalized decimal string a sql.Scanner gets,
// and drivers may reuse []byte buffers across rows.
type rawScanner struct{ val any }

func (s *rawScanner) Scan(src any) error {
	if b, ok := src.([]byte); ok {
		s.val = bytes.Clone(b)
		return nil
	}
	s.val = src
	return nil
}

// slotFor gives the slot of the next read. Only this function and the two below it are built per value type.
func slotFor[T any](r *Row, n *ir.Node) *valueSlot[T] {
	if r.planning {
		s := &valueSlot[T]{Null: true}
		r.plan(n, s)
		return s
	}
	s, ok := r.take(n).(*valueSlot[T])
	if !ok {
		r.mismatch(n)
		return &valueSlot[T]{Null: true}
	}
	r.next++
	return s
}

func readValue[T any](r *Row, n *ir.Node) T {
	s := slotFor[T](r, n)
	if r.planning && len(r.reads) > 0 {
		r.reads[len(r.reads)-1].isValue = true
	}
	if s.Null {
		r.gotNull(&s.Value, n)
	}
	return s.Value
}

func readPtr[T any](r *Row, n *ir.Node) *T {
	s := slotFor[T](r, n)
	if s.Null {
		return nil
	}
	v := s.Value
	return &v
}

// plannedRead is one read of the row function. It caches rec, acceptsNil and isScanner so row reads avoid repeated
// reflect.TypeOf and sync.Map lookups without dragging typeRecord[R] into generic row shells.
type plannedRead struct {
	node       *ir.Node
	slot       cell
	rec        *ir.TypeRecord
	acceptsNil bool
	isScanner  bool
	isValue    bool
	inNullable bool
	col        int // index of the result column it takes
	end        int // for the key of Nullable: the first read after the block
}

// plannedMeta is the immutable, slot-free description of one read stored inside selectPlan (OA-2).
type plannedMeta struct {
	node       *ir.Node
	rec        *ir.TypeRecord
	goType     reflect.Type
	slotKind   uint8
	isNullKey  bool
	isCursor   bool
	isValue    bool
	inNullable bool
	acceptsNil bool
	isScanner  bool
	col        int
	end        int
	makeSlot   func() cell
}

// selectPlan is the immutable projection plan computed once per query compilation/render (OA-2).
// Every execution borrows its own scanState from scanStatePool so concurrent executions never share mutable slots.
type selectPlan struct {
	cols          []*ir.Node
	meta          []plannedMeta
	colNullableOk []bool // indexed by column 0..len(cols)-1: true when every read of that column tolerates NULL
	run           func(any) any
}

var planRowPool = sync.Pool{
	New: func() any {
		return &Row{
			planning: true,
			cols:     make([]*ir.Node, 0, 8),
			reads:    make([]plannedRead, 0, 8),
		}
	},
}

func acquirePlanRow() *Row {
	r := planRowPool.Get().(*Row)
	r.planning = true
	r.nullableDepth = 0
	r.dialect = nil
	r.cols = r.cols[:0]
	r.reads = r.reads[:0]
	r.next = 0
	r.err = nil
	return r
}

func releasePlanRow(r *Row) {
	clear(r.cols)
	r.cols = r.cols[:0]
	clear(r.reads)
	r.reads = r.reads[:0]
	r.dialect = nil
	r.err = nil
	planRowPool.Put(r)
}

func slotMeta(c cell) (rec *ir.TypeRecord, goType reflect.Type, slotKind uint8, acceptsNil, isScanner bool) {
	switch c.(type) {
	case *valueSlot[int64]:
		return ir.TypeOf(reflect.TypeFor[int64]()), reflect.TypeFor[int64](), ir.SlotInt64, false, false
	case *valueSlot[string]:
		return ir.TypeOf(reflect.TypeFor[string]()), reflect.TypeFor[string](), ir.SlotString, false, false
	case *valueSlot[int]:
		return ir.TypeOf(reflect.TypeFor[int]()), reflect.TypeFor[int](), ir.SlotInt, false, false
	case *valueSlot[int32]:
		return ir.TypeOf(reflect.TypeFor[int32]()), reflect.TypeFor[int32](), ir.SlotInt32, false, false
	case *valueSlot[float64]:
		return ir.TypeOf(reflect.TypeFor[float64]()), reflect.TypeFor[float64](), ir.SlotFloat64, false, false
	case *valueSlot[bool]:
		return ir.TypeOf(reflect.TypeFor[bool]()), reflect.TypeFor[bool](), ir.SlotBool, false, false
	case *valueSlot[time.Time]:
		return ir.TypeOf(reflect.TypeFor[time.Time]()), reflect.TypeFor[time.Time](), ir.SlotTime, false, false
	case *valueSlot[[]byte]:
		return ir.TypeOf(reflect.TypeFor[[]byte]()), reflect.TypeFor[[]byte](), ir.SlotOther, true, false
	case *nullSlot, *valueSlot[any]:
		return nil, nil, ir.SlotOther, true, false
	}
	t := reflect.TypeOf(c)
	if t == nil || t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct || t.Elem().NumField() < 1 {
		return nil, nil, ir.SlotOther, false, false
	}
	goType = t.Elem().Field(0).Type
	slotKind = ir.SlotKindOf(goType)
	rec = ir.TypeOf(goType)
	if goType.Kind() == reflect.Pointer || goType == reflect.TypeFor[any]() || goType == reflect.TypeFor[[]byte]() {
		return rec, goType, slotKind, true, false
	}
	if reflect.PointerTo(goType).Implements(reflect.TypeFor[sql.Scanner]()) {
		isScanner = true
		acceptsNil = reflect.New(goType).Interface().(sql.Scanner).Scan(nil) == nil
		return rec, goType, slotKind, acceptsNil, isScanner
	}
	return rec, goType, slotKind, false, false
}

// plan records a read together with a result column of its own.
func (r *Row) plan(n *ir.Node, c cell) {
	rec, _, _, acceptsNil, isScanner := slotMeta(c)
	r.reads = append(r.reads, plannedRead{
		node:       n,
		slot:       c,
		rec:        rec,
		acceptsNil: acceptsNil,
		isScanner:  isScanner,
		inNullable: r.nullableDepth > 0,
		col:        len(r.cols),
	})
	r.cols = append(r.cols, n)
}

// planProjection runs s.Proj.Run once on a planning Row and builds an immutable *selectPlan (OA-2).
func planProjection(s *ir.Stmt) (*selectPlan, error) {
	if s == nil {
		return nil, ErrShape
	}
	if s.Proj.Kind != ir.ProjFunc || s.Proj.Run == nil {
		return &selectPlan{}, nil
	}
	r := acquirePlanRow()
	defer releasePlanRow(r)
	s.Proj.Run(r)
	if r.err != nil {
		return nil, r.err
	}
	cols := make([]*ir.Node, len(r.cols))
	copy(cols, r.cols)
	p := &selectPlan{
		cols:          cols,
		meta:          make([]plannedMeta, len(r.reads)),
		colNullableOk: make([]bool, len(cols)),
		run:           s.Proj.Run,
	}
	for i := range p.colNullableOk {
		p.colNullableOk[i] = true
	}
	for i, pr := range r.reads {
		m := plannedMeta{
			node:       pr.node,
			rec:        pr.rec,
			isValue:    pr.isValue,
			inNullable: pr.inNullable,
			acceptsNil: pr.acceptsNil,
			isScanner:  pr.isScanner,
			col:        pr.col,
			end:        pr.end,
		}
		switch pr.slot.(type) {
		case *nullSlot:
			m.isNullKey = true
		case *valueSlot[any]:
			m.isCursor = true
		case *valueSlot[int64]:
			m.slotKind = ir.SlotInt64
		case *valueSlot[string]:
			m.slotKind = ir.SlotString
		case *valueSlot[int]:
			m.slotKind = ir.SlotInt
		case *valueSlot[int32]:
			m.slotKind = ir.SlotInt32
		case *valueSlot[float64]:
			m.slotKind = ir.SlotFloat64
		case *valueSlot[bool]:
			m.slotKind = ir.SlotBool
		case *valueSlot[time.Time]:
			m.slotKind = ir.SlotTime
		default:
			t := reflect.TypeOf(pr.slot)
			if t != nil && t.Kind() == reflect.Pointer && t.Elem().Kind() == reflect.Struct && t.Elem().NumField() >= 1 {
				m.goType = t.Elem().Field(0).Type
				m.slotKind = ir.SlotKindOf(m.goType)
				if m.slotKind == ir.SlotOther {
					slotType := t.Elem()
					m.makeSlot = func() cell {
						return reflect.New(slotType).Interface().(cell)
					}
				}
			}
		}
		p.meta[i] = m
		if pr.col >= 0 && pr.col < len(p.colNullableOk) {
			if m.isValue && !m.acceptsNil && !m.inNullable {
				p.colNullableOk[pr.col] = false
			}
		}
	}
	return p, nil
}

// scanState holds per-execution mutable buffers and inline scalar slot arrays so concurrent
// runs of a CompiledQuery never contend or share mutable cells (OA-2).
type scanState struct {
	row        Row
	i64        [16]valueSlot[int64]
	i32        [16]valueSlot[int32]
	str        [16]valueSlot[string]
	f64        [16]valueSlot[float64]
	b          [16]valueSlot[bool]
	iv         [16]valueSlot[int]
	tm         [16]valueSlot[time.Time]
	nulls      [16]nullSlot
	curs       [8]valueSlot[any]
	scanners   []rawScanner
	scanPtrs   []any
	values     []any
	colIndices []int
}

var scanStatePool = sync.Pool{
	New: func() any { return &scanState{} },
}

func acquireScanState(p *selectPlan, d *ir.Dialect, colCount int) *scanState {
	ss := scanStatePool.Get().(*scanState)
	ss.row.planning = false
	ss.row.dialect = d
	ss.row.cols = p.cols
	ss.row.next = 0
	ss.row.err = nil
	if cap(ss.row.reads) < len(p.meta) {
		ss.row.reads = make([]plannedRead, len(p.meta))
	} else {
		ss.row.reads = ss.row.reads[:len(p.meta)]
	}
	var ni64, ni32, nstr, nf64, nb, ni, ntm, nnull, ncur int
	for i, m := range p.meta {
		var slot cell
		switch {
		case m.isNullKey:
			if nnull < len(ss.nulls) {
				ss.nulls[nnull] = false
				slot = &ss.nulls[nnull]
				nnull++
			} else {
				slot = new(nullSlot)
			}
		case m.isCursor:
			if ncur < len(ss.curs) {
				ss.curs[ncur] = valueSlot[any]{}
				slot = &ss.curs[ncur]
				ncur++
			} else {
				slot = &valueSlot[any]{}
			}
		default:
			switch m.slotKind {
			case ir.SlotInt64:
				if ni64 < len(ss.i64) {
					ss.i64[ni64] = valueSlot[int64]{}
					slot = &ss.i64[ni64]
					ni64++
				} else {
					slot = &valueSlot[int64]{}
				}
			case ir.SlotInt32:
				if ni32 < len(ss.i32) {
					ss.i32[ni32] = valueSlot[int32]{}
					slot = &ss.i32[ni32]
					ni32++
				} else {
					slot = &valueSlot[int32]{}
				}
			case ir.SlotString:
				if nstr < len(ss.str) {
					ss.str[nstr] = valueSlot[string]{}
					slot = &ss.str[nstr]
					nstr++
				} else {
					slot = &valueSlot[string]{}
				}
			case ir.SlotFloat64:
				if nf64 < len(ss.f64) {
					ss.f64[nf64] = valueSlot[float64]{}
					slot = &ss.f64[nf64]
					nf64++
				} else {
					slot = &valueSlot[float64]{}
				}
			case ir.SlotBool:
				if nb < len(ss.b) {
					ss.b[nb] = valueSlot[bool]{}
					slot = &ss.b[nb]
					nb++
				} else {
					slot = &valueSlot[bool]{}
				}
			case ir.SlotInt:
				if ni < len(ss.iv) {
					ss.iv[ni] = valueSlot[int]{}
					slot = &ss.iv[ni]
					ni++
				} else {
					slot = &valueSlot[int]{}
				}
			case ir.SlotTime:
				if ntm < len(ss.tm) {
					ss.tm[ntm] = valueSlot[time.Time]{}
					slot = &ss.tm[ntm]
					ntm++
				} else {
					slot = &valueSlot[time.Time]{}
				}
			default:
				if m.makeSlot != nil {
					slot = m.makeSlot()
				} else {
					slot = &valueSlot[any]{}
				}
			}
		}
		ss.row.reads[i] = plannedRead{
			node:       m.node,
			slot:       slot,
			rec:        m.rec,
			acceptsNil: m.acceptsNil,
			isScanner:  m.isScanner,
			isValue:    m.isValue,
			inNullable: m.inNullable,
			col:        m.col,
			end:        m.end,
		}
	}
	if cap(ss.scanners) < colCount {
		ss.scanners = make([]rawScanner, colCount)
		ss.scanPtrs = make([]any, colCount)
		ss.values = make([]any, colCount)
	} else {
		ss.scanners = ss.scanners[:colCount]
		ss.scanPtrs = ss.scanPtrs[:colCount]
		ss.values = ss.values[:colCount]
	}
	for i := range colCount {
		ss.scanners[i].val = nil
		ss.scanPtrs[i] = &ss.scanners[i]
		ss.values[i] = nil
	}
	return ss
}

func releaseScanState(ss *scanState) {
	ss.row.dialect = nil
	ss.row.cols = nil
	clear(ss.row.reads)
	ss.row.reads = ss.row.reads[:0]
	for i := range ss.scanners {
		ss.scanners[i].val = nil
		ss.scanPtrs[i] = nil
		ss.values[i] = nil
	}
	ss.colIndices = ss.colIndices[:0]
	scanStatePool.Put(ss)
}

// resolveRawColumnMap maps Field/NullField reads in db.Raw/my.Explain/etc. by column name.
func resolveRawColumnMap(rows Rows, p *selectPlan) ([]int, int, error) {
	namer, ok := rows.(ColumnNamer)
	if !ok {
		return nil, 0, &reason{"deform: driver rows do not implement ColumnNamer (Columns); required for Raw / named Field reads", ErrUnsupportedByDriver}
	}
	names, err := namer.Columns()
	if err != nil {
		return nil, 0, err
	}
	colMap := make([]int, len(p.meta))
	for i, m := range p.meta {
		target := ""
		n := m.node
		for n != nil && n.Op() == ir.OpReadAs {
			n = n.X()
		}
		if n != nil && n.Op() == ir.OpColumn && n.Rel() == nil && n.Name() != "" {
			target = n.Name()
		}
		if target == "" {
			if m.col >= len(names) {
				return nil, 0, &reason{fmt.Sprintf("deform: raw result has %d columns, plan expects at least %d", len(names), m.col+1), ErrShape}
			}
			colMap[i] = m.col
			continue
		}
		found := -1
		for j, nm := range names {
			if nm == target {
				found = j
				break
			}
		}
		if found < 0 {
			for j, nm := range names {
				if strings.EqualFold(nm, target) {
					found = j
					break
				}
			}
		}
		if found < 0 {
			return nil, 0, &reason{fmt.Sprintf("deform: raw result has no column %q (available: %v)", target, names), ErrShape}
		}
		colMap[i] = found
	}
	return colMap, len(names), nil
}

// take gives the slot planned for the next read, or nil when that read is not n.
func (r *Row) take(n *ir.Node) cell {
	if r.next < len(r.reads) && sameRead(r.reads[r.next].node, n) {
		return r.reads[r.next].slot
	}
	return nil
}

// mismatch ends the query: the row function asked for n where the plan has something else.
func (r *Row) mismatch(n *ir.Node) {
	planned := "nothing"
	if r.next < len(r.reads) {
		planned = nodeText(r.reads[r.next].node)
	}
	r.fail(&reason{fmt.Sprintf("deform: read %d is %s, planned %s (Select); do not decide which columns to read from row data",
		r.next+1, nodeText(n), planned), ErrInconsistentRowRead})
}

// gotNull handles a NULL that was read as a value: an error, unless the type takes NULL itself. Those are the types
// database/sql gives a nil to: one whose Scan accepts nil, []byte, any, and pointers.
func (r *Row) gotNull(dst any, n *ir.Node) {
	if r.planning || r.err != nil {
		return
	}
	if idx := r.next - 1; idx >= 0 && idx < len(r.reads) && r.reads[idx].rec != nil {
		p := r.reads[idx]
		if p.isScanner {
			if dst.(sql.Scanner).Scan(nil) == nil {
				return
			}
		} else if p.acceptsNil {
			return
		}
	} else {
		switch d := dst.(type) {
		case *any, *[]byte:
			return
		case sql.Scanner:
			if d.Scan(nil) == nil {
				return
			}
		}
		if reflect.TypeOf(dst).Elem().Kind() == reflect.Pointer {
			return
		}
	}
	why, fix := "although its type says it never is", "use GetPtr"
	switch {
	case n.Op() == ir.OpColumn:
		fix = "use GetPtr, or declare the column NullCol"
	case n.Op() == ir.OpReadAs && n.Null() == ir.NullByUserWord:
		why, fix = "although NotNull() promised a value", "use GetPtr, or drop NotNull()"
	}
	r.fail(&reason{fmt.Sprintf("deform: result column %d, %s, is NULL %s (Get); %s",
		r.reads[r.next-1].col+1, nodeText(n), why, fix), ErrMayBeNull})
}

// begin puts one result row into the slots; values has one element per result column: what the driver hands to a
// sql.Scanner. The caller must not collect them in *any, where native pgx gives pgtype.Numeric in place of the string a
// Scanner gets. It has cloned bytes, whose memory the driver reuses.
func (r *Row) begin(values []any) error {
	r.next, r.err = 0, nil
	for _, p := range r.reads {
		if err := r.scanSlot(p.slot, values[p.col], p.node); err != nil {
			return err
		}
	}
	return nil
}

func (r *Row) beginMapped(values []any, colMap []int) error {
	r.next, r.err = 0, nil
	for i, p := range r.reads {
		idx := p.col
		if colMap != nil && i < len(colMap) {
			idx = colMap[i]
		}
		if err := r.scanSlot(p.slot, values[idx], p.node); err != nil {
			return err
		}
	}
	return nil
}

func (r *Row) scanSlot(s cell, src any, n *ir.Node) error {
	if r.dialect == nil || n == nil || n.Kind() != ir.KindJSON {
		return s.scan(src, n)
	}
	if src == nil {
		return s.scan(nil, n)
	}
	// JSONRows needs dialect context (MySQL d.Loc per OA-1, binary hex/base64 decoding).
	if n.Op() == ir.OpJSONRows {
		return decodeJSONRowsSlot(s, src, n, r.dialect)
	}
	return s.scan(src, n)
}

// end finishes one row. A row function that made fewer reads than planned took a different branch; an error it set
// itself goes first.
func (r *Row) end() error {
	if r.err == nil && r.next != len(r.reads) {
		r.fail(&reason{fmt.Sprintf("deform: %d reads, planned %d (Select); do not decide which columns to read from row data",
			r.next, len(r.reads)), ErrInconsistentRowRead})
	}
	return r.err
}

func checkPlannedNode(n *ir.Node, dbs *ir.Databases) error {
	if n == nil {
		return &reason{"deform: row function read an unbound column or nil expression; bind the model with NewTable", ErrDefinition}
	}
	if n.Op() == ir.OpColumn && n.Name() == "" {
		return &reason{"deform: row function read an unbound column; bind the model with NewTable", ErrDefinition}
	}
	if n.DBs() != 0 {
		*dbs &= n.DBs()
	}
	for i := range n.NumArgs() {
		if err := checkPlannedNode(n.ArgAt(i), dbs); err != nil {
			return err
		}
	}
	return nil
}

func sampleTripletForMeta(m plannedMeta, col *ir.Node) (zeroVal, altA, altB any) {
	if col != nil && col.Kind() == ir.KindJSON {
		if col.Op() == ir.OpJSONRows {
			return []byte("[]"), []byte("[]"), []byte("[]")
		}
		gt := m.goType
		for gt != nil && gt.Kind() == reflect.Pointer {
			gt = gt.Elem()
		}
		if gt != nil {
			switch gt.Kind() {
			case reflect.Slice, reflect.Array:
				if gt.Elem().Kind() != reflect.Uint8 || gt == reflect.TypeFor[RawJSON]() || gt == reflect.TypeFor[jsontext.Value]() {
					if gt == reflect.TypeFor[RawJSON]() || gt == reflect.TypeFor[jsontext.Value]() {
						return []byte("{}"), []byte(`{"a":1}`), []byte(`{"b":2}`)
					}
					return []byte("[]"), []byte("[]"), []byte("[]")
				}
			case reflect.String:
				return []byte(`""`), []byte(`"alpha"`), []byte(`"beta"`)
			case reflect.Bool:
				return []byte("false"), []byte("true"), []byte("false")
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
				reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
				reflect.Float32, reflect.Float64:
				return []byte("0"), []byte("1"), []byte("2")
			}
		}
		return []byte("{}"), []byte(`{"a":1}`), []byte(`{"b":2}`)
	}

	if m.rec != nil && len(m.rec.Labels) > 0 {
		l0 := m.rec.Labels[0]
		l1 := m.rec.Labels[min(1, len(m.rec.Labels)-1)]
		l2 := m.rec.Labels[len(m.rec.Labels)-1]
		return l0, l1, l2
	}

	switch m.slotKind {
	case ir.SlotInt64, ir.SlotInt, ir.SlotInt32:
		return int64(0), int64(1), int64(2)
	case ir.SlotFloat64:
		return float64(0), float64(1.5), float64(2.5)
	case ir.SlotBool:
		return false, true, false
	case ir.SlotString:
		return "", "alpha", "beta"
	case ir.SlotTime:
		if col != nil && col.Type() == ir.DateType {
			return "2025-01-01", "2026-02-03", "2026-07-08"
		}
		return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
			time.Date(2026, 7, 8, 9, 10, 11, 0, time.UTC)
	}

	if m.isNullKey {
		return int64(0), int64(1), int64(2)
	}

	gt := m.goType
	for gt != nil && gt.Kind() == reflect.Pointer {
		gt = gt.Elem()
	}
	if gt == nil {
		return int64(0), int64(1), int64(2)
	}
	if gt == reflect.TypeFor[time.Time]() {
		return time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
			time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC),
			time.Date(2026, 7, 8, 9, 10, 11, 0, time.UTC)
	}
	if gt == reflect.TypeFor[RawJSON]() || gt == reflect.TypeFor[jsontext.Value]() {
		return []byte("{}"), []byte(`{"a":1}`), []byte(`{"b":2}`)
	}
	switch gt.Kind() {
	case reflect.Bool:
		return false, true, false
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return int64(0), int64(1), int64(2)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(0), int64(1), int64(2)
	case reflect.Float32, reflect.Float64:
		return float64(0), float64(1.5), float64(2.5)
	case reflect.String:
		return "", "alpha", "beta"
	case reflect.Slice:
		if gt.Elem().Kind() == reflect.Uint8 {
			return []byte{}, []byte("alpha"), []byte("beta")
		}
		return "{}", "{}", "{}"
	case reflect.Array:
		if gt.Len() == 16 && gt.Elem().Kind() == reflect.Uint8 {
			return "00000000-0000-0000-0000-000000000000",
				"11111111-1111-1111-1111-111111111111",
				"22222222-2222-2222-2222-222222222222"
		}
	case reflect.Struct:
		if strings.HasPrefix(gt.Name(), "Array[") {
			return "{}", "{}", "{}"
		}
	}
	return "", "alpha", "beta"
}

func checkRowFuncImpl(run func(any)) error {
	st := &ir.Stmt{Form: "SELECT", Proj: ir.Projection{Kind: ir.ProjFunc, Run: func(row any) any {
		run(row)
		return nil
	}}}
	plan, err := planProjection(st)
	if err != nil {
		return err
	}
	allowedDBs := ir.AllDatabases
	for _, col := range plan.cols {
		if err := checkPlannedNode(col, &allowedDBs); err != nil {
			return err
		}
	}
	if len(plan.cols) > 0 && allowedDBs == 0 {
		return &reason{"deform: row function mixes expressions from incompatible dialects", ErrUnsupportedByDialect}
	}
	colCount := len(plan.cols)
	if colCount == 0 {
		// Still run once in execution mode to catch branches gated on IsPlanning().
		ss := acquireScanState(plan, nil, 0)
		defer releaseScanState(ss)
		if err := ss.row.begin(nil); err == nil {
			run(&ss.row)
			if endErr := ss.row.end(); errors.Is(endErr, ErrInconsistentRowRead) {
				return endErr
			}
		}
		return nil
	}

	colMeta := make([]plannedMeta, colCount)
	for _, m := range plan.meta {
		if m.col >= 0 && m.col < colCount {
			colMeta[m.col] = m
		}
	}
	zeros := make([]any, colCount)
	altAs := make([]any, colCount)
	altBs := make([]any, colCount)
	for c := range colCount {
		zeros[c], altAs[c], altBs[c] = sampleTripletForMeta(colMeta[c], plan.cols[c])
	}

	var rows [][]any
	// Row 0: nullable columns -> nil, non-null columns -> zero sample.
	rowNullZero := make([]any, colCount)
	for c := range colCount {
		if plan.colNullableOk[c] {
			rowNullZero[c] = nil
		} else {
			rowNullZero[c] = zeros[c]
		}
	}
	rows = append(rows, rowNullZero, zeros, altAs, altBs)

	// Per-column toggle rows so single-column conditions (including bool true/false and nil/non-nil) are exercised.
	for c := range colCount {
		toggleA := make([]any, colCount)
		copy(toggleA, zeros)
		toggleA[c] = altAs[c]
		rows = append(rows, toggleA)

		if plan.colNullableOk[c] {
			toggleNil := make([]any, colCount)
			copy(toggleNil, altAs)
			toggleNil[c] = nil
			rows = append(rows, toggleNil)
		}
	}

	ss := acquireScanState(plan, nil, colCount)
	defer releaseScanState(ss)
	for _, vals := range rows {
		if err := ss.row.begin(vals); err != nil {
			if errors.Is(err, ErrInconsistentRowRead) {
				return err
			}
			continue
		}
		run(&ss.row)
		if endErr := ss.row.end(); errors.Is(endErr, ErrInconsistentRowRead) {
			return endErr
		}
	}
	return nil
}

// decodeJSONRowsSlot decodes a JSONRows array-of-arrays payload into the target []T valueSlot.
func decodeJSONRowsSlot(s cell, src any, n *ir.Node, d *ir.Dialect) error {
	var raw []byte
	switch v := src.(type) {
	case []byte:
		raw = v
	case string:
		raw = []byte(v)
	default:
		return fmt.Errorf("deform: cannot decode %T as JSONRows", src)
	}
	if n.X() == nil {
		return fmt.Errorf("deform: JSONRows missing inner query")
	}
	st, ok := n.X().Val().(*ir.Stmt)
	if !ok || st == nil {
		return fmt.Errorf("deform: JSONRows inner query is invalid")
	}
	subPlan, err := planProjection(st)
	if err != nil {
		return err
	}
	var outerRows [][]jsontext.Value
	if err := json.Unmarshal(raw, &outerRows); err != nil {
		return fmt.Errorf("deform: decode JSONRows payload: %w", err)
	}
	rvSlot := reflect.ValueOf(s).Elem().Field(0) // value []T inside *valueSlot[[]T]
	sliceVal := reflect.MakeSlice(rvSlot.Type(), 0, len(outerRows))
	ss := acquireScanState(subPlan, d, len(subPlan.cols))
	defer releaseScanState(ss)
	rowVals := make([]any, len(subPlan.cols))
	for _, tuple := range outerRows {
		if len(tuple) != len(subPlan.cols) {
			return fmt.Errorf("deform: JSONRows row has %d columns, expected %d", len(tuple), len(subPlan.cols))
		}
		for i, col := range subPlan.cols {
			val, err := decodeJSONCellValue(tuple[i], col, d)
			if err != nil {
				return err
			}
			rowVals[i] = val
		}
		if err := ss.row.begin(rowVals); err != nil {
			return err
		}
		elem := subPlan.run(&ss.row)
		if err := ss.row.end(); err != nil {
			return err
		}
		if elem == nil {
			sliceVal = reflect.Append(sliceVal, reflect.Zero(rvSlot.Type().Elem()))
		} else {
			sliceVal = reflect.Append(sliceVal, reflect.ValueOf(elem))
		}
	}
	rvSlot.Set(sliceVal)
	reflect.ValueOf(s).Elem().Field(1).SetBool(false) // null = false
	return nil
}

func decodeJSONCellValue(tok jsontext.Value, col *ir.Node, d *ir.Dialect) (any, error) {
	trimmed := bytes.TrimSpace(tok)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	// Preserve nested JSON payloads as raw JSON bytes.
	if col != nil && col.Kind() == ir.KindJSON {
		return bytes.Clone(trimmed), nil
	}
	var v any
	if err := json.Unmarshal(trimmed, &v); err != nil {
		return nil, err
	}
	// Binary / bytea decoding inside JSONRows (PG hex "\x...", MySQL base64).
	if col != nil && col.Kind() == ir.KindBytes {
		if s, ok := v.(string); ok {
			if d != nil && d.DB == ir.PostgreSQL && strings.HasPrefix(s, `\x`) {
				return hex.DecodeString(s[2:])
			}
			if b, err := base64.StdEncoding.DecodeString(s); err == nil {
				return b, nil
			}
		}
	}
	// MySQL JSON wall-clock timestamp decoding using d.Loc (OA-1).
	if col != nil && col.Kind() == ir.KindTime && d != nil && d.DB == ir.MySQL {
		if s, ok := v.(string); ok {
			if col.Type() == ir.DateType || nodeIsDateCol(col, d.DB) {
				if tm, err := time.Parse(time.DateOnly, s); err == nil {
					return tm, nil
				}
			}
			loc := d.Loc
			if loc == nil {
				loc = time.UTC
			}
			if tm, err := parseWallTime(s, loc); err == nil {
				return tm, nil
			}
		}
	}
	// Avoid float64 precision loss for large JSON numbers when decoding into integer or decimal targets.
	if trimmed[0] != '"' && (trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9')) {
		if col != nil && (col.Type() != nil && col.Type().Go != nil) {
			k := col.Type().Go.Kind()
			if k >= reflect.Int && k <= reflect.Uint64 {
				return string(trimmed), nil
			}
		}
		if col != nil && nodeIsDecimal(col) {
			return string(trimmed), nil
		}
	}
	return v, nil
}

// decodeInto stores src, which is not nil, in the value dst points to, in the order of chapter 5.1.6. A document goes
// to the JSON decoder. A type with Scan and no Decode in its record gets src as the driver gave it. For the rest bring
// src into one form, then Decode of the type record or the built-in conversions. It has no type parameter, so it is
// compiled once. Written out here are only the types that a driver value already fits; a value that happens to be a T
// must not skip the steps before.
func decodeInto(dst, src any, n *ir.Node) error {
	dstVal := reflect.ValueOf(dst)
	dstType := dstVal.Type().Elem()
	rec := ir.TypeOf(dstType)
	if n != nil && n.Type() == ir.DateType {
		rec = ir.DateType
	}
	if (n == nil || n.Kind() != ir.KindJSON) && (rec == nil || rec.Decode == nil) {
		switch d := dst.(type) {
		case *int64:
			if v, ok := src.(int64); ok {
				*d = v
				return nil
			}
		case *float64:
			if v, ok := src.(float64); ok {
				*d = v
				return nil
			}
		case *bool:
			if v, ok := src.(bool); ok {
				*d = v
				return nil
			}
		case *string:
			if v, ok := src.(string); ok {
				*d = v
				return nil
			}
		case *any: // a term of Cursor
			v, err := decodeCursorValue(src, n)
			if err != nil {
				return err
			}
			*d = v
			return nil
		}
	}

	// Step 1: JSON documents.
	if n != nil && n.Kind() == ir.KindJSON {
		var raw []byte
		switch v := src.(type) {
		case []byte:
			raw = v
		case string:
			raw = []byte(v)
		default:
			return fmt.Errorf("deform: cannot decode %T as JSON into %s", src, dstType)
		}
		if rj, ok := dst.(*RawJSON); ok {
			*rj = append(RawJSON(nil), raw...)
			return nil
		}
		return json.Unmarshal(raw, dst)
	}

	// Step 2: custom sql.Scanner when the TypeRecord has no Decode.
	if rec == nil || rec.Decode == nil {
		if sc, ok := dst.(sql.Scanner); ok {
			return sc.Scan(src)
		}
	}

	// Step 3: TypeRecord.Decode (including DateType and RegisterType codecs).
	if rec != nil && rec.Decode != nil {
		norm := src
		if b, ok := src.([]byte); ok && dstType != reflect.TypeFor[[]byte]() {
			norm = string(b)
		}
		v, err := rec.Decode(norm)
		if err != nil {
			return err
		}
		if v == nil {
			dstVal.Elem().SetZero()
			return nil
		}
		rv := reflect.ValueOf(v)
		if rv.Type().AssignableTo(dstType) {
			dstVal.Elem().Set(rv)
			return nil
		}
		if rv.Type().ConvertibleTo(dstType) {
			dstVal.Elem().Set(rv.Convert(dstType))
			return nil
		}
		return fmt.Errorf("deform: codec decoded %T, which is not assignable to %s", v, dstType)
	}

	// Step 4: built-in conversions.
	return decodeBuiltin(dstVal.Elem(), dstType, src)
}

// decodeCursorValue normalizes a driver value for Keyset.Cursor JSON serialization.
// Drivers such as go-sql-driver/mysql return VARCHAR/TEXT/DECIMAL/DATE values as []byte,
// which json.Marshal would base64-encode unless converted to text (while true binary
// KindBytes columns must stay []byte for lossless base64 round-tripping).
func decodeCursorValue(src any, n *ir.Node) (any, error) {
	if n != nil && n.Kind() == ir.KindBytes {
		switch v := src.(type) {
		case []byte:
			return bytes.Clone(v), nil
		case string:
			return []byte(v), nil
		default:
			return src, nil
		}
	}
	if n != nil && n.Kind() == ir.KindBool {
		return parseDriverBool(src)
	}
	if nodeIsInt(n) {
		if i, ok := src.(int64); ok {
			return i, nil
		}
		if b, ok := src.([]byte); ok {
			s := string(b)
			if i, err := strconv.ParseInt(s, 10, 64); err == nil {
				return i, nil
			}
			if u, err := strconv.ParseUint(s, 10, 64); err == nil {
				return u, nil
			}
			return s, nil
		}
	}
	if nodeIsFloat(n) {
		if f, ok := src.(float64); ok {
			return f, nil
		}
		if b, ok := src.([]byte); ok {
			s := string(b)
			if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
				return f, nil
			}
			return s, nil
		}
	}
	if b, ok := src.([]byte); ok {
		return string(b), nil
	}
	return src, nil
}

func decodeBuiltin(elem reflect.Value, dstType reflect.Type, src any) error {
	if dstType == reflect.TypeFor[any]() {
		elem.Set(reflect.ValueOf(src))
		return nil
	}
	if dstType == reflect.TypeFor[[]byte]() {
		switch v := src.(type) {
		case []byte:
			elem.SetBytes(bytes.Clone(v))
			return nil
		case string:
			elem.SetBytes([]byte(v))
			return nil
		}
		return fmt.Errorf("deform: cannot decode %T into []byte", src)
	}
	if dstType == reflect.TypeFor[time.Time]() {
		tm, err := parseDriverTime(src, time.UTC)
		if err != nil {
			return err
		}
		elem.Set(reflect.ValueOf(tm))
		return nil
	}
	switch dstType.Kind() {
	case reflect.String:
		switch v := src.(type) {
		case string:
			elem.SetString(v)
			return nil
		case []byte:
			elem.SetString(string(v))
			return nil
		case int64:
			elem.SetString(strconv.FormatInt(v, 10))
			return nil
		case float64:
			elem.SetString(strconv.FormatFloat(v, 'g', -1, 64))
			return nil
		case bool:
			elem.SetString(strconv.FormatBool(v))
			return nil
		case time.Time:
			elem.SetString(v.Format(time.RFC3339Nano))
			return nil
		}
	case reflect.Bool:
		b, err := parseDriverBool(src)
		if err != nil {
			return err
		}
		elem.SetBool(b)
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := parseDriverInt(src)
		if err != nil {
			return err
		}
		if elem.OverflowInt(i) {
			return fmt.Errorf("deform: value %d overflows %s", i, dstType)
		}
		elem.SetInt(i)
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u, err := parseDriverUint(src)
		if err != nil {
			return err
		}
		if elem.OverflowUint(u) {
			return fmt.Errorf("deform: value %d overflows %s", u, dstType)
		}
		elem.SetUint(u)
		return nil
	case reflect.Float32, reflect.Float64:
		f, err := parseDriverFloat(src)
		if err != nil {
			return err
		}
		if dstType.Kind() == reflect.Float32 && !math.IsNaN(f) && !math.IsInf(f, 0) && elem.OverflowFloat(f) {
			return fmt.Errorf("deform: value %g overflows %s", f, dstType)
		}
		elem.SetFloat(f)
		return nil
	case reflect.Slice:
		// Slice fallback (e.g. JSON arrays from MySQL/SQLite)
		switch v := src.(type) {
		case []byte:
			return json.Unmarshal(v, elem.Addr().Interface())
		case string:
			return json.Unmarshal([]byte(v), elem.Addr().Interface())
		}
	}
	rv := reflect.ValueOf(src)
	if rv.Type().AssignableTo(dstType) {
		elem.Set(rv)
		return nil
	}
	return fmt.Errorf("deform: cannot decode %T into %s", src, dstType)
}

func parseDriverBool(src any) (bool, error) {
	switch v := src.(type) {
	case bool:
		return v, nil
	case int64:
		if v == 0 {
			return false, nil
		}
		if v == 1 {
			return true, nil
		}
	case uint64:
		if v == 0 {
			return false, nil
		}
		if v == 1 {
			return true, nil
		}
	case string:
		return parseBoolStr(v)
	case []byte:
		return parseBoolStr(string(v))
	}
	return false, fmt.Errorf("deform: cannot decode %T (%v) as bool", src, src)
}

func parseBoolStr(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "t", "true", "1", "yes", "on":
		return true, nil
	case "f", "false", "0", "no", "off":
		return false, nil
	}
	return false, fmt.Errorf("deform: cannot parse %q as bool", s)
}

func parseDriverInt(src any) (int64, error) {
	switch v := src.(type) {
	case int64:
		return v, nil
	case int32:
		return int64(v), nil
	case int16:
		return int64(v), nil
	case int8:
		return int64(v), nil
	case int:
		return int64(v), nil
	case uint64:
		if v > math.MaxInt64 {
			return 0, fmt.Errorf("deform: uint64 %d overflows int64", v)
		}
		return int64(v), nil
	case uint32:
		return int64(v), nil
	case uint16:
		return int64(v), nil
	case uint8:
		return int64(v), nil
	case uint:
		if uint64(v) > math.MaxInt64 {
			return 0, fmt.Errorf("deform: uint %d overflows int64", v)
		}
		return int64(v), nil
	case float64:
		if math.Trunc(v) != v || math.IsNaN(v) || math.IsInf(v, 0) || v < math.MinInt64 || v >= 9223372036854775808.0 {
			return 0, fmt.Errorf("deform: float64 %g cannot convert cleanly to int64", v)
		}
		return int64(v), nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	case []byte:
		return strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
	}
	return 0, fmt.Errorf("deform: cannot decode %T as integer", src)
}

func parseDriverUint(src any) (uint64, error) {
	switch v := src.(type) {
	case uint64:
		return v, nil
	case uint32:
		return uint64(v), nil
	case uint16:
		return uint64(v), nil
	case uint8:
		return uint64(v), nil
	case uint:
		return uint64(v), nil
	case int64:
		if v < 0 {
			return 0, fmt.Errorf("deform: negative value %d cannot convert to unsigned integer", v)
		}
		return uint64(v), nil
	case int:
		if v < 0 {
			return 0, fmt.Errorf("deform: negative value %d cannot convert to unsigned integer", v)
		}
		return uint64(v), nil
	case float64:
		if v < 0 || math.Trunc(v) != v || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("deform: float64 %g cannot convert cleanly to uint64", v)
		}
		return uint64(v), nil
	case string:
		return strconv.ParseUint(strings.TrimSpace(v), 10, 64)
	case []byte:
		return strconv.ParseUint(strings.TrimSpace(string(v)), 10, 64)
	}
	return 0, fmt.Errorf("deform: cannot decode %T as unsigned integer", src)
}

func parseDriverFloat(src any) (float64, error) {
	switch v := src.(type) {
	case float64:
		return v, nil
	case float32:
		return float64(v), nil
	case int64:
		return float64(v), nil
	case int32:
		return float64(v), nil
	case int:
		return float64(v), nil
	case uint64:
		return float64(v), nil
	case string:
		return strconv.ParseFloat(strings.TrimSpace(v), 64)
	case []byte:
		return strconv.ParseFloat(strings.TrimSpace(string(v)), 64)
	}
	return 0, fmt.Errorf("deform: cannot decode %T as float", src)
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999-0700",
	"2006-01-02 15:04:05.999999999-07",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	time.DateOnly,
}

func parseDriverTime(src any, loc *time.Location) (time.Time, error) {
	if loc == nil {
		loc = time.UTC
	}
	switch v := src.(type) {
	case time.Time:
		return v, nil
	case string:
		return parseWallTime(v, loc)
	case []byte:
		return parseWallTime(string(v), loc)
	}
	return time.Time{}, fmt.Errorf("deform: cannot decode %T as time.Time", src)
}

func parseWallTime(s string, loc *time.Location) (time.Time, error) {
	s = strings.TrimSpace(s)
	for _, layout := range timeLayouts {
		if strings.ContainsAny(layout, "Z") || strings.Contains(layout, "-07") {
			if tm, err := time.Parse(layout, s); err == nil {
				return tm, nil
			}
		} else {
			if tm, err := time.ParseInLocation(layout, s, loc); err == nil {
				return tm, nil
			}
		}
	}
	return time.Time{}, fmt.Errorf("deform: cannot parse %q as time.Time", s)
}

// sameRead reports whether the row function reads what was planned. An expression built inside the row function is a new
// node on every row, so equal nodes count as well. The library of today also compares the rendered text, which
// a query built inside needs; there is no renderer here, so such a query does not match.
func sameRead(a, b *ir.Node) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Op() != b.Op() || a.Kind() != b.Kind() || a.Null() != b.Null() || a.Name() != b.Name() || a.Type() != b.Type() {
		return false
	}
	if a.Rel() != b.Rel() && (a.Rel() == nil || b.Rel() == nil || !a.Rel().Same(b.Rel())) {
		return false
	}
	if a.Op() == ir.OpSubquery {
		sa, oka := a.Val().(*ir.Stmt)
		sb, okb := b.Val().(*ir.Stmt)
		if !oka || !okb || !sameStmt(sa, sb) {
			return false
		}
	} else if !reflect.DeepEqual(a.Val(), b.Val()) {
		return false
	}
	argc := a.NumArgs()
	if argc != b.NumArgs() {
		return false
	}
	for i := range argc {
		if !sameRead(a.ArgAt(i), b.ArgAt(i)) {
			return false
		}
	}
	return true
}

func sameStmt(a, b *ir.Stmt) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Form != b.Form || (a.Err == nil) != (b.Err == nil) ||
		a.Proj.Kind != b.Proj.Kind || len(a.Clauses) != len(b.Clauses) {
		return false
	}
	switch a.Proj.Kind {
	case ir.ProjShape:
		if len(a.Proj.Outs) != len(b.Proj.Outs) {
			return false
		}
		for i := range a.Proj.Outs {
			if a.Proj.Outs[i].Name != b.Proj.Outs[i].Name || !sameRead(a.Proj.Outs[i].Node, b.Proj.Outs[i].Node) {
				return false
			}
		}
	case ir.ProjFunc:
		pa, errA := planProjection(a)
		pb, errB := planProjection(b)
		if errA != nil || errB != nil || len(pa.cols) != len(pb.cols) {
			return false
		}
		for i := range pa.cols {
			if !sameRead(pa.cols[i], pb.cols[i]) {
				return false
			}
		}
	case ir.ProjAssign:
		if !sameAssigns(a.Proj.Sets, b.Proj.Sets) {
			return false
		}
	}
	for i := range a.Clauses {
		if !sameClause(a.Clauses[i], b.Clauses[i]) {
			return false
		}
	}
	if (a.Attr == nil) != (b.Attr == nil) {
		return false
	}
	if a.Attr != nil {
		if a.Attr.Name != b.Attr.Name || a.Attr.Comment != b.Attr.Comment || a.Attr.Place != b.Attr.Place ||
			a.Attr.AllowGlobal != b.Attr.AllowGlobal || a.Attr.AllowEmptySet != b.Attr.AllowEmptySet ||
			len(a.Attr.AllowUnscoped) != len(b.Attr.AllowUnscoped) {
			return false
		}
		for i := range a.Attr.AllowUnscoped {
			ra, rb := a.Attr.AllowUnscoped[i], b.Attr.AllowUnscoped[i]
			if ra != rb && (ra == nil || rb == nil || !ra.Same(rb)) {
				return false
			}
		}
	}
	return true
}

func sameClause(a, b ir.Clause) bool {
	if a.Phrase != b.Phrase || a.DBs != b.DBs || a.Since != b.Since || a.ForColumn != b.ForColumn ||
		len(a.Nodes) != len(b.Nodes) || len(a.Rels) != len(b.Rels) || len(a.Sets) != len(b.Sets) ||
		len(a.Objs) != len(b.Objs) || len(a.Stmts) != len(b.Stmts) {
		return false
	}
	for i := range a.Nodes {
		if !sameRead(a.Nodes[i], b.Nodes[i]) {
			return false
		}
	}
	for i := range a.Rels {
		if a.Rels[i] != b.Rels[i] && (a.Rels[i] == nil || b.Rels[i] == nil || !a.Rels[i].Same(b.Rels[i])) {
			return false
		}
	}
	if !sameAssigns(a.Sets, b.Sets) {
		return false
	}
	for i := range a.Objs {
		if !sameObject(a.Objs[i], b.Objs[i]) {
			return false
		}
	}
	for i := range a.Stmts {
		if !sameStmt(a.Stmts[i], b.Stmts[i]) {
			return false
		}
	}
	return true
}

func sameAssigns(a, b []ir.Assign) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].How != b[i].How || a[i].Maybe != b[i].Maybe ||
			!sameRead(a[i].Col, b[i].Col) || !sameRead(a[i].Src, b[i].Src) {
			return false
		}
	}
	return true
}

func sameObject(a, b *ir.Object) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil || a.Kind != b.Kind || a.Name != b.Name || a.Gone != b.Gone {
		return false
	}
	if a.Owner != b.Owner && (a.Owner == nil || b.Owner == nil || !a.Owner.Same(b.Owner)) {
		return false
	}
	return true
}

// nodeText names n in an error: a column as "table"."column". The renderer writes other expressions as SQL.
func nodeText(n *ir.Node) string {
	for n != nil && n.Op() == ir.OpReadAs { // NotNull and ReadAs write nothing
		n = n.X()
	}
	if n == nil || n.Op() != ir.OpColumn {
		return "an expression"
	}
	name := strconv.Quote(n.Name())
	switch {
	case n.Rel() == nil:
		return name
	case n.Rel().Alias != "":
		return strconv.Quote(n.Rel().Alias) + "." + name
	}
	return strconv.Quote(n.Rel().ID.Name) + "." + name
}
