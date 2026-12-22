package e2e

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/pg"
)

var pgTreeNodes = deform.NewTable(struct {
	deform.Meta `table:"pg_tree_nodes" schema:"deform_pg_ext"`
	ID          deform.Col[int64]     `db:"id,pk"`
	ParentID    deform.NullCol[int64] `db:"parent_id"`
	Name        deform.Col[string]    `db:"name"`
}{})

var pgEdges = deform.NewTable(struct {
	deform.Meta `table:"pg_edges" schema:"deform_pg_ext"`
	Src         deform.Col[int64] `db:"src"`
	Dst         deform.Col[int64] `db:"dst"`
}{})

var pgParentTbl = deform.NewTable(struct {
	deform.Meta `table:"pg_parent_tbl" schema:"deform_pg_ext"`
	ID          deform.Col[int64]     `db:"id,pk"`
	Dept        deform.Col[string]    `db:"dept"`
	Region      deform.Col[string]    `db:"region"`
	Amount      deform.NullCol[int64] `db:"amount"`
}{})

var pgChildTbl = deform.NewTable(struct {
	deform.Meta `table:"pg_child_tbl" schema:"deform_pg_ext"`
	ID          deform.Col[int64]     `db:"id,pk"`
	Dept        deform.Col[string]    `db:"dept"`
	Region      deform.Col[string]    `db:"region"`
	Amount      deform.NullCol[int64] `db:"amount"`
}{})

var pgDeptInfo = deform.NewTable(struct {
	deform.Meta `table:"pg_dept_info" schema:"deform_pg_ext"`
	Dept        deform.Col[string] `db:"dept,pk"`
	Budget      deform.Col[int64]  `db:"budget"`
}{})

var pgIdentAlways = deform.NewTable(struct {
	deform.Meta `table:"pg_ident_always" schema:"deform_pg_ext"`
	ID          deform.Col[int64]  `db:"id,pk"`
	Label       deform.Col[string] `db:"label"`
}{})

var pgIdentDefault = deform.NewTable(struct {
	deform.Meta `table:"pg_ident_default" schema:"deform_pg_ext"`
	ID          deform.Col[int64]  `db:"id,pk"`
	Label       deform.Col[string] `db:"label"`
}{})

var pgDMLTarget = deform.NewTable(struct {
	deform.Meta `table:"pg_dml_target" schema:"deform_pg_ext"`
	ID          deform.Col[int64]      `db:"id,pk"`
	Code        deform.Col[string]     `db:"code"`
	Status      deform.Col[string]     `db:"status"`
	Qty         deform.Col[int64]      `db:"qty"`
	Note        deform.NullCol[string] `db:"note"`
}{})

var pgDMLStaging = deform.NewTable(struct {
	deform.Meta `table:"pg_dml_staging" schema:"deform_pg_ext"`
	ID          deform.Col[int64]      `db:"id,pk"`
	Code        deform.Col[string]     `db:"code"`
	Status      deform.Col[string]     `db:"status"`
	Qty         deform.Col[int64]      `db:"qty"`
	Note        deform.NullCol[string] `db:"note"`
}{})

