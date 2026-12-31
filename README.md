# Anducore DMC

**Anducore DMC** (Device Management Center) is an open-source, self-hosted
platform for remote administration of computers: inventory, monitoring, remote
terminal, file management, remote deployment and remote desktop — operated
from a single web console on infrastructure you control.

Licensed under **AGPL-3.0** — free to use, study, modify and redistribute.
No accounts, no activation, no device limits, no phone-home: the only optional
outbound call is a signed update manifest check you can disable or repoint.

> "Anducore" and "Anducore DMC" are trademarks of the project authors. The
> AGPL covers the code, not the brand — see `TRADEMARK.md`.

## Components

- **DMC server** (`apps/dmc-server`) — Go backend with embedded SQLite,
  REST API, MFA-protected admin console (`apps/admin-web`, React/Vite).
- **Agents** (`agents/windows`, `agents/linux`, `agents/shared`) — lightweight
  Go agents running as a Windows service or systemd unit; macOS/mobile are
  planned stages.
- **Packages** — Windows MSI installers and Linux DEBs (amd64/arm64), with
  Ed25519-signed remote update support.
- `apps/portal-api`/`apps/portal-web` — the former commercial portal, kept in
  the repository under AGPL for reference; **not deployed** (ADR 0008).

## Current capabilities

- Device enrollment with activation codes and manual approval queue
- Hardware/OS inventory and live metrics (CPU, memory, disk, network, GPU,
  processes, services, displays, sessions)
- Interactive remote terminal (ConPTY/PTY) and remote command execution
- File explorer with device-to-device and browser-to-device transfers,
  recursive copies, delete jobs and per-device path policies
- Remote desktop (view & control) on Windows via WebRTC/H.264 with
  jpeg-tiles fallback, multi-monitor selection and local consent policy
- Assisted remote agent deployment (WinRM, SMB/RPC, SSH) and signed remote
  agent updates
- Local users with granular RBAC (admin/manager/operator/viewer), audit log,
  encrypted backups, MFA TOTP

## Install

Grab the latest **server** package from
[GitHub Releases](https://github.com/anducore/anducore-dmc/releases):

- **Windows**: `Anducore-DMC-Server-<version>-x64.msi`
- **Linux**: `dmc-server_<version>_amd64.deb` / `dmc-server_<version>_arm64.deb`

Then open the admin console, finish the first-run setup and deploy **agents**
to your devices — via the console's remote deployment, or by installing the
agent packages with an activation code. Detailed runbooks (in Portuguese):
`docs/runbooks/instalacao-windows-lab.md`,
`docs/runbooks/instalacao-linux-lab.md` and
`docs/runbooks/instalacao-servidor-linux.md`.

## Updates

The server periodically checks a signed static manifest
(`update_manifest_url` config, default: this project's GitHub Pages) and
announces new versions in the console; applying an update always requires an
administrator's confirmation. Packages are Ed25519-signed and verified for
SHA-256, size and anti-rollback before install.

## Development

Prerequisites: Go 1.27+, Node.js 22+, sqlc 1.31.1, .NET 8 (for MSI builds).

```powershell
.\tools\dev.ps1 fmt
.\tools\dev.ps1 check
cd apps\admin-web; npm ci; npm run build
```

See `CONTRIBUTING.md` for guidelines (DCO sign-off required), `AGENTS.md` for
the repository map and `docs/` for the full documentation (mostly in
Portuguese — English documentation contributions are welcome).

## Community

- **Issues**: bugs and concrete tasks
- **Discussions**: questions, ideas, design proposals
- **Security**: see `SECURITY.md` — please report vulnerabilities privately
- **Conduct**: `CODE_OF_CONDUCT.md` (Contributor Covenant 2.1)

## Status

The project is transitioning from a closed beta to open source (see
`docs/adr/0008-transicao-para-codigo-aberto-agpl.md` and
`docs/project/plano-transicao-open-source.md`). The codebase is functional
and in active development; interfaces and formats may still change between
releases.
