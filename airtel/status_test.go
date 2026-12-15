package airtel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

type stubTokenProvider struct {
	token string
	err   error
}

func (s *stubTokenProvider) GetAccessToken(_ context.Context) (string, error) {
	if s.err != nil {
		return "", s.err
	}
	return s.token, nil
}

func newTestStatusGateway(t *testing.T, server *httptest.Server, tokenProvider AccessTokenProvider, cfg Config) *Gateway {
	t.Helper()

	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(server.Client().Transport)

	client := NewClient(server.URL, httpClient, tokenProvider, cfg.Country, cfg.Currency)
	gw, err := NewWithClient(client, cfg)
	if err != nil {
		t.Fatalf("NewWithClient: %v", err)
	}
	return gw
}

func TestGatewayQueryStatusMappings(t *testing.T) {
	tests := []struct {
		name              string
		req               *paykit.StatusRequest
		cfg               Config
		responseBody      string
		wantPath          string
		wantCountry       string
		wantCurrency      string
		wantSuccess       bool
		wantStatus        paykit.TransactionStatus
		wantTerminal      bool
		wantTransactionID string
		wantMessage       string
		wantAirtelMoneyID string
	}{
		{
			name: "TS maps to StatusSuccess",
			req: &paykit.StatusRequest{
				TransactionID: "txn-success-001",
			},
			responseBody: `{
				"status": {"code": "200", "message": "SUCCESS", "success": true},
				"data": {"transaction": {"airtel_money_id": "C361234567", "id": "txn-success-001", "message": "Paid in full", "status": "TS", "statusCode": "200"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-success-001",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusSuccess,
			wantTerminal:      true,
			wantTransactionID: "txn-success-001",
			wantMessage:       "Paid in full",
			wantAirtelMoneyID: "C361234567",
		},
		{
			name: "TIP maps to StatusProcessing",
			req: &paykit.StatusRequest{
				TransactionID: "txn-processing-002",
			},
			responseBody: `{
				"status": {"code": "200", "message": "SUCCESS", "success": true},
				"data": {"transaction": {"id": "txn-processing-002", "message": "Transaction in progress", "status": "TIP"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-processing-002",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusProcessing,
			wantTerminal:      false,
			wantTransactionID: "txn-processing-002",
			wantMessage:       "Transaction in progress",
		},
		{
			name: "TF maps to StatusFailed",
			req: &paykit.StatusRequest{
				TransactionID: "txn-failed-003",
			},
			responseBody: `{
				"status": {"code": "200", "message": "SUCCESS", "success": true},
				"data": {"transaction": {"id": "txn-failed-003", "message": "Insufficient funds", "status": "TF", "statusCode": "DP00800001001"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-failed-003",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusFailed,
			wantTerminal:      true,
			wantTransactionID: "txn-failed-003",
			wantMessage:       "Insufficient funds",
		},
		{
			name: "TA maps to StatusUnknown",
			req: &paykit.StatusRequest{
				TransactionID: "txn-ambiguous-004",
			},
			responseBody: `{
				"status": {"code": "200", "message": "Ambiguous", "success": true},
				"data": {"transaction": {"id": "txn-ambiguous-004", "status": "TA"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-ambiguous-004",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusUnknown,
			wantTerminal:      false,
			wantTransactionID: "txn-ambiguous-004",
			wantMessage:       "Ambiguous",
		},
		{
			name: "unrecognized status maps to StatusUnknown",
			req: &paykit.StatusRequest{
				TransactionID: "txn-other-005",
			},
			responseBody: `{
				"status": {"code": "200", "message": "OK", "success": true},
				"data": {"transaction": {"id": "txn-other-005", "status": "UNKNOWN_CODE"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-other-005",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusUnknown,
			wantTerminal:      false,
			wantTransactionID: "txn-other-005",
			wantMessage:       "OK",
		},
		{
			name: "lowercase and whitespace status is normalized",
			req: &paykit.StatusRequest{
				TransactionID: "txn-lower-006",
			},
			responseBody: `{
				"status": {"code": "200", "message": "success", "success": true},
				"data": {"transaction": {"id": "txn-lower-006", "status": " ts "}}
			}`,
			wantPath:          "/standard/v1/payments/txn-lower-006",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       true,
			wantStatus:        paykit.StatusSuccess,
			wantTerminal:      true,
			wantTransactionID: "txn-lower-006",
			wantMessage:       "success",
		},
		{
			name: "falls back to Reference and supports country/currency metadata overrides",
			req: &paykit.StatusRequest{
				Reference: "ref-ug-007",
				Metadata: map[string]string{
					"country":  "ug",
					"currency": "ugx",
				},
			},
			cfg: Config{
				Country:  "KE",
				Currency: "KES",
			},
			responseBody: `{
				"status": {"code": "200", "message": "success", "success": true},
				"data": {"transaction": {"status": "TS", "message": "Completed"}}
			}`,
			wantPath:          "/standard/v1/payments/ref-ug-007",
			wantCountry:       "UG",
			wantCurrency:      "UGX",
			wantSuccess:       true,
			wantStatus:        paykit.StatusSuccess,
			wantTerminal:      true,
			wantTransactionID: "ref-ug-007",
			wantMessage:       "Completed",
		},
		{
			name: "envelope success false reflected in StatusResponse.Success",
			req: &paykit.StatusRequest{
				TransactionID: "txn-not-found-008",
			},
			responseBody: `{
				"status": {"code": "404", "message": "Transaction not found", "success": false},
				"data": {"transaction": {"id": "txn-not-found-008", "status": "TF", "message": "Not found"}}
			}`,
			wantPath:          "/standard/v1/payments/txn-not-found-008",
			wantCountry:       "KE",
			wantCurrency:      "KES",
			wantSuccess:       false,
			wantStatus:        paykit.StatusFailed,
			wantTerminal:      true,
			wantTransactionID: "txn-not-found-008",
			wantMessage:       "Not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("method: got %s, want %s", r.Method, http.MethodGet)
				}
				if r.URL.Path != tt.wantPath {
					t.Errorf("path: got %s, want %s", r.URL.Path, tt.wantPath)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer test-access-token" {
					t.Errorf("Authorization header: got %q, want %q", got, "Bearer test-access-token")
				}
				if got := r.Header.Get("X-Country"); got != tt.wantCountry {
					t.Errorf("X-Country header: got %q, want %q", got, tt.wantCountry)
				}
				if got := r.Header.Get("X-Currency"); got != tt.wantCurrency {
					t.Errorf("X-Currency header: got %q, want %q", got, tt.wantCurrency)
				}
				if got := r.Header.Get("Content-Type"); got != "application/json" {
					t.Errorf("Content-Type header: got %q, want %q", got, "application/json")
				}
				if got := r.Header.Get("Accept"); got != "application/json" {
					t.Errorf("Accept header: got %q, want %q", got, "application/json")
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.responseBody))
			}))
			defer server.Close()

			gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "test-access-token"}, tt.cfg)
			resp, err := gw.QueryStatus(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("QueryStatus returned unexpected error: %v", err)
			}

			if resp.Success != tt.wantSuccess {
				t.Errorf("Success: got %v, want %v", resp.Success, tt.wantSuccess)
			}
			if resp.Status != tt.wantStatus {
				t.Errorf("Status: got %q, want %q", resp.Status, tt.wantStatus)
			}
			if resp.Status.IsTerminal() != tt.wantTerminal {
				t.Errorf("Status.IsTerminal(): got %v, want %v", resp.Status.IsTerminal(), tt.wantTerminal)
			}
			if resp.TransactionID != tt.wantTransactionID {
				t.Errorf("TransactionID: got %q, want %q", resp.TransactionID, tt.wantTransactionID)
			}
			if resp.Message != tt.wantMessage {
				t.Errorf("Message: got %q, want %q", resp.Message, tt.wantMessage)
			}
			if !json.Valid(resp.Raw) {
				t.Errorf("Raw is not valid JSON: %s", string(resp.Raw))
			}
			if tt.wantAirtelMoneyID != "" {
				if got, _ := resp.Metadata["airtel_money_id"].(string); got != tt.wantAirtelMoneyID {
					t.Errorf("Metadata[airtel_money_id]: got %q, want %q", got, tt.wantAirtelMoneyID)
				}
			}
		})
	}
}

func TestGatewayQueryStatusErrors(t *testing.T) {
	tests := []struct {
		name          string
		ctx           func() context.Context
		req           *paykit.StatusRequest
		tokenProvider AccessTokenProvider
		handler       http.HandlerFunc
		wantErrSubstr string
	}{
		{
			name:          "nil request",
			ctx:           context.Background,
			req:           nil,
			tokenProvider: &stubTokenProvider{token: "tok"},
			wantErrSubstr: "cannot be nil",
		},
		{
			name:          "missing transaction ID and reference",
			ctx:           context.Background,
			req:           &paykit.StatusRequest{},
			tokenProvider: &stubTokenProvider{token: "tok"},
			wantErrSubstr: "transaction ID or reference is required",
		},
		{
			name: "cancelled context",
			ctx: func() context.Context {
				c, cancel := context.WithCancel(context.Background())
				cancel()
				return c
			},
			req:           &paykit.StatusRequest{TransactionID: "txn-1"},
			tokenProvider: &stubTokenProvider{token: "tok"},
			wantErrSubstr: "context canceled",
		},
		{
			name:          "token fetch error",
			ctx:           context.Background,
			req:           &paykit.StatusRequest{TransactionID: "txn-1"},
			tokenProvider: &stubTokenProvider{err: errors.New("oauth unavailable")},
			wantErrSubstr: "oauth unavailable",
		},
		{
			name:          "non-2xx HTTP status",
			ctx:           context.Background,
			req:           &paykit.StatusRequest{TransactionID: "txn-1"},
			tokenProvider: &stubTokenProvider{token: "tok"},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":"invalid_token"}`))
			},
			wantErrSubstr: "unexpected status code 401",
		},
		{
			name:          "malformed JSON response",
			ctx:           context.Background,
			req:           &paykit.StatusRequest{TransactionID: "txn-1"},
			tokenProvider: &stubTokenProvider{token: "tok"},
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{not-json`))
			},
			wantErrSubstr: "failed to decode status response",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := tt.handler
			if handler == nil {
				handler = func(w http.ResponseWriter, _ *http.Request) {
					w.WriteHeader(http.StatusOK)
				}
			}
			server := httptest.NewServer(handler)
			defer server.Close()

			gw := newTestStatusGateway(t, server, tt.tokenProvider, Config{})
			resp, err := gw.QueryStatus(tt.ctx(), tt.req)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil (resp=%+v)", tt.wantErrSubstr, resp)
			}
			if !strings.Contains(err.Error(), tt.wantErrSubstr) {
				t.Errorf("error %q does not contain %q", err.Error(), tt.wantErrSubstr)
			}
		})
	}
}

func TestGatewayConstructorsAndName(t *testing.T) {
	if _, err := New(Config{ClientSecret: "sec"}); err == nil {
		t.Error("expected error when ClientID is missing")
	}
	if _, err := New(Config{ClientID: "id"}); err == nil {
		t.Error("expected error when ClientSecret is missing")
	}
	if _, err := NewWithClient(nil, Config{}); err == nil {
		t.Error("expected error when Client is nil")
	}

	gw, err := New(Config{
		ClientID:     "id",
		ClientSecret: "sec",
		Environment:  EnvironmentProduction,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if gw.Name() != "airtel" {
		t.Errorf("Name(): got %q, want %q", gw.Name(), "airtel")
	}
	if gw.cfg.BaseURL != ProductionBaseURL {
		t.Errorf("BaseURL: got %q, want %q", gw.cfg.BaseURL, ProductionBaseURL)
	}
	if gw.cfg.Country != "KE" || gw.cfg.Currency != "KES" {
		t.Errorf("defaults: got country=%q currency=%q, want KE/KES", gw.cfg.Country, gw.cfg.Currency)
	}

	// Verify Client.QueryTransactionStatus direct call.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/standard/v1/payments/txn-direct" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"status":{"code":"200","message":"ok","success":true},"data":{"transaction":{"id":"txn-direct","status":"TS"}}}`))
	}))
	defer server.Close()

	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
		IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
	})
	httpClient.SetTransport(server.Client().Transport)
	client := NewClient(server.URL, httpClient, &stubTokenProvider{token: "tok"}, "", "")
	directResp, err := client.QueryTransactionStatus(context.Background(), TransactionStatusRequest{
		TransactionID: "txn-direct",
	})
	if err != nil {
		t.Fatalf("QueryTransactionStatus: %v", err)
	}
	if directResp.Data.Transaction.Status != "TS" {
		t.Errorf("status: got %q, want %q", directResp.Data.Transaction.Status, "TS")
	}
}

