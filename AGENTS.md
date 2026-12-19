# AGENTS.md — Orientações persistentes do projeto

Este arquivo orienta agentes de IA e colaboradores automatizados que trabalharem neste projeto. Leia este arquivo antes de atender a novas solicitações.

## 1. Identidade do projeto

- **Nome comercial do produto:** Anducore DMC
- **Significado:** DMC = Device Management Center
- **Nome interno do projeto:** DMC ou Device Management Center
- **Marca/empresa:** Anducore
- **Site oficial:** www.anducore.com
- **Modelo:** software proprietário, fechado, self-hosted e single-tenant por instalação
- **Público-alvo principal:** profissionais de TI, equipes de suporte e administradores de dispositivos empresariais

Regra de nomenclatura:

- Use **Anducore DMC** somente quando se referir ao nome comercial completo do produto.
- Use **DMC** ou **Device Management Center** na documentação técnica, arquitetura, código, componentes, APIs, pacotes e demais artefatos internos.
- Use a marca **Anducore** apenas como parte do nome comercial completo do produto e na identidade do site oficial **www.anducore.com**.
- Não use nomes antigos ou provisórios, como “Remote Platform”.

## 2. Mapa dos arquivos do projeto

### `docs/product/ideia.md`

Documento principal de visão geral do produto.

Contém:

- nome, marca e objetivo do projeto;
- características gerais;
- estratégia de desenvolvimento por etapas;
- fila planejada de recursos por momento de implementação;
- escopo funcional progressivo;
- interface de gerenciamento;
- acesso remoto;
- gerenciamento de arquivos;
- terminal remoto;
- monitoramento;
- administração do sistema operacional;
- automação;
- inteligência artificial;
- diretrizes gerais dos agentes;
- servidor e infraestrutura;
- comunicação e conectividade;
- segurança em nível conceitual;
- usuários, grupos e permissões em nível conceitual;
- licenciamento em nível conceitual;
- backup, restauração e migração em nível conceitual;
- requisitos gerais de desempenho, qualidade e desenvolvimento.

Use este arquivo quando precisar entender **o que o produto deve fazer**, sua visão geral, prioridades, fases e restrições de escopo.

### `docs/licensing/licenciamento.md`

Documento de modelo de licenciamento e política comercial.

Contém:

- modelo de distribuição self-hosted;
- conta comercial;
- ativação obrigatória online;
- licença gratuita;
- comunicação com serviços de licenciamento;
- período de tolerância offline;
- definição e contagem de dispositivos;
- adição, remoção, reinstalação e reaproveitamento de dispositivos;
- regras de capacidade;
- licenças individuais e pacotes;
- assinaturas mensais/anuais;
- upgrade, downgrade, cancelamento, expiração e inadimplência;
- mecanismo criptográfico de licenciamento;
- proteção contra bypass/fraude;
- backup, restauração e migração de licenças;
- política comercial da versão Beta;
- decisões comerciais fechadas e validações externas.

Use este arquivo quando precisar entender **como licenças são contadas, ativadas, renovadas, revogadas, migradas ou comercializadas**.

### `docs/technical/especificacao-tecnica.md`

Documento técnico detalhado do DMC.

Contém:

- visão arquitetural;
- componentes do servidor, agentes e portal;
- diretrizes de tecnologia;
- fases técnicas de implementação;
- matriz de capacidades por sistema operacional;
- comunicação e conectividade;
- identidade, enrollment e autenticação de agentes;
- modelo de segurança;
- usuários, grupos, papéis e permissões;
- privacidade e proteção de dados;
- monitoramento, dashboards e alertas;
- automação e execução segura;
- transferência de arquivos;
- desktop remoto;
- licenciamento técnico;
- backup, restauração e migração;
- requisitos de hardware, software e conectividade;
- metas quantitativas de desempenho;
- estratégia de versionamento;
- suporte e ciclo de vida;
- usabilidade e acessibilidade;
- instalação e operação;
- API e integrações;
- requisitos não funcionais;
- riscos técnicos;
- decisões técnicas fechadas, validações externas e validações de engenharia.

Use este arquivo quando precisar entender **como o sistema deve ser implementado tecnicamente**, restrições por plataforma, segurança, desempenho, arquitetura, operação e ciclo de vida.

### `docs/portal/portal-comercial.md`

Documento de especificação do portal comercial e serviço de licenciamento.

Contém:

- objetivo do portal em www.anducore.com;
- perfis de usuários comerciais;
- desenvolvimento do portal por etapas;
- cadastro, autenticação e segurança da conta;
- produtos e planos;
- pagamentos e assinaturas;
- instalações self-hosted;
- API de licenciamento;
- proteção contra fraude e abuso;
- privacidade do portal;
- e-mails e notificações;
- auditoria comercial;
- painel administrativo interno;
- requisitos técnicos do portal;
- integrações futuras;
- critérios de aceite da primeira versão;
- decisões fechadas e validações externas do portal.

Use este arquivo quando precisar entender **como o site comercial, contas de clientes, compras, assinaturas, pagamentos, ativação e administração comercial devem funcionar**.

### `docs/runbooks/dmc-server-desenvolvimento.md`

Runbook operacional do backend inicial do servidor DMC.

Contém:

- pré-requisitos de desenvolvimento;
- comandos de formatação, geração sqlc, testes, build e execução;
- configuração local e variáveis de ambiente;
- endpoints implementados;
- fluxo de cookies, CSRF, MFA e auditoria;
- fluxo para alterar migrações e consultas SQL;
- limitações conscientes do marco inicial.

Use este arquivo quando precisar executar, testar ou modificar o servidor DMC atual.

### `docs/runbooks/portal-api-desenvolvimento.md`

Runbook operacional do portal comercial mínimo e serviço de licenciamento.

Contém:

- pré-requisitos de PostgreSQL, Go e Node.js;
- geração/configuração de chaves Ed25519 de licenciamento;
- configuração local e variáveis de ambiente do portal-api;
- endpoints de conta, MFA, códigos de ativação, ativação, renovação, listagem de instalações, billing Paddle, webhooks de assinaturas e administração interna;
- bootstrap/provisionamento/desativação de usuários internos e uso do painel `#/admin`;
- execução e build do portal-web comercial/área do cliente/painel interno;
- implantação em VM Ubuntu 24.04 com Docker Compose, PostgreSQL, Caddy, Docker secret e systemd, incluindo a VPS Oracle Cloud ARM64 atual e o modo laboratorial legado;
- fluxo ponta a ponta de desenvolvimento/laboratório com o servidor DMC;
- limitações conscientes do marco inicial do portal.

Use este arquivo quando precisar executar, testar, implantar ou modificar o portal-api, ou validar licenciamento ponta a ponta.

### `docs/runbooks/instalacao-windows-lab.md`

Runbook operacional dos instaladores Windows de laboratório.

Contém:

- geração dos MSIs de servidor e agente;
- instalação silenciosa e interativa;
- propriedades MSI de autorregistro do agente;
- aprovação de dispositivos pendentes;
- upgrade por MSI mais novo;
- assinatura de pacotes de atualização de agentes;
- atualização remota de agentes Windows compatíveis pela interface;
- desinstalação, preservação de dados e diagnóstico.

Use este arquivo quando precisar montar ou validar o laboratório Windows com servidor e agente instaláveis.

### `docs/runbooks/instalacao-linux-lab.md`

Runbook operacional dos pacotes DEB do agente Linux de laboratório.

Contém:

- geração e inspeção dos pacotes DEB amd64/arm64;
- verificação SHA-256;
- instalação silenciosa por `/etc/dmc/dmc-agent.json` e enrollment manual;
- serviço systemd, logs, aprovação de dispositivos e validação de inventário/terminal/comandos;
- upgrade por DEB mais novo, remoção, preservação de identidade e diagnóstico;
- atualização remota assinada por DEB em agentes 0.1.41 ou superior, migração de agentes antigos e limitações restantes, incluindo terminal em contexto de usuário.

Use este arquivo quando precisar montar ou validar o laboratório Linux com agentes instaláveis.

### `docs/runbooks/instalacao-servidor-linux.md`

Runbook operacional dos pacotes DEB do servidor DMC para Linux.

Contém:

- escopo, plataformas e limitações da etapa;
- geração, inspeção e verificação SHA-256 dos pacotes amd64/arm64;
- instalação, layout de arquivos, usuário dedicado, permissões e unidade systemd;
- configuração inicial, validação pós-instalação e primeiro acesso;
- upgrade manual por DEB, backup/restauração, remoção preservando dados e diagnóstico;
- diferenças funcionais relevantes, como ausência de autoatualização assistida do servidor Linux e indisponibilidade de SMB/RPC quando o servidor executa em Linux.

Use este arquivo quando precisar instalar, validar, atualizar ou diagnosticar o servidor DMC em Ubuntu/Debian com systemd.

### `docs/runbooks/portal-disaster-recovery.md`

Runbook consolidado de disaster recovery e migração de VPS do portal comercial.

Contém:

- pré-requisitos de custódia de segredos e backups fora da VPS;
- requisitos de contratação de VPS nova;
- sequência única de reconstrução completa com Ansible: provisionamento, segredos via Vault, sincronização/verificação de artefatos e restauração automatizada do banco com `restore.yml`;
- configuração de domínio temporário para ensaios sem afetar a produção;
- checklist de validação ponta a ponta;
- procedimento de cutover definitivo de DNS, rollback e encerramento do standby;
- falhas conhecidas e armadilhas por provedor.

Use este arquivo quando precisar reconstruir o portal do zero em outra VPS, migrar de provedor, ensaiar disaster recovery ou verificar se os pré-requisitos de custódia estão em dia.

### `docs/project/marcos-alcancados.md`

Registro cronológico dos marcos efetivamente alcançados no projeto.

Contém somente avanços concluídos e validados, sem narrativa de falhas ou contornos. Use este arquivo para entender rapidamente o que já está pronto e qual foi a evolução objetiva do projeto.

### `docs/project/roadmap-executivo.md`

Roadmap executivo de releases futuras, com prioridades executivas R0–R3, agrupamento por versões-alvo, dependências, critérios de saída e trilha paralela do portal comercial.

Use este arquivo quando precisar decidir **quando** um recurso planejado deve ser implementado, qual release ele deve anteceder ou quais bloqueios precisam ser resolvidos antes de uma versão maior. Para comportamento funcional detalhado, continue consultando os documentos de produto, técnica e portal.

### `CHANGELOG.md`

Registro das alterações de cada versão, inclusive versões menores, correções e mudanças operacionais relevantes.

Use este arquivo para saber o que mudou entre versões dos instaláveis, servidor, agente, interface e demais componentes versionados.

### `docs/decisions/problemas-e-solucoes.md`

Registro de falhas, problemas, contornos e soluções aplicadas, com contexto suficiente para explicar decisões futuras.

