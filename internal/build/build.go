// Package build holds the constructors that fn, pg, my and lite share. Every node and clause it
// makes carries the database mark of the package that calls it.
package build

import "github.com/ecospec/go-deform/internal/ir"

// DB is the database mark of one package.
type DB ir.Databases

type (
	stmt     interface{ IRStmt() ir.OpaqueStmt }
	relation interface{ IRRel() ir.OpaqueRel }
)

// Nodes turns operands into nodes: expressions stay, a list is spread, queries and relations are
// wrapped, any other Go value becomes a bound parameter.
func Nodes(args ...any) []*ir.Node {
	nodes := make([]*ir.Node, 0, len(args))
	for _, a := range args {
		switch x := a.(type) {
		case []*ir.Node:
			nodes = append(nodes, x...)
		case ir.Expr:
			nodes = append(nodes, ir.NodeOf(x))
		case stmt:
			n := ir.NewNode(ir.OpSubquery, ir.NullIfNoRow)
			n.SetVal(ir.OpenStmt(x.IRStmt()))
			nodes = append(nodes, n)
		case relation:
			n := ir.NewNode(ir.OpRelation, ir.NullNever)
			n.SetRel(ir.OpenRel(x.IRRel()))
			nodes = append(nodes, n)
		default:
			nodes = append(nodes, ir.Param(a))
		}
	}
	return nodes
}

// List marks a variadic parameter, so that it is spread and not bound as one value.
func List[E ir.Expr](es []E) []*ir.Node { return ir.NodesOf(es...) }

// Values binds every element of a variadic parameter of Go values.
func Values[T any](vs []T) []*ir.Node {
	nodes := make([]*ir.Node, len(vs))
	for i, v := range vs {
		nodes[i] = ir.Param(v)
	}
	return nodes
}

// Fixed writes every element of a variadic parameter as a literal, where the server takes no parameter.
func Fixed[T any](vs []T) []*ir.Node {
	nodes := make([]*ir.Node, len(vs))
	for i, v := range vs {
		nodes[i] = ir.Literal(v)
	}
	return nodes
}

// Literals writes every element as a literal, for partition bounds and other places without parameters.
// Expressions stay as they are.
func Literals(vs []any) []*ir.Node {
	nodes := make([]*ir.Node, len(vs))
	for i, v := range vs {
		if e, ok := v.(ir.Expr); ok {
			nodes[i] = ir.NodeOf(e)
			continue
		}
		nodes[i] = ir.Literal(v)
	}
	return nodes
}

func (db DB) node(op ir.Op, name string, args []any) *ir.Node {
	n := ir.NewNode(op, ir.NullIfAnyArg, Nodes(args...)...)
	n.SetDBs(ir.Databases(db))
	n.SetName(name)
	return n
}

// Call writes name(args).
func (db DB) Call(name string, args ...any) *ir.Node { return db.node(ir.OpCall, name, args) }

// CallRows writes name(args) for a function that returns a set of rows.
func (db DB) CallRows(name string, args ...any) *ir.Node {
	n := db.Call(name, args...)
	n.SetFlag(ir.FlagRows)
	return n
}

// Agg writes the aggregate name(args), NULL for an empty group.
func (db DB) Agg(name string, args ...any) *ir.Node {
	n := db.node(ir.OpCall, name, args)
	n.SetNull(ir.NullAlways)
	n.SetFlag(ir.FlagAggregate)
	return n
}

// Count writes an aggregate that is never NULL.
func (db DB) Count(name string, args ...any) *ir.Node {
	n := db.Agg(name, args...)
	n.SetNull(ir.NullNever)
	return n
}

// Window writes the window function name(args).
func (db DB) Window(name string, args ...any) *ir.Node {
	n := db.node(ir.OpCall, name, args)
	n.SetFlag(ir.FlagWindow)
	return n
}

// Infix writes x name y.
func (db DB) Infix(name string, x, y any) *ir.Node { return db.node(ir.OpInfix, name, []any{x, y}) }

// Prefix writes name x.
func (db DB) Prefix(name string, x any) *ir.Node { return db.node(ir.OpPrefix, name, []any{x}) }

// Postfix writes x name; further arguments belong to the phrase, such as the bounds of BETWEEN SYMMETRIC.
func (db DB) Postfix(name string, x any, more ...any) *ir.Node {
	return db.node(ir.OpPostfix, name, append([]any{x}, more...))
}

// Syntax writes name(args) for a function whose arguments are separated by keywords.
func (db DB) Syntax(name string, args ...any) *ir.Node { return db.node(ir.OpSyntax, name, args) }

