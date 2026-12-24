// Command deformgen introspects an existing PostgreSQL, MySQL, or SQLite database once
// and emits initial go-deform v2 models, DefineTable constraints, and Row mapper functions.
// It refuses to overwrite an existing output file and reads the connection string exclusively
// from DEFORMGEN_DSN.
package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type tableSchema struct {
	Schema      string
	Name        string
	Columns     []columnSchema
	PrimaryKey  []string
	Uniques     []keySchema
	Indexes     []keySchema
	ForeignKeys []fkSchema
	Checks      []checkSchema
	CreateSQL   string
}

type columnSchema struct {
	Name      string
	SQLType   string
	GoType    string
	Nullable  bool
	PK        bool
	Auto      bool
	Default   sql.NullString
	Generated bool
	EnumName  string
	EnumVals  []string
}

type keySchema struct {
	Name    string
	Columns []string
	Unique  bool
	Where   string
}

type fkSchema struct {
	Name       string
	Columns    []string
	RefTable   string
	RefColumns []string
	OnDelete   string
	OnUpdate   string
}

type checkSchema struct {
	Name string
	Expr string
}

type enumSchema struct {
	Name   string
	Labels []string
}

func main() {
	driver := flag.String("driver", "", "database driver: postgres, mysql, or sqlite")
	schema := flag.String("schema", "", "schema or database name to introspect (default: public for postgres)")
	out := flag.String("out", "", "output Go file path (must not already exist)")
	pkg := flag.String("pkg", "models", "Go package name for the generated file")
	flag.Parse()

	if err := run(*driver, *schema, *out, *pkg, os.Getenv("DEFORMGEN_DSN")); err != nil {
		fmt.Fprintln(os.Stderr, "deformgen:", err)
		os.Exit(1)
	}
}

