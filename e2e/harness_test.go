package e2e

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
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
	_ "github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

const (
	defaultPGDSN    = "postgres://deform:deform@127.0.0.1:15432/deform_e2e?sslmode=disable"
	defaultPG18DSN  = "postgres://deform:deform@127.0.0.1:15433/deform_e2e?sslmode=disable"
	defaultMySQLDSN = "deform:deform@tcp(127.0.0.1:13306)/deform_e2e?parseTime=true&loc=UTC&charset=utf8mb4&collation=utf8mb4_unicode_ci&multiStatements=false"
)

type TargetKind string

const (
	TargetPostgresStdlib TargetKind = "postgres-stdlib"
	TargetPostgresPGX    TargetKind = "postgres-pgx"
	TargetPG17Stdlib     TargetKind = "pg17-stdlib"
	TargetPG17PGX        TargetKind = "pg17-pgx"
	TargetPG18Stdlib     TargetKind = "pg18-stdlib"
	TargetPG18PGX        TargetKind = "pg18-pgx"
	TargetMySQL          TargetKind = "mysql"
	TargetSQLite         TargetKind = "sqlite"
)

type TargetEnv struct {
	Kind    TargetKind
	Dialect dialect.Dialect
	Client  *deform.Client
	SQLDB   *sql.DB
	PGXPool *pgxpool.Pool
	Major   int
}

func (e *TargetEnv) IsPostgres() bool {
	return e.Kind == TargetPostgresStdlib || e.Kind == TargetPostgresPGX ||
		e.Kind == TargetPG17Stdlib || e.Kind == TargetPG17PGX ||
		e.Kind == TargetPG18Stdlib || e.Kind == TargetPG18PGX
}
func (e *TargetEnv) IsMySQL() bool  { return e.Kind == TargetMySQL }
func (e *TargetEnv) IsSQLite() bool { return e.Kind == TargetSQLite }

func (e *TargetEnv) NewClient(d dialect.Dialect, opts ...deform.ClientOption) *deform.Client {
	if e.PGXPool != nil {
		return deform.NewClient(pgxdeform.NewAdapter(e.PGXPool), d, opts...)
	}
	return deform.NewSQLClient(e.SQLDB, d, opts...)
}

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
		t.Fatalf("%s ExecRawDDL(%q): %v", e.Kind, query, err)
	}
}

func (e *TargetEnv) ExecRaw(t *testing.T, query string, args ...any) int64 {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if e.PGXPool != nil {
		tag, err := e.PGXPool.Exec(ctx, query, args...)
		if err != nil {
			t.Fatalf("%s ExecRaw(%q): %v", e.Kind, query, err)
		}
		return tag.RowsAffected()
	}
	res, err := e.SQLDB.ExecContext(ctx, query, args...)
	if err != nil {
		t.Fatalf("%s ExecRaw(%q): %v", e.Kind, query, err)
	}
	n, _ := res.RowsAffected()
	return n
}

func (e *TargetEnv) CleanupDropTable(t *testing.T, name string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		q := `DROP TABLE IF EXISTS "` + name + `"`
		if e.IsMySQL() {
			q = "DROP TABLE IF EXISTS `" + name + "`"
		}
		if e.PGXPool != nil {
			_, _ = e.PGXPool.Exec(ctx, q)
		} else if e.SQLDB != nil {
			_, _ = e.SQLDB.ExecContext(ctx, q)
		}
	})
}

// Shared v2 domain models.
type tenantsTable struct {
	deform.Meta `table:"tenants"`
	ID          deform.Col[int64]  `db:"id,pk,auto"`
	Slug        deform.Col[string] `db:"slug,mysql:varchar(64)"`
	Name        deform.Col[string] `db:"name,mysql:varchar(128)"`
	SlugUniq    deform.Unique      `name:"uq_tenants_slug"`
}

func (t tenantsTable) DefineTable(d *deform.TableDef) {
	d.Unique(t.SlugUniq, t.Slug)
}

type usersTable struct {
	deform.Meta `table:"users"`
	ID          deform.Col[int64]              `db:"id,pk,auto"`
	TenantID    deform.Col[int64]              `db:"tenant_id"`
	Email       deform.Col[string]             `db:"email,mysql:varchar(255)"`
	Name        deform.Col[string]             `db:"name,mysql:varchar(128)"`
	Balance     deform.Col[int64]              `db:"balance"`
	Note        deform.NullCol[string]         `db:"note,mysql:varchar(255)"`
	Doc         deform.JSONCol[map[string]any] `db:"doc"`
	CreatedAt   deform.Col[time.Time]          `db:"created_at"`
	EmailUniq   deform.Unique                  `name:"uq_users_email"`
	TenantFK    deform.ForeignKey              `name:"fk_users_tenant"`
}

func (t usersTable) DefineTable(d *deform.TableDef) {
	d.Unique(t.EmailUniq, t.Email)
	d.ForeignKey(t.TenantFK, t.TenantID).References(Tenants.ID)
}

