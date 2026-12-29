# ANDUCORE DMC
## Especificação Geral do Produto — Versão 2.5

**Status:** Rascunho para revisão e aprovação<br>
**Nome do produto:** Anducore DMC<br>
**Significado:** DMC — Device Management Center<br>
**Nome interno do projeto:** DMC / Device Management Center<br>
**Site oficial:** www.anducore.com<br>
**Modelo:** Self-hosted / Software proprietário<br>
**Público-alvo principal:** Profissionais de TI, equipes de suporte e administradores de dispositivos empresariais

---

## 1. Nome, marca e objetivo do projeto

### 1.1 Nomenclatura

O nome comercial definitivo do produto é **Anducore DMC**.

- **Anducore** é a marca/nome da empresa.
- **DMC** significa **Device Management Center**.
- Na documentação técnica, arquitetura, código, componentes, APIs, pacotes e demais artefatos internos do projeto, deve ser usado apenas **DMC** ou **Device Management Center**.
- A marca **Anducore** deve aparecer apenas como parte do nome comercial completo **Anducore DMC** e na identidade do site oficial **www.anducore.com**.
- Identificadores técnicos internos não devem incorporar a marca corporativa quando não forem visíveis ao cliente, evitando acoplamento desnecessário entre marca e implementação.

### 1.2 Objetivo

O Anducore DMC é um Device Management Center para gerenciamento e administração remota de dispositivos, permitindo controlar, monitorar, administrar e automatizar computadores e, progressivamente, outros dispositivos por meio de uma interface web centralizada.

O DMC será destinado principalmente a profissionais de TI e empresas, mas poderá ser utilizado por usuários individuais e outros perfis de clientes.

O projeto deverá priorizar:

1. Segurança.
2. Desempenho.
3. Estabilidade.
4. Facilidade de operação.
5. Capacidade de expansão.
6. Experiência de uso.

## 2. Características gerais

- Software proprietário e comercial, sem modelo Open Core.
- Instalação e administração em servidor próprio do cliente (self-hosted).
- Interface de gerenciamento acessível pelo navegador.
- Agente instalado em cada dispositivo administrado.
- Cada servidor será single-tenant: uma instalação atenderá uma única organização/cliente operacional.
- Suporte progressivo a Windows, Linux, macOS, Android e iOS, respeitando as limitações de cada sistema operacional.
- O agente de cada plataforma será nativo ou utilizará componentes nativos apropriados para trabalhar segundo as regras, APIs e mecanismos de segurança do respectivo sistema operacional.
- Nas primeiras versões, a conexão com a internet será obrigatória para ativação, renovação e manutenção das licenças, incluindo a licença gratuita.
- O cliente poderá administrar sua infraestrutura, usuários, dispositivos e dados operacionais em seu próprio servidor.
- A arquitetura deverá permitir administrar desde pequenos ambientes até infraestruturas maiores, com evolução progressiva de escalabilidade.

## 3. Estratégia de desenvolvimento por etapas

O DMC será desenvolvido de forma progressiva. As etapas abaixo representam ordem de implementação e maturidade funcional, não necessariamente versões comerciais finais.

### Etapa 1 — Fundação e administração básica

Objetivo: entregar uma base segura, licenciável e operável.

Escopo previsto:

- Servidor self-hosted para Linux e Windows.
- Criação do administrador inicial no primeiro acesso.
- Interface web administrativa responsiva.
- Autenticação local com MFA.
- Gerenciamento básico de usuários, grupos e permissões.
- Ativação online do servidor e da licença gratuita ou comercial.
- Registro e controle de capacidade de dispositivos.
- Agentes nativos para Windows e Linux.
- Instalação do agente como serviço do sistema operacional.
- Enrollment por código de ativação gerado no servidor.
- Instalação silenciosa do agente por parâmetros de linha de comando ou arquivo de configuração contendo os dados necessários para autorregistro no servidor.
- Instalação remota assistida do agente iniciada pelo servidor, em lote, informando hosts/IPs e credenciais efêmeras com permissão de instalação (Windows via WinRM, Linux via SSH com host key conferida e pinning obrigatório), mantendo a exigência de aprovação manual dos autorregistros; lotes interrompidos por reinicialização do servidor podem ser retomados manualmente nos alvos incertos.
- Autorregistro de instalações silenciosas em grupo temporário de autorização, sem acesso administrativo e sem consumo de licença até aprovação por usuário autorizado.
- Inventário básico de hardware, sistema operacional e rede.
- Listagem de dispositivos administrados, online e offline, além da fila temporária de autorregistros aguardando autorização.
- Terminal remoto interativo para Windows e Linux.
- Execução controlada de comandos e scripts simples.
- Monitoramento básico de CPU, memória, disco, rede e processos.
- Gerenciamento remoto básico de processos.
- Reinicialização e desligamento remoto autorizados.
- Registro de última conexão de cada dispositivo.
- Registro de auditoria das operações administrativas.
- Backup completo e criptografado do servidor.
- Atualização do servidor e dos agentes com pacotes assinados.

Dependência de transição aprovada: antes de iniciar a implementação da Etapa 2, o portal comercial deve implementar o licenciamento pago de dispositivos adicionais, permitindo contratar capacidade além da franquia gratuita e refletir essa capacidade nos tokens de licença emitidos para as instalações.

### Etapa 2 — Operação remota avançada

Objetivo: transformar o DMC em uma ferramenta útil de operação diária de TI.

Escopo previsto:

- Transferência de arquivos entre dois dispositivos que possuam agentes instalados.
- Interface de exploração de arquivos em dois painéis, cada painel representando um dispositivo administrado.
- Upload, download, cópia, movimentação, renomeação e exclusão de arquivos conforme permissões.
- Transferência de arquivos grandes com retomada e verificação de integridade.
- Gerenciamento de serviços do sistema operacional.
- Inventário de software instalado.
- Informações de usuários e sessões.
- Configuração de interfaces de rede como adicionar, remover ou alterar conexões wifi no dispositivo, alterar endereços IP fixados na interface, gateway e DNS.
- Gerenciamento de tarefas agendadas quando suportado pelo sistema operacional.
- Execução de comandos em lote para múltiplos dispositivos.
- Biblioteca de scripts e automações com fluxo de aprovação.
- Agendamento de tarefas administrativas.
- Histórico detalhado de execuções.
- Dashboards operacionais e histórico de métricas.
- Alertas por regras, thresholds, e-mail e webhooks.
- Tags e grupos dinâmicos de dispositivos.
- API administrativa inicial.

### Etapa 3 — Desktop remoto pelo navegador

Objetivo: permitir acesso gráfico remoto a computadores administrados.

Escopo previsto:

