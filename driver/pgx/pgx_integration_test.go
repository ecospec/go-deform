package pgxdeform_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/ecospec/go-deform/pg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func requireDockerInteg() bool {
	return strings.TrimSpace(os.Getenv("DEFORM_E2E_REQUIRE_DOCKER")) == "1"
}

func openIntegPool(t *testing.T, name, envKey string, wantMajor int) (*pgxpool.Pool, string) {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(envKey))
	if dsn == "" {
		if requireDockerInteg() {
			t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 but %s is unset", envKey)
		}
		t.Skipf("%s unset; skipping live pgx integration test", envKey)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatalf("%s parse DSN: %v", name, err)
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil || pool.Ping(ctx) != nil {
		if pool != nil {
			pool.Close()
		}
		if requireDockerInteg() {
			t.Fatalf("%s unreachable: %v", name, err)
		}
		t.Skipf("%s unreachable", name)
	}
	t.Cleanup(pool.Close)
	var ver string
	if err := pool.QueryRow(ctx, "SHOW server_version_num").Scan(&ver); err == nil {
		if vn, e := strconv.Atoi(strings.TrimSpace(ver)); e == nil && wantMajor > 0 && vn/10000 != wantMajor {
			t.Fatalf("%s major=%d, want %d", name, vn/10000, wantMajor)
		}
	}
	return pool, dsn
}

var pgxItems = deform.NewTable(struct {
	deform.Meta `table:"pgx_v2_items"`
	ID          deform.Col[int64]            `db:"id,pk,auto"`
	Label       deform.Col[string]           `db:"label"`
	Tags        deform.Col[pg.Array[string]] `db:"tags"`
	Score       deform.Col[pg.Numeric]       `db:"score"`
	UID         deform.NullCol[pg.UUID]      `db:"uid"`
	Doc         deform.JSONCol[pg.RawJSON]   `db:"doc"`
}{})

func TestPGXIntegration_PoolConnCopyTxListen(t *testing.T) {
	targets := []struct {
		name  string
		env   string
		major int
	}{
		{"pg17", "DEFORM_E2E_PG_DSN", 17},
		{"pg18", "DEFORM_E2E_PG18_DSN", 18},
	}
	for _, tc := range targets {
		t.Run(tc.name, func(t *testing.T) {
			pool, dsn := openIntegPool(t, tc.name, tc.env, tc.major)
			ctx := t.Context()
			client := pgxdeform.NewClient(pool)

			_, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS pgx_v2_items`)
			t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS pgx_v2_items`) })
			if _, err := client.Exec(ctx, client.CreateTable(pgxItems)); err != nil {
				t.Fatalf("CreateTable: %v", err)
			}

			// CopyFrom via BulkLoader on pgxpool
			batch := deform.Values(pgxItems, []string{"alpha", "beta", "gamma"}, func(lbl string, w *deform.RowWriter) {
				w.Set(pgxItems.Label, lbl)
				w.Set(pgxItems.Tags, pg.Array[string]{lbl, "v2"})
				w.Set(pgxItems.Score, pg.MustNumeric("12.34"))
				w.SetNull(pgxItems.UID)
				w.Set(pgxItems.Doc, pg.RawJSON(`{"ok":true}`))
			})
			res, err := client.Exec(ctx, pg.CopyFrom(batch))
			if err != nil {
				t.Fatalf("CopyFrom: %v", err)
			}
			if n, _ := res.RowsAffected(); n != 3 {
				t.Errorf("CopyFrom rows = %d, want 3", n)
			}

			// Verify wire types read back cleanly (including normalized Numeric!)
			type itemRow struct {
				Label string
				Tags  pg.Array[string]
				Score pg.Numeric
				Doc   pg.RawJSON
			}
			rows, err := client.Select(func(r *deform.Row) itemRow {
				return itemRow{
					Label: r.Get(pgxItems.Label),
					Tags:  r.Get(pgxItems.Tags),
					Score: r.Get(pgxItems.Score),
					Doc:   r.Get(pgxItems.Doc),
				}
			}).From(pgxItems).OrderBy(pgxItems.ID.Asc()).All(ctx)
			if err != nil || len(rows) != 3 {
				t.Fatalf("Select = (%+v, %v)", rows, err)
			}
			if rows[0].Score.String() != "12.34" || !slices.Equal([]string(rows[0].Tags), []string{"alpha", "v2"}) {
				t.Errorf("unexpected row[0]: %+v", rows[0])
			}

			// PreparedQuery & TxFrom
			compiled := deform.MustCompileSelect(func(p *deform.Params[string]) *deform.SelectQuery[int64] {
				return client.SelectCol(pgxItems.ID).From(pgxItems).Where(pgxItems.Label.EqExpr(p.Value()))
			})
			prep, err := compiled.Prepare(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer prep.Close()
			if err := client.WithinTx(ctx, func(txCtx context.Context) error {
				tx, ok := pgxdeform.TxFrom(txCtx, client)
				if !ok || tx == nil {
					return errors.New("TxFrom returned false inside WithinTx")
				}
				id, err := prep.One(txCtx, "beta")
				if err != nil || id == 0 {
					return err
				}
				return nil
			}); err != nil {
				t.Fatalf("WithinTx + TxFrom + prep: %v", err)
			}

			// Single *pgx.Conn PlaceReporter == InConn allows pg.SetSession
			conn, err := pgx.Connect(ctx, dsn)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close(context.Background())
			connClient := pgxdeform.NewClient(conn)
			if _, err := connClient.Exec(ctx, pg.SetSession("application_name", "deform_v2_test")); err != nil {
				t.Errorf("SetSession on pinned *pgx.Conn: %v", err)
			}
			if _, err := client.Exec(ctx, pg.SetSession("application_name", "bad")); !errors.Is(err, deform.ErrNeedsConn) {
				t.Errorf("SetSession on pool err=%v, want ErrNeedsConn", err)
			}
		})
	}
}
