package deform

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unique"

	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/internal/ast"
)

type exprMeta struct {
	VIP int `json:"vip_level"`
}
type exprTable struct {
	Meta      `table:"users" schema:"auth"`
	ID        Col[int64]        `db:"id,pk,auto"`
	ManagerID NullCol[int64]    `db:"manager_id"`
	Name      Col[string]       `db:"name"`
	Balance   Col[int64]        `db:"balance,default"`
	Data      JSONCol[exprMeta] `db:"meta"`
}

func usersForExpr() exprTable { return NewTable(exprTable{}) }

func checkExprSQL(t *testing.T, d ast.DialectSpec, n ast.Node, want string, wantArgs ...any) {
	t.Helper()
	got, args, err := ast.Compile(d, n)
	if err != nil || got != want || len(args) != len(wantArgs) || (len(args) > 0 && !reflect.DeepEqual(args, wantArgs)) {
		t.Fatalf("got %q args=%#v err=%v; want %q args=%#v", got, args, err, want, wantArgs)
	}
}

func TestTable_MetadataAndClones(t *testing.T) {
	u := usersForExpr()
	var source TableSource = u
	gotIdent := source.TableAST()
	if gotIdent.Schema != "auth" || gotIdent.Name != "users" || gotIdent.UID == 0 || source.TableHandle() != unique.Make(gotIdent) {
		t.Fatal("table identity not initialized")
	}
	for _, c := range []interface{ columnInfo() columnMeta }{u.ID, u.ManagerID, u.Name, u.Balance, u.Data} {
		info := c.columnInfo()
		if info.ident != gotIdent || info.handle != source.TableHandle() || info.name == "" {
			t.Fatalf("column identity: %+v", info)
		}
	}
	id, balance := u.ID.columnInfo(), u.Balance.columnInfo()
	if !id.pk || !id.auto || id.hasDefault || !balance.hasDefault {
		t.Fatal("db flags lost")
	}
	mgr := Alias(u, "mgr")
	tenant := InSchema(mgr, "tenant")
	if u.TableAST() != gotIdent || mgr.TableAST().Schema != "auth" || tenant.TableAST().Alias != "mgr" || !tenant.TableAST().SchemaExplicit {
		t.Fatal("clone mutated source or lost metadata")
	}
	for _, c := range []interface{ columnInfo() columnMeta }{tenant.ID, tenant.ManagerID, tenant.Name, tenant.Balance, tenant.Data} {
		if c.columnInfo().handle != tenant.TableHandle() || c.columnInfo().ident != tenant.TableAST() {
			t.Fatal("clone did not rebind all columns")
		}
	}
	if mgr.TableHandle() == u.TableHandle() || tenant.TableHandle() == mgr.TableHandle() {
		t.Fatal("clone handle not refreshed")
	}
	if !tenant.ID.columnInfo().pk || !tenant.ID.columnInfo().auto || !tenant.Balance.columnInfo().hasDefault {
		t.Fatal("clone lost flags")
	}
	checkExprSQL(t, postgres.New(), Raw[int]("? ? ?", u, mgr, tenant), `"auth"."users" "auth"."users" AS "mgr" "tenant"."users" AS "mgr"`)
	checkExprSQL(t, postgres.New(), tenant.ID, `"mgr"."id"`)
	sql, _, err := ast.CompileWithSchema(postgres.New(), "client", Raw[int]("? ? ?", u, InSchema(u, "explicit"), InSchema(u, "")))
	if err != nil || sql != `"client"."users" "explicit"."users" "users"` {
		t.Fatalf("schema precedence: %s %v", sql, err)
	}
	for _, d := range []ast.DialectSpec{postgres.New(), mysql.New(mysql.WithSchemaMode(mysql.SchemaAsPrefix)), sqlite.New(sqlite.WithSchemaMode(sqlite.SchemaAsAttached))} {
		t.Run(d.Name(), func(t *testing.T) {
			t.Parallel()
			for range 20 {
				clone := Alias(InSchema(usersForExpr(), "tenant"), "u")
				checkExprSQL(t, d, clone.Data, quoteExprIdent(d, "u")+"."+quoteExprIdent(d, "meta"))
			}
		})
	}
}

func quoteExprIdent(d ast.DialectSpec, s string) string {
	if d.Name() == "mysql" {
		return "`" + s + "`"
	}
	return `"` + s + `"`
}