- Visualização da tela em tempo real pelo navegador.
- Controle remoto de mouse e teclado quando autorizado.
- Suporte a múltiplos monitores.
- Ajuste de escala/resolução para visualização no navegador.
- Controle de qualidade, taxa de quadros e consumo de banda.
- Uso de aceleração de hardware quando disponível.
- Captura e envio de teclas e combinações dentro das limitações do navegador e do sistema operacional local.
- Mecanismo para envio explícito de teclas especiais, como Windows, Ctrl, Alt, Delete e combinações administrativas, quando o navegador não permitir capturá-las diretamente.
- Transmissão de áudio quando suportada pelo sistema operacional remoto e pelo navegador.
- Indicação visível de sessão remota ativa no dispositivo administrado (indicação visível pode ser desativada pelo usuário nas configurações do agente local).
- Opção de exigir consentimento local antes do controle (configurável no agente local).
- Encerramento local da sessão pelo usuário do dispositivo, quando essa política estiver configurada.

Limitações aceitas:

- Alguns atalhos reservados pelo navegador ou pelo sistema operacional local poderão não ser capturados.
- A reprodução exata da experiência de aplicativos desktop nativos poderá exigir um companion app opcional em etapa futura.
- O suporte a gamepad pelo navegador será investigado e implementado em versão posterior, usando APIs disponíveis no navegador e mecanismos compatíveis no agente; não fará parte da primeira versão.

### Etapa 4 — Expansão para macOS

Objetivo: adicionar suporte a computadores macOS com capacidades apropriadas à plataforma.

Escopo previsto:

- Agente nativo para macOS.
- Inventário, monitoramento, terminal e gerenciamento básico.
- Transferência de arquivos.
- Desktop remoto, sujeito às permissões de captura de tela, acessibilidade e controle exigidas pelo macOS.
- Instalação, atualização e assinatura conforme requisitos de segurança da Apple, incluindo notarização quando aplicável.

### Etapa 5 — Dispositivos móveis e gerenciamento limitado

Objetivo: oferecer o máximo de capacidades permitidas por Android e iOS, sem prometer controle irrestrito que as plataformas não permitem.

#### Android

Poderão ser implementados progressivamente:

- Inventário e informações do dispositivo.
- Status online/offline.
- Métricas permitidas pelo sistema.
- Localização aproximada ou precisa somente quando explicitamente autorizada e juridicamente adequada.
- Ações administrativas disponíveis por Android Enterprise/Device Owner.
- Gerenciamento limitado de aplicativos e políticas em modo corporativo.
- Visualização ou controle remoto somente quando tecnicamente permitido, por exemplo por APIs legítimas de acessibilidade, modo Device Owner ou recursos corporativos.
- Acesso a arquivos limitado pelas regras de armazenamento do Android, usuário do dispositivo pode conceder permissão para todo o armazenamento se for necessário.

#### iOS/iPadOS

Poderão ser implementados progressivamente:

- Inventário e informações permitidas pelo sistema.
- Status e gerenciamento limitado.
- Integração futura com mecanismos de MDM quando aplicável.
- Compartilhamento de tela somente se e quando permitido pelas APIs da plataforma, geralmente com participação do usuário local.
- Não será prometido controle remoto irrestrito, terminal, acesso completo ao sistema de arquivos ou serviço permanente equivalente ao desktop, pois essas capacidades não são disponibilizadas pelo iOS para aplicativos comuns.

### Etapa 6 — Expansões avançadas

Escopo futuro, sem compromisso de inclusão nas primeiras versões:

- Companion app desktop opcional para recursos não suportados adequadamente pelo navegador — antecipado por decisão do mantenedor (2026-12-29) para o item final da release 0.9.x; priorização em `docs/project/roadmap-executivo.md`.
- Melhor suporte a gamepad e streaming interativo.
- Arquitetura opcional de relay/NAT traversal.
- Alta disponibilidade e escalabilidade horizontal avançada.
- Integrações com diretórios corporativos, OIDC, SAML e LDAP.
- Recursos avançados de relatórios e compliance.
- Integrações com ferramentas externas.
- Recursos avançados de inteligência artificial (sob total controle do cliente).
- Integração ou suporte ampliado a MDM mobile.

### Fila planejada de recursos por momento de implementação

A fila abaixo registra recursos aprovados para o planejamento do produto, mas ainda não implementados ou implementados apenas parcialmente. Ela não altera a ordem estrutural das etapas; apenas distribui cada recurso no momento em que ele deve ser construído. “Consolidação da base” significa correção, endurecimento ou melhoria de funcionalidades já existentes e deve ocorrer antes ou em paralelo à conclusão da Etapa 2, sem esperar o desktop remoto. “Etapa 3 inicial” significa junto com a primeira versão estável do desktop remoto; “Etapa 3 avançada” significa depois que visualização, controle, segurança e desempenho básicos estiverem validados.

A priorização executiva por versões-alvo, ordem de releases, dependências e critérios de saída está consolidada em `docs/project/roadmap-executivo.md`. Em caso de divergência de prioridade ou sequência de implementação, o roadmap executivo prevalece sobre esta distribuição conceitual.

#### Consolidação da base operacional

Foram implementados na versão 0.2.0 os itens de perfil/e-mail/alteração e recuperação de senha, downloads locais de agentes, CMD pré-configurado Windows, exibição controlada de códigos novos e arquitetura inicial de internacionalização. Eles permanecem registrados aqui como requisitos de produto; a cobertura de traduções e a evolução para inglês como fonte/fallback integral continuam progressivas.

| Recurso | Planejamento de produto |
|---|---|
| Exibição controlada de códigos de ativação válidos | Permitir recuperar códigos ainda válidos e com usos restantes, com controle de permissão, confirmação/step-up e auditoria; códigos antigos que existam apenas como hash não poderão ser recuperados retroativamente. |
| Download de agentes pela interface local do servidor DMC | Disponibilizar os instaladores/pacotes de agente já distribuídos ou embutidos pelo servidor, sem exigir acesso ao portal comercial para a operação diária. |
| Script CMD pré-configurado de instalação Windows | Permitir baixar um CMD associado ao servidor e a um novo código de ativação controlado; o arquivo baixa o MSI do próprio servidor, valida SHA-256 e executa instalação silenciosa. O download deve ser auditado e tratado como material sensível. |
| Perfil do usuário local | Criar área para o usuário editar seus dados básicos e preferências. |
| Alteração de senha pelo perfil | Permitir alteração da própria senha com validação da senha atual e invalidação/renovação controlada de sessões conforme política de segurança. |
| E-mail no perfil local | Permitir cadastrar e atualizar e-mail para recuperação de conta e, futuramente, alertas do servidor. |
| Recuperação de senha na tela de login do servidor DMC | Implementar fluxo seguro quando houver e-mail cadastrado e SMTP confiável configurado; sem SMTP, a interface deve orientar recuperação administrativa/operacional sem simular envio. |
| Internacionalização estrutural | Introduzir cedo a arquitetura de strings externalizadas, seleção e persistência de idioma para evitar retrabalho; cobertura de traduções será ampliada progressivamente. |

