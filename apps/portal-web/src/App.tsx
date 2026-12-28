import { useCallback, useEffect, useState } from "react";
import AccountLayout, { AccountThemeRoot } from "./components/AccountLayout";
import { MarketingLayout } from "./components/marketing";
import { Button, Card } from "./components/ui";
import { api, ApiError } from "./lib/api";
import { PortalLangProvider, usePortalLang } from "./lib/i18n";
import { canonicalHashForRoute, parsePathnameRoute, parsePortalRoute } from "./lib/routes";
import { EmailConfirmationPage, PasswordResetConfirmPage, PasswordResetRequestPage } from "./pages/AccountSecurityPages";
import AccountDataPage from "./pages/AccountDataPage";
import ActivationCodesPage from "./pages/ActivationCodesPage";
import AdminPage from "./pages/AdminPage";
import { LoginPage, MFASetupPage, MFAVerifyPage, SignupPage } from "./pages/AuthPages";
import BillingPage from "./pages/BillingPage";
import CheckoutPage from "./pages/CheckoutPage";
import { ContractPage } from "./pages/ContractPage";
import DownloadsPage from "./pages/DownloadsPage";
import InstallationsPage from "./pages/InstallationsPage";
import OverviewPage from "./pages/OverviewPage";
import SupportTicketsPage from "./pages/SupportTicketsPage";
import { MarketingPageContent } from "./pages/PublicPages";
import type { PortalSessionResponse } from "./types";

type AuthState = "loading" | "anonymous" | "mfa-setup" | "mfa-verify" | "authenticated";

const accountReturnToKey = "anducore.portal.account-return-to";

function authStateForSession(session: PortalSessionResponse): AuthState {
  if (session.mfa_setup_required) {
    return "mfa-setup";
  }
  if (!session.mfa_verified) {
    return "mfa-verify";
  }
  return "authenticated";
}

function LoadingScreen({ startupError, onRetry }: { startupError: string; onRetry: () => void }) {
  const { t } = usePortalLang();
  return (
    <AccountThemeRoot>
      <main className="flex min-h-screen items-center justify-center px-4">
        <Card className="w-full max-w-md p-8 text-center">
          {startupError ? (
            <>
              <div className="text-lg font-semibold text-red-100">{t("Não foi possível inicializar o portal")}</div>
              <p className="mt-2 text-sm leading-6 text-slate-400">{startupError}</p>
              <Button className="mt-6" variant="secondary" onClick={onRetry}>{t("Tentar novamente")}</Button>
            </>
          ) : (
            <>
              <div className="text-lg font-medium text-slate-100">{t("Carregando portal...")}</div>
              <div className="mt-2 text-sm text-slate-400">{t("Verificando sessão e disponibilidade do serviço.")}</div>
            </>
          )}
        </Card>
      </main>
    </AccountThemeRoot>
  );
}

