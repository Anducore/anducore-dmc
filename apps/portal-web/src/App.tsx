import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "./lib/api";
import type { PortalSessionResponse } from "./types";
import { Button, Card } from "./components/ui";
import { LoginPage, MFASetupPage, MFAVerifyPage, SignupPage } from "./pages/AuthPages";
import { EmailConfirmationPage, PasswordResetConfirmPage, PasswordResetRequestPage } from "./pages/AccountSecurityPages";
import OverviewPage from "./pages/OverviewPage";
import ActivationCodesPage from "./pages/ActivationCodesPage";
import InstallationsPage from "./pages/InstallationsPage";

type View = "loading" | "login" | "signup" | "forgot-password" | "reset-password" | "confirm-email" | "mfa-setup" | "mfa-verify" | "app";
type Page = "overview" | "codes" | "installations";

const pageTitles: Record<Page, { title: string; subtitle: string }> = {
  overview: { title: "Visão geral", subtitle: "Resumo da conta, licenças e primeiros passos." },
  codes: { title: "Códigos de ativação", subtitle: "Emita e acompanhe códigos usados pelos servidores DMC." },
  installations: { title: "Instalações", subtitle: "Servidores self-hosted vinculados à conta comercial." },
};

function pageFromHash(hash: string): Page {
  if (hash === "#/codigos") {
    return "codes";
  }
  if (hash === "#/instalacoes") {
    return "installations";
  }
  return "overview";
}

function publicRouteFromHash(hash: string): { view: View; token: string } | null {
  const [path, query = ""] = hash.split("?");
  const token = new URLSearchParams(query).get("token") ?? "";
  if (path === "#/solicitar-recuperacao") {
    return { view: "forgot-password", token: "" };
  }
  if (path === "#/recuperar-senha") {
    return { view: "reset-password", token };
  }
  if (path === "#/confirmar-email") {
    return { view: "confirm-email", token };
  }
  return null;
}

function viewForSession(session: PortalSessionResponse): View {
  if (session.mfa_setup_required) {
    return "mfa-setup";
  }
  if (!session.mfa_verified) {
    return "mfa-verify";
  }
  return "app";
}

