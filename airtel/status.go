package airtel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

const maxStatusResponseBytes = 1 << 20 // 1 MiB

// QueryTransactionStatus calls the Airtel Money Transaction Enquiry endpoint
// (GET /standard/v1/payments/{id}) and returns the decoded response.
func (c *Client) QueryTransactionStatus(
	ctx context.Context,
	req TransactionStatusRequest,
) (*TransactionStatusResponse, error) {
	if c == nil {
		return nil, errors.New("airtel: client is required")
	}
	resp, _, err := c.queryTransactionStatus(ctx, req.TransactionID, c.country, c.currency)
	return resp, err
}

func (c *Client) queryTransactionStatus(
	ctx context.Context,
	transactionID string,
	country string,
	currency string,
) (*TransactionStatusResponse, []byte, error) {
	if c == nil {
		return nil, nil, errors.New("airtel: client is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}

	txnID := strings.TrimSpace(transactionID)
	if txnID == "" {
		return nil, nil, errors.New("airtel: transaction ID is required")
	}
	if strings.TrimSpace(c.baseURL) == "" {
		return nil, nil, errors.New("airtel: base URL is required")
	}
	if c.tokenManager == nil {
		return nil, nil, errors.New("airtel: token manager is required")
	}
	if c.httpClient == nil {
		return nil, nil, errors.New("airtel: HTTP client is required")
	}

	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("airtel: failed to get access token: %w", err)
	}

	if strings.TrimSpace(country) == "" {
		country = c.country
	} else {
		country = strings.ToUpper(strings.TrimSpace(country))
	}
	if strings.TrimSpace(currency) == "" {
		currency = c.currency
	} else {
		currency = strings.ToUpper(strings.TrimSpace(currency))
	}

	endpoint := strings.TrimRight(c.baseURL, "/") + "/standard/v1/payments/" + url.PathEscape(txnID)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("airtel: failed to create status request: %w", err)
	}

	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Country", country)
	httpReq.Header.Set("X-Currency", currency)

	resp, err := c.httpClient.Do(withRateLimitProvider(ctx), httpReq)
	if err != nil {
		return nil, nil, fmt.Errorf("airtel: status query request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if msg := strings.TrimSpace(string(errBody)); msg != "" {
			return nil, nil, fmt.Errorf("airtel: unexpected status code %d from status query: %s", resp.StatusCode, msg)
		}
		return nil, nil, fmt.Errorf("airtel: unexpected status code %d from status query", resp.StatusCode)
	}

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxStatusResponseBytes+1))
	if err != nil {
		return nil, nil, fmt.Errorf("airtel: failed to read status response: %w", err)
	}
	if len(rawBytes) > maxStatusResponseBytes {
		return nil, nil, fmt.Errorf("airtel: status response exceeds maximum size of %d bytes", maxStatusResponseBytes)
	}

	var statusResp TransactionStatusResponse
	if err := json.Unmarshal(rawBytes, &statusResp); err != nil {
		return nil, nil, fmt.Errorf("airtel: failed to decode status response: %w", err)
	}

	return &statusResp, rawBytes, nil
}

// QueryStatus retrieves the current state of an initiated Airtel Money transaction
// using the Transaction Enquiry endpoint (GET /standard/v1/payments/{id}).
//
// The transaction identifier is taken from req.TransactionID, falling back to
// req.Reference if TransactionID is empty. Optional "country" and "currency"
// entries in req.Metadata override the gateway's configured X-Country and
// X-Currency headers for the request.
//
// Airtel transaction status codes are mapped to paykit.TransactionStatus:
//   - "TS"  -> paykit.StatusSuccess (Transaction Success)
//   - "TIP" -> paykit.StatusProcessing (Transaction In Progress)
//   - "TF"  -> paykit.StatusFailed (Transaction Failed)
//   - "TA" or unrecognized -> paykit.StatusUnknown (safe non-terminal default)
func (g *Gateway) QueryStatus(ctx context.Context, req *paykit.StatusRequest) (*paykit.StatusResponse, error) {
	if g == nil || g.client == nil {
		return nil, errors.New("airtel: gateway is not initialized")
	}
	if req == nil {
		return nil, errors.New("airtel: status request cannot be nil")
	}

	txnID := strings.TrimSpace(req.TransactionID)
	if txnID == "" {
		txnID = strings.TrimSpace(req.Reference)
	}
	if txnID == "" {
		return nil, errors.New("airtel: transaction ID or reference is required for status query")
	}

	country := g.cfg.Country
	currency := g.cfg.Currency
	if req.Metadata != nil {
		if c := strings.TrimSpace(req.Metadata["country"]); c != "" {
			country = c
		}
		if cur := strings.TrimSpace(req.Metadata["currency"]); cur != "" {
			currency = cur
		}
	}

	statusResp, rawBytes, err := g.client.queryTransactionStatus(ctx, txnID, country, currency)
	if err != nil {
		return nil, err
	}

	mappedStatus := mapAirtelStatus(statusResp.Data.Transaction.Status)

	respTxnID := strings.TrimSpace(statusResp.Data.Transaction.ID)
	if respTxnID == "" {
		respTxnID = txnID
	}

	msg := strings.TrimSpace(statusResp.Data.Transaction.Message)
	if msg == "" {
		msg = strings.TrimSpace(statusResp.Status.Message)
	}

	metadata := map[string]any{
		"airtel_status": statusResp.Data.Transaction.Status,
	}
	if statusResp.Data.Transaction.StatusCode != "" {
		metadata["status_code"] = statusResp.Data.Transaction.StatusCode
	}
	if statusResp.Data.Transaction.AirtelMoneyID != "" {
		metadata["airtel_money_id"] = statusResp.Data.Transaction.AirtelMoneyID
	}
	if statusResp.Status.Code != "" {
		metadata["envelope_code"] = statusResp.Status.Code
	}

	return &paykit.StatusResponse{
		Success:       statusResp.Status.Success,
		Message:       msg,
		TransactionID: respTxnID,
		Status:        mappedStatus,
		Raw:           rawBytes,
		Metadata:      metadata,
	}, nil
}

func mapAirtelStatus(code string) paykit.TransactionStatus {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "TS":
		return paykit.StatusSuccess
	case "TIP":
		return paykit.StatusProcessing
	case "TF":
		return paykit.StatusFailed
	case "TA":
		return paykit.StatusUnknown
	default:
		return paykit.StatusUnknown
	}
}
