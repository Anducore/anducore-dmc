# Roadmap executivo — Anducore DMC

**Versão 0.5 — sincronizado com a linha de base 0.8.5 de 2026-12-28**

> **Nota (ADR 0008, 2026-12-30):** o produto transitou para open source AGPL-3.0. A "trilha paralela do portal comercial" (§11) e as menções a licenciamento pago, franquia, capacidade comercial e beta fechado são históricas — o portal foi descomissionado e não há mais trilha comercial. Releases passam a ser publicadas como GitHub Releases com manifesto estático de atualizações.

Este documento transforma a fila conceitual de recursos em uma proposta de releases priorizadas. Ele é o ponto de consulta rápido para decidir **o que vem primeiro**, **qual problema cada release resolve** e **quais dependências precisam ser respeitadas**.

## 1. Regras de leitura

- Linha de base atual: **0.8.5**, empacotada e publicada em produção em 2026-12-28 (registro operacional 6.11.63 do runbook do portal).
- A numeração funcional das versões anteriores deste roadmap foi superada pela execução real: as séries **0.6.x/0.7.x** foram consumidas pelo controle remoto, correções de desktop remoto, proteção contra desinstalação e melhorias do console — não por colaboração/estabilização, como previa o planejamento original. Esta versão do roadmap corrige esse desalinhamento.
- As versões-alvo abaixo são **previsões de agrupamento executivo**, não compromissos de data nem garantia de escopo fechado. A ordem, as dependências e os critérios de saída são mais importantes que o número final.
- Correções, endurecimento e pequenos recursos podem continuar saindo em patches **0.7.x** enquanto a próxima release maior é desenvolvida.
- Este roadmap não é o registro histórico detalhado. O que já foi entregue está consolidado em `CHANGELOG.md` e `docs/project/marcos-alcancados.md`; aqui permanece apenas o contexto necessário para priorizar o futuro.
- Nada aqui substitui as especificações de produto, técnica e portal. Em caso de divergência de prioridade ou ordem de release, este roadmap prevalece; em caso de divergência de comportamento funcional, segurança ou privacidade, as especificações detalhadas prevalecem.

## 2. Prioridades executivas

Os códigos abaixo são prioridades de release (`R`), independentes dos códigos `P1`–`P5` da matriz técnica de capacidades, que indicam fases de implementação por plataforma.

| Prioridade | Significado |
|---|---|
| **R0 — Crítico para beta/operação** | Corrige risco operacional, lacuna de segurança/privacidade, impedimento comercial ou inconsistência relevante de um recurso já entregue. Itens R0 entram na primeira fila executiva do ciclo em que aparecem. |
| **R1 — Alto valor operacional** | Aumenta diretamente a utilidade diária do DMC para técnicos, administradores ou operação comercial. |
| **R2 — Depende de plataforma ou maior complexidade** | Exige validação cuidadosa de sistema operacional, sessão gráfica, rede, licenciamento ou segurança; deve entrar depois que a base correspondente estiver estável. |
| **R3 — Expansão futura** | Valioso, mas não deve competir com as frentes anteriores nem ser prometido como recurso inicial. |

“Gate técnico” e “gate obrigatório” não são classes de prioridade: indicam conjuntos de critérios que precisam ser atendidos antes de avançar para release candidate ou produção formal.

## 3. Fotografia da linha de base 0.7.8

### 3.1 Capacidades já consolidadas

- Servidor DMC self-hosted em pacotes Windows/Linux, agentes Windows/Linux instaláveis, enrollment/aprovação, atualização remota assinada, autoatualização assistida do servidor, implantação assistida e backup criptografado.
- Console administrativo web com MFA, usuários locais, grupos de dispositivos, RBAC granular em três níveis para arquivos/terminal/comandos/desktop/controle, preferências por usuário, ações rápidas de dispositivo e visão geral personalizável.
- Terminal remoto, execução de comandos, inventário/monitoramento ampliados, processos, serviços, usuários/sessões, hardware/periféricos, GPU, armazenamento, telas, teste de velocidade dispositivo–servidor, análise visual de disco, logs do sistema, programas de inicialização e bloqueio remoto básico.
- Explorador de arquivos com navegação hierárquica, seleção múltipla, exclusão recursiva durável, upload/download pelo navegador, transferências agente-agente persistentes/retomáveis, políticas de diretório, concessões granulares, estratégias de colisão e preservação de metadados suportados.
- Captura estática sob demanda da área de trabalho, política de indicação/consentimento local e instalação assistida de captura para cenários Linux específicos.
- Desktop remoto contínuo em Windows e Linux X11 por jpeg-tiles; WebRTC/H.264 na perna servidor↔navegador para Windows, com fallback automático jpeg-tiles/TCP quando WebRTC/UDP não conecta. Em Windows 0.7.8+, o operador seleciona monitor primário, monitor individual ou todos os monitores, com geometria explícita de captura/input/cursor e rejeição de coordenadas fora da área autorizada.
- Controle remoto de mouse/teclado em Windows, sempre iniciando em somente visualização, com permissão `desktop_control` separada, auditoria, compensação de botões invertidos e injeção por scan code.
- Em Windows, helpers de streaming podem executar como SYSTEM dentro da sessão interativa; o modo jpeg-tiles acompanha desktop seguro/UAC/tela de logon, permite clicar em elevações e envia Ctrl+Alt+Del por `SendSAS` a partir do processo de serviço.
- Proteção contra desinstalação por senha em níveis global/grupo/dispositivo, aplicada também offline pelo último estado conhecido, com desinstalação remota autorizada pelo servidor.
- Portal comercial operando em produção na Contabo, com contas, MFA, downloads autenticados, licenciamento gratuito/pago inicial implementado, assinaturas Paddle implementadas, painel interno mínimo, monitoramento de capacidade, backups operacionais e disaster recovery/migração de VPS validados de ponta a ponta; a operação comercial ampla ainda depende das validações externas de Paddle/contratos.

