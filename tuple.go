package deform

//go:generate go run tuple_gen.go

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
type Tuple2Query[A, B any] struct {
	chain[Tuple2[A, B], Tuple2Query[A, B], *Tuple2Query[A, B]]
}
type Tuple3Query[A, B, C any] struct {
	chain[Tuple3[A, B, C], Tuple3Query[A, B, C], *Tuple3Query[A, B, C]]
}
type Tuple4Query[A, B, C, D any] struct {
	chain[Tuple4[A, B, C, D], Tuple4Query[A, B, C, D], *Tuple4Query[A, B, C, D]]
}
type Tuple5Query[A, B, C, D, E any] struct {
	chain[Tuple5[A, B, C, D, E], Tuple5Query[A, B, C, D, E], *Tuple5Query[A, B, C, D, E]]
}

func (q *Tuple2Query[A, B]) setQuery(s *SelectQuery[Tuple2[A, B]])             { q.SelectQuery = s }
func (q *Tuple3Query[A, B, C]) setQuery(s *SelectQuery[Tuple3[A, B, C]])       { q.SelectQuery = s }
func (q *Tuple4Query[A, B, C, D]) setQuery(s *SelectQuery[Tuple4[A, B, C, D]]) { q.SelectQuery = s }
func (q *Tuple5Query[A, B, C, D, E]) setQuery(s *SelectQuery[Tuple5[A, B, C, D, E]]) {
	q.SelectQuery = s
}

func (c *Client) Select2[A, B any](a Expr[A], b Expr[B]) *Tuple2Query[A, B] {
	return Tuple2Query[A, B]{}.wrap(c.Select(func(r *Row) Tuple2[A, B] {
		return Tuple2[A, B]{r.read[A](unwrapExprNode(a)), r.read[B](unwrapExprNode(b))}
	}))
}
func (c *Client) Select3[A, B, C any](a Expr[A], b Expr[B], d Expr[C]) *Tuple3Query[A, B, C] {
	return Tuple3Query[A, B, C]{}.wrap(c.Select(func(r *Row) Tuple3[A, B, C] {
		return Tuple3[A, B, C]{r.read[A](unwrapExprNode(a)), r.read[B](unwrapExprNode(b)), r.read[C](unwrapExprNode(d))}
	}))
}
func (c *Client) Select4[A, B, C, D any](a Expr[A], b Expr[B], d Expr[C], e Expr[D]) *Tuple4Query[A, B, C, D] {
	return Tuple4Query[A, B, C, D]{}.wrap(c.Select(func(r *Row) Tuple4[A, B, C, D] {
		return Tuple4[A, B, C, D]{r.read[A](unwrapExprNode(a)), r.read[B](unwrapExprNode(b)), r.read[C](unwrapExprNode(d)), r.read[D](unwrapExprNode(e))}
	}))
}
func (c *Client) Select5[A, B, C, D, E any](a Expr[A], b Expr[B], d Expr[C], e Expr[D], f Expr[E]) *Tuple5Query[A, B, C, D, E] {
	return Tuple5Query[A, B, C, D, E]{}.wrap(c.Select(func(r *Row) Tuple5[A, B, C, D, E] {
		return Tuple5[A, B, C, D, E]{r.read[A](unwrapExprNode(a)), r.read[B](unwrapExprNode(b)), r.read[C](unwrapExprNode(d)), r.read[D](unwrapExprNode(e)), r.read[E](unwrapExprNode(f))}
	}))
}

func (q *Tuple2Query[A, B]) base() *SelectQuery[Tuple2[A, B]] {
	if q == nil || q.SelectQuery == nil {
		return nilSelectQuery[Tuple2[A, B]]()
	}
	return q.SelectQuery
}
func (q *Tuple3Query[A, B, C]) base() *SelectQuery[Tuple3[A, B, C]] {
	if q == nil || q.SelectQuery == nil {
		return nilSelectQuery[Tuple3[A, B, C]]()
	}
	return q.SelectQuery
}
func (q *Tuple4Query[A, B, C, D]) base() *SelectQuery[Tuple4[A, B, C, D]] {
	if q == nil || q.SelectQuery == nil {
		return nilSelectQuery[Tuple4[A, B, C, D]]()
	}
	return q.SelectQuery
}
func (q *Tuple5Query[A, B, C, D, E]) base() *SelectQuery[Tuple5[A, B, C, D, E]] {
	if q == nil || q.SelectQuery == nil {
		return nilSelectQuery[Tuple5[A, B, C, D, E]]()
	}
	return q.SelectQuery
}
