package airtel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	paykit "github.com/Flying-Tea-Squad/paykit-go"
)

var (
	_ paykit.Gateway   = (*Gateway)(nil)
	_ paykit.Disburser = (*Gateway)(nil)
)

const (
	maxAirtelResponseBytes     = 1 << 20 // 1 MiB
	collectionEndpoint         = "/merchant/v1/payments/"
	disbursementEndpoint       = "/standard/v1/disbursements/"
	defaultCollectionTxnType   = "Collection"
	defaultDisbursementTxnType = "Disbursement"
)

// Charge initiates an Airtel Money USSD Push collection request.
//
// It maps a paykit.ChargeRequest to Airtel's merchant collection API. On
// provider acceptance, it returns StatusPendingAction because the customer must
// authorize the prompt on their handset. Provider-side rejections are returned
// as a non-error response with Success=false and a mapped ErrorCode.
func (g *Gateway) Charge(ctx context.Context, req *paykit.ChargeRequest) (*paykit.ChargeResponse, error) {
	if g == nil || g.client == nil {
		return nil, errors.New("airtel: gateway is not initialized")
	}
	if req == nil {
		return nil, errors.New("airtel: charge request cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	country, currency := g.resolveCountryCurrency(req.Metadata)
	if err := validateAmountForCurrency(req.Amount, currency, "charge"); err != nil {
		return nil, err
	}

	msisdn, err := normalizeAirtelMSISDN(req.Phone, country)
	if err != nil {
		return nil, fmt.Errorf("airtel: invalid phone number: %w", err)
	}

	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		reference = strings.TrimSpace(req.IdempotencyKey)
	}
	if reference == "" {
		id, err := generateTransactionID()
		if err != nil {
			return nil, fmt.Errorf("airtel: generate charge transaction id: %w", err)
		}
		reference = id
	}
	txnID := reference

	amount, err := formatAmountMajorUnits(req.Amount.Amount(), currency)
	if err != nil {
		return nil, fmt.Errorf("airtel: format charge amount: %w", err)
	}

	payload := CollectionRequest{
		Reference: reference,
		Subscriber: Subscriber{
			Country:  country,
			Currency: currency,
			MSISDN:   msisdn,
		},
		Transaction: CollectionTransaction{
			Amount:   amount,
			Country:  country,
			Currency: currency,
			ID:       txnID,
			Type:     defaultCollectionTxnType,
		},
	}

	var airtelResp CollectionResponse
	raw, _, err := g.client.doJSON(ctx, http.MethodPost, collectionEndpoint, country, currency, req.IdempotencyKey, payload, &airtelResp)
	if err != nil {
		return nil, err
	}

	outcome := evaluateAirtelOutcome(airtelResp.Status, airtelResp.Data.Transaction.Status, airtelResp.Data.Transaction.StatusCode, true)
	message := firstNonEmpty(strings.TrimSpace(airtelResp.Data.Transaction.Message), strings.TrimSpace(airtelResp.Status.Message))
	respTxnID := firstNonEmpty(strings.TrimSpace(airtelResp.Data.Transaction.ID), txnID)

	resp := &paykit.ChargeResponse{
		Success:           outcome.success,
		Message:           message,
		TransactionID:     respTxnID,
		CheckoutRequestID: respTxnID,
		Status:            outcome.status,
		ErrorCode:         outcome.errorCode,
		Raw:               raw,
		Metadata: map[string]any{
			"provider":        "airtel",
			"reference":       reference,
			"country":         country,
			"currency":        currency,
			"msisdn":          msisdn,
			"provider_status": strings.TrimSpace(airtelResp.Data.Transaction.Status),
			"status_code": firstNonEmpty(
				strings.TrimSpace(airtelResp.Data.Transaction.StatusCode),
				strings.TrimSpace(airtelResp.Status.ResponseCode),
				strings.TrimSpace(airtelResp.Status.ResultCode),
				strings.TrimSpace(airtelResp.Status.Code),
			),
			"envelope_code":    strings.TrimSpace(airtelResp.Status.Code),
			"envelope_success": airtelResp.Status.Success,
		},
	}
	return resp, nil
}

// Disburse transfers funds to an Airtel Money recipient (B2C disbursement).
//
// It maps a paykit.DisbursementRequest to Airtel's disbursement API. The
// Airtel payload requires a PIN; provide it via req.Metadata["pin"] or
// Config.DisbursementPIN. Accepted requests return StatusProcessing.
//
// Security: the PIN is sensitive. If provided via req.Metadata["pin"],
// callers must not log or persist the request Metadata unredacted, since it
// may expose the disbursement PIN. Prefer Config.DisbursementPIN where possible.
func (g *Gateway) Disburse(ctx context.Context, req *paykit.DisbursementRequest) (*paykit.DisbursementResponse, error) {
	if g == nil || g.client == nil {
		return nil, errors.New("airtel: gateway is not initialized")
	}
	if req == nil {
		return nil, errors.New("airtel: disbursement request cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	country, currency := g.resolveCountryCurrency(req.Metadata)
	if err := validateAmountForCurrency(req.Amount, currency, "disbursement"); err != nil {
		return nil, err
	}

	msisdn, err := normalizeAirtelMSISDN(req.Phone, country)
	if err != nil {
		return nil, fmt.Errorf("airtel: invalid recipient phone: %w", err)
	}

	pin := ""
	if req.Metadata != nil {
		pin = strings.TrimSpace(req.Metadata["pin"])
	}
	if pin == "" {
		pin = strings.TrimSpace(g.cfg.DisbursementPIN)
	}
	if pin == "" {
		return nil, errors.New("airtel: disbursement PIN is required (set Config.DisbursementPIN or metadata[\"pin\"])")
	}

	reference := strings.TrimSpace(req.Reference)
	if reference == "" {
		reference = strings.TrimSpace(req.IdempotencyKey)
	}
	if reference == "" {
		id, err := generateTransactionID()
		if err != nil {
			return nil, fmt.Errorf("airtel: generate disbursement transaction id: %w", err)
		}
		reference = id
	}
	txnID := reference

	amount, err := formatAmountMajorUnits(req.Amount.Amount(), currency)
	if err != nil {
		return nil, fmt.Errorf("airtel: format disbursement amount: %w", err)
	}

	firstName, lastName := splitRecipientName(req.RecipientName)
	payload := DisbursementRequest{
		Reference: reference,
		PIN:       pin,
		Payee: Payee{
			Country:   country,
			Currency:  currency,
			MSISDN:    msisdn,
			FirstName: firstName,
			LastName:  lastName,
		},
		Transaction: DisbursementTransaction{
			Amount:   amount,
			Country:  country,
			Currency: currency,
			ID:       txnID,
			Type:     defaultDisbursementTxnType,
		},
	}

	var airtelResp DisbursementResponse
	raw, _, err := g.client.doJSON(ctx, http.MethodPost, disbursementEndpoint, country, currency, req.IdempotencyKey, payload, &airtelResp)
	if err != nil {
		return nil, err
	}

	outcome := evaluateAirtelOutcome(airtelResp.Status, airtelResp.Data.Transaction.Status, airtelResp.Data.Transaction.StatusCode, false)
	message := firstNonEmpty(strings.TrimSpace(airtelResp.Data.Transaction.Message), strings.TrimSpace(airtelResp.Status.Message))
	respTxnID := firstNonEmpty(strings.TrimSpace(airtelResp.Data.Transaction.ID), strings.TrimSpace(airtelResp.Data.Transaction.TransactionID), txnID)

	resp := &paykit.DisbursementResponse{
		Success:       outcome.success,
		Message:       message,
		TransactionID: respTxnID,
		Status:        outcome.status,
		ErrorCode:     outcome.errorCode,
		Raw:           raw,
		Metadata: map[string]any{
			"provider":        "airtel",
			"reference":       reference,
			"country":         country,
			"currency":        currency,
			"msisdn":          msisdn,
			"provider_status": strings.TrimSpace(airtelResp.Data.Transaction.Status),
			"status_code": firstNonEmpty(
				strings.TrimSpace(airtelResp.Data.Transaction.StatusCode),
				strings.TrimSpace(airtelResp.Status.ResponseCode),
				strings.TrimSpace(airtelResp.Status.ResultCode),
				strings.TrimSpace(airtelResp.Status.Code),
			),
			"envelope_code":    strings.TrimSpace(airtelResp.Status.Code),
			"envelope_success": airtelResp.Status.Success,
		},
	}
	return resp, nil
}

// Refund is not currently supported by the Airtel adapter.
func (g *Gateway) Refund(ctx context.Context, req *paykit.RefundRequest) (*paykit.RefundResponse, error) {
	if g == nil || g.client == nil {
		return nil, errors.New("airtel: gateway is not initialized")
	}
	if req == nil {
		return nil, errors.New("airtel: refund request cannot be nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.TransactionID) == "" {
		return nil, errors.New("airtel: transaction ID is required for refund")
	}
	return nil, errors.New("airtel: refund is not supported")
}

func (g *Gateway) resolveCountryCurrency(metadata map[string]string) (string, string) {
	country := g.cfg.Country
	currency := g.cfg.Currency
	if metadata != nil {
		if v := strings.TrimSpace(metadata["country"]); v != "" {
			country = strings.ToUpper(v)
		}
		if v := strings.TrimSpace(metadata["currency"]); v != "" {
			currency = strings.ToUpper(v)
		}
	}
	if strings.TrimSpace(country) == "" {
		country = defaultCountry
	}
	if strings.TrimSpace(currency) == "" {
		currency = defaultCurrency
	}
	return strings.ToUpper(strings.TrimSpace(country)), strings.ToUpper(strings.TrimSpace(currency))
}

func validateAmountForCurrency(amount paykit.Money, currency string, op string) error {
	if amount.Amount() <= 0 {
		return fmt.Errorf("airtel: %s amount must be greater than zero", op)
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = defaultCurrency
	}
	if amount.Currency() != "" && strings.ToUpper(strings.TrimSpace(amount.Currency())) != cur {
		return fmt.Errorf("airtel: unsupported currency %q (expected %s)", amount.Currency(), cur)
	}
	// Ensure currency is recognized for subunit formatting.
	if _, ok := currencyMinorUnits[cur]; !ok {
		// Allow unknown currencies but treat as 2-decimal by default.
		return nil
	}
	return nil
}

var currencyMinorUnits = map[string]int{
	// zero-decimal currencies
	"BIF": 0, "CLP": 0, "DJF": 0, "GNF": 0, "JPY": 0, "KMF": 0, "KRW": 0,
	"MGA": 0, "PYG": 0, "RWF": 0, "UGX": 0, "VND": 0, "VUV": 0, "XAF": 0,
	"XOF": 0, "XPF": 0,
	// three-decimal currencies
	"BHD": 3, "JOD": 3, "KWD": 3, "OMR": 3, "TND": 3,
	// common Airtel currencies / default 2-decimal
	"KES": 2, "TZS": 2, "ZMW": 2, "NGN": 2, "GHS": 2, "MWK": 2, "ZAR": 2,
	"USD": 2, "EUR": 2, "GBP": 2, "CDF": 2, "ETB": 2, "SCR": 2, "SLL": 2,
	"SLE": 2, "LRD": 2, "NAD": 2, "SZL": 2, "MZN": 2, "AOA": 2,
}

func formatAmountMajorUnits(minor int64, currency string) (string, error) {
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = defaultCurrency
	}
	decimals, ok := currencyMinorUnits[cur]
	if !ok {
		decimals = 2
	}
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	pow := int64(1)
	for i := 0; i < decimals; i++ {
		pow *= 10
	}
	whole := minor / pow
	frac := minor % pow
	if decimals == 0 {
		return fmt.Sprintf("%s%d", sign, whole), nil
	}
	return fmt.Sprintf("%s%d.%0*d", sign, whole, decimals, frac), nil
}

func normalizeAirtelMSISDN(phone string, country string) (string, error) {
	trimmed := strings.TrimSpace(phone)
	if trimmed == "" {
		return "", paykit.ErrInvalidPhoneNumberSentinel
	}

	country = strings.ToUpper(strings.TrimSpace(country))

	// For Kenya, reuse the existing strict validator, then strip the country
	// calling code because Airtel requires the national significant number
	// without the country prefix (country is sent separately in X-Country).
	if country == "KE" || country == "" {
		if normalized, err := paykit.FormatKenyanPhone(trimmed); err == nil {
			return strings.TrimPrefix(normalized, "254"), nil
		}
		// fall through to generic normalization for non-KE numbers even in KE config
	}

	cleaned := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r
		case r == '+', r == ' ', r == '-', r == '.', r == '(', r == ')':
			return -1
		default:
			return r // invalid char marker
		}
	}, trimmed)
	if cleaned == "" {
		return "", paykit.ErrInvalidPhoneNumberSentinel
	}
	for _, r := range cleaned {
		if r < '0' || r > '9' {
			return "", paykit.ErrInvalidPhoneNumberSentinel
		}
	}
	cleaned = strings.TrimLeft(cleaned, "0")

	// Strip the country calling code for the configured country so the payload
	// carries the national significant number only (Airtel requirement).
	if code, ok := countryCallingCode[country]; ok && strings.HasPrefix(cleaned, code) {
		cleaned = strings.TrimPrefix(cleaned, code)
	}
	if cleaned == "" {
		return "", paykit.ErrInvalidPhoneNumberSentinel
	}
	if len(cleaned) < 7 || len(cleaned) > 15 {
		return "", paykit.ErrInvalidPhoneNumberSentinel
	}
	return cleaned, nil
}

