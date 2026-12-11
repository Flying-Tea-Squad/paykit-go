package airtel

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

func newTestGateway(t *testing.T, server *httptest.Server, tokenProvider AccessTokenProvider, cfg Config) *Gateway {
	t.Helper()
	httpClient := paykit.NewHTTPClient(paykit.HTTPClientConfig{IdempotencyPolicy: paykit.IdempotencyPolicyOptional})
	httpClient.SetTransport(server.Client().Transport)
	client := NewClient(server.URL, httpClient, tokenProvider, cfg.Country, cfg.Currency)
	gw, err := NewWithClient(client, cfg)
	if err != nil {
		t.Fatalf("NewWithClient: %v", err)
	}
	return gw
}

func TestGatewayChargeSuccessUSSDPushPendingAction(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotCountry, gotCurrency, gotIdem string
	var gotBody CollectionRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotCountry = r.Header.Get("X-Country")
		gotCurrency = r.Header.Get("X-Currency")
		gotIdem = r.Header.Get("Idempotency-Key")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"status":{"code":"200","message":"Success","success":true},
			"data":{"transaction":{"id":"airtel-tx-123","status":"TIP","message":"USSD push sent"}}
		}`))
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok-1"}, Config{Country: "UG", Currency: "UGX"})
	resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{
		Amount:         paykit.NewMoney(150050, "UGX"),
		Phone:          "+256 701 234 567",
		Reference:      "order-1",
		IdempotencyKey: "idem-1",
	})
	if err != nil {
		t.Fatalf("Charge error: %v", err)
	}

	if gotMethod != http.MethodPost || gotPath != "/merchant/v1/payments/" {
		t.Fatalf("unexpected request %s %s", gotMethod, gotPath)
	}
	if gotAuth != "Bearer tok-1" {
		t.Fatalf("auth header: %q", gotAuth)
	}
	if gotCountry != "UG" || gotCurrency != "UGX" {
		t.Fatalf("country/currency headers: %s/%s", gotCountry, gotCurrency)
	}
	if gotIdem != "idem-1" {
		t.Fatalf("idempotency header: %q", gotIdem)
	}

	if gotBody.Reference != "order-1" || gotBody.Transaction.ID != "order-1" {
		t.Fatalf("reference/tx id not mapped: %+v", gotBody)
	}
	if gotBody.Subscriber.MSISDN != "701234567" {
		t.Fatalf("msisdn not normalized: %q", gotBody.Subscriber.MSISDN)
	}
	if gotBody.Transaction.Amount != "150050" {
		t.Fatalf("amount not formatted as major units for zero-decimal currency: %q", gotBody.Transaction.Amount)
	}
	if gotBody.Transaction.Type != "Collection" || gotBody.Subscriber.Country != "UG" || gotBody.Subscriber.Currency != "UGX" {
		t.Fatalf("unexpected payload: %+v", gotBody)
	}

	if !resp.Success {
		t.Fatalf("expected success")
	}
	if resp.Status != paykit.StatusPendingAction {
		t.Fatalf("expected pending_action, got %s", resp.Status)
	}
	if resp.TransactionID != "airtel-tx-123" {
		t.Fatalf("transaction id: %q", resp.TransactionID)
	}
	if resp.ErrorCode != "" {
		t.Fatalf("unexpected error code: %q", resp.ErrorCode)
	}
	if resp.Message != "USSD push sent" {
		t.Fatalf("message: %q", resp.Message)
	}
	if resp.Metadata["reference"] != "order-1" {
		t.Fatalf("metadata reference: %#v", resp.Metadata["reference"])
	}
}

func TestGatewayChargeAmountFormattingKESSubunits(t *testing.T) {
	var gotBody CollectionRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_, _ = w.Write([]byte(`{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"t1","status":"TIP"}}}`))
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
	_, err := gw.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewMoney(10050, "KES"), Phone: "0712345678", Reference: "r1"})
	if err != nil {
		t.Fatalf("Charge error: %v", err)
	}
	if gotBody.Transaction.Amount != "100.50" {
		t.Fatalf("expected 100.50, got %q", gotBody.Transaction.Amount)
	}
	if gotBody.Subscriber.MSISDN != "712345678" {
		t.Fatalf("expected KE normalized msisdn, got %q", gotBody.Subscriber.MSISDN)
	}
}

func TestGatewayChargeSuccessDrivenByStatusCodeAndTransactionStatus(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantOK     bool
		wantStatus paykit.TransactionStatus
		wantErr    string
	}{
		{
			name:       "envelope success + TS => success",
			body:       `{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"t1","status":"TS"}}}`,
			wantOK:     true,
			wantStatus: paykit.StatusSuccess,
		},
		{
			name:       "envelope success + TIP => pending action for collection",
			body:       `{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"t2","status":"TIP"}}}`,
			wantOK:     true,
			wantStatus: paykit.StatusPendingAction,
		},
		{
			name:       "envelope success but TF => failure",
			body:       `{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"t3","status":"TF","statusCode":"DP00800001007"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrInsufficientFunds,
		},
		{
			name:       "transaction TS but envelope not success => failure",
			body:       `{"status":{"code":"500","success":false,"message":"boom"},"data":{"transaction":{"id":"t4","status":"TS"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrProcessingError,
		},
		{
			name:       "status.success false drives rejection even without tx status",
			body:       `{"status":{"code":"DP00800001007","success":false,"message":"cancelled"},"data":{"transaction":{"id":"t5","status":""}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrInsufficientFunds,
		},
		{
			name:       "envelope code 200 + response_code success DP00800001001 + TS => success",
			body:       `{"status":{"code":"200","response_code":"DP00800001001","success":true,"message":"ok"},"data":{"transaction":{"id":"t6","status":"TS"}}}`,
			wantOK:     true,
			wantStatus: paykit.StatusSuccess,
			wantErr:    "",
		},
		{
			name:       "envelope code 200 + response_code failure DP00800001007 + TS => failure insufficient funds",
			body:       `{"status":{"code":"200","response_code":"DP00800001007","success":true,"message":"ok"},"data":{"transaction":{"id":"t7","status":"TS"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrInsufficientFunds,
		},
		{
			name:       "envelope code 200 + result_code failure ESB000034 + TS => failure processing error",
			body:       `{"status":{"code":"200","result_code":"ESB000034","success":true,"message":"ok"},"data":{"transaction":{"id":"t8","status":"TS"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrProcessingError,
		},
		{
			name:       "ambiguous response_code DP00800001000 with empty tx status => StatusUnknown",
			body:       `{"status":{"code":"200","response_code":"DP00800001000","success":true,"message":"ok"},"data":{"transaction":{"id":"t9","status":""}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusUnknown,
			wantErr:    paykit.ErrProcessingError,
		},
		{
			name:       "transaction TA with envelope not success => unknown (non-terminal)",
			body:       `{"status":{"code":"400","success":false,"message":"rejected"},"data":{"transaction":{"id":"t10","status":"TA","statusCode":"DP00800001005"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusUnknown,
			wantErr:    paykit.ErrProcessingError,
		},
		{
			name:       "transaction TIP with envelope not success => processing for collection",
			body:       `{"status":{"code":"400","success":false,"message":"rejected"},"data":{"transaction":{"id":"t11","status":"TIP","statusCode":"DP00800001005"}}}`,
			wantOK:     false,
			wantStatus: paykit.StatusProcessing,
			wantErr:    paykit.ErrProcessingError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
			resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "ref"})
			if err != nil {
				t.Fatalf("Charge error: %v", err)
			}
			if resp.Success != tt.wantOK {
				t.Fatalf("success=%v want %v (status=%s code=%s)", resp.Success, tt.wantOK, resp.Status, resp.ErrorCode)
			}
			if resp.Status != tt.wantStatus {
				t.Fatalf("status=%s want %s", resp.Status, tt.wantStatus)
			}
			if resp.ErrorCode != tt.wantErr {
				t.Fatalf("errorCode=%q want %q", resp.ErrorCode, tt.wantErr)
			}
		})
	}
}

func TestGatewayChargeProviderRejectionMapsAirtelErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":{"code":"200","success":true,"message":"ok"},"data":{"transaction":{"id":"t1","status":"TF","statusCode":"DP00800001007","message":"Insufficient balance"}}}`))
	}))
	defer server.Close()
	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})

	resp, err := gw.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "ref"})
	if err != nil {
		t.Fatalf("expected nil error for provider rejection, got %v", err)
	}
	if resp.Success {
		t.Fatalf("expected failure response")
	}
	if resp.Status != paykit.StatusFailed {
		t.Fatalf("status: %s", resp.Status)
	}
	if resp.ErrorCode != paykit.ErrInsufficientFunds {
		t.Fatalf("error code: %q", resp.ErrorCode)
	}
}

