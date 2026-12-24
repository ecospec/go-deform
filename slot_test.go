package deform

import (
	"errors"
	"strings"
	"testing"
)

type slotItems struct {
	Meta  `table:"items"`
	ID    Col[int64]     `db:"id,pk"`
	Total Col[int64]     `db:"total"`
	Tip   NullCol[int64] `db:"tip"`
	Name  Col[string]    `db:"name"`
}

var (
	items = NewTable(slotItems{})
	owner = Alias(items, "o")
)

// rows plans fn once and then runs it for every row, the way a query does. It gives the result of the last row and
// the first error.
func rows[T any](t *testing.T, fn func(*Row) T, rows ...[]any) (v T, err error) {
	t.Helper()
	r := &Row{planning: true}
	fn(r)
	if r.err != nil {
		t.Fatal("planning:", r.err)
	}
	r.planning = false
	for _, row := range rows {
		if len(row) != len(r.cols) {
			t.Fatalf("the plan has %d columns, the test gives %d", len(r.cols), len(row))
		}
		if err := r.begin(row); err != nil {
			return v, err
		}
		v = fn(r)
		if err := r.end(); err != nil {
			return v, err
		}
	}
	return v, nil
}

func wantErr(t *testing.T, err, is error, text string) {
	t.Helper()
	if !errors.Is(err, is) || !strings.Contains(err.Error(), text) {
		t.Errorf("err = %v, want %v with %q", err, is, text)
	}
}

// A row function that takes another branch on a later row must not get the value of another column.
func TestRowReadsAnotherColumn(t *testing.T) {
	_, err := rows(t, func(r *Row) int64 {
		if r.IsPlanning() {
			return r.Get(items.Total)
		}
		return r.Get(items.ID)
	}, []any{int64(999)})
	wantErr(t, err, ErrInconsistentRowRead, `read 1 is "items"."id", planned "items"."total"`)

	_, err = rows(t, func(r *Row) int64 {
		if r.IsPlanning() {
			r.Get(items.ID)
		}
		return r.Get(items.Total)
	}, []any{int64(111), int64(222)})
	wantErr(t, err, ErrInconsistentRowRead, `read 1 is "items"."total", planned "items"."id"`)

	// The same column of another reference of the table.
	_, err = rows(t, func(r *Row) int64 {
		if r.IsPlanning() {
			return r.Get(items.ID)
		}
		return r.Get(owner.ID)
	}, []any{int64(1)})
	wantErr(t, err, ErrInconsistentRowRead, `read 1 is "o"."id", planned "items"."id"`)
}

func TestRowCountsReads(t *testing.T) {
	fewer := func(r *Row) int64 {
		v := r.Get(items.ID)
		if r.IsPlanning() || v == 1 {
			r.Get(items.Total)
		}
		return v
	}
	_, err := rows(t, fewer, []any{int64(1), int64(10)}, []any{int64(2), int64(20)})
	wantErr(t, err, ErrInconsistentRowRead, "1 reads, planned 2")

	more := func(r *Row) int64 {
		v := r.Get(items.ID)
		if v == 2 {
			r.Get(items.Total)
		}
		return v
	}
	_, err = rows(t, more, []any{int64(1)}, []any{int64(2)})
	wantErr(t, err, ErrInconsistentRowRead, `read 2 is "items"."total", planned nothing`)

	// An error of the row function goes before the reads it left out.
	own := errors.New("own")
	_, err = rows(t, func(r *Row) int64 {
		if !r.IsPlanning() {
			r.SetErr(own)
			return 0
		}
		return r.Get(items.ID)
	}, []any{int64(1)})
	if err != own {
		t.Errorf("err = %v, want the error of the row function", err)
	}
}

// Expressions built inside the row function are new nodes on every row.
func TestRowRebuildsExpressions(t *testing.T) {
	v, err := rows(t, func(r *Row) int64 { return r.Get(items.ID.Add(1).NotNull()) }, []any{int64(8)}, []any{int64(9)})
	if v != 9 || err != nil {
		t.Errorf("got %d, %v", v, err)
	}
	_, err = rows(t, func(r *Row) int64 {
		if r.IsPlanning() {
			return r.Get(items.ID.Add(1).NotNull())
		}
		return r.Get(items.ID.Add(2).NotNull())
	}, []any{int64(8)})
	wantErr(t, err, ErrInconsistentRowRead, "read 1")
}

