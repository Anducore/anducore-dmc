# Changelog — Anducore DMC

Todas as alterações relevantes de cada versão devem ser registradas neste arquivo, inclusive versões menores e correções.

O formato segue uma variação simplificada de Keep a Changelog. Datas usam `AAAA-MM-DD`.

## [0.9.2] — 2026-01-02 — desktop remoto multi-visualizador e multi-sessão

### Adicionado

- **Múltiplos observadores na mesma sessão de visualização** (gate de agente 0.9.2): uma sessão de desktop remoto passa a aceitar N visualizadores simultâneos — o servidor retransmite frames, cursor e áudio para cada conexão (WebSocket jpeg-tiles e sinalização RTC) em vez de derrubar o anterior. O console lista as sessões em andamento do dispositivo com botão "Acompanhar", e a tentativa de criar sessão duplicada no mesmo alvo (monitor + sessão interativa) agora entra automaticamente como observador em vez de falhar.
- **Múltiplas sessões simultâneas por dispositivo** (gate de agente 0.9.2): o agente mantém até 4 capturas concorrentes (`DesktopStreamer` deixa o campo único `active` por um mapa de sessões por `stream_id`) e o servidor permite sessões distintas — monitores ou sessões WTS diferentes — no mesmo dispositivo, mantendo o conflito apenas para alvos idênticos. Agentes anteriores a 0.9.2 seguem limitados a uma sessão por dispositivo.
- **Arbitragem de controle configurável por sessão** (`control_mode` na criação): modo `shared` (padrão, todo observador que habilita controle injeta input, preservando o comportamento anterior) e modo `exclusive` — um único controlador por vez; quando outro operador habilita o controle, um pedido de cessão é enviado a quem está operando (`control_request`), que pode ceder na hora (`control_handoff` aceito), recusar (solicitante recebe `control_denied`) ou deixar expirar. O console mostra o estado de "aguardando cessão", o banner de pedido recebido e marca quem detém o controle.
- **Roster de observadores**: o servidor distribui `viewers` (nomes deduplicados por usuário, marcador de quem controla e de si mesmo) a cada mudança de participação; o console exibe a contagem e os nomes no painel, e os controles de sessão (bloqueio de input, cortina, áudio, monitor) passam a ser difundidos a todos os visualizadores para manter as interfaces sincronizadas.
- **Saída individual sem encerrar a sessão**: operadores que não criaram a sessão (e não são admin) encerram apenas a própria visualização ao fechar — a captura e os demais observadores continuam ativos; o watchdog de sessão órfã só desarma o stream quando o último visualizador sai.

### Corrigido

- **Verificação de atualização do servidor após renomeação do perfil GitHub**: a mudança de `Superard` para `Anducore` tornou `superard.github.io` um host morto (HTTP 404), quebrando o check em instalações 0.9.x cujo `update_manifest_url` efetivo apontava para lá — seja pelo default compilado no binário, seja por configuração persistida que upgrades não regravam. `config.Load` passou a normalizar em runtime qualquer `update_manifest_url` com prefixo `https://superard.github.io/` para o host canônico `https://anducore.github.io/`, corrigindo arquivo de configuração, variável de ambiente e default legado sem depender de reinstalação.
- **Mensagens de erro da verificação de atualização**: respostas não-2xx deixaram de dizer genericamente "portal respondeu HTTP %d" e passam a incluir a URL contatada; falhas de conexão/DNS reportam "falha ao contatar \<host\>" em vez do genérico HTTP 0. O download do pacote também cita a URL na falha.

### Técnico

- `desktopStreamSession` trocou os ponteiros únicos `viewer`/`h264Viewer` por mapas indexados por ID de visualizador (`viewers`, `h264Viewers`), com `sendJSON`/`close` por conexão e fanout dedicado para frames, cursor e áudio; cada visualizador RTC mantém seu próprio gate de keyframe.
- Novos tipos de mensagem do protocolo de visualizador: `viewers` (roster), `control_request` (ao controlador), `control_pending` (ao solicitante), `control_denied`, `control_request_cancelled` e `control_handoff` (resposta bidirecional); o aviso `control` agora carrega `mode`/`controller_name` e o `input` é filtrado por visualizador conforme a posse do controle.
- Encerrar a sessão (`DELETE`) permanece reservado ao dono e a administradores; pedidos de cessão são auditados (`device.control_request`/`control_handoff`) e expiram sozinhos.
- Limite global de sessões vivas mantido (4); sessões órfãs sem nenhum visualizador continuam sendo deslocadas por novas criações como antes.

### Validação

- Suíte Go completa verde (`apps/dmc-server` e `agents/shared/desktopcapture`), incluindo novos testes de fanout multi-visualizador, multi-sessão por dispositivo e fluxo completo de cessão exclusiva.
- `tsc --noEmit`, testes do admin-web (59) e build de produção limpos.

### Artefatos

```
80966a7edad1a3fbec3f01afb3280260cff99c84c780d371e56a0688554ad76f Anducore-DMC-Server-0.9.2-x64.msi
a7d0fa3ef7bd0dab51edb90013fbf5b205ef40fb9d73b31b92f4e41e5f2b0f4e Anducore-DMC-Agent-0.9.2-x64.msi
3ba74d19aa393b2f094f078491524d7f5f81642515f217617f9a05d3820be606 Anducore-DMC-Agent-0.9.2-x64-legacy.msi
4c0735b9fa0da090aef39b9b396ce0a229438f28e8355d755fce8295e40839a4 dmc-server_0.9.2_amd64.deb
95e3f91ab2f9d0b8cebeb7d7ff14383b1c0f36a111e14f6a7e864aace14fd72e dmc-server_0.9.2_arm64.deb
449a159ce1619a26532b642e6d1e7c0311f809457c1546647ffd5d6c8943af09 dmc-agent_0.9.2_amd64.deb
e8063ee6e3223f49b3293307a7c67b464baf90748587d668252c6b20347987a2 dmc-agent_0.9.2_arm64.deb
```

## [0.9.1] — 2026-12-31 — controles avançados de sessão remota

### Adicionado

- **Bloqueio temporário de input local durante a sessão remota** (`DesktopStreamUpdate.input_blocked` + `input_block_timeout_seconds`, gate de agente 0.9.1): o operador congela teclado/mouse do usuário na máquina controlada — `BlockInput` no Windows e `xinput float`/`reattach` no Linux X11 (desacopla os dispositivos físicos sem afetar o input sintético XTest injetado pelo agente; Wayland fica fora de escopo nesta etapa). O controle roda em helper dedicado na sessão do usuário (`dmc-agent desktop-session-helper` no Windows, subhelper da sessão gráfica no Linux), com failsafe em três camadas: timeout escolhido pelo operador (padrão desligado, máx. 4 h), watchdog do servidor que desbloqueia a sessão remota se nenhum viewer enviar sinal de vida, e desbloqueio garantido no encerramento do stream. O toggle é exposto no painel de desktop remoto, exige a concessão `desktop_control` e é auditado por transição.
- **Cortina opaca de privacidade** (`DesktopStreamUpdate.privacy_curtain`, gate de agente 0.9.1): janela fullscreen opaca com mensagem fixa cobre o conteúdo local enquanto o operador manipula credenciais/dados sensíveis — janela topmost nativa no Windows e janela override-redirect em tela cheia via xgb no Linux X11, ambas executadas pelo mesmo helper de sessão do bloqueio de input. Não é garantia contra administrador local determinado; protege contra observação casual presencial e por gravação de tela da sessão.
- **Áudio do sistema remoto (opt-in)** (`DesktopStreamUpdate.audio_enabled`, `DesktopStreamState.audio_state`, canal `DesktopAudioChunk` s16le mono 24 kHz): novo helper Rust `dmc-stream-audio` captura o loopback WASAPI do dispositivo, reamostra para PCM s16le 24 kHz mono e emite chunks pelo canal agente–servidor; o servidor retransmite aos viewers do stream (WS e sinalização RTC) e o console reproduz por WebAudio. Somente o áudio de saída do sistema é capturado — microfone nunca é tocado. O MSI do agente passa a incluir `dmc-stream-audio.exe` e o toggle do console aparece apenas quando o agente suporta; estados `active`/`unavailable` são reportados de volta com detalhe.
- **Tela cheia com captura de teclas e menu de teclas especiais**: o painel de desktop remoto ganha botão de tela cheia por Fullscreen API com tentativa de Keyboard Lock (`navigator.keyboard.lock`) — combinações capturáveis (Alt+Tab, Ctrl+W etc.) passam a chegar ao remoto em vez de serem absorvidas pelo navegador. O novo menu "Teclas especiais" envia sequências sintéticas pelo canal de input existente (Ctrl+Alt+Del, Ctrl+Esc, Alt+Tab, Alt+F4, Win+L, Win+R, Print Screen etc.) cobrindo atalhos que o navegador nunca repassa.
- **Endpoint de arquivo de conexão RDP** (`POST /api/v1/devices/{id}/rdp-file`): gera `.rdp` apontando para o endereço do dispositivo, autenticado e auditado (`device.rdp_file_generated`), com resolução de endereço a partir do inventário/última conexão do agente. O console ganha a ação "Nova sessão via RDP…" no seletor de sessão e download direto do arquivo — em hosts multi-sessão o logon RDP cria a sessão nova que aparece no seletor.
- **Companion app desktop `apps/companion/`** (Tauri 2): console nativo opcional do operador reutilizando a interface web inteira do servidor. A confiança é estabelecida pela identidade Ed25519 da instalação — novo endpoint público `GET /api/v1/installation/identity` expõe chave pública + fingerprint SHA-256 e assina nonce por `?nonce=` provando a posse da chave privada (`dmc-installation-proof|<fingerprint>|<nonce>`); o companion faz pin TOFU do fingerprint por servidor, alerta em mudança de fingerprint (reinstalação × interceptação) e navega para o console somente após a prova. Script de inicialização injeta `window.__DMC_COMPANION__` na página remota — o handler `openRdp` já consumido pelo painel abre o `.rdp` direto no `mstsc` local, sem passar por downloads. Escopo desta etapa: launcher com verificação/pin, console completo em janela nativa e handler `.rdp` nativo; protocolo registrado e captura ampliada de teclas especiais ficam para incremento posterior.

### Técnico

- Proto: `DesktopStreamUpdate` ganhou `input_blocked` (10), `input_block_timeout_seconds` (11), `privacy_curtain` (12) e `audio_enabled` (13); `DesktopStreamState` ganhou `audio_state` (9); `ClientEnvelope` ganhou `desktop_audio_chunk` (32) → `DesktopAudioChunk{stream_id, sequence, pcm_s16le, sample_rate, channels, timestamp_ms}`.
- Novo subcomando do agente `dmc-agent desktop-session-helper` (Windows) executado na sessão do usuário via `CreateProcessAsUser` com retarget do token SYSTEM — mesmo padrão dos helpers de stream; no Linux o helper usa a sessão gráfica localizada por `findLinuxGraphicalSession` com `syscall.Credential` do usuário da sessão.
- Novo helper Rust `dmc-stream-audio` (WASAPI loopback → reamostragem → stdout) embutido no MSI e no payload de atualização; validado em campo local com captura real de PCM durante reprodução de som do sistema.
- Controles sensíveis exigem concessão `desktop_control`, são despachados nos dois canais de viewer (WebSocket jpeg-tiles e sinalização RTC) e auditados por transição; failsafe de bloqueio também cobre queda abrupta dos viewers via watchdog do servidor.

### Validação

- Suíte Go completa verde (`apps/dmc-server`, `agents/shared/...`), `tsc --noEmit` + `vite build` do admin-web limpos, `cargo build` do `dmc-stream-audio` e do `dmc-companion` concluídos.
- Smoke test local do `dmc-stream-audio.exe`: 168.960 bytes de PCM s16le capturados durante reprodução de som do sistema (silêncio correto sem reprodução — WASAPI não entrega pacotes ociosos).
- Ensaios em sessão remota real (bloqueio/cortina/áudio ponta a ponta e o companion contra servidor instalado) ficam para a rodada de validação de campo da release.

### Artefatos

```
a648f894775643236db671e34dd973b1528faa1c292f2084ca31639c885bee0e Anducore-DMC-Server-0.9.1-x64.msi
64b55de1afadd682b7d336d67864a22ff0ead4125384cfded3f7c1f03dc1404b Anducore-DMC-Agent-0.9.1-x64.msi
59837632f73cdf32a0b80a5a11d652a913c0599800bf4f3d155d9e868eebc626 Anducore-DMC-Agent-0.9.1-x64-legacy.msi
e660ef9eade4e1195b6628a535e78f1963b8efe53fbc54185205da28df887076 dmc-server_0.9.1_amd64.deb
ef52493bb147af45caa440262df7cd2cb1a2aceec03717cc567772a6813a2a99 dmc-server_0.9.1_arm64.deb
f0ccd7e80577a3d41d49246d6587dfed496b0918778ed5db273030c245a4d674 dmc-agent_0.9.1_amd64.deb
2e399c37045168cd146b8ef4330be578c044d306f0001c6e22e908b1d8027527 dmc-agent_0.9.1_arm64.deb
```

## [0.9.0] — 2026-12-30 — transição para código aberto sob AGPL-3.0

### Alterado

- **O Anducore DMC passa a ser software livre e de código aberto sob AGPL-3.0** (ADR `docs/adr/0008-transicao-para-codigo-aberto-agpl.md`): código integralmente público, sem ativação obrigatória, conta comercial ou limite de dispositivos. A marca Anducore/Anducore DMC permanece reservada ao projeto oficial (`TRADEMARK.md`).
- **Licenciamento comercial torna-se opt-in, desativado por padrão**: a nova configuração `licensing.enabled` (padrão `false`) desativa ativação, renovação e o portão de aprovação por capacidade; o status reportado é `unmanaged` e as operações de licenciamento respondem `licensing_disabled`. O mecanismo completo permanece no código para eventual serviço futuro — documento de referência: `docs/licensing/licenciamento.md` (histórico).
- **Verificação de atualizações sem credencial**: o servidor consulta um manifesto estático assinado publicado nos canais oficiais (`update_manifest_url`, padrão GitHub Pages do projeto), filtrando localmente por plataforma/versão; a credencial de instalação e o endpoint com query params do portal deixam de ser necessários. O fluxo legado via portal permanece como fallback quando `update_manifest_url` está vazio.
- **Console adaptado ao modo sem licenciamento**: o item de menu **Licenciamento**, o atalho do dashboard e a página dedicada exibem o estado "licenciamento desativado" quando o servidor reporta `unmanaged`.
- **EULA renovado para a era open source**: a versão contratual `agpl-1` torna-se `current` em `contracts/legal`, complementando a AGPL-3.0 com termos de marca e canais oficiais; `beta-1` passa a `superseded`, preservada para histórico.
- **Portal comercial descomissionado** (`apps/portal-api`/`apps/portal-web` permanecem no repositório sob AGPL, sem implantação): distribuição e updates migram para GitHub Releases + manifesto estático; suporte migra para Issues/Discussions; `anducore.com` torna-se site institucional.

### Adicionado

- **`tools/release/cmd/dmc-update-catalog`**: gerador do catálogo estático de atualizações do servidor — assina cada artefato com a chave Ed25519 de release (mesmo domínio `dmc.server.update/v1`), emite `server-updates.json` e suporta `-merge` para acumular releases.
- **`tools/release/publish-update-manifest.ps1`**: monta o catálogo a partir dos artefatos versionados de `dist/` e o publica no branch `gh-pages` via worktree dedicado.
- Arquivos de comunidade: `LICENSE` (AGPL-3.0), `CONTRIBUTING.md` (contribuições via DCO `Signed-off-by`), `SECURITY.md` (reporte privado de vulnerabilidades), `TRADEMARK.md` e `CODE_OF_CONDUCT.md` (Contributor Covenant 2.1); README público em inglês.

### Infraestrutura do repositório

- O histórico Git foi reescrito antes da abertura pública: `infra/` removida de todos os commits (conteúdo preservado no repositório privado `anducore-dmc-infra`) e literais sensíveis substituídos (IPs de VPS/laboratório, caminhos de chaves SSH, token sandbox do Paddle); varredura com gitleaks limpa após a reescrita.

## [0.8.11] — 2026-12-29 — revogação de identidade na remoção de dispositivo, desinstalação sem resíduos e pastas na lista do explorador

### Alterado

- **Subpastas visíveis na lista de arquivos do explorador**: a listagem do painel deixa de exibir apenas arquivos e passa a incluir as subpastas do diretório atual, ordenadas antes dos arquivos. Pastas navegam por clique (lista compacta) ou duplo clique/Enter (tabela), são selecionáveis para as operações já existentes (renomear, excluir, transferir por arrastar-e-soltar para o outro painel) e aceitam soltar itens arrastados sobre si — a árvore lateral deixa de ser o único caminho para entrar em subpastas. Pastas vazias e arquivos mantêm o comportamento anterior.
- **Área de trabalho remota oculta em dispositivos sem sessão gráfica**: a página do dispositivo sonda periodicamente as capacidades de captura do agente (`desktop-capture-capabilities`) e oculta o recurso **Área de trabalho remota** quando o agente confirma ausência de sessão gráfica (`session_type: "none"`) — o caso típico de servidores headless — em vez de oferecer uma ação fadada a falhar explicitamente. O probe do agente Windows passa a verificar de fato a existência de sessão interativa capturável pela mesma política de seleção da captura (console físico, inclusive pré-logon, ou sessão ativa/conectada), quando antes reportava `windows` incondicionalmente; o Linux já reportava `none`. Sondagens indisponíveis — agente anterior a 0.2.27, dispositivo offline ou falha do probe — mantêm o comportamento anterior de exibir o recurso, e o recurso reaparece automaticamente se uma sessão gráfica surgir.
- **Remover dispositivo revoga a identidade local do agente**: ao clicar em Remover, o servidor avisa o agente conectado (`device_removed`) e, para dispositivos offline, a próxima tentativa de conexão recebe a recusa `device_not_found` — em ambos os casos o agente apaga a identidade persistida (`dmc-agent.json` com `device_id` e chaves), o estado da proteção de desinstalação e, no Windows, a chave de bootstrap `HKLM:\SOFTWARE\Anducore\DMC\Agent`, encerrando em seguida. A instalação fica inerte — sem capacidade de reconectar e sem requisito de senha para desinstalação local — e o agente não se re-registra como pendente: reinstalação ou retorno do dispositivo exige um código de ativação novo. Agentes anteriores a esta versão ignoram o aviso e seguem apenas com o acesso recusado; a revogação em si vale para qualquer versão porque a identidade deixa de existir no servidor.
- **Desinstalação remota sem resíduos**: o comando disparado no dispositivo passa a remover também o estado que a desinstalação da plataforma preservava — no Windows, `%ProgramData%\Anducore\DMC\Agent` e a chave de registro do agente após o `msiexec /x` (diretórios-pai só se vazios); no Linux, `dpkg -P` em vez de `dpkg -r` e a remoção de `/etc/dmc/dmc-agent.json` e `/etc/dmc/uninstall-protection.json`. A sequência limpa só executa se a remoção do pacote concluir.

### Corrigido

- **Instalação do agente sobre estado órfão de instalações anteriores**: o CMD pré-configurado e a implantação remota Windows (WinRM e SMB/RPC) passam a limpar os restos de instalações anteriores antes do `msiexec` — encerram o serviço `DMCAgent` e processos remanescentes, removem `%ProgramData%\Anducore\DMC\Agent` e a chave `HKLM:\SOFTWARE\Anducore\DMC\Agent`. A identidade só é preservada quando o agente existente já aponta para o mesmo servidor (serviço presente + `dmc-agent.json` íntegro com `device_id` e `server_url` correspondente), evitando re-registro desnecessário em máquinas saudáveis — o CMD admite até 10.000 usos e pode rodar em frotas. Corrige a falha observada em campo em que um `dmc-agent.json` residual com `server_url` de instalação anterior (p.ex. `localhost`) fazia o agente recém-instalado ignorar o `SERVERURL` do bootstrap e nunca aparecer para aprovação — o estado do registro só preenche campos ausentes do JSON, que tem precedência.

## [0.8.10] — 2026-12-28 — troca de monitor em sessão viva, topologia viva de monitores e compositor DXGI sob hot-plug real

### Adicionado

- **Troca de monitor em sessão viva na visualização remota**: o seletor de monitor do console passa a aceitar mudança durante o stream — a escolha viaja por `DesktopStreamUpdate.monitor_selection` (campo novo do proto, `optional string` 9) até o helper h264, que recria o backend de captura (DXGI mono, compositor multi-output ou GDI) sem reiniciar a sessão e emite keyframe no quadro seguinte. Exige agente 0.8.10 e codec h264/WebRTC: o gate é aplicado nos dois canais de viewer (`monitor` no WebSocket de tiles e no canal de sinalização RTC), com auditoria `device.desktop_stream_monitor_changed` por transição; no jpeg-tiles e em agentes anteriores o seletor continua travado durante a sessão, como antes.
- **Topologia viva de monitores publicada pela sessão**: o agente reporta a lista real de monitores (`repeated DesktopMonitorInfo monitors` no `DesktopStreamState` started) — `EnumerateDisplays` no Windows e conectores DRM em sysfs no Linux. O servidor a armazena na sessão e a entrega aos viewers (`monitors` no evento `started` e no snapshot REST); o console faz merge com o inventário cacheado por `deviceName`, resolvendo o caso observado em campo de dropdown sem os monitores individuais por inventário anterior à 0.7.8 (quando `device_name`/`position` foram criados).
- **Resolução de entrega proporcional à topologia**: o console passa a enviar `max_width`/`max_height` na criação do stream — o espaço virtual completo no modo "todos os monitores" e a resolução nativa no monitor individual, teto 4096 por eixo — e escala o bitrate pela razão de área (máx. 3×, teto 12 Mbps). Antes o default do servidor (1920×1080) comprimia um canvas 4480×1440 para ~1920×618, o "baixa resolução" reportado em campo no modo multi-monitor.
- **Requisitos mínimos e plataformas homologadas na página de suporte do portal comercial**: nova seção em `#/suporte` lista, de forma conservadora, apenas o que já foi validado — servidor DMC (Windows Server 2022/2025 x64, Windows 11 Pro/Enterprise x64 para laboratório, Ubuntu Server 22.04/24.04 amd64/arm64; dimensionamento por porte, portas TCP 8080 e UDP 49999, saída HTTPS ao portal), agente Windows (11/Server 2022+ como plataformas principais, Windows 10 LTSC/ESU, sabor legado para Server 2012 R2 e anteriores, nota sobre ausência de pacote ARM64 nativo) e agente Linux (Ubuntu 22.04/24.04 e Debian 12 com systemd, amd64/arm64, execução como root, limites do desktop remoto em X11/Wayland). A seção declara explicitamente que as especificações refletem somente o já homologado e podem sofrer revisão até o lançamento final do produto.

### Corrigido

- **Compositor DXGI sobrevive a hot-plug e trocas de modo de exibição**: ensaio real na estação dual-monitor (internal/clone/external/extend via `SetDisplayConfig` + `pnputil` no device de monitor) expôs três defeitos de arbitragem. Saída desanexada derruba `AcquireNextFrame` com `DXGI_ERROR_INVALID_CALL` — não `ACCESS_LOST` — e a morte do worker condenava o backend a GDI permanente antes da reenumeração de topologia; detach/attach não é atômico, exigindo janela de assentamento (10×300ms) antes de condenar; e o modo clone estabiliza com a mesma assinatura de enumeração apesar de invalidar a duplicação do sobrevivente — caso resolvido por reconstrução de workers sobre topologia estável com cota de 3 rebuilds consecutivos (falha genuína segue caindo no fallback GDI). Resultado: 6 transições consecutivas com zero fallback GDI, dimensões do stream transitando 4480×1440 → 2560×1440 → 1920×1080 → 4480×1440.
- **Faixas pretas após reconstrução do compositor**: o canvas era entregue antes de todos os workers pintarem sua região após rebuild — áreas de saídas ainda sem primeiro quadro apareciam pretas. O `capture()` agora só entrega o quadro depois que todos os slots produziram ao menos uma acumulação (flag `produced` por slot).
- **Segunda duplicação DXGI na mesma saída falhava na troca de backend**: reconstruir o backend com o anterior ainda vivo (Rust avalia o lado direito antes de descartar o antigo) deixava duas `DuplicateOutput` simultâneas na mesma saída → `E_INVALIDARG` e queda permanente para GDI. `rebuild_backend` solta o backend anterior antes de construir o novo nos três pontos de reconstrução (troca de monitor, troca de desktop, recuperação de erro).
- **Seleção de monitor divergente DRM×RandR no vmwgfx**: o inventário Linux reporta `DeviceName` pelo conector DRM (`Virtual-1`) enquanto o RandR nomeia a saída `Virtual1` — a seleção enviada pelo console falhava sempre nesse driver. A resolução ganhou segundo passe com comparação normalizada (sem pontuação); corrigido e revalidado na VM Ubuntu dedicada.

### Validação

- Ensaio Linux em VM real (Ubuntu 24.04/VMware, GNOME/Xorg, vmwgfx): captura estática, streaming, `set_control`, `mouse_move` verificado por `xdotool`, teclado e rolagem verificados por `xinput test-xi2`, seleção por nome RandR (exata e normalizada), recusa correta com sessão bloqueada.
- Troca de monitor em voo no helper h264: `all → \\.\DISPLAY2 → primary → all` com backend DXGI recriado sem fallback GDI; seleção inexistente falha explicitamente sem derrubar a sessão.
- `go test` de `agents/shared/desktopcapture` e `apps/dmc-server/internal/httpapi` verdes; `cargo test` do helper 5/5; `tsc --noEmit` do admin-web limpo.
- Build completo por `tools/build-windows-installers.ps1 -Version 0.8.10`: fork-build legado dentro do pipeline principal, gerando os 3 MSIs + 4 DEBs + 7 manifestos Ed25519 — todos verificados criptograficamente com a chave pública de release (`windows/x64`, `windows/x64-legacy`, `linux/amd64`, `linux/arm64` para agentes; `windows/x64`, `linux/amd64`, `linux/arm64` para servidor).
- SHA-256 dos artefatos: servidor Windows `ed16c2e00b4308a60edfbbf22033edca96c5a771e2b2cbfe26a9ae028e62b2a3`, agente Windows `5b8c13547b416ade94518cf31c4958916ede36c555ce0ed07c346cf4ab5531ac`, agente Windows legado `a7d28640bff8e12df5a513b1bc203d088f1fd37807bb3089d5f6d6406cfe21cb`, servidor DEB amd64 `478f51e56090c6adeaa160c47fb318532ae96fc1da38cb9d5b46ee2c3acd98ef`, servidor DEB arm64 `48c8811d30be8500073c88bf55b0f849b2819ff93bd9168c01a5ffe2cece963f`, agente DEB amd64 `e2bae5f58efd94ec2ff86a663e5d2b9d02bb4b5ab4a8cf7a1b239b89826d501e`, agente DEB arm64 `7cb4d5e7c6bb1d69a8dd268312612f9dea035a7ac9818ef10c339ac3f29ce0e9`.

## [0.8.9] — 2026-12-28 — seleção de sessão na visualização remota, gating de capacidade no terminal e tolerância a compat-shim no MSI

### Adicionado

- **Capacidade de plataforma por permissão no acesso remoto** (`supported` em `DeviceRemoteAccessDecision`): o endpoint `GET /devices/{id}/remote-access` passa a informar, além da decisão RBAC (`allowed`), se a plataforma/sabor do agente suporta cada operação — hoje a única lacuna permanente é o **terminal remoto no sabor legado Windows NT 6.x** (`os_arch=x64-legacy`), que não dispõe de ConPTY. O console usa o campo para **ocultar a aba "Terminal remoto"** em dispositivos sem suporte, em vez de oferecer uma ação fadada a falhar; a página dedicada de terminal mostra "O agente deste dispositivo não oferece terminal remoto nesta plataforma" quando acessada por link direto.
- **Recusa explícita de terminal no sabor legado**: `POST /devices/{id}/terminal` responde `409 terminal_unsupported` com mensagem explicativa para agentes `x64-legacy` — defesa em profundidade independente da interface. Contrato OpenAPI documenta `DeviceRemoteAccessDecision.supported`.
- **Seleção de sessão interativa na visualização remota**: em hosts multi-sessão (RDS/servidores de terminal, como Windows Server 2012 R2 com sessões RDP concorrentes) a barra da visualização ganha o seletor **Sessão**, que lista as sessões interativas reportadas pelo agente (`user_sessions`, com usuário, tipo console/RDP e ID WTS) além da opção automática. O novo campo `session_selection` de `DesktopStreamStart` direciona o helper de captura para a sessão escolhida — exige agente 0.8.9 ou superior; abaixo dela o servidor recusa com `409 session_selection_unsupported` em vez de abrir a sessão errada silenciosamente.

### Corrigido

- **Captura/streaming de desktop escolhia sessão arbitrária em hosts multi-sessão**: `selectWindowsCaptureSession` pegava a primeira sessão com usuário na ordem da enumeração WTS, o que em servidores de terminal podia abrir uma sessão RDP qualquer em vez da tela do console. O modo automático passa a preferir a sessão presa ao console físico (`WTSGetActiveConsoleSessionId`) — mesmo em pré-logon ela exibe o desktop de logon, capturável e caminho do logon remoto — mantendo a regra anterior como fallback quando não há sessão de console na enumeração.
- O painel **Downloads locais de agentes** diferencia o pacote do sabor legado: o rótulo passa a ser derivado da arquitetura (`Windows x64 legado (MSI)` para `x64-legacy`) em vez de "Windows x64 (MSI)" para todos os pacotes Windows.
- **Autoatualização do agente legado**: o validador de plataforma do agente Windows rejeitava fixamente qualquer pacote com `arch != "x64"`, o que faria o agente `x64-legacy` recusar a própria atualização. A verificação passa a derivar do sabor reportado (`expectedUpdateArch`: `x64-legacy` no legado, `x64` normalizado no moderno), mantendo a proteção anti-brick do ADR 0007 nos dois sentidos.
- **Bloqueio falso da `LaunchCondition` sob camada de compatibilidade**: quando o `msiexec` executa no contexto de um processo com version-lie shim (modo de compatibilidade), o Windows Installer reporta `VersionNT64` falsificado — agentes modernos em Windows 10/11 recebiam `1603` ao tentar aplicar a atualização porque o pacote "via" NT 6.3. Os MSIs de agente (moderno e legado) ganham verificação independente: `AppSearch` lê `HKLM\...\CurrentVersion\CurrentBuildNumber` do registro — que shims não interceptam — e a condição passa a aceitar o build real como alternativa ao `VersionNT64`.

### Validação

- `go test` dos módulos Go verdes; `tsc --noEmit` + `vite build` de admin-web e portal-web (com SSR/prerender) limpos; 6 testes novos cobrem a matriz de seleção de sessão (`chooseWindowsCaptureSession`): preferência pelo console, console sem usuário, fallback para a primeira sessão ativa, seleção explícita válida, rejeição de sessão inexistente/desconectada e modo pré-logon.
- Build completo por `tools/build-windows-installers.ps1 -Version 0.8.9`: o fork-build legado rodou dentro do pipeline principal (Go 1.20.14 detectado), gerando os 3 MSIs + 4 DEBs + 7 manifestos Ed25519 — todos verificados criptograficamente com a chave pública de release (`windows/x64`, `windows/x64-legacy`, `linux/amd64`, `linux/arm64` para agentes; `windows/x64`, `linux/amd64`, `linux/arm64` para servidor).
- Correção da `LaunchCondition` validada em campo antes do corte da release: MSI 0.8.8 reconstruído com o `AppSearch`/`REAL_OS_BUILD` e manifesto assinado com a chave de release, aplicado como hotfix no diretório `updates/windows/x64` do servidor de laboratório — atualizações removidas do bloqueio 1603 em agentes Windows 10 e 11 sob version-lie shim.
- SHA-256 dos artefatos: servidor Windows `49f1cc3762a7102b7833ed7446f3f9ea1cdf609c2ab1f625f2dbb64295f1e3b1`, agente Windows `4a9888e25fed84fecb9a7bd3921dce152250d1da632f73c13128846f4faeefe8`, agente Windows legado `bfbcbdfe7462f5998b43d739344adb3f5c2785d4f310a30744b88a2fc0387046`, servidor DEB amd64 `dbdb11d46ef51d893670129db80171f803ddd1b25b1aa7d1c9182c09512efeac`, servidor DEB arm64 `c5c4c5ecf0fb4f1d74071bbcd13c9ddd9b9b6106514e75ef7c9398979c86fc0f`, agente DEB amd64 `a63c5fad23e1dc5ed429e113b296b023190f48119a6aff5d6e217497c0658f24`, agente DEB arm64 `2ae8a8ea3377c7d8b6c384b1831eca41e5e8c3e1851672ab1be0f7cc342eebfb`.

## [0.8.8] — 2026-12-28 — pacote do agente legado NT 6.x produzido e distribuído

### Adicionado

- **Pacote do sabor legado do agente Windows** (`tools/legacy/`): build reproduzível do `dmc-agent` para NT 6.x (Windows Server 2012 R2, Windows 7–8.1) conforme ADR 0007 — `build-legacy-agent.ps1` cria um fork efêmero do monorepo, aplica `patches/legacy-agent.patch` + overlays de shims (`os.Root` → `fileRoot`, `slog` → `newJSONLogger`, `GetIfTable2Ex` → `GetIfTable2` via `iphlpapi.dll`, `max` → `maxInt64`) e compila com Go 1.20.14 e módulos pinados da era Go 1.20 (x/sys v0.17.0, x/crypto v0.19.0, protobuf v1.32.0, x/image v0.15.0). O agente legado declara `os_arch=x64-legacy` por injeção ldflags de `main.reportArch` (padrão `runtime.GOARCH`), alimentando o domínio de atualização separado. Binário gerado com PE `OSReq=6.1`, aceito pelo loader de NT 6.x.
- **MSI do agente legado** (`packaging/windows/agent-legacy.wxs`): mesmo `UpgradeCode` do pacote moderno (migração entre sabores por upgrade majoritário), `LaunchCondition` reduzida a NT 6.1 e `ProductName` distinto ("Anducore DMC Agent (legado)").
- **Integração do sabor legado no build de release**: `tools/build-windows-installers.ps1` invoca o fork-build quando o SDK Go 1.20.14 está presente (`%USERPROFILE%\sdk\go1.20.14`), produzindo `Anducore-DMC-Agent-<ver>-x64-legacy.msi` e o manifesto Ed25519 `windows/x64-legacy/agent-update.json` embutidos no MSI do servidor (`UpdatesX64LegacyFolder`/`LegacyUpdateFiles` no `server.wxs`). `-SkipLegacyAgent` ou ausência do SDK deixam o diretório vazio com aviso — o seletor de deploy falha explicitamente em alvos NT 6.x, sem regressão.
- **MSI legado no catálogo do portal**: `tools/release/export-portal-artifacts.ps1` exporta o sabor `x64-legacy` quando produzido, com descrição de uso restrito a sistemas anteriores ao Windows 10/Server 2016 e conjunto reduzido de recursos — download manual passa a ser possível além da seleção automática na implantação remota.

### Validação

- `go test ./apps/dmc-server/...`, `./apps/portal-api/...` e `./packages/...` verdes; `tsc --noEmit` + `vite build` de admin-web e portal-web (com SSR/prerender) limpos.
- Build completo por `tools/build-windows-installers.ps1 -Version 0.8.8`: o fork-build legado rodou dentro do pipeline principal (Go 1.20.14 detectado), gerando os 3 MSIs + 4 DEBs + 7 manifestos Ed25519 — todos verificados com a chave pública de release (`windows/x64`, `windows/x64-legacy`, `linux/amd64`, `linux/arm64` para agentes; `windows/x64`, `linux/amd64`, `linux/arm64` para servidor).
- SHA-256 dos artefatos: servidor Windows `8ff04429dfb5a69967b3eca6ba60861562d9d02e1f29bfa59115006de7268bfb`, agente Windows `e7f6c516fa67aab86acb70292281f41c4b02c0a0fcea5a51bfd17b04e21d1a99`, agente Windows legado `a7127e4c737e4227876db15415fd7237d8081834c55c6eabbcd88bb429a2184e`, servidor DEB amd64 `e81f50822ee09b912edb7706fc35acdf3826fc00434681a973c7e807695f9cf4`, servidor DEB arm64 `d2799376d53cdfebbce08e58535c9dbcd72d82afe4082932b495438ae631e784`, agente DEB amd64 `e750ccf639f83991938c5996ecccc70784f7e61b3aa489b65712f1c5d48ffb45`, agente DEB arm64 `47bd314be3133dac3471183e22a62cb4019c0b2610b1c1e590911632c61052e0`.

## [0.8.7] — 2026-12-28 — seleção automática de pacote por SO do alvo, término comercial da assinatura e console mais compacto

### Adicionado

- **Implantação remota Windows com detecção de SO do alvo e seleção de sabor do pacote** (ADR 0007): antes de copiar/instalar, o fluxo consulta a versão de NT do destino — WinRM via `[Environment]::OSVersion` + `Win32_OperatingSystem.Caption`; SMB/RPC via `ver` executado pelo mesmo serviço SCM temporário — e escolhe entre o pacote moderno (`x64`, piso Windows 10/Server 2016) e o pacote do sabor legado (`x64-legacy`, toolchain Go 1.20 para NT 6.x como Server 2012 R2). Alvo legado sem pacote legado publicado falha com mensagem explicativa, substituindo o erro 1603 genérico observado em campo. Detecção indisponível recai no pacote moderno, sem regressão.
- **Domínio de atualização `windows/x64-legacy`** entre as plataformas de pacotes de agente: manifesto e download por `/api/v1/agent-updates/windows/x64-legacy/download`, artefatos de implantação e flag `windows_legacy_msi_available` nas capacidades remotas. A separação de domínio impede que agentes legados recebam o binário moderno em autoatualização — que o loader de NT 6.x rejeitaria (erro 193).
- **`LaunchCondition` de piso de SO no MSI do agente** (`Installed OR VersionNT64 >= 1000`): instalação manual do pacote moderno em Windows anterior a 10/Server 2016 falha com mensagem orientando o uso do pacote legado, em vez do rollback 1920/1603.
- **`subscription_ends_at` no token de licença**: o portal passa a emitir no claim a expiração comercial da assinatura — o término mais distante entre os períodos pagos vigentes e concessões promocionais ativas, incluindo o fim da tolerância de 7 dias em inadimplência — distinto de `expires_at`, que é a validade técnica do token para renovação. Licenças sem capacidade comercial com término conhecido (gratuita, ilimitada sem data) omitem o campo.
- **Painéis colapsáveis no console** (`Panel` com `collapsible`/`defaultCollapsed`): formulário de novo lote de implantação, acompanhamento de lote, histórico de implantações e downloads locais de agentes abrem recolhidos ou recolhíveis, reduzindo o comprimento das páginas operacionais.
- **Menu de ações rápidas na página de grupos**: cada grupo ganha um menu contextual (renomear, editar membros, excluir, atalho para a lista de dispositivos filtrada pelo grupo) e a página passa a destacar dispositivos sem grupo.

### Alterado

- O status de licença do servidor expõe `subscription_ends_at` (ms) e a página de licenciamento do console substitui o cartão "Expiração do token" por **"Fim da licença"**: mostra a data do término comercial com tom de alerta (verde/âmbar ≤7 dias/vermelho encerrado) e a validade técnica do token passa aos detalhes. `licenciamento.md` §8.3 documenta o novo claim.
- `installationCapacity` no portal-api retorna também o término comercial agregado (`endsAt`), reutilizado por `issueLicenseToken`; a régua de contribuição de capacidade (`subscriptionContributesCapacity`) permanece a única fonte de elegibilidade.
- Contrato OpenAPI atualizado para 0.4.2: `LicenseStatus.subscription_ends_at` documentado e a `info.description` citada como escalar — o YAML estava inválido desde a 0.8.6 por `:` em escalar não citado.

### Contexto

- Decisão em `docs/adr/0007-agente-windows-sabores-moderno-legado.md`: o agente Windows passa a ter dois sabores de build de uma mesma codebase — a homologação do build legado com Go 1.20.14 compilou com ~250 linhas de shims e gerou binário com PE `OSReq=6.1`, aceito pelo loader de NT 6.x (o binário atual declara 10.0, origem do erro 193 no 2012 R2). Lacuna conhecida do sabor legado: terminal remoto via ConPTY (exige Windows 10 1809+). O pacote legado ainda não é produzido nesta versão — o seletor falha explicando quando necessário.

### Validação

- `go test ./apps/dmc-server/...`, `./apps/portal-api/...` e `./packages/...` verdes — incluindo `windows_flavor_test.go` (seleção de pacote por NT/caption/`ver`), `TestLicenseStatusReportsSubscriptionEndsAt` no servidor e os asserts de `subscription_ends_at` no fluxo de billing do portal.
- `tsc --noEmit` e `vite build` limpos em admin-web e portal-web.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.8.7 gerados com manifestos Ed25519 de atualização assinados — as seis assinaturas (3× `dmc.agent.update/v1` + 3× `dmc.server.update/v1`) verificadas criptograficamente na estação com a chave pública de release. SHA-256: servidor MSI `91f265d06569918d2997f8e44599c8caeb13abf030667caf702afbf91ab84914`; agente MSI `7a79693474424e696986eacbaec7af7944595168cb21024e2f731490e65122de`; servidor DEB amd64 `268396c0307c02c5bdb70d336e5052062e545b87f943e4d9e3e8696655d2e1be`; servidor DEB arm64 `e046727ee1a65e2be3a03743f392f411f5100171436745261f29216988d14af0`; agente DEB amd64 `d5b939f23336fd2ede1a4602d082dd39fbb9bbecce49d711f34a279e64c81847`; agente DEB arm64 `660aa67f2edc48c5184607309b873f647421e8e89818788406104052c66f0853`.

## [0.8.6] — 2026-12-28 — papel local `manager`: administração completa sem gestão de usuários

### Adicionado

- **Novo papel de usuário local `manager`** (migração `000031_user_role_manager.sql`): quarto papel do servidor, com os mesmos poderes administrativos de `admin` sobre dispositivos e a instalação — aprovação/remoção de dispositivos, grupos, políticas de consentimento e de arquivos, concessões e exceções RBAC, licenciamento, backup, auditoria, implantação remota, atualizações de agentes/servidor e configurações da instalação — mas **sem administrar usuários locais**: `POST /users`, `PATCH /users/{id}`, `POST /users/{id}/password` e `POST /users/{id}/mfa/reset` permanecem exclusivos do papel `admin`. `GET /users` fica disponível ao manager em somente leitura, necessário para configurar exceções de acesso por usuário. Na matriz RBAC de arquivos e de acesso remoto o manager compartilha o acesso irrestrito do administrador e não pode ser alvo de concessões ou exceções.

### Alterado

- `requireRole` tornou-se variádico e as rotas administrativas do `/api/v1` passaram a aceitar `admin` e `manager`; os bypasses de concessão dos handlers migraram de `role == "admin"` para o helper `hasFullAccessRole`. Contrato OpenAPI atualizado para 0.4.2.
- Console administrativo: navegação, atalhos e páginas operacionais passaram a usar a noção de acesso completo (admin + manager); somente a área **Usuários locais** permanece exclusiva de `admin`. O painel de usuários oferece `manager` no seletor de papel e explica o perfil.
- A migração `000031` reconstrói `users` pelo padrão `CREATE users_new → INSERT → DROP → RENAME` com `defer_foreign_keys`, após a variante clássica `RENAME TO users_old` expor a reescrita silenciosa de FKs das demais tabelas — lição registrada em `docs/decisions/problemas-e-solucoes.md`.

### Validação

- Suíte `go test ./apps/dmc-server/...` verde, incluindo `TestManagerRoleAdministration`: manager lista usuários, recebe 403 nas quatro mutações de administração de contas e opera endpoints administrativos.
- `tsc --noEmit` e `vite build` do admin-web limpos.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.8.6 gerados com manifestos Ed25519 de atualização assinados. SHA-256: servidor MSI `51e0c1f4d5a0fb4fb6da6892626cdedecfd218942d3639cb2bc7c5fe09752031`; agente MSI `6901d9a4e7042a87168e247e834968a9d9e21056e3dfb79617556286f017c245`; servidor DEB amd64 `688e50288e10cddb4464ba6b39f1c7e0a366dcbb8be3af436b6f1e5bc28399e5`; servidor DEB arm64 `2b3040745211bb7f1f464768e7eeca3f52b857d3b9706d50fc756c60de4e60fb`; agente DEB amd64 `b6bd21cd5fb5960cc670aa300c2c1d3036b66843644b2d244b795af7217b538b`; agente DEB arm64 `5a574a173789cebc0da3d519015384aa98a8abb4c6b6a6504f0f1fb00a4cc45c`. A publicação operacional no portal de produção permanece etapa separada.

## [0.8.5] — 2026-12-27 — controle remoto Linux X11, seleção de monitores Linux e compositor DXGI multi-output

### Adicionado

- **Controle de mouse e teclado em agentes Linux X11** (injeção XTEST): o pipeline jpeg-tiles ganhou injeção legítima pela extensão XTEST — o mesmo papel do `SendInput` no Windows, executado dentro da sessão gráfica do usuário com as credenciais e o ambiente dela (`DISPLAY`/`XAUTHORITY`), sem privilégio adicional. Coordenadas normalizadas em [0,1] são traduzidas exclusivamente pela geometria publicada pela própria captura — a região da janela raiz efetivamente entregue no quadro — e eventos fora dela, frações inválidas ou geometria ausente são descartados, nunca saturados para a borda. O mapa de botões do servidor X é consultado para compensar inversão primário/secundário de mão esquerda (clique lógico primário segue primário — mesmo compromisso do `SM_SWAPBUTTON`), a rolagem é emitida como cliques de botão 4–7 com acumulador para deltas finos e o teclado traduz scan codes PS/2 set 1 para keycodes X pelo mapeamento evdev+8, incluindo a tabela de códigos estendidos E0 (setas, navegação, modificadores direitos, Meta, menu de contexto). A governança é a mesma do Windows: controle inicia desligado, exige ação consciente `set_control`, permissão `desktop_control`, auditoria por transição e agente mínimo 0.8.5 — gate aplicado nos dois canais (`set_control` do jpeg-tiles e botão do console). Sessões Wayland não produzem helper de streaming e portanto não oferecem o caminho de controle nesta etapa.

- **Seleção de monitores em Linux via RandR**: o helper X11 passa a aceitar a mesma seleção do Windows — `primary` (saída primária do RandR, com recuo para a raiz inteira quando não há primária configurada), `all` (raiz completa) ou nome de saída (`eDP-1`, `HDMI-1`, `XWAYLAND0`, `screen`...) resolvido pelo CRTC associado e recortado pela raiz real. A resolução se repete a cada frame: mudança de topologia atualiza a região e saída que desaparece falha explicitamente em vez de continuar capturando/injetando por região abandonada. O inventário de displays Linux passou a reportar `DeviceName` com o nome do conector DRM — coincidente com o nome RandR na maioria dos drivers — servindo de identificador operacional no console. A resolução no agente aceita o nome exato ou a forma normalizada (sem pontuação), cobrindo drivers cujos nomes divergem entre DRM e RandR — o vmwgfx do VMware reporta conector `Virtual-1` e saída `Virtual1`, divergência encontrada na validação em VM real. O servidor aceita nomes de saída Linux na gramática de `monitor_selection` e exige agente 0.8.5 para seleção explícita em Linux; o console habilita o dropdown sob a mesma condição.

- **Compositor DXGI multi-output no helper Windows** (`dxgi_multi.rs`): o modo "todos os monitores" deixa de depender do BitBlt GDI da área virtual inteira — a otimização por composição prevista no ADR 0006 chega agora. Uma thread de captura por saída DXGI anexada ao desktop, cada qual com dispositivo D3D11 do próprio adaptador (monitores em GPUs diferentes nunca compartilham recursos) e `AcquireNextFrame` bloqueante preservando CPU ~zero em tela estática. Dirty/move rects copiam somente as linhas alteradas para o acumulador de cada saída; o compositor dorme no canal de notificações, funde as linhas sujas de cada acumulador no canvas do espaço virtual — a única cópia por quadro é proporcional à área alterada, não à área total — e entrega a imagem acumulada com o mapa de linhas sujas que já limita a conversão NV12. A topologia é reenumerada a cada 2s e qualquer mudança de conjunto/posição/dimensão reconstrói os workers; `ACCESS_LOST` recria a duplicação daquela saída; saída rotacionada ou falha irrecuperável condena o backend para o fallback GDI existente — mesmo contrato do mono-output. Hot-plug é arbitrado pela enumeração, não pelo erro do worker: saída desanexada mata o `AcquireNextFrame` com `INVALID_CALL` (não `ACCESS_LOST`), e o óbito força reenumeração imediata com janela de assentamento — assinatura nova reconstrói, assinatura estável após a graça reconstrói os workers (duplicações invalidadas pela transição, como no modo clone), e só óbitos recorrentes condenam. Origens negativas e posições/resoluções heterogêneas são compositadas sobre o espaço virtual; o desktop seguro segue GDI por construção. Validado em dual-monitor físico real (2560×1440 + 1920×1080 com deslocamento vertical, área virtual 4480×1440): canvas compósito inspecionado pixel a pixel com o conteúdo correto e o recorte correto de cada saída, seleção por nome de dispositivo (`\\.\DISPLAYn`) verificada e coordenadas de input confirmadas contra a posição real do cursor no espaço virtual completo.

### Alterado

- **Dimensões reais do drawable X11 lidas por `GetGeometry`**: `ScreenInfo.WidthInPixels/HeightInPixels` pode ficar desatualizado em raízes compostas — o XWayland do WSLg reportava dimensões que não correspondiam ao drawable e `GetImage` falhava com `BadMatch`. A captura estática e o helper de streaming passam a consultar `GetGeometry` para o tamanho efetivo da raiz.

### Validação

- `cargo build`/`cargo test` do helper Rust verdes (5/5); `go vet`/`go test` dos pacotes tocados verdes no Windows; cross-build `GOOS=linux` do agente e do pacote de testes verde.
- **Validação real do pipeline Linux X11 em WSL (Ubuntu) com servidor X dedicado**: a raiz XWayland do WSLg não é capturável por `GetImage` (raiz composta sem backing — limitação do WSLg, não do produto), então o ensaio usou `Xvfb` 1600×900, que reproduz o mesmo protocolo de uma estação real: captura estática devolveu PNG íntegro; o helper de streaming produziu frames de tiles nas seleções `all`, `primary` e saída nomeada `screen` (RandR); um `mouse_move` injetado moveu fisicamente o ponteiro para as coordenadas calculadas (fração 0.1/0.2 → pixel 160,180 confirmado por `QueryPointer` ao vivo); eventos de tecla (scan code 30, press+release) foram injetados sem erro. Suíte completa `desktopcapture` verde no binário cross-compilado executado na distro.
- Validação de campo em estação Linux real e em topologia multi-monitor física fica agendada com o operador — a matriz humana (arraste, rolagem fina, DPI divergente, destro/canhoto real) será exercitada nesse retorno.

### Não entregue nesta versão

- **Streaming Wayland via PipeWire/portal RemoteDesktop (R2)**: a frente exige sessão Wayland real com `xdg-desktop-portal` + PipeWire, ausentes no laboratório local (WSLg não expõe o portal). Em Wayland o agente segue declarando indisponibilidade de streaming em vez de oferecer caminho parcial — implementação permanece na fila.

## [0.8.4] — 2026-12-25 — política de consentimento em três níveis e acesso remoto sem indicação local

### Adicionado

- **Política de consentimento local por grupo de dispositivos**: nova tabela `device_group_consent_policies` (migração `000030`) e endpoints `GET/PUT/DELETE /device-groups/{id}/consent-policy`, restritos a administradores e auditados (`device_group.consent_policy_updated`/`removed`). A política de consentimento passa a resolver em três níveis com precedência **dispositivo > grupo > global**: a exceção do grupo vale para todos os membros sem exceção própria e perde somente para a exceção individual do dispositivo. Tempo limite nulo em um nível herda o tempo limite do nível seguinte que o defina. Quando um dispositivo pertence a vários grupos com política, vale o modo mais protetivo do usuário local (`consent` > `notify` > `disabled`) e, em empate de modo, o menor tempo limite definido. `GET /devices/{id}/consent-policy` passa a reportar `source` (`device`/`group`/`global`) e a política de grupo vencedora.
- **Painel de consentimento por grupo no console** (admin-web): novo bloco "Consentimento local" em cada grupo da página Grupos, com os mesmos três modos e herança do global. O painel de consentimento do dispositivo passa a exibir a fonte da política efetiva (exceção própria, grupo com nome ou política global).
- **Acesso remoto verdadeiramente sem indicação local**: no modo `disabled`, o agente deixa de exibir a faixa persistente de sessão de área de trabalho — até a 0.8.x ela aparecia em qualquer modo por decisão de segurança. A supressão exige agente 0.8.4 ou superior: agentes anteriores, que não sabem suprimir a faixa, são recusados com `409 silent_desktop_unsupported` em streams `disabled` para não quebrar a promessa do modo. Terminal, comandos e capturas em `disabled` seguem sem aviso em qualquer versão. O acesso sem supervisão continua exigindo a permissão `unattended` do operador além da permissão base.

### Alterado

- **Indicação local `notify` é o novo padrão de fábrica**: instalações que nunca gravaram `server-settings` passam a indicar localmente as operações remotas em vez de operar silenciosas; valores persistidos inválidos também normalizam para `notify` — a falha sempre pende para a indicação, nunca para o silêncio. Instalações que já haviam gravado `disabled` explicitamente não são alteradas. Agentes anteriores a 0.2.24 passam a ser bloqueados por padrão até que a política seja rebaixada conscientemente.

### Validação

- Suíte `go test ./apps/dmc-server/...` e `go test ./agents/...` verdes — incluindo novos testes de CRUD, precedência e desempate multi-grupo da política de consentimento; testes de pipeline que assumiam o padrão antigo passaram a declará-lo explicitamente.
- `tsc --noEmit` e `vite build` do admin-web limpos.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 de servidor/agente gerados com manifestos Ed25519 de atualização assinados (seis, entre `dmc.agent.update/v1` e `dmc.server.update/v1`) e verificados na estação com a chave pública de release. SHA-256: servidor MSI `82dabd370477d99639d1f15548eb4519fa2e933696c05e670b7f2e1e0ca638ed`; agente MSI `06d2a739cb26980848230800cffcb560a90ec37f0d728d09acc895b7a837a531`; servidor DEB amd64 `461a7a347c3099d776ff8da8a136989e2d8881c15d63c0df0bdf9f12ad083f98`; servidor DEB arm64 `4ee4359e30a18eda424193ea9bf7d502bac76367dc520317ff2e963853b92a97`; agente DEB amd64 `96026a3765aca799d72da56a99ec29b88937883fe657dcddd91609808593ff10`; agente DEB arm64 `62ab523d7c55d3bf53ad19ebb1e9df4092cd9868f5c242d10fd60fec2032e929`.
- Publicação operacional no portal de produção concluída no mesmo dia: pacote `portal-artifacts-0.8.4.tar.gz` SHA-256 `4b35a38c03864d90bcd46bc9551df7767df8601314315276515a03534010fc78`, catálogo ativado atomicamente com verificação SHA-256 dos seis artefatos dentro do container (6/6 íntegros), remoção dos seis artefatos 0.8.2 não referenciados após confirmação dos hashes no backup `artifacts-backup-pre-0.8.4-20261225T155437Z` e stack completa recriada nas imagens `anducore/*:0.8.4` (health `0.8.4`, monitor 15/15). Registro operacional completo em `docs/runbooks/portal-api-desenvolvimento.md` §6.11.62.

## [0.8.3] — 2026-12-24 — monitoramento tolerante a janelas de deploy

### Portal (deploy contínuo, sem artefato versionado)

- **portal-monitor deixa de disparar alertas falsos durante deploys**: até a 0.8.2, cada `docker compose up -d --build` recriava a stack e o monitor rodava a primeira verificação antes dos demais containers ficarem healthy — o deploy da 0.8.1 gerou três e-mails de falha (`containers`, `api-externa`, `tls`) seguidos de recuperação menos de um minuto depois. Três proteções absorvem a janela normal de recriação sem silenciar falhas reais: espera de arranque antes da primeira rodada (`MONITOR_STARTUP_DELAY_SECONDS`, 120s); janela de acomodação na verificação de containers, que trata `ausente`/`parado`/`starting` como transitórios e re-sonda a cada `MONITOR_SETTLE_POLL_SECONDS` (15s) até `MONITOR_SETTLE_MAX_SECONDS` (120s) — `unhealthy` após o `start_period` do healthcheck segue imediato; e segunda sondagem de `api-externa` e `tls` após `MONITOR_EXTERNAL_RETRY_SECONDS` (60s) quando a primeira falha. Falhas reais continuam alertando, apenas 1–2 minutos depois. Variáveis documentadas em `infra/portal/docker/.env.example` e no runbook §6.11.2.

## [0.8.2] — 2026-12-24 — link de suporte no console e contagem agregada de dispositivos no licenciamento

### Adicionado

- **Contagem agregada de dispositivos na renovação de licença (servidor + portal)**: o servidor DMC passa a incluir `device_count` no corpo de `POST /api/v1/licenses/renew` — apenas a quantidade de dispositivos gerenciados (`CountManagedDevices`), sem nenhuma informação sobre os dispositivos. O portal persiste em `installations.reported_device_count`/`devices_reported_at` (migração 000009) e expõe no painel interno. **Medida exclusivamente para controle das licenças distribuídas**: o dado coletado é somente o número de dispositivos ativados na instalação — nenhum identificador, nome, endereço ou métrica individual de dispositivo é transmitido ou armazenado. Servidores antigos que não enviam o campo seguem funcionando normalmente (campo opcional, validado `0..10.000.000`).

- **Link de suporte no console do servidor local** (admin-web, commit `7e50b7f`): grupo "Ajuda → Suporte" na barra lateral abre `portal.anducore.com/#/suporte/solicitacao` em nova aba.

### Portal (deploy contínuo, sem artefato versionado)

- Painel interno `#/admin`: filtro "Somente ativas" em Contas (instalação ativa com contato ≤12 meses); tabela de Instalações ganha colunas de capacidade licenciada (gratuita + comercial), dispositivos em uso reportados, plano vigente e validade da licença; primeira coluna exibe URL pública + ID da instalação (o nome é fixo "Servidor DMC" por ora). Limpeza das contas de teste `@example.com` em produção.

### Validação

- `go test` portal-api (`internal/store`, `internal/httpapi`) e dmc-server (`internal/httpapi`, licenciamento) verdes; builds `portal-web` e `admin-web` limpos. Um teste WebRTC do dmc-server (`TestDesktopStreamH264RTCSignalingAndRelay`) falhou uma vez na suíte completa e passou isolado — flake temporal conhecido, sem relação com a mudança.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 de servidor/agente gerados com manifestos Ed25519 de atualização assinados (seis, entre `dmc.agent.update/v1` e `dmc.server.update/v1`). SHA-256: servidor MSI `d532085bc62fdfb66e48ca1eacfccf15ddcfec070374b303162366240fce9c6d`; agente MSI `ae7dda6720e9201c0d884e2131d2b6430c59bc852f53c1f23f3215ff75f21286`; servidor DEB amd64 `f74494abb3c17bbdb09c227346f8cc6976fc2d607cd694dc5133b3d2e524a98d`; servidor DEB arm64 `5fac18a65fafe5132b574d3cb6918e99201a7b0b17c9ecba6fc0caacaca84b64`; agente DEB amd64 `4d1bed570b7467a2b87c55ed5366eb4b5772ab3946c6fceec401d0aad11d69cd`; agente DEB arm64 `56fdb5f85ed31c842029e8690cf8076db49ff1e8f813f465b7b088a2eca95c3f`.
- Publicação operacional no portal de produção concluída no mesmo dia: pacote `portal-artifacts-0.8.2.tar.gz` SHA-256 `b5d1c72f18d8d80f9047393bd67fc829f073a09c11df5d69b10c1393558117e5`, catálogo ativado atomicamente com verificação SHA-256 dos seis artefatos dentro do container (6/6 íntegros) e remoção dos seis artefatos 0.8.1 não referenciados após confirmação dos hashes no backup `artifacts-backup-pre-0.8.2-20261224T145644Z`.

## [0.8.1] — 2026-12-23 — correção do input remoto H.264 em rajadas de eventos

### Corrigido

- **Parser de stdin do helper H.264 não perde mais mensagens concatenadas**: a thread de controle do helper Rust parseava o buffer inteiro com `serde_json::from_slice`, que exige um único valor JSON no slice. Quando o pipe do Windows coalescia várias mensagens de controle num mesmo `read()`, o erro de *trailing characters* caía no caminho de ressincronização que remove um byte por iteração — destruindo todas as mensagens anteriores à última do buffer. O parser agora usa o `StreamDeserializer` como fonte primária: cada `next()` consome exatamente um valor e `byte_offset` drena só o consumido; `Err` com `is_eof` aguarda mais dados (mensagem parcial) e erro não-EOF mantém o ressincronismo byte a byte para ruído real. Sintomas resolvidos: rajadas de teclas entregavam só a primeira; cliques `down`+`up` no mesmo read perdiam o `down` e não registravam clique (intermitência aparente, explicando cliques que "não pegavam" dentro de janelas); aceleradores modificados como `Alt+N` no prompt UAC não surtiam efeito porque as quatro transições chegavam coalescidas. `mousemove` parecia funcionar porque só a posição mais recente importa. O pipeline jpeg-tiles (helper Go com `json.Decoder` de stream) já era correto e não mudou. Rastreabilidade completa na entrada do parser de stdin em `docs/decisions/problemas-e-solucoes.md`.

### Validação

- `cargo test --release` do helper verde (5/5); `go test ./agents/shared/desktopcapture` verde.
- Validação em campo no mesmo dia, com o binário corrigido instalado sobre o agente 0.8.0 da estação: rajada de seis eventos de tecla num tick digitou `fgh` íntegra no Notepad; clique `mousedown`+`mouseup` no mesmo tick abriu o menu Arquivo (UIA `Expanded`); `Escape` o fechou; coordenadas exatas (cursor em 69,83 contra alvo 70,84). A instrumentação temporária do relé de input no servidor foi revertida.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 de servidor/agente gerados com manifestos Ed25519 de atualização assinados (seis, entre `dmc.agent.update/v1` e `dmc.server.update/v1`). SHA-256: servidor MSI `9963829beba07fb36e8712685c4e29e17e3b4040a54bbc3939319e248651cee0`; agente MSI `b89d281baeaa0cb763c46dc2b4db89dd7712b7565dafced3c3b5aed1181e849c`; servidor DEB amd64 `9bb4b5ae4ea66a76c72044f4566a9ab8ebc538bc8ed3ac5cca6f0280bb85126b`; servidor DEB arm64 `ee8a7fb05c58565d51db32bb7bdefb24ffb5a65e56b6a756321bc98d606bdc63`; agente DEB amd64 `4094b2d1f5ec946a3ebf39bbdca467e7e09c641b39310e919fd60a895be5653f`; agente DEB arm64 `bcff90b93fc1d5e40f238c84848bfc4d98cfbd49f9ff051937170b3ebd11df9f`.
- Publicação operacional no portal de produção concluída no mesmo dia: pacote `portal-artifacts-0.8.1.tar.gz` SHA-256 `3fd915c59418ac38701fe8a137a4a161046d39a581a2486111164fbbd20998bb`, catálogo ativado atomicamente com pré/pós-validação `verify_artifacts.py` (6/6 íntegros), leitura confirmada dentro do container e remoção dos seis artefatos 0.8.0 não referenciados após confirmação SHA-256 no backup. Consulta/download machine-to-machine com credencial temporária não exercitada nesta publicação — comportamento inalterado desde as validações anteriores.

## [0.8.0] — 2026-12-23 — EULA beta vigente, operação comercial completa do portal e endurecimento R0 do desktop remoto

### Adicionado

- **Etapa 2 do portal — operação comercial completa**: mudança de assinatura em `POST /api/v1/billing/subscriptions/{id}/change` (step-up TOTP) — upgrades e aumentos de quantidade cobrados imediatamente no Paddle com `prorated_immediately`; downgrades e reduções agendados localmente (`pending_*` na assinatura) e aplicados pelo novo job de manutenção ~2h antes do fim do período pago com `do_not_bill`, já que o Paddle não agenda mudanças de itens. `POST .../change/cancel` desfaz a mudança agendada. Alterações a menos de 30 minutos da próxima cobrança são recusadas (janela do provedor). Histórico e faturas: `GET /api/v1/billing/payments` lista cobranças concluídas consultadas ao vivo no Paddle (sem espelho local) e `GET /api/v1/billing/payments/{txn}/invoice` devolve a URL PDF da fatura fiscal. Inadimplência: o campo `past_due_since` orienta lembretes bilíngues em cadência falha → +3d → +7d enviados pelo job periódico, com aviso final e auditoria. Conta: `GET /api/v1/accounts/me/export` gera ZIP de JSONs (perfil, instalações, pedidos, assinaturas, concessões, códigos, auditoria) e `POST /api/v1/accounts/me/deletion` exige e-mail de confirmação + TOTP, cancela renovações no provedor, revoga sessões e anonimiza imediatamente com retenção de 1 ano até o purge pelo job. Painel interno ampliado: `GET /admin/metrics` (agregados + MRR estimado), `GET /admin/abuse-signals` (triagem heurística), `GET/POST /admin/accounts/{id}/notes` e `GET /admin/webhooks` + `POST /admin/webhooks/{id}/reprocess` com step-up. Migração 000008 (`pending_*`, `past_due_since`, `last_dunning_reminder_at`, ciclo de vida da conta, `support_notes`). Interface: formulário de alteração com prévia de cobrança, badge de mudança agendada, painel de pagamentos com faturas, página `#/conta/dados` de exportação/encerramento (bilíngue) e os quatro painéis comerciais no `#/admin` (pt-BR). Fora de escopo por decisão do mantenedor: papéis multiusuário na conta comercial e dados fiscais no portal (permanecem no Paddle). Contrato: `contracts/openapi/portal-api-v1.yaml`.

### Alterado

- **Multi-moeda habilitada no Paddle (Etapa 3)**: as 33 moedas suportadas pelo provedor foram ativadas como conversões automáticas no dashboard sandbox — o checkout detecta a moeda local do comprador e converte o preço-base USD, com saldo consolidado em USD. Nenhum código do portal foi necessário; overrides de preço por país (ex.: BRL redondo) são configuração opcional futura. A mesma configuração deve ser replicada no ambiente live na migração para produção.
- **Dados fiscais — decisão fechada com gatilho de revisão**: a operação é hoje pessoa física (somente CPF); CNPJ só será constituído quando o produto estiver maduro para comercialização a empresas. O portal não armazena dados fiscais (permanecem no Paddle, Merchant of Record) e NF-e não é emitida até lá — revisar na porta de 1.0.0 se surgir demanda B2B brasileira.
- **Papéis multiusuário na conta comercial suspensos por decisão do mantenedor (2026-12-23)**: o portal existe exclusivamente para gerenciar licenças e a operação atual é de responsável único por conta. O desenho de papéis (Account Owner, Billing Manager, License Manager, Technical Contact, Viewer) permanece na spec §2.2 como referência arquitetural e será retomado somente após a conclusão da fila de desenvolvimento — o item sai das pendências acompanhadas.

- **Formulário público de suporte Bug Report / Feature Request (portal)**: `POST /api/v1/support/requests` entrega o conteúdo por e-mail a `support@anducore.com` — assunto prefixado pelo tipo (`[Bug Report]`/`[Feature Request]`) e corpo estruturado em texto simples, sem sistema de chamados nesta etapa. O endpoint é público e também autenticado: com sessão válida, a conta é vinculada ao e-mail automaticamente; visitantes enviam sem identificação. `contact_email` é explicitamente opcional, `locale` registra o idioma da interface e apenas metadados de entrega/falha são registrados em log. Anti-abuso: honeypot `website` (preenchido ⇒ aceite silencioso sem e-mail), limite de 5 envios/hora por IP com teto global e validação de conteúdo. Na página `#/suporte`, a escolha do tipo pré-preenche o modelo de triagem com as instruções obrigatórias da spec (comportamento esperado/observado, passos, versões, particularidades etc. para bug; necessidade, comportamento desejado, beneficiados, contornos e impacto para feature), o formulário é bilíngue pt-BR/en e substitui o painel "central em consolidação". Anexos seguem fora do formulário — canal separado após triagem. Contrato: `contracts/openapi/portal-api-v1.yaml`.

- **Política explícita de acesso unattended** (R0.4 da 0.8.x): nova permissão RBAC `unattended` na matriz de acesso remoto — concessão base por dispositivo para `operator` e exceções `deny`/`allow` por usuário em escopo de grupo ou dispositivo, com a mesma precedência e auditoria das permissões existentes. Sempre que a política efetiva de consentimento do dispositivo está `disabled` — ou seja, nenhum usuário local verá a solicitação — sessões de desktop, snapshots, terminal e execução de comandos exigem a permissão `unattended` além da permissão base da operação; acesso sem supervisão deixa de ser presumido. Administradores seguem irrestritos e as operações no modo marcam `unattended: true` na auditoria. A migração 000029 amplia os CHECKs das tabelas RBAC incluindo também `desktop_control` — já exigida no código de habilitação de input, mas que não podia ser concedida por limitação do schema. Console: a página de permissões de acesso remoto ganha o recurso "Acesso não supervisionado" e o painel de consentimento explica a exigência. Contrato: `contracts/openapi/dmc-server-v1.yaml`.

- **Indicação visual persistente de sessão remota no dispositivo** (R0.3 da 0.8.x): durante qualquer sessão de desktop remoto — em qualquer `consent_mode`, inclusive unattended — uma faixa sempre visível no topo da tela da sessão interativa sinaliza o acesso: âmbar em "visualização remota ativa" e vermelha em "CONTROLE remoto ativo", com identificação do operador remoto. A alternância é ao vivo: o servidor passa a reportar o estado de controle ao agente no novo campo `DesktopStreamUpdate.control_enabled` (proto + rotas `set_control` WebRTC e de streams), e o agente repassa `{"control":bool}` pelo stdin do helper de indicação que roda dentro da sessão do usuário — o aviso repinta sem reiniciar e desaparece com o fim da sessão. Linux já mantinha indicação persistente por sessão gráfica; a distinção visualização/controle acompanha a chegada do controle Linux (R1).

- **Paridade H.264 com desktop seguro/UAC/tela de logon** (R0.2 da 0.8.x): o helper Rust de streaming porta o `followInputDesktop` do pipeline jpeg-tiles — o loop de captura e a thread de injeção acompanham o desktop de input da sessão (`OpenInputDesktop`/`SetThreadDesktop` com a máscara completa incluindo `DESKTOP_JOURNALPLAYBACK`, e comparação contra o desktop real da thread para nunca executar anexação redundante, que corrompe a injeção). Fora do desktop `default` a captura usa GDI BitBlt — DXGI Desktop Duplication não opera sobre o desktop seguro — e cada transição recria o backend por inteiro, porque os objetos de captura pertencem ao desktop em que foram criados. O primeiro quadro após troca força IDR para o decodificador receber referência válida imediata. Falha DXGI só marca o backend como indisponível quando ocorre no desktop `default` — erro de transição não condena o DXGI na volta — e a marcação zera a cada retorno ao desktop normal. Validação de campo em Windows 11 build 26300: transição real Default→Winlogon (SAS)→Default com quadros contínuos, sem tela preta e sem perda de controle; injeção pelo canal do helper operacional durante a transição.

- **Infraestrutura de publicação versionada do EULA beta (portal)**: novo diretório `contracts/legal/` como fonte de verdade dos documentos contratuais — `index.json` registra o ciclo `draft`/`current`/`superseded` e os idiomas de cada versão, e os documentos estruturados (preâmbulo + cláusulas numeradas com parágrafos, listas e notas) são embutidos no portal-api via `go:embed` pelo binding `contracts/legal/legal.go`. Versões publicadas são imutáveis: qualquer alteração contratual é uma versão nova com identificador próprio, condição para que instaladores e avisos de atualização apontem para a versão exata de cada artefato.
- **Endpoints públicos de contratos no portal-api**: `GET /api/v1/contracts/{contract}` (índice com versão vigente, histórico e URLs imutáveis) e `GET /api/v1/contracts/{contract}/versions/{version}?lang=` (documento completo), documentados em `contracts/openapi/portal-api-v1.yaml`.
- **Página pública `#/contrato` no portal-web**: exibe o texto integral da versão vigente com identificador contratual e data de vigência, histórico imutável com links `#/contrato/v/{versão}` e avisos de estado (minuta em revisão / versão substituída). Link adicionado à navegação e ao rodapé.
- **Minuta do EULA beta `beta-1` em pt-BR** (`contracts/legal/eula-beta-1.pt-BR.json`): cobre objeto e versão contratual, definições, concessão e restrições, condições da fase beta, ativação/renovação/tolerância offline, planos e cobrança via merchant of record, privacidade/LGPD com separação de controladoria (portal trata conta/licenciamento; dados operacionais permanecem na instalação), responsabilidades do licenciado, propriedade intelectual, vigência contratual por artefato, garantias/limitação de responsabilidade, rescisão e disposições gerais. Marcada `status: draft` — a promoção a versão vigente exige a revisão jurídica externa prevista na seção 17.2 do documento do portal.
- **Vinculação contratual no catálogo de artefatos**: o manifesto operacional aceita `contract_version` por artefato, validada contra `contracts/legal/index.json` (versão desconhecida rejeita o catálogo). A exportação de artefatos (`tools/release/export-portal-artifacts.ps1`) carimba automaticamente a versão `current` do índice — ou o parâmetro `-ContractVersion` — e recusa a vinculação de versões em `draft`. As respostas de `/api/v1/downloads` e de `/api/v1/server-updates/latest` passam a expor `contract_version` e `contract_url` (URL imutável `#/contrato/v/{versão}`) por artefato, preparando o aviso de aceite pré-atualização no servidor.
- **Aceite contratual versionado na autoatualização do servidor**: o servidor persiste `accepted_contract_version` no estado de atualização — inicializado pela versão contratual embutida no instalador (`-ldflags -X main.contractVersion`, via `httpapi.SetBundledContractVersion`) — e valida a `contract_url` recebida do portal contra o `LicensePortalURL` configurado (esquema, host e formato `#/contrato/v/{versão}`), impedindo links externos. Quando a atualização disponível traz versão contratual diferente da aceita, o estado expõe `contract_changed` e o `POST /server-update/apply` só é aceito com o `contract_version` correspondente; o aceite fica persistido e é auditado em `server.contract_version_accepted`. O console administrativo exibe o aviso com a versão e o link imutável no diálogo de confirmação da atualização. Contrato: `contracts/openapi/dmc-server-v1.yaml`.
- **EULA no instalador do servidor**: `tools/build-windows-installers.ps1` resolve a versão contratual em `contracts/legal/index.json` (ou `-ContractVersion`), renderiza o documento estruturado para RTF e o MSI do servidor o exibe na tela de aceite (`WixUILicenseRtf` via `$(var.EulaRtfPath)`) com versão e link imutável; a mesma versão é embutida no binário Windows e nos DEBs do servidor (`DMC_BUILD_CONTRACT_VERSION`), que também empacotam o documento integral e a referência de URL em `/usr/share/doc/dmc-server/`. Versões `draft` são recusadas em todas as trilhas — sem `current` vigente, instaladores seguem sem EULA vinculado.
- **Site público do portal bilíngue pt-BR/en**: vitrine, segurança, planos, evolução, suporte, ajuda, sobre e a página contratual passam a oferecer seleção de idioma PT/EN no cabeçalho e rodapé, com detecção inicial por `localStorage` → `navigator.language`, persistência local e `document.documentElement.lang` atualizado. A página `#/contrato` negocia `?lang=` na API de contratos e, quando a tradução da versão contratual ainda não existe, cai para o idioma juridicamente prevalente com aviso explícito; rotas `#/contrato?lang=` e `#/contrato/v/{versão}?lang=` aceitam links já localizados. As notas de versão históricas da página de evolução permanecem em pt-BR com aviso em inglês — tradução por release é custo editorial contínuo. Área autenticada `#/conta`, painel interno e e-mails transacionais seguem em pt-BR nesta etapa.
- **Área do cliente `#/conta` e e-mails transacionais bilíngues pt-BR/en**: a conta comercial ganha `preferred_language` persistido (`PUT /api/v1/accounts/me/language`, migração 000007). O seletor de idioma na barra lateral da área do cliente grava a preferência na conta — que prevalece em qualquer navegador e sincroniza a interface no carregamento da sessão — e todas as páginas autenticadas (visão geral, códigos, instalações, downloads, assinaturas, concessões, login/cadastro/MFA, recuperação e confirmação de e-mail, checkout) passam pelo dicionário `translations-en.ts`. Os e-mails transacionais (verificação, recuperação de senha, ativação/past-due/cancelamento de assinatura, substituição por Ilimitado, alteração de instalação, resgate promocional) são renderizados por templates bilíngues no idioma da conta — `pt-BR` permanece o padrão e o idioma juridicamente prevalente. Datas e valores monetários seguem o idioma vigente e o overlay do Paddle herda o locale da interface. O painel interno `#/admin`, destinado à operação Anducore, permanece em pt-BR. A confirmação textual de revogação/migração (`REVOGAR`/`MIGRAR`) faz parte do protocolo de segurança do backend e continua em português na interface em inglês.
- **Execução manual de backup completo do portal pelo painel interno**: `POST /api/v1/admin/backup/run` e `GET /api/v1/admin/backup/status` permitem ao operador interno disparar e acompanhar o backup fora da rotina agendada. O disparo usa arquivo-gatilho `manual-trigger.json` no volume compartilhado `backup-status`: o portal-api cria o arquivo atomicamente e o agendador do contêiner de backup o consome executando o `backup.sh` existente — o mesmo `flock` serializa execuções concorrentes e o `last-backup.json` passa a registrar a origem (`scheduled`/`manual`). O painel `#/admin` exibe estado e resultado do último backup; o disparo exige papel `operator`, motivo auditado e step-up TOTP, como nas demais operações irreversíveis do painel.
- **Chaves promocionais de licenciamento**: a administração interna gera lotes de chaves por `POST /api/v1/admin/promo-keys` com produto (individual, pacotes ou Ilimitado), quantidade de unidades, validade para resgate (`redeem_by`), período concedido (`grant_days`), rótulo e motivo; `GET /admin/promo-keys` lista e `POST /admin/promo-keys/{id}/revoke` revoga. O cliente resgata em `POST /api/v1/promo-keys/redeem` na área `#/conta/assinaturas` escolhendo a instalação — a concessão soma capacidade ao token de licença até a expiração (concessão Ilimitado torna a instalação ilimitada), com confirmação por e-mail, rate limit e auditoria. `GET /api/v1/promo-grants` lista as concessões da conta.

### Observação (trilha EULA)

- A versão contratual `beta-1` foi publicada como `current` em 2026-12-23 **antes** da conclusão da revisão jurídica externa (seção 17.2 do documento do portal), por decisão do mantenedor. O documento exibe o aviso "REVISÃO JURÍDICA PENDENTE" no portal, no MSI e nos avisos de atualização; a versão revisada chegará como nova versão contratual e a substituirá, disparando normalmente o fluxo de aceite contratual já implementado.

## [0.7.8] — 2026-12-22 — seleção segura de monitores no desktop remoto Windows

### Adicionado

- **Seleção explícita de monitor no desktop remoto Windows** (ADR `0006-geometria-multi-monitor-desktop-remoto-windows.md`): em agentes Windows 0.7.8 ou superior, o operador escolhe antes da sessão entre o monitor primário, um monitor individual identificado pela topologia atual ou todos os monitores. A seleção é fixa durante a sessão — trocar de monitor exige encerrar e iniciar outra visualização — para que imagem, cursor e input nunca misturem espaços de coordenadas diferentes. O seletor aparece somente quando o dispositivo é Windows e o agente tem suporte; agentes antigos continuam no comportamento legado, sem uma falsa promessa de seleção.
- **Topologia operacional de monitores no inventário e no protocolo**: monitores Windows passam a reportar nome de dispositivo GDI/DXGI (`\\.\DISPLAYn`), posição `(x,y)` no desktop virtual — inclusive coordenadas negativas —, resolução, frequência, flag de primário, DPI e escala percentual. A enumeração foi centralizada em `agents/shared/platform` e passou a ser a fonte única usada por inventário, captura jpeg-tiles, spawn do helper H.264 e poller de cursor. `\\.\DISPLAYn` é documentado como identificador da topologia corrente, não como identidade física permanente do monitor.
- **Captura H.264 por monitor individual**: o helper Rust/Media Foundation agora enumera adaptadores e saídas DXGI e seleciona a saída correspondente ao monitor solicitado. O primário é identificado pela invariante de origem `(0,0)` do desktop virtual, não pela ordem de enumeração. Saídas rotacionadas recaem explicitamente para GDI em vez de arriscar mapeamento incorreto. No modo `all`, o helper usa GDI sobre a área virtual completa: é menos eficiente que um compositor DXGI multi-output, mas correto e compatível com monitores distribuídos entre adaptadores.
- **Captura jpeg-tiles recortada pela mesma geometria**: o helper GDI do modo de compatibilidade deixa de assumir sempre o desktop virtual inteiro e passa a capturar exatamente a região selecionada — primário, monitor individual ou área virtual completa — revalidando a topologia a cada quadro. Se a seleção deixar de existir, a sessão falha explicitamente e o input fica sem geometria autorizada.
- **Tradução segura de input multi-monitor nos dois pipelines Windows**: o console continua enviando frações `[0,1]` relativas ao vídeo entregue, mas o agente agora converte essas frações para pixels da região capturada, soma a origem virtual da região e só então normaliza para `SendInput` com `MOUSEEVENTF_VIRTUALDESK`. Monitores à esquerda/acima do primário, com origem negativa, passam a ter matemática explícita e testada. Frações fora de `[0,1]`, NaN/infinito, ausência de geometria válida ou geometria incompatível com o desktop virtual atual são descartadas — nunca saturadas para a borda nem aproximadas para outro monitor. Move+clique continuam atômicos no mesmo batch de `SendInput`, e a compensação de botões destro/canhoto é preservada.
- **Cursor remoto alinhado à região entregue**: as coordenadas do cursor passam a ser locais à região capturada, com a origem virtual já subtraída; cursor fora da área visualizada é reportado como invisível em vez de projetado sobre outra parte do vídeo. As dimensões publicadas no canal de cursor passam a ser as dimensões nativas da região de captura. O poller revalida a seleção em cadência curta sem enumerar monitores a cada amostra de 33 ms, executa seu thread em contexto DPI-aware por monitor e lê a posição por `GetPhysicalCursorPos` — sem isso, o processo de serviço poderia receber coordenadas DPI-virtualizadas divergentes dos pixels físicos capturados em estações com escala acima de 100%.
- **Console com seleção e indicação de monitor**: a barra da sessão remota oferece as opções disponíveis antes do início, desabilita a troca durante a sessão ativa e exibe na linha de estatísticas qual região está sendo visualizada/controlada. O contrato OpenAPI passa a documentar os novos campos de inventário e `monitor_selection`; início e fim da sessão auditam a seleção efetiva.

### Alterado

- **Comportamento vazio/`primary` passa a ser determinístico em agentes 0.7.8+**: seleção vazia ou `primary` usa o monitor primário nos dois pipelines. Isso alinha o comportamento histórico do H.264/DXGI e elimina a ambiguidade anterior entre H.264 centrado no primário e jpeg-tiles capturando a área virtual inteira. O modo `all` preserva o comportamento visual histórico do pipeline jpeg-tiles. Agentes anteriores à 0.7.8 desconhecem o campo aditivo do protobuf e mantêm seu comportamento legado; o console não oferece seleção explícita para eles e o servidor recusa pedidos explícitos com erro de compatibilidade.
- **Área virtual calculada pela união da topologia**: o modo `all` deriva origem e dimensões da união retangular dos monitores ativos em vez de depender de `GetSystemMetrics` em processos potencialmente não DPI-aware, mantendo as coordenadas em pixels reais e coerentes entre serviço, helper e poller de cursor.

### Corrigido

- **Atualização incremental DXGI passa a cobrir origem e destino de move rects**: move rects não aparecem nos dirty rects reportados pelo Desktop Duplication. A otimização incremental anterior recopiava apenas o destino e podia preservar pixels obsoletos quando o compositor movia regiões da tela; agora origem e destino entram no mapa de linhas, rects “unmoved” são ignorados e overflow/falha dos metadados degrada conservadoramente para cópia integral do quadro. A revisão também confirmou que dirty rects são locais à saída duplicada, coordenadas corretas para o buffer por monitor já utilizado.

### Segurança

- O servidor valida a sintaxe da seleção antes de criar a sessão, aceitando somente vazio/`primary`/`all` ou `\\.\DISPLAYn`, limita o tamanho do campo, restringe a seleção explícita a Windows e exige agente 0.7.8 ou superior. O agente revalida o identificador contra a topologia viva no início e durante a captura; o inventário do console é apenas apresentação, nunca prova de autorização.
- Nenhum evento de mouse é traduzido por uma geometria implícita diferente da imagem entregue. Mudança de resolução, posição, rotação ou desconexão de monitor exige recriação da captura/republicação da geometria; seleção desaparecida falha de forma explícita. A proteção contra input inválido existe no agente, independentemente do comportamento do navegador.
- A seleção individual reduz exposição visual de áreas não necessárias ao atendimento e impede que coordenadas fora dessa área virem cliques em outro monitor. Ainda assim, `all` continua disponível quando a operação exigir visão simultânea da área virtual completa.

### Limitações conhecidas

- O modo H.264 `all` usa composição GDI da área virtual e tem custo maior que DXGI Desktop Duplication; um compositor DXGI multi-output permanece como otimização futura sem mudança de protocolo. Espaços vazios da moldura retangular da área virtual ainda não são eliminados por uma composição avançada.
- Monitores rotacionados usam fallback GDI para preservar o mapeamento correto; não há ainda composição/rotacionamento DXGI dedicado.
- A paridade do pipeline H.264/Rust com desktop seguro/UAC/tela de logon permanece pendente; o pipeline jpeg-tiles continua sendo o caminho completo nesses cenários.
- A validação desta versão cobriu matemática, topologia real da estação de desenvolvimento, seleção de backend e artefatos. A matriz humana ampliada em campo — cliques, arraste e rolagem em várias combinações físicas de monitores, resoluções e escalas — permanece item de validação da trilha 0.8.x.

### Validação

- Suíte Go verde, incluindo testes novos de tradução absoluta em área virtual completa, monitor com origem negativa e rejeição de geometria incompatível; testes do servidor cobrindo entrega de `monitor_selection` ao agente, snapshot/estado e validação sintática da seleção; teste de topologia real executado na estação com dois monitores, escalas distintas e origem fora de `(0,0)`.
- `cargo test --release` do helper H.264 verde (5/5), cobrindo parse da seleção, conversão absoluta, origem negativa, rejeição de frações inválidas/ausência de geometria e rejeição de geometria fora do desktop virtual. Smoke operacional: seleção inválida `\\.\DISPLAY99` falha explicitamente; modo `all` seleciona GDI da área virtual e emite access unit H.264 com metadados/keyframe após a latência inicial do encoder.
- Console TypeScript limpo, 59/59 testes verdes — incluindo renderização da seleção com monitor de origem negativa e ocultação em agentes sem suporte — e build de produção validado. Portal web compilado com a entrada pública 0.7.8 em `#/evolucao`.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 de servidor/agente gerados. `ProductVersion=0.7.8` confirmado nos dois MSIs; `dmc-server.exe -version` e `dmc-agent.exe version` reportam 0.7.8; o helper `dmc-stream-h264.exe` embutido confere bit a bit com o build Rust de release. SHA-256: servidor MSI `d45d415b44dd55dc2041e1a6c9580857e1277e84b316def90c0ff7e85bb3b44b`; agente MSI `ae35ebc46d7b063c46ec7392e5d9430732f1fb62e1ba88b0888a3fa7dbe8b4d2`; servidor DEB amd64 `7e8e9acd4a1f6d336a44e394b335fa3ee84cd718e85447e9b40e992004430535`; servidor DEB arm64 `4872430e4d80b938a490f09ba1f17f890aab8f147577fd30d5f49653dc41a3aa`; agente DEB amd64 `661aa8104e096df3570c622f5543e5818d9e864dda23f7895425d545e81b47be`; agente DEB arm64 `60449eb9792e81f40ecf9c37c26c4c8aebf43e91b6e000d9d616ef832e75394f`.
- Seis manifestos Ed25519 de atualização verificados criptograficamente contra os pacotes reais — três `dmc.agent.update/v1` e três `dmc.server.update/v1`. Catálogo local do portal exportado com seis artefatos e validado por `verify_artifacts.py` (`manifesto íntegro: 6 artefatos conferidos`); pacote `portal-artifacts-0.7.8.tar.gz` gerado com SHA-256 `a08e08bb1616a6073802908dfec4d0d84aaaf2b997a573a9e415c4ac77d3c11a`. Publicação operacional no portal de produção concluída no mesmo dia, com catálogo ativado atomicamente, health externo 0.7.8, monitoramento 15/15 e registro completo na seção 6.11.48 do runbook do portal.

## [0.7.7] — 2026-12-22 — usuários locais independentes, ações rápidas de dispositivo e acesso rápido configurável

### Adicionado

- **Usuários locais como área independente no menu lateral**: a administração de contas locais deixou de ser uma seção das Configurações e passa a ter página própria em `#/usuarios`, com item dedicado no grupo Sistema do menu (somente administradores). O endereço antigo `#/configuracoes/usuarios` redireciona para a nova página.
- **Menu de ações rápidas na lista de dispositivos**: o botão solitário de Remover virou um menu rápido por dispositivo com quatro ações — Remover/Rejeitar (como antes), Adicionar ao grupo (ou Mover para grupo quando já participa de um, com seleção múltipla de grupos em diálogo), Capturar tela (captura e baixa o JPEG diretamente no computador do navegador, mesmo fluxo da guia de desktop remoto, sem exibição na página) e Renomear (altera o nome de exibição do dispositivo no console, com auditoria do nome anterior e do novo). O menu flutua posicionado junto ao botão sem ser cortado pela rolagem horizontal da tabela e fecha com Escape, clique fora ou rolagem.
- **Acesso rápido configurável na Visão Geral**: o painel de atalhos passa a ter botão Personalizar — cada usuário escolhe de 0 a 4 áreas do console exibidas (catálogo de 10 áreas, com as administrativas ocultas de não administradores), salvo por usuário nas preferências do servidor. Sem configuração gravada, os quatro atalhos originais permanecem como padrão.
- **Novos endpoints**: `PATCH /api/v1/devices/{id}` para renomear dispositivo e `POST`/`DELETE /api/v1/device-groups/{id}/members/{deviceId}` para associação individual de membro (idempotente na adição, com reposicionamento da proteção contra desinstalação como na edição completa de membros), todos restritos a administradores e auditados — documentados no contrato OpenAPI.

### Alterado

- **Mensagens da guia de desktop remoto não ocupam mais espaço de layout**: o aviso "Iniciando a sessão de visualização remota..." passa a flutuar centralizado sobre a própria área preta do vídeo e some por conta própria quando a transmissão começa, em vez de empurrar o layout da página. O aviso de modo de compatibilidade (TCP) de menor fluidez virou um toast no canto superior direito da área de vídeo, com barra de progresso que o descarta sozinho após dez segundos e botão X para fechar antes — ambos sem ocupar espaço vertical permanente.

### Validação

- Console `tsc` limpo, 57/57 testes verdes (incluindo a navegação de configurações atualizada para a separação de usuários locais) e build de produção validado.
- Servidor `go vet` limpo e suíte verde, incluindo 3 novos testes: renomear (validação, permissões, auditoria e limite de 120 caracteres), membership individual (adição idempotente, remoção, 404 de não-membro e de dispositivo inexistente, somente admin) e preferências de atalhos (dedupe, lista vazia sobrevivendo ao round-trip como zero explícito, rejeição de mais de 4 itens e de identificador desconhecido).
- Mudança de renomear/atalhos restrita a servidor e console — os agentes não são afetados.

## [0.7.6] — 2026-12-22 — página do dispositivo mais compacta e desktop remoto ampliado

### Alterado

- **Página do dispositivo mais compacta e desktop remoto ampliado**: a faixa inferior de captura estática foi eliminada da guia de desktop remoto — a captura virou um botão na barra de controles do streaming que baixa o JPEG diretamente para o computador do navegador, sem exibição na página (a oferta de instalação do gnome-screenshot para Linux/Wayland é sondada preguiçosamente só quando uma captura falha, em vez de ocupar espaço permanente). A área de vídeo passa a ocupar todo o espaço vertical disponível sem necessidade de tela cheia. Cabeçalho da página, botões de recursos, guias e controles do streaming ficaram mais compactos em altura, mantendo os mesmos alvos de toque em telas estreitas.

### Validação

- Mudança restrita ao console web — nenhuma alteração em servidor ou agentes; os instaladores são republicados para manter a paridade de versão da família.
- Console `tsc` limpo, 56/56 testes verdes (incluindo os testes reescritos do botão de captura: renderização, gates de agente/plataforma e desabilitado offline) e build de produção validado.

## [0.7.5] — 2026-12-22 — a causa raiz definitiva da tela preta: corrida entre injeção e captura no thread único

### Corrigido

- **Tela preta permanente ao cancelar o Ctrl+Alt+Del clicando no botão pelo visualizador — o cenário real de uso remoto**: a reprodução de laboratório ponta a ponta (servidor, agente e visualizador no modo compatibilidade TCP/jpeg-tiles) finalmente reproduziu o sintoma exato e expôs o contraste decisivo: cancelar a tela de segurança com Esc físico recuperava o vídeo, cancelar clicando em "Cancelar" pelo visualizador travava preto para sempre. A causa raiz estava numa corrida dentro do próprio thread de captura: captura e injeção de input compartilham o mesmo thread do Windows por necessidade (`SetThreadDesktop` é um vínculo por-thread), e a injeção processa antes da captura a cada tick. Quando o cancelamento é feito por clique injetado, eventos de mouse estão em trânsito no momento exato da transição — e é a **injeção** quem executa a reanexação ao desktop normal dentro de `followInputDesktop`, descartando o resultado. No tick seguinte a captura verificava apenas "estou no desktop certo?" — sim — e nunca ficava sabendo que houve troca: os objetos GDI (DCs e bitmap) criados enquanto o thread estava anexado ao Winlogon nunca eram realocados e continuavam lendo o **desktop seguro abandonado** — preto vazio — indefinidamente. BitBlt copia os pixels pretos com sucesso: nenhum erro, nenhuma morte do helper, vídeo fluindo preto e estruturalmente saudável, imune a todos os reparos de transporte das releases 0.7.3/0.7.4. A correção: a sessão de captura registra o nome do desktop em que alocou seus objetos e compara com o desktop atual a cada frame — divergência força realocação, independentemente de quem executou a anexação. **Validação empírica**: dois ciclos completos de Ctrl+Alt+Del cancelado por clique injetado no visualizador, ambos com recuperação do vídeo em segundos — cenário que antes produzia preto permanente em 100% das repetições.

### Notas de investigação

- A trilha de evidências que levou à causa: reprodução instrumentada da captura como SYSTEM (0.7.4) inocentou a anexação; a reprodução ponta a ponta em loopback isolou a variável decisiva — a forma de cancelamento. O Esc físico não injeta input, então a transição acontecia dentro da chamada de captura, que realocava corretamente; o clique injetado colocava a transição dentro da chamada de injeção, invisível à captura.
- Evidência corroborante observada durante a investigação: com o stream preso no preto, re-disparar o Ctrl+Alt+Del exibia a tela de segurança **corretamente** — a captura lia o Winlogon sem dificuldade porque os objetos GDI nunca tinham saído dele.
- O padrão observado em concorrentes (interromper e reiniciar a transmissão em transições de desktop seguro, login e troca de usuário) contorna a mesma classe de problema por demolição; a correção por comparação de desktop resolve a causa preservando a continuidade da sessão.

## [0.7.4] — 2026-12-22 — reparo definitivo da tela preta na saída do desktop seguro

### Corrigido

- **Tela preta definitiva ao sair do UAC, da tela de segurança ou do bloqueio — a causa raiz estava no visualizador, não na captura nem no relé**: a investigação com reprodução instrumentada completa (helper spawnado como SYSTEM na sessão por serviço temporário legítimo, transição real de bloqueio/desbloqueio) provou a captura inocente — anexação ao desktop Winlogon, retorno ao Default com `SetThreadDesktop` aceito e pixels válidos imediatamente, sem uma falha sequer. O assassino estava no console: **o próprio visualizador descarta frames quando a decodificação não acompanha a produção** — e a transição de desktop seguro é uma tempestade de frames gigantes (tela inteira muda a cada quadro) que satura qualquer decodificação. Cada descarte client-side quebra a corrente de diferenças: os tiles do frame perdido nunca chegam, e como tiles estáveis nunca são retransmitidos por desenho, os buracos eram permanentes — a imagem ficava preta/mosaico até o keyframe periódico, que sob fps degradado podia significar mais de um minuto, ou nunca na percepção do operador. O reparo da 0.7.3 cobria somente descartes do relé do servidor — invisíveis para estes. Agora o visualizador informa o descarte ao servidor (limitado a um pedido a cada 2s), o servidor encaminha o pedido de keyframe ao agente e o frame completo de reparo chega em segundos.

### Notas de investigação

- A validação empírica que inocentou a captura reproduziu a transição completa com logging de cada decisão: anexação genuína a `Winlogon` no bloqueio, retorno a `Default` no desbloqueio com realocação dos objetos GDI e amostras de pixels válidas em 100% dos frames — a recuperação perfeita no laboratório direcionou a investigação para o transporte e o cliente.
- Achado de infraestrutura de testes: o agendador de tarefas do Windows não inicia tarefas em máquina na bateria ("Enfileirados" silencioso) — a reprodução usa serviço temporário legítimo (service-aware, reportando status ao SCM), que é também a reprodução mais fiel da produção: processo SYSTEM na sessão 0 retargetando o helper para a sessão interativa.

## [0.7.3] — 2026-12-21 — recuperação rápida do vídeo após desktop seguro

### Corrigido

- **Tela preta longa (às vezes definitiva) ao sair do UAC ou da tela de segurança**: a validação de campo da 0.7.2 mostrou o vídeo correto durante o desktop seguro, mas ao retornar ao desktop normal a imagem ficava preta por dezenas de segundos — e às vezes não voltava, exigindo reiniciar a visualização. Três defeitos encadeados, todos no pipeline de vídeo e nenhum na injeção:
  1. **Descarte no relé sem reparo**: quando o downlink do visualizador não escoa, o servidor descarta frames para preservar os mais recentes — correto para vídeo ao vivo, mas cada descarte dessincroniza o pipeline por diferença: os frames seguintes aplicam deltas de tiles sobre uma base que o navegador não possui. O reparo só vinha no keyframe periódico a cada 150 frames — que, com o fps degradado a 2-4 pela própria congestão da transição, significava 37 a 75 segundos de imagem quebrada/preta. O servidor, que sabe exatamente quando descarta, passou a pedir keyframe ao agente nesse momento, com limitação de uma requisição a cada 3s por sessão.
  2. **O pedido de keyframe existia de ponta a ponta mas o último elo nunca foi ligado**: o campo `ForceKeyframe` atravessava servidor, protocolo e agente até o helper — que simplesmente ignorava o parâmetro. Ligado: o pedido agora invalida o estado de diff e força frame completo.
  3. **Tolerância de falha de captura curta demais para transições de desktop**: 10 falhas consecutivas (~5s) encerravam o helper. As transições de desktop seguro no Windows (entrada e saída de UAC, tela de segurança, bloqueio/logon) produzem janelas de captura impossível maiores que isso — a sessão morria exatamente no cenário que a captura multi-desktop foi construída para atender, resultado na tela preta definitiva. Tolerância elevada para ~30s contínuos, mantendo o encerramento explícito para sessões genuinamente mortas.

## [0.7.2] — 2026-12-21 — controle efetivo do desktop seguro: UAC clicável e Ctrl+Alt+Del real

### Corrigido

- **Injeção de input no desktop seguro desbloqueada — UAC agora é clicável de verdade**: a validação de campo da 0.7.1 mostrou captura correta do prompt de UAC e da tela de logon, mas sem interação alguma. A causa raiz estava na máscara de acesso usada ao abrir o desktop de input: faltava `DESKTOP_JOURNALPLAYBACK` (e demais direitos da máscara completa que o agente DW Service usa), direito que o `SendInput` exige internamente — um thread anexado ao desktop por handle sem esse direito tem toda injeção negada com `ERROR_ACCESS_DENIED`. Era também a explicação retroativa da "corrupção" por anexação redundante caçada na 0.7.1. **Validação empírica decisiva**: helper executado como SYSTEM na sessão interativa injetou Alt+Y num prompt de UAC real com o thread anexado ao desktop Winlogon — `SendInput` aceito nos quatro eventos e a autorização confirmada meio segundo depois da injeção, sem toque humano.
- **Ctrl+Alt+Del reimplementado pelo único caminho que funciona no Windows moderno**: a implementação anterior postava `WM_HOTKEY` para a "SAS window" do desktop Winlogon — mecanismo legado cuja janela simplesmente não existe mais (instrumentação confirmou `FindWindow=0` em campo). A reimplementação usa a API documentada `SendSAS` (sas.dll) com a política `SoftwareSASGeneration` escrita temporariamente em volta da chamada, na prática das implementações de referência (DW Service, RustDesk). E o achado arquitetural decisivo, confirmado por evidência de campo medida de outros fornecedores e reproduzido em laboratório: **`SendSAS` só é honrada quando o chamador é um processo de serviço iniciado pelo SCM** — um processo SYSTEM filho do serviço executando na sessão interativa tem a chamada silenciosamente ignorada. Por isso o evento `ctrl_alt_del` passou a ser interceptado no processo do agente — que é serviço de verdade — em vez de seguir para o helper da sessão. **Validação empírica**: probe executado como serviço genuíno abriu a tela de segurança do Windows sozinho, confirmada visualmente e pela presença do `LogonUI.exe`; a mesma chamada a partir do processo SYSTEM da sessão nunca produziu efeito.

### Notas de campo e limitações conhecidas

- **Endurecimento de janeiro/2026 (KB5080542, CVE-2026-20824)**: diálogos de autenticação do Windows passaram a aceitar input apenas de fontes locais confiáveis (teclado físico, aplicativos de acessibilidade com UIAccess assinados, aplicativos elevados). A interação com a tela de logon se beneficia dos mecanismos desta release — o helper é SYSTEM e acompanha o desktop — mas campos de credenciais podem impor restrições adicionais conforme o estado de atualização do Windows. Validação de campo orientará a trilha seguinte.
- Detalhe operacional descoberto na validação: nos prompts de UAC do Windows atual o botão focado por padrão é "Não" — Enter físico nega; a interação remota por mouse (clique direto no "Sim") não é afetada.

## [0.7.1] — 2026-12-21 — controle remoto efetivamente funcional

### Corrigido

- **Controle completamente inoperante na 0.7.0 — duas causas raiz, ambas expostas pela primeira validação de campo**: o vídeo funcionava inclusive em UAC e tela de logon, mas mouse, teclado e Ctrl+Alt+Del não produziam efeito algum. A investigação em laboratório com instrumentação temporária no injetor revelou `SendInput` falhando com `ERROR_ACCESS_DENIED` em 100% das chamadas — inclusive executando o helper como o próprio usuário interativo. O bisect isolou a variável única: **`SetThreadDesktop` redundante corrompe a capacidade de injeção do thread** — anexar o thread ao desktop em que ele já está (o que acontecia na primeira iteração de captura, porque o registro de desktop vigente começava vazio) faz o win32k passar a negar injeção dali em diante, mesmo no desktop default do próprio usuário. A correção compara o desktop de input com o desktop REAL do thread antes de anexar — a anexação passa a acontecer somente nas trocas genuínas (UAC, logon), onde é indispensável. Validado empiricamente: após a correção, o cursor responde a eventos em direções opostas terminando no alvo exato, com o ciclo de captura rodando.
- **Cota vitalícia de 64KB no canal de controle do helper**: o `LimitReader` que protegia o stdin do helper foi dimensionado para ajustes ocasionais de parâmetros — mas o input remoto despeja eventos de mouse contínuos de ~160 bytes, e segundos de uso real esgotariam a cota, encerrando a sessão inteira (controle e vídeo). A proteção foi removida: o pipe é privado entre o agente e seu processo filho, não é fronteira de segurança. Esta falha latente explica o "funcionou por um tempo" do primeiro teste de campo da 0.6.5, então atribuído à rede.

### Nota de validação

- Mecanismo de injeção SYSTEM validado isoladamente antes da caça ao bug: harness executado como SYSTEM na sessão interativa comprovou `SendInput` aceito e cursor respondendo — o que permitiu concentrar a investigação no estado interno do thread em vez de teorias sobre privilégio.

## [0.7.0] — 2026-12-21 — proteção contra desinstalação por senha e controle remoto com privilégio pleno

### Adicionado — acesso remoto com privilégio pleno (UAC, aplicativos elevados e tela de logon)

- **Helpers de streaming spawnados como SYSTEM dentro da sessão interativa** (ADR 0005): a validação de campo da 0.6.5 expôs as duas barreiras estruturais do Windows contra controle remoto — UIPI, que impedia interação com processos elevados (Gerenciador de Tarefas, qualquer app "como administrador"), e o secure desktop, que tornava o prompt do UAC e a tela de logon intocáveis e invisíveis. O desenho anterior spawnava o helper com o token do usuário por decisão deliberada de minimização de privilégio; a investigação do agente open-source do DW Service documentou a técnica padrão da indústria, aqui adotada: o serviço duplica o próprio token SYSTEM, retargeta para a sessão interativa via `SetTokenInformation(TokenSessionId)` e spawna o helper com `CreateProcessAsUser` — o processo nasce SYSTEM dentro da sessão do usuário, com fallback para o token do usuário quando o retarget não é possível. Validado empiricamente antes do empacotamento: harness executado como SYSTEM comprovou filho nascendo como SYSTEM na sessão 1, e a falha de privilégio em contexto de usuário confirmou que o mecanismo não é reproduzível por processos comuns.
- **Captura e injeção acompanham o desktop de input a cada ciclo**: quando o UAC aparece (ou a sessão está na tela de logon), o desktop de input muda para o secure desktop/Winlogon e o thread do helper migra junto (`OpenInputDesktop`/`SetThreadDesktop` com `LockOSThread`) — o operador vê e controla o prompt de elevação, e consegue operar a máquina mesmo sem ninguém logado, incluindo fazer logon remotamente. Completo no pipeline jpeg-tiles; no pipeline h264 o spawn SYSTEM já alcança aplicativos elevados e o acompanhamento de desktop seguro no helper Rust fica para a trilha seguinte.
- **Ctrl+Alt+Del como comando explícito do console**: botão na barra da sessão remota envia o comando pelo pipeline de input; o agente o invoca via `WM_HOTKEY` na SAS window do desktop Winlogon — o único caminho que o Windows aceita para SAS programático, nunca por injeção de scancode (bloqueada pelo sistema por design).

### Corrigido — estabilidade e performance do modo de compatibilidade jpeg-tiles

- **Keepalive no canal do visualizador jpeg**: ping/pong periódico na conexão WebSocket — conexões de streaming TCP longevas através de proxies corporativos com inspeção TLS eram derrubadas por inatividade aparente, encerrando sessões em campo sem motivo registrado. O escritor do canal agora também encerra a conexão ao morrer, em vez de deixar o visualizador zumbi.
- **Fim da espiral de morte da adaptação**: o controlador interpretava qualquer queda de fps medido no navegador como congestão — mas o pipeline por diferença de tiles produz poucos frames com a tela parada por natureza, e a adaptação ratcheteava 15→2 fps e qualidade 75→45 em minutos de tela estática (visível linha a linha no log de campo). A adaptação agora degrada somente com sinal de congestão real — frames produzidos descartados no relé por downlink sem escoamento — e recupera fps/qualidade progressivamente em janelas limpas.
- **Corrida de atribuição de encerramento**: o `finish` do agente chegava antes do timer de desconexão do visualizador e mascarava o motivo real do encerramento (`reason` vazia no log) — a atribuição agora registra a causa verdadeira.
- **Encode jpeg paralelo por tiles**: o encoder JPEG puro do Go (sem SIMD) serializado dominava o orçamento do frame em telas com muitas alterações — gargalo medido na investigação de campo, em contraste com o libjpeg-turbo do agente DW Service. A codificação é paralelizada entre os núcleos disponíveis com ordem determinística de saída, coberta por teste de equivalência byte-a-byte com o encode unitário.

### Adicionado — proteção contra desinstalação do agente por senha

- **Proteção contra desinstalação por senha em três níveis independentes**: senha global do servidor (chave-mestra), senha por grupo de dispositivos e senha individual por dispositivo — todas opcionais, gerenciadas somente por administradores no console (configurações do servidor, página de grupos e página do dispositivo) e persistidas exclusivamente como verificadores bcrypt no banco, nunca em claro nem recuperáveis. A proteção efetiva de cada dispositivo é a união dos níveis aplicáveis: qualquer senha válida — global, de qualquer grupo do qual o dispositivo é membro ou individual — autoriza a desinstalação local. Toda alteração é auditada sem registrar conteúdo de senha.
- **Propagação da configuração pelo canal autenticado**: o servidor calcula o conjunto efetivo de verificadores por dispositivo e o envia ao agente na conexão e a cada alteração relevante (mudança de senha em qualquer nível, inclusão/remoção de grupos). O agente persiste a última configuração recebida em arquivo protegido junto à identidade e continua aplicando-a offline — a última senha conhecida permanece válida sem rede, conforme decisão de produto. Revisões monotônicas impedem regressão por reenvios fora de ordem; agentes anteriores a 0.7.0 desconhecem o campo e ignoram a configuração.
- **Guarda de desinstalação nos fluxos padrão das plataformas**: custom action diferida no MSI do Windows (`REMOVE="ALL"` e não-upgrade, antes de parar o serviço) e `prerm` do pacote DEB (somente em `remove` — upgrades passam livres) executam o subcomando interno `dmc-agent uninstall-guard`, que valida a senha contra os verificadores persistidos e aborta a desinstalação com rollback quando não confirmada. A senha chega por prompt nativo — `CredUIPromptForCredentialsW` no Windows (caixa de credenciais do próprio sistema na sessão interativa), terminal no Linux — ou não interativamente pela propriedade MSI `UNINSTALLPASSWORD` (marcada como oculta dos logs) e pela variável `DMC_UNINSTALL_PASSWORD` para automação legítima. Senha incorreta fornecida não interativamente falha imediatamente, sem prompt, para não pendurar automações. Sem nenhuma proteção configurada o fluxo de desinstalação segue livre, inclusive para instalações que nunca receberam configuração.
- **Desinstalação remota iniciada pelo servidor**: decisão administrativa na página do dispositivo com confirmação textual `DESINSTALAR`, exigindo agente online em versão 0.7.0 ou superior. O comando trafega autenticado pelo canal protobuf e dispensa a senha local — a autorização efetiva é a do próprio servidor. O agente limpa o estado de proteção e dispara o desinstalador da plataforma em processo destacado com atraso curto (unidade transitória systemd no Linux, cmd/misexec detalhado no Windows), que sobrevive à parada do próprio serviço; o resultado `started`/`failed` retorna ao console com trilha de auditoria completa.
- **Console web**: seção de proteção nas configurações do servidor (senha global), gerenciamento por grupo na página de grupos e guia "Desinstalação" na página do dispositivo com visão da proteção vigente, fontes ativas, senha individual e a operação de desinstalação remota — tudo com internacionalização pt/en.

### Segurança

- Verificadores bcrypt (custo 12) em repouso no servidor e no dispositivo: a senha nunca é armazenada nem transmitida em claro — o que trafega pelo canal já autenticado e cifrado são somente os verificadores, e a validação acontece localmente no agente.
- **Limitação documentada e explícita**: administrador local com conhecimento técnico pode remover o software fora do fluxo normal (modo de segurança, edição de scripts, exclusão manual). A proteção barre a desinstalação casual, acidental e o fluxo padrão dos gerenciadores de pacotes — não um adversário com controle total e persistente da máquina.

### Validação

- Testes Go novos do agente (ciclo de persistência, ordenação de revisões, verificação bcrypt, guarda por argumento/variável de ambiente, limpeza remota) e do servidor (validação de senha, CRUD/permissões/auditoria dos três níveis, união efetiva por dispositivo, gates da desinstalação remota: confirmação, versão mínima, agente offline).
- MSI do agente compilado com WiX 6 validando a custom action diferida e a passagem da senha pelo padrão `CustomActionData`; pacote DEB inspecionado com o `prerm` de guarda em LF correto.
- Console `tsc` limpo e 56/56 testes verdes (incluindo os testes reescritos do botão de captura); compilação cruzada dos agentes Windows/Linux e do servidor OK.

## [0.6.5] — 2026-12-21 — controle remoto no modo de compatibilidade de vídeo

### Adicionado

- **Controle remoto (mouse e teclado) no modo de compatibilidade jpeg-tiles, de ponta a ponta**: o modo TCP que salvou o acesso pela internet chegou sem controle algum — a lacuna era estrutural nas três pontas. No console, o canvas do modo jpeg era um elemento inerte: sem captura de mouse/teclado, sem gerenciamento de foco e com o mapeamento de coordenadas acoplado ao elemento `<video>` que só existe no modo H.264. No servidor, o canal do visualizador jpeg processava apenas `stats` e `set_params` — `set_control` e `input` não existiam. No agente, o helper jpeg ignorava eventos de input completamente (a injeção SendInput existia somente no helper Rust do H.264). As três camadas foram implementadas espelhando a governança do caminho WebRTC: mesma validação de permissão `desktop_control`, mesma auditoria de ativação/desativação, mesmos formatos de evento — e injeção nativa nova em Go no helper jpeg com porte fiel da semântica Rust (coordenadas normalizadas sobre o desktop virtual, compensação de botões trocados, scan codes estendidos, move+clique atômico no mesmo batch de SendInput).
- **Cursor remoto no modo jpeg-tiles**: o relay de posição/forma do cursor era exclusivo do canal RTC — no modo compatibilidade o operador controlava às cegas. O cursor agora trafega como mensagem de texto na fila tipada do visualizador jpeg e o overlay do console foi generalizado para renderizar sobre canvas ou vídeo com a mesma matemática de `object-fit: contain`.
- **Gates de versão fim a fim**: o controle sobre jpeg-tiles exige agente 0.6.5 ou superior — antes disso a injeção simplesmente não existia no helper, e a recusa explícita (servidor e console) evita a ilusão de controle. O controle no modo H.264 segue exigindo 0.6.0, sem mudança.

### Validação

- **Validação empírica do layout binário de SendInput**: teste executável na máquina de desenvolvimento comprovou a matemática de coordenadas normalizadas (cursor parou a 1 pixel do alvo — arredondamento) e a aceitação dos eventos de teclado. O exercício expôs e corrigiu um bug real antes da publicação: os argumentos da syscall estavam na ordem invertida — `SendInput(cInputs, pInputs, cbSize)` tem a contagem como primeiro argumento, e a ordem errada fazia o Windows interpretar o ponteiro como contagem e falhar com `ERROR_NOACCESS` (erro idêntico ao documentado na issue golang/go#31685). Sem a validação empírica, o controle jpeg chegaria ao campo natimorto.
- Testes Go dos agentes e do servidor verdes; compilação cruzada Windows/Linux OK; console `tsc` limpo.


## [0.6.4] — 2026-12-21 — correção da corrida do lado do agente no fallback de vídeo

### Corrigido

- **Sessão de compatibilidade não morre mais no nascimento**: na substituição de sessão pelo servidor (o deslocamento de órfãs da 0.6.2), stop e start seguem ordenados pelo mesmo canal — mas o encerramento da sessão no agente é assíncrono: o processo de captura precisa morrer e a limpeza concluir antes de liberar o slot. O start da sessão nova chegava nesse intervalo e o agente recusava com "já existe uma sessão de streaming ativa neste agente" — a sessão de compatibilidade do fallback morria no mesmo milissegundo em que nascia (exposto pelo log de campo da 0.6.3) e o visualizador ficava preso numa sessão fantasma com tela preta. O agente agora distingue sessão em encerramento de sessão saudável: na primeira, aguarda o teardown concluir e prossegue; na segunda, mantém a recusa imediata que protege a visualização em curso. Cobertura de teste nova exercita o caminho de espera com teardown atrasado — falha no código anterior.


## [0.6.3] — 2026-12-21 — correção da corrida do fallback de vídeo pela internet

### Corrigido

- **Eventos tardios do socket substituído não derrubam mais a sessão nova**: no fallback automático WebRTC→TCP (0.6.1), o fechamento do socket de sinalização antigo é assíncrono — pela internet, com latência e proxies no caminho, o evento de close/erro do socket velho chegava DEPOIS da sessão de compatibilidade já estar no ar, e o manipulador sem noção de obsolescência marcava a sessão nova como encerrada. A visualização morria em poucos segundos com a sessão saudável por baixo, sempre com o encerramento neutro — exatamente o comportamento observado em campo no acesso LAPTOP-077→NEON. Invisível em localhost, onde o close do socket velho sempre chega antes da nova sessão existir. Todos os manipuladores dos dois WebSockets (sinalização WebRTC e visualizador jpeg) passam a verificar identidade: evento de socket que já foi substituído é ignorado.

### Adicionado

- **Log de ciclo de vida das sessões de visualização remota no servidor**: criação (com codec e parâmetros) e encerramento (com motivo e contagem de quadros) passam a ser registrados — o diagnóstico de campo da 0.6.2 mostrou que o log não registrava nada de streaming, forçando investigação por inferência.

## [0.6.2] — 2026-12-21 — sessões de visualização não viram mais zumbis

### Corrigido

- **Sessões de visualização remota sem observador são encerradas automaticamente**: uma sessão cujo visualizador nunca conectava — ou cuja conexão caía sem encerramento detectável, o caso clássico de proxy corporativo derrubando WebSocket — permanecia viva para sempre: o agente seguia capturando para ninguém e todo novo pedido de visualização no dispositivo era recusado com "já existe uma sessão de visualização remota ativa" até o servidor ser reiniciado. O servidor agora colhe sessões sem visualizador após 45 segundos e, mais importante, um novo pedido do operador substitui imediatamente qualquer sessão abandonada (sessões com visualizador ativo seguem protegidas — operador assistindo nunca é derrubado). O operador não fica mais preso no erro de conflito.
- **Fallback para o modo de compatibilidade não morre mais na largada**: a troca automática WebRTC→TCP da 0.6.1 podia perder a corrida contra o encerramento assíncrono da sessão substituída e falhar antes de abrir vídeo; o console agora aguarda a janela de encerramento com retentativas espaçadas.

## [0.6.1] — 2026-12-21 — correção da visualização remota em campo

### Corrigido

- **Instalador do servidor Windows passa a abrir a porta UDP do WebRTC no firewall**: o MSI criava apenas a regra TCP da API/console; a porta UDP do streaming de vídeo ficava bloqueada pelo firewall do Windows e a conexão de vídeo navegador-servidor falhava em qualquer acesso pela rede (invisível em testes locais, onde o loopback não passa pelo firewall). A regra é criada na instalação e no upgrade por MSI, e removida na desinstalação. Servidores Linux (firewall normalmente ausente/permissivo em laboratório) não são afetados; administradores que usam firewalls de host em Linux devem liberar a porta UDP configurada em `webrtc_udp_port` (padrão 49999).
- **Fallback automático de vídeo quando o WebRTC não conecta**: a sessão H.264/WebRTC era criada mesmo quando a conectividade UDP era impossível — o caso típico de acesso pela internet, já que o transporte atual depende de alcançabilidade direta (LAN/VPN) sem STUN/TURN. O operador ficava com erro fatal e sem imagem. Agora, ao detectar falha do ICE (estado `failed` ou dez segundos sem chegar a `connected`), o console desfaz a sessão WebRTC e reinicia automaticamente no pipeline universal de tiles JPEG sobre o canal TCP/WebSocket — que funciona em qualquer rede onde o console abre — com aviso informativo em vez de erro. Em LAN/VPN o caminho H.264 de máxima fluidez continua sendo o preferido. A trilha de suporte a NAT/STUN/TURN para vídeo H.264 pela internet permanece no roadmap.

## [0.6.0] — 2026-12-21 — controle remoto de mouse/teclado e trilha de fluidez do desktop remoto

### Adicionado

- **Controle remoto de mouse e teclado (Windows, beta)**: o operador habilita conscientemente o controle em cada sessão — toda sessão inicia em modo somente visualização, conforme a especificação. Eventos de mouse (movimento, botões, roda) e teclado capturados sobre o vídeo no navegador trafegam pelo WebSocket de sinalização, são validados no servidor com a permissão RBAC específica `desktop_control` (separada da permissão de visualizar), retransmitidos pelo canal protobuf ao agente e injetados na sessão interativa pelo helper nativo via `SendInput` — coordenadas absolutas do desktop virtual com compensação de `SM_SWAPBUTTON` para máquinas com botões invertidos e teclas por scan code (independente do layout de teclado do operador). Transições de controle registradas em auditoria. O console só oferece o controle em dispositivos Windows com agente 0.6.0+, e o servidor recusa a habilitação para agentes anteriores como defesa em profundidade. Limitações conhecidas do beta: captura restrita ao monitor primário (multi-monitor na trilha seguinte) e indicação visual local de sessão controlada ainda pendente no dispositivo.
- **Trilha de fluidez do streaming de desktop** — conjunto de melhorias que transformam a responsividade da visualização:
  - **Captura por DXGI Desktop Duplication** no helper Windows (fallback automático para GDI): tearing estruturalmente impossível, repouso real sem consumo quando a tela está estática e regiões sujas calculadas pelo próprio compositor do Windows.
  - **Controlador adaptativo bidirecional**: degradação e restauração automática de taxa/qualidade conforme a saúde do canal medida no navegador, com descarte GOP-aware de quadros na fila do agente (nunca entrega quadro atrasado).
  - **Taxa de até 15 fps** sustentada em rede saudável (era 5).
  - **Pacing RTP por tempo de captura**: os timestamps RTP passam a refletir o instante real de captura de cada quadro em vez do ritmo de chegada em rajadas do encoder, eliminando a distorção de apresentação; combinado com o perfil Constrained Baseline (sem B-frames), encerra o artefato de "avança-e-volta" observado em campo.
  - **Cursor em canal separado a ~30 Hz**: o agente rasteriza a imagem real do cursor (qualquer forma, inclusive cursores customizados de aplicações), envia uma única vez por sessão com cache no navegador e reporta posição/forma/visibilidade somente em transições — o cursor do stream acompanha o movimento com fluidez muito superior à taxa de quadros do vídeo, a característica decisiva de percepção de responsividade apontada na análise comparativa com o DWService.
  - **Dirty-rects ponta a ponta**: somente as regiões alteradas são copiadas da GPU e convertidas para NV12 — CPU do helper caiu de ~72% para ~24% de um núcleo sob movimento contínuo e de ~39% para ~2% em tela estática (medições SURFACE11).
  - **Reescala na GPU por D3D11**: telas acima de 1080p são reescaladas por render-to-texture com filtragem bilinear antes do readback — capturando 4K real (3840×2160), o helper consome 16-17% de um núcleo em movimento contínuo, menos que os 24% medidos em 1080p sem reescala, porque o readback trafega somente os pixels de saída.

### Corrigido

- **Corte da imagem no painel do console**: a cadeia de alturas do layout não era definitiva e o vídeo dimensionado pela largura transbordava a altura do container em ~108 px — a faixa inferior da área de trabalho (incluindo a barra de tarefas) ficava invisível. O vídeo agora preenche exatamente o container e a imagem inteira sempre aparece com letterbox correto, inclusive em tela cheia.

### Validação

- **Controle remoto ponta a ponta no laboratório (SURFACE11)**: movimento de cursor pixel-perfect atravessando letterbox, reescala de monitor 2880×1920 em 175% de DPI e saída reescalada; clique ativando janela real; texto digitado chegando a aplicativo físico; toggle de controle desligado por padrão com confirmação do servidor.
- Decodificação quadro a quadro do bitstream com dirty-rects e reescala GPU: conteúdo espacialmente coerente, sem regiões congeladas nem buracos.
- Suítes do servidor e do agente verdes; console compilando limpo.

## [0.5.0] — 2026-12-20 — desktop remoto por WebRTC/H.264 (fat slice Windows) e blindagem do empacotamento MSI

### Adicionado

- **Streaming de desktop por WebRTC/H.264 na perna servidor↔navegador** (ADR `0004-webrtc-h264-metade-certa.md`): o agente produz bitstream H.264 pelo canal WSS autenticado já existente e o servidor repacotiza em RTP para o navegador via pion/webrtc — UDP com recuperação de jitter/perda e decode por hardware no browser, sem ICE/DTLS/TURN no dispositivo e sem nenhum requisito novo de rede para agentes em redes corporativas restritivas. O contrato de bitstream é agnóstico de transporte e preserva a evolução futura da primeira perna caso a medição de campo o justifique.
- **Helper nativo Windows em Rust (Media Foundation)**: captura GDI da sessão interativa, conversão BGRA→NV12 paralela e encode H.264 pelo Media Foundation do próprio Windows — sem nenhum codec distribuído nem obrigação de royalties (a licença de patentes é da Microsoft como parte do OS). Bitstream Annex-B com SPS/PPS in-band a cada keyframe, keyframes sob demanda por PLI do navegador e bitrate adaptativo. Mesmo desenho de isolamento do pipeline GDI: o helper executa com as credenciais do usuário da sessão, nunca como SYSTEM.
- **Console com player WebRTC**: `<video>` nativo do navegador alimentado por RTCPeerConnection, fallback automático para jpeg-tiles quando o dispositivo/instalação não suporta H.264, estatísticas por `getStats` e presets de qualidade mapeados para bitrate.
- **Servidor**: gateway WebRTC com ICE-lite e multiplexação UDP em porto único configurável (`webrtc_udp_port`, padrão 49999; zero desabilita), sinalização por WebSocket dedicado, keyframe gating (nada é exibido antes do primeiro keyframe), PLI→solicitação de keyframe ao agente e adaptação de bitrate codec-aware. Criação de sessão com `codec: h264` exige Windows e agente ≥ 0.5.0.
- **Empacotamento**: MSI do agente passa a instalar `dmc-stream-h264.exe` junto ao executável — como o MSI é o próprio pacote de atualização, o helper chega aos dispositivos pelo canal de update remoto já existente. O build de release compila o helper Rust automaticamente (`-SkipRustHelper` preserva o fluxo de emergência) e a cadeia de toolchain zig/mingw está documentada e versionada em `tools/rust-mingw-toolchain/`.

### Corrigido

- **Spawn de helpers em modo foreground**: a duplicação de token WTS falhava com "privilege not held" quando o agente executava na própria sessão interativa (desenvolvimento/diagnóstico sem serviço SYSTEM). Quando o agente já está na sessão alvo, os helpers passam a ser disparados diretamente — o contexto de segurança é idêntico ao do processo pai e não há isolamento adicional a obter. Aplicado aos pipelines GDI e H.264.
- **Instalações e upgrades MSI revertiam silenciosamente (erro 1920/1603)**: o agente sem nenhuma configuração encerrava imediatamente ao iniciar como serviço; o MSI interpretava a falha de start como fatal e revertia a transação inteira — instalações frescas sem propriedades de enrollment sempre falhavam, e upgrades falhavam quando o agente ainda não tinha configuração gravada (foi o que impediu a substituição de binários no upgrade do OMEN em campo). O agente passa a permanecer ativo aguardando configuração (recarga periódica de arquivo + registro), comportamento correto de um agente de gerenciamento adotável a qualquer momento. Detalhes da investigação em `docs/decisions/problemas-e-solucoes.md`.
- **Binários sem recurso de versão Win32**: arquivos executáveis sem versão caem nas regras ambíguas de substituição do MSI ("modificado pelo usuário" nunca é substituído). O build de release passa a embutir recurso de versão via goversioninfo — a substituição em upgrades segue a regra de comparação de versão e o Windows exibe versão correta nas propriedades dos binários.
- **Validação empírica do empacotamento blindado**: instalação fresca sem propriedades exit 0 com serviço Running; upgrade 0.5.0→0.5.1 exit 0 com binário corretamente substituído e helper preservado; desinstalação limpa. O teste de upgrade real passa a ser obrigatório na validação de todo release Windows (runbook `instalacao-windows-lab.md` §8.1).

### Validação

- Teste de integração do servidor com cliente pion real exercitando handshake ICE/DTLS completo, keyframe gating e relay RTP; suítes do servidor e do agente verdes, console 49/49.
- **Campo (SURFACE11, validação local ponta a ponta)**: cadeia completa operando no navegador — helper Media Foundation → bitstream WSS → relay RTP → RTCPeerConnection → `<video>`, 1620×1080 a ~50 KiB/s sustentados (~25× menos banda que o MJPEG equivalente medido em campo na 0.4.x), com encode de 2-3ms por quadro.
- MSI validado compilando com ambos os binários.
- **Benchmark comparativo MJPEG×H.264** (mesma máquina, mesma sessão, 1620×1080 alvo 5fps): H.264 sustentou 4,95fps a 43,0 KiB/s (8,7 KiB/quadro médio, deltas de 2-18 KiB e keyframes de 88 KiB); o pipeline não é o gargalo — a captura GDI (~70ms/quadro) limita a taxa. Comparação honesta com ressalva metodológica: em tela ociosa os dois codecs transmitem pouco e a razão aparente é pequena; sob tela ativa o contraste de campo é o da 0.4.x — MJPEG chegou a ~317 KiB/quadro no OMEN (10+ Mbps) enquanto o H.264 medido nesta validação permaneceu na faixa de 40-50 KiB/s total, razão de banda da ordem de **20-25×** em conteúdo real.
- **Campo (OMEN, hardware NVIDIA heterogêneo, validação visual)**: desktop real fluindo no navegador **com vídeo do YouTube em movimento na tela** — 1920×1080 a 5fps plenos e ~30 KiB/s sustentados sob conteúdo ativo contínuo, contra ~10+ Mbps do MJPEG no mesmo hardware na 0.4.x: a redução de ~30× de banda confirmada em cenário real de uso. Cadeia completa validada em hardware heterogêneo: helper Rust/Media Foundation → bitstream WSS autenticado pela LAN → relay RTP → WebRTC no navegador.

## [0.4.1] — 2026-12-20 — correções da validação de campo do streaming e remoção do streaming Wayland por portal

### Corrigido

- **Ajuste ao vivo de taxa/qualidade derrubava o streaming**: um vigia de EOF concorrente no stdin dos helpers de streaming (Windows e Linux) consumia bytes do mesmo pipe disputado pelo decodificador JSON de mensagens de controle, corrompendo qualquer `set_params`/`stop` enviado em sessão e matando o helper. O mesmo defeito fazia mensagens de encerramento se perderem, deixando processos helper órfãos capturando a tela após o fim da sessão. O vigia foi removido — o próprio leitor de controle detecta EOF — e a correção foi validada em campo: a sessão sobrevive ao ajuste ao vivo e não restam helpers após o encerramento.
- **Rota de listagem de sessões implementada**: o endpoint `GET /devices/{id}/desktop-streams`, documentado no OpenAPI 0.4.0, não estava registrado no roteador do servidor; agora retorna os metadados das sessões recentes do dispositivo.

### Removido

- **Streaming contínuo em sessões Wayland pelo portal XDG**: a validação de campo da 0.4.0 demonstrou que o modo degradado — chamadas Screenshot repetidas ao portal — é inseguro na plataforma real. O `xdg-desktop-portal-gnome` do Ubuntu 26.04 sofreu segfaults com core dump durante as sessões de teste (bug upstream conhecido, Ubuntu #2125128: o backend quebra no encerramento de requisições de captura pendentes, situação que o uso contínuo inevitavelmente cria em paradas, timeouts e diálogos não respondidos). Derrubar um componente do desktop do usuário é inaceitável mesmo que raro, e a API Screenshot foi desenhada para capturas ocasionais, não streaming. O método `portal-xdg` deixa de ser aceito como método de streaming (permanece válido e seguro para captura estática ocasional, que segue disponível). Em sessões Wayland o streaming contínuo é recusado com orientação clara até a implementação PipeWire/portal RemoteDesktop prevista no roadmap. Windows (GDI) e Linux X11 (nativo) não são afetados e seguem plenamente suportados. Decisão registrada na atualização do ADR `0003`.

### Validação

- Suítes do servidor e do agente passaram, incluindo novos testes de recusa do método `portal-xdg` no streaming e de listagem da coleção de sessões; vet cruzado Windows/Linux limpo, console 49/49 e typechecks de ambos os frontends.
- A correção do stdin foi validada em campo na VM Ubuntu 26.04 antes da remoção do modo degradado: stream sobreviveu a `set_params` ao vivo e a limpeza de helpers órfãos foi confirmada no encerramento.
- Seis artefatos gerados com as seis assinaturas Ed25519 verificadas criptograficamente e catálogo do portal íntegro. SHA-256 do pacote do portal: `a67ba95c72f6a9c1be91ffffc629c87e5fa12c4ea1eb2ad3b87a68cbc5064470`.
- Portal de produção publicado em 0.4.1 na VPS Contabo com health `0.4.1`, entrada pública no bundle, endpoints protegidos 401, backups pré/pós e monitoramento 15/15 (seção 6.11.32 do runbook do portal); servidor de laboratório autoatualizado pela verificação machine-to-machine real e agente da VM atualizado pelo DEB 0.4.1.
- Validação de campo final na VM Wayland com agente 0.4.1: streaming contínuo recusado ponta a ponta com orientação clara de indisponibilidade (consultado pela nova rota de listagem, também exercitada), e captura estática `linux_portal_xdg` completada normalmente — a remoção do streaming degradado não afetou a captura ocasional.

## [0.4.0] — 2026-12-20 — fundação do desktop remoto: visualização contínua somente leitura

### Adicionado

- **Visualização remota contínua da área de trabalho (somente leitura)**: primeira fatia do desktop remoto completo (roadmap 0.4.x), com decisões registradas no ADR `0003-desktop-remoto-mjpeg-antes-webrtc.md`. O operador inicia uma sessão na guia de controle remoto do dispositivo e passa a ver a tela em tempo real no navegador, renderizada em canvas a partir de tiles JPEG; controles de taxa de quadros (2/5/8/12 fps) e qualidade (econômica/equilibrada/nítida) valem para novas sessões e também se aplicam ao vivo à sessão em curso. Indicadores de resolução, fps medidos, taxa de transferência e mecanismo de captura acompanham a sessão, com opção de tela cheia. Nenhum evento de mouse/teclado é transmitido nesta etapa.
- **Pipeline de streaming no agente** (Windows e Linux): captura contínua executada por helper dedicado na sessão gráfica do usuário — GDI na sessão interativa no Windows, X11 nativo sem dependências em Linux, e portal XDG em loop no GNOME/Wayland (modo degradado de menor taxa, plataforma que não oferece mecanismo legítimo de streaming silencioso sem PipeWire). O núcleo compartilhado detecta mudanças por tiles de 64×64 pixels sobre o quadro escalado, codifica somente os tiles alterados em JPEG e envia heartbeats vazios com a tela parada. Redimensionamento de tela produz keyframe de sincronização e o quadro é escalado proporcionalmente dentro dos limites configurados.
- **Relay e governança no servidor**: uma sessão ativa por dispositivo com limite global de concorrência; frames transitam somente em memória (nunca em banco ou disco) e são retransmitidos ao visualizador pelo WebSocket autenticado com verificação de origem, com descarte de frames antigos para visualizadores lentos — o streaming jamais bloqueia o agente. Watchdogs encerram sessões que não iniciam ou cujo fluxo de frames para. Desligar o visualizador encerra a sessão: captura contínua sem observador não tem propósito nem autorização para continuar. Início, encerramento e anexos de visualizadores são auditados.
- **Consentimento e permissões estendidos ao streaming**: a visualização contínua honra a mesma política de indicação/consentimento local de terminal/comandos/captura estática (global com exceção por dispositivo) e a permissão RBAC `desktop` já existente; exige agente 0.4.0 ou superior.
- **Controle adaptativo de fluxo**: o visualizador reporta estatísticas de decodificação e fps medidos a cada cinco segundos; o servidor ajusta automaticamente a taxa/qualidade do fluxo quando o visualizador não acompanha, e repassa os ajustes manuais do operador ao agente em tempo real sem reiniciar a sessão.
- Endpoints REST/WebSocket documentados no OpenAPI 0.4.0: criação, consulta, listagem, encerramento e canal do visualizador de sessões de visualização remota.

### Validação

- `go vet` e `go test ./...` do servidor passaram, incluindo pipeline completo de streaming com agente simulado (criação, conflito de concorrência, relay binário no formato do visualizador, ajuste de parâmetros ao vivo, parada confirmada pelo agente, recusa de agente antigo/parâmetros inválidos/usuário sem permissão); compilação cruzada Windows/Linux do agente verificada; testes unitários do núcleo de tiles/diff/JPEG do agente passaram.
- `npm run typecheck`, `npm test` (49/49) e build do console passaram, incluindo renderização do painel de visualização, requisito de versão e traduções em inglês.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.4.0.tar.gz` foram gerados; as seis assinaturas Ed25519 dos manifestos de atualização (três de agente, três de servidor) foram verificadas criptograficamente com a chave pública de release e os seis artefatos do catálogo conferiram presença/tamanho/SHA-256 com o `verify_artifacts.py` versionado. SHA-256 do pacote do portal: `24b9fb594570ad0cdf188712bce380f6bbed1420be6b5ed91049a7bd46b67e2b`.

## [0.2.31] — 2026-12-19 — melhorias de uso do console e último usuário em Linux

### Adicionado

- Preferência por usuário **Abrir em nova guia** na lista de dispositivos: marcada, as páginas de dispositivos abrem em nova guia do navegador (comportamento anterior, mantido como padrão); desmarcada, abrem na guia atual. A preferência é persistida no servidor junto às demais preferências de interface (`open_devices_in_new_tab`).
- Seletor de unidade no explorador de arquivos para dispositivos Windows: a unidade passa a ser escolhida em uma lista das letras disponíveis derivadas do inventário de discos do agente, em vez de exigir digitação manual da letra no caminho; a digitação de caminho completo permanece possível no campo ao lado.

### Corrigido

- Dispositivos Linux não exibiam o último usuário logado: o systemd 258 não grava mais utmp/wtmp, esvaziando o `last` em distribuições novas (como o Ubuntu 26.04 do laboratório). O agente passa a derivar o último usuário da sessão de usuário mais recente reportada pelo systemd-logind, mantendo o `last` somente como fallback histórico quando não há sessão viva; a falha do `last` também deixou de rebaixar a coleta para `partial` quando o logind já responde pelo usuário.
- O explorador de arquivos embutido na página de um dispositivo exibia transferências, cópias e exclusões de todos os dispositivos do servidor; nesse contexto as listas passam a mostrar somente operações que envolvem o dispositivo da página (como origem ou destino), preservando a visibilidade das cópias entre dispositivos iniciadas pelo painel.

### Alterado

- Página de dispositivo aberta em nova guia (identificada pelo parâmetro de navegação) não exibe mais o botão de voltar no canto superior esquerdo, pois a lista de dispositivos está em outra guia.
- Na página do dispositivo, os botões de recursos e os nomes das guias abertas passam a exibir somente os ícones em larguras abaixo de 1280px, eliminando a rolagem horizontal da barra em telas estreitas; rótulos continuam acessíveis por `title`/`aria-label`.
- A lista de dispositivos em modo estreito/vertical passa a exibir somente nome, status, último contato e último usuário por dispositivo (além das ações administrativas), tornando os cartões compactos.


### Validação

- `go vet` e `go test ./...` do servidor passaram; compilação cruzada Linux amd64/arm64 e Windows do agente verificada; novo teste unitário `TestLinuxLastLoggedInUserFromSessions` cobre a derivação do último usuário pelas sessões do logind.
- `npm run typecheck`, `npm test` (46/46) e `npm run build:portal` passaram.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.31.tar.gz` foram gerados; as seis assinaturas Ed25519 dos manifestos de atualização foram verificadas criptograficamente com a chave pública de release e os seis artefatos do catálogo conferiram presença/tamanho/SHA-256. SHA-256 do pacote do portal: `fb8216256ab24ecd23035d85bd532dd1ca04aef94f1df3b3c673ccaa375f9ad3`.

## [Operacional] — 2026-12-19 — publicação operacional do portal 0.2.31 na Contabo

- Publicação dos seis artefatos 0.2.31 na VPS Contabo concluída: catálogo ativado por rename atômico após validação de presença/tamanho/SHA-256 com o `verify_artifacts.py` versionado, seis assinaturas Ed25519 verificadas criptograficamente na estação, `PORTAL_VERSION=0.2.31`, imagens x86_64 construídas nativamente, containers saudáveis, health externo `0.2.31`, chave pública de licenciamento inalterada, endpoints de download/atualização protegidos e backups pré/pós concluídos. Registro completo na seção 6.11.30 do runbook do portal.

## [Operacional] — 2026-12-19 — publicação operacional do portal 0.2.30 na Contabo

- Publicação dos seis artefatos 0.2.30 na VPS Contabo concluída: catálogo ativado por rename atômico após validação de presença/tamanho/SHA-256 com o `verify_artifacts.py` versionado, `PORTAL_VERSION=0.2.30`, quatro imagens x86_64 construídas nativamente, containers saudáveis, health externo `0.2.30`, endpoints de download autenticados e monitoramento final 15/15. Registro completo na seção 6.11.29 do runbook do portal.
- Cadeia de atualização dos ambientes exercida integralmente pelos mecanismos do produto: o servidor DMC de laboratório (Windows x64) detectou a 0.2.30 pela verificação machine-to-machine real contra o portal de produção e se autoatualizou com download/verificação/instalação assistidos; o agente Linux da VM de campo foi atualizado pela atualização remota assinada, substituindo o binário de desenvolvimento pelo artefato oficial bit a bit. Teste final de captura com método explícito `portal-xdg` concluído com imagem real do desktop.

## [Operacional] — 2026-12-19 — publicação operacional do portal 0.2.29 na Contabo

### Publicado

- Primeira publicação de versão executada já na VPS Contabo definitiva, após o cutover Oracle→Contabo: catálogo com os seis artefatos 0.2.29 ativado por rename atômico após validação de presença/tamanho/SHA-256/assinaturas, `PORTAL_VERSION=0.2.29`, quatro imagens x86_64 construídas nativamente e todos os containers saudáveis.
- Health externo passou a responder `0.2.29`; a página pública de evolução passou a exibir a entrada 0.2.29; downloads e seleção machine-to-machine continuam autenticados e foram exercitados com credencial temporária removida para Windows x64, Linux amd64 e Linux arm64, com downloads parciais HTTP 206 e cabeçalhos corretos.
- A publicação também corrigiu o `PORTAL_VERSION` residual 0.2.3 no `.env` da Contabo, efeito colateral da recriação do arquivo durante o cutover, que fazia o health reportar versão incorreta apesar de o catálogo já estar em 0.2.28.
- Uma falha transitória das verificações externas do monitoramento foi rastreada até cache DNS do `systemd-resolved` da própria VPS, que ainda resolvia o domínio para o IP antigo da Oracle; `resolvectl flush-caches` corrigiu imediatamente, sem alteração de aplicação/DNS/firewall. A armadilha foi registrada nos runbooks e em `docs/decisions/problemas-e-solucoes.md`.
- Backup pré-deploy `portal-20261219T191200Z.pgdump.age` (60.293 bytes) e pós-recriação `portal-20261219T192310Z.pgdump.age` (60.428 bytes) concluídos; monitoramento final 15/15 verificações `ok`; cache Docker reconstruível de 2,949 GB removido e filesystem em 6%. Registro completo na seção 6.11.28 de `docs/runbooks/portal-api-desenvolvimento.md`.

## [0.2.30] — 2026-12-19 — captura Wayland pelo portal XDG e correção do painel de consentimento

### Adicionado

- Captura de área de trabalho em sessões Wayland pelo portal XDG (`org.freedesktop.portal.Screenshot`), implementada no próprio agente Linux com cliente D-Bus nativo em Go (`godbus/dbus`), sem nenhuma dependência de pacotes no dispositivo. Este é o único mecanismo legítimo remanescente no GNOME atual: a interface privada do shell passou a aceitar exclusivamente os backends de portal e o daemon de teclas de mídia — nem mesmo o `gnome-screenshot` consegue mais capturar, conforme comprovado em laboratório no Ubuntu 26.04 (a chamada falha com `AccessDenied` mesmo quando o chamador possui o nome de barramento historicamente confiável). O agente reexecuta a si mesmo como helper dentro da sessão gráfica com as credenciais do usuário — o mesmo desenho da captura X11 nativa — e conversa diretamente com o portal: semeia a permissão `yes` do app-id vazio no permission store da sessão (sem a qual o backend GNOME exibiria um diálogo interativo a cada captura, inviabilizando máquinas não supervisionadas), solicita a captura não interativa, aguarda o sinal de resposta com tempo limite, lê o PNG produzido e remove o resíduo da pasta de imagens do usuário. A semeadura é decisão consciente do produto: o agente é software de gerenciamento instalado pelo administrador e a autorização efetiva ao usuário local continua governada integralmente pela política de consentimento do DMC acima desta camada.
- Novo método de captura `portal-xdg` selecionável pelo operador e primeiro candidato automático em sessões Wayland, à frente de grim/gnome-screenshot/spectacle; a sondagem de capacidades verifica de fato a presença do `org.freedesktop.portal.Desktop` no barramento da sessão executando o subcomando `portal-probe` como o usuário gráfico, sem realizar captura. O servidor passa a aceitar `portal-xdg` na validação de métodos; o console exibe rótulos amigáveis de todos os métodos no seletor e o mecanismo `linux_portal_xdg` nos resultados, com traduções em inglês.

### Corrigido

- O painel **Consentimento local** do console não conseguia gravar a exceção por dispositivo: o componente serializava o corpo da requisição em JSON manualmente e o helper `api()` serializava novamente, fazendo o servidor rejeitar o pedido com `invalid_json`. A dupla serialização foi removida; o endpoint em si sempre esteve correto, como comprovam os testes de backend.

### Validação em campo

- Fluxo completo validado em VM real Ubuntu 26.04.1 LTS com sessão GNOME/Wayland e agente 0.2.30: duas capturas consecutivas concluídas com mecanismo `linux_portal_xdg` em modo automático, imagem JPEG com o conteúdo real e atual do desktop entregue ao console, sem nenhuma interação na máquina e sem nenhum pacote instalado — incluindo a primeira captura, na qual o helper semeia a permissão sozinho.
- `go vet` e `go test ./...` passaram; compilação cruzada Linux amd64/arm64 do agente verificada; `npm run typecheck` e `npm test` do console passaram (46/46).
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.30.tar.gz` foram gerados; a validação conferiu versões, assinaturas e equivalência dos agentes embutidos conforme o procedimento das versões anteriores. SHA-256 do pacote do portal: `ba810cf2a10465dd1a5a759a133a35f1533c5d13c1a098997b951612444a3bd2`.

## [0.2.29] — 2026-12-19 — correção da presença online/offline após reinício do servidor

### Corrigido

- Dispositivos que estavam persistidos como `online` no SQLite deixaram de permanecer incorretamente online indefinidamente quando o servidor DMC é encerrado abruptamente, sofre queda de energia ou reinicia antes que os handlers websocket executem a limpeza de presença. Na inicialização, antes de aceitar conexões, o servidor agora reconcilia todos os dispositivos persistidos como `online` para `offline`; agentes realmente ativos voltam a aparecer online automaticamente no primeiro heartbeat após reconectar.
- O encerramento controlado do servidor passou a fechar explicitamente as sessões websocket dos agentes e aguardar sua finalização por até cinco segundos. Isso permite que os handlers executem as limpezas já existentes — marcação offline, encerramento de terminais e falha de operações dependentes — em vez de depender exclusivamente da reconciliação da próxima inicialização.
- A importação de backup passou a aplicar a mesma reconciliação de presença após restaurar o banco, porque o backup pode ter sido exportado em um momento em que dispositivos constavam como online sem que essas sessões existam no processo atual.

### Alterado

- O contrato OpenAPI passa à versão 0.2.29; não houve alteração de endpoints, schemas ou protocolo de agentes.
- A especificação técnica passou a documentar o comportamento definitivo de presença, heartbeat e reconciliação; a página pública `#/evolucao` recebeu a entrada 0.2.29.
- Instaladores/pacotes passam à versão 0.2.29: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados.

### Validação

- `go vet` e `go test ./...` passaram, incluindo novos testes de regressão que comprovam que a reconciliação converte somente dispositivos `online` — preservando `offline`, `pending` e `disabled` — e que o fechamento explícito encerra uma sessão websocket real de agente persistindo a transição para `offline`.
- `npm run typecheck`, `npm run test:admin` (46/46) e `npm run build:portal` passaram; o console administrativo embutido foi compilado durante a geração dos instaladores.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.29.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.29` dos MSIs, equivalência bit a bit dos agentes embutidos nos pacotes do servidor com os artefatos independentes, presença do console web embutido, hashes/tamanhos dos seis artefatos do manifesto do portal e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `8b1bfea10ae993817f886d5fda9ff8393dfcc40daebc6b159138e122e5766b0e`.

## [Operacional] — 2026-12-19 — cutover definitivo: portal de produção migrado da Oracle Cloud para a Contabo

### Migração executada

- Portal comercial de produção migrado definitivamente da VPS Oracle Cloud (ARM64) para a VPS Contabo (x86_64) no mesmo dia do ensaio validado: backup fresco de produção restaurado com contagens verificadas idênticas à base viva, convergência final `failed=0` com os domínios de produção, DNS de `portal.anducore.com`/`anducore.com`/`www.anducore.com` apontado para o novo IP e certificados Let's Encrypt de produção emitidos automaticamente.
- Produção validada no provedor novo: health 200, certificado válido `CN=portal.anducore.com` e chave pública de licenciamento byte-idêntica — nenhum servidor DMC cliente percebe a migração nem precisa de reconfiguração, e os webhooks Paddle continuam resolvendo pelo mesmo domínio.
- VPS Oracle preservada em standby com o serviço parado (eliminação de escrita split-brain durante a convergência do DNS); rollback documentado no runbook caso necessário nos próximos dias.
- `host_vars/vps-contabo` passou a refletir os domínios de produção como configuração de referência versionada.

### Documentado

- `docs/runbooks/portal-disaster-recovery.md` ganhou a seção 10 com o registro do cutover executado e mais uma armadilha observada na operação real: reiniciar `netfilter-persistent` com Docker ativo derruba as cadeias dinâmicas do Docker (reparo: restart do daemon), inofensivo no boot normal.
- Marco registrado em `docs/project/marcos-alcancados.md`; pendências de encerramento anotadas no runbook (remover DNS de teste ao desmontar o ensaio, liberar a Oracle após o standby).

## [Operacional] — 2026-12-19 — primeiro ensaio real de disaster recovery validado em VPS Contabo

### Validado em reconstrução bare-metal

- Primeiro ensaio real do procedimento de disaster recovery executado em VPS Contabo Cloud VPS 4 (x86_64, 4 vCPU, 8 GB RAM, Ubuntu 24.04) partindo de reinstalação limpa do sistema operacional: convergência Ansible completa (`failed=0`), compilação nativa das quatro imagens Docker para x86 sem nenhum ajuste de Dockerfile, certificado Let's Encrypt emitido automaticamente para o domínio de ensaio `portal-teste.anducore.com` e portal no ar com health público íntegro.
- Restauração do banco validada nos dois modos do `restore.yml` com backup real criptografado de produção: contagens fiéis ao snapshot em todas as tabelas centrais, religamento automático do portal-api com health 200 e remoção garantida da chave privada age do servidor.
- **Identidade criptográfica de licenciamento preservada:** a chave pública Ed25519 servida pela VPS reconstruída é byte-idêntica à da produção Oracle — licenças assinadas antes ou depois de uma migração são intercambiáveis e os servidores DMC não percebem a troca.
- Ciclo de proteção restabelecido na máquina nova: backup horário executado automaticamente minutos após a convergência; downloads respondem 401 sem autenticação; firewall ativo idêntico ao de produção.

### Corrigido (defeitos reais encontrados pelo ensaio)

- O `when` das tarefas de escrita de segredos e sincronização de artefatos nunca podia ser ativado por host: `vars_files` carregava os defaults de `group_vars` com precedência maior que `host_vars`. O carregamento manual foi removido — o inventário já carrega group_vars com a precedência correta.
- Handler de firewall corrigido de `reloaded` para `restarted`: `netfilter-persistent` não implementa reload no Ubuntu 24.04 e a falha nunca apareceu na Oracle porque o firewall de lá foi aplicado manualmente antes do Ansible existir. Adicionado `flush_handlers` imediato para que execuções incompletas não deixem as regras escritas no disco mas inativas.
- Sincronizações rsync passam a usar o wrapper `/usr/local/bin/rsync-sudo` instalado no destino: o rsync >= 3.4 do nó de controle quebra a divisão de argumentos de `--rsync-path=sudo rsync` e a sincronização falhava com "sudo: unrecognized option '--server'".
- Price IDs e client token do Paddle sandbox — antes estado oculto existente apenas no `.env` manual da produção — passam a `group_vars/all/vars.yml` e o template de `.env` passa a renderizar o client token; sem eles o portal-api entrava em loop de restart na máquina reconstruída. Não são segredos: são identificadores visíveis no navegador durante o checkout.
- Template de firewall multi-provedor: a cadeia `InstanceServices` (específica da Oracle Cloud) passa a ser condicional a `portal_provider == oracle`, com equivalência byte a byte validada para o render Oracle e render limpo para demais provedores.

### Documentado

- `docs/runbooks/portal-disaster-recovery.md` ganhou a seção de evidências do ensaio e oito novas armadilhas reais na seção de falhas conhecidas, incluindo: `ansible.cfg` ignorado em `/mnt/c` no WSL (solução com `ANSIBLE_CONFIG` no home nativo), `netfilter-persistent save` como operação destrutiva de configuração, necessidade de remover `.env` gerado com valores errados antes de reexecutar (`force:false` por design), comportamento da reinstalação de OS da Contabo (IPv4 preservado, bootstrap precisa ser refeito) e o efeito colateral benigno de a VPS de ensaio também emitir backups por e-mail.
- `host_vars/vps-contabo/vars.yml` passa a ser versionado como referência de configuração de ambiente de ensaio (sem segredos).
- Lacuna de custódia encontrada e corrigida: a cópia local do catálogo de artefatos tinha 6 de 24 itens publicados; custódia completa sincronizada da produção (394 MB) — sem ela, a reposição de artefatos em DR seria parcial.

## [0.2.28] — 2026-12-20 — consentimento local funcional em Linux e política por dispositivo

### Adicionado

- Diálogo nativo de consentimento local implementado no próprio agente Linux sobre o protocolo X11 (xgb), eliminando a dependência de zenity/kdialog como caminho primário. O agente reexecuta a si mesmo como `remote-consent-helper` dentro da sessão gráfica com as credenciais do usuário — o mesmo desenho já comprovado no Windows — e apresenta janela própria com a descrição da operação, o solicitante, contagem regressiva visível e botões explícitos **Permitir**/**Negar** (ou aviso passivo com **OK** nos modos de indicação). Por usar X11 puro, o diálogo funciona tanto em sessões X11 quanto em sessões Wayland através do Xwayland presente por padrão nas distribuições com ambiente gráfico, sem nenhum pacote adicional no dispositivo. A descoberta da conexão tenta displays presentes em `/tmp/.X11-unix` e combinações de cookies Xauthority — incluindo os arquivos `.mutter-Xwaylandauth.*` que o GNOME/Wayland cria para o Xwayland e os caminhos de GDM — até obter conexão autenticada. zenity/kdialog permanecem como contingência somente quando o diálogo nativo não consegue conexão com o servidor X; quando nenhum caminho é possível, a operação falha fechada com erro explícito.
- Política de consentimento local por dispositivo, persistida pela migração `000027_device_consent_policies.sql` e gerenciada pelos endpoints administradores `GET/PUT/DELETE /devices/{id}/consent-policy`. A exceção por dispositivo prevalece sobre a política global do servidor nos três modos (`disabled`, `notify`, `consent`) e o tempo limite pode ser próprio ou herdado; a ausência de exceção significa herança integral da política global. A finalidade declarada são servidores não supervisionados e terminais de monitoração em locais inacessíveis, que não têm usuário local disponível para consentir — sem abrir mão da exigência de consentimento no restante do parque. A resolução efetiva é aplicada na criação de terminal remoto, execução de comandos e captura de área de trabalho, inclusive na verificação `local_consent_unsupported` para agentes antigos.
- Guia **Consentimento local** na área de trabalho dedicada do dispositivo no console administrativo, visível somente para administradores: exibe a política global, a política vigente no dispositivo com indicação de herança/exceção e permite gravar, alterar ou remover a exceção com feedback imediato. Textos traduzidos para inglês.

### Segurança e auditoria

- Reduzir ou eliminar consentimento enfraquece a proteção do usuário local, por isso a exceção por dispositivo é restrita a administradores e toda alteração é auditada em `device.consent_policy_updated` e `device.consent_policy_removed` com modo anterior/novo e tempo limite.
- O diálogo nativo executa com `syscall.Credential` do usuário da sessão gráfica, nunca como root; o helper é o próprio binário do agente localizado por `os.Executable`, sem caminhos controláveis por terceiros; o conteúdo do comando não é exibido localmente porque pode conter segredos; ausência de resposta dentro do tempo limite, recusa, fechamento da janela ou tecla Escape negam a operação — a decisão segura é sempre a ausência de consentimento.

### Alterado

- O contrato OpenAPI passa à versão 0.2.28 com os três endpoints de política de consentimento por dispositivo e os schemas correspondentes.
- A política efetiva de consentimento deixou de ser exclusivamente global no servidor: terminal, comandos e captura passam a resolver primeiro a exceção do dispositivo e só então a política global. A página pública `#/evolucao` recebeu a entrada 0.2.28.
- Instaladores/pacotes passam à versão 0.2.28: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados.

### Validação

- `go vet` e `go test` passaram, incluindo novos testes de backend: ciclo completo da política por dispositivo (herança inicial, validação de modo/tempo limite inválidos, exceção de consentimento com herança do tempo limite global, tempo limite próprio, exceção desativada para máquina não supervisionada, remoção com retorno à herança, 404 em segunda remoção e em dispositivo inexistente) e recusa de todos os métodos para operadores não administradores; testes unitários do agente cobrem a conversão Latin-1 dos acentos de português e a quebra de linhas do diálogo. Compilação cruzada Linux/Windows do agente confirmada, `npm run typecheck`, `npm test` (46/46) e build do console passaram.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.28.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.28` dos MSIs, equivalência bit a bit dos agentes embutidos nos pacotes do servidor (Linux amd64/arm64 e Windows x64) com os artefatos independentes, console web incorporado, hashes/tamanhos dos seis artefatos do manifesto do portal e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `72b70b24a1bf4ea33343546b08cf6ff12d97e2e1d59d76720eeeb2ed8f6123ab`.
- Pendência consciente: o diálogo nativo X11 foi implementado contra a especificação do protocolo e validado em compilação/testes unitários, mas sua apresentação real — renderização, foco, cliques e contagem regressiva em sessão gráfica X11 e em Wayland via Xwayland — depende de validação de campo na VM Ubuntu de laboratório antes de ser considerado comprovado; em sessões Wayland sem Xwayland (incomuns) o caminho nativo não se aplica e restam zenity/kdialog como contingência.

## [Operacional] — 2026-12-18 — automação de disaster recovery e migração de VPS do portal

### Adicionado

- Escrita opcional de segredos operacionais a partir do Ansible Vault no `infra/portal/ansible/playbook.yml`: com `portal_write_secrets=true`, a chave Ed25519 de licenciamento, a chave pública age de backups, a senha SMTP, as credenciais Paddle e a configuração rclone definidos no vault cifrado são gravados em `/opt/anducore-portal/secrets/` com `root:10001`/0640 e `no_log`, eliminando a restauração manual de segredos em reconstruções. O modelo `vault.yml.example` foi reescrito documentando cada item e a possibilidade de definir `portal_postgres_password` no vault — viável porque `pg_dump` não carrega senhas de roles, permitindo senha nova na máquina nova.
- Sincronização opcional do catálogo de artefatos publicados com `portal_sync_artifacts=true`: rsync de `dist/portal-artifacts/` do nó de controle com `--chown=root:10001` e `delete:false` por segurança, seguida de verificação automática de presença/tamanho/SHA-256 de todos os itens do manifesto ativo pelo novo `infra/portal/ansible/files/verify_artifacts.py`, com falha da execução em qualquer divergência.
- Novo playbook `infra/portal/ansible/restore.yml` de restauração automatizada do banco PostgreSQL do portal: copia backup criptografado e chave privada age somente durante a execução, interrompe o `portal-api` no modo produção, executa o `restore.sh` versionado, reporta contagens exatas das tabelas centrais, religa o serviço, aguarda health e remove todo material sensível do container e do host mesmo em caso de falha. Restauração de produção exige confirmação textual `-e portal_restore_confirm=RESTAURAR`; o modo `-e portal_restore_test_mode=true` restaura em `portal_restore_test` sem interromper o serviço.
- Novo runbook consolidado `docs/runbooks/portal-disaster-recovery.md` com a sequência única de reconstrução completa/migração de VPS: pré-requisitos de custódia, requisitos de contratação, convergência Ansible, restauração do banco, checklist de validação ponta a ponta, cutover definitivo de DNS, rollback e armadilhas conhecidas por provedor. O runbook registra honestamente que a automação de segredos/artefatos/restauração ainda não foi exercitada em máquina real e deve ser validada/corrigida no primeiro ensaio bare-metal.

### Alterado

- A seção 6.11.3 de `docs/runbooks/portal-api-desenvolvimento.md` passa a documentar as três automações novas e reduz os passos manuais restantes de reconstrução total a criação da VPS/regras de rede no provedor, acesso SSH inicial e ajuste do `.env` para o domínio correto. O texto da seção 6 que ainda listava Ansible/backups/monitoramento como pendentes foi corrigido para refletir o estado implementado.
- `AGENTS.md` registra o novo runbook no mapa de documentos e atualiza a baseline técnica para refletir o provisionamento Ansible implementado.

### Validação

- `ansible-playbook --syntax-check` passou para `playbook.yml` e `restore.yml` com ansible-core e coleção `ansible.posix` instalados no WSL; sintaxe YAML dos group_vars validada por parse completo. O formato octal `--chmod=D0750,F0640` do rsync e a opção `--chown` foram verificados empiricamente produzindo exatamente os modos esperados, e o script `verify_artifacts.py` foi confirmado em line endings LF. A validação em máquina real permanece pendente por depender de VPS nova e ocorrerá no ensaio de migração planejado.

## [0.2.27] — 2026-12-19 — captura X11 nativa sem dependências e instalação remota assistida do gnome-screenshot

### Adicionado

- Captura X11 nativa implementada no próprio binário do agente Linux usando o protocolo X11 por biblioteca Go pura (xgb), sem nenhuma dependência de pacotes ou ferramentas externas no dispositivo. A captura executa como processo auxiliar com as credenciais e o ambiente do usuário da sessão gráfica — nunca como root — usando o cookie Xauthority do próprio usuário, lê a janela raiz inteira em depth 24 (24/32 bpp) com ativação de big-requests para imagens grandes e recusa explicitamente formatos de pixel fora do suportado em vez de produzir imagem incorreta. Em sessões X11, o mecanismo nativo é o primeiro candidato, antes de ImageMagick/gnome-screenshot/spectacle. A descoberta de Xauthority passou a considerar também os caminhos de GDM e SDDM em `/run/user/<uid>`.
- Sondagem de capacidades de captura sob demanda pelo endpoint `GET /devices/{id}/desktop-capture-capabilities`, disponível a usuários com permissão `desktop` e agente 0.2.27 ou superior. A sondagem reporta tipo da sessão gráfica (x11/wayland/none), usuário da sessão, ambiente de desktop detectado em melhor esforço por processos da sessão (gnome, kde, xfce, cinnamon, mate, lxqt, sway), ID da distribuição conforme `/etc/os-release`, métodos de captura realmente utilizáveis no momento e viabilidade de instalação do gnome-screenshot — sem executar nenhuma captura nem expor imagem. Em agentes anteriores à 0.2.27, a resposta é 200 com estado `unsupported` explícito.
- Instalação remota assistida do gnome-screenshot pelos endpoints administradores `POST/GET /devices/{id}/desktop-capture-tool-installs` e `GET /devices/{id}/desktop-capture-tool-installs/{installId}`, exigindo agente Linux 0.2.27 ou superior. O agente aplica whitelist rígida aceitando somente o pacote gnome-screenshot — qualquer outro nome é recusado antes de tocar no sistema — executa `apt-get install` com frontend não interativo e timeout de quatro minutos por etapa, tenta `apt-get update` seguido de nova instalação quando a primeira falha, confirma a presença executável no PATH após a instalação e retorna somente o final sanitizado da saída (limitado a poucos KiB). Somente uma instalação por dispositivo por vez; desconexão do agente falha a operação; resultados ficam somente em memória por até dez minutos. Operações concorrentes são serializadas no agente por mutex.
- Seleção de método de captura pelo operador no console: o diálogo de confirmação passa a oferecer os métodos anunciados pelas capacidades do dispositivo — automático (padrão), native-x11, gnome-screenshot, grim, spectacle ou imagemagick — e o servidor valida o nome contra whitelist antes de repassar ao agente, que falha explicitamente quando o método forçado é inaplicável ao tipo da sessão. O painel exibe sessão, ambiente, distribuição e métodos disponíveis, com ressondagem manual.
- Botão de instalação do gnome-screenshot no painel de captura, visível somente para administradores em dispositivos Linux nos quais a sondagem confirme apt disponível e gnome-screenshot ausente, com diálogo de confirmação que declara a alteração no sistema, acompanhamento em tempo real, exibição sanitizada da saída do apt e ressondagem automática das capacidades após instalação confirmada.

### Segurança e auditoria

- A instalação remota é restrita a administradores, usa whitelist rígida em duas camadas (servidor e agente), nunca aceita nomes arbitrários de pacotes, é auditada em `device.desktop_capture_tool_install_requested` e `device.desktop_capture_tool_install_finished` com solicitante, resultado e estado final, e falha fechada quando a ferramenta não se confirma disponível após a instalação.
- A captura X11 nativa herda todas as propriedades da 0.2.26: consentimento/indicação local conforme a política, falha explícita em sessão bloqueada e execução jamais como serviço/root — o auxiliar executa com `syscall.Credential` do usuário da sessão.
- Limitação física documentada: a captura X11 nativa só enxerga sessões X11; em sessões Wayland ela não é candidata, e o GNOME/Wayland depende do gnome-screenshot instalado — a plataforma deliberadamente bloqueia captura silenciosa por terceiros (inclusive a interface D-Bus do próprio shell, confirmado em laboratório com `AccessDenied` no Ubuntu 26.04), o que motivou o desenho de instalação assistida em vez de contorno.

### Alterado

- O contrato Protobuf `dmc/agent/v1` recebeu o campo `method` em `DesktopCaptureRequest` e as mensagens `DesktopCaptureCapabilitiesRequest/Report` e `DesktopCaptureToolInstallRequest/Result` com envelopes bidirecionais; o contrato OpenAPI passa à versão 0.2.27 com os novos endpoints e schemas, totalizando 100 caminhos.
- A cadeia de candidatos Linux em sessões X11 passa a iniciar pela captura nativa; a seleção automática em Wayland permanece grim/gnome-screenshot/spectacle conforme disponibilidade. A página pública `#/evolucao` recebeu a entrada 0.2.27.
- Instaladores/pacotes passam à versão 0.2.27: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados.

### Validação

- `go vet` e `go test` passaram, incluindo novos testes de ponta a ponta em memória: repasse e validação do método de captura ao agente, sondagem de capacidades com método nativo-x11, resposta `unsupported` em agente 0.2.26, pipeline completo de instalação com confirmação, recusa de operator por RBAC e recusa de ferramenta fora da whitelist; testes unitários do agente cobrem a normalização do método e a recusa de qualquer ferramenta fora da whitelist antes de qualquer ação no sistema, incluindo entradas com metacaracteres. Compilação cruzada Linux/Windows do agente confirmada.
- `npm run typecheck`, `npm test` (45/45) e build do console administrativo passaram com as novas traduções em inglês; o documento OpenAPI 3.1 foi parseado como YAML válido na versão 0.2.27; typecheck do portal web passou.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.27.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.27` dos MSIs, equivalência bit a bit dos pacotes de agente embutidos nos payloads do servidor com os artefatos independentes, hashes/tamanhos do manifesto do portal contra os seis arquivos e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `202cb96f1fa54638e734a0fd990076c4f651e78e7aac506616d250fef9cbb31b`.
- Pendências conscientes: a captura X11 nativa foi implementada contra a especificação do protocolo e validada em compilação/testes unitários, mas ainda não exercitada em sessão X11 real de laboratório; a validação de campo no Ubuntu 26.04 GNOME/Wayland com instalação remota do gnome-screenshot permanece como verificação operacional recomendada antes de uso produtivo em Linux.

## [0.2.26] — 2026-12-18 — captura estática autorizada da área de trabalho

### Adicionado

- Captura estática sob demanda da área de trabalho em Windows e Linux, primeira fatia preparatória do desktop remoto. A área de trabalho dedicada do dispositivo no console administrativo ganhou a guia de visualização remota (`DesktopCapturePanel`), na qual operadores autorizados solicitam uma captura única mediante confirmação explícita em diálogo, escolhem predefinições de qualidade/tamanho JPEG, acompanham o resultado e podem baixar a imagem. Não há streaming contínuo nem controle de mouse/teclado nesta etapa.
- Nova permissão granular `desktop` na matriz RBAC de acesso remoto, persistida pela migração `000026_remote_access_desktop_permission.sql` — que recria as tabelas de concessões/exceções ampliando a restrição `CHECK`, por limitação do SQLite — e avaliada com a mesma precedência individual > grupo mais restritivo > base das permissões `terminal`/`command`. Administradores permanecem irrestritos; visualizadores não recebem acesso efetivo por se tratar de operação de controle/observação remota.
- Endpoints do servidor `POST /devices/{id}/desktop-captures`, `GET /devices/{id}/desktop-captures`, `GET /devices/{id}/desktop-captures/{captureId}` e `GET /devices/{id}/desktop-captures/{captureId}/image`, exigindo agente 0.2.26 ou superior, dispositivo aprovado/online e a permissão `desktop` efetiva. O contrato Protobuf `dmc/agent/v1` recebeu as mensagens de captura no campo 24.
- Integração com a política global de indicação/consentimento local introduzida na 0.2.24: no modo `consent`, a captura depende de aprovação do usuário local dentro do timeout configurado e falha fechada em recusa, expiração, ausência de sessão gráfica ou agente incompatível; no modo `notify`, a sessão local é avisada sem bloquear.
- Mecanismo de captura Windows por processo auxiliar GDI executado dentro da sessão interativa do usuário, com falha explícita e declarada em tela bloqueada ou desktop seguro. No Linux, o agente identifica a sessão gráfica pelo systemd-logind e utiliza ferramentas legítimas disponíveis — `grim`/`gnome-screenshot`/`spectacle` em Wayland ou `import`/`magick` em X11 — declarando indisponibilidade quando nenhum mecanismo existe.
- Limites de privacidade e recurso no servidor: imagens JPEG de até 3 MiB mantidas somente em memória — nunca em banco de dados ou disco — com retenção de dois minutos, no máximo 16 capturas retidas, uma captura ativa por dispositivo, quatro concorrentes globais e timeout de 155 segundos; desconexão do agente falha a captura em andamento. Visibilidade restrita: administradores veem todas as capturas; demais operadores veem somente as próprias.

### Segurança e auditoria

- No Linux, os arquivos temporários PNG produzidos pelas ferramentas de captura passaram a ser lidos com as credenciais do próprio usuário da sessão gráfica — nunca como root/serviço — impedindo que a substituição do arquivo temporário se transforme em leitura privilegiada de arquivos arbitrários do sistema.
- Auditoria registra `device.desktop_capture_requested`, `device.desktop_capture_finished` e `device.desktop_capture_image_accessed`, incluindo solicitante, resultado e cada acesso à imagem, que não é cacheável.
- A captura nunca é automática ou contínua: cada imagem exige ação explícita do operador, e o consentimento local, quando exigido pela política, não pode ser contornado por agentes antigos — versões anteriores à 0.2.26 são recusadas explicitamente.
- Pendências conscientes documentadas: validação real em laboratório X11/Wayland ainda não executada — o comportamento Linux foi implementado contra a especificação das ferramentas e testado em compilação/unitário, mas não confirmado em sessões gráficas reais; streaming, controle de entrada e multi-monitor completo permanecem para as próximas fatias do desktop remoto.

### Alterado

- O contrato OpenAPI foi atualizado para a versão 0.2.26 com os endpoints/schemas de captura de área de trabalho, totalizando 97 caminhos; a especificação técnica, a visão de produto, o roadmap executivo e a página pública `#/evolucao` foram atualizados para refletir a fatia implementada.
- Instaladores/pacotes passam à versão 0.2.26: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes dos endpoints de captura — autorização, concorrência, retenção, visibilidade por papel, falha em desconexão do agente — e da leitura Linux do arquivo temporário com credenciais do usuário da sessão; compilação cruzada Linux e testes de upgrade da migração 000026 passaram.
- `npm run typecheck`, `npm test` (45/45) e `npm run build` do console administrativo passaram; typecheck/build do portal web passaram. A regeneração dos contratos Protobuf/sqlc foi confirmada estável byte a byte e o documento OpenAPI 3.1 foi parseado como YAML válido na versão `0.2.26` com 97 caminhos e os schemas de captura presentes.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.26.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.26` dos MSIs, metadados `Version: 0.2.26`/arquitetura dos DEBs, equivalência bit a bit dos pacotes de agente embutidos nos DEBs do servidor com os artefatos independentes, hashes dos manifestos embutidos contra os pacotes, presença do console web atualizado e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `5d80997423fff3d5995a8375b850543a993db778d0d96f2f90f9f89592ebb9dd`.

## [0.2.25] — 2026-12-18 — novidades da atualização e escala temporal dos gráficos

### Adicionado

- Link externo **Ver novidades da versão** no aviso de nova versão do servidor exibido na Visão geral e na área de atualização em Configurações. O link abre a página pública `#/evolucao` do portal comercial em nova guia, permitindo que o administrador confira o changelog antes de revisar/confirmar a atualização; a confirmação manual e todo o fluxo assinado de atualização permanecem inalterados.
- Escala temporal explícita nos gráficos de linha do Monitor de recursos, tanto nos gráficos detalhados quanto nas miniaturas dos cartões. A interface passa a exibir horário inicial e final das amostras plotadas, quantidade de amostras e duração real da janela — por exemplo, 60 amostras ao longo de 59 minutos — usando os timestamps reportados pelo agente em vez de presumir que a janela representa um período fixo.
- Posicionamento horizontal dos pontos dos gráficos proporcional aos timestamps das amostras. Lacunas e intervalos irregulares passam a ser representados visualmente com mais fidelidade; amostras antigas sem timestamp utilizável mantêm o espaçamento uniforme anterior e a escala é declarada indisponível em vez de simular precisão.

### Alterado

- O roteiro executivo, a visão de produto e a especificação técnica passaram a registrar explicitamente duas expansões futuras: o agente nativo Windows ARM64 — com hardware Microsoft Surface Pro 11 disponível para compilação/teste quando priorizado — e a guia **Configurações do Dispositivo** no fim da fila planejada, incluindo o futuro Monitor de Área de Transferência somente sob disponibilidade legítima da plataforma, política explícita, permissão granular, consentimento/indicação aplicáveis, retenção mínima e auditoria.
- O contrato OpenAPI foi atualizado para a versão 0.2.25 sem alteração de endpoints ou schemas; a página pública `#/evolucao` recebeu a entrada correspondente.
- Instaladores/pacotes passam à versão 0.2.25: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados. A alteração é exclusivamente de apresentação/documentação; telemetria, protocolo agente-servidor, permissões, retenção e APIs permanecem inalterados.

### Validação

- `go vet ./...` e `go test ./...` passaram.
- `npm run typecheck`, `npm test` (42/42) e `npm run build` do console administrativo passaram; o typecheck/build do portal web também passaram. O documento OpenAPI 3.1 foi parseado como YAML válido na versão `0.2.25` com 94 caminhos.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.25.tar.gz` foram gerados. A validação conferiu `ProductVersion=0.2.25` dos MSIs, SHA-256 sidecars, metadados `Version: 0.2.25`/arquitetura dos DEBs, presença do console web atualizado e dos manifestos de agentes nos DEBs do servidor, tamanhos/hashes dos seis artefatos do catálogo e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `0bc2b902d0e4bc5b493095ce26eb147a40ae477256aa3dbfb5a749e5cb6be1b1`.

## [0.2.24] — 2026-12-18 — host key SSH, retomada de implantações, RBAC de terminal/comandos e consentimento local

### Adicionado

- Verificação estrita de host key SSH na implantação remota de agentes Linux. Todo alvo Linux/SSH passa a exigir o fingerprint SHA-256 da chave pública do host no formato OpenSSH (`SHA256:...`); a interface administrativa calcula o fingerprint por `POST /remote-deployments/ssh-host-key-scan`, exibe aviso de que a descoberta não autenticada serve somente para conferência humana e persiste o fingerprint por alvo na migração `000024_remote_deployment_ssh_host_keys.sql`. O cliente SSH usa esse valor como pinning com comparação em tempo constante e recusa divergência ou ausência de fingerprint.
- Retomada manual de lotes de implantação remota reconciliados como interrompidos após reinício do servidor. O botão **Retomar lote** e o endpoint administrador `POST /remote-deployments/{id}/resume` reutilizam o mesmo histórico e o código de ativação original quando disponível, preservam sucessos/falhas conhecidos nos contadores iniciais e executam somente alvos no estado `interrupted`. Como credenciais de implantação continuam efêmeras e nunca persistidas, a retomada exige que o administrador informe novamente senha/chave aplicável.
- Matriz RBAC granular própria para terminal remoto interativo e execução remota de comandos, persistida pela migração `000025_remote_access_rbac.sql` e exposta pelos endpoints administradores `GET /remote-access-grants`, `GET/PUT /devices/{id}/remote-access-grants`, `DELETE /remote-access-grants/{id}`, `GET/PUT /remote-access-overrides`, `DELETE /remote-access-overrides/{id}` e pela consulta autenticada `GET /devices/{id}/remote-access`. Permissões `terminal` e `command` são independentes; concessões base por dispositivo valem somente para `operator`, exceções `deny`/`allow` por usuário podem ter escopo de grupo ou dispositivo e a precedência é individual > grupo mais restritivo > base.
- Área de permissões de terminal/comandos no console administrativo, reutilizando a página central de permissões de arquivos, com edição de concessões base, exceções individuais/grupais e visualização do acesso efetivo por dispositivo.
- Indicação e consentimento local para operações remotas de terminal/comandos. O servidor possui política global persistida com modos `disabled`, `notify` e `consent`, timeout configurável entre 15 e 120 segundos e endpoints/área de configuração correspondentes. O contrato Protobuf passa a transportar modo, timeout e solicitante; agentes Windows/Linux 0.2.24 exibem aviso ou diálogo de aprovação na sessão gráfica local e o terminal tenta manter uma indicação visível durante a sessão.

### Segurança e auditoria

- A descoberta de fingerprint SSH não é tratada como autenticação: ela ajuda o administrador a copiar o valor, que deve ser conferido fora de banda; a segurança efetiva vem do pinning persistido e verificado antes da autenticação.
- A retomada não persiste nem reconstitui credenciais. Somente metadados não secretos do lote/alvo e o código de ativação criptografado já existente são reutilizados; cada nova tentativa exige segredos digitados novamente e respeita o guarda concorrente de lotes em execução.
- Terminal e execução de comandos são operações de controle e permanecem bloqueadas para `viewer`, mesmo que exista exceção `allow`; administradores continuam irrestritos. Decisões de bloqueio/autorização e administração das concessões/exceções são auditadas, e excluir grupos contabiliza exceções de acesso remoto removidas junto com as de arquivos.
- O modo `consent` falha fechado em recusa, timeout, ausência de sessão gráfica local, mecanismo de diálogo indisponível ou agente sem suporte; agentes anteriores à 0.2.24 recebem recusa explícita de política (`local_consent_unsupported`) em vez de contornar a exigência. O conteúdo completo do comando não é exibido no prompt local por poder conter segredos. O modo `notify` é informativo e não bloqueia a operação.
- Permanecem pendências conscientes para evolução futura: gravação/transcrição de terminal, timeout de inatividade, encerramento local da sessão pelo usuário e isolamento adicional de privilégio.

### Alterado

- O contrato OpenAPI foi atualizado para a versão 0.2.24 com host key SSH, endpoints de retomada, schemas/endpoints de RBAC de acesso remoto e política de consentimento local. O contrato Protobuf `dmc/agent/v1` recebeu campos compatíveis para consentimento/indicação local.
- A especificação técnica, visão de produto, roadmap executivo, runbooks Windows/Linux/servidor, documentação de validação de laboratório e a página pública `#/evolucao` foram atualizados para refletir o estado implementado.
- Instaladores/pacotes passam à versão 0.2.24: servidor Windows x64, agente Windows x64, servidor Linux amd64/arm64 e agente Linux amd64/arm64, com manifestos Ed25519 e catálogo local do portal regenerados.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes de normalização/pinning obrigatório de host key, validação de alvos Linux sem fingerprint, retomada somente de alvos interrompidos, recusa de lote não interrompido e exigência de credenciais; CRUD/precedência/enforcement de RBAC remoto; e falha fechada/suporte de versão da política de consentimento local.
- Testes Go dos agentes compartilhados passaram, incluindo aprovação/timeout/recusa padrão do consentimento local e sanitização do texto do prompt para não revelar comando completo ou campos vazios/não limitados.
- `npm run typecheck` e `npm test` (40/40) do console administrativo passaram; a geração sqlc foi reexecutada com sucesso e o documento OpenAPI 3.1 foi parseado como YAML válido na versão `0.2.24` com os novos endpoints.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.24.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars dos MSIs, tamanhos/hashes dos seis manifestos contra os artefatos e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `70568ea4ad41f3f58544cbe9fe6d52d6a5fe42a05de7767419e590db183688d6`.

## [0.2.24] — 2026-12-17 — correção do script de instalação remota WinRM

### Corrigido

- A etapa de instalação da implantação remota WinRM falhava em tempo de parse do PowerShell com `MissingArgument` antes de qualquer execução do `msiexec`: os elementos `/i`, `/qn`, `/norestart` e `/l*v` eram inseridos sem aspas no array de argumentos e eram interpretados como operador de divisão sem operandos. O defeito era latente desde a introdução da implantação remota — a cópia anterior por stdin nunca terminava em redes reais, então a instalação nunca havia sido exercitada em campo — e foi exposto pela primeira validação da cópia por pull, que completou download e verificação de integridade com sucesso. Todos os elementos passaram a ser citados com `psSingleQuoted`, a geração foi extraída para a função pura `windowsInstallScript` e testes de regressão verificam a citação de todos os argumentos e o escape de aspas simples. Detalhes em `docs/decisions/problemas-e-solucoes.md`.

### Validação

- Reprodução local do erro de parse com `System.Management.Automation.Language.Parser` antes da correção e confirmação de parse válido depois dela, incluindo os demais scripts PowerShell gerados (download, preparação, limpeza e verificação); o caminho SMB/RPC usa linha de comando `cmd` e não é afetado.
- `go vet` e `go test` passaram, incluindo os novos testes de regressão da geração do script de instalação.
- `npm test` do console administrativo passou (42/42).
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.24.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars dos MSIs e verificação criptográfica Ed25519 das seis assinaturas. SHA-256 do pacote do portal: `456b01a6ff3f3b43780336e1df014e29c9ead78c849fed0f59429a555baa0a85`.

## [0.2.23] — 2026-12-17 — retentativa de instalações remotas sem sucesso

### Adicionado

- Retentativa de instalações remotas sem sucesso pelo botão **Tentar novamente** no acompanhamento do lote e pelo endpoint `POST /remote-deployments/{id}/retry`, restrito a administradores. Um novo lote é criado clonando somente os alvos com estado `failed`, `interrupted` ou `canceled` — dispositivos instalados com sucesso nunca são repetidos — reutilizando endereço do servidor, hosts, portas, usuários, métodos de autenticação, protocolo e parâmetros TLS do lote original. O diálogo explica a operação e pede somente os segredos necessários para o conjunto de alvos retentados (senha Windows, senha SSH ou chave privada Linux); resposta e auditoria vinculam o novo lote ao lote de origem.
- Persistência dos parâmetros de conexão WinRM `use_tls` e `insecure_skip_verify` por alvo na migração `000023_remote_deployment_target_conn.sql`, necessária para que a retentativa reproduza fielmente as condições de conexão do lote original; alvos criados antes desta versão assumem os valores padrão (sem TLS) correspondentes ao comportamento da época.

### Segurança e auditoria

- As credenciais de implantação continuam efêmeras por decisão de segurança: como nunca são gravadas no servidor, a retentativa exige que o administrador as informe novamente, assim como na criação original do lote. Nenhum segredo é clonado, persistido ou derivado de lotes anteriores.
- A retentativa é restrita a administradores, exige interação explícita na interface e registra auditoria `deployment.remote_retry_created` com o lote de origem, quantidade de alvos retentados e quantidade ignorada por já estar instalada.

### Validação

- `go vet` e `go test` passaram, incluindo novos testes do endpoint de retentativa cobrindo respostas 400/404/409, clonagem fiel de alvos sem sucesso com parâmetros TLS persistidos, exclusão de alvos bem-sucedidos, filtro opcional por `target_ids` e convergência real do lote clonado.
- `npm run typecheck` e `npm test` (40/40) do console administrativo passaram.
- A geração sqlc foi reexecutada com sucesso. O documento OpenAPI 3.1 foi parseado como YAML válido, na versão `0.2.23`, com o endpoint `remote-deployments/{id}/retry` documentado.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.23.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars dos MSIs, tamanhos/hashes dos seis manifestos contra os artefatos e verificação criptográfica Ed25519 das seis assinaturas — três de servidor com o esquema `dmc.server.update/v1` e três de agentes com `dmc.agent.update/v1`. SHA-256 do pacote do portal: `510b06c3c60b764a181ea1990b92ba011825eeb50a9de9294155b27c910061f8`.

## [0.2.22] — 2026-12-17 — implantação remota WinRM por pull, cancelamento de lotes e reinício do servidor

### Corrigido

- A instalação remota de agentes Windows pelo método WinRM deixou de transmitir o MSI pelo stdin do canal WinRM, mecanismo que paralisava lotes reais na etapa "Copiando pacote" por horas sem concluir nem falhar: o transporte NTLM da biblioteca limita a sessão a uma única conexão TCP e o polling de saída a bloqueia enquanto aguarda produção do comando, afogando os chunks de stdin. O destino passa a baixar o pacote diretamente do endpoint público `/api/v1/agent-updates/windows/x64/download` do servidor DMC, com até três tentativas, verificando tamanho e SHA-256 do manifesto assinado antes de instalar. O WinRM fica restrito a comandos curtos de orquestração. Detalhes no ADR `0002-copia-pull-instalacao-remota-winrm.md` e em `docs/decisions/problemas-e-solucoes.md`.
- Os endpoints de download de pacotes de agente — o público usado por agentes/implantação remota e o administrativo usado pelo console — foram excluídos do timeout genérico de 30 segundos do middleware HTTP e passaram a estender o prazo de escrita da resposta para 30 minutos, evitando truncamento de downloads em links lentos; a proteção vale também para a autoatualização de agentes.

### Adicionado

- Cancelamento de lotes de implantação remota em andamento pelo botão **Cancelar lote** no acompanhamento e pelo endpoint `POST /remote-deployments/{id}/cancel`, restrito a administradores. Alvos ainda não iniciados nunca executam; alvos em andamento são interrompidos pelo cancelamento do contexto na melhor oportunidade possível. Os alvos não terminados são marcados imediatamente como cancelados de forma otimista e o estado final real de cada um consolida quando a operação remota desenrola; se o instalador já estiver em execução no destino, a instalação pode concluir mesmo assim e o estado do dispositivo fica sinalizado como incerto. Estados novos `canceled` no lote e nos alvos, com auditoria `deployment.remote_cancel_requested`.
- Reinício do serviço do servidor DMC pela interface em **Configurações → Reiniciar o serviço do servidor** e pelo endpoint `POST /server/restart`, restrito a administradores e disponível quando o processo executa como serviço do Windows ou sob systemd no Linux. No Windows, um processo auxiliar destacado religa o serviço após a parada; no Linux, o encerramento limpo é religado pelo `Restart=always` do systemd. A interface confirma a operação, avisa que tarefas em andamento serão interrompidas e recarrega automaticamente quando o serviço retorna. Auditoria `server.restart_requested`. Execuções fora de serviço gerenciado (desenvolvimento/console) respondem com orientação de reinício manual.

### Segurança e auditoria

- O download remoto do MSI na implantação WinRM verifica SHA-256 e tamanho contra o manifesto assinado Ed25519 antes de qualquer execução; a validação de certificado TLS é desligada somente nesse download porque a integridade é garantida criptograficamente pelo hash e o artefato é público.
- O cancelamento de lotes e o reinício do servidor são restritos a administradores, exigem confirmação na interface e são auditados; credenciais efêmeras de implantação continuam apenas em memória e são descartadas com o fim do lote.

### Validação

- `go vet` e `go test` passaram, incluindo novos testes de convergência de cancelamento para `canceled`, respostas 202/404/409 do endpoint de cancelamento com marcação otimista imediata dos alvos e do endpoint de reinício cobrindo recusa sem serviço gerenciado, execução de preparo+desligamento e bloqueio do desligamento quando a preparação falha.
- `npm run typecheck`, `npm test` (40/40) e `npm run build` do console administrativo passaram; permanece somente o aviso já existente de bundle grande.
- A geração sqlc foi reexecutada com sucesso. O documento OpenAPI 3.1 foi parseado como YAML válido, na versão `0.2.22`, com 85 caminhos e os endpoints `remote-deployments/{id}/cancel` e `server/restart` confirmados.

## [0.2.21] — 2026-12-17 — RBAC granular de arquivos em três níveis

### Adicionado

- Exceções de acesso ao módulo de arquivos por usuário/técnico persistidas pela migração `000022_file_access_overrides.sql`, com escopo `device_group` ou `device` e acesso pretendido `deny`, `read` ou `write`.
- Endpoints `GET/PUT /file-access-overrides` e `DELETE /file-access-overrides/{id}` no servidor e no contrato OpenAPI, restritos a administradores. O `PUT` cria ou substitui a exceção do mesmo usuário/escopo preservando seu identificador.
- Página **Permissões de arquivos** no console administrativo para criar, atualizar, pesquisar e remover exceções por usuário em grupos de dispositivos ou computadores individuais, com explicação de precedência, escopo, acesso efetivo e confirmação de remoção.
- Indicação de acesso efetivo limitado pelo papel quando uma exceção de escrita pertence a usuário rebaixado para viewer; a intenção permanece registrada, mas a escrita efetiva vira leitura.

### Segurança e auditoria

- A autorização de arquivos passou a aplicar a precedência individual > grupo > política base por papel. Quando vários grupos com exceções contêm o mesmo dispositivo, a exceção mais restritiva prevalece na ordem `deny` > `read` > `write`; qualquer exceção aplicável decide sozinha em relação aos níveis inferiores, inclusive para negar acesso.
- Somente usuários `operator`/`viewer` podem receber exceções, porque administradores sempre têm acesso completo. Viewer não pode receber nova exceção de escrita e tem escrita preexistente limitada a leitura efetiva se seu papel for alterado depois.
- As concessões `file_access_grants` continuam existindo como política base por papel/dispositivo/caminho e passaram a ser usadas somente quando não há exceção individual ou de grupo aplicável. Políticas de diretórios permanecem restrições independentes aplicadas depois do RBAC, inclusive para administradores.
- Trabalhos persistentes de transferência, cópia recursiva e exclusão recursiva continuam revalidando o criador no despacho; alterações ou remoções de exceções passam a afetar itens ainda pendentes.
- Auditoria registra criação, atualização e remoção de exceções com usuário, escopo e acesso; bloqueios de operações incluem a fonte RBAC da decisão. Excluir grupo ou dispositivo remove exceções vinculadas por integridade referencial e a exclusão de grupo registra quantas exceções foram removidas.

### Alterado

- A página **Grupos** deixou de apresentar grupos como estrutura sem efeito de autorização e passou a explicar sua função como escopo de exceções de arquivos; a exclusão informa que essas exceções também serão removidas.
- O painel de usuários e o editor de concessões base no explorador de arquivos passaram a distinguir concessões base por papel das exceções por usuário configuradas centralmente.
- O contrato OpenAPI foi atualizado para a versão 0.2.21 com os novos endpoints/schemas e com descrições alinhadas ao enforcement atual.

### Validação

- `go vet ./...` e `go test ./... -count=1` passaram, incluindo testes de CRUD/permissões de exceções, precedência individual sobre grupo e grupo sobre política base, escolha da exceção mais restritiva entre grupos, restauração de herança após remoção, cascata na exclusão de grupo e limitação efetiva de escrita após rebaixamento para viewer com agente real em websocket.
- `npm run typecheck`, `npm run test:admin`, `npm run build:admin` e `npm run build:portal` passaram. O console executou 40/40 testes, incluindo renderização da administração central de exceções, limite efetivo de viewer e traduções inglesas; permanece somente o aviso já existente de bundle grande no console administrativo.
- A geração sqlc foi reexecutada com sucesso. O documento OpenAPI 3.1 foi parseado como YAML válido, na versão `0.2.21`, com 83 caminhos, nenhuma referência local ausente e endpoints/schemas `file-access-overrides` confirmados.
- Instaladores Windows, DEBs Linux amd64/arm64 de servidor/agente, manifestos Ed25519, catálogo local do portal e pacote `portal-artifacts-0.2.21.tar.gz` foram gerados. A validação conferiu SHA-256 sidecars, três assinaturas externas de servidor, assinaturas de agentes embutidas nos pacotes de servidor Windows/Linux, estrutura DEB/LF/permissões, console administrativo incorporado, equivalência dos pacotes de agentes embutidos, tamanhos/hashes e `update_signature` dos seis artefatos do catálogo. SHA-256 do pacote do portal: `d78d63c17627d7f0d94ba353e361b378cad86670727b514eee4ef47be21807b2`.

## [0.2.20] — 2026-12-16 — grupos de dispositivos como fundação do RBAC

### Adicionado

- Grupos manuais de dispositivos com identificadores estáveis `grp_...`, nome único sem distinção de maiúsculas/minúsculas, descrição opcional, criador e timestamps, persistidos pela migração `000021_device_groups.sql`.
- Associações many-to-many entre grupos e dispositivos, com criador/data por associação, integridade referencial e remoção em cascata somente das associações quando um grupo é excluído. O modelo estabelece o escopo estável para futuras concessões RBAC por grupo/técnico; exceções individuais continuarão referenciando o identificador estável do dispositivo.
- Endpoints `GET/POST /device-groups`, `GET/PATCH/DELETE /device-groups/{id}` e `PUT /device-groups/{id}/members` no servidor e no contrato OpenAPI. Consultas ficam disponíveis a usuários autenticados; criação, edição, exclusão e alteração de membros são restritas a administradores.
- Página **Grupos** no console administrativo com criação/edição/exclusão confirmada, gerenciamento visual de membros por busca/seleção e modo somente leitura para operadores/visualizadores.
- Exibição dos grupos de cada dispositivo na lista e no detalhe, busca por nome de grupo e filtro da lista por grupo específico ou por dispositivos sem grupo.

### Segurança e auditoria

- Nomes são normalizados por trim, limitados a 80 caracteres Unicode e rejeitam caracteres de controle/formato; descrições são limitadas a 240 caracteres. A substituição de membros valida a existência de todos os dispositivos, remove duplicados, aceita no máximo mil identificadores por escrita e aplica inclusões/remoções em transação.
- Auditoria registra `device_group.created`, `device_group.updated`, `device_group.membership_updated` e `device_group.deleted`; alterações de membros incluem quantidades e identificadores adicionados/removidos.
- Nesta versão os grupos são exclusivamente organizacionais e ainda não concedem nem negam acesso. A futura matriz RBAC deverá aplicar exceções por grupo/técnico com precedência individual > grupo > papel; administradores continuarão com acesso completo.
- A exclusão de um grupo exige confirmação e nunca remove os dispositivos associados.

### Validação

- `go vet ./...` e `go test ./... -count=1` passaram, incluindo testes de CRUD, validação, permissão por papel, substituição transacional de membros, exposição de grupos na lista/detalhe de dispositivos, cascata de exclusão e auditoria.
- `npm run test:admin` passou com 37/37 testes, incluindo renderização administrativa/somente leitura da página de grupos, filtro many-to-many/sem grupo e traduções inglesas; `npm run typecheck`, `npm run build:admin` e `npm run build:portal` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- A geração sqlc foi reexecutada com sucesso. O documento OpenAPI 3.1 foi parseado como YAML válido, na versão `0.2.20`, com 81 caminhos, 607 referências locais resolvidas e os endpoints/schemas `device-groups` confirmados.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.20 foram gerados. `dmc-server.exe -version` e `dmc-agent.exe --version` respondem `0.2.20`; os dois MSIs reportam `ProductVersion=0.2.20` e todos os arquivos `.sha256` conferiram.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.20`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. O console embutido nos DEBs do servidor contém a página de grupos e os três pacotes de agente embutidos conferem por SHA-256.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por versão, nome, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `4657d00c8ff6caff08740867ee2e23a1896962d9aafa7330de9c47572d81ba0a`, agente Windows `b21bd35375ea75aa4b026ef2f972a084a7a9a896be6fde5c92e8daf29a04d3f1`, servidor Linux amd64 `0553ae9b6672eb2873eba71aadde42b96bfc9a9a936fc465aedf42a090e21acc`, servidor Linux arm64 `ed4d30b4e7282a5f8243a2472e52365725bebdcac047223f5fb67115cfe91f47`, agente Linux amd64 `ccbc283a8cef4d2ba8304757f2db0febe17c4623acbec0deeca95037be79473b`, agente Linux arm64 `ba45d3c078965a29d9ebb60d0a8dfb531cb13bd70065f459c84ea7028945134a`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.20 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.20.tar.gz` foi gerado com SHA-256 `5789aaeb1b36f7c42b0ee7a036db158a45fde8aa52b75168e0eaca75cb68217f` para publicação operacional. O bundle público do portal contém a entrada 0.2.20 da página `#/evolucao`.

## [0.2.19] — 2026-12-16 — bloqueio/desbloqueio remoto básico de sessões

### Adicionado

- Bloqueio remoto básico sob demanda de sessões gráficas em dispositivos Windows e Linux com agente 0.2.19 ou superior, sempre iniciado explicitamente por um administrador no console e transmitido pelo canal WebSocket/Protobuf autenticado.
- Novo contrato Protobuf `DeviceLockRequest`/`DeviceLockResult` e endpoints `POST /devices/{id}/lock-operations` e `GET /devices/{id}/lock-operations/{operationId}` no servidor e no contrato OpenAPI.
- Implementação Windows que enumera sessões interativas com usuário pelas APIs WTS, duplica o token da sessão e executa um helper oculto do próprio agente dentro da sessão para chamar `LockWorkStation`. Aplicativos e trabalho não salvo não são encerrados; o usuário pode desbloquear localmente com suas credenciais. O servidor rejeita desbloqueio Windows antes do envio porque não existe mecanismo legítimo equivalente sem credenciais.
- Implementação Linux por `loginctl`: o agente verifica disponibilidade do systemd-logind, inspeciona sessões que declaram `CanLock` e executa `lock-sessions` ou `unlock-sessions`. A efetividade depende do ambiente de área de trabalho e do gerenciador de tela de bloqueio; sistemas sem logind ou sem sessão compatível respondem explicitamente como não suportados.
- Cartão **Bloqueio remoto** no dashboard do dispositivo, visível somente a administradores, com confirmação sensível, aviso de que o recurso não é anti-roubo nem contorno de credenciais, bloqueio/desbloqueio conforme plataforma, acompanhamento assíncrono, mecanismo utilizado e quantidades de sessões alvo/afetadas.

### Segurança e privacidade

- Os endpoints são restritos a administradores nesta etapa porque ainda não existe concessão granular separada por ação/dispositivo. A futura matriz RBAC deverá atribuir permissão própria a essa operação.
- O servidor exige dispositivo aprovado/online, plataforma Windows/Linux e agente mínimo 0.2.19; permite somente uma operação ativa por dispositivo e até oito globais; aplica timeout de 15 segundos; falha operações ativas quando o agente desconecta; sanitiza textos/contadores recebidos e mantém resultados somente em memória por até dez minutos.
- Auditoria `device.lock_operation_requested` e `device.lock_operation_finished` registra ação, estado, mecanismo, quantidades de sessões, erro e duração. Nenhuma credencial, conteúdo de tela ou segredo é transportado.
- O recurso executa uma ação pontual e reversível do sistema operacional. Ele não é solução anti-roubo, não mantém bloqueio contínuo, não impede desbloqueio/reinício local e não deve ser usado para contornar credenciais ou segurança local.

### Validação

- `go vet ./...` e `go test ./... -count=1` passaram, incluindo testes ponta a ponta de pipeline, validação, rejeição de desbloqueio Windows antes do envio, agente antigo, restrição de papéis, concorrência por dispositivo, falha por desconexão e testes unitários Windows/Linux dos controladores.
- `npm run test:admin` passou com 33/33 testes, incluindo renderização do cartão de bloqueio, indisponibilidade de desbloqueio no Windows, disponibilidade em Linux e traduções inglesas; `npm run typecheck`, `npm run build:admin` e `npm run build:portal` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- Os bindings Protobuf foram regenerados e permaneceram byte a byte idênticos ao arquivo versionado. O documento OpenAPI 3.1 foi parseado como YAML válido, com 573 referências locais resolvidas e os endpoints/schemas `lock-operations` confirmados.
- A enumeração real de sessões Windows foi validada em máquina Windows de desenvolvimento; a operação de bloqueio em si é coberta por testes unitários/integração e deve ser exercida manualmente primeiro em laboratório ou com usuário avisado, pois altera imediatamente a tela interativa.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.19 foram gerados. `dmc-server.exe -version` e `dmc-agent.exe --version` respondem `0.2.19`; os dois MSIs reportam `ProductVersion=0.2.19` e todos os arquivos `.sha256` conferiram.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.19`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. O console embutido nos DEBs do servidor contém o cartão de bloqueio remoto e os três pacotes de agente embutidos conferem por SHA-256.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por versão, nome, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `06590c5983d62754b0c0f750f808ad9a03de1eeebbacf9123781cc9162e8118f`, agente Windows `2fc2a09e461ef4e0be9e41f7c632f4b3fb42e4fdad46abda65d0b838a982fba0`, servidor Linux amd64 `9fadc884bffaee4471b7db122e7b04238c2caa5885aaeccb64f266ae105f49da`, servidor Linux arm64 `df45fccda8a1b0bddb8f8462ae86f2ea4d65a87d67a49dabb701c3255fa03c8d`, agente Linux amd64 `cc0efeeaec7423db0d405d64e84f8c652e0b140b3e33708b94680fc2d41f7bdd`, agente Linux arm64 `160cd2d469d2c7ee812a6cb8a3e898c855c1469eec7d2513951ee7794c8da75f`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.19 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.19.tar.gz` foi gerado com SHA-256 `5a4ee2ccf9e1cf3a82cb10aa7a3e756ab6d9f5adc79e2dad59c96e909c12a64d` para publicação operacional. O bundle público do portal contém a entrada 0.2.19 da página `#/evolucao`.

### Limitações conhecidas

- Não há bloqueio contínuo, reaplicação periódica, quarentena, contenção anti-roubo, integração MDM ou bloqueio de entrada/local nesta etapa.
- Windows não oferece desbloqueio remoto legítimo sem credenciais; o desbloqueio precisa ser feito localmente pelo usuário.
- Em Linux, lock/unlock são sinais do systemd-logind para sessões que declaram suporte; ambientes gráficos podem ignorar, exigir interação adicional ou não expor integração equivalente. Sessões remotas/headless e ambientes sem logind não são cobertos uniformemente.
- macOS, Android e iOS não possuem implementação equivalente nesta versão.
- Permissão granular própria por usuário, grupo de dispositivos ou dispositivo individual continua pendente com a matriz RBAC planejada.

## [0.2.18] — 2026-12-16 — consulta remota de logs do Windows/Linux

### Adicionado

- Consulta remota sob demanda de logs do sistema em dispositivos Windows e Linux com agente 0.2.18 ou superior. O recurso não coleta logs continuamente: cada execução é solicitada explicitamente por um administrador, transmitida pelo canal WebSocket/Protobuf já autenticado e encerrada por timeout, conclusão ou desconexão.
- Novo contrato Protobuf `LogQueryRequest`, `LogQueryResult` e `LogEntry`, além dos endpoints `POST /devices/{id}/log-queries`, `GET /devices/{id}/log-queries` e `GET /devices/{id}/log-queries/{queryId}` no contrato OpenAPI e no servidor.
- Coleta Windows pelo Event Viewer usando PowerShell/`Get-WinEvent`. Quando nenhum canal é informado, `Application` e `System` são consultados; filtros nativos de período e nível são aplicados antes da correspondência de fonte/texto no agente. Eventos retornam canal, provedor, identificador, severidade, timestamp, computador, categoria, registro, processo e mensagem.
- Coleta Linux por `journalctl --output=json`, com mapeamento das prioridades syslog para severidades comuns e uso de `SYSLOG_IDENTIFIER`, unit/comando, hostname, cursor e PID como metadados. Sistemas sem `journalctl` respondem explicitamente como não suportados; fontes não journald são declaradas como aviso em vez de simuladas.
- Mediação do servidor com validação de dispositivo aprovado/online, plataforma Windows/Linux e versão mínima 0.2.18; janela padrão de 24 horas e máxima de 7 dias; até oito canais; severidades `critical`, `error`, `warning`, `information` e `verbose`; filtros de fonte/texto limitados a 200/300 caracteres; no máximo duas consultas ativas por dispositivo e doze globais.
- Cartão **Logs do sistema** no dashboard expansível do dispositivo, visível somente a administradores, com seleção de período, canais, severidades, fonte, texto e máximo de entradas; acompanhamento assíncrono; avisos/indisponibilidade; contagem de eventos varridos; indicação de truncamento; tabela filtrada e detalhes expansíveis da mensagem/metadados.

### Privacidade e segurança

- Resultados de consulta ficam somente em memória do servidor por até dez minutos e não são persistidos no SQLite, incluídos em backup ou enviados ao portal comercial. Reiniciar o servidor descarta o histórico curto.
- Cada consulta retorna no máximo 200 entradas, mensagens são truncadas em 2048 caracteres e caracteres de controle/formato são removidos ou saneados. O servidor revalida e sanitiza novamente o resultado recebido antes de expô-lo à API.
- O orçamento operacional de varredura enviado pelo servidor é 2000 eventos por consulta; o agente mantém limite defensivo próprio de até 5000 eventos e timeout de 20 segundos, enquanto o servidor encerra consultas sem resposta após 25 segundos. A desconexão do agente falha consultas ativas.
- Como logs podem conter dados pessoais, caminhos, identificadores ou segredos acidentais, o acesso inicial é restrito a administradores. A permissão granular separada continua dependendo da matriz RBAC planejada; operadores e visualizadores não recebem o cartão nem os endpoints.
- Auditoria `device.log_query_requested` e `device.log_query_finished` registra período, canais, severidades, limites, estado, quantidades, truncamento, erro e duração. Para reduzir vazamento acidental, a auditoria grava apenas os comprimentos dos filtros livres de fonte/texto, não o texto informado; a resposta da API também omite esses textos ao representar execuções recentes.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes ponta a ponta de validação, autorização, concorrência, timeout/desconexão, sanitização, auditoria sem filtros livres, parsing Windows/Linux e limites de coleta.
- `npm run test:admin` passou com 29/29 testes, incluindo cobertura das traduções inglesas da consulta remota de logs; `npm run build:admin`, `npm run build:portal` e `npm run typecheck` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- O documento OpenAPI 3.1 foi parseado como YAML válido, todas as referências locais foram resolvidas e os endpoints/schemas `log-queries` foram confirmados.
- A coleta Windows foi validada em Windows real com retorno de eventos do Event Viewer; a coleta Linux foi validada com binário compilado para Linux executado em ambiente Linux/WSL, incluindo parsing JSON do journald.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.18 foram gerados. `dmc-server.exe -version` e `dmc-agent.exe --version` respondem `0.2.18`; os dois MSIs reportam `ProductVersion=0.2.18`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.18`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. Todos os arquivos `.sha256` conferiram. O asset do console embutido nos DEBs do servidor é idêntico ao build administrativo que contém o cartão de logs.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por versão, nome, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `55c71d77a805d7ac666fd31500ba9036bddb5d408539e0e4fc7ac4f55bac5f32`, agente Windows `427c51880d00467c674b27b829549eb938d8e1aff0cb980c3fc6b3eb2bf6a065`, servidor Linux amd64 `88781622f2c94673642b4cc942402c86c7ef9558bd25d7e87ec6b0d5981f840c`, servidor Linux arm64 `a3489e11e8719a2362143bc51628de6b4827513985f34c9da1e68a3a38fa4e48`, agente Linux amd64 `9eff33a74e1c9a624e8f72df5b4b5e7155c08c309df29f49affb042101ef9eb8`, agente Linux arm64 `c0a18e62c2bd41c4b2a7fd9fbdfb8108edbfd0c538f632b8fc20ec122188cc3b`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.18 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.18.tar.gz` foi gerado com SHA-256 `de2013c44bb57d0affa17867a28ccb553b1aed78e25fce4cc0e807440b7b14b5` para publicação operacional. O bundle público do portal contém a entrada 0.2.18 da página `#/evolucao`.

### Limitações conhecidas

- Não há coleta contínua, streaming, retenção histórica, centralização de logs, alertas baseados em eventos ou correlação entre dispositivos nesta etapa.
- Linux cobre somente o journald/systemd journal; arquivos texto em `/var/log`, formatos fora do journald e fontes específicas de aplicações não são lidos. Windows depende de PowerShell/`Get-WinEvent` e dos canais/permissões acessíveis ao serviço.
- A correspondência de fonte/texto é por substring simples sem linguagem avançada de consulta; severidades são normalizadas para categorias comuns e podem perder nuances específicas de cada plataforma.
- Não há cancelamento dedicado de uma consulta já enviada; o encerramento ocorre por conclusão, timeout ou desconexão do agente.
- macOS, Android e iOS não possuem implementação equivalente nesta versão.

## [0.2.17] — 2026-12-16 — deduplicação visual dos cartões expansíveis

### Corrigido

- Ao expandir um cartão do dashboard do dispositivo, o resumo próprio do estado recolhido passa a ser recolhido visualmente em vez de permanecer acima do detalhamento. Isso elimina a repetição persistente de CPU/memória/GPU no cartão de desempenho e de contagens, valores e estados equivalentes nos demais cartões.
- O resumo oculto também sai da árvore de acessibilidade enquanto o cartão estiver aberto e o botão de expansão deixa de referenciá-lo como descrição; ao recolher, o resumo volta a ser visível e anunciado normalmente.
- Não houve alteração de coleta, telemetria, protocolo, API, permissões ou persistência; a correção é exclusivamente de apresentação no console administrativo.

### Validação

- `go vet ./...` e `go test ./...` passaram.
- `npm run test:admin` passou com 28/28 testes, incluindo regressão de renderização do cartão recolhido/expandido por SSR: resumo acessível quando recolhido, detalhe presente quando expandido, resumo oculto visual/semanticamente e ausência de `aria-describedby` para o resumo oculto.
- `npm run build:admin`, `npm run build:portal` e `npm run typecheck` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- Validação visual interativa em navegador com o componente real confirmou que, após a expansão, o cabeçalho exibe apenas título/controle e o detalhamento; a árvore de acessibilidade remove o resumo no estado aberto e o restaura com `aria-describedby` ao recolher.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.17 foram gerados. `dmc-server.exe -version` responde `0.2.17`; os dois MSIs reportam `ProductVersion=0.2.17`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.17`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. Todos os arquivos `.sha256` conferiram. O asset do console embutido nos DEBs do servidor é idêntico ao build administrativo que contém a correção.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por versão, nome, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `05df86b949c874610eb89062f5680f43dbbc3aab55085bacd4339beb1a8c7860`, agente Windows `154bbf46838bf4eb13161c04e731cb15a945023dce096d1a1b68fad4ab0865a7`, servidor Linux amd64 `ce5def1c5823a0ed1cd9dab42597cb601aa2ba5bfe0b69d3f8e00735bedc8a2d`, servidor Linux arm64 `97477b3c17f5c6b19ac661c5965bc3c7a75e2f5befd61d84152ff0f590eabe43`, agente Linux amd64 `683e10f1d8712506ec38198b86572f669227c0dc4d429e7c6dfb3aa530e321dc`, agente Linux arm64 `f1e9820756fa5a6dd05e83b9aa24b2e132a08eee4c97d18923fde1ef3072227c`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.17 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.17.tar.gz` foi gerado com SHA-256 `d703972d091144dfdf18bd0ea72dbac946eb048948dd040ff39fa5cd47ee426c` para publicação operacional.

## [0.2.16] — 2026-12-16 — gerenciamento inicial de programas de inicialização

### Adicionado

- Inventário de programas de inicialização nos agentes Windows e Linux 0.2.16 ou superior. Cada item recebe identificador opaco estável e carrega nome, comando, escopo `system`/`user`, mecanismo, localização, usuário quando aplicável, estado habilitado e indicação de alteração reversível suportada.
- Cobertura inicial Windows de valores `Run`/`RunOnce` em HKLM e hives de usuários carregados em HKU, incluindo variantes WOW6432Node. Desabilitar move o valor para a subchave controlada `AnducoreDMC-Disabled` sem apagar comando nem tipo do Registro; reabilitar reverte a movimentação e recusa colisões diferentes em vez de sobrescrever dados.
- Cobertura inicial Linux de arquivos `.desktop` regulares em `/etc/xdg/autostart` e `~/.config/autostart` de usuários locais. A alteração usa `Hidden` e, quando já presente, `X-GNOME-Autostart-enabled`, com escrita atômica preservando proprietário/permissões; symlinks permanecem somente leitura e arquivos não regulares são ignorados por segurança.
- Mensagens protobuf de inventário/operação de programas de inicialização e endpoints `POST /devices/{id}/startup-program-operations` e `GET /devices/{id}/startup-program-operations/{operationId}`, ambos restritos a administradores.
- Mediação do servidor com validação de dispositivo aprovado/online, plataforma Windows/Linux, versão mínima 0.2.16, inventário persistido, capacidade reversível do item e limite de quatro operações simultâneas por dispositivo. Resultados operacionais ficam em memória por até dez minutos e operações ativas falham se o agente desconectar.
- Cartão **Inicialização** no dashboard expansível do dispositivo, com contagem de itens habilitados, filtro, escopo, mecanismo, origem, usuário, estado, cobertura ausente e ações de habilitar/desabilitar com confirmação e acompanhamento assíncrono.
- Auditoria `device.startup_program_operation_requested` e `device.startup_program_operation_finished`, contendo identificadores, nome, escopo, mecanismo, usuário alvo, estado, erro e duração, sem registrar a linha de comando.

### Alterado

- O detalhe do dispositivo passa a omitir linhas de comando de programas de inicialização para `operator`/`viewer`, porque argumentos podem conter dados sensíveis; administradores continuam vendo o comando necessário à administração.
- Após uma operação bem-sucedida, o inventário persistido é corrigido com o estado retornado pelo agente, evitando espera pelo próximo ciclo periódico de inventário.
- O contrato OpenAPI, a especificação técnica, os runbooks Windows/Linux/servidor, o roadmap executivo, a visão de produto e a página pública `#/evolucao` passam a refletir a cobertura e as limitações da implementação inicial.

### Privacidade e segurança

- A coleta é limitada a metadados de inicialização e comandos configurados; nenhum conteúdo de documento, arquivo de usuário ou credencial é lido intencionalmente. Como comandos podem conter argumentos sensíveis, eles são redigidos pelo servidor para operadores/visualizadores e não entram em auditoria.
- Somente administradores podem alterar entradas e somente itens declarados pelo agente como reversíveis. Não há inclusão de novos programas, exclusão permanente, alteração de serviços, tarefas agendadas ou mecanismos não reversíveis nesta etapa.
- Em Windows, valores existentes diferentes com o mesmo nome no destino não são sobrescritos; a operação falha para intervenção manual. Em Linux, symlinks não são alterados e arquivos são substituídos por rename atômico no mesmo diretório.
- Nenhum dado novo é enviado ao portal comercial; o inventário permanece no servidor self-hosted do cliente.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo pipeline ponta a ponta servidor–agente com correção do inventário, validação de entrada, redação de comandos para viewer, testes nativos Windows de preservação de outras entradas desabilitadas e recusa de colisão, além de testes Linux de preservação de arquivo `.desktop` e symlink somente leitura.
- `npm run test:admin` passou com 26/26 testes; `npm run build:admin`, `npm run build:portal` e `npm run typecheck` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- O documento OpenAPI 3.1 foi parseado como YAML válido, todas as referências locais foram resolvidas e os novos endpoints/schemas da versão foram confirmados.
- A compilação cruzada Linux amd64/arm64 de agente/servidor passou; o teste compilado do pacote de inventário Linux também foi executado em ambiente Linux/WSL com sucesso.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.16 foram gerados. `dmc-server.exe -version` responde `0.2.16`; os dois MSIs reportam `ProductVersion=0.2.16`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.16`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. Todos os arquivos `.sha256` conferiram.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por versão, nome, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `cb978dde9c7427da43bb6258d53aaa30bae251473c45da9f64cebe42bed078b4`, agente Windows `375ea04fe15ef0ca4b24b1513ddf01227736ebcc4b3ba8e3a4188837f618451c`, servidor Linux amd64 `f719d3c5b4a4e90260e22bb173688dfad075854c55a7180814beba4fd5a275ba`, servidor Linux arm64 `f1037f691f33090daab1d86316fb332b5ad159b34b4a63ab872c478cc3fa3220`, agente Linux amd64 `702cc27a2c372335df4f41a41595d83cdeec47cd660c5abe648c69bbb8ad6878`, agente Linux arm64 `48a8e98ff154d68230aefac05cdd846b85325c4872e4066dd90c4b62ea059a73`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.16 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.16.tar.gz` foi gerado com SHA-256 `f6aace9b1cf796ae3a4ab777c35b578d7aa2a1a77865c357c2a5891ece2be97a` para publicação operacional.
- A publicação operacional na VPS Oracle foi concluída em 2026-12-16: portal `0.2.16` saudável em produção, catálogo ativado atomicamente, seleção/downloads machine-to-machine validados para Windows x64, Linux amd64 e Linux arm64, conta/instalação/credencial de teste removidas, backups pré/pós-deploy concluídos e monitoramento final com 15/15 verificações `ok`. Os 88 artefatos antigos não referenciados pelo manifesto ativo foram removidos do diretório operacional somente após confirmação de tamanho/SHA-256 no backup do catálogo, liberando 1.257.310.738 bytes e revertendo o alerta de tendência de disco.

### Limitações conhecidas

- A cobertura inicial não inclui pastas Startup, tarefas agendadas, hives offline de usuários Windows, units systemd, scripts de sessão, serviços nem todos os mecanismos específicos de ambientes gráficos. Fontes conhecidas não cobertas são declaradas no inventário/interface em vez de simuladas.
- Não é possível incluir novos programas nem remover entradas permanentemente nesta versão; apenas habilitar/desabilitar reversivelmente itens cobertos e marcados como alteráveis.
- Resultados de operações são operacionais e ficam somente em memória por até dez minutos; reinício do servidor descarta o histórico curto, embora a alteração aplicada no sistema operacional permaneça.
- macOS, Android e iOS não possuem implementação equivalente nesta versão.

## [0.2.15] — 2026-12-15 — dashboard expansível do dispositivo

### Adicionado

- O Monitor de recursos passou a abrir como uma visão geral operacional em cartões de categoria: desempenho, armazenamento, rede, sistema, hardware/periféricos, usuários/sessões e serviços. O objetivo é reduzir a poluição visual inicial sem remover o detalhamento técnico já existente.
- Resumos compactos por categoria com CPU, memória e GPU atuais, mini-gráfico de desempenho, volume mais crítico, uso/capacidade agregada de armazenamento, taxas de recepção/transmissão, tempo ligado, inventário de hardware, sessões ativas/desconectadas e serviços em execução/falha.
- Estados visuais de saúde nos cartões, com atenção/criticidade para consumo alto, volume quase cheio, serviços com falha e métricas desatualizadas há mais de três minutos. Coletas parciais de hardware/sessões são indicadas como estado informativo, não como falha operacional.
- Expansão inline dos cartões em largura completa com animação suave, `aria-expanded`, `aria-controls`, operação por teclado, fechamento por `Esc` e conteúdo preservado após a primeira abertura para não reiniciar gráficos, filtros ou estado durante a atualização periódica do dispositivo.
- Gráfico de tráfego de rede com séries separadas de recepção/transmissão formatadas em taxa de bytes por segundo, generalizando os gráficos SVG leves já existentes sem adicionar dependência externa.
- Testes do modelo de resumo do dashboard cobrindo severidade, métricas desatualizadas, consolidação de volumes por inventário/métricas, contagem de sessões/serviços/hardware e presença das novas traduções inglesas.

### Alterado

- Todo o conteúdo detalhado anterior foi reorganizado nas expansões correspondentes: gráficos/processos/temperaturas em desempenho, volumes/dispositivos físicos em armazenamento, interfaces e teste de velocidade em rede, identidade do sistema no cartão de sistema, inventário ampliado/telas em hardware, tabela de sessões e tabela filtrável de serviços.
- O painel de teste de velocidade dispositivo–servidor passou a ser incorporado ao cartão expandido de rede sem cartão visualmente aninhado; o painel de inventário ampliado de hardware recebeu o mesmo modo embutido.
- A especificação técnica de dashboards, o roadmap executivo, os marcos alcançados e a página pública `#/evolucao` passam a refletir a organização em visão geral/cartões expansíveis.

### Privacidade e segurança

- A alteração é exclusivamente de apresentação no console administrativo. Nenhum dado novo é coletado do dispositivo, transmitido ao servidor/portal ou persistido.
- O teste de velocidade permanece restrito a administradores e às mesmas confirmações, limites, cancelamento e auditoria já existentes; apenas sua posição visual mudou.
- Não houve alteração de protocolo, permissões, endpoints, autenticação ou retenção de dados.

### Validação

- `go vet ./...` e `go test ./...` passaram. `npm run test:admin` passou com 26/26 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck. Permanece somente o aviso já existente de bundle grande no console administrativo.
- A interação de expansão/recolhimento foi validada visualmente em navegador nos temas escuro e claro, incluindo operação por teclado e conteúdo embutido de teste de velocidade/inventário de hardware.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.15 foram gerados. `dmc-server.exe -version` responde `0.2.15`; os dois MSIs reportam `ProductVersion=0.2.15`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.15`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. Todos os arquivos `.sha256` conferiram.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `33af2fb77dcdb39043f9a7aaa2a44129a857c3c574a0a5de880c566806e1afdc`, agente Windows `d6efffc97a6074912c1d0c086e37bace67c0067873327e8a5bf139edcffc45f3`, servidor Linux amd64 `70d73467343989f666d0d3f4144e4a387ac0cbcd3e513942bf8e6e40bef4edb5`, servidor Linux arm64 `55c27016d59f14c6c37492683399760dd4870e538ca6ff3a32e00b19081bd456`, agente Linux amd64 `faf0f9fbed1428e38b0fcc7c53e7c16c2b1b9b18aca6bbaa9da3937bc0885239`, agente Linux arm64 `67a14cbbedaea24b6356d91c4fe3f0a3cbe2c5ba48a7689d4fb427777c5f2639`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.15 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.15.tar.gz` foi gerado com SHA-256 `303dfa171f869d73102e168abc2b89987aca15ad1a628ae74aca22710b5b11c2` para publicação operacional.

### Limitações conhecidas

- O dashboard reorganiza dados já coletados; não introduz novas métricas, histórico persistente adicional, alertas ou dashboards customizáveis.
- Agentes mais antigos podem apresentar cartões com estados vazios para recursos introduzidos em versões posteriores, como processos, serviços, sessões, GPU ou inventário ampliado.
- O teste de velocidade dispositivo–servidor continua exigindo agente 0.2.13 ou superior e permanece indisponível para macOS, Android e iOS.

## [0.2.14] — 2026-12-15 — inventário ampliado de hardware interno e externo

### Adicionado

- Inventário detalhado de componentes de hardware nos agentes Windows e Linux 0.2.14 ou superior. O contrato Protobuf ganhou `HardwareInventory` e `HardwareComponent` em `InventoryReport`, com categoria, nome, fabricante, modelo, número de série, localização, estado, tipo de conexão e propriedades técnicas flexíveis por plataforma/fabricante.
- Coleta Windows por WMI/CIM e `Win32_PnPEntity`, cobrindo sistema, chassi, BIOS/UEFI, placa-mãe, processadores, módulos de memória, GPU/NPU, armazenamento, adaptadores de rede físicos, monitores, dispositivos USB/entrada/áudio, impressoras, câmeras, Bluetooth, biometria, smart cards, modems, unidades ópticas, bateria, sensores, TPM, firmware e demais dispositivos de sistema classificáveis.
- Coleta Linux por sysfs/DMI, `/proc/cpuinfo`, `dmidecode` quando disponível, PCI/sysfs com enriquecimento por `lspci`, USB/sysfs com enriquecimento por `lsusb`, conectores DRM, dispositivos de entrada, ALSA, `power_supply` e TPM. Em plataformas restritas ou sem ferramentas opcionais, o agente reporta coleta parcial em vez de simular dados.
- Estado explícito de coleta `ok`, `partial`, `unavailable` ou `unsupported`, lista compacta de fontes ausentes, deduplicação por identificador quando disponível e limite defensivo de 512 componentes por relatório.
- Persistência do retrato atual no servidor self-hosted dentro do inventário já existente, sem migração de banco; o detalhe do dispositivo e o contrato OpenAPI passaram a expor o inventário de hardware.
- Painel **Inventário de hardware** no Monitor de recursos, agrupado por categoria, com contagem, pesquisa textual, categorias expansíveis, paginação local de categorias grandes, serial/localização/estado/conexão e detalhes técnicos expansíveis com formatação de capacidades, frequências e taxas.
- Traduções inglesas progressivas do painel e teste automatizado de presença das novas chaves.
- Auditoria de inventário passou a incluir quantidade de componentes de hardware e estado da coleta.

### Alterado

- A coleta detalhada de hardware fica cacheada no agente por até seis horas para evitar consultas repetidas custosas; o inventário periódico continua sendo enviado em seu intervalo normal, reutilizando o retrato enquanto ele está dentro da validade.
- A consulta WMI/CIM do Windows usa projeção somente de propriedades válidas das classes consultadas e timeout ampliado para 20 segundos, reduzindo custo em máquinas com muitos dispositivos sem rejeitar classes por campos opcionais inexistentes.
- A especificação técnica, roadmap executivo, runbooks de desenvolvimento/instalação Windows/Linux, página pública `#/evolucao` e registro de decisões foram atualizados para refletir o novo inventário.

### Privacidade e segurança

- Componentes podem expor identificadores físicos fornecidos pelo próprio sistema operacional, como número de série, UUID, endereço MAC ou identificadores PnP/sysfs. Esses dados permanecem somente no servidor self-hosted do cliente e não são enviados ao portal comercial.
- A coleta usa apenas APIs, sysfs e ferramentas de inventário do próprio sistema operacional; não lê conteúdo de arquivos do usuário, credenciais, memória de processos ou dados pessoais.
- Campos indisponíveis por hardware, firmware, driver, permissão ou plataforma são omitidos ou declarados como fonte ausente; o DMC não preenche valores por estimativa.
- O limite de 512 componentes por relatório evita que dispositivos com enumeração patológica excedam o limite de mensagem do canal operacional.

### Validação

- `go vet ./...` e `go test ./...` passaram após as alterações finais, incluindo testes de parsing WMI/JSON, classificação PnP, CPU Linux, memória `dmidecode`, USB/PCI Linux e pipeline ponta a ponta inventário→servidor→API com hardware.
- `npm run typecheck` passou nos workspaces; `npm run test:admin` passou com 21/21 testes; `npm run build:admin` e `npm run build:portal` passaram. Permanece somente o aviso já existente de bundle grande no console administrativo.
- Em Windows 11 real, a coleta retornou 225 componentes (105.561 bytes serializados), incluindo CPU, módulos de memória, GPU/NPU, armazenamento, rede, monitores, USB, Bluetooth, entrada, áudio, impressoras, câmera, sensores, bateria, firmware e TPM; o estado ficou `partial` apenas porque a fonte WMI específica de TPM não estava acessível no contexto de teste, enquanto dispositivos TPM ainda apareceram pelo inventário PnP.
- Os testes Linux foram compilados para Linux/amd64 e executados em WSL Ubuntu. O ambiente virtual restrito retornou 11 componentes com fontes ausentes explicitamente declaradas, validando degradação controlada; os testes unitários Linux passaram.
- O contrato Protobuf foi regenerado com `protoc` sem divergência no binding versionado; o OpenAPI 3.1 foi parseado como YAML válido, as 103 referências locais únicas foram resolvidas e `DeviceInventory.hardware` aponta para `DeviceHardwareInventory`.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.14 foram gerados. `dmc-server.exe -version` responde `0.2.14`; os dois MSIs reportam `ProductVersion=0.2.14`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.14`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes. Todos os arquivos `.sha256` conferiram.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `408bd8aed49cc9d009689cfda2b1762af82905aa288dd1ea6dc8fc7330ec1132`, agente Windows `905c2db8a40c59781bc9aac0d96d87a457b5102b5612f1cbcd69be65f694086f`, servidor Linux amd64 `3b7787810b363cf477bb163c662482f8217e0a3e23519fcd33b06b2ad4928c71`, servidor Linux arm64 `0c01e6ba2495c70e4a6f828db03f93fac64b98b20e6d51390db6d8647abc3877`, agente Linux amd64 `ce77bf054a92303e1d6d261d211de99d560813858f85eb0a003cedaf93993abc`, agente Linux arm64 `dff25af3e0cc633a9d096d95035ec42f0d60c3e2aac64eff7150aae4757dd98b`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.14 íntegras; versões, tamanhos, SHA-256 e assinaturas de atualização dos servidores foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.14.tar.gz` foi gerado com SHA-256 `7c18e973b0f01da7e1f0799a219cacd2477b936b249df45fdc348c79e332825c` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.14 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container recriado, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-14`, `server-linux-amd64-0-2-14` e `server-linux-arm64-0-2-14` com assinaturas Ed25519 presentes e download parcial autenticado HTTP 206 com checksum esperado, a página pública exibiu a entrada 0.2.14, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- O inventário é um retrato detalhado cacheado por até seis horas; conexão/remoção de periféricos hot-plug pode demorar esse intervalo para aparecer se não houver reinício ou nova coleta após a expiração do cache.
- A cobertura depende do hardware, firmware, drivers e permissões. Em Linux, `dmidecode`, `lspci` e `lsusb` são fontes opcionais de enriquecimento; containers, WSL e sistemas minimalistas tendem a reportar coleta parcial. Em Windows, algumas classes WMI — notadamente TPM — podem ser indisponíveis conforme namespace/privilégio, embora o dispositivo ainda apareça por PnP.
- NPUs são inventariadas como componentes quando detectadas, mas métricas uniformes de utilização de NPU continuam pendentes.
- O painel apresenta no máximo os 512 componentes preservados pelo relatório; enumerações maiores são truncadas defensivamente e sinalizadas na lista de fontes/limitações.
- macOS, Android e iOS não possuem coleta equivalente nesta versão.

## [0.2.13] — 2026-12-15 — teste de velocidade dispositivo–servidor

### Adicionado

- Teste explícito de velocidade entre dispositivo e servidor DMC para agentes Windows e Linux 0.2.13 ou superior. O recurso mede latência estimada do canal, download servidor→dispositivo e upload dispositivo→servidor usando o canal WebSocket/Protobuf já autenticado, sem depender de internet externa nem enviar dados do dispositivo a terceiros.
- Mensagens protobuf `SpeedTestStart`, `SpeedTestReady`, `SpeedTestDownloadChunk`, `SpeedTestStartUpload`, `SpeedTestUploadChunk`, `SpeedTestCancel` e `SpeedTestResult`, com bindings Go regenerados a partir da fonte em `contracts/proto`.
- Implementação compartilhada do teste nos agentes Windows/Linux: chunks sintéticos aleatórios de 128 KiB, contagem somente em memória, limites defensivos de tamanho/duração, cancelamento cooperativo e resultado correlacionado por `test_id`.
- Endpoints administrativos `POST/GET /devices/{id}/speed-tests`, `GET /devices/{id}/speed-tests/{testId}` e `POST /devices/{id}/speed-tests/{testId}/cancel`, documentados no OpenAPI. O recurso é restrito a administradores, exige dispositivo aprovado/online, permite somente um teste ativo por dispositivo e no máximo quatro testes ativos no servidor.
- Limites simultâneos por direção: duração configurável de 3 a 15 segundos e payload máximo de 1 a 128 MiB. O primeiro limite atingido encerra a fase, de modo que um teste completo de download e upload permanece explicitamente limitado em tempo e volume.
- Painel **Teste de velocidade dispositivo–servidor** no Monitor de recursos, com indicação de compatibilidade do agente, confirmação informando consumo potencial, escolha de duração/limite, fase e bytes em progresso, cancelamento, resultado com latência, taxas em bit/s e bytes/s, volumes e durações medidos.
- Traduções inglesas progressivas dos textos do novo painel e teste de presença dessas chaves no console administrativo.
- Auditoria `device.speed_test_requested`, `device.speed_test_cancel_requested` quando aplicável e `device.speed_test_finished`, incluindo configuração, estado final, volumes, durações e taxas calculadas.

### Alterado

- Escritas WebSocket agente↔servidor passaram a usar prazo de 30 segundos por mensagem, evitando que transmissões de alto volume fiquem bloqueadas indefinidamente em uma conexão degradada; o limite ainda tolera links muito lentos porque é aplicado por chunk individual. O agente também passou a aplicar limite de leitura de 4 MiB por mensagem WebSocket, alinhado ao guarda-rail já existente no servidor e muito acima dos chunks operacionais previstos.
- O build Windows de release passou a exigir explicitamente o Git Bash em vez do `bash` do WSL ao empacotar DEBs, evitando falha de resolução do toolchain Go Windows em estações com WSL instalado.
- A especificação técnica, o roadmap executivo — inclusive a linha de base atualizada —, o runbook do servidor, o registro de problemas/soluções, a página pública `#/evolucao` e o novo ADR 0001 passam a refletir o recurso e a decisão de medição pelo canal autenticado.

### Privacidade e segurança

- O teste usa somente dados sintéticos aleatórios gerados para a medição; o conteúdo não é persistido pelo agente nem pelo servidor e não inclui arquivos, credenciais ou dados do usuário.
- A medição permanece no canal autenticado entre agente e servidor self-hosted do cliente; nenhum resultado é enviado ao portal comercial.
- A execução é explícita, confirmada por um administrador, limitada, cancelável e auditada porque pode consumir temporariamente capacidade do link e do canal operacional usado por terminal/arquivos.
- Resultados e histórico curto ficam somente em memória do servidor, são descartados em reinício e testes ativos falham quando o agente desconecta.

### Validação

- `go vet ./...` e `go test ./...` passaram após as alterações finais. Os testes específicos cobriram pipeline websocket real completo com download/upload, cancelamento cooperativo, aplicação defensiva do limite agregado de upload, rejeição de agente 0.2.12, isolamento de resultado por dispositivo, validação de opções e restrição a administradores.
- `npm run test:admin` passou com 20/20 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck. Permanece somente o aviso já existente de bundle grande no console administrativo.
- O contrato Protobuf foi regenerado e compilado com `protoc`; o documento OpenAPI 3.1 foi parseado como YAML válido e todas as referências locais `#/...` foram resolvidas.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.13 foram gerados. `dmc-server.exe -version` responde `0.2.13`; os dois MSIs reportam `ProductVersion=0.2.13`.
- Os quatro DEBs foram inspecionados com estrutura `debian-binary`/`control.tar.gz`/`data.tar.gz`, `Version: 0.2.13`, arquitetura correta, scripts de mantenedor sem CRLF e binários ELF x86-64/ARM aarch64 correspondentes.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `20e14fe6fba5fe8dafe2c15db7f4676be88b4cbd0f3de4522c0f10724ecf5224`, agente Windows `8a98b9d6d4cd41e53f19d13b46d3e3c7d07f1a893f82afe0ea0c130efe4c47d5`, servidor Linux amd64 `b4e0096f2dc1b8e3955891e27c0dc13fa0ef55145787bdc10e436e84b7d40faa`, servidor Linux arm64 `8de343987d15ff20a38973ac19e65cbf4d7e20b4d05be4ec09b9c2141595561a`, agente Linux amd64 `1e5c7e7e8ae5527e04396afda90ec8baad874f23374fc73731faa94dbafa5719`, agente Linux arm64 `5fb1b40f95a846e5d9380edd91341a1924c7f32e539006ad5056049a3f2c1e0a`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.13 íntegras; versões, tamanhos e SHA-256 do manifesto foram revalidados contra os arquivos. O pacote `dist/portal-artifacts-0.2.13.tar.gz` foi gerado com SHA-256 `d93220f5a585abd04ea6ecde01935265c97b2454ac3db732ab61c1f3e7bc8052` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.13 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container recriado, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-13`, `server-linux-amd64-0-2-13` e `server-linux-arm64-0-2-13` com downloads parciais autenticados HTTP 206 e checksums esperados, a página pública exibiu a entrada 0.2.13, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- O resultado representa throughput de payload do canal DMC no momento da execução, não necessariamente a capacidade total da interface, da rede local ou da internet. TLS, WebSocket/Protobuf, processamento de agente/servidor, VPNs, proxies, inspeção de rede, shaping e operações concorrentes influenciam a medida.
- Como o teste usa o canal operacional compartilhado, ele pode concorrer temporariamente com terminal, transferências de arquivos e telemetria durante os poucos segundos limitados da execução.
- Em links locais muito rápidos, a resolução em milissegundos e os limites pequenos podem tornar a taxa menos significativa; durações maiores dentro do permitido produzem medições mais úteis.
- O histórico é apenas operacional e em memória; não há relatórios persistentes, agendamento, comparação histórica nem teste de velocidade de internet nesta versão.
- macOS, Android e iOS não possuem implementação equivalente nesta versão.

## [0.2.12] — 2026-12-15 — processos, serviços, telas e temperaturas no monitoramento

### Adicionado

- Coleta dos processos de maior consumo de CPU e memória nos agentes Windows e Linux 0.2.12 ou superior. Windows usa snapshot Toolhelp32 com deltas de tempo de kernel/usuário entre amostras; Linux lê `/proc/<pid>/stat` e `/proc/<pid>/status`. Apenas os maiores consumidores são reportados, limitando o volume de telemetria.
- Inventário de serviços do sistema com nome, nome de exibição, estado e tipo de inicialização. Windows usa o Gerenciador de Controle de Serviços (SCM); Linux usa `systemctl` quando systemd está presente. Sistemas sem systemd simplesmente não reportam serviços.
- Inventário de telas conectadas com nome, resolução, taxa de atualização e indicação de tela principal. Windows usa `EnumDisplayDevices`/`EnumDisplaySettings` das APIs GDI; Linux lê os modos dos conectores DRM em sysfs. Sessões headless ou sem monitor físico simplesmente não reportam telas.
- Coleta de zonas de temperatura em Linux por hwmon em sysfs (`/sys/class/hwmon`), com nome do chip e do sensor. O Windows não expõe sensores de temperatura de forma confiável sem drivers específicos do fabricante; a interface informa essa limitação em vez de simular valores.
- Mensagens protobuf `ProcessMetrics` e `ThermalZoneMetrics` em `MetricsReport`, e `ServiceInventory` e `DisplayInventory` em `InventoryReport`.
- Painel **Processos** no Monitor de recursos, com tabela dos maiores consumidores, barras de CPU e memória formatada.
- Painel **Serviços do sistema** no Monitor de recursos, com contagem de serviços em execução, filtro textual, estados e tipos de inicialização traduzidos e limitação de exibição aos primeiros 200 resultados filtrados.
- Painel **Telas conectadas** no Monitor de recursos, com resolução, taxa de atualização em hertz e indicação da tela principal.
- Painel **Temperaturas** no Monitor de recursos, com leituras em graus Celsius por sensor quando reportadas.

### Alterado

- A telemetria de métricas passa a incluir os processos de maior consumo e as zonas de temperatura junto às amostras periódicas já existentes.
- A especificação técnica, o roadmap executivo e a página pública `#/evolucao` passam a refletir os novos recursos.

### Privacidade e segurança

- Apenas nome, PID, consumo de CPU e memória dos processos são coletados — linhas de comando e argumentos, que podem conter dados sensíveis, não são reportados.
- A enumeração de serviços no Windows exige contexto de serviço; execuções sem privilégio simplesmente não reportam serviços, sem escalonamento ou contornos.
- Nenhum dado de processos, serviços, telas ou temperaturas é enviado ao portal comercial; o retrato permanece no servidor self-hosted do cliente.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo novos testes de parsing de `systemctl`, `/proc/<pid>/stat`, `/proc/<pid>/status` e linhas de modo DRM.
- `npm run test` passou no console administrativo; `npm run typecheck` e `npm run build` passaram.
- Em Windows 11 real, a coleta de processos reportou nomes, PIDs, CPU e memória corretos, e as telas foram detectadas com resolução e taxa corretas (painel interno 2880×1920 e monitor externo 3840×2160, ambos a 60 Hz).
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.12 foram gerados. `dmc-server.exe -version` responde `0.2.12`; os dois MSIs reportam `ProductVersion=0.2.12`.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `8ac071b63c849e9f52eb8cab3e204ed28bbab6b2ba6d29d8b0659a167ffef898`, agente Windows `377314bae5e6e1e881911dd0f6b9e2cfb2d65ae3114b0eee15674b5b945a431d`, servidor Linux amd64 `50e04d34d0c0887ca970537d79d2461bb838816c3e704ae5f327027cdb2a5f58`, servidor Linux arm64 `0de189ac095924914b3059eb4cc6b78e662d76f6e64ca3a22c005189b2a98167`, agente Linux amd64 `5f5acecb265b657fd9cb4e29871fa1f06f217ea604f401c58382e034aedd420c`, agente Linux arm64 `dada6138bb4cbbd76eb3e43932680454c01dbde8e62c28438c1b87c06a3d596d`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.12 íntegras; o pacote `dist/portal-artifacts-0.2.12.tar.gz` foi gerado com SHA-256 `679cdeb52e0bf42e286265a5cc8a5b3c314947f826b6de99dbd486c99583401b` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.12 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container recriado, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-12`, `server-linux-amd64-0-2-12` e `server-linux-arm64-0-2-12` com downloads parciais autenticados HTTP 206 e checksums esperados, a página pública exibiu as entradas 0.2.11/0.2.12, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras. A versão 0.2.11 não foi publicada individualmente por ser estritamente inferior.

### Limitações conhecidas

- O Windows não possui fonte confiável e uniforme de temperaturas sem drivers do fabricante; sensores não são reportados nessa plataforma nesta versão.
- Em Linux, a taxa de atualização das telas nem sempre é exposta pelos conectores DRM em sysfs e pode aparecer como indisponível; temperaturas dependem dos drivers hwmon presentes.
- O consumo de CPU por processo é calculado por deltas entre amostras e a primeira amostra após o início do agente pode reportar zero.
- macOS, Android e iOS não possuem coleta equivalente nesta versão.

## [0.2.11] — 2026-12-15 — GPU/NPU, tipo de armazenamento e boot no monitoramento

### Adicionado

- Coleta de métricas de GPU nos agentes Windows e Linux 0.2.11 ou superior, com nome, fabricante, utilização e memória de vídeo quando a plataforma os expõe. Windows enumera adaptadores pela classe de dispositivos de vídeo do registro e mede utilização pelos contadores PDH do WDDM agrupados por adaptador físico; adaptadores NVIDIA usam o `nvidia-smi` com dados precisos por GPU quando disponível. Linux usa o `nvidia-smi` para adaptadores NVIDIA e os contadores de DRM em sysfs (`gpu_busy_percent`, `mem_info_vram_*`) para demais adaptadores conforme suporte do driver.
- Detecção de melhor esforço de NPUs/aceleradores de IA no Windows pelas classes ComputeAccelerator e de dispositivos de sistema (ex.: Intel AI Boost), reportados sem métricas de utilização porque o Windows não expõe contadores uniformes.
- Mensagens protobuf `GpuMetrics` em `MetricsReport` e `StorageDeviceInventory` em `InventoryReport`, documentadas no contrato OpenAPI do servidor.
- Inventário de dispositivos físicos de armazenamento com modelo, caminho, tipo de mídia (HDD, SSD, NVMe, eMMC ou desconhecido), barramento, capacidade e mapeamento de melhor esforço para volumes montados. Windows usa `IOCTL_STORAGE_QUERY_PROPERTY` (tipo de barramento e seek penalty), `IOCTL_DISK_GET_LENGTH_INFO` e `IOCTL_VOLUME_GET_VOLUME_DISK_EXTENTS`; Linux lê `/sys/block` com classificação por `rotational` e nome do dispositivo.
- Painel **GPUs e aceleradores** no Monitor de recursos, com barras de utilização, memória de vídeo usada/total e indicação explícita quando utilização ou memória não são expostas pela plataforma, além de gráfico de amostras recentes de GPU.
- Tabela **Dispositivos físicos** na seção de discos do Monitor de recursos e rótulo de tipo de armazenamento em cada volume cujo mapeamento ao dispositivo físico foi identificado.
- Campos **Tempo ligado** e **Ligado desde** no cartão de sistema do Monitor de recursos, derivados do uptime já coletado e do carimbo do inventário.

### Alterado

- A telemetria de métricas dos agentes passa a incluir o retrato de GPUs/aceleradores junto às amostras periódicas já existentes, sem custo adicional em plataformas sem suporte.
- A especificação técnica, o roadmap executivo, o contrato OpenAPI e a página pública `#/evolucao` passam a refletir os novos recursos.

### Privacidade e segurança

- Em Windows, a leitura de dispositivos físicos depende de acesso a `\.\PhysicalDriveN`, disponível no contexto de serviço do agente; execuções sem privilégio simplesmente não reportam os dispositivos, sem escalonamento ou contornos.
- A utilização de GPU em Windows é uma aproximação da soma dos motores por adaptador físico nos contadores do WDDM; em adaptadores integrados que usam memória compartilhada, o total de memória de vídeo frequentemente não é exposto e a interface informa a limitação em vez de simular valores.
- Nenhum dado de GPU ou armazenamento é enviado ao portal comercial; o retrato permanece no servidor self-hosted do cliente.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo novos testes de parsing/classificação de mídia, mapeamento de partições Linux, detecção de NPU sem falso positivo de "Input Device" e CSV do `nvidia-smi`.
- `npm run test` passou com 19/19 testes no console administrativo, incluindo cobertura das chaves traduzíveis de tipo de mídia; `npm run typecheck` e `npm run build` passaram.
- Em Windows 11 real com Intel Arc 140V, a coleta reportou nome/fabricante corretos, utilização percentual em uso e detecção da NPU Intel AI Boost na classe ComputeAccelerator; a memória de vídeo dedicada foi reportada como suportada sem total exposto, comportamento esperado de adaptador integrado.
- O documento OpenAPI 3.1 do servidor foi parseado como YAML válido.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.11 foram gerados. `dmc-server.exe -version` responde `0.2.11`; os dois MSIs reportam `ProductVersion=0.2.11`.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `ee10bcc0516a1d952cb5090171ea859d4fe3e17a2298544b85dd3e591d72c04c`, agente Windows `cdfed375ada3c9fae7a44d1c7906a3c7c3b6c28d48e836853796f1f0f7877f51`, servidor Linux amd64 `63f359d9cb58746750e0dfffa9528221d19af693966bbad335c9afb9f9153ef0`, servidor Linux arm64 `b189806f21226794e64ad6feaa40e19cb147cc9a7aca2d066c6db1308a655642`, agente Linux amd64 `6bad9d5017011c2caab3b36a14b9c4bab7ed947515d00062cd1598840812c5f9`, agente Linux arm64 `803eef63d5ee81eb19a8a65031f730b4d2e2cf35c3ec000c3aad7d3c208bfe24`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.11 íntegras; o pacote `dist/portal-artifacts-0.2.11.tar.gz` foi gerado com SHA-256 `12c36a48d2481de21c1ae9e8be12262e0c43d843b7d1c2c858d72ac425934752` para publicação operacional.

### Limitações conhecidas

- A correspondência entre instâncias PDH `phys_N` e os adaptadores do registro é posicional de melhor esforço em sistemas Windows com múltiplas GPUs; sistemas com adaptador único, o caso mais comum, não são afetados.
- Em GPUs integradas, a memória exibida refere-se à memória dedicada reportada pelo WDDM e frequentemente é próxima de zero por uso de memória compartilhada; o total compartilhado não é exposto.
- NPUs são detectadas apenas por nome de dispositivo e não possuem métricas de utilização/memória nesta versão.
- Em Linux, a classificação de mídia depende de `rotational` e do nome do dispositivo; barramentos incomuns ou dispositivos virtuais podem permanecer desconhecidos, e volumes ZFS/RAID podem não mapear ao dispositivo físico correto.
- macOS, Android e iOS não possuem coleta equivalente nesta versão.

## [0.2.10] — 2026-12-15 — usuários e sessões no monitoramento

### Adicionado

- Coleta de usuários/sessões nos agentes Windows e Linux 0.2.10 ou superior. Windows usa `WTSEnumerateSessionsW`/`WTSQuerySessionInformationW` para sessões ativas/desconectadas e o registro `LogonUI` para o último usuário; Linux usa `systemd-logind` por `loginctl` como fonte principal, `who` como fallback de sessões e `last` para o último usuário histórico quando disponível.
- Mensagem protobuf `UserSessionsReport` no canal agente-servidor, com estado da coleta, último usuário conhecido, sessões, tipo de sessão, horário de logon e indicação explícita de suporte a sessões desconectadas.
- Persistência do retrato atual em `device_user_sessions` e coluna `devices.last_logged_in_user`, mantendo somente o estado mais recente para consulta operacional eficiente.
- Campo `last_logged_in_user` nas respostas de dispositivos e objeto `user_sessions` no endpoint de detalhes, documentados no contrato OpenAPI.
- Coluna **Último usuário** na lista de dispositivos, inclusive em dispositivos móveis, pesquisa e ordenação.
- Painel **Usuários e sessões** no Monitor de recursos, com contagem de sessões ativas/desconectadas, estado da coleta, horário de atualização, último usuário conhecido, tipo de sessão e horário de logon quando informado.

### Alterado

- A telemetria aprovada dos agentes passa a enviar o retrato de sessões junto às métricas de fundo aproximadamente a cada minuto; o servidor aplica intervalo mínimo de 30 segundos entre persistências.
- A lista de dispositivos passa a consultar o último usuário denormalizado no servidor, sem custo adicional de desserialização do relatório completo.
- A especificação técnica, o roadmap executivo, o runbook do servidor, o contrato OpenAPI e a página pública `#/evolucao` passam a refletir o novo recurso.

### Privacidade e segurança

- Dispositivos pendentes não enviam sessões nem demais telemetria; a coleta só passa a fluir depois da aprovação administrativa existente.
- O retrato contém somente metadados de sessão reportados pelo sistema operacional — usuário/domínio, identificador, estado, tipo e horário quando disponível — e permanece no servidor self-hosted do cliente; não é enviado ao portal comercial.
- Linux não declara suporte uniforme a sessões desconectadas; a interface informa essa limitação em vez de inferir ou simular dados.
- Horários ou campos indisponíveis são exibidos como desconhecidos. Em particular, `WTSLogonTime` pode não ser suportado em algumas edições/contextos de Windows cliente sem invalidar o restante do retrato.
- Não há ações administrativas de sessão nesta versão, como logoff, bloqueio, desconexão ou shadowing.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo pipeline websocket real de telemetria, persistência do retrato, atualização do último usuário, detalhe/lista HTTP e testes de parsing/coleta Windows/Linux.
- `npm run test:admin` passou com 17/17 testes; `npm run typecheck`, `npm run build:admin` e `npm run build:portal` passaram, permanecendo somente o aviso existente de bundle grande no console administrativo.
- O documento OpenAPI 3.1 do servidor foi parseado como YAML válido.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.10 foram gerados. `dmc-server.exe -version` responde `0.2.10`; os dois MSIs reportam `ProductVersion=0.2.10`; os quatro DEBs reportam `Version: 0.2.10`, arquitetura correta, unidades systemd esperadas e binários ELF x86-64/ARM aarch64 correspondentes.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `f62bfb7281b54446deab3d7d7a872b75c4728e0a3f976495ed71e6586c21e8ae`, agente Windows `8407f98ccf2561482ee0cda3c084e270d7f146446d14c04a046cb6ff7f5e539b`, servidor Linux amd64 `7cf329072db2e2256f6851e980b1398b6706da7b5a0047c123580af6e11c3a81`, servidor Linux arm64 `376eebfd73afd002a126e71ec3b22517e1670a87ff2f738955c8cc078ee74f76`, agente Linux amd64 `39dc2ff832ecf9c4786121f838b05b693ef69aee32c1cd49399a4a7da99da568`, agente Linux arm64 `712253f5181985a806095deabd17b41141fbeb8e2bbdc402dc7d31a1cfe983c4`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.10 íntegras; o pacote `dist/portal-artifacts-0.2.10.tar.gz` foi gerado com SHA-256 `86dae95199eb39460ec5314112cfd1d659276efe01d9ae2efffe6c32835569d3` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.10 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container recriado, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-10`, `server-linux-amd64-0-2-10` e `server-linux-arm64-0-2-10` com downloads parciais autenticados HTTP 206 e checksums esperados, a página pública exibiu a entrada 0.2.10, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- O servidor mantém somente o retrato atual de sessões, sem histórico, linha do tempo ou correlação com auditoria de logon nesta etapa.
- A coleta acompanha a telemetria de fundo e pode levar até cerca de um minuto para refletir uma mudança de sessão, além do atraso de comunicação/processamento.
- Linux não possui uma fonte uniforme de sessões desconectadas equivalente ao Windows; distribuições sem `systemd-logind` usam fallback reduzido de `who`/`last`.
- Tipos de sessão variam por plataforma e versão; valores desconhecidos permanecem desconhecidos e dados parciais são sinalizados.
- macOS, Android e iOS não possuem coleta equivalente nesta versão.

## [0.2.9] — 2026-12-15 — anotações operacionais do dispositivo

### Adicionado

- Módulo de anotações do dispositivo na área de trabalho do console administrativo, permitindo que equipes registrem contexto operacional, pendências e orientações sem executar ações nem coletar dados no computador remoto.
- Persistência server-side na tabela `device_notes`, com múltiplas anotações por dispositivo, criador, último editor, timestamps em milissegundos e remoção em cascata quando o dispositivo é excluído.
- Endpoints autenticados `GET/POST /devices/{id}/notes` e `PATCH/DELETE /devices/{id}/notes/{noteId}`, documentados no contrato OpenAPI e no runbook do servidor.
- Painel de anotações com criação, edição inline, exclusão confirmada, autor/editor, timestamps, contador de caracteres, estados vazios e mensagens operacionais em português/inglês progressivo.

### Alterado

- A área de trabalho do dispositivo ganhou o recurso **Anotações**, disponível inclusive quando o agente está offline porque não há comunicação com o dispositivo remoto.
- A especificação técnica, o roadmap executivo e a página pública `#/evolucao` passam a refletir a disponibilidade das anotações e os itens restantes da operação diária.

### Segurança

- Todos os papéis autenticados podem visualizar anotações; somente `admin` e `operator` podem criar registros.
- Operadores só podem editar/excluir anotações criadas por eles; administradores podem moderar qualquer anotação.
- Conteúdo é aparado nas extremidades, não pode ser vazio e é limitado a 4000 caracteres Unicode no servidor, independentemente da validação da interface.
- Criação, alteração e exclusão são auditadas como `device.note_created`, `device.note_updated` e `device.note_deleted` com ator, dispositivo e identificador da anotação.

### Validação

- `go test ./...` passou, incluindo testes HTTP de listagem, criação, edição, exclusão, validação de conteúdo, dispositivo inexistente, permissões de viewer/operator/admin e trilha de auditoria; `go vet ./apps/dmc-server/...` passou.
- `npm run test:admin` passou com 13/13 testes; `npm run typecheck`, `npm run build:admin` e `npm run build:portal` passaram, permanecendo somente o aviso existente de bundle grande no console administrativo.
- O contrato OpenAPI do servidor foi parseado como YAML válido.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.9 foram gerados. `dmc-server.exe -version` responde `0.2.9`. SHA-256 finais: servidor Windows `ee09e93e5a583079ff309a3b6b96c61b4737618d21c350c7c236f0f937e0992d`, agente Windows `a77c0b914ab3ba30b58cb1e24de13cf20c0d02306512fe589d3e8e6c12796992`, servidor Linux amd64 `ce87373d361eda3eff837864eeb5d58b0e70ee81caa546a048f2c4237503e7a1`, servidor Linux arm64 `9dbedeef0d44849a6671fbc4e93bcbd093af8afb3cbdc20bdb34548d68e62c27`, agente Linux amd64 `31e750331a6a0921c4a9bd1f0857ec8c5a341826d90bd18c48a310bbcb55c205`, agente Linux arm64 `05d5b6efde4b46c2a151b2ef702345c90857754dc951335ade2ddb111d789a27`.
- Manifestos Ed25519 de atualização dos três pacotes de servidor e dos três pacotes de agentes foram verificados criptograficamente e por nome, versão, tamanho e SHA-256 dos arquivos referenciados.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.9 íntegras; o pacote `dist/portal-artifacts-0.2.9.tar.gz` foi gerado com SHA-256 `543ea267b481f0be9ac0be1adf54a5d5e5b0c1a07dd804f8c365dcec40d9af7b` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.9 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container recriado, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-9`, `server-linux-amd64-0-2-9` e `server-linux-arm64-0-2-9` com downloads parciais autenticados e checksums esperados, a página pública exibiu a entrada 0.2.9, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- Não há versionamento do texto anterior nem histórico visual de diferenças; a trilha disponível nesta etapa é a auditoria de criação/alteração/exclusão.
- Não há anexos, menções, busca textual dedicada nem associação a grupos de dispositivos nesta etapa.
- Como o recurso é exclusivamente server-side, ele não exige atualização de agentes, mas exige servidor/interface 0.2.9 ou superior.

## [0.2.8] — 2026-12-15 — atualização assistida do servidor Linux

### Adicionado

- Autoatualização assistida do servidor DMC Linux `amd64`/`arm64` com o mesmo comportamento já disponível no Windows: a instalação ativada detecta versões estáveis no portal comercial, avisa o administrador na interface e aplica a atualização somente após confirmação explícita da versão exata.
- Helper systemd `dmc-server-update-helper.path`/`dmc-server-update-helper.service` executado como root apenas sob demanda. O servidor principal continua não privilegiado e grava apenas uma solicitação atômica; o helper revalida os metadados assinados e instala o DEB de forma não interativa.
- Metadados `os_type` e `arch` na resposta machine-to-machine do portal e no estado exibido pelo console administrativo, permitindo seleção e apresentação corretas de Windows x64, Linux amd64 e Linux arm64.
- Orientações específicas de falha para o log do Windows Installer ou para o journald/logs do helper systemd Linux, conforme a plataforma da instalação.

### Alterado

- O portal comercial passa a considerar Linux `amd64`/`arm64` como plataformas suportadas na seleção machine-to-machine de atualização do servidor, escolhendo o artefato `server` estável assinado mais novo da plataforma consultada.
- O servidor passa a persistir a plataforma no estado de atualização e a validar que o artefato anunciado corresponde exatamente ao sistema/arquitetura local antes de iniciar download ou instalação.
- Os DEBs do servidor passam a instalar, habilitar e remover corretamente as unidades do helper de atualização. A configuração e os dados continuam preservados em upgrades.
- A página pública `#/evolucao`, os contratos OpenAPI, a especificação técnica e os runbooks operacionais passam a refletir a paridade de atualização assistida em Linux.

### Segurança

- O helper root não executa comandos arbitrários nem atua como daemon permanente: ele é acionado somente pela existência de uma solicitação, revalida assinatura Ed25519 `dmc.server.update/v1`, anti-rollback, sistema/arquitetura, nome do arquivo, tamanho e SHA-256 antes de qualquer instalação.
- O pacote validado é copiado para `/var/lib/dmc-server-update-helper` restrito a root antes do `dpkg`, reduzindo a janela de corrida/troca do arquivo depois da verificação.
- Os metadados `Package`, `Version` e `Architecture` dentro do DEB precisam corresponder ao manifesto assinado; assinatura inválida, rollback, plataforma incorreta e pacote adulterado são rejeitados antes da execução do `dpkg`.
- Falhas anteriores à substituição do serviço são gravadas em `apply-result.json` e consumidas na reconciliação; logs do helper ficam em journald e em `/var/lib/dmc-server-update-helper/logs/` com permissões restritas.
- A confirmação do administrador continua obrigatória; não há anéis, agendamento, janela de manutenção nem aplicação sem interação nesta etapa.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes Linux do helper para geração atômica da solicitação, assinatura inválida, rollback, plataforma incorreta, pacote adulterado, consumo de resultado e parsing dos campos retornados por `dpkg-deb -f`.
- `npm run test:admin` passou com 13/13 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck, permanecendo apenas o aviso existente de bundle grande no console administrativo.
- Os contratos OpenAPI do servidor e do portal foram parseados como YAML válido; o catálogo local exportado contém seis artefatos 0.2.8 com os três artefatos de servidor contendo `update_signature`.
- O fluxo real foi validado em WSL Ubuntu amd64 usando portal de teste local e credencial laboratorial: uma instalação 0.2.8 detectou a versão 0.2.9, baixou o DEB assinado, criou backup criptografado de contingência com permissões restritas, acionou o helper systemd, executou `dpkg`, reiniciou e reconciliou o estado como `current` em 0.2.9 preservando banco, login e configuração. Uma falha real da primeira tentativa expôs o prefixo `Campo: valor` do `dpkg-deb -f`; o parser foi corrigido e coberto por teste antes da repetição bem-sucedida.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.8 foram gerados. `dmc-server.exe -version` responde `0.2.8`; o binário extraído do DEB amd64 responde `0.2.8`; os binários dos DEBs foram identificados como ELF estático x86-64 e ARM aarch64 conforme a arquitetura. As unidades `dmc-server-update-helper.service` e `.path` foram confirmadas nos pacotes amd64/arm64.
- Manifestos Ed25519 de atualização dos três pacotes de servidor foram verificados criptograficamente com a chave pública de release e por nome, versão, tamanho e SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `2628d167037418692bf9006823e2cb0a9c35d32d615a80d4ad50e161af5d8119`, agente Windows `8c611d73026659e30d6b818e950ebe96bcebc5b6e314cb602fe7048266af173c`, servidor Linux amd64 `0a797e05e5e5c7cbf42316a5d1dc7f46bbd700e18147acbb0b855625f4513c3f`, servidor Linux arm64 `f6c503b0606051f0291012619bbeae6b5dbc8a3b79fa191c5ecb3c0a412791da`, agente Linux amd64 `ac89a66b40f299708b061e14dc847ada081c2b5b75f98d99d5505108caf56a7e`, agente Linux arm64 `d01a754a7f7e5d097c7675d3afcc04919f5cd66ca22af1cbd0b7db25b0700870`.
- O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.8 íntegras; o pacote `dist/portal-artifacts-0.2.8.tar.gz` foi gerado com SHA-256 `baa9919ecccd64b6f879bf98e6bcf8f5e7a40cc931f9ec43e657582159ddec39` para publicação operacional.
- O portal comercial de produção foi atualizado para 0.2.8 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container, a seleção machine-to-machine escolheu corretamente `server-windows-x64-0-2-8`, `server-linux-amd64-0-2-8` e `server-linux-arm64-0-2-8` com downloads parciais autenticados e checksums esperados, a página pública exibiu a entrada 0.2.8, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- Servidores Linux 0.2.7 não possuem o helper e precisam executar uma última migração manual para 0.2.8 ou superior antes de receber atualizações assistidas futuras.
- Não há repositório APT, assinatura de repositório, anéis, agendamento, janela de manutenção ou aplicação sem confirmação do administrador nesta etapa.
- Não há rollback automático garantido se o `dpkg` falhar parcialmente ou se a nova versão não iniciar; o backup local de contingência e a restauração offline documentada são o mecanismo de recuperação.
- A implantação remota de agentes Windows por SMB/RPC continua exclusiva de servidores DMC executando em Windows.

## [0.2.7] — 2026-12-15 — servidor DMC para Linux em pacote DEB

### Adicionado

- Pacotes DEB do servidor DMC para Linux `amd64` e `arm64`, com binário estático, console administrativo compilado, unidade systemd `dmc-server.service`, usuário/grupo de sistema dedicado `dmc-server`, configuração inicial em `/etc/dmc-server/dmc-server.json` e dados em `/var/lib/dmc-server`.
- O pacote Linux do servidor embute os mesmos artefatos compatíveis de distribuição/atualização dos agentes Windows x64 e Linux amd64/arm64, permitindo enrollment, implantação SSH/WinRM conforme a plataforma e atualização remota de agentes sem depender de um servidor Windows.
- Geração integrada dos DEBs do servidor em `tools/build-windows-installers.ps1`, com hashes SHA-256 e manifestos Ed25519 `dmc.server.update/v1` para os pacotes Linux; a exportação do portal passa a publicar seis artefatos por versão: servidor Windows, servidores Linux amd64/arm64, agente Windows e agentes Linux amd64/arm64.
- Runbook operacional `docs/runbooks/instalacao-servidor-linux.md` e orientações atualizadas na área de downloads/central de ajuda do portal para verificação, instalação com `dpkg`, checagem do serviço e healthcheck.

### Alterado

- A página pública `#/evolucao` do portal registra a versão 0.2.7.
- O catálogo de artefatos do portal passa a carregar assinatura de atualização também nos DEBs do servidor Linux. Nesta etapa esses metadados servem a integridade/autenticidade e preparação futura; a seleção machine-to-machine de autoatualização assistida continua exclusiva do servidor Windows x64.
- A documentação técnica e os runbooks de servidor/portal passam a refletir o layout Linux, o upgrade manual por DEB e as diferenças operacionais de um servidor DMC executando em Linux.

### Segurança

- O serviço Linux executa sem root como `dmc-server:dmc-server`, com `NoNewPrivileges`, `PrivateTmp`, `ProtectSystem=strict`, `ProtectHome`, `ReadWritePaths` limitado ao diretório de dados, `UMask=0077` e demais restrições declaradas na unidade.
- A configuração efetiva é instalada como `root:dmc-server` modo `0640`; o diretório de dados fica como `dmc-server:dmc-server` modo `0750` e o banco criado pelo serviço permaneceu modo `0600` na validação.
- A configuração existente e o banco são preservados em upgrades; o pacote não registra segredos em scripts de mantenedor e a remoção não apaga dados operacionais automaticamente.
- Pacotes continuam exigindo verificação SHA-256 manual antes de `dpkg -i`; os manifestos de servidor Linux foram verificados criptograficamente com a chave pública Ed25519 de release.

### Validação

- `go vet ./...` e `go test ./...` passaram; `npm run test:admin` passou com 13/13 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck, permanecendo apenas o aviso existente de bundle grande no console administrativo.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.7 foram gerados. `dmc-server -version` responde `0.2.7` nos binários Linux validados; os DEBs reportam `Version: 0.2.7` e arquiteturas corretas. Os binários extraídos foram identificados como ELF estático x86-64 e ARM aarch64 conforme o pacote; scripts de mantenedor foram conferidos sem CRLF. SHA-256 finais: servidor Windows `44742ea58aba9abedc1d0898b6e53d098d5c3e716956943f65f9b81e59edb343`, agente Windows `7f4f9d569062aa1126190ff18a7e14687d7122e6cac3e279db699c47aa300c0c`, servidor Linux amd64 `559af3c1c266c75ef3417623c547ccee21486519ad378ac630f138fa74a5bfb8`, servidor Linux arm64 `c36c259fa357addc681d5abf4f2c72a0a46e6ff350d13922427c8a515c47e2fc`, agente Linux amd64 `909e7c746f513298266b7f7fe321d5fb7ee60f2e4f72e0d912939fc2f326946e`, agente Linux arm64 `34772208babb6db8c5d61f470c6328765ee7898da1b2bc1c59326f06da2e75a6`.
- Manifestos Ed25519 de atualização dos três pacotes de servidor foram verificados criptograficamente e por tamanho/SHA-256 dos arquivos referenciados. O catálogo local do portal foi exportado em `dist/portal-artifacts/` com seis entradas 0.2.7 íntegras; o pacote `dist/portal-artifacts-0.2.7.tar.gz` foi gerado com SHA-256 `b0ce8fe050c47614bb176b2fc97f7e6a7298872fc00a1819c31a2fa2f77bf6e1` para publicação operacional.
- Em WSL Ubuntu amd64, o pacote 0.2.6 previamente instalado foi atualizado para 0.2.7 por `dpkg -i`: o serviço ficou `enabled`/`active` como `dmc-server`, health retornou `status/database ok` e versão 0.2.7, o console web respondeu HTML, o bootstrap permaneceu concluído, o hash da configuração foi preservado, as permissões `0640`/`0750`/`0600` foram confirmadas e o login do administrador existente continuou válido. Os downloads locais dos pacotes de agente Linux amd64 e Windows x64 retornaram os hashes exatos dos artefatos 0.2.7.
- Na VPS Oracle Ubuntu 24.04 ARM64, foi feito teste efêmero com bind exclusivamente em `127.0.0.1:18080`: o pacote arm64 instalou, o serviço ficou ativo no usuário dedicado, health retornou 0.2.7, o bootstrap inicial criou administrador de teste e os payloads dos três agentes estavam presentes. Depois a remoção/purge foi validada sem erro de systemd, arquivos/usuário/portas de teste foram limpos e o portal de produção permaneceu `active` com health `ok`.
- A correção dos scripts de mantenedor para desativar a unidade no `prerm` — antes da remoção do arquivo systemd — foi validada na VPS com `dpkg -r` e `dpkg --purge` sem a mensagem benigna `Failed to disable unit` observada na primeira rodada.
- O portal comercial de produção foi atualizado para 0.2.7 e o catálogo operacional passou a publicar os seis artefatos da versão: os SHA-256 foram conferidos dentro do container, a seleção machine-to-machine Windows escolheu corretamente `server-windows-x64-0-2-7` com download parcial e checksum esperados, a consulta Linux retornou explicitamente `supported:false` nesta etapa, a página pública exibiu a entrada 0.2.7, backup pós-deploy foi concluído e o monitoramento final reportou 15/15 verificações íntegras.

### Limitações conhecidas

- Não há repositório APT nem assinatura de repositório nesta etapa; a instalação e o upgrade Linux são manuais, por DEB verificado. A autoatualização assistida do servidor continua disponível somente em Windows x64.
- A implantação remota de agentes Windows por SMB/RPC continua exclusiva de servidores DMC executando em Windows. Em servidor Linux, use WinRM para agentes Windows quando disponível e SSH para agentes Linux.
- O alvo validado inicial é Ubuntu Server com systemd; `amd64` é a plataforma Linux principal e `arm64` foi validado em ambiente ARM64 controlado. Outras distribuições Debian-like exigem validação própria.
- O pacote não configura TLS, reverse proxy nem firewall automaticamente; a exposição de rede deve ser revisada antes de uso fora de laboratório.

## [0.2.6] — 2026-12-15 — análise visual de uso de disco

### Adicionado

- Varredura sob demanda de unidades/pastas para análise visual de uso de disco em agentes Windows e Linux 0.2.6 ou superior, acionada pelo botão **Uso de disco** do explorador ou pelos endpoints `/devices/{id}/disk-scans`.
- Mensagens Protobuf `FileScanRequest`, `FileScanProgress`, `FileScanNode` e `FileScanResult`, com progresso de entradas/bytes/erros, cancelamento cooperativo e árvore agregada de resultado; agentes antigos respondem explicitamente como não compatíveis.
- Endpoints autenticados para criar, listar, consultar e cancelar análises de disco, com uma varredura ativa por dispositivo, tempo limite de 20 minutos, retenção curta de até 50 resultados somente em memória e falha automática quando o agente desconecta.
- Painel visual no explorador com treemap proporcional, drilldown dentro do resultado coletado, lista dos maiores itens, contadores de erros/omissões, aviso de totais parciais e opção de iniciar uma nova análise em uma subpasta.
- Limites operacionais configuráveis dentro de tetos seguros: profundidade padrão 3/máximo 5, até 100.000 entradas por padrão/máximo 250.000, até 24 filhos visíveis por padrão/máximo 48 e orçamento de aproximadamente 2.000 nós/1,5 MiB para a árvore de visualização.

### Alterado

- O servidor passa a exigir agente 0.2.6 ou superior para análise de uso de disco, retornando erro explícito `disk_scan_unsupported` em versões anteriores.
- O canal websocket do agente passa a aceitar mensagens de até 4 MiB para acomodar árvores de varredura dentro do orçamento limitado, sem alterar o comportamento dos demais comandos.
- O resultado preserva os totais medidos por diretório mesmo quando a visualização é truncada: a parte omitida é agregada nos campos `other_*` do nó pai em vez de ser silenciosamente descartada.
- A página pública `#/evolucao` do portal registra a versão 0.2.6.

### Segurança

- A varredura lê somente metadados de nomes, tipos e tamanhos; ela não lê conteúdo de arquivos, não segue links simbólicos e usa abertura enraizada do caminho inicial para reduzir risco de escape por troca de componentes do caminho.
- A criação de análises aplica a mesma concessão de leitura do módulo de arquivos e as políticas de diretório do dispositivo; usuários não administradores só visualizam/cancelam as próprias análises.
- Pedidos e términos são auditados como `device.disk_scan_requested` e `device.disk_scan_finished`; solicitações de cancelamento são auditadas como `device.disk_scan_cancel_requested`. Resultados não viram inventário persistente e são descartados ao reiniciar o servidor.
- A varredura é sequencial, envia progresso de forma limitada e introduz pequenos pontos de ritmo/cooperatividade para reduzir impacto de I/O e permitir cancelamento entre entradas.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes unitários de limites, agregação `other_*`, cancelamento e orçamento no agente, além de integração com agente real em websocket cobrindo conclusão com árvore/auditoria, rejeição de agente 0.2.5 e proteção contra resultado de dispositivo incorreto.
- `npm run test:admin` passou com 13/13 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck, permanecendo apenas o aviso existente de bundle grande no console administrativo.
- Contrato OpenAPI do servidor foi parseado como YAML válido, com 87 referências locais resolvidas e os três endpoints de análise de disco presentes.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.6 foram gerados. `dmc-server.exe -version` responde `0.2.6`; ambos os MSIs reportam `ProductVersion=0.2.6`; ambos os DEBs reportam `Version: 0.2.6` nas arquiteturas corretas; manifestos Ed25519 de atualização do servidor/agentes foram verificados criptograficamente e por tamanho/SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `3ba59572f72483fe49aab487ee8c1161330629dfb97d7b53144ccfdf3b5e8880`, agente Windows `f4b6903ed85948557cd7b4a12d96040c8a521626bcff8e19eb2be0fd88fcd67b`, agente Linux amd64 `e3b91cb9acb7464cafcd766784be4021bfa1b57b767101d7a9040f6027be1087`, agente Linux arm64 `aad4dd36799f82e8dec317d785fcbaa1e37381c8d3d7ec0645f40d525e9094db`.
- O catálogo local de artefatos do portal foi exportado em `dist/portal-artifacts/` com quatro entradas 0.2.6; presença, versão, tamanho e SHA-256 de todos os arquivos referenciados foram conferidos, incluindo assinatura de atualização no artefato do servidor Windows; o pacote `dist/portal-artifacts-0.2.6.tar.gz` foi gerado com SHA-256 `5448a06b36ead54cc0f300693d4414721b489d870c37ae5805ee2dd54bf1da4a` para publicação operacional.
- Após o empacotamento, a operação foi validada ponta a ponta em Windows real usando os binários `dist` 0.2.6 em processos temporários, sem instalação de serviços: bootstrap/MFA, enrollment, aprovação e conexão do agente foram concluídos; uma varredura com arquivos Unicode/vazio/nomeados em subpastas retornou exatamente 180.000 bytes, 4 arquivos e 3 diretórios; uma varredura de `C:\Windows` foi cancelada após 111 entradas e terminou como `cancelled`; auditoria confirmou `device.disk_scan_requested`, `device.disk_scan_cancel_requested` e `device.disk_scan_finished`.
- A validação equivalente foi concluída em Linux ARM64 real na VPS Oracle Ubuntu 24.04, usando somente o binário extraído do DEB 0.2.6 copiado para `/tmp`, túnel SSH reverso para o servidor temporário local e nenhum serviço/DEB instalado: a varredura controlada retornou os mesmos totais exatos, uma varredura de `/usr` foi cancelada após 2.774 entradas e terminou como `cancelled`, a auditoria foi confirmada e a limpeza dos binários/configurações/processos temporários foi verificada.
- O portal comercial de produção foi atualizado para 0.2.6 e o catálogo operacional passou a publicar os quatro artefatos da versão: a consulta machine-to-machine selecionou corretamente `server-windows-x64-0-2-6`, uma faixa real do download retornou checksum/nome esperados, a página pública de evolução exibiu a entrada 0.2.6, backup pós-deploy foi concluído e a rodada final do monitoramento reportou 15/15 verificações `ok`.

### Limitações conhecidas

- A análise é uma varredura operacional sob demanda, não inventário contínuo nem índice durável: resultados ficam apenas na memória do servidor por retenção curta e são perdidos em reinício.
- Totais podem ser parciais quando permissões, erros de sistema ou o limite de entradas impedirem parte da leitura; a interface avisa essa condição, mas não pode inferir dados não acessíveis.
- A visualização é propositalmente truncada pelos limites de profundidade, filhos e orçamento de nós/bytes, embora os totais já medidos sejam agregados em `other_*`.
- A varredura é ritmada, mas ainda pode gerar I/O relevante em árvores grandes; deve ser iniciada conscientemente pelo operador.

## [0.2.5] — 2026-12-14 — controle de acesso a arquivos e fidelidade de cópia

### Adicionado

- Administração local de usuários do servidor DMC: administradores podem listar/criar contas `admin`/`operator`/`viewer`, alterar papel/ativação/perfil, redefinir senha e redefinir MFA de outros usuários, com revogação de sessões/navegadores confiáveis e proteção contra rebaixar/desativar a própria conta ou remover o último administrador ativo.
- Concessões granulares do módulo de arquivos por papel/dispositivo/caminho para `operator`/`viewer`, com níveis `read`/`write`, raízes absolutas opcionais, escrita implicando leitura, bloqueio de escrita para viewer e gerenciamento pelo editor de acesso do explorador.
- Políticas de diretórios por dispositivo com modos independentes de leitura/escrita `unrestricted`, `allowlist` e `denylist`, até 32 raízes absolutas por regra, editor na interface e auditoria de alterações/bloqueios.
- Estratégias explícitas de colisão `fail`/`overwrite`/`rename` para transferências de arquivos e cópias recursivas; `rename` mantém o arquivo existente e escolhe automaticamente sufixos como `arquivo (1).ext` em agentes de destino 0.2.5 ou superior.
- Preservação de data de modificação e bits POSIX de permissão representáveis em arquivos regulares transferidos por agentes 0.2.5 ou superior, com o caminho final confirmado pelo agente persistido no histórico.
- Estratégia `incompatible_name_strategy` `skip`/`rename` em cópias recursivas, permitindo sanitizar caracteres inválidos e proteger nomes reservados do Windows em vez de apenas ignorar entradas incompatíveis.
- Uploads pelo navegador passam a enviar a data de modificação local do arquivo, e a interface passa a oferecer as opções de colisão e de tratamento de nomes inválidos.

### Alterado

- Operator/viewer passam a não ter acesso ao módulo de arquivos por padrão: o servidor valida concessões antes das políticas de diretório em listagens, uploads/downloads, operações, transferências, cópias/exclusões recursivas e revalidação de trabalhos persistentes; histórico/consulta/cancelamento de trabalhos ficam limitados ao próprio criador para não administradores.
- Administradores continuam irrestritos pelo RBAC, mas permanecem sujeitos às políticas de diretório configuradas no dispositivo. Terminal remoto, comandos, aprovação, implantação, licenciamento, auditoria e backup continuam restritos a administradores.
- O campo legado `overwrite` permanece compatível e continua derivando `fail`/`overwrite` quando `collision_strategy` não é informado; clientes novos devem preferir a estratégia explícita.
- Cópias recursivas passam a detectar colisões de nomes que diferem apenas por maiúsculas/minúsculas em destinos Windows e a ignorá-las ou renomeá-las conforme a estratégia escolhida.
- A página pública `#/evolucao` do portal registra a versão 0.2.5.

### Segurança

- A preservação de permissões é filtrada por plataforma: Linux→Linux preserva bits POSIX, Linux→Windows preserva apenas a aproximação suportada e Windows→Linux não transforma os modos artificiais `0666`/`0444` reportados pelo Windows em permissões POSIX potencialmente inseguras.
- Metadados continuam sendo aplicados ao arquivo temporário antes da promoção final, que ainda ocorre somente depois da verificação de tamanho e SHA-256.
- ACLs, proprietário/grupo, atributos estendidos, fluxos alternativos, metadados de diretórios e identidade completa de permissões Windows continuam fora do escopo e não são presumidos como preservados.
- Alterações de políticas de diretório são auditadas como `device.file_policy_updated`; bloqueios são auditados como `device.file_access_denied`. Concessões, trabalhos e resultados de cópia/colaboração continuam registrados na trilha de auditoria do servidor.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes de unidade do agente para metadados/renomeação de colisão, testes de integração com agentes reais em websocket para estratégias de colisão e políticas/RBAC, administração de usuários, propriedade de histórico por usuário e a suíte completa do backend.
- `npm run test:admin` passou com 13/13 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck, permanecendo apenas o aviso existente de bundle grande no console administrativo.
- As opções de colisão/nomes inválidos, o editor de política de diretórios, o painel de usuários e a ausência de ações administrativas para operator foram exercitados em navegador com API simulada.
- Contrato OpenAPI do servidor foi parseado como YAML válido com referências locais resolvidas.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.5 foram gerados. `dmc-server.exe -version` responde `0.2.5`; ambos os MSIs reportam `ProductVersion=0.2.5`; manifestos Ed25519 de atualização do servidor/agentes foram verificados criptograficamente e por tamanho/SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `417f751124878a0e928d5b4dcd95da218dc4ecf22900b28158b4d427d80054fd`, agente Windows `c9534eaf2916958c6a61588aee8a257b87fb79f311c60e3ffbe737e5c1195a35`, agente Linux amd64 `ee1f057473481b80911aba2518ceb836c2223394d88f5c66c4d75a294576d805`, agente Linux arm64 `5d4dbe597ed88fc344376218d7e1c507220c3bcaaa890aa8bacf7bfb20267a81`.
- O catálogo local de artefatos do portal foi exportado em `dist/portal-artifacts/` com quatro entradas 0.2.5; presença, versão, tamanho e SHA-256 de todos os arquivos referenciados foram conferidos, incluindo assinatura de atualização no artefato do servidor Windows; o pacote `dist/portal-artifacts-0.2.5.tar.gz` foi gerado com SHA-256 `076b26c53e0b1790a4e8b4bfb4e3e6bccf4469608f40629cd35f5e6a28f7bf80` para publicação operacional.

### Limitações conhecidas

- A avaliação das políticas de diretório é lexical e centralizada no servidor como barreira operacional do módulo de arquivos, não uma sandbox completa: symlinks dentro de raízes permitidas podem resolver para fora conforme o sistema operacional, e terminal remoto/comandos seguem fora desse escopo até controle equivalente.
- A estratégia de colisão `rename` exige agente de destino 0.2.5 ou superior; transferências envolvendo agentes antigos continuam limitadas ao comportamento legado compatível.
- Consentimento local interativo de arquivos permanece adiado. A evolução planejada de autorização é uma matriz com concessões base por papel, exceções por grupos de computadores por técnico e exceções individuais por computador, com precedência individual > grupo > papel.
- A validação operacional em agentes Windows e Linux reais permanece pendente no roadmap 0.2.x.

## [0.2.4] — 2026-12-14 — explorador de arquivos produtivo e transferências retomáveis

### Adicionado

- Árvore hierárquica expansível de pastas no explorador de arquivos, com carregamento sob demanda, expansão automática do caminho atual e pastas da árvore como alvos de arrastar/soltar, inclusive cópia recursiva; o painel principal passa a listar somente arquivos da pasta atual.
- Exclusão recursiva controlada de diretórios em agentes 0.2.4 ou superior, com confirmação inequívoca pelo nome exato da pasta, auditoria do pedido/resultado, rejeição de raiz do filesystem ou symlink como alvo e não seguimento de symlinks internos.
- Trabalhos persistentes `file_delete_jobs` para exclusões recursivas, serializados por dispositivo e por sobreposição de caminho, com progresso de entradas processadas/descobertas, estágios operacionais, cancelamento cooperativo e reconciliação conservadora como falha interrompida/incerta após reinício do servidor.
- Seleção múltipla de arquivos com Ctrl/Shift, operação por teclado, cópia em transferências independentes e exclusão em lote sequencial após confirmação, sem transação global.
- Upload e download de arquivos regulares entre o navegador e agentes 0.1.39 ou superior por endpoints dedicados do servidor, com retransmissão sequencial de chunks sem persistência do conteúdo no servidor, limite compartilhado de concorrência, verificação de tamanho/SHA-256, progresso, cancelamento e histórico local na interface.
- Retomada parcial de transferências agente-agente quando origem e destino são agentes 0.2.4 ou superior: interrupções recuperáveis preservam o temporário `.dmctransfer-<transfer_id>.tmp`, bytes confirmados e `resume_sha256`; a nova tentativa valida o prefixo por encadeamento SHA-256 sensível a offset, comprimento e conteúdo antes de continuar.
- Auditoria de retomadas aceitas e rejeitadas como `device.file_transfer_resumed` e `device.file_transfer_resume_rejected`; temporários de transferências terminais recebem limpeza defensiva quando o destino reconecta.

### Alterado

- Transferências interrompidas por desconexão ou reinício voltam à fila preservando progresso somente quando ambos os agentes suportam retomada e os hashes persistidos são válidos; agentes antigos, hash ausente/divergente, temporário corrompido ou mudança de tamanho reiniciam do zero com descarte do temporário inválido.
- Cancelamentos e falhas terminais continuam descartando dados parciais, inclusive para transferências enfileiradas canceladas depois de já terem gravado bytes no destino.
- A página pública `#/evolucao` do portal registra a versão 0.2.4.

### Segurança

- A retomada não confia apenas em offset ou tamanho: origem e destino relêem seus prefixos locais e validam o encadeamento SHA-256 dos chunks confirmados antes de compor o hash final da transferência.
- A escrita no destino continua usando arquivo temporário e promoção somente após verificação criptográfica; prefixos inválidos nunca são promovidos nem usados como base de continuação.
- Downloads pelo navegador verificam o SHA-256 final informado pelo agente antes de serem considerados concluídos; uploads só promovem o destino após conferência de tamanho e hash.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes unitários do encadeamento de retomada e do agente, teste de integração com agentes reais em websocket para upload/download de arquivo não vazio e arquivo vazio, continuação a partir de prefixo validado mesmo quando o restante da origem mudou, reinício completo após temporário corrompido, limpeza de temporário terminal na reconexão e reconciliação de reinício do servidor.
- `npm run test:admin` passou com 13/13 testes; `npm run build:admin` e `npm run build:portal` passaram com typecheck, permanecendo apenas o aviso existente de bundle grande no console administrativo.
- A navegação, confirmação recursiva, seleção Ctrl/Shift, cópia/exclusão em lote, progresso/cancelamento de exclusão e fluxos visuais de upload/download foram exercitados em navegador com API simulada, incluindo caminhos Windows/Linux.
- Contrato OpenAPI do servidor foi parseado como YAML válido com referências locais resolvidas.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.4 foram gerados. `dmc-server.exe -version` responde `0.2.4`; ambos os MSIs reportam `ProductVersion=0.2.4`; manifestos Ed25519 de atualização do servidor/agentes foram verificados criptograficamente e por tamanho/SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `6aa70cadba940f9ee785793628b8e4484d66449bb397edc8c7d34a247b77913e`, agente Windows `fc2b6db36dcf6b5c29c35a9ffa9a44b60cde496e5ae72ae03c20a3101d881e13`, agente Linux amd64 `4c7fa1ba4cf322b8f01de6130984c45fc0539703dffc5c7484bf3839b3007d5f`, agente Linux arm64 `f7bba7adb9980e627f7ca5533f7858ab6eb8d0a29a850d35324df4ce4aad6aa9`.
- O catálogo local de artefatos do portal foi exportado em `dist/portal-artifacts/` com quatro entradas 0.2.4; presença, versão, tamanho e SHA-256 de todos os arquivos referenciados foram conferidos, incluindo assinatura de atualização no artefato do servidor Windows; o pacote `dist/portal-artifacts-0.2.4.tar.gz` e seu SHA-256 foram gerados para publicação operacional.

### Limitações conhecidas

- Transferências navegador-agente dependem da conexão do navegador: cancelar, fechar a página ou reiniciar o servidor interrompe a operação, sem fila durável nem retomada parcial.
- A retomada parcial beneficia somente transferências agente-agente com ambos os agentes em 0.2.4 ou superior; cenários com agentes mais antigos continuam reiniciando do zero.
- A validação operacional em instalações Windows e Linux reais continua pendente no roadmap, especialmente permissões, caminhos longos, Unicode, symlinks e comportamento sob perda real de conectividade.

## [0.2.3] — 2026-12-14 — painel administrativo interno do portal

### Adicionado

- Painel administrativo interno mínimo em `#/admin`, separado da área do cliente e sem link público na vitrine, com autenticação própria da equipe Anducore, cookie `portal_internal_session`, sessões de oito horas, proteção CSRF existente e MFA TOTP obrigatório.
- Persistência PostgreSQL de usuários e sessões internas na migração `000005_internal_admin.sql`, com papéis `viewer` e `operator`; `viewer` consulta dados operacionais e somente `operator` pode revogar instalações.
- Pesquisa interna de contas e instalações por e-mail, nome, IDs, fingerprint, URL pública e versão informada do servidor, com detalhes de capacidade, licenças, assinaturas, pedidos e eventos/auditoria relacionados.
- Revogação administrativa interna de instalação com confirmação textual `REVOGAR`, motivo obrigatório, novo código TOTP de step-up mesmo em sessão já verificada, bloqueio de renovações futuras, marcação das licenças ativas como revogadas, notificação ao cliente e auditoria `admin.installation.revoked` com `actor_internal_user_id`.
- Bootstrap controlado do primeiro usuário interno somente quando `internal_users` está vazio, configurado por e-mail/nome e senha em arquivo protegido; o primeiro acesso exige configuração de MFA.
- Modos operacionais do binário `portal-api` para provisionar usuários internos adicionais com senha lida de arquivo e para desativar usuário revogando todas as sessões internas, com auditoria `admin.user.provisioned`/`admin.user.disabled`.
- Endpoints `/api/v1/admin/auth/*` e `/api/v1/admin/accounts|installations*` documentados no contrato OpenAPI do portal, atualizado para `0.1.32`.

### Alterado

- A auditoria comercial passa a distinguir ator de conta comercial de ator interno por `actor_internal_user_id`, permitindo atribuir ações administrativas sem confundir com ações do cliente.
- Docker Compose, `.env.example` e modelo Ansible passam a suportar o bootstrap temporário do primeiro usuário interno por Docker secret/arquivo protegido; exemplos operacionais foram alinhados à versão 0.2.3.
- Telas de autenticação do portal-web foram parametrizadas para reutilizar o fluxo de MFA na área interna sem compartilhar credenciais ou sessão da conta comercial.
- A página pública `#/evolucao` registra a versão 0.2.3.

### Segurança

- Cookies de cliente e de administração interna são independentes; uma sessão comercial autenticada não autoriza nenhum endpoint `/admin/*`.
- Usuários internos com MFA já habilitado precisam informar TOTP no login; sessões não verificadas não acessam dados operacionais.
- A revogação exige papel `operator`, step-up TOTP, motivo e confirmação explícita. Tentativas negadas por papel insuficiente ou step-up inválido também são auditadas.
- Senhas iniciais internas não são aceitas como argumento de linha de comando pelos fluxos documentados; criação usa Argon2id e arquivo protegido. A desativação por CLI revoga as sessões existentes do usuário.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo cobertura de exigência de MFA interno, isolamento do cookie de cliente, consulta por `viewer`, bloqueio de revogação para `viewer`, revogação por `operator` com step-up, bloqueio da renovação posterior e atribuição da auditoria ao usuário interno.
- `npm run typecheck` e `npm run build:portal` passaram.
- Contrato `contracts/openapi/portal-api-v1.yaml` parseado como YAML válido, com todas as referências locais resolvidas e os métodos administrativos esperados presentes.
- Implantação operacional na VPS Oracle concluída em 2026-12-14: backup pré-deploy `portal-20261214T153044Z.pgdump.age`, migração `000005_internal_admin.sql` aplicada, health interno/externo `0.2.3`, bundle público com a área interna, bootstrap `admin@anducore.com` como `operator`, login HTTPS e início de configuração MFA validados, segredo/configuração temporária de bootstrap removidos e rodada final do monitoramento com 15/15 verificações `ok`.

### Limitações conhecidas

- Esta versão altera portal-api/portal-web e a implantação do portal; servidor DMC e agentes não foram alterados, portanto não há novos instaladores nem manifestos de atualização de agentes/servidor.
- O painel ainda não possui gestão completa de usuários internos pela interface, reset self-service controlado de senha/MFA, pesquisa paginada, notas de suporte, reenvio de e-mails, reprocessamento de webhooks, ajustes comerciais ou métricas/antifraude agregados. Provisionamento adicional e desativação são feitos pelos modos operacionais documentados do binário.
- A restrição adicional por VPN/rede ou lista de origem permanece recomendada, mas não está implementada como controle próprio do portal nesta versão.
- Tokens JWS já emitidos continuam criptograficamente válidos até expirarem; a revogação bloqueia renovações e marca licenças ativas como revogadas no portal, com validade técnica máxima de sete dias para tokens já distribuídos.

## [0.2.2] — 2026-12-14 — responsividade móvel do console administrativo

### Alterado

- O shell administrativo foi adaptado para telas estreitas: a barra superior passa a identificar a seção atual de forma compacta, o menu móvel usa largura limitada à viewport, bloqueia a rolagem do fundo enquanto está aberto e recebe alvos de toque maiores.
- Campos, botões e ações operacionais passaram a usar altura mínima mais confortável ao toque; entradas de texto em telas estreitas usam fonte de 16 px para evitar zoom automático indesejado no iOS.
- Confirmações e prompts passaram a abrir como folha inferior em smartphones, com rolagem própria, respiro para a área segura inferior e botões empilhados em largura total.
- A lista de dispositivos reorganiza busca, ordenação e filtros sem overflow horizontal e permite que selos longos de status quebrem para uma linha própria nos cartões móveis.
- O histórico e os detalhes de implantação remota ganharam cartões móveis no lugar de tabelas estreitas; o formulário de alvos foi reorganizado em grade para host, sistema, porta e remoção.
- O explorador de arquivos ganhou listagem em cartões/linhas compactas em telas estreitas, navegação de pastas horizontalmente rolável e controles de caminho que não comprimem o campo principal.
- A área de trabalho do dispositivo e o terminal dedicado passaram a usar `dvh`, cabeçalhos mais compactos, retorno explícito à lista de dispositivos, recursos/guias roláveis horizontalmente e botões de conexão adequados ao toque.
- Endereços e textos longos sem espaço passaram a quebrar corretamente em licenciamento, implantação e outros fluxos operacionais.

### Validação

- `go vet ./...`, `go test ./...`, `npm run typecheck`, `npm run build:admin` e `npm run build:portal` passaram.
- Auditoria visual/automatizada em Chrome headless com emulação de viewport móvel de 360×740 px percorreu visão geral, dispositivos, área do dispositivo, terminal, códigos, implantação, licenciamento, auditoria, backup e configurações sem overflow horizontal do documento. O drawer de navegação e um prompt operacional foram capturados como folha inferior/menu móvel sem overflow; auditoria equivalente em 1280×800 px não apontou regressão de overflow no desktop; as páginas mais densas também foram verificadas em 320×700 px sem overflow horizontal do documento.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.2 foram gerados. `dmc-server.exe -version` responde `0.2.2`; os manifestos Ed25519 de atualização do servidor/agentes foram verificados criptograficamente e por tamanho/SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `9af615e27852050cb332516234da4ca3a8523a4148ab924aff4ca45eb2c3d198`, agente Windows `a381e25b69975628729924b750930120b531f7cc2543fa76e0eb03448a8d96e0`, agente Linux amd64 `c4e80de5f629b38a1ea5a7699fe3d6c925bfce18999c08e79ee79351b2ea8e53`, agente Linux arm64 `d10223ac9b6eb935ef86cd46ebe206e9a11f28ff36307a574e3745c1c71c449b`.

### Implantação operacional — 2026-12-14

- Os quatro artefatos 0.2.2 foram publicados no catálogo operacional da VPS Oracle por atualização no lugar: pacote transferido com SHA-256 `96f43f37eb575447bb71528def0eeebef90805146f8869f9575001db9e9759a9`, arquivos instalados como `root:10001` modo `0640`, presença/tamanho/hash conferidos antes da ativação e manifesto ativado por rename atômico. O catálogo anterior ficou preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.2-20261214T141356Z` e a leitura de `/artifacts/manifest.json` foi validada dentro do container `anducore-portal-api`.
- A seleção machine-to-machine foi validada com credencial temporária controlada, retornando `server-windows-x64-0-2-2` na versão 0.2.2 com tamanho e SHA-256 corretos. Um download integral do MSI do servidor pelo endpoint protegido/HTTPS público produziu SHA-256 `9af615e27852050cb332516234da4ca3a8523a4148ab924aff4ca45eb2c3d198` e tamanho `33071104` bytes. Após a atualização do portal, a seleção foi revalidada e um download protegido parcial retornou HTTP 206 com 1024 bytes; acesso sem credencial continuou retornando HTTP 401. A conta/instalação/credencial temporária e os arquivos baixados foram removidos.
- O portal de produção foi atualizado de 0.2.1 para 0.2.2 com a cópia `/opt/anducore-dmc` sincronizada para o commit `8727f31c7a726b745cdb70830cdba136c7edf7bf` (pacote fonte SHA-256 `b10522dcc3bfa148268c5d8be8400caa76fd7af8e56858b92bfb7a8fd2f08b7d`, backup em `/opt/anducore-dmc-backup-pre-0.2.2-20261214T141733Z`), Compose/Caddyfile/unidade systemd reinstalados, `PORTAL_VERSION=0.2.2` e imagens ARM64 construídas nativamente na VPS. Containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` ficaram ativos em `0.2.2` — os três com healthcheck ficaram saudáveis — enquanto o PostgreSQL permaneceu saudável e as migrações até `000004_billing.sql` continuam aplicadas.
- A subida executou backup imediato criptografado com sucesso (`portal-20261214T141904Z.pgdump.age`, 47236 bytes). HTTPS público respondeu HTTP 200 com verificação TLS válida, health interno/externo passou a responder `{"status":"ok","version":"0.2.2"}` e o bundle público passou a conter a entrada 0.2.2 da página `#/evolucao`. Logs recentes de `portal-api`/Caddy não apresentaram erros. A rodada manual posterior do monitoramento marcou todas as 15 verificações como `ok`; as mensagens de recuperação de containers/API externa/TLS foram enviadas porque a recriação intencional dos containers gerou os alertas transitórios já documentados.

### Limitações conhecidas

- Em recursos intencionalmente densos, como a barra de recursos da área do dispositivo e a navegação de pastas do explorador, a rolagem horizontal interna permanece por design; ela não gera rolagem horizontal da página inteira.
- O console continua otimizado para operação administrativa em desktop, mas os fluxos principais agora são utilizáveis para triagem e ações pontuais em smartphones.

## [0.2.1] — 2026-12-14 — correção de ativação inicial do beta

### Corrigido

- O build operacional do servidor Windows passa a embutir a chave pública Ed25519 do portal de licenciamento no executável, eliminando a exigência de configurar manualmente `license_public_key` antes da primeira ativação em instalações beta/produção. A âncora pública versionada fica em `tools/signing/license-portal-production-public-key.txt`; `DMC_BUILD_LICENSE_PUBLIC_KEY` permite build contra outro portal controlado, enquanto `license_public_key`/`DMC_LICENSE_PUBLIC_KEY` em runtime continuam tendo precedência para laboratório e desenvolvimento.
- O runbook Windows passa a documentar o desbloqueio das instalações 0.2.0 já afetadas: edição manual pontual do `dmc-server.json` com a chave pública operacional ou upgrade manual para o MSI 0.2.1.
- A página pública de evolução do portal registra a 0.2.1 como correção de ativação inicial.

### Validação

- `go vet ./apps/dmc-server/... ./packages/licensing` e `go test ./apps/dmc-server/... ./packages/licensing` passaram.
- O servidor foi compilado com `ldflags` contendo `main.licensePublicKey` e a presença da chave embutida foi conferida no binário resultante.
- O script `tools/build-windows-installers.ps1` passou por parse do PowerShell e a validação base64url/32 bytes da chave operacional foi exercitada.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.1 foram gerados. Os MSIs reportam `ProductVersion=0.2.1`; `dmc-server.exe -version` responde `0.2.1`; a chave pública operacional aparece uma única vez no executável do servidor. Os pacotes DEB apresentam contêiner `ar`/`2.0`, arquitetura correta, scripts maintainer/unit systemd sem CRLF e binário do agente com modo `0755`.
- Manifestos Ed25519 de atualização do servidor/agentes foram verificados criptograficamente com a chave pública de release e por tamanho/SHA-256 dos arquivos referenciados. SHA-256 finais: servidor Windows `1dd80cc1ae42bf91ec1d7ea7201ee1f5b0aba81d9b4a2e8a7204f363ba133ca6`, agente Windows `e085ca69485fba108997a0e02e16a3aa45a6e078a5b349d915abf40fb848d097`, agente Linux amd64 `88cf24a3df84cb5e2bce157ed3fc3d9656bd616f5d3bdf86ceff848285ef3734`, agente Linux arm64 `d2c73e24b16e843ab6141070fc1f1b49bd79aa2a792f10714c9f591e27ebaa0c`.

### Implantação operacional — 2026-12-14

- Os quatro artefatos 0.2.1 foram publicados no catálogo operacional da VPS Oracle por atualização no lugar: pacote transferido com SHA-256 `df28a35b7489e3f8d6f5af19aa208193513522c10e0111a89050be74f05b0233`, arquivos instalados como `root:10001` modo `0640`, presença/tamanho/hash conferidos antes da ativação e manifesto ativado por rename atômico. Backup anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.1-20261214T120807Z`.
- A seleção machine-to-machine foi validada com credencial temporária controlada, retornando `server-windows-x64-0-2-1` na versão 0.2.1 com tamanho e SHA-256 corretos. Um download integral do MSI do servidor pelo endpoint protegido/HTTPS público produziu SHA-256 `1dd80cc1ae42bf91ec1d7ea7201ee1f5b0aba81d9b4a2e8a7204f363ba133ca6` e tamanho `33079296` bytes; a credencial/instalação temporária e os arquivos baixados foram removidos. Após a atualização do portal, a seleção foi revalidada e um download protegido parcial retornou HTTP 206; acesso sem credencial continuou retornando HTTP 401.
- O portal de produção foi atualizado de 0.2.0 para 0.2.1 com a cópia `/opt/anducore-dmc` sincronizada para o commit `cd926b2822cc7272fb2209f9385be46e51039f71` (pacote fonte SHA-256 `75732d481b453cb713f9dd3dfc4f01eea82c1d27e781f494dd4f55f297cc0de3`, backup em `/opt/anducore-dmc-backup-pre-0.2.1-20261214T121713Z`), Compose/Caddyfile/unidade systemd reinstalados e imagens ARM64 construídas nativamente na VPS. Containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` ficaram ativos/saudáveis em `0.2.1`; as migrações até `000004_billing.sql` permanecem aplicadas e o backup imediato `portal-20261214T121849Z.pgdump.age` foi concluído com sucesso (47105 bytes).
- HTTPS público respondeu HTTP 200 com verificação TLS válida, health interno/externo passou a responder `{"status":"ok","version":"0.2.1"}`, a página `#/evolucao` passou a conter a versão 0.2.1 e logs recentes de `portal-api`/Caddy não apresentaram erros. A rodada manual posterior do monitoramento marcou todas as 14 verificações como `ok`; as mensagens de recuperação de containers/API externa/TLS foram enviadas porque a recriação intencional dos containers gerou os alertas transitórios já documentados.

### Limitações conhecidas

- Instaladores 0.2.0 já publicados continuam sem a chave embutida; instalações afetadas precisam do workaround documentado ou de upgrade manual pelo MSI 0.2.1, porque a autoatualização assistida depende de licenciamento ativo.
- A verificação continua usando uma única chave configurada/embutida por vez. Rotação por `kid` permanece como evolução arquitetural e precisa ser planejada antes de substituir a chave operacional de assinatura.

## [0.2.0] — 2026-12-13 — conta local, implantação e recuperação controlada

### Adicionado

- Área **Conta local** em Configurações para editar nome de exibição e e-mail do usuário autenticado, além de alterar a própria senha com confirmação da senha atual. A alteração preserva somente a sessão atual e revoga as demais sessões e navegadores confiáveis.
- Recuperação de senha na tela de login quando a entrega de e-mail do servidor está configurada: token aleatório de uso único com validade de 30 minutos, armazenamento somente como SHA-256, invalidação de tokens anteriores, resposta genérica antienumeração e revogação de sessões/navegadores confiáveis após a redefinição.
- Configuração de e-mail transacional do servidor DMC com modos `disabled`, `smtp` e `log` laboratorial, incluindo SMTP autenticado por usuário/senha ou arquivo de senha, porta e STARTTLS/TLS configuráveis.
- Downloads autenticados e auditados dos pacotes de agente já publicados no próprio servidor, pela página **Implantação remota**, com versão, plataforma/arquitetura, tamanho e SHA-256.
- Geração auditada de CMD Windows pré-configurado contendo um novo código de ativação controlado; o arquivo baixa o MSI do próprio servidor, valida SHA-256 e executa `msiexec` silencioso com as propriedades de autorregistro.
- Exibição controlada de códigos de ativação novos e ainda utilizáveis: o hash continua sendo o mecanismo de verificação do enrollment, enquanto uma cópia reversível separada é cifrada com XChaCha20-Poly1305; revelação exige administrador, senha atual, TOTP quando habilitado e registra auditoria sem o valor em claro.
- Arquitetura inicial de internacionalização da interface administrativa: textos novos passam por `t()`, catálogo inglês em `translations-en.ts`, idioma inicial detectado do navegador antes do login e preferência persistente por usuário após autenticação.

### Alterado

- Códigos criados pela interface, por implantação remota ou pela geração do CMD passam a receber cópia cifrada reversível; códigos criados antes da migração permanecem somente como hash e continuam irrecuperáveis.
- O campo e-mail do perfil local passou a ser opcional; a unicidade de e-mails no SQLite usa índice parcial para permitir múltiplas contas futuras sem e-mail sem abrir mão da unicidade dos endereços preenchidos.
- Contrato OpenAPI do servidor atualizado para 0.2.0 com endpoints de perfil, senha, recuperação, revelação de códigos, downloads administrativos de pacotes e CMD Windows.
- Documentação técnica, de produto, roadmap e runbooks Windows/Linux/backend atualizados com SMTP, recuperação, downloads locais, CMD e limitações de códigos legados.

### Segurança

- Tokens de recuperação nunca são persistidos em claro, expiram em 30 minutos, têm uso único, invalidam tokens anteriores e usam resposta pública genérica para não revelar existência de contas.
- A conclusão da recuperação revoga todas as sessões e navegadores confiáveis; a alteração voluntária de senha preserva apenas a sessão atual.
- A revelação de código nunca coloca o segredo em URL, logs, telemetria ou metadados de auditoria. O CMD gerado é marcado como `Cache-Control: private, no-store` e deve ser tratado como material sensível por conter código de ativação em claro.
- Downloads operacionais de pacotes pelo console exigem sessão de administrador e são auditados. O endpoint público de atualização usado pelos agentes permanece separado e continua protegido por manifesto Ed25519, hash e tamanho validados pelo agente.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo cobertura de perfil/e-mail opcional, alteração de senha com revogação seletiva, recuperação com captura de e-mail/token, indisponibilidade sem SMTP, revelação com step-up/MFA, geração de CMD e exigência de autenticação/auditoria no download administrativo de pacote. O comando PowerShell interno do CMD gerado teve sintaxe validada pelo parser do PowerShell e quoting compatível com batch verificado em teste.
- Typecheck e build de produção do admin-web passaram; os textos introduzidos nos novos fluxos possuem entradas no catálogo inglês.
- Contrato OpenAPI 0.2.0 parseado como YAML válido e com todas as referências locais resolvidas.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.2.0 gerados; manifestos Ed25519 de atualização do servidor/agentes verificados criptograficamente e exportação local `dist/portal-artifacts/` conferida por hash/tamanho dos quatro artefatos publicáveis. SHA-256 finais: servidor Windows `10b0763154675a4ba94f0d961080d92fb8e66bc251d3b79ca8f5ff20e376319a`, agente Windows `adaafdb0f5ebf3cb0ed0ac46765c028cfe2e844358a350356a00297a40bb1778`, agente Linux amd64 `77284795e6bbd589802f782a58f1e0d08f6fb152e84093d1818fd5c5714e8af0`, agente Linux arm64 `54ce29446f4b9bc58a02f8fbb3003e2214bee100329084be8bf93a7103272b37`.

### Implantação operacional posterior — 2026-12-14

- Os quatro artefatos 0.2.0 foram publicados no catálogo operacional da VPS Oracle por atualização no lugar: pacote transferido com SHA-256 `eb9f35b0d11c91fd39dda69dffe0fd0f1717d2461ed6bc5bf616b8a07501a7a4`, arquivos instalados como `root:10001` modo `0640`, presença/tamanho/hash conferidos antes da ativação e manifesto ativado por rename atômico. Backup anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.2.0-20261214T091424Z`.
- O container `anducore-portal-api` confirmou leitura do manifesto e dos quatro artefatos; a seleção machine-to-machine foi validada com credencial temporária controlada, retornando `server-windows-x64-0-2-0` na versão 0.2.0 com tamanho e SHA-256 corretos. Um download integral do MSI do servidor pelo endpoint protegido/HTTPS público produziu SHA-256 `10b0763154675a4ba94f0d961080d92fb8e66bc251d3b79ca8f5ff20e376319a` e tamanho `33071104` bytes; a credencial/instalação temporária e o arquivo baixado foram removidos em seguida. Após a atualização do portal, a seleção e um download parcial protegido foram revalidados, e acesso sem credencial continuou retornando HTTP 401.
- O portal de produção foi atualizado de 0.1.31 para 0.2.0 com a cópia `/opt/anducore-dmc` sincronizada para o commit `ae85541900627eeefa3d05e67525e9db7763106c` (backup em `/opt/anducore-dmc-backup-pre-0.2.0-20261214T091835Z`), Compose/Caddyfile/unidade systemd reinstalados e imagens ARM64 construídas nativamente na VPS. Containers `portal-api`, `portal-web`, `portal-backup` e `portal-monitor` ficaram ativos/saudáveis em `0.2.0`; migrações até `000004_billing.sql` estão aplicadas, o backup imediato `portal-20261214T092046Z.pgdump.age` foi concluído com sucesso e a rodada manual posterior do monitoramento marcou todas as verificações como `ok`.
- HTTPS público respondeu HTTP 200 com verificação TLS válida, health externo passou a responder `{"status":"ok","version":"0.2.0"}`, a página `#/evolucao` exibiu a versão 0.2.0 no topo em navegador e logs recentes de `portal-api`/Caddy não apresentaram erros.

### Limitações conhecidas

- A recuperação por e-mail depende de SMTP confiável configurado no servidor; sem essa configuração a interface não simula envio e orienta recuperação administrativa.
- A recuperação de senha não substitui recuperação de MFA: se o segundo fator também for perdido, ainda será necessário procedimento administrativo/operacional.
- Códigos de ativação anteriores à 0.2.0 não possuem cópia reversível e não podem ser exibidos retroativamente.
- A chave operacional das cópias cifradas fica mantida no estado local do servidor e incluída nos backups criptografados; separação em armazenamento de segredos/HSM continua sendo endurecimento futuro e não substitui controle de acesso ao banco e aos backups.
- A cobertura de tradução permanece progressiva. A estrutura atual usa mensagens em português como identificadores iniciais; a migração completa para fonte/fallback integralmente em inglês continua registrada como evolução de arquitetura.
- O painel administrativo interno do portal comercial continua pendente e obrigatório antes de abertura pública ampla; o adiamento é aceito apenas para o beta fechado.

## [0.1.44] — 2026-12-13 — inventário, navegação e proteção operacional

### Adicionado

- Campos estruturados `ipv4_addresses` e `ipv6_addresses` no inventário Protobuf e no contrato OpenAPI de interfaces de rede, preservando `addresses` para compatibilidade com agentes e consumidores anteriores.
- Separação visual de endereços IPv4 e IPv6 por interface no monitoramento do dispositivo, com fallback de classificação para inventários legados que tenham apenas a lista combinada.
- Componentes próprios de confirmação e entrada simples na interface administrativa, com foco inicial, ciclo de foco por teclado, Escape, rótulos acessíveis e composição visual do tema.
- DACL explícita do serviço Windows `DMCAgent` no MSI: `SYSTEM` mantém controle operacional, administradores mantêm controle completo e usuários interativos não administradores ficam restritos a consulta/interrogação, sem iniciar, parar, pausar, alterar configuração ou alterar a ACL do serviço.
- Monitoramento de capacidade do portal no serviço `portal-monitor`: uso médio de CPU da VPS entre rodadas, memória efetivamente usada, tamanho/crescimento do PostgreSQL e contagem de conexões, além das verificações já existentes de containers, disco, TLS, backup, erros e integridade de segredos.
- Histórico persistente de amostras de CPU, memória, disco e tamanho do banco no volume `monitor-status`, com médias móveis antecipadas para CPU/memória, taxa de crescimento do PostgreSQL e projeção linear de esgotamento de disco antes do limite crítico; alertas continuam usando o canal de e-mail/webhook por transição de estado.

### Alterado

- Inventário Windows passa a corrigir produtos reportados pelo registro como “Windows 10” em builds `22000+` para “Windows 11” antes de compor edição, versão de exibição e build.
- Rótulos de sistema operacional na lista de dispositivos e no monitoramento foram normalizados para evitar prefixo redundante de plataforma e incluir arquitetura onde a lista já a exibia.
- Os cartões **Online** e **Aguardando autorização** da Visão Geral passaram a abrir a lista de dispositivos com o filtro correspondente aplicado; o cartão de total continua abrindo a lista completa.
- Indicadores de status passaram a usar pills com fundo/borda e texto mais legíveis, mantendo significado textual e não dependendo apenas de cor.
- Fluxos de atualização/remoção de dispositivos, extensão/revogação de códigos, operações de arquivos e atualização do servidor deixaram de usar `confirm`/`prompt` nativos do navegador.
- A validação/permissão do serviço Linux foi documentada: unidade systemd de sistema exige autenticação administrativa pelo polkit para controle por usuários não privilegiados, com unit `root:root` modo `0644`, `/etc/dmc` modo `700`, configuração modo `600` e área de atualizações modo `700`.
- O Compose operacional do portal passou a expor limites configuráveis `MONITOR_*` para CPU, memória, tendências e conexões do PostgreSQL, com valores documentados no `.env.example`.
- Roadmap, documentação de produto/técnica, runbooks operacionais e página pública de evolução foram atualizados para refletir os itens concluídos.

### Validação

- `go vet ./...` e `go test ./...` passaram, incluindo testes de normalização de Windows 11 por build e classificação/separação de endereços IPv4/IPv6.
- Typecheck e build de produção do admin-web e do portal-web passaram; a busca final na interface administrativa não encontrou usos de `window.alert`, `window.confirm` ou `window.prompt`.
- Contrato OpenAPI 0.1.44 foi parseado como YAML válido e teve todas as referências locais resolvidas; o binding Go Protobuf foi regenerado com `protoc`.
- O script ampliado `portal-monitor` passou por validação de sintaxe POSIX com `dash -n`, parse YAML do Compose, arnês das funções de tendência com séries artificiais de CPU/disco/PostgreSQL e execução instrumentada com comandos externos simulados, exercitando duas rodadas, persistência de amostras, transições de estado e geração de `last-run.json`.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.1.44 foram gerados. A tabela `MsiLockPermissionsEx` do MSI do agente foi inspecionada no artefato final e contém a SDDL esperada; a SDDL também foi validada pelo parser de descritores do .NET.
- Pacotes DEB amd64/arm64 foram inspecionados e apresentaram estrutura `debian-binary`, `control.tar.gz` e `data.tar.gz` válidas, scripts/unit/exemplo em LF e binário `0755`.
- Manifestos Ed25519 de atualização do servidor e dos agentes Windows/Linux foram verificados criptograficamente e conferem SHA-256/tamanho dos pacotes. Exportação local `dist/portal-artifacts/` validada por hash/tamanho dos quatro artefatos publicáveis. SHA-256 finais: servidor Windows `b3d51e40f222e7c404a14e0898436da3484eae8b3e6536d79f574b17459d9d80`, agente Windows `f09060a717960276d8bad4eccaf2d7db4c378c3b864d9dc1354a2f68d0ad3ff2`, agente Linux amd64 `bff625019f33d16e05794f00248185afddbfcd4396a99a355a9181919aa92e9f`, agente Linux arm64 `a272b157066d92a94f0fb89dba85048f9fe7d215db571b80ad04a589623dc32f`.

### Limitações conhecidas

- As permissões de serviço reduzem interferência de usuários comuns, mas não são proteção contra administrador local/root, que sempre pode reconfigurar ou remover o agente.
- A correção de Windows 11 depende do padrão conhecido do registro Windows que reporta produtos de builds `22000+` como “Windows 10”; edições que já reportem outro nome são preservadas.
- As tendências do portal passam por aquecimento mínimo de 8 amostras com cobertura temporal configurada (2h para CPU, 6h para memória e 24h para disco/PostgreSQL nos padrões); o serviço `portal-monitor` foi recriado na VPS e as primeiras rodadas/alertas controlados foram validados em produção.
- A exportação de artefatos da 0.1.44 foi validada localmente e depois publicada no catálogo operacional da VPS, com seleção machine-to-machine, hash/tamanho e download real validados.

## [0.1.43] — 2026-12-13 — cópia recursiva persistente de pastas

### Adicionado

- Tabelas `file_copy_jobs` e `file_copy_items` no banco do servidor para representar trabalhos recursivos e seu estado por diretório/arquivo, com ligação das transferências filhas por `copy_job_id`.
- Endpoints administrativos `/file-copy-jobs` para criar, listar, consultar e cancelar cópias recursivas persistentes.
- Expansão recursiva executada no servidor DMC: listagens progressivas da origem, criação de diretórios no destino, enfileiramento individual de arquivos descobertos e aguardo por agentes aprovados offline.
- Contadores agregados de diretórios, arquivos, entradas ignoradas, itens ativos/cancelados/falhos e bytes totais/transferidos para acompanhamento do trabalho inteiro.
- Cancelamento de cópia recursiva com interrupção de expansões pendentes e cancelamento das transferências filhas enfileiradas ou em execução.
- Reconciliação de expansões interrompidas por reinício do servidor, retomando a descoberta de diretórios pendentes sem depender do navegador.
- Validação de nomes de entradas contra o sistema de destino: nomes que seriam interpretados como separadores/caminhos inválidos no destino são ignorados e contabilizados em vez de permitir escape da árvore de destino em cópias multiplataforma; entradas distintas que colidirem por maiúsculas/minúsculas em destino Windows também são ignoradas em vez de mesclar ou substituir dados implicitamente.

### Alterado

- O explorador de arquivos deixou de percorrer recursivamente a árvore no navegador; arrastar/soltar pastas ou usar as setas agora cria um trabalho persistente no servidor e passa a exibir uma seção de acompanhamento agregado de cópias de pastas.
- A limitação operacional de perda de arquivos ainda não descobertos ao fechar a guia foi removida; a página pode ser fechada sem interromper expansão, fila ou execução.
- Transferências individuais criadas por uma cópia recursiva passam a expor `copy_job_id` e continuam usando a fila persistente, histórico, limites de concorrência e política de nova tentativa do início do arquivo.
- Eventos de auditoria de listagem, criação de diretório, transferência filha e finalização da cópia passam a carregar `copy_job_id` quando pertencem a um trabalho recursivo, permitindo correlacionar a operação completa.
- A mensagem dos agentes para origem que não seja arquivo regular foi atualizada, removendo a afirmação obsoleta de que cópia recursiva ainda não existia.
- Contrato OpenAPI, especificação técnica, página pública de evolução e documentação operacional foram atualizados para a versão 0.1.43; a hierarquia final dos schemas `RemoteDeployment`, `RemoteDeploymentTarget` e `AuditEvent` também foi corrigida para que todas as referências locais do contrato sejam resolvidas.

### Validação

- Suíte Go completa e `go vet ./...` passaram, incluindo cópia recursiva persistente ponta a ponta entre dois agentes de teste, enfileiramento com dispositivos offline, cancelamento do trabalho inteiro, reconciliação, validação de caminhos com segmentos `..`, compatibilidade de nomes com o destino e colisões case-insensitive em Windows.
- Typecheck/build de produção do admin-web e do portal-web passaram; o contrato OpenAPI 0.1.43 foi parseado e teve todas as referências locais resolvidas.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.1.43 foram regenerados a partir do código final; manifestos Ed25519 de atualização, SHA-256 e tamanhos dos quatro artefatos foram verificados. Exportação `dist/portal-artifacts/` validada por hash/tamanho dos quatro artefatos publicáveis. SHA-256 finais: servidor Windows `cbabbb702457a02eeda0814ad56f1a6a2e615c15121d20dd3c07e20bb6fd399a`, agente Windows `bc6e1df3240509e75055f3cc6e2119f5faefaad543ad270395e8ae88ad711d70`, agente Linux amd64 `839fc5ae2beba86046304be36cafb0a5bc87473e7d3ce17b4dea60af847b228e`, agente Linux arm64 `02c3e636cc12f408c4d6af5bfba9bfc2bf5c9fca0ec95886e93cb1e67bce7b30`.
- Os quatro artefatos 0.1.43 foram publicados no catálogo operacional da VPS Oracle por atualização no lugar: pacote transferido com SHA-256 `2b1da72735af7ba8180a5f6940beb370eff198f38226d5afc30484a7236e154b`, arquivos conferidos por presença/tamanho/hash antes da ativação, manifesto ativado por rename atômico e nenhuma reinicialização/indisponibilidade intencional do portal-api. Backup anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.43-20261213T223329Z`.
- O container `anducore-portal-api` confirmou leitura do manifesto e dos quatro artefatos; a seleção machine-to-machine foi validada com credencial temporária controlada, retornando `server-windows-x64-0-1-43` na versão 0.1.43 com schema `dmc.server.update/v1`, assinatura, tamanho e SHA-256 corretos. Um download integral do MSI do servidor pelo endpoint protegido/HTTPS público produziu SHA-256 `cbabbb702457a02eeda0814ad56f1a6a2e615c15121d20dd3c07e20bb6fd399a` e tamanho `32940032` bytes; a credencial/instalação temporária e o arquivo baixado foram removidos em seguida. Health externo permaneceu HTTP 200, acesso sem credencial continuou rejeitado com HTTP 401 e os serviços do portal permaneceram saudáveis, sem erros recentes do portal-api.

### Limitações conhecidas

- Não há retomada de bytes já transmitidos: transferências interrompidas reiniciam do byte zero, preservando a garantia de que destino final só aparece após hash/tamanho completos.
- Symlinks continuam identificados, mas ignorados e contabilizados durante a cópia recursiva para evitar ciclos e escape acidental da árvore de origem.
- A expansão recursiva permanece limitada a 32 níveis e 5000 entradas por listagem de diretório; pausa, limite de banda, upload/download direto do navegador, restrições por caminho/RBAC granular e consentimento local continuam pendentes.

## [0.1.42] — 2026-12-13 — fila persistente e histórico durável de transferências

### Adicionado

- Tabela `file_transfers` no banco do servidor para registrar cada transferência individual desde a criação, incluindo origem/destino, caminhos, substituição, estado, etapa, progresso, hash final, solicitante, timestamps e solicitação de cancelamento.
- Fila persistente de transferências: novas cópias entram primeiro como `queued`; dispositivos aprovados podem estar offline no pedido e a execução começa automaticamente quando ambos estiverem online e dentro dos limites de concorrência.
- Histórico durável consultável pela interface e pela API após conclusão, falha ou cancelamento, com limite simples de 100 itens por padrão e máximo de 500 por consulta.
- Cancelamento de transferências ainda enfileiradas, além do cancelamento já existente de transferências em execução.
- Reconciliação operacional de interrupções: desconexão de agente ou reinício do servidor recoloca a transferência na fila para nova tentativa; cancelamentos solicitados antes de um reinício são preservados como cancelados.
- Identificador interno de tentativa por execução, separado do identificador persistente da transferência, evitando contaminação entre tentativas repetidas e descartando arquivos temporários anteriores nos agentes.

### Alterado

- Transferências excedentes aos limites de concorrência deixam de ser rejeitadas imediatamente e passam a aguardar na fila persistente.
- O escalonamento evita bloqueio por itens antigos cujos dispositivos continuam offline e usa transições condicionais no banco para que cancelamento concorrente com desconexão/reinício não deixe a transferência presa na fila.
- O progresso persistido é atualizado de forma controlada durante a execução para evitar escrita excessiva no SQLite a cada chunk de 256 KiB; o resultado final continua persistido imediatamente.
- O explorador de arquivos passa a acompanhar `queued` e `running` como estados ativos, permitir cancelamento em ambos e manter o histórico visível após a conclusão.
- Contrato OpenAPI, especificação técnica, runbook Windows, página pública de evolução e testes automatizados foram atualizados.

### Validação

- Suíte Go completa e `go vet ./...` passaram, incluindo pipeline real entre dois agentes de teste, transferência criada offline e iniciada quando os agentes conectaram, enfileiramento de excesso de concorrência, cancelamento/histórico persistente, reconciliação de transferências interrompidas por reinício e preservação de cancelamento concorrente com interrupção.
- Typecheck/build de produção do admin-web e do portal-web passaram; o contrato OpenAPI foi parseado como YAML válido na versão 0.1.42.
- Instaladores Windows e pacotes DEB Linux amd64/arm64 0.1.42 foram gerados; manifestos Ed25519 de atualização, SHA-256 e tamanhos dos quatro artefatos foram verificados. Exportação `dist/portal-artifacts/` validada por hash/tamanho dos quatro artefatos publicáveis.

### Limitações conhecidas

- Não há retomada de bytes já transmitidos: transferências interrompidas reiniciam do byte zero, preservando a garantia de que destino final só aparece após hash/tamanho completos.
- A expansão da árvore em cópias recursivas continua orquestrada pela interface; somente arquivos já submetidos entram na fila persistente.
- Pausa, limite de banda, upload/download direto do navegador, restrições por caminho/RBAC granular e consentimento local continuam pendentes.

## [0.1.41] — 2026-12-13 — atualização remota assinada de agentes Linux

### Adicionado

- Receptor de atualização remota no agente Linux `amd64`/`arm64`: validação de plataforma/arquitetura, anti-rollback, assinatura Ed25519, SHA-256, tamanho e origem do pacote antes da instalação.
- Aplicação desacoplada do DEB por unidade transient do systemd (`systemd-run`), necessária porque o próprio `dpkg`/`postinst` interrompe e reinicia o serviço do agente; logs em `/var/lib/dmc-agent/updates/apply-agent-update.log` e tentativa de recuperação do serviço anterior em falha.
- Campo `os_arch` no enrollment e no handshake Protobuf dos agentes, persistido pelo servidor na migração `000009_device_os_arch.sql`; agentes Windows/Linux usam fallback pela arquitetura de compilação quando necessário.
- Distribuição de atualizações de agentes por sistema operacional e arquitetura no servidor: `updates/windows/x64/`, `updates/linux/amd64/` e `updates/linux/arm64/`, endpoint de download por plataforma, seleção automática do pacote correto e versão mínima Linux 0.1.41 para o fluxo remoto.
- DEBs Linux `amd64`/`arm64` e manifestos Ed25519 embutidos no MSI do servidor; o instalador passa a distribuir os pacotes necessários à implantação remota e à atualização de agentes sem cópia manual inicial.
- Exportação dos quatro artefatos da versão para o portal (servidor Windows, agente Windows, agente Linux amd64 e agente Linux arm64) com metadados de atualização remota Linux documentados.

### Alterado

- O botão manual de atualização por dispositivo e a opção global de atualização automática passaram a considerar Linux além de Windows, usando arquitetura normalizada (`x86_64`/`x64` → `amd64`, `aarch64` → `arm64`).
- A implantação remota SSH passou a preservar `/etc/dmc/dmc-agent.json` existente em vez de sobrescrevê-lo, permitindo migrar agentes Linux antigos sem apagar `device_id`, chave privada ou aprovação.
- O empacotamento DEB passou a normalizar scripts de mantenedor, unit systemd e exemplo de configuração para LF mesmo quando o checkout/build em Windows usa CRLF, evitando falha do `postinst` no alvo Linux.
- Documentação técnica, runbooks, portal público de evolução e contratos OpenAPI/Protobuf foram atualizados para o fluxo multiplataforma.

### Validação

- Testes Go completos, testes específicos de atualização/implantação Linux, typecheck/build do admin-web e portal-web, inspeção dos DEBs e verificação das assinaturas Ed25519 dos manifestos passaram.
- Validação operacional real em VM Ubuntu amd64 (`192.168.68.59`) contra servidor DMC Windows 0.1.41: implantação remota SSH concluída, dispositivo aprovado, arquitetura `amd64` persistida, inventário/métricas, comando remoto Bash, terminal PTY interativo e listagem de arquivos confirmados.
- Atualização remota validada ponta a ponta usando um pacote temporário 0.1.42 exclusivamente de laboratório: o fluxo manual e o fluxo automático aplicaram a atualização a partir de 0.1.41 com `dpkg_exit_code=0`, serviço `active`/`enabled` e reconexão do mesmo `device_id`, sem duplicar dispositivo. A VM e o servidor foram restaurados ao estado final 0.1.41 após o teste.
- O servidor DMC do laboratório foi atualizado de 0.1.40 para 0.1.41 pela autoatualização assistida do portal, exercitando também a continuidade da chave Ed25519 embutida.

### Publicação operacional — 2026-12-13

- Os artefatos 0.1.41 foram rebuildados após a correção de CRLF e republicados no catálogo operacional da VPS Oracle. SHA-256 finais: servidor Windows `dc8c455510d3af09e7f1687d9c3c65585e6041eb5de5aed9c9d13562162c7119`, agente Windows `129e92a18c8a9c360a5a757a272a82896f9f6646ab0bccde77c1f19449582811`, agente Linux amd64 `690824ed9da90b925561c1f22f33a1066f277f08077d34d96010c63de0c6afa3`, agente Linux arm64 `b302e40184e6086f4e23d2e01a94ab34089488e60d90d323ad287d0592569d93`.
- A transferência do pacote de artefatos teve SHA-256 conferido (`f1ce411b3603fee110593dcad6605613b68e781985574d597a57ed770db89a68`); os quatro artefatos foram validados por presença, tamanho e hash antes e depois da ativação do manifesto, e o container `portal-api` confirmou leitura do catálogo. Backup anterior preservado em `/opt/anducore-portal/artifacts-backup-republish-0.1.41-20261213T193719Z`.
- A seleção machine-to-machine usada pela autoatualização do servidor foi revalidada pelo próprio servidor DMC, retornando estado `current` na versão 0.1.41. Por decisão operacional do responsável, a correção foi republicada sob a mesma versão 0.1.41; essa exceção fica registrada e não substitui a regra normal de não alterar artefatos já versionados.

### Limitações conhecidas

- Agentes Linux anteriores a 0.1.41 não possuem receptor de atualização e precisam ser migrados uma vez por DEB manual ou implantação remota SSH.
- Não há repositório APT assinado, rollout faseado, anéis, agendamento ou rollback automático garantido para falha parcial de instalação.
- O cliente SSH da implantação remota ainda aceita qualquer host key nesta etapa; uso recomendado somente em redes controladas até a verificação estrita ser implementada.

## [Operacional] — 2026-12-13 — controles compensatórios da chave de licenciamento e decisão de KMS/HSM

### Decisão registrada

- O responsável decidiu formalmente adiar a exigência de KMS/HSM durante o beta fechado: a chave privada de licenciamento permanece em arquivo protegido na VPS com controles compensatórios documentados. A migração para solução robusta é obrigatória antes da versão oficial final em produção. Registrado no item 16.1.1 de `docs/portal/portal-comercial.md` com a nota técnica de que o AWS KMS não suporta Ed25519, condicionando a decisão de arquitetura futura.

### Adicionado

- Verificação de integridade dos segredos no `portal-monitor` (nona verificação): SHA-256, modo e dono de todos os arquivos de `secrets/` comparados a cada 15 minutos contra linha de base persistida, com alerta na divergência e procedimento documentado de renovação após rotações intencionais.
- Cópia offline da chave privada de licenciamento em custódia do operador, com integridade confirmada por SHA-256 — elimina o ponto único de falha de recuperação da capacidade de assinar licenças.
- Seção 6.11.4 do runbook documentando todos os controles compensatórios verificados: permissões `root:10001` modo 640, SSH exclusivamente por chave pública sem senha, criptografia de volume em repouso da OCI, monitoramento de integridade, cópia offline e blast radius limitado pela validade técnica curta dos tokens.
- Compromisso formal de saída do beta documentado, com as alternativas de migração já avaliadas (YubiHSM 2/Ed25519 nativo, mudança de esquema para curva NIST com KMS cloud ou equivalente).

### Validação

- Detecção de divergência testada em estado isolado: alteração simulada na linha de base gerou transição para falha na verificação de segredos; estado de produção permanece íntegro com as 9 verificações passando.
- Fechamento da porta 8081 confirmado externamente a partir da VPS após o operador remover a regra de port forwarding do roteador — item de higiene do ambiente integralmente concluído.
- Com este marco, todos os bloqueadores do beta externo da seção 16.1 estão resolvidos ou formalmente adiados com decisão documentada do responsável.

## [Operacional] — 2026-12-13 — provisionamento reproduzível Ansible e higiene do endpoint legado

### Adicionado

- Provisionamento reproduzível da VPS do portal em `infra/portal/ansible/`: playbook idempotente que converge Ubuntu 24.04 Oracle Cloud ao estado operacional — pacotes base, repositório Docker oficial (com correção de arquitetura arm64/aarch64 e fonte autoritativa), plugin Compose, grupo docker, iptables com exceções Oracle validadas por `iptables-restore --test`, diretórios, sincronização rsync do repositório a partir do nó de controle, compose/Caddyfile/unidade systemd, verificação de segredos com falha orientativa e subida dos serviços com espera de health.
- Modelo de segredos com Ansible Vault (`group_vars/all/vault.yml.example`): `.env` e segredos nunca são sobrescritos nem versionados; o playbook falha com orientação de restauração quando segredos obrigatórios estão ausentes.
- Documentação completa na nova seção 6.11.3 de `docs/runbooks/portal-api-desenvolvimento.md`, incluindo os poucos passos manuais documentados restantes (VPS/regras OCI, SSH inicial, restauração de segredos/banco e artefatos).

### Validação

- Execução real na VPS de produção em 2026-12-13: convergência completa com health do portal-api 200 sem indisponibilidade; segunda execução com `changed=0, failed=0` comprovando idempotência. Mecanismo rsync+sudo da sincronização do repositório validado; HTTPS externo confirmado após restart do netfilter-persistent.
- O processo revelou e corrigiu dois desvios reais: fonte apt do Docker duplicada por divergência de keyring (`docker.gpg` legado vs `docker.asc`) e nomenclatura de arquitetura incompatível — o playbook agora grava a fonte de forma autoritativa.
- Reconstrução bare-metal em VPS descartável permanece como exercício opcional recomendado antes do beta.

### Higiene do endpoint laboratorial legado

- Verificado em 2026-12-13: VM de laboratório desligada, DNS `portal.anducore.com` resolvendo exclusivamente para a VPS Oracle e teste externo originado da VPS confirmando que o IP residencial não responde nas portas 8081/80 — nenhuma exposição ativa.
- Pendência operacional registrada no runbook: remover a regra de port forwarding TCP 8081 do roteador doméstico (só o operador tem acesso) e desabilitar o `anducore-portal.service` caso a VM seja ligada novamente.

## [Operacional] — 2026-12-13 — monitoramento operacional e alertas do portal

### Adicionado

- Serviço `portal-monitor` no Compose do portal (imagem `anducore/portal-monitor`, fontes em `infra/portal/monitoring/`): rodada de verificações na inicialização e a cada 15 minutos cobrindo o requisito 16.1.3 — saúde dos containers via socket Docker, health interno e externo HTTPS da aplicação, `SELECT 1` real no PostgreSQL, espaço em disco (mínimo 2 GB livres / máximo 85% de uso), validade e expiração do certificado TLS com alerta abaixo de 14 dias, frescor do último backup bem-sucedido (26 horas) e varredura de erros `"level":"ERROR"` nos logs do portal-api (falhas de e-mail, webhooks Paddle e billing) com as primeiras mensagens no alerta.
- Alertas por transição de estado persistente: e-mail/webhook somente na entrada em falha, mensagem de recuperação ao normalizar e lembretes limitados a um a cada 6 horas por verificação, evitando silêncio e spam. Estado consolidado por rodada em `/monitor-status/last-run.json` e healthcheck do container por frescor das rodadas.
- Documentação completa na nova seção 6.11.2 de `docs/runbooks/portal-api-desenvolvimento.md`.

### Validação

- Primeira rodada real na VPS Oracle em 2026-12-13 com as 8 verificações passando: containers, api-interna, api-externa, postgres, disco, tls, backup e erros-aplicacao.
- Falha simulada de endpoint externo em estado isolado de teste gerou transição para falha e e-mail real de alerta entregue pelo Titan, validando a cadeia completa detecção→alerta.
- Varredura de logs confirmada funcional dentro do container (acesso ao socket Docker); as demais verificações exerceram os caminhos reais de produção.
- Com este avanço somado ao de backups, restam como bloqueadores de beta da seção 16.1 de `docs/portal/portal-comercial.md` apenas KMS/HSM da chave de licenciamento, provisionamento reproduzível Ansible e a higiene do endpoint laboratorial legado.

## [Operacional] — 2026-12-13 — backups automatizados criptografados do portal

### Adicionado

- Serviço `portal-backup` no Compose do portal (imagem `anducore/portal-backup`, fontes em `infra/portal/backups/`): backup do PostgreSQL por `pg_dump` customizado executado na inicialização e no início de cada hora UTC, com a execução das 00:00 UTC tratada como backup diário.
- Criptografia imediata dos dumps com age usando somente chave pública no servidor (`/opt/anducore-portal/secrets/backup-age-public-key`); a chave privada (formato híbrido pós-quântico do age ≥ 1.3) existe apenas na estação do operador e nunca fica em repouso na VPS.
- Retenção local reconciliada a cada execução: horários por 48 horas e diários por 31 dias em `/opt/anducore-portal/backups/hourly/` e `daily/`.
- Cópia externa do backup diário por **e-mail criptografado** (`BACKUP_EMAIL_COPY_TO`, canal adotado para a fase beta): anexo MIME/base64 enviado via SMTP Titan com limite de tamanho de 15 MB que, ao ser superado, falha com alerta exigindo a migração para object storage. O canal definitivo de produção via rclone (`BACKUP_RCLONE_REMOTE`, configuração por arquivo protegido, `--immutable` e reconciliação de retenção externa) está implementado e com mecânica validada, aguardando a contratação de armazenamento pelo operador.
- Monitoramento de falhas: status JSON por execução em `/backup-status/last-backup.json`, healthcheck do container não saudável após 26 horas sem sucesso e alerta operacional por e-mail SMTP (canal Titan validado com envio real) e/ou webhook configurável.
- `restore.sh` de restauração assistida com confirmação `RESTAURAR`, recriação do banco de destino, verificação estrutural do dump e lembrete de remoção da chave privada.
- Documentação completa de operação, restauração, inventário de segredos e configuração da cópia externa na seção 6.11.1 de `docs/runbooks/portal-api-desenvolvimento.md`.

### Validação

- Primeira execução real na VPS Oracle em 2026-12-13: backup imediato e backup agendado das 17:00 UTC gerados criptografados (45 KiB) com status `success`.
- Teste de restauração funcional: backup real restaurado em banco `portal_restore_test` com as 11 tabelas do schema público e contagens de linhas idênticas à produção em todas elas; banco de teste e chave privada temporária removidos em seguida.
- Roundtrip de criptografia age validado dentro do container; canal de alerta por e-mail validado com envio real para `support@anducore.com`; healthcheck do container reportando `healthy`. A cópia externa por e-mail foi validada com mensagem real aceita pelo Titan e integridade do anexo confirmada por decodificação base64 e comparação de SHA-256 com o backup original.
- Este avanço cobre o bloqueador 2 da seção 16.1 de `docs/portal/portal-comercial.md` para a fase beta (backup horário, cópia externa criptografada diária por e-mail, retenção > 30 dias, monitoramento de falhas e evidência de restauração funcional); a cópia por object storage dedicado fica como requisito de produção formal, acompanhando KMS/HSM, monitoramento abrangente e provisionamento Ansible.

## [0.1.40] — 2026-12-13 — área de trabalho por dispositivo e explorador integrado

### Adicionado

- Lista de dispositivos ordenável por nome, status, hostname, sistema, versão do agente e último contato, com nome crescente como ordenação padrão e controles de ordenação também disponíveis na toolbar para telas estreitas.
- Área de trabalho dedicada por dispositivo aberta em nova guia do navegador: barra superior com nome/estado e botões de recursos, faixa de guias internas com botão de fechar e área principal para o recurso ativo.
- Guias internas persistentes para Monitor de recursos, Terminal remoto, Explorador de arquivos e Comando remoto; alternar entre elas não desmonta nem interrompe os demais recursos. Clicar novamente em um recurso já aberto apenas ativa sua guia.
- Monitor de recursos aberto automaticamente como guia padrão ao acessar um dispositivo.
- Botão de **Controle remoto completo** apresentado como recurso futuro/desabilitado, reservando o modelo de interface para a implementação da etapa de desktop remoto.
- Explorador de arquivos integrado à área do dispositivo, com o painel esquerdo iniciado no próprio dispositivo e o painel direito em branco aguardando a escolha de outro agente online.
- Interface de arquivos mais próxima de gerenciadores desktop: cada painel possui navegação de pastas à esquerda e lista detalhada de arquivos/pastas à direita.
- Arrastar e soltar arquivos ou pastas entre os painéis. Pastas são copiadas recursivamente por orquestração da interface, criando diretórios no destino e copiando arquivos sequencialmente para respeitar os limites de concorrência do servidor.

### Alterado

- A página global **Arquivos** foi removida da navegação principal; o explorador passa a ser um recurso contextual de cada dispositivo administrado.
- O terminal remoto passa a poder ser usado em guia interna persistente dentro da área do dispositivo. A rota/janela dedicada legada continua disponível para compatibilidade.
- A documentação de produto e a especificação técnica passaram a registrar o novo modelo de operação por dispositivo e o comportamento do explorador de arquivos.

### Limitações conhecidas

- A cópia recursiva de pastas é orquestrada pela interface e não forma uma fila persistente no servidor; se a guia for fechada, arquivos ainda não iniciados não serão enfileirados.
- Links simbólicos são exibidos, mas ignorados durante a cópia recursiva para evitar ciclos e escape acidental da árvore de origem.
- Controle remoto completo continua pendente e aparece somente como recurso futuro desabilitado.

### Publicação operacional — 2026-12-13

- Os quatro artefatos 0.1.40 foram exportados e publicados no catálogo operacional da VPS Oracle por atualização no lugar: arquivos novos copiados e conferidos primeiro, `manifest.json` ativado por rename atômico no mesmo filesystem e nenhuma reinicialização/indisponibilidade intencional do portal-api.
- O catálogo ativo foi validado por presença, tamanho e SHA-256 no host; a seleção machine-to-machine retornou o artefato `server-windows-x64-0-1-40` na versão 0.1.40 com assinatura Ed25519, e um download real do MSI do servidor pelo endpoint protegido/HTTPS público produziu o mesmo SHA-256 publicado (`6ffa2521e6df89c4c730ca8535e7dda7802078616521a8e8a23b77e56652c646`).
- A credencial temporária controlada usada na validação foi removida; consultas externas sem credencial machine-to-machine continuaram retornando HTTP 401. Backup do catálogo anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.40-20261213T161636Z` na VPS.

## [0.1.39] — 2026-12-13 — exploração e transferência inicial de arquivos

### Adicionado

- Nova página administrativa **Arquivos** (`#/arquivos`) com dois painéis independentes para navegar dispositivos Windows/Linux online lado a lado, criar pastas, renomear/mover itens, excluir arquivos ou diretórios vazios e copiar arquivos individuais entre os painéis.
- Módulo de arquivos nos agentes Windows e Linux: listagem nativa de diretórios com nome, tipo, tamanho, data de modificação, modo e indicação de link simbólico; limite inicial de 5000 entradas por listagem.
- Transferência de arquivos mediada pelo servidor DMC com chunks sequenciais de até 256 KiB, controle de fluxo requisição/resposta sobre o canal WSS/Protobuf autenticado, progresso em bytes, cancelamento, gravação em arquivo temporário no destino e validação de tamanho/SHA-256 antes da conclusão.
- Proteção explícita contra substituição acidental: o destino existente só é substituído quando o operador marca essa opção, usando finalização sem substituição indevida conforme a plataforma.
- Endpoints administrativos `GET /devices/{id}/files`, `POST /devices/{id}/files/operations` e `POST/GET/DELETE /file-transfers...`, documentados no contrato OpenAPI `0.1.39`.
- Mensagens Protocol Buffers de listagem, operações e chunks/abortamento de transferências no canal agente-servidor.
- Auditoria de listagens, operações, solicitações e conclusões/falhas/cancelamentos de transferências.

### Alterado

- Operações de arquivo exigem agente 0.1.39 ou superior; agentes antigos recebem erro explícito de indisponibilidade até serem atualizados.
- Desconexão de um agente participante cancela operações/transferências associadas e instrui o outro agente a descartar estado temporário quando ainda houver canal disponível.
- A especificação do portal passou a registrar como bloqueadores explícitos do beta externo o uso de KMS/HSM para a chave de licenciamento, backups automatizados/restauráveis, monitoramento/alertas e provisionamento reproduzível.

### Limitações conhecidas

- A cópia inicial aceita somente um arquivo regular por vez; não há cópia recursiva de diretórios, upload/download direto do navegador, retomada após falha, pausa, fila persistente, limite de banda ou preservação completa de timestamps/permissões.
- Resultados detalhados de transferências ficam retidos em memória por até dez minutos para acompanhamento operacional; a trilha durável continua sendo a auditoria de metadados.
- Restrições de diretórios por política, RBAC granular por caminho/dispositivo e consentimento/indicação local continuam pendentes.

### Publicação operacional — 2026-12-13

- Os quatro artefatos 0.1.39 foram exportados e publicados no catálogo operacional da VPS Oracle por atualização no lugar: arquivos novos copiados e conferidos primeiro, `manifest.json` ativado por rename atômico no mesmo filesystem e nenhuma reinicialização/indisponibilidade intencional do portal-api.
- O catálogo ativo foi validado por presença, tamanho e SHA-256 no host; a seleção machine-to-machine retornou o artefato `server-windows-x64-0-1-39` com assinatura Ed25519, e um download real do MSI do servidor pelo endpoint protegido/HTTPS público produziu o mesmo SHA-256 publicado (`f205e78671c5fa72a2f3fb4902a538fbbaae526607713e6469ffba1dfe6c6152`).
- A credencial temporária controlada usada na validação foi removida; consultas externas sem credencial machine-to-machine ou sem sessão autenticada continuaram retornando HTTP 401. Backup do catálogo anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.39-20261213T125120Z` na VPS.

## [0.1.38] — monitoramento visual da autoatualização do servidor

### Adicionado

- Monitoramento global da autoatualização na interface administrativa: após a confirmação do administrador, uma barra acompanha o download com bytes e percentual persistidos pelo servidor e indica as etapas de verificação e backup de contingência.
- Tela de espera bloqueante durante instalação e reinício do serviço, com monitoramento contínuo mesmo quando a API fica temporariamente indisponível.
- Aviso bloqueante obrigatório quando a nova versão é detectada online, exigindo o recarregamento da página para carregar os arquivos atualizados da interface; falhas operacionais exibem erro claro e podem ser fechadas após revisão.
- O estado da autoatualização passou a expor `progress_stage`, `downloaded_bytes` e `progress_updated_at` no contrato administrativo.

### Alterado

- O progresso do download é persistido no banco local em intervalos curtos, permitindo que páginas abertas ou recarregadas durante a preparação retomem o acompanhamento da operação.
- Backup, instalação MSI e reinício continuam representados como etapas indeterminadas porque o Windows Installer não expõe um percentual confiável ao processo do servidor.

### Corrigido

- O contrato OpenAPI do servidor voltou a ser YAML válido: a descrição do protocolo de implantação Windows continha um segundo dois-pontos não citado (`windows: winrm`), problema introduzido na documentação da implantação remota e detectado pela validação desta versão.

### Implantação operacional posterior — 2026-12-13

- Os quatro artefatos 0.1.38 foram publicados no catálogo operacional da VPS Oracle por atualização no lugar: arquivos novos copiados e conferidos primeiro, `manifest.json` ativado por rename atômico no mesmo filesystem e arquivos 0.1.37 removidos somente após validação. Não houve reinício nem indisponibilidade intencional do portal-api.
- O catálogo ativo foi validado por SHA-256/tamanho no host, seleção machine-to-machine positiva com credencial temporária controlada retornando a versão 0.1.38 assinada e download real do MSI do servidor pelo endpoint protegido, inclusive pelo caminho HTTPS público, com hash idêntico ao artefato publicado; a credencial temporária foi removida e ausência de credencial/credencial inválida continuou retornando HTTP 401 externamente.
- Backup do catálogo anterior preservado em `/opt/anducore-portal/artifacts-backup-pre-0.1.38-20261213T113401Z` na VPS.

## [0.1.37] — correção do placeholder de usuário Windows

- O exemplo do campo de usuário Windows na implantação remota exibia `DOMINIO\Administrador` com barra dupla por excesso de escape no JSX; corrigido para `DOMINIO\Administrador` (barra simples), formato efetivamente correto.

## [0.1.36] — implantação SMB/RPC reescrita em RPC nativo e validada em destino real

- Reescrita da execução remota do método SMB/RPC: o controle de serviços passou a usar cliente MSRPC puro em Go sobre o pipe SMB `svcctl` (biblioteca go-msrpc), o mesmo modelo do PsExec, eliminando a dependência do `sc.exe` e das APIs de sessão do Windows — que se mostraram inconsistentes em builds recentes (sc.exe recusando argumento de servidor, OpenSCManager falhando sob impersonação).
- Fluxo completo validado ponta a ponta contra Windows 11 real: autenticação em dois estágios (IPC$/C$), cópia do pacote, criação/início do serviço remoto, instalação silenciosa do agente e verificação do serviço DMCAgent no destino.
- Diagnóstico de falhas aprimorado: distinção automática entre credenciais inválidas e UAC remoto filtrando conta local (com instrução exata de correção), formato inválido de usuário (erro 2202) e conflito de sessões (1219).

## [0.1.35] — correções na implantação SMB/RPC e na interface de implantação

- Correção crítica no método SMB/RPC: a sessão SMB passou a ser estabelecida pela API nativa `WNetAddConnection2` (a mesma do `net use`), porque `New-PSDrive -Persist` exige letra de unidade e falhava em qualquer destino; mecanismo validado ponta a ponta contra destino real.
- Mensagens de erro SMB/RPC passaram a reconhecer códigos Win32 numéricos (86/1326 credenciais, 1219 sessão conflitante, 53/67/1203 compartilhamento inalcançável).
- Interface: o seletor de sistema operacional dos alvos passou a exibir apenas "Windows" e "Linux", sem o método de acesso no rótulo (a escolha do método fica no seletor próprio das credenciais Windows).

## [0.1.34] — implantação remota Windows via SMB/RPC

- Novo método de acesso **SMB/RPC (sem WinRM)** para destinos Windows na implantação remota assistida: instalação estilo PsExec pelo compartilhamento administrativo `C$` (porta 445) com serviço temporário criado via RPC do Service Control Manager, sem WinRM e sem WMI/DCOM; selecionável por lote na página de implantação.
- Mensagens de erro específicas para falhas SMB/RPC: compartilhamento administrativo inalcançável, acesso negado com orientação sobre `LocalAccountTokenFilterPolicy`, falhas de criação/início do serviço remoto e códigos de saída do MSI.
- O protocolo usado por alvo passa a ser registrado no histórico de lotes (migração `000008`).
- Limitação documentada: o método SMB/RPC está disponível apenas quando o servidor DMC executa em Windows.

## [0.1.33] — 2026-12-12

### Alterado

- Mensagens de falha da instalação remota de agentes passaram a indicar a causa provável e a ação corretiva em linguagem clara, em vez do erro técnico bruto de transporte: nome não resolvido (DNS), porta recusando conexão (WinRM/SSH não habilitado), timeout com orientação específica para o listener HTTPS inexistente por padrão na 5986, bloqueio de firewall com instrução de `Enable-PSRemoting`, acesso negado HTTP 401/403 com menção a privilégio administrativo e à política LocalAccountTokenFilterPolicy, falha de certificado HTTPS, e falhas de autenticação SSH por senha ou por chave com orientações distintas para cada método.

### Implantação operacional posterior — 2026-12-13

- Os quatro artefatos 0.1.33 foram publicados no catálogo operacional da VPS Oracle por troca atômica de diretório com permissões aplicadas dentro do contexto privilegiado, SHA-256 conferido entre estação de build, pacote transferido e arquivos instalados; a versão anterior ficou preservada em backup local na VPS.
- A seleção machine-to-machine foi validada novamente com credencial de teste temporária: endpoint respondeu a versão 0.1.33 com assinatura e SHA-256 corretos, e a credencial foi removida em seguida (acesso posterior rejeitado com HTTP 401).

## [0.1.32] — 2026-12-12

### Adicionado

- Instalação remota assistida de agentes ("push") pela interface administrativa, restrita a administradores: o operador informa uma lista de dispositivos por nome ou IP com credenciais que tenham permissão de instalação, e o servidor executa as instalações em lote com paralelismo controlado de até cinco alvos simultâneos.
- Suporte a destinos Windows via WinRM/WS-Man (portas 5985/5986), com autenticação NTLM como padrão e Basic somente sobre HTTPS; o MSI do agente é transmitido pelo canal WinRM por streaming de stdin do PowerShell, sem depender de compartilhamentos SMB, e instalado silenciosamente com as propriedades de autorregistro.
- Suporte a destinos Linux via SSH (porta 22), com autenticação por senha ou chave privada OpenSSH/PEM; o servidor detecta a arquitetura (`uname -m`), copia o pacote DEB correspondente, grava `/etc/dmc/dmc-agent.json` antes da instalação e executa `dpkg -i` como root direto ou via `sudo` sem senha/`sudo -S` com a senha da operação.
- Credenciais de destino efêmeras: senhas, chaves privadas e passphrases existem apenas em memória durante a execução do lote e nunca são persistidas em banco, disco, logs ou auditoria; a auditoria e o banco registram apenas host, sistema, usuário, etapas e resultados.
- Código de ativação dedicado criado automaticamente por lote, com número de usos igual à quantidade de alvos e validade de 24 horas, sem exigir gerenciamento manual de códigos; dispositivos instalados continuam entrando como pendentes de aprovação manual, sem consumir licença antes da aprovação.
- Nova página **Implantação remota** na interface (`#/implantacao`) com formulário de lote, credenciais compartilhadas por sistema operacional, aviso de disponibilidade dos pacotes, acompanhamento em tempo real por alvo (conexão, cópia, instalação, verificação) e histórico de lotes.
- Persistência de lotes e alvos no banco com reconciliação na inicialização: alvos em andamento durante um reinício do servidor são marcados como interrompidos, sem retomada automática nesta etapa.
- Endpoints administrativos `GET/POST /api/v1/remote-deployments`, `GET /api/v1/remote-deployments/{id}` e `GET /api/v1/remote-deployments/capabilities`, documentados no contrato OpenAPI `0.1.32`.

### Limitações conhecidas

- A verificação estrita de host key SSH (TOFU/pinning) ainda não existe: o cliente aceita qualquer host key nesta etapa, o que exige uso em redes controladas.
- Os pacotes DEB Linux precisam ser copiados manualmente pelo administrador para `updates/linux/amd64/` e `updates/linux/arm64/` no diretório de atualizações do servidor (artefatos oficiais verificados por SHA-256); o MSI Windows usa o pacote de atualização já embutido no servidor.
- Não há retomada automática de lotes interrompidos nem verificação de enrollment posterior à instalação: o autorregistro é assíncrono e acompanhado pela fila normal de aprovação.
- Credenciais são compartilhadas por sistema operacional dentro de um mesmo lote; para credenciais diferentes por dispositivo, crie lotes separados.

### Implantação operacional posterior — 2026-12-13

- Os quatro artefatos 0.1.32 (servidor Windows, agente Windows e agentes Linux amd64/arm64) foram publicados no catálogo operacional da VPS Oracle por troca atômica de diretório, com SHA-256 conferido entre estação de build, pacote transferido, arquivos instalados e manifesto.
- A seleção machine-to-machine de autoatualização foi validada ponta a ponta com credencial de instalação de teste temporária: o endpoint respondeu a versão 0.1.32 com assinatura `dmc.server.update/v1`, o download autenticado do MSI do servidor foi transferido integralmente com SHA-256 idêntico ao publicado e a credencial de teste foi removida em seguida (acesso posterior rejeitado com HTTP 401).

## [0.1.31] — 2026-12-12

### Adicionado

- Autoatualização assistida do servidor DMC para instalações Windows x64 ativadas: o servidor verifica o portal comercial após a inicialização, após ativação e a cada seis horas usando a credencial machine-to-machine da instalação, sem exigir sessão interativa no portal.
- Endpoints machine-to-machine no portal para consulta da versão estável assinada mais recente e download autenticado do MSI de atualização do servidor.
- Campo operacional `update_signature` no catálogo de artefatos do portal para artefatos `server`; a exportação valida o manifesto `dmc.server.update/v1` gerado no build e publica somente a assinatura, mantendo a verificação criptográfica final no servidor cliente.
- Estado persistente de atualização do servidor com verificação manual, versão disponível, progresso de download/instalação, conclusão após reinício e falha quando uma instalação não é concluída no tempo esperado.
- Aviso de nova versão no dashboard e área de atualização na página **Configurações**, sempre exigindo confirmação manual de um administrador antes da aplicação.
- Fluxo assíncrono de aplicação após confirmação, independente da conexão do navegador, com download validado do MSI do servidor usando anti-rollback por versão semântica, esquema de metadados `dmc.server.update/v1`, assinatura Ed25519, SHA-256 e tamanho antes da execução do Windows Installer.
- Backup completo `.dmcbackup` criptografado criado automaticamente antes da instalação e preservado em área local de contingência, incluindo arquivo `.key` protegido pelas permissões locais para recuperação operacional.
- Restauração manual offline no próprio `dmc-server.exe` por `-restore-backup`, `-restore-key-file` e confirmação textual `-restore-confirm RESTAURAR`, reutilizando validação, checksums, compatibilidade de migrações e rollback automático do formato de backup existente.
- Auditoria de disponibilidade, verificação, solicitação, falha, download e conclusão de atualização do servidor; downloads machine-to-machine também são auditados no portal.

### Corrigido

- O Dockerfile do portal-api passou a copiar `packages/updatemeta` para o contexto de build da imagem. Sem essa cópia, a compilação Docker da versão falhava embora os testes Go locais passassem no monorepo completo.

### Alterado

- O formato compartilhado `packages/updatemeta` e a ferramenta `dmc-update-sign` passaram a suportar manifestos assinados de servidor além dos manifestos já existentes de agentes, usando domínio criptográfico separado para evitar confusão entre os dois tipos de pacote.
- O build Windows passou a embutir a chave pública de atualização também no servidor e a assinar o MSI final do servidor para publicação no catálogo do portal.
- A área local de atualização passou a ser restrita no Windows à identidade do serviço, SYSTEM e administradores, reduzindo exposição do backup de contingência e de sua senha local.
- Downloads grandes de artefatos e de atualização do servidor no portal ficam fora do timeout curto de requisições comuns e passaram a ter até 15 minutos no limite de escrita HTTP, alinhados ao cliente de atualização.
- Contratos OpenAPI do servidor e do portal foram atualizados para `0.1.31` com os novos endpoints e estados.

### Limitações conhecidas

- Somente servidores Windows x64 possuem autoatualização nesta versão; demais plataformas responderão como não suportadas quando existirem.
- A aplicação nunca é totalmente automática nesta etapa: um administrador precisa confirmar a versão exata. Não há anéis, agendamento, janela de manutenção ou rollback automático garantido se o Windows Installer falhar parcialmente.
- O backup local de contingência existe para recuperação operacional imediata e tem sua senha gravada localmente; ele não substitui backups exportados/armazenados fora do servidor com senha controlada pelo administrador.
- A primeira versão instalada com esse recurso é a 0.1.31; versões anteriores ainda precisam ser atualizadas manualmente uma vez para passar a usar o fluxo.

### Implantação operacional posterior — 2026-12-13

- O portal operacional da VPS Oracle foi atualizado de 0.1.30 para 0.1.31 com backup PostgreSQL prévio, imagens ARM64 construídas na própria VPS e containers `portal-api`/`portal-web` saudáveis.
- O catálogo operacional passou a conter os quatro artefatos 0.1.31, todos conferidos por SHA-256/tamanho; o MSI do servidor Windows possui `update_signature` para seleção machine-to-machine.
- A validação externa confirmou `https://portal.anducore.com/api/v1/health` retornando `0.1.31`, página pública disponível e endpoints de atualização/download rejeitando acesso anônimo ou credencial inválida com HTTP 401.

## [0.1.30] — 2026-12-12

### Corrigido

- **Correção operacional crítica:** o instalador MSI do servidor não preserva mais o `dmc-server.json` em atualizações. Nas versões até 0.1.29, o arquivo de configuração era instalado como componente comum: na atualização (desinstalação da versão antiga seguida da instalação da nova), o config personalizado era removido e substituído pelo placeholder de fábrica — apagando `license_portal_url` e `license_public_key`, o que invalidava a validação local da licença ("licença local inválida ou adulterada") e impossibilitava renovações. O componente passa a ser `Permanent`/`NeverOverwrite` e a remoção curinga de arquivos na desinstalação foi eliminada; o config passa a sobreviver a upgrades e até a desinstalações, coerente com a preservação do banco de dados em ProgramData.
- A URL padrão do portal de licenciamento passa a ser `https://portal.anducore.com` tanto no config gerado pelo build do MSI quanto no default do servidor: o valor anterior (`https://www.anducore.com`) responde com redirecionamento 301, que quebra chamadas POST de ativação/renovação.

### Limitações conhecidas

- A atualização de uma versão até 0.1.29 (inclusive) para a 0.1.30 ainda reseta o config uma última vez, porque o MSI antigo já instalado não tem a proteção. Antes dessa atualização específica, faça backup manual do `dmc-server.json` e restaure-o após a instalação, ou anote `license_portal_url`/`license_public_key` e reconfigure conforme o runbook. Upgrades entre versões iguais ou posteriores a 0.1.30 preservam a configuração.

## [0.1.29] — 2026-12-12

### Adicionado

- Plano **Ilimitado** no catálogo comercial: USD 350/mês ou USD 3.360/ano (doze meses com 20% de desconto), quantidade fixa 1, emitindo a capacidade sentinela de 1.000.000 de dispositivos no token de licença — ilimitado na prática para instalações self-hosted single-tenant e imposto sem alteração de protocolo mesmo por servidores antigos.
- Cancelamento automático das demais assinaturas da mesma instalação quando uma assinatura Ilimitado é ativada: cada assinatura cancelável é agendada no provedor com `effective_from=next_billing_period`, registrada em auditoria e notificada por e-mail específico; assinaturas de outras instalações da conta não são afetadas.
- Aviso pré-compra na página `#/conta/assinaturas` informando, antes da criação do checkout, que a contratação do Ilimitado substitui as demais assinaturas da instalação ao fim do período já pago, sem reembolso proporcional.
- Claims opcionais `free_device_limit` e `paid_device_limit` nos tokens de licença, detalhando a composição da capacidade para exibição operacional; tokens e servidores antigos os ignoram sem impacto.
- Exibição da composição de capacidade ("N gratuitos + M pagos") e do estado ilimitado na página de licenciamento da interface administrativa do servidor DMC, sem necessidade de migração do banco local — os valores são lidos das claims do token já assinado.
- Plano Ilimitado e regras de substituição/independência por instalação na página pública de planos do portal.
- Variáveis `PORTAL_PADDLE_PRICE_UNLIMITED_MONTHLY` e `PORTAL_PADDLE_PRICE_UNLIMITED_ANNUAL` na configuração do portal-api.

### Alterado

- O campo `plan` emitido nos tokens de licença passa a refletir o estado comercial atual da instalação em vez da classe congelada na ativação: `unlimited` com assinatura ilimitada elegível, `commercial` quando há qualquer capacidade paga elegível, ou a classe de ativação (`free`/`commercial`) quando não há capacidade paga.
- Com assinatura ilimitada elegível, o `device_limit` total é fixado exatamente na capacidade sentinela, sem somar pacotes ainda vigentes, mantendo o token estável enquanto eles expiram ao fim do período pago.
- A capacidade paga exibida na visão de billing e o plano apresentado na área do cliente passam a refletir o estado dinâmico; cartões de instalação mostram "Ilimitado" quando aplicável e assinaturas ilimitadas exibem "capacidade ilimitada" em vez da contagem numérica sentinela.
- O contrato `contracts/openapi/portal-api-v1.yaml` foi atualizado para `0.1.29`.

### Limitações conhecidas

- O plano Ilimitado exige a criação dos dois novos preços no Paddle e a configuração das novas variáveis de ambiente; sem eles o portal-api considera o checkout não configurado ao operar com Paddle habilitado.
- Permanecem as demais limitações de billing da versão 0.1.28: sem upgrade/downgrade com proration, sem alteração de método de pagamento pela área do cliente, sem revogação automática de assinaturas ao revogar a instalação e sem transferência automática de capacidade paga em migrações com nova identidade.

Esta versão altera portal-api, portal-web, servidor DMC (somente exibição de licenciamento na interface administrativa) e contrato do portal; agentes Windows/Linux não são alterados. A interface administrativa atualizada do servidor é distribuída na próxima geração de instaladores, mas a imposição de capacidade em servidores antigos já funciona com os tokens 0.1.29.

## [0.1.28] — 2026-12-12

### Adicionado

- Licenciamento pago inicial no portal comercial: catálogo interno em USD para licença individual e pacotes 10/50/100, nos ciclos mensal e anual, com valores Beta documentados e limites máximos de quantidade.
- Persistência PostgreSQL de pedidos, assinaturas e eventos de webhook de billing na migração `000004_billing.sql`, incluindo implementações equivalentes no armazenamento em memória usado pelos testes.
- Integração Paddle server-side para criação de transações de checkout com price ID e quantidade iniciais, `custom_data` interno, URL de checkout aprovada, reconciliação da quantidade real informada pelos webhooks e cancelamento de assinatura com `effective_from=next_billing_period`.
- Página pública `/checkout` do portal-web com `@paddle/paddle-js` fixado em `1.6.6`, token client-side público, abertura da transação recebida por `_ptxn` e separação completa das credenciais secretas do navegador.
- Endpoint de webhook Paddle com verificação HMAC-SHA256 de `Paddle-Signature`, tolerância de timestamp, persistência do evento bruto, deduplicação por `event_id` e proteção contra aplicação de eventos de assinatura fora de ordem por `occurred_at`.
- Processamento de eventos de transação e assinatura para ativação, atualização de período, `past_due`, cancelamento e encerramento; assinaturas `past_due` conservam capacidade por até sete dias de tolerância comercial.
- API autenticada de billing com catálogo, visão de capacidade/assinaturas/pedidos, criação de checkout e cancelamento de renovação confirmado por novo código TOTP.
- Página autenticada `#/conta/assinaturas` com capacidade gratuita/paga/total por instalação, formulário de compra, estado das assinaturas, cancelamento com MFA e pedidos recentes.
- Composição automática do `device_limit` dos novos tokens de licença como franquia gratuita atribuída (0 ou 5) mais capacidade de assinaturas elegíveis da instalação; servidores recebem a nova capacidade na renovação manual ou automática.
- E-mails transacionais essenciais de assinatura ativada, falha de pagamento/tolerância, solicitação de cancelamento e encerramento; recibos e documentos fiscais continuam emitidos pelo Paddle.
- Configuração operacional Paddle por ambiente/arquivo de segredo, variáveis `PORTAL_PADDLE_*`, Docker secrets para API key/segredo de webhook e documentação de price IDs, payment link e destino de notificação.

### Alterado

- Instalações adicionais da mesma conta passam a ser criadas como `commercial` com capacidade base zero quando a franquia gratuita já estiver atribuída, permitindo que dependam exclusivamente de capacidade paga sem bloquear sua ativação.
- A listagem autenticada de instalações passa a expor capacidade gratuita, comercial, total e capacidade base separadamente.
- O contrato `contracts/openapi/portal-api-v1.yaml` foi atualizado para `0.1.28` com endpoints e esquemas de billing.
- As páginas públicas de planos/preços passaram a apresentar a contratação de capacidade por assinatura e as condições transparentes da integração Paddle.
- A especificação do portal comercial e o runbook operacional passaram a documentar o fluxo real de checkout, webhooks, cancelamento, tolerância, validação sandbox e limitações da primeira versão.

### Limitações conhecidas

- A operação real de cobrança ainda depende de conta Paddle aprovada, criação dos oito preços, aprovação do domínio/payment link, configuração dos segredos e revisão jurídica/fiscal antes da abertura comercial ampla.
- Upgrade/downgrade de assinatura existente com proration, alteração de método de pagamento pela área do cliente, histórico completo de faturas, reembolsos/chargebacks automatizados e painel administrativo comercial continuam pendentes. Revogar uma instalação não cancela suas assinaturas automaticamente; migrações que não preservam a identidade criptográfica ainda não transferem capacidade paga para o novo registro de instalação.
- A redução de capacidade entra nos próximos tokens renovados, mas o estado de adequação/excesso de capacidade de sete dias do modelo de licenciamento ainda não está implementado no servidor DMC; nesta versão, novas aprovações acima da capacidade são bloqueadas e dispositivos já administrados não são desativados automaticamente.
- A renovação automática de licença do servidor continua ocorrendo no ciclo de até 24 horas; a capacidade comprada pode ser aplicada imediatamente pelo administrador usando a renovação manual.

Esta versão altera portal-api, portal-web, contrato do portal e implantação/configuração do portal; não altera servidor DMC nem agentes, portanto não exige nova geração de instaladores Windows ou pacotes DEB Linux.

## [0.1.27] — 2026-12-12

### Adicionado

- Agente Linux inicial em `agents/linux/`, reutilizando `agents/shared/agentcore/`: autorregistro por código, identidade Ed25519, canal WebSocket/Protobuf, heartbeat, reconexão e backoff de enrollment.
- Coletor Linux de inventário e métricas em `agents/shared/inventory/`: CPU, memória, uptime, discos montados, interfaces de rede e uso de CPU/memória/disco/rede a partir de `/proc`, sysfs e APIs Go/Unix.
- Execução remota não interativa em Linux com `bash`, `sh`, `zsh` ou `pwsh` quando disponível, timeout, captura limitada de stdout/stderr, código de saída e encerramento da árvore de processos.
- Terminal remoto Linux por PTY com entrada/saída em tempo real, redimensionamento, shells `bash`/`sh`/`zsh`/`pwsh`, encerramento controlado e limpeza de processos descendentes.
- Serviço systemd `dmc-agent.service`, configuração restrita `/etc/dmc/dmc-agent.json`, exemplo de configuração e scripts maintainer para instalação, reinício, remoção e autorregistro assíncrono.
- Script `agents/linux/packaging/build-deb.sh` para gerar pacotes DEB determinísticos amd64/arm64 sem depender de `dpkg-deb` no host de build, incluindo hashes SHA-256 e permissões explícitas corretas no conteúdo.
- Runbook `docs/runbooks/instalacao-linux-lab.md` com instalação silenciosa por arquivo de configuração, enrollment manual, validação, upgrade, remoção e diagnóstico.
- Suporte do portal de downloads a pacotes DEB Linux: exportação operacional passa a incluir agentes Linux, cartões exibindo sistema corretamente e comandos de verificação específicos por plataforma.

### Alterado

- Servidor DMC passa a aceitar terminal e comandos remotos em dispositivos Linux aprovados/online compatíveis, escolhendo `bash` como shell padrão Linux e mantendo `powershell` como padrão Windows.
- Interface administrativa passa a exibir shells adequados à plataforma, ajusta textos do terminal Linux para contexto do serviço e mantém terminal com credenciais de usuário exclusivamente no Windows.
- Contrato `contracts/openapi/dmc-server-v1.yaml` atualizado para `0.1.27` com PTY Linux e shells Linux; contrato do portal e exemplo de implantação passam para `0.1.27`.
- Páginas públicas do portal atualizadas para não apresentar operação remota como exclusiva do Windows e para registrar a versão `0.1.27` em `#/evolucao`.
- A gravação de configuração de agentes passou a reforçar diretório `0700` e arquivo `0600` em plataformas não Windows.
- A transição para a Etapa 2 foi registrada como dependente da implementação do licenciamento pago de dispositivos adicionais no portal comercial.

### Limitações conhecidas

- O agente Linux ainda não possui atualização remota assinada; upgrades são feitos instalando manualmente um DEB mais novo.
- O terminal Linux executa no contexto do serviço; abertura em contexto de usuário informado continua disponível somente no Windows.
- Os pacotes DEB foram compilados e inspecionados estaticamente, mas a validação operacional em VM Linux real continua pendente nesta versão.

## [0.1.26] — 2026-12-10

### Adicionado

- Modo `smtp` na entrega de e-mails transacionais do portal, com SMTP AUTH PLAIN, senha por configuração ou arquivo protegido, timeout/deadline, rejeição de injeção de cabeçalho no assunto e montagem MIME de mensagens texto em UTF-8.
- Suporte aos modos TLS `starttls`, `tls` e `none`; `starttls` permanece como padrão e `none` deve ser usado somente com relays locais confiáveis.
- Configurações `smtp_host`, `smtp_port`, `smtp_username`, `smtp_password`, `smtp_password_file` e `smtp_tls_mode`, com overrides `PORTAL_SMTP_*` e secret Docker `portal_smtp_password`.
- Testes automatizados com servidor SMTP falso cobrindo autenticação, envelope, destinatário, conteúdo MIME, leitura de senha por arquivo, validação de campos obrigatórios e rejeição de injeção no assunto.

### Alterado

- Contrato `contracts/openapi/portal-api-v1.yaml` e exemplo operacional do Compose atualizados para `0.1.26`.
- Documentação passou a orientar SMTP genérico como opção laboratorial — incluindo Gmail com senha de aplicativo ou provedores gratuitos compatíveis — e serviço transacional dedicado como opção recomendada para produção.

### Implantação operacional posterior — 2026-12-12

- A versão `0.1.26` foi migrada do laboratório doméstico para uma VPS Oracle Cloud ARM64 Ubuntu 24.04, com imagens Docker ARM64 construídas na própria VPS, PostgreSQL migrado, artefatos conferidos por SHA-256 e inicialização por systemd.
- `https://portal.anducore.com` passou a ser o ambiente operacional de referência, com certificado Let's Encrypt, redirecionamento HTTP→HTTPS, cookies seguros e validação externa de alcance das portas 80/443.
- SMTP real foi configurado com Titan `support@anducore.com` via `smtp.titan.email:587` STARTTLS e senha em arquivo protegido; o DNS foi corrigido para um único registro SPF e o fluxo real de confirmação de e-mail foi validado.
- O endereço laboratorial `http://portal.anducore.com:8081` passou a ser legado e candidato a desativação.
- O DNS de `anducore.com` foi consolidado na VPS Oracle; `www.anducore.com` permanece como alias do domínio raiz, e o Caddy passou a redirecionar permanentemente raiz/www para `https://portal.anducore.com` com certificados Let's Encrypt válidos.
- O exemplo de configuração do servidor DMC e o runbook Windows passaram a indicar `https://portal.anducore.com` como URL do serviço de licenciamento operacional atual.

Esta versão altera portal-api e a implantação/configuração do portal; não há alteração de endpoints HTTP, servidor DMC ou agentes, portanto não exige nova geração de instaladores Windows.

## [0.1.25] — 2026-12-10

### Adicionado

- Conteúdo editorial MVP das páginas públicas do portal: homepage com capacidades atuais, segurança/LGPD com separação de dados e recomendações, suporte com checklist e limites de segurança, página institucional, central de ajuda com início rápido/verificação e planos com regras de capacidade.
- Transparência comercial sobre franquia gratuita operacional, planos pagos em definição, limitações da fase atual e necessidade de verificação SHA-256 dos instaladores.
- Título, descrição e cor de tema do HTML do portal ajustados para a identidade pública Anducore DMC.
- `PORTAL_SITE_ADDRESS` parametriza o endereço do Caddy, permitindo laboratório HTTP em `:80` ou domínio público com HTTPS automático sem editar manualmente o `Caddyfile`.

### Corrigido

- Grades responsivas do portal-web passaram a declarar fallback explícito de uma coluna e trilhas `minmax(0, 1fr)` onde necessário, evitando overflow horizontal e corte de conteúdo em telas móveis estreitas.

Esta versão altera somente portal-web, sua apresentação pública e a versão operacional da implantação do portal; não há alteração de servidor DMC, agentes ou endpoints da API.

## [0.1.24] — 2026-12-10

### Adicionado

- Catálogo autenticado de artefatos no portal-api, publicado por `manifest.json` e diretório `files/` montado somente leitura; presença, tipo regular, tamanho e SHA-256 são validados antes de o catálogo ser disponibilizado.
- Endpoints `GET /api/v1/downloads` e `GET /api/v1/downloads/{artifactID}/file`, exigindo sessão com MFA, ocultando caminhos internos, retornando `Content-Disposition`/`X-Checksum-Sha256` e auditando solicitações de download.
- Ferramenta `tools/release/export-portal-artifacts.ps1` para exportar os MSIs versionados de servidor/agente Windows de `dist/` para um diretório operacional de publicação do portal.
- Página `#/conta/downloads` funcional com catálogo dinâmico, versão, canal, sistema/arquitetura, tamanho, data, hash copiável, comando de verificação, instruções de instalação e links para códigos de ativação/central de ajuda.
- Configuração `artifacts_dir`/`PORTAL_ARTIFACTS_DIR` e montagem `/artifacts:ro` no Docker Compose do portal.

### Alterado

- O timeout HTTP de requisições do portal passou a ser omitido somente para arquivos de download autenticados, evitando interrupção indevida de artefatos grandes; o `WriteTimeout` do serviço foi ampliado para cinco minutos.
- Contrato `contracts/openapi/portal-api-v1.yaml` atualizado para `0.1.24` com o catálogo e download de artefatos.

Esta versão altera portal-api/portal-web e a implantação do portal. Os artefatos distribuídos continuam sendo os instaladores Windows `0.1.20`, pois servidor e agente não foram alterados; não é necessária nova geração de instaladores.

## [0.1.23] — 2026-12-10

### Adicionado

- Reestruturação do portal-web como vitrine comercial e área do cliente: homepage em tema ciano/branco, páginas públicas de segurança/LGPD, evolução do produto, suporte, sobre nós, central de ajuda e planos/preços.
- Nova estrutura de rotas públicas em português (`#/seguranca`, `#/evolucao`, `#/suporte`, `#/sobre`, `#/ajuda` e `#/planos`), rotas de autenticação separadas e área autenticada sob `#/conta`.
- Página autenticada `#/conta/downloads`, reservada para distribuição futura de servidor, agentes, metadados de versão, hashes e instruções de verificação.
- Seleção de aparência claro/escuro/sistema na área autenticada, com preferência persistente, acompanhamento da preferência do sistema e inversão controlada do tema escuro existente.
- Identidade visual própria do site público, com navegação responsiva, rodapé comercial, cartões, linha do tempo de versões, CTA e visual ilustrado do console DMC.

### Alterado

- As páginas operacionais existentes foram preservadas e passaram a usar o shell da área do cliente: visão geral, códigos de ativação e instalações.
- Os atalhos antigos `#/codigos` e `#/instalacoes` continuam funcionando e são canonicalizados para `#/conta/codigos` e `#/conta/instalacoes`.
- Os links já emitidos por e-mail para `#/confirmar-email` e `#/recuperar-senha` continuam compatíveis, preservando o token na query do hash.
- As telas de autenticação/cadastro/recuperação foram integradas ao site público por um palco visual escuro distinto da vitrine clara.
- O contrato declarado `contracts/openapi/portal-api-v1.yaml` e o exemplo de implantação foram atualizados para `0.1.23`; não houve alteração de endpoints ou comportamento da API.

### Corrigido

- O botão de navegação móvel do site comercial passou a ser explicitamente ocultado em telas grandes, evitando que o estilo customizado do botão sobrescreva a utilidade responsiva do Tailwind.

Esta versão altera principalmente o portal-web e a apresentação da implantação do portal; não exige nova geração de instaladores Windows do servidor ou agente.

## [0.1.22] — 2026-12-10

### Adicionado

- Confirmação de e-mail da conta comercial por token de uso único, com reenvio autenticado e invalidação de tokens anteriores; emissão de códigos de ativação e ações sobre instalações agora exigem e-mail confirmado.
- Recuperação de senha por link de uso único com validade curta, resposta indistinguível para e-mails inexistentes, invalidação de sessões antigas e consumo dos demais tokens de recuperação ao concluir.
- Abstração de e-mail transacional do portal-api com modos `disabled`, `log` para laboratório controlado e `postmark`; token do Postmark pode ser lido de arquivo protegido.
- Revogação manual de instalações no portal, exigindo sessão verificada por MFA, novo código TOTP e confirmação textual `REVOGAR`; a revogação bloqueia renovações e marca licenças ativas como revogadas.
- Migração controlada de instalações no portal, exigindo confirmação textual `MIGRAR` e código TOTP; a instalação atual é revogada e um código de migração de uso único/validade de uma hora é exibido uma única vez. A reativação da identidade restaurada rotaciona credencial e incrementa a versão da licença.
- Telas do portal-web para confirmação de e-mail, solicitação/confirmação de recuperação de senha, aviso e reenvio de confirmação pendente, revogação e migração de instalações.
- Migração PostgreSQL `000003_account_security_tokens.sql` para e-mail verificado e tokens de segurança da conta.

### Alterado

- Contrato `contracts/openapi/portal-api-v1.yaml` atualizado para `0.1.22` com os novos endpoints e esquemas.
- Docker Compose do portal passou a configurar entrega de e-mail e secret opcional do Postmark; `.env.example` documenta o modo `log` restrito a laboratório.

Esta versão altera apenas portal-api/portal-web e a implantação do portal; não exige nova geração de instaladores Windows do servidor ou agente.

## [0.1.21] — 2026-12-10

### Adicionado

- Portal-web mínimo em React/Vite com cadastro de conta, login/logout, configuração e verificação de MFA TOTP, visão geral, emissão e listagem de códigos de ativação e visualização de instalações/licenças.
- Endpoint autenticado `GET /api/v1/installations` no portal-api, retornando metadados das instalações da conta e o resumo da licença mais recente sem expor credenciais.
- Imagem Docker `anducore/portal-web` com build estático do portal-web servido pelo Caddy; o reverse proxy agora encaminha `/api/*` ao portal-api e serve a SPA na raiz com cache imutável para assets e `no-cache` para o HTML.

### Alterado

- O monorepo passou a incluir `apps/portal-web` como workspace npm, com scripts `dev:portal` e `build:portal`.

Esta versão altera apenas portal-api/portal-web e a implantação do portal; não exige nova geração de instaladores Windows do servidor ou agente.

## [0.1.20] — 2026-12-10

### Corrigido

- A verificação de tokens de licença passou a tolerar diferença de relógio de até dois minutos entre portal e servidor DMC, evitando rejeição indevida de um token recém-emitido quando o relógio do servidor está alguns segundos atrás do emissor.

### Adicionado

- Recuperação/idempotência de ativação no portal: quando a mesma identidade criptográfica de instalação repete a ativação com código da mesma conta, o portal trata a operação como reativação, rotaciona a credencial de renovação e emite uma nova versão da licença em vez de deixar a instalação presa depois de uma falha local do servidor ou interrupção da resposta.
- Migração PostgreSQL vinculando instalações ao código de ativação usado, permitindo repetir o mesmo código como recuperação da mesma instalação mesmo após consumo/expiração, desde que o código não tenha sido revogado e a prova de posse da identidade seja válida.

## [0.1.19] — 2026-12-09

### Adicionado

- Núcleo compartilhado `packages/licensing/` para licenças JWS/JWT compactas assinadas com Ed25519/EdDSA, incluindo validação estrutural/temporal, audience, `kid`, regras de renovação em 24 horas, tolerância offline de 30 dias e proteção anti-rollback por `license_version`.
- Primeiro esqueleto funcional de `apps/portal-api/` com PostgreSQL/migrações, contas comerciais Argon2id, sessões HttpOnly/CSRF, MFA TOTP, códigos de ativação, ativação de instalações por prova de posse Ed25519, concessão transacional da franquia gratuita de cinco dispositivos a uma única instalação ativa por conta, emissão/renovação de licenças e auditoria comercial inicial.
- Identidade criptográfica Ed25519 persistente da instalação do servidor DMC, armazenamento local do token de licença e endpoints administrativos `GET /api/v1/license`, `POST /api/v1/license/activate` e `POST /api/v1/license/renew`.
- Renovação automática de licença pelo servidor DMC quando a última validação online completa 24 horas, renovação manual pela interface, registro do último erro e verificação anti-adulteração do token persistido antes de autorizar capacidade.
- Bloqueio de aprovação de dispositivos sem licença ativada (`412 license_activation_required`), com licença inválida/fora da tolerância ou com capacidade esgotada (`409 license_capacity_exceeded`), incluindo auditoria do bloqueio.
- Página **Licenciamento** na interface administrativa com ativação por código, estado da licença, tolerância offline, validade, última validação/renovação, capacidade usada/disponível e tradução em inglês.
- Contrato OpenAPI inicial `contracts/openapi/portal-api-v1.yaml` e documentação dos endpoints de licenciamento em `contracts/openapi/dmc-server-v1.yaml`.
- Ferramenta local `dmc-license-keygen` para gerar pares Ed25519 de desenvolvimento sem armazenar chaves privadas no repositório, incluindo gravação opcional da chave privada em arquivo novo com permissão restrita.
- Artefatos mínimos de implantação Linux/Docker do portal-api para laboratório: imagem multiestágio não-root com UID/GID fixo para leitura controlada do secret, Docker Compose com PostgreSQL 16 persistente/portal-api/Caddy, Docker secret para a chave privada de licenciamento, modelo `.env` e unidade systemd de inicialização automática.
- Runbook `docs/runbooks/portal-api-desenvolvimento.md` com fluxo ponta a ponta de desenvolvimento entre portal-api e servidor DMC e procedimento inicial de implantação em VM Ubuntu 24.04.

### Alterado

- O exemplo de configuração do servidor DMC e a configuração embutida no MSI passaram a expor `license_portal_url` e `license_public_key`.
- Testes existentes de aprovação/enrollment passaram a executar com licença assinada válida de laboratório, refletindo o novo requisito operacional de ativação antes da administração de dispositivos.

### Limitações conhecidas

- O portal-web, pagamentos/planos comerciais, fluxo device-authorization iniciado pelo servidor, migração/revogação assistida, KMS/HSM, proteção adicional em repouso da chave privada/credencial de licenciamento da instalação e reconciliação de eventos de dispositivos ainda não fazem parte desta versão.
- Nesta etapa o administrador gera o código na conta comercial e copia para o servidor DMC; o fluxo definitivo em que o servidor inicia a ativação e exibe código curto/URL de verificação será implementado com o portal-web.

## [0.1.18] — 2026-12-09

### Corrigido

- O agente Windows passou a preparar um launcher do winget em modo não empacotado dentro de `C:\Program Files\Anducore\DMC Agent\winget-unpackaged`, copiando os binários já instalados e assinados do Desktop App Installer. O diretório preparado é colocado antes dos aliases por usuário no PATH dos shells/comandos remotos.
- `winget search`, `winget upgrade` e demais operações de índice passaram a usar o armazenamento local em arquivo do próprio modo não empacotado do winget, evitando a implantação/registro MSIX por usuário que falha em sessões criadas por serviços. Isso corrige a falha `Falha ao pesquisar origem; os resultados não serão incluídos: winget` observada no terminal remoto como usuário.
- O cache do launcher é versionado por pacote, validado antes do uso, montado em diretório temporário e ativado atomicamente; versões antigas são removidas após uma nova preparação bem-sucedida. Se o preparo falhar, o agente mantém o fallback anterior de resolver o executável protegido em `C:\Program Files\WindowsApps`.

## [0.1.17] — 2026-12-09

### Adicionado

- Seleção explícita de contexto na abertura do terminal remoto Windows: **SYSTEM** mantém o comportamento administrativo existente; **usuário informado** permite abrir o shell no contexto de uma conta local ou de domínio usando credenciais fornecidas pelo operador.
- Campos de usuário, domínio e senha de uso único no protocolo de abertura de terminal. A senha nunca é aceita em query string, persistida em banco/arquivos ou registrada em auditoria; servidor e agente apagam as cópias gerenciadas após o uso.
- Auditoria de terminal com contexto e usuário-alvo quando aplicável, sem senha nem campo de senha.
- Traduções em inglês dos novos textos de contexto, credenciais e avisos do terminal.

### Alterado

- A abertura do terminal WebSocket passou a exigir um primeiro frame JSON `open` com shell, dimensões e contexto, em vez de depender apenas dos parâmetros iniciais da URL.
- O modo terminal como usuário exige agente Windows 0.1.17 ou superior; agentes mais antigos continuam podendo usar o modo SYSTEM a partir de 0.1.14.
- O agente Windows passou a carregar o perfil e o ambiente do usuário-alvo, expandir referências como `%USERPROFILE%` e criar o ConPTY/conhost no contexto dessa conta para aproximar o comportamento de um terminal local.

- Redesenho completo da interface administrativa web para padrão de console de operações profissional: barra lateral fixa com navegação agrupada por seções (Operações, Implantação e Sistema) e ícones, indicador de item ativo, rodapé com estado do servidor e versão, e menu lateral em gaveta no mobile.
- Nova barra superior fixa com breadcrumb da seção/página atual, identificação do usuário com papel e ação de logout.
- Sistema de design unificado em `apps/admin-web/src/components/ui.tsx`: cabeçalho de página, painéis com título/descrição/ações, cartões de estatística, badges de status com indicador pontual, botões com variantes, estados vazios e primitivas de tabela densa com hover.
- Biblioteca própria de ícones SVG em `apps/admin-web/src/components/icons.tsx`, sem nova dependência externa.
- Todas as páginas revisadas para o novo padrão visual: dashboard com cartões de KPI, distribuição da frota e atalhos operacionais; dispositivos e códigos com barras de ferramentas de filtro compactas e tabelas densas; auditoria com dados monoespaçados; backup com seção de zona de risco destacada; configurações e telas de autenticação com hierarquia tipográfica técnica.
- Navegação renomeada para refletir a finalidade de cada seção: "Códigos de ativação" e "Backup e restauração" em substituição a rótulos genéricos.

### Corrigido

- Shells remotos e comandos executados como SYSTEM passaram a localizar o executável real do Desktop App Installer/winget em `C:\Program Files\WindowsApps` e dependências do pacote MSIX, sem importar PATH controlado por usuários comuns para um processo privilegiado.

## [0.1.16] — 2026-12-08

### Adicionado

- Página dedicada de terminal remoto em nova janela, acessível por rota própria da interface administrativa, com cabeçalho compacto contendo nome do dispositivo, shell, estado da conexão e ação para encerrar/reiniciar o terminal.
- Ações do dispositivo em cards com ícones na página de detalhes, preparadas para receber novos recursos por plataforma: Monitor de recursos, Terminal remoto e Comando remoto.
- Seleção simples de shell no card de terminal, com abertura em janela independente para permitir que o operador continue navegando na interface administrativa.
- Traduções em inglês dos novos textos operacionais.

### Alterado

- A página de detalhes passou a apresentar inicialmente apenas os dados básicos de sistema/inventário e as ações disponíveis do dispositivo.
- Os painéis de CPU, memória, rede, gráficos, discos e interfaces passaram a ser exibidos somente ao acionar **Monitor de recursos**.
- O painel de execução passou a ser exibido somente ao acionar **Comando remoto**.
- O terminal interativo deixou de ocupar a página de detalhes e passou a abrir automaticamente na janela dedicada.
- Em sistemas operacionais sem suporte a uma operação, o card correspondente pode ser omitido; para agentes Windows antigos, os cards são exibidos desabilitados com indicação da versão mínima.
- A versão declarada do contrato OpenAPI foi atualizada para acompanhar a versão 0.1.16.

## [0.1.15] — 2026-12-08

### Adicionado

- Opção **Confiar neste navegador por 30 dias** na tela de login da interface administrativa, com aviso para não usar em dispositivos compartilhados.
- Emissão de cookie `dmc_trusted_browser` com `HttpOnly` e `SameSite=Lax` após login com senha e código TOTP válidos quando a opção é marcada.
- Persistência de navegadores confiáveis na migração `000005_trusted_browsers.sql`, com token opaco de 256 bits armazenado apenas como SHA-256, vínculo ao usuário, validade de 30 dias, IP/user agent para auditoria e remoção de tokens expirados.
- Auditoria da criação de navegadores confiáveis e do método de MFA usado no login (`totp` ou `trusted_browser`).
- Teste automatizado cobrindo emissão somente após MFA válido, persistência somente como hash, dispensa de MFA por navegador confiável, rejeição de senha incorreta, vínculo ao usuário correto e expiração do token.

### Alterado

- Depois que MFA está habilitado, o login passa a aceitar usuário e senha sem `totp_code` somente quando o navegador envia um token confiável válido e não expirado; navegadores não confiáveis continuam exigindo TOTP.
- O contrato OpenAPI foi atualizado para acompanhar a versão 0.1.15 e documentar `trust_browser`.

## [0.1.14] — 2026-12-08

### Adicionado

- Terminal remoto interativo para agentes Windows 0.1.14 ou superior, usando ConPTY no agente e xterm.js na interface administrativa. Shells suportados: Windows PowerShell, CMD e PowerShell 7 (`pwsh`) quando instalado.
- Entrada, saída ANSI/VT, redimensionamento de colunas/linhas e encerramento de terminal transmitidos em tempo real pelo canal autenticado WebSocket/Protobuf do agente.
- Endpoint administrativo WebSocket `GET /api/v1/devices/{id}/terminal`, restrito a administradores, dispositivos Windows aprovados/online e origem permitida, com limite de 4 terminais simultâneos por dispositivo.
- Execução remota não interativa de comandos para agentes Windows 0.1.14 ou superior, com captura limitada de stdout/stderr, timeout configurável até 300 segundos e encerramento da árvore de processos em expiração/cancelamento.
- Endpoints administrativos `POST /api/v1/devices/{id}/commands` e `GET /api/v1/devices/{id}/commands/{commandId}`, documentados no contrato OpenAPI, com retenção de resultados por 10 minutos e limite de 8 comandos simultâneos por dispositivo.
- Auditoria de abertura/encerramento de terminais e solicitação/conclusão de comandos remotos.
- Mensagens protobuf de terminal e execução remota adicionadas ao contrato agente-servidor.
- Painel de operações remotas na página de detalhes do dispositivo, com seleção de shell, terminal interativo em tela, execução de comandos e exibição de stdout/stderr/código de saída/duração.
- Testes automatizados de ponta a ponta do pipeline servidor-agente para terminal e comandos, além de testes Windows reais de ConPTY e execução de processos, incluindo ida e volta de caracteres acentuados em UTF-8.

### Alterado

- O limite de leitura do canal WebSocket do agente foi elevado para 1 MiB para comportar resultados completos de comandos com stdout/stderr limitados a 256 KiB por fluxo.
- O middleware de timeout HTTP passou a isentar upgrades WebSocket em geral, permitindo sessões interativas longas sem encerramento pelo timeout de requisições comuns.
- A remoção de um dispositivo passou a encerrar imediatamente o canal do agente, terminais interativos e comandos em execução associados, em vez de aguardar o próximo heartbeat.
- A versão declarada do contrato OpenAPI foi atualizada para acompanhar a versão 0.1.14.

## [0.1.13] — 2026-12-08

### Adicionado

- Configuração global `Atualização automática dos agentes` na página de configurações da interface administrativa, desativada por padrão em novas instalações e instalações atualizadas sem preferência gravada.
- Endpoints administrativos `GET /api/v1/server-settings` e `PUT /api/v1/server-settings`, documentados no contrato OpenAPI, para leitura e alteração de configurações gerais da instalação.
- Envio automático do comando de atualização quando um agente Windows aprovado, compatível e desatualizado se conecta ao servidor com a opção global ativada, ou quando um agente já conectado é aprovado.
- Auditoria da alteração das configurações do servidor e dos envios/falhas de entrega de atualizações automáticas.

### Alterado

- A atualização manual por dispositivo permanece disponível e passou a compartilhar o mesmo comando assinado usado pela atualização automática.
- A versão declarada do contrato OpenAPI foi atualizada para acompanhar a versão 0.1.13.

## [0.1.12] — 2026-12-08

### Adicionado

- Inventário de hardware e sistema operacional no agente Windows: arquitetura, modelo e núcleos lógicos de CPU, memória total, tempo de atividade, volumes fixos e interfaces/endereços de rede.
- Monitoramento básico no agente Windows com uso de CPU, memória, uso dos volumes fixos e taxas de recepção/transmissão de rede.
- Mensagens protobuf `InventoryReport` e `MetricsReport` no canal agente-servidor, com inventário inicial/atualizações periódicas e métricas aproximadamente a cada minuto.
- Persistência do inventário atual e das amostras recentes de métricas no SQLite, com retenção inicial de 24 horas, limite de 2880 amostras por dispositivo e limitação mínima de frequência no servidor para reduzir abuso ou crescimento excessivo.
- Endpoint `GET /api/v1/devices/{id}` com detalhes do dispositivo, inventário atual, métrica mais recente e histórico curto, documentado no contrato OpenAPI.
- Página de detalhes do dispositivo na interface administrativa, acessível pelo nome do dispositivo na listagem, com sistema/inventário, indicadores de CPU/memória/rede, gráficos de amostras recentes, discos e interfaces de rede.
- Aviso de aprovação enviado pelo canal do agente para habilitar imediatamente a telemetria quando um dispositivo conectado é aprovado.
- Evento de auditoria `device.inventory_received` quando o primeiro inventário de um dispositivo é persistido.

### Alterado

- Dispositivos pendentes continuam sem enviar inventário ou métricas; a coleta é habilitada somente após aprovação administrativa.
- A versão declarada do contrato OpenAPI foi atualizada para acompanhar a versão 0.1.12.

## [0.1.11] — 2026-12-08

### Adicionado

- Página **Configurações** (`#/configuracoes`) na interface administrativa, separando preferências do usuário logado de futuras configurações gerais do servidor.
- Preferências de interface por usuário persistidas no servidor: idioma em português (Brasil) ou inglês e tema claro, escuro ou acompanhando o sistema operacional.
- Endpoints `GET /api/v1/users/me/preferences` e `PUT /api/v1/users/me/preferences`, documentados no contrato OpenAPI, com validação e auditoria de alterações.
- Migração `000003_user_settings.sql` com armazenamento genérico de configurações por usuário para expansão futura.
- Infraestrutura inicial de internacionalização da interface administrativa e tradução para inglês.
- Filtros na listagem de dispositivos por texto, status e sistema operacional, com limpeza de filtros e contador de resultados.
- Filtro por status na listagem de códigos de ativação, exibindo inicialmente apenas códigos ativos e permitindo consultar todos, expirados, revogados ou esgotados.

### Alterado

- A interface administrativa passou a aplicar imediatamente o tema claro/escuro/sistema escolhido pelo usuário.
- Datas e números da interface passaram a usar o idioma selecionado nas preferências do usuário.
- A versão declarada do contrato OpenAPI foi atualizada para acompanhar a versão 0.1.11.

## [0.1.10] — 2026-12-08

### Adicionado

- Assistente interativo em português no MSI do servidor Windows, com tela inicial de informações operacionais, progresso visível durante a instalação e tela final explícita de sucesso.
- Opção final marcada por padrão para abrir a interface administrativa `http://localhost:8080` no navegador após uma instalação interativa bem-sucedida.

### Alterado

- O build Windows passou a baixar e usar as extensões WiX UI/Util 6.0.2 no cache local `.wix/`, mantendo instalações `/qn` silenciosas e sem abertura de navegador.

## [0.1.9] — 2026-12-08

### Adicionado

- Importação e restauração manual de backup pela interface administrativa, com upload de `.dmcbackup`, senha e confirmação textual obrigatória `RESTAURAR`.
- Restauração online do SQLite com validação criptográfica e estrutural, verificação de checksums, integridade física e chaves estrangeiras, checagem de compatibilidade de migrações, aplicação de migrações pendentes e snapshot temporário para rollback automático se a operação falhar.
- Endpoint administrativo `POST /api/v1/backups/import`, documentado no contrato OpenAPI, com auditoria de importação e falhas sem registrar a senha.
- Desconexão de agentes ativos após restauração para forçar reautenticação contra as identidades recuperadas.

### Alterado

- O script `tools/build-windows-installers.ps1` passou a mover automaticamente MSIs, arquivos `.sha256` e `.wixpdb` de versões anteriores de `dist/` para `dist/versoes-anteriores/` no início de cada build, mantendo o histórico de pacotes sem acumular arquivos na pasta dos instaladores finais.
- O script auxiliar `tools/instalar-agente-lab.cmd` passou a ter sua versão de MSI substituída automaticamente durante o build, evitando que o arquivo copiado para `dist/` procure uma versão antiga do agente.

## [0.1.8] — 2026-12-08

### Alterado

- A interface administrativa foi reorganizada em páginas especializadas: a visão geral passou a ser um dashboard resumido com contadores e atalhos, e as operações foram movidas para as páginas dedicadas **Dispositivos** (`#/dispositivos`), **Gerenciamento de códigos** (`#/codigos`) e **Avançado** (`#/avancado`, backup e verificação). A página de auditoria permanece em `#/auditoria`.

## [0.1.7] — 2026-12-08

### Adicionado

- Gerenciamento de códigos de ativação na interface administrativa: listagem de códigos criados com status (ativo, expirado, esgotado ou revogado), contagem de usos, validade e data de criação, sem nunca expor o código em claro nem seu hash.
- Endpoints administrativos `GET /api/v1/enrollment-codes`, `DELETE /api/v1/enrollment-codes/{id}` (revogação) e `POST /api/v1/enrollment-codes/{id}/extend` (extensão de validade), documentados no contrato OpenAPI.
- Auditoria de revogação e extensão de códigos de ativação.

## [0.1.6] — 2026-12-08

### Adicionado

- Backup manual criptografado pela interface administrativa, com download de arquivo `.dmcbackup` protegido por senha local informada apenas no momento da exportação.
- Verificação administrativa de backups com validação de senha, autenticidade de chunks, manifesto, SHA-256/tamanho do banco e da configuração, além de `PRAGMA integrity_check` no SQLite.
- Formato binário `DMCBKUP1` em streaming/chunks com XChaCha20-Poly1305, chave derivada por Argon2id e autenticação de índice/final de chunk contra reordenação e truncamento silencioso.
- Snapshot online consistente do SQLite por `VACUUM INTO`, incluindo configuração efetiva do servidor e manifesto com versão, data, migrações e checksums.
- Endpoints administrativos `POST /api/v1/backups/export` e `POST /api/v1/backups/verify`, documentados no contrato OpenAPI.
- Registro de auditoria para exportação, verificação e falhas dessas operações, sem registrar a senha do backup.

### Alterado

- O build Windows passou a copiar automaticamente `tools/instalar-agente-lab.cmd` para `dist/`, mantendo o assistente de instalação junto do MSI gerado.
- Arquivos `*.dmcbackup` passaram a ser ignorados pelo Git como proteção adicional contra commit acidental de backups, mesmo criptografados.

### Corrigido

- O script auxiliar `tools/instalar-agente-lab.cmd` passa a preservar o código de ativação ao reexecutar a si mesmo com elevação UAC; anteriormente a expansão de variável do batch dentro do bloco `if` fazia o PowerShell receber `ArgumentList` vazio.

## [0.1.5] — 2026-12-08

### Adicionado

- Códigos de ativação reutilizáveis com limite máximo de usos configurável entre 1 e 10000, mantendo uso único como padrão.
- Campos de validade e número máximo de usos na geração de códigos pela interface administrativa.
- Script auxiliar `tools/instalar-agente-lab.cmd` para instalação assistida do agente Windows no laboratório, com servidor, versão do MSI e propriedades silenciosas já configuradas.
- Modo totalmente silencioso `instalar-agente-lab.cmd CODIGO /qn` e suporte às variáveis `DEPLOYMENT_ENROLLMENTCODE` e `DMC_ENROLLMENT_CODE` para implantação por GPO/script.

### Alterado

- Autorregistros criados com códigos reutilizáveis continuam entrando como aguardando autorização; a aprovação manual permanece obrigatória antes da administração do dispositivo.
- Cada autorregistro bem-sucedido consome permanentemente um uso do código, sem restauração automática em caso de rejeição/remoção do dispositivo pendente.

## [0.1.4] — 2026-12-08

### Adicionado

- Atualização remota de agentes Windows compatíveis solicitada manualmente pela interface administrativa.
- Botão de atualização exibido somente para dispositivos Windows online, aprovados, com versão de agente compatível e inferior ao pacote distribuído pelo servidor.
- Endpoints `/api/v1/agent-updates/current` e `/api/v1/agent-updates/windows/x64/download`.
- Endpoint administrativo `POST /api/v1/devices/{id}/update-agent` para entrega imediata do comando pelo canal WebSocket.
- Novas mensagens Protocol Buffers `UpdateAgentCommand` e `UpdateAgentStatus` no canal agente-servidor.
- Hub interno de sessões de agentes no servidor para envio autenticado de comandos a dispositivos conectados.
- Manifesto de atualização assinado com Ed25519, contendo versão, plataforma, arquitetura, nome do arquivo, tamanho e SHA-256.
- JSON Schema do manifesto em `contracts/jsonschema/agent-update-manifest.schema.json`.
- Pacote MSI do agente embutido no instalador do servidor para distribuição controlada de atualizações.
- Ferramenta local `dmc-update-sign` para gerar/chamar a chave Ed25519 de desenvolvimento e assinar manifestos sem armazenar chave privada no repositório.
- Arquivos `*-signing-key.json` passaram a ser ignorados pelo Git como proteção adicional contra commit acidental de chaves.
- Verificação no agente de anti-rollback, assinatura Ed25519, SHA-256, tamanho e origem relativa ao servidor configurado antes de instalar o MSI.
- Execução silenciosa desacoplada do MSI de atualização no Windows, com tentativa de reiniciar o serviço antigo se a instalação falhar.
- Registro de auditoria para solicitação de atualização e estados reportados pelo agente.
- Teste de integração cobrindo manifesto, comando WebSocket e download do pacote.
- Teste de download verificado do pacote no núcleo do agente.

### Alterado

- O contrato OpenAPI passou a documentar os endpoints de atualização de agentes.
- O build Windows passou a assinar o pacote de atualização e embutir o pacote mais recente do agente no MSI do servidor.
- O botão de atualização não é exibido para agentes 0.1.3 ou anteriores, porque essas versões não possuem receptor do comando remoto; elas precisam ser atualizadas manualmente uma vez.
- Quando `update_root` está ausente em configurações antigas, o servidor passa a procurar o diretório `updates` ao lado do executável, preservando a capacidade de atualização após upgrade MSI.

## [0.1.3] — 2026-12-07

### Alterado

- O agente Windows passou a reler arquivo de configuração e registro durante novas tentativas de autorregistro.
- O agente passou a perceber automaticamente enrollment manual concluído depois que o serviço já estava em execução.
- O intervalo entre falhas de autorregistro passou a usar backoff progressivo de 10 segundos até o limite de 60 segundos.
- O log de falha do autorregistro passou a informar o tempo até a próxima tentativa.
- O runbook de instalação passou a explicar o comportamento assíncrono do enrollment e a correção de código inválido.

### Corrigido

- Melhorada a recuperação de instalações silenciosas quando o código de ativação inicial informado está incorreto.

## [0.1.2] — 2026-12-07

### Adicionado

- A API `/api/v1/health` passou a retornar a versão do servidor.
- A interface administrativa passou a exibir a versão do servidor no cabeçalho.
- Teste automatizado para verificar a versão exposta pelo health check.
- Orientação de instalação MSI a partir de disco local em vez de unidade mapeada.
- Orientação de diagnóstico e correção de sincronização NTP quando `MaxAllowedPhaseOffset` impede a correção do relógio.

## [0.1.1] — 2026-12-07

### Corrigido

- Códigos TOTP passaram a ser validados ignorando espaços e quebras de linha de formatação.
- A interface passou a remover espaços do código MFA antes do envio.
- O QR code/URL otpauth passou a declarar explicitamente SHA1, 6 dígitos e período de 30 segundos ao reutilizar um segredo MFA pendente.
- Adicionados testes de compatibilidade e parsing de URL TOTP.
- O runbook passou a documentar verificação de relógio, tipo de conta TOTP e parâmetros esperados pelo autenticador.

## [0.1.0] — 2026-12-07

### Adicionado

- Primeira versão instalável de laboratório do servidor DMC para Windows.
- Primeira versão instalável de laboratório do agente DMC para Windows.
- Backend Go com configuração, logging estruturado, SQLite WAL, migrações embutidas e sqlc.
- API `/api/v1` com bootstrap, autenticação local, sessões, MFA TOTP, dispositivos, enrollment e auditoria.
- Interface administrativa React/Vite/TypeScript/Tailwind com primeiro acesso, login, MFA, dashboard, dispositivos e auditoria.
- Criação de códigos de ativação de uso único.
- Autorregistro de agentes com entrada inicial em `PENDING_APPROVAL`.
- Aprovação, rejeição e remoção de dispositivos pela interface web.
- Canal persistente WebSocket com Protocol Buffers.
- Autenticação de agente por desafio Ed25519.
- Heartbeat e marcação online/offline.
- Agente Windows executável como serviço `DMCAgent`.
- Servidor Windows executável como serviço `DMCServer`.
- Instaladores MSI `per-machine` com `UpgradeCode` estável e `MajorUpgrade`.
- Instalação silenciosa do agente usando propriedades MSI `SERVERURL`, `ENROLLMENTCODE` e `ALLOWINSECUREHTTP`.
- Persistência de dados em `C:\ProgramData\Anducore\DMC\`.
- Interface web servida pelo próprio servidor instalado.
- Regra de firewall para a porta TCP 8080 do servidor.
- Hashes SHA-256 dos instaladores.
