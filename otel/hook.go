// Package deformotel instruments deform operations with OpenTelemetry traces and metrics.
package deformotel

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ecospec/go-deform"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

const instrumentationName = "github.com/ecospec/go-deform/otel"

type hook struct {
	tracerProvider  trace.TracerProvider
	meterProvider   metric.MeterProvider
	tracer          trace.Tracer
	duration        metric.Float64Histogram
	recordQueryText bool
	ignoreErrNoRows bool
	attributes      []attribute.KeyValue
}

// Option configures an OpenTelemetry hook.
type Option func(*hook)

// WithTracerProvider overrides the global tracer provider. Nil is ignored.
func WithTracerProvider(provider trace.TracerProvider) Option {
	return func(h *hook) {
		if provider != nil {
			h.tracerProvider = provider
		}
	}
}

// WithMeterProvider overrides the global meter provider. Nil is ignored.
func WithMeterProvider(provider metric.MeterProvider) Option {
	return func(h *hook) {
		if provider != nil {
			h.meterProvider = provider
		}
	}
}

// WithDBQueryText enables SQL text on spans. It is disabled by default.
func WithDBQueryText(enabled bool) Option {
	return func(h *hook) { h.recordQueryText = enabled }
}

// WithIgnoreErrNoRows treats deform.ErrNoRows as success when enabled (the default).
func WithIgnoreErrNoRows(enabled bool) Option {
	return func(h *hook) { h.ignoreErrNoRows = enabled }
}

// WithAttributes appends custom attributes to spans and duration metrics.
func WithAttributes(attrs ...attribute.KeyValue) Option {
	attrs = slices.Clone(attrs)
	return func(h *hook) { h.attributes = append(h.attributes, attrs...) }
}

// NewHook uses the global providers unless overridden. Bound SQL arguments are
// never recorded. Failed metrics record the unwrapped root Go error type name for error.type.
func NewHook(opts ...Option) deform.Hook {
	h := &hook{
		tracerProvider:  otel.GetTracerProvider(),
		meterProvider:   otel.GetMeterProvider(),
		ignoreErrNoRows: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	h.tracer = h.tracerProvider.Tracer(instrumentationName)
	var err error
	h.duration, err = h.meterProvider.Meter(instrumentationName).Float64Histogram(
		"db.client.operation.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of database client operations."),
		metric.WithExplicitBucketBoundaries(0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 5, 10),
	)
	if err != nil {
		otel.Handle(err)
		h.duration = noop.Float64Histogram{}
	}
	return h
}

type sentinelEntry struct {
	err  error
	name string
}

// sentinelErrors maps deform's exported sentinel errors (more specific children before broader parents)
// to low-cardinality OpenTelemetry error.type identifiers without leaking unexported wrapper struct names.
var sentinelErrors = []sentinelEntry{
	{deform.ErrNoRows, "deform.ErrNoRows"},
	{deform.ErrMultipleRows, "deform.ErrMultipleRows"},
	{deform.ErrNoExecutor, "deform.ErrNoExecutor"},
	{deform.ErrEmptyValues, "deform.ErrEmptyValues"},
	{deform.ErrEmptyUpdateSet, "deform.ErrEmptyUpdateSet"},
	{deform.ErrUnsafeMissingWhere, "deform.ErrUnsafeMissingWhere"},
	{deform.ErrForeignColumn, "deform.ErrForeignColumn"},
	{deform.ErrNeedsVersion, "deform.ErrNeedsVersion"},
	{deform.ErrUnsupportedByDialect, "deform.ErrUnsupportedByDialect"},
	{deform.ErrInconsistentRowRead, "deform.ErrInconsistentRowRead"},
	{deform.ErrRawArgMismatch, "deform.ErrRawArgMismatch"},
	{deform.ErrStmtClosed, "deform.ErrStmtClosed"},
	{deform.ErrForeignParam, "deform.ErrForeignParam"},
	{deform.ErrDetachedParam, "deform.ErrDetachedParam"},
	{deform.ErrTxClosed, "deform.ErrTxClosed"},
	{deform.ErrTxAborted, "deform.ErrTxAborted"},
	{deform.ErrTxRollbackOnly, "deform.ErrTxRollbackOnly"},
	{deform.ErrTxLost, "deform.ErrTxLost"},
	{deform.ErrNestedTxOptions, "deform.ErrNestedTxOptions"},
	{deform.ErrReadOnlyTx, "deform.ErrReadOnlyTx"},
	{deform.ErrConcurrentTxAccess, "deform.ErrConcurrentTxAccess"},
	{deform.ErrNoActiveTx, "deform.ErrNoActiveTx"},
	{deform.ErrStatementInTx, "deform.ErrStatementInTx"},
	{deform.ErrNeedsConn, "deform.ErrNeedsConn"},
	{deform.ErrWrongPlace, "deform.ErrWrongPlace"},
	{deform.ErrMayBeNull, "deform.ErrMayBeNull"},
	{deform.ErrNotVisible, "deform.ErrNotVisible"},
	{deform.ErrShape, "deform.ErrShape"},
	{deform.ErrEmptyCond, "deform.ErrEmptyCond"},
	{deform.ErrOptionalCond, "deform.ErrOptionalCond"},
	{deform.ErrMissingRequired, "deform.ErrMissingRequired"},
	{deform.ErrDuplicateColumn, "deform.ErrDuplicateColumn"},
	{deform.ErrNotWritable, "deform.ErrNotWritable"},
	{deform.ErrOperandType, "deform.ErrOperandType"},
	{deform.ErrAmbiguousResult, "deform.ErrAmbiguousResult"},
	{deform.ErrTooManyParams, "deform.ErrTooManyParams"},
	{deform.ErrArgsInDDL, "deform.ErrArgsInDDL"},
	{deform.ErrLiteral, "deform.ErrLiteral"},
	{deform.ErrIdentifier, "deform.ErrIdentifier"},
	{deform.ErrBadCursor, "deform.ErrBadCursor"},
	{deform.ErrDefinition, "deform.ErrDefinition"},
	{deform.ErrUnsupportedByDriver, "deform.ErrUnsupportedByDriver"},
	{deform.ErrAfterCommit, "deform.ErrAfterCommit"},
}

