package airtel

// StatusEnvelope represents the top-level status object returned by Airtel Money API responses.
//
// In Collection and Disbursement responses, `code` is the HTTP status string
// ("200", "400", "500"), while the product-specific error/success code
// (DP008... / DP009...) is carried in `response_code` (with legacy
// `result_code` for ESB... common codes).
type StatusEnvelope struct {
	// Code is the Airtel API status code (for example, "200").
	Code string `json:"code"`
	// Message is the human-readable status message from Airtel Money.
	Message string `json:"message"`
	// Success reports whether Airtel Money accepted the request.
	Success bool `json:"success"`
	// ResponseCode is the product-specific error/success code (DP008... / DP009...)
	// carried in status.response_code by Airtel's Collection and Disbursement APIs.
	ResponseCode string `json:"response_code,omitempty"`
	// ResultCode is the legacy product-specific code (ESB... common codes).
	ResultCode string `json:"result_code,omitempty"`
}

// Subscriber represents a subscriber (payer) in a collection request.
type Subscriber struct {
	// Country is the ISO 3166-1 alpha-2 country code (for example, "KE").
	Country string `json:"country"`
	// Currency is the ISO 4217 currency code (for example, "KES").
	Currency string `json:"currency"`
	// MSISDN is the subscriber phone number without a leading "+" or country prefix where required by Airtel.
	MSISDN string `json:"msisdn"`
}

// CollectionTransaction represents the transaction details in a collection request.
type CollectionTransaction struct {
	// Amount is the transaction amount formatted as a string in major currency units.
	Amount string `json:"amount"`
	// Country is the ISO 3166-1 alpha-2 country code.
	Country string `json:"country"`
	// Currency is the ISO 4217 currency code.
	Currency string `json:"currency"`
	// ID is the merchant-supplied transaction identifier.
	ID string `json:"id"`
	// Type specifies the collection transaction type.
	Type string `json:"type"`
}

// CollectionRequest represents a payment collection request (USSD push)
// sent to POST /merchant/v1/payments/.
//
// The subscriber and transaction objects mirror the Airtel Money Open API structure.
// Amount is sent as a string in major units per the API specification.
type CollectionRequest struct {
	// Reference is the merchant reference shown on the transaction.
	Reference string `json:"reference"`
	// Subscriber identifies the paying customer.
	Subscriber Subscriber `json:"subscriber"`
	// Transaction specifies the amount, currency, and identifier for the collection.
	Transaction CollectionTransaction `json:"transaction"`
}

// CollectionResponseData represents the data portion of a collection response.
type CollectionResponseData struct {
	// Transaction holds the collection transaction details returned by Airtel Money.
	Transaction CollectionResponseTransaction `json:"transaction"`
}

// CollectionResponseTransaction represents the transaction in a collection response.
type CollectionResponseTransaction struct {
	// ID is the transaction identifier.
	ID string `json:"id"`
	// Status is the Airtel transaction status code (for example, "TS", "TIP", "TF", "TA").
	Status string `json:"status"`
	// Message is an optional provider status description.
	Message string `json:"message,omitempty"`
	// StatusCode is an optional Airtel-specific status code.
	StatusCode string `json:"statusCode,omitempty"`
}

// CollectionResponse represents the response from a payment collection request.
type CollectionResponse struct {
	// Status contains the top-level API envelope status.
	Status StatusEnvelope `json:"status"`
	// Data contains the collection transaction result.
	Data CollectionResponseData `json:"data"`
}

// Payee represents a payee (recipient) in a disbursement request.
type Payee struct {
	// Country is the ISO 3166-1 alpha-2 country code.
	Country string `json:"country"`
	// Currency is the ISO 4217 currency code.
	Currency string `json:"currency"`
	// MSISDN is the recipient phone number.
	MSISDN string `json:"msisdn"`
	// FirstName is the optional recipient first name.
	FirstName string `json:"first_name,omitempty"`
	// LastName is the optional recipient last name.
	LastName string `json:"last_name,omitempty"`
}

// DisbursementTransaction represents the transaction details in a disbursement request.
type DisbursementTransaction struct {
	// Amount is the payout amount formatted as a string in major currency units.
	Amount string `json:"amount"`
	// Country is the ISO 3166-1 alpha-2 country code.
	Country string `json:"country"`
	// Currency is the ISO 4217 currency code.
	Currency string `json:"currency"`
	// ID is the merchant-supplied disbursement identifier.
	ID string `json:"id"`
	// Type specifies the disbursement transaction type (for example, "B2C").
	Type string `json:"type"`
}

// DisbursementRequest represents a disbursement/payout request sent to
// POST /standard/v1/disbursements/ (v2 also exists).
//
// The request uses a "payee" object and requires the merchant "pin".
type DisbursementRequest struct {
	// Reference is the merchant reference for the payout.
	Reference string `json:"reference"`
	// PIN is the encrypted merchant PIN required by Airtel Money disbursements.
	PIN string `json:"pin"`
	// Payee identifies the disbursement recipient.
	Payee Payee `json:"payee"`
	// Transaction specifies the amount, currency, and identifier for the payout.
	Transaction DisbursementTransaction `json:"transaction"`
}