// countryCallingCode maps ISO 3166-1 alpha-2 country codes to their
// international calling prefixes. Used to strip the country prefix from a
// MSISDN before sending it to Airtel, which expects the national significant
// number only.
var countryCallingCode = map[string]string{
	"KE": "254", "UG": "256", "TZ": "255", "ZM": "260", "NG": "234",
	"GH": "233", "MW": "265", "ZW": "263", "RW": "250", "CM": "237",
	"CI": "225", "SN": "221", "ML": "223", "BF": "226", "NE": "227",
	"TG": "228", "BJ": "229", "GW": "245", "CV": "238", "ST": "239",
	"GQ": "240", "GA": "241", "CG": "242", "CD": "243", "AO": "244",
	"BW": "267", "NA": "264", "SZ": "268", "LS": "266", "MG": "261",
	"MU": "230", "SC": "248", "KM": "269", "DJ": "253", "ET": "251",
	"ER": "291", "SS": "211", "SD": "249", "EG": "20", "LY": "218",
	"TN": "216", "DZ": "213", "MA": "212",
}

// generateTransactionID returns a unique transaction identifier suitable for
// Airtel's transaction.id field, which must be unique per transaction.
func generateTransactionID() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "paykit-" + hex.EncodeToString(b), nil
}

func splitRecipientName(name string) (string, string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", ""
	}
	parts := strings.Fields(name)
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type airtelOutcome struct {
	success   bool
	status    paykit.TransactionStatus
	errorCode string
}

