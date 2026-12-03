package paykit

import (
	"context"
	"net/http"
)

// Gateway is the primary interface implemented by every payment provider adapter.
//
// On mobile money rails (such as M-Pesa SIM Toolkit (STK) Push and Airtel
// Unstructured Supplementary Service Data (USSD) Push), [Gateway.Charge]
// initiates a prompt to the customer's phone and returns a [ChargeResponse]
// with a non-terminal [TransactionStatus] ([StatusPendingAction] or
// [StatusProcessing]). That means the provider accepted the prompt, not that
// funds have settled. Final settlement arrives asynchronously via webhook or is
// polled with [Gateway.QueryStatus]; check [TransactionStatus.IsTerminal] to
// determine whether a transaction has reached a final state.
//
// Methods on Gateway distinguish transport or validation failures from provider
// rejections. A non-nil error indicates a network, timeout, context, non-2xx
// HTTP, or local validation failure, and the response pointer may be nil. When
// the provider receives the request but rejects the operation (for example,
// insufficient funds or customer cancellation), the method returns a nil error
// and a response with Success == false; inspect the response Message, Status,
// and [MapGatewayErrorCode] for details.
//
// All Gateway implementations must be safe for concurrent use by multiple goroutines.
type Gateway interface {
	// Name returns the canonical lowercase provider identifier (e.g., "mpesa", "airtel", "pesapal", "bogus").
	Name() string

	// Charge initiates a customer payment collection (e.g., STK Push, USSD prompt, or hosted checkout).
	Charge(ctx context.Context, req *ChargeRequest) (*ChargeResponse, error)

	// QueryStatus retrieves the current state of an initiated transaction for reconciliation or polling.
	QueryStatus(ctx context.Context, req *StatusRequest) (*StatusResponse, error)

	// Refund initiates a full or partial reversal of a settled transaction where supported by the provider.
	Refund(ctx context.Context, req *RefundRequest) (*RefundResponse, error)
}

// Disburser is an optional capability for providers that support outbound
// Business-to-Customer (B2C) payouts, vendor payments, or salary disbursements.
// Callers discover support at runtime with a type assertion: d, ok := gw.(paykit.Disburser).
//
// Depending on the provider, Disburse may settle immediately or return
// [StatusProcessing] with final confirmation delivered via webhook. Error
// semantics match [Gateway]: non-nil errors indicate transport or validation
// failures, while nil errors with resp.Success == false indicate provider
// rejections (such as insufficient float balance).
//
// All Disburser implementations must be safe for concurrent use by multiple goroutines.
type Disburser interface {
	// Disburse transfers funds from the business account to a recipient.
	Disburse(ctx context.Context, req *DisbursementRequest) (*DisbursementResponse, error)
}

// WebhookHandler is an optional capability for providers that send incoming
// webhooks or Instant Payment Notifications (IPNs). It is typically wired into
// [github.com/Flying-Tea-Squad/paykit-go/webhook.Receiver] to verify incoming
// HTTP callbacks and normalize payloads into an [Event].
//
// All WebhookHandler implementations must be safe for concurrent use by multiple goroutines.
type WebhookHandler interface {
	// ParseAndVerify validates request authenticity (for example, Hash-based Message
	// Authentication Code (HMAC) signatures, RSA signatures, or IP allowlists) and
	// decodes the payload into a normalized [Event].
	//
	// ParseAndVerify reads and consumes r.Body. Callers that need the raw payload
	// afterward should read [Event.Raw] or buffer r.Body beforehand.
	ParseAndVerify(r *http.Request) (*Event, error)
}

// BalanceChecker is an optional capability for providers that support querying
// the merchant's current ledger and available account balances. Callers discover
// support at runtime with a type assertion: bc, ok := gw.(paykit.BalanceChecker).
//
// All BalanceChecker implementations must be safe for concurrent use by multiple goroutines.
type BalanceChecker interface {
	// CheckBalance retrieves current ledger and available balance information from the provider.
	CheckBalance(ctx context.Context, req *BalanceRequest) (*BalanceResponse, error)
}
