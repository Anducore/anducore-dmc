# Roadmap executivo — Anducore DMC

**Versão 0.1 — Planejamento executivo para revisão e aprovação**

Este documento transforma a fila conceitual de recursos em uma proposta de releases priorizadas. Ele é o ponto de consulta rápido para decidir **o que vem primeiro**, **qual problema cada release resolve** e **quais dependências precisam ser respeitadas**.

## 1. Regras de leitura

- Linha de base atual: **0.2.27**, já com licenciamento inicial, portal comercial mínimo, servidores Windows/Linux em pacotes instaláveis, agentes Windows/Linux, terminal, atualização remota, implantação assistida, transferência persistente de arquivos, análise visual de disco, anotações operacionais do dispositivo, monitoramento ampliado de hardware/sistema, dashboard expansível do dispositivo, gerenciamento inicial reversível de programas de inicialização, consulta de logs, bloqueio remoto básico, grupos de dispositivos, RBAC granular de arquivos/terminal/comandos/área de trabalho, captura estática sob demanda da área de trabalho, host key SSH obrigatória na implantação Linux, indicação/consentimento local e melhorias de apresentação da atualização/monitoramento.
- Os números de versão abaixo são **alvos de planejamento**, não compromissos de data nem garantia de que cada recurso sairá exatamente naquele patch/minor. A ordem e os critérios de saída são mais importantes que o número final.
- Como o projeto ainda está na linha `0.2.x` em evolução acelerada, correções e pequenos recursos continuarão saindo em patches. A transição para `0.2.x`, `0.3.x` e seguintes deve marcar pacotes funcionais coerentes e validados, não apenas passagem de tempo.
- O portal comercial tem trilha paralela, mas usa a mesma numeração operacional quando artefatos são publicados junto ao produto. Recursos exclusivamente operacionais do portal podem ser implantados fora do ritmo dos agentes.
- Nada aqui substitui as especificações de produto, técnica e portal. Em caso de divergência de prioridade ou ordem de release, este roadmap prevalece; em caso de divergência de comportamento funcional ou segurança, as especificações detalhadas prevalecem.

## 2. Prioridades executivas

Os códigos abaixo são prioridades de release (`R`), independentes dos códigos `P1`–`P5` da matriz técnica de capacidades, que indicam fases de implementação por plataforma.

| Prioridade | Significado |
|---|---|
| **R0 — Crítico para beta/operação** | Corrige atrito relevante, reduz risco operacional ou é requisito obrigatório para o marco/release em que aparece. No ciclo atual, itens R0 entram na primeira fila executiva; nem todo R0 é bloqueador formal de beta. |
| **R1 — Alto valor operacional** | Aumenta diretamente a utilidade diária do DMC para técnicos e administradores antes do desktop remoto. |
| **R2 — Depende de desktop remoto ou maior complexidade** | Só deve entrar depois que a base técnica correspondente estiver estável e segura. |
| **R3 — Expansão futura** | Valioso, mas não deve competir com as frentes anteriores nem ser prometido como recurso inicial. |

“Gate técnico” e “gate obrigatório” não são classes de prioridade: indicam conjuntos de critérios que precisam ser atendidos antes de avançar para release candidate ou produção formal.

## 3. Visão executiva das releases

| Release alvo | Tema executivo | Prioridade | Resultado esperado |
|---|---|---:|---|
| **0.1.x — Consolidação imediata da base beta** | Correções visuais, inventário básico e endurecimento operacional | R0 | Reduzir confusão operacional e riscos simples sem adicionar módulos grandes. |
| **0.1.x → 0.2.0 — Conta local, implantação e idiomas** | Autosserviço do usuário, recuperação de acesso, distribuição de agentes e base multi-idioma | R0 | Tornar a operação menos dependente de intervenção manual e preparar o produto para uso recorrente. |
| **Portal 0.1.x/0.2.x — Operação comercial segura** | Painel interno mínimo e base multi-idioma do portal, com monitoramento de capacidade já consolidado em 0.1.44 | R0/R1 | Operar beta e abertura comercial com visibilidade, controle de abuso e menor dependência de ações manuais. |
| **0.2.x — Operação diária e arquivos** | Explorador de arquivos mais produtivo, anotações e informações de usuários | R1 | Melhorar o trabalho cotidiano de técnicos em módulos já existentes. |
| **0.2.x — Diagnóstico e inventário avançado** | GPU/NPU, testes de rede, análise de disco e inventário ampliado | R1 | Aumentar a capacidade de diagnóstico remoto antes do desktop gráfico. |
| **0.2.x → 0.3.0 — Administração avançada do sistema** | Programas de inicialização, eventos do sistema e bloqueio básico | R1 | Completar uma primeira camada forte de administração remota do sistema operacional. |
| **0.4.x — Fundação do desktop remoto** | Captura, controle, consentimento e unattended | R2 | Entregar a primeira base segura e validada de acesso gráfico remoto. |
| **0.4.x → 0.5.0 — Controles de sessão remota** | Bloqueio de input local, cortina de privacidade e integração RDP | R2 | Tornar o desktop remoto mais útil e seguro em cenários reais de suporte. |
| **0.5.x — Colaboração e monitoramento visual** | Chat, áudio, vídeo e mosaico de telas | R2 | Ampliar suporte ao usuário e monitoramento de dispositivos sem operador local. |
| **0.6.x — Estabilização e produção-candidata** | Correção de defeitos, desempenho, segurança, compatibilidade e documentação operacional | Gate técnico | Transformar os recursos entregues em uma versão sustentável e candidata a produção. |
| **1.0.0 — Produção formal** | Endurecimento final, compatibilidade, operação comercial e requisitos bloqueadores | Gate obrigatório | Fechar uma versão formalmente sustentável para clientes em produção. |
| **1.x+ — Expansões futuras** | Anti-roubo avançado, relay, companion app, HA e integrações | R3 | Evoluir sem comprometer a entrega das frentes anteriores. |

