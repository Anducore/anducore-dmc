import { useEffect, useState, type ReactNode } from "react";
import { usePreferences } from "../lib/preferences";
import type { User } from "../types";
import { Icon, type IconName } from "./icons";

export interface NavigationItem {
  id: string;
  label: string;
  href: string;
  active: boolean;
  icon: IconName;
  external?: boolean;
}

export interface NavigationGroup {
  id: string;
  label: string;
  items: NavigationItem[];
}

interface ShellProps {
  children: ReactNode;
  user?: User | null;
  onLogout?: () => void;
  serverVersion?: string;
  navigation?: NavigationGroup[];
}

function BrandMark() {
  return (
    <div className="flex items-center gap-2.5">
      <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-cyan-400/40 bg-cyan-400/10 text-cyan-300">
        <Icon name="server" size={17} />
      </div>
      <div className="min-w-0 leading-tight">
        <div className="truncate text-sm font-semibold tracking-wide text-slate-50">Anducore DMC</div>
        <div className="truncate text-[10px] font-medium uppercase tracking-[0.18em] text-slate-500">Device Management Center</div>
      </div>
    </div>
  );
}

function SidebarContent({ navigation, serverVersion, onNavigate }: {
  navigation: NavigationGroup[];
  serverVersion?: string;
  onNavigate?: () => void;
}) {
  const { t } = usePreferences();
  return (
    <div className="flex h-full flex-col">
      <div className="border-b border-slate-800 px-4 py-4">
        <BrandMark />
      </div>
      <nav aria-label={t("Navegação principal")} className="flex-1 overflow-y-auto px-3 py-4">
        {navigation.map((group) => (
          <div key={group.id} className="mb-5 last:mb-0">
            <div className="px-2 pb-1.5 text-[10px] font-semibold uppercase tracking-[0.16em] text-slate-500">
              {group.label}
            </div>
            <ul className="space-y-0.5">
              {group.items.map((item) => (
                <li key={item.id}>
                  <a
                    href={item.href}
                    aria-current={item.active ? "page" : undefined}
                    target={item.external ? "_blank" : undefined}
                    rel={item.external ? "noopener noreferrer" : undefined}
                    onClick={onNavigate}
                    className={`group relative flex items-center gap-2.5 rounded-md px-2.5 py-2 text-sm transition focus:outline-none focus:ring-2 focus:ring-cyan-300/60 ${
                      item.active
                        ? "bg-cyan-400/10 font-medium text-cyan-100"
                        : "text-slate-400 hover:bg-slate-800/70 hover:text-slate-100"
                    }`}
                  >
                    {item.active ? <span className="absolute inset-y-1.5 left-0 w-0.5 rounded-full bg-cyan-400" /> : null}
                    <Icon name={item.icon} size={16} className={item.active ? "text-cyan-300" : "text-slate-500 group-hover:text-slate-300"} />
                    <span className="truncate">{item.label}</span>
                  </a>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </nav>
      <div className="border-t border-slate-800 px-4 py-3">
        <div className="flex items-center justify-between gap-2 text-xs text-slate-500">
          <span className="flex items-center gap-1.5">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-400" />
            {t("Servidor online")}
          </span>
          {serverVersion ? <span className="font-mono text-[11px] text-slate-500">v{serverVersion}</span> : null}
        </div>
      </div>
    </div>
  );
}

export default function Shell({ children, user, onLogout, serverVersion, navigation = [] }: ShellProps) {
  const { t } = usePreferences();
  const hasNavigation = navigation.length > 0;
  const [drawerOpen, setDrawerOpen] = useState(false);

  useEffect(() => {
    if (!drawerOpen) {
      return;
    }
    const previousOverflow = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    function handleKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setDrawerOpen(false);
      }
    }
    window.addEventListener("keydown", handleKey);
    return () => {
      document.body.style.overflow = previousOverflow;
      window.removeEventListener("keydown", handleKey);
    };
  }, [drawerOpen]);

  if (!hasNavigation) {
    return (
      <div className="flex min-h-dvh flex-col bg-slate-950 text-slate-100">
        <div className="flex flex-1 flex-col items-center justify-center px-4 py-10">
          <div className="mb-6">
            <BrandMark />
          </div>
          <main className="w-full max-w-md">{children}</main>
          {serverVersion ? <div className="mt-6 font-mono text-[11px] text-slate-600">{t("servidor v{version}", { version: serverVersion })}</div> : null}
        </div>
      </div>
    );
  }

  const activeGroup = navigation.find((group) => group.items.some((item) => item.active));
  const activeItem = activeGroup?.items.find((item) => item.active);

  return (
    <div className="min-h-dvh bg-slate-950 text-slate-100">
      {/* Sidebar fixa — desktop */}
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-60 border-r border-slate-800 bg-slate-900/40 lg:block">
        <SidebarContent navigation={navigation} serverVersion={serverVersion} />
      </aside>

      {/* Drawer — mobile */}
      {drawerOpen ? (
        <div className="fixed inset-0 z-50 lg:hidden" role="dialog" aria-modal="true" aria-label={t("Navegação principal")}>
          <div className="absolute inset-0 bg-black/60 backdrop-blur-sm" onClick={() => setDrawerOpen(false)} />
          <aside className="absolute inset-y-0 left-0 w-[min(20rem,88vw)] border-r border-slate-800 bg-slate-950 shadow-2xl">
            <button
              type="button"
              aria-label={t("Fechar menu")}
              className="absolute right-2.5 top-3 flex h-10 w-10 items-center justify-center rounded-md text-slate-400 transition hover:bg-slate-800 hover:text-slate-100"
              onClick={() => setDrawerOpen(false)}
            >
              <Icon name="x" size={16} />
            </button>
            <SidebarContent navigation={navigation} serverVersion={serverVersion} onNavigate={() => setDrawerOpen(false)} />
          </aside>
        </div>
      ) : null}

      <div className="flex min-h-dvh flex-col lg:pl-60">
        {/* Topbar */}
        <header className="sticky top-0 z-20 border-b border-slate-800 bg-slate-950/85 backdrop-blur">
          <div className="flex min-h-13 items-center gap-2.5 px-3 py-1.5 sm:gap-3 sm:px-6 sm:py-2.5">
            {hasNavigation ? (
              <button
                type="button"
                aria-label={t("Abrir menu")}
                className="-ml-1 flex h-10 w-10 items-center justify-center rounded-md text-slate-400 transition hover:bg-slate-800 hover:text-slate-100 lg:hidden"
                onClick={() => setDrawerOpen(true)}
              >
                <Icon name="menu" size={19} />
              </button>
            ) : null}
            <div className="flex min-w-0 flex-1 items-center gap-1.5 text-sm">
              {activeGroup && activeItem ? (
                <>
                  <div className="flex min-w-0 items-center gap-2 lg:hidden">
                    <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-cyan-400/30 bg-cyan-400/10 text-cyan-300">
                      <Icon name={activeItem.icon} size={16} />
                    </span>
                    <div className="min-w-0 leading-tight">
                      <div className="truncate text-[10px] font-medium uppercase tracking-[0.16em] text-slate-500">{activeGroup.label}</div>
                      <div className="truncate text-sm font-semibold text-slate-100">{activeItem.label}</div>
                    </div>
                  </div>
                  <nav aria-label="breadcrumb" className="hidden min-w-0 items-center gap-1.5 lg:flex">
                    <span className="shrink-0 text-slate-500">{activeGroup.label}</span>
                    <Icon name="chevron-right" size={13} className="shrink-0 text-slate-600" />
                    <span className="truncate font-medium text-slate-200">{activeItem.label}</span>
                  </nav>
                </>
              ) : null}
            </div>
            {user ? (
              <div className="flex shrink-0 items-center gap-2.5">
                <div className="hidden items-center gap-2 sm:flex">
                  <span className="flex h-7 w-7 items-center justify-center rounded-full border border-slate-700 bg-slate-900 text-slate-400">
                    <Icon name="user" size={14} />
                  </span>
                  <div className="leading-tight">
                    <div className="max-w-40 truncate text-xs font-medium text-slate-200">{user.display_name}</div>
                    <div className="max-w-40 truncate text-[10px] uppercase tracking-wide text-slate-500">{user.role}</div>
                  </div>
                </div>
                {onLogout ? (
                  <button
                    aria-label={t("Sair")}
                    className="inline-flex min-h-10 items-center gap-1.5 rounded-md border border-slate-700 px-2.5 py-2 text-xs font-medium text-slate-300 transition hover:border-slate-500 hover:bg-slate-800 hover:text-slate-100 sm:min-h-8 sm:py-1.5"
                    onClick={onLogout}
                    type="button"
                  >
                    <Icon name="logout" size={14} />
                    <span className="hidden sm:inline">{t("Sair")}</span>
                  </button>
                ) : null}
              </div>
            ) : null}
          </div>
        </header>

        <main className="mx-auto w-full max-w-7xl flex-1 px-3 py-4 sm:px-6 sm:py-6">{children}</main>
      </div>
    </div>
  );
}
