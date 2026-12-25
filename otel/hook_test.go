package deformotel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/dialect/postgres"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

func TestOTelHook_NestedTxSpansAndMetrics(t *testing.T) {
	for _, tt := range []struct {
		name        string
		opts        []Option
		queryText   bool
		noRowsError bool
	}{
		{name: "defaults"},
		{name: "query text enabled", opts: []Option{WithDBQueryText(true)}, queryText: true},
		{name: "explicit defaults", opts: []Option{WithDBQueryText(false), WithIgnoreErrNoRows(true)}},
		{name: "no rows is error", opts: []Option{WithIgnoreErrNoRows(false)}, noRowsError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tp, sr, mp, mr := telemetry(t)
			opts := append([]Option{WithTracerProvider(tp), WithMeterProvider(mp)}, tt.opts...)
			opts = append(opts, WithAttributes(attribute.String("app.component", "repository")))
			db := deform.NewClient(&mockOTelDB{}, postgres.New(), deform.WithHooks(NewHook(opts...)))
			err := db.WithinTx(t.Context(), func(ctx context.Context) error {
				if _, err := db.Delete(otelUsers).Where(otelUsers.ID.Eq(7)).Exec(ctx); err != nil {
					return err
				}
				_, err := db.SelectCol(otelUsers.ID).From(otelUsers).Where(otelUsers.ID.Eq(999)).One(ctx)
				if !errors.Is(err, deform.ErrNoRows) {
					t.Fatalf("One error = %v; want ErrNoRows", err)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			spans := sr.Ended()
			if len(spans) != 3 {
				t.Fatalf("ended spans = %d; want 3", len(spans))
			}
			txSpan := findSpan(t, spans, "DB TX")
			for _, name := range []string{"DELETE auth.users", "SELECT auth.users"} {
				sp := findSpan(t, spans, name)
				if sp.Parent().SpanID() != txSpan.SpanContext().SpanID() || sp.SpanContext().TraceID() != txSpan.SpanContext().TraceID() {
					t.Errorf("%s is not a child of DB TX", name)
				}
				attrs := attribute.NewSet(sp.Attributes()...)
				checkAttr(t, attrs, "db.namespace", "auth")
				checkAttr(t, attrs, "db.collection.name", "users")
				query, present := attrs.Value("db.query.text")
				if present != tt.queryText || (present && query.AsString() == "") {
					t.Errorf("query text = %v, present = %v; enabled = %v", query, present, tt.queryText)
				}
			}
			for _, sp := range spans {
				if sp.SpanKind() != trace.SpanKindClient || sp.EndTime().Before(sp.StartTime()) {
					t.Errorf("invalid span kind or lifetime: %s", sp.Name())
				}
				attrs := attribute.NewSet(sp.Attributes()...)
				checkAttr(t, attrs, "db.system.name", "postgresql")
				checkAttr(t, attrs, "app.component", "repository")
			}
			checkSpanError(t, findSpan(t, spans, "SELECT auth.users"), deform.ErrNoRows, tt.noRowsError)
			checkSpanError(t, txSpan, nil, false)
			checkSpanError(t, findSpan(t, spans, "DELETE auth.users"), nil, false)
			hist := histogram(t, mr)
			if len(hist.DataPoints) != 3 {
				t.Fatalf("histogram datapoints = %d; want 3", len(hist.DataPoints))
			}
			for _, dp := range hist.DataPoints {
				checkAttr(t, dp.Attributes, "db.system.name", "postgresql")
				checkAttr(t, dp.Attributes, "app.component", "repository")
				op, _ := dp.Attributes.Value("db.operation.name")
				name := "DB TX"
				if op.AsString() != "BEGIN" {
					name = op.AsString() + " auth.users"
					checkAttr(t, dp.Attributes, "db.namespace", "auth")
					checkAttr(t, dp.Attributes, "db.collection.name", "users")
				}
				sp := findSpan(t, spans, name)
				checkAttr(t, attribute.NewSet(sp.Attributes()...), "db.operation.name", op.AsString())
				if dp.Count != 1 || dp.Sum < 0 || math.Abs(dp.Sum-sp.EndTime().Sub(sp.StartTime()).Seconds()) > 1e-9 {
					t.Errorf("invalid duration datapoint for %s: %+v", name, dp)
				}
				_, hasError := dp.Attributes.Value("error.type")
				if hasError != (op.AsString() == "SELECT" && tt.noRowsError) {
					t.Errorf("%s metric error.type present = %v", name, hasError)
				}
				if _, ok := dp.Attributes.Value("db.query.text"); ok {
					t.Error("SQL text must not be a metric attribute")
				}
			}
		})
	}
}

func TestOTelHook_SpanNamesAndAttributes(t *testing.T) {
	for _, tt := range []struct {
		info deform.HookInfo
		name string
	}{
		{deform.HookInfo{Operation: deform.OpTxBegin}, "DB TX"},
		{deform.HookInfo{Operation: deform.OpSavepoint, Schema: "auth", Table: "users"}, "DB SAVEPOINT"},
		{deform.HookInfo{Operation: deform.OpSelect, Schema: "auth", Table: "users"}, "SELECT auth.users"},
		{deform.HookInfo{Operation: deform.OpInsert, Table: "users"}, "INSERT users"},
		{deform.HookInfo{Operation: deform.OpUpdate, Schema: "auth"}, "UPDATE"},
		{deform.HookInfo{Operation: deform.OpTxCommit}, "COMMIT"},
		{deform.HookInfo{Operation: deform.OpTxRollback}, "ROLLBACK"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tp, sr, mp, mr := telemetry(t)
			h := NewHook(WithTracerProvider(tp), WithMeterProvider(mp), WithDBQueryText(true))
			tt.info.Dialect = "postgresql"
			ctx, done := h.Before(t.Context(), &tt.info)
			if !trace.SpanFromContext(ctx).IsRecording() {
				t.Fatal("Before did not inject a recording span")
			}
			done(deform.HookResult{})
			sp := findSpan(t, sr.Ended(), tt.name)
			for _, attrs := range []attribute.Set{attribute.NewSet(sp.Attributes()...), histogram(t, mr).DataPoints[0].Attributes} {
				checkAttr(t, attrs, "db.system.name", "postgresql")
				checkAttr(t, attrs, "db.operation.name", string(tt.info.Operation))
				for key, want := range map[attribute.Key]string{"db.namespace": tt.info.Schema, "db.collection.name": tt.info.Table} {
					got, ok := attrs.Value(key)
					if ok != (want != "") || got.AsString() != want {
						t.Errorf("%s = %v, present = %v; want %q", key, got, ok, want)
					}
				}
				if _, ok := attrs.Value("db.query.text"); ok {
					t.Error("empty SQL should not produce db.query.text")
				}
			}
		})
	}
}

type customDBError struct{ code string }

func (e *customDBError) Error() string { return "db err " + e.code }

type sqlStateDBError struct{ state string }

func (e *sqlStateDBError) Error() string    { return "pg err " + e.state }
func (e *sqlStateDBError) SQLState() string { return e.state }

func TestOTelHook_Errors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		err       error
		opts      []Option
		wantError bool
		wantType  string
	}{
		{name: "success"},
		{name: "ordinary error", err: errors.New("custom failure"), wantError: true, wantType: "*errors.errorString"},
		{name: "connection lost string", err: errors.New("invalid connection"), wantError: true, wantType: "deform.ConnectionLost"},
		{name: "wrapped no rows ignored", err: fmt.Errorf("lookup: %w", deform.ErrNoRows)},
		{name: "wrapped no rows flagged", err: fmt.Errorf("lookup: %w", deform.ErrNoRows), opts: []Option{WithIgnoreErrNoRows(false)}, wantError: true, wantType: "deform.ErrNoRows"},
		{name: "deform sentinel reason", err: fmt.Errorf("plan: %w", deform.ErrInconsistentRowRead), wantError: true, wantType: "deform.ErrInconsistentRowRead"},
		{name: "deform place error", err: fmt.Errorf("tx: %w", deform.ErrNoActiveTx), wantError: true, wantType: "deform.ErrNoActiveTx"},
		{name: "server sqlstate code", err: fmt.Errorf("exec: %w", &sqlStateDBError{state: "23505"}), wantError: true, wantType: "23505"},
		{name: "wrapped custom error unwraps root type", err: fmt.Errorf("exec: %w", &customDBError{code: "40P01"}), wantError: true, wantType: "*deformotel.customDBError"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tp, sr, mp, mr := telemetry(t)
			h := NewHook(append([]Option{nil, WithTracerProvider(tp), WithMeterProvider(mp)}, tt.opts...)...)
			_, done := h.Before(t.Context(), &deform.HookInfo{Operation: deform.OpSelect, Dialect: "sqlite"})
			done(deform.HookResult{Err: tt.err})
			sp := findSpan(t, sr.Ended(), "SELECT")
			checkSpanError(t, sp, tt.err, tt.wantError)
			spAttrs := attribute.NewSet(sp.Attributes()...)
			spErrType, spHasErr := spAttrs.Value("error.type")
			if spHasErr != tt.wantError || (spHasErr && spErrType.AsString() != tt.wantType) {
				t.Errorf("span error.type = %v, present = %v; want error = %v (%s)", spErrType, spHasErr, tt.wantError, tt.wantType)
			}
			dp := histogram(t, mr).DataPoints[0]
			got, ok := dp.Attributes.Value("error.type")
			if ok != tt.wantError || (ok && got.AsString() != tt.wantType) {
				t.Errorf("error.type = %v, present = %v; want error = %v (%s)", got, ok, tt.wantError, tt.wantType)
			}
		})
	}
}

