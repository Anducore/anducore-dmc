# DEVICE MANAGEMENT CENTER (DMC) — ESPECIFICAÇÃO TÉCNICA DETALHADA
**Versão 0.7 — Baseline técnica para revisão e aprovação**

> **Nota de transição (ADR 0008, 2026-12-30):** o DMC é open source sob AGPL-3.0. As seções sobre licenciamento comercial (em especial §14) e o componente "Portal comercial" descrevem o mecanismo opt-in preservado no código e o sistema descomissionado — não o modelo vigente. No modelo atual: licenciamento desativado por padrão (`licensing.enabled=false`), atualizações via manifesto estático assinado (`update_manifest_url`), sem ativação, conta comercial ou credencial de instalação.

Este documento consolida as decisões técnicas do Device Management Center (DMC). Ele complementa `docs/product/ideia.md` e `docs/licensing/licenciamento.md`. Nada aqui deve ser interpretado como implementação final antes da revisão e aprovação.

**Convenção de nomenclatura:** o nome comercial completo do produto é **Anducore DMC**, mas este documento técnico e os artefatos internos do projeto devem usar apenas **DMC** ou **Device Management Center**. A marca **Anducore** fica reservada ao nome comercial do produto e ao site oficial **www.anducore.com**.

---

## 1. Visão arquitetural

### 1.1 Componentes principais

O DMC será composto por:

1. **Servidor de administração self-hosted**
   - API administrativa.
   - Interface web.
   - Autenticação e autorização.
   - Gerenciamento de usuários, grupos e permissões.
   - Gerenciamento de dispositivos.
   - Gateway de comunicação com agentes.
   - Agendador de tarefas.
   - Serviço de métricas, histórico e alertas.
   - Serviço de transferência de arquivos.
   - Serviço de automação.
   - Serviço de atualização.
   - Serviço de backup/restauração.
   - Cliente de licenciamento.
   - Registro de auditoria.

2. **Agentes instalados nos dispositivos**
   - Serviço principal do agente.
   - Módulo de inventário.
   - Módulo de terminal/comandos.
   - Módulo de monitoramento.
   - Módulo de arquivos.
   - Módulo de administração do sistema operacional.
   - Módulo de atualização.
   - Módulos futuros de desktop remoto e plataforma mobile.

3. **Portal comercial e serviço de licenciamento** (histórico — descomissionado pelo ADR 0008; código preservado sob AGPL-3.0)
   - Contas comerciais.
   - Pagamentos e assinaturas.
   - Ativação de instalações.
   - Emissão, renovação e revogação de licenças.
   - Registro de migrações e bloqueios.

### 1.2 Características arquiteturais

- Software proprietário.
- Servidor self-hosted e single-tenant.
- Comunicação criptografada.
- Agentes iniciam conexões de saída para o servidor.
- Nenhum componente separado de relay será implementado na primeira versão.
- O servidor poderá operar em LAN, VPN ou ser publicado por HTTPS/reverse proxy.
- O tráfego de administração remota passará inicialmente pelo servidor do cliente.
- Arquitetura modular para permitir relay, alta disponibilidade, companion app e desktop remoto avançado no futuro.

### 1.3 Separação de responsabilidades

O servidor não deve implementar diretamente operações dependentes do sistema operacional. Ele envia comandos autorizados para módulos específicos do agente. Cada agente encapsula diferenças de plataforma e expõe capacidades ao servidor por meio de um protocolo versionado.

## 2. Stack tecnológica e decisões de arquitetura

As tecnologias abaixo são as decisões de implementação da primeira versão. Elas deixam de ser apenas alternativas em avaliação. Alterações futuras relevantes devem ser registradas em ADR (Architecture Decision Record) e refletidas neste documento.

### 2.1 Decisões principais

| Componente | Decisão | Motivo principal |
|---|---|---|
| Backend do servidor DMC | **Go**, em monólito modular | Concorrência, binários simples, baixo consumo, implantação multiplataforma e velocidade de desenvolvimento |
| Interface web administrativa | **TypeScript + React + Vite** | Ecossistema maduro, produtividade, testabilidade e ampla disponibilidade de mão de obra |
| Estilo/componentes web | **Tailwind CSS + Radix UI/shadcn/ui** | Componentes acessíveis, composição flexível e controle visual sem depender de framework pesado |
| Banco de dados inicial | **SQLite embutido em modo WAL** | Instalação self-hosted simples, backup consistente e ausência de serviço externo obrigatório |
| Banco para escala futura | **PostgreSQL 16+** como perfil de instalação grande | Concorrência, particionamento, operação corporativa e crescimento de métricas |
| Agente desktop Windows/Linux | **Go** no núcleo + helpers nativos isolados | Compartilhar lógica de rede, segurança, inventário e atualização sem reescrever o agente por plataforma |
| Helpers de captura/desktop remoto | **Rust ou C++**, conforme API de cada sistema operacional | Isolar código de baixo nível e sensível a desempenho sem comprometer o núcleo do agente |
| Agente macOS futuro | Núcleo Go + helper nativo **Swift** | ScreenCaptureKit, permissões e integração macOS exigem APIs nativas |
| Agente Android futuro | **Kotlin** | Melhor integração com Android, Android Enterprise e ciclo de vida da plataforma |
| Componentes iOS/iPadOS futuros | **Swift** | Integração legítima com APIs Apple e MDM |
| Portal comercial | **Go + TypeScript/React + PostgreSQL** | Reutilizar stack principal e separar corretamente o serviço comercial do servidor self-hosted |
| Infraestrutura inicial do portal | **VPS Oracle Cloud ARM64 controlada pela Anducore**, com Ubuntu 24.04, Docker Compose e Caddy; Ansible como automação pendente | Evitar limitações de entrada da rede residencial e reduzir custo inicial sem impedir migração futura para AWS/cloud gerenciada quando houver maturidade e escala |
| Companion app (planejado na 0.9.x) | Preferencialmente **Tauri** | Reutilizar interface web, produzir instaladores pequenos e acessar APIs locais quando necessário |

### 2.2 Backend do servidor DMC

O backend será implementado como **monólito modular**. Não haverá microsserviços obrigatórios na primeira versão. Essa decisão reduz complexidade operacional para instalações self-hosted e facilita backup, atualização e suporte.

Decisões de implementação:

- HTTP server em Go, usando `net/http` com roteador **chi**.
- API administrativa REST/JSON versionada em `/api/v1` e documentada por OpenAPI.
- WebSocket seguro para eventos em tempo real da interface e para o canal persistente dos agentes.
- Migrações de banco com **Goose**.
- Acesso a dados com **sqlc**, mantendo SQL explícito e type-safe.
- Jobs, agendamentos e filas internas persistidos no próprio banco na primeira versão.
- Nenhum Redis, RabbitMQ, Kafka ou serviço externo será obrigatório para instalação pequena/média.
- Serviços internos separados por módulos e interfaces, não necessariamente por processos.

A arquitetura interna deve isolar persistência, licenciamento, auditoria, autenticação, autorização, agentes, automação, arquivos, métricas e atualizações. Isso permitirá extrair componentes no futuro caso alta disponibilidade ou escala horizontal seja implementada.

### 2.3 Interface web administrativa

A interface será uma SPA em TypeScript.

Stack definida:

- React;
- Vite;
- TypeScript strict mode;
- Tailwind CSS;
- Radix UI/shadcn/ui para componentes acessíveis;
- TanStack Query para dados assíncronos;
- TanStack Table para listas densas de dispositivos, eventos e execuções;
- Vitest para testes unitários/componentes;
- Playwright para testes end-to-end.

A interface deve ser construída com internacionalização desde o início. Português e inglês devem ser os idiomas iniciais, sendo português o idioma prioritário de documentação e inglês necessário para alcance comercial internacional.

Preferências de idioma e aparência são individuais por usuário e persistidas no servidor, separadas das configurações gerais da instalação. A interface administrativa deve permitir português (Brasil) ou inglês e tema claro, escuro ou acompanhamento do sistema operacional.

A lista de dispositivos deve permitir ordenação por qualquer coluna de dados exibida, usando o nome como ordenação padrão. Ao acessar um dispositivo, a interface deve abrir uma nova guia do navegador com uma área de trabalho dedicada àquele dispositivo, permitindo administrar vários dispositivos simultaneamente. Essa área dedicada possui uma barra superior com o nome/estado do dispositivo e botões de recursos remotos, uma faixa de guias internas e a área de conteúdo do recurso ativo. Monitor de recursos, terminal remoto, explorador de arquivos, comandos e futuros recursos — incluindo controle remoto completo — devem ser apresentados nesse mesmo modelo. Cada recurso aberto vira uma guia interna com nome/ícone e botão de fechar; clicar novamente no botão de um recurso já aberto apenas ativa sua guia, sem duplicá-lo. As guias permanecem montadas ao alternar entre elas para não interromper sessões ou estados operacionais. Ao abrir o dispositivo, o Monitor de recursos é iniciado como guia padrão. Recursos indisponíveis para a plataforma, versão do agente ou estado online/offline devem ser claramente desabilitados com motivo visível.

### 2.4 Agentes desktop

O núcleo dos agentes Windows e Linux será implementado em Go. O núcleo concentrará:

- conexão com o servidor;
- autenticação e rotação de credenciais;
- enrollment;
- inventário;
- execução de comandos;
- transferência de arquivos;
- monitoramento;
- atualização;
- auditoria local;
- orquestração de módulos.

As operações dependentes de baixo nível serão isoladas em módulos/helpers por sistema operacional. Novos helpers nativos serão escritos preferencialmente em **Rust**. C++ poderá ser usado somente quando uma API, driver ou biblioteca específica da plataforma exigir, especialmente para captura de tela, injeção de input, codificação de vídeo e integração com sessões interativas.

Diretrizes específicas:

- Windows: serviço Windows, integração com sessão interativa por helper separado, ConPTY para terminal e APIs nativas para serviços/processos/inventário.
- Linux: daemon systemd, PTY para terminal, integração com systemd/DBus quando aplicável, X11/Wayland tratados por módulos separados.
- macOS futuro: núcleo compartilhado sempre que possível, com helper Swift para ScreenCaptureKit, Accessibility, permissões e APIs Apple.
- Android futuro: implementação nativa Kotlin, sem tentar forçar arquitetura de desktop.
- iOS/iPadOS futuro: implementação Swift limitada às APIs legítimas e MDM.

### 2.5 Banco de dados e armazenamento

A primeira versão usará **SQLite embutido em modo WAL** como banco padrão.

Configurações obrigatórias:

- `journal_mode=WAL`;
- `foreign_keys=ON`;
- `busy_timeout` configurado;
- `synchronous=NORMAL`;
- backups pelo mecanismo online/cópia consistente do SQLite;
- verificação periódica de integridade;
- migrações versionadas e transacionais sempre que possível.

Essa decisão prioriza facilidade de instalação e recuperação. O desenho de persistência deverá evitar acoplamento desnecessário a recursos exclusivos do SQLite. Repositórios e consultas devem ser organizados para permitir introdução de PostgreSQL sem reescrever as regras de negócio.

O PostgreSQL 16+ será o perfil selecionado para instalações grandes ou de maior concorrência. A implementação desse perfil deve ocorrer antes de ampliar oficialmente o suporte para ambientes acima da faixa média inicialmente validada. SQLite continuará adequado para instalações pequenas e médias dentro dos limites testados.

Não haverá suporte a múltiplos bancos genéricos. O suporte será limitado a SQLite e, posteriormente, PostgreSQL.

### 2.6 Observabilidade técnica

- Logs estruturados em JSON.
- Níveis configuráveis.
- Correlação por request/session/job/device quando aplicável.
- Métricas internas expostas apenas localmente ou mediante autenticação.
- Exportação OpenTelemetry/Prometheus como expansão futura, não requisito do MVP.

### 2.7 Pacotes e distribuição

Formatos iniciais definidos:

- Servidor Windows: instalador MSI e Windows Service.
- Agente Windows: instalador MSI e Windows Service; a implementação atual é Windows x64, enquanto uma variante nativa Windows ARM64 permanece planejada como expansão futura, exigindo build, MSI, catálogo, atualização remota e validação próprios.
- Servidor Linux Ubuntu/Debian: pacote DEB e unidade systemd.
- Agente Linux Ubuntu/Debian: pacote DEB e unidade systemd.
- macOS futuro: PKG assinado e notarizado.
- Android futuro: distribuição compatível com Android Enterprise/MDM e/ou pacote direto conforme capacidades exigidas.

Implementação inicial do servidor Linux na versão 0.2.7: o build operacional passa a gerar DEBs `amd64`/`arm64` com binário Go estático, console web compilado, pacotes/manifestos compatíveis de atualização dos agentes Windows/Linux, unidade systemd, usuário de sistema dedicado `dmc-server`, configuração preservada em `/etc/dmc-server/dmc-server.json` e dados em `/var/lib/dmc-server`. O alvo operacional inicial é Ubuntu Server 22.04/24.04 com systemd; o artefato `amd64` é a plataforma Linux principal, enquanto `arm64` é distribuído para ambientes ARM64 validados/controlados. A versão 0.2.8 adiciona helper systemd root sob demanda para atualização assistida assinada em Linux `amd64`/`arm64`, após confirmação do administrador; servidores 0.2.7 precisam de uma migração manual inicial para receber esse helper. Detalhes operacionais em `docs/runbooks/instalacao-servidor-linux.md`.

Imagens Docker/Podman poderão ser oferecidas futuramente como conveniência, mas não serão o método obrigatório nem o único método de instalação.

Os instaladores de agente deverão suportar instalação silenciosa/não interativa, recebendo os dados de autorregistro por parâmetros de linha de comando ou por arquivo de configuração acompanhando o instalador. Os dados aceitos deverão incluir, no mínimo, endereço do servidor, fingerprint/identidade esperada do servidor e código ou bundle de ativação. Arquivos de configuração contendo códigos de ativação devem ter permissões restritas, não devem ser registrados em logs e devem ser removidos ou protegidos após a instalação conforme a política da plataforma.

### 2.8 Architecture Decision Records

Toda alteração de stack, protocolo, banco de dados, criptografia, empacotamento ou modelo operacional relevante deve ser registrada em ADR. O ADR deve conter contexto, alternativas, decisão, consequências e data. Os registros ficam em `docs/adr/`; o ADR 0001 documenta a decisão do teste de velocidade pelo canal autenticado agente–servidor.

## 3. Fases técnicas de implementação

As fases abaixo descrevem dependências técnicas estruturais. A priorização executiva por versões-alvo e os critérios de saída de releases estão em `docs/project/roadmap-executivo.md`; mudanças relevantes de sequência devem ser refletidas em ambos os documentos.

### Fase 1 — Base operacional

- Servidor Linux/Windows.
- Interface web inicial.
- Autenticação local + MFA.
- RBAC básico.
- Ativação de licença.
- Enrollment de agentes Windows/Linux.
- Instalação silenciosa do agente com autorregistro e aprovação administrativa obrigatória antes do gerenciamento.
- Inventário e status.
- Terminal remoto.
- Monitoramento básico.
- Execução de comandos.
- Auditoria.
- Backup criptografado.
- Atualizações assinadas.

Incrementos planejados de consolidação da base, sem depender do desktop remoto:

- área de perfil do usuário local, alteração da própria senha, e-mail e recuperação de senha quando houver SMTP confiável — implementados na versão 0.2.0;
- downloads de pacotes de agente no servidor local e geração auditada de script CMD pré-configurado para instalação Windows — implementados na versão 0.2.0;
- exibição controlada de códigos de ativação válidos com hash de verificação e cópia reversível cifrada — implementada na versão 0.2.0;
- arquitetura de internacionalização com preferência persistente de idioma e catálogo inglês progressivo — implementação inicial na versão 0.2.0, com evolução pendente para fonte/fallback integralmente em inglês conforme a política definitiva.

### Fase 2 — Operações de TI

- Transferência de arquivos agente-agente.
- Serviços/processos.
- Inventário de software.
- Automação e scripts.
- Dashboards e alertas.
- API pública inicial.
- Grupos dinâmicos/tags.
- Melhorias do explorador de arquivos — árvore hierárquica, painel de arquivos sem pastas, exclusão recursiva confirmada/cancelável, seleção múltipla Ctrl/Shift, upload/download navegador-agente, retomada parcial, políticas de diretórios, concessões por papel/dispositivo/caminho e fidelidade de cópia — implementadas e empacotadas nas versões 0.2.4/0.2.5.
- Análise visual sob demanda de uso de disco implementada e empacotada na versão 0.2.6.
- Métricas de GPU/memória de GPU e detecção de NPU implementadas na versão 0.2.11, dentro das limitações de exposição de cada sistema operacional.
- Teste de velocidade dispositivo–servidor implementado na versão 0.2.13; teste de velocidade de internet está suspenso por decisão de produto desde 2026-12-15 e não entra no ciclo atual.
- Anotações do dispositivo implementadas na versão 0.2.9, persistidas somente no servidor e sem interação com o agente.
- Informações de usuários/sessões implementadas na versão 0.2.10 para Windows e Linux, com último usuário na lista de dispositivos e retrato de sessões no Monitor de recursos.
- Inventário ampliado de hardware interno/externo implementado na versão 0.2.14 para Windows e Linux, dentro das fontes expostas por cada plataforma.
- Programas de inicialização e eventos do sistema.
- Bloqueio/desbloqueio remoto básico do uso do dispositivo dentro dos mecanismos legítimos da plataforma.

### Fase 3 — Desktop remoto

- Visualização e controle gráfico pelo navegador.
- Seleção de monitor individual e opção de exibir todos os monitores, com mapeamento correto de coordenadas/escala antes da conclusão do controle.
- Qualidade adaptativa.
- Modo explícito somente visualização como proteção contra interação acidental, com separação progressiva das permissões de visualizar e controlar.
- Áudio do sistema remoto quando suportado, distinto da chamada de voz técnico–usuário.
- Indicadores e consentimento de sessão.
- Política de acesso unattended para dispositivos sem usuário local antes da liberação estável.
- Controles de privacidade/plataforma: bloqueio temporário de input local e cortina opaca de privacidade com mensagem persistente de sessão quando suportados.
- Integração alternativa com RDP em sistemas compatíveis.
- Incrementos posteriores à base estável: chat técnico–usuário, chamada de áudio, chamada de vídeo e mosaico periódico de telas.

### Fase 4 — macOS

- Agente macOS.
- Capacidades equivalentes às permitidas pelo sistema.

### Fase 5 — Mobile

- Android Enterprise/capacidades permitidas.
- iOS/iPadOS limitado às APIs legítimas e MDM futuro.

### Fase 6 — Expansões

- Companion app desktop opcional — antecipado por decisão do mantenedor (2026-12-29) para o item final da release 0.9.x do roadmap executivo; ver seção 13.5.
- Gamepad/streaming avançado.
- Relay/NAT traversal.
- Alta disponibilidade.
- IA e integrações avançadas.

## 4. Matriz de capacidades por sistema operacional

Legenda:

- **P1** — planejado para a Etapa/Fase 1.
- **P2** — planejado para a Etapa/Fase 2.
- **P3** — planejado para a Etapa/Fase 3.
- **P4** — planejado para a Etapa/Fase 4.
- **P5** — planejado para a Etapa/Fase 5.
- **F** — futuro, sem fase definida.
- **L** — limitado ou dependente de permissões/edição/configuração do sistema.
- **N** — não planejado ou normalmente não suportado pela plataforma.

