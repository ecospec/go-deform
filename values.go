package deform

import (
	"fmt"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
)

type valuesCol struct {
	name           string
	quotedDouble   string
	quotedBacktick string
	sqlType        string
	pgCastType     string
}

type valuesCell struct {
	val    any
	expr   ast.Node
	isExpr bool
	isNull bool
}

func (c valuesCell) appendSQL(w *ast.Writer, sqlType string, castPG bool) error {
	needCast := castPG && sqlType != ""
	if c.isNull {
		w.WriteString("NULL")
		if needCast {
			w.WriteString("::")
			w.WriteString(sqlType)
		}
		return nil
	}
	if !c.isExpr {
		w.AddArg(c.val)
		if needCast {
			w.WriteString("::")
			w.WriteString(sqlType)
		}
		return nil
	}
	if c.expr == nil {
		return fmt.Errorf("deform: VALUES expression cell cannot be nil")
	}
	if needCast {
		w.WriteByte('(')
		w.Check(appendNode(w, c.expr))
		w.WriteString(")::")
		w.WriteString(sqlType)
		return nil
	}
	return appendNode(w, c.expr)
}

// ValuesRowWriter collects one row for deform.Values.
type ValuesRowWriter struct {
	cols  []valuesCol
	cells []valuesCell
	err   error
}

func (w *ValuesRowWriter) put(m *columnMeta, cell valuesCell) {
	if w == nil || w.err != nil {
		return
	}
	if m == nil || m.name == "" {
		w.err = errUninitializedCol
		return
	}
	if m.override != nil {
		w.err = fmt.Errorf("deform: VALUES column %q must be a plain named column", m.name)
		return
	}
	for i, existing := range w.cols {
		if existing.name == m.name {
			w.cells[i] = cell
			return
		}
	}
	w.cols = append(w.cols, valuesCol{
		name:           m.name,
		quotedDouble:   m.quotedDouble,
		quotedBacktick: m.quotedBacktick,
		sqlType:        m.sqlType,
		pgCastType:     m.pgCastType(),
	})
	w.cells = append(w.cells, cell)
}

func (w *ValuesRowWriter) Col[V any](col WritableCol[V], val V) {
	w.put(writableColMeta(col), valuesCell{val: val})
}

func (w *ValuesRowWriter) ColPtr[V any](col NullableTypedCol[V], ptr *V) {
	if ptr == nil {
		w.put(writableColMeta(col), valuesCell{isNull: true})
		return
	}
	w.put(writableColMeta(col), valuesCell{val: *ptr})
}

func (w *ValuesRowWriter) ColNull(col NullableCol) {
	w.put(colMeta(col), valuesCell{isNull: true})
}

func (w *ValuesRowWriter) ColJSON[T any](col JSONCol[T], val T) {
	w.put(col.meta, valuesCell{val: NewJSON(val)})
}

func (w *ValuesRowWriter) ColExpr[V any](col WritableCol[V], expr Expr[V]) {
	if w == nil || w.err != nil {
		return
	}
	unwrapped, err := unwrapExpr(expr)
	if err != nil {
		w.err = err
		return
	}
	w.put(writableColMeta(col), valuesCell{expr: unwrapped, isExpr: true})
}

func (w *ValuesRowWriter) SetErr(err error) {
	if w == nil || err == nil || w.err != nil {
		return
	}
	w.err = err
}

// ValuesSource is a typed derived table built from Go slice rows.
// PostgreSQL emits (VALUES (...)) AS "alias"(...) with first-row ::type casts
// from column db:"...,type:<sqltype>" annotations; MySQL emits VALUES ROW(...);
// SQLite emits (SELECT ? AS "c", ... UNION ALL SELECT ?, ...) AS "alias".
type ValuesSource struct {
	Meta
	alias string
	cols  []valuesCol
	rows  [][]valuesCell
	err   error
}

// Values builds a strongly typed VALUES derived table source from items.
func Values[E any](alias string, items []E, fn func(E, *ValuesRowWriter)) *ValuesSource {
	v := &ValuesSource{
		Meta:  namedQueryMeta(alias),
		alias: alias,
	}
	if err := validateSubIdent(alias, "VALUES alias"); err != nil {
		v.err = err
		return v
	}
	if fn == nil {
		v.err = fmt.Errorf("deform: Values requires a non-nil writer callback")
		return v
	}
	if len(items) == 0 {
		v.err = ErrEmptyValues
		return v
	}
	v.rows = make([][]valuesCell, len(items))
	for i, item := range items {
		w := &ValuesRowWriter{}
		fn(item, w)
		if w.err != nil {
			v.err = fmt.Errorf("deform: Values row %d: %w", i, w.err)
			return v
		}
		if len(w.cols) == 0 {
			v.err = fmt.Errorf("deform: Values row %d wrote no columns", i)
			return v
		}
		if i == 0 {
			v.cols = w.cols
		} else {
			if len(w.cols) != len(v.cols) {
				v.err = fmt.Errorf("deform: Values row %d wrote %d columns, expected %d", i, len(w.cols), len(v.cols))
				return v
			}
			for j, c := range w.cols {
				if c.name != v.cols[j].name {
					v.err = fmt.Errorf("deform: Values row %d column %d is %q, expected %q", i, j, c.name, v.cols[j].name)
					return v
				}
			}
		}
		v.rows[i] = w.cells
	}
	return v
}