### 3.2 Limitações atuais que orientam a próxima fila

- O controle remoto está implementado em **Windows**; Linux ainda está em visualização, sem injeção completa de mouse/teclado.
- A seleção multi-monitor segura já existe no Windows 0.7.8+, mas o modo H.264 **todos os monitores** usa composição GDI de maior custo em vez de um compositor DXGI multi-output; monitores rotacionados recaem no caminho GDI. A validação de campo ampliada da matriz de input continua necessária.
- O pipeline **H.264/Rust** já acompanha desktop seguro/UAC/tela de logon (porte do `followInputDesktop` com troca DXGI↔GDI, validado em campo na trilha 0.8.x); prompt UAC em secure desktop verificado em campo (2026-12-23, estação com `PromptOnSecureDesktop=1`): stream seguiu o desktop seguro via GDI e cliques em "Sim"/"Não" aprovaram/recusaram a elevação de ponta a ponta. Injeção de teclado confirmada após correção do parser de stdin do helper Rust (mesma data): rajadas de mensagens perdiam todas menos a última — afetava teclas e cliques down+up, explicando o `Alt+N` sem efeito no ensaio.
- A indicação visual local de sessão visualizada/controlada ainda não está implementada no dispositivo.
- A política explícita de acesso **unattended** ainda não existe como permissão/configuração própria.
- Streaming contínuo em Linux/Wayland permanece indisponível até PipeWire/portal RemoteDesktop; o modo degradado por capturas repetidas do portal XDG foi removido por risco real à estabilidade do desktop do usuário.
- Não há relay/STUN/TURN dedicado: WebRTC/H.264 depende de alcançabilidade direta LAN/VPN, e acesso pela internet usa o fallback jpeg-tiles/TCP.
- O endurecimento do Windows de janeiro/2026 (KB5080542, CVE-2026-20824) foi medido em campo na trilha 0.8.x e não restringe o mecanismo atual — helper SYSTEM-in-session segue na categoria "aplicativo elevado" mantida como mitigação; reavaliação cabe quando a Microsoft remover a mitigação (o credential provider dedicado permanece o caminho definitivo).
- A matriz RBAC já cobre arquivos, terminal, comandos, visualização e controle de desktop, mas demais ações sensíveis — por exemplo bloqueio remoto, atualizações, desinstalação e futuras automações — ainda dependem de expansão específica.

## 4. Visão executiva das releases

| Release/fase alvo | Tema executivo | Prioridade | Estado/resultado esperado |
|---|---|---:|---|
| **0.1.x — Base operacional inicial** | Consolidação operacional, inventário, licenciamento e instalação | R0 | **Concluída**; detalhes históricos no changelog. |
| **0.2.x — Operação diária** | Conta local, implantação, arquivos, diagnóstico, administração inicial e RBAC | R0/R1 | **Concluída funcionalmente**; refinamentos pontuais entram como backlog, não como nova grande frente. |
| **0.4.x–0.7.x — Fundação do desktop remoto** | Streaming, controle Windows, consentimento, estabilidade e proteção do agente | R2/R0 | **Em curso/parcialmente entregue**; a base funciona, mas ainda não satisfaz todos os critérios de conclusão. |
| **0.8.x — Conclusão do desktop remoto** | Multi-monitor, paridade H.264, indicação local, unattended, controle Linux e Wayland | R0/R2 | Transformar o desktop remoto de beta utilizável em recurso completo e consistente nas plataformas suportadas. |
| **0.9.x — Controles avançados de sessão remota** | Multissessão, input local, áudio, tela cheia/teclas especiais, cortina de privacidade, RDP e companion app desktop | R2 | Tornar o desktop remoto adequado a cenários reais de suporte, privacidade e multissessão, encerrando com o console nativo do operador. |
| **0.10.x — Migração assistida entre servidores** | Transferência controlada de dispositivos/grupos/frota sem reinstalação manual | R2 | Permitir mudança de servidor/endereço com segurança, licenciamento correto e reconciliação. |
| **0.11.x — Colaboração e monitoramento visual** | Chat, chamadas e mosaico de telas | R2 | Ampliar comunicação técnico–usuário e acompanhamento visual de múltiplos dispositivos. |
| **0.12.x — Estabilização e produção-candidata** | Defeitos, desempenho, segurança, compatibilidade, backup/upgrade e documentação | Gate técnico | Transformar o conjunto entregue em versão sustentável e candidata a produção. |
| **1.0.0 — Produção formal** | Endurecimento final, operação comercial e requisitos bloqueadores | Gate obrigatório | Fechar versão formalmente sustentável para clientes em produção. |
| **1.x+ — Expansões futuras** | Relay, anti-roubo avançado, HA, integrações, Windows ARM64 (agente e servidor) e mobile | R3 | Evoluir sem comprometer as frentes anteriores. |
| **Portal — trilha paralela** (histórica, ADR 0008) | EULA, suporte, backup manual, chaves promocionais, i18n, KMS/HSM e produção comercial | R0/R1 | Trilha encerrada pela transição open source; itens concluídos permanecem como histórico. |

