package mpesa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Flying-Tea-Squad/paykit-go"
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

func TestOutgoingRequestsTagRateLimitProvider(t *testing.T) {
	t.Parallel()

	// Use the test server transport so requests reach the local handler.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":"3599","ResponseCode":"0"}`))
	}))
	defer server.Close()

	capture := &providerCapturingTransport{base: server.Client().Transport}
	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(capture)

	tokenManager := NewTokenManager(httpClient, "key", "secret", server.URL)
	client := NewClient(server.URL, httpClient, "passkey", tokenManager)
	ctx := context.Background()

	if _, err := client.STKPush(ctx, STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
	}); err != nil {
		t.Fatalf("STKPush: %v", err)
	}
	if _, err := client.STKPushQuery(ctx, STKPushQueryRequest{
		CheckoutRequestID: "ws_CO_123",
		BusinessShortCode: "174379",
	}); err != nil {
		t.Fatalf("STKPushQuery: %v", err)
	}
	if _, err := client.B2CPayment(ctx, B2CRequest{
		InitiatorName:      "initiator",
		SecurityCredential: "credential",
		PartyA:             "174379",
		PartyB:             "254700000001",
		Amount:             1,
	}); err != nil {
		t.Fatalf("B2CPayment: %v", err)
	}
	if _, err := client.ReverseTransaction(ctx, ReversalRequest{
		Initiator:          "initiator",
		SecurityCredential: "credential",
		TransactionID:      "LK12345678",
		ReceiverParty:      "254700000001",
		Amount:             1,
	}); err != nil {
		t.Fatalf("ReverseTransaction: %v", err)
	}
	if _, err := client.C2BRegisterURL(ctx, C2BRegisterRequest{
		ShortCode:       "174379",
		ConfirmationURL: "https://example.com/confirm",
		ValidationURL:   "https://example.com/validate",
	}); err != nil {
		t.Fatalf("C2BRegisterURL: %v", err)
	}
	if _, err := client.C2BSimulate(ctx, C2BSimulateRequest{
		ShortCode: "174379",
		Msisdn:    "254700000001",
		Amount:    1,
	}); err != nil {
		t.Fatalf("C2BSimulate: %v", err)
	}
	if _, err := client.AccountBalance(ctx, BalanceRequest{
		Initiator:          "initiator",
		SecurityCredential: "credential",
		PartyA:             "174379",
		ResultURL:          "https://example.com/result",
		QueueTimeOutURL:    "https://example.com/timeout",
	}); err != nil {
		t.Fatalf("AccountBalance: %v", err)
	}
	if _, err := client.TransactionStatus(ctx, StatusRequest{
		Initiator:          "initiator",
		SecurityCredential: "credential",
		PartyA:             "174379",
		ResultURL:          "https://example.com/result",
		QueueTimeOutURL:    "https://example.com/timeout",
		TransactionID:      "LK12345678",
	}); err != nil {
		t.Fatalf("TransactionStatus: %v", err)
	}

	// One OAuth token request plus eight API requests.
	if len(capture.providers) != 9 {
		t.Fatalf("expected 9 outgoing requests, got %d (%v)", len(capture.providers), capture.paths)
	}
	for i, provider := range capture.providers {
		if !capture.found[i] || provider != "mpesa" {
			t.Errorf("request %d (%s) provider = %q (found=%v), want mpesa", i, capture.paths[i], provider, capture.found[i])
		}
	}
}

func TestOutgoingRequestsRespectCallerRateLimitProviderOverride(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"tok","expires_in":"3599","ResponseCode":"0"}`))
	}))
	defer server.Close()

	capture := &providerCapturingTransport{base: server.Client().Transport}
	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(capture)

	tokenManager := NewTokenManager(httpClient, "key", "secret", server.URL)
	client := NewClient(server.URL, httpClient, "passkey", tokenManager)
	ctx := paykit.WithRateLimitProvider(context.Background(), "custom-provider")

	if _, err := client.STKPush(ctx, STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
	}); err != nil {
		t.Fatalf("STKPush: %v", err)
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
