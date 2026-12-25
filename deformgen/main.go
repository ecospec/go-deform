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
	"go/token"
	"os"
	"slices"
	"sort"
	"strconv"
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
	PKName      string
	Uniques     []keySchema
	Indexes     []keySchema
	ForeignKeys []fkSchema
	Checks      []checkSchema
	CreateSQL   string
}

type columnSchema struct {
	Name         string
	SQLType      string
	GoType       string
	ExplicitTag  bool
	Nullable     bool
	PK           bool
	Auto         bool
	Default      sql.NullString
	DefaultIsLit bool // true when Default is an unquoted literal value (MySQL non-DEFAULT_GENERATED)
	Generated    bool
	GenExpr      string
	GenVirtual   bool
	OnUpdateNow  bool
	EnumName     string
	EnumVals     []string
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
	driver := flag.String("driver", "", "database driver: postgres, mysql, or sqlite (required)")
	schema := flag.String("schema", "", "schema or database name to introspect (default: public for postgres, active database for mysql)")
	out := flag.String("out", "", "output Go file path; must not already exist (required)")
	pkg := flag.String("pkg", "models", "Go package name for the generated file")
	flag.Usage = func() {
		w := flag.CommandLine.Output()
		fmt.Fprintf(w, "Usage: DEFORMGEN_DSN=<dsn> deformgen -driver <postgres|mysql|sqlite> -out <file.go> [-schema <name>] [-pkg <package>]\n\n")
		fmt.Fprintf(w, "Environment:\n")
		fmt.Fprintf(w, "  DEFORMGEN_DSN   Database connection string (required; never passed on command line).\n")
		fmt.Fprintf(w, "                  postgres: postgres://user:pass@host:5432/dbname?sslmode=disable\n")
		fmt.Fprintf(w, "                  mysql:    user:pass@tcp(host:3306)/dbname?parseTime=true\n")
		fmt.Fprintf(w, "                  sqlite:   /path/to/file.db\n\n")
		fmt.Fprintf(w, "Flags:\n")
		flag.PrintDefaults()
	}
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
	if pkgName == "" || !token.IsIdentifier(pkgName) {
		return fmt.Errorf("invalid Go package name %q", pkgName)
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
			SELECT
				c.column_name,
				c.data_type,
				c.udt_name,
				c.character_maximum_length,
				c.numeric_precision,
				c.numeric_scale,
				c.is_nullable,
				c.column_default,
				c.is_identity,
				c.is_generated,
				c.generation_expression,
				COALESCE(a.attgenerated, '')
			FROM information_schema.columns c
			LEFT JOIN pg_namespace n ON n.nspname = c.table_schema
			LEFT JOIN pg_class cl ON cl.relnamespace = n.oid AND cl.relname = c.table_name AND cl.relkind IN ('r', 'p')
			LEFT JOIN pg_attribute a ON a.attrelid = cl.oid AND a.attname = c.column_name AND NOT a.attisdropped
			WHERE c.table_schema = $1 AND c.table_name = $2
			ORDER BY c.ordinal_position`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		for cRows.Next() {
			var colName, dataType, udtName, isNull, isIdent, isGen, attGen string
			var charMaxLen, numPrec, numScale sql.NullInt64
			var colDef, genExpr sql.NullString
			if err := cRows.Scan(
				&colName, &dataType, &udtName,
				&charMaxLen, &numPrec, &numScale,
				&isNull, &colDef, &isIdent, &isGen, &genExpr, &attGen,
			); err != nil {
				cRows.Close()
				return nil, nil, err
			}
			sqlType := formatPGSQLType(dataType, udtName, charMaxLen, numPrec, numScale)
			isAuto := isIdent == "YES" || strings.HasPrefix(colDef.String, "nextval(")
			isGenerated := isGen == "ALWAYS" || attGen != ""
			col := columnSchema{
				Name:       colName,
				SQLType:    sqlType,
				Nullable:   isNull == "YES",
				Auto:       isAuto,
				Default:    colDef,
				Generated:  isGenerated,
				GenExpr:    strings.TrimSpace(genExpr.String),
				GenVirtual: attGen == "v",
			}
			if labels, isEnum := enumMap[udtName]; isEnum {
				col.EnumName = udtName
				col.EnumVals = labels
				col.GoType = toPascal(udtName)
			} else if dataType == "ARRAY" {
				elemUDT := strings.TrimPrefix(udtName, "_")
				if labels, isEnum := enumMap[elemUDT]; isEnum {
					col.EnumVals = labels
					col.GoType = "deform.Array[" + toPascal(elemUDT) + "]"
				} else {
					gt, explicit := mapSQLTypeToGo("postgres", sqlType)
					col.GoType = gt
					col.ExplicitTag = explicit
				}
			} else {
				gt, explicit := mapSQLTypeToGo("postgres", sqlType)
				col.GoType = gt
				col.ExplicitTag = explicit
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, nil, err
		}

		// Primary key, unique, and check constraints (explicitly excluding PostgreSQL 18 contype = 'n').
		conRows, err := db.QueryContext(ctx, `
			SELECT
				c.conname,
				c.contype::text,
				pg_get_constraintdef(c.oid, true),
				COALESCE((
					SELECT string_agg(a.attname, ',' ORDER BY u.ord)
					FROM unnest(c.conkey) WITH ORDINALITY AS u(attnum, ord)
					JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = u.attnum
				), '')
			FROM pg_constraint c
			JOIN pg_class r ON r.oid = c.conrelid
			JOIN pg_namespace n ON n.oid = r.relnamespace
			WHERE n.nspname = $1 AND r.relname = $2 AND c.contype IN ('p', 'u', 'c')
			ORDER BY c.conname`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		for conRows.Next() {
			var conName, conType, def, colCSV string
			if err := conRows.Scan(&conName, &conType, &def, &colCSV); err != nil {
				conRows.Close()
				return nil, nil, err
			}
			var cols []string
			if colCSV != "" {
				cols = strings.Split(colCSV, ",")
			} else {
				cols = extractParenCols(def)
			}
			switch conType {
			case "p":
				ts.PrimaryKey = cols
				ts.PKName = conName
				for i := range ts.Columns {
					if slices.Contains(cols, ts.Columns[i].Name) {
						ts.Columns[i].PK = true
					}
				}
			case "u":
				if len(cols) > 0 {
					ts.Uniques = append(ts.Uniques, keySchema{Name: conName, Columns: cols, Unique: true})
				}
			case "c":
				expr := unwrapCheckExpr(def)
				if expr != "" {
					ts.Checks = append(ts.Checks, checkSchema{Name: conName, Expr: expr})
				}
			}
		}
		conRows.Close()
		if err := conRows.Err(); err != nil {
			return nil, nil, err
		}

		// Foreign key constraints referencing tables in the same schema.
		fkRows, err := db.QueryContext(ctx, `
			SELECT
				c.conname,
				rf.relname AS ref_table,
				c.confdeltype::text,
				c.confupdtype::text,
				string_agg(al.attname, ',' ORDER BY k.ord) AS local_cols,
				string_agg(af.attname, ',' ORDER BY k.ord) AS ref_cols
			FROM pg_constraint c
			JOIN pg_class rl ON rl.oid = c.conrelid
			JOIN pg_namespace nl ON nl.oid = rl.relnamespace
			JOIN pg_class rf ON rf.oid = c.confrelid
			JOIN pg_namespace nf ON nf.oid = rf.relnamespace
			JOIN generate_subscripts(c.conkey, 1) AS k(ord) ON true
			JOIN pg_attribute al ON al.attrelid = c.conrelid AND al.attnum = c.conkey[k.ord]
			JOIN pg_attribute af ON af.attrelid = c.confrelid AND af.attnum = c.confkey[k.ord]
			WHERE nl.nspname = $1 AND rl.relname = $2 AND nf.nspname = $1 AND c.contype = 'f'
			GROUP BY c.conname, rf.relname, c.confdeltype, c.confupdtype
			ORDER BY c.conname`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		for fkRows.Next() {
			var fkName, refTbl, delCode, updCode, localCSV, refCSV string
			if err := fkRows.Scan(&fkName, &refTbl, &delCode, &updCode, &localCSV, &refCSV); err != nil {
				fkRows.Close()
				return nil, nil, err
			}
			ts.ForeignKeys = append(ts.ForeignKeys, fkSchema{
				Name:       fkName,
				Columns:    strings.Split(localCSV, ","),
				RefTable:   refTbl,
				RefColumns: strings.Split(refCSV, ","),
				OnDelete:   mapPGRefAction(delCode),
				OnUpdate:   mapPGRefAction(updCode),
			})
		}
		fkRows.Close()
		if err := fkRows.Err(); err != nil {
			return nil, nil, err
		}

		// Non-constraint indexes (including unique and partial WHERE indexes).
		idxRows, err := db.QueryContext(ctx, `
			SELECT
				i.relname AS index_name,
				ix.indisunique,
				COALESCE(pg_get_expr(ix.indpred, ix.indrelid), ''),
				k.ord,
				pg_get_indexdef(ix.indexrelid, k.ord, true)
			FROM pg_index ix
			JOIN pg_class i ON i.oid = ix.indexrelid
			JOIN pg_class t ON t.oid = ix.indrelid
			JOIN pg_namespace n ON n.oid = t.relnamespace
			JOIN generate_series(1, ix.indnkeyatts) AS k(ord) ON true
			WHERE n.nspname = $1
			  AND t.relname = $2
			  AND NOT ix.indisprimary
			  AND NOT ix.indisexclusion
			  AND NOT EXISTS (SELECT 1 FROM pg_constraint c WHERE c.conindid = ix.indexrelid)
			ORDER BY i.relname, k.ord`, schema, name)
		if err != nil {
			return nil, nil, err
		}
		var curIdx *keySchema
		for idxRows.Next() {
			var idxName, pred, keyExpr string
			var isUnique bool
			var ord int
			if err := idxRows.Scan(&idxName, &isUnique, &pred, &ord, &keyExpr); err != nil {
				idxRows.Close()
				return nil, nil, err
			}
			if curIdx == nil || curIdx.Name != idxName {
				ts.Indexes = append(ts.Indexes, keySchema{
					Name:   idxName,
					Unique: isUnique,
					Where:  strings.TrimSpace(pred),
				})
				curIdx = &ts.Indexes[len(ts.Indexes)-1]
			}
			keyExpr = strings.Trim(strings.TrimSpace(keyExpr), `"`)
			if keyExpr != "" {
				curIdx.Columns = append(curIdx.Columns, keyExpr)
			}
		}
		idxRows.Close()
		if err := idxRows.Err(); err != nil {
			return nil, nil, err
		}

		out = append(out, ts)
	}
	return out, enums, nil
}

