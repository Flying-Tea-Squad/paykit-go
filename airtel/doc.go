// Package airtel is the Airtel Money Open API provider for PayKit-Go.
//
// It provides OAuth2 client-credentials token management, Airtel Money Open API
// wire types, and transaction status inquiries through the shared
// [github.com/Flying-Tea-Squad/paykit-go] capability interfaces.
//
// # Getting started
//
// Build a [Gateway] with [New]. ClientID and ClientSecret are required. The
// Environment field selects the Airtel Money host: [EnvironmentSandbox] by
// default, or [EnvironmentProduction] for live traffic. Country and Currency
// default to "KE" and "KES" and are sent in the X-Country and X-Currency
// headers on API requests. Set BaseURL to override the host, which is useful
// for tests against a local HTTP server. Use [NewWithClient] when you already
// have a configured [Client].
//
// # Capabilities
//
// [Gateway] currently implements transaction status inquiry and provider
// identification:
//
//   - [Gateway.Name] returns the canonical provider identifier ("airtel").
//   - [Gateway.QueryStatus] queries the Airtel Money Transaction Enquiry
//     endpoint (GET /standard/v1/payments/{id}) and maps Airtel status codes
//     ("TS", "TIP", "TF", "TA") to [github.com/Flying-Tea-Squad/paykit-go.TransactionStatus].
//
// Collection ([CollectionRequest]) and disbursement ([DisbursementRequest])
// Open API wire types are also defined in this package.
//
// # Authentication
//
// [TokenManager] handles OAuth2 client-credentials token acquisition
// (POST /auth/oauth2/token), caches tokens in memory, and refreshes them
// automatically 60 seconds before expiry. [New] configures a [TokenManager]
// automatically; use [NewTokenManager] directly when constructing a custom
// [Client] with [NewClient].
package airtel
