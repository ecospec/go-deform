package deform_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/mysql"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/dialect/sqlite"
	"github.com/ecospec/go-deform/fn"
	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/lite"
	"github.com/ecospec/go-deform/my"
	"github.com/ecospec/go-deform/pg"
)

type v2UsersTable struct {
	deform.Meta `table:"users"`
	ID          deform.Col[int64]              `db:"id,pk,auto"`
	Email       deform.Col[string]             `db:"email,mysql:varchar(255)"`
	Name        deform.Col[string]             `db:"name,mysql:varchar(128)"`
	Balance     deform.Col[int64]              `db:"balance"`
	Note        deform.NullCol[string]         `db:"note,mysql:varchar(255)"`
	Doc         deform.JSONCol[map[string]any] `db:"doc"`
	CreatedAt   deform.Col[time.Time]          `db:"created_at"`
	EmailUniq   deform.Unique                  `name:"uq_users_email"`
}

func (t v2UsersTable) DefineTable(d *deform.TableDef) {
	d.Unique(t.EmailUniq, t.Email)
}

var v2Users = deform.NewTable(v2UsersTable{})

type v2OrdersTable struct {
	deform.Meta `table:"orders"`
	ID          deform.Col[int64]     `db:"id,pk,auto"`
	UserID      deform.Col[int64]     `db:"user_id"`
	Amount      deform.Col[int64]     `db:"amount"`
	Status      deform.Col[string]    `db:"status,mysql:varchar(32)"`
	DueDate     deform.Col[time.Time] `db:"due_date,type:date"`
}

var v2Orders = deform.NewTable(v2OrdersTable{})

func TestFormsIntegrity(t *testing.T) {
	for name, table := range map[string]map[ir.FormID]*ir.Form{
		"postgres": forms.Postgres(),
		"mysql":    forms.MySQL(),
		"sqlite":   forms.SQLite(),
	} {
		if len(table) == 0 {
			t.Fatalf("%s form table is empty", name)
		}
		for fid, f := range table {
			if f == nil || f.ID != fid {
				t.Errorf("%s form %q has mismatched ID %+v", name, fid, f)
			}
			for _, p := range f.Phrases {
				if p.Text != "" && p.Go == "" {
					t.Errorf("%s form %q phrase %q missing Go reference", name, fid, p.Text)
				}
			}
		}
	}
}

func TestPGSameConnCoverage(t *testing.T) {
	b := deform.NewBuilder(postgres.New())
	seq := pg.NewSequence[int64]("order_seq")
	for _, tc := range []struct {
		name string
		stmt deform.Statement
	}{
		{"currval", b.SelectCol(seq.Current())},
		{"pg.SetSession", pg.SetSession("search_path", "public")},
		{"pg.Listen", pg.Listen("events")},
	} {
		rend, err := b.Render(tc.stmt)
		if err != nil {
			t.Fatalf("%s Render: %v", tc.name, err)
		}
		if rend.Places&deform.InPool != 0 {
			t.Errorf("%s must not allow InPool, got Places=%v", tc.name, rend.Places)
		}
	}
}

