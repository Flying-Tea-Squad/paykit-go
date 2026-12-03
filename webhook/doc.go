// Package webhook provides an HTTP handler for receiving, verifying, routing,
// and acknowledging payment provider webhooks and Instant Payment Notification
// (IPN) callbacks.
//
// # Request Flow
//
// [Receiver] implements [net/http.Handler] so it can be mounted on
// [net/http.ServeMux] or routers such as Chi, Gin, and Echo. For each incoming
// request, [Receiver] runs the following pipeline:
//
//  1. Resolves the provider key from the request path (configurable with
//     [WithPathPrefix] or [WithRouteMatcher]).
//  2. Reads and buffers the body up to [WithMaxBodyBytes] (default
//     [DefaultMaxBodyBytes], 1 MiB), returning HTTP 413 if exceeded.
//  3. Delegates signature/authenticity verification and payload parsing to the
//     matching [paykit.WebhookHandler].
//  4. Invokes the application's [EventHandler] with the normalized [paykit.Event].
//     If [EventHandler] returns a non-nil error, [Receiver] responds with
//     HTTP 500 Internal Server Error so the provider retries delivery.
//  5. Writes the provider-required HTTP response via [Acknowledger] (defaulting
//     to built-in formats for M-Pesa, Airtel, and Pesapal, or customizable with
//     [WithAcknowledger]).
//
// # Verification Helpers
//
// Provider handlers and custom endpoints can verify callback authenticity using
// the package's timing-safe Hash-based Message Authentication Code (HMAC)
// helpers ([VerifyHMAC], [VerifyHMACSHA256], [VerifyHMACSHA512]), RSA public
// key verification ([VerifyRSAPublicKey]), and Classless Inter-Domain Routing
// (CIDR) allowlist checks ([VerifySafaricomIP], [IPVerifierConfig]).
//
// # Concurrency
//
// [Receiver] and [IPVerifierConfig] are safe for concurrent use by multiple
// goroutines.
package webhook
