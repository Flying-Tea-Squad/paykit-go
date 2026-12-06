package pesapal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

var _ paykit.WebhookHandler = (*Client)(nil)

const maxIPNBodyBytes = 1 << 20 // 1 MiB

// IPNNotification is the payload Pesapal sends to the registered IPN URL.
type IPNNotification struct {
	OrderNotificationType  string `json:"OrderNotificationType"`
	OrderTrackingID        string `json:"OrderTrackingId"`
	OrderMerchantReference string `json:"OrderMerchantReference"`
}

// RegisterIPN registers an Instant Payment Notification (IPN) callback URL with
// Pesapal and returns the assigned ipn_id for use in order submission requests.
func (c *Client) RegisterIPN(ctx context.Context, ipnURL string) (string, error) {
	if c == nil {
		return "", errors.New("pesapal: client cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	trimmedURL := strings.TrimSpace(ipnURL)
	if trimmedURL == "" {
		return "", errors.New("pesapal: IPN URL is required")
	}

	parsedURL, err := url.ParseRequestURI(trimmedURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return "", fmt.Errorf("pesapal: invalid IPN URL %q: must be an absolute http or https URL", ipnURL)
	}

	reqBody := IPNRegistrationRequest{
		URL:                 trimmedURL,
		IPNNotificationType: c.ipnNotificationType,
	}

	var resp IPNRegistrationResponse
	if err := c.doAuthorizedJSON(ctx, http.MethodPost, "/api/URLSetup/RegisterIPN", reqBody, &resp); err != nil {
		return "", fmt.Errorf("pesapal: register IPN: %w", err)
	}

	if hasPesapalError(resp.Error) {
		return "", formatPesapalError("register IPN", resp.Error)
	}

	ipnID := strings.TrimSpace(resp.IPNID)
	if ipnID == "" {
		return "", errors.New("pesapal: register IPN response missing ipn_id")
	}

	return ipnID, nil
}

// ParseAndVerify parses an incoming Pesapal IPN HTTP request (GET query parameters
// or POST JSON body), queries Pesapal's GetTransactionStatus endpoint to verify
// the transaction state, and returns a normalized *paykit.Event.
//
// Side Effects: ParseAndVerify reads and consumes r.Body when present and issues
// an outbound authenticated HTTP request to Pesapal's GetTransactionStatus API.
func (c *Client) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	if c == nil {
		return nil, errors.New("pesapal: client cannot be nil")
	}
	if r == nil {
		return nil, errors.New("pesapal: request cannot be nil")
	}

	notification, rawBytes, err := extractIPNNotification(r)
	if err != nil {
		return nil, err
	}

	orderTrackingID := strings.TrimSpace(notification.OrderTrackingID)
	if orderTrackingID == "" {
		return nil, errors.New("pesapal: IPN notification missing OrderTrackingId")
	}

	statusResp, err := c.GetTransactionStatus(r.Context(), orderTrackingID)
	if err != nil {
		return nil, err
	}

	return buildIPNEvent(notification, statusResp, rawBytes)
}

func extractIPNNotification(r *http.Request) (IPNNotification, []byte, error) {
	var notification IPNNotification
	var rawBytes []byte

	if r.Body != nil {
		defer func() { _ = r.Body.Close() }()
		body, err := io.ReadAll(io.LimitReader(r.Body, maxIPNBodyBytes+1))
		if err != nil {
			return IPNNotification{}, nil, fmt.Errorf("pesapal: read IPN body: %w", err)
		}
		if len(body) > maxIPNBodyBytes {
			return IPNNotification{}, nil, fmt.Errorf("pesapal: IPN body exceeds maximum size of %d bytes", maxIPNBodyBytes)
		}

		if len(bytes.TrimSpace(body)) > 0 {
			if err := decodeSingleJSON(body, &notification, "parse IPN payload"); err != nil {
				return IPNNotification{}, nil, err
			}
			rawBytes = body
		}
	}

	// Support GET IPN callbacks and query-parameter fallbacks.
	if r.URL != nil {
		q := r.URL.Query()
		if strings.TrimSpace(notification.OrderTrackingID) == "" {
			notification.OrderTrackingID = q.Get("OrderTrackingId")
		}
		if strings.TrimSpace(notification.OrderNotificationType) == "" {
			notification.OrderNotificationType = q.Get("OrderNotificationType")
		}
		if strings.TrimSpace(notification.OrderMerchantReference) == "" {
			notification.OrderMerchantReference = q.Get("OrderMerchantReference")
		}
	}

	if len(rawBytes) == 0 {
		encoded, err := json.Marshal(notification)
		if err != nil {
			return IPNNotification{}, nil, fmt.Errorf("pesapal: marshal IPN query payload: %w", err)
		}
		rawBytes = encoded
	}

	return notification, rawBytes, nil
}

func decodeSingleJSON(data []byte, dst any, op string) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("pesapal: %s: %w", op, err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("pesapal: %s: unexpected trailing data after JSON payload", op)
	}
	return nil
}