// airtelEnvelopeSuccess reports whether the Airtel status envelope indicates a
// successful outcome. Airtel returns the HTTP status in `status.code`
// ("200", "400", "500"), while the product-specific error/success code
// (DP008... / DP009...) is carried in `status.response_code` (with legacy
// `status.result_code` for ESB common codes).
func airtelEnvelopeSuccess(status StatusEnvelope) bool {
	if !status.Success {
		return false
	}
	// Airtel returns the HTTP status in `status.code` ("200", "400", "500"),
	// while the product-specific error/success code (DP008... / DP009...) is
	// carried in `status.response_code` (with legacy `status.result_code` for
	// ESB... common codes). When any code is present, every non-empty code must
	// indicate success: an HTTP 200 envelope must not mask an error or ambiguous
	// product code (e.g. code "200" with response_code "DP00800001007"). When no
	// code is present, fall back to the envelope's success flag.
	for _, raw := range []string{status.Code, status.ResponseCode, status.ResultCode} {
		if code := strings.TrimSpace(raw); code != "" && !isAirtelSuccessCode(code) {
			return false
		}
	}
	return true
}

// evaluateAirtelOutcome applies the success rule: status.success +
// status.code/response_code/result_code + transaction status.
func evaluateAirtelOutcome(status StatusEnvelope, txStatus, txStatusCode string, isCollection bool) airtelOutcome {
	envelopeCode := strings.TrimSpace(status.Code)
	responseCode := strings.TrimSpace(status.ResponseCode)
	resultCode := strings.TrimSpace(status.ResultCode)
	txCode := strings.TrimSpace(txStatusCode)
	normalizedTxStatus := strings.ToUpper(strings.TrimSpace(txStatus))
	mappedTxStatus := mapAirtelStatus(normalizedTxStatus)

	// bestCode prefers the product-specific error/success code (response_code,
	// then legacy result_code) over the HTTP envelope code.
	bestCode := firstNonEmpty(txCode, responseCode, resultCode, envelopeCode, normalizedTxStatus)

	// Explicit transaction statuses take precedence.
	switch normalizedTxStatus {
	case "TS":
		if airtelEnvelopeSuccess(status) {
			return airtelOutcome{success: true, status: paykit.StatusSuccess}
		}
		// Transaction says success but envelope disagrees: treat as failure/rejection.
		return airtelOutcome{success: false, status: paykit.StatusFailed, errorCode: paykit.MapGatewayErrorCode("airtel", bestCode)}
	case "TF":
		return airtelOutcome{success: false, status: paykit.StatusFailed, errorCode: paykit.MapGatewayErrorCode("airtel", bestCode)}
	case "TA":
		// Ambiguous / still processing: non-terminal to avoid unsafe retries that
		// could double-charge or double-pay.
		return airtelOutcome{success: false, status: paykit.StatusUnknown, errorCode: paykit.MapGatewayErrorCode("airtel", bestCode)}
	case "TIP":
		if airtelEnvelopeSuccess(status) {
			if isCollection {
				return airtelOutcome{success: true, status: paykit.StatusPendingAction}
			}
			return airtelOutcome{success: true, status: paykit.StatusProcessing}
		}
		return airtelOutcome{success: false, status: paykit.StatusProcessing, errorCode: paykit.MapGatewayErrorCode("airtel", bestCode)}
	}

	// No explicit tx status: fall back to envelope.
	if airtelEnvelopeSuccess(status) {
		if isCollection {
			return airtelOutcome{success: true, status: paykit.StatusPendingAction}
		}
		// disbursement accepted async
		return airtelOutcome{success: true, status: paykit.StatusProcessing}
	}

	// Envelope indicates non-success; map best available code.
	code := bestCode
	if code == "" {
		code = "processing_error"
	}
	failureStatus := mappedTxStatus
	if failureStatus == paykit.StatusUnknown || failureStatus == paykit.StatusProcessing || failureStatus == paykit.StatusPendingAction {
		failureStatus = paykit.StatusFailed
	}
	// Ambiguous envelope codes (DP00800001000 / DP00900001000) mean the
	// transaction is still processing and should be enquired. With no explicit
	// transaction status, do not promote them to a terminal failure: treating an
	// ambiguous collection or disbursement as terminally failed can cause
	// callers to retry and double-charge or double-pay. Report StatusUnknown
	// instead (a safe non-terminal default).
	if airtelAmbiguousCode(code) {
		failureStatus = paykit.StatusUnknown
	}
	return airtelOutcome{success: false, status: failureStatus, errorCode: paykit.MapGatewayErrorCode("airtel", code)}
}

