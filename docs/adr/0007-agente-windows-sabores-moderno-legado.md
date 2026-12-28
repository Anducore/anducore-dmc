# ADR 0007 — Agente Windows em dois sabores de build: moderno e legado

Data: 2026-12-28
Status: aceito

## Contexto

Uma implantação remota via WinRM em **Windows Server 2012 R2** falhou com erro MSI 1603. A investigação (MsiInstaller 11920 → erro 1920 → SCM 7000 `%%193`) revelou que o Service Control Manager não conseguia carregar `dmc-agent.exe`: `ERROR_BAD_EXE_FORMAT` — "not a valid Win32 application".

A causa raiz é o toolchain: **desde o Go 1.21, o Go exige no mínimo Windows 10 / Windows Server 2016** e o linker marca o PE com versão de subsistema/OS 10.0, que o loader de NT 6.x rejeita antes de o processo nascer. O último toolchain Go com suporte a NT 6.x é o **Go 1.20**. Empiricamente confirmado: o binário atual declara `OSReq=10.0`; o binário compilado com Go 1.20.14 declara `OSReq=6.1` e é aceito pelo loader de 2012 R2.

Windows Server 2012 R2 está EOL desde outubro/2023 (ESU até outubro/2026), mas permanece em uso real em empresas — o mesmo vale para o 2008 R2 em menor escala. A homologação do build legado comprovou viabilidade técnica: o agente compilou com Go 1.20.14 mediante ~250 linhas de shims (`log/slog`→logger JSON local, `os.Root`→contenção por `EvalSymlinks`, `max()`→helper, `GetIfTable2Ex`→`GetIfTable2` via LazyDLL) e dependências pinadas em versões de fev/2024 (x/sys 0.17, x/crypto 0.19, x/image 0.15, protobuf 1.32).

## Alternativas consideradas

1. **Não suportar NT < 10.0**: zero custo, mas abandona um segmento real de clientes com servidores em EOL — justamente o perfil que mais se beneficia de gerenciamento centralizado.
2. **Gerenciamento agentless via WinRM** para máquinas legadas: arquiteturalmente limpo e sem toolchain congelada, mas é um produto novo (escopo grande) e não entrega a paridade funcional do agente (desktop remoto, transferência de arquivos, consentimento local). Permanece como opção de roadmap, não substituto.
3. **Fork comunitário do Go para NT 6.x** (`go-legacy-win7` e similares): manteria toolchain moderna, mas introduz dependência de supply chain não-oficial num produto proprietário de segurança.
4. **Duas codebases/agentes distintos**: maximiza divergência e custo de manutenção — a homologação mostrou que a incompatibilidade real é pequena e concentrada.
5. **Dois sabores de build da mesma codebase** (moderno: Go corrente; legado: Go 1.20 + shims + deps pinadas): um único código-fonte, dois artefatos MSI, divergência confinada a arquivos de compatibilidade.

## Decisão

Adotar a alternativa 5: **um codebase, dois sabores de build**.

1. **Dois MSIs por release Windows**: `Anducore-DMC-Agent-<versão>-x64.msi` (moderno, piso Windows 10/Server 2016) e `Anducore-DMC-Agent-<versão>-x64-legacy.msi` (legado, Go 1.20 pinado). Mesmo `UpgradeCode`: é o mesmo produto — uma máquina que migre de SO pode trocar de sabor por major upgrade normal.
2. **Domínio de atualização separado `windows/x64-legacy`**: agentes legados reportam `os_arch = x64-legacy` (injetado por `-X main.reportArch=x64-legacy` no build legado) e só recebem pacotes do domínio legado. A separação é obrigatória: um agente legado que baixe o binário moderno se autodestrói na atualização remota — o loader rejeita a imagem e o serviço não sobe.
3. **Implantação remota com detecção de SO**: antes de copiar/instalar, o fluxo consulta a versão de NT do alvo (WinRM: `[Environment]::OSVersion` + `Win32_OperatingSystem.Caption`; SMB/RPC: `ver` via serviço SCM + leitura por `C$`) e seleciona o sabor. Alvo NT < 10.0 sem pacote legado publicado falha com mensagem explicativa — fim do 1603 críptico. Detecção indisponível recai no pacote moderno (comportamento anterior, sem regressão).
4. **`LaunchCondition` no MSI moderno** (`Installed OR VersionNT64 >= 1000`): instalação manual em SO antigo falha com mensagem clara apontando o pacote legado, em vez do rollback 1920/1603.
5. **Matriz de features por sabor documentada**: o legado é "best effort com conjunto reduzido". Lacuna conhecida: terminal remoto via ConPTY (exige Windows 10 1809+/Server 2019). Demais lacunas serão levantadas na validação em campo contra 2012 R2 real e documentadas na especificação.
6. **Sunset do trilho legado atrelado ao ESU do 2012 R2** (outubro/2026): a decisão é revista nessa data; o trilho pode ser encerrado junto com o suporte estendido do SO.

## Consequências

Positivas:

- cobertura de frotas com Server 2012 R2 (e potencialmente 2008 R2, mesmo piso de toolchain) sem sacrificar a base moderna;
- implantação remota torna-se autoexplicativa: o erro deixa de ser um 1603 genérico para ser "este alvo requer o pacote legado";
- separação de domínio de atualização elimina a classe de falha "autoatualização entrega binário que o SO não carrega";
- divergência de código pequena e concentrada (~250 linhas de shims), mantida em arquivos de compatibilidade identificáveis.

Negativas e mitigações:

- **toolchain e dependências congeladas** (Go 1.20 EOL desde fev/2024; deps de fev/2024): superfície sem correções de segurança futuras — mitigado pelo sunset alinhado ao ESU e pela documentação explícita de que o sabor legado é transitório;
- **o shim de `os.Root` usa contenção por resolução-antes-do-acesso (TOCTOU)**, diferente do original por descritor — risco prático baixo em NTFS (criar symlink exige privilégio), registrado como diferença de comportamento;
- **manutenção do fork**: o `go.mod` raiz exige `go 1.26`, então o build legado precisa de módulo/cópia derivada com directive rebaixada — **implementado em `tools/legacy/`** (patch unificado + overlays + `go.mod` pinado, executado por `build-legacy-agent.ps1` e integrado a `tools/build-windows-installers.ps1` com `-SkipLegacyAgent` para opt-out);
- **matriz de teste cresce**: cada release precisa validar os dois sabores — mitigado restringindo o legado a um piso funcional documentado em vez de paridade total;
- **features dependentes de APIs Win10+** (ConPTY confirmado; demais a verificar em campo) ficam indisponíveis no legado — o servidor já rejeita features não suportadas por versão de agente, mesmo modelo aplicável.
