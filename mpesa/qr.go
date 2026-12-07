package mpesa

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	qrGeneratePath = "/mpesa/qrcode/v1/generate"
	defaultQRSize  = 300
	maxQRSize      = 1000
	maxResponse    = 1 << 20 // 1 MiB
)

var ErrInvalidRequest = errors.New("mpesa: invalid request")

type TransactionType string

const (
	TransactionTypeBuyGoods       TransactionType = "BG"
	TransactionTypeWithdrawAgent  TransactionType = "WA"
	TransactionTypePayBill        TransactionType = "PB"
	TransactionTypeSendMoney      TransactionType = "SM"
	TransactionTypeSendToBusiness TransactionType = "SB"
)

func (t TransactionType) valid() bool {
	switch t {
	case TransactionTypeBuyGoods, TransactionTypeWithdrawAgent,
		TransactionTypePayBill, TransactionTypeSendMoney, TransactionTypeSendToBusiness:
		return true
	}
	return false
}

// PNG decodes the QR code into raw PNG bytes.
func (r *DynamicQRResponse) PNG() ([]byte, error) {
	return base64.StdEncoding.DecodeString(r.QRCode)
}

type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("mpesa: api error: status %d: %s", e.StatusCode, e.Body)
}

func (r DynamicQRRequest) validate() error {
	var errs []error
	add := func(msg string, args ...any) {
		errs = append(errs, fmt.Errorf("%w: "+msg, append([]any{ErrInvalidRequest}, args...)...))
	}

	if strings.TrimSpace(r.MerchantName) == "" {
		add("merchant name is required")
	}
	if strings.TrimSpace(r.RefNo) == "" {
		add("reference is required")
	}
	if r.Amount <= 0 {
		add("amount must be greater than zero")
	}
	if !TransactionType(r.TrxCode).valid() {
		add("invalid transaction type %q", r.TrxCode)
	}
	if strings.TrimSpace(r.CPI) == "" {
		add("credit party identifier is required")
	}
	if r.Size < 0 || r.Size > maxQRSize {
		add("size must be between 1 and %d (or 0 for default)", maxQRSize)
	}
	return errors.Join(errs...)
}

func (r DynamicQRRequest) payload() dynamicQRPayload {
	size := r.Size
	if size == 0 {
		size = defaultQRSize
	}
	return dynamicQRPayload{
		MerchantName: strings.TrimSpace(r.MerchantName),
		RefNo:        strings.TrimSpace(r.RefNo),
		Amount:       int64(r.Amount),
		TrxCode:      string(r.TrxCode),
		CPI:          strings.TrimSpace(r.CPI),
		Size:         strconv.Itoa(size),
	}
}

func (c *Client) GenerateDynamicQR(ctx context.Context, req DynamicQRRequest) (*DynamicQRResponse, error) {
	if err := req.validate(); err != nil {
		return nil, err
	}

	body, err := json.Marshal(req.payload())
	if err != nil {
		return nil, fmt.Errorf("mpesa: marshal qr request: %w", err)
	}

	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("mpesa: get access token: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+qrGeneratePath, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("mpesa: build qr request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(ctx, httpReq)
	if err != nil {
		return nil, fmt.Errorf("mpesa: qr request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil {
		return nil, fmt.Errorf("mpesa: read qr response: %w", err)
	}
	if len(raw) > maxResponse {
		return nil, fmt.Errorf("mpesa: qr response exceeds %d bytes", maxResponse)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &APIError{StatusCode: resp.StatusCode, Body: string(raw)}
	}

	var out DynamicQRResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("mpesa: decode qr response: %w", err)
	}
	if out.QRCode == "" {
		return nil, fmt.Errorf("mpesa: empty qr code in response (%s: %s)", out.ResponseCode, out.ResponseDescription)
	}
	return &out, nil
}
