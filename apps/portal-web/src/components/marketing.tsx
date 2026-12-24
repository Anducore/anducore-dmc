import type { ReactNode } from "react";
import { useEffect, useState } from "react";
import { usePortalLang, type PortalLanguage } from "../lib/i18n";
import type { MarketingPageKey } from "../lib/routes";
import { BrandLockup, BrandMark } from "./Brand";

export type MarketingIconName = "shield" | "server" | "terminal" | "devices" | "automation" | "license" | "download" | "support" | "docs" | "users" | "lock" | "check" | "spark" | "monitor";

export function MarketingIcon({ name, className = "h-5 w-5" }: { name: MarketingIconName; className?: string }) {
  const paths: Record<MarketingIconName, ReactNode> = {
    shield: <path d="M12 3 5.2 5.6v5.1c0 4.3 2.8 8.1 6.8 9.3 4-1.2 6.8-5 6.8-9.3V5.6L12 3Zm-2.8 9.2 2 2 4-4" />,
    server: <><rect x="4" y="4" width="16" height="6" rx="1.8" /><rect x="4" y="14" width="16" height="6" rx="1.8" /><path d="M7 7h.01M7 17h.01M11 7h4M11 17h4" /></>,
    terminal: <><rect x="3" y="4" width="18" height="16" rx="2" /><path d="m7 9 3 3-3 3M12 15h5" /></>,
    devices: <><rect x="3" y="5" width="12" height="9" rx="1.6" /><path d="M8 18h6M12 14v4M16 8h4v10h-4M18 15h.01" /></>,
    monitor: <><rect x="3" y="4" width="18" height="12" rx="1.8" /><path d="M9 20h6M12 16v4M8.5 8.5 11 11l-2.5 2.5" /></>,
    automation: <><path d="M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8Z" /><path d="M12 2v3M12 19v3M4.9 4.9 7 7M17 17l2.1 2.1M2 12h3M19 12h3M4.9 19.1 7 17M17 7l2.1-2.1" /></>,
    license: <><path d="M7 3h10a2 2 0 0 1 2 2v16l-3-2-2 2-2-2-2 2-2-2-3 2V5a2 2 0 0 1 2-2Z" /><path d="M9 8h6M9 12h6M9 16h3" /></>,
    download: <path d="M12 3v11m0 0 4-4m-4 4-4-4M4 17v2a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-2" />,
    support: <><path d="M4 13a8 8 0 1 1 16 0" /><path d="M4 13h3v5H5a1 1 0 0 1-1-1v-4Zm16 0h-3v5h2a1 1 0 0 0 1-1v-4ZM9 20h4a2 2 0 0 0 2-2" /></>,
    docs: <><path d="M7 3h7l5 5v13H7V3Z" /><path d="M14 3v5h5M10 13h5M10 17h5" /></>,
    users: <><path d="M16 19v-1a4 4 0 0 0-8 0v1M12 11a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM19 19v-1a3 3 0 0 0-2-2.8M15.5 4.3a3 3 0 0 1 0 5.4M5 19v-1a3 3 0 0 1 2-2.8M8.5 4.3a3 3 0 0 0 0 5.4" /></>,
    lock: <><rect x="5" y="10" width="14" height="10" rx="2" /><path d="M8 10V7a4 4 0 1 1 8 0v3M12 14v2" /></>,
    check: <path d="m4.5 12.5 5 5L19.5 7" />,
    spark: <path d="M12 2 14.2 8.2 20 10l-5.8 1.8L12 18l-2.2-6.2L4 10l5.8-1.8L12 2ZM19 16l.9 2.1L22 19l-2.1.9L19 22l-.9-2.1L16 19l2.1-.9L19 16Z" />,
  };
  return (
    <svg className={className} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {paths[name]}
    </svg>
  );
}

const navigation: Array<{ page: MarketingPageKey; label: string; href: string }> = [
  { page: "security", label: "Segurança", href: "#/seguranca" },
  { page: "pricing", label: "Planos", href: "#/planos" },
  { page: "help", label: "Guias", href: "#/guias" },
  { page: "changelog", label: "Evolução", href: "#/evolucao" },
  { page: "support", label: "Suporte", href: "#/suporte" },
  { page: "contract", label: "Contrato", href: "#/contrato" },
  { page: "about", label: "Sobre", href: "#/sobre" },
];