## 5. Trilhas concluídas que não devem ser reabertas sem regressão ou decisão nova

Estas frentes foram implementadas e validadas nas séries 0.1.x–0.7.x. Elas continuam recebendo correções e refinamentos, mas não devem competir com a próxima fila executiva como se fossem recursos novos:

1. **Base operacional inicial:** instalação, enrollment, aprovação, licenciamento inicial, monitoramento do portal, inventário básico, contrastes/navegação e proteção operacional do serviço.
2. **Conta local e distribuição:** perfil, e-mail, alteração/recuperação de senha, downloads autenticados de agentes, CMD Windows pré-configurado e revelação controlada de códigos novos.
3. **Internacionalização do console administrativo:** arquitetura implementada, detecção inicial do navegador, preferência persistente e tradução inglesa progressiva. A internacionalização do **portal comercial** permanece pendente e está na trilha do portal.
4. **Arquivos e operação diária:** árvore, seleção múltipla, exclusão recursiva, transferências persistentes/retomáveis, anotações, último usuário e sessões, políticas de diretório e concessões granulares.
5. **Diagnóstico e inventário:** análise visual de disco, GPU, tipo de armazenamento, boot/uptime, processos, serviços, telas, temperaturas Linux, inventário ampliado, usuários/sessões e teste dispositivo–servidor. O teste de velocidade de internet continua formalmente suspenso por decisão de produto.
6. **Administração inicial do sistema:** programas de inicialização reversíveis cobertos, eventos Windows/Linux, bloqueio/desbloqueio básico e grupos/RBAC em três níveis.
7. **Captura estática e consentimento:** captura autorizada sob demanda, sondagem de métodos, consentimento local por política global/dispositivo e controles de privacidade.
8. **Proteção do agente:** DACL do serviço Windows, proteção contra desinstalação por senha e desinstalação remota autorizada.
9. **Portal operacional:** painel interno mínimo, monitoramento/alertas, provisionamento reproduzível, backups da fase beta, migração Oracle→Contabo e disaster recovery ensaiado.

Refinamentos que permanecem como backlog oportunista, sem alterar a ordem executiva principal: métricas uniformes de NPU, fontes adicionais de programas de inicialização, concessões granulares para ações administrativas ainda restritas a administradores e melhorias de cobertura de tradução do console.

## 6. Release 0.8.x — Conclusão do desktop remoto

**Objetivo executivo:** fechar as lacunas estruturais do desktop remoto já entregue, antes de abrir colaboração ou recursos avançados dependentes de sessão. A implementação pode ser fatiada em patches/minors, mas esta é a próxima grande frente funcional.

### 6.1 Escopo e ordem interna recomendada

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Compositor DXGI multi-output e validação ampliada multi-monitor | R1 | **Implementado (2026-12-25)** — `dxgi_multi.rs`: uma duplicação DXGI por saída (dispositivo D3D11 por adaptador), composição CPU sobre o espaço virtual por linhas sujas, reenumeração periódica de topologia e fallback GDI automático em rotação/falha. **Pendente**: validação de campo multi-monitor (origens negativas, resoluções e escalas distintas) na estação do operador — lógica pronta para o ensaio. |
| Paridade H.264 com desktop seguro/UAC/tela de logon | R0 | **Concluída (2026-12-23)** — porte do `followInputDesktop` no helper Rust: loop de captura e thread de injeção acompanham o desktop de input, DXGI↔GDI alterna conforme o desktop (DXGI não duplica o seguro), backend recriado por transição com IDR forçado. Validação de campo em duas etapas: transição real SAS→Default com frames contínuos e, na mesma data, prompt UAC real em estação `PromptOnSecureDesktop=1` — stream seguiu o seguro via GDI e cliques remotos aprovaram/recusaram a elevação. Registro em `docs/decisions/problemas-e-solucoes.md`. |
| Validação do endurecimento de credenciais do Windows | R0 | **Concluída (2026-12-23)** — medida em Windows 11 build 26300 pós-hardening com sonda que espelha o spawn SYSTEM-in-session do agente: input injetado alcança CredUI (desktop padrão, medium e high IL), a tela SAS e o campo PIN da tela de logon (submissão processada como tentativa real). Sem ajuste de mecanismo exigido; o prompt UAC pendente foi exercido em seguida na estação OMEN (`PromptOnSecureDesktop=1`) com aprovação e recusa por clique remoto. Registro completo em `docs/decisions/problemas-e-solucoes.md`. |
| Indicação visual local de sessão ativa/controlada | R0 | **Concluída (2026-12-23)** — faixa persistente e sempre visível no topo da tela da sessão interativa (Windows), âmbar em "visualização remota ativa" e vermelha em "CONTROLE remoto ativo", com o operador remoto no texto. Exibida em qualquer `consent_mode` — inclusive unattended — e alternada ao vivo quando o servidor reporta `control_enabled` no novo campo `DesktopStreamUpdate.control_enabled` (proto + ambas rotas `set_control`). O aviso roda num helper dentro da sessão do usuário que recebe `{"control":bool}` por stdin a partir do serviço e se encerra com a sessão. Linux já mantinha indicação persistente por sessão; a distinção visualização/controle se aplica quando o controle Linux chegar (R1). Validado em campo: janela 420×44 sempre visível, alternância âmbar↔vermelho e volta via pipe. |
| Política explícita unattended | R0 | **Concluída (2026-12-23)** — nova permissão RBAC `unattended` (concessão por dispositivo e exceções por grupo/dispositivo, precedência e auditoria idênticas às demais) exigida sempre que a política efetiva de consentimento é `disabled`: desktop, snapshot, terminal e comandos passam a exigi-la além da permissão base — acesso sem supervisão não é mais presumido do dispositivo online. Operações unattended marcam `unattended: true` na auditoria; a indicação local persistente do R0.3 segue exibida nesse modo. Migração 000029 amplia o CHECK e corrige a lacuna de `desktop_control` (validada no código mas não concedível por schema). |
| Controle de mouse/teclado em Linux X11 | R2 | **Concluído (2026-12-25)** — injeção XTEST dentro da sessão do usuário (credenciais/ambiente próprios), geometria fail-closed publicada pela captura, compensação de mão esquerda pelo mapa de botões do servidor, scan codes set 1 → keycodes evdev com tabela E0, RBAC `desktop_control`, auditoria e gate de versão 0.8.5 nos dois canais e no console. Validado em laboratório com servidor X real (Xvfb em WSL): ponteiro movido fisicamente e tecla injetada. Wayland segue sem caminho de controle nesta etapa. |
| Streaming Linux/Wayland por PipeWire/portal RemoteDesktop | R2 | **Pendente** — exige sessão Wayland real com `xdg-desktop-portal` + PipeWire (ausentes no laboratório WSL); implementar caminho legítimo de streaming contínuo. Captura estática ocasional pelo portal XDG permanece, mas não é substituto de streaming. |
| Multi-monitor/Linux conforme plataforma | R2 | **Concluído para X11 (2026-12-25)** — `primary`/`all`/nome de saída RandR resolvido por CRTC a cada frame com falha explícita e recorte pela raiz; inventário expõe o conector como `DeviceName`; servidor aceita a gramática de saídas Linux e exige agente 0.8.5. Wayland/PipeWire fica condicionado à frente anterior. |