func TestTable_Validation(t *testing.T) {
	cases := []struct {
		name string
		run  func()
	}{
		{"not_struct", func() { NewTable(1) }},
		{"pointer", func() { NewTable(&exprTable{}) }},
		{"missing_meta", func() {
			NewTable(struct {
				ID Col[int64] `db:"id"`
			}{})
		}},
		{"named_meta", func() {
			NewTable(struct {
				M Meta `table:"users"`
			}{})
		}},
		{"pointer_meta", func() {
			NewTable(struct {
				*Meta `table:"users"`
			}{})
		}},
		{"missing_table", func() { NewTable(struct{ Meta }{}) }},
		{"empty_table", func() {
			NewTable(struct {
				Meta `table:" "`
			}{})
		}},
		{"missing_db", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   Col[int64]
			}{})
		}},
		{"empty_db", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   Col[int64] `db:""`
			}{})
		}},
		{"missing_column_name", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   Col[int64] `db:",pk"`
			}{})
		}},
		{"unknown_flag", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   Col[int64] `db:"id,typo"`
			}{})
		}},
		{"empty_flag", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   Col[int64] `db:"id,"`
			}{})
		}},
		{"non_column", func() {
			NewTable(struct {
				Meta `table:"users"`
				ID   int `db:"id"`
			}{})
		}},
		{"private_column", func() {
			NewTable(struct {
				Meta `table:"users"`
				id   Col[int64] `db:"id"`
			}{})
		}},
		{"uninitialized_alias", func() { Alias(exprTable{}, "u") }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected invalid table panic")
				}
			}()
			tt.run()
		})
	}
}

func TestTable_EmptyAliasRejected(t *testing.T) {
	u := usersForExpr()
	bad := Alias(Alias(u, "mgr"), "")
	if _, _, err := ast.Compile(postgres.New(), bad.ID); err == nil {
		t.Fatal("expected empty alias to return error")
	}
}

func TestRaw_ValidatesCountBeforeRendering(t *testing.T) {
	bad := ast.NodeFunc(func(*ast.Writer) error { return errors.New("must not render") })
	for _, node := range []ast.Node{Raw[int]("? ?", bad), RawCond("?", bad, 1)} {
		if _, _, err := ast.Compile(postgres.New(), node); !errors.Is(err, ErrRawArgMismatch) {
			t.Fatalf("expected argument mismatch before rendering, got %v", err)
		}
	}
}

// This method set catches drift between nullable columns and computed expressions.
type intExprOps interface {
	Expr[int64]
	Eq(int64) BoolExpr
	Neq(int64) BoolExpr
	EqCol(Expr[int64]) BoolExpr
	NeqCol(Expr[int64]) BoolExpr
	EqOpt(*int64) BoolExpr
	Gt(int64) BoolExpr
	Gte(int64) BoolExpr
	Lt(int64) BoolExpr
	Lte(int64) BoolExpr
	GtExpr(Expr[int64]) BoolExpr
	GteExpr(Expr[int64]) BoolExpr
	LtExpr(Expr[int64]) BoolExpr
	LteExpr(Expr[int64]) BoolExpr
	Between(int64, int64) BoolExpr
	NotBetween(int64, int64) BoolExpr
	IsNull() BoolExpr
	IsNotNull() BoolExpr
	IsDistinctFrom(int64) BoolExpr
	IsNotDistinctFrom(int64) BoolExpr
	In(...int64) BoolExpr
	NotIn(...int64) BoolExpr
	InSub(ColSubquery[int64]) BoolExpr
	NotInSub(ColSubquery[int64]) BoolExpr
	Like(string) BoolExpr
	NotLike(string) BoolExpr
	ILike(string) BoolExpr
	Add(int64) ScalarExpr[int64]
	Sub(int64) ScalarExpr[int64]
	Mul(int64) ScalarExpr[int64]
	Div(int64) ScalarExpr[int64]
	AddExpr(Expr[int64]) ScalarExpr[int64]
	SubExpr(Expr[int64]) ScalarExpr[int64]
	MulExpr(Expr[int64]) ScalarExpr[int64]
	DivExpr(Expr[int64]) ScalarExpr[int64]
	Asc() OrderExpr
	Desc() OrderExpr
	AscNullsFirst() OrderExpr
	DescNullsLast() OrderExpr
	As(string) ScalarExpr[int64]
}

type exprSub[V any] struct{ ast.Node }

func (exprSub[V]) colSubqueryType(V) {}