export function LangToggle({ className = "" }: { className?: string }) {
  const { lang, setLang, t } = usePortalLang();
  const options: Array<{ value: PortalLanguage; label: string }> = [
    { value: "pt-BR", label: "PT" },
    { value: "en", label: "EN" },
  ];
  return (
    <div className={`lang-toggle ${className}`} role="group" aria-label={t("Idioma")}>
      {options.map((option) => (
        <button
          key={option.value}
          type="button"
          className={`lang-toggle-option ${lang === option.value ? "lang-toggle-active" : ""}`}
          aria-pressed={lang === option.value}
          onClick={() => setLang(option.value)}
        >
          {option.label}
        </button>
      ))}
    </div>
  );
}

export function MarketingLayout({ page, authenticated, children }: { page: MarketingPageKey; authenticated: boolean; children: ReactNode }) {
  const { t } = usePortalLang();
  const [menuOpen, setMenuOpen] = useState(false);
  useEffect(() => setMenuOpen(false), [page]);
  return (
    <div className="marketing-shell">
      <div className="marketing-ambient" aria-hidden="true" />
      <header className="marketing-header">
        <div className="marketing-container flex h-18 items-center justify-between gap-4">
          <a href="#/" className="flex items-center gap-2.5 text-slate-950 transition hover:opacity-85" aria-label={t("Anducore DMC — página inicial")}>
            <BrandLockup />
            <span className="marketing-beta-pill">Beta</span>
          </a>
          <nav className="hidden items-center gap-1 lg:flex" aria-label={t("Navegação principal")}>
            {navigation.map((item) => {
              const active = page === item.page || (page === "supportRequest" && item.page === "support");
              return <a key={item.page} className={`marketing-nav-link ${active ? "marketing-nav-link-active" : ""}`} href={item.href}>{t(item.label)}</a>;
            })}
          </nav>
          <div className="hidden items-center gap-3 lg:flex">
            <LangToggle />
            <a className="marketing-login-link" href={authenticated ? "#/conta" : "#/entrar"}>{authenticated ? t("Área do cliente") : t("Entrar")}</a>
            <a className="marketing-button marketing-button-primary marketing-button-small" href={authenticated ? "#/conta/downloads" : "#/criar-conta"}>
              {authenticated ? t("Downloads") : t("Começar")}
            </a>
          </div>
          <button className="marketing-menu-button lg:hidden" type="button" aria-expanded={menuOpen} aria-label={menuOpen ? t("Fechar menu") : t("Abrir menu")} onClick={() => setMenuOpen(!menuOpen)}>
            <span />
            <span />
            <span />
          </button>
        </div>
        {menuOpen ? (
          <div className="border-t border-cyan-100/80 bg-white/95 px-4 py-4 shadow-xl shadow-cyan-950/10 backdrop-blur lg:hidden">
            <nav className="mx-auto grid max-w-7xl gap-1" aria-label={t("Navegação móvel")}>
              {navigation.map((item) => {
                const active = page === item.page || (page === "supportRequest" && item.page === "support");
                return <a key={item.page} className={`marketing-nav-link ${active ? "marketing-nav-link-active" : ""}`} href={item.href} onClick={() => setMenuOpen(false)}>{t(item.label)}</a>;
              })}
              <div className="mt-3 flex items-center gap-3 border-t border-cyan-100 pt-4">
                <a className="marketing-button marketing-button-secondary marketing-button-small" href={authenticated ? "#/conta" : "#/entrar"}>{authenticated ? t("Área do cliente") : t("Entrar")}</a>
                <a className="marketing-button marketing-button-primary marketing-button-small" href={authenticated ? "#/conta/downloads" : "#/criar-conta"}>{authenticated ? t("Downloads") : t("Começar")}</a>
                <LangToggle className="ml-auto" />
              </div>
            </nav>
          </div>
        ) : null}
      </header>

      <main className="relative z-10">{children}</main>

      <footer className="marketing-footer">
        <div className="marketing-container grid gap-10 py-12 lg:grid-cols-[1.4fr_1fr_1fr_1fr]">
          <div>
            <BrandLockup subtitle="Device Management Center" />
            <p className="mt-5 max-w-sm text-sm leading-7 text-slate-600">
              {t("Plataforma self-hosted para administrar dispositivos com controle operacional, segurança e licenciamento transparente.")}
            </p>
            <p className="mt-4 text-sm text-slate-600">
              {t("Contato")}: <a className="text-cyan-700 underline decoration-cyan-300 underline-offset-2 hover:text-cyan-900" href="mailto:support@anducore.com">support@anducore.com</a>
            </p>
            <LangToggle className="mt-5" />
          </div>
          <FooterGroup title={t("Produto")} links={[
            [t("Visão geral"), "#/"],
            [t("Planos"), "#/planos"],
            [t("Evolução"), "#/evolucao"],
            [t("Downloads"), "#/conta/downloads"],
          ]} />
          <FooterGroup title={t("Recursos")} links={[
            [t("Guias"), "#/guias"],
            [t("Suporte"), "#/suporte"],
            [t("Segurança e LGPD"), "#/seguranca"],
          ]} />
          <FooterGroup title={t("Empresa")} links={[
            [t("Sobre nós"), "#/sobre"],
            [t("Contrato (EULA)"), "#/contrato"],
            [t("Área do cliente"), "#/conta"],
            [t("Criar conta"), "#/criar-conta"],
          ]} />
        </div>
        <div className="border-t border-cyan-100/80 py-5">
          <div className="marketing-container flex flex-col gap-2 text-xs text-slate-500 sm:flex-row sm:items-center sm:justify-between">
            <span>{t("© 2026 Anducore. Todos os direitos reservados.")}</span>
            <span>{t("Device Management Center self-hosted para operação segura, transparente e sob seu controle.")}</span>
          </div>
        </div>
      </footer>
    </div>
  );
}

