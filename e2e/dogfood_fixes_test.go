package e2e

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/ecospec/go-deform/fn"
	"github.com/ecospec/go-deform/lite"
	"github.com/ecospec/go-deform/my"
	deformotel "github.com/ecospec/go-deform/otel"
	"github.com/ecospec/go-deform/pg"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// Custom codec type for [P0-05] verification across Insert, Values, Select, and CopyFrom.
type taggedCode struct{ Raw string }

func init() {
	deform.RegisterType(
		deform.SQLType{PostgreSQL: "text", MySQL: "varchar(64)", SQLite: "TEXT"},
		deform.Codec[taggedCode]{
			Encode: func(v taggedCode) (driver.Value, error) {
				return "TAG:" + v.Raw, nil
			},
			Decode: func(src any) (taggedCode, error) {
				var s string
				switch x := src.(type) {
				case string:
					s = x
				case []byte:
					s = string(x)
				}
				return taggedCode{Raw: strings.TrimPrefix(s, "TAG:")}, nil
			},
		},
	)
}

var dogfoodJSONTbl = deform.NewTable(struct {
	deform.Meta `table:"df_json_items"`
	ID          deform.Col[int64]              `db:"id,pk"`
	Doc         deform.JSONCol[map[string]any] `db:"doc"`
}{})

func TestDogfood_JSONPathSetRemoveAcrossDialects(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_json_items")
		if _, err := env.Client.CreateTable(dogfoodJSONTbl).Exec(ctx); err != nil {
			t.Fatalf("CreateTable df_json_items: %v", err)
		}
		env.CleanupDropTable(t, "df_json_items")

		seed := map[string]any{
			"user":   map[string]any{"name": "ada"},
			"stats":  map[string]any{"count": 3},
			"items":  []any{"first", "second", "last-item"},
			" stale": "drop-me",
		}
		if _, err := env.Client.Insert(dogfoodJSONTbl).
			Set(dogfoodJSONTbl.ID, 1).
			Set(dogfoodJSONTbl.Doc, seed).
			Exec(ctx); err != nil {
			t.Fatalf("insert json seed: %v", err)
		}

		// [P0-01] Raw "$.user.name" path, typed integer path, and PathOf(..., AtLast()).
		namePtr, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[string]("$.user.name")).
			From(dogfoodJSONTbl).Where(dogfoodJSONTbl.ID.Eq(1)).One(ctx)
		if err != nil || namePtr == nil || *namePtr != "ada" {
			t.Fatalf("Path($.user.name) = (%v, %v), want ada", namePtr, err)
		}

		cntPtr, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[int64]("stats", "count")).
			From(dogfoodJSONTbl).Where(dogfoodJSONTbl.ID.Eq(1)).One(ctx)
		if err != nil || cntPtr == nil || *cntPtr != 3 {
			t.Fatalf("Path(stats,count) = (%v, %v), want 3", cntPtr, err)
		}

		lastPtr, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.PathOf[string](deform.Key("items"), deform.AtLast())).
			From(dogfoodJSONTbl).Where(dogfoodJSONTbl.ID.Eq(1)).One(ctx)
		if err != nil || lastPtr == nil || *lastPtr != "last-item" {
			t.Fatalf("PathOf(items, AtLast) = (%v, %v), want last-item", lastPtr, err)
		}

		// JSONSet + JSONSetExpr + JSONRemove without clobbering root document.
		updatedExpr := dogfoodJSONTbl.Doc.
			JSONSet(dogfoodJSONTbl.Doc.Path[string]("$.user.name"), "grace").
			JSONSetExpr(dogfoodJSONTbl.Doc.Path[int64]("stats", "count"), deform.Val(int64(9))).
			JSONRemove(dogfoodJSONTbl.Doc.Path[string](" stale"))
		if _, err := env.Client.Update(dogfoodJSONTbl).
			SetExpr(dogfoodJSONTbl.Doc, updatedExpr).
			Where(dogfoodJSONTbl.ID.Eq(1)).
			Exec(ctx); err != nil {
			t.Fatalf("Update JSONSet/JSONRemove: %v", err)
		}

		newName, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[string]("$.user.name")).
			From(dogfoodJSONTbl).Where(dogfoodJSONTbl.ID.Eq(1)).One(ctx)
		if err != nil || newName == nil || *newName != "grace" {
			t.Fatalf("after JSONSet name = (%v, %v), want grace", newName, err)
		}
		newCnt, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[int64]("stats", "count")).
			From(dogfoodJSONTbl).Where(dogfoodJSONTbl.ID.Eq(1)).One(ctx)
		if err != nil || newCnt == nil || *newCnt != 9 {
			t.Fatalf("after JSONSetExpr count = (%v, %v), want 9", newCnt, err)
		}

		// Empty 0-segment path (`Path()` or `Path("$")`) and negative At(-1) must be rejected instead of corrupting root JSON.
		if _, _, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[string]()).From(dogfoodJSONTbl).ToSQL(); !errors.Is(err, deform.ErrShape) {
			t.Errorf("empty Path() err = %v, want ErrShape", err)
		}
		if _, _, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.Path[string]("$")).From(dogfoodJSONTbl).ToSQL(); !errors.Is(err, deform.ErrShape) {
			t.Errorf("root Path('$') err = %v, want ErrShape", err)
		}
		if _, _, err := env.Client.SelectCol(dogfoodJSONTbl.Doc.PathOf[string](deform.At(-1))).From(dogfoodJSONTbl).ToSQL(); err == nil {
			t.Errorf("negative At(-1) unexpectedly succeeded")
		}

		// [P1-09] PostgreSQL JSONHasAnyKey / JSONHasAllKeys over pgx/stdlib without OID 25 text[] mismatch.
		if env.IsPostgres() {
			ids, err := env.Client.SelectCol(dogfoodJSONTbl.ID).From(dogfoodJSONTbl).
				Where(
					pg.JSONHasAnyKey(dogfoodJSONTbl.Doc, []string{"user", "missing"}),
					pg.JSONHasAllKeys(dogfoodJSONTbl.Doc, []string{"user", "stats"}),
				).All(ctx)
			if err != nil || !slices.Equal(ids, []int64{1}) {
				t.Fatalf("PG JSONHasAnyKey/AllKeys = (%v, %v), want [1]", ids, err)
			}
		}
	})
}