### 6.2 Critérios de saída

- Operador consegue escolher monitor individual ou todos os monitores onde a plataforma suportar, com coordenadas corretas e sem vazamento de input para área não exibida; a fatia Windows existe desde a 0.7.8 e precisa permanecer sem regressão na validação de campo.
- Sessões Windows/UAC/tela de logon funcionam com paridade real entre H.264 e jpeg-tiles ou com fallback automático claramente informado, sem regressão das correções de tela preta.
- Toda sessão continua iniciando somente visualização; controle exige ação consciente, permissão `desktop_control` e auditoria.
- Indicação local, consentimento, encerramento e política unattended seguem configuração explícita e são auditáveis.
- Controle Linux X11 é validado em laboratório real; ambientes ou compositores sem mecanismo legítimo suficiente permanecem explicitamente documentados como indisponíveis, e Wayland usa somente mecanismo legítimo de plataforma.
- A matriz destro/canhoto local × remota e a matriz de DPI/multi-monitor foram exercitadas sem inversão silenciosa de ações primária/secundária.
- Limitações de credenciais, UAC, sessões múltiplas, Wayland e redes sem UDP estão documentadas e refletidas na interface.

## 7. Release 0.9.x — Controles avançados de sessão remota

**Objetivo executivo:** depois da conclusão do desktop remoto, tornar as sessões adequadas a cenários reais de suporte, multissessão e privacidade, encerrando a etapa com o companion app desktop — console nativo opcional do operador que cobre limitações do navegador.

