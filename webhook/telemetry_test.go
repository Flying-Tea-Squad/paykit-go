package webhook_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

type recordedSpan struct {
	Name       string
	Kind       trace.SpanKind
	Parent     trace.SpanContext
	Context    trace.SpanContext
	Attributes []attribute.KeyValue
	Errors     []error
	StatusCode codes.Code
	StatusDesc string
}

type recordingTracerProvider struct {
	tracenoop.TracerProvider
	mu      sync.Mutex
	spans   []*recordedSpan
	nextSeq atomic.Uint64
}

func (p *recordingTracerProvider) Tracer(name string, opts ...trace.TracerOption) trace.Tracer {
	return &recordingTracer{provider: p}
}

func (p *recordingTracerProvider) Ended() []*recordedSpan {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*recordedSpan, len(p.spans))
	copy(out, p.spans)
	return out
}

type recordingTracer struct {
	tracenoop.Tracer
	provider *recordingTracerProvider
}

func (t *recordingTracer) Start(ctx context.Context, spanName string, opts ...trace.SpanStartOption) (context.Context, trace.Span) {
	cfg := trace.NewSpanStartConfig(opts...)
	parent := trace.SpanContextFromContext(ctx)

	seq := t.provider.nextSeq.Add(1)
	traceID := parent.TraceID()
	if !traceID.IsValid() {
		binary.BigEndian.PutUint64(traceID[8:], seq)
	}
	var spanID trace.SpanID
	binary.BigEndian.PutUint64(spanID[:], seq)

	sc := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    traceID,
		SpanID:     spanID,
		TraceFlags: trace.FlagsSampled,
	})

	rs := &recordingSpan{
		provider: t.provider,
		data: recordedSpan{
			Name:    spanName,
			Kind:    cfg.SpanKind(),
			Parent:  parent,
			Context: sc,
		},
	}
	return trace.ContextWithSpan(ctx, rs), rs
}

type recordingSpan struct {
	tracenoop.Span
	provider *recordingTracerProvider
	mu       sync.Mutex
	data     recordedSpan
	ended    bool
}

func (s *recordingSpan) SpanContext() trace.SpanContext {
	return s.data.Context
}

func (s *recordingSpan) IsRecording() bool {
	return true
}

func (s *recordingSpan) SetAttributes(kv ...attribute.KeyValue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Attributes = append(s.data.Attributes, kv...)
}

func (s *recordingSpan) RecordError(err error, opts ...trace.EventOption) {
	if err == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Errors = append(s.data.Errors, err)
}

func (s *recordingSpan) SetStatus(code codes.Code, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.StatusCode = code
	s.data.StatusDesc = description
}

func (s *recordingSpan) End(opts ...trace.SpanEndOption) {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	snapshot := recordedSpan{
		Name:       s.data.Name,
		Kind:       s.data.Kind,
		Parent:     s.data.Parent,
		Context:    s.data.Context,
		Attributes: append([]attribute.KeyValue(nil), s.data.Attributes...),
		Errors:     append([]error(nil), s.data.Errors...),
		StatusCode: s.data.StatusCode,
		StatusDesc: s.data.StatusDesc,
	}
	s.mu.Unlock()

	s.provider.mu.Lock()
	s.provider.spans = append(s.provider.spans, &snapshot)
	s.provider.mu.Unlock()
}

type int64Point struct {
	Value int64
	Attrs []attribute.KeyValue
}

type float64Point struct {
	Value float64
	Attrs []attribute.KeyValue
}

type recordingMeterProvider struct {
	metricnoop.MeterProvider
	mu         sync.Mutex
	counters   map[string][]int64Point
	histograms map[string][]float64Point
}

func newRecordingMeterProvider() *recordingMeterProvider {
	return &recordingMeterProvider{
		counters:   make(map[string][]int64Point),
		histograms: make(map[string][]float64Point),
	}
}

func (p *recordingMeterProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return &recordingMeter{provider: p}
}

func (p *recordingMeterProvider) CounterPoints(name string) ([]int64Point, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pts, ok := p.counters[name]
	if !ok {
		return nil, false
	}
	out := make([]int64Point, len(pts))
	copy(out, pts)
	return out, true
}

func (p *recordingMeterProvider) HistogramPoints(name string) ([]float64Point, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	pts, ok := p.histograms[name]
	if !ok {
		return nil, false
	}
	out := make([]float64Point, len(pts))
	copy(out, pts)
	return out, true
}

type recordingMeter struct {
	metricnoop.Meter
	provider *recordingMeterProvider
}

func (m *recordingMeter) Int64Counter(name string, opts ...metric.Int64CounterOption) (metric.Int64Counter, error) {
	return &recordingInt64Counter{provider: m.provider, name: name}, nil
}

func (m *recordingMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	return &recordingFloat64Histogram{provider: m.provider, name: name}, nil
}