func TestGatewayQueryStatusEdgeCasesAndGuards(t *testing.T) {
	t.Run("nil gateway receiver", func(t *testing.T) {
		var gw *Gateway
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "txn-1"})
		if err == nil || !strings.Contains(err.Error(), "not initialized") {
			t.Fatalf("expected uninitialized gateway error, got %v", err)
		}
	})

	t.Run("uninitialized gateway client", func(t *testing.T) {
		gw := &Gateway{}
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "txn-1"})
		if err == nil || !strings.Contains(err.Error(), "not initialized") {
			t.Fatalf("expected uninitialized gateway error, got %v", err)
		}
	})

	t.Run("nil client receiver", func(t *testing.T) {
		var c *Client
		_, err := c.QueryTransactionStatus(context.Background(), TransactionStatusRequest{TransactionID: "txn-1"})
		if err == nil || !strings.Contains(err.Error(), "client is required") {
			t.Fatalf("expected nil client error, got %v", err)
		}
	})

	t.Run("client field validation", func(t *testing.T) {
		httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
		validToken := &stubTokenProvider{token: "tok"}

		cases := []struct {
			name   string
			client *Client
			want   string
		}{
			{
				name:   "empty baseURL",
				client: &Client{baseURL: "   ", httpClient: httpClient, tokenManager: validToken, country: "KE", currency: "KES"},
				want:   "base URL is required",
			},
			{
				name:   "nil tokenManager",
				client: &Client{baseURL: "https://example.com", httpClient: httpClient, tokenManager: nil, country: "KE", currency: "KES"},
				want:   "token manager is required",
			},
			{
				name:   "nil httpClient",
				client: &Client{baseURL: "https://example.com", httpClient: nil, tokenManager: validToken, country: "KE", currency: "KES"},
				want:   "HTTP client is required",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := tc.client.QueryTransactionStatus(context.Background(), TransactionStatusRequest{
					TransactionID: "txn-1",
				})
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected error containing %q, got %v", tc.want, err)
				}
			})
		}
	})

	t.Run("nil context falls back to background", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"status":{"code":"200","message":"ok","success":true},"data":{"transaction":{"id":"txn-nil-ctx","status":"TS"}}}`))
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})
		// nilCtx exercises QueryStatus's nil-context fallback.
		var nilCtx context.Context
		resp, err := gw.QueryStatus(nilCtx, &paykit.StatusRequest{TransactionID: "txn-nil-ctx"})
		if err != nil {
			t.Fatalf("QueryStatus(nil, ...) unexpected error: %v", err)
		}
		if resp.Status != paykit.StatusSuccess {
			t.Errorf("Status: got %q, want %q", resp.Status, paykit.StatusSuccess)
		}
	})

	t.Run("TransactionID takes precedence over Reference", func(t *testing.T) {
		var gotPath string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			_, _ = w.Write([]byte(`{"status":{"code":"200","message":"ok","success":true},"data":{"transaction":{"status":"TS"}}}`))
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})
		resp, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
			TransactionID: "txn-primary",
			Reference:     "ref-fallback",
		})
		if err != nil {
			t.Fatalf("QueryStatus unexpected error: %v", err)
		}
		if gotPath != "/standard/v1/payments/txn-primary" {
			t.Errorf("path: got %q, want %q", gotPath, "/standard/v1/payments/txn-primary")
		}
		if resp.TransactionID != "txn-primary" {
			t.Errorf("TransactionID: got %q, want %q", resp.TransactionID, "txn-primary")
		}
	})

	t.Run("PathEscape reserved characters in TransactionID", func(t *testing.T) {
		var gotRequestURI string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotRequestURI = r.RequestURI
			_, _ = w.Write([]byte(`{"status":{"code":"200","message":"ok","success":true},"data":{"transaction":{"status":"TS"}}}`))
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
			TransactionID: "txn 1/2?a=b",
		})
		if err != nil {
			t.Fatalf("QueryStatus unexpected error: %v", err)
		}
		wantURI := "/standard/v1/payments/txn%201%2F2%3Fa=b"
		if gotRequestURI != wantURI {
			t.Errorf("RequestURI: got %q, want %q", gotRequestURI, wantURI)
		}
	})

	t.Run("non-2xx response with empty body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "txn-502"})
		if err == nil {
			t.Fatal("expected error for 502 response, got nil")
		}
		want := "airtel: unexpected status code 502 from status query"
		if err.Error() != want {
			t.Errorf("error: got %q, want %q", err.Error(), want)
		}
	})

	t.Run("oversized response body returns explicit error", func(t *testing.T) {
		oversized := strings.Repeat("a", maxStatusResponseBytes+1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(oversized))
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{TransactionID: "txn-large"})
		if err == nil || !strings.Contains(err.Error(), "exceeds maximum size") {
			t.Fatalf("expected oversized response error, got %v", err)
		}
	})

	t.Run("concurrent QueryStatus calls", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"status":{"code":"200","message":"ok","success":true},"data":{"transaction":{"id":"txn-race","status":"TS"}}}`))
		}))
		defer server.Close()

		gw := newTestStatusGateway(t, server, &stubTokenProvider{token: "tok"}, Config{})

		const workers = 16
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for i := 0; i < workers; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
					TransactionID: "txn-race",
				})
				if err != nil {
					errs <- err
					return
				}
				if resp.Status != paykit.StatusSuccess {
					errs <- errors.New("unexpected status: " + string(resp.Status))
				}
			}()
		}
		wg.Wait()
		close(errs)

		for err := range errs {
			t.Errorf("concurrent QueryStatus failed: %v", err)
		}
	})
}
