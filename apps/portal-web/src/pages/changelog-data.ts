// Notas de versão públicas da página /evolucao (#/evolucao).
// Cada entrada é bilíngue: o renderer escolhe `pt` ou `en` conforme o idioma
// da interface, no mesmo modelo de guides-data.ts. Ao publicar uma nova
// versão, escreva a entrada em pt-BR e traduza para inglês na mesma edição —
// `en` é obrigatório e o typecheck reprova entrada sem tradução.

export interface ReleaseNote {
  version: string;
  pt: { title: string; description: string };
  en: { title: string; description: string };
}

export const releaseNotes: ReleaseNote[] = [
  {
    version: "0.8.11",
    pt: {
      title: "Remoção de dispositivo que revoga o agente, desinstalação sem resíduos e pastas na lista do explorador",
      description: "Remover um dispositivo do console agora também revoga a identidade do agente na própria máquina: avisado pelo servidor, o agente apaga as credenciais de conexão e encerra — e a desinstalação remota passa a limpar os arquivos de configuração que sobravam no dispositivo. Servidores sem sessão gráfica, o caso típico de máquinas headless, deixam de exibir a opção de área de trabalho remota, que não teria o que mostrar; ela reaparece automaticamente se uma sessão gráfica surgir. O explorador de arquivos fica mais prático: as subpastas aparecem na lista junto com os arquivos, e não apenas na árvore lateral, permitindo entrar nelas por clique ou duplo clique e soltar itens diretamente sobre elas. Esta versão também corrige a instalação do agente sobre restos de instalações anteriores, situação que podia deixar o dispositivo sem aparecer para aprovação. Servidores e agentes se atualizam pelo próprio servidor.",
    },
    en: {
      title: "Device removal that revokes the agent, residue-free uninstall, and folders in the explorer listing",
      description: "Removing a device from the console now also revokes the agent's identity on the machine itself: notified by the server, the agent erases its connection credentials and exits — and remote uninstall now cleans up the configuration files that used to be left behind on the device. Servers without a graphical session, the typical case for headless machines, no longer show the remote desktop option, which would have nothing to display; it reappears automatically if a graphical session appears. The file explorer becomes more practical: subfolders appear in the listing alongside files, not only in the side tree, so you can enter them with a click or double-click and drop items directly onto them. This version also fixes installing the agent over leftovers from previous installations, a situation that could keep the device from showing up for approval. Servers and agents update through the server itself.",
    },
  },
  {
    version: "0.8.10",
    pt: {
      title: "Troca de monitor sem interromper a sessão e visão de todos os monitores com qualidade fiel",
      description: "A visualização remota em estações Windows com mais de uma tela fica mais fluida: o operador agora alterna entre o monitor primário, um monitor específico e a visão de todos os monitores durante a própria sessão, sem encerrar e reconectar — a transmissão simplesmente continua com a nova escolha. A lista de monitores individuais também passa a vir da topologia informada ao vivo pelo agente na abertura da sessão, deixando de depender exclusivamente do inventário coletado periodicamente. A visão de todos os monitores ganha nitidez: a resolução de entrega passa a acompanhar as dimensões reais das telas combinadas em vez de um limite fixo que comprimia ambientes amplos, e o ajuste de taxa de bits acompanha a área total. Esta versão também torna a captura resiliente a mudanças de hardware em tempo real — conectar, desconectar ou reorganizar monitores durante a sessão, e até alternar os modos de exibição do Windows (estender, duplicar, só uma tela), não derruba mais a transmissão. Os novos recursos exigem agente 0.8.10 ou superior; os dispositivos se atualizam automaticamente pelo servidor. A seleção individual de monitores em estações Linux segue disponível desde a 0.8.5.",
    },
    en: {
      title: "Monitor switching without interrupting the session and faithful-quality all-monitors view",
      description: "Remote viewing on Windows workstations with more than one screen becomes smoother: the operator now switches between the primary monitor, a specific monitor, and the all-monitors view during the session itself, without disconnecting and reconnecting — the stream simply continues with the new choice. The list of individual monitors also now comes from the topology reported live by the agent when the session opens, no longer relying solely on periodically collected inventory. The all-monitors view gains sharpness: the delivery resolution now follows the real dimensions of the combined screens instead of a fixed cap that compressed large setups, and the bitrate adjustment follows the total area. This version also makes capture resilient to real-time hardware changes — connecting, disconnecting, or rearranging monitors during the session, and even switching Windows display modes (extend, duplicate, single screen), no longer drops the stream. The new features require agent 0.8.10 or later; devices update automatically through the server. Individual monitor selection on Linux workstations has been available since 0.8.5.",
    },
  },
  {
    version: "0.8.9",
    pt: {
      title: "Escolha da sessão na visualização remota e atualização de agentes desbloqueada",
      description: "Em servidores Windows com várias sessões conectadas — como servidores de terminal com usuários acessando por área de trabalho remota — a visualização remota podia abrir a sessão errada. Agora ela passa a exibir por padrão a tela do console físico, que é o que o administrador espera ver, e ganha um seletor para escolher explicitamente qual sessão visualizar e controlar, listando usuário, tipo e número de cada sessão ativa. A seleção exige agente 0.8.9 ou superior; os dispositivos se atualizam automaticamente pelo servidor. Esta versão também corrige uma falha que impedia agentes de se atualizarem: em computadores com certas configurações de compatibilidade do Windows, o instalador do agente recusava a atualização por identificar o sistema incorretamente — a verificação passa a ler a versão real de uma fonte que não sofre falsificação. E em dispositivos com o agente legado, a aba de terminal remoto deixa de ser exibida, evitando uma ação que sempre falharia nesses sistemas.",
    },
    en: {
      title: "Session selection in remote viewing and unblocked agent updates",
      description: "On Windows servers with multiple connected sessions — such as terminal servers with users signing in via Remote Desktop — remote viewing could open the wrong session. It now shows the physical console screen by default, which is what the administrator expects to see, and gains a selector to explicitly choose which session to view and control, listing the user, type, and number of each active session. Selection requires agent 0.8.9 or later; devices update automatically through the server. This version also fixes a failure that prevented agents from updating: on computers with certain Windows compatibility settings, the agent installer refused the update by misidentifying the system — the check now reads the real version from a source that cannot be spoofed. And on devices running the legacy agent, the remote terminal tab is no longer displayed, avoiding an action that would always fail on those systems.",
    },
  },
  {
    version: "0.8.8",
    pt: {
      title: "Agente para Windows antigos: Server 2012 R2, Windows 7 e 8.1",
      description: "A promessa da versão anterior se concretiza: agora existe um segundo instalador de agente, o sabor legado, para servidores e estações com Windows anterior ao 10/Server 2016 — como o Windows Server 2012 R2, ainda presente em muitas empresas. Na implantação remota, nada muda para o administrador: o servidor detecta o sistema do destino e instala o pacote correto sozinho; para instalação manual, o pacote legado passa a ser oferecido nos downloads ao lado do agente padrão. O agente legado é o mesmo produto e se mantém atualizado pelo próprio servidor, mas traz um conjunto reduzido de recursos — o terminal remoto, por exemplo, não está disponível nesses sistemas. Servidores DMC atualizados já incluem o pacote legado e passam a distribuí-lo automaticamente a alvos antigos.",
    },
    en: {
      title: "Agent for older Windows: Server 2012 R2, Windows 7 and 8.1",
      description: "The previous version's promise comes true: there is now a second agent installer, the legacy flavor, for servers and workstations running Windows older than 10/Server 2016 — such as Windows Server 2012 R2, still present in many companies. In remote deployment nothing changes for the administrator: the server detects the target system and installs the correct package on its own; for manual installation, the legacy package is now offered in downloads alongside the standard agent. The legacy agent is the same product and stays updated by the server itself, but carries a reduced feature set — the remote terminal, for example, is not available on those systems. Updated DMC servers already include the legacy package and now distribute it automatically to older targets.",
    },
  },
  {
    version: "0.8.7",
    pt: {
      title: "Implantação remota que escolhe o agente certo para cada Windows, e fim da assinatura visível na licença",
      description: "A implantação remota de agentes Windows passa a identificar o sistema operacional do destino antes de instalar e escolhe automaticamente o pacote adequado: o agente padrão para Windows 10/Server 2016 ou mais novo, e um sabor legado em preparação para servidores antigos como o Windows Server 2012 R2 — alvos antigos recebem agora uma explicação clara em vez de uma falha genérica de instalação, e o instalador do agente também avisa quando executado manualmente em sistema fora do suporte. No licenciamento, o token emitido pelo portal passa a informar quando a capacidade paga da instalação termina: o console do servidor mostra a data de fim da assinatura diretamente no cartão de licença, com alerta quando o prazo se aproxima — instalações gratuitas, sem término comercial, seguem sem data. O console também fica mais compacto: painéis longos de implantação e downloads podem ser recolhidos, e a página de grupos ganha um menu de ações rápidas por grupo com destaque para dispositivos sem grupo. A melhoria é do servidor, do console e do portal; os agentes não precisam ser atualizados.",
    },
    en: {
      title: "Remote deployment that picks the right agent for each Windows, and the end of the visible subscription date on the license",
      description: "Remote deployment of Windows agents now identifies the target operating system before installing and automatically chooses the appropriate package: the standard agent for Windows 10/Server 2016 or newer, and a legacy flavor in preparation for older servers such as Windows Server 2012 R2 — older targets now get a clear explanation instead of a generic installation failure, and the agent installer also warns when run manually on an unsupported system. In licensing, the token issued by the portal now states when the installation's paid capacity ends: the server console shows the subscription end date directly on the license card, with a warning as the deadline approaches — free installations, with no commercial term, still show no date. The console also gets more compact: long deployment and download panels can be collapsed, and the groups page gains a per-group quick actions menu highlighting devices without a group. The improvement is in the server, the console, and the portal; agents do not need to be updated.",
    },
  },
  {
    version: "0.8.6",
    pt: {
      title: "Novo perfil de usuário \"manager\": administra tudo, menos usuários",
      description: "As contas locais do servidor ganham um quarto perfil: além de administrador, operador e visualizador, agora existe o manager — pensado para quem precisa operar todos os dispositivos e a instalação (aprovar máquinas, gerenciar grupos, políticas de consentimento, permissões de arquivos e acesso remoto, licença, backup, auditoria, implantação e atualizações) sem poder administrar os usuários locais. Criar contas, mudar papéis, redefinir senhas e redefinir a verificação em duas etapas de outras pessoas continuam exclusivos do perfil administrador; a lista de usuários fica disponível ao manager apenas para consulta, o necessário para configurar exceções de acesso por usuário. A melhoria é do servidor e do console; os agentes não precisam ser atualizados.",
    },
    en: {
      title: "New \"manager\" user role: administers everything except users",
      description: "Local server accounts gain a fourth role: besides administrator, operator, and viewer, there is now the manager — designed for those who need to operate all devices and the installation (approve machines, manage groups, consent policies, file permissions and remote access, license, backup, audit, deployment, and updates) without being able to administer local users. Creating accounts, changing roles, resetting passwords, and resetting other people's two-step verification remain exclusive to the administrator role; the user list is available to the manager read-only, just enough to configure per-user access exceptions. The improvement is in the server and the console; agents do not need to be updated.",
    },
  },
  {
    version: "0.8.5",
    pt: {
      title: "Controle remoto em estações Linux e visão de vários monitores mais eficiente no Windows",
      description: "O desktop remoto em estações Linux deixa de ser somente leitura: o operador agora controla mouse e teclado em sessões X11, com as mesmas regras de segurança já praticadas no Windows — controle desligado por padrão, permissão específica e registro de auditoria — e passa a escolher qual monitor visualizar em estações Linux com mais de uma tela, além da visão de todos os monitores. No Windows, a exibição simultânea de vários monitores ganhou um mecanismo dedicado de composição: em vez de copiar a área de trabalho inteira, cada tela é capturada separadamente pela placa de vídeo e somente as partes alteradas são unidas — o resultado é menos consumo de processador no dispositivo e imagem mais rápida, inclusive com monitores em placas diferentes. Esta versão também corrige a captura em ambientes Linux onde o servidor gráfico informava dimensões desatualizadas da tela. Os novos recursos exigem agente 0.8.5 ou superior; dispositivos são atualizados automaticamente pelo servidor após a atualização deste.",
    },
    en: {
      title: "Remote control on Linux workstations and a more efficient multi-monitor view on Windows",
      description: "Remote desktop on Linux workstations is no longer read-only: the operator now controls mouse and keyboard in X11 sessions, under the same security rules already practiced on Windows — control off by default, specific permission, and audit logging — and can now choose which monitor to view on Linux workstations with more than one screen, in addition to the all-monitors view. On Windows, simultaneous multi-monitor display gained a dedicated composition mechanism: instead of copying the entire desktop, each screen is captured separately by the GPU and only the changed parts are merged — the result is less processor usage on the device and a faster image, even with monitors on different graphics cards. This version also fixes capture on Linux environments where the display server reported outdated screen dimensions. The new features require agent 0.8.5 or later; devices are updated automatically by the server after the server itself is updated.",
    },
  },
  {
    version: "0.8.4",
    pt: {
      title: "Consentimento local em três níveis e acesso remoto verdadeiramente sem indicação",
      description: "A política que decide se o usuário do dispositivo vê um aviso ou precisa autorizar uma sessão remota ganha um nível intermediário: além da configuração global do servidor e da exceção individual por dispositivo, agora é possível definir a política por grupo de dispositivos — a exceção individual continua tendo prioridade sobre o grupo, e o grupo sobre o global. Quando um dispositivo pertence a mais de um grupo com política, vale a regra mais protetiva para o usuário local. O padrão de fábrica também muda: instalações novas passam a indicar localmente as sessões remotas em vez de operar em silêncio — quem precisa de acesso sem aviso o configura conscientemente, nos mesmos três níveis. E o modo sem indicação passa a valer de verdade: a faixa de sessão que sempre aparecia na área de trabalho do dispositivo deixa de ser exibida quando a política está em 'desativado'. Essa supressão exige agente 0.8.4 ou superior — agentes anteriores são recusados em sessões nesse modo para não prometer um silêncio que não conseguem cumprir, e as demais formas de acesso seguem funcionando normalmente.",
    },
    en: {
      title: "Three-level local consent and truly indication-free remote access",
      description: "The policy that decides whether the device user sees a warning or must authorize a remote session gains an intermediate level: besides the server's global setting and the per-device exception, it is now possible to define the policy per device group — the individual exception still takes precedence over the group, and the group over the global. When a device belongs to more than one group with a policy, the rule most protective of the local user applies. The factory default also changes: new installations now indicate remote sessions locally instead of operating silently — whoever needs notice-free access configures it consciously, at the same three levels. And indication-free mode now truly applies: the session banner that always appeared on the device desktop is no longer displayed when the policy is set to 'disabled'. This suppression requires agent 0.8.4 or later — earlier agents are refused in sessions in this mode so as not to promise a silence they cannot keep, and other forms of access keep working normally.",
    },
  },
  {
    version: "0.8.2",
    pt: {
      title: "Suporte a um clique no console e contagem de dispositivos para licenciamento",
      description: "O console do servidor local ganha um atalho direto para o formulário de suporte do portal, na barra lateral — basta um clique para reportar um problema ou pedir um recurso sem procurar o caminho no site. Nesta versão o servidor também passa a informar ao portal, a cada renovação automática de licença, quantos dispositivos a instalação gerencia — medida necessária exclusivamente para o controle das licenças distribuídas. É importante dizer o que isso significa na prática: o que chega ao portal é apenas o número total de dispositivos ativados naquela instalação, nada mais — nenhum nome, endereço, identificador ou dado individual de qualquer dispositivo é transmitido ou armazenado. A atualização segue o caminho normal: baixe a nova versão do servidor pela área do cliente ou use a atualização remota do console.",
    },
    en: {
      title: "One-click support in the console and device counting for licensing",
      description: "The local server console gains a direct shortcut to the portal's support form in the sidebar — one click to report a problem or request a feature without hunting for the path on the site. In this version the server also starts telling the portal, at each automatic license renewal, how many devices the installation manages — a measurement needed exclusively for controlling the distributed licenses. It is important to say what this means in practice: what reaches the portal is only the total number of activated devices in that installation, nothing more — no name, address, identifier, or individual data of any device is transmitted or stored. The update follows the normal path: download the new server version from the customer area or use the console's remote update.",
    },
  },
  {
    version: "0.8.1",
    pt: {
      title: "Cliques e teclas remotas que se perdiam em sequência rápida",
      description: "Correção do defeito que fazia parte das ações de mouse e teclado desaparecer no desktop remoto Windows quando enviadas em sequência rápida: rajadas de teclas entregavam só a primeira, e cliques podiam não registrar dentro de janelas — incluindo os botões dos prompts de permissão (UAC). A causa estava no tratamento interno das mensagens de controle do agente, que descartava todas menos a última quando chegavam agrupadas; agora cada mensagem é processada na ordem em que foi enviada. Esta correção está no agente: os dispositivos são atualizados automaticamente pelo servidor após a atualização deste.",
    },
    en: {
      title: "Remote clicks and keystrokes lost in quick succession",
      description: "Fix for the defect that made some mouse and keyboard actions disappear on the Windows remote desktop when sent in quick succession: bursts of keystrokes delivered only the first one, and clicks could fail to register inside windows — including the buttons on permission prompts (UAC). The cause was in the agent's internal handling of control messages, which discarded all but the last when they arrived grouped; now each message is processed in the order it was sent. This fix is in the agent: devices are updated automatically by the server after the server itself is updated.",
    },
  },
  {
    version: "0.8.0",
    pt: {
      title: "EULA beta vigente, portal comercial completo e site em dois idiomas",
      description: "A operação comercial do portal está completa para a fase beta: o cliente passa a poder alterar sua assinatura com cobrança proporcional, consultar histórico de cobranças e faturas, exportar seus dados e encerrar a conta com confirmação reforçada. O portal ganha chaves promocionais resgatáveis na área do cliente, lembretes automáticos de pagamento em atraso e um painel interno ampliado para a operação Anducore — incluindo execução manual de backup sob demanda. O site público, a área do cliente e os e-mails transacionais ficam bilíngues (português e inglês). E o Contrato de Licença (EULA) da fase beta entra em vigor: cada artefato passa a ser vinculado a uma versão contratual, o instalador do servidor o exibe no aceite e novas versões contratuais disparam aviso na atualização.",
    },
    en: {
      title: "Current beta EULA, complete commercial portal and bilingual site",
      description: "The portal's commercial operation is complete for the beta phase: the customer can now change their subscription with prorated billing, consult billing and invoice history, export their data, and close the account with reinforced confirmation. The portal gains promotional keys redeemable in the customer area, automatic past-due payment reminders, and an expanded internal panel for Anducore operations — including manual on-demand backup execution. The public site, the customer area, and transactional e-mails become bilingual (Portuguese and English). And the beta-phase License Agreement (EULA) takes effect: each artifact is now bound to a contract version, the server installer displays it at acceptance, and new contract versions trigger a notice on update.",
    },
  },
  {
    version: "0.7.8",
    pt: {
      title: "Desktop remoto Windows com seleção segura de monitores",
      description: "Em computadores Windows com mais de uma tela, o operador agora escolhe exatamente o que será visualizado e controlado: o monitor primário, um monitor específico identificado pela topologia do dispositivo ou todos os monitores em uma visão única. O console mostra identificação, resolução e escala de cada tela, enquanto servidor e agente validam a seleção antes da sessão. Cliques, arraste, rolagem e o cursor exibido passam a usar a mesma geometria da imagem entregue — incluindo monitores com posições negativas, resoluções diferentes e escalas de DPI distintas — e eventos fora da área autorizada são descartados pelo agente em vez de arriscar uma ação no monitor errado. O recurso exige agente Windows 0.7.8 ou superior; dispositivos mais antigos continuam no comportamento anterior, sem uma falsa promessa de seleção.",
    },
    en: {
      title: "Windows remote desktop with safe monitor selection",
      description: "On Windows computers with more than one screen, the operator now chooses exactly what will be viewed and controlled: the primary monitor, a specific monitor identified by the device topology, or all monitors in a single view. The console shows each screen's identification, resolution, and scale, while server and agent validate the selection before the session. Clicks, dragging, scrolling, and the displayed cursor now use the same geometry as the delivered image — including monitors with negative positions, different resolutions, and distinct DPI scales — and events outside the authorized area are discarded by the agent rather than risking an action on the wrong monitor. The feature requires Windows agent 0.7.8 or later; older devices keep the previous behavior, without a false promise of selection.",
    },
  },
  {
    version: "0.7.7",
    pt: {
      title: "Console mais organizado: usuários em área própria, ações rápidas e visão geral personalizável",
      description: "A administração de usuários locais sai de dentro das Configurações e ganha item próprio no menu lateral. A lista de dispositivos ganha um menu de ações rápidas por máquina: além de remover, agora é possível renomear o dispositivo no console, adicionar ou mover para grupos e capturar a tela com um clique — a imagem é baixada diretamente no computador do operador, sem abrir a página do dispositivo. A área de acesso rápido da visão geral passa a ser personalizável: cada usuário escolhe de zero a quatro atalhos exibidos, e a escolha fica salva em sua conta. Os avisos da tela de desktop remoto também foram refinados — a mensagem de início de sessão agora flutua sobre a área de vídeo e some sozinha, e o aviso de modo de compatibilidade virou uma notificação discreta no canto que desaparece automaticamente. A melhoria é do servidor e do console; os agentes não precisam ser atualizados.",
    },
    en: {
      title: "A more organized console: users in their own area, quick actions and a customizable overview",
      description: "Local user administration leaves Settings and gets its own sidebar item. The device list gains a per-machine quick actions menu: besides removing, it is now possible to rename the device in the console, add or move it to groups, and capture the screen with one click — the image is downloaded directly to the operator's computer, without opening the device page. The overview's quick access area becomes customizable: each user chooses from zero to four displayed shortcuts, and the choice is saved to their account. Remote desktop screen notices were also refined — the session-start message now floats over the video area and disappears on its own, and the compatibility mode warning became a discreet corner notification that fades automatically. The improvement is in the server and the console; agents do not need to be updated.",
    },
  },
  {
    version: "0.7.6",
    pt: {
      title: "Mais tela remota na tela — página do dispositivo redesenhada para aproveitar o espaço",
      description: "A área de trabalho remota agora ocupa praticamente toda a janela do navegador sem precisar de tela cheia: o painel de captura estática que ocupava a faixa inferior foi eliminado e a captura de tela virou um simples botão na barra de controles — um clique captura a tela do dispositivo e baixa o arquivo de imagem diretamente no computador do operador. Cabeçalho, botões de recursos, abas e controles ficaram mais compactos, fazendo mais conteúdo caber na página ao mesmo tempo. A melhoria é exclusiva do console web e passa a valer assim que o servidor é atualizado.",
    },
    en: {
      title: "More remote screen on screen — device page redesigned to use the space",
      description: "The remote desktop now occupies practically the entire browser window without needing fullscreen: the static-capture panel that occupied the bottom strip was removed and screen capture became a simple button in the control bar — one click captures the device screen and downloads the image file directly to the operator's computer. Header, feature buttons, tabs, and controls became more compact, fitting more content on the page at once. The improvement is exclusive to the web console and takes effect as soon as the server is updated.",
    },
  },
  {
    version: "0.7.5",
    pt: {
      title: "Fim da tela preta após Ctrl+Alt+Del — a causa definitiva",
      description: "Correção definitiva do vídeo que ficava preto para sempre ao cancelar a tela de segurança do Windows clicando pelo console — o caminho natural do operador remoto. A causa estava numa corrida interna do agente: o clique que cancela a tela de segurança viaja pelo canal de controle e era processado no mesmo instante da transição de volta à área de trabalho, deixando a captura de tela presa ao estado da tela anterior sem que nenhum erro fosse detectado. A investigação reproduziu o cenário completo em laboratório — incluindo a diferença decisiva entre cancelar pelo console e cancelar no teclado físico — e a correção torna a recuperação automática imune a essa corrida, em segundos. Dispositivos são atualizados automaticamente pelo servidor após a atualização deste.",
    },
    en: {
      title: "End of the black screen after Ctrl+Alt+Del — the definitive cause",
      description: "Definitive fix for the video that stayed black forever when canceling the Windows security screen by clicking through the console — the remote operator's natural path. The cause was an internal race in the agent: the click that cancels the security screen travels through the control channel and was processed at the same instant as the transition back to the desktop, leaving screen capture stuck to the previous screen state with no error detected. The investigation reproduced the full scenario in the lab — including the decisive difference between canceling through the console and canceling on the physical keyboard — and the fix makes automatic recovery immune to that race, within seconds. Devices are updated automatically by the server after the server itself is updated.",
    },
  },
  {
    version: "0.7.4",
    pt: {
      title: "Recuperação automática do vídeo quando o console perde frames",
      description: "Correção do retorno do vídeo após elevações e bloqueio no cenário de redes congestionadas: a causa estava nos frames que o próprio console descartava durante a transição intensa de imagem, sem pedir reparo — agora qualquer descarte dispara a recuperação automática em segundos. A investigação reproduziu a transição completa em laboratório para inocentar a captura antes de encontrar o defeito no cliente.",
    },
    en: {
      title: "Automatic video recovery when the console drops frames",
      description: "Fix for video return after elevations and lock in the congested-network scenario: the cause was in frames the console itself discarded during the intense image transition without requesting repair — now any discard triggers automatic recovery within seconds. The investigation reproduced the full transition in the lab to clear the capture before finding the defect in the client.",
    },
  },
  {
    version: "0.7.3",
    pt: {
      title: "Retorno instantâneo após UAC e Ctrl+Alt+Del",
      description: "Após responder um prompt de elevação ou sair da tela de segurança do Windows, a imagem remota voltava a aparecer só depois de dezenas de segundos — e às vezes não voltava. A causa estava no reparo do vídeo, que existia por dentro mas nunca tinha sido ligado no último trecho; agora qualquer perda de sincronia é detectada pelo servidor e reparada em segundos, sem intervenção do operador.",
    },
    en: {
      title: "Instant return after UAC and Ctrl+Alt+Del",
      description: "After answering an elevation prompt or leaving the Windows security screen, the remote image used to reappear only after dozens of seconds — and sometimes did not return at all. The cause was in video repair, which existed internally but had never been wired into the last stretch; now any loss of sync is detected by the server and repaired within seconds, without operator intervention.",
    },
  },
  {
    version: "0.7.2",
    pt: {
      title: "UAC clicável e Ctrl+Alt+Del de verdade",
      description: "A última fronteira do controle remoto caiu: prompts de elevação (UAC) agora respondem aos cliques do operador — o acompanhamento do desktop seguro estava incompleto por um detalhe interno de permissões do Windows — e o botão de Ctrl+Alt+Del passa a funcionar de verdade, acionado pelo serviço do agente pelo único mecanismo que o Windows moderno aceita. A tela de bloqueio e o logon remoto também se beneficiam das correções.",
    },
    en: {
      title: "Clickable UAC and a real Ctrl+Alt+Del",
      description: "The last frontier of remote control has fallen: elevation prompts (UAC) now respond to operator clicks — secure desktop tracking was incomplete due to an internal Windows permissions detail — and the Ctrl+Alt+Del button now truly works, triggered by the agent service through the only mechanism modern Windows accepts. The lock screen and remote logon also benefit from the fixes.",
    },
  },
  {
    version: "0.7.1",
    pt: {
      title: "Controle remoto efetivamente funcional",
      description: "Correção importante para quem atualizou para a 0.7.0: o controle de mouse e teclado não produzia efeito embora o vídeo funcionasse — uma falha interna do Windows provocada pelo próprio mecanismo novo de acompanhamento de tela bloqueava a injeção de input no dispositivo, e uma limitação herdada do canal de controle encerraria sessões após poucos segundos de uso contínuo do mouse. Ambas as causas foram identificadas em laboratório e corrigidas: o controle remoto agora responde de verdade, inclusive em sessões longas.",
    },
    en: {
      title: "Effectively functional remote control",
      description: "Important fix for those who updated to 0.7.0: mouse and keyboard control produced no effect although video worked — an internal Windows failure triggered by the new screen-tracking mechanism itself blocked input injection on the device, and an inherited limitation of the control channel would end sessions after a few seconds of continuous mouse use. Both causes were identified in the lab and fixed: remote control now truly responds, including in long sessions.",
    },
  },
  {
    version: "0.7.0",
    pt: {
      title: "Controle remoto com privilégio pleno, sessões mais estáveis e proteção contra desinstalação",
      description: "O controle remoto passa a alcançar tudo o que um técnico presente na máquina alcançaria: aplicativos executados como administrador (como o Gerenciador de Tarefas), os pedidos de permissão do próprio Windows (UAC) e até a tela de logon — é possível operar um computador em que ninguém entrou ainda e fazer o logon remotamente, além de enviar Ctrl+Alt+Del por um botão da sessão. As sessões de acesso pela internet ficam mais estáveis: a conexão de vídeo em modo de compatibilidade passa a se manter viva através de redes corporativas rigorosas, a qualidade de imagem deixa de degradar sozinha quando a tela está parada e o envio de imagens ficou mais rápido em telas com muitas alterações. Esta versão inclui ainda a proteção contra desinstalação do agente por senha, configurável no console em três níveis — geral, por grupo de dispositivos ou por dispositivo — impedindo a remoção casual ou acidental do software de gerenciamento pelos fluxos normais do sistema. Para obter os benefícios de controle em cada dispositivo, o agente precisa ser atualizado — os dispositivos são atualizados automaticamente pelo servidor após a atualização deste.",
    },
    en: {
      title: "Full-privilege remote control, more stable sessions and anti-uninstall protection",
      description: "Remote control now reaches everything a technician present at the machine could reach: applications running as administrator (such as Task Manager), Windows' own permission prompts (UAC), and even the logon screen — it is possible to operate a computer no one has signed into yet and log on remotely, plus send Ctrl+Alt+Del from a session button. Sessions accessed over the internet become more stable: the video connection in compatibility mode now stays alive across strict corporate networks, image quality no longer degrades on its own when the screen is idle, and image sending became faster on screens with many changes. This version also includes password-based anti-uninstall protection for the agent, configurable in the console at three levels — global, per device group, or per device — preventing casual or accidental removal of the management software through normal system flows. To get the control benefits on each device, the agent must be updated — devices are updated automatically by the server after the server itself is updated.",
    },
  },
  {
    version: "0.6.5",
    pt: {
      title: "Controle remoto de mouse e teclado no modo de compatibilidade de vídeo",
      description: "O modo de compatibilidade de vídeo — usado automaticamente em acessos pela internet, quando o caminho de máxima fluidez não consegue se estabelecer — passa a permitir controlar o mouse e o teclado do dispositivo remoto, assim como já acontecia no modo de máxima fluidez das redes locais. Até a versão anterior, o modo de compatibilidade exibia a imagem mas não aceitava nenhum controle: faltava a implementação desse caminho nas três pontas — console, servidor e dispositivo — incluindo a exibição da posição do cursor remoto, sem a qual o operador trabalha às cegas. A liberação do controle segue as mesmas regras de permissão e registro de auditoria já existentes. Esta correção está principalmente no agente: para controlar neste modo, o dispositivo precisa estar na versão 0.6.5 ou superior — os dispositivos são atualizados automaticamente pelo servidor após a atualização deste.",
    },
    en: {
      title: "Mouse and keyboard remote control in video compatibility mode",
      description: "Video compatibility mode — used automatically on internet access, when the maximum-fluidity path cannot be established — now allows controlling the remote device's mouse and keyboard, as already happened in the maximum-fluidity mode on local networks. Until the previous version, compatibility mode displayed the image but accepted no control: the implementation of that path was missing at all three ends — console, server, and device — including display of the remote cursor position, without which the operator works blind. Control release follows the same existing permission and audit-logging rules. This fix is mainly in the agent: to control in this mode, the device must be on version 0.6.5 or later — devices are updated automatically by the server after the server itself is updated.",
    },
  },
  {
    version: "0.6.4",
    pt: {
      title: "Visualização remota pela internet: correção da última corrida na troca para o modo de compatibilidade",
      description: "Correção do defeito que deixava a visualização remota com a tela preta em acessos pela internet. Na versão anterior, a troca automática para o modo de compatibilidade criava a sessão nova corretamente e a sessão permanecia aberta — mas a imagem nunca chegava. A investigação com os novos registros de log revelou o motivo: o encerramento da sessão anterior no dispositivo é assíncrono, e o pedido da sessão nova chegava antes da limpeza concluir — o dispositivo recusava a sessão nova no mesmo instante em que ela nascia, e o navegador ficava preso a uma sessão fantasma. O defeito era impossível de reproduzir em testes locais, onde o caminho de vídeo de máxima fluidez sempre funciona e a troca nunca acontece. Com a correção, o dispositivo aguarda o encerramento da sessão anterior concluir e inicia a nova normalmente — a imagem aparece. Esta correção está no agente: os dispositivos são atualizados automaticamente pelo servidor após a atualização deste para a 0.6.4.",
    },
    en: {
      title: "Remote viewing over the internet: fix for the last race in the switch to compatibility mode",
      description: "Fix for the defect that left remote viewing on a black screen on internet access. In the previous version, the automatic switch to compatibility mode created the new session correctly and the session stayed open — but the image never arrived. Investigation with the new log records revealed the reason: teardown of the previous session on the device is asynchronous, and the new session request arrived before cleanup finished — the device refused the new session at the very moment it was born, and the browser was stuck to a ghost session. The defect was impossible to reproduce in local tests, where the maximum-fluidity video path always works and the switch never happens. With the fix, the device waits for the previous session teardown to finish and starts the new one normally — the image appears. This fix is in the agent: devices are updated automatically by the server after the server itself is updated to 0.6.4.",
    },
  },
  {
    version: "0.6.3",
    pt: {
      title: "Visualização remota pela internet: correção da corrida que encerrava a sessão em segundos",
      description: "Correção do defeito que fazia a visualização remota morrer poucos segundos após abrir em acessos pela internet. Na versão anterior, a troca automática para o modo de compatibilidade — acionada quando o transporte de vídeo de máxima fluidez não consegue se estabelecer pela internet — criava a sessão nova corretamente, mas o encerramento da conexão antiga acontecia de forma assíncrona e, com a latência natural da internet, sua notificação chegava atrasada e era interpretada como encerramento da sessão nova: a visualização fechava sozinha em poucos segundos, sem erro aparente, mesmo com tudo funcionando. O defeito era invisível em qualquer teste local, onde não há latência para atrasar a notificação. Com a correção, mensagens e encerramentos de conexões já substituídas são simplesmente ignorados — a sessão de compatibilidade permanece aberta e o vídeo flui normalmente pela internet, em qualquer rede onde o console abre. Esta versão também passa a registrar no log do servidor o início e o encerramento de cada sessão de visualização, facilitando o diagnóstico em campo.",
    },
    en: {
      title: "Remote viewing over the internet: fix for the race that ended the session within seconds",
      description: "Fix for the defect that killed remote viewing a few seconds after opening on internet access. In the previous version, the automatic switch to compatibility mode — triggered when the maximum-fluidity video transport cannot establish itself over the internet — created the new session correctly, but teardown of the old connection happened asynchronously and, with the internet's natural latency, its notification arrived late and was interpreted as the new session ending: viewing closed by itself within seconds, with no apparent error, even with everything working. The defect was invisible in any local test, where there is no latency to delay the notification. With the fix, messages and teardowns from already-replaced connections are simply ignored — the compatibility session stays open and video flows normally over the internet, on any network where the console opens. This version also starts logging to the server log the start and end of each viewing session, easing field diagnosis.",
    },
  },
  {
    version: "0.6.2",
    pt: {
      title: "Visualização remota não fica mais bloqueada por sessões abandonadas",
      description: "Correção de um defeito que travava a visualização remota após tentativas interrompidas: quando uma sessão de visualização era iniciada e o navegador do operador se desconectava de forma abrupta — o caso típico de redes corporativas com proxies que interrompem conexões —, a sessão abandonada permanecia ativa no servidor invisivelmente, e toda nova tentativa de visualizar aquele dispositivo era recusada com um erro de conflito até que o servidor fosse reiniciado. Agora o servidor encerra automaticamente sessões que ficam sem nenhum observador e, mais importante, uma nova tentativa do operador substitui na hora qualquer sessão abandonada — a visualização simplesmente abre, sem erro e sem intervenção no servidor. Sessões sendo efetivamente assistidas por um operador seguem protegidas e nunca são interrompidas por outro pedido. Esta versão também corrige a troca automática para o modo de compatibilidade introduzida na 0.6.1, que em parte das situações falhava antes de exibir a imagem.",
    },
    en: {
      title: "Remote viewing no longer blocked by abandoned sessions",
      description: "Fix for a defect that locked remote viewing after interrupted attempts: when a viewing session was started and the operator's browser disconnected abruptly — the typical case of corporate networks with proxies that cut connections — the abandoned session stayed active on the server invisibly, and every new attempt to view that device was refused with a conflict error until the server was restarted. Now the server automatically ends sessions left with no observer and, more importantly, a new operator attempt immediately replaces any abandoned session — viewing simply opens, with no error and no server intervention. Sessions actually being watched by an operator remain protected and are never interrupted by another request. This version also fixes the automatic switch to compatibility mode introduced in 0.6.1, which in some situations failed before showing the image.",
    },
  },
  {
    version: "0.6.1",
    pt: {
      title: "Correção da visualização remota em acessos pela rede",
      description: "Correção de duas falhas que impediam a visualização remota em cenários reais de campo. A primeira: o instalador do servidor Windows não liberava no firewall a porta usada pelo transporte de vídeo — o vídeo funcionava em testes no próprio servidor, mas falhava em qualquer acesso pela rede local; o instalador agora cria a liberação automaticamente, inclusive em upgrades. A segunda e mais importante: quando o acesso ao servidor acontece pela internet — com as máquinas em redes separadas —, o transporte de vídeo de máxima fluidez não consegue se estabelecer nesta etapa da arquitetura; antes desta correção, o operador recebia apenas um erro e ficava sem imagem. Agora o console detecta a situação e continua a sessão automaticamente pelo mecanismo alternativo de visualização, que funciona em qualquer rede onde o console abre — o operador é avisado discretamente e a imagem aparece, em vez do erro fatal. Em redes locais o caminho de máxima fluidez continua sendo o preferido automaticamente.",
    },
    en: {
      title: "Fix for remote viewing on network access",
      description: "Fix for two failures that prevented remote viewing in real field scenarios. The first: the Windows server installer did not open the firewall port used by the video transport — video worked in tests on the server itself but failed on any local-network access; the installer now creates the exception automatically, including on upgrades. The second and most important: when access to the server happens over the internet — with machines on separate networks — the maximum-fluidity video transport cannot establish itself at this stage of the architecture; before this fix, the operator got only an error and was left with no image. Now the console detects the situation and continues the session automatically through the alternative viewing mechanism, which works on any network where the console opens — the operator is discreetly notified and the image appears, instead of a fatal error. On local networks the maximum-fluidity path remains the automatic preference.",
    },
  },
  {
    version: "0.6.0",
    pt: {
      title: "Controle remoto de mouse e teclado, e visualização muito mais fluida",
      description: "O desktop remoto deixa de ser somente visualização: o operador passa a controlar mouse e teclado da estação Windows diretamente pelo navegador. A proteção é por desenho — toda sessão começa somente leitura e o controle só é ativado por escolha explícita do operador a cada sessão, com permissão específica separada da de visualizar e registro em auditoria a cada transição; cliques, teclas e rolagem são transmitidos pelo canal criptografado já existente, sem nenhum requisito novo de rede no dispositivo. A mesma versão transforma a fluidez da visualização: a captura de tela passa a usar o mecanismo nativo de composição do Windows, eliminando rasgos de imagem e reduzindo drasticamente o consumo de processador no dispositivo — em repouso o streaming praticamente não consome CPU, e em movimento o custo cai para uma fração do anterior; o cursor do mouse é transmitido em canal próprio e redesenhado no navegador com sua imagem real, acompanhando o movimento com fluidez muito superior à do vídeo; e telas de alta resolução são ajustadas pela própria placa de vídeo do dispositivo, mantendo nitidez com baixo custo. O resultado é uma experiência de acesso remoto responsiva e estável mesmo em estações modestas. Em versão beta: nesta etapa o controle opera sobre o monitor principal do dispositivo, e a indicação visual local de sessão controlada na estação chega na etapa seguinte do roadmap.",
    },
    en: {
      title: "Mouse and keyboard remote control, and much smoother viewing",
      description: "The remote desktop is no longer view-only: the operator now controls the Windows workstation's mouse and keyboard directly from the browser. Protection is by design — every session starts read-only and control is only enabled by the operator's explicit choice each session, with a specific permission separate from viewing and audit logging at each transition; clicks, keystrokes, and scrolling travel over the existing encrypted channel, with no new network requirement on the device. The same version transforms viewing fluidity: screen capture now uses Windows' native composition mechanism, eliminating image tearing and drastically reducing processor usage on the device — at idle the streaming consumes virtually no CPU, and in motion the cost drops to a fraction of before; the mouse cursor is transmitted on its own channel and redrawn in the browser with its real image, tracking movement far more smoothly than video; and high-resolution screens are scaled by the device's own GPU, keeping sharpness at low cost. The result is a responsive, stable remote access experience even on modest workstations. In beta: at this stage control operates on the device's primary monitor, and the local visual indication of a controlled session on the workstation arrives in the next roadmap slice.",
    },
  },
  {
    version: "0.5.0",
    pt: {
      title: "Streaming em vídeo H.264: banda cerca de 30 vezes menor e visualização mais fluida",
      description: "O desktop remoto muda de tecnologia de transporte: a visualização da tela deixa de transmitir imagens estáticas em sequência e passa a enviar vídeo de verdade, codificado em H.264 no próprio dispositivo — com aceleração de hardware da plataforma em estações Windows — e entregue ao navegador por WebRTC, o mesmo padrão das plataformas profissionais de videoconferência. Na validação em campo, o consumo de banda caiu cerca de 30 vezes na mesma estação em conteúdo ativo, com visualização mais fluida e estável: o acompanhamento remoto passa a ser confortável mesmo em links modestos e deixa de pressionar a rede do cliente. Toda a governança permanece inalterada — mesma permissão específica, política de consentimento/indicação local, auditoria de início e encerramento e nenhuma gravação das imagens. Dispositivos com agentes de versões anteriores continuam funcionando pelo mecanismo legado até serem atualizados, sem nenhuma ação do operador, e o console passa a permitir escolher explicitamente o codec de preferência por sessão. Esta versão inclui ainda correções importantes de empacotamento nos instaladores Windows: a atualização passa a substituir os executáveis de forma confiável em todos os cenários — inclusive quando o dispositivo ainda não concluiu o registro inicial — eliminando uma falha que podia reverter silenciosamente upgrades manuais, e os executáveis passam a exibir a versão do produto nas propriedades do Windows.",
    },
    en: {
      title: "H.264 video streaming: roughly 30 times less bandwidth and smoother viewing",
      description: "Remote desktop changes transport technology: screen viewing stops transmitting a sequence of static images and starts sending real video, H.264-encoded on the device itself — with platform hardware acceleration on Windows workstations — and delivered to the browser over WebRTC, the same standard used by professional videoconferencing platforms. In field validation, bandwidth usage dropped about 30x on the same workstation under active content, with smoother and more stable viewing: remote monitoring becomes comfortable even on modest links and stops pressuring the customer network. All governance remains unchanged — same specific permission, local consent/indication policy, start-and-end audit logging, and no image recording. Devices with earlier agent versions keep working through the legacy mechanism until updated, with no operator action, and the console now lets you explicitly choose the preferred codec per session. This version also includes important packaging fixes in the Windows installers: the update now reliably replaces executables in all scenarios — including when the device has not yet completed initial registration — eliminating a failure that could silently revert manual upgrades, and executables now display the product version in Windows properties.",
    },
  },
  {
    version: "0.4.1",
    pt: {
      title: "Correções do streaming e descontinuação do modo Wayland por portal",
      description: "Correções da primeira semana de validação em campo do desktop remoto: o ajuste ao vivo de taxa e qualidade, que deveria regular a sessão em curso, a encerrava por um defeito interno dos helpers de captura — agora os ajustes do operador se aplicam em tempo real sem interromper a visualização, e nenhum processo de captura permanece ativo no dispositivo após o encerramento da sessão. Esta versão também descontinua o streaming contínuo em sessões Linux/Wayland pelo portal do sistema: a validação em campo demonstrou que o uso contínuo da interface de captura ocasional da plataforma desestabiliza um componente do próprio GNOME — comportamento inaceitável em dispositivos de usuários. O streaming em Wayland retorna quando a implementação pelo mecanismo legítimo da plataforma (PipeWire) estiver concluída; estações Windows e Linux com sessões X11 não são afetadas e a captura de tela estática em Wayland permanece plenamente disponível.",
    },
    en: {
      title: "Streaming fixes and discontinuation of Wayland portal mode",
      description: "Fixes from the first week of field validation of remote desktop: live rate and quality adjustment, which should regulate the ongoing session, was ending it due to an internal defect in the capture helpers — now operator adjustments apply in real time without interrupting viewing, and no capture process remains active on the device after the session ends. This version also discontinues continuous streaming on Linux/Wayland sessions through the system portal: field validation showed that continuous use of the platform's occasional-capture interface destabilizes a GNOME component itself — unacceptable behavior on user devices. Wayland streaming returns when implementation through the platform's legitimate mechanism (PipeWire) is complete; Windows workstations and Linux X11 sessions are unaffected, and static screen capture on Wayland remains fully available.",
    },
  },
  {
    version: "0.4.0",
    pt: {
      title: "Visualização remota da área de trabalho em tempo real",
      description: "Primeira etapa do desktop remoto completo: o operador passa a ver a tela do dispositivo em tempo real diretamente no navegador, na guia de controle remoto — em estações Windows e em Linux com sessões X11. (Nas sessões Wayland modernas o streaming contínuo foi descontinuado já na 0.4.1 por segurança da plataforma; a captura de tela estática permanece disponível nelas.) O streaming é inteligente: somente as regiões da tela que mudam são transmitidas, com qualidade e taxa de quadros ajustáveis ao vivo pelo operador e ajuste automático quando a conexão não acompanha. Toda a governança do produto se aplica: a visualização exige a mesma permissão específica da captura de tela, respeita a política de consentimento/indicação local vigente no dispositivo, é auditada em início e encerramento, e nenhuma imagem é gravada no servidor ou no navegador — os frames existem apenas em memória durante a transmissão. Encerrar a visualização interrompe imediatamente a captura no dispositivo. Nesta etapa a sessão é somente de visualização; o controle de mouse e teclado chega na próxima fatia do roadmap.",
    },
    en: {
      title: "Real-time remote desktop viewing",
      description: "First stage of the complete remote desktop: the operator now sees the device screen in real time directly in the browser, on the remote control tab — on Windows workstations and Linux with X11 sessions. (On modern Wayland sessions, continuous streaming was discontinued already in 0.4.1 for platform safety; static screen capture remains available on them.) Streaming is smart: only screen regions that change are transmitted, with quality and frame rate adjustable live by the operator and automatic adjustment when the connection can't keep up. All product governance applies: viewing requires the same specific permission as screen capture, respects the local consent/indication policy in force on the device, is audited at start and end, and no image is recorded on the server or in the browser — frames exist only in memory during transmission. Ending the viewing immediately stops capture on the device. At this stage the session is view-only; mouse and keyboard control arrives in the next roadmap slice.",
    },
  },
  {
    version: "0.2.31",
    pt: {
      title: "Console mais ágil no dia a dia e último usuário confiável em Linux",
      description: "Melhorias de uso contínuo no console administrativo: a lista de dispositivos ganhou a preferência por usuário para abrir as páginas dos dispositivos em nova guia ou na guia atual, e páginas abertas em nova guia deixam de exibir o botão de voltar; em telas estreitas, a lista passa a mostrar apenas as informações essenciais de cada dispositivo e a página do dispositivo reduz os botões de recursos e as guias a ícones, eliminando a rolagem horizontal. O explorador de arquivos agora escolhe a unidade de discos Windows em uma lista das letras disponíveis — sem digitação manual — e deixa de misturar transferências de outros dispositivos nas listas da página de cada máquina. Esta versão corrige ainda a exibição do último usuário logado em distribuições Linux atuais: o systemd recente não grava mais o registro histórico de logins utmp/wtmp, e o agente passa a derivar o dado da sessão viva mais recente reportada pelo systemd-logind.",
    },
    en: {
      title: "A nimbler day-to-day console and a reliable last user on Linux",
      description: "Continuous-use improvements in the administrative console: the device list gained a per-user preference to open device pages in a new tab or the current tab, and pages opened in a new tab no longer show the back button; on narrow screens, the list now shows only each device's essential information and the device page reduces feature buttons and tabs to icons, eliminating horizontal scrolling. The file explorer now picks the Windows drive from a list of available letters — no manual typing — and stops mixing transfers from other devices into each machine's page lists. This version also fixes display of the last logged-in user on current Linux distributions: recent systemd no longer writes the historical utmp/wtmp login record, and the agent now derives the data from the most recent live session reported by systemd-logind.",
    },
  },
  {
    version: "0.2.30",
    pt: {
      title: "Captura de tela em Linux/Wayland pelo portal do sistema",
      description: "A captura de área de trabalho em Linux passa a funcionar nas sessões Wayland modernas — o cenário padrão do Ubuntu corporativo — através do portal XDG, o mecanismo legítimo que a plataforma GNOME reserva para captura, implementado no próprio agente sem nenhuma dependência de pacotes no dispositivo. O agente conversa diretamente com o portal da sessão, registra a permissão de captura de forma persistente e obtém a imagem sem nenhuma interação na máquina, mantendo a política de consentimento do DMC como camada de autorização efetiva. Nas versões atuais do GNOME, ferramentas clássicas como o gnome-screenshot deixaram de funcionar por restrição deliberada da plataforma; o portal passa a ser o método automático prioritário em Wayland, também selecionável manualmente pelo operador. Esta versão corrige ainda a gravação da política de consentimento por dispositivo no console, que era rejeitada por uma dupla serialização do pedido.",
    },
    en: {
      title: "Screen capture on Linux/Wayland through the system portal",
      description: "Desktop capture on Linux now works on modern Wayland sessions — the default scenario for corporate Ubuntu — through the XDG portal, the legitimate mechanism the GNOME platform reserves for capture, implemented in the agent itself with no package dependency on the device. The agent talks directly to the session portal, persistently registers capture permission, and obtains the image with no interaction on the machine, keeping the DMC consent policy as the effective authorization layer. On current GNOME versions, classic tools like gnome-screenshot stopped working due to a deliberate platform restriction; the portal becomes the preferred automatic method on Wayland, also manually selectable by the operator. This version also fixes saving the per-device consent policy in the console, which was being rejected by a double serialization of the request.",
    },
  },
  {
    version: "0.2.29",
    pt: {
      title: "Presença online/offline confiável após reinício do servidor",
      description: "Correção de consistência operacional na presença dos dispositivos: o servidor passa a reconciliar na inicialização qualquer dispositivo que tenha ficado persistido como online sem uma sessão real de agente, evitando que máquinas desligadas continuem aparecendo como disponíveis após queda de energia, encerramento abrupto ou reinício do servidor. O encerramento controlado do serviço também passa a fechar explicitamente as sessões websocket dos agentes e aguardar sua finalização por tempo limitado, permitindo que o estado offline seja gravado corretamente. Agentes ligados voltam a aparecer online automaticamente assim que reconectam e enviam o primeiro heartbeat.",
    },
    en: {
      title: "Reliable online/offline presence after server restart",
      description: "Operational consistency fix for device presence: on startup the server now reconciles any device left persisted as online without a real agent session, preventing powered-off machines from still appearing available after power loss, abrupt shutdown, or server restart. Controlled service shutdown also now explicitly closes agent websocket sessions and waits, bounded, for their completion, allowing offline state to be recorded correctly. Powered-on agents reappear online automatically as soon as they reconnect and send the first heartbeat.",
    },
  },
  {
    version: "0.2.28",
    pt: {
      title: "Consentimento local funcional em Linux e política por dispositivo",
      description: "O consentimento local em Linux foi reconstruído como diálogo nativo do próprio agente sobre o protocolo X11, com a descrição da operação, o solicitante, contagem regressiva visível e botões explícitos de permitir ou negar — sem depender de zenity/kdialog nem de nenhum pacote adicional, funcionando em sessões X11 e em Wayland através do Xwayland presente por padrão, com zenity/kdialog restantes apenas como contingência. Em paralelo, a política de consentimento ganhou exceção por dispositivo: administradores podem marcar servidores não supervisionados e terminais de monitoração em locais inacessíveis — que não têm usuário local para consentir — individualmente como desativados ou somente indicação, prevalecendo sobre a política global sem abrir mão da exigência de consentimento no restante do parque. Toda alteração de exceção é auditada e a gestão é restrita a administradores, na nova guia Consentimento local da área de trabalho do dispositivo.",
    },
    en: {
      title: "Working local consent on Linux and per-device policy",
      description: "Local consent on Linux was rebuilt as a native dialog in the agent itself over the X11 protocol, with the operation description, the requester, a visible countdown, and explicit allow/deny buttons — without depending on zenity/kdialog or any additional package, working on X11 sessions and on Wayland through the Xwayland present by default, with zenity/kdialog remaining only as a fallback. In parallel, the consent policy gained a per-device exception: administrators can mark unsupervised servers and monitoring terminals in inaccessible locations — which have no local user to consent — individually as disabled or indication-only, prevailing over the global policy without giving up the consent requirement on the rest of the fleet. Every exception change is audited and management is restricted to administrators, on the new Local consent tab of the device workspace.",
    },
  },
  {
    version: "0.2.27",
    pt: {
      title: "Captura Linux sem dependências e instalação remota assistida de ferramenta",
      description: "A captura de área de trabalho em Linux evolui em dois eixos. Em sessões X11, o agente passa a capturar nativamente pelo protocolo X11 implementado no próprio binário, sem exigir nenhuma ferramenta ou pacote instalado no dispositivo, executando dentro da sessão do usuário com as credenciais dela. Em distribuições com empacotamento apt — o cenário Ubuntu/Debian corporativo — o operador administrador pode instalar remotamente o gnome-screenshot pelo console, com confirmação explícita, whitelist restrita a esse único pacote, verificação pós-instalação pelo agente e auditoria completa; em sessões GNOME/Wayland, onde a plataforma não oferece captura silenciosa por desenho, essa ferramenta passa a viabilizar a visualização. O painel de captura agora sonda e exibe os mecanismos realmente disponíveis no dispositivo — tipo de sessão, ambiente de desktop, distribuição — e permite escolher o método de captura entre os utilizáveis, mantendo a seleção automática como padrão. Instalações remotas são restritas a administradores, auditadas e somente em memória no servidor.",
    },
    en: {
      title: "Dependency-free Linux capture and assisted remote tool installation",
      description: "Desktop capture on Linux evolves on two axes. On X11 sessions, the agent now captures natively through the X11 protocol implemented in the binary itself, requiring no tool or package installed on the device, running inside the user's session with their credentials. On distributions with apt packaging — the corporate Ubuntu/Debian scenario — an administrator operator can remotely install gnome-screenshot from the console, with explicit confirmation, a whitelist restricted to that single package, post-install verification by the agent, and full auditing; on GNOME/Wayland sessions, where the platform offers no silent capture by design, this tool now makes viewing viable. The capture panel now probes and displays the mechanisms actually available on the device — session type, desktop environment, distribution — and lets you choose the capture method among the usable ones, keeping automatic selection as the default. Remote installations are restricted to administrators, audited, and memory-only on the server.",
    },
  },
  {
    version: "0.2.26",
    pt: {
      title: "Captura estática autorizada da área de trabalho",
      description: "A área de trabalho dedicada do dispositivo passa a oferecer visualização remota por captura estática sob demanda em Windows e Linux. Cada imagem exige ação explícita e confirmação do operador, permissão granular de área de trabalho por papel, grupo ou computador individual, agente 0.2.26 ou superior e segue a política de indicação ou consentimento local da organização. No Windows, a captura usa um helper dentro da sessão interativa e falha de forma explícita em tela bloqueada ou desktop seguro; no Linux, o agente usa a sessão gráfica reportada pelo sistema e ferramentas legítimas disponíveis em X11/Wayland. O resultado JPEG fica somente em memória do servidor por poucos minutos, nunca é gravado no banco ou em disco, e solicitação, resultado e acesso à imagem são auditados. Esta primeira etapa não é streaming contínuo nem controle de mouse e teclado; ela estabelece a base segura de captura, privacidade e autorização para o desktop remoto completo.",
    },
    en: {
      title: "Authorized static desktop capture",
      description: "The dedicated device workspace now offers remote viewing by on-demand static capture on Windows and Linux. Each image requires explicit operator action and confirmation, granular desktop permission by role, group, or individual computer, agent 0.2.26 or later, and follows the organization's local indication or consent policy. On Windows, capture uses a helper inside the interactive session and fails explicitly on a locked screen or secure desktop; on Linux, the agent uses the graphical session reported by the system and legitimate tools available on X11/Wayland. The resulting JPEG stays only in server memory for a few minutes, is never written to the database or disk, and request, result, and image access are audited. This first stage is neither continuous streaming nor mouse and keyboard control; it establishes the safe capture, privacy, and authorization base for the complete remote desktop.",
    },
  },
  {
    version: "0.2.25",
    pt: {
      title: "Novidades da atualização e escala temporal dos gráficos",
      description: "Quando uma nova versão do servidor DMC é detectada, o aviso na Visão geral e a área de atualização em Configurações passam a oferecer um link direto para esta página pública de evolução, permitindo conferir as novidades antes de confirmar a atualização. No Monitor de recursos, os gráficos de linha passam a informar horário inicial e final, quantidade de amostras e duração real da janela exibida — por exemplo, 60 amostras ao longo de 59 minutos — e os pontos passam a ser posicionados proporcionalmente aos horários reportados pelo agente, tornando lacunas ou intervalos irregulares mais compreensíveis. A mudança é de apresentação e não altera coleta, retenção ou permissões.",
    },
    en: {
      title: "Update highlights and the time scale of charts",
      description: "When a new DMC server version is detected, the notice on the Overview and the update area in Settings now offer a direct link to this public evolution page, letting you check what's new before confirming the update. In the Resource Monitor, line charts now report start and end times, sample count, and the real duration of the displayed window — for example, 60 samples over 59 minutes — and points are now positioned proportionally to the times reported by the agent, making gaps or irregular intervals easier to understand. The change is presentational and does not alter collection, retention, or permissions.",
    },
  },
  {
    version: "0.2.24",
    pt: {
      title: "Acesso remoto autorizado, consentimento local e implantação SSH verificada",
      description: "Terminal remoto e execução de comandos passam a ter controle de acesso próprio por papel, grupo de dispositivos ou computador individual, separados das permissões de arquivos. Administradores definem concessões e exceções na página de permissões; operadores começam sem acesso e visualizadores não recebem ações de controle. Configurações ganha política de indicação ou consentimento local na sessão gráfica do dispositivo: a organização pode apenas avisar o usuário presente ou exigir aprovação antes de terminal/comandos, com agentes antigos bloqueados para não contornarem a política. Na implantação remota Linux, o fingerprint da host key SSH precisa ser conferido e aprovado antes da instalação, impedindo substituição silenciosa do destino; lotes interrompidos por reinício do servidor agora podem ser retomados manualmente somente nos dispositivos incertos, preservando resultados já conhecidos.",
    },
    en: {
      title: "Authorized remote access, local consent and verified SSH deployment",
      description: "Remote terminal and command execution now get their own access control by role, device group, or individual computer, separate from file permissions. Administrators define grants and exceptions on the permissions page; operators start with no access and viewers get no control actions. Settings gains a local indication or consent policy on the device's graphical session: the organization can merely warn the present user or require approval before terminal/commands, with old agents blocked so they cannot bypass the policy. In Linux remote deployment, the SSH host key fingerprint must be reviewed and approved before installation, preventing silent target substitution; batches interrupted by a server restart can now be manually resumed only on uncertain devices, preserving already-known results.",
    },
  },
  {
    version: "0.2.24",
    pt: {
      title: "Correção da instalação remota WinRM",
      description: "Correção de um defeito que impedia a execução do instalador na implantação remota pelo método WinRM: a etapa de instalação era abortada por erro de sintaxe antes de começar, fazendo a retentativa falhar imediatamente após a cópia do pacote. Com a correção, o fluxo completo de instalação remota — cópia por pull com verificação de integridade, instalação silenciosa e verificação do serviço — passa a executar de ponta a ponta.",
    },
    en: {
      title: "WinRM remote installation fix",
      description: "Fix for a defect that prevented the installer from running in remote deployment via the WinRM method: the installation step was aborted by a syntax error before starting, causing the retry to fail immediately after the package copy. With the fix, the complete remote installation flow — pull copy with integrity verification, silent install, and service verification — now runs end to end.",
    },
  },
  {
    version: "0.2.23",
    pt: {
      title: "Retentativa de instalações remotas sem sucesso",
      description: "Lotes de implantação remota que terminaram com dispositivos sem sucesso passam a oferecer o botão Tentar novamente no acompanhamento: um novo lote é criado somente com os computadores que falharam, foram interrompidos ou cancelados, reutilizando endereços, portas, usuários e métodos de conexão originais — dispositivos instalados com sucesso nunca são repetidos. Como as credenciais de implantação são efêmeras por segurança e nunca ficam gravadas no servidor, elas são solicitadas novamente a cada retentativa. A operação é restrita a administradores e fica registrada na auditoria com vínculo ao lote de origem.",
    },
    en: {
      title: "Retry for unsuccessful remote installations",
      description: "Remote deployment batches that finished with unsuccessful devices now offer a Try again button in the tracking: a new batch is created containing only the computers that failed, were interrupted, or were canceled, reusing the original addresses, ports, users, and connection methods — successfully installed devices are never repeated. Since deployment credentials are ephemeral for security and never stored on the server, they are requested again on each retry. The operation is restricted to administrators and recorded in the audit with a link to the source batch.",
    },
  },
  {
    version: "0.2.22",
    pt: {
      title: "Implantação remota WinRM confiável, cancelamento de lotes e reinício do servidor",
      description: "A instalação remota de agentes Windows pelo método WinRM foi corrigida de forma estrutural: o pacote deixou de ser transmitido pelo canal WinRM — o que podia paralisar lotes na cópia por horas — e passa a ser baixado pelo próprio dispositivo de destino diretamente do servidor DMC, com verificação de integridade SHA-256 contra o manifesto assinado antes da instalação. A página de implantação remota ganha o botão Cancelar lote: dispositivos ainda não iniciados não são instalados e os em andamento são interrompidos na primeira oportunidade, com aviso de que um instalador já em execução pode concluir no destino. Configurações ganha a opção de reiniciar o serviço do servidor pela interface, usando o gerenciador de serviços do Windows ou do Linux, útil para destravar situações operacionais sem acesso ao sistema operacional; tarefas em andamento são reconciliadas automaticamente na volta. As duas operações são restritas a administradores, exigem confirmação e ficam registradas na auditoria.",
    },
    en: {
      title: "Reliable WinRM remote deployment, batch cancellation and server restart",
      description: "Remote installation of Windows agents via the WinRM method was structurally fixed: the package is no longer transmitted over the WinRM channel — which could stall batches on the copy for hours — and is now downloaded by the target device itself directly from the DMC server, with SHA-256 integrity verification against the signed manifest before installation. The remote deployment page gains a Cancel batch button: devices not yet started are not installed and in-progress ones are interrupted at the first opportunity, with a notice that an installer already running may finish on the target. Settings gains the option to restart the server service from the interface, using the Windows or Linux service manager, useful to unlock operational situations without operating system access; in-progress tasks are automatically reconciled on return. Both operations are restricted to administrators, require confirmation, and are recorded in the audit.",
    },
  },
  {
    version: "0.2.21",
    pt: {
      title: "Controle de acesso granular a arquivos por usuário",
      description: "O console passa a oferecer a página Permissões de arquivos para administradores definirem exceções de acesso por usuário em grupos de dispositivos ou computadores individuais. Cada exceção pode negar acesso, permitir somente leitura ou permitir leitura e escrita. Exceções individuais prevalecem sobre regras de grupo, que por sua vez prevalecem sobre concessões base por papel; quando vários grupos se aplicam ao mesmo computador, a exceção mais restritiva vence. Administradores continuam com acesso completo, visualizadores têm escrita efetiva limitada a leitura e as políticas de diretórios continuam sendo uma proteção independente para todos. Alterações são auditadas e também passam a valer para trabalhos de arquivos ainda pendentes quando forem executados. Nesta etapa a matriz granular cobre somente o módulo de arquivos.",
    },
    en: {
      title: "Granular per-user file access control",
      description: "The console now offers the File permissions page for administrators to define per-user access exceptions on device groups or individual computers. Each exception can deny access, allow read-only, or allow read and write. Individual exceptions prevail over group rules, which in turn prevail over role-based base grants; when several groups apply to the same computer, the most restrictive exception wins. Administrators keep full access, viewers have effective write limited to read, and directory policies remain an independent protection for everyone. Changes are audited and also take effect for pending file jobs when they run. At this stage the granular matrix covers only the file module.",
    },
  },
  {
    version: "0.2.20",
    pt: {
      title: "Grupos de dispositivos como fundação do controle de acesso granular",
      description: "O console passa a permitir criar, editar e excluir grupos manuais de dispositivos, associar cada computador a um ou vários grupos e filtrar ou identificar esses grupos diretamente na lista de dispositivos. As alterações são restritas a administradores e registradas em auditoria. Nesta etapa os grupos ainda não alteram permissões: eles criam o escopo organizacional sobre o qual as futuras concessões por técnico serão aplicadas, com precedência de exceções individuais sobre regras de grupo e políticas base por papel.",
    },
    en: {
      title: "Device groups as the foundation of granular access control",
      description: "The console now lets you create, edit, and delete manual device groups, associate each computer with one or several groups, and filter or identify those groups directly in the device list. Changes are restricted to administrators and recorded in audit. At this stage groups do not yet alter permissions: they create the organizational scope over which future per-technician grants will be applied, with individual exceptions taking precedence over group rules and role-based base policies.",
    },
  },
  {
    version: "0.2.19",
    pt: {
      title: "Bloqueio remoto básico de sessões",
      description: "O dashboard do dispositivo passa a oferecer aos administradores uma ação confirmada e auditada para bloquear sessões gráficas em Windows e Linux. Em Windows, o agente usa o mecanismo legítimo de bloqueio de estação de trabalho dentro das sessões interativas; aplicativos continuam abertos e o usuário desbloqueia localmente com suas credenciais, pois não existe desbloqueio remoto legítimo equivalente. Em Linux, o agente usa o systemd-logind para sinalizar bloqueio ou desbloqueio somente para sessões compatíveis, dependendo do ambiente gráfico. O recurso é uma ação operacional pontual — não é anti-roubo, não mantém contenção contínua e não contorna credenciais locais.",
    },
    en: {
      title: "Basic remote session locking",
      description: "The device dashboard now offers administrators a confirmed, audited action to lock graphical sessions on Windows and Linux. On Windows, the agent uses the legitimate workstation-lock mechanism inside interactive sessions; applications stay open and the user unlocks locally with their credentials, since there is no equivalent legitimate remote unlock. On Linux, the agent uses systemd-logind to signal lock or unlock only for supported sessions, depending on the graphical environment. The feature is a one-off operational action — it is not anti-theft, maintains no continuous containment, and does not bypass local credentials.",
    },
  },
  {
    version: "0.2.18",
    pt: {
      title: "Consulta remota de logs do Windows e Linux",
      description: "O dashboard do dispositivo passa a oferecer um cartão de logs do sistema para consultas sob demanda. Em Windows, agentes atualizados leem o Event Viewer; em Linux, o journald. Administradores podem filtrar por período, canal, severidade, fonte e texto, acompanhar a execução e expandir cada evento com metadados. O servidor medeia o acesso, limita entradas e varredura, registra a operação em auditoria sem gravar os filtros livres e mantém os resultados somente em memória por poucos minutos — o conteúdo dos logs não é persistido no banco nem enviado ao portal. A consulta exige agente Windows ou Linux 0.2.18 ou superior; coleta contínua, histórico e suporte a macOS permanecem fora desta etapa.",
    },
    en: {
      title: "Remote query of Windows and Linux logs",
      description: "The device dashboard now offers a system logs card for on-demand queries. On Windows, updated agents read the Event Viewer; on Linux, journald. Administrators can filter by period, channel, severity, source, and text, follow the execution, and expand each event with metadata. The server brokers access, caps entries and scan size, records the operation in audit without storing free-form filters, and keeps results in memory only for a few minutes — log content is not persisted to the database or sent to the portal. Queries require Windows or Linux agent 0.2.18 or later; continuous collection, history, and macOS support remain out of this stage.",
    },
  },
  {
    version: "0.2.17",
    pt: {
      title: "Cartões expansíveis sem duplicação visual",
      description: "O dashboard do dispositivo passa a ocultar o resumo compacto quando um cartão é expandido, evitando que CPU, memória, GPU e outras contagens ou condições apareçam duplicadas acima do detalhamento técnico. O resumo continua disponível no cartão recolhido e volta a ser exibido ao fechar a expansão; a mudança é apenas de apresentação e não altera coleta, permissões ou dados transmitidos.",
    },
    en: {
      title: "Expandable cards without visual duplication",
      description: "The device dashboard now hides the compact summary when a card is expanded, preventing CPU, memory, GPU, and other counts or conditions from appearing duplicated above the technical detail. The summary remains available on the collapsed card and returns when the expansion is closed; the change is presentational only and does not alter collection, permissions, or transmitted data.",
    },
  },
  {
    version: "0.2.16",
    pt: {
      title: "Gerenciamento inicial de programas de inicialização",
      description: "O dashboard do dispositivo passa a incluir um cartão de inicialização com programas que entram automaticamente no logon ou na inicialização, identificando escopo sistema/usuário, mecanismo, origem e estado. Em Windows, agentes atualizados cobrem entradas Run/RunOnce do Registro; em Linux, arquivos XDG autostart. Administradores podem habilitar ou desabilitar somente entradas reversíveis, mediante confirmação e auditoria, sem excluir arquivos ou alterar tarefas agendadas. Fontes ainda não cobertas são declaradas na interface, e linhas de comando — que podem conter argumentos sensíveis — ficam visíveis apenas para administradores.",
    },
    en: {
      title: "Initial startup program management",
      description: "The device dashboard now includes a startup card with programs that launch automatically at logon or boot, identifying system/user scope, mechanism, origin, and state. On Windows, updated agents cover Registry Run/RunOnce entries; on Linux, XDG autostart files. Administrators can enable or disable only reversible entries, subject to confirmation and audit, without deleting files or altering scheduled tasks. Sources not yet covered are declared in the interface, and command lines — which may contain sensitive arguments — are visible only to administrators.",
    },
  },
  {
    version: "0.2.15",
    pt: {
      title: "Dashboard expansível do dispositivo",
      description: "O Monitor de recursos foi reorganizado como uma visão geral operacional do dispositivo, com cartões resumidos para desempenho, armazenamento, rede, sistema, hardware, usuários e serviços. Indicadores críticos passam a aparecer diretamente no resumo por cores de saúde, mini-gráficos e contagens, enquanto tabelas detalhadas, inventário de hardware, processos, temperaturas, telas e teste de velocidade ficam disponíveis ao expandir cada cartão com uma animação acessível. Nenhum dado novo é coletado do dispositivo; a melhoria organiza as informações existentes para reduzir ruído visual sem sacrificar profundidade técnica.",
    },
    en: {
      title: "Expandable device dashboard",
      description: "The Resource Monitor was reorganized as an operational overview of the device, with summary cards for performance, storage, network, system, hardware, users, and services. Critical indicators now appear directly in the summary via health colors, mini-charts, and counts, while detailed tables, hardware inventory, processes, temperatures, screens, and speed test remain available by expanding each card with an accessible animation. No new data is collected from the device; the improvement organizes existing information to reduce visual noise without sacrificing technical depth.",
    },
  },
  {
    version: "0.2.14",
    pt: {
      title: "Inventário ampliado de hardware interno e externo",
      description: "O Monitor de recursos passa a apresentar um inventário detalhado de componentes internos e periféricos reportados pelo sistema operacional, incluindo BIOS/UEFI, placa-mãe, processador, módulos de memória, GPU/NPU, armazenamento, rede, monitores, USB, entrada, áudio, impressoras, câmeras, Bluetooth, biometria, bateria, sensores e TPM quando disponíveis. Windows usa WMI/CIM e dispositivos PnP; Linux usa sysfs, DMI/dmidecode, PCI, USB, ALSA e fontes nativas equivalentes. Cada componente pode ser pesquisado e expandido com propriedades técnicas, enquanto fontes indisponíveis e atributos não expostos são indicados explicitamente em vez de simulados.",
    },
    en: {
      title: "Expanded inventory of internal and external hardware",
      description: "The Resource Monitor now presents a detailed inventory of internal components and peripherals reported by the operating system, including BIOS/UEFI, motherboard, processor, memory modules, GPU/NPU, storage, network, monitors, USB, input, audio, printers, cameras, Bluetooth, biometrics, battery, sensors, and TPM when available. Windows uses WMI/CIM and PnP devices; Linux uses sysfs, DMI/dmidecode, PCI, USB, ALSA, and equivalent native sources. Each component can be searched and expanded with technical properties, while unavailable sources and unexposed attributes are explicitly indicated instead of simulated.",
    },
  },
  {
    version: "0.2.13",
    pt: {
      title: "Teste de velocidade entre dispositivo e servidor DMC",
      description: "O Monitor de recursos passa a oferecer medição explícita da velocidade do canal entre o dispositivo e o servidor DMC, útil para diagnosticar terminal, transferências de arquivos e a futura experiência de desktop remoto. Administradores confirmam a execução, escolhem duração e limite de dados por direção, acompanham download/upload em andamento e podem cancelar o teste. A medição usa dados sintéticos pelo canal já autenticado, não depende de internet externa, informa latência estimada e throughput observado, registra a operação na auditoria e deixa claro que o resultado representa o canal DMC — não necessariamente a capacidade total da rede ou da internet.",
    },
    en: {
      title: "Speed test between device and DMC server",
      description: "The Resource Monitor now offers an explicit measurement of channel speed between the device and the DMC server, useful for diagnosing the terminal, file transfers, and the future remote desktop experience. Administrators confirm execution, choose duration and data limit per direction, follow ongoing download/upload, and can cancel the test. Measurement uses synthetic data over the already-authenticated channel, does not depend on external internet, reports estimated latency and observed throughput, logs the operation in the audit, and makes clear that the result represents the DMC channel — not necessarily total network or internet capacity.",
    },
  },
  {
    version: "0.2.12",
    pt: {
      title: "Processos, serviços, telas e temperaturas no monitoramento",
      description: "O Monitor de recursos passa a exibir os processos de maior consumo de CPU e memória, os serviços do sistema com estado e tipo de inicialização — com pesquisa e contagem de serviços em execução — e as telas conectadas com resolução e taxa de atualização de cada monitor. Em Linux, sensores de temperatura expostos pelo sistema também passam a ser exibidos; no Windows, onde não existe fonte confiável de temperaturas sem drivers do fabricante, a interface informa a limitação em vez de simular valores.",
    },
    en: {
      title: "Processes, services, screens and temperatures in monitoring",
      description: "The Resource Monitor now displays the top CPU- and memory-consuming processes, system services with state and startup type — with search and running-service counts — and connected screens with each monitor's resolution and refresh rate. On Linux, temperature sensors exposed by the system are now displayed too; on Windows, where there is no reliable temperature source without vendor drivers, the interface states the limitation instead of simulating values.",
    },
  },
  {
    version: "0.2.11",
    pt: {
      title: "GPU, tipo de armazenamento e boot no monitoramento",
      description: "O Monitor de recursos passa a exibir painel de GPUs e aceleradores com utilização e memória de vídeo quando a plataforma as expõe — Windows usa contadores nativos do sistema e nvidia-smi quando presente, Linux usa sysfs e nvidia-smi —, além de detectar NPUs como Intel AI Boost em melhor esforço. O inventário passa a identificar o tipo de cada dispositivo físico de armazenamento (disco rígido, SSD, NVMe ou eMMC) com sua capacidade e volumes associados, e o cartão de sistema passa a mostrar há quanto tempo o dispositivo está ligado e desde quando. Quando uma medida não é exposta pela plataforma, a interface informa a limitação em vez de simular valores.",
    },
    en: {
      title: "GPU, storage type and boot in monitoring",
      description: "The Resource Monitor now displays a GPU and accelerator panel with utilization and video memory when the platform exposes them — Windows uses native system counters and nvidia-smi when present, Linux uses sysfs and nvidia-smi — in addition to detecting NPUs such as Intel AI Boost on a best-effort basis. The inventory now identifies the type of each physical storage device (hard disk, SSD, NVMe, or eMMC) with its capacity and associated volumes, and the system card now shows how long the device has been on and since when. When a measurement is not exposed by the platform, the interface states the limitation instead of simulating values.",
    },
  },
  {
    version: "0.2.10",
    pt: {
      title: "Usuários e sessões no monitoramento",
      description: "A lista de dispositivos passa a mostrar o último usuário interativo conhecido quando o sistema operacional fornece essa informação, e o Monitor de recursos passa a exibir sessões de usuários reportadas pelo agente. Em Windows, sessões ativas e desconectadas são identificadas pelas APIs nativas de sessões; em Linux, a coleta usa systemd-logind e utilitários do sistema quando disponíveis. Quando uma plataforma não expõe algum dado — como sessões desconectadas em Linux — a interface informa a limitação em vez de simular valores.",
    },
    en: {
      title: "Users and sessions in monitoring",
      description: "The device list now shows the last known interactive user when the operating system provides that information, and the Resource Monitor now displays user sessions reported by the agent. On Windows, active and disconnected sessions are identified through the native session APIs; on Linux, collection uses systemd-logind and system utilities when available. When a platform does not expose some data — such as disconnected sessions on Linux — the interface states the limitation instead of simulating values.",
    },
  },
  {
    version: "0.2.9",
    pt: {
      title: "Anotações operacionais do dispositivo",
      description: "A área de trabalho de cada dispositivo passa a incluir anotações compartilhadas pela equipe técnica, persistidas somente no servidor DMC e sem executar ações ou coletar dados no computador remoto. Administradores e operadores podem registrar contexto de suporte, pendências e orientações; operadores editam ou removem apenas as próprias anotações, enquanto administradores podem moderar todos os registros. Criação, alteração e exclusão ficam na auditoria da instalação.",
    },
    en: {
      title: "Device operational annotations",
      description: "Each device's workspace now includes annotations shared by the technical team, persisted only on the DMC server and without executing actions or collecting data on the remote computer. Administrators and operators can record support context, pending items, and guidance; operators edit or remove only their own annotations, while administrators can moderate all records. Creation, change, and deletion go into the installation's audit.",
    },
  },
  {
    version: "0.2.8",
    pt: {
      title: "Atualização assistida do servidor Linux",
      description: "Servidores DMC Linux amd64/arm64 passam a participar da mesma atualização assistida já disponível no Windows: a instalação detecta versões estáveis no portal, avisa o administrador e, somente após confirmação, baixa o DEB assinado, cria backup local de contingência e aplica a atualização por um helper systemd executado sob demanda. O helper revalida assinatura, versão, plataforma, integridade e metadados do pacote antes da instalação. Servidores Linux 0.2.7 precisam de uma última atualização manual para receber esse mecanismo.",
    },
    en: {
      title: "Assisted update of the Linux server",
      description: "Linux amd64/arm64 DMC servers now participate in the same assisted update already available on Windows: the installation detects stable versions on the portal, notifies the administrator and, only after confirmation, downloads the signed DEB, creates a local contingency backup, and applies the update through a systemd helper run on demand. The helper revalidates signature, version, platform, integrity, and package metadata before installation. Linux servers on 0.2.7 need one last manual update to receive this mechanism.",
    },
  },
  {
    version: "0.2.7",
    pt: {
      title: "Servidor DMC para Linux em pacote DEB",
      description: "O servidor self-hosted passa a ser distribuído também em pacotes DEB Linux amd64/arm64 com serviço systemd, usuário dedicado, console web embutido e pacotes compatíveis de agentes Windows/Linux. A instalação cria configuração e diretório de dados protegidos; upgrades do servidor Linux nesta etapa são manuais, por instalação de um DEB mais novo, sem autoatualização assistida.",
    },
    en: {
      title: "DMC server for Linux in DEB package",
      description: "The self-hosted server is now also distributed in Linux amd64/arm64 DEB packages with a systemd service, dedicated user, embedded web console, and compatible Windows/Linux agent packages. Installation creates a protected configuration and data directory; Linux server upgrades at this stage are manual, by installing a newer DEB, with no assisted self-update.",
    },
  },
  {
    version: "0.2.6",
    pt: {
      title: "Análise visual de uso de disco",
      description: "O explorador de arquivos passa a oferecer varredura sob demanda de unidades e pastas em agentes Windows e Linux atualizados, com progresso, cancelamento e um mapa visual proporcional que ajuda a identificar rapidamente os maiores consumidores de espaço. A análise lê somente metadados, não lê conteúdo de arquivos nem segue links simbólicos, respeita concessões e políticas de acesso, agrega áreas omitidas com transparência e avisa quando permissões ou limites tornam os totais parciais.",
    },
    en: {
      title: "Visual disk usage analysis",
      description: "The file explorer now offers on-demand scanning of drives and folders on updated Windows and Linux agents, with progress, cancellation, and a proportional visual map that helps quickly identify the largest space consumers. The analysis reads only metadata, reads no file contents and follows no symbolic links, respects grants and access policies, transparently aggregates omitted areas, and warns when permissions or limits make totals partial.",
    },
  },
  {
    version: "0.2.5",
    pt: {
      title: "Controle de acesso a arquivos e cópias mais fiéis",
      description: "O servidor passa a incluir administração de usuários locais com papéis administrador/operador/visualizador, concessões granulares de leitura e escrita por dispositivo e caminho, e políticas de diretórios permitidos ou bloqueados. Transferências de arquivos ganham escolha explícita entre falhar, substituir ou manter ambos em colisões, preservação de data de modificação e permissões representáveis, além de opção para renomear automaticamente nomes incompatíveis com Windows em cópias recursivas.",
    },
    en: {
      title: "File access control and more faithful copies",
      description: "The server now includes local user administration with administrator/operator/viewer roles, granular read and write grants per device and path, and allowed-or-blocked directory policies. File transfers gain explicit choice between failing, replacing, or keeping both on collisions, preservation of modification date and representable permissions, plus an option to automatically rename Windows-incompatible names in recursive copies.",
    },
  },
  {
    version: "0.2.4",
    pt: {
      title: "Explorador de arquivos mais produtivo e transferências retomáveis",
      description: "O console ganha árvore hierárquica de pastas, seleção múltipla Ctrl/Shift, exclusão recursiva confirmada e acompanhável, upload/download direto entre navegador e agentes, e retomada parcial de transferências entre agentes compatíveis. Cópias interrompidas passam a validar criptograficamente o prefixo já gravado antes de continuar, enquanto divergências, cancelamentos e agentes antigos preservam o comportamento seguro de reiniciar ou descartar o temporário.",
    },
    en: {
      title: "More productive file explorer and resumable transfers",
      description: "The console gains a hierarchical folder tree, Ctrl/Shift multi-selection, confirmed and trackable recursive deletion, direct upload/download between browser and agents, and partial resume of transfers between compatible agents. Interrupted copies now cryptographically validate the already-written prefix before continuing, while divergences, cancellations, and older agents preserve the safe behavior of restarting or discarding the temporary file.",
    },
  },
  {
    version: "0.2.3",
    pt: {
      title: "Painel administrativo interno do portal",
      description: "A operação da Anducore ganha uma área interna separada da conta do cliente, com usuários e sessões próprios, MFA obrigatório, papéis de consulta/operação, pesquisa de contas e instalações, visão de licenças/assinaturas/auditoria e revogação administrativa com step-up, motivo obrigatório e trilha de auditoria. O recurso não altera servidores nem agentes e prepara o portal para uma abertura pública mais segura.",
    },
    en: {
      title: "Portal internal admin panel",
      description: "Anducore operations gain an internal area separate from the customer account, with its own users and sessions, mandatory MFA, query/operation roles, account and installation search, license/subscription/audit views, and administrative revocation with step-up, mandatory reason, and audit trail. The feature changes neither servers nor agents and prepares the portal for a safer public opening.",
    },
  },
  {
    version: "0.2.2",
    pt: {
      title: "Console administrativo mais utilizável em smartphones",
      description: "A interface local do servidor passa a adaptar cabeçalhos, navegação, filtros, formulários, cartões, ações e diálogos para telas estreitas. O menu móvel, os alvos de toque, as folhas inferiores de confirmação, as listas de dispositivos/implantação, o explorador de arquivos e a área de trabalho do dispositivo foram ajustados para permitir triagem e ações operacionais pontuais sem rolagem horizontal da página inteira.",
    },
    en: {
      title: "More usable admin console on smartphones",
      description: "The server's local interface now adapts headers, navigation, filters, forms, cards, actions, and dialogs to narrow screens. The mobile menu, touch targets, bottom confirmation sheets, device/deployment lists, the file explorer, and the device workspace were adjusted to allow triage and one-off operational actions without whole-page horizontal scrolling.",
    },
  },
  {
    version: "0.2.1",
    pt: {
      title: "Ativação inicial simplificada",
      description: "Instaladores operacionais do servidor Windows passam a embutir a chave pública de verificação do portal de licenciamento, eliminando configuração manual antes da primeira ativação em novas instalações beta. A correção também documenta o desbloqueio de servidores instalados pela versão 0.2.0.",
    },
    en: {
      title: "Simplified initial activation",
      description: "Operational Windows server installers now embed the licensing portal's public verification key, eliminating manual configuration before first activation on new beta installations. The fix also documents the unblocking procedure for servers installed by version 0.2.0.",
    },
  },
  {
    version: "0.2.0",
    pt: {
      title: "Conta local, recuperação e implantação facilitada",
      description: "O servidor DMC passa a permitir edição de perfil/e-mail e alteração da própria senha, recuperação de acesso por e-mail quando SMTP está configurado, downloads autenticados de agentes pela interface local e geração auditada de CMD Windows pré-configurado. Códigos de ativação novos podem ser exibidos novamente com senha, MFA e auditoria, enquanto códigos antigos permanecem irrecuperáveis. A interface administrativa também ganha a base inicial de internacionalização com preferência persistente de idioma.",
    },
    en: {
      title: "Local account, recovery and easier deployment",
      description: "The DMC server now allows editing profile/e-mail and changing one's own password, access recovery by e-mail when SMTP is configured, authenticated agent downloads through the local interface, and audited generation of a pre-configured Windows CMD. New activation codes can be displayed again with password, MFA, and audit, while old codes remain unrecoverable. The administrative interface also gains the initial internationalization base with a persistent language preference.",
    },
  },
  {
    version: "0.1.44",
    pt: {
      title: "Inventário, navegação e proteção operacional refinados",
      description: "O inventário passa a identificar corretamente Windows 11 por build e a separar endereços IPv4/IPv6 por interface de rede, com rótulos de sistema operacional mais limpos. Os cartões da visão geral abrem a lista de dispositivos já filtrada, os indicadores de status ganham contraste, confirmações e entradas deixam popups nativos do navegador, o serviço do agente Windows passa a ter ACL explícita contra controle por usuários não administradores, e a operação do portal ganha monitoramento antecipado de CPU, memória, banco e armazenamento.",
    },
    en: {
      title: "Refined inventory, navigation and operational protection",
      description: "Inventory now correctly identifies Windows 11 by build and separates IPv4/IPv6 addresses per network interface, with cleaner operating system labels. Overview cards open the device list already filtered, status indicators gain contrast, confirmations and inputs leave native browser popups, the Windows agent service now has an explicit ACL against control by non-administrator users, and portal operations gain early monitoring of CPU, memory, database, and storage.",
    },
  },
  {
    version: "0.1.43",
    pt: {
      title: "Cópia recursiva persistente de pastas",
      description: "A cópia de pastas entre dispositivos passa a ser expandida e coordenada pelo servidor DMC, não mais pelo navegador. Trabalhos recursivos ficam persistidos, aguardam agentes offline, criam diretórios e enfileiram arquivos progressivamente, mostram contadores agregados, retomam expansões após reinício e podem ser cancelados por inteiro — a página pode ser fechada sem interromper a cópia.",
    },
    en: {
      title: "Persistent recursive folder copy",
      description: "Copying folders between devices is now expanded and coordinated by the DMC server, no longer by the browser. Recursive jobs stay persisted, wait for offline agents, create directories and enqueue files progressively, show aggregated counters, resume expansions after restart, and can be canceled wholesale — the page can be closed without interrupting the copy.",
    },
  },
  {
    version: "0.1.42",
    pt: {
      title: "Fila persistente de transferências de arquivos",
      description: "Transferências entre dispositivos passam a ser persistidas no servidor antes da execução, com histórico durável, estados de fila/execução, cancelamento de itens enfileirados e continuidade operacional: pedidos podem aguardar agentes offline e transferências interrompidas por desconexão ou reinício do servidor voltam automaticamente à fila para nova tentativa a partir do início do arquivo.",
    },
    en: {
      title: "Persistent file transfer queue",
      description: "Transfers between devices are now persisted on the server before execution, with durable history, queue/execution states, cancellation of queued items, and operational continuity: requests can wait for offline agents, and transfers interrupted by disconnection or server restart automatically return to the queue for retry from the start of the file.",
    },
  },
  {
    version: "0.1.41",
    pt: {
      title: "Atualização remota assinada de agentes Linux",
      description: "Agentes Linux amd64/arm64 passam a receber atualizações remotas assinadas pelo mesmo modelo dos agentes Windows, com verificação Ed25519, SHA-256, tamanho e anti-rollback. O servidor embute os DEBs por arquitetura, identifica a arquitetura de cada dispositivo, distribui o pacote correto e preserva identidade/configuração; a instalação remota SSH também passa a servir como caminho de migração de agentes Linux antigos sem apagar o registro existente.",
    },
    en: {
      title: "Signed remote update of Linux agents",
      description: "Linux amd64/arm64 agents now receive signed remote updates under the same model as Windows agents, with Ed25519, SHA-256, size, and anti-rollback verification. The server embeds DEBs per architecture, identifies each device's architecture, distributes the correct package, and preserves identity/configuration; remote SSH installation also now serves as a migration path for old Linux agents without erasing the existing record.",
    },
  },
  {
    version: "0.1.40",
    pt: {
      title: "Área de trabalho dedicada por dispositivo",
      description: "A lista de dispositivos agora é ordenável por colunas e cada dispositivo abre em uma nova guia do navegador com botões de recursos e guias internas persistentes. Monitoramento, terminal, comandos e explorador de arquivos ficam no mesmo espaço de trabalho; o explorador ganhou painel de pastas, segundo painel sob escolha e arrastar/soltar de arquivos ou pastas entre dispositivos.",
    },
    en: {
      title: "Dedicated workspace per device",
      description: "The device list is now sortable by columns and each device opens in a new browser tab with feature buttons and persistent internal tabs. Monitoring, terminal, commands, and file explorer live in the same workspace; the explorer gained a folders panel, a second panel on demand, and drag-and-drop of files or folders between devices.",
    },
  },
  {
    version: "0.1.39",
    pt: {
      title: "Explorador e transferência de arquivos",
      description: "O console passa a incluir um explorador com dois painéis para dispositivos Windows e Linux online, operações básicas de pastas/arquivos e cópia de arquivos individuais entre agentes com chunks verificados, escrita temporária, SHA-256, progresso e cancelamento.",
    },
    en: {
      title: "File explorer and transfer",
      description: "The console now includes a two-pane explorer for online Windows and Linux devices, basic folder/file operations, and single-file copies between agents with verified chunks, temporary write, SHA-256, progress, and cancellation.",
    },
  },
  {
    version: "0.1.38",
    pt: {
      title: "Progresso visível na atualização do servidor",
      description: "A autoatualização confirmada pelo administrador passa a mostrar barra de progresso do download, etapas de verificação e backup, tela de espera durante instalação/reinício e aviso obrigatório para recarregar a interface quando a nova versão estiver online.",
    },
    en: {
      title: "Visible progress in server update",
      description: "Administrator-confirmed self-update now shows a download progress bar, verification and backup stages, a waiting screen during install/restart, and a mandatory notice to reload the interface when the new version is online.",
    },
  },
  {
    version: "0.1.37",
    pt: {
      title: "Ajuste de interface na implantação remota",
      description: "Correção do exemplo de formato de usuário Windows no campo de credenciais (barra simples DOMINIO\\usuario).",
    },
    en: {
      title: "Interface fix in remote deployment",
      description: "Fix for the Windows user format example in the credentials field (single backslash DOMAIN\\user).",
    },
  },
  {
    version: "0.1.36",
    pt: {
      title: "Instalação remota SMB/RPC validada em produção",
      description: "Reescrita do controle remoto de serviços com cliente MSRPC nativo (modelo PsExec), validada de ponta a ponta contra Windows 11 real: cópia, instalação silenciosa e verificação do agente em menos de um minuto, com diagnóstico automático de credenciais inválidas versus bloqueio de UAC remoto.",
    },
    en: {
      title: "SMB/RPC remote installation validated in production",
      description: "Rewrite of remote service control with a native MSRPC client (PsExec model), validated end to end against real Windows 11: copy, silent install, and agent verification in under a minute, with automatic diagnosis of invalid credentials versus remote UAC blocking.",
    },
  },
  {
    version: "0.1.35",
    pt: {
      title: "Correção do método SMB/RPC",
      description: "Correção crítica na sessão SMB da instalação remota (uso da API nativa WNetAddConnection2), validada ponta a ponta contra destino Windows real, e simplificação dos rótulos de sistema operacional na implantação.",
    },
    en: {
      title: "SMB/RPC method fix",
      description: "Critical fix in the remote-installation SMB session (use of the native WNetAddConnection2 API), validated end to end against a real Windows target, and simplification of operating system labels in deployment.",
    },
  },
  {
    version: "0.1.34",
    pt: {
      title: "Instalação remota Windows sem WinRM (SMB/RPC)",
      description: "Novo método SMB/RPC estilo PsExec para instalar o agente em destinos Windows onde o WinRM não pode ser habilitado: cópia pelo compartilhamento administrativo e serviço remoto via RPC na porta 445, selecionável por lote na página de implantação.",
    },
    en: {
      title: "Remote Windows installation without WinRM (SMB/RPC)",
      description: "New PsExec-style SMB/RPC method to install the agent on Windows targets where WinRM cannot be enabled: copy via administrative share and remote service via RPC on port 445, selectable per batch on the deployment page.",
    },
  },
  {
    version: "0.1.33",
    pt: {
      title: "Diagnóstico claro na instalação remota",
      description: "Falhas de implantação remota passam a explicar a causa provável e a correção: WinRM/SSH desabilitado, firewall, HTTPS inexistente por padrão, credenciais ou privilégios insuficientes, problemas de DNS e de certificado.",
    },
    en: {
      title: "Clear diagnosis in remote installation",
      description: "Remote deployment failures now explain the likely cause and the fix: disabled WinRM/SSH, firewall, no default HTTPS, insufficient credentials or privileges, DNS and certificate problems.",
    },
  },
  {
    version: "0.1.32",
    pt: {
      title: "Instalação remota de agentes",
      description: "O servidor passa a instalar o agente remotamente em lote nos dispositivos da rede: basta informar nomes ou IPs e credenciais com permissão de instalação. Windows é atendido via WinRM e Linux via SSH, com credenciais efêmeras que nunca são armazenadas e aprovação manual preservada.",
    },
    en: {
      title: "Remote agent deployment",
      description: "The server now remotely installs the agent in batches on network devices: just provide names or IPs and credentials with installation permission. Windows is served via WinRM and Linux via SSH, with ephemeral credentials that are never stored and manual approval preserved.",
    },
  },
  {
    version: "0.1.31",
    pt: {
      title: "Autoatualização assistida do servidor",
      description: "Servidores Windows x64 ativados passam a identificar novas versões estáveis no portal, avisar o administrador no painel e, após confirmação, baixar pacote assinado, validar integridade, criar backup local de contingência e aplicar a atualização automaticamente.",
    },
    en: {
      title: "Assisted server self-update",
      description: "Activated Windows x64 servers now identify new stable versions on the portal, notify the administrator on the dashboard and, after confirmation, download the signed package, validate integrity, create a local contingency backup, and apply the update automatically.",
    },
  },
  {
    version: "0.1.30",
    pt: {
      title: "Preservação de configuração em upgrades",
      description: "Correção crítica: o instalador do servidor preserva o arquivo de configuração em atualizações, evitando a perda dos parâmetros de licenciamento; URL padrão do portal de licenciamento corrigida.",
    },
    en: {
      title: "Configuration preserved on upgrades",
      description: "Critical fix: the server installer preserves the configuration file on updates, avoiding loss of licensing parameters; corrected the licensing portal default URL.",
    },
  },
  {
    version: "0.1.29",
    pt: {
      title: "Plano Ilimitado e plano dinâmico",
      description: "Plano Ilimitado por instalação (USD 350/mês ou USD 3.360/ano) com aviso pré-compra e cancelamento automático das demais assinaturas da instalação ao fim do período pago; tokens de licença passam a refletir o plano comercial atual (free/commercial/unlimited) e a composição da capacidade.",
    },
    en: {
      title: "Unlimited plan and dynamic plan",
      description: "Per-installation Unlimited plan (USD 350/month or USD 3,360/year) with pre-purchase notice and automatic cancellation of the installation's other subscriptions at the end of the paid period; license tokens now reflect the current commercial plan (free/commercial/unlimited) and the capacity composition.",
    },
  },
  {
    version: "0.1.28",
    pt: {
      title: "Licenciamento pago inicial",
      description: "Compra de capacidade adicional no portal com licenças individuais e pacotes, checkout Paddle, webhooks assinados, assinaturas mensais/anuais, cancelamento ao fim do ciclo e capacidade somada aos tokens de licença.",
    },
    en: {
      title: "Initial paid licensing",
      description: "Purchase of additional capacity on the portal with individual licenses and bundles, Paddle checkout, signed webhooks, monthly/annual subscriptions, end-of-cycle cancellation, and capacity summed into license tokens.",
    },
  },
  {
    version: "0.1.27",
    pt: {
      title: "Agente Linux inicial",
      description: "Agente Linux com enrollment, identidade Ed25519, inventário, monitoramento, terminal PTY e comandos remotos; pacotes DEB amd64/arm64 e distribuição autenticada preparada no portal.",
    },
    en: {
      title: "Initial Linux agent",
      description: "Linux agent with enrollment, Ed25519 identity, inventory, monitoring, PTY terminal, and remote commands; amd64/arm64 DEB packages and authenticated distribution prepared on the portal.",
    },
  },
  {
    version: "0.1.26",
    pt: {
      title: "E-mail transacional por SMTP",
      description: "O portal passa a suportar entrega real de e-mails por SMTP com autenticação e TLS, permitindo testes laboratoriais com Gmail, Brevo ou outro provedor compatível.",
    },
    en: {
      title: "Transactional e-mail via SMTP",
      description: "The portal now supports real e-mail delivery via SMTP with authentication and TLS, enabling lab tests with Gmail, Brevo, or another compatible provider.",
    },
  },
  {
    version: "0.1.25",
    pt: {
      title: "Conteúdo comercial do MVP",
      description: "Homepage, segurança/LGPD, suporte, sobre nós, central de ajuda e planos recebem conteúdo editorial substantivo; grade responsiva móvel corrigida.",
    },
    en: {
      title: "MVP commercial content",
      description: "Homepage, security/LGPD, support, about us, help center, and plans receive substantive editorial content; mobile responsive grid fixed.",
    },
  },
  {
    version: "0.1.24",
    pt: {
      title: "Downloads autenticados",
      description: "Catálogo de artefatos com validação de integridade, hashes SHA-256 e instaladores Windows disponíveis na área do cliente.",
    },
    en: {
      title: "Authenticated downloads",
      description: "Artifact catalog with integrity validation, SHA-256 hashes, and Windows installers available in the customer area.",
    },
  },
  {
    version: "0.1.23",
    pt: {
      title: "Experiência comercial do portal",
      description: "Site público reestruturado, páginas institucionais, área de downloads e tema claro/escuro/sistema na conta.",
    },
    en: {
      title: "Portal commercial experience",
      description: "Public site restructured, institutional pages, downloads area, and light/dark/system theme in the account.",
    },
  },
  {
    version: "0.1.22",
    pt: {
      title: "Ciclo de vida de contas",
      description: "Confirmação de e-mail, recuperação de senha, revogação e migração controlada de instalações.",
    },
    en: {
      title: "Account lifecycle",
      description: "E-mail confirmation, password recovery, revocation, and controlled migration of installations.",
    },
  },
  {
    version: "0.1.21",
    pt: {
      title: "Portal operacional inicial",
      description: "Cadastro, MFA, emissão de códigos e visualização de instalações pelo navegador.",
    },
    en: {
      title: "Initial operational portal",
      description: "Signup, MFA, code issuance, and installation viewing through the browser.",
    },
  },
  {
    version: "0.1.20",
    pt: {
      title: "Recuperação de ativação",
      description: "Tolerância de relógio e reativação segura da mesma identidade de instalação.",
    },
    en: {
      title: "Activation recovery",
      description: "Clock tolerance and safe reactivation of the same installation identity.",
    },
  },
  {
    version: "0.1.19",
    pt: {
      title: "Licenciamento ponta a ponta",
      description: "Portal, servidor DMC, ativação online, renovação e limite de capacidade.",
    },
    en: {
      title: "End-to-end licensing",
      description: "Portal, DMC server, online activation, renewal, and capacity limit.",
    },
  },
];