type recordingInt64Counter struct {
	metricnoop.Int64Counter
	provider *recordingMeterProvider
	name     string
}

func (c *recordingInt64Counter) Add(ctx context.Context, incr int64, opts ...metric.AddOption) {
	cfg := metric.NewAddConfig(opts)
	attrSet := cfg.Attributes()
	c.provider.mu.Lock()
	defer c.provider.mu.Unlock()
	c.provider.counters[c.name] = append(c.provider.counters[c.name], int64Point{
		Value: incr,
		Attrs: attrSet.ToSlice(),
	})
}

type recordingFloat64Histogram struct {
	metricnoop.Float64Histogram
	provider *recordingMeterProvider
	name     string
}

func (h *recordingFloat64Histogram) Record(ctx context.Context, incr float64, opts ...metric.RecordOption) {
	cfg := metric.NewRecordConfig(opts)
	attrSet := cfg.Attributes()
	h.provider.mu.Lock()
	defer h.provider.mu.Unlock()
	h.provider.histograms[h.name] = append(h.provider.histograms[h.name], float64Point{
		Value: incr,
		Attrs: attrSet.ToSlice(),
	})
}

type telemetryWebhookHandler struct {
	err error
}

func (h telemetryWebhookHandler) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	_, _ = io.ReadAll(r.Body)
	if h.err != nil {
		return nil, h.err
	}
	return &paykit.Event{Type: paykit.EventChargeCompleted}, nil
}

func stringAttrMap(attrs []attribute.KeyValue) map[attribute.Key]string {
	out := make(map[attribute.Key]string)
	for _, item := range attrs {
		if item.Value.Type() == attribute.STRING {
			out[item.Key] = item.Value.AsString()
		}
	}
	return out
}

func assertWebhookMetrics(t *testing.T, mp *recordingMeterProvider, wantProvider, wantOutcome string) {
	t.Helper()

	reqPoints, ok := mp.CounterPoints("paykit.webhook.requests")
	if !ok {
		t.Fatal("paykit.webhook.requests counter was not recorded")
	}
	if len(reqPoints) != 1 || reqPoints[0].Value != 1 {
		t.Fatalf("expected 1 counter point with value 1, got %#v", reqPoints)
	}
	reqAttrs := stringAttrMap(reqPoints[0].Attrs)
	if reqAttrs["webhook.provider"] != wantProvider || reqAttrs["webhook.outcome"] != wantOutcome {
		t.Fatalf("unexpected counter attributes: got %v, want provider=%q outcome=%q", reqAttrs, wantProvider, wantOutcome)
	}

	durPoints, ok := mp.HistogramPoints("paykit.webhook.duration")
	if !ok {
		t.Fatal("paykit.webhook.duration histogram was not recorded")
	}
	if len(durPoints) != 1 {
		t.Fatalf("expected 1 duration histogram point, got %d", len(durPoints))
	}
	durAttrs := stringAttrMap(durPoints[0].Attrs)
	if durAttrs["webhook.provider"] != wantProvider || durAttrs["webhook.outcome"] != wantOutcome {
		t.Fatalf("unexpected histogram attributes: got %v, want provider=%q outcome=%q", durAttrs, wantProvider, wantOutcome)
	}
}

