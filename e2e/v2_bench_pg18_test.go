package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var benchV2Items = deform.NewTable(struct {
	deform.Meta `table:"repro_items"`
	ID          deform.Col[int64]      `db:"id,pk,type:bigint"`
	Name        deform.Col[string]     `db:"name,type:text"`
	Balance     deform.Col[int64]      `db:"balance,type:bigint"`
	Note        deform.NullCol[string] `db:"note,type:text"`
}{})

var benchWideTable20 = deform.NewTable(struct {
	deform.Meta `table:"wide_20"`
	C01         deform.Col[int64]  `db:"c01,pk"`
	C02         deform.Col[string] `db:"c02"`
	C03         deform.Col[string] `db:"c03"`
	C04         deform.Col[string] `db:"c04"`
	C05         deform.Col[string] `db:"c05"`
	C06         deform.Col[int64]  `db:"c06"`
	C07         deform.Col[int64]  `db:"c07"`
	C08         deform.Col[int64]  `db:"c08"`
	C09         deform.Col[int64]  `db:"c09"`
	C10         deform.Col[int64]  `db:"c10"`
	C11         deform.Col[string] `db:"c11"`
	C12         deform.Col[string] `db:"c12"`
	C13         deform.Col[string] `db:"c13"`
	C14         deform.Col[string] `db:"c14"`
	C15         deform.Col[string] `db:"c15"`
	C16         deform.Col[int64]  `db:"c16"`
	C17         deform.Col[int64]  `db:"c17"`
	C18         deform.Col[int64]  `db:"c18"`
	C19         deform.Col[int64]  `db:"c19"`
	C20         deform.Col[int64]  `db:"c20"`
}{})

type benchNoopResult struct{}

func (benchNoopResult) LastInsertId() (int64, error) { return 0, nil }
func (benchNoopResult) RowsAffected() (int64, error) { return 0, nil }

type benchNoopTx struct{}

func (benchNoopTx) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return benchNoopResult{}, nil
}
func (benchNoopTx) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, nil
}
func (benchNoopTx) Commit(context.Context) error   { return nil }
func (benchNoopTx) Rollback(context.Context) error { return nil }

type benchNoopBeginner struct{}

func (benchNoopBeginner) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return benchNoopResult{}, nil
}
func (benchNoopBeginner) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return nil, nil
}
func (benchNoopBeginner) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return benchNoopTx{}, nil
}

func BenchmarkWithinTx_Noop(b *testing.B) {
	c := deform.NewClient(benchNoopBeginner{}, postgres.New())
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if err := c.WithinTx(ctx, func(txCtx context.Context) error { return nil }); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAlias_HotPath(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		a := deform.Alias(benchWideTable20, "w2")
		if a.C01.Eq(1) == nil {
			b.Fatal("nil")
		}
	}
}

func BenchmarkInSchema_DynamicOver4096(b *testing.B) {
	schemas := make([]string, 5000)
	for i := range schemas {
		schemas[i] = fmt.Sprintf("tenant_%d", i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	idx := 0
	for b.Loop() {
		a := deform.InSchema(benchWideTable20, schemas[idx%len(schemas)])
		idx++
		if a.C01.Eq(1) == nil {
			b.Fatal("nil")
		}
	}
}

type benchMockScanRows struct {
	n   int
	idx int
}

func (r *benchMockScanRows) Next() bool {
	if r.idx >= r.n {
		return false
	}
	r.idx++
	return true
}
func (r *benchMockScanRows) Scan(dest ...any) error {
	*(dest[0].(*int64)) = int64(r.idx)
	*(dest[1].(*string)) = "alice"
	*(dest[2].(*int64)) = int64(r.idx * 100)
	return nil
}
func (r *benchMockScanRows) Err() error   { return nil }
func (r *benchMockScanRows) Close() error { return nil }

type benchMockScanExec struct{ rows int }

func (e benchMockScanExec) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return nil, nil
}
func (e benchMockScanExec) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	return &benchMockScanRows{n: e.rows}, nil
}

type benchRawRecord struct {
	ID      int64
	Name    string
	Balance int64
}

type benchValidatedAccount struct {
	ID      int64
	Name    string
	Balance int64
}

func benchValidateBalance(v int64) (int64, error) {
	if v < 0 {
		return 0, errors.New("negative balance")
	}
	return v, nil
}

func BenchmarkScan_TwoPassModelCopy_1000Rows(b *testing.B) {
	c := deform.NewClient(benchMockScanExec{rows: 1000}, postgres.New())
	q := c.Select(func(r *deform.Row) benchRawRecord {
		return benchRawRecord{
			ID:      r.Get(benchV2Items.ID),
			Name:    r.Get(benchV2Items.Name),
			Balance: r.Get(benchV2Items.Balance),
		}
	}).From(benchV2Items)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		raws, err := q.All(ctx)
		if err != nil {
			b.Fatal(err)
		}
		out := make([]benchValidatedAccount, len(raws))
		for i, rec := range raws {
			bal, err := benchValidateBalance(rec.Balance)
			if err != nil {
				b.Fatal(err)
			}
			out[i] = benchValidatedAccount{ID: rec.ID, Name: rec.Name, Balance: bal}
		}
		if len(out) != 1000 {
			b.Fatal(len(out))
		}
	}
}