#### Etapa 2 — operação remota avançada

| Recurso | Planejamento de produto |
|---|---|
| Árvore hierárquica de pastas no Explorador de arquivos | No lado esquerdo de cada painel, exibir árvore expansível com indentação de subpastas; no lado direito, exibir somente arquivos da pasta selecionada. |
| Exclusão recursiva confirmada | Ao excluir pasta não vazia, exigir confirmação explícita informando que todo o conteúdo será removido; somente então executar exclusão recursiva auditada. |
| Seleção múltipla de arquivos | Permitir seleção individual múltipla com Ctrl e seleção por intervalo com Shift para copiar ou excluir arquivos. |
| Análise visual de uso de disco | Criar visualização sob demanda do que ocupa espaço nas unidades, com gráficos hierárquicos/treemap semelhantes em finalidade a WinDirStat ou WizTree, quando o sistema remoto permitir. |
| Métricas de GPU, memória de GPU e NPU | Acrescentar utilização de GPU, memória de GPU e NPU quando disponíveis e acessíveis pelas APIs do sistema/hardware. |
| Teste de velocidade de internet | Suspenso por decisão de produto em 2026-12-15 por não ser necessário à ferramenta neste momento. Se for reativado futuramente, deve ser um teste sob demanda, explícito e controlado, medindo download/upload/latência do dispositivo remoto com endpoints configuráveis e documentados. |
| Teste de velocidade dispositivo–servidor DMC | Criar teste sob demanda da largura de banda e latência entre agente e servidor, útil para diagnosticar terminal, arquivos e desktop remoto. |
| Usuários logados no Monitor de recursos | Exibir usuário atualmente logado e demais sessões existentes, inclusive sessões desconectadas, quando o sistema operacional fornecer essa informação. |
| Tempo ligado e último boot no Monitor de recursos | Exibir há quanto tempo o dispositivo está ligado (uptime) e/ou a data e hora em que ele foi ligado pela última vez, quando o sistema operacional expuser essa informação. |
| Tipo de armazenamento por dispositivo | No Monitor de recursos, identificar para cada dispositivo de armazenamento de dados o tipo de mídia/tecnologia — disco rígido (HDD), SSD, NVMe, eMMC ou outro — quando o sistema operacional expuser essa informação. |
| Telas conectadas no Monitor de recursos | Exibir para cada tela/monitor conectado a resolução e a taxa de atualização padrão configurada, quando o sistema operacional expuser essa informação. |
| Último usuário logado na lista de dispositivos | Incluir coluna com o último usuário conhecido que fez login no sistema, quando essa informação estiver disponível no inventário. |
| Gerenciamento de programas de inicialização | Implementação inicial na 0.2.16 para listar, habilitar e desabilitar reversivelmente entradas cobertas em Windows/Linux, com escopo/origem e auditoria. Incluir, remover permanentemente e ampliar mecanismos — tarefas agendadas, pastas Startup, units systemd e equivalentes — permanecem planejados conforme segurança e permissões de cada plataforma. |
| Visualização de eventos do sistema | Implementação inicial na 0.2.18 para Windows/Linux: consulta sob demanda do Event Viewer/journald com filtros, limites de volume, acesso administrativo auditado e retenção curta em memória. macOS, streaming/histórico e permissão granular separada permanecem planejados. |
| Inventário ampliado de hardware interno e externo | Identificar componentes integrados e periféricos conectados, incluindo USB e demais barramentos quando expostos pelo sistema operacional. |
| Anotações do dispositivo | Criar módulo de anotações persistido no servidor DMC, sem interação com o agente, para que técnicos registrem informações operacionais úteis ao compartilhar a administração do dispositivo. |
| Bloqueio/desbloqueio remoto do uso do dispositivo | Implementação inicial na 0.2.19 para bloqueio de sessões gráficas em Windows/Linux e desbloqueio sinalizado pelo logind no Linux, sempre por ação administrativa confirmada e auditada. No Windows, o desbloqueio permanece local porque não há mecanismo legítimo equivalente sem credenciais. O recurso não promete desbloquear credenciais, contenção contínua nem proteção anti-roubo equivalente a MDM; casos de perda/roubo exigirão evolução futura mais robusta. |

#### Etapa 3 inicial — controles necessários do desktop remoto

| Recurso | Planejamento de produto |
|---|---|
| Modo de acesso unattended | Antes da primeira liberação estável do desktop remoto, definir política explícita por dispositivo/grupo para computadores sem usuário local, como painéis, quiosques e telas industriais, com autorização forte, auditoria e indicação/configuração apropriadas. |
| Opção de conexão via RDP | Quando o dispositivo remoto suportar RDP, oferecer integração para iniciar esse tipo de conexão como alternativa ao desktop remoto WebRTC, sem contornar autenticação, autorização e auditoria do DMC. Quando viável, o RDP pode ser o método de conexão alternativo tanto para sessões já existentes quanto para novas sessões criadas em sistemas multissessão. |
| Mensagem fixa de privacidade em tela inteira | Permitir exibir no dispositivo remoto uma cortina/opacidade de privacidade em tela inteira com aviso persistente de que ele está sendo controlado, ocultando o conteúdo local enquanto o técnico manipula dados sensíveis ou credenciais; será implementado somente onde houver suporte e sem tratá-lo como garantia contra um administrador local. |
| Seleção de monitor e modo de todos os monitores | Implementado para o desktop remoto Windows na versão 0.7.8: antes da sessão, o operador pode escolher o monitor primário, um monitor individual ou todos os monitores; a geometria preserva posição virtual, coordenadas negativas, resolução e escala/DPI, e a seleção fica fixa durante a sessão para não misturar espaços de coordenadas. Para Linux e futuros pipelines, a mesma exigência permanece: seleção individual/todos os monitores somente com mapeamento correto e validado de coordenadas, escala/DPI e geometria. |
| Modo somente visualização | Manter sempre disponível um modo explícito de visualização sem transmissão de mouse/teclado, eliminando risco de interação acidental. Quando o controle completo for liberado, a sessão deve iniciar preferencialmente em visualização até que o operador habilite o controle, e as permissões futuras deverão separar visualizar de controlar. |
| Fidelidade dos botões principais do mouse | Por padrão, cliques no desktop remoto devem representar a ação lógica do mouse do computador onde o navegador está sendo executado — primária/secundária conforme a configuração destro/canhoto desse computador — e não a configuração de inversão de botões existente no computador remoto. A implementação precisa compensar a inversão remota ao injetar input quando a plataforma permitir. |

