package mpesa_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/mpesa"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
)

func newTestWebhookGateway(t *testing.T, verifyIP bool, allowedCIDRs []string) *mpesa.Gateway {
	t.Helper()
	gw, err := mpesa.New(mpesa.Config{
		ConsumerKey:       "test-key",
		ConsumerSecret:    "test-secret",
		Passkey:           "test-passkey",
		BusinessShortCode: "174379",
		VerifyOriginIP:    verifyIP,
		AllowedCIDRs:      allowedCIDRs,
	})
	if err != nil {
		t.Fatalf("mpesa.New() failed: %v", err)
	}
	return gw
}

func TestParseC2BCallback(t *testing.T) {
	eat := time.FixedZone("EAT", 3*60*60)

	t.Run("valid confirmation with decimal string amount", func(t *testing.T) {
		payload := `{
			"TransactionType": "Pay Bill",
			"TransID": "RKL1234567",
			"TransTime": "20260802140530",
			"TransAmount": "500.00",
			"BusinessShortCode": "600986",
			"BillRefNumber": "INV-1001",
			"InvoiceNumber": "INV-1001",
			"OrgAccountBalance": "49197.00",
			"ThirdPartyTransID": "TP-99",
			"MSISDN": "0712345678",
			"FirstName": "John",
			"MiddleName": "K",
			"LastName": "Doe"
		}`

		ev, err := mpesa.ParseC2BCallback([]byte(payload))
		if err != nil {
			t.Fatalf("ParseC2BCallback() error = %v", err)
		}

		if ev.Provider != "mpesa" {
			t.Errorf("Provider = %q, want %q", ev.Provider, "mpesa")
		}
		if ev.Type != paykit.EventC2BReceived {
			t.Errorf("Type = %q, want %q", ev.Type, paykit.EventC2BReceived)
		}
		if ev.Status != paykit.StatusSuccess {
			t.Errorf("Status = %q, want %q", ev.Status, paykit.StatusSuccess)
		}
		if ev.TransactionID != "RKL1234567" {
			t.Errorf("TransactionID = %q, want %q", ev.TransactionID, "RKL1234567")
		}
		if ev.Reference != "INV-1001" {
			t.Errorf("Reference = %q, want %q", ev.Reference, "INV-1001")
		}
		if ev.Amount.Amount() != 50000 || ev.Amount.Currency() != "KES" {
			t.Errorf("Amount = %v, want 50000 KES", ev.Amount)
		}
		if ev.Phone != "254712345678" {
			t.Errorf("Phone = %q, want %q", ev.Phone, "254712345678")
		}
		wantTS := time.Date(2026, 8, 2, 14, 5, 30, 0, eat)
		if !ev.Timestamp.Equal(wantTS) {
			t.Errorf("Timestamp = %v, want %v", ev.Timestamp, wantTS)
		}
		if len(ev.Raw) == 0 {
			t.Error("Raw should not be empty")
		}
		if ev.Metadata["firstName"] != "John" || ev.Metadata["transactionType"] != "Pay Bill" {
			t.Errorf("unexpected Metadata: %v", ev.Metadata)
		}
	})

	t.Run("numeric amount and fractional cents", func(t *testing.T) {
		payload := `{
			"TransID": "RKL999",
			"TransAmount": 250.5,
			"BillRefNumber": "ORDER-9",
			"MSISDN": "masked-msisdn"
		}`

		ev, err := mpesa.ParseC2BCallback([]byte(payload))
		if err != nil {
			t.Fatalf("ParseC2BCallback() error = %v", err)
		}
		if ev.Amount.Amount() != 25050 {
			t.Errorf("Amount = %d, want 25050", ev.Amount.Amount())
		}
		if ev.Phone != "masked-msisdn" {
			t.Errorf("Phone = %q, want %q", ev.Phone, "masked-msisdn")
		}
	})

	t.Run("error cases", func(t *testing.T) {
		cases := []struct {
			name    string
			payload string
		}{
			{name: "empty", payload: ""},
			{name: "invalid json", payload: "{bad"},
			{name: "trailing json", payload: `{"TransID":"1","TransAmount":"10"}{"extra":true}`},
			{name: "missing TransID", payload: `{"TransAmount":"100"}`},
			{name: "missing TransAmount", payload: `{"TransID":"1"}`},
			{name: "negative TransAmount", payload: `{"TransID":"1","TransAmount":"-50"}`},
			{name: "invalid TransTime", payload: `{"TransID":"1","TransAmount":"100","TransTime":"not-a-time"}`},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := mpesa.ParseC2BCallback([]byte(tc.payload)); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestParseResultCallback(t *testing.T) {
	eat := time.FixedZone("EAT", 3*60*60)

	t.Run("successful B2C result", func(t *testing.T) {
		payload := `{
			"Result": {
				"ResultType": 0,
				"ResultCode": 0,
				"ResultDesc": "The service request is processed successfully.",
				"OriginatorConversationID": "orig-123",
				"ConversationID": "conv-456",
				"TransactionID": "B2C_TX_789",
				"ResultParameters": {
					"ResultParameter": [
						{"Key": "TransactionAmount", "Value": 1500},
						{"Key": "ReceiverPartyPublicName", "Value": "254700000001 - Jane Doe"},
						{"Key": "TransactionCompletedDateTime", "Value": "02.08.2026 14:05:30"},
						{"Key": "B2CUtilityAccountAvailableFunds", "Value": "25000.00"}
					]
				}
			}
		}`

		ev, err := mpesa.ParseResultCallback([]byte(payload))
		if err != nil {
			t.Fatalf("ParseResultCallback() error = %v", err)
		}

		if ev.Provider != "mpesa" {
			t.Errorf("Provider = %q, want %q", ev.Provider, "mpesa")
		}
		if ev.Type != paykit.EventDisbursementCompleted {
			t.Errorf("Type = %q, want %q", ev.Type, paykit.EventDisbursementCompleted)
		}
		if ev.Status != paykit.StatusSuccess {
			t.Errorf("Status = %q, want %q", ev.Status, paykit.StatusSuccess)
		}
		if ev.ErrorCode != "" {
			t.Errorf("ErrorCode = %q, want empty", ev.ErrorCode)
		}
		if ev.TransactionID != "B2C_TX_789" {
			t.Errorf("TransactionID = %q, want %q", ev.TransactionID, "B2C_TX_789")
		}
		if ev.Reference != "orig-123" {
			t.Errorf("Reference = %q, want %q", ev.Reference, "orig-123")
		}
		if ev.Amount.Amount() != 150000 || ev.Amount.Currency() != "KES" {
			t.Errorf("Amount = %v, want 150000 KES", ev.Amount)
		}
		if ev.Phone != "254700000001" {
			t.Errorf("Phone = %q, want %q", ev.Phone, "254700000001")
		}
		wantTS := time.Date(2026, 8, 2, 14, 5, 30, 0, eat)
		if !ev.Timestamp.Equal(wantTS) {
			t.Errorf("Timestamp = %v, want %v", ev.Timestamp, wantTS)
		}
		if ev.Metadata["b2cUtilityAccountAvailableFunds"] != "25000.00" {
			t.Errorf("b2cUtilityAccountAvailableFunds = %v, want 25000.00", ev.Metadata["b2cUtilityAccountAvailableFunds"])
		}
		if ev.Metadata["receiverPartyPublicName"] != "254700000001 - Jane Doe" {
			t.Errorf("receiverPartyPublicName = %v", ev.Metadata["receiverPartyPublicName"])
		}
	})

	t.Run("failed B2C result maps error code", func(t *testing.T) {
		payload := `{
			"Result": {
				"ResultType": 0,
				"ResultCode": 2001,
				"ResultDesc": "The initiator information is invalid.",
				"OriginatorConversationID": "orig-fail",
				"ConversationID": "conv-fail",
				"TransactionID": "B2C_FAIL_1"
			}
		}`

		ev, err := mpesa.ParseResultCallback([]byte(payload))
		if err != nil {
			t.Fatalf("ParseResultCallback() error = %v", err)
		}

		if ev.Type != paykit.EventDisbursementFailed {
			t.Errorf("Type = %q, want %q", ev.Type, paykit.EventDisbursementFailed)
		}
		if ev.Status != paykit.StatusFailed {
			t.Errorf("Status = %q, want %q", ev.Status, paykit.StatusFailed)
		}
		if ev.ErrorCode != paykit.ErrInvalidPhoneNumber {
			t.Errorf("ErrorCode = %q, want %q", ev.ErrorCode, paykit.ErrInvalidPhoneNumber)
		}
	})

	t.Run("error cases", func(t *testing.T) {
		cases := []struct {
			name    string
			payload string
		}{
			{name: "empty", payload: ""},
			{name: "missing Result", payload: `{}`},
			{name: "missing ResultCode", payload: `{"Result":{"ResultDesc":"ok"}}`},
			{name: "invalid TransactionAmount", payload: `{"Result":{"ResultCode":0,"ResultParameters":{"ResultParameter":[{"Key":"TransactionAmount","Value":"bad"}]}}}`},
			{name: "invalid TransactionCompletedDateTime", payload: `{"Result":{"ResultCode":0,"ResultParameters":{"ResultParameter":[{"Key":"TransactionCompletedDateTime","Value":"bad"}]}}}`},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := mpesa.ParseResultCallback([]byte(tc.payload)); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})
}

func TestGateway_ParseAndVerify(t *testing.T) {
	gw := newTestWebhookGateway(t, false, nil)

	stkSuccess := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "mr-1",
				"CheckoutRequestID": "cr-1",
				"ResultCode": 0,
				"ResultDesc": "The service request is processed successfully.",
				"CallbackMetadata": {
					"Item": [
						{"Name": "Amount", "Value": 500},
						{"Name": "MpesaReceiptNumber", "Value": "ABC123XYZ"},
						{"Name": "TransactionDate", "Value": 20260802140530},
						{"Name": "PhoneNumber", "Value": 254700000000}
					]
				}
			}
		}
	}`

	stkCancelled := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "mr-2",
				"CheckoutRequestID": "cr-2",
				"ResultCode": 1032,
				"ResultDesc": "Request cancelled by user"
			}
		}
	}`

	stkTimeout := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "mr-3",
				"CheckoutRequestID": "cr-3",
				"ResultCode": 1037,
				"ResultDesc": "DS timeout user cannot be reached"
			}
		}
	}`

	stkFailed := `{
		"Body": {
			"stkCallback": {
				"MerchantRequestID": "mr-4",
				"CheckoutRequestID": "cr-4",
				"ResultCode": 1,
				"ResultDesc": "The balance is insufficient for the transaction."
			}
		}
	}`

	c2bPayload := `{
		"TransactionType": "Pay Bill",
		"TransID": "C2B123",
		"TransTime": "20260802140530",
		"TransAmount": "300.00",
		"BillRefNumber": "ACC-1",
		"MSISDN": "254712345678"
	}`

	b2cPayload := `{
		"Result": {
			"ResultType": 0,
			"ResultCode": 0,
			"ResultDesc": "Success",
			"OriginatorConversationID": "orig-1",
			"ConversationID": "conv-1",
			"TransactionID": "B2C123",
			"ResultParameters": {
				"ResultParameter": [
					{"Key": "TransactionAmount", "Value": 1000}
				]
			}
		}
	}`

	tests := []struct {
		name       string
		body       string
		wantType   paykit.EventType
		wantStatus paykit.TransactionStatus
		wantErr    string
		wantTxID   string
		wantAmt    int64
	}{
		{
			name:       "STK Push success",
			body:       stkSuccess,
			wantType:   paykit.EventChargeCompleted,
			wantStatus: paykit.StatusSuccess,
			wantTxID:   "ABC123XYZ",
			wantAmt:    50000,
		},
		{
			name:       "STK Push cancelled",
			body:       stkCancelled,
			wantType:   paykit.EventChargeFailed,
			wantStatus: paykit.StatusCancelled,
			wantErr:    paykit.ErrUserCancelled,
		},
		{
			name:       "STK Push timeout",
			body:       stkTimeout,
			wantType:   paykit.EventChargeFailed,
			wantStatus: paykit.StatusTimeout,
			wantErr:    paykit.ErrPinTimeout,
		},
		{
			name:       "STK Push failed",
			body:       stkFailed,
			wantType:   paykit.EventChargeFailed,
			wantStatus: paykit.StatusFailed,
			wantErr:    paykit.ErrInsufficientFunds,
		},
		{
			name:       "C2B confirmation",
			body:       c2bPayload,
			wantType:   paykit.EventC2BReceived,
			wantStatus: paykit.StatusSuccess,
			wantTxID:   "C2B123",
			wantAmt:    30000,
		},
		{
			name:       "B2C result",
			body:       b2cPayload,
			wantType:   paykit.EventDisbursementCompleted,
			wantStatus: paykit.StatusSuccess,
			wantTxID:   "B2C123",
			wantAmt:    100000,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(tc.body))
			ev, err := gw.ParseAndVerify(req)
			if err != nil {
				t.Fatalf("ParseAndVerify() error = %v", err)
			}
			if ev.Provider != "mpesa" {
				t.Errorf("Provider = %q, want %q", ev.Provider, "mpesa")
			}
			if ev.Type != tc.wantType {
				t.Errorf("Type = %q, want %q", ev.Type, tc.wantType)
			}
			if ev.Status != tc.wantStatus {
				t.Errorf("Status = %q, want %q", ev.Status, tc.wantStatus)
			}
			if ev.ErrorCode != tc.wantErr {
				t.Errorf("ErrorCode = %q, want %q", ev.ErrorCode, tc.wantErr)
			}
			if tc.wantTxID != "" && ev.TransactionID != tc.wantTxID {
				t.Errorf("TransactionID = %q, want %q", ev.TransactionID, tc.wantTxID)
			}
			if tc.wantAmt > 0 && ev.Amount.Amount() != tc.wantAmt {
				t.Errorf("Amount = %d, want %d", ev.Amount.Amount(), tc.wantAmt)
			}
			if len(ev.Raw) == 0 {
				t.Error("Raw should not be empty")
			}
		})
	}

	t.Run("VerifyOriginIP default Safaricom CIDRs", func(t *testing.T) {
		ipGw := newTestWebhookGateway(t, true, nil)

		allowedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		allowedReq.RemoteAddr = "196.201.214.1:43212"
		if _, err := ipGw.ParseAndVerify(allowedReq); err != nil {
			t.Fatalf("expected allowed Safaricom IP, got error: %v", err)
		}

		deniedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		deniedReq.RemoteAddr = "10.0.0.5:43212"
		if _, err := ipGw.ParseAndVerify(deniedReq); err == nil {
			t.Fatal("expected error for non-Safaricom IP, got nil")
		}
	})

	t.Run("VerifyOriginIP custom AllowedCIDRs", func(t *testing.T) {
		customGw := newTestWebhookGateway(t, true, []string{"10.20.0.0/16"})

		allowedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		allowedReq.RemoteAddr = "10.20.1.42:12345"
		if _, err := customGw.ParseAndVerify(allowedReq); err != nil {
			t.Fatalf("expected allowed custom IP, got error: %v", err)
		}

		deniedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		deniedReq.RemoteAddr = "196.201.214.1:43212"
		if _, err := customGw.ParseAndVerify(deniedReq); err == nil {
			t.Fatal("expected error for IP outside custom AllowedCIDRs, got nil")
		}
	})

	t.Run("invalid inputs", func(t *testing.T) {
		if _, err := gw.ParseAndVerify(nil); err == nil {
			t.Error("expected error for nil request")
		}
		reqNilBody := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", nil)
		reqNilBody.Body = nil
		if _, err := gw.ParseAndVerify(reqNilBody); err == nil {
			t.Error("expected error for nil body")
		}
		reqEmpty := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader("   "))
		if _, err := gw.ParseAndVerify(reqEmpty); err == nil {
			t.Error("expected error for empty body")
		}
		reqUnknown := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(`{"foo":"bar"}`))
		if _, err := gw.ParseAndVerify(reqUnknown); err == nil {
			t.Error("expected error for unrecognized payload")
		}
	})

	t.Run("integration with webhook.NewReceiver", func(t *testing.T) {
		var received []*paykit.Event
		receiver := webhook.NewReceiver(
			map[string]paykit.WebhookHandler{
				"mpesa": gw,
			},
			func(_ context.Context, ev *paykit.Event) error {
				received = append(received, ev)
				return nil
			},
		)

		for _, payload := range []string{stkSuccess, c2bPayload, b2cPayload} {
			req := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(payload))
			rec := httptest.NewRecorder()
			receiver.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("ServeHTTP() status = %d, want 200; body=%s", rec.Code, rec.Body.String())
			}
		}

		if len(received) != 3 {
			t.Fatalf("received %d events, want 3", len(received))
		}
		if received[0].Type != paykit.EventChargeCompleted {
			t.Errorf("event 0 type = %q, want %q", received[0].Type, paykit.EventChargeCompleted)
		}
		if received[1].Type != paykit.EventC2BReceived {
			t.Errorf("event 1 type = %q, want %q", received[1].Type, paykit.EventC2BReceived)
		}
		if received[2].Type != paykit.EventDisbursementCompleted {
			t.Errorf("event 2 type = %q, want %q", received[2].Type, paykit.EventDisbursementCompleted)
		}
	})
}

func TestWebhookEdgeCases(t *testing.T) {
	eat := time.FixedZone("EAT", 3*60*60)

	t.Run("nil gateway receiver", func(t *testing.T) {
		var nilGw *mpesa.Gateway
		req := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(`{"TransID":"T1","TransAmount":"10"}`))
		if _, err := nilGw.ParseAndVerify(req); err == nil {
			t.Fatal("expected error for nil gateway receiver, got nil")
		}
	})

	t.Run("explicit null dispatch fields", func(t *testing.T) {
		gw := newTestWebhookGateway(t, false, nil)
		for _, payload := range []string{
			`{"Result": null}`,
			`{"Body": {"stkCallback": null}}`,
		} {
			req := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(payload))
			if _, err := gw.ParseAndVerify(req); err == nil {
				t.Errorf("expected error for payload %s, got nil", payload)
			}
		}
	})

	t.Run("amount decimal, overflow, and zero-amount handling", func(t *testing.T) {
		invalidAmounts := []struct {
			name string
			raw  string
		}{
			{name: "more than 2 decimal places", raw: `"10.123"`},
			{name: "scientific notation", raw: `"1e2"`},
			{name: "null", raw: `null`},
			{name: "int64 overflow", raw: `"999999999999999999"`},
		}
		for _, tc := range invalidAmounts {
			t.Run(tc.name, func(t *testing.T) {
				payload := `{"TransID":"RKL001","TransAmount":` + tc.raw + `}`
				if _, err := mpesa.ParseC2BCallback([]byte(payload)); err == nil {
					t.Errorf("expected error for TransAmount=%s, got nil", tc.raw)
				}
			})
		}

		for _, zeroRaw := range []string{`"0"`, `"0.00"`} {
			payload := `{"TransID":"RKL000","TransAmount":` + zeroRaw + `}`
			ev, err := mpesa.ParseC2BCallback([]byte(payload))
			if err != nil {
				t.Fatalf("expected zero-amount %s to succeed, got %v", zeroRaw, err)
			}
			if ev.Amount.Amount() != 0 || ev.Amount.Currency() != "KES" {
				t.Errorf("got Amount=%v, want 0 KES", ev.Amount)
			}
		}
	})

	t.Run("ParseResultCallback string ResultCode, ConversationID fallback, timestamps, and non-phone party", func(t *testing.T) {
		successPayload := `{
			"Result": {
				"ResultType": 0,
				"ResultCode": "0",
				"ResultDesc": "Success",
				"OriginatorConversationID": "",
				"ConversationID": "AG_CONV_FALLBACK",
				"TransactionID": "TX_STR_0",
				"ResultParameters": {
					"ResultParameter": [
						{"Key": "TransactionAmount", "Value": "0.00"},
						{"Key": "ReceiverPartyPublicName", "Value": "600000 - Business"},
						{"Key": "TransactionCompletedDateTime", "Value": "20260802140530"}
					]
				}
			}
		}`
		ev, err := mpesa.ParseResultCallback([]byte(successPayload))
		if err != nil {
			t.Fatalf("ParseResultCallback() failed: %v", err)
		}
		if ev.Type != paykit.EventDisbursementCompleted || ev.Status != paykit.StatusSuccess {
			t.Errorf("got type=%q status=%q, want disbursement.completed / success", ev.Type, ev.Status)
		}
		if ev.Reference != "AG_CONV_FALLBACK" {
			t.Errorf("Reference = %q, want AG_CONV_FALLBACK", ev.Reference)
		}
		if ev.Phone != "" {
			t.Errorf("Phone = %q, want empty for non-phone ReceiverPartyPublicName", ev.Phone)
		}
		if ev.Metadata["receiverPartyPublicName"] != "600000 - Business" {
			t.Errorf("Metadata[receiverPartyPublicName] = %v, want 600000 - Business", ev.Metadata["receiverPartyPublicName"])
		}
		wantTS := time.Date(2026, 8, 2, 14, 5, 30, 0, eat)
		if !ev.Timestamp.Equal(wantTS) {
			t.Errorf("Timestamp = %v, want %v", ev.Timestamp, wantTS)
		}

		failedRFC3339Payload := `{
			"Result": {
				"ResultType": 0,
				"ResultCode": "2001",
				"ResultDesc": "The initiator information is invalid.",
				"OriginatorConversationID": "ORIG-2001",
				"TransactionID": "TX_STR_2001",
				"ResultParameters": {
					"ResultParameter": [
						{"Key": "TransactionCompletedDateTime", "Value": "2026-08-02T14:05:30+03:00"}
					]
				}
			}
		}`
		evFail, err := mpesa.ParseResultCallback([]byte(failedRFC3339Payload))
		if err != nil {
			t.Fatalf("ParseResultCallback() failed: %v", err)
		}
		if evFail.Type != paykit.EventDisbursementFailed || evFail.Status != paykit.StatusFailed {
			t.Errorf("got type=%q status=%q, want disbursement.failed / failed", evFail.Type, evFail.Status)
		}
		wantErrCode := paykit.MapGatewayErrorCode("mpesa", "2001")
		if evFail.ErrorCode != wantErrCode {
			t.Errorf("ErrorCode = %q, want %q", evFail.ErrorCode, wantErrCode)
		}
		if !evFail.Timestamp.Equal(wantTS) {
			t.Errorf("RFC3339 Timestamp = %v, want %v", evFail.Timestamp, wantTS)
		}
	})

	t.Run("VerifyOriginIP bare IP, empty RemoteAddr, invalid AllowedCIDRs, and slice isolation", func(t *testing.T) {
		c2bPayload := `{"TransID":"RKL999","TransAmount":"100.00","MSISDN":"254712345678"}`
		ipGw := newTestWebhookGateway(t, true, nil)

		bareIPReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		bareIPReq.RemoteAddr = "196.201.214.1"
		if _, err := ipGw.ParseAndVerify(bareIPReq); err != nil {
			t.Fatalf("expected bare Safaricom IP to pass, got %v", err)
		}

		emptyIPReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		emptyIPReq.RemoteAddr = ""
		if _, err := ipGw.ParseAndVerify(emptyIPReq); err == nil {
			t.Fatal("expected error for empty RemoteAddr, got nil")
		}

		for _, badCIDR := range []string{"10.20.0.1", "not-a-cidr", ""} {
			if _, err := mpesa.New(mpesa.Config{
				ConsumerKey:       "k",
				ConsumerSecret:    "s",
				Passkey:           "p",
				BusinessShortCode: "174379",
				AllowedCIDRs:      []string{badCIDR},
			}); err == nil {
				t.Errorf("mpesa.New() with invalid CIDR %q: expected error, got nil", badCIDR)
			}

			client := mpesa.NewMpesaClient("https://sandbox.safaricom.co.ke", paykit.NewHTTPClient(paykit.HTTPClientConfig{}), "p", nil)
			if _, err := mpesa.NewWithClient(client, mpesa.Config{
				BusinessShortCode: "174379",
				AllowedCIDRs:      []string{badCIDR},
			}); err == nil {
				t.Errorf("mpesa.NewWithClient() with invalid CIDR %q: expected error, got nil", badCIDR)
			}
		}

		cidrs := []string{"10.20.0.0/16"}
		isolatedGw := newTestWebhookGateway(t, true, cidrs)
		cidrs[0] = "192.168.0.0/16"

		origAllowedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		origAllowedReq.RemoteAddr = "10.20.1.5:1234"
		if _, err := isolatedGw.ParseAndVerify(origAllowedReq); err != nil {
			t.Fatalf("expected original CIDR 10.20.0.0/16 to remain active after slice mutation, got %v", err)
		}

		mutatedReq := httptest.NewRequest(http.MethodPost, "/webhooks/mpesa", strings.NewReader(c2bPayload))
		mutatedReq.RemoteAddr = "192.168.1.5:1234"
		if _, err := isolatedGw.ParseAndVerify(mutatedReq); err == nil {
			t.Fatal("mutated caller slice should not affect pre-parsed Gateway AllowedCIDRs")
		}
	})
}