function FooterGroup({ title, links }: { title: string; links: Array<[string, string]> }) {
  return (
    <div>
      <div className="text-xs font-bold uppercase tracking-[0.18em] text-cyan-700">{title}</div>
      <div className="mt-4 grid gap-2.5">
        {links.map(([label, href]) => <a key={href + label} className="text-sm text-slate-600 transition hover:text-cyan-700" href={href}>{label}</a>)}
      </div>
    </div>
  );
}

export function PageHero({ eyebrow, title, description, children }: { eyebrow: string; title: string; description: string; children?: ReactNode }) {
  return (
    <section className="marketing-page-hero">
      <div className="marketing-container">
        <div className="max-w-3xl">
          <div className="marketing-eyebrow">{eyebrow}</div>
          <h1 className="mt-4 text-4xl font-bold tracking-[-0.04em] text-slate-950 sm:text-5xl">{title}</h1>
          <p className="mt-5 text-lg leading-8 text-slate-600">{description}</p>
          {children ? <div className="mt-8">{children}</div> : null}
        </div>
      </div>
    </section>
  );
}

export function FeatureCard({ icon, title, children, tone = "cyan" }: { icon: MarketingIconName; title: string; children: ReactNode; tone?: "cyan" | "white" }) {
  return (
    <article className={`marketing-feature-card ${tone === "white" ? "marketing-feature-card-white" : ""}`}>
      <div className="marketing-feature-icon"><MarketingIcon name={icon} /></div>
      <h3 className="mt-5 text-lg font-bold tracking-tight text-slate-950">{title}</h3>
      <div className="mt-2.5 text-sm leading-7 text-slate-600">{children}</div>
    </article>
  );
}

export function SectionHeading({ eyebrow, title, description, align = "center" }: { eyebrow: string; title: string; description?: string; align?: "center" | "left" }) {
  return (
    <div className={align === "center" ? "mx-auto max-w-3xl text-center" : "max-w-3xl"}>
      <div className="marketing-eyebrow">{eyebrow}</div>
      <h2 className="mt-3 text-3xl font-bold tracking-[-0.035em] text-slate-950 sm:text-4xl">{title}</h2>
      {description ? <p className="mt-4 text-base leading-8 text-slate-600">{description}</p> : null}
    </div>
  );
}

export function PlaceholderPanel({ title, description, icon }: { title: string; description: string; icon: MarketingIconName }) {
  return (
    <div className="marketing-placeholder-panel">
      <div className="marketing-feature-icon"><MarketingIcon name={icon} /></div>
      <div>
        <h3 className="font-bold text-slate-950">{title}</h3>
        <p className="mt-1.5 text-sm leading-6 text-slate-600">{description}</p>
      </div>
    </div>
  );
}

