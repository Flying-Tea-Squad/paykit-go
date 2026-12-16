package mpesa

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTransactionStatus_Success(t *testing.T) {
	tests := []struct {
		name                  string
		req                   StatusRequest
		serverResponse        string
		wantCommandID         string
		wantIdentifierType    string
		wantRemarks           string
		wantIdempotencyHeader string
		wantConversationID    string
		wantOriginatorConvID  string
		wantResponseCode      string
		wantResponseDesc      string
	}{
		{
			name: "by TransactionID with default CommandID, IdentifierType, and Remarks",
			req: StatusRequest{
				Initiator:          "test_initiator",
				SecurityCredential: "test_credential",
				TransactionID:      "LK12345678",
				PartyA:             "600000",
				ResultURL:          "https://example.com/status/result",
				QueueTimeOutURL:    "https://example.com/status/timeout",
			},
			serverResponse: `{
				"OriginatorConversationID": "ORIG_STAT_001",
				"ConversationID": "AG_STAT_001",
				"ResponseCode": "0",
				"ResponseDescription": "Accept the service request successfully."
			}`,
			wantCommandID:        "TransactionStatusQuery",
			wantIdentifierType:   "4",
			wantRemarks:          "Transaction Status Query",
			wantConversationID:   "AG_STAT_001",
			wantOriginatorConvID: "ORIG_STAT_001",
			wantResponseCode:     "0",
			wantResponseDesc:     "Accept the service request successfully.",
		},
		{
			name: "by OriginalConversationID only",
			req: StatusRequest{
				Initiator:              "test_initiator",
				SecurityCredential:     "test_credential",
				OriginalConversationID: "ORIG_PREV_999",
				PartyA:                 "600000",
				ResultURL:              "https://example.com/status/result",
				QueueTimeOutURL:        "https://example.com/status/timeout",
			},
			serverResponse: `{
				"OriginatorConversationID": "ORIG_STAT_002",
				"ConversationID": "AG_STAT_002",
				"ResponseCode": "0",
				"ResponseDescription": "Accepted"
			}`,
			wantCommandID:        "TransactionStatusQuery",
			wantIdentifierType:   "4",
			wantRemarks:          "Transaction Status Query",
			wantConversationID:   "AG_STAT_002",
			wantOriginatorConvID: "ORIG_STAT_002",
			wantResponseCode:     "0",
			wantResponseDesc:     "Accepted",
		},
		{
			name: "with explicit CommandID, IdentifierType, Remarks, Occasion, and IdempotencyKey",
			req: StatusRequest{
				IdempotencyKey:         "idem-status-003",
				Initiator:              "custom_initiator",
				SecurityCredential:     "custom_credential",
				CommandID:              "CustomStatusCmd",
				TransactionID:          "LK99999999",
				OriginalConversationID: "ORIG_PREV_888",
				PartyA:                 "600111",
				IdentifierType:         "2",
				ResultURL:              "https://example.com/status/result3",
				QueueTimeOutURL:        "https://example.com/status/timeout3",
				Remarks:                "Reconciliation check",
				Occasion:               "DailyAudit",
			},
			serverResponse: `{
				"OriginatorConversationID": "ORIG_STAT_003",
				"ConversationID": "AG_STAT_003",
				"ResponseCode": "0",
				"ResponseDescription": "Accepted"
			}`,
			wantCommandID:         "CustomStatusCmd",
			wantIdentifierType:    "2",
			wantRemarks:           "Reconciliation check",
			wantIdempotencyHeader: "idem-status-003",
			wantConversationID:    "AG_STAT_003",
			wantOriginatorConvID:  "ORIG_STAT_003",
			wantResponseCode:      "0",
			wantResponseDesc:      "Accepted",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				gotMethod      string
				gotPath        string
				gotAuth        string
				gotContentType string
				gotIdempotency string
				gotRawBody     []byte
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotMethod = r.Method
				gotPath = r.URL.Path
				gotAuth = r.Header.Get("Authorization")
				gotContentType = r.Header.Get("Content-Type")
				gotIdempotency = r.Header.Get("Idempotency-Key")

				var err error
				gotRawBody, err = io.ReadAll(r.Body)
				require.NoError(t, err)

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(tt.serverResponse))
			}))
			defer server.Close()

			client := &Client{
				baseURL:      server.URL,
				httpClient:   testHTTPClient(server.Client()),
				tokenManager: fakeTokenProvider{},
			}

			resp, err := client.TransactionStatus(context.Background(), tt.req)
			require.NoError(t, err)
			require.NotNil(t, resp)

			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "/mpesa/transactionstatus/v1/query", gotPath)
			assert.Equal(t, "Bearer test-token", gotAuth)
			assert.Equal(t, "application/json", gotContentType)
			if tt.wantIdempotencyHeader != "" {
				assert.Equal(t, tt.wantIdempotencyHeader, gotIdempotency)
			}
			assert.NotContains(t, string(gotRawBody), "IdempotencyKey")

			if tt.req.Occasion == "" {
				assert.NotContains(t, string(gotRawBody), `"Occasion"`)
			}

			var sent StatusRequest
			require.NoError(t, json.Unmarshal(gotRawBody, &sent))
			assert.Equal(t, tt.req.Initiator, sent.Initiator)
			assert.Equal(t, tt.req.SecurityCredential, sent.SecurityCredential)
			assert.Equal(t, tt.req.TransactionID, sent.TransactionID)
			assert.Equal(t, tt.req.OriginalConversationID, sent.OriginalConversationID)
			assert.Equal(t, tt.req.PartyA, sent.PartyA)
			assert.Equal(t, tt.req.ResultURL, sent.ResultURL)
			assert.Equal(t, tt.req.QueueTimeOutURL, sent.QueueTimeOutURL)
			assert.Equal(t, tt.req.Occasion, sent.Occasion)
			assert.Equal(t, tt.wantCommandID, sent.CommandID)
			assert.Equal(t, tt.wantIdentifierType, sent.IdentifierType)
			assert.Equal(t, tt.wantRemarks, sent.Remarks)

			assert.Equal(t, tt.wantConversationID, resp.ConversationID)
			assert.Equal(t, tt.wantOriginatorConvID, resp.OriginatorConversationID)
			assert.Equal(t, tt.wantResponseCode, resp.ResponseCode)
			assert.Equal(t, tt.wantResponseDesc, resp.ResponseDescription)
		})
	}
}

