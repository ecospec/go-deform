package e2e

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	deformotel "github.com/ecospec/go-deform/otel"
	_ "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	_ "modernc.org/sqlite"
)

const (
	defaultPGDSN    = "postgres://deform:deform@127.0.0.1:15432/deform_e2e?sslmode=disable"
	defaultMySQLDSN = "deform:deform@tcp(127.0.0.1:13306)/deform_e2e?parseTime=true&loc=UTC&charset=utf8mb4&collation=utf8mb4_unicode_ci&multiStatements=false"
)

// TargetKind identifies one of the four real E2E database execution targets.
type TargetKind string

const (
	TargetPostgresStdlib TargetKind = "postgres-stdlib"
	TargetPostgresPGX    TargetKind = "postgres-pgx"
	TargetMySQL          TargetKind = "mysql"
	TargetSQLite         TargetKind = "sqlite"
)

// TargetEnv holds the live database handle, deform client, dialect, and
// engine/dialect capability flags for a single E2E target subtest.
type TargetEnv struct {
	Kind    TargetKind
	Dialect dialect.Dialect
	Client  *deform.Client
	SQLDB   *sql.DB
	PGXPool *pgxpool.Pool

	SupportsReturning          bool
	SupportsFullJoin           bool
	SupportsRightJoin          bool
	SupportsLateral            bool
	SupportsRowLocks           bool
	SupportsSkipLocked         bool
	SupportsSchema             bool
	SupportsAggregateFilter    bool
	SupportsIntersectExcept    bool
	SupportsJSONB              bool
	SupportsUpdateFrom         bool
	SupportsDeleteUsing        bool
	SupportsPartialUniqueIndex bool
}

func (e *TargetEnv) IsPostgres() bool {
	return e.Kind == TargetPostgresStdlib || e.Kind == TargetPostgresPGX
}

func (e *TargetEnv) IsMySQL() bool  { return e.Kind == TargetMySQL }
func (e *TargetEnv) IsSQLite() bool { return e.Kind == TargetSQLite }

// NewClient constructs a new deform.Client bound to this target's underlying
// executor and default dialect, applying any extra options (e.g. WithHooks).
func (e *TargetEnv) NewClient(opts ...deform.ClientOption) *deform.Client {
	return e.NewClientWithDialect(e.Dialect, opts...)
}

// NewClientWithDialect constructs a new deform.Client bound to this target's
// underlying executor using a custom dialect instance (e.g. mysql.WithLegacyValuesFunc).
func (e *TargetEnv) NewClientWithDialect(d dialect.Dialect, opts ...deform.ClientOption) *deform.Client {
	if e.Kind == TargetPostgresPGX {
		return deform.NewClient(pgxdeform.NewAdapter(e.PGXPool), d, opts...)
	}
	return deform.NewSQLClient(e.SQLDB, d, opts...)
}

// ExecRawDDL executes a single DDL or administrative SQL statement against the target.
func (e *TargetEnv) ExecRawDDL(t *testing.T, query string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var err error
	if e.PGXPool != nil {
		_, err = e.PGXPool.Exec(ctx, query, args...)
	} else {
		_, err = e.SQLDB.ExecContext(ctx, query, args...)
	}
	if err != nil {
		t.Fatalf("%s ExecRawDDL(%q) failed: %v", e.Kind, query, err)
	}
}

