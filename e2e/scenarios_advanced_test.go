package e2e

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ecospec/go-deform"
	pgxdeform "github.com/ecospec/go-deform/driver/pgx"
	deformotel "github.com/ecospec/go-deform/otel"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// S15 — Count() & Page() with GROUP BY, HAVING, DISTINCT, DISTINCT ON, UNION & Duplicate-Column Trap (F04)
func TestE2E_S15_CountPageGroupByDistinctAndDuplicateColTrap(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s15-acme", "S15 Acme")

		u1 := readA_insertUser(t, ctx, env, tid, "u1@s15", "U1", 0, "active", nil, nil, nil)
		u2 := readA_insertUser(t, ctx, env, tid, "u2@s15", "U2", 0, "active", nil, nil, nil)
		u3 := readA_insertUser(t, ctx, env, tid, "u3@s15", "U3", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "u4@s15", "U4", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "u5@s15", "U5", 0, "active", nil, nil, nil)

		// 8 orders across 3 users: u1=4, u2=3, u3=1.
		for i := range 4 {
			_ = readA_insertOrder(t, ctx, env, tid, u1, fmt.Sprintf("S15-1-%d", i), "paid", int64(100+i*10), nil)
		}
		for i := range 3 {
			_ = readA_insertOrder(t, ctx, env, tid, u2, fmt.Sprintf("S15-2-%d", i), "paid", int64(200+i*10), nil)
		}
		_ = readA_insertOrder(t, ctx, env, tid, u3, "S15-3-0", "paid", 50, nil)

		// 1. GroupBy + Having + Page (Count must strip outer OrderBy and Limit).
		grpQ := env.Client.Select2(Orders.UserID, deform.CountAll()).
			From(Orders).
			Where(Orders.TenantID.Eq(tid)).
			GroupBy(Orders.UserID).
			Having(deform.CountAll().Gte(2)).
			OrderBy(Orders.UserID.Asc()).
			Limit(10)
		p1, err := grpQ.Page(ctx, 2, 1)
		if err != nil {
			t.Fatalf("GroupBy+Having Page(2,1): %v", err)
		}
		if p1.Total != 2 || len(p1.Items) != 1 || p1.Items[0].V1 != u2 || p1.Items[0].V2 != 3 {
			t.Fatalf("GroupBy+Having Page(2,1) = %+v, want Total=2 Item=(%d,3)", p1, u2)
		}

		// 2. Distinct() + Page() with explicit column aliases on joined query.
		distAliasedQ := env.Client.Select2(Users.ID.As("uid"), Orders.UserID.As("ouid")).
			From(Users).
			Join(Orders, Users.ID.EqCol(Orders.UserID)).
			Where(Users.TenantID.Eq(tid)).
			Distinct().
			OrderBy(Users.ID.Asc())
		pDist, err := distAliasedQ.Page(ctx, 1, 2)
		if err != nil {
			t.Fatalf("Distinct aliased Page(1,2): %v", err)
		}
		if pDist.Total != 3 || len(pDist.Items) != 2 || pDist.Items[0].V1 != u1 || pDist.Items[1].V1 != u2 {
			t.Fatalf("Distinct aliased Page(1,2) = %+v, want Total=3, items [u1 u2]", pDist)
		}

		// 3. F04 Probe 1: Joined query with Distinct() projecting unaliased Users.ID + Orders.ID -> Count(ctx).
		// Expected SQL/ORM behavior: Count() should return 8 without failing on duplicate "id" column name in _deform_cnt.
		dupDistinctQ := env.Client.Select2(Users.ID, Orders.ID).
			From(Users).
			Join(Orders, Users.ID.EqCol(Orders.UserID)).
			Where(Users.TenantID.Eq(tid)).
			Distinct()
		dupCntSQL, _, _ := dupDistinctQ.ToCountSQL()
		dupCnt, dupErr := dupDistinctQ.Count(ctx)
		if dupErr != nil {
			t.Errorf("F04 duplicate-column Distinct Count failed (SQL=%s): %v", dupCntSQL, dupErr)
		} else if dupCnt != 8 {
			t.Errorf("F04 duplicate-column Distinct Count = %d, want 8 (SQL=%s)", dupCnt, dupCntSQL)
		}

		// 4. F04 Probe 2: Aggregate SelectCol(Sum(...)) without GroupBy/Having produces 1 row, so Count() should be 1.
		sumQ := env.Client.SelectCol(deform.Sum(Orders.Total)).From(Orders).Where(Orders.TenantID.Eq(tid))
		sumCntSQL, _, _ := sumQ.ToCountSQL()
		sumCnt, sumCntErr := sumQ.Count(ctx)
		if sumCntErr != nil {
			t.Errorf("F04 aggregate-without-GroupBy Count failed (SQL=%s): %v", sumCntSQL, sumCntErr)
		} else if sumCnt != 1 {
			t.Errorf("F04 aggregate-without-GroupBy Count = %d, want 1 (SQL=%s)", sumCnt, sumCntSQL)
		}

		// 5. DistinctOn(Orders.UserID): PG only; MySQL & SQLite return ErrUnsupportedByDialect.
		distOnQ := env.Client.Select2(Orders.UserID, Orders.Total).
			From(Orders).
			Where(Orders.TenantID.Eq(tid)).
			DistinctOn(Orders.UserID).
			OrderBy(Orders.UserID.Asc(), Orders.Total.Desc())
		if env.IsPostgres() {
			pDO, err := distOnQ.Page(ctx, 1, 2)
			if err != nil {
				t.Fatalf("PG DistinctOn Page: %v", err)
			}
			if pDO.Total != 3 || len(pDO.Items) != 2 || pDO.Items[0].V2 != 130 || pDO.Items[1].V2 != 220 {
				t.Fatalf("PG DistinctOn Page = %+v, want Total=3, items [(u1,130),(u2,220)]", pDO)
			}
		} else {
			if _, err := distOnQ.Count(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("%s DistinctOn Count err = %v, want ErrUnsupportedByDialect", env.Kind, err)
			}
		}

		// 6. Union + Count(ctx).
		uq1 := env.Client.SelectCol(Users.ID).From(Users).Where(Users.ID.In(u1, u2))
		uq2 := env.Client.SelectCol(Users.ID).From(Users).Where(Users.ID.In(u2, u3))
		uCnt, err := uq1.Union(uq2).Count(ctx)
		if err != nil || uCnt != 3 {
			t.Fatalf("Union Count = (%d, %v), want 3", uCnt, err)
		}

		// 7. Page beyond last page -> Total > 0, Items == nil, err == nil.
		pBeyond, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).Page(ctx, 99, 10)
		if err != nil || pBeyond.Total != 5 || pBeyond.Items != nil {
			t.Fatalf("Page(99,10) = (%+v, %v), want Total=5 Items=nil err=nil", pBeyond, err)
		}

		// 8. Page with pageSize == 0 -> error.
		if _, err := env.Client.SelectCol(Users.ID).From(Users).Page(ctx, 1, 0); err == nil {
			t.Fatalf("Page(1, 0) expected error, got nil")
		}
	})
}