type loose struct{ set, null bool }

func (l *loose) Scan(src any) error { l.set, l.null = true, src == nil; return nil }

func TestRowNull(t *testing.T) {
	_, err := rows(t, func(r *Row) int64 { return r.Get(items.Total) }, []any{nil})
	wantErr(t, err, ErrMayBeNull, `result column 1, "items"."total", is NULL although its type says it never is (Get)`)

	_, err = rows(t, func(r *Row) int64 { r.Get(items.ID); return r.Get(items.Tip.NotNull()) }, []any{int64(1), nil})
	wantErr(t, err, ErrMayBeNull, `result column 2, "items"."tip", is NULL although NotNull() promised a value (Get); use GetPtr, or drop NotNull()`)

	p, err := rows(t, func(r *Row) *int64 { return r.Get(items.Tip) }, []any{int64(5)}, []any{nil})
	if p != nil || err != nil {
		t.Errorf("Get of a nullable column = %v, %v", p, err)
	}
	p, err = rows(t, func(r *Row) *int64 { return r.GetPtr(items.Total) }, []any{nil})
	if p != nil || err != nil {
		t.Errorf("GetPtr = %v, %v", p, err)
	}
	n, err := rows(t, func(r *Row) bool { return r.GetNull(items.Total).Valid }, []any{nil})
	if n || err != nil {
		t.Errorf("GetNull = %v, %v", n, err)
	}

	// A NULL does not reach the function of GetMap.
	_, err = rows(t, func(r *Row) int64 {
		return r.GetMap(items.Total, func(int64) (int64, error) { t.Error("called for a NULL"); return 0, nil })
	}, []any{nil})
	wantErr(t, err, ErrMayBeNull, "is NULL")

	// Types that take NULL themselves, as with database/sql.
	l, err := rows(t, func(r *Row) loose { return r.Get(ScalarExpr[loose]{items.ID.n}) }, []any{nil})
	if !l.null || err != nil {
		t.Errorf("a type with Scan got %v, %v", l, err)
	}
	b, err := rows(t, func(r *Row) []byte { return r.Get(ScalarExpr[[]byte]{items.ID.n}) }, []any{nil})
	if b != nil || err != nil {
		t.Errorf("[]byte got %v, %v", b, err)
	}
}

// The key of Nullable and the terms of Cursor are reads like any other: they do not move the reads after them.
func TestRowNullable(t *testing.T) {
	type side struct{ total int64 }
	type row struct {
		id   int64
		side *side
		name string
	}
	fn := func(r *Row) row {
		return row{r.Get(items.ID),
			r.Nullable(owner.ID, func(r *Row) side { return side{r.Get(owner.Total)} }),
			r.Get(items.Name)}
	}
	v, err := rows(t, fn, []any{int64(1), nil, nil, "a"}, []any{int64(2), int64(7), int64(70), "b"})
	if err != nil || v.id != 2 || v.side == nil || v.side.total != 70 || v.name != "b" {
		t.Errorf("a row with the side: %+v, %v", v, err)
	}
	v, err = rows(t, fn, []any{int64(2), int64(7), int64(70), "b"}, []any{int64(1), nil, nil, "a"})
	if err != nil || v.id != 1 || v.side != nil || v.name != "a" {
		t.Errorf("a row without the side: %+v, %v", v, err)
	}
}

func TestRowCursor(t *testing.T) {
	page := NewKeyset(items.Total.Desc(), items.ID.Asc())
	type row struct {
		id     int64
		cursor string
		name   string
	}
	fn := func(r *Row) row { return row{r.Get(items.ID), page.Cursor(r), r.Get(items.Name)} }
	// id is selected once: the columns are id, total, name.
	v, err := rows(t, fn, []any{int64(7), int64(30), "x"})
	if err != nil || v.id != 7 || v.name != "x" || v.cursor != "WzMwLDdd" { // [30,7]
		t.Errorf("got %+v, %v", v, err)
	}
}

func TestRowGetDoesNotAllocate(t *testing.T) {
	r := &Row{planning: true}
	fn := func(r *Row) int64 { return r.Get(items.ID) + r.Get(items.Total) }
	fn(r)
	r.planning = false
	if n := testing.AllocsPerRun(100, func() {
		r.next = 0
		fn(r)
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