export function CTABand({ title, description }: { title?: string; description?: string }) {
  const { t } = usePortalLang();
  const resolvedTitle = title ?? t("Comece com controle desde a primeira instalação.");
  const resolvedDescription = description ?? t("Crie sua conta comercial, ative a franquia inicial e mantenha a infraestrutura sob sua administração.");
  return (
    <section className="marketing-container pb-20">
      <div className="marketing-cta-band">
        <div className="relative z-10 max-w-2xl">
          <div className="text-xs font-bold uppercase tracking-[0.22em] text-cyan-200">Anducore DMC</div>
          <h2 className="mt-3 text-3xl font-bold tracking-[-0.03em] text-white sm:text-4xl">{resolvedTitle}</h2>
          <p className="mt-4 text-base leading-7 text-cyan-50/85">{resolvedDescription}</p>
        </div>
        <div className="relative z-10 flex flex-wrap gap-3">
          <a className="marketing-button marketing-button-light" href="#/criar-conta">{t("Criar conta gratuita")}</a>
          <a className="marketing-button marketing-button-outline-light" href="#/guias">{t("Ver primeiros passos")}</a>
        </div>
      </div>
    </section>
  );
}

export function ProductVisual() {
  const { t } = usePortalLang();
  return (
    <div className="product-visual" aria-hidden="true">
      <div className="product-visual-glow" />
      <div className="product-window">
        <div className="product-window-bar">
          <span />
          <span />
          <span />
          <div className="ml-auto rounded-full bg-cyan-50 px-3 py-1 text-[10px] font-bold text-cyan-700">CONSOLE DMC</div>
        </div>
        <div className="grid grid-cols-[86px_1fr] gap-0">
          <div className="space-y-2 border-r border-cyan-100 bg-cyan-50/60 p-3">
            {[0, 1, 2, 3, 4].map((item) => <div key={item} className={`h-7 rounded-lg ${item === 0 ? "bg-cyan-500/90" : "bg-white/80"}`} />)}
          </div>
          <div className="p-4">
            <div className="grid grid-cols-3 gap-3">
              <div className="product-kpi"><span>Online</span><strong>128</strong></div>
              <div className="product-kpi"><span>{t("Licença")}</span><strong>5/5</strong></div>
              <div className="product-kpi"><span>{t("Alertas")}</span><strong>3</strong></div>
            </div>
            <div className="mt-4 rounded-2xl border border-cyan-100 bg-white p-4 shadow-sm">
              <div className="mb-3 flex items-center justify-between">
                <div className="h-2.5 w-28 rounded-full bg-slate-200" />
                <div className="rounded-full bg-emerald-50 px-2.5 py-1 text-[10px] font-bold text-emerald-700">{t("SAUDÁVEL")}</div>
              </div>
              <div className="product-chart">
                {[42, 58, 48, 72, 66, 84, 74, 92, 80, 96].map((height, index) => <span key={index} style={{ height: `${height}%` }} />)}
              </div>
            </div>
            <div className="mt-4 grid gap-2">
              {[t("Servidor financeiro"), t("Estação suporte-07"), t("Notebook diretoria")].map((name, index) => (
                <div key={name} className="flex items-center gap-3 rounded-xl border border-slate-100 bg-white px-3 py-2.5 shadow-sm">
                  <span className={`h-2 w-2 rounded-full ${index === 2 ? "bg-amber-400" : "bg-emerald-400"}`} />
                  <span className="text-xs font-semibold text-slate-700">{name}</span>
                  <span className="ml-auto text-[10px] uppercase tracking-wide text-slate-400">Windows</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
      <div className="product-floating-card product-floating-card-one">
        <MarketingIcon name="shield" className="h-5 w-5" />
        <div><strong>{t("Identidade verificada")}</strong><span>{t("MFA + sessões protegidas")}</span></div>
      </div>
      <div className="product-floating-card product-floating-card-two">
        <MarketingIcon name="server" className="h-5 w-5" />
        <div><strong>Self-hosted</strong><span>{t("dados sob seu controle")}</span></div>
      </div>
    </div>
  );
}

export function MiniBrandMark() {
  return <BrandMark size="sm" />;
}