func TestExpr_ColumnAndScalarOperators(t *testing.T) {
	u := usersForExpr()
	for _, base := range []struct {
		name, sql string
		col       intExprOps
	}{
		{"column", `"users"."id"`, u.ID}, {"nullable", `"users"."manager_id"`, u.ManagerID}, {"scalar", `CAST("users"."id" AS BIGINT)`, CastInt(u.ID)}, {"aggregate", `SUM("users"."balance")`, Sum(u.Balance)},
	} {
		t.Run(base.name, func(t *testing.T) {
			c := base.col
			sub := exprSub[int64]{Raw[int64]("SELECT ?", int64(2))}
			cases := []struct {
				name   string
				node   ast.Node
				suffix string
				args   []any
			}{
				{"eq", c.Eq(2), " = $1", []any{int64(2)}}, {"neq", c.Neq(2), " <> $1", []any{int64(2)}},
				{"eq_col", c.EqCol(u.Balance), ` = "users"."balance"`, nil}, {"neq_col", c.NeqCol(u.ManagerID), ` <> "users"."manager_id"`, nil},
				{"eq_opt", c.EqOpt(new(int64(0))), " = $1", []any{int64(0)}},
				{"gt", c.Gt(2), " > $1", []any{int64(2)}}, {"gte", c.Gte(2), " >= $1", []any{int64(2)}}, {"lt", c.Lt(2), " < $1", []any{int64(2)}}, {"lte", c.Lte(2), " <= $1", []any{int64(2)}},
				{"gt_expr", c.GtExpr(u.Balance), ` > "users"."balance"`, nil}, {"gte_expr", c.GteExpr(u.Balance), ` >= "users"."balance"`, nil}, {"lt_expr", c.LtExpr(u.Balance), ` < "users"."balance"`, nil}, {"lte_expr", c.LteExpr(u.Balance), ` <= "users"."balance"`, nil},
				{"between", c.Between(1, 3), " BETWEEN $1 AND $2", []any{int64(1), int64(3)}}, {"not_between", c.NotBetween(1, 3), " NOT BETWEEN $1 AND $2", []any{int64(1), int64(3)}},
				{"null", c.IsNull(), " IS NULL", nil}, {"not_null", c.IsNotNull(), " IS NOT NULL", nil},
				{"distinct", c.IsDistinctFrom(2), " IS DISTINCT FROM $1", []any{int64(2)}}, {"not_distinct", c.IsNotDistinctFrom(2), " IS NOT DISTINCT FROM $1", []any{int64(2)}},
				{"in", c.In(1, 2), " IN ($1, $2)", []any{int64(1), int64(2)}}, {"not_in", c.NotIn(1, 2), " NOT IN ($1, $2)", []any{int64(1), int64(2)}},
				{"in_sub", c.InSub(sub), " IN (SELECT $1)", []any{int64(2)}}, {"not_in_sub", c.NotInSub(sub), " NOT IN (SELECT $1)", []any{int64(2)}},
				{"like", c.Like("a%"), " LIKE $1", []any{"a%"}}, {"not_like", c.NotLike("a%"), " NOT LIKE $1", []any{"a%"}}, {"ilike", c.ILike("a%"), " ILIKE $1", []any{"a%"}},
				{"asc", c.Asc(), " ASC", nil}, {"desc", c.Desc(), " DESC", nil}, {"nulls_first", c.AscNullsFirst(), " ASC NULLS FIRST", nil}, {"nulls_last", c.DescNullsLast(), " DESC NULLS LAST", nil},
				{"alias", c.As(`a"b`), "", nil},
			}
			checkExprSQL(t, postgres.New(), SubSelect(c.As(`a"b`)), "SELECT "+base.sql+` AS "a""b"`)
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) { checkExprSQL(t, postgres.New(), tt.node, base.sql+tt.suffix, tt.args...) })
			}
			for _, tt := range []struct {
				node ast.Node
				op   string
				rhs  string
				args []any
			}{
				{c.Add(2), "+", "$1", []any{int64(2)}}, {c.Sub(2), "-", "$1", []any{int64(2)}}, {c.Mul(2), "*", "$1", []any{int64(2)}}, {c.Div(2), "/", "$1", []any{int64(2)}},
				{c.AddExpr(u.Balance), "+", `"users"."balance"`, nil}, {c.SubExpr(u.Balance), "-", `"users"."balance"`, nil}, {c.MulExpr(u.Balance), "*", `"users"."balance"`, nil}, {c.DivExpr(u.Balance), "/", `"users"."balance"`, nil},
			} {
				checkExprSQL(t, postgres.New(), tt.node, "("+base.sql+" "+tt.op+" "+tt.rhs+")", tt.args...)
			}
			checkExprSQL(t, postgres.New(), c.In(), "1 = 0")
			checkExprSQL(t, postgres.New(), c.NotIn(), "1 = 1")
			if !isNoOp(c.EqOpt(nil)) {
				t.Fatal("nil optional value must be a no-op")
			}
		})
	}
}

