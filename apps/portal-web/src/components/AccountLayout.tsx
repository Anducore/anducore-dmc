import type { ReactNode } from "react";
import { api } from "../lib/api";
import { usePortalLang, type PortalLanguage } from "../lib/i18n";
import type { AccountPage } from "../lib/routes";
import { accountPageHash } from "../lib/routes";
import type { ThemePreference } from "../lib/theme";
import { useInterfaceTheme } from "../lib/theme";
import type { PortalSessionResponse } from "../types";
import { BrandLockup } from "./Brand";
import { Button } from "./ui";

const pageTitles: Record<AccountPage, { title: string; subtitle: string }> = {
  overview: { title: "Visão geral", subtitle: "Resumo da conta, licenças e primeiros passos." },
  codes: { title: "Códigos de ativação", subtitle: "Emita e acompanhe códigos usados pelos servidores DMC." },
  installations: { title: "Instalações", subtitle: "Servidores self-hosted vinculados à conta comercial." },
  downloads: { title: "Downloads", subtitle: "Instaladores, agentes, versões e verificação de integridade." },
  billing: { title: "Assinaturas", subtitle: "Capacidade contratada, compras, renovação e cancelamento." },
  support: { title: "Suporte", subtitle: "Chamados de suporte da conta: acompanhe, responda e anexe capturas de tela." },
  account: { title: "Conta", subtitle: "Exportação de dados pessoais e encerramento da conta comercial." },
};

function ThemeSwitcher({ compact = false }: { compact?: boolean }) {
  const { preference, setPreference } = useInterfaceTheme();
  const { t } = usePortalLang();
  const options: Array<{ value: ThemePreference; label: string }> = [
    { value: "light", label: t("Claro") },
    { value: "dark", label: t("Escuro") },
    { value: "system", label: t("Sistema") },
  ];
  return (
    <div className={compact ? "" : "rounded-xl border border-slate-800 bg-slate-950/45 p-2"}>
      {!compact ? <div className="mb-2 px-1 text-[11px] font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Aparência")}</div> : null}
      <div className="flex rounded-lg border border-slate-700 bg-slate-950/70 p-1" role="group" aria-label={t("Aparência da área do cliente")}>
        {options.map((option) => (
          <button
            key={option.value}
            className={`flex-1 rounded-md px-2 py-1.5 text-xs font-semibold transition ${preference === option.value ? "bg-cyan-400 text-slate-950" : "text-slate-400 hover:bg-slate-800 hover:text-slate-100"}`}
            type="button"
            aria-pressed={preference === option.value}
            aria-label={`${t("Tema")} ${option.label.toLowerCase()}`}
            title={`${t("Tema")} ${option.label.toLowerCase()}`}
            onClick={() => setPreference(option.value)}
          >
            {compact ? option.label.slice(0, 3) : option.label}
          </button>
        ))}
      </div>
    </div>
  );
}

// A preferência de idioma persiste na conta comercial — e-mails
// transacionais e futuras sessões seguem a escolha feita aqui.
function LanguageSwitcher({ compact = false }: { compact?: boolean }) {
  const { lang, setLang, t } = usePortalLang();
  const options: Array<{ value: PortalLanguage; label: string }> = [
    { value: "pt-BR", label: "Português" },
    { value: "en", label: "English" },
  ];
  function choose(next: PortalLanguage) {
    if (next === lang) {
      return;
    }
    setLang(next);
    void api("/accounts/me/language", { method: "PUT", body: JSON.stringify({ preferred_language: next }) }).catch(() => undefined);
  }
  return (
    <div className={compact ? "" : "mt-2 rounded-xl border border-slate-800 bg-slate-950/45 p-2"}>
      {!compact ? <div className="mb-2 px-1 text-[11px] font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Idioma")}</div> : null}
      <div className="flex rounded-lg border border-slate-700 bg-slate-950/70 p-1" role="group" aria-label={t("Idioma da área do cliente")}>
        {options.map((option) => (
          <button
            key={option.value}
            className={`flex-1 rounded-md px-2 py-1.5 text-xs font-semibold transition ${lang === option.value ? "bg-cyan-400 text-slate-950" : "text-slate-400 hover:bg-slate-800 hover:text-slate-100"}`}
            type="button"
            aria-pressed={lang === option.value}
            onClick={() => choose(option.value)}
          >
            {compact ? option.label.slice(0, 2).toUpperCase() : option.label}
          </button>
        ))}
      </div>
    </div>
  );
}

