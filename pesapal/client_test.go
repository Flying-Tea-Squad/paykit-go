package pesapal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewClientValidation(t *testing.T) {
	tests := []struct {
		name                 string
		cfg                  Config
		wantErr              bool
		wantURL              string
		wantNotificationType string
	}{
		{
			name:    "missing consumer key",
			cfg:     Config{ConsumerSecret: "secret"},
			wantErr: true,
		},
		{
			name:    "missing consumer secret",
			cfg:     Config{ConsumerKey: "key"},
			wantErr: true,
		},
		{
			name: "invalid IPN notification type",
			cfg: Config{
				ConsumerKey:         "key",
				ConsumerSecret:      "secret",
				IPNNotificationType: "PUT",
			},
			wantErr: true,
		},
		{
			name: "default sandbox environment",
			cfg: Config{
				ConsumerKey:    "key",
				ConsumerSecret: "secret",
			},
			wantURL: SandboxBaseURL,
		},
		{
			name: "production environment",
			cfg: Config{
				ConsumerKey:    "key",
				ConsumerSecret: "secret",
				Environment:    EnvironmentProduction,
			},
			wantURL: ProductionBaseURL,
		},
		{
			name: "custom base URL trims trailing slash and normalizes notification type",
			cfg: Config{
				ConsumerKey:         "key",
				ConsumerSecret:      "secret",
				BaseURL:             "https://example.test/pesapal/",
				IPNNotificationType: "get",
			},
			wantURL:              "https://example.test/pesapal",
			wantNotificationType: "GET",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client, err := NewClient(tc.cfg)
			if tc.wantErr {
				if err == nil {
					t.Fatal("NewClient() expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("NewClient() unexpected error: %v", err)
			}
			if client.baseURL != tc.wantURL {
				t.Errorf("baseURL = %q, want %q", client.baseURL, tc.wantURL)
			}
			if tc.wantNotificationType != "" && client.ipnNotificationType != tc.wantNotificationType {
				t.Errorf("ipnNotificationType = %q, want %q", client.ipnNotificationType, tc.wantNotificationType)
			}
		})
	}
}

func TestTokenManagerCachingAndConcurrency(t *testing.T) {
	var authCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/Auth/RequestToken" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			t.Errorf("unexpected method: %s", r.Method)
		}

		var req AuthRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode auth request: %v", err)
		}
		if req.ConsumerKey != "test-key" || req.ConsumerSecret != "test-secret" {
			t.Errorf("unexpected credentials: %+v", req)
		}

		authCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(AuthResponse{
			Token:      "cached-bearer-token",
			ExpiryDate: time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339),
			Status:     "200",
			Message:    "Request processed successfully",
		})
	}))
	defer srv.Close()

	tm := NewTokenManager(nil, "test-key", "test-secret", srv.URL)

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			tok, err := tm.GetAccessToken(context.Background())
			if err != nil {
				t.Errorf("GetAccessToken() error = %v", err)
				return
			}
			if tok != "cached-bearer-token" {
				t.Errorf("token = %q, want %q", tok, "cached-bearer-token")
			}
		}()
	}
	wg.Wait()

	if got := authCalls.Load(); got != 1 {
		t.Errorf("auth endpoint called %d times, want 1", got)
	}
}

func TestTokenManagerErrorResponses(t *testing.T) {
	t.Run("pesapal error payload", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(AuthResponse{
				Error: &PesapalError{
					ErrorType: "api_error",
					Code:      "invalid_consumer_key_or_secret",
					Message:   "Invalid consumer key or secret",
				},
				Status: "500",
			})
		}))
		defer srv.Close()

		tm := NewTokenManager(nil, "bad-key", "bad-secret", srv.URL)
		if _, err := tm.GetAccessToken(context.Background()); err == nil {
			t.Fatal("GetAccessToken() expected error for PesapalError payload, got nil")
		}
	})

	t.Run("http 401 unauthorized", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
		}))
		defer srv.Close()

		tm := NewTokenManager(nil, "key", "secret", srv.URL)
		if _, err := tm.GetAccessToken(context.Background()); err == nil {
			t.Fatal("GetAccessToken() expected error for HTTP 401, got nil")
		}
	})
}

func TestTokenManagerRefreshesWithinExpiryBuffer(t *testing.T) {
	var authCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		call := authCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if call == 1 {
			_ = json.NewEncoder(w).Encode(AuthResponse{
				Token:      "expiring-soon-token",
				ExpiryDate: time.Now().Add(15 * time.Second).UTC().Format(time.RFC3339),
				Status:     "200",
			})
			return
		}
		_ = json.NewEncoder(w).Encode(AuthResponse{
			Token:      "refreshed-bearer-token",
			ExpiryDate: time.Now().Add(5 * time.Minute).UTC().Format(time.RFC3339),
			Status:     "200",
		})
	}))
	defer srv.Close()

	tm := NewTokenManager(nil, "test-key", "test-secret", srv.URL)

	tok1, err := tm.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("first GetAccessToken() error = %v", err)
	}
	if tok1 != "expiring-soon-token" {
		t.Errorf("first token = %q, want %q", tok1, "expiring-soon-token")
	}

	tok2, err := tm.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("second GetAccessToken() error = %v", err)
	}
	if tok2 != "refreshed-bearer-token" {
		t.Errorf("second token = %q, want %q", tok2, "refreshed-bearer-token")
	}

	tok3, err := tm.GetAccessToken(context.Background())
	if err != nil {
		t.Fatalf("third GetAccessToken() error = %v", err)
	}
	if tok3 != "refreshed-bearer-token" {
		t.Errorf("third token = %q, want %q", tok3, "refreshed-bearer-token")
	}

	if got := authCalls.Load(); got != 2 {
		t.Errorf("auth endpoint called %d times, want 2", got)
	}
}