| Capacidade | Windows | Linux | macOS | Android | iOS/iPadOS |
|---|---:|---:|---:|---:|---:|
| Instalação como serviço persistente | P1 | P1 | P4 | L/P5 | L/P5 |
| Enrollment por código | P1 | P1 | P4 | P5 | P5 |
| Inventário de hardware/OS | P1 | P1 | P4 | P5/L | P5/L |
| Status online/offline | P1 | P1 | P4 | P5 | P5 |
| Terminal remoto | P1 | P1 | P4 | N | N |
| Execução de comandos/scripts | P1 | P1 | P4 | L/P5, apenas ações permitidas | L/P5, extremamente limitado |
| Monitoramento CPU/RAM/disco/rede | P1 | P1 | P4 | L/P5 | L/P5 |
| Monitoramento GPU/memória de GPU/NPU | P2/L | P2/L | P4/L | L/P5 | L/P5 |
| Endereços IPv4/IPv6 por interface | P1 | P1 | P4 | L/P5 | L/P5 |
| Usuários/sessões logadas | P2 | P2/L | P4/L | L | N/L |
| Tempo ligado/data-hora do último boot | P2 | P2 | P4 | L/P5 | L/P5 |
| Tipo de armazenamento por dispositivo (HDD/SSD/NVMe/eMMC) | P2/L | P2/L | P4/L | L/P5 | L/P5 |
| Telas conectadas: resolução e taxa de atualização | P2/L | P2/L | P4/L | L | L |
| Testes de velocidade sob demanda | P2 | P2 | P4/L | L/F | L/F |
| Análise visual de uso de disco | P2/L | P2/L | P4/L | N/L | N/L |
| Processos: visualizar/gerenciar | P1/P2 | P1/P2 | P4 | L | N |
| Serviços do sistema | P2 | P2 | P4/L | N | N |
| Inventário de software | P2 | P2 | P4 | L/P5 | L/P5/MDM |
| Inventário ampliado de hardware interno/externo | P2/L | P2/L | P4/L | L/P5 | L/P5/MDM |
| Programas de inicialização | P2/L | P2/L | P4/L | L/Device Owner | N/L |
| Configurações do dispositivo: energia, rede/IP, data/hora e áudio | F/L | F/L | F/L | L/F | L/F |
| Monitor de área de transferência | F/L | F/L | F/L | L/F | N/L |
| Eventos do sistema/Event Viewer/journald | P2 | P2 | P4/L | L/P5 | N/L |
| Bloqueio/desbloqueio básico de uso | P2/L | P2/L | P4/L | L/MDM | L/MDM |
| Reiniciar/desligar | P1/P2 | P1/P2 | P4 | L/Device Owner | L/MDM |
| Transferência de arquivos | P2 | P2 | P4 | L/P5 | L, sandbox apenas |
| Explorador duplo agente-agente | P2 | P2 | P4 | L/P5 | L |
| Desktop remoto: visualizar | P3 | P3/L | P4/L | L/F | L/F, geralmente iniciado pelo usuário |
| Desktop remoto: controlar | P3 | P3/L | P4/L | L/F | N/L, não irrestrito |
| Múltiplos monitores | P3 | P3/L | P4/L | N/A | N/A |
| Seleção de sessão gráfica/multissessão | P3/L | P3/L | P4/L | N/L | N/L |
| Fidelidade de mouse destro/canhoto | P3/L | P3/L | P4/L | N/A | N/A |
| Áudio remoto | P3/L | P3/L | P4/L | F/L | N/L |
| Chat na sessão remota | P3 | P3/L | P4/L | L/F | L/F |
| Chamada de áudio técnico–usuário | P3/L | P3/L | P4/L | L/F | L/F |
| Chamada de vídeo técnico–usuário | P3/L | P3/L | P4/L | L/F | L/F |
| Bloqueio temporário de input local | P3/L | P3/L | P4/L | L/F | N/L |
| Mensagem persistente de sessão/privacidade | P3/L | P3/L | P4/L | L/F | N/L |
| Integração alternativa RDP | P3/L | P3/L | N/L | N/L | N/L |
| Mosaico periódico de telas | P3/L | P3/L | P4/L | N/L | N/L |
| Gamepad remoto | F/L | F/L | F/L | F/L | N/L |
| Acesso unattended | P3 | P3/L | P4/L | L/Device Owner | N/L |
| Políticas corporativas/MDM | F/L | F/L | F/L | P5/F | P5/F/MDM |
| Localização do dispositivo | L/F | L/F | L/F | L/F | L/F |
| Execução permanente em segundo plano | Sim | Sim | Sim/L | Limitado | Muito limitado |

A guia unificada **Configurações do Dispositivo** e o **Monitor de Área de Transferência** são expansões futuras de baixa prioridade, posicionadas no fim da fila executiva. Antes da implementação será necessário detalhar controles por plataforma, permissões granulares, consentimento/indicação aplicáveis, auditoria e retenção. O conteúdo da área de transferência é potencialmente sensível e não deve ser coletado continuamente por padrão. O agente Windows ARM64 também é expansão futura de plataforma; suporte nativo exigirá validação em hardware ARM64 real e não deve ser presumido a partir do pacote Windows x64 atual.

### 4.1 Observações de plataforma

#### Windows

- Operações administrativas podem exigir serviço com privilégios elevados.
- Captura de tela e injeção de input normalmente exigem componente na sessão interativa.
- UAC, desktop seguro e Ctrl+Alt+Del possuem restrições específicas.
- Hosts Windows Server com Remote Desktop Services/Terminal Server podem manter múltiplas sessões gráficas simultâneas; a sessão 0 de serviços não é uma sessão interativa controlável e a seleção de sessão dependerá de APIs legítimas de sessão, permissões e isolamento correto.
- PowerShell/CMD podem ser suportados por ConPTY.

#### Linux

- Distribuições e init systems variam; inicialmente o suporte deve focar systemd.
- X11 e Wayland possuem modelos diferentes de captura/input.
- Wayland pode exigir portals, permissões do usuário ou integração específica do compositor.
- Nem toda distribuição permitirá acesso unattended completo sem configuração adicional.

#### macOS

- Captura de tela, acessibilidade e controle exigem consentimento explícito do usuário nas configurações de privacidade.
- Distribuição fora da App Store pode exigir assinatura de desenvolvedor e notarização.
- Algumas ações podem exigir perfis de configuração/MDM.

#### Android

- Capacidades avançadas dependem de Android Enterprise, Device Owner, Accessibility Service ou privilégios de sistema.
- Acesso a arquivos é limitado por scoped storage.
- Execução em segundo plano é limitada por versão/fabricante.
- Controle remoto completo não deve ser prometido para dispositivos não corporativos.

#### iOS/iPadOS

- Não há modelo legítimo de agente desktop equivalente.
- Não há terminal irrestrito, acesso completo a arquivos ou controle remoto completo para aplicativos comuns.
- Gerenciamento corporativo normalmente exige MDM e perfis aprovados.
- Compartilhamento de tela, quando possível, tende a exigir início/consentimento do usuário local.

## 5. Comunicação e conectividade

### 5.1 Modelo inicial

- Agentes conectam-se ao servidor por conexões de saída.
- Não será necessário abrir portas de entrada nos dispositivos administrados.
- O cliente deverá garantir que os agentes consigam alcançar o servidor.
- O servidor poderá ser acessado por endereço interno, DNS público, VPN ou reverse proxy.
- A interface web e o gateway de agentes poderão compartilhar o endpoint HTTPS ou ser separados por configuração.

### 5.2 Modelo de confiança e criptografia

Na arquitetura inicial, o servidor self-hosted será o ponto de confiança e de aplicação de políticas da instalação. Isso significa:

- navegador e servidor comunicam-se por TLS;
- agentes e servidor comunicam-se por canal criptografado e autenticado;
- o servidor poderá terminar essas conexões para autenticar, autorizar, registrar e rotear operações;
- criptografia ponta a ponta entre navegador e agente não será requisito da primeira versão;
- como o servidor pertence à infraestrutura do próprio cliente, esse modelo é compatível com a proposta self-hosted, mas exige proteção rigorosa do servidor, de seu banco de dados e de seus backups.

Essa decisão poderá ser reavaliada futuramente para recursos específicos, mas mudar o modelo de confiança impactaria auditoria, automação, transferência de arquivos e recuperação operacional.

### 5.3 Protocolos e formatos definidos

As decisões de protocolo para a primeira versão são:

| Canal | Protocolo/formato |
|---|---|
| Interface administrativa | HTTPS + REST/JSON versionado em `/api/v1` |
| Eventos em tempo real da interface | WebSocket seguro (WSS) com mensagens JSON |
| Canal persistente agente-servidor | WSS com mensagens binárias **Protocol Buffers** versionadas |
| Terminal interativo | streams lógicos multiplexados sobre o canal WSS do agente |
| Transferência de arquivos | HTTPS/WSS autenticado com chunks, retomada e hashes SHA-256 |
| API de licenciamento | HTTPS + REST/JSON, tokens JWS/JWT assinados |
| Desktop remoto na Fase 3 | **WebRTC** como arquitetura principal, detalhada na seção 13 |

Regras do protocolo de agentes:

- os schemas `.proto` serão versionados e revisados por compatibilidade;
- campos novos devem ser adicionados de forma compatível;
- campos removidos não poderão ser reutilizados;
- o canal WSS suportará múltiplos streams lógicos por meio de identificadores de stream;
- cada mensagem conterá tipo, versão, correlação e sequência quando necessário;
- comandos interativos deverão suportar cancelamento, timeout e controle de fluxo;
- payloads grandes não deverão trafegar como mensagens únicas no canal de controle;
- o protocolo deve permitir detectar mensagens fora de ordem, duplicadas ou incompletas.

gRPC não será o protocolo principal entre agente e servidor na primeira versão porque o canal persistente bidirecional e os streams interativos são mais simples de controlar diretamente sobre WSS. REST/JSON continuará sendo usado para operações administrativas e de licenciamento, onde simplicidade e interoperabilidade são mais importantes.

Implementação de presença consolidada na versão 0.2.29: agentes aprovados enviam heartbeat pelo canal autenticado a cada 20 segundos e o servidor abandona a leitura de uma sessão sem mensagens após 75 segundos. Como o estado persistido no SQLite pode sobreviver a queda de energia ou encerramento abrupto do processo, a inicialização do servidor reconcilia todos os dispositivos persistidos como `online` para `offline` antes de aceitar conexões; agentes realmente ativos voltam a `online` no primeiro heartbeat após reconectar. No encerramento controlado, o servidor fecha explicitamente as sessões websocket de agentes e aguarda sua finalização por até cinco segundos para gravar a transição offline. A mesma reconciliação é aplicada após importação de backup, porque o banco restaurado pode conter presença obsoleta do momento da exportação.

### 5.4 Ausência de relay na primeira versão

Não haverá componente separado de relay nem tentativa de NAT traversal ponto a ponto na primeira versão. Isso significa que:

- o servidor deve ser alcançável pelos agentes;
- se os dispositivos estiverem fora da rede local, o cliente deverá publicar o endpoint do servidor de forma segura ou usar VPN;
- o servidor ainda medeia o tráfego entre navegador e agentes, mas não existe uma camada independente de relay/STUN/TURN;
- quando o desktop remoto for implementado, a função necessária de gateway de mídia será integrada ao servidor conforme a seção 13; relay independente e NAT traversal mais amplo continuam fora do escopo inicial.

### 5.5 Requisitos de rede do servidor

Requisitos definidos:

- DNS válido e estável.
- Certificado TLS válido.
- HTTPS em TCP 443 preferencialmente.
- Porta adicional opcional/documentada para agentes, se separada.
- Saída HTTPS TCP 443 para o serviço de licenciamento.
- Acesso NTP ou sincronização confiável de relógio.
- Reverse proxy opcional, desde que preserve timeouts e WebSocket.

## 6. Identidade, enrollment e autenticação de agentes

### 6.1 Identidade do servidor

- O servidor gera um par de chaves **Ed25519** na instalação.
- O fingerprint público será representado por SHA-256 da chave pública em formato textual seguro.
- A chave privada deve ser protegida em repouso por mecanismo adequado do sistema operacional e permissões restritas.
- A identidade deve ser incluída no backup criptografado para permitir migração sem re-registrar todos os agentes.
- Mudança de identidade sem migração legítima deve invalidar confiança anterior e exigir reenrollment.

### 6.2 Identidade do agente

Cada agente possuirá:

- identificador lógico de dispositivo gerado pelo servidor;
- par de chaves **Ed25519** gerado localmente durante o enrollment;
- fingerprint SHA-256 da chave pública;
- metadados de plataforma, versão e capacidades;
- estado de revogação;
- credenciais de sessão de curta duração emitidas após autenticação.

A identidade não dependerá exclusivamente de hostname, MAC address, serial de hardware ou endereço IP. Esses dados poderão ser usados apenas como sinais auxiliares de detecção de duplicidade.

### 6.3 Enrollment

O enrollment usará código de ativação de uso controlado. O uso único continuará sendo o padrão, mas códigos reutilizáveis com quantidade máxima de usos poderão ser emitidos para implantação silenciosa em lote.

Formato e política:

- entropia mínima de 128 bits antes da codificação;
- codificação em Base32 estilo Crockford, sem caracteres ambíguos e com agrupamento legível;
- validade padrão de 60 minutos;
- validade máxima configurável de 7 dias;
- quantidade máxima de usos configurável, com uso único como padrão;
- cada autorregistro bem-sucedido consumirá permanentemente um uso, sem restauração automática se o dispositivo pendente for removido;
- revogável antes do uso;
- escopo opcional de grupo/perfil inicial;
- rate limiting e proteção contra enumeração;
- registro de criação, uso, expiração e revogação em auditoria.

O servidor deverá oferecer um pacote/bundle de ativação contendo endereço do servidor, código e fingerprint do servidor, além de permitir entrada manual quando necessário. Isso evita confiança cega em servidores autoassinados ou endereços digitados incorretamente.

#### Recuperação controlada de códigos válidos e artefatos de instalação

A implementação inicial persiste códigos de enrollment apenas como hash, o que é adequado para verificação, mas torna impossível recuperar retroativamente um código já emitido. Para atender ao requisito de exibição posterior de códigos ainda válidos, a evolução planejada deverá manter o hash como mecanismo de verificação e adicionar uma cópia reversível cifrada do código, protegida por chave do servidor e associada ao mesmo ciclo de vida do registro.

Requisitos dessa evolução:

- somente códigos criados ou reemitidos após a mudança poderão ser exibidos; códigos legados existentes apenas como hash permanecerão irrecuperáveis;
- a interface poderá revelar apenas códigos não expirados, não revogados e com usos restantes;
- revelar, copiar ou baixar artefato contendo código exigirá permissão específica e step-up authentication conforme política, além de registro em auditoria com usuário, código/registro afetado e origem;
- o valor completo não deve aparecer em logs, auditoria, URLs ou telemetria;
- códigos reutilizáveis devem exibir limite, usos consumidos e validade para reduzir a necessidade de compartilhamento inseguro;
- o servidor local deverá permitir download autenticado dos pacotes de agente disponíveis para as plataformas suportadas, com versão, arquitetura, hash e instruções de verificação;
- para Windows, o servidor poderá gerar um arquivo CMD pré-configurado contendo endereço do servidor, fingerprint e código de ativação escolhido, destinado a ficar na mesma pasta do MSI do agente; esse arquivo é sensível, deve ser gerado sob confirmação explícita e nunca deve ser transmitido ou armazenado fora do controle do administrador;
- artefatos pré-configurados não eliminam a exigência de aprovação manual de autorregistros silenciosos.

Implementação inicial da recuperação controlada na versão 0.2.0: novos códigos recebem `code_ciphertext` protegido por XChaCha20-Poly1305 além do hash irreversível usado no enrollment. Somente administradores podem revelar códigos ainda utilizáveis, mediante senha atual e TOTP quando habilitado; tentativas e exibições são auditadas sem o valor em claro. Códigos anteriores à migração não possuem cópia reversível e continuam irrecuperáveis. A interface de implantação também passa a listar os pacotes locais MSI/DEB e a gerar CMD Windows com código dedicado, URL do servidor, validação SHA-256 e propriedades MSI de autorregistro; o arquivo é sensível, gerado por ação autenticada/auditada e enviado com cache proibido.

#### Instalação silenciosa e autorização pendente

A instalação silenciosa do agente poderá receber os dados do bundle de ativação por parâmetros do instalador ou por arquivo de configuração. Quando uma instalação silenciosa solicitar autorregistro no servidor, o dispositivo deverá ser criado com estado **aguardando autorização** e associado a um grupo temporário reservado do sistema, distinto do grupo `DEFAULT` e dos grupos operacionais definidos pelo cliente. O identificador interno desse grupo será `PENDING_APPROVAL`; o nome exibido poderá ser localizado como “Aguardando autorização”.

Regras obrigatórias para esse grupo temporário:

- o dispositivo poderá ser visualizado na fila/grupo de autorização, mas não será considerado dispositivo administrado;
- o agente poderá comunicar-se apenas para manter o estado do autorregistro, apresentar metadados mínimos de identificação e receber a decisão de aprovação ou remoção;
- enquanto estiver aguardando autorização, o dispositivo não poderá receber comandos, terminal, scripts, automações, transferência de arquivos, inventário completo, desktop remoto, atualizações operacionais ou qualquer outra ação administrativa;
- o grupo inicial/perfil informado no código de ativação será tratado apenas como destino pretendido e aplicado depois da aprovação;
- um usuário com permissão específica deverá aprovar o dispositivo como administrado ou removê-lo/rejeitá-lo;
- na aprovação, o servidor validará a capacidade licenciada disponível antes de ativar o dispositivo; se não houver capacidade, a aprovação deverá falhar com erro claro;
- após aprovação, o dispositivo passará a contar para o licenciamento e será movido para o grupo `DEFAULT` ou para o grupo/perfil autorizado;
- na remoção/rejeição, as credenciais associadas serão revogadas e o registro temporário será removido, preservando apenas o evento de auditoria; o uso já consumido do código de ativação não será restaurado automaticamente;
- dispositivos pendentes não contarão como ocupantes de licença;
- como não consomem licença, registros pendentes deverão estar sujeitos a limites de taxa, retenção, expiração e/ou limpeza configurável para evitar acúmulo abusivo ou negação de serviço.

A aprovação pendente aplica-se a novos autorregistros. Uma reinstalação vinculada a um dispositivo administrado existente não cria um novo cadastro nem consome capacidade adicional; por já representar a substituição autorizada de um dispositivo previamente aprovado, poderá ser concluída sem nova aprovação manual, salvo se uma política configurável da instalação exigir revisão adicional.

Fluxo definido:

1. Administrador gera código/bundle de ativação no servidor.
2. O instalador do agente recebe endereço do servidor, fingerprint e código, manualmente ou por parâmetros/arquivo de configuração na instalação silenciosa.
3. O agente valida TLS e o fingerprint/identidade do servidor.
4. O servidor valida o código e o escopo. Em enrollment interativo/imediato, também valida a capacidade licenciada; em autorregistro silencioso, a validação de capacidade é adiada até a aprovação administrativa.
5. O agente gera seu par de chaves Ed25519.
6. O agente envia chave pública e metadados mínimos.
7. O servidor registra o dispositivo como ativo/administrado ou como aguardando autorização, conforme o modo de enrollment, e emite credenciais/configuração inicial restritas ao estado registrado.
8. Um uso do código é consumido; quando o limite configurado for atingido, o código deixará de aceitar novos autorregistros.
9. O evento é auditado; a sincronização de licenciamento ocorre quando o dispositivo é efetivamente aprovado/ativado como administrado ou quando um dispositivo licenciado é removido.

### 6.4 Autenticação após enrollment

Após o enrollment, o agente não dependerá de um token permanente em texto claro.

- A conexão TLS será estabelecida com validação do servidor.
- O servidor emitirá desafio aleatório.
- O agente assinará o desafio com sua chave privada Ed25519.
- O servidor validará assinatura, estado de revogação, fingerprint e consistência da identidade.
- Após a autenticação, serão emitidos tickets/sessões de curta duração para streams e operações.
- Credenciais poderão ser rotacionadas em reinstalação, recuperação ou suspeita de comprometimento.

### 6.5 Reinstalação

Quando um dispositivo for marcado para reinstalação:

- o registro existente permanece em estado específico;
- o código de ativação é vinculado àquele registro;
- novas credenciais substituem as antigas;
- credenciais antigas são revogadas após conclusão;
- o histórico é preservado ou arquivado conforme configuração;
- não há consumo adicional de capacidade.

### 6.6 Clones e duplicidade

O servidor deve detectar:

- mesma identidade conectando de ambientes conflitantes;
- credenciais antigas após reinstalação;
- mudanças suspeitas de fingerprint;
- múltiplos agentes com dados de máquina idênticos;
- divergência persistente entre identidade lógica e sinais de hardware/sistema.

A resposta poderá ser quarentena, bloqueio, alerta ou exigência de decisão administrativa.

