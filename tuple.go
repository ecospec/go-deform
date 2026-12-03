package deform

import (
	"context"

	"github.com/go-deform/deform/internal/ast"
)

type Tuple2[A, B any] struct {
	V1 A
	V2 B
}
type Tuple3[A, B, C any] struct {
	V1 A
	V2 B
	V3 C
}
type Tuple4[A, B, C, D any] struct {
	V1 A
	V2 B
	V3 C
	V4 D
}
type Tuple5[A, B, C, D, E any] struct {
	V1 A
	V2 B
	V3 C
	V4 D
	V5 E
}

func (t Tuple2[A, B]) Unpack() (A, B)                   { return t.V1, t.V2 }
func (t Tuple3[A, B, C]) Unpack() (A, B, C)             { return t.V1, t.V2, t.V3 }
func (t Tuple4[A, B, C, D]) Unpack() (A, B, C, D)       { return t.V1, t.V2, t.V3, t.V4 }
func (t Tuple5[A, B, C, D, E]) Unpack() (A, B, C, D, E) { return t.V1, t.V2, t.V3, t.V4, t.V5 }

// Tuple query wrappers preserve OneValues through every builder call.
type Tuple2Query[A, B any] struct{ *SelectQuery[Tuple2[A, B]] }
type Tuple3Query[A, B, C any] struct{ *SelectQuery[Tuple3[A, B, C]] }
type Tuple4Query[A, B, C, D any] struct {
	*SelectQuery[Tuple4[A, B, C, D]]
}
type Tuple5Query[A, B, C, D, E any] struct {
	*SelectQuery[Tuple5[A, B, C, D, E]]
}

func (c *Client) Select2[A, B any](a Expr[A], b Expr[B]) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{c.Select(func(r *Row) Tuple2[A, B] { return Tuple2[A, B]{r.Get(a), r.Get(b)} })}
}
func (c *Client) Select3[A, B, C any](a Expr[A], b Expr[B], d Expr[C]) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{c.Select(func(r *Row) Tuple3[A, B, C] { return Tuple3[A, B, C]{r.Get(a), r.Get(b), r.Get(d)} })}
}
func (c *Client) Select4[A, B, C, D any](a Expr[A], b Expr[B], d Expr[C], e Expr[D]) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{c.Select(func(r *Row) Tuple4[A, B, C, D] { return Tuple4[A, B, C, D]{r.Get(a), r.Get(b), r.Get(d), r.Get(e)} })}
}
func (c *Client) Select5[A, B, C, D, E any](a Expr[A], b Expr[B], d Expr[C], e Expr[D], f Expr[E]) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{c.Select(func(r *Row) Tuple5[A, B, C, D, E] {
		return Tuple5[A, B, C, D, E]{r.Get(a), r.Get(b), r.Get(d), r.Get(e), r.Get(f)}
	})}
}

func (q *Tuple2Query[A, B]) OneValues(ctx context.Context) (A, B, error) {
	t, err := q.One(ctx)
	return t.V1, t.V2, err
}
func (q *Tuple3Query[A, B, C]) OneValues(ctx context.Context) (A, B, C, error) {
	t, err := q.One(ctx)
	return t.V1, t.V2, t.V3, err
}
func (q *Tuple4Query[A, B, C, D]) OneValues(ctx context.Context) (A, B, C, D, error) {
	t, err := q.One(ctx)
	return t.V1, t.V2, t.V3, t.V4, err
}
func (q *Tuple5Query[A, B, C, D, E]) OneValues(ctx context.Context) (A, B, C, D, E, error) {
	t, err := q.One(ctx)
	return t.V1, t.V2, t.V3, t.V4, t.V5, err
}

