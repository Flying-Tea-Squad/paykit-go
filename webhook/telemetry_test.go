package webhook_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	oteltrace "go.opentelemetry.io/otel/trace"
)

type telemetryWebhookHandler struct{}

func (telemetryWebhookHandler) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	_, _ = io.ReadAll(r.Body)
	return &paykit.Event{Type: paykit.EventChargeCompleted}, nil
}

func TestWebhookReceiverEmitsTelemetryAndPropagatesContext(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tracerProvider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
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
	if !oteltrace.SpanContextFromContext(eventContext).IsValid() {
		t.Fatal("event handler did not receive the webhook span context")
	}

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].Name() != "webhook.process" {
		t.Fatalf("expected one webhook.process span, got %#v", spans)
	}
	if got := spans[0].Parent().TraceID().String(); got != "0123456789abcdef0123456789abcdef" {
		t.Fatalf("webhook span did not continue incoming trace: got parent trace %q", got)
	}
	attrs := make(map[attribute.Key]string)
	for _, item := range spans[0].Attributes() {
		if item.Value.Type() == attribute.STRING {
			attrs[item.Key] = item.Value.AsString()
		}
	}
	if attrs["webhook.provider"] != "example" || attrs["webhook.event_type"] != paykit.EventChargeCompleted.String() {
		t.Fatalf("unexpected webhook span attributes: %v", spans[0].Attributes())
	}

	var metrics metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &metrics); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	for _, scope := range metrics.ScopeMetrics {
		for _, item := range scope.Metrics {
			if item.Name == "paykit.webhook.requests" {
				data, ok := item.Data.(metricdata.Sum[int64])
				if !ok || len(data.DataPoints) != 1 || data.DataPoints[0].Value != 1 {
					t.Fatalf("unexpected webhook counter: %#v", item.Data)
				}
				attrs := data.DataPoints[0].Attributes.ToSlice()
				hasProvider := false
				for _, a := range attrs {
					if a.Key == "webhook.provider" && a.Value.AsString() == "example" {
						hasProvider = true
					}
				}
				if !hasProvider {
					t.Fatalf("missing provider metric attribute: %v", attrs)
				}
			}
			if item.Name == "paykit.webhook.duration" {
				if _, ok := item.Data.(metricdata.Histogram[float64]); !ok {
					t.Fatalf("unexpected duration metric: %T", item.Data)
				}
			}
		}
	}
}