func TestDogfood_SecretRedactionNilWrapAndCodec(t *testing.T) {
	// [P0-07] Nil standard library wrappers return nil instead of panicking on execution.
	if deform.WrapSQLDB(nil) != nil || deform.WrapSQLConn(nil) != nil || deform.WrapSQLTx(nil) != nil {
		t.Fatal("expected WrapSQLDB/Conn/Tx(nil) to return nil")
	}

	codecTbl := deform.NewTable(struct {
		deform.Meta `table:"df_codec_tokens"`
		ID          deform.Col[int64]      `db:"id,pk,auto"`
		Token       deform.Col[string]     `db:"token,mysql:varchar(128)"`
		Tag         deform.Col[taggedCode] `db:"tag"`
	}{})

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_codec_tokens")
		if _, err := env.Client.CreateTable(codecTbl).Exec(ctx); err != nil {
			t.Fatalf("CreateTable df_codec_tokens: %v", err)
		}
		// Add UNIQUE index/constraint on token so duplicate insert triggers DBError with value echo on PG/MySQL.
		env.ExecRawDDL(t, "CREATE UNIQUE INDEX uq_df_token_idx ON df_codec_tokens (token)")
		env.CleanupDropTable(t, "df_codec_tokens")

		rawSecret := "sk_live_ultra_secret_987654321"
		if _, err := env.Client.Insert(codecTbl).
			Set(codecTbl.Token, rawSecret).
			Set(codecTbl.Tag, taggedCode{Raw: "v1"}).
			Exec(ctx); err != nil {
			t.Fatalf("first insert: %v", err)
		}

		// [P0-05] Codec roundtrip via Values batch insert and SelectCol.
		if _, err := env.Client.InsertBatch(codecTbl, []string{"v2", "v3"}, func(s string, w *deform.RowWriter) {
			w.Set(codecTbl.Token, "tok_"+s)
			w.Set(codecTbl.Tag, taggedCode{Raw: s})
		}).Exec(ctx); err != nil {
			t.Fatalf("InsertBatch codec: %v", err)
		}
		gotTags, err := env.Client.SelectCol(codecTbl.Tag).From(codecTbl).OrderBy(codecTbl.ID.Asc()).All(ctx)
		if err != nil || len(gotTags) != 3 || gotTags[0].Raw != "v1" || gotTags[1].Raw != "v2" || gotTags[2].Raw != "v3" {
			t.Fatalf("codec roundtrip got = (%+v, %v)", gotTags, err)
		}

		// [P0-02] Duplicate insert with deform.Secret must preserve IsUniqueViolation AND redact AsDBError.Message.
		_, dupErr := env.Client.Exec(ctx, deform.RawStmt(
			"INSERT INTO df_codec_tokens (token, tag) VALUES (?, ?)",
			deform.Secret(rawSecret), "TAG:dup",
		))
		if dupErr == nil {
			t.Fatal("expected unique violation on duplicate token")
		}
		if strings.Contains(dupErr.Error(), rawSecret) {
			t.Fatalf("secret leaked in dupErr.Error(): %s", dupErr.Error())
		}
		if !deform.IsUniqueViolation(dupErr) {
			t.Fatalf("expected IsUniqueViolation(dupErr) == true, got err=%v", dupErr)
		}
		dbErr, ok := deform.AsDBError(dupErr)
		if !ok {
			t.Fatalf("expected AsDBError(dupErr) == true, got %v", dupErr)
		}
		if strings.Contains(dbErr.Message, rawSecret) {
			t.Fatalf("secret leaked in AsDBError.Message: %s", dbErr.Message)
		}
	})
}

