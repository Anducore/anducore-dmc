# PLANO DE TRANSIÇÃO PARA CÓDIGO ABERTO

**Versão 1.0 — Plano executável para decisão definitiva**

> **Status:** proposta em execução. Nenhuma fase deve começar sem confirmação das decisões em §1.
> **Objetivo:** transformar o DMC de software proprietário licenciado em projeto de código aberto e livre sob **AGPL-3.0**, preservando a capacidade futura de monetização por serviços e o histórico do repositório.

---

## 1. Decisões assumidas (confirmar antes da Fase 1)

| ID | Decisão assumida | Alternativa |
|---|---|---|
| D1 | Licença **AGPL-3.0** para todo o código | Apache-2.0 (mais adoção, menos proteção) ou BSL (mais proteção, não é OSI-open) |
| D2 | `infra/` migra para **repositório privado separado**; histórico público reescrito com `git filter-repo` | Sanitizar apenas o estado atual (histórico antigo continua expondo dados) |
| D3 | **VPS e portal são descomissionados**: updates passam para GitHub Releases + manifesto estático no GitHub Pages; site passa para Pages; suporte passa para Issues/Discussions | Manter VPS mínima servindo só o catálogo (custo ~€5–10/mês sem justificativa) |
| D4 | Licenciamento vira **opt-in desligado por padrão** (`licensing_enabled=false`); código e tabelas ficam dormant | Remover código e migrações de licenciamento de vez |
| D5 | `README.md` público em **inglês** (alcance internacional), documentação interna permanece em pt-BR | README bilíngue ou só pt-BR |
| D6 | Contribuições aceitas com **DCO** (`Signed-off-by`) | CLA (necessário apenas se quiser relicenciar/vender licenças comerciais de código contribuído) |
| D7 | MSIs **sem Authenticode** por ora; integridade via SHA-256 + manifesto Ed25519 `updatemeta` já existente | Comprar certificado OV (~US$ 200–400/ano) |
| D8 | Contas de beta testers seguem ativas durante a transição; janela de aviso + exportação/exclusão antes do desligamento do portal (LGPD) | Exclusão imediata |
| D9 | Domínio `anducore.com` **permanece registrado** e vira site institucional da Anducore em hospedagem simples (HostGator): catálogo de todos os produtos, não apenas o DMC. O subdomínio `portal.anducore.com` é aposentado quando nenhuma instalação depender dele | Abandono do domínio (descartado: risco de squatter em §2) |
| D10 | `apps/portal-api` e `apps/portal-web` permanecem no repositório público sob AGPL como código **não implantado** (referência e base de futuro serviço) | Mover para `attic/` no repo ou para o repo privado de infra |

## 2. Riscos e invariantes

- **Ponto sem retorno:** `git filter-repo` reescreve todos os hashes de commit. Fazer backup em bundle antes (Fase 0).
- **Não commitar** o arquivo `replace-secrets.txt` — ele contém literais sensíveis. Criar localmente, fora do repo ou gitignored.
- **O IP de produção é tecnicamente público** via DNS de `portal.anducore.com`; ainda assim será scrubado por uniformidade.
- **Agentes não são licenciados** — nenhuma mudança em `agents/`.
- A chave privada em `keys/` está gitignored e nunca entrou no histórico — não requer rotação por causa da abertura, mas manter fora de qualquer commit.
- `contracts/legal/` é versionado e imutável: versões antigas **não são editadas**; a versão AGPL é **adicionada** como novo contrato.
- **Instalações existentes têm `https://portal.anducore.com` como URL padrão** de licenciamento e atualização (`license_portal_url` em `config.go`). Se o domínio expirar, instalações antigas perdem verificação de atualização e renovação de licença (entram em tolerância → modo restrito). Não há correção remota; exige upgrade manual para a versão open source.
- **Risco de squatter:** se `anducore.com` expirar e for registrado por terceiros, o novo dono obtém TLS válido para `portal.anducore.com` e passa a receber as consultas de instalações antigas. Pacotes de atualização maliciosos **não** são aceitos (manifesto Ed25519 + SHA-256 + anti-rollback), mas vazam metadados (versão, credencial de instalação, IP) e permitem negação de serviço. Mitigação barata: manter o domínio registrado (~US$ 10–15/ano) mesmo que estacionado.
- O endpoint de updates (`/api/v1/server-updates/latest?os=…&arch=…&current_version=…`) usa **query params**, que GitHub Pages não processa. A transição exige que o servidor passe a consultar um **manifesto estático único** contendo todos os artefatos, filtrando localmente por OS/arquitetura/versão.

