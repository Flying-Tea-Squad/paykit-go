package mpesa

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTokenProvider struct{}

func TestSTKPushUsesCorrectendpoint(t *testing.T) {
	var (
		method string
		path   string
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method = r.Method
		path = r.URL.Path

		w.Header().Set("Content-Type", "application/json")

		_, _ = w.Write([]byte(`{
		"SellerRequestID": "123",
		"OutRequestID":"456",
		"Response":"0",
		"Description":"Success",
		"Message": "Accepted"
		}`))
	}))

	defer server.Close()

	client := &Client{
		baseURL:      server.URL,
		httpClient:   testHTTPClient(server.Client()),
		passkey:      "test-passkey",
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		AccountReference:  "INV001",
		TransactionDesc:   "Payment",
	}

	_, err := client.STKPush(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if method != http.MethodPost {
		t.Errorf("expected POST, got %s", method)
	}

	actPath := "/mpesa/stkpush/v1/processrequest"

	if path != actPath {
		t.Errorf("expected this path %q, got %q", actPath, path)
	}
}

func TestSTKPushParsesSuccessResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		_, _ = w.Write([]byte(`{
			"MerchantRequestID":"123",
			"CheckoutRequestID":"456",
			"ResponseCode":"0",
			"ResponseDescription":"Success",
			"CustomerMessage":"Accepted"
		}`))
	}))
	defer server.Close()

	client := &Client{
		baseURL:      server.URL,
		httpClient:   testHTTPClient(server.Client()),
		passkey:      "test-passkey",
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		AccountReference:  "INV001",
		TransactionDesc:   "Payment",
	}

	resp, err := client.STKPush(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.MerchantRequestID != "123" {
		t.Errorf("expected MerchantRequestID to be %q, got %q", "123", resp.MerchantRequestID)
	}

	if resp.CheckoutRequestID != "456" {
		t.Errorf("expected CheckoutRequestID   %q, got %q", "456", resp.CheckoutRequestID)
	}

	if resp.ResponseCode != "0" {
		t.Errorf("expected ResponseCode %q, got %q", "0", resp.ResponseCode)
	}
	if resp.CustomerMessage != "Accepted" {
		t.Errorf("expected CustomerMessage%q, got %q", "Accepted", resp.CustomerMessage)
	}
}

func TestSTKPushIncludesIdempotencyHeader(t *testing.T) {
	var (
		authorization  string
		idempotencyKey string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		idempotencyKey = r.Header.Get("Idempotency-Key")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"MerchantRequestID":"123",
			"CheckoutRequestID":"456",
			"ResponseCode":"0",
			"ResponseDescription":"Success",
			"CustomerMessage":"Accepted"
		}`))
	}))

	defer server.Close()

	client := &Client{
		baseURL:      server.URL,
		httpClient:   testHTTPClient(server.Client()),
		passkey:      "test-passkey",
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		IdempotencyKey:    "stk-push-001",
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		AccountReference:  "INV001",
		TransactionDesc:   "Payment",
	}

	_, err := client.STKPush(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if idempotencyKey != "stk-push-001" {
		t.Errorf("expected Idempotency-Key header %q, got %q", "stk-push-001", idempotencyKey)
	}

	if authorization != "Bearer test-token" {
		t.Errorf("expected Authorization header %q, got %q", "Bearer test-token", authorization)
	}
}

func TestSTKPushGeneratesTimestampPassword(t *testing.T) {
	const passkey = "known-passkey"

	var received STKPushRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"MerchantRequestID":"123",
			"CheckoutRequestID":"456",
			"ResponseCode":"0",
			"ResponseDescription":"Success",
			"CustomerMessage":"Accepted"
		}`))
	}))

	defer server.Close()

	client := &Client{
		baseURL:      server.URL,
		httpClient:   testHTTPClient(server.Client()),
		passkey:      passkey,
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		AccountReference:  "INV001",
		TransactionDesc:   "Payment",
	}

	_, err := client.STKPush(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	parsedTime, err := time.Parse("20060102150405", received.Timestamp)
	if err != nil {
		t.Fatalf("expected a valid timestamp, got %q: %v", received.Timestamp, err)
	}

	if parsedTime.IsZero() {
		t.Fatal("expected parsed timestamp to be non-zero")
	}

	wantPassword := base64.StdEncoding.EncodeToString([]byte(
		req.BusinessShortCode + passkey + received.Timestamp,
	))
	if received.Password != wantPassword {
		t.Errorf("expected password %q, got %q", wantPassword, received.Password)
	}
}

