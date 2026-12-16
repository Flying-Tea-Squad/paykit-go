package pesapal

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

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

func newRateLimitTestClient(t *testing.T) (*Client, *providerCapturingTransport, *httptest.Server) {
	t.Helper()

	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/Auth/RequestToken":
			_, _ = w.Write([]byte(`{"token":"tok","expiryDate":"` + expiry + `","status":"200"}`))
		case "/api/URLSetup/RegisterIPN":
			_, _ = w.Write([]byte(`{"url":"https://example.com/ipn","ipn_id":"ipn-123","status":"200"}`))
		case "/api/Transactions/GetTransactionStatus":
			_, _ = w.Write([]byte(`{"status_code":1,"payment_status_description":"Completed","merchant_reference":"ref-1","status":"200"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))

	capture := &providerCapturingTransport{base: server.Client().Transport}
	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(capture)

	client, err := NewClient(Config{
		ConsumerKey:    "key",
		ConsumerSecret: "secret",
		BaseURL:        server.URL,
		HTTPClient:     httpClient,
	})
	if err != nil {
		server.Close()
		t.Fatalf("NewClient: %v", err)
	}

	return client, capture, server
}

func TestOutgoingRequestsTagRateLimitProvider(t *testing.T) {
	t.Parallel()

	client, capture, server := newRateLimitTestClient(t)
	defer server.Close()
	ctx := context.Background()

	if _, err := client.RegisterIPN(ctx, "https://example.com/ipn"); err != nil {
		t.Fatalf("RegisterIPN: %v", err)
	}
	if _, err := client.GetTransactionStatus(ctx, "order-123"); err != nil {
		t.Fatalf("GetTransactionStatus: %v", err)
	}

	// One OAuth token request plus one IPN registration and one status query.
	if len(capture.providers) != 3 {
		t.Fatalf("expected 3 outgoing requests, got %d (%v)", len(capture.providers), capture.paths)
	}
	for i, provider := range capture.providers {
		if !capture.found[i] || provider != "pesapal" {
			t.Errorf("request %d (%s) provider = %q (found=%v), want pesapal", i, capture.paths[i], provider, capture.found[i])
		}
	}
}

func TestOutgoingRequestsRespectCallerRateLimitProviderOverride(t *testing.T) {
	t.Parallel()

	client, capture, server := newRateLimitTestClient(t)
	defer server.Close()
	ctx := paykit.WithRateLimitProvider(context.Background(), "custom-provider")

	if _, err := client.RegisterIPN(ctx, "https://example.com/ipn"); err != nil {
		t.Fatalf("RegisterIPN: %v", err)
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
