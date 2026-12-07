package mpesa

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
)

var eatLocation = time.FixedZone("EAT", 3*60*60)

type c2bCallbackPayload struct {
	TransactionType   string          `json:"TransactionType"`
	TransID           string          `json:"TransID"`
	TransTime         string          `json:"TransTime"`
	TransAmount       json.RawMessage `json:"TransAmount"`
	BusinessShortCode string          `json:"BusinessShortCode"`
	BillRefNumber     string          `json:"BillRefNumber"`
	InvoiceNumber     string          `json:"InvoiceNumber"`
	OrgAccountBalance string          `json:"OrgAccountBalance"`
	ThirdPartyTransID string          `json:"ThirdPartyTransID"`
	MSISDN            string          `json:"MSISDN"`
	FirstName         string          `json:"FirstName"`
	MiddleName        string          `json:"MiddleName"`
	LastName          string          `json:"LastName"`
}

type resultCallbackEnvelope struct {
	Result *resultCallbackPayload `json:"Result"`
}

type resultCallbackPayload struct {
	ResultType               int                      `json:"ResultType"`
	ResultCode               json.RawMessage          `json:"ResultCode"`
	ResultDesc               string                   `json:"ResultDesc"`
	OriginatorConversationID string                   `json:"OriginatorConversationID"`
	ConversationID           string                   `json:"ConversationID"`
	TransactionID            string                   `json:"TransactionID"`
	ResultParameters         *resultParametersPayload `json:"ResultParameters"`
}

type resultParametersPayload struct {
	ResultParameter []resultParameterItem `json:"ResultParameter"`
}

type resultParameterItem struct {
	Key   string          `json:"Key"`
	Value json.RawMessage `json:"Value"`
}

// ParseC2BCallback parses a Daraja C2B confirmation or validation JSON payload
// into a normalized *paykit.Event.
func ParseC2BCallback(data []byte) (*paykit.Event, error) {
	var payload c2bCallbackPayload
	if err := decodeSingleJSON(data, &payload, "parse C2B callback"); err != nil {
		return nil, err
	}

	transID := strings.TrimSpace(payload.TransID)
	if transID == "" {
		return nil, errors.New("mpesa: parse C2B callback: missing TransID")
	}

	amountCents, err := parseDecimalAmountCents(payload.TransAmount, "TransAmount")
	if err != nil {
		return nil, fmt.Errorf("mpesa: parse C2B callback: %w", err)
	}

	ts, err := parseEATTimestamp(payload.TransTime, "20060102150405")
	if err != nil {
		return nil, fmt.Errorf("mpesa: parse C2B callback: invalid TransTime: %w", err)
	}

	metadata := make(map[string]any)
	setNonEmptyString(metadata, "transactionType", payload.TransactionType)
	setNonEmptyString(metadata, "businessShortCode", payload.BusinessShortCode)
	setNonEmptyString(metadata, "invoiceNumber", payload.InvoiceNumber)
	setNonEmptyString(metadata, "orgAccountBalance", payload.OrgAccountBalance)
	setNonEmptyString(metadata, "thirdPartyTransID", payload.ThirdPartyTransID)
	setNonEmptyString(metadata, "firstName", payload.FirstName)
	setNonEmptyString(metadata, "middleName", payload.MiddleName)
	setNonEmptyString(metadata, "lastName", payload.LastName)
	if len(metadata) == 0 {
		metadata = nil
	}

	return &paykit.Event{
		Provider:      "mpesa",
		Type:          paykit.EventC2BReceived,
		TransactionID: transID,
		Reference:     strings.TrimSpace(payload.BillRefNumber),
		Amount:        paykit.NewMoney(amountCents, "KES"),
		Phone:         normalizeWebhookPhone(payload.MSISDN),
		Timestamp:     ts,
		Status:        paykit.StatusSuccess,
		Raw:           json.RawMessage(bytes.Clone(data)),
		Metadata:      metadata,
	}, nil
}