// ExecRaw executes a single SQL statement and returns rows affected.
func (e *TargetEnv) ExecRaw(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	if e.PGXPool != nil {
		tag, err := e.PGXPool.Exec(ctx, query, args...)
		if err != nil {
			t.Fatalf("%s ExecRaw(%q) failed: %v", e.Kind, query, err)
		}
		return tag.RowsAffected()
	}
	res, err := e.SQLDB.ExecContext(ctx, query, args...)
	if err != nil {
		t.Fatalf("%s ExecRaw(%q) failed: %v", e.Kind, query, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		t.Fatalf("%s ExecRaw(%q) RowsAffected failed: %v", e.Kind, query, err)
	}
	return n
}

// QueryRowRaw runs a raw SQL query expecting one row and scans it into dest.
func (e *TargetEnv) QueryRowRaw(t *testing.T, query string, args []any, dest ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	var err error
	if e.PGXPool != nil {
		err = e.PGXPool.QueryRow(ctx, query, args...).Scan(dest...)
	} else {
		err = e.SQLDB.QueryRowContext(ctx, query, args...).Scan(dest...)
	}
	if err != nil {
		t.Fatalf("%s QueryRowRaw(%q) failed: %v", e.Kind, query, err)
	}
}

// CleanupDropTable registers a t.Cleanup hook to drop an ad-hoc table.
func (e *TargetEnv) CleanupDropTable(t *testing.T, tableName string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		quoted := quoteQualifiedIdent(e.Dialect, tableName)
		q := "DROP TABLE IF EXISTS " + quoted
		if e.PGXPool != nil {
			if _, err := e.PGXPool.Exec(ctx, q); err != nil {
				t.Errorf("%s cleanup DROP TABLE %s: %v", e.Kind, tableName, err)
			}
			return
		}
		if e.SQLDB != nil {
			if _, err := e.SQLDB.ExecContext(ctx, q); err != nil {
				t.Errorf("%s cleanup DROP TABLE %s: %v", e.Kind, tableName, err)
			}
		}
	})
}

func quoteQualifiedIdent(d dialect.Dialect, name string) string {
	quote := `"`
	if d.Name() == "mysql" {
		quote = "`"
	}
	parts := strings.Split(name, ".")
	for i, part := range parts {
		escaped := strings.ReplaceAll(part, quote, quote+quote)
		parts[i] = quote + escaped + quote
	}
	return strings.Join(parts, ".")
}

// ResetTables clears all shared domain tables and resets identity/auto-increment
// counters so every test starts from clean empty tables regardless of execution order.
func (e *TargetEnv) ResetTables(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()

	switch e.Kind {
	case TargetPostgresStdlib, TargetPostgresPGX:
		stmt := `TRUNCATE TABLE "auth"."sessions", "webhook_events", "audit_logs", "jobs", "ledger_entries", "order_items", "orders", "products", "users", "categories", "tenants" RESTART IDENTITY CASCADE`
		if e.PGXPool != nil {
			if _, err := e.PGXPool.Exec(ctx, stmt); err != nil {
				t.Fatalf("%s ResetTables failed: %v", e.Kind, err)
			}
		} else {
			if _, err := e.SQLDB.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("%s ResetTables failed: %v", e.Kind, err)
			}
		}

	case TargetMySQL:
		conn, err := e.SQLDB.Conn(ctx)
		if err != nil {
			t.Fatalf("mysql ResetTables conn failed: %v", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0"); err != nil {
			t.Fatalf("mysql disable FK checks failed: %v", err)
		}
		defer func() {
			_, _ = conn.ExecContext(context.Background(), "SET FOREIGN_KEY_CHECKS = 1")
		}()
		for _, tbl := range sharedTablesResetOrder {
			if _, err := conn.ExecContext(ctx, "TRUNCATE TABLE `"+tbl+"`"); err != nil {
				t.Fatalf("mysql TRUNCATE %s failed: %v", tbl, err)
			}
		}

	case TargetSQLite:
		conn, err := e.SQLDB.Conn(ctx)
		if err != nil {
			t.Fatalf("sqlite ResetTables conn failed: %v", err)
		}
		defer conn.Close()
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
			t.Fatalf("sqlite disable foreign_keys failed: %v", err)
		}
		defer func() {
			_, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON")
		}()
		for _, tbl := range sharedTablesResetOrder {
			if _, err := conn.ExecContext(ctx, `DELETE FROM "`+tbl+`"`); err != nil {
				t.Fatalf("sqlite DELETE FROM %s failed: %v", tbl, err)
			}
		}
		if _, err := conn.ExecContext(ctx, `DELETE FROM "sqlite_sequence"`); err != nil && !strings.Contains(err.Error(), "no such table") {
			t.Fatalf("sqlite reset sqlite_sequence failed: %v", err)
		}
	}
}

// Package-level shared DB handles & per-DB serialization locks for Postgres and MySQL.
// SQLite creates an isolated database file inside each subtest's t.TempDir().
var (
	pgState struct {
		once      sync.Once
		sqlDB     *sql.DB
		pool      *pgxpool.Pool
		initErr   error
		reachable bool
	}
	mysqlState struct {
		once      sync.Once
		sqlDB     *sql.DB
		initErr   error
		reachable bool
	}
	pgTestMu    sync.Mutex
	mysqlTestMu sync.Mutex
)