#### Etapa 3 avançada — sessão remota, comunicação e monitoramento visual

| Recurso | Planejamento de produto |
|---|---|
| Seleção de sessão em dispositivos multissessão | Logo após a conclusão do controle completo, evoluir o desktop remoto para enumerar sessões gráficas simultâneas quando o sistema operacional permitir — com Windows Terminal Server/RDS como cenário prioritário — e oferecer caixa de seleção para escolher qual sessão será visualizada/controlada. Enquanto esse suporte não existir, a interface deve identificar claramente a sessão única suportada e declarar a limitação. |
| Criação de nova sessão em dispositivos multissessão | Em sistemas que permitem múltiplas sessões simultâneas, oferecer na tela de controle remoto a opção de criar uma nova sessão para se conectar, além da opção de se conectar a uma sessão já existente. A criação deve usar somente mecanismos legítimos da plataforma e seguir as mesmas regras de autorização, indicação e auditoria da seleção de sessão existente. |
| Bloqueio de entrada local pelo técnico | Na primeira evolução posterior ao controle completo, permitir bloquear temporariamente o input do usuário no dispositivo controlado em situações críticas, somente onde a plataforma oferecer mecanismo legítimo, sempre com aviso, timeout/failsafe, desbloqueio ao encerrar a sessão e auditoria. |
| Áudio do sistema remoto | Após a estabilização do controle, oferecer opção para ouvir o áudio reproduzido pelo próprio dispositivo controlado, usando WebRTC/Opus quando viável. Esse recurso é distinto da chamada de voz técnico–usuário, não deve capturar microfone implicitamente e depende de APIs/permissões da plataforma. |
| Tela cheia com teclas especiais | Após o controle completo, ampliar o modo de tela cheia para capturar e encaminhar teclas/combinações especiais ao dispositivo remoto usando Keyboard Lock/Fullscreen API quando o navegador e o sistema operacional local permitirem. Combinações reservadas que não puderem ser capturadas continuarão exigindo botões explícitos na interface; Ctrl+Alt+Del e atalhos protegidos do sistema local não são garantidos pelo navegador. |
| Chat técnico–usuário | Depois dos controles avançados imediatos da sessão remota e da migração assistida entre servidores, adicionar chat textual entre a interface do técnico e o usuário da sessão remota. |
| Chamada de áudio técnico–usuário | Em incremento posterior ao chat, adicionar chamada de voz usando a infraestrutura WebRTC, com consentimento/indicação claros e controles de privacidade. |
| Chamada de vídeo técnico–usuário | Depois do áudio, adicionar vídeo bidirecional quando câmera, permissões de sistema e sessão do usuário permitirem; não depender de captura de câmera por serviço em segundo plano. |
| Mosaico de telas | Na mesma frente posterior de colaboração/monitoramento visual, oferecer grade quadrada de 4, 9, 16 ou 25 miniaturas com dispositivos escolhidos pelo operador, usando capturas/atualizações periódicas configuráveis em vez de exigir streaming em tempo real de todos os dispositivos. |

#### Portal comercial — trilha paralela de operação

| Recurso | Planejamento de produto |
|---|---|
| Monitoramento de capacidade do portal | Ampliar o monitoramento operacional já existente para acompanhar CPU, memória, armazenamento, banco, containers e demais sinais viáveis, com alertas por e-mail antes de valores críticos para permitir expansão planejada. |
| Administração interna Anducore | Implementar interface administrativa separada para analisar contas comerciais, instalações, licenças, assinaturas e sinais de abuso, incluindo revogação de licenças com MFA, motivo e auditoria. O mínimo operacional deve existir antes da abertura pública ampla; análises avançadas podem evoluir na Etapa 2 do portal. |
| Internacionalização do portal | Aplicar o mesmo modelo estrutural multi-idioma ao portal público e à área autenticada, com preferência persistente no perfil e seleção também na área pública. |
| EULA da fase Beta e aceite versionado | Criar contrato de licença de uso da fase Beta com revisão jurídica, publicação online versionada e vínculo entre versão do contrato e versão do produto. O instalador/atualizador do servidor deve exigir manifestação de ciência/aceite conforme o fluxo de cada plataforma; uma nova versão coordenada do sistema será publicada sempre que o contrato for criado ou alterado. Este item é trilha paralela de produto/licenciamento e deve ocorrer antes de qualquer ampliação do beta externo. |
| Bug Report / Feature Request no portal | Criar formulário simples e orientado para clientes reportarem defeitos ou solicitarem recursos, enviando o conteúdo para `support@anducore.com` com o tipo claramente identificado no assunto. O formulário deve orientar versões, plataforma, passos, evidências e anexos úteis, além de avisar que dados de contato são opcionais. Ideal durante o beta e independente do desktop remoto. |
| Backup completo manual pelo painel interno | Permitir que operador interno autorizado dispare sob demanda o mesmo backup completo/criptografado do portal, além da rotina automatizada e da cópia diária enviada por e-mail, com confirmação, step-up, status, concorrência controlada e auditoria. Ideal como melhor operacional da trilha paralela do portal. |
| Chaves promocionais de ativação | Permitir à administração interna gerar chaves promocionais de licenciamento com tipo de capacidade, quantidade, validade e escopo controlados. O resgate deve ocorrer na conta comercial do cliente — não diretamente no servidor DMC — porque a conta é o ponto correto de vínculo, escolha da instalação, auditoria e antifraude; o servidor receberá a capacidade na próxima emissão/renovação do token. |

#### Expansões futuras

| Recurso | Planejamento de produto |
|---|---|
| Contenção avançada para perda/roubo | Evoluir além do bloqueio básico da Etapa 2 para integrações com MDM, políticas corporativas, mecanismos de plataforma ou recuperação/reativação mais robustos, sempre dentro das APIs legítimas de cada sistema. |
| Agente Windows ARM64 | Criar suporte nativo futuro a computadores Windows ARM64, incluindo build, MSI, catálogo/atualização remota e validação de instalação. O usuário possui um Microsoft Surface Pro 11 com Windows ARM64 disponível para compilação/teste quando este item for priorizado. Emulação do agente x64, se possível, não substitui o suporte nativo validado. |
| Guia Configurações do Dispositivo | Criar, no fim da fila planejada, uma guia na área do dispositivo para ajustar configurações conforme a disponibilidade de cada plataforma: planos de energia, redes Wi-Fi, endereços IP/gateway/DNS, data e hora, volume de áudio e outros recursos que serão detalhados no momento de implementação. Capacidades individuais podem surgir antes em módulos próprios, mas a guia unificada permanece expansão futura de baixa prioridade. |
| Monitor de Área de Transferência | Como parte da futura guia Configurações do Dispositivo, exibir conteúdo copiado para a área de transferência do dispositivo somente quando a plataforma remota for compatível e permitir esse acesso. Por poder envolver senhas, dados pessoais ou conteúdo confidencial, o recurso dependerá de política explícita, permissão granular, consentimento/indicação aplicáveis, retenção mínima e auditoria; não deve ser coleta contínua implícita. |

