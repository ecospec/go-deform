package deform

import (
	"context"
	"fmt"

	"github.com/ecospec/go-deform/internal/ast"
)

func appendWriteWhere(w *ast.Writer, where BoolExpr) error {
	if isNoOp(where) {
		return nil
	}
	w.WriteString(" WHERE ")
	return where.AppendSQL(w)
}
func appendWriteJoins(w *ast.Writer, joins []selectJoin) error {
	for _, join := range joins {
		if join.source == nil {
			return fmt.Errorf("deform: JOIN requires a table source")
		}
		w.WriteByte(' ')
		w.WriteString(join.kind)
		w.WriteByte(' ')
		w.Check(join.source.AppendTableSQL(w))
		w.WriteString(" ON ")
		on := join.on
		if isNoOp(on) {
			on = True()
		}
		w.Append(on)
	}
	return nil
}
func registerWriteTables(w *ast.Writer, target, source TableSource, joins []selectJoin) {
	if target != nil {
		w.RegisterTable(target.TableAST())
	}
	if source != nil {
		w.RegisterTable(source.TableAST())
	}
	for _, join := range joins {
		if join.source != nil {
			w.RegisterTable(join.source.TableAST())
		}
	}
}

// UpdateQuery refuses empty assignments and missing predicates unless explicitly allowed.
type UpdateQuery struct {
	writeBase
	head                       *setLink
	setLen                     int
	from                       TableSource
	joins                      []selectJoin
	where                      BoolExpr
	allowGlobal, allowEmptySet bool
}

