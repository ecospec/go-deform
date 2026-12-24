// Package postgres is the PostgreSQL dialect.
package postgres

import (
	"fmt"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
)

// Option configures the dialect.
type Option func(*ir.Dialect)

// New gives the PostgreSQL dialect.
func New(opts ...Option) dialect.Dialect {
	d := &ir.Dialect{
		DB:         ir.PostgreSQL,
		Forms:      forms.Postgres(),
		Spellings:  forms.PostgresSpellings(),
		Limits:     ir.Limits{Params: 65535, Identifier: 63, IdentifierBytes: true},
		Quote:      '"',
		SchemaMode: ir.SchemaNative,
		Caps:       ir.Capabilities{MaxParams: 65535, Returning: true, Filter: true, RowLocks: true, UpsertAlias: true},
	}
	for _, opt := range opts {
		opt(d)
	}
	if d.Min != "" {
		v, ok := driverr.ParseVersion("postgresql", d.Min)
		if !ok || v < 17 {
			panic(fmt.Errorf("deform: postgres.WithMinVersion: invalid or below baseline 17: %q", d.Min))
		}
	}
	return d
}

// WithMinVersion makes ToSQL refuse phrases that server version v does not have; without it nothing is checked.
// New panics if v is not a version or is below 17, the oldest version the library knows.
func WithMinVersion(v string) Option { return func(d *ir.Dialect) { d.Min = v } }