Use este arquivo quando investigar por que certa abordagem operacional ou técnica foi adotada depois de um problema real.

### `docs/adr/`

Architecture Decision Records numerados. Cada ADR registra contexto, alternativas, decisão, consequências e data de uma alteração relevante de arquitetura, protocolo, banco de dados, criptografia, empacotamento ou modelo operacional.

Use estes registros quando precisar entender decisões estruturais deliberadas antes de propor reversão, substituição ou ampliação de uma abordagem. O primeiro registro é `0001-teste-velocidade-canal-dmc.md`, sobre a medição de throughput pelo canal autenticado agente–servidor.

### `AGENTS.md`

Este arquivo.

Contém:

- orientações persistentes para agentes;
- identidade e nomenclatura do projeto;
- mapa dos demais arquivos e da estrutura de diretórios;
- regras de manutenção da documentação;
- decisões globais que não pertencem claramente a outro documento.

Use este arquivo como ponto de partida antes de modificar qualquer outro documento ou iniciar implementação.

## 3. Estrutura de diretórios do monorepo

A raiz do repositório deve conter apenas arquivos globais de configuração/orientação e diretórios de alto nível. Não coloque código-fonte solto na raiz.

Mapa de responsabilidades:

- `apps/dmc-server/` — backend do servidor DMC self-hosted, incluindo comandos, lógica interna, migrações, configurações, empacotamento e testes específicos.
- `apps/admin-web/` — interface web administrativa do servidor DMC.
- `apps/portal-api/` — backend do portal comercial e serviço de licenciamento.
- `apps/portal-web/` — frontend do portal comercial em www.anducore.com.
- `agents/shared/` — código e abstrações compartilhados entre agentes de diferentes sistemas operacionais: transporte, protocolo, segurança, inventário, automação, transferência de arquivos, atualização e interfaces de plataforma.
- `agents/windows/` — agente Windows, helper nativo, instalador MSI e testes específicos.
- `agents/linux/` — agente Linux, helper nativo, empacotamento DEB/systemd e testes específicos.
- `agents/macos/` — agente macOS futuro, helper nativo Swift, empacotamento e testes específicos.
- `agents/android/` — aplicativo/agente Android futuro em Kotlin e testes específicos.
- `agents/ios/` — componentes iOS/iPadOS futuros em Swift e testes específicos.
- `packages/licensing/` — tipos, validação, regras compartilhadas e vetores de teste de licenciamento.
- `packages/crypto/` — utilitários criptográficos compartilhados e vetores de teste.
- `packages/protocol/` — bindings/código gerado ou adaptado de protocolo para Go e TypeScript.
- `packages/updatemeta/` — formato, validação, assinatura e comparação de versões dos metadados assinados de atualização de agentes e do servidor, com domínios criptográficos separados por esquema.
- `packages/ui/` — componentes, tema e assets compartilhados entre interfaces web.
- `contracts/proto/` — definições Protocol Buffers versionadas do canal agente-servidor.
- `contracts/openapi/` — especificações OpenAPI das APIs HTTP.
- `contracts/jsonschema/` — esquemas JSON compartilhados.
- `contracts/versioning/` — regras e metadados de compatibilidade/versionamento de protocolos e APIs.
- `packaging/windows/` — autoria WiX/MSI dos instaladores Windows de servidor e agente.
- `infra/portal/` — infraestrutura do portal: Ansible, Docker, backups e monitoramento para a VPS/ambiente operacional e laboratórios.
- `infra/scripts/` — scripts operacionais de infraestrutura.
- `infra/security/` — configurações e artefatos defensivos de hardening/segurança da infraestrutura.
- `tests/` — testes de ponta a ponta, integração, carga e segurança que envolvem múltiplos componentes.
- `tools/codegen/` — ferramentas de geração de código.
- `tools/release/` — ferramentas de build, empacotamento e publicação.
- `tools/signing/` — ferramentas e processos locais de assinatura de artefatos e geração de chaves de desenvolvimento, sem armazenar chaves privadas no repositório.
- `tools/migration/` — ferramentas de migração de dados e upgrade.
- `docs/` — documentação permanente do projeto, incluindo visão, licenciamento, especificação técnica, portal, marcos alcançados, decisões/problemas solucionados, ADRs e runbooks.

Regras estruturais:

1. Código compartilhado entre agentes deve ficar em `agents/shared/`; código específico de sistema operacional deve ficar em `agents/<plataforma>/`.
2. Não duplique contratos ou definições de protocolo; a fonte de verdade fica em `contracts/` e os bindings em `packages/protocol/`.
3. Não coloque regras de licenciamento duplicadas em cada aplicação; o núcleo compartilhado fica em `packages/licensing/`.
4. Componentes React compartilhados entre administração e portal devem ficar em `packages/ui/`, não copiados entre frontends.
5. Scripts de uma única aplicação ficam dentro da pasta da aplicação; scripts operacionais globais ficam em `infra/scripts/` ou `tools/`.
6. Novos diretórios estruturais devem ser registrados nesta seção antes ou junto com sua criação.

## 4. Regras para manutenção do conhecimento do projeto

1. Antes de responder ou modificar algo, verifique qual arquivo contém o assunto relevante.
2. Ao alterar uma decisão de produto, arquitetura, licenciamento, segurança, operação ou portal, atualize também os demais arquivos impactados para manter consistência.
3. Não deixe decisões importantes apenas no histórico da conversa.
4. Qualquer informação relativamente importante deve ser incluída neste `AGENTS.md` quando não fizer parte do escopo dos demais arquivos já criados.
5. Se a informação pertencer claramente ao escopo de outro arquivo, documente-a no arquivo apropriado e, se necessário, mencione aqui apenas onde encontrá-la.
6. Se surgir uma nova categoria permanente de documentação, registre essa categoria e seu arquivo no mapa deste `AGENTS.md`.
7. Se um documento novo for criado, adicione uma entrada explicando sua finalidade e quando ele deve ser consultado.
8. Se um documento for renomeado, removido ou ter sua responsabilidade alterada, atualize este arquivo imediatamente.

## 5. Decisões globais importantes

- O projeto é **proprietário e fechado**, não Open Core.
- Cada servidor self-hosted é **single-tenant**.
- O público principal são profissionais de TI, mas outros públicos não estão excluídos.
- O desenvolvimento deve ser progressivo por etapas; não assumir que todos os recursos descritos estarão na primeira versão.
- O MVP prioriza agentes Windows e Linux; macOS e mobile são etapas posteriores.
- Não haverá relay/NAT traversal dedicado na primeira versão.
- A interface principal será web; um companion app desktop é uma possibilidade futura e opcional.
- Agentes devem usar serviços/APIs nativos de cada sistema operacional e respeitar suas restrições.
- O modelo de segurança deve seguir privilégio mínimo com elevação controlada e auditável.
- Toda instalação exige ativação online; a franquia gratuita é ativada e atribuída pela conta comercial.
- Dispositivos licenciados são registros de agentes/dispositivos aprovados como administrados no servidor do cliente, estando online ou offline.
- Instaladores de agente devem permitir instalação silenciosa por parâmetros ou arquivo de configuração com os dados de autorregistro no servidor.
- Códigos de ativação têm uso controlado: uso único é o padrão, mas códigos reutilizáveis com limite máximo de usos podem ser emitidos para implantação silenciosa em lote; mesmo esses autorregistros continuam exigindo aprovação manual.
- Autorregistros provenientes de instalação silenciosa devem permanecer em grupo temporário de autorização até que um usuário autorizado aprove o dispositivo como administrado ou o remova/rejeite.
- Dispositivos aguardando autorização não podem ser administrados e não consomem licença; passam a consumir capacidade somente após aprovação, se houver licença disponível.
- O administrador pode remover dispositivos administrados para liberar capacidade.
- Reinstalações podem reaproveitar posições licenciadas quando corretamente vinculadas; por não criarem novo cadastro, não exigem nova aprovação por padrão.
- Backups devem ser completos e criptografados.
- Pacotes de atualização de agentes devem ter metadados assinados com Ed25519 e verificação de SHA-256/tamanho no agente; chaves privadas de assinatura nunca devem ser commitadas no repositório.
- Agentes sem suporte ao receptor de atualização remota precisam ser atualizados manualmente uma vez antes de participarem desse fluxo.
- Migração por restauração de backup em outro servidor exige confirmação explícita e revogação/bloqueio da instalação anterior.
- Proteção contra bypass de licenciamento deve ser em camadas, sem prometer proteção absoluta contra modificação de software self-hosted.
- A franquia gratuita é de cinco dispositivos por conta comercial, atribuída a uma única instalação por vez.
- Tolerância offline de licenciamento: até 30 dias contados da última validação online bem-sucedida.
- Tolerância após falha de pagamento: 7 dias antes da remoção da capacidade comercial vencida.
- Antes de iniciar a implementação da Etapa 2 de operação remota avançada, o portal comercial deve implementar licenciamento pago de dispositivos adicionais e refletir a capacidade contratada nos tokens de licença das instalações.

## 6. Baseline técnica definida para implementação inicial

- Backend do servidor DMC em Go, monólito modular.
- Interface administrativa em TypeScript, React e Vite.
- Componentes web com Tailwind CSS e Radix UI/shadcn/ui.
- SQLite em modo WAL como banco embutido inicial; PostgreSQL 16+ como perfil futuro para escala.
- Agentes desktop com núcleo em Go e helpers nativos isolados em Rust/C++/Swift conforme plataforma.
- Android futuro em Kotlin; iOS/macOS nativos em Swift quando aplicável.
- API administrativa REST/JSON versionada em `/api/v1` e documentada por OpenAPI.
- Canal persistente agente-servidor por WSS com Protocol Buffers versionados.
- Desktop remoto planejado com WebRTC, H.264 inicial e Opus para áudio.
- Licenças como JWS/JWT compactos assinados com Ed25519/EdDSA.
- TLS 1.3 para agente-servidor e licenciamento.
- Identidades de servidor e agentes baseadas em Ed25519.
- Senhas e derivação de chaves por senha com Argon2id.
- Backups com XChaCha20-Poly1305 em formato streaming/chunked.
- Pacotes Windows MSI e Linux DEB/systemd na primeira versão.
- Portal comercial em Go + React + PostgreSQL, inicialmente hospedado em VPS Oracle Cloud ARM64 controlada pela Anducore.
- Na fase inicial em VPS, o portal usa Ubuntu 24.04, Docker Compose e Caddy; o provisionamento reproduzível com Ansible está implementado em `infra/portal/ansible/` e validado por convergência/idempotência na VPS real, restando o exercício de reconstrução bare-metal — procedimento consolidado em `docs/runbooks/portal-disaster-recovery.md`. AWS/cloud gerenciada ou arquitetura equivalente de maior disponibilidade será destino futuro quando maturidade, escala ou disponibilidade justificarem.
- A chave privada de licenciamento deve permanecer protegida em KMS/HSM antes de beta pública ou produção formal. AWS KMS é a opção preferencial; chave em arquivo de software é aceita somente para desenvolvimento interno e no ambiente operacional controlado atual, não como solução final.
- Paddle como processador de pagamento principal e Postmark como provedor inicial de e-mail transacional.
- Não há microsserviços, Redis, RabbitMQ, Kubernetes ou relay independente obrigatórios na primeira versão.

