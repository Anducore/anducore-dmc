// Conteúdo da biblioteca de guias do site público (#/guias).
// Cada guia é bilíngue: o renderer escolhe `pt` ou `en` conforme o idioma da
// interface. Guias ainda não escritos usam `available: false` + `plannedScope`
// e aparecem na navegação lateral com o selo "Em elaboração".

export type GuideBlock =
  | { kind: "h2"; pt: string; en: string }
  | { kind: "p"; pt: string; en: string }
  | { kind: "list"; ordered?: boolean; items: Array<{ pt: string; en: string }> }
  | { kind: "commands"; lines: string[] }
  | { kind: "note"; pt: string; en: string }
  | { kind: "cta"; buttons: Array<{ href: string; pt: string; en: string; primary?: boolean }> };

export interface Guide {
  slug: string;
  number: string;
  available: boolean;
  pt: { title: string; summary: string };
  en: { title: string; summary: string };
  blocks: GuideBlock[];
  plannedScope?: { pt: string; en: string };
}

export const guides: Guide[] = [
  {
    slug: "inicio-rapido",
    number: "0",
    available: true,
    pt: {
      title: "Início rápido",
      summary: "Sequência recomendada de implantação e verificação do ambiente",
    },
    en: {
      title: "Quick start",
      summary: "Recommended deployment and environment verification sequence",
    },
    blocks: [
      {
        kind: "p",
        pt: "A sequência abaixo evita os problemas mais comuns: artefato não verificado, instalação em caminho de rede, licença não ativada e agentes aprovados antes da hora. Cada etapa aponta para o guia dedicado com o detalhamento completo.",
        en: "The sequence below avoids the most common problems: unverified artifact, installation on a network path, license not activated, and agents approved too early. Each step points to the dedicated guide with full details.",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Crie e proteja a conta comercial — confirme o e-mail e configure o MFA (guia 1).", en: "Create and secure the commercial account — confirm the e-mail and set up MFA (guide 1)." },
          { pt: "Baixe e verifique os artefatos na área Downloads: confirme o SHA-256 do MSI ou DEB antes de executar (guia 2).", en: "Download and verify the artifacts in the Downloads area: confirm the SHA-256 of the MSI or DEB before running it (guide 2)." },
          { pt: "Instale o servidor DMC em disco local — MSI no Windows ou DEB no Linux — e valide serviço, healthcheck e console administrativo (guia 2).", en: "Install the DMC server on a local disk — MSI on Windows or DEB on Linux — and validate the service, healthcheck and administrative console (guide 2)." },
          { pt: "Gere o código de ativação no portal e informe-o na página Licenciamento do servidor; confirme estado válido, plano e capacidade (guia 3).", en: "Generate the activation code on the portal and enter it on the server's Licensing page; confirm valid state, plan and capacity (guide 3)." },
          { pt: "Instale e aprove agentes — use códigos de enrollment para autorregistro e aprove manualmente cada dispositivo antes de administrá-lo (guia 4, em elaboração).", en: "Install and approve agents — use enrollment codes for self-registration and manually approve each device before managing it (guide 4, in progress)." },
        ],
      },
      {
        kind: "h2",
        pt: "Verificação de integridade",
        en: "Integrity verification",
      },
      {
        kind: "p",
        pt: "Na área de downloads, copie o hash ou o comando de verificação do artefato. Compare o SHA-256 exibido pelo portal com o hash local no Windows ou Linux:",
        en: "In the downloads area, copy the hash or the verification command of the artifact. Compare the SHA-256 shown by the portal with the local hash on Windows or Linux:",
      },
      {
        kind: "commands",
        lines: [
          "Get-FileHash .\\Anducore-DMC-Server-0.8.1-x64.msi -Algorithm SHA256",
          "Get-FileHash .\\Anducore-DMC-Agent-0.8.1-x64.msi -Algorithm SHA256",
          "sha256sum ./dmc-server_0.8.1_amd64.deb",
          "sha256sum ./dmc-agent_0.8.1_amd64.deb",
        ],
      },
      {
        kind: "note",
        pt: "Se o hash não corresponder exatamente, não execute o arquivo. Baixe novamente e verifique a origem.",
        en: "If the hash does not match exactly, do not run the file. Download it again and verify the source.",
      },
      {
        kind: "h2",
        pt: "Validação após a instalação do servidor",
        en: "Post-installation server validation",
      },
      {
        kind: "p",
        pt: "Copie o MSI ou DEB para um disco local do servidor e execute a instalação. Depois verifique o serviço e o healthcheck no Windows ou no Linux:",
        en: "Copy the MSI or DEB to a local disk on the server and run the installation. Then check the service and healthcheck on Windows or Linux:",
      },
      {
        kind: "commands",
        lines: [
          "Get-Service DMCServer",
          "Invoke-RestMethod http://127.0.0.1:8080/api/v1/health",
          "systemctl status dmc-server.service --no-pager",
          "curl http://127.0.0.1:8080/api/v1/health",
        ],
      },
      {
        kind: "h2",
        pt: "Limitações importantes da fase atual",
        en: "Important limitations of the current phase",
      },
      {
        kind: "list",
        items: [
          { pt: "A versão atual é adequada a validação controlada e ainda não deve ser exposta diretamente à internet.", en: "The current version is suitable for controlled validation and should not be exposed directly to the internet yet." },
          { pt: "Os pacotes atuais não possuem assinatura Authenticode ou assinatura de repositório Debian; a verificação SHA-256 publicada no portal é obrigatória.", en: "Current packages do not have Authenticode signing or Debian repository signing; the SHA-256 verification published on the portal is mandatory." },
          { pt: "TLS/HTTPS de produção, hardening completo e automação comercial avançada fazem parte da evolução do produto.", en: "Production TLS/HTTPS, full hardening and advanced commercial automation are part of the product evolution." },
          { pt: "Consulte a página de evolução antes de instalar uma versão em ambiente mais sensível.", en: "Check the release notes page before installing a version in a more sensitive environment." },
        ],
      },
    ],
  },
  {
    slug: "conta-comercial",
    number: "1",
    available: true,
    pt: {
      title: "Conta comercial",
      summary: "Criar conta, confirmar e-mail, MFA, recuperar acesso, idioma e dados",
    },
    en: {
      title: "Commercial account",
      summary: "Create account, confirm e-mail, MFA, recover access, language and data",
    },
    blocks: [
      {
        kind: "p",
        pt: "A conta comercial é o ponto de partida de tudo no Anducore DMC: por ela você gera códigos de ativação, baixa os instaladores verificados, acompanha instalações, resgata chaves promocionais e gerencia assinaturas. Este guia cobre do cadastro à gestão dos dados da conta.",
        en: "The commercial account is the starting point for everything in Anducore DMC: through it you generate activation codes, download verified installers, track installations, redeem promotional keys and manage subscriptions. This guide covers everything from sign-up to account data management.",
      },
      {
        kind: "h2",
        pt: "1. Criar a conta",
        en: "1. Create the account",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Abra a página de cadastro em Criar conta.", en: "Open the sign-up page at Create account." },
          { pt: "Informe um e-mail válido — ele recebe a confirmação, os avisos de licenciamento e os links de recuperação.", en: "Enter a valid e-mail — it receives confirmation, licensing notices and recovery links." },
          { pt: "Defina uma senha entre 12 e 128 caracteres. Prefira uma senha forte e única, de preferência gerenciada por um cofre de senhas.", en: "Set a password between 12 and 128 characters. Prefer a strong, unique password, ideally managed by a password vault." },
          { pt: "Envie o formulário — o portal envia imediatamente um link de confirmação para o e-mail informado.", en: "Submit the form — the portal immediately sends a confirmation link to the provided e-mail." },
        ],
      },
      {
        kind: "cta",
        buttons: [
          { href: "#/criar-conta", pt: "Criar conta", en: "Create account", primary: true },
        ],
      },
      {
        kind: "h2",
        pt: "2. Confirmar o e-mail",
        en: "2. Confirm the e-mail",
      },
      {
        kind: "list",
        items: [
          { pt: "Abra o e-mail de confirmação e clique no link — ou cole o token recebido na página de confirmação.", en: "Open the confirmation e-mail and click the link — or paste the received token on the confirmation page." },
          { pt: "O link é de uso único e tem validade curta. Se expirar, faça login e solicite um novo envio pela tela de confirmação.", en: "The link is single-use and short-lived. If it expires, sign in and request a new one from the confirmation screen." },
          { pt: "Enquanto o e-mail não estiver confirmado, as operações de licenciamento — códigos de ativação e downloads — permanecem bloqueadas.", en: "Until the e-mail is confirmed, licensing operations — activation codes and downloads — remain blocked." },
        ],
      },
      {
        kind: "h2",
        pt: "3. Configurar o MFA",
        en: "3. Set up MFA",
      },
      {
        kind: "p",
        pt: "No primeiro acesso após a confirmação, o portal exige a configuração de autenticação em dois fatores por aplicativo autenticador (TOTP) — por exemplo Google Authenticator, Microsoft Authenticator ou Authy.",
        en: "On the first sign-in after confirmation, the portal requires two-factor authentication setup through an authenticator app (TOTP) — for example Google Authenticator, Microsoft Authenticator or Authy.",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Escaneie o QR code exibido ou digite o segredo manualmente no aplicativo.", en: "Scan the displayed QR code or enter the secret manually in the app." },
          { pt: "Confirme com o código de 6 dígitos gerado para concluir a configuração.", en: "Confirm with the generated 6-digit code to finish the setup." },
          { pt: "A partir daí o MFA é exigido no login e nas operações sensíveis da conta (confirmação reforçada).", en: "From then on, MFA is required at sign-in and for sensitive account operations (step-up confirmation)." },
        ],
      },
      {
        kind: "note",
        pt: "Guarde bem o acesso ao aplicativo autenticador — nesta etapa ainda não existe recuperação de MFA pelo suporte. Perder o segundo fator pode bloquear definitivamente a conta.",
        en: "Keep access to your authenticator app safe — there is no support-assisted MFA recovery at this stage. Losing the second factor may permanently lock the account.",
      },
      {
        kind: "h2",
        pt: "4. Entrar e sessões",
        en: "4. Sign in and sessions",
      },
      {
        kind: "p",
        pt: "O login é feito na página Entrar com e-mail, senha e código MFA. As sessões usam cookies HttpOnly protegidos contra CSRF; sair da conta encerra a sessão daquele navegador.",
        en: "Sign-in is done on the Sign in page with e-mail, password and MFA code. Sessions use HttpOnly cookies protected against CSRF; signing out ends that browser's session.",
      },
      {
        kind: "h2",
        pt: "5. Recuperar a senha",
        en: "5. Recover the password",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Abra Esqueci minha senha na página de login e informe o e-mail da conta.", en: "Open Forgot my password on the sign-in page and enter the account e-mail." },
          { pt: "Clique no link recebido por e-mail — de uso único e validade curta — e defina a nova senha.", en: "Click the link received by e-mail — single-use and short-lived — and set the new password." },
          { pt: "Ao concluir, as sessões antigas da conta são invalidadas automaticamente.", en: "Upon completion, the account's old sessions are automatically invalidated." },
        ],
      },
      {
        kind: "h2",
        pt: "6. Idioma da conta",
        en: "6. Account language",
      },
      {
        kind: "p",
        pt: "O seletor PT/EN na barra lateral da área do cliente grava a preferência na própria conta — ela prevalece em qualquer navegador e define o idioma dos e-mails transacionais (verificação, recuperação, licenciamento). No site público, a escolha é lembrada apenas no navegador usado. Textos contratuais têm o português brasileiro como idioma juridicamente prevalente.",
        en: "The PT/EN selector in the customer area sidebar saves the preference to the account itself — it prevails on any browser and sets the language of transactional e-mails (verification, recovery, licensing). On the public site, the choice is remembered only in the browser used. Contractual texts have Brazilian Portuguese as the legally prevailing language.",
      },
      {
        kind: "h2",
        pt: "7. Exportar dados e encerrar a conta",
        en: "7. Export data and close the account",
      },
      {
        kind: "list",
        items: [
          { pt: "Em Conta → Dados da conta, a opção de exportação gera um arquivo ZIP com JSONs do perfil, instalações, pedidos, concessões, códigos e trilha de auditoria.", en: "Under Account → Account data, the export option generates a ZIP file with JSONs of the profile, installations, orders, grants, codes and audit trail." },
          { pt: "O encerramento exige confirmação por e-mail e código TOTP: cancela renovações de assinatura, revoga as sessões e anonimiza a conta imediatamente, com retenção legal de um ano antes da exclusão definitiva.", en: "Closure requires e-mail confirmation and a TOTP code: it cancels subscription renewals, revokes sessions and immediately anonymizes the account, with a legal one-year retention before final deletion." },
        ],
      },
      {
        kind: "note",
        pt: "O encerramento é irreversível — exporte os dados antes se precisar deles.",
        en: "Closure is irreversible — export your data beforehand if you need it.",
      },
    ],
  },
  {
    slug: "servidor-local",
    number: "2",
    available: true,
    pt: {
      title: "Servidor local",
      summary: "Requisitos, download verificado, instalação Windows/Linux e primeiro acesso",
    },
    en: {
      title: "Local server",
      summary: "Requirements, verified download, Windows/Linux install and first access",
    },
    blocks: [
      {
        kind: "p",
        pt: "O servidor DMC é o núcleo self-hosted do produto: console administrativo, dados operacionais e a conexão dos dispositivos ficam na sua infraestrutura. Este guia cobre requisitos, download verificado, instalação no Windows e no Linux e o primeiro acesso ao console.",
        en: "The DMC server is the self-hosted core of the product: administrative console, operational data and device connections stay on your infrastructure. This guide covers requirements, verified download, installation on Windows and Linux, and first access to the console.",
      },
      {
        kind: "h2",
        pt: "1. Requisitos",
        en: "1. Requirements",
      },
      {
        kind: "list",
        items: [
          { pt: "Windows x64 (instalador MSI) ou Linux amd64/arm64 (pacote DEB, distribuições com systemd como Ubuntu e Debian).", en: "Windows x64 (MSI installer) or Linux amd64/arm64 (DEB package, systemd-based distributions such as Ubuntu and Debian)." },
          { pt: "Disco local para a instalação — nunca execute o instalador a partir de unidade mapeada ou compartilhamento de rede.", en: "A local disk for the installation — never run the installer from a mapped drive or network share." },
          { pt: "Acesso HTTPS de saída ao portal comercial, necessário para a ativação e a renovação periódica da licença.", en: "Outbound HTTPS access to the commercial portal, required for activation and periodic license renewal." },
          { pt: "Porta TCP 8080 para o console e a API (padrão) e porta UDP 49999 para o vídeo do desktop remoto (WebRTC).", en: "TCP port 8080 for the console and API (default) and UDP port 49999 for remote desktop video (WebRTC)." },
        ],
      },
      {
        kind: "note",
        pt: "Nesta fase o servidor usa HTTP simples. Mantenha o console restrito à sua rede — ou atrás de um reverse proxy com TLS validado — antes de liberar acesso a outros computadores, e não exponha o serviço diretamente à internet.",
        en: "At this stage the server uses plain HTTP. Keep the console restricted to your network — or behind a validated TLS reverse proxy — before granting access to other computers, and do not expose the service directly to the internet.",
      },
      {
        kind: "h2",
        pt: "2. Baixar e verificar os artefatos",
        en: "2. Download and verify the artifacts",
      },
      {
        kind: "p",
        pt: "Entre na área do cliente e abra Downloads. Cada artefato exibe o SHA-256 e o comando de verificação — confira antes de executar:",
        en: "Sign in to the customer area and open Downloads. Each artifact shows its SHA-256 and verification command — check it before running:",
      },
      {
        kind: "commands",
        lines: [
          "Get-FileHash .\\Anducore-DMC-Server-0.8.1-x64.msi -Algorithm SHA256",
          "sha256sum ./dmc-server_0.8.1_amd64.deb",
        ],
      },
      {
        kind: "note",
        pt: "Se o hash não corresponder exatamente ao publicado, não execute o arquivo — baixe novamente e verifique a origem.",
        en: "If the hash does not exactly match the published one, do not run the file — download it again and verify the source.",
      },
      {
        kind: "h2",
        pt: "3. Instalar no Windows",
        en: "3. Install on Windows",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Copie o MSI para uma pasta local do servidor, como C:\\Temp\\AnducoreDMC.", en: "Copy the MSI to a local folder on the server, such as C:\\Temp\\AnducoreDMC." },
          { pt: "Execute o instalador e aceite o contrato de licença exibido na instalação.", en: "Run the installer and accept the license agreement shown during setup." },
          { pt: "O instalador registra e inicia o serviço DMCServer e libera automaticamente a porta no firewall do Windows.", en: "The installer registers and starts the DMCServer service and automatically opens the port in the Windows firewall." },
        ],
      },
      {
        kind: "commands",
        lines: [
          "Get-Service DMCServer",
          "Invoke-RestMethod http://127.0.0.1:8080/api/v1/health",
        ],
      },
      {
        kind: "p",
        pt: "A configuração fica em C:\\Program Files\\Anducore\\DMC Server\\dmc-server.json e os logs do serviço em C:\\ProgramData\\Anducore\\DMC\\Server\\logs\\.",
        en: "Configuration lives at C:\\Program Files\\Anducore\\DMC Server\\dmc-server.json and service logs at C:\\ProgramData\\Anducore\\DMC\\Server\\logs\\.",
      },
      {
        kind: "h2",
        pt: "4. Instalar no Linux",
        en: "4. Install on Linux",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Instale o pacote com o gerenciador da distribuição.", en: "Install the package with the distribution's package manager." },
          { pt: "Revise a configuração em /etc/dmc-server/dmc-server.json — em especial public_url e secure_cookies — antes de liberar acesso pela rede.", en: "Review the configuration at /etc/dmc-server/dmc-server.json — especially public_url and secure_cookies — before granting network access." },
          { pt: "Confirme o serviço e o healthcheck.", en: "Confirm the service and the healthcheck." },
          { pt: "Se houver firewall de host e o acesso pela rede for desejado, libere explicitamente as portas TCP do console e UDP do vídeo.", en: "If a host firewall is active and network access is desired, explicitly open the console TCP port and the video UDP port." },
        ],
      },
      {
        kind: "commands",
        lines: [
          "sudo apt install ./dmc-server_0.8.1_amd64.deb",
          "systemctl status dmc-server.service --no-pager",
          "curl http://127.0.0.1:8080/api/v1/health",
          "sudo ufw allow 8080/tcp",
          "sudo ufw allow 49999/udp",
        ],
      },
      {
        kind: "h2",
        pt: "5. Primeiro acesso",
        en: "5. First access",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "No próprio servidor, abra http://localhost:8080.", en: "On the server itself, open http://localhost:8080." },
          { pt: "Crie o administrador local — nome de exibição e senha forte.", en: "Create the local administrator — display name and strong password." },
          { pt: "Configure o MFA TOTP do console em um aplicativo autenticador, exatamente como na conta comercial.", en: "Set up the console's TOTP MFA in an authenticator app, just like on the commercial account." },
        ],
      },
      {
        kind: "h2",
        pt: "6. Próximos passos",
        en: "6. Next steps",
      },
      {
        kind: "p",
        pt: "Com o console acessível, ative a instalação com um código da conta comercial (guia 3 — Ativação e licenciamento). Depois, o guia 4 (em elaboração) cobre instalação e aprovação de agentes nos dispositivos.",
        en: "With the console accessible, activate the installation with a code from the commercial account (guide 3 — Activation and licensing). Then, guide 4 (in progress) covers installing and approving agents on devices.",
      },
      {
        kind: "cta",
        buttons: [
          { href: "#/guias/ativacao-licenciamento", pt: "Ir para ativação e licenciamento", en: "Go to activation and licensing", primary: true },
          { href: "#/conta/downloads", pt: "Abrir downloads", en: "Open downloads" },
        ],
      },
    ],
  },
  {
    slug: "ativacao-licenciamento",
    number: "3",
    available: true,
    pt: {
      title: "Ativação e licenciamento",
      summary: "Código de ativação, franquia gratuita, chaves promocionais, assinaturas e migração",
    },
    en: {
      title: "Activation and licensing",
      summary: "Activation code, free allowance, promotional keys, subscriptions and migration",
    },
    blocks: [
      {
        kind: "p",
        pt: "Cada instalação do servidor DMC precisa ser ativada online com um código gerado na conta comercial. Este guia cobre a geração do código, a ativação, a franquia gratuita, a renovação automática, as chaves promocionais, as assinaturas e a migração da instalação para outro servidor.",
        en: "Each DMC server installation must be activated online with a code generated in the commercial account. This guide covers generating the code, activation, the free allowance, automatic renewal, promotional keys, subscriptions and migrating the installation to another server.",
      },
      {
        kind: "h2",
        pt: "1. Gerar o código de ativação",
        en: "1. Generate the activation code",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "Na área do cliente, abra Códigos de ativação e clique em Gerar.", en: "In the customer area, open Activation codes and click Generate." },
          { pt: "Defina um rótulo identificador, a validade (de 1 hora a 7 dias) e o número máximo de usos (1 a 10).", en: "Set an identifying label, the validity (from 1 hour to 7 days) and the maximum number of uses (1 to 10)." },
          { pt: "Copie o código na hora — ele é exibido uma única vez. Prefira um código por instalação; reuse códigos de múltiplos usos apenas quando houver necessidade controlada.", en: "Copy the code immediately — it is shown only once. Prefer one code per installation; reuse multi-use codes only when there is a controlled need." },
        ],
      },
      {
        kind: "h2",
        pt: "2. Ativar a instalação",
        en: "2. Activate the installation",
      },
      {
        kind: "list",
        ordered: true,
        items: [
          { pt: "No console administrativo do servidor, abra Licenciamento.", en: "In the server's administrative console, open Licensing." },
          { pt: "Cole o código de ativação e confirme — a instalação valida o código online no portal e vincula sua identidade criptográfica à conta.", en: "Paste the activation code and confirm — the installation validates the code online with the portal and binds its cryptographic identity to the account." },
          { pt: "Verifique o resultado: estado válido, plano, capacidade e data da próxima renovação.", en: "Check the result: valid state, plan, capacity and the next renewal date." },
        ],
      },
      {
        kind: "note",
        pt: "Sem ativação, a aprovação de dispositivos retorna erro de licença não ativada. Se a capacidade estiver esgotada, novas aprovações retornam capacidade excedida — remova dispositivos administrados para liberar posições ou amplie a licença.",
        en: "Without activation, approving devices returns a license-not-activated error. If capacity is exhausted, new approvals return capacity exceeded — remove managed devices to free slots or expand the license.",
      },
      {
        kind: "h2",
        pt: "3. Franquia gratuita",
        en: "3. Free allowance",
      },
      {
        kind: "p",
        pt: "Toda conta comercial recebe uma franquia gratuita de 5 dispositivos administrados, atribuível a uma única instalação ativa por vez. Dispositivos pendentes de aprovação não consomem licença; dispositivos aprovados consomem capacidade estando online ou offline.",
        en: "Every commercial account receives a free allowance of 5 managed devices, assignable to a single active installation at a time. Devices pending approval do not consume a license; approved devices consume capacity whether online or offline.",
      },
      {
        kind: "h2",
        pt: "4. Renovação e tolerância offline",
        en: "4. Renewal and offline tolerance",
      },
      {
        kind: "p",
        pt: "A instalação renova a licença automaticamente junto ao portal por meio de uma credencial própria — sem intervenção manual. Após a última renovação bem-sucedida, ela tolera até 30 dias sem comunicação antes de restringir as funcionalidades dependentes de licença ativa.",
        en: "The installation renews the license automatically with the portal through its own credential — no manual intervention. After the last successful renewal, it tolerates up to 30 days without communication before restricting features that depend on an active license.",
      },
      {
        kind: "h2",
        pt: "5. Chaves promocionais",
        en: "5. Promotional keys",
      },
      {
        kind: "list",
        items: [
          { pt: "Chaves promocionais recebidas em campanhas ou na fase beta são resgatadas na área do cliente, em Assinaturas → Concessões promocionais, escolhendo a instalação de destino.", en: "Promotional keys received in campaigns or during the beta phase are redeemed in the customer area, under Subscriptions → Promotional grants, choosing the target installation." },
          { pt: "A concessão soma capacidade ao token de licença até a data de expiração da chave; uma concessão do tipo ilimitado torna a instalação ilimitada enquanto vigorar.", en: "The grant adds capacity to the license token until the key's expiration date; an unlimited-type grant makes the installation unlimited while it is in effect." },
          { pt: "Durante o beta: solicite gratuitamente uma chave de avaliação pelo formulário de suporte (tipo Beta Key Request), com justificativa — as solicitações são analisadas individualmente e, quando aprovadas, concedem licença válida por 1 ano.", en: "During the beta: request an evaluation key free of charge through the support form (Beta Key Request type), with justification — requests are reviewed individually and, when approved, grant a license valid for 1 year." },
        ],
      },
      {
        kind: "cta",
        buttons: [
          { href: "#/suporte/solicitacao", pt: "Solicitar chave de avaliação", en: "Request an evaluation key", primary: true },
        ],
      },
      {
        kind: "h2",
        pt: "6. Assinaturas",
        en: "6. Subscriptions",
      },
      {
        kind: "p",
        pt: "Durante a fase beta a compra de licenças não está disponível — todos recebem a franquia gratuita e podem pedir chaves de avaliação pelo suporte. Quando liberada, a contratação será por assinaturas mensais ou anuais com troca de plano proporcional, cancelamento no fim do ciclo pago e tolerância de 7 dias em caso de falha de pagamento, sem perda da franquia gratuita.",
        en: "During the beta phase, license purchases are not available — everyone gets the free allowance and can request evaluation keys through support. When open, purchasing will be through monthly or annual subscriptions with prorated plan changes, cancellation at the end of the paid cycle, and a 7-day tolerance for payment failure, without losing the free allowance.",
      },
      {
        kind: "h2",
        pt: "7. Migrar a instalação para outro servidor",
        en: "7. Migrate the installation to another server",
      },
      {
        kind: "p",
        pt: "Para mover a instalação para outra máquina, use a opção de migração na página Instalações da conta comercial: a confirmação revoga a instalação anterior — encerrando sua licença e sua credencial — e libera a nova para ativação. Faça backup do servidor antes de migrar.",
        en: "To move the installation to another machine, use the migration option on the account's Installations page: the confirmation revokes the previous installation — ending its license and credential — and releases the new one for activation. Back up the server before migrating.",
      },
      {
        kind: "h2",
        pt: "8. Erros comuns",
        en: "8. Common errors",
      },
      {
        kind: "list",
        items: [
          { pt: "Licença não ativada: a instalação ainda não recebeu um código válido — gere um e ative pelo console.", en: "License not activated: the installation has not received a valid code yet — generate one and activate through the console." },
          { pt: "Capacidade excedida: todas as posições licenciadas estão em uso — remova dispositivos administrados ou amplie a licença (chave promocional ou, futuramente, assinatura).", en: "Capacity exceeded: all licensed slots are in use — remove managed devices or expand the license (promotional key or, in the future, a subscription)." },
          { pt: "Código expirado ou sem usos: gere um novo código de ativação na conta.", en: "Expired or exhausted code: generate a new activation code in the account." },
        ],
      },
    ],
  },
  {
    slug: "agentes-dispositivos",
    number: "4",
    available: false,
    pt: {
      title: "Agentes e dispositivos",
      summary: "Instalação, enrollment, aprovação e atualização remota",
    },
    en: {
      title: "Agents and devices",
      summary: "Installation, enrollment, approval and remote update",
    },
    blocks: [],
    plannedScope: {
      pt: "Instalação Windows e Linux, enrollment, autorregistro, aprovação manual, remoção e atualização remota.",
      en: "Windows and Linux installation, enrollment, self-registration, manual approval, removal and remote update.",
    },
  },
  {
    slug: "console-administrativo",
    number: "5",
    available: false,
    pt: {
      title: "Console administrativo",
      summary: "Visão geral, dispositivos, grupos, usuários, sessões e auditoria",
    },
    en: {
      title: "Administrative console",
      summary: "Overview, devices, groups, users, sessions and audit",
    },
    blocks: [],
    plannedScope: {
      pt: "Visão geral, dispositivos, grupos, usuários e papéis, sessões, auditoria e configurações da instalação.",
      en: "Overview, devices, groups, users and roles, sessions, audit and installation settings.",
    },
  },
  {
    slug: "operacao-remota",
    number: "6",
    available: false,
    pt: {
      title: "Operação remota",
      summary: "Terminal, comandos, inventário, monitoramento e arquivos",
    },
    en: {
      title: "Remote operations",
      summary: "Terminal, commands, inventory, monitoring and files",
    },
    blocks: [],
    plannedScope: {
      pt: "Terminal remoto, comandos, inventário, monitoramento, alertas, processos, serviços e transferência de arquivos.",
      en: "Remote terminal, commands, inventory, monitoring, alerts, processes, services and file transfer.",
    },
  },
  {
    slug: "desktop-remoto",
    number: "7",
    available: false,
    pt: {
      title: "Desktop remoto",
      summary: "Permissões, consentimento, streaming e seleção de monitores",
    },
    en: {
      title: "Remote desktop",
      summary: "Permissions, consent, streaming and monitor selection",
    },
    blocks: [],
    plannedScope: {
      pt: "Permissões por papel, política de consentimento e indicação local, captura de tela, streaming e seleção de monitores.",
      en: "Role-based permissions, consent policy and local indication, screen capture, streaming and monitor selection.",
    },
  },
  {
    slug: "operacao-continua",
    number: "8",
    available: false,
    pt: {
      title: "Operação contínua",
      summary: "Backup, atualização do servidor, implantação e diagnóstico",
    },
    en: {
      title: "Ongoing operations",
      summary: "Backup, server updates, deployment and diagnostics",
    },
    blocks: [],
    plannedScope: {
      pt: "Backup e restauração, atualização do servidor, implantação em massa, diagnóstico, logs e canal de suporte.",
      en: "Backup and restore, server updates, mass deployment, diagnostics, logs and the support channel.",
    },
  },
];

export function guideBySlug(slug: string | undefined): Guide {
  return guides.find((guide) => guide.slug === slug) ?? guides[0];
}
