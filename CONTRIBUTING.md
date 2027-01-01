# Contributing to paykit-go

First off, thank you for considering contributing to **paykit-go**! 🎉

Our goal is to build a production-ready, capability-based Go SDK providing a unified interface for integrating African payment providers such as M-Pesa, Airtel Money, and Pesapal.
Every contribution—whether it's code, documentation, bug reports, or feature suggestions—is deeply appreciated.

This guide covers the shared development toolchain, local development and verification workflows, coding and documentation standards, testing expectations, and pull request guidelines.

---

## Table of Contents

- [Getting Started](#getting-started)
- [Development Setup and Toolchain](#development-setup-and-toolchain)
- [Local Verification and Pre-Push Checks](#local-verification-and-pre-push-checks)
- [Project Structure and Architecture](#project-structure-and-architecture)
- [Coding Guidelines](#coding-guidelines)
- [Documentation Standards and Conventions](#documentation-standards-and-conventions)
- [Testing Standards](#testing-standards)
- [Commit Messages](#commit-messages)
- [Pull Request Guidelines](#pull-request-guidelines)
- [Adding a New Payment Provider](#adding-a-new-payment-provider)
- [Reporting Issues](#reporting-issues)
- [Code of Conduct](#code-of-conduct)

---

## Getting Started

### 1. Fork the Repository

Fork the repository to your GitHub account and clone it locally:

```bash
git clone https://github.com/<your-username>/paykit-go.git
cd paykit-go
```

Add the upstream repository:

```bash
git remote add upstream https://github.com/Flying-Tea-Squad/paykit-go.git
```

### 2. Create a Branch

Create a new branch from `main`:

```bash
git checkout -b feat/my-feature
```

Branch naming examples:

- `feat/stk-push`
- `fix/token-cache`
- `docs/update-contributing`
- `test/mpesa-client`
- `chore/upgrade-deps`

---

## Development Setup and Toolchain

### Mise Toolchain

Ensure you have [Mise](https://mise.jdx.dev/getting-started.html) and Git installed. You do not need to install Go or the project's development tools separately.

Review and trust the repository's Mise configuration, then set up the development environment:

```bash
mise trust
mise run setup
```

The minimum supported Go version is declared in `go.mod` (Go 1.22). Development tool versions are declared in `mise.toml` (Go 1.25 dev toolchain, `golangci-lint`, and `goimports`). Compatibility tasks disable automatic Go toolchain upgrades so changes are reliably compiled and tested against the SDK's declared minimum release.

### Mise Tasks

The root [`mise.toml`](mise.toml) defines the project's development commands. The complete, live list of available tasks, flags, and descriptions is always discoverable directly from the command line:

```bash
mise tasks
```

The table below highlights the primary tasks essential for setup and the core contribution lifecycle:

| Task                             | Purpose                                                                       |
| -------------------------------- | ----------------------------------------------------------------------------- |
| `mise run setup`                 | Install development tools, compatibility toolchains, and module dependencies. |
| `mise run build`                 | Build all packages with the minimum supported Go version.                     |
| `mise run check`                 | Perform all static checks (Go vet/format/lint, shell, markdown) across files. |
| `mise run test`                  | Test all packages with the minimum supported Go version.                      |
| `mise run test-dev`              | Test all packages with the development Go version.                            |
| `mise run ci`                    | Run all continuous integration checks (`build`, `check`, `test`, `test-dev`). |
| `mise run lint` (alias `fix`)    | Run all formatters and autofix linters across Go, shell, and markdown.        |
| `mise run pre-push`              | Run formatters/linters (`mise run lint`), then execute `mise run ci`.         |
| `mise run vet`                   | Vet all packages with the minimum supported Go version.                       |
| `mise run format-check`          | Check Go formatting and imports without modifying files.                      |
| `mise run format`                | Format Go source files and organize imports with `goimports`.                 |
| `mise run lint-check`            | Check Go code with `golangci-lint`.                                           |
| `mise run sh:format-check`       | Check shell scripts formatting with `shfmt`.                                  |
| `mise run sh:format`             | Format shell scripts with `shfmt`.                                            |
| `mise run sh:lint-check`         | Lint shell scripts with `shellcheck`.                                         |
| `mise run markdown:format-check` | Check markdown formatting with `prettier`.                                    |
| `mise run markdown:format`       | Format markdown documentation with `prettier`.                                |

Mise automatically activates and installs task-specific tools when running these commands. If you want `go`, `goimports`, and `golangci-lint` available directly in your shell, follow Mise's shell activation instructions.

### Linting and Formatting Tools

| Scope                     | Tool            | Command (Check)                  | Command (Format/Fix)       |
| ------------------------- | --------------- | -------------------------------- | -------------------------- |
| Go Formatting & Imports   | `goimports`     | `mise run format-check`          | `mise run format`          |
| Go Vetting                | `go vet`        | `mise run vet`                   | N/A                        |
| Go Static Analysis / Lint | `golangci-lint` | `mise run lint-check`            | `golangci-lint run --fix`  |
| Shell Script Linting      | `shellcheck`    | `mise run sh:lint-check`         | N/A                        |
| Shell Script Formatting   | `shfmt`         | `mise run sh:format-check`       | `mise run sh:format`       |
| Markdown Documentation    | `prettier`      | `mise run markdown:format-check` | `mise run markdown:format` |
| All Formatters & Linters  | Multi-tool      | `mise run check`                 | `mise run lint` (or `fix`) |

---

## Local Verification and Pre-Push Checks

Contributors must test and verify changes locally before pushing, whether GitHub Actions is currently available or not. Relying solely on hosted CI is not permitted.

### The Standard Pre-Push Workflow

Run the automated pre-push convenience task before pushing your branch:

```bash
mise run pre-push
```

This task automatically formats all Go, shell, and markdown files, applies supported linter fixes, and then executes the complete `mise run ci` suite (`build`, `check`, and `test`).

### Targeted Checks During Development

- **All Static Checks (`mise run check`)**: Runs all static tests across Go, shell scripts, and markdown documentation without running logical tests or modifying files.
- **Logical Tests (`mise run test` or `mise run test-dev`)**: Runs the Go test suite under the minimum supported Go version (1.22) or development version (1.25). To run with the race detector: `go test -v -race ./...`.
- **Formatting and Linting (`mise run lint` or `mise run fix`)**: Formats all files and applies autofixes across Go, shell scripts, and markdown.
- **Full CI Suite (`mise run ci`)**: Runs build, all static checks (`check`), and logical test suites (`test`, `test-dev`).

---

## Project Structure and Architecture

```terminal
paykit-go/
├── gateway.go        # Core capability interfaces (Gateway, Disburser, WebhookHandler, BalanceChecker)
├── registry.go       # Dynamic provider registration and lookup
├── bogus/            # Deterministic in-memory test gateway implementation
├── mpesa/            # Safaricom M-Pesa provider adapter and client
├── airtel/           # Airtel Money provider adapter and client
├── pesapal/          # Pesapal provider adapter and client
├── webhook/          # Webhook receiver and verification utilities
├── driver/           # Import-all entrypoint for drivers
└── docs/             # Architecture decision records and dedicated guides
```

### Capability-Based Interface Architecture

Each provider lives in its own package and implements shared capability interfaces defined by the root package (`Gateway`, `Disburser`, `WebhookHandler`, `BalanceChecker`).
Providers normalize vendor-specific payloads into standard PayKit-Go domain types (`ChargeRequest`, `ChargeResponse`, `StatusResponse`, etc.).

Refer to [ADR 0001: Capability-Based Interface Architecture](docs/adr/0001-capability-based-architecture.md) for detailed rationale, capability composition patterns, and provider contracts.

---

## Coding Guidelines

- Format all Go code and imports with `mise run format` (or `goimports -w .`).
- Write clean, idiomatic, and concurrent-safe Go code.
- Keep functions small, focused, and free of unnecessary abstractions.
- Prefer composition over inheritance.

### Package Design and Naming

- **Shallow Nesting**: Avoid deep package hierarchies (e.g., avoid `internal/transport/http/client/v1`). Keep the package layout shallow, clean, and flat (maximum 1–2 levels deep).
- **Idiomatic Naming**: Use short, lowercase, single-word package names (`paykit`, `mpesa`, `airtel`, `pesapal`, `webhook`). Never use underscores, dashes, or mixedCaps in package names.
- **No Stutter**: Avoid redundant names where the package name repeats the enclosing directory or type (e.g., avoid `transport.TransportClient` or `client.ClientConfig`).

### Cross-Package Exported Symbol Documentation

- **Purpose and Intent**: Every exported type, interface, function, method, and package-level constant must be documented with conventional Godoc comments explaining its purpose and consumer usage.
- **Consumer-Centric Focus**: Godoc comments must clearly explain **when** to use the symbol and **how** to use it without coupling consumers to internal mechanics. The intent of each exported symbol is to expose a specific public capability or piece of data.
- **Caller-Facing Side Effects**: Disclose caller-facing side effects explicitly in Godoc comments (e.g., consuming or mutating an `io.Reader` such as `r.Body`, acquiring locks, modifying inputs, or mutating persistent state).
- **Implementation Comments**: Internal mechanics, algorithmic choices, and implementation details must be documented using regular internal comments (`// ...`) within function bodies or unexported symbols, never in public Godoc comments.

---

## Documentation Standards and Conventions

Because [`pkg.go.dev`](https://pkg.go.dev/github.com/Flying-Tea-Squad/paykit-go) and Go IDEs index `main` directly as the live API reference, all repository documentation—including `README.md`, `CHANGELOG.md`, `docs/`, package-level `doc.go` files, and Godoc comments—must follow these standards:

### 1. Document Working Features Only

- **Implemented Capabilities Only**: Only document features, configuration options, and APIs as working once they are implemented in the codebase. Document new capabilities in the pull requests that introduce them rather than ahead of implementation.
- **Prose vs. Code Examples**: High-level architectural mentions in prose (e.g., noting planned providers or design goals) are fine when clearly framed as context, but copy-pasteable code snippets must never call unimplemented constructors, stubbed drivers, or hypothetical APIs.

### 2. Verified, Runnable Examples

- **Prefer Testable Examples**: Any code snippet meant to be viewed as an example should be a [testable example](https://go.dev/blog/examples) (`Example*` functions in `example_test.go` under `package <pkg>_test`) following standard Go naming (`Example()`, `Example<Type>()`, `Example<Func>()`, `Example<Type>_<Method>()`) and `// Output:` verification conventions so every push verifies examples compile and pass.
- **Avoid Inline Pseudocode Snippets**: Short inline code blocks in doc comments are allowed for brief prose illustrations, but avoid uncompiled pseudocode or multi-line "snippets" for examples—prefer testable examples in `example_test.go` with no cross-file unexported references so `pkg.go.dev` synthesizes a complete, copy-pasteable `package main` program.
- **Separate Examples from Regular Tests**: Keep `Example*` functions in `example_test.go` and do not mix them with regular `Test*` functions. Examples do not replace unit or integration tests, though they still help verify that public API behavior has not broken after changes.
- **Markdown Compilation and Safe Placeholders**: Every Go snippet in Markdown guides must compile cleanly against the current module, use exact exported symbol names, and demonstrate proper error handling (distinguishing transport/validation errors `err != nil` from provider rejections `!resp.Success`). Use clearly fictional, deterministic placeholders (`os.Getenv(...)`, `0712345678`); never include real credentials or personally identifiable information (PII).

### 3. Tone, Relevance, and Longevity

- **Clear, Objective Tone**: Write concise, direct, developer-focused prose aimed at helping newcomers and integrators succeed quickly. Complex topics deserve a clear, thorough explanation, while straightforward APIs should stay brief.
- **Explain Named Concepts Once**: If a concept has a concrete name, explain it clearly once and refer to it by that concrete name later instead of repeating the explanation.
- **Expand Abbreviations on First Use**: When an abbreviation is used multiple times, write it out in full on first encounter as close as possible to where it is used most.
- **Avoid Irrelevant History and Volatile Claims**: Omit historical migration notes, replaced symbol names, or ephemeral metrics (issue counts, completion percentages, sprint timelines) that do not help someone use or extend the current APIs.

### 4. Navigation, Structure, and Formatting

- **Headings and Anchors**: Use clear, hierarchical ATX headings (`##`, `###`) in Markdown files with plain, consistent wording so anchor links resolve predictably across GitHub and `pkg.go.dev`.
- **No Headings in Symbol Doc Comments**: Package-level `doc.go` files may use `# Headings`, but doc comments attached to constants, types, functions, and methods must avoid `# Headings` because `pkg.go.dev` renders them awkwardly inside symbol sections.
- **Tables of Contents**: Include and maintain a top-level `## Table of Contents` in multi-section guides (`README.md`, `CONTRIBUTING.md`, and long-form docs under `docs/`) for quick navigation and referencing.
- **Cross-Package Godoc Links**: In Go doc comments, use full module import paths (e.g., `[github.com/Flying-Tea-Squad/paykit-go/webhook.Receiver]`) when linking to symbols in packages not directly imported by that file so `pkg.go.dev` renders clickable links.
- **Automated Formatting**: Format all Markdown files with Prettier (`mise run markdown:format`) and verify zero broken relative links before submitting a pull request.

### 5. Incremental Updates vs. Dedicated Guides

- **Update Existing Docs Thoughtfully**: When completing features or milestone documentation tasks, update existing sections in `README.md`, `CHANGELOG.md`, and package `doc.go` files where appropriate to reflect current SDK capabilities without duplicating sections or overwriting unrelated content.
- **Create Dedicated Guides When Warranted**: Do not force deep or specialized topics into `README.md`. When provider-specific workflows, webhook security setups, or architectural decisions merit dedicated coverage, add focused documents under `docs/` and link to them cleanly.

---

## Testing Standards

Every logical contribution to the project must include comprehensive tests.

### Testing Hierarchy: Blackbox vs. Whitebox

- **Blackbox Tests (`package <pkg>_test`)**:
  - Focus on verifying business logic, public API contracts, and integration flows from the consumer's perspective.
  - Must remain immune to internal implementation changes.
  - Blackbox tests are long-lived; any failure indicates a breaking change in core behavior that must be explicitly accounted for and documented.
- **Whitebox Tests (`package <pkg>`)**:
  - Focus on testing internal implementation edge cases, nil/zero-value defenses, unexported helper functions, and specific error-mapping paths that the implementation may fall prey to.

Run all tests with the race detector before submitting a pull request:

```bash
go test -v -race ./...
```

### Test Fixtures and Mock Data

- Fixtures for provider responses belong inside each provider's `fixtures/` directory.
- Fixtures and mocks must be **deterministic, fictional, centralized, resettable**, and compliant with provider API contracts.
- **Never** copy real production records or personally identifiable information (PII) into mock data or test fixtures.
- **Zero secrets** committed to the repository.

---

## Commit Messages

This project follows the [Conventional Commits](https://www.conventionalcommits.org/) specification:

```
<type>(<scope>): <short description>
```

Common types include:

- `feat`: A new feature or capability.
- `fix`: A bug fix or defect correction.
- `docs`: Documentation updates only.
- `refactor`: Code refactoring that neither fixes a bug nor adds a feature.
- `test`: Adding missing tests or correcting existing tests.
- `chore`: Tooling, configuration, or repository maintenance.
- `perf`: Performance improvements.
- `ci`: CI configuration or script updates.

Common scopes include:

- `mpesa`, `airtel`, `pesapal`, `gateway`, `webhook`, `http`, `core`, `types`.

Examples:

```terminal
feat(mpesa): add OAuth token caching
fix(webhook): validate webhook signature
docs: update contributing guide and pr template
test(mpesa): add stk push fixtures
refactor(http): simplify retry logic
chore: initialize project structure
```

---

## Pull Request Guidelines

### Pull Request Template Conformance

When opening a pull request, use the repository template at [`.github/pull_request_template.md`](.github/pull_request_template.md).

The template provides a structured format to help reviewers understand author intent, architectural impact, and verification evidence:

- **Summary**: Concise overview and problem context.
- **Background & Context (Optional)**: Root cause analysis, provider specifications, or architectural motivations.
- **Key Changes**: Explaining what changed, how it changed, and why it changed for each component or area.
- **Architecture & Public API Impact (Optional)**: Exported API additions/modifications, capability interface conformance, ADR alignment, or breaking changes.
- **Verification & Testing**: Concrete commands executed (`mise run ci`, `go test -v -race ./...`) and pass results.
- **Acceptance Evidence**: Tangible artifacts demonstrating that acceptance criteria are met.
- **Notes & Follow-ups (Optional)**: Ancillary context, provider limitations, or follow-up items.

Contributors are encouraged to adapt or remove optional sections when they do not apply, keeping the review focused and clutter-free.

> Note: We avoid markdown checkboxes (`- [ ]`) in PR descriptions to prevent GitHub from displaying misleading task list counters on pull requests.

### Acceptance Evidence Expectations

To maintain high code quality and streamline review, provide tangible evidence of verification matching the modified area(s):

- **Automated Test Output**: `go test -v -race ./...` test runner summary or coverage output.
- **Provider Sandbox / Simulator Logs**: Sanitized request/response exchanges against provider sandbox environments (e.g., Safaricom Daraja sandbox, Airtel Money simulator, Pesapal sandbox).
- **Deterministic Fixture Assertions**: Output demonstrating deterministic test fixture passes.

### Recommended Pre-Submission Checklist

Before finalizing your pull request and requesting review, verify the following:

- **Branch Freshness**: Your branch is rebased on current `origin/main`.
- **Local CI Cleanliness**: `mise run pre-push` or `mise run ci` passes cleanly (`build`, `check`, `test`, `test-dev`).
- **Tests & Coverage**: Comprehensive blackbox and whitebox tests are included.
- **Exported Symbols & Docs**: Exported symbols include consumer-centric Godoc comments disclosing side effects, and any Markdown changes follow [Documentation Standards and Conventions](#documentation-standards-and-conventions).
- **Architecture Alignment**: Changes conform to ADR 0001 capability interfaces and error envelopes.
- **Acceptance Evidence**: Verification evidence is included in the PR description.
- **Clean Git Footprint**: Commits are atomic and clean, with zero secrets or sensitive data.

---

## Adding a New Payment Provider

When implementing a new payment provider:

1. Create a dedicated package (`<providername>/`).
2. Implement the shared capability interfaces (`Gateway`, `Disburser`, `WebhookHandler`, etc.) as defined in `gateway.go`.
3. Handle provider authentication internally (e.g., token management, caching, signature generation).
4. Normalize vendor responses into common PayKit-Go response types (`ChargeResponse`, `StatusResponse`, etc.).
5. Map provider-specific error codes to PayKit standard codes by adding a provider namespace entry to `gatewayErrorMap` in `errors.go`. Use the existing PayKit error constants (e.g., `ErrUserCancelled`, `ErrInsufficientFunds`) as values, and introduce new taxonomy constants for error types not yet covered.
6. Include deterministic test fixtures and mocked HTTP test coverage.
7. Provide comprehensive blackbox and whitebox tests.
8. Document provider-specific configuration, package `doc.go`, runnable `Example*` tests, and relevant `README.md` / `CHANGELOG.md` updates (or dedicated guides under `docs/` where warranted).

---

## Reporting Issues

Please use the [GitHub issue templates](.github/ISSUE_TEMPLATE/) (Bug Report, Feature Proposal / RFC, Implementation Spec, or Documentation) when opening an issue—each form guides you through the specific details needed for triage. For general usage questions or open-ended discussions, use [GitHub Discussions](https://github.com/Flying-Tea-Squad/paykit-go/discussions).

Before submitting an issue:

- Search existing issues and discussions to avoid duplicates.
- Redact all API keys, secrets, passkeys, certificates, and Personally Identifiable Information (PII) such as phone numbers (`MSISDN`) from logs or payloads.
- **Security vulnerabilities:** Never report suspected vulnerabilities in public issues. Follow [SECURITY.md](SECURITY.md) to report them privately via GitHub Security Advisories.

---

## Code of Conduct

This project adheres to the [Code of Conduct](CODE_OF_CONDUCT.md). By participating, you are expected to uphold this code. Please be respectful and constructive in all interactions—we welcome contributors of all experience levels and strive to maintain a friendly, collaborative environment.

Happy coding! 🚀
