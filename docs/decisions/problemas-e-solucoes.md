# Problemas, contornos e soluções — Anducore DMC

Este arquivo registra falhas, problemas operacionais, limitações encontradas e soluções aplicadas. O objetivo é preservar o contexto de decisões futuras: deve ser possível entender por que uma direção foi escolhida em vez de outra.

Não use este arquivo para marcos bem-sucedidos; eles ficam em `docs/project/marcos-alcancados.md`. Alterações por versão ficam em `CHANGELOG.md`.

## 2026-12-28 — `ALTER TABLE ... RENAME TO` reescreve silenciosamente as FKs de todas as tabelas referentes; migrações que recriam tabelas usam `CREATE new → INSERT → DROP → RENAME`

**Contexto.** A migração `000031_user_role_manager.sql` precisava ampliar o CHECK de `users.role` para aceitar `manager`. Como o SQLite não altera CHECK in-place, a primeira versão seguiu o padrão clássico de reconstrução: `ALTER TABLE users RENAME TO users_old` → recriar `users` com o novo CHECK → `INSERT ... SELECT` → `DROP users_old`. A migração executava sem erro, mas toda tentativa de login passou a falhar com 500 e `no such table: main.users_old` — a falha só aparecia em runtime, fora da transação.

**Causa raiz.** Com `PRAGMA foreign_keys=ON`, o `RENAME` reescreve automaticamente a cláusula `REFERENCES users` de **todas** as demais tabelas (`sessions`, `audit_events`, concessões, anotações, trabalhos etc.) para apontarem para `users_old`. Quando `users_old` é removida, essas FKs ficam pendentes de uma tabela inexistente e qualquer `INSERT`/`SELECT` com checagem referencial quebra. Experimentos mostraram que nem `PRAGMA legacy_alter_table=ON` nem `foreign_keys=OFF` **dentro da transação da migração** impedem a reescrita — o executor de migrações abre a transação antes, e esses pragmas não têm efeito retroativo sobre o DDL já compilado.

**Solução.** Inverter a ordem para nunca renomear a tabela referenciada: `CREATE TABLE users_new` (schema novo) → `INSERT INTO users_new SELECT * FROM users` → `DROP TABLE users` → `ALTER TABLE users_new RENAME TO users`, tudo na transação com `PRAGMA defer_foreign_keys = ON`. Como a tabela original é removida antes do rename e as outras tabelas continuam referenciando o nome `users`, nenhuma FK é reescrita e as referências ficam válidas ao final — o `defer_foreign_keys` apenas adia a validação para o commit. Regra prática: **em reconstruções de tabela com FKs entrantes, sempre criar a tabela nova com nome provisório e renomeá-la por último, nunca renomear a tabela original.**

## 2026-12-25 — Raiz XWayland do WSLg não é capturável por `GetImage`; ensaio de desktop Linux usa Xvfb

**Contexto.** Na validação da 0.8.5 (controle Linux X11 + seleção de monitor RandR) o laboratório escolhido foi o WSL Ubuntu local — a distro roda sob o WSLg, que expõe `DISPLAY=:0` via XWayland e `WAYLAND_DISPLAY=wayland-0` via Weston. O helper X11 conectava normalmente (fallback sem cookie Xauthority aceito pelo servidor), mas toda captura morria com `BadMatch` de `GetImage` — inclusive em regiões minúsculas (10×10), provando que a falha não era de geometria.

**Causa raiz.** A janela raiz do XWayland no WSLg é um placeholder sem backing — o compositor Weston renderiza fora do X, então `GetImage` sobre a raiz não tem framebuffer para ler. Não é defeito do produto; qualquer cliente X11 que tente ler a raiz (como faria um agente DMC dentro do WSL) encontra a mesma parede. Efeito prático: **sessões gráficas em WSL não são capturáveis/streamáveis pelo pipeline X11 nesta etapa** — a recusa de Wayland já existente permanece, e a XWayland do WSLg falha explicitamente no ponto de leitura.

**Contorno adotado.** O ensaio rodou sobre `Xvfb` (`:99` via TCP, `-nolisten unix` por causa do mount read-only do `/tmp/.X11-unix` do WSLg): servidor X real com RandR (output `screen`, 1600×900) e XTEST funcionais. Com ele, todo o caminho foi exercido — captura estática, streaming nas seleções `all`/`primary`/nomeada, `mouse_move` com ponteiro verificado fisicamente por `QueryPointer` e injeção de tecla.

**Correção aproveitada no produto.** A investigação também expôs que `ScreenInfo.WidthInPixels/HeightInPixels` pode divergir do drawable real em raízes compostas — captura estática e helper de streaming passaram a ler as dimensões via `GetGeometry` (`x11capture_linux.go`, `streamhelper_linux.go`), que reflete o tamanho efetivo do drawable em qualquer servidor.

**Revalidação.** Quando o operador retornar, o ensaio se repete numa estação Linux real (X11 físico e Wayland), incluindo a matriz multi-monitor — WSL continua útil como cenário de cliente no caso de `Xvfb`/`Xvnc`-like, mas não substitui a máquina real.

## 2026-12-23 — Injeção de input H.264 perdia rajadas: parser de stdin do helper Rust descartava mensagens concatenadas

**Contexto.** O ensaio UAC desta data deixou a ressalva "teclado no desktop remoto segue não confirmado" (`Alt+N` sem efeito) e a operação em sessão interativa mostrava cliques que "não pegavam" dentro de janelas enquanto outros funcionavam (taskbar, prompt UAC). A investigação ponta a ponta — viewer instrumentado mostrando `WebSocket.send`, log de relé adicionado temporariamente no servidor, cursor real lido por `GetCursorPos` — mostrou o canal inteiro correto (viewer → servidor → agente → stdin do helper), mas efeitos intermitentes.

**Causa raiz.** A thread de controle do helper Rust (`stream-h264/src/main.rs`) lia o stdin e parseava o buffer inteiro com `serde_json::from_slice::<Value>` — que exige **um único valor** no slice. Quando o pipe do Windows coalescia várias mensagens de controle num mesmo `read()` (o agente grava uma linha JSON por evento), o parse falhava com `TrailingCharacters` — erro que não é `is_eof()` e caía no caminho de ressincronização, que remove **um byte** por iteração. Resultado: das N mensagens concatenadas só a última sobrevivia; as anteriores eram destruídas byte a byte. O desserializador de stream correto (`into_iter::<Value>` + `byte_offset`) já existia no código, mas só era alcançado depois da guarda quebrada.

**Sintomas que isso explica.** (1) `Alt+N` no prompt UAC: quatro transições de tecla coalescidas → só a última (Alt up) injetada; (2) cliques intermitentes: `mousedown`+`mouseup` no mesmo read → só o `up` injetado → nenhum clique; quando o split do pipe separava os dois, o clique funcionava — daí o comportamento "às vezes pega"; (3) `mousemove` parecia funcionar porque só a posição mais recente importa — o bug era invisível para movimento. Reprodução mínima: seis eventos de tecla enviados no mesmo tick digitavam só o primeiro caractere; com 120 ms entre eventos (um `read()` por mensagem), todos digitavam.

**Correção.** O parser passa a usar o `StreamDeserializer` como fonte primária: cada `next()` consome exatamente um valor e `byte_offset` indica quantos bytes drenar do buffer; `Some(Err(e))` com `e.is_eof()` aguarda mais dados (mensagem parcial) e erro não-EOF mantém o ressincronismo byte a byte para ruído real. O helper Go do pipeline jpeg-tiles já usava `json.Decoder` de stream — comportamento idêntico pretendido, só o Rust tinha o defeito.

**Validação em campo (mesma sessão).** Binário corrigido instalado sobre o agente 0.8.0 da estação (`dmc-stream-h264.exe` em `Program Files`, via terminal remoto SYSTEM, backup `.bak`): rajada de 6 eventos de tecla num tick digitou `fgh` íntegra no Notepad; clique `down`+`up` no mesmo tick abriu o menu "Arquivo" (UIA `Expanded`, cursor em 69,83 vs alvo 70,84 — coordenadas exatas); `Escape` fechou o menu. O achado estrutural do ensaio permanece: em estações onde agente e visualizador dividem a máquina, o cursor injetado caindo sobre a janela do próprio visualizador gera eventos reais que voltam como input — loop de feedback de coordenadas; em uso real (máquinas distintas) não se aplica.

## 2026-12-23 — Relay transacional migrado de Titan (caixa) para Brevo (serviço dedicado) na fase beta

**Contexto.** A spec do portal (§11) fixa Postmark como provedor transacional da primeira versão pública "ou provedor SMTP/API equivalente" — a caixa Titan `support@anducore.com` era reconhecidamente provisória ("suficiente para os testes atuais, mas não substitui a decisão"). Antes de abrir o beta fechado com convites reais, o operador decidiu antecipar a mudança para um serviço transacional dedicado **gratuito**: Brevo (free tier de 300 e-mails/dia, sede UE), com Resend (3.000/mês) como segunda opção registrada; Postmark ou equivalente pago fica adiado para o lançamento final, quando a escolha paga será revista.

**O que foi feito.** Conta Brevo criada e verificada (e-mail + SMS); SMTP key `Anducore Portal API` gerada em *Settings → SMTP & API* (login `ca7d75001@smtp-brevo.com`, servidor `smtp-relay.brevo.com:587`, STARTTLS — modo `smtp` já existente no `Sender` do portal-api, zero código). Na VPS: `/opt/anducore-portal/secrets/smtp-password` passou a conter a SMTP key; `.env` atualizado (`PORTAL_SMTP_HOST`, `PORTAL_SMTP_USERNAME` e os pares `BACKUP_ALERT_SMTP_*`, que reutilizam o mesmo relay); `portal-api`, `portal-backup` e `portal-monitor` recriados healthy. `PORTAL_EMAIL_FROM` permanece `Anducore DMC <support@anducore.com>` — o remetente já está verificado no Brevo. Fontes duráveis atualizadas: `group_vars/all/vars.yml`, `vault.yml.example`, `.env.example` e os runbooks.

**DNS — autenticação do domínio.** O Brevo exige 4 registros em `anducore.com` (adicionar na zona Hostgator): TXT `@` = `brevo-code:2cee44d07fb3054b36d34f94f0cd2661` (verificação), CNAME `brevo1._domainkey` → `b1.anducore-com.dkim.brevo.com`, CNAME `brevo2._domainkey` → `b2.anducore-com.dkim.brevo.com` (DKIM) e TXT `_dmarc` = `v=DMARC1; p=none; rua=mailto:rua@dmarc.brevo.com`. O Brevo **não** exige `include:` no SPF — o registro único `v=spf1 include:spf.titan.email ~all` permanece intacto (requisito de SPF único preservado; a Titan segue só como MX/caixa de recebimento de `support@`).

**Pendências.** (1) Aguardar propagação dos registros e clicar *Verify records → Authenticate domain* no painel Brevo; (2) teste real de entrega (confirmação de conta ou formulário de suporte); (3) atualizar `vault_smtp_password` no `vault.yml` cifrado com a SMTP key (exige a senha do vault na próxima convergência Ansible — o arquivo da VPS já está correto); (4) endurecimento opcional disponível: *Security → Authorized IPs* permite restringir os IPs que usam as SMTP keys.

## 2026-12-23 — Verificação formal do prompt UAC em secure desktop: stream segue o desktop e cliques respondem o prompt (fecha a lacuna dos R0.1/R0.2)

**Contexto.** As entradas R0.1 (KB5080542) e R0.2 (paridade H.264) deixaram a mesma ressalva pendente: nenhuma estação disponível tinha `PromptOnSecureDesktop=1`, então o prompt UAC real nunca havia sido exercido — só SAS e tela de logon. A estação OMEN (Windows 11 Home 26H2 build 26300, mesma build pós-hardening) foi habilitada com a configuração padrão de fábrica — `PromptOnSecureDesktop=1`, `EnableLUA=1`, `ConsentPromptBehaviorAdmin=5` — e recebeu o agente 0.8.0 de produção (MSI) ligado a um servidor DMC de desenvolvimento em `127.0.0.1:8080`. Diferente dos ensaios anteriores, desta vez **não houve sonda**: a validação foi ponta a ponta pelo produto — console do admin no navegador, sessão H.264 (`windows_mf_h264_helper`), controle habilitado, elevação disparada de dentro da própria sessão do usuário (`Start-Process -Verb RunAs` em integridade média).

**Resultados medidos.**

| Superfície | Ação do operador | Resultado |
|---|---|---|
| Desktop seguro — frames | elevação disparada, `consent.exe` ativo | prompt UAC visível e animado no stream H.264 (fundo azul do Winlogon + diálogo "Controle de Conta de Usuário"), ~15 fps sustentados via fallback GDI — DXGI inerte no seguro, como previsto |
| Prompt UAC — recusa | clique em "Não" pelo visualizador | `consent.exe` encerrado, `Start-Process` retornou `0x80131509` (cancelado pelo usuário), retorno ao desktop `default` sem tela preta nem perda do stream |
| Prompt UAC — aprovação | clique em "Sim" pelo visualizador | `ELEVATED:ok`, `cmd.exe` elevado ("Administrador: ...") abriu no desktop remoto visível |
| Prompt UAC — acelerador de teclado | `Alt+N` enviado pelo visualizador | **sem efeito** — o prompt só respondeu ao clique de mouse; teclado no caminho de injeção do desktop remoto segue não confirmado nesta build (o canal de terminal remoto digita normalmente, mas é um caminho distinto — ConPTY, não injeção no desktop). **Resolvido no mesmo dia**: causa raiz era o parser de stdin do helper Rust perdendo mensagens concatenadas — ver a entrada do parser logo acima |
| Encerramento | "Encerrar visualização" | sessão e helper encerrados limpos |

**Conclusão.** A lacuna dos R0.1/R0.2 está fechada: no cenário de uso real (operador remoto em estação com UAC padrão de fábrica), o stream H.264 acompanha o desktop seguro e o input de mouse alcança e processa o prompt UAC nos dois sentidos (aprovar e recusar). Combinado com a prova anterior do campo PIN, a cadeia de autenticação/elevação está coberta na build 26300. **Ressalva aberta:** injeção de teclado no desktop remoto (chords `Alt+letra`, e por extensão campos de senha tipo prompt UAC de credenciais de usuário comum) não foi confirmada nesta build — só mouse está provado de ponta a ponta; verificar se o visualizador/agente já repassam eventos de tecla antes de depender deles em fluxos de credencial.

**Notas de ambiente.** (1) A estação já tinha agente de um laboratório antigo: o MSI preserva `dmc-agent.json` existente e **ignora** as propriedades de enrollment — repontar config manual + reiniciar o serviço bastou. (2) Aprovação exige licença mesmo em servidor `development`: a ativação foi feita contra um portal de licenças fake local (mesmo modelo do `licensing_test.go` — issuer Ed25519 dedicado apontado em `license_portal_url`/`license_public_key`). (3) Selo "PDR/DNL" no canto do stream durante o desktop seguro corrobora a indicação de sessão renderizada nos frames.

## 2026-12-23 — Paridade H.264 com desktop seguro/UAC/tela de logon no helper Rust (R0.2 da 0.8.x)

**Contexto.** O pipeline jpeg-tiles (helper Go) acompanha o desktop de input desde a 0.6.6 — `OpenInputDesktop`/`SetThreadDesktop` por frame, com realocação dos objetos GDI a cada troca —, mas o pipeline preferencial WebRTC/H.264 (helper Rust/Media Foundation) não tinha o porte: capturava apenas o desktop `default` e, durante UAC, tela SAS ou logon, produzia tela preta ou congelava sem perda de controle documentada. O R0.1 (entrada acima) já havia provado que o KB5080542 não exige novo mecanismo — o problema restante era exclusivamente de arquitetura do helper.

**Decisão de desenho.** Porte do `followInputDesktop` para Rust em vez de fallback automático para jpeg-tiles. O fallback exigiria orquestração de troca de codec no meio da sessão (helper novo, protocolo novo, decodificador novo no visualizador) — complexidade maior e caminho de input diferente; o porte preserva transporte, controle e continuidade da sessão com o desenho já validado em campo. Dois fatos técnicos moldaram a implementação:

1. **DXGI Desktop Duplication não opera sobre o desktop seguro** — fora do `default` o backend é sempre GDI BitBlt (o mesmo caminho que o modo `all` já usa por decisão do ADR 0006). O helper alterna DXGI↔GDI conforme o desktop de input, recriando o backend por inteiro em cada transição: DCs e o duplicador pertencem ao desktop em que foram criados e leem o desktop errado após a troca — a mesma lição da tela preta da 0.7.5, só que aqui a recriação é do objeto todo porque não há pool de objetos a preservar entre backends diferentes.
2. **O vínculo de desktop é por thread e o helper Rust tem dois threads relevantes** — o loop de captura e o leitor de stdin (que executa `input::inject`). Cada um chama `follow_input_desktop` na própria thread (a injeção por evento, como o `input_windows.go`); não existe equivalente do `runtime.LockOSThread` porque threads Rust não migram como goroutines.

**Regras herdadas sem re-derivação.** A máscara do `OpenInputDesktop` inclui `DESKTOP_JOURNALPLAYBACK` (sem ela o `SendInput` é negado após anexação — achado da 0.7.0) e a decisão de troca compara o **desktop real da thread** (`GetThreadDesktop`), nunca cache — `SetThreadDesktop` redundante corrompe a capacidade de injeção permanentemente (achado da 0.7.1). Falha `dxgi_failed` só é marcada quando o erro acontece com o desktop de input ainda em `default` — erro causado pela própria transição não pode condenar o DXGI na volta — e a flag zera em cada retorno ao `default`, limitando o custo a uma tentativa de construtor por transição. A primeira captura após troca de desktop força IDR para o decodificador receber referência válida imediata.

**Validação de campo (estação Windows 11 build 26300).** Sonda descartável replicando `streamspawn_h264_windows.go` — token SYSTEM do winlogon duplicado/retargetado, `CreateProcessAsUser` em `winsta0\default` com pipes — alimentou a config inicial e parseou os quadros `[len][json][payload]`. Cronologia real: frames DXGI fluindo → serviço SCM disparou `SendSAS` → stderr do helper registrou `desktop de input: Default → Winlogon — recriando captura` + `captura: GDI no desktop de input Winlogon` → primeiro quadro GDI foi um keyframe de 143 KB (a tela SAS) → frames contínuos durante todo o período seguro → `Winlogon → Default` → `captura: DXGI Desktop Duplication` restaurada → `stop` encerrou com exit 0. Injeção pelo canal do helper (Escape) operou durante a transição. Nenhuma morte, nenhuma tela preta, `dxgi_failed` restaurado corretamente — o DXGI voltou a ser construído no desktop normal.

**Limitações restantes.** Seleção de monitor individual (`\\.\DISPLAYn`) sobre o desktop seguro depende das métricas que a sessão expõe no desktop Winlogon — a geometria publicada segue o que `resolve()` retorna naquele contexto, mesmo critério do helper Go; o cenário prático de logon/UAC é monitor primário, coberto. Prompt UAC em secure desktop segue não exercido nesta estação (`PromptOnSecureDesktop=0`), idem R0.1 — o mecanismo é o mesmo do logon/SAS, mas fica a verificação formal quando houver estação com o prompt habilitado.

## 2026-12-23 — Validação de campo do endurecimento de credenciais (KB5080542): injeção ainda alcança o desktop seguro (R0.1 da 0.8.x)

**Contexto.** O roadmap 0.8.x (item R0.1) pedia medir o efeito real do hardening de credenciais do Windows (KB5080542/CVE-2026-20824, janelas de autenticação só aceitam input de fontes locais confiáveis: teclado físico, apps UIAccess assinados ou **aplicativos elevados** como mitigação temporária) sobre o mecanismo do agente. A preocupação era que `SendInput` passasse a ser descartado em campos de credenciais, quebrando o controle remoto em diálogos de senha.

**Método.** Estação Windows 11 Home build 26300 (hotfixes até dez/2026 — pós-hardening). Duas sondas descartáveis fora do repositório: (1) script PowerShell com `SendInput` + clique sintético, executado em integridade média e depois elevada (High IL), contra o diálogo CredUI clássico (`Get-Credential`, classe `#32770`, campo usuário = `Edit` dentro de `ComboBoxEx`); (2) binário Go que espelha fielmente `streamspawn_windows.go`: tarefa agendada SYSTEM (sessão 0) abre o token do `winlogon.exe`, duplica e dispara filho por `CreateProcessAsUser` no desktop `winsta0\winlogon` — mesmo contexto do helper do agente — com captura GDI (mesmo mecanismo de streaming) como evidência visual. Um serviço temporário SCM disparou `SendSAS(FALSE)` com `SoftwareSASGeneration` temporário, replicando o Ctrl+Alt+Del remoto; clique injetado em "Bloquear" produziu a tela de logon real.

**Resultados medidos.**

| Superfície | Contexto do injetor | Resultado |
|---|---|---|
| Diálogo CredUI (desktop padrão) | Medium IL e High IL | input injetado alcança o campo de usuário — `MED_OK_42`/`PROBE_USER_9` confirmados por `WM_GETTEXT` |
| Tela SAS (desktop winlogon) | SYSTEM na sessão, desktop `winsta0\winlogon` | `SendInput` aceito; Enter injetado ativou a opção focada e clique injetado selecionou "Bloquear" |
| Tela de logon — campo PIN (secure desktop) | idem | **caracteres injetados renderizaram bullets no campo PIN e o Enter submeteu → "PIN incorreto. Tente novamente."** — a cadeia de autenticação processou o input como tentativa real |
| `SendInput` fora do desktop de input | filho preso ao winlogon com input em Default | `ERROR_ACCESS_DENIED` — comportamento esperado e inalterado |

**Conclusão.** Na build 26300 o desenho atual do agente permanece válido: o helper SYSTEM-in-session continua na categoria "aplicativo elevado" que a Microsoft mantém como mitigação, e input injetado alcança tanto diálogos de credenciais no desktop padrão quanto o campo de PIN do secure desktop. Nenhum ajuste de mecanismo é exigido para R0.2 por causa deste KB — a frente pode concentrar-se na paridade de desktop-following do helper H.264. **Limitações do ensaio:** prompt UAC em secure desktop não exercido (estação tem `PromptOnSecureDesktop=0`/`ConsentPromptBehaviorAdmin=0` — elevação silenciosa, sem diálogo); `SendSAS` só foi honrado de um serviço SCM real, confirmando a lição já registrada ("filho de serviço não é serviço" — tarefa agendada SYSTEM não basta); o efeito do KB deve ser reavaliado quando a Microsoft remover a mitigação temporária — o caminho definitivo continua sendo um credential provider dedicado, já previsto na trilha.

**Achados incidentais.** (1) `LockWorkStation` retornou sucesso nesta estação sem trocar o desktop de input (tarefa SYSTEM, Win+L injetado e chamada direta, todos idem) — o bloqueio efetivo só foi obtido pela opção "Bloquear" da tela SAS; causa a investigar se a estação exibe comportamento análogo em uso físico. (2) O primeiro ensaio indicou falso negativo por leitura de campo `ES_PASSWORD` via `WM_GETTEXT` (sempre vazio entre processos) — o observável correto é campo de usuário em texto ou evidência visual. (3) Filho spawnado com `CREATE_NEW_CONSOLE` vira foreground no desktop seguro e engole o próprio input injetado — espelha a razão de o helper real usar `CREATE_NO_WINDOW`.

## 2026-12-22 — Multi-monitor não é “recortar a tela”: ordem DXGI, DPI awareness e input não podiam ser presumidos

**Problema.** A evolução do desktop remoto para monitores múltiplos expôs três armadilhas que não aparecem em uma estação simples. Primeiro, a ordem de adaptadores/saídas DXGI não é uma ordem lógica de monitores: escolher a “saída zero” ou usar índice de enumeração poderia capturar uma tela diferente da primária ou do monitor pedido. Segundo, o desktop virtual do Windows usa coordenadas assinadas — monitores à esquerda ou acima do primário têm origem negativa — e medidas por `GetSystemMetrics` dependem do modo DPI-aware do processo, podendo divergir dos pixels reais usados por GDI/input. Terceiro, o input histórico presumia uma geometria implícita: frações do vídeo eram aplicadas à área virtual inteira. Recortar a captura sem mudar essa tradução faria cliques caírem deslocados ou em outro monitor; saturar coordenadas inválidas para a borda transformaria erro de cliente em ação real dentro da máquina remota.

**Solução aplicada (0.7.8).** A enumeração de displays foi centralizada e passou a incluir nome de dispositivo, posição virtual, resolução, primário, DPI e escala; o primário é reconhecido pela invariante de origem `(0,0)`, não por ordem de enumeração, e seleções individuais são casadas pelo nome de dispositivo contra a topologia viva. A área virtual do modo `all` é calculada pela união dos monitores em pixels reais. Captura e injeção passaram a compartilhar uma geometria publicada explicitamente: frações do vídeo viram pixels da região, somam a origem assinada e só então são normalizadas para `MOUSEEVENTF_VIRTUALDESK`. Frações fora de `[0,1]`, NaN/infinito, geometria ausente ou incompatível são rejeitadas, nunca aproximadas. Saídas DXGI rotacionadas usam fallback GDI em vez de arriscar orientação errada, e a seleção fica fixa durante a sessão para impedir mistura de espaços de coordenadas. Na revisão final, o canal de cursor recebeu a mesma correção de espaço físico: seu thread passa a usar awareness por monitor e a posição é lida por `GetPhysicalCursorPos`, porque o processo principal do agente não é globalmente DPI-aware e poderia reportar coordenadas virtualizadas incompatíveis com a captura. A mesma revisão corrigiu a leitura dos metadados DXGI: dirty rects são locais à saída duplicada — não coordenadas absolutas do desktop virtual — e move rects não aparecem nesses dirty rects, de modo que origem e destino precisam ser recopiados; antes, a otimização incremental cobria somente o destino e podia deixar pixels obsoletos na imagem acumulada.

**Lições registradas.** (1) Em topologia de vídeo, ordem de enumeração é detalhe de implementação, não semântica de usuário; invariantes físicas do desktop — como a origem `(0,0)` do primário — são a única base segura quando não há identidade persistente confiável. (2) Qualquer métrica Win32 afetada por DPI awareness precisa ser validada no contexto real do processo e do thread; centralizar a enumeração evitou que inventário, captura, cursor e input tivessem quatro interpretações diferentes. A existência de `GetPhysicalCursorPos` também não dispensa revisar o awareness do chamador em cenários legados/mistos. (3) Para input remoto, “corrigir” uma coordenada inválida é pior que descartá-la: clamp transforma um defeito de protocolo em uma ação potencialmente perigosa, enquanto rejeição é fail-closed. (4) A otimização DXGI multi-output foi deliberadamente adiada porque corretude geométrica é pré-requisito estrutural; GDI no modo `all` é mais caro, mas produz uma geometria única e auditável antes de introduzir composição multi-adaptador. (5) Otimizações baseadas em metadados de compositor precisam ser conferidas contra a implementação de referência e a documentação exata do espaço de coordenadas: “rect sujo” e “rect movido” não são sinônimos, e omitir a origem de um movimento é uma corrupção silenciosa de imagem, não apenas ineficiência.

## 2026-12-22 — A causa raiz definitiva da tela preta: a corrida entre injeção e captura no thread único

**Problema.** Validação de campo da 0.7.4: com o reparo de keyframe cobrindo agora também os descartes do visualizador, o sintoma persistia no cenário do Ctrl+Alt+Del — mas com uma diferença reveladora: o prompt de UAC passou a recuperar em menos de um segundo (o reparo de transporte funcionando), enquanto a tela de segurança cancelada continuava preta para sempre. Mesma transição de desktop, resultados opostos — a variável oculta não era a transição.

