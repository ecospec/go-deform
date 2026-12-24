# otel API Reference

Import path: `github.com/ecospec/go-deform/otel`

Package deformotel instruments deform operations with OpenTelemetry traces and metrics.

## Types

```go
type Option func(*hook)
```

## Functions and Methods

```go
func NewHook(opts ...Option) Hook
func WithAttributes(attrs ...attribute.KeyValue) Option
func WithDBQueryText(enabled bool) Option
func WithIgnoreErrNoRows(enabled bool) Option
func WithMeterProvider(provider metric.MeterProvider) Option
func WithTracerProvider(provider trace.TracerProvider) Option
```
