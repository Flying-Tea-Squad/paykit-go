package paykit_test

import (
	"context"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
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

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func spanAttrMaps(attrs []attribute.KeyValue) (map[attribute.Key]string, map[attribute.Key]int64) {
	strAttrs := make(map[attribute.Key]string)
	intAttrs := make(map[attribute.Key]int64)
	for _, item := range attrs {
		switch item.Value.Type() {
		case attribute.STRING:
			strAttrs[item.Key] = item.Value.AsString()
		case attribute.INT64:
			intAttrs[item.Key] = item.Value.AsInt64()
		}
	}
	return strAttrs, intAttrs
}

func TestHTTPClientEmitsOpenTelemetrySpansAndMetrics(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	attempts := 0
	var receivedTraceparent string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		receivedTraceparent = r.Header.Get("traceparent")
		if attempts == 1 {
			http.Error(w, "retry", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		RetryBaseDelay:    time.Nanosecond,
		MaxAttempts:       2,
		TracerProvider:    tp,
		MeterProvider:     mp,
		TextMapPropagator: propagation.TraceContext{},
	})
	client.SetTransport(server.Client().Transport)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	_ = resp.Body.Close()
	if receivedTraceparent == "" {
		t.Fatal("HTTP request did not propagate trace context")
	}

	spans := tp.Ended()
	if len(spans) != 2 {
		t.Fatalf("expected 2 attempt spans, got %d", len(spans))
	}
	for i, span := range spans {
		if span.Kind != trace.SpanKindClient {
			t.Errorf("span %d kind=%v, want client", i, span.Kind)
		}
		attrs, intAttrs := spanAttrMaps(span.Attributes)
		if attrs["http.method"] != http.MethodGet || attrs["payment.provider"] == "" {
			t.Errorf("span %d missing request attributes: %v", i, span.Attributes)
		}
		if intAttrs["http.attempt"] != int64(i+1) {
			t.Errorf("span %d has attempt=%d", i, intAttrs["http.attempt"])
		}
		wantStatus := int64(http.StatusServiceUnavailable)
		wantCode := codes.Error
		if i == 1 {
			wantStatus = http.StatusOK
			wantCode = codes.Unset
		}
		if intAttrs["http.status_code"] != wantStatus {
			t.Errorf("span %d status=%d want %d", i, intAttrs["http.status_code"], wantStatus)
		}
		if span.StatusCode != wantCode {
			t.Errorf("span %d StatusCode=%v want %v", i, span.StatusCode, wantCode)
		}
	}

	reqPoints, ok := mp.CounterPoints("paykit.http.client.requests")
	if !ok {
		t.Fatal("HTTP request counter was not recorded")
	}
	var totalCount int64
	for _, pt := range reqPoints {
		totalCount += pt.Value
	}
	if totalCount != 2 {
		t.Fatalf("expected request counter total 2, got %d", totalCount)
	}

	durPoints, ok := mp.HistogramPoints("paykit.http.client.duration")
	if !ok {
		t.Fatal("HTTP duration histogram was not recorded")
	}
	if len(durPoints) != 2 {
		t.Fatalf("expected 2 duration histogram points, got %d", len(durPoints))
	}
	for i, pt := range durPoints {
		if pt.Value < 0 {
			t.Errorf("duration point %d negative: %v", i, pt.Value)
		}
	}
}

func TestHTTPClientMarks4xxSpanAsError(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad request", http.StatusBadRequest)
	}))
	defer server.Close()

	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		MaxAttempts:       1,
		TracerProvider:    tp,
		MeterProvider:     mp,
		TextMapPropagator: propagation.TraceContext{},
	})
	client.SetTransport(server.Client().Transport)

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	_ = resp.Body.Close()

	spans := tp.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	_, intAttrs := spanAttrMaps(spans[0].Attributes)
	if intAttrs["http.status_code"] != http.StatusBadRequest {
		t.Errorf("expected http.status_code=400, got %d", intAttrs["http.status_code"])
	}
	if spans[0].StatusCode != codes.Error {
		t.Errorf("expected 400 span StatusCode=Error, got %v", spans[0].StatusCode)
	}
}

func TestHTTPClientRecordsTransportErrorTelemetry(t *testing.T) {
	t.Parallel()

	tp := &recordingTracerProvider{}
	mp := newRecordingMeterProvider()

	transportErr := errors.New("dial tcp: connection refused")
	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		MaxAttempts:       1,
		TracerProvider:    tp,
		MeterProvider:     mp,
		TextMapPropagator: propagation.TraceContext{},
	})
	client.SetTransport(roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, transportErr
	}))

	req, err := http.NewRequest(http.MethodGet, "https://example.test/charge", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected transport error, got nil")
	}

	spans := tp.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 span, got %d", len(spans))
	}
	if spans[0].StatusCode != codes.Error {
		t.Errorf("expected span StatusCode=Error, got %v", spans[0].StatusCode)
	}
	if len(spans[0].Errors) != 1 || !errors.Is(spans[0].Errors[0], transportErr) {
		t.Errorf("expected span.RecordError with transportErr, got %v", spans[0].Errors)
	}
	_, intAttrs := spanAttrMaps(spans[0].Attributes)
	if _, hasStatus := intAttrs["http.status_code"]; hasStatus {
		t.Errorf("expected no http.status_code attribute on transport error, got %d", intAttrs["http.status_code"])
	}

	reqPoints, ok := mp.CounterPoints("paykit.http.client.requests")
	if !ok || len(reqPoints) != 1 || reqPoints[0].Value != 1 {
		t.Fatalf("unexpected request counter points: %#v (ok=%v)", reqPoints, ok)
	}
	_, metricInts := spanAttrMaps(reqPoints[0].Attrs)
	if _, hasStatus := metricInts["http.status_code"]; hasStatus {
		t.Errorf("expected no http.status_code on counter metric for transport error, got %d", metricInts["http.status_code"])
	}

	durPoints, ok := mp.HistogramPoints("paykit.http.client.duration")
	if !ok || len(durPoints) != 1 {
		t.Fatalf("expected 1 duration histogram point, got %#v (ok=%v)", durPoints, ok)
	}
}

func TestHTTPClientDefaultNoOpTelemetry(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		MaxAttempts: 1,
	})
	client.SetTransport(server.Client().Transport)

	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatalf("Do returned error: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
}