func TestGatewayChargeValidationErrors(t *testing.T) {
	gw := &Gateway{client: &Client{}, cfg: Config{Country: "KE", Currency: "KES"}}
	tests := []struct {
		name string
		req  *paykit.ChargeRequest
		want string
	}{
		{"nil request", nil, "cannot be nil"},
		{"zero amount", &paykit.ChargeRequest{Amount: paykit.NewKES(0), Phone: "0712345678"}, "greater than zero"},
		{"currency mismatch", &paykit.ChargeRequest{Amount: paykit.NewMoney(100, "USD"), Phone: "0712345678"}, "unsupported currency"},
		{"invalid phone", &paykit.ChargeRequest{Amount: paykit.NewKES(1), Phone: "abc"}, "invalid phone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := gw.Charge(context.Background(), tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err=%v want contains %q", err, tt.want)
			}
		})
	}
}

func TestGatewayChargeHTTPErrorsAndMalformedResponse(t *testing.T) {
	t.Run("non-2xx envelope", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"status":{"code":"DP00800001003","success":false,"message":"Invalid MSISDN"}}`))
		}))
		defer server.Close()
		gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
		_, err := gw.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
		if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "Invalid MSISDN") {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("malformed json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{not-json`))
		}))
		defer server.Close()
		gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
		_, err := gw.Charge(context.Background(), &paykit.ChargeRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
		if err == nil || !strings.Contains(err.Error(), "decode response") {
			t.Fatalf("err=%v", err)
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{"status":{"code":"200","success":true},"data":{"transaction":{"id":"t","status":"TIP"}}}`))
		}))
		defer server.Close()
		gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES"})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := gw.Charge(ctx, &paykit.ChargeRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
		if err == nil {
			t.Fatalf("expected error")
		}
	})
}

func TestGatewayDisburseSuccessProcessing(t *testing.T) {
	var gotMethod, gotPath, gotCountry, gotCurrency string
	var gotBody DisbursementRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotCountry = r.Header.Get("X-Country")
		gotCurrency = r.Header.Get("X-Currency")
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &gotBody)
		_, _ = w.Write([]byte(`{"status":{"code":"200","success":true,"message":"Accepted"},"data":{"transaction":{"id":"disb-1","status":"TIP","message":"Processing"}}}`))
	}))
	defer server.Close()

	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "UG", Currency: "UGX", DisbursementPIN: "1234"})
	resp, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{
		Amount:        paykit.NewMoney(2500, "UGX"),
		Phone:         "+256772000111",
		Reference:     "payout-1",
		RecipientName: "Jane Doe",
		Metadata:      map[string]string{"pin": "9999"},
	})
	if err != nil {
		t.Fatalf("Disburse error: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/standard/v1/disbursements/" {
		t.Fatalf("request: %s %s", gotMethod, gotPath)
	}
	if gotCountry != "UG" || gotCurrency != "UGX" {
		t.Fatalf("headers: %s %s", gotCountry, gotCurrency)
	}
	if gotBody.PIN != "9999" {
		t.Fatalf("pin not taken from metadata override: %q", gotBody.PIN)
	}
	if gotBody.Payee.MSISDN != "772000111" || gotBody.Payee.FirstName != "Jane" || gotBody.Payee.LastName != "Doe" {
		t.Fatalf("payee mapping: %+v", gotBody.Payee)
	}
	if gotBody.Transaction.Amount != "2500" || gotBody.Transaction.Type != "Disbursement" {
		t.Fatalf("transaction mapping: %+v", gotBody.Transaction)
	}
	if !resp.Success || resp.Status != paykit.StatusProcessing {
		t.Fatalf("unexpected response: success=%v status=%s", resp.Success, resp.Status)
	}
	if resp.TransactionID != "disb-1" || resp.ErrorCode != "" {
		t.Fatalf("resp: %+v", resp)
	}
}

func TestGatewayDisburseProviderRejectionMapsAirtelErrorCode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":{"code":"200","success":true},"data":{"transaction":{"id":"d2","status":"TF","statusCode":"DP00900001007","message":"Insufficient funds"}}}`))
	}))
	defer server.Close()
	gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES", DisbursementPIN: "1234"})
	resp, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Success || resp.Status != paykit.StatusFailed || resp.ErrorCode != paykit.ErrInsufficientFunds {
		t.Fatalf("resp: success=%v status=%s code=%s", resp.Success, resp.Status, resp.ErrorCode)
	}
}