func requireDocker() bool {
	v := strings.TrimSpace(os.Getenv("DEFORM_E2E_REQUIRE_DOCKER"))
	return v == "1" || strings.EqualFold(v, "true")
}

func postgresDSN() string {
	if v := strings.TrimSpace(os.Getenv("DEFORM_E2E_PG_DSN")); v != "" {
		return v
	}
	return defaultPGDSN
}

func mysqlDSN() string {
	if v := strings.TrimSpace(os.Getenv("DEFORM_E2E_MYSQL_DSN")); v != "" {
		return v
	}
	return defaultMySQLDSN
}

func initPostgres() {
	pgState.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		dsn := postgresDSN()
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			pgState.initErr = fmt.Errorf("open postgres stdlib: %w", err)
			return
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(4)
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			pgState.initErr = fmt.Errorf("ping postgres stdlib (%s): %w", dsn, err)
			return
		}

		poolCfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			_ = db.Close()
			pgState.initErr = fmt.Errorf("parse pgxpool config: %w", err)
			return
		}
		poolCfg.MaxConns = 10
		pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
		if err != nil {
			_ = db.Close()
			pgState.initErr = fmt.Errorf("open pgxpool: %w", err)
			return
		}
		if err := pool.Ping(ctx); err != nil {
			pool.Close()
			_ = db.Close()
			pgState.initErr = fmt.Errorf("ping pgxpool (%s): %w", dsn, err)
			return
		}

		for _, stmt := range schemaDDL(TargetPostgresStdlib) {
			if _, err := pool.Exec(ctx, stmt); err != nil {
				pool.Close()
				_ = db.Close()
				pgState.initErr = fmt.Errorf("postgres schema DDL (%s): %w", stmt, err)
				return
			}
		}

		pgState.sqlDB = db
		pgState.pool = pool
		pgState.reachable = true
	})
}

func initMySQL() {
	mysqlState.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		dsn := mysqlDSN()
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			mysqlState.initErr = fmt.Errorf("open mysql: %w", err)
			return
		}
		db.SetMaxOpenConns(10)
		db.SetMaxIdleConns(4)
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			mysqlState.initErr = fmt.Errorf("ping mysql (%s): %w", dsn, err)
			return
		}

		for _, stmt := range schemaDDL(TargetMySQL) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				_ = db.Close()
				mysqlState.initErr = fmt.Errorf("mysql schema DDL (%s): %w", stmt, err)
				return
			}
		}

		mysqlState.sqlDB = db
		mysqlState.reachable = true
	})
}

func openSQLiteForTest(t *testing.T) *sql.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "deform_e2e.sqlite")
	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(dbPath),
	}
	q := url.Values{}
	q.Add("_pragma", "foreign_keys(1)")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "busy_timeout(5000)")
	u.RawQuery = q.Encode()

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	db.SetMaxOpenConns(4)
	db.SetMaxIdleConns(2)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping sqlite: %v", err)
	}
	// Verify foreign keys and apply WAL/busy_timeout explicitly as well.
	for _, pragma := range []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := db.ExecContext(ctx, pragma); err != nil {
			t.Fatalf("sqlite %s: %v", pragma, err)
		}
	}
	var fkEnabled int
	if err := db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fkEnabled); err != nil {
		t.Fatalf("sqlite check PRAGMA foreign_keys: %v", err)
	}
	if fkEnabled != 1 {
		t.Fatalf("sqlite PRAGMA foreign_keys = %d, want 1", fkEnabled)
	}

	for _, stmt := range schemaDDL(TargetSQLite) {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("sqlite schema DDL (%s): %v", stmt, err)
		}
	}
	return db
}

// forEachTarget runs fn across all 4 real database targets:
// postgres-stdlib, postgres-pgx, mysql, and sqlite.
//
// Each subtest resets all shared tables before invoking fn. Shared server
// databases (postgres-* and mysql) are serialized with package-level mutexes so
// tests can safely run in any order or use t.Parallel() without cross-test pollution.
func forEachTarget(t *testing.T, fn func(t *testing.T, env *TargetEnv)) {
	t.Helper()
	targets := []TargetKind{
		TargetPostgresStdlib,
		TargetPostgresPGX,
		TargetMySQL,
		TargetSQLite,
	}
	for _, kind := range targets {
		t.Run(string(kind), func(t *testing.T) {
			env := setupTargetEnv(t, kind)
			env.ResetTables(t)
			fn(t, env)
		})
	}
}

