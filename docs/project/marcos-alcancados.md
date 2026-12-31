# Marcos alcançados — Anducore DMC

Este arquivo registra os marcos que já foram concluídos e validados no projeto. Ele deve conter apenas avanços efetivamente alcançados; falhas, problemas e contornos ficam em `docs/decisions/problemas-e-solucoes.md`.

## 2026-12-29 — Versão 0.8.11: revogação de identidade do agente na remoção, desinstalação sem resíduos e explorador com pastas na lista, com portal publicado

- Remover um dispositivo passa a revogar a identidade do agente na própria máquina: o servidor avisa o agente conectado (`device_removed`) e recusa o próximo connect do offline com `device_not_found`; o agente apaga `dmc-agent.json` (device_id + chaves), o estado da proteção de desinstalação e, no Windows, a chave de bootstrap — instalação fica inerte e retorno exige código novo, sem re-registro pendente. A desinstalação remota passa a limpar o estado preservado pela plataforma (`%ProgramData%\Anducore\DMC\Agent` + registro no Windows; `dpkg -P` + `/etc/dmc/*.json` no Linux).
- Instalação de agente sobre estado órfão corrigida: o CMD pré-configurado e a implantação remota (WinRM e SMB/RPC) limpam restos de instalações anteriores antes do `msiexec`, preservando identidade só quando o agente existente já aponta para o mesmo servidor — resolve o caso de campo do `server_url` residual que impedia o dispositivo de aparecer para aprovação.
- Área de trabalho remota oculta em hosts sem sessão gráfica: o probe Windows passa a verificar de fato a existência de sessão capturável pela mesma política da captura (`session_type: "none"` em headless real, antes reportava `windows` incondicionalmente) e o console sonda periodicamente, ocultando o recurso e reabrindo-o se uma sessão surgir — mesma experiência que o Linux já entregava.
- Explorador de arquivos com subpastas na listagem: pastas aparecem antes dos arquivos na lista do painel, navegam por clique/duplo clique/Enter, participam de renomear/excluir/transferência e aceitam soltar itens arrastados sobre si — a árvore lateral deixa de ser o único caminho de navegação.
- Notas de `/evolucao` migradas para dados bilíngues estruturados (`changelog-data.ts`, pt+en obrigatório por entrada, no modelo de `guides-data.ts`) — a entrada 0.8.11 é a primeira publicada nos dois idiomas. Decisão do mantenedor registrada: companion app desktop (Tauri, autenticação por fingerprint Ed25519 sobre TLS 1.3) antecipado para o item final da release 0.9.x.
- Validação: suítes Go verdes, 59/59 testes do admin-web, `tsc`/`vite` limpos nos dois frontends e as sete assinaturas Ed25519 dos manifestos (4× agente + 3× servidor) verificadas com a chave pública de release. Instaladores Windows, sabor legado e DEBs amd64/arm64 0.8.11 gerados pelo pipeline único.
- **Portal de produção atualizado** na VPS Contabo (0.8.10 → 0.8.11): backup pgdump pré-deploy, catálogo ativado por `mv -T` atômico após verificação SHA-256 dos 7 arquivos (duas passadas), artefatos 0.8.10 removidos após confirmação individual arquivo×backup (7/7), fonte sincronizada do commit `bee3dfb`, quatro imagens construídas nativamente e containers saudáveis. Health reporta `version=0.8.11`, `/evolucao` exibe a entrada e o monitoramento fechou 15/15 verificações `ok` na primeira rodada pós-recriação.

## 2026-12-28 — Versão 0.8.10: troca de monitor em sessão viva, topologia publicada pela sessão e compositor DXGI validado sob hot-plug real

- A seleção de monitor da visualização remota deixou de exigir reiniciar o stream: em agentes 0.8.10 com codec h264/WebRTC o seletor do console permanece habilitado durante a sessão e a troca viaja por `DesktopStreamUpdate.monitor_selection` (proto novo) até o helper, que recria o backend de captura em voo — validado no helper com transições `all → \\.\DISPLAYn → primary → all` sem fallback GDI.
- O agente passa a publicar a topologia viva de monitores no estado `started` (`DesktopMonitorInfo`, `EnumerateDisplays` no Windows, conectores DRM no Linux); o servidor a repassa aos viewers e ao snapshot REST, e o console faz merge com o inventário — fecha o caso de campo do dropdown sem monitores individuais por inventário pré-0.7.8.
- O console passa a pedir resolução de entrega proporcional à topologia (espaço virtual no modo "todos", resolução nativa por monitor, teto 4096/eixo) e bitrate escalado pela área — elimina o canvas 4480×1440 comprimido a ~1920×618 do default do servidor.
- Hot-plug real no Windows validado: 6 transições `SetDisplayConfig` + `pnputil` no monitor com zero fallback GDI no compositor — morte de worker por `INVALID_CALL` passou a ser arbitrada pela reenumeração de topologia (janela de assentamento + rebuild sobre assinatura estável com cota), e o canvas só é entregue depois que todos os workers produzem.
- Correções derivadas do ensaio: `rebuild_backend` solta o backend anterior antes de criar o novo (duas `DuplicateOutput` na mesma saída falhavam a reconstrução) e a resolução Linux aceita nomes divergentes DRM×RandR do vmwgfx por comparação normalizada.

## 2026-12-28 — 0.8.6: papel local `manager` — administração completa sem gestão de usuários

- Novo papel de usuário local `manager`: tem todos os poderes administrativos de `admin` sobre dispositivos e a instalação — aprovação/remoção, grupos, políticas de consentimento e de arquivos, concessões e exceções RBAC, licenciamento, backup, auditoria, implantação remota, atualizações e configurações — mas não cria/edita usuários locais nem redefine senha ou MFA de outras contas; as quatro mutações de administração de usuários seguem exclusivas de `admin`.
- A listagem de usuários continua disponível ao manager em somente leitura, necessária para configurar exceções de acesso por usuário; na matriz RBAC ele compartilha o acesso irrestrito de `admin` e não pode ser alvo de concessões ou exceções.
- Backend: `requireRole` variádico, rotas administrativas promovidas a `admin`+`manager` e helper `hasFullAccessRole` nos bypasses de concessão; a migração `000031` reconstrói `users` pelo padrão `users_new → DROP → RENAME` com `defer_foreign_keys`, após expor a reescrita silenciosa de FKs pelo `RENAME` da tabela referenciada (lição registrada em `docs/decisions/problemas-e-solucoes.md`).
- Console: navegação, atalhos e páginas administrativas aceitam o manager; somente **Usuários locais** permanece exclusivo de `admin`; o seletor de papel inclui `manager` com descrição do perfil.
- Validação: suíte `go test ./apps/dmc-server/...` verde com `TestManagerRoleAdministration` cobrindo listagem permitida, 403 nas mutações de usuários e acesso administrativo; `tsc`/`vite build` do admin-web limpos.

## 2026-12-27 — Portal: navegador confiável (skip de MFA por 30 dias) e callout de chamados

- **Dispositivo confiável no login** (`trusted_browsers`, migração `000011`): o cliente pode marcar "não pedir código MFA neste dispositivo por 30 dias" — cookie `portal_trusted_browser` HttpOnly persistido apenas como hash, com aviso explícito de que a opção é para dispositivo pessoal e de acesso exclusivo. A confiança só é criada quando o TOTP é efetivamente validado no login (nunca a partir de outro cookie de confiança) e é revogada no reset de senha, no encerramento da conta e pelo botão "Dispositivos confiáveis" em `#/conta/dados` (`POST /accounts/me/trusted-browsers/revoke`, que também limpa o cookie). Auditoria distingue `mfa_method` `totp`/`trusted_browser` e registra `auth.trusted_browser_created`/`auth.trusted_browsers_revoked`. Mesmo modelo já validado no dmc-server.
- **Callouts em `#/suporte` e no formulário de solicitação**: informam que clientes com conta abrem e acompanham chamados na área do cliente, com link direto para `#/conta/suporte` — visitante anônimo passa pelo login e retorna à página de chamados pelo mecanismo `returnTo` já existente.
- **Validação**: novos testes de navegador confiável verdes (skip de 30 dias, vínculo à conta, revogação manual e no reset de senha, não-encadeamento de confiança) e suíte completa `go test ./...` do portal-api verde; `tsc`/`vite build` do portal-web limpos.

## 2026-12-27 — Portal: sistema de chamados de suporte (tickets)

- **Tickets persistidos ponta a ponta**: todo envio do formulário `#/suporte` (`POST /support/requests`) passa a criar um chamado com número público sequencial — autenticados acompanham a conversa em `#/conta/suporte` e anônimos seguem atendidos por e-mail, com o ticket entrando igualmente na fila interna.
- **Workflow completo**: `open`/`in_progress`/`waiting_customer`/`waiting_support`/`resolved`/`closed`, com reabertura automática por resposta do cliente, encerramento pelo próprio cliente e auto-fechamento no job de manutenção (resolved sem retorno em 7 dias, waiting_customer sem resposta em 14 dias → `abandoned`).
- **Prioridade 1–5 na régua Anducore** (1 = falha crítica sem contorno … 5 = melhoria/sugestão) definida na triagem; padrão de abertura bug=3, feature/beta-license=5.
- **Notas internas e imagens**: mensagens `internal_only` ficam restritas ao painel interno — nunca saem na API do cliente nem por e-mail — e o composer aceita colar captura de tela/anexar imagem (PNG/JPEG/WebP/GIF, ≤3 MB, ≤4 por mensagem) armazenada como blob no Postgres, coberta pelo backup `pg_dump`.
- **Painel interno `#/admin` → Suporte**: estatísticas da operação, fila com filtros de status/prioridade/busca, conversa completa, resposta ao cliente com e-mail de aviso, nota interna e triagem de status/prioridade/responsável — escrita exige papel `operator`; `viewer` consulta.
- **LGPD**: tickets de contas excluídas são anonimizados no purge após o período de retenção de 1 ano, preservando a base de conhecimento sem dados pessoais.
- **Validação**: suíte `go test ./...` do portal-api verde (isolation de notas internas, workflow, auto-close e upload servidos somente ao titular), `tsc`/`vite build` do portal-web limpos. Resposta por e-mail (inbound), anexos genéricos e automação por similaridade permanecem fora de escopo.

## 2026-12-25 — 0.8.5: controle remoto Linux X11, seleção de monitores Linux e compositor DXGI multi-output

- O desktop remoto Linux deixou de ser somente visualização: agentes 0.8.5+ injetam mouse e teclado na sessão X11 via extensão XTEST, sob a mesma governança do Windows — controle desligado por padrão, `desktop_control`, auditoria por transição e geometria fail-closed publicada pela própria captura. O mapa de botões do servidor X compensa inversão de mão esquerda e scan codes PS/2 set 1 são traduzidos para keycodes evdev incluindo a tabela E0.
- A seleção de monitores chegou a Linux: `primary`/`all`/nome de saída RandR resolvido por CRTC a cada frame, recorte aparado pela raiz e falha explícita para saída inexistente. O inventário reporta o nome do conector como `DeviceName`; servidor e console habilitam seleção e controle somente para Linux 0.8.5+.
- O modo "todos os monitores" do Windows ganhou compositor DXGI próprio (`dxgi_multi.rs`): uma duplicação por saída — inclusive em adaptadores distintos —, workers bloqueantes sem CPU ociosa, fusão de linhas sujas proporcional à área alterada, reenumeração periódica de topologia e fallback GDI automático em rotação ou falha irrecuperável.
- Robustez X11: as dimensões reais do drawable passam a ser lidas por `GetGeometry` em vez de `ScreenInfo`, eliminando `BadMatch` em raízes compostas como a do XWayland do WSLg.
- Validação de laboratório em WSL Ubuntu: suíte `desktopcapture` verde no binário cross-compilado e servidor X real (`Xvfb`) exercitando captura estática, streaming nas três seleções de monitor, injeção de movimento (ponteiro verificado fisicamente em 160,180) e injeção de tecla; a raiz XWayland do WSLg mostrou-se não capturável — limitação do ambiente, registrada.
- Validação em dual-monitor físico real (2560×1440 + 1920×1080 com deslocamento vertical, área virtual 4480×1440): o compositor fundiu as duas saídas com o conteúdo e o recorte corretos verificados pixel a pixel no canvas gravado, a seleção por `\\.\DISPLAYn` produziu a saída nativa do monitor pedido e a injeção de mouse_move pousou nas coordenadas absolutas esperadas do espaço virtual. A prova expôs e corrigiu duas falhas reais: `D3D11CreateDevice` com adaptador explícito exige `D3D_DRIVER_TYPE_UNKNOWN`, e o canvas precisava se defender de quadro entregue sem `reclaim`. O ensaio de hot-plug via `SetDisplayConfig`/`pnputil` (internal → clone → external → extend → disable/enable do device de monitor) validou a sobrevivência do compositor a todas as transições sem fallback — após corrigir mais duas falhas de arbitragem: saída desanexada derruba `AcquireNextFrame` com `INVALID_CALL` (não `ACCESS_LOST`), e a transição clone estabiliza sem mudar a enumeração, exigindo janela de assentamento e reconstrução de workers sobre assinatura estável com cota de falhas genuínas.
- Validação em estação Linux real (VM Ubuntu 24.04 dedicada, GNOME/Xorg sobre vmwgfx, agente DEB 0.8.5 instalado e aprovado): capacidades reportam `x11/native-x11`, captura estática devolve o desktop real (1280×800 JPEG), streaming jpeg-tiles produz frames com tiles reais, `set_control` passa pelo gate de versão+permissão, mouse_move injetado posiciona o ponteiro nas coordenadas absolutas esperadas (verificado por xdotool), teclas e rolagem chegam ao servidor X com keycodes corretos (verificado por `xinput test-xi2` — mapeamento set1→evdev+8 exato), seleção por nome de saída funciona e nome inexistente falha explicitamente, e sessão bloqueada recusa o stream com erro claro. O ensaio expôs e corrigiu divergência de nomes entre conector DRM e saída RandR no vmwgfx (`Virtual-1` vs `Virtual1`) com comparação normalizada. Resta com o operador o ensaio multi-monitor na VM (exige esticar a janela do VMware pelos monitores do host) e hot-plug.
- Streaming Wayland/PipeWire não foi entregue nesta etapa: exige sessão Wayland real com `xdg-desktop-portal` + PipeWire, ausentes no laboratório; o item permanece na fila.

## 2026-12-25 — 0.8.4: política de consentimento em três níveis e acesso remoto sem indicação local

- A política de consentimento local ganhou o nível de grupo (`000030_device_group_consent_policies.sql`, endpoints `GET/PUT/DELETE /device-groups/{id}/consent-policy` auditados e restritos a administradores), completando a cadeia **dispositivo > grupo > global**: a exceção do grupo vale para membros sem exceção própria, o tempo limite nulo herda do nível seguinte e, entre vários grupos com política, vale o modo mais protetivo do usuário local com o menor tempo limite definido em empate. A resposta do dispositivo passa a expor a fonte efetiva (`device`/`group`/`global`) e o grupo vencedor.
- **Indicação local virou padrão de fábrica**: `notify` substitui `disabled` como modo global inicial e como normalização de valores inválidos — operações remotas só ficam silenciosas por escolha explícita do administrador. Instalações com `disabled` gravado não são alteradas.
- **Modo `disabled` ficou verdadeiramente silencioso também na visualização de área de trabalho**: agentes 0.8.4+ suprimem a faixa persistente de sessão quando a política efetiva é `disabled`; agentes anteriores, que a exibiriam sempre, são recusados com `409 silent_desktop_unsupported` — falha fechada nos dois sentidos. A permissão `unattended` segue exigida por operador.
- Console: novo bloco "Consentimento local" nos cartões de grupo e o painel do dispositivo passou a mostrar a fonte da política efetiva.
- Validação: suítes Go do servidor e dos agentes verdes (novos testes de CRUD, precedência e desempate multi-grupo), `tsc` + `vite build` do admin-web limpos; o teste WebRTC `TestDesktopStreamH264RTCSignalingAndRelay` permanece flake temporal conhecido — passa isolado.
- Instaladores Windows/DEB Linux 0.8.4, manifestos assinados e pacote de artefatos foram gerados/validados; o portal comercial de produção e o catálogo operacional foram publicados em 0.8.4 no mesmo dia, com a stack inteira recriada nas imagens `anducore/*:0.8.4` (incluindo as correções do monitor da 0.8.3, que ainda não estavam implantadas), catálogo ativado atomicamente com verificação SHA-256 e monitoramento final 15/15.

## 2026-12-23 — Portal: Etapa 2 de operação comercial completa

- **Mudança de assinatura com regra comercial do mantenedor**: upgrades e aumentos de quantidade cobrados imediatamente no Paddle com `prorated_immediately`; downgrades e reduções agendados localmente (`pending_*`) e aplicados por um novo job de manutenção ~2h antes do fim do período pago com `do_not_bill` — necessário porque o Paddle não agenda mudanças de itens. Janela de 30 minutos antes da próxima cobrança protegida.
- **Histórico de pagamentos e faturas sem espelho local**: `GET /billing/payments` consulta transações concluídas ao vivo no Paddle e `GET /billing/payments/{txn}/invoice` devolve a URL PDF da fatura fiscal emitida pelo provedor — coerente com a política de não armazenar dados fiscais no portal.
- **Inadimplência notificada em cadência**: `past_due_since` orienta lembretes bilíngues na falha inicial, +3 dias e +7 dias com aviso final, enviados pelo job periódico e auditados.
- **Ciclo de vida da conta**: exportação de dados em ZIP de JSONs e encerramento com confirmação por e-mail + TOTP — renovações canceladas no provedor, sessões revogadas, conta anonimizada imediatamente e registros fiscais/operacionais retidos por 1 ano até o purge.
- **Painel interno comercial**: métricas agregadas com MRR estimado, triagem heurística de abuso, notas de suporte por conta e fila de webhooks com reprocessamento idempotente sob step-up TOTP.
- **Interface completa**: formulário de alteração com prévia de cobrança, badge de mudança agendada, painel de pagamentos, página `#/conta/dados` (bilíngue) e quatro painéis comerciais no `#/admin`. Revisão do dashboard Paddle sandbox confirmada: produtos, 10 price IDs, webhook com 13 eventos, chave de API com escopos suficientes e token client-side íntegros.
- **Validação**: 10 testes novos cobrindo proration, agendamento/aplicação de downgrade, cadência de dunning, exportação, anonimização, purge por retenção, métricas, sinais, notas e reprocessamento; suite `go test ./...` verde, `tsc` + `vite build` limpos.

## 2026-12-22 — 0.7.8: seleção segura de monitores no desktop remoto Windows

- O desktop remoto Windows passou a suportar seleção explícita do monitor primário, de um monitor individual ou de todos os monitores antes do início da sessão, com indicação da região ativa no console e bloqueio de troca durante a sessão para impedir mistura de espaços de coordenadas.
- A decisão arquitetural foi registrada no ADR 0006: monitores são identificados pela topologia operacional corrente, com posição no desktop virtual — inclusive coordenadas negativas —, resolução, DPI, escala e flag de primário; os identificadores não são tratados como identidade física permanente.
- Inventário, servidor, protocolo, agente, captura jpeg-tiles, helper H.264/Rust, poller de cursor e console passaram a compartilhar a mesma geometria. O helper DXGI captura saídas individuais pelo monitor correto, identifica o primário pela origem `(0,0)`, recai para GDI em saídas rotacionadas e usa GDI da área virtual completa no modo de todos os monitores.
- Mouse e cursor ganharam tradução fail-closed entre coordenadas normalizadas do vídeo, pixels da região capturada e desktop virtual absoluto com `MOUSEEVENTF_VIRTUALDESK`; eventos fora da região válida, sem geometria confiável ou com topologia incompatível são descartados em vez de aproximados. O canal de cursor passou a ler posição física em thread DPI-aware por monitor, evitando divergência em estações com escala acima de 100%. A revisão final também corrigiu a atualização incremental DXGI para recopiar origem e destino de move rects — metadados que não aparecem nos dirty rects — eliminando uma possibilidade de pixels obsoletos na imagem acumulada.
- O servidor valida sintaxe, plataforma e versão mínima 0.7.8 antes de iniciar a sessão; o agente revalida a seleção contra a topologia viva e falha explicitamente se ela desaparecer. Início/fim de sessão e snapshots auditam a seleção efetiva, e agentes antigos permanecem no comportamento legado sem falsa indicação de suporte.
- Validação concluída com suítes Go/Rust/TypeScript verdes, testes de monitor com origem negativa e área virtual completa, enumeração real na estação com dois monitores e escalas distintas, smoke H.264 do modo de todos os monitores, falha explícita de monitor inválido e builds do console/portal.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.7.8 foram gerados com versões binárias e `ProductVersion` conferidas. Os seis manifestos Ed25519 foram verificados criptograficamente, o catálogo local do portal foi exportado e validado com seis artefatos íntegros, e o pacote de publicação `portal-artifacts-0.7.8.tar.gz` foi produzido com SHA-256 registrado no changelog. A publicação operacional no portal de produção foi concluída no mesmo dia (registro 6.11.48 do runbook do portal): catálogo validado antes do swap atômico, health externo 0.7.8, entrada pública confirmada no bundle, monitoramento 15/15, backups pré/pós e limpeza segura dos artefatos 0.7.7 comprovados no backup.

## 2026-12-22 — 0.7.7: usuários locais independentes, ações rápidas de dispositivo e visão geral personalizável

- **Administração reorganizada no console**: usuários locais saem das Configurações e ganham item próprio no menu lateral; a lista de dispositivos ganha menu de ações rápidas por máquina (remover, renomear, adicionar/mover para grupos com suporte a multi-grupos, capturar tela com download direto do JPEG) — com três endpoints novos de servidor (renomear, membership individual) auditados e idempotentes; a área de acesso rápido da visão geral passa a ser personalizável por usuário (0 a 4 atalhos de um catálogo de 10 áreas, preferência validada no servidor com distinção entre vazio explícito e padrão); os avisos do desktop remoto viraram overlays flutuantes que não ocupam espaço de layout — a notificação de modo de compatibilidade se auto-dispensa em 10 segundos com barra de progresso.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.47 do runbook do portal): cerimônia em estágios com verificação Ed25519 6/6, swap atômico, health 0.7.7, monitor 15/15 e limpeza segura dos artefatos 0.7.6 — incluindo a captura de uma divergência de scripts que produziria backup vazio, refeito íntegro antes do encerramento.

## 2026-12-22 — 0.7.6: página do dispositivo compacta e captura de tela como download direto

- **Desktop remoto ocupa todo o espaço vertical da página sem tela cheia**: a faixa inferior de captura estática (sondagens, seletores, histórico e visualização) foi eliminada da guia de desktop remoto — a captura virou um botão na barra de controles do streaming que baixa o JPEG diretamente para o computador do navegador. Cabeçalho, botões de recursos, guias e controles compactados em altura. Ganho real da ordem de 300+ pixels verticais para o vídeo.
- **Release de console puro publicada em produção** (registro operacional 6.11.46 do runbook do portal): nenhuma alteração em servidor ou agentes; cerimônia executada integralmente por sessão de IA distinta da implementação, validando que a documentação operacional é suficiente para um operador novo — incluindo verificação criptográfica Ed25519 6/6, swap atômico, health `0.7.6`, monitor 15/15 e limpeza segura dos artefatos 0.7.5 com confirmação individual no backup.

## 2026-12-22 — 0.7.5: a causa raiz definitiva da tela preta — corrida entre injeção e captura

- **O fim da saga da tela preta, validado empiricamente antes do empacotamento**: a reprodução ponta a ponta em loopback isolou a variável decisiva — cancelar o Ctrl+Alt+Del clicando pelo console travava preto permanente; com Esc físico, recuperava. A causa: captura e injeção compartilham o thread único e a injeção podia executar a reanexação de desktop descartando o evento de troca — a captura nunca realocava os objetos GDI, que liam o Winlogon abandonado para sempre, sem erro algum em camada alguma. A correção (comparação do nome do desktop de alocação com o atual a cada frame) foi validada em dois ciclos completos do cenário exato da falha antes do build de release.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.45 do runbook do portal) e **validação de campo confirmada no mesmo dia**: servidor e agente NEON em 0.7.5, Ctrl+Alt+Del cancelado pelo clique no console com retorno do vídeo em segundos — o cenário que produzia preto permanente em todas as versões anteriores.

## 2026-12-22 — 0.7.4: reparo definitivo da tela preta na saída do desktop seguro

- **A causa raiz final, no visualizador**: a reprodução instrumentada como SYSTEM com transição real de bloqueio/desbloqueio inocentou a captura completamente (anexação, retorno e pixels perfeitos) — o assassino era o descarte client-side de frames na tempestade de decodificação da transição, invisível ao servidor e sem reparo algum. O visualizador agora informa o descarte e o keyframe de reparo chega em segundos pelo caminho protocolar já existente.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.44 do runbook do portal).

## 2026-12-21 — 0.7.3: retorno rápido do vídeo após desktop seguro

- **Fim da tela preta longa após UAC e Ctrl+Alt+Del**: três defeitos encadeados no pipeline de vídeo — descarte no relé dessincronizava o pipeline por diferença sem reparo até o keyframe periódico (37-75 segundos sob fps degradado); o campo `ForceKeyframe` atravessava toda a corrente servidor→agente→helper sem nunca ser consumido no último elo; e a tolerância de falhas de captura de ~5s matava a sessão nas janelas de transição de desktop seguro que a própria feature tornou rotineiras. Correções: servidor pede keyframe ao agente no momento exato do descarte (limitado a 1/3s por sessão), helper honra o pedido invalidando o diff, tolerância de captura elevada para ~30s.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.43 do runbook do portal).

## 2026-12-21 — 0.7.2: controle efetivo do desktop seguro — UAC clicável e Ctrl+Alt+Del real

- **Injeção de input no desktop seguro validada empiricamente de ponta a ponta**: a peça que faltava era `DESKTOP_JOURNALPLAYBACK` na máscara de acesso do `OpenInputDesktop` — direito que o `SendInput` exige internamente, presente na máscara completa do agente DW Service. A prova definitiva em laboratório: helper SYSTEM na sessão injetou Alt+Y num prompt de UAC real com o thread anexado ao desktop Winlogon, e a autorização foi confirmada meio segundo depois da injeção sem nenhum toque humano — o operador remoto agora clica "Sim" em elevações, completando a promessa da 0.7.0.
- **Ctrl+Alt+Del pelo único caminho vivo do Windows moderno**: substituído o mecanismo legado da SAS window (inexistente no Windows atual) pela API documentada `SendSAS` — e o achado arquitetural decisivo, validado por probe como serviço genuíno: a API só é honrada de processo iniciado pelo SCM, razão pela qual o evento é interceptado no processo do agente (serviço de verdade) em vez do helper da sessão. A tela de segurança do Windows abriu sozinha na validação, confirmada visualmente.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.42 do runbook do portal).

