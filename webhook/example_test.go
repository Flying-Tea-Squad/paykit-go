package webhook_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
)

type exampleWebhookHandler struct{}

func (exampleWebhookHandler) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	return &paykit.Event{
		Provider:      "example",
		Type:          paykit.EventChargeCompleted,
		TransactionID: "txn_123",
		Status:        paykit.StatusSuccess,
		Raw:           json.RawMessage(body),
	}, nil
}

// ExampleReceiver demonstrates mounting Receiver on net/http and dispatching a callback.
func ExampleReceiver() {
	routes := map[string]paykit.WebhookHandler{
		"example": exampleWebhookHandler{},
	}

	eventHandler := func(ctx context.Context, evt *paykit.Event) error {
		fmt.Printf("Received %s event for %s (%s)\n", evt.Provider, evt.TransactionID, evt.Status)
		return nil
	}

	receiver := webhook.NewReceiver(routes, eventHandler, webhook.WithPathPrefix("/webhooks"))

	mux := http.NewServeMux()
	mux.Handle("/webhooks/", receiver)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/example", strings.NewReader(`{"ok":true}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	fmt.Println("HTTP Status:", rec.Code)

	// Output:
	// Received example event for txn_123 (success)
	// HTTP Status: 200
}

// ExampleReceiver_options demonstrates configuring Receiver with functional options.
func ExampleReceiver_options() {
	routes := map[string]paykit.WebhookHandler{
		"example": exampleWebhookHandler{},
	}

	eventHandler := func(ctx context.Context, evt *paykit.Event) error {
		return nil
	}

	receiver := webhook.NewReceiver(
		routes,
		eventHandler,
		webhook.WithPathPrefix("/api/v1/callbacks"),
		webhook.WithMaxBodyBytes(512*1024),
	)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/callbacks/example", strings.NewReader(`{"ok":true}`))
	rec := httptest.NewRecorder()
	receiver.ServeHTTP(rec, req)

	fmt.Println("HTTP Status:", rec.Code)

	// Output:
	// HTTP Status: 200
}