### 6.7 Instalação remota assistida de agentes

O servidor DMC oferece instalação remota assistida ("push") de agentes iniciada pela interface administrativa, restrita ao papel administrador. O administrador informa uma lista de dispositivos de destino por nome de rede ou endereço IP, com as credenciais de acesso administrativo de cada plataforma, e o servidor executa as instalações em lote, em paralelo controlado, com acompanhamento individual de progresso por dispositivo.

Mecanismos de acesso por plataforma de destino:

- **Windows — WinRM (padrão):** WinRM/WS-Man (porta 5985 HTTP ou 5986 HTTPS), com autenticação NTLM como padrão; autenticação Basic somente é aceita sobre HTTPS. Desde a versão 0.2.22, o WinRM é usado somente para comandos curtos de orquestração: o servidor executa no destino um script que baixa o MSI diretamente do endpoint público `/api/v1/agent-updates/windows/x64/download` do próprio servidor DMC, com novas tentativas e verificação de tamanho/SHA-256 do manifesto assinado, e então executa `msiexec` silencioso com as propriedades de autorregistro (`SERVERURL`, `ENROLLMENTCODE`, `ALLOWINSECUREHTTP`). O canal WinRM não é usado para transferência de volume porque o transporte NTLM limita a sessão a uma única conexão TCP e o polling de saída a afoga — decisão no ADR `0002`; o destino precisa alcançar o endereço HTTP/HTTPS do servidor, a mesma conectividade exigida do agente instalado.
- **Windows — SMB/RPC (sem WinRM):** alternativa estilo PsExec para destinos onde o WinRM não pode ser habilitado. O servidor autentica uma sessão SMB no compartilhamento administrativo `C$` (porta TCP 445) com as credenciais efêmeras, copia o MSI e um script de instalação para `C:\Windows\Temp\dmc-deploy`, cria um serviço temporário remoto via cliente MSRPC próprio (implementação pure-Go do MS-SCMR) sobre o pipe SMB `svcctl` com autenticação NTLM na própria sessão — o mesmo modelo do PsExec, sem depender de `sc.exe`, `OpenSCManager` ou impersonação do sistema operacional, e sem WMI/DCOM ou portas dinâmicas e executa o `msiexec` silencioso com as mesmas propriedades. A conclusão é observada por arquivo de código de saída; ao final, serviço, arquivos temporários e sessão SMB são removidos. Limitações: exige que o próprio servidor DMC execute em Windows (usa os clientes SMB/RPC nativos), exige conta de administrador local ou de domínio no destino, e contas locais diferentes de `Administrator` em redes workgroup podem ser bloqueadas pelo UAC remoto (`LocalAccountTokenFilterPolicy`); o protocolo usado é registrado por alvo no histórico do lote.
- **Linux:** SSH (porta 22 por padrão), com autenticação por senha ou chave privada OpenSSH/PEM informada na operação. O servidor copia o pacote DEB correspondente à arquitetura detectada (`uname -m`) e executa `dpkg -i` como root direto ou via `sudo` (sem senha, ou com a senha da operação quando a autenticação for por senha). Na primeira instalação grava `/etc/dmc/dmc-agent.json` com os dados de autorregistro; se esse arquivo já existir, ele é preservado para que o mesmo fluxo também possa atualizar um agente sem destruir `device_id`, chaves ou aprovação já existente. Desde a versão 0.2.24, todo alvo Linux exige pinning de host key SSH: o administrador descobre/confere o fingerprint SHA-256 antes da instalação, o fingerprint é persistido por não ser segredo e divergência de chave recusa a conexão.

Regras obrigatórias:

- as credenciais de destino são **efêmeras**: existem apenas em memória durante a tarefa, nunca são persistidas em banco, disco, logs ou auditoria; a auditoria registra apenas host, sistema, usuário (sem senha/chave), etapas e resultados;
- dispositivos instalados remotamente passam pelo mesmo fluxo de **autorregistro pendente de aprovação manual** da instalação silenciosa comum; a instalação remota nunca aprova dispositivos automaticamente nem consome licença por si só;
- o servidor cria automaticamente um código de ativação dedicado por lote, com número de usos igual à quantidade de alvos e validade curta, sem exigir que o administrador gerencie códigos manualmente;
- os pacotes de agente Windows e Linux vêm dos pacotes de atualização assinados embutidos no servidor (`updates/windows/x64/`, `updates/linux/amd64/` e `updates/linux/arm64/`); artefatos oficiais adicionais ou substitutos devem continuar sendo verificados por SHA-256 antes de serem colocados manualmente nesses diretórios;
- o endereço do servidor informado aos agentes (`server_url`) é configurável por lote, pois o servidor pode ser alcançado por endereços diferentes conforme a rede dos destinos;
- cada alvo tem linha do tempo de etapas (conexão, cópia, instalação, verificação) com resultado individual de sucesso ou falha e mensagem de diagnóstico sem segredos;
- em reinício do servidor durante um lote, alvos pendentes/em andamento são reconciliados como interrompidos porque o resultado no destino é incerto. Desde a versão 0.2.24, o administrador pode retomar o mesmo lote informando novamente as credenciais efêmeras: somente alvos `interrupted` voltam a executar, sucessos e falhas já conhecidos são preservados, o código de ativação original é reutilizado quando disponível e divergência da host key SSH continua bloqueando o alvo. Não há retomada automática sem ação do administrador; desde a versão 0.2.22, lotes em andamento podem ser cancelados por endpoint administrativo e pela interface, com alvos não iniciados jamais executando, alvos em andamento interrompidos na melhor oportunidade e o estado `canceled` em lotes e alvos — se o instalador já estiver em execução no destino, ele pode concluir mesmo assim e o resultado deve ser verificado manualmente;
- a verificação de host key SSH é obrigatória para novos alvos Linux desde a versão 0.2.24. O endpoint `POST /remote-deployments/ssh-host-key-scan` apenas descobre a chave pública sem autenticação; a aprovação humana permanece necessária porque a sonda por si só não distingue o servidor legítimo de um interceptador na primeira conexão.

Operação em lote: não há fluxo separado para um único dispositivo; instalar em um ou dois dispositivos é simplesmente um lote pequeno.

## 7. Segurança

### 7.1 Modelo de ameaças inicial

Ativos principais:

- credenciais de usuários e agentes;
- chaves do servidor e licenças;
- comandos e scripts;
- conteúdo de arquivos;
- telas e input de dispositivos;
- logs e dados de auditoria;
- backups;
- tokens comerciais.

Ameaças principais:

- roubo de credenciais;
- uso indevido de conta privilegiada;
- execução remota não autorizada;
- interceptação de tráfego;
- servidor comprometido;
- agente comprometido;
- clone de VM/servidor;
- rollback de licença;
- backup vazado;
- abuso por insider;
- supply chain comprometida;
- phishing e takeover da conta comercial.

### 7.2 Comunicação segura

Decisões obrigatórias:

- **TLS 1.3** para comunicação agente-servidor e servidor-licenciamento.
- TLS 1.3 preferencial também para interface web; TLS 1.2 poderá ser aceito apenas na borda/reverse proxy para compatibilidade controlada de navegadores antigos.
- Cipher suites modernas definidas pela implementação TLS, sem configurações legadas inseguras.
- Validação obrigatória de certificado/identidade do servidor.
- Enrollment deve transportar fingerprint ou outra forma de confiança inicial quando certificado público não for suficiente.
- Autenticação de agentes por desafio assinado Ed25519 sobre canal TLS.
- Tokens/tickets de sessão de curta duração.
- Proteção contra replay por nonce, timestamp, contadores e canais autenticados.
- Rotação de credenciais e revogação centralizada.

### 7.3 Autenticação de usuários

Decisões para a primeira versão:

- Senhas armazenadas com **Argon2id**, com parâmetros calibrados para aproximadamente 250–500 ms no servidor e revisados periodicamente.
- Política de senhas configurável.
- MFA por **TOTP** disponível desde a primeira versão e obrigatório para a conta de administrador global inicial.
- WebAuthn/passkeys serão implementados como evolução prioritária após o MVP.
- Sessões web usarão cookies `Secure`, `HttpOnly` e `SameSite=Lax` ou `Strict` conforme fluxo.
- Tokens de sessão serão opacos, aleatórios, com pelo menos 256 bits de entropia e armazenados apenas como hash.
- O usuário poderá marcar o navegador atual como confiável somente após validar senha e TOTP no mesmo login. Navegadores confiáveis usarão token opaco aleatório com pelo menos 256 bits de entropia em cookie `Secure` conforme configuração de implantação, `HttpOnly` e `SameSite=Lax`, persistido apenas como hash, vinculado ao usuário e com validade máxima de 30 dias. Esse mecanismo dispensa apenas o segundo fator; a senha continuará obrigatória. O usuário deve ser orientado a não usar a opção em dispositivos compartilhados, e listagem/revogação desses navegadores será evolução de segurança prioritária.
- Expiração por inatividade e expiração absoluta serão configuráveis; os padrões iniciais serão 12 horas de inatividade e 7 dias absolutos.
- Step-up authentication será exigida para operações sensíveis como exclusão em massa, alteração de licenciamento, exportação de credenciais, alteração de MFA e execução privilegiada ampla.
- Proteção contra brute force e credential stuffing por rate limiting, backoff, alertas e bloqueio progressivo.
- Recuperação de conta local deve exigir controle administrativo ou fluxo seguro documentado; recuperação por e-mail dependerá de configuração confiável de SMTP.
- O usuário deverá ter uma área de perfil para editar dados básicos, cadastrar/atualizar e-mail e gerenciar preferências. Alterações de e-mail relevantes à segurança devem exigir confirmação e ser auditadas.
- Alteração da própria senha deve exigir senha atual, aplicar a política vigente, invalidar ou renovar sessões conforme decisão de segurança e registrar o evento sem expor dados sensíveis.
- A recuperação de senha pela tela de login usa token aleatório opaco de uso único, validade de 30 minutos, hash SHA-256 em repouso, invalidação de tokens anteriores e invalidação de sessões/navegadores confiáveis após redefinição. O fluxo só poderá ser oferecido quando o usuário tiver e-mail validado/cadastrado e o servidor tiver SMTP confiável configurado; sem SMTP, a interface deve orientar contato com administrador ou procedimento operacional documentado, sem revelar se uma conta existe.
- OIDC/SAML/LDAP ficam para fase posterior.

### 7.4 Autorização

- Deny by default.
- Privilégio mínimo.
- Permissões granulares por ação e escopo.
- Escopo global, grupo de dispositivos ou dispositivo individual.
- Papéis customizáveis em fase posterior.
- Auditoria de alterações de permissões.

### 7.5 Privilégio mínimo e elevação controlada no agente

Arquitetura definida:

- processo principal com menor privilégio possível;
- componente privilegiado separado para operações administrativas;
- IPC restrita e autenticada entre componentes;
- componente de sessão do usuário para captura/input quando necessário;
- componente de atualização separado e com verificação de assinatura;
- allowlist de operações internas;
- auditoria local e no servidor;
- descritores de segurança/ACLs de serviço no Windows e hardening de unidade/permissões no systemd/Linux devem impedir que usuários sem privilégio administrativo parem, removam ou alterem o agente.

Essa proteção de serviço é uma barreira operacional contra usuários comuns, não uma garantia contra administradores locais ou controle físico da máquina. Quando a plataforma permitir, o agente também poderá registrar tentativa de parada/alteração e reportar indisponibilidade inesperada ao servidor.

O administrador autorizado ainda poderá executar ações privilegiadas arbitrárias quando necessário, por exemplo comandos shell com elevação. A diferença é que essa capacidade será explicitamente autorizada, controlada, registrada e tecnicamente isolada, em vez de todo o agente operar sempre com privilégio máximo.

#### 7.5.1 Proteção contra desinstalação por senha (implementado na 0.7.0)

O servidor pode exigir senha para a desinstalação do agente pelos fluxos normais das plataformas, em três níveis independentes e cumulativos:

- **senha global** — chave-mestra válida em todo o parque, gerenciada nas configurações do servidor e caminho de recuperação quando as demais são esquecidas;
- **senha por grupo de dispositivos** — válida para todos os membros do grupo, entregável ao responsável por um conjunto sem expor a chave-mestra;
- **senha individual por dispositivo** — exceção pontual na página do dispositivo.

Propriedades do desenho:

- as senhas existem somente como **verificadores bcrypt** (custo 12) no banco do servidor — nunca em claro, nunca recuperáveis, nunca exibidas após definidas;
- o servidor resolve o **conjunto efetivo** por dispositivo (união dos níveis) e o propaga pelo canal autenticado na conexão do agente e a cada alteração, com revisão monotônica; qualquer senha válida de qualquer nível autoriza a desinstalação;
- o agente persiste a última configuração em arquivo protegido junto à identidade e a aplica **mesmo offline** — decisão de produto: a última senha conhecida permanece válida sem rede;
- a guarda executa nos fluxos padrão — custom action diferida do MSI (`REMOVE="ALL"`, nunca em upgrade) e `prerm` do DEB (somente `remove`) — com prompt nativo (caixa de credenciais do Windows na sessão interativa; terminal no Linux) ou senha não interativa por `UNINSTALLPASSWORD`/`DMC_UNINSTALL_PASSWORD` para automação; falha aborta a remoção antes de parar o serviço ou tocar em arquivos;
- a **desinstalação remota** iniciada no console dispensa a senha — a autorização efetiva é a decisão administrativa autenticada no servidor — exigindo confirmação textual, agente online em versão compatível e gerando auditoria completa; o agente limpa o estado de proteção e dispara o desinstalador da plataforma em processo que sobrevive à própria parada;
- instalações que jamais receberam configuração (ou com o recurso desligado em todos os níveis) desinstalam livremente — a proteção nunca pode prender um agente que o servidor não protegeu.

Limitação assumida, coerente com o restante da seção: administrador local determinado remove o software fora do fluxo normal (modo de segurança, edição de scripts, remoção manual de arquivos e do estado persistido). A proteção barre a desinstalação casual, acidental e o fluxo padrão dos gerenciadores de pacotes — não um adversário com controle total da máquina.

### 7.6 Segurança de sessões remotas

Para desktop remoto e terminal:

- permissão explícita por usuário/grupo/dispositivo;
- registro de início, fim, operador e ações relevantes;
- indicação local de sessão ativa quando tecnicamente viável;
- opção de consentimento local;
- opção de visualização sem controle;
- opção de encerramento local;
- timeout de inatividade;
- políticas de acesso unattended;
- bloqueio de clipboard/arquivo/input conforme perfil.

Controles planejados para desktop remoto:

- **acesso unattended:** política explícita por dispositivo/grupo para máquinas sem usuário local, como painéis industriais, quiosques e telas de atendimento. A permissão deve ser separada da permissão comum de desktop, exigir escopo adequado, ser auditada e continuar compatível com indicação local/configuração de segurança. Não deve ser presumida apenas porque o dispositivo está online;
- **bloqueio de input local:** quando suportado, o técnico poderá bloquear teclado/mouse da sessão local durante a sessão remota. A implementação deve prever aviso, expiração/failsafe, desbloqueio ao encerrar a sessão, desbloqueio de emergência local quando o sistema permitir e auditoria. No Windows, APIs como `BlockInput` possuem limitações e não devem ser tratadas como controle de segurança absoluto; em Linux/X11/Wayland as capacidades variam ainda mais;
- **cortina de privacidade com mensagem persistente:** helper em sessão de usuário poderá exibir uma sobreposição opaca em tela inteira, preferencialmente sempre visível, informando controle remoto ativo e ocultando o conteúdo local. O objetivo é impedir observação casual de dados/credenciais durante a operação e orientar o usuário local, não resistir a um administrador local determinado; suporte dependerá do sistema e do modelo de sessão;
- **comunicação técnico–usuário:** chat será o primeiro incremento após a estabilização do desktop remoto, seguido por áudio e depois vídeo. Chat pode usar canal de dados autenticado; voz/vídeo devem usar WebRTC/Opus e permissões explícitas de microfone/câmera. Câmera e microfone dependem da sessão interativa e de consentimento do sistema operacional, não devendo ser acessados por serviço em segundo plano sem participação do usuário;
- **gravação:** nenhuma gravação de chat, áudio, vídeo ou tela será ativada implicitamente por esses recursos. Se gravação futura for criada, exigirá consentimento/configuração explícitos, retenção definida e auditoria.

Implementação inicial na versão 0.1.14: o terminal Windows é multiplexado como streams lógicos protobuf sobre o canal WebSocket autenticado do agente e exibido no navegador por xterm.js; o agente usa ConPTY para preservar entrada, saída ANSI/VT, aplicativos de console e redimensionamento em tempo real. O servidor autoriza inicialmente apenas usuários com papel administrador, exige dispositivo Windows aprovado/online e agente 0.1.14 ou superior, registra abertura/encerramento na auditoria e limita sessões simultâneas por dispositivo. Execuções não interativas de comando seguem o mesmo canal e autorização, com comando limitado, timeout, captura limitada de stdout/stderr, encerramento da árvore de processos e auditoria de solicitação/conclusão. A partir da versão 0.1.17, o terminal pode executar em dois contextos explícitos: SYSTEM (`LocalSystem`, para administração do sistema) ou usuário informado pelo operador. No modo usuário, a senha é enviada apenas no primeiro frame WebSocket operacional, nunca em query string, é encaminhada em memória ao agente e não é persistida nem registrada; o agente carrega perfil/ambiente da conta e cria o shell por APIs Windows de logon/token/ConPTY. Essa modalidade não contorna UAC nem concede elevação adicional à conta informada. Shells remotos resolvem o winget pelo pacote protegido do Desktop App Installer em `C:\Program Files\WindowsApps`, sem importar PATH controlado por usuários comuns para SYSTEM. A partir da versão 0.1.18, o agente prepara um launcher não empacotado versionado em `C:\Program Files\Anducore\DMC Agent\winget-unpackaged`, por cópias controladas dos arquivos já instalados/assinados, colocando-o antes dos aliases por usuário no PATH remoto. Essa adaptação faz o winget usar seu armazenamento de índice em arquivo local em vez da implantação MSIX por usuário que falha em sessões criadas por serviços; recursos que dependam de componentes MSIX além do núcleo CLI continuam limitados pelo Windows. Desde a versão 0.2.24, terminal e execução de comandos possuem enforcement RBAC próprio e política de indicação/consentimento local configurável em **Configurações**. O modo `notify` sinaliza a operação na sessão gráfica local em melhor esforço sem bloquear; o modo `consent` exige aprovação explícita de um usuário interativo local antes da execução e falha fechada em recusa, timeout, ausência de sessão gráfica ou mecanismo indisponível. Esses modos exigem agente 0.2.24 ou superior para impedir contorno silencioso por agentes antigos. O conteúdo do comando não é exibido localmente porque pode conter segredos; o aviso informa natureza da operação, contexto e solicitante. Em terminal interativo, o agente tenta manter indicação visível durante a sessão quando a plataforma/sessão oferece mecanismo adequado. Desde a versão 0.8.4, a política resolve em três níveis — global do servidor, grupo de dispositivos e exceção individual do dispositivo — com precedência dispositivo > grupo > global e, entre vários grupos com política, o modo mais protetivo do usuário local; `notify` passou a ser o padrão de fábrica, e o modo `disabled` tornou-se verdadeiramente silencioso também na visualização de área de trabalho: agentes 0.8.4 ou superiores suprimem a faixa persistente de sessão nesse modo, enquanto agentes anteriores (que a exibem sempre) são recusados com `409 silent_desktop_unsupported` para não quebrar a promessa. Gravação/transcrição de sessão, timeout de inatividade, encerramento local pelo usuário e isolamento de componente privilegiado permanecem pendentes; desktop remoto ainda exigirá controles próprios.

### 7.7 Atualizações e supply chain

- Pacotes assinados com chave controlada pela empresa.
- Verificação obrigatória de assinatura antes da instalação.
- Versionamento e anti-rollback quando necessário.
- SBOM para releases quando possível.
- Revisão de dependências e vulnerabilidades.
- Builds reproduzíveis ou verificáveis sempre que viável.
- Atualização em anel/fases: canário, pequeno grupo, ampla implantação.
- Rollback ou modo de recuperação do agente.