func TestRaw_ComposedOperandPrecedence(t *testing.T) {
	checkExprSQL(t, postgres.New(), Raw[int]("1 + 2").Mul(3), "((1 + 2) * $1)", 3)
	checkExprSQL(t, postgres.New(), Val(3).MulExpr(Raw[int]("1 + 2")), "($1 * (1 + 2))", 3)
	checkExprSQL(t, postgres.New(), Raw[bool]("TRUE OR FALSE").Eq(false), "(TRUE OR FALSE) = $1", false)
	checkExprSQL(t, postgres.New(), And(RawCond("1 = 1 OR 0 = 1"), False()), "((1 = 1 OR 0 = 1) AND 1 = 0)")
	checkExprSQL(t, postgres.New(), Or(RawCond("1 = 0 AND 0 = 1"), True()), "((1 = 0 AND 0 = 1) OR 1 = 1)")
}

func TestExpr_TableAliasEmptyInFilterWindowAndCase(t *testing.T) {
	u := usersForExpr()
	mgr := Alias(u, "mgr")
	cond := And(u.ID.EqCol(mgr.ManagerID), u.ManagerID.EqOpt(nil), u.ID.In(), u.Name.ILike("a%"))
	checkExprSQL(t, mysql.New(), cond, "(`users`.`id` = `mgr`.`manager_id` AND 1 = 0 AND LOWER(`users`.`name`) LIKE LOWER(?))", "a%")
	checkExprSQL(t, sqlite.New(), u.Name.ILike("a%"), `LOWER("users"."name") LIKE LOWER(?)`, "a%")
	checkExprSQL(t, mysql.New(), u.ID.IsDistinctFrom(2), "NOT (`users`.`id` <=> ?)", int64(2))
	checkExprSQL(t, mysql.New(), u.ID.IsNotDistinctFrom(2), "`users`.`id` <=> ?", int64(2))
	checkExprSQL(t, mysql.New(), u.ID.AscNullsFirst(), "`users`.`id` ASC")
	checkExprSQL(t, mysql.New(), u.ID.DescNullsLast(), "`users`.`id` DESC")
	checkExprSQL(t, postgres.New(), And(u.ID.Eq(1), Or(u.ID.Eq(2), u.ID.Eq(3))), `("users"."id" = $1 AND ("users"."id" = $2 OR "users"."id" = $3))`, int64(1), int64(2), int64(3))
	checkExprSQL(t, postgres.New(), Not(u.ID.Eq(1)), `NOT ("users"."id" = $1)`, int64(1))
	checkExprSQL(t, postgres.New(), True(), "1 = 1")
	checkExprSQL(t, postgres.New(), False(), "1 = 0")
	for _, n := range []BoolExpr{NoOpCond{}, And(), Or(), And(NoOpCond{}, u.ID.EqOpt(nil)), Or(NoOpCond{}), Not(NoOpCond{})} {
		if !isNoOp(n) {
			t.Fatalf("no-op lost: %T", n)
		}
		checkExprSQL(t, postgres.New(), n, "")
	}
	checkExprSQL(t, postgres.New(), And(NoOpCond{}, u.ID.Eq(1)), `"users"."id" = $1`, int64(1))
}

func TestExpr_ScalarHelpersAndCaseBranches(t *testing.T) {
	u := usersForExpr()
	checkExprSQL(t, postgres.New(), Val(0).Eq(0), "$1 = $2", 0, 0)
	checkExprSQL(t, postgres.New(), CoalesceVal(Sum(u.Balance), int64(0)).Gte(100000), `COALESCE(SUM("users"."balance"), $1) >= $2`, int64(0), int64(100000))
	checkExprSQL(t, postgres.New(), Coalesce(u.ManagerID, u.ID, Val(int64(0))), `COALESCE("users"."manager_id", "users"."id", $1)`, int64(0))
	checkExprSQL(t, postgres.New(), NullIf(u.ID, u.ManagerID), `NULLIF("users"."id", "users"."manager_id")`)
	for _, tt := range []struct {
		d                            ast.DialectSpec
		floatType, intType, textType string
	}{
		{postgres.New(), "DOUBLE PRECISION", "BIGINT", "TEXT"}, {mysql.New(), "DOUBLE", "SIGNED", "CHAR"}, {sqlite.New(), "REAL", "INTEGER", "TEXT"},
	} {
		c := quoteExprIdent(tt.d, "users") + "." + quoteExprIdent(tt.d, "balance")
		checkExprSQL(t, tt.d, CastFloat(u.Balance), "CAST("+c+" AS "+tt.floatType+")")
		checkExprSQL(t, tt.d, CastInt(u.Balance), "CAST("+c+" AS "+tt.intType+")")
		checkExprSQL(t, tt.d, CastText(u.Balance), "CAST("+c+" AS "+tt.textType+")")
	}
	checkExprSQL(t, postgres.New(), CastFloat(u.Balance).GtExpr(Avg(u.Balance)), `CAST("users"."balance" AS DOUBLE PRECISION) > AVG("users"."balance")`)
	base := When(u.Balance.Gte(100), Val("VIP"))
	left := base.When(u.Balance.Gte(50), Val("MID"))
	right := base.When(u.Balance.Gte(10), Val("LOW"))
	checkExprSQL(t, postgres.New(), base.Else(Val("REG")), `CASE WHEN "users"."balance" >= $1 THEN $2 ELSE $3 END`, int64(100), "VIP", "REG")
	checkExprSQL(t, postgres.New(), left.End(), `CASE WHEN "users"."balance" >= $1 THEN $2 WHEN "users"."balance" >= $3 THEN $4 END`, int64(100), "VIP", int64(50), "MID")
	checkExprSQL(t, postgres.New(), right.Else(Val("REG")).Asc(), `CASE WHEN "users"."balance" >= $1 THEN $2 WHEN "users"."balance" >= $3 THEN $4 ELSE $5 END ASC`, int64(100), "VIP", int64(10), "LOW", "REG")
	if _, _, err := ast.Compile(postgres.New(), When(NoOpCond{}, Val(1)).Else(Val(0))); err == nil {
		t.Fatal("CASE WHEN NoOpCond accepted")
	}
	checkExprSQL(t, postgres.New(), When(True(), Val(1)).Else(Val(0)), "CASE WHEN 1 = 1 THEN $1::bigint ELSE $2::bigint END", 1, 0)
	if _, _, err := ast.Compile(postgres.New(), Coalesce[int]()); err == nil {
		t.Fatal("empty COALESCE accepted")
	}
}