### 7.1 Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| ✅ Seleção de sessão em dispositivos multissessão — **entregue na 0.8.9** | R2 | Windows Terminal Server/RDS é o cenário prioritário. Enumerar sessões por APIs legítimas e oferecer seleção da sessão visualizada/controlada, impedindo vazamento de input para outra sessão. Linux fica condicionado às capacidades da plataforma. |
| ✅ Criação de nova sessão em dispositivos multissessão — **entregue na 0.9.1 via opção "Nova sessão via RDP"** | R2 | Em sistemas que permitem múltiplas sessões simultâneas, oferecer na tela de controle remoto a opção de criar uma nova sessão para se conectar, além da opção de se conectar a uma sessão já existente. Somente por mecanismos legítimos da plataforma, com as mesmas regras de autorização, indicação e auditoria da seleção de sessão existente. |
| ✅ Bloqueio temporário de input local — **entregue na 0.9.1** | R2 | Depende de APIs de plataforma; exige timeout/failsafe, desbloqueio ao encerrar sessão, indicação local quando viável e auditoria. Destinado a impedir interferência do usuário em situações críticas, não a controle absoluto contra administrador local. |
| ✅ Tela cheia com captura de teclas especiais — **entregue na 0.9.1** | R2 | Usar Fullscreen API/Keyboard Lock onde disponível para encaminhar teclas e combinações especiais ao remoto. Atalhos protegidos pelo navegador/SO local continuam não garantidos e exigem botões explícitos ou o companion app desta release. |
| ✅ Cortina opaca de privacidade em tela inteira — **entregue na 0.9.1** | R2 | Oculta conteúdo local durante manipulação de credenciais/dados sensíveis, com mensagem persistente quando suportada; não é garantia contra administrador local. |
| ✅ Áudio do sistema remoto — **entregue na 0.9.1** | R2 | Captura opt-in do som reproduzido pelo dispositivo controlado, usando WebRTC/Opus quando viável. É distinto de chamada de voz técnico–usuário e não deve capturar microfone implicitamente. |
| ✅ Integração alternativa RDP — **entregue na 0.9.1 por endpoint `.rdp`** | R2 | Inicialmente por `.rdp`, protocolo registrado ou o companion app desta release; navegador não executa RDP nativamente. Quando viável, pode servir como método de conexão alternativo tanto para sessões já existentes quanto para novas sessões criadas pelo fluxo multissessão. Não deve contornar credenciais/NLA nem incentivar exposição insegura. |
| ✅ Companion app desktop — **primeira entrega na 0.9.1** (`apps/companion/`, Tauri; pin de fingerprint Ed25519 + `.rdp` nativo) | R2 | **Antecipado de 1.x+ para item final desta release por decisão do mantenedor (2026-12-29)** — console nativo opcional do operador, preferencialmente Tauri reutilizando a interface web (ver seção 13.5 da especificação técnica). Autentica o servidor pela identidade Ed25519 — fingerprint embarcado no pacote/bundle de instalação ou conferido no primeiro acesso — sobre TLS 1.3, dispensando certificado válido por CA e atendendo redes internas sem domínio/certificado público. Escopo mínimo da etapa: login/MFA, lista de dispositivos, sessão de desktop remoto e handlers locais que o navegador não alcança (protocolo registrado, `.rdp`, teclas especiais). Não substitui o console web e não consome licença quando usado apenas como console do operador. |

### 7.2 Critérios de saída

- Controles são oferecidos somente quando plataforma/sessão informar suporte.
- Em Terminal Server/multissessão validado, a sessão escolhida é corretamente exibida/controlada e a interface mostra identidade/usuário/estado quando a plataforma expõe esses dados.
- Onde a plataforma permitir, a criação de nova sessão aparece como opção explícita ao lado da conexão a sessão existente, e a conexão resultante é corretamente associada à sessão criada.
- Input local não permanece bloqueado após queda/encerramento da sessão.
- Em tela cheia, as teclas capturáveis são encaminhadas corretamente e as não capturáveis possuem comportamento/limitação visível.
- Cortina de privacidade cobre a tela de forma eficaz contra observação casual onde implementada.
- Áudio remoto é opt-in, encerrado com a sessão e nunca confundido com captura de microfone/chamada.
- Ação RDP é auditada e documentada com implicações de rede/segurança.
- O companion app autentica o servidor pela identidade Ed25519 (fingerprint) sobre TLS 1.3, sem exigir certificado válido por CA, e conecta em rede interna com certificado autoassinado.
- O companion usado apenas como console do operador não consome licença e opera com as permissões do usuário operador, sem contornar a segurança do sistema operacional.
- Handlers locais do companion (protocolo registrado, `.rdp`, captura de teclas especiais) cobrem o que o navegador não alcança, com autorização e auditoria equivalentes às do console web.

## 8. Release 0.10.x — Migração assistida de dispositivos entre servidores

**Objetivo executivo:** permitir que um cliente transfira dispositivos administrados para outro servidor DMC — inclusive com endereço IP/DNS diferente — sem reinstalar agentes manualmente, preservando segurança, licenciamento e rastreabilidade.

### 8.1 Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Seleção de dispositivos para migração | R2 | Individual, por grupo de dispositivos ou frota inteira. Grupo representa o conjunto resolvido no momento da criação da operação, salvo decisão futura diferente. |
| Redirecionamento autenticado de agentes | R2 | O servidor de origem envia endereço do servidor de destino e dados mínimos de migração pelo canal autenticado existente. Agentes passam a se apresentar no destino como novos dispositivos pendentes de aprovação, sem contornar o fluxo normal de autorização. |
| Confirmação e segurança operacional | R2 | Operação restrita a administradores, com confirmação explícita, step-up quando aplicável, auditoria e proteção contra redirecionamento acidental ou malicioso. O agente deve validar canal/TLS e armazenar estado suficiente para evitar perda de controle em falha transitória. |
| Idempotência, concorrência e cancelamento | R2 | Retentativas e reconexões não podem duplicar indevidamente dispositivos; o destino precisa reconciliar identidade do agente. Operações ainda não efetivadas devem ser canceláveis quando o agente ainda não migrou. |
| Compatibilidade de licenciamento | R2 | A migração não transfere nem cria capacidade comercial automaticamente. O servidor de destino precisa ter licença/capacidade suficiente para aprovar os dispositivos, e a instalação de origem deve liberar posições conforme o encerramento dos registros migrados. |
| Limpeza/reconciliação do servidor de origem | R2 | Após confirmação operacional, registros da origem são marcados como migrados/removidos conforme fluxo seguro, sem exclusão destrutiva automática antes de evidência suficiente. Conectividade simultânea durante a transição é permitida somente como estado limitado de migração; o destino pendente não administra o dispositivo. |

### 8.2 Critérios de saída

