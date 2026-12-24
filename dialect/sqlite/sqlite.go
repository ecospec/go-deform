// Package sqlite is the SQLite dialect. Identifiers are quoted with backquotes: SQLite reads an
// unknown name in double quotes as a string.
package sqlite

import (
	"fmt"
	"reflect"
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
	// SchemaAsAttached writes schema.table, where schema is an attached database.
	SchemaAsAttached
)

// timeLayout is the text of a time.Time, always written in UTC and without an offset, because CURRENT_TIMESTAMP writes
// none: equal times must be equal text. The date functions of SQLite read it, and the order of the text is the order
// of the times. It does not depend on the options of the driver.
const timeLayout = "2006-01-02 15:04:05.999999999"

// New gives the SQLite dialect.
func New(opts ...Option) dialect.Dialect {
	d := &ir.Dialect{
		DB:         ir.SQLite,
		Forms:      forms.SQLite(),
		Spellings:  forms.SQLiteSpellings(),
		Limits:     ir.Limits{Params: 32766},
		Quote:      '`',
		SchemaMode: ir.SchemaIgnore,
		Caps:       ir.Capabilities{MaxParams: 32766, Returning: true, Filter: true, UpsertAlias: true},
		Types: map[reflect.Type]*ir.TypeRecord{
			reflect.TypeFor[time.Time](): {
				Go:     reflect.TypeFor[time.Time](),
				Names:  [3]string{2: "TEXT"},
				Kind:   ir.KindTime,
				Encode: func(v any) (any, error) { return v.(time.Time).UTC().Format(timeLayout), nil },
			},
		},
	}
	for _, opt := range opts {
		opt(d)
	}
	if d.Min != "" {
		v, ok := driverr.ParseVersion("sqlite", d.Min)
		if !ok || v < 34500 {
			panic(fmt.Errorf("deform: sqlite.WithMinVersion: invalid or below baseline 3.45: %q", d.Min))
		}
	}
	return d
}

// WithSchemaMode chooses what a schema name becomes.
func WithSchemaMode(mode SchemaMode) Option {
	return func(d *ir.Dialect) {
		d.SchemaMode = [...]ir.SchemaMode{ir.SchemaIgnore, ir.SchemaAsAttached}[mode]
	}
}

// WithPreserveTimeArg passes time.Time to the driver unchanged instead of as UTC text. With modernc.org/sqlite put
// _time_format=sqlite&_timezone=UTC into the DSN: without the first the date functions give NULL for what it writes,
// without the second equal times in two zones are different text. Either way it does not equal CURRENT_TIMESTAMP.
func WithPreserveTimeArg() Option {
	return func(d *ir.Dialect) { d.Types[reflect.TypeFor[time.Time]()].Encode = nil }
}

// WithMinVersion makes ToSQL refuse phrases that library version v does not have; without it nothing is checked.
// New panics if v is not a version or is below 3.45, the oldest version the library knows.
func WithMinVersion(v string) Option { return func(d *ir.Dialect) { d.Min = v } }
