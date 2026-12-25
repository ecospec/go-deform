package main

import (
	"database/sql"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func repoRootDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Dir(wd)
}

// compileAndVerifyModels compiles generated models.go against the local go-deform module
// and executes a harness binary that forces package init (NewTable / checkDefinition) and CreateTable ToSQL.
func compileAndVerifyModels(t *testing.T, modelsSrc []byte, dialectImport, dialectNewExpr string, createTableExprs []string) {
	t.Helper()
	root := repoRootDir(t)
	tmp := t.TempDir()

	goMod := "module example.com/genverify\n\ngo 1.27\n\nrequire github.com/ecospec/go-deform v0.0.0\n\nreplace github.com/ecospec/go-deform => " + filepath.ToSlash(root) + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	modelsDir := filepath.Join(tmp, "models")
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelsDir, "models.go"), modelsSrc, 0o644); err != nil {
		t.Fatal(err)
	}

	var mainBuf strings.Builder
	mainBuf.WriteString("package main\n\nimport (\n")
	if len(createTableExprs) > 0 {
		mainBuf.WriteString("\t\"fmt\"\n")
		mainBuf.WriteString("\t\"github.com/ecospec/go-deform\"\n")
		mainBuf.WriteString("\t" + dialectImport + "\n")
		mainBuf.WriteString("\t\"example.com/genverify/models\"\n")
	} else {
		mainBuf.WriteString("\t_ \"example.com/genverify/models\"\n")
	}
	mainBuf.WriteString(")\n\nfunc main() {\n")
	if len(createTableExprs) > 0 {
		mainBuf.WriteString("\tb := deform.NewBuilder(" + dialectNewExpr + ")\n")
		mainBuf.WriteString("\tstmts, err := b.CreateAll(" + strings.Join(createTableExprs, ", ") + ").Statements()\n")
		mainBuf.WriteString("\tif err != nil {\n")
		mainBuf.WriteString("\t\tpanic(fmt.Errorf(\"CreateAll: %w\", err))\n")
		mainBuf.WriteString("\t} else if len(stmts) == 0 {\n")
		mainBuf.WriteString("\t\tpanic(\"empty CreateAll statements\")\n")
		mainBuf.WriteString("\t}\n")
	}
	mainBuf.WriteString("}\n")
	if err := os.WriteFile(filepath.Join(tmp, "main.go"), []byte(mainBuf.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("go", "run", ".")
	cmd.Dir = tmp
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("generated code failed to compile or run: %v\noutput:\n%s\ngenerated models.go:\n%s", err, out, modelsSrc)
	}
}

func TestDeformgenSQLiteAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sample.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE customers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			email TEXT NOT NULL UNIQUE,
			parent_id INTEGER REFERENCES customers(id) ON DELETE SET NULL,
			profile TEXT,
			avatar BLOB
		);
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			customer_id INTEGER NOT NULL REFERENCES customers(id) ON DELETE CASCADE,
			code TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'closed')),
			amount INTEGER NOT NULL CHECK ((amount + 0) >= 0),
			unit_price REAL NOT NULL DEFAULT 0.0,
			total REAL GENERATED ALWAYS AS (amount * unit_price) STORED,
			payload JSON,
			note TEXT,
			created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
		);
		CREATE INDEX idx_orders_created ON orders (created_at);
		CREATE UNIQUE INDEX idx_orders_open_code ON orders (code) WHERE status = 'open';
	`)
	if err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "models.go")
	if err := run("sqlite", "", outPath, "models", dbPath); err != nil {
		t.Fatalf("run sqlite: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"type OrdersRow struct",
		"type OrdersTable struct",
		`table:"orders"`,
		`db:"id,pk,auto"`,
		"NullCol[string]",
		"*deform.RawJSON",
		"*[]byte",
		"float64",
		"d.DefaultExpr(",
		"d.Generated(",
		"d.ForeignKey(",
		".OnDelete(deform.Cascade)",
		"d.Index(t.IdxOrdersOpenCode, t.Code).Unique().Where(",
		"d.Check(",
		"TODO: review",
		"var Orders = deform.NewTable(OrdersTable{})",
		"func ReadOrders(r *deform.Row) OrdersRow",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated code missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "sqlite_autoindex_") {
		t.Errorf("generated code leaked reserved sqlite_autoindex_ constraint name:\n%s", text)
	}

	// Refuse overwriting existing file.
	if err := run("sqlite", "", outPath, "models", dbPath); err == nil {
		t.Fatal("expected error when output file already exists")
	}

	// Verify generated code actually compiles, passes NewTable validation, and renders valid SQLite DDL!
	compileAndVerifyModels(t, data,
		`"github.com/ecospec/go-deform/dialect/sqlite"`,
		"sqlite.New()",
		[]string{"models.Customers", "models.Orders"},
	)
}

func TestDeformgenMySQLAndPostgresCodegenAndCycles(t *testing.T) {
	// 1. Empty schema (0 tables, 0 enums) must compile cleanly without unused imports.
	emptySrc, err := generateCode("postgres", "models", nil, nil)
	if err != nil {
		t.Fatalf("generateCode empty: %v", err)
	}
	formattedEmpty, err := format.Source(emptySrc)
	if err != nil {
		t.Fatalf("format empty: %v", err)
	}
	compileAndVerifyModels(t, formattedEmpty, "", "", nil)

	// 2. MySQL codegen: inline UNIQUE with same name as column ("code"), DEFAULT_GENERATED vs unquoted literal default,
	// TINYINT(1), BIGINT UNSIGNED, BLOB, JSON nullable, composite PK, ForeignKey, Check, functional Index.
	mysqlTables := []tableSchema{
		{
			Name: "accounts",
			Columns: []columnSchema{
				{Name: "id", SQLType: "bigint unsigned", GoType: "uint64", PK: true, Auto: true},
				{Name: "code", SQLType: "varchar(64)", GoType: "string", ExplicitTag: true, Default: sql.NullString{String: "std", Valid: true}, DefaultIsLit: true},
				{Name: "active", SQLType: "tinyint(1)", GoType: "bool", Default: sql.NullString{String: "1", Valid: true}, DefaultIsLit: true},
				{Name: "avatar", SQLType: "blob", GoType: "[]byte", ExplicitTag: true, Nullable: true},
				{Name: "meta", SQLType: "json", GoType: "deform.RawJSON", Nullable: true},
				{Name: "created_at", SQLType: "datetime(6)", GoType: "time.Time", Default: sql.NullString{String: "CURRENT_TIMESTAMP(6)", Valid: true}, DefaultIsLit: false},
			},
			PrimaryKey: []string{"id"},
			Uniques:    []keySchema{{Name: "code", Columns: []string{"code"}, Unique: true}},
			Indexes:    []keySchema{{Name: "idx_lower_code", Columns: []string{"(lower(`code`))"}}},
			Checks:     []checkSchema{{Name: "chk_code_nonempty", Expr: "(`code` <> '')"}},
		},
		{
			Name: "account_members",
			Columns: []columnSchema{
				{Name: "account_id", SQLType: "bigint unsigned", GoType: "uint64", PK: true},
				{Name: "member_no", SQLType: "int unsigned", GoType: "uint32", PK: true},
			},
			PrimaryKey: []string{"account_id", "member_no"},
			ForeignKeys: []fkSchema{
				{Name: "fk_member_account", Columns: []string{"account_id"}, RefTable: "accounts", RefColumns: []string{"id"}, OnDelete: "CASCADE", OnUpdate: "RESTRICT"},
			},
		},
	}
	mysqlRaw, err := generateCode("mysql", "models", nil, mysqlTables)
	if err != nil {
		t.Fatalf("generateCode mysql: %v", err)
	}
	mysqlFmt, err := format.Source(mysqlRaw)
	if err != nil {
		t.Fatalf("format mysql: %v\n%s", err, mysqlRaw)
	}
	compileAndVerifyModels(t, mysqlFmt,
		`"github.com/ecospec/go-deform/dialect/mysql"`,
		"mysql.New()",
		[]string{"models.Accounts", "models.AccountMembers"},
	)

	// 3. PostgreSQL codegen with cyclic Foreign Keys (departments <-> employees) + enum + JSONB ? operator in CHECK + custom inet type.
	pgEnums := []enumSchema{
		{Name: "emp_role", Labels: []string{"staff", "lead"}},
	}
	pgTables := []tableSchema{
		{
			Schema: "app",
			Name:   "departments",
			Columns: []columnSchema{
				{Name: "id", SQLType: "bigint", GoType: "int64", PK: true, Auto: true},
				{Name: "lead_id", SQLType: "bigint", GoType: "int64", Nullable: true},
			},
			PrimaryKey: []string{"id"},
			ForeignKeys: []fkSchema{
				{Name: "fk_dept_lead", Columns: []string{"lead_id"}, RefTable: "employees", RefColumns: []string{"id"}, OnDelete: "SET NULL"},
			},
		},
		{
			Schema: "app",
			Name:   "employees",
			Columns: []columnSchema{
				{Name: "id", SQLType: "bigint", GoType: "int64", PK: true, Auto: true},
				{Name: "dept_id", SQLType: "bigint", GoType: "int64"},
				{Name: "role", SQLType: "emp_role", EnumName: "emp_role", GoType: "EmpRole"},
				{Name: "login_ip", SQLType: "inet", GoType: "string", ExplicitTag: true, Nullable: true},
				{Name: "attrs", SQLType: "jsonb", GoType: "deform.RawJSON", Nullable: true},
			},
			PrimaryKey: []string{"id"},
			ForeignKeys: []fkSchema{
				{Name: "fk_emp_dept", Columns: []string{"dept_id"}, RefTable: "departments", RefColumns: []string{"id"}, OnDelete: "CASCADE"},
			},
			Checks: []checkSchema{
				{Name: "chk_attrs_key", Expr: "attrs IS NULL OR attrs ? 'v'"},
			},
		},
	}
	pgRaw, err := generateCode("postgres", "models", pgEnums, pgTables)
	if err != nil {
		t.Fatalf("generateCode postgres: %v", err)
	}
	pgFmt, err := format.Source(pgRaw)
	if err != nil {
		t.Fatalf("format postgres: %v\n%s", err, pgRaw)
	}
	compileAndVerifyModels(t, pgFmt,
		`"github.com/ecospec/go-deform/dialect/postgres"`,
		"postgres.New()",
		[]string{"models.Departments", "models.Employees"},
	)
}
