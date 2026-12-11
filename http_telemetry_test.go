package paykit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestHTTPClientEmitsOpenTelemetrySpansAndMetrics(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tracerProvider := trace.NewTracerProvider(trace.WithSpanProcessor(recorder))
	previousTracerProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(tracerProvider)
	defer func() {
		otel.SetTracerProvider(previousTracerProvider)
		_ = tracerProvider.Shutdown(context.Background())
	}()

	reader := sdkmetric.NewManualReader()
	meterProvider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previousMeterProvider := otel.GetMeterProvider()
	otel.SetMeterProvider(meterProvider)
	defer func() {
		otel.SetMeterProvider(previousMeterProvider)
		_ = meterProvider.Shutdown(context.Background())
	}()
	previousPropagator := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer otel.SetTextMapPropagator(previousPropagator)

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
		RetryBaseDelay: time.Nanosecond,
		MaxAttempts:    2,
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

	spans := recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("expected 2 attempt spans, got %d", len(spans))
	}
	for i, span := range spans {
		attrs := make(map[attribute.Key]string)
		intAttrs := make(map[attribute.Key]int64)
		for _, item := range span.Attributes() {
			if item.Value.Type() == attribute.STRING {
				attrs[item.Key] = item.Value.AsString()
			}
			if item.Value.Type() == attribute.INT64 {
				intAttrs[item.Key] = item.Value.AsInt64()
			}
		}
		if attrs["http.method"] != http.MethodGet || attrs["payment.provider"] == "" {
			t.Errorf("span %d missing request attributes: %v", i, span.Attributes())
		}
		if intAttrs["http.attempt"] != int64(i+1) {
			t.Errorf("span %d has attempt=%d", i, intAttrs["http.attempt"])
		}
		wantStatus := int64(http.StatusServiceUnavailable)
		if i == 1 {
			wantStatus = http.StatusOK
		}
		if intAttrs["http.status_code"] != wantStatus {
			t.Errorf("span %d status=%d want %d", i, intAttrs["http.status_code"], wantStatus)
		}
		if i == 0 && span.Status().Code.String() != "Error" {
			t.Errorf("503 span status=%v", span.Status())
		}
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &metrics); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	var foundRequestCount bool
	var foundDuration bool
	for _, scope := range metrics.ScopeMetrics {
		for _, item := range scope.Metrics {
			if item.Name != "paykit.http.client.requests" {
				if item.Name == "paykit.http.client.duration" {
					foundDuration = true
				}
				continue
			}
			foundRequestCount = true
			data, ok := item.Data.(metricdata.Sum[int64])
			var requestCount int64
			if ok {
				for _, point := range data.DataPoints {
					requestCount += point.Value
				}
			}
			if !ok || requestCount != 2 {
				t.Errorf("unexpected request counter data: %#v", item.Data)
			}
		}
	}
	if !foundRequestCount {
		t.Fatal("HTTP request counter was not recorded")
	}
	if !foundDuration {
		t.Fatal("HTTP duration histogram was not recorded")
	}
}