func TestRaw_EscapedQuestionMarkAndArgMismatch(t *testing.T) {
	u := usersForExpr()
	checkExprSQL(t, postgres.New(), RawCond("? ?? ?", u.Data, "vip_level"), `"users"."meta" ? $1`, "vip_level")
	for _, tt := range []struct {
		tpl   string
		args  []any
		want  string
		bound []any
	}{
		{"??", nil, "?", nil}, {"????", nil, "??", nil}, {"???", []any{2}, "?$1", []any{2}}, {"? + ?", []any{Val(1), 2}, "$1 + $2", []any{1, 2}},
		{"?", []any{nil}, "$1", []any{nil}}, {"SELECT ? FROM ?", []any{u.ID, u}, `SELECT "users"."id" FROM "auth"."users"`, nil},
	} {
		checkExprSQL(t, postgres.New(), Raw[int](tt.tpl, tt.args...), tt.want, tt.bound...)
	}
	for _, n := range []ast.Node{Raw[int]("? + ?", 1), RawCond("??", 1), Raw[int]("", 1), RawCond("?")} {
		sql, args, err := ast.Compile(postgres.New(), n)
		if !errors.Is(err, ErrRawArgMismatch) || sql != "" || args != nil {
			t.Fatalf("raw mismatch: %q %v %v", sql, args, err)
		}
	}
	values := []any{1}
	raw := Raw[int]("?", values...)
	values[0] = 2
	checkExprSQL(t, postgres.New(), raw, "$1", 1)
}