func classifyErrorType(err error) string {
	for _, s := range sentinelErrors {
		if errors.Is(err, s.err) {
			return s.name
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "context.DeadlineExceeded"
	}
	if errors.Is(err, context.Canceled) {
		return "context.Canceled"
	}
	if errors.Is(err, driver.ErrBadConn) {
		return "driver.ErrBadConn"
	}
	if dbe, ok := deform.AsDBError(err); ok {
		if dbe.Code != "" {
			return dbe.Code
		}
		if dbe.Kind == deform.ConnectionLost {
			return "deform.ConnectionLost"
		}
	}
	cur := err
	for cur != nil {
		if u, ok := cur.(interface{ Unwrap() error }); ok {
			next := u.Unwrap()
			if next == nil {
				break
			}
			cur = next
			continue
		}
		if u, ok := cur.(interface{ Unwrap() []error }); ok {
			errs := u.Unwrap()
			var first error
			for _, e := range errs {
				if e != nil {
					first = e
					break
				}
			}
			if first == nil {
				break
			}
			cur = first
			continue
		}
		break
	}
	return fmt.Sprintf("%T", cur)
}

func (h *hook) Before(ctx context.Context, info *deform.HookInfo) (context.Context, func(deform.HookResult)) {
	start := time.Now()
	var attrBuf [9]attribute.KeyValue
	attrs := append(attrBuf[:0],
		attribute.String("db.system.name", info.Dialect),
		attribute.String("db.operation.name", string(info.Operation)),
	)
	if info.Schema != "" {
		attrs = append(attrs, attribute.String("db.namespace", info.Schema))
	}
	if info.Table != "" {
		attrs = append(attrs, attribute.String("db.collection.name", info.Table))
	}
	if info.Name != "" {
		attrs = append(attrs, attribute.String("db.query.summary", info.Name))
	}
	attrs = append(attrs, h.attributes...)
	name := string(info.Operation)
	switch info.Operation {
	case deform.OpTxBegin:
		name = "DB TX"
	case deform.OpSavepoint:
		name = "DB SAVEPOINT"
	default:
		if info.Name != "" {
			name = info.Name
		} else if info.Table != "" {
			name += " "
			if info.Schema != "" {
				name += info.Schema + "."
			}
			name += info.Table
		}
	}
	ctx, span := h.tracer.Start(ctx, name, trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...), trace.WithTimestamp(start))
	if h.recordQueryText && info.SQL != "" {
		span.SetAttributes(attribute.String("db.query.text", info.SQL))
	}
	return ctx, func(res deform.HookResult) {
		end := time.Now()
		defer span.End(trace.WithTimestamp(end))
		metricAttrs := attrs
		if res.Err != nil && !res.Expected && !(h.ignoreErrNoRows && errors.Is(res.Err, deform.ErrNoRows)) {
			errAttr := attribute.String("error.type", classifyErrorType(res.Err))
			span.SetAttributes(errAttr)
			span.RecordError(res.Err)
			span.SetStatus(codes.Error, res.Err.Error())
			metricAttrs = append(metricAttrs, errAttr)
		}
		h.duration.Record(ctx, end.Sub(start).Seconds(), metric.WithAttributes(metricAttrs...))
	}
}