## 2026-12-21 — 0.7.1: controle remoto efetivamente funcional em campo

- **Caça ao bug de thread do win32k com método científico completo**: validação empírica isolada do privilégio (harness SYSTEM comprova injeção funcional) → instrumentação temporária revela `ERROR_ACCESS_DENIED` em 100% das chamadas mesmo como usuário → bisect por construções sucessivas do binário real isola a variável única em ciclos de minutos: `SetThreadDesktop` redundante corrompe permanentemente a capacidade de injeção do thread. Correção comparando com o desktop real do thread — anexação somente em trocas genuínas — validada com o cursor respondendo a eventos em direções opostas e parando no alvo exato.
- **Removida a cota vitalícia de 64KB do canal de controle** que encerraria sessões em segundos de uso real do mouse — falha latente desde a 0.6.0, explicação retroativa do controle que "funcionou por um tempo" na 0.6.5.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.41 do runbook do portal).

## 2026-12-21 — 0.7.0: controle remoto com privilégio pleno e proteção contra desinstalação

- **Controle remoto alcança UAC, aplicativos elevados e tela de logon** (ADR 0005): as duas barreiras estruturais do Windows — UIPI e secure desktop — foram superadas pela técnica padrão da indústria documentada no código aberto do agente DW Service: helpers de streaming spawnados como SYSTEM dentro da sessão interativa (token duplicado + retarget de sessão, com fallback para o usuário), com captura e injeção acompanhando o desktop de input a cada ciclo. O operador autorizado responde prompts de elevação, controla o Gerenciador de Tarefas e aplicativos administrativos, opera máquinas sem ninguém logado e faz logon remotamente — paridade funcional com os RMMs de referência. Ctrl+Alt+Del passa a existir como comando explícito do console via SAS window.
- **Validação empírica do mecanismo mais arriscado antes do empacotamento**: harness executado como SYSTEM comprovou processo filho nascendo como SYSTEM na sessão 1 interativa, e a falha de `SetTokenInformation` em contexto de usuário confirmou o requisito de privilégio — mesma disciplina de validação que pegou o bug do SendInput na 0.6.5, agora aplicada ao spawn.
- **Estabilidade do modo de compatibilidade jpeg-tiles em campo**: keepalive ping/pong no canal do visualizador (proxies TLS-inspecionadores derrubavam a conexão por inatividade aparente), fim da espiral de morte da adaptação (tela parada produzindo poucos frames por natureza não é mais interpretada como congestão — degradação somente por descartes reais no relé, com recuperação progressiva), correção da corrida de atribuição de encerramento (reason vazia no log) e encode jpeg paralelo por tiles explorando os núcleos disponíveis com ordem determinística.
- **Proteção contra desinstalação do agente por senha em três níveis** (global do servidor, por grupo, individual por dispositivo): verificadores bcrypt propagados pelo canal autenticado com persistência offline e revisões monotônicas, guarda nos fluxos padrão de desinstalação do Windows e Linux com rollback, prompts nativos de credencial, e desinstalação remota autorizada pelo servidor dispensando senha local — tudo auditado.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.40 do runbook do portal).

## 2026-12-21 — 0.6.5: controle remoto completo no modo de compatibilidade de vídeo

- **Mouse e teclado implementados de ponta a ponta no modo jpeg-tiles** — a lacuna era estrutural nas três camadas: canvas inerte no console (sem handlers, sem foco, mapeamento de coordenadas acoplado ao `<video>` inexistente nesse modo), canal jpeg do servidor sem os casos `set_control`/`input`, e helper jpeg do agente ignorando input por desenho. Implementação espelhando a governança do caminho WebRTC: mesma permissão `desktop_control`, mesma auditoria, mesmos formatos de evento — com injeção SendInput nativa nova em Go portando a semântica do helper Rust (desktop virtual, compensação de botões trocados, scan codes, move+clique atômico).
- **Cursor remoto no modo compatibilidade**: relay generalizado para a fila tipada do visualizador jpeg e overlay do console desacoplado do elemento de vídeo — o operador não controla mais às cegas.
- **Validação empírica do layout SendInput que pegou um bug real antes da publicação**: teste executável na estação comprovou coordenadas normalizadas com erro de 1 pixel e aceitação de teclas — e expôs a ordem invertida dos argumentos da syscall (`SendInput(cInputs, pInputs, cbSize)`), que faria o controle chegar natimorto ao campo. Gates de versão 0.6.5 no servidor e no console evitam a ilusão de controle contra agentes antigos.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.39 do runbook do portal).

## 2026-12-21 — 0.6.4: modo de compatibilidade da visualização remota funcional de ponta a ponta

- **Correção da corrida agente-side na substituição de sessões**: o start da sessão nova chegava antes do teardown da anterior concluir no dispositivo e era recusado — a sessão de compatibilidade morria no nascimento. O agente passa a aguardar o encerramento em curso em vez de recusar, completando a cadeia de quatro correções da visualização em campo (firewall → sessões zumbis → corrida de socket no console → corrida de teardown no agente).
- **Cobertura de regressão com spawn injetável**: teste novo exercita o caminho de espera com teardown deliberadamente atrasado e falha no código anterior — a corrida passa a ter proteção permanente na suíte.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.38 do runbook do portal).

## 2026-12-21 — 0.6.3: visualização remota pela internet finalmente funcional em campo

- **Correção da corrida que encerrava a visualização em segundos em acessos pela internet**: eventos tardios de close/erro do WebSocket substituído no fallback ICE→jpeg-tiles não derrubam mais a sessão nova — guarda de identidade em todos os manipuladores dos dois sockets do painel. Terceiro e último elo da cadeia de defeitos da visualização em campo (firewall → sessões zumbis → corrida de fallback), todos mascarados em localhost e expostos apenas pela latência/topologia real da internet.
- **Observabilidade do ciclo de vida de sessões de visualização**: o servidor passa a registrar criação (codec/parâmetros) e encerramento (motivo, contagem de quadros) de cada sessão — diagnóstico de campo deixa de depender de inferência.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.37 do runbook do portal).

## 2026-12-21 — 0.6.2: sessões de visualização sem observador deixam de bloquear o dispositivo

- **Correção do defeito de ciclo de vida que travava a visualização remota em campo**: sessões cujo visualizador nunca conectou ou cuja conexão caiu suja viravam zumbis imortais — agente capturando para ninguém e todo novo pedido recusado por conflito até o servidor reiniciar. O servidor agora colhe sessões órfãs em 45s e substitui imediatamente sessões abandonadas a pedido do operador, mantendo protegidas somente sessões com visualizador efetivamente conectado.
- **Correção da corrida do fallback ICE→jpeg-tiles** com retentativas espaçadas — a troca automática para o modo de compatibilidade passa a abrir vídeo de fato nas redes onde o WebRTC não conecta.
- **Cobertura de teste nova**: deslocamento de sessão órfã com stop explícito ao agente exercitado ponta a ponta na suíte Go; o teste de concorrência passou a verificar a semântica preservada (proteção com visualizador conectado).
- **Publicação em produção no mesmo dia** (registro operacional 6.11.36 do runbook do portal).

## 2026-12-21 — 0.6.1: visualização remota corrigida para cenários reais de campo

- **Correção de duas falhas que inviabilizavam o desktop remoto em produção**, identificadas por investigação de campo no mesmo dia da publicação da 0.6.0: o MSI do servidor Windows passa a abrir a porta UDP do WebRTC no firewall (o vídeo funcionava em localhost e falhava em qualquer acesso pela rede local), e o console passa a cair automaticamente para o pipeline universal jpeg-tiles/TCP quando o transporte WebRTC não conecta — o caso estrutural de acesso pela internet nesta etapa da arquitetura, que antes terminava em erro fatal sem imagem.
- **Investigação de campo com bisect por topologia**: descartadas em sequência as hipóteses de spawn como serviço SYSTEM (reproduzido funcionando no laboratório com agente instalado por MSI), upgrade remoto corrompendo binários (upgrade 0.5.0→0.6.0 validado íntegro), display dormindo/tela bloqueada (testado com monitor desligado e estação travada — frames fluindo), até o isolamento definitivo: NEON→NEON em localhost funcionando a 15fps comprovou o software íntegro, e o netstat com candidatos ICE privados expôs a impossibilidade estrutural do WebRTC sem STUN/TURN atravessar redes separadas pela internet.
- **Validação de release direcionada às correções**: upgrade de agente 0.6.0→0.6.1 por MSI com binário substituído, helper preservado, serviço Running, dispositivo reportando 0.6.1 online e stream iniciando; instalação do MSI de servidor validando criação da regra de firewall UDP 49999 e sua remoção limpa na desinstalação.
- **Publicação em produção no mesmo dia** (registro operacional 6.11.35 do runbook do portal): catálogo atualizado com validação de integridade em staging e ativação atômica, portal 0.6.1 com entrada pública explicando a correção em linguagem comercial.

## 2026-12-21 — 0.6.0: controle remoto de mouse/teclado publicado em produção

- **Controle remoto de mouse e teclado ponta a ponta (Windows, beta)**: navegador → WebSocket de sinalização → validação RBAC `desktop_control` no servidor → canal protobuf → helper nativo → `SendInput`, com sessões sempre iniciando somente visualização, habilitação consciente por sessão, auditoria das transições, compensação de `SM_SWAPBUTTON`, teclas por scan code e gates de versão no console e no servidor.
- **Validação mecânica do laboratório**: movimento de cursor pixel-perfect atravessando letterbox, reescala de monitor 2880×1920 em DPI 175% e saída reescalada; clique ativando janela real; texto digitado chegando a aplicativo físico.
- **Trilha de fluidez completa incluída na release**: captura DXGI, controlador adaptativo bidirecional, 15fps, pacing por tempo de captura, cursor real em canal separado, dirty-rects e reescala GPU — o estado da arte da visualização validado nos dias anteriores.
- **Release build corrigido e endurecido**: warnings de stderr de ferramentas nativas (vite/cargo) não mais matam o build de release; import não usado do helper removido.
- **Validação de upgrade obrigatória aprovada**: fresh install 0.5.0 silencioso sem enrollment exit 0 com serviço Running, upgrade 0.5.0→0.6.0 exit 0 com binário corretamente substituído (FileVersion 0.6.0) e helper preservado, desinstalação limpa.
- **Publicação em produção concluída no mesmo dia** (registro operacional 6.11.34 do runbook do portal): seis artefatos assinados publicados no catálogo com validação de integridade em staging e ativação atômica, portal comercial atualizado para 0.6.0 com imagens reconstruídas nativamente na VPS.

## 2026-12-20 — Reescala na GPU no helper de streaming

- Quando a tela capturada excede o teto de saída (telas 4K+), o quadro é
  reescalado no próprio dispositivo D3D11 por pixel shader com filtragem
  bilinear antes do readback: o readback trafega somente os pixels de saída
  (4x menos em 4K→1080p), a conversão NV12 opera 1:1 e a qualidade bilinear
  supera o nearest-neighbor anterior em CPU.
- Validado com monitor 4K (3840×2160) no laboratório: captura 4K com saída
  1080p sob movimento contínuo consumindo 16–17% de um núcleo — menos que os
  24% do ciclo anterior capturando uma tela 5,5x menor sem reescala — com
  capture+encode médios abaixo de 7ms por quadro e sessão real sustentando
  15fps a 1920×1080 no navegador.

## 2026-12-20 — Cursor em canal separado com imagem real e dirty-rects no helper DXGI

- Cursor de desktop remoto em canal independente a ~30Hz: posição, forma e
  visibilidade amostrados no agente emitindo somente transições reais, relé
  pelo WebSocket de sinalização e overlay no navegador por manipulação direta
  de DOM — a responsividade percebida independe da taxa de quadros do vídeo.
- A forma do cursor é a imagem real rasterizada no agente (robusta a DPI
  scaling e a cursores customizados de aplicações), enviada uma única vez por
  sessão e cacheada no visualizador por hash.
- Dirty-rects do DXGI Desktop Duplication aplicados à cópia de readback e à
  conversão NV12 sobre buffers persistentes: CPU do helper medida em sessão
  real caiu de ~72% para 24% de um núcleo sob movimento contínuo e para ~2%
  com a tela estática — consumo em repouso no mesmo regime da referência
  DWService.

## 2026-12-20 — Trilha de fluidez H.264 validada em laboratório

- Desktop remoto H.264 alcançou fluidez validada pelo usuário no laboratório: controlador adaptativo bidirecional com restauração automática (15fps sustentado a ~170–190 KiB/s em movimento contínuo 1080p), descarte GOP-aware na fila do agente, captura por DXGI Desktop Duplication com fallback GDI (CPU do helper em movimento caiu de ~155% para ~72% de um núcleo e tela estática passou a produzir near-zero), encoder corrigido para Constrained Baseline eliminando B-frames e pacing RTP derivado do instante real de captura — eliminado o artefato de avança-e-volta percebido na operação.

## 2026-12-20 — 0.5.0: desktop remoto por WebRTC/H.264 validado em campo e empacotamento MSI blindado

- Segunda fatia do desktop remoto entregue e validada em campo: **streaming H.264 por WebRTC na perna servidor↔navegador** (ADR `0004-webrtc-h264-metade-certa.md`). O agente produz bitstream H.264 pelo canal WSS autenticado já existente — sem nenhum requisito novo de rede para agentes em redes corporativas — e o servidor repacotiza em RTP para o navegador via pion/webrtc, com UDP, recuperação de jitter/perda e decode por hardware no browser.
- Helper nativo Windows em Rust sobre Media Foundation do próprio Windows (sem codec distribuído nem obrigação de royalties): captura GDI da sessão interativa, conversão BGRA→NV12 paralela, encode H.264 em 2-3ms/quadro, SPS/PPS in-band, keyframes sob demanda por PLI e bitrate adaptativo. Mesmo desenho de isolamento por credenciais de sessão do pipeline GDI. Toolchain de build zig/mingw documentada e versionada no repositório.
- **Resultados de campo decisivos**: no OMEN (hardware NVIDIA), desktop real fluindo no navegador com vídeo em movimento a 1920×1080, 5fps plenos e ~30 KiB/s sustentados — contra ~10+ Mbps do MJPEG medido no mesmo hardware na 0.4.x: **redução de ~30× de banda em cenário real de uso**. O teto de taxa é a captura GDI (~70ms/quadro); DXGI Desktop Duplication fica no roadmap para depois das funcionalidades principais do desktop remoto.
- **Empacotamento MSI blindado após investigação de causa raiz em campo**: instalações frescas sem enrollment e upgrades silenciosos revertiam com erro 1920/1603 porque o agente sem configuração encerrava ao iniciar como serviço — o agente passa a permanecer ativo aguardando configuração, e os binários ganharam recurso de versão Win32 (goversioninfo integrado ao build). Validação empírica: fresh install sem propriedades exit 0, upgrade 0.5.0→0.5.1 com substituição correta de binário, desinstalação limpa; o teste de upgrade real tornou-se obrigatório em todo release Windows. O MSI do agente passa a embutir `dmc-stream-h264.exe`, distribuído à frota pelo canal de atualização remota já existente.
- Console com player WebRTC em `<video>` nativo, fallback automático para jpeg-tiles, estatísticas por getStats e presets de qualidade por bitrate. Servidor com gateway WebRTC ICE-lite em porto UDP único configurável, keyframe gating, PLI→keyframe e adaptação codec-aware.
- Validação: teste de integração com cliente pion real (handshake ICE/DTLS completo, keyframe gating, relay RTP), suítes do servidor e agentes verdes, console 49/49, OpenAPI com parâmetros de codec.
- **Publicação em produção concluída no mesmo dia** (registro operacional 6.11.33 do runbook do portal): seis artefatos assinados publicados no catálogo com validação de integridade em staging e ativação atômica, portal comercial atualizado para 0.5.0 com 15/15 verificações do monitoramento ok. Validação machine-to-machine de ponta a ponta: o servidor DMC de laboratório detectou a 0.5.0 no portal de produção com sua credencial real e se autoatualizou pelo mecanismo assistido (download de pacote assinado, backup criptografado de contingência, instalação, restart — interface de volta em cerca de um minuto), e os agentes Windows da frota de laboratório (CUBE, LAPTOP-077) autoatualizaram para 0.5.0 online pelo canal remoto logo em seguida — o mesmo caminho de upgrade MSI cujas falhas motivaram a blindagem, agora exercitado com sucesso em uso real.

## 2026-12-20 — 0.4.1: streaming consolidado pelas correções da validação de campo

- Primeira iteração de campo do desktop remoto concluída: o ajuste ao vivo de taxa/qualidade passa a funcionar de verdade (o vigia de EOF que disputava o stdin dos helpers e corrombia as mensagens de controle foi removido) e nenhum processo helper permanece ativo após o encerramento da sessão — ambos validados em sessão real na VM Ubuntu de campo antes da remoção do modo degradado.
- Decisão de proteção da plataforma: streaming contínuo em Wayland por portal XDG removido após evidência de segfaults do xdg-desktop-portal-gnome sob captura contínua (bug upstream documentado); recusa clara em sessões Wayland e método `portal-xdg` fora da whitelist de streaming do servidor. Captura estática por portal permanece plenamente disponível.
- Endpoint de listagem de sessões de streaming implementado conforme o OpenAPI.
- Validação: suítes Go do servidor e dos agentes verdes com novos testes de recusa e listagem, vet cruzado Windows/Linux, console 49/49 e typechecks; seis artefatos com assinaturas Ed25519 verificadas criptograficamente.

## 2026-12-20 — 0.4.0: visualização remota contínua — fundação do desktop remoto