// airtelAmbiguousCodes are Airtel product codes that mean the transaction is
// still processing and in an ambiguous state; callers should enquire rather
// than treat the outcome as terminally failed.
var airtelAmbiguousCodes = map[string]bool{
	"DP00800001000": true, // Collection: Ambiguous / still processing
	"DP00900001000": true, // Disbursement: Ambiguous / still processing
}

func airtelAmbiguousCode(code string) bool {
	return airtelAmbiguousCodes[strings.TrimSpace(strings.ToUpper(code))]
}

func isAirtelSuccessCode(code string) bool {
	code = strings.TrimSpace(strings.ToUpper(code))
	switch code {
	case "200", "201", "202", "DP00800001001", "DP00900001001", "DP00800001001SUCCESS", "SUCCESS", "OK":
		// DP00800001001 / DP00900001001 are Success per Airtel spec.
		// DP00800001000 / DP00900001000 (Ambiguous) and any DP...000 code are
		// intentionally NOT treated as success.
		// Empty strings are not success codes; callers must supply a code.
		return true
	default:
		return false
	}
}

func (c *Client) doJSON(
	ctx context.Context,
	method string,
	path string,
	country string,
	currency string,
	idempotencyKey string,
	payload any,
	out any,
) ([]byte, int, error) {
	if c == nil {
		return nil, 0, errors.New("airtel: client is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if strings.TrimSpace(c.baseURL) == "" {
		return nil, 0, errors.New("airtel: base URL is required")
	}
	if c.tokenManager == nil {
		return nil, 0, errors.New("airtel: token manager is required")
	}
	if c.httpClient == nil {
		return nil, 0, errors.New("airtel: HTTP client is required")
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, fmt.Errorf("airtel: encode request: %w", err)
	}

	endpoint := strings.TrimRight(c.baseURL, "/") + path
	httpReq, err := http.NewRequestWithContext(ctx, method, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, 0, fmt.Errorf("airtel: create request: %w", err)
	}

	token, err := c.tokenManager.GetAccessToken(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("airtel: failed to get access token: %w", err)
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

	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-Country", country)
	httpReq.Header.Set("X-Currency", currency)
	if strings.TrimSpace(idempotencyKey) != "" {
		httpReq.Header.Set("Idempotency-Key", strings.TrimSpace(idempotencyKey))
	}

	resp, err := c.httpClient.Do(withRateLimitProvider(ctx), httpReq)
	if err != nil {
		return nil, 0, fmt.Errorf("airtel: request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAirtelResponseBytes+1))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("airtel: read response: %w", err)
	}
	if len(raw) > maxAirtelResponseBytes {
		return nil, resp.StatusCode, fmt.Errorf("airtel: response exceeds maximum size of %d bytes", maxAirtelResponseBytes)
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		msg := extractAirtelErrorMessage(raw)
		if msg != "" {
			return raw, resp.StatusCode, fmt.Errorf("airtel: unexpected status code %d: %s", resp.StatusCode, msg)
		}
		return raw, resp.StatusCode, fmt.Errorf("airtel: unexpected status code %d", resp.StatusCode)
	}

	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return raw, resp.StatusCode, fmt.Errorf("airtel: decode response: %w", err)
		}
	}
	return raw, resp.StatusCode, nil
}

func extractAirtelErrorMessage(raw []byte) string {
	var env struct {
		Status StatusEnvelope `json:"status"`
		Error  struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &env); err == nil {
		msg := firstNonEmpty(strings.TrimSpace(env.Status.Message), strings.TrimSpace(env.Error.Message))
		code := firstNonEmpty(
			strings.TrimSpace(env.Status.ResponseCode),
			strings.TrimSpace(env.Status.ResultCode),
			strings.TrimSpace(env.Status.Code),
			strings.TrimSpace(env.Error.Code),
		)
		switch {
		case code != "" && msg != "":
			return code + ": " + msg
		case msg != "":
			return msg
		case code != "":
			return code
		}
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return ""
	}
	if len(trimmed) > 300 {
		return trimmed[:300]
	}
	return trimmed
}