func (q *Tuple2Query[A, B]) From(s TableSource) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.From(s)}
}
func (q *Tuple2Query[A, B]) Join(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Join(s, on)}
}
func (q *Tuple2Query[A, B]) LeftJoin(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.LeftJoin(s, on)}
}
func (q *Tuple2Query[A, B]) RightJoin(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.RightJoin(s, on)}
}
func (q *Tuple2Query[A, B]) FullJoin(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.FullJoin(s, on)}
}
func (q *Tuple2Query[A, B]) CrossJoin(s TableSource) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.CrossJoin(s)}
}
func (q *Tuple2Query[A, B]) Where(conds ...BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Where(conds...)}
}
func (q *Tuple2Query[A, B]) OrWhere(conds ...BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.OrWhere(conds...)}
}
func (q *Tuple2Query[A, B]) WhereIf(ok bool, conds ...BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.WhereIf(ok, conds...)}
}
func (q *Tuple2Query[A, B]) GroupBy(exprs ...ast.Node) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.GroupBy(exprs...)}
}
func (q *Tuple2Query[A, B]) Having(conds ...BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Having(conds...)}
}
func (q *Tuple2Query[A, B]) OrderBy(orders ...OrderExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.OrderBy(orders...)}
}
func (q *Tuple2Query[A, B]) Limit(n int) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Limit(n)}
}
func (q *Tuple2Query[A, B]) Offset(n int) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Offset(n)}
}
func (q *Tuple2Query[A, B]) Distinct() *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.Distinct()}
}
func (q *Tuple2Query[A, B]) DistinctOn(exprs ...ast.Node) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.DistinctOn(exprs...)}
}
func (q *Tuple2Query[A, B]) ForUpdate() *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.ForUpdate()}
}
func (q *Tuple2Query[A, B]) ForShare() *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.ForShare()}
}

func (q *Tuple3Query[A, B, C]) From(s TableSource) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.From(s)}
}
func (q *Tuple3Query[A, B, C]) Join(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Join(s, on)}
}
func (q *Tuple3Query[A, B, C]) LeftJoin(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.LeftJoin(s, on)}
}
func (q *Tuple3Query[A, B, C]) RightJoin(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.RightJoin(s, on)}
}
func (q *Tuple3Query[A, B, C]) FullJoin(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.FullJoin(s, on)}
}
func (q *Tuple3Query[A, B, C]) CrossJoin(s TableSource) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.CrossJoin(s)}
}
func (q *Tuple3Query[A, B, C]) Where(conds ...BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Where(conds...)}
}
func (q *Tuple3Query[A, B, C]) OrWhere(conds ...BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.OrWhere(conds...)}
}
func (q *Tuple3Query[A, B, C]) WhereIf(ok bool, conds ...BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.WhereIf(ok, conds...)}
}
func (q *Tuple3Query[A, B, C]) GroupBy(exprs ...ast.Node) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.GroupBy(exprs...)}
}
func (q *Tuple3Query[A, B, C]) Having(conds ...BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Having(conds...)}
}
func (q *Tuple3Query[A, B, C]) OrderBy(orders ...OrderExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.OrderBy(orders...)}
}
func (q *Tuple3Query[A, B, C]) Limit(n int) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Limit(n)}
}
func (q *Tuple3Query[A, B, C]) Offset(n int) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Offset(n)}
}
func (q *Tuple3Query[A, B, C]) Distinct() *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.Distinct()}
}
func (q *Tuple3Query[A, B, C]) DistinctOn(exprs ...ast.Node) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.DistinctOn(exprs...)}
}
func (q *Tuple3Query[A, B, C]) ForUpdate() *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.ForUpdate()}
}
func (q *Tuple3Query[A, B, C]) ForShare() *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.ForShare()}
}

func (q *Tuple4Query[A, B, C, D]) From(s TableSource) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.From(s)}
}
func (q *Tuple4Query[A, B, C, D]) Join(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Join(s, on)}
}
func (q *Tuple4Query[A, B, C, D]) LeftJoin(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.LeftJoin(s, on)}
}
func (q *Tuple4Query[A, B, C, D]) RightJoin(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.RightJoin(s, on)}
}
func (q *Tuple4Query[A, B, C, D]) FullJoin(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.FullJoin(s, on)}
}
func (q *Tuple4Query[A, B, C, D]) CrossJoin(s TableSource) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.CrossJoin(s)}
}
func (q *Tuple4Query[A, B, C, D]) Where(conds ...BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Where(conds...)}
}
func (q *Tuple4Query[A, B, C, D]) OrWhere(conds ...BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.OrWhere(conds...)}
}
func (q *Tuple4Query[A, B, C, D]) WhereIf(ok bool, conds ...BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.WhereIf(ok, conds...)}
}
func (q *Tuple4Query[A, B, C, D]) GroupBy(exprs ...ast.Node) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.GroupBy(exprs...)}
}
func (q *Tuple4Query[A, B, C, D]) Having(conds ...BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Having(conds...)}
}
func (q *Tuple4Query[A, B, C, D]) OrderBy(orders ...OrderExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.OrderBy(orders...)}
}
func (q *Tuple4Query[A, B, C, D]) Limit(n int) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Limit(n)}
}
func (q *Tuple4Query[A, B, C, D]) Offset(n int) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Offset(n)}
}
func (q *Tuple4Query[A, B, C, D]) Distinct() *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.Distinct()}
}
func (q *Tuple4Query[A, B, C, D]) DistinctOn(exprs ...ast.Node) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.DistinctOn(exprs...)}
}
func (q *Tuple4Query[A, B, C, D]) ForUpdate() *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.ForUpdate()}
}
func (q *Tuple4Query[A, B, C, D]) ForShare() *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.ForShare()}
}