func run(driverName, schemaName, outPath, pkgName, dsn string) error {
	if driverName == "" || outPath == "" {
		return errors.New("flags -driver and -out are required")
	}
	if dsn == "" {
		return errors.New("DEFORMGEN_DSN environment variable must be set")
	}
	if _, err := os.Stat(outPath); err == nil {
		return fmt.Errorf("output file %q already exists; deformgen never overwrites existing files", outPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	var sqlDriver string
	switch driverName {
	case "postgres", "postgresql", "pgx":
		driverName = "postgres"
		sqlDriver = "pgx"
		if schemaName == "" {
			schemaName = "public"
		}
	case "mysql":
		sqlDriver = "mysql"
	case "sqlite", "sqlite3":
		driverName = "sqlite"
		sqlDriver = "sqlite"
	default:
		return fmt.Errorf("unsupported driver %q (want postgres, mysql, or sqlite)", driverName)
	}

	db, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return err
	}
	defer db.Close()

	ctx := context.Background()
	if err := db.PingContext(ctx); err != nil {
		return err
	}

	var tables []tableSchema
	var enums []enumSchema
	switch driverName {
	case "postgres":
		tables, enums, err = introspectPostgres(ctx, db, schemaName)
	case "mysql":
		tables, err = introspectMySQL(ctx, db, schemaName)
	case "sqlite":
		tables, err = introspectSQLite(ctx, db)
	}
	if err != nil {
		return err
	}

	src, err := generateCode(driverName, pkgName, enums, tables)
	if err != nil {
		return err
	}
	formatted, err := format.Source(src)
	if err != nil {
		return fmt.Errorf("format generated source: %w\n%s", err, src)
	}
	return os.WriteFile(outPath, formatted, 0o644)
}

func introspectPostgres(ctx context.Context, db *sql.DB, schema string) ([]tableSchema, []enumSchema, error) {
	// Enum types in schema.
	enumRows, err := db.QueryContext(ctx, `
		SELECT t.typname, e.enumlabel
		FROM pg_type t
		JOIN pg_namespace n ON n.oid = t.typnamespace
		JOIN pg_enum e ON e.enumtypid = t.oid
		WHERE n.nspname = $1
		ORDER BY t.typname, e.enumsortorder`, schema)
	if err != nil {
		return nil, nil, err
	}
	enumMap := map[string][]string{}
	for enumRows.Next() {
		var name, label string
		if err := enumRows.Scan(&name, &label); err != nil {
			enumRows.Close()
			return nil, nil, err
		}
		enumMap[name] = append(enumMap[name], label)
	}
	enumRows.Close()
	if err := enumRows.Err(); err != nil {
		return nil, nil, err
	}
	var enums []enumSchema
	var enumNames []string
	for name := range enumMap {
		enumNames = append(enumNames, name)
	}
	sort.Strings(enumNames)
	for _, name := range enumNames {
		enums = append(enums, enumSchema{Name: name, Labels: enumMap[name]})
	}

	// Base tables.
	tRows, err := db.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = $1 AND table_type = 'BASE TABLE'
		ORDER BY table_name`, schema)
	if err != nil {
		return nil, nil, err
	}
	var names []string
	for tRows.Next() {
		var n string
		if err := tRows.Scan(&n); err != nil {
			tRows.Close()
			return nil, nil, err
		}
		names = append(names, n)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, nil, err
	}

	var out []tableSchema
	for _, name := range names {
		ts := tableSchema{Schema: schema, Name: name}
		cRows, err := db.QueryContext(ctx, `
			SELECT column_name, data_type, udt_name, is_nullable, column_default, is_identity, is_generated
			FROM information_schema.columns
			WHERE table_schema = $1 AND table_name = $2
			ORDER BY ordinal_position`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		for cRows.Next() {
			var colName, dataType, udtName, isNull, isIdent, isGen string
			var colDef sql.NullString
			if err := cRows.Scan(&colName, &dataType, &udtName, &isNull, &colDef, &isIdent, &isGen); err != nil {
				cRows.Close()
				return nil, nil, err
			}
			sqlType := dataType
			if dataType == "USER-DEFINED" {
				sqlType = udtName
			} else if dataType == "ARRAY" {
				sqlType = strings.TrimPrefix(udtName, "_") + "[]"
			}
			col := columnSchema{
				Name:      colName,
				SQLType:   sqlType,
				Nullable:  isNull == "YES",
				Auto:      isIdent == "YES" || strings.HasPrefix(colDef.String, "nextval("),
				Default:   colDef,
				Generated: isGen == "ALWAYS",
			}
			if labels, isEnum := enumMap[udtName]; isEnum {
				col.EnumName = udtName
				col.EnumVals = labels
				col.GoType = toPascal(udtName)
			} else {
				goType, err := mapSQLTypeToGo("postgres", sqlType)
				if err != nil {
					cRows.Close()
					return nil, nil, fmt.Errorf("table %s.%s column %s: %w", schema, name, colName, err)
				}
				col.GoType = goType
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, nil, err
		}

		// Constraints: explicitly exclude PostgreSQL 18 NOT NULL rows (contype = 'n').
		conRows, err := db.QueryContext(ctx, `
			SELECT conname, contype::text, pg_get_constraintdef(c.oid, true)
			FROM pg_constraint c
			JOIN pg_class r ON r.oid = c.conrelid
			JOIN pg_namespace n ON n.oid = r.relnamespace
			WHERE n.nspname = $1 AND r.relname = $2 AND c.contype IN ('p', 'u', 'c', 'f')
			ORDER BY conname`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		for conRows.Next() {
			var conName, conType, def string
			if err := conRows.Scan(&conName, &conType, &def); err != nil {
				conRows.Close()
				return nil, nil, err
			}
			switch conType {
			case "p":
				cols := extractParenCols(def)
				ts.PrimaryKey = cols
				for i := range ts.Columns {
					if slices.Contains(cols, ts.Columns[i].Name) {
						ts.Columns[i].PK = true
					}
				}
			case "u":
				ts.Uniques = append(ts.Uniques, keySchema{Name: conName, Columns: extractParenCols(def), Unique: true})
			case "c":
				expr := strings.TrimSpace(strings.TrimPrefix(def, "CHECK "))
				ts.Checks = append(ts.Checks, checkSchema{Name: conName, Expr: expr})
			}
		}
		conRows.Close()
		if err := conRows.Err(); err != nil {
			return nil, nil, err
		}
		out = append(out, ts)
	}
	return out, enums, nil
}

func introspectMySQL(ctx context.Context, db *sql.DB, schema string) ([]tableSchema, error) {
	if schema == "" {
		if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&schema); err != nil {
			return nil, err
		}
	}
	tRows, err := db.QueryContext(ctx, `
		SELECT table_name
		FROM information_schema.tables
		WHERE table_schema = ? AND table_type = 'BASE TABLE'
		ORDER BY table_name`, schema)
	if err != nil {
		return nil, err
	}
	var names []string
	for tRows.Next() {
		var n string
		if err := tRows.Scan(&n); err != nil {
			tRows.Close()
			return nil, err
		}
		names = append(names, n)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, err
	}

	var out []tableSchema
	for _, name := range names {
		ts := tableSchema{Schema: schema, Name: name}
		cRows, err := db.QueryContext(ctx, `
			SELECT column_name, column_type, is_nullable, column_key, extra, column_default
			FROM information_schema.columns
			WHERE table_schema = ? AND table_name = ?
			ORDER BY ordinal_position`, schema, name)
		if err != nil {
			return nil, err
		}
		for cRows.Next() {
			var colName, colType, isNull, colKey, extra string
			var colDef sql.NullString
			if err := cRows.Scan(&colName, &colType, &isNull, &colKey, &extra, &colDef); err != nil {
				cRows.Close()
				return nil, err
			}
			goType, err := mapSQLTypeToGo("mysql", colType)
			if err != nil {
				cRows.Close()
				return nil, fmt.Errorf("table %s.%s column %s: %w", schema, name, colName, err)
			}
			col := columnSchema{
				Name:      colName,
				SQLType:   colType,
				GoType:    goType,
				Nullable:  isNull == "YES",
				PK:        colKey == "PRI",
				Auto:      strings.Contains(strings.ToLower(extra), "auto_increment"),
				Default:   colDef,
				Generated: strings.Contains(strings.ToLower(extra), "generated"),
			}
			if col.PK {
				ts.PrimaryKey = append(ts.PrimaryKey, colName)
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, nil
}

func introspectSQLite(ctx context.Context, db *sql.DB) ([]tableSchema, error) {
	tRows, err := db.QueryContext(ctx, `
		SELECT name, sql FROM sqlite_schema
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%'
		ORDER BY name`)
	if err != nil {
		return nil, err
	}
	type rawTbl struct{ name, createSQL string }
	var rawTables []rawTbl
	for tRows.Next() {
		var rt rawTbl
		if err := tRows.Scan(&rt.name, &rt.createSQL); err != nil {
			tRows.Close()
			return nil, err
		}
		rawTables = append(rawTables, rt)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, err
	}

	checkRe := regexp.MustCompile(`(?i)CHECK\s*\(([^;]+)\)`)
	var out []tableSchema
	for _, rt := range rawTables {
		ts := tableSchema{Name: rt.name, CreateSQL: rt.createSQL}
		for _, m := range checkRe.FindAllStringSubmatch(rt.createSQL, -1) {
			if len(m) > 1 {
				ts.Checks = append(ts.Checks, checkSchema{Expr: strings.TrimSpace(m[1])})
			}
		}
		cRows, err := db.QueryContext(ctx, `SELECT name, type, "notnull", dflt_value, pk, hidden FROM pragma_table_xinfo(?)`, rt.name)
		if err != nil {
			return nil, err
		}
		for cRows.Next() {
			var colName, colType string
			var notNull, pk, hidden int
			var dflt sql.NullString
			if err := cRows.Scan(&colName, &colType, &notNull, &dflt, &pk, &hidden); err != nil {
				cRows.Close()
				return nil, err
			}
			goType, err := mapSQLTypeToGo("sqlite", colType)
			if err != nil {
				cRows.Close()
				return nil, fmt.Errorf("table %s column %s: %w", rt.name, colName, err)
			}
			isAuto := pk > 0 && strings.Contains(strings.ToUpper(rt.createSQL), "AUTOINCREMENT")
			col := columnSchema{
				Name:      colName,
				SQLType:   colType,
				GoType:    goType,
				Nullable:  notNull == 0 && pk == 0,
				PK:        pk > 0,
				Auto:      isAuto,
				Default:   dflt,
				Generated: hidden == 2 || hidden == 3,
			}
			if col.PK {
				ts.PrimaryKey = append(ts.PrimaryKey, colName)
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, err
		}

		// Indexes
		iRows, err := db.QueryContext(ctx, `SELECT name, "unique", origin FROM pragma_index_list(?)`, rt.name)
		if err != nil {
			return nil, err
		}
		type rawIdx struct {
			name, origin string
			unique       int
		}
		var idxs []rawIdx
		for iRows.Next() {
			var ri rawIdx
			if err := iRows.Scan(&ri.name, &ri.unique, &ri.origin); err != nil {
				iRows.Close()
				return nil, err
			}
			if ri.origin != "pk" {
				idxs = append(idxs, ri)
			}
		}
		iRows.Close()
		for _, ri := range idxs {
			icRows, err := db.QueryContext(ctx, `SELECT name FROM pragma_index_info(?) ORDER BY seqno`, ri.name)
			if err != nil {
				return nil, err
			}
			var cols []string
			for icRows.Next() {
				var cn sql.NullString
				if err := icRows.Scan(&cn); err != nil {
					icRows.Close()
					return nil, err
				}
				if cn.Valid {
					cols = append(cols, cn.String)
				}
			}
			icRows.Close()
			if len(cols) > 0 {
				if ri.origin == "u" {
					ts.Uniques = append(ts.Uniques, keySchema{Name: ri.name, Columns: cols, Unique: true})
				} else {
					ts.Indexes = append(ts.Indexes, keySchema{Name: ri.name, Columns: cols, Unique: ri.unique != 0})
				}
			}
		}
		out = append(out, ts)
	}
	return out, nil
}

func mapSQLTypeToGo(driverName, sqlType string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(sqlType))
	if idx := strings.IndexByte(t, '('); idx >= 0 {
		t = strings.TrimSpace(t[:idx])
	}
	switch {
	case t == "bigint" || t == "int8" || t == "bigserial" || t == "integer" || t == "int" || t == "int4" || t == "serial":
		return "int64", nil
	case t == "smallint" || t == "int2" || t == "tinyint" || t == "mediumint":
		return "int32", nil
	case strings.Contains(t, "unsigned"):
		return "uint64", nil
	case t == "boolean" || t == "bool":
		return "bool", nil
	case t == "real" || t == "float" || t == "float4":
		return "float32", nil
	case t == "double precision" || t == "double" || t == "float8":
		return "float64", nil
	case t == "text" || t == "varchar" || t == "character varying" || t == "char" || t == "character" || t == "longtext" || t == "mediumtext" || t == "tinytext" || t == "uuid" || strings.HasPrefix(t, "enum"):
		return "string", nil
	case t == "numeric" || t == "decimal":
		return "string", nil
	case t == "bytea" || t == "blob" || t == "varbinary" || t == "binary" || t == "longblob":
		return "[]byte", nil
	case t == "json" || t == "jsonb":
		return "deform.RawJSON", nil
	case t == "date" || strings.HasPrefix(t, "timestamp") || t == "datetime":
		return "time.Time", nil
	case strings.HasSuffix(t, "[]"):
		elem, err := mapSQLTypeToGo(driverName, strings.TrimSuffix(t, "[]"))
		if err != nil {
			return "", err
		}
		return "deform.Array[" + elem + "]", nil
	default:
		return "", fmt.Errorf("no Go type mapping for SQL type %q", sqlType)
	}
}

func extractParenCols(def string) []string {
	open := strings.IndexByte(def, '(')
	closeIdx := strings.IndexByte(def, ')')
	if open < 0 || closeIdx <= open {
		return nil
	}
	parts := strings.Split(def[open+1:closeIdx], ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), `"`)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func toPascal(s string) string {
	var parts []string
	var cur strings.Builder
	for _, r := range s {
		if r == '_' || r == '-' || r == '.' || r == ' ' {
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteRune(r)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	var out strings.Builder
	for _, p := range parts {
		lower := strings.ToLower(p)
		switch lower {
		case "id", "url", "uuid", "sql", "ip", "api", "http":
			out.WriteString(strings.ToUpper(lower))
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		out.WriteString(string(runes))
	}
	if out.Len() == 0 {
		return "Col"
	}
	return out.String()
}

func generateCode(driverName, pkgName string, enums []enumSchema, tables []tableSchema) ([]byte, error) {
	needTime := false
	for _, tbl := range tables {
		for _, c := range tbl.Columns {
			if strings.Contains(c.GoType, "time.Time") {
				needTime = true
			}
		}
	}
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "// Code generated by deformgen. DO NOT EDIT? No: edit this file directly after generation.\n")
	fmt.Fprintf(&buf, "// deformgen runs once and never overwrites an existing file.\n\n")
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)
	fmt.Fprintf(&buf, "import (\n")
	if needTime {
		fmt.Fprintf(&buf, "\t\"time\"\n\n")
	}
	fmt.Fprintf(&buf, "\t\"github.com/ecospec/go-deform\"\n")
	fmt.Fprintf(&buf, ")\n\n")

	for _, e := range enums {
		tn := toPascal(e.Name)
		fmt.Fprintf(&buf, "type %s string\n\n", tn)
		fmt.Fprintf(&buf, "const (\n")
		for _, l := range e.Labels {
			fmt.Fprintf(&buf, "\t%s%s %s = %q\n", tn, toPascal(l), tn, l)
		}
		fmt.Fprintf(&buf, ")\n\n")
		fmt.Fprintf(&buf, "func (%s) SQLType() deform.SQLType {\n\treturn deform.Enum(%q", tn, e.Name)
		for _, l := range e.Labels {
			fmt.Fprintf(&buf, ", %s%s", tn, toPascal(l))
		}
		fmt.Fprintf(&buf, ")\n}\n\n")
	}

	for _, tbl := range tables {
		typeName := toPascal(tbl.Name)
		rowName := typeName + "Row"
		tableStruct := typeName + "Table"
		fmt.Fprintf(&buf, "type %s struct {\n", rowName)
		for _, c := range tbl.Columns {
			gt := c.GoType
			if c.Nullable && !strings.HasPrefix(gt, "[]") && gt != "deform.RawJSON" {
				gt = "*" + gt
			}
			fmt.Fprintf(&buf, "\t%s %s\n", toPascal(c.Name), gt)
		}
		fmt.Fprintf(&buf, "}\n\n")

		fmt.Fprintf(&buf, "type %s struct {\n", tableStruct)
		if tbl.Schema != "" && tbl.Schema != "public" && driverName != "sqlite" {
			fmt.Fprintf(&buf, "\tdeform.Meta `table:%q schema:%q`\n", tbl.Name, tbl.Schema)
		} else {
			fmt.Fprintf(&buf, "\tdeform.Meta `table:%q`\n", tbl.Name)
		}
		for _, c := range tbl.Columns {
			colType := "deform.Col"
			if c.Nullable {
				colType = "deform.NullCol"
			}
			tag := c.Name
			if c.PK {
				tag += ",pk"
			}
			if c.Auto {
				tag += ",auto"
			}
			if driverName == "mysql" && c.GoType == "string" && c.SQLType != "" {
				tag += ",mysql:" + c.SQLType
			} else if strings.EqualFold(c.SQLType, "date") {
				tag += ",type:date"
			}
			fmt.Fprintf(&buf, "\t%s %s[%s] `db:%q`\n", toPascal(c.Name), colType, c.GoType, tag)
		}
		for _, u := range tbl.Uniques {
			fmt.Fprintf(&buf, "\t%s deform.Unique `name:%q`\n", toPascal(u.Name), u.Name)
		}
		for _, idx := range tbl.Indexes {
			fmt.Fprintf(&buf, "\t%s deform.Index `name:%q`\n", toPascal(idx.Name), idx.Name)
		}
		for i, ch := range tbl.Checks {
			nm := ch.Name
			if nm == "" {
				nm = fmt.Sprintf("chk_%s_%d", tbl.Name, i+1)
			}
			fmt.Fprintf(&buf, "\t%s deform.Check `name:%q`\n", toPascal(nm), nm)
		}
		fmt.Fprintf(&buf, "}\n\n")

		hasDef := len(tbl.Uniques) > 0 || len(tbl.Indexes) > 0 || len(tbl.Checks) > 0
		for _, c := range tbl.Columns {
			if c.Default.Valid || c.Generated {
				hasDef = true
			}
		}
		if hasDef {
			fmt.Fprintf(&buf, "func (t %s) DefineTable(d *deform.TableDef) {\n", tableStruct)
			for _, c := range tbl.Columns {
				if c.Default.Valid {
					fmt.Fprintf(&buf, "\td.Default(t.%s, deform.Raw[%s](%q)) // TODO: review\n", toPascal(c.Name), c.GoType, c.Default.String)
				}
				if c.Generated {
					fmt.Fprintf(&buf, "\t// TODO: review generated column %s\n", c.Name)
				}
			}
			for _, u := range tbl.Uniques {
				cols := make([]string, len(u.Columns))
				for i, cn := range u.Columns {
					cols[i] = "t." + toPascal(cn)
				}
				fmt.Fprintf(&buf, "\td.Unique(t.%s, %s)\n", toPascal(u.Name), strings.Join(cols, ", "))
			}
			for _, idx := range tbl.Indexes {
				cols := make([]string, len(idx.Columns))
				for i, cn := range idx.Columns {
					cols[i] = "t." + toPascal(cn)
				}
				if idx.Unique {
					fmt.Fprintf(&buf, "\td.UniqueIndex(t.%s, %s)\n", toPascal(idx.Name), strings.Join(cols, ", "))
				} else {
					fmt.Fprintf(&buf, "\td.Index(t.%s, %s)\n", toPascal(idx.Name), strings.Join(cols, ", "))
				}
			}
			for i, ch := range tbl.Checks {
				nm := ch.Name
				if nm == "" {
					nm = fmt.Sprintf("chk_%s_%d", tbl.Name, i+1)
				}
				fmt.Fprintf(&buf, "\td.Check(t.%s, deform.RawCond(%q)) // TODO: review\n", toPascal(nm), ch.Expr)
			}
			fmt.Fprintf(&buf, "}\n\n")
		}

		fmt.Fprintf(&buf, "var %s = deform.NewTable(%s{})\n\n", typeName, tableStruct)
		fmt.Fprintf(&buf, "func Read%s(r *deform.Row) %s {\n\treturn %s{\n", typeName, rowName, rowName)
		for _, c := range tbl.Columns {
			fmt.Fprintf(&buf, "\t\t%s: r.Get(%s.%s),\n", toPascal(c.Name), typeName, toPascal(c.Name))
		}
		fmt.Fprintf(&buf, "\t}\n}\n\n")
	}
	return buf.Bytes(), nil
}