Implementação inicial na versão 0.1.4: o MSI do servidor embute o MSI correspondente do agente Windows x64 e um manifesto Ed25519 assinado; o administrador solicita a atualização por dispositivo na interface; o servidor envia o comando somente a dispositivos aprovados, online e compatíveis pelo canal WebSocket/Protobuf; o agente valida anti-rollback, assinatura, SHA-256 e tamanho antes de executar `msiexec` silencioso. Na versão 0.1.13, foi adicionada configuração global opcional de atualização automática de agentes, desativada por padrão: quando ativada por um administrador, o servidor envia o mesmo comando automaticamente sempre que um agente Windows aprovado, compatível e desatualizado se conectar, ou quando um agente já conectado é aprovado. Ainda não há rollout em anéis automatizado, agendamento, rollback completo ou assinatura Authenticode dos MSIs.

Na versão 0.1.41, o mesmo modelo foi estendido ao Linux: o servidor embute DEBs `amd64`/`arm64` e manifestos assinados por arquitetura; agentes informam `os_arch` no enrollment e no handshake protobuf; o servidor escolhe o pacote correto por sistema/arquitetura tanto no envio manual quanto na atualização automática global. O agente Linux valida anti-rollback, assinatura Ed25519, SHA-256, tamanho e origem relativa ao servidor configurado, grava o pacote em `/var/lib/dmc-agent/updates` com permissão restrita e executa `dpkg -i` por uma unidade transient do systemd fora do cgroup do serviço principal. O `postinst` do DEB reinicia o agente preservando `/etc/dmc/dmc-agent.json`; em falha, o script local tenta reiniciar o serviço anterior e registra diagnóstico em `apply-agent-update.log`. Agentes Linux anteriores à 0.1.41 não possuem receptor e precisam ser atualizados uma vez por DEB manual ou pela instalação remota SSH, que preserva a identidade existente.

Implementação inicial de autoatualização do servidor na versão 0.1.31: instalações Windows x64 ativadas consultam o portal comercial após a inicialização e a cada seis horas usando a mesma credencial machine-to-machine da renovação de licença. O portal publica somente artefatos `server` do canal `stable` que tenham assinatura Ed25519 de atualização no catálogo operacional; artefatos sem assinatura são ignorados pela seleção. O servidor valida esquema `dmc.server.update/v1`, anti-rollback por versão semântica, assinatura Ed25519, SHA-256 e tamanho antes de executar o MSI, cria um backup local completo `.dmcbackup` criptografado em área de contingência e inicia `msiexec` silencioso. A confirmação é sempre manual por um administrador na interface nesta etapa; não há atualização do servidor sem interação, anéis, agendamento ou rollback automático. A senha aleatória desse backup de contingência é gravada localmente apenas para permitir recuperação operacional e é protegida por ACL/permissões locais restritas a SYSTEM/administradores; ele não substitui backups criptografados exportados com senha controlada pelo administrador. O executável do servidor também oferece restauração manual offline desse backup com confirmação textual para cenários em que a interface não consiga iniciar. Na versão 0.1.38, o estado operacional passou a persistir bytes baixados, etapa e horário de progresso para a interface acompanhar download/verificação/backup, manter tela de espera durante instalação/reinício e exigir recarregamento quando a nova versão responder online; o percentual da instalação MSI permanece indeterminado porque o Windows Installer não o expõe de forma confiável ao servidor. Desde a versão 0.2.25, o aviso de versão disponível inclui link externo para a página pública de evolução/changelog do portal comercial, sem substituir a confirmação administrativa nem transferir dados adicionais ao portal.

Na versão 0.2.7, os DEBs do servidor Linux passaram a ser exportados com manifestos `dmc.server.update/v1` assinados e SHA-256 publicado no catálogo, mas sem executor seguro de atualização. Na versão 0.2.8, Linux `amd64`/`arm64` passa a participar da mesma seleção machine-to-machine do portal: após confirmação do administrador, o servidor não privilegiado baixa/valida o pacote e grava uma solicitação atômica; `dmc-server-update-helper.path` aciona `dmc-server-update-helper.service` como root somente durante a operação. O helper revalida assinatura Ed25519, anti-rollback, plataforma, tamanho/SHA-256 e os metadados `Package`/`Version`/`Architecture` do DEB, copia o pacote para área staging restrita a root e executa `dpkg --force-confdef --force-confold -i` de forma não interativa. A unidade principal é reiniciada pelo `postinst`, e a reconciliação marca sucesso somente quando a versão-alvo responde; falhas antes da substituição são gravadas em resultado consumido pelo servidor. Essa arquitetura evita daemon root permanente, sudo ou setuid e não transforma o processo `dmc-server` em executor genérico de comandos privilegiados. A confirmação continua manual nesta etapa; não há anéis, agendamento ou aplicação sem interação.

### 7.8 Auditoria

Registrar pelo menos:

- login/logout e falhas;
- alterações de usuários/permissões;
- criação/uso/revogação de códigos de ativação;
- enrollment, aprovação, rejeição, remoção e reinstalação de dispositivos;
- comandos e scripts executados;
- transferências de arquivos;
- sessões remotas;
- alterações de configuração;
- licenciamento e migração;
- backup/restauração;
- atualizações;
- revelação/cópia de código de ativação e download de artefato pré-configurado;
- downloads de pacotes de agentes;
- alterações de perfil, e-mail e senha;
- anotações de dispositivos;
- gerenciamento de programas de inicialização;
- bloqueio/desbloqueio de dispositivo;
- bloqueio/desbloqueio de input local;
- abertura de sessão unattended, chat/áudio/vídeo e integração RDP.

Registros devem conter timestamp confiável, ator, origem, alvo, ação e resultado. Deve haver proteção contra edição indevida e retenção configurável.

## 8. Modelo de usuários, grupos e permissões

### 8.1 Papéis iniciais

| Papel | Finalidade |
|---|---|
| Owner | Controle total da instalação, licenciamento, backup, usuários e segurança |
| Administrator | Administração operacional ampla, sem necessariamente alterar dados comerciais |
| Technician | Suporte remoto, terminal, arquivos e comandos em escopos autorizados |
| Operator | Execução de tarefas predefinidas e operações limitadas |
| Viewer | Visualização de inventário, métricas e status, sem ações administrativas |

Papéis efetivamente implementados nos usuários locais do servidor: `admin` (acesso completo, incluindo administração de usuários locais), `manager` (mesmo acesso irrestrito a dispositivos e à instalação — aprovação, grupos, políticas, concessões, licença, backup, auditoria, implantação e atualizações — mas sem administrar usuários locais; a listagem de usuários fica disponível a ele em somente leitura para a configuração de exceções por usuário), `operator` (acesso conforme concessões base e exceções por usuário/grupo/dispositivo) e `viewer` (somente leitura). O papel `manager` foi adicionado para delegar a operação de todos os dispositivos da conta sem conceder administração de contas locais: criar usuários, alterar papel/ativação, redefinir senha ou MFA de outras contas permanecem exclusivos de `admin`. Managers compartilham o mesmo bypass irrestrito dos administradores na matriz RBAC de arquivos e de acesso remoto e não podem ser alvo de concessões ou exceções.

### 8.2 Escopos

Permissões podem ser atribuídas por:

- toda a instalação;
- grupo de dispositivos;
- dispositivo individual;
- tipo de ação;
- scripts ou automações específicas;
- horários ou políticas futuras.

Modelo de autorização operacional definido em 2026-12-14 e implementado inicialmente para arquivos na versão 0.2.21: o controle de acesso aos recursos dos computadores usa três níveis sem depender de uma regra geral adicional por usuário: (1) a política base por papel para arquivos (`operator`/`viewer` por dispositivo/caminho), menos prioritária; (2) exceções por grupos de computadores para cada técnico/usuário; (3) exceções por computador individual para cada técnico/usuário. A regra individual prevalece sobre a do grupo, que prevalece sobre a política base por papel. Exemplo executivo: um técnico pode ser totalmente negado ao sistema de arquivos do grupo “Controladoria”, ter acesso irrestrito em “Produção” e somente leitura em “Estoque”, enquanto uma máquina configurada individualmente prevalece sobre essas regras herdadas. Quando vários grupos com exceções contiverem o mesmo dispositivo, a exceção mais restritiva prevalece na ordem `deny` > `read` > `write`; qualquer exceção aplicável em um nível decide sozinha em relação aos níveis inferiores, inclusive quando representa negação. Administradores da instalação sempre têm acesso completo, continuando sujeitos somente a limites operacionais explícitos independentes, como políticas de diretório. A cobertura inicial foi o módulo de arquivos na 0.2.21; desde a 0.2.24 a mesma precedência também governa terminal remoto e execução de comandos, com permissões independentes `terminal`/`command`; desde a 0.2.26 a permissão independente `desktop` governa a visualização estática da área de trabalho. Demais ações sensíveis e políticas contextuais continuam pendentes de expansão da matriz.

Implementação inicial de grupos desde a versão 0.2.20: grupos de dispositivos existem como estrutura manual e many-to-many. Cada grupo possui identificador estável `grp_...`, nome único sem distinção de maiúsculas/minúsculas, descrição opcional, criador e timestamps; associações guardam grupo, dispositivo, criador e data. Um dispositivo pode participar de vários grupos e um grupo pode reunir vários dispositivos. Somente administradores podem criar/editar/excluir grupos e substituir associações; todos os usuários autenticados podem consultar grupos e verificar os grupos exibidos com os dispositivos. A exclusão do grupo remove somente associações e exceções RBAC vinculadas, nunca os dispositivos.

Implementação de enforcement desde a versão 0.2.21: a tabela `file_access_overrides` guarda exceções de arquivos por usuário em escopo `device_group` ou `device`, com acesso pretendido `deny`, `read` ou `write`. Administradores gerenciam essas exceções pela página **Permissões de arquivos** e pelos endpoints `/file-access-overrides`; somente usuários `operator`/`viewer` podem ser alvo, porque administradores já possuem acesso completo. Escrita implica leitura; viewer não pode receber uma nova exceção de escrita e, se um operator com exceção de escrita for rebaixado para viewer, o acesso efetivo é limitado a leitura enquanto o registro preserva a intenção original. Exceções são avaliadas dinamicamente conforme associações atuais de grupos e antes das concessões base `file_access_grants`; políticas de diretório permanecem um limite independente aplicado depois do RBAC para todos os papéis. Trabalhos persistentes de arquivos continuam revalidando o criador no despacho, portanto alterações ou remoções de exceções afetam operações ainda pendentes. Criação, substituição e remoção são auditadas; excluir grupo ou dispositivo remove as exceções vinculadas por integridade referencial.

Implementação de enforcement para terminal/comandos desde a versão 0.2.24 e desktop na versão 0.2.26: `remote_access_grants` define concessões base por dispositivo somente para o papel `operator`, enquanto `remote_access_overrides` guarda exceções `deny`/`allow` por usuário em escopo `device_group` ou `device`, separadas entre `terminal`, `command` e `desktop`. Administradores permanecem irrestritos; operator começa sem acesso e pode receber concessão base ou exceção. Nesta primeira etapa, viewer não pode receber essas permissões nem por exceção: terminal/comandos são controle remoto e a visualização da área de trabalho pode expor dados altamente sensíveis; quando o desktop remoto completo separar visualização e controle, a matriz poderá ser refinada para concessão opcional de visualização a viewer conforme a política original. A precedência é exceção individual, exceção de grupo mais restritiva (`deny` vence `allow`) e concessão base. `GET /devices/{id}/remote-access` expõe ao próprio usuário a decisão efetiva para a interface, e bloqueios são auditados como `device.remote_access_denied` com a fonte da decisão. Excluir grupo remove também essas exceções por integridade referencial e registra sua contagem. Desde a trilha 0.8.x, a matriz inclui `desktop_control` — habilitação consciente de input, separada da permissão de visualizar — e `unattended`, exigida sempre que a política efetiva de consentimento do dispositivo está `disabled`: nesse modo nenhum usuário local verá a operação, portanto a concessão base de desktop/terminal/command não basta e o acesso sem supervisão não é presumido do dispositivo online. A exceção pode ser dada por dispositivo ou por grupo (servidores de produção, quiosques), é auditada como as demais, e as sessões/capturas/comandos em modo unattended registram `unattended: true` na auditoria. A política de consentimento em si resolve em três níveis desde a 0.8.4 — exceção do dispositivo, política dos grupos de que participa (a mais protetiva quando há várias) e política global — também auditadas (`device.consent_policy_*`, `device_group.consent_policy_*`), com `notify` como padrão de fábrica.

### 8.3 Permissões iniciais

Categorias definidas:

- visualizar dispositivos;
- visualizar métricas;
- visualizar inventário;
- abrir terminal;
- executar comandos;
- executar scripts aprovados;
- criar/editar scripts;
- aprovar scripts;
- transferir arquivos;
- visualizar tela;
- controlar mouse/teclado;
- gerenciar processos;
- gerenciar serviços;
- reiniciar/desligar;
- gerenciar usuários;
- gerenciar grupos/permissões;
- gerar códigos de ativação;
- aprovar ou rejeitar dispositivos aguardando autorização;
- remover/revogar dispositivos;
- configurar licença;
- executar backup/restauração;
- configurar atualizações;
- visualizar auditoria;
- exportar dados;
- visualizar ou revelar códigos de ativação válidos;
- baixar pacotes/artefatos de instalação de agentes;
- editar anotações de dispositivos;
- visualizar eventos do sistema;
- gerenciar programas de inicialização;
- executar testes de velocidade/diagnóstico;
- bloquear/desbloquear uso do dispositivo;
- usar acesso unattended;
- bloquear input local durante sessão remota;
- usar chat/áudio/vídeo em sessões remotas;

### 8.4 Matriz inicial sugerida

| Permissão | Owner | Administrator | Technician | Operator | Viewer |
|---|---:|---:|---:|---:|---:|
| Visualizar dispositivos/inventário | Sim | Sim | Sim | Sim | Sim |
| Abrir terminal | Sim | Sim | Sim/Limitado | Não | Não |
| Executar comandos | Sim | Sim | Sim/Limitado | Não | Não |
| Executar scripts aprovados | Sim | Sim | Sim | Sim | Não |
| Criar/editar scripts | Sim | Sim | Opcional | Não | Não |
| Aprovar scripts | Sim | Sim | Não/Opcional | Não | Não |
| Transferir arquivos | Sim | Sim | Sim/Limitado | Não/Opcional | Não |
| Visualizar desktop | Sim | Sim | Sim | Não/Opcional | Não/Opcional |
| Controlar desktop | Sim | Sim | Sim | Não | Não |
| Gerenciar processos/serviços | Sim | Sim | Limitado | Não | Não |
| Reiniciar/desligar | Sim | Sim | Limitado | Não | Não |
| Gerar códigos de ativação | Sim | Sim | Opcional | Não | Não |
| Aprovar/rejeitar dispositivos pendentes | Sim | Sim | Opcional | Não | Não |
| Gerenciar usuários/permissões | Sim | Sim/Limitado | Não | Não | Não |
| Configurar licença | Sim | Não/Opcional | Não | Não | Não |
| Backup/restauração | Sim | Não/Limitado | Não | Não | Não |
| Visualizar auditoria | Sim | Sim/Limitado | Não/Opcional | Não | Não |

A matriz final deve ser configurável no DMC; a tabela acima é uma política inicial, não uma restrição permanente.

Implementação atual desde a versão 0.2.5: o servidor possui administração local de usuários com os papéis persistidos `admin`, `operator` e `viewer`. Administradores podem listar/criar contas, alterar papel/ativação/perfil, redefinir senha e redefinir MFA de outros usuários; contas criadas precisam configurar MFA no primeiro acesso, desativação revoga sessões/navegadores confiáveis e o servidor impede rebaixar/desativar a própria conta ou remover o último administrador ativo. Os papéis Owner e Technician ainda não existem como valores separados, grupos dinâmicos continuam pendentes e terminal remoto/comandos permanecem restritos a administradores. O módulo de arquivos possui política base por papel/dispositivo/caminho: `operator` e `viewer` não têm acesso por padrão e podem receber concessões `file_access_grants` criadas por administradores para cada dispositivo, com `read`/`write` e raízes absolutas opcionais; escrita implica leitura, viewer não recebe escrita e lista de raízes vazia significa o dispositivo inteiro. Desde a versão 0.2.21, essas concessões são somente o nível menos prioritário: exceções `file_access_overrides` por usuário em grupos ou dispositivos individuais as substituem conforme a precedência individual > grupo > papel.

Implementação atual de grupos de dispositivos desde a versão 0.2.20: administradores gerenciam o cadastro pela página **Grupos** e pelos endpoints `/device-groups`; operadores/visualizadores têm consulta somente leitura. A substituição de membros é atômica, valida existência dos dispositivos, remove duplicados e limita cada escrita a mil identificadores. Auditoria registra `device_group.created`, `device_group.updated`, `device_group.membership_updated` e `device_group.deleted`; alterações de associação incluem contagens e identificadores adicionados/removidos, não conteúdo sensível adicional. A lista e o detalhe de dispositivos expõem resumos `id`/`name` dos grupos, permitindo filtragem manual no console. Não há regras automáticas de inclusão nem sincronização externa. Desde a versão 0.2.21, as associações passaram a ter enforcement no módulo de arquivos quando uma exceção por grupo/usuário existe; a simples participação em grupo, sem exceção correspondente, continua não concedendo nem negando acesso.

Implementação atual das anotações desde a versão 0.2.9: todos os papéis autenticados podem visualizar anotações de um dispositivo; `admin` e `operator` podem criar registros. Operadores só editam/excluem anotações criadas por eles, enquanto administradores podem alterar qualquer registro. Cada anotação tem até 4000 caracteres Unicode após remoção de espaços nas extremidades, registra criador, último editor e timestamps em milissegundos, e grava auditoria `device.note_created`, `device.note_updated` ou `device.note_deleted`. Não há histórico de versões do texto nesta etapa; a trilha exigida é a auditoria de alterações/exclusões.

Implementação atual de programas de inicialização desde a versão 0.2.16: todos os papéis autenticados que já podem visualizar o detalhe do dispositivo veem nome, escopo, mecanismo, origem e estado das entradas inventariadas, mas a linha de comando é omitida para `operator`/`viewer` porque pode conter argumentos sensíveis. Somente `admin` pode habilitar/desabilitar entradas marcadas como reversíveis pelo agente, mediante confirmação na interface e auditoria `device.startup_program_operation_requested`/`device.startup_program_operation_finished`. Não há ainda concessões granulares por usuário/dispositivo para essa ação; elas devem seguir a evolução RBAC de três níveis.

Implementação atual de bloqueio/desbloqueio remoto básico desde a versão 0.2.19: somente `admin` pode criar ou consultar operações pelos endpoints `/devices/{id}/lock-operations`, mediante confirmação na interface e auditoria `device.lock_operation_requested`/`device.lock_operation_finished`. A restrição a administradores é a barreira inicial porque ainda não existe permissão granular separada por ação/dispositivo; quando a matriz RBAC em três níveis for expandida além do módulo de arquivos, essa capacidade deverá receber concessão própria em vez de depender apenas do alcance total do administrador.

## 9. Privacidade e proteção de dados

### 9.1 Princípios

- Minimização de dados.
- Finalidade específica.
- Controle pelo cliente.
- Criptografia em trânsito.
- Criptografia de backups.
- Criptografia em repouso para segredos e dados sensíveis.
- Telemetria opcional e transparente.
- Separação rigorosa entre dados operacionais e dados comerciais.

### 9.2 Dados operacionais possíveis

O servidor do cliente poderá armazenar:

- nome/hostname e identificadores de dispositivos;
- endereços IP e informações de rede;
- inventário de hardware/software;
- usuários e sessões do sistema operacional;
- processos e serviços;
- programas de inicialização e respectivas linhas de comando quando necessárias à administração;
- métricas de desempenho;
- logs e eventos;
- comandos executados e saídas;
- caminhos/nomes de arquivos;
- registros de transferência;
- anotações operacionais criadas por técnicos;
- sessões remotas e auditoria;
- conteúdo de área de transferência somente se o monitor futuro for implementado sob política explícita, permissão granular, consentimento/indicação aplicáveis, retenção mínima e auditoria;
- capturas/gravações somente se recurso explícito for implementado.

