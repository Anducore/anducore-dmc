# Anducore DMC

Monorepo do Device Management Center (DMC), plataforma proprietária e self-hosted para administração remota de dispositivos.

## Documentação principal

- `AGENTS.md` — orientações persistentes e mapa estrutural do projeto.
- `docs/product/ideia.md` — visão de produto e escopo por etapas.
- `docs/technical/especificacao-tecnica.md` — decisões e especificação técnica.
- `docs/licensing/licenciamento.md` — modelo de licenciamento.
- `docs/portal/portal-comercial.md` — portal comercial e serviço de licenciamento.

## Desenvolvimento inicial

Pré-requisitos:

- Go 1.27 ou superior;
- sqlc 1.31.1 para regenerar o acesso a dados;
- Node.js 22 ou superior e npm;
- .NET 8 Runtime ou SDK para gerar os instaladores MSI;
- SQLite embutido, sem serviço de banco externo para o servidor DMC.

Comandos principais no Windows PowerShell:

```powershell
.\tools\dev.ps1 fmt
.\tools\dev.ps1 sqlc
.\tools\dev.ps1 check
.\tools\dev.ps1 installer 0.1.0
.\tools\dev.ps1 run
npm ci
npm run typecheck
npm run build:admin
npm run dev:admin
npm run build:portal
npm run dev:portal
```

O contrato inicial da API está em `contracts/openapi/dmc-server-v1.yaml`. O fluxo operacional detalhado está em `docs/runbooks/dmc-server-desenvolvimento.md`. A instalação Windows em laboratório, incluindo MSIs, autorregistro, aprovação e upgrade, está em `docs/runbooks/instalacao-windows-lab.md`.

A estrutura detalhada dos diretórios está documentada em `AGENTS.md`.