func TestPG17_18_CTEsAndRecursiveSearchCycle(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_edges")
		env.CleanupDropTable(t, PGExtSchema+".pg_tree_nodes")
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_target")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_edges"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_tree_nodes"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_target"`,
			`CREATE TABLE "deform_pg_ext"."pg_tree_nodes" (
				id BIGINT PRIMARY KEY,
				parent_id BIGINT,
				name TEXT NOT NULL
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_edges" (
				src BIGINT NOT NULL,
				dst BIGINT NOT NULL
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_target" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT
			)`,
		)

		// Seed tree: 1 (root) -> 2, 3; 2 -> 4.
		env.ExecDDL(t,
			`INSERT INTO "deform_pg_ext"."pg_tree_nodes" (id, parent_id, name) VALUES
				(1, NULL, 'root'),
				(2, 1, 'a'),
				(3, 1, 'b'),
				(4, 2, 'a1')`,
			`INSERT INTO "deform_pg_ext"."pg_edges" (src, dst) VALUES (1, 2), (2, 3), (3, 1)`,
		)

		// 1. Materialized & NotMaterialized CTEs.
		cteMat := deform.NewCTE("mat_nodes")
		mID := cteMat.Col(pgTreeNodes.ID)
		mName := cteMat.Col(pgTreeNodes.Name)
		matSub := cteMat.From(pgTreeNodes).Where(pgTreeNodes.ID.Lte(2)).Materialized()

		cteNotMat := deform.NewCTE("nomat_nodes")
		nmID := cteNotMat.Col(pgTreeNodes.ID)
		notMatSub := cteNotMat.From(pgTreeNodes).Where(pgTreeNodes.ID.Gte(3)).NotMaterialized()

		matIDs, err := env.Client.With(matSub, notMatSub).
			SelectCol(mID).
			From(matSub).
			Where(mName.Neq("none"), pg.NotInSub(mID, deform.SelectCol(nmID).From(notMatSub))).
			OrderBy(mID.Asc()).
			All(ctx)
		if err != nil || !reflect.DeepEqual(matIDs, []int64{1, 2}) {
			t.Fatalf("Materialized/NotMaterialized CTEs = (%v, %v), want [1 2]", matIDs, err)
		}

		// 2. Recursive CTE: Materialized, SearchBreadthFirst, SearchDepthFirst.
		recBF := deform.NewRecursiveCTE("bf_tree")
		bfID := recBF.AnchorCol(pgTreeNodes.ID)
		bfName := recBF.AnchorCol(pgTreeNodes.Name)
		bfBase := recBF.AnchorFrom(pgTreeNodes).Where(pgTreeNodes.ParentID.IsNull()).
			UnionAll(func(s *deform.RecursiveStep) *deform.SubQuery {
				s.Next(bfID, pgTreeNodes.ID)
				s.Next(bfName, pgTreeNodes.Name)
				return s.From(pgTreeNodes).Join(recBF, pgTreeNodes.ParentID.EqCol(bfID))
			})
		bfFull := bfBase.Materialized().SearchBreadthFirst(bfID).Set("seq_col")
		bfSeq := deform.BindCol[any]("bf_tree", "seq_col")

		bfOrder, err := env.Client.With(bfFull).
			SelectCol(bfID).
			From(bfFull).
			OrderBy(bfSeq.Asc()).
			All(ctx)
		if err != nil || !reflect.DeepEqual(bfOrder, []int64{1, 2, 3, 4}) {
			t.Fatalf("SearchBreadthFirst = (%v, %v), want [1 2 3 4]", bfOrder, err)
		}

		recDF := deform.NewRecursiveCTE("df_tree")
		dfID := recDF.AnchorCol(pgTreeNodes.ID)
		dfBase := recDF.AnchorFrom(pgTreeNodes).Where(pgTreeNodes.ParentID.IsNull()).
			UnionAll(func(s *deform.RecursiveStep) *deform.SubQuery {
				s.Next(dfID, pgTreeNodes.ID)
				return s.From(pgTreeNodes).Join(recDF, pgTreeNodes.ParentID.EqCol(dfID))
			})
		dfFull := dfBase.NotMaterialized().SearchDepthFirst(dfID).Set("seq_col")
		dfSeq := deform.BindCol[any]("df_tree", "seq_col")

		dfOrder, err := env.Client.With(dfFull).
			SelectCol(dfID).
			From(dfFull).
			OrderBy(dfSeq.Asc()).
			All(ctx)
		if err != nil || !reflect.DeepEqual(dfOrder, []int64{1, 2, 4, 3}) {
			t.Fatalf("SearchDepthFirst = (%v, %v), want [1 2 4 3]", dfOrder, err)
		}

		// 3. Recursive CTE Cycle detection on real cyclic graph 1 -> 2 -> 3 -> 1.
		recCyc := deform.NewRecursiveCTE("graph_walk")
		gNode := recCyc.AnchorCol(pgEdges.Src)
		gBase := recCyc.AnchorFrom(pgEdges).Where(pgEdges.Src.Eq(1)).
			UnionAll(func(s *deform.RecursiveStep) *deform.SubQuery {
				s.Next(gNode, pgEdges.Dst)
				return s.From(pgEdges).Join(recCyc, pgEdges.Src.EqCol(gNode))
			}).
			Cycle(gNode).Set("is_cycle", true, false).Using("path_arr")

		gIsCycle := deform.BindCol[bool]("graph_walk", "is_cycle")
		type cycRow struct {
			Node    int64
			IsCycle bool
		}
		cycRows, err := env.Client.With(gBase).
			Select(func(r *deform.Row) cycRow {
				return cycRow{Node: r.Get(gNode), IsCycle: r.Get(gIsCycle)}
			}).
			From(gBase).
			All(ctx)
		if err != nil {
			t.Fatalf("Recursive Cycle query failed: %v", err)
		}
		if len(cycRows) != 4 || cycRows[0].IsCycle || !cycRows[3].IsCycle || cycRows[3].Node != 1 {
			t.Fatalf("Recursive Cycle rows = %+v, want 4 rows ending with {Node:1 IsCycle:true}", cycRows)
		}

		// 4. Writable CTEs (NewReturningCTE) for INSERT, UPDATE, DELETE.
		insRet := env.Client.Insert(pgDMLTarget).
			Set(pgDMLTarget.ID, int64(10)).
			Set(pgDMLTarget.Code, "C10").
			Set(pgDMLTarget.Status, "new").
			Set(pgDMLTarget.Qty, int64(5)).
			Set(pgDMLTarget.Note, "first").
			Returning(func(r *deform.Row) struct{} {
				r.Get(pgDMLTarget.ID)
				r.GetNull(pgDMLTarget.Note)
				r.Get(pgDMLTarget.Qty.Add(10).As("boosted"))
				return struct{}{}
			})
		insCTE := deform.NewReturningCTE("ins_cte", insRet)
		cInsID := insCTE.Col[int64](pgDMLTarget.ID)
		cInsNote := insCTE.NullCol[string](pgDMLTarget.Note)
		cBoosted := insCTE.ColAs[int64]("boosted")
		type wcteRow struct {
			ID      int64
			Note    sql.Null[string]
			Boosted int64
		}
		gotIns, err := env.Client.With(insCTE).
			Select(func(r *deform.Row) wcteRow {
				return wcteRow{ID: r.Get(cInsID), Note: r.GetNull(cInsNote), Boosted: r.Get(cBoosted)}
			}).
			From(insCTE).
			One(ctx)
		if err != nil || gotIns.ID != 10 || !gotIns.Note.Valid || gotIns.Note.V != "first" || gotIns.Boosted != 15 {
			t.Fatalf("Writable INSERT CTE = (%+v, %v)", gotIns, err)
		}

		updRet := env.Client.Update(pgDMLTarget).
			Set(pgDMLTarget.Status, "done").
			SetNull(pgDMLTarget.Note).
			Where(pgDMLTarget.ID.Eq(10)).
			Returning(func(r *deform.Row) struct{} {
				r.Get(pgDMLTarget.ID)
				r.GetNull(pgDMLTarget.Note)
				r.Get(pgDMLTarget.Status.As("new_status"))
				return struct{}{}
			})
		updCTE := deform.NewReturningCTE("upd_cte", updRet)
		gotUpdNote, err := env.Client.With(updCTE).
			Select(func(r *deform.Row) sql.Null[string] {
				return r.GetNull(updCTE.NullColAs[string]("note"))
			}).
			From(updCTE).
			Where(updCTE.ColAs[string]("new_status").Eq("done")).
			One(ctx)
		if err != nil {
			t.Fatalf("Writable UPDATE CTE failed: %v", err)
		}
		if gotUpdNote.Valid {
			t.Fatalf("Writable UPDATE CTE note = %+v, want NULL", gotUpdNote)
		}

		delRet := env.Client.Delete(pgDMLTarget).Where(pgDMLTarget.ID.Eq(10)).ReturningCol(pgDMLTarget.ID)
		delCTE := deform.NewReturningCTE("del_cte", delRet)
		delID, err := env.Client.With(delCTE).SelectCol(delCTE.Col[int64](pgDMLTarget.ID)).From(delCTE).One(ctx)
		if err != nil || delID != 10 {
			t.Fatalf("Writable DELETE CTE = (%d, %v), want 10", delID, err)
		}
	})
}

func TestPG17_18_FromSourcesGroupingOrderFetchSetOps(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_parent_tbl")
		env.CleanupDropTable(t, PGExtSchema+".pg_child_tbl")
		env.CleanupDropTable(t, PGExtSchema+".pg_dept_info")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_child_tbl"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_parent_tbl"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dept_info"`,
			`CREATE TABLE "deform_pg_ext"."pg_parent_tbl" (
				id BIGINT PRIMARY KEY,
				dept TEXT NOT NULL,
				region TEXT NOT NULL,
				amount BIGINT
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_child_tbl" () INHERITS ("deform_pg_ext"."pg_parent_tbl")`,
			`CREATE TABLE "deform_pg_ext"."pg_dept_info" (
				dept TEXT PRIMARY KEY,
				budget BIGINT NOT NULL
			)`,
			`INSERT INTO "deform_pg_ext"."pg_parent_tbl" (id, dept, region, amount) VALUES
				(1, 'eng', 'us', 100),
				(2, 'eng', 'eu', 200),
				(3, 'ops', 'us', 200),
				(4, 'sales', 'apac', NULL)`,
			`INSERT INTO "deform_pg_ext"."pg_child_tbl" (id, dept, region, amount) VALUES
				(5, 'eng', 'us', 999)`,
			`INSERT INTO "deform_pg_ext"."pg_dept_info" (dept, budget) VALUES
				('eng', 5000),
				('hr', 2000)`,
		)

		// 1. ONLY excludes inherited child rows, whereas bare parent includes child row (id=5).
		onlyCnt, err := env.Client.SelectCol(deform.CountAll()).From(deform.Only(pgParentTbl)).One(ctx)
		if err != nil || onlyCnt != 4 {
			t.Fatalf("ONLY count = (%d, %v), want 4", onlyCnt, err)
		}
		allCnt, err := env.Client.SelectCol(deform.CountAll()).From(pgParentTbl).One(ctx)
		if err != nil || allCnt != 5 {
			t.Fatalf("inherited parent count = (%d, %v), want 5", allCnt, err)
		}

		// 2. TableSample SYSTEM & BERNOULLI with 100% + REPEATABLE (pgParentTbl includes inherited child row id=5 -> 5 rows).
		sysCnt, err := env.Client.SelectCol(deform.CountAll()).From(deform.TableSample(pgParentTbl, deform.SampleSystem, 100, 42)).One(ctx)
		if err != nil || sysCnt != 5 {
			t.Fatalf("TableSample SYSTEM(100) = (%d, %v), want 5", sysCnt, err)
		}
		bernCnt, err := env.Client.SelectCol(deform.CountAll()).From(deform.TableSample(pgParentTbl, deform.SampleBernoulli, 100, 7)).One(ctx)
		if err != nil || bernCnt != 5 {
			t.Fatalf("TableSample BERNOULLI(100) = (%d, %v), want 5", bernCnt, err)
		}

		// 3. Natural*Join & *JoinUsing.
		natJoinCnt, err := env.Client.SelectCol(deform.CountAll()).
			From(deform.Only(pgParentTbl)).
			NaturalJoin(pgDeptInfo).
			One(ctx)
		if err != nil || natJoinCnt != 2 {
			t.Fatalf("NaturalJoin count = (%d, %v), want 2", natJoinCnt, err)
		}
		natFullCnt, err := env.Client.SelectCol(deform.CountAll()).
			From(deform.Only(pgParentTbl)).
			NaturalFullJoin(pgDeptInfo).
			One(ctx)
		if err != nil || natFullCnt != 5 {
			t.Fatalf("NaturalFullJoin count = (%d, %v), want 5", natFullCnt, err)
		}
		usingCnt, err := env.Client.SelectCol(deform.CountAll()).
			From(deform.Only(pgParentTbl)).
			LeftJoinUsing(pgDeptInfo, "dept").
			One(ctx)
		if err != nil || usingCnt != 4 {
			t.Fatalf("LeftJoinUsing count = (%d, %v), want 4", usingCnt, err)
		}

		// 4. FromLateral, CrossJoinLateral, Values, GenerateSeriesTable, GenerateSubscriptsTable, RowsFrom.
		latSub := deform.NewSub("l")
		latVal := latSub.Col(pgDeptInfo.Budget)
		latQ := latSub.From(pgDeptInfo).Where(pgDeptInfo.Dept.EqCol(pgParentTbl.Dept))
		latCnt, err := env.Client.SelectCol(latVal).
			From(deform.Only(pgParentTbl)).
			CrossJoinLateral(latQ).
			All(ctx)
		if err != nil || len(latCnt) != 2 {
			t.Fatalf("CrossJoinLateral = (%v, %v), want 2", latCnt, err)
		}

		valTbl := pg.Values("v", []string{"k", "v"},
			[]ast.Node{pg.TypedVal("a", pg.TypeText), pg.TypedVal(int64(1), pg.TypeBigInt)},
			[]ast.Node{pg.TypedVal("b", pg.TypeText), pg.TypedVal(int64(2), pg.TypeBigInt)},
		)
		vKey := deform.BindCol[string]("v", "k")
		vNum := deform.BindCol[int64]("v", "v")
		gs := pg.GenerateSeriesTable("gs", "n", pg.TypedVal(int64(1), pg.TypeBigInt), pg.TypedVal(int64(3), pg.TypeBigInt), pg.TypedVal(int64(1), pg.TypeBigInt))
		gsN := deform.BindCol[int64]("gs", "n")
		gsub := pg.GenerateSubscriptsTable("gsub", "idx", pg.ArrayLiteral[string](pg.TypedVal("x", pg.TypeText), pg.TypedVal("y", pg.TypeText)), pg.TypedVal(int32(1), pg.TypeInt))
		gsubIdx := deform.BindCol[int64]("gsub", "idx")
		rf := pg.RowsFrom("rf", []string{"a", "b"},
			pg.GenerateSeries(pg.TypedVal(int64(1), pg.TypeBigInt), pg.TypedVal(int64(2), pg.TypeBigInt)),
			pg.GenerateSubscripts(pg.ArrayLiteral[string](pg.TypedVal("x", pg.TypeText), pg.TypedVal("y", pg.TypeText)), pg.TypedVal(int32(1), pg.TypeInt)),
		)
		rfA := deform.BindCol[int64]("rf", "a")

		vSum, err := env.Client.SelectCol(deform.Sum(vNum)).From(valTbl).Where(vKey.In("a", "b")).One(ctx)
		if err != nil || vSum != 3 {
			t.Fatalf("Values Sum = (%d, %v), want 3", vSum, err)
		}
		gsList, err := env.Client.SelectCol(gsN).From(gs).OrderBy(gsN.Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(gsList, []int64{1, 2, 3}) {
			t.Fatalf("GenerateSeriesTable = (%v, %v)", gsList, err)
		}
		subList, err := env.Client.SelectCol(gsubIdx).From(gsub).OrderBy(gsubIdx.Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(subList, []int64{1, 2}) {
			t.Fatalf("GenerateSubscriptsTable = (%v, %v)", subList, err)
		}
		rfList, err := env.Client.SelectCol(rfA).From(rf).OrderBy(rfA.Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(rfList, []int64{1, 2}) {
			t.Fatalf("RowsFrom = (%v, %v)", rfList, err)
		}

		// 5. GROUP BY GROUPING SETS, ROLLUP, CUBE & GROUPING().
		type grpRow struct {
			Dept   sql.Null[string]
			Region sql.Null[string]
			Mask   int64
			Cnt    int64
		}
		gsRows, err := env.Client.Select(func(r *deform.Row) grpRow {
			return grpRow{
				Dept:   r.GetNull(pgParentTbl.Dept),
				Region: r.GetNull(pgParentTbl.Region),
				Mask:   r.Get(pg.Grouping(pgParentTbl.Dept, pgParentTbl.Region)),
				Cnt:    r.Get(deform.CountAll()),
			}
		}).
			From(deform.Only(pgParentTbl)).
			GroupBy(pg.GroupingSets(
				[]ast.Node{pgParentTbl.Dept, pgParentTbl.Region},
				[]ast.Node{pgParentTbl.Dept},
				[]ast.Node{},
			)).
			All(ctx)
		if err != nil || len(gsRows) != 8 {
			t.Fatalf("GroupingSets rows = (%d, %v), want 8", len(gsRows), err)
		}
		rollupCnt, err := env.Client.SelectCol(pg.Grouping(pgParentTbl.Dept)).
			From(deform.Only(pgParentTbl)).
			GroupBy(pg.Rollup(pgParentTbl.Dept, pgParentTbl.Region)).
			All(ctx)
		if err != nil || len(rollupCnt) != 8 {
			t.Fatalf("Rollup rows = (%d, %v), want 8", len(rollupCnt), err)
		}
		cubeCnt, err := env.Client.SelectCol(pg.Grouping(pgParentTbl.Dept)).
			From(deform.Only(pgParentTbl)).
			GroupBy(pg.Cube(pgParentTbl.Dept, pgParentTbl.Region)).
			All(ctx)
		if err != nil || len(cubeCnt) != 11 {
			t.Fatalf("Cube rows = (%d, %v), want 11", len(cubeCnt), err)
		}

		// 6. ORDER BY NullsFirst/NullsLast/Using + FetchFirst / FetchFirstWithTies + One / Count / Page.
		nullsFirstIDs, err := env.Client.SelectCol(pgParentTbl.ID).
			From(deform.Only(pgParentTbl)).
			OrderBy(pgParentTbl.Amount.Asc().NullsFirst(), pgParentTbl.ID.Asc()).
			All(ctx)
		if err != nil || !reflect.DeepEqual(nullsFirstIDs, []int64{4, 1, 2, 3}) {
			t.Fatalf("NullsFirst = (%v, %v), want [4 1 2 3]", nullsFirstIDs, err)
		}

		usingOrderIDs, err := env.Client.SelectCol(pgParentTbl.ID).
			From(deform.Only(pgParentTbl)).
			OrderBy(pgParentTbl.ID.Asc().Using(">")).
			FetchFirst(2).
			All(ctx)
		if err != nil || !reflect.DeepEqual(usingOrderIDs, []int64{4, 3}) {
			t.Fatalf("OrderExpr.Using('>') + FetchFirst(2) = (%v, %v), want [4 3]", usingOrderIDs, err)
		}

		tiesQ := env.Client.SelectCol(pgParentTbl.ID).
			From(deform.Only(pgParentTbl)).
			Where(pgParentTbl.Amount.IsNotNull()).
			OrderBy(pgParentTbl.Amount.Desc(), pgParentTbl.ID.Asc())
		// Amounts: id=2 (200), id=3 (200), id=1 (100). FetchFirstWithTies(1) ordered only by Amount.Desc() returns both 200s!
		tiesIDs, err := env.Client.SelectCol(pgParentTbl.ID).
			From(deform.Only(pgParentTbl)).
			Where(pgParentTbl.Amount.IsNotNull()).
			OrderBy(pgParentTbl.Amount.Desc()).
			FetchFirstWithTies(1).
			All(ctx)
		if err != nil || len(tiesIDs) != 2 {
			t.Fatalf("FetchFirstWithTies(1) = (%v, %v), want 2 tied rows", tiesIDs, err)
		}
		firstOne, err := tiesQ.FetchFirst(2).One(ctx)
		if err != nil || firstOne != 2 {
			t.Fatalf("FetchFirst(2).One = (%d, %v), want 2", firstOne, err)
		}
		tiesCnt, err := tiesQ.FetchFirst(2).Count(ctx)
		if err != nil || tiesCnt != 3 {
			t.Fatalf("Count on FetchFirst query = (%d, %v), want 3", tiesCnt, err)
		}
		page, err := tiesQ.Page(ctx, 1, 2)
		if err != nil || page.Total != 3 || len(page.Items) != 2 {
			t.Fatalf("Page = (%+v, %v)", page, err)
		}

		// 7. Set operations: IntersectAll, ExceptAll, UnionDistinct, IntersectDistinct, ExceptDistinct + compound OrderBy with pg.*.
		s1 := env.Client.SelectCol(pg.Lower(pgParentTbl.Dept).As("d")).From(deform.Only(pgParentTbl)) // eng, eng, ops, sales
		s2 := env.Client.SelectCol(pg.Lower(pgParentTbl.Dept).As("d")).From(pgParentTbl)              // eng, eng, eng, ops, sales
		interAll, err := s2.IntersectAll(s1).OrderBy(pg.Lower(pgParentTbl.Dept).Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(interAll, []string{"eng", "eng", "ops", "sales"}) {
			t.Fatalf("IntersectAll = (%v, %v)", interAll, err)
		}
		excAll, err := s2.ExceptAll(s1).All(ctx)
		if err != nil || !reflect.DeepEqual(excAll, []string{"eng"}) {
			t.Fatalf("ExceptAll = (%v, %v), want [eng]", excAll, err)
		}
		uDist, err := s1.UnionDistinct(s2).OrderBy(pg.Lower(pgParentTbl.Dept).Desc()).All(ctx)
		if err != nil || !reflect.DeepEqual(uDist, []string{"sales", "ops", "eng"}) {
			t.Fatalf("UnionDistinct = (%v, %v)", uDist, err)
		}
		iDist, err := s1.IntersectDistinct(s2).OrderBy(pg.Lower(pgParentTbl.Dept).Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(iDist, []string{"eng", "ops", "sales"}) {
			t.Fatalf("IntersectDistinct = (%v, %v)", iDist, err)
		}
		eDist, err := s2.ExceptDistinct(env.Client.SelectCol(pg.Lower(pgDeptInfo.Dept).As("d")).From(pgDeptInfo)).
			OrderBy(pg.Lower(pgParentTbl.Dept).Asc()).All(ctx)
		if err != nil || !reflect.DeepEqual(eDist, []string{"ops", "sales"}) {
			t.Fatalf("ExceptDistinct = (%v, %v), want [ops sales]", eDist, err)
		}
	})
}

func TestPG17_18_RowLockingConcurrent(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_target")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_target"`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_target" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT
			)`,
			`INSERT INTO "deform_pg_ext"."pg_dml_target" (id, code, status, qty) VALUES
				(1, 'A', 'open', 10),
				(2, 'B', 'open', 20)`,
		)

		// Exercise all non-contended lock variants first.
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).ForNoKeyUpdate().All(txCtx); err != nil {
				return err
			}
			if _, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).ForKeyShare().All(txCtx); err != nil {
				return err
			}
			if _, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).ForShareSkipLocked().All(txCtx); err != nil {
				return err
			}
			if _, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).ForNoKeyUpdateNoWait().All(txCtx); err != nil {
				return err
			}
			if _, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).ForKeyShareSkipLocked().All(txCtx); err != nil {
				return err
			}
			_, err := env.Client.SelectCol(pgDMLTarget.ID).From(pgDMLTarget).OrderBy(pgDMLTarget.ID.Asc()).
				ForLock(deform.LockNoKeyUpdate, deform.Of(pgDMLTarget), deform.SkipLocked()).All(txCtx)
			return err
		}); err != nil {
			t.Fatalf("row lock modes failed: %v", err)
		}

		// Real concurrent 2-transaction lock contention check:
		// Tx1 locks row 1 with FOR UPDATE; Tx2 runs SKIP LOCKED (gets row 2) and NOWAIT (fails with 55P03).
		tx1, tx1Ctx, err := env.Client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx tx1: %v", err)
		}
		defer func() { _ = tx1.Rollback(context.Background()) }()

		c1 := env.NewClient()
		_ = c1
		// Execute FOR UPDATE inside tx1 directly via tx1Ctx? Wait: BeginTx returns tx1 TxSession; use deform.NewClient(tx1, env.Dialect).
		tx1Client := deform.NewClient(tx1, env.Dialect)
		locked1, err := tx1Client.SelectCol(pgDMLTarget.ID).
			From(pgDMLTarget).
			Where(pgDMLTarget.ID.Eq(1)).
			ForLock(deform.LockUpdate, deform.Of(pgDMLTarget)).
			One(tx1Ctx)
		if err != nil || locked1 != 1 {
			t.Fatalf("tx1 FOR UPDATE row 1 = (%d, %v)", locked1, err)
		}

		tx2, tx2Ctx, err := env.Client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx tx2: %v", err)
		}
		defer func() { _ = tx2.Rollback(context.Background()) }()
		tx2Client := deform.NewClient(tx2, env.Dialect)

		skippedIDs, err := tx2Client.SelectCol(pgDMLTarget.ID).
			From(pgDMLTarget).
			OrderBy(pgDMLTarget.ID.Asc()).
			ForLock(deform.LockUpdate, deform.Of(pgDMLTarget), deform.SkipLocked()).
			All(tx2Ctx)
		if err != nil || !reflect.DeepEqual(skippedIDs, []int64{2}) {
			t.Fatalf("tx2 SKIP LOCKED = (%v, %v), want [2]", skippedIDs, err)
		}

		_, err = tx2Client.SelectCol(pgDMLTarget.ID).
			From(pgDMLTarget).
			Where(pgDMLTarget.ID.Eq(1)).
			ForLock(deform.LockUpdate, deform.Of(pgDMLTarget), deform.NoWait()).
			One(tx2Ctx)
		if err == nil || (!strings.Contains(err.Error(), "55P03") && !strings.Contains(strings.ToLower(err.Error()), "could not obtain lock")) {
			t.Fatalf("tx2 NOWAIT expected lock_not_available (55P03), got: %v", err)
		}
	})
}