## 4. Interface de gerenciamento

A interface web deverá ser moderna, responsiva e acessível, centralizando as funcionalidades do DMC.

Deverá oferecer progressivamente:

- Painel geral com dispositivos administrados.
- Indicação de dispositivos online, offline e com problemas.
- Informações de hardware, sistema operacional e rede.
- Organização de dispositivos por grupos e tags.
- Pesquisa, filtros e visualizações salvas.
- Acesso às ferramentas de administração.
- Gerenciamento de usuários, grupos, papéis e permissões.
- Gerenciamento dos dispositivos registrados.
- Organização dos dispositivos por grupos (por padrão dispositivos aprovados entram no grupo DEFAULT se não for especificado diferente pelo usuário).
- Grupo/fila temporária de dispositivos aguardando autorização, com ações para aprová-los como dispositivos administrados ou removê-los/rejeitá-los.
- Histórico de atividades, sessões e operações.
- Dashboards e alertas.
- Configurações gerais do DMC.
- Configuração e estado das licenças.
- Multi-idioma, com inglês como idioma base e suporte inicial planejado para português, espanhol e italiano; outros idiomas poderão ser adicionados progressivamente. A interface deve detectar inicialmente o idioma preferido exposto pelo navegador (`Accept-Language`), usar inglês quando não houver tradução disponível e permitir escolha manual persistente no perfil do usuário; essa detecção é uma aproximação, pois o navegador não expõe de forma confiável o idioma completo do sistema operacional.

Modelo de operação de dispositivos aprovado para a interface:

- A lista de dispositivos deve permitir ordenação por qualquer coluna de dados exibida; a ordenação padrão é por nome.
- Ao acessar um dispositivo, o console deve abrir uma nova guia do navegador dedicada àquele dispositivo, permitindo administrar vários dispositivos simultaneamente sem depender de uma única página do console.
- A área dedicada do dispositivo deve ter uma barra superior com o nome do dispositivo e botões de recursos remotos, uma faixa de guias internas abertas e a área principal onde o recurso ativo é exibido.
- Monitor de recursos, terminal remoto, explorador de arquivos, controle remoto completo e futuros controles por dispositivo devem ser acionados nessa mesma área. Cada recurso aberto vira uma guia interna com nome/ícone e botão de fechar; clicar novamente no botão de um recurso já aberto somente ativa a guia existente.
- O operador poderá alternar entre guias internas sem interromper as demais sessões/recursos. Ao abrir um dispositivo, o Monitor de recursos será iniciado como guia padrão.
- Todos os diálogos de confirmação, erro, aviso e entrada simples devem usar componentes personalizados da interface web, não popups nativos do navegador, preservando acessibilidade, foco de teclado e consistência com o tema.
- A Visão Geral deve permitir navegar para a lista de dispositivos já filtrada pelos cartões de status quando o cartão representar um recorte específico, como online ou aguardando autorização.
- A lista de dispositivos deve distinguir online/offline com contraste suficiente em ambos os temas, preferencialmente usando indicadores tipo pill com fundo apropriado e não apenas texto colorido.
- A interface deve oferecer área de perfil para dados básicos, senha, e-mail e preferências de idioma/tema do usuário local.
- A interface deve oferecer downloads operacionais de agentes e artefatos auxiliares de instalação gerados pelo servidor, restritos a usuários autorizados.
- A área do dispositivo deve incluir um módulo de anotações persistido no servidor, visível conforme permissões, sem executar qualquer ação no dispositivo remoto.
- Em expansão futura de baixa prioridade, a área do dispositivo poderá incluir a guia **Configurações do Dispositivo** para ajustes suportados pela plataforma — energia, rede, endereçamento IP, data/hora, áudio e demais controles detalhados posteriormente — incluindo o Monitor de Área de Transferência somente sob disponibilidade legítima, política explícita, consentimento/indicação aplicáveis, retenção mínima e auditoria.

## 5. Acesso remoto

O acesso remoto gráfico será implementado na Etapa 3 inicialmente para computadores desktop suportados.

Objetivos:

- Baixa latência.
- Qualidade adaptativa.
- Controle seguro de mouse e teclado.
- Suporte a múltiplos monitores.
- Escalonamento de vídeo.
- Transmissão eficiente em redes com qualidade variável.
- Uso de aceleração de hardware quando disponível.
- Controle explícito de permissões e consentimento.
- Política de acesso unattended para dispositivos sem usuário local, configurável por dispositivo/grupo e auditável.
- Opção de bloquear temporariamente a entrada local quando suportada, com aviso e mecanismo de segurança para não deixar o usuário ou técnico presos em uma sessão inválida.
- Opção de cortina de privacidade em tela inteira com mensagem persistente informando que o dispositivo está sendo controlado remotamente, ocultando o conteúdo local em cenários de manipulação de dados sensíveis ou credenciais, quando suportada.
- Opção de utilizar RDP como caminho alternativo em sistemas compatíveis, sem transformar o DMC em bypass das credenciais e políticas do sistema remoto.
- Comunicação progressiva entre técnico e usuário local: primeiro chat textual, depois chamada de áudio e, por fim, chamada de vídeo, sempre com consentimento, indicação de uso e controles de encerramento.
- Visualização em mosaico de 4, 9, 16 ou 25 telas escolhidas pelo operador, com atualização periódica configurável e foco em monitoramento de dispositivos sem usuário, não em controle simultâneo em tempo real.

Não será garantido suporte a atalhos reservados do navegador ou do sistema operacional local. Para esses casos, a interface poderá oferecer botões ou comandos explícitos para enviar a combinação desejada ao dispositivo remoto. Recursos de bloqueio de input, sobreposição de tela, RDP, chat e chamadas dependerão das APIs e permissões de cada plataforma e não devem ser prometidos onde o sistema operacional não os suportar.

Implementação preparatória da versão 0.2.26: a área de trabalho dedicada do dispositivo passa a oferecer **Área de trabalho remota** como captura estática sob demanda, não como controle remoto completo. Cada captura exige ação explícita e confirmação do operador, permissão granular `desktop`, agente Windows/Linux 0.2.26 ou superior e segue a política central de indicação/consentimento local. A interface avisa que documentos, credenciais visíveis e notificações podem aparecer; o resultado JPEG fica somente em memória do servidor por poucos minutos e não é gravado em banco/disco, embora o operador possa decidir conscientemente baixar uma cópia local. Nesta etapa não há streaming contínuo, mouse/teclado, seleção individual de monitor, política unattended específica nem captura universal garantida em Wayland; falhas de sessão bloqueada, desktop seguro, ausência de sessão ou ferramenta gráfica incompatível devem ser explícitas. Desde a versão 0.2.27, sessões Linux X11 são capturadas nativamente pelo próprio agente sem dependências de pacotes, o painel sonda/exibe os mecanismos disponíveis e permite escolher o método, e administradores podem instalar remotamente o gnome-screenshot em distribuições apt — com whitelist de pacote único, verificação e auditoria — para viabilizar GNOME/Wayland dentro das regras legítimas da plataforma.

