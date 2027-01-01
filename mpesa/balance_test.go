package mpesa

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountBalance_Success(t *testing.T) {
	tests := []struct {
		name                  string
		req                   BalanceRequest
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
			name: "applies defaults when optional fields omitted",
			req: BalanceRequest{
				Initiator:          "test_initiator",
				SecurityCredential: "test_credential",
				PartyA:             "600000",
				ResultURL:          "https://example.com/balance/result",
				QueueTimeOutURL:    "https://example.com/balance/timeout",
			},
			serverResponse: `{
				"OriginatorConversationID": "ORIG_BAL_001",
				"ConversationID": "AG_BAL_001",
				"ResponseCode": "0",
				"ResponseDescription": "Accept the service request successfully."
			}`,
			wantCommandID:        "AccountBalance",
			wantIdentifierType:   "4",
			wantRemarks:          "Account Balance Query",
			wantConversationID:   "AG_BAL_001",
			wantOriginatorConvID: "ORIG_BAL_001",
			wantResponseCode:     "0",
			wantResponseDesc:     "Accept the service request successfully.",
		},
		{
			name: "preserves custom fields and sends Idempotency-Key header only",
			req: BalanceRequest{
				IdempotencyKey:     "idem-bal-123",
				Initiator:          "custom_initiator",
				SecurityCredential: "custom_credential",
				CommandID:          "CustomBalanceCmd",
				PartyA:             "600111",
				IdentifierType:     "2",
				Remarks:            "End of day balance check",
				ResultURL:          "https://example.com/balance/result2",
				QueueTimeOutURL:    "https://example.com/balance/timeout2",
			},
			serverResponse: `{
				"OriginatorConversationID": "ORIG_BAL_002",
				"ConversationID": "AG_BAL_002",
				"ResponseCode": "0",
				"ResponseDescription": "Accepted"
			}`,
			wantCommandID:         "CustomBalanceCmd",
			wantIdentifierType:    "2",
			wantRemarks:           "End of day balance check",
			wantIdempotencyHeader: "idem-bal-123",
			wantConversationID:    "AG_BAL_002",
			wantOriginatorConvID:  "ORIG_BAL_002",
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

			resp, err := client.AccountBalance(context.Background(), tt.req)
			require.NoError(t, err)
			require.NotNil(t, resp)

			assert.Equal(t, http.MethodPost, gotMethod)
			assert.Equal(t, "/mpesa/accountbalance/v1/query", gotPath)
			assert.Equal(t, "Bearer test-token", gotAuth)
			assert.Equal(t, "application/json", gotContentType)
			if tt.wantIdempotencyHeader != "" {
				assert.Equal(t, tt.wantIdempotencyHeader, gotIdempotency)
			}
			assert.NotContains(t, string(gotRawBody), "IdempotencyKey")

			var sent BalanceRequest
			require.NoError(t, json.Unmarshal(gotRawBody, &sent))
			assert.Equal(t, tt.req.Initiator, sent.Initiator)
			assert.Equal(t, tt.req.SecurityCredential, sent.SecurityCredential)
			assert.Equal(t, tt.req.PartyA, sent.PartyA)
			assert.Equal(t, tt.req.ResultURL, sent.ResultURL)
			assert.Equal(t, tt.req.QueueTimeOutURL, sent.QueueTimeOutURL)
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

func TestAccountBalance_Validations(t *testing.T) {
	client := &Client{
		baseURL:      "http://localhost",
		httpClient:   testHTTPClient(http.DefaultClient),
		tokenManager: fakeTokenProvider{},
	}

	validReq := func() BalanceRequest {
		return BalanceRequest{
			Initiator:          "test_initiator",
			SecurityCredential: "test_credential",
			PartyA:             "600000",
			ResultURL:          "https://example.com/result",
			QueueTimeOutURL:    "https://example.com/timeout",
		}
	}

	tests := []struct {
		name    string
		mutate  func(*BalanceRequest)
		wantErr string
	}{
		{
			name:    "missing initiator",
			mutate:  func(r *BalanceRequest) { r.Initiator = "" },
			wantErr: "initiator is required",
		},
		{
			name:    "whitespace initiator",
			mutate:  func(r *BalanceRequest) { r.Initiator = "   " },
			wantErr: "initiator is required",
		},
		{
			name:    "missing security credential",
			mutate:  func(r *BalanceRequest) { r.SecurityCredential = "" },
			wantErr: "security credential is required",
		},
		{
			name:    "missing party A",
			mutate:  func(r *BalanceRequest) { r.PartyA = "  " },
			wantErr: "party A",
		},
		{
			name:    "missing result URL",
			mutate:  func(r *BalanceRequest) { r.ResultURL = "" },
			wantErr: "result URL is required",
		},
		{
			name:    "missing queue timeout URL",
			mutate:  func(r *BalanceRequest) { r.QueueTimeOutURL = " \t " },
			wantErr: "queue timeout URL is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validReq()
			tt.mutate(&req)

			resp, err := client.AccountBalance(context.Background(), req)
			assert.Nil(t, resp)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestAccountBalance_Errors(t *testing.T) {
	validReq := BalanceRequest{
		Initiator:          "test_initiator",
		SecurityCredential: "test_credential",
		PartyA:             "600000",
		ResultURL:          "https://example.com/result",
		QueueTimeOutURL:    "https://example.com/timeout",
	}

	t.Run("nil client", func(t *testing.T) {
		var c *Client
		resp, err := c.AccountBalance(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "client is nil")
	})

	t.Run("nil token manager", func(t *testing.T) {
		c := &Client{
			baseURL:    "http://localhost",
			httpClient: testHTTPClient(http.DefaultClient),
		}
		resp, err := c.AccountBalance(context.Background(), validReq)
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
		resp, err := c.AccountBalance(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "oauth down")
	})

	t.Run("non-2xx response with body", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"errorMessage":"Bad Request"}`))
		}))
		defer server.Close()

		c := &Client{
			baseURL:      server.URL,
			httpClient:   testHTTPClient(server.Client()),
			tokenManager: fakeTokenProvider{},
		}
		resp, err := c.AccountBalance(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unexpected status code 400")
		assert.Contains(t, err.Error(), "Bad Request")
	})

	t.Run("invalid JSON response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{not valid json`))
		}))
		defer server.Close()

		c := &Client{
			baseURL:      server.URL,
			httpClient:   testHTTPClient(server.Client()),
			tokenManager: fakeTokenProvider{},
		}
		resp, err := c.AccountBalance(context.Background(), validReq)
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to decode response")
	})
}