func TestThreeDialectRewrites(t *testing.T) {
	pgB := deform.NewBuilder(postgres.New())
	myB := deform.NewBuilder(mysql.New())
	ltB := deform.NewBuilder(sqlite.New())

	t.Run("offset_without_limit", func(t *testing.T) {
		pgSQL, _, err := pgB.SelectCol(v2Users.ID).From(v2Users).Offset(5).ToSQL()
		if err != nil || !strings.Contains(pgSQL, "OFFSET $1") || strings.Contains(pgSQL, "LIMIT") {
			t.Errorf("pg OFFSET = %q, %v", pgSQL, err)
		}
		mySQL, _, err := myB.SelectCol(v2Users.ID).From(v2Users).Offset(5).ToSQL()
		if err != nil || !strings.Contains(mySQL, "LIMIT 18446744073709551615 OFFSET ?") {
			t.Errorf("mysql OFFSET = %q, %v", mySQL, err)
		}
		ltSQL, _, err := ltB.SelectCol(v2Users.ID).From(v2Users).Offset(5).ToSQL()
		if err != nil || !strings.Contains(ltSQL, "LIMIT -1 OFFSET ?") {
			t.Errorf("sqlite OFFSET = %q, %v", ltSQL, err)
		}
	})

	t.Run("aggregate_filter_rewrite", func(t *testing.T) {
		expr := fn.Sum(v2Orders.Amount).Filter(v2Orders.Status.Eq("paid"))
		pgSQL, _, err := pgB.SelectCol(expr).From(v2Orders).ToSQL()
		if err != nil || !strings.Contains(pgSQL, "FILTER (WHERE ") {
			t.Errorf("pg Filter = %q, %v", pgSQL, err)
		}
		mySQL, _, err := myB.SelectCol(expr).From(v2Orders).ToSQL()
		if err != nil || !strings.Contains(mySQL, "SUM(CASE WHEN ") {
			t.Errorf("mysql Filter = %q, %v", mySQL, err)
		}
		ltSQL, _, err := ltB.SelectCol(expr).From(v2Orders).ToSQL()
		if err != nil || !strings.Contains(ltSQL, "FILTER (WHERE ") {
			t.Errorf("sqlite Filter = %q, %v", ltSQL, err)
		}
	})

	t.Run("mysql_nulls_last_rewrite", func(t *testing.T) {
		sqlStr, _, err := myB.SelectCol(v2Users.ID).From(v2Users).OrderBy(v2Users.Note.Asc().NullsLast()).ToSQL()
		if err != nil || !strings.Contains(sqlStr, "IS NULL) ASC") {
			t.Errorf("mysql NullsLast = %q, %v", sqlStr, err)
		}
	})

	t.Run("update_from_and_join", func(t *testing.T) {
		pgSQL, _, err := pgB.Update(v2Users).Set(v2Users.Balance, 0).Join(v2Orders, v2Orders.UserID.EqExpr(v2Users.ID)).ToSQL()
		if err != nil || !strings.Contains(pgSQL, `FROM "orders"`) {
			t.Errorf("pg Update Join = %q, %v", pgSQL, err)
		}
		mySQL, _, err := myB.Update(v2Users).Set(v2Users.Balance, 0).Join(v2Orders, v2Orders.UserID.EqExpr(v2Users.ID)).ToSQL()
		if err != nil || !strings.Contains(mySQL, "JOIN `orders`") {
			t.Errorf("mysql Update Join = %q, %v", mySQL, err)
		}
	})

	t.Run("delete_using_and_join", func(t *testing.T) {
		pgSQL, _, err := pgB.Delete(v2Users).Join(v2Orders, v2Orders.UserID.EqExpr(v2Users.ID)).ToSQL()
		if err != nil || !strings.Contains(pgSQL, `USING "orders"`) {
			t.Errorf("pg Delete Join = %q, %v", pgSQL, err)
		}
		mySQL, _, err := myB.Delete(v2Users).Join(v2Orders, v2Orders.UserID.EqExpr(v2Users.ID)).ToSQL()
		if err != nil || !strings.Contains(mySQL, "DELETE `users` FROM `users` JOIN `orders`") {
			t.Errorf("mysql Delete Join = %q, %v", mySQL, err)
		}
		if _, _, err := ltB.Delete(v2Users).Join(v2Orders, v2Orders.UserID.EqExpr(v2Users.ID)).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
			t.Errorf("sqlite Delete Join err = %v, want ErrUnsupportedByDialect", err)
		}
	})

	t.Run("keyset_after", func(t *testing.T) {
		ks := deform.NewKeyset(v2Orders.Amount.Desc(), v2Orders.ID.Asc())
		// [100,7] in base64url = WzEwMCw3XQ
		sqlStr, args, err := pgB.SelectCol(v2Orders.ID).From(v2Orders).Where(ks.After("WzEwMCw3XQ")).ToSQL()
		if err != nil || len(args) == 0 || !strings.Contains(sqlStr, "WHERE") {
			t.Errorf("keyset = %q args=%v err=%v", sqlStr, args, err)
		}
	})

	t.Run("update_allow_empty_set", func(t *testing.T) {
		sqlStr, _, err := pgB.Update(v2Users).Where(v2Users.ID.Eq(1)).AllowEmptySet().ToSQL()
		if err != nil || sqlStr != "" {
			t.Errorf("AllowEmptySet = %q, %v, want empty no-op", sqlStr, err)
		}
		if _, _, err := pgB.Update(v2Users).Where(v2Users.ID.Eq(1)).ToSQL(); !errors.Is(err, deform.ErrEmptyUpdateSet) {
			t.Errorf("empty UPDATE err = %v, want ErrEmptyUpdateSet", err)
		}
	})

	t.Run("replace_into_and_explain", func(t *testing.T) {
		rep, _, err := myB.ToSQL(my.ReplaceInto(v2Users).Set(v2Users.Email, "a@b").Set(v2Users.Name, "a").Set(v2Users.Balance, 0).Set(v2Users.Doc, map[string]any{}).Set(v2Users.CreatedAt, time.Now()))
		if err != nil || !strings.HasPrefix(rep, "REPLACE INTO `users`") {
			t.Errorf("my.ReplaceInto = %q, %v", rep, err)
		}
		// my.Explain requires option
		q := myB.SelectCol(v2Users.ID).From(v2Users)
		if _, err := myB.Render(my.Explain(q)); !errors.Is(err, deform.ErrAmbiguousResult) {
			t.Errorf("my.Explain without opt err = %v, want ErrAmbiguousResult", err)
		}
		expSQL, _, err := myB.ToSQL(my.Explain(q, my.ExplainFormat(my.ExplainFormatJSON)))
		if err != nil || !strings.HasPrefix(expSQL, "EXPLAIN FORMAT=JSON SELECT") {
			t.Errorf("my.Explain JSON = %q, %v", expSQL, err)
		}
		ltExp, _, err := ltB.ToSQL(lite.ExplainQueryPlan(ltB.SelectCol(v2Users.ID).From(v2Users)))
		if err != nil || !strings.HasPrefix(ltExp, "EXPLAIN QUERY PLAN SELECT") {
			t.Errorf("lite.ExplainQueryPlan = %q, %v", ltExp, err)
		}
	})
}

