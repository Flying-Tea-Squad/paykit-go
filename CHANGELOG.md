# Changelog

All notable changes to **paykit-go** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- **Airtel Money & Multi-Telco Documentation (`airtel`, `telco`)**:
  - Package-level `doc.go` overviews and runnable `Example*` tests (`ExampleNew`, `ExampleGateway_QueryStatus`, `ExampleDetectTelco`, `ExampleNewRouter`, `ExampleRouter_ResolveGateway`, `ExampleRouter_Charge`, `ExampleRouter_Disburse`).
  - Complete consumer-centric Godoc comments across exported `airtel` types, constructors, and struct fields.

### Changed

- Renamed `mpesa.NewMpesaClient` to `mpesa.NewClient` and `pesapal.PesapalError` to `pesapal.APIError` to follow idiomatic Go naming conventions without package-name stuttering.

### Removed

- Removed deprecated legacy request and response types (`paykit.PurchaseRequest`, `paykit.AuthorizeRequest`, `paykit.CaptureRequest`, `paykit.VoidRequest`, `paykit.Response`).
- Removed deprecated `mpesa.CB2SimulateRequest` alias and stuttering `mpesa.MpesaGateway` alias.

## [0.2.0] - 2026-12-03

Initial pre-1.0 public release consolidating **Milestone 1 (Core Architecture, Domain Types & Transport)** and **Milestone 2 (Unified Webhook & Event Engine)**, alongside foundational M-Pesa, Airtel Money, Pesapal, and testing components already merged on `main`.

### Added

- **Core Architecture & Domain Types (`paykit`)**:
  - Capability-based interfaces (`Gateway`, `Disburser`, `WebhookHandler`, `BalanceChecker`) replacing legacy two-phase card authorization interfaces per [ADR 0001](docs/adr/0001-capability-based-architecture.md).
  - Operation-specific request and response envelopes (`ChargeRequest`/`ChargeResponse`, `DisbursementRequest`/`DisbursementResponse`, `StatusRequest`/`StatusResponse`, `RefundRequest`/`RefundResponse`, `BalanceRequest`/`BalanceResponse`).
  - Immutable minor-unit `Money` value type (`NewMoney`, `NewKES`) with safe arithmetic, comparison, and JSON serialization.
  - Kenyan MSISDN validation and canonical E.164 normalization (`FormatKenyanPhone`, `IsValidKenyanPhone`).
  - Standardized payment error taxonomy, sentinel errors, and provider-namespaced error mapping (`MapGatewayErrorCode`).
  - Dynamic provider registry (`Register`, `Get`, `RegisteredGateways`).
- **HTTP Transport & Security (`paykit`)**:
  - Resilient `HTTPClient` with configurable timeouts, context propagation, and opt-in retry policies for mutating requests.
  - Automated PII and sensitive credential scrubbing helpers for safe logging and diagnostics.
- **Unified Webhook & Event Engine (`webhook`, `paykit`)**:
  - Normalized `Event` domain model and lifecycle status transitions (`TransactionStatus`).
  - Router-agnostic `webhook.Receiver` (`http.Handler`) with configurable path prefixes, maximum payload size enforcement, custom acknowledgers, and provider dispatch.
  - Webhook verification utilities including HMAC signature verifiers and IP allowlist verification.
- **Deterministic Test Double (`bogus`)**:
  - Zero-credential in-memory gateway implementing `Gateway` and `Disburser` with deterministic amount-suffix simulation (`SuffixSuccess`, `SuffixPinTimeout`, `SuffixUserCancelled`, `SuffixInsufficientFunds`).
- **Provider Foundations (`mpesa`, `airtel`, `pesapal`)**:
  - `mpesa`: Daraja 2.0 OAuth token manager, `Client`, and `Gateway` (`Charge` via STK Push, `QueryStatus` via STK Push query, `Disburse` via B2C, `Refund` via transaction reversal, C2B URL registration/simulation, STK callback parsing, and RSA X.509 `SecurityCredential` generation).
  - `airtel`: OAuth2 client-credentials token manager and core request/response domain types.
  - `pesapal`: API v3 domain types and IPN notification models.
- **Documentation, Release & Contributor Experience**:
  - Package-level Godoc overviews, runnable `Example*` tests, newcomer `README.md` with quickstarts and package overview, `CHANGELOG.md`, documentation conventions in `CONTRIBUTING.md`, and automated `proxy.golang.org` / `pkg.go.dev` indexing workflow on `v*` tag pushes.

### Deprecated

- Legacy card-centric request and response types (`PurchaseRequest`, `AuthorizeRequest`, `CaptureRequest`, `VoidRequest`, `Response`) in favor of capability-aligned operations (`ChargeRequest`, `ChargeResponse`, etc.).

[Unreleased]: https://github.com/Flying-Tea-Squad/paykit-go/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/Flying-Tea-Squad/paykit-go/releases/tag/v0.2.0
