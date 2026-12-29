import type { FormEvent, ReactNode } from "react";
import { useState } from "react";
import { CTABand, FeatureCard, MarketingIcon, PageHero, ProductVisual, SectionHeading } from "../components/marketing";
import { api, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import { releaseNotes } from "./changelog-data";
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
  const { lang, t } = usePortalLang();
  return (
    <>
      <PageHero eyebrow={t("Evolução do produto")} title={t("Acompanhe o que muda a cada versão.")} description={t("Uma linha do tempo pública para release notes, melhorias, correções e mudanças operacionais relevantes do Anducore DMC.")} />
      <section className="marketing-section pt-0">
        <div className="marketing-container max-w-4xl">
          <div className="marketing-timeline">
            {releaseNotes.map((note, index) => {
              const text = lang === "en" ? note.en : note.pt;
              return (
                <article key={`${note.version}-${index}`} className="marketing-release">
                  <div className="marketing-release-marker">{index === 0 ? <span /> : null}</div>
                  <div className="marketing-release-card">
                    <div className="flex flex-wrap items-center gap-3">
                      <span className="marketing-version-pill">v{note.version}</span>
                      <span className="text-xs font-semibold uppercase tracking-[0.16em] text-slate-400">{t("registro de versão")}</span>
                    </div>
                    <h2 className="mt-3 text-xl font-bold text-slate-950">{text.title}</h2>
                    <p className="mt-2 text-sm leading-7 text-slate-600">{text.description}</p>
                  </div>
                </article>
              );
            })}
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
