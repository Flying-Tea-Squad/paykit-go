// Package mpesa is the Safaricom M-Pesa (Daraja 2.0) provider for PayKit-Go.
//
// It lets an application collect payments from Kenyan customers with STK Push,
// query the state of a push, reverse a transaction, pay out to a customer phone
// (B2C), and query organization account balances, all through the shared
// [github.com/Flying-Tea-Squad/paykit-go] types.
//
// # Getting started
//
// Build a [Gateway] with [New]. ConsumerKey, ConsumerSecret, Passkey and
// BusinessShortCode (or its alias ShortCode) are required. The Environment
// field picks the Daraja host: sandbox by default, or [EnvironmentProduction].
// BaseURL overrides the host, which is useful for tests against a local
// server. Use [NewWithClient] when you already have a configured [Client].
//
// # Capabilities
//
// Gateway implements [github.com/Flying-Tea-Squad/paykit-go.Gateway],
// [github.com/Flying-Tea-Squad/paykit-go.Disburser],
// [github.com/Flying-Tea-Squad/paykit-go.BalanceChecker], and
// [github.com/Flying-Tea-Squad/paykit-go.WebhookHandler]:
//
//   - [Gateway.Charge] starts an STK Push. The customer gets a prompt on their
//     phone and enters their M-Pesa PIN. A successful call returns the status
//     pending_action, not a completed payment.
//   - [Gateway.QueryStatus] asks Daraja for the outcome of a push, using the
//     CheckoutRequestID that Charge returned.
//   - [Gateway.Refund] requests a reversal of a completed transaction.
//   - [Gateway.Disburse] sends money from the business account to a customer
//     phone (B2C). Daraja processes it asynchronously.
//   - [Gateway.CheckBalance] submits an organization account balance inquiry.
//     Daraja acknowledges the request synchronously and delivers ledger
//     balances asynchronously to ResultURL.
//   - [Gateway.ParseAndVerify] verifies and normalizes incoming STK Push, C2B,
//     and B2C/async Result webhook requests into a shared [paykit.Event].
//
// # Amounts and phone numbers
//
// M-Pesa only handles whole Kenyan Shillings. Amounts are given in minor units
// (cents) and the currency must be KES, so 10000 means 100 KES. Amounts that
// are not a whole number of shillings are rejected, not rounded. Phone numbers
// are checked and normalized to the 12-digit 254XXXXXXXXX form.
//
// # Callbacks
//
// Daraja delivers asynchronous results and payment notifications via HTTP POST
// webhooks. Use [Gateway.ParseAndVerify] (or [github.com/Flying-Tea-Squad/paykit-go/webhook.NewReceiver])
// to dispatch and normalize incoming requests, or call the standalone parsers
// directly:
//
//   - [ParseSTKPushCallback] parses STK Push callback payloads. A non-zero
//     ResultCode, such as a cancelled prompt, is a valid parsed result and not
//     an error.
//   - [ParseC2BCallback] parses Daraja C2B confirmation and validation payloads.
//   - [ParseResultCallback] parses asynchronous B2C, Reversal, Account Balance,
//     and Transaction Status Result payloads.
//
// Set Config.VerifyOriginIP to true to enforce source IP allowlisting in
// [Gateway.ParseAndVerify]. By default, Safaricom's Daraja IP ranges are used;
// set Config.AllowedCIDRs to override them with custom CIDR blocks.
//
// # B2C and reversals
//
// B2C and reversals need initiator credentials. Give Config a ready
// SecurityCredential, or give it both InitiatorPassword and CertificatePEM and
// [New] generates the credential for you. Providing only one of the two is an
// error. STK Push does not need these fields.
package mpesa
