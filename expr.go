package deform

import "github.com/ecospec/go-deform/internal/ir"

// lazy is the constraint of a method that is compiled only where it is called.
// The type argument is always inferred, so call sites never write it.
type lazy[T any] interface{ []T }

// Expr is an expression of value type T, NULL or not.
type Expr[T any] interface {
	Node
	exprOf(T)
	Null() NullScalarExpr[T]
}

// NonNullExpr is an expression that is never NULL.
type NonNullExpr[T any] interface {
	Expr[T]
	notNull_useCoalesceOrNotNull(T)
}

// Readable decides what Row.Get returns: T for an expression that is never NULL, *T otherwise.
type Readable[R any] interface {
	Node
	readAs(*Row) R
}

// Operand is a right operand; Res carries its nullability into the result.
type Operand[T, Res any] interface {
	Expr[T]
	IRWrap(ir.OpaqueNode) Res
}

// Orderable is anything that can stand in ORDER BY.
type Orderable interface {
	Asc() OrderExpr
	Desc() OrderExpr
}

// Column is a column of any type.
type Column interface {
	Node
	Orderable
	Bindable
	Info() ColumnInfo
	column()
	IRConflictTarget() ir.OpaqueClause
}

// WritableCol is a column that can be assigned a T.
type WritableCol[T any] interface {
	Expr[T]
	Column
}

// NullableCol is a column that can be assigned NULL.
type NullableCol interface {
	Column
	nullable()
}

// NullableTypedCol is a column that can be assigned a T or NULL.
type NullableTypedCol[T any] interface {
	WritableCol[T]
	nullable()
}

// OrderExpr is one term of ORDER BY.
type OrderExpr struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (o OrderExpr) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(o.n) }

// NullsFirst writes NULLS FIRST.
func (o OrderExpr) NullsFirst() OrderExpr { return order(ir.OpNullsFirst, o.n) }

// NullsLast writes NULLS LAST.
func (o OrderExpr) NullsLast() OrderExpr { return order(ir.OpNullsLast, o.n) }

// Using writes ORDER BY e USING op.
func (o OrderExpr) Using(op string) OrderExpr {
	return OrderExpr{named(ir.OpOrderUsing, op, o.n)}
}

// Col is a NOT NULL column.
type Col[T any] struct{ ScalarExpr[T] }

// Info describes the column.
func (c Col[T]) Info() ColumnInfo { return columnInfo(c.n, typeRecord[T](), false) }

func (Col[T]) column() {}
func (Col[T]) bind()   {}
func (c *Col[T]) setNode(n *ir.Node) {
	if n.Type() == nil {
		n.SetType(typeRecord[T]())
	}
	if n.Type() != nil && n.Kind() == ir.KindOther {
		n.SetKind(n.Type().Kind)
	}
	c.n = n
}

// NullCol is a column that can be NULL.
type NullCol[T any] struct{ NullScalarExpr[T] }

// Info describes the column.
func (c NullCol[T]) Info() ColumnInfo { return columnInfo(c.n, typeRecord[T](), true) }

func (NullCol[T]) column()   {}
func (NullCol[T]) nullable() {}
func (NullCol[T]) bind()     {}
func (c *NullCol[T]) setNode(n *ir.Node) {
	if n.Type() == nil {
		n.SetType(typeRecord[T]())
	}
	if n.Type() != nil && n.Kind() == ir.KindOther {
		n.SetKind(n.Type().Kind)
	}
	n.SetNull(ir.NullAlways)
	c.n = n
}

func columnInfo(n *ir.Node, t *ir.TypeRecord, null bool) ColumnInfo {
	info := ColumnInfo{GoType: t.Go.String(), Nullable: null}
	info.SQLType.PostgreSQL, info.SQLType.MySQL, info.SQLType.SQLite = t.Names[0], t.Names[1], t.Names[2]
	if n == nil {
		return info
	}
	info.Name = n.Name()
	if n.Rel() == nil {
		return info
	}
	info.Table = n.Rel().ID.Name
	if n.Rel().Of == nil {
		return info
	}
	for _, c := range n.Rel().Of.Columns {
		if c.Name == n.Name() {
			info.PrimaryKey, info.Generated, info.HasDefault, info.Marks = c.PrimaryKey, c.Generated, c.HasDefault, c.Marks
			applyTagSQLType(&info.SQLType, c.Tag)
		}
	}
	return info
}

// Field names one result column of a raw statement.
func Field[ColumnType any](name string) Col[ColumnType] {
	return Col[ColumnType]{ScalarExpr[ColumnType]{fieldNode(name, typeRecord[ColumnType](), ir.NullNever)}}
}

// NullField names one result column of a raw statement that can be NULL.
func NullField[ColumnType any](name string) NullCol[ColumnType] {
	return NullCol[ColumnType]{NullScalarExpr[ColumnType]{fieldNode(name, typeRecord[ColumnType](), ir.NullAlways)}}
}

func fieldNode(name string, t *ir.TypeRecord, null ir.NullRule) *ir.Node {
	n := ir.NewNode(ir.OpColumn, null)
	n.SetName(name)
	n.SetType(t)
	return n
}