func formatPGSQLType(dataType, udtName string, charLen, numPrec, numScale sql.NullInt64) string {
	switch dataType {
	case "USER-DEFINED":
		return udtName
	case "ARRAY":
		return strings.TrimPrefix(udtName, "_") + "[]"
	case "character varying":
		if charLen.Valid && charLen.Int64 > 0 {
			return fmt.Sprintf("varchar(%d)", charLen.Int64)
		}
		return "varchar"
	case "character":
		if charLen.Valid && charLen.Int64 > 0 {
			return fmt.Sprintf("char(%d)", charLen.Int64)
		}
		return "char"
	case "numeric":
		if numPrec.Valid && numPrec.Int64 > 0 {
			if numScale.Valid && numScale.Int64 >= 0 {
				return fmt.Sprintf("numeric(%d,%d)", numPrec.Int64, numScale.Int64)
			}
			return fmt.Sprintf("numeric(%d)", numPrec.Int64)
		}
		return "numeric"
	default:
		return dataType
	}
}

func mapPGRefAction(code string) string {
	switch code {
	case "c":
		return "CASCADE"
	case "r":
		return "RESTRICT"
	case "n":
		return "SET NULL"
	case "d":
		return "SET DEFAULT"
	default:
		return "NO ACTION"
	}
}

func introspectMySQL(ctx context.Context, db *sql.DB, schema string) ([]tableSchema, error) {
	explicitSchema := schema != ""
	if !explicitSchema {
		var cur sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT DATABASE()").Scan(&cur); err != nil {
			return nil, err
		}
		if !cur.Valid || cur.String == "" {
			return nil, errors.New("no active MySQL database selected in DEFORMGEN_DSN; pass -schema")
		}
		schema = cur.String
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
		ts := tableSchema{Name: name}
		if explicitSchema {
			ts.Schema = schema
		}
		cRows, err := db.QueryContext(ctx, `
			SELECT
				column_name,
				column_type,
				is_nullable,
				column_key,
				extra,
				column_default,
				generation_expression
			FROM information_schema.columns
			WHERE table_schema = ? AND table_name = ?
			ORDER BY ordinal_position`, schema, name)
		if err != nil {
			return nil, err
		}
		for cRows.Next() {
			var colName, colType, isNull, colKey, extra string
			var colDef, genExpr sql.NullString
			if err := cRows.Scan(&colName, &colType, &isNull, &colKey, &extra, &colDef, &genExpr); err != nil {
				cRows.Close()
				return nil, err
			}
			extraLower := strings.ToLower(extra)
			isAuto := strings.Contains(extraLower, "auto_increment")
			isVirtGen := strings.Contains(extraLower, "virtual generated")
			isStoredGen := strings.Contains(extraLower, "stored generated")
			isGenerated := isVirtGen || isStoredGen
			isDefaultGen := strings.Contains(extraLower, "default_generated")
			isOnUpdateNow := strings.Contains(extraLower, "on update current_timestamp")

			goType, explicit := mapSQLTypeToGo("mysql", colType)
			defaultIsLit := false
			if colDef.Valid && !isDefaultGen {
				upperDef := strings.TrimSpace(strings.ToUpper(colDef.String))
				if !strings.HasPrefix(upperDef, "CURRENT_TIMESTAMP") && !strings.HasPrefix(upperDef, "NOW(") {
					defaultIsLit = true
				}
			}
			col := columnSchema{
				Name:         colName,
				SQLType:      colType,
				GoType:       goType,
				ExplicitTag:  explicit,
				Nullable:     isNull == "YES",
				PK:           colKey == "PRI",
				Auto:         isAuto,
				Default:      colDef,
				DefaultIsLit: defaultIsLit,
				Generated:    isGenerated,
				GenExpr:      cleanMySQLCatalogExpr(genExpr.String),
				GenVirtual:   isVirtGen,
				OnUpdateNow:  isOnUpdateNow,
			}
			if colDef.Valid && isDefaultGen {
				col.Default.String = cleanMySQLCatalogExpr(colDef.String)
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, err
		}

		// Primary key in exact index sequence order.
		pkRows, err := db.QueryContext(ctx, `
			SELECT column_name
			FROM information_schema.statistics
			WHERE table_schema = ? AND table_name = ? AND index_name = 'PRIMARY'
			ORDER BY seq_in_index`, schema, name)
		if err != nil {
			return nil, err
		}
		for pkRows.Next() {
			var cn sql.NullString
			if err := pkRows.Scan(&cn); err != nil {
				pkRows.Close()
				return nil, err
			}
			if cn.Valid && cn.String != "" {
				ts.PrimaryKey = append(ts.PrimaryKey, cn.String)
			}
		}
		pkRows.Close()
		if err := pkRows.Err(); err != nil {
			return nil, err
		}
		if len(ts.PrimaryKey) == 0 {
			for _, c := range ts.Columns {
				if c.PK {
					ts.PrimaryKey = append(ts.PrimaryKey, c.Name)
				}
			}
		}

		// UNIQUE constraints.
		uqSet := map[string]bool{}
		uqRows, err := db.QueryContext(ctx, `
			SELECT tc.constraint_name, kcu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON kcu.constraint_schema = tc.constraint_schema
			 AND kcu.table_name = tc.table_name
			 AND kcu.constraint_name = tc.constraint_name
			WHERE tc.table_schema = ? AND tc.table_name = ? AND tc.constraint_type = 'UNIQUE'
			ORDER BY tc.constraint_name, kcu.ordinal_position`, schema, name)
		if err != nil {
			return nil, err
		}
		var curUq *keySchema
		for uqRows.Next() {
			var cname, colName string
			if err := uqRows.Scan(&cname, &colName); err != nil {
				uqRows.Close()
				return nil, err
			}
			uqSet[cname] = true
			if curUq == nil || curUq.Name != cname {
				ts.Uniques = append(ts.Uniques, keySchema{Name: cname, Unique: true})
				curUq = &ts.Uniques[len(ts.Uniques)-1]
			}
			curUq.Columns = append(curUq.Columns, colName)
		}
		uqRows.Close()
		if err := uqRows.Err(); err != nil {
			return nil, err
		}

		// Foreign keys referencing tables in the same schema.
		fkRows, err := db.QueryContext(ctx, `
			SELECT
				kcu.constraint_name,
				kcu.column_name,
				kcu.referenced_table_name,
				kcu.referenced_column_name,
				rc.delete_rule,
				rc.update_rule
			FROM information_schema.key_column_usage kcu
			JOIN information_schema.referential_constraints rc
			  ON rc.constraint_schema = kcu.constraint_schema
			 AND rc.constraint_name = kcu.constraint_name
			 AND rc.table_name = kcu.table_name
			WHERE kcu.table_schema = ?
			  AND kcu.table_name = ?
			  AND kcu.referenced_table_schema = ?
			  AND kcu.referenced_table_name IS NOT NULL
			ORDER BY kcu.constraint_name, kcu.ordinal_position`, schema, name, schema)
		if err != nil {
			return nil, err
		}
		var curFK *fkSchema
		for fkRows.Next() {
			var cname, colName, refTbl, refCol, delRule, updRule string
			if err := fkRows.Scan(&cname, &colName, &refTbl, &refCol, &delRule, &updRule); err != nil {
				fkRows.Close()
				return nil, err
			}
			if curFK == nil || curFK.Name != cname {
				ts.ForeignKeys = append(ts.ForeignKeys, fkSchema{
					Name:     cname,
					RefTable: refTbl,
					OnDelete: strings.ToUpper(delRule),
					OnUpdate: strings.ToUpper(updRule),
				})
				curFK = &ts.ForeignKeys[len(ts.ForeignKeys)-1]
			}
			curFK.Columns = append(curFK.Columns, colName)
			curFK.RefColumns = append(curFK.RefColumns, refCol)
		}
		fkRows.Close()
		if err := fkRows.Err(); err != nil {
			return nil, err
		}

		// Non-PRIMARY, non-UNIQUE-constraint indexes (including functional index expressions).
		idxRows, err := db.QueryContext(ctx, `
			SELECT index_name, non_unique, column_name, expression
			FROM information_schema.statistics
			WHERE table_schema = ? AND table_name = ? AND index_name <> 'PRIMARY'
			ORDER BY index_name, seq_in_index`, schema, name)
		if err != nil {
			return nil, err
		}
		var curIdx *keySchema
		for idxRows.Next() {
			var idxName string
			var nonUnique int
			var colName, expr sql.NullString
			if err := idxRows.Scan(&idxName, &nonUnique, &colName, &expr); err != nil {
				idxRows.Close()
				return nil, err
			}
			if uqSet[idxName] {
				continue
			}
			if curIdx == nil || curIdx.Name != idxName {
				ts.Indexes = append(ts.Indexes, keySchema{
					Name:   idxName,
					Unique: nonUnique == 0,
				})
				curIdx = &ts.Indexes[len(ts.Indexes)-1]
			}
			if colName.Valid && colName.String != "" {
				curIdx.Columns = append(curIdx.Columns, colName.String)
			} else if expr.Valid && expr.String != "" {
				curIdx.Columns = append(curIdx.Columns, cleanMySQLCatalogExpr(expr.String))
			}
		}
		idxRows.Close()
		if err := idxRows.Err(); err != nil {
			return nil, err
		}

		// CHECK constraints (MySQL 8.0.16+).
		chkRows, err := db.QueryContext(ctx, `
			SELECT tc.constraint_name, cc.check_clause
			FROM information_schema.table_constraints tc
			JOIN information_schema.check_constraints cc
			  ON cc.constraint_schema = tc.constraint_schema
			 AND cc.constraint_name = tc.constraint_name
			WHERE tc.table_schema = ? AND tc.table_name = ? AND tc.constraint_type = 'CHECK'
			ORDER BY tc.constraint_name`, schema, name)
		if err != nil {
			return nil, err
		}
		for chkRows.Next() {
			var cname, clause string
			if err := chkRows.Scan(&cname, &clause); err != nil {
				chkRows.Close()
				return nil, err
			}
			clause = cleanMySQLCatalogExpr(unwrapOuterParens(strings.TrimSpace(clause)))
			if clause != "" {
				ts.Checks = append(ts.Checks, checkSchema{Name: cname, Expr: clause})
			}
		}
		chkRows.Close()
		if err := chkRows.Err(); err != nil {
			return nil, err
		}

		out = append(out, ts)
	}
	return out, nil
}

