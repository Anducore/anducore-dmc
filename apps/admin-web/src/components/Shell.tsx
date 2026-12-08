import type { ReactNode } from "react";
import type { User } from "../types";

interface ShellProps {
  children: ReactNode;
  user?: User | null;
  onLogout?: () => void;
  wide?: boolean;
  serverVersion?: string;
}

export default function Shell({ children, user, onLogout, wide = false, serverVersion }: ShellProps) {
  return (
    <div className="min-h-screen bg-slate-950 text-slate-100">
      <header className="border-b border-slate-800 bg-slate-950/90">
        <div className="mx-auto flex max-w-7xl items-center justify-between px-6 py-4">
          <div>
            <div className="text-lg font-semibold tracking-wide">Anducore DMC</div>
            <div className="flex flex-wrap items-center gap-2 text-xs uppercase tracking-[0.25em] text-slate-500">
              <span>Device Management Center</span>
              {serverVersion ? <span className="rounded-full border border-slate-700 px-2 py-0.5 tracking-normal text-slate-400">servidor v{serverVersion}</span> : null}
            </div>
          </div>
          {user ? (
            <div className="flex items-center gap-4">
              <div className="text-right">
                <div className="text-sm font-medium">{user.display_name}</div>
                <div className="text-xs text-slate-400">{user.username}</div>
              </div>
              {onLogout ? (
                <button
                  className="rounded-lg border border-slate-700 px-3 py-2 text-sm text-slate-200 transition hover:border-slate-500 hover:bg-slate-800"
                  onClick={onLogout}
                  type="button"
                >
                  Sair
                </button>
              ) : null}
            </div>
          ) : null}
        </div>
      </header>
      <main className={`mx-auto px-6 py-10 ${wide ? "max-w-7xl" : "max-w-xl"}`}>{children}</main>
    </div>
  );
}
