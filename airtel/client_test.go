package airtel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

// loadFixture reads a JSON fixture from airtel/fixtures/.
func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	path := filepath.Join("fixtures", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %q: %v", path, err)
	}
	return data
}

func TestClientChargeUsingFixtures(t *testing.T) {
	tests := []struct {
		name          string
		fixture       string
		wantSuccess   bool
		wantStatus    paykit.TransactionStatus
		wantErrorCode string
		wantMessage   string
		wantTxnID     string
		wantMethod    string
		wantPath      string
		assertRequest func(t *testing.T, r *http.Request, body CollectionRequest)
	}{
		{
			name:        "collection success pending action",
			fixture:     "collection_success.json",
			wantSuccess: true,
			wantStatus:  paykit.StatusPendingAction,
			wantMessage: "USSD push sent",
			wantTxnID:   "airtel-tx-123",
			wantMethod:  http.MethodPost,
			wantPath:    "/merchant/v1/payments/",
			assertRequest: func(t *testing.T, r *http.Request, body CollectionRequest) {
				if body.Reference != "order-ke-001" {
					t.Errorf("reference: got %q, want %q", body.Reference, "order-ke-001")
				}
				if body.Transaction.ID != "order-ke-001" {
					t.Errorf("transaction id: got %q, want %q", body.Transaction.ID, "order-ke-001")
				}
				if body.Transaction.Amount != "100.50" {
					t.Errorf("amount: got %q, want %q", body.Transaction.Amount, "100.50")
				}
				if body.Transaction.Type != "Collection" {
					t.Errorf("tx type: got %q, want Collection", body.Transaction.Type)
				}
				if body.Subscriber.MSISDN != "712345678" {
					t.Errorf("msisdn: got %q, want 712345678", body.Subscriber.MSISDN)
				}
				if body.Subscriber.Country != "KE" || body.Subscriber.Currency != "KES" {
					t.Errorf("country/currency: %s/%s", body.Subscriber.Country, body.Subscriber.Currency)
				}
			},
		},
		{
			name:          "collection failed insufficient funds",
			fixture:       "collection_failed.json",
			wantSuccess:   false,
			wantStatus:    paykit.StatusFailed,
			wantErrorCode: paykit.ErrInsufficientFunds,
			wantMessage:   "Insufficient balance",
			wantTxnID:     "airtel-tx-456",
			wantMethod:    http.MethodPost,
			wantPath:      "/merchant/v1/payments/",
			assertRequest: func(t *testing.T, r *http.Request, body CollectionRequest) {
				if body.Reference != "order-ke-002" {
					t.Errorf("reference: got %q, want %q", body.Reference, "order-ke-002")
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixture := loadFixture(t, tt.fixture)

			var gotMethod, gotPath, gotAuth, gotCountry, gotCurrency, gotIdem string
			var gotBody CollectionRequest

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotAuth = r.Header.Get("Authorization")
				gotCountry = r.Header.Get("X-Country")
				gotCurrency = r.Header.Get("X-Currency")
				gotIdem = r.Header.Get("Idempotency-Key")

				bodyBytes, err := io.ReadAll(r.Body)
				if err != nil {
					t.Errorf("read request body: %v", err)
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				if err := json.Unmarshal(bodyBytes, &gotBody); err != nil {
					t.Errorf("decode request body: %v", err)
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}

				if tt.assertRequest != nil {
					tt.assertRequest(t, r, gotBody)
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(fixture)
			}))
			defer server.Close()

			gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
			var ref string
			if tt.wantTxnID == "airtel-tx-123" {
				ref = "order-ke-001"
			} else {
				ref = "order-ke-002"
			}
			resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
				Amount:         paykit.NewMoney(10050, "KES"),
				Phone:          "0712345678",
				Reference:      ref,
				IdempotencyKey: "idem-ke-001",
			})
			if err != nil {
				t.Fatalf("Charge error: %v", err)
			}

			if gotMethod != tt.wantMethod || gotPath != tt.wantPath {
				t.Fatalf("unexpected request %s %s", gotMethod, gotPath)
			}
			if gotAuth != "Bearer tok" {
				t.Fatalf("auth header: %q", gotAuth)
			}
			if gotCountry != "KE" || gotCurrency != "KES" {
				t.Fatalf("country/currency headers: %s/%s", gotCountry, gotCurrency)
			}
			if gotIdem != "idem-ke-001" {
				t.Fatalf("idempotency header: %q", gotIdem)
			}

			if resp.Success != tt.wantSuccess {
				t.Fatalf("success=%v want %v", resp.Success, tt.wantSuccess)
			}
			if resp.Status != tt.wantStatus {
				t.Fatalf("status=%s want %s", resp.Status, tt.wantStatus)
			}
			if resp.ErrorCode != tt.wantErrorCode {
				t.Fatalf("errorCode=%q want %q", resp.ErrorCode, tt.wantErrorCode)
			}
			if resp.TransactionID != tt.wantTxnID {
				t.Fatalf("transactionID=%q want %q", resp.TransactionID, tt.wantTxnID)
			}
			if resp.Message != tt.wantMessage {
				t.Fatalf("message=%q want %q", resp.Message, tt.wantMessage)
			}
		})
	}
}