func (v *ValuesSource) tableSource() TableSource {
	if v == nil {
		return nil
	}
	return v
}

func (v *ValuesSource) TableAST() ast.TableIdent {
	if v == nil {
		return ast.TableIdent{}
	}
	return v.Meta.TableAST()
}

func (v *ValuesSource) TableHandle() unique.Handle[ast.TableIdent] {
	if v == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return v.Meta.TableHandle()
}

func (v *ValuesSource) lookupColMeta(m *columnMeta) columnMeta {
	if v == nil {
		return columnMeta{override: errorNode{err: fmt.Errorf("deform: nil ValuesSource")}}
	}
	if v.err != nil {
		return columnMeta{override: errorNode{err: v.err}}
	}
	if m == nil || m.name == "" {
		return columnMeta{override: errorNode{err: errUninitializedCol}}
	}
	for _, c := range v.cols {
		if c.name == m.name {
			return columnMeta{
				ident:          v.Meta.TableAST(),
				handle:         v.Meta.TableHandle(),
				name:           c.name,
				quotedDouble:   c.quotedDouble,
				quotedBacktick: c.quotedBacktick,
				sqlType:        c.sqlType,
				defaultPGType:  c.pgCastType,
			}
		}
	}
	return columnMeta{override: errorNode{err: fmt.Errorf("deform: Values %q has no column %q", v.alias, m.name)}}
}

// Col returns a typed non-null column reference bound to this VALUES table source.
func (v *ValuesSource) Col[V any](col WritableCol[V]) Col[V] {
	var out Col[V]
	out.setColumn(v.lookupColMeta(writableColMeta(col)))
	return out
}

// NullCol returns a typed nullable column reference bound to this VALUES table source.
func (v *ValuesSource) NullCol[V any](col NullableTypedCol[V]) NullCol[V] {
	var out NullCol[V]
	out.setColumn(v.lookupColMeta(writableColMeta(col)))
	return out
}

func (v *ValuesSource) AppendTableSQL(w *ast.Writer) error {
	if v == nil {
		return fmt.Errorf("deform: nil ValuesSource")
	}
	if v.err != nil {
		return v.err
	}
	if len(v.rows) == 0 || len(v.cols) == 0 {
		return ErrEmptyValues
	}
	d := w.Dialect().Name()
	switch d {
	case "mysql":
		w.WriteString("(VALUES ")
		for i, row := range v.rows {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteString("ROW(")
			for j, cell := range row {
				if j > 0 {
					w.WriteString(", ")
				}
				w.Check(cell.appendSQL(w, "", false))
			}
			w.WriteByte(')')
		}
		w.WriteString(") AS ")
		w.WriteValidatedIdent(v.alias)
		w.WriteByte('(')
		for i, c := range v.cols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WritePreQuoted(c.name, c.quotedDouble, c.quotedBacktick)
		}
		w.WriteByte(')')
	case "sqlite":
		w.WriteByte('(')
		for i, row := range v.rows {
			if i > 0 {
				w.WriteString(" UNION ALL ")
			}
			w.WriteString("SELECT ")
			for j, cell := range row {
				if j > 0 {
					w.WriteString(", ")
				}
				w.Check(cell.appendSQL(w, "", false))
				if i == 0 {
					w.WriteString(" AS ")
					w.WritePreQuoted(v.cols[j].name, v.cols[j].quotedDouble, v.cols[j].quotedBacktick)
				}
			}
		}
		w.WriteString(") AS ")
		w.WriteValidatedIdent(v.alias)
	default:
		isPG := d == "postgresql"
		w.WriteString("(VALUES ")
		for i, row := range v.rows {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WriteByte('(')
			for j, cell := range row {
				if j > 0 {
					w.WriteString(", ")
				}
				w.Check(cell.appendSQL(w, v.cols[j].pgCastType, isPG && i == 0))
			}
			w.WriteByte(')')
		}
		w.WriteString(") AS ")
		w.WriteValidatedIdent(v.alias)
		w.WriteByte('(')
		for i, c := range v.cols {
			if i > 0 {
				w.WriteString(", ")
			}
			w.WritePreQuoted(c.name, c.quotedDouble, c.quotedBacktick)
		}
		w.WriteByte(')')
	}
	return w.Err()
}