**Causa raiz.** A reprodução ponta a ponta em laboratório (servidor dev 0.7.4, agente de produção, visualizador em modo compatibilidade TCP/jpeg-tiles — `webrtc_udp_port: 0` no servidor força o pipeline do cenário de campo) finalmente reproduziu o sintoma com controle total das variáveis e expôs o contraste decisivo: cancelar a tela de segurança com **Esc físico** recuperava o vídeo; cancelar **clicando no botão "Cancelar" pelo visualizador** — a única forma disponível para o operador remoto — travava preto permanentemente, com frames fluindo estruturalmente saudáveis (pixels genuinamente pretos, nenhum erro, helper vivo). A causa estava numa corrida dentro do único thread de captura: captura e injeção compartilham o mesmo thread do Windows por necessidade arquitetural (`SetThreadDesktop` é vínculo por-thread, daí o `runtime.LockOSThread`), e o `drainControl` — que injeta input — executa antes da captura a cada tick. Cancelando pelo visualizador, eventos de mouse estão em trânsito no momento exato da transição, e é a **injeção** quem executa a reanexação ao desktop normal dentro de `followInputDesktop` — descartando o resultado (`_, _, _ =`), como deve ser: ela só precisa injetar. No tick seguinte a captura perguntava apenas "o desktop de input é o desktop em que estou?" — sim — e concluía "nada mudou": o flag `switched` era consumido por quem executava a anexação, e os objetos GDI (screen DC de `GetDC(0)`, memory DC, bitmap) criados enquanto o thread estava no Winlogon **nunca eram realocados** — presos ao desktop seguro abandonado, lendo preto vazio para sempre, com `BitBlt` retornando sucesso sobre pixels pretos. Nenhum erro em nenhuma camada: a mais pura corrupção de estado silenciosa. Evidência corroborante colhida ao vivo: com o stream preso no preto, re-disparar o Ctrl+Alt+Del exibia a tela de segurança **corretamente** — os objetos nunca tinham saído do Winlogon, e ler o Winlogon era exatamente o que eles ainda sabiam fazer.

**Solução aplicada (0.7.5).** A sessão de captura registra o **nome do desktop** em que alocou seus objetos GDI e compara com o desktop atual a cada frame — divergência força realocação, independentemente de qual caminho executou a anexação. Três linhas de lógica imunes à corrida, substituindo a dependência do flag `switched` consumível. Validação empírica: dois ciclos completos de Ctrl+Alt+Del cancelado por clique injetado, ambos com recuperação do vídeo em segundos — cenário que antes reproduzia preto permanente em 100% das repetições. **Lições registradas:** (1) estado derivado consumível (o flag `switched`) é uma armadilha quando mais de um caminho dispara a mesma transição de estado — estado observável (o nome do desktop de alocação comparado ao atual) não pode ser perdido por nenhum consumidor; o padrão correto é cada consumidor derivar suas próprias consequências do estado observável, nunca de eventos que outros podem consumir primeiro; (2) o experimento decisivo foi variar **uma única variável** entre duas execuções idênticas — forma de cancelamento — depois de semanas variando camadas inteiras; quando a reprodução finalmente morde, a bisecta é de minutos; (3) o sintoma "UAC recupera, SAS não" nunca foi sobre os desktops — era sobre a probabilidade de haver input em trânsito no instante da transição: o operador cancela o SAS clicando (input garantido em trânsito) e costuma responder UAC rápido demais ou sem mover o mouse depois; sintomas probabilísticos em sistemas determinísticos indicam corridas, não capricho; (4) a observação de campo sobre o concorrente — que interrompe e reinicia a transmissão nessas transições — era a descrição empírica da mesma classe de problema contornada por demolição; entender a causa permitiu o reparo sem sacrificar a continuidade.

## 2026-12-22 — Tela preta definitiva na saída do desktop seguro: o descarte que ninguém informava

**Problema.** Validação de campo da 0.7.3 (que já continha reparo de keyframe nos descartes do relé): o sintoma permaneceu absolutamente idêntico — após sair do prompt de UAC ou cancelar a tela de segurança do Ctrl+Alt+Del, o vídeo ficava preto por dezenas de segundos ou definitivamente, exigindo reiniciar a visualização. A inalterabilidade completa do sintoma era a pista central: ou o reparo não funcionava, ou o descarte dominante acontecia em outro lugar.

**Causa raiz.** A investigação primeiro inocentou a captura com a reprodução mais elaborada do ciclo: binário instrumentado spawnado como SYSTEM na sessão interativa via serviço temporário service-aware (o SCM mata processos que não reportam status em 30s — descoberta intermediária), transição real de bloqueio/desbloqueio com logging de cada decisão — `SetThreadDesktop` aceito nas duas direções, objetos GDI realocados, amostras de pixels válidas em 100% dos frames, recuperação imediata e perfeita. Inocentada a captura, restavam transporte e visualizador — e a leitura do cliente jpeg-tiles expôs o assassino: **o próprio visualizador descarta frames quando a decodificação está ocupada** ("somente o mais recente interessa"), e cada descarte desses quebra a corrente de diferenças exatamente como um descarte no relé — mas completamente invisível para o servidor. A transição de desktop seguro é a tempestade perfeita: a tela inteira muda a cada quadro, os frames vêm gigantes, a decodificação `createImageBitmap` atrasa, os descartes se acumulam — e como o pipeline por diferença nunca retransmite tiles estáveis, os buracos eram permanentes. A explicação retroativa dos sintomas mistos: "às vezes voltava depois de muitos segundos" era o keyframe periódico de 150 frames finalmente chegando; "às vezes nunca" era o fps degradado a 2-4 pela adaptação esticando essa espera para além da paciência (37-75 segundos ou mais).

**Solução aplicada (0.7.4).** O visualizador informa cada descarte ao servidor pelo canal de sinalização (mensagem `keyframe`, limitada a um pedido a cada 2s); o servidor encaminha o pedido de keyframe ao agente pelo caminho já existente, compartilhando a limitação de taxa com os descartes do relé. **Lições registradas:** (1) pipelines por diferença têm um invariante sagrado — nenhum frame pode se perder em nenhum elo, e **todos** os pontos de descarte precisam de reparo informado: o relé tinha, o visualizador não; inventariar todo ponto de descarte é parte do desenho, não detalhe; (2) a reprodução que inocenta é tão valiosa quanto a que condena — quatro rodadas de instrumentação na captura "desperdiçadas" foram o que permitiu olhar para o cliente com convicção; (3) o sintoma que não muda NADA após uma correção é informação valiosa: a correção estava no elo errado; (4) agendador de tarefas não inicia nada em máquina na bateria por padrão — horas de depuração de harness podem ser poupadas sabendo disso, e serviços temporários são a reprodução mais fiel de produção para spawn SYSTEM.

## 2026-12-21 — Tela preta ao sair do desktop seguro: o reparo de vídeo que existia mas nunca foi ligado

**Problema.** Validação de campo da 0.7.2: controle do desktop seguro funcionando — UAC clicável, Ctrl+Alt+Del real — mas ao sair do prompt de UAC ou cancelar a tela de segurança, o vídeo remoto ficava preto por dezenas de segundos antes de voltar; e às vezes não voltava nunca, exigindo encerrar e reabrir a visualização.

**Causa raiz.** Três defeitos encadeados no pipeline de vídeo, nenhum na injeção. (1) **Descarte no relé sem reparo**: quando o downlink do visualizador não escoa, o servidor descarta o frame mais antigo da fila para preservar o mais recente — comportamento correto para vídeo ao vivo, mas o pipeline jpeg-tiles é por diferença: cada frame carrega só os tiles que mudaram em relação ao anterior. Um frame descartado significa tiles que o navegador nunca recebeu, e todos os frames seguintes aplicam deltas sobre uma base inexistente — a imagem degrada em buracos/preta e **só um keyframe completo repara**. O keyframe periódico sai a cada 150 frames — com o fps degradado a 2-4 pela própria congestão da transição, isso significa 37 a 75 segundos de espera: exatamente o sintoma reportado. (2) **O mecanismo de reparo existia de ponta a ponta mas o último elo nunca foi ligado**: o campo `ForceKeyframe` atravessava o protocolo protobuf, o encaminhamento do agente e a serialização para o stdin do helper — que simplesmente ignorava o parâmetro no `drainControl`. A infraestrutura completa estava morta no último metro. (3) **Tolerância de falha de captura curta demais para o cenário que a feature atende**: 10 falhas consecutivas (~5s) encerravam o helper — mas as transições de desktop seguro no Windows (entrada e saída de UAC, tela de segurança, logon/bloqueio) produzem janelas de captura impossível maiores que isso. A sessão morria exatamente no cenário para o qual a captura multi-desktop da 0.7.0 foi construída — explicação do "às vezes não volta nunca".

**Solução aplicada (0.7.3).** No servidor: cada descarte de frame no relé dispara pedido de keyframe ao agente, com limitação de uma requisição a cada 3s por sessão (o keyframe é o frame mais caro do pipeline e sob congestão os descartes são frequentes) — o servidor é quem sabe exatamente quando a dessincronização acontece. No helper: o parâmetro `keyframe` passou a invalidar o estado de diff, forçando frame completo no ciclo seguinte. Tolerância de falhas de captura elevada de ~5s para ~30s contínuos, mantendo o encerramento explícito para sessões genuinamente mortas. **Lições registradas:** (1) campos de protocolo que atravessam camadas precisam de verificação de consumo no último elo — a existência do campo em cada camada intermediária criava a ilusão de funcionalidade completa; um teste de ponta a ponta do pedido de reparo teria exposto o elo morto no nascimento; (2) timeouts e limites de tolerância precisam ser dimensionados contra o cenário real de operação da feature, não contra o cenário de quando foram escritos — o limite de 5s fazia sentido para desktops estáveis e virou assassino de sessão quando a captura passou a atravessar desktops seguros por design; (3) a tempestade perfeita aqui foi de feedback: a transição causa congestão → a congestão degrada o fps → o fps baixo estica a espera do keyframe periódico → o reparo que cortaria o ciclo estava desligado — cada camada individualmente razoável, o composto inaceitável.

## 2026-12-21 — Desktop seguro inacessível: o direito de acesso que faltava e o SAS que só serviço invoca

**Problema.** Validação de campo da 0.7.1: controle no desktop normal funcionando inclusive com Gerenciador de Tarefas elevado — mas três lacunas restantes no mesmo território: prompt de UAC visível porém não clicável, botão de Ctrl+Alt+Del sem efeito algum, e tela de logon/bloqueio sem interação.

**Causa raiz.** Duas independentes, ambas isoladas por validação empírica com harness executável. A primeira: a máscara de acesso usada em `OpenInputDesktop` era limitada — faltava `DESKTOP_JOURNALPLAYBACK`, direito que o `SendInput` exige internamente. A pista veio do código aberto do DW Service (`windowsdesktop.cpp::getInputDesktop`), que abre o desktop com máscara praticamente completa. A prova: helper SYSTEM na sessão injetando Alt+Y num prompt de UAC real — `SendInput` aceito nos quatro eventos com o thread no desktop Winlogon, e a elevação confirmada meio segundo depois da injeção, sem toque humano. (A máscara limitada era também a explicação retroativa da "corrupção" da 0.7.0/0.7.1: anexar sem o direito de playback condenava a injeção dali em diante — redundante ou não.) A segunda: o Ctrl+Alt+Del estava implementado pelo mecanismo legado da "SAS window" — cuja janela não existe mais no Windows moderno (`FindWindow=0` medido em campo). A substituição pela API documentada `SendSAS` revelou então o achado arquitetural mais sutil: **a chamada retorna sucesso mas é silenciosamente ignorada quando o chamador não é um processo de serviço iniciado pelo SCM** — um helper SYSTEM na sessão interativa, filho do serviço, não se qualifica. Evidência independente medida em campo por outro fornecedor (Roomler) descrevia exatamente o mesmo fenômeno; a confirmação local veio de um probe registrado como serviço temporário via sc.exe: a tela de segurança abriu sozinha na primeira chamada, confirmada visualmente e pelo `LogonUI.exe` — com a mesma chamada a partir do processo da sessão nunca produzindo efeito em três variantes testadas.

**Solução aplicada (0.7.2).** Máscara completa de acesso ao desktop de input espelhando o DW Service. Ctrl+Alt+Del interceptado no processo do agente — que é serviço genuíno — chamando `SendSAS(FALSE)` com a política `SoftwareSASGeneration` escrita temporariamente e restaurada após pequena espera (a avaliação pelo winlogon pode ser posterior ao retorno). O caminho morto da SAS window foi removido do helper. **Lições registradas:** (1) APIs que retornam sucesso sem efeito são as mais traiçoeiras — a diferença entre "aceito" e "honrado" só aparece em observação do efeito real, e a documentação de requisitos ("running as a service") tem semântica de plataforma que não é óbvia: filho de serviço não é serviço; (2) o experimento de controle com input físico valeu ouro duas vezes — revelou que o botão padrão do UAC no Windows atual é "Não" (Enter nega!), o que teria invalidado qualquer teste de injeção por Enter, e calibrou o detector do SAS; (3) testes que dependem de interação humana precisam de protocolo explícito com confirmação de prontidão — três rodadas foram perdidas por prompts clicados por reflexo ou expirados antes da hora; (4) o endurecimento de janeiro/2026 (KB5080542, CVE-2026-20824) restringe input em diálogos de credenciais a fontes confiáveis — a interação com campos de senha da tela de logon pode ter restrições adicionais conforme o estado de atualização do Windows, a ser avaliado em campo.

## 2026-12-21 — Controle morto na 0.7.0: o remédio contra o UAC envenenou a injeção

**Problema.** Primeira validação de campo da 0.7.0 (LAPTOP-077→NEON): vídeo perfeito — inclusive captura de UAC e tela de logon, provando que spawn SYSTEM e acompanhamento de desktop funcionavam — mas controle completamente morto: mouse, teclado e Ctrl+Alt+Del sem efeito algum, nem mesmo no desktop normal onde a 0.6.5 já controlava. Regressão introduzida pela própria frente de privilégio.

**Causa raiz.** Duas, em camadas. A investigação começou descartando o óbvio por validação empírica isolada: harness executado como SYSTEM na sessão interativa comprovou `SendInput` aceito e cursor respondendo — o mecanismo de privilégio era inocente. Instrumentação temporária no injetor (stderr condicionado a variável de ambiente) revelou então o sintoma exato: `SendInput` retornando 0 com `ERROR_ACCESS_DENIED` em 100% das chamadas — inclusive executando o helper diretamente como o usuário interativo, o que descartava qualquer teoria de privilégio. O bisect por construções sucessivas do binário isolou a variável única: **`SetThreadDesktop` redundante — anexar o thread ao desktop em que ele já está — corrompe permanentemente a capacidade de injeção do thread**. A dança de acompanhamento de desktop chamava a anexação na primeira iteração porque o registro de desktop vigente começava vazio; dali em diante o win32k negava toda injeção, até no desktop default do próprio usuário. A segunda causa, latente desde a 0.6.0 e agora fatal: cota vitalícia de 64KB no leitor de controle do helper — pensada para ajustes ocasionais de parâmetros, mas os eventos contínuos de mouse (~160 bytes cada) a esgotariam em segundos de uso real, encerrando a sessão inteira. Explica retroativa do "funcionou por um tempo" do teste da 0.6.5.

**Solução aplicada (0.7.1).** `followInputDesktop` passa a comparar o desktop de input com o desktop REAL do thread (`GetThreadDesktop`+`GetUserObjectInformation`) e só anexa em troca genuína — na prática a anexação passa a ocorrer somente em UAC/logon, onde é indispensável. A cota do canal de controle foi removida (pipe privado agente→filho, não é fronteira de segurança). **Lições registradas:** (1) efeitos colaterais de estado de thread no win32k são invisíveis em revisão de código — a disciplina de validação empírica com harness executável, instituída na 0.6.5, foi o que permitiu isolar em horas um bug que em campo seria um mistério de semanas; (2) o bisect por construções sucessivas do binário real é uma ferramenta de primeira classe — cada variável isolada em um ciclo de 3 minutos; (3) cotas de recurso dimensionadas para um padrão de tráfego precisam ser revistas quando o padrão muda — o mesmo canal que carregava dezenas de bytes por sessão passou a carregar centenas de bytes por segundo sem que ninguém reavaliar o limite; (4) questão aberta registrada: se a anexação GENUÍNA ao desktop seguro também corrompe a injeção, o controle sob UAC pode permanecer limitado mesmo com a correção — a validação de campo da 0.7.1 precisa testar explicitamente o clique no prompt de UAC.

## 2026-12-21 — Sessões de controle morrem em campo e o privilégio do helper fecha as portas erradas

**Problema.** O primeiro uso real do controle remoto pela internet (0.6.5, LAPTOP-077→NEON) funcionou — por alguns minutos. Três sintomas: a sessão encerrava sozinha após poucos minutos de uso; o Gerenciador de Tarefas e qualquer aplicativo elevado ignoravam completamente o input (o bloco de notas respondia normalmente); e o prompt do UAC era inalcançável — impossível aprovar elevações remotamente.

**Causa raiz.** Duas naturezas distintas. Os encerramentos: o log mostrava `reason` vazia e uma espiral de adaptação degradando 15→2 fps e qualidade 75→45 em minutos — três defeitos empilhados. (1) O controlador de adaptação interpretava qualquer queda de fps medido no navegador como congestão, mas o pipeline por diferença de tiles produz poucos frames com tela parada **por natureza** — a espiral se retroalimentava até a conexão virar tráfego quase nulo. (2) O canal WebSocket do visualizador não tinha keepalive — proxies corporativos com inspeção TLS derrubam conexões com esse perfil, e a morte do socket navegador→servidor encerrava a sessão inteira. (3) Uma corrida de atribuição mascarava o motivo real: o `finish` do agente chegava antes do timer de desconexão e a `reason` ficava vazia. As barreiras de privilégio: estruturais do Windows — UIPI isola input por nível de integridade (processo de integridade média não injeta em processo elevado; o Gerenciador de Tarefas roda elevado para administradores) e o prompt do UAC roda num secure desktop separado que nem a captura alcança. O desenho original spawnava o helper com o token do usuário por minimização deliberada de privilégio — decisão revista no ADR 0005: o agente já é SYSTEM e já executa comandos arbitrários autorizados, portanto o controle remoto completo não amplia poder teórico, apenas cumpre a autorização que o operador já tem.

**Solução aplicada (0.7.0).** Frente de privilégio: helpers spawnados como SYSTEM dentro da sessão interativa pela técnica documentada no código aberto do DW Service (duplicar o token do próprio serviço + `SetTokenInformation(TokenSessionId)` + `CreateProcessAsUser`), com captura e injeção acompanhando o desktop de input a cada ciclo — migração automática para o secure desktop quando o UAC aparece — e Ctrl+Alt+Del via SAS window (nunca injeção de scancode, que o Windows bloqueia por design). Frente de estabilidade: keepalive ping/pong no canal do visualizador, adaptação degradando somente por congestão real (descartes no relé) com recuperação progressiva, correção da corrida de atribuição e encode jpeg paralelo por tiles. **Lições registradas:** (1) a validação empírica pré-empacotamento virou disciplina permanente para mecanismos FFI/privilégio — o harness SYSTEM comprovou o filho nascendo SYSTEM na sessão 1 e a falha de privilégio em contexto de usuário confirmou o requisito, ambos antes do build; (2) minimização de privilégio precisa ser revista quando a barreira é de plataforma e não de ameaça — UIPI/secure desktop são barreiras contra malware, mas o controle remoto autorizado é exatamente o caso de uso legítimo que elas precisam atravessar, e toda a indústria as atravessa da mesma forma; (3) feedback loops adaptativos precisam distinguir "produzindo pouco por falta de trabalho" de "produzindo pouco por congestão" — sinal de congestão correto era o descarte no relé, que já existia e não era observado.

## 2026-12-21 — Controle inexistente no modo compatibilidade: a lacuna que só o uso real expõe

**Problema.** Com o vídeo do modo compatibilidade finalmente funcionando em campo (0.6.4), o teste seguinte do operador expôs a lacuna: mouse e teclado simplesmente não funcionavam no modo jpeg-tiles. Não era um bug pontual — era uma funcionalidade nunca implementada, estruturalmente ausente nas três pontas: o canvas do modo jpeg no console era um elemento inerte (sem handlers de input, sem gerenciamento de foco, e com a matemática de coordenadas acoplada ao elemento `<video>` que só existe no modo H.264); o canal do visualizador jpeg no servidor processava apenas `stats`/`set_params` — os casos `set_control` e `input` nem existiam; e o helper jpeg do agente ignorava eventos de input completamente (a injeção SendInput existia somente no helper Rust do pipeline H.264). Até o cursor remoto — sem o qual o operador controla às cegas — era exclusivo do canal RTC. O botão de controle no console era deliberadamente restrito ao modo H.264, ou seja, o desenho original reconhecia a lacuna; ela só virou prioridade quando o modo compatibilidade se tornou o caminho real de acesso pela internet.

**Solução aplicada (0.6.5).** Implementação de ponta a ponta espelhando a governança do caminho WebRTC: superfície de input genérica no console (mesma matemática de `object-fit: contain` sobre canvas ou vídeo), casos `set_control`/`input` no canal jpeg do servidor com a mesma validação RBAC e auditoria, relay de cursor generalizado para a fila tipada do visualizador jpeg, e injeção SendInput nativa nova em Go no helper jpeg portando fielmente a semântica do helper Rust (coordenadas normalizadas sobre o desktop virtual, compensação de botões trocados, scan codes estendidos, move+clique atômico no mesmo batch). Gates de versão 0.6.5 no servidor e no console — a injeção não existia antes, e a recusa explícita evita a ilusão de controle.

**Lições registradas.** (1) **A validação empírica do layout nativo se pagou na hora**: o teste executável de SendInput na estação — escrito para comprovar a matemática de coordenadas — expôs uma ordem invertida de argumentos da syscall (`SendInput(cInputs, pInputs, cbSize)` tem a contagem primeiro) que produzia `ERROR_NOACCESS` em 100% das chamadas; sem o exercício real, o controle chegaria natimorto ao campo e a investigação seria muito mais cara, com três camadas novas para suspeitar. P/invocações FFI de API nativa, um teste executável mínimo no ambiente real vale mais que qualquer revisão de layout em papel. (2) **Funcionalidade "metade implementada" é pior que ausente**: cada camada individual parecia razoável em isolamento, mas a cadeia nunca foi exercitada de ponta a ponta — o mesmo padrão da saga do fallback de vídeo. Recursos contingenciais/secundários exigem no mínimo um exercício de ponta a ponta antes de declarados existentes. (3) O porte Go da injeção deliberadamente não compartilha código com o helper Rust — são processos e linguagens distintos com o mesmo contrato de eventos; a semântica foi portada caso a caso e a divergência futura é um risco a vigiar na evolução da trilha 0.7.x.

## 2026-12-21 — Tela preta no modo compatibilidade: a corrida final estava no agente

**Problema.** Com a 0.6.3 a visualização pela internet parou de morrer em segundos — mas o teste de campo seguinte expôs o sintoma final: a sessão de compatibilidade abria e permanecia aberta, com a tela permanentemente preta e a faixa de "iniciando" que nunca sumia. A captura única de tela funcionava, o terminal remoto funcionava, e nada no fluxo parecia quebrado.

**Causa raiz.** O log de ciclo de vida introduzido na 0.6.3 contou a história em três linhas no mesmo milissegundo: sessão jpeg-tiles criada → sessão jpeg-tiles encerrada com `failed` e motivo **"já existe uma sessão de streaming ativa neste agente"** → sessão h264 encerrada por substituição. A corrida final estava no agente: o deslocamento de órfã do servidor envia stop da sessão velha e start da nova ordenados pelo mesmo canal, mas o teardown no agente é assíncrono — o processo helper precisa morrer, a goroutine de sessão desmontar e só então o slot é liberado. O start chegava nesse intervalo e era recusado pelo guarda de sessão única; a sessão nova morria no nascimento e o visualizador ficava preso a uma sessão fantasma — o servidor já a havia removido do registro, então o anexo do visualizador recebia 404 e a interface ficava em estado indeterminado. **Quarta instância da mesma lição estrutural do ciclo: este caminho nunca funcionou em lugar nenhum, porque em localhost o ICE sempre conecta e o fallback nunca dispara** — a sequência firewall → zumbis → corrida de socket → corrida de agente só podia ser exposta camada por camada, em campo, cada correção revelando a próxima.

**Solução aplicada (0.6.4).** O streamer do agente passa a distinguir sessão em encerramento (stop já processado, marcado explicitamente) de sessão saudável: start que chega na esteira de um stop aguarda o teardown concluir — limite de cinco segundos — e prossegue; start contra sessão saudável mantém a recusa imediata. Teste novo com spawn injetável e teardown deliberadamente atrasado exercita o caminho de espera e falha no código anterior. **Lições registradas:** (1) concorrência distribuída não termina na borda do servidor — toda transação que atravessa processos precisa ser analisada de ponta a ponta, e "ordenado no canal" só ordena a chegada, não a conclusão; (2) a observabilidade se pagou em minutos — o investimento em log de ciclo de vida da 0.6.3 transformou um mistério de tela preta em diagnóstico de leitura direta; (3) fallback nunca exercitado é fallback que não funciona — validação de releases futuras com caminhos de contingência precisa forçar a contingência (ex.: bloquear UDP de WebRTC no navegador de teste para forçar o modo compatibilidade de verdade).

## 2026-12-21 — Visualização pela internet morre em segundos: evento tardio do socket substituído derruba a sessão nova

**Problema.** Publicada a 0.6.2 (que destravou as sessões zumbis e fez o fallback ICE→jpeg-tiles finalmente disparar em campo), o teste real LAPTOP-077→NEON pela internet apresentou o sintoma final da saga: o aviso de modo compatibilidade aparecia corretamente, e poucos segundos depois a visualização encerrava sozinha com a mensagem neutra de "sessão de visualização encerrada" — sem imagem, sem erro. O log do servidor não mostrava nada de anormal (ele sequer registrava o ciclo de vida de sessões — lacuna de observabilidade corrigida nesta mesma versão), e o teste decisivo do terminal remoto funcionando provou que WebSocket atravessava a rede corporativa sem problema: a falha não era de transporte.

**Causa raiz.** Corrida no próprio fallback, invisível em qualquer teste local. A sequência fatal: (1) o ICE falha e o fallback fecha o WebSocket de sinalização da sessão h264 — o close é uma operação assíncrona de rede; (2) o console imediatamente cria a sessão jpeg-tiles e conecta o WebSocket do novo visualizador, que passa a ser o socket corrente; (3) **só então** o evento `onclose` do socket velho chega — pela internet, a latência de ida e volta através de proxies corporativos atrasa o evento em dezenas a centenas de milissegundos, tempo de sobra para a nova sessão já estar no ar; (4) o manipulador `onclose` não tinha nenhuma noção de obsolescência: ao disparar, via a fase "iniciando/iniciada" e concluía "encerrada" — derrubando a apresentação da sessão **nova**, que estava saudável e transmitindo por baixo. Em localhost o evento de close do socket velho sempre chega antes da nova sessão existir, então a corrida jamais se manifesta — terceira instância da mesma lição estrutural deste ciclo: **o loopback mascara corridas que a latência real expõe** (depois do firewall e do ICE).

**Solução aplicada (0.6.3).** Guarda de identidade em todos os manipuladores dos dois WebSockets do painel (sinalização WebRTC e visualizador jpeg): todo evento cujo socket já não é o corrente é simplesmente ignorado. O encerramento intencional pelo operador não depende desses eventos (a fase é transicionada explicitamente no fluxo de stop), e o encerramento genuíno — servidor fechando a conexão da sessão corrente — continua encerrando normalmente, validado por simulação lógica da sequência completa da corrida. **Lição registrada:** em qualquer fluxo que substitui uma conexão por outra (retry, failover, fallback), manipuladores de eventos assíncronos precisam carregar a identidade da conexão que os originou — "o evento pertence ao recurso atual?" é a pergunta obrigatória. E toda sessão/fluxo relevante deve registrar início e fim com motivo no log do servidor: este diagnóstico só foi possível por inferência indireta porque o ciclo de vida de sessões de visualização não aparecia no log.

## 2026-12-21 — Catálogo vazio em produção: rename de artifacts quebra o bind mount do container