func TestOTelHook_IterEarlyBreak(t *testing.T) {
	tp, sr, mp, mr := telemetry(t)
	rows := &mockRows{values: []int64{7, 8, 9}}
	db := deform.NewClient(&mockOTelDB{rows: rows}, postgres.New(), deform.WithHooks(NewHook(WithTracerProvider(tp), WithMeterProvider(mp))))
	seen := 0
	for id, err := range db.SelectCol(otelUsers.ID).From(otelUsers).Iter(t.Context()) {
		if err != nil || id != 7 {
			t.Fatalf("Iter = %d, %v", id, err)
		}
		if len(sr.Started()) != 1 || len(sr.Ended()) != 0 {
			t.Fatal("iterator span must remain open while yielding")
		}
		seen++
		break
	}
	if seen != 1 || rows.index != 1 || rows.closes != 1 || len(sr.Ended()) != 1 {
		t.Fatalf("early break: seen=%d, scanned=%d, closes=%d, ended=%d", seen, rows.index, rows.closes, len(sr.Ended()))
	}
	checkSpanError(t, findSpan(t, sr.Ended(), "SELECT auth.users"), nil, false)
	if dp := histogram(t, mr).DataPoints; len(dp) != 1 || dp[0].Count != 1 {
		t.Fatalf("iterator histogram = %+v", dp)
	}
}

