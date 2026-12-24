// Package rowprobe reads one row type, which no other package uses, in every way the library has: the nine terminals
// of a query, RETURNING of the four statements that write, a raw statement, the functions of the client, several
// result sets, compiled and prepared queries, a JSON array, and one side of an outer join. The fourth guard test lists
// what the compiler built for that type.
package rowprobe

import (
	"context"

	"github.com/ecospec/go-deform"
)

// R is a row type no other package uses.
type R struct{ id, owner int64 }

type items struct {
	deform.Meta `table:"items"`
	ID          deform.Col[int64] `db:"id,pk"`
	Owner       deform.Col[int64] `db:"owner"`
}

// Items is the table.
var Items = deform.NewTable(items{})

func toR(r *deform.Row) R { return R{r.Get(Items.ID), r.Get(Items.Owner)} }

// Query runs the nine terminals of SelectQuery.
func Query(ctx context.Context, db *deform.Client) {
	q := db.Select(toR).From(Items).Where(Items.Owner.Eq(1)).OrderBy(Items.ID.Asc()).Limit(20)
	_, _, _ = q.ToSQL()
	_, _, _ = q.ToCountSQL()
	_, _ = q.All(ctx)
	_, _ = q.One(ctx)
	_, _, _ = q.OneOrNil(ctx)
	_, _ = q.Count(ctx)
	_, _ = q.Exists(ctx)
	_, _ = q.Page(ctx, 1, 20)
	for range q.Iter(ctx) {
	}
	_, _ = q.Union(q).All(ctx)
}

// Write runs RETURNING of every statement that writes, and the five terminals of RowStmt.
func Write(ctx context.Context, db *deform.Client) {
	mine := Items.ID.Eq(1)
	_, _ = db.Insert(Items).Set(Items.Owner, 1).Returning(toR).One(ctx)
	_, _ = db.Update(Items).Set(Items.Owner, 1).Where(mine).Returning(toR).All(ctx)
	_, _, _ = db.Delete(Items).Where(mine).Returning(toR).OneOrNil(ctx)
	q := db.Merge(Items).Using(Items, mine).Returning(toR)
	_, _, _ = q.ToSQL()
	for range q.Iter(ctx) {
	}
}

// Client hands a statement to the client, reads raw SQL and several result sets.
func Client(ctx context.Context, db *deform.Client) {
	q := db.Raw(toR, "SELECT id, owner FROM items")
	_, _ = db.All(ctx, q)
	_, _ = db.One(ctx, q)
	_, _, _ = db.OneOrNil(ctx, q)
	for range db.Iter(ctx, q) {
	}
	var rs []R
	_ = db.AllSets(ctx, q, deform.Into(&rs, toR))
}

// Compiled renders once.
var Compiled = deform.MustCompileSelect(func(p *deform.Params[int64]) *deform.SelectQuery[R] {
	return deform.Select(toR).From(Items).Where(Items.Owner.EqExpr(p.Value()))
})

// CompiledWrite renders a statement with RETURNING once.
var CompiledWrite = deform.MustCompileReturning(func(p *deform.Params[int64]) *deform.RowStmt[R] {
	return deform.Delete(Items).Where(Items.ID.EqExpr(p.Value())).Returning(toR)
})

// Run runs the terminals of a compiled and of a prepared query.
func Run(ctx context.Context) {
	_, _, _ = Compiled.ToSQL(1)
	_, _ = Compiled.All(ctx, 1)
	_, _ = Compiled.One(ctx, 1)
	_, _, _ = Compiled.OneOrNil(ctx, 1)
	for range Compiled.Iter(ctx, 1) {
	}
	p, _ := CompiledWrite.Prepare(ctx)
	_, _, _ = p.ToSQL(1)
	_, _ = p.All(ctx, 1)
	_, _ = p.One(ctx, 1)
	_, _, _ = p.OneOrNil(ctx, 1)
	for range p.Iter(ctx, 1) {
	}
}

// Nested reads R as an element of a JSON array and as one side of an outer join.
func Nested(ctx context.Context, db *deform.Client) {
	list := deform.JSONRows(deform.Select(toR).From(Items))
	_, _ = db.Select(func(r *deform.Row) int {
		if r.Nullable(Items.ID, toR) == nil {
			return 0
		}
		return len(r.Get(list))
	}).From(Items).All(ctx)
}