func (q *Tuple5Query[A, B, C, D, E]) From(s TableSource) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.From(s)}
}
func (q *Tuple5Query[A, B, C, D, E]) Join(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Join(s, on)}
}
func (q *Tuple5Query[A, B, C, D, E]) LeftJoin(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.LeftJoin(s, on)}
}
func (q *Tuple5Query[A, B, C, D, E]) RightJoin(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.RightJoin(s, on)}
}
func (q *Tuple5Query[A, B, C, D, E]) FullJoin(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.FullJoin(s, on)}
}
func (q *Tuple5Query[A, B, C, D, E]) CrossJoin(s TableSource) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.CrossJoin(s)}
}
func (q *Tuple5Query[A, B, C, D, E]) Where(conds ...BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Where(conds...)}
}
func (q *Tuple5Query[A, B, C, D, E]) OrWhere(conds ...BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.OrWhere(conds...)}
}
func (q *Tuple5Query[A, B, C, D, E]) WhereIf(ok bool, conds ...BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.WhereIf(ok, conds...)}
}
func (q *Tuple5Query[A, B, C, D, E]) GroupBy(exprs ...ast.Node) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.GroupBy(exprs...)}
}
func (q *Tuple5Query[A, B, C, D, E]) Having(conds ...BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Having(conds...)}
}
func (q *Tuple5Query[A, B, C, D, E]) OrderBy(orders ...OrderExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.OrderBy(orders...)}
}
func (q *Tuple5Query[A, B, C, D, E]) Limit(n int) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Limit(n)}
}
func (q *Tuple5Query[A, B, C, D, E]) Offset(n int) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Offset(n)}
}
func (q *Tuple5Query[A, B, C, D, E]) Distinct() *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.Distinct()}
}
func (q *Tuple5Query[A, B, C, D, E]) DistinctOn(exprs ...ast.Node) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.DistinctOn(exprs...)}
}
func (q *Tuple5Query[A, B, C, D, E]) ForUpdate() *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.ForUpdate()}
}
func (q *Tuple5Query[A, B, C, D, E]) ForShare() *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.ForShare()}
}

func (q *Tuple2Query[A, B]) JoinLateral(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.JoinLateral(s, on)}
}

func (q *Tuple2Query[A, B]) LeftJoinLateral(s TableSource, on BoolExpr) *Tuple2Query[A, B] {
	return &Tuple2Query[A, B]{q.SelectQuery.LeftJoinLateral(s, on)}
}

func (q *Tuple3Query[A, B, C]) JoinLateral(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.JoinLateral(s, on)}
}

func (q *Tuple3Query[A, B, C]) LeftJoinLateral(s TableSource, on BoolExpr) *Tuple3Query[A, B, C] {
	return &Tuple3Query[A, B, C]{q.SelectQuery.LeftJoinLateral(s, on)}
}

func (q *Tuple4Query[A, B, C, D]) JoinLateral(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.JoinLateral(s, on)}
}

func (q *Tuple4Query[A, B, C, D]) LeftJoinLateral(s TableSource, on BoolExpr) *Tuple4Query[A, B, C, D] {
	return &Tuple4Query[A, B, C, D]{q.SelectQuery.LeftJoinLateral(s, on)}
}

func (q *Tuple5Query[A, B, C, D, E]) JoinLateral(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.JoinLateral(s, on)}
}

func (q *Tuple5Query[A, B, C, D, E]) LeftJoinLateral(s TableSource, on BoolExpr) *Tuple5Query[A, B, C, D, E] {
	return &Tuple5Query[A, B, C, D, E]{q.SelectQuery.LeftJoinLateral(s, on)}
}