// S16 — Keyset / Cursor Pagination vs OFFSET Drift Under Concurrent Inserts (+ F18 SQLite timestamp probe)
func TestE2E_S16_KeysetPaginationVsOffsetDrift(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s16-acme", "S16 Acme")
		uid := readA_insertUser(t, ctx, env, tid, "u1@s16", "U1", 0, "active", nil, nil, nil)

		t0 := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
		t1 := time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)
		t2 := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

		o1 := readA_insertOrder(t, ctx, env, tid, uid, "O1", "paid", 10, &t0)
		o2 := readA_insertOrder(t, ctx, env, tid, uid, "O2", "paid", 20, &t0)
		o3 := readA_insertOrder(t, ctx, env, tid, uid, "O3", "paid", 30, &t0)
		o4 := readA_insertOrder(t, ctx, env, tid, uid, "O4", "paid", 40, &t1)
		o5 := readA_insertOrder(t, ctx, env, tid, uid, "O5", "paid", 50, &t1)
		o6 := readA_insertOrder(t, ctx, env, tid, uid, "O6", "paid", 60, &t1)

		type ordRow struct {
			ID       int64
			PlacedAt time.Time
		}
		baseQ := env.Client.Select(func(r *deform.Row) ordRow {
			return ordRow{ID: r.Get(Orders.ID), PlacedAt: r.Get(Orders.PlacedAt)}
		}).From(Orders).Where(Orders.TenantID.Eq(tid)).OrderBy(Orders.PlacedAt.Desc(), Orders.ID.Desc())

		// Page 1 (Limit 2) -> [o6, o5].
		p1, err := baseQ.Limit(2).All(ctx)
		if err != nil || len(p1) != 2 || p1[0].ID != o6 || p1[1].ID != o5 {
			t.Fatalf("keyset page 1 = (%+v, %v), want [o6=%d, o5=%d]", p1, err, o6, o5)
		}
		curTS, curID := p1[1].PlacedAt, p1[1].ID

		// Insert o7 (newer timestamp T2 > T1) between page 1 and page 2.
		o7 := readA_insertOrder(t, ctx, env, tid, uid, "O7", "paid", 70, &t2)

		// OFFSET pagination (Page(2, 2)) drifts and duplicates o5!
		offPage2, err := baseQ.Page(ctx, 2, 2)
		if err != nil || len(offPage2.Items) != 2 {
			t.Fatalf("offset Page(2,2) = (%+v, %v)", offPage2, err)
		}
		if offPage2.Items[0].ID != o5 || offPage2.Items[1].ID != o4 {
			t.Fatalf("expected OFFSET drift [o5=%d, o4=%d] after o7=%d insert, got %+v", o5, o4, o7, offPage2.Items)
		}

		// Keyset traversal using composite predicate and limit+1 hasMore pattern.
		collected := []int64{p1[0].ID, p1[1].ID}
		const pageSize = 2
		for {
			batch, err := baseQ.
				Where(deform.Or(
					Orders.PlacedAt.Lt(curTS),
					deform.And(Orders.PlacedAt.Eq(curTS), Orders.ID.Lt(curID)),
				)).
				Limit(pageSize + 1).
				All(ctx)
			if err != nil {
				t.Fatalf("keyset next page: %v", err)
			}
			hasMore := len(batch) > pageSize
			if hasMore {
				batch = batch[:pageSize]
			}
			for _, item := range batch {
				collected = append(collected, item.ID)
			}
			if !hasMore || len(batch) == 0 {
				break
			}
			curTS = batch[len(batch)-1].PlacedAt
			curID = batch[len(batch)-1].ID
		}

		wantKeyset := []int64{o6, o5, o4, o3, o2, o1}
		if !slices.Equal(collected, wantKeyset) {
			t.Fatalf("keyset collected = %v, want %v (no duplicates or skipped ties)", collected, wantKeyset)
		}

		// F18 Probe: Compare DB-defaulted PlacedAt (CURRENT_TIMESTAMP) against Go time.Time boundaries & roundtrip equality.
		oDef := readA_insertOrder(t, ctx, env, tid, uid, "O-DEF", "paid", 80, nil)
		defTS, err := env.Client.SelectCol(Orders.PlacedAt).From(Orders).Where(Orders.ID.Eq(oDef)).One(ctx)
		if err != nil {
			t.Fatalf("select default placed_at: %v", err)
		}
		eqDef, err := env.Client.SelectCol(Orders.ID).
			From(Orders).
			Where(Orders.ID.Eq(oDef), Orders.PlacedAt.Eq(defTS)).
			All(ctx)
		if err != nil {
			t.Fatalf("F18 timestamp eq query failed: %v", err)
		}
		if !slices.Equal(eqDef, []int64{oDef}) {
			t.Errorf("F18 timestamp roundtrip mismatch: defaulted PlacedAt (%v) not matched by PlacedAt.Eq(defTS); got %v", defTS.UTC(), eqDef)
		}
	})
}

