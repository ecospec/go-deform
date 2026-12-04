package dialect_test

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
	"unique"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
)

func TestDialect_PlaceholdersAndSchemaModes(t *testing.T) {
	for _, tt := range []struct {
		name string
		d    dialect.Dialect
		want string
	}{
		{"postgres", postgres.New(), `"auth"."users" AS "u" WHERE id = $1 AND active = $2`},
		{"mysql_ignore", mysql.New(), "`users` AS `u` WHERE id = ? AND active = ?"},
		{"mysql_database", mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)), "`auth`.`users` AS `u` WHERE id = ? AND active = ?"},
		{"mysql_prefix", mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)), "`auth_users` AS `u` WHERE id = ? AND active = ?"},
		{"sqlite_ignore", sqlite.New(), `"users" AS "u" WHERE id = ? AND active = ?`},
		{"sqlite_attached", sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)), `"auth"."users" AS "u" WHERE id = ? AND active = ?`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertSQL(t, tt.d, ast.NodeFunc(func(w *ast.Writer) error {
				w.Dialect().WriteTableRef(w, "auth", "users", "u")
				w.WriteString(" WHERE id = ")
				w.AddArg(42)
				w.WriteString(" AND active = ")
				w.AddArg(false)
				return nil
			}), tt.want, []any{42, false})
		})
	}
}

func TestDialect_QuoteIdentEscaping(t *testing.T) {
	for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
		t.Run(d.Name(), func(t *testing.T) {
			want := "\"a\"\"b`c\""
			if d.Name() == "mysql" {
				want = "`a\"b``c`"
			}
			assertSQL(t, d, ast.NodeFunc(func(w *ast.Writer) error {
				d.WriteIdent(w, "a\"b`c")
				return nil
			}), want, nil)
		})
	}
}

func TestDialect_Capabilities(t *testing.T) {
	for _, tt := range []struct {
		d                                             dialect.Dialect
		name                                          string
		returning, deleteUsing, filter, ilike, legacy bool
	}{
		{postgres.New(), "postgresql", true, true, true, true, false},
		{mysql.New(), "mysql", false, true, false, false, false},
		{mysql.New(mysql.WithLegacyValuesFunc()), "mysql", false, true, false, false, true},
		{sqlite.New(), "sqlite", true, false, true, false, false},
	} {
		if tt.d.Name() != tt.name || tt.d.SupportsReturning() != tt.returning || tt.d.SupportsDeleteUsing() != tt.deleteUsing || tt.d.SupportsFilterClause() != tt.filter || tt.d.SupportsILike() != tt.ilike || tt.d.MySQLUseLegacyValues() != tt.legacy {
			t.Fatalf("capability mismatch: %+v", tt)
		}
	}
}

func TestDialect_JSONPath(t *testing.T) {
	for _, tt := range []struct {
		kind       ast.JSONValueKind
		pg, my, sq string
	}{
		{ast.JSONText, `(payload #>> '{a,b}')`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(payload, '$.a.b')) = 'NULL' THEN NULL ELSE JSON_UNQUOTE(JSON_EXTRACT(payload, '$.a.b')) END)", "CAST(json_extract(payload, '$.a.b') AS TEXT)"},
		{ast.JSONInt, `(payload #>> '{a,b}')::bigint`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(payload, '$.a.b')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload, '$.a.b')) AS SIGNED) END)", "CAST(json_extract(payload, '$.a.b') AS INTEGER)"},
		{ast.JSONFloat, `(payload #>> '{a,b}')::double precision`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(payload, '$.a.b')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(payload, '$.a.b')) AS DOUBLE) END)", "CAST(json_extract(payload, '$.a.b') AS REAL)"},
		{ast.JSONBool, `(payload #>> '{a,b}')::boolean`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(payload, '$.a.b')) = 'NULL' THEN NULL ELSE CAST(JSON_EXTRACT(payload, '$.a.b') AS SIGNED) END)", "CAST(json_extract(payload, '$.a.b') AS INTEGER)"},
		{ast.JSONRaw, `(payload #> '{a,b}')`, "JSON_EXTRACT(payload, '$.a.b')", "(payload -> '$.a.b')"},
	} {
		for _, dt := range []struct {
			d    dialect.Dialect
			want string
		}{
			{postgres.New(), tt.pg}, {mysql.New(), tt.my}, {sqlite.New(), tt.sq},
		} {
			t.Run(fmt.Sprintf("%s/%d", dt.d.Name(), tt.kind), func(t *testing.T) {
				assertSQL(t, dt.d, ast.NodeFunc(func(w *ast.Writer) error {
					return dt.d.WriteJSONPath(w, literal("payload"), "$.a.b", tt.kind)
				}), dt.want, nil)
			})
		}
	}
}