type ordersTable struct {
	deform.Meta `table:"orders"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	UserID      deform.Col[int64]     `db:"user_id"`
	Amount      deform.Col[int64]     `db:"amount"`
	Status      deform.Col[string]    `db:"status,mysql:varchar(32)"`
	DueDate     deform.Col[time.Time] `db:"due_date,type:date"`
	CreatedAt   deform.Col[time.Time] `db:"created_at"`
	UserFK      deform.ForeignKey     `name:"fk_orders_user"`
}

func (t ordersTable) DefineTable(d *deform.TableDef) {
	d.ForeignKey(t.UserFK, t.UserID).References(Users.ID)
}

type jobsTable struct {
	deform.Meta `table:"jobs"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	Priority    deform.Col[int64]      `db:"priority"`
	Payload     deform.NullCol[string] `db:"payload,mysql:varchar(255)"`
}

var (
	Tenants = deform.NewTable(tenantsTable{})
	Users   = deform.NewTable(usersTable{})
	Orders  = deform.NewTable(ordersTable{})
	Jobs    = deform.NewTable(jobsTable{})
)

func (e *TargetEnv) EnsureSchema(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	if err := e.Client.CreateAll(Tenants, Users, Orders, Jobs).IfNotExists().Exec(ctx); err != nil {
		t.Fatalf("%s EnsureSchema CreateAll failed: %v", e.Kind, err)
	}
}

func (e *TargetEnv) ResetTables(t *testing.T) {
	t.Helper()
	e.EnsureSchema(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	switch {
	case e.IsPostgres():
		q := `TRUNCATE TABLE "orders", "users", "jobs", "tenants" RESTART IDENTITY CASCADE`
		if e.PGXPool != nil {
			_, err := e.PGXPool.Exec(ctx, q)
			if err != nil {
				t.Fatalf("%s ResetTables: %v", e.Kind, err)
			}
		} else {
			if _, err := e.SQLDB.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s ResetTables: %v", e.Kind, err)
			}
		}
	case e.IsMySQL():
		conn, err := e.SQLDB.Conn(ctx)
		if err != nil {
			t.Fatalf("mysql ResetTables conn: %v", err)
		}
		defer conn.Close()
		_, _ = conn.ExecContext(ctx, "SET FOREIGN_KEY_CHECKS = 0")
		defer func() { _, _ = conn.ExecContext(context.Background(), "SET FOREIGN_KEY_CHECKS = 1") }()
		for _, tbl := range []string{"orders", "users", "jobs", "tenants"} {
			if _, err := conn.ExecContext(ctx, "TRUNCATE TABLE `"+tbl+"`"); err != nil {
				t.Fatalf("mysql TRUNCATE %s: %v", tbl, err)
			}
		}
	case e.IsSQLite():
		conn, err := e.SQLDB.Conn(ctx)
		if err != nil {
			t.Fatalf("sqlite ResetTables conn: %v", err)
		}
		defer conn.Close()
		_, _ = conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF")
		defer func() { _, _ = conn.ExecContext(context.Background(), "PRAGMA foreign_keys = ON") }()
		for _, tbl := range []string{"orders", "users", "jobs", "tenants"} {
			if _, err := conn.ExecContext(ctx, `DELETE FROM "`+tbl+`"`); err != nil {
				t.Fatalf("sqlite DELETE %s: %v", tbl, err)
			}
		}
		_, _ = conn.ExecContext(ctx, `DELETE FROM "sqlite_sequence"`)
	}
}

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

func pg18DSN() string {
	if v := strings.TrimSpace(os.Getenv("DEFORM_E2E_PG18_DSN")); v != "" {
		return v
	}
	return defaultPG18DSN
}

func mysqlDSN() string {
	if v := strings.TrimSpace(os.Getenv("DEFORM_E2E_MYSQL_DSN")); v != "" {
		return v
	}
	return defaultMySQLDSN
}

func mysqlRollbackOnDSN() string {
	return strings.TrimSpace(os.Getenv("DEFORM_E2E_MYSQL_ROLLBACK_ON_DSN"))
}

var targetGroups = map[string][]TargetKind{
	"postgres": {TargetPostgresStdlib, TargetPostgresPGX},
	"pg17":     {TargetPG17Stdlib, TargetPG17PGX},
	"pg18":     {TargetPG18Stdlib, TargetPG18PGX},
	"mysql":    {TargetMySQL},
	"sqlite":   {TargetSQLite},
}

func selectedTargets() map[TargetKind]bool {
	v := strings.TrimSpace(os.Getenv("DEFORM_E2E_TARGETS"))
	if v == "" {
		return nil
	}
	m := map[TargetKind]bool{}
	for name := range strings.SplitSeq(v, ",") {
		for _, k := range targetGroups[strings.TrimSpace(name)] {
			m[k] = true
		}
	}
	return m
}

var (
	pgMu    sync.Mutex
	mysqlMu sync.Mutex
)