## 7. Estado atual do projeto

- O projeto saiu da fase exclusivamente documental e possui o primeiro esqueleto executável do servidor DMC.
- O repositório Git foi inicializado na branch main.
- Repositório remoto privado: https://github.com/Superard/anducore-dmc (origin).
- Módulo Go raiz: `github.com/superard/anducore-dmc`, sempre em letras minúsculas.
- Backend inicial implementado em `apps/dmc-server/` com configuração JSON/ambiente, logging estruturado, SQLite WAL, migrações embutidas, sqlc, API `/api/v1`, bootstrap do primeiro administrador, autenticação local por cookie, MFA TOTP obrigatório no primeiro acesso, navegadores confiáveis por 30 dias para dispensa de MFA, dispositivos, enrollment, aprovação/rejeição, canal de agentes, inventário/métricas de dispositivos, auditoria básica e preferências de interface por usuário.
- Contrato HTTP inicial em `contracts/openapi/dmc-server-v1.yaml`.
- Interface administrativa implementada em `apps/admin-web/` com React/Vite/TypeScript/Tailwind no padrão de console de operações profissional: barra lateral fixa com navegação agrupada por seções e ícones, barra superior com breadcrumb e usuário, sistema de design próprio em `components/ui.tsx` e `components/icons.tsx` (sem dependência externa de ícones), primeiro acesso, login com opção de navegador confiável por 30 dias, configuração/verificação MFA com QR code, logout, navegação responsiva, dashboard, geração de código de ativação com validade e limite de usos, gerenciamento de códigos criados (listagem sem exposição do segredo, revogação e extensão de validade), aprovação/rejeição de dispositivos, página de licenciamento com ativação/status/capacidade/renovação manual, lista de dispositivos ordenável por colunas com abertura de cada dispositivo em nova guia do navegador, área de trabalho dedicada por dispositivo com botões de recursos, guias internas persistentes e Monitor de recursos como padrão, terminal remoto embutido na área do dispositivo (além da rota/janela dedicada legada), explorador de arquivos como recurso do dispositivo com dois painéis e transferência entre dispositivos, página separada de auditoria e página de configurações com idioma/tema por usuário e atualização automática global de agentes. Na versão 0.1.44, os cartões da Visão Geral passaram a abrir a lista de dispositivos com filtro de status aplicado, os indicadores de status passaram a usar pills com contraste reforçado e confirmações/prompts operacionais deixaram de usar popups nativos do navegador em favor de componentes próprios acessíveis. Na versão 0.2.2, o console foi refinado para telas estreitas com navegação móvel mais compacta, alvos de toque maiores, diálogos em folha inferior, filtros/cartões operacionais sem overflow horizontal, explorador de arquivos em listagem móvel e terminal/área do dispositivo com altura dinâmica da viewport.
- Agente Windows inicial implementado em `agents/windows/` e núcleo compartilhado em `agents/shared/agentcore/`: autorregistro por código, identidade Ed25519, conexão WebSocket/Protobuf, heartbeat, inventário de hardware/OS, monitoramento de CPU/memória/disco/rede, execução como serviço, leitura de propriedades silenciosas no registro, releitura dessas configurações durante novas tentativas de enrollment e backoff progressivo após falhas. A partir da 0.1.44, builds Windows 22000+ reportados pelo registro como Windows 10 são corrigidos para Windows 11.
- Instaladores MSI Windows implementados em `packaging/windows/` e gerados por `tools/build-windows-installers.ps1`; servidor e agente usam `MajorUpgrade`, serviços Windows e dados persistentes em `C:\ProgramData\Anducore\DMC\`. Desde a 0.1.44, o MSI do agente define explicitamente a DACL do serviço `DMCAgent`, preservando controle operacional de SYSTEM/administradores e restringindo usuários interativos comuns a consulta sem iniciar/parar/alterar o serviço.
- Atualização remota de agentes Windows implementada: o MSI do servidor embute o MSI atual do agente e um manifesto Ed25519 assinado; administradores podem solicitar atualização manualmente pela interface para dispositivos Windows online, aprovados e com agente compatível. Há também configuração global opcional, desativada por padrão, que envia automaticamente o comando sempre que um agente Windows aprovado, compatível e desatualizado se conectar, ou quando um agente já conectado é aprovado. A versão 0.1.3 ou anterior precisa ser atualizada manualmente para uma versão compatível antes desse fluxo.
- Backup manual criptografado implementado na interface administrativa: exportação `.dmcbackup` em streaming com XChaCha20-Poly1305/Argon2id, snapshot SQLite consistente, configuração efetiva, manifesto com SHA-256, verificação de integridade e importação/restauração do banco com confirmação `RESTAURAR`, compatibilidade de migrações, rollback automático em falha e desconexão de agentes para reautenticação. A configuração efetiva é validada, mas não aplicada automaticamente; restauração assistida de configuração/migração, agendamento e retenção ainda são etapas posteriores.
- Autoatualização assistida do servidor Windows x64 implementada na versão 0.1.31: instalações ativadas consultam o portal comercial com a credencial machine-to-machine após inicialização/ativação e a cada seis horas; administradores recebem aviso no dashboard e em Configurações e precisam confirmar manualmente a versão. Antes do MSI, o servidor valida anti-rollback, assinatura Ed25519 `dmc.server.update/v1`, SHA-256 e tamanho, cria backup `.dmcbackup` criptografado local de contingência e inicia o Windows Installer; o estado persistido reconcilia conclusão/falha após reinício. O portal publica a assinatura em `update_signature` no catálogo e expõe endpoints machine-to-machine de consulta/download separados dos downloads interativos. O executável também possui restauração offline confirmada do backup de contingência. Aplicação automática sem confirmação, anéis/agendamento e suporte fora de Windows x64 continuam pendentes; como 0.1.31 é a primeira versão com esse cliente, versões anteriores exigem atualização manual e o fluxo automatizado só poderá ser validado ponta a ponta quando houver uma versão futura publicada. Na versão 0.1.38, a interface passou a monitorar globalmente a operação com progresso persistido de download/verificação/backup, tela de espera durante instalação/reinício e popup bloqueante de recarregamento quando a nova versão responde online.
- Instalação remota Windows via SMB/RPC implementada na versão 0.1.34 e reescrita/validada em destino real na 0.1.36: além do WinRM, a página de implantação remota oferece o método **SMB/RPC (sem WinRM)**, estilo PsExec — cópia do MSI pelo compartilhamento administrativo `C$` (porta 445) via sessão WNet e execução por serviço temporário criado com cliente MSRPC pure-Go (go-msrpc, MS-SCMR sobre `svcctl`), sem depender de sc.exe/OpenSCManager do sistema operacional. O método exige servidor DMC executando em Windows e conta de administrador local/domínio no destino; contas locais em workgroup exigem `LocalAccountTokenFilterPolicy=1` no destino — o diagnóstico distingue automaticamente credencial inválida de filtragem UAC. O protocolo usado é registrado por alvo (migração `000008`). Detalhes em `docs/runbooks/instalacao-windows-lab.md` seção 12.1 e na investigação em `docs/decisions/problemas-e-solucoes.md`.
- Instalação remota assistida de agentes implementada na versão 0.1.32: administradores informam hosts/IPs e credenciais efêmeras com permissão de instalação na página **Implantação remota** e o servidor instala o agente em lote — Windows via WinRM (NTLM ou Basic somente sobre HTTPS, pacote baixado pelo destino com verificação SHA-256 desde a 0.2.22) e Linux via SSH (senha ou chave, detecção de arquitetura, DEB correspondente e `dpkg` como root/sudo). As credenciais nunca são persistidas; cada lote cria automaticamente um código de ativação dedicado com usos limitados aos alvos e os dispositivos continuam entrando como pendentes de aprovação manual. Desde a 0.1.41, os pacotes operacionais do servidor embutem os DEBs Linux e manifestos por arquitetura no diretório de atualizações. Desde a 0.2.24, alvos Linux exigem fingerprint SHA-256 de host key conferido/aprovado pelo administrador, aplicado como pinning estrito; lotes interrompidos por reinício do servidor podem ser retomados manualmente somente nos alvos incertos, com credenciais efêmeras informadas novamente. Detalhes operacionais em `docs/runbooks/instalacao-windows-lab.md`.
- Inventário e monitoramento básico implementados para agentes Windows e Linux aprovados: inventário periódico com IPv4/IPv6 separados por interface de rede desde a 0.1.44, métricas aproximadamente a cada minuto, persistência SQLite com retenção inicial de 24 horas, limite de 2880 amostras por dispositivo, limitação mínima de frequência e página de detalhes na interface. Desde a versão 0.2.10, agentes Windows/Linux também enviam retrato de usuários/sessões junto à telemetria; o servidor persiste apenas o retrato atual, denormaliza o último usuário conhecido para a lista e exibe sessões no Monitor de recursos. Dispositivos pendentes não enviam telemetria; a aprovação envia aviso pelo canal para habilitá-la imediatamente.
- Terminal remoto interativo e execução remota de comandos implementados para agentes Windows e Linux compatíveis: xterm.js no navegador, ConPTY no Windows, PTY no Linux, streams protobuf multiplexados, redimensionamento em tempo real, captura stdout/stderr com timeout, limites operacionais e auditoria. Inicialmente restritas ao papel administrador, essas operações passaram na 0.2.24 a usar RBAC granular próprio com permissões independentes `terminal`/`command`: administradores continuam irrestritos, operator depende de concessão base por dispositivo ou exceção individual/grupo e viewer nunca recebe acesso efetivo de controle. No Windows, o terminal pode executar como `LocalSystem` ou, a partir do agente 0.1.17, como usuário informado pelo operador; no Linux, ele executa no contexto do serviço. Senhas de terminal são credenciais efêmeras, nunca persistidas nem auditadas, e o modo usuário Windows carrega perfil/ambiente da conta alvo. A partir do agente 0.1.18, shells/comandos remotos usam um launcher winget não empacotado versionado em área controlada do agente para que o índice da fonte seja arquivo local e não dependa de implantação MSIX interativa por usuário. Desde a 0.2.24, o servidor possui política global de indicação/consentimento local: `notify` avisa a sessão gráfica sem bloquear e `consent` exige aprovação local dentro de 15–120 segundos, falhando fechada e exigindo agente 0.2.24+; terminal também tenta manter indicação visível durante a sessão. Gravação/transcrição, timeout de inatividade, encerramento local pelo usuário e isolamento de privilégio continuam pendentes.
- Exploração e transferência de arquivos implementadas na versão 0.1.39, reestruturadas na 0.1.40 e ampliadas nas 0.1.42/0.1.43 para agentes Windows/Linux 0.1.39 ou superior: o explorador é um recurso da área de trabalho de cada dispositivo, não uma página global; abre com o dispositivo atual no painel esquerdo e o painel direito aguardando outra seleção, tem lista de pastas à esquerda e arquivos à direita em cada painel e permite arrastar arquivos/pastas entre painéis. O servidor media chunks sequenciais de até 256 KiB sobre o canal WSS/Protobuf, mantém fila persistente e histórico durável no banco, aceita pedidos para dispositivos aprovados offline, executa quando ambos estiverem online conforme limites de concorrência, recoloca transferências interrompidas na fila para reinício do zero após desconexão/restart, acompanha progresso/cancelamento e audita metadados; o destino grava em arquivo temporário e conclui somente após validar tamanho/SHA-256, com substituição de arquivo existente somente quando explicitamente autorizada. Desde 0.1.43, cópias recursivas de pastas são trabalhos persistentes do servidor (`file_copy_jobs`/`file_copy_items` e endpoints `/file-copy-jobs`): o servidor expande a árvore progressivamente, cria diretórios, enfileira transferências filhas, aguarda agentes offline, retoma expansões após reinício, agrega contadores e permite cancelamento integral sem depender da guia do navegador. Nas versões empacotadas até a 0.2.3 não havia upload/download direto do navegador; esse fluxo foi implementado no desenvolvimento pós-0.2.3 por endpoints dedicados com streaming mediado, verificação de SHA-256 e cancelamento pela página. Pausa manual e limite de banda continuam pendentes; consentimento local interativo foi adiado em favor de uma evolução futura de autorização granular por usuário/grupo/dispositivo. Retomada de bytes já transmitidos, restrições de caminho por política e concessões RBAC granulares por papel/dispositivo/caminho foram implementadas posteriormente; symlinks, nomes incompatíveis com o sistema de destino e colisões case-insensitive de destino são ignorados e contabilizados na cópia recursiva.
- Licenciamento inicial ponta a ponta implementado em escopo mínimo: `packages/licensing/` valida e emite JWS/JWT compactos Ed25519/EdDSA; `apps/portal-api/` possui contas comerciais com MFA, códigos de ativação, PostgreSQL/migrações, ativação por prova de posse da identidade Ed25519 da instalação, concessão transacional da franquia gratuita de cinco dispositivos a uma única instalação ativa por conta, credencial de renovação, emissão de tokens com validade técnica de sete dias e incremento monotônico de `license_version` e recuperação/idempotência de ativação da mesma instalação com rotação da credencial; o servidor DMC possui identidade de instalação persistida, verificação anti-adulteração do token armazenado com tolerância de clock skew de dois minutos, ativação, estado operacional, renovação manual/automática a cada 24 horas quando devido, tolerância offline de 30 dias e bloqueio de aprovações sem licença ativa ou sem capacidade. A interface administrativa possui página **Licenciamento**. A recuperação foi validada no laboratório com portal/servidor `0.1.20`, renovação manual incremental, bloqueio do sexto dispositivo por capacidade e atualização automática dos agentes. Contratos em `contracts/openapi/dmc-server-v1.yaml` e `contracts/openapi/portal-api-v1.yaml`. O portal-web já possui cadastro, login/logout, MFA TOTP, confirmação de e-mail, recuperação de senha, visão geral, emissão/listagem de códigos, listagem de instalações/licenças e ações confirmadas de revogação/migração em português. O portal-api exige e-mail confirmado para emitir códigos e alterar instalações; recuperação de senha consome token único e invalida sessões; revogação/migração exigem novo TOTP e confirmação textual. A entrega transacional suporta `disabled`, `log` laboratorial, Postmark e SMTP genérico autenticado com `starttls`/`tls`, sendo SMTP adequado a testes e serviço transacional dedicado a recomendação de produção. Upgrade/downgrade com proration, alteração de método de pagamento pela área do cliente, alteração de e-mail, recuperação de MFA por suporte, fluxo device-authorization iniciado pelo servidor, proteção adicional em repouso da chave privada/credencial de licenciamento da instalação, estado de adequação/excesso de capacidade no servidor e reconciliação de eventos de dispositivos continuam pendentes.
- Agente Linux inicial implementado em `agents/linux/` na versão `0.1.27`: enrollment/autorregistro, identidade Ed25519, canal WebSocket/Protobuf, heartbeat, inventário de CPU/memória/discos/rede/OS, métricas, execução remota não interativa e terminal PTY com shells bash/sh/zsh/pwsh quando disponíveis. O servidor e a interface passaram a aceitar operações remotas em Windows e Linux, escolhendo `powershell` por padrão no Windows e `bash` no Linux; terminal com credenciais de usuário continua exclusivo do Windows. O pacote DEB/systemd é gerado por `agents/linux/packaging/build-deb.sh` para amd64/arm64, usa `/etc/dmc/dmc-agent.json` com permissão restrita para instalação silenciosa, `/opt/anducore/dmc-agent/dmc-agent` e `dmc-agent.service`; `docs/runbooks/instalacao-linux-lab.md` documenta o laboratório. Na versão 0.1.41 o agente Linux passou a receber atualizações remotas assinadas por DEB, com aplicação desacoplada por `systemd-run`, distribuição por arquitetura e validação operacional real em VM Ubuntu amd64; implantação remota SSH preserva configuração/identidade existente. Terminal Linux em contexto de usuário continua pendente.
- Portal-web reestruturado como vitrine comercial e área do cliente na versão 0.1.23: páginas públicas `#/`, `#/seguranca`, `#/evolucao`, `#/suporte`, `#/sobre`, `#/ajuda` e `#/planos`; autenticação em rotas próprias; conta sob `#/conta`; downloads autenticados em `#/conta/downloads`; aliases `#/codigos`/`#/instalacoes` canonicalizados; links de e-mail preservados; área autenticada com tema claro/escuro/sistema. Novos recursos do portal devem respeitar essa separação. Na versão 0.1.24, a página de downloads passou a usar catálogo autenticado de artefatos publicados operacionalmente por manifesto e montagem somente leitura, com validação de tamanho/SHA-256; upload/administração de artefatos pela interface continua pendente. Na versão 0.1.25, as páginas públicas receberam conteúdo editorial MVP transparente e comercialmente apresentável, incluindo capacidades atuais, segurança/LGPD, suporte, institucional, ajuda operacional e regras de capacidade. Na versão 0.1.27, o catálogo/exportação de artefatos passou a abranger MSIs Windows e DEBs Linux amd64/arm64. Na versão 0.1.28, o portal passou a incluir licenciamento pago inicial: `#/conta/assinaturas`, checkout Paddle em `/checkout`, webhooks assinados/idempotentes, assinaturas mensais/anuais, cancelamento ao fim do ciclo e composição da capacidade paga nos tokens de licença. Revisão jurídica/editorial definitiva, manuais completos, abertura de chamados, upgrade/downgrade com proration, alteração de método de pagamento pela área do cliente, transferência automática de assinaturas em migração com identidade nova, alteração de e-mail, recuperação de MFA por suporte e funções administrativas comerciais avançadas continuam pendentes; o painel administrativo interno mínimo foi implementado posteriormente na 0.2.3.
- Implantação Linux/Docker do portal-api validada inicialmente em VM Ubuntu 24.04 do laboratório e migrada em 2026-12-12 para uma VPS Oracle Cloud ARM64 Ubuntu 24.04: `apps/portal-api/Dockerfile` produz imagem multiestágio não-root com UID/GID fixo `10001`; `infra/portal/docker/docker-compose.yml` sobe PostgreSQL 16 persistente, portal-api e imagem Caddy/portal-web com chave privada de licenciamento e senha SMTP montadas como Docker secrets compatíveis com bind-mount fora de Swarm; `.env.example` documenta configuração operacional e `anducore-portal.service` permite inicialização automática por systemd. O fluxo está documentado em `docs/runbooks/portal-api-desenvolvimento.md`. O ambiente operacional atual é `https://portal.anducore.com`, com imagens portal-api/portal-web/portal-backup/portal-monitor `0.2.15`, catálogo de artefatos operacional `0.2.15`, certificado Let's Encrypt, cookies seguros, banco migrado do laboratório, artefatos de download e SMTP Titan `support@anducore.com` validados. O endereço laboratorial `http://portal.anducore.com:8081` é legado, não criptografado e deve ser desativado; não deve ser reutilizado fora de rede isolada. `portal.anducore.com` resolve corretamente apenas para a VPS e é o host canônico; `anducore.com`/`www.anducore.com` também apontam para a VPS e redirecionam permanentemente para o host canônico com certificados Let's Encrypt próprios. Backups automatizados criptografados do PostgreSQL do portal foram implementados e validados em 2026-12-13 pelo serviço `portal-backup` (`infra/portal/backups/`): `pg_dump` horário com criptografia age assimétrica imediata (chave privada somente com o operador, fora da VPS), retenção local de 48h/31 dias, cópia externa diária por e-mail criptografado para `support@anducore.com` como canal da fase beta (validado com envio real Titan e integridade SHA-256 do anexo), com migração para object storage via rclone prevista para produção ou quando o banco superar 15 MB, status JSON por execução, healthcheck por frescor e alerta de falhas por e-mail/webhook, com evidência de restauração funcional validada em banco de teste — operação completa na seção 6.11.1 de `docs/runbooks/portal-api-desenvolvimento.md`. Monitoramento operacional com alertas foi implementado e validado na mesma data pelo serviço `portal-monitor` (`infra/portal/monitoring/`), ampliado na 0.1.44 para capacidade da VPS: rodadas a cada 15 minutos verificando saúde dos containers, health interno/externo da aplicação, PostgreSQL com tamanho/conexões/crescimento, uso atual e tendências de CPU/memória/disco, expiração do certificado TLS, frescor do backup, integridade dos segredos e erros ERROR de aplicação nos logs do portal-api (e-mail/webhooks/billing), com histórico persistente de amostras, médias móveis antecipadas, projeção de esgotamento de disco, alertas por transição de estado via e-mail/webhook, mensagem de recuperação e lembretes limitados — operação completa na seção 6.11.2 do mesmo runbook. Provisionamento reproduzível com Ansible foi implementado em `infra/portal/ansible/` e validado em 2026-12-13 por convergência real e idempotência (`changed=0` na segunda execução) na VPS de produção, sem sobrescrever `.env`/segredos e com modelo Ansible Vault — operação na seção 6.11.3 do mesmo runbook; resta apenas o exercício opcional de reconstrução bare-metal em VPS descartável. A higiene do endpoint laboratorial legado foi verificada na mesma data: VM desligada, DNS consolidado na VPS e teste externo sem resposta nas portas 8081/80; a regra de port forwarding 8081 foi removida do roteador doméstico e o fechamento foi confirmado externamente. Em 2026-12-13 o responsável decidiu formalmente adiar a exigência de KMS/HSM durante o beta fechado: a chave de licenciamento permanece em arquivo na VPS com controles compensatórios implementados e validados — permissões restritas, SSH somente por chave, criptografia de volume OCI, monitoramento de integridade SHA-256 dos segredos a cada 15 minutos pelo `portal-monitor`, cópia offline verificada na estação do operador e blast radius limitado — documentados na seção 6.11.4 do runbook. A migração para HSM/KMS/esquema compatível é obrigatória antes da produção formal e o AWS KMS não suporta Ed25519 (decisão de arquitetura pendente). Com isso **todos os bloqueadores do beta externo estão resolvidos ou formalmente adiados com decisão documentada**; para produção formal restam KMS/HSM e a cópia de backups por object storage.
- Na versão 0.2.0, o servidor DMC ganhou conta local com perfil/e-mail opcional e alteração da própria senha, recuperação por token de e-mail quando SMTP está configurado, downloads autenticados/auditados dos pacotes locais de agentes, CMD Windows pré-configurado com validação SHA-256 e exibição controlada de códigos novos de enrollment mediante senha atual + TOTP; os códigos novos mantêm hash para verificação e cópia reversível cifrada com XChaCha20-Poly1305, enquanto códigos antigos continuam irrecuperáveis. A interface administrativa ganhou arquitetura inicial de internacionalização com detecção do navegador antes do login, preferência persistente de idioma/tema e catálogo inglês progressivo.
- Na versão 0.2.1, o build operacional do servidor Windows passou a embutir a chave pública Ed25519 do portal de licenciamento como fallback quando `license_public_key` está vazio, usando a âncora pública versionada `tools/signing/license-portal-production-public-key.txt`; valores explícitos de runtime continuam tendo precedência para laboratório. Instalações 0.2.0 sem ativação precisam de correção manual ou upgrade manual por MSI corrigido. A verificação ainda usa uma única chave por vez; rotação por `kid` continua pendente e deve anteceder qualquer troca operacional da chave de assinatura.
- Na versão 0.2.4, o explorador de arquivos do console recebeu árvore hierárquica expansível de pastas, painel de conteúdo somente com arquivos, exclusão recursiva controlada de diretórios, seleção múltipla Ctrl/Shift de arquivos, acompanhamento persistente/cancelamento cooperativo de exclusões recursivas, upload/download de arquivos entre o navegador e agentes e retomada parcial de transferências agente-agente. Pastas são navegadas/selecionadas/arrastadas pela árvore; a raiz não é selecionável para operação. A exclusão recursiva usa o campo `recursive` no contrato Protobuf/OpenAPI, exige agente 0.2.4 ou superior, tem pedido e resultado auditados, rejeita raiz do filesystem e symlink como alvo, não segue symlinks internos e exige digitação do nome exato da pasta na interface; agentes 0.1.39–0.2.3 mantêm somente exclusão não recursiva. Exclusões recursivas criam trabalhos persistentes `file_delete_jobs` serializados por dispositivo e por sobreposição de caminho, com progresso de entradas processadas/descobertas, estágio `queued`/`deleting`/`cancelling`/`interrupted`/`finished`, cancelamento cooperativo por `FileOperationCancel` e reconciliação conservadora como falha interrompida/incerta após reinício do servidor. A seleção múltipla alterna itens com Ctrl, seleciona intervalo com Shift, é operável por teclado nas linhas e permite copiar arquivos em transferências independentes ou excluí-los sequencialmente após confirmação, sem transação global. Uploads e downloads de arquivos regulares entre o navegador e um agente 0.1.39+ usam endpoints dedicados do servidor, que retransmite chunks sequenciais sem persistir o conteúdo, compartilha o limite de concorrência com transferências agente-agente, verifica tamanho/SHA-256 e registra pedido/resultado em auditoria; cancelamento ou fechamento da página interrompe a transferência, sem fila durável nem retomada parcial. Transferências agente-agente interrompidas voltam à fila preservando progresso quando origem e destino são agentes 0.2.4 ou superior: o destino mantém o temporário `.dmctransfer-<transfer_id>.tmp`, o servidor persiste `transferred_bytes` e `resume_sha256`, e origem/destino validam localmente o encadeamento SHA-256 dos chunks confirmados antes de continuar; hash/temporário inválido, mudança de tamanho ou agente mais antigo reiniciam do zero, enquanto cancelamento/falha terminal descartam o temporário com limpeza defensiva na reconexão. Validação local atual: testes Go/frontend, typecheck/build, pipeline Go de upload/download com arquivo não vazio e arquivo vazio usando agente real em websocket, e validação em navegador com API simulada para confirmação incorreta/correta, envio de `recursive=true`, refresh da árvore, comportamento de agente antigo, seleção Ctrl/Shift, cópia de 4 arquivos, exclusão em lote, progresso de exclusão recursiva, cancelamento em execução, retorno do painel ao diretório pai após término e conclusão visual de download/upload pelo navegador; testes Go de integração cobrem retomada de arquivo com prefixo validado mesmo quando o restante da origem mudou e reinício completo quando o temporário está corrompido. Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.4 foram gerados com manifestos de atualização assinados e hashes registrados no `CHANGELOG.md`. Validação operacional Windows/Linux permanece pendente no roadmap 0.2.x.
- Na versão 0.2.5, o módulo de arquivos ganhou políticas de diretórios por dispositivo: migração `000016_device_file_policies.sql`, endpoints `/devices/{id}/file-policy` e editor na interface com regras independentes de leitura/escrita nos modos `unrestricted`, `allowlist` e `denylist`, até 32 raízes absolutas por regra. O servidor avalia a política antes de listagens, `mkdir`/`rename`/`delete`, transferências agente-agente, cópias recursivas, exclusões recursivas persistentes e uploads/downloads navegador-agente; alterações são auditadas como `device.file_policy_updated` e bloqueios como `device.file_access_denied`. A verificação é lexical e centralizada no servidor como barreira operacional do módulo de arquivos, não sandbox completa: symlinks dentro de raízes permitidas podem resolver para fora conforme o sistema operacional, e terminal remoto/comandos seguem fora desse escopo até controle equivalente. Consentimento local continua pendente.
- Na versão 0.2.5, o servidor ganhou administração local de usuários e RBAC granular do módulo de arquivos por papel/dispositivo/caminho: endpoints `/users` permitem a administradores criar contas `admin`/`operator`/`viewer`, alterar papel/ativação/perfil, redefinir senha e redefinir MFA de outros usuários, com proteção contra rebaixar/desativar a própria conta ou remover o último administrador ativo; a interface de configurações ganhou painel de usuários. A migração `000017_file_access_grants.sql` adiciona concessões `read`/`write` para `operator`/`viewer` por dispositivo e raízes absolutas, gerenciadas no editor de acesso do explorador; escrita implica leitura, viewer não recebe escrita e raízes vazias significam o dispositivo inteiro. Operator/viewer não têm acesso a arquivos por padrão, são avaliados antes das políticas de diretório em listagens, uploads/downloads, operações, transferências, cópias/exclusões recursivas e revalidação de trabalhos persistentes, e só consultam/cancelam trabalhos criados pelo próprio usuário; administradores continuam irrestritos por RBAC, mas ainda sujeitos às políticas de diretório. Terminal remoto, comandos, aprovação, implantação, licenciamento, auditoria e backup continuam restritos a administradores. O consentimento local interativo foi adiado conscientemente; a evolução planejada é uma matriz RBAC configurável em três níveis — concessões base por papel, exceções por grupos de computadores por técnico e exceções por computador individual por técnico — com precedência individual > grupo > papel, inicialmente para arquivos e depois para demais recursos sensíveis; administradores sempre terão acesso completo.
- Na versão 0.2.5, a fidelidade de cópia foi ampliada: transferências e cópias recursivas aceitam `collision_strategy` `fail`/`overwrite`/`rename`, mantendo compatibilidade com `overwrite` legado; `rename` exige agente de destino 0.2.5+ e usa o caminho final confirmado pelo agente quando um sufixo `(n)` é escolhido. Agentes 0.2.5+ propagam data de modificação e bits POSIX de permissão de arquivos regulares para destinos compatíveis, sem converter modos artificiais de Windows em permissões POSIX inseguras no Linux; ACLs, proprietário/grupo, xattrs, fluxos alternativos e metadados de diretórios continuam não preservados. Cópias recursivas ganharam `incompatible_name_strategy` `skip`/`rename`, com sanitização de caracteres inválidos/nomes reservados do Windows e tratamento explícito de colisões por maiúsculas/minúsculas. A interface oferece as opções de colisão e nomes inválidos, e uploads pelo navegador enviam a data local do arquivo.
- Instaladores Windows de servidor/agente e pacotes DEB Linux amd64/arm64 0.2.5 foram gerados e validados localmente: MSIs com `ProductVersion=0.2.5`, `dmc-server.exe -version` retornando `0.2.5`, manifestos Ed25519 de atualização verificados criptograficamente e catálogo `dist/portal-artifacts/` exportado com quatro artefatos e hashes registrados no `CHANGELOG.md`.
- Na versão 0.2.6, a análise visual de uso de disco foi implementada e empacotada ponta a ponta: o contrato Protobuf ganhou `FileScanRequest`/`FileScanProgress`/`FileScanNode`/`FileScanResult`; agentes 0.2.6+ percorrem somente metadados sequencialmente, sem seguir symlinks nem ler conteúdo, com cancelamento cooperativo, limites de profundidade/entradas/filhos visíveis e agregação `other_*`; o servidor expõe `/devices/{id}/disk-scans`, aplica concessões de leitura e políticas de diretório, permite uma análise ativa por dispositivo, mantém histórico curto em memória, audita pedido/cancelamento/término e falha análises quando o agente desconecta. O explorador ganhou ação **Uso de disco** com progresso, cancelamento, treemap proporcional e lista de maiores itens. Instaladores Windows/DEB Linux 0.2.6, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; a operação de varredura/cancelamento foi validada ponta a ponta em Windows real e em Linux ARM64 real na VPS Oracle, com processos temporários e limpeza dos artefatos ao final. O portal comercial de produção foi atualizado para 0.2.6 e o catálogo operacional passou a publicar os quatro artefatos da versão, com consulta/download machine-to-machine, página pública de evolução, backups e monitoramento final validados.
- Na versão 0.2.7, o servidor DMC passou a ser distribuído também em pacotes DEB Linux `amd64`/`arm64` gerados pelo build operacional: binário estático, console web embutido, unidade systemd, usuário dedicado `dmc-server`, configuração preservada em `/etc/dmc-server/dmc-server.json`, dados em `/var/lib/dmc-server` e payloads de agentes Windows/Linux. A exportação do portal passou a conter seis artefatos, com SHA-256 e manifestos Ed25519 dos pacotes de servidor. O upgrade amd64 0.2.6→0.2.7 foi validado em WSL Ubuntu preservando configuração/banco/login; instalação/remoção arm64 foram validadas em teste efêmero contido na VPS Oracle sem impacto ao portal. O upgrade do servidor Linux permanece manual por DEB verificado, sem autoatualização assistida; SMB/RPC continua exclusivo de servidor Windows. O runbook operacional é `docs/runbooks/instalacao-servidor-linux.md`. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.7 em 2026-12-15, com downloads autenticados dos seis artefatos, seleção machine-to-machine Windows validada e monitoramento final íntegro.
- Na versão 0.2.8, a autoatualização assistida do servidor foi estendida a Linux `amd64`/`arm64` com o mesmo comportamento do Windows: detecção periódica no portal, aviso na interface e aplicação somente após confirmação do administrador. O pacote DEB passa a instalar `dmc-server-update-helper.path` e `dmc-server-update-helper.service`; o helper root `oneshot` é acionado por solicitação atômica, revalida assinatura/anti-rollback/plataforma/tamanho/SHA-256/metadados DEB, copia o pacote para staging root-only e executa `dpkg` de forma não interativa. O fluxo real 0.2.8→0.2.9 foi validado em WSL Ubuntu amd64 com portal de teste local, reconciliando a versão-alvo e preservando banco/login/configuração; testes negativos cobrem assinatura inválida, rollback, plataforma errada e pacote adulterado antes do `dpkg`. Servidores Linux 0.2.7 precisam de uma última migração manual para receber o helper. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.8 em 2026-12-15, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro. SMB/RPC continua exclusivo de servidores Windows.
- Na versão 0.2.9, o módulo de anotações operacionais do dispositivo foi implementado e empacotado: migração `000019_device_notes.sql`, endpoints `/devices/{id}/notes` e painel na área de trabalho do dispositivo. As anotações ficam somente no SQLite do servidor, sem mensagens ao agente, e podem ser usadas mesmo com dispositivo offline/pendente; todos os papéis autenticados leem, `admin`/`operator` criam, operadores alteram ou excluem somente os próprios registros e administradores moderam todos. O conteúdo é limitado a 4000 caracteres Unicode após trim, com criador/último editor/timestamps e auditoria `device.note_created`/`device.note_updated`/`device.note_deleted`; não há versionamento visual do texto anterior nesta etapa. Instaladores Windows/DEB Linux 0.2.9, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.9 em 2026-12-15, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro.
- Na versão 0.2.30, a captura Linux em sessões Wayland passou a usar o portal XDG (`org.freedesktop.portal.Screenshot`) implementado com cliente D-Bus nativo em Go (`godbus/dbus`) no próprio agente — único mecanismo legítimo remanescente no GNOME atual, que restringe a interface privada do shell aos backends de portal e quebrou até o gnome-screenshot. O helper `desktop-capture-helper portal` executa na sessão do usuário, semeia a permissão `yes` do app-id vazio no permission store (assinatura completa `sbsa{sas}v` com o quinto argumento variant), captura não interativa com tempo limite e remove o resíduo; a autorização ao usuário local permanece governada pela política de consentimento do DMC. Método `portal-xdg` é o primeiro candidato automático em Wayland, selecionável pelo operador, com sondagem real de presença do portal (`portal-probe`) nas capacidades. Corrigida a dupla serialização de JSON que impedia gravar a exceção de consentimento por dispositivo no console. Validado em campo em VM Ubuntu 26.04 GNOME/Wayland com capturas reais consecutivas concluídas em modo automático. **Lição de laboratório registrada em problemas-e-solucoes: builds de teste devem usar versões estritamente numéricas — sufixos textuais quebram todos os portões de capacidade do servidor.**
- Na versão 0.2.29, a presença online/offline foi corrigida para sobreviver corretamente a reinícios do servidor: a inicialização reconcilia dispositivos persistidos como `online` para `offline` antes de aceitar agentes, o shutdown controlado fecha explicitamente as sessões websocket e aguarda sua finalização por até cinco segundos para gravar a transição, e a importação de backup aplica a mesma reconciliação porque o banco restaurado pode conter presença obsoleta. Agentes realmente ativos voltam a aparecer online automaticamente no primeiro heartbeat após reconectar. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.29 na VPS Contabo em 2026-12-19 — primeira publicação pós-cutover — com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups pré/pós concluídos e monitoramento final 15/15 íntegro.
- Na versão 0.2.28, o consentimento local em Linux passou a usar diálogo nativo do próprio agente sobre o protocolo X11 — executado como helper com as credenciais do usuário da sessão, funcionando em X11 e em Wayland via Xwayland, sem depender de zenity/kdialog como caminho primário — e a política de consentimento ganhou exceção por dispositivo persistida, restrita a administradores, auditada e prevalecente sobre a política global para atender máquinas não supervisionadas, gerenciada pela nova guia Consentimento local no console.
- Na versão 0.2.27, a captura Linux evoluiu em três eixos. (1) Captura X11 nativa implementada no próprio binário do agente pela biblioteca Go pura xgb (`agents/shared/desktopcapture/x11capture_linux.go`), sem dependência de pacotes: helper subprocesso `desktop-capture-helper x11` executa com as credenciais/ambiente do usuário da sessão — nunca root — lendo a janela raiz em depth 24 (24/32 bpp) com big-requests e recusa explícita de formatos fora do suportado; é o primeiro candidato em sessões X11 e a descoberta de Xauthority passou a cobrir caminhos GDM/SDDM. Em Wayland a captura nativa não é candidata — limitação física documentada. (2) Sondagem de capacidades por `GET /devices/{id}/desktop-capture-capabilities` (agente 0.2.27+, metadados apenas, sem captura): tipo/usuário da sessão, ambiente de desktop detectado por processos em /proc, distro de `/etc/os-release`, métodos utilizáveis e viabilidade de instalação; agentes antigos recebem 200 com estado unsupported. (3) Instalação remota assistida do gnome-screenshot pelos endpoints administradores `POST/GET /devices/{id}/desktop-capture-tool-installs[/{installId}]`: whitelist rígida de pacote único em servidor e agente, apt-get não interativo com timeout de 4 min/etapa e retentativa após `apt-get update`, verificação executável pós-instalação, saída sanitizada limitada, mutex de serialização no agente, falha em desconexão, resultados somente em memória por 10 minutos e auditoria `device.desktop_capture_tool_install_requested`/`_finished`. O operador pode escolher o método de captura (auto/native-x11/gnome-screenshot/grim/spectacle/imagemagick) validado por whitelist no servidor e aplicado no agente com falha explícita quando inaplicável à sessão. Laboratório confirmou que GNOME/Wayland bloqueia captura silenciosa por terceiros inclusive pela interface D-Bus do shell (`AccessDenied`, Ubuntu 26.04) — o desenho de instalação assistida é a resposta legítima, não contorno. O console ganhou painel de capacidades, seletor de método e botão de instalação visível somente para admin em Linux com apt e sem gnome-screenshot. OpenAPI 0.2.27 totaliza 100 caminhos; Protobuf recebeu `method` em DesktopCaptureRequest e as mensagens/envelopes de capacidades e instalação. Instaladores Windows/DEB Linux 0.2.27, manifestos assinados e catálogo local do portal foram gerados/validados com seis assinaturas Ed25519 verificadas criptograficamente; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.27 em 2026-12-19, com seleção/download machine-to-machine validados para as três plataformas, backups concluídos e monitoramento final 15/15 íntegro (registro operacional na seção 6.11.26 do runbook do portal). Pendência honesta: exercício em sessão X11 real e fluxo de instalação em campo permanecem verificação operacional recomendada.
- Na versão 0.2.26, foi implementada a primeira fatia preparatória do desktop remoto: captura estática sob demanda da área de trabalho em Windows/Linux, sem streaming nem controle de entrada. O servidor expõe `POST/GET /devices/{id}/desktop-captures[/{captureId}[/image]]` com imagens JPEG de até 3 MiB somente em memória por dois minutos — nunca em banco/disco —, uma captura ativa por dispositivo, quatro concorrentes globais, timeout de 155 segundos, 16 capturas retidas e falha em desconexão do agente; administradores veem todas as capturas e demais operadores somente as próprias. A matriz RBAC de acesso remoto ganhou a permissão `desktop` pela migração `000026_remote_access_desktop_permission.sql` — que recria as tabelas de concessões/exceções por limitação do SQLite — com a mesma precedência individual > grupo mais restritivo > base, e a política de consentimento local se aplica: modo `consent` falha fechada e agentes anteriores à 0.2.26 são recusados. No Windows, a captura usa helper GDI em subprocesso dentro da sessão interativa com falha explícita em tela bloqueada/desktop seguro; no Linux, o agente usa logind para a sessão gráfica e `grim`/`gnome-screenshot`/`spectacle` em Wayland ou `import`/`magick` em X11, com os temporários PNG lidos sempre com as credenciais do usuário da sessão — nunca como root — para impedir leitura privilegiada por substituição de arquivo. A validação real em laboratório X11/Wayland permanece pendente e documentada. O console ganhou a guia de visualização remota (`DesktopCapturePanel`) com confirmação explícita, predefinições de qualidade/tamanho e download da imagem; auditoria registra `device.desktop_capture_requested`/`_finished`/`_image_accessed`. O contrato Protobuf recebeu as mensagens no campo 24 e o OpenAPI 0.2.26 totaliza 97 caminhos. Instaladores Windows/DEB Linux 0.2.26, manifestos assinados, catálogo local do portal e pacote `portal-artifacts-0.2.26.tar.gz` foram gerados/validados, com `ProductVersion=0.2.26`, equivalência bit a bit dos agentes embutidos nos DEBs do servidor e seis assinaturas Ed25519 verificadas criptograficamente; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.26 em 2026-12-18, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro (registro operacional na seção 6.11.25 do runbook do portal).
- Na versão 0.2.25, o aviso de nova versão do servidor passou a incluir link externo para a página pública `#/evolucao` do portal comercial tanto na Visão geral quanto em Configurações, permitindo conferir novidades antes de confirmar a atualização. Os gráficos de linha do Monitor de recursos passaram a exibir horário inicial/final, quantidade de amostras e duração real da janela, posicionando pontos proporcionalmente aos timestamps em vez de presumir espaçamento fixo; é alteração de apresentação, sem mudança de telemetria, API, protocolo ou permissões. O planejamento futuro passou a registrar explicitamente o agente Windows ARM64 — com Surface Pro 11 do usuário disponível para compilação/teste — e a guia de baixa prioridade **Configurações do Dispositivo**, incluindo o futuro Monitor de Área de Transferência sob restrições de plataforma, consentimento, privacidade, retenção e auditoria. Instaladores Windows/DEB Linux 0.2.25, manifestos assinados, catálogo local do portal e pacote `portal-artifacts-0.2.25.tar.gz` foram gerados/validados, com SHA-256 sidecars dos MSIs, metadados DEB, console web incorporado e seis assinaturas Ed25519 verificadas criptograficamente; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.25 em 2026-12-18, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final íntegro.
- Na versão 0.2.24, três frentes de segurança/operação foram implementadas e empacotadas. Primeiro, a implantação remota Linux passou a exigir fingerprint SHA-256 de host key SSH por alvo, com endpoint de descoberta não autenticada somente para conferência humana, persistência do fingerprint por não ser segredo e comparação de pinning em tempo constante; divergência bloqueia a conexão. Lotes reconciliados como interrompidos após reinício do servidor passaram a poder ser retomados no mesmo histórico por `POST /remote-deployments/{id}/resume`, reutilizando o código de ativação original quando disponível, preservando sucessos/falhas conhecidos e executando somente alvos `interrupted` após nova entrada manual das credenciais efêmeras. Segundo, terminal remoto e execução de comandos passaram a ter matriz RBAC própria na migração `000025_remote_access_rbac.sql`: concessões base por dispositivo somente para `operator` e exceções `deny`/`allow` por usuário em escopo grupo/dispositivo, separadas por permissão, com precedência individual > grupo mais restritivo > base, administradores irrestritos, bloqueio efetivo permanente para viewer e auditoria das decisões. Terceiro, o contrato Protobuf ganhou modo/timeout/solicitante de consentimento e os agentes Windows/Linux passaram a exibir indicação ou diálogo de consentimento na sessão gráfica local; o modo `notify` é melhor esforço sem bloqueio, enquanto `consent` falha fechada em recusa, timeout, ausência de sessão gráfica ou mecanismo indisponível, sem exibir o conteúdo do comando por poder conter segredos. A política é global em Configurações e agentes anteriores à 0.2.24 são recusados com `local_consent_unsupported` para não contornar a exigência. Instaladores Windows/DEB Linux 0.2.24, manifestos assinados, catálogo local do portal, pacote `portal-artifacts-0.2.24.tar.gz`, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados, com SHA-256 sidecars e seis assinaturas Ed25519 verificadas criptograficamente; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.24 em 2026-12-18, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup concluído e monitoramento final 15/15 íntegro.
- Na versão 0.2.24, foi corrigido defeito latente da implantação remota WinRM que abortava a instalação em tempo de parse do PowerShell (`MissingArgument`): elementos de opção do msiexec (`/i`, `/qn`, `/norestart`, `/l*v`) eram inseridos sem aspas no array de argumentos e lidos como operador de divisão. A geração foi extraída para a função pura `windowsInstallScript` com todos os elementos citados por `psSingleQuoted` e testes de regressão; o defeito só foi exposto em campo porque a cópia anterior por stdin nunca deixava a instalação ser alcançada.
- Na versão 0.2.23, instalações remotas sem sucesso passaram a poder ser retentadas: o endpoint `POST /remote-deployments/{id}/retry` e o botão **Tentar novamente** no acompanhamento criam um novo lote clonando somente os alvos com estado `failed`/`interrupted`/`canceled` — alvos bem-sucedidos nunca são repetidos — reutilizando endereço do servidor, hosts, portas, usuários, métodos, protocolo e parâmetros TLS do lote original. A migração `000023_remote_deployment_target_conn.sql` passou a persistir `use_tls` e `insecure_skip_verify` por alvo para permitir a clonagem fiel; as credenciais continuam efêmeras e são informadas novamente a cada retentativa, com auditoria `deployment.remote_retry_created` vinculando o novo lote ao de origem.
- Na versão 0.2.22, três melhorias operacionais na instalação remota de agentes foram implementadas. Primeiro, a cópia do pacote no método WinRM foi reescrita como pull HTTP — o destino baixa o MSI diretamente do endpoint público `/api/v1/agent-updates/windows/x64/download` do servidor e verifica tamanho/SHA-256 do manifesto assinado — eliminando a paralisia de horas causada pela transmissão anterior pelo stdin do WinRM, cujo transporte NTLM de conexão única era afogado pelo polling de saída da biblioteca (ADR `0002`); o endpoint de download foi excluído do timeout genérico e teve o prazo de escrita estendido para links lentos. Segundo, lotes em andamento podem ser cancelados por `POST /remote-deployments/{id}/cancel` e pelo botão **Cancelar lote**, com marcação otimista imediata dos alvos, consolidação do estado real ao desenrolar e o novo estado `canceled` em lotes/alvos. Terceiro, o serviço do servidor pode ser reiniciado pela interface em **Configurações** e por `POST /server/restart` quando executa como serviço do Windows (processo auxiliar destacado religa o serviço) ou sob systemd no Linux (encerramento limpo religado por `Restart=always`); ambas as operações são restritas a administradores, confirmadas e auditadas. Instaladores Windows/DEB Linux 0.2.22, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados, com as seis assinaturas Ed25519 verificadas criptograficamente; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.22 em 2026-12-17, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro.
- Na versão 0.2.21, a primeira fatia da matriz RBAC granular em três níveis foi implementada para o módulo de arquivos: migração `000022_file_access_overrides.sql`, tabela `file_access_overrides`, endpoints `/file-access-overrides` restritos a administradores e página **Permissões de arquivos**. Exceções por usuário podem ter escopo `device` ou `device_group` e acesso pretendido `deny`/`read`/`write`; somente `operator`/`viewer` participam da matriz, porque administradores sempre têm acesso completo. A precedência efetiva é individual > grupo > política base por papel/dispositivo/caminho: exceção individual decide sozinha, múltiplos grupos usam a exceção mais restritiva (`deny` > `read` > `write`) e `file_access_grants` passa a ser somente o nível base. Viewer não pode receber nova exceção `write` e escrita preexistente vira leitura efetiva após rebaixamento; políticas de diretório continuam restrições independentes aplicadas depois do RBAC, inclusive a administradores. Trabalhos persistentes revalidam o criador no despacho. Auditoria registra CRUD de exceções e fonte da decisão em bloqueios; excluir grupos remove exceções associadas e informa a contagem. Instaladores Windows/DEB Linux 0.2.21, manifestos assinados, catálogo local do portal, pacote `portal-artifacts-0.2.21.tar.gz`, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.21 em 2026-12-17, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro.
- Na versão 0.2.20, os grupos manuais de dispositivos foram implementados e empacotados como fundação do RBAC futuro: migração `000021_device_groups.sql`, tabelas `device_groups`/`device_group_memberships`, endpoints `/device-groups` e página **Grupos**. O modelo é many-to-many, com nome único case-insensitive, descrição, criador/timestamps e associações auditadas; administradores gerenciam grupos/membros e todos os usuários autenticados consultam. A lista de dispositivos exibe grupos, busca por seus nomes e filtra por grupo ou por dispositivos sem grupo. A substituição de membros é transacional e valida existência/duplicados/limite de mil identificadores. Os grupos ainda não concedem nem negam acesso; eles criam o escopo estável para futuras exceções por técnico/grupo, com exceções individuais por dispositivo prevalecendo na ordem individual > grupo > papel. Excluir grupo não remove dispositivos. Instaladores Windows/DEB Linux 0.2.20, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.20 em 2026-12-17, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro.
- Na versão 0.2.19, o bloqueio/desbloqueio remoto básico foi implementado e empacotado: contrato Protobuf `DeviceLockRequest`/`DeviceLockResult`, endpoints `/devices/{id}/lock-operations` somente para administradores e cartão **Bloqueio remoto** no dashboard do dispositivo. Windows enumera sessões interativas pelas APIs WTS e executa `LockWorkStation` por helper dentro da sessão; desbloqueio Windows é rejeitado porque o usuário precisa desbloquear localmente. Linux usa `loginctl`/`systemd-logind`, limitado a sessões que declaram `CanLock`, para `lock-sessions`/`unlock-sessions`. O servidor exige dispositivo aprovado/online e agente 0.2.19+, aplica uma operação ativa por dispositivo, limite global, timeout, falha por desconexão, sanitização e retenção somente em memória por até dez minutos; auditoria registra ação/mecanismo/quantidades/resultado. O recurso é pontual e reversível, não é anti-roubo, não mantém contenção contínua e não contorna credenciais; permissão granular própria, macOS e enforcements persistentes permanecem pendentes. Instaladores Windows/DEB Linux 0.2.19, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.19 em 2026-12-16, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro.
- Na versão 0.2.18, a consulta remota de logs do Windows/Linux foi implementada e empacotada: contrato Protobuf `LogQueryRequest`/`LogQueryResult`/`LogEntry`, coletores sob demanda por PowerShell/`Get-WinEvent` no Windows e `journalctl` JSON no Linux, endpoints `/devices/{id}/log-queries` somente para administradores e cartão **Logs do sistema** no dashboard do dispositivo. O servidor valida dispositivo online/aprovado, plataforma e agente mínimo 0.2.18, aplica janela máxima de sete dias, até oito canais, duas consultas ativas por dispositivo/doze globais, timeout, limites de entradas/varredura e sanitização; resultados permanecem somente em memória por até dez minutos e nunca entram no SQLite/backup/portal. Auditoria registra metadados e quantidades, mas somente comprimentos dos filtros livres de fonte/texto. Coleta contínua, histórico, cancelamento dedicado, permissão granular separada, arquivos `/var/log` fora do journald e macOS permanecem fora desta etapa. Instaladores Windows/DEB Linux 0.2.18, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.18 em 2026-12-16, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro.
- Na versão 0.2.17, o dashboard expansível do dispositivo foi corrigido para eliminar duplicação visual: o resumo compacto passou a existir apenas no estado recolhido e é ocultado visual/semanticamente quando qualquer cartão é expandido, fazendo do detalhamento a fonte única de leitura. A correção fica centralizada em `apps/admin-web/src/components/monitor/DashboardCard.tsx`, vale para todos os cartões e é coberta por testes SSR de acessibilidade/visibilidade. É alteração exclusivamente de apresentação, sem mudança de coleta, protocolo, API, permissões ou persistência. Instaladores Windows/DEB Linux 0.2.17, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; não houve publicação operacional individual da 0.2.17, mas sua entrada de evolução passou a estar visível com a publicação operacional da 0.2.18.
- Na versão 0.2.16, o gerenciamento inicial reversível de programas de inicialização foi implementado e empacotado: agentes Windows/Linux coletam itens com identificador opaco estável, escopo, mecanismo, origem, usuário, estado e capacidade de alteração. Windows cobre entradas `Run`/`RunOnce` de HKLM/HKU carregadas com desativação reversível em subchave controlada e proteção contra colisões; Linux cobre arquivos XDG autostart regulares com escrita atômica e symlinks somente leitura. O servidor expõe operações assíncronas somente para administradores, valida inventário/versão/plataforma/concorrência, falha operações na desconexão, corrige o inventário persistido após sucesso e audita sem linha de comando. O dashboard do dispositivo ganhou o cartão **Inicialização**; operadores/visualizadores veem metadados, mas não comandos. Inclusão, exclusão permanente, tarefas agendadas, pastas Startup, hives offline, units systemd e scripts de sessão permanecem fora desta etapa. Instaladores Windows/DEB Linux 0.2.16, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.16 em 2026-12-16, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final íntegro. Artefatos antigos não referenciados pelo manifesto ativo foram removidos do diretório operacional somente após confirmação de integridade no backup, resolvendo um alerta real de projeção de disco.
- Na versão 0.2.15, o Monitor de recursos foi reorganizado como dashboard expansível do dispositivo: cartões de desempenho, armazenamento, rede, sistema, hardware/periféricos, usuários/sessões e serviços exibem resumos operacionais, mini-gráficos, contagens e tons de saúde, enquanto o detalhamento completo abre inline em largura completa com animação acessível. A expansão preserva o conteúdo montado durante atualizações de 5 segundos; o teste de velocidade fica dentro do cartão de rede e o inventário detalhado dentro do cartão de hardware. O modelo de resumo em `apps/admin-web/src/components/monitor/model.ts` consolida volumes, severidade, dados desatualizados e contagens para testes. É uma alteração exclusivamente de apresentação, sem nova coleta, protocolo, API, permissão ou persistência. Instaladores Windows/DEB Linux 0.2.15, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.15 em 2026-12-16, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro.
- Na versão 0.2.14, o inventário ampliado de hardware interno/externo foi implementado e empacotado: contrato Protobuf `HardwareInventory`/`HardwareComponent`, coleta Windows por WMI/CIM/PnP e coleta Linux por sysfs/DMI, `/proc/cpuinfo`, dmidecode/lspci/lsusb quando disponíveis, PCI/USB, DRM, input, ALSA, power_supply e TPM. Componentes heterogêneos carregam categoria, identificação comum e propriedades flexíveis; estados `ok`/`partial`/`unavailable`/`unsupported` e fontes ausentes são explícitos, sem simulação. A coleta detalhada é cacheada no agente por até seis horas, deduplicada por identificador quando possível e limitada a 512 componentes; o servidor persiste o retrato atual, audita contagem/estado e o Monitor de recursos ganhou painel pesquisável por categoria. Instaladores Windows/DEB Linux 0.2.14, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; a projeção WMI foi corrigida para não usar propriedades inexistentes e validada em Windows real com 225 componentes, incluindo câmera e sensores.
- Na versão 0.2.13, o teste de velocidade dispositivo–servidor foi implementado e empacotado: contrato Protobuf `SpeedTest*` compartilhado, execução somente em memória nos agentes Windows/Linux, endpoints `/devices/{id}/speed-tests` restritos a administradores e painel no Monitor de recursos com confirmação, limites de 3–15 segundos e 1–128 MiB por direção, progresso, cancelamento, latência estimada e taxas de download/upload. O servidor permite um teste ativo por dispositivo e quatro no total, falha execuções em desconexão, mantém somente histórico curto em memória e audita pedido/cancelamento/término. Escritas WebSocket agente↔servidor ganharam prazo de 30 segundos por mensagem; o build Windows de release passou a exigir Git Bash em vez do bash do WSL ao gerar DEBs. Instaladores Windows/DEB Linux 0.2.13, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.2.13 em 2026-12-15, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro.
- Em 2026-12-15, o teste de velocidade de internet foi formalmente suspenso por decisão de produto por não ser necessário à ferramenta neste momento. Ele não entra no ciclo atual de diagnóstico e só deve ser reavaliado diante de necessidade operacional concreta; o teste dispositivo–servidor permanece implementado porque mede o caminho operacional real do DMC.
- Na versão 0.2.12, o Monitor de recursos passou a incluir processos, serviços, telas e temperaturas: contrato Protobuf `ProcessMetrics`/`ThermalZoneMetrics` em `MetricsReport` e `ServiceInventory`/`DisplayInventory` em `InventoryReport`. Processos usam Toolhelp32 com deltas de CPU no Windows e `/proc` no Linux, limitados aos maiores consumidores; serviços usam o SCM no Windows e systemd no Linux; telas usam `EnumDisplaySettings` no Windows — com deslocamentos do DEVMODE verificados empiricamente, pois o layout Go não corresponde ao nativo — e conectores DRM no Linux; temperaturas usam hwmon somente no Linux, pois o Windows não expõe sensores de forma confiável sem drivers do fabricante. Instaladores Windows/DEB Linux 0.2.12, manifestos assinados e catálogo local do portal foram gerados/validados. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.12 em 2026-12-15, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro; a versão 0.2.11 não foi publicada individualmente por ser estritamente inferior.
- Na versão 0.2.11, o Monitor de recursos passou a incluir GPUs/aceleradores, tipo de armazenamento e boot: contrato Protobuf `GpuMetrics` em `MetricsReport` e `StorageDeviceInventory` em `InventoryReport`. Windows mede utilização pelos contadores PDH do WDDM agrupados por `phys_N` (aproximação da soma dos motores, correspondência posicional de melhor esforço com os adaptadores do registro) e usa `nvidia-smi` quando presente; Linux usa DRM em sysfs (`gpu_busy_percent`, `mem_info_vram_*`) e `nvidia-smi`. NPUs são apenas detectadas por nome — inclusive Intel AI Boost na classe ComputeAccelerator `{f01a9d53-3ff6-48d2-9f97-c8a7004be10c}` — sem métricas uniformes. O inventário de armazenamento usa `IOCTL_STORAGE_QUERY_PROPERTY`/`IOCTL_VOLUME_GET_VOLUME_DISK_EXTENTS` no Windows (exige contexto de serviço) e `/sys/block`/`rotational` no Linux, com mapeamento de melhor esforço para volumes. O cartão de sistema exibe tempo ligado e "ligado desde" derivados do uptime. Medidas não expostas são sinalizadas, nunca simuladas. Instaladores Windows/DEB Linux 0.2.11, manifestos assinados e catálogo local do portal foram gerados/validados; a publicação no portal de produção permanece como passo operacional separado.
- Na versão 0.2.10, o monitoramento operacional passou a incluir usuários e sessões: contrato Protobuf `UserSessionsReport`, coleta nativa por WTS/LogonUI no Windows e por systemd-logind/`who`/`last` no Linux, migração `000020_device_user_sessions.sql`, persistência do retrato atual, último usuário na lista de dispositivos e painel **Usuários e sessões** no Monitor de recursos. Windows expõe sessões desconectadas quando o sistema as reporta; Linux indica explicitamente que não há fonte uniforme equivalente. Horário de logon e demais campos indisponíveis ficam desconhecidos, sem simulação. Instaladores Windows/DEB Linux 0.2.10, manifestos assinados, catálogo local do portal, `CHANGELOG.md` e página `#/evolucao` foram gerados/validados. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.10 em 2026-12-15, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 e monitoramento final íntegro.
- Na versão 0.2.3, o portal ganhou painel administrativo interno mínimo em `#/admin`: usuários/sessões próprios com cookie `portal_internal_session`, MFA TOTP obrigatório, papéis `viewer`/`operator`, pesquisa/detalhe de contas/instalações/licenças/billing/auditoria e revogação interna com step-up TOTP, motivo, confirmação e auditoria por ator interno. O primeiro usuário usa bootstrap controlado somente com `internal_users` vazio; usuários adicionais são criados e usuários existentes são desativados pelos modos operacionais do binário `portal-api`, documentados no runbook. A implantação na VPS Oracle foi concluída em 2026-12-14: a migração `000005_internal_admin.sql` está aplicada, `admin@anducore.com` foi provisionado como `operator`, o bootstrap temporário foi removido e o monitoramento final ficou íntegro; a conclusão do MFA no autenticador é ação manual do operador no primeiro acesso. Gestão completa de usuários pela interface, notas, reprocessamento de webhooks, ajustes comerciais e métricas/antifraude continuam pendentes.
- Comandos de desenvolvimento Go centralizados em `tools/dev.ps1`; detalhes operacionais em `docs/runbooks/dmc-server-desenvolvimento.md`, licenciamento/portal em `docs/runbooks/portal-api-desenvolvimento.md`, instalação Windows em `docs/runbooks/instalacao-windows-lab.md`, agentes Linux em `docs/runbooks/instalacao-linux-lab.md` e servidor Linux em `docs/runbooks/instalacao-servidor-linux.md`.
- As decisões técnicas estruturais estão consolidadas em `docs/technical/especificacao-tecnica.md`. Permanecem validações jurídicas, comerciais, contratuais e de escopo de release, além de benchmarks/testes obrigatórios.

