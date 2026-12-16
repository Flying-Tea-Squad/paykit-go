package airtel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

type providerCapturingTransport struct {
	base http.RoundTripper

	mu        sync.Mutex
	paths     []string
	providers []string
	found     []bool
}

func (t *providerCapturingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	provider, ok := paykit.RateLimitProviderFromContext(req.Context())

	t.mu.Lock()
	t.paths = append(t.paths, req.URL.Path)
	t.providers = append(t.providers, provider)
	t.found = append(t.found, ok)
	t.mu.Unlock()

	return t.base.RoundTrip(req)
}

func newRateLimitTestGateway(t *testing.T) (*Gateway, *providerCapturingTransport, *httptest.Server) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/auth/oauth2/token" {
			_, _ = w.Write([]byte(`{"access_token":"tok","token_type":"Bearer","expires_in":3600}`))
			return
		}
		_, _ = w.Write([]byte(`{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"tx-1","status":"TIP","message":"ok"}}}`))
	}))

	capture := &providerCapturingTransport{base: server.Client().Transport}
	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(capture)

	gw, err := New(Config{
		ClientID:        "client-id",
		ClientSecret:    "client-secret",
		BaseURL:         server.URL,
		HTTPClient:      httpClient,
		DisbursementPIN: "1234",
		Country:         "KE",
		Currency:        "KES",
	})
	if err != nil {
		server.Close()
		t.Fatalf("New: %v", err)
	}

	return gw, capture, server
}

func TestOutgoingRequestsTagRateLimitProvider(t *testing.T) {
	t.Parallel()

	gw, capture, server := newRateLimitTestGateway(t)
	defer server.Close()
	ctx := context.Background()

	if _, err := gw.Charge(ctx, &paykit.ChargeRequest{
		Amount:         paykit.NewKES(100),
		Phone:          "0712345678",
		Reference:      "ref-1",
		IdempotencyKey: "idem-1",
	}); err != nil {
		t.Fatalf("Charge: %v", err)
	}
	if _, err := gw.Disburse(ctx, &paykit.DisbursementRequest{
		Amount:         paykit.NewKES(100),
		Phone:          "0712345678",
		Reference:      "ref-2",
		IdempotencyKey: "idem-2",
	}); err != nil {
		t.Fatalf("Disburse: %v", err)
	}
	if _, err := gw.QueryStatus(ctx, &paykit.StatusRequest{TransactionID: "tx-1"}); err != nil {
		t.Fatalf("QueryStatus: %v", err)
	}

	// One OAuth token request plus three API requests.
	if len(capture.providers) != 4 {
		t.Fatalf("expected 4 outgoing requests, got %d (%v)", len(capture.providers), capture.paths)
	}
	for i, provider := range capture.providers {
		if !capture.found[i] || provider != "airtel" {
			t.Errorf("request %d (%s) provider = %q (found=%v), want airtel", i, capture.paths[i], provider, capture.found[i])
		}
	}
}

func TestOutgoingRequestsRespectCallerRateLimitProviderOverride(t *testing.T) {
	t.Parallel()

	gw, capture, server := newRateLimitTestGateway(t)
	defer server.Close()
	ctx := paykit.WithRateLimitProvider(context.Background(), "custom-provider")

	if _, err := gw.Charge(ctx, &paykit.ChargeRequest{
		Amount:         paykit.NewKES(100),
		Phone:          "0712345678",
		Reference:      "ref-1",
		IdempotencyKey: "idem-1",
	}); err != nil {
		t.Fatalf("Charge: %v", err)
	}

	if len(capture.providers) != 2 {
		t.Fatalf("expected 2 outgoing requests, got %d", len(capture.providers))
	}
	for i, provider := range capture.providers {
		if !capture.found[i] || provider != "custom-provider" {
			t.Errorf("request %d (%s) provider = %q (found=%v), want custom-provider", i, capture.paths[i], provider, capture.found[i])
		}
	}
}