func TestOTelHook_DefaultProvidersAndAttributes(t *testing.T) {
	tp, sr, mp, mr := telemetry(t)
	oldTP, oldMP := otel.GetTracerProvider(), otel.GetMeterProvider()
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	t.Cleanup(func() { otel.SetTracerProvider(oldTP); otel.SetMeterProvider(oldMP) })
	attrs := []attribute.KeyValue{attribute.String("app.component", "repository")}
	opt := WithAttributes(attrs...)
	attrs[0] = attribute.String("app.component", "mutated")
	h := NewHook(opt, WithAttributes(attribute.String("app.name", "test")))
	_, done := h.Before(t.Context(), &deform.HookInfo{Operation: deform.OpSelect})
	done(deform.HookResult{})
	sp := findSpan(t, sr.Ended(), "SELECT")
	for _, attrs := range []attribute.Set{attribute.NewSet(sp.Attributes()...), histogram(t, mr).DataPoints[0].Attributes} {
		checkAttr(t, attrs, "app.component", "repository")
		checkAttr(t, attrs, "app.name", "test")
	}
}

func TestOTelHook_ConcurrentOperations(t *testing.T) {
	tp, sr, mp, mr := telemetry(t)
	h := NewHook(WithTracerProvider(tp), WithMeterProvider(mp), WithAttributes(attribute.String("app.name", "test")))
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			_, done := h.Before(t.Context(), &deform.HookInfo{Operation: deform.OpSelect, Dialect: "postgresql"})
			done(deform.HookResult{})
		})
	}
	wg.Wait()
	if len(sr.Ended()) != 32 {
		t.Fatalf("ended spans = %d; want 32", len(sr.Ended()))
	}
	if dp := histogram(t, mr).DataPoints; len(dp) != 1 || dp[0].Count != 32 {
		t.Fatalf("concurrent operation metrics = %+v", dp)
	}
}

