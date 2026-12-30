# Security Policy

Anducore DMC is a remote device management platform: the server and its agents
operate with elevated privileges by design. We take security reports seriously
and ask that they be handled through the channels below.

## Supported Versions

Security fixes are applied to the latest published release. We recommend always
running the most recent version of the server and agents.

| Version | Supported |
|---|---|
| Latest release | Yes |
| Older releases | No — upgrade first |

## Reporting a Vulnerability

Please do **not** open a public issue for security vulnerabilities.

Report vulnerabilities through one of these channels:

- **GitHub private vulnerability reporting** on this repository
  (Security → "Report a vulnerability"), or
- **E-mail**: support@anducore.com — include "[DMC security]" in the subject.

Please include:

- affected version(s) and platform(s);
- steps to reproduce or a proof of concept;
- the potential impact (what an attacker could achieve).

## What to Expect

- **Acknowledgment**: we aim to acknowledge reports within 5 business days.
- **Assessment**: we will investigate, determine severity and affected versions,
  and keep you informed.
- **Fix and disclosure**: we will coordinate a fix and a public disclosure
  timeline with you. We credit reporters in release notes unless you prefer
  anonymity.

## Scope

The following are explicitly in scope:

- the DMC server (`apps/dmc-server`) and admin console (`apps/admin-web`);
- the Windows, Linux and future platform agents (`agents/`);
- the update mechanism (manifest, signatures, package verification);
- the agent–server channel (WSS + Protocol Buffers) and authentication;
- the optional licensing mechanism (`licensing.enabled`) and portal code
  (`apps/portal-api`, `apps/portal-web`) — note: the commercial portal is
  decommissioned and not deployed; reports on the code itself are still welcome.

The following are out of scope:

- attacks that require administrative access to the server host or to the
  managed device (the agent runs with elevated privileges by design);
- social engineering;
- denial of service against GitHub Pages/Releases infrastructure;
- self-XSS or issues that only affect the reporter's own session.

## Cryptographic Trust Model

- Server and agent identities are Ed25519 key pairs generated per installation.
- Update packages carry Ed25519-signed manifests (`packages/updatemeta`) with
  SHA-256 and size verification; the server enforces anti-rollback.
- The update manifest is fetched from a static host and therefore must be
  treated as untrusted transport — report any path that skips signature or
  integrity verification as a vulnerability.
- Agent–server traffic uses TLS 1.3 + WSS with per-agent Ed25519 identity.

## Hardening Notes for Operators

- Keep the server and agents updated; the console announces available updates.
- Restrict network access to the admin console to trusted networks.
- Protect the signing keys used for release artifacts — they are never
  committed to this repository.
