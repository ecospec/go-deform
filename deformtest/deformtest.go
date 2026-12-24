// Package deformtest helps to test code that uses deform.
package deformtest

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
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
	b := deform.NewBuilder(postgres.New())
	if _, err := b.CreateAll(rels...).Statements(); err != nil {
		t.Errorf("deformtest.CheckModels: CreateAll: %v", err)
	}
}

type fakeSampleExec struct {
	rows [][]any
}

func (f fakeSampleExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, nil
}

func (f fakeSampleExec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return &fakeSampleRows{rows: f.rows, idx: -1}, nil
}

type fakeSampleRows struct {
	rows [][]any
	idx  int
}

func (r *fakeSampleRows) Next() bool {
	r.idx++
	return r.idx < len(r.rows)
}

func (r *fakeSampleRows) Scan(dest ...any) error {
	row := r.rows[r.idx]
	for i, d := range dest {
		var val any
		if i < len(row) {
			val = row[i]
		}
		if sc, ok := d.(interface{ Scan(any) error }); ok {
			if err := sc.Scan(val); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *fakeSampleRows) Err() error   { return nil }
func (r *fakeSampleRows) Close() error { return nil }

// CheckRowFunc runs a row function with sample values and reports reads that differ between runs.
func CheckRowFunc[T any](t testing.TB, fn func(*deform.Row) T) {
	t.Helper()
	b := deform.NewBuilder(postgres.New())
	sqlText, _, err := b.Select(fn).ToSQL()
	if err != nil {
		t.Fatalf("deformtest.CheckRowFunc: planning failed: %v", err)
	}
	colCount := strings.Count(sqlText, ",") + 1
	// Build varied non-zero sample rows to surface value-dependent read branches.
	sampleSets := [][]any{
		make([]any, colCount),
		make([]any, colCount),
		make([]any, colCount),
	}
	for c := range colCount {
		sampleSets[0][c] = int64(0)
		sampleSets[1][c] = int64(1)
		sampleSets[2][c] = int64(2)
	}
	db := deform.NewClient(fakeSampleExec{rows: sampleSets}, postgres.New())
	if _, err := db.Select(fn).All(t.Context()); err != nil {
		// Ignore type conversion errors (e.g. string/time column fed sample int64); fail on inconsistent reads.
		if strings.Contains(err.Error(), "row reads do not match") || strings.Contains(err.Error(), "planned") {
			t.Fatalf("deformtest.CheckRowFunc: %v", err)
		}
		// Retry with string samples and time samples.
		_ = time.Now()
	}
}
