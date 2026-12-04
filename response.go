package paykit

import (
	"encoding/json"
)

// ChargeResponse holds the result of a [Gateway.Charge] call.
//
// On asynchronous rails, Success == true with [StatusPendingAction] or
// [StatusProcessing] means the prompt was accepted, not that funds settled; final
// settlement arrives via webhook. If the provider rejected the initiation,
// Success is false and Message describes the reason.
type ChargeResponse struct {
	// Success indicates whether the charge request was accepted by the provider.
	Success bool `json:"success"`

	// Message contains human-readable status information or provider error descriptions.
	Message string `json:"message,omitempty"`

	// TransactionID is the provider's unique transaction identifier.
	TransactionID string `json:"transaction_id,omitempty"`

	// CheckoutRequestID is the provider-specific checkout reference (e.g., M-Pesa CheckoutRequestID).
	CheckoutRequestID string `json:"checkout_request_id,omitempty"`

	// Status indicates the current normalized transaction status.
	// For newly initiated mobile push payments, this is typically [StatusPendingAction] or [StatusProcessing].
	Status TransactionStatus `json:"status,omitempty"`

	// ErrorCode holds the standardized PayKit error code when the charge request
	// fails or is rejected (e.g. [ErrInsufficientFunds], [ErrProcessingError]).
	// Empty when Success is true.
	ErrorCode string `json:"error_code,omitempty"`

	// Raw holds the original raw provider payload for auditing and troubleshooting.
	Raw json.RawMessage `json:"raw,omitempty"`

	// Metadata holds extra provider-specific properties (e.g. checkout request ID, redirect URLs).
	Metadata map[string]any `json:"metadata,omitempty"`
}

// DisbursementResponse represents the result of a disbursement initiation.
//
// Success indicates that the provider accepted the payout instruction. Final settlement
// may occur asynchronously, reflected in Status and confirmed by provider callbacks.
type DisbursementResponse struct {
	// Success indicates whether the payout was accepted or processed successfully.
	Success bool `json:"success"`

	// Message contains human-readable status information.
	Message string `json:"message,omitempty"`

	// TransactionID is the provider's payout transaction reference.
	TransactionID string `json:"transaction_id,omitempty"`

	// Status indicates the current transaction status.
	Status TransactionStatus `json:"status,omitempty"`

	// ErrorCode holds the standardized PayKit error code when the disbursement
	// request fails or is rejected. Empty when Success is true.
	ErrorCode string `json:"error_code,omitempty"`

	// Raw contains the unparsed provider response.
	Raw json.RawMessage `json:"raw,omitempty"`

	// Metadata holds provider-specific payout attributes.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// StatusResponse represents the result of a transaction status query.
type StatusResponse struct {
	// Success indicates whether the status query itself completed successfully.
	Success bool `json:"success"`

	// Message is a descriptive status message from the provider.
	Message string `json:"message,omitempty"`

	// TransactionID is the provider's transaction identifier.
	TransactionID string `json:"transaction_id,omitempty"`

	// Status is the normalized transaction state. Use [TransactionStatus.IsTerminal]
	// to determine if the transaction has reached a final state.
	Status TransactionStatus `json:"status,omitempty"`

	// ErrorCode holds the standardized PayKit error code when the queried
	// transaction is in a failed, cancelled, or timed-out state, or when the
	// status query itself fails. Empty on success and non-terminal pending states.
	ErrorCode string `json:"error_code,omitempty"`

	// Amount is the actual settled amount (may differ from requested).
	Amount Money `json:"amount,omitempty"`

	// Raw contains the complete unparsed provider response.
	Raw json.RawMessage `json:"raw,omitempty"`

	// Metadata holds auxiliary status details.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// RefundResponse represents the result of a refund or reversal initiation.
type RefundResponse struct {
	// Success indicates whether the refund/reversal was initiated successfully.
	Success bool `json:"success"`

	// Message provides human-readable feedback.
	Message string `json:"message,omitempty"`

	// RefundID is the provider's distinct refund or reversal identifier.
	RefundID string `json:"refund_id,omitempty"`

	// TransactionID is the original transaction reference being refunded.
	TransactionID string `json:"transaction_id,omitempty"`

	// Status reflects the refund status.
	Status TransactionStatus `json:"status,omitempty"`

	// ErrorCode holds the standardized PayKit error code when the refund or
	// reversal request fails or is rejected. Empty when Success is true.
	ErrorCode string `json:"error_code,omitempty"`

	// Raw contains the provider's raw refund payload.
	Raw json.RawMessage `json:"raw,omitempty"`

	// Metadata holds auxiliary refund attributes.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// BalanceResponse contains account ledger and available balance information.
type BalanceResponse struct {
	// Success indicates whether balance retrieval succeeded.
	Success bool `json:"success"`

	// Message provides human-readable feedback.
	Message string `json:"message,omitempty"`

	// LedgerBalance represents the total ledger balance.
	LedgerBalance Money `json:"ledger_balance"`

	// AvailableBalance represents the immediately usable funds.
	AvailableBalance Money `json:"available_balance,omitempty"`

	// Raw contains the provider's raw balance payload.
	Raw json.RawMessage `json:"raw,omitempty"`

	// Metadata holds auxiliary balance properties.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Response represents the legacy standardized response.
// Deprecated: Prefer operation-specific responses such as [ChargeResponse] or [DisbursementResponse].
type Response struct {
	Success       bool            `json:"success"`
	Message       string          `json:"message,omitempty"`
	TransactionID string          `json:"transaction_id,omitempty"`
	Authorization string          `json:"authorization,omitempty"`
	Raw           json.RawMessage `json:"raw,omitempty"`
	ErrorCode     string          `json:"error_code,omitempty"`
	Metadata      map[string]any  `json:"metadata,omitempty"`
}