func TestOTelHook_NamedQuerySummary(t *testing.T) {
	tp, sr, mp, mr := telemetry(t)
	db := deform.NewClient(&mockOTelDB{rows: &mockRows{values: []int64{42}}}, postgres.New(), deform.WithHooks(NewHook(WithTracerProvider(tp), WithMeterProvider(mp))))
	if _, err := db.Named("fetch_active_user_id").SelectCol(otelUsers.ID).From(otelUsers).Where(otelUsers.ID.Eq(42)).One(t.Context()); err != nil {
		t.Fatal(err)
	}
	sp := findSpan(t, sr.Ended(), "fetch_active_user_id")
	checkAttr(t, attribute.NewSet(sp.Attributes()...), "db.query.summary", "fetch_active_user_id")
	checkAttr(t, histogram(t, mr).DataPoints[0].Attributes, "db.query.summary", "fetch_active_user_id")
}

func TestOTelHook_MetricInstrumentError(t *testing.T) {
	tp, sr, mp, _ := telemetry(t)
	want := errors.New("histogram unavailable")
	var got error
	oldHandler := otel.GetErrorHandler()
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { got = err }))
	t.Cleanup(func() { otel.SetErrorHandler(oldHandler) })
	h := NewHook(WithTracerProvider(tp), WithMeterProvider(errorMeterProvider{MeterProvider: mp, err: want}))
	if !errors.Is(got, want) {
		t.Fatalf("instrument error = %v; want %v", got, want)
	}
	_, done := h.Before(t.Context(), &deform.HookInfo{Operation: deform.OpSelect})
	done(deform.HookResult{})
	checkSpanError(t, findSpan(t, sr.Ended(), "SELECT"), nil, false)
}

type errorMeterProvider struct {
	metric.MeterProvider
	err error
}

func (p errorMeterProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return errorMeter{Meter: p.MeterProvider.Meter(name, opts...), err: p.err}
}

type errorMeter struct {
	metric.Meter
	err error
}

func (m errorMeter) Float64Histogram(string, ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	return nil, m.err
}

func telemetry(t *testing.T) (*sdktrace.TracerProvider, *tracetest.SpanRecorder, *sdkmetric.MeterProvider, *sdkmetric.ManualReader) {
	t.Helper()
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	mr := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(mr))
	t.Cleanup(func() {
		if err := mp.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
		if err := tp.Shutdown(context.Background()); err != nil {
			t.Error(err)
		}
	})
	return tp, sr, mp, mr
}

func findSpan(t *testing.T, spans []sdktrace.ReadOnlySpan, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	i := slices.IndexFunc(spans, func(sp sdktrace.ReadOnlySpan) bool { return sp.Name() == name })
	if i < 0 {
		t.Fatalf("missing span %q", name)
	}
	return spans[i]
}

func checkAttr(t *testing.T, attrs attribute.Set, key attribute.Key, want string) {
	t.Helper()
	got, ok := attrs.Value(key)
	if !ok || got.AsString() != want {
		t.Errorf("%s = %v, present = %v; want %q", key, got, ok, want)
	}
}

func checkSpanError(t *testing.T, sp sdktrace.ReadOnlySpan, err error, want bool) {
	t.Helper()
	if !want {
		if sp.Status().Code == codes.Error || len(sp.Events()) != 0 {
			t.Errorf("%s unexpectedly marked as error: %+v, %+v", sp.Name(), sp.Status(), sp.Events())
		}
		return
	}
	if sp.Status().Code != codes.Error || sp.Status().Description != err.Error() {
		t.Errorf("%s status = %+v; want Error: %s", sp.Name(), sp.Status(), err)
	}
	if len(sp.Events()) != 1 || sp.Events()[0].Name != "exception" {
		t.Fatalf("error events = %+v; want one exception", sp.Events())
	}
	checkAttr(t, attribute.NewSet(sp.Events()[0].Attributes...), "exception.message", err.Error())
}