## 4. Release 0.1.x — Consolidação imediata da base beta

**Objetivo executivo:** resolver rapidamente inconsistências e atritos percebidos por quem já está usando o laboratório/beta, sem abrir frentes grandes de engenharia.

### Situação do escopo

Os itens de inventário, navegação, contraste, diálogos, proteção do serviço do agente e monitoramento ampliado do portal originalmente previstos nesta consolidação foram concluídos na versão 0.1.44. O `portal-monitor` passou a cobrir CPU, memória, armazenamento, banco, containers e tendências com alertas antecipados por e-mail; a implantação/observação operacional da nova imagem na VPS continua sendo procedimento normal de atualização, não novo escopo de desenvolvimento.

### Critérios de saída

- Alertas simulados/reais de capacidade do portal recebidos por e-mail antes de limite crítico — implementado por limiares antecipados, médias móveis, taxa de crescimento do PostgreSQL e projeção de disco; validação operacional final ocorre na implantação da imagem 0.1.44 na VPS.

## 5. Release 0.1.x → 0.2.0 — Conta local, implantação e idiomas

**Objetivo executivo:** reduzir dependência de suporte manual e facilitar implantação de agentes, tornando a operação mais autônoma antes de ampliar módulos de administração.

### Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Perfil do usuário local com edição de dados básicos e preferências | R0 | Base para idioma, e-mail e segurança da conta. |
| Alteração da própria senha pelo perfil | R0 | Exige senha atual, política de sessões e auditoria. |
| E-mail no perfil local | R0 | Pré-requisito para recuperação e alertas futuros. |
| Recuperação de senha na tela de login | R0 | Depende de e-mail cadastrado e SMTP confiável; sem SMTP deve orientar recuperação administrativa. |
| Exibição controlada de códigos de ativação válidos | R0 | Exige evolução do armazenamento: hash para verificação + cópia cifrada reversível para exibição. Códigos antigos continuam irrecuperáveis. |
| Download de agentes pela interface local do servidor DMC | R0 | Usa artefatos já embutidos/distribuídos pelo servidor; reduz dependência do portal comercial na operação diária. |
| CMD pré-configurado para instalação do agente Windows | R0 | Depende do fluxo seguro de códigos/artefatos; deve ser auditado por conter credencial de enrollment. |
| Arquitetura de internacionalização | R0 | Strings externalizadas, fallback inglês, preferência persistente e seleção manual. |
| Traduções iniciais progressivas da interface do servidor DMC | R1 | Cobertura pode ser incremental; não deve bloquear correções críticas. |

### Situação do escopo da 0.2.0

Os itens do servidor local foram implementados na versão 0.2.0: perfil/e-mail/alteração de senha, recuperação por SMTP, preferência persistente de idioma com detecção inicial do navegador, downloads autenticados de agentes, CMD Windows pré-configurado e revelação controlada de códigos novos com cópia cifrada, step-up e auditoria. A cobertura de tradução permanece progressiva. O painel administrativo interno do portal estava pendente na 0.2.0 e seu adiamento foi formalmente aceito para o beta fechado; ele foi implementado e implantado posteriormente na trilha 0.2.3, com o primeiro operador provisionado na VPS e MFA obrigatório no primeiro acesso.

### Portal em paralelo

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Seleção de idioma na interface pública e preferência na conta autenticada | R1 | A detecção automática usa o navegador, não o idioma real do sistema operacional. |
| **Concluído e implantado na 0.2.3:** painel administrativo interno mínimo da Anducore | R0 | Implementado com autenticação separada, MFA, papéis viewer/operator, consulta de contas/instalações/licenças/billing/eventos e revogação com step-up/motivo/auditoria. A 0.2.3 está ativa na VPS e o primeiro operador interno foi provisionado; a conclusão do MFA no autenticador é ação manual do operador no primeiro acesso. |

### Critérios de saída da versão 0.2.0