// S17 — Typed JSONCol / JSON[T] Roundtrip & SQL NULL vs JSON null (F07)
func TestE2E_S17_TypedJSONRoundtripAndNullStates(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s17-acme", "S17 Acme")

		metaFull := UserMetadata{
			Role: "admin",
			Tags: []string{"a", "b"},
			Prefs: &UserPrefs{
				Theme: "dark",
				Null:  "x",
			},
		}

		// Row 1: full struct
		r1 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "r1@s17").Set(Users.Name, "R1").
			SetJSON(Users.Metadata, metaFull), Users.ID, "r1")
		// Row 2: empty object {}
		r2 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "r2@s17").Set(Users.Name, "R2").
			SetJSON(Users.Metadata, UserMetadata{}), Users.ID, "r2")
		// Row 3: SetNull -> SQL NULL
		r3 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "r3@s17").Set(Users.Name, "R3").
			SetNull(Users.Metadata), Users.ID, "r3")
		// Row 4: JSON{Valid: false} -> SQL NULL
		r4 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "r4@s17").Set(Users.Name, "R4").
			Set(Users.Metadata, deform.JSON[UserMetadata]{Valid: false}), Users.ID, "r4")
		// Row 5: raw JSON literal 'null' (not SQL NULL!)
		switch {
		case env.IsPostgres():
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES ($1, 'r5@s17', 'R5', 'null'::jsonb)`, tid)
		case env.IsMySQL():
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES (?, 'r5@s17', 'R5', CAST('null' AS JSON))`, tid)
		default:
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES (?, 'r5@s17', 'R5', 'null')`, tid)
		}
		r5, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("r5@s17")).One(ctx)
		if err != nil {
			t.Fatalf("fetch r5 id: %v", err)
		}

		type jsonView struct {
			ID      int64
			Val     UserMetadata
			Ptr     *UserMetadata
			Wrapper deform.JSON[UserMetadata]
		}
		rows, err := env.Client.Select(func(r *deform.Row) jsonView {
			return jsonView{
				ID:      r.Get(Users.ID),
				Val:     r.GetJSON(Users.Metadata),
				Ptr:     r.GetJSONPtr(Users.Metadata),
				Wrapper: r.Get(Users.Metadata),
			}
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil {
			t.Fatalf("select all JSON states: %v", err)
		}
		if len(rows) != 5 {
			t.Fatalf("got %d rows, want 5", len(rows))
		}

		// Row 1: full
		if rows[0].ID != r1 || !rows[0].Wrapper.Valid || rows[0].Ptr == nil || rows[0].Val.Role != "admin" ||
			len(rows[0].Val.Tags) != 2 || rows[0].Val.Prefs == nil || rows[0].Val.Prefs.Theme != "dark" {
			t.Fatalf("row 1 mismatch: %+v", rows[0])
		}
		// Row 2: empty {} is valid JSON
		if rows[1].ID != r2 || !rows[1].Wrapper.Valid || rows[1].Ptr == nil || rows[1].Val.Role != "" {
			t.Fatalf("row 2 ({}) mismatch: %+v", rows[1])
		}
		// Row 3 & 4: SQL NULL
		for idx, wantID := range []int64{r3, r4} {
			row := rows[idx+2]
			if row.ID != wantID || row.Wrapper.Valid || row.Ptr != nil {
				t.Fatalf("row %d (SQL NULL) mismatch: %+v", idx+3, row)
			}
		}
		// Row 5: JSON literal 'null' -> Valid == false, Ptr == nil, zero scan error
		if rows[4].ID != r5 || rows[4].Wrapper.Valid || rows[4].Ptr != nil {
			t.Fatalf("row 5 (JSON 'null') mismatch: %+v", rows[4])
		}

		// Verify IsNull() matches ONLY rows 3 & 4, while IsNotNull() matches rows 1, 2, 5.
		nullIDs, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.Metadata.IsNull()).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(nullIDs, []int64{r3, r4}) {
			t.Fatalf("IsNull() = (%v, %v), want [%d, %d]", nullIDs, err, r3, r4)
		}
		notNullIDs, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid), Users.Metadata.IsNotNull()).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || !slices.Equal(notNullIDs, []int64{r1, r2, r5}) {
			t.Fatalf("IsNotNull() = (%v, %v), want [%d, %d, %d]", notNullIDs, err, r1, r2, r5)
		}
	})
}

// S18 — JSON Path Expressions (PathText, PathInt, PathFloat, PathBool, Path[T], Contains) & F07/F08
func TestE2E_S18_JSONPathExpressionsAndContains(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s18-acme", "S18 Acme")

		meta := UserMetadata{
			Role:   "editor",
			Tier:   3,
			Active: true,
			Score:  42.5,
			Tags:   []string{"go", "sql"},
			Prefs:  &UserPrefs{Theme: "light", Null: "kept"},
		}
		r1 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "r1@s18").Set(Users.Name, "R1").
			SetJSON(Users.Metadata, meta), Users.ID, "r1")

		// Row 2: JSON properties explicitly set to JSON null.
		const nullPropsJSON = `{"role": null, "tier": null, "active": null, "score": null}`
		switch {
		case env.IsPostgres():
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES ($1, 'r2@s18', 'R2', $2::jsonb)`, tid, nullPropsJSON)
		case env.IsMySQL():
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES (?, 'r2@s18', 'R2', CAST(? AS JSON))`, tid, nullPropsJSON)
		default:
			env.ExecRaw(t, `INSERT INTO users (tenant_id, email, name, metadata) VALUES (?, 'r2@s18', 'R2', ?)`, tid, nullPropsJSON)
		}
		r2, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("r2@s18")).One(ctx)
		if err != nil {
			t.Fatalf("fetch r2 id: %v", err)
		}

		type pathView struct {
			Role     string
			Tier     int64
			Score    float64
			Active   bool
			Prefs    deform.JSON[UserPrefs]
			NullKey  string
			Missing  *string
			PrefsRaw deform.JSON[UserPrefs]
		}
		got1, err := env.Client.Select(func(r *deform.Row) pathView {
			return pathView{
				Role:     r.Get(Users.Metadata.PathText("$.role")),
				Tier:     r.Get(Users.Metadata.PathInt("$.tier")),
				Score:    r.Get(Users.Metadata.PathFloat("$.score")),
				Active:   r.Get(Users.Metadata.PathBool("$.active")),
				Prefs:    r.Get(Users.Metadata.Path[deform.JSON[UserPrefs]]("$.prefs")),
				NullKey:  r.Get(Users.Metadata.PathText("$.prefs.null")),
				Missing:  r.GetPtr(Users.Metadata.PathText("$.missing")),
				PrefsRaw: r.Get(Users.Metadata.Path[deform.JSON[UserPrefs]]("$.prefs")),
			}
		}).From(Users).Where(
			Users.ID.Eq(r1),
			Users.Metadata.PathInt("$.tier").Gte(3),
			Users.Metadata.PathBool("$.active").Eq(true),
			Users.Metadata.PathText("$.missing").IsNull(),
		).One(ctx)
		if err != nil {
			t.Fatalf("JSON path extraction Row 1: %v", err)
		}
		if got1.Role != "editor" || got1.Tier != 3 || got1.Score != 42.5 || !got1.Active ||
			!got1.Prefs.Valid || got1.Prefs.V.Theme != "light" || got1.Prefs.V.Null != "kept" ||
			got1.NullKey != "kept" || got1.Missing != nil {
			t.Fatalf("Row 1 JSON path mismatch: %+v", got1)
		}

		// F07 Probe: JSON null property extraction should yield SQL NULL (nil pointers) cleanly without cast/unquote errors.
		type nullPropView struct {
			Role   *string
			Tier   *int64
			Score  *float64
			Active *bool
		}
		nullPropQ := env.Client.Select(func(r *deform.Row) nullPropView {
			return nullPropView{
				Role:   r.GetPtr(Users.Metadata.PathText("$.role")),
				Tier:   r.GetPtr(Users.Metadata.PathInt("$.tier")),
				Score:  r.GetPtr(Users.Metadata.PathFloat("$.score")),
				Active: r.GetPtr(Users.Metadata.PathBool("$.active")),
			}
		}).From(Users).Where(Users.ID.Eq(r2))
		nullSQL, _, _ := nullPropQ.ToSQL()
		got2, err := nullPropQ.One(ctx)
		if err != nil {
			t.Errorf("F07 JSON null property extraction error (SQL=%s): %v", nullSQL, err)
		} else if got2.Role != nil || got2.Tier != nil || got2.Score != nil || got2.Active != nil {
			t.Errorf("F07 JSON null properties coerced instead of nil (SQL=%s): got Role=%v Tier=%v Score=%v Active=%v",
				nullSQL, ptrStr(got2.Role), ptrInt64(got2.Tier), ptrFloat64(got2.Score), ptrBool(got2.Active))
		}

		// JSON Contains.
		containsQ := env.Client.SelectCol(Users.ID).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Metadata.Contains(map[string]any{"role": "editor"}))
		if env.IsSQLite() {
			if _, err := containsQ.All(ctx); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("SQLite Contains err = %v, want ErrUnsupportedByDialect", err)
			}
		} else {
			cIDs, err := containsQ.All(ctx)
			if err != nil || !slices.Equal(cIDs, []int64{r1}) {
				t.Fatalf("Contains = (%v, %v), want [%d]", cIDs, err, r1)
			}
		}

		// F08 Disallowed JSON paths.
		for _, badPath := range []string{"$.tags[0]", `$."a-b"`} {
			if _, _, err := env.Client.SelectCol(Users.Metadata.PathText(badPath)).From(Users).ToSQL(); !errors.Is(err, deform.ErrUnsupportedByDialect) {
				t.Fatalf("path %q err = %v, want ErrUnsupportedByDialect", badPath, err)
			}
		}
	})
}

func ptrStr(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%q", *p)
}
func ptrInt64(p *int64) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%d", *p)
}
func ptrFloat64(p *float64) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v", *p)
}
func ptrBool(p *bool) string {
	if p == nil {
		return "<nil>"
	}
	return fmt.Sprintf("%v", *p)
}

// S19 — Raw / RawCond Escape Hatches, Typed Params & ?? Literal Escaping
func TestE2E_S19_RawEscapeHatchesAndLiteralEscaping(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s19-acme", "S19 Acme")

		u1 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "vip_user@test").Set(Users.Name, "U1").
			SetJSON(Users.Metadata, UserMetadata{Role: "admin"}), Users.ID, "u1")
		u2 := readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "a_vip@test").Set(Users.Name, "U2").
			SetJSON(Users.Metadata, UserMetadata{Role: "guest"}), Users.ID, "u2")
		_ = readA_execInsertID(t, ctx, env, env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "axvip@test").Set(Users.Name, "U3").
			SetJSON(Users.Metadata, UserMetadata{}), Users.ID, "u3")

		_ = readA_insertOrder(t, ctx, env, tid, u1, "S19-1", "paid", 150, nil)
		_ = readA_insertOrder(t, ctx, env, tid, u1, "S19-2", "paid", 250, nil)

		// 1. Raw[int64] scalar expression with column node interpolation.
		type sumRow struct {
			ID    int64
			Total int64
		}
		sumRows, err := env.Client.Select(func(r *deform.Row) sumRow {
			return sumRow{
				ID:    r.Get(Users.ID),
				Total: r.Get(deform.Raw[int64]("COALESCE(SUM(?), 0)", Orders.Total)),
			}
		}).From(Users).
			LeftJoin(Orders, Users.ID.EqCol(Orders.UserID)).
			Where(Users.ID.In(u1, u2)).
			GroupBy(Users.ID).
			OrderBy(Users.ID.Asc()).
			All(ctx)
		if err != nil {
			t.Fatalf("Raw COALESCE SUM: %v", err)
		}
		if len(sumRows) != 2 || sumRows[0] != (sumRow{ID: u1, Total: 400}) || sumRows[1] != (sumRow{ID: u2, Total: 0}) {
			t.Fatalf("Raw COALESCE SUM rows = %+v", sumRows)
		}

		// 2. RawCond LIKE ... ESCAPE '!' after regular Eq condition.
		escQ := env.Client.SelectCol(Users.Email).
			From(Users).
			Where(Users.TenantID.Eq(tid), deform.RawCond("? LIKE ? ESCAPE '!'", Users.Email, "%!_vip%")).
			OrderBy(Users.ID.Asc())
		escEmails, err := escQ.All(ctx)
		if err != nil {
			t.Fatalf("RawCond ESCAPE: %v", err)
		}
		if !slices.Equal(escEmails, []string{"a_vip@test"}) {
			t.Fatalf("RawCond ESCAPE = %v, want [a_vip@test] (must not match axvip@test)", escEmails)
		}

		// 3. PG ?? literal escaping for JSONB key-exists `?` operator + $1, $2 renumbering.
		if env.IsPostgres() {
			pgRawQ := env.Client.SelectCol(Users.ID).
				From(Users).
				Where(Users.TenantID.Eq(tid), deform.RawCond("? ?? ?", Users.Metadata, "role")).
				OrderBy(Users.ID.Asc())
			pgSQL, pgArgs, err := pgRawQ.ToSQL()
			if err != nil {
				t.Fatalf("PG ?? ToSQL: %v", err)
			}
			if !strings.Contains(pgSQL, "$1") || !strings.Contains(pgSQL, "$2") || strings.Contains(pgSQL, "??") || len(pgArgs) != 2 {
				t.Fatalf("unexpected PG ?? SQL/args: %s / %v", pgSQL, pgArgs)
			}
			pgIDs, err := pgRawQ.All(ctx)
			if err != nil || !slices.Equal(pgIDs, []int64{u1, u2}) {
				t.Fatalf("PG ?? execution = (%v, %v), want [%d, %d]", pgIDs, err, u1, u2)
			}
		}

		// 4. ErrRawArgMismatch.
		if _, _, err := env.Client.SelectCol(Users.ID).From(Users).Where(deform.RawCond("? = ? AND ?", Users.ID, 1)).ToSQL(); !errors.Is(err, deform.ErrRawArgMismatch) {
			t.Fatalf("RawCond mismatch err = %v, want ErrRawArgMismatch", err)
		}
	})
}

// S20 — CompileSelect + WithClient + .Prepare(ctx) Concurrency & Transaction Pinning (F02, F03)
func TestE2E_S20_CompileSelectPrepareAndTxPinning(t *testing.T) {
	type s20Req struct {
		TenantID int64
		MinBal   int64
		Limit    int
	}
	type s20Row struct {
		ID      int64
		Balance int64
	}

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s20-acme", "S20 Acme")

		for i := range 5 {
			bal := int64((i + 1) * 100)
			_ = readA_insertUser(t, ctx, env, tid, fmt.Sprintf("u%d@s20", i+1), fmt.Sprintf("U%d", i+1), bal, "active", nil, nil, nil)
		}

		b := deform.NewBuilder(env.Dialect)
		tmpl := deform.MustCompileSelect(func(p *deform.Params[s20Req]) *deform.SelectQuery[s20Row] {
			tArg := deform.Arg(p, func(r s20Req) int64 { return r.TenantID })
			minArg := deform.Arg(p, func(r s20Req) int64 { return r.MinBal })
			limArg := deform.Arg(p, func(r s20Req) int { return r.Limit })
			return b.Select(func(r *deform.Row) s20Row {
				return s20Row{ID: r.Get(Users.ID), Balance: r.Get(Users.Balance)}
			}).From(Users).
				Where(
					Users.TenantID.EqExpr(tArg),
					deform.Or(Users.Balance.GtExpr(minArg), Users.Balance.EqExpr(minArg)), // minArg reused twice!
				).
				OrderBy(Users.ID.Asc()).
				LimitExpr(limArg)
		})

		bound := tmpl.WithClient(env.Client)
		req := s20Req{TenantID: tid, MinBal: 300, Limit: 10}

		// 16 concurrent goroutines calling CompiledQuery.All under -race.
		var wg sync.WaitGroup
		errs := make(chan error, 16)
		for range 16 {
			wg.Go(func() {
				rows, err := bound.All(ctx, req)
				if err != nil {
					errs <- err
					return
				}
				if len(rows) != 3 || rows[0].Balance != 300 || rows[1].Balance != 400 || rows[2].Balance != 500 {
					errs <- fmt.Errorf("unexpected compiled rows: %+v", rows)
				}
			})
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("concurrent CompiledQuery.All: %v", err)
		}

		// F02 Probe: Prepare(ctx) should work on all DB targets including postgres-pgx!
		prep, err := bound.Prepare(ctx)
		if err != nil {
			t.Fatalf("F02 Prepare(ctx) failed on %s: %v", env.Kind, err)
		}
		defer prep.Close()

		// 16 concurrent goroutines calling PreparedQuery.All / One / Iter.
		prepErrs := make(chan error, 16)
		for g := range 16 {
			wg.Go(func() {
				switch g % 3 {
				case 0:
					rows, err := prep.All(ctx, req)
					if err != nil || len(rows) != 3 {
						prepErrs <- fmt.Errorf("prep.All = (%d, %v)", len(rows), err)
					}
				case 1:
					one, err := prep.One(ctx, s20Req{TenantID: tid, MinBal: 500, Limit: 1})
					if err != nil || one.Balance != 500 {
						prepErrs <- fmt.Errorf("prep.One = (%+v, %v)", one, err)
					}
				case 2:
					var count int
					for _, err := range prep.Iter(ctx, req) {
						if err != nil {
							prepErrs <- err
							return
						}
						count++
					}
					if count != 3 {
						prepErrs <- fmt.Errorf("prep.Iter count = %d, want 3", count)
					}
				}
			})
		}
		wg.Wait()
		close(prepErrs)
		for err := range prepErrs {
			t.Fatalf("concurrent PreparedQuery: %v", err)
		}

		// Execute pool-prepared statement inside WithinTx (exercises txStmtBinder).
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			rows, err := prep.All(txCtx, req)
			if err != nil || len(rows) != 3 {
				return fmt.Errorf("prep.All inside WithinTx = (%d, %v)", len(rows), err)
			}
			return nil
		}); err != nil {
			t.Fatalf("WithinTx prep.All: %v", err)
		}

		// Close and verify ErrStmtClosed.
		if err := prep.Close(); err != nil {
			t.Fatalf("prep.Close: %v", err)
		}
		if _, err := prep.All(ctx, req); !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("prep.All after Close = %v, want ErrStmtClosed", err)
		}
		if _, err := prep.One(ctx, req); !errors.Is(err, deform.ErrStmtClosed) {
			t.Fatalf("prep.One after Close = %v, want ErrStmtClosed", err)
		}
		for _, err := range prep.Iter(ctx, req) {
			if !errors.Is(err, deform.ErrStmtClosed) {
				t.Fatalf("prep.Iter after Close = %v, want ErrStmtClosed", err)
			}
		}

		// F03 Probe: Prepare inside WithinTx, commit tx, then call All outside tx.
		var prepInTx *deform.PreparedQuery[s20Req, s20Row]
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			var perr error
			prepInTx, perr = bound.Prepare(txCtx)
			if perr != nil {
				return perr
			}
			rows, err := prepInTx.All(txCtx, req)
			if err != nil || len(rows) != 3 {
				return fmt.Errorf("prepInTx inside owning tx = (%d, %v)", len(rows), err)
			}
			return nil
		}); err != nil {
			t.Fatalf("WithinTx prepare-in-tx: %v", err)
		}
		defer prepInTx.Close()
		_, postTxErr := prepInTx.All(ctx, req)
		if !errors.Is(postTxErr, deform.ErrStmtClosed) {
			t.Fatalf("F03: expected ErrStmtClosed calling tx-prepared statement after commit, got %v", postTxErr)
		}
		if err := env.Client.WithinTx(ctx, func(tx2Ctx context.Context) error {
			_, crossErr := prepInTx.All(tx2Ctx, req)
			if !errors.Is(crossErr, deform.ErrStmtClosed) {
				return fmt.Errorf("expected ErrStmtClosed in second tx, got %v", crossErr)
			}
			return nil
		}); err != nil {
			t.Fatalf("F03 cross-tx reuse check: %v", err)
		}
		t.Logf("F03 verified ErrStmtClosed on post-commit tx-prepared reuse (%s): %v", env.Kind, postTxErr)
	})
}

func readA_openSingleConnClient(t *testing.T, env *TargetEnv) *deform.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	switch env.Kind {
	case TargetPostgresStdlib:
		db, err := sql.Open("pgx", postgresDSN())
		if err != nil {
			t.Fatalf("open local pg stdlib: %v", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		t.Cleanup(func() { _ = db.Close() })
		if err := db.PingContext(ctx); err != nil {
			t.Fatalf("ping local pg stdlib: %v", err)
		}
		return deform.NewClient(db, env.Dialect)

	case TargetPostgresPGX:
		cfg, err := pgxpool.ParseConfig(postgresDSN())
		if err != nil {
			t.Fatalf("parse pgxpool config: %v", err)
		}
		cfg.MaxConns = 1
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatalf("open local pgxpool(1): %v", err)
		}
		t.Cleanup(pool.Close)
		if err := pool.Ping(ctx); err != nil {
			t.Fatalf("ping local pgxpool(1): %v", err)
		}
		return pgxdeform.NewClient(pool)

	case TargetMySQL:
		db, err := sql.Open("mysql", mysqlDSN())
		if err != nil {
			t.Fatalf("open local mysql: %v", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		t.Cleanup(func() { _ = db.Close() })
		if err := db.PingContext(ctx); err != nil {
			t.Fatalf("ping local mysql: %v", err)
		}
		return deform.NewClient(db, env.Dialect)

	case TargetSQLite:
		dbPath := filepath.Join(t.TempDir(), "s21_single.sqlite")
		u := url.URL{Scheme: "file", Path: filepath.ToSlash(dbPath)}
		q := url.Values{}
		q.Add("_pragma", "foreign_keys(1)")
		q.Add("_pragma", "journal_mode(WAL)")
		q.Add("_pragma", "busy_timeout(5000)")
		u.RawQuery = q.Encode()
		db, err := sql.Open("sqlite", u.String())
		if err != nil {
			t.Fatalf("open local sqlite: %v", err)
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
		t.Cleanup(func() { _ = db.Close() })
		for _, stmt := range schemaDDL(TargetSQLite) {
			if _, err := db.ExecContext(ctx, stmt); err != nil {
				t.Fatalf("local sqlite schema DDL: %v", err)
			}
		}
		return deform.NewClient(db, env.Dialect)

	default:
		t.Fatalf("unexpected target %s", env.Kind)
		return nil
	}
}

// S21 — Iter Streaming: Full Scan, Mid-Stream Early Break & Connection Pool Starvation Check
func TestE2E_S21_IterStreamingAndEarlyBreakPoolSafety(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		localClient := readA_openSingleConnClient(t, env)

		// Seed 25 users through localClient (works on PG/MySQL shared tables AND local SQLite file).
		var tid int64
		if env.SupportsReturning {
			id, err := localClient.Insert(Tenants).Set(Tenants.Slug, "s21-acme").Set(Tenants.Name, "S21").ReturningCol(Tenants.ID).One(ctx)
			if err != nil {
				t.Fatalf("insert tenant: %v", err)
			}
			tid = id
		} else {
			res, err := localClient.Insert(Tenants).Set(Tenants.Slug, "s21-acme").Set(Tenants.Name, "S21").Exec(ctx)
			if err != nil {
				t.Fatalf("insert tenant: %v", err)
			}
			tid, _ = res.LastInsertId()
		}

		type seedRow struct {
			Email string
			Bio   *string
			Score *float64
			Meta  *UserMetadata
		}
		seeds := make([]seedRow, 25)
		for i := range seeds {
			s := seedRow{Email: fmt.Sprintf("u%02d@s21", i)}
			if i%2 == 0 {
				b := fmt.Sprintf("bio-%d", i)
				sc := float64(i) + 0.5
				m := UserMetadata{Role: fmt.Sprintf("role-%d", i), Tier: i}
				s.Bio, s.Score, s.Meta = &b, &sc, &m
			}
			seeds[i] = s
		}
		if _, err := localClient.InsertBatch(Users, seeds, func(s seedRow, w *deform.RowWriter) {
			w.Set(Users.TenantID, tid)
			w.Set(Users.Email, s.Email)
			w.Set(Users.Name, s.Email)
			if s.Bio != nil {
				w.Set(Users.Bio, *s.Bio)
				w.Set(Users.Score, *s.Score)
				w.SetJSON(Users.Metadata, *s.Meta)
			} else {
				w.SetNull(Users.Bio)
				w.SetNull(Users.Score)
				w.SetNull(Users.Metadata)
			}
		}).Exec(ctx); err != nil {
			t.Fatalf("seed 25 users: %v", err)
		}

		type iterView struct {
			ID    int64
			Email string
			Bio   *string
			Score sql.Null[float64]
			Meta  *UserMetadata
		}
		selQ := localClient.Select(func(r *deform.Row) iterView {
			return iterView{
				ID:    r.Get(Users.ID),
				Email: r.Get(Users.Email),
				Bio:   r.GetPtr(Users.Bio),
				Score: r.GetNull(Users.Score),
				Meta:  r.GetJSONPtr(Users.Metadata),
			}
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc())

		// 10 consecutive early-break Iter loops on a 1-connection pool.
		for iterRun := range 10 {
			seen := 0
			for _, err := range selQ.Iter(ctx) {
				if err != nil {
					t.Fatalf("Iter run %d: %v", iterRun, err)
				}
				seen++
				if seen == 3 {
					break
				}
			}
			if seen != 3 {
				t.Fatalf("Iter run %d saw %d rows, want 3", iterRun, seen)
			}
		}

		// Immediate follow-up query with 2s timeout must succeed without connection starvation.
		ctx2, cancel2 := context.WithTimeout(ctx, 2*time.Second)
		defer cancel2()
		cnt, err := localClient.SelectCol(deform.CountAll()).From(Users).Where(Users.TenantID.Eq(tid)).One(ctx2)
		if err != nil || cnt != 25 {
			t.Fatalf("post-Iter follow-up Count = (%d, %v), want (25, nil)", cnt, err)
		}

		// CompiledQuery.Iter early break.
		compiled := deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[int64] {
			return localClient.SelectCol(Users.ID).From(Users).Where(Users.TenantID.EqExpr(p.Value())).OrderBy(Users.ID.Asc()).SelectQuery
		})
		cSeen := 0
		for _, err := range compiled.Iter(ctx2, tid) {
			if err != nil {
				t.Fatalf("CompiledQuery.Iter: %v", err)
			}
			cSeen++
			if cSeen == 2 {
				break
			}
		}

		// PreparedQuery.Iter early break (for executors implementing StmtPreparer).
		if prep, perr := compiled.Prepare(ctx2); perr == nil {
			pSeen := 0
			for _, err := range prep.Iter(ctx2, tid) {
				if err != nil {
					_ = prep.Close()
					t.Fatalf("PreparedQuery.Iter: %v", err)
				}
				pSeen++
				if pSeen == 2 {
					break
				}
			}
			_ = prep.Close()
		}

		// ReturningQuery.Iter early break.
		if env.SupportsReturning {
			rSeen := 0
			retQ := localClient.InsertBatch(Tenants, []string{"s21-r1", "s21-r2", "s21-r3"}, func(slug string, w *deform.RowWriter) {
				w.Set(Tenants.Slug, slug)
				w.Set(Tenants.Name, slug)
			}).ReturningCol(Tenants.ID)
			for _, err := range retQ.Iter(ctx2) {
				if err != nil {
					t.Fatalf("ReturningQuery.Iter: %v", err)
				}
				rSeen++
				break
			}
			if rSeen != 1 {
				t.Fatalf("ReturningQuery.Iter seen = %d, want 1", rSeen)
			}
		}

		// Full 25-row Iter verifying resetSlots clears nullable & JSON slots between every row.
		var all []iterView
		for item, err := range selQ.Iter(ctx2) {
			if err != nil {
				t.Fatalf("full Iter: %v", err)
			}
			all = append(all, item)
		}
		if len(all) != 25 {
			t.Fatalf("full Iter len = %d, want 25", len(all))
		}
		for i, row := range all {
			if i%2 == 0 {
				if row.Bio == nil || *row.Bio != fmt.Sprintf("bio-%d", i) || !row.Score.Valid || row.Meta == nil || row.Meta.Tier != i {
					t.Fatalf("full Iter even row %d mismatch: %+v", i, row)
				}
			} else {
				if row.Bio != nil || row.Score.Valid || row.Meta != nil {
					t.Fatalf("full Iter odd row %d leaked prior row slot! got: %+v", i, row)
				}
			}
		}
	})
}

// S22 — driver/pgx (postgres-pgx) vs database/sql (postgres-stdlib) Behavioral Parity
func TestE2E_S22_PGXVsStdlibBehavioralParity(t *testing.T) {
	type parityResult struct {
		rowsAffected  int64
		lastInsertErr string
		noRowsBothErr bool
		metaRole      string
		nullMetaNil   bool
		roSQLState    string
		uniqSQLState  string
	}
	results := make(map[TargetKind]parityResult)

	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		if !env.IsPostgres() {
			t.Skipf("S22 tests PostgreSQL stdlib vs pgx parity; skipping %s", env.Kind)
		}
		ctx := t.Context()
		var pr parityResult

		// 1. Insert + Exec -> RowsAffected == 1 and LastInsertId error.
		res, err := env.Client.Insert(Tenants).
			Set(Tenants.Slug, "s22-acme").
			Set(Tenants.Name, "S22 Acme").
			Exec(ctx)
		if err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
		ra, err := res.RowsAffected()
		if err != nil || ra != 1 {
			t.Fatalf("RowsAffected = (%d, %v), want 1", ra, err)
		}
		pr.rowsAffected = ra
		_, lidErr := res.LastInsertId()
		if lidErr == nil {
			t.Fatalf("expected LastInsertId error on PostgreSQL %s, got nil", env.Kind)
		}
		pr.lastInsertErr = lidErr.Error()
		if env.Kind == TargetPostgresPGX && !errors.Is(lidErr, deform.ErrUnsupportedByDialect) {
			t.Fatalf("pgxdeform LastInsertId err = %v, want ErrUnsupportedByDialect", lidErr)
		}
		t.Logf("%s LastInsertId error: %v", env.Kind, lidErr)

		// 2. Select.One on empty -> ErrNoRows AND sql.ErrNoRows.
		_, err = env.Client.SelectCol(Tenants.ID).From(Tenants).Where(Tenants.Slug.Eq("missing")).One(ctx)
		if !errors.Is(err, deform.ErrNoRows) || !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("empty One err = %v, want ErrNoRows & sql.ErrNoRows", err)
		}
		pr.noRowsBothErr = true

		// 3. JSON[UserMetadata] roundtrip (SetJSON & SetNull).
		tid, err := env.Client.SelectCol(Tenants.ID).From(Tenants).Where(Tenants.Slug.Eq("s22-acme")).One(ctx)
		if err != nil {
			t.Fatalf("select tenant id: %v", err)
		}
		if _, err := env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "j1@s22").Set(Users.Name, "J1").
			SetJSON(Users.Metadata, UserMetadata{Role: "owner", Tier: 9}).Exec(ctx); err != nil {
			t.Fatalf("insert j1: %v", err)
		}
		if _, err := env.Client.Insert(Users).
			Set(Users.TenantID, tid).Set(Users.Email, "j2@s22").Set(Users.Name, "J2").
			SetNull(Users.Metadata).Exec(ctx); err != nil {
			t.Fatalf("insert j2: %v", err)
		}
		j1Meta, err := env.Client.Select(func(r *deform.Row) UserMetadata { return r.GetJSON(Users.Metadata) }).
			From(Users).Where(Users.Email.Eq("j1@s22")).One(ctx)
		if err != nil || j1Meta.Role != "owner" || j1Meta.Tier != 9 {
			t.Fatalf("j1 meta = (%+v, %v)", j1Meta, err)
		}
		pr.metaRole = j1Meta.Role
		j2Ptr, err := env.Client.Select(func(r *deform.Row) *UserMetadata { return r.GetJSONPtr(Users.Metadata) }).
			From(Users).Where(Users.Email.Eq("j2@s22")).One(ctx)
		if err != nil || j2Ptr != nil {
			t.Fatalf("j2 ptr = (%+v, %v), want nil", j2Ptr, err)
		}
		pr.nullMetaNil = true

		// 4. WithinTx with Serializable + ReadOnly -> read succeeds, write fails with SQLSTATE 25006.
		errRO := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			cnt, err := env.Client.SelectCol(deform.CountAll()).From(Users).One(txCtx)
			if err != nil || cnt != 2 {
				return fmt.Errorf("read inside readonly tx = (%d, %v)", cnt, err)
			}
			_, werr := env.Client.Insert(Tenants).Set(Tenants.Slug, "ro-fail").Set(Tenants.Name, "RO").Exec(txCtx)
			return werr
		}, deform.WithIsolation(sql.LevelSerializable), deform.WithReadOnly())
		var pgErrRO *pgconn.PgError
		if !errors.As(errRO, &pgErrRO) || pgErrRO.Code != "25006" {
			t.Fatalf("readonly tx err = %v (PgError=%+v), want SQLSTATE 25006", errRO, pgErrRO)
		}
		pr.roSQLState = pgErrRO.Code

		// 5. Unique violation -> *pgconn.PgError Code == "23505".
		_, errDup := env.Client.Insert(Tenants).Set(Tenants.Slug, "s22-acme").Set(Tenants.Name, "Dup").Exec(ctx)
		var pgErrDup *pgconn.PgError
		if !errors.As(errDup, &pgErrDup) || pgErrDup.Code != "23505" {
			t.Fatalf("unique violation err = %v (PgError=%+v), want SQLSTATE 23505", errDup, pgErrDup)
		}
		pr.uniqSQLState = pgErrDup.Code

		results[env.Kind] = pr
	})

	std, okStd := results[TargetPostgresStdlib]
	pgxRes, okPgx := results[TargetPostgresPGX]
	if okStd && okPgx {
		if std.rowsAffected != pgxRes.rowsAffected || std.noRowsBothErr != pgxRes.noRowsBothErr ||
			std.metaRole != pgxRes.metaRole || std.nullMetaNil != pgxRes.nullMetaNil ||
			std.roSQLState != pgxRes.roSQLState || std.uniqSQLState != pgxRes.uniqSQLState {
			t.Fatalf("PG stdlib vs pgx parity mismatch:\nstdlib=%+v\npgx=%+v", std, pgxRes)
		}
	}
}

type readA_hookEvent struct {
	Info   deform.HookInfo
	Result deform.HookResult
	Phase  string
}

type readA_recordingHook struct {
	mu     sync.Mutex
	events []readA_hookEvent
	label  string
}

func (h *readA_recordingHook) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	copied := *info
	copied.Args = slices.Clone(info.Args)
	h.mu.Lock()
	h.events = append(h.events, readA_hookEvent{Info: copied, Phase: h.label + ":before"})
	h.mu.Unlock()
	return ctx, func(res deform.HookResult) {
		h.mu.Lock()
		h.events = append(h.events, readA_hookEvent{Info: copied, Result: res, Phase: h.label + ":after"})
		h.mu.Unlock()
	}
}

func (h *readA_recordingHook) snapshot() []readA_hookEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.events)
}

func (h *readA_recordingHook) reset() {
	h.mu.Lock()
	h.events = nil
	h.mu.Unlock()
}

// S23 — OpenTelemetry (otel/hook.go) & Custom Hook Observability on Reads (F15)
func TestE2E_S23_OTelAndCustomHooksOnReads(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s23-acme", "S23 Acme")
		var u1 int64
		for i := range 5 {
			uid := readA_insertUser(t, ctx, env, tid, fmt.Sprintf("u%d@s23", i), fmt.Sprintf("U%d", i), 0, "active", nil, nil, nil)
			if i == 0 {
				u1 = uid
			}
		}
		if _, err := env.Client.Insert(Sessions).
			Set(Sessions.UserID, u1).
			Set(Sessions.Token, "tok-s23").
			Set(Sessions.ExpiresAt, time.Now().UTC().Add(time.Hour)).
			Exec(ctx); err != nil {
			t.Fatalf("insert session: %v", err)
		}

		// 1. Default WithDBQueryText(false): db.query.text must be absent.
		sr1 := tracetest.NewInMemoryExporter()
		tp1 := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr1))
		t.Cleanup(func() { _ = tp1.Shutdown(context.Background()) })
		mr1 := sdkmetric.NewManualReader()
		mp1 := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr1))
		t.Cleanup(func() { _ = mp1.Shutdown(context.Background()) })

		cDefault := env.NewClient(deform.WithHooks(deformotel.NewHook(
			deformotel.WithTracerProvider(tp1),
			deformotel.WithMeterProvider(mp1),
		)))
		if _, err := cDefault.SelectCol(Users.Email).From(Users).Where(Users.Email.Eq("secret-pii@s23")).One(ctx); !errors.Is(err, deform.ErrNoRows) {
			t.Fatalf("expected ErrNoRows, got %v", err)
		}
		spans1 := sr1.GetSpans()
		if len(spans1) != 1 {
			t.Fatalf("spans1 len = %d, want 1", len(spans1))
		}
		if spans1[0].Status.Code == codes.Error {
			t.Fatalf("WithIgnoreErrNoRows(true) default should not set span status Error")
		}
		for _, attr := range spans1[0].Attributes {
			if attr.Key == "db.query.text" || attr.Key == "error.type" || strings.Contains(attr.Value.AsString(), "secret-pii") {
				t.Fatalf("unexpected span attr with defaults: %s=%v", attr.Key, attr.Value.AsInterface())
			}
		}

		// 2. Custom hook + OTel hook with WithDBQueryText(true) + WithIgnoreErrNoRows(false) + LIFO check.
		sr2 := tracetest.NewInMemoryExporter()
		tp2 := sdktrace.NewTracerProvider(sdktrace.WithSyncer(sr2))
		t.Cleanup(func() { _ = tp2.Shutdown(context.Background()) })
		mr2 := sdkmetric.NewManualReader()
		mp2 := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr2))
		t.Cleanup(func() { _ = mp2.Shutdown(context.Background()) })

		hOuter := &readA_recordingHook{label: "outer"}
		hInner := &readA_recordingHook{label: "inner"}
		otelErrHook := deformotel.NewHook(
			deformotel.WithTracerProvider(tp2),
			deformotel.WithMeterProvider(mp2),
			deformotel.WithDBQueryText(true),
			deformotel.WithIgnoreErrNoRows(false),
			deformotel.WithAttributes(attribute.String("e2e.s23", "true")),
		)
		cObs := env.NewClient(deform.WithHooks(hOuter, otelErrHook, hInner))

		// Verify ErrNoRows marks span Error when WithIgnoreErrNoRows(false) while custom hook gets ErrNoRows.
		_, _ = cObs.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("pii-value")).One(ctx)
		evOuter := hOuter.snapshot()
		evInner := hInner.snapshot()
		if len(evOuter) != 2 || len(evInner) != 2 {
			t.Fatalf("expected 2 events per hook, got outer=%d inner=%d", len(evOuter), len(evInner))
		}
		if !errors.Is(evOuter[1].Result.Err, deform.ErrNoRows) || evOuter[1].Result.Rows != 0 {
			t.Fatalf("custom hook Result = %+v, want Rows=0 Err=ErrNoRows", evOuter[1].Result)
		}
		spans2 := sr2.GetSpans()
		if len(spans2) != 1 || spans2[0].Status.Code != codes.Error || spans2[0].Name != "SELECT users" {
			t.Fatalf("unexpected err span: %+v", spans2)
		}
		var hasQueryText bool
		for _, attr := range spans2[0].Attributes {
			if attr.Key == "db.query.text" {
				hasQueryText = true
			}
			if strings.Contains(attr.Value.AsString(), "pii-value") {
				t.Fatalf("bound arg leaked into span attribute %s=%q", attr.Key, attr.Value.AsString())
			}
		}
		if !hasQueryText || len(spans2[0].Events) == 0 {
			t.Fatalf("missing expected span fields: hasQueryText=%v events=%d", hasQueryText, len(spans2[0].Events))
		}
		// otel/hook.go records error.type on the duration metric attributes.
		var rmErr metricdata.ResourceMetrics
		if err := mr2.Collect(ctx, &rmErr); err != nil {
			t.Fatalf("collect error metric: %v", err)
		}
		var hasMetricErrorType bool
		for _, sm := range rmErr.ScopeMetrics {
			for _, m := range sm.Metrics {
				if hist, ok := m.Data.(metricdata.Histogram[float64]); ok {
					for _, dp := range hist.DataPoints {
						if v, ok := dp.Attributes.Value("error.type"); ok && v.AsString() != "" {
							hasMetricErrorType = true
						}
					}
				}
			}
		}
		if !hasMetricErrorType {
			t.Fatalf("expected error.type attribute on db.client.operation.duration metric")
		}

		// Sessions span (schema:"auth").
		sr2.Reset()
		hOuter.reset()
		if _, err := cObs.SelectCol(Sessions.Token).From(Sessions).Where(Sessions.UserID.Eq(u1)).One(ctx); err != nil {
			t.Fatalf("Sessions One: %v", err)
		}
		sessSpans := sr2.GetSpans()
		if len(sessSpans) != 1 || sessSpans[0].Name != "SELECT auth.sessions" {
			t.Fatalf("sessions span = %+v, want name 'SELECT auth.sessions'", sessSpans)
		}

		// Page(1, 2) fires 2 SELECT spans, Distinct().Count() sets db.collection.name == "_deform_cnt", Iter early break reports Rows == 2.
		sr2.Reset()
		hOuter.reset()
		if _, err := cObs.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).Page(ctx, 1, 2); err != nil {
			t.Fatalf("Page: %v", err)
		}
		if len(sr2.GetSpans()) != 2 {
			t.Fatalf("Page expected 2 spans (COUNT + SELECT), got %d", len(sr2.GetSpans()))
		}

		sr2.Reset()
		if _, err := cObs.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Distinct().Count(ctx); err != nil {
			t.Fatalf("Distinct Count: %v", err)
		}
		distSpans := sr2.GetSpans()
		if len(distSpans) != 1 {
			t.Fatalf("Distinct Count spans = %d, want 1", len(distSpans))
		}
		var collName string
		for _, attr := range distSpans[0].Attributes {
			if attr.Key == "db.collection.name" {
				collName = attr.Value.AsString()
			}
		}
		if collName != "_deform_cnt" {
			t.Fatalf("Distinct Count db.collection.name = %q, want _deform_cnt", collName)
		}

		hOuter.reset()
		seen := 0
		for _, err := range cObs.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).Iter(ctx) {
			if err != nil {
				t.Fatalf("Iter: %v", err)
			}
			seen++
			if seen == 2 {
				break
			}
		}
		iterEvs := hOuter.snapshot()
		if len(iterEvs) != 2 || iterEvs[1].Result.Rows != 2 || iterEvs[1].Result.Err != nil {
			t.Fatalf("Iter early break hook events = %+v, want Rows=2 Err=nil", iterEvs)
		}

		var rm metricdata.ResourceMetrics
		if err := mr2.Collect(ctx, &rm); err != nil || len(rm.ScopeMetrics) == 0 {
			t.Fatalf("metric collect = (%d scopes, %v)", len(rm.ScopeMetrics), err)
		}

		// F15 Probe: Panic inside Select mapper callback must still close rows & report non-nil Err to hooks.
		sr2.Reset()
		hOuter.reset()
		var recovered any
		func() {
			defer func() { recovered = recover() }()
			_, _ = cObs.Select(func(r *deform.Row) int64 {
				id := r.Get(Users.ID)
				// Only panic during actual row scanning (modeScan), not planning (modePlan where id == 0).
				if id > 0 {
					panic("boom-mapper")
				}
				return id
			}).From(Users).Where(Users.TenantID.Eq(tid)).All(ctx)
		}()
		if recovered != "boom-mapper" {
			t.Fatalf("expected panic 'boom-mapper', got %v", recovered)
		}
		panicEvs := hOuter.snapshot()
		if len(panicEvs) != 2 {
			t.Fatalf("expected hook after callback on mapper panic, got %d events", len(panicEvs))
		}
		if panicEvs[1].Result.Err == nil {
			t.Errorf("F15: HookResult.Err is nil on Select mapper panic (span status=%v); expected non-nil error",
				sr2.GetSpans()[0].Status.Code)
		}
	})
}

// S24 — Immutable Builder Branching & Concurrent Reuse Under -race
func TestE2E_S24_ImmutableBuilderBranchingUnderRace(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		t1 := readA_insertTenant(t, ctx, env, "s24-t1", "T1")
		t2 := readA_insertTenant(t, ctx, env, "s24-t2", "T2")

		_ = readA_insertUser(t, ctx, env, t1, "u1@s24", "U1", 100, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, t1, "u2@s24", "U2", 200, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, t1, "u3@s24", "U3", 300, "pending", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, t1, "u4@s24", "U4", 400, "pending", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, t2, "u5@s24", "U5", 500, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, t2, "u6@s24", "U6", 600, "active", nil, nil, nil)

		base := env.Client.Select(func(r *deform.Row) int64 { return r.Get(Users.ID) }).
			From(Users).
			Where(Users.TenantID.Eq(t1)).
			OrderBy(Users.ID.Asc())
		baseWin := deform.PartitionBy(Users.TenantID)

		wantSQL, wantArgs, err := base.ToSQL()
		if err != nil {
			t.Fatalf("base ToSQL: %v", err)
		}
		wantRows, err := base.All(ctx)
		if err != nil || len(wantRows) != 4 {
			t.Fatalf("base All = (%v, %v), want 4 rows", wantRows, err)
		}

		var wg sync.WaitGroup
		errCh := make(chan error, 12)
		for g := range 12 {
			wg.Go(func() {
				var q *deform.SelectQuery[int64]
				switch g % 6 {
				case 0:
					q = base.Where(Users.Status.Eq("active"))
				case 1:
					q = base.OrWhere(Users.TenantID.Eq(t2))
				case 2:
					q = base.WhereIf(true, Users.Balance.Gte(300)).WhereIf(false, Users.Balance.Lt(0))
				case 3:
					q = base.Join(Tenants, Users.TenantID.EqCol(Tenants.ID)).OrderBy(Users.Balance.Desc()).Limit(2).Offset(1)
				case 4:
					q = base.Distinct().Union(
						env.Client.Select(func(r *deform.Row) int64 { return r.Get(Users.ID) }).From(Users).Where(Users.TenantID.Eq(t2)),
					)
				case 5:
					w := baseWin.OrderBy(Users.Balance.Desc()).RowsBetween(deform.UnboundedPreceding, deform.CurrentRow)
					rows, err := env.Client.SelectCol(deform.Sum(Users.Balance).Over(w)).From(Users).Where(Users.TenantID.Eq(t1)).All(ctx)
					if err != nil || len(rows) != 4 {
						errCh <- fmt.Errorf("branch window = (%v, %v)", rows, err)
					}
					return
				}
				if _, _, err := q.ToSQL(); err != nil {
					errCh <- fmt.Errorf("branch %d ToSQL: %v", g, err)
					return
				}
				got, err := q.All(ctx)
				if err != nil {
					errCh <- fmt.Errorf("branch %d All: %v", g, err)
					return
				}
				switch g % 6 {
				case 0:
					if len(got) != 2 {
						errCh <- fmt.Errorf("branch 0 active len=%d, want 2", len(got))
					}
				case 1, 4:
					if len(got) != 6 {
						errCh <- fmt.Errorf("branch %d len=%d, want 6", g%6, len(got))
					}
				case 2, 3:
					if len(got) != 2 {
						errCh <- fmt.Errorf("branch %d len=%d, want 2", g%6, len(got))
					}
				}
			})
		}
		wg.Wait()
		close(errCh)
		for err := range errCh {
			t.Fatalf("concurrent branch failure: %v", err)
		}

		afterSQL, afterArgs, err := base.ToSQL()
		if err != nil {
			t.Fatalf("base ToSQL after: %v", err)
		}
		if afterSQL != wantSQL || fmt.Sprint(afterArgs) != fmt.Sprint(wantArgs) {
			t.Fatalf("base SQL mutated! before=%s (%v) after=%s (%v)", wantSQL, wantArgs, afterSQL, afterArgs)
		}
		afterRows, err := base.All(ctx)
		if err != nil || !slices.Equal(afterRows, wantRows) {
			t.Fatalf("base All mutated! before=%v after=%v err=%v", wantRows, afterRows, err)
		}
	})
}

// S25 — LIKE / NOT LIKE / ILIKE, Wildcard Escaping & Unicode / utf8mb4 Emoji Filtering (F16)
func TestE2E_S25_LikeILikeWildcardsAndUnicode(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s25-acme", "S25 Acme")

		_ = readA_insertUser(t, ctx, env, tid, "emoji@s25", "Alice 🚀", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "cjk@s25", "田中太郎", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "accent@s25", "José Álvarez", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "wild@s25", `100%_off\deal`, 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "xdeal@s25", "100x_off_deal", 0, "active", nil, nil, nil)

		// Exact & Like / NotLike roundtrip on 4-byte emoji and CJK.
		gotEmoji, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.Eq("Alice 🚀")).One(ctx)
		if err != nil || gotEmoji != "Alice 🚀" {
			t.Fatalf("emoji roundtrip = (%q, %v), want 'Alice 🚀'", gotEmoji, err)
		}
		gotCJK, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.Like("田中%")).One(ctx)
		if err != nil || gotCJK != "田中太郎" {
			t.Fatalf("CJK Like = (%q, %v), want '田中太郎'", gotCJK, err)
		}
		notLikeEmoji, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.NotLike("%🚀")).All(ctx)
		if err != nil || len(notLikeEmoji) != 4 {
			t.Fatalf("NotLike emoji = (%v, %v), want 4 rows", notLikeEmoji, err)
		}

		// ASCII ILike.
		asciiILike, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.ILike("alice%")).All(ctx)
		if err != nil || !slices.Equal(asciiILike, []string{"Alice 🚀"}) {
			t.Fatalf("ILike('alice%%') = (%v, %v), want ['Alice 🚀']", asciiILike, err)
		}

		// Unicode ILike: PG & MySQL fold UTF-8 accents; standard SQLite LOWER()/LIKE folds ASCII only (without ICU).
		if env.IsSQLite() {
			asciiFolded, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.TenantID.Eq(tid), Users.Name.ILike("josé%"), Users.Name.ILike("%ÁLVAREZ%")).
				All(ctx)
			if err != nil || !slices.Equal(asciiFolded, []string{"José Álvarez"}) {
				t.Fatalf("SQLite ASCII-folded ILike = (%v, %v), want [José Álvarez]", asciiFolded, err)
			}
			nonASCII, err := env.Client.SelectCol(Users.Name).From(Users).
				Where(Users.TenantID.Eq(tid), Users.Name.ILike("%álvarez%")).
				All(ctx)
			if err != nil {
				t.Fatalf("SQLite non-ASCII ILike: %v", err)
			}
			t.Logf("SQLite standard LOWER()/LIKE without ICU returned %v for ILike('%%álvarez%%') (documented ASCII-only folding)", nonASCII)
		} else {
			uniILike, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.ILike("%álvarez%")).All(ctx)
			if err != nil || !slices.Equal(uniILike, []string{"José Álvarez"}) {
				t.Fatalf("Unicode ILike('%%álvarez%%') = (%v, %v), want [José Álvarez]", uniILike, err)
			}
		}

		// Unescaped LIKE matches both literal %/_ and arbitrary chars.
		unesc, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid), Users.Name.Like("%100%_off%")).OrderBy(Users.ID.Asc()).All(ctx)
		if err != nil || len(unesc) != 2 {
			t.Fatalf("unescaped Like('%%100%%_off%%') = (%v, %v), want 2 rows", unesc, err)
		}

		// F16 Escaped LIKE / ILIKE helpers across all 4 targets.
		if gotEsc := deform.EscapeLike("100%_!x"); gotEsc != "100!%!_!!x" {
			t.Fatalf("EscapeLike = %q, want %q", gotEsc, "100!%!_!!x")
		}
		escLike, err := env.Client.SelectCol(Users.Name).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Name.LikeEscaped("%100!%!_off%", "!")).
			All(ctx)
		if err != nil || !slices.Equal(escLike, []string{`100%_off\deal`}) {
			t.Fatalf("LikeEscaped = (%v, %v), want [`100%%_off\\deal`]", escLike, err)
		}
		notEscLike, err := env.Client.SelectCol(Users.Name).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Name.NotLikeEscaped("%100!%!_off%", "!")).
			All(ctx)
		if err != nil || len(notEscLike) != 4 || slices.Contains(notEscLike, `100%_off\deal`) {
			t.Fatalf("NotLikeEscaped = (%v, %v), want 4 rows excluding literal", notEscLike, err)
		}
		escILike, err := env.Client.SelectCol(Users.Name).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Name.ILikeEscaped("%100!%!_OFF%", "!")).
			All(ctx)
		if err != nil || !slices.Equal(escILike, []string{`100%_off\deal`}) {
			t.Fatalf("ILikeEscaped = (%v, %v), want [`100%%_off\\deal`]", escILike, err)
		}
		likeContains, err := env.Client.SelectCol(Users.Name).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Name.LikeContains("100%_off")).
			All(ctx)
		if err != nil || !slices.Equal(likeContains, []string{`100%_off\deal`}) {
			t.Fatalf("LikeContains = (%v, %v), want [`100%%_off\\deal`]", likeContains, err)
		}
		ilikeContains, err := env.Client.SelectCol(Users.Name).From(Users).
			Where(Users.TenantID.Eq(tid), Users.Name.ILikeContains("100%_OFF")).
			All(ctx)
		if err != nil || !slices.Equal(ilikeContains, []string{`100%_off\deal`}) {
			t.Fatalf("ILikeContains = (%v, %v), want [`100%%_off\\deal`]", ilikeContains, err)
		}
	})
}

// S26 — One vs All vs ErrNoRows, Missing OneOrNil/Exists, Limit(0) & ErrInconsistentRowRead (F01)
func TestE2E_S26_OneAllErrNoRowsLimitZeroAndInconsistentRead(t *testing.T) {
	forEachTarget(t, func(t *testing.T, env *TargetEnv) {
		ctx := t.Context()
		tid := readA_insertTenant(t, ctx, env, "s26-acme", "S26 Acme")

		_ = readA_insertUser(t, ctx, env, tid, "ok@s26", "ok", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "flip@s26", "flip", 0, "active", nil, nil, nil)
		_ = readA_insertUser(t, ctx, env, tid, "third@s26", "third", 0, "active", nil, nil, nil)

		// 1. Missing match One -> wraps both deform.ErrNoRows and sql.ErrNoRows.
		_, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("missing@s26")).One(ctx)
		if !errors.Is(err, deform.ErrNoRows) || !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("missing One err = %v, want ErrNoRows & sql.ErrNoRows", err)
		}

		// 2. First-class OneOrNil(ctx) helper on ColQuery, SelectQuery, and Tuple2Query (F01).
		missVal, missOK, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("missing@s26")).OneOrNil(ctx)
		if err != nil || missOK || missVal != 0 {
			t.Fatalf("ColQuery.OneOrNil(missing) = (%d, %v, %v), want (0, false, nil)", missVal, missOK, err)
		}
		hitVal, hitOK, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.Email.Eq("ok@s26")).OneOrNil(ctx)
		if err != nil || !hitOK || hitVal != "ok" {
			t.Fatalf("ColQuery.OneOrNil(ok) = (%q, %v, %v), want ('ok', true, nil)", hitVal, hitOK, err)
		}
		selMiss, selMissOK, err := env.Client.Select(func(r *deform.Row) string { return r.Get(Users.Name) }).
			From(Users).Where(Users.Email.Eq("missing@s26")).OneOrNil(ctx)
		if err != nil || selMissOK || selMiss != "" {
			t.Fatalf("SelectQuery.OneOrNil(missing) = (%q, %v, %v)", selMiss, selMissOK, err)
		}
		tupHit, tupHitOK, err := env.Client.Select2(Users.Name, Users.Email).
			From(Users).Where(Users.Email.Eq("ok@s26")).OneOrNil(ctx)
		if err != nil || !tupHitOK || tupHit.V1 != "ok" || tupHit.V2 != "ok@s26" {
			t.Fatalf("Tuple2Query.OneOrNil(ok) = (%+v, %v, %v)", tupHit, tupHitOK, err)
		}

		// 3. First-class Exists(ctx) helper (F01), plus CastInt(Val(1)).Limit(1).
		existsFalse, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("missing@s26")).Exists(ctx)
		if err != nil || existsFalse {
			t.Fatalf("Exists(missing) = (%v, %v), want (false, nil)", existsFalse, err)
		}
		existsTrue, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.Email.Eq("ok@s26")).Exists(ctx)
		if err != nil || !existsTrue {
			t.Fatalf("Exists(ok) = (%v, %v), want (true, nil)", existsTrue, err)
		}
		existsIgnoresPaging, err := env.Client.Select(func(r *deform.Row) int64 { return r.Get(Users.ID) }).
			From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Desc()).Limit(0).Exists(ctx)
		if err != nil || !existsIgnoresPaging {
			t.Fatalf("Exists(Limit(0)) = (%v, %v), want (true, nil)", existsIgnoresPaging, err)
		}
		ones, err := env.Client.SelectCol(deform.CastInt(deform.Val(int64(1)))).From(Users).Where(Users.Email.Eq("ok@s26")).Limit(1).All(ctx)
		if err != nil || len(ones) != 1 || ones[0] != 1 {
			t.Fatalf("CastInt(Val(1)) Exists idiom = (%v, %v), want [1]", ones, err)
		}

		// 4. Limit(0).All(ctx) must return 0 rows, NOT all 3 rows!
		lim0, err := env.Client.SelectCol(Users.ID).From(Users).Where(Users.TenantID.Eq(tid)).Limit(0).All(ctx)
		if err != nil || len(lim0) != 0 {
			t.Fatalf("Limit(0).All = (%v, %v), want ([], nil)", lim0, err)
		}

		// 5. Limit(5).One(ctx) when 3 rows exist returns 1 row without error (F01).
		firstName, err := env.Client.SelectCol(Users.Name).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).Limit(5).One(ctx)
		if err != nil || firstName != "ok" {
			t.Fatalf("Limit(5).One = (%q, %v), want ('ok', nil)", firstName, err)
		}

		// 6. Conditional branch inside mapper -> ErrInconsistentRowRead.
		_, inconsErr := env.Client.Select(func(r *deform.Row) string {
			a := r.Get(Users.Name)
			if a == "flip" {
				return r.Get(Users.Email)
			}
			return a
		}).From(Users).Where(Users.TenantID.Eq(tid)).OrderBy(Users.ID.Asc()).All(ctx)
		if !errors.Is(inconsErr, deform.ErrInconsistentRowRead) {
			t.Fatalf("inconsistent row mapper err = %v, want ErrInconsistentRowRead", inconsErr)
		}
	})
}
