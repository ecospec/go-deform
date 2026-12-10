package pg_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/pg"
)

var opsTable = deform.NewTable(struct {
	deform.Meta `table:"events" schema:"public"`
	ID          deform.Col[int64]      `db:"id,pk,auto"`
	Score       deform.Col[int64]      `db:"score"`
	Title       deform.Col[string]     `db:"title"`
	Flag        deform.NullCol[bool]   `db:"flag"`
	CreatedAt   deform.Col[time.Time]  `db:"created_at"`
	UpdatedAt   deform.Col[time.Time]  `db:"updated_at"`
	Note        deform.NullCol[string] `db:"note"`
}{})

func TestComparisonAndTruthOperators(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sub := b.SelectCol(opsTable.ID).From(opsTable).Where(pg.Gt(opsTable.Score, 10))
	cond := pg.And(
		pg.Eq(opsTable.ID, 1),
		pg.Ne(opsTable.Score, 2),
		pg.Gte(opsTable.Score, 3),
		pg.Lt(opsTable.Score, 100),
		pg.Lte(opsTable.Score, 99),
		pg.IsNotNull(opsTable.Note),
		pg.IsTrue(opsTable.Flag),
		pg.IsNotFalse(opsTable.Flag),
		pg.IsNotUnknown(opsTable.Flag),
		pg.IsDistinctFromExpr(opsTable.Title, opsTable.Note),
		pg.IsNotDistinctFromExpr(opsTable.ID, opsTable.Score),
		pg.InArray(opsTable.ID, []int64{1, 2}),
		pg.NotInArray(opsTable.Score, []int64{9, 10}),
		pg.Between(opsTable.Score, 5, 50),
		pg.NotBetweenSymmetric(opsTable.Score, 200, 100),
		pg.Exists(sub),
	)

	sqlStr, args, err := b.SelectCol(opsTable.ID).From(opsTable).Where(cond).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`"events"."id" = $1`,
		`"events"."score" <> $2`,
		`"events"."flag" IS TRUE`,
		`"events"."flag" IS NOT FALSE`,
		`"events"."flag" IS NOT UNKNOWN`,
		`"events"."title" IS DISTINCT FROM "events"."note"`,
		`"events"."id" IS NOT DISTINCT FROM "events"."score"`,
		`"events"."id" IN ($6, $7)`,
		`"events"."score" NOT IN ($8, $9)`,
		`"events"."score" BETWEEN $10 AND $11`,
		`"events"."score" NOT BETWEEN SYMMETRIC $12 AND $13`,
		`EXISTS (SELECT`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}
	if len(args) != 14 {
		t.Fatalf("expected 14 args, got %d: %v", len(args), args)
	}

	// Empty InArray / NotInArray match deform vacuous truth
	sqlEmpty, _, err := b.SelectCol(opsTable.ID).From(opsTable).
		Where(pg.Or(pg.InArray(opsTable.ID, nil), pg.NotInArray(opsTable.ID, []int64{}))).ToSQL()
	if err != nil || !strings.Contains(sqlEmpty, "(1 = 0 OR 1 = 1)") {
		t.Fatalf("empty InArray/NotInArray = %q, err=%v", sqlEmpty, err)
	}
}

func TestPatternMatchingAndValidation(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	cond := pg.And(
		pg.Like(opsTable.Title, "a%"),
		pg.NotLike(opsTable.Title, "b%"),
		pg.ILike(opsTable.Title, "%c%"),
		pg.NotILike(opsTable.Title, "%d%"),
		pg.SimilarTo(opsTable.Title, "(foo|bar)%"),
		pg.NotSimilarTo(opsTable.Title, "%baz"),
		pg.LikeEscaped(opsTable.Title, "100!%", "!"),
		pg.SimilarToEscaped(opsTable.Title, "a!_b", "!"),
		pg.RegexMatch(opsTable.Title, "^abc"),
		pg.RegexIMatch(opsTable.Title, "^def"),
		pg.RegexNotMatch(opsTable.Title, "ghi$"),
		pg.RegexNotIMatch(opsTable.Title, "jkl$"),
		pg.LikeAny(opsTable.Title, []string{"%x%", "%y%"}),
		pg.ILikeAll(opsTable.Title, []string{"%m%", "%n%"}),
	)
	sqlStr, args, err := b.SelectCol(opsTable.ID).From(opsTable).Where(cond).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`LIKE $1`, `NOT LIKE $2`, `ILIKE $3`, `NOT ILIKE $4`,
		`SIMILAR TO $5`, `NOT SIMILAR TO $6`,
		`LIKE $7 ESCAPE '!'`, `SIMILAR TO $8 ESCAPE '!'`,
		`~ $9`, `~* $10`, `!~ $11`, `!~* $12`,
		`LIKE ANY ($13)`, `ILIKE ALL ($14)`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}
	if len(args) != 14 {
		t.Fatalf("expected 14 args, got %d", len(args))
	}

	// Invalid escape characters must error
	for _, badEsc := range []string{"", "ab", "\x00"} {
		if _, _, err := b.SelectCol(opsTable.ID).From(opsTable).Where(pg.LikeEscaped(opsTable.Title, "%", badEsc)).ToSQL(); err == nil {
			t.Fatalf("expected error for escape %q", badEsc)
		}
	}
}

