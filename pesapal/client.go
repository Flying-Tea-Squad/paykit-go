package pesapal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

const (
	// SandboxBaseURL is the base URL for the Pesapal API v3 sandbox environment.
	SandboxBaseURL = "https://cybqa.pesapal.com/pesapalv3"

	// ProductionBaseURL is the base URL for the Pesapal API v3 live production environment.
	ProductionBaseURL = "https://pay.pesapal.com/v3"

	defaultIPNNotificationType = "POST"
	tokenExpiryBuffer          = 30 * time.Second
	maxResponseBodyBytes       = 1 << 20 // 1 MiB
)

// Environment specifies the target deployment environment for Pesapal API v3 endpoints.
type Environment string

const (
	// EnvironmentSandbox targets the Pesapal API v3 sandbox environment.
	EnvironmentSandbox Environment = "sandbox"

	// EnvironmentProduction targets the Pesapal API v3 live production environment.
	EnvironmentProduction Environment = "production"
)

// Config encapsulates credentials and transport settings for initializing a Pesapal Client.
type Config struct {
	// ConsumerKey is the Pesapal API consumer key.
	ConsumerKey string

	// ConsumerSecret is the Pesapal API consumer secret.
	ConsumerSecret string

	// Environment specifies whether to use sandbox or production endpoints (defaults to EnvironmentSandbox).
	Environment Environment

	// BaseURL optionally overrides the endpoint base URL (useful for mocking and integration tests).
	BaseURL string

	// IPNNotificationType specifies the HTTP method Pesapal uses when delivering IPNs ("POST" or "GET").
	// Defaults to "POST".
	IPNNotificationType string

	// HTTPClient is the underlying HTTP transport client. If nil, a default paykit.HTTPClient is created.
	HTTPClient *paykit.HTTPClient
}

// TokenManager fetches, caches, and refreshes Pesapal API v3 bearer tokens.
// It is safe for concurrent use by multiple goroutines.
type TokenManager struct {
	mu             sync.RWMutex
	client         *paykit.HTTPClient
	consumerKey    string
	consumerSecret string
	baseURL        string
	token          string
	expiry         time.Time
}

// NewTokenManager creates a Pesapal API v3 token manager.
func NewTokenManager(client *paykit.HTTPClient, consumerKey, consumerSecret, baseURL string) *TokenManager {
	if client == nil {
		client = paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
	}

	return &TokenManager{
		client:         client,
		consumerKey:    strings.TrimSpace(consumerKey),
		consumerSecret: strings.TrimSpace(consumerSecret),
		baseURL:        strings.TrimRight(strings.TrimSpace(baseURL), "/"),
	}
}

