package deform

import (
	"errors"
	"testing"

	"github.com/ecospec/go-deform/internal/ir"
)

type ownUsers struct {
	Meta  `table:"users"`
	ID    Col[int64] `db:"id"`
	Total Col[int64] `db:"total"`
}

var testOwnUsers = NewTable(ownUsers{})

type ownOrdersRequireForeign struct {
	Meta  `table:"orders"`
	ID    Col[int64] `db:"id"`
	Total Col[int64] `db:"total"`
}

func (t ownOrdersRequireForeign) DefineTable(d *TableDef) {
	d.Require(testOwnUsers.ID)
}

type ownOrdersDefaultForeign struct {
	Meta  `table:"orders"`
	ID    Col[int64] `db:"id"`
	Total Col[int64] `db:"total"`
}

func (t ownOrdersDefaultForeign) DefineTable(d *TableDef) {
	d.DefaultExpr(t.Total, testOwnUsers.Total)
}

type ownOrdersDefaultNestedForeign struct {
	Meta  `table:"orders"`
	ID    Col[int64] `db:"id"`
	Total Col[int64] `db:"total"`
}

func (t ownOrdersDefaultNestedForeign) DefineTable(d *TableDef) {
	d.DefaultExpr(t.Total, testOwnUsers.Total.Add(1))
}

type ownOrdersFKForeignKeyCol struct {
	Meta   `table:"orders"`
	ID     Col[int64] `db:"id"`
	UserID Col[int64] `db:"user_id"`
	UserFK ForeignKey `name:"fk_orders_user"`
}

func (t ownOrdersFKForeignKeyCol) DefineTable(d *TableDef) {
	// Bug reproducer ([P3-03]): passing parent column as local FK key instead of .References(...)
	d.ForeignKey(t.UserFK, t.UserID, testOwnUsers.ID)
}

type ownOrdersIndexForeign struct {
	Meta    `table:"orders"`
	ID      Col[int64] `db:"id"`
	UserIdx Index      `name:"idx_orders_user"`
}

func (t ownOrdersIndexForeign) DefineTable(d *TableDef) {
	d.Index(t.UserIdx, testOwnUsers.ID)
}

type ownOrdersCheckForeign struct {
	Meta `table:"orders"`
	ID   Col[int64] `db:"id"`
	Chk  Check      `name:"chk_orders_total"`
}

func (t ownOrdersCheckForeign) DefineTable(d *TableDef) {
	d.Check(t.Chk, testOwnUsers.Total.Gt(0))
}

type ownOrdersValid struct {
	Meta  `table:"orders"`
	ID    Col[int64] `db:"id"`
	Total Col[int64] `db:"total"`
}

func (t ownOrdersValid) DefineTable(d *TableDef) {
	d.Require(t.ID)
	d.DefaultExpr(t.Total, t.ID.Add(1))
}

func TestDefineTableColumnOwnership(t *testing.T) {
	cases := []struct {
		name string
		fn   func()
	}{
		{"require same-name foreign column", func() { NewTable(ownOrdersRequireForeign{}) }},
		{"default expr foreign column", func() { NewTable(ownOrdersDefaultForeign{}) }},
		{"default expr nested foreign column", func() { NewTable(ownOrdersDefaultNestedForeign{}) }},
		{"foreign key local column from another table", func() { NewTable(ownOrdersFKForeignKeyCol{}) }},
		{"index key from another table", func() { NewTable(ownOrdersIndexForeign{}) }},
		{"check condition from another table", func() { NewTable(ownOrdersCheckForeign{}) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				r := recover()
				err, ok := r.(error)
				if !ok || !errors.Is(err, ErrForeignColumn) {
					t.Fatalf("expected ErrForeignColumn panic, got %T: %v", r, r)
				}
			}()
			tc.fn()
		})
	}
	t.Run("valid own columns", func(t *testing.T) {
		tbl := NewTable(ownOrdersValid{})
		req := ir.OpenRel(tbl.IRRel()).Table().Required
		if len(req) != 1 || req[0].Name != "id" || req[0].Rel == nil || !req[0].Rel.Same(ir.OpenRel(tbl.IRRel())) {
			t.Fatalf("unexpected Required: %+v", req)
		}
	})
}