- Usuário consegue manter perfil, e-mail, senha e idioma sem intervenção de outro administrador.
- Recuperação de senha funciona quando SMTP está configurado e falha de forma segura/explicativa quando não está.
- Códigos novos podem ser revelados com controle de permissão, step-up e auditoria; nenhum segredo aparece em logs/URL.
- Administrador baixa agente e CMD pré-configurado pelo servidor local.
- Estrutura multi-idioma está presente e novos textos não nascem fixos diretamente no código.
- Painel interno mínimo permanece obrigatório antes da abertura pública ampla. Na 0.2.0 seu adiamento foi formalmente documentado por o portal ainda operar em beta fechado; a implementação e a implantação operacional foram concluídas posteriormente na 0.2.3, com o primeiro operador provisionado na VPS.

## 6. Release 0.2.x — Operação diária e arquivos

**Objetivo executivo:** tornar os módulos já usados pelos técnicos mais produtivos antes de investir na complexidade do desktop remoto.

### Escopo sugerido

| Item | Prioridade | Motivo executivo |
|---|---:|---|
| Árvore hierárquica de pastas com indentação no painel esquerdo | R1 | Navegação próxima a gerenciadores de arquivos desktop. |
| Painel direito somente com arquivos da pasta selecionada | R1 | Reduz ruído visual e padroniza modelo de navegação. |
| Confirmação e exclusão recursiva de pasta não vazia | R1 | Operação esperada em suporte real, com proteção contra exclusão acidental. |
| Seleção múltipla Ctrl/Shift para copiar ou excluir | R1 | Essencial para produtividade em lote. |
| Módulo de anotações do dispositivo | R1 | Compartilha contexto entre técnicos sem interagir com o agente. |
| Último usuário logado como coluna na lista de dispositivos | R1 | Ajuda a localizar responsáveis/estações antes da conexão. |
| Usuários logados e sessões desconectadas no Monitor de recursos | R1 | Importante para suporte, reinicialização e administração de sessões. |

### Situação parcial do escopo

Na versão 0.2.24, o débito operacional da implantação remota SSH foi fechado: alvos Linux exigem fingerprint SHA-256 de host key descoberto/conferido pelo administrador e usado como pinning estrito, e lotes interrompidos por reinicialização do servidor podem ser retomados no mesmo histórico somente nos alvos incertos, com credenciais efêmeras informadas novamente. A retomada continua manual e auditada; não há execução automática após reinício.

Após a 0.2.3 e consolidados na versão 0.2.4, o explorador recebeu árvore hierárquica expansível, painel de conteúdo somente com arquivos, exclusão recursiva confirmada/persistentemente acompanhada, seleção múltipla Ctrl/Shift, upload/download entre navegador e agentes e retomada parcial de transferências agente-agente. A exclusão recursiva usa trabalhos duráveis serializados por dispositivo, progresso por entradas processadas/descobertas, cancelamento cooperativo e reconciliação conservadora após reinício. Uploads/downloads pelo navegador transmitem chunks sequenciais sem persistir conteúdo no servidor, com verificação de tamanho/SHA-256, progresso e cancelamento, mas dependem da conexão do navegador e não têm fila durável nem retomada parcial. Transferências agente-agente interrompidas preservam progresso quando ambos os agentes são 0.2.4+, validando o prefixo por encadeamento SHA-256 antes de continuar; divergências, mudança de tamanho ou agentes antigos reiniciam do zero, enquanto cancelamentos/falhas terminais descartam temporários com limpeza defensiva na reconexão. Consolidadas na versão 0.2.5, restrições de diretórios por dispositivo foram implementadas para o módulo de arquivos com modos irrestrito/lista de permissão/lista de bloqueio separados para leitura e escrita, auditoria e aplicação central no servidor. Também consolidados na versão 0.2.5, usuários locais passaram a ser administráveis pela interface e o módulo de arquivos ganhou concessões granulares por papel/dispositivo/caminho para `operator`/`viewer`, com revalidação de trabalhos persistentes e histórico limitado ao próprio criador; terminal/comandos e demais áreas administrativas continuam restritos a administradores. Ainda na versão 0.2.5, transferências passaram a aceitar estratégias de colisão falhar/substituir/manter ambos, agentes 0.2.5+ passaram a preservar data de modificação e permissões representáveis de arquivos regulares, e cópias recursivas passaram a permitir renomeação compatível opcional de nomes inválidos em Windows. A validação operacional em Windows e Linux reais permanece pendente para os fluxos ampliados do explorador; informações de usuários/sessões foram implementadas na versão 0.2.10, com último usuário na lista, retrato de sessões ativas/desconectadas no Monitor e indicação explícita de dados indisponíveis; a validação operacional em dispositivos reais acompanha o ciclo normal de laboratório. O módulo de anotações do dispositivo foi implementado na versão 0.2.9 com persistência somente no servidor, autor/timestamps, permissões por papel e auditoria, sem depender de agente nem de validação em máquina remota. O consentimento local interativo de arquivos foi adiado conscientemente; a evolução planejada é uma autorização granular com concessões base por papel, exceções por grupos de computadores por técnico e exceções individuais por computador por técnico, com precedência individual > grupo > papel; administradores sempre terão acesso completo.

### Critérios de saída