func buildIPNEvent(ipn IPNNotification, statusResp *TransactionStatusResponse, raw []byte) (*paykit.Event, error) {
	status, eventType, errorCode := mapPesapalStatus(statusResp)

	reference := strings.TrimSpace(statusResp.MerchantReference)
	if reference == "" {
		reference = strings.TrimSpace(ipn.OrderMerchantReference)
	}

	var amount paykit.Money
	currency := strings.ToUpper(strings.TrimSpace(statusResp.Currency))
	if currency != "" || statusResp.Amount != 0 {
		cents, err := floatToMinorUnits(statusResp.Amount)
		if err != nil {
			return nil, fmt.Errorf("pesapal: invalid transaction amount: %w", err)
		}
		amount = paykit.NewMoney(cents, currency)
	}

	ts, _ := parsePesapalTimestamp(statusResp.CreatedDate)

	metadata := make(map[string]any)
	setNonEmptyMetadata(metadata, "orderNotificationType", ipn.OrderNotificationType)
	setNonEmptyMetadata(metadata, "confirmationCode", statusResp.ConfirmationCode)
	setNonEmptyMetadata(metadata, "paymentMethod", statusResp.PaymentMethod)
	setNonEmptyMetadata(metadata, "paymentAccount", statusResp.PaymentAccount)
	setNonEmptyMetadata(metadata, "paymentStatusDescription", statusResp.PaymentStatusDescription)
	setNonEmptyMetadata(metadata, "paymentStatusCode", statusResp.PaymentStatusCode)
	setNonEmptyMetadata(metadata, "description", statusResp.Description)
	setNonEmptyMetadata(metadata, "message", statusResp.Message)
	metadata["statusCode"] = statusResp.StatusCode

	return &paykit.Event{
		Provider:      "pesapal",
		Type:          eventType,
		TransactionID: strings.TrimSpace(ipn.OrderTrackingID),
		Reference:     reference,
		Amount:        amount,
		Timestamp:     ts,
		Status:        status,
		ErrorCode:     errorCode,
		Raw:           json.RawMessage(bytes.Clone(raw)),
		Metadata:      metadata,
	}, nil
}

func mapPesapalStatus(resp *TransactionStatusResponse) (paykit.TransactionStatus, paykit.EventType, string) {
	desc := strings.ToUpper(strings.TrimSpace(resp.PaymentStatusDescription))

	switch {
	case desc == "COMPLETED" || (desc == "" && resp.StatusCode == 1):
		return paykit.StatusSuccess, paykit.EventChargeCompleted, ""
	case desc == "REVERSED" || (desc == "" && resp.StatusCode == 3):
		return paykit.StatusCancelled, paykit.EventChargeFailed, mapPesapalErrorCode(resp)
	case desc == "FAILED" || desc == "INVALID" || (desc == "" && (resp.StatusCode == 2 || resp.StatusCode == 0)):
		return paykit.StatusFailed, paykit.EventChargeFailed, mapPesapalErrorCode(resp)
	default:
		parsed := paykit.ParseTransactionStatus(resp.PaymentStatusDescription)
		if parsed == paykit.StatusSuccess {
			return paykit.StatusSuccess, paykit.EventChargeCompleted, ""
		}
		return parsed, paykit.EventChargeFailed, mapPesapalErrorCode(resp)
	}
}

func mapPesapalErrorCode(resp *TransactionStatusResponse) string {
	if code := strings.TrimSpace(resp.PaymentStatusCode); code != "" {
		return paykit.MapGatewayErrorCode("pesapal", code)
	}
	return paykit.MapGatewayErrorCode("pesapal", strconv.Itoa(resp.StatusCode))
}

func floatToMinorUnits(amount float64) (int64, error) {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return 0, errors.New("amount must be finite")
	}
	scaled := math.Round(amount * 100)
	if scaled > math.MaxInt64 || scaled < math.MinInt64 {
		return 0, errors.New("amount overflows int64 minor units")
	}
	return int64(scaled), nil
}

func setNonEmptyMetadata(metadata map[string]any, key, value string) {
	if trimmed := strings.TrimSpace(value); trimmed != "" {
		metadata[key] = trimmed
	}
}