## 8. Regras de trabalho para futuras alterações

- Preserve os documentos em português, salvo solicitação explícita em contrário.
- Mantenha consistência terminológica: **DMC** internamente e **Anducore DMC** como nome comercial.
- Evite prometer capacidades que sistemas operacionais, navegadores ou plataformas mobile não permitem.
- Antes de criar nova documentação, verifique se a informação pertence a um documento existente.
- Ao criar código futuramente, utilize identificadores internos baseados em `dmc` ou `device-management-center`, não na marca corporativa, salvo quando o nome comercial completo for visível ao usuário.
- Decisões importantes aprovadas pelo usuário devem ser incorporadas aos documentos antes de serem tratadas como definitivas.
- O usuário autorizou push para o repositório remoto sempre que houver commits prontos; não é necessário pedir autorização individual a cada push.
- Sempre que uma alteração exigir atualização do servidor ou do agente para passar a vigorar, gere novos instaladores Windows correspondentes, registre a versão no `CHANGELOG.md` e deixe os artefatos atuais disponíveis em `dist/`; não é necessário pedir uma solicitação adicional para isso.
- Atualize `docs/project/marcos-alcancados.md` sempre que um novo avanço ou marco do projeto for concluído; registre apenas o que deu certo.
- Atualize `CHANGELOG.md` sempre que uma nova versão for criada, inclusive versões menores, correções e mudanças operacionais relevantes.
- Atualize o conteúdo da página pública `#/evolucao` do portal comercial sempre que uma nova versão for criada, para que clientes possam acompanhar as novidades e melhorias de cada versão.
- Atualize `docs/decisions/problemas-e-solucoes.md` sempre que uma falha, problema, contorno ou solução relevante for identificado/aplicado, preservando o motivo da direção escolhida.
- Sempre que novos instaladores forem gerados, os artefatos de versões anteriores devem ser movidos de `dist/` para `dist/versoes-anteriores/`, mantendo o histórico sem acumular arquivos na pasta dos instaladores finais. Essa movimentação já é feita automaticamente por `tools/build-windows-installers.ps1` no início de cada build; ao manipular instaladores manualmente, siga a mesma regra.