func TestTransactionStatus_Validations(t *testing.T) {
	client := &Client{
		baseURL:      "http://localhost",
		httpClient:   testHTTPClient(http.DefaultClient),
		tokenManager: fakeTokenProvider{},
	}

	validReq := func() StatusRequest {
		return StatusRequest{
			Initiator:          "test_initiator",
			SecurityCredential: "test_credential",
			TransactionID:      "LK12345678",
			PartyA:             "600000",
			ResultURL:          "https://example.com/result",
			QueueTimeOutURL:    "https://example.com/timeout",
		}
	}

	tests := []struct {
		name    string
		mutate  func(*StatusRequest)
		wantErr string
	}{
		{
			name:    "missing initiator",
			mutate:  func(r *StatusRequest) { r.Initiator = "" },
			wantErr: "initiator is required",
		},
		{
			name:    "whitespace initiator",
			mutate:  func(r *StatusRequest) { r.Initiator = "   " },
			wantErr: "initiator is required",
		},
		{
			name:    "missing security credential",
			mutate:  func(r *StatusRequest) { r.SecurityCredential = "" },
			wantErr: "security credential is required",
		},
		{
			name:    "missing party A",
			mutate:  func(r *StatusRequest) { r.PartyA = " " },
			wantErr: "party A",
		},
		{
			name:    "missing result URL",
			mutate:  func(r *StatusRequest) { r.ResultURL = "" },
			wantErr: "result URL is required",
		},
		{
			name:    "missing queue timeout URL",
			mutate:  func(r *StatusRequest) { r.QueueTimeOutURL = "\t" },
			wantErr: "queue timeout URL is required",
		},
		{
			name: "missing both TransactionID and OriginalConversationID",
			mutate: func(r *StatusRequest) {
				r.TransactionID = ""
				r.OriginalConversationID = "   "
			},
			wantErr: "transaction ID or original conversation ID is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validReq()
			tt.mutate(&req)

			resp, err := client.TransactionStatus(context.Background(), req)
			assert.Nil(t, resp)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestTransactionStatus_Errors(t *testing.T) {
	validReq := StatusRequest{
		Initiator:          "test_initiator",
		SecurityCredential: "test_credential",
		TransactionID:      "LK12345678",
		PartyA:             "600000",
		ResultURL:          "https://example.com/result",
		QueueTimeOutURL:    "https://example.com/timeout",
	}

	t.Run("nil client", func(t *testing.T) {
		var c *Client
		resp, err := c.TransactionStatus(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client is nil")
	})

	t.Run("nil token manager", func(t *testing.T) {
		c := &Client{
			baseURL:    "http://localhost",
			httpClient: testHTTPClient(http.DefaultClient),
		}
		resp, err := c.TransactionStatus(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "token manager is required")
	})

	t.Run("token provider failure", func(t *testing.T) {
		c := &Client{
			baseURL:      "http://localhost",
			httpClient:   testHTTPClient(http.DefaultClient),
			tokenManager: errorTokenProvider{err: errors.New("oauth down")},
		}
		resp, err := c.TransactionStatus(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "oauth down")
	})

	t.Run("non-2xx response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"fault":"invalid token"}`))
		}))
		defer server.Close()

		c := &Client{
			baseURL:      server.URL,
			httpClient:   testHTTPClient(server.Client()),
			tokenManager: fakeTokenProvider{},
		}
		resp, err := c.TransactionStatus(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected status code 401")
		assert.Contains(t, err.Error(), "invalid token")
	})

	t.Run("invalid JSON response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{invalid`))
		}))
		defer server.Close()

		c := &Client{
			baseURL:      server.URL,
			httpClient:   testHTTPClient(server.Client()),
			tokenManager: fakeTokenProvider{},
		}
		resp, err := c.TransactionStatus(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to decode response")
	})
}
