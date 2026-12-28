# tools/legacy — build do agente Windows legado (NT 6.x)

Produz o sabor legado do `dmc-agent` para Windows Server 2012 R2 / Windows 7–8.1
(NT < 10.0), conforme o ADR 0007 (`docs/adr/0007-agente-windows-sabores-moderno-legado.md`).

O agente principal exige Go ≥ 1.21, cujo piso de SO é Windows 10 / Server 2016.
Este diretório implementa um **fork-build**: uma cópia efêmera do monorepo é
rebaixada para Go 1.20 — último toolchain que roda em NT 6.x — por meio de um
patch unificado, arquivos de overlay e um `go.mod` pinado.

## Como funciona

`build-legacy-agent.ps1`:

1. Copia o repositório para `dist/legacy-build/` (excluindo `.git`, `dist`,
   `node_modules`).
2. Aplica `patches/legacy-agent.patch` — adapta o código que usa recursos de
   Go ≥ 1.21 (`log/slog`, `os.Root`, builtin `max`, `GetIfTable2Ex`).
3. Sobrepõe os arquivos de `overlay/` na cópia — implementações de substituição
   (shims) com a mesma assinatura das APIs ausentes.
4. Substitui `go.mod`/`go.sum` pelos pinados (Go 1.20; x/sys v0.17.0,
   x/crypto v0.19.0, protobuf v1.32.0, x/image v0.15.0 — últimas versões da era
   Go 1.20, fev/2024).
5. `go mod tidy`, compilação de verificação e build final com o SDK Go 1.20.14,
   injetando `-X main.reportArch=x64-legacy` para que o agente se identifique
   no domínio de atualização `windows/x64-legacy`.

## Pré-requisito

SDK Go 1.20.14 em `%USERPROFILE%\sdk\go1.20.14` (instalável via
`golang.org/dl/go1.20.14`). Caminho customizável por `-Go120Root`.

## Uso

Manual:

```powershell
.\tools\legacy\build-legacy-agent.ps1 -Version 0.8.7 -UpdatePublicKey <base64url>
```

Automático: `tools/build-windows-installers.ps1` invoca este script e, quando o
SDK está presente, gera o MSI `Anducore-DMC-Agent-<ver>-x64-legacy.msi` e o
manifesto assinado em `updates/windows/x64-legacy/agent-update.json` dentro do
payload do MSI do servidor. `-SkipLegacyAgent` desativa; sem o SDK, a build do
servidor prossegue com aviso e o seletor de sabor no deploy remoto recusa alvos
NT 6.x com mensagem explícita.

## Publicação manual (sem rebuild do servidor)

Copiar para o `update_root` do servidor:

```
<update_root>/windows/x64-legacy/Anducore-DMC-Agent-<ver>-x64-legacy.msi
<update_root>/windows/x64-legacy/agent-update.json
```

O manifesto é resolvido a cada implantação — não requer reinício do serviço.

## Manutenção

- **Atualizar o patch**: os hunks cobrem somente arquivos que usam APIs Go
  ≥ 1.21 no grafo de dependências do agente. Se o upstream passar a usar novas
  APIs (ex.: `slices`, `maps`, `atomic.Bool`), o `go build` de verificação do
  script falha e o patch/overlay precisam de novos shims.
- **Divergência consciente**: o shim `fileRoot` substitui `os.Root` com
  contenção por `EvalSymlinks` (janela TOCTOU não eliminada, diferente do
  descritor nativo) e o coletor de rede usa `GetIfTable2` no lugar de
  `GetIfTable2Ex` (mesma estrutura, sem filtro de compartimento).
- **Feature morta no alvo**: o terminal remoto depende de ConPTY
  (Windows 10 1809+); em NT 6.x a sessão falha por recurso, sem derrubar o
  agente.
- **Sunset**: o trilho legado acompanha o ESU do Windows Server 2012 R2
  (outubro/2026); os módulos pinados não recebem correções de segurança.
