package pesapal_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/pesapal"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
)

func newMockPesapalServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/Auth/RequestToken" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(pesapal.AuthResponse{
				Token:      "test-pesapal-token",
				ExpiryDate: time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339),
				Status:     "200",
				Message:    "Request processed successfully",
			})
			return
		}
		handler(w, r)
	}))
}

func TestRegisterIPN(t *testing.T) {
	t.Run("registers IPN URL and returns ipn_id", func(t *testing.T) {
		srv := newMockPesapalServer(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/URLSetup/RegisterIPN" {
				t.Fatalf("unexpected path: %s", r.URL.Path)
			}
			if r.Method != http.MethodPost {
				t.Fatalf("unexpected method: %s", r.Method)
			}
			if got := r.Header.Get("Authorization"); got != "Bearer test-pesapal-token" {
				t.Fatalf("Authorization header = %q, want %q", got, "Bearer test-pesapal-token")
			}

			var req pesapal.IPNRegistrationRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode RegisterIPN request: %v", err)
			}
			if req.URL != "https://merchant.example.com/webhooks/pesapal" {
				t.Errorf("URL = %q, want %q", req.URL, "https://merchant.example.com/webhooks/pesapal")
			}
			if req.IPNNotificationType != "POST" {
				t.Errorf("IPNNotificationType = %q, want %q", req.IPNNotificationType, "POST")
			}

			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(pesapal.IPNRegistrationResponse{
				URL:                            req.URL,
				IPNID:                          "ipn-uuid-12345",
				NotificationType:               1,
				IPNNotificationTypeDescription: "POST",
				IPNStatus:                      1,
				IPNStatusDescription:           "Active",
				Status:                         "200",
			})
		})
		defer srv.Close()

		client, err := pesapal.NewClient(pesapal.Config{
			ConsumerKey:    "test-key",
			ConsumerSecret: "test-secret",
			BaseURL:        srv.URL,
		})
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}

		ipnID, err := client.RegisterIPN(context.Background(), "https://merchant.example.com/webhooks/pesapal")
		if err != nil {
			t.Fatalf("RegisterIPN() error = %v", err)
		}
		if ipnID != "ipn-uuid-12345" {
			t.Errorf("ipnID = %q, want %q", ipnID, "ipn-uuid-12345")
		}
	})

	t.Run("rejects invalid IPN URLs", func(t *testing.T) {
		client, err := pesapal.NewClient(pesapal.Config{
			ConsumerKey:    "test-key",
			ConsumerSecret: "test-secret",
			BaseURL:        "https://example.test",
		})
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}

		invalidURLs := []string{"", "   ", "/relative/path", "ftp://example.com/ipn"}
		for _, u := range invalidURLs {
			if _, err := client.RegisterIPN(context.Background(), u); err == nil {
				t.Errorf("RegisterIPN(%q) expected error, got nil", u)
			}
		}
	})

	t.Run("returns error on Pesapal API error response", func(t *testing.T) {
		srv := newMockPesapalServer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(pesapal.IPNRegistrationResponse{
				Error: &pesapal.PesapalError{
					Code:    "invalid_url",
					Message: "Invalid IPN URL",
				},
				Status: "500",
			})
		})
		defer srv.Close()

		client, err := pesapal.NewClient(pesapal.Config{
			ConsumerKey:    "test-key",
			ConsumerSecret: "test-secret",
			BaseURL:        srv.URL,
		})
		if err != nil {
			t.Fatalf("NewClient() error = %v", err)
		}

		if _, err := client.RegisterIPN(context.Background(), "https://merchant.example.com/ipn"); err == nil {
			t.Fatal("RegisterIPN() expected error, got nil")
		}
	})
}

