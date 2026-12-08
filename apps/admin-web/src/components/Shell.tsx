import type { ReactNode } from "react";
import { usePreferences } from "../lib/preferences";
import type { User } from "../types";

export interface NavigationItem {
  id: string;
  label: string;
  href: string;
  active: boolean;
}

interface ShellProps {
  children: ReactNode;
  user?: User | null;
  onLogout?: () => void;
  serverVersion?: string;
  navigation?: NavigationItem[];
}

export default function Shell({ children, user, onLogout, serverVersion, navigation = [] }: ShellProps) {
  const { t } = usePreferences();
  const hasNavigation = navigation.length > 0;

  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-950/90">
        <div className="mx-auto flex max-w-7xl flex-col gap-4 px-4 py-4 sm:px-6 md:flex-row md:items-center md:justify-between">
          <div>
            <div className="text-lg font-semibold tracking-wide">Anducore DMC</div>
            <div className="mt-1 flex flex-wrap items-center gap-2 text-xs uppercase tracking-[0.25em] text-slate-500">
              <span>Device Management Center</span>
              {serverVersion ? <span className="rounded-full border border-slate-700 px-2 py-0.5 tracking-normal text-slate-400">{t("servidor v{version}", { version: serverVersion })}</span> : null}
            </div>
          </div>
          {user ? (
            <div className="flex items-center justify-between gap-3 border-t border-slate-800 pt-3 sm:justify-end sm:gap-4 md:border-t-0 md:pt-0">
              <div className="min-w-0 text-left sm:text-right">
                <div className="truncate text-sm font-medium">{user.display_name}</div>
                <div className="truncate text-xs text-slate-400">{user.username}</div>
              </div>
              {onLogout ? (
                <button
                  className="shrink-0 rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-200 transition hover:border-slate-500 hover:bg-slate-800"
                  onClick={onLogout}
                  type="button"
                >
                  {t("Sair")}
                </button>
              ) : null}
            </div>
          ) : null}
        </div>
      </header>

      {hasNavigation ? (
        <div className="mx-auto flex w-full max-w-7xl flex-col gap-5 px-4 py-6 sm:px-6 sm:py-8 lg:flex-row lg:gap-8">
          <aside className="lg:w-56 lg:shrink-0">
            <nav
              aria-label={t("Navegação principal")}
              className="-mx-4 flex gap-2 overflow-x-auto px-4 pb-1 sm:mx-0 sm:px-0 lg:flex-col lg:overflow-visible lg:pb-0"
            >
              {navigation.map((item) => (
                <a
                  key={item.id}
                  href={item.href}
                  aria-current={item.active ? "page" : undefined}
                  className={`whitespace-nowrap rounded-xl border px-4 py-3 text-sm font-medium lg:py-2.5 transition focus:outline-none focus:ring-2 focus:ring-cyan-300 focus:ring-offset-2 focus:ring-offset-slate-950 ${
                    item.active
                      ? "border-cyan-400/60 bg-cyan-400/10 text-cyan-100"
                      : "border-transparent text-slate-400 hover:border-slate-700 hover:bg-slate-900 hover:text-slate-100"
                  }`}
                >
                  {item.label}
                </a>
              ))}
            </nav>
          </aside>
          <main className="min-w-0 flex-1">{children}</main>
        </div>
      ) : (
        <main className="mx-auto max-w-xl px-4 py-8 sm:px-6 sm:py-10">{children}</main>
      )}
    </div>
  );
}