**Problema.** Após a publicação da 0.6.2, o servidor de campo verificava atualização e recebia "servidor atualizado" mesmo com a 0.6.2 no catálogo — e os downloads dos clientes estavam igualmente quebrados. Causa raiz: o primeiro build teve os artefatos ativados por rename atômico e os containers recriados em seguida (ordem correta), mas o rebuild pós-fix exigiu uma **segunda** ativação por rename — dessa vez com os containers já rodando. O bind mount de `/artifacts` é resolvido por inode na criação do container: o rename trocou o diretório no host, mas o `portal-api` continuou montado no inode do diretório anterior — que em seguida foi **apagado** na limpeza. Resultado: `/artifacts` vazio dentro do container, `List()` do catálogo falhando, endpoint de atualização respondendo `update: null` e servidor de campo reportando "atualizado" com toda a aparência de saúde. O health do portal e o monitor 15/15 não capturaram: nenhuma verificação exercita o conteúdo do catálogo de artefatos.

**Solução aplicada.** `docker compose up -d --force-recreate portal-api` restabeleceu o mount no diretório vigente; regra permanente registrada no registro operacional: qualquer ativação por rename exige recreate imediato dos containers que montam o diretório, sem exceção. **Lições:** (1) atomicidade de rename e bind mounts de Docker não combinam — o rename é atômico para clientes que resolvem o path a cada acesso, não para mounts pinados por inode; a alternativa estrutural seria montar um diretório-pai estável e versionar subdiretórios, ou versionar o próprio `files/` por dentro; (2) o monitoramento precisa de uma verificação de conteúdo do catálogo (quantidade de artefatos e versão mais nova), não só de saúde dos containers — o sistema inteiro parecia saudável enquanto a função central de distribuição estava quebrada; (3) o atalho "não precisa recriar containers" parecia correto porque as imagens não mudavam — economia de minutos que custou uma interrupção silenciosa da função de distribuição.

## 2026-12-21 — Sessões de visualização zumbis bloqueiam o dispositivo até reiniciar o servidor

**Problema.** No primeiro teste de campo da 0.6.1, o operador foi recusado em todas as tentativas com "já existe uma sessão de visualização remota ativa para este dispositivo" — sem nenhuma sessão visível em curso. A investigação expôs o furo de ciclo de vida: sessões cujo visualizador **nunca conectava** ou cuja conexão caía **suja** (proxy corporativo derrubando WebSocket sem close frame, interrupção de rede) ficavam imortais. O desenho original cobria somente o close limpo do WebSocket (que encerra a sessão em 3s) — mas frames continuavam fluindo do agente nos cenários sujos, o watchdog de frames ficava satisfeito e nada colhia a sessão; como o registro impõe uma única sessão ativa por dispositivo, o equipamento ficava permanentemente bloqueado para visualização até a reinicialização do servidor (as sessões são em memória).

**Agravante da corrida do fallback.** A 0.6.1 introduziu o fallback ICE→jpeg-tiles, mas ele mesmo morria na largada: ao falhar o ICE, o console deletava a sessão h264 e imediatamente criava a jpeg-tiles — só que o encerramento server-side é assíncrono (stop ao agente + timers de 3–5s) e o POST novo batia na sessão ainda-ativa, retornando o conflito. Resultado: o fallback nunca chegou a ser exercitado de verdade em campo na 0.6.1.

**Solução aplicada (0.6.2).** Três camadas: (1) o watchdog passa a colher qualquer sessão sem visualizador por mais de 45s — cobre todos os geneses de zumbi, inclusive os ainda não mapeados; (2) o registro não deixa mais sessão sem visualizador bloquear — a intenção mais recente do operador vence, a órfã é encerrada com stop explícito ao agente, e sessões com visualizador ativo seguem protegidas por conflito (operador assistindo nunca é derrubado); (3) o console ganha retentativas espaçadas no POST do fallback, cobrindo a janela de encerramento assíncrono. **Lição reforçada:** todo recurso com ciclo de vida dependente de close limpo de conexão precisa de reaper independente baseado em observação de estado, porque redes reais — especialmente corporativas com proxies — produzem desconexões sujas como norma, não como exceção.

## 2026-12-21 — Vídeo WebRTC estruturalmente impossível pela internet: candidatos ICE privados, sem STUN/TURN

**Problema.** Na continuação da investigação da falha de campo da 0.6.0, um segundo defeito — mais profundo que o do firewall — emergiu: mesmo com firewall do servidor desativado ou com a regra UDP criada, a visualização remota não estabelecia quando navegador e servidor estavam em **redes separadas conectadas pela internet** (cenário real do cliente: NEON servidor numa rede, LAPTOP-077 operador em outra). O bisect definitivo veio do teste NEON→NEON no localhost, que funcionou perfeitamente (helper MF H264 a 15fps) — provando o software íntegro de ponta a ponta — enquanto `netstat` mostrava o listener WebRTC anunciando somente endereços privados `192.168.x.x`. A arquitetura usa `iceServers: []` (sem STUN/TURN): o navegador recebe candidatos ICE com IPs de LAN inalcançáveis pela internet, o ICE falha em todos os pares e a conexão morre — comportamento de projeto consciente da etapa ("alcançabilidade direta (LAN/VPN)", registrado no próprio código), não um bug de implementação, mas uma lacuna entre o cenário de teste dos clientes e o suporte real da versão.

**Agravante de UX.** O pipeline tinha fallback para jpeg-tiles (canal TCP/WebSocket universal) apenas quando o servidor *recusava* a criação da sessão H.264. Na falha de ICE ninguém recusa nada: a sessão cria certinha, o ICE morre em silêncio no navegador e o operador ficava com erro fatal sem vídeo — o pior desfecho possível, porque a alternativa que funcionaria existia e nunca era tentada.

**Solução aplicada.** Fallback automático no console: ao detectar ICE em estado `failed` ou dez segundos sem chegar a `connected`, a sessão WebRTC é desfeita e reiniciada automaticamente em jpeg-tiles, com aviso informativo em vez de erro — vídeo funcional em qualquer rede onde o console abre, à custa de menor fluidez/maior banda que o H.264. Em LAN/VPN o caminho WebRTC continua preferido. **Permanece em aberto no roadmap:** suporte a NAT traversal de verdade para o vídeo H.264 — STUN para descoberta do par público (com documentação de port-forward UDP no roteador do servidor) e/ou relay TURN para redes simétricas; até lá, o acesso pela internet usa o pipeline de compatibilidade. Sugestão de produto registrada em campo: auto-diagnóstico de conectividade WebRTC na administração do servidor (a proposta original do usuário era toggle de firewall por dispositivo, inaplicável — o firewall relevante é somente o do servidor, e o endpoint não precisa de nenhuma regra de entrada).

## 2026-12-21 — Vídeo de desktop remoto falha em produção: MSI nunca abriu a porta UDP do WebRTC no firewall

**Problema.** Horas após a publicação da 0.6.0, o primeiro teste em campo real falhou em todas as máquinas Windows 11 experimentadas: o console abria normalmente, os agentes apareciam online, mas a sessão de vídeo não estabelecia — erro "a conexão de vídeo com o servidor falhou. Verifique se a porta UDP de WebRTC está acessível". A causa raiz estava no MSI do servidor desde a introdução do streaming: a custom action de firewall criava regra de entrada **somente para TCP 8080** (console/API) e nunca para a **UDP 49999** (canal de vídeo WebRTC multiplexado). O resultado era uma instalação que parecia integralmente saudável — console acessível pela rede (TCP liberado), agentes conectando (tráfego de saída nunca é bloqueado), terminal/arquivos/comandos funcionando (tudo sobre o canal do agente) — com exatamente um único recurso quebrado: o vídeo, único tráfego UDP de entrada do produto.

**Por que nunca foi pego antes.** Toda a validação de streaming do ciclo — laboratório dev, testes de upgrade, validação obrigatória do runbook — aconteceu com navegador e servidor na **mesma máquina** (localhost/loopback), caminho que o firewall do Windows não filtra. Nem a validação de campo da 0.5.0 exercitou um navegador em máquina separada do servidor. É o mesmo padrão cego do agente-como-serviço: os testes exercitavam uma topologia que nenhum cliente real usa.

**Solução aplicada.** O MSI do servidor passou a criar também a regra de entrada UDP 49999 ("Anducore DMC Server WebRTC"), com remoção correspondente na desinstalação, e os runbooks de instalação Windows/Linux passam a documentar a exigência das duas portas. Instalações existentes recebem a regra no primeiro upgrade MSI para a versão corrigida (inclusive pelo update remoto, que executa msiexec); para não esperar a release, o desbloqueio imediato em campo é um comando netsh único no servidor. **Lição registrada:** validação de release de recursos de rede precisa incluir uma topologia mínima de três pontos (navegador, servidor, agente em máquinas distintas) — qualquer subconjunto em localhost deixa de exercitar firewall, ICE e NAT.

## 2026-12-21 — Build de release morto por warnings em stderr, e MSI de validação fantasma por placeholder do OneDrive

**Problema (build).** O build da 0.6.0 morreu duas vezes em etapas diferentes com `NativeCommandError`: primeiro o aviso de chunk > 500 kB do vite, depois um warning de import não usado do cargo. Em PowerShell 5.1 com `$ErrorActionPreference = "Stop"`, **qualquer** linha escrita em stderr por um comando nativo é promovida a erro terminante — e vite, cargo, go, npm e wix todos escrevem progresso e avisos em stderr em operação absolutamente normal. O build da 0.5.0 só sobreviveu porque a árvore estava acidentalmente livre de warnings naquele dia.

**Solução aplicada.** Duas frentes: o aviso de chunk do vite foi neutralizado com `chunkSizeWarningLimit` de 1500 kB (console interno, tamanho de bundle não é métrica crítica) e o import não usado foi removido; e a causa estrutural foi corrigida no próprio script de release — `Invoke-Checked` agora executa o comando nativo com `ErrorActionPreference` temporariamente em `Continue` e valida exclusivamente o exit code, que é o critério correto de falha para ferramentas de build. **Lição:** qualquer pipeline PowerShell que invoque ferramentas nativas com `Stop` está condenado a falhas intermitentes dependentes de conteúdo — a blindagem corre perto do ponto de invocação, não na disciplina de zero warnings (que continua desejável, mas como higiene, não como requisito de build).

**Problema (validação).** A primeira passagem da validação obrigatória de upgrade falhou no passo 1 com `msiexec` exit 1619 (pacote não abre): o MSI 0.5.0 em `dist/` tinha **tamanho zero** — era um placeholder desidratado do OneDrive Files-On-Demand; a listagem de diretório o exibia normalmente e até `Get-FileHash` retornava vazio sem erro óbvio. O MSI 0.6.0, recém-gerado localmente e portanto hidratado, instalou sem problema, mascarando o diagnóstico.

**Solução aplicada.** O artefato real foi recuperado da própria VPS de produção (onde já estava publicado e íntegro) com SHA-256 conferindo bit a bit com o manifesto publicado — o que aliás tornou a validação mais fiel: os bits testados eram exatamente os que clientes baixariam. **Lição:** artefatos de release em diretório sincronizado por OneDrive podem virar fantasmas a qualquer momento; antes de usar um instalador antigo em validação, conferir tamanho/hash real — e idealmente copiar para caminho local fora da sincronização, como passou a ser o procedimento.

## 2026-12-20 — Acesso SSH à VPS Contabo: os resets funcionavam, mas root é bloqueado pelo próprio hardening do produto

**Problema.** Não existia nenhum acesso SSH funcional à VPS Contabo de produção: a chave `anducore-ansible-control` gerada na sessão de migração/DR (2026-12-19) nunca foi custodiada na estação de trabalho — ficou na sessão efêmera que a criou. Dois resets de credenciais executados pelo painel Contabo ("Reset credentials", abas SSH-Key e Password) foram confirmados pela interface como iniciados com sucesso, mas toda tentativa de autenticação — chave ou senha, usuário root — era recusada, mesmo após o reboot automático e longa espera.

**Diagnóstico pelo rescue system.** O boot em sistema de recuperação da Contabo (Linux live por rede, independente de cloud-init/qemu-guest-agent — este último ausente na imagem) com montagem do disco real (`/dev/sda1`, raiz ext4) revelou que **os resets tinham funcionado perfeitamente**: a chave estava instalada em `/root/.ssh/authorized_keys` e a senha de root alterada no shadow. O bloqueio era do próprio produto: o hardening Ansible em `/etc/ssh/sshd_config.d/90-anducore-hardening.conf` define `PermitRootLogin no` por design — root jamais poderia autenticar, por nenhum método, em nenhuma hipótese. O acesso correto sempre foi o usuário `ubuntu` (com sudo NOPASSWD, configurado em `90-ubuntu-ansible`), cujo `authorized_keys` já continha apenas a chave ansible-control perdida.

**Solução aplicada.** Ainda no rescue, instalação da chave ed25519 `chave-deploy-portal` (par gerado na estação de trabalho, custodiado em `~/.ssh/chave-deploy-portal`) no `authorized_keys` do usuário `ubuntu` — sem nenhuma alteração de sshd ou do hardening, respeitando o desenho operacional original. Reboot encerra o rescue automaticamente e o acesso foi confirmado: `ssh -i ~/.ssh/chave-deploy-portal ubuntu@<IP-da-VPS>` com sudo pleno, produção íntegra durante todo o episódio.

**Fecho do episódio (mesmo dia).** A senha de root que os resets da Contabo gravaram foi bloqueada definitivamente com `passwd -l root` (shadow `L`), uma vez que não exerce nenhuma função legítima: o acesso operacional é `ubuntu`+sudo por chave, root SSH é bloqueado pelo hardening e a recuperação de emergência está coberta pelo rescue mode documentado. A senha chegou a existir apenas no console/VNC e foi tratada como superfície de ataque residual, não como credencial a custodiar.

**Achado de segurança pendente.** `sshd -T` na VPS mostra `passwordauthentication yes` efetivo: o `50-cloud-init.conf` escrito pelo cloud-init (`PasswordAuthentication yes`) vem antes na ordem lexical de inclusão dos arquivos `60-cloudimg-settings.conf` e `90-anducore-hardening.conf` (ambos `no`), e o OpenSSH honra o **primeiro** valor obtido — a intenção do hardening não está valendo. Hoje o achado é inócuo porque nenhuma conta acessível por SSH tem senha utilizável (root bloqueado por `PermitRootLogin no`, ubuntu sem senha), mas a correção no Ansible é devida: renomear o arquivo de hardening para preceder os de cloud-init (ex.: `00-anducore-hardening.conf`) ou neutralizar a escrita do `50-cloud-init.conf` via configuração de cloud-init.

**Lições registradas.** (1) Chaves de controle geradas em sessões efêmeras precisam ser custodiadas na estação/cofre **como parte da operação que as cria** — a migração de DR terminou validada mas deixou o acesso dependente de uma chave que não existia mais em lugar nenhum. (2) Antes de suspeitar de falha dos mecanismos de reset do provedor, verificar se o bloqueio não é da própria configuração endurecida do sistema — o diagnóstico correto poupa resets redundantes. (3) O rescue system da Contabo é a via determinística de recuperação: boot por rede com senha definida no ato, não depende de nada dentro do guest, e permite montar o disco real para qualquer reparo; reboot simples retorna ao sistema normal. (4) Validar hardening de sshd com `sshd -T` — a configuração efetiva, não os arquivos — porque a semântica de primeiro-valor do OpenSSH derrota intuições sobre precedência.

## 2026-12-20 — Captura contínua pelo portal XDG derruba o xdg-desktop-portal-gnome com segfault