func TestParseAndVerify(t *testing.T) {
	tests := []struct {
		name              string
		method            string
		target            string
		body              string
		statusResp        pesapal.TransactionStatusResponse
		wantStatus        paykit.TransactionStatus
		wantEventType     paykit.EventType
		wantTransactionID string
		wantReference     string
		wantTimestamp     time.Time
		wantAmount        int64
		wantCurrency      string
		wantErrorEmpty    bool
	}{
		{
			name:   "POST JSON IPN completed payment",
			method: http.MethodPost,
			target: "/webhooks/pesapal",
			body: `{
				"OrderNotificationType": "IPNCHANGE",
				"OrderTrackingId": "trk-completed-001",
				"OrderMerchantReference": "INV-1001"
			}`,
			statusResp: pesapal.TransactionStatusResponse{
				PaymentMethod:            "Mpesa",
				Amount:                   1500.50,
				CreatedDate:              "2026-10-29T12:30:00Z",
				ConfirmationCode:         "UJK9123456",
				PaymentStatusDescription: "Completed",
				Description:              "Payment settled",
				Message:                  "Request processed successfully",
				PaymentAccount:           "254712345678",
				StatusCode:               1,
				MerchantReference:        "INV-1001",
				PaymentStatusCode:        "1",
				Currency:                 "KES",
				Status:                   "200",
			},
			wantStatus:        paykit.StatusSuccess,
			wantEventType:     paykit.EventChargeCompleted,
			wantTransactionID: "trk-completed-001",
			wantReference:     "INV-1001",
			wantTimestamp:     time.Date(2026, 10, 29, 12, 30, 0, 0, time.UTC),
			wantAmount:        150050,
			wantCurrency:      "KES",
			wantErrorEmpty:    true,
		},
		{
			name:   "GET query IPN failed payment",
			method: http.MethodGet,
			target: "/webhooks/pesapal?OrderTrackingId=trk-failed-002&OrderNotificationType=IPNCHANGE&OrderMerchantReference=INV-1002",
			statusResp: pesapal.TransactionStatusResponse{
				PaymentMethod:            "Visa",
				Amount:                   25.00,
				CreatedDate:              "2026-10-29T13:00:00Z",
				PaymentStatusDescription: "Failed",
				Message:                  "Card declined",
				StatusCode:               2,
				MerchantReference:        "INV-1002",
				PaymentStatusCode:        "2",
				Currency:                 "USD",
				Status:                   "200",
			},
			wantStatus:        paykit.StatusFailed,
			wantEventType:     paykit.EventChargeFailed,
			wantTransactionID: "trk-failed-002",
			wantReference:     "INV-1002",
			wantTimestamp:     time.Date(2026, 10, 29, 13, 0, 0, 0, time.UTC),
			wantAmount:        2500,
			wantCurrency:      "USD",
			wantErrorEmpty:    false,
		},
		{
			name:   "POST JSON IPN reversed payment",
			method: http.MethodPost,
			target: "/webhooks/pesapal",
			body: `{
				"OrderNotificationType": "IPNCHANGE",
				"OrderTrackingId": "trk-reversed-003",
				"OrderMerchantReference": "INV-1003"
			}`,
			statusResp: pesapal.TransactionStatusResponse{
				Amount:                   500.00,
				PaymentStatusDescription: "Reversed",
				StatusCode:               3,
				MerchantReference:        "INV-1003",
				Currency:                 "KES",
				Status:                   "200",
			},
			wantStatus:        paykit.StatusCancelled,
			wantEventType:     paykit.EventChargeFailed,
			wantTransactionID: "trk-reversed-003",
			wantReference:     "INV-1003",
			wantAmount:        50000,
			wantCurrency:      "KES",
			wantErrorEmpty:    false,
		},
		{
			name:   "POST JSON IPN pending payment with omitted status_code",
			method: http.MethodPost,
			target: "/webhooks/pesapal",
			body: `{
				"OrderNotificationType": "IPNCHANGE",
				"OrderTrackingId": "trk-pending-004",
				"OrderMerchantReference": "INV-1004"
			}`,
			statusResp: pesapal.TransactionStatusResponse{
				Amount:                   100.00,
				CreatedDate:              "2026-10-29T13:30:00Z",
				PaymentStatusDescription: "PENDING",
				StatusCode:               0,
				MerchantReference:        "INV-1004",
				Currency:                 "KES",
				Status:                   "200",
			},
			wantStatus:        paykit.StatusPendingAction,
			wantEventType:     paykit.EventChargeFailed,
			wantTransactionID: "trk-pending-004",
			wantReference:     "INV-1004",
			wantTimestamp:     time.Date(2026, 10, 29, 13, 30, 0, 0, time.UTC),
			wantAmount:        10000,
			wantCurrency:      "KES",
			wantErrorEmpty:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := newMockPesapalServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/Transactions/GetTransactionStatus" {
					t.Fatalf("unexpected path: %s", r.URL.Path)
				}
				if r.Method != http.MethodGet {
					t.Fatalf("unexpected method: %s", r.Method)
				}
				if got := r.Header.Get("Content-Type"); got != "" {
					t.Errorf("GET request unexpectedly set Content-Type = %q", got)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer test-pesapal-token" {
					t.Fatalf("Authorization header = %q, want %q", got, "Bearer test-pesapal-token")
				}
				if got := r.URL.Query().Get("orderTrackingId"); got == "" {
					t.Fatal("missing orderTrackingId query param")
				}

				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(tc.statusResp)
			})
			defer srv.Close()

			client, err := pesapal.NewClient(pesapal.Config{
				ConsumerKey:    "test-key",
				ConsumerSecret: "test-secret",
				BaseURL:        srv.URL,
			})
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}

			var bodyReader *bytes.Reader
			if tc.body != "" {
				bodyReader = bytes.NewReader([]byte(tc.body))
			} else {
				bodyReader = bytes.NewReader(nil)
			}

			req := httptest.NewRequest(tc.method, tc.target, bodyReader)
			event, err := client.ParseAndVerify(req)
			if err != nil {
				t.Fatalf("ParseAndVerify() error = %v", err)
			}

			if event.Provider != "pesapal" {
				t.Errorf("Provider = %q, want %q", event.Provider, "pesapal")
			}
			if event.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", event.Status, tc.wantStatus)
			}
			if event.Type != tc.wantEventType {
				t.Errorf("Type = %q, want %q", event.Type, tc.wantEventType)
			}
			if event.TransactionID != tc.wantTransactionID {
				t.Errorf("TransactionID = %q, want %q", event.TransactionID, tc.wantTransactionID)
			}
			if event.Reference != tc.wantReference {
				t.Errorf("Reference = %q, want %q", event.Reference, tc.wantReference)
			}
			if !tc.wantTimestamp.IsZero() && !event.Timestamp.Equal(tc.wantTimestamp) {
				t.Errorf("Timestamp = %v, want %v", event.Timestamp, tc.wantTimestamp)
			}
			if event.Amount.Amount() != tc.wantAmount {
				t.Errorf("Amount.Amount() = %d, want %d", event.Amount.Amount(), tc.wantAmount)
			}
			if event.Amount.Currency() != tc.wantCurrency {
				t.Errorf("Amount.Currency() = %q, want %q", event.Amount.Currency(), tc.wantCurrency)
			}
			if tc.wantErrorEmpty && event.ErrorCode != "" {
				t.Errorf("ErrorCode = %q, want empty", event.ErrorCode)
			}
			if !tc.wantErrorEmpty && event.ErrorCode == "" {
				t.Error("ErrorCode is empty, expected standardized error code")
			}
			if !json.Valid(event.Raw) {
				t.Errorf("event.Raw is not valid JSON: %s", string(event.Raw))
			}
			if got := event.Metadata["orderNotificationType"]; got != "IPNCHANGE" {
				t.Errorf("Metadata[orderNotificationType] = %v, want %q", got, "IPNCHANGE")
			}
		})
	}
}