func TestDialect_JSONPathRejectsUnsupportedSyntax(t *testing.T) {
	for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
		for _, path := range []string{"", "a.b", "$.", "$.a..b", "$.a[0]", "$.a'b", "$.a\\b", "$.123", "$.a.1b"} {
			_, _, err := ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error {
				return d.WriteJSONPath(w, literal("payload"), path, ast.JSONText)
			}))
			if !errors.Is(err, ast.ErrUnsupportedByDialect) {
				t.Fatalf("%s %q: %v", d.Name(), path, err)
			}
		}
		_, _, err := ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error {
			return d.WriteJSONPath(w, literal("payload"), "$.a", ast.JSONValueKind(255))
		}))
		if !errors.Is(err, ast.ErrUnsupportedByDialect) {
			t.Fatalf("%s invalid kind: %v", d.Name(), err)
		}
	}
}

func TestDialect_PostgresJSONNullKey(t *testing.T) {
	for _, tt := range []struct{ path, want string }{
		{"$.null", `(payload #>> '{"null"}')`},
		{"$.a.NuLl", `(payload #>> '{a,"NuLl"}')`},
	} {
		assertSQL(t, postgres.New(), ast.NodeFunc(func(w *ast.Writer) error {
			return w.Dialect().WriteJSONPath(w, literal("payload"), tt.path, ast.JSONText)
		}), tt.want, nil)
	}
}

func TestDialect_ColumnReferencesCaseInsensitiveCollision(t *testing.T) {
	assertSQL(t, sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)), ast.NodeFunc(func(w *ast.Writer) error {
		main := ast.TableIdent{Schema: "main", Name: "users"}
		audit := ast.TableIdent{Schema: "audit", Name: "Users"}
		w.RegisterTable(main)
		w.RegisterTable(audit)
		w.WriteColumnRef(main, "id")
		w.WriteString(", ")
		w.WriteColumnRef(audit, "id")
		return nil
	}), `"main"."users"."id", "audit"."Users"."id"`, nil)
}

func TestDialect_JSONContains(t *testing.T) {
	for _, tt := range []struct {
		d    dialect.Dialect
		want string
	}{
		{postgres.New(), "(payload @> $1)"}, {mysql.New(), "JSON_CONTAINS(payload, ?)"},
	} {
		assertSQL(t, tt.d, ast.NodeFunc(func(w *ast.Writer) error {
			return tt.d.WriteJSONContains(w, literal("payload"), struct {
				Active bool `json:"active"`
			}{true})
		}), tt.want, []any{`{"active":true}`})
		_, _, err := ast.Compile(tt.d, ast.NodeFunc(func(w *ast.Writer) error {
			return tt.d.WriteJSONContains(w, literal("payload"), make(chan int))
		}))
		if err == nil {
			t.Fatalf("%s swallowed JSON marshal error", tt.d.Name())
		}
	}
	sql, args, err := ast.Compile(sqlite.New(), ast.NodeFunc(func(w *ast.Writer) error {
		return w.Dialect().WriteJSONContains(w, literal("payload"), true)
	}))
	if !errors.Is(err, ast.ErrUnsupportedByDialect) || !errors.Is(err, deform.ErrUnsupportedByDialect) || sql != "" || args != nil {
		t.Fatalf("sqlite unsupported: %q %v %v", sql, args, err)
	}
}