func (c *Client) Update(table TableSource) *UpdateQuery {
	return &UpdateQuery{writeBase: writeBase{client: c, table: normalizeSource(table)}}
}
func (*UpdateQuery) writeOp() OperationKind { return OpUpdate }
func (q *UpdateQuery) setVal(col *columnMeta, val any) *UpdateQuery {
	clone := *q
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: val}
		clone.setLen++
	}
	return &clone
}
func (q *UpdateQuery) setExpr(col *columnMeta, expr ast.Node) *UpdateQuery {
	clone := *q
	if clone.err = q.checkMeta(col); clone.err == nil {
		clone.head = &setLink{prev: q.head, col: col, rhs: expr, isExpr: true}
		clone.setLen++
	}
	return &clone
}
func (q *UpdateQuery) Set[V any](col WritableCol[V], val V) *UpdateQuery {
	return q.setVal(colMeta(col), val)
}
func (q *UpdateQuery) SetOpt[V any](col WritableCol[V], ptr *V) *UpdateQuery {
	if ptr != nil {
		return q.setVal(colMeta(col), *ptr)
	}
	clone := *q
	clone.err = q.checkMeta(colMeta(col))
	return &clone
}
func (q *UpdateQuery) SetNull(col NullableCol) *UpdateQuery {
	return q.setExpr(colMeta(col), nullValue())
}
func (q *UpdateQuery) SetJSON[T any](col JSONCol[T], val T) *UpdateQuery {
	return q.setVal(col.meta, NewJSON(val))
}
func (q *UpdateQuery) SetExpr[V any](col WritableCol[V], expr Expr[V]) *UpdateQuery {
	return q.setExpr(colMeta(col), expr)
}
func (q *UpdateQuery) From(source TableSource) *UpdateQuery {
	return with(q, func(clone *UpdateQuery) { clone.from = normalizeSource(source) })
}
func (q *UpdateQuery) join(kind string, source TableSource, on BoolExpr) *UpdateQuery {
	return with(q, func(clone *UpdateQuery) {
		clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind, normalizeSource(source), on})
	})
}
func (q *UpdateQuery) Join(source TableSource, on BoolExpr) *UpdateQuery {
	return q.join("JOIN", source, on)
}
func (q *UpdateQuery) LeftJoin(source TableSource, on BoolExpr) *UpdateQuery {
	return q.join("LEFT JOIN", source, on)
}
func (q *UpdateQuery) Where(conds ...BoolExpr) *UpdateQuery {
	return with(q, func(clone *UpdateQuery) { clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds)) })
}
func (q *UpdateQuery) OrWhere(conds ...BoolExpr) *UpdateQuery {
	return with(q, func(clone *UpdateQuery) { clone.where = combineCond(" OR ", q.where, joinConditions(" OR ", conds)) })
}
func (q *UpdateQuery) WhereIf(ok bool, conds ...BoolExpr) *UpdateQuery {
	clone := *q
	if ok {
		clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds))
	}
	return &clone
}
func (q *UpdateQuery) AllowGlobal() *UpdateQuery {
	return with(q, func(clone *UpdateQuery) { clone.allowGlobal = true })
}
func (q *UpdateQuery) AllowEmptySet() *UpdateQuery {
	return with(q, func(clone *UpdateQuery) { clone.allowEmptySet = true })
}
func (q *UpdateQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *UpdateQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }
func (q *UpdateQuery) writeChunks() ([]ast.Node, error) {
	if q.err != nil {
		return nil, q.err
	}
	if q.setLen == 0 && q.allowEmptySet {
		return nil, nil
	}
	return []ast.Node{q}, nil
}
func (q *UpdateQuery) registerTables(w *ast.Writer) {
	registerWriteTables(w, q.table, q.from, q.joins)
}
func (q *UpdateQuery) AppendSQL(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	if q.table == nil {
		return fmt.Errorf("deform: UPDATE requires a target table")
	}
	if q.setLen == 0 {
		return ErrEmptyUpdateSet
	}
	if isNoOp(q.where) && !q.allowGlobal {
		return ErrUnsafeMissingWhere
	}
	for _, join := range q.joins {
		if join.source == nil {
			return fmt.Errorf("deform: JOIN requires a table source")
		}
	}
	scope := w.PushScope()
	w.Check(appendCTEs(w, q.ctes()))
	q.registerTables(w)
	mysql := w.Dialect().Name() == "mysql"
	multi := q.from != nil || len(q.joins) > 0
	w.WriteString("UPDATE ")
	w.Check(q.table.AppendTableSQL(w))
	if mysql {
		if q.from != nil {
			w.WriteString(", ")
			w.Check(q.from.AppendTableSQL(w))
		}
		w.Check(appendWriteJoins(w, q.joins))
	}
	w.WriteString(" SET ")
	w.Check(appendSetLinks(w, q.head, q.setLen, mysql && multi, false))
	where := q.where
	if !mysql {
		if q.from != nil {
			w.WriteString(" FROM ")
			w.Check(q.from.AppendTableSQL(w))
			w.Check(appendWriteJoins(w, q.joins))
		} else if len(q.joins) > 0 {
			// A first inner join becomes the FROM source and its ON predicate becomes WHERE.
			first := q.joins[0]
			if first.kind != "JOIN" {
				w.PopScope(scope)
				return ErrUnsupportedByDialect
			}
			w.WriteString(" FROM ")
			w.Check(first.source.AppendTableSQL(w))
			w.Check(appendWriteJoins(w, q.joins[1:]))
			where = And(first.on, where)
		}
	}
	err := appendWriteWhere(w, where)
	w.PopScope(scope)
	return err
}

// DeleteQuery requires an effective WHERE unless AllowGlobal is set.
type DeleteQuery struct {
	writeBase
	using       TableSource
	joins       []selectJoin
	where       BoolExpr
	allowGlobal bool
}

