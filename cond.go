package deform

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/ecospec/go-deform/internal/ir"
)

// BoolExpr is a condition. It is a struct, so nil does not compile; the zero value fails in ToSQL.
type BoolExpr struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (b BoolExpr) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(b.n) }
func (BoolExpr) exprOf(bool)                              {}
func (BoolExpr) notNull_useCoalesceOrNotNull(bool)        {}
func (b BoolExpr) readAs(r *Row) bool                     { return readValue[bool](r, b.n) }

// IRWrap gives satellite packages a result with the nullability of this operand.
func (BoolExpr) IRWrap(n ir.OpaqueNode) ScalarExpr[bool] { return ScalarExpr[bool]{ir.Open(n)} }

// Null writes the condition unchanged and reads it as *bool.
func (b BoolExpr) Null() NullScalarExpr[bool] { return NullScalarExpr[bool]{b.n} }

// As writes b AS name and gives a column of that name.
func (b BoolExpr) As(name string) Col[bool] {
	return Col[bool]{ScalarExpr[bool]{named(ir.OpAlias, name, b.n)}}
}

// Asc writes b ASC.
func (b BoolExpr) Asc() OrderExpr { return order(ir.OpAsc, b.n) }

// Desc writes b DESC.
func (b BoolExpr) Desc() OrderExpr { return order(ir.OpDesc, b.n) }

// IsTrue writes b IS TRUE.
func (b BoolExpr) IsTrue() BoolExpr { return never(ir.OpIsTrue, b.n) }

// IsNotTrue writes b IS NOT TRUE.
func (b BoolExpr) IsNotTrue() BoolExpr { return never(ir.OpIsNotTrue, b.n) }

// IsFalse writes b IS FALSE.
func (b BoolExpr) IsFalse() BoolExpr { return never(ir.OpIsFalse, b.n) }

// IsNotFalse writes b IS NOT FALSE.
func (b BoolExpr) IsNotFalse() BoolExpr { return never(ir.OpIsNotFalse, b.n) }

// And writes (a AND b AND ...). Without members it is true in a query, and ErrEmptyCond in a statement that
// writes: nothing was given.
func And(conds ...BoolExpr) BoolExpr {
	return given(len(conds) > 0, cond(ir.OpAnd, ir.NodesOf(conds...)...))
}

// Or writes (a OR b OR ...). Without members it is ErrEmptyCond everywhere, also in a query.
func Or(conds ...BoolExpr) BoolExpr {
	return given(len(conds) > 0, cond(ir.OpOr, ir.NodesOf(conds...)...))
}

// given marks a condition whose caller gave nothing to compare with.
func given(ok bool, b BoolExpr) BoolExpr {
	if !ok {
		b.n.SetFlag(b.n.Flag() | ir.FlagNothing)
	}
	return b
}

// Not writes NOT (c).
func Not(c BoolExpr) BoolExpr { return cond(ir.OpNot, c.n) }

// True writes 1 = 1. A statement that writes takes it only alone in a clause; alone in its own WHERE it also
// needs AllowGlobal.
func True() BoolExpr { return given(false, never(ir.OpTrue)) }

// False writes 1 = 0. A statement that writes refuses it.
func False() BoolExpr { return given(false, never(ir.OpFalse)) }

// Opt writes fn(*p), or nothing when p is nil. A statement that writes refuses it either way, with
// ErrOptionalCond.
func Opt[T any](p *T, fn func(T) BoolExpr) BoolExpr {
	n := cond(ir.OpOptional).n
	n.SetName("Opt")
	if p != nil {
		x := fn(*p).n
		if x == nil {
			return BoolExpr{} // a zero BoolExpr stays one and fails in ToSQL
		}
		n.SetX(x)
	}
	return BoolExpr{n}
}

// Cond uses an expression of type bool as a condition and writes it unchanged: ByDatabase, OnDatabase, pg.Op,
// a boolean column.
func Cond(e Expr[bool]) BoolExpr { return BoolExpr{ir.NodeOf(e)} }

// AnyQuery is a SelectQuery of any row type.
type AnyQuery interface {
	Statement
	anyQuery()
}

// Exists writes EXISTS (SELECT ...).
func Exists(q AnyQuery) BoolExpr { return never(ir.OpExists, queryNode(q)) }

// NotExists writes NOT EXISTS (SELECT ...).
func NotExists(q AnyQuery) BoolExpr { return never(ir.OpNotExists, queryNode(q)) }

var likeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

// EscapeLike escapes %, _ and ! with !, for use with LikeEscaped(pattern, "!").
func EscapeLike(s string) string { return likeEscaper.Replace(s) }

// Keyset is one ordering used for ORDER BY, cursors and the condition after a cursor.
type Keyset struct{ orders []OrderExpr }

// NewKeyset takes the ordering; the terms together must be unique per row.
func NewKeyset(orders ...OrderExpr) *Keyset { return &Keyset{orders} }

// Orders gives the terms for OrderBy.
func (k *Keyset) Orders() []OrderExpr { return k.orders }

// Reverse gives the opposite ordering, for the previous page.
func (k *Keyset) Reverse() *Keyset {
	orders := make([]OrderExpr, len(k.orders))
	for i, o := range k.orders {
		orders[i] = OrderExpr{reversed(o.n)}
	}
	return &Keyset{orders}
}

func reversed(n *ir.Node) *ir.Node {
	c := n.Clone()
	switch n.Op() {
	case ir.OpAsc:
		c.SetOp(ir.OpDesc)
	case ir.OpDesc:
		c.SetOp(ir.OpAsc)
	case ir.OpNullsFirst:
		c.SetOp(ir.OpNullsLast)
		c.SetX(reversed(n.X()))
	case ir.OpNullsLast:
		c.SetOp(ir.OpNullsFirst)
		c.SetX(reversed(n.X()))
	}
	return c
}

// Cursor reads the ordering terms of the current row as text; call it inside the row function. It adds the ordering
// columns that the row function does not read to the select list. With Distinct they would take part in DISTINCT, so the
// query gives ErrAmbiguousResult unless they follow from the columns that the row function reads itself.
func (k *Keyset) Cursor(r *Row) string {
	values := make([]any, len(k.orders))
	for i, o := range k.orders {
		values[i] = r.readTerm(o.n)
	}
	b, err := json.Marshal(values)
	if err != nil {
		r.SetErr(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// After writes the condition for the rows behind the cursor. The library picks the form: (a, b) > (x, y) where
// the database uses an index for it and every term has the same direction and is never NULL, otherwise
// a > x OR (a = x AND b > y). An empty cursor writes nothing in a query and is ErrEmptyCond in a statement
// that writes.
//
// The condition runs before GROUP BY and DISTINCT ON. A query with either of them gives ErrAmbiguousResult unless every
// ordering column follows from the columns of the group: otherwise the next page shows the same group again.
// Window functions run after it too, so a query with one always gives ErrAmbiguousResult: numbers and totals would start
// again on every page. Compute them in a derived table and page through that.
func (k *Keyset) After(cursor string) BoolExpr {
	return given(cursor != "", cond(ir.OpKeysetAfter, append(ir.NodesOf(k.orders...), ir.Param(cursor))...))
}
