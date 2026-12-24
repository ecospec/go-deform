// Package forms holds the pure-Go static statement-form tables, dialect rewrite descriptors,
// and raw SQL allowlist lexer for PostgreSQL, MySQL, and SQLite.
package forms

import "github.com/ecospec/go-deform/internal/ir"

const (
	pool   = ir.InPool
	tx     = ir.InTx
	conn   = ir.InConn
	connTx = ir.InConnTx
	anyP   = ir.InPool | ir.InTx | ir.InConn | ir.InConnTx
	inAnyT = ir.InTx | ir.InConnTx
	noTx   = ir.InPool | ir.InConn
	onlyC  = ir.InConn | ir.InConnTx
)

// FormMap converts a static slice of FormSpecs into the map stored on ir.Dialect.
func FormMap(specs []ir.FormSpec) map[ir.FormID]*ir.Form {
	m := make(map[ir.FormID]*ir.Form, len(specs))
	for i := range specs {
		f := specs[i]
		m[f.ID] = &f
	}
	return m
}