func (c *Client) Delete(table TableSource) *DeleteQuery {
	return &DeleteQuery{writeBase: writeBase{client: c, table: normalizeSource(table)}}
}
func (*DeleteQuery) writeOp() OperationKind { return OpDelete }
func (q *DeleteQuery) Using(source TableSource) *DeleteQuery {
	return with(q, func(clone *DeleteQuery) { clone.using = normalizeSource(source) })
}
func (q *DeleteQuery) join(kind string, source TableSource, on BoolExpr) *DeleteQuery {
	return with(q, func(clone *DeleteQuery) {
		clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind, normalizeSource(source), on})
	})
}
func (q *DeleteQuery) Join(source TableSource, on BoolExpr) *DeleteQuery {
	return q.join("JOIN", source, on)
}
func (q *DeleteQuery) LeftJoin(source TableSource, on BoolExpr) *DeleteQuery {
	return q.join("LEFT JOIN", source, on)
}
func (q *DeleteQuery) Where(conds ...BoolExpr) *DeleteQuery {
	return with(q, func(clone *DeleteQuery) { clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds)) })
}
func (q *DeleteQuery) OrWhere(conds ...BoolExpr) *DeleteQuery {
	return with(q, func(clone *DeleteQuery) { clone.where = combineCond(" OR ", q.where, joinConditions(" OR ", conds)) })
}
func (q *DeleteQuery) WhereIf(ok bool, conds ...BoolExpr) *DeleteQuery {
	clone := *q
	if ok {
		clone.where = combineCond(" AND ", q.where, joinConditions(" AND ", conds))
	}
	return &clone
}
func (q *DeleteQuery) AllowGlobal() *DeleteQuery {
	return with(q, func(clone *DeleteQuery) { clone.allowGlobal = true })
}
func (q *DeleteQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *DeleteQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }
func (q *DeleteQuery) writeChunks() ([]ast.Node, error) {
	if q.err != nil {
		return nil, q.err
	}
	return []ast.Node{q}, nil
}
func (q *DeleteQuery) registerTables(w *ast.Writer) {
	registerWriteTables(w, q.table, q.using, q.joins)
}
func (q *DeleteQuery) AppendSQL(w *ast.Writer) error {
	if q.err != nil {
		return q.err
	}
	if q.table == nil {
		return fmt.Errorf("deform: DELETE requires a target table")
	}
	if isNoOp(q.where) && !q.allowGlobal {
		return ErrUnsafeMissingWhere
	}
	for _, join := range q.joins {
		if join.source == nil {
			return fmt.Errorf("deform: JOIN requires a table source")
		}
	}
	multi := q.using != nil || len(q.joins) > 0
	if multi && !w.Dialect().SupportsDeleteUsing() {
		return ErrUnsupportedByDialect
	}
	scope := w.PushScope()
	w.Check(appendCTEs(w, q.ctes()))
	q.registerTables(w)
	mysql := w.Dialect().Name() == "mysql"
	w.WriteString("DELETE ")
	if mysql && multi {
		ident := q.table.TableAST()
		if ident.Alias != "" {
			w.Dialect().WriteIdent(w, ident.Alias)
		} else {
			schema, name := w.Dialect().TableQualifier(w.ResolveTableSchema(ident), ident.Name)
			if schema != "" {
				w.Dialect().WriteIdent(w, schema)
				w.WriteByte('.')
			}
			w.Dialect().WriteIdent(w, name)
		}
		w.WriteByte(' ')
	}
	w.WriteString("FROM ")
	w.Check(q.table.AppendTableSQL(w))
	if q.using != nil {
		if mysql {
			w.WriteString(", ")
		} else {
			w.WriteString(" USING ")
		}
		w.Check(q.using.AppendTableSQL(w))
	}
	where := q.where
	if !mysql && q.using == nil && len(q.joins) > 0 {
		first := q.joins[0]
		if first.kind != "JOIN" {
			w.PopScope(scope)
			return ErrUnsupportedByDialect
		}
		w.WriteString(" USING ")
		w.Check(first.source.AppendTableSQL(w))
		w.Check(appendWriteJoins(w, q.joins[1:]))
		where = And(first.on, where)
	} else {
		w.Check(appendWriteJoins(w, q.joins))
	}
	err := appendWriteWhere(w, where)
	w.PopScope(scope)
	return err
}
