import type { FormEvent, ReactNode } from "react";
import { useState } from "react";
import { CTABand, FeatureCard, MarketingIcon, PageHero, ProductVisual, SectionHeading } from "../components/marketing";
import { api, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import { GuidesPage } from "./GuidesPage";

function ContentPanel({ eyebrow, title, children, className = "" }: { eyebrow: string; title: string; children: ReactNode; className?: string }) {
  return (
    <article className={`rounded-3xl border border-cyan-100 bg-white/88 p-6 shadow-[0_20px_60px_rgb(8_145_178/0.08)] backdrop-blur ${className}`}>
      <div className="marketing-eyebrow">{eyebrow}</div>
      <h2 className="mt-3 text-2xl font-bold tracking-[-0.025em] text-slate-950">{title}</h2>
      <div className="mt-4 text-sm leading-7 text-slate-600">{children}</div>
    </article>
  );
}

function CheckList({ items }: { items: string[] }) {
  return (
    <ul className="mt-4 space-y-3">
      {items.map((item) => (
        <li key={item} className="flex gap-3 text-sm leading-6 text-slate-600">
          <MarketingIcon name="check" className="mt-1 h-4 w-4 shrink-0 text-cyan-700" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

function MiniCard({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="rounded-2xl border border-cyan-100 bg-cyan-50/55 p-4">
      <h3 className="font-bold text-slate-950">{title}</h3>
      <div className="mt-2 text-sm leading-6 text-slate-600">{children}</div>
    </div>
  );
}

function CommandBlock({ lines }: { lines: string[] }) {
  return (
    <pre className="mt-4 overflow-x-auto rounded-2xl bg-slate-950 p-4 text-xs leading-6 text-cyan-100 shadow-inner">
      {lines.join("\n")}
    </pre>
  );
}

function HomePage() {
  const { t } = usePortalLang();
  return (
    <>
      <section className="marketing-section pt-4 pb-0">
        <div className="marketing-container">
          <div className="marketing-beta-banner">
            <span className="marketing-beta-pill marketing-beta-banner-tag">Beta</span>
            <div>
              <strong>{t("Produto em fase de testes.")}</strong> {t("O Anducore DMC está em versão Beta: recursos e comportamentos ainda estão sendo validados e podem evoluir. Durante esta fase,")} <strong>{t("a compra de licenças não está disponível")}</strong> {t("— todos recebem")} <strong>{t("5 dispositivos gratuitos")}</strong> {t("por instalação, e quem precisar avaliar com mais dispositivos pode solicitar gratuitamente uma chave de ativação adicional pelo")} <a className="font-semibold underline decoration-cyan-600 underline-offset-2 hover:text-cyan-800" href="/suporte/solicitacao">{t("formulário de suporte")}</a>{t(". As solicitações são analisadas individualmente e, quando aprovadas, concedem licença adicional válida por 1 ano. Os preços anunciados nos planos são indicativos e podem ser ajustados antes do lançamento comercial.")}
            </div>
          </div>
        </div>
      </section>

      <section className="marketing-hero">
        <div className="marketing-container grid grid-cols-1 items-center gap-14 py-10 lg:grid-cols-[1fr_0.94fr] lg:py-16">
          <div>
            <div className="marketing-hero-badge">
              <span className="h-2 w-2 rounded-full bg-cyan-500 shadow-[0_0_18px_rgb(6_182_212/0.8)]" />
              {t("Versão Beta — Device Management Center self-hosted")}
            </div>
            <h1 className="mt-7 max-w-4xl text-5xl font-bold tracking-[-0.055em] text-slate-950 sm:text-6xl lg:text-7xl">
              {t("Gerencie dispositivos com o controle na sua infraestrutura.")}
            </h1>
            <p className="mt-6 max-w-2xl text-lg leading-8 text-slate-600 sm:text-xl sm:leading-9">
              {t("O Anducore DMC centraliza administração, acesso remoto, monitoramento e licenciamento de dispositivos em um servidor operado por você — sem transformar seus dados em dependência de uma nuvem terceira.")}
            </p>
            <div className="mt-9 flex flex-wrap items-center gap-4">
              <a className="marketing-button marketing-button-primary marketing-button-large" href="/criar-conta">{t("Começar gratuitamente")}</a>
              <a className="marketing-button marketing-button-secondary marketing-button-large" href="/planos">{t("Ver planos")}</a>
            </div>
            <div className="mt-10 grid grid-cols-1 max-w-2xl gap-3 sm:grid-cols-3">
              {[
                [t("Servidor próprio"), t("controle operacional e dados locais")],
                [t("MFA obrigatório"), t("proteção das ações comerciais")],
                [t("Franquia inicial"), t("cinco dispositivos por conta")],
              ].map(([title, description]) => (
                <div key={title} className="marketing-proof-item">
                  <MarketingIcon name="check" className="h-4 w-4 text-cyan-700" />
                  <div><strong>{title}</strong><span>{description}</span></div>
                </div>
              ))}
            </div>
          </div>
          <ProductVisual />
        </div>
      </section>

      <section className="marketing-section">
        <div className="marketing-container">
          <SectionHeading
            eyebrow={t("Plataforma")}
            title={t("Uma base comercial preparada para o produto inteiro")}
            description={t("O DMC reúne inventário, operação remota, licenciamento, documentação e portal do cliente em uma experiência única, mantendo a infraestrutura sob controle da organização.")}
          />
          <div className="mt-12 grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-4">
            <FeatureCard icon="devices" title={t("Inventário centralizado")}>{t("Aprove dispositivos pendentes, acompanhe inventário e estado dos agentes, visualize capacidade licenciada e mantenha auditoria das operações.")}</FeatureCard>
            <FeatureCard icon="terminal" title={t("Operação remota")}>{t("Execute comandos e terminal remoto em agentes Windows e Linux, com contexto controlado, diagnóstico operacional e shells nativos de cada plataforma.")}</FeatureCard>
            <FeatureCard icon="server" title={t("Arquitetura self-hosted")}>{t("O servidor e os dados operacionais permanecem na infraestrutura do cliente; o portal comercial cuida de conta, licenças e distribuição de artefatos.")}</FeatureCard>
            <FeatureCard icon="shield" title={t("Segurança por desenho")}>{t("MFA, confirmação de e-mail, sessões protegidas, identidade Ed25519, licenças assinadas e verificação de integridade fazem parte do fluxo real.")}</FeatureCard>
          </div>
        </div>
      </section>

      <section className="marketing-section marketing-section-contrast">
        <div className="marketing-container grid grid-cols-1 items-center gap-12 lg:grid-cols-[0.9fr_1.1fr]">
          <SectionHeading
            align="left"
            eyebrow={t("Como funciona")}
            title={t("Da conta comercial ao servidor ativado em poucos passos")}
            description={t("O fluxo foi desenhado para ser simples para o cliente e seguro para a operação: conta verificada, MFA, código de ativação e servidor self-hosted vinculado à licença.")}
          />
          <div className="marketing-steps">
            {[
              ["01", t("Crie e proteja sua conta"), t("Confirme o e-mail, configure MFA e mantenha controle sobre sessões e credenciais.")],
              ["02", t("Instale o servidor DMC"), t("O servidor roda nativamente em Windows (pacote MSI) ou Linux (pacote DEB) — instalação em minutos, sem depender de Docker. Uma instalação pequena, de até 50 dispositivos, pede apenas 2 vCPU, 4 GB de RAM e 80 GB de disco.")],
              ["03", t("Ative e administre"), t("Gere o código no portal, vincule a instalação e acompanhe licença, capacidade e renovações.")],
            ].map(([number, title, description]) => (
              <div key={number} className="marketing-step">
                <div className="marketing-step-number">{number}</div>
                <div><h3>{title}</h3><p>{description}</p></div>
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="marketing-section">
        <div className="marketing-container">
          <SectionHeading
            eyebrow={t("Capacidades atuais")}
            title={t("O que já pode ser validado em operação controlada")}
            description={t("Em evolução contínua sobre base operacional validada: instalação, enrollment, desktop remoto, administração, proteção comercial e distribuição autenticada já estão prontos para uso controlado — com novas capacidades entregues em ciclos públicos.")}
          />
          <div className="mt-12 grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-3">
            <FeatureCard icon="monitor" title={t("Desktop remoto")} tone="white">{t("Visualize e controle a tela de estações Windows pelo navegador — vídeo H.264 fluido, controle opcional de mouse e teclado por sessão, seleção de monitores, UAC e Ctrl+Alt+Del — e visualize sessões Linux X11.")}</FeatureCard>
            <FeatureCard icon="devices" title={t("Enrollment com aprovação")} tone="white">{t("Agentes podem ser instalados com autorregistro, inclusive em massa, mas permanecem sem administração até aprovação manual no console.")}</FeatureCard>
            <FeatureCard icon="terminal" title={t("Terminal e comandos remotos")} tone="white">{t("Operação remota em Windows e Linux com terminal dedicado, ações contextuais e suporte a cenários reais de diagnóstico e manutenção.")}</FeatureCard>
            <FeatureCard icon="download" title={t("Atualização de agentes")} tone="white">{t("Pacotes Windows e Linux assinados com Ed25519, verificação de SHA-256/tamanho, atualização remota por plataforma/arquitetura e opção de atualização automática controlada.")}</FeatureCard>
            <FeatureCard icon="server" title={t("Backup e restauração")} tone="white">{t("Backup manual criptografado do servidor e fluxo de restauração pensados para proteger identidade, configurações e dados operacionais.")}</FeatureCard>
            <FeatureCard icon="license" title={t("Licenciamento operacional")} tone="white">{t("Ativação online, franquia gratuita de cinco dispositivos, renovação periódica, tolerância controlada, revogação e migração assistida pelo portal.")}</FeatureCard>
            <FeatureCard icon="shield" title={t("Distribuição verificável")} tone="white">{t("Downloads autenticados no portal com metadados, SHA-256 e instruções de verificação antes da instalação.")}</FeatureCard>
          </div>
          <div className="mt-12">
            <p className="mb-6 text-center text-sm font-semibold uppercase tracking-wide text-slate-500">{t("Capturas reais do console em operação")}</p>
            <div className="grid grid-cols-1 gap-5 md:grid-cols-2">
              {[
                { src: "/showcase/console-dispositivos.jpg", alt: t("Console DMC: inventário de dispositivos com status, sistema operacional, versão do agente e último contato."), caption: t("Inventário de dispositivos") },
                { src: "/showcase/console-monitor.jpg", alt: t("Console DMC: monitor de recursos de um dispositivo com métricas de CPU, memória, GPU, armazenamento, rede e serviços."), caption: t("Monitor de recursos por dispositivo") },
                { src: "/showcase/console-desktop.jpg", alt: t("Console DMC: visualização remota ao vivo da área de trabalho de uma estação Windows, com aviso de consentimento exibido no dispositivo."), caption: t("Área de trabalho remota ao vivo") },
                { src: "/showcase/console-terminal.jpg", alt: t("Console DMC: terminal remoto PowerShell executando comando no dispositivo pelo navegador."), caption: t("Terminal remoto pelo navegador") },
              ].map((shot) => (
                <figure key={shot.src} className="overflow-hidden rounded-2xl border border-slate-200 bg-slate-950 shadow-sm">
                  <img src={shot.src} alt={shot.alt} loading="lazy" className="w-full object-cover object-top" />
                  <figcaption className="px-4 py-3 text-sm font-medium text-slate-300">{shot.caption}</figcaption>
                </figure>
              ))}
            </div>
          </div>
        </div>
      </section>

      <section className="marketing-section">
        <div className="marketing-container grid grid-cols-1 gap-5 lg:grid-cols-3">
          <div className="marketing-story-card lg:col-span-2">
            <div className="marketing-eyebrow">{t("Direção do produto")}</div>
            <h2 className="mt-3 text-3xl font-bold tracking-[-0.03em] text-slate-950">{t("Feito para profissionais que precisam administrar ambientes reais.")}</h2>
            <p className="mt-4 max-w-3xl text-base leading-8 text-slate-600">
              {t("O DMC evolui por etapas validadas: servidor, agentes, aprovação de dispositivos, terminal remoto, backup, licenciamento, portal comercial e downloads autenticados. A página de evolução registra publicamente o que muda em cada versão.")}
            </p>
            <a className="mt-7 inline-flex items-center gap-2 font-semibold text-cyan-700 transition hover:text-cyan-800" href="/evolucao">
              {t("Acompanhar evolução")} <span aria-hidden="true">→</span>
            </a>
          </div>
          <div className="grid grid-cols-1 gap-5">
            <MiniCard title={t("Documentação orientada à operação")}>{t("A central de ajuda já orienta download, verificação, instalação, ativação e aprovação de agentes, com estrutura preparada para manuais completos.")}</MiniCard>
            <MiniCard title={t("Suporte com contexto")}>{t("A área de suporte define categorias, checklist de diagnóstico e limites de segurança antes da abertura formal de chamados por instalação.")}</MiniCard>
          </div>
        </div>
      </section>

      <CTABand />
    </>
  );
}

function SecurityPage() {
  const { t } = usePortalLang();
  return (
    <>
      <PageHero
        eyebrow={t("Segurança e LGPD")}
        title={t("Controle, criptografia e transparência desde a primeira versão.")}
        description={t("O Anducore DMC é self-hosted e single-tenant por instalação: os dados operacionais ficam no servidor administrado pelo cliente, enquanto o portal comercial trata apenas os dados necessários à conta, ao licenciamento e à segurança da operação.")}
      />
      <section className="marketing-section pt-0">
        <div className="marketing-container">
          <div className="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-4">
            <FeatureCard icon="lock" title={t("Conta comercial protegida")} tone="white">{t("Senha com Argon2id, confirmação de e-mail, MFA TOTP, cookies HttpOnly, proteção CSRF e invalidação de sessões após recuperação de senha.")}</FeatureCard>
            <FeatureCard icon="shield" title={t("Identidade de instalação")} tone="white">{t("Cada servidor possui identidade Ed25519. Ativação e renovação usam prova de posse e licenças assinadas, com bloqueio de revogação e anti-rollback.")}</FeatureCard>
            <FeatureCard icon="server" title={t("Dados sob seu controle")} tone="white">{t("Inventário, dispositivos, usuários, comandos, auditoria operacional e backups pertencem à instalação self-hosted administrada pelo cliente.")}</FeatureCard>
            <FeatureCard icon="docs" title={t("Privacidade documentada")} tone="white">{t("O portal registra apenas dados comerciais e técnicos mínimos de licenciamento, com finalidades e limitações descritas de forma transparente.")}</FeatureCard>
          </div>

          <div className="mt-10 grid grid-cols-1 gap-5 lg:grid-cols-2">
            <ContentPanel eyebrow={t("Modelo de segurança")} title={t("Camadas independentes, sem promessa absoluta")}>
              <p>
                {t("A proteção do produto não depende de ofuscação ou de um único mecanismo. O desenho combina autenticação de usuários, sessões protegidas, MFA, identidade criptográfica da instalação, licenças assinadas, autorização por papéis, auditoria e verificação de integridade dos pacotes de atualização.")}
              </p>
              <CheckList items={[
                t("MFA TOTP obrigatório para operações sensíveis do portal comercial."),
                t("Confirmação de e-mail antes da emissão de códigos de ativação."),
                t("Revogação e migração de instalações com confirmação textual explícita."),
                t("Pacotes de atualização de agentes com manifesto Ed25519, SHA-256 e tamanho verificados."),
                t("Dispositivos autorregistrados permanecem pendentes até aprovação manual no console DMC."),
                t("Auditoria de eventos de segurança e licenciamento no portal e no servidor."),
              ]} />
            </ContentPanel>

            <ContentPanel eyebrow={t("Separação de dados")} title={t("O que fica no portal e o que fica na sua instalação")}>
              <div className="grid grid-cols-1 gap-4">
                <MiniCard title={t("Portal comercial Anducore")}>
                  {t("Trata conta comercial, nome/e-mail de acesso, estado de confirmação de e-mail, MFA, códigos de ativação, identificadores e chaves públicas das instalações, estado/capacidade de licenças, eventos técnicos de licenciamento e registros de segurança necessários à operação do serviço.")}
                </MiniCard>
                <MiniCard title={t("Servidor DMC do cliente")}>
                  {t("Mantém usuários administrativos, dispositivos, inventário, comandos, terminal, logs operacionais, auditoria, credenciais de agentes e backups. Esses dados operacionais não são hospedados pela Anducore no modelo self-hosted.")}
                </MiniCard>
                <MiniCard title={t("Telemetria de licenciamento")}>
                  {t("A comunicação com o portal é restrita ao necessário para ativação, renovação, revogação, migração, segurança e prevenção a abuso. Na renovação da licença, o servidor informa apenas a quantidade de dispositivos ativados na instalação — um número agregado, sem identificadores, nomes, endereços ou qualquer dado individual dos dispositivos — usado exclusivamente no controle das licenças distribuídas. Não é um canal de coleta de conteúdo dos dispositivos administrados.")}
                </MiniCard>
              </div>
            </ContentPanel>
          </div>

          <div className="mt-5 grid grid-cols-1 gap-5 lg:grid-cols-2">
            <ContentPanel eyebrow="LGPD" title={t("Responsabilidades e direitos dos titulares")}>
              <p>
                {t("Para os dados da conta comercial e do licenciamento, a Anducore atua como controladora no tratamento necessário à execução do contrato, segurança do serviço, prevenção a fraude e cumprimento de obrigações legais. Para os dados operacionais tratados dentro da instalação self-hosted, o cliente controlador define finalidades, acessos, retenção e medidas internas.")}
              </p>
              <p className="mt-3">
                {t("O produto deve ser configurado pelo cliente com atenção às políticas internas, bases legais, registros de atividades, perfis de usuários e informações coletadas dos dispositivos administrados. Recursos sensíveis devem ser utilizados conforme a lei, contratos internos e expectativa razoável de privacidade dos usuários finais.")}
              </p>
              <p className="mt-3">
                {t("Canal formal de privacidade, prazo de retenção definitivo e política pública completa serão publicados antes da abertura comercial ampla. Nesta fase, o conteúdo desta página é informativo e não substitui assessoria jurídica.")}
              </p>
            </ContentPanel>

            <ContentPanel eyebrow={t("Operação segura")} title={t("Recomendações para administradores")}>
              <CheckList items={[
                t("Não exponha uma instalação em validação diretamente à internet; use rede controlada, VPN ou reverse proxy apropriado quando aplicável."),
                t("Proteja a conta comercial com MFA e não compartilhe códigos de ativação em canais públicos."),
                t("Copie instaladores para disco local e verifique SHA-256 antes de executar."),
                t("Use navegadores confiáveis somente em equipamentos controlados; senha continua obrigatória."),
                t("Faça backups criptografados e proteja a chave privada da instalação e as credenciais administrativas."),
                t("Não envie senhas, códigos TOTP, chaves privadas, credenciais de licenciamento ou conteúdo sensível em solicitações de suporte."),
              ]} />
            </ContentPanel>
          </div>
        </div>
      </section>
      <CTABand title={t("Segurança também é operação bem executada.")} description={t("Consulte a central de ajuda antes de instalar e acompanhe a evolução pública das versões para saber quando novas proteções forem incorporadas.")} />
    </>
  );
}

function ChangelogPage() {
  const { t } = usePortalLang();
  // Notas de versão são conteúdo editorial por release e permanecem em pt-BR;
  // o chrome da página é traduzido e um aviso informa isso em inglês.
  const releases = [
    ["0.8.10", "Troca de monitor sem interromper a sessão e visão de todos os monitores com qualidade fiel", "A visualização remota em estações Windows com mais de uma tela fica mais fluida: o operador agora alterna entre o monitor primário, um monitor específico e a visão de todos os monitores durante a própria sessão, sem encerrar e reconectar — a transmissão simplesmente continua com a nova escolha. A lista de monitores individuais também passa a vir da topologia informada ao vivo pelo agente na abertura da sessão, deixando de depender exclusivamente do inventário coletado periodicamente. A visão de todos os monitores ganha nitidez: a resolução de entrega passa a acompanhar as dimensões reais das telas combinadas em vez de um limite fixo que comprimia ambientes amplos, e o ajuste de taxa de bits acompanha a área total. Esta versão também torna a captura resiliente a mudanças de hardware em tempo real — conectar, desconectar ou reorganizar monitores durante a sessão, e até alternar os modos de exibição do Windows (estender, duplicar, só uma tela), não derruba mais a transmissão. Os novos recursos exigem agente 0.8.10 ou superior; os dispositivos se atualizam automaticamente pelo servidor. A seleção individual de monitores em estações Linux segue disponível desde a 0.8.5."],
    ["0.8.9", "Escolha da sessão na visualização remota e atualização de agentes desbloqueada", "Em servidores Windows com várias sessões conectadas — como servidores de terminal com usuários acessando por área de trabalho remota — a visualização remota podia abrir a sessão errada. Agora ela passa a exibir por padrão a tela do console físico, que é o que o administrador espera ver, e ganha um seletor para escolher explicitamente qual sessão visualizar e controlar, listando usuário, tipo e número de cada sessão ativa. A seleção exige agente 0.8.9 ou superior; os dispositivos se atualizam automaticamente pelo servidor. Esta versão também corrige uma falha que impedia agentes de se atualizarem: em computadores com certas configurações de compatibilidade do Windows, o instalador do agente recusava a atualização por identificar o sistema incorretamente — a verificação passa a ler a versão real de uma fonte que não sofre falsificação. E em dispositivos com o agente legado, a aba de terminal remoto deixa de ser exibida, evitando uma ação que sempre falharia nesses sistemas."],
    ["0.8.8", "Agente para Windows antigos: Server 2012 R2, Windows 7 e 8.1", "A promessa da versão anterior se concretiza: agora existe um segundo instalador de agente, o sabor legado, para servidores e estações com Windows anterior ao 10/Server 2016 — como o Windows Server 2012 R2, ainda presente em muitas empresas. Na implantação remota, nada muda para o administrador: o servidor detecta o sistema do destino e instala o pacote correto sozinho; para instalação manual, o pacote legado passa a ser oferecido nos downloads ao lado do agente padrão. O agente legado é o mesmo produto e se mantém atualizado pelo próprio servidor, mas traz um conjunto reduzido de recursos — o terminal remoto, por exemplo, não está disponível nesses sistemas. Servidores DMC atualizados já incluem o pacote legado e passam a distribuí-lo automaticamente a alvos antigos."],
    ["0.8.7", "Implantação remota que escolhe o agente certo para cada Windows, e fim da assinatura visível na licença", "A implantação remota de agentes Windows passa a identificar o sistema operacional do destino antes de instalar e escolhe automaticamente o pacote adequado: o agente padrão para Windows 10/Server 2016 ou mais novo, e um sabor legado em preparação para servidores antigos como o Windows Server 2012 R2 — alvos antigos recebem agora uma explicação clara em vez de uma falha genérica de instalação, e o instalador do agente também avisa quando executado manualmente em sistema fora do suporte. No licenciamento, o token emitido pelo portal passa a informar quando a capacidade paga da instalação termina: o console do servidor mostra a data de fim da assinatura diretamente no cartão de licença, com alerta quando o prazo se aproxima — instalações gratuitas, sem término comercial, seguem sem data. O console também fica mais compacto: painéis longos de implantação e downloads podem ser recolhidos, e a página de grupos ganha um menu de ações rápidas por grupo com destaque para dispositivos sem grupo. A melhoria é do servidor, do console e do portal; os agentes não precisam ser atualizados."],
    ["0.8.6", "Novo perfil de usuário \"manager\": administra tudo, menos usuários", "As contas locais do servidor ganham um quarto perfil: além de administrador, operador e visualizador, agora existe o manager — pensado para quem precisa operar todos os dispositivos e a instalação (aprovar máquinas, gerenciar grupos, políticas de consentimento, permissões de arquivos e acesso remoto, licença, backup, auditoria, implantação e atualizações) sem poder administrar os usuários locais. Criar contas, mudar papéis, redefinir senhas e redefinir a verificação em duas etapas de outras pessoas continuam exclusivos do perfil administrador; a lista de usuários fica disponível ao manager apenas para consulta, o necessário para configurar exceções de acesso por usuário. A melhoria é do servidor e do console; os agentes não precisam ser atualizados."],
    ["0.8.5", "Controle remoto em estações Linux e visão de vários monitores mais eficiente no Windows", "O desktop remoto em estações Linux deixa de ser somente leitura: o operador agora controla mouse e teclado em sessões X11, com as mesmas regras de segurança já praticadas no Windows — controle desligado por padrão, permissão específica e registro de auditoria — e passa a escolher qual monitor visualizar em estações Linux com mais de uma tela, além da visão de todos os monitores. No Windows, a exibição simultânea de vários monitores ganhou um mecanismo dedicado de composição: em vez de copiar a área de trabalho inteira, cada tela é capturada separadamente pela placa de vídeo e somente as partes alteradas são unidas — o resultado é menos consumo de processador no dispositivo e imagem mais rápida, inclusive com monitores em placas diferentes. Esta versão também corrige a captura em ambientes Linux onde o servidor gráfico informava dimensões desatualizadas da tela. Os novos recursos exigem agente 0.8.5 ou superior; dispositivos são atualizados automaticamente pelo servidor após a atualização deste."],
    ["0.8.4", "Consentimento local em três níveis e acesso remoto verdadeiramente sem indicação", "A política que decide se o usuário do dispositivo vê um aviso ou precisa autorizar uma sessão remota ganha um nível intermediário: além da configuração global do servidor e da exceção individual por dispositivo, agora é possível definir a política por grupo de dispositivos — a exceção individual continua tendo prioridade sobre o grupo, e o grupo sobre o global. Quando um dispositivo pertence a mais de um grupo com política, vale a regra mais protetiva para o usuário local. O padrão de fábrica também muda: instalações novas passam a indicar localmente as sessões remotas em vez de operar em silêncio — quem precisa de acesso sem aviso o configura conscientemente, nos mesmos três níveis. E o modo sem indicação passa a valer de verdade: a faixa de sessão que sempre aparecia na área de trabalho do dispositivo deixa de ser exibida quando a política está em 'desativado'. Essa supressão exige agente 0.8.4 ou superior — agentes anteriores são recusados em sessões nesse modo para não prometer um silêncio que não conseguem cumprir, e as demais formas de acesso seguem funcionando normalmente."],
    ["0.8.2", "Suporte a um clique no console e contagem de dispositivos para licenciamento", "O console do servidor local ganha um atalho direto para o formulário de suporte do portal, na barra lateral — basta um clique para reportar um problema ou pedir um recurso sem procurar o caminho no site. Nesta versão o servidor também passa a informar ao portal, a cada renovação automática de licença, quantos dispositivos a instalação gerencia — medida necessária exclusivamente para o controle das licenças distribuídas. É importante dizer o que isso significa na prática: o que chega ao portal é apenas o número total de dispositivos ativados naquela instalação, nada mais — nenhum nome, endereço, identificador ou dado individual de qualquer dispositivo é transmitido ou armazenado. A atualização segue o caminho normal: baixe a nova versão do servidor pela área do cliente ou use a atualização remota do console."],
    ["0.8.1", "Cliques e teclas remotas que se perdiam em sequência rápida", "Correção do defeito que fazia parte das ações de mouse e teclado desaparecer no desktop remoto Windows quando enviadas em sequência rápida: rajadas de teclas entregavam só a primeira, e cliques podiam não registrar dentro de janelas — incluindo os botões dos prompts de permissão (UAC). A causa estava no tratamento interno das mensagens de controle do agente, que descartava todas menos a última quando chegavam agrupadas; agora cada mensagem é processada na ordem em que foi enviada. Esta correção está no agente: os dispositivos são atualizados automaticamente pelo servidor após a atualização deste."],
    ["0.8.0", "EULA beta vigente, portal comercial completo e site em dois idiomas", "A operação comercial do portal está completa para a fase beta: o cliente passa a poder alterar sua assinatura com cobrança proporcional, consultar histórico de cobranças e faturas, exportar seus dados e encerrar a conta com confirmação reforçada. O portal ganha chaves promocionais resgatáveis na área do cliente, lembretes automáticos de pagamento em atraso e um painel interno ampliado para a operação Anducore — incluindo execução manual de backup sob demanda. O site público, a área do cliente e os e-mails transacionais ficam bilíngues (português e inglês). E o Contrato de Licença (EULA) da fase beta entra em vigor: cada artefato passa a ser vinculado a uma versão contratual, o instalador do servidor o exibe no aceite e novas versões contratuais disparam aviso na atualização."],
    ["0.7.8", "Desktop remoto Windows com seleção segura de monitores", "Em computadores Windows com mais de uma tela, o operador agora escolhe exatamente o que será visualizado e controlado: o monitor primário, um monitor específico identificado pela topologia do dispositivo ou todos os monitores em uma visão única. O console mostra identificação, resolução e escala de cada tela, enquanto servidor e agente validam a seleção antes da sessão. Cliques, arraste, rolagem e o cursor exibido passam a usar a mesma geometria da imagem entregue — incluindo monitores com posições negativas, resoluções diferentes e escalas de DPI distintas — e eventos fora da área autorizada são descartados pelo agente em vez de arriscar uma ação no monitor errado. O recurso exige agente Windows 0.7.8 ou superior; dispositivos mais antigos continuam no comportamento anterior, sem uma falsa promessa de seleção."],
    ["0.7.7", "Console mais organizado: usuários em área própria, ações rápidas e visão geral personalizável", "A administração de usuários locais sai de dentro das Configurações e ganha item próprio no menu lateral. A lista de dispositivos ganha um menu de ações rápidas por máquina: além de remover, agora é possível renomear o dispositivo no console, adicionar ou mover para grupos e capturar a tela com um clique — a imagem é baixada diretamente no computador do operador, sem abrir a página do dispositivo. A área de acesso rápido da visão geral passa a ser personalizável: cada usuário escolhe de zero a quatro atalhos exibidos, e a escolha fica salva em sua conta. Os avisos da tela de desktop remoto também foram refinados — a mensagem de início de sessão agora flutua sobre a área de vídeo e some sozinha, e o aviso de modo de compatibilidade virou uma notificação discreta no canto que desaparece automaticamente. A melhoria é do servidor e do console; os agentes não precisam ser atualizados."],
    ["0.7.6", "Mais tela remota na tela — página do dispositivo redesenhada para aproveitar o espaço", "A área de trabalho remota agora ocupa praticamente toda a janela do navegador sem precisar de tela cheia: o painel de captura estática que ocupava a faixa inferior foi eliminado e a captura de tela virou um simples botão na barra de controles — um clique captura a tela do dispositivo e baixa o arquivo de imagem diretamente no computador do operador. Cabeçalho, botões de recursos, abas e controles ficaram mais compactos, fazendo mais conteúdo caber na página ao mesmo tempo. A melhoria é exclusiva do console web e passa a valer assim que o servidor é atualizado."],
    ["0.7.5", "Fim da tela preta após Ctrl+Alt+Del — a causa definitiva", "Correção definitiva do vídeo que ficava preto para sempre ao cancelar a tela de segurança do Windows clicando pelo console — o caminho natural do operador remoto. A causa estava numa corrida interna do agente: o clique que cancela a tela de segurança viaja pelo canal de controle e era processado no mesmo instante da transição de volta à área de trabalho, deixando a captura de tela presa ao estado da tela anterior sem que nenhum erro fosse detectado. A investigação reproduziu o cenário completo em laboratório — incluindo a diferença decisiva entre cancelar pelo console e cancelar no teclado físico — e a correção torna a recuperação automática imune a essa corrida, em segundos. Dispositivos são atualizados automaticamente pelo servidor após a atualização deste."],
    ["0.7.4", "Recuperação automática do vídeo quando o console perde frames", "Correção do retorno do vídeo após elevações e bloqueio no cenário de redes congestionadas: a causa estava nos frames que o próprio console descartava durante a transição intensa de imagem, sem pedir reparo — agora qualquer descarte dispara a recuperação automática em segundos. A investigação reproduziu a transição completa em laboratório para inocentar a captura antes de encontrar o defeito no cliente."],
    ["0.7.3", "Retorno instantâneo após UAC e Ctrl+Alt+Del", "Após responder um prompt de elevação ou sair da tela de segurança do Windows, a imagem remota voltava a aparecer só depois de dezenas de segundos — e às vezes não voltava. A causa estava no reparo do vídeo, que existia por dentro mas nunca tinha sido ligado no último trecho; agora qualquer perda de sincronia é detectada pelo servidor e reparada em segundos, sem intervenção do operador."],
    ["0.7.2", "UAC clicável e Ctrl+Alt+Del de verdade", "A última fronteira do controle remoto caiu: prompts de elevação (UAC) agora respondem aos cliques do operador — o acompanhamento do desktop seguro estava incompleto por um detalhe interno de permissões do Windows — e o botão de Ctrl+Alt+Del passa a funcionar de verdade, acionado pelo serviço do agente pelo único mecanismo que o Windows moderno aceita. A tela de bloqueio e o logon remoto também se beneficiam das correções."],
    ["0.7.1", "Controle remoto efetivamente funcional", "Correção importante para quem atualizou para a 0.7.0: o controle de mouse e teclado não produzia efeito embora o vídeo funcionasse — uma falha interna do Windows provocada pelo próprio mecanismo novo de acompanhamento de tela bloqueava a injeção de input no dispositivo, e uma limitação herdada do canal de controle encerraria sessões após poucos segundos de uso contínuo do mouse. Ambas as causas foram identificadas em laboratório e corrigidas: o controle remoto agora responde de verdade, inclusive em sessões longas."],
    ["0.7.0", "Controle remoto com privilégio pleno, sessões mais estáveis e proteção contra desinstalação", "O controle remoto passa a alcançar tudo o que um técnico presente na máquina alcançaria: aplicativos executados como administrador (como o Gerenciador de Tarefas), os pedidos de permissão do próprio Windows (UAC) e até a tela de logon — é possível operar um computador em que ninguém entrou ainda e fazer o logon remotamente, além de enviar Ctrl+Alt+Del por um botão da sessão. As sessões de acesso pela internet ficam mais estáveis: a conexão de vídeo em modo de compatibilidade passa a se manter viva através de redes corporativas rigorosas, a qualidade de imagem deixa de degradar sozinha quando a tela está parada e o envio de imagens ficou mais rápido em telas com muitas alterações. Esta versão inclui ainda a proteção contra desinstalação do agente por senha, configurável no console em três níveis — geral, por grupo de dispositivos ou por dispositivo — impedindo a remoção casual ou acidental do software de gerenciamento pelos fluxos normais do sistema. Para obter os benefícios de controle em cada dispositivo, o agente precisa ser atualizado — os dispositivos são atualizados automaticamente pelo servidor após a atualização deste."],
    ["0.6.5", "Controle remoto de mouse e teclado no modo de compatibilidade de vídeo", "O modo de compatibilidade de vídeo — usado automaticamente em acessos pela internet, quando o caminho de máxima fluidez não consegue se estabelecer — passa a permitir controlar o mouse e o teclado do dispositivo remoto, assim como já acontecia no modo de máxima fluidez das redes locais. Até a versão anterior, o modo de compatibilidade exibia a imagem mas não aceitava nenhum controle: faltava a implementação desse caminho nas três pontas — console, servidor e dispositivo — incluindo a exibição da posição do cursor remoto, sem a qual o operador trabalha às cegas. A liberação do controle segue as mesmas regras de permissão e registro de auditoria já existentes. Esta correção está principalmente no agente: para controlar neste modo, o dispositivo precisa estar na versão 0.6.5 ou superior — os dispositivos são atualizados automaticamente pelo servidor após a atualização deste."],
    ["0.6.4", "Visualização remota pela internet: correção da última corrida na troca para o modo de compatibilidade", "Correção do defeito que deixava a visualização remota com a tela preta em acessos pela internet. Na versão anterior, a troca automática para o modo de compatibilidade criava a sessão nova corretamente e a sessão permanecia aberta — mas a imagem nunca chegava. A investigação com os novos registros de log revelou o motivo: o encerramento da sessão anterior no dispositivo é assíncrono, e o pedido da sessão nova chegava antes da limpeza concluir — o dispositivo recusava a sessão nova no mesmo instante em que ela nascia, e o navegador ficava preso a uma sessão fantasma. O defeito era impossível de reproduzir em testes locais, onde o caminho de vídeo de máxima fluidez sempre funciona e a troca nunca acontece. Com a correção, o dispositivo aguarda o encerramento da sessão anterior concluir e inicia a nova normalmente — a imagem aparece. Esta correção está no agente: os dispositivos são atualizados automaticamente pelo servidor após a atualização deste para a 0.6.4."],
    ["0.6.3", "Visualização remota pela internet: correção da corrida que encerrava a sessão em segundos", "Correção do defeito que fazia a visualização remota morrer poucos segundos após abrir em acessos pela internet. Na versão anterior, a troca automática para o modo de compatibilidade — acionada quando o transporte de vídeo de máxima fluidez não consegue se estabelecer pela internet — criava a sessão nova corretamente, mas o encerramento da conexão antiga acontecia de forma assíncrona e, com a latência natural da internet, sua notificação chegava atrasada e era interpretada como encerramento da sessão nova: a visualização fechava sozinha em poucos segundos, sem erro aparente, mesmo com tudo funcionando. O defeito era invisível em qualquer teste local, onde não há latência para atrasar a notificação. Com a correção, mensagens e encerramentos de conexões já substituídas são simplesmente ignorados — a sessão de compatibilidade permanece aberta e o vídeo flui normalmente pela internet, em qualquer rede onde o console abre. Esta versão também passa a registrar no log do servidor o início e o encerramento de cada sessão de visualização, facilitando o diagnóstico em campo."],
    ["0.6.2", "Visualização remota não fica mais bloqueada por sessões abandonadas", "Correção de um defeito que travava a visualização remota após tentativas interrompidas: quando uma sessão de visualização era iniciada e o navegador do operador se desconectava de forma abrupta — o caso típico de redes corporativas com proxies que interrompem conexões —, a sessão abandonada permanecia ativa no servidor invisivelmente, e toda nova tentativa de visualizar aquele dispositivo era recusada com um erro de conflito até que o servidor fosse reiniciado. Agora o servidor encerra automaticamente sessões que ficam sem nenhum observador e, mais importante, uma nova tentativa do operador substitui na hora qualquer sessão abandonada — a visualização simplesmente abre, sem erro e sem intervenção no servidor. Sessões sendo efetivamente assistidas por um operador seguem protegidas e nunca são interrompidas por outro pedido. Esta versão também corrige a troca automática para o modo de compatibilidade introduzida na 0.6.1, que em parte das situações falhava antes de exibir a imagem."],
    ["0.6.1", "Correção da visualização remota em acessos pela rede", "Correção de duas falhas que impediam a visualização remota em cenários reais de campo. A primeira: o instalador do servidor Windows não liberava no firewall a porta usada pelo transporte de vídeo — o vídeo funcionava em testes no próprio servidor, mas falhava em qualquer acesso pela rede local; o instalador agora cria a liberação automaticamente, inclusive em upgrades. A segunda e mais importante: quando o acesso ao servidor acontece pela internet — com as máquinas em redes separadas —, o transporte de vídeo de máxima fluidez não consegue se estabelecer nesta etapa da arquitetura; antes desta correção, o operador recebia apenas um erro e ficava sem imagem. Agora o console detecta a situação e continua a sessão automaticamente pelo mecanismo alternativo de visualização, que funciona em qualquer rede onde o console abre — o operador é avisado discretamente e a imagem aparece, em vez do erro fatal. Em redes locais o caminho de máxima fluidez continua sendo o preferido automaticamente."],
    ["0.6.0", "Controle remoto de mouse e teclado, e visualização muito mais fluida", "O desktop remoto deixa de ser somente visualização: o operador passa a controlar mouse e teclado da estação Windows diretamente pelo navegador. A proteção é por desenho — toda sessão começa somente leitura e o controle só é ativado por escolha explícita do operador a cada sessão, com permissão específica separada da de visualizar e registro em auditoria a cada transição; cliques, teclas e rolagem são transmitidos pelo canal criptografado já existente, sem nenhum requisito novo de rede no dispositivo. A mesma versão transforma a fluidez da visualização: a captura de tela passa a usar o mecanismo nativo de composição do Windows, eliminando rasgos de imagem e reduzindo drasticamente o consumo de processador no dispositivo — em repouso o streaming praticamente não consome CPU, e em movimento o custo cai para uma fração do anterior; o cursor do mouse é transmitido em canal próprio e redesenhado no navegador com sua imagem real, acompanhando o movimento com fluidez muito superior à do vídeo; e telas de alta resolução são ajustadas pela própria placa de vídeo do dispositivo, mantendo nitidez com baixo custo. O resultado é uma experiência de acesso remoto responsiva e estável mesmo em estações modestas. Em versão beta: nesta etapa o controle opera sobre o monitor principal do dispositivo, e a indicação visual local de sessão controlada na estação chega na etapa seguinte do roadmap."],
    ["0.5.0", "Streaming em vídeo H.264: banda cerca de 30 vezes menor e visualização mais fluida", "O desktop remoto muda de tecnologia de transporte: a visualização da tela deixa de transmitir imagens estáticas em sequência e passa a enviar vídeo de verdade, codificado em H.264 no próprio dispositivo — com aceleração de hardware da plataforma em estações Windows — e entregue ao navegador por WebRTC, o mesmo padrão das plataformas profissionais de videoconferência. Na validação em campo, o consumo de banda caiu cerca de 30 vezes na mesma estação em conteúdo ativo, com visualização mais fluida e estável: o acompanhamento remoto passa a ser confortável mesmo em links modestos e deixa de pressionar a rede do cliente. Toda a governança permanece inalterada — mesma permissão específica, política de consentimento/indicação local, auditoria de início e encerramento e nenhuma gravação das imagens. Dispositivos com agentes de versões anteriores continuam funcionando pelo mecanismo legado até serem atualizados, sem nenhuma ação do operador, e o console passa a permitir escolher explicitamente o codec de preferência por sessão. Esta versão inclui ainda correções importantes de empacotamento nos instaladores Windows: a atualização passa a substituir os executáveis de forma confiável em todos os cenários — inclusive quando o dispositivo ainda não concluiu o registro inicial — eliminando uma falha que podia reverter silenciosamente upgrades manuais, e os executáveis passam a exibir a versão do produto nas propriedades do Windows."],
    ["0.4.1", "Correções do streaming e descontinuação do modo Wayland por portal", "Correções da primeira semana de validação em campo do desktop remoto: o ajuste ao vivo de taxa e qualidade, que deveria regular a sessão em curso, a encerrava por um defeito interno dos helpers de captura — agora os ajustes do operador se aplicam em tempo real sem interromper a visualização, e nenhum processo de captura permanece ativo no dispositivo após o encerramento da sessão. Esta versão também descontinua o streaming contínuo em sessões Linux/Wayland pelo portal do sistema: a validação em campo demonstrou que o uso contínuo da interface de captura ocasional da plataforma desestabiliza um componente do próprio GNOME — comportamento inaceitável em dispositivos de usuários. O streaming em Wayland retorna quando a implementação pelo mecanismo legítimo da plataforma (PipeWire) estiver concluída; estações Windows e Linux com sessões X11 não são afetadas e a captura de tela estática em Wayland permanece plenamente disponível."],
    ["0.4.0", "Visualização remota da área de trabalho em tempo real", "Primeira etapa do desktop remoto completo: o operador passa a ver a tela do dispositivo em tempo real diretamente no navegador, na guia de controle remoto — em estações Windows e em Linux com sessões X11. (Nas sessões Wayland modernas o streaming contínuo foi descontinuado já na 0.4.1 por segurança da plataforma; a captura de tela estática permanece disponível nelas.) O streaming é inteligente: somente as regiões da tela que mudam são transmitidas, com qualidade e taxa de quadros ajustáveis ao vivo pelo operador e ajuste automático quando a conexão não acompanha. Toda a governança do produto se aplica: a visualização exige a mesma permissão específica da captura de tela, respeita a política de consentimento/indicação local vigente no dispositivo, é auditada em início e encerramento, e nenhuma imagem é gravada no servidor ou no navegador — os frames existem apenas em memória durante a transmissão. Encerrar a visualização interrompe imediatamente a captura no dispositivo. Nesta etapa a sessão é somente de visualização; o controle de mouse e teclado chega na próxima fatia do roadmap."],
    ["0.2.31", "Console mais ágil no dia a dia e último usuário confiável em Linux", "Melhorias de uso contínuo no console administrativo: a lista de dispositivos ganhou a preferência por usuário para abrir as páginas dos dispositivos em nova guia ou na guia atual, e páginas abertas em nova guia deixam de exibir o botão de voltar; em telas estreitas, a lista passa a mostrar apenas as informações essenciais de cada dispositivo e a página do dispositivo reduz os botões de recursos e as guias a ícones, eliminando a rolagem horizontal. O explorador de arquivos agora escolhe a unidade de discos Windows em uma lista das letras disponíveis — sem digitação manual — e deixa de misturar transferências de outros dispositivos nas listas da página de cada máquina. Esta versão corrige ainda a exibição do último usuário logado em distribuições Linux atuais: o systemd recente não grava mais o registro histórico de logins utmp/wtmp, e o agente passa a derivar o dado da sessão viva mais recente reportada pelo systemd-logind."],
    ["0.2.30", "Captura de tela em Linux/Wayland pelo portal do sistema", "A captura de área de trabalho em Linux passa a funcionar nas sessões Wayland modernas — o cenário padrão do Ubuntu corporativo — através do portal XDG, o mecanismo legítimo que a plataforma GNOME reserva para captura, implementado no próprio agente sem nenhuma dependência de pacotes no dispositivo. O agente conversa diretamente com o portal da sessão, registra a permissão de captura de forma persistente e obtém a imagem sem nenhuma interação na máquina, mantendo a política de consentimento do DMC como camada de autorização efetiva. Nas versões atuais do GNOME, ferramentas clássicas como o gnome-screenshot deixaram de funcionar por restrição deliberada da plataforma; o portal passa a ser o método automático prioritário em Wayland, também selecionável manualmente pelo operador. Esta versão corrige ainda a gravação da política de consentimento por dispositivo no console, que era rejeitada por uma dupla serialização do pedido."],
    ["0.2.29", "Presença online/offline confiável após reinício do servidor", "Correção de consistência operacional na presença dos dispositivos: o servidor passa a reconciliar na inicialização qualquer dispositivo que tenha ficado persistido como online sem uma sessão real de agente, evitando que máquinas desligadas continuem aparecendo como disponíveis após queda de energia, encerramento abrupto ou reinício do servidor. O encerramento controlado do serviço também passa a fechar explicitamente as sessões websocket dos agentes e aguardar sua finalização por tempo limitado, permitindo que o estado offline seja gravado corretamente. Agentes ligados voltam a aparecer online automaticamente assim que reconectam e enviam o primeiro heartbeat."],
    ["0.2.28", "Consentimento local funcional em Linux e política por dispositivo", "O consentimento local em Linux foi reconstruído como diálogo nativo do próprio agente sobre o protocolo X11, com a descrição da operação, o solicitante, contagem regressiva visível e botões explícitos de permitir ou negar — sem depender de zenity/kdialog nem de nenhum pacote adicional, funcionando em sessões X11 e em Wayland através do Xwayland presente por padrão, com zenity/kdialog restantes apenas como contingência. Em paralelo, a política de consentimento ganhou exceção por dispositivo: administradores podem marcar servidores não supervisionados e terminais de monitoração em locais inacessíveis — que não têm usuário local para consentir — individualmente como desativados ou somente indicação, prevalecendo sobre a política global sem abrir mão da exigência de consentimento no restante do parque. Toda alteração de exceção é auditada e a gestão é restrita a administradores, na nova guia Consentimento local da área de trabalho do dispositivo."],
    ["0.2.27", "Captura Linux sem dependências e instalação remota assistida de ferramenta", "A captura de área de trabalho em Linux evolui em dois eixos. Em sessões X11, o agente passa a capturar nativamente pelo protocolo X11 implementado no próprio binário, sem exigir nenhuma ferramenta ou pacote instalado no dispositivo, executando dentro da sessão do usuário com as credenciais dela. Em distribuições com empacotamento apt — o cenário Ubuntu/Debian corporativo — o operador administrador pode instalar remotamente o gnome-screenshot pelo console, com confirmação explícita, whitelist restrita a esse único pacote, verificação pós-instalação pelo agente e auditoria completa; em sessões GNOME/Wayland, onde a plataforma não oferece captura silenciosa por desenho, essa ferramenta passa a viabilizar a visualização. O painel de captura agora sonda e exibe os mecanismos realmente disponíveis no dispositivo — tipo de sessão, ambiente de desktop, distribuição — e permite escolher o método de captura entre os utilizáveis, mantendo a seleção automática como padrão. Instalações remotas são restritas a administradores, auditadas e somente em memória no servidor."],
    ["0.2.26", "Captura estática autorizada da área de trabalho", "A área de trabalho dedicada do dispositivo passa a oferecer visualização remota por captura estática sob demanda em Windows e Linux. Cada imagem exige ação explícita e confirmação do operador, permissão granular de área de trabalho por papel, grupo ou computador individual, agente 0.2.26 ou superior e segue a política de indicação ou consentimento local da organização. No Windows, a captura usa um helper dentro da sessão interativa e falha de forma explícita em tela bloqueada ou desktop seguro; no Linux, o agente usa a sessão gráfica reportada pelo sistema e ferramentas legítimas disponíveis em X11/Wayland. O resultado JPEG fica somente em memória do servidor por poucos minutos, nunca é gravado no banco ou em disco, e solicitação, resultado e acesso à imagem são auditados. Esta primeira etapa não é streaming contínuo nem controle de mouse e teclado; ela estabelece a base segura de captura, privacidade e autorização para o desktop remoto completo."],
    ["0.2.25", "Novidades da atualização e escala temporal dos gráficos", "Quando uma nova versão do servidor DMC é detectada, o aviso na Visão geral e a área de atualização em Configurações passam a oferecer um link direto para esta página pública de evolução, permitindo conferir as novidades antes de confirmar a atualização. No Monitor de recursos, os gráficos de linha passam a informar horário inicial e final, quantidade de amostras e duração real da janela exibida — por exemplo, 60 amostras ao longo de 59 minutos — e os pontos passam a ser posicionados proporcionalmente aos horários reportados pelo agente, tornando lacunas ou intervalos irregulares mais compreensíveis. A mudança é de apresentação e não altera coleta, retenção ou permissões."],
    ["0.2.24", "Acesso remoto autorizado, consentimento local e implantação SSH verificada", "Terminal remoto e execução de comandos passam a ter controle de acesso próprio por papel, grupo de dispositivos ou computador individual, separados das permissões de arquivos. Administradores definem concessões e exceções na página de permissões; operadores começam sem acesso e visualizadores não recebem ações de controle. Configurações ganha política de indicação ou consentimento local na sessão gráfica do dispositivo: a organização pode apenas avisar o usuário presente ou exigir aprovação antes de terminal/comandos, com agentes antigos bloqueados para não contornarem a política. Na implantação remota Linux, o fingerprint da host key SSH precisa ser conferido e aprovado antes da instalação, impedindo substituição silenciosa do destino; lotes interrompidos por reinício do servidor agora podem ser retomados manualmente somente nos dispositivos incertos, preservando resultados já conhecidos."],
    ["0.2.24", "Correção da instalação remota WinRM", "Correção de um defeito que impedia a execução do instalador na implantação remota pelo método WinRM: a etapa de instalação era abortada por erro de sintaxe antes de começar, fazendo a retentativa falhar imediatamente após a cópia do pacote. Com a correção, o fluxo completo de instalação remota — cópia por pull com verificação de integridade, instalação silenciosa e verificação do serviço — passa a executar de ponta a ponta."],
    ["0.2.23", "Retentativa de instalações remotas sem sucesso", "Lotes de implantação remota que terminaram com dispositivos sem sucesso passam a oferecer o botão Tentar novamente no acompanhamento: um novo lote é criado somente com os computadores que falharam, foram interrompidos ou cancelados, reutilizando endereços, portas, usuários e métodos de conexão originais — dispositivos instalados com sucesso nunca são repetidos. Como as credenciais de implantação são efêmeras por segurança e nunca ficam gravadas no servidor, elas são solicitadas novamente a cada retentativa. A operação é restrita a administradores e fica registrada na auditoria com vínculo ao lote de origem."],
    ["0.2.22", "Implantação remota WinRM confiável, cancelamento de lotes e reinício do servidor", "A instalação remota de agentes Windows pelo método WinRM foi corrigida de forma estrutural: o pacote deixou de ser transmitido pelo canal WinRM — o que podia paralisar lotes na cópia por horas — e passa a ser baixado pelo próprio dispositivo de destino diretamente do servidor DMC, com verificação de integridade SHA-256 contra o manifesto assinado antes da instalação. A página de implantação remota ganha o botão Cancelar lote: dispositivos ainda não iniciados não são instalados e os em andamento são interrompidos na primeira oportunidade, com aviso de que um instalador já em execução pode concluir no destino. Configurações ganha a opção de reiniciar o serviço do servidor pela interface, usando o gerenciador de serviços do Windows ou do Linux, útil para destravar situações operacionais sem acesso ao sistema operacional; tarefas em andamento são reconciliadas automaticamente na volta. As duas operações são restritas a administradores, exigem confirmação e ficam registradas na auditoria."],
    ["0.2.21", "Controle de acesso granular a arquivos por usuário", "O console passa a oferecer a página Permissões de arquivos para administradores definirem exceções de acesso por usuário em grupos de dispositivos ou computadores individuais. Cada exceção pode negar acesso, permitir somente leitura ou permitir leitura e escrita. Exceções individuais prevalecem sobre regras de grupo, que por sua vez prevalecem sobre concessões base por papel; quando vários grupos se aplicam ao mesmo computador, a exceção mais restritiva vence. Administradores continuam com acesso completo, visualizadores têm escrita efetiva limitada a leitura e as políticas de diretórios continuam sendo uma proteção independente para todos. Alterações são auditadas e também passam a valer para trabalhos de arquivos ainda pendentes quando forem executados. Nesta etapa a matriz granular cobre somente o módulo de arquivos."],
    ["0.2.20", "Grupos de dispositivos como fundação do controle de acesso granular", "O console passa a permitir criar, editar e excluir grupos manuais de dispositivos, associar cada computador a um ou vários grupos e filtrar ou identificar esses grupos diretamente na lista de dispositivos. As alterações são restritas a administradores e registradas em auditoria. Nesta etapa os grupos ainda não alteram permissões: eles criam o escopo organizacional sobre o qual as futuras concessões por técnico serão aplicadas, com precedência de exceções individuais sobre regras de grupo e políticas base por papel."],
    ["0.2.19", "Bloqueio remoto básico de sessões", "O dashboard do dispositivo passa a oferecer aos administradores uma ação confirmada e auditada para bloquear sessões gráficas em Windows e Linux. Em Windows, o agente usa o mecanismo legítimo de bloqueio de estação de trabalho dentro das sessões interativas; aplicativos continuam abertos e o usuário desbloqueia localmente com suas credenciais, pois não existe desbloqueio remoto legítimo equivalente. Em Linux, o agente usa o systemd-logind para sinalizar bloqueio ou desbloqueio somente para sessões compatíveis, dependendo do ambiente gráfico. O recurso é uma ação operacional pontual — não é anti-roubo, não mantém contenção contínua e não contorna credenciais locais."],
    ["0.2.18", "Consulta remota de logs do Windows e Linux", "O dashboard do dispositivo passa a oferecer um cartão de logs do sistema para consultas sob demanda. Em Windows, agentes atualizados leem o Event Viewer; em Linux, o journald. Administradores podem filtrar por período, canal, severidade, fonte e texto, acompanhar a execução e expandir cada evento com metadados. O servidor medeia o acesso, limita entradas e varredura, registra a operação em auditoria sem gravar os filtros livres e mantém os resultados somente em memória por poucos minutos — o conteúdo dos logs não é persistido no banco nem enviado ao portal. A consulta exige agente Windows ou Linux 0.2.18 ou superior; coleta contínua, histórico e suporte a macOS permanecem fora desta etapa."],
    ["0.2.17", "Cartões expansíveis sem duplicação visual", "O dashboard do dispositivo passa a ocultar o resumo compacto quando um cartão é expandido, evitando que CPU, memória, GPU e outras contagens ou condições apareçam duplicadas acima do detalhamento técnico. O resumo continua disponível no cartão recolhido e volta a ser exibido ao fechar a expansão; a mudança é apenas de apresentação e não altera coleta, permissões ou dados transmitidos."],
    ["0.2.16", "Gerenciamento inicial de programas de inicialização", "O dashboard do dispositivo passa a incluir um cartão de inicialização com programas que entram automaticamente no logon ou na inicialização, identificando escopo sistema/usuário, mecanismo, origem e estado. Em Windows, agentes atualizados cobrem entradas Run/RunOnce do Registro; em Linux, arquivos XDG autostart. Administradores podem habilitar ou desabilitar somente entradas reversíveis, mediante confirmação e auditoria, sem excluir arquivos ou alterar tarefas agendadas. Fontes ainda não cobertas são declaradas na interface, e linhas de comando — que podem conter argumentos sensíveis — ficam visíveis apenas para administradores."],
    ["0.2.15", "Dashboard expansível do dispositivo", "O Monitor de recursos foi reorganizado como uma visão geral operacional do dispositivo, com cartões resumidos para desempenho, armazenamento, rede, sistema, hardware, usuários e serviços. Indicadores críticos passam a aparecer diretamente no resumo por cores de saúde, mini-gráficos e contagens, enquanto tabelas detalhadas, inventário de hardware, processos, temperaturas, telas e teste de velocidade ficam disponíveis ao expandir cada cartão com uma animação acessível. Nenhum dado novo é coletado do dispositivo; a melhoria organiza as informações existentes para reduzir ruído visual sem sacrificar profundidade técnica."],
    ["0.2.14", "Inventário ampliado de hardware interno e externo", "O Monitor de recursos passa a apresentar um inventário detalhado de componentes internos e periféricos reportados pelo sistema operacional, incluindo BIOS/UEFI, placa-mãe, processador, módulos de memória, GPU/NPU, armazenamento, rede, monitores, USB, entrada, áudio, impressoras, câmeras, Bluetooth, biometria, bateria, sensores e TPM quando disponíveis. Windows usa WMI/CIM e dispositivos PnP; Linux usa sysfs, DMI/dmidecode, PCI, USB, ALSA e fontes nativas equivalentes. Cada componente pode ser pesquisado e expandido com propriedades técnicas, enquanto fontes indisponíveis e atributos não expostos são indicados explicitamente em vez de simulados."],
    ["0.2.13", "Teste de velocidade entre dispositivo e servidor DMC", "O Monitor de recursos passa a oferecer medição explícita da velocidade do canal entre o dispositivo e o servidor DMC, útil para diagnosticar terminal, transferências de arquivos e a futura experiência de desktop remoto. Administradores confirmam a execução, escolhem duração e limite de dados por direção, acompanham download/upload em andamento e podem cancelar o teste. A medição usa dados sintéticos pelo canal já autenticado, não depende de internet externa, informa latência estimada e throughput observado, registra a operação na auditoria e deixa claro que o resultado representa o canal DMC — não necessariamente a capacidade total da rede ou da internet."],
    ["0.2.12", "Processos, serviços, telas e temperaturas no monitoramento", "O Monitor de recursos passa a exibir os processos de maior consumo de CPU e memória, os serviços do sistema com estado e tipo de inicialização — com pesquisa e contagem de serviços em execução — e as telas conectadas com resolução e taxa de atualização de cada monitor. Em Linux, sensores de temperatura expostos pelo sistema também passam a ser exibidos; no Windows, onde não existe fonte confiável de temperaturas sem drivers do fabricante, a interface informa a limitação em vez de simular valores."],
    ["0.2.11", "GPU, tipo de armazenamento e boot no monitoramento", "O Monitor de recursos passa a exibir painel de GPUs e aceleradores com utilização e memória de vídeo quando a plataforma as expõe — Windows usa contadores nativos do sistema e nvidia-smi quando presente, Linux usa sysfs e nvidia-smi —, além de detectar NPUs como Intel AI Boost em melhor esforço. O inventário passa a identificar o tipo de cada dispositivo físico de armazenamento (disco rígido, SSD, NVMe ou eMMC) com sua capacidade e volumes associados, e o cartão de sistema passa a mostrar há quanto tempo o dispositivo está ligado e desde quando. Quando uma medida não é exposta pela plataforma, a interface informa a limitação em vez de simular valores."],
    ["0.2.10", "Usuários e sessões no monitoramento", "A lista de dispositivos passa a mostrar o último usuário interativo conhecido quando o sistema operacional fornece essa informação, e o Monitor de recursos passa a exibir sessões de usuários reportadas pelo agente. Em Windows, sessões ativas e desconectadas são identificadas pelas APIs nativas de sessões; em Linux, a coleta usa systemd-logind e utilitários do sistema quando disponíveis. Quando uma plataforma não expõe algum dado — como sessões desconectadas em Linux — a interface informa a limitação em vez de simular valores."],
    ["0.2.9", "Anotações operacionais do dispositivo", "A área de trabalho de cada dispositivo passa a incluir anotações compartilhadas pela equipe técnica, persistidas somente no servidor DMC e sem executar ações ou coletar dados no computador remoto. Administradores e operadores podem registrar contexto de suporte, pendências e orientações; operadores editam ou removem apenas as próprias anotações, enquanto administradores podem moderar todos os registros. Criação, alteração e exclusão ficam na auditoria da instalação."],
    ["0.2.8", "Atualização assistida do servidor Linux", "Servidores DMC Linux amd64/arm64 passam a participar da mesma atualização assistida já disponível no Windows: a instalação detecta versões estáveis no portal, avisa o administrador e, somente após confirmação, baixa o DEB assinado, cria backup local de contingência e aplica a atualização por um helper systemd executado sob demanda. O helper revalida assinatura, versão, plataforma, integridade e metadados do pacote antes da instalação. Servidores Linux 0.2.7 precisam de uma última atualização manual para receber esse mecanismo."],
    ["0.2.7", "Servidor DMC para Linux em pacote DEB", "O servidor self-hosted passa a ser distribuído também em pacotes DEB Linux amd64/arm64 com serviço systemd, usuário dedicado, console web embutido e pacotes compatíveis de agentes Windows/Linux. A instalação cria configuração e diretório de dados protegidos; upgrades do servidor Linux nesta etapa são manuais, por instalação de um DEB mais novo, sem autoatualização assistida."],
    ["0.2.6", "Análise visual de uso de disco", "O explorador de arquivos passa a oferecer varredura sob demanda de unidades e pastas em agentes Windows e Linux atualizados, com progresso, cancelamento e um mapa visual proporcional que ajuda a identificar rapidamente os maiores consumidores de espaço. A análise lê somente metadados, não lê conteúdo de arquivos nem segue links simbólicos, respeita concessões e políticas de acesso, agrega áreas omitidas com transparência e avisa quando permissões ou limites tornam os totais parciais."],
    ["0.2.5", "Controle de acesso a arquivos e cópias mais fiéis", "O servidor passa a incluir administração de usuários locais com papéis administrador/operador/visualizador, concessões granulares de leitura e escrita por dispositivo e caminho, e políticas de diretórios permitidos ou bloqueados. Transferências de arquivos ganham escolha explícita entre falhar, substituir ou manter ambos em colisões, preservação de data de modificação e permissões representáveis, além de opção para renomear automaticamente nomes incompatíveis com Windows em cópias recursivas."],
    ["0.2.4", "Explorador de arquivos mais produtivo e transferências retomáveis", "O console ganha árvore hierárquica de pastas, seleção múltipla Ctrl/Shift, exclusão recursiva confirmada e acompanhável, upload/download direto entre navegador e agentes, e retomada parcial de transferências entre agentes compatíveis. Cópias interrompidas passam a validar criptograficamente o prefixo já gravado antes de continuar, enquanto divergências, cancelamentos e agentes antigos preservam o comportamento seguro de reiniciar ou descartar o temporário."],
    ["0.2.3", "Painel administrativo interno do portal", "A operação da Anducore ganha uma área interna separada da conta do cliente, com usuários e sessões próprios, MFA obrigatório, papéis de consulta/operação, pesquisa de contas e instalações, visão de licenças/assinaturas/auditoria e revogação administrativa com step-up, motivo obrigatório e trilha de auditoria. O recurso não altera servidores nem agentes e prepara o portal para uma abertura pública mais segura."],
    ["0.2.2", "Console administrativo mais utilizável em smartphones", "A interface local do servidor passa a adaptar cabeçalhos, navegação, filtros, formulários, cartões, ações e diálogos para telas estreitas. O menu móvel, os alvos de toque, as folhas inferiores de confirmação, as listas de dispositivos/implantação, o explorador de arquivos e a área de trabalho do dispositivo foram ajustados para permitir triagem e ações operacionais pontuais sem rolagem horizontal da página inteira."],
    ["0.2.1", "Ativação inicial simplificada", "Instaladores operacionais do servidor Windows passam a embutir a chave pública de verificação do portal de licenciamento, eliminando configuração manual antes da primeira ativação em novas instalações beta. A correção também documenta o desbloqueio de servidores instalados pela versão 0.2.0."],
    ["0.2.0", "Conta local, recuperação e implantação facilitada", "O servidor DMC passa a permitir edição de perfil/e-mail e alteração da própria senha, recuperação de acesso por e-mail quando SMTP está configurado, downloads autenticados de agentes pela interface local e geração auditada de CMD Windows pré-configurado. Códigos de ativação novos podem ser exibidos novamente com senha, MFA e auditoria, enquanto códigos antigos permanecem irrecuperáveis. A interface administrativa também ganha a base inicial de internacionalização com preferência persistente de idioma."],
    ["0.1.44", "Inventário, navegação e proteção operacional refinados", "O inventário passa a identificar corretamente Windows 11 por build e a separar endereços IPv4/IPv6 por interface de rede, com rótulos de sistema operacional mais limpos. Os cartões da visão geral abrem a lista de dispositivos já filtrada, os indicadores de status ganham contraste, confirmações e entradas deixam popups nativos do navegador, o serviço do agente Windows passa a ter ACL explícita contra controle por usuários não administradores, e a operação do portal ganha monitoramento antecipado de CPU, memória, banco e armazenamento."],
    ["0.1.43", "Cópia recursiva persistente de pastas", "A cópia de pastas entre dispositivos passa a ser expandida e coordenada pelo servidor DMC, não mais pelo navegador. Trabalhos recursivos ficam persistidos, aguardam agentes offline, criam diretórios e enfileiram arquivos progressivamente, mostram contadores agregados, retomam expansões após reinício e podem ser cancelados por inteiro — a página pode ser fechada sem interromper a cópia."],
    ["0.1.42", "Fila persistente de transferências de arquivos", "Transferências entre dispositivos passam a ser persistidas no servidor antes da execução, com histórico durável, estados de fila/execução, cancelamento de itens enfileirados e continuidade operacional: pedidos podem aguardar agentes offline e transferências interrompidas por desconexão ou reinício do servidor voltam automaticamente à fila para nova tentativa a partir do início do arquivo."],
    ["0.1.41", "Atualização remota assinada de agentes Linux", "Agentes Linux amd64/arm64 passam a receber atualizações remotas assinadas pelo mesmo modelo dos agentes Windows, com verificação Ed25519, SHA-256, tamanho e anti-rollback. O servidor embute os DEBs por arquitetura, identifica a arquitetura de cada dispositivo, distribui o pacote correto e preserva identidade/configuração; a instalação remota SSH também passa a servir como caminho de migração de agentes Linux antigos sem apagar o registro existente."],
    ["0.1.40", "Área de trabalho dedicada por dispositivo", "A lista de dispositivos agora é ordenável por colunas e cada dispositivo abre em uma nova guia do navegador com botões de recursos e guias internas persistentes. Monitoramento, terminal, comandos e explorador de arquivos ficam no mesmo espaço de trabalho; o explorador ganhou painel de pastas, segundo painel sob escolha e arrastar/soltar de arquivos ou pastas entre dispositivos."],
    ["0.1.39", "Explorador e transferência de arquivos", "O console passa a incluir um explorador com dois painéis para dispositivos Windows e Linux online, operações básicas de pastas/arquivos e cópia de arquivos individuais entre agentes com chunks verificados, escrita temporária, SHA-256, progresso e cancelamento."],
    ["0.1.38", "Progresso visível na atualização do servidor", "A autoatualização confirmada pelo administrador passa a mostrar barra de progresso do download, etapas de verificação e backup, tela de espera durante instalação/reinício e aviso obrigatório para recarregar a interface quando a nova versão estiver online."],
    ["0.1.37", "Ajuste de interface na implantação remota", "Correção do exemplo de formato de usuário Windows no campo de credenciais (barra simples DOMINIO\\usuario)."],
    ["0.1.36", "Instalação remota SMB/RPC validada em produção", "Reescrita do controle remoto de serviços com cliente MSRPC nativo (modelo PsExec), validada de ponta a ponta contra Windows 11 real: cópia, instalação silenciosa e verificação do agente em menos de um minuto, com diagnóstico automático de credenciais inválidas versus bloqueio de UAC remoto."],
    ["0.1.35", "Correção do método SMB/RPC", "Correção crítica na sessão SMB da instalação remota (uso da API nativa WNetAddConnection2), validada ponta a ponta contra destino Windows real, e simplificação dos rótulos de sistema operacional na implantação."],
    ["0.1.34", "Instalação remota Windows sem WinRM (SMB/RPC)", "Novo método SMB/RPC estilo PsExec para instalar o agente em destinos Windows onde o WinRM não pode ser habilitado: cópia pelo compartilhamento administrativo e serviço remoto via RPC na porta 445, selecionável por lote na página de implantação."],
    ["0.1.33", "Diagnóstico claro na instalação remota", "Falhas de implantação remota passam a explicar a causa provável e a correção: WinRM/SSH desabilitado, firewall, HTTPS inexistente por padrão, credenciais ou privilégios insuficientes, problemas de DNS e de certificado."],
    ["0.1.32", "Instalação remota de agentes", "O servidor passa a instalar o agente remotamente em lote nos dispositivos da rede: basta informar nomes ou IPs e credenciais com permissão de instalação. Windows é atendido via WinRM e Linux via SSH, com credenciais efêmeras que nunca são armazenadas e aprovação manual preservada."],
    ["0.1.31", "Autoatualização assistida do servidor", "Servidores Windows x64 ativados passam a identificar novas versões estáveis no portal, avisar o administrador no painel e, após confirmação, baixar pacote assinado, validar integridade, criar backup local de contingência e aplicar a atualização automaticamente."],
    ["0.1.30", "Preservação de configuração em upgrades", "Correção crítica: o instalador do servidor preserva o arquivo de configuração em atualizações, evitando a perda dos parâmetros de licenciamento; URL padrão do portal de licenciamento corrigida."],
    ["0.1.29", "Plano Ilimitado e plano dinâmico", "Plano Ilimitado por instalação (USD 350/mês ou USD 3.360/ano) com aviso pré-compra e cancelamento automático das demais assinaturas da instalação ao fim do período pago; tokens de licença passam a refletir o plano comercial atual (free/commercial/unlimited) e a composição da capacidade."],
    ["0.1.28", "Licenciamento pago inicial", "Compra de capacidade adicional no portal com licenças individuais e pacotes, checkout Paddle, webhooks assinados, assinaturas mensais/anuais, cancelamento ao fim do ciclo e capacidade somada aos tokens de licença."],
    ["0.1.27", "Agente Linux inicial", "Agente Linux com enrollment, identidade Ed25519, inventário, monitoramento, terminal PTY e comandos remotos; pacotes DEB amd64/arm64 e distribuição autenticada preparada no portal."],
    ["0.1.26", "E-mail transacional por SMTP", "O portal passa a suportar entrega real de e-mails por SMTP com autenticação e TLS, permitindo testes laboratoriais com Gmail, Brevo ou outro provedor compatível."],
    ["0.1.25", "Conteúdo comercial do MVP", "Homepage, segurança/LGPD, suporte, sobre nós, central de ajuda e planos recebem conteúdo editorial substantivo; grade responsiva móvel corrigida."],
    ["0.1.24", "Downloads autenticados", "Catálogo de artefatos com validação de integridade, hashes SHA-256 e instaladores Windows disponíveis na área do cliente."],
    ["0.1.23", "Experiência comercial do portal", "Site público reestruturado, páginas institucionais, área de downloads e tema claro/escuro/sistema na conta."],
    ["0.1.22", "Ciclo de vida de contas", "Confirmação de e-mail, recuperação de senha, revogação e migração controlada de instalações."],
    ["0.1.21", "Portal operacional inicial", "Cadastro, MFA, emissão de códigos e visualização de instalações pelo navegador."],
    ["0.1.20", "Recuperação de ativação", "Tolerância de relógio e reativação segura da mesma identidade de instalação."],
    ["0.1.19", "Licenciamento ponta a ponta", "Portal, servidor DMC, ativação online, renovação e limite de capacidade."],
  ];
  return (
    <>
      <PageHero eyebrow={t("Evolução do produto")} title={t("Acompanhe o que muda a cada versão.")} description={t("Uma linha do tempo pública para release notes, melhorias, correções e mudanças operacionais relevantes do Anducore DMC.")} />
      <section className="marketing-section pt-0">
        <div className="marketing-container max-w-4xl">
          <p className="mb-6 rounded-2xl border border-cyan-100 bg-white/80 px-5 py-4 text-xs leading-6 text-slate-500">
            {t("As notas de versão são publicadas em português, idioma de origem do produto.")}
          </p>
          <div className="marketing-timeline">
            {releases.map(([version, title, description], index) => (
              <article key={`${version}-${index}`} className="marketing-release">
                <div className="marketing-release-marker">{index === 0 ? <span /> : null}</div>
                <div className="marketing-release-card">
                  <div className="flex flex-wrap items-center gap-3">
                    <span className="marketing-version-pill">v{version}</span>
                    <span className="text-xs font-semibold uppercase tracking-[0.16em] text-slate-400">{t("registro de versão")}</span>
                  </div>
                  <h2 className="mt-3 text-xl font-bold text-slate-950">{title}</h2>
                  <p className="mt-2 text-sm leading-7 text-slate-600">{description}</p>
                </div>
              </article>
            ))}
          </div>
          <div className="mt-8 rounded-2xl border border-cyan-100 bg-cyan-50/70 p-5 text-sm leading-7 text-cyan-950">
            {t("As próximas versões serão publicadas nesta linha do tempo com foco nas mudanças relevantes para clientes, administradores e operação da plataforma.")}
          </div>
        </div>
      </section>
    </>
  );
}

const supportInputClass =
  "w-full rounded-xl border border-slate-200 bg-white px-3.5 py-2.5 text-sm text-slate-900 outline-none transition placeholder:text-slate-400 focus:border-cyan-500 focus:ring-4 focus:ring-cyan-500/15 disabled:cursor-not-allowed disabled:opacity-60";
const supportLabelClass = "mb-1.5 block text-xs font-semibold uppercase tracking-[0.14em] text-slate-500";

// beta-license: tipo temporário, disponível apenas durante a fase beta —
// solicitação de chave de ativação adicional gratuita para avaliação acima da
// franquia de 5 dispositivos. Remover (front + validação do backend) ao abrir
// as vendas comerciais.
type SupportRequestType = "" | "bug" | "feature" | "beta-license";

function supportTemplates(t: (message: string) => string): Record<Exclude<SupportRequestType, "">, string> {
  return {
    bug: [
      t("Comportamento esperado: "),
      "",
      t("Comportamento observado: "),
      "",
      t("Passos para reproduzir:"),
      "1. ",
      "2. ",
      "3. ",
      "",
      t("Frequência/reprodutibilidade (sempre, intermitente, uma vez): "),
      t("Data/hora aproximada e fuso horário: "),
      t("Versão do servidor DMC: "),
      t("Versão do agente: "),
      t("Plataforma/arquitetura e sistema operacional do dispositivo afetado: "),
      t("Navegador e versão (se envolver interface web ou desktop remoto): "),
      t("Particularidades (proxy, VPN, firewall, Terminal Server, Wayland/X11, UAC, políticas corporativas): "),
      t("Capturas de tela ou vídeo (descreva; enviaremos canal seguro se necessário): "),
      t("Logs relevantes (remova senhas, tokens, chaves privadas e dados pessoais): "),
    ].join("\n"),
    feature: [
      t("Problema ou necessidade que o recurso resolveria: "),
      "",
      t("Comportamento desejado: "),
      "",
      t("Quem se beneficia e em que fluxo de trabalho: "),
      "",
      t("Alternativas ou contornos utilizados atualmente: "),
      "",
      t("Impacto/urgência percebidos e exemplos de uso real: "),
    ].join("\n"),
    "beta-license": [
      t("Quantidade de dispositivos que pretende administrar na avaliação: "),
      "",
      t("Justificativa para avaliar acima da franquia gratuita de 5 dispositivos: "),
      "",
      t("Cenário de avaliação (suporte a clientes, laboratório, frota própria, homologação, outro): "),
      t("Sistemas operacionais dos dispositivos que serão gerenciados: "),
      t("A instalação do servidor já está ativada na sua conta? (sim/não): "),
      "",
      t("A solicitação é analisada individualmente. Se aprovada, uma chave de ativação válida por 1 ano é enviada ao e-mail de contato informado neste formulário."),
    ].join("\n"),
  };
}

function SupportRequestForm() {
  const { t, lang } = usePortalLang();
  const [requestType, setRequestType] = useState<SupportRequestType>("");
  const [summary, setSummary] = useState("");
  const [message, setMessage] = useState("");
  const [contactEmail, setContactEmail] = useState("");
  const [honeypot, setHoneypot] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");
  const [sentTicket, setSentTicket] = useState<{ number: number; id?: string } | null>(null);

  const chooseType = (type: Exclude<SupportRequestType, "">) => {
    const templates = supportTemplates(t);
    const untouchedOrTemplate = message.trim() === "" || Object.entries(templates).some(([key, text]) => key !== type && message === text);
    if (untouchedOrTemplate) {
      setMessage(templates[type]);
    }
    setRequestType(type);
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (requestType === "" || submitting) {
      return;
    }
    setSubmitting(true);
    setError("");
    try {
      const response = await api<{ status: string; ticket_number: number; ticket_id?: string }>("/support/requests", {
        method: "POST",
        body: {
          type: requestType,
          summary: summary.trim(),
          message: message.trim(),
          contact_email: contactEmail.trim(),
          locale: lang,
          website: honeypot,
        },
      });
      setSentTicket(response.ticket_number ? { number: response.ticket_number, id: response.ticket_id } : null);
      setSent(true);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível enviar a solicitação agora. Tente novamente em instantes."));
    } finally {
      setSubmitting(false);
    }
  };

  if (sent) {
    return (
      <div className="marketing-support-panel">
        <div>
          <div className="marketing-eyebrow">{t("Solicitação enviada")}</div>
          <h2 className="mt-3 text-2xl font-bold text-slate-950">{t("Recebemos o seu relatório.")}</h2>
          {sentTicket ? (
            <p className="mt-3 max-w-2xl text-sm leading-7 text-slate-600">
              {t("O chamado #{number} foi aberto e registrado na fila de suporte da Anducore.", { number: sentTicket.number })}
              {sentTicket.id ? (
                <>
                  {" "}
                  {t("Você está autenticado — acompanhe e responda pela sua área do cliente:")}{" "}
                  <a className="font-semibold text-cyan-700 underline-offset-2 hover:underline" href={`#/conta/suporte/${encodeURIComponent(sentTicket.id)}`}>
                    {t("ver chamado #{number}", { number: sentTicket.number })}
                  </a>
                  .
                </>
              ) : null}
            </p>
          ) : null}
          <p className="mt-3 max-w-2xl text-sm leading-7 text-slate-600">
            {t("A solicitação foi entregue à equipe de suporte da Anducore. Se você informou um e-mail de contato, responderemos por ele; caso contrário, acompanhe as próximas versões e a página de evolução.")}
          </p>
          <button
            type="button"
            className="marketing-button marketing-button-secondary mt-5"
            onClick={() => {
              setSent(false);
              setRequestType("");
              setSummary("");
              setMessage("");
              setContactEmail("");
            }}
          >
            {t("Enviar outra solicitação")}
          </button>
        </div>
      </div>
    );
  }

  const typeButtonClass = (type: Exclude<SupportRequestType, "">) =>
    `flex-1 rounded-xl border px-4 py-3 text-left text-sm font-semibold transition focus:outline-none focus:ring-4 focus:ring-cyan-500/20 ${
      requestType === type
        ? "border-cyan-500 bg-cyan-50 text-cyan-900 shadow-[0_10px_30px_rgb(8_145_178/0.15)]"
        : "border-slate-200 bg-white text-slate-600 hover:border-cyan-300 hover:text-slate-900"
    }`;

  return (
    <article className="rounded-3xl border border-cyan-100 bg-white/88 p-6 shadow-[0_20px_60px_rgb(8_145_178/0.08)] backdrop-blur sm:p-8">
      <div className="marketing-eyebrow">{t("Formulário de suporte")}</div>
      <h2 className="mt-3 text-2xl font-bold tracking-[-0.025em] text-slate-950">{t("Bug Report, Feature Request ou chave beta")}</h2>
      <p className="mt-3 max-w-2xl text-sm leading-7 text-slate-600">
        {t("Escolha o tipo, resuma o assunto e descreva o contexto. O envio não exige conta nem dados de contato — se estiver autenticado, vinculamos a solicitação à sua conta automaticamente.")}
      </p>
      <div className="mt-4 max-w-2xl rounded-2xl border border-cyan-100 bg-cyan-50/70 p-4 text-sm leading-6 text-slate-700">
        {t("Com conta no portal, você abre e acompanha chamados na área do cliente — histórico, respostas e capturas de tela em um só lugar.")}{" "}
        <a className="font-semibold text-cyan-700 underline decoration-cyan-300 underline-offset-2 hover:text-cyan-900" href="#/conta/suporte">
          {t("Ir para meus chamados")}
        </a>
      </div>

      <form className="mt-6 space-y-5" onSubmit={submit}>
        <div>
          <span className={supportLabelClass}>{t("Tipo da solicitação (obrigatório)")}</span>
          <div className="flex flex-col gap-3 sm:flex-row">
            <button type="button" className={typeButtonClass("bug")} aria-pressed={requestType === "bug"} onClick={() => chooseType("bug")}>
              [Bug Report]
              <span className="mt-1 block text-xs font-normal leading-5">{t("Defeito, comportamento inesperado, falha ou problema operacional.")}</span>
            </button>
            <button type="button" className={typeButtonClass("feature")} aria-pressed={requestType === "feature"} onClick={() => chooseType("feature")}>
              [Feature Request]
              <span className="mt-1 block text-xs font-normal leading-5">{t("Sugestão de novo recurso, melhoria ou alteração de comportamento.")}</span>
            </button>
            <button type="button" className={typeButtonClass("beta-license")} aria-pressed={requestType === "beta-license"} onClick={() => chooseType("beta-license")}>
              [Beta Key Request]
              <span className="mt-1 block text-xs font-normal leading-5">{t("Somente durante o beta: solicite gratuitamente uma chave de ativação para avaliar acima dos 5 dispositivos gratuitos.")}</span>
            </button>
          </div>
        </div>

        <label className="block">
          <span className={supportLabelClass}>{t("Resumo (obrigatório)")}</span>
          <input
            className={supportInputClass}
            value={summary}
            onChange={(event) => setSummary(event.target.value)}
            maxLength={160}
            required
            placeholder={t("Ex.: Falha ao atualizar agente Windows para a versão mais recente")}
          />
        </label>

        <label className="block">
          <span className={supportLabelClass}>
            {requestType === "beta-license" ? t("E-mail de contato (obrigatório)") : t("E-mail de contato (opcional)")}
          </span>
          <input
            type="email"
            className={supportInputClass}
            value={contactEmail}
            onChange={(event) => setContactEmail(event.target.value)}
            maxLength={254}
            required={requestType === "beta-license"}
            placeholder="voce@empresa.com"
          />
          <span className="mt-1.5 block text-xs leading-5 text-slate-500">
            {requestType === "beta-license"
              ? t("Necessário para a entrega da chave de ativação caso a solicitação seja aprovada.")
              : t("Não é necessário para enviar o relatório — preencha somente se acreditar que o contato direto pode ajudar na investigação.")}
          </span>
        </label>

        <label className="block">
          <span className={supportLabelClass}>
            {requestType === "feature"
              ? t("Descrição do recurso (obrigatório)")
              : requestType === "beta-license"
                ? t("Justificativa e contexto (obrigatório)")
                : t("Descrição do problema (obrigatório)")}
          </span>
          <textarea
            className={`${supportInputClass} min-h-72 resize-y font-mono text-[13px] leading-6`}
            value={message}
            onChange={(event) => setMessage(event.target.value)}
            required
            placeholder={requestType === "" ? t("Selecione o tipo da solicitação para preencher o modelo de triagem.") : undefined}
          />
          <span className="mt-1.5 block text-xs leading-5 text-slate-500">
            {t("Não inclua senhas, códigos TOTP, chaves privadas, códigos de ativação ou logs com credenciais.")}
          </span>
        </label>

        <input
          type="text"
          name="website"
          value={honeypot}
          onChange={(event) => setHoneypot(event.target.value)}
          className="hidden"
          tabIndex={-1}
          autoComplete="off"
          aria-hidden="true"
        />

        {error !== "" ? (
          <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm leading-6 text-red-800">{error}</div>
        ) : null}

        <div className="flex flex-col items-start justify-between gap-4 sm:flex-row sm:items-center">
          <p className="text-xs leading-5 text-slate-500">
            {t("O conteúdo é enviado à equipe de suporte por e-mail, com metadados mínimos de entrega. Não anexe backups completos, bancos de dados ou dumps — o suporte orientará um canal separado após a triagem, se necessário.")}
          </p>
          <button type="submit" className="marketing-button marketing-button-primary shrink-0" disabled={submitting || requestType === ""}>
            {submitting ? t("Enviando...") : t("Enviar solicitação")}
          </button>
        </div>
      </form>
    </article>
  );
}

function SupportPage() {
  const { t } = usePortalLang();
  return (
    <>
      <PageHero
        eyebrow={t("Suporte")}
        title={t("Suporte com contexto, sem expor credenciais.")}
        description={t("Precisa falar com a equipe? Abra uma solicitação de suporte — Bug Report, Feature Request e, durante o beta, pedidos de chave de avaliação chegam direto a nós. Antes, vale consultar os guias de uso e o checklist de diagnóstico abaixo, que resolvem os problemas mais comuns sem chamado.")}
      >
        <div className="flex flex-wrap gap-3">
          <a className="marketing-button marketing-button-primary" href="#/conta/suporte">{t("Abrir solicitação registrada")}</a>
          <a className="marketing-button marketing-button-secondary" href="/suporte/solicitacao">{t("Solicitação anônima")}</a>
          <a className="marketing-button marketing-button-secondary" href="/guias">{t("Consultar os guias")}</a>
        </div>
      </PageHero>
      <section className="marketing-section pt-0">
        <div className="marketing-container grid grid-cols-1 gap-5 md:grid-cols-3">
          <FeatureCard icon="support" title={t("Suporte operacional")} tone="white">{t("Instalação, inicialização de serviços, acesso ao console, autorregistro de agentes, aprovação de dispositivos e atualização.")}</FeatureCard>
          <FeatureCard icon="license" title={t("Suporte de licenciamento")} tone="white">{t("Ativação, renovação, capacidade esgotada, revogação, migração, recuperação de ativação e inconsistências de estado.")}</FeatureCard>
          <FeatureCard icon="shield" title={t("Suporte de conta")} tone="white">{t("Acesso, confirmação de e-mail, recuperação de senha, MFA e segurança da conta comercial — sempre sem solicitar senha ou código TOTP.")}</FeatureCard>
        </div>

        <div className="mt-10">
          <SectionHeading
            eyebrow={t("Compatibilidade")}
            title={t("Requisitos mínimos e plataformas homologadas")}
            description={t("Esta lista é intencionalmente conservadora: publicamos somente plataformas já validadas em operação real. As especificações podem sofrer revisão até o lançamento final do produto.")}
          />
          <div className="mt-8 grid grid-cols-1 gap-5 lg:grid-cols-3">
            <ContentPanel eyebrow={t("Servidor DMC")} title={t("Plataformas e dimensionamento")}>
              <CheckList items={[
                t("Windows Server 2022 e 2025 x64 (MSI); Windows 11 Pro/Enterprise x64 apenas para laboratório ou pequenas instalações não críticas."),
                t("Ubuntu Server 22.04 LTS e 24.04 LTS com systemd (DEB) — amd64 como plataforma principal e arm64 em suporte controlado para ambientes validados."),
                t("Outras distribuições Linux podem funcionar, mas exigem validação própria antes de uso operacional."),
                t("Referência para até 50 dispositivos e 2 sessões remotas simultâneas: 2 vCPU, 4 GB de RAM, 80 GB em SSD local e 10 Mbps simétricos."),
                t("Até 250 dispositivos e 10 sessões: 4 vCPU, 8 GB, 200 GB SSD e 50 Mbps; até 1.000 e 25 sessões: 8 vCPU, 16 GB, 500 GB e 200 Mbps."),
                t("Portas: TCP 8080 (console e API) e UDP 49999 (vídeo do desktop remoto); saída HTTPS ao portal de licenciamento e relógio sincronizado."),
                t("Instalação sempre em disco local; nesta fase o serviço usa HTTP simples — mantenha-o em rede controlada ou atrás de reverse proxy com TLS."),
              ]} />
            </ContentPanel>
            <ContentPanel eyebrow={t("Agente Windows")} title={t("Plataformas suportadas")}>
              <CheckList items={[
                t("Windows 11 x64 e Windows Server 2022/2025 x64 são as plataformas principais (MSI)."),
                t("Windows 10 x64 apenas em edições LTSC/ESU ainda suportadas, como compatibilidade."),
                t("Windows Server 2012 R2 e anteriores: somente pelo pacote do sabor legado, com conjunto reduzido de recursos — sem terminal remoto ConPTY — e ciclo de vida transitório."),
                t("Windows ARM64: ainda sem pacote nativo; a emulação x64 pode funcionar, mas não é uma configuração homologada."),
                t("Mínimo recomendado: 150 MB de RAM livre em repouso, 250 MB de disco, saída TCP ao servidor e relógio sincronizado."),
              ]} />
            </ContentPanel>
            <ContentPanel eyebrow={t("Agente Linux")} title={t("Plataformas suportadas")}>
              <CheckList items={[
                t("Ubuntu 22.04/24.04 e Debian 12 com systemd, nas arquiteturas amd64 e arm64 (DEB)."),
                t("Outras distribuições compatíveis com systemd podem funcionar, mas exigem validação antes de uso amplo."),
                t("O agente executa como root nesta etapa — terminal, comandos e administração do sistema exigem privilégio."),
                t("Desktop remoto em Linux: visualização em sessões X11 e captura estática em X11/Wayland de melhor esforço; controle de input e terminal em contexto de usuário permanecem exclusivos do Windows nesta fase."),
                t("Atualização remota assinada disponível a partir do agente 0.1.41; versões anteriores exigem uma atualização manual inicial."),
              ]} />
            </ContentPanel>
          </div>
          <div className="mt-5">
            <MiniCard title={t("Antes de dimensionar")}>
              {t("Estas especificações refletem somente o que já foi homologado nesta fase e podem sofrer revisão até o lançamento final do produto. Novas plataformas entram na lista apenas após validação; para ambientes fora desta lista ou portes maiores, fale com o suporte antes de implantar.")}
            </MiniCard>
          </div>
        </div>

        <div className="mt-10 grid grid-cols-1 gap-5 lg:grid-cols-[1.05fr_0.95fr]">
          <ContentPanel eyebrow={t("Antes de abrir uma solicitação")} title={t("Checklist de diagnóstico inicial")}>
            <CheckList items={[
              t("Confirme a versão exibida no console DMC e a versão do agente ou instalador envolvido."),
              t("Verifique se os serviços DMCServer/DMCAgent estão em execução no Windows ou se dmc-agent.service está ativo no Linux."),
              t("Teste o healthcheck local do servidor antes de investigar rede, firewall ou agentes."),
              t("Confirme se a instalação está ativada e se há capacidade licenciada disponível antes de aprovar dispositivos."),
              t("Para agentes pendentes, verifique URL do servidor, código de enrollment, conectividade e log do serviço."),
              t("Para licenciamento, registre a mensagem exata da interface e o horário aproximado do erro."),
              t("Reinicie apenas depois de preservar logs relevantes, para não perder evidências da falha original."),
            ]} />
            <CommandBlock lines={[
              "Get-Service DMCServer",
              "Invoke-RestMethod http://127.0.0.1:8080/api/v1/health",
              "Get-Service DMCAgent",
              "systemctl status dmc-agent.service",
              "journalctl -u dmc-agent.service -n 80 --no-pager",
            ]} />
          </ContentPanel>

          <div className="grid grid-cols-1 content-start gap-5">
            <ContentPanel eyebrow={t("Informações úteis")} title={t("O que reunir com segurança")}>
              <CheckList items={[
                t("Versão do servidor, do agente e do portal exibida em healthcheck ou interface."),
                t("Descrição objetiva do que foi feito, resultado esperado e resultado observado."),
                t("Mensagem de erro completa, horário aproximado e se o problema é repetível."),
                t("Trechos relevantes de log, removendo endereços internos, nomes de usuários ou dados que não sejam necessários."),
                t("Identificador público da instalação ou fingerprint, quando aplicável — nunca a chave privada."),
              ]} />
            </ContentPanel>
            <ContentPanel eyebrow={t("Nunca envie")} title={t("Informações proibidas em chamados")}>
              <CheckList items={[
                t("Senhas de qualquer usuário, códigos TOTP ou segredos de autenticador."),
                t("Chaves privadas de instalação, licenciamento, assinatura ou certificados."),
                t("Códigos de ativação ainda válidos ou credenciais de renovação."),
                t("Conteúdo de terminal, arquivos ou inventário com dados pessoais/empresariais sem necessidade e revisão."),
              ]} />
            </ContentPanel>
            <MiniCard title={t("Contato direto")}>
              {t("Prefere e-mail? Escreva para")} <a className="font-semibold text-cyan-700 underline decoration-cyan-300 underline-offset-2 hover:text-cyan-900" href="mailto:support@anducore.com">support@anducore.com</a> — {t("o formulário de solicitação também chega a esse endereço.")}
            </MiniCard>
          </div>
        </div>

        <div className="mt-10">
          <div className="rounded-3xl border border-cyan-100 bg-white/88 p-6 shadow-[0_20px_60px_rgb(8_145_178/0.08)] backdrop-blur sm:p-8">
            <div className="flex flex-col items-start justify-between gap-6 sm:flex-row sm:items-center">
              <div>
                <div className="marketing-eyebrow">{t("Solicitação formal")}</div>
                <h2 className="mt-3 text-2xl font-bold tracking-[-0.025em] text-slate-950">{t("Checklist feito? Escolha como abrir a solicitação.")}</h2>
                <p className="mt-3 max-w-2xl text-sm leading-7 text-slate-600">
                  {t("O formulário dedicado guia o Bug Report, o Feature Request e — somente durante o beta — a solicitação de chave de ativação adicional gratuita para avaliação. O envio não exige conta nem dados de contato (exceto o e-mail para entrega da chave beta) — se estiver autenticado, vinculamos a solicitação à sua conta automaticamente.")}
                </p>
              </div>
              <div className="w-full shrink-0 sm:max-w-[19rem]">
                <a className="marketing-button marketing-button-primary w-full" href="#/conta/suporte">{t("Abrir solicitação registrada")}</a>
                <p className="mt-1.5 text-center text-xs leading-5 text-slate-500">{t("Recomendado: com login, o chamado fica na sua conta — histórico, respostas e capturas de tela.")}</p>
                <a className="marketing-button marketing-button-secondary mt-3 w-full" href="/suporte/solicitacao">{t("Abrir solicitação anônima")}</a>
                <p className="mt-1.5 text-center text-xs leading-5 text-slate-500">{t("Sem login — respondemos pelo e-mail de contato informado.")}</p>
              </div>
            </div>
          </div>
        </div>
      </section>
    </>
  );
}

function SupportRequestPage() {
  const { t } = usePortalLang();
  return (
    <>
      <PageHero
        eyebrow={t("Suporte")}
        title={t("Abrir solicitação de suporte anônima.")}
        description={t("Bug Report, Feature Request ou chave de avaliação beta com modelo de triagem guiado. Se o problema for de uso, os guias de operação podem resolver imediatamente — e o checklist de diagnóstico ajuda a reunir as evidências certas.")}
      >
        <div className="flex flex-wrap gap-3">
          <a className="marketing-button marketing-button-secondary" href="/suporte">{t("Voltar ao suporte")}</a>
          <a className="marketing-button marketing-button-secondary" href="/guias">{t("Consultar os guias")}</a>
        </div>
      </PageHero>
      <section className="marketing-section pt-0">
        <div className="marketing-container">
          <SupportRequestForm />
        </div>
      </section>
    </>
  );
}

function AboutPage() {
  const { t } = usePortalLang();
  return (
    <>
      <PageHero
        eyebrow={t("Sobre nós")}
        title={t("Software de infraestrutura com controle, clareza e evolução verificável.")}
        description={t("A Anducore desenvolve o DMC para profissionais de TI que precisam administrar dispositivos reais sem transferir o controle operacional do ambiente para uma nuvem terceira.")}
      />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid grid-cols-1 gap-5 lg:grid-cols-3">
          <FeatureCard icon="spark" title={t("Propósito")} tone="white">{t("Reduzir a complexidade de operar, dar suporte e manter dispositivos sem exigir que o cliente abra mão da própria infraestrutura.")}</FeatureCard>
          <FeatureCard icon="check" title={t("Método")} tone="white">{t("Desenvolvimento por marcos pequenos e validados, documentação operacional, correção pela causa raiz e transparência sobre limitações.")}</FeatureCard>
          <FeatureCard icon="shield" title={t("Princípio")} tone="white">{t("Segurança, privacidade e licenciamento fazem parte da arquitetura do produto — não são camadas comerciais adicionadas depois.")}</FeatureCard>
        </div>

        <div className="mt-10 grid grid-cols-1 items-start gap-5 lg:grid-cols-[1.08fr_0.92fr]">
          <ContentPanel eyebrow={t("O que acreditamos")} title={t("Ferramentas de administração devem respeitar quem opera o ambiente")}>
            <p>
              {t("Profissionais de TI precisam de visibilidade, controle e auditabilidade. Também precisam entender o que acontece quando uma instalação falha, quando uma licença é renovada ou quando um agente é atualizado. O DMC foi concebido para tornar essas operações explícitas, verificáveis e documentadas.")}
            </p>
            <p className="mt-3">
              {t("Por isso o servidor é self-hosted e single-tenant: cada organização executa sua própria instalação. O portal comercial existe para contas, licenciamento, distribuição autenticada e evolução do produto — não para centralizar os dados operacionais dos clientes.")}
            </p>
            <p className="mt-3">
              {t("A evolução é intencionalmente progressiva. Em vez de prometer uma plataforma completa desde o primeiro dia, publicamos incrementos validados e registramos publicamente o que muda em cada versão.")}
            </p>
          </ContentPanel>

          <div className="grid grid-cols-1 content-start gap-5">
            <ContentPanel eyebrow={t("Compromissos públicos")} title={t("Como queremos operar")}>
              <CheckList items={[
                t("Ser claros sobre o que já funciona, o que está em validação e o que ainda não foi implementado."),
                t("Evitar coleta desnecessária e separar dados comerciais de dados operacionais."),
                t("Distribuir artefatos com metadados e hashes verificáveis."),
                t("Documentar instalação, operação, problemas conhecidos e decisões relevantes."),
                t("Priorizar correções de segurança, integridade de licenciamento e previsibilidade operacional."),
              ]} />
            </ContentPanel>
            <ContentPanel eyebrow={t("Estágio atual")} title={t("Produto em construção validada")}>
              <p>
                {t("O Anducore DMC já possui servidor self-hosted, agentes Windows e Linux, desktop remoto com visualização e controle em Windows (visualização em Linux X11), terminal e comandos remotos, transferência de arquivos, backup, atualização remota de agentes, licenciamento, portal comercial e downloads autenticados. Controle remoto em Linux, suporte a Wayland, plataformas adicionais (macOS, Android), automações avançadas e a abertura comercial completa continuam no roteiro.")}
              </p>
            </ContentPanel>
          </div>
        </div>

        <div className="mt-5">
          <ContentPanel eyebrow={t("Quem está por trás")} title={t("Responsável identificado, sem anonimato")}>
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_280px]">
              <div>
                <p>
                  {t("O Anducore DMC é desenvolvido e mantido por André Ricardo Duarte, de Monte Mor, SP — Brasil. Nesta fase beta, o produto é operado por pessoa física; a constituição societária (CNPJ) será providenciada junto com a abertura comercial.")}
                </p>
                <p className="mt-3">
                  {t("Profissional de TI com mais de 25 anos de experiência na administração de ambientes industriais — atualmente gerente de TI na GVS Filter Technology, com passagem por consultoria para a DeLaval e graduação em Ciência da Computação. O DMC nasce dessa vivência: uma ferramenta para quem opera TI de verdade.")}
                </p>
                <p className="mt-3">
                  {t("A motivação foi prática: ao longo da carreira, as ferramentas disponíveis sempre deixavam a desejar em algum ponto — recursos que faltavam, complexidade desnecessária ou fragilidades de confiança e transparência. O DMC foi concebido para resolver esses problemas de uma vez, mantendo o controle na mão de quem opera.")}
                </p>
                <p className="mt-3">
                  {t("Sobre continuidade: por ser self-hosted, a instalação e os dados operacionais ficam na infraestrutura do cliente — a dependência da Anducore se limita a licenciamento e atualizações.")}
                </p>
              </div>
              <aside className="h-fit rounded-2xl border border-cyan-100 bg-cyan-50/55 p-5">
                <div className="text-base font-bold text-slate-950">André Ricardo Duarte</div>
                <div className="mt-1 text-sm text-slate-600">{t("Fundador e desenvolvedor")}</div>
                <div className="mt-1 text-sm text-slate-600">Monte Mor, SP — Brasil</div>
                <ul className="mt-4 space-y-2 border-t border-cyan-100 pt-4 text-sm">
                  <li className="flex gap-2">
                    <span className="font-semibold text-slate-800">{t("Contato")}:</span>
                    <a className="text-cyan-700 underline decoration-cyan-300 underline-offset-2 hover:text-cyan-900" href="mailto:support@anducore.com">support@anducore.com</a>
                  </li>
                  <li className="flex gap-2">
                    <span className="font-semibold text-slate-800">LinkedIn:</span>
                    <a className="text-cyan-700 underline decoration-cyan-300 underline-offset-2 hover:text-cyan-900" href="https://www.linkedin.com/in/andrericardoduarte/" target="_blank" rel="noopener noreferrer">in/andrericardoduarte</a>
                  </li>
                </ul>
              </aside>
            </div>
          </ContentPanel>
        </div>

        <div className="mt-10 grid grid-cols-1 gap-5 md:grid-cols-3">
          <MiniCard title={t("Transparência")}>{t("A página de evolução registra versões, correções e mudanças operacionais relevantes, inclusive durante a fase inicial.")}</MiniCard>
          <MiniCard title={t("Controle")}>{t("A instalação é operada pelo cliente, com aprovação manual de dispositivos e dados operacionais fora da infraestrutura da Anducore.")}</MiniCard>
          <MiniCard title={t("Responsabilidade")}>{t("Segurança é tratada em camadas, sem promessas absolutas e com orientação clara sobre o papel do cliente na operação segura.")}</MiniCard>
        </div>
      </section>
    </>
  );
}

function InvitePage() {
  const { t } = usePortalLang();
  const journey = [
    { step: t("Criar a conta"), text: t("Cadastre-se na área do cliente e confirme o e-mail pelo link recebido.") },
    { step: t("Gerar o código de ativação"), text: t("Na área do cliente, abra Códigos de ativação e gere um novo código — é ele que vincula sua instalação à conta.") },
    { step: t("Baixar o instalador do servidor"), text: t("Em Downloads, escolha o pacote da plataforma do seu servidor: MSI para Windows ou DEB para Linux.") },
    { step: t("Instalar o servidor"), text: t("A instalação exibe o EULA beta-1 integral na tela de aceite — instalar aceitando significa aceitar a versão contratual vigente.") },
    { step: t("Ativar"), text: t("Informe o código de ativação no servidor — a instalação recebe a franquia gratuita de 5 dispositivos.") },
    { step: t("Instalar agentes"), text: t("Nos dispositivos gerenciados: MSI Windows com propriedades de enrollment ou DEB Linux com /etc/dmc/dmc-agent.json. O guia de início rápido detalha cada passo.") },
    { step: t("Usar e reportar"), text: t("Explore o console e reporte o que encontrar: Bug Reports e Feature Requests chegam diretamente na minha caixa de entrada.") },
  ];
  return (
    <>
      <PageHero
        eyebrow={t("Convite pessoal")}
        title={t("Você foi convidado para o beta fechado do Anducore DMC.")}
        description={t("Esta página é a versão web do convite que enviei por mensagem — o que é o produto, o que o beta inclui e como começar. Qualquer dúvida, fale comigo pelo canal em que você recebeu este link.")}
      />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid grid-cols-1 items-start gap-5 lg:grid-cols-[1.08fr_0.92fr]">
          <ContentPanel eyebrow={t("O que você vai testar")} title={t("Gerenciamento de dispositivos na sua infraestrutura")}>
            <p>
              {t("O Anducore DMC é uma plataforma self-hosted de gerenciamento de dispositivos: você instala o servidor na sua própria infraestrutura (Windows ou Linux), instala agentes leves nos dispositivos e opera tudo pelo navegador — inventário, monitor de recursos, desktop remoto com consentimento do usuário, terminal remoto, transferência de arquivos e atualização remota de agentes.")}
            </p>
            <p className="mt-3">
              {t("Nada é hospedado na minha infraestrutura: a instalação e os dados operacionais ficam com você. O portal existe para conta, licenciamento e distribuição autenticada dos pacotes.")}
            </p>
            <p className="mt-3">
              {t("Trate como um beta de verdade: o produto está em validação, parte do roteiro ainda está em construção e erros podem acontecer — recomendo uma instalação de teste ou laboratório. Cada problema reportado melhora diretamente a próxima versão, e o registro de evolução é público.")}
            </p>
          </ContentPanel>
          <div className="grid grid-cols-1 content-start gap-5">
            <ContentPanel eyebrow={t("O que o convite inclui")} title={t("Acesso completo durante o beta")}>
              <CheckList items={[
                t("Franquia gratuita de 5 dispositivos na sua instalação."),
                t("Acesso completo ao console administrativo e à área do cliente."),
                t("Suporte direto com o desenvolvedor durante todo o teste."),
                t("Influência real no roteiro do produto — seus reports definem prioridades."),
              ]} />
            </ContentPanel>
            <ContentPanel eyebrow={t("Onde pedir ajuda")} title={t("Três canais, um destino")}>
              <CheckList items={[
                t("Formulário de suporte no site (Suporte → Solicitação de suporte) — não exige conta e chega como e-mail na minha caixa."),
                t("Atalho Suporte na barra lateral do console do servidor, que abre o mesmo formulário."),
                t("A conversa em que você recebeu este link — responder por ela também funciona."),
              ]} />
            </ContentPanel>
          </div>
        </div>

        <div className="mt-5">
          <ContentPanel eyebrow={t("Como começar")} title={t("Da conta ao primeiro dispositivo em sete passos")}>
            <ol className="mt-4 space-y-4">
              {journey.map((item, index) => (
                <li key={item.step} className="flex gap-4">
                  <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-cyan-700 text-xs font-bold text-white">{index + 1}</span>
                  <div>
                    <div className="font-semibold text-slate-900">{item.step}</div>
                    <div className="mt-0.5 text-sm leading-6 text-slate-600">{item.text}</div>
                  </div>
                </li>
              ))}
            </ol>
            <div className="mt-6 flex flex-wrap gap-3">
              <a className="marketing-button marketing-button-primary" href="/criar-conta">{t("Criar minha conta")}</a>
              <a className="marketing-button marketing-button-secondary" href="/guias/inicio-rapido">{t("Ler o guia de início rápido")}</a>
            </div>
          </ContentPanel>
        </div>
      </section>
      <CTABand
        title={t("Obrigado por topar testar — vamos construir isso juntos.")}
        description={t("André Ricardo Duarte — fundador e desenvolvedor do Anducore DMC")}
      />
    </>
  );
}

function PricingPage() {
  const { t } = usePortalLang();
  const plans: Array<{ name: string; highlight: string; price: string; description: string; features: string[]; action: string; href: string; badge?: string; featured?: boolean }> = [
    {
      name: "Free",
      highlight: t("Para avaliação, laboratório e pequenos ambientes"),
      price: "USD 0",
      description: t("Franquia gratuita ativada online e vinculada a uma instalação designada da conta."),
      features: [t("Até 5 dispositivos aprovados simultaneamente"), t("Uma instalação ativa com franquia por vez"), t("Ativação e renovação online"), t("Portal do cliente e downloads autenticados"), t("Funcionalidades principais sem limitação artificial")],
      action: t("Começar gratuitamente"),
      href: "/criar-conta",
    },
    {
      name: "Professional",
      highlight: t("Para equipes que precisam ampliar capacidade"),
      price: t("a partir de USD 1/dispositivo/mês"),
      description: t("Licenças adicionais e pacotes por assinatura mensal ou anual, somados à franquia gratuita quando aplicável."),
      features: [t("Capacidade somada à franquia gratuita quando aplicável"), t("Licenças individuais e pacotes"), t("Gestão comercial pelo portal"), t("Pacote 10 por USD 9/mês, Pacote 50 por USD 40/mês e Pacote 100 por USD 75/mês"), t("Assinatura anual com 20% de desconto sobre doze meses")],
      action: t("Entrar para contratar"),
      href: "/conta/assinaturas",
      badge: t("Indisponível no Beta"),
      featured: true,
    },
    {
      name: "Unlimited",
      highlight: t("Para grandes ambientes sem contagem de dispositivos"),
      price: "USD 350/mês ou USD 3.360/ano",
      description: t("Capacidade ilimitada de dispositivos em uma instalação, por assinatura mensal ou anual."),
      features: [t("Capacidade ilimitada na instalação contratada"), t("Substitui as demais assinaturas da mesma instalação, canceladas ao fim do período já pago"), t("Assinaturas de outras instalações não são afetadas"), t("Anual com 20% de desconto sobre doze meses"), t("Gestão comercial pelo portal")],
      action: t("Entrar para contratar"),
      href: "/conta/assinaturas",
      badge: t("Indisponível no Beta"),
    },
    {
      name: "Enterprise",
      highlight: t("Para requisitos contratuais e operacionais específicos"),
      price: t("Sob consulta"),
      description: t("Condições personalizadas para ambientes com exigências comerciais, de segurança ou capacidade específicas."),
      features: [t("Capacidade negociada"), t("Condições contratuais específicas"), t("Acompanhamento comercial"), t("Requisitos de implantação e segurança avaliados"), t("Disponibilização após o MVP comercial")],
      action: t("Conhecer o produto"),
      href: "/guias",
    },
  ];
  return (
    <>
      <PageHero
        eyebrow={t("Planos e preços")}
        title={t("Capacidade por dispositivo, licença verificável e portal de gestão.")}
        description={t("O licenciamento do DMC é contado por dispositivos administrados aprovados na instalação. Durante a fase Beta, somente a franquia gratuita de até 5 dispositivos está disponível para testes — a contratação de capacidade adicional ainda não está liberada, e os preços abaixo são indicativos e podem ser ajustados antes do lançamento comercial.")}
      />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid grid-cols-1 gap-5 lg:grid-cols-2 xl:grid-cols-4">
          {plans.map((plan) => (
            <article key={plan.name} className={`marketing-plan-card ${plan.featured ? "marketing-plan-card-featured" : ""}`}>
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2 className="text-2xl font-bold tracking-tight text-slate-950">{plan.name}</h2>
                  <p className="mt-1 text-sm font-medium text-cyan-700">{plan.highlight}</p>
                </div>
                {plan.badge ? <span className="marketing-beta-pill">{plan.badge}</span> : plan.featured ? <span className="marketing-version-pill">{t("assinatura")}</span> : null}
              </div>
              <div className="mt-7 border-y border-cyan-100 py-6">
                <div className="text-sm uppercase tracking-[0.16em] text-slate-400">{t("Preço")}</div>
                <div className="mt-2 text-3xl font-bold tracking-tight text-slate-950">{plan.price}</div>
                <p className="mt-2 text-sm leading-6 text-slate-600">{plan.description}</p>
              </div>
              <ul className="mt-6 space-y-3">
                {plan.features.map((feature) => (
                  <li key={feature} className="flex gap-3 text-sm leading-6 text-slate-600">
                    <MarketingIcon name="check" className="mt-1 h-4 w-4 shrink-0 text-cyan-700" />
                    {feature}
                  </li>
                ))}
              </ul>
              <a className={`marketing-button mt-8 w-full ${plan.name === "Free" ? "marketing-button-primary" : "marketing-button-secondary"}`} href={plan.href}>{plan.action}</a>
            </article>
          ))}
        </div>

        <div className="mt-10 grid grid-cols-1 gap-5 lg:grid-cols-[1.05fr_0.95fr]">
          <ContentPanel eyebrow={t("Como a capacidade é contada")} title={t("Dispositivos aprovados, não simplesmente instalados")}>
            <p>
              {t("Um agente instalado entra inicialmente como registro pendente de autorização. Nesse estado ele não pode ser administrado e não consome licença. Quando um administrador aprova o dispositivo, ele passa a consumir uma posição da capacidade licenciada. Ao remover um dispositivo administrado, a posição volta a ficar disponível.")}
            </p>
            <CommandBlock lines={[
              t("capacidade total = franquia gratuita atribuída + licenças pagas ativas"),
              t("franquia gratuita atual = 5 dispositivos, em uma instalação designada"),
            ]} />
            <p className="mt-3">{t("A capacidade efetiva é emitida no token de licença assinado, evitando cálculo divergente entre portal e servidor.")}</p>
          </ContentPanel>

          <ContentPanel eyebrow={t("Regras importantes")} title={t("Transparência antes da compra")}>
            <CheckList items={[
              t("Toda instalação, inclusive gratuita, exige conta comercial e ativação online."),
              t("A franquia gratuita é uma por conta e pode ser usada por uma única instalação por vez."),
              t("Reinstalações corretamente vinculadas podem reaproveitar posição sem consumir capacidade adicional."),
              t("Migração para outra instalação exige fluxo controlado e revogação da instalação anterior."),
              t("A licença é renovada periodicamente; há tolerância operacional para indisponibilidade temporária, conforme implementação vigente."),
              t("O catálogo interno é em dólar americano; impostos, moeda de cobrança e meios de pagamento são apresentados pelo checkout Paddle conforme a jurisdição."),
              t("Cancelamento interrompe renovações futuras e mantém a capacidade até o fim do período já pago; não há reembolso automático proporcional."),
              t("Cada instalação tem sua própria capacidade: é possível manter, por exemplo, um servidor gratuito, um servidor com pacotes e um servidor ilimitado na mesma conta."),
              t("Ao contratar o plano Ilimitado para uma instalação, as demais assinaturas dela são agendadas para cancelamento automático ao fim do período já pago, com aviso prévio antes da compra."),
            ]} />
          </ContentPanel>
        </div>

        <div className="mt-10">
          <div className="rounded-2xl border border-cyan-100 bg-white/80 p-5 text-sm leading-7 text-slate-600 shadow-sm">
            <strong className="text-slate-950">{t("Contratação durante o Beta:")}</strong> {t("nesta fase, somente a franquia gratuita de até 5 dispositivos está disponível, gerenciada na área do cliente. A compra de licenças pagas ainda não está liberada — os planos pagos serão disponibilizados no lançamento comercial — e os preços anunciados são indicativos e podem ser ajustados até lá. Para avaliar acima dos 5 dispositivos gratuitos, solicite gratuitamente uma chave de ativação pelo formulário de suporte: as solicitações são analisadas individualmente e, quando aprovadas, concedem licença válida por 1 ano. Condições jurídicas e fiscais definitivas também continuam sujeitas à revisão antes da abertura comercial ampla.")}
          </div>
        </div>
      </section>
    </>
  );
}

export function MarketingPageContent({ page, guide }: { page: "home" | "security" | "changelog" | "support" | "supportRequest" | "about" | "help" | "pricing" | "invite"; guide?: string }) {
  const pages: Record<typeof page, () => ReactNode> = {
    home: () => <HomePage />,
    security: () => <SecurityPage />,
    changelog: () => <ChangelogPage />,
    support: () => <SupportPage />,
    supportRequest: () => <SupportRequestPage />,
    about: () => <AboutPage />,
    help: () => <GuidesPage guideSlug={guide} />,
    pricing: () => <PricingPage />,
    invite: () => <InvitePage />,
  };
  return <>{pages[page]()}</>;
}
