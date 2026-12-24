# dialect/sqlite API Reference

Import path: `github.com/ecospec/go-deform/dialect/sqlite`

Package sqlite is the SQLite dialect. Identifiers are quoted with backquotes: SQLite reads an
unknown name in double quotes as a string.

## Constants and Variables

```go
const SchemaAsAttached
const SchemaIgnore
```

## Types

```go
type Option func(*ir.Dialect)
type SchemaMode uint8
```

## Functions and Methods

```go
func New(opts ...Option) dialect.Dialect
func WithMinVersion(v string) Option
func WithPreserveTimeArg() Option
func WithSchemaMode(mode SchemaMode) Option
```
