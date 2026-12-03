// Package mpesa is the Safaricom M-Pesa (Daraja 2.0) provider for PayKit-Go.
//
// It lets an application collect payments from Kenyan customers with STK Push,
// query the state of a push, reverse a transaction, and pay out to a customer
// phone (B2C), all through the shared [github.com/Flying-Tea-Squad/paykit-go]
// types.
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
// Gateway implements [github.com/Flying-Tea-Squad/paykit-go.Gateway] and
// [github.com/Flying-Tea-Squad/paykit-go.Disburser]:
//
//   - [Gateway.Charge] starts an STK Push. The customer gets a prompt on their
//     phone and enters their M-Pesa PIN. A successful call returns the status
//     pending_action, not a completed payment.
//   - [Gateway.QueryStatus] asks Daraja for the outcome of a push, using the
//     CheckoutRequestID that Charge returned.
//   - [Gateway.Refund] requests a reversal of a completed transaction.
//   - [Gateway.Disburse] sends money from the business account to a customer
//     phone (B2C). Daraja processes it asynchronously.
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
// STK Push results also arrive later as an HTTP POST to the callback URL, which
// comes from the request or from Config.CallbackURL. Pass the request body to
// [ParseSTKPushCallback]. A non-zero ResultCode, such as a cancelled prompt, is
// a valid parsed result and not an error.
//
// # B2C and reversals
//
// B2C and reversals need initiator credentials. Give Config a ready
// SecurityCredential, or give it both InitiatorPassword and CertificatePEM and
// [New] generates the credential for you. Providing only one of the two is an
// error. STK Push does not need these fields.
package mpesa