## 6. Gerenciamento de arquivos

A transferência de arquivos será feita entre dispositivos que possuam agentes instalados e estejam cadastrados no servidor.

Funcionalidades desejadas:

- Explorador de arquivos acessado como recurso de cada dispositivo administrado, não como uma página global solta do console.
- Painel duplo representando dois dispositivos administrados: ao abrir o recurso, um painel inicia no dispositivo acessado e o outro aguarda a escolha do segundo dispositivo.
- Cada painel deve ter uma árvore hierárquica de pastas à esquerda, com expansão e indentação de subpastas, e somente os arquivos da pasta selecionada à direita, em modelo próximo aos gerenciadores de arquivos desktop.
- Navegação por diretórios conforme permissões do usuário e do agente.
- Transferência de arquivos e pastas entre os dois dispositivos, inclusive arrastando itens de um painel para o outro.
- Criação, exclusão, renomeação e movimentação; exclusão de pastas não vazias deve exigir confirmação explícita antes da remoção recursiva.
- Visualização de propriedades.
- Transferência de arquivos grandes.
- Retomada após interrupção.
- Verificação de integridade.
- Fila de transferências e acompanhamento de progresso.
- Seleção múltipla de arquivos com Ctrl para itens individuais e Shift para intervalos, aplicável a cópia e exclusão.

Se o usuário quiser transferir arquivos entre seu computador local e um computador remoto, poderá instalar e cadastrar o agente também no computador local. Essa abordagem elimina a necessidade de o navegador acessar livremente o sistema de arquivos local, o que não é permitido por motivos de segurança. Depois de aprovado como dispositivo administrado, esse computador local também consumirá capacidade enquanto permanecer cadastrado; o administrador poderá removê-lo quando não precisar mais dele.

Se futuramente existir um companion app usado apenas como console do operador, ele não será automaticamente considerado um dispositivo administrado e não deverá consumir licença por si só. Caso o computador também execute um agente cadastrado para ser administrado ou usado como endpoint de transferência, aí sim contará como dispositivo conforme a política de licenciamento.

## 7. Terminal remoto

O sistema deverá disponibilizar terminal remoto para plataformas que suportem esse recurso.

Deverá suportar:

- Windows PowerShell.
- Windows CMD.
- Bash e outros shells compatíveis no Linux.
- macOS shell quando o agente macOS for implementado.
- Execução interativa de comandos.
- Execução de scripts autorizados.
- Retorno de saída em tempo real.
- Controle de permissões para operações administrativas.
- Registro de auditoria.

Quando aplicável, deverão ser utilizados mecanismos nativos de terminal, como Windows Pseudo Console (ConPTY) ou pseudo-terminais equivalentes em sistemas Unix-like.

Implementação inicial da versão 0.2.24: terminal interativo e execução de comandos passaram a ter permissões independentes na matriz RBAC por papel, grupo de dispositivos e computador individual. Nas configurações do servidor, o administrador pode manter acesso unattended sem aviso, indicar localmente sem bloquear ou exigir consentimento de um usuário presente na sessão gráfica antes da operação. O modo de consentimento falha fechada quando não há resposta, sessão gráfica ou mecanismo local compatível; o conteúdo do comando não é exibido no aviso porque pode conter segredos. Desde a versão 0.2.26, a captura estática da área de trabalho usa a mesma política central de indicação/consentimento e a permissão independente `desktop`; quando o desktop remoto interativo for implementado, a política poderá ser separada e ampliada com encerramento local, timeout de sessão e modo unattended explícito.

Desde a versão 0.8.4, a política de consentimento resolve em três níveis — global do servidor, grupo de dispositivos e exceção individual do dispositivo — com precedência dispositivo > grupo > global, e a indicação local passou a ser o padrão de fábrica: o administrador precisa optar explicitamente pelo modo sem aviso. Nesse modo, a sessão de visualização da área de trabalho não exibe nenhuma indicação persistente no dispositivo (agente 0.8.4 ou superior), e o operador continua exigindo a permissão `unattended`.

## 8. Monitoramento de dispositivos

O DMC deverá coletar e apresentar informações de funcionamento dos dispositivos, com baixo impacto de desempenho.

Indicadores desejados:

- Processador (CPU).
- Memória RAM.
- GPU, memória de GPU e NPU, quando disponíveis.
- Armazenamento e uso de disco.
- Temperaturas, quando disponíveis.
- Consumo e tráfego de rede.
- Processos em execução.
- Serviços do sistema operacional.
- Tempo de atividade (uptime) e data/hora do último boot.
- Tipo de armazenamento de cada dispositivo de dados (disco rígido, SSD, NVMe, eMMC etc.), quando disponível.
- Telas conectadas, com resolução e taxa de atualização padrão de cada uma, quando disponíveis.
- Estado geral do dispositivo.
- Endereços IPv4 e IPv6 associados a cada interface de rede.
- Usuários logados e sessões desconectadas, quando disponíveis.
- Testes sob demanda de velocidade/latência entre o dispositivo e a internet e entre o dispositivo e o servidor DMC.

As versões iniciais poderão oferecer monitoramento básico. Histórico longo, dashboards avançados, alertas, retenção configurável e integrações de observabilidade serão implementados progressivamente.

## 9. Administração do sistema operacional

O DMC deverá oferecer, conforme suporte de cada sistema operacional:

- Visualização e gerenciamento de processos.
- Gerenciamento de serviços.
- Informações de hardware.
- Inventário de programas instalados.
- Informações sobre usuários e sessões.
- Verificação de atualizações do sistema.
- Reinicialização e desligamento remoto.
- Execução de operações administrativas autorizadas.
- Controle de tarefas agendadas e serviços em segundo plano.
- Gerenciamento de programas que iniciam com o sistema operacional ou com a sessão do usuário.
- Visualização filtrada de eventos do sistema, como Event Viewer no Windows e journald/logs equivalentes em outras plataformas.
- Inventário ampliado de hardware interno e dispositivos externos conectados.
- Bloqueio/desbloqueio remoto do uso do dispositivo dentro dos mecanismos legítimos e reversíveis suportados pela plataforma.

Ações sensíveis deverão exigir permissões específicas e ser registradas em auditoria.

