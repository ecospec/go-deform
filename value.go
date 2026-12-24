package deform

import (
	"time"

	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

// Val writes one bound parameter. The same expression written again in GROUP BY or ORDER BY keeps its $n; one
// value put into two comparisons gets two.
func Val[T any](v T) ScalarExpr[T] {
	n := ir.Param(v)
	n.SetType(typeRecord[T]())
	return ScalarExpr[T]{n}
}

// Null writes a typed NULL.
func Null[T any]() NullScalarExpr[T] {
	n := ir.NewNode(ir.OpNull, ir.NullAlways)
	n.SetType(typeRecord[T]())
	return NullScalarExpr[T]{n}
}

// Number is any integer or floating-point type.
type Number interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 |
		~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 |
		~float32 | ~float64
}

// Lit writes a number, boolean or time as a literal instead of a parameter.
func Lit[T interface {
	Number | ~bool | time.Time
}](v T) ScalarExpr[T] {
	return ScalarExpr[T]{literal(v)}
}

// LitString writes a string constant as a literal.
func LitString(s sqltext.Constant_orUseUnsafeSQL) ScalarExpr[string] {
	return ScalarExpr[string]{literal(string(s))}
}

// LitEnum writes an enum value as a literal; the value must be one of the declared labels.
func LitEnum[E SQLTyper](v E) ScalarExpr[E] { return ScalarExpr[E]{literal(v)} }

func literal[T any](v T) *ir.Node {
	n := ir.Literal(v)
	n.SetType(typeRecord[T]())
	return n
}

// Raw writes a SQL template; ? takes a value, column, relation or query, ?? is a plain question mark. A relation is
// written as in FROM, with its schema and alias, also when the statement already reads it; a query gets no parentheses,
// so the template carries them: EXISTS (?). A handle of any kind (index, constraint, trigger, policy) is refused with
// ErrRawArgMismatch: where only a name fits, for one of these or for a whole row, pass Ident.
func Raw[ResultType any](tpl sqltext.Constant_orUseUnsafeSQL, args ...any) ScalarExpr[ResultType] {
	return ScalarExpr[ResultType]{rawNode(tpl, ir.NullByUserWord, args)}
}

// NullRaw is Raw for a result that can be NULL.
func NullRaw[ResultType any](tpl sqltext.Constant_orUseUnsafeSQL, args ...any) NullScalarExpr[ResultType] {
	return NullScalarExpr[ResultType]{rawNode(tpl, ir.NullAlways, args)}
}

// RawCond is Raw for a condition.
func RawCond(tpl sqltext.Constant_orUseUnsafeSQL, args ...any) BoolExpr {
	return BoolExpr{rawNode(tpl, ir.NullByUserWord, args)}
}

func rawNode(tpl sqltext.Constant_orUseUnsafeSQL, null ir.NullRule, args []any) *ir.Node {
	n := ir.NewNode(ir.OpRaw, null, templateArgs(args)...)
	n.SetName(string(tpl))
	return n
}

// UnsafeSQL lets a runtime string be used as SQL text; the caller is responsible for its content.
func UnsafeSQL(s string) sqltext.Constant_orUseUnsafeSQL { return sqltext.Constant_orUseUnsafeSQL(s) }

// Ident writes a runtime identifier, checked and quoted: "a"."b".
func Ident(parts ...string) Node {
	n := ir.NewNode(ir.OpIdent, ir.NullNever)
	n.SetVal(parts)
	return n
}

// Databases is a set of databases, combined with |.
type Databases uint8

const (
	// PostgreSQL selects PostgreSQL.
	PostgreSQL Databases = 1 << iota
	// MySQL selects MySQL.
	MySQL
	// SQLite selects SQLite.
	SQLite
)

// ByDatabase writes the one branch that fits the database; none or two is an error. A branch fits when every node in
// it does; a ByDatabase inside a branch fits where one of its own branches does. Branches that are conditions give an
// Expr[bool]; Cond makes a condition of it.
func ByDatabase[T any](branches ...NonNullExpr[T]) ScalarExpr[T] {
	return ScalarExpr[T]{ir.NewNode(ir.OpByDatabase, ir.NullIfAnyArg, ir.NodesOf(branches...)...)}
}

// NullByDatabase is ByDatabase for branches that can be NULL.
func NullByDatabase[T any](branches ...Expr[T]) NullScalarExpr[T] {
	return NullScalarExpr[T]{ir.NewNode(ir.OpByDatabase, ir.NullIfAnyArg, ir.NodesOf(branches...)...)}
}

// OnDatabase writes e unchanged and marks it as valid only on dbs.
func OnDatabase[T any](dbs Databases, e NonNullExpr[T]) ScalarExpr[T] {
	return ScalarExpr[T]{marked(dbs, ir.NodeOf(e))}
}

