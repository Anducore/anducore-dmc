import type { ReactNode } from "react";
import { CTABand, FeatureCard, MarketingIcon, PageHero, PlaceholderPanel, ProductVisual, SectionHeading } from "../components/marketing";

function HomePage() {
  return (
    <>
      <section className="marketing-hero">
        <div className="marketing-container grid items-center gap-14 py-16 lg:grid-cols-[1fr_0.94fr] lg:py-24">
          <div>
            <div className="marketing-hero-badge">
              <span className="h-2 w-2 rounded-full bg-cyan-500 shadow-[0_0_18px_rgb(6_182_212/0.8)]" />
              Device Management Center self-hosted
            </div>
            <h1 className="mt-7 max-w-4xl text-5xl font-bold tracking-[-0.055em] text-slate-950 sm:text-6xl lg:text-7xl">
              Gerencie dispositivos com o controle na sua infraestrutura.
            </h1>
            <p className="mt-6 max-w-2xl text-lg leading-8 text-slate-600 sm:text-xl sm:leading-9">
              O Anducore DMC centraliza administração, acesso remoto, monitoramento e licenciamento de dispositivos em um servidor operado por você — sem transformar seus dados em dependência de uma nuvem terceira.
            </p>
            <div className="mt-9 flex flex-wrap items-center gap-4">
              <a className="marketing-button marketing-button-primary marketing-button-large" href="#/criar-conta">Começar gratuitamente</a>
              <a className="marketing-button marketing-button-secondary marketing-button-large" href="#/planos">Ver planos</a>
            </div>
            <div className="mt-10 grid max-w-2xl gap-3 sm:grid-cols-3">
              {[
                ["Servidor próprio", "controle operacional e dados locais"],
                ["MFA obrigatório", "proteção das ações comerciais"],
                ["Franquia inicial", "cinco dispositivos por conta"],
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
            eyebrow="Plataforma"
            title="Uma base comercial preparada para o produto inteiro"
            description="O DMC reúne inventário, operação remota, licenciamento, documentação e portal do cliente em uma experiência única, mantendo a infraestrutura sob controle da organização."
          />
          <div className="mt-12 grid gap-5 md:grid-cols-2 xl:grid-cols-4">
            <FeatureCard icon="devices" title="Inventário centralizado">Acompanhe dispositivos administrados, estado, capacidade licenciada e dados operacionais em um console único.</FeatureCard>
            <FeatureCard icon="terminal" title="Operação remota">Terminal, comandos e fluxos de suporte pensados para administradores de TI e equipes técnicas.</FeatureCard>
            <FeatureCard icon="server" title="Arquitetura self-hosted">O servidor DMC permanece sob controle da organização cliente, com licenciamento online e tolerância operacional.</FeatureCard>
            <FeatureCard icon="shield" title="Segurança por desenho">MFA, sessões protegidas, auditoria, identidade criptográfica e confirmação de e-mail integram o ciclo de vida da conta.</FeatureCard>
          </div>
        </div>
      </section>

      <section className="marketing-section marketing-section-contrast">
        <div className="marketing-container grid items-center gap-12 lg:grid-cols-[0.9fr_1.1fr]">
          <SectionHeading
            align="left"
            eyebrow="Como funciona"
            title="Da conta comercial ao servidor ativado em poucos passos"
            description="O fluxo foi desenhado para ser simples para o cliente e seguro para a operação: conta verificada, MFA, código de ativação e servidor self-hosted vinculado à licença."
          />
          <div className="marketing-steps">
            {[
              ["01", "Crie e proteja sua conta", "Confirme o e-mail, configure MFA e mantenha controle sobre sessões e credenciais."],
              ["02", "Instale o servidor DMC", "Execute a instalação self-hosted no ambiente da organização e acesse o console administrativo."],
              ["03", "Ative e administre", "Gere o código no portal, vincule a instalação e acompanhe licença, capacidade e renovações."],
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
        <div className="marketing-container grid gap-5 lg:grid-cols-3">
          <div className="marketing-story-card lg:col-span-2">
            <div className="marketing-eyebrow">Direção do produto</div>
            <h2 className="mt-3 text-3xl font-bold tracking-[-0.03em] text-slate-950">Feito para profissionais que precisam administrar ambientes reais.</h2>
            <p className="mt-4 max-w-3xl text-base leading-8 text-slate-600">
              O DMC evolui por etapas validadas: servidor, agentes, aprovação de dispositivos, terminal remoto, backup, licenciamento e portal comercial. A página de evolução será o canal público para acompanhar o que muda em cada versão.
            </p>
            <a className="mt-7 inline-flex items-center gap-2 font-semibold text-cyan-700 transition hover:text-cyan-800" href="#/evolucao">
              Acompanhar evolução <span aria-hidden="true">→</span>
            </a>
          </div>
          <div className="grid gap-5">
            <PlaceholderPanel icon="docs" title="Documentação e manuais" description="A central de ajuda já possui espaço reservado para instalação, primeiros passos e manuais completos." />
            <PlaceholderPanel icon="support" title="Suporte por instalação" description="Solicitações associadas à conta e à instalação licenciada, com contexto para acelerar o diagnóstico." />
          </div>
        </div>
      </section>

      <CTABand />
    </>
  );
}

function SecurityPage() {
  return (
    <>
      <PageHero eyebrow="Segurança e LGPD" title="Segurança como parte da arquitetura, não como adorno." description="Esta página apresentará as decisões de segurança, privacidade, proteção de dados e adequação à LGPD do Anducore DMC e do portal comercial." />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid gap-5 md:grid-cols-2 xl:grid-cols-4">
          <FeatureCard icon="lock" title="Autenticação reforçada" tone="white">MFA TOTP, confirmação de e-mail, sessões protegidas e invalidação de sessões em recuperação de senha.</FeatureCard>
          <FeatureCard icon="shield" title="Identidade criptográfica" tone="white">Instalações possuem identidade Ed25519 e prova de posse; licenças são assinadas e verificadas localmente.</FeatureCard>
          <FeatureCard icon="server" title="Privacidade por arquitetura" tone="white">O servidor DMC é self-hosted e single-tenant, reduzindo exposição operacional e mantendo dados sob controle do cliente.</FeatureCard>
          <FeatureCard icon="docs" title="LGPD e transparência" tone="white">Espaço reservado para bases legais, finalidade dos dados, retenção, direitos dos titulares e contatos de privacidade.</FeatureCard>
        </div>
        <div className="marketing-container mt-10 grid gap-5 lg:grid-cols-2">
          <PlaceholderPanel icon="license" title="Política de segurança" description="Práticas de desenvolvimento seguro, gestão de vulnerabilidades, atualizações e responsabilidades da plataforma." />
          <PlaceholderPanel icon="users" title="Privacidade e proteção de dados" description="Informações sobre dados tratados no portal, dados que permanecem no servidor do cliente e controles aplicáveis." />
        </div>
      </section>
      <CTABand title="Transparência técnica também faz parte do produto." description="As páginas de segurança e LGPD serão consolidadas junto com o MVP comercial e revisadas antes da disponibilização pública ampla." />
    </>
  );
}

function ChangelogPage() {
  const releases = [
    ["0.1.24", "Downloads autenticados", "Catálogo de artefatos com validação de integridade, hashes SHA-256 e instaladores Windows disponíveis na área do cliente."],
    ["0.1.23", "Experiência comercial do portal", "Site público reestruturado, páginas institucionais, área de downloads e tema claro/escuro/sistema na conta."],
    ["0.1.22", "Ciclo de vida de contas", "Confirmação de e-mail, recuperação de senha, revogação e migração controlada de instalações."],
    ["0.1.21", "Portal operacional inicial", "Cadastro, MFA, emissão de códigos e visualização de instalações pelo navegador."],
    ["0.1.20", "Recuperação de ativação", "Tolerância de relógio e reativação segura da mesma identidade de instalação."],
    ["0.1.19", "Licenciamento ponta a ponta", "Portal, servidor DMC, ativação online, renovação e limite de capacidade."],
  ];
  return (
    <>
      <PageHero eyebrow="Evolução do produto" title="Acompanhe o que muda a cada versão." description="Uma linha do tempo pública para release notes, melhorias, correções e mudanças operacionais relevantes do Anducore DMC." />
      <section className="marketing-section pt-0">
        <div className="marketing-container max-w-4xl">
          <div className="marketing-timeline">
            {releases.map(([version, title, description], index) => (
              <article key={version} className="marketing-release">
                <div className="marketing-release-marker">{index === 0 ? <span /> : null}</div>
                <div className="marketing-release-card">
                  <div className="flex flex-wrap items-center gap-3">
                    <span className="marketing-version-pill">v{version}</span>
                    <span className="text-xs font-semibold uppercase tracking-[0.16em] text-slate-400">registro de versão</span>
                  </div>
                  <h2 className="mt-3 text-xl font-bold text-slate-950">{title}</h2>
                  <p className="mt-2 text-sm leading-7 text-slate-600">{description}</p>
                </div>
              </article>
            ))}
          </div>
          <div className="mt-8 rounded-2xl border border-cyan-100 bg-cyan-50/70 p-5 text-sm leading-7 text-cyan-950">
            As próximas versões serão publicadas nesta linha do tempo com foco nas mudanças relevantes para clientes, administradores e operação da plataforma.
          </div>
        </div>
      </section>
    </>
  );
}

function SupportPage() {
  return (
    <>
      <PageHero eyebrow="Suporte" title="Suporte contextualizado à sua instalação." description="A central de suporte será integrada à conta comercial para receber solicitações com contexto da instalação, versão e licença — sem expor credenciais ou dados sensíveis." />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid gap-5 md:grid-cols-3">
          <FeatureCard icon="support" title="Solicitação de suporte" tone="white">Abertura de chamados por conta, instalação, categoria e severidade.</FeatureCard>
          <FeatureCard icon="docs" title="Diagnóstico orientado" tone="white">Checklist de informações úteis, logs permitidos e orientações antes do envio.</FeatureCard>
          <FeatureCard icon="license" title="Suporte e licenciamento" tone="white">Atendimento para ativação, renovação, migração, revogação e capacidade licenciada.</FeatureCard>
        </div>
        <div className="marketing-container mt-10">
          <div className="marketing-support-panel">
            <div>
              <div className="marketing-eyebrow">Central em consolidação</div>
              <h2 className="mt-3 text-2xl font-bold text-slate-950">Formulário de abertura de chamado</h2>
              <p className="mt-3 max-w-2xl text-sm leading-7 text-slate-600">
                A abertura de chamados pelo portal será disponibilizada nesta área, com vínculo à instalação, categoria, descrição, impacto e anexos controlados.
              </p>
            </div>
            <a className="marketing-button marketing-button-primary" href="#/entrar">Entrar na conta</a>
          </div>
        </div>
      </section>
    </>
  );
}

function AboutPage() {
  return (
    <>
      <PageHero eyebrow="Sobre nós" title="Construindo ferramentas sérias para administração de infraestrutura." description="A Anducore desenvolve o DMC com foco em controle operacional, segurança incremental, software self-hosted e evolução validada por uso real." />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid gap-5 lg:grid-cols-3">
          <FeatureCard icon="spark" title="Propósito" tone="white">Reduzir a complexidade de administrar dispositivos sem exigir que o cliente abra mão do controle da própria infraestrutura.</FeatureCard>
          <FeatureCard icon="check" title="Método" tone="white">Desenvolvimento por marcos, validação técnica, documentação operacional e correções orientadas pela causa raiz.</FeatureCard>
          <FeatureCard icon="users" title="Relação com clientes" tone="white">Transparência sobre evolução, limitações conscientes, segurança e caminho de maturação do produto.</FeatureCard>
        </div>
        <div className="marketing-container mt-10 grid gap-5 lg:grid-cols-2">
          <PlaceholderPanel icon="server" title="A empresa" description="Espaço reservado para apresentação institucional, história, contatos comerciais e informações corporativas." />
          <PlaceholderPanel icon="shield" title="Compromissos" description="Espaço reservado para princípios públicos de segurança, privacidade, qualidade e suporte." />
        </div>
      </section>
    </>
  );
}

function HelpPage() {
  return (
    <>
      <PageHero eyebrow="Central de ajuda" title="Da instalação inicial aos manuais completos." description="Guias de implantação, primeiros passos, operação diária e referência técnica serão organizados nesta central para clientes e administradores." />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid gap-8 lg:grid-cols-[0.85fr_1.15fr]">
          <div>
            <SectionHeading align="left" eyebrow="Início rápido" title="Guia de instalação" description="A sequência de primeiros passos organiza a implantação inicial e será acompanhada pelos manuais completos." />
            <div className="mt-8 grid gap-4">
              {[
                ["1", "Baixar o servidor e os agentes", "Área autenticada de downloads, com artefatos e verificação de integridade."],
                ["2", "Instalar e configurar o servidor", "Requisitos, serviço, console administrativo e segurança inicial."],
                ["3", "Ativar a licença", "Conta comercial confirmada, MFA, código de ativação e renovação."],
                ["4", "Instalar e aprovar agentes", "Autorregistro, aprovação manual, capacidade e primeiros controles."],
              ].map(([number, title, description]) => (
                <div key={number} className="marketing-step marketing-step-small">
                  <div className="marketing-step-number">{number}</div>
                  <div><h3>{title}</h3><p>{description}</p></div>
                </div>
              ))}
            </div>
          </div>
          <div className="grid content-start gap-5 sm:grid-cols-2">
            <FeatureCard icon="download" title="Instalação" tone="white">Guias de servidor, agentes Windows/Linux, requisitos e validação inicial.</FeatureCard>
            <FeatureCard icon="license" title="Licenciamento" tone="white">Ativação, renovação, capacidade, migração, revogação e tolerância offline.</FeatureCard>
            <FeatureCard icon="devices" title="Administração" tone="white">Aprovação de dispositivos, grupos, inventário, monitoramento e operações remotas.</FeatureCard>
            <FeatureCard icon="shield" title="Segurança operacional" tone="white">Contas, MFA, sessões, backup, restauração, auditoria e boas práticas.</FeatureCard>
            <div className="sm:col-span-2">
              <PlaceholderPanel icon="docs" title="Biblioteca de manuais" description="Índice preparado para manuais completos por perfil: administrador da instalação, operador de suporte e titular da conta comercial." />
            </div>
          </div>
        </div>
      </section>
      <CTABand title="Documentação pensada para acompanhar a operação real." description="Instalação, operação, licenciamento e segurança ficam organizados em uma central única para clientes e administradores." />
    </>
  );
}

function PricingPage() {
  const plans: Array<{ name: string; highlight: string; description: string; features: string[]; featured?: boolean }> = [
    { name: "Free", highlight: "Para avaliação e pequenos ambientes", description: "Franquia inicial por conta comercial.", features: ["Até 5 dispositivos aprovados", "Uma instalação ativa por vez", "Ativação e renovação online", "Portal do cliente"] },
    { name: "Professional", highlight: "Para operação recorrente", description: "Assinaturas e pacotes para operação recorrente.", features: ["Capacidade ampliável", "Gestão comercial pelo portal", "Suporte conforme plano", "Upgrade e downgrade controlados"] },
    { name: "Enterprise", highlight: "Para necessidades específicas", description: "Contratos e operação personalizada para necessidades específicas.", features: ["Condições negociadas", "Acompanhamento comercial", "Requisitos de segurança", "Capacidade sob demanda"], featured: true },
  ];
  return (
    <>
      <PageHero eyebrow="Planos e preços" title="Licenciamento claro, capacidade visível e controle pelo portal." description="Valores, condições e limites definitivos serão publicados quando a disponibilização comercial ampla for aberta. A franquia gratuita já representa o formato de licenciamento do produto." />
      <section className="marketing-section pt-0">
        <div className="marketing-container grid gap-5 lg:grid-cols-3">
          {plans.map((plan) => (
            <article key={plan.name} className={`marketing-plan-card ${plan.featured ? "marketing-plan-card-featured" : ""}`}>
              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2 className="text-2xl font-bold tracking-tight text-slate-950">{plan.name}</h2>
                  <p className="mt-1 text-sm font-medium text-cyan-700">{plan.highlight}</p>
                </div>
                {plan.featured ? <span className="marketing-version-pill">futuro</span> : null}
              </div>
              <div className="mt-7 border-y border-cyan-100 py-6">
                <div className="text-sm uppercase tracking-[0.16em] text-slate-400">Preço</div>
                <div className="mt-2 text-3xl font-bold tracking-tight text-slate-950">Em definição</div>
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
              <a className={`marketing-button mt-8 w-full ${plan.name === "Free" ? "marketing-button-primary" : "marketing-button-secondary"}`} href={plan.name === "Free" ? "#/criar-conta" : "#/suporte"}>
                {plan.name === "Free" ? "Começar gratuitamente" : "Falar com a Anducore"}
              </a>
            </article>
          ))}
        </div>
        <div className="marketing-container mt-10">
          <div className="rounded-2xl border border-cyan-100 bg-white/80 p-5 text-sm leading-7 text-slate-600 shadow-sm">
            A franquia gratuita atual é de cinco dispositivos por conta comercial, atribuída a uma única instalação ativa por vez. As condições comerciais definitivas, impostos, formas de pagamento e política de cancelamento serão publicadas antes da abertura comercial ampla.
          </div>
        </div>
      </section>
    </>
  );
}

export function MarketingPageContent({ page }: { page: "home" | "security" | "changelog" | "support" | "about" | "help" | "pricing" }) {
  const pages: Record<typeof page, () => ReactNode> = {
    home: () => <HomePage />,
    security: () => <SecurityPage />,
    changelog: () => <ChangelogPage />,
    support: () => <SupportPage />,
    about: () => <AboutPage />,
    help: () => <HelpPage />,
    pricing: () => <PricingPage />,
  };
  return <>{pages[page]()}</>;
}