func TestParseAndVerifyErrors(t *testing.T) {
	srv := newMockPesapalServer(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.RawQuery, "trk-api-err") {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(pesapal.TransactionStatusResponse{
				Error: &pesapal.PesapalError{
					Code:    "transaction_not_found",
					Message: "Transaction not found",
				},
			})
			return
		}
		http.Error(w, "upstream error", http.StatusInternalServerError)
	})
	defer srv.Close()

	client, err := pesapal.NewClient(pesapal.Config{
		ConsumerKey:    "test-key",
		ConsumerSecret: "test-secret",
		BaseURL:        srv.URL,
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	t.Run("nil request", func(t *testing.T) {
		if _, err := client.ParseAndVerify(nil); err == nil {
			t.Fatal("ParseAndVerify(nil) expected error, got nil")
		}
	})

	t.Run("missing OrderTrackingId", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ipn", strings.NewReader(`{"OrderNotificationType":"IPNCHANGE"}`))
		if _, err := client.ParseAndVerify(req); err == nil {
			t.Fatal("ParseAndVerify() expected error for missing OrderTrackingId, got nil")
		}
	})

	t.Run("malformed JSON", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ipn", strings.NewReader(`{invalid`))
		if _, err := client.ParseAndVerify(req); err == nil {
			t.Fatal("ParseAndVerify() expected error for malformed JSON, got nil")
		}
	})

	t.Run("trailing JSON garbage", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ipn", strings.NewReader(`{"OrderTrackingId":"123"}{"extra":1}`))
		if _, err := client.ParseAndVerify(req); err == nil {
			t.Fatal("ParseAndVerify() expected error for trailing JSON data, got nil")
		}
	})

	t.Run("status endpoint PesapalError", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ipn", strings.NewReader(`{"OrderTrackingId":"trk-api-err"}`))
		if _, err := client.ParseAndVerify(req); err == nil {
			t.Fatal("ParseAndVerify() expected error for PesapalError from status endpoint, got nil")
		}
	})

	t.Run("oversized IPN body", func(t *testing.T) {
		oversized := `{"OrderTrackingId":"` + strings.Repeat("a", 1<<20) + `"}`
		req := httptest.NewRequest(http.MethodPost, "/ipn", strings.NewReader(oversized))
		if _, err := client.ParseAndVerify(req); err == nil {
			t.Fatal("ParseAndVerify() expected error for oversized IPN body, got nil")
		}
	})
}