func TestWebhookReceiverEmitsTelemetryAndPropagatesContext(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	var eventContext context.Context
	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{}},
		func(ctx context.Context, _ *paykit.Event) error {
			eventContext = ctx
			return nil
		},
		webhook.WithTracerProvider(tp),
		webhook.WithMeterProvider(mp),
		webhook.WithPropagators(propagation.TraceContext{}),
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{}`))
	req.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200 response, got %d: %s", resp.Code, resp.Body.String())
	}
	eventSpanCtx := trace.SpanContextFromContext(eventContext)
	if !eventSpanCtx.IsValid() {
		t.Fatal("event handler did not receive the webhook span context")
	}

	spans := tp.Ended()
	if len(spans) != 1 || spans[0].Name != "webhook.process" {
		t.Fatalf("expected one webhook.process span, got %#v", spans)
	}
	if eventSpanCtx.SpanID() != spans[0].Context.SpanID() || eventSpanCtx.TraceID() != spans[0].Context.TraceID() {
		t.Fatalf("event handler span context = %s/%s, want child span %s/%s",
			eventSpanCtx.TraceID(), eventSpanCtx.SpanID(),
			spans[0].Context.TraceID(), spans[0].Context.SpanID())
	}
	if spans[0].Kind != trace.SpanKindServer {
		t.Errorf("expected SpanKindServer, got %v", spans[0].Kind)
	}
	if got := spans[0].Parent.TraceID().String(); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("webhook span did not continue incoming trace: got parent trace %q", got)
	}
	if spans[0].StatusCode != codes.Unset {
		t.Errorf("expected StatusCode=Unset on 200 OK, got %v", spans[0].StatusCode)
	}
	attrs := stringAttrMap(spans[0].Attributes)
	if attrs["webhook.provider"] != "example" || attrs["webhook.event_type"] != paykit.EventChargeCompleted.String() {
		t.Fatalf("unexpected webhook span attributes: %v", spans[0].Attributes)
	}

	assertWebhookMetrics(t, mp, "example", "success")
}

func TestWebhookReceiverUnregisteredProviderNormalizesMetricAttribute(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{}},
		nil,
		webhook.WithTracerProvider(tp),
		webhook.WithMeterProvider(mp),
		webhook.WithPropagators(propagation.TraceContext{}),
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/unregistered-path", strings.NewReader(`{}`))
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusNotFound {
		t.Fatalf("expected 404 response, got %d: %s", resp.Code, resp.Body.String())
	}

	spans := tp.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].StatusCode != codes.Error {
		t.Errorf("expected StatusCode=Error on 404, got %v", spans[0].StatusCode)
	}

	assertWebhookMetrics(t, mp, "unknown", "error")
}

func TestWebhookReceiverRecordsParseAndVerifyError(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	verifyErr := errors.New("invalid signature")
	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{err: verifyErr}},
		nil,
		webhook.WithTracerProvider(tp),
		webhook.WithMeterProvider(mp),
		webhook.WithPropagators(propagation.TraceContext{}),
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{}`))
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 response, got %d: %s", resp.Code, resp.Body.String())
	}

	spans := tp.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].StatusCode != codes.Error {
		t.Errorf("expected StatusCode=Error, got %v", spans[0].StatusCode)
	}
	if len(spans[0].Errors) != 1 || !errors.Is(spans[0].Errors[0], verifyErr) {
		t.Errorf("expected span.RecordError with verifyErr, got %v", spans[0].Errors)
	}

	assertWebhookMetrics(t, mp, "example", "error")
}

func TestWebhookReceiverRecordsEventHandlerError(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	handlerErr := errors.New("database unavailable")
	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{}},
		func(ctx context.Context, _ *paykit.Event) error {
			return handlerErr
		},
		webhook.WithTracerProvider(tp),
		webhook.WithMeterProvider(mp),
		webhook.WithPropagators(propagation.TraceContext{}),
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{}`))
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 response, got %d: %s", resp.Code, resp.Body.String())
	}

	spans := tp.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].StatusCode != codes.Error {
		t.Errorf("expected StatusCode=Error, got %v", spans[0].StatusCode)
	}
	if len(spans[0].Errors) != 1 || !errors.Is(spans[0].Errors[0], handlerErr) {
		t.Errorf("expected span.RecordError with handlerErr, got %v", spans[0].Errors)
	}

	assertWebhookMetrics(t, mp, "example", "error")
}

func TestWebhookReceiverDefaultNoOpTelemetry(t *testing.T) {
	t.Parallel()

	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{}},
		func(ctx context.Context, _ *paykit.Event) error {
			return nil
		},
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{}`))
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200 response, got %d: %s", resp.Code, resp.Body.String())
	}
}

func TestWebhookReceiverGlobalOpenTelemetryFallback(t *testing.T) {
	prevTP := otel.GetTracerProvider()
	prevMP := otel.GetMeterProvider()
	prevProp := otel.GetTextMapPropagator()
	defer func() {
		otel.SetTracerProvider(prevTP)
		otel.SetMeterProvider(prevMP)
		otel.SetTextMapPropagator(prevProp)
	}()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()
	otel.SetTracerProvider(tp)
	otel.SetMeterProvider(mp)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	var eventContext context.Context
	receiver := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"example": telemetryWebhookHandler{}},
		func(ctx context.Context, _ *paykit.Event) error {
			eventContext = ctx
			return nil
		},
	)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{}`))
	req.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	resp := httptest.NewRecorder()
	receiver.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("expected 200 response, got %d: %s", resp.Code, resp.Body.String())
	}

	spans := tp.Ended()
	if len(spans) != 1 || spans[0].Name != "webhook.process" {
		t.Fatalf("expected one webhook.process span via global fallback, got %#v", spans)
	}
	if got := spans[0].Parent.TraceID().String(); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("webhook span did not continue incoming trace: got parent trace %q", got)
	}
	eventSpanCtx := trace.SpanContextFromContext(eventContext)
	if !eventSpanCtx.IsValid() || eventSpanCtx.SpanID() != spans[0].Context.SpanID() || eventSpanCtx.TraceID() != spans[0].Context.TraceID() {
		t.Fatalf("event handler span context = %s/%s, want child span %s/%s",
			eventSpanCtx.TraceID(), eventSpanCtx.SpanID(),
			spans[0].Context.TraceID(), spans[0].Context.SpanID())
	}

	assertWebhookMetrics(t, mp, "example", "success")
}