func TestGateway_CheckBalance(t *testing.T) {
	tests := []struct {
		name               string
		cfg                Config
		req                *paykit.BalanceRequest
		serverStatus       int
		serverBody         string
		wantSent           BalanceRequest
		wantIdempotency    string
		wantSuccess        bool
		wantMessage        string
		wantConversationID string
		wantOrigConvID     string
		wantResponseCode   string
	}{
		{
			name: "uses gateway config defaults",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req:          &paykit.BalanceRequest{Currency: "KES"},
			serverStatus: http.StatusOK,
			serverBody: `{
				"OriginatorConversationID": "ORIG_GW_001",
				"ConversationID": "AG_GW_001",
				"ResponseCode": "0",
				"ResponseDescription": "Accept the service request successfully."
			}`,
			wantSent: BalanceRequest{
				Initiator:          "cfg_initiator",
				SecurityCredential: "cfg_cred",
				CommandID:          "AccountBalance",
				PartyA:             "600000",
				IdentifierType:     "4",
				Remarks:            "Account Balance Query",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			wantSuccess:        true,
			wantMessage:        "Accept the service request successfully.",
			wantConversationID: "AG_GW_001",
			wantOrigConvID:     "ORIG_GW_001",
			wantResponseCode:   "0",
		},
		{
			name: "applies metadata overrides and lowercase kes currency",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req: &paykit.BalanceRequest{
				Currency:       "kes",
				IdempotencyKey: "idem-gw-bal-1",
				Metadata: map[string]string{
					"initiator":           "meta_initiator",
					"security_credential": "meta_cred",
					"party_a":             "600999",
					"identifier_type":     "2",
					"result_url":          "https://override.example.com/result",
					"queue_timeout_url":   "https://override.example.com/timeout",
					"remarks":             "Custom remarks",
				},
			},
			serverStatus: http.StatusOK,
			serverBody: `{
				"OriginatorConversationID": "ORIG_GW_002",
				"ConversationID": "AG_GW_002",
				"ResponseCode": "0",
				"ResponseDescription": "Accepted"
			}`,
			wantSent: BalanceRequest{
				Initiator:          "meta_initiator",
				SecurityCredential: "meta_cred",
				CommandID:          "AccountBalance",
				PartyA:             "600999",
				IdentifierType:     "2",
				Remarks:            "Custom remarks",
				ResultURL:          "https://override.example.com/result",
				QueueTimeOutURL:    "https://override.example.com/timeout",
			},
			wantIdempotency:    "idem-gw-bal-1",
			wantSuccess:        true,
			wantMessage:        "Accepted",
			wantConversationID: "AG_GW_002",
			wantOrigConvID:     "ORIG_GW_002",
			wantResponseCode:   "0",
		},
		{
			name: "trims whitespace around metadata overrides",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req: &paykit.BalanceRequest{
				Currency: "KES",
				Metadata: map[string]string{
					"initiator":           "  meta_initiator  ",
					"security_credential": " meta_cred ",
					"party_a":             "\t600888\n",
					"identifier_type":     " 2 ",
					"result_url":          " https://trimmed.example.com/result ",
					"queue_timeout_url":   " https://trimmed.example.com/timeout ",
					"remarks":             "  Trimmed remarks  ",
				},
			},
			serverStatus: http.StatusOK,
			serverBody: `{
				"OriginatorConversationID": "ORIG_GW_004",
				"ConversationID": "AG_GW_004",
				"ResponseCode": "0",
				"ResponseDescription": "Accepted"
			}`,
			wantSent: BalanceRequest{
				Initiator:          "meta_initiator",
				SecurityCredential: "meta_cred",
				CommandID:          "AccountBalance",
				PartyA:             "600888",
				IdentifierType:     "2",
				Remarks:            "Trimmed remarks",
				ResultURL:          "https://trimmed.example.com/result",
				QueueTimeOutURL:    "https://trimmed.example.com/timeout",
			},
			wantSuccess:        true,
			wantMessage:        "Accepted",
			wantConversationID: "AG_GW_004",
			wantOrigConvID:     "ORIG_GW_004",
			wantResponseCode:   "0",
		},
		{
			name: "non-zero ResponseCode returns Success false without error",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req:          &paykit.BalanceRequest{},
			serverStatus: http.StatusOK,
			serverBody: `{
				"OriginatorConversationID": "ORIG_GW_003",
				"ConversationID": "AG_GW_003",
				"ResponseCode": "500.001.1001",
				"ResponseDescription": "Invalid initiator credentials"
			}`,
			wantSent: BalanceRequest{
				Initiator:          "cfg_initiator",
				SecurityCredential: "cfg_cred",
				CommandID:          "AccountBalance",
				PartyA:             "600000",
				IdentifierType:     "4",
				Remarks:            "Account Balance Query",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			wantSuccess:        false,
			wantMessage:        "Invalid initiator credentials",
			wantConversationID: "AG_GW_003",
			wantOrigConvID:     "ORIG_GW_003",
			wantResponseCode:   "500.001.1001",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				gotSent        BalanceRequest
				gotIdempotency string
			)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotIdempotency = r.Header.Get("Idempotency-Key")
				require.NoError(t, json.NewDecoder(r.Body).Decode(&gotSent))

				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tt.serverStatus)
				_, _ = w.Write([]byte(tt.serverBody))
			}))
			defer server.Close()

			client := &Client{
				baseURL:      server.URL,
				httpClient:   testHTTPClient(server.Client()),
				tokenManager: fakeTokenProvider{},
			}
			gw, err := NewWithClient(client, tt.cfg)
			require.NoError(t, err)

			resp, err := gw.CheckBalance(context.Background(), tt.req)
			require.NoError(t, err)
			require.NotNil(t, resp)

			assert.Equal(t, tt.wantSent, gotSent)
			if tt.wantIdempotency != "" {
				assert.Equal(t, tt.wantIdempotency, gotIdempotency)
			}
			assert.Equal(t, tt.wantSuccess, resp.Success)
			assert.Equal(t, tt.wantMessage, resp.Message)
			assert.NotEmpty(t, resp.Raw)
			assert.Equal(t, tt.wantConversationID, resp.Metadata["conversationID"])
			assert.Equal(t, tt.wantOrigConvID, resp.Metadata["originatorConversationID"])
			assert.Equal(t, tt.wantResponseCode, resp.Metadata["responseCode"])
		})
	}
}