func openPGEnv(t *testing.T, kind TargetKind, dsn string, usePGX bool, wantMajor int) *TargetEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var sqlDB *sql.DB
	var pool *pgxpool.Pool
	var err error
	var verStr string
	if usePGX {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err != nil {
			if requireDocker() {
				t.Fatalf("%s parse DSN: %v", kind, err)
			}
			t.Skipf("%s parse DSN: %v", kind, err)
		}
		cfg.MaxConns = 6
		pool, err = pgxpool.NewWithConfig(ctx, cfg)
		if err != nil || pool.Ping(ctx) != nil {
			if pool != nil {
				pool.Close()
			}
			if requireDocker() {
				t.Fatalf("%s unreachable: %v", kind, err)
			}
			t.Skipf("%s unreachable", kind)
		}
		t.Cleanup(pool.Close)
		err = pool.QueryRow(ctx, "SHOW server_version_num").Scan(&verStr)
	} else {
		sqlDB, err = sql.Open("pgx", dsn)
		if err == nil {
			sqlDB.SetMaxOpenConns(6)
			err = sqlDB.PingContext(ctx)
		}
		if err != nil {
			if sqlDB != nil {
				_ = sqlDB.Close()
			}
			if requireDocker() {
				t.Fatalf("%s unreachable: %v", kind, err)
			}
			t.Skipf("%s unreachable: %v", kind, err)
		}
		t.Cleanup(func() { _ = sqlDB.Close() })
		err = sqlDB.QueryRowContext(ctx, "SHOW server_version_num").Scan(&verStr)
	}
	major := 17
	if err == nil {
		if vn, e := strconv.Atoi(strings.TrimSpace(verStr)); e == nil {
			major = vn / 10000
		}
	}
	if wantMajor > 0 && major != wantMajor {
		t.Fatalf("%s server major = %d, want %d", kind, major, wantMajor)
	}
	d := postgres.New()
	var client *deform.Client
	if usePGX {
		client = deform.NewClient(pgxdeform.NewAdapter(pool), d)
	} else {
		client = deform.NewSQLClient(sqlDB, d)
	}
	return &TargetEnv{Kind: kind, Dialect: d, Client: client, SQLDB: sqlDB, PGXPool: pool, Major: major}
}

func openMySQLEnv(t *testing.T, dsn string, loc *time.Location) *TargetEnv {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err == nil {
		db.SetMaxOpenConns(6)
		err = db.PingContext(ctx)
	}
	if err != nil {
		if db != nil {
			_ = db.Close()
		}
		if requireDocker() {
			t.Fatalf("mysql unreachable: %v", err)
		}
		t.Skipf("mysql unreachable: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var opts []mysql.Option
	if loc != nil {
		opts = append(opts, mysql.WithLocation(loc))
	}
	d := mysql.New(opts...)
	return &TargetEnv{Kind: TargetMySQL, Dialect: d, Client: deform.NewSQLClient(db, d), SQLDB: db}
}

func openSQLiteEnv(t *testing.T) *TargetEnv {
	t.Helper()
	path := filepath.Join(t.TempDir(), "e2e.db")
	dsn := "file:" + path + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatalf("sqlite open: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	d := sqlite.New()
	return &TargetEnv{Kind: TargetSQLite, Dialect: d, Client: deform.NewSQLClient(db, d), SQLDB: db}
}

func setupTargetEnv(t *testing.T, kind TargetKind) *TargetEnv {
	t.Helper()
	sel := selectedTargets()
	if sel != nil && !sel[kind] {
		t.Skipf("%s not in DEFORM_E2E_TARGETS", kind)
	}
	var env *TargetEnv
	switch kind {
	case TargetPostgresStdlib:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, postgresDSN(), false, 0)
	case TargetPostgresPGX:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, postgresDSN(), true, 0)
	case TargetPG17Stdlib:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, postgresDSN(), false, 17)
	case TargetPG17PGX:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, postgresDSN(), true, 17)
	case TargetPG18Stdlib:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, pg18DSN(), false, 18)
	case TargetPG18PGX:
		pgMu.Lock()
		t.Cleanup(pgMu.Unlock)
		env = openPGEnv(t, kind, pg18DSN(), true, 18)
	case TargetMySQL:
		mysqlMu.Lock()
		t.Cleanup(mysqlMu.Unlock)
		env = openMySQLEnv(t, mysqlDSN(), time.UTC)
	case TargetSQLite:
		env = openSQLiteEnv(t)
	default:
		t.Fatalf("unknown target kind %q", kind)
	}
	env.ResetTables(t)
	return env
}

func forEachTarget(t *testing.T, fn func(t *testing.T, env *TargetEnv)) {
	t.Helper()
	for _, kind := range []TargetKind{TargetPostgresStdlib, TargetPostgresPGX, TargetMySQL, TargetSQLite} {
		t.Run(string(kind), func(t *testing.T) {
			env := setupTargetEnv(t, kind)
			fn(t, env)
		})
	}
}