export function AccountThemeRoot({ children }: { children: ReactNode }) {
  const { resolvedTheme } = useInterfaceTheme();
  return <div className="account-theme-root" data-theme={resolvedTheme}>{children}</div>;
}

export default function AccountLayout({ session, page, onLogout, children }: { session: PortalSessionResponse; page: AccountPage; onLogout: () => void; children: ReactNode }) {
  const { t } = usePortalLang();
  const navigation = [
    { id: "overview" as const, label: t("Visão geral") },
    { id: "codes" as const, label: t("Códigos") },
    { id: "installations" as const, label: t("Instalações") },
    { id: "downloads" as const, label: t("Downloads") },
    { id: "billing" as const, label: t("Assinaturas") },
    { id: "support" as const, label: t("Suporte") },
    { id: "account" as const, label: t("Conta") },
  ];
  const current = pageTitles[page];

  return (
    <AccountThemeRoot>
      <div className="min-h-screen lg:flex">
        <aside className="border-b border-slate-800 bg-slate-950/78 backdrop-blur lg:fixed lg:inset-y-0 lg:flex lg:w-72 lg:flex-col lg:border-b-0 lg:border-r">
          <div className="flex h-16 items-center justify-between gap-3 border-b border-slate-800 px-5">
            <a href="#/conta" className="text-slate-100 transition hover:opacity-85" aria-label={t("Área do cliente Anducore")}>
              <BrandLockup subtitle={t("área do cliente")} compact />
            </a>
            <a className="text-xs font-medium text-slate-500 transition hover:text-cyan-300" href="#/">site</a>
          </div>
          <nav className="flex gap-1 overflow-x-auto px-3 py-3 lg:flex-1 lg:flex-col lg:overflow-visible">
            {navigation.map((item) => (
              <a
                key={item.id}
                className={`rounded-lg px-3.5 py-2.5 text-sm font-medium transition ${page === item.id ? "bg-cyan-400/12 text-cyan-200 ring-1 ring-inset ring-cyan-400/20" : "text-slate-400 hover:bg-slate-800/70 hover:text-slate-100"}`}
                href={accountPageHash(item.id)}
              >
                {item.label}
              </a>
            ))}
          </nav>
          <div className="hidden border-t border-slate-800 p-4 lg:block">
            <ThemeSwitcher />
            <LanguageSwitcher />
            <div className="mt-4 truncate text-sm font-medium text-slate-200">{session.account.display_name}</div>
            <div className="mt-0.5 truncate text-xs text-slate-500">{session.account.email}</div>
            <div className="mt-3 grid grid-cols-2 gap-2">
              <Button size="sm" variant="secondary" onClick={() => { window.location.hash = "#/"; }}>Site</Button>
              <Button size="sm" variant="secondary" onClick={onLogout}>{t("Sair")}</Button>
            </div>
          </div>
        </aside>

        <div className="flex-1 lg:pl-72">
          <header className="sticky top-0 z-10 border-b border-slate-800 bg-slate-950/82 backdrop-blur">
            <div className="flex min-h-16 flex-col justify-center gap-2 px-4 py-3 sm:px-6 lg:px-8">
              <div className="flex items-center justify-between gap-4">
                <div>
                  <h1 className="text-xl font-semibold tracking-tight text-slate-50">{t(current.title)}</h1>
                  <p className="mt-0.5 text-sm text-slate-400">{t(current.subtitle)}</p>
                </div>
                <div className="flex items-center gap-2 lg:hidden">
                  <ThemeSwitcher compact />
                  <LanguageSwitcher compact />
                  <Button size="sm" variant="secondary" onClick={onLogout}>{t("Sair")}</Button>
                </div>
              </div>
            </div>
          </header>
          <main className="px-4 py-6 sm:px-6 lg:px-8 lg:py-8">{children}</main>
        </div>
      </div>
    </AccountThemeRoot>
  );
}