func TestGateway_CheckBalance_ValidationsAndErrors(t *testing.T) {
	baseCfg := Config{
		BusinessShortCode:  "600000",
		InitiatorName:      "cfg_initiator",
		SecurityCredential: "cfg_cred",
		ResultURL:          "https://example.com/result",
		QueueTimeOutURL:    "https://example.com/timeout",
	}

	client := &Client{
		baseURL:      "http://localhost",
		httpClient:   testHTTPClient(http.DefaultClient),
		tokenManager: fakeTokenProvider{},
	}

	tests := []struct {
		name    string
		cfg     Config
		req     *paykit.BalanceRequest
		wantErr string
	}{
		{
			name:    "nil request",
			cfg:     baseCfg,
			req:     nil,
			wantErr: "balance request cannot be nil",
		},
		{
			name:    "unsupported currency",
			cfg:     baseCfg,
			req:     &paykit.BalanceRequest{Currency: "USD"},
			wantErr: "unsupported currency",
		},
		{
			name: "missing initiator",
			cfg: Config{
				BusinessShortCode:  "600000",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req:     &paykit.BalanceRequest{},
			wantErr: "initiator is required",
		},
		{
			name: "missing security credential",
			cfg: Config{
				BusinessShortCode: "600000",
				InitiatorName:     "cfg_initiator",
				ResultURL:         "https://example.com/result",
				QueueTimeOutURL:   "https://example.com/timeout",
			},
			req:     &paykit.BalanceRequest{},
			wantErr: "security credential is required",
		},
		{
			name: "missing party A",
			cfg: Config{
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req:     &paykit.BalanceRequest{},
			wantErr: "party A",
		},
		{
			name: "missing result URL",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				QueueTimeOutURL:    "https://example.com/timeout",
			},
			req:     &paykit.BalanceRequest{},
			wantErr: "result URL is required",
		},
		{
			name: "missing queue timeout URL",
			cfg: Config{
				BusinessShortCode:  "600000",
				InitiatorName:      "cfg_initiator",
				SecurityCredential: "cfg_cred",
				ResultURL:          "https://example.com/result",
			},
			req:     &paykit.BalanceRequest{},
			wantErr: "queue timeout URL is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gw, err := NewWithClient(client, tt.cfg)
			require.NoError(t, err)

			resp, err := gw.CheckBalance(context.Background(), tt.req)
			assert.Nil(t, resp)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.wantErr)
		})
	}

	t.Run("propagates transport error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal error"))
		}))
		defer server.Close()

		errClient := &Client{
			baseURL:      server.URL,
			httpClient:   testHTTPClient(server.Client()),
			tokenManager: fakeTokenProvider{},
		}
		gw, err := NewWithClient(errClient, baseCfg)
		require.NoError(t, err)

		resp, err := gw.CheckBalance(context.Background(), &paykit.BalanceRequest{})
		assert.Nil(t, resp)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "account balance query failed")
	})
}