- Um dispositivo individual pode ser migrado em laboratório sem reinstalação manual do agente e aparece no destino como pendente de aprovação.
- Migração por grupo e migração geral resolvem pertencimento, duplicidades, agentes offline e retentativas.
- Agente sem conectividade com o destino não perde irreversivelmente a capacidade de ser administrado; fallback/retenção estão documentados e testados.
- Aprovação no destino consome licença normalmente e não cria capacidade indevida; a origem libera capacidade somente pelo fluxo de reconciliação definido.
- Endereço do novo servidor, identidades afetadas e resultado por dispositivo são auditados sem expor segredos.
- Não é possível redirecionar agentes por endpoint não autenticado ou por dados arbitrários fora do fluxo administrativo autorizado.

## 9. Release 0.11.x — Colaboração e monitoramento visual

**Objetivo executivo:** melhorar a comunicação entre técnico e usuário e permitir acompanhamento visual de múltiplos dispositivos sem exigir streaming contínuo de todos.

### 9.1 Ordem interna recomendada

1. **Chat técnico–usuário** — menor complexidade e validação do canal de comunicação da sessão.
2. **Chamada de áudio** — usa WebRTC/Opus, microfone e indicação/consentimento.
3. **Chamada de vídeo** — somente quando câmera, sessão interativa e permissões permitirem.
4. **Mosaico de telas** — grades 4/9/16/25, dispositivos escolhidos manualmente, atualização periódica configurável.

### 9.2 Critérios de saída

- Chat não grava histórico além do necessário e possui comportamento de retenção documentado.
- Microfone/câmera nunca são capturados implicitamente e são encerrados com a chamada/sessão.
- Em dispositivos unattended, controles de comunicação ficam ocultos/desabilitados conforme política.
- Mosaico informa última atualização/falha por quadro e permite abrir a sessão individual autorizada.

## 10. Release 0.12.x — Estabilização e produção-candidata

**Objetivo executivo:** interromper a adição de grandes frentes funcionais e transformar o conjunto entregue em uma versão sustentável, previsível e candidata a produção.

### 10.1 Escopo

- Correção de defeitos críticos e altos encontrados no beta, incluindo regressões de desktop remoto, transferência de arquivos, terminal, licenciamento e atualizações.
- Benchmarks e ajustes de desempenho do agente ocioso, captura/codificação de desktop, transferências, interface com muitos dispositivos e consumo do servidor.
- Revisão de segurança das permissões, step-up authentication, auditoria, tokens, sessões, downloads e artefatos sensíveis.
- Testes de upgrade a partir de versões recentes, compatibilidade servidor/agente, rollback/recuperação quando aplicável e restauração de backups.
- Endurecimento de acessibilidade, internacionalização dos fluxos principais, comportamento responsivo e tratamento consistente de erros.
- Documentação operacional final dos fluxos implementados, limitações por plataforma e procedimentos de recuperação.
- Publicação em canal Beta/Internal seguida de release candidate no canal Stable conforme a política de versionamento.

### 10.2 Critérios de saída

- Não há defeito crítico conhecido sem correção ou decisão formal documentada.
- As principais jornadas de administrador e técnico foram exercitadas em Windows e Linux reais.
- Upgrade, backup/restauração e recuperação de falhas foram testados com evidências.
- Métricas de desempenho estão dentro das metas ou as exceções estão documentadas com plano de correção.
- Documentação, interface e changelog não prometem recursos indisponíveis.

## 11. Trilha paralela do portal comercial (histórica — encerrada pelo ADR 0008)

A trilha do portal avançava sem esperar o desktop remoto, porque ativação, cobrança, contratos e administração comercial eram independentes do agente. Com a transição open source, esta trilha foi encerrada; o conteúdo abaixo permanece como registro do que foi executado.

### 11.1 Já consolidado

- Monitoramento de capacidade/saúde do portal com alertas antecipados.
- Painel administrativo interno mínimo com autenticação separada, MFA, papéis viewer/operator e revogação auditada.
- Licenciamento pago inicial, composição de capacidade e integração Paddle implementados; operação comercial real continua dependente das validações externas da conta/contrato Paddle.
- Provisionamento reproduzível, backups da fase beta, monitoramento, disaster recovery ensaiado e migração definitiva para Contabo.

### 11.2 Próximos itens