- Navegação de arquivos validada em Windows e Linux, inclusive permissões e pastas profundas.
- Exclusão recursiva auditada, cancelável quando tecnicamente viável e com confirmação inequívoca.
- Seleção múltipla acessível por mouse/teclado.
- Autorização de arquivos por papel/dispositivo/caminho validada com usuário operator/viewer real.
- Anotações com autor/timestamp e controle de permissão.
- Informações de sessão apresentadas como “desconhecido/indisponível” quando o sistema não as fornecer, sem simulação.

## 7. Release 0.2.x — Diagnóstico e inventário avançado

**Objetivo executivo:** transformar o monitoramento em ferramenta de diagnóstico remoto útil antes de abrir a tela do dispositivo.

### Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Utilização de GPU e memória de GPU | R1 | Depende de APIs/fabricantes; ausência deve ser explícita. |
| Utilização de NPU/aceleradores | R1 | Depende de hardware/APIs ainda heterogêneas. |
| Teste de velocidade dispositivo–servidor DMC | R1 | Pode usar fluxo controlado do próprio servidor; requer confirmação/limite/auditoria. |
| Teste de velocidade de internet | — | Suspenso por decisão de produto em 2026-12-15 por não ser necessário à ferramenta neste momento; só deve ser reavaliado se surgir necessidade operacional concreta. Se reativado, requer endpoints externos configuráveis/documentados e não deve enviar dados sensíveis. |
| Análise visual de uso de disco | R1 | Varredura sob demanda, cancelável e com controle de impacto de I/O; visual treemap/gráficos. |
| Inventário ampliado de hardware interno e externo | R1 | WMI/PnP no Windows; sysfs/udev/usbutils no Linux; dados variam por hardware. |
| Tempo ligado e data/hora do último boot no Monitor de recursos | R1 | Uptime já é coletado na telemetria; complementar exibição com data/hora do último boot quando o sistema operacional expuser. |
| Tipo de armazenamento por dispositivo de dados no Monitor de recursos | R1 | Identificar HDD, SSD, NVMe, eMMC ou outro tipo por unidade/dispositivo; depende de APIs de cada plataforma (ex.: WMI/storage no Windows, sysfs/rotational no Linux); indisponibilidade deve ser explícita. |
| Telas conectadas com resolução e taxa de atualização no Monitor de recursos | R1 | Listar cada monitor conectado com resolução e taxa de atualização padrão; em sessões de serviço/headless os dados podem ser indisponíveis e devem ser indicados como tal. |

### Situação parcial do escopo

A análise visual de uso de disco foi liberada na versão 0.2.6: agentes 0.2.6+ executam varredura sequencial/cancelável somente de metadados, o servidor medeia autorização, limites, progresso e histórico curto em memória, e o explorador apresenta treemap proporcional/maiores itens. A validação operacional da análise de disco já foi concluída em Windows real e em Linux ARM64 real. Na versão 0.2.11 foram implementados tempo ligado/data-hora do último boot no Monitor de recursos, tipo de armazenamento por dispositivo físico (HDD/SSD/NVMe/eMMC) e métricas de GPU com detecção de melhor esforço de NPU, incluindo painel dedicado, gráfico de amostras e indicação explícita de medidas não expostas. Na versão 0.2.12 foram implementados processos de maior consumo, serviços do sistema com filtro, telas conectadas com resolução/taxa de atualização e temperaturas em Linux (hwmon), com indicação explícita da indisponibilidade de temperaturas confiáveis no Windows. Na versão 0.2.13 foi implementado o teste de velocidade dispositivo–servidor, com confirmação, limites simultâneos de duração/dados por direção, cancelamento cooperativo, latência estimada, download/upload do canal DMC, concorrência controlada, histórico curto em memória e auditoria. Na versão 0.2.14 foi implementado o inventário ampliado de hardware interno/externo com componentes heterogêneos, propriedades técnicas flexíveis, indicação de coleta parcial e painel pesquisável no Monitor de recursos; permanece pendente apenas o refinamento futuro das métricas de NPU neste bloco. Na versão 0.2.15, a apresentação do Monitor de recursos foi reorganizada como dashboard expansível por categoria, preservando o detalhamento existente sem alterar telemetria ou coleta. O teste de velocidade de internet foi suspenso por decisão de produto em 2026-12-15 por não ser necessário neste momento, podendo ser reavaliado apenas diante de necessidade operacional concreta.

### Critérios de saída

- Métricas novas não aumentam significativamente o consumo ocioso do agente.
- Testes de rede são explícitos, canceláveis e não executam em segundo plano sem solicitação.
- Análise de disco diferencia falta de permissão de erro real e nunca lê conteúdo de arquivos.
- Inventário distingue claramente hardware interno, periféricos e dados indisponíveis.

## 8. Release 0.2.x → 0.3.0 — Administração avançada do sistema

**Objetivo executivo:** completar a primeira camada de administração remota do sistema operacional, com ações sensíveis controladas e auditáveis.

### Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| **Implementação inicial concluída na 0.2.16:** gerenciamento de programas de inicialização | R1 | Cobertura inicial reversível em entradas Run/RunOnce do Registro do Windows e arquivos XDG autostart do Linux, distinguindo escopo sistema/usuário e declarando fontes ainda não cobertas. Inclusão, exclusão permanente, tarefas agendadas, pastas Startup e units systemd permanecem fora desta etapa. |
| **Implementação inicial concluída na 0.2.18:** visualização remota de logs do Windows/Linux | R1 | Event Viewer no Windows e journald no Linux com filtros de período, canais, severidade, fonte e texto. Como a autorização granular ainda não existe, o acesso inicial é restrito a administradores; resultados são temporários, limitados e auditados. |
| **Implementação inicial concluída na 0.2.19:** bloqueio/desbloqueio remoto básico do uso do dispositivo | R1 | Bloqueio de sessões gráficas no Windows/Linux e desbloqueio somente no Linux por mecanismo legítimo do sistema operacional, com confirmação, restrição inicial a administradores e auditoria. Não é solução anti-roubo nem contorno de credenciais; concessão granular própria dependerá da expansão da matriz RBAC além do módulo de arquivos. |
| **Implementação inicial concluída na 0.2.21 e expandida na 0.2.24/0.2.26:** autorização granular por usuário/técnico em três níveis | R2 | **Fundação concluída na 0.2.20:** grupos manuais many-to-many de dispositivos já existem com CRUD, associação administrativa, filtro/exibição no inventário e auditoria. **Enforcement concluído para arquivos na 0.2.21, para terminal/comandos na 0.2.24 e para captura estática da área de trabalho na 0.2.26:** exceções por usuário em grupos ou dispositivos individuais prevalecem na ordem individual > grupo > política base por papel, com a exceção mais restritiva vencendo entre grupos sobrepostos. Terminal, comandos e desktop são permissões independentes; viewer não recebe nenhuma delas nesta etapa conservadora. Administradores sempre têm acesso completo e políticas de diretório continuam independentes. Separação futura entre visualizar/controlar desktop e expansão para demais ações sensíveis permanece pendente. |

### Situação parcial do escopo

Na versão 0.2.24, a matriz foi expandida a terminal remoto e execução de comandos: administradores configuram concessões base por dispositivo para `operator` e exceções `deny`/`allow` por usuário em grupos ou computadores individuais, separadas por recurso; `viewer` não pode receber essas ações de controle. A mesma versão adicionou política global de indicação/consentimento local na sessão gráfica do dispositivo, exigindo agente 0.2.24+ e falhando fechada no modo de consentimento. Na versão 0.2.21, a primeira fatia da matriz RBAC em três níveis entrou em enforcement no módulo de arquivos: administradores configuram exceções por usuário em grupos ou computadores individuais, com `deny`/`read`/`write`, auditoria e revalidação de trabalhos persistentes. A política base por papel/dispositivo/caminho continua existindo apenas como nível menos prioritário. Na versão 0.2.20, os grupos de dispositivos foram implementados como fundação dessa matriz: o cadastro é manual, many-to-many, persistido com identificadores estáveis e auditado. Na versão 0.2.19, o bloqueio/desbloqueio remoto básico foi implementado de forma deliberadamente limitada: Windows bloqueia sessões interativas por `LockWorkStation` e rejeita desbloqueio remoto; Linux usa `loginctl lock-sessions`/`unlock-sessions` apenas quando logind/sessões compatíveis existem. O console exige administrador e confirmação, o servidor limita concorrência/timeout e mantém somente resultados curtos em memória. Na versão 0.2.18, a visualização remota de eventos foi implementada como consulta sob demanda mediada pelo servidor: agentes Windows/Linux 0.2.18 ou superior leem Event Viewer/journald com timeout, limites de entradas/varredura e truncamento, enquanto o console oferece filtros e resultado somente a administradores, sem persistir conteúdo em SQLite. Na versão 0.2.16, o primeiro item R1 foi implementado de forma deliberadamente conservadora: agentes Windows/Linux coletam entradas de inicialização no inventário periódico e administradores podem habilitar/desabilitar apenas mecanismos reversíveis declarados pelo agente. No Windows, entradas Run/RunOnce são preservadas em uma subchave controlada pelo DMC ao serem desativadas; no Linux, arquivos XDG autostart regulares são alternados por metadados padrão sem seguir symlinks. O console apresenta origem, escopo, usuário, estado e limitações de cobertura dentro do cartão de inicialização do dashboard do dispositivo. Pastas Startup, tarefas agendadas, hives offline, units systemd, scripts de sessão, inclusão de novos itens e exclusão permanente continuam pendentes e devem ser tratados como endurecimento/ampliação posterior, não como regressão da 0.2.16.

### Critérios de saída da versão 0.3.0

