package mpesa

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
)

// AuthResponse represents Daraja's OAuth token API response.
type AuthResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   string `json:"expires_in"`
}

// UnmarshalJSON handles expires_in as string or numeric values.
func (a *AuthResponse) UnmarshalJSON(data []byte) error {
	type Alias AuthResponse
	aux := &struct {
		ExpiresInRaw interface{} `json:"expires_in"`
		*Alias
	}{
		Alias: (*Alias)(a),
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	switch v := aux.ExpiresInRaw.(type) {
	case string:
		a.ExpiresIn = v
	case float64:
		a.ExpiresIn = strconv.Itoa(int(v))
	case int:
		a.ExpiresIn = strconv.Itoa(v)
	}

	return nil
}

// TokenManager handles fetching, caching, and automatic refreshing of M-Pesa OAuth2 tokens.
type TokenManager struct {
	mu             sync.RWMutex
	client         *paykit.HTTPClient
	consumerKey    string
	consumerSecret string
	baseURL        string
	accessToken    string
	expiry         time.Time
	tokenTTL       time.Duration
	expiryBuffer   time.Duration
}

// NewTokenManager creates a new TokenManager instance.
func NewTokenManager(client *paykit.HTTPClient, consumerKey, consumerSecret, baseURL string) *TokenManager {
	if client == nil {
		client = paykit.NewHTTPClient(paykit.HTTPClientConfig{})
	}
	return &TokenManager{
		client:         client,
		consumerKey:    consumerKey,
		consumerSecret: consumerSecret,
		baseURL:        baseURL,
		expiryBuffer:   60 * time.Second,
	}
}

// GetAccessToken returns a valid M-Pesa access token, refreshing it if expired or near expiry.
func (tm *TokenManager) GetAccessToken(ctx context.Context) (string, error) {
	return tm.getAccessToken(ctx)
}

// effectiveExpiryBuffer returns the refresh buffer clamped for short-lived tokens.
// Must be called with tm.mu held.
func (tm *TokenManager) effectiveExpiryBuffer() time.Duration {
	buffer := tm.expiryBuffer
	if tm.tokenTTL > 0 && tm.tokenTTL <= buffer {
		return tm.tokenTTL / 2
	}
	return buffer
}

// getAccessToken returns a valid M-Pesa access token using consumer key/secret.
func (tm *TokenManager) getAccessToken(ctx context.Context) (string, error) {
	now := time.Now()

	// Check cache under read lock
	tm.mu.RLock()
	if tm.accessToken != "" && now.Add(tm.effectiveExpiryBuffer()).Before(tm.expiry) {
		token := tm.accessToken
		tm.mu.RUnlock()
		return token, nil
	}
	tm.mu.RUnlock()

	// Acquire write lock to update token
	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Double-check after acquiring write lock
	now = time.Now()
	if tm.accessToken != "" && now.Add(tm.effectiveExpiryBuffer()).Before(tm.expiry) {
		return tm.accessToken, nil
	}

	token, expiry, ttl, err := tm.fetchAccessToken(ctx)
	if err != nil {
		return "", err
	}

	tm.accessToken = token
	tm.expiry = expiry
	tm.tokenTTL = ttl

	return token, nil
}

// fetchAccessToken executes the HTTP request to Daraja OAuth endpoint to retrieve a fresh access token.
func (tm *TokenManager) fetchAccessToken(ctx context.Context) (string, time.Time, time.Duration, error) {
	if tm.consumerKey == "" || tm.consumerSecret == "" {
		return "", time.Time{}, 0, errors.New("mpesa: consumer key and consumer secret are required")
	}

	endpoint := strings.TrimRight(tm.baseURL, "/") + "/oauth/v1/generate?grant_type=client_credentials"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("mpesa: failed to create auth request: %w", err)
	}

	auth := base64.StdEncoding.EncodeToString([]byte(tm.consumerKey + ":" + tm.consumerSecret))
	req.Header.Set("Authorization", "Basic "+auth)
	req.Header.Set("Accept", "application/json")

	resp, err := tm.client.Do(withRateLimitProvider(ctx), req)
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("mpesa: oauth request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	const maxAuthResponseBytes = 64 * 1024
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAuthResponseBytes))
	if err != nil {
		return "", time.Time{}, 0, fmt.Errorf("mpesa: failed to read oauth response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", time.Time{}, 0, fmt.Errorf("mpesa: oauth failed with status %d: %s", resp.StatusCode, string(body))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(body, &authResp); err != nil {
		return "", time.Time{}, 0, fmt.Errorf("mpesa: failed to decode oauth response: %w", err)
	}

	if authResp.AccessToken == "" {
		return "", time.Time{}, 0, errors.New("mpesa: empty access_token received from oauth endpoint")
	}

	expiresInSec := 3599
	if authResp.ExpiresIn != "" {
		if sec, err := strconv.Atoi(authResp.ExpiresIn); err == nil && sec > 0 {
			expiresInSec = sec
		}
	}

	ttl := time.Duration(expiresInSec) * time.Second
	expiry := time.Now().Add(ttl)
	return authResp.AccessToken, expiry, ttl, nil
}