### 9.3 Dados enviados à empresa desenvolvedora

Nas primeiras versões, o envio deve ser restrito a dados de licenciamento e conta, conforme `docs/licensing/licenciamento.md`.

Telemetria operacional ou de uso:

- será desabilitada por padrão;
- poderá ser habilitada explicitamente pelo administrador;
- deverá ser documentada;
- não deve incluir conteúdo de comandos, arquivos, telas ou credenciais;
- deve usar identificadores pseudonimizados quando possível.

### 9.4 LGPD/GDPR e obrigações do cliente

O DMC deve fornecer recursos para que o cliente cumpra obrigações aplicáveis, incluindo:

- controle de retenção;
- exportação de dados;
- exclusão de dispositivos e histórico;
- controle de acesso;
- auditoria;
- documentação de dados tratados;
- possibilidade de configurar políticas internas.

O cliente é normalmente o controlador dos dados operacionais de seus dispositivos/usuários. A empresa desenvolvedora atua como controladora dos dados da conta comercial e pode atuar como operadora apenas em integrações opcionais futuras, conforme contrato.

### 9.5 Segurança em repouso

- Segredos devem ser criptografados.
- Chaves devem ser protegidas por mecanismo do sistema operacional quando disponível.
- Backups devem ser criptografados.
- O banco de dados deve ser protegido por permissões de arquivo e, quando aplicável, criptografia de disco ou banco.

### 9.6 IA e dados externos

- IA externa desabilitada por padrão.
- Consentimento explícito antes de enviar contexto.
- Redação/mascaramento de dados sensíveis.
- Registro do que foi enviado.
- Preferência por minimização ou processamento local.

## 10. Monitoramento, dashboards e alertas

### 10.1 Coleta

Métricas iniciais:

- CPU;
- memória;
- disco;
- rede;
- uptime;
- processos;
- serviços;
- estado do agente;
- GPU e memória de GPU, quando disponíveis;
- NPU/aceleradores, quando disponíveis;
- endereços IPv4 e IPv6 por interface;
- usuários logados, sessões ativas e sessões desconectadas;
- último usuário interativo conhecido, quando o sistema operacional expuser essa informação com confiabilidade;
- tempo ligado (uptime) e data/hora do último boot;
- tipo de armazenamento de cada dispositivo de dados (HDD, SSD, NVMe, eMMC etc.), quando exposto pelo sistema operacional;
- telas conectadas, com resolução e taxa de atualização padrão de cada monitor, quando expostos pelo sistema operacional.

Implementação atual da telemetria de fundo: CPU, memória, discos, rede, uptime/inventário básico e, desde a versão 0.2.10, usuários/sessões interativas e último usuário conhecido em Windows/Linux. Desde a versão 0.2.11, o inventário inclui dispositivos físicos de armazenamento com tipo de mídia (HDD/SSD/NVMe/eMMC) e mapeamento de melhor esforço para volumes, e as métricas incluem GPUs com utilização/memória quando expostas — Windows usa contadores PDH do WDDM e `nvidia-smi` quando presente, Linux usa DRM em sysfs e `nvidia-smi` — além de detecção de melhor esforço de NPUs por nome de dispositivo, sem métricas uniformes. Desde a versão 0.2.12, as métricas incluem os processos de maior consumo de CPU/memória (Toolhelp32 com deltas de tempo no Windows, `/proc` no Linux) e zonas de temperatura quando expostas pelo hwmon no Linux — o Windows não oferece fonte confiável de temperaturas sem drivers do fabricante, e a interface informa essa limitação — e o inventário inclui serviços do sistema (Gerenciador de Controle de Serviços no Windows, systemd no Linux) e telas conectadas com resolução e taxa de atualização (APIs GDI/EnumDisplaySettings no Windows, conectores DRM no Linux). Demais dados continuam planejados conforme matriz de capacidades.

Frequência inicial sugerida:

- coleta ativa: 5 a 10 segundos durante visualização;
- coleta de fundo: 30 a 60 segundos;
- inventário completo: sob demanda ou em intervalos de horas/dias.

### 10.2 Retenção inicial sugerida

| Tipo | Retenção inicial |
|---|---:|
| Métricas de alta resolução | 7 dias |
| Métricas agregadas por minuto | 30 dias |
| Métricas agregadas por 5/15 minutos | 12 meses |
| Eventos e auditoria | 12 meses ou configurável |
| Histórico de execuções | 90 dias a 12 meses, configurável |

Os valores devem ser configuráveis devido ao consumo de disco.

### 10.3 Dashboards

Evolução planejada:

1. Lista de dispositivos e status.
2. Painel por dispositivo.
3. Painel agregado por grupo.
4. Dashboards customizáveis.
5. Relatórios/exportações.

Implementação atual do painel por dispositivo: desde a versão 0.2.15, o Monitor de recursos é organizado como um dashboard de visão geral com cartões por categoria operacional — desempenho, armazenamento, rede, sistema, hardware/periféricos, usuários/sessões, serviços, inicialização desde a 0.2.16, logs sob demanda desde a 0.2.18 e bloqueio remoto básico desde a 0.2.19. O estado recolhido deve evidenciar somente métricas essenciais, contagens e condições de atenção/criticidade; o detalhamento completo permanece disponível por expansão inline acessível, sem navegar para outra página. Desde a 0.2.17, o resumo compacto é ocultado visual e semanticamente enquanto o cartão está expandido, evitando duplicação com o detalhamento. Desde a 0.2.25, gráficos de linha baseados em amostras exibem explicitamente horário inicial/final, quantidade de amostras e duração da janela, posicionando os pontos proporcionalmente aos timestamps reportados em vez de presumir intervalo fixo. Essa organização é de apresentação e não altera telemetria, protocolo, APIs ou retenção. Painéis agregados por grupo, dashboards customizáveis e relatórios continuam planejados.

### 10.4 Alertas

Implementação progressiva:

- dispositivo offline por período definido;
- disco acima de threshold;
- CPU/memória acima de threshold por período;
- serviço parado;
- processo específico ausente/em execução;
- falha de backup;
- falha de atualização;
- licença próxima do limite;
- problemas de sincronização de licenciamento.

Canais progressivos:

- interface web;
- e-mail;
- webhook;
- integrações futuras.

### 10.5 Diagnósticos e inventário operacional planejados

Recursos sob demanda previstos para a Fase 2:

- **teste de velocidade dispositivo–servidor:** implementação inicial na versão 0.2.13. O teste é explícito, exclusivo de administradores e executado sob demanda pelo canal WebSocket/Protobuf já autenticado, sem depender de serviço externo. O servidor medeia a operação e transmite/recebe chunks sintéticos de 128 KiB preenchidos com dados aleatórios não persistidos, medindo latência estimada do canal, download servidor→dispositivo e upload dispositivo→servidor. Cada direção é limitada simultaneamente por duração configurável de 3 a 15 segundos e por 1 a 128 MiB de payload; o primeiro limite atingido encerra a fase. O servidor também aplica defensivamente o tamanho máximo de chunk e o limite agregado de upload recebido; agente e servidor limitam mensagens WebSocket a 4 MiB, muito acima dos chunks previstos. Há somente um teste ativo por dispositivo e no máximo quatro testes ativos no servidor. A interface exige confirmação informando consumo potencial, exibe fase/progresso/resultado e permite cancelamento cooperativo. Pedido, cancelamento e término são auditados; resultados ficam em memória do servidor por retenção curta e representam throughput de payload do canal DMC, não necessariamente a capacidade total da interface, da rede local ou da internet;
- **teste de velocidade de internet:** suspenso por decisão de produto em 2026-12-15 por não ser necessário à ferramenta neste momento. Se for reativado futuramente, deverá medir latência/download/upload usando endpoints externos configuráveis e documentados, sem depender de provedor público indocumentado nem enviar dados sensíveis; o administrador deverá poder desabilitar ou trocar endpoints;
- **análise de uso de disco:** varredura sob demanda e cancelável de uma unidade/pasta, retornando somente metadados de tamanho/contagem/caminho necessários à visualização hierárquica. A interface deverá apresentar treemap/gráficos e permitir identificar grandes consumidores. A varredura deve respeitar permissões, controlar impacto de I/O e nunca ler conteúdo de arquivos;
- **inventário ampliado de hardware:** implementação inicial na versão 0.2.14. Agentes Windows/Linux enviam componentes heterogêneos dentro do inventário periódico usando uma estrutura comum de categoria, nome, fabricante, modelo, número de série, localização, estado, conexão e propriedades técnicas flexíveis. Windows usa WMI/CIM e Win32_PnPEntity; Linux usa sysfs/DMI, `/proc/cpuinfo`, dmidecode quando disponível, sysfs PCI/USB/input/power_supply/tpm, lspci/lsusb quando disponíveis e ALSA. O contrato registra estado `ok`, `partial`, `unavailable` ou `unsupported` e fontes ausentes de forma explícita; componentes são limitados defensivamente a 512 por relatório, deduplicados por identificador quando possível e não têm atributos simulados. A coleta detalhada é cacheada por até seis horas no agente para evitar consultas repetidas custosas, enquanto o servidor persiste apenas o retrato atual. Nem todo dispositivo expõe dados completos; ausência de detalhe não deve ser tratada como erro;
- **usuários e sessões do sistema operacional:** implementação inicial na versão 0.2.10. Agentes enviam um retrato junto à telemetria de fundo somente após aprovação do dispositivo. Windows usa as APIs WTS para sessões ativas/desconectadas e o registro `LogonUI` para o último usuário; Linux usa `systemd-logind` como fonte principal, `who` como fallback e `last` para o último usuário histórico quando disponível. Desde a versão 0.2.31, o último usuário em Linux passa a ser derivado preferencialmente da sessão de usuário mais recente reportada pelo logind, porque o systemd a partir da versão 258 não grava mais utmp/wtmp — o que esvaziava o `last` em distribuições novas como o Ubuntu 26.04 —, restando o `last` apenas como fallback histórico quando não há nenhuma sessão viva. O servidor persiste somente o retrato atual, sem histórico de sessões nesta etapa, e denormaliza o último usuário para listagem. Estados/tipos variam por plataforma; indisponibilidade deve ser explícita e Linux não declara suporte uniforme a sessões desconectadas;
- **eventos do sistema:** implementação inicial na versão 0.2.18 para Windows e Linux. Administradores podem executar consultas sob demanda em dispositivos online com agente 0.2.18 ou superior, filtrando por período de até sete dias — padrão de 24 horas — até oito canais, severidade, trecho de fonte e trecho de texto. No Windows, o agente consulta o Event Viewer por PowerShell/`Get-WinEvent`, usando `Application` e `System` como canais padrão; no Linux, consulta `journalctl` em JSON e trata fontes não journald como aviso explícito. O servidor exige dispositivo aprovado/online, plataforma suportada e versão mínima, limita duas consultas ativas por dispositivo e doze no servidor, aplica timeout de 25 segundos, revalida e sanitiza o resultado, e mantém o retorno somente em memória por até dez minutos. Agentes executam timeout próprio de 20 segundos, limitam a resposta a 200 entradas, truncam mensagens em 2048 caracteres e aplicam orçamento de varredura de até 5000 eventos; o servidor solicita um orçamento operacional fixo de 2000 eventos por consulta. Logs podem conter dados pessoais ou sensíveis: por isso o conteúdo não é persistido no SQLite nem enviado ao portal comercial. Na ausência da autorização granular planejada, o acesso inicial é restrito a administradores, que já possuem alcance operacional total; a futura permissão separada deverá poder reduzir ou delegar esse acesso. Auditoria registra período, canais, severidades, limites, quantidades e duração, mas grava apenas os tamanhos dos filtros livres de fonte/texto, não seu conteúdo. macOS, coleta contínua, alertas baseados em logs e retenção histórica permanecem fora desta etapa;
- **programas de inicialização:** implementação inicial na versão 0.2.16. Agentes Windows/Linux 0.2.16 ou superior coletam um retrato de entradas de inicialização no inventário periódico com identificador opaco estável, nome, comando, escopo `system`/`user`, mecanismo, localização, usuário quando aplicável, estado habilitado e capacidade de alteração reversível. A cobertura inicial do Windows compreende valores `Run`/`RunOnce` em HKLM e em hives de usuários carregados em HKU, incluindo variantes WOW6432Node; a desativação move o valor para uma subchave controlada pelo DMC, preservando comando e tipo do Registro, e a reabilitação reverte a movimentação com recusa de sobrescrever colisões diferentes. A cobertura inicial do Linux compreende arquivos `.desktop` regulares em `/etc/xdg/autostart` e `~/.config/autostart` dos usuários locais; a alteração usa as chaves XDG `Hidden` e, quando já presente, `X-GNOME-Autostart-enabled`, com escrita atômica preservando proprietário/permissões e sem seguir symlinks. Pastas Startup, tarefas agendadas, hives offline, units systemd, scripts de sessão e outros mecanismos permanecem declarados como fontes não cobertas nesta etapa. O servidor restringe alterações a administradores, exige dispositivo online/aprovado e agente compatível, valida o item no inventário persistido, limita concorrência, mantém resultados operacionais somente em memória por retenção curta e audita solicitação/resultado sem registrar a linha de comando. A linha de comando pode conter argumentos sensíveis: ela fica disponível somente a administradores no detalhe do dispositivo e é omitida para operadores/visualizadores. Exclusão permanente, inclusão de novos programas, serviços e tarefas agendadas não fazem parte desta etapa; inclusão/remoção permanecem objetivos futuros conforme cada plataforma permitir com segurança;
- **bloqueio/desbloqueio básico do dispositivo:** implementação inicial na versão 0.2.19 para Windows e Linux. Administradores podem solicitar uma ação explícita pelo cartão **Bloqueio remoto** em dispositivo aprovado/online com agente 0.2.19 ou superior, sempre após confirmação. Em Windows, o agente enumera sessões interativas com usuário pelas APIs WTS e executa um helper oculto dentro de cada sessão ativa/conectada para chamar `LockWorkStation`; aplicativos e trabalho não salvo não são encerrados. O Windows não possui mecanismo legítimo de desbloqueio remoto sem credenciais, portanto o servidor rejeita `unlock` antes de enviá-lo e o usuário precisa desbloquear localmente. Em Linux, o agente usa `loginctl` para enumerar sessões do systemd-logind, identifica as que declaram `CanLock` e envia `lock-sessions` ou `unlock-sessions`; a efetividade depende do ambiente de área de trabalho e do gerenciador de bloqueio instalados. O servidor permite somente uma operação ativa por dispositivo e até oito globais, aplica timeout de 15 segundos, falha operações quando o agente desconecta, sanitiza detalhes e mantém resultados somente em memória por até dez minutos. Auditoria registra ação, estado, mecanismo, quantidades de sessões, erro e duração. Este recurso não é anti-roubo, não aplica bloqueio contínuo, não impede desbloqueio/reinício local, não lê nem digita credenciais e não deve ser apresentado como contorno da segurança local. Sessões remotas/headless, ambientes gráficos sem integração logind, macOS e enforcements persistentes de contenção permanecem fora desta etapa;
- **anotações do dispositivo:** registro textual persistido apenas no servidor DMC, vinculado ao dispositivo, com autor, timestamps e trilha de alteração em auditoria suficiente para uso colaborativo. Não há chamada ao agente nem consumo de dados do dispositivo. Implementação inicial na versão 0.2.9: múltiplas anotações ordenadas da mais recente para a mais antiga, limite de 4000 caracteres Unicode, visualização por todos os papéis autenticados, criação por administrador/operador, edição/exclusão pelo próprio operador autor ou por administradores, sem versionamento do conteúdo anterior.

## 11. Automação

### 11.1 Modelo de objetos

- Script.
- Versão de script.
- Rotina/automação.
- Agendamento.
- Execução.
- Resultado.
- Aprovação.
- Alvo/target.
- Segredo/credencial.

### 11.2 Fluxo de segurança

Fluxo definido:

1. Criação em rascunho.
2. Revisão de conteúdo.
3. Aprovação por usuário autorizado.
4. Publicação com versão imutável.
5. Execução por usuário/permissão separada.
6. Registro completo de resultados.
7. Versionamento e possibilidade de depreciação.

Para ambientes pequenos, o administrador poderá desativar exigência de aprovação, mas o padrão definido é exigir aprovação para execução em múltiplos dispositivos ou scripts privilegiados.

### 11.3 Execução

Devem existir controles de:

- timeout;
- concorrência máxima;
- tentativas/retry;
- cancelamento;
- fila;
- janela de manutenção;
- targeting por grupo/tag;
- validação de argumentos;
- simulação/dry-run quando aplicável;
- rollback manual ou rotinas compensatórias;
- tratamento de dispositivos offline.

### 11.4 Segredos

- Não embutir senhas em scripts.
- Cofre de segredos no servidor.
- Entrega controlada ao agente somente durante execução autorizada.
- Expiração, rotação e auditoria.
- Redação em logs e saídas.

### 11.5 Execução em massa

Ações em múltiplos dispositivos devem exigir confirmação clara, exibindo:

- quantidade de alvos;
- grupos afetados;
- tipo de script;
- privilégios envolvidos;
- possibilidade de impacto.

## 12. Transferência de arquivos

### 12.1 Modelo

- Transferências ocorrem entre dois agentes cadastrados.
- O servidor coordena autorização, metadados e roteamento inicial.
- Na primeira versão, o tráfego pode ser mediado pelo servidor do cliente.
- Não há acesso irrestrito do navegador ao disco local.
- Se o usuário desejar incluir seu computador local, instala o agente nesse computador; depois de aprovado como dispositivo administrado, esse computador contará para a capacidade licenciada.

### 12.2 Requisitos funcionais

- Navegação por diretórios conforme permissões.
- Árvore hierárquica expansível de pastas à esquerda de cada painel, com indentação visual de subpastas.
- Painel de conteúdo à direita exibindo somente arquivos da pasta selecionada; pastas são navegadas pela árvore.
- Seleção múltipla por Ctrl para itens individuais e Shift para intervalo, com operações em lote quando autorizadas.
- Transferência de arquivos e pastas.
- Exclusão recursiva de pasta somente após confirmação explícita do operador, com identificação clara do caminho e aviso de que todo o conteúdo será removido.
- Fila e progresso.
- Cancelamento.
- Retomada após falha.
- Verificação de integridade por hash/chunks.
- Preservação controlada de timestamps/permissões quando aplicável.
- Tratamento de symlinks, nomes inválidos, Unicode e caminhos longos.
- Limites de cota/banda configuráveis.

### 12.3 Segurança

- Permissões por usuário e dispositivo.
- Restrições de diretórios opcionais.
- Auditoria de origem, destino, arquivos e operador.
- Antivírus/integração de verificação como expansão futura.

### 12.4 Incrementos implementados do módulo de arquivos

A implementação operacional atual do módulo de arquivos possui este escopo; os incrementos até a versão 0.2.6 já foram empacotados:

- navegação remota de diretórios em agentes Windows e Linux 0.1.39 ou superior;
- explorador de arquivos como recurso da área de trabalho dedicada de cada dispositivo, não como página independente da navegação principal do servidor;
- dois painéis lado a lado: ao abrir o recurso, o painel esquerdo inicia no dispositivo administrado e o painel direito permanece em branco até o operador escolher outro dispositivo online;
- cada painel apresenta uma árvore hierárquica expansível de pastas à esquerda, carregada sob demanda e com o caminho atual expandido; a lista detalhada à direita exibe somente arquivos da pasta selecionada, enquanto pastas são navegadas, selecionadas e arrastadas pela árvore;
- criação de diretórios, renomeação/movimentação e exclusão não recursiva de arquivo, link ou diretório vazio em agentes 0.1.39 ou superior;
- exclusão recursiva controlada de diretórios em agentes 0.2.4 ou superior, solicitada somente após confirmação inequívoca do operador com digitação do nome exato da pasta; o campo `recursive` é trafegado explicitamente no contrato, a auditoria registra pedido/resultado/cancelamento e o agente rejeita raízes de filesystem e links simbólicos como alvo da remoção recursiva, sem seguir symlinks encontrados dentro da árvore; a operação cria um trabalho persistente em `file_delete_jobs`, executado uma vez por dispositivo e bloqueado contra sobreposição de caminho, com progresso de entradas processadas/descobertas por mensagens `FileOperationProgress`, cancelamento cooperativo por `FileOperationCancel` verificado entre entradas e reconciliação conservadora como falha interrompida/incerta quando o servidor reinicia durante a execução;
- cópia de arquivos regulares entre dois dispositivos aprovados, com o servidor DMC mediando o fluxo; os dispositivos podem estar offline no momento do pedido, pois a transferência fica enfileirada até que ambos estejam online e houver capacidade de concorrência;
- cópia recursiva persistente de pastas iniciada por arrastar/soltar ou pelas setas centrais: o servidor DMC registra um trabalho durável, expande progressivamente a árvore de origem, cria os diretórios de destino e enfileira transferências individuais conforme os arquivos são descobertos, sem depender da permanência da guia do navegador;
- chunks sequenciais de até 256 KiB com controle de fluxo requisição/resposta sobre o canal WSS/Protobuf já autenticado dos agentes;
- gravação inicial em arquivo temporário no destino e promoção para o caminho final somente após validação de tamanho e SHA-256;
- substituição opcional de arquivo existente somente quando o operador marca explicitamente essa opção;
- fila persistente e histórico durável no banco do servidor para cada transferência individual, com estados `queued`/`running`/terminais, progresso, cancelamento de itens enfileirados ou em execução e auditoria de listagens, operações e transferências;
- limite inicial de 5000 entradas por listagem, oito operações de arquivo simultâneas por dispositivo e duas transferências simultâneas envolvendo o mesmo dispositivo;
- reinício do servidor ou desconexão de agente durante uma transferência recoloca o item na fila. Quando origem e destino usam agente 0.2.4 ou superior, o agente de destino preserva o arquivo temporário em interrupções recuperáveis usando o identificador estável da transferência; o servidor persiste bytes confirmados e um encadeamento SHA-256 sensível a offset/tamanho/conteúdo de cada chunk (cada estado é `SHA-256(estado_anterior || offset_be64 || tamanho_be64 || SHA-256(chunk))`), e a nova tentativa só continua depois que origem e destino releem seus prefixos locais e comprovam esse encadeamento. Hash ausente/inválido, temporário corrompido, mudança de tamanho da origem ou agente anterior a 0.2.4 fazem a cópia reiniciar do byte zero; cancelamentos e falhas terminais descartam o temporário, com limpeza defensiva quando o destino reconecta;
- trabalhos de cópia recursiva persistem estado agregado por diretório/arquivo, aguardam agentes aprovados offline, retomam expansões interrompidas após reinício, expõem contadores de diretórios/arquivos/bytes e permitem cancelamento do trabalho inteiro com cancelamento das transferências filhas ainda ativas;
- upload e download de arquivos regulares entre o computador do operador/navegador e um agente 0.1.39 ou superior por endpoints dedicados: o corpo do upload é binário bruto com tamanho declarado, o servidor transmite chunks sequenciais de até 256 KiB pelo canal autenticado do agente, aguarda confirmação de cada etapa, renova os prazos HTTP por chunk para aplicar limite de ociosidade em vez de limite total fixo, compartilha o limite de concorrência com transferências agente-agente e não persiste o conteúdo; uploads usam arquivo temporário e validação SHA-256 antes da promoção no destino, downloads recalculam SHA-256 durante o repasse e retêm somente o último chunk até a conferência final, impedindo conclusão válida em divergência criptográfica; ambos registram pedido/resultado em auditoria.
- análise visual sob demanda de uso de disco em agentes 0.2.6 ou superior: o operador inicia a varredura de uma unidade/pasta pelo explorador ou por `/devices/{id}/disk-scans`; o agente percorre metadados sequencialmente, sem ler conteúdo de arquivos e sem seguir symlinks, emitindo progresso por entradas/bytes/erros e honrando cancelamento cooperativo por `FileOperationCancel`. O servidor permite somente uma análise ativa por dispositivo, aplica a mesma concessão de leitura de arquivos e as políticas de diretório do módulo, limita profundidade/entradas/filhos visíveis, mantém histórico curto somente em memória, audita pedido/cancelamento/término e falha a análise se o agente desconectar. A árvore Protobuf agrega totais completos medidos em cada diretório e usa campos `other_*` para a parte omitida da visualização; a interface apresenta treemap proporcional, maiores itens, erros de leitura e aviso explícito de totais parciais quando limites forem atingidos.
- políticas de diretórios por dispositivo para o módulo de arquivos: a tabela `device_file_policies` armazena regras separadas de leitura e escrita nos modos `unrestricted`, `allowlist` ou `denylist`, com até 32 raízes absolutas por regra; administradores consultam, substituem ou removem a configuração por `/devices/{id}/file-policy`, e o servidor aplica as regras antes de listagens, operações `mkdir`/`rename`/`delete`, transferências agente-agente, cópias recursivas, exclusões recursivas persistentes e uploads/downloads navegador-agente. Em `allowlist`, somente caminhos iguais ou descendentes das raízes são aceitos — lista vazia bloqueia todo o acesso daquele tipo; em `denylist`, caminhos iguais ou descendentes das raízes são rejeitados. Alterações são registradas como `device.file_policy_updated` e bloqueios como `device.file_access_denied`;
- autorização granular de arquivos em três níveis: a tabela `file_access_grants` mantém a política base por papel/dispositivo/caminho, enquanto `file_access_overrides` registra exceções por usuário em grupos ou dispositivos individuais com `deny`/`read`/`write`; exceção individual prevalece sobre grupo, grupo prevalece sobre papel e, entre vários grupos aplicáveis, a exceção mais restritiva vence. Administradores não dependem de concessões, escrita implica leitura, viewer tem escrita efetiva limitada a leitura e o RBAC é avaliado antes das políticas de diretório, que continuam sendo um limite independente para todos os papéis. Trabalhos persistentes são revalidados no despacho com o usuário criador, e operator/viewer só consultam/cancelam transferências, cópias recursivas e exclusões recursivas criadas pelo próprio usuário;
- estratégias explícitas de colisão em transferências e cópias recursivas: `fail` é o comportamento padrão, `overwrite` substitui arquivos regulares existentes e `rename` mantém ambos escolhendo automaticamente um sufixo como `arquivo (1).ext`; o campo legado `overwrite` continua aceito para compatibilidade, mas `collision_strategy` tem precedência quando informado. A estratégia `rename` exige agente de destino 0.2.5 ou superior porque o contrato passou a informar o caminho final confirmado pelo agente, que pode divergir do caminho solicitado;
- preservação compatível de metadados de arquivos regulares: agentes 0.2.5 ou superior informam data de modificação e bits de permissão da origem; o servidor os propaga ao destino quando houver representação compatível e o agente os aplica ao temporário antes da promoção final. Em Windows, os bits POSIX são apenas uma aproximação do atributo de somente leitura; por segurança, o servidor não converte os modos artificiais `0666`/`0444` de uma origem Windows em permissões POSIX world-writable de um destino Linux. ACLs, proprietário/grupo, atributos estendidos, fluxos alternativos e metadados de diretórios permanecem fora do escopo;
- compatibilidade de nomes em cópias recursivas para Windows: `incompatible_name_strategy=skip` mantém o comportamento seguro de ignorar entradas inválidas, enquanto `rename` sanitiza caracteres proibidos e protege nomes reservados do Windows. Colisões apenas por maiúsculas/minúsculas descobertas durante a expansão são ignoradas com `fail`/`overwrite` ou recebem sufixo automático com `rename`;

Limitações conscientes deste incremento:

- symlinks são identificados na listagem, mas são ignorados durante a cópia recursiva para evitar ciclos e escape acidental da árvore de origem; nomes incompatíveis com o sistema de destino são ignorados por padrão, com opção explícita de sanitização/renomeação para Windows; colisões apenas por maiúsculas/minúsculas descobertas na expansão são ignoradas nas estratégias `fail`/`overwrite` ou renomeadas quando `rename` estiver ativo;
- não há compactação/expansão automática de pastas nem preservação completa de metadados: a implementação cobre data de modificação e bits POSIX de permissão de arquivos regulares quando representáveis, mas não preserva ACLs, proprietário/grupo, atributos estendidos, fluxos alternativos, conteúdo de links simbólicos nem timestamps/permissões de diretórios;
- transferências navegador↔agente são vinculadas à conexão HTTP ativa do operador: fechar a página, cancelar ou reiniciar o servidor interrompe a operação sem fila durável; downloads são montados em memória no navegador antes de acionar a gravação local, então arquivos muito grandes podem pressionar memória da aba;
- a retomada parcial vale apenas para transferências agente-agente em que ambos os agentes são 0.2.4 ou superior e há progresso persistido com hash válido; ela economiza tráfego de rede, mas exige reler os prefixos locais da origem e do destino para validação criptográfica antes de continuar; transferências navegador↔agente, agentes mais antigos, pausa manual e limite de banda continuam sem retomada, e uma origem mutável não produz garantia de snapshot coerente em um único instante;
- a seleção múltipla Ctrl/Shift já permite copiar ou excluir arquivos em lote, mas não forma uma transação global: cada cópia é uma transferência independente e cada exclusão é executada sequencialmente, com relatório de falha parcial;
- o cancelamento de exclusão recursiva é cooperativo e verificado entre entradas: uma chamada de sistema já em execução pode atrasar a interrupção, entradas já removidas não são recuperáveis e a contagem `entries_processed` representa remoções tentadas, não prova de sucesso individual em caso de falha parcial; se o servidor reiniciar durante a execução, o trabalho é finalizado como interrompido/incerto após envio defensivo de cancelamento, sem afirmar o estado final do diretório;
- as políticas de diretórios são avaliadas lexicalmente pelo servidor antes de enviar a operação ao agente e são uma barreira operacional do módulo de arquivos, não uma sandbox completa do dispositivo: links simbólicos dentro de uma raiz permitida podem apontar para fora conforme a resolução do sistema operacional, e terminal remoto/comandos permanecem fora do escopo dessa política até que controles equivalentes sejam definidos; consentimento local interativo foi adiado e será reavaliado junto ao modelo futuro de autorização por usuário/grupo/dispositivo ou à fundação do desktop remoto;
- a análise de uso de disco é uma varredura operacional sob demanda, não um inventário contínuo nem um índice durável: resultados ficam somente em memória do servidor por retenção curta, são perdidos em reinício, podem ser parciais ao atingir o orçamento de entradas e subestimam totais quando permissões ou erros de sistema impedem a leitura; a varredura é sequencial e ritmada para controlar impacto, mas ainda pode gerar I/O significativo em árvores grandes e deve ser iniciada conscientemente pelo operador;
- o teste de velocidade dispositivo–servidor mede o canal DMC no momento da execução e não é um benchmark contínuo nem uma medida isolada de hardware: WebSocket/Protobuf/TLS, processamento de agente/servidor, proxies, VPNs, inspeção de rede, concorrência de terminal/transferências e shaping podem influenciar o resultado; por usar o canal operacional compartilhado, a transmissão pode consumir temporariamente a capacidade disponível para outras operações e deve ser executada com confirmação consciente. O cancelamento é cooperativo, dados já em trânsito podem ser recebidos antes da interrupção e o histórico em memória desaparece em reinício do servidor;
- a escrita final usa arquivo temporário no mesmo diretório de destino e renomeação local; ela não equivale a uma transação distribuída entre os dois agentes.

Essas limitações devem ser removidas progressivamente antes de considerar completo o requisito funcional amplo da seção 12.2.

## 13. Desktop remoto

### 13.1 Objetivo técnico

A experiência deve aproximar-se de ferramentas comerciais de acesso remoto dentro das limitações do navegador, do sistema operacional local e do sistema operacional remoto.

Implementação preparatória na versão 0.2.26: antes do streaming WebRTC, o produto passa a ter captura estática, explícita e sob demanda da sessão gráfica ativa em Windows/Linux. Cada imagem é solicitada individualmente pelo console após confirmação do operador, exige agente 0.2.26 ou superior, permissão RBAC `desktop` e a política servidor-wide de indicação/consentimento local já usada por terminal/comandos. No Windows, o serviço identifica uma sessão interativa com usuário pelas APIs WTS e executa um helper dentro dessa sessão para captura GDI da área virtual completa; o helper verifica o desktop de entrada e falha explicitamente em tela bloqueada, desktop seguro de credenciais/UAC ou ausência de sessão. No Linux, o agente identifica sessão gráfica `x11`/`wayland` pelo systemd-logind, executa a ferramenta no contexto do usuário com `DISPLAY`/`WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR` e barramento de sessão, e usa mecanismos legítimos disponíveis: ImageMagick `import` em X11, `grim` em Wayland/wlroots, `gnome-screenshot` ou KDE `spectacle` conforme o ambiente. Não há captura direta PipeWire/portal nem promessa universal de Wayland nesta fatia; ausência de ferramenta, sessão bloqueada ou recusa do ambiente aparece como erro explícito. Quando uma ferramenta Linux exigir arquivo temporário, a leitura desse arquivo também é delegada a um processo com as credenciais do usuário da sessão, evitando que substituição do caminho temporário vire leitura arbitrária com os privilégios do serviço.

Ampliação Linux na versão 0.2.27: em sessões X11, o agente passa a capturar nativamente pelo protocolo X11 implementado no próprio binário (biblioteca Go pura xgb), sem nenhuma dependência de pacotes no dispositivo. A captura executa como subprocesso auxiliar com as credenciais e o ambiente do usuário da sessão — nunca como root — usando o cookie Xauthority do usuário (incluindo caminhos GDM/SDDM), lendo a janela raiz em depth 24 com ativação de big-requests e recusa explícita de formatos de pixel fora do suportado. Em sessões Wayland a captura nativa não é candidata, por limitação física do protocolo. O agente também passa a sondar capacidades sob demanda — tipo/usuário da sessão, ambiente de desktop detectado por processos, distribuição, métodos utilizáveis e viabilidade de instalação — e o operador pode escolher o método de captura entre os anunciados, validado por whitelist no servidor, com seleção automática como padrão e falha explícita quando o método forçado é inaplicável à sessão. Para GNOME/Wayland — plataforma que deliberadamente bloqueia captura silenciosa por terceiros, confirmado em laboratório com `AccessDenied` inclusive na interface D-Bus do shell — administradores podem instalar remotamente o gnome-screenshot pelo console: o agente aplica whitelist rígida aceitando somente esse pacote, usa apt-get não interativo com timeout e retentativa após `apt-get update`, confirma a presença executável após a instalação e retorna somente o final sanitizado da saída. A instalação é restrita a administradores, auditada em solicitação e resultado, serializada por mutex no agente e falha na desconexão; registros ficam somente em memória por até dez minutos. A instalação assistida é a resposta legítima ao desenho da plataforma, não um contorno: o gnome-screenshot possui a identidade de barramento confiável pelo shell, e a captura continua sujeita ao consentimento/indicação local da política.

A imagem final é JPEG redimensionado proporcionalmente dentro dos limites escolhidos, com qualidade/dimensões reduzidas quando necessário para permanecer sob 3 MiB. O servidor permite uma captura ativa por dispositivo e quatro globais, aplica timeout, falha a operação se o agente desconectar, mantém metadados/bytes somente em memória por até dois minutos e nunca grava a captura em SQLite ou disco. Operadores não administradores só consultam capturas que criaram; administradores podem acessar capturas retidas para operação/auditoria. Auditoria registra solicitação, resultado e cada acesso ao JPEG, sempre sem armazenar a imagem. Esta etapa não é streaming contínuo, não envia mouse/teclado, não implementa política unattended, não seleciona monitor individual e não substitui os requisitos WebRTC abaixo; ela serve para validar captura real, sessões, privacidade, transporte, autorização e interface antes da fundação interativa.

