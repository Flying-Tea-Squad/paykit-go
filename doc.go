// Package paykit provides a unified, capability-based Go SDK for integrating
// African payment providers such as M-Pesa, Airtel Money, and Pesapal.
//
// # Capability-Based Architecture
//
// Payment providers vary in what operations they support. Rather than forcing every
// adapter into one large interface, PayKit separates responsibilities into small
// capability interfaces:
//
//   - [Gateway]: Required by every provider adapter. Covers payment collection
//     ([Gateway.Charge]), status queries ([Gateway.QueryStatus]), and reversals
//     ([Gateway.Refund]).
//   - [Disburser]: Optional capability for outbound Business-to-Customer (B2C)
//     payouts ([Disburser.Disburse]).
//   - [WebhookHandler]: Optional capability for verifying and parsing incoming
//     provider callbacks ([WebhookHandler.ParseAndVerify]).
//   - [BalanceChecker]: Optional capability for querying merchant account balances
//     ([BalanceChecker.CheckBalance]).
//
// Application code programs against [Gateway] and checks for optional capabilities
// with standard Go type assertions (for example, d, ok := gw.(paykit.Disburser)).
// Contributors adding a new provider implement [Gateway] plus whichever optional
// capability interfaces the provider supports.
//
// # Payment Lifecycle
//
// Most African mobile money rails (such as M-Pesa SIM Toolkit (STK) Push and
// Airtel Unstructured Supplementary Service Data (USSD) Push) settle
// asynchronously:
//
//   - Calling [Gateway.Charge] sends the prompt to the customer's phone and
//     returns a non-terminal [TransactionStatus] ([StatusPendingAction] or
//     [StatusProcessing]). A nil error and Success == true mean the provider
//     accepted the prompt, not that funds have settled.
//   - Final settlement arrives later through a webhook handled by the
//     [github.com/Flying-Tea-Squad/paykit-go/webhook] package or by polling
//     [Gateway.QueryStatus].
//   - Use [TransactionStatus.IsTerminal] to check whether a transaction has
//     reached a final state ([StatusSuccess], [StatusFailed],
//     [StatusCancelled], or [StatusTimeout]).
//
// # Error Semantics
//
// PayKit separates transport or validation failures from provider rejections:
//
//   - Transport or validation error (err != nil): The request could not be
//     completed (network timeout, context cancellation, non-2xx HTTP status, or
//     invalid local input). The response pointer may be nil.
//   - Provider rejection (err == nil && !resp.Success): The provider received the
//     request and rejected it (for example, insufficient funds or a cancelled
//     prompt). Inspect the response's Message and Status fields, and use
//     [MapGatewayErrorCode] to normalize provider-specific error codes.
//
// # Money and Phone Numbers
//
// [Money] stores amounts as integer minor units (cents) paired with an
// International Organization for Standardization (ISO) 4217 currency code
// (such as "KES" or "USD") to prevent floating-point rounding errors. Arithmetic
// methods ([Money.Add], [Money.Sub], [Money.Cmp]) require matching currencies and
// panic on a mismatch.
//
// Mobile money APIs require standardized Mobile Station International Subscriber
// Directory Number (MSISDN) values. [FormatKenyanPhone] validates and normalizes
// Kenyan mobile numbers (07..., 01..., 254..., +254...) into the 12-digit E.164
// format (such as "254712345678").
//
// # Creating a Gateway
//
// Providers can be constructed directly from their own packages (such as
// [github.com/Flying-Tea-Squad/paykit-go/mpesa.New] or
// [github.com/Flying-Tea-Squad/paykit-go/bogus.New]) or resolved dynamically by
// name through [Register] and [Get].
//
// # Concurrency
//
// All [Gateway], [Disburser], [WebhookHandler], and [BalanceChecker]
// implementations, as well as [Money] values and
// [github.com/Flying-Tea-Squad/paykit-go/webhook.Receiver], are safe for
// concurrent use by multiple goroutines.
package paykit