export default function App() {
  const [view, setView] = useState<View>(() => publicRouteFromHash(window.location.hash)?.view ?? "loading");
  const [session, setSession] = useState<PortalSessionResponse | null>(null);
  const [notice, setNotice] = useState("");
  const [registeredEmail, setRegisteredEmail] = useState("");
  const [startupError, setStartupError] = useState("");
  const [page, setPage] = useState<Page>(() => pageFromHash(window.location.hash));
  const [actionToken, setActionToken] = useState(() => publicRouteFromHash(window.location.hash)?.token ?? "");

  useEffect(() => {
    function handleHashChange() {
      const publicRoute = publicRouteFromHash(window.location.hash);
      if (publicRoute) {
        setActionToken(publicRoute.token);
        setView(publicRoute.view);
        return;
      }
      setPage(pageFromHash(window.location.hash));
    }
    window.addEventListener("hashchange", handleHashChange);
    return () => window.removeEventListener("hashchange", handleHashChange);
  }, []);

  const initialize = useCallback(async () => {
    setStartupError("");
    try {
      const current = await api<PortalSessionResponse>("/auth/session");
      setSession(current);
      setView(viewForSession(current));
    } catch (cause) {
      if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
        setSession(null);
        setView("login");
        return;
      }
      setStartupError(cause instanceof Error ? cause.message : "Não foi possível inicializar o portal.");
      setView("loading");
    }
  }, []);

  useEffect(() => {
    if (publicRouteFromHash(window.location.hash)) {
      return;
    }
    void initialize();
  }, [initialize]);

  function showLogin(message = "") {
    window.location.hash = "#/";
    setRegisteredEmail("");
    setNotice(message);
    setView("login");
  }

  function showForgotPassword() {
    window.location.hash = "#/solicitar-recuperacao";
    setView("forgot-password");
  }

  function handleAuthenticated(current: PortalSessionResponse) {
    window.location.hash = "#/";
    setNotice("");
    setSession(current);
    setView(viewForSession(current));
  }

  function handleRegistered(email: string) {
    setRegisteredEmail(email);
    setNotice("Conta criada. Confirme o e-mail recebido e entre para configurar o MFA obrigatório.");
    setView("login");
  }

  async function handleLogout() {
    await api("/auth/logout", { method: "POST" }).catch(() => undefined);
    setSession(null);
    setRegisteredEmail("");
    setNotice("Sessão encerrada.");
    setView("login");
  }

  function handleMfaComplete() {
    void initialize();
  }

  if (view === "loading") {
    return (
      <main className="flex min-h-screen items-center justify-center px-4">
        <Card className="w-full max-w-md p-8 text-center">
          {startupError ? (
            <>
              <div className="text-lg font-semibold text-red-100">Não foi possível inicializar o portal</div>
              <p className="mt-2 text-sm leading-6 text-slate-400">{startupError}</p>
              <Button className="mt-6" variant="secondary" onClick={() => void initialize()}>Tentar novamente</Button>
            </>
          ) : (
            <>
              <div className="text-lg font-medium text-slate-100">Carregando portal...</div>
              <div className="mt-2 text-sm text-slate-400">Verificando sessão e disponibilidade do serviço.</div>
            </>
          )}
        </Card>
      </main>
    );
  }

  if (view === "forgot-password") {
    return <PasswordResetRequestPage onShowLogin={() => showLogin()} />;
  }
  if (view === "reset-password") {
    return <PasswordResetConfirmPage initialToken={actionToken} onCompleted={() => showLogin("Senha redefinida com sucesso. Entre com a nova senha.")} onShowLogin={() => showLogin()} />;
  }
  if (view === "confirm-email") {
    return <EmailConfirmationPage initialToken={actionToken} onShowLogin={() => showLogin()} />;
  }
  if (view === "signup") {
    return <SignupPage onRegistered={handleRegistered} onShowLogin={() => showLogin()} />;
  }
  if (view === "login") {
    return <LoginPage notice={notice} initialEmail={registeredEmail} onAuthenticated={handleAuthenticated} onShowSignup={() => { setNotice(""); setView("signup"); }} onForgotPassword={showForgotPassword} />;
  }
  if (!session) {
    return null;
  }
  if (view === "mfa-setup") {
    return <MFASetupPage accountEmail={session.account.email} onComplete={handleMfaComplete} onLogout={() => void handleLogout()} />;
  }
  if (view === "mfa-verify") {
    return <MFAVerifyPage onComplete={handleMfaComplete} onLogout={() => void handleLogout()} />;
  }

  const navigation = [
    { id: "overview" as const, label: "Visão geral", href: "#/" },
    { id: "codes" as const, label: "Códigos", href: "#/codigos" },
    { id: "installations" as const, label: "Instalações", href: "#/instalacoes" },
  ];
  const current = pageTitles[page];

  return (
    <div className="min-h-screen lg:flex">
      <aside className="border-b border-slate-800 bg-slate-950/78 backdrop-blur lg:fixed lg:inset-y-0 lg:flex lg:w-72 lg:flex-col lg:border-b-0 lg:border-r">
        <div className="flex h-16 items-center gap-3 border-b border-slate-800 px-5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-cyan-400 text-lg font-black text-slate-950">A</div>
          <div>
            <div className="text-sm font-semibold text-slate-100">Anducore Portal</div>
            <div className="text-xs text-slate-500">conta comercial</div>
          </div>
        </div>
        <nav className="flex gap-1 overflow-x-auto px-3 py-3 lg:flex-1 lg:flex-col lg:overflow-visible">
          {navigation.map((item) => (
            <a
              key={item.id}
              className={`rounded-lg px-3.5 py-2.5 text-sm font-medium transition ${page === item.id ? "bg-cyan-400/12 text-cyan-200 ring-1 ring-inset ring-cyan-400/20" : "text-slate-400 hover:bg-slate-800/70 hover:text-slate-100"}`}
              href={item.href}
            >
              {item.label}
            </a>
          ))}
        </nav>
        <div className="hidden border-t border-slate-800 p-4 lg:block">
          <div className="truncate text-sm font-medium text-slate-200">{session.account.display_name}</div>
          <div className="mt-0.5 truncate text-xs text-slate-500">{session.account.email}</div>
          <Button className="mt-3 w-full" size="sm" variant="secondary" onClick={() => void handleLogout()}>Sair</Button>
        </div>
      </aside>

      <div className="flex-1 lg:pl-72">
        <header className="sticky top-0 z-10 border-b border-slate-800 bg-slate-950/82 backdrop-blur">
          <div className="flex min-h-16 flex-col justify-center gap-2 px-4 py-3 sm:px-6 lg:px-8">
            <div className="flex items-center justify-between gap-4">
              <div>
                <h1 className="text-xl font-semibold tracking-tight text-slate-50">{current.title}</h1>
                <p className="mt-0.5 text-sm text-slate-400">{current.subtitle}</p>
              </div>
              <Button className="lg:hidden" size="sm" variant="secondary" onClick={() => void handleLogout()}>Sair</Button>
            </div>
          </div>
        </header>
        <main className="px-4 py-6 sm:px-6 lg:px-8 lg:py-8">
          {page === "overview" ? <OverviewPage account={session.account} /> : null}
          {page === "codes" ? <ActivationCodesPage /> : null}
          {page === "installations" ? <InstallationsPage /> : null}
        </main>
      </div>
    </div>
  );
}
