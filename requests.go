package paykit

// ChargeRequest encapsulates parameters required to initiate a customer payment collection
// (e.g., SIM Toolkit STK Push, USSD prompt, or hosted order checkout).
//
// Amount and Phone are required for mobile money collections. Callers should format
// Kenyan phone numbers using [FormatKenyanPhone] before populating the Phone field.
// IdempotencyKey is forwarded to providers supporting deduplication, though callers should still reconcile ambiguous outcomes or enforce application-level deduplication before retrying.
type ChargeRequest struct {
	// Amount is the transaction amount in minor units with currency (e.g., paykit.NewKES(100.50)).
	Amount Money `json:"amount"`

	// Phone is the customer's phone number in E.164 format (e.g., "254712345678").
	// Format with [FormatKenyanPhone] for Kenyan numbers.
	Phone string `json:"phone,omitempty"`

	// Description is a human-readable memo or statement descriptor for the charge.
	Description string `json:"description,omitempty"`

	// Reference is the merchant's internal order, invoice, or account reference identifier.
	Reference string `json:"reference,omitempty"`

	// IdempotencyKey is sent to providers that support request deduplication across retries.
	// Deduplication is provider-dependent and not guaranteed by the key alone; callers should
	// reconcile ambiguous outcomes or enforce application-level deduplication before retrying.
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// CallbackURL is the webhook endpoint where the provider posts asynchronous payment results.
	CallbackURL string `json:"callback_url,omitempty"`

	// Metadata contains optional provider-specific or custom merchant key-value parameters.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// DisbursementRequest encapsulates parameters required to disburse funds to a recipient
// (e.g., B2C mobile money payout, salary distribution, or vendor payment).
//
// Amount and Phone are required. IdempotencyKey is forwarded to providers supporting
// deduplication, though callers should still reconcile ambiguous outcomes or enforce
// application-level deduplication before retrying payouts.
type DisbursementRequest struct {
	// Amount is the disbursement sum in minor currency units with currency.
	Amount Money `json:"amount"`

	// Phone is the recipient MSISDN formatted in E.164 (e.g., "2547XXXXXXXX").
	Phone string `json:"phone,omitempty"`

	// RecipientName is the optional registered full name of the receiving party.
	RecipientName string `json:"recipient_name,omitempty"`

	// Description is a brief note describing the reason for disbursement.
	Description string `json:"description,omitempty"`

	// Reference is the merchant's internal tracking identifier for the disbursement.
	Reference string `json:"reference,omitempty"`

	// IdempotencyKey is sent to providers that support disbursement deduplication across retries.
	// Deduplication is provider-dependent and not guaranteed by the key alone; callers should
	// reconcile ambiguous outcomes or enforce application-level deduplication before retrying.
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// CallbackURL receives provider delivery notifications for the payout.
	CallbackURL string `json:"callback_url,omitempty"`

	// Metadata holds arbitrary merchant metadata.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// StatusRequest provides parameters needed to query the current state of a transaction.
//
// At least one of TransactionID (the provider's identifier) or Reference (the merchant's
// tracking reference) should be supplied, depending on provider capabilities.
type StatusRequest struct {
	// TransactionID is the provider's unique transaction reference.
	TransactionID string `json:"transaction_id,omitempty"`

	// Reference is the merchant-supplied reference passed during charge or disbursement.
	Reference string `json:"reference,omitempty"`

	// IdempotencyKey is an optional deduplication key.
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// Metadata holds extra query parameters.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// RefundRequest encapsulates data needed to reverse a settled transaction.
type RefundRequest struct {
	// TransactionID is the provider's original transaction identifier to refund.
	TransactionID string `json:"transaction_id"`

	// Amount is the refund amount. Zero or omitted means full refund where supported.
	Amount Money `json:"amount,omitempty"`

	// Reason details why the refund is being initiated.
	Reason string `json:"reason,omitempty"`

	// IdempotencyKey is sent to providers that support refund deduplication across retries.
	// Deduplication is provider-dependent and not guaranteed by the key alone; callers should
	// reconcile ambiguous outcomes or enforce application-level deduplication before retrying.
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// Metadata holds optional provider parameters.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// BalanceRequest encapsulates parameters for querying account balances.
type BalanceRequest struct {
	// Currency optionally limits the balance check to a specific currency ledger (e.g., "KES").
	Currency string `json:"currency,omitempty"`

	// IdempotencyKey is an optional deduplication key sent to providers that support it.
	IdempotencyKey string `json:"idempotency_key,omitempty"`

	// Metadata holds provider-specific parameters.
	Metadata map[string]string `json:"metadata,omitempty"`
}

// Deprecated: PurchaseRequest is deprecated. Use ChargeRequest instead.
type PurchaseRequest struct {
	Amount         Money
	Phone          string
	Description    string
	IdempotencyKey string
	CallbackURL    string
	Metadata       map[string]string
}

// Deprecated: AuthorizeRequest is deprecated. African mobile money rails do not support two-phase authorizations.
type AuthorizeRequest struct {
	Amount         Money
	Phone          string
	Description    string
	IdempotencyKey string
	CallbackURL    string
	Metadata       map[string]string
}

// Deprecated: CaptureRequest is deprecated. African mobile money rails do not support two-phase authorizations.
type CaptureRequest struct {
	TransactionID  string
	Amount         Money
	IdempotencyKey string
}

// Deprecated: VoidRequest is deprecated. African mobile money rails do not support authorization voids.
type VoidRequest struct {
	TransactionID  string
	IdempotencyKey string
}