func TestAggregate_FilterAndWindows(t *testing.T) {
	u := usersForExpr()
	cond := u.Name.Eq("vip")
	for _, tt := range []struct {
		name   string
		agg    AggExpr[int64]
		pg, my string
	}{
		{"count", Count(u.ID), `COUNT("users"."id") FILTER (WHERE "users"."name" = $1)`, "COUNT(CASE WHEN `users`.`name` = ? THEN `users`.`id` END)"},
		{"count_all", CountAll(), `COUNT(*) FILTER (WHERE "users"."name" = $1)`, "COUNT(CASE WHEN `users`.`name` = ? THEN 1 END)"},
		{"distinct", CountDistinct(u.ID), `COUNT(DISTINCT "users"."id") FILTER (WHERE "users"."name" = $1)`, "COUNT(DISTINCT CASE WHEN `users`.`name` = ? THEN `users`.`id` END)"},
		{"sum", Sum(u.Balance), `SUM("users"."balance") FILTER (WHERE "users"."name" = $1)`, "SUM(CASE WHEN `users`.`name` = ? THEN `users`.`balance` END)"},
		{"min", Min(u.Balance), `MIN("users"."balance") FILTER (WHERE "users"."name" = $1)`, "MIN(CASE WHEN `users`.`name` = ? THEN `users`.`balance` END)"},
		{"max", Max(u.Balance), `MAX("users"."balance") FILTER (WHERE "users"."name" = $1)`, "MAX(CASE WHEN `users`.`name` = ? THEN `users`.`balance` END)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkExprSQL(t, postgres.New(), tt.agg.Filter(cond), tt.pg, "vip")
			checkExprSQL(t, mysql.New(), tt.agg.Filter(cond), tt.my, "vip")
			checkExprSQL(t, sqlite.New(), tt.agg.Filter(cond), strings.ReplaceAll(tt.pg, "$1", "?"), "vip")
		})
	}
	checkExprSQL(t, mysql.New(), Avg(u.Balance).Filter(cond), "AVG(CASE WHEN `users`.`name` = ? THEN `users`.`balance` END)", "vip")
	checkExprSQL(t, postgres.New(), Avg(u.Balance).Filter(cond), `AVG("users"."balance") FILTER (WHERE "users"."name" = $1)`, "vip")
	original := Sum(u.Balance)
	_ = original.Filter(cond)
	checkExprSQL(t, postgres.New(), original, `SUM("users"."balance")`)
	checkExprSQL(t, postgres.New(), original.Filter(NoOpCond{}), `SUM("users"."balance")`)
	spec := PartitionBy(u.ManagerID).OrderBy(u.ID.Asc()).RowsBetween(UnboundedPreceding, CurrentRow)
	checkExprSQL(t, postgres.New(), original.Filter(cond).Over(spec).Gt(0), `SUM("users"."balance") FILTER (WHERE "users"."name" = $1) OVER (PARTITION BY "users"."manager_id" ORDER BY "users"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) > $2`, "vip", int64(0))
	for _, tt := range []struct {
		node ast.Node
		want string
		args []any
	}{
		{RowNumber().Over(Window()), "ROW_NUMBER() OVER ()", nil}, {Rank().Over(Window()), "RANK() OVER ()", nil}, {DenseRank().Over(Window()), "DENSE_RANK() OVER ()", nil},
		{Lag(u.Balance, 2).Over(Window()), `LAG("users"."balance", $1) OVER ()`, []any{2}},
		{Lead(u.Balance, 0).Over(Window()), `LEAD("users"."balance", $1) OVER ()`, []any{0}},
		{CountAll().Over(Window().RangeBetween(Preceding(2), Following(3))), "COUNT(*) OVER (RANGE BETWEEN 2 PRECEDING AND 3 FOLLOWING)", nil},
		{CountAll().Over(Window().RowsBetween(CurrentRow, UnboundedFollowing)), "COUNT(*) OVER (ROWS BETWEEN CURRENT ROW AND UNBOUNDED FOLLOWING)", nil},
	} {
		checkExprSQL(t, postgres.New(), tt.node, tt.want, tt.args...)
	}
	base := Window().PartitionBy(u.ID).OrderBy(u.ID.Asc())
	left := base.PartitionBy(u.ManagerID).OrderBy(u.Balance.Desc())
	_ = base.PartitionBy(u.Balance).OrderBy(u.Name.Asc())
	checkExprSQL(t, postgres.New(), CountAll().Over(base), `COUNT(*) OVER (PARTITION BY "users"."id" ORDER BY "users"."id" ASC)`)
	checkExprSQL(t, postgres.New(), CountAll().Over(left), `COUNT(*) OVER (PARTITION BY "users"."id", "users"."manager_id" ORDER BY "users"."id" ASC, "users"."balance" DESC)`)
	for _, n := range []ast.Node{Lag(u.ID, -1).Over(Window()), Lead(u.ID, -2).Over(Window()), CountAll().Over(Window().RowsBetween(Following(2), Preceding(1))), CountAll().Over(Window().RowsBetween(UnboundedFollowing, UnboundedFollowing)), CountAll().Over(Window().RowsBetween(UnboundedPreceding, UnboundedPreceding))} {
		if _, _, err := ast.Compile(postgres.New(), n); err == nil {
			t.Fatal("invalid window accepted")
		}
	}
	for _, bound := range []FrameBound{Preceding(-1), Following(-1)} {
		if _, _, err := ast.Compile(postgres.New(), CountAll().Over(Window().RowsBetween(bound, CurrentRow))); err == nil {
			t.Error("negative frame offset accepted")
		}
	}
}