func TestDialect_ColumnReferences(t *testing.T) {
	for _, tt := range []struct {
		name string
		d    dialect.Dialect
		want string
	}{
		{"postgres", postgres.New(), `"auth"."users"."id", "audit"."users"."id", "u"."id", "orders"."id"`},
		{"mysql_ignore", mysql.New(), "`users`.`id`, `users`.`id`, `u`.`id`, `orders`.`id`"},
		{"mysql_database", mysql.New(mysql.WithSchemaMode(mysql.SchemaAsDatabase)), "`auth`.`users`.`id`, `audit`.`users`.`id`, `u`.`id`, `orders`.`id`"},
		{"mysql_prefix", mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)), "`auth_users`.`id`, `audit_users`.`id`, `u`.`id`, `auth_orders`.`id`"},
		{"sqlite_ignore", sqlite.New(), `"users"."id", "users"."id", "u"."id", "orders"."id"`},
		{"sqlite_attached", sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)), `"auth"."users"."id", "audit"."users"."id", "u"."id", "orders"."id"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertSQL(t, tt.d, ast.NodeFunc(func(w *ast.Writer) error {
				tables := []ast.TableIdent{{Schema: "auth", Name: "users"}, {Schema: "audit", Name: "users"}, {Schema: "third", Name: "users", Alias: "u"}, {Schema: "auth", Name: "orders"}}
				for _, table := range tables {
					w.RegisterTable(unique.Make(table).Value())
				}
				for i, table := range tables {
					if i > 0 {
						w.WriteString(", ")
					}
					w.WriteColumnRef(table, "id")
				}
				return nil
			}), tt.want, nil)
		})
	}
	// Repeated registrations and aliased tables must not create false collisions.
	assertSQL(t, postgres.New(), ast.NodeFunc(func(w *ast.Writer) error {
		table := ast.TableIdent{Schema: "auth", Name: "users"}
		w.RegisterTable(table)
		w.RegisterTable(table)
		w.RegisterTable(ast.TableIdent{Schema: "other", Name: "users", Alias: "u"})
		w.WriteColumnRef(table, "id")
		return nil
	}), `"users"."id"`, nil)
}

func TestWriter_SchemaOverride(t *testing.T) {
	for _, tt := range []struct {
		d    dialect.Dialect
		want string
	}{
		{postgres.New(), `"tenant"."users" "explicit"."users" "tenant"."users"."id" "explicit"."users"."id"`},
		{mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)), "`tenant_users` `explicit_users` `tenant_users`.`id` `explicit_users`.`id`"},
		{sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached)), `"tenant"."users" "explicit"."users" "tenant"."users"."id" "explicit"."users"."id"`},
	} {
		sql, args, err := ast.CompileWithSchema(tt.d, "tenant", ast.NodeFunc(func(w *ast.Writer) error {
			implicit := ast.TableIdent{Schema: "auth", Name: "users"}
			explicit := ast.TableIdent{Schema: "explicit", Name: "users", SchemaExplicit: true}
			w.RegisterTable(implicit)
			w.RegisterTable(explicit)
			w.WriteTableIdent(implicit)
			w.WriteString(" ")
			w.WriteTableIdent(explicit)
			w.WriteString(" ")
			w.WriteColumnRef(implicit, "id")
			w.WriteString(" ")
			w.WriteColumnRef(explicit, "id")
			return nil
		}))
		if err != nil || sql != tt.want || len(args) != 0 {
			t.Fatalf("%s: %q %v %v", tt.d.Name(), sql, args, err)
		}
	}
}

func TestWriter_CompileIsolation(t *testing.T) {
	d := postgres.New()
	firstSQL, firstArgs, err := ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error {
		w.AddArg("kept")
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 24 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for range 20 {
				assertSQL(t, d, ast.NodeFunc(func(w *ast.Writer) error {
					w.AddArg(i)
					return nil
				}), "$1", []any{i})
			}
		})
	}
	t.Cleanup(func() {
		if firstSQL != "$1" || !slices.Equal(firstArgs, []any{"kept"}) {
			t.Fatalf("pooled result was overwritten: %q %v", firstSQL, firstArgs)
		}
	})
	_, _, err = ast.CompileWithSchema(d, "old", ast.NodeFunc(func(w *ast.Writer) error {
		w.RegisterTable(ast.TableIdent{Schema: "a", Name: "users"})
		w.RegisterTable(ast.TableIdent{Schema: "b", Name: "users"})
		w.WriteString(strings.Repeat("x", 65537))
		w.AddArg("discard")
		return errors.New("broken node")
	}))
	if err == nil {
		t.Fatal("compile swallowed node error")
	}
	assertSQL(t, d, ast.NodeFunc(func(w *ast.Writer) error {
		w.Dialect().WriteTableRef(w, "", "users", "")
		w.WriteByte(' ')
		w.WriteColumnRef(ast.TableIdent{Name: "users"}, "id")
		w.WriteByte(' ')
		w.AddArg(1)
		return nil
	}), `"users" "users"."id" $1`, []any{1})
}

func TestDialect_JSONColumnErrors(t *testing.T) {
	want := errors.New("column failed")
	col := ast.NodeFunc(func(*ast.Writer) error { return want })
	for _, d := range []dialect.Dialect{postgres.New(), mysql.New(), sqlite.New()} {
		_, _, err := ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error { return d.WriteJSONPath(w, col, "$.a", ast.JSONText) }))
		if !errors.Is(err, want) {
			t.Fatalf("%s path error: %v", d.Name(), err)
		}
		if d.Name() != "sqlite" {
			_, _, err = ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error { return d.WriteJSONContains(w, col, true) }))
			if !errors.Is(err, want) {
				t.Fatalf("%s contains error: %v", d.Name(), err)
			}
		}
	}
}

func TestCloneSlice_CopyOnWrite(t *testing.T) {
	base := make([]int, 1, 4)
	base[0] = 1
	left := append(ast.CloneSlice(base), 2)
	right := append(ast.CloneSlice(base), 3)
	if !slices.Equal(left, []int{1, 2}) || !slices.Equal(right, []int{1, 3}) || !slices.Equal(base, []int{1}) {
		t.Fatalf("branches share append storage: %v %v %v", base, left, right)
	}
	if ast.CloneSlice([]int(nil)) != nil {
		t.Fatal("nil slice changed")
	}
}

func TestDialect_ThreeTierSchemaPrecedence(t *testing.T) {
	staticTable := ast.TableIdent{Schema: "auth", Name: "users"}
	explicitTable := ast.TableIdent{Schema: "tenant_2", Name: "users", SchemaExplicit: true}
	explicitEmpty := ast.TableIdent{Schema: "", Name: "users", SchemaExplicit: true}

	// Client SchemaOverride overrides static Meta schema, but explicit InSchema wins over SchemaOverride.
	node := ast.NodeFunc(func(w *ast.Writer) error {
		w.WriteTableIdent(staticTable)
		w.WriteString(", ")
		w.WriteTableIdent(explicitTable)
		w.WriteString(", ")
		w.WriteTableIdent(explicitEmpty)
		return nil
	})
	got, _, err := ast.CompileWithSchema(postgres.New(), "tenant_1", node)
	want := `"tenant_1"."users", "tenant_2"."users", "users"`
	if err != nil || got != want {
		t.Fatalf("got %q err=%v, want %q", got, err, want)
	}
}

func literal(sql string) ast.Node {
	return ast.NodeFunc(func(w *ast.Writer) error { w.WriteString(sql); return nil })
}

func assertSQL(t *testing.T, d dialect.Dialect, node ast.Node, want string, wantArgs []any) {
	t.Helper()
	sql, args, err := ast.Compile(d, node)
	if err != nil || sql != want || !slices.Equal(args, wantArgs) {
		t.Fatalf("got %q %v %v; want %q %v", sql, args, err, want, wantArgs)
	}
}

func TestDialect_SQLiteTimeArgNormalization(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*3600)
	ts := time.Date(2026, 5, 6, 15, 4, 5, 123456000, zone)
	want := "2026-05-06 07:04:05.123456"

	dDefault := sqlite.New().(ast.ArgNormalizer)
	if got := dDefault.NormalizeArg(ts); got != want {
		t.Fatalf("NormalizeArg(time) = %#v, want %q", got, want)
	}
	if got := dDefault.NormalizeArg(&ts); got != want {
		t.Fatalf("NormalizeArg(*time) = %#v, want %q", got, want)
	}
	if got := dDefault.NormalizeArg((*time.Time)(nil)); got != nil {
		t.Fatalf("NormalizeArg(nil *time) = %#v, want nil", got)
	}
	if got := dDefault.NormalizeArg(sql.NullTime{Time: ts, Valid: true}); got != want {
		t.Fatalf("NormalizeArg(NullTime valid) = %#v, want %q", got, want)
	}
	if got := dDefault.NormalizeArg(sql.NullTime{}); got != nil {
		t.Fatalf("NormalizeArg(NullTime invalid) = %#v, want nil", got)
	}
	if got := dDefault.NormalizeArg(sql.Null[time.Time]{V: ts, Valid: true}); got != want {
		t.Fatalf("NormalizeArg(Null[Time] valid) = %#v, want %q", got, want)
	}
	if got := dDefault.NormalizeArg(sql.Null[time.Time]{}); got != nil {
		t.Fatalf("NormalizeArg(Null[Time] invalid) = %#v, want nil", got)
	}

	dPreserved := sqlite.New(sqlite.WithPreserveTimeArg()).(ast.ArgNormalizer)
	if got, ok := dPreserved.NormalizeArg(ts).(time.Time); !ok || !got.Equal(ts) {
		t.Fatalf("WithPreserveTimeArg NormalizeArg = %#v, want original time.Time", got)
	}
}
