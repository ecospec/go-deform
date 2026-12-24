# dialect/mysql API Reference

Import path: `github.com/ecospec/go-deform/dialect/mysql`

Package mysql is the MySQL dialect.

## Constants and Variables

```go
const SchemaAsDatabase
const SchemaAsPrefix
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
func WithLegacyValuesFunc() Option
func WithLocation(loc *time.Location) Option
func WithMinVersion(v string) Option
func WithSchemaMode(mode SchemaMode) Option
```