func TestJSONExpr_TypedPaths(t *testing.T) {
	u := usersForExpr()
	var _ Expr[JSON[exprMeta]] = u.Data
	type vipLevel int64
	for _, tt := range []struct {
		node       ast.Node
		pg, my, sq string
	}{
		{u.Data.PathText("$.name"), `("users"."meta" #>> '{name}')`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.name')) = 'NULL' THEN NULL ELSE JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, '$.name')) END)", `CAST(json_extract("users"."meta", '$.name') AS TEXT)`},
		{u.Data.PathInt("$.vip_level").Gte(3), `("users"."meta" #>> '{vip_level}')::bigint >= $1`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.vip_level')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, '$.vip_level')) AS SIGNED) END) >= ?", `CAST(json_extract("users"."meta", '$.vip_level') AS INTEGER) >= ?`},
		{u.Data.PathFloat("$.score"), `("users"."meta" #>> '{score}')::double precision`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.score')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, '$.score')) AS DOUBLE) END)", `CAST(json_extract("users"."meta", '$.score') AS REAL)`},
		{u.Data.PathBool("$.active"), `("users"."meta" #>> '{active}')::boolean`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.active')) = 'NULL' THEN NULL ELSE CAST(JSON_EXTRACT(`users`.`meta`, '$.active') AS SIGNED) END)", `CAST(json_extract("users"."meta", '$.active') AS INTEGER)`},
		{u.Data.Path[exprMeta]("$"), `("users"."meta" #> '{}')`, "JSON_EXTRACT(`users`.`meta`, '$')", `("users"."meta" -> '$')`},
		{u.Data.Path[vipLevel]("$.vip_level"), `("users"."meta" #>> '{vip_level}')::bigint`, "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.vip_level')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, '$.vip_level')) AS SIGNED) END)", `CAST(json_extract("users"."meta", '$.vip_level') AS INTEGER)`},
	} {
		for _, dt := range []struct {
			d    ast.DialectSpec
			want string
		}{{postgres.New(), tt.pg}, {mysql.New(), tt.my}, {sqlite.New(), tt.sq}} {
			var args []any
			if strings.Contains(dt.want, ">=") {
				args = []any{int64(3)}
			}
			checkExprSQL(t, dt.d, tt.node, dt.want, args...)
		}
	}
	checkExprSQL(t, postgres.New(), u.Data.Path[string]("$.x"), `("users"."meta" #>> '{x}')`)
	checkExprSQL(t, postgres.New(), u.Data.Path[float64]("$.x"), `("users"."meta" #>> '{x}')::double precision`)
	checkExprSQL(t, postgres.New(), u.Data.Path[bool]("$.x"), `("users"."meta" #>> '{x}')::boolean`)
	checkExprSQL(t, postgres.New(), u.Data.IsNull(), `"users"."meta" IS NULL`)
	checkExprSQL(t, postgres.New(), u.Data.IsNotNull(), `"users"."meta" IS NOT NULL`)
	checkExprSQL(t, postgres.New(), u.Data.Contains(exprMeta{3}), `("users"."meta" @> $1)`, `{"vip_level":3}`)
	checkExprSQL(t, mysql.New(), u.Data.Contains(exprMeta{3}), "JSON_CONTAINS(`users`.`meta`, ?)", `{"vip_level":3}`)
	if _, _, err := ast.Compile(sqlite.New(), u.Data.Contains(1)); !errors.Is(err, ErrUnsupportedByDialect) {
		t.Fatalf("sqlite contains: %v", err)
	}
	for _, d := range []ast.DialectSpec{postgres.New(), mysql.New(), sqlite.New()} {
		if _, _, err := ast.Compile(d, u.Data.PathInt("$.x'")); !errors.Is(err, ErrUnsupportedByDialect) {
			t.Fatalf("unsafe path: %v", err)
		}
	}
}

func TestExpr_OverrideAndErrorPropagation(t *testing.T) {
	info := columnMeta{ident: ast.TableIdent{Name: "cte"}, name: "total", override: Raw[int64]("computed")}
	var derived Col[int64]
	derived.setColumn(info)
	checkExprSQL(t, postgres.New(), derived.Gt(1), "(computed) > $1", int64(1))
	failure := errors.New("node failure")
	bad := ScalarExpr[int64]{node: ast.NodeFunc(func(*ast.Writer) error { return failure })}
	badCond := RawCond("?", bad)
	nodes := []ast.Node{bad.Eq(1), Val(int64(1)).EqCol(bad), bad.Between(1, 2), bad.In(1), bad.InSub(exprSub[int64]{bad}), bad.Add(1), bad.Asc(), bad.As("x"), bad.ILike("x"), bad.IsDistinctFrom(1), Not(badCond), And(True(), badCond), Or(False(), badCond), Coalesce(bad), NullIf(Val(int64(1)), bad), CastInt(bad), When(badCond, Val(1)).End(), When(True(), bad).Else(Val(int64(0))), When(True(), Val(int64(0))).Else(bad), Raw[int]("?", bad), Sum(bad), CountAll().Filter(badCond), Sum(bad).Over(Window()), RowNumber().Over(PartitionBy(bad)), Rank().Over(Window().OrderBy(bad.Asc())), Lag(bad, 1).Over(Window())}
	for i, n := range nodes {
		for _, d := range []ast.DialectSpec{postgres.New(), mysql.New(), sqlite.New()} {
			t.Run(fmt.Sprintf("%d/%s", i, d.Name()), func(t *testing.T) {
				sql, args, err := ast.Compile(d, n)
				if !errors.Is(err, failure) || sql != "" || args != nil {
					t.Fatalf("error swallowed: %q %v %v", sql, args, err)
				}
			})
		}
	}
}

func TestExpr_CastBoolJSONPathSwitchesAndRawFastPath(t *testing.T) {
	u := usersForExpr()
	pg, my, sq := postgres.New(), mysql.New(), sqlite.New()

	// Fast-switch CastBool types (zero-reflect) + custom fallback type.
	type customBoolInt int16
	castCases := []struct {
		name string
		expr ast.Node
		want string
	}{
		{"int", CastBool(Val(int(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"int8", CastBool(Val(int8(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"int16", CastBool(Val(int16(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"uint64", CastBool(Val(uint64(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"float32", CastBool(Val(float32(1.5))), "SELECT (CAST($1 AS DOUBLE PRECISION) <> 0)"},
		{"sql.NullBool", CastBool(Val(sql.NullBool{Bool: true, Valid: true})), "SELECT CAST($1 AS BOOLEAN)"},
		{"sql.NullString", CastBool(Val(sql.NullString{String: "true", Valid: true})), "SELECT CAST($1 AS BOOLEAN)"},
		{"sql.NullFloat64", CastBool(Val(sql.NullFloat64{Float64: 1.5, Valid: true})), "SELECT (CAST($1 AS DOUBLE PRECISION) <> 0)"},
		{"sql.Null[int64]", CastBool(Val(sql.Null[int64]{V: 1, Valid: true})), "SELECT (CAST($1 AS BIGINT) <> 0)"},
		{"sql.Null[bool]", CastBool(Val(sql.Null[bool]{V: true, Valid: true})), "SELECT CAST($1 AS BOOLEAN)"},
		{"customInt16", CastBool(Val(customBoolInt(1))), "SELECT (CAST($1 AS BIGINT) <> 0)"},
	}
	pgB := NewBuilder(pg)
	for _, tc := range castCases {
		got, _, err := pgB.SelectCol(ScalarExpr[bool]{node: tc.expr}).ToSQL()
		if err != nil || got != tc.want {
			t.Fatalf("CastBool %s = %q err=%v, want %q", tc.name, got, err, tc.want)
		}
	}
	checkExprSQL(t, my, CastBool(Val(uint16(1))), "(CAST(? AS SIGNED) <> 0)", uint16(1))
	checkExprSQL(t, sq, CastBool(Val(float32(1.5))), "(CAST(? AS REAL) <> 0)", float32(1.5))

	// Fast-switch JSONCol.Path types.
	checkExprSQL(t, pg, u.Data.Path[uint16]("$.vip"), `("users"."meta" #>> '{vip}')::bigint`)
	checkExprSQL(t, pg, u.Data.Path[float32]("$.score"), `("users"."meta" #>> '{score}')::double precision`)
	checkExprSQL(t, pg, u.Data.Path[sql.Null[string]]("$.tag"), `("users"."meta" #>> '{tag}')`)
	checkExprSQL(t, pg, u.Data.Path[sql.Null[int64]]("$.vip"), `("users"."meta" #>> '{vip}')::bigint`)
	checkExprSQL(t, pg, u.Data.Path[sql.Null[bool]]("$.active"), `("users"."meta" #>> '{active}')::boolean`)
	checkExprSQL(t, my, u.Data.Path[uint32]("$.vip"), "(CASE WHEN JSON_TYPE(JSON_EXTRACT(`users`.`meta`, '$.vip')) = 'NULL' THEN NULL ELSE CAST(JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, '$.vip')) AS SIGNED) END)")
	checkExprSQL(t, sq, u.Data.Path[int8]("$.vip"), `CAST(json_extract("users"."meta", '$.vip') AS INTEGER)`)

	// Raw simple fast-path vs slow-path (quotes, comments, dollar-quotes) + arity errors.
	checkExprSQL(t, pg, RawCond("? > ? AND ?", u.Balance, 10, u.Name), `"users"."balance" > $1 AND "users"."name"`, 10)
	checkExprSQL(t, pg, RawCond("? = '?' AND ? = ?", u.Name, "v", 2), `"users"."name" = '?' AND $1 = $2`, "v", 2)
	checkExprSQL(t, pg, RawCond("? = $$?$$ AND ? = ?", u.Name, 1, 2), `"users"."name" = $$?$$ AND $1 = $2`, 1, 2)
	checkExprSQL(t, pg, RawCond("? /* ? */ = ? -- ?\n", u.Name, "ok"), `"users"."name" /* ? */ = $1 -- ?`+"\n", "ok")
	if _, _, err := ast.Compile(pg, RawCond("? = ?", u.Name)); err == nil {
		t.Fatal("fast-path RawCond mismatch should error")
	}
	if _, _, err := ast.Compile(pg, RawCond("? = '?' AND ?", u.Name)); err == nil {
		t.Fatal("slow-path RawCond mismatch should error")
	}
}