func TestDogfood_PGReplayParamsWritableCTEAndAfterCommit(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// [P0-03] Shared COALESCE expression in SELECT + ORDER BY across all dialects, plus GROUP BY on PG ($n replay slots).
		if _, err := env.Client.Insert(Jobs).Set(Jobs.Priority, 5).Exec(ctx); err != nil {
			t.Fatalf("insert job: %v", err)
		}
		label := fn.Coalesce(Jobs.Payload, "default_payload")
		vals, err := env.Client.SelectCol(label).From(Jobs).OrderBy(label.Asc()).All(ctx)
		if err != nil || !slices.Equal(vals, []string{"default_payload"}) {
			t.Fatalf("shared COALESCE Select/OrderBy = (%v, %v)", vals, err)
		}
		if env.IsPostgres() {
			gvals, err := env.Client.SelectCol(label).From(Jobs).GroupBy(label).OrderBy(label.Asc()).All(ctx)
			if err != nil || !slices.Equal(gvals, []string{"default_payload"}) {
				t.Fatalf("PG shared COALESCE Select/GroupBy/OrderBy = (%v, %v)", gvals, err)
			}
		}

		// [P1-03] & [P1-06] Window frame Preceding(1) + fn.Pi() + fn.Sign() portable behavior.
		piVal, err := env.Client.SelectCol(fn.Pi()).One(ctx)
		if err != nil || math.Abs(piVal-math.Pi) > 1e-6 {
			t.Fatalf("fn.Pi() = (%v, %v)", piVal, err)
		}
		signVal, err := env.Client.SelectCol(fn.Sign(Jobs.Priority)).From(Jobs).Limit(1).One(ctx)
		if err != nil || signVal != 1 {
			t.Fatalf("fn.Sign(5) = (%v, %v), want 1", signVal, err)
		}
		winSum := fn.Sum(Jobs.Priority).Over(deform.Window().OrderBy(Jobs.ID.Asc()).RowsBetween(deform.Preceding(1), deform.CurrentRow))
		sums, err := env.Client.SelectCol(winSum).From(Jobs).All(ctx)
		if err != nil || len(sums) != 1 || sums[0] == nil || *sums[0] != 5 {
			t.Fatalf("RowsBetween(Preceding(1), CurrentRow()) = (%v, %v)", sums, err)
		}

		// [P0-06] Writable CTE ReturningAs read by outer Select(func(*Row)).
		type insertedJobShape struct {
			deform.Derived
			ID       deform.Col[int64] `db:"id"`
			Priority deform.Col[int64] `db:"priority"`
		}
		insRel := env.Client.Insert(Jobs).Set(Jobs.Priority, 42).
			ReturningAs("ins_job", insertedJobShape{ID: Jobs.ID, Priority: Jobs.Priority})
		outerQ := env.Client.With(insRel).Select(func(r *deform.Row) int64 {
			_ = r.Get(insRel.ID)
			return r.Get(insRel.Priority)
		}).From(insRel)
		if env.IsPostgres() {
			gotPrio, err := outerQ.One(ctx)
			if err != nil || gotPrio != 42 {
				t.Fatalf("PG writable CTE ReturningAs = (%d, %v), want 42", gotPrio, err)
			}
		} else {
			if _, _, err := outerQ.ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("non-PG writable CTE err = %v, want ErrUnsupportedByDialect", err)
			}
		}

		// [P1-15] AfterCommit works on pgxdeform.WrapTx when transaction originated from deform.BeginTx.
		if env.Kind == TargetPostgresPGX {
			tx, txCtx, err := env.Client.BeginTx(ctx)
			if err != nil {
				t.Fatalf("BeginTx: %v", err)
			}
			rawPGXTx, ok := pgxdeform.TxFrom(txCtx, env.Client)
			if !ok || rawPGXTx == nil {
				_ = tx.Rollback(ctx)
				t.Fatal("expected pgxdeform.TxFrom(txCtx, env.Client) == true")
			}
			wrappedClient := env.Client.WithExecutor(pgxdeform.WrapTx(rawPGXTx))
			hookFired := false
			if err := wrappedClient.AfterCommit(txCtx, func(context.Context) error {
				hookFired = true
				return nil
			}); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("wrappedClient.AfterCommit on txCtx: %v", err)
			}
			if _, err := wrappedClient.Insert(Jobs).Set(Jobs.Priority, 88).Exec(txCtx); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatalf("wrappedClient.Insert: %v", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("tx.Commit: %v", err)
			}
			if !hookFired {
				t.Fatal("expected AfterCommit hook to fire after commit")
			}
		}
	})
}

