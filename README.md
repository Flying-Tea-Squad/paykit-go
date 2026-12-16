# paykit-go

[![Go Reference](https://pkg.go.dev/badge/github.com/Flying-Tea-Squad/paykit-go.svg)](https://pkg.go.dev/github.com/Flying-Tea-Squad/paykit-go)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Flying-Tea-Squad/paykit-go)](go.mod)
[![CI](https://github.com/Flying-Tea-Squad/paykit-go/actions/workflows/ci.yml/badge.svg)](https://github.com/Flying-Tea-Squad/paykit-go/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**paykit-go** is a capability-based Go SDK for integrating Kenyan and African payment rails—including Safaricom M-Pesa (Daraja 2.0), Airtel Money, and Pesapal—behind a unified, idiomatic Go API for mobile money collections (STK Push / USSD Push), B2C disbursements, transaction status queries, reversals, and asynchronous webhooks.

> **Status**: `paykit-go` is under active pre-1.0 (`v0.x`) development. Minor releases may refine public APIs prior to `v1.0.0`.

---

## Table of Contents

- [Overview](#overview)
- [Features](#features)
- [Installation](#installation)
- [Quickstart](#quickstart)
  - [Local Testing with bogus](#local-testing-with-bogus)
  - [M-Pesa STK Push Collection](#m-pesa-stk-push-collection)
  - [Receiving Webhooks](#receiving-webhooks)
- [Architecture and Packages](#architecture-and-packages)
- [Development and Contributing](#development-and-contributing)
- [License](#license)
- [Contributors](#contributors)

---

## Overview

African mobile money and payment aggregator APIs operate primarily through asynchronous push prompts (such as M-Pesa SIM Toolkit (STK) Push and Airtel Unstructured Supplementary Service Data (USSD) Push), out-of-band Personal Identification Number (PIN) authorization, and webhook callbacks rather than synchronous two-phase card authorizations.

`paykit-go` models these payment flows natively in Go using composable capability interfaces:

- **`paykit.Gateway`** — Customer payment collection (`Charge`), transaction reconciliation (`QueryStatus`), and reversals (`Refund`).
- **`paykit.Disburser`** — Business-to-customer (B2C) mobile money payouts (`Disburse`).
- **`paykit.WebhookHandler`** — Provider callback verification and normalization into a canonical `paykit.Event` (`ParseAndVerify`).
- **`paykit.BalanceChecker`** — Merchant ledger and available balance queries (`CheckBalance`).

Callers program against the shared `paykit` domain types and discover optional provider capabilities at runtime with standard Go interface assertions.

---

## Features

- **Capability-Based Interfaces**: Decouple application checkout and payout logic from provider-specific HTTP payloads while preserving runtime capability discovery.
- **Exact Minor-Unit Money**: Immutable `paykit.Money` value type (`paykit.NewKES`, `paykit.NewMoney`) backed by `int64` minor units (cents) and ISO-4217 currency codes to prevent floating-point rounding errors.
- **Kenyan MSISDN Normalization**: `paykit.FormatKenyanPhone` validates and normalizes Kenyan Mobile Station International Subscriber Directory Number (MSISDN) inputs (`07xx`, `01xx`, `+254`, and `254`) into canonical 12-digit E.164 format (`2547XXXXXXXX` / `2541XXXXXXXX`).
- **Unified Webhook Ingestion**: `webhook.Receiver` implements `http.Handler` for `net/http`, Gin, Chi, and Echo with bounded body reads, signature/IP verification primitives, and normalized `paykit.Event` dispatch.
- **Resilient HTTP Transport and PII Scrubbing**: Built-in `paykit.HTTPClient` with configurable timeouts and safe retry policies alongside automated Personally Identifiable Information (PII) and credential scrubbing helpers.
- **Deterministic Local Testing**: Zero-credential `bogus` gateway simulates success, PIN timeouts, user cancellations, and insufficient-funds failures deterministically via request amount suffixes.

---

## Installation

Requires **Go 1.22** or newer:

```bash
go get github.com/Flying-Tea-Squad/paykit-go
```

---

## Quickstart

### Local Testing with bogus

Use the `bogus` package to develop and test payment flows locally without external sandbox credentials or network calls:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/bogus"
)

func main() {
	ctx := context.Background()

	phone, err := paykit.FormatKenyanPhone("0712 345 678")
	if err != nil {
		log.Fatalf("invalid phone number: %v", err)
	}

	var gw paykit.Gateway = bogus.New()

	// Amounts ending in .00 (SuffixSuccess) deterministically succeed in bogus.
	resp, err := gw.Charge(ctx, &paykit.ChargeRequest{
		Amount:         paykit.NewKES(150.00),
		Phone:          phone,
		Reference:      "INV-1001",
		Description:    "Order INV-1001 payment",
		IdempotencyKey: "inv-1001-attempt-1",
	})
	if err != nil {
		log.Fatalf("transport or validation error: %v", err)
	}

	fmt.Printf("success=%v status=%s tx=%s\n", resp.Success, resp.Status, resp.TransactionID)
}
```

### M-Pesa STK Push Collection

Initialize the Safaricom Daraja 2.0 gateway with `mpesa.New` and initiate a Lipa Na M-Pesa Online (STK Push) collection. Because mobile money collections complete asynchronously after the customer enters their PIN, `Charge` returns a non-terminal status (`pending_action` / `processing`) once the prompt is accepted by Daraja:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/mpesa"
)

func main() {
	ctx := context.Background()

	gw, err := mpesa.New(mpesa.Config{
		ConsumerKey:       os.Getenv("MPESA_CONSUMER_KEY"),
		ConsumerSecret:    os.Getenv("MPESA_CONSUMER_SECRET"),
		Passkey:           os.Getenv("MPESA_PASSKEY"),
		BusinessShortCode: os.Getenv("MPESA_SHORTCODE"),
		CallbackURL:       "https://example.com/webhooks/mpesa",
		Environment:       mpesa.EnvironmentSandbox,
	})
	if err != nil {
		log.Fatalf("configure mpesa gateway: %v", err)
	}

	phone, err := paykit.FormatKenyanPhone("0712345678")
	if err != nil {
		log.Fatalf("invalid phone: %v", err)
	}

	resp, err := gw.Charge(ctx, &paykit.ChargeRequest{
		Amount:      paykit.NewKES(500),
		Phone:       phone,
		Reference:   "ORDER-2048",
		Description: "Subscription renewal",
	})
	if err != nil {
		log.Fatalf("stk push request failed: %v", err)
	}
	if !resp.Success {
		log.Fatalf("provider rejected request: %s", resp.Message)
	}

	fmt.Printf("STK Push sent: checkout_id=%s status=%s\n", resp.CheckoutRequestID, resp.Status)
}
```

### Receiving Webhooks

Mount `webhook.Receiver` onto any standard `http.Handler` router (`net/http`, Chi, Gin, or Echo) to verify incoming callbacks and process normalized `paykit.Event` payloads:

```go
package main

import (
	"context"
	"log"
	"net/http"

	"github.com/Flying-Tea-Squad/paykit-go"
	"github.com/Flying-Tea-Squad/paykit-go/webhook"
)

func main() {
	mux := http.NewServeMux()
	handlers := map[string]paykit.WebhookHandler{}

	receiver := webhook.NewReceiver(
		handlers,
		func(ctx context.Context, evt *paykit.Event) error {
			log.Printf("provider=%s type=%s tx=%s status=%s",
				evt.Provider, evt.Type, evt.TransactionID, evt.Status)
			// Return a non-nil error to respond with HTTP 500 and trigger provider retry.
			return nil
		},
		webhook.WithPathPrefix("/webhooks"),
	)

	mux.Handle("/webhooks/", receiver)
	log.Fatal(http.ListenAndServe(":8080", mux))
}
```

---

## Architecture and Packages

`paykit-go` keeps a shallow, idiomatic package layout so applications only import the providers they use:

| Package   | Import Path                                     | Description                                                                                                                                                                                |
| --------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `paykit`  | `github.com/Flying-Tea-Squad/paykit-go`         | Core capability interfaces (`Gateway`, `Disburser`, `WebhookHandler`, `BalanceChecker`), `Money`, phone normalization, `HTTPClient`, error taxonomy, PII scrubbing, and provider registry. |
| `mpesa`   | `github.com/Flying-Tea-Squad/paykit-go/mpesa`   | Safaricom M-Pesa Daraja 2.0 client and gateway adapter (OAuth token management, STK Push, STK query, B2C disbursement, C2B, reversals, RSA X.509 `SecurityCredential`).                    |
| `webhook` | `github.com/Flying-Tea-Squad/paykit-go/webhook` | HTTP `Receiver` middleware, HMAC/IP verifiers, acknowledgers, and `Event` routing.                                                                                                         |
| `bogus`   | `github.com/Flying-Tea-Squad/paykit-go/bogus`   | Deterministic in-memory test gateway implementing `Gateway` and `Disburser` for unit and integration testing.                                                                              |
| `airtel`  | `github.com/Flying-Tea-Squad/paykit-go/airtel`  | Airtel Money OAuth2 authentication, transaction status inquiries (`QueryStatus`), and Open API domain types.                                                                               |
| `telco`   | `github.com/Flying-Tea-Squad/paykit-go/telco`   | Kenyan MSISDN prefix detection (`DetectTelco`) and automatic multi-telco gateway routing (`Router`) across Safaricom M-Pesa and Airtel Money.                                              |
| `pesapal` | `github.com/Flying-Tea-Squad/paykit-go/pesapal` | Pesapal API v3 domain types and IPN primitives (gateway adapter in progress).                                                                                                              |
| `driver`  | `github.com/Flying-Tea-Squad/paykit-go/driver`  | Convenience package reserved for blank-import registration of built-in providers.                                                                                                          |

For detailed architectural rationale, capability composition patterns, and error-handling semantics, see:

- [ADR 0001: Capability-Based Interface Architecture](docs/adr/0001-capability-based-architecture.md)
- [Go Package Reference (`pkg.go.dev`)](https://pkg.go.dev/github.com/Flying-Tea-Squad/paykit-go)

---

## Development and Contributing

Contributions are welcome! Please read [CONTRIBUTING.md](CONTRIBUTING.md) for the full development workflow, coding and documentation conventions, testing hierarchy, and pull request guidelines.

If you use [Mise](https://mise.jdx.dev/), set up the toolchain and run the full verification suite locally:

```bash
mise trust
mise run setup
mise run ci
```

Or run the Go test suite directly with race detection enabled:

```bash
go test -v -race ./...
```

See [CHANGELOG.md](CHANGELOG.md) for release history and notable changes.

---

## License

Released under the [MIT License](LICENSE).

---

## Contributors

This project was made possible by the contributions of:

<a href="https://github.com/Flying-Tea-Squad/paykit-go/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=Flying-Tea-Squad/paykit-go" alt="Project Contributors" />
</a>

[Back to the top &uparrow;](#table-of-contents)