func TestOA1_MySQLWithLocationAndWithClient(t *testing.T) {
	sh, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	cUTC := deform.NewBuilder(mysql.New(mysql.WithLocation(time.UTC)))
	cSH := deform.NewBuilder(mysql.New(mysql.WithLocation(sh)))

	ts := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	_, argsSH, err := cSH.SelectCol(v2Users.ID).From(v2Users).Join(
		deform.List("ts", []time.Time{ts}),
		deform.BoolFromNode(deform.RawCond("1 = 1")),
	).ToSQL()
	if err != nil || len(argsSH) == 0 {
		t.Fatalf("List with Asia/Shanghai: args=%v err=%v", argsSH, err)
	}
	if !strings.Contains(argsSH[0].(string), "2026-06-01 08:00:00") {
		t.Errorf("expected Asia/Shanghai wall clock 08:00:00, got %v", argsSH[0])
	}

	compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
		return cUTC.SelectCol(v2Users.ID).From(v2Users).Where(v2Users.ID.EqExpr(p.Value()))
	})
	if _, _, err := compiled.WithClient(cSH).ToSQL(1); !errors.Is(err, deform.ErrShape) {
		t.Errorf("WithClient mismatched Loc err = %v, want ErrShape", err)
	}
}

func TestH4_H9_H10_AD04_AD06(t *testing.T) {
	pgB := deform.NewBuilder(postgres.New())
	myB := deform.NewBuilder(mysql.New())

	// H-4: reject XA and raw transaction control
	for _, raw := range []string{"XA RECOVER", "BEGIN", "COMMIT", "ROLLBACK", "SELECT 1; SELECT 2"} {
		if _, _, err := pgB.ToSQL(deform.RawStmt(deform.UnsafeSQL(raw))); err == nil {
			t.Errorf("expected error for raw statement %q", raw)
		}
	}

	// H-9: PG multi-value GUC comma rejection
	for _, guc := range []string{"search_path", "temp_tablespaces", "session_preload_libraries", "local_preload_libraries", "output_plugin_libraries"} {
		if _, _, err := pgB.ToSQL(pg.SetLocal(guc, "a,b")); !errors.Is(err, deform.ErrLiteral) {
			t.Errorf("SetLocal(%q, \"a,b\") err = %v, want ErrLiteral", guc, err)
		}
	}

	// H-10: Contains rejects expressions
	if _, _, err := pgB.SelectCol(v2Users.ID).From(v2Users).Where(v2Users.Doc.Contains(v2Users.Doc)).ToSQL(); !errors.Is(err, deform.ErrOperandType) {
		t.Errorf("Contains(column) err = %v, want ErrOperandType", err)
	}
	if _, _, err := myB.SelectCol(v2Users.ID).From(v2Users).Where(v2Users.Doc.Contains(v2Users.Note)).ToSQL(); !errors.Is(err, deform.ErrOperandType) {
		t.Errorf("mysql Contains(column) err = %v, want ErrOperandType", err)
	}

	// AD-04: PG $n replay keeps same $n for shared GROUP BY term
	bucket := v2Users.Balance.Add(10)
	sqlStr, args, err := pgB.Select2(bucket.NotNull(), fn.Count()).From(v2Users).GroupBy(bucket).ToSQL()
	if err != nil {
		t.Fatalf("AD-04 render: %v", err)
	}
	if len(args) != 1 || !strings.Contains(sqlStr, "GROUP BY (\"users\".\"balance\" + $1)") {
		t.Errorf("AD-04 sql=%q args=%v (expected single $1 reused)", sqlStr, args)
	}

	// AD-06: colliding CTE definitions rejected
	type idShape struct {
		deform.Derived
		ID deform.Col[int64] `db:"id"`
	}
	cte1 := deform.Cols(idShape{ID: v2Users.ID}).From(v2Users).Where(v2Users.ID.Eq(1)).As("shared")
	cte2 := deform.Cols(idShape{ID: v2Users.ID}).From(v2Users).Where(v2Users.ID.Eq(2)).As("shared")
	if _, _, err := pgB.With(cte1, cte2).SelectCol(v2Users.ID).From(v2Users).ToSQL(); !errors.Is(err, deform.ErrAmbiguousResult) {
		t.Errorf("AD-06 colliding CTE err = %v, want ErrAmbiguousResult", err)
	}
}

func TestSecretRedaction(t *testing.T) {
	pgB := deform.NewBuilder(postgres.New())
	q := pgB.SelectCol(v2Users.ID).From(v2Users).Where(v2Users.Email.EqExpr(deform.ExprFromNode[string](deform.Secret("super-secret-value"))))
	inlined, err := pgB.InlineSQL(q)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(inlined, "super-secret-value") || !strings.Contains(inlined, "***") {
		t.Errorf("InlineSQL leaked secret: %q", inlined)
	}
	_ = context.Background()
	_ = sql.LevelDefault
}