export default function App({ ssrPath, ssrContract }: { ssrPath?: string; ssrContract?: import("./pages/ContractPage").ContractInitialData }) {
  const { setLang, t } = usePortalLang();
  const isServer = typeof window === "undefined";
  const [hash, setHash] = useState(() => (isServer ? "#/" : window.location.hash || "#/"));
  const pathname = ssrPath ?? (isServer ? "/" : window.location.pathname);
  const pathMode = pathname !== "/" && (hash === "#/" || hash === "#" || hash === "");
  const route = pathMode ? parsePathnameRoute(pathname, isServer ? "" : window.location.search) : parsePortalRoute(hash);
  const [session, setSession] = useState<PortalSessionResponse | null>(null);
  const [authState, setAuthState] = useState<AuthState>("loading");
  const [notice, setNotice] = useState("");
  const [registeredEmail, setRegisteredEmail] = useState("");
  const [startupError, setStartupError] = useState("");

  // A preferência persistida da conta comercial é a fonte autoritativa do
  // idioma para usuários autenticados — sessões novas e outros dispositivos
  // herdam a escolha salva no perfil. O efeito só reage a trocas de sessão:
  // uma escolha manual no seletor não é revertida (o PUT atualiza o backend
  // e o próximo carregamento de sessão traz o valor já persistido).
  useEffect(() => {
    const preferred = session?.account.preferred_language;
    if (preferred === "pt-BR" || preferred === "en") {
      setLang(preferred);
    }
  }, [session, setLang]);

  useEffect(() => {
    function handleHashChange() {
      const next = window.location.hash || "#/";
      // Navegação por hash a partir de uma URL de path real (ex.: /planos)
      // normaliza o pathname de volta para "/" mantendo o hash como rota.
      if (window.location.pathname !== "/") {
        window.history.replaceState(null, "", "/" + next);
      }
      setHash(next);
    }
    window.addEventListener("hashchange", handleHashChange);
    return () => window.removeEventListener("hashchange", handleHashChange);
  }, []);

  const checkoutPath = pathname === "/checkout" && (hash === "" || hash === "#" || hash === "#/");

  useEffect(() => {
    if (checkoutPath || pathMode) {
      window.scrollTo({ top: 0, behavior: "instant" });
      return;
    }
    const canonical = canonicalHashForRoute(route);
    if (canonical && canonical !== hash) {
      window.history.replaceState(null, "", canonical);
      setHash(canonical);
      return;
    }
    window.scrollTo({ top: 0, behavior: "instant" });
  }, [hash, checkoutPath, pathMode]);

  const initialize = useCallback(async () => {
    setStartupError("");
    try {
      const current = await api<PortalSessionResponse>("/auth/session");
      setSession(current);
      setAuthState(authStateForSession(current));
    } catch (cause) {
      if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
        setSession(null);
        setAuthState("anonymous");
        return;
      }
      setStartupError(cause instanceof Error ? cause.message : "Não foi possível inicializar o portal.");
      setAuthState("loading");
    }
  }, []);

  useEffect(() => {
    void initialize();
  }, [initialize]);

  useEffect(() => {
    if (route.kind === "account" && authState === "anonymous") {
      window.sessionStorage.setItem(accountReturnToKey, window.location.hash || "#/conta");
      window.location.hash = "#/entrar";
    }
  }, [authState, route.kind]);

  function navigate(nextHash: string) {
    window.location.hash = nextHash;
  }

  function showLogin(message = "") {
    setRegisteredEmail("");
    setNotice(message);
    navigate("#/entrar");
  }

  function handleAuthenticated(current: PortalSessionResponse) {
    setNotice("");
    setSession(current);
    setAuthState(authStateForSession(current));
    const returnTo = window.sessionStorage.getItem(accountReturnToKey);
    if (returnTo?.startsWith("#/conta")) {
      window.sessionStorage.removeItem(accountReturnToKey);
    }
    navigate(returnTo?.startsWith("#/conta") ? returnTo : "#/conta");
  }

  function handleRegistered(email: string) {
    setRegisteredEmail(email);
    setNotice(t("Conta criada. Confirme o e-mail recebido e entre para configurar o MFA obrigatório."));
    navigate("#/entrar");
  }

  async function handleLogout() {
    await api("/auth/logout", { method: "POST" }).catch(() => undefined);
    setSession(null);
    setAuthState("anonymous");
    setRegisteredEmail("");
    setNotice(t("Sessão encerrada."));
    navigate("#/entrar");
  }

  function renderAuthPage() {
    if (route.kind !== "auth") {
      return null;
    }
    if (route.view === "signup") {
      return <SignupPage onRegistered={handleRegistered} onShowLogin={() => showLogin()} />;
    }
    if (route.view === "forgot-password") {
      return <PasswordResetRequestPage onShowLogin={() => showLogin()} />;
    }
    if (route.view === "reset-password") {
      return <PasswordResetConfirmPage initialToken={route.token} onCompleted={() => showLogin(t("Senha redefinida com sucesso. Entre com a nova senha."))} onShowLogin={() => showLogin()} />;
    }
    if (route.view === "confirm-email") {
      return <EmailConfirmationPage initialToken={route.token} onShowLogin={() => showLogin()} />;
    }
    return (
      <LoginPage
        notice={notice}
        initialEmail={registeredEmail}
        onAuthenticated={handleAuthenticated}
        onShowSignup={() => navigate("#/criar-conta")}
        onForgotPassword={() => navigate("#/solicitar-recuperacao")}
      />
    );
  }

  if (route.kind === "admin") {
    return <AdminPage />;
  }

  if (checkoutPath) {
    return (
      <MarketingLayout page="home" authenticated={authState === "authenticated"}>
        <CheckoutPage />
      </MarketingLayout>
    );
  }

  if (route.kind === "marketing") {
    return (
      <MarketingLayout page={route.page} authenticated={authState === "authenticated"}>
        {route.page === "contract" ? <ContractPage version={route.version} langOverride={route.lang} initial={ssrContract} /> : <MarketingPageContent page={route.page} guide={route.guide} />}
      </MarketingLayout>
    );
  }

  if (route.kind === "auth") {
    return <MarketingLayout page="home" authenticated={authState === "authenticated"}>{renderAuthPage()}</MarketingLayout>;
  }

  if (authState === "loading") {
    return <LoadingScreen startupError={startupError} onRetry={() => void initialize()} />;
  }

  if (!session || authState === "anonymous") {
    return <MarketingLayout page="home" authenticated={authState === "authenticated"}><LoginPage notice={notice} initialEmail={registeredEmail} onAuthenticated={handleAuthenticated} onShowSignup={() => navigate("#/criar-conta")} onForgotPassword={() => navigate("#/solicitar-recuperacao")} /></MarketingLayout>;
  }

  if (authState === "mfa-setup") {
    return (
      <MarketingLayout page="home" authenticated={false}>
        <MFASetupPage accountEmail={session.account.email} onComplete={() => void initialize()} onLogout={() => void handleLogout()} />
      </MarketingLayout>
    );
  }

  if (authState === "mfa-verify") {
    return (
      <MarketingLayout page="home" authenticated={false}>
        <MFAVerifyPage onComplete={() => void initialize()} onLogout={() => void handleLogout()} />
      </MarketingLayout>
    );
  }

  return (
    <AccountLayout session={session} page={route.page} onLogout={() => void handleLogout()}>
      {route.page === "overview" ? <OverviewPage account={session.account} /> : null}
      {route.page === "codes" ? <ActivationCodesPage /> : null}
      {route.page === "installations" ? <InstallationsPage /> : null}
      {route.page === "downloads" ? <DownloadsPage /> : null}
      {route.page === "billing" ? <BillingPage /> : null}
      {route.page === "support" ? <SupportTicketsPage ticketID={route.ticketID} /> : null}
      {route.page === "account" ? <AccountDataPage account={session.account} onDeleted={() => { setSession(null); setAuthState("anonymous"); setNotice(t("Conta encerrada. Obrigado por usar o Anducore DMC.")); navigate("#/entrar"); }} /> : null}
    </AccountLayout>
  );
}