func TestArithmeticBitwiseCollateTemporalRow(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	arith := pg.Add(
		pg.Mul(opsTable.ID, opsTable.Score),
		pg.Sub(pg.Div(opsTable.Score, deform.Val(int64(2))), pg.Mod(opsTable.Score, deform.Val(int64(3)))),
	)
	bitwise := pg.ShiftLeft(pg.BitXor(pg.BitAnd(opsTable.ID, opsTable.Score), pg.BitNot(opsTable.ID)), deform.Val(int32(1)))
	strExpr := pg.Collate(pg.ConcatOp(opsTable.Title, deform.Val("!")), "C")
	tzExpr := pg.AtTimeZone(opsTable.CreatedAt, "UTC")
	ovExpr := pg.Overlaps(opsTable.CreatedAt, opsTable.UpdatedAt, deform.Val(time.Unix(0, 0)), deform.Val(time.Unix(10, 0)))
	rowPred := pg.And(
		pg.RowEq(pg.Row(opsTable.ID, opsTable.Title), pg.Row(deform.Val(int64(1)), deform.Val("a"))),
		pg.RowNe(pg.Row(opsTable.ID, opsTable.Score), pg.Row(deform.Val(int64(2)), deform.Val(int64(3)))),
		pg.RowLt(pg.Row(opsTable.ID, opsTable.Score), pg.Row(deform.Val(int64(5)), deform.Val(int64(6)))),
		pg.RowIn(pg.Row(opsTable.ID, opsTable.Score), pg.Row(deform.Val(int64(1)), deform.Val(int64(2)))),
	)

	sqlStr, _, err := b.Select(func(r *deform.Row) struct{} {
		r.Get(arith)
		r.Get(pg.Pow(opsTable.Score, deform.Val(2)))
		r.Get(pg.Neg(opsTable.Score))
		r.Get(pg.SqrtOp(opsTable.Score))
		r.Get(pg.CbrtOp(opsTable.Score))
		r.Get(bitwise)
		r.Get(strExpr)
		r.Get(tzExpr)
		return struct{}{}
	}).From(opsTable).Where(pg.And(ovExpr, rowPred)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`("events"."id" * "events"."score") + (("events"."score" / $1) - ("events"."score" % $2))`,
		`"events"."score" ^ $3`,
		`-"events"."score"`,
		`|/ "events"."score"`,
		`||/ "events"."score"`,
		`(("events"."id" & "events"."score") # (~"events"."id")) << $4`,
		`("events"."title" || $5) COLLATE "C"`,
		`"events"."created_at" AT TIME ZONE $6`,
		`("events"."created_at", "events"."updated_at") OVERLAPS ($7, $8)`,
		`ROW("events"."id", "events"."title") = ROW($9, $10)`,
		`ROW("events"."id", "events"."score") IN (ROW($15, $16))`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}

	// Collate rejects NUL / blank
	if _, _, err := b.SelectCol(pg.Collate(opsTable.Title, "  ")).From(opsTable).ToSQL(); err == nil {
		t.Fatal("expected blank collation error")
	}
	if _, _, err := b.SelectCol(pg.Collate(opsTable.Title, "C\x00")).From(opsTable).ToSQL(); err == nil {
		t.Fatal("expected NUL collation error")
	}
}

func TestSafeOpValidationAndSQL(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	sqlStr, args, err := b.Select3(
		pg.SafeOp[int64]("OPERATOR(pg_catalog.+)", opsTable.ID, opsTable.Score),
		pg.SafeOp[int64](`OPERATOR("public".###)`, opsTable.ID, deform.Val(int64(7))),
		pg.SQL[string]("COALESCE(?, ?)", opsTable.Note, "none"),
	).From(opsTable).Where(pg.And(
		pg.SafeBoolOp("@>", opsTable.Title, deform.Val("x")),
		pg.SQLCond("? > ?", opsTable.Score, 0),
	)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL failed: %v", err)
	}
	for _, needle := range []string{
		`"events"."id" OPERATOR(pg_catalog.+) "events"."score"`,
		`"events"."id" OPERATOR("public".###) $1`,
		`COALESCE("events"."note", $2)`,
		`"events"."title" @> $3`,
		`"events"."score" > $4`,
	} {
		if !strings.Contains(sqlStr, needle) {
			t.Fatalf("expected %q in SQL: %s", needle, sqlStr)
		}
	}
	if len(args) != 4 {
		t.Fatalf("expected 4 args, got %d", len(args))
	}

	// Reject injection attempts in SafeOp
	for _, badOp := range []string{
		"",
		"+ 1",
		"+; DROP TABLE events",
		"--",
		"/*comment*/",
		"+'a'",
		"+\x00",
		"OPERATOR(pg_catalog.+;DROP)",
		"OPERATOR(pg_catalog.--)",
		"OPERATOR()",
		"abc",
	} {
		if _, _, err := b.SelectCol(pg.SafeOp[int64](badOp, opsTable.ID, opsTable.Score)).From(opsTable).ToSQL(); err == nil {
			t.Fatalf("expected SafeOp rejection for %q", badOp)
		}
	}
}