func histogram(t *testing.T, mr *sdkmetric.ManualReader) metricdata.Histogram[float64] {
	t.Helper()
	var rm metricdata.ResourceMetrics
	if err := mr.Collect(t.Context(), &rm); err != nil {
		t.Fatal(err)
	}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "db.client.operation.duration" {
				continue
			}
			h, ok := m.Data.(metricdata.Histogram[float64])
			if !ok || m.Unit != "s" || len(h.DataPoints) == 0 {
				t.Fatalf("invalid duration metric: %+v", m)
			}
			return h
		}
	}
	t.Fatal("missing db.client.operation.duration histogram")
	return metricdata.Histogram[float64]{}
}

var otelUsers = deform.NewTable(struct {
	deform.Meta `table:"users" schema:"auth"`
	ID          deform.Col[int64] `db:"id,pk"`
}{})

type mockRows struct {
	values        []int64
	index, closes int
}

func (r *mockRows) Next() bool {
	if r.index == len(r.values) {
		return false
	}
	r.index++
	return true
}
func (r *mockRows) Scan(dest ...any) error {
	v := r.values[r.index-1]
	if sc, ok := dest[0].(sql.Scanner); ok {
		return sc.Scan(v)
	}
	*dest[0].(*int64) = v
	return nil
}
func (r *mockRows) Err() error   { return nil }
func (r *mockRows) Close() error { r.closes++; return nil }

type mockOTelDB struct{ rows *mockRows }

func (*mockOTelDB) ExecContext(context.Context, string, ...any) (deform.Result, error) {
	return mockResult(1), nil
}
func (d *mockOTelDB) QueryContext(context.Context, string, ...any) (deform.Rows, error) {
	if d.rows == nil {
		return &mockRows{}, nil
	}
	return d.rows, nil
}
func (d *mockOTelDB) BeginTx(context.Context, *deform.TxOptions) (deform.TxSession, error) {
	return mockTx{d}, nil
}

type mockTx struct{ *mockOTelDB }

func (mockTx) Commit(context.Context) error   { return nil }
func (mockTx) Rollback(context.Context) error { return nil }

type mockResult int64

func (mockResult) LastInsertId() (int64, error)   { return 0, nil }
func (r mockResult) RowsAffected() (int64, error) { return int64(r), nil }

func TestOTelHook_MapperPanicRecordedOnSpan(t *testing.T) {
	sr := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(sr))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	client := deform.NewClient(&mockOTelDB{rows: &mockRows{values: []int64{1}}}, postgres.New(),
		deform.WithHooks(NewHook(WithTracerProvider(tp))),
	)
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatal("expected mapper panic")
			}
		}()
		_, _ = client.Select(func(r *deform.Row) int64 {
			if r.Get(otelUsers.ID) == 1 {
				panic("otel mapper boom")
			}
			return 0
		}).From(otelUsers).All(t.Context())
	}()

	ended := sr.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	if ended[0].Status().Code != codes.Error || len(ended[0].Events()) == 0 {
		t.Fatalf("expected error status and recorded exception event, got status=%v events=%d", ended[0].Status(), len(ended[0].Events()))
	}
}

func TestOTelHook_ExpectedErrorIgnored(t *testing.T) {
	tp, sr, mp, mr := telemetry(t)
	h := NewHook(WithTracerProvider(tp), WithMeterProvider(mp))
	_, done := h.Before(t.Context(), &deform.HookInfo{Operation: deform.OpTxBegin, Dialect: "sqlite"})
	done(deform.HookResult{Err: errors.New("cannot start a transaction within a transaction"), Expected: true})
	sp := findSpan(t, sr.Ended(), "DB TX")
	checkSpanError(t, sp, nil, false)
	dp := histogram(t, mr).DataPoints[0]
	if _, hasErr := dp.Attributes.Value("error.type"); hasErr {
		t.Fatalf("expected no error.type attribute when HookResult.Expected is true")
	}
}