## 3. Fase 0 — Preparação (sem commits)

```powershell
# Backup completo do histórico
git bundle create ..\dmc-backup-pre-oss.bundle --all

# Ferramentas
pip install git-filter-repo
# gitleaks: winget install gitleaks ou baixar release

# Varredura de segredos no histórico completo
gitleaks git . --verbose --report-path gitleaks-report.json
```

- [ ] Resolver cada achado do gitleaks antes de prosseguir.
- [ ] Criar repositório privado novo `anducore-dmc-infra` e copiar `infra/` para ele (cópia simples de arquivos basta; preservar histórico é opcional via filter-repo inverso).
- [ ] Criar `replace-secrets.txt` local (não commitar) com os literais a scrubar:

```text
<IP-VPS-Contabo>==>VPS-PORTAL
<IP-VPS-Oracle-antiga>==>VPS-LEGACY
<IP-laboratorio-local>==>198.51.100.10
test_<token-paddle-sandbox>==>PADDLE-SANDBOX-TOKEN
<nome-da-chave-ssh-de-deploy>==>chave-deploy-portal
<nome-do-par-ed25519-de-deploy>==>chave-deploy-portal
```

(Preencher com os valores reais localizados em `docs/decisions/problemas-e-solucoes.md`, `docs/runbooks/portal-api-desenvolvimento.md`, `docs/runbooks/portal-disaster-recovery.md`, `docs/runbooks/instalacao-windows-lab.md`, `docs/project/marcos-alcancados.md`, `agents/shared/inventory/collector_linux_test.go`, `tools/instalar-agente-lab.cmd`, `infra/portal/ansible/group_vars/all/vars.yml`, `infra/portal/ansible/inventory.example.ini`.)

- [ ] Considerar revogar/rotacionar o token sandbox do Paddle (baixo risco, mas grátis).

## 4. Fase 1 — Sanitização no estado atual (commits normais)

Ordem de commits na branch `main` (repo ainda **privado**):

1. **`chore: move infraestrutura do portal para repositório privado`**
   `git rm -r infra/` após cópia confirmada para `anducore-dmc-infra`.
2. **`docs: sanitiza dados sensíveis de infraestrutura em documentos`**
   Substituir literais pelos placeholders nos arquivos listados em §3. Manter o sentido operacional dos runbooks usando placeholders documentados.
3. **`chore: endurece .gitignore para artefatos locais`**
   Confirmar cobertura de `*.log`, `keys/`, `dist/`, `tmp/`; remover/ignorar arquivos soltos na raiz (binários `dmc-agent*`, log de build).

**Verificação:** `gitleaks git .` e `git grep` pelos literais — nenhuma ocorrência viva na árvore atual.

## 5. Fase 2 — Reescrita do histórico (repo ainda privado)

```bash
git filter-repo --path infra --invert-paths --replace-text ../replace-secrets.txt --force
git remote add origin git@github.com:Superard/anducore-dmc.git   # filter-repo remove o remote
git push --force origin --all
git push --force origin --tags
```

- [ ] Clonar em pasta limpa e validar: `go build ./...`, `.\tools\dev.ps1 check`, builds de `admin-web`.
- [ ] Confirmar via `gitleaks git <clone>` que nenhum literal sobreviveu em nenhum commit.
- [ ] Se algo escapou: repetir filter-repo até ficar limpo — **antes** de abrir.

## 6. Fase 3 — Código: licenciamento opcional e atualizações anônimas

Ordem de commits:

4. **`feat(server): torna o licenciamento comercial opcional e desligado por padrão`**
   - `internal/config/config.go`: novo campo `licensing_enabled` (default `false`) + env `DMC_LICENSING_ENABLED`.
   - `licensing.go`: quando desligado — `ensureLicenseAllowsApproval` retorna `nil`; `handleGetLicenseStatus` responde `activation_required=false`, `status="unmanaged"`; `handleActivateLicense`/`handleRenewLicense` retornam erro claro `licensing_disabled`.
   - `cmd/dmc-server/main.go`: `LicenseRenewalLoop` só inicia se habilitado.
   - `configs/dmc-server.example.json` e `packaging/linux/dmc-server.json.example` atualizados.
