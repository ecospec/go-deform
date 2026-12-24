// Package dialect names the data a database dialect consists of.
package dialect

import "github.com/ecospec/go-deform/internal/ir"

// Dialect is the data of one database: statement forms, functions, types, limits, quoting.
// The packages dialect/postgres, dialect/mysql and dialect/sqlite make it. Its method Name tells which one it is.
type Dialect = *ir.Dialect
