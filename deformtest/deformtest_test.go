package deformtest_test

import (
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/deformtest"
	"github.com/ecospec/go-deform/lite"
)

type sampleRole string

const (
	roleReader sampleRole = "reader"
	roleAdmin  sampleRole = "admin"
)

func (sampleRole) SQLType() deform.SQLType {
	return deform.Enum("sample_role", roleReader, roleAdmin)
}

type sampleUsersTable struct {
	deform.Meta `table:"sample_users"`
	ID          deform.Col[int64]              `db:"id,pk,auto"`
	Email       deform.Col[string]             `db:"email,mysql:varchar(255)"`
	Active      deform.Col[bool]               `db:"active"`
	Role        deform.Col[sampleRole]         `db:"role"`
	Note        deform.NullCol[string]         `db:"note,mysql:varchar(255)"`
	Avatar      deform.NullCol[[]byte]         `db:"avatar,mysql:blob"`
	Payload     deform.NullCol[deform.RawJSON] `db:"payload"`
	CreatedAt   deform.Col[time.Time]          `db:"created_at"`
}

var sampleUsers = deform.NewTable(sampleUsersTable{})

type sampleUserRow struct {
	ID        int64
	Email     string
	Active    bool
	Role      sampleRole
	Note      *string
	Avatar    *[]byte
	Payload   *deform.RawJSON
	CreatedAt time.Time
}

func readSampleUser(r *deform.Row) sampleUserRow {
	return sampleUserRow{
		ID:        r.Get(sampleUsers.ID),
		Email:     r.Get(sampleUsers.Email),
		Active:    r.Get(sampleUsers.Active),
		Role:      r.Get(sampleUsers.Role),
		Note:      r.Get(sampleUsers.Note),
		Avatar:    r.Get(sampleUsers.Avatar),
		Payload:   r.Get(sampleUsers.Payload),
		CreatedAt: r.Get(sampleUsers.CreatedAt),
	}
}

type fakeTB struct {
	testing.TB
	failed bool
	msg    string
}

func (f *fakeTB) Helper() {}
func (f *fakeTB) Fatalf(format string, args ...any) {
	f.failed = true
	panic("fatalf")
}
func (f *fakeTB) Fatal(args ...any) {
	f.failed = true
	panic("fatal")
}

func expectCheckRowFuncFail[T any](t *testing.T, name string, fn func(*deform.Row) T) {
	t.Helper()
	ft := &fakeTB{TB: t}
	func() {
		defer func() { _ = recover() }()
		deformtest.CheckRowFunc(ft, fn)
	}()
	if !ft.failed {
		t.Fatalf("%s: expected CheckRowFunc to fail on inconsistent row reads", name)
	}
}

func TestCheckModelsAndCheckRowFunc(t *testing.T) {
	deformtest.CheckModels(t, sampleUsers)
	deformtest.CheckRowFunc(t, readSampleUser)

	// SQLite-specific expression (lite.RowID) must not fail due to hardcoded PostgreSQL dialect.
	deformtest.CheckRowFunc(t, func(r *deform.Row) int64 {
		return r.Get(lite.RowID(sampleUsers))
	})

	// Row.Nullable is a legal nested conditional group.
	deformtest.CheckRowFunc(t, func(r *deform.Row) *string {
		return r.Nullable(sampleUsers.ID, func(inner *deform.Row) string {
			return inner.Get(sampleUsers.Email)
		})
	})

	// Conditional read on boolean column must be caught.
	expectCheckRowFuncFail(t, "branch on bool", func(r *deform.Row) string {
		if r.Get(sampleUsers.Active) {
			return r.Get(sampleUsers.Email)
		}
		return ""
	})

	// Conditional read on nullable pointer column must be caught.
	expectCheckRowFuncFail(t, "branch on nullable pointer", func(r *deform.Row) string {
		if note := r.Get(sampleUsers.Note); note != nil {
			return r.Get(sampleUsers.Email)
		}
		return ""
	})

	// Conditional read on string value must be caught.
	expectCheckRowFuncFail(t, "branch on string", func(r *deform.Row) int64 {
		email := r.Get(sampleUsers.Email)
		if email != "" {
			return r.Get(sampleUsers.ID)
		}
		return 0
	})
}
