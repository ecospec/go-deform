// Package mysql is the MySQL dialect.
package mysql

import (
	"fmt"
	"time"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
)

// Option configures the dialect.
type Option func(*ir.Dialect)

// SchemaMode says what the schema in a model's tag becomes.
type SchemaMode uint8

const (
	// SchemaIgnore drops the schema of a tag; a schema written in code is an error.
	SchemaIgnore SchemaMode = iota
	// SchemaAsDatabase writes schema.table.
	SchemaAsDatabase
	// SchemaAsPrefix writes schema_table.
	SchemaAsPrefix
)

// New gives the MySQL dialect.
func New(opts ...Option) dialect.Dialect {
	d := &ir.Dialect{
		DB:         ir.MySQL,
		Forms:      forms.MySQL(),
		Spellings:  forms.MySQLSpellings(),
		Limits:     ir.Limits{Params: 65535, Identifier: 64},
		Quote:      '`',
		SchemaMode: ir.SchemaIgnore,
		Caps:       ir.Capabilities{MaxParams: 65535, RowLocks: true, ValuesRow: true, UpsertAlias: true},
		Loc:        time.UTC,
	}
	for _, opt := range opts {
		opt(d)
	}
	if d.Min != "" {
		v, ok := driverr.ParseVersion("mysql", d.Min)
		if !ok || v < 804 {
			panic(fmt.Errorf("deform: mysql.WithMinVersion: invalid or below baseline 8.4: %q", d.Min))
		}
	}
	return d
}

// WithSchemaMode chooses what a schema name becomes.
func WithSchemaMode(mode SchemaMode) Option {
	return func(d *ir.Dialect) {
		d.SchemaMode = [...]ir.SchemaMode{ir.SchemaIgnore, ir.SchemaAsDatabase, ir.SchemaAsPrefix}[mode]
	}
}

// WithLegacyValuesFunc writes VALUES(c) instead of a row alias in ON DUPLICATE KEY UPDATE.
func WithLegacyValuesFunc() Option { return func(d *ir.Dialect) { d.Caps.UpsertAlias = false } }

// WithMinVersion makes ToSQL refuse phrases that server version v does not have; without it nothing is checked.
// New panics if v is not a version or is below 8.4, the oldest version the library knows.
func WithMinVersion(v string) Option { return func(d *ir.Dialect) { d.Min = v } }

// WithLocation sets the wall-clock location used when encoding or decoding MySQL JSON times (nil defaults to time.UTC).
// It replaces the implicit SELECT TIMESTAMP'2000-01-01 00:00:00' driver probe without doing I/O.
func WithLocation(loc *time.Location) Option {
	return func(d *ir.Dialect) {
		if loc == nil {
			loc = time.UTC
		}
		d.Loc = loc
	}
}
