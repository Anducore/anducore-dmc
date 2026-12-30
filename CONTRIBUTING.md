# Contributing to Anducore DMC

Thanks for your interest in contributing. This document explains how to get
started and the terms under which contributions are accepted.

## License and DCO

Anducore DMC is licensed under the **GNU Affero General Public License v3.0**
(see `LICENSE`).

Contributions are accepted under the **Developer Certificate of Origin (DCO)**
instead of a CLA. By submitting a contribution you certify that you wrote it
or otherwise have the right to submit it under the project's license. You
declare this by adding a `Signed-off-by` line to every commit:

```
Signed-off-by: Your Name <you@example.com>
```

Add it automatically with `git commit -s`. Pull requests with unsigned commits
will be asked to add the sign-off before merge.

Note: the DCO does not transfer copyright. If the project ever offers a
commercial/dual license, it can only cover code written by the copyright
holder — contributions under DCO remain under AGPL-3.0.

## Trademark

The AGPL-3.0 covers the code, not the brand. "Anducore" and "Anducore DMC" are
reserved to the official project — see `TRADEMARK.md` before publishing forks
or derived distributions.

## Reporting Bugs

- Search existing issues first.
- Include the server/agent version, operating system, steps to reproduce and
  relevant logs (redact credentials, hostnames and IPs you don't want public).
- **Security issues**: do not open a public issue — see `SECURITY.md`.

## Development Setup

The repository is a monorepo. Main components:

- `apps/dmc-server` — Go server (SQLite + sqlc, chi REST API)
- `apps/admin-web` — React/TypeScript/Vite admin console
- `agents/windows`, `agents/linux`, `agents/shared` — Go agents (+ helpers)
- `apps/portal-api`, `apps/portal-web` — legacy commercial portal (kept for
  reference; not deployed)
- `packages/` — shared Go libraries (`updatemeta`, `licensing`, `crypto`, …)
- `contracts/` — Protobuf, OpenAPI, JSON schemas and legal documents

Typical workflow (see `docs/runbooks/dmc-server-desenvolvimento.md` for the
full runbook):

```bash
go test ./apps/dmc-server/... ./packages/...
cd apps/admin-web && npm ci && npm run build
```

Operational scripts live in `tools/` (e.g. `tools/dev.ps1`).

## Contribution Guidelines

- Keep changes focused; open an issue before large refactors or new features.
- Follow the existing code style: Go code is `gofmt`-clean; the web console
  uses the local design system in `apps/admin-web/src/components/`.
- Add or update tests for behavior changes; the `httpapi` suite must stay green.
- Project documentation is in Portuguese (`docs/`); user-facing/community
  files at the repository root are in English. Public-facing UI text is
  Portuguese first, with the existing i18n catalog for English.
- Update `CHANGELOG.md` entries and docs when your change alters behavior.

## Commit Style

Recent history uses short imperative subjects, optionally with a scope prefix
(`feat(server): …`, `docs: …`, `fix(agent): …`). Signed commits are required
(`git commit -s`); AI-assisted commits in this project also carry a
`Co-Authored-By` trailer for the tooling used.

## Questions

Use GitHub Discussions for questions and design proposals, and Issues for
bugs and concrete tasks.