## 10. Automação

O DMC permitirá criar e executar tarefas administrativas automatizadas.

Funcionalidades desejadas:

- Execução de scripts.
- Execução de comandos em vários computadores.
- Agendamento de tarefas.
- Rotinas automatizadas.
- Execução baseada em condições.
- Histórico e resultados das execuções.
- Biblioteca de automações reutilizáveis.
- Fluxo de aprovação para scripts sensíveis.
- Controle de timeout, concorrência, repetição e falhas.
- Uso seguro de credenciais e segredos quando necessário.

O modelo detalhado de segurança e execução de automações está definido em `docs/technical/especificacao-tecnica.md`.

## 11. Inteligência artificial

A integração com inteligência artificial será opcional e deverá respeitar a natureza self-hosted e a privacidade do cliente.

Aplicações futuras:

- Diagnóstico de problemas.
- Análise de logs.
- Identificação de anomalias.
- Investigação de consumo excessivo de recursos.
- Sugestões de correção.
- Geração e interpretação de scripts.
- Assistência à administração dos computadores.

Requisitos:

- Provedores externos de IA deverão ser desabilitados por padrão.
- O envio de dados a serviços externos exigirá consentimento explícito do administrador.
- Sempre que possível, dados sensíveis deverão ser omitidos ou mascarados.
- Comandos sugeridos por IA não poderão ser executados automaticamente sem validação e permissões adequadas.
- Modelos locais poderão ser suportados futuramente conforme a infraestrutura do cliente.

## 12. Agentes

### 12.1 Diretrizes gerais

Cada agente deverá ser nativo ou utilizar componentes nativos apropriados ao sistema operacional, respeitando suas APIs, requisitos de segurança, modelo de serviços e restrições de plataforma.

Características:

- Executável ou pacote de instalação específico para a plataforma.
- Instalação como serviço ou componente apropriado do sistema operacional.
- Inicialização automática quando permitido pelo sistema.
- Comunicação persistente ou reconectável com o servidor.
- Reconexão automática após interrupções.
- Baixo consumo de CPU, memória, disco e rede quando ocioso.
- Atualização remota segura e assinada.
- Ativação e desativação de funcionalidades conforme permissões e capacidades da plataforma.
- Arquitetura modular para incorporação de novos recursos.
- Configuração e permissões do serviço devem impedir, dentro do razoável, que usuários não administradores interrompam, removam ou alterem o agente; essa proteção não elimina a capacidade técnica de um administrador local.

### 12.2 Privilégios e elevação controlada

O agente não deverá operar indiscriminadamente com “permissões máximas”. Ele deverá seguir o princípio do privilégio mínimo, combinado com elevação controlada.

Isso significa:

- O processo principal deverá executar apenas com os privilégios necessários para sua função.
- Operações administrativas deverão ser executadas por componentes separados, controlados e auditáveis.
- A elevação de privilégios deverá ser explícita e baseada em autorização do servidor e do sistema operacional.
- O administrador autorizado ainda poderá executar qualquer ação legítima desejada quando necessário, desde que possua permissão no DMC e que o sistema operacional permita a operação.
- Operações sensíveis deverão ser registradas em auditoria.
- Sempre que possível, o agente deverá separar componentes de sistema, sessão interativa do usuário, captura de tela, entrada remota e atualização.

### 12.3 Agentes desktop

Plataformas-alvo progressivas:

- Windows.
- Linux.
- macOS em etapa posterior.

Os agentes desktop deverão permitir as capacidades mais amplas do DMC, dentro das restrições de cada sistema operacional.

### 12.4 Agentes mobile

Os aplicativos/agentes mobile serão adaptados às restrições de Android e iOS.

Não será requisito oferecer no mobile recursos que a plataforma não permita, como:

- terminal irrestrito;
- acesso completo ao sistema de arquivos;
- execução permanente em segundo plano equivalente a desktop;
- controle remoto completo sem participação do usuário;
- gerenciamento irrestrito do sistema operacional.

Quando um recurso não for suportado, deverá ser oferecida alternativa legítima da plataforma, como Android Enterprise, MDM, permissões específicas, compartilhamento iniciado pelo usuário ou simplesmente omissão controlada da funcionalidade.

## 13. Servidor e infraestrutura

O DMC será instalado em infraestrutura própria do cliente.

Características:

- Servidor single-tenant.
- Instalação inicial em Linux e Windows.
- Interface web servida pelo próprio servidor ou por reverse proxy controlado pelo cliente.
- Banco de dados centralizado.
- Suporte inicial a banco embutido para instalações pequenas e opção planejada de banco externo para ambientes maiores.
- API para comunicação com interface web, agentes e integrações futuras.
- Gerenciamento de conexões de agentes.
- Configuração de domínio e HTTPS.
- Backup e restauração completos e criptografados.
- Atualizações controladas e assinadas.
- Integração futura com provedores externos de autenticação.
- API para integração com outros sistemas.
- Criação segura do primeiro usuário administrador no setup inicial.

Na primeira versão não será implementada uma arquitetura separada de relay ou NAT traversal. Os agentes deverão conseguir alcançar o servidor diretamente pela rede do cliente, por VPN ou por publicação segura do endpoint HTTPS do servidor. Uma arquitetura de relay poderá ser reavaliada futuramente.

## 14. Comunicação e conectividade

A comunicação entre navegador, servidor e agentes deverá ser eficiente, segura e confiável.

Requisitos:

- Comunicação criptografada.
- Conexões persistentes quando necessárias.
- Recuperação automática de conexões interrompidas.
- Transferência eficiente de dados.
- Adaptação a diferentes condições de rede.
- Compatibilidade com ambientes protegidos por firewall, desde que o servidor seja alcançável pelos agentes.
- Uso de portas e protocolos documentados.
- Suporte a reverse proxy e terminação TLS controlada pelo cliente.

## 15. Segurança

A segurança é requisito fundamental de todos os componentes.

Requisitos principais:

- Autenticação segura.
- Suporte a MFA.
- Identidade criptográfica individual dos dispositivos.
- Enrollment por código de ativação de uso único ou uso controlado.
- Controle granular de permissões.
- Criptografia das comunicações.
- Criptografia de backups.
- Registro de operações administrativas.
- Revogação de dispositivos, sessões e credenciais.
- Atualizações assinadas digitalmente.
- Proteção contra execução não autorizada de comandos.
- Controle e registro de sessões remotas.
- Indicação de sessão remota ativa quando aplicável.
- Auditoria de atividades.
- Proteção contra servidores clonados e licenças duplicadas, dentro dos limites técnicos de software self-hosted.

A especificação completa de segurança está em `docs/technical/especificacao-tecnica.md`.

## 16. Usuários, grupos e permissões

O DMC deverá suportar usuários locais, grupos e papéis com permissões granulares.

