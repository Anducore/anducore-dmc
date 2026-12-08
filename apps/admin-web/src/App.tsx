import { useCallback, useEffect, useState } from "react";
import Shell from "./components/Shell";
import { Alert, Card } from "./components/ui";
import { api, ApiError } from "./lib/api";
import BootstrapPage from "./pages/BootstrapPage";
import DashboardPage from "./pages/DashboardPage";
import LoginPage from "./pages/LoginPage";
import MfaPage from "./pages/MfaPage";
import type { BootstrapStatus, HealthResponse, SessionResponse, User } from "./types";

type View = "loading" | "startup-error" | "bootstrap" | "login" | "mfa" | "dashboard";

function messageFrom(cause: unknown, fallback: string) {
  return cause instanceof Error ? cause.message : fallback;
}

export default function App() {
  const [view, setView] = useState<View>("loading");
  const [user, setUser] = useState<User | null>(null);
  const [notice, setNotice] = useState("");
  const [startupError, setStartupError] = useState("");
  const [serverVersion, setServerVersion] = useState("");

  const initialize = useCallback(async () => {
    setView("loading");
    setStartupError("");

    try {
      const [health, bootstrap] = await Promise.all([
        api<HealthResponse>("/health"),
        api<BootstrapStatus>("/bootstrap/status"),
      ]);
      setServerVersion(health.version);
      if (bootstrap.needs_setup) {
        setUser(null);
        setView("bootstrap");
        return;
      }

      try {
        const session = await api<SessionResponse>("/auth/session");
        setUser(session.user);
        setView(session.mfa_verified ? "dashboard" : "mfa");
      } catch (cause) {
        if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
          setUser(null);
          setView("login");
          return;
        }
        throw cause;
      }
    } catch (cause) {
      setStartupError(messageFrom(cause, "Não foi possível inicializar o console."));
      setView("startup-error");
    }
  }, []);

  useEffect(() => {
    void initialize();
  }, [initialize]);

  function handleBootstrapComplete() {
    setNotice("Administrador criado com sucesso. Faça login para continuar.");
    setView("login");
  }

  function handleAuthenticated(session: SessionResponse) {
    setNotice("");
    setUser(session.user);
    setView(session.mfa_verified ? "dashboard" : "mfa");
  }

  function handleMfaComplete(updatedUser: User) {
    setUser(updatedUser);
    setView("dashboard");
  }

  async function handleLogout() {
    await api("/auth/logout", { method: "POST" }).catch(() => undefined);
    setUser(null);
    setNotice("Sessão encerrada.");
    setView("login");
  }

  let content;
  switch (view) {
    case "loading":
      content = (
        <Card className="p-8 text-center">
          <div className="text-lg font-medium">Inicializando console...</div>
          <div className="mt-2 text-sm text-slate-400">Verificando estado da instalação e sessão.</div>
        </Card>
      );
      break;
    case "startup-error":
      content = (
        <Card className="p-8">
          <Alert variant="error">{startupError}</Alert>
          <button
            className="mt-5 w-full rounded-lg border border-slate-700 px-4 py-2.5 font-medium text-slate-100 transition hover:border-slate-500 hover:bg-slate-800"
            type="button"
            onClick={() => void initialize()}
          >
            Tentar novamente
          </button>
        </Card>
      );
      break;
    case "bootstrap":
      content = <BootstrapPage onComplete={handleBootstrapComplete} />;
      break;
    case "login":
      content = <LoginPage notice={notice} onAuthenticated={handleAuthenticated} />;
      break;
    case "mfa":
      content = user ? <MfaPage user={user} onComplete={handleMfaComplete} /> : null;
      break;
    case "dashboard":
      content = user ? <DashboardPage user={user} /> : null;
      break;
  }

  return (
    <Shell user={user} onLogout={user ? handleLogout : undefined} wide={view === "dashboard"} serverVersion={serverVersion}>
      {content}
    </Shell>
  );
}
