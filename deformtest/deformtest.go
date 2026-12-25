// Package deformtest helps to test code that uses deform.
package deformtest

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ir"
)

// Tx begins a transaction that is rolled back when the test ends. WithinTx and BeginTx in the tested
// code become savepoints of it.
func Tx(t testing.TB, db *deform.Client) context.Context {
	t.Helper()
	if ir.BeginTestTxFn == nil {
		t.Fatal("deformtest.Tx: deform runtime hook is not initialized")
	}
	txCtx, rollback, err := ir.BeginTestTxFn(t.Context(), db, t.Logf)
	if err != nil {
		t.Fatalf("deformtest.Tx: begin transaction: %v", err)
	}
	t.Cleanup(func() {
		_ = rollback()
	})
	return txCtx.(context.Context)
}

// CheckModels runs the definition of every relation again and reports what NewTable cannot see, such
// as a method named DefineTables.
func CheckModels(t testing.TB, rels ...deform.Source) {
	t.Helper()
	for _, r := range rels {
		rt := reflect.TypeOf(r)
		if rt == nil {
			t.Errorf("deformtest.CheckModels: nil relation")
			continue
		}
		// Check for common misspelled DefineTable / DefineView / DefineGroup methods or pointer receivers.
		for _, cand := range []reflect.Type{rt, reflect.PointerTo(rt)} {
			for i := range cand.NumMethod() {
				name := cand.Method(i).Name
				lower := strings.ToLower(name)
				if name != "DefineTable" && name != "DefineView" && name != "DefineGroup" {
					if strings.HasPrefix(lower, "definetab") || strings.HasPrefix(lower, "definevie") || strings.HasPrefix(lower, "definegro") {
						t.Errorf("deformtest.CheckModels: %s declares suspicious method %s; did you mean DefineTable / DefineView / DefineGroup?", rt.Name(), name)
					}
				}
			}
		}
		if rt.Kind() == reflect.Struct {
			ptrType := reflect.PointerTo(rt)
			if m, ok := ptrType.MethodByName("DefineTable"); ok {
				if _, onVal := rt.MethodByName("DefineTable"); !onVal && m.Name == "DefineTable" {
					t.Errorf("deformtest.CheckModels: %s.DefineTable has pointer receiver; use a value receiver", rt.Name())
				}
			}
		}
		if ir.CheckModelFn != nil {
			if err := ir.CheckModelFn(ir.OpenRel(r.IRRel())); err != nil {
				t.Errorf("deformtest.CheckModels: %s: %v", rt.Name(), err)
			}
		}
	}
	if len(rels) == 0 {
		return
	}
	dialects := []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()}
	var firstErr error
	for _, d := range dialects {
		b := deform.NewBuilder(d)
		_, err := b.CreateAll(rels...).Statements()
		if err == nil {
			return
		}
		if firstErr == nil {
			firstErr = err
		}
		if !errors.Is(err, deform.ErrUnsupportedByDialect) {
			break
		}
	}
	if firstErr != nil {
		t.Errorf("deformtest.CheckModels: CreateAll: %v", firstErr)
	}
}

// CheckRowFunc runs a row function with sample values and reports reads that differ between runs.
func CheckRowFunc[T any](t testing.TB, fn func(*deform.Row) T) {
	t.Helper()
	if fn == nil {
		t.Fatal("deformtest.CheckRowFunc: nil row function")
	}
	if ir.CheckRowFuncFn == nil {
		t.Fatal("deformtest.CheckRowFunc: deform runtime hook is not initialized")
	}
	if err := ir.CheckRowFuncFn(func(r any) { _ = fn(r.(*deform.Row)) }); err != nil {
		t.Fatalf("deformtest.CheckRowFunc: %v", err)
	}
}
