package mpesa

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Flying-Tea-Squad/paykit-go"
)

// AccessTokenProvider supplies OAuth access tokens for M-Pesa API requests.
type AccessTokenProvider interface {
	GetAccessToken(ctx context.Context) (string, error)
}

// Client sends requests to the M-Pesa API.
type Client struct {
	baseURL string
	// httpClient is held as an unexported pointer rather than embedded to encapsulate transport
	// methods, avoid copying internal mutexes, and share connection pools with token managers.
	httpClient   *paykit.HTTPClient
	passkey      string
	tokenManager AccessTokenProvider
}

// NewClient creates an M-Pesa API client.
func NewClient(
	baseURL string,
	httpClient *paykit.HTTPClient,
	passkey string,
	tokenManager AccessTokenProvider,
) *Client {
	if httpClient == nil {
		httpClient = paykit.NewHTTPClient(paykit.HTTPClientConfig{
			IdempotencyPolicy: paykit.IdempotencyPolicyOptional,
		})
	}

	return &Client{
		baseURL:      baseURL,
		httpClient:   httpClient,
		passkey:      passkey,
		tokenManager: tokenManager,
	}
}

// STKPush sends an STK Push payment request to the M-Pesa API.
func (c *Client) STKPush(ctx context.Context, req STKPushRequest) (*STKPushResponse, error) {
	if strings.TrimSpace(req.BusinessShortCode) == "" {
		return nil, errors.New("mpesa: business short code is required")
	}
	if req.Amount <= 0 {
		return nil, errors.New("mpesa: amount must be greater than zero")
	}
	if strings.TrimSpace(req.PartyA) == "" {
		return nil, errors.New("mpesa: party A is required")
	}
	if strings.TrimSpace(req.PartyB) == "" {
		return nil, errors.New("mpesa: party B is required")
	}
	if strings.TrimSpace(req.PhoneNumber) == "" {
		return nil, errors.New("mpesa: phone number is required")
	}
	if strings.TrimSpace(req.CallBackURL) == "" {
		return nil, errors.New("mpesa: callback URL is required")
	}

	if req.Timestamp == "" {
		req.Timestamp = generateTimestamp()
	}
	if req.Password == "" {
		if c.passkey == "" {
			return nil, errors.New("mpesa: passkey is required to generate STK push password")
		}
		req.Password = generatePassword(
			req.BusinessShortCode,
			c.passkey,
			req.Timestamp,
		)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}

	endpoint := strings.TrimRight(c.baseURL, "/") + "/mpesa/stkpush/v1/processrequest"
	httpReq, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)

	if err != nil {
		return nil, err
	}

	if c.tokenManager == nil {
		return nil, fmt.Errorf("mpesa: token manager is required")
	}

	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return nil, err
	}

	httpReq.Header.Set("Authorization", "Bearer "+token)

	if req.IdempotencyKey != "" {
		httpReq.Header.Set("Idempotency-Key", req.IdempotencyKey)
	}

	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(withRateLimitProvider(ctx), httpReq)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if msg := strings.TrimSpace(string(body)); msg != "" {
			return nil, fmt.Errorf("unexpected status code: %d: %s", resp.StatusCode, msg)
		}
		return nil, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}

	var stkResp STKPushResponse

	err = json.NewDecoder(resp.Body).Decode(&stkResp)
	if err != nil {
		return nil, err
	}

	return &stkResp, nil
}