func TestSTKPushReturnsErrorForNon2xxResponse(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
	}{
		{name: "client error", statusCode: http.StatusBadRequest},
		{name: "server error", statusCode: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer server.Close()

			client := &Client{
				baseURL:      server.URL,
				httpClient:   testHTTPClient(server.Client()),
				passkey:      "test-passkey",
				tokenManager: fakeTokenProvider{},
			}

			resp, err := client.STKPush(context.Background(), STKPushRequest{
				BusinessShortCode: "174379",
				Amount:            1,
				PartyA:            "254700000001",
				PartyB:            "174379",
				PhoneNumber:       "254700000001",
				CallBackURL:       "https://example.com/callback",
				AccountReference:  "INV001",
				TransactionDesc:   "Payment",
			})
			if resp != nil {
				t.Fatalf("expected nil response, got %#v", resp)
			}

			wantErr := fmt.Sprintf("unexpected status code: %d", tt.statusCode)
			if err == nil || err.Error() != wantErr {
				t.Fatalf("expected error %q, got %v", wantErr, err)
			}
		})
	}
}

func (f fakeTokenProvider) GetAccessToken(ctx context.Context) (string, error) {
	return "test-token", nil
}

func TestNewClient_DefaultHTTPClientOptionalIdempotency(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"MerchantRequestID":"123",
			"CheckoutRequestID":"456",
			"ResponseCode":"0",
			"ResponseDescription":"Success",
			"CustomerMessage":"Accepted"
		}`))
	}))
	defer server.Close()

	client := NewClient(server.URL, nil, "test-passkey", fakeTokenProvider{})
	if client.httpClient == nil {
		t.Fatal("expected non-nil default httpClient")
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		AccountReference:  "INV001",
		TransactionDesc:   "Payment",
	}

	// Should succeed without IdempotencyKey because default policy is IdempotencyPolicyOptional.
	if _, err := client.STKPush(context.Background(), req); err != nil {
		t.Fatalf("expected STKPush without IdempotencyKey to succeed with default client, got %v", err)
	}
}

func TestSTKPushValidations(t *testing.T) {
	validReq := func() STKPushRequest {
		return STKPushRequest{
			BusinessShortCode: "174379",
			Amount:            100,
			PartyA:            "254700000001",
			PartyB:            "174379",
			PhoneNumber:       "254700000001",
			CallBackURL:       "https://example.com/callback",
		}
	}

	tests := []struct {
		name    string
		passkey string
		mutate  func(*STKPushRequest)
	}{
		{
			name:    "missing business short code",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.BusinessShortCode = "  " },
		},
		{
			name:    "zero amount",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.Amount = 0 },
		},
		{
			name:    "negative amount",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.Amount = -10 },
		},
		{
			name:    "missing party A",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.PartyA = "" },
		},
		{
			name:    "missing party B",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.PartyB = "" },
		},
		{
			name:    "missing phone number",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.PhoneNumber = "" },
		},
		{
			name:    "missing callback URL",
			passkey: "test-passkey",
			mutate:  func(r *STKPushRequest) { r.CallBackURL = "" },
		},
		{
			name:    "missing passkey when password omitted",
			passkey: "",
			mutate:  func(r *STKPushRequest) {},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &Client{
				baseURL:      "http://localhost",
				httpClient:   testHTTPClient(http.DefaultClient),
				passkey:      tt.passkey,
				tokenManager: fakeTokenProvider{},
			}
			req := validReq()
			tt.mutate(&req)

			if _, err := client.STKPush(context.Background(), req); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tt.name)
			}
		})
	}
}

func TestSTKPushTrailingSlashBaseURL(t *testing.T) {
	var requestURI string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestURI = r.RequestURI
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseCode":"0"}`))
	}))
	defer server.Close()

	client := &Client{
		baseURL:      server.URL + "///",
		httpClient:   testHTTPClient(server.Client()),
		passkey:      "test-passkey",
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
	}

	if _, err := client.STKPush(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantURI := "/mpesa/stkpush/v1/processrequest"
	if requestURI != wantURI {
		t.Errorf("expected request URI %q, got %q", wantURI, requestURI)
	}
}