// DisbursementResponseData represents the data portion of a disbursement response.
type DisbursementResponseData struct {
	// Transaction holds the disbursement transaction details returned by Airtel Money.
	Transaction DisbursementResponseTransaction `json:"transaction"`
}

// DisbursementResponseTransaction represents the transaction in a disbursement response.
type DisbursementResponseTransaction struct {
	// ID is the merchant transaction identifier.
	ID string `json:"id"`
	// Status is the Airtel transaction status code.
	Status string `json:"status"`
	// StatusCode is an optional Airtel-specific status code.
	StatusCode string `json:"statusCode,omitempty"`
	// Message is an optional provider status description.
	Message string `json:"message,omitempty"`
	// TransactionID is the Airtel-assigned transaction identifier when present.
	TransactionID string `json:"transactionId,omitempty"`
}

// DisbursementResponse represents the response from a disbursement request.
type DisbursementResponse struct {
	// Status contains the top-level API envelope status.
	Status StatusEnvelope `json:"status"`
	// Data contains the disbursement transaction result.
	Data DisbursementResponseData `json:"data"`
}

// TransactionStatusRequest represents a transaction status query request
// for GET /standard/v1/payments/{id}.
//
// The transaction ID is carried as a URL path parameter; this struct has no JSON body.
// It exists to provide a typed request for the gateway implementation.
type TransactionStatusRequest struct {
	// TransactionID is the Airtel or merchant transaction identifier to query.
	TransactionID string
}

// TransactionStatusTransaction represents the transaction in a transaction status response.
type TransactionStatusTransaction struct {
	// AirtelMoneyID is the Airtel Money receipt/transaction reference when available.
	AirtelMoneyID string `json:"airtel_money_id,omitempty"`
	// ID is the queried transaction identifier.
	ID string `json:"id"`
	// Message is an optional provider status description.
	Message string `json:"message,omitempty"`
	// Status is the Airtel transaction status code ("TS", "TIP", "TF", "TA").
	Status string `json:"status"`
	// StatusCode is an optional Airtel-specific status code.
	StatusCode string `json:"statusCode,omitempty"`
}

// TransactionStatusData represents the data portion of a transaction status response.
type TransactionStatusData struct {
	// Transaction holds the queried transaction status details.
	Transaction TransactionStatusTransaction `json:"transaction"`
}

// TransactionStatusResponse represents the response from a transaction status query.
type TransactionStatusResponse struct {
	// Status contains the top-level API envelope status.
	Status StatusEnvelope `json:"status"`
	// Data contains the transaction status details.
	Data TransactionStatusData `json:"data"`
}

// ReconciliationRequest represents a reconciliation query request.
//
// NOTE: Airtel's public Open API has no standalone reconciliation endpoint;
// reconciliation is done via transaction status queries or settlement reports.
// These types are provisional and may be refined or deprecated in later milestones.
type ReconciliationRequest struct {
	// FromDate is the start of the reconciliation window (RFC3339 date).
	FromDate string `json:"fromDate"`
	// ToDate is the end of the reconciliation window (RFC3339 date).
	ToDate string `json:"toDate"`
	// Reference optionally filters to a specific merchant reference.
	Reference string `json:"reference,omitempty"`
	// TransactionID optionally filters to a specific provider transaction ID.
	TransactionID string `json:"transactionId,omitempty"`
}

// ReconciliationTransaction represents a single transaction in a reconciliation response.
type ReconciliationTransaction struct {
	ID         string `json:"id"`
	Reference  string `json:"reference,omitempty"`
	Status     string `json:"status"`
	StatusCode string `json:"statusCode,omitempty"`
	Amount     string `json:"amount,omitempty"`
	Currency   string `json:"currency,omitempty"`
	MSISDN     string `json:"msisdn,omitempty"`
	Timestamp  string `json:"timestamp,omitempty"`
	Type       string `json:"type,omitempty"` // e.g., "Collection", "Disbursement"
}

// ReconciliationSummary provides aggregate totals for the reconciliation period.
// Count fields omit omitempty to preserve zero values (e.g., pendingCount: 0).
type ReconciliationSummary struct {
	TotalCount      int    `json:"totalCount"`
	TotalAmount     string `json:"totalAmount,omitempty"`
	Currency        string `json:"currency,omitempty"`
	SuccessfulCount int    `json:"successfulCount"`
	FailedCount     int    `json:"failedCount"`
	PendingCount    int    `json:"pendingCount"`
}

// ReconciliationResponseData represents the data portion of a reconciliation response.
type ReconciliationResponseData struct {
	Transactions []ReconciliationTransaction `json:"transactions"`
	Summary      *ReconciliationSummary      `json:"summary,omitempty"`
}

// ReconciliationResponse represents the response from a reconciliation query.
//
// NOTE: Airtel's public Open API has no standalone reconciliation endpoint;
// reconciliation is done via transaction status queries or settlement reports.
// These types are provisional and may be refined or deprecated in later milestones.
type ReconciliationResponse struct {
	Status StatusEnvelope             `json:"status"`
	Data   ReconciliationResponseData `json:"data"`
}