- Primeira fatia interativa do desktop remoto entregue: **visualização da área de trabalho em tempo real no navegador**, somente leitura, com streaming MJPEG por tiles de 64×64 sobre o canal autenticado agente–servidor (ADR `0003-desktop-remoto-mjpeg-antes-webrtc.md`) — escolha que reúsa cerca de 90% da infraestrutura na migração futura para WebRTC/H.264 e já entrega valor imediato.
- Pipeline completo de captura contínua por plataforma: helper GDI dedicado na sessão interativa no Windows, helper X11 nativo sem dependências em Linux. O modo degradado GNOME/Wayland por portal XDG chegou a funcionar em campo (~1,5 fps reais), mas foi removido na 0.4.1 porque o uso contínuo da API Screenshot derrubava o xdg-desktop-portal-gnome (bug upstream Ubuntu #2125128) — streaming Wayland fica para o PipeWire/portal RemoteDesktop. Núcleo compartilhado com diff de tiles, keyframes de sincronização, scaling proporcional e heartbeats de tela parada.
- Governança de streaming no servidor: uma sessão por dispositivo com limite global, frames somente em memória (nunca persistidos), descarte para visualizadores lentos sem bloquear o agente, watchdogs de início e de fluxo, encerramento automático quando o visualizador desconecta, consentimento/indicação local e RBAC `desktop` estendidos, auditoria de início/fim/anexos. Controle adaptativo de taxa/qualidade alimentado por estatísticas de decodificação do navegador, com ajustes manuais aplicados ao vivo sem reiniciar a sessão.
- Console com renderização canvas dos tiles, controles de fps/qualidade, indicadores de resolução/fps/banda/mecanismo, tela cheia e aviso explícito de somente leitura nesta etapa.
- Validação: suítes Go verdes incluindo pipeline ponta a ponta com agente simulado (relay binário no formato do visualizador, parada confirmada, recusas de versão/permissão/parâmetros), testes unitários do núcleo de tiles/JPEG, compilação cruzada Windows/Linux, console 49/49 com testes do painel e traduções; OpenAPI 0.4.0.

## 2026-12-19 — 0.2.31: console mais ágil no dia a dia e último usuário confiável em Linux

- Preferência por usuário **Abrir em nova guia** persistida no servidor (`open_devices_in_new_tab`): marcada, dispositivos abrem em nova guia (padrão anterior); desmarcada, na guia atual. Páginas abertas em nova guia deixam de exibir o botão de voltar, identificadas pelo parâmetro de navegação.
- Último usuário logado em Linux corrigido na causa raiz: o systemd 258 removeu a gravação de utmp/wtmp, esvaziando o `last` nas distribuições atuais; o agente passa a derivar o dado da sessão viva mais recente do systemd-logind, com o `last` como fallback histórico, e a falha do `last` deixou de rebaixar a coleta quando o logind responde.
- Explorador de arquivos embutido na página do dispositivo deixou de misturar transferências, cópias e exclusões de outros dispositivos; unidade Windows passou a ser escolhida em lista das letras disponíveis do inventário de discos, sem digitação.
- Responsividade do console: lista de dispositivos em modo estreito reduzida a nome, status, último contato e último usuário; botões de recursos e guias da página do dispositivo passam a ícones abaixo de 1280px, eliminando rolagem horizontal.
- Validação: suítes Go verdes com novo teste da derivação pelo logind, compilação cruzada Linux/Windows do agente, typecheck/testes (46/46)/build do console; seis artefatos com assinaturas Ed25519 verificadas criptograficamente e catálogo íntegro em presença/tamanho/SHA-256.
- Portal comercial de produção publicado em 0.2.31 na VPS Contabo em 2026-12-19: health `0.2.31`, entrada pública de evolução visível no bundle, chave pública de licenciamento inalterada, catálogo ativado por rename atômico após validação íntegra, backups pré/pós e monitor saudável (seção 6.11.30 do runbook do portal). Atualização assistida do laboratório ficou como exercício operacional posterior pelo console.

## 2026-12-19 — 0.2.30: captura Wayland pelo portal XDG validada em campo

- Captura de área de trabalho em sessões Wayland implementada pelo portal XDG (`org.freedesktop.portal.Screenshot`) com cliente D-Bus nativo em Go no próprio agente, sem nenhuma dependência de pacotes: helper executado na sessão do usuário semeia a permissão no permission store, captura não interativa com sinal de resposta e tempo limite, leitura do PNG e limpeza do resíduo. Método `portal-xdg` como primeiro candidato automático em Wayland e sondagem real de presença do portal nas capacidades.
- Correção do painel de consentimento por dispositivo no console, que tinha o pedido rejeitado por dupla serialização de JSON no componente.
- **Validação de campo completa em VM Ubuntu 26.04 GNOME/Wayland**: duas capturas consecutivas concluídas com mecanismo `linux_portal_xdg` em modo automático, entregando ao console a imagem real e atual do desktop sem interação na máquina e sem pacotes instalados; nesta mesma sessão de campo, o diálogo nativo de consentimento X11 da 0.2.28 foi confirmado renderizando corretamente com texto, botões e contagem regressiva, com os caminhos de aprovação e negação exercitados pelo usuário local.
- Portal comercial de produção publicado em 0.2.30 na VPS Contabo em 2026-12-19: health `0.2.30`, catálogo ativado por rename atômico após validação íntegra, backups pré/pós, monitoramento final 15/15 (seção 6.11.29 do runbook do portal). O servidor DMC de laboratório e o agente Linux da VM de campo foram ambos atualizados para 0.2.30 **pelos mecanismos assistidos do próprio produto** — verificação machine-to-machine real contra o portal de produção, download/verificação/instalação do servidor Windows e atualização remota assinada do agente Linux — e a captura final de validação foi concluída com método explícito `portal-xdg` e imagem real do desktop entregue ao console.
- Investigação documentada: o GNOME atual restringe a interface privada de captura do shell aos backends de portal — nem o gnome-screenshot funciona mais — tornando o portal XDG o único caminho legítimo em Wayland; o incidente do sufixo textual de versão em build de teste, que bloqueia todos os portões de capacidade do servidor, está registrado com as lições de laboratório em `docs/decisions/problemas-e-solucoes.md`.

## 2026-12-19 — 0.2.29: presença online/offline reconciliada após reinícios do servidor

- O servidor passou a corrigir automaticamente presença residual na inicialização: qualquer dispositivo persistido como `online` sem sessão real é marcado `offline` antes de o serviço aceitar conexões, eliminando o estado incorreto deixado por quedas de energia, encerramento abrupto ou reinício do processo. Agentes ativos voltam a aparecer online no primeiro heartbeat após reconectar.
- O shutdown controlado passou a fechar explicitamente as sessões websocket dos agentes e aguardar sua finalização por até cinco segundos, permitindo persistir a transição offline e executar limpezas de terminais/operações dependentes; a importação de backup aplica a mesma reconciliação porque o banco restaurado pode conter presença obsoleta.
- Validação: suítes Go completas verdes com testes de regressão de reconciliação seletiva e encerramento real de sessão websocket, typecheck de ambos os frontends, 46/46 testes do console administrativo e build do portal comercial.
- Artefatos 0.2.29 gerados e validados: `ProductVersion=0.2.29` nos MSIs, agentes embutidos bit a bit idênticos aos artefatos independentes, console web embutido, hashes/tamanhos dos seis itens do catálogo e seis assinaturas Ed25519 verificadas criptograficamente. SHA-256 do pacote do portal: `8b1bfea10ae993817f886d5fda9ff8393dfcc40daebc6b159138e122e5766b0e`.
- Portal comercial de produção publicado em 0.2.29 na VPS Contabo em 2026-12-19 — primeira publicação pós-cutover — com health `0.2.29`, entrada pública de evolução visível, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64 com credencial temporária removida, backups pré/pós concluídos e monitoramento final 15/15 íntegro (seção 6.11.28 do runbook do portal).

## 2026-12-20 — 0.2.28: consentimento local funcional em Linux e política por dispositivo

- Diálogo nativo de consentimento implementado no próprio agente Linux via protocolo X11 (xgb), executado como helper com as credenciais do usuário da sessão, sem dependência de zenity/kdialog nem de pacotes externos: funciona em X11 e em Wayland via Xwayland, com operação, solicitante, contagem regressiva e botões Permitir/Negar, negando por omissão em timeout, recusa, fechamento ou Escape.
- Política de consentimento local por dispositivo persistida (`000027_device_consent_policies.sql`), com endpoints administradores auditados e resolução efetiva aplicada a terminal, comandos e captura — atendendo servidores não supervisionados e terminais de monitoração sem enfraquecer o restante do parque.
- Guia Consentimento local na área de trabalho do dispositivo no console, restrita a administradores, com visão da política global/vigente e gestão da exceção, traduzida para inglês.
- Validação: suítes Go completas verdes com novos testes de ciclo da política e RBAC, testes unitários do diálogo, compilação cruzada Linux/Windows, typecheck/testes (46/46)/build do console e OpenAPI 0.2.28 válido; apresentação gráfica real do diálogo permanece como validação de campo na VM Ubuntu.
- Artefatos validados (6/6 assinaturas Ed25519, ProductVersion=0.2.28, agentes embutidos bit a bit idênticos) e portal comercial de produção publicado em 0.2.28 em 2026-12-19: health, seleção/download machine-to-machine nas três plataformas com credencial temporária removida, backups pré/pós e monitoramento final 15/15 íntegro (seção 6.11.27 do runbook do portal).


## 2026-12-19 — Portal comercial migrado definitivamente da Oracle Cloud para a Contabo, com disaster recovery provado de ponta a ponta

- O procedimento de disaster recovery do portal foi ensaiado de verdade em VPS Contabo limpa (x86_64, Ubuntu 24.04) até fechar redondo: reconstrução bare-metal 100% Ansible (`failed=0`), compilação nativa das quatro imagens Docker para x86 sem nenhum ajuste, segredos escritos do vault cifrado, catálogo completo de artefatos sincronizado com verificação SHA-256 do manifesto, HTTPS automático e firewall idêntico ao de produção via template multi-provedor.
- Restauração de banco com backup real criptografado validada nos dois modos do `restore.yml`, com contagens fiéis e **identidade criptográfica Ed25519 de licenciamento preservada byte a byte** — licenças emitidas antes ou depois da migração são intercambiáveis e nenhum servidor DMC percebe a troca.
- A validação definitiva de licenciamento foi executada de ponta a ponta contra a máquina reconstruída: conta criada pela API pública, código de ativação emitido pela área do cliente, ativação de um servidor DMC de laboratório com estado `valid` e renovação machine-to-machine com incremento de versão — cadeia completa de conta → código → prova de posse → token assinado → verificação → renovação.
- O ensaio revelou e corrigiu seis defeitos reais de reprodutibilidade invisíveis na convergência validada na máquina já existente: precedência de `vars_files` que impedia overrides por host, handler de firewall usando reload inexistente no Ubuntu 24.04 (o firewall de produção era estado oculto manual), quebra de `--rsync-path` no rsync 3.4, price IDs/client token Paddle ausentes de qualquer fonte versionada, `ansible.cfg` ignorado em `/mnt/c` no WSL e custódia incompleta do catálogo de artefatos na estação — todos corrigidos, documentados como armadilhas no runbook de DR e verificados na reconvergência.
- Cutover definitivo executado no mesmo dia: backup fresco de produção restaurado com contagens idênticas à base viva, DNS dos três registros apontado para a Contabo, certificados Let's Encrypt de produção emitidos automaticamente e portal validado no ar na máquina nova — a VPS Oracle ficou parada em standby para rollback rápido. O tempo total entre backup final e portal validado no provedor novo foi inferior a uma hora.


## 2026-12-19 — Captura X11 nativa sem dependências e instalação remota assistida 0.2.27

- O agente Linux passa a capturar sessões X11 nativamente pelo protocolo X11 implementado no próprio binário (biblioteca Go pura xgb), sem nenhuma dependência de pacotes no dispositivo, executando como auxiliar com as credenciais do usuário da sessão e recusando explicitamente formatos de pixel fora do suportado. A captura nativa é o primeiro candidato em X11, antes de ImageMagick e demais ferramentas.
- Nova sondagem de capacidades de captura (`GET /devices/{id}/desktop-capture-capabilities`) reporta tipo de sessão, usuário, ambiente de desktop, distribuição, métodos utilizáveis e viabilidade de instalação do gnome-screenshot, sem executar captura; o console exibe essas capacidades e permite ao operador escolher o método de captura entre os disponíveis, com automático como padrão.
- Instalação remota assistida do gnome-screenshot em agentes Linux 0.2.27+ com apt: restrita a administradores, whitelist rígida de pacote único aplicada em servidor e agente, instalação não interativa com timeout e retentativa após `apt-get update`, verificação executável pós-instalação, saída sanitizada, auditoria de solicitação/resultado e botão no console visível somente quando a sondagem confirma aplicabilidade.
- Laboratório confirmou que o GNOME/Wayland bloqueia deliberadamente captura silenciosa por terceiros — incluindo a interface D-Bus do próprio shell (`AccessDenied` no Ubuntu 26.04) — validando o desenho de instalação assistida em vez de tentativa de contorno da plataforma.
- Validação: suítes Go completas, typecheck/testes/build do console (45/45), compilação cruzada Linux/Windows, testes de ponta a ponta em memória para repasse de método, sondagem, instalação, RBAC e whitelist; artefatos validados com `ProductVersion=0.2.27`, equivalência bit a bit dos agentes embutidos e seis assinaturas Ed25519 verificadas criptograficamente. O portal comercial de produção e o catálogo operacional foram publicados em 0.2.27 em 2026-12-19, com seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backups concluídos e monitoramento final 15/15 íntegro. Pendência honesta: exercício em sessão X11 real e fluxo de instalação em campo permanecem como verificação operacional recomendada.

## 2026-12-18 — Captura estática autorizada da área de trabalho 0.2.26

- A área de trabalho dedicada do dispositivo passou a oferecer visualização remota por captura estática sob demanda em Windows e Linux, primeira fatia preparatória do desktop remoto. Cada imagem exige ação explícita e confirmação do operador no console, com predefinições de qualidade/tamanho JPEG e opção de download; não há streaming contínuo nem controle de mouse/teclado nesta etapa.
- A matriz RBAC de acesso remoto ganhou a permissão granular `desktop`, avaliada com a mesma precedência individual > grupo mais restritivo > base das permissões de terminal/comandos. A captura segue a política global de indicação/consentimento local: no modo consentimento, depende de aprovação do usuário da sessão dentro do timeout e falha fechada em recusa, expiração ou ausência de sessão gráfica; agentes anteriores à 0.2.26 são recusados explicitamente.
- No Windows, a captura usa processo auxiliar GDI dentro da sessão interativa e declara falha explícita em tela bloqueada ou desktop seguro; no Linux, o agente identifica a sessão gráfica pelo systemd-logind e usa ferramentas legítimas em Wayland (`grim`/`gnome-screenshot`/`spectacle`) ou X11 (`import`/`magick`). Correção de segurança aplicada antes do fechamento: os arquivos temporários de captura Linux passaram a ser lidos com as credenciais do usuário da sessão, nunca como root/serviço, eliminando a possibilidade de leitura privilegiada por substituição do temporário.
- A privacidade é preservada por construção: imagens JPEG de até 3 MiB ficam somente em memória do servidor por dois minutos, nunca em banco ou disco, com uma captura ativa por dispositivo, quatro concorrentes globais e visibilidade restrita — administradores veem todas, demais operadores somente as próprias. Solicitação, resultado e cada acesso à imagem são auditados. A validação em laboratório real de X11/Wayland permanece pendente e documentada como tal.
- Contrato OpenAPI 0.2.26 com 97 caminhos, contrato Protobuf com mensagens de captura no campo 24, migração 000026, especificação técnica, visão de produto, roadmap executivo e página pública `#/evolucao` foram atualizados para refletir o comportamento implementado.
- Validação concluída por `go vet`/`go test` completos — incluindo autorização, concorrência, retenção, visibilidade, falha em desconexão e leitura Linux com credenciais de sessão — typecheck, 45/45 testes e build do console, typecheck/build do portal, compilação cruzada Linux, teste de upgrade da migração e regeneração de contratos confirmada estável byte a byte.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.26.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.26`, metadados dos DEBs, equivalência bit a bit dos agentes embutidos, hashes dos manifestos incorporados, console web atualizado e verificação criptográfica Ed25519 das seis assinaturas de atualização. SHA-256 do pacote do portal: `5d80997423fff3d5995a8375b850543a993db778d0d96f2f90f9f89592ebb9dd`.
- Em 2026-12-18, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.26, com health `0.2.26`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro.

## 2026-12-18 — Novidades da atualização e escala temporal dos gráficos 0.2.25

- O aviso de nova versão do servidor passou a oferecer acesso direto à página pública `#/evolucao` do portal comercial na Visão geral e em Configurações, permitindo conferir o changelog antes de confirmar uma atualização sem alterar a confirmação manual nem o fluxo assinado existente.
- Os gráficos de linha do Monitor de recursos passaram a informar horário inicial/final, quantidade de amostras e duração real da janela exibida. Os pontos passaram a ser posicionados proporcionalmente aos timestamps reportados, tornando lacunas e intervalos irregulares mais fiéis; quando timestamps utilizáveis não existem, a interface declara escala indisponível em vez de simular precisão.
- O planejamento futuro passou a registrar explicitamente o agente Windows ARM64, com o Microsoft Surface Pro 11 do usuário disponível para compilação/teste quando priorizado, e a guia de baixa prioridade **Configurações do Dispositivo**, incluindo o futuro Monitor de Área de Transferência condicionado à disponibilidade legítima da plataforma, política explícita, permissão granular, consentimento/indicação, retenção mínima e auditoria.
- A alteração é de apresentação/documentação, sem mudança de telemetria, APIs, protocolo, permissões ou retenção. O contrato OpenAPI foi versionado como 0.2.25 sem alteração de endpoints/schemas e a página pública `#/evolucao` recebeu a entrada da versão.
- Validação concluída por `go vet`/`go test` completos, typecheck/build do portal web, typecheck, 42/42 testes e build do console administrativo, além de parse YAML do OpenAPI 0.2.25 com 94 caminhos.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.25.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.25`, metadados dos DEBs, console web atualizado e manifestos incorporados, tamanhos/hashes dos seis artefatos e verificação criptográfica Ed25519 das seis assinaturas de atualização. SHA-256 do pacote do portal: `0bc2b902d0e4bc5b493095ce26eb147a40ae477256aa3dbfb5a749e5cb6be1b1`.
- Em 2026-12-18, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.25, com health `0.2.25`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro.

## 2026-12-18 — Host key SSH, retomada de lotes, RBAC de terminal/comandos e consentimento local 0.2.24

- A implantação remota de agentes Linux passou a exigir fingerprint SHA-256 da host key SSH por alvo. O console permite descobrir o fingerprint antes do envio, mas apresenta o aviso correto de que essa descoberta não autenticada serve apenas para conferência humana; o valor é persistido como metadado não secreto e verificado com comparação em tempo constante antes da autenticação. Divergência ou ausência bloqueia a conexão, eliminando o comportamento anterior de aceitar qualquer host key.
- Lotes reconciliados como interrompidos quando o servidor reinicia durante execução passaram a poder ser retomados no próprio histórico. A retomada reutiliza o código de ativação original quando disponível, preserva resultados já conhecidos nos contadores iniciais e executa somente os alvos deixados em estado incerto. As credenciais continuam efêmeras por decisão de segurança e precisam ser informadas novamente pelo administrador; lotes finalizados, cancelados ou em execução não podem ser retomados indevidamente.
- Terminal remoto e execução remota de comandos passaram a ter matriz RBAC granular própria, com permissões independentes `terminal` e `command`, concessões base por dispositivo para operadores e exceções por usuário em escopo de grupo ou dispositivo. A precedência implementada é individual > grupo mais restritivo > política base; administradores permanecem irrestritos e visualizadores continuam sem acesso efetivo por se tratar de controle remoto. O console ganhou administração central das concessões/exceções, consulta de acesso efetivo por dispositivo e auditoria das decisões.
- O produto passou a ter política global de indicação/consentimento local para terminal e comandos. No modo notificação, a sessão gráfica local recebe aviso sem bloquear a operação; no modo consentimento, a operação depende de aprovação local dentro de timeout configurável e falha fechada em recusa, expiração, ausência de sessão gráfica, mecanismo indisponível ou agente incompatível. Agentes Windows/Linux 0.2.24 implementam o fluxo e versões anteriores são recusadas explicitamente quando a política exige consentimento, evitando bypass silencioso. O conteúdo completo do comando não aparece no prompt local por poder conter segredos.
- Contrato OpenAPI 0.2.24, contrato Protobuf do canal agente-servidor, especificação técnica, visão de produto, roadmap executivo, runbooks Windows/Linux/servidor, documentação de validação de laboratório e página pública `#/evolucao` foram atualizados para refletir o comportamento implementado.
- Validação concluída por `go vet`/`go test` completos, incluindo testes de normalização/pinning obrigatório de host key, retomada somente de alvos interrompidos, CRUD/precedência/enforcement do RBAC remoto e falha fechada do consentimento local; validação web com typecheck e 40/40 testes do console; sqlc regenerado e OpenAPI 0.2.24 parseado como YAML válido com os novos endpoints.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.24.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars dos MSIs, tamanhos/hashes dos seis manifestos contra os artefatos e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `70568ea4ad41f3f58544cbe9fe6d52d6a5fe42a05de7767419e590db183688d6`. Em 2026-12-18, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.24, com health `0.2.24`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recriação concluído e monitoramento final 15/15 íntegro.

## 2026-12-17 — Correção do script de instalação remota WinRM 0.2.24

- Corrigido defeito latente que abortava a etapa de instalação da implantação remota WinRM em tempo de parse do PowerShell (`MissingArgument`) antes de qualquer execução do instalador: os elementos `/i`, `/qn`, `/norestart` e `/l*v` do array de argumentos passaram a ser citados corretamente. Com a cópia por pull já validada em campo, o fluxo de instalação remota WinRM passa a poder executar de ponta a ponta.
- Validação por reprodução do erro com o parser real do PowerShell antes da correção, confirmação de parse válido de todos os scripts gerados depois dela, testes de regressão Go da geração do script e suítes completas backend/console. Instaladores 0.2.24, manifestos assinados e catálogo foram gerados com as seis assinaturas Ed25519 verificadas criptograficamente. SHA-256 do pacote do portal: `456b01a6ff3f3b43780336e1df014e29c9ead78c849fed0f59429a555baa0a85`. Em 2026-12-18, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.24, com health `0.2.24`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro.

## 2026-12-17 — Retentativa de instalações remotas sem sucesso 0.2.23

- Instalações remotas que terminaram sem sucesso passaram a poder ser retentadas pela interface e por endpoint administrativo dedicado: um novo lote é criado clonando somente os alvos com estado `failed`, `interrupted` ou `canceled` — dispositivos instalados com sucesso nunca são repetidos — reutilizando endereço do servidor, hosts, portas, usuários, métodos de autenticação, protocolo e parâmetros TLS do lote original, com vínculo auditado entre retentativa e lote de origem.
- Os parâmetros de conexão WinRM `use_tls` e `insecure_skip_verify` passaram a ser persistidos por alvo, condição necessária para que a retentativa reproduza fielmente as condições de conexão do lote original; as credenciais continuam efêmeras e são solicitadas novamente a cada retentativa, sem qualquer persistência de segredos.
- Validação concluída por `go vet`/`go test` completos, incluindo testes do endpoint de retentativa cobrindo respostas de erro, clonagem fiel com TLS, exclusão de alvos bem-sucedidos, filtro por `target_ids` e convergência real do lote clonado; validação web com typecheck e 40/40 testes do console; sqlc regenerado e OpenAPI 0.2.23 parseado como YAML válido.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.23.tar.gz` foram gerados, com SHA-256 sidecars conferidos, tamanhos/hashes dos seis manifestos validados contra os artefatos e verificação criptográfica Ed25519 das seis assinaturas. SHA-256 do pacote do portal: `510b06c3c60b764a181ea1990b92ba011825eeb50a9de9294155b27c910061f8`. Em 2026-12-17, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.23, com health `0.2.23`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro.

## 2026-12-17 — Implantação remota WinRM por pull, cancelamento de lotes e reinício do servidor 0.2.22

- A instalação remota de agentes Windows pelo método WinRM foi corrigida de forma estrutural: o MSI deixou de ser transmitido pelo stdin do canal WinRM — mecanismo que paralisava lotes reais por horas porque o transporte NTLM de conexão única era afogado pelo polling de saída da biblioteca — e o destino passou a baixar o pacote diretamente do servidor DMC por HTTP, com até três tentativas e verificação de tamanho/SHA-256 contra o manifesto assinado antes de instalar. A cópia passou a ocorrer em velocidade de rede real e a decisão está registrada no ADR `0002`.
- Lotes de implantação remota em andamento passaram a poder ser cancelados pela interface e por endpoint administrativo dedicado: alvos ainda não iniciados nunca executam, alvos em andamento são interrompidos pelo cancelamento de contexto na melhor oportunidade, com marcação otimista imediata e consolidação do estado final real ao desenrolar. Lotes e alvos ganharam o estado `canceled` e o cancelamento é auditado.
- O serviço do servidor DMC passou a poder ser reiniciado pela interface administrativa quando executa como serviço do Windows — processo auxiliar destacado religa o serviço após a parada — ou sob systemd no Linux, que o religa por `Restart=always` após o encerramento limpo; a operação exige confirmação, é auditada e reconcilia tarefas em andamento na volta do serviço.
- O endpoint público de download de pacotes de agentes passou a estender o prazo de escrita da resposta e foi excluído do timeout genérico do middleware, eliminando truncamento de downloads longos em links lentos para implantação remota e autoatualização.
- Contrato OpenAPI 0.2.22, página pública `#/evolucao`, runbooks de desenvolvimento e instalação Windows, ADR `0002`, registro de problemas/soluções e traduções inglesas foram atualizados para refletir o comportamento implementado.
- Validação concluída por `go vet`/`go test` completos, incluindo testes de convergência do cancelamento para `canceled`, respostas do endpoint com marcação otimista e fluxo do endpoint de reinício; validação web com typecheck, 40/40 testes do console e builds; sqlc regenerado e OpenAPI parseado como YAML válido com os novos endpoints confirmados.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.22.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars dos MSIs, hashes dos manifestos contra os pacotes e verificação criptográfica Ed25519 das seis assinaturas externas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes embutidos nos pacotes de servidor com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `b03abb9eedd5bdd8275372a7eb4c3ad15be780912e737e21050f185d2779c2de`. Em 2026-12-17, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.22, com health `0.2.22`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recreação concluído e monitoramento final 15/15 íntegro.

## 2026-12-17 — RBAC granular de arquivos em três níveis 0.2.21

- O módulo de arquivos passou a aplicar a primeira fatia da matriz RBAC granular em três níveis: exceções por usuário em dispositivos individuais, exceções por usuário em grupos manuais de dispositivos e política base por papel/dispositivo/caminho. Administradores continuam com acesso completo; operadores e visualizadores passam a ser os únicos papéis elegíveis às exceções.
- A precedência implementada é individual > grupo > política base. Uma exceção individual decide sozinha; quando vários grupos aplicáveis possuem exceções para o mesmo usuário, vence a mais restritiva na ordem `deny` > `read` > `write`; qualquer exceção aplicável — inclusive `deny` — substitui os níveis inferiores antes da avaliação das políticas de diretórios, que continuam restrições independentes e posteriores.
- O servidor passou a persistir exceções com escopo `device` ou `device_group`, upsert transacional preservando identificador, integridade referencial em usuários/dispositivos/grupos e resolução central reutilizada por listagem, leitura, escrita, upload/download, transferências, cópias recursivas, exclusões, análise de disco e trabalhos persistentes. Itens pendentes passaram a ser revalidados no despacho.
- Administradores passaram a gerenciar as exceções em uma página dedicada do console, com criação/atualização/remoção, pesquisa, explicação de precedência, nomes de usuários/escopos e indicação de acesso efetivo. Exceções de escrita para visualizadores ficam limitadas a leitura efetiva, sem apagar a intenção registrada; novas concessões de escrita para viewers são rejeitadas.
- Auditoria passou a registrar criação, atualização e remoção de exceções, além da fonte da decisão em bloqueios de acesso. Excluir um grupo remove também exceções vinculadas e informa quantas foram removidas; excluir usuário ou dispositivo remove dependências por integridade referencial.
- Contrato OpenAPI 0.2.21, página pública `#/evolucao`, runbook do servidor, especificação técnica, documento de produto, roadmap executivo e traduções inglesas progressivas foram atualizados para refletir o comportamento implementado.
- Validação concluída por `go vet`/`go test` completos, incluindo testes de CRUD/permissões/upsert, precedência individual sobre grupo e grupo sobre política base, exceção mais restritiva entre grupos, restauração de herança após remoção, cascata de grupo e limite efetivo após rebaixamento para viewer com agente real em websocket. A validação web passou por typecheck do console/portal, 40/40 testes do console e builds de ambos; sqlc e parse/resolução do OpenAPI também passaram.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.21.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars, três assinaturas externas de servidor, assinaturas de agentes embutidas nos pacotes de servidor Windows/Linux, estrutura DEB/LF/permissões, console embutido, equivalência dos pacotes de agentes incorporados, tamanhos/hashes e `update_signature` dos seis artefatos do catálogo. SHA-256 do pacote do portal: `d78d63c17627d7f0d94ba353e361b378cad86670727b514eee4ef47be21807b2`.
- Em 2026-12-17, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.21, com health `0.2.21`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recriação concluído e monitoramento final 15/15 íntegro.

## 2026-12-16 — Grupos de dispositivos como fundação do RBAC 0.2.20

- O servidor passou a persistir grupos manuais de dispositivos e associações many-to-many com identificadores estáveis, criador e timestamps. Um dispositivo pode participar de vários grupos; excluir um grupo remove somente associações e preserva os computadores.
- Administradores passaram a criar, editar, excluir e gerenciar membros de grupos pela página **Grupos**, enquanto operadores/visualizadores receberam consulta somente leitura. A substituição de membros é transacional, valida todos os dispositivos e remove duplicados.
- A lista de dispositivos passou a exibir grupos sob o nome de cada computador, incluir nomes de grupos na busca e filtrar por grupo específico ou por dispositivos sem grupo; o detalhe do dispositivo também expõe seus grupos.
- Auditoria passou a registrar criação, atualização, alteração de associações e exclusão de grupos. Nesta etapa os grupos são organizacionais e ainda não alteram autorização; eles estabelecem o escopo estável para futuras concessões por técnico/grupo com precedência individual > grupo > papel.
- Validação concluída por suíte Go completa, testes backend de CRUD/permissões/transação/auditoria/exposição nos dispositivos, 37/37 testes do console, typecheck/builds, reexecução sqlc e parse/resolução do OpenAPI 0.2.20.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.20.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, console embutido, pacotes de agente incorporados, tamanho e SHA-256.
- Em 2026-12-17, o portal comercial de produção e o catálogo operacional foram publicados em 0.2.20, com health `0.2.20`, seleção/download machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, backup pós-recriação concluído e monitoramento final 15/15 íntegro.

## 2026-12-16 — Bloqueio/desbloqueio remoto básico de sessões 0.2.19

- Administradores passaram a solicitar pelo dashboard do dispositivo uma ação confirmada e auditada de bloqueio de sessões gráficas em Windows/Linux, com desbloqueio remoto disponível somente no Linux quando o systemd-logind e as sessões gráficas o suportarem.
- Windows passou a usar o mecanismo legítimo `LockWorkStation` dentro de sessões interativas ativas/conectadas, sem encerrar aplicativos ou trabalho não salvo; o desbloqueio Windows é recusado antes do envio porque o usuário deve desbloquear localmente com credenciais.
- Linux passou a usar `loginctl` para identificar sessões que declaram `CanLock` e enviar `lock-sessions`/`unlock-sessions`, declarando explicitamente indisponibilidade quando logind ou sessões compatíveis não existem.
- O servidor passou a mediar a operação somente para administradores, exigindo dispositivo aprovado/online e agente 0.2.19 ou superior, com uma operação ativa por dispositivo, limite global, timeout, falha em desconexão, sanitização e retenção somente em memória por até dez minutos.
- O console passou a deixar explícito que o recurso não é anti-roubo, não mantém contenção contínua e não contorna credenciais locais, além de exibir mecanismo, sessões alvo/afetadas e resultado assíncrono.
- Validação concluída por suíte Go completa, testes ponta a ponta de servidor/agente/papéis/concorrência/desconexão, controladores Windows/Linux, enumeração real de sessões Windows, 33/33 testes do console, typecheck/builds, regeneração Protobuf byte a byte estável e parse/resolução do OpenAPI.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.19.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, console embutido, pacotes de agente incorporados, tamanho e SHA-256.

## 2026-12-16 — Consulta remota de logs do Windows/Linux 0.2.18

- Administradores passaram a consultar logs do sistema sob demanda pelo dashboard do dispositivo, sem ativar coleta contínua. Em Windows, agentes 0.2.18 ou superior leem o Event Viewer por `Get-WinEvent`; em Linux, leem o journald por `journalctl` em JSON.
- As consultas aceitam filtros de período, canal, severidade, fonte e texto, retornam metadados/mensagens truncadas com indicação de truncamento e expõem contagem de eventos varridos, avisos e indisponibilidade sem simular dados.
- O servidor passou a mediar a operação com validação de dispositivo online/aprovado, plataforma e versão mínima, limite de duas consultas ativas por dispositivo e doze globais, timeout e retenção somente em memória por até dez minutos. O conteúdo não é persistido no SQLite nem enviado ao portal comercial.
- Auditoria de solicitação/término passou a registrar metadados, quantidades, truncamento, erro e duração sem gravar o conteúdo dos filtros livres de fonte/texto. Como a autorização granular ainda não existe, o acesso inicial ficou restrito a administradores.
- Validação concluída por suíte Go completa, testes ponta a ponta de servidor/agente, testes de parsing/coleta Windows/Linux, validação em Windows real e Linux/WSL, 29/29 testes do console, typecheck/builds, parse/resolução do OpenAPI e inspeção dos pacotes.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.18.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, console embutido, tamanho e SHA-256.

## 2026-12-16 — Cartões expansíveis sem duplicação visual 0.2.17

- O dashboard do dispositivo passou a tratar o resumo compacto como conteúdo exclusivo do estado recolhido. Ao expandir qualquer cartão, esse resumo é recolhido com transição e sai da árvore de acessibilidade, impedindo duplicação persistente de CPU/memória/GPU, contagens de serviços/sessões/inicialização, volume crítico e demais indicadores já representados no detalhamento.
- A correção foi implementada no componente compartilhado de cartão expansível, valendo uniformemente para desempenho, armazenamento, rede, sistema, hardware, sessões, serviços e inicialização sem depender de exceções por cartão.
- Testes de renderização SSR passaram a cobrir os dois estados: resumo acessível e referenciado quando recolhido; detalhe disponível, resumo oculto semanticamente e ausência da referência de descrição quando expandido. A validação visual interativa em navegador confirmou o comportamento final e a restauração do resumo ao recolher.
- A alteração é exclusivamente visual e de acessibilidade no console administrativo, sem mudança de coleta, protocolo, API, permissões ou persistência.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.17.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, console embutido, tamanho e SHA-256.

## 2026-12-16 — Gerenciamento inicial reversível de programas de inicialização 0.2.16

- Agentes Windows e Linux passaram a inventariar programas de inicialização com identificador opaco estável, nome, comando, escopo sistema/usuário, mecanismo, origem, usuário quando aplicável, estado e capacidade de alteração reversível.
- Windows passou a cobrir valores `Run`/`RunOnce` de HKLM e hives carregados de usuários, incluindo variantes WOW6432Node; a desativação preserva o valor em subchave controlada pelo DMC e a reabilitação reverte a movimentação com proteção contra sobrescrita de colisões. Linux passou a cobrir arquivos XDG autostart regulares em escopo sistema/usuário, alternando metadados padrão por escrita atômica e mantendo symlinks como somente leitura.
- O servidor passou a mediar operações assíncronas de habilitação/desabilitação somente para administradores, validando plataforma, versão mínima 0.2.16, inventário persistido, dispositivo online/aprovado, capacidade reversível e concorrência por dispositivo. Resultados curtos ficam em memória, desconexão falha operações ativas e solicitação/resultado são auditados sem linha de comando.
- O dashboard do dispositivo ganhou o cartão **Inicialização**, com resumo, filtro, origem/escopo/usuário/estado, fontes não cobertas e confirmação operacional. Linhas de comando ficam disponíveis apenas para administradores; operadores/visualizadores recebem os demais metadados com o comando redigido pelo servidor.
- Validação concluída por suíte Go completa, testes ponta a ponta de operação/inventário/redação, testes nativos de Registro Windows, testes Linux compilados/executados em ambiente Linux, testes/typecheck/builds do console e portal, parse/resolução do OpenAPI e compilação cruzada Linux amd64/arm64.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.16.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, tamanho e SHA-256.

## 2026-12-16 — Portal comercial atualizado e artefatos 0.2.16 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.16 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.16 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho, SHA-256, versão e assinaturas de atualização: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.16, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.16 da evolução com o texto “Gerenciamento inicial de programas de inicialização”.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.16 com assinaturas Ed25519 presentes; faixas protegidas HTTP 206 dos três downloads retornaram nome e checksum esperados.
- Após a validação, 88 artefatos antigos não referenciados pelo manifesto foram removidos do diretório operacional somente depois de confirmação individual de tamanho/SHA-256 no backup do catálogo, liberando 1,25 GB e revertendo um alerta real de projeção de disco; as cópias de backup permaneceram preservadas fora do diretório ativo.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.16 pelo portal operacional.

## 2026-12-16 — Dashboard expansível do dispositivo 0.2.15

- O Monitor de recursos passou a abrir como uma visão geral operacional do dispositivo, substituindo a sequência longa de painéis por cartões resumidos de desempenho, armazenamento, rede, sistema, hardware/periféricos, usuários/sessões e serviços.
- Os resumos passaram a evidenciar condições importantes sem exigir clique: CPU, memória e GPU com mini-gráfico, volume mais crítico e capacidade agregada, taxas atuais de recepção/transmissão, tempo ligado, inventário de hardware, sessões ativas/desconectadas e serviços em execução/falha. Métricas com mais de três minutos passaram a ser sinalizadas como desatualizadas.
- Cada cartão pode ser expandido inline em largura completa com animação suave, `aria-expanded`/`aria-controls`, operação por teclado, fechamento por `Esc` e preservação do conteúdo já montado durante as atualizações periódicas de dados. O teste de velocidade dispositivo–servidor ficou dentro do cartão de rede e o inventário detalhado dentro do cartão de hardware, sem cartões visualmente aninhados.
- Gráficos leves existentes foram generalizados para séries múltiplas e taxas de rede em bytes/s, mantendo a solução SVG própria sem nova dependência externa. Textos novos receberam tradução inglesa progressiva.
- A alteração é restrita à apresentação do console: nenhum dado novo é coletado, transmitido ou persistido, e não houve mudança de protocolo, endpoints, permissões ou política de privacidade.
- Validação concluída por `go vet`/`go test` completos, testes do modelo do dashboard e presença de traduções, typecheck/build do console administrativo e do portal, além de revisão visual interativa nos temas escuro e claro.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.15.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, tamanho e SHA-256.

## 2026-12-16 — Portal comercial atualizado e artefatos 0.2.15 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.15 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.15 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho, SHA-256, versão e assinaturas de atualização: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.15, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.15 da evolução.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.15 com assinaturas Ed25519 presentes; faixa protegida HTTP 206 do download Windows retornou nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.15 pelo portal operacional.

## 2026-12-16 — Portal comercial atualizado e artefatos 0.2.14 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.14 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.14 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho, SHA-256, versão e assinaturas de atualização: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.14, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.14 da evolução.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.14 com assinaturas Ed25519 presentes; faixa protegida HTTP 206 do download retornou nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.14 pelo portal operacional.

## 2026-12-15 — Inventário ampliado de hardware interno e externo 0.2.14

- Agentes Windows e Linux passaram a enviar inventário detalhado de componentes internos e periféricos usando estrutura comum de categoria, identificação, estado, conexão e propriedades técnicas flexíveis.
- Windows passou a coletar sistema, chassi, BIOS/UEFI, placa-mãe, CPU, memória, GPU/NPU, armazenamento, rede física, monitores, USB, entrada, áudio, impressoras, câmeras, Bluetooth, biometria, smart cards, modems, bateria, sensores, TPM, firmware e dispositivos PnP classificáveis; Linux passou a usar sysfs/DMI, `/proc/cpuinfo`, `dmidecode`, PCI/USB, DRM, input, ALSA, power_supply e TPM conforme disponibilidade.
- O servidor passou a persistir e expor o retrato atual sem migração de banco, o OpenAPI ganhou schemas de hardware e o Monitor de recursos ganhou painel pesquisável/expansível com estado de coleta, fontes ausentes e detalhes técnicos formatados.
- A coleta passou a declarar explicitamente `ok`/`partial`/`unavailable`/`unsupported`, fontes indisponíveis e truncamento defensivo, sem simular atributos não expostos; a consulta Windows foi otimizada com projeção válida de propriedades WMI e validada em hardware real com 225 componentes.
- Validação concluída por `go vet`/`go test` completos, testes unitários Windows/Linux, pipeline ponta a ponta inventário→servidor→API, typecheck/build das interfaces, 21/21 testes do console administrativo, regeneração Protobuf sem divergência e resolução das 103 referências locais únicas do OpenAPI.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.14.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, tamanho e SHA-256.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.13 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.13 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.13 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho, SHA-256, versão e assinaturas de atualização: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.13, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.13 da evolução.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.13; faixas protegidas HTTP 206 dos três downloads retornaram nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.13 pelo portal operacional.

## 2026-12-15 — Teste de velocidade dispositivo–servidor 0.2.13

- O Monitor de recursos passou a oferecer teste explícito de velocidade entre dispositivo e servidor DMC para agentes Windows/Linux 0.2.13 ou superior, com confirmação do administrador, escolha de duração/limite, progresso por direção, cancelamento e resultado com latência estimada, download, upload, volumes e durações medidos.
- O protocolo WebSocket/Protobuf ganhou mensagens de início, prontidão, chunks sintéticos, início de upload, cancelamento e resultado; agentes compartilhados passaram a executar a medição somente em memória, e o servidor passou a mediar limites, concorrência, compatibilidade, desconexão, auditoria e histórico curto operacional.
- O teste é restrito a administradores, limitado a 3–15 segundos e 1–128 MiB por direção, permite uma execução ativa por dispositivo e quatro no servidor, usa apenas dados sintéticos aleatórios não persistidos e registra pedido, cancelamento e término em auditoria.
- Escritas WebSocket agente↔servidor ganharam prazo por mensagem para evitar bloqueio indefinido em conexões degradadas durante transmissões de alto volume.
- Validação concluída por `go vet`/`go test` completos com pipeline websocket real de download/upload e cancelamento, 20/20 testes do console administrativo, typecheck/build das interfaces, parse/resolução de referências do OpenAPI e regeneração dos bindings Protobuf.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.13.tar.gz` foram gerados e validados por assinatura, versão, arquitetura, estrutura DEB/LF, tamanho e SHA-256.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.12 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.12 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.12 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho, SHA-256 e versão: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.12, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir as entradas 0.2.11 e 0.2.12 da evolução.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.12; faixas protegidas HTTP 206 dos três downloads retornaram nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.12 pelo portal operacional. A versão 0.2.11 não foi publicada individualmente por ser estritamente inferior à 0.2.12.

## 2026-12-15 — Processos, serviços, telas e temperaturas no Monitor de recursos 0.2.12

- O Monitor de recursos passou a exibir os processos de maior consumo de CPU e memória no intervalo mais recente, coletados por Toolhelp32 com deltas de tempo de kernel/usuário no Windows e por `/proc` no Linux.
- O inventário passou a incluir serviços do sistema com estado e tipo de inicialização — Gerenciador de Controle de Serviços no Windows e systemd no Linux — exibidos em painel com contagem, filtro textual e estados traduzidos.
- O inventário passou a incluir telas conectadas com nome, resolução e taxa de atualização, coletadas pelas APIs GDI/`EnumDisplaySettings` no Windows e pelos conectores DRM de sysfs no Linux, com indicação da tela principal.
- Agentes Linux passaram a reportar zonas de temperatura de hwmon em sysfs; o Windows não expõe sensores de forma confiável sem drivers do fabricante, e a interface informa essa limitação em vez de simular valores.
- Validação concluída por `go vet`/`go test` completos, testes do console administrativo, typecheck/build e verificação em hardware real Windows 11 com processos reportando CPU/memória corretos e duas telas (2880×1920 interna e 3840×2160 externa, ambas a 60 Hz) detectadas com resolução e taxa corretas.

## 2026-12-15 — GPU/NPU, tipo de armazenamento e boot no Monitor de recursos 0.2.11

- O Monitor de recursos passou a exibir painel de GPUs e aceleradores com utilização percentual, memória de vídeo e gráfico de amostras recentes, indicando explicitamente quando a plataforma não expõe alguma medida em vez de simular valores.
- Agentes Windows passaram a medir utilização de GPU pelos contadores PDH do WDDM agrupados por adaptador físico e a usar `nvidia-smi` quando presente; agentes Linux passaram a usar contadores de DRM em sysfs e `nvidia-smi`. NPUs/aceleradores de IA passaram a ser detectados de melhor esforço no Windows, incluindo Intel AI Boost na classe ComputeAccelerator.
- O inventário passou a incluir dispositivos físicos de armazenamento com tipo de mídia — HDD, SSD, NVMe, eMMC ou desconhecido —, barramento, capacidade e mapeamento para volumes montados, exibidos em tabela própria e como rótulo nos volumes do Monitor.
- O cartão de sistema passou a mostrar tempo ligado e data/hora em que o dispositivo foi ligado pela última vez, derivados do uptime já coletado.
- Validação concluída por `go vet`/`go test` completos, 19/19 testes do console administrativo, typecheck/build e verificação em hardware real Windows 11 com Intel Arc 140V e NPU Intel AI Boost reportando nome, fabricante, utilização e suporte corretos.

## 2026-12-14 — Painel administrativo interno mínimo implementado e implantado na 0.2.3

- O portal ganhou uma área interna `#/admin` separada da conta do cliente, com usuários/sessões próprios em PostgreSQL, cookie `portal_internal_session`, expiração de oito horas, MFA TOTP obrigatório e papéis `viewer`/`operator` para menor privilégio.
- A operação interna passou a pesquisar contas e instalações e a detalhar capacidade, licenças, assinaturas, pedidos e eventos/auditoria relacionados, distinguindo ações de clientes de ações executadas por usuários internos.
- A revogação administrativa de instalação passou a exigir papel `operator`, step-up TOTP, confirmação `REVOGAR` e motivo obrigatório; ações negadas e concluídas são auditadas, renovações futuras ficam bloqueadas e o cliente recebe notificação com o motivo.
- O primeiro usuário interno pode ser provisionado por bootstrap controlado apenas com `internal_users` vazio; usuários adicionais podem ser criados e usuários existentes desativados com revogação de sessões pelos modos operacionais do próprio binário `portal-api`, sem senha em linha de comando.
- Contrato OpenAPI do portal foi atualizado para 0.1.32 com os endpoints administrativos; Compose, `.env.example`, Ansible, especificação do portal, roadmap e runbook foram alinhados ao provisionamento e às limitações do painel.
- Validação concluída por testes Go do portal cobrindo MFA interno, isolamento do cookie de cliente, permissões viewer/operator, revogação com step-up, bloqueio de renovação e auditoria interna, além de typecheck/build do portal-web e parse/resolução de referências do OpenAPI.
- A 0.2.3 foi implantada na VPS Oracle em 2026-12-14 com backup pré-deploy `portal-20261214T153044Z.pgdump.age`, migração `000005_internal_admin.sql` aplicada, health interno/externo `0.2.3`, bootstrap `admin@anducore.com` como `operator`, login HTTPS e início de configuração MFA validados, bootstrap temporário removido e monitoramento final com 15/15 verificações `ok`; a conclusão do MFA no autenticador é a ação manual do operador no primeiro acesso.

## 2026-12-14 — Responsividade 0.2.2 publicada operacionalmente

- Os quatro artefatos 0.2.2 foram publicados no catálogo operacional da VPS por cópia no lugar com validação de presença/tamanho/hash antes do rename atômico do manifesto; o pacote transferido teve SHA-256 `96f43f37eb575447bb71528def0eeebef90805146f8869f9575001db9e9759a9` e o catálogo anterior ficou preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.2-20261214T141356Z`.
- A seleção machine-to-machine retornou `server-windows-x64-0-2-2` com credencial temporária controlada; um download integral pelo HTTPS público produziu exatamente o SHA-256 publicado `9af615e27852050cb332516234da4ca3a8523a4148ab924aff4ca45eb2c3d198` com `33071104` bytes. Após o deploy do portal, seleção e download parcial protegido foram revalidados, acesso anônimo continuou retornando HTTP 401 e todas as contas/credenciais temporárias foram removidas.
- A cópia operacional do repositório na VPS foi sincronizada para o commit `8727f31c7a726b745cdb70830cdba136c7edf7bf` com backup em `/opt/anducore-dmc-backup-pre-0.2.2-20261214T141733Z`; as imagens ARM64 `0.2.2` foram construídas nativamente e os containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` ficaram ativos, com healthchecks íntegros onde aplicável.
- O health interno/externo passou a responder `{"status":"ok","version":"0.2.2"}`, o bundle público passou a incluir a 0.2.2 na página de evolução, o backup imediato `portal-20261214T141904Z.pgdump.age` foi concluído com sucesso e a rodada manual final do monitoramento marcou todas as 15 verificações como `ok`.

## 2026-12-14 — Interface administrativa responsiva em telas estreitas 0.2.2

- O console administrativo foi adaptado para smartphones com barra superior compacta, gaveta de navegação limitada à viewport, alvos de toque maiores, campos com fonte adequada para evitar zoom automático e diálogos em folha inferior com ações empilhadas.
- Listas operacionais densas passaram a usar layouts móveis apropriados: filtros de dispositivos reorganizados sem overflow, selos longos quebrados para linha própria, cartões para implantações/alvos e listagem móvel no explorador de arquivos.
- A área de trabalho do dispositivo e o terminal passaram a usar altura dinâmica da viewport, cabeçalhos compactos, retorno explícito à lista de dispositivos e rolagem horizontal interna somente em recursos intencionalmente densos.
- Validação concluída por `go vet`, suíte Go completa, typecheck/build do admin-web/portal-web e auditoria visual/automatizada em Chrome headless a 360×740 px nas principais rotas autenticadas, incluindo drawer e diálogo operacional, sem overflow horizontal do documento; auditoria em 1280×800 px não apontou regressão no desktop e as páginas densas também passaram em 320×700 px.
- Instaladores Windows, DEBs Linux amd64/arm64 e manifestos assinados de atualização 0.2.2 foram gerados e validados criptograficamente por assinatura Ed25519, tamanho e SHA-256.

## 2026-12-13 — Inventário, navegação e proteção operacional 0.1.44

- Inventário de rede passou a separar IPv4 e IPv6 por interface em um formato estruturado de protocolo, mantendo compatibilidade com a lista combinada anterior; a interface administrativa passou a exibir as famílias separadamente com fallback para inventário legado.
- Agentes Windows passaram a corrigir a identificação de Windows 11 em builds `22000+` reportados como Windows 10 pelo registro; rótulos de sistema operacional foram simplificados sem o prefixo redundante da plataforma.
- Cartões da Visão Geral passaram a abrir a lista de dispositivos com filtros de status aplicados, indicadores de status ganharam pills de maior contraste e os fluxos principais deixaram de usar popups nativos do navegador em favor de diálogos próprios acessíveis.
- O MSI do agente Windows passou a aplicar DACL explícita ao serviço `DMCAgent`, restringindo usuários interativos comuns a consulta enquanto preserva controle operacional para SYSTEM/administradores; permissões e validação do serviço systemd/Linux foram documentadas.
- O monitoramento operacional do portal foi ampliado para CPU média da VPS, memória efetivamente usada, tamanho/conexões/crescimento do PostgreSQL e tendências persistentes de capacidade, com médias móveis antecipadas para CPU/memória e projeção de esgotamento de disco usando alertas por e-mail/webhook por transição de estado.
- Validação concluída por `go vet`, suíte Go completa, testes de Windows 11 e classificação de endereços, typecheck/build do admin-web/portal-web, parse e resolução de referências do OpenAPI, regeneração Protobuf, inspeção da SDDL no MSI final, validação POSIX do `portal-monitor`, parse do Compose e execução instrumentada do monitoramento com comandos simulados.
- Instaladores Windows, DEBs Linux amd64/arm64, manifestos assinados de atualização e exportação local de artefatos do portal 0.1.44 foram gerados e validados por assinatura Ed25519, SHA-256, tamanho, estrutura DEB/LF e hash dos quatro artefatos publicáveis.

## 2026-12-13 — Cópia recursiva persistente de pastas 0.1.43

- A expansão de cópias recursivas deixou de depender do navegador e passou a ser executada pelo servidor DMC como trabalho durável em `file_copy_jobs`/`file_copy_items`.
- O servidor passou a listar progressivamente a árvore de origem, criar diretórios no destino, ignorar/contabilizar symlinks e enfileirar transferências filhas persistentes conforme os arquivos são descobertos.
- Trabalhos recursivos passaram a aguardar agentes aprovados offline, retomar expansões após reinício, expor contadores agregados de diretórios/arquivos/bytes e permitir cancelamento integral com cancelamento das transferências filhas ativas ou enfileiradas.
- O explorador de arquivos passou a criar e acompanhar esses trabalhos persistentes; a guia pode ser fechada sem interromper a cópia.
- A revisão final passou a rejeitar caminhos que contornem a proteção contra cópia da pasta para dentro dela mesma por segmentos `..`, ignorar nomes incompatíveis com o destino em vez de permitir escape de caminho multiplataforma e ignorar colisões case-insensitive em Windows em vez de mesclar/substituir dados implicitamente; eventos de auditoria passaram a carregar `copy_job_id` nas operações do trabalho.
- Validação concluída por suíte Go completa e `go vet`, testes ponta a ponta entre dois agentes, cenário offline/cancelamento, validações de nomes/caminhos, builds de produção do admin-web/portal-web e resolução estrutural das referências do contrato OpenAPI.
- Instaladores Windows, DEBs Linux amd64/arm64, manifestos assinados de atualização e exportação de artefatos do portal 0.1.43 foram gerados e validados por assinatura Ed25519, SHA-256 e tamanho.
- Catálogo operacional da VPS Oracle publicado em 0.1.43 sem reinício do portal-api, por cópia prévia dos artefatos versionados, validação de presença/tamanho/SHA-256 e rename atômico do manifesto; seleção machine-to-machine retornou o artefato assinado do servidor e o download integral protegido do MSI foi validado por SHA-256/tamanho com credencial temporária removida em seguida, health externo permaneceu íntegro e o catálogo anterior foi preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.43-20261213T223329Z`.

## 2026-12-13 — Fila persistente e histórico durável de transferências 0.1.42

- Transferências de arquivos passaram a ser registradas no banco do servidor desde a criação, com fila persistente, progresso, estado, cancelamento e histórico consultável após o término.
- Pedidos passaram a ser aceitos mesmo quando um dispositivo aprovado está offline; a execução inicia automaticamente quando origem e destino estão online e dentro dos limites de concorrência.
- Transferências que excedem a concorrência imediata passaram a aguardar na fila em vez de serem rejeitadas; itens enfileirados também podem ser cancelados.
- Desconexão de agente ou reinício do servidor passou a recolocar a transferência na fila para nova tentativa do início, usando identificador interno de tentativa para evitar contaminação de estado antigo nos agentes; cancelamentos solicitados antes do reinício são preservados.
- Interface passou a exibir estados `queued`/`running`, histórico durável e cancelamento tanto da fila quanto da execução.
- Validação concluída por suíte Go completa e `go vet` com testes ponta a ponta entre dois agentes, início automático após conexão de dispositivos offline, enfileiramento de excesso de concorrência, cancelamento/histórico persistente, reconciliação de reinício e cancelamento concorrente com interrupção; typecheck/build das interfaces passaram.
- Instaladores Windows, DEBs Linux amd64/arm64, manifestos assinados de atualização e exportação de artefatos do portal 0.1.42 foram gerados e validados por assinatura, SHA-256 e tamanho.

## 2026-12-13 — Instalação remota e atualização automática de agentes Linux validadas 0.1.41

- O agente Linux passou a receber atualizações remotas assinadas com validação anti-rollback, Ed25519, SHA-256, tamanho, plataforma/arquitetura e origem do servidor; a instalação do DEB é executada por unidade transient do systemd fora do ciclo do serviço principal, com log local e tentativa de recuperação em falha.
- O protocolo passou a informar `os_arch` no enrollment/handshake e o servidor passou a distribuir pacotes e manifestos por sistema/arquitetura (`windows/x64`, `linux/amd64`, `linux/arm64`), tanto no botão manual quanto na atualização automática global.
- O MSI do servidor passou a embutir os DEBs Linux assinados e seus manifestos, eliminando a cópia manual inicial de pacotes Linux para implantação remota ou atualização.
- A implantação remota SSH passou a preservar `/etc/dmc/dmc-agent.json` existente, permitindo migrar agentes Linux antigos sem perder identidade, chave privada ou aprovação.
- O empacotamento DEB passou a normalizar arquivos textuais para LF em builds realizados em Windows, corrigindo falha real de `dpkg` causada por CRLF nos scripts de mantenedor.
- Validação operacional real concluída em VM Ubuntu amd64 (`192.168.68.59`) contra servidor DMC Windows 0.1.41: implantação remota SSH, aprovação, persistência de arquitetura, inventário/métricas, comando remoto Bash, terminal PTY e listagem de arquivos funcionaram.
- Atualização manual e automática foram validadas ponta a ponta usando um pacote temporário 0.1.42 exclusivamente de laboratório: ambos os fluxos aplicaram a atualização a partir de 0.1.41 com `dpkg_exit_code=0`, serviço `active`/`enabled` e reconexão do mesmo `device_id`, sem duplicação; servidor e VM foram restaurados ao estado final 0.1.41.
- O servidor DMC do laboratório foi atualizado de 0.1.40 para 0.1.41 pela autoatualização assistida do portal; o catálogo operacional foi republicado com os quatro artefatos 0.1.41 corrigidos, validação de SHA-256/tamanho e confirmação de leitura pelo container `portal-api`, preservando backup em `/opt/anducore-portal/artifacts-backup-republish-0.1.41-20261213T193719Z`.

## 2026-12-13 — Área de trabalho dedicada por dispositivo e explorador de arquivos integrado 0.1.40

- A lista de dispositivos passou a permitir ordenação por nome, status, hostname, sistema, versão do agente e último contato, com nome como ordenação padrão e controles acessíveis também em telas estreitas.
- Cada dispositivo passou a abrir em nova guia do navegador com uma área de trabalho dedicada: botões de recursos remotos na parte superior, guias internas com fechamento individual e área principal para o recurso ativo.
- Monitor de recursos, terminal remoto, explorador de arquivos e comando remoto passaram a coexistir em guias internas persistentes, sem interromper os demais recursos ao alternar; o Monitor de recursos abre como padrão.
- O controle remoto completo passou a aparecer como recurso futuro desabilitado, reservando o ponto de acesso no mesmo modelo de interface.
- O explorador de arquivos deixou a navegação global do servidor e virou recurso contextual do dispositivo, abrindo com o dispositivo atual no painel esquerdo e o segundo painel aguardando seleção.
- Os painéis de arquivos passaram a exibir navegação de pastas à esquerda e arquivos à direita, com arrastar/soltar entre painéis; pastas passaram a ser copiadas recursivamente por orquestração da interface, respeitando os limites de concorrência do servidor.
- Typecheck e build de produção da interface administrativa passaram após a reestruturação.
- Instaladores Windows MSI e pacotes Linux DEB amd64/arm64 0.1.40 foram gerados; os quatro artefatos tiveram SHA-256 conferido e os manifestos de atualização Windows tiveram assinatura Ed25519 verificada.
- Catálogo operacional da VPS Oracle publicado em 0.1.40 sem reinício do portal-api, por cópia prévia dos artefatos versionados e rename atômico do manifesto; seleção machine-to-machine retornou a versão assinada e o download protegido do MSI do servidor foi validado pelo HTTPS público com hash idêntico ao artefato publicado. A credencial temporária controlada foi removida, ausência de credencial continuou retornando HTTP 401 e o catálogo anterior foi preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.40-20261213T161636Z`.

## 2026-12-13 — Exploração e transferência inicial de arquivos 0.1.39

- Interface administrativa ganhou a página **Arquivos** com dois painéis independentes para navegar dispositivos Windows/Linux online, criar pastas, renomear/mover itens, excluir arquivos ou diretórios vazios e copiar um arquivo regular entre dispositivos.
- Agentes Windows e Linux passaram a listar diretórios e executar operações de arquivo com finalização protegida contra substituição acidental; operações de arquivo exigem agente 0.1.39 ou superior.
- Servidor DMC passou a mediar transferências dispositivo a dispositivo com chunks sequenciais de até 256 KiB sobre o canal WSS/Protobuf autenticado, acompanhamento de progresso, cancelamento, limites de concorrência, validação de tamanho/SHA-256 e auditoria das operações.
- Contratos Protobuf/OpenAPI, documentação técnica, runbooks, portal público de evolução e requisitos explícitos de endurecimento do beta foram atualizados.
- Validação concluída por suíte Go completa, testes específicos de arquivos/operações, typecheck/build das interfaces, geração dos MSIs Windows e DEBs Linux amd64/arm64 0.1.39, conferência SHA-256 dos quatro artefatos e verificação criptográfica Ed25519 dos manifestos de atualização.
- Catálogo operacional da VPS Oracle publicado em 0.1.39 sem reinício do portal-api, por cópia prévia dos artefatos versionados e rename atômico do manifesto; seleção machine-to-machine retornou a versão assinada e o download protegido do MSI do servidor foi validado pelo HTTPS público com hash idêntico ao artefato publicado. A credencial temporária controlada foi removida, ausência de credencial continuou retornando HTTP 401 e o catálogo anterior foi preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.39-20261213T125120Z`.

## 2026-12-13 — Monitoramento visual da autoatualização do servidor 0.1.38

- Interface administrativa passou a acompanhar globalmente a autoatualização confirmada do servidor com barra de progresso real do download, etapas persistidas de verificação/backup, tela de espera durante instalação/reinício e recuperação do monitoramento após recarregamento da página em andamento.
- Ao detectar a nova versão online, a interface passou a bloquear a operação com aviso obrigatório de recarregamento, evitando que o administrador continue usando JavaScript da versão anterior; falhas passaram a ser apresentadas em aviso claro com orientação operacional.
- Backend passou a persistir bytes baixados, etapa operacional e timestamp do progresso, com reconciliação de reinícios preservada; instalação MSI permanece indeterminada por limitação de percentual confiável do Windows Installer.
- Validação por testes Go completos, build/typecheck das interfaces administrativa/pública, verificação dos contratos OpenAPI, geração dos quatro artefatos 0.1.38, conferência SHA-256 do catálogo e verificação criptográfica da assinatura Ed25519 do MSI do servidor.
- Catálogo operacional da VPS Oracle publicado em 0.1.38 sem reinício do portal-api, por cópia prévia dos artefatos versionados e rename atômico do manifesto; seleção machine-to-machine e download protegido foram validados positivamente inclusive pelo HTTPS público com credencial temporária removida em seguida, hashes conferidos de ponta a ponta e catálogo anterior preservado em backup.

## 2026-12-13 — Implantação SMB/RPC validada em destino real 0.1.36

- Controle remoto de serviços reescrito com cliente MSRPC puro em Go sobre o pipe SMB svcctl (modelo PsExec), após investigação demonstrar que sc.exe e OpenSCManager/impersonação falham de formas inconsistentes em builds recentes do Windows.
- Fluxo completo validado contra Windows 11 real em laboratório: autenticação SMB em dois estágios, cópia do MSI pelo compartilhamento C$, serviço remoto criado/iniciado/removido via RPC, instalação silenciosa concluída e serviço DMCAgent verificado no destino em 36 segundos.
- Diagnóstico passou a distinguir automaticamente credenciais inválidas de filtragem UAC remoto (LocalAccountTokenFilterPolicy), com instrução exata de correção na mensagem de erro.

## 2026-12-13 — Correção da sessão SMB/RPC 0.1.35

- Sessão SMB da implantação remota passou a usar a API nativa `WNetAddConnection2` em vez de `New-PSDrive -Persist` (que exige letra de unidade e impedia qualquer implantação pelo método); validação ponta a ponta contra destino Windows real confirmou negociação SMB completa até a etapa de autenticação.
- Rótulos do seletor de sistema operacional simplificados para "Windows" e "Linux"; classificador de erros passou a mapear códigos Win32 numéricos de autenticação e alcançabilidade SMB.

## 2026-12-12 — Implantação remota Windows via SMB/RPC 0.1.34

- Destinos Windows passaram a poder ser instalados sem WinRM pelo método SMB/RPC (estilo PsExec): cópia do MSI pelo compartilhamento administrativo C$ na porta 445 e instalação executada por serviço temporário criado via RPC do Service Control Manager, sem WMI/DCOM.
- Método de acesso Windows passou a ser selecionável por lote na interface (WinRM ou SMB/RPC), com registro do protocolo por alvo no histórico e mensagens de erro específicas, incluindo orientação sobre LocalAccountTokenFilterPolicy.
- Validação por build, testes automatizados, typecheck/build da interface e teste de fumaça de migrações; limitação documentada de exigir servidor DMC executando em Windows.

## 2026-12-12 — Diagnóstico claro de falhas na instalação remota 0.1.33

- Erros de implantação remota passaram a indicar causa provável e ação corretiva em português claro: DNS não resolvido, WinRM/SSH desabilitado ou filtrado por firewall, inexistência do listener HTTPS 5986 por padrão, credenciais inválidas ou sem privilégio (incluindo LocalAccountTokenFilterPolicy), problemas de certificado e falhas específicas de autenticação SSH por senha ou chave.
- Classificadores cobertos por testes unitários; artefatos 0.1.33 publicados no portal operacional e seleção machine-to-machine revalidada ponta a ponta.

## 2026-12-12 — Instalação remota assistida de agentes 0.1.32

- Servidor DMC passou a instalar agentes remotamente em lote pela interface administrativa: o operador informa hosts/IPs e credenciais com permissão de instalação, e o servidor executa as instalações em paralelo controlado com acompanhamento individual por dispositivo.
- Destinos Windows passaram a ser atendidos por WinRM/WS-Man com NTLM ou Basic sobre HTTPS, com cópia do MSI por streaming pelo próprio canal WinRM e instalação silenciosa com propriedades de autorregistro.
- Destinos Linux passaram a ser atendidos por SSH com senha ou chave privada, detecção de arquitetura, cópia do DEB correspondente, gravação de `/etc/dmc/dmc-agent.json` e instalação via `dpkg` como root ou sudo.
- Credenciais de destino passaram a ser tratadas como efêmeras por projeto: nunca persistidas em banco, disco, logs ou auditoria; lotes criam automaticamente código de ativação dedicado com usos limitados à quantidade de alvos.
- Dispositivos instalados remotamente continuam entrando na fila de aprovação manual sem consumir licença, preservando o modelo de autorregistro pendente.
- Validação por build, testes automatizados de validação de alvos e typecheck/build da interface; validação operacional ponta a ponta em dispositivos reais permanece como etapa do laboratório.

## 2026-12-12 — Autoatualização assistida do servidor 0.1.31

- Servidor DMC Windows x64 passou a verificar automaticamente o portal comercial em segundo plano usando credencial machine-to-machine da instalação e a avisar administradores quando uma versão estável assinada mais nova estiver disponível.
- Portal comercial passou a publicar metadados assinados de atualização do servidor no catálogo operacional e a distribuir o MSI por endpoints machine-to-machine autenticados, separados dos downloads interativos por sessão/MFA.
- Interface administrativa passou a exibir aviso no dashboard e fluxo de revisão/confirmação em Configurações; a aplicação continua exigindo confirmação manual do administrador.
- Após confirmação, o fluxo passou a executar em segundo plano sem depender da conexão do navegador; o servidor passou a validar anti-rollback, assinatura Ed25519, SHA-256 e tamanho antes da instalação, criar backup `.dmcbackup` criptografado de contingência, executar o MSI silenciosamente e reconciliar conclusão/falha após reinício.
- Executável do servidor passou a incluir restauração offline confirmada do backup de contingência para cenários em que a interface não consiga iniciar.
- Testes automatizados validaram seleção do artefato assinado mais recente, autenticação por credencial, download protegido, rejeição de assinatura inválida, verificação de hash/tamanho e backup de contingência restaurável/verificável.
- Portal operacional da VPS Oracle foi implantado em 0.1.31 com os quatro artefatos da versão conferidos por SHA-256/tamanho, assinatura de atualização presente no artefato do servidor Windows, health local/público retornando `0.1.31`, página pública disponível e endpoints de atualização protegidos contra acesso sem credencial ou com credencial inválida.

## 2026-12-12 — Preservação de configuração em upgrades 0.1.30

- Instalador MSI do servidor passou a preservar `dmc-server.json` em upgrades futuros, impedindo que a configuração de licenciamento fosse substituída pelo placeholder de fábrica durante a desinstalação da versão antiga.
- URL padrão do portal de licenciamento foi corrigida para o host canônico sem redirecionamento, restabelecendo ativação e renovação por POST em novas instalações.
- Correção validada por build e testes; a transição a partir de versões antigas já instaladas permaneceu documentada como exceção operacional por limitação do MSI anterior.

## 2026-12-12 — Plano Ilimitado e plano comercial dinâmico 0.1.29

- Plano Ilimitado adicionado ao catálogo comercial por USD 350/mês ou USD 3.360/ano, quantidade fixa 1 por instalação, com capacidade sentinela de 1.000.000 de dispositivos no token — imposta sem alteração de protocolo mesmo por servidores antigos.
- Contratação do Ilimitado passou a substituir automaticamente as demais assinaturas da mesma instalação: aviso explícito antes da compra, cancelamento agendado no provedor ao fim do período já pago, auditoria e e-mail específico de substituição; assinaturas de outras instalações não são afetadas.
- O plano emitido nos tokens de licença passou a refletir o estado comercial atual (`free`/`commercial`/`unlimited`) em vez da classe congelada na ativação, e os tokens passaram a carregar a composição gratuita/paga da capacidade.
- Interface administrativa do servidor passou a exibir composição de capacidade e estado ilimitado lendo as claims do token assinado, sem migração de banco local; portal passou a exibir "Ilimitado" em cartões de capacidade e assinaturas, com aviso pré-compra na contratação.
- Testes automatizados validaram catálogo de cinco produtos, ativação de assinatura ilimitada, cancelamento automático das demais assinaturas da instalação, agendamento ao fim do período e tokens com plano dinâmico, capacidade sentinela e composição correta.

## 2026-12-12 — Licenciamento pago inicial no portal 0.1.28

- Catálogo comercial Beta implementado no portal com licença individual e pacotes 10/50/100, ciclos mensal/anual em USD e regras de quantidade/capacidade centralizadas no backend.
- Integração Paddle implementada com criação server-side de transações, página `/checkout` com Paddle.js, token client-side separado das credenciais secretas, cancelamento ao fim do ciclo e configuração operacional por ambiente/arquivos de segredo.
- Webhooks Paddle implementados com verificação HMAC, persistência/deduplicação de eventos, proteção contra eventos fora de ordem, processamento de assinaturas/transações e tolerância comercial de sete dias para `past_due`.
- Capacidade paga passou a compor o `device_limit` dos novos tokens de licença junto à franquia gratuita atribuída, permitindo que instalações comerciais sem franquia operem exclusivamente com capacidade contratada.
- Área autenticada `#/conta/assinaturas` implementada com visão de capacidade por instalação, compra de capacidade, pedidos, assinaturas e cancelamento com novo código MFA.
- Testes automatizados validaram catálogo, checkout, assinatura, webhooks idempotentes/fora de ordem, tolerância, fim de capacidade após período cancelado, cancelamento com TOTP e token renovado com capacidade somada.
- Contrato OpenAPI, especificação do portal, runbook operacional, páginas públicas de planos/evolução e configuração Docker foram atualizados; operação real continua dependente da aprovação/configuração externa da conta Paddle.

## 2026-12-12 — Agente Linux inicial e pacotes DEB 0.1.27

- Agente Linux implementado sobre o núcleo compartilhado, com autorregistro por código, identidade Ed25519, canal seguro agente-servidor, heartbeat, inventário, métricas e reconexão controlada.
- Execução remota de comandos e terminal interativo Linux implementados com shells nativos, PTY, redimensionamento, limites operacionais e encerramento da árvore de processos.
- Execução como serviço systemd, configuração restrita em `/etc/dmc/dmc-agent.json` e instalação silenciosa documentadas.
- Pacotes DEB amd64/arm64 da versão 0.1.27 gerados com hashes SHA-256 e inspecionados estaticamente quanto a estrutura, metadados, scripts maintainer, systemd unit e permissões.
- Servidor, interface administrativa e contratos passaram a reconhecer capacidades Linux de terminal/comandos com shells apropriados à plataforma.
- Portal de downloads passou a suportar artefatos DEB Linux, e a exportação operacional da versão passou a incluir os quatro artefatos da versão.
- Suíte Go, testes Linux cruzados, typecheck/build das interfaces e validações de artefatos executados com sucesso.

## 2026-12-07 — Fundação documental e técnica do produto

- Visão de produto, licenciamento, arquitetura, portal comercial e regras de desenvolvimento consolidadas em documentação estruturada.
- Decisões técnicas estruturais definidas para backend, frontend, agentes, banco de dados, protocolos, criptografia, empacotamento e hospedagem inicial.
- Regra comercial e operacional definida para autorregistro silencioso com aprovação manual antes de o dispositivo se tornar administrado ou consumir licença.

## 2026-12-07 — Monorepo organizado e versionado

- Estrutura inicial do monorepo criada com separação entre aplicações, agentes, pacotes compartilhados, contratos, infraestrutura, ferramentas, testes e documentação.
- Repositório Git inicializado na branch `main`.
- Repositório privado configurado no GitHub: `https://github.com/Superard/anducore-dmc`.
- Fluxo de trabalho estabelecido com commits e push contínuo para `origin/main`.

## 2026-12-07 — Servidor DMC executável

- Backend inicial em Go implementado como aplicação executável.
- Configuração por JSON e variáveis de ambiente implementada.
- SQLite em modo WAL integrado com migrações embutidas e consultas sqlc.
- API inicial `/api/v1` implementada.
- Bootstrap do primeiro administrador implementado.
- Autenticação local por sessão/cookie implementada.
- MFA TOTP obrigatório no primeiro acesso implementado.
- Senhas protegidas com Argon2id.
- Auditoria inicial de autenticação, bootstrap, MFA, enrollment e dispositivos implementada.
- Health check implementado.

## 2026-12-07 — Interface administrativa funcional

- Interface web inicial em React/Vite/TypeScript/Tailwind implementada.
- Fluxo visual de criação do primeiro administrador implementado.
- Login, configuração MFA com QR code, verificação MFA, logout e dashboard implementados.
- Listagem inicial de dispositivos e auditoria implementada.
- Geração de códigos de ativação implementada.
- Aprovação, rejeição e remoção de dispositivos implementadas.
- Versão do servidor passou a ser exibida no cabeçalho da interface.

## 2026-12-07 — Enrollment e canal agente-servidor

- Códigos de enrollment de uso único implementados.
- Autorregistro de agentes implementado.
- Grupo inicial `PENDING_APPROVAL` implementado para dispositivos aguardando autorização.
- Dispositivos pendentes impedidos de administração e excluídos da contagem de licenças conforme regra do produto.
- Canal persistente WebSocket implementado entre agente e servidor.
- Protocol Buffers adotados no canal agente-servidor.
- Autenticação do agente por desafio criptográfico Ed25519 implementada.
- Heartbeat implementado.
- Marcação online/offline implementada.
- Atualização de hostname, sistema operacional e versão do agente no servidor implementada.

## 2026-12-07 — Agente Windows executável e serviço

- Agente Windows implementado com núcleo compartilhado em Go.
- Autorregistro por código implementado no agente.
- Identidade criptográfica Ed25519 do agente implementada.
- Execução como serviço Windows `DMCAgent` implementada.
- Suporte a propriedades de instalação silenciosa por MSI implementado.
- Recuperação do autorregistro aprimorada com releitura de configuração/registro e backoff progressivo.

## 2026-12-07 — Instaladores Windows MSI

- Instalador MSI do servidor Windows implementado.
- Instalador MSI do agente Windows implementado.
- Serviços Windows `DMCServer` e `DMCAgent` configurados pelos instaladores.
- Dados persistentes em `C:\ProgramData\Anducore\DMC\` definidos e preservados em upgrades.
- Regra de firewall para o servidor implementada.
- `UpgradeCode` estável e `MajorUpgrade` implementados para atualização por MSI mais novo.
- Hashes SHA-256 passaram a ser gerados junto dos instaladores.
- Interface web passou a ser servida pelo próprio servidor instalado.

## 2026-12-07 — Validação em ambiente de homologação Windows

- Servidor instalado em ambiente Windows de homologação.
- Upgrade do servidor validado com MSI mais novo.
- Bootstrap do administrador validado em instalação real.
- Configuração MFA com Microsoft Authenticator validada.
- Login, logout e novo login com MFA validados.
- Agente Windows instalado como serviço no ambiente de homologação.
- Autorregistro do agente concluído com código de ativação válido.
- Comunicação HTTP da interface e health check validados remotamente.

## 2026-12-07 — Governança de acompanhamento do projeto

- Registro de marcos alcançados estabelecido em `docs/project/marcos-alcancados.md`.
- Registro de alterações por versão estabelecido em `CHANGELOG.md`.
- Registro de falhas, problemas, contornos e soluções estabelecido em `docs/decisions/problemas-e-solucoes.md`.
- `AGENTS.md` passou a exigir atualização desses arquivos em avanços, versões e soluções relevantes.

## 2026-12-08 — Ações contextuais e terminal dedicado na página do dispositivo

- Página de detalhes do dispositivo passou a abrir com foco nos dados básicos de sistema/inventário e em cards de ação com ícones.
- Monitoramento de CPU, memória, rede, gráficos, discos e interfaces passou a ser expandido somente pela ação `Monitor de recursos`.
- Execução não interativa passou a ser exibida somente pela ação `Comando remoto`.
- Terminal interativo passou a ter seleção simples de shell e abertura em janela/página dedicada, com cabeçalho contendo dispositivo, shell, estado da conexão e opção explícita de encerramento/reinício, permitindo navegação simultânea na interface principal.
- A operação passou a ser preparada para recursos condicionais por plataforma/versão do agente: cards sem suporte podem ser omitidos ou exibidos desabilitados com a versão mínima exigida.
- Typecheck e build TypeScript/Vite de produção executados com sucesso; interface incorporada ao servidor na versão 0.1.16.
- Instaladores Windows 0.1.16 gerados para servidor e agente; os hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.16` e o manifesto Ed25519 do pacote de atualização apontou versão, tamanho e SHA-256 correspondentes ao MSI do agente.

## 2026-12-08 — Terminal remoto e execução de comandos Windows

- Terminal remoto interativo implementado de ponta a ponta para agentes Windows: xterm.js na interface administrativa, WebSocket administrativo no servidor, streams protobuf multiplexados no canal do agente e ConPTY no Windows.
- Entrada, saída ANSI/VT, redimensionamento e encerramento passaram a ser transmitidos em tempo real, com shells Windows PowerShell, CMD e PowerShell 7 (`pwsh`) quando disponível.
- Execução remota não interativa implementada com captura de stdout/stderr, timeout, limite de saída, código de saída preservado e encerramento da árvore de processos em expiração/cancelamento.
- Servidor passou a autorizar essas operações somente para administradores em dispositivos Windows aprovados/online com agente 0.1.14 ou superior, aplicando limites de sessões/comandos simultâneos e retenção curta de resultados.
- Auditoria passou a registrar abertura/encerramento de terminais e solicitação/conclusão de comandos remotos.
- Contrato OpenAPI e contrato protobuf agente-servidor foram versionados para 0.1.14.
- Testes Go de integração servidor-agente, testes Windows reais de ConPTY/processos com validação de caracteres acentuados em UTF-8, `go vet`, suíte `go test ./...` e build TypeScript/Vite de produção executados com sucesso.

## 2026-12-08 — Instaladores 0.1.14 com operações remotas

- Instaladores Windows 0.1.14 gerados para servidor e agente com terminal interativo e execução remota de comandos.
- O pacote de atualização do agente 0.1.14 foi embutido no servidor com manifesto Ed25519 assinado e SHA-256 correspondente ao MSI gerado.
- Artefatos de versões anteriores foram movidos automaticamente para `dist/versoes-anteriores/`; `dist/` permanece apenas com a versão atual.
- Hashes SHA-256 dos MSIs conferiram com os arquivos `.sha256`; `dmc-server.exe -version` e `dmc-agent.exe --version` retornaram `0.1.14`.

## 2026-12-08 — Atualização remota de agentes Windows

- Protocolo agente-servidor estendido com comando e status de atualização.
- Servidor passou a distribuir pacote MSI de agente e manifesto de atualização assinado com Ed25519.
- Interface administrativa passou a exibir ação de atualização apenas para dispositivos Windows online, aprovados e compatíveis.
- Agente Windows passou a validar anti-rollback, assinatura, SHA-256 e tamanho antes de executar atualização silenciosa.
- Testes automatizados de assinatura, download verificado, entrega WebSocket do comando e download do pacote implementados e executados com sucesso.
- Instaladores 0.1.4 gerados com pacote de atualização embutido no servidor.

## 2026-12-08 — Códigos reutilizáveis para implantação em massa

- Códigos de ativação passaram a permitir limite máximo de usos configurável, mantendo uso único como padrão.
- Interface administrativa passou a permitir configurar validade e número de usos do código gerado.
- Script de instalação do agente passou a aceitar modo totalmente silencioso para GPO e implantação automatizada.
- A autorização manual de dispositivos foi preservada como regra de segurança mesmo para códigos reutilizáveis.

## 2026-12-08 — Backup manual criptografado do servidor

- Exportação de backup `.dmcbackup` implementada na interface administrativa com senha local não persistida.
- Formato streaming/chunked com XChaCha20-Poly1305 e Argon2id implementado com proteção contra adulteração, reordenação e truncamento.
- Snapshot online consistente do SQLite e configuração efetiva passaram a ser incluídos com manifesto, migrações, tamanhos e checksums SHA-256.
- Verificação de backup implementada com validação criptográfica, checksums e `PRAGMA integrity_check`.
- Testes automatizados de round-trip criptográfico, senha incorreta, adulteração, truncamento, criação, exportação HTTP e verificação executados com sucesso.

## 2026-12-08 — Navegação responsiva e página separada de auditoria

- Interface administrativa passou a ter navegação principal reutilizável para comportar páginas futuras.
- Em telas grandes a navegação é lateral; em telas menores ela se adapta como menu horizontal compacto e rolável.
- Auditoria foi removida da visão geral e passou a ter página própria em `#/auditoria`, com atualização automática e apresentação em cartões em telas estreitas.
- Cabeçalho, espaçamentos e listagem de dispositivos receberam ajustes responsivos; dispositivos e eventos usam cartões no mobile e tabelas em telas maiores.
- Build de produção do frontend validado com TypeScript e Vite.

## 2026-12-08 — Gerenciamento de códigos de ativação

- Interface administrativa passou a listar todos os códigos de ativação criados com status, uso, validade e data de criação, em cartões no mobile e tabela em telas maiores.
- Administradores podem revogar códigos não utilizados, tornando-os imediatamente inválidos para novos autorregistros, e estender a validade de códigos ainda necessários.
- A listagem nunca expõe o código em claro nem seu hash; revogação e extensão são registradas em auditoria.
- Endpoints de listagem, revogação e extensão documentados no contrato OpenAPI e validados por testes automatizados.

## 2026-12-08 — Interface reorganizada em páginas especializadas

- A visão geral passou a ser um dashboard resumido com contadores de dispositivos, status online, pendências de autorização e códigos ativos, além de atalhos para cada área e alerta com link quando há dispositivos aguardando aprovação.
- As operações foram separadas em páginas dedicadas com navegação por hash: Dispositivos (`#/dispositivos`), Gerenciamento de códigos (`#/codigos`) e Avançado (`#/avancado`, backup e verificação); auditoria permanece em `#/auditoria`.
- O build de instaladores passou a arquivar automaticamente artefatos de versões anteriores em `dist/versoes-anteriores/`, mantendo `dist/` somente com a versão mais recente.
- Instaladores 0.1.8 gerados com a interface reorganizada; build de produção do frontend validado com TypeScript e Vite.

## 2026-12-08 — Importação e restauração manual de backups

- Importação de backup `.dmcbackup` implementada na interface administrativa com senha, upload e confirmação textual explícita `RESTAURAR`.
- Restauração online do SQLite implementada com validação criptográfica, manifesto, checksums, integridade, compatibilidade de migrações, aplicação de migrações pendentes e snapshot temporário para rollback automático em falha.
- Agentes conectados passaram a ser desconectados após restauração para reautenticarem contra as identidades recuperadas.
- Auditoria de importação passou a ser registrada no banco restaurado, sem registrar a senha do backup.
- Testes automatizados de substituição do banco, rollback em falha de migração, compatibilidade de migrações, confirmação obrigatória e endpoint HTTP executados com sucesso.

## 2026-12-08 — Instaladores 0.1.9 com restauração de backups

- Instaladores Windows 0.1.9 gerados para servidor e agente; o servidor inclui a interface e o endpoint de importação/restauração manual de backups.
- O pacote de atualização do agente 0.1.9 foi embutido no servidor com manifesto Ed25519 assinado e SHA-256 correspondente ao MSI gerado.
- O assistente `instalar-agente-lab.cmd` copiado para `dist/` passou a receber automaticamente a versão empacotada, evitando divergência com o MSI do agente.
- Hashes SHA-256 dos MSIs conferidos com os arquivos `.sha256`; `dmc-server.exe -version` e `dmc-agent.exe --version` retornaram `0.1.9`.

## 2026-12-08 — Instaladores 0.1.10 com assistente interativo do servidor

- Instaladores Windows 0.1.10 gerados para servidor e agente.
- O MSI do servidor passou a exibir assistente interativo em português com informações operacionais antes da instalação, progresso visível durante o processo e tela final explícita de sucesso.
- A tela final passou a informar a disponibilidade do serviço `DMCServer` e a oferecer, marcada por padrão, a abertura da interface administrativa em `http://localhost:8080`; instalações `/qn` permanecem silenciosas e sem abertura de navegador.
- O pacote de atualização do agente 0.1.10 foi embutido no servidor com manifesto Ed25519 assinado e SHA-256 correspondente ao MSI gerado.
- Ambos os MSIs passaram pela validação ICE do Windows Installer; hashes SHA-256 conferiram com os arquivos `.sha256`; `dmc-server.exe -version` e `dmc-agent.exe --version` retornaram `0.1.10`.

## 2026-12-08 — Configurações de interface por usuário e filtros operacionais

- Página de configurações adicionada à interface administrativa com separação entre preferências do usuário logado e futuras configurações gerais do servidor.
- Preferências de idioma e tema passaram a ser persistidas no servidor por usuário, com português (Brasil)/inglês e tema claro/escuro/sistema.
- Infraestrutura inicial de internacionalização implementada com tradução da interface administrativa para inglês.
- Tema claro/escuro/sistema passou a ser aplicado imediatamente à interface.
- Listagem de dispositivos passou a permitir filtros por texto, status e sistema operacional; listagem de códigos passou a exibir inicialmente apenas códigos ativos e permitir consultar demais status.
- Migração `000003_user_settings.sql`, endpoints de preferências, contrato OpenAPI e testes automatizados implementados e validados.
- Fluxo real validado no navegador: interface em português por padrão, troca imediata para inglês, persistência das preferências no servidor e aplicação dos temas claro e sistema.
- Instaladores Windows 0.1.11 gerados para servidor e agente; ambos os MSIs passaram pela validação ICE, os hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.11` e o manifesto de atualização do agente foi assinado com o SHA-256 do MSI correspondente.

## 2026-12-08 — Inventário e monitoramento básico de agentes Windows

- Protocolo agente-servidor estendido com relatórios de inventário e métricas.
- Agente Windows passou a coletar CPU, memória, tempo de atividade, discos fixos, interfaces/endereços de rede e taxas de tráfego.
- Servidor passou a persistir inventário atual e amostras recentes de métricas no SQLite, com retenção inicial de 24 horas, limite de 2880 amostras por dispositivo e limitação mínima de frequência contra abuso/crescimento excessivo.
- Endpoint de detalhes do dispositivo implementado e documentado no contrato OpenAPI.
- Interface administrativa passou a ter página de detalhes com sistema, inventário, CPU, memória, rede, gráficos de amostras, discos e interfaces.
- Telemetria passou a ser habilitada imediatamente após aprovação de dispositivo conectado, mantendo dispositivos pendentes sem inventário ou métricas; o primeiro inventário persistido passou a ser registrado em auditoria.
- Testes automatizados de coleta Windows, pipeline WebSocket/persistência e endpoint de detalhes executados com sucesso; testes Go completos, `go vet`, build de produção do frontend e validação ponta a ponta com servidor/agente Windows reais também concluídos. Instaladores 0.1.12 gerados com hashes e manifesto de atualização assinado validados.

## 2026-12-08 — Atualização automática opcional de agentes

- Página de configurações da interface administrativa passou a incluir a opção global `Atualização automática dos agentes`, desativada por padrão em novas instalações e instalações atualizadas sem preferência gravada.
- Endpoints administrativos `GET/PUT /api/v1/server-settings` implementados e documentados no contrato OpenAPI 0.1.13.
- Servidor passou a enviar automaticamente o comando assinado de atualização sempre que um agente Windows aprovado, compatível e desatualizado se conectar com a opção ativada, ou quando um agente já conectado é aprovado; dispositivos pendentes, plataformas sem pacote e agentes incompatíveis ou já atualizados continuam ignorados.
- Alterações da configuração e envios/falhas de entrega automática passaram a ser registrados em auditoria.
- Testes automatizados cobriram o padrão desativado, persistência da configuração, recebimento do comando automaticamente em uma conexão WebSocket real de agente desatualizado e envio imediato na aprovação de agente já conectado; testes Go completos, `go vet`, typecheck/build do frontend e validação do contrato OpenAPI executados com sucesso.
- Instaladores Windows 0.1.13 gerados para servidor e agente; os hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.13` e o manifesto Ed25519 do pacote de atualização foi verificado com a chave pública local de release.

## 2026-12-08 — Navegadores confiáveis para dispensa de MFA por 30 dias

- Tela de login passou a oferecer a opção **Confiar neste navegador por 30 dias**, com orientação para não usar em dispositivos compartilhados.
- Backend passou a emitir cookie `dmc_trusted_browser` `HttpOnly`/`SameSite=Lax` somente após senha e código TOTP válidos com a opção marcada.
- Tokens confiáveis passaram a ser opacos, aleatórios com 256 bits de entropia, vinculados ao usuário, válidos por 30 dias e persistidos apenas como SHA-256 na migração `000005_trusted_browsers.sql`.
- Login passou a dispensar `totp_code` somente quando o navegador envia token confiável válido para o mesmo usuário; senha continua obrigatória, tokens expirados são rejeitados/removidos e criação/uso do método são auditados.
- Contrato OpenAPI foi atualizado para 0.1.15, junto dos runbooks operacionais e da especificação técnica de autenticação.
- Testes automatizados cobriram emissão somente após MFA válido, hash do token, dispensa de MFA no navegador confiável, rejeição de senha incorreta, vínculo por usuário e expiração; suíte Go completa, `go vet`, typecheck/build TypeScript/Vite e parsing do OpenAPI executados com sucesso.
- Instaladores Windows 0.1.15 gerados para servidor e agente; os hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.15` e o manifesto do pacote de atualização apontou versão, tamanho e SHA-256 correspondentes ao MSI do agente.

## 2026-12-09 — Terminal Windows em contexto SYSTEM ou usuário informado

- Shells remotos e comandos executados como SYSTEM passaram a localizar o executável real do Desktop App Installer/winget em `C:\Program Files\WindowsApps` e as dependências MSIX protegidas do pacote, sem importar PATH controlado por usuários comuns para um processo privilegiado.
- O terminal remoto Windows passou a permitir seleção explícita entre contexto SYSTEM e contexto de usuário informado pelo operador, mantendo o modo SYSTEM disponível em agentes 0.1.14+ e exigindo agente 0.1.17+ para o modo usuário.
- No modo usuário, o agente passou a normalizar conta local, `DOMÍNIO\usuário` e UPN, autenticar com `LogonUser`, carregar perfil/ambiente da conta, expandir referências como `%USERPROFILE%` e criar shell/ConPTY alinhados ao token do usuário.
- A senha de terminal passou a ser credencial efêmera enviada somente no primeiro frame WebSocket `open`; query string, persistência e auditoria de senha foram proibidas por implementação e contrato, com cópias gerenciadas zeradas após o uso no servidor e no agente.
- A auditoria passou a registrar contexto e usuário-alvo da sessão sem registrar senha; testes automatizados cobriram normalização/rejeição de credenciais, expansão de ambiente, zeragem de senhas, resolução do winget, pipeline servidor-agente e comportamento real de ConPTY no Windows.
- Suíte Go completa, `go vet`, testes Windows reais de terminal/comandos, typecheck e build TypeScript/Vite de produção executados com sucesso.

## 2026-12-09 — Console administrativo redesenhado e instaladores 0.1.17

- A interface administrativa foi redesenhada como console de operações profissional, com barra lateral fixa por seções, ícones próprios, breadcrumb, sistema de design unificado, tabelas densas, cartões de KPI, filtros compactos e páginas de autenticação/dispositivos/códigos/auditoria/configurações/backup revisadas.
- Instaladores Windows 0.1.17 gerados para servidor e agente; artefatos anteriores foram movidos automaticamente para `dist/versoes-anteriores/`.
- Ambos os MSIs passaram pela validação ICE do Windows Installer; hashes SHA-256 conferiram com os arquivos `.sha256`; `dmc-server.exe -version` e `dmc-agent.exe --version` retornaram `0.1.17`.
- O pacote de atualização do agente 0.1.17 foi embutido no servidor e seu manifesto Ed25519 foi verificado com a chave pública local de release, incluindo correspondência de versão, nome, tamanho e SHA-256 do MSI.

## 2026-12-09 — Fonte winget operacional em sessões remotas criadas por serviço

- O agente Windows passou a preparar um launcher winget não empacotado, versionado pelo pacote do Desktop App Installer, em área controlada da instalação do agente.
- Shells e comandos remotos passaram a colocar esse launcher antes dos aliases MSIX por usuário no PATH, fazendo o winget manter o índice da fonte como arquivo local em vez de depender de implantação MSIX por usuário em sessões criadas por serviços.
- Testes automatizados cobriram seleção de arquivos essenciais, cópia controlada, validação e ativação atômica do cache, remoção de versões antigas, precedência do launcher no PATH e preparação a partir da instalação real do winget no Windows.
- Verificação instrumental no Windows confirmou que o binário copiado executa sem identidade de pacote e que `winget search`/`winget upgrade` passam a obter o índice em arquivo local; a documentação técnica, decisões e runbooks foram atualizados com a limitação e a solução.
- Instaladores Windows 0.1.18 gerados para servidor e agente; os hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.18` e o manifesto Ed25519 do pacote de atualização foi verificado com a chave pública local de release, incluindo correspondência de versão, nome, tamanho e SHA-256 do MSI.

## 2026-12-09 — Licenciamento inicial ponta a ponta

- `packages/licensing/` passou a implementar o formato compartilhado de licenças JWS/JWT compactas Ed25519/EdDSA, com validação de assinatura, estrutura, audience, tempo, `kid`, renovação alvo de 24 horas, tolerância offline de 30 dias e comparação anti-rollback por `license_version`.
- O primeiro `portal-api` foi implementado com PostgreSQL/migrações, contas comerciais com Argon2id, sessões em cookie HttpOnly/CSRF, MFA TOTP, códigos de ativação, ativação pública de instalações por prova de posse Ed25519, concessão da franquia gratuita de cinco dispositivos a uma única instalação ativa por conta, emissão e renovação de licenças e auditoria comercial inicial.
- O servidor DMC passou a gerar/preservar identidade Ed25519 de instalação, ativar-se no portal por código, validar tokens antes de persisti-los, revalidar o token armazenado antes de liberar capacidade, renovar manual/automaticamente a cada 24 horas quando devido, aplicar tolerância offline de até 30 dias e bloquear aprovações sem licença ativa ou sem capacidade.
- A interface administrativa ganhou a página **Licenciamento**, com ativação, estado operacional, validade/tolerância, última validação/renovação, último erro e capacidade usada/disponível.
- Os contratos `contracts/openapi/dmc-server-v1.yaml` e `contracts/openapi/portal-api-v1.yaml` passaram a documentar o fluxo implementado; o runbook `docs/runbooks/portal-api-desenvolvimento.md` registra execução, chaves e validação ponta a ponta em desenvolvimento.
- Testes automatizados cobriram emissão/verificação de tokens, expiração e anti-rollback, fluxo do portal com MFA, rejeição de segunda instalação gratuita, ativação/renovação no servidor DMC, erro de renovação preservando estado válido e bloqueio por capacidade; suíte Go completa e build TypeScript/Vite de produção passaram.

## 2026-12-09 — Artefatos mínimos Linux/Docker do portal-api

- `apps/portal-api/Dockerfile` criado como imagem multiestágio: compilação Go estática para Linux, runtime Alpine enxuto, certificados/fuso horário e execução como usuário não-root.
- `infra/portal/docker/docker-compose.yml` criado com PostgreSQL 16 persistente, healthchecks, `portal-api`, Caddy como reverse proxy, volumes nomeados, logs rotacionados e chave privada de licenciamento montada como Docker secret fora da imagem.
- Modelo operacional `.env.example`, `Caddyfile` de laboratório HTTP na porta 80 e unidade systemd `anducore-portal.service` adicionados para inicialização automática da stack em VM Ubuntu.
- `dmc-license-keygen` passou a permitir gravar chave privada/pública diretamente em arquivos novos, com permissão restrita para a privada e proteção contra sobrescrita acidental.
- Runbook do portal ampliado com layout recomendado `/opt/anducore-dmc` + `/opt/anducore-portal`, instalação do Docker em Ubuntu 24.04, geração de segredos, configuração, verificação, firewall, systemd e operação/atualização.
- Compilação Linux `CGO_ENABLED=0` do portal-api validada; testes Go do portal, núcleo de licenciamento e ferramenta de chave passaram; estrutura YAML do Compose e caminho de healthcheck foram verificados estaticamente.
- A implantação foi validada em VM Ubuntu Server 24.04 LTS do laboratório: Docker/Compose instalados, imagem construída, PostgreSQL/portal-api/Caddy executando com containers saudáveis, chave privada legível somente pelo UID/GID fixo do serviço, firewall ativo, systemd habilitado e `/api/v1/health`/`/api/v1/licensing/public-key` acessíveis pela rede do laboratório pela porta 80.

## 2026-12-10 — Recuperação real de ativação e validação operacional do licenciamento 0.1.20

- A validação temporal de licenças passou a tolerar diferença de relógio de até dois minutos entre portal e servidor DMC, preservando rejeição de tokens futuros/expirados além dessa margem e a exigência operacional de relógio sincronizado.
- O portal passou a vincular instalações ao código de ativação usado e a tratar repetição da ativação pela mesma identidade Ed25519 como recuperação/reativação: a prova de posse continua obrigatória, a credencial de renovação é rotacionada, a credencial anterior é invalidada e uma nova versão monotônica da licença é emitida sem criar segunda instalação ou conceder capacidade adicional.
- A migração PostgreSQL `000002_installation_activation_code.sql` foi aplicada na VM Ubuntu do laboratório, e a instalação criada antes da migração foi vinculada manualmente ao código que já a havia ativado.
- Instaladores Windows 0.1.20 gerados para servidor e agente; hashes SHA-256 conferiram com os arquivos `.sha256`, os binários retornaram `0.1.20` e o manifesto do pacote de atualização apontou versão, tamanho e SHA-256 correspondentes ao MSI do agente.
- No laboratório real, o servidor DMC 0.1.20 repetiu a ativação da mesma instalação com o código original, persistiu a nova credencial/licença, exibiu estado válido e renovações manuais incrementaram a versão da licença a cada renovação.
- Um sexto dispositivo instalado permaneceu pendente e sua aprovação foi bloqueada com capacidade licenciada esgotada, confirmando a aplicação do limite de cinco dispositivos da franquia gratuita.
- A atualização automática dos agentes para a versão 0.1.20 foi validada no laboratório.

## 2026-12-10 — Portal-web mínimo operacional e integrado à implantação Docker

- `apps/portal-web/` criado como workspace React/Vite/TypeScript/Tailwind com cadastro de conta, login/logout, configuração e verificação de MFA TOTP por QR Code/segredo, visão geral da conta, emissão/cópia única e listagem de códigos de ativação e visualização de instalações/licenças.
- O portal-api ganhou `GET /api/v1/installations`, com implementação em memória e PostgreSQL, documentação OpenAPI e teste automatizado cobrindo licença mais recente, ausência de hash de credencial e exigência de sessão.
- A implantação Docker passou a construir a imagem `anducore/portal-web` com os assets estáticos do frontend; o Caddy serve a SPA na raiz, faz reverse proxy de `/api/*` para o portal-api, aplica cache imutável em `/assets/` e `Cache-Control: no-cache` no HTML.
- O build de produção TypeScript/Vite passou localmente e dentro do Docker build na VM Ubuntu; testes Go do portal e typecheck dos workspaces passaram.
- Na VM do laboratório, portal-api/Caddy `0.1.21` ficaram saudáveis e a raiz HTTP passou a servir o portal-web. Fluxo real validado no navegador: criação de conta descartável, login, configuração MFA, acesso à visão geral, geração/cópia de código, listagem do código emitido e exibição de uma instalação ativada com plano/limite/licença.

## 2026-12-10 — Ciclo de vida de contas e instalações validado no portal 0.1.22

- O portal-api passou a emitir tokens de uso único para confirmação de e-mail e recuperação de senha, com invalidação de tokens anteriores, resposta indistinguível para e-mail inexistente, consumo atômico, atualização de senha e invalidação das sessões antigas.
- A emissão de códigos de ativação e as ações sobre instalações passaram a exigir e-mail confirmado; revogação e migração passaram a exigir sessão verificada por MFA, novo código TOTP e confirmação textual `REVOGAR`/`MIGRAR`.
- Revogação manual de instalação foi implementada com bloqueio de renovação e revogação das licenças ativas. Migração controlada foi implementada com revogação da instalação atual e geração de código de uso único válido por uma hora; a reativação da identidade restaurada rotaciona a credencial e incrementa a versão da licença.
- O portal-web ganhou telas de confirmação de e-mail, recuperação de senha, aviso/reenvio de confirmação pendente e formulários confirmados de revogação/migração.
- A abstração de e-mail transacional passou a suportar `disabled`, `log` restrito a laboratório e Postmark por token direto ou arquivo protegido; o Compose do portal documenta e monta o secret opcional do Postmark.
- A migração PostgreSQL `000003_account_security_tokens.sql` foi aplicada na VM Ubuntu do laboratório com portal-api/portal-web `0.1.22` saudáveis.
- Validação real no navegador e na API do laboratório confirmou: bloqueio de emissão antes da confirmação de e-mail, confirmação por link, emissão de código após confirmação, ativação PostgreSQL de instalação de teste, renovação antes da revogação, revogação com erro `installation_revoked` na renovação, migração com exibição única do código, reativação da mesma identidade com credencial rotacionada e versão incrementada, recuperação de senha com invalidação da sessão antiga, consumo único do token e login somente com a nova senha+MFA.

## 2026-12-10 — Portal-web reestruturado como vitrine comercial e área do cliente

- O portal-web ganhou uma homepage comercial em ciano/branco com visual ilustrado do produto, navegação pública responsiva, rodapé estruturado, cartões de capacidades, etapas de uso e chamadas para criação de conta.
- As páginas públicas de segurança/LGPD, evolução do produto, suporte, sobre nós, central de ajuda e planos/preços foram criadas com conteúdo editorial inicial/placeholder, mas já na estrutura definitiva esperada para futuras implementações.
- A área autenticada foi separada sob `#/conta`, preservando visão geral, códigos de ativação e instalações; os atalhos antigos `#/codigos` e `#/instalacoes` foram canonicalizados sem quebrar links existentes.
- A página autenticada `#/conta/downloads` foi criada como destino estrutural para instaladores de servidor/agentes, canais de versão, hashes/assinaturas e instruções de verificação.
- As telas de login, cadastro, MFA, recuperação de senha e confirmação de e-mail foram integradas ao site público em um palco visual escuro; os links de e-mail `#/confirmar-email` e `#/recuperar-senha` continuaram compatíveis com token preservado.
- A área do cliente ganhou seletor claro/escuro/sistema com preferência persistente e sincronização entre componentes; a validação visual confirmou alternância dinâmica entre tema claro e escuro.
- Typecheck e build TypeScript/Vite do portal passaram; a estrutura foi validada no navegador local em páginas públicas, autenticação, conta, downloads, tema claro/escuro e aliases de rotas.
- A versão `0.1.23` foi implantada na VM Ubuntu do laboratório com portal-api/portal-web `0.1.23` saudáveis; healthcheck, HTML, asset versionado e API responderam corretamente pelo Caddy.
- A validação final em navegador headless confirmou as páginas públicas `#/`, `#/seguranca`, `#/evolucao`, `#/suporte`, `#/sobre`, `#/ajuda` e `#/planos`, telas de autenticação, redirecionamento de rotas autenticadas para login, preservação de token em `#/confirmar-email`, aliases autenticados, navegação responsiva desktop/mobile e alternância persistente claro/escuro na área da conta.

## 2026-12-10 — Downloads autenticados de artefatos operacionais no portal 0.1.24

- O portal-api passou a publicar catálogo autenticado de artefatos a partir de `manifest.json` e diretório `files/` montados somente leitura, com validação de esquema, metadados obrigatórios, identificadores seguros, ausência de traversal, arquivos regulares, tamanho e SHA-256 antes de disponibilizar o catálogo.
- Foram implementados `GET /api/v1/downloads` e `GET /api/v1/downloads/{artifactID}/file` com sessão MFA obrigatória, ocultação de caminhos internos, `Content-Disposition`, tipo de conteúdo, tamanho, `X-Checksum-Sha256` e auditoria de downloads; o contrato OpenAPI foi atualizado para `0.1.24`.
- A ferramenta `tools/release/export-portal-artifacts.ps1` passou a exportar os MSIs versionados de servidor e agente Windows para a estrutura operacional `manifest.json` + `files/`, validando consistência de versão, nome, tamanho e hash.
- A página `#/conta/downloads` passou a listar os artefatos reais publicados, agrupar metadados de versão/canal/plataforma, exibir SHA-256 copiável, comando de verificação, instruções seguras de instalação e links funcionais de download autenticado.
- A configuração `artifacts_dir`/`PORTAL_ARTIFACTS_DIR` e a montagem `/artifacts:ro` foram integradas ao exemplo de configuração, Docker Compose e runbook operacional; timeouts foram ajustados para não interromper downloads grandes.
- Testes Go cobriram manifesto ausente/válido/inválido, traversal, arquivo divergente, listagem autenticada, download com cabeçalhos e hash, artefato inexistente e exigência de autenticação; suíte Go completa, vet, typecheck e builds de produção passaram.
- Na VM Ubuntu do laboratório, portal-api/portal-web `0.1.24` foram implantados saudáveis com os instaladores Windows `0.1.20`; a listagem exigiu autenticação, o navegador autenticado exibiu os dois artefatos e ambos os downloads retornaram HTTP 200 com nome, tipo, tamanho e SHA-256 exatamente correspondentes aos arquivos baixados.

## 2026-12-10 — Conteúdo editorial comercial validado no portal 0.1.25

- As páginas públicas do portal deixaram o estado de placeholder estrutural e passaram a apresentar conteúdo editorial MVP transparente e comercialmente apresentável: capacidades atuais, segurança/LGPD, evolução de versões, suporte, institucional, ajuda operacional e regras de capacidade/planos.
- A homepage passou a explicar o estágio beta/laboratorial do produto sem inventar preços, contatos, manuais completos ou recursos ainda não implementados.
- Metadados públicos do HTML foram ajustados para a identidade Anducore DMC; a página `#/evolucao` passou a registrar a versão `0.1.25` conforme a regra permanente de evolução pública.
- A implementação revelou e corrigiu um problema real de responsividade: grades passaram a declarar fallback de uma coluna e trilhas redutíveis, eliminando overflow/corte em telas móveis estreitas.
- Typecheck, builds TypeScript/Vite e testes/validações Go passaram; as imagens `anducore/portal-api:0.1.25` e `anducore/portal-web:0.1.25` foram construídas na VM Ubuntu do laboratório.
- A versão `0.1.25` foi implantada no laboratório em modo HTTP deliberado; healthcheck retornou `0.1.25` e os containers portal-api/portal-web/PostgreSQL ficaram saudáveis.
- A validação final em navegador headless confirmou todas as sete páginas públicas em viewport desktop de 1440 px e móvel de 390 px, com conteúdo esperado presente, `h1` correto, nenhum overflow horizontal e nenhum elemento ultrapassando a viewport.

## 2026-12-10 — Portal laboratorial acessível externamente por porta controlada

- O endereço `http://portal.anducore.com:8081` foi validado como acesso externo temporário do portal de laboratório, com encaminhamento TCP `8081` do roteador para a porta interna `80` da VM Ubuntu.
- Verificadores independentes fora da rede local retornaram HTTP 200 para a homepage e para `/api/v1/health`, confirmando que o acesso não depende de NAT loopback.
- O portal foi configurado com `PORTAL_PUBLIC_URL` e `PORTAL_ISSUER` contendo a porta externa, e um fluxo real de recuperação de senha confirmou que os links gerados passaram a usar `http://portal.anducore.com:8081/#/...`.
- O modo foi documentado como exclusivamente laboratorial e não criptografado, devendo usar somente contas e dados de teste até a futura implantação de produção com HTTPS.

## 2026-12-12 — Portal migrado para VPS Oracle Cloud ARM64 com HTTPS e e-mail real

- O portal `0.1.26` foi implantado em VPS Oracle Cloud ARM64 Ubuntu 24.04, com imagens Docker construídas nativamente para ARM64, PostgreSQL 16, Caddy e inicialização automática por systemd.
- O banco do laboratório foi migrado preservando contas, instalações, licenças e a chave privada de assinatura de licenças; a contagem restaurada confirmou 4 contas, 5 instalações e 12 licenças, e o login com uma conta anterior à migração foi validado pelo usuário.
- `portal.anducore.com` passou a responder em `https://portal.anducore.com` com certificado Let's Encrypt emitido automaticamente, redirecionamento HTTP→HTTPS, cookies seguros e healthcheck externo retornando `0.1.26`.
- As regras de rede da Oracle foram corrigidas e validadas externamente nas portas 80/443; a rede interna dos containers Docker também foi validada antes da construção das imagens.
- Os artefatos de download foram copiados para a VPS e conferidos por SHA-256; o catálogo continua exigindo autenticação, retornando `401` para acesso anônimo.
- SMTP real foi configurado com a caixa Titan `support@anducore.com` em `smtp.titan.email:587` STARTTLS, com senha fora do `.env` em arquivo protegido; o fluxo real de confirmação de e-mail foi recebido, clicado e confirmado pelo usuário.
- O DNS do domínio foi corrigido para manter um único registro SPF compatível com Titan, permitindo aceitação do remetente pelo provedor.
- O portal laboratorial doméstico `http://portal.anducore.com:8081` passou a ser considerado legado e candidato a desativação, não devendo ser reutilizado como caminho de acesso externo.

## 2026-12-12 — Domínio raiz e www redirecionados com HTTPS para o portal canônico

- O DNS de `anducore.com` foi consolidado exclusivamente na VPS Oracle `<IP-da-VPS-antiga>`; `www.anducore.com` permaneceu como alias/CNAME do domínio raiz.
- O Caddy passou a atender `portal.anducore.com`, `anducore.com` e `www.anducore.com`, mantendo `https://portal.anducore.com` como host canônico da aplicação.
- Certificados Let's Encrypt válidos foram emitidos automaticamente para o domínio raiz e para `www`; o certificado do subdomínio canônico já existente continuou operando.
- Acessos HTTP/HTTPS a `anducore.com` e `www.anducore.com` passaram a redirecionar permanentemente para `https://portal.anducore.com`, terminando em HTTP 200 na aplicação.

## 2026-12-13 — Backups automatizados criptografados do portal validados em produção

- O serviço `portal-backup` foi implementado em `infra/portal/backups/` e implantado na VPS Oracle: backup do PostgreSQL por `pg_dump` customizado na inicialização e no início de cada hora UTC, criptografado imediatamente com age antes de persistir, sem nenhum dump em texto claro em repouso.
- A criptografia usa par de chaves age híbrido pós-quântico gerado uma única vez: somente a chave pública permanece no servidor e a privada foi transferida exclusivamente para a estação do operador, sendo removida da VPS; um invasor com acesso ao servidor não consegue descriptografar os backups.
- A retenção local é reconciliada automaticamente (48 horas para horários, 31 dias para diários) e a execução das 00:00 UTC é o backup diário destinado à cópia externa via rclone com retenção própria, cuja mecânica de cópia/reconciliação foi validada.
- O monitoramento de falhas registra status JSON por execução, marca o container como não saudável após 26 horas sem sucesso e dispara alerta operacional por e-mail SMTP/webhook; o canal de e-mail foi validado com envio real pela caixa Titan.
- A evidência de restauração funcional exigida para beta foi produzida: backup real das 17:00 UTC de 2026-12-13 foi descriptografado e restaurado em banco de teste `portal_restore_test`, com as 11 tabelas do schema público recriadas e contagens de linhas idênticas à produção em todas elas (5 contas, 5 instalações, 18 licenças, eventos de billing e auditoria); o banco de teste e a chave privada temporária foram removidos após a validação.
- A cópia externa diária foi definida para a fase beta como envio do backup criptografado por e-mail para `support@anducore.com` (decisão do operador de não investir em armazenamento dedicado durante o beta), validada com mensagem real aceita pelo Titan e integridade do anexo confirmada por SHA-256; o transporte é seguro porque o backup já sai do servidor cifrado com age. A migração para object storage dedicado via rclone fica prevista para a produção formal ou para quando o banco superar o limite de 15 MB de e-mail, o que ocorrer primeiro; o limite é enforced com falha e alerta explícitos. Com isso o bloqueador de backups da seção 16.1 do portal fica satisfeito para a fase beta, restando KMS/HSM, monitoramento abrangente e provisionamento reproduzível Ansible.

## 2026-12-13 — Monitoramento operacional e alertas do portal validados em produção

- O serviço `portal-monitor` foi implementado em `infra/portal/monitoring/` e implantado na VPS Oracle, executando rodadas de verificação na inicialização e a cada 15 minutos.
- As 8 verificações cobrem o requisito 16.1.3 do portal: saúde dos containers, health interno da aplicação, health externo pelo caminho público HTTPS/Caddy, consulta real ao PostgreSQL, espaço em disco, validade/expiração do certificado TLS, frescor do último backup bem-sucedido e erros operacionais (e-mail, webhooks, billing) nos logs do portal-api.
- Os alertas são enviados por e-mail/webhook somente na transição para falha, com mensagem de recuperação e lembretes limitados a um a cada 6 horas, evitando silêncio e spam; o estado consolidado fica persistido em JSON inspecionável.
- A validação confirmou as 8 verificações passando em produção e a cadeia completa de alerta: falha simulada de endpoint externo em estado isolado gerou e-mail real de alerta entregue pelo Titan.
- Restam como bloqueadores de beta: KMS/HSM da chave de licenciamento, provisionamento reproduzível Ansible e higiene do endpoint laboratorial legado.

## 2026-12-13 — Provisionamento reproduzível Ansible validado e endpoint legado higienizado

- O provisionamento da VPS do portal foi versionado em `infra/portal/ansible/` como playbook idempotente que cobre pacotes, Docker, firewall, diretórios, sincronização do repositório, compose, systemd e subida dos serviços, sem jamais sobrescrever `.env` ou segredos e com modelo de segredos por Ansible Vault.
- A validação em produção convergiu a VPS real sem indisponibilidade (health 200) e a segunda execução reportou zero mudanças, comprovando idempotência; o processo ainda revelou e corrigiu desvios reais na fonte apt do Docker e na nomenclatura de arquitetura ARM64.
- A higiene do endpoint laboratorial legado foi verificada: VM desligada, DNS consolidado exclusivamente na VPS e IP residencial sem resposta externa nas portas 8081/80; a remoção da regra de port forwarding no roteador doméstico ficou registrada como pendência operacional do operador.
- Resta como bloqueador estrito de beta apenas o KMS/HSM da chave de licenciamento, cuja decisão de arquitetura está pendente porque o AWS KMS não suporta Ed25519; cópia de backups por object storage e KMS/HSM são exigências de produção formal.

## 2026-12-13 — Bloqueadores do beta externo integralmente resolvidos ou adiados por decisão formal

- O responsável decidiu adiar a exigência de KMS/HSM durante o beta fechado, mantendo a chave de licenciamento em arquivo protegido com controles compensatórios implementados e verificados: permissões restritas, SSH somente por chave pública, criptografia de volume OCI, cópia offline do operador com hash verificado e validade técnica curta dos tokens. A migração para solução robusta ficou registrada como obrigatória antes da produção formal.
- O `portal-monitor` ganhou a verificação de integridade dos segredos (SHA-256/modo/dono contra linha de base a cada 15 minutos), com detecção de divergência testada e as 9 verificações passando em produção.
- O operador removeu a regra de port forwarding 8081 do roteador doméstico e o fechamento foi confirmado externamente a partir da VPS, concluindo integralmente a higiene do ambiente.
- Com este marco, os cinco requisitos operacionais da seção 16.1 do portal estão atendidos ou formalmente adiados com decisão documentada: backups, monitoramento/alertas, provisionamento reproduzível, higiene do ambiente e proteção da chave de licenciamento.

## 2026-12-13 — Inventário operacional consolidado e monitoramento antecipado da VPS na 0.1.44

- O inventário Windows passou a corrigir builds 22000+ reportados como Windows 10 para Windows 11, com rótulos simplificados de sistema operacional e validação ponta a ponta de IPv4/IPv6 por interface.
- A interface administrativa ganhou filtros diretos nos cartões da Visão Geral, indicadores de status com contraste reforçado e diálogos próprios no lugar de popups nativos do navegador.
- O serviço Windows do agente passou a receber DACL explícita no MSI, preservando controle de SYSTEM/administradores e restringindo usuários comuns à consulta; a proteção equivalente no Linux por systemd/LSM foi documentada.
- O `portal-monitor` foi ampliado com CPU média, memória efetiva, tamanho/crescimento do PostgreSQL, histórico persistente, médias móveis antecipadas e projeção linear de esgotamento de disco, mantendo alertas por transição e validação por arneses instrumentados.
- Os quatro artefatos 0.1.44 foram gerados, conferidos por SHA-256/tamanho e publicados no catálogo operacional da VPS; o monitor atualizado foi implantado e validado em produção.

## 2026-12-13 — Conta local, recuperação e implantação facilitada na 0.2.0

- O servidor DMC passou a permitir edição de perfil/e-mail opcional e alteração da própria senha com verificação da senha atual, preservando somente a sessão corrente e revogando demais sessões/navegadores confiáveis.
- A recuperação de senha local foi implementada com tokens aleatórios armazenados somente como SHA-256, expiração de 30 minutos, uso único, invalidação de tokens anteriores, resposta anti-enumeração e revogação global de sessões após a redefinição; o envio usa SMTP/log quando configurado e permanece indisponível de forma explícita quando não há entrega operacional.
- A página de implantação passou a baixar pacotes autenticados de agentes hospedados no próprio servidor e a gerar CMD Windows pré-configurado com download local, validação SHA-256 e instalação silenciosa; a geração é auditada sem registrar o código em claro.
- Códigos de ativação criados a partir desta versão mantêm hash para verificação e cópia reversível cifrada com XChaCha20-Poly1305; administradores podem exibi-los novamente mediante senha atual, MFA quando habilitado e auditoria, enquanto códigos criados antes da migração permanecem irrecuperáveis.
- A interface administrativa ganhou arquitetura inicial de internacionalização com detecção de idioma antes do login, preferência persistente de idioma/tema e catálogo inglês progressivo.

## 2026-12-14 — Catálogo 0.2.0 publicado e portal de produção atualizado

- Os quatro artefatos 0.2.0 foram transferidos para a VPS Oracle em pacote com SHA-256 `eb9f35b0d11c91fd39dda69dffe0fd0f1717d2461ed6bc5bf616b8a07501a7a4`, copiados com permissões `root:10001` modo `0640`, conferidos por presença/tamanho/hash antes da ativação e publicados por rename atômico do manifesto; o catálogo anterior foi preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.0-20261214T091424Z`.
- O container `anducore-portal-api` confirmou leitura do manifesto e dos quatro artefatos; seleção machine-to-machine com credencial temporária controlada retornou `server-windows-x64-0-2-0` na versão 0.2.0 e um download integral do MSI pelo HTTPS público produziu exatamente o SHA-256 publicado `10b0763154675a4ba94f0d961080d92fb8e66bc251d3b79ca8f5ff20e376319a` com `33071104` bytes. A credencial temporária foi removida e acesso anônimo ao endpoint continuou retornando HTTP 401.
- A cópia operacional do repositório na VPS foi atualizada para o commit `ae85541900627eeefa3d05e67525e9db7763106c` por `git archive` com SHA-256 `5bbb8874a7672b02ac452257ae418e72ac21a4227e316ef74fd58e679ebf0c5b`, preservando backup em `/opt/anducore-dmc-backup-pre-0.2.0-20261214T091835Z`; Compose, Caddyfile e unidade systemd foram reinstalados a partir da fonte sincronizada.
- O portal de produção foi atualizado de 0.1.31 para 0.2.0 com imagens ARM64 construídas nativamente na VPS. Containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` passaram a executar imagens `0.2.0`; PostgreSQL permaneceu saudável, as migrações até `000004_billing.sql` estão aplicadas e o health interno/externo responde `{"status":"ok","version":"0.2.0"}`.
- A subida recriou o `portal-backup`, que executou backup imediato criptografado com sucesso (`portal-20261214T092046Z.pgdump.age`, 45630 bytes), e o `portal-monitor`, cuja rodada manual posterior marcou todas as verificações como `ok`, incluindo containers, health externo, TLS, PostgreSQL, backup, segredos, erros de aplicação e tendências em aquecimento/estado íntegro.
- A página pública `https://portal.anducore.com/#/evolucao` foi validada em navegador exibindo a versão 0.2.0 no topo; HTTPS respondeu HTTP 200 com verificação TLS válida, e logs recentes de `portal-api`/Caddy não apresentaram erros.

## 2026-12-14 — Correção 0.2.1 publicada para ativação inicial do beta

- O build operacional do servidor Windows passou a embutir a chave pública Ed25519 do portal de licenciamento como fallback quando `license_public_key` está vazio, eliminando a configuração manual antes da primeira ativação em novas instalações beta; instalações 0.2.0 já afetadas possuem workaround documentado ou upgrade manual pelo MSI 0.2.1.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.1 foram gerados e validados estaticamente: MSIs com `ProductVersion=0.2.1`, executável do servidor reportando `0.2.1` e contendo a chave operacional, DEBs com estrutura/permissões esperadas e manifestos Ed25519 de atualização verificados criptograficamente por assinatura, tamanho e SHA-256.
- Os quatro artefatos foram exportados e publicados no catálogo operacional da VPS por cópia no lugar com validação de presença/tamanho/hash antes do rename atômico do manifesto; o pacote transferido teve SHA-256 `df28a35b7489e3f8d6f5af19aa208193513522c10e0111a89050be74f05b0233` e o catálogo anterior ficou preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.1-20261214T120807Z`.
- A seleção machine-to-machine retornou `server-windows-x64-0-2-1` com credencial temporária controlada; um download integral pelo HTTPS público produziu exatamente o SHA-256 publicado `1dd80cc1ae42bf91ec1d7ea7201ee1f5b0aba81d9b4a2e8a7204f363ba133ca6` com `33079296` bytes. Após o deploy do portal, seleção e download parcial protegido foram revalidados, acesso anônimo continuou retornando HTTP 401 e todas as contas/credenciais temporárias foram removidas.
- A cópia operacional do repositório na VPS foi sincronizada para o commit `cd926b2822cc7272fb2209f9385be46e51039f71` com backup em `/opt/anducore-dmc-backup-pre-0.2.1-20261214T121713Z`; as imagens ARM64 `0.2.1` foram construídas nativamente e os containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` ficaram saudáveis.
- O health interno/externo passou a responder `{"status":"ok","version":"0.2.1"}`, a página pública de evolução passou a incluir a 0.2.1, o backup imediato `portal-20261214T121849Z.pgdump.age` foi concluído com sucesso e a rodada manual final do monitoramento marcou todas as 14 verificações como `ok`.

## 2026-12-14 — Explorador de arquivos ganha árvore hierárquica e exclusão recursiva confirmada em desenvolvimento

- Em desenvolvimento após a 0.2.3, ainda sem release/empacotamento, cada painel do explorador passou a exibir uma árvore hierárquica expansível de pastas com carregamento sob demanda, enquanto a listagem principal passou a mostrar somente arquivos da pasta selecionada; pastas passaram a ser navegadas, selecionadas e arrastadas pela árvore, inclusive para cópia recursiva.
- A exclusão recursiva controlada foi implementada ponta a ponta: campo `recursive` no contrato Protobuf/OpenAPI, validação de compatibilidade no servidor, remoção recursiva no agente compartilhado Windows/Linux, rejeição de raiz do filesystem e de symlink como alvo, remoção sem seguir symlinks internos, auditoria de pedido e resultado com o flag e tempo limite ampliado com erro explícito para remoções longas.
- A interface passou a exigir confirmação inequívoca para exclusão recursiva, incluindo aviso de irreversibilidade e digitação do nome exato da pasta; agentes 0.1.39–0.2.3 continuam limitados à exclusão não recursiva de arquivo, link ou diretório vazio.
- A validação executada incluiu testes unitários Go do agente e do backend, testes de utilidades/typecheck/build do frontend, suíte Go completa e validação em navegador com API simulada cobrindo bloqueio de nome incorreto, envio de `recursive=true` somente após confirmação correta, atualização da árvore após remoção e comportamento não recursivo para agente antigo.

## 2026-12-14 — Seleção múltipla Ctrl/Shift implementada no explorador em desenvolvimento

- Em continuação ao desenvolvimento pós-0.2.3, a listagem de arquivos passou a suportar seleção múltipla: Ctrl alterna arquivos individuais, Shift seleciona intervalo com âncora estável e Ctrl+Shift amplia uma seleção existente, preservando a ordem visual.
- As linhas da tabela tornaram-se focáveis e operáveis por Enter/Espaço, com indicação visual de todos os itens selecionados; a seleção é limpa ao navegar, trocar de dispositivo ou selecionar uma pasta na árvore.
- A cópia pelo botão direcional ou por arrastar/soltar passou a aceitar múltiplos arquivos selecionados, criando transferências independentes na fila persistente do servidor; validações de origem/destino e falhas parciais são reportadas sem interromper os demais itens válidos.
- A exclusão de múltiplos arquivos passou a exigir confirmação explícita com contagem e amostra dos nomes, executando remoções não recursivas sequenciais e relatando falhas parciais; renomeação em lote permanece bloqueada com orientação ao usuário.
- A validação incluiu novos testes unitários da máquina de seleção, typecheck/build do frontend e validação em navegador com API simulada: Ctrl selecionou arquivos alternados, Shift selecionou 4 itens em intervalo, a cópia em lote criou 4 transferências e a exclusão confirmada enviou 4 operações não recursivas.

## 2026-12-14 — Exclusões recursivas tornam-se persistentes, acompanháveis e canceláveis em desenvolvimento

- Em continuação ao desenvolvimento pós-0.2.3, a exclusão recursiva deixou o modelo síncrono de requisição única e passou a criar trabalhos persistentes `file_delete_jobs` no servidor, com fila/histórico em `/file-delete-jobs`, serialização por dispositivo, bloqueio de caminhos sobrepostos e reconciliação após reinício.
- O contrato agente-servidor ganhou mensagens de progresso e cancelamento de operações de arquivo; agentes Windows/Linux compartilhados passaram a remover árvores por varredura confinada com `os.Root`, emitindo contadores de entradas processadas/descobertas e verificando cancelamento cooperativamente entre entradas, sem seguir symlinks.
- O servidor passou a persistir progresso e caminho atual, distinguir `queued`/`running`/`completed`/`failed`/`cancelled`, propagar cancelamento antes ou durante a execução e tratar reinício/interrupção como resultado incerto em vez de sucesso, enviando cancelamento defensivo ao agente quando ele reconectar.
- A interface do explorador ganhou a seção “Exclusões de pastas”, com barra/percentual de progresso, contadores, caminho em processamento, estado/estágio, erro, botão de cancelamento e retorno automático do painel ao diretório pai quando a pasta aberta é removida ou parcialmente removida.
- A validação executada incluiu suíte Go completa, testes de pipeline do servidor, testes de progresso/cancelamento/persistência, testes unitários/typecheck/build do frontend e validação em navegador com API simulada mostrando progresso `2240/7000`→`2450/7000`, transição para `cancelled` após solicitação e navegação segura de `C:\arvore` de volta para `C:\`.


## 2026-12-14 — Upload e download entre navegador e agentes implementados em desenvolvimento

- Em continuação ao desenvolvimento pós-0.2.3, o explorador passou a permitir baixar um arquivo regular selecionado do agente para o computador do operador e enviar um arquivo local para a pasta remota aberta, sem exigir que a estação do operador tenha agente instalado.
- O servidor ganhou endpoints dedicados `/devices/{id}/files/download` e `/devices/{id}/files/upload`: o tráfego é mediado em chunks sequenciais de até 256 KiB sobre o canal autenticado do agente, compartilha os limites de concorrência das transferências agente-agente, não persiste conteúdo no servidor, valida tamanho/SHA-256 e registra solicitação/resultado em auditoria.
- Uploads passaram a usar escrita temporária no agente com promoção do destino somente após verificação criptográfica; downloads passaram a ser retransmitidos progressivamente com `Content-Length`, nome de arquivo seguro e retenção apenas do último chunk até a conferência do SHA-256 final informado pelo agente, impedindo conclusão válida em divergência.
- A interface ganhou ações **Baixar** e **Enviar arquivo**, barra de progresso, estado, cancelamento e histórico local em “Transferências com este navegador”; cancelar, fechar a página ou reiniciar o servidor interrompe a operação, conscientemente sem fila durável nem retomada parcial neste incremento.
- A validação executada incluiu teste Go ponta a ponta com agente real em websocket para upload/download de arquivo não vazio e arquivo vazio, suíte Go completa, testes/typecheck/build do frontend, resolução do contrato OpenAPI e validação em navegador com API simulada mostrando download concluído de `relatorio.bin` e upload concluído/atualização da listagem para `enviado-teste.bin`.

## 2026-12-14 — Transferências agente-agente ganham retomada parcial validada em desenvolvimento

- Em continuação ao desenvolvimento pós-0.2.3, transferências interrompidas entre agentes 0.2.4 ou superior passaram a preservar o arquivo temporário do destino e o progresso persistido, retomando do byte já confirmado em vez de reiniciar sempre do zero.
- O contrato Protobuf ganhou hash de retomada em leitura/escrita e controle explícito de preservação/limpeza do temporário; a migração `000015_file_transfer_resume.sql` adicionou `resume_sha256` ao histórico durável, e o pacote compartilhado `packages/protocol/resumehash` passou a implementar o encadeamento SHA-256 sensível a offset, comprimento e conteúdo de cada chunk.
- Origem e destino passaram a reler seus prefixos locais antes de aceitar uma retomada, compondo o SHA-256 completo a partir do prefixo validado; hash ausente/divergente, temporário corrompido, mudança de tamanho da origem ou agente anterior a 0.2.4 reiniciam a cópia do zero com descarte do temporário inválido.
- Cancelamentos e falhas terminais continuam descartando dados parciais; quando o destino está inalcançável no término, o servidor envia limpeza defensiva ao reconectar, inclusive para transferências enfileiradas canceladas antes da nova tentativa. Retomadas aceitas e rejeitadas passaram a ser auditadas como `device.file_transfer_resumed` e `device.file_transfer_resume_rejected`.
- A validação executada incluiu testes unitários do encadeamento e do agente, teste de integração provando continuação do prefixo validado mesmo quando o restante da origem mudou, reinício completo após temporário corrompido, limpeza de temporário terminal na reconexão, reconciliação de reinício do servidor, suíte Go completa, `go vet`, testes/typecheck/build do frontend e validação YAML/referências do OpenAPI.

## 2026-12-14 — Versão 0.2.4 empacotada com o explorador de arquivos ampliado

- A versão 0.2.4 consolidou os incrementos do explorador de arquivos desenvolvidos após a 0.2.3: árvore hierárquica, painel somente com arquivos, exclusão recursiva confirmada e persistentemente acompanhada, seleção múltipla Ctrl/Shift, upload/download navegador-agente e retomada parcial validada de transferências agente-agente.
- Instaladores Windows de servidor/agente e pacotes DEB Linux amd64/arm64 0.2.4 foram gerados; os MSIs reportam `ProductVersion=0.2.4`, `dmc-server.exe -version` responde `0.2.4` e os manifestos Ed25519 de atualização foram verificados criptograficamente com tamanho/SHA-256 dos pacotes.
- O catálogo local de artefatos do portal foi exportado com quatro entradas da versão e validado por presença, versão, tamanho e SHA-256; a página pública `#/evolucao` e o `CHANGELOG.md` registram a versão.

## 2026-12-14 — Políticas de diretórios por dispositivo implementadas em desenvolvimento

- Em desenvolvimento após a 0.2.4, o módulo de arquivos ganhou restrições de diretórios configuráveis por dispositivo, persistidas na migração `000016_device_file_policies.sql` e documentadas no contrato OpenAPI.
- Administradores podem consultar, salvar ou remover políticas por `/devices/{id}/file-policy` e pelo editor **Política** do explorador. Leitura e escrita são independentes e aceitam os modos `unrestricted`, `allowlist` ou `denylist`, com até 32 raízes absolutas por regra.
- O servidor passou a aplicar a política antes de listagens, criação/renomeação/exclusão, transferências agente-agente, cópias recursivas, exclusões recursivas persistentes e uploads/downloads navegador-agente; alterações geram `device.file_policy_updated` e bloqueios geram `device.file_access_denied` em auditoria.
- A avaliação é lexical e centralizada no servidor como barreira operacional do módulo de arquivos. O comportamento e os limites conscientes — symlinks resolvidos pelo sistema operacional e terminal/comandos fora do escopo — foram documentados na especificação técnica e no runbook, enquanto RBAC granular por caminho/dispositivo e consentimento local permanecem pendentes.
- A validação executada incluiu testes Go de CRUD, regras de caminho e enforcement com agente real em websocket, suíte Go completa, `go vet`, testes unitários/typecheck/build do frontend, parse YAML/resolução de referências do contrato OpenAPI e exercício em navegador com API simulada cobrindo abertura do editor, salvamento de `allowlist`/`denylist` e bloqueio visual ao recarregar um caminho fora da raiz permitida.

## 2026-12-14 — Usuários locais e RBAC granular de arquivos implementados em desenvolvimento

- Em desenvolvimento após a 0.2.4, o servidor ganhou administração local de usuários: administradores podem listar/criar contas `admin`/`operator`/`viewer`, editar perfil/papel/ativação, redefinir senha e redefinir MFA de outros usuários, com sessões e navegadores confiáveis revogados em desativação/reset e proteção contra rebaixar/desativar a própria conta ou remover o último administrador ativo.
- A página de configurações passou a exibir gerenciamento da conta do usuário logado e um painel administrativo de usuários locais; a navegação e as ações de dispositivos passaram a ocultar recursos ainda restritos a administradores para operator/viewer.
- A migração `000017_file_access_grants.sql` introduziu concessões de arquivos por papel/dispositivo/caminho. Administradores podem criar/remover concessões `read`/`write` para `operator`/`viewer`, com raízes absolutas opcionais; escrita implica leitura, viewer não recebe escrita e raízes vazias significam o dispositivo inteiro.
- O módulo de arquivos passou a negar por padrão operator/viewer sem concessão e a validar RBAC antes das políticas de diretório em listagens, uploads/downloads, operações, transferências agente-agente, cópias recursivas e exclusões recursivas; trabalhos persistentes são revalidados no despacho com o usuário criador, e histórico/consulta/cancelamento de transferências, cópias e exclusões ficam limitados ao próprio criador para não administradores.
- A validação executada incluiu testes Go de CRUD/enforcement das concessões com agente real em websocket, propriedade de histórico por usuário, administração de usuários, suíte do backend, testes unitários/typecheck/build do frontend, validação do contrato OpenAPI e exercício em navegador com API simulada mostrando o painel de usuários para administrador e a ausência de ações administrativas/gerenciamento para operator.

## 2026-12-14 — Fidelidade de cópia, colisões e nomes compatíveis implementados em desenvolvimento

- Em desenvolvimento após a 0.2.4, transferências de arquivos e cópias recursivas passaram a aceitar a estratégia explícita de colisão `fail`/`overwrite`/`rename`; o campo legado `overwrite` continua compatível, enquanto `rename` exige agente de destino 0.2.5 ou superior e mantém o arquivo existente escolhendo automaticamente nomes como `arquivo (1).ext`.
- O contrato agente-servidor passou a transportar data de modificação, bits POSIX de permissão e caminho final confirmado do arquivo; agentes 0.2.5+ aplicam os metadados ao temporário antes da promoção final e o servidor persiste o `target_path` final quando ele muda por renomeação de colisão.
- A preservação de permissões foi limitada conscientemente à representação compatível: Linux→Linux preserva bits POSIX, Linux→Windows preserva a aproximação de somente leitura suportada e Windows→Linux não transforma os modos artificiais `0666`/`0444` em permissões POSIX potencialmente inseguras; ACLs, proprietário/grupo, atributos estendidos, fluxos alternativos e metadados de diretórios permanecem fora do escopo.
- Cópias recursivas ganharam `incompatible_name_strategy` `skip`/`rename`: por padrão nomes inválidos continuam ignorados e contabilizados, enquanto a opção de renomeação sanitiza caracteres proibidos e protege nomes reservados do Windows; entradas que colidem apenas por maiúsculas/minúsculas são ignoradas ou renomeadas conforme a estratégia de colisão.
- A interface passou a oferecer as opções de colisão e nomes inválidos, uploads pelo navegador passaram a enviar a data de modificação local do arquivo e a resposta passou a refletir o caminho final renomeado; a validação incluiu testes Go de integração com agentes reais em websocket, testes de unidade do agente/servidor, suíte Go completa, testes/typecheck/build do frontend e exercício visual em navegador com API simulada.

## 2026-12-14 — Versão 0.2.5 empacotada com controle de acesso e fidelidade de arquivos

- A versão 0.2.5 consolidou os incrementos desenvolvidos após a 0.2.4: administração local de usuários, concessões granulares de arquivos por papel/dispositivo/caminho, políticas de diretórios por dispositivo, estratégias explícitas de colisão, preservação compatível de metadados e renomeação opcional de nomes incompatíveis em cópias recursivas.
- Instaladores Windows de servidor/agente e pacotes DEB Linux amd64/arm64 0.2.5 foram gerados; os MSIs reportam `ProductVersion=0.2.5`, `dmc-server.exe -version` responde `0.2.5` e os manifestos Ed25519 de atualização foram verificados criptograficamente com tamanho/SHA-256 dos pacotes.
- O catálogo local de artefatos do portal foi exportado com quatro entradas da versão e validado por presença, versão, tamanho e SHA-256; a página pública `#/evolucao` e o `CHANGELOG.md` registram a versão.

## 2026-12-14 — Análise visual de uso de disco implementada em desenvolvimento

- Em desenvolvimento após a 0.2.5, agentes Windows/Linux passaram a implementar varredura sob demanda de uso de disco exigindo versão mínima 0.2.6: a leitura é sequencial e somente de metadados, não segue symlinks, não lê conteúdo de arquivos, controla ritmo de I/O, honra cancelamento cooperativo e agrega erros/permissões sem interromper toda a análise.
- O contrato Protobuf ganhou mensagens de requisição, progresso, árvore agregada e resultado; o servidor passou a mediar `/devices/{id}/disk-scans` com concessão de leitura de arquivos, políticas de diretório, uma análise ativa por dispositivo, tempo limite, histórico curto em memória e auditoria de pedido/cancelamento/término.
- A árvore de resultado preserva totais medidos por diretório e agrega em `other_*` a parte omitida por profundidade, quantidade de filhos ou orçamento de visualização; o orçamento também limita o tamanho aproximado da resposta Protobuf para proteger canal e memória.
- O explorador de arquivos ganhou a ação **Uso de disco**, com início sob demanda, progresso de entradas/bytes/erros, cancelamento, treemap proporcional, drilldown visual dentro do resultado, lista de maiores itens e opção de iniciar nova análise em uma subpasta.
- A validação executada incluiu testes unitários de agregação/limite/cancelamento/orçamento no agente, integração Go com agente real em websocket concluindo uma varredura com árvore e auditoria, rejeição de agente 0.2.5, proteção contra resultado de dispositivo incorreto, suíte Go completa, testes/typecheck/build do frontend e validação YAML/referências do contrato OpenAPI.

## 2026-12-15 — Versão 0.2.6 empacotada com análise visual de uso de disco

- A versão 0.2.6 consolidou a varredura sob demanda de uso de disco implementada após a 0.2.5: agentes Windows/Linux compatíveis percorrem somente metadados, sem ler conteúdo nem seguir symlinks; o servidor aplica concessões/políticas, progresso, cancelamento, limites e retenção curta em memória; o explorador apresenta treemap proporcional e maiores consumidores de espaço.
- Instaladores Windows de servidor/agente e pacotes DEB Linux amd64/arm64 0.2.6 foram gerados; os MSIs reportam `ProductVersion=0.2.6`, `dmc-server.exe -version` responde `0.2.6`, os DEBs reportam `Version: 0.2.6` e os manifestos Ed25519 de atualização foram verificados criptograficamente com tamanho/SHA-256 dos pacotes.
- O catálogo local de artefatos do portal foi exportado com quatro entradas da versão e validado por presença, versão, tamanho e SHA-256; a página pública `#/evolucao` e o `CHANGELOG.md` registram a versão, e o pacote `portal-artifacts-0.2.6.tar.gz` foi gerado para publicação operacional.
- A validação operacional foi concluída posteriormente com os binários 0.2.6 em Windows real e em Linux ARM64 real.

## 2026-12-15 — Validação operacional Windows da análise de disco 0.2.6

- A análise visual de uso de disco foi exercitada ponta a ponta em Windows real com os binários `dist/dmc-server.exe` e `dist/dmc-agent.exe` 0.2.6 executados como processos temporários, sem instalação de serviços; bootstrap com MFA, enrollment, aprovação e conexão websocket do agente foram concluídos com licença laboratorial assinada somente no banco descartável.
- Uma árvore de teste contendo arquivo vazio, nome Unicode e subpastas retornou totais exatos de 180.000 bytes, 4 arquivos e 3 diretórios, com árvore de visualização presente.
- Uma varredura de `C:\Windows` foi cancelada em execução após 111 entradas e terminou como `cancelled`; a auditoria confirmou `device.disk_scan_requested`, `device.disk_scan_cancel_requested` e `device.disk_scan_finished`.
- Como a estação não possui WSL nem Docker, a validação Linux foi executada posteriormente na VPS Oracle ARM64 autorizada, usando somente arquivos temporários.

## 2026-12-15 — Validação operacional Linux ARM64 da análise de disco 0.2.6

- Com autorização do operador, a VPS Oracle ARM64 Ubuntu 24.04 usada pelo portal foi utilizada apenas como host Linux temporário: o binário `dmc-agent` foi extraído do DEB arm64 0.2.6, copiado para `/tmp` e executado como processo `nohup` efêmero, sem instalação do pacote, sem serviço systemd e sem alteração persistente do portal.
- Um túnel SSH reverso expôs o servidor DMC 0.2.6 temporário da estação Windows ao agente Linux somente pelo loopback da VPS; bootstrap/MFA, enrollment, aprovação e conexão websocket foram concluídos contra um banco descartável com licença laboratorial assinada.
- A árvore de teste contendo arquivo vazio, nome Unicode e subpastas retornou totais exatos de 180.000 bytes, 4 arquivos e 3 diretórios; uma varredura de `/usr` foi cancelada em execução após 2.774 entradas e terminou como `cancelled`; a auditoria confirmou `device.disk_scan_requested`, `device.disk_scan_cancel_requested` e `device.disk_scan_finished`.
- Ao final, o processo temporário foi encerrado, binário/configuração/log/árvore de teste foram removidos da VPS e uma verificação posterior confirmou ausência de artefatos e de processo temporário. Com isso, a análise de uso de disco 0.2.6 possui validação operacional em Windows e Linux reais.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.6 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.6 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os quatro artefatos 0.2.6 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho e SHA-256; o catálogo anterior foi preservado em backup.
- O health interno/externo passou a responder versão 0.2.6, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada “Análise visual de uso de disco” da página `#/evolucao`.
- A seleção machine-to-machine de autoatualização e uma faixa real de download do MSI do servidor foram validadas com credencial controlada temporária removida ao final; a rodada final do monitoramento reportou 15/15 verificações `ok` e backup pós-deploy bem-sucedido.

## 2026-12-15 — Servidor DMC Linux em pacote DEB validado na 0.2.7

- O servidor self-hosted passou a ser empacotado para Linux em DEBs `amd64`/`arm64` com console web embutido, unidade systemd, usuário de sistema dedicado `dmc-server`, configuração preservada em `/etc/dmc-server/dmc-server.json`, dados em `/var/lib/dmc-server` e payloads compatíveis de agentes Windows/Linux.
- O build operacional passou a gerar e assinar os DEBs do servidor junto com MSIs e DEBs de agentes; a exportação do portal passou a produzir seis artefatos por versão, incluindo hashes SHA-256 e manifestos Ed25519 `dmc.server.update/v1` dos pacotes de servidor Windows/Linux.
- A validação estática confirmou metadados DEB, arquiteturas ELF x86-64/ARM aarch64, scripts de mantenedor em LF, permissões essenciais, hashes e assinaturas criptográficas dos pacotes de servidor.
- Em WSL Ubuntu amd64, um servidor 0.2.6 instalado por DEB foi atualizado para 0.2.7 preservando configuração, banco, bootstrap e login do administrador; o serviço ficou ativo como usuário dedicado, health retornou 0.2.7, o console web respondeu e os downloads locais dos agentes Windows x64/Linux amd64 retornaram os hashes exatos.
- Na VPS Oracle Ubuntu 24.04 ARM64, o pacote arm64 foi instalado em teste efêmero restrito a `127.0.0.1:18080`; health e bootstrap inicial funcionaram, remoção/purge foram concluídos limpidamente, todos os artefatos de teste foram removidos e o portal de produção permaneceu ativo/íntegro.
- A documentação operacional passou a incluir `docs/runbooks/instalacao-servidor-linux.md`, com instalação, hardening de permissões, upgrade manual, backup/restauração, remoção e limitações: servidor Linux ainda não possui autoatualização assistida e SMB/RPC continua exclusivo de servidores Windows.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.7 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.7 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.7 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho e SHA-256: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.7, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.7 e as instruções Linux do servidor.
- A seleção machine-to-machine Windows escolheu `server-windows-x64-0-2-7` e uma faixa real de download retornou checksum/nome esperados com credencial controlada temporária removida ao final; a consulta Linux retornou explicitamente `supported:false`, preservando o upgrade manual por DEB nesta etapa.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, um cliente autenticado já pode baixar os instaladores do servidor Linux 0.2.7 pela área de downloads do portal.

## 2026-12-15 — Atualização assistida do servidor Linux implementada e validada em amd64

- A autoatualização assistida do servidor foi estendida a Linux `amd64`/`arm64` com o mesmo comportamento já existente no Windows: a instalação ativada consulta o portal comercial, avisa no dashboard/configurações quando há versão estável e aplica somente depois que um administrador confirma a versão exata.
- O pacote DEB do servidor passou a instalar `dmc-server-update-helper.path` e `dmc-server-update-helper.service`. O serviço principal continua não privilegiado; o helper root executa somente sob demanda, revalida assinatura Ed25519, anti-rollback, plataforma, tamanho/SHA-256 e metadados do DEB, copia o pacote para `/var/lib/dmc-server-update-helper` e executa `dpkg` de forma não interativa.
- O fluxo real foi validado em WSL Ubuntu amd64 com portal de teste local e credencial de instalação laboratorial: uma instalação 0.2.8 baixou o DEB assinado 0.2.9, criou backup criptografado de contingência com permissões restritas, acionou o helper systemd, instalou o pacote, reiniciou e reconciliou o estado como `current` na versão 0.2.9, preservando banco, login e configuração.
- Uma falha real de validação dos metadados DEB foi detectada nessa primeira tentativa porque `dpkg-deb -f` retorna os nomes dos campos; ela foi corrigida e coberta por teste. Testes negativos do helper passaram a rejeitar assinatura inválida, rollback, arquitetura incompatível e pacote adulterado antes de qualquer execução do `dpkg`.
- O portal passou a selecionar artefatos estáveis assinados para Windows x64 e Linux amd64/arm64, os contratos ganharam `os_type`/`arch` nos metadados de atualização, a interface passou a exibir a plataforma correta e orientações específicas de logs do Windows Installer ou do helper systemd Linux.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.8 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.8 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.8 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho e SHA-256: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.8, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.8 sobre atualização assistida do servidor Linux.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.8; faixas protegidas dos três downloads retornaram nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, servidores Linux instalados a partir da versão 0.2.8 já podem detectar e aplicar futuras atualizações assistidas após confirmação do administrador.

## 2026-12-15 — Anotações operacionais do dispositivo implementadas na 0.2.9

- A área de trabalho de cada dispositivo ganhou um módulo de anotações compartilhadas pela equipe técnica, com registros persistidos somente no servidor DMC e sem qualquer chamada, coleta ou ação no agente remoto.
- O servidor passou a persistir anotações em `device_notes` e a expor endpoints autenticados de listagem/criação/atualização/exclusão, documentados no contrato OpenAPI e no runbook operacional.
- As regras de autorização foram implementadas e cobertas por testes: todos os papéis autenticados visualizam, administradores e operadores criam, operadores alteram/excluem somente as próprias anotações e administradores moderam qualquer registro.
- A interface ganhou painel com criação, edição inline, exclusão confirmada, autor/último editor, timestamps, contador de caracteres e traduções inglesas progressivas; conteúdo vazio é rejeitado e o limite server-side é 4000 caracteres Unicode.
- Criações, alterações e exclusões passaram a ser auditadas como `device.note_created`, `device.note_updated` e `device.note_deleted`, atendendo à trilha operacional planejada sem depender de versionamento visual do conteúdo nesta etapa.
- A suíte completa Go, os testes/typecheck/builds dos frontends e a validação YAML do contrato passaram. Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.9 foram gerados, hashes SHA-256 foram registrados no `CHANGELOG.md`, manifestos Ed25519 de servidor/agentes foram verificados criptograficamente e o catálogo local do portal foi exportado com seis artefatos íntegros.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.9 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.9 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.9 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho e SHA-256: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.9, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.9 sobre anotações operacionais do dispositivo.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.9; faixas protegidas dos três downloads retornaram nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.9 pelo portal operacional.

## 2026-12-15 — Usuários e sessões implementados na 0.2.10

- Agentes Windows e Linux passaram a coletar um retrato de usuários/sessões junto à telemetria de fundo: Windows usa APIs WTS e o registro `LogonUI`; Linux usa `systemd-logind` como fonte principal, `who` como fallback e `last` para o último usuário histórico quando disponível.
- O canal protobuf ganhou `UserSessionsReport`; o servidor passou a persistir somente o retrato atual em `device_user_sessions`, denormalizar o último usuário em `devices.last_logged_in_user`, aplicar intervalo mínimo de persistência e expor os dados no detalhe do dispositivo.
- A lista de dispositivos ganhou a coluna **Último usuário** com pesquisa/ordenação, e o Monitor de recursos ganhou o painel **Usuários e sessões** com estado da coleta, sessões ativas/desconectadas, tipo e horário de logon quando disponíveis.
- A interface representa limitações sem simulação: campos indisponíveis ficam desconhecidos, coleta parcial/indisponível é sinalizada e Linux declara explicitamente não expor sessões desconectadas de forma uniforme.
- A validação executada incluiu suíte completa Go, integração websocket de telemetria, testes de parsing/coleta Windows/Linux, 17/17 testes do frontend, typecheck/builds dos frontends e validação YAML do OpenAPI. Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.10 foram gerados, manifestos Ed25519 dos seis pacotes foram verificados criptograficamente e o catálogo local do portal foi exportado com seis artefatos íntegros.

## 2026-12-15 — Portal comercial atualizado e artefatos 0.2.10 publicados

- A VPS Oracle de produção foi atualizada para o portal 0.2.10 com backup PostgreSQL criptografado pré-deploy, cópias de segurança da árvore fonte/configuração/catálogo e imagens ARM64 `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` construídas nativamente.
- Os seis artefatos 0.2.10 foram publicados no catálogo operacional por cópia no lugar e ativação atômica do manifesto somente após validação de presença, tamanho e SHA-256: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- O health interno/externo passou a responder versão 0.2.10, o redirecionamento do domínio raiz terminou no host canônico, os cabeçalhos de cache foram confirmados e o bundle público passou a exibir a entrada 0.2.10 sobre usuários e sessões no monitoramento.
- A seleção machine-to-machine foi validada com credencial controlada temporária removida ao final para Windows x64, Linux amd64 e Linux arm64, escolhendo os três artefatos corretos de servidor 0.2.10; faixas protegidas HTTP 206 dos três downloads retornaram nome e checksum esperados.
- Backup pós-deploy foi concluído com sucesso e a rodada final do monitoramento reportou 15/15 verificações `ok`. Com isso, clientes autenticados e servidores DMC ativados já podem obter os pacotes 0.2.10 pelo portal operacional.

## 2026-12-28 — Versão 0.8.7: seleção de sabor de agente por SO do alvo, término comercial da assinatura e portal publicado

- A implantação remota de agentes Windows passou a detectar a versão de NT do destino antes de instalar — WinRM via `[Environment]::OSVersion` e caption do `Win32_OperatingSystem`, SMB/RPC via `ver` executado pelo mesmo serviço SCM temporário — e a selecionar automaticamente entre o pacote moderno (`x64`, piso Windows 10/Server 2016) e o sabor legado (`x64-legacy`, novo domínio de atualização separado para NT 6.x). Alvo legado sem pacote legado publicado falha com mensagem explicativa em vez do erro 1603 genérico observado em campo; o MSI do agente ganhou `LaunchCondition` de piso de SO para instalações manuais. A decisão dos dois sabores de build de uma mesma codebase, domínios de update separados (anti-brick) e sunset atrelado ao ESU do 2012 R2 ficou registrada no ADR 0007 — a homologação do build legado com Go 1.20.14 gerou binário com PE `OSReq=6.1`, aceito pelo loader de NT 6.x.
- O token de licença emitido pelo portal ganhou o claim `subscription_ends_at`: o término comercial mais distante entre períodos pagos vigentes e concessões promocionais, distinto da validade técnica do token. O status de licença do servidor expõe o campo e o console substituiu o cartão "Expiração do token" por "Fim da licença", com tom de alerta conforme a proximidade do prazo.
- O console ganhou painéis colapsáveis (`Panel` com `collapsible`/`defaultCollapsed`) aplicados à implantação remota e aos downloads de agentes, e a página de grupos recebeu menu de ações rápidas por grupo com destaque para dispositivos sem grupo.
- Validação: suítes Go completas de servidor, portal-api e packages verdes — incluindo a matriz de seleção de pacote por versão de NT e os asserts de `subscription_ends_at` no fluxo de billing — e `tsc`/`vite build` limpos nos dois frontends. Instaladores Windows e DEBs amd64/arm64 0.8.7 gerados; as seis assinaturas Ed25519 dos manifestos de atualização foram verificadas criptograficamente com a chave pública de release.
- **Portal de produção atualizado** na VPS Contabo, transitando diretamente de 0.8.5 para 0.8.7: backups pgdump criptografados pré e pós-deploy, catálogo trocado por manifesto atômico validado duas vezes (staging e operacional), seis artefatos 0.8.5 removidos somente após confirmação SHA-256 arquivo×backup, árvore fonte sincronizada do commit `ae0ecbe`, quatro imagens x86_64 construídas nativamente e containers recriados saudáveis. Health externo reporta `version=0.8.7`, `/evolucao` exibe a entrada e o monitoramento fechou 15/15 verificações `ok` na rodada pós-recriação.

## 2026-12-28 — Versão 0.8.8: pacote do agente legado NT 6.x produzido e portal publicado

- O sabor legado do agente Windows deixou de ser homologação para virar produto: `tools/legacy/` implementa o fork-build reproduzível (cópia efêmera do monorepo + patch unificado + overlays de shims `os.Root`/`slog`/`iphlpapi` + `go.mod` pinado da era Go 1.20) e `tools/build-windows-installers.ps1` passou a produzi-lo automaticamente — `Anducore-DMC-Agent-0.8.8-x64-legacy.msi` e o manifesto Ed25519 `windows/x64-legacy` nasceram dentro do pipeline principal de release. O MSI usa o mesmo `UpgradeCode` do pacote moderno (migração entre sabores por upgrade majoritário) e o agente legado reporta `os_arch=x64-legacy` por injeção ldflags, alimentando o domínio de atualização separado que impede a entrega do binário moderno a sistemas NT 6.x.
- O MSI do servidor embute o pacote legado em `updates/windows/x64-legacy/` e o catálogo do portal passou de seis para sete artefatos — o sabor legado ficou disponível para download manual com descrição de uso restrito e conjunto reduzido de recursos (sem terminal remoto, que exige ConPTY do Windows 10 1809+).
- Validação: suítes Go e builds `tsc`/`vite` dos dois frontends verdes; as sete assinaturas Ed25519 dos manifestos (4× agente + 3× servidor) verificadas com a chave pública de release; binário legado com PE `OSReq=6.1`.
- **Portal de produção atualizado** na VPS Contabo (0.8.7 → 0.8.8): backup pgdump pré-deploy, catálogo trocado por swap atômico `artifacts.new`/`artifacts.old` após verificação SHA-256 dos 7 arquivos, artefatos 0.8.7 removidos após confirmação individual arquivo×backup (6/6), fonte sincronizada do commit `404ed92`, quatro imagens construídas nativamente e containers saudáveis. Health reporta `version=0.8.8`, `/evolucao` exibe a entrada e o monitoramento fechou 15/15 verificações `ok` na primeira rodada pós-recriação.

## 2026-12-28 — Versão 0.8.9: seleção de sessão na visualização remota, gating de capacidade no terminal e MSI tolerante a compat-shim, com portal publicado

- A visualização remota ganhou o seletor **Sessão** em hosts multi-sessão (RDS/servidores de terminal): a barra lista as sessões interativas reportadas pelo agente (`user_sessions` com usuário, tipo console/RDP e ID WTS) e o novo campo `session_selection` de `DesktopStreamStart` direciona o helper de captura para a sessão escolhida — exige agente 0.8.9+, abaixo do qual o servidor recusa com `409 session_selection_unsupported`. O modo automático passou a preferir a sessão presa ao console físico (`WTSGetActiveConsoleSessionId`), corrigindo a captura de sessão RDP arbitrária observada no GVSBRTS06 (27 sessões).
- Capacidade de plataforma explícita no acesso remoto: `DeviceRemoteAccessDecision.supported` informa quais operações a plataforma/sabor do agente suporta — hoje a lacuna é o terminal remoto em `x64-legacy` (sem ConPTY), que o console passa a ocultar em vez de oferecer ação fadada a falhar; `POST /terminal` responde `409 terminal_unsupported` como defesa em profundidade.
- Correção do bloqueio de atualizações por version-lie shim: o `msiexec` herda falsificação de `VersionNT64` quando executa sob processo com camada de compatibilidade, e a `LaunchCondition` nova da 0.8.7/0.8.8 derrubava updates de agentes 0.8.5 em Windows 10/11 com 1603. Os MSIs passaram a ler `CurrentBuildNumber` do registro via `AppSearch` (imune a version-lie) como alternativa à verificação de `VersionNT64` — correção validada em campo por hotfix antes do corte da release.
- Autoatualização do sabor legado desbloqueada: o agente Windows validava fixamente `arch=="x64"` e recusaria o próprio pacote `x64-legacy`; a verificação passou a derivar do sabor reportado (`expectedUpdateArch`), preservando a proteção anti-brick nos dois sentidos.
- Validação: suítes Go verdes (incluindo os 6 testes novos da matriz de seleção de sessão), `tsc`/`vite` limpos nos dois frontends e as sete assinaturas Ed25519 dos manifestos verificadas com a chave pública de release.
- **Portal de produção atualizado** na VPS Contabo (0.8.8 → 0.8.9): backup pgdump pré-deploy, catálogo ativado por `mv -T` atômico após verificação SHA-256 dos 7 arquivos contra os binários operacionais, artefatos 0.8.8 removidos após confirmação individual arquivo×backup (7/7), fonte sincronizada do commit `2d9cced`, quatro imagens construídas nativamente e containers saudáveis. Health reporta `version=0.8.9`, `/evolucao` exibe a entrada e o monitoramento fechou 15/15 verificações `ok` na rodada pós-recriação.

## 2026-12-30 — Versão 0.9.0: transição para código aberto sob AGPL-3.0

- O DMC tornou-se software livre sob **AGPL-3.0** (ADR 0008, plano `docs/project/plano-transicao-open-source.md`): repositório público, sem ativação obrigatória, conta comercial ou limite de dispositivos. Contribuições passam a ser aceitas via DCO (`Signed-off-by`); a marca Anducore/Anducore DMC permanece reservada ao projeto oficial (`TRADEMARK.md`).
- O licenciamento comercial virou opt-in desligado por padrão (`licensing.enabled=false`, status `unmanaged`): ativação, renovação e o portão de aprovação por capacidade ficam inertes, e o console esconde a UI de licenciamento nesse modo. O mecanismo completo permanece no código preservando a opção de serviço futuro.
- A verificação de atualizações do servidor passou a usar manifesto estático assinado (`update_manifest_url`, padrão GitHub Pages), sem credencial de instalação; `tools/release/cmd/dmc-update-catalog` + `tools/release/publish-update-manifest.ps1` geram e publicam o catálogo a partir dos artefatos de `dist/`. O fluxo legado via portal permanece como fallback.
- O EULA ganhou a versão contratual `agpl-1` (pt-BR prevalente + en de cortesia), propagada automaticamente ao MSI/DEB pelo pipeline de build; `beta-1` virou `superseded`.
- Preparação do histórico para abertura pública: `infra/` movida para o repositório privado `anducore-dmc-infra`, `git filter-repo` removeu o diretório de todos os commits e substituiu literais sensíveis; gitleaks limpo no histórico reescrito.
- Documentos normativos atualizados (AGENTS.md, ideia, especificação técnica, roadmap) com referências à era proprietária marcadas como históricas; `LICENSE`, `CONTRIBUTING.md`, `SECURITY.md`, `TRADEMARK.md`, `CODE_OF_CONDUCT.md` e README público em inglês criados.
- Validação: suítes Go de `apps/dmc-server` e `apps/portal-api` verdes (incluindo testes novos do modo desativado e do fluxo de manifesto), `tsc`/`vite build` do admin-web limpo, catálogo gerado pelo dmc-update-catalog verificado criptograficamente com `updatemeta.VerifyServer`.

## 2026-12-31 — Versão 0.9.1: controles avançados de sessão remota

- **Bloqueio temporário de input local**: toggle no painel de desktop remoto congela teclado/mouse do usuário (`BlockInput` no Windows, `xinput float`/`reattach` no X11) via helper dedicado na sessão do usuário, com failsafe em três camadas — timeout do operador (máx. 4 h), watchdog do servidor que desbloqueia sem viewers vivos e desbloqueio no encerramento do stream. Exige `desktop_control`, auditado por transição.
- **Cortina opaca de privacidade**: janela fullscreen com mensagem fixa cobre o conteúdo local durante manipulação sensível — topmost nativa no Windows, override-redirect xgb no X11 — executada pelo mesmo helper de sessão.
- **Áudio do sistema remoto opt-in**: novo helper Rust `dmc-stream-audio` (loopback WASAPI → PCM s16le mono 24 kHz) embutido no MSI e no payload de update; chunks trafegam pelo novo `DesktopAudioChunk` do canal protobuf, retransmitidos a viewers WS e RTC e reproduzidos por WebAudio no console. Smoke test local confirmou captura real de PCM em reprodução ativa; microfone nunca é tocado.
- **Tela cheia + teclas especiais**: Fullscreen API com tentativa de Keyboard Lock encaminha combinações capturáveis; menu "Teclas especiais" injeta sequências sintéticas (Ctrl+Alt+Del, Alt+Tab, Alt+F4, Win+L/R, Print Screen) pelo canal de input existente.
- **Arquivo `.rdp` pelo servidor**: `POST /api/v1/devices/{id}/rdp-file` autenticado/auditado gera o arquivo com o endereço resolvido do dispositivo; o seletor de sessão ganhou "Nova sessão via RDP…" — nos hosts multi-sessão o logon cria a sessão nova que aparece no seletor.
- **Companion app desktop** (`apps/companion/`, Tauri 2): launcher com verificação da identidade Ed25519 da instalação — endpoint público `GET /api/v1/installation/identity` expõe fingerprint SHA-256 e assina nonce provando posse da chave — pin TOFU por servidor, alerta em mudança de fingerprint e console web completo em janela nativa; ponte `__DMC_COMPANION__.openRdp` abre `.rdp` direto no `mstsc`. Compila em Windows.
- Validação da etapa: suíte Go completa, `tsc`/`vite` do admin-web e `cargo build` dos dois novos crates verdes; as sete assinaturas Ed25519 dos manifestos de atualização (4× agente + 3× servidor) foram verificadas criptograficamente com a chave pública de release. Ensaios em sessão remota real ficam para a rodada de campo.
- **Publicação concluída**: `main` e tag `v0.9.1` no GitHub; release `v0.9.1` com os 7 artefatos (3 MSIs + 4 DEBs) e `SHA256SUMS-0.9.1.txt`; catálogo `updates/server-updates.json` publicado em `gh-pages` já servindo 0.9.0+0.9.1 nos três canais de servidor.