func TestPG17_18_DMLInsertUpdateDeleteMergeReturning(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_ident_always")
		env.CleanupDropTable(t, PGExtSchema+".pg_ident_default")
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_staging")
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_target")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_ident_always"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_ident_default"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_staging"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_target"`,
			`CREATE TABLE "deform_pg_ext"."pg_ident_always" (
				id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
				label TEXT NOT NULL DEFAULT 'def'
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_ident_default" (
				id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
				label TEXT NOT NULL DEFAULT 'def'
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_target" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT,
				CONSTRAINT uq_pg_dml_code UNIQUE (code)
			)`,
			`CREATE UNIQUE INDEX uq_pg_dml_active_note ON "deform_pg_ext"."pg_dml_target" (note) WHERE status = 'active'`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_staging" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT
			)`,
		)

		// 1. DefaultValues, OverridingSystemValue, OverridingUserValue.
		defID, err := env.Client.Insert(pgIdentAlways).DefaultValues().ReturningCol(pgIdentAlways.ID).One(ctx)
		if err != nil || defID != 1 {
			t.Fatalf("DefaultValues = (%d, %v), want 1", defID, err)
		}
		ovrSysID, err := env.Client.Insert(pgIdentAlways).
			OverridingSystemValue().
			Set(pgIdentAlways.ID, int64(500)).
			Set(pgIdentAlways.Label, "forced").
			ReturningCol(pgIdentAlways.ID).
			One(ctx)
		if err != nil || ovrSysID != 500 {
			t.Fatalf("OverridingSystemValue = (%d, %v), want 500", ovrSysID, err)
		}
		ovrUsrID, err := env.Client.Insert(pgIdentDefault).
			OverridingUserValue().
			Set(pgIdentDefault.ID, int64(999)).
			Set(pgIdentDefault.Label, "auto-gen").
			ReturningCol(pgIdentDefault.ID).
			One(ctx)
		if err != nil || ovrUsrID != 1 {
			t.Fatalf("OverridingUserValue = (%d, %v), want 1", ovrUsrID, err)
		}

		// 2. OnConflictConstraint + IndexWhere partial unique index.
		if _, err := env.Client.Insert(pgDMLTarget).
			Set(pgDMLTarget.ID, int64(1)).
			Set(pgDMLTarget.Code, "A").
			Set(pgDMLTarget.Status, "active").
			Set(pgDMLTarget.Qty, int64(10)).
			Set(pgDMLTarget.Note, "n1").
			Exec(ctx); err != nil {
			t.Fatalf("seed target failed: %v", err)
		}
		qtyUpserted, err := env.Client.Insert(pgDMLTarget).
			Set(pgDMLTarget.ID, int64(99)).
			Set(pgDMLTarget.Code, "A").
			Set(pgDMLTarget.Status, "active").
			Set(pgDMLTarget.Qty, int64(25)).
			Set(pgDMLTarget.Note, "n1").
			OnConflictConstraint("uq_pg_dml_code").DoUpdate().
			SetExcluded(pgDMLTarget.Qty).
			ReturningCol(pgDMLTarget.Qty).
			One(ctx)
		if err != nil || qtyUpserted != 25 {
			t.Fatalf("OnConflictConstraint = (%d, %v), want 25", qtyUpserted, err)
		}
		// Partial index conflict on (note) WHERE status = 'active'
		resPartial, err := env.Client.Insert(pgDMLTarget).
			Set(pgDMLTarget.ID, int64(2)).
			Set(pgDMLTarget.Code, "B").
			Set(pgDMLTarget.Status, "active").
			Set(pgDMLTarget.Qty, int64(5)).
			Set(pgDMLTarget.Note, "n1").
			OnConflict(pgDMLTarget.Note).IndexWhere(pgDMLTarget.Status.Eq("active")).DoNothing().
			Exec(ctx)
		if err != nil {
			t.Fatalf("IndexWhere DoNothing failed: %v", err)
		}
		if n, _ := resPartial.RowsAffected(); n != 0 {
			t.Fatalf("IndexWhere DoNothing RowsAffected = %d, want 0", n)
		}

		// 3. Seed row 2 & staging for Update(Only), Delete(Only), and MERGE ... RETURNING + pg.MergeAction().
		env.ExecDDL(t,
			`INSERT INTO "deform_pg_ext"."pg_dml_target" (id, code, status, qty, note) VALUES
				(2, 'B', 'paused', 20, 'n2'),
				(3, 'C', 'retired', 0, 'n3')`,
			`INSERT INTO "deform_pg_ext"."pg_dml_staging" (id, code, status, qty, note) VALUES
				(1, 'A', 'active', 30, 'n1-upd'),
				(4, 'D', 'active', 40, 'n4')`,
		)

		// Update(Only) ... From
		updQty, err := env.Client.Update(deform.Only(pgDMLTarget)).
			SetExpr(pgDMLTarget.Note, pgDMLStaging.Note).
			From(pgDMLStaging).
			Where(pgDMLTarget.ID.EqCol(pgDMLStaging.ID), pgDMLTarget.ID.Eq(1)).
			ReturningCol(pgDMLTarget.Qty).
			One(ctx)
		if err != nil || updQty != 25 {
			t.Fatalf("Update(Only).From = (%d, %v), want 25", updQty, err)
		}

		// PG17+ MERGE ... RETURNING + pg.MergeAction()
		type mergeOut struct {
			Action string
			ID     int64
			Qty    int64
		}
		mergeRet := env.Client.Merge(deform.Only(pgDMLTarget)).
			Using(pgDMLStaging, pgDMLTarget.ID.EqCol(pgDMLStaging.ID)).
			WhenMatchedAnd(pgDMLStaging.Qty.Gt(0)).Update().
			SetExpr(pgDMLTarget.Qty, pgDMLStaging.Qty).
			SetExpr(pgDMLTarget.Note, pgDMLStaging.Note).
			Done().
			WhenNotMatchedAnd(pgDMLStaging.Qty.Gt(0)).Insert().
			SetExpr(pgDMLTarget.ID, pgDMLStaging.ID).
			SetExpr(pgDMLTarget.Code, pgDMLStaging.Code).
			SetExpr(pgDMLTarget.Status, pgDMLStaging.Status).
			SetExpr(pgDMLTarget.Qty, pgDMLStaging.Qty).
			SetExpr(pgDMLTarget.Note, pgDMLStaging.Note).
			Done().
			WhenNotMatchedBySourceAnd(pgDMLTarget.Qty.Eq(0)).Delete().
			WhenNotMatchedBySource().DoNothing().
			Returning(func(r *deform.Row) mergeOut {
				return mergeOut{
					Action: r.Get(pg.MergeAction()),
					ID:     r.Get(pgDMLTarget.ID),
					Qty:    r.Get(pgDMLTarget.Qty),
				}
			})

		mRows, err := mergeRet.All(ctx)
		if err != nil {
			t.Fatalf("MERGE RETURNING + MergeAction failed: %v", err)
		}
		if len(mRows) != 3 {
			t.Fatalf("MERGE RETURNING len = %d, want 3 (%+v)", len(mRows), mRows)
		}
		actions := map[int64]string{}
		for _, mr := range mRows {
			actions[mr.ID] = mr.Action
		}
		if actions[1] != "UPDATE" || actions[4] != "INSERT" || actions[3] != "DELETE" {
			t.Fatalf("MERGE actions = %v, want {1:UPDATE, 3:DELETE, 4:INSERT}", actions)
		}

		// Delete(Only) ... Using
		delID, err := env.Client.Delete(deform.Only(pgDMLTarget)).
			Using(pgDMLStaging).
			Where(pgDMLTarget.ID.EqCol(pgDMLStaging.ID), pgDMLTarget.ID.Eq(4)).
			ReturningCol(pgDMLTarget.ID).
			One(ctx)
		if err != nil || delID != 4 {
			t.Fatalf("Delete(Only).Using = (%d, %v), want 4", delID, err)
		}

		// Compiled Merge Exec & Returning + Tx rollback.
		compMerge := deform.MustCompileExec(func(p *deform.Params[int64]) deform.ExecQuery {
			return env.Client.Merge(pgDMLTarget).
				Using(pgDMLStaging, pgDMLTarget.ID.EqCol(pgDMLStaging.ID)).
				WhenMatched().Update().SetExpr(pgDMLTarget.Qty, p.Value()).Done()
		})
		prepMerge, err := compMerge.Prepare(ctx)
		if err != nil {
			t.Fatalf("CompileExec(Merge) Prepare: %v", err)
		}
		defer prepMerge.Close()

		_ = env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			if _, err := prepMerge.Exec(txCtx, 777); err != nil {
				return err
			}
			return errors.New("rollback merge")
		})
		afterRBQty, err := env.Client.SelectCol(pgDMLTarget.Qty).From(pgDMLTarget).Where(pgDMLTarget.ID.Eq(1)).One(ctx)
		if err != nil || afterRBQty != 30 {
			t.Fatalf("post-rollback MERGE qty = (%d, %v), want 30", afterRBQty, err)
		}
	})
}

func TestPG18_ReturningWithOldNew(t *testing.T) {
	forEachPG18Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_staging")
		env.CleanupDropTable(t, PGExtSchema+".pg_dml_target")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_staging"`,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_dml_target"`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_target" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT
			)`,
			`CREATE TABLE "deform_pg_ext"."pg_dml_staging" (
				id BIGINT PRIMARY KEY,
				code TEXT NOT NULL,
				status TEXT NOT NULL,
				qty BIGINT NOT NULL,
				note TEXT
			)`,
		)

		type oldNewQty struct {
			OldQty sql.Null[int64]
			NewQty sql.Null[int64]
		}

		// 1. INSERT RETURNING WITH (OLD AS o, NEW AS n): old is NULL, new is 10.
		insDelta, err := env.Client.Insert(pgDMLTarget).
			Set(pgDMLTarget.ID, int64(1)).
			Set(pgDMLTarget.Code, "A").
			Set(pgDMLTarget.Status, "active").
			Set(pgDMLTarget.Qty, int64(10)).
			ReturningWith(func(r *deform.Row) oldNewQty {
				return oldNewQty{
					OldQty: r.GetNull(pg.OldAlias("o", pgDMLTarget.Qty)),
					NewQty: r.GetNull(pg.NewAlias("n", pgDMLTarget.Qty)),
				}
			}, "o", "n").
			One(ctx)
		if err != nil {
			t.Fatalf("PG18 INSERT ReturningWith failed: %v", err)
		}
		if insDelta.OldQty.Valid || !insDelta.NewQty.Valid || insDelta.NewQty.V != 10 {
			t.Fatalf("PG18 INSERT Old/New = %+v, want Old=NULL New=10", insDelta)
		}

		// 2. UPDATE RETURNING WITH default aliases (empty -> pg.Old/pg.New): old=10, new=25.
		updDelta, err := env.Client.Update(pgDMLTarget).
			Set(pgDMLTarget.Qty, int64(25)).
			Where(pgDMLTarget.ID.Eq(1)).
			ReturningWith(func(r *deform.Row) oldNewQty {
				return oldNewQty{
					OldQty: r.GetNull(pg.Old(pgDMLTarget.Qty)),
					NewQty: r.GetNull(pg.New(pgDMLTarget.Qty)),
				}
			}, "", "").
			One(ctx)
		if err != nil {
			t.Fatalf("PG18 UPDATE ReturningWith failed: %v", err)
		}
		if !updDelta.OldQty.Valid || updDelta.OldQty.V != 10 || !updDelta.NewQty.Valid || updDelta.NewQty.V != 25 {
			t.Fatalf("PG18 UPDATE Old/New = %+v, want Old=10 New=25", updDelta)
		}

		// 3. MERGE RETURNING WITH (OLD AS o, NEW AS n) + pg.MergeAction().
		env.ExecDDL(t, `INSERT INTO "deform_pg_ext"."pg_dml_staging" VALUES (1, 'A', 'active', 50, NULL), (2, 'B', 'active', 15, NULL)`)
		type mergeDelta struct {
			Action string
			OldQty sql.Null[int64]
			NewQty sql.Null[int64]
		}
		mDeltas, err := env.Client.Merge(pgDMLTarget).
			Using(pgDMLStaging, pgDMLTarget.ID.EqCol(pgDMLStaging.ID)).
			WhenMatched().Update().SetExpr(pgDMLTarget.Qty, pgDMLStaging.Qty).Done().
			WhenNotMatched().Insert().
			SetExpr(pgDMLTarget.ID, pgDMLStaging.ID).
			SetExpr(pgDMLTarget.Code, pgDMLStaging.Code).
			SetExpr(pgDMLTarget.Status, pgDMLStaging.Status).
			SetExpr(pgDMLTarget.Qty, pgDMLStaging.Qty).
			Done().
			ReturningWith(func(r *deform.Row) mergeDelta {
				return mergeDelta{
					Action: r.Get(pg.MergeAction()),
					OldQty: r.GetNull(pg.OldAlias("o", pgDMLTarget.Qty)),
					NewQty: r.GetNull(pg.NewAlias("n", pgDMLTarget.Qty)),
				}
			}, "o", "n").
			All(ctx)
		if err != nil || len(mDeltas) != 2 {
			t.Fatalf("PG18 MERGE ReturningWith = (%+v, %v)", mDeltas, err)
		}

		// 4. DELETE RETURNING WITH (OLD AS o, NEW AS n) via CompileReturning: old=15, new=NULL.
		compDel := deform.MustCompileReturning(func(p *deform.Params[int64]) *deform.ReturningQuery[oldNewQty] {
			return env.Client.Delete(pgDMLTarget).
				Where(pgDMLTarget.ID.EqExpr(p.Value())).
				ReturningWith(func(r *deform.Row) oldNewQty {
					return oldNewQty{
						OldQty: r.GetNull(pg.OldAlias("o", pgDMLTarget.Qty)),
						NewQty: r.GetNull(pg.NewAlias("n", pgDMLTarget.Qty)),
					}
				}, "o", "n")
		})
		prepDel, err := compDel.Prepare(ctx)
		if err != nil {
			t.Fatalf("PG18 CompileReturning(Delete ReturningWith) Prepare: %v", err)
		}
		defer prepDel.Close()
		delDelta, err := prepDel.One(ctx, 2)
		if err != nil {
			t.Fatalf("PG18 DELETE ReturningWith One failed: %v", err)
		}
		if !delDelta.OldQty.Valid || delDelta.OldQty.V != 15 || delDelta.NewQty.Valid {
			t.Fatalf("PG18 DELETE Old/New = %+v, want Old=15 New=NULL", delDelta)
		}
	})
}

func TestPG17_18_TruncateAndExplain(t *testing.T) {
	forEachPG1718Target(t, func(t *testing.T, env *PGTargetEnv) {
		ctx := t.Context()
		env.CleanupDropTable(t, PGExtSchema+".pg_ident_always")
		env.ExecDDL(t,
			`DROP TABLE IF EXISTS "deform_pg_ext"."pg_ident_always"`,
			`CREATE TABLE "deform_pg_ext"."pg_ident_always" (
				id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
				label TEXT NOT NULL DEFAULT 'def'
			)`,
		)

		// Insert 2 rows -> id 1, 2
		if _, err := env.Client.Insert(pgIdentAlways).DefaultValues().Exec(ctx); err != nil {
			t.Fatalf("insert 1: %v", err)
		}
		if _, err := env.Client.Insert(pgIdentAlways).DefaultValues().Exec(ctx); err != nil {
			t.Fatalf("insert 2: %v", err)
		}

		// 1. TRUNCATE RESTART IDENTITY resets identity back to 1.
		schemaClient := env.NewSchemaClient()
		tNoSchema := deform.NewTable(struct {
			deform.Meta `table:"pg_ident_always"`
			ID          deform.Col[int64] `db:"id,pk"`
		}{})
		if _, err := pg.Truncate(schemaClient, pg.TruncateOptions{}, tNoSchema).RestartIdentity().Cascade().Exec(ctx); err != nil {
			t.Fatalf("pg.Truncate RestartIdentity failed: %v", err)
		}
		nextID, err := env.Client.Insert(pgIdentAlways).DefaultValues().ReturningCol(pgIdentAlways.ID).One(ctx)
		if err != nil || nextID != 1 {
			t.Fatalf("post-RestartIdentity ID = (%d, %v), want 1", nextID, err)
		}

		// 2. TRUNCATE CONTINUE IDENTITY inside WithinTx via ExecWith keeps sequence at 2.
		if err := env.Client.WithinTx(ctx, func(txCtx context.Context) error {
			sess := deform.NewClient(nil, env.Dialect)
			_ = sess
			// Execute using ExecWith against an explicit BeginTx session or query raw? Wait: WithinTx injects Tx into txCtx;
			// let's test ExecWith against BeginTx session directly!
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		tx, txCtx, err := env.Client.BeginTx(ctx)
		if err != nil {
			t.Fatalf("BeginTx: %v", err)
		}
		if _, err := pg.Truncate(schemaClient, pg.TruncateOptions{}, tNoSchema).ContinueIdentity().Restrict().ExecWith(txCtx, tx); err != nil {
			_ = tx.Rollback(context.Background())
			t.Fatalf("pg.Truncate ExecWith failed: %v", err)
		}
		if err := tx.Commit(txCtx); err != nil {
			t.Fatalf("tx commit: %v", err)
		}
		nextID2, err := env.Client.Insert(pgIdentAlways).DefaultValues().ReturningCol(pgIdentAlways.ID).One(ctx)
		if err != nil || nextID2 != 2 {
			t.Fatalf("post-ContinueIdentity ID = (%d, %v), want 2", nextID2, err)
		}

		// 3. EXPLAIN (ANALYZE, BUFFERS, MEMORY, SERIALIZE TEXT, FORMAT JSON) executed on real PG17 & PG18.
		selQ := env.Client.SelectCol(pgIdentAlways.ID).From(pgIdentAlways).Where(pgIdentAlways.ID.Eq(2))
		expSQL, expArgs, err := pg.Explain(selQ,
			pg.ExplainAnalyze(),
			pg.ExplainBuffers(),
			pg.ExplainMemory(),
			pg.ExplainSerialize("TEXT"),
			pg.ExplainFormat(pg.ExplainFormatJSON),
		).ToSQL()
		if err != nil {
			t.Fatalf("Explain ToSQL failed: %v", err)
		}
		var planJSON string
		env.QueryRowRaw(t, expSQL, expArgs, &planJSON)
		if !strings.Contains(planJSON, `"Plan"`) || !strings.Contains(planJSON, `"Execution Time"`) {
			t.Fatalf("Explain JSON output unexpected: %s", planJSON)
		}

		// EXPLAIN (COSTS false, SUMMARY true, VERBOSE, FORMAT TEXT)
		expSQL2, expArgs2, err := pg.Explain(selQ,
			pg.ExplainAnalyzeBool(false),
			pg.ExplainCosts(false),
			pg.ExplainSummary(true),
			pg.ExplainVerbose(),
			pg.ExplainFormat(pg.ExplainFormatText),
		).ToSQL()
		if err != nil {
			t.Fatalf("Explain2 ToSQL failed: %v", err)
		}
		var planLine string
		env.QueryRowRaw(t, expSQL2, expArgs2, &planLine)
		if planLine == "" {
			t.Fatal("expected non-empty EXPLAIN TEXT line")
		}
	})
}
