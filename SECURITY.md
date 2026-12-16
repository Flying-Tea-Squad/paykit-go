# Security Policy

## Supported Versions

`paykit-go` is currently under active pre-1.0 (`v0.x`) development. Security
fixes are applied to `main` and released in the latest `v0.x` minor/patch
version.

| Version                | Supported |
| ---------------------- | --------- |
| Latest `v0.x` / `main` | Yes       |
| Older `v0.x` releases  | No        |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through public GitHub issues,
discussions, or pull requests.**

Instead, please report suspected vulnerabilities privately using
[GitHub Private Vulnerability Reporting (Security Advisories)](https://github.com/Flying-Tea-Squad/paykit-go/security/advisories/new).

To help us triage and reproduce the issue quickly, please include as much of the
following as possible:

- Affected package(s) and version or commit SHA
- A clear description of the vulnerability and potential impact
- Minimal steps or a proof-of-concept to reproduce the issue
- Any suggested remediation or mitigation, if known

## Response and Disclosure

- We aim to acknowledge receipt of your report within **72 hours**.
- After triage, we will work with you to validate the issue, develop a fix, and
  coordinate a responsible disclosure timeline prior to public release.
- Please avoid sharing details of an unpatched vulnerability publicly until a
  fix has been released and users have had a reasonable window to upgrade.

## Operational Security Reminders

When integrating or debugging `paykit-go`:

- Never commit API keys, consumer secrets, passkeys, X.509 certificates, or
  webhook secrets to source control.
- Redact sensitive fields, credentials, and Personally Identifiable Information
  (PII) such as phone numbers (`MSISDN`) before sharing logs or HTTP payloads in
  public issues.
