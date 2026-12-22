package e2e

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	defaultPG18DSN = "postgres://deform:deform@127.0.0.1:15433/deform_e2e?sslmode=disable"
	PGExtSchema    = "deform_pg_ext"
)

const (
	TargetPG17Stdlib TargetKind = "pg17-stdlib"
	TargetPG17PGX    TargetKind = "pg17-pgx"
	TargetPG18Stdlib TargetKind = "pg18-stdlib"
	TargetPG18PGX    TargetKind = "pg18-pgx"
)

func postgres18DSN() string {
	if v := strings.TrimSpace(os.Getenv("DEFORM_E2E_PG18_DSN")); v != "" {
		return v
	}
	return defaultPG18DSN
}

type pgServerState struct {
	once       sync.Once
	sqlDB      *sql.DB
	pool       *pgxpool.Pool
	versionNum int
	versionStr string
	initErr    error
	reachable  bool
}

var (
	pg17ExtState pgServerState
	pg18ExtState pgServerState
	pg18TestMu   sync.Mutex
)

func initPGExtState(state *pgServerState, dsn string, expectedMajor int) {
	state.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()

		db, err := sql.Open("pgx", dsn)
		if err != nil {
			state.initErr = fmt.Errorf("open pg%d stdlib: %w", expectedMajor, err)
			return
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(4)
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			state.initErr = fmt.Errorf("ping pg%d stdlib (%s): %w", expectedMajor, dsn, err)
			return
		}

		poolCfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			_ = db.Close()
			state.initErr = fmt.Errorf("parse pg%d pgxpool config: %w", expectedMajor, err)
			return
		}
		poolCfg.MaxConns = 10
		pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
		if err != nil {
			_ = db.Close()
			state.initErr = fmt.Errorf("open pg%d pgxpool: %w", expectedMajor, err)
			return
		}
		if err := pool.Ping(ctx); err != nil {
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("ping pg%d pgxpool (%s): %w", expectedMajor, dsn, err)
			return
		}

		var verNumStr, verStr string
		if err := pool.QueryRow(ctx, "SHOW server_version_num").Scan(&verNumStr); err != nil {
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("pg%d SHOW server_version_num: %w", expectedMajor, err)
			return
		}
		verNum, err := strconv.Atoi(strings.TrimSpace(verNumStr))
		if err != nil {
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("pg%d parse server_version_num %q: %w", expectedMajor, verNumStr, err)
			return
		}
		if err := pool.QueryRow(ctx, "SELECT version()").Scan(&verStr); err != nil {
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("pg%d SELECT version(): %w", expectedMajor, err)
			return
		}

		switch expectedMajor {
		case 17:
			if verNum < 170000 || verNum >= 180000 {
				pool.Close()
				_ = db.Close()
				state.initErr = fmt.Errorf("pg17 target connected to unexpected server_version_num=%d (%s); want [170000, 180000)", verNum, verStr)
				return
			}
		case 18:
			if verNum < 180000 {
				pool.Close()
				_ = db.Close()
				state.initErr = fmt.Errorf("pg18 target connected to unexpected server_version_num=%d (%s); want >= 180000", verNum, verStr)
				return
			}
		default:
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("unsupported expectedMajor %d", expectedMajor)
			return
		}

		if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE SCHEMA IF NOT EXISTS "%s"`, PGExtSchema)); err != nil {
			pool.Close()
			_ = db.Close()
			state.initErr = fmt.Errorf("pg%d CREATE SCHEMA %s: %w", expectedMajor, PGExtSchema, err)
			return
		}

		state.sqlDB = db
		state.pool = pool
		state.versionNum = verNum
		state.versionStr = verStr
		state.reachable = true
	})
}

// PGTargetEnv represents an isolated PostgreSQL 17 or 18 execution target
// operating inside the dedicated deform_pg_ext schema.
type PGTargetEnv struct {
	*TargetEnv
	MajorVersion     int
	ServerVersionNum int
	ServerVersion    string
	Schema           string
}

// NewClient returns a deform.Client bound to this target's executor
// (pgxpool adapter when PGXPool is set, otherwise SQLDB).
func (e *PGTargetEnv) NewClient(opts ...deform.ClientOption) *deform.Client {
	if e.PGXPool != nil {
		return deform.NewClient(pgxdeform.NewAdapter(e.PGXPool), e.Dialect, opts...)
	}
	return deform.NewSQLClient(e.SQLDB, e.Dialect, opts...)
}

// NewSchemaClient returns a deform.Client bound to this target's executor
// with WithSchema(PGExtSchema) configured alongside any extra options.
func (e *PGTargetEnv) NewSchemaClient(opts ...deform.ClientOption) *deform.Client {
	return e.NewClient(opts...).WithSchema(e.Schema)
}

// ExecDDL executes a slice of DDL statements sequentially against the target.
func (e *PGTargetEnv) ExecDDL(t *testing.T, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		e.ExecRawDDL(t, stmt)
	}
}

func setupPGTargetEnv(t *testing.T, kind TargetKind) *PGTargetEnv {
	t.Helper()

	var (
		state      *pgServerState
		dsn        string
		major      int
		mu         *sync.Mutex
		usePGXPool bool
	)

	switch kind {
	case TargetPG17Stdlib:
		state, dsn, major, mu, usePGXPool = &pg17ExtState, postgresDSN(), 17, &pgTestMu, false
	case TargetPG17PGX:
		state, dsn, major, mu, usePGXPool = &pg17ExtState, postgresDSN(), 17, &pgTestMu, true
	case TargetPG18Stdlib:
		state, dsn, major, mu, usePGXPool = &pg18ExtState, postgres18DSN(), 18, &pg18TestMu, false
	case TargetPG18PGX:
		state, dsn, major, mu, usePGXPool = &pg18ExtState, postgres18DSN(), 18, &pg18TestMu, true
	default:
		t.Fatalf("unsupported PG17/18 target kind %q", kind)
		return nil
	}

	initPGExtState(state, dsn, major)
	if !state.reachable {
		if requireDocker() {
			t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 and PostgreSQL %d (%s) is unreachable: %v", major, kind, state.initErr)
		}
		t.Skipf("PostgreSQL %d unavailable (set DEFORM_E2E_REQUIRE_DOCKER=1 to require): %v", major, state.initErr)
	}

	mu.Lock()
	t.Cleanup(mu.Unlock)

	switch major {
	case 17:
		if state.versionNum < 170000 || state.versionNum >= 180000 {
			t.Fatalf("%s server_version_num = %d, want [170000, 180000)", kind, state.versionNum)
		}
	case 18:
		if state.versionNum < 180000 {
			t.Fatalf("%s server_version_num = %d, want >= 180000", kind, state.versionNum)
		}
	}

	d := postgres.New()
	base := &TargetEnv{
		Kind:                       kind,
		Dialect:                    d,
		SupportsReturning:          true,
		SupportsFullJoin:           true,
		SupportsRightJoin:          true,
		SupportsLateral:            true,
		SupportsRowLocks:           true,
		SupportsSkipLocked:         true,
		SupportsSchema:             true,
		SupportsAggregateFilter:    true,
		SupportsIntersectExcept:    true,
		SupportsJSONB:              true,
		SupportsUpdateFrom:         true,
		SupportsDeleteUsing:        true,
		SupportsPartialUniqueIndex: true,
	}
	if usePGXPool {
		base.PGXPool = state.pool
		base.Client = pgxdeform.NewClient(state.pool)
	} else {
		base.SQLDB = state.sqlDB
		base.Client = deform.NewSQLClient(state.sqlDB, d)
	}

	return &PGTargetEnv{
		TargetEnv:        base,
		MajorVersion:     major,
		ServerVersionNum: state.versionNum,
		ServerVersion:    state.versionStr,
		Schema:           PGExtSchema,
	}
}

func forEachPG1718Target(t *testing.T, fn func(t *testing.T, env *PGTargetEnv)) {
	t.Helper()
	targets := []TargetKind{
		TargetPG17Stdlib,
		TargetPG17PGX,
		TargetPG18Stdlib,
		TargetPG18PGX,
	}
	for _, kind := range targets {
		t.Run(string(kind), func(t *testing.T) {
			env := setupPGTargetEnv(t, kind)
			fn(t, env)
		})
	}
}

func asBoolExpr(b deform.BoolExpr) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](b)
}

func forEachPG18Target(t *testing.T, fn func(t *testing.T, env *PGTargetEnv)) {
	t.Helper()
	targets := []TargetKind{
		TargetPG18Stdlib,
		TargetPG18PGX,
	}
	for _, kind := range targets {
		t.Run(string(kind), func(t *testing.T) {
			env := setupPGTargetEnv(t, kind)
			fn(t, env)
		})
	}
}

var pgSmokeItems = deform.NewTable(struct {
	deform.Meta `table:"pg_smoke_items" schema:"deform_pg_ext"`
	ID          deform.Col[int64]  `db:"id,pk"`
	Category    deform.Col[string] `db:"category"`
	Name        deform.Col[string] `db:"name"`
	Price       deform.Col[int64]  `db:"price"`
}{})

var pgSmokeStaging = deform.NewTable(struct {
	deform.Meta `table:"pg_smoke_staging" schema:"deform_pg_ext"`
	ID          deform.Col[int64]  `db:"id,pk"`
	Category    deform.Col[string] `db:"category"`
	Name        deform.Col[string] `db:"name"`
	Price       deform.Col[int64]  `db:"price"`
}{})

func TestPG17_18HarnessSmoke(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()

		// 1. Assert server_version_num and isolated pg_ext schema presence.
		var verNum int
		env.QueryRowRaw(t, "SELECT current_setting('server_version_num')::int", nil, &verNum)
		if env.MajorVersion == 17 && (verNum < 170000 || verNum >= 180000) {
			t.Fatalf("PG17 server_version_num = %d, want [170000, 180000)", verNum)
		}
		if env.MajorVersion == 18 && verNum < 180000 {
			t.Fatalf("PG18 server_version_num = %d, want >= 180000", verNum)
		}

		var schemaExists bool
		env.QueryRowRaw(t, "SELECT EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = $1)", []any{PGExtSchema}, &schemaExists)
		if !schemaExists {
			t.Fatalf("schema %q does not exist", PGExtSchema)
		}

		// 2. Create isolated smoke tables inside deform_pg_ext schema and ensure cleanup.
		env.CleanupDropTable(t, PGExtSchema+".pg_smoke_staging")
		env.CleanupDropTable(t, PGExtSchema+".pg_smoke_items")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_smoke_staging"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_smoke_items"`,
			`CREATE TABLE "deform_pg_ext"."pg_smoke_items" (
				id BIGINT PRIMARY KEY,
				category TEXT NOT NULL,
				name TEXT NOT NULL,
				price BIGINT NOT NULL
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_smoke_staging" (
				id BIGINT PRIMARY KEY,
				category TEXT NOT NULL,
				name TEXT NOT NULL,
				price BIGINT NOT NULL
			)`,
		)

		// 3. Seed via InsertBatch + OnConflict + Returning.
		type smokeSeed struct {
			ID       int64
			Category string
			Name     string
			Price    int64
		}
		seedRows := []smokeSeed{
			{ID: 1, Category: "books", Name: "Go Book", Price: 40},
			{ID: 2, Category: "books", Name: "PG Book", Price: 55},
			{ID: 3, Category: "tools", Name: "Wrench", Price: 25},
		}
		retIDs, err := env.Client.InsertBatch(pgSmokeItems, seedRows, func(r smokeSeed, w *deform.RowWriter) {
			w.Set(pgSmokeItems.ID, r.ID)
			w.Set(pgSmokeItems.Category, r.Category)
			w.Set(pgSmokeItems.Name, r.Name)
			w.Set(pgSmokeItems.Price, r.Price)
		}).
			OnConflict(pgSmokeItems.ID).DoUpdate().
			SetExcluded(pgSmokeItems.Price).
			ReturningCol(pgSmokeItems.ID).
			All(ctx)
		if err != nil || len(retIDs) != 3 {
			t.Fatalf("seed InsertBatch ReturningCol = (%v, %v), want 3 IDs", retIDs, err)
		}

		// 4. Verify Milestone 1 DISTINCT ON and ForLock(LockUpdate, Of, SkipLocked).
		topByCat, err := env.Client.SelectCol(pgSmokeItems.Name).
			DistinctOn(pgSmokeItems.Category).
			From(pgSmokeItems).
			OrderBy(pgSmokeItems.Category.Asc(), pgSmokeItems.Price.Desc()).
			All(ctx)
		if err != nil {
			t.Fatalf("DistinctOn failed: %v", err)
		}
		if len(topByCat) != 2 || topByCat[0] != "PG Book" || topByCat[1] != "Wrench" {
			t.Fatalf("DistinctOn = %v, want [PG Book Wrench]", topByCat)
		}

		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			locked, err := env.Client.SelectCol(pgSmokeItems.ID).
				From(pgSmokeItems).
				OrderBy(pgSmokeItems.ID.Asc()).
				Limit(2).
				ForLock(deform.LockUpdate, deform.Of(pgSmokeItems), deform.SkipLocked()).
				All(txCtx)
			if err != nil {
				return err
			}
			if len(locked) != 2 {
				return fmt.Errorf("ForLock locked = %v, want 2 rows", locked)
			}
			return nil
		}); err != nil {
			t.Fatalf("ForLock tx failed: %v", err)
		}

		// 5. Verify Milestone 1 MERGE (including PG17+ WHEN NOT MATCHED BY SOURCE).
		stagingRows := []smokeSeed{
			{ID: 2, Category: "books", Name: "PG 17/18 Book", Price: 65},
			{ID: 4, Category: "games", Name: "Chess", Price: 30},
		}
		if _, err := env.Client.InsertBatch(pgSmokeStaging, stagingRows, func(r smokeSeed, w *deform.RowWriter) {
			w.Set(pgSmokeStaging.ID, r.ID)
			w.Set(pgSmokeStaging.Category, r.Category)
			w.Set(pgSmokeStaging.Name, r.Name)
			w.Set(pgSmokeStaging.Price, r.Price)
		}).Exec(ctx); err != nil {
			t.Fatalf("seed staging failed: %v", err)
		}

		mergeQ := env.Client.Merge(pgSmokeItems).
			Using(pgSmokeStaging, pgSmokeItems.ID.EqCol(pgSmokeStaging.ID)).
			WhenMatched().Update().
			SetExpr(pgSmokeItems.Name, pgSmokeStaging.Name).
			SetExpr(pgSmokeItems.Price, pgSmokeStaging.Price).
			Done().
			WhenNotMatched().Insert().
			SetExpr(pgSmokeItems.ID, pgSmokeStaging.ID).
			SetExpr(pgSmokeItems.Category, pgSmokeStaging.Category).
			SetExpr(pgSmokeItems.Name, pgSmokeStaging.Name).
			SetExpr(pgSmokeItems.Price, pgSmokeStaging.Price).
			Done().
			WhenNotMatchedBySourceAnd(pgSmokeItems.ID.Eq(3)).Delete()

		if env.MajorVersion >= 18 {
			type mergeDelta struct {
				OldName sql.Null[string]
				NewName sql.Null[string]
			}
			oldName := deform.BindNullCol[string]("o", "name")
			newName := deform.BindNullCol[string]("n", "name")
			deltas, err := mergeQ.ReturningWith(func(r *deform.Row) mergeDelta {
				return mergeDelta{
					OldName: r.GetNull(oldName),
					NewName: r.GetNull(newName),
				}
			}, "o", "n").All(ctx)
			if err != nil {
				t.Fatalf("PG18 Merge ReturningWith failed: %v", err)
			}
			if len(deltas) != 3 {
				t.Fatalf("PG18 Merge ReturningWith len = %d, want 3 (%+v)", len(deltas), deltas)
			}
		} else {
			res, err := mergeQ.Exec(ctx)
			if err != nil {
				t.Fatalf("PG17 Merge Exec failed: %v", err)
			}
			if n, err := res.RowsAffected(); err != nil || n != 3 {
				t.Fatalf("PG17 Merge RowsAffected = (%d, %v), want (3, nil)", n, err)
			}
		}

		// Verify post-MERGE state: ID 1 (40), ID 2 (65), ID 4 (30); ID 3 deleted.
		ids, err := env.Client.SelectCol(pgSmokeItems.ID).From(pgSmokeItems).OrderBy(pgSmokeItems.ID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("post-merge Select failed: %v", err)
		}
		if len(ids) != 3 || ids[0] != 1 || ids[1] != 2 || ids[2] != 4 {
			t.Fatalf("post-merge IDs = %v, want [1 2 4]", ids)
		}
	})
}