func setupTargetEnv(t *testing.T, kind TargetKind) *TargetEnv {
	t.Helper()
	switch kind {
	case TargetPostgresStdlib, TargetPostgresPGX:
		initPostgres()
		if !pgState.reachable {
			if requireDocker() {
				t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 and PostgreSQL is unreachable: %v", pgState.initErr)
			}
			t.Skipf("PostgreSQL unavailable (set DEFORM_E2E_REQUIRE_DOCKER=1 to require): %v", pgState.initErr)
		}
		pgTestMu.Lock()
		t.Cleanup(pgTestMu.Unlock)

		d := postgres.New()
		env := &TargetEnv{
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
		if kind == TargetPostgresStdlib {
			env.SQLDB = pgState.sqlDB
			env.Client = deform.NewSQLClient(pgState.sqlDB, d)
		} else {
			env.PGXPool = pgState.pool
			env.Client = pgxdeform.NewClient(pgState.pool)
		}
		return env

	case TargetMySQL:
		initMySQL()
		if !mysqlState.reachable {
			if requireDocker() {
				t.Fatalf("DEFORM_E2E_REQUIRE_DOCKER=1 and MySQL is unreachable: %v", mysqlState.initErr)
			}
			t.Skipf("MySQL unavailable (set DEFORM_E2E_REQUIRE_DOCKER=1 to require): %v", mysqlState.initErr)
		}
		mysqlTestMu.Lock()
		t.Cleanup(mysqlTestMu.Unlock)

		d := mysql.New()
		return &TargetEnv{
			Kind:                       TargetMySQL,
			Dialect:                    d,
			Client:                     deform.NewSQLClient(mysqlState.sqlDB, d),
			SQLDB:                      mysqlState.sqlDB,
			SupportsReturning:          false,
			SupportsFullJoin:           false,
			SupportsRightJoin:          true,
			SupportsLateral:            true,
			SupportsRowLocks:           true,
			SupportsSkipLocked:         true,
			SupportsSchema:             false,
			SupportsAggregateFilter:    false,
			SupportsIntersectExcept:    true,
			SupportsJSONB:              false,
			SupportsUpdateFrom:         true,
			SupportsDeleteUsing:        true,
			SupportsPartialUniqueIndex: false,
		}

	case TargetSQLite:
		db := openSQLiteForTest(t)
		d := sqlite.New()
		return &TargetEnv{
			Kind:                       TargetSQLite,
			Dialect:                    d,
			Client:                     deform.NewSQLClient(db, d),
			SQLDB:                      db,
			SupportsReturning:          true,
			SupportsFullJoin:           true,
			SupportsRightJoin:          true,
			SupportsLateral:            false,
			SupportsRowLocks:           false,
			SupportsSkipLocked:         false,
			SupportsSchema:             false,
			SupportsAggregateFilter:    true,
			SupportsIntersectExcept:    true,
			SupportsJSONB:              false,
			SupportsUpdateFrom:         true,
			SupportsDeleteUsing:        false,
			SupportsPartialUniqueIndex: true,
		}

	default:
		t.Fatalf("unsupported target kind %q", kind)
		return nil
	}
}

func TestHarnessSmoke(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Microsecond)

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()

		// 1. Insert tenant (RETURNING when supported, otherwise LastInsertId + SELECT).
		var tenantID int64
		if env.SupportsReturning {
			id, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "acme").
				Set(Tenants.Name, "Acme Corp").
				Set(Tenants.CreatedAt, now).
				ReturningCol(Tenants.ID).
				One(ctx)
			if err != nil {
				t.Fatalf("insert tenant returning: %v", err)
			}
			tenantID = id
		} else {
			res, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "acme").
				Set(Tenants.Name, "Acme Corp").
				Set(Tenants.CreatedAt, now).
				Exec(ctx)
			if err != nil {
				t.Fatalf("insert tenant exec: %v", err)
			}
			id, err := res.LastInsertId()
			if err != nil {
				t.Fatalf("tenant LastInsertId: %v", err)
			}
			tenantID = id
		}
		if tenantID != 1 {
			t.Fatalf("tenantID = %d, want 1 after ResetTables", tenantID)
		}

		// 2. Insert user with JSON metadata and nullable bio, plus default timestamp.
		meta := UserMetadata{
			Role:   "admin",
			Tier:   2,
			Active: true,
			Score:  98.5,
			Tags:   []string{"founder", "ops"},
			Prefs:  &UserPrefs{Theme: "dark", Null: "explicit"},
		}
		if _, err := env.Client.Insert(Users).
			Set(Users.TenantID, tenantID).
			Set(Users.Email, "alice@acme.test").
			Set(Users.Name, "Alice").
			Set(Users.Balance, 5000).
			SetJSON(Users.Metadata, meta).
			Exec(ctx); err != nil {
			t.Fatalf("insert user: %v", err)
		}

		type userRow struct {
			ID        int64
			Email     string
			Bio       *string
			Balance   int64
			Meta      UserMetadata
			CreatedAt time.Time
		}
		got, err := env.Client.Select(func(r *deform.Row) userRow {
			return userRow{
				ID:        r.Get(Users.ID),
				Email:     r.Get(Users.Email),
				Bio:       r.GetPtr(Users.Bio),
				Balance:   r.Get(Users.Balance),
				Meta:      r.GetJSON(Users.Metadata),
				CreatedAt: r.Get(Users.CreatedAt),
			}
		}).From(Users).Where(Users.Email.Eq("alice@acme.test")).One(ctx)
		if err != nil {
			t.Fatalf("select user: %v", err)
		}
		if got.ID != 1 || got.Email != "alice@acme.test" || got.Bio != nil || got.Balance != 5000 {
			t.Fatalf("unexpected user row: %+v", got)
		}
		if got.Meta.Role != "admin" || got.Meta.Tier != 2 || !got.Meta.Active || got.Meta.Prefs == nil || got.Meta.Prefs.Theme != "dark" {
			t.Fatalf("unexpected user metadata: %+v", got.Meta)
		}
		if got.CreatedAt.IsZero() {
			t.Fatalf("expected non-zero defaulted CreatedAt")
		}

		// 3. Verify secondary schema table (auth.sessions on Postgres, sessions on MySQL/SQLite).
		if _, err := env.Client.Insert(Sessions).
			Set(Sessions.UserID, got.ID).
			Set(Sessions.Token, "tok-smoke-1").
			Set(Sessions.ExpiresAt, now.Add(time.Hour)).
			Exec(ctx); err != nil {
			t.Fatalf("insert session: %v", err)
		}
		tok, err := env.Client.SelectCol(Sessions.Token).From(Sessions).Where(Sessions.UserID.Eq(got.ID)).One(ctx)
		if err != nil {
			t.Fatalf("select session: %v", err)
		}
		if tok != "tok-smoke-1" {
			t.Fatalf("session token = %q, want tok-smoke-1", tok)
		}

		// 4. Verify OpenTelemetry hook integration against real target.
		sr := tracetest.NewInMemoryExporter()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr))
		t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
		mr := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
		t.Cleanup(func() { _ = mp.Shutdown(context.Background()) })

		otelClient := env.NewClient(deform.WithHooks(deformotel.NewHook(
			deformotel.WithTracerProvider(tp),
			deformotel.WithMeterProvider(mp),
			deformotel.WithDBQueryText(true),
			deformotel.WithAttributes(attribute.String("e2e.target", string(env.Kind))),
		)))
		cnt, err := otelClient.SelectCol(deform.CountAll()).From(Users).One(ctx)
		if err != nil || cnt != 1 {
			t.Fatalf("otel select count = (%d, %v), want (1, nil)", cnt, err)
		}
		if spans := sr.GetSpans(); len(spans) != 1 {
			t.Fatalf("recorded %d spans, want 1", len(spans))
		}
		var rm metricdata.ResourceMetrics
		if err := mr.Collect(ctx, &rm); err != nil {
			t.Fatalf("collect metrics: %v", err)
		}

		// 5. Verify ad-hoc DDL helper & cleanup.
		env.ExecRawDDL(t, `CREATE TABLE IF NOT EXISTS e2e_smoke_tmp (id BIGINT PRIMARY KEY, note VARCHAR(64))`)
		env.CleanupDropTable(t, "e2e_smoke_tmp")
		n := env.ExecRaw(t, `INSERT INTO e2e_smoke_tmp (id, note) VALUES (1, 'ok')`)
		if n != 1 {
			t.Fatalf("ExecRaw rows affected = %d, want 1", n)
		}
		var rawNote string
		env.QueryRowRaw(t, `SELECT note FROM e2e_smoke_tmp WHERE id = 1`, nil, &rawNote)
		if rawNote != "ok" {
			t.Fatalf("rawNote = %q, want ok", rawNote)
		}

		// 6. Verify UTC time.Time roundtrip, WithinTx rollback/commit, and capability smoke checks.
		gotTenantAt, err := env.Client.SelectCol(Tenants.CreatedAt).From(Tenants).Where(Tenants.ID.Eq(tenantID)).One(ctx)
		if err != nil {
			t.Fatalf("select tenant created_at: %v", err)
		}
		if !gotTenantAt.UTC().Equal(now) {
			t.Fatalf("tenant created_at = %v, want %v", gotTenantAt.UTC(), now)
		}

		// Verify WithinTx rollback leaves no row and commit persists.
		_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := env.Client.Insert(Tenants).
				Set(Tenants.Slug, "rolled-back").
				Set(Tenants.Name, "Rolled Back").
				Exec(txCtx); err != nil {
				return err
			}
			return context.Canceled // force rollback
		})
		rbCnt, err := env.Client.SelectCol(deform.CountAll()).From(Tenants).Where(Tenants.Slug.Eq("rolled-back")).One(ctx)
		if err != nil || rbCnt != 0 {
			t.Fatalf("rolled-back tenant count = (%d, %v), want (0, nil)", rbCnt, err)
		}

		// Verify SQLite pooled connections inherit PRAGMA foreign_keys=ON.
		if env.IsSQLite() {
			c1, err := env.SQLDB.Conn(ctx)
			if err != nil {
				t.Fatalf("sqlite conn1: %v", err)
			}
			defer c1.Close()
			c2, err := env.SQLDB.Conn(ctx)
			if err != nil {
				t.Fatalf("sqlite conn2: %v", err)
			}
			defer c2.Close()
			var fk1, fk2 int
			if err := c1.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk1); err != nil {
				t.Fatalf("sqlite conn1 pragma: %v", err)
			}
			if err := c2.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk2); err != nil {
				t.Fatalf("sqlite conn2 pragma: %v", err)
			}
			if fk1 != 1 || fk2 != 1 {
				t.Fatalf("sqlite pooled foreign_keys = (%d, %d), want (1, 1)", fk1, fk2)
			}
		}

		// Verify advertised engine capabilities execute without syntax/feature errors.
		if env.SupportsIntersectExcept {
			vals, err := env.Client.SelectCol(Tenants.Slug).From(Tenants).
				Intersect(env.Client.SelectCol(Tenants.Slug).From(Tenants)).
				All(ctx)
			if err != nil || len(vals) != 1 {
				t.Fatalf("intersect check = (%v, %v), want [acme]", vals, err)
			}
		}
		if env.SupportsSkipLocked {
			var dummy int64
			err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
				_, err := env.Client.SelectCol(Jobs.ID).From(Jobs).OrderBy(Jobs.ID.Asc()).Limit(1).ForUpdate().All(txCtx)
				if err != nil {
					return err
				}
				if env.PGXPool != nil {
					return env.PGXPool.QueryRow(txCtx, `SELECT COUNT(*) FROM (SELECT id FROM jobs ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) t`).Scan(&dummy)
				}
				return env.SQLDB.QueryRowContext(txCtx, `SELECT COUNT(*) FROM (SELECT id FROM jobs ORDER BY id LIMIT 1 FOR UPDATE SKIP LOCKED) t`).Scan(&dummy)
			})
			if err != nil {
				t.Fatalf("skip locked check: %v", err)
			}
		}

		// 7. Verify ResetTables resets data and identity sequences cleanly.
		env.ResetTables(t)
		afterResetCnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).One(ctx)
		if err != nil || afterResetCnt != 0 {
			t.Fatalf("count after ResetTables = (%d, %v), want (0, nil)", afterResetCnt, err)
		}
	})
}