func TestOldNewReturningHelpers(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	type diffRow struct {
		OldScore int64
		NewScore int64
		OldNote  *string
	}
	q := b.Update(opsTable).Set(opsTable.Score, 99).Where(pg.Eq(opsTable.ID, 1)).
		Returning(func(r *deform.Row) diffRow {
			return diffRow{
				OldScore: r.Get(pg.Old(opsTable.Score)),
				NewScore: r.Get(pg.New(opsTable.Score)),
				OldNote:  r.GetPtr(pg.OldAlias("prev", opsTable.Note)),
			}
		})
	sqlStr, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("Returning ToSQL failed: %v", err)
	}
	want := `UPDATE "public"."events" SET "score" = $1 WHERE "events"."id" = $2 RETURNING "old"."score", "new"."score", "prev"."note"`
	if sqlStr != want || len(args) != 2 {
		t.Fatalf("got %q (%v), want %q", sqlStr, args, want)
	}

	// NewAlias check
	q2 := b.Update(opsTable).Set(opsTable.Score, 100).Where(pg.Eq(opsTable.ID, 1)).
		ReturningWith(func(r *deform.Row) int64 {
			return r.Get(pg.NewAlias("curr", opsTable.Score))
		}, "prev", "curr")
	sqlStr2, _, err := q2.ToSQL()
	if err != nil {
		t.Fatalf("ReturningWith ToSQL failed: %v", err)
	}
	if !strings.Contains(sqlStr2, `RETURNING WITH (OLD AS "prev", NEW AS "curr") "curr"."score"`) {
		t.Fatalf("unexpected ReturningWith SQL: %s", sqlStr2)
	}
}

func TestOps_AggregateAwareAndSameOrderNode(t *testing.T) {
	b := deform.NewBuilder(postgres.New())

	// AggregateAware: pg.Add(deform.Count(opsTable.ID), deform.Val(int64(1))) must trigger Count() subquery wrap
	aggPlus := pg.Add(deform.Count(opsTable.ID), deform.Val(int64(1)))
	cntSQL, _, err := b.SelectCol(aggPlus).From(opsTable).ToCountSQL()
	if err != nil {
		t.Fatalf("ToCountSQL failed: %v", err)
	}
	if !strings.Contains(cntSQL, `FROM (SELECT COUNT(*) FROM "public"."events") AS "_deform_cnt"`) {
		t.Fatalf("expected aggregate subquery wrap in Count(), got: %s", cntSQL)
	}

	// SameOrderNode: UNION compound ORDER BY rewrites matching pg expression to alias
	ordExpr := pg.Add(opsTable.Score, deform.Val(int64(10)))
	u1 := b.SelectCol(ordExpr.As("adj_score")).From(opsTable)
	u2 := b.SelectCol(opsTable.ID.As("adj_score")).From(opsTable)
	uSQL, _, err := u1.Union(u2).OrderBy(pg.Add(opsTable.Score, deform.Val(int64(10))).Desc()).ToSQL()
	if err != nil {
		t.Fatalf("Union OrderBy ToSQL failed: %v", err)
	}
	if !strings.Contains(uSQL, `ORDER BY "adj_score" DESC`) {
		t.Fatalf("expected compound ORDER BY rewrite to \"adj_score\", got: %s", uSQL)
	}

	// SameOrderNode must not panic on uncomparable dynamic [2]any / slice keys (TypedVal / LikeAny)
	tvExpr := pg.TypedVal([]string{"a", "b"}, pg.ArrayType(pg.TypeText))
	tu1 := b.SelectCol(tvExpr.As("tags")).From(opsTable)
	tu2 := b.SelectCol(pg.TypedVal([]string{"c"}, pg.ArrayType(pg.TypeText)).As("tags")).From(opsTable)
	tuSQL, _, err := tu1.Union(tu2).OrderBy(pg.TypedVal([]string{"a", "b"}, pg.ArrayType(pg.TypeText)).Asc()).ToSQL()
	if err != nil || !strings.Contains(tuSQL, `ORDER BY "tags" ASC`) {
		t.Fatalf("Union OrderBy uncomparable TypedVal failed: sql=%q err=%v", tuSQL, err)
	}

	// LikeAny caller slice mutation must not affect compiled SQL/args
	patterns := []string{"%a%", "%b%"}
	likeCond := pg.LikeAny(opsTable.Title, patterns)
	patterns[0] = "%mutated%"
	_, likeArgs, err := b.SelectCol(opsTable.ID).From(opsTable).Where(likeCond).ToSQL()
	if err != nil || len(likeArgs) != 1 {
		t.Fatalf("LikeAny ToSQL failed: err=%v args=%v", err, likeArgs)
	}
	if got := likeArgs[0].(pg.Array[string]); len(got) != 2 || got[0] != "%a%" {
		t.Fatalf("LikeAny aliased caller slice: got %#v", got)
	}
}