Perfis iniciais previstos:

- Proprietário da instalação.
- Administrador.
- Técnico de suporte.
- Operador.
- Visualizador.

Deverão existir permissões por usuário, grupo de usuários, grupo de dispositivos e ação administrativa. A aprovação ou rejeição de dispositivos pendentes será uma permissão administrativa específica, atribuída apenas a usuários autorizados. Papéis customizados poderão ser implementados progressivamente.

Como cada servidor será single-tenant, não haverá necessidade de isolamento multi-organização dentro da mesma instalação. O isolamento será garantido pelo fato de cada cliente executar seu próprio servidor.

Implementação inicial das versões 0.2.20/0.2.21 e expansões das versões 0.2.24/0.2.26: já existem grupos manuais de dispositivos com associação many-to-many, administração restrita a administradores, exibição/filtro na lista de dispositivos e auditoria. Desde a versão 0.2.21, esses grupos também são escopo de exceções de acesso ao módulo de arquivos por usuário/técnico, junto com exceções por dispositivo individual e a política base por papel; a precedência é individual > grupo > papel. Desde a versão 0.2.24, a mesma precedência cobre terminal remoto e execução de comandos como permissões independentes; desde a 0.2.26 também cobre visualização estática da área de trabalho pela permissão `desktop`, com exceções `deny`/`allow` por usuário e concessão base por dispositivo para `operator`. Nesta etapa conservadora, `viewer` não pode receber terminal, comandos ou visualização remota da área de trabalho. Grupos não substituem a fila temporária de aprovação nem o grupo operacional legado `DEFAULT`: dispositivos pendentes continuam aguardando autorização e só passam a consumir licença quando aprovados. Grupos dinâmicos, grupos de usuários, papéis customizados, separação futura entre visualização/controlar desktop e expansão do RBAC para demais ações sensíveis continuam planejados.

## 17. Licenciamento e modelo comercial

O licenciamento está detalhado em `docs/licensing/licenciamento.md`, sua implementação técnica está detalhada em `docs/technical/especificacao-tecnica.md` e o site de contas, compras e assinaturas está especificado em `docs/portal/portal-comercial.md`.

Princípios principais:

- Toda instalação exige ativação online. A franquia gratuita de cinco dispositivos será concedida uma vez por conta comercial e atribuída a uma única instalação por vez.
- Cada dispositivo aprovado como administrado conta para a capacidade licenciada, estando online ou offline.
- Dispositivos em grupo temporário de autorização não contam para a capacidade licenciada enquanto aguardam aprovação.
- O administrador pode adicionar ou remover dispositivos a qualquer momento.
- A remoção de um dispositivo libera capacidade.
- Um dispositivo pode ser marcado para reinstalação e o novo agente poderá reutilizar sua posição sem criar um segundo dispositivo.
- A indisponibilidade temporária da internet não interrompe imediatamente a operação; a tolerância inicial definida é de até 30 dias contados da última validação online bem-sucedida.
- A fase Beta terá um EULA completo e versionado, revisado juridicamente, explicando responsabilidades da Anducore e do cliente e deixando claro que dados operacionais sensíveis dos dispositivos administrados permanecem no servidor self-hosted do cliente; o portal comercial mantém dados da conta comercial e somente os identificadores/contadores técnicos mínimos necessários ao licenciamento. Cada nova versão do contrato exigirá nova versão coordenada do produto, mesmo sem alteração funcional, e atualizações/instalações deverão apresentar link e confirmação de aceite conforme a plataforma.

## 18. Backup, restauração e migração

O servidor deverá possuir backup completo e criptografado, permitindo recuperação e migração.

Requisitos principais:

- O backup deverá incluir banco de dados, configurações, identidade do servidor, credenciais necessárias, chaves, estado de licenciamento e dados operacionais.
- O backup deverá ser criptografado e protegido por integridade.
- A restauração deverá validar versão, integridade e compatibilidade.
- Ao restaurar um backup em um novo servidor, o administrador deverá ser informado de que a instalação anterior terá suas licenças revogadas quando a migração for concluída.
- O novo servidor deverá ser registrado na conta online do cliente e o servidor antigo deverá ser bloqueado.
- O processo deverá evitar que duas instalações usem simultaneamente a mesma licença, dentro dos limites técnicos de um software self-hosted.
- Deve ser possível agendar backups automáticos conforme definições do usuário.
- Além da migração por restauração de backup, o DMC deverá evoluir para migração assistida de dispositivos entre dois servidores: o administrador poderá transferir um dispositivo individual, todos os dispositivos de um grupo ou toda a frota para um novo endereço/identidade de servidor. Os agentes migrados deverão ingressar no servidor de destino como dispositivos aguardando aprovação, preservando mecanismo de retorno/abortagem quando a migração falhar antes da confirmação. Esse recurso é planejado para a frente operacional posterior aos controles avançados imediatos do desktop remoto, antes da expansão colaborativa e da produção formal.

Detalhes completos estão em `docs/technical/especificacao-tecnica.md`.

## 19. Requisitos de desempenho e qualidade

O desempenho será prioridade do projeto.

Objetivos gerais:

- Baixo consumo de recursos do agente.
- Baixa latência nas operações remotas.
- Uso eficiente de CPU, GPU, memória e rede.
- Estabilidade em conexões prolongadas.
- Capacidade de administrar grande quantidade de dispositivos.
- Facilidade de manutenção e atualização.
- Compatibilidade controlada entre versões de servidor e agentes.

As metas quantitativas iniciais estão definidas em `docs/technical/especificacao-tecnica.md` e poderão ser ajustadas conforme testes e uso real.

## 20. Diretrizes gerais de desenvolvimento

O desenvolvimento deverá respeitar os requisitos deste documento, mas não ficará limitado a tecnologias ou métodos previamente determinados.

Há liberdade para propor linguagens, bibliotecas e ferramentas que atendam melhor aos objetivos do projeto, desde que as decisões sejam registradas e revisadas.

As decisões de stack, protocolos, criptografia, empacotamento e arquitetura estão consolidadas em `docs/technical/especificacao-tecnica.md`. Alterações relevantes devem ser registradas em ADR.

Toda decisão técnica relevante deverá considerar:

1. Segurança.
2. Desempenho.
3. Estabilidade.
4. Compatibilidade.
5. Facilidade de manutenção.
6. Licenciamento das dependências.
7. Capacidade de expansão.
8. Proteção da propriedade intelectual e do licenciamento comercial.

Mudanças que alterem funcionalidades, requisitos ou características fundamentais do DMC deverão ser submetidas à aprovação.

---

**FIM DA ESPECIFICAÇÃO GERAL**

Documento de referência para planejamento, desenvolvimento, validação e aprovação do Anducore DMC.