5. **`feat(admin): adapta o console para licenciamento desativado`**
   - Esconder item de menu "Licenciamento" quando `activation_required=false` e `status="unmanaged"`, ou transformar `LicensePage` em página informativa.
   - Remover avisos de tolerância/renovação quando desativado.
6. **`feat(server): consulta de atualização via manifesto estático, sem credencial`**
   - `server_updates.go`: substitui o endpoint `latest?os=…` por GET de um **manifesto único** (ex.: `updates.json`) contendo todos os artefatos; servidor filtra localmente por OS/arquitetura/versão e valida o `update_signature` existente. Não envia `Authorization`.
   - Nova config `update_manifest_url` (default apontando para o endpoint de transição — `portal.anducore.com` enquanto vivo, depois `*.github.io`) com override por env; `license_portal_url` permanece apenas para o modo licenciamento habilitado (D4).
   - Downloads de artefatos: URLs absolutas no manifesto apontando para GitHub Releases.
7. **`chore(updates): publica manifesto estático espelhando o catálogo no GitHub Pages`**
   - Arquivo JSON estático servido em `https://<user>.github.io/<repo>/updates/…` (e, durante a transição, também em `portal.anducore.com` via CNAME para Pages com os **mesmos paths**).
   - Nenhuma mudança no `portal-api` é necessária: ele só precisa continuar no ar até o cutover; depois o Pages assume os paths.
   - Downloads de agentes continuam servidos pelo próprio servidor DMC (`/agent-downloads/*`) — não dependem do portal.
8. **`docs(legal): versão AGPL do contrato exibido na instalação`**
   - Novo `contracts/legal/agpl-1.pt-BR.json` + `agpl-1.en.json` + `index.json`; versões `eula-beta-1` permanecem imutáveis.
   - O MSI embute automaticamente via `EulaRtfPath` no build (`build-windows-installers.ps1`) — regenerar RTF no próximo build.
   - `server-installation-notes.rtf`: revisar texto de boas-vindas.
9. **`test: cobre operação com licenciamento desativado`**
   - Aprovação de dispositivo sem licença; status `unmanaged`; loop desligado; update check anônimo.

**Verificação:** `.\tools\dev.ps1 check` verde; aprovação de dispositivo funciona sem ativação; update check funciona sem credencial.

## 7. Fase 4 — Documentação pública

Ordem de commits:

10. **`docs(adr): ADR 0008 — transição para código aberto sob AGPL-3.0`**
    Contexto, alternativas (Apache/BSL/permanecer fechado), decisão, consequências.
11. **`docs: reescreve AGENTS.md, ideia.md e especificacao-tecnica.md para o modelo aberto`**
    Remover "proprietário e fechado"/"sem Open Core"/"ativação obrigatória" como regras vigentes; registrar que permanecem como histórico via ADR.
12. **`docs: reescreve licenciamento.md como política de licença AGPL + trademark`**
    Modelo antigo vira seção histórica ou migra para `docs/licensing/licenciamento-comercial-historico.md`.
13. **`docs: CONTRIBUTING.md, SECURITY.md, TRADEMARK.md, CODE_OF_CONDUCT.md`**
    CONTRIBUTING exige DCO (`Signed-off-by`); SECURITY define canal privado de reporte de vulnerabilidades; TRADEMARK separa código AGPL da marca Anducore.
14. **`chore: adiciona LICENSE (AGPL-3.0) e NOTICE de dependências`**
    NOTICE gerado com `go-licenses report` + revisão dos `package.json`.
15. **`docs: reescreve README.md público`**
    Inglês, foco em: o que é, screenshot, instalação, build, licença, links.
16. **`docs: changelog e marcos — transição para código aberto`**
    Entrada no `CHANGELOG.md` (versão de transição) e em `marcos-alcancados.md`.

## 8. Fase 5 — Publicação

- [ ] Varredura final: `gitleaks git .`, revisão manual de `git log -p` nos primeiros commits.
- [ ] Tornar `github.com/Superard/anducore-dmc` público.
- [ ] Settings: descrição, topics (`rmm`, `device-management`, `remote-desktop`, `self-hosted`, `go`), Issues + Discussions, branch protection em `main`, private vulnerability reporting.
- [ ] Ativar **GitHub Pages** (`/docs` ou branch `gh-pages`): site do projeto, manifesto de updates e contratos estáticos.
- [ ] Criar Release pública da versão de transição com MSIs/DEBs + SHA-256 + manifestos `updatemeta` assinados.
- [ ] `www.anducore.com`/`anducore.com` passam a servir o site institucional/catálogo de produtos na HostGator (ou temporariamente o Pages do projeto até o site existir).
- [ ] Comunicado aos beta testers (ver Fase 6).