// ParseResultCallback parses a Daraja asynchronous Result callback payload
// (such as B2C, Reversal, Account Balance, or Transaction Status) into a
// normalized *paykit.Event.
func ParseResultCallback(data []byte) (*paykit.Event, error) {
	var envelope resultCallbackEnvelope
	if err := decodeSingleJSON(data, &envelope, "parse Result callback"); err != nil {
		return nil, err
	}

	if envelope.Result == nil {
		return nil, errors.New("mpesa: parse Result callback: missing Result")
	}
	res := envelope.Result

	resultCode, err := parseFlexibleInt(res.ResultCode, "ResultCode")
	if err != nil {
		return nil, fmt.Errorf("mpesa: parse Result callback: %w", err)
	}

	eventType := paykit.EventDisbursementCompleted
	status := paykit.StatusSuccess
	var errorCode string
	if resultCode != 0 {
		eventType = paykit.EventDisbursementFailed
		status = paykit.StatusFailed
		errorCode = paykit.MapGatewayErrorCode("mpesa", strconv.Itoa(resultCode))
	}

	metadata := map[string]any{
		"resultType": res.ResultType,
		"resultCode": resultCode,
	}
	setNonEmptyString(metadata, "resultDesc", res.ResultDesc)
	setNonEmptyString(metadata, "originatorConversationID", res.OriginatorConversationID)
	setNonEmptyString(metadata, "conversationID", res.ConversationID)

	var amount paykit.Money
	var phone string
	var ts time.Time

	if res.ResultParameters != nil {
		for _, item := range res.ResultParameters.ResultParameter {
			key := strings.TrimSpace(item.Key)
			if key == "" {
				continue
			}

			switch key {
			case "TransactionAmount":
				cents, err := parseDecimalAmountCents(item.Value, "TransactionAmount")
				if err != nil {
					return nil, fmt.Errorf("mpesa: parse Result callback: %w", err)
				}
				amount = paykit.NewMoney(cents, "KES")
			case "ReceiverPartyPublicName":
				valStr, err := parseFlexibleString(item.Value)
				if err == nil && valStr != "" {
					metadata["receiverPartyPublicName"] = valStr
					if extracted := extractPhoneFromReceiverParty(valStr); extracted != "" {
						phone = extracted
					}
				}
			case "TransactionCompletedDateTime":
				valStr, err := parseFlexibleString(item.Value)
				if err != nil {
					return nil, fmt.Errorf("mpesa: parse Result callback: invalid TransactionCompletedDateTime: %w", err)
				}
				if valStr != "" {
					metadata["transactionCompletedDateTime"] = valStr
					parsed, err := parseEATTimestamp(valStr, "02.01.2006 15:04:05", "20060102150405", "2006-01-02 15:04:05")
					if err != nil {
						return nil, fmt.Errorf("mpesa: parse Result callback: invalid TransactionCompletedDateTime: %w", err)
					}
					ts = parsed
				}
			case "B2CUtilityAccountAvailableFunds":
				valStr, err := parseFlexibleString(item.Value)
				if err == nil && valStr != "" {
					metadata["b2cUtilityAccountAvailableFunds"] = valStr
				}
			default:
				if trimmed := bytes.TrimSpace(item.Value); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
					var v any
					if err := json.Unmarshal(trimmed, &v); err == nil {
						metadata[key] = v
					}
				}
			}
		}
	}

	reference := strings.TrimSpace(res.OriginatorConversationID)
	if reference == "" {
		reference = strings.TrimSpace(res.ConversationID)
	}

	return &paykit.Event{
		Provider:      "mpesa",
		Type:          eventType,
		TransactionID: strings.TrimSpace(res.TransactionID),
		Reference:     reference,
		Amount:        amount,
		Phone:         phone,
		Timestamp:     ts,
		Status:        status,
		ErrorCode:     errorCode,
		Raw:           json.RawMessage(bytes.Clone(data)),
		Metadata:      metadata,
	}, nil
}

