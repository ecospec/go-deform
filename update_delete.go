package deform

import (
	"context"
	"fmt"

	"github.com/go-deform/deform/internal/ast"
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
		if err := join.source.AppendTableSQL(w); err != nil {
			return err
		}
		w.WriteString(" ON ")
		on := join.on
		if isNoOp(on) {
			on = True()
		}
		if err := on.AppendSQL(w); err != nil {
			return err
		}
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
	sets                       []writeAssignment
	from                       TableSource
	joins                      []selectJoin
	where                      BoolExpr
	allowGlobal, allowEmptySet bool
}

func (c *Client) Update(table TableSource) *UpdateQuery {
	return &UpdateQuery{writeBase: c.newWrite(table, OpUpdate)}
}
func (q *UpdateQuery) set(col ColumnRef, expr ast.Node) *UpdateQuery {
	clone := *q
	clone.err = q.checkColumn(col)
	if clone.err == nil {
		clone.sets = append(ast.CloneSlice(q.sets), writeAssignment{col, expr})
	}
	return &clone
}
func (q *UpdateQuery) Set[V any](col WritableCol[V], val V) *UpdateQuery { return q.set(col, Val(val)) }
func (q *UpdateQuery) SetOpt[V any](col WritableCol[V], ptr *V) *UpdateQuery {
	if ptr != nil {
		return q.Set(col, *ptr)
	}
	clone := *q
	clone.err = q.checkColumn(col)
	return &clone
}
func (q *UpdateQuery) SetNull(col NullableCol) *UpdateQuery { return q.set(col, nullValue()) }
func (q *UpdateQuery) SetJSON[T any](col JSONCol[T], val T) *UpdateQuery {
	return q.Set(col, NewJSON(val))
}
func (q *UpdateQuery) SetExpr[V any](col WritableCol[V], expr Expr[V]) *UpdateQuery {
	return q.set(col, expr)
}
func (q *UpdateQuery) From(source TableSource) *UpdateQuery {
	clone := *q
	clone.from = source
	return &clone
}
func (q *UpdateQuery) join(kind string, source TableSource, on BoolExpr) *UpdateQuery {
	clone := *q
	clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind, source, on})
	return &clone
}
func (q *UpdateQuery) Join(source TableSource, on BoolExpr) *UpdateQuery {
	return q.join("JOIN", source, on)
}
func (q *UpdateQuery) LeftJoin(source TableSource, on BoolExpr) *UpdateQuery {
	return q.join("LEFT JOIN", source, on)
}
func (q *UpdateQuery) Where(conds ...BoolExpr) *UpdateQuery {
	clone := *q
	clone.where = And(q.where, And(conds...))
	return &clone
}
func (q *UpdateQuery) OrWhere(conds ...BoolExpr) *UpdateQuery {
	clone := *q
	clone.where = Or(q.where, Or(conds...))
	return &clone
}
func (q *UpdateQuery) WhereIf(ok bool, conds ...BoolExpr) *UpdateQuery {
	clone := *q
	if ok {
		clone.where = And(q.where, And(conds...))
	}
	return &clone
}
func (q *UpdateQuery) AllowGlobal() *UpdateQuery {
	clone := *q
	clone.allowGlobal = true
	return &clone
}
func (q *UpdateQuery) AllowEmptySet() *UpdateQuery {
	clone := *q
	clone.allowEmptySet = true
	return &clone
}
func (q *UpdateQuery) ToSQL() (string, []any, error)            { return compileWrite(q.writeBase, q) }
func (q *UpdateQuery) Exec(ctx context.Context) (Result, error) { return execWrite(ctx, q) }
func (q *UpdateQuery) writeChunks() ([]ast.Node, error) {
	if q.err != nil {
		return nil, q.err
	}
	if len(q.sets) == 0 && q.allowEmptySet {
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
	if len(q.sets) == 0 {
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
	defer w.PushScope()()
	if err := appendCTEs(w, q.ctes); err != nil {
		return err
	}
	q.registerTables(w)
	mysql := w.Dialect().Name() == "mysql"
	multi := q.from != nil || len(q.joins) > 0
	w.WriteString("UPDATE ")
	if err := q.table.AppendTableSQL(w); err != nil {
		return err
	}
	if mysql {
		if q.from != nil {
			w.WriteString(", ")
			if err := q.from.AppendTableSQL(w); err != nil {
				return err
			}
		}
		if err := appendWriteJoins(w, q.joins); err != nil {
			return err
		}
	}
	w.WriteString(" SET ")
	if err := appendAssignments(w, q.sets, mysql && multi, false); err != nil {
		return err
	}
	where := q.where
	if !mysql {
		if q.from != nil {
			w.WriteString(" FROM ")
			if err := q.from.AppendTableSQL(w); err != nil {
				return err
			}
			if err := appendWriteJoins(w, q.joins); err != nil {
				return err
			}
		} else if len(q.joins) > 0 {
			// A first inner join becomes the FROM source and its ON predicate becomes WHERE.
			first := q.joins[0]
			if first.kind != "JOIN" {
				return ErrUnsupportedByDialect
			}
			w.WriteString(" FROM ")
			if err := first.source.AppendTableSQL(w); err != nil {
				return err
			}
			if err := appendWriteJoins(w, q.joins[1:]); err != nil {
				return err
			}
			where = And(first.on, where)
		}
	}
	return appendWriteWhere(w, where)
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
	return &DeleteQuery{writeBase: c.newWrite(table, OpDelete)}
}
func (q *DeleteQuery) Using(source TableSource) *DeleteQuery {
	clone := *q
	clone.using = source
	return &clone
}
func (q *DeleteQuery) join(kind string, source TableSource, on BoolExpr) *DeleteQuery {
	clone := *q
	clone.joins = append(ast.CloneSlice(q.joins), selectJoin{kind, source, on})
	return &clone
}
func (q *DeleteQuery) Join(source TableSource, on BoolExpr) *DeleteQuery {
	return q.join("JOIN", source, on)
}
func (q *DeleteQuery) LeftJoin(source TableSource, on BoolExpr) *DeleteQuery {
	return q.join("LEFT JOIN", source, on)
}
func (q *DeleteQuery) Where(conds ...BoolExpr) *DeleteQuery {
	clone := *q
	clone.where = And(q.where, And(conds...))
	return &clone
}
func (q *DeleteQuery) OrWhere(conds ...BoolExpr) *DeleteQuery {
	clone := *q
	clone.where = Or(q.where, Or(conds...))
	return &clone
}
func (q *DeleteQuery) WhereIf(ok bool, conds ...BoolExpr) *DeleteQuery {
	clone := *q
	if ok {
		clone.where = And(q.where, And(conds...))
	}
	return &clone
}
func (q *DeleteQuery) AllowGlobal() *DeleteQuery {
	clone := *q
	clone.allowGlobal = true
	return &clone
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
	defer w.PushScope()()
	if err := appendCTEs(w, q.ctes); err != nil {
		return err
	}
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
	if err := q.table.AppendTableSQL(w); err != nil {
		return err
	}
	if q.using != nil {
		if mysql {
			w.WriteString(", ")
		} else {
			w.WriteString(" USING ")
		}
		if err := q.using.AppendTableSQL(w); err != nil {
			return err
		}
	}
	where := q.where
	if !mysql && q.using == nil && len(q.joins) > 0 {
		first := q.joins[0]
		if first.kind != "JOIN" {
			return ErrUnsupportedByDialect
		}
		w.WriteString(" USING ")
		if err := first.source.AppendTableSQL(w); err != nil {
			return err
		}
		if err := appendWriteJoins(w, q.joins[1:]); err != nil {
			return err
		}
		where = And(first.on, where)
	} else if err := appendWriteJoins(w, q.joins); err != nil {
		return err
	}
	return appendWriteWhere(w, where)
}