// NullOnDatabase is OnDatabase for an expression that can be NULL.
func NullOnDatabase[T any](dbs Databases, e Expr[T]) NullScalarExpr[T] {
	return NullScalarExpr[T]{marked(dbs, ir.NodeOf(e))}
}

func marked(dbs Databases, n *ir.Node) *ir.Node {
	c := n.Clone()
	c.SetDBs(ir.Databases(dbs))
	return c
}

// Subquery writes (SELECT ...) as a value; it is NULL when the query returns no row. In a statement that writes, on
// SQLite and with my.Ignore, the query must be seen to give at most one row, because the server would not say that it
// found more; order it and add Limit(1), or use an aggregate.
func Subquery[T any](q *SelectQuery[T]) NullScalarExpr[T] { return NullScalarExpr[T]{queryNode(q)} }

// NullSubquery is Subquery for a query whose column can be NULL.
func NullSubquery[T any](q *SelectQuery[*T]) NullScalarExpr[T] {
	return NullScalarExpr[T]{queryNode(q)}
}

// Case starts CASE for a result that is never NULL.
func Case[ResultType any]() *CaseExpr[ResultType] { return &CaseExpr[ResultType]{} }

// NullCase starts CASE for a result that can be NULL.
func NullCase[ResultType any]() *NullCaseExpr[ResultType] { return &NullCaseExpr[ResultType]{} }

// CaseExpr is an unfinished CASE.
type CaseExpr[T any] struct{ arms []*ir.Node }

// When writes WHEN c THEN v.
func (c *CaseExpr[T]) When(cond BoolExpr, v T) *CaseExpr[T] {
	return &CaseExpr[T]{arm(c.arms, cond, ir.Param(v))}
}

// WhenExpr writes WHEN c THEN e.
func (c *CaseExpr[T]) WhenExpr(cond BoolExpr, e NonNullExpr[T]) *CaseExpr[T] {
	return &CaseExpr[T]{arm(c.arms, cond, ir.NodeOf(e))}
}

// Else writes ELSE v END.
func (c *CaseExpr[T]) Else(v T) ScalarExpr[T] { return ScalarExpr[T]{endCase(c.arms, ir.Param(v))} }

// ElseExpr writes ELSE e END.
func (c *CaseExpr[T]) ElseExpr(e NonNullExpr[T]) ScalarExpr[T] {
	return ScalarExpr[T]{endCase(c.arms, ir.NodeOf(e))}
}

// End writes END without ELSE; a row that matches no branch gives NULL.
func (c *CaseExpr[T]) End() NullScalarExpr[T] { return NullScalarExpr[T]{endCase(c.arms, nil)} }

// NullCaseExpr is an unfinished CASE whose branches can be NULL.
type NullCaseExpr[T any] struct{ arms []*ir.Node }

// When writes WHEN c THEN v.
func (c *NullCaseExpr[T]) When(cond BoolExpr, v T) *NullCaseExpr[T] {
	return &NullCaseExpr[T]{arm(c.arms, cond, ir.Param(v))}
}

// WhenExpr writes WHEN c THEN e.
func (c *NullCaseExpr[T]) WhenExpr(cond BoolExpr, e Expr[T]) *NullCaseExpr[T] {
	return &NullCaseExpr[T]{arm(c.arms, cond, ir.NodeOf(e))}
}

// Else writes ELSE v END.
func (c *NullCaseExpr[T]) Else(v T) NullScalarExpr[T] {
	return NullScalarExpr[T]{endCase(c.arms, ir.Param(v))}
}

// ElseExpr writes ELSE e END.
func (c *NullCaseExpr[T]) ElseExpr(e Expr[T]) NullScalarExpr[T] {
	return NullScalarExpr[T]{endCase(c.arms, ir.NodeOf(e))}
}

// End writes END without ELSE.
func (c *NullCaseExpr[T]) End() NullScalarExpr[T] { return NullScalarExpr[T]{endCase(c.arms, nil)} }

func arm(arms []*ir.Node, cond BoolExpr, then *ir.Node) []*ir.Node {
	return append(arms[:len(arms):len(arms)], ir.NewNode(ir.OpWhen, ir.NullIfLastArg, cond.n, then))
}

func endCase(arms []*ir.Node, otherwise *ir.Node) *ir.Node {
	if otherwise == nil {
		return ir.NewNode(ir.OpCase, ir.NullAlways, arms...)
	}
	last := ir.NewNode(ir.OpElse, ir.NullIfAnyArg, otherwise)
	return ir.NewNode(ir.OpCase, ir.NullIfAnyArg, append(arms[:len(arms):len(arms)], last)...)
}