// Keyword writes a bare keyword inside Syntax.
func (db DB) Keyword(word string) *ir.Node {
	n := db.node(ir.OpKeyword, word, nil)
	n.SetNull(ir.NullNever)
	return n
}

// Since marks the first server version that has the node.
func Since(version uint16, n *ir.Node) *ir.Node {
	n.SetSince(version)
	return n
}

// SameConn marks a function whose answer depends on the previous statement of the same connection. On the pool
// that statement can be another caller's, so ToSQL refuses it there. The body of a trigger is not checked.
func SameConn(n *ir.Node) *ir.Node {
	n.SetPlace(ir.InTx | ir.InConn | ir.InConnTx)
	return n
}

// Never marks a node that is not NULL whatever its arguments are.
func Never(n *ir.Node) *ir.Node {
	n.SetNull(ir.NullNever)
	return n
}

// Nullable marks a node that can be NULL although no argument is.
func Nullable(n *ir.Node) *ir.Node {
	n.SetNull(ir.NullAlways)
	return n
}

// TypeFromArgs marks a function that tells PostgreSQL nothing about the type of a bare parameter in it.
func TypeFromArgs(n *ir.Node) *ir.Node {
	n.SetFlag(n.Flag() | ir.FlagTypeFromArgs)
	return n
}

// Given marks a condition whose caller gave nothing to compare with: the second operand is an empty slice or an
// empty pattern, passed as a Go value or inside deform.Val.
func Given(n *ir.Node) *ir.Node { return GivenIf(!n.Y().EmptyValue(), n) }

// GivenLists is Given for an operator with a list on both sides: '{}' <@ tags is true for every row, like tags @> '{}'.
func GivenLists(n *ir.Node) *ir.Node { return GivenIf(!n.X().EmptyValue() && !n.Y().EmptyValue(), n) }

// GivenDocument is Given for an operator with a JSON document on both sides: {}, [] and null ask for nothing.
func GivenDocument(n *ir.Node) *ir.Node {
	return GivenIf(!n.X().EmptyDocument() && !n.Y().EmptyDocument(), n)
}

// GivenIf marks n unless ok. Call it where only the package of a value can say that it holds nothing, as pg does for
// its ranges.
func GivenIf(ok bool, n *ir.Node) *ir.Node {
	if !ok {
		n.SetFlag(n.Flag() | ir.FlagNothing)
	}
	return n
}

// Clause writes a phrase with its operands: relations, objects, statements, expressions, values.
func (db DB) Clause(phrase string, args ...any) ir.Clause {
	c := ir.Clause{Phrase: phrase, DBs: ir.Databases(db)}
	for _, a := range args {
		switch x := a.(type) {
		case *ir.Object:
			c.Objs = append(c.Objs, x)
		case ir.OpaqueObject:
			c.Objs = append(c.Objs, ir.OpenObject(x))
		case []*ir.Object:
			c.Objs = append(c.Objs, x...)
		case stmt:
			c.Stmts = append(c.Stmts, ir.OpenStmt(x.IRStmt()))
		case ir.OpaqueStmt:
			c.Stmts = append(c.Stmts, ir.OpenStmt(x))
		case *ir.Stmt:
			c.Stmts = append(c.Stmts, x)
		case relation:
			c.Rels = append(c.Rels, ir.OpenRel(x.IRRel()))
		case ir.Assign:
			c.Sets = append(c.Sets, x)
		default:
			c.Nodes = append(c.Nodes, Nodes(a)...)
		}
	}
	return c
}

// Stmt starts a statement of the package; form is its leading keywords.
func (db DB) Stmt(form string, cs ...ir.Clause) *ir.Stmt {
	return &ir.Stmt{Form: ir.FormID(form), Clauses: cs}
}

// Name writes an identifier, checked and quoted.
func (db DB) Name(parts ...string) *ir.Node {
	n := db.node(ir.OpIdent, "", nil)
	n.SetNull(ir.NullNever)
	n.SetVal(parts)
	return n
}

// Relations wraps relations for Clause.
func Relations[R relation](rs []R) []*ir.Rel {
	rels := make([]*ir.Rel, len(rs))
	for i, r := range rs {
		rels[i] = ir.OpenRel(r.IRRel())
	}
	return rels
}

// Tables writes a phrase followed by a list of relations.
func (db DB) Tables(phrase string, rels []*ir.Rel) ir.Clause {
	return ir.Clause{Phrase: phrase, DBs: ir.Databases(db), Rels: rels}
}

// Modifier writes a phrase after one reference of a relation.
func (db DB) Modifier(phrase string, args ...any) ir.Modifier {
	c := db.Clause(phrase, args...)
	return ir.Modifier{DBs: c.DBs, Phrase: c.Phrase, Nodes: c.Nodes, Objs: c.Objs}
}