**Problema.** A validação de campo do streaming Wayland da 0.4.0 (modo degradado: chamadas repetidas à API Screenshot do portal XDG, ~550 ms por captura, ~1,5 fps efetivos) funcionou funcionalmente — frames contínuos no navegador — mas o `xdg-desktop-portal-gnome` da VM Ubuntu 26.04 sofreu dois segfaults com core dump durante as sessões de teste (`/var/crash/_usr_libexec_xdg-desktop-portal-gnome.1000.crash`, journal com `status=11/SEGV`), disparando o diálogo "Ubuntu apresentou um erro interno" na tela do usuário. Um diálogo interativo de compartilhamento também apareceu uma vez na sessão, apesar da permissão corretamente semeada no permission store (`{'': ['yes']}` verificado). A pesquisa upstream confirmou bug conhecido (Ubuntu #2125128, em correção no GNOME): o backend quebra no encerramento/cancelamento de requisições de captura pendentes — exatamente a situação criada quando um helper morre no meio de uma captura, quando uma captura estoura o timeout ou quando um diálogo interativo fica sem resposta. O systemd reinicia o serviço e as capturas até continuam, mas o produto estava derrubando um componente do desktop do usuário.

**Solução aplicada (0.4.1).** O streaming contínuo por portal XDG foi removido do produto: o modo `portal` do helper de streaming Linux foi eliminado, sessões Wayland passam a recusar streaming contínuo com orientação clara e o servidor deixou de aceitar `portal-xdg` como método de streaming. A decisão está registrada na atualização do ADR 0003. O streaming Wayland fica para a implementação PipeWire/portal RemoteDesktop — a API legítima de streaming contínuo, já prevista no roadmap. **A captura estática ocasional por portal permanece disponível e é segura**: uma captura por vez, sem requisições pendentes acumuladas, não cria o padrão que dispara o bug.

**Lições registradas.** (1) APIs de plataforma desenhadas para uso ocasional não podem ser adaptadas a uso contínuo por simples repetição — os pressupostos de carga do componente de sistema importam tanto quanto o contrato funcional; o teste de campo precisa incluir observação da saúde do componente (journal, `/var/crash`), não só do resultado funcional. (2) Nenhuma higiene do lado cliente (fechar requisições, não morrer com captura em voo) elimina o risco quando o bug está no componente de sistema em caminhos de timeout/cancelamento — a decisão correta é não abusar da API. (3) Em streaming Wayland, PipeWire não é "melhoria" — é o único caminho legítimo, e a plataforma efetivamente não oferece streaming contínuo sem ele.

## 2026-12-20 — Vigia de EOF em stdin corrompia as mensagens de controle dos helpers de streaming

**Problema.** Na validação de campo, qualquer ajuste ao vivo de fps/qualidade enviado pelo console derrubava a sessão de streaming em vez de ajustá-la, e processos helper ficavam órfãos capturando a tela após o encerramento da sessão. A causa raiz era estrutural: o helper mantinha dois leitores concorrentes no mesmo stdin — um vigia de EOF que lia byte a byte (`os.Stdin.Read` em goroutine dedicada) e o decodificador JSON das mensagens de controle. Com dois consumidores disputando o mesmo pipe, os bytes de cada mensagem eram divididos aleatoriamente entre eles: o decodificador recebia JSON truncado/corrompido, tratava como erro fatal e matava o helper; na mesma lógica, mensagens `stop` chegavam corrompidas e o helper nunca recebia o encerramento — virando órfão até o watchdog do servidor desistir e matar o processo pela árvore.

**Solução aplicada (0.4.1).** O vigia de EOF separado foi removido nos helpers Windows e Linux: o próprio leitor de controle do loop detecta EOF/erro de decodificação no stdin e encerra o loop — o que cobre tanto o `stop` explícito quanto a morte do processo pai (que fecha o pipe). Validado em campo na VM: a sessão passou a sobreviver ao `set_params` ao vivo e nenhum helper restou após o encerramento.

**Lições registradas.** Um pipe stdin é um recurso de consumidor único: qualquer vigia/monitor de EOF precisa ser implementado pelo próprio consumidor do stream, nunca por um leitor concorrente — mesmo que a leitura byte a byte pareça inofensiva. O teste unitário não pega a disputa porque alimenta o stdin em escritas únicas sincronizadas; somente o ajuste ao vivo em sessão real, com timing de rede, exercita a interleavação — razão pela qual o defeito atravessou a suíte verde e só apareceu em campo.

## 2026-12-19 — systemd 258 não grava mais utmp/wtmp e esvazia o `last` em distribuições novas

### Problema

Dispositivos Linux não exibiam o último usuário logado na lista de dispositivos. A coleta implementada na 0.2.10 derivava esse dado do comando `last`, que lê o wtmp; porém o systemd a partir da versão 258 removeu o suporte a utmp/wtmp, então em distribuições novas — como o Ubuntu 26.04 do laboratório de campo — nenhum login passa a ser registrado nesse banco e o `last` fica vazio ou congelado em entradas antigas. O mesmo enfraquecimento atinge o `who`, usado apenas como fallback de sessões.

### Solução aplicada

O agente Linux passa a derivar o último usuário preferencialmente da sessão de usuário mais recente reportada pelo systemd-logind (por `loginctl`, com horário de logon), que continua sendo a fonte viva e confiável nesses sistemas. O `last` permanece apenas como fallback histórico para quando não existe nenhuma sessão viva — útil em distribuições antigas com utmp funcional e usuário deslogado. A falha do `last` também deixou de rebaixar o estado da coleta para `partial` quando a fonte logind já respondeu pelo usuário. A limitação residual é conceitual: sem utmp, não há como conhecer logins já encerrados em sistemas modernos quando ninguém está logado no momento da coleta; o valor reflete a sessão viva mais recente.

### Direção registrada

Interfaces históricas de Unix como utmp/wtmp estão em desuso ativo nos sistemas-alvo modernos. Fontes de sessão devem ser o systemd-logind ou APIs equivalentes da plataforma; arquivos legados só podem complementar histórico, nunca servir de fonte primária.

## 2026-12-19 — Versão de agente com sufixo textual bloqueia todas as operações remotas do dispositivo

**Problema.** Durante a validação de campo da captura Wayland, um binário de agente de teste foi instalado na VM com a versão embutida `0.2.30-test` por ldflags. A partir da reconexão, o servidor passou a recusar **todas** as operações remotas do dispositivo — execução de comandos, terminal, operações de arquivo e captura — com erros de "agente não suporta; atualize a versão". A causa: `updatemeta.CompareVersions` rejeita versões com qualquer caractere não numérico ("versão deve conter apenas números e pontos"), e todos os portões de capacidade do servidor compartilham esse comparador — `0.2.30-test` falha o parse e cada portão trata a falha como versão insuficiente. O bloqueio é total e circular: nem mesmo a atualização remota do agente pode ser acionada, porque o portão de update usa o mesmo comparador e `IsNewer` falha igualmente. O destravamento exigiu intervenção local na máquina (restauração manual do binário anterior e restart do serviço).

**Contorno aplicado.** Restauração manual do binário 0.2.29 de backup preservado em `/tmp` e novo build de teste com versão estritamente numérica (`0.2.30`), que passa em todos os portões.

**Lições registradas.** (1) Builds de teste de campo devem sempre embutir versões estritamente numéricas — nunca sufixos semver de pré-release, que o comparador do produto não aceita. (2) Trocas manuais de binário em laboratório devem usar `cp` para arquivo temporário seguido de `mv` atômico: sobrescrever um executável em execução com `cp` direto falha com ETXTBSY ("Área de texto ocupada"). (3) O restart do serviço do agente não pode ser executado inline no próprio comando remoto — a árvore do comando morre junto; a forma correta é agendar com `setsid bash -c "sleep 2; systemctl restart dmc-agent" &`. (4) `cp` executado pelo serviço herda o umask restrito e produz binário `-rwx------`, impeditivo para os helpers que rodam como usuário da sessão — é preciso `chmod 755` explícito no destino final; a instalação por DEB e a autoatualização não têm esse problema porque o empacotamento fixa as permissões corretas.

## 2026-12-19 — GNOME atual bloqueia captura de tela por qualquer caminho que não o portal XDG

**Problema.** No Ubuntu 26.04 (GNOME sobre Wayland), nenhum mecanismo clássico de captura funciona: `gnome-screenshot` instalado falha com "Unable to use GNOME Shell's builtin screenshot interface, resorting to fallback X11" e produz imagem vazia; a chamada direta da interface `org.gnome.Shell.Screenshot` falha com `AccessDenied` mesmo para um processo que adquire o nome de barramento `org.gnome.Screenshot` historicamente confiável — experimento decisivo executado na sessão real com dbus-python. As versões atuais do gnome-shell restringiram a allowlist da interface privada a apenas os backends de portal e o daemon de teclas de mídia, e o pacote `gnome-screenshot` ficou funcionalmente quebrado para captura de sessão Wayland. `grim` nunca funcionaria (a mutter não implementa wlr-screencopy) e `spectacle` é específico de KDE.

**Solução.** O caminho legítimo projetado pela plataforma é o portal XDG (`org.freedesktop.portal.Screenshot`), implementado na 0.2.30 com cliente D-Bus nativo no próprio agente. Dois achados operacionais do laboratório: (1) sem permissão registrada no permission store da sessão, o backend GNOME exibe um diálogo interativo a cada captura — e um diálogo abandonado deixa o backend preso, exigindo `systemctl --user restart xdg-desktop-portal-gnome xdg-desktop-portal`; (2) a semeadura exige a assinatura completa do método `Set` (`sbsa{sas}v`), incluindo o quinto argumento variant de dados — sem ele a chamada falha com erro de tipo. Com a permissão semeada (`{'': ['yes']}` para o app-id vazio de processos fora de sandbox), a captura é silenciosa e completa em menos de um segundo.


## 2026-12-19 — Servidor DMC sem comunicação com o portal por cache DNS na estação após o cutover

**Problema.** Horas após o cutover de DNS Oracle→Contabo, um servidor DMC Windows passou a reportar "falha de comunicação com o portal de licenciamento/atualizações" (erro de transporte, HTTP 0) ao renovar licença ou verificar atualizações, embora `nslookup` e `curl.exe` na mesma máquina já resolvessem e alcançassem o IP correto `<IP-da-VPS>`. Um probe em Go reproduzindo as etapas do cliente (resolver→dial→TLS→GET) revelou que o resolvedor do processo ainda recebia `<IP-da-VPS-antiga>` — o IP antigo — e a conexão era recusada porque o serviço na VPS antiga estava parado em standby. Com os servidores DNS configurados (`8.8.4.4`/`1.1.1.1`) já respondendo corretamente, a resposta obsoleta persistia no cache de resolução consumido pelo processo; o `nslookup` não o evidenciava porque consulta diretamente o servidor DNS configurado, sem passar pelo cache da estação.

**Solução adotada.** `ipconfig /flushdns` na estação; imediatamente o probe passou nas quatro etapas e a renovação/verificação voltaram a funcionar, sem nenhuma alteração de produto ou de servidor. Duas observações operacionais para futuros cutovers: (1) caches de resolução em clientes Windows podem segurar o IP antigo mesmo com upstream convergido — `ipconfig /flushdns` é o reparo de menor custo, e `nslookup` sozinho não descarta o problema por não exercitar o cache; (2) reduzir o TTL dos registros na HostGator (padrão 14400s/4h) antes de um cutover encurtaria essa janela de inconsistência. Um gap de diagnóstico do produto também ficou evidenciado: a cadeia de erro de transporte é descartada antes de chegar ao log/auditoria (`verificar atualização do servidor: portal HTTP 0` sem causa), o que obrigou reprodução externa com probe em vez de leitura direta do log.

**Motivo da direção.** A tolerância offline de licença cobre a janela de convergência, então nenhuma ação de emergência era necessária no produto ou no portal; investigar como defeito de TLS/firewall/rede da VPS nova seria diagnóstico sem causa raiz. O probe foi deliberadamente compilado com as mesmas primitivas do cliente real (resolvedor padrão do Go, `http.DefaultTransport`) porque clientes de sistema operacional (`curl.exe`/Schannel) passam por pilhas diferentes e não reproduzem o comportamento de binários Go.

## 2026-12-19 — Monitoramento externo falhou por cache DNS da VPS após o cutover

**Problema.** Na primeira publicação de versão executada já na Contabo (0.2.29), as verificações `api-externa` e `tls` do `portal-monitor` falharam depois da recriação dos containers, embora o health público acessado fora da VPS estivesse íntegro. A investigação mostrou que o `systemd-resolved` da VPS ainda respondia `<IP-da-VPS-antiga>` — o IP antigo da Oracle — para `portal.anducore.com`, enquanto `dig @8.8.8.8` já retornava `<IP-da-VPS>`, o IP definitivo da Contabo. O monitoramento consulta o domínio público a partir da própria VPS, portanto herdou o cache DNS local obsoleto.

**Solução adotada.** O cache foi limpo com `sudo resolvectl flush-caches`; imediatamente `portal.anducore.com` passou a resolver para o IP correto na VPS e a rodada seguinte do monitoramento reportou 15/15 verificações `ok`. Nenhuma alteração de aplicação, DNS, certificado ou firewall foi necessária. A armadilha foi incorporada ao runbook de disaster recovery porque é especialmente provável nas horas seguintes a um cutover de DNS.

**Motivo da direção.** Tratar como falha de aplicação ou recriar certificado/firewall seria ação sem causa raiz e poderia introduzir risco operacional. A comparação entre o resolvedor local e um resolvedor público independente evidenciou que se tratava somente de cache de DNS; a limpeza explícita é a intervenção mínima, reversível e sem impacto nos dados ou no serviço.

## 2026-12-19 — Dispositivos desligados continuavam online após queda de energia do servidor

**Problema.** Após uma queda de energia que afetou simultaneamente o servidor DMC e estações com agente, dois dispositivos desligados há mais de duas horas continuavam exibidos como `online` — um Ubuntu e uma estação Windows INSIDER — enquanto seus `last_seen_at` permaneciam parados no instante da queda. A investigação mostrou que o status persistido no SQLite só era revertido para `offline` no encerramento do handler websocket do agente. Quando o próprio servidor morria abruptamente, esse handler não executava; ao reiniciar, o hub de sessões em memória começava vazio, mas nenhuma reconciliação corrigia linhas persistidas como `online`. Como os agentes desligados nunca reconectavam, nenhum heartbeat posterior recriava o ciclo e o estado incorreto ficava indefinido. Havia agravante também no shutdown controlado: `http.Server.Shutdown` não fecha conexões websocket hijacked e o método existente `closeAll` não era chamado no encerramento do serviço, portanto até reinício limpo podia deixar o mesmo estado residual.

**Solução adotada (0.2.29).** Dois mecanismos complementares foram implementados. Na inicialização, antes de aceitar conexões, o servidor reconcilia todos os dispositivos persistidos como `online` para `offline`; agentes realmente ligados voltam a `online` no primeiro heartbeat após reconectar. No encerramento controlado, as sessões websocket de agentes são fechadas explicitamente e o processo aguarda sua finalização por até cinco segundos para que os handlers gravem a transição offline. A mesma reconciliação foi aplicada após importação de backup, porque um banco restaurado pode conter presença obsoleta do momento da exportação. Testes de regressão cobrem tanto a conversão somente de dispositivos `online` na reconciliação — preservando `offline`, `pending` e `disabled` — quanto o fechamento de uma sessão real de agente com transição persistida para `offline`.

**Motivo da direção.** A fonte operacional da verdade imediata é a sessão websocket viva, enquanto o banco é apenas projeção durável dessa presença. Como nenhum agente pode estar conectado a um processo recém-iniciado, marcar todos os `online` persistidos como `offline` na inicialização é sempre seguro e elimina também o caso de queda abrupta em que nenhuma limpeza executou. O fechamento explícito no shutdown reduz a janela incorreta e permite finalização ordenada de operações dependentes, mas não substitui a reconciliação de inicialização — ela continua necessária para crash, queda de energia e restauração de backup. Derivar a exibição somente da idade do `last_seen_at` não foi escolhido como correção principal porque faria interface e autorização divergirem do estado persistido sem corrigir a fonte do problema.

## 2026-12-20 — Janela de consentimento em branco no Linux e consentimento impossível em máquinas não supervisionadas

**Problema.** Na validação de campo da 0.2.27 em Ubuntu 26.04 GNOME/Wayland, o consentimento local de captura exibia uma pequena janela em branco que desaparecia após breve momento, impossibilitando autorização. O caminho Linux dependia de zenity/kdialog como única opção interativa — caixa preta externa sensível ao ambiente gráfico repassado (barramento D-Bus, backend GTK, Wayland vs Xwayland), a mesma classe de fragilidade que as ferramentas externas de captura. Em paralelo, a política de consentimento era exclusivamente global: servidores não supervisionados e terminais de monitoração em locais inacessíveis não têm usuário local para consentir, tornando a exigência de consentimento inviável nesses cenários sem abrir mão dela no restante do parque.

**Solução adotada (0.2.28).** Dois eixos independentes. Primeiro, o agente Linux passou a implementar o próprio diálogo de consentimento diretamente sobre o protocolo X11, reexecutando a si mesmo como helper dentro da sessão gráfica com as credenciais do usuário — o desenho já comprovado no Windows com MessageBox nativo. Por ser X11 puro, funciona em sessões X11 e em Wayland via Xwayland (presente por padrão), sem nenhuma dependência externa; zenity/kdialog restaram apenas como contingência quando não há conexão com o servidor X. Segundo, a política de consentimento ganhou exceção por dispositivo persistida (`device_consent_policies`), gerenciada somente por administradores com auditoria, prevalecendo sobre a global — permitindo marcar máquinas não supervisionadas individualmente como desativadas/somente indicação sem enfraquecer o restante do parque.

**Motivo da direção.** Escrever o diálogo em X11 puro em vez de depurar zenity foi decisão de confiabilidade: mesmo corrigido o caso específico, depender de ferramentas gráficas externas recriaria a mesma fragilidade em cada distribuição/ambiente, exatamente o problema que a captura nativa X11 da 0.2.27 já havia eliminado para captura de tela. A exceção por dispositivo (e não por grupo ou global ampliada) foi o menor mecanismo que atende o cenário real sem multiplicar superfície de configuração; a restrição a administradores e a auditoria preservam a propriedade de segurança de que reduzir consentimento é decisão privilegiada e rastreável.

## 2026-12-17 — Script de instalação WinRM quebrava com erro de parse MissingArgument antes do msiexec

**Problema:** na primeira validação de campo da instalação remota WinRM após a correção da cópia por pull, o download e a verificação de integridade do MSI completaram com sucesso, mas a etapa de instalação falhou imediatamente com `o instalador retornou código 1` seguido de fragmentos CLIXML com `ParserError` e `MissingArgument`. A causa raiz estava na geração do array de argumentos do PowerShell: os elementos `/i`, `/qn`, `/norestart` e `/l*v` eram inseridos como itens nus (sem aspas) em `@(/i, ...)`, e o parser do PowerShell interpreta `/` como operador de divisão sem operandos, abortando o script inteiro em tempo de parse — o msiexec nunca executava. O defeito era latente desde a introdução da implantação remota: como a cópia anterior por stdin nunca terminava em redes reais, a etapa de instalação nunca havia sido exercida de verdade em campo. O problema foi reproduzido localmente com o parser `System.Management.Automation.Language.Parser` antes da correção.

**Solução:** na versão 0.2.24, todos os elementos do array passaram a ser citados com aspas simples pela função `psSingleQuoted` (que também escapa aspas simples internas), a geração do script foi extraída para a função pura testável `windowsInstallScript` e testes de regressão passaram a verificar que nenhum elemento do array fica sem citação. Os demais scripts PowerShell gerados (download, preparação, limpeza e verificação) foram validados com o parser real e não apresentam o defeito; o caminho SMB/RPC usa linha de comando `cmd` e não é afetado.

## 2026-12-17 — Cópia do MSI pelo stdin do WinRM paralisava lotes de implantação remota

**Problema:** em um lote real de 31 dispositivos Windows, os cinco primeiros alvos ficaram mais de uma hora na etapa "Copiando pacote" sem concluir, sem falhar e sem liberar a fila — apenas um alvo desligado falhou rápido, na conexão. A cópia transmitia os bytes do MSI pelo stdin de um PowerShell remoto via WinRM, e a investigação revelou a combinação de três fatores: o transporte NTLM da biblioteca `masterzen/winrm` limita a sessão a uma única conexão TCP por host (`MaxConnsPerHost = 1`, porque a autenticação NTLM é vinculada à conexão); o laço interno de polling de saída da biblioteca dispara operações `Receive` continuamente, e como o script de cópia não produz saída, cada `Receive` fica retido no serviço WinRM do destino por até 60 segundos (`OperationTimeout` PT60S) segurando a única conexão; os chunks de stdin (~32 KiB por requisição `Send`) ficam famintos atrás desses `Receive` bloqueantes, reduzindo a transferência a dezenas de KiB por minuto — horas para um único MSI. O timeout de 15 minutos por alvo e qualquer cancelamento também precisavam disputar a mesma conexão, o que explica nem as falhas aparecerem no tempo esperado.

**Solução:** o método WinRM foi reescrito na versão 0.2.22 para copiar por **pull**: o PowerShell remoto baixa o MSI diretamente do endpoint público `/api/v1/agent-updates/windows/x64/download` do servidor DMC com até três tentativas e verifica tamanho/SHA-256 do manifesto assinado antes de instalar; nenhum comando WinRM usa mais stdin. Como a integridade é garantida pelo hash e o artefato é público, a validação de certificado TLS é desligada somente nesse download para não falhar com certificados autoassinados comuns em redes empresariais. Complementarmente, o endpoint de download foi excluído do timeout genérico do middleware e teve o prazo de escrita estendido para não truncar downloads em links lentos. O mesmo lote ganhou cancelamento (`POST /remote-deployments/{id}/cancel`) e o servidor ganhou reinício assistido pela interface para destravar situações futuras sem acesso ao sistema operacional. Detalhes e alternativas no ADR `0002-copia-pull-instalacao-remota-winrm.md`.

**Direção registrada:** WinRM (com NTLM sobre a biblioteca atual) não deve ser usado para transferência de volume — nem arquivos nem streams longos por stdin; o transporte é adequado apenas a comandos curtos de orquestração. Transferências devem usar canais nativos de arquivo (SMB, HTTP pull) sempre que possível. Ao depender de bibliotecas com concorrência interna opaca (polling em laço, restrições de conexão por autenticação), validar o comportamento sob carga real de volume antes de adotar o padrão em fluxos de implantação, e não assumir que timeouts de contexto Go interrompem operações que a biblioteca executa com `context.Background` interno.

## 2026-12-16 — Consulta do Event Viewer exigia orçamento global, nível 0 e codificação explícita

**Problema:** o endurecimento da consulta remota de logs da versão 0.2.18 encontrou três armadilhas específicas do Windows. Primeiro, aplicar o orçamento de varredura independentemente por canal multiplicaria o trabalho total pelo número de canais solicitados, enfraquecendo o limite operacional da consulta. Segundo, muitos eventos exibidos como “Informações” usam `Level` 0 (`LogAlways`) em vez do nível 4; filtrar somente os níveis 1–5 omitiria eventos informativos reais. Terceiro, a saída de um script PowerShell redirecionado não deve ser tratada implicitamente como UTF-8, sob risco de corromper acentuação e mensagens localizadas antes do parsing JSON.

**Solução:** o coletor passou a descontar o orçamento de varredura globalmente entre todos os canais da mesma consulta e a registrar aviso de truncamento quando ele é consumido. O mapeamento normalizado passou a tratar nível 0 como `information` e a incluir esse nível quando o filtro de informações é solicitado. O script enviado ao PowerShell passou a configurar explicitamente a saída do console como UTF-8 e a transportar os filtros como payload JSON em Base64; a coleta real foi revalidada em Windows com retorno de eventos, contagem de varredura e aviso de limite.

**Direção registrada:** limites de custo de operações que atravessam múltiplas fontes devem ser globais à operação, não renovados silenciosamente por fonte. Ao lidar com severidades do Event Viewer, não assumir que “Information” corresponde apenas ao nível 4; e ao executar processos externos com texto localizado, fixar entrada/saída e codificação em vez de depender de padrões do console.

## 2026-12-16 — Resumo persistente do dashboard duplicava dados na expansão

**Problema:** no dashboard expansível do dispositivo, o resumo compacto permanecia visível quando um cartão era aberto. No cartão de desempenho, CPU, memória e GPU apareciam no resumo e novamente no bloco detalhado; contagens/estados de serviços, sessões, inicialização, armazenamento e outros cartões também podiam se repetir, produzindo ruído visual e sensação de interface inconsistente.

**Solução:** o componente compartilhado `DashboardCard` passou a tratar o resumo como conteúdo exclusivo do estado recolhido. Ao expandir, o resumo é recolhido com transição, recebe `aria-hidden`/`inert` e deixa de ser referenciado por `aria-describedby`; ao recolher, ele retorna normalmente. A implementação é centralizada, portanto vale para todos os cartões sem depender de correções individuais. Testes SSR de regressão verificam a presença/ausência correta da referência de acessibilidade e o detalhe expandido.

**Direção registrada:** resumo e detalhamento não devem competir visualmente no mesmo estado. No dashboard, o resumo existe para triagem quando o cartão está fechado; quando aberto, o conteúdo detalhado passa a ser a fonte única de leitura, ainda que alguns valores essenciais apareçam ali como parte do detalhe.

## 2026-12-16 — Acúmulo de artefatos antigos no catálogo operacional disparou projeção de disco

**Problema:** o diretório ativo `/opt/anducore-portal/artifacts/files` acumulava todos os instaladores publicados desde as versões iniciais, mesmo quando o manifesto ativo passava a referenciar somente a versão mais nova. Como cada implantação também copiava o catálogo inteiro para um backup pré-release, versões antigas ficavam duplicadas no diretório ativo e nos backups. Na publicação da 0.2.16, o monitoramento projetou que o disco da VPS atingiria 85% em aproximadamente 43,1 horas, com uso atual de 60% e inclinação de 0,58 ponto percentual/hora; era um alerta operacional real de capacidade, não uma falha da aplicação.

**Solução:** depois da validação machine-to-machine, os 88 arquivos presentes no diretório ativo mas não referenciados pelo manifesto 0.2.16 foram removidos somente após cada um ter sido confirmado no backup `/opt/anducore-portal/artifacts-backup-pre-0.2.16-20261216T133149Z` com o mesmo tamanho e SHA-256. A limpeza liberou 1.257.310.738 bytes, reduziu o uso observado de 60% para 57% e manteve somente os seis artefatos ativos no catálogo montado pelo container. Nenhuma versão foi perdida porque as cópias de backup permaneceram fora do diretório ativo; a rodada seguinte do monitoramento recuperou `disco-tendencia` e terminou com 15/15 verificações `ok`.

**Direção registrada:** o catálogo ativo não deve ser tratado como arquivo histórico de versões. Arquivos não referenciados pelo manifesto precisam sair do diretório montado depois da validação operacional e de confirmação de cópia íntegra em backup; a retenção/limpeza dos backups de catálogo, que crescem centenas de megabytes por release, exige política operacional explícita antes que a projeção de capacidade reapareça. Não se deve silenciar esse tipo de alerta relaxando limiares do monitoramento.

## 2026-12-16 — Limpar subchave de inicialização desabilitada poderia apagar outras entradas preservadas

**Problema:** a implementação inicial da reabilitação de programas de inicialização no Windows tentava remover a subchave controlada `AnducoreDMC-Disabled` depois de mover um valor de volta para `Run`/`RunOnce`. A API `RegDeleteKey` remove a chave **e seus valores**, não apenas a chave vazia; se outros programas continuassem desabilitados na mesma subchave, seus comandos preservados seriam apagados, convertendo uma operação reversível em perda de configuração.

**Solução:** antes de fechar a versão 0.2.16, a remoção passou a ocorrer somente quando a subchave não contém mais valores; quando outros itens permanecem desabilitados, a subchave é preservada. Testes nativos de Registro cobrem tanto a preservação de outras entradas desabilitadas quanto a recusa de sobrescrever uma colisão diferente no destino.

**Direção registrada:** mecanismos reversíveis de administração devem ser tratados como dados do usuário/administrador, não como cache descartável do DMC. Qualquer limpeza de chave, arquivo ou diretório de controle precisa primeiro provar que está vazia e nunca deve apagar entradas preservadas de outras operações.

## 2026-12-16 — CSS fora de camadas vencia utilitários do Tailwind v4 e duplicava espaçamentos

**Problema:** o site comercial apresentava espaçamento vertical excessivo entre a barra superior e o conteúdo e entre vários elementos internos. A medição em navegador mostrou que seções marcadas com overrides utilitários como `pt-0`, `pb-0` ou `pt-4` renderizavam o padding completo de `.marketing-section` (5,5rem em cima e embaixo). A causa raiz era de cascata CSS: o Tailwind v4 emite utilitários em `@layer utilities`, enquanto o CSS customizado do portal-web era escrito fora de qualquer camada — e CSS não-envelopado em camadas tem prioridade sobre CSS em camadas independentemente da ordem ou especificidade aparente. Os utilitários nunca chegavam a vencer as classes customizadas quando ambos definiam a mesma propriedade, sem nenhum aviso de build.

**Solução:** todo o CSS customizado do portal-web passou a ser envelopado em `@layer components`, que precede `@layer utilities` na ordem de camadas do Tailwind v4, restaurando o comportamento esperado de os utilitários vencerem. A validação em navegador confirmou a faixa Beta com 16px/0 (antes 88px/88px incorretos) e cada seção da homepage cerca de 190px mais compacta; a área autenticada foi comparada com produção sem regressões. Em seguida os paddings intrínsecos também foram moderados: hero da homepage de 96px para 64px, `.marketing-page-hero` de 4,8rem para 3,25rem e `.marketing-section` de 5,5rem para 4rem.

**Direção registrada:** neste projeto, CSS customizado convivendo com Tailwind v4 deve sempre ficar em `@layer components` (ou camada equivalente documentada); escrever CSS unlayered silenciosamente desativa overrides utilitários. Ao investigar espaçamento ou estilo inesperado, medir o estilo computado no navegador antes de ajustar valores, porque a divergência pode ser de cascata/camadas e não dos valores declarados.

## 2026-12-15 — Projeção WMI não pode assumir propriedades opcionais inexistentes

**Problema:** a otimização da coleta ampliada de hardware tentou projetar somente propriedades usadas nas consultas `Get-CimInstance -Property`. Em algumas classes WMI, campos aparentemente úteis não fazem parte do esquema instalado — `Family` em `Win32_ComputerSystemProduct`, `Manufacturer` em `Win32_Battery`/`Win32_PortableBattery` e `LocationInformation` em `Win32_PnPEntity` no Windows avaliado. Como o CIM rejeita a consulta inteira quando uma propriedade projetada não existe, fontes importantes chegaram a desaparecer com erro `Consulta inválida` antes da correção.

**Solução:** a projeção foi mantida somente com propriedades válidas das classes consultadas, removendo esses campos opcionais das listas projetadas; valores equivalentes simplesmente ficam ausentes quando o sistema não os expõe. A consulta também ganhou margem de timeout de 20 segundos porque máquinas com muitos dispositivos PnP podem levar vários segundos mesmo com projeção. A validação final em Windows real reportou 225 componentes, incluindo câmera e sensores, com somente a fonte WMI específica de TPM ausente no contexto de teste.

**Direção registrada:** otimizações de consulta WMI/CIM neste projeto devem respeitar o esquema real da classe e nunca sacrificar cobertura para reduzir custo; propriedades não padronizadas precisam ser omitidas da projeção ou consultadas separadamente de forma tolerante. Ao alterar inventário depois de artefatos de release já gerados, os pacotes precisam ser regenerados e revalidados antes do fechamento da versão.


## 2026-12-15 — Classe PnP real `Camera` ficou fora da classificação inicial

**Problema:** a primeira validação em Windows real reportou 222 componentes, mas a estação possuía uma câmera enumerada por `Win32_PnPEntity` com `PNPClass` igual a `Camera`. A classificação inicial cobria apenas `Image` e nomes de câmera dentro da classe `Media`, portanto o dispositivo real era silenciosamente omitido apesar de a documentação da versão mencionar câmeras. A mesma revisão mostrou dispositivos das classes `Sensor` e `Proximity` sem categoria.

**Solução:** antes da regeneração final dos pacotes 0.2.14, o classificador passou a mapear `Camera`/`Image` para `camera` e `Sensor`/`Proximity` para `sensor`; o painel ganhou rótulo/tradução de sensores e o teste de inventário Windows passou a cobrir essas classes. A validação final no mesmo hardware reportou 225 componentes, incluindo uma câmera e dois sensores.

**Direção registrada:** classificadores baseados em classes de dispositivo devem ser confrontados com as classes realmente presentes em hardware representativo, não apenas com nomes amigáveis ou documentação aproximada. Ao prometer uma categoria de inventário, a versão precisa ter evidência de coleta ou uma limitação explícita.


## 2026-12-15 — Identidade PCI de rede não pode vir do primeiro ancestral do caminho sysfs

**Problema:** a revisão final da deduplicação Linux mostrou que `/sys/class/net/<iface>/device` resolve para um caminho que pode conter pontes/controladoras PCI ancestrais antes do dispositivo final. A implementação inicial escolhia o primeiro componente com formato de slot PCI no caminho completo; uma placa de rede podia ser mesclada com sua ponte PCI e um adaptador de rede USB podia herdar indevidamente a identidade da controladora USB PCI.

**Solução:** a identidade forte `pci:<slot>` passou a ser derivada somente quando o próprio componente final resolvido em sysfs tem formato exato de slot PCI. Adaptadores USB ou outros barramentos continuam identificados pelo caminho sysfs próprio, sem herdar o ancestral PCI. O teste unitário cobre tanto a escolha do endpoint final quanto a rejeição do ancestral em caminho USB.

**Direção registrada:** identificadores usados para deduplicação forte devem representar o dispositivo final, nunca apenas um ancestral no caminho de barramento; ao inspecionar sysfs/udev, o código precisa distinguir topology path de device identity.

## 2026-12-15 — SQL enviado a `docker exec` sem `-i` não chega ao PostgreSQL

**Problema:** durante a validação machine-to-machine da publicação 0.2.13, uma primeira tentativa de criar conta/instalação temporárias por `sudo docker exec anducore-portal-postgres psql ... <<SQL` aparentou executar sem erro, mas nenhuma linha foi inserida. A chamada ao portal retornou 401 porque a credencial nunca existiu no banco. A causa foi operacional: sem a opção `-i`, o `docker exec` não conecta a entrada padrão ao processo; o SQL do here-doc não chegou ao `psql`.

**Solução:** a validação foi repetida usando `docker exec -i` para os comandos alimentados por stdin, com `psql -v ON_ERROR_STOP=1` e confirmação explícita de que a instalação temporária existia antes de chamar o endpoint. A limpeza por `DELETE ... -c` removeu a conta temporária ao final; a credencial em si não foi registrada em logs nem documentação.

**Direção registrada:** ao operar PostgreSQL ou outro comando interativo dentro de container, usar `docker exec -i` sempre que a entrada padrão carregar comandos e, em procedimentos delicados, comprovar a mutação esperada antes de prosseguir. Não interpretar ausência de erro como evidência de que SQL enviado por stdin foi executado.

## 2026-12-15 — Build Windows podia escolher o bash do WSL para empacotar DEBs

**Problema:** a geração dos pacotes Linux 0.2.13 falhou em uma estação Windows com `go: command not found` dentro de `agents/linux/packaging/build-deb.sh`. O script PowerShell localizava genericamente `bash`; em computadores com WSL instalado, `C:\Windows\System32\bash.exe` tem precedência e inicia um ambiente Linux. Nesse ambiente o Go Windows existe apenas como `go.exe` em `/mnt/c/...`, não como comando `go`, além de o empacotamento depender de paths/ferramentas Windows.

**Solução:** `tools/build-windows-installers.ps1` passou a exigir explicitamente o Git Bash de Git for Windows (`C:\Program Files\Git\bin\bash.exe` ou `usr\bin\bash.exe`) em vez de resolver genericamente `bash`. O Git Bash/MSYS preserva os paths Windows no formato esperado e encontra o toolchain Go Windows usado pelo restante do build; se ele estiver ausente, o build falha cedo com orientação clara.

**Direção registrada:** scripts de release Windows que dependam de MSYS/Git Bash não devem resolver apenas o nome `bash`, porque WSL também responde a esse executável com semântica de ambiente diferente; a escolha do interpretador precisa ser explícita ou validada no início do build.

## 2026-12-14 — Bootstrap do painel interno não era reproduzível na implantação

**Problema:** a implementação inicial do painel administrativo interno já tinha autenticação, MFA e bootstrap do primeiro usuário no backend, mas a implantação Docker/Ansible não expunha o e-mail/nome do bootstrap nem montava a senha como secret. Na prática, o primeiro usuário interno só poderia ser criado por alteração manual de ambiente ou SQL, e a criação/desativação de usuários posteriores ainda dependeria de acesso direto ao banco — inaceitável para uma área administrativa protegida por menor privilégio.

**Solução:** antes de fechar a versão 0.2.3, o Compose, `.env.example`, exemplo de configuração e template Ansible passaram a receber `PORTAL_INTERNAL_ADMIN_BOOTSTRAP_EMAIL`/`DISPLAY_NAME` e o secret `portal_internal_admin_bootstrap_password`. O binário `portal-api` também ganhou modos operacionais documentados para provisionar usuários adicionais `viewer`/`operator` com senha inicial lida de arquivo e para desativar usuários revogando sessões internas, ambos com auditoria. O bootstrap continua deliberadamente restrito ao estado com `internal_users` vazio.

**Direção registrada:** recursos administrativos que exigem provisionamento privilegiado não estão completos apenas porque o código de bootstrap existe; o caminho de implantação, secret, auditoria e ciclo de vida/offboarding dos usuários precisa estar reproduzível e documentado antes do marco ser considerado pronto.

## 2026-12-14 — Pré-visualização mobile mascarava overflow real em 360 px

**Problema:** a primeira validação visual da responsividade usava uma janela/redimensionamento aparentemente estreito, mas a viewport CSS real ficou próxima de 498 px por causa do chrome da janela/escala da pré-visualização. Nessa largura intermediária os filtros da lista de dispositivos pareciam corretos; somente uma captura com emulação real de 360 px revelou que os seletores e selos longos de status ainda ultrapassavam a largura útil.

**Solução:** a validação passou a usar Chrome headless controlado por DevTools Protocol com `Emulation.setDeviceMetricsOverride`, medindo `document.documentElement.clientWidth`/`scrollWidth` além de capturar screenshots. As rotas autenticadas foram auditadas em 360×740 px, as páginas mais densas também em 320×700 px e o desktop foi conferido em 1280×800 px. Os filtros foram reorganizados em grade/linhas próprias e os cartões passaram a permitir quebra dos selos em vez de overflow.

**Direção registrada:** validação de layout mobile neste projeto não deve confiar no tamanho externo da janela ou em uma captura escalada; deve registrar a viewport CSS real e comparar `scrollWidth` com `clientWidth`, usando emulação explícita de 320/360 px sempre que o alvo for smartphone.

## 2026-12-14 — Beta externo instalado pela 0.2.0 não conseguia ativar sem configurar chave pública

**Problema:** um usuário beta instalou o servidor Windows 0.2.0 e a tela de licenciamento bloqueou a ativação com a orientação para definir `license_public_key`/`DMC_LICENSE_PUBLIC_KEY`. A especificação técnica já definia a chave pública como incorporada ao servidor, mas o build do MSI continuava gerando `license_public_key` vazio e não havia fallback compilado no executável. O procedimento manual era adequado ao laboratório inicial, porém inaceitável como onboarding do beta fechado: exigia que cada usuário editasse JSON em `Program Files` antes mesmo da primeira ativação.

**Solução:** o build operacional passou a embutir a chave pública Ed25519 do portal no executável do servidor por `ldflags`, usando `tools/signing/license-portal-production-public-key.txt` como âncora pública versionada e permitindo override de build por `DMC_BUILD_LICENSE_PUBLIC_KEY`. Em runtime, `license_public_key`/`DMC_LICENSE_PUBLIC_KEY` continuam tendo precedência para laboratório, desenvolvimento e correção operacional. Instalações 0.2.0 já afetadas podem ser desbloqueadas manualmente conforme o runbook Windows ou atualizadas por um MSI corrigido aplicado manualmente.

**Direção registrada:** material público de confiança necessário ao fluxo inicial de um instalador operacional não pode depender de preenchimento manual pelo cliente. Chaves privadas continuam fora do repositório; chaves públicas de produção podem ser versionadas quando forem âncoras de release, mas rotações precisam ser planejadas antes da troca da chave privada de assinatura.

## 2026-12-13 — ACL de controle do serviço Windows não era explícita do produto

**Problema:** o agente Windows herdava a DACL padrão do Service Control Manager. Essa política já não concedia start/stop a usuários interativos comuns, mas a superfície de controle não era declarada nem preservada pelo instalador do produto; alterações futuras do sistema operacional ou do authoring do MSI poderiam passar despercebidas.

**Solução:** a partir da versão 0.1.44, o MSI do agente passou a aplicar explicitamente uma DACL por `MsiLockPermissionsEx`/`PermissionEx`: `SYSTEM` mantém controle operacional, administradores mantêm controle completo e usuários interativos ficam restritos a consulta/interrogação de estado (`CCLCSWLORC`), sem iniciar, parar, pausar, alterar configuração ou alterar ACL. Em Linux, a validação foi documentada: o controle da unidade systemd de sistema exige autenticação administrativa pela política padrão do polkit, e identidade/configuração permanecem restritas a `root` (`/etc/dmc` modo `700`, configuração modo `600`, unit modo `644`).

**Direção registrada:** permissões de serviço que façam parte da superfície de segurança devem ser explícitas no empacotamento ou documentadas como decisão do sistema operacional. Essas proteções reduzem interferência de usuários comuns, mas nunca devem ser apresentadas como defesa contra administrador local/root.

## 2026-12-13 — Nomes Linux podem virar separadores ao copiar para Windows

**Problema:** durante a revisão final da cópia recursiva multiplataforma foi identificado que um nome válido em Linux contendo `\` — por exemplo `..\..\arquivo` — deixaria de ser apenas um nome ao ser concatenado em um destino Windows, onde passaria a significar separador de diretório. Sem validação no servidor, uma entrada descoberta na árvore de origem poderia produzir um caminho fora da pasta de destino pretendida. Segmentos `.`/`..` no caminho raiz também podiam contornar a validação contra copiar uma pasta para dentro dela mesma.

**Solução:** a validação de destino passou a usar normalização lexical de separadores, maiúsculas/minúsculas Windows e segmentos `.`/`..` antes da comparação. Além disso, cada nome descoberto passou a ser verificado contra o sistema de destino antes de compor o caminho filho: nomes com separadores, caracteres inválidos de Windows, nomes reservados ou terminados em espaço/ponto são ignorados e contabilizados como entradas ignoradas, sem renomeação automática. Estatísticas de arquivos/pastas copiáveis excluem essas entradas dos denominadores, mantendo o total de ignorados separado. Entradas distintas que colidem apenas por maiúsculas/minúsculas em destino Windows também são ignoradas para evitar mesclagem ou substituição implícita.

**Direção registrada:** composição de caminhos entre sistemas operacionais diferentes deve tratar nomes de entrada como dados não confiáveis e validar a gramática do sistema de destino; nunca concatenar nomes multiplataforma sem essa verificação.

## 2026-12-13 — OpenAPI aceitava YAML parseável, mas com schemas fora da hierarquia

**Problema:** a validação estrutural da versão 0.1.43 mostrou que `RemoteDeploymentTarget` e `AuditEvent` estavam indentados como filhos diretos de `components`, enquanto o conteúdo de `RemoteDeployment` virou chaves soltas `type`/`properties` dentro de `components.schemas`. O arquivo era YAML sintaticamente válido, por isso uma validação apenas de parse não detectava o problema; referências locais para esses schemas ficavam sem resolução.

**Solução:** os três schemas foram reindentados para a hierarquia correta de `components.schemas` e a validação do contrato passou a resolver todas as referências locais `#/...`, além de conferir presença dos endpoints/schemas da versão.

**Direção registrada:** validação de OpenAPI neste repositório deve incluir resolução estrutural das referências locais, não somente parse YAML; mudanças manuais por bloco exigem atenção especial à indentação final do arquivo.

## 2026-12-13 — Teste de cópia recursiva reproduzia produção sem os loops persistentes

**Problema:** o teste ponta a ponta da cópia recursiva apresentou falhas intermitentes em que um diretório continuava em expansão ou uma transferência filha permanecia ativa por mais de dez segundos. A causa não foi perda permanente do trabalho no servidor, mas uma diferença do harness de teste: ele dependia apenas dos gatilhos imediatos de eventos e não executava os laços periódicos `FileTransferQueueLoop`/`FileCopyJobLoop` que existem no processo real. Uma corrida de conexão ou uma tentativa transitória podia, portanto, esperar o timeout longo da etapa sem nova varredura dentro do limite do teste.

**Solução:** o teste passou a reproduzir o ambiente real do servidor: aguarda explicitamente os dois agentes ficarem online e executa os dois loops persistentes com contexto cancelável durante o cenário. O teste de reconciliação também passou a simular uma expansão `processing` interrompida e confirmar que ela retorna para `pending` antes de continuar a cópia. Vinte execuções repetidas do pipeline recursivo passaram após o ajuste.

**Direção registrada:** testes de filas persistentes devem executar o mesmo reconciliador periódico da produção quando dependerem de recuperação de corridas/timeouts; gatilhos orientados a eventos são otimização de latência, não a única garantia de progresso.

## 2026-12-13 — Fila persistente exige transições de estado condicionais e varredura sem limite fixo

**Problema:** durante a revisão da fila persistente de transferências foram identificados dois riscos de corrida/escalonamento que uma implementação simples esconderia: (1) um cancelamento poderia ser persistido enquanto uma transferência em execução era recolocada na fila por desconexão, deixando a linha permanentemente `queued` com `cancel_requested=1` e, portanto, invisível ao selecionador da fila; (2) limitar a varredura aos primeiros N itens ordenados permitiria que muitos pedidos antigos para dispositivos offline impedissem indefinidamente pedidos mais novos cujos dispositivos já estivessem online.

**Solução:** as transições críticas passaram a ser condicionais no próprio SQL: marcar cancelamento só vale em `running`, recolocar na fila só vale em `running` sem cancelamento e a finalização por cancelamento só vale quando o cancelamento já foi persistido. Se a corrida terminar com o item de volta em `queued`, a API recarrega a linha e executa o cancelamento de fila; se terminar com cancelamento marcado, a interrupção finaliza como `cancelled` em vez de reenfileirar. A consulta da fila deixou de usar limite fixo e filtra por SQL apenas itens acionáveis — dispositivos online, ausentes ou em estado terminal de elegibilidade — evitando tanto starvation quanto varredura repetida de pedidos apenas offline.

**Direção registrada:** filas persistentes com ações concorrentes precisam modelar transições de estado no banco, não apenas em memória; testes de corrida devem cobrir cancelamento durante interrupção/restart. Não usar os primeiros N registros de uma fila como substituto de escalonamento quando itens antigos podem permanecer indefinidamente inelegíveis.

## 2026-12-13 — CRLF em scripts DEB impedia instalação remota

**Problema:** a primeira validação real da implantação SSH em Ubuntu falhou no `dpkg` com código 1 depois de copiar e iniciar a configuração do pacote. O arquivo DEB era válido e continha os arquivos esperados, mas os scripts `postinst`/`prerm`/`postrm` tinham sido gerados com quebras CRLF porque o checkout/build aconteceu no Windows; no Linux, o interpretador `/bin/sh\r` inválido impedia a execução do mantenedor. O mesmo risco existia para a unit systemd e o exemplo de configuração embutidos no pacote.

**Solução:** `agents/linux/packaging/build-deb.sh` passou a normalizar explicitamente os scripts de mantenedor, o unit e o exemplo de configuração para LF no diretório temporário do pacote, independentemente do estilo de checkout local. A inspeção dos artefatos gerados passou a incluir conferência da ausência de retorno de carro nos scripts.

**Direção registrada:** todo arquivo interpretado por Linux que seja montado em build Windows deve ser normalizado no momento do empacotamento, não apenas confiado em `.gitattributes`; a validação de release deve inspecionar o artefato final.

## 2026-12-13 — Atualização DEB não pode executar dentro do cgroup do agente

**Problema:** o processo de atualização do agente Linux precisa executar `dpkg -i`, mas o próprio pacote interrompe/reinicia o serviço `dmc-agent`. Se o aplicador fosse um filho comum do serviço, o systemd encerraria o processo junto com o cgroup do agente antes da conclusão da instalação, deixando o resultado indeterminado ou quebrado.

**Solução:** o agente agora valida e prepara o pacote, mas delega a aplicação a uma unidade transient criada por `systemd-run` fora do cgroup do serviço principal. Essa unidade executa o `dpkg`, registra diagnóstico em `/var/lib/dmc-agent/updates/apply-agent-update.log`, tenta reativar o serviço em falha e finaliza de forma independente. O `postinst` reinicia o agente já atualizado.

**Direção registrada:** operações de upgrade que alteram o próprio serviço devem ser desacoplamento do processo que solicitou a atualização; não executar `dpkg` diretamente como filho do agente.

## 2026-12-13 — Catálogo do portal montado, mas ilegível dentro do container

**Problema:** após publicar artefatos no host, o endpoint de autoatualização falhava embora os arquivos existissem em `/opt/anducore-portal/artifacts`. A causa era a combinação de diretórios/arquivos criados como `root:root` ou com permissões insuficientes e o processo do `portal-api` executando como UID/GID fixo `10001`; a montagem bind existia, mas o container não conseguia atravessar/ler o catálogo.

**Solução:** o diretório operacional passou a ser mantido como `root:10001` com modo `0750` e os artefatos/manifestos como `root:10001` modo `0640`. A republicação 0.1.41 validou os hashes no host e também a leitura real dentro do container `anducore-portal-api`.

**Direção registrada:** validação de publicação do portal deve incluir leitura pelo UID/GID do container, não apenas inspeção como usuário administrativo no host; novos artefatos devem ser instalados com dono/modo explícitos.

## 2026-12-13 — Finalização atômica de arquivos exigiu mecanismos diferentes por sistema operacional

**Problema:** a transferência de arquivos precisava concluir a gravação temporária sem substituir um destino existente quando o operador não autorizasse overwrite, mas também sem depender de uma sequência não atômica de verificar existência e depois renomear. A biblioteca padrão do Go não oferece uma operação única multiplataforma com semânticas separadas de substituir/não substituir; em Windows, `os.Rename` não substitui destino existente, enquanto em Unix a substituição é o comportamento padrão e a versão disponível de `x/sys` não expõe `renameat2`/`RENAME_NOREPLACE`.

**Solução:** a finalização foi isolada por plataforma. Em Windows, o agente usa `MoveFileEx` com `MOVEFILE_WRITE_THROUGH`, acrescentando `MOVEFILE_REPLACE_EXISTING` somente quando overwrite foi explicitamente autorizado. Em Unix, overwrite usa `os.Rename`; sem overwrite, o agente cria um hard link do arquivo temporário para o destino — operação que falha atomicamente se o destino já existir — e só então remove o temporário. A abordagem evita corrida de verificação/gravação sem exigir nova dependência de sistema operacional.

**Direção registrada:** operações de escrita em destino potencialmente existente devem usar primitivas atômicas por plataforma ou padrões equivalentes; não usar `os.Stat` seguido de rename como proteção contra substituição.

## 2026-12-13 — Contrato OpenAPI inválido por dois-pontos não citado

**Problema:** a validação YAML da versão 0.1.38 revelou que `contracts/openapi/dmc-server-v1.yaml` já estava sintaticamente inválido desde a documentação da implantação remota: a descrição `windows: winrm (padrão) ou smb_rpc` continha um segundo dois-pontos em texto simples. Builds e testes Go não validam o contrato, então o problema passou despercebido pelas versões intermediárias.

**Solução:** a descrição foi colocada entre aspas e os dois contratos OpenAPI voltaram a ser carregados por parser YAML antes do empacotamento. Direção registrada: qualquer alteração em `contracts/openapi/` deve ser acompanhada de parse YAML explícito, mesmo quando a mudança parecer apenas documental.

## 2026-12-13 — sc.exe e OpenSCManager nativos são inconfiáveis para controle remoto de serviços em builds recentes

**Problema:** a implementação SMB/RPC dependia de ferramentas do próprio Windows para controlar serviços remotos e falhava de múltiplas formas independentes: (1) `sc.exe \host` retornava "comando não reconhecido" para qualquer forma de argumento de servidor no build 26300; (2) `OpenSCManager` via P/Invoke falhava com erro 5 sem impersonação (o RPC do SCM não reutiliza a sessão SMB estabelecida por `net use`/WNet) e com erro 123 sob impersonação `LogonUser` NEW_CREDENTIALS; (3) `schtasks` remoto retornava "não há suporte para o pedido". Até o PsExec original progredia corretamente (copiava serviço, conectava ao SCM), provando que o mecanismo é viável quando implementado com cliente RPC próprio sobre o pipe SMB.

**Solução:** o controle de serviços foi reescrito com a biblioteca pure-Go go-msrpc, que implementa MS-SCMR sobre o pipe SMB `svcctl` com autenticação NTLM na própria sessão SMB criada pela biblioteca — sem qualquer dependência de sessão, impersonação ou ferramentas do sistema operacional. A cópia de arquivos permanece via WNet (comprovadamente funcional no contexto de serviço). A investigação também confirmou que conta local em workgroup exige `LocalAccountTokenFilterPolicy=1` no destino (exceto Administrator embutido) e que a sondagem IPC$/C$ em dois estágios permite distinguir credencial inválida de filtragem UAC automaticamente.

## 2026-12-13 — New-PSDrive -Persist não aceita nome arbitrário para unidade SMB

**Problema:** a primeira implementação do método SMB/RPC de implantação remota (0.1.34) falhava em todo destino com "Para usar o parâmetro de opção Persist, o sistema operacional deve dar suporte ao nome da unidade (por exemplo, letras de unidade A-Z)" — `New-PSDrive -Persist` só funciona com nomes de uma letra.

**Solução:** a sessão SMB passou a ser estabelecida pela API Win32 `WNetAddConnection2` via P/Invoke em PowerShell embutido (mesma API usada pelo `net use`), sem letra de unidade local, com a senha passada em memória pelo stdin — nunca em linha de comando. A correção foi validada ponta a ponta contra um destino Windows 11 real: com credenciais propositalmente inválidas, o alvo respondeu erro Win32 86 (senha incorreta), provando que a negociação SMB completa ocorre até a autenticação.

## 2026-12-13 — Build Docker do portal omitiu pacote compartilhado novo

### Problema

Na primeira tentativa de implantar a versão 0.1.31 na VPS Oracle, o build da imagem `anducore/portal-api:0.1.31` falhou com erro de compilação informando que `github.com/anducore/anducore-dmc/packages/updatemeta` não existia no módulo. Os testes e builds locais passavam porque enxergam todo o monorepo; o problema só apareceu dentro do contexto reduzido do Dockerfile.

### Causa identificada

O `apps/portal-api/Dockerfile` copiava explicitamente `packages/licensing`, mas ainda não copiava o novo pacote compartilhado `packages/updatemeta`, introduzido pela autoatualização do servidor. O arquivo de aplicação foi copiado para a imagem, mas uma de suas dependências internas ficou fora do contexto de build.

### Solução aplicada

O Dockerfile passou a copiar `packages/updatemeta` antes de `apps/portal-api`. A correção foi enviada ao repositório, o pacote de código 0.1.31 foi regenerado a partir do commit corrigido, transferido para a VPS e o build remoto ARM64 foi concluído com sucesso.

### Direção registrada

Sempre que uma aplicação Go passar a importar outro pacote interno de `packages/`, o Dockerfile correspondente precisa ser revisto no mesmo commit. `go test ./...` e builds locais não validam o contexto Docker; antes de implantar uma versão que adiciona dependências internas, executar pelo menos `docker compose build portal-api` ou validação equivalente no ambiente de destino.

## 2026-12-12 — Backup de autoatualização precisa ser útil quando a interface não abre

### Problema

A primeira implementação da autoatualização do servidor previa apenas um snapshot SQLite local antes do Windows Installer. Essa abordagem conflitava com a decisão técnica de backups completos/criptografados antes de upgrades e tinha uma falha operacional mais importante: se a atualização impedisse o serviço/interface de iniciar, não haveria um caminho documentado no próprio produto para usar o artefato de contingência. Um backup que só pode ser restaurado pela interface que justamente falhou não atende ao objetivo de recuperação.

### Solução aplicada

- O snapshot em claro foi substituído por backup `.dmcbackup` completo, usando o mesmo formato XChaCha20-Poly1305/Argon2id já existente, com senha aleatória gravada em arquivo `.key` local somente para contingência operacional.
- O executável do servidor passou a oferecer restauração offline por `-restore-backup`, `-restore-key-file` e confirmação textual `-restore-confirm RESTAURAR`, reutilizando validação de autenticidade, checksums, integridade SQLite, compatibilidade de migrações e rollback automático em falha.
- A documentação passou a separar explicitamente esse backup local de contingência — cuja senha está protegida por ACL/permissões locais restritas a SYSTEM/administradores — dos backups exportados com senha controlada pelo administrador.

### Direção registrada

Todo mecanismo de segurança criado automaticamente antes de uma atualização precisa ter caminho de recuperação testável sem depender da interface atualizada. Backups locais de contingência podem usar senha aleatória local porque o banco operacional já depende das permissões da máquina, mas essa limitação precisa ser explícita e eles nunca substituem backups externos/exportados.

## 2026-12-12 — Upgrade do MSI do servidor resetava a configuração de licenciamento

### Problema

Após a atualização do servidor de 0.1.27 para 0.1.29, a interface administrativa passou a exibir "licença local inválida ou adulterada" e o estado operacional ficou bloqueado, embora o token renovado fosse válido. O log mostrava `chave pública de licenciamento não configurada`. Causa raiz: o MSI instalava `dmc-server.json` como componente comum e o `MajorUpgrade` usava `afterInstallInitialize`, ou seja, a versão antiga era completamente desinstalada antes da instalação da nova. O arquivo de configuração personalizado era removido e substituído pelo placeholder de fábrica (`license_portal_url` apontando para o host de redirecionamento e `license_public_key` vazia), apagando os valores necessários para validar tokens e renovar licenças. Um `<RemoveFile Name="*.*">` na desinstalação agravava o problema ao apagar qualquer arquivo remanescente da pasta. O banco SQLite em ProgramData nunca foi afetado.

### Solução aplicada

- Reparo imediato do laboratório: restauração manual de `license_portal_url` (`https://portal.anducore.com`) e `license_public_key` no config, seguida de reinício do serviço; validação e licenciamento voltaram ao normal sem necessidade de reativação.
- Na versão 0.1.30, o componente do config passou a ser `Permanent`/`NeverOverwrite` e o `<RemoveFile>` curinga foi removido: o arquivo sobrevive a upgrades e até a desinstalações, coerente com a preservação do banco em ProgramData. O agendamento tardio (`afterInstallFinalize`) foi considerado e descartado por introduzir riscos às ações de firewall e ao ciclo do serviço; com o componente permanente, o agendamento original já garante preservação em upgrades futuros.
- A URL padrão do portal foi corrigida para `https://portal.anducore.com` no config de fábrica e no default do código, porque `www.anducore.com` responde 301 e clientes HTTP convertem POST em GET ao seguir esse redirecionamento, quebrando ativação e renovação.

### Direção registrada

Arquivos de configuração editados pelo administrador não devem ser gerenciados como componentes comuns de instalador: ou são permanentes desde o início, ou gerados pela aplicação na primeira execução. O upgrade de qualquer versão até 0.1.29 para 0.1.30 ainda apaga o config uma última vez (o MSI antigo já está instalado sem proteção); o runbook orienta backup manual do `dmc-server.json` antes dessa transição específica.

## 2026-12-12 — Transação Paddle não pode ser faturada antes dos dados de cobrança

### Problema

A primeira concepção do checkout criava a transação server-side já com status `billed` para impedir alteração de itens/quantidades. A documentação do Paddle, porém, exige que uma transação esteja `ready` — com cliente, endereço e itens — antes de ser marcada como `billed`. Como o checkout overlay é justamente o responsável por capturar esses dados, criar a transação somente com itens não garante nem o estado `billed` nem o bloqueio esperado; depender disso deixaria a integração inconsistente ou quebrada em ambiente real.

### Solução aplicada

- A transação inicial passou a ser criada como checkout automático sem forçar `billed`, contendo price ID, quantidade inicial e `custom_data` interno.
- O portal deixou de tratar a quantidade escolhida antes do checkout como autoritativa.
- Eventos `transaction.*` passaram a reconciliar quantidade e valor interno do pedido com os itens reais informados pelo Paddle.
- A concessão de capacidade continua usando exclusivamente a quantidade real dos itens da assinatura criada pelos webhooks, nunca dados do navegador.
- O runbook passou a orientar limites máximos de quantidade nos preços Paddle correspondentes aos limites do catálogo interno.

### Direção registrada

O bloqueio absoluto de edição no overlay não é um requisito de segurança nesta versão. Alteração consciente de quantidade no checkout altera também o valor cobrado pelo Paddle; o risco inaceitável seria confiar em dados de cliente/navegador para conceder capacidade, o que continua proibido. Se uma evolução futura exigir quantidade imutável, será necessário capturar antes os dados de cobrança ou implementar um fluxo de marcação como `billed` quando a transação estiver `ready`, validado em sandbox real.

## 2026-12-12 — Webhooks de cobrança não têm ordem garantida

### Problema

A implementação de billing depende de eventos Paddle para ativar, renovar, reter ou encerrar capacidade paga. A documentação do provedor não garante ordem de entrega e pode reenviar eventos; aplicar o último evento recebido sem controle poderia reverter uma assinatura mais nova para um estado antigo, gerar notificações incorretas ou manter capacidade além do período pago.

### Solução aplicada

- Eventos passaram a ser persistidos por `event_id` antes do processamento e eventos repetidos já processados são descartados.
- Assinaturas passaram a aplicar apenas eventos com `occurred_at` posterior ao último evento efetivamente aplicado.
- O cancelamento local passou a considerar o fim do período pago: uma assinatura ativa com cancelamento agendado não contribui capacidade depois de `current_period_end`, mesmo que o webhook final de encerramento atrase.
- Testes automatizados foram adicionados para evento fora de ordem e fim da capacidade após o período pago.

### Direção registrada

Webhooks de cobrança devem ser tratados como fonte assíncrona, reordenável e repetível. A conclusão visual do checkout no navegador nunca deve conceder capacidade; somente eventos assinados, persistidos e aplicados com controle de ordem podem alterar estado comercial.

## 2026-12-07 — Código MFA rejeitado apesar de aparentemente correto

### Problema

Na primeira configuração real em homologação, o Microsoft Authenticator gerava códigos que o servidor rejeitava.

### Causas identificadas

Foram encontradas duas causas independentes ou potenciais:

1. o relógio do servidor NEON estava aproximadamente 67 segundos adiantado, além da tolerância TOTP;
2. havia problemas de robustez na experiência de configuração: espaços exibidos pelo autenticador não eram normalizados e o QR code regenerado para um segredo já existente não declarava explicitamente SHA1, 6 dígitos e período de 30 segundos.

### Solução aplicada

- Backend e frontend passaram a remover espaços/quebras de linha do código TOTP antes da validação.
- A URL otpauth passou a declarar explicitamente algoritmo SHA1, 6 dígitos e período de 30 segundos.
- Testes automatizados foram adicionados.
- O relógio do servidor foi corrigido inicialmente usando data/hora obtida por HTTPS.
- A sincronização NTP foi diagnosticada e documentada.

### Direção registrada

TOTP continuará sendo o MFA inicial, mas a operação deve documentar claramente a dependência de relógio correto. Problemas de sincronização de tempo devem ser tratados como causa prioritária quando códigos TOTP válidos forem rejeitados.

## 2026-12-07 — Windows Time não sincronizava mesmo com servidores NTP acessíveis

### Problema

O comando `w32tm /resync` retornava que não havia dados de hora disponíveis, embora `w32tm /stripchart` conseguisse consultar normalmente `a.ntp.br`, `time.windows.com` e `pool.ntp.org`.

### Causa identificada

A configuração `MaxAllowedPhaseOffset` estava em `1` segundo. Como o desvio era de aproximadamente 67 segundos, o Windows Time rejeitava a correção por considerá-la grande demais.

### Solução aplicada

- O horário foi corrigido imediatamente por script usando a data de um servidor HTTPS.
- Foi preparada correção permanente aumentando `MaxAllowedPhaseOffset` para 300 segundos.
- O procedimento foi documentado no runbook de instalação/laboratório.

### Direção registrada

Em servidores de homologação ou produção, não basta verificar se o serviço `w32time` está iniciado. É necessário validar fonte NTP, resposta do stripchart, última sincronização e limites de correção de fase.

## 2026-12-07 — MSI falhou ao ser executado de unidade mapeada

### Problema

A instalação do servidor falhou rapidamente com erro 2/arquivo não encontrado quando o MSI foi executado a partir de `R:\FILES\temp`.

### Causa identificada

Unidades mapeadas existem no contexto do usuário interativo, mas a instalação MSI também executa partes no contexto `SYSTEM`, que não enxerga esses mapeamentos.

### Solução aplicada

- O MSI passou a ser copiado para disco local, como `C:\Temp\AnducoreDMC`, antes da instalação.
- O runbook passou a orientar expressamente que servidor e agente não sejam instalados diretamente de unidade mapeada ou compartilhamento de rede.

### Direção registrada

Instalações MSI devem sempre usar caminho local no computador de destino. Compartilhamentos de rede podem ser usados para copiar artefatos, não como local de execução da instalação.

## 2026-12-07 — Primeiro autorregistro silencioso não concluiu com o código inicial

### Problema

O agente foi instalado e o serviço `DMCAgent` ficou em execução, mas o dispositivo não apareceu inicialmente como registrado.

### Causa identificada

O mecanismo silencioso funcionou até o ponto de contatar o servidor, mas o código de ativação informado estava inválido. O serviço continuou tentando com o código original lido na inicialização. A recuperação exigia intervenção manual ou reinício para aplicar um código corrigido.

### Solução aplicada

- Um novo código foi gerado e o enrollment manual foi concluído com sucesso.
- Na versão 0.1.3, o agente passou a reler arquivo de configuração e registro durante as tentativas de autorregistro.
- O agente passou a usar backoff progressivo até 60 segundos, evitando repetição fixa a cada 10 segundos.
- O runbook passou a explicar que MSI instalado não significa enrollment concluído; o enrollment é assíncrono e deve ser verificado pelo log/interface.

### Direção registrada

A instalação silenciosa deve permanecer assíncrona e resiliente: o instalador não deve falhar apenas porque o servidor está temporariamente indisponível. O agente deve continuar tentando e permitir correção operacional posterior sem reinstalação.

## 2026-12-07 — Middleware de timeout interferia no WebSocket do agente

### Problema

O middleware HTTP de timeout tentava escrever resposta depois que a conexão WebSocket já tinha sido hijackeada, causando erro/pânico relacionado a `response.WriteHeader on hijacked connection`.

### Solução aplicada

- O endpoint `/api/v1/agents/connect` passou a ser excluído do middleware de timeout.
- O canal WebSocket passou a ser testado em integração real com agente.

### Direção registrada

Endpoints que usam hijacking, streaming ou conexões persistentes precisam ser explicitamente excluídos de middlewares que assumem ciclo curto de requisição/resposta HTTP.

## 2026-12-07 — Arquivos JSON com BOM eram rejeitados

### Problema

Arquivos de configuração JSON gravados por PowerShell 5.1 podiam conter BOM UTF-8, fazendo o decoder JSON do Go rejeitar a configuração.

### Solução aplicada

- Servidor e agente passaram a remover BOM UTF-8 antes de decodificar configuração.
- O script de build passou a gravar payload JSON sem BOM.
- Testes foram adicionados.

### Direção registrada

Arquivos operacionais gerados ou editados em Windows/PowerShell devem ser tratados como potencialmente contendo BOM. Scripts de build devem escrever UTF-8 sem BOM.

## 2026-12-07 — Agentes antigos não podem receber a primeira atualização remota

### Problema

O comando de atualização remota foi introduzido no canal agente-servidor somente na versão 0.1.4. Agentes 0.1.3 ou anteriores não possuem código receptor para essa mensagem; ao receberem um campo protobuf desconhecido, simplesmente não executam ação. Se a interface permitisse clicar em atualizar esses agentes, a operação pareceria aceita, mas nada aconteceria no dispositivo.

### Causa identificada

Não havia nenhum mecanismo remoto de execução ou atualização nas versões anteriores. É uma limitação de bootstrap da própria capacidade: a primeira versão compatível precisa ser instalada por meio já existente antes que versões futuras possam ser distribuídas remotamente.

### Solução aplicada

- O servidor passou a considerar 0.1.4 como versão mínima compatível com atualização remota.
- O endpoint administrativo retorna conflito `remote_update_unsupported` para agentes anteriores.
- A interface passou a ocultar o botão de atualização para agentes incompatíveis.
- O runbook passou a orientar uma atualização manual inicial para 0.1.4 antes do uso do fluxo remoto.

### Direção registrada

Novas capacidades dependentes de código no agente precisam declarar compatibilidade mínima e falhar de forma explícita no servidor/interface. Não se deve presumir que comandos ignorados por versões antigas foram executados.

## 2026-12-08 — Implantação em massa sem autorregistro aberto

### Problema

A exigência de digitar um código de uso único em cada computador inviabilizaria instalações silenciosas em escala por GPO ou ferramentas de implantação. Ao mesmo tempo, remover completamente o código permitiria que qualquer pessoa capaz de alcançar o servidor criasse autorregistros pendentes falsos ou em volume abusivo.

### Solução aplicada

- Os códigos de ativação passaram a ter quantidade máxima de usos configurável, mantendo uso único como padrão.
- Para implantação em massa, um código reutilizável pode ser embutido em script/GPO e consumido por vários computadores até o limite definido.
- Os dispositivos continuam entrando como aguardando autorização; a aprovação manual permanece obrigatória.
- A aprovação automática baseada apenas no código foi rejeitada neste momento porque um código vazado poderia registrar dispositivos já administráveis.

### Direção registrada

Automação de implantação deve reduzir digitação sem remover os controles de admissão. Preferir credenciais de implantação com escopo, validade e limite de uso a autorregistro aberto ou aprovação automática implícita.

## 2026-12-08 — Elevação do script auxiliar perdia o código de ativação

### Problema

Ao executar `instalar-agente-lab.cmd` sem privilégios administrativos, o script tentava se reexecutar com elevação UAC, mas o PowerShell falhava com `ArgumentList` nulo ou vazio. A elevação não era exibida e a instalação não prosseguia.

### Causa identificada

A variável `ELEVATEARGS` era atribuída e consumida dentro do mesmo bloco `if` do batch. O cmd.exe expande `%ELEVATEARGS%` ao analisar o bloco inteiro, antes da atribuição interna, portanto o PowerShell recebia a expansão antiga/vazia. O código embutido em `DEPLOYMENT_ENROLLMENTCODE` estava correto; a falha estava na reexecução elevada do script.

### Solução aplicada

- O script passou a habilitar `EnableDelayedExpansion`.
- O comando de elevação passou a consumir `!ELEVATEARGS!`, preservando o código de ativação e a opção `/qn` na reexecução elevada.
- Foi validado em um batch mínimo que a expansão atrasada produz o valor esperado antes de invocar o PowerShell.

### Direção registrada

Scripts batch que montam e consomem variáveis dentro de blocos `if`/`for` devem usar expansão atrasada ou evitar variáveis intermediárias. Falhas desse tipo podem aparecer apenas no caminho de autoelevação, mesmo quando a configuração informada pelo operador está correta.

## 2026-12-08 — Script auxiliar de instalação ficou com versão de MSI desatualizada

### Problema

O arquivo `tools/instalar-agente-lab.cmd` continuava procurando o MSI do agente 0.1.7 mesmo depois da geração de instaladores mais novos. Como ele é copiado para `dist/` junto dos pacotes, o assistente poderia falhar por não encontrar o MSI da versão atual.

### Causa identificada

A versão do agente era um valor fixo editado manualmente no batch, sem vínculo obrigatório com a versão passada ao script de build.

### Solução aplicada

- O script de build passou a substituir automaticamente `AGENT_VERSION` pela versão que está sendo empacotada antes de copiar o assistente para `dist/`.
- O valor-fonte foi atualizado para a versão vigente, mas deixou de ser a única proteção contra divergência.

### Direção registrada

Artefatos auxiliares que dependem da versão do pacote devem ser gerados ou parametrizados pelo próprio build sempre que possível. Valores fixos duplicados em scripts tendem a ficar obsoletos mesmo quando o instalador principal está correto.
## 2026-12-08 — `go test -race` indisponível no ambiente Windows sem CGO

### Problema

A validação do marco de inventário/monitoramento falhou ao executar `go test -race ./...` no ambiente Windows local com a mensagem `go: -race requires cgo; enable cgo by setting CGO_ENABLED=1`. Isso poderia ser interpretado incorretamente como falha dos testes ou do código implementado.

### Causa identificada

O detector de concorrência do Go depende de CGO. O ambiente local estava com CGO indisponível/desabilitado, então o próprio toolchain recusou a execução antes de compilar ou executar os testes.

### Solução aplicada

- A limitação foi separada dos resultados reais de validação.
- `go test ./...`, `go vet ./...`, testes de integração do canal/persistência e build TypeScript de produção foram executados com sucesso.
- A validação com race detector fica pendente para ambiente com CGO habilitado ou pipeline Linux/Windows adequado.

### Direção registrada

Não tratar indisponibilidade de ferramenta como reprovação funcional. Quando race detector for exigido, provisionar toolchain compatível com CGO em vez de alterar código apenas para contornar a limitação do ambiente.

## 2026-12-08 — Resultado completo de comandos excederia o limite do canal do agente

### Problema

Durante a implementação da execução remota, o agente foi projetado para capturar até 256 KiB em stdout e 256 KiB em stderr. Entretanto, o WebSocket do agente no servidor tinha limite de leitura de 64 KiB. Um comando legítimo com saída grande faria o servidor encerrar a conexão antes de receber o resultado, transformando uma execução válida em desconexão/falha operacional.

### Solução aplicada

- O limite de leitura do canal WebSocket do agente foi elevado para 1 MiB, suficiente para os dois fluxos de saída, metadados protobuf e margem de segurança.
- O agente continuou limitando cada fluxo em 256 KiB e sinalizando truncamento, evitando crescimento ilimitado de memória e banco/rede.
- Testes de ponta a ponta do pipeline de comandos foram mantidos para validar correlação e entrega do resultado.

### Direção registrada

Limites de transporte, protocolo e captura precisam ser dimensionados em conjunto. Ao introduzir payloads maiores em um canal existente, validar também `ReadLimit`, memória, retenção e comportamento de truncamento em vez de considerar apenas o tamanho máximo da mensagem de aplicação.

## 2026-12-09 — `winget` não era encontrado em shells remotos SYSTEM

### Problema

Comandos como `winget upgrade` funcionavam no terminal local de um usuário, mas falhavam no terminal remoto do agente com “comando não reconhecido”. O agente executa como serviço em `LocalSystem`; o `winget` normalmente aparece no PATH do usuário interativo por App Execution Alias em `%LOCALAPPDATA%\Microsoft\WindowsApps`, caminho inexistente ou inaplicável ao contexto SYSTEM.

### Causa identificada

O alias por usuário é apenas uma porta de entrada para o pacote MSIX real. O executável fica em uma versão/arquitetura específica de `C:\Program Files\WindowsApps\Microsoft.DesktopAppInstaller_...`, junto de dependências de pacote. Importar o PATH de usuários interativos para um shell SYSTEM seria inseguro, porque diretórios controlados por usuários comuns poderiam influenciar a resolução de executáveis em um processo privilegiado.

### Solução aplicada

- O agente passou a localizar a versão mais nova compatível com a arquitetura do pacote Desktop App Installer em `C:\Program Files\WindowsApps`.
- O diretório do pacote e as dependências declaradas no `AppxManifest.xml` são acrescentados ao final do PATH dos shells/comandos SYSTEM somente quando o executável real existe.
- Nenhum PATH de usuário comum é importado no contexto SYSTEM.
- A documentação passou a orientar que isso corrige a resolução do comando, mas não transforma o winget em uma operação de contexto de usuário; para reproduzir a sessão de uma conta específica deve-se usar o terminal como usuário.

### Direção registrada

Correções de PATH em contexto privilegiado devem usar somente localizações protegidas pelo sistema operacional ou controladas pelo produto. Diferenças de comportamento entre SYSTEM e usuário interativo devem ser tratadas como diferença de contexto, não apenas como ausência de executável.

## 2026-12-09 — ConPTY criado como SYSTEM não representava corretamente o terminal de outro usuário

### Problema

A composição aparentemente simples `CreatePseudoConsole` como SYSTEM seguida de `CreateProcessAsUser` para o shell não é suficiente para um terminal de usuário correto. A criação pública do ConPTY também cria o conhost associado; sem uma variante por usuário, esse conhost pode ficar no contexto/integridade de SYSTEM e aplicativos de console do usuário podem falhar em APIs como `WriteConsoleInput`.

### Solução aplicada

- O agente passou a autenticar a conta com `LogonUser`, carregar o perfil com `LoadUserProfile`, montar/expandir o ambiente do usuário e criar o processo com `CreateProcessAsUser` usando token primário.
- A criação do ConPTY no modo usuário usa `CreatePseudoConsoleAsUser`, função exportada pelo `kernelbase.dll` do Windows, mas não documentada no SDK público. A implementação do Windows Terminal mostra que ela cria o conhost com o token informado, alinhando o pseudoconsole ao contexto do shell.
- Se a função não estiver disponível, o modo usuário falha explicitamente em vez de criar silenciosamente um terminal com contexto incorreto. O modo SYSTEM continua usando a API pública existente.
- Referências de ambiente como `%USERPROFILE%` são expandidas antes da criação do processo, evitando PATH aninhado não resolvido.

### Direção registrada

A criação de terminal interativo como outro usuário exige que shell, perfil, ambiente e conhost estejam coerentes com o mesmo contexto. A dependência da função exportada não documentada deve ser reavaliada se o Windows passar a oferecer API pública equivalente ou se for implementado um processo helper por usuário.

## 2026-12-09 — Credenciais de terminal não podiam virar segredo persistente ou parâmetro de URL

### Problema

A abertura de terminal como usuário exige senha, mas colocar esse valor em query string o exporia em histórico de navegador, logs HTTP, proxies e diagnósticos. Persistir a senha no servidor ou no agente também ampliaria desnecessariamente o impacto de uma comprometimento.

### Solução aplicada

- O endpoint WebSocket passou a exigir um primeiro frame JSON `open` com contexto, shell, dimensões e credenciais efêmeras. Query string continua servindo apenas para shell/dimensões padrão, nunca para senha.
- O servidor valida limites e versão mínima do agente, encaminha a senha pelo canal protobuf autenticado e apaga as cópias gerenciadas após o envio.
- O agente apaga o buffer protobuf e a representação UTF-16 da senha após autenticar o usuário; o buffer bruto WebSocket também é zerado após o unmarshalling.
- A auditoria registra contexto e usuário-alvo, mas nunca senha nem campo de senha. Testes automatizados cobrem esse pipeline.
- A interface limpa o estado da senha após iniciar a conexão e avisa quando a interface não usa HTTPS.

### Direção registrada

Credenciais operacionais de uso único devem ter escopo e tempo de vida mínimos. Em Go/JavaScript nem toda cópia transitória pode ser apagada de forma absoluta por causa de strings/implementações de runtime, mas nenhuma cópia deve ser persistida, registrada ou mantida intencionalmente após a abertura da sessão.

## 2026-12-09 — `winget` era encontrado, mas a fonte falhava na sessão remota de usuário

### Problema

Depois da correção de resolução do executável, o terminal remoto aberto com credenciais de usuário já executava `winget`, mas comandos como `winget upgrade` retornavam repetidamente `Falha ao pesquisar origem; os resultados não serão incluídos: winget` e não listavam pacotes. O mesmo comando funcionava em um logon local interativo.

### Causa identificada

O problema não era mais PATH. Quando o `winget` é iniciado pelo App Execution Alias ou diretamente do diretório do pacote em `C:\Program Files\WindowsApps`, o processo recebe identidade do pacote `Microsoft.DesktopAppInstaller`. No modo empacotado, o índice da fonte `winget` é tratado como um pacote MSIX por usuário. Sessões criadas por serviço com `LogonUser` carregam perfil/ambiente, mas não reproduzem completamente um logon interativo do Windows; a implantação/registro desse pacote pode falhar nesse contexto, como já ocorre em cenários SSH/WinRM documentados pela Microsoft e pela comunidade.

Registrar manualmente `Microsoft.Winget.Source` com `Add-AppxPackage` é um contorno pontual conhecido, mas não é uma base operacional boa para o agente: exigiria baixar/instalar componentes no perfil do usuário antes mesmo de ele usar o winget, dependeria do estado de pacotes já existente e ainda poderia falhar novamente quando o winget tentasse atualizar automaticamente o índice pela mesma via MSIX.

O próprio winget também possui um modo não empacotado, usado quando o processo não tem identidade de pacote. Nesse modo o índice é mantido como `source.msix` em arquivo local do usuário e atualizado por download comum, sem passar pela implantação MSIX por usuário. Verificação instrumental no Windows mostrou que executar o binário original dentro de `WindowsApps` mantém a identidade do pacote, enquanto uma cópia fora desse diretório remove a identidade e permite que `winget search` e `winget upgrade` funcionem com o armazenamento local em arquivo.

### Solução aplicada

- O agente passou a montar um launcher não empacotado em `C:\Program Files\Anducore\DMC Agent\winget-unpackaged\<pacote>`, área herdada de Program Files e restrita a administradores/SYSTEM para escrita.
- São preparados `winget.exe`, DLLs, metadados e recursos necessários do pacote já instalado e assinado do Desktop App Installer, por cópia local controlada.
- O diretório preparado é colocado no início do PATH dos shells/comandos remotos, antes dos aliases `%LOCALAPPDATA%\Microsoft\WindowsApps`, sem importar PATH controlado por usuários comuns para SYSTEM.
- O cache é versionado pelo nome do pacote, montado em diretório temporário e ativado por renomeação somente depois de validado. Versões antigas são removidas após uma nova preparação bem-sucedida.
- Se a preparação falhar, o agente mantém o comportamento anterior de resolver o executável protegido em `C:\Program Files\WindowsApps`, preservando pelo menos a resolução do comando.
- Foi validado em Windows real que o launcher preparado inicia sem identidade de pacote, usa estado `defaultState` do modo não empacotado e executa pesquisa/listagem de atualizações usando índice local em arquivo.

### Direção registrada

Para operações iniciadas por serviço, preferir um modo de execução que não dependa de implantação MSIX interativa a alterar silenciosamente registros de aplicativos por usuário. A solução deve continuar usando somente arquivos já instalados/assinados no próprio dispositivo e áreas de escrita controladas pelo produto. Se uma versão futura estável do winget oferecer comportamento oficial equivalente para sessões não interativas, reavaliar a necessidade e o escopo desse launcher de compatibilidade.

## 2026-12-09 — Auditoria dentro de transação SQLite bloqueou aprovações rejeitadas por licença

### Problema

Ao registrar o bloqueio de aprovação de dispositivos por licença ausente, inválida ou sem capacidade, a auditoria foi inicialmente gravada enquanto a transação de aprovação ainda estava aberta. O servidor usa SQLite com pool limitado a uma conexão (`SetMaxOpenConns(1)`) para preservar consistência de escrita. A transação já ocupava essa conexão; a escrita independente de auditoria aguardava a mesma conexão e só era liberada pelo timeout HTTP do middleware, fazendo uma resposta de erro levar cerca de 30 segundos.

### Solução aplicada

- Em rejeições de licenciamento, a transação de aprovação passou a ser explicitamente revertida antes da gravação da auditoria.
- O evento `license.approval_blocked` continua registrado sem alterar o estado do dispositivo.
- O teste de capacidade passou a verificar também que o evento de auditoria foi persistido; a execução voltou a ficar abaixo de um segundo no cenário de bloqueio.

### Direção registrada

Com SQLite limitado a uma conexão, nunca executar escrita fora da transação enquanto ela estiver aberta no mesmo fluxo sincronizado. Auditar falhas depois de encerrar a transação ou gravar na mesma transação somente quando o evento deve ser confirmado atomicamente com a mutação principal.

## 2026-12-09 — Ativação gratuita do portal precisava ser confirmada atomicamente

### Problema

A primeira implementação da ativação de instalação executava em passos separados: consumir o código, criar a instalação e persistir a primeira licença. Uma falha intermediária poderia consumir o código sem concluir a ativação. Além disso, a verificação da franquia gratuita antes da inserção não era suficiente isoladamente para impedir que duas requisições concorrentes da mesma conta passassem simultaneamente antes de qualquer instalação existir.

### Solução aplicada

- O portal passou a tratar a ativação gratuita como uma única operação transacional de persistência: código consumido, instalação criada e primeira licença persistida são confirmados juntos ou revertidos juntos.
- A implementação PostgreSQL bloqueia a linha do código e a linha da conta durante a transação, revalidando validade/uso do código e ausência de outra instalação gratuita ativa antes da confirmação.
- Foi adicionado índice único parcial em `installations(account_id)` para `plan='free' AND status='active'` como garantia estrutural de defesa em profundidade.
- A implementação em memória usada nos testes passou a seguir a mesma semântica atômica sob mutex.

### Direção registrada

Mutações comerciais compostas não devem depender apenas de verificações prévias na aplicação. Quando várias escritas representam uma única decisão de negócio, elas devem ser transacionais e, sempre que possível, apoiadas por restrições do banco que continuem valendo sob concorrência ou falha parcial.

## 2026-12-09 — Docker Compose fora de Swarm não aplicou permissão de secret ao arquivo de licença

### Problema

A primeira implantação Docker do portal definiu `mode: 0444` no secret da chave privada de licenciamento. Em Docker Compose fora de modo Swarm essa opção não é suportada e foi ignorada com aviso. O arquivo montado em `/run/secrets/portal_license_signing_key` preservou as permissões do host (`root:root` modo `600`), tornando-se ilegível para o processo `portal-api` executando como usuário não-root; o container entrava em reinício com `permission denied` antes de abrir o serviço.

### Solução aplicada

- A opção `mode` foi removida do Compose para não sugerir comportamento inexistente fora de Swarm.
- A imagem do portal passou a criar usuário/grupo `portal` com UID/GID fixo `10001`.
- A chave privada no host passou a ser configurada como `root:10001` com modo `640`, permitindo leitura somente pelo grupo usado pelo processo correto dentro do container.
- O diretório operacional `secrets` permanece com modo `700`, impedindo acesso de usuários comuns do host mesmo sem depender apenas das permissões do arquivo.
- O ajuste foi validado em VM Ubuntu real: o container passou a ficar `healthy`, o processo executou como `uid=10001 gid=10001`, o secret apareceu como `root:portal` modo `640` e os endpoints de saúde/chave pública responderam pela VM e pela rede do laboratório.

### Direção registrada

Não assumir que recursos de secrets do Swarm valem igualmente em Docker Compose simples. Quando um secret for bind-mount do host, as permissões precisam ser projetadas a partir do UID/GID real do processo no container. É preferível fixar UID/GID de serviço na imagem a executar o serviço como root ou tornar a chave privada legível para todos no host.

## 2026-12-10 — Token recém-emitido foi rejeitado por pequeno desvio de relógio e a ativação ficou sem recuperação

### Problema

Na primeira ativação real do laboratório com portal em VM dedicada, o portal consumiu o código, criou a instalação e emitiu a licença inicial, mas o servidor DMC não persistiu o resultado. O log mostrou `token de licença ainda não é válido`: o relógio do servidor estava alguns segundos atrás do portal e a validação de `nbf` não tinha tolerância de clock skew. Na tentativa seguinte, o mesmo código já aparecia como consumido, deixando a instalação presa entre portal ativado e servidor sem licença.

### Causa identificada

Havia duas falhas combinadas:

1. o verificador JWS/JWT não aplicava tolerância de clock skew entre emissor e verificador, embora portal e servidor sejam máquinas independentes;
2. a ativação não era idempotente do ponto de vista da instalação: depois que o portal confirmava a operação, qualquer falha local do servidor ou interrupção da resposta impedia repetir a entrega da licença/credencial sem intervenção manual.

### Solução aplicada

- `packages/licensing` passou a aplicar tolerância de dois minutos na validação temporal de tokens verificados online, mantendo rejeição de tokens futuros ou expirados além dessa margem e sem remover a exigência operacional de sincronização de relógio.
- O portal passou a vincular a instalação ao código de ativação usado na migração `000002_installation_activation_code.sql`.
- A repetição da ativação pela mesma identidade Ed25519 passou a ser tratada como recuperação/reativação quando o código pertence à mesma conta e a prova de posse é válida. O portal rotaciona a credencial de renovação, invalida a credencial anterior e emite nova versão monotônica da licença, sem criar segunda instalação nem conceder capacidade adicional.
- O mesmo código original pode ser reapresentado para recuperar a mesma instalação mesmo após consumo/expiração, desde que não revogado; um código novo válido da mesma conta também pode ser usado e passa a ser a referência de recuperação.
- Testes automatizados foram adicionados para clock skew, ativação do servidor com token levemente futuro, reemissão de credencial na repetição da ativação, invalidação da credencial anterior e incremento da licença.
- A migração real foi aplicada na VM Ubuntu do laboratório com portal-api `0.1.20` saudável; a instalação de teste criada antes da migração foi vinculada manualmente ao código que já a havia ativado, preservando o histórico e permitindo a recuperação do laboratório.
- A validação real no laboratório confirmou a recuperação: o servidor DMC `0.1.20` repetiu a ativação da mesma instalação com o código original, persistiu a nova licença/credencial, renovações manuais incrementaram a versão da licença e a tentativa de aprovar um sexto dispositivo foi bloqueada por capacidade esgotada.

### Direção registrada

Validação de tempo entre sistemas distribuídos deve assumir pequenas diferenças de relógio mesmo quando NTP é exigido. Operações remotas que concedem credenciais não devem depender de uma única tentativa HTTP perfeita: a repetição segura pela mesma identidade precisa ser projetada como recuperação, com rotação de segredos entregues e sem alterar concessões comerciais.


## 2026-12-10 — Caddy recusou a configuração da SPA por nome incorreto de diretiva

### Problema

Na primeira implantação do portal-web na VM, o container Caddy entrou em reinício contínuo e a raiz do portal ficou indisponível, embora o portal-api continuasse saudável.

### Causa identificada

O `Caddyfile` usou `fileserver`, mas a diretiva correta do Caddy é `file_server`. Como a configuração só foi validada pela inicialização real do container, o erro apareceu no deploy.

### Solução aplicada

A diretiva foi corrigida para `file_server`, a configuração foi validada com `caddy validate --adapter caddyfile` dentro do container e o serviço subiu corretamente. A configuração final também recebeu cache imutável para assets versionados e `Cache-Control: no-cache` para o HTML da SPA.

### Direção registrada

Alterações de configuração de reverse proxy devem ser validadas com o validador nativo da ferramenta antes ou durante a implantação, mesmo quando a alteração parecer pequena.

## 2026-12-10 — Código de migração desaparecia da interface após a operação ser concluída

### Problema

Na validação real do portal 0.1.22, a migração era concluída corretamente no backend: a instalação era revogada e o código de migração era criado no PostgreSQL. Entretanto a interface voltava ao formulário vazio e não exibia o código de uso único, fazendo o operador perder o segredo necessário para concluir a migração.

### Causa identificada

Depois de receber a resposta bem-sucedida, o formulário chamava a recarga da lista de instalações. Essa recarga colocava a página inteira em estado `loading`, substituía a lista pelo componente de carregamento e desmontava o formulário. Como o código de migração existia apenas no estado local daquele formulário, ele era descartado antes de ser renderizado/copiado.

### Solução aplicada

A página de instalações passou a mostrar o bloco de carregamento em vez da lista somente quando ainda não há instalações carregadas. Em recargas posteriores, a lista existente permanece montada enquanto o botão indica carregamento, preservando formulários e estados locais. A correção foi validada no navegador: após confirmar `MIGRAR`+TOTP, a interface exibiu o código de migração, e o código foi usado com sucesso para reativar a mesma identidade com credencial rotacionada.

### Direção registrada

Recargas assíncronas de listas não devem desmontar formulários ou painéis que contenham estado irrepetível, especialmente segredos exibidos uma única vez. Quando uma operação retornar um segredo de uso único, a interface deve preservar o componente até o usuário copiar/descartar explicitamente o valor; recarregamento de dados deve ocorrer em segundo plano ou sem destruir esse estado.

## 2026-12-10 — Utilitário responsivo do Tailwind foi sobreposto por CSS customizado do botão móvel

### Problema

Na primeira validação visual da vitrine comercial em tela grande, o botão hambúrguer continuava visível mesmo quando a navegação desktop já estava disponível.

### Causa identificada

O botão usava simultaneamente a utilidade `lg:hidden` e a classe customizada `.marketing-menu-button`. Como o CSS customizado do portal é não encapsulado em camada e define `display` diretamente, ele tinha precedência sobre a utilidade responsiva gerada pelo Tailwind em `@layer utilities`.

### Solução aplicada

Foi adicionada uma regra explícita no CSS customizado para aplicar `display: none` ao `.marketing-menu-button` em largura mínima de 1024 px. A validação final confirmou botão visível e menu móvel funcional em viewport de 390 px, e botão oculto/navegação principal visível em viewport desktop.

### Direção registrada

Quando um componente tiver classe CSS customizada que define `display`, não depender apenas de utilitários responsivos do Tailwind para sobrescrevê-la. A exceção responsiva deve ser declarada no próprio CSS customizado ou o componente deve ser estruturado sem conflito de camadas.

## 2026-12-10 — Conteúdo editorial novo revelou overflow horizontal em grades móveis

### Problema

Depois que as páginas comerciais receberam textos e cartões mais longos, a validação em viewport de 390 px mostrou conteúdo cortado/estendido além da largura em algumas páginas, embora o documento não apresentasse rolagem horizontal explícita.

### Causa identificada

Vários containers usavam `grid` do Tailwind apenas com classes responsivas como `lg:grid-cols-...`, sem declarar `grid-cols-1` como fallback. Em viewport estreito, os itens eram colocados em uma trilha implícita `auto`, dimensionada pela contribuição de conteúdo. Textos longos e blocos de comando podiam expandir essa trilha além do container. Além disso, os passos editoriais usavam `grid-template-columns: auto 1fr`, e a trilha `1fr` podia preservar mínimo de conteúdo em vez de encolher.

### Solução aplicada

As grades do portal-web passaram a declarar fallback explícito `grid-cols-1` antes das variações responsivas; as trilhas editoriais passaram a usar `minmax(0, 1fr)`. A validação CDP em 390 px confirmou `innerWidth`/`scrollWidth` iguais a 390, botão móvel visível e nenhum elemento ultrapassando a viewport, mantendo as colunas responsivas em telas maiores.

### Direção registrada

Em Tailwind/CSS Grid, `grid` sozinho não define uma trilha responsiva segura. Layouts com classes de coluna apenas em breakpoints devem declarar explicitamente o fallback móvel `grid-cols-1`, e trilhas que precisam encolher devem usar `minmax(0, 1fr)` ou equivalente.

## 2026-12-10 — Encaminhamento de portas do laboratório doméstico não era alcançável pela Internet

### Problema

`portal.anducore.com` passou a resolver para o IP público informado pelo laboratório e o portal respondia corretamente quando acessado da rede local. Entretanto a emissão de certificado Let's Encrypt falhou tanto em `http-01` quanto em `tls-alpn-01` com timeout de conexão. Uma verificação externa independente em vários pontos da Internet também retornou timeout para HTTP.

### Causa identificada

O acesso bem-sucedido a partir da própria rede não comprovava publicação externa: roteadores domésticos frequentemente fazem NAT loopback/hairpin, permitindo que o IP público seja acessado internamente mesmo quando pacotes vindos da Internet não chegam. Em conexão residencial, isso pode ocorrer por CGNAT do provedor, duplo NAT, encaminhamento configurado no equipamento errado ou bloqueio de portas de entrada. Não foi necessário esgotar o diagnóstico porque a decisão operacional mudou antes da produção.

### Solução aplicada

A configuração do Caddy foi revertida para o modo laboratorial `PORTAL_SITE_ADDRESS=:80`, com URL/issuer HTTP locais e `PORTAL_SECURE_COOKIES=false`. O projeto passou a tratar HTTPS, cookies seguros e URL pública `https://` como requisitos da futura implantação de produção em servidor de nuvem adequado, não como requisito do laboratório doméstico. O `Caddyfile` permanece parametrizado para permitir essa transição sem reescrever a configuração.

### Direção registrada

Nunca considerar um serviço publicado externamente apenas porque ele responde pelo IP público dentro da rede local. Antes de ativar HTTPS automático ou exposição pública, validar alcance externo real das portas 80/443 a partir de ponto independente e/ou pelo desafio ACME. Durante a fase de laboratório, o portal permanece em HTTP restrito ao ambiente controlado; não vale a pena manter custo mensal de nuvem nem contornar limitações do provedor residencial até o projeto estar pronto para publicação oficial.

## 2026-12-10 — Porta externa não padrão 8081 permitiu testes externos controlados

### Problema

As portas externas 80/443 não eram alcançáveis a partir da Internet no laboratório residencial, impedindo HTTPS automático e acesso remoto pelo caminho convencional. Ainda assim, o laboratório precisava permitir testes com máquinas de amigos/familiares fora da rede local.

### Solução aplicada

Foi configurado encaminhamento externo TCP `8081` para a porta interna TCP `80` da VM do portal. A URL pública laboratorial passou a ser `http://portal.anducore.com:8081`, mantendo `PORTAL_SITE_ADDRESS=:80` no Caddy e configurando `PORTAL_PUBLIC_URL`/`PORTAL_ISSUER` com a porta externa para que links de confirmação/recuperação sejam gerados corretamente. Verificadores externos independentes retornaram HTTP 200 na homepage e em `/api/v1/health`; um fluxo real de recuperação gerou link com o host e a porta esperados.

### Direção registrada

A porta não padrão é aceita apenas como mecanismo temporário de laboratório. Como o tráfego é HTTP não criptografado, senhas, MFA, sessões, códigos de ativação e downloads podem ser observados por intermediários; use somente contas e dados de teste e evite credenciais reais. Isso não substitui a arquitetura de produção: HTTPS, cookies seguros e entrada pública validada continuam obrigatórios quando o portal for implantado em servidor de nuvem adequado.

## 2026-12-12 — Portas 80/443 da Oracle pareciam liberadas, mas nenhum pacote chegava à VPS

### Problema

Depois da criação da VPS Oracle, SSH funcionava e servidores temporários escutando nas portas 80/443 respondiam localmente, mas testes externos retornavam timeout. A captura com `tcpdump` dentro da VM não mostrava chegada de pacotes externos, indicando bloqueio antes do sistema operacional.

### Causa identificada

As regras de ingress da Security List tinham `80` e `443` preenchidos também como **Source Port Range**. Clientes HTTP/HTTPS usam portas de origem aleatórias, portanto quase nenhum pacote legítimo correspondia às regras. O número correto de 80/443 deve estar em **Destination Port Range**, deixando a porta de origem como `All`/em branco.

### Solução aplicada

As regras de entrada foram corrigidas no console Oracle para TCP origem `0.0.0.0/0`, source port `All`, destination port `80` e `443`, mantendo-as stateful. Testes externos subsequentes retornaram HTTP 200 nas duas portas com servidor temporário.

### Direção registrada

Ao diagnosticar exposição em cloud, separar camadas: security list/NSG, rota/Internet Gateway, firewall do sistema operacional e listener local. `tcpdump` na VM é uma boa forma de distinguir bloqueio de rede externo de problema de aplicação. Em regras de firewall, nunca confundir porta de origem com porta de destino.

## 2026-12-12 — Rede dos containers falhou na imagem Ubuntu da Oracle e o build npm mascarou a causa

### Problema

A construção da imagem ARM64 do portal-web falhou repetidamente com erro interno do npm (`Exit handler never called!`) durante `npm ci`. A falha parecia transitória ou relacionada ao npm/ARM, mas containers também não conseguiam resolver nomes ou alcançar a Internet de forma confiável.

### Causa identificada

A imagem Ubuntu da Oracle trazia regras iptables persistentes com `FORWARD ... REJECT` ao final. Essas regras interferiam no tráfego das interfaces Docker, impedindo comunicação externa de containers. O erro do npm era consequência secundária da rede quebrada dentro do build, não necessariamente um defeito do npm ou da arquitetura ARM64.

### Solução aplicada

As regras persistentes foram ajustadas com backup prévio para permitir o tráfego necessário das interfaces Docker antes do `REJECT` final, além da entrada TCP 80/443. O netfilter-persistent foi recarregado e um teste dentro de container confirmou DNS e acesso HTTPS ao registry npm. O build ARM64 foi reiniciado e concluído.

### Direção registrada

Em VMs cloud com imagens pré-endurecidas, validar rede de containers antes de investigar erros de aplicação. Um teste mínimo de DNS/HTTPS dentro de um container descartável deve fazer parte do checklist quando builds Docker falharem em downloads sem causa clara.

## 2026-12-12 — Titan rejeitou remetente por existirem dois registros SPF

### Problema

O portal autenticou corretamente no SMTP Titan, mas os e-mails de confirmação não chegavam. O log mostrou rejeição `550 5.7.4` com `SPF Record for your domain is not proper` para `support@anducore.com`.

### Causa identificada

O domínio `anducore.com` tinha dois registros TXT SPF separados: um autorizando Titan (`include:spf.titan.email`) e outro herdado da hospedagem Hostgator (`include:websitewelcome.com`). SPF exige no máximo um registro TXT `v=spf1` por domínio; registros múltiplos tornam a avaliação inválida ou imprevisível.

### Solução aplicada

O registro SPF antigo da Hostgator foi removido da zona DNS e foi mantido somente `v=spf1 include:spf.titan.email ~all`. Resolvedores independentes passaram a retornar um único SPF e um teste SMTP `MAIL FROM` sem envio de mensagem passou a retornar `250`. O fluxo real de confirmação de conta foi concluído com sucesso pelo usuário.

### Direção registrada

Alterações de provedor de e-mail exigem consolidar autorização em um único SPF, não empilhar TXT SPF de cada serviço. Quando SMTP autentica mas rejeita o remetente, investigar SPF/DKIM/remetente autorizado antes de trocar senha ou código da aplicação.

## 2026-12-12 — OpenSSH do Windows recusou a chave da Oracle por permissão herdada

### Problema

Depois da correção inicial das permissões da chave SSH no Windows, o cliente OpenSSH voltou a recusar `keys/ssh-key-2026-12-11.key` como “too open”, apontando acesso do grupo `CodexSandboxUsers` herdado da pasta.

### Causa identificada

Ajustar permissões somente no arquivo não foi suficiente porque a herança da pasta no OneDrive/cliente de sincronização recriou ou manteve ACEs adicionais. OpenSSH exige que chaves privadas não sejam legíveis por outros principais além do usuário e contas administrativas do sistema.

### Solução aplicada

A herança foi removida da chave e as ACEs foram reduzidas ao usuário proprietário, `SYSTEM` e `Administrators`. O teste SSH passou a funcionar sem alterar o conteúdo da chave.

### Direção registrada

Chaves privadas operacionais não devem herdar permissões amplas de pastas sincronizadas ou compartilhadas. No Windows, verificar tanto ACL explícita quanto herança; idealmente manter chaves fora de pastas sincronizadas ou aplicar controle rígido imediatamente após copiá-las.

## 2026-12-11 — Build Windows do DEB não preservou bit executável nem oferecia dpkg-deb

### Problema

A primeira geração do pacote DEB do agente Linux no Windows falhou porque `dpkg-deb` não existe no ambiente Git Bash usado para desenvolvimento. Depois de contornar a montagem manualmente, uma inspeção do `data.tar.gz` mostrou o binário `dmc-agent` com modo `0644` em vez de `0755`, embora `chmod 755` tivesse sido executado no staging.

### Causa identificada

O ambiente MSYS/Git Bash do Windows não preserva de forma confiável o bit executável em arquivos ELF Linux sem extensão reconhecida pelo Windows. Além disso, depender de `dpkg-deb` tornaria o empacotamento indisponível na máquina principal de build do projeto.

### Solução aplicada

O script `agents/linux/packaging/build-deb.sh` passou a montar `control.tar.gz`, `data.tar.gz` e o contêiner `ar` do DEB em Python, com proprietário `root:root`, timestamps zerados e modos explícitos por entrada. O binário é sempre empacotado como `0755`, scripts maintainer como `0755` e demais arquivos como `0644`, independentemente das permissões visíveis no sistema de arquivos Windows. Os pacotes amd64/arm64 foram inspecionados após a geração e apresentaram estrutura `debian-binary`, `control.tar.gz` e `data.tar.gz` válidas, arquitetura correta e binário executável.

### Direção registrada

Empacotamento multiplataforma não deve confiar em bits de permissão do filesystem Windows nem exigir ferramentas específicas de Debian quando o formato do artefato é simples e pode ser validado. Mesmo assim, inspeção estática não substitui instalação em Linux real; o primeiro uso operacional do pacote deve ser validado em VM Ubuntu do laboratório.

## 2026-12-13 — Revisão pré-release do CMD Windows encontrou quoting frágil do msiexec

### Problema

A revisão final do CMD pré-configurado da versão 0.2.0 identificou que os caminhos do MSI e do log eram passados ao `Start-Process` como elementos de array sem aspas preservadas. Em perfis cujo `%TEMP%` contivesse espaços, o `msiexec` poderia interpretar o caminho como argumentos separados e falhar antes da instalação.

### Causa identificada

`Start-Process -ArgumentList` recebe uma linha de argumentos, não preserva automaticamente cada elemento como um argumento independente e não adiciona quoting correto a caminhos com espaços. Além disso, usar aspas literais dentro do comando PowerShell embutido em um arquivo CMD poderia quebrar o parsing do próprio batch.

### Solução aplicada

O gerador passou a montar uma linha única de argumentos com os caminhos do MSI/log envolvidos por aspas produzidas por `[char]34`, evitando aspas literais aninhadas no batch. A validação de URL passou a rejeitar query/fragment, e o teste automatizado passou a exigir a construção com quoting e a ausência de aspas internas incompatíveis na linha PowerShell. O comando interno também teve sintaxe validada pelo parser do PowerShell antes da regeneração final dos artefatos.

### Direção registrada

Scripts batch/PowerShell gerados para implantação devem ser tratados como código de fronteira entre dois parsers distintos. Além de testar o conteúdo gerado, é necessário validar quoting no contexto do CMD, sintaxe no parser PowerShell e caminhos com espaços antes de publicar artefatos.

## 2026-12-14 — Recriação intencional do portal gerou alertas transitórios do monitor

### Problema

Durante a atualização operacional do portal para 0.2.0, a primeira rodada do novo `portal-monitor` iniciou enquanto `portal-api`, `portal-web` e `portal-backup` ainda estavam sendo recriados pelo `docker compose up -d --build`. O monitor detectou corretamente indisponibilidade momentânea de containers, health externo e TLS e enviou alertas de falha antes de o ambiente terminar de subir.

### Solução aplicada

Depois que todos os containers ficaram saudáveis, uma rodada manual do monitor foi executada dentro do container. Ela marcou os três estados como recuperados, enviou as notificações de recuperação correspondentes e finalizou com zero verificações falhando. Nenhuma alteração de código foi necessária.

### Direção registrada

Os alertas transitórios são preferíveis a silenciar uma indisponibilidade real, porque a recriação do portal realmente interrompe o serviço por alguns segundos. Em atualizações manuais, o operador deve executar uma rodada manual do monitor logo após a validação de saúde para encerrar o estado de alerta; uma janela de manutenção/supressão operacional só deve ser introduzida se esse ruído se tornar recorrente ou se houver automação de deploys frequentes.

## 2026-12-14 — Saída resolvida do Compose não deve ser persistida em `/tmp`

### Problema

Durante a atualização operacional do portal para 0.2.0, a validação `docker compose config` foi inicialmente redirecionada para um arquivo temporário em `/tmp`. Essa saída é a configuração totalmente interpolada do Compose e pode conter valores sensíveis carregados do `.env`; portanto, mesmo em um sistema de acesso restrito, ela não deve ser gravada em disco fora da área protegida de segredos.

### Solução aplicada

O arquivo temporário foi removido com privilégio administrativo logo após a identificação, junto com os demais artefatos de transferência/validação. A validação seguinte passou a usar `docker compose config --quiet`, que verifica a configuração sem produzir uma cópia persistente dos valores interpolados.

### Direção registrada

Nunca persistir a saída resolvida de `docker compose config` em arquivo operacional, log ou anexo. Para validar sintaxe/resolução, usar `docker compose config --quiet`; se uma inspeção for indispensável, visualizar interativamente com acesso restrito e descartar imediatamente, tratando a saída como material sensível equivalente ao `.env`.

## 2026-12-14 — Refresh do explorador podia vencer a navegação para fora da pasta excluída

### Problema

Na validação em navegador do acompanhamento de exclusões recursivas, o painel permanecia em `C:\arvore` depois do término do trabalho, embora a implementação já tentasse navegar para o pai. O problema ficou visível porque a API simulada continuava retornando sucesso com lista vazia para o caminho removido.

### Causa identificada

Ao detectar o término da exclusão, a interface incrementava o refresh genérico do painel e também iniciava a navegação para o diretório pai. O efeito de refresh ainda enxergava o caminho antigo e disputava com a navegação; se a resposta do caminho antigo chegasse depois, podia sobrescrever o estado do painel. Em paralelo, o mapa de estados dos trabalhos ficava dentro do efeito de polling e podia ser perdido se o efeito fosse recriado.

### Solução aplicada

O refresh genérico deixou de ser incrementado para o painel que está sendo movido explicitamente para o pai, eliminando a corrida nesse fluxo. Os estados dos trabalhos passaram a ser mantidos em `useRef`, preservando a detecção de transição ativa→terminal mesmo se o efeito for recriado. No backend, o reconciliador passou a distinguir uma goroutine de exclusão ainda ativa da ausência real de executor, evitando marcar como interrompido um trabalho cujo resultado final acabou de chegar mas ainda não foi persistido.

### Direção registrada

Atualizações otimistas/explícitas de navegação não devem competir com refreshes genéricos baseados em estado anterior. Trabalhos assíncronos acompanhados por polling precisam preservar o estado anterior fora do ciclo de vida do efeito quando a transição terminal dispara ações de navegação, e reconciliadores devem considerar a janela entre recebimento do resultado e persistência final.


## 2026-12-14 — Teste de cancelamento de exclusão enfileirada tinha corrida com o disparo assíncrono

### Problema

Durante a validação do incremento de transferências navegador↔agente, `TestQueuedFileDeleteJobCanBeCancelledBeforeStart` passou a falhar de forma intermitente/repetida mesmo sem alteração funcional na fila de exclusões recursivas.

### Causa identificada

O endpoint de cancelamento já dispara `processFileDeleteJobs` em uma goroutine. O teste chamava o mesmo processamento manualmente logo em seguida; dependendo do escalonamento, a chamada manual encontrava o mutex ocupado e retornava sem processar, enquanto a goroutine assíncrona ainda não tinha concluído a marcação terminal antes da consulta única do teste.

### Solução aplicada

O teste passou a aguardar por até dois segundos, repetindo o processamento/consulta em intervalos curtos até observar o estado `cancelled`. A correção elimina a dependência de qual das duas execuções obtém o mutex primeiro, sem alterar o comportamento do produto.

### Direção registrada

Testes de fluxos assíncronos disparados pelo próprio handler não devem assumir ordenação entre a goroutine de produção e uma chamada manual de reconciliação. Quando o processamento usa `TryLock`, a asserção deve aguardar convergência de estado em vez de exigir que uma única chamada manual seja a vencedora da corrida.

## 2026-12-14 — Modos POSIX artificiais do Windows não devem virar permissões Linux

### Problema

Durante a implementação da preservação de permissões em transferências de arquivos, a revisão identificou que o Go reporta arquivos Windows com modos POSIX aproximados como `0666` ou `0444`. Se esses bits fossem aplicados literalmente em um destino Linux, uma cópia Windows→Linux poderia criar arquivos graváveis por todos sem que a origem tivesse uma permissão POSIX equivalente real.

### Solução aplicada

O servidor passou a filtrar os bits conforme a plataforma de origem/destino. Linux→Linux preserva os bits POSIX, Linux→Windows os mantém porque o destino os aproxima do atributo de somente leitura, e Windows→Linux zera os bits para que o destino use as permissões padrão seguras do sistema. Windows→Windows preserva a aproximação da própria plataforma. A limitação foi documentada na especificação técnica junto com os demais metadados não representáveis.

### Direção registrada

Compatibilidade de metadados entre sistemas de arquivos não deve ser uma cópia literal de campos homônimos. Quando uma plataforma reporta valores sintéticos ou incompletos, a transferência deve preservar somente a semântica representável no destino e falhar de forma segura para permissões ampliadas implícitas.

## 2026-12-15 — Desativação systemd no `postrm` do servidor Linux gerava erro benigno

### Problema

Na primeira validação de remoção do DEB do servidor Linux na VPS ARM64, `dpkg -r`/`dpkg --purge` concluíram com código zero, mas exibiram `Failed to disable unit: Unit file dmc-server.service does not exist.` A causa foi a ordem dos scripts de mantenedor: a tentativa de `systemctl disable` estava no `postrm`, quando o arquivo da unidade já tinha sido removido do filesystem. O `|| true` impedia falha de instalação, mas a mensagem podia ser confundida com erro operacional real e tornava a remoção menos limpa.

### Solução aplicada

O `systemctl disable dmc-server.service` foi movido para o `prerm`, ainda no ponto em que a unidade existe, mantendo o `stop` no mesmo script. O `postrm` passou a fazer apenas `daemon-reload`. Os pacotes 0.2.7 foram reconstruídos e a validação final na VPS executou instalação, `dpkg -r` e `dpkg --purge` sem a mensagem, com remoção completa do registro dpkg e limpeza dos artefatos de teste.

### Direção registrada

Em pacotes DEB com unidades systemd mantidas manualmente, ações que dependem do arquivo da unidade devem ocorrer antes da remoção dos dados do pacote. Scripts de mantenedor precisam ser validados tanto no caminho de instalação/upgrade quanto em remoção/purge, inclusive observando mensagens benignas que possam gerar alarme operacional.

## 2026-12-15 — `dpkg-deb -f` com múltiplos campos inclui os nomes dos campos

### Problema

Na primeira validação real da atualização assistida Linux 0.2.8→0.2.9 no WSL, o helper root rejeitou corretamente a operação antes de executar a instalação, mas por uma validação excessivamente literal dos metadados do DEB: o código esperava linhas apenas com `dmc-server`, `0.2.9` e `amd64`, enquanto `dpkg-deb -f pacote Package Version Architecture` retornou `Package: dmc-server`, `Version: 0.2.9` e `Architecture: amd64`.

### Solução aplicada

O helper passou a aceitar explicitamente o formato com prefixo produzido pelo `dpkg-deb`, sem afrouxar os valores esperados: os prefixos são removidos somente do campo correspondente e os valores finais continuam precisando ser exatamente `dmc-server`, a versão assinada e a arquitetura assinada. Um teste unitário cobre os formatos com e sem prefixo. A falha real também serviu como validação do caminho de erro: o resultado foi gravado pelo helper, consumido pelo servidor e exibido como falha antes de qualquer execução do `dpkg`.

### Direção registrada

Formatos de ferramentas de sistema precisam ser validados no alvo real, mesmo quando parecem óbvios. Ao interpretar saída de `dpkg-deb` ou comandos equivalentes, o parser deve ser explícito quanto ao formato esperado, mas nunca relaxar a comparação dos valores de segurança depois da normalização.

## 2026-12-15 — Saída tabular do `loginctl` não é contrato estável entre sistemas

### Problema

Durante a implementação da coleta Linux de usuários/sessões, a saída de `loginctl list-sessions --no-legend` mostrou colunas diferentes entre ambientes: além de sessão/UID/usuário/seat/TTY, algumas versões incluem líder, classe, estado, ociosidade e data em posições distintas. Interpretar campos por posição produziria tipos/estados incorretos, por exemplo confundindo PID de líder com TTY.

### Solução aplicada

O formato tabular passou a ser usado somente para obter os identificadores de sessão, que permanecem no primeiro campo. Os dados são consultados em formato `chave=valor` por `loginctl show-session ... -p`, preferencialmente em lote e com fallback individual quando uma sessão desaparece durante a coleta. Se o logind não estiver disponível, o agente usa `who` apenas como fallback reduzido. Testes unitários cobrem propriedades e múltiplos grupos.

### Direção registrada

Saídas tabulares de comandos administrativos devem ser tratadas como apresentação para humanos, não como API estável. Quando a ferramenta oferecer propriedades nomeadas, JSON ou outra saída estruturada compatível com as plataformas-alvo, essa deve ser a fonte; parsing posicional só é aceitável para campos estruturalmente indispensáveis e estáveis, como o primeiro identificador da linha.

## 2026-12-15 — `WTSLogonTime` pode ser não suportado em Windows cliente

### Problema

Na validação local da coleta Windows de sessões, `WTSQuerySessionInformationW` retornou `The request is not supported` para `WTSLogonTime` inclusive na sessão interativa ativa. Isso ocorre mesmo quando a enumeração WTS, usuário, domínio e tipo de sessão funcionam; portanto, não é erro de compilação nem indica ausência de sessão.

### Solução aplicada

O agente mantém a consulta de horário de logon como informação complementar e trata falha ou valor zero como desconhecido, sem marcar toda a coleta como parcial nem inventar horário. Usuário, domínio, identificador, estado e tipo continuam sendo reportados pelas fontes WTS disponíveis; o último usuário histórico vem do registro `LogonUI` quando presente.

### Direção registrada

APIs de sessão do Windows variam por edição, papel e versão. Campos complementares precisam ter degradação explícita e individual; indisponibilidade de um campo não deve invalidar o retrato inteiro nem ser representada na interface como um horário real.

## 2026-12-16 — Rotinas operacionais na VPS precisam preservar privilégio, stdin e higiene de cache

### Problema

Na publicação operacional da 0.2.18, três armadilhas apareceram sem comprometer o serviço: a primeira validação de `manifest.json.new` falhou por executar como usuário sem leitura em arquivo `root:10001` modo `0640`; um teste `[ -d ]` sem privilégio dentro de `/opt/anducore-portal` retornou falso por falta de travessia e fez uma repetição de `cp -a` criar uma cópia aninhada redundante do catálogo; e a primeira inserção SQL da credencial temporária machine-to-machine não ocorreu porque o heredoc foi passado a `docker exec` sem a opção `-i`, fazendo o endpoint retornar HTTP 401 até a causa ser identificada. Em paralelo, o alerta de tendência de disco foi explicado principalmente por 9.366 GB de cache reconstruível do Docker acumulado por builds nativos repetidos.

### Solução aplicada

A validação do manifesto foi repetida com privilégio antes de qualquer rename atômico; o backup direto original foi confirmado e somente a cópia aninhada recém-criada foi removida. A validação machine-to-machine passou a usar `docker exec -i` para entregar o heredoc ao `psql`, confirmou inserção/remoção da conta temporária e concluiu consultas/downloads nas três plataformas. O cache de build foi removido com `docker builder prune -af`, reduzindo o uso observado de disco de 59% para 42% e recuperando a verificação de tendência sem relaxar limiares. As orientações foram incorporadas ao runbook operacional do portal.

### Direção registrada

Scripts operacionais que misturam usuário comum, diretórios root-only e Docker precisam executar validações/testes de existência com o mesmo privilégio esperado das operações; `docker exec` só recebe stdin de heredoc quando chamado com `-i`; e investigação de capacidade deve distinguir dados duráveis/backups de caches reconstruíveis antes de qualquer limpeza. Falhas operacionais desse tipo devem ser corrigidas antes da ação irreversível ou atômica correspondente, não contornadas depois dela.


## 2026-12-16 — Bloqueio Windows exige execução dentro da sessão interativa

### Problema

Na implementação do bloqueio remoto, chamar `LockWorkStation` diretamente do processo do agente não seria suficiente: o serviço executa na sessão 0, isolada da área de trabalho interativa do usuário. A validação local também mostrou que uma estratégia baseada apenas em `WTSGetActiveConsoleSessionId` era inadequada para a finalidade: a sessão de console ativa não representa todas as sessões interativas conectadas, e a resolução inicial dessa API falhou no teste da máquina de desenvolvimento antes de a abordagem ser corrigida.

### Solução aplicada

O agente Windows passou a tratar a enumeração WTS como fonte autoritativa, filtrando sessões ativas/conectadas que tenham usuário associado. Para cada alvo, o serviço obtém o token da sessão, duplica para token primário e inicia uma cópia oculta do próprio executável com o argumento interno `lock-workstation-helper` por `CreateProcessAsUser`, no desktop `winsta0\default`; somente esse helper chama `LockWorkStation`. O processo é aguardado por até três segundos e falhas por sessão são reportadas individualmente, com limite defensivo de dezesseis alvos. O desbloqueio Windows continua rejeitado porque não há mecanismo legítimo equivalente sem credenciais.

### Direção registrada

Ações que afetam a área de trabalho interativa no Windows precisam ser projetadas por sessão, não como se o serviço SYSTEM compartilhasse o desktop do usuário. APIs de sessão devem ser enumeradas e validadas no alvo real; atalhos baseados somente no console ativo podem omitir sessões remotas/conectadas e não devem substituir a enumeração explícita.


## 2026-12-16 — Staging de código fonte não deve herdar permissão restrita do `mktemp`

### Problema

Na publicação operacional da 0.2.19, a árvore fonte foi extraída primeiro em um diretório criado por `mktemp -d` e depois movida para `/opt/anducore-dmc`. Como `mktemp` cria o diretório inicial com modo `0700`, a raiz da árvore operacional ficou mais restrita que o padrão anterior `0775`. A divergência foi identificada na conferência pós-implantação; ela não afetou os containers já em execução nem o build executado com privilégio, mas poderia atrapalhar operações cooperativas futuras e fugir do layout esperado.

### Solução aplicada

A permissão da raiz foi corrigida explicitamente para `0775` imediatamente após a verificação, sem alterar dono nem conteúdo. O registro operacional da implantação passou a incluir essa conferência.

### Direção registrada

Quando uma árvore operacional for montada em staging e movida para seu caminho definitivo, a permissão do diretório raiz precisa ser definida explicitamente após a movimentação ou o staging precisa ser criado já com o modo desejado. Não se deve presumir que metadados do diretório temporário correspondem ao layout operacional final.


## 2026-12-17 — `docker exec` precisa de `-i` quando o comando recebe SQL por stdin

### Problema

Na validação machine-to-machine da publicação operacional 0.2.20, a primeira tentativa de criar a conta/instalação/credencial temporárias foi enviada como SQL por pipe para `psql` dentro do container PostgreSQL. Como a invocação usou `docker exec` sem `-i`, o stdin não foi encaminhado ao processo do container; nenhuma linha foi criada e a consulta seguinte respondeu HTTP 401. A falha era da automação de provisionamento, não do serviço, mas poderia ter sido interpretada incorretamente como regressão de autenticação ou do catálogo.

### Solução aplicada

O provisionamento foi reexecutado com `docker exec -i`, permitindo que o SQL chegasse ao `psql`. Antes de validar o portal, a criação das linhas temporárias foi confirmada; ao final, a credencial foi removida e a resposta HTTP 401 pós-remoção confirmou que não restou acesso persistente.

### Direção registrada

Toda automação que alimenta um processo em container por pipe deve preservar explicitamente o modo interativo de stdin (`docker exec -i`) e confirmar contagens ou identificadores criados antes de tirar conclusões sobre o comportamento da aplicação. Uma falha de transporte da automação não deve ser confundida com falha funcional do sistema validado.

## 2025-12-20 — Implantação do helper H.264 no OMEN: três falhas de campo encadeadas

### Contexto

Validação de campo da fatia WebRTC/H.264 (0.5.0 em desenvolvimento): instalação
do MSI de desenvolvimento no OMEN através do comando remoto do produto.

### Falha 1 — parar o serviço dentro do próprio comando mata a árvore

O primeiro comando de implantação começava com `Stop-Service DMCAgent` executado
**dentro de um processo filho do próprio agente**. Ao parar, o serviço levou a
árvore de processos do comando junto — nada depois do `Stop-Service` executou de
forma confiável. Lição: toda operação que afeta o próprio agente (parar serviço,
trocar binário, reinstalar) precisa ser desacoplada em tarefa agendada ou processo
desanexado — é o padrão que o mecanismo de atualização remota já usa, e qualquer
implantação manual deve segui-lo.

### Falha 2 — propriedades de linha de comando do MSI não chegaram ao registro

`msiexec /i pacote.msi SERVERURL=... ENROLLMENTCODE=... ALLOWINSECUREHTTP=1`
instalou, mas os valores chegaram vazios/padrão ao registro (ServerUrl vazio,
AllowInsecureHTTP 0, EnrollmentCode ausente) e o agente encerrava sem configuração
com a falha genérica NET HELPMSG 3534 do SCM. Contorno aplicado: gravar os valores
diretamente no registro. **Resolvido na investigação da Falha 3**: as propriedades
foram escritas corretamente pelo MSI, mas a instalação reverteu em rollback (erro
1920/1603 — ver Falha 3) e o rollback desfez os valores de registro; o estado
observado era o pós-rollback, não uma falha de passagem de propriedades. O teste
local controlado confirmou propriedades de linha de comando chegando ao registro
em instalações bem-sucedidas.

### Falha 3 (bug de produto, crítico) — upgrades e instalações frescas revertiam com erro 1920/1603

O log de instalação mostrou `Skipping RemoveExistingProducts action: current
configuration is maintenance mode or an uninstall` e o MSI 0.5.0 instalado sobre o
0.4.1 **não substituiu nenhum arquivo**. A leitura inicial (modo de manutenção por
ProductCode estável) estava **errada**: aquela linha é a desinstalação aninhada do
produto antigo, fluxo normal de major upgrade.

**Causa raiz real, confirmada por reprodução local controlada** (instalação 0.5.0 →
upgrade 0.5.1 em ambiente instrumentado, com logs MSI verbosos e log do agente): em
todos os cenários de falha o agente **não tinha nenhuma configuração** — enrollment
nunca completado (código de ativação reutilizado/já consumido no teste) ou config
movida — e encerrava imediatamente ao iniciar como serviço. O `ServiceControl` do
MSI aguarda o start do serviço (`Wait="true"`); a morte imediata do processo é
interpretada como falha fatal de start (**erro 1920**), o que reverte a transação
inteira de instalação (**1603**). Isso explica unificadamente:

1. instalação fresca sem propriedades de enrollment sempre falhava com rollback;
2. upgrade silencioso falhava quando o agente ainda não tinha configuração gravada
   (o upgrade também regrava o registro com valores vazios, pois as propriedades
   não são repassadas — agravante);
3. o caso do OMEN: config movida antes da instalação + rollback subsequente, que
   também desfez as propriedades de registro escritas pelo MSI — explicando por que
   `ServerUrl` apareceu vazio mesmo com as propriedades corretas na linha de
   comando (a "falha das propriedades MSI" era na verdade o rollback desfazendo-as).

**Correções aplicadas** (commit `1916cc4`):

- O agente Windows sem `server_url`/configuração **permanece ativo aguardando
  configuração** (recarga periódica de arquivo + registro) em vez de encerrar —
  comportamento correto de um agente de gerenciamento, adotável a qualquer momento,
  que elimina toda a classe de falhas 1920/1603;
- Recurso de versão Win32 embutido nos binários (goversioninfo, integrado ao
  `build-windows-installers.ps1`): arquivos versionados seguem a regra de
  substituição do MSI por comparação de versão, em vez das regras ambíguas de
  arquivos sem versão — e o Windows passa a exibir versão correta nas propriedades.

**Validação empírica pós-correção** (local, SURFACE11): instalação fresca sem
propriedades exit 0 com serviço Running; upgrade 0.5.0→0.5.1 exit 0 com binário
corretamente substituído, helper presente e serviço Running; desinstalação limpa.
O teste de upgrade real passa a integrar o checklist de validação de release.

Lição metodológica: códigos de enrollment são de uso único — reutilizar o mesmo
código entre máquinas envenena testes de enrollment de forma silenciosa (o agente
fica em retry infinito sem jamais gravar configuração). Todo teste de instalação
deve usar código fresco ou nenhum código.

### O que funcionou

- Substituição manual de binários por tarefa agendada como SYSTEM (padrão
  desacoplado), com espera da morte do processo e retry de cópia — o executável em
  execução fica bloqueado alguns segundos após o Stop-Service.
- Validação final no OMEN: H.264/WebRTC a 1920×1080, 5fps plenos, ~30 KiB/s com
  vídeo em movimento na tela — contra ~317 KiB/frame do MJPEG medido no mesmo
  hardware na 0.4.x.

## 2026-12-20 — Cursor suprimido, dirty-rects e o primeiro quadro preto do MFT

Contexto: trilha de fluidez do streaming de desktop (validação do cursor em
canal separado e implementação de dirty-rects no helper DXGI).

Achados registrados:

1. **CURSOR_SUPPRESSED em Surface**: sem input real de mouse recente (último
   input de toque/caneta), o Windows genuinamente suprime o cursor —
   `GetCursorInfo` retorna handle zero e flags de suprimido. `SetCursorPos`
   sintético não conta como input; `mouse_event` sim. O canal de cursor do
   DMC reporta esse estado fielmente, o que inicialmente pareceu falha de
   transmissão em testes com movimento sintético.
2. **Classificação de cursor por handles não funciona**: em sistemas com DPI
   scaling os cursores são escalados e os handles divergem das referências de
   sistema (`LoadCursor`/`LoadImage` com ou sem LR_SHARED). A solução adotada
   é rasterizar o cursor real via `DrawIconEx` e identificá-lo pelo hash dos
   pixels — cobre cursores customizados de aplicações e é independente de DPI.
3. **Movimento de cursor não gera atualização no DXGI Desktop Duplication**:
   o cursor é composto separadamente e não integra a imagem duplicada, então
   telas com apenas o mouse em movimento produzem poucos ou nenhum quadro.
   Testes de estímulo visual precisam mover janelas ou animar conteúdo real.
4. **Dirty-rects validados**: cópia de readback e conversão NV12 limitadas às
   linhas sujas reduziram a CPU do helper de 39% para 13% de um núcleo em
   desktop quase estático e de ~72% para 24% sob movimento contínuo medido em
   sessão real. A conversão parcial é exata pelo mapeamento nearest-neighbor
   linha a linha.
5. **Primeiro access unit do stream sai preto**: comportamento pré-existente
   (independe de dirty-rects), impacto de um frame na abertura do stream.
   Investigação aprofundada em 2026-12-20: teste de aquecimento do encoder
   (alimentar e descartar até 3 quadros reais antes de emitir) NÃO resolveu —
   saídas iniciais continuam pretas e os quadros corretos emergem no mesmo
   tempo de sempre, o que indica que as primeiras texturas entregues pela
   própria duplicação DXGI é que chegam pretas nos primeiros instantes de
   inicialização (o conteúdo se autocorrige porque os frames iniciais vêm
   full-dirty). Evidência estrutural no bitstream: keyframes de ~5KB (preto
   comprime bem) seguidos de um P-frame de 50-150KB que retransmite a imagem
   inteira. Todo keyframe carrega SPS/PPS repetidos neste encoder — fato
   relevante para qualquer futura manipulação de bitstream. Correção real
   exigiria descartar os primeiros frames da captura com validação cuidadosa;
   deferida por ser cosmética (um frame de ~66ms na abertura).
## 2026-12-22 — Proteção de desinstalação: armadilhas de MSI/WiX, autodesinstalação e prompt de senha

Contexto: implementação da proteção contra desinstalação do agente por senha (0.7.0), incluindo custom action de guarda no MSI, prerm do DEB e desinstalação remota autoiniciada. Armadilhas e decisões registradas:

1. **WiX v6 renomeou/restringiu autoria de custom actions**: `FileKey` virou `FileRef` (atributo antigo não compila mais, erro WIX0004) e `MsiHiddenProperties` não pode mais ser declarada como propriedade autoral direta (erro WIX0070) — no WiX moderno usa-se `Hidden="yes"` no próprio elemento `Property`. O MSI só compilou após as duas correções; registrar porque documentação e exemplos antigos da internet ainda usam a forma v3.

2. **Dados para custom action diferida só passam pelo padrão CustomActionData**: a ação diferida não enxerga propriedades de sessão — a ação imediata precisa gravar numa propriedade de **mesmo nome** da ação diferida, que a lê como `[CustomActionData]`. Senha com espaços precisa de aspas no valor (`--password="[UNINSTALLPASSWORD]"`), caso contrário o parsing da linha de comando fatia a senha. Senhas contendo aspas literais não podem ser passadas por linha de comando — limitação aceita; o prompt interativo continua funcional nesses casos.

3. **Autodesinstalação exige processo sobrevivente**: no Linux, um simples fork/setsid morre junto porque o systemd encerra todo o cgroup do serviço quando o prerm para o agente — a remoção nunca completaria. Solução: `systemd-run --no-block --collect` com unidade transitória própria (fora do cgroup do serviço) executando `sleep 3; dpkg -r`, com fallback para setsid. No Windows os processos filhos não morrem com o serviço, bastando cmd detalhado (`DETACHED_PROCESS`) com `timeout /t 3` antes do `msiexec /x`. O atraso curto em ambas as plataformas garante que a confirmação `started` chegue ao servidor antes do canal morrer.

4. **Ordem da guarda no prerm**: a validação de senha precisa executar **antes** de parar o serviço — se a parada viesse primeiro, uma guarda reprovada deixaria o agente parado mas instalado, estado inconsistente. No MSI o mesmo: guarda posicionada `Before="StopServices"` condicionada a `REMOVE="ALL" AND NOT UPGRADINGPRODUCTCODE` — upgrades jamais pedem senha (o `prerm` recebe `upgrade`, não `remove`, e a condição MSI exclui major upgrade).

5. **Prompt de senha no Windows usa a API nativa de credenciais** (`CredUIPromptForCredentialsW`) lançada na sessão interativa: construir diálogo próprio como SYSTEM não alcança a sessão do usuário, e a caixa de credenciais do sistema é o mecanismo legítimo, familiar e acessível. A custom action executa sem impersonação (LocalSystem) justamente para ter o privilégio de lançar processo na sessão interativa.

6. **Instalação nunca protegida deve desinstalar livre**: a guarda permite a remoção quando não há estado persistido — caso contrário, agentes enrolados em servidor sem o recurso (ou que nunca sincronizaram) ficariam presos sem nenhuma senha possível. A mesma lógica vale para a remoção do estado pelo fluxo de desinstalação remota antes de disparar o desinstalador.

## 2026-12-22 — Senha do Ansible Vault perdida na troca de estação: reconstrução a partir da produção

Contexto: o projeto foi trazido para uma estação nova (OMEN, dedicada ao projeto). O `vault.yml` cifrado existia (sincronizado via OneDrive), mas a senha não estava custodiada em nenhum lugar acessível — o arquivo virou lixo criptográfico. Como `vault.yml` é gitignored, não havia cópia no GitHub.

Decisão e solução aplicada:

1. **Recuperação pela fonte viva em vez de tentar recuperar a senha**: todos os valores do vault existem fora dele — os segredos vivos em `/opt/anducore-portal/secrets/` + `PORTAL_POSTGRES_PASSWORD` no `.env` da VPS, e a custódia local em `~/.anducore/`. Os valores foram baixados por SSH para staging fora do OneDrive, montados num `vault.yml` plaintext (6 variáveis; `vault_rclone_config` omitida por inativa) e recifrados com senha nova. Ansible validado com `ping` real ao host (`vps-contabo | SUCCESS`).
2. **Nova custódia da senha do vault**: gerada aleatoriamente e gravada em `~/.anducore/ansible-vault-password.txt` (Windows, custódia) + `~/.anducore/ansible-vault-password.txt` no WSL (cópia de trabalho) — uso operacional via `--vault-password-file`, sem `--ask-vault-pass`.
3. **Cópias redundantes de plaintext eliminadas**: staging removido após a cifragem — o vault cifrado volta a ser a fonte central restaurável, conforme o runbook de DR.
4. **Cadeia Rust H.264 bloqueada por política WDAC**: `cargo build` falhava com os error 4551 ("política de Controle de Aplicativo") ao executar build scripts compilados — a estação tinha `CodeIntegrityPolicyEnforcementStatus=2` (política de integridade de código imposta, não era Smart App Control, que estava Off). Resolvida pelo operador desativando a política; builds subsequentes compilaram o helper normalmente. Warning benigno observado no link: o shim gccwrap mutila `\xNN` do caminho `mingw64/lib/gcc/x86_64-w64-mingw32/<versao>` (decodifica escapes) e o diretório libgcc não é encontrado — comportamento idêntico deve ter ocorrido na estação anterior, pois o binário resultante importa apenas DLLs de sistema (verificado por objdump).
5. **Particularidades do ambiente novo**: shells do agente expandem `$(...)` e `$env:` antes de execuções remotas — scripts intermediários precisam ser arquivos `.ps1`/`.sh`, não comandos inline; `/mnt/c` reporta executável em todo arquivo, então `--vault-password-file` apontando para lá falha com "Exec format error" (o Ansible trata arquivo executável como script de senha) — manter a cópia de trabalho da senha dentro do home do WSL; PostgreSQL nativo Windows (instalador EDB) falhou sem diagnóstico — substituído pelo PostgreSQL 18.7 do Ubuntu WSL para desenvolvimento local (`portal:portal@127.0.0.1:5432/portal` criado e validado).

## 2026-12-25 — Validação dual-monitor real do compositor DXGI multi-output

Contexto: segundo monitor físico conectado à estação de desenvolvimento (2560×1440 primário + 1920×1080 secundário deslocado verticalmente, área virtual 4480×1440) para exercitar o compositor multi-output da 0.8.5 com topologia real. Achados:

1. **`D3D11CreateDevice` com `pAdapter` explícito exige `D3D_DRIVER_TYPE_UNKNOWN`**: criar o dispositivo do worker sobre o adaptador da saída passando `D3D_DRIVER_TYPE_HARDWARE` retorna `E_INVALIDARG` (0x80070057) — a combinação driver-type explícito + adapter explícito é proibida pela API. Corrigido para UNKNOWN e o compositor passou a compor as duas saídas.

2. **Primeiro quadro de cada duplicação chega vazio**: o primeiro `AcquireNextFrame` de cada saída retorna textura toda zerada (o DWM ainda não compôs aquela saída para a duplicação) — a partir do segundo quadro há conteúdo real. Mesmo comportamento já registrado no mono-output em 2026-12-20: é característica da duplicação, não bug do compositor; a imagem se autocorrige em um intervalo de quadros.

3. **Canvas precisa se defender de frame não devolvido**: o compositor troca `self.pixels` pelo buffer devolvido em `reclaim`; um quadro que saísse sem reclaim deixava `pixels` vazio e a fusão descartava silenciosamente pelos limites de cópia — canvas preto para sempre. O fluxo principal sempre devolve, mas o `capture` agora realoca o buffer quando o tamanho não bate — a defesa cobre também caminhos futuros de descarte.

4. **O encoder MFT retém ~25-30 quadros antes de emitir a primeira saída**: em monitor quase estático (a duplicação entrega ~1 quadro/s), `ProcessOutput` devolve `MF_E_TRANSFORM_NEED_MORE_INPUT` por dezenas de segundos — o stream parece morto, mas é só o lookahead interno do encoder. Em taxa normal (15fps) o atraso inicial é de ~2s. Comportamento aceito: não há como distinguir "encoder enchendo buffer" de falha real sem mudar a API, e o contrato síncrono do MFT acaba sempre emitindo.

5. **Teste manual da seleção por nome exige escaping duplo do `\.\DISPLAYn`**: o helper espera o nome Windows `\.\DISPLAYn`; no JSON sobre stdin isso é `"monitor":"\\.\DISPLAYn"`, e um JSON com `\.` sozinho tem escape `\D` inválido — a mensagem inteira é descartada no ressincronismo byte-a-byte e a sessão cai silenciosamente em `primary`. Sintoma traiçoeiro: produz imagem correta do monitor errado (o primário reescalado), sem erro algum.

## 2026-12-25 — Validação Linux em VM real: laboratório, bloqueio de sessão e divergência DRM×RandR

Contexto: ensaio de campo da 0.8.5 em VM Ubuntu 24.04 dedicada (VMware Workstation, GNOME/Xorg sobre vmwgfx), agente DEB instalado e aprovado contra servidor de desenvolvimento na máquina hospedeira. Achados e procedimentos que valem registro:

1. **Servidor de desenvolvimento exige licença para aprovar dispositivos**: a instalação self-hosted só aprova enrolamentos com `license_state` válido — em laboratório, a ativação online contra o portal não se aplica. Ferramenta `tools/lablicense` criada: gera par Ed25519 local, assina token no formato do portal e grava `license_state` coerente no banco do servidor DEV, bastando configurar `license_public_key`/`DMC_LICENSE_PUBLIC_KEY` com a chave impressa. Detalhes do Claims: `sub` deve igualar `installation_id` e `nbf` não pode preceder `iat` (validação estrutural rejeita).

2. **Sessão gráfica bloqueada recusa o stream por desenho**: após `systemctl restart gdm`, o autologin volta com a tela bloqueada e o stream falha com "a sessão gráfica está bloqueada; o streaming só pode iniciar após o desbloqueio local" — comportamento correto de privacidade. Comandos de campo: `loginctl unlock-sessions` (sudo) destrava; para laboratório contínuo, `gsettings set org.gnome.desktop.session idle-delay 0` e `org.gnome.desktop.screensaver lock-enabled false` no barramento do usuário.

3. **Divergência DRM×RandR no vmwgfx — bug real corrigido**: o inventário Linux reporta `DeviceName` pelo nome do conector DRM (`Virtual-1`), mas o RandR do vmwgfx nomeia a saída `Virtual1` (sem hífen). Seleção enviada pelo console (`deviceName`) falharia sempre nesse driver. Resolução ganhou segundo passe com comparação normalizada (sem pontuação, caixa-insensível) — encontrado somente porque o ensaio usou o caminho do inventário, não o nome digitado à mão.

4. **Conectores desconectados não acendem por xrandr no vmwgfx**: `xrandr --output Virtual2 --mode ...` falha — a topologia é decidida pelo host (multi-monitor do Workstation), como em hardware real. Para ensaio multi-monitor na VM, esticar a janela do VMware pelos monitores do host (botão "Cycle Multiple Monitors") — o guest então anexa `Virtual2`. Xephyr funde as telas numa saída única; um segundo `Xorg` instanciado vincula ao mesmo vmwgfx e não ajuda.

5. **Verificação de input sem janela de foco confiável**: `xinput test-xi2 --root` captura todos os eventos injetados no nível X (RawKeyPress/KeyPress/ButtonPress com keycode e posição absoluta) — método mais confiável que depender do foco do WM para provar a injeção. Mapeamento confirmado: scan set1 0x23/0x12/0x26/0x26/0x18/0x1C → keycodes X 43/26/46/46/32/36 (h,e,l,l,o,Enter) e rolagem como ButtonPress 4.

6. **SSH sem tty do Windows**: OpenSSH no Git Bash não aloca PTY; autenticação por senha funciona com `SSH_ASKPASS=<script>` + `SSH_ASKPASS_REQUIRE=force`, sem instalar sshpass.

## 2026-12-25 — Hot-plug real no Windows: o que derruba o compositor e como arbitramos

Contexto: ensaio de hot-plug na estação dual-monitor (painel integrado + AOC externo), alternando topologias via `SetDisplayConfig` (internal/clone/external/extend — DisplaySwitch.exe é no-op não-interativo neste build do Windows 11) e `pnputil /disable-device` no device de monitor. O compositor multi-output foi posto sob stream real com `DMC_DXGI_DEBUG=1`. Dois defeitos de arbitragem encontrados e corrigidos:

1. **Morte de worker não é falha fatal — é evidência de mudança de topologia**: saída desanexada derruba `AcquireNextFrame` com `DXGI_ERROR_INVALID_CALL` (0x887A0001), NÃO `ACCESS_LOST` como o código previa. O erro ia direto ao estado compartilhado e condenava o backend a GDI permanente na primeira troca de modo. Correção: workers mortos vão para uma lista de óbitos e acordam o compositor; `capture()` força reenumeração imediata — assinatura nova reconstrói, assinatura igual encaminha para a arbitragem seguinte.

2. **Detach/attach não é atômico**: com o worker morto e a enumeração imediata mostrando a assinatura antiga, o caso "óbito + topologia estável" não distingue transição em andamento de falha genuína. Correção: janela de assentamento (10×300ms) reenumera até a assinatura mudar.

3. **Transição pode estabilizar SEM mudar a enumeração**: no modo clone o Windows reanexa a mesma saída com coordenadas idênticas — a assinatura fica igual antes e depois, mas a duplicação do sobrevivente foi invalidada e precisa ser recriada. Correção: óbito + topologia estável após o assentamento reconstrói os workers com a mesma assinatura; cota de 3 reconstruções consecutivas sem frame entregue condena (falha genuína preserva o fallback GDI).

4. **`pnputil /disable-device` no monitor NÃO desanexa a saída**: o device node da classe Monitor não controla o pipeline de vídeo do GPU — a saída permanece anexada na enumeração e na área virtual. Porém a duplicação DXGI morre com INVALID_CALL — exercitou o caminho de óbito-órfão. O unplug físico real só é emulável trocando a topologia via `SetDisplayConfig`/CCDL ou desligando o conector no host (VM).

5. **Resultado do ensaio final**: 6 transições consecutivas (internal → clone → external → extend → disable/enable monitor → extend) com zero fallback GDI — 3 reconstruções por mudança de assinatura, 3 por óbito com topologia estável; metas de stream transitaram 4480×1440 → 2560×1440 → 1920×1080 → 4480×1440 e os dois workers seguiram produzindo até o encerramento limpo.

## 2026-12-28 — Troca de monitor em sessão viva e achados de campo do modo "todos os monitores"

Contexto: teste de campo em estação Windows dual-monitor expôs três lacunas — dropdown sem monitores individuais, seleção travada durante a sessão e imagem de baixa resolução com faixas pretas no modo "todos os monitores". Soluções e causa-raiz:

1. **Dropdown vazio tinha causa fora do agente**: os campos `device_name`/`position`/`dpi` do inventário de displays foram criados na 0.7.8 — inventário cacheado de agente anterior à atualização (ou não recebido) faz o console filtrar todos os displays e mostrar só "primário"/"todos". Correção estrutural: o agente passa a publicar a topologia viva (`DesktopMonitorInfo` no `DesktopStreamState` started) — o console faz merge por `deviceName` e o inventário velho deixa de ser ponto único de falha.

2. **`max_width` default 1920 degradava o canvas multi-monitor**: o console nunca enviava `max_width`/`max_height` e o default do servidor comprimia o espaço virtual 4480×1440 para ~1920×618 (~1100px/monitor). O console agora envia as dimensões nativas da topologia (teto 4096/eixo) e escala o bitrate pela área.

3. **Faixas pretas pós-rebuild vinham de entrega prematura do canvas**: após reconstrução de workers, o compositor entregava o quadro antes de cada slot acumular sua primeira região — zerado = preto. `capture()` passa a aguardar todos os slots produzirem antes de entregar.

4. **Reconstrução de backend precisa soltar o anterior ANTES de criar o novo**: Rust avalia `backend = build_backend(...)` criando o novo com o antigo ainda vivo — duas `DuplicateOutput` na mesma saída coexistiam por um instante e a segunda falhava `E_INVALIDARG` (0x80070057), condenando a sessão a GDI na primeira troca de monitor ao vivo. `rebuild_backend` substitui por GDI (solta as duplicações) e só então constrói o novo backend — aplicado também nos caminhos de troca de desktop e recuperação de erro, onde o defeito era latente.

5. **Hot-plug testado de verdade muda o desenho de erro**: `DisplaySwitch.exe` é no-op não-interativo — a alavanca correta é `SetDisplayConfig` (internal/clone/external/extend) via P/Invoke. E `pnputil /disable-device` no nó do monitor não desanexa a saída do pipeline de vídeo, apenas mata a duplicação DXGI — útil para exercitar óbito-órfão de worker, insuficiente para simular unplug físico de display.

## 2026-12-31 — Publicação dupla 0.9.0: dois bloqueios de metadados contratuais

Contexto: primeira publicação da 0.9.0 nos dois canais (portal legado + GitHub Pages) expôs dois defeitos de compatibilidade do campo `contract_version`/`contract_url`, ambos diagnosticados pelo erro reportado pelas instalações.

1. **Portal legado rejeita versões contratuais que não conhece**: o `portal-api` valida cada artefato do `manifest.json` contra o `contracts/legal` embutido no build (`DisallowUnknownFields` + `legal.VersionEntryFor`). O build em produção (pré-0.9.0) não conhecia `agpl-1`, então a publicação do manifesto com `contract_version: "agpl-1"` derrubou TODO o catálogo (`artifact_catalog_unavailable` 503) — não só os artefatos novos. Correção: remover `contract_version` do manifesto publicado no portal legado (o campo é opcional; o instalador carrega o EULA embutido). Lição: publicação em portal antigo exige `contract_version` registrado no build que lá roda, ou omissão do campo.

2. **`contract_version` sem `contract_url` reprova na validação do servidor**: o primeiro manifesto do GitHub Pages foi gerado sem `-ContractUrl`, e `validateContractMetadata` exige URL https no host do manifesto (ou do portal) com fragmento `/contrato/v/` quando a versão está presente — servidor 0.9.0 rejeitava o update como "metadados de atualização inválidos". Correção: republicar com `-ContractUrl 'https://anducore.github.io/anducore-dmc/legal/eula-agpl-1.html#/contrato/v/agpl-1'` e publicar a página estática do EULA no `gh-pages` (`legal/eula-agpl-1.html` + `.en.html`, geradas do JSON contratual). Lição: todo publish no Pages deve informar `-ContractUrl` apontando para página contratual hospedada no próprio `gh-pages`.

3. **Recidiva na 0.9.1 (2026-12-31)**: a publicação da 0.9.1 repetiu a omissão de `-ContractUrl` e servidores 0.9.0 voltaram a rejeitar com "URL contratual inválida nos metadados de atualização" (o campo `contract_version` presente com `contract_url` ausente falha no `url.Parse`+host). Correção: republicação com `-ContractUrl` apontando para `legal/eula-agpl-1.html#/contrato/v/agpl-1` no `gh-pages`. Para impedir terceira recorrência, `publish-update-manifest.ps1` passou a **falhar** quando `contract_version` resolvida existir sem `-ContractUrl` informado.

## 2026-12-31 — Renomeação do perfil GitHub quebrou a verificação de atualização em instalações 0.9.x

Contexto: após o perfil `Superard` ser renomeado para `Anducore`, `superard.github.io` passou a responder HTTP 404 (GitHub Pages não mantém redirecionamento após rename). Instalações com o MSI 0.9.0/0.9.1 — cujo default compilado de `update_manifest_url` era `https://superard.github.io/anducore-dmc/updates/server-updates.json` — passaram a exibir "portal respondeu HTTP 404" na tela de atualização do servidor. O `update_public_key` chega via ldflags (`main.updatePublicKey`), então o guard de chave não bloqueava a consulta; o erro era inteiramente do host morto. Configurações persistidas agravam o problema: o `dmc-server.json` instalado não é regravado em upgrades (MSI preserva arquivos modificados; o `postinst` DEB só copia o exemplo na primeira instalação), e no Windows a chave `update_manifest_url` nem consta no JSON gerado — o valor efetivo é sempre o default embutido no binário.

Solução: duas mitigações complementares. (1) **Configuração explícita no servidor afetado**: adicionar `"update_manifest_url": "https://anducore.github.io/anducore-dmc/updates/server-updates.json"` ao `dmc-server.json` e reiniciar o serviço — funciona em qualquer build. (2) **Migração em código**: `config.Load` passou a normalizar qualquer `update_manifest_url` com prefixo `https://superard.github.io/` para o host canônico `https://anducore.github.io/` (arquivo, env e default recebem o mesmo tratamento), cobrindo Windows, DEB e configs manuais sem depender de reinstalação. Além disso, as mensagens de erro de `getAbsoluteJSON`/`postPortalJSON` deixaram de dizer genericamente "portal respondeu HTTP %d" e passaram a incluir a URL/host contatado, e falhas de conexão reportam "falha ao contatar <host>" — o próximo incidente de host morto se autodiagnostica na tela. Lição: defaults compilados que apontam para hosts sob controle de terceiros (Pages, releases) precisam de override de configuração testado e de mensagens de erro que incluam o destino efetivo.
