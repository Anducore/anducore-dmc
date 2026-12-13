# ANDUCORE DMC
## Especificação Geral do Produto — Versão 2.3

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
- Instalação remota assistida do agente iniciada pelo servidor, em lote, informando hosts/IPs e credenciais efêmeras com permissão de instalação (Windows via WinRM, Linux via SSH), mantendo a exigência de aprovação manual dos autorregistros.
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

- Companion app desktop opcional para recursos não suportados adequadamente pelo navegador.
- Melhor suporte a gamepad e streaming interativo.
- Arquitetura opcional de relay/NAT traversal.
- Alta disponibilidade e escalabilidade horizontal avançada.
- Integrações com diretórios corporativos, OIDC, SAML e LDAP.
- Recursos avançados de relatórios e compliance.
- Integrações com ferramentas externas.
- Recursos avançados de inteligência artificial (sob total controle do cliente).
- Integração ou suporte ampliado a MDM mobile.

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
- Multi-idioma, com inglês como idioma base e suporte inicial planejado para português, espanhol e italiano; outros idiomas poderão ser adicionados progressivamente.

Modelo de operação de dispositivos aprovado para a interface:

- A lista de dispositivos deve permitir ordenação por qualquer coluna de dados exibida; a ordenação padrão é por nome.
- Ao acessar um dispositivo, o console deve abrir uma nova guia do navegador dedicada àquele dispositivo, permitindo administrar vários dispositivos simultaneamente sem depender de uma única página do console.
- A área dedicada do dispositivo deve ter uma barra superior com o nome do dispositivo e botões de recursos remotos, uma faixa de guias internas abertas e a área principal onde o recurso ativo é exibido.
- Monitor de recursos, terminal remoto, explorador de arquivos, controle remoto completo e futuros controles por dispositivo devem ser acionados nessa mesma área. Cada recurso aberto vira uma guia interna com nome/ícone e botão de fechar; clicar novamente no botão de um recurso já aberto somente ativa a guia existente.
- O operador poderá alternar entre guias internas sem interromper as demais sessões/recursos. Ao abrir um dispositivo, o Monitor de recursos será iniciado como guia padrão.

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

Não será garantido suporte a atalhos reservados do navegador ou do sistema operacional local. Para esses casos, a interface poderá oferecer botões ou comandos explícitos para enviar a combinação desejada ao dispositivo remoto.

## 6. Gerenciamento de arquivos

A transferência de arquivos será feita entre dispositivos que possuam agentes instalados e estejam cadastrados no servidor.

Funcionalidades desejadas:

- Explorador de arquivos acessado como recurso de cada dispositivo administrado, não como uma página global solta do console.
- Painel duplo representando dois dispositivos administrados: ao abrir o recurso, um painel inicia no dispositivo acessado e o outro aguarda a escolha do segundo dispositivo.
- Cada painel deve ter navegação de pastas à esquerda e lista de arquivos à direita, em modelo próximo aos gerenciadores de arquivos desktop.
- Navegação por diretórios conforme permissões do usuário e do agente.
- Transferência de arquivos e pastas entre os dois dispositivos, inclusive arrastando itens de um painel para o outro.
- Criação, exclusão, renomeação e movimentação.
- Visualização de propriedades.
- Transferência de arquivos grandes.
- Retomada após interrupção.
- Verificação de integridade.
- Fila de transferências e acompanhamento de progresso.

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

## 8. Monitoramento de dispositivos

O DMC deverá coletar e apresentar informações de funcionamento dos dispositivos, com baixo impacto de desempenho.

Indicadores desejados:

- Processador (CPU).
- Memória RAM.
- GPU, quando disponível.
- Armazenamento e uso de disco.
- Temperaturas, quando disponíveis.
- Consumo e tráfego de rede.
- Processos em execução.
- Serviços do sistema operacional.
- Tempo de atividade.
- Estado geral do dispositivo.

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