func TestGatewayDisburseValidationErrors(t *testing.T) {
	gw := &Gateway{client: &Client{}, cfg: Config{Country: "KE", Currency: "KES"}}
	tests := []struct {
		name string
		req  *paykit.DisbursementRequest
		want string
	}{
		{"nil request", nil, "cannot be nil"},
		{"bad amount", &paykit.DisbursementRequest{Amount: paykit.NewKES(0), Phone: "0712345678"}, "greater than zero"},
		{"currency mismatch", &paykit.DisbursementRequest{Amount: paykit.NewMoney(100, "USD"), Phone: "0712345678"}, "unsupported currency"},
		{"invalid phone", &paykit.DisbursementRequest{Amount: paykit.NewKES(1), Phone: "x"}, "invalid recipient phone"},
		{"missing pin", &paykit.DisbursementRequest{Amount: paykit.NewKES(1), Phone: "0712345678"}, "PIN is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := gw.Disburse(context.Background(), tt.req)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err=%v want %q", err, tt.want)
			}
		})
	}
}

func TestGatewayDisburseHTTPErrorsAndMalformedResponse(t *testing.T) {
	t.Run("http error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":{"code":"401","success":false,"message":"Unauthorized"}}`))
		}))
		defer server.Close()
		gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES", DisbursementPIN: "1234"})
		_, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
		if err == nil || !strings.Contains(err.Error(), "401") {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("malformed json", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(`{bad`))
		}))
		defer server.Close()
		gw := newTestGateway(t, server, &stubTokenProvider{token: "tok"}, Config{Country: "KE", Currency: "KES", DisbursementPIN: "1234"})
		_, err := gw.Disburse(context.Background(), &paykit.DisbursementRequest{Amount: paykit.NewKES(10), Phone: "0712345678", Reference: "r"})
		if err == nil || !strings.Contains(err.Error(), "decode response") {
			t.Fatalf("err=%v", err)
		}
	})
}

func TestGatewayRefundNotSupported(t *testing.T) {
	gw := &Gateway{client: &Client{}, cfg: Config{Country: "KE", Currency: "KES"}}
	_, err := gw.Refund(context.Background(), &paykit.RefundRequest{TransactionID: "tx1"})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "not supported") {
		t.Fatalf("err=%v", err)
	}
}