## 9. Fase 6 — Transição de infraestrutura e descomissionamento da VPS

Contexto: o parque instalado é pequeno (2 instalações hoje, no máximo ~5 ao fim da transição), o que permite confirmar a migração **individualmente**. Somente a autoatualização do *servidor* depende do portal — agentes são atualizados pelo próprio dmc-server (pacotes embutidos + manifesto assinado).

Sequência:

1. **Publicar a release de transição nos dois canais:** GitHub Releases **e** catálogo do portal atual. Instalações antigas consultam `portal.anducore.com`, recebem o aviso no dashboard e atualizam pelo fluxo de autoatualização assistida já existente.
2. **A versão de transição muda o default** de `update_manifest_url` para o endpoint GitHub (`*.github.io` ou GitHub Releases). Após o update, nenhuma consulta futura vai ao portal.
3. **Confirmar migração uma a uma:** com ≤5 instalações, verificar cada servidor na nova versão. Evidência objetiva: logs de acesso do portal (`server-updates/latest`, renovação de licença) zerando — o portal deixa de ser consultado.
4. **Desligamento do portal e da VPS** (após confirmação de todas):
   - Exportar/backup final do PostgreSQL do portal (custódia fora da VPS, conforme runbook de DR).
   - Excluir dados pessoais de contas conforme política LGPD (após aviso aos testers).
   - Encerrar serviços, terminar a VPS Contabo.
   - Reavaliar Paddle (já sandbox) e Postmark (encerrar se não houver outro uso).
5. **Destino do domínio (resolvido, D9):** `anducore.com` permanece registrado e hospeda o site institucional da Anducore na HostGator — catálogo de produtos da empresa, não apenas o DMC. O subdomínio `portal.anducore.com` é removido do DNS após o passo 4; nunca deixar o domínio expirar (risco de squatter em §2).

### 9.1 Cenário: abandonar o domínio próprio de vez

Tecnicamente viável hospedar **tudo** no GitHub (`superard.github.io/anducore-dmc` + Releases + Issues/Discussions), sem custo de hospedagem. Condições para ser limpo:

- Toda instalação ativa precisa estar na versão open source **antes** da expiração do domínio — não existe correção remota para instalados antigos.
- Aceitar o risco de squatter descrito em §2 (mitigável mantendo o registro barato, ou ignorando-o após prazo longo sem instalações antigas conhecidas).
- URLs públicas mudam para `*.github.io`; README, docs e defaults de config passam a usar o endereço GitHub.

Para o beta fechado atual (poucos testers), o caminho honesto é: comunicar prazo, distribuir a versão open source, confirmar migração de cada instalação, e só então deixar o domínio expirar — se essa for a decisão.

## 10. Ordem resumida de commits

```
C1  chore: move infraestrutura do portal para repositório privado
C2  docs: sanitiza dados sensíveis de infraestrutura em documentos
C3  chore: endurece .gitignore para artefatos locais
--- filter-repo + force-push (repo ainda privado) ---
C4  feat(server): torna o licenciamento comercial opcional e desligado por padrão
C5  feat(admin): adapta o console para licenciamento desativado
C6  feat(server): consulta de atualização via manifesto estático, sem credencial
C7  chore(updates): publica manifesto estático espelhando o catálogo no GitHub Pages
C8  docs(legal): versão AGPL do contrato exibido na instalação
C9  test: cobre operação com licenciamento desativado
C10 docs(adr): ADR 0008 — transição para código aberto sob AGPL-3.0
C11 docs: reescreve AGENTS.md, ideia.md e especificacao-tecnica.md para o modelo aberto
C12 docs: reescreve licenciamento.md como política AGPL + trademark
C13 docs: CONTRIBUTING.md, SECURITY.md, TRADEMARK.md, CODE_OF_CONDUCT.md
C14 chore: adiciona LICENSE (AGPL-3.0) e NOTICE de dependências
C15 docs: reescreve README.md público
C16 docs: changelog e marcos — transição para código aberto
--- tornar repo público + Release + comunicado ---
```
