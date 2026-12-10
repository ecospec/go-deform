package deform_test

import (
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"github.com/ecospec/go-deform/pg"
)

type challUsersTable struct {
	deform.Meta `table:"users"`
	ID          deform.Col[int64]              `db:"id,pk,auto"`
	Name        deform.Col[string]             `db:"name"`
	Doc         deform.JSONCol[map[string]any] `db:"doc"`
}

var challUsers = deform.NewTable(challUsersTable{})

// Regression for pg.sameArgValue / deform.sameArg calling a == b when
// reflect.Type.Comparable() is true for [N]any containing uncomparable slices.
func TestRegression_UnionOrderByUncomparableSameArg(t *testing.T) {
	c := deform.NewBuilder(postgres.New())
	u := challUsers
	u2 := deform.Alias(challUsers, "u2")

	t.Run("TypedValSlice", func(t *testing.T) {
		tv1 := pg.TypedVal(pg.Array[string]{"a", "b"}, pg.ArrayType(pg.TypeText))
		tv2 := pg.TypedVal(pg.Array[string]{"a", "b"}, pg.ArrayType(pg.TypeText))
		sqlStr, _, err := c.SelectCol(tv1).From(u).
			Union(c.SelectCol(tv2).From(u2)).
			OrderBy(tv1.Asc()).
			ToSQL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sqlStr == "" {
			t.Fatal("expected non-empty SQL")
		}
	})

	t.Run("JSONValuePassing", func(t *testing.T) {
		expr := pg.JSONValue[string](u.Doc, "$.a ? (@ == $x)", pg.JSONPassing("x", 1))
		sqlStr, _, err := c.SelectCol(expr).From(u).
			Union(c.SelectCol(pg.JSONValue[string](u2.Doc, "$.a ? (@ == $x)", pg.JSONPassing("x", 1))).From(u2)).
			OrderBy(expr.Asc()).
			ToSQL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sqlStr == "" {
			t.Fatal("expected non-empty SQL")
		}
	})

	t.Run("XMLElement", func(t *testing.T) {
		expr := pg.XMLElement("item", []pg.XMLAttr{{Name: "id", Val: u.ID}}, u.Name)
		sqlStr, _, err := c.SelectCol(expr).From(u).
			Union(c.SelectCol(pg.XMLElement("item", []pg.XMLAttr{{Name: "id", Val: u2.ID}}, u2.Name)).From(u2)).
			OrderBy(expr.Asc()).
			ToSQL()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if sqlStr == "" {
			t.Fatal("expected non-empty SQL")
		}
	})
}

// Regression for pg.LikeAny / LikeAll / ILikeAny / ILikeAll sharing caller's
// backing slice without cloning.
func TestRegression_LikeAnyCallerSliceMutation(t *testing.T) {
	c := deform.NewBuilder(postgres.New())
	u := challUsers
	pats := []string{"a%", "b%"}
	q := c.SelectCol(u.ID).From(u).Where(pg.LikeAny(u.Name, pats))

	pats[0] = "MUTATED%"
	_, args, err := q.ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	arr := args[0].(pg.Array[string])
	if arr[0] != "a%" {
		t.Fatalf("LikeAny aliased caller slice: got %v, want [a%% b%%]", arr)
	}
}

// Regression for pg.Truncate failing on PostgreSQL when the Client has CTEs
// attached via Client.With(...).
func TestRegression_TruncateWithClientCTE(t *testing.T) {
	c := deform.NewBuilder(postgres.New())
	cte := deform.NewCTE("c")
	_ = cte.Col(challUsers.ID)
	cw := c.With(cte.From(challUsers))

	sqlStr, _, err := pg.Truncate(cw, pg.TruncateOptions{}, challUsers).ToSQL()
	if err != nil {
		t.Fatalf("pg.Truncate with client CTE failed: %v", err)
	}
	if sqlStr != `TRUNCATE TABLE "users"` {
		t.Fatalf("unexpected SQL: %s", sqlStr)
	}
}