// ParseAndVerify validates an incoming M-Pesa webhook HTTP request (including
// optional Safaricom IP whitelist verification when Config.VerifyOriginIP is
// enabled) and decodes STK Push, C2B, or B2C/Async Result callbacks into a
// normalized *paykit.Event.
func (g *Gateway) ParseAndVerify(r *http.Request) (*paykit.Event, error) {
	if g == nil {
		return nil, errors.New("mpesa: gateway cannot be nil")
	}
	if r == nil {
		return nil, errors.New("mpesa: request cannot be nil")
	}

	if g.cfg.VerifyOriginIP {
		if err := g.verifyOriginIP(r.RemoteAddr); err != nil {
			return nil, err
		}
	}

	if r.Body == nil {
		return nil, errors.New("mpesa: webhook request body cannot be nil")
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, fmt.Errorf("mpesa: failed to read webhook body: %w", err)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("mpesa: empty webhook body")
	}

	var probe struct {
		Body *struct {
			STKCallback json.RawMessage `json:"stkCallback"`
		} `json:"Body"`
		Result      json.RawMessage `json:"Result"`
		TransID     json.RawMessage `json:"TransID"`
		TransAmount json.RawMessage `json:"TransAmount"`
	}
	if err := decodeSingleJSON(body, &probe, "parse webhook payload"); err != nil {
		return nil, err
	}

	var event *paykit.Event
	switch {
	case probe.Body != nil && hasNonNullJSON(probe.Body.STKCallback):
		stk, err := ParseSTKPushCallback(body)
		if err != nil {
			return nil, err
		}
		event = stkCallbackToEvent(stk, body)
	case hasNonNullJSON(probe.Result):
		event, err = ParseResultCallback(body)
		if err != nil {
			return nil, err
		}
	case hasNonNullJSON(probe.TransID) || hasNonNullJSON(probe.TransAmount):
		event, err = ParseC2BCallback(body)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("mpesa: unrecognized webhook payload structure")
	}

	event.Provider = "mpesa"
	event.Raw = json.RawMessage(bytes.Clone(body))
	return event, nil
}

func (g *Gateway) verifyOriginIP(remoteAddr string) error {
	if g.ipVerifier != nil {
		if !g.ipVerifier.Verify(remoteAddr) {
			return fmt.Errorf("mpesa: unauthorized webhook source IP %q", remoteAddr)
		}
		return nil
	}

	if len(g.cfg.AllowedCIDRs) > 0 {
		verifier, _, err := buildIPVerifier(g.cfg.AllowedCIDRs)
		if err != nil {
			return err
		}
		if !verifier.Verify(remoteAddr) {
			return fmt.Errorf("mpesa: unauthorized webhook source IP %q", remoteAddr)
		}
		return nil
	}

	if !webhook.VerifySafaricomIP(remoteAddr) {
		return fmt.Errorf("mpesa: unauthorized webhook source IP %q", remoteAddr)
	}
	return nil
}

func stkCallbackToEvent(stk *STKPushCallbackResult, raw []byte) *paykit.Event {
	eventType := paykit.EventChargeCompleted
	status := paykit.StatusSuccess
	var errorCode string

	if stk.ResultCode != 0 {
		eventType = paykit.EventChargeFailed
		codeStr := strconv.Itoa(stk.ResultCode)
		switch codeStr {
		case "1032":
			status = paykit.StatusCancelled
		case "1037", "1025", "1019":
			status = paykit.StatusTimeout
		default:
			status = paykit.StatusFailed
		}
		errorCode = paykit.MapGatewayErrorCode("mpesa", codeStr)
	}

	var amount paykit.Money
	if stk.Amount > 0 {
		amount = paykit.NewMoney(int64(stk.Amount)*100, "KES")
	}

	var ts time.Time
	if rawDate, ok := stk.ReferenceData["TransactionDate"]; ok {
		if dateStr, err := parseFlexibleString(rawDate); err == nil && dateStr != "" {
			if parsed, err := parseEATTimestamp(dateStr, "20060102150405"); err == nil {
				ts = parsed
			}
		}
	}

	metadata := map[string]any{
		"merchantRequestID": stk.MerchantRequestID,
		"checkoutRequestID": stk.CheckoutRequestID,
		"resultCode":        stk.ResultCode,
		"resultDesc":        stk.ResultDesc,
	}

	return &paykit.Event{
		Provider:      "mpesa",
		Type:          eventType,
		TransactionID: stk.TransactionID,
		Reference:     stk.CheckoutRequestID,
		Amount:        amount,
		Phone:         normalizeWebhookPhone(stk.Msisdn),
		Timestamp:     ts,
		Status:        status,
		ErrorCode:     errorCode,
		Raw:           json.RawMessage(bytes.Clone(raw)),
		Metadata:      metadata,
	}
}

