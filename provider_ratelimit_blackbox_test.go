package paykit_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/airtel"
	"github.com/Flying-Tea-Squad/paykit-go/mpesa"
	"github.com/Flying-Tea-Squad/paykit-go/pesapal"
)

type staticTokenProvider struct {
	token string
}

func (p staticTokenProvider) GetAccessToken(context.Context) (string, error) {
	return p.token, nil
}

func TestSharedHTTPClient_PerProviderRateLimitIsolation(t *testing.T) {
	t.Parallel()

	expiry := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/mpesa/stkpush/v1/processrequest":
			_, _ = w.Write([]byte(`{"ResponseCode":"0","ResponseDescription":"Success"}`))
		case "/standard/v1/payments/tx-1":
			_, _ = w.Write([]byte(`{"status":{"code":"200","success":true},"data":{"transaction":{"id":"tx-1","status":"TS"}}}`))
		case "/api/Auth/RequestToken":
			_, _ = w.Write([]byte(`{"token":"tok","expiryDate":"` + expiry + `","status":"200"}`))
		case "/api/Transactions/GetTransactionStatus":
			_, _ = w.Write([]byte(`{"status_code":1,"payment_status_description":"Completed","status":"200"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	sharedHTTP := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		ProviderRateLimits: map[string]paykit.RateLimitConfig{
			"mpesa":   {RequestsPerSecond: 0.01, Burst: 1},
			"airtel":  {RequestsPerSecond: 0.01, Burst: 1},
			"pesapal": {RequestsPerSecond: 0.01, Burst: 2},
		},
	})
	sharedHTTP.SetTransport(server.Client().Transport)

	mpesaClient := mpesa.NewClient(server.URL, sharedHTTP, "passkey", staticTokenProvider{token: "mpesa-token"})
	airtelClient := airtel.NewClient(server.URL, sharedHTTP, staticTokenProvider{token: "airtel-token"}, "KE", "KES")
	pesapalClient, err := pesapal.NewClient(pesapal.Config{
		ConsumerKey:    "key",
		ConsumerSecret: "secret",
		BaseURL:        server.URL,
		HTTPClient:     sharedHTTP,
	})
	if err != nil {
		t.Fatalf("pesapal.NewClient: %v", err)
	}

	mpesaReq := mpesa.STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
	}
	airtelReq := airtel.TransactionStatusRequest{TransactionID: "tx-1"}

	mpesaCall := func(ctx context.Context) error {
		_, err := mpesaClient.STKPush(ctx, mpesaReq)
		return err
	}
	airtelCall := func(ctx context.Context) error {
		_, err := airtelClient.QueryTransactionStatus(ctx, airtelReq)
		return err
	}
	pesapalCall := func(ctx context.Context) error {
		_, err := pesapalClient.GetTransactionStatus(ctx, "order-1")
		return err
	}

	providers := []struct {
		name string
		call func(context.Context) error
	}{
		{name: "mpesa", call: mpesaCall},
		{name: "airtel", call: airtelCall},
		{name: "pesapal", call: pesapalCall},
	}

	for _, provider := range providers {
		provider := provider
		t.Run(provider.name, func(t *testing.T) {
			firstCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := provider.call(firstCtx); err != nil {
				t.Fatalf("first %s request failed: %v", provider.name, err)
			}

			secondCtx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
			defer cancel()
			err := provider.call(secondCtx)
			if err == nil {
				t.Fatalf("second %s request succeeded, expected rate limit timeout", provider.name)
			}
			if !strings.Contains(err.Error(), "rate limit wait") {
				t.Fatalf("second %s request error = %v, want rate limit wait failure", provider.name, err)
			}
		})
	}
}