// GetAccessToken returns a cached Pesapal bearer token or requests a fresh one when expired.
func (tm *TokenManager) GetAccessToken(ctx context.Context) (string, error) {
	if tm == nil {
		return "", errors.New("pesapal: token manager cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	tm.mu.RLock()
	if tm.token != "" && time.Now().Add(tokenExpiryBuffer).Before(tm.expiry) {
		token := tm.token
		tm.mu.RUnlock()
		return token, nil
	}
	tm.mu.RUnlock()

	tm.mu.Lock()
	defer tm.mu.Unlock()

	// Another goroutine may have refreshed the token while we waited for the write lock.
	if tm.token != "" && time.Now().Add(tokenExpiryBuffer).Before(tm.expiry) {
		return tm.token, nil
	}

	token, expiry, err := tm.fetchAccessToken(ctx)
	if err != nil {
		return "", err
	}

	tm.token = token
	tm.expiry = expiry
	return token, nil
}

func (tm *TokenManager) fetchAccessToken(ctx context.Context) (string, time.Time, error) {
	if tm.consumerKey == "" {
		return "", time.Time{}, errors.New("pesapal: consumer key is required")
	}
	if tm.consumerSecret == "" {
		return "", time.Time{}, errors.New("pesapal: consumer secret is required")
	}
	if tm.baseURL == "" {
		return "", time.Time{}, errors.New("pesapal: base URL is required")
	}

	payload, err := json.Marshal(AuthRequest{
		ConsumerKey:    tm.consumerKey,
		ConsumerSecret: tm.consumerSecret,
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("pesapal: marshal auth request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tm.baseURL+"/api/Auth/RequestToken", bytes.NewReader(payload))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("pesapal: create auth request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := tm.client.Do(withRateLimitProvider(ctx), req)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("pesapal: request token: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return "", time.Time{}, fmt.Errorf("pesapal: read auth response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return "", time.Time{}, fmt.Errorf("pesapal: auth request failed with HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var authResp AuthResponse
	if err := json.Unmarshal(body, &authResp); err != nil {
		return "", time.Time{}, fmt.Errorf("pesapal: decode auth response: %w", err)
	}

	if hasPesapalError(authResp.Error) {
		return "", time.Time{}, formatPesapalError("auth request", authResp.Error)
	}

	token := strings.TrimSpace(authResp.Token)
	if token == "" {
		return "", time.Time{}, errors.New("pesapal: auth response missing token")
	}

	expiry, err := parsePesapalTimestamp(authResp.ExpiryDate)
	if err != nil {
		// Leave expiry as zero value if unparseable so the next call refreshes instead of caching a stale token.
		return token, time.Time{}, nil
	}

	return token, expiry, nil
}

// Client handles authenticated HTTP communication with the Pesapal API v3.
// It is safe for concurrent use by multiple goroutines.
type Client struct {
	baseURL             string
	httpClient          *paykit.HTTPClient
	tokenManager        *TokenManager
	ipnNotificationType string
}

// NewClient creates and configures a Pesapal API v3 Client.
//
// Required fields in cfg: ConsumerKey and ConsumerSecret.
func NewClient(cfg Config) (*Client, error) {
	consumerKey := strings.TrimSpace(cfg.ConsumerKey)
	if consumerKey == "" {
		return nil, errors.New("pesapal: consumer key is required")
	}

	consumerSecret := strings.TrimSpace(cfg.ConsumerSecret)
	if consumerSecret == "" {
		return nil, errors.New("pesapal: consumer secret is required")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		if cfg.Environment == EnvironmentProduction {
			baseURL = ProductionBaseURL
		} else {
			baseURL = SandboxBaseURL
		}
	}

	notificationType := strings.ToUpper(strings.TrimSpace(cfg.IPNNotificationType))
	if notificationType == "" {
		notificationType = defaultIPNNotificationType
	} else if notificationType != http.MethodGet && notificationType != http.MethodPost {
		return nil, fmt.Errorf("pesapal: invalid IPN notification type %q: must be GET or POST", cfg.IPNNotificationType)
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
	}

	tokenManager := NewTokenManager(httpClient, consumerKey, consumerSecret, baseURL)

	return &Client{
		baseURL:             baseURL,
		httpClient:          httpClient,
		tokenManager:        tokenManager,
		ipnNotificationType: notificationType,
	}, nil
}

// GetTransactionStatus queries Pesapal for the current status and details of an order
// identified by orderTrackingID.
func (c *Client) GetTransactionStatus(ctx context.Context, orderTrackingID string) (*TransactionStatusResponse, error) {
	if c == nil {
		return nil, errors.New("pesapal: client cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	trackingID := strings.TrimSpace(orderTrackingID)
	if trackingID == "" {
		return nil, errors.New("pesapal: order tracking ID is required")
	}

	endpoint := "/api/Transactions/GetTransactionStatus?orderTrackingId=" + url.QueryEscape(trackingID)
	var statusResp TransactionStatusResponse
	if err := c.doAuthorizedJSON(ctx, http.MethodGet, endpoint, nil, &statusResp); err != nil {
		return nil, fmt.Errorf("pesapal: get transaction status: %w", err)
	}

	if hasPesapalError(statusResp.Error) {
		return nil, formatPesapalError("get transaction status", statusResp.Error)
	}

	return &statusResp, nil
}

func (c *Client) doAuthorizedJSON(ctx context.Context, method, path string, reqBody, respBody any) error {
	if ctx == nil {
		ctx = context.Background()
	}

	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return err
	}

	var bodyReader io.Reader
	if reqBody != nil {
		data, marshalErr := json.Marshal(reqBody)
		if marshalErr != nil {
			return fmt.Errorf("marshal request: %w", marshalErr)
		}
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(withRateLimitProvider(ctx), req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	if respBody != nil {
		if err := json.Unmarshal(body, respBody); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}

	return nil
}

func hasPesapalError(err *APIError) bool {
	if err == nil {
		return false
	}
	return strings.TrimSpace(err.Message) != "" || err.Code != nil || err.ErrorType != nil
}

func formatPesapalError(op string, err *APIError) error {
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(err.Message)
	if msg == "" {
		msg = "unknown error"
	}
	if err.Code != nil {
		return fmt.Errorf("pesapal: %s failed (code=%v): %s", op, err.Code, msg)
	}
	return fmt.Errorf("pesapal: %s failed: %s", op, msg)
}

func parsePesapalTimestamp(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, errors.New("empty timestamp")
	}

	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.9999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
	}
	for _, layout := range layouts {
		if ts, err := time.Parse(layout, trimmed); err == nil {
			return ts, nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized timestamp format %q", trimmed)
}