- Programas de inicialização podem ser listados com origem/escopo e alterados apenas onde suportado; a implementação inicial da 0.2.16 atende esse critério para os mecanismos reversíveis cobertos e declara explicitamente as fontes ainda não cobertas.
- Eventos podem ser filtrados por período, fonte, severidade e texto sem transferir volumes desnecessários; a implementação inicial da 0.2.18 atende esse critério para Windows/Linux dentro dos limites documentados.
- Bloqueio/desbloqueio tem confirmação, controle de acesso restrito e auditável, comportamento documentado por plataforma e limitação explícita de não contornar credenciais; a implementação inicial da 0.2.19 usa administradores como barreira até existir concessão granular própria.
- A matriz RBAC aplica precedência individual > grupo > papel com auditoria; a implementação da 0.2.21 atende esse critério para arquivos, a expansão da 0.2.24 atende terminal/comandos e a 0.2.26 atende a captura estática da área de trabalho pela permissão `desktop`. Separação futura visualizar/controlar desktop e demais ações sensíveis continuam fora da cobertura.
- Documentação deixa claro que desbloquear credenciais do usuário ou contornar segurança local não faz parte do recurso; esse requisito é reafirmado na implementação inicial da 0.2.19.

## 9. Release 0.4.x — Fundação do desktop remoto

**Objetivo executivo:** entregar a primeira versão real de visualização/controle gráfico com segurança e desempenho validados, antes de recursos colaborativos.

### Escopo estrutural necessário

- Captura de tela Windows e Linux conforme matriz de plataforma.
- Controle de mouse/teclado autorizado.
- WebRTC, H.264 inicial, Opus quando houver áudio do sistema, adaptação de qualidade e múltiplos monitores.
- Indicação de sessão, consentimento local configurável, encerramento e auditoria.
- Política explícita de acesso unattended para dispositivos sem usuário local.
- Benchmarks de captura, codificação, latência, banda e comportamento em X11/Wayland.

### Situação parcial da fundação