func TestWebhookReceiverIntegration(t *testing.T) {
	srv := newMockPesapalServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(pesapal.TransactionStatusResponse{
			PaymentMethod:            "Mpesa",
			Amount:                   750.00,
			CreatedDate:              "2026-10-29T14:00:00Z",
			ConfirmationCode:         "CONF789",
			PaymentStatusDescription: "Completed",
			StatusCode:               1,
			MerchantReference:        "ORDER-789",
			Currency:                 "KES",
			Status:                   "200",
		})
	})
	defer srv.Close()

	client, err := pesapal.NewClient(pesapal.Config{
		ConsumerKey:    "test-key",
		ConsumerSecret: "test-secret",
		BaseURL:        srv.URL,
	})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	var received *paykit.Event
	rcv := webhook.NewReceiver(
		map[string]paykit.WebhookHandler{"pesapal": client},
		func(_ context.Context, event *paykit.Event) error {
			received = event
			return nil
		},
	)

	payload := `{"OrderNotificationType":"IPNCHANGE","OrderTrackingId":"trk-789","OrderMerchantReference":"ORDER-789"}`
	req := httptest.NewRequest(http.MethodPost, "/webhooks/pesapal", strings.NewReader(payload))
	rec := httptest.NewRecorder()
	rcv.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if received == nil {
		t.Fatal("eventHandler was not invoked")
	}
	if received.TransactionID != "trk-789" || received.Reference != "ORDER-789" {
		t.Errorf("unexpected event IDs: %+v", received)
	}

	var ack webhook.PesapalAcknowledgment
	if err := json.NewDecoder(rec.Body).Decode(&ack); err != nil {
		t.Fatalf("decode PesapalAcknowledgment: %v", err)
	}
	if ack.OrderNotificationType != "IPNCHANGE" || ack.OrderTrackingID != "trk-789" || ack.OrderMerchantReference != "ORDER-789" || ack.Status != http.StatusOK {
		t.Errorf("unexpected PesapalAcknowledgment: %+v", ack)
	}
}