func TestClientDisburseUsingFixtures(t *testing.T) {
	fixture := loadFixture(t, "disbursement_success.json")

	var gotMethod, gotPath, gotAuth, gotCountry, gotCurrency, gotIdem string
	var gotBody DisbursementRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotCountry = r.Header.Get("X-Country")
		gotCurrency = r.Header.Get("X-Currency")
		gotIdem = r.Header.Get("Idempotency-Key")

		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := json.Unmarshal(bodyBytes, &gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{
		Country:         "KE",
		Currency:        "KES",
		DisbursementPIN: "1234",
	})
	resp, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:        paykit.NewMoney(2500, "KES"),
		Phone:         "0712345678",
		Reference:     "payout-ke-001",
		RecipientName: "Jane Doe",
		Metadata:      map[string]string{"pin": "9999"},
	})
	if err != nil {
		t.Fatalf("Disburse error: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/standard/v1/disbursements/" {
		t.Fatalf("unexpected request %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("auth header: %q", gotAuth)
	}
	if gotCountry != "KE" || gotCurrency != "KES" {
		t.Fatalf("country/currency headers: %s/%s", gotCountry, gotCurrency)
	}
	if gotIdem != "" {
		t.Fatalf("idempotency header: got %q, want empty", gotIdem)
	}
	if gotBody.PIN != "9999" {
		t.Fatalf("pin not taken from metadata override: %q", gotBody.PIN)
	}
	if gotBody.Payee.MSISDN != "712345678" || gotBody.Payee.FirstName != "Jane" || gotBody.Payee.LastName != "Doe" {
		t.Fatalf("payee mapping: %+v", gotBody.Payee)
	}
	if gotBody.Transaction.Amount != "25.00" || gotBody.Transaction.Type != "Disbursement" {
		t.Fatalf("transaction mapping: %+v", gotBody.Transaction)
	}

	if !resp.Success {
		t.Fatalf("expected success")
	}
	if resp.Status != paykit.StatusProcessing {
		t.Fatalf("expected processing, got %s", resp.Status)
	}
	if resp.TransactionID != "disb-1" {
		t.Fatalf("transactionID=%q want disb-1", resp.TransactionID)
	}
	if resp.ErrorCode != "" {
		t.Fatalf("unexpected error code: %q", resp.ErrorCode)
	}
}

func TestClientQueryStatusUsingFixtures(t *testing.T) {
	fixture := loadFixture(t, "status_response.json")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("method: got %s, want %s", r.Method, http.MethodGet)
		}
		if r.URL.Path != "/standard/v1/payments/txn-success-001" {
			t.Errorf("path: got %s, want /standard/v1/payments/txn-success-001", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization: got %q, want Bearer tok", got)
		}
		if got := r.Header.Get("X-Country"); got != "KE" {
			t.Errorf("X-Country: got %q, want KE", got)
		}
		if got := r.Header.Get("X-Currency"); got != "KES" {
			t.Errorf("X-Currency: got %q, want KES", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
	resp, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
		TransactionID: "txn-success-001",
	})
	if err != nil {
		t.Fatalf("QueryStatus error: %v", err)
	}

	if !resp.Success {
		t.Fatalf("expected success")
	}
	if resp.Status != paykit.StatusSuccess {
		t.Fatalf("status=%s want success", resp.Status)
	}
	if resp.TransactionID != "txn-success-001" {
		t.Fatalf("transactionID=%q want txn-success-001", resp.TransactionID)
	}
	if resp.Message != "Paid in full" {
		t.Fatalf("message=%q want Paid in full", resp.Message)
	}
	if got, _ := resp.Metadata["airtel_money_id"].(string); got != "C361234567" {
		t.Errorf("airtel_money_id=%q want C361234567", got)
	}
	if !json.Valid(resp.Raw) {
		t.Errorf("raw is not valid JSON: %s", string(resp.Raw))
	}
}

func runErrorParsingCases(t *testing.T, malformedWant string, call func(gw *Gateway) error) {
	t.Helper()
	tests := []struct {
		name          string
		statusCode    int
		body          string
		wantErrSubstr string
	}{
		{
			name:          "unauthorized with error envelope",
			statusCode:    http.StatusUnauthorized,
			body:          `{"status":{"code":"401","success":false,"message":"Invalid token"},"error":{"code":"DP00800001002","message":"Authentication failed"}}`,
			wantErrSubstr: "401",
		},
		{
			name:          "bad request invalid msisdn",
			statusCode:    http.StatusBadRequest,
			body:          `{"status":{"code":"DP00800001003","success":false,"message":"Invalid MSISDN"}}`,
			wantErrSubstr: "Invalid MSISDN",
		},
		{
			name:          "malformed json",
			statusCode:    http.StatusOK,
			body:          `{not-json`,
			wantErrSubstr: malformedWant,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{
				Country:         "KE",
				Currency:        "KES",
				DisbursementPIN: "1234",
			})
			err := call(gw)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), tt.wantErrSubstr) {
				t.Fatalf("error %q does not contain %q", err.Error(), tt.wantErrSubstr)
			}
		})
	}
}

