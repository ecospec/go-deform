# dialect/postgres API Reference

Import path: `github.com/ecospec/go-deform/dialect/postgres`

Package postgres is the PostgreSQL dialect.

## Types

```go
type Option func(*ir.Dialect)
```

## Functions and Methods

```go
func New(opts ...Option) dialect.Dialect
func WithMinVersion(v string) Option
```