// cleanMySQLCatalogExpr strips MySQL catalog character-set introducers like _utf8mb4'...' -> '...'
// and unescapes \' to ” for standard SQL portability.
func cleanMySQLCatalogExpr(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		if s[i] == '_' {
			j := i + 1
			for j < len(s) && (unicode.IsLetter(rune(s[j])) || unicode.IsDigit(rune(s[j]))) {
				j++
			}
			if j > i+1 && j < len(s) && s[j] == '\'' {
				i = j
				continue
			}
		}
		if s[i] == '\'' {
			out.WriteByte('\'')
			i++
			for i < len(s) {
				if s[i] == '\\' && i+1 < len(s) {
					if s[i+1] == '\'' {
						out.WriteString("''")
					} else if s[i+1] == '\\' {
						out.WriteByte('\\')
					} else {
						out.WriteByte('\\')
						out.WriteByte(s[i+1])
					}
					i += 2
					continue
				}
				if s[i] == '\'' {
					out.WriteByte('\'')
					i++
					if i < len(s) && s[i] == '\'' {
						out.WriteByte('\'')
						i++
						continue
					}
					break
				}
				out.WriteByte(s[i])
				i++
			}
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func introspectSQLite(ctx context.Context, db *sql.DB) ([]tableSchema, error) {
	tRows, err := db.QueryContext(ctx, `
		SELECT name, COALESCE(sql, '')
		FROM sqlite_schema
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
		upperSQL := strings.TrimSpace(strings.ToUpper(rt.createSQL))
		if strings.HasPrefix(upperSQL, "CREATE VIRTUAL TABLE") {
			continue
		}
		rawTables = append(rawTables, rt)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return nil, err
	}

	// Exclude FTS5 / R-Tree backing shadow tables automatically created for virtual tables.
	virtualBases := map[string]bool{}
	vRows, err := db.QueryContext(ctx, `
		SELECT name FROM sqlite_schema
		WHERE type = 'table' AND UPPER(LTRIM(COALESCE(sql, ''))) LIKE 'CREATE VIRTUAL TABLE%'`)
	if err == nil {
		for vRows.Next() {
			var vn string
			if vRows.Scan(&vn) == nil {
				virtualBases[vn] = true
			}
		}
		vRows.Close()
	}

	var out []tableSchema
	for _, rt := range rawTables {
		if isVirtualShadowTable(rt.name, virtualBases) {
			continue
		}
		ts := tableSchema{
			Name:      rt.name,
			CreateSQL: rt.createSQL,
			Checks:    extractSQLiteChecks(rt.createSQL),
		}

		cRows, err := db.QueryContext(ctx, `SELECT name, type, "notnull", dflt_value, pk, hidden FROM pragma_table_xinfo(?)`, rt.name)
		if err != nil {
			return nil, err
		}
		type pkPair struct {
			rank int
			name string
		}
		var pkCols []pkPair
		for cRows.Next() {
			var colName, colType string
			var notNull, pk, hidden int
			var dflt sql.NullString
			if err := cRows.Scan(&colName, &colType, &notNull, &dflt, &pk, &hidden); err != nil {
				cRows.Close()
				return nil, err
			}
			if hidden == 1 {
				// Hidden internal column (e.g. rowid on virtual table), skip.
				continue
			}
			goType, explicit := mapSQLTypeToGo("sqlite", colType)
			isAuto := pk > 0 && strings.Contains(strings.ToUpper(rt.createSQL), "AUTOINCREMENT")
			col := columnSchema{
				Name:        colName,
				SQLType:     colType,
				GoType:      goType,
				ExplicitTag: explicit,
				Nullable:    notNull == 0 && pk == 0,
				PK:          pk > 0,
				Auto:        isAuto,
				Default:     dflt,
				Generated:   hidden == 2 || hidden == 3,
				GenVirtual:  hidden == 2,
			}
			if col.Generated {
				col.GenExpr = extractSQLiteGeneratedExpr(rt.createSQL, colName)
			}
			if pk > 0 {
				pkCols = append(pkCols, pkPair{rank: pk, name: colName})
			}
			ts.Columns = append(ts.Columns, col)
		}
		cRows.Close()
		if err := cRows.Err(); err != nil {
			return nil, err
		}
		sort.Slice(pkCols, func(i, j int) bool { return pkCols[i].rank < pkCols[j].rank })
		for _, p := range pkCols {
			ts.PrimaryKey = append(ts.PrimaryKey, p.name)
		}
		if len(ts.PrimaryKey) > 1 {
			for i := range ts.Columns {
				ts.Columns[i].Auto = false
			}
		}

		// Indexes & UNIQUE constraints.
		iRows, err := db.QueryContext(ctx, `SELECT name, "unique", origin, partial FROM pragma_index_list(?)`, rt.name)
		if err != nil {
			return nil, err
		}
		type rawIdx struct {
			name, origin    string
			unique, partial int
		}
		var idxs []rawIdx
		for iRows.Next() {
			var ri rawIdx
			if err := iRows.Scan(&ri.name, &ri.unique, &ri.origin, &ri.partial); err != nil {
				iRows.Close()
				return nil, err
			}
			if ri.origin != "pk" {
				idxs = append(idxs, ri)
			}
		}
		iRows.Close()
		if err := iRows.Err(); err != nil {
			return nil, err
		}

		usedUqNames := map[string]bool{}
		namedUqs := extractSQLiteNamedUniques(rt.createSQL)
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
				if cn.Valid && cn.String != "" {
					cols = append(cols, cn.String)
				}
			}
			icRows.Close()
			if err := icRows.Err(); err != nil {
				return nil, err
			}
			if ri.origin == "u" {
				if len(cols) == 0 {
					continue
				}
				uqName := ri.name
				if strings.HasPrefix(strings.ToLower(uqName), "sqlite_autoindex_") {
					key := strings.ToLower(strings.Join(cols, ","))
					if explicitName, ok := namedUqs[key]; ok && explicitName != "" {
						uqName = explicitName
					} else {
						uqName = fmt.Sprintf("uq_%s_%s", rt.name, strings.Join(cols, "_"))
					}
				}
				base := uqName
				for suffix := 2; usedUqNames[uqName]; suffix++ {
					uqName = fmt.Sprintf("%s_%d", base, suffix)
				}
				usedUqNames[uqName] = true
				ts.Uniques = append(ts.Uniques, keySchema{Name: uqName, Columns: cols, Unique: true})
				continue
			}

			var idxSQL string
			_ = db.QueryRowContext(ctx, `SELECT COALESCE(sql, '') FROM sqlite_schema WHERE type = 'index' AND name = ?`, ri.name).Scan(&idxSQL)
			if len(cols) == 0 && idxSQL != "" {
				cols = extractSQLiteIndexExprs(idxSQL)
			}
			if len(cols) == 0 {
				continue
			}
			var whereExpr string
			if ri.partial != 0 && idxSQL != "" {
				whereExpr = extractSQLiteIndexWhere(idxSQL)
			}
			ts.Indexes = append(ts.Indexes, keySchema{
				Name:    ri.name,
				Columns: cols,
				Unique:  ri.unique != 0,
				Where:   whereExpr,
			})
		}

		// Foreign keys.
		fkRows, err := db.QueryContext(ctx, `
			SELECT id, seq, "table", "from", COALESCE("to", ''), on_update, on_delete
			FROM pragma_foreign_key_list(?)
			ORDER BY id, seq`, rt.name)
		if err != nil {
			return nil, err
		}
		namedFKs := extractSQLiteNamedFKs(rt.createSQL)
		usedFKNames := map[string]bool{}
		type rawFK struct {
			id int
			fk fkSchema
		}
		var rawFKList []rawFK
		for fkRows.Next() {
			var id, seq int
			var refTbl, fromCol, toCol, onUpd, onDel string
			if err := fkRows.Scan(&id, &seq, &refTbl, &fromCol, &toCol, &onUpd, &onDel); err != nil {
				fkRows.Close()
				return nil, err
			}
			if len(rawFKList) == 0 || rawFKList[len(rawFKList)-1].id != id {
				rawFKList = append(rawFKList, rawFK{
					id: id,
					fk: fkSchema{
						RefTable: refTbl,
						OnDelete: strings.ToUpper(onDel),
						OnUpdate: strings.ToUpper(onUpd),
					},
				})
			}
			cur := &rawFKList[len(rawFKList)-1].fk
			cur.Columns = append(cur.Columns, fromCol)
			if toCol != "" {
				cur.RefColumns = append(cur.RefColumns, toCol)
			}
		}
		fkRows.Close()
		if err := fkRows.Err(); err != nil {
			return nil, err
		}
		for _, rfk := range rawFKList {
			fk := rfk.fk
			key := strings.ToLower(strings.Join(fk.Columns, ",") + "->" + fk.RefTable)
			if nm, ok := namedFKs[key]; ok && nm != "" {
				fk.Name = nm
			} else {
				fk.Name = fmt.Sprintf("fk_%s_%s", rt.name, strings.Join(fk.Columns, "_"))
			}
			base := fk.Name
			for suffix := 2; usedFKNames[fk.Name]; suffix++ {
				fk.Name = fmt.Sprintf("%s_%d", base, suffix)
			}
			usedFKNames[fk.Name] = true
			ts.ForeignKeys = append(ts.ForeignKeys, fk)
		}

		out = append(out, ts)
	}

	// Resolve SQLite shorthand `REFERENCES parent` (where RefColumns was omitted and defaults to parent PK).
	pkByTable := map[string][]string{}
	for _, ts := range out {
		pkByTable[strings.ToLower(ts.Name)] = ts.PrimaryKey
	}
	for ti := range out {
		for fi := range out[ti].ForeignKeys {
			fk := &out[ti].ForeignKeys[fi]
			if len(fk.RefColumns) == 0 {
				if pks := pkByTable[strings.ToLower(fk.RefTable)]; len(pks) == len(fk.Columns) {
					fk.RefColumns = slices.Clone(pks)
				}
			}
		}
	}

	return out, nil
}

func isVirtualShadowTable(name string, virtualBases map[string]bool) bool {
	if len(virtualBases) == 0 {
		return false
	}
	for _, suffix := range []string{"_data", "_idx", "_content", "_docsize", "_config", "_node", "_rowid", "_parent"} {
		if base, ok := strings.CutSuffix(name, suffix); ok && virtualBases[base] {
			return true
		}
	}
	return false
}

// sqlTok represents a lightweight SQL token for balanced SQLite DDL parsing.
type sqlTok struct {
	kind  byte // 'w' word/ident, 'q' quoted ident, 's' string, '(' , ')', ',', ';'
	text  string
	ident string // unquoted identifier text
	start int
	end   int
}

func tokenizeSQL(s string) []sqlTok {
	var toks []sqlTok
	for i := 0; i < len(s); {
		c := s[i]
		if unicode.IsSpace(rune(c)) {
			i++
			continue
		}
		if c == '-' && i+1 < len(s) && s[i+1] == '-' {
			i += 2
			for i < len(s) && s[i] != '\n' {
				i++
			}
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '*' {
			i += 2
			for i+1 < len(s) && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			if i+1 < len(s) {
				i += 2
			}
			continue
		}
		switch c {
		case '(', ')', ',', ';':
			toks = append(toks, sqlTok{kind: c, text: s[i : i+1], start: i, end: i + 1})
			i++
			continue
		case '\'':
			start := i
			i++
			for i < len(s) {
				if s[i] == '\'' {
					i++
					if i < len(s) && s[i] == '\'' {
						i++
						continue
					}
					break
				}
				i++
			}
			toks = append(toks, sqlTok{kind: 's', text: s[start:i], start: start, end: i})
			continue
		case '"', '`':
			quote := c
			start := i
			i++
			var id strings.Builder
			for i < len(s) {
				if s[i] == quote {
					i++
					if i < len(s) && s[i] == quote {
						id.WriteByte(quote)
						i++
						continue
					}
					break
				}
				id.WriteByte(s[i])
				i++
			}
			toks = append(toks, sqlTok{kind: 'q', text: s[start:i], ident: id.String(), start: start, end: i})
			continue
		case '[':
			start := i
			i++
			idStart := i
			for i < len(s) && s[i] != ']' {
				i++
			}
			ident := s[idStart:i]
			if i < len(s) {
				i++
			}
			toks = append(toks, sqlTok{kind: 'q', text: s[start:i], ident: ident, start: start, end: i})
			continue
		}
		if unicode.IsLetter(rune(c)) || unicode.IsDigit(rune(c)) || c == '_' || c == '$' {
			start := i
			i++
			for i < len(s) && (unicode.IsLetter(rune(s[i])) || unicode.IsDigit(rune(s[i])) || s[i] == '_' || s[i] == '$') {
				i++
			}
			w := s[start:i]
			toks = append(toks, sqlTok{kind: 'w', text: w, ident: w, start: start, end: i})
			continue
		}
		// Other punctuation/operator byte.
		toks = append(toks, sqlTok{kind: 'o', text: s[i : i+1], start: i, end: i + 1})
		i++
	}
	return toks
}

func findMatchingCloseParen(toks []sqlTok, openIdx int) int {
	if openIdx < 0 || openIdx >= len(toks) || toks[openIdx].kind != '(' {
		return -1
	}
	depth := 0
	for i := openIdx; i < len(toks); i++ {
		switch toks[i].kind {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func extractSQLiteChecks(createSQL string) []checkSchema {
	toks := tokenizeSQL(createSQL)
	var out []checkSchema
	for i := 0; i < len(toks); i++ {
		if toks[i].kind == 'w' && strings.EqualFold(toks[i].text, "CHECK") && i+1 < len(toks) && toks[i+1].kind == '(' {
			closeIdx := findMatchingCloseParen(toks, i+1)
			if closeIdx < 0 {
				continue
			}
			var cname string
			if i >= 2 && toks[i-2].kind == 'w' && strings.EqualFold(toks[i-2].text, "CONSTRAINT") && (toks[i-1].kind == 'w' || toks[i-1].kind == 'q') {
				cname = toks[i-1].ident
			}
			expr := strings.TrimSpace(createSQL[toks[i+1].end:toks[closeIdx].start])
			if expr != "" {
				out = append(out, checkSchema{Name: cname, Expr: expr})
			}
			i = closeIdx
		}
	}
	return out
}

func extractSQLiteGeneratedExpr(createSQL, colName string) string {
	toks := tokenizeSQL(createSQL)
	// Locate top-level table body parentheses.
	bodyOpen := -1
	for i := range toks {
		if toks[i].kind == '(' {
			bodyOpen = i
			break
		}
	}
	if bodyOpen < 0 {
		return ""
	}
	bodyClose := findMatchingCloseParen(toks, bodyOpen)
	if bodyClose < 0 {
		return ""
	}
	// Walk top-level comma-separated column/constraint items.
	itemStart := bodyOpen + 1
	depth := 0
	for i := bodyOpen + 1; i <= bodyClose; i++ {
		if i < bodyClose {
			if toks[i].kind == '(' {
				depth++
				continue
			}
			if toks[i].kind == ')' {
				depth--
				continue
			}
		}
		if i == bodyClose || (toks[i].kind == ',' && depth == 0) {
			if itemStart < i && (toks[itemStart].kind == 'w' || toks[itemStart].kind == 'q') && strings.EqualFold(toks[itemStart].ident, colName) {
				for j := itemStart + 1; j < i; j++ {
					if toks[j].kind == 'w' && strings.EqualFold(toks[j].text, "AS") && j+1 < i && toks[j+1].kind == '(' {
						closeIdx := findMatchingCloseParen(toks, j+1)
						if closeIdx > j+1 && closeIdx <= i {
							return strings.TrimSpace(createSQL[toks[j+1].end:toks[closeIdx].start])
						}
					}
				}
			}
			itemStart = i + 1
		}
	}
	return ""
}

func extractSQLiteNamedUniques(createSQL string) map[string]string {
	res := map[string]string{}
	toks := tokenizeSQL(createSQL)
	for i := 0; i+3 < len(toks); i++ {
		if toks[i].kind == 'w' && strings.EqualFold(toks[i].text, "CONSTRAINT") &&
			(toks[i+1].kind == 'w' || toks[i+1].kind == 'q') &&
			toks[i+2].kind == 'w' && strings.EqualFold(toks[i+2].text, "UNIQUE") &&
			toks[i+3].kind == '(' {
			closeIdx := findMatchingCloseParen(toks, i+3)
			if closeIdx > i+3 {
				cols := extractIdentListFromToks(toks[i+4 : closeIdx])
				if len(cols) > 0 {
					res[strings.ToLower(strings.Join(cols, ","))] = toks[i+1].ident
				}
			}
		}
	}
	return res
}

func extractSQLiteNamedFKs(createSQL string) map[string]string {
	res := map[string]string{}
	toks := tokenizeSQL(createSQL)
	for i := 0; i+4 < len(toks); i++ {
		if toks[i].kind == 'w' && strings.EqualFold(toks[i].text, "CONSTRAINT") &&
			(toks[i+1].kind == 'w' || toks[i+1].kind == 'q') &&
			toks[i+2].kind == 'w' && strings.EqualFold(toks[i+2].text, "FOREIGN") &&
			toks[i+3].kind == 'w' && strings.EqualFold(toks[i+3].text, "KEY") &&
			toks[i+4].kind == '(' {
			closeIdx := findMatchingCloseParen(toks, i+4)
			if closeIdx > i+4 && closeIdx+2 < len(toks) &&
				toks[closeIdx+1].kind == 'w' && strings.EqualFold(toks[closeIdx+1].text, "REFERENCES") &&
				(toks[closeIdx+2].kind == 'w' || toks[closeIdx+2].kind == 'q') {
				cols := extractIdentListFromToks(toks[i+5 : closeIdx])
				refTbl := toks[closeIdx+2].ident
				if len(cols) > 0 && refTbl != "" {
					key := strings.ToLower(strings.Join(cols, ",") + "->" + refTbl)
					res[key] = toks[i+1].ident
				}
			}
		}
	}
	return res
}

func extractIdentListFromToks(toks []sqlTok) []string {
	var cols []string
	depth := 0
	curIdent := ""
	for _, t := range toks {
		switch t.kind {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 && curIdent != "" {
				cols = append(cols, curIdent)
				curIdent = ""
			}
		case 'w', 'q':
			if depth == 0 && curIdent == "" {
				curIdent = t.ident
			}
		}
	}
	if curIdent != "" {
		cols = append(cols, curIdent)
	}
	return cols
}

func extractSQLiteIndexWhere(idxSQL string) string {
	toks := tokenizeSQL(idxSQL)
	for i := 0; i < len(toks); i++ {
		if toks[i].kind == '(' {
			closeIdx := findMatchingCloseParen(toks, i)
			if closeIdx > i {
				for j := closeIdx + 1; j < len(toks); j++ {
					if toks[j].kind == 'w' && strings.EqualFold(toks[j].text, "WHERE") && j+1 < len(toks) {
						endPos := len(idxSQL)
						if toks[len(toks)-1].kind == ';' {
							endPos = toks[len(toks)-1].start
						}
						return strings.TrimSpace(idxSQL[toks[j+1].start:endPos])
					}
				}
			}
			break
		}
	}
	return ""
}

func extractSQLiteIndexExprs(idxSQL string) []string {
	toks := tokenizeSQL(idxSQL)
	for i := 0; i < len(toks); i++ {
		if toks[i].kind == '(' {
			closeIdx := findMatchingCloseParen(toks, i)
			if closeIdx > i {
				var exprs []string
				depth := 0
				segStart := toks[i+1].start
				for j := i + 1; j <= closeIdx; j++ {
					if j < closeIdx {
						if toks[j].kind == '(' {
							depth++
							continue
						}
						if toks[j].kind == ')' {
							depth--
							continue
						}
					}
					if j == closeIdx || (toks[j].kind == ',' && depth == 0) {
						raw := strings.TrimSpace(idxSQL[segStart:toks[j].start])
						if raw != "" {
							exprs = append(exprs, raw)
						}
						if j+1 < closeIdx {
							segStart = toks[j+1].start
						}
					}
				}
				return exprs
			}
			break
		}
	}
	return nil
}

// mapSQLTypeToGo returns the Go type and whether the column requires an explicit dialect SQL type tag
// (`pg:...`, `mysql:...`, or `sqlite:...`) to preserve exact DDL round-trip fidelity.
func mapSQLTypeToGo(driverName, sqlType string) (string, bool) {
	raw := strings.TrimSpace(sqlType)
	rawLower := strings.ToLower(raw)

	if strings.HasSuffix(rawLower, "[]") {
		elemType := strings.TrimSpace(raw[:len(raw)-2])
		elemGo, elemExplicit := mapSQLTypeToGo(driverName, elemType)
		return "deform.Array[" + elemGo + "]", elemExplicit
	}

	// MySQL TINYINT(1) is the canonical MySQL boolean representation.
	if driverName == "mysql" && (rawLower == "tinyint(1)" || strings.HasPrefix(rawLower, "tinyint(1) ") && !strings.Contains(rawLower, "unsigned")) {
		return "bool", false
	}

	// Unsigned integer types (MySQL / SQLite).
	if strings.Contains(rawLower, "unsigned") {
		base := rawLower
		if idx := strings.IndexByte(base, '('); idx >= 0 {
			base = strings.TrimSpace(base[:idx])
		} else {
			base = strings.TrimSpace(strings.ReplaceAll(base, "unsigned", ""))
		}
		switch base {
		case "tinyint":
			return "uint8", false
		case "smallint":
			return "uint16", false
		case "int", "integer", "mediumint":
			return "uint32", base == "mediumint"
		default:
			return "uint64", driverName != "mysql"
		}
	}

	base := rawLower
	hasParams := false
	if idx := strings.IndexByte(base, '('); idx >= 0 {
		hasParams = true
		base = strings.TrimSpace(base[:idx])
	}

	switch {
	case base == "bigint" || base == "int8" || base == "bigserial":
		return "int64", false
	case base == "integer" || base == "int" || base == "int4" || base == "serial":
		if driverName == "sqlite" {
			return "int64", false
		}
		return "int64", false
	case base == "smallint" || base == "int2" || base == "smallserial":
		return "int16", false
	case base == "tinyint":
		return "int8", false
	case base == "mediumint":
		return "int32", driverName == "mysql"
	case base == "boolean" || base == "bool":
		return "bool", false
	case base == "real" || base == "float" || base == "float4":
		if driverName == "sqlite" {
			// SQLite REAL is always 8-byte IEEE 754 float64.
			return "float64", false
		}
		return "float32", false
	case base == "double precision" || base == "double" || base == "float8":
		return "float64", false
	case base == "json" || base == "jsonb":
		return "deform.RawJSON", driverName == "postgres" && base == "json"
	case base == "bytea" || base == "blob" || base == "varbinary" || base == "binary" ||
		base == "longblob" || base == "mediumblob" || base == "tinyblob":
		return "[]byte", driverName == "mysql"
	case base == "date":
		return "time.Time", false
	case strings.HasPrefix(base, "timestamp") || base == "datetime":
		explicit := (driverName == "mysql" && base == "timestamp") ||
			(driverName == "postgres" && base == "timestamp without time zone")
		return "time.Time", explicit
	case base == "text":
		return "string", driverName == "mysql"
	case base == "varchar" || base == "character varying" || base == "char" || base == "character" ||
		base == "longtext" || base == "mediumtext" || base == "tinytext" ||
		base == "nvarchar" || base == "nchar" || base == "clob" ||
		base == "uuid" || base == "numeric" || base == "decimal" ||
		strings.HasPrefix(base, "enum") || strings.HasPrefix(base, "set"):
		return "string", driverName != "sqlite" || hasParams
	}

	// SQLite affinity rules for arbitrary column type names (including empty type in flexible tables).
	if driverName == "sqlite" {
		switch {
		case base == "":
			return "string", false
		case strings.Contains(base, "int"):
			return "int64", false
		case strings.Contains(base, "char") || strings.Contains(base, "clob") || strings.Contains(base, "text"):
			return "string", false
		case strings.Contains(base, "blob"):
			return "[]byte", false
		case strings.Contains(base, "real") || strings.Contains(base, "floa") || strings.Contains(base, "doub"):
			return "float64", false
		default:
			return "string", raw != ""
		}
	}

	// Fallback for dialect-specific / extension / domain types (e.g. PG inet, cidr, xml, tsvector, point, ranges;
	// MySQL time, year, bit, geometry): preserve exact SQL type in dialect tag on string column so generation never aborts.
	return "string", raw != ""
}

func unwrapOuterParens(s string) string {
	for len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' {
		toks := tokenizeSQL(s)
		if len(toks) >= 2 && toks[0].kind == '(' && findMatchingCloseParen(toks, 0) == len(toks)-1 {
			s = strings.TrimSpace(s[1 : len(s)-1])
		} else {
			break
		}
	}
	return s
}

func unwrapCheckExpr(def string) string {
	s := strings.TrimSpace(def)
	if len(s) >= 5 && strings.EqualFold(s[:5], "CHECK") {
		s = strings.TrimSpace(s[5:])
	}
	return unwrapOuterParens(s)
}

func extractParenCols(def string) []string {
	open := strings.IndexByte(def, '(')
	closeIdx := strings.LastIndexByte(def, ')')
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
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
			continue
		}
		if cur.Len() > 0 {
			parts = append(parts, cur.String())
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	var out strings.Builder
	for _, p := range parts {
		lower := strings.ToLower(p)
		switch lower {
		case "id", "url", "uuid", "sql", "ip", "api", "http", "json", "xml":
			out.WriteString(strings.ToUpper(lower))
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		out.WriteString(string(runes))
	}
	res := out.String()
	if res == "" {
		return "Col"
	}
	if unicode.IsDigit([]rune(res)[0]) {
		return "N" + res
	}
	return res
}

func allocUniqueIdent(used map[string]bool, base string) string {
	if !used[base] {
		used[base] = true
		return base
	}
	for i := 2; ; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		if !used[cand] {
			used[cand] = true
			return cand
		}
	}
}

func allocHandleField(used map[string]bool, rawName, prefix string) string {
	cand := toPascal(rawName)
	if !used[cand] {
		used[cand] = true
		return cand
	}
	prefixed := prefix + cand
	return allocUniqueIdent(used, prefixed)
}

type tablePlan struct {
	tbl        tableSchema
	varName    string
	rowName    string
	structName string
	colFields  map[string]string // lower(sql col name) -> Go field name
	colOrder   []string          // Go field names parallel to tbl.Columns
	uqFields   []string
	validUqIdx []int
	idxFields  []string
	validIdx   []int
	fkFields   []string
	validFKIdx []int
	chkFields  []string
	chkNames   []string
	inFKCycle  bool
}

// escapeRawTemplate doubles unquoted '?' into '??' so deform.Raw / deform.RawCond with 0 arguments
// renders literal SQL '?' operators (e.g. PostgreSQL JSONB ?, ?|, ?&) instead of placeholders.
func escapeRawTemplate(s string) string {
	if !strings.ContainsRune(s, '?') {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\'' || c == '"' || c == '`' {
			q := c
			out.WriteByte(c)
			i++
			for i < len(s) {
				out.WriteByte(s[i])
				if s[i] == q {
					i++
					if i < len(s) && s[i] == q {
						out.WriteByte(s[i])
						i++
						continue
					}
					break
				}
				i++
			}
			continue
		}
		if c == '?' {
			out.WriteString("??")
			i++
			continue
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

func findFKCycleTables(plans []tablePlan, byLowerName map[string]int) map[int]bool {
	// Tarjan SCC on multi-table FK edges (ignoring self-loops, which use receiver `t` and create no var cycle).
	n := len(plans)
	adj := make([][]int, n)
	for i := range plans {
		for _, fi := range plans[i].validFKIdx {
			fk := plans[i].tbl.ForeignKeys[fi]
			target, ok := byLowerName[strings.ToLower(fk.RefTable)]
			if ok && target != i {
				adj[i] = append(adj[i], target)
			}
		}
	}

	index := 0
	indices := make([]int, n)
	lowlink := make([]int, n)
	onStack := make([]bool, n)
	for i := range indices {
		indices[i] = -1
	}
	var stack []int
	inCycle := map[int]bool{}

	var strongConnect func(v int)
	strongConnect = func(v int) {
		indices[v] = index
		lowlink[v] = index
		index++
		stack = append(stack, v)
		onStack[v] = true

		for _, w := range adj[v] {
			if indices[w] == -1 {
				strongConnect(w)
				if lowlink[w] < lowlink[v] {
					lowlink[v] = lowlink[w]
				}
			} else if onStack[w] && indices[w] < lowlink[v] {
				lowlink[v] = indices[w]
			}
		}

		if lowlink[v] == indices[v] {
			var scc []int
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			if len(scc) > 1 {
				for _, m := range scc {
					inCycle[m] = true
				}
			}
		}
	}

	for i := range n {
		if indices[i] == -1 {
			strongConnect(i)
		}
	}
	return inCycle
}

func shouldSkipDefault(c columnSchema) bool {
	if !c.Default.Valid || c.Auto || c.Generated {
		return true
	}
	s := strings.TrimSpace(c.Default.String)
	if s == "" {
		return !c.DefaultIsLit || c.GoType != "string"
	}
	if !c.DefaultIsLit {
		upper := strings.ToUpper(unwrapOuterParens(s))
		if upper == "NULL" || strings.HasPrefix(upper, "NULL::") {
			return true
		}
	}
	return false
}

// renderDefaultStmt formats either `d.Default(t.Field, literal)` or `d.DefaultExpr(t.Field, deform.Raw[GoType](expr))`.
func renderDefaultStmt(field string, c columnSchema) string {
	raw := c.Default.String
	if c.DefaultIsLit {
		if lit, ok := formatGoLiteralForMySQLDefault(c.GoType, c.EnumName != "", raw); ok {
			return fmt.Sprintf("\td.Default(t.%s, %s)\n", field, lit)
		}
		// Fallback to quoted SQL string literal inside Raw expression.
		sqlLit := "'" + strings.ReplaceAll(raw, "'", "''") + "'"
		return fmt.Sprintf("\td.DefaultExpr(t.%s, deform.Raw[%s](%q)) // TODO: review\n", field, c.GoType, escapeRawTemplate(sqlLit))
	}
	expr := escapeRawTemplate(strings.TrimSpace(raw))
	return fmt.Sprintf("\td.DefaultExpr(t.%s, deform.Raw[%s](%q)) // TODO: review\n", field, c.GoType, expr)
}

func formatGoLiteralForMySQLDefault(goType string, isEnum bool, val string) (string, bool) {
	if isEnum {
		return fmt.Sprintf("%s(%q)", goType, val), true
	}
	switch goType {
	case "string":
		return strconv.Quote(val), true
	case "bool":
		switch strings.ToLower(strings.TrimSpace(val)) {
		case "1", "true", "b'1'":
			return "true", true
		case "0", "false", "b'0'":
			return "false", true
		}
	case "int64", "int32", "int16", "int8":
		if n, err := strconv.ParseInt(strings.TrimSpace(val), 10, 64); err == nil {
			return strconv.FormatInt(n, 10), true
		}
	case "uint64", "uint32", "uint16", "uint8":
		if n, err := strconv.ParseUint(strings.TrimSpace(val), 10, 64); err == nil {
			return strconv.FormatUint(n, 10), true
		}
	case "float64", "float32":
		if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
			return strconv.FormatFloat(f, 'g', -1, 64), true
		}
	}
	return "", false
}

func mapRefActionConst(act string) string {
	switch strings.ToUpper(strings.TrimSpace(act)) {
	case "CASCADE":
		return "deform.Cascade"
	case "RESTRICT":
		return "deform.Restrict"
	case "SET NULL":
		return "deform.SetNull"
	case "SET DEFAULT":
		return "deform.SetDefault"
	default:
		return ""
	}
}

func generateCode(driverName, pkgName string, enums []enumSchema, tables []tableSchema) ([]byte, error) {
	needDeform := len(enums) > 0 || len(tables) > 0
	needTime := false
	for _, tbl := range tables {
		for _, c := range tbl.Columns {
			if strings.Contains(c.GoType, "time.Time") {
				needTime = true
			}
		}
	}

	usedTop := map[string]bool{}
	enumTypeNames := make([]string, len(enums))
	enumByRaw := map[string]string{}
	for i, e := range enums {
		tn := allocUniqueIdent(usedTop, toPascal(e.Name))
		enumTypeNames[i] = tn
		enumByRaw[e.Name] = tn
	}

	plans := make([]tablePlan, len(tables))
	byLowerName := map[string]int{}
	for i, tbl := range tables {
		base := toPascal(tbl.Name)
		varName := allocUniqueIdent(usedTop, base)
		rowName := allocUniqueIdent(usedTop, varName+"Row")
		structName := allocUniqueIdent(usedTop, varName+"Table")
		byLowerName[strings.ToLower(tbl.Name)] = i

		usedFields := map[string]bool{"Meta": true}
		colFields := map[string]string{}
		colOrder := make([]string, len(tbl.Columns))
		for ci := range tbl.Columns {
			if tbl.Columns[ci].EnumName != "" {
				if tn, ok := enumByRaw[tbl.Columns[ci].EnumName]; ok {
					tbl.Columns[ci].GoType = tn
				}
			}
			fn := allocUniqueIdent(usedFields, toPascal(tbl.Columns[ci].Name))
			colOrder[ci] = fn
			colFields[strings.ToLower(tbl.Columns[ci].Name)] = fn
		}
		uqFields := make([]string, len(tbl.Uniques))
		var validUqIdx []int
		for ui, u := range tbl.Uniques {
			if len(u.Columns) == 0 {
				continue
			}
			okCols := true
			for _, cn := range u.Columns {
				if _, ok := colFields[strings.ToLower(cn)]; !ok {
					okCols = false
					break
				}
			}
			if !okCols {
				continue
			}
			uqFields[ui] = allocHandleField(usedFields, u.Name, "Uq")
			validUqIdx = append(validUqIdx, ui)
		}
		idxFields := make([]string, len(tbl.Indexes))
		var validIdx []int
		for ii, idx := range tbl.Indexes {
			if len(idx.Columns) == 0 {
				continue
			}
			idxFields[ii] = allocHandleField(usedFields, idx.Name, "Idx")
			validIdx = append(validIdx, ii)
		}
		chkFields := make([]string, len(tbl.Checks))
		chkNames := make([]string, len(tbl.Checks))
		usedChkSQLNames := map[string]bool{}
		for ci, ch := range tbl.Checks {
			nm := ch.Name
			if nm == "" {
				nm = fmt.Sprintf("chk_%s_%d", tbl.Name, ci+1)
			}
			baseNm := nm
			for sfx := 2; usedChkSQLNames[nm]; sfx++ {
				nm = fmt.Sprintf("%s_%d", baseNm, sfx)
			}
			usedChkSQLNames[nm] = true
			chkNames[ci] = nm
			chkFields[ci] = allocHandleField(usedFields, nm, "Chk")
		}

		plans[i] = tablePlan{
			tbl:        tbl,
			varName:    varName,
			rowName:    rowName,
			structName: structName,
			colFields:  colFields,
			colOrder:   colOrder,
			uqFields:   uqFields,
			validUqIdx: validUqIdx,
			idxFields:  idxFields,
			validIdx:   validIdx,
			chkFields:  chkFields,
			chkNames:   chkNames,
		}
	}

	// Validate ForeignKey column mappings against introspected target tables and allocate FK handle fields.
	for i := range plans {
		usedFields := map[string]bool{"Meta": true}
		for _, f := range plans[i].colOrder {
			usedFields[f] = true
		}
		for _, f := range plans[i].uqFields {
			usedFields[f] = true
		}
		for _, f := range plans[i].idxFields {
			usedFields[f] = true
		}
		for _, f := range plans[i].chkFields {
			usedFields[f] = true
		}

		plans[i].fkFields = make([]string, len(plans[i].tbl.ForeignKeys))
		for fi, fk := range plans[i].tbl.ForeignKeys {
			refIdx, ok := byLowerName[strings.ToLower(fk.RefTable)]
			if !ok || len(fk.Columns) == 0 || len(fk.Columns) != len(fk.RefColumns) {
				continue
			}
			allResolved := true
			for _, lc := range fk.Columns {
				if _, ok := plans[i].colFields[strings.ToLower(lc)]; !ok {
					allResolved = false
					break
				}
			}
			for _, rc := range fk.RefColumns {
				if _, ok := plans[refIdx].colFields[strings.ToLower(rc)]; !ok {
					allResolved = false
					break
				}
			}
			if !allResolved {
				continue
			}
			plans[i].fkFields[fi] = allocHandleField(usedFields, fk.Name, "Fk")
			plans[i].validFKIdx = append(plans[i].validFKIdx, fi)
		}
	}

	inCycle := findFKCycleTables(plans, byLowerName)
	var cyclePlanIdxs []int
	for i := range plans {
		if inCycle[i] {
			plans[i].inFKCycle = true
			cyclePlanIdxs = append(cyclePlanIdxs, i)
		}
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, "// Code generated by deformgen. DO NOT EDIT? No: edit this file directly after generation.\n")
	fmt.Fprintf(&buf, "// deformgen runs once and never overwrites an existing file.\n\n")
	fmt.Fprintf(&buf, "package %s\n\n", pkgName)
	if needDeform || needTime {
		fmt.Fprintf(&buf, "import (\n")
		if needTime {
			fmt.Fprintf(&buf, "\t\"time\"\n")
			if needDeform {
				fmt.Fprintf(&buf, "\n")
			}
		}
		if needDeform {
			fmt.Fprintf(&buf, "\t\"github.com/ecospec/go-deform\"\n")
		}
		fmt.Fprintf(&buf, ")\n\n")
	}

	for i, e := range enums {
		tn := enumTypeNames[i]
		fmt.Fprintf(&buf, "type %s string\n\n", tn)
		usedConsts := map[string]bool{}
		constNames := make([]string, len(e.Labels))
		fmt.Fprintf(&buf, "const (\n")
		for li, l := range e.Labels {
			cn := allocUniqueIdent(usedConsts, tn+toPascal(l))
			constNames[li] = cn
			fmt.Fprintf(&buf, "\t%s %s = %q\n", cn, tn, l)
		}
		fmt.Fprintf(&buf, ")\n\n")
		fmt.Fprintf(&buf, "func (%s) SQLType() deform.SQLType {\n\treturn deform.Enum(%q", tn, e.Name)
		for _, cn := range constNames {
			fmt.Fprintf(&buf, ", %s", cn)
		}
		fmt.Fprintf(&buf, ")\n}\n\n")
	}

	for pi, p := range plans {
		tbl := p.tbl
		fmt.Fprintf(&buf, "type %s struct {\n", p.rowName)
		for ci, c := range tbl.Columns {
			gt := c.GoType
			if c.Nullable {
				gt = "*" + gt
			}
			fmt.Fprintf(&buf, "\t%s %s\n", p.colOrder[ci], gt)
		}
		fmt.Fprintf(&buf, "}\n\n")

		fmt.Fprintf(&buf, "type %s struct {\n", p.structName)
		if tbl.Schema != "" && tbl.Schema != "public" && driverName != "sqlite" {
			fmt.Fprintf(&buf, "\tdeform.Meta `table:%q schema:%q`\n", tbl.Name, tbl.Schema)
		} else {
			fmt.Fprintf(&buf, "\tdeform.Meta `table:%q`\n", tbl.Name)
		}
		for ci, c := range tbl.Columns {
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
			if strings.EqualFold(c.SQLType, "date") {
				tag += ",type:date"
			} else if c.ExplicitTag && c.SQLType != "" {
				switch driverName {
				case "postgres":
					tag += ",pg:" + c.SQLType
				case "mysql":
					tag += ",mysql:" + c.SQLType
				case "sqlite":
					tag += ",sqlite:" + c.SQLType
				}
			}
			fmt.Fprintf(&buf, "\t%s %s[%s] `db:%q`\n", p.colOrder[ci], colType, c.GoType, tag)
		}
		for _, ui := range p.validUqIdx {
			u := tbl.Uniques[ui]
			fmt.Fprintf(&buf, "\t%s deform.Unique `name:%q`\n", p.uqFields[ui], u.Name)
		}
		for _, ii := range p.validIdx {
			idx := tbl.Indexes[ii]
			fmt.Fprintf(&buf, "\t%s deform.Index `name:%q`\n", p.idxFields[ii], idx.Name)
		}
		for _, fi := range p.validFKIdx {
			fk := tbl.ForeignKeys[fi]
			fmt.Fprintf(&buf, "\t%s deform.ForeignKey `name:%q`\n", p.fkFields[fi], fk.Name)
		}
		for ci := range tbl.Checks {
			fmt.Fprintf(&buf, "\t%s deform.Check `name:%q`\n", p.chkFields[ci], p.chkNames[ci])
		}
		fmt.Fprintf(&buf, "}\n\n")

		var defBody bytes.Buffer
		for ci, c := range tbl.Columns {
			field := p.colOrder[ci]
			if !shouldSkipDefault(c) {
				defBody.WriteString(renderDefaultStmt(field, c))
			}
			if c.Generated {
				if c.GenExpr != "" {
					storage := "Stored"
					if c.GenVirtual {
						storage = "Virtual"
					}
					fmt.Fprintf(&defBody, "\td.Generated(t.%s, deform.Raw[%s](%q)).%s() // TODO: review\n", field, c.GoType, escapeRawTemplate(c.GenExpr), storage)
				} else {
					fmt.Fprintf(&defBody, "\t// TODO: review generated column %s\n", c.Name)
				}
			}
		}
		for _, ui := range p.validUqIdx {
			u := tbl.Uniques[ui]
			cols := make([]string, len(u.Columns))
			for k, cn := range u.Columns {
				cols[k] = "t." + p.colFields[strings.ToLower(cn)]
			}
			fmt.Fprintf(&defBody, "\td.Unique(t.%s, %s)\n", p.uqFields[ui], strings.Join(cols, ", "))
		}
		for _, ii := range p.validIdx {
			idx := tbl.Indexes[ii]
			keys := make([]string, 0, len(idx.Columns))
			for _, cn := range idx.Columns {
				if fn, ok := p.colFields[strings.ToLower(cn)]; ok {
					keys = append(keys, "t."+fn)
				} else {
					keys = append(keys, fmt.Sprintf("deform.Raw[any](%q)", escapeRawTemplate(cn)))
				}
			}
			fmt.Fprintf(&defBody, "\td.Index(t.%s, %s)", p.idxFields[ii], strings.Join(keys, ", "))
			if idx.Unique {
				defBody.WriteString(".Unique()")
			}
			if idx.Where != "" {
				fmt.Fprintf(&defBody, ".Where(deform.RawCond(%q))", escapeRawTemplate(idx.Where))
			}
			defBody.WriteByte('\n')
		}
		for _, fi := range p.validFKIdx {
			fk := tbl.ForeignKeys[fi]
			refIdx := byLowerName[strings.ToLower(fk.RefTable)]
			localCols := make([]string, len(fk.Columns))
			for k, lc := range fk.Columns {
				localCols[k] = "t." + p.colFields[strings.ToLower(lc)]
			}
			refPrefix := plans[refIdx].varName
			if refIdx == pi {
				// Self-referential FK uses receiver t to avoid Go package var initialization cycle.
				refPrefix = "t"
			}
			refCols := make([]string, len(fk.RefColumns))
			for k, rc := range fk.RefColumns {
				refCols[k] = refPrefix + "." + plans[refIdx].colFields[strings.ToLower(rc)]
			}
			fmt.Fprintf(&defBody, "\td.ForeignKey(t.%s, %s).References(%s)",
				p.fkFields[fi], strings.Join(localCols, ", "), strings.Join(refCols, ", "))
			if act := mapRefActionConst(fk.OnDelete); act != "" {
				fmt.Fprintf(&defBody, ".OnDelete(%s)", act)
			}
			if act := mapRefActionConst(fk.OnUpdate); act != "" {
				fmt.Fprintf(&defBody, ".OnUpdate(%s)", act)
			}
			defBody.WriteByte('\n')
		}
		for ci, ch := range tbl.Checks {
			fmt.Fprintf(&defBody, "\td.Check(t.%s, deform.RawCond(%q)) // TODO: review\n", p.chkFields[ci], escapeRawTemplate(ch.Expr))
		}

		if defBody.Len() > 0 {
			fmt.Fprintf(&buf, "func (t %s) DefineTable(d *deform.TableDef) {\n%s}\n\n", p.structName, defBody.String())
		}

		if p.inFKCycle {
			fmt.Fprintf(&buf, "var %s %s\n\n", p.varName, p.structName)
		} else {
			fmt.Fprintf(&buf, "var %s = deform.NewTable(%s{})\n\n", p.varName, p.structName)
		}
		fmt.Fprintf(&buf, "func Read%s(r *deform.Row) %s {\n\treturn %s{\n", p.varName, p.rowName, p.rowName)
		for ci := range tbl.Columns {
			fmt.Fprintf(&buf, "\t\t%s: r.Get(%s.%s),\n", p.colOrder[ci], p.varName, p.colOrder[ci])
		}
		fmt.Fprintf(&buf, "\t}\n}\n\n")
	}

	if len(cyclePlanIdxs) > 0 {
		fmt.Fprintf(&buf, "func init() {\n")
		for _, idx := range cyclePlanIdxs {
			fmt.Fprintf(&buf, "\t%s = deform.NewTable(%s{})\n", plans[idx].varName, plans[idx].structName)
		}
		fmt.Fprintf(&buf, "}\n")
	}

	return buf.Bytes(), nil
}