Implementação da fundação na versão 0.4.0: antes do transporte WebRTC, o produto passa a ter **visualização remota contínua somente leitura** da sessão gráfica ativa em Windows/Linux, decidida no ADR `0003-desktop-remoto-mjpeg-antes-webrtc.md`. O streaming usa frames JPEG com detecção de mudanças por tiles (64×64) sobre o quadro escalado, transportados pelo canal autenticado agente–servidor já existente e retransmitidos em memória ao navegador por WebSocket dedicado, onde um canvas monta os tiles decodificados. A escolha do MJPEG-over-websocket como primeira fatia se deve ao reúso de cerca de 90% da infraestrutura (captura por tiles, pipeline de encoding, relay, consentimento, auditoria, controles e renderização) na migração posterior para WebRTC/H.264, ao mesmo tempo em que entrega valor imediato de visualização. No Windows, a captura contínua executa em helper GDI dedicado dentro da sessão interativa; em Linux X11, em helper nativo sem dependências; em GNOME/Wayland o streaming contínuo não está disponível nesta etapa — o modo degradado pelo portal XDG em loop foi implementado na 0.4.0 e removido na 0.4.1 após a validação de campo demonstrar que o uso contínuo da API Screenshot derruba o xdg-desktop-portal-gnome com segfault (bug upstream Ubuntu #2125128; ver atualização do ADR 0003). Streaming em Wayland depende de PipeWire/portal RemoteDesktop, que passa a ser pré-requisito da plataforma para esta release. O servidor admite uma sessão ativa por dispositivo com limite global, aplica a política de consentimento vigente e a permissão RBAC `desktop`, audita início/fim/anexos, nunca persiste frames, descarta frames atrasados para visualizadores lentos e encerra a sessão quando o visualizador desconecta. O visualizador reporta estatísticas de decodificação que alimentam controle adaptativo de taxa/qualidade, e o operador ajusta ambos ao vivo. Não há input de mouse/teclado, seleção de monitor, política unattended nem áudio nesta etapa — todos permanecem no escopo das fases seguintes.

Implementação de campo nas versões 0.4.1/0.5.0: a 0.4.1 corrigiu o consumo concorrente do stdin dos helpers que quebrava ajustes ao vivo/encerramento, registrou a rota de listagem de sessões e removeu o streaming contínuo Wayland por portal XDG porque chamadas repetidas à API Screenshot derrubavam o `xdg-desktop-portal-gnome`; captura estática ocasional pelo portal permanece válida. Na 0.5.0, o transporte da perna servidor↔navegador passou a usar WebRTC/H.264 conforme ADR `0004-webrtc-h264-metade-certa.md`: em Windows, helper nativo Rust/Media Foundation captura GDI na sessão do usuário, converte para NV12 e produz bitstream H.264 pelo canal WSS autenticado já existente; o servidor repacotiza esse bitstream em RTP com ICE-lite/multiplexação UDP configurável e o navegador decodifica por RTCPeerConnection/`<video>`, inclusive com PLI para keyframes e estatísticas por `getStats`. Não há ICE/DTLS/TURN no dispositivo nem novo requisito de rede para o agente. O codec jpeg-tiles continua como fallback universal e é o caminho restante onde H.264 ainda não existe — em particular fora do helper Windows desta fatia. Criação de sessão H.264 exige Windows e agente 0.5.0 ou superior. A validação da versão mediu redução de banda da ordem de 20–30× em conteúdo real, mas a captura GDI daquela versão limitava taxa/fluidez.

Nas versões 0.5.0 a 0.7.7, a fundação de captura evoluiu para desktop remoto interativo Windows: WebRTC/H.264 no caminho preferencial, fallback jpeg-tiles sobre TCP/WebSocket quando UDP/WebRTC não é alcançável, captura DXGI Desktop Duplication com fallback GDI, controle adaptativo bidirecional, dirty-rects, reescala em GPU, cursor em canal separado, modo somente visualização por padrão, controle consciente de mouse/teclado com RBAC `desktop_control`, scan codes, compensação destro/canhoto e execução dos helpers como SYSTEM na sessão interativa para alcançar aplicativos elevados, UAC e tela de logon. Desde a trilha 0.8.x o pipeline H.264/Rust também acompanha o desktop de input: o helper porta o `followInputDesktop` por thread (loop de captura e injeção), alterna DXGI↔GDI conforme o desktop ativo — DXGI não opera sobre o desktop seguro — e recria o backend a cada transição, com IDR forçado no primeiro quadro; paridade com o jpeg-tiles validada em campo sobre a transição real de SAS. Controle Linux X11, PipeWire/Wayland, multissessão e áudio seguem pendentes conforme este capítulo e o roadmap; a indicação visual local (faixa persistente visualização/controle) e a política unattended (permissão `unattended` separada) foram implementadas na trilha 0.8.x.

Implementação multi-monitor Windows na versão 0.7.8, decidida no ADR `0006-geometria-multi-monitor-desktop-remoto-windows.md`: o operador pode escolher antes da sessão o monitor primário, um monitor individual da topologia atual ou todos os monitores. Displays Windows passam a carregar posição `(x,y)` no desktop virtual — inclusive coordenadas negativas —, resolução, frequência, primário, DPI/escala e nome operacional de dispositivo `\\.\DISPLAYn`. Esse nome identifica a topologia corrente, não o monitor físico permanentemente. O helper H.264/Rust seleciona saídas DXGI individuais pelo dispositivo correto, identifica o primário pela origem `(0,0)` e usa GDI para o modo de todos os monitores ou para saídas rotacionadas; o pipeline jpeg-tiles recorta exatamente a mesma região. O input permanece normalizado em frações relativas ao vídeo entregue e é convertido no agente para pixels da região, origem virtual absoluta e `SendInput` com `MOUSEEVENTF_VIRTUALDESK`; coordenadas fora da região, NaN/infinito ou geometria inválida são rejeitadas sem saturação. O cursor separado usa posição física por `GetPhysicalCursorPos` em thread com awareness por monitor e é convertido para coordenadas locais da mesma região. A seleção é fixa durante a sessão e mudanças de topologia exigem recriação ou falha explícita, impedindo tradução por geometria divergente da imagem. Um compositor DXGI multi-output e a eliminação/otimização de espaços vazios da moldura da área virtual permanecem como melhorias posteriores.

### 13.2 Arquitetura selecionada

A arquitetura principal de desktop remoto será baseada em **WebRTC**.

Decisões:

- vídeo transmitido por WebRTC;
- input de teclado/mouse e mensagens de controle por RTCDataChannel ou canal de controle associado;
- áudio por WebRTC quando implementado;
- **H.264** como codec inicial preferencial, usando codificação de hardware do sistema quando disponível;
- fallback de software compatível com licenciamento adequado, como OpenH264, quando necessário;
- **Opus** para áudio;
- H.265/HEVC não será usado na primeira implementação devido a complexidade de suporte e licenciamento;
- VP9/AV1 poderão ser avaliados como otimizações posteriores, não como requisito inicial;
- o servidor DMC atuará como endpoint de sinalização e gateway de mídia integrado quando navegador e agente não puderem se conectar diretamente;
- não será criado um serviço de relay independente na primeira versão do produto; a função de mídia necessária ao desktop remoto será parte do servidor/gateway quando a Fase 3 for implementada;
- captura e injeção de input serão implementadas por helpers nativos isolados por sistema operacional.

A escolha de WebRTC se deve ao suporte nativo dos navegadores, criptografia, adaptação de mídia, controle de jitter/latência e maturidade do ecossistema. A implementação deverá medir latência, CPU/GPU, banda e qualidade antes de liberar o recurso como estável.

Requisitos mínimos de validação antes da Fase 3:

- prova de captura Windows em sessão interativa;
- prova de captura Linux X11 e Wayland/PipeWire;
- benchmark H.264 com e sem hardware encoding;
- teste de input/layouts internacionais;
- teste de múltiplos monitores;
- teste em conexões com perda, latência e banda limitada;
- validação de segurança/consentimento/indicador local.

### 13.3 Teclado

- O navegador pode impedir captura de alguns atalhos reservados.
- A interface deve oferecer envio explícito de teclas especiais e combinações administrativas.
- O agente remoto deve interpretar scancodes/keycodes de forma segura.
- Layouts internacionais e IMEs devem ser tratados.
- Ctrl+Alt+Del/SAS no Windows possui restrições especiais e pode exigir componente privilegiado.

### 13.4 Gamepad

Gamepad não faz parte da versão inicial. Quando implementado:

- o navegador poderá usar Gamepad API;
- os eventos serão transmitidos ao agente remoto;
- o agente precisará criar dispositivo virtual compatível ou usar APIs específicas do sistema;
- no Windows pode ser necessário driver virtual assinado;
- no Linux pode ser possível usar uinput/evdev;
- suporte macOS/mobile será avaliado separadamente.

### 13.5 Companion app

Um companion app desktop opcional está planejado como item final da release 0.9.x do roadmap executivo (antecipado de 1.x+ por decisão do mantenedor em 2026-12-29), para cenários em que o navegador não oferecer capacidade adequada, por exemplo:

- captura completa de atalhos;
- integração avançada de clipboard;
- acesso local a arquivos;
- gamepad de baixa latência;
- multi-monitor avançado;
- impressão ou dispositivos USB redirecionados;
- experiência nativa de janelas.

O companion autentica o servidor pela identidade **Ed25519** — fingerprint embarcado no pacote/bundle de instalação ou conferido no primeiro acesso, no mesmo modelo do enrollment de agentes — sobre TLS 1.3, dispensando certificado válido por CA e atendendo redes internas sem domínio/certificado público.

Quando atuar apenas como console do operador, o companion app não será tratado como dispositivo administrado e não consumirá licença por si só. Se o mesmo computador também tiver agente cadastrado para administração ou uso como endpoint permanente de transferência, contará normalmente como dispositivo. As capacidades locais do companion deverão operar no contexto e com as permissões do usuário operador, sem contornar a segurança do sistema operacional.

### 13.6 Comunicação técnico–usuário

Ordem planejada após a estabilização da captura/controle:

1. **chat textual** entre operador e usuário local, usando canal autenticado associado à sessão remota ou RTCDataChannel;
2. **chamada de áudio** bidirecional usando WebRTC/Opus, com seleção de microfone/alto-falante quando viável, indicação de captura e controle de encerramento;
3. **chamada de vídeo** bidirecional quando câmera, drivers, permissões e sessão interativa permitirem.

Esses recursos são de comunicação entre pessoas e não devem ser confundidos com a transmissão do áudio da área de trabalho remota. A captura de microfone/câmera exige consentimento e indicação visível, deve ser encerrada com a sessão ou chamada e não pode ser presumida em modo unattended. Em dispositivos sem usuário, a interface deve omitir ou desabilitar esses controles.

### 13.7 Integração RDP

A integração RDP será alternativa complementar, não substituta do desktop remoto WebRTC. Requisitos planejados:

- detectar e exibir quando o dispositivo Windows/edition/configuração suportar RDP de forma utilizável; suporte a outras implementações RDP será avaliado separadamente;
- oferecer geração de arquivo `.rdp`, uso de esquema/protocolo registrado ou integração com o companion app (planejado na 0.9.x); o navegador não executa RDP nativamente;
- não armazenar senha do usuário Windows nem contornar NLA/credenciais locais na primeira versão;
- registrar abertura da ação no DMC e exigir permissão apropriada;
- documentar portas, exposição de rede e implicações de segurança, evitando incentivar exposição direta insegura de RDP à internet;
- tunelamento RDP pelo servidor/companion poderá ser avaliado como evolução posterior, com criptografia e autorização equivalentes às demais sessões.

### 13.8 Mosaico de telas

O mosaico será recurso de monitoramento visual posterior à estabilização do desktop remoto. Requisitos planejados:

- grades quadradas de 4, 9, 16 ou 25 posições;
- seleção manual de dispositivos para cada posição e possibilidade de layouts salvos;
- atualização por capturas periódicas em intervalo configurável, em vez de streaming contínuo em tempo real de todos os quadros;
- o intervalo padrão e os limites de banda/CPU serão definidos por benchmark antes da implementação;
- cada quadro deve indicar estado de atualização, falha e última captura;
- clicar em um quadro poderá abrir a sessão completa do dispositivo;
- o recurso é somente visualização; controle deve continuar exigindo sessão individual autorizada.

### 13.9 Sessões gráficas, monitores e modos de operação

A conclusão do controle de mouse/teclado exige que o pipeline represente explicitamente a geometria da sessão remota. Na implementação Windows da versão 0.7.8, o agente informa monitores disponíveis, posição absoluta no desktop virtual, resolução, escala/DPI, frequência e flag de primário; a interface oferece seleção de monitor individual ou de todos os monitores antes da sessão; e as coordenadas de mouse são convertidas para a geometria absoluta correta antes da injeção. No modo de monitor individual, somente a área autorizada é capturada e qualquer coordenada fora dela é rejeitada. No modo de todos os monitores, a implementação inicial usa a moldura retangular da área virtual: espaços vazios podem existir em topologias não retangulares e ainda não são eliminados por composição avançada, embora a compressão reduza seu custo prático. Orientação não é exposta como campo separado de inventário nesta etapa; saídas DXGI rotacionadas recaem para GDI, cuja geometria já corresponde ao desktop virtual orientado pelo Windows, e um futuro compositor DXGI multi-output deverá modelar rotação explicitamente. Os requisitos gerais desta seção continuam valendo para Linux, multissessão e futuras otimizações.

Em dispositivos com múltiplas sessões gráficas simultâneas, como Windows Terminal Server/RDS, a evolução planejada é enumerar sessões legítimas por APIs da plataforma e permitir que o operador escolha qual sessão será visualizada/controlada. Windows é a plataforma prioritária por expor sessões por WTS/RDS; Linux dependerá do compositor, logind, display manager e das restrições de X11/Wayland, sem promessa uniforme. A implementação deve executar helpers dentro da sessão selecionada, aplicar consentimento/indicação àquela sessão, impedir vazamento de input para outra sessão e documentar limites de desktops seguros, UAC, tela bloqueada e sessões desconectadas. A primeira versão do controle pode permanecer restrita à sessão gráfica ativa/previamente suportada, desde que identifique essa sessão e declare explicitamente a indisponibilidade de seleção; a seleção multissessão entra como primeira evolução posterior ao controle completo.

O modo **somente visualização** deve permanecer disponível mesmo depois da implementação do controle. Por segurança operacional, novas sessões devem iniciar preferencialmente sem injeção de mouse/teclado, cabendo ao operador habilitar o controle conscientemente. A evolução de RBAC deve separar permissão de visualizar da permissão de controlar, de modo que um técnico possa observar sem receber capacidade de interação. Alterações entre visualização e controle devem ser registradas em auditoria.

### 13.10 Áudio remoto, tela cheia e fidelidade de input

O **áudio remoto do sistema** permitirá ao operador ouvir o som reproduzido pelo dispositivo controlado, quando a plataforma oferecer captura legítima de saída/loopback ou mecanismo equivalente. Ele é distinto da chamada de áudio técnico–usuário: não implica captura de microfone nem comunicação bidirecional. A implementação deve ser opt-in por sessão, usar Opus/WebRTC quando viável, oferecer controle de ativação/volume local do operador, respeitar consentimento/política de unattended e declarar indisponibilidade onde o sistema operacional não permitir captura confiável. Nenhum áudio deve ser capturado implicitamente apenas porque a vídeo-sessão está aberta.

O modo de tela cheia deverá evoluir para reduzir a interceptação local de teclas especiais usando Fullscreen API com `keyboardLock` e/ou `navigator.keyboard.lock()` quando o navegador, HTTPS, gesto do usuário e sistema operacional permitirem. Essa API foi concebida para experiências de acesso remoto em tela cheia, mas não é baseline em todos os navegadores e só captura teclas cedidas pelo sistema operacional. Portanto, não se deve prometer captura universal de Ctrl+Alt+Del, teclas de segurança, atalhos de troca de sessão ou combinações reservadas pelo sistema local. Para essas exceções, a interface manterá botões explícitos de envio quando o agente/plataforma remota suportar a ação de forma legítima.

A semântica padrão de mouse deve seguir o computador do operador, não a configuração destro/canhoto do computador remoto. Eventos web modernos já representam `button=0` como botão lógico principal e `button=2` como secundário, mesmo quando o usuário local inverteu os botões físicos; o console deve transmitir essas ações lógicas sem tentar inferir o lado físico do mouse. O agente remoto, por sua vez, deve injetar o resultado lógico pretendido independentemente da inversão configurada no sistema remoto. No Windows, isso exige considerar o estado de troca de botões — por exemplo `SM_SWAPBUTTON` e o comportamento de `SendInput` — ao escolher os flags de injeção; em Linux dependerá de X11/Wayland/compositor e do mecanismo de input. O requisito deve ser validado em matriz destro/canhoto local × destro/canhoto remoto. Se uma plataforma não permitir determinar/compensar essa inversão de forma confiável, a limitação deverá ser explícita em vez de produzir cliques invertidos silenciosamente.

## 14. Licenciamento técnico

> **Estado:** mecanismo opt-in, desativado por padrão (`licensing.enabled=false`, ADR 0008). No modo padrão não há ativação, renovação nem portão de aprovação por capacidade; o servidor reporta status `unmanaged` e as operações de licenciamento retornam `licensing_disabled`. A seção descreve o mecanismo preservado para eventual serviço futuro.

As regras estão em `docs/licensing/licenciamento.md`. Esta seção resume implicações de implementação.

### 14.1 Componentes

- Cliente de licenciamento no servidor.
- Banco local de estado de licença.
- Verificador de token.
- Serviço comercial remoto.
- Registro de instalação e instância de ativação.
- Auditoria de licenciamento.

### 14.2 Token

- Formato definitivo: **JWS/JWT compacto assinado com Ed25519/EdDSA**.
- Chave pública incorporada ao servidor.
- Rotação de chaves por identificador `kid`.
- Revogação por lista, versão de licença e renovação.
- Anti-rollback por contador/versão persistente.
- Validade técnica inicial de 7 dias.
- Tolerância de clock skew de até 2 minutos na validação temporal do token, sem eliminar a exigência operacional de relógio sincronizado.
- Renovação automática a cada 24 horas quando houver conectividade.
- Tolerância operacional de até 30 dias contados da última validação online bem-sucedida.

### 14.3 Operação offline

- Renovação periódica automática.
- Grace period conforme política aprovada.
- Interface exibe estado: válido, renovação pendente, tolerância, vencido, revogado.
- Alterações comerciais, aumento de capacidade, restauração/migração e regularização de licença exigem conectividade online.
- Ativações de novos dispositivos dentro da capacidade já licenciada podem ser permitidas durante a tolerância e posteriormente reconciliadas, sujeitas a limites antifraude.
- Após o fim da tolerância, o servidor entra em modo restrito conforme `docs/licensing/licenciamento.md`.

### 14.4 Proteção contra bypass

Deve ser reconhecido que software self-hosted não pode impedir totalmente modificação por usuário avançado. A proteção será em camadas:

- assinatura criptográfica;
- renovação curta;
- vinculação a instalação;
- validação de dispositivos;
- códigos de ativação;
- detecção de clones;
- revogação;
- binários e atualizações assinados;
- hardening/ofuscação complementar;
- termos contratuais.

## 15. Backup, restauração e migração

### 15.1 Conteúdo do backup

Backup completo deve incluir:

- banco de dados;
- configurações;
- identidade do servidor;
- chaves/certificados;
- credenciais necessárias;
- estado de licenciamento;
- políticas e permissões;
- histórico/auditoria;
- metadados de versão;
- checksums e manifesto.

### 15.2 Criptografia

Decisões definidas:

- Criptografia autenticada com **XChaCha20-Poly1305** para backups.
- Implementação streaming/chunked para permitir arquivos grandes sem carregar todo o backup em memória.
- Chave derivada de senha com **Argon2id** quando proteção por senha for usada.
- Opção de chave externa/arquivo de chave.
- Autenticação de integridade obrigatória.
- Manifesto assinado ou autenticado.
- SHA-256 para checksums de chunks e integridade complementar.
- Se a senha/chave do backup for perdida, o backup não poderá ser recuperado; isso deve ser comunicado claramente no fluxo de criação.
- A senha/chave não deve ser enviada ao serviço comercial nem armazenada em texto claro no servidor.

AES-256-GCM poderá ser usado internamente quando exigido por biblioteca ou integração específica, mas XChaCha20-Poly1305 é o padrão do formato de backup por sua maior tolerância a uso de nonce aleatório em construção chunked.

### 15.3 Operação

- Backup manual e agendado.
- Teste/verificação de backup.
- Exportação para local escolhido pelo cliente.
- Criptografia antes de sair do servidor.
- Alertas de falha.
- Retenção configurável.

### 15.4 Restauração

A restauração deve:

1. Verificar senha/chave.
2. Validar integridade.
3. Validar versão.
4. Preparar migração de banco.
5. Restaurar em modo seguro.
6. Exigir decisão de continuidade ou migração.
7. Validar licença online antes de operação completa.

### 15.5 Migração

Conforme licenciamento:

- administrador confirma que o servidor antigo será revogado;
- titular da conta comercial confirma a migração no portal com MFA/step-up authentication;
- nova instância de ativação é registrada;
- licença é transferida;
- titular é notificado por e-mail;
- antigo é bloqueado ao tentar renovar;
- se offline, expira após validade/tolerância.

### 15.6 Migração assistida de dispositivos entre servidores

Além da migração de instalação por restauração de backup, o DMC deverá suportar transferência operacional de agentes já administrados para outro servidor com endereço e identidade diferentes. O caso típico é substituir o servidor sem preservar/restaurar o banco antigo ou dividir/mover parte da frota. O escopo inicial não transfere histórico, anotações, permissões ou grupos já existentes no servidor de origem; ele move o controle operacional dos agentes, que ingressam no destino como novos autorregistros pendentes de aprovação.

Requisitos planejados:

- seleção de um dispositivo individual, de todos os dispositivos de um grupo ou de toda a frota elegível;
- geração no servidor de destino de um bundle/código de enrollment com validade curta, usos limitados, fingerprint do servidor e endereço correto, evitando digitação manual confiável cega;
- importação/confirmação desse bundle no servidor de origem por administrador autorizado com step-up authentication, confirmação explícita do escopo e auditoria;
- envio de instrução de migração pelo canal autenticado já existente, contendo endereço, fingerprint, código e identificador de correlação da migração;
- agente preserva a configuração do servidor anterior até concluir ou descartar a tentativa, permitindo retorno controlado quando o destino estiver inalcançável, o fingerprint não conferir, o código falhar ou a migração for cancelada antes da troca definitiva;
- no servidor de destino, cada agente entra como dispositivo aguardando aprovação, sem capacidade administrativa e sem consumo de licença até aprovação, como ocorre com autorregistros novos;
- durante uma janela limitada e explicitamente registrada, o agente poderá manter ou restabelecer contato com a origem enquanto conclui o autorregistro no destino; essa dupla conectividade transitória não configura dupla administração porque o destino pendente não pode ser administrado;
- aprovação individual ou em lote no destino deve validar capacidade licenciada e concluir o corte operacional; ao receber as credenciais efetivas do destino, o agente deverá notificar a origem sempre que possível antes de desativar o vínculo anterior, e rejeição deve orientar retorno ao servidor de origem enquanto as credenciais antigas ainda forem válidas;
- servidor de origem deve apresentar progresso por dispositivo — pendente, contatando destino, aguardando aprovação, concluído, falhou, revertido — sem apagar automaticamente o registro original até confirmação segura de conclusão; se a notificação final for perdida, deverá existir reconciliação manual/timeout documentado em vez de exclusão silenciosa;
- após conclusão, a remoção/liberação do registro no servidor de origem deve exigir confirmação e ser auditada, evitando dupla administração simultânea e consumo duplicado de licenças;
- operações em massa devem ter limites de concorrência, timeout, retomada/estado persistente e tratamento explícito de dispositivos offline, que poderão receber a instrução somente quando reconectarem;
- a migração não deve contornar aprovação manual no destino nem transformar servidor comprometido em mecanismo silencioso de redirecionamento irreversível; step-up, fingerprint, validade curta, auditoria e possibilidade de cancelamento são controles mínimos.

A implementação deve ser avaliada em ADR antes do desenvolvimento, porque altera o modelo operacional de enrollment e pode exigir estado de migração no agente, mensagens novas no protocolo e reconciliação entre dois servidores independentes. O momento planejado é a frente operacional posterior aos controles avançados imediatos do desktop remoto, antes da expansão colaborativa e da release de produção formal.

## 16. Requisitos de hardware, software e conectividade

Os valores abaixo são recomendações iniciais e devem ser validados em testes reais.

### 16.1 Servidor — software

Suporte inicial definido:

- Ubuntu Server 22.04 LTS e 24.04 LTS x64.
- Ubuntu Server 22.04 LTS e 24.04 LTS ARM64 em suporte inicial controlado a partir da versão 0.2.7, para ambientes validados; a arquitetura Linux principal permanece x64/amd64 nesta etapa.
- Windows Server 2022 e 2025 x64.
- Windows 11 Pro/Enterprise x64 apenas para laboratório, avaliação ou pequenas instalações não críticas.
- Outras distribuições Linux poderão ser adicionadas após validação.

Requisitos:

- sistema com TLS/certificados atualizados;
- relógio sincronizado;
- acesso de saída HTTPS ao serviço de licenciamento;
- permissões para criar serviço/daemon;
- espaço para banco, logs, backups e pacotes.

### 16.2 Servidor — dimensionamento inicial

| Porte estimado | Dispositivos | Sessões remotas simultâneas | CPU | RAM | Disco inicial | Rede recomendada |
|---|---:|---:|---:|---:|---:|---:|
| Pequeno | até 50 | até 2 | 2 vCPU | 4 GB | 80 GB SSD | 10 Mbps simétricos |
| Médio | até 250 | até 10 | 4 vCPU | 8 GB | 200 GB SSD | 50 Mbps simétricos |
| Grande | até 1.000 | até 25 | 8 vCPU | 16 GB | 500 GB SSD/NVMe | 200 Mbps simétricos |

Observações:

- Desktop remoto pode aumentar significativamente CPU/GPU/rede.
- Hardware encoding reduz consumo de CPU.
- Retenção longa de métricas aumenta uso de disco.
- Instalações grandes devem usar o perfil PostgreSQL e arquitetura validada quando esse perfil estiver disponível.
- Esses números são estimativas de partida, não garantias.

### 16.3 Agente desktop — software

Inicial:

- Windows 11 x64 e Windows Server 2022+ como plataformas principais; Windows 10 somente em edições LTSC/ESU ainda suportadas, como compatibilidade legada.
- Linux x64 com systemd, inicialmente Ubuntu 22.04/24.04 e Debian 12.
- macOS 13+ em fase posterior, sujeito a validação.

Futuro:

- outras distribuições Linux;
- arquiteturas ARM64 conforme demanda.

### 16.4 Agente desktop — hardware mínimo recomendado

- CPU compatível com sistema operacional.
- 150 MB de RAM disponível para operação básica em idle.
- 250 MB de disco para binários, logs e atualização.
- Conectividade TCP de saída para o servidor.
- Sincronização de relógio.

Para desktop remoto, hardware adicional pode ser necessário conforme resolução, frame rate e codec.

### 16.5 Mobile — requisitos futuros

Android:

- Android 10+ como versão mínima inicial;
- capacidades avançadas podem exigir Android Enterprise, Device Owner ou configurações corporativas.

iOS/iPadOS:

- iOS/iPadOS 16+ como versão mínima inicial planejada;
- recursos corporativos dependerão de MDM e restrições da Apple.

## 17. Metas quantitativas de desempenho

São metas iniciais baseadas em níveis geralmente toleráveis/aceitáveis de mercado. Devem ser ajustadas após benchmarks e uso real.

### 17.1 Agente

| Métrica | Meta inicial |
|---|---:|
| CPU média em idle | < 0,5% em hardware desktop moderno |
| CPU média com monitoramento normal | < 2% |
| RAM em idle | < 100 MB preferencial, máximo alvo 150 MB |
| Rede em idle | < 0,25 KB/s média por agente com coleta padrão, excluindo atualizações e sessões interativas |
| Impacto percebido no sistema | Não perceptível em operação normal |
| Reconexão após queda | Início em até 5 s, backoff controlado |

### 17.2 Interface e API

| Métrica | Meta inicial |
|---|---:|
| Operações comuns de API em LAN | p95 < 300 ms |
| Lista de dispositivos em instalação média | p95 < 2 s |
| Abertura de painel de dispositivo | p95 < 2 s |
| Latência de comando terminal em LAN | p95 < 100 ms |
| Latência de comando terminal em internet boa | p95 < 250 ms |
| Envio de comando para agente online | p95 < 2 s |

### 17.3 Transferência de arquivos

| Métrica | Meta inicial |
|---|---:|
| Aproveitamento de banda disponível | >= 60% do gargalo em condições normais |
| Retomada | Sem reiniciar arquivo do zero |
| Verificação de integridade | Obrigatória por chunks/arquivo |
| Overhead de criptografia | Minimizado e medido em benchmark |

### 17.4 Desktop remoto — metas futuras

| Métrica | Meta inicial |
|---|---:|
| Latência glass-to-glass em LAN | < 80 ms quando possível |
| Latência em internet boa | < 150 ms quando possível |
| 1080p 30 fps | 2 a 5 Mbps em conteúdo típico |
| 1080p 60 fps | 6 a 12 Mbps em conteúdo típico |
| Tempo para iniciar sessão | < 5 s em condições normais |

### 17.5 Capacidade do servidor

Metas de validação iniciais:

- 50 dispositivos com configuração pequena;
- 250 dispositivos com configuração média;
- 1.000 dispositivos com configuração grande e arquitetura adequada;
- validação adicional para sessões simultâneas de desktop remoto.

## 18. Estratégia de versionamento

### 18.1 Versões

Adotar versionamento semântico:

```text
MAJOR.MINOR.PATCH
```

- **MAJOR:** mudanças incompatíveis ou migrações significativas.
- **MINOR:** novos recursos compatíveis.
- **PATCH:** correções e segurança sem mudança funcional incompatível.

### 18.2 Canais

- **Internal:** desenvolvimento e validação interna.
- **Beta:** clientes/testadores opt-in.
- **Stable:** uso geral.
- **LTS:** a introduzir quando o DMC estiver maduro.

Cadência inicial definida: versões minor a cada 4 a 8 semanas durante a evolução ativa do DMC, patches conforme necessidade e patches de segurança fora do ciclo quando houver vulnerabilidade relevante. A cadência final poderá ser ajustada conforme maturidade, capacidade da equipe e impacto operacional para os clientes.

### 18.3 Compatibilidade servidor/agente

Política definida:

- O agente não deve ser mais novo que o servidor, exceto quando explicitamente suportado.
- O servidor deve aceitar agentes da mesma minor e até duas minors anteriores.
- Versões muito antigas devem ser bloqueadas ou atualizadas.
- A interface deve indicar agentes fora de suporte.
- Protocolo de agente deve ter versionamento próprio.
- O servidor deve poder atualizar agentes automaticamente.

Exemplo conceitual:

- Servidor 1.4 aceita agentes 1.2, 1.3 e 1.4.
- Agente 1.5 conectando a servidor 1.4 deve ser recusado com orientação de atualização do servidor.

### 18.4 API pública

- APIs públicas devem ser versionadas, por exemplo `/api/v1`.
- Campos novos compatíveis podem ser adicionados em minor.
- Remoções ou mudanças incompatíveis exigem nova versão ou período de depreciação.
- Depreciações devem ser comunicadas com pelo menos duas versões minor de antecedência quando possível.

### 18.5 Atualizações

- Pacotes assinados.
- Verificação antes da instalação.
- Atualização manual, automática opcional ou agendada.
- Grupos/anel de atualização.
- Agente deve preservar conectividade sempre que possível.
- Rollback/modo de recuperação deve existir para falhas críticas.

### 18.6 Banco de dados

- Migrações versionadas.
- Backup obrigatório antes de upgrade por padrão; a execução sem backup deve exigir confirmação explícita e ser auditada.
- Migrações forward-only sempre que possível.
- Documentação clara quando downgrade não for suportado.

### 18.7 Versionamento contratual e EULA

O EULA da fase Beta terá identificador de versão contratual, data de vigência, URL pública imutável e hash/conteúdo arquivado, independentemente da versão semântica do software. Toda criação ou edição do contrato exigirá uma nova versão coordenada do sistema — no mínimo um incremento de patch publicado como release coordenada dos artefatos distribuídos do produto — mesmo quando não houver nenhuma alteração funcional e os binários forem equivalentes. Essa regra cria uma relação auditável entre a versão instalada/atualizada e a versão contratual que passa a vigorar a partir dela.

O catálogo do portal e os metadados de atualização consultados pelo servidor deverão informar a versão contratual e a URL pública correspondente. Quando uma atualização estiver associada a novo contrato, a interface do servidor deverá avisar antes da confirmação que a nova versão contratual é exigida para aquela atualização, que prosseguir constitui concordância com ela e exibir link para o texto no portal comercial. A confirmação do administrador deverá ser registrada localmente em auditoria, sem transmitir dados operacionais ao portal. Alterações meramente editoriais que não alterem direitos/obrigações também geram nova versão contratual e nova versão coordenada do sistema; a assessoria jurídica definirá a forma de aceite exigida, e o histórico versionado deverá ser preservado.

## 19. Suporte e ciclo de vida

### 19.1 Política inicial definida

Durante as primeiras versões:

- correções de segurança são prioridade;
- a versão estável mais recente é sempre suportada;
- a minor anterior recebe correções críticas por até 3 meses;
- vulnerabilidades críticas devem gerar patch fora do ciclo normal quando necessário.

Após maturidade comercial:

- cada minor estável poderá ter suporte de 6 meses;
- versões LTS poderão ter suporte de 24 meses;
- política final deve ser publicada antes do lançamento comercial.

### 19.2 Fim de vida

- Anúncio antecipado mínimo de 90 dias para fim de suporte de versão estável.
- Anúncio antecipado maior para LTS.
- Documentação de migração.
- Bloqueio apenas quando houver risco de segurança ou incompatibilidade real.

### 19.3 Divulgação de vulnerabilidades

Deve existir processo para:

- receber relatórios de segurança;
- validar e classificar severidade;
- desenvolver correção;
- notificar clientes;
- publicar advisory sem expor exploração antes da correção;
- manter canal de contato de segurança.

## 20. Usabilidade e acessibilidade

### 20.1 Usabilidade

Requisitos iniciais:

- fluxos principais com poucos passos;
- nomenclatura consistente;
- feedback claro de progresso/erro;
- confirmação para operações destrutivas;
- indicação explícita de impacto em múltiplos dispositivos;
- busca e filtros rápidos;
- estados vazios úteis;
- documentação contextual quando necessário.

### 20.2 Acessibilidade

Meta inicial: conformidade razoável com **WCAG 2.2 nível AA** na interface administrativa.

Requisitos:

- navegação por teclado;
- foco visível;
- contraste adequado;
- não depender apenas de cor;
- labels em campos;
- compatibilidade com leitores de tela;
- tabelas semanticamente corretas;
- mensagens de erro anunciáveis;
- zoom/redimensionamento sem perda funcional;
- redução de movimento quando aplicável.

Terminal e desktop remoto possuem limitações específicas, mas a interface ao redor deve permanecer acessível.

### 20.3 Internacionalização

- Inglês como idioma base de desenvolvimento e fallback quando não houver tradução.
- Português, espanhol e italiano como idiomas iniciais adicionais.
- Strings externalizadas.
- Suporte a formatos regionais de data, hora e números.
- Arquitetura preparada para novos idiomas.
- Na interface web, a detecção automática usará preferências do navegador (`Accept-Language`/`navigator.language`), não o idioma interno do sistema operacional, porque esse dado não é exposto de forma confiável ao navegador. Se o idioma detectado não tiver tradução, o fallback será inglês.
- No servidor DMC, a preferência manual de idioma ficará no perfil do usuário e prevalecerá sobre a detecção automática depois do login.
- No portal comercial, usuários não autenticados poderão escolher idioma na interface pública com persistência local; usuários autenticados também terão preferência na conta, que prevalecerá em qualquer navegador.
- Textos de e-mails transacionais devem seguir o idioma preferido da conta quando essa informação existir.
- Todo novo recurso deve nascer com mensagens externalizadas; não é aceitável embutir texto fixo em português ou inglês diretamente em componentes quando houver alternativa estrutural.

## 21. Instalação e operação

### 21.1 Instalação do servidor

Deve ser simples e documentada:

- instalador/pacote nativo ou binário instalável;
- serviço Windows/systemd;
- assistente inicial;
- criação segura do administrador;
- configuração de endereço público/DNS;
- configuração TLS;
- ativação de licença;
- área autenticada para download dos pacotes de agentes distribuídos pelo próprio servidor, com versão, plataforma/arquitetura, SHA-256 e instruções;
- geração controlada de artefatos auxiliares, como CMD de instalação Windows associado a um bundle/código de ativação;
- apresentação do EULA aplicável à versão, com link para a versão online vigente no portal comercial e confirmação inequívoca de aceite antes da instalação ou atualização.

No instalador MSI interativo do servidor Windows, a tela de licença já suportada pelo WiX poderá ser evoluída de simples notas de instalação para o contrato/resumo aprovado, incluindo URL online em texto visível e, quando viável, link clicável por diálogo customizado. O fluxo interativo deverá manter checkbox obrigatório de concordância antes de continuar. Instalações silenciosas não podem apresentar checkbox; elas deverão exigir propriedade explícita equivalente, como `ACCEPT_EULA=1`, falhando com mensagem clara quando ausente. Em pacotes Linux DEB, que normalmente são não interativos, a aceitação deverá ocorrer no assistente inicial ou na confirmação de atualização do console, conforme aplicável, sem depender de prompts debconf fragilizados por automação. Em todos os canais, atualizações assistidas pelo console devem repetir o aviso quando a versão-alvo introduzir nova versão contratual.

Containers podem ser oferecidos futuramente como método adicional, mas não devem ser o único método inicial se o objetivo for simplicidade para clientes pequenos.

### 21.2 Configuração de rede

O DMC deve documentar:

- portas;
- firewall;
- reverse proxy;
- certificados;
- exemplos de configuração;
- requisitos de WebSocket/timeouts;
- acesso externo seguro.

### 21.3 Operação

- Logs rotacionados.
- Diagnóstico de conectividade.
- Health endpoint local.
- Exportação de pacote de suporte com consentimento.
- Monitoramento de uso de disco.
- Alertas de backup/licença/atualização.

## 22. API e integrações

### 22.1 API inicial

A API pública inicial poderá expor:

- dispositivos;
- grupos/tags;
- inventário;
- métricas;
- alertas;
- execução de tarefas aprovadas;
- auditoria conforme permissão;
- webhooks.

### 22.2 Segurança da API

- Tokens com escopo.
- Expiração e revogação.
- Rate limiting.
- Auditoria.
- Documentação OpenAPI.

## 23. Requisitos não funcionais adicionais

### 23.1 Confiabilidade

- Agente deve se recuperar de falhas de rede.
- Operações devem ter timeout e estados claros.
- Tarefas não devem ficar eternamente “em execução”.
- Banco deve ter integridade transacional.
- Falhas de atualização devem ser recuperáveis.

### 23.2 Observabilidade do DMC

- Logs estruturados.
- Métricas internas do servidor.
- Correlação de operações.
- Níveis de log configuráveis.
- Redação de segredos.

### 23.3 Qualidade

Requisitos mínimos:

- testes unitários;
- testes de integração;
- testes end-to-end dos fluxos principais;
- testes de segurança;
- testes de upgrade/downgrade quando aplicável;
- testes de carga;
- testes de backup/restauração;
- testes em matriz real de sistemas operacionais.

## 24. Riscos técnicos principais

1. Complexidade do desktop remoto multiplataforma.
2. Diferenças entre X11 e Wayland.
3. Restrições de segurança do macOS.
4. Restrições severas de iOS/Android.
5. Proteção de licenciamento em ambiente controlado pelo cliente.
6. Clonagem de servidores e agentes.
7. Atualização remota sem perda de acesso.
8. Escala de métricas/logs sem inflar armazenamento.
9. Captura de teclado no navegador e diferenças de Keyboard Lock entre navegadores/sistemas.
10. Codecs e aceleração de hardware em diferentes plataformas.
11. Isolamento, captura e injeção correta em ambientes multissessão/Terminal Server e em múltiplos monitores com escalas distintas.
12. Migração assistida de agentes entre servidores sem criar redirecionamento inseguro, perda de controle ou dupla administração.

## 25. Estado das decisões e pendências restantes

### 25.1 Decisões técnicas fechadas para implementação inicial

1. Backend do servidor DMC em Go, monólito modular.
2. Interface administrativa em TypeScript, React e Vite.
3. Componentes web com Tailwind CSS e Radix UI/shadcn/ui.
4. SQLite em modo WAL como banco embutido inicial; PostgreSQL 16+ como perfil de escala futura.
5. Agentes desktop com núcleo em Go e helpers nativos isolados.
6. Android futuro em Kotlin; iOS/macOS nativos em Swift quando aplicável.
7. API administrativa REST/JSON versionada e documentada por OpenAPI.
8. Canal agente-servidor por WSS com Protocol Buffers versionados.
9. Desktop remoto baseado em WebRTC, H.264 inicial e Opus para áudio.
10. Licenças como JWS/JWT compactos assinados com Ed25519/EdDSA.
11. TLS 1.3 para agente-servidor e licenciamento.
12. Identidades de servidor e agentes baseadas em Ed25519.
13. Senhas e chaves derivadas de senha com Argon2id.
14. Backups com XChaCha20-Poly1305 em formato streaming/chunked.
15. Servidor e agentes Windows distribuídos como MSI; Linux Ubuntu/Debian como DEB/systemd.
16. Primeira release com Ubuntu Server 22.04/24.04 x64 como plataforma Linux principal, Ubuntu Server ARM64 em suporte controlado a partir da 0.2.7, Windows Server 2022/2025, agentes Windows 11/Server 2022+, Ubuntu 22.04/24.04 e Debian 12.
17. MFA inicial por TOTP; WebAuthn/passkeys como evolução prioritária.
18. Não haverá microsserviços, Redis, RabbitMQ, Kubernetes ou relay independente obrigatórios na primeira versão.
19. Portal inicialmente hospedado em VPS Oracle Cloud ARM64 controlada pela Anducore; AWS/cloud gerenciada ou arquitetura equivalente de maior disponibilidade será destino futuro quando maturidade, escala ou disponibilidade justificarem.

### 25.2 Pendências que não são estritamente técnicas

As pendências abaixo não impedem a definição da arquitetura, mas devem ser aprovadas antes da operação comercial pública:

1. Revisão jurídica e contábil de impostos, notas fiscais, reembolsos e obrigações por jurisdição.
2. Contratação/validação da conta Paddle e aprovação de taxas comerciais.
3. Redação final dos termos de uso, política de reembolso, política de privacidade e contrato de assinatura.
4. Critérios, momento e orçamento para migração futura do portal para AWS/cloud, incluindo o nível de alta disponibilidade desejado para operação comercial ampla.
5. Contratação de certificados de assinatura de código e contas de fornecedores necessários.
6. Escopo exato da primeira release comercial dentro das fases já definidas.

### 25.3 Validações de engenharia antes de marcar recursos como estáveis

Estas validações não são decisões abertas; são testes obrigatórios das decisões já tomadas:

1. Benchmark de SQLite com métricas, eventos e retenção esperada.
2. Prova de canal WSS/protobuf com múltiplos streams interativos.
3. Teste de terminal Windows ConPTY e Linux PTY.
4. Prova de transferência resumível com verificação SHA-256.
5. Benchmark de captura/encoding H.264 nas plataformas alvo quando a Fase 3 iniciar.
6. Testes de atualização, rollback e recuperação de agentes.
7. Testes de backup/restauração/migração com licenças revogadas.
8. Testes de carga nos tamanhos pequeno, médio e grande definidos neste documento.
9. Matriz de input remoto cobrindo monitores múltiplos/escalas distintas, configurações destro/canhoto local e remota, modo somente visualização, teclas especiais em tela cheia e sessões múltiplas quando suportadas.
10. Ensaios de migração assistida de agentes individual, por grupo e em massa, incluindo destino inalcançável, fingerprint incorreto, rejeição no destino, dispositivo offline e retorno controlado.

Não há decisão técnica estrutural pendente que impeça o início do bootstrap do projeto.

---

**FIM DA ESPECIFICAÇÃO TÉCNICA**