| Momento sugerido | Item | Prioridade |
|---|---|---:|
| Imediato e bloqueador de novas distribuições beta externas | EULA beta completo, validação jurídica, publicação versionada no portal, aceite no instalador do servidor e aviso de atualização vinculado à versão contratual vigente | R0 | **Concluída (2026-12-23)** — `beta-1` publicada como `current` por decisão do mantenedor antes da revisão jurídica externa: o documento carrega aviso de revisão pendente visível no portal, MSI e avisos; a versão revisada substituirá esta como nova versão contratual (fluxo de aceite já ativo). Revisão jurídica é acompanhada fora do roadmap, não como pendência de engenharia. |
| Próxima evolução da área pública/do cliente | Formulário “Bug Report / Feature Request” com envio simples para `support@anducore.com`, instruções de preenchimento/anexos e contato opcional explícito | R1 | **Concluída (2026-12-23)** — `POST /api/v1/support/requests` público/autenticado entrega por e-mail ao `support@anducore.com` com assunto prefixado pelo tipo; formulário em `#/suporte` com modelos de triagem por tipo, contato opcional, honeypot antispam e limite por IP. Anexos permanecem orientados a canal separado após triagem. |
| Próxima evolução do painel interno | Execução manual de backup completo do portal, além da rotina automatizada da fase beta | R1 | **Concluída (2026-12-23)** — `POST /admin/backup/run` + `GET /admin/backup/status` no painel interno disparam o mesmo `backup.sh` agendado via arquivo-gatilho no volume `backup-status`; `flock` serializa, o `last-backup.json` registra origem `manual`/`scheduled` e o painel acompanha estado/resultado. |
| Antes de campanhas promocionais | Chaves promocionais geradas pela administração interna, com tipo, quantidade e validade configuráveis; resgate na conta comercial do cliente | R1 | **Concluída (2026-12-23)** — geração em lote no painel interno (`POST /admin/promo-keys`) com produto, unidades, `redeem_by`, `grant_days`, rótulo e motivo; listagem e revogação auditadas; resgate pelo cliente em `#/conta/assinaturas` (`POST /promo-keys/redeem`) somando capacidade ao token de licença, com e-mail de confirmação, rate limit e concessões Ilimitado. |
| Paralelo às releases 0.8.x/0.9.x | Internacionalização estrutural do portal, seleção de idioma pública/na conta e traduções iniciais | R1 | **Concluída (2026-12-23)** — site público + área `#/conta` + e-mails transacionais bilíngues pt-BR/en; `preferred_language` persistido na conta (`PUT /accounts/me/language`) orienta interface e e-mails em qualquer navegador; painel interno `#/admin` permanece pt-BR por ser ferramenta da operação Anducore. Tradução do EULA acompanha a revisão jurídica. |
| Etapa 2 do portal | Métricas comerciais, sinais avançados de abuso, notas de suporte, pesquisa avançada e automações antifraude | R1 | **Concluída (2026-12-23)** no escopo aprovado pelo mantenedor — mudança de assinatura (upgrade imediato com proration / downgrade agendado ao fim do ciclo via job), histórico de pagamentos + faturas PDF via Paddle, lembretes de inadimplência (falha/+3d/+7d), exportação ZIP da conta, encerramento com retenção de 1 ano, e painel interno com métricas, sinais de abuso, notas de suporte e fila/reprocessamento de webhooks. Fora de escopo deliberado: dados fiscais no portal (ficam no Paddle) e automações antifraude além da triagem. Papéis multiusuário na conta comercial estão **suspensos por decisão do mantenedor (2026-12-23)** — o portal existe para gerenciar licenças e a operação é de responsável único; o item não é pendência acompanhada e só retorna à fila após conclusão do roadmap. Pesquisa avançada e ajustes comerciais seguem na Etapa 3. |
| Antes de 1.0.0 | KMS/HSM ou esquema criptográfico equivalente, backups em object storage, validação Paddle/jurídica/contábil, canais/SLA de suporte e critérios de produção formal | R0 |

Notas de contexto:

- A proteção da chave de licenciamento por KMS/HSM foi formalmente adiada somente para o beta fechado, com controles compensatórios; a migração para solução robusta continua obrigatória antes da produção formal.
- O backup externo por e-mail cifrado é decisão aceita apenas para o beta; object storage dedicado com credenciais de escopo mínimo continua obrigatório para produção.
- O portal comercial já possui cobertura estrutural pt-BR/en no site público, na área `#/conta` e nos e-mails transacionais; o painel interno `#/admin` segue em pt-BR por ser ferramenta da operação interna Anducore. A tradução do EULA acompanha a revisão jurídica da minuta.

## 12. Release 1.0.0 — Produção formal

A versão `1.0.0` não deve ser apenas uma numeração simbólica. Ela deve representar que o produto está pronto para uso comercial formal em ambientes reais.

### Portas de entrada obrigatórias

- Requisitos críticos de segurança e licenciamento fechados.
- Proteção robusta da chave de licenciamento por KMS/HSM/esquema compatível, conforme decisão final.
- Backups do portal com cópia externa apropriada para produção e restauração testada.
- Painel administrativo interno operacional.
- Monitoramento de capacidade e saúde do portal com alertas validados.
- Documentação de instalação, operação, recuperação e suporte consistente.
- Compatibilidade servidor/agente e política de atualização validadas.
- Testes de carga, segurança, backup/restauração, upgrade e rollback/recuperação executados.
- Internacionalização estrutural implementada e idiomas iniciais cobrindo os fluxos principais.
- EULA/publicação versionada, aceite inicial e vinculação de novas versões contratuais a novas versões do sistema testados de ponta a ponta.
- Migração assistida de dispositivos entre servidores implementada e testada em cenários individual/grupo/frota, ou removida conscientemente do contrato de produção por decisão formal — o planejamento atual exige implementação antes da produção.
- Escopo de desktop remoto incluído ou explicitamente documentado como versão posterior, sem promessa comercial indevida.
- Validações externas de Paddle, obrigações jurídicas/contábeis, reembolsos, impostos, suporte e canais comerciais concluídas ou formalmente delimitadas antes da abertura ampla.

## 13. Expansões futuras 1.x+

Não devem competir com as releases anteriores:

- contenção avançada para perda/roubo, integrada a MDM/plataformas legítimas;
- relay/NAT traversal dedicado para elevada fluidez também fora de LAN/VPN;
- alta disponibilidade/escalabilidade horizontal;
- gamepad/streaming avançado;
- integrações OIDC/SAML/LDAP;
- automações e IA avançadas;
- recursos mobile mais amplos conforme Android Enterprise/MDM e limitações de iOS/iPadOS;
- agente macOS;
- agente e servidor Windows ARM64 — expansão que pode ficar inclusive para depois do lançamento da versão final (1.0.0) — espelhando o suporte nativo já existente para Linux arm64 (pacotes DEB amd64/arm64 de agente e servidor). Inclui build, empacotamento MSI, seleção/publicação de artefato, catálogo e atualização remota do agente, autoatualização assistida do servidor e validação de implantação em hardware real. O usuário possui um Microsoft Surface Pro 11 com Windows ARM64 disponível como hardware de compilação/teste quando este item for priorizado;
- guia **Configurações do Dispositivo**, propositalmente posicionada no fim da fila, para ajustes remotos conforme a disponibilidade de cada plataforma — planos de energia, redes Wi-Fi, endereçamento IP/gateway/DNS, data e hora, volume de áudio e outros controles que serão detalhados quando a implementação for planejada. Entre esses controles está a opção de ativar o **autologon de uma conta específica ao iniciar o sistema operacional**, configurável individualmente por dispositivo e somente por mecanismo legítimo de cada plataforma, com armazenamento/configuração de credencial, reversibilidade, permissões e auditoria definidos antes da implementação. Essa guia também incluirá um **Monitor de Área de Transferência** capaz de exibir conteúdo copiado no dispositivo somente quando compatível e permitido pela plataforma remota, com escopo, consentimento, permissões, retenção e auditoria definidos antes da implementação por se tratar de dado potencialmente sensível.

## 14. Decisões de escopo que devem permanecer explícitas

- Bloqueio de input local, cortina de privacidade e proteção do serviço/agente não são garantias contra administradores locais ou controle físico do dispositivo.
- Administrador local determinado pode remover o software fora do fluxo normal; a proteção contra desinstalação barre fluxo padrão, uso casual e acidentes, não um adversário com controle total persistente da máquina.
- Bloqueio/desbloqueio básico do dispositivo não deve ser vendido como solução anti-roubo completa.
- Códigos de ativação já gravados apenas como hash não poderão ser exibidos retroativamente.
- O navegador não executa RDP nativamente; a integração inicial deve ser por artefato `.rdp`, protocolo registrado ou o companion app planejado na 0.9.x.
- A detecção automática de idioma usa preferências do navegador, não o idioma interno do sistema operacional.
- Chat/áudio/vídeo não se aplicam da mesma forma a dispositivos unattended sem usuário local.
- Recursos dependentes de hardware, como GPU/NPU, inventário de periféricos e sensores, devem mostrar “indisponível” quando a plataforma não expuser dados confiáveis.
- O Monitor de Área de Transferência planejado como parte distante da guia Configurações do Dispositivo não deve coletar conteúdo continuamente por padrão: por envolver textos, credenciais ou dados pessoais copiados pelo usuário, sua implementação futura dependerá de disponibilidade legítima da plataforma, política explícita da instalação, permissão granular, indicação/consentimento aplicável, retenção mínima e auditoria.
- O autologon planejado para a guia Configurações do Dispositivo reduz a barreira de acesso local — qualquer pessoa que ligue o dispositivo entra diretamente na sessão configurada — e deve ser oferecido somente com permissão granular, auditoria da alteração, reversão simples e documentação clara das implicações de segurança, incluindo a forma de armazenamento/configuração da credencial e a indicação de “indisponível” em plataformas ou ambientes que não ofereçam mecanismo legítimo adequado.
- O agente e o servidor Windows ARM64 são expansão futura de plataforma e não devem ser tratados como suporte implícito dos artefatos Windows x64 atuais; emulação x64 em Windows ARM64, se utilizável em algum cenário, não substituirá build, pacote, atualização e validação nativos.
- A semântica lógica dos botões do mouse segue o computador do operador/navegador; a inversão destro/canhoto do sistema remoto deve ser compensada na injeção ou declarada como limitação, nunca ignorada silenciosamente.
- Teclas especiais em tela cheia dependem de Fullscreen/Keyboard Lock e das concessões do navegador/sistema operacional local; atalhos protegidos não capturáveis exigem botões explícitos ou o companion app planejado na 0.9.x.
- Chaves promocionais de licenciamento são resgatadas na conta comercial, não diretamente no servidor self-hosted; o servidor recebe somente a capacidade resultante no token de licença.
- A migração assistida entre servidores não dispensa aprovação manual no destino, não cria capacidade licenciada e não deve permitir redirecionamento irreversível sem confirmação, validação de identidade/fingerprint, auditoria e fallback documentado.
- O EULA da fase Beta deve refletir o limite real de dados: o portal comercial não recebe telas, comandos, conteúdo de arquivos ou credenciais pelo funcionamento normal do produto; exceções voluntárias de suporte/anexos devem permanecer transparentes.
- A ausência de relay/STUN/TURN na arquitetura atual não é defeito isolado: é decisão de escopo inicial. O fallback jpeg-tiles/TCP preserva acesso pela internet, mas não substitui a trilha futura de fluidez WebRTC fora de LAN/VPN.
- Restrições introduzidas por atualizações de segurança do Windows em campos de credenciais devem ser tratadas como limitação de plataforma ou resolvidas por mecanismo legítimo; o DMC não deve contornar proteções do sistema operacional.
