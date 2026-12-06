package mpesa_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/mpesa"
)

var (
	registerMpesaOnce sync.Once
	integrationCfg    atomic.Pointer[mpesa.Config]
)

func registerMpesaForIntegration(cfg mpesa.Config) {
	integrationCfg.Store(&cfg)
	registerMpesaOnce.Do(func() {
		paykit.Register("mpesa", func() (paykit.Gateway, error) {
			loaded := integrationCfg.Load()
			if loaded == nil {
				return nil, errors.New("mpesa integration config not initialized")
			}
			return mpesa.New(*loaded)
		})
	})
}

func TestMpesaIntegration(t *testing.T) {
	var rejectNextSTK atomic.Bool
	var oauthCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/oauth/v1/generate":
			if r.Method != http.MethodGet {
				t.Errorf("expected GET for oauth, got %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			user, pass, ok := r.BasicAuth()
			if !ok || user != "test-consumer-key" || pass != "test-consumer-secret" {
				t.Errorf("unexpected basic auth credentials: ok=%v user=%q", ok, user)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			oauthCalls.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"integration-token-123","expires_in":"3599"}`))

		case "/mpesa/stkpush/v1/processrequest":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST for stkpush, got %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if gotAuth := r.Header.Get("Authorization"); gotAuth != "Bearer integration-token-123" {
				t.Errorf("unexpected Authorization header: %q", gotAuth)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			var req mpesa.STKPushRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("failed to decode STKPushRequest: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.BusinessShortCode != "174379" {
				t.Errorf("expected BusinessShortCode 174379, got %q", req.BusinessShortCode)
			}
			if req.Amount != 100 {
				t.Errorf("expected Amount 100, got %d", req.Amount)
			}
			if req.PhoneNumber != "254712345678" || req.PartyA != "254712345678" {
				t.Errorf("unexpected normalized phone: PhoneNumber=%q PartyA=%q", req.PhoneNumber, req.PartyA)
			}
			if req.AccountReference != "INV-INTEG-001" {
				t.Errorf("expected AccountReference INV-INTEG-001, got %q", req.AccountReference)
			}
			if req.CallBackURL != "https://example.com/mpesa/callback" {
				t.Errorf("expected CallBackURL https://example.com/mpesa/callback, got %q", req.CallBackURL)
			}

			if rejectNextSTK.Swap(false) {
				_, _ = w.Write([]byte(`{
					"MerchantRequestID": "m-reject-001",
					"CheckoutRequestID": "ws_CO_REJECT_001",
					"ResponseCode": "1",
					"ResponseDescription": "Insufficient balance",
					"CustomerMessage": "The balance is insufficient for the transaction."
				}`))
				return
			}

			_, _ = w.Write([]byte(`{
				"MerchantRequestID": "m-integ-001",
				"CheckoutRequestID": "ws_CO_INTEG_001",
				"ResponseCode": "0",
				"ResponseDescription": "Success. Request accepted for processing",
				"CustomerMessage": "Success. Request accepted for processing"
			}`))

		case "/mpesa/stkpushquery/v1/query":
			if r.Method != http.MethodPost {
				t.Errorf("expected POST for stkpushquery, got %s", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if gotAuth := r.Header.Get("Authorization"); gotAuth != "Bearer integration-token-123" {
				t.Errorf("unexpected Authorization header: %q", gotAuth)
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			var req mpesa.STKPushQueryRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("failed to decode STKQueryRequest: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if req.CheckoutRequestID != "ws_CO_INTEG_001" {
				t.Errorf("expected CheckoutRequestID ws_CO_INTEG_001, got %q", req.CheckoutRequestID)
			}

			_, _ = w.Write([]byte(`{
				"ResponseCode": "0",
				"ResponseDescription": "The service request has been accepted successfully",
				"MerchantRequestID": "m-integ-001",
				"CheckoutRequestID": "ws_CO_INTEG_001",
				"ResultCode": "0",
				"ResultDesc": "The service request is processed successfully."
			}`))

		default:
			t.Errorf("unexpected request path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	cfg := mpesa.Config{
		ConsumerKey:       "test-consumer-key",
		ConsumerSecret:    "test-consumer-secret",
		Passkey:           "test-passkey",
		BusinessShortCode: "174379",
		BaseURL:           server.URL,
		CallbackURL:       "https://example.com/mpesa/callback",
		HTTPClient: paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyAutoGenerate,
		}),
	}

	registerMpesaForIntegration(cfg)

	ctx := context.Background()

	t.Run("registry lookup and charge flow", func(t *testing.T) {
		gw, err := paykit.Get("mpesa")
		if err != nil {
			t.Fatalf("paykit.Get(\"mpesa\") failed: %v", err)
		}
		if gw.Name() != "mpesa" {
			t.Fatalf("expected gateway name %q, got %q", "mpesa", gw.Name())
		}

		chargeResp, err := gw.Charge(ctx, &paykit.ChargeRequest{
			Amount:      paykit.NewKES(100),
			Phone:       "+254712345678",
			Reference:   "INV-INTEG-001",
			Description: "Integration test charge",
		})
		if err != nil {
			t.Fatalf("Charge failed: %v", err)
		}
		if !chargeResp.Success {
			t.Errorf("expected Success=true, got false (message=%q)", chargeResp.Message)
		}
		if chargeResp.TransactionID != "ws_CO_INTEG_001" {
			t.Errorf("expected TransactionID %q, got %q", "ws_CO_INTEG_001", chargeResp.TransactionID)
		}
		if chargeResp.CheckoutRequestID != "ws_CO_INTEG_001" {
			t.Errorf("expected CheckoutRequestID %q, got %q", "ws_CO_INTEG_001", chargeResp.CheckoutRequestID)
		}
		if chargeResp.Status != paykit.StatusPendingAction {
			t.Errorf("expected Status %q, got %q", paykit.StatusPendingAction, chargeResp.Status)
		}

		statusResp, err := gw.QueryStatus(ctx, &paykit.StatusRequest{
			TransactionID: chargeResp.TransactionID,
		})
		if err != nil {
			t.Fatalf("QueryStatus failed: %v", err)
		}
		if !statusResp.Success {
			t.Errorf("expected QueryStatus Success=true, got false")
		}
		if statusResp.Status != paykit.StatusSuccess {
			t.Errorf("expected QueryStatus Status %q, got %q", paykit.StatusSuccess, statusResp.Status)
		}
		if got := oauthCalls.Load(); got != 1 {
			t.Errorf("expected 1 cached OAuth token call, got %d", got)
		}
	})

	t.Run("direct constructor provider rejection", func(t *testing.T) {
		gw, err := mpesa.New(cfg)
		if err != nil {
			t.Fatalf("mpesa.New failed: %v", err)
		}

		rejectNextSTK.Store(true)
		chargeResp, err := gw.Charge(ctx, &paykit.ChargeRequest{
			Amount:      paykit.NewKES(100),
			Phone:       "0712345678",
			Reference:   "INV-INTEG-001",
			Description: "Integration test rejected charge",
		})
		if err != nil {
			t.Fatalf("expected nil transport error on provider rejection, got: %v", err)
		}
		if chargeResp.Success {
			t.Error("expected Success=false on provider rejection")
		}
		if chargeResp.Status != paykit.StatusFailed {
			t.Errorf("expected Status %q, got %q", paykit.StatusFailed, chargeResp.Status)
		}
		if chargeResp.TransactionID != "ws_CO_REJECT_001" {
			t.Errorf("expected TransactionID %q, got %q", "ws_CO_REJECT_001", chargeResp.TransactionID)
		}
	})
}