func decodeSingleJSON(data []byte, dst any, op string) error {
	if len(bytes.TrimSpace(data)) == 0 {
		return fmt.Errorf("mpesa: %s: empty payload", op)
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("mpesa: %s: invalid JSON: %w", op, err)
	}

	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("mpesa: %s: payload contains multiple JSON values", op)
		}
		return fmt.Errorf("mpesa: %s: invalid trailing JSON: %w", op, err)
	}

	return nil
}

func hasNonNullJSON(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func parseFlexibleString(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}

	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		return strings.TrimSpace(s), nil
	}

	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err == nil {
		var trailing any
		if errors.Is(dec.Decode(&trailing), io.EOF) {
			return num.String(), nil
		}
	}

	return "", errors.New("expected string or number")
}

func parseFlexibleInt(raw json.RawMessage, fieldName string) (int, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, fmt.Errorf("missing %s", fieldName)
	}

	var n int
	if err := json.Unmarshal(trimmed, &n); err == nil {
		return n, nil
	}

	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		parsed, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return 0, fmt.Errorf("invalid %s %q", fieldName, s)
		}
		return parsed, nil
	}

	return 0, fmt.Errorf("invalid %s", fieldName)
}

func parseDecimalAmountCents(raw json.RawMessage, fieldName string) (int64, error) {
	s, err := parseFlexibleString(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid %s: %w", fieldName, err)
	}
	if s == "" {
		return 0, fmt.Errorf("missing %s", fieldName)
	}
	if strings.HasPrefix(s, "-") || strings.ContainsAny(s, "eE+") {
		return 0, fmt.Errorf("invalid %s %q", fieldName, s)
	}

	intPart, decPart, hasDec := strings.Cut(s, ".")
	if intPart == "" {
		intPart = "0"
	}
	whole, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil || whole < 0 {
		return 0, fmt.Errorf("invalid %s %q", fieldName, s)
	}

	var cents int64
	if hasDec {
		if len(decPart) == 0 || len(decPart) > 2 {
			return 0, fmt.Errorf("invalid %s %q", fieldName, s)
		}
		for i := 0; i < len(decPart); i++ {
			if decPart[i] < '0' || decPart[i] > '9' {
				return 0, fmt.Errorf("invalid %s %q", fieldName, s)
			}
		}
		if len(decPart) == 1 {
			decPart += "0"
		}
		cents, err = strconv.ParseInt(decPart, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("invalid %s %q", fieldName, s)
		}
	}

	if whole > (math.MaxInt64-cents)/100 {
		return 0, fmt.Errorf("invalid %s %q: amount overflows int64", fieldName, s)
	}

	return whole*100 + cents, nil
}

func parseEATTimestamp(raw string, layouts ...string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, nil
	}

	for _, layout := range layouts {
		if ts, err := time.ParseInLocation(layout, trimmed, eatLocation); err == nil {
			return ts, nil
		}
	}

	if ts, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return ts, nil
	}

	return time.Time{}, fmt.Errorf("unrecognized timestamp %q", trimmed)
}

func normalizeWebhookPhone(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if formatted, err := paykit.FormatKenyanPhone(trimmed); err == nil {
		return formatted
	}
	return trimmed
}

func extractPhoneFromReceiverParty(val string) string {
	part, _, _ := strings.Cut(val, "-")
	part = strings.TrimSpace(part)
	if formatted, err := paykit.FormatKenyanPhone(part); err == nil {
		return formatted
	}
	return ""
}

func setNonEmptyString(m map[string]any, key, val string) {
	if trimmed := strings.TrimSpace(val); trimmed != "" {
		m[key] = trimmed
	}
}