func TestClientQueryStatusErrorParsing(t *testing.T) {
	runErrorParsingCases(t, "failed to decode status response", func(gw *Gateway) error {
		_, err := gw.QueryStatus(context.Background(), &paykit.StatusRequest{
			TransactionID: "err-001",
		})
		return err
	})
}

func TestClientDisburseErrorParsing(t *testing.T) {
	runErrorParsingCases(t, "decode response", func(gw *Gateway) error {
		_, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{
			Amount:    paykit.NewMoney(1000, "KES"),
			Phone:     "0712345678",
			Reference: "err-001",
			Metadata:  map[string]string{"pin": "1234"},
		})
		return err
	})
}

func TestClientHeadersAndSerialization(t *testing.T) {
	fixture := loadFixture(t, "collection_success.json")

	var gotContentType, gotAccept, gotAuthorization, gotXCountry, gotXCurrency string
	var gotBody CollectionRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotContentType = r.Header.Get("Content-Type")
		gotAccept = r.Header.Get("Accept")
		gotAuthorization = r.Header.Get("Authorization")
		gotXCountry = r.Header.Get("X-Country")
		gotXCurrency = r.Header.Get("X-Currency")

		bodyBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bodyBytes, &gotBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "UG", Currency: "UGX"})
	_, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
		Amount:    paykit.NewMoney(150050, "UGX"),
		Phone:     "+256 701 234 567",
		Reference: "order-ug-001",
	})
	if err != nil {
		t.Fatalf("Charge error: %v", err)
	}

	if gotContentType != "application/json" {
		t.Errorf("Content-Type: got %q, want application/json", gotContentType)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept: got %q, want application/json", gotAccept)
	}
	if gotAuthorization != "Bearer tok" {
		t.Errorf("Authorization: got %q, want Bearer tok", gotAuthorization)
	}
	if gotXCountry != "UG" {
		t.Errorf("X-Country: got %q, want UG", gotXCountry)
	}
	if gotXCurrency != "UGX" {
		t.Errorf("X-Currency: got %q, want UGX", gotXCurrency)
	}
	if gotBody.Transaction.Amount != "150050" {
		t.Errorf("zero-decimal amount: got %q, want 150050", gotBody.Transaction.Amount)
	}
	if gotBody.Subscriber.MSISDN != "701234567" {
		t.Errorf("UGX msisdn: got %q, want 701234567", gotBody.Subscriber.MSISDN)
	}
}

func TestClientChargeGeneratedTransactionID(t *testing.T) {
	fixture := loadFixture(t, "collection_success.json")

	var gotBody CollectionRequest
	var gotIdem string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bodyBytes, &gotBody)
		gotIdem = r.Header.Get("Idempotency-Key")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
	resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
		Amount: paykit.NewMoney(10050, "KES"),
		Phone:  "0712345678",
		// No Reference and no IdempotencyKey => transaction ID is generated.
	})
	if err != nil {
		t.Fatalf("Charge error: %v", err)
	}
	if !strings.HasPrefix(gotBody.Transaction.ID, "paykit-") {
		t.Errorf("expected generated transaction id prefixed paykit-, got %q", gotBody.Transaction.ID)
	}
	if gotIdem != "" {
		t.Errorf("expected no idempotency key, got %q", gotIdem)
	}
	if resp.TransactionID != "airtel-tx-123" {
		t.Errorf("expected response transaction id from fixture, got %q", resp.TransactionID)
	}
}

func TestClientDisburseGeneratedTransactionID(t *testing.T) {
	fixture := loadFixture(t, "disbursement_success.json")

	var gotBody DisbursementRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(bodyBytes, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(fixture)
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{
		Country:         "KE",
		Currency:        "KES",
		DisbursementPIN: "1234",
	})
	resp, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:   paykit.NewMoney(1000, "KES"),
		Phone:    "0712345678",
		Metadata: map[string]string{"pin": "1234"},
		// No Reference => transaction ID is generated.
	})
	if err != nil {
		t.Fatalf("Disburse error: %v", err)
	}
	if !strings.HasPrefix(gotBody.Transaction.ID, "paykit-") {
		t.Errorf("expected generated transaction id prefixed paykit-, got %q", gotBody.Transaction.ID)
	}
	if resp.TransactionID != "disb-1" {
		t.Errorf("expected response transaction id from fixture, got %q", resp.TransactionID)
	}
}