func BenchmarkScan_GetMapSinglePass_1000Rows(b *testing.B) {
	c := deform.NewClient(benchMockScanExec{rows: 1000}, postgres.New())
	q := c.Select(func(r *deform.Row) benchValidatedAccount {
		return benchValidatedAccount{
			ID:      r.Get(benchV2Items.ID),
			Name:    r.Get(benchV2Items.Name),
			Balance: r.GetMap(benchV2Items.Balance, benchValidateBalance),
		}
	}).From(benchV2Items)
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		out, err := q.All(ctx)
		if err != nil {
			b.Fatal(err)
		}
		if len(out) != 1000 {
			b.Fatal(len(out))
		}
	}
}

func openBenchPG(b *testing.B) (*sql.DB, *pgxpool.Pool) {
	b.Helper()
	dsn := postgres18DSN()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		b.Fatalf("sql.Open: %v", err)
	}
	b.Cleanup(func() { _ = db.Close() })
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		b.Fatalf("pgxpool.New: %v", err)
	}
	b.Cleanup(pool.Close)
	if _, err := db.Exec(`DROP TABLE IF EXISTS repro_items; CREATE TABLE repro_items (id BIGINT PRIMARY KEY, name TEXT NOT NULL, balance BIGINT NOT NULL DEFAULT 0, note TEXT);`); err != nil {
		b.Fatalf("create table: %v", err)
	}
	return db, pool
}

func BenchmarkPG18_UpdateLoop100(b *testing.B) {
	_, pool := openBenchPG(b)
	c := pgxdeform.NewClient(pool)
	ctx := context.Background()
	names := make([]string, 100)
	for i := int64(1); i <= 100; i++ {
		if _, err := c.Insert(benchV2Items).Set(benchV2Items.ID, i).Set(benchV2Items.Name, fmt.Sprintf("item-%d", i)).Set(benchV2Items.Balance, i*10).Exec(ctx); err != nil {
			b.Fatalf("seed %d: %v", i, err)
		}
		names[i-1] = fmt.Sprintf("upd-%d", i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var iterN int64
	for b.Loop() {
		iterN++
		err := c.WithinTx(ctx, func(txCtx context.Context) error {
			for i := int64(1); i <= 100; i++ {
				if _, err := c.Update(benchV2Items).
					Set(benchV2Items.Balance, iterN*1000+i).
					Set(benchV2Items.Name, names[i-1]).
					Where(benchV2Items.ID.Eq(i)).
					Exec(txCtx); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPG18_UpdateBatch100(b *testing.B) {
	_, pool := openBenchPG(b)
	c := pgxdeform.NewClient(pool)
	ctx := context.Background()
	type updRow struct {
		ID      int64
		Name    string
		Balance int64
	}
	rows := make([]updRow, 100)
	for i := int64(1); i <= 100; i++ {
		if _, err := c.Insert(benchV2Items).Set(benchV2Items.ID, i).Set(benchV2Items.Name, fmt.Sprintf("item-%d", i)).Set(benchV2Items.Balance, i*10).Exec(ctx); err != nil {
			b.Fatalf("seed %d: %v", i, err)
		}
		rows[i-1] = updRow{ID: i, Name: fmt.Sprintf("upd-%d", i)}
	}
	b.ReportAllocs()
	b.ResetTimer()
	var iterN int64
	for b.Loop() {
		iterN++
		for i := range rows {
			rows[i].Balance = iterN*1000 + rows[i].ID
		}
		err := c.WithinTx(ctx, func(txCtx context.Context) error {
			_, err := c.UpdateBatch(benchV2Items, rows, func(r updRow, w *deform.UpdateRowWriter) {
				w.Match(benchV2Items.ID, r.ID)
				w.Set(benchV2Items.Balance, r.Balance)
				w.Set(benchV2Items.Name, r.Name)
			}).Exec(txCtx)
			return err
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPG18_PreparedInTx_100Queries(b *testing.B) {
	db, _ := openBenchPG(b)
	c := deform.NewSQLClient(db, postgres.New())
	ctx := context.Background()
	for i := int64(1); i <= 100; i++ {
		if _, err := c.Insert(benchV2Items).Set(benchV2Items.ID, i).Set(benchV2Items.Name, fmt.Sprintf("item-%d", i)).Set(benchV2Items.Balance, i*10).Exec(ctx); err != nil {
			b.Fatalf("seed %d: %v", i, err)
		}
	}
	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return c.SelectCol(benchV2Items.Balance).From(benchV2Items).Where(benchV2Items.ID.EqExpr(p.Value())).SelectQuery
	})
	prep, err := compiled.Prepare(ctx)
	if err != nil {
		b.Fatalf("Prepare: %v", err)
	}
	b.Cleanup(func() { _ = prep.Close() })

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		err := c.WithinTx(ctx, func(txCtx context.Context) error {
			for i := int64(1); i <= 100; i++ {
				if _, err := prep.One(txCtx, i); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			b.Fatal(err)
		}
	}
}