Na versão 0.4.0, a primeira fatia interativa da fundação foi entregue: **visualização remota contínua somente leitura** com streaming MJPEG por tiles sobre o canal autenticado (ADR `0003`), helpers de captura contínua Windows GDI e Linux X11 nativo, relay em memória no servidor com governança/auditoria/consentimento, renderização canvas no console e controle adaptativo de fluxo. O modo degradado Wayland por portal XDG, entregue na 0.4.0, foi removido na 0.4.1 após a validação de campo: o uso contínuo da API Screenshot derruba o xdg-desktop-portal-gnome (bug upstream Ubuntu #2125128) — streaming Wayland passa a depender exclusivamente de PipeWire/portal RemoteDesktop.

Na versão 0.5.0, a migração do transporte para **WebRTC/H.264 na perna servidor↔navegador** foi entregue e validada em campo (ADR `0004`): helper nativo Windows em Rust sobre Media Foundation, bitstream H.264 pelo canal WSS autenticado, relay RTP no servidor e decode por hardware no navegador — redução medida de ~30× de banda em conteúdo real (de ~10+ Mbps MJPEG para ~30-50 KiB/s H.264 em 1080p). O codec jpeg-tiles permanece como fallback universal. Permanecem pendentes nesta fundação: controle de mouse/teclado (próxima grande fatia), política unattended, streaming PipeWire em Wayland, multi-monitor e captura por DXGI Desktop Duplication — esta última **deliberadamente adiada para depois das funcionalidades principais do desktop remoto** (decisão de escopo 2026-12-20): a captura GDI atual limita a taxa a ~5-15fps (~70ms/quadro), e o DXGI é incremento independente que não invalida nada do transporte/codec já validados.

**Análise comparativa com DWService (2026-12-20, `docs/decisions/analise-comparativa-dwservice.md`):** estudo do código aberto do concorrente combinado a medições ao vivo na mesma máquina/estímulo quantificou o gap de fluidez e isolou suas causas. O DMC é 20-40× mais eficiente em banda em movimento contínuo (~37-56 KiB/s contra ~0,75-2,5 MiB/s do JPEG por dirty-rects) e a fluidez adversária vem de mecanismos independentes de codec, adotáveis sem abrir mão do H.264: **controle de fluxo fechado por frame** (cliente confirma consumo; produção nunca acumula lag — item prioritário de implementação), **cursor em canal separado a ~50Hz**, **jitter buffer mínimo no player** (interação, não playback), dirty-rects para economia de CPU e pacing por orçamento de consumo — implementando a diretriz de produto "ocioso mínimo, ativo com orçamento". DXGI permanece na decisão de escopo anterior, agora confirmado pela análise como o desbloqueio crítico da taxa de captura quando entrar.


Na versão 0.2.26, uma fatia preparatória da fundação foi implementada sem antecipar o desktop remoto interativo: captura estática, explícita e sob demanda da sessão gráfica ativa em Windows/Linux, mediada pelo servidor com permissão RBAC `desktop`, confirmação do operador, política central de indicação/consentimento local, auditoria e retenção do JPEG somente em memória por até dois minutos. Windows usa helper dentro da sessão interativa e captura GDI da área virtual completa; Linux usa systemd-logind e ferramentas legítimas de X11/Wayland no contexto do usuário. Esta fatia valida protocolo, autorização, consentimento, transporte, privacidade e interface, mas não é streaming contínuo, não controla mouse/teclado, não implementa unattended, não seleciona monitor individual e não substitui os critérios de saída abaixo. A captura Windows foi comprovada em ambiente real. Na versão 0.2.27, a cobertura Linux foi ampliada: captura X11 nativa implementada no próprio binário do agente sem nenhuma dependência de pacotes, sondagem de capacidades de captura sob demanda, seleção de método pelo operador e instalação remota assistida do gnome-screenshot — restrita a administradores, com whitelist de pacote único e auditoria — para viabilizar GNOME/Wayland, plataforma em que o laboratório confirmou bloqueio deliberado de captura silenciosa por terceiros (`AccessDenied` inclusive na interface D-Bus do shell). Wayland/wlroots e KDE seguem cobertos por grim/spectacle quando presentes. A validação operacional de campo da captura X11 nativa e do fluxo de instalação permanece recomendada antes de depender do recurso em produção Linux.

### Critérios de saída

- Sessões Windows/Linux funcionam em laboratório real com qualidade aceitável.
- Consentimento, indicação e encerramento seguem a política configurada.
- Unattended não é presumido por padrão e exige autorização explícita.
- Limitações de Wayland, UAC, desktop seguro e sessões múltiplas estão documentadas.

## 10. Release 0.4.x → 0.5.0 — Controles de sessão remota

**Objetivo executivo:** tornar o desktop remoto adequado a cenários reais de suporte e privacidade.

### Escopo sugerido

| Item | Prioridade | Dependências e observações |
|---|---:|---|
| Bloqueio temporário de input local | R2 | Depende de APIs de plataforma; exige timeout/failsafe, desbloqueio ao encerrar sessão e auditoria. |
| Cortina opaca de privacidade em tela inteira | R2 | Oculta conteúdo local durante manipulação de credenciais/dados sensíveis; não é garantia contra administrador local. |
| Integração alternativa RDP | R2 | Inicialmente por `.rdp`, protocolo registrado ou companion futuro; navegador não executa RDP nativamente. Não deve contornar credenciais/NLA nem incentivar exposição insegura. |

### Critérios de saída da versão 0.5.0

- Controles são oferecidos somente quando a plataforma/sessão informar suporte.
- Input local não permanece bloqueado após queda/encerramento da sessão.
- Cortina de privacidade cobre a tela de forma eficaz contra observação casual onde implementada.
- Ação RDP é auditada e documentada com implicações de rede/segurança.

## 11. Release 0.5.x — Colaboração e monitoramento visual

**Objetivo executivo:** melhorar a comunicação entre técnico e usuário e permitir acompanhamento visual de múltiplos dispositivos sem exigir streaming contínuo de todos.

### Ordem interna recomendada

1. **Chat técnico–usuário** — menor complexidade e validação do canal de comunicação da sessão.
2. **Chamada de áudio** — usa WebRTC/Opus, microfone e indicação/consentimento.
3. **Chamada de vídeo** — somente quando câmera, sessão interativa e permissões permitirem.
4. **Mosaico de telas** — grades 4/9/16/25, dispositivos escolhidos manualmente, atualização periódica configurável.

### Critérios de saída

- Chat não grava histórico além do necessário e possui comportamento de retenção documentado.
- Microfone/câmera nunca são capturados implicitamente e são encerrados com a chamada/sessão.
- Em dispositivos unattended, controles de comunicação ficam ocultos/desabilitados.
- Mosaico informa última atualização/falha por quadro e permite abrir a sessão individual autorizada.

## 12. Release 0.6.x — Estabilização e produção-candidata

**Objetivo executivo:** interromper a adição de grandes frentes funcionais e transformar o conjunto entregue em uma versão sustentável, previsível e candidata a produção.

### Escopo sugerido

- Correção de defeitos críticos e altos encontrados no beta, incluindo regressões de desktop remoto, transferência de arquivos, terminal, licenciamento e atualizações.
- Benchmarks e ajustes de desempenho do agente ocioso, captura/codificação de desktop, transferências, interface com muitos dispositivos e consumo do servidor.
- Revisão de segurança das permissões novas, step-up authentication, auditoria, tokens, sessões, downloads e artefatos sensíveis.
- Testes de upgrade a partir de versões recentes, compatibilidade servidor/agente, rollback/recuperação quando aplicável e restauração de backups.
- Endurecimento de acessibilidade, internacionalização dos fluxos principais, comportamento responsivo e tratamento consistente de erros.
- Documentação operacional final dos fluxos implementados, limitações por plataforma e procedimentos de recuperação.
- Publicação em canal Beta/Internal seguida de release candidate no canal Stable conforme a política de versionamento.

### Critérios de saída

- Não há defeito crítico conhecido sem correção ou decisão formal documentada.
- As principais jornadas de administrador e técnico foram exercitadas em Windows e Linux reais.
- Upgrade, backup/restauração e recuperação de falhas foram testados com evidências.
- Métricas de desempenho estão dentro das metas ou as exceções estão documentadas com plano de correção.
- Documentação, interface e changelog não prometem recursos indisponíveis.

## 13. Trilha paralela do portal comercial

A trilha do portal deve avançar sem esperar o desktop remoto, porque ativação, cobrança e administração comercial são independentes do agente.

| Momento sugerido | Item | Prioridade |
|---|---|---:|
| Imediato/0.1.x | **Concluído em 0.1.44:** monitoramento de capacidade do portal com alertas antecipados de CPU, memória, armazenamento, banco, containers e sinais viáveis | R0 |
| Antes da abertura pública ampla | **Concluído e implantado na 0.2.3:** painel administrativo interno mínimo para contas, instalações, licenças, assinaturas, eventos e revogação auditada, com primeiro operador provisionado na VPS | R0 |
| 0.2.x | Internacionalização estrutural, seleção de idioma pública/na conta e traduções iniciais | R1 |
| Etapa 2 do portal | Métricas comerciais, sinais avançados de abuso, notas de suporte, pesquisa avançada e automações antifraude | R1 |
| Antes de 1.0.0 | KMS/HSM ou esquema criptográfico equivalente, backups em object storage, revisão jurídica/comercial e critérios de produção formal | R0 |

## 14. Release 1.0.0 — Produção formal

A versão `1.0.0` não deve ser apenas uma numeração simbólica. Ela deve representar que o produto está pronto para uso comercial formal em ambientes reais.

### Portas de entrada obrigatórias

- Requisitos críticos de segurança e licenciamento fechados.
- Proteção robusta da chave de licenciamento por KMS/HSM/esquema compatível, conforme decisão final.
- Backups do portal com cópia externa apropriada para produção e restauração testada.
- Painel administrativo interno mínimo operacional.
- Monitoramento de capacidade e saúde do portal com alertas validados.
- Documentação de instalação, operação, recuperação e suporte consistente.
- Compatibilidade servidor/agente e política de atualização validadas.
- Testes de carga, segurança, backup/restauração, upgrade e rollback/recuperação executados.
- Internacionalização estrutural implementada e idiomas iniciais cobrindo os fluxos principais.
- Escopo de desktop remoto incluído ou explicitamente documentado como versão posterior, sem promessa comercial indevida.

## 15. Expansões futuras 1.x+

Não devem competir com as releases anteriores:

- contenção avançada para perda/roubo, integrada a MDM/plataformas legítimas;
- relay/NAT traversal dedicado;
- companion app desktop;
- alta disponibilidade/escalabilidade horizontal;
- gamepad/streaming avançado;
- integrações OIDC/SAML/LDAP;
- automações e IA avançadas;
- recursos mobile mais amplos conforme Android Enterprise/MDM e limitações de iOS/iPadOS;
- agente Windows ARM64, incluindo build, empacotamento MSI, seleção/publicação de artefato, atualização remota e validação de implantação em hardware real. O usuário possui um Microsoft Surface Pro 11 com Windows ARM64 disponível como hardware de compilação/teste quando este item for priorizado;
- guia **Configurações do Dispositivo**, propositalmente posicionada no fim da fila, para ajustes remotos conforme a disponibilidade de cada plataforma — planos de energia, redes Wi-Fi, endereçamento IP/gateway/DNS, data e hora, volume de áudio e outros controles que serão detalhados quando a implementação for planejada. Essa guia também incluirá um **Monitor de Área de Transferência** capaz de exibir conteúdo copiado no dispositivo somente quando compatível e permitido pela plataforma remota, com escopo, consentimento, permissões, retenção e auditoria definidos antes da implementação por se tratar de dado potencialmente sensível.

## 16. Decisões de escopo que devem permanecer explícitas

- Bloqueio de input local, cortina de privacidade e proteção do serviço do agente não são garantias contra administradores locais ou controle físico do dispositivo.
- Bloqueio/desbloqueio básico do dispositivo não deve ser vendido como solução anti-roubo completa.
- Códigos de ativação já gravados apenas como hash não poderão ser exibidos retroativamente.
- O navegador não executa RDP nativamente; a integração inicial deve ser por artefato `.rdp`, protocolo registrado ou companion app futuro.
- A detecção automática de idioma usa preferências do navegador, não o idioma interno do sistema operacional.
- Chat/áudio/vídeo não se aplicam da mesma forma a dispositivos unattended sem usuário local.
- Recursos dependentes de hardware, como GPU/NPU, inventário de periféricos e sensores, devem mostrar “indisponível” quando a plataforma não expuser dados confiáveis.
- O Monitor de Área de Transferência planejado como parte distante da guia Configurações do Dispositivo não deve coletar conteúdo continuamente por padrão: por envolver textos, credenciais ou dados pessoais copiados pelo usuário, sua implementação futura dependerá de disponibilidade legítima da plataforma, política explícita da instalação, permissão granular, indicação/consentimento aplicável, retenção mínima e auditoria.
- O agente Windows ARM64 é expansão futura de plataforma e não deve ser tratado como suporte implícito do agente Windows x64 atual; emulação x64 em Windows ARM64, se utilizável em algum cenário, não substituirá build, pacote, atualização e validação nativos.