func TestSTKPushPreservesPreSuppliedTimestampAndPassword(t *testing.T) {
	var received STKPushRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("failed to decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ResponseCode":"0"}`))
	}))
	defer server.Close()

	client := &Client{
		baseURL:      server.URL,
		httpClient:   testHTTPClient(server.Client()),
		passkey:      "", // Should not be required when Password is pre-supplied.
		tokenManager: fakeTokenProvider{},
	}

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            1,
		PartyA:            "254700000001",
		PartyB:            "174379",
		PhoneNumber:       "254700000001",
		CallBackURL:       "https://example.com/callback",
		Timestamp:         "20260101120000",
		Password:          "custom-password",
	}

	if _, err := client.STKPush(context.Background(), req); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if received.Timestamp != "20260101120000" {
		t.Errorf("expected preserved Timestamp %q, got %q", "20260101120000", received.Timestamp)
	}
	if received.Password != "custom-password" {
		t.Errorf("expected preserved Password %q, got %q", "custom-password", received.Password)
	}
}

func loadMpesaFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func TestMpesaFixturesDecodeCleanly(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		target  func() any
		check   func(t *testing.T, v any)
	}{
		{
			name:    "stk_push_success",
			fixture: "stk_push_success.json",
			target:  func() any { return &STKPushResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*STKPushResponse)
				if resp.ResponseCode != "0" || resp.CheckoutRequestID == "" {
					t.Fatalf("unexpected STKPushResponse: %+v", resp)
				}
			},
		},
		{
			name:    "stk_query_success",
			fixture: "stk_query_success.json",
			target:  func() any { return &STKPushQueryResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*STKPushQueryResponse)
				if resp.ResultCode != "0" || resp.CheckoutRequestID == "" {
					t.Fatalf("unexpected STKPushQueryResponse: %+v", resp)
				}
			},
		},
		{
			name:    "stk_query_pending",
			fixture: "stk_query_pending.json",
			target:  func() any { return &STKPushQueryResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*STKPushQueryResponse)
				if resp.ResultCode != "1037" {
					t.Fatalf("expected ResultCode 1037, got %q", resp.ResultCode)
				}
			},
		},
		{
			name:    "b2c_success",
			fixture: "b2c_success.json",
			target:  func() any { return &B2CResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*B2CResponse)
				if resp.ResponseCode != "0" || resp.ConversationID == "" {
					t.Fatalf("unexpected B2CResponse: %+v", resp)
				}
			},
		},
		{
			name:    "balance_success",
			fixture: "balance_success.json",
			target:  func() any { return &BalanceResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*BalanceResponse)
				if resp.ResponseCode != "0" || resp.ConversationID == "" {
					t.Fatalf("unexpected BalanceResponse: %+v", resp)
				}
			},
		},
		{
			name:    "qr_success",
			fixture: "qr_success.json",
			target:  func() any { return &DynamicQRResponse{} },
			check: func(t *testing.T, v any) {
				resp := v.(*DynamicQRResponse)
				if resp.ResponseCode != "00" || resp.QRCode == "" {
					t.Fatalf("unexpected DynamicQRResponse: %+v", resp)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := loadMpesaFixture(t, tt.fixture)
			target := tt.target()
			if err := json.Unmarshal(data, target); err != nil {
				t.Fatalf("unmarshal %s: %v", tt.fixture, err)
			}
			tt.check(t, target)
		})
	}
}

func TestMpesaClientEndpointsWithFixtures(t *testing.T) {
	tests := []struct {
		name           string
		wantMethod     string
		wantPath       string
		statusCode     int
		fixture        string
		inlineBody     string
		wantErr        bool
		wantErrContain string
		assertRequest  func(t *testing.T, body []byte)
		invoke         func(ctx context.Context, c *Client) error
	}{
		{
			name:       "STKPush success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/stkpush/v1/processrequest",
			statusCode: http.StatusOK,
			fixture:    "stk_push_success.json",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got STKPushRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal STKPushRequest: %v", err)
				}
				if got.BusinessShortCode != "174379" || got.Amount != 100 || got.PartyA != "254712345678" || got.PartyB != "174379" || got.PhoneNumber != "254712345678" {
					t.Errorf("unexpected STKPushRequest fields: %+v", got)
				}
				if got.CallBackURL != "https://example.test/callback" || got.AccountReference != "INV-1" || got.TransactionDesc != "Test" {
					t.Errorf("unexpected STKPushRequest metadata fields: %+v", got)
				}
				if got.Password == "" || got.Timestamp == "" {
					t.Errorf("expected generated Password and Timestamp, got password=%q timestamp=%q", got.Password, got.Timestamp)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.STKPush(ctx, STKPushRequest{
					BusinessShortCode: "174379",
					Amount:            100,
					PartyA:            "254712345678",
					PartyB:            "174379",
					PhoneNumber:       "254712345678",
					CallBackURL:       "https://example.test/callback",
					AccountReference:  "INV-1",
					TransactionDesc:   "Test",
				})
				if err != nil {
					return err
				}
				if resp.CheckoutRequestID != "ws_CO_191220191020363925" {
					return fmt.Errorf("unexpected CheckoutRequestID: %q", resp.CheckoutRequestID)
				}
				return nil
			},
		},
		{
			name:           "STKPush error 1032",
			wantMethod:     http.MethodPost,
			wantPath:       "/mpesa/stkpush/v1/processrequest",
			statusCode:     http.StatusBadRequest,
			fixture:        "stk_push_error_1032.json",
			wantErr:        true,
			wantErrContain: "1032",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got STKPushRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal STKPushRequest: %v", err)
				}
				if got.BusinessShortCode != "174379" || got.Amount != 100 || got.PhoneNumber != "254712345678" || got.CallBackURL != "https://example.test/callback" {
					t.Errorf("unexpected STKPushRequest fields: %+v", got)
				}
				if got.Password == "" || got.Timestamp == "" {
					t.Errorf("expected generated Password and Timestamp, got password=%q timestamp=%q", got.Password, got.Timestamp)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				_, err := c.STKPush(ctx, STKPushRequest{
					BusinessShortCode: "174379",
					Amount:            100,
					PartyA:            "254712345678",
					PartyB:            "174379",
					PhoneNumber:       "254712345678",
					CallBackURL:       "https://example.test/callback",
				})
				return err
			},
		},
		{
			name:           "STKPush error 1025",
			wantMethod:     http.MethodPost,
			wantPath:       "/mpesa/stkpush/v1/processrequest",
			statusCode:     http.StatusBadRequest,
			fixture:        "stk_push_error_1025.json",
			wantErr:        true,
			wantErrContain: "1025",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got STKPushRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal STKPushRequest: %v", err)
				}
				if got.BusinessShortCode != "174379" || got.Amount != 100 || got.PhoneNumber != "254712345678" || got.CallBackURL != "https://example.test/callback" {
					t.Errorf("unexpected STKPushRequest fields: %+v", got)
				}
				if got.Password == "" || got.Timestamp == "" {
					t.Errorf("expected generated Password and Timestamp, got password=%q timestamp=%q", got.Password, got.Timestamp)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				_, err := c.STKPush(ctx, STKPushRequest{
					BusinessShortCode: "174379",
					Amount:            100,
					PartyA:            "254712345678",
					PartyB:            "174379",
					PhoneNumber:       "254712345678",
					CallBackURL:       "https://example.test/callback",
				})
				return err
			},
		},
		{
			name:       "STKPushQuery success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/stkpushquery/v1/query",
			statusCode: http.StatusOK,
			fixture:    "stk_query_success.json",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got STKPushQueryRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal STKPushQueryRequest: %v", err)
				}
				if got.BusinessShortCode != "174379" || got.CheckoutRequestID != "ws_CO_13012021093521236557" {
					t.Errorf("unexpected STKPushQueryRequest fields: %+v", got)
				}
				if got.Password == "" || got.Timestamp == "" {
					t.Errorf("expected generated Password and Timestamp, got password=%q timestamp=%q", got.Password, got.Timestamp)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.STKPushQuery(ctx, STKPushQueryRequest{
					BusinessShortCode: "174379",
					CheckoutRequestID: "ws_CO_13012021093521236557",
				})
				if err != nil {
					return err
				}
				if resp.ResultCode != "0" {
					return fmt.Errorf("unexpected ResultCode: %q", resp.ResultCode)
				}
				return nil
			},
		},
		{
			name:       "STKPushQuery pending",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/stkpushquery/v1/query",
			statusCode: http.StatusOK,
			fixture:    "stk_query_pending.json",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got STKPushQueryRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal STKPushQueryRequest: %v", err)
				}
				if got.BusinessShortCode != "174379" || got.CheckoutRequestID != "ws_CO_13012021093521236558" {
					t.Errorf("unexpected STKPushQueryRequest fields: %+v", got)
				}
				if got.Password == "" || got.Timestamp == "" {
					t.Errorf("expected generated Password and Timestamp, got password=%q timestamp=%q", got.Password, got.Timestamp)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.STKPushQuery(ctx, STKPushQueryRequest{
					BusinessShortCode: "174379",
					CheckoutRequestID: "ws_CO_13012021093521236558",
				})
				if err != nil {
					return err
				}
				if resp.ResultCode != "1037" {
					return fmt.Errorf("unexpected ResultCode: %q", resp.ResultCode)
				}
				return nil
			},
		},
		{
			name:       "B2CPayment success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/b2c/v1/paymentrequest",
			statusCode: http.StatusOK,
			fixture:    "b2c_success.json",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got B2CRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal B2CRequest: %v", err)
				}
				if got.InitiatorName != "testapi" || got.CommandID != "BusinessPayment" || got.Amount != 500 || got.PartyA != "600999" || got.PartyB != "254712345678" || got.Remarks != "Payout" {
					t.Errorf("unexpected B2CRequest fields: %+v", got)
				}
				if got.QueueTimeOutURL != "https://example.test/timeout" || got.ResultURL != "https://example.test/result" {
					t.Errorf("unexpected B2CRequest callback URLs: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.B2CPayment(ctx, B2CRequest{
					InitiatorName:      "testapi",
					SecurityCredential: "cred",
					CommandID:          "BusinessPayment",
					Amount:             500,
					PartyA:             "600999",
					PartyB:             "254712345678",
					Remarks:            "Payout",
					QueueTimeOutURL:    "https://example.test/timeout",
					ResultURL:          "https://example.test/result",
				})
				if err != nil {
					return err
				}
				if resp.ConversationID != "AG_20191219_00005797af5d7d75f652" {
					return fmt.Errorf("unexpected ConversationID: %q", resp.ConversationID)
				}
				return nil
			},
		},
		{
			name:           "B2CPayment insufficient funds",
			wantMethod:     http.MethodPost,
			wantPath:       "/mpesa/b2c/v1/paymentrequest",
			statusCode:     http.StatusBadRequest,
			fixture:        "b2c_insufficient_funds.json",
			wantErr:        true,
			wantErrContain: "Insufficient Funds",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got B2CRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal B2CRequest: %v", err)
				}
				if got.InitiatorName != "testapi" || got.CommandID != "BusinessPayment" || got.Amount != 500 || got.PartyA != "600999" || got.PartyB != "254712345678" {
					t.Errorf("unexpected B2CRequest fields: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				_, err := c.B2CPayment(ctx, B2CRequest{
					InitiatorName:      "testapi",
					SecurityCredential: "cred",
					CommandID:          "BusinessPayment",
					Amount:             500,
					PartyA:             "600999",
					PartyB:             "254712345678",
					Remarks:            "Payout",
					QueueTimeOutURL:    "https://example.test/timeout",
					ResultURL:          "https://example.test/result",
				})
				return err
			},
		},
		{
			name:       "AccountBalance success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/accountbalance/v1/query",
			statusCode: http.StatusOK,
			fixture:    "balance_success.json",
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got BalanceRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal BalanceRequest: %v", err)
				}
				if got.Initiator != "testapi" || got.CommandID != "AccountBalance" || got.PartyA != "600999" || got.IdentifierType != "4" || got.Remarks != "Balance check" {
					t.Errorf("unexpected BalanceRequest fields: %+v", got)
				}
				if got.QueueTimeOutURL != "https://example.test/timeout" || got.ResultURL != "https://example.test/result" {
					t.Errorf("unexpected BalanceRequest callback URLs: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.AccountBalance(ctx, BalanceRequest{
					Initiator:          "testapi",
					SecurityCredential: "cred",
					CommandID:          "AccountBalance",
					PartyA:             "600999",
					IdentifierType:     "4",
					Remarks:            "Balance check",
					QueueTimeOutURL:    "https://example.test/timeout",
					ResultURL:          "https://example.test/result",
				})
				if err != nil {
					return err
				}
				if resp.ResponseCode != "0" {
					return fmt.Errorf("unexpected ResponseCode: %q", resp.ResponseCode)
				}
				return nil
			},
		},
		{
			name:       "C2BRegisterURL success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/c2b/v1/registerurl",
			statusCode: http.StatusOK,
			inlineBody: `{"OriginatorCoversationID":"orig-c2b-1","ConversationID":"conv-c2b-1","ResponseDescription":"Success"}`,
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got C2BRegisterRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal C2BRegisterRequest: %v", err)
				}
				if got.ShortCode != "600999" || got.ResponseType != "Completed" || got.ConfirmationURL != "https://example.test/confirm" || got.ValidationURL != "https://example.test/validate" {
					t.Errorf("unexpected C2BRegisterRequest fields: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.C2BRegisterURL(ctx, C2BRegisterRequest{
					ShortCode:       "600999",
					ResponseType:    "Completed",
					ConfirmationURL: "https://example.test/confirm",
					ValidationURL:   "https://example.test/validate",
				})
				if err != nil {
					return err
				}
				if resp.OriginatorConversationID != "orig-c2b-1" {
					return fmt.Errorf("unexpected OriginatorConversationID: %q", resp.OriginatorConversationID)
				}
				return nil
			},
		},
		{
			name:       "C2BSimulate success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/c2b/v1/simulate",
			statusCode: http.StatusOK,
			inlineBody: `{"OriginatorConversationID":"orig-sim-1","ConversationID":"conv-sim-1","ResponseCode":"0","ResponseDescription":"Accept the service request successfully."}`,
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got C2BSimulateRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal C2BSimulateRequest: %v", err)
				}
				if got.ShortCode != "600999" || got.CommandID != "CustomerPayBillOnline" || got.Amount != 100 || got.Msisdn != "254712345678" || got.BillRefNumber != "INV-1" {
					t.Errorf("unexpected C2BSimulateRequest fields: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.C2BSimulate(ctx, C2BSimulateRequest{
					ShortCode:     "600999",
					CommandID:     "CustomerPayBillOnline",
					Amount:        100,
					Msisdn:        "254712345678",
					BillRefNumber: "INV-1",
				})
				if err != nil {
					return err
				}
				if resp.ConversationID != "conv-sim-1" {
					return fmt.Errorf("unexpected ConversationID: %q", resp.ConversationID)
				}
				return nil
			},
		},
		{
			name:       "TransactionStatus success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/transactionstatus/v1/query",
			statusCode: http.StatusOK,
			inlineBody: `{"OriginatorConversationID":"orig-status-1","ConversationID":"conv-status-1","ResponseCode":"0","ResponseDescription":"Accept the service request successfully."}`,
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got StatusRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal StatusRequest: %v", err)
				}
				if got.Initiator != "testapi" || got.CommandID != "TransactionStatusQuery" || got.TransactionID != "NEF61H8J60" || got.PartyA != "600999" || got.IdentifierType != "4" || got.Remarks != "Status" {
					t.Errorf("unexpected StatusRequest fields: %+v", got)
				}
				if got.ResultURL != "https://example.test/result" || got.QueueTimeOutURL != "https://example.test/timeout" {
					t.Errorf("unexpected StatusRequest callback URLs: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.TransactionStatus(ctx, StatusRequest{
					Initiator:          "testapi",
					SecurityCredential: "cred",
					CommandID:          "TransactionStatusQuery",
					TransactionID:      "NEF61H8J60",
					PartyA:             "600999",
					IdentifierType:     "4",
					ResultURL:          "https://example.test/result",
					QueueTimeOutURL:    "https://example.test/timeout",
					Remarks:            "Status",
				})
				if err != nil {
					return err
				}
				if resp.ResponseCode != "0" {
					return fmt.Errorf("unexpected ResponseCode: %q", resp.ResponseCode)
				}
				return nil
			},
		},
		{
			name:       "ReverseTransaction success",
			wantMethod: http.MethodPost,
			wantPath:   "/mpesa/reversal/v1/request",
			statusCode: http.StatusOK,
			inlineBody: `{"OriginatorConversationID":"orig-rev-1","ConversationID":"conv-rev-1","ResponseCode":"0","ResponseDescription":"Accept the service request successfully."}`,
			assertRequest: func(t *testing.T, body []byte) {
				t.Helper()
				var got ReversalRequest
				if err := json.Unmarshal(body, &got); err != nil {
					t.Fatalf("unmarshal ReversalRequest: %v", err)
				}
				if got.Initiator != "testapi" || got.CommandID != "TransactionReversal" || got.TransactionID != "NEF61H8J60" || got.Amount != 100 || got.ReceiverParty != "600999" || got.RecieverIdentifierType != "11" || got.Remarks != "Reversal" {
					t.Errorf("unexpected ReversalRequest fields: %+v", got)
				}
				if got.ResultURL != "https://example.test/result" || got.QueueTimeOutURL != "https://example.test/timeout" {
					t.Errorf("unexpected ReversalRequest callback URLs: %+v", got)
				}
			},
			invoke: func(ctx context.Context, c *Client) error {
				resp, err := c.ReverseTransaction(ctx, ReversalRequest{
					Initiator:              "testapi",
					SecurityCredential:     "cred",
					CommandID:              "TransactionReversal",
					TransactionID:          "NEF61H8J60",
					Amount:                 100,
					ReceiverParty:          "600999",
					RecieverIdentifierType: "11",
					ResultURL:              "https://example.test/result",
					QueueTimeOutURL:        "https://example.test/timeout",
					Remarks:                "Reversal",
				})
				if err != nil {
					return err
				}
				if resp.ConversationID != "conv-rev-1" {
					return fmt.Errorf("unexpected ConversationID: %q", resp.ConversationID)
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var responseBody []byte
			if tt.fixture != "" {
				responseBody = loadMpesaFixture(t, tt.fixture)
			} else {
				responseBody = []byte(tt.inlineBody)
			}

			var authCalls atomic.Int32
			var mu sync.Mutex
			var gotMethod, gotPath, gotAuth, gotContentType string
			var gotBody []byte
			var gotReadErr error

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/oauth/v1/generate" {
					authCalls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"access_token":"cached-token-123","expires_in":"3599"}`))
					return
				}

				body, err := io.ReadAll(r.Body)
				mu.Lock()
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotAuth = r.Header.Get("Authorization")
				gotContentType = r.Header.Get("Content-Type")
				gotBody = body
				gotReadErr = err
				mu.Unlock()

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.statusCode)
				_, _ = w.Write(responseBody)
			}))
			defer server.Close()

			httpClient := testHTTPClient(server.Client())
			tm := NewTokenManager(httpClient, "key", "secret", server.URL)
			client := NewClient(server.URL, httpClient, "test-passkey", tm)

			err := tt.invoke(context.Background(), client)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.wantErrContain != "" && !strings.Contains(err.Error(), tt.wantErrContain) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErrContain, err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			mu.Lock()
			method, path, auth, contentType, reqBody, readErr := gotMethod, gotPath, gotAuth, gotContentType, gotBody, gotReadErr
			mu.Unlock()

			if readErr != nil {
				t.Fatalf("read request body: %v", readErr)
			}
			if method != tt.wantMethod {
				t.Errorf("method = %q, want %q", method, tt.wantMethod)
			}
			if path != tt.wantPath {
				t.Errorf("path = %q, want %q", path, tt.wantPath)
			}
			if auth != "Bearer cached-token-123" {
				t.Errorf("Authorization = %q, want %q", auth, "Bearer cached-token-123")
			}
			if contentType != "application/json" {
				t.Errorf("Content-Type = %q, want %q", contentType, "application/json")
			}
			if authCalls.Load() != 1 {
				t.Errorf("expected 1 OAuth token request, got %d", authCalls.Load())
			}
			if tt.assertRequest != nil {
				tt.assertRequest(t, reqBody)
			}
		})
	}
}

func TestMpesaClientTokenCachingAcrossRequests(t *testing.T) {
	responseBody := loadMpesaFixture(t, "stk_push_success.json")

	var authCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth/v1/generate" {
			authCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"shared-token","expires_in":"3599"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(responseBody)
	}))
	defer server.Close()

	httpClient := testHTTPClient(server.Client())
	tm := NewTokenManager(httpClient, "key", "secret", server.URL)
	client := NewClient(server.URL, httpClient, "test-passkey", tm)

	req := STKPushRequest{
		BusinessShortCode: "174379",
		Amount:            50,
		PartyA:            "254712345678",
		PartyB:            "174379",
		PhoneNumber:       "254712345678",
		CallBackURL:       "https://example.test/callback",
	}

	for i := 0; i < 3; i++ {
		if _, err := client.STKPush(context.Background(), req); err != nil {
			t.Fatalf("call %d failed: %v", i+1, err)
		}
	}

	if got := authCalls.Load(); got != 1 {
		t.Fatalf("expected OAuth token to be cached across 3 calls (1 auth request), got %d", got)
	}
}