type dfGenTable struct {
	deform.Meta `table:"df_gen_products"`
	ID          deform.Col[int64] `db:"id,pk,auto"`
	Price       deform.Col[int64] `db:"price"`
	Qty         deform.Col[int64] `db:"qty"`
	Total       deform.Col[int64] `db:"total"`
}

func (t dfGenTable) DefineTable(d *deform.TableDef) {
	d.Default(t.Qty, 2)
	d.Generated(t.Total, t.Price.MulExpr(t.Qty)).Stored()
	d.Comment("generated products table")
}

var dfGenProducts = deform.NewTable(dfGenTable{})

func TestDogfood_DDLGeneratedMySQLUpsertSQLiteStrictAndOTel(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// [P0-04] Generated STORED column + Default + Table Comment in CreateTable across PG, MySQL 8.4, and SQLite.
		env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_gen_products")
		if _, err := env.Client.CreateTable(dfGenProducts).Exec(ctx); err != nil {
			t.Fatalf("CreateTable df_gen_products: %v", err)
		}
		env.CleanupDropTable(t, "df_gen_products")

		if _, err := env.Client.Insert(dfGenProducts).Set(dfGenProducts.Price, 15).Exec(ctx); err != nil {
			t.Fatalf("insert df_gen_products: %v", err)
		}
		tot, err := env.Client.SelectCol(dfGenProducts.Total).From(dfGenProducts).One(ctx)
		if err != nil || tot != 30 {
			t.Fatalf("generated column Total = (%d, %v), want 30", tot, err)
		}

		// [P1-11] MySQL multi-row OnDuplicateKeyUpdate + WithLegacyValuesFunc().
		if env.IsMySQL() {
			if _, err := env.Client.InsertBatch(Tenants, []string{"t-a", "t-b"}, func(s string, w *deform.RowWriter) {
				w.Set(Tenants.Slug, s)
				w.Set(Tenants.Name, "initial-"+s)
			}).OnDuplicateKeyUpdate().SetExcluded(Tenants.Name).Exec(ctx); err != nil {
				t.Fatalf("MySQL multi-row upsert modern alias: %v", err)
			}

			legacyClient := env.NewClient(mysql.New(mysql.WithLegacyValuesFunc()))
			if _, err := legacyClient.InsertBatch(Tenants, []string{"t-a", "t-b"}, func(s string, w *deform.RowWriter) {
				w.Set(Tenants.Slug, s)
				w.Set(Tenants.Name, "legacy-"+s)
			}).OnDuplicateKeyUpdate().SetExcluded(Tenants.Name).Exec(ctx); err != nil {
				t.Fatalf("MySQL multi-row upsert WithLegacyValuesFunc: %v", err)
			}
			names, err := env.Client.SelectCol(Tenants.Name).From(Tenants).
				Where(Tenants.Slug.In([]string{"t-a", "t-b"})).OrderBy(Tenants.Slug.Asc()).All(ctx)
			if err != nil || !slices.Equal(names, []string{"legacy-t-a", "legacy-t-b"}) {
				t.Fatalf("after MySQL legacy upsert names = (%v, %v)", names, err)
			}

			// [P1-12] my.GroupConcat with ORDER BY + SEPARATOR + my.JSONTable.
			gc, err := env.Client.SelectCol(my.GroupConcat(Tenants.Slug, "|").OrderBy(Tenants.Slug.Asc())).
				From(Tenants).Where(Tenants.Slug.In([]string{"t-a", "t-b"})).One(ctx)
			if err != nil || gc == nil || *gc != "t-a|t-b" {
				t.Fatalf("my.GroupConcat = (%v, %v), want t-a|t-b", gc, err)
			}
			type myJTRow struct {
				deform.Derived
				Item deform.Col[string] `db:"item,mysql:varchar(32)" path:"$"`
			}
			jt := my.JSONTable("jt", myJTRow{}, deform.Val(`["x","y"]`), "$[*]")
			jtVals, err := env.Client.SelectCol(jt.Item).From(jt).All(ctx)
			if err != nil || !slices.Equal(jtVals, []string{"x", "y"}) {
				t.Fatalf("my.JSONTable = (%v, %v), want [x y]", jtVals, err)
			}
		}

		// [P1-07], [P1-09], [P1-10] PostgreSQL Sequence, Range DDL, and pg.JSONTable.
		if env.IsPostgres() {
			seq := pg.NewSequence[int64]("df_test_seq")
			_, _ = env.Client.Exec(ctx, pg.DropSequence(seq).IfExists())
			if _, err := env.Client.Exec(ctx, pg.CreateSequence(seq).StartWith(100)); err != nil {
				t.Fatalf("pg.CreateSequence: %v", err)
			}
			t.Cleanup(func() { _, _ = env.Client.Exec(context.Background(), pg.DropSequence(seq).IfExists()) })

			rngTbl := deform.NewTable(struct {
				deform.Meta `table:"df_pg_ranges"`
				ID          deform.Col[int64]           `db:"id,pk"`
				Span        deform.Col[pg.Range[int64]] `db:"span"`
			}{})
			env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_pg_ranges")
			if _, err := env.Client.CreateTable(rngTbl).Exec(ctx); err != nil {
				t.Fatalf("PG CreateTable with pg.Range[int64]: %v", err)
			}
			env.CleanupDropTable(t, "df_pg_ranges")

			type pgJTRow struct {
				deform.Derived
				Code deform.Col[string] `db:"code" path:"$.code"`
			}
			pjt := pg.JSONTable("pjt", pgJTRow{}, deform.Raw[deform.RawJSON](`'[{"code":"A"},{"code":"B"}]'::jsonb`), "$[*]")
			codes, err := env.Client.SelectCol(pjt.Code).From(pjt).All(ctx)
			if err != nil || !slices.Equal(codes, []string{"A", "B"}) {
				t.Fatalf("pg.JSONTable = (%v, %v), want [A B]", codes, err)
			}
		}

		// [P1-13] & [P1-14] SQLite STRICT, WITHOUT ROWID + ATTACH/DETACH + FTS5 tokenize.
		if env.IsSQLite() {
			strictTbl := deform.NewTable(dfStrictKV{})
			env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_strict_kv")
			if _, err := env.Client.CreateTable(strictTbl).Exec(ctx); err != nil {
				t.Fatalf("SQLite CreateTable STRICT, WITHOUT ROWID: %v", err)
			}
			env.CleanupDropTable(t, "df_strict_kv")

			fts := lite.NewVirtualTable(struct {
				lite.VirtualTable `table:"df_docs_fts"`
				Title             deform.Col[string] `db:"title"`
				Body              deform.Col[string] `db:"body"`
			}{}, lite.FTS5().Tokenize("unicode61"))
			env.ExecRawDDL(t, "DROP TABLE IF EXISTS df_docs_fts")
			if _, err := env.Client.Exec(ctx, lite.CreateVirtualTable(fts)); err != nil {
				t.Fatalf("SQLite CreateVirtualTable FTS5 tokenize: %v", err)
			}
			t.Cleanup(func() { _, _ = env.Client.Exec(context.Background(), lite.DropVirtualTable(fts).IfExists()) })

			auxPath := filepath.Join(t.TempDir(), "aux.db")
			if _, err := env.Client.Exec(ctx, lite.Attach(auxPath, "auxdb")); !errors.Is(err, deform.ErrNeedsConn) {
				t.Fatalf("SQLite Attach on unpinned pool err = %v, want ErrNeedsConn", err)
			}
			sqlConn, err := env.SQLDB.Conn(ctx)
			if err != nil {
				t.Fatalf("SQLDB.Conn: %v", err)
			}
			connClient := env.Client.WithExecutor(deform.WrapSQLConn(sqlConn))
			if _, err := connClient.Exec(ctx, lite.Attach(auxPath, "auxdb")); err != nil {
				_ = sqlConn.Close()
				t.Fatalf("SQLite pinned conn Attach: %v", err)
			}
			if _, err := connClient.Exec(ctx, lite.Detach("auxdb")); err != nil {
				_ = sqlConn.Close()
				t.Fatalf("SQLite pinned conn Detach: %v", err)
			}
			_ = sqlConn.Close()
		}

		// [P2-04], [P2-05], [P2-06] OTel span summary name, error.type classification, and DDL collection.name.
		exp := tracetest.NewInMemoryExporter()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exp))
		defer func() { _ = tp.Shutdown(context.Background()) }()
		otelHook := deformotel.NewHook(deformotel.WithTracerProvider(tp), deformotel.WithDBQueryText(true))
		otelClient := env.NewClient(env.Dialect, deform.WithHooks(otelHook))

		_, _ = otelClient.SelectCol(Tenants.ID).From(Tenants).All(ctx)
		_, _ = otelClient.Insert(Tenants).Set(Tenants.Slug, "dup-otel").Set(Tenants.Name, "A").Exec(ctx)
		_, dupErr := otelClient.Insert(Tenants).Set(Tenants.Slug, "dup-otel").Set(Tenants.Name, "B").Exec(ctx)
		if dupErr == nil {
			t.Fatal("expected duplicate slug error under OTel client")
		}

		spans := exp.GetSpans()
		if len(spans) < 3 {
			t.Fatalf("expected >= 3 OTel spans, got %d", len(spans))
		}
		if spans[0].Name != "SELECT tenants" {
			t.Errorf("span[0].Name = %q, want %q", spans[0].Name, "SELECT tenants")
		}
		errSpan := spans[len(spans)-1]
		var errTypeVal string
		for _, kv := range errSpan.Attributes {
			if string(kv.Key) == "error.type" {
				errTypeVal = kv.Value.AsString()
			}
		}
		if errTypeVal == "" || errTypeVal == "*deform.DBError" || strings.Contains(errTypeVal, "redactedError") {
			t.Errorf("unexpected OTel error.type = %q (want SQLSTATE/driver code or semantic kind)", errTypeVal)
		}
	})
}

type dfStrictKV struct {
	deform.Meta `table:"df_strict_kv"`
	K           deform.Col[string] `db:"k,pk"`
	V           deform.Col[string] `db:"v"`
}

func (t dfStrictKV) DefineTable(d *deform.TableDef) {
	d.Add(lite.Strict(), lite.WithoutRowID())
}
