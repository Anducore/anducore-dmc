import { useCallback, useEffect, useMemo, useState } from "react";
import Shell, { type NavigationGroup } from "./components/Shell";
import ServerUpdateMonitor from "./components/ServerUpdateMonitor";
import { Alert, Card } from "./components/ui";
import { api, ApiError } from "./lib/api";
import { defaultUserInterfacePreferences, translate, translateDocumentLanguage, type UserInterfacePreferences } from "./lib/i18n";
import { PreferencesContext } from "./lib/preferences";
import { isShellName, type ShellName } from "./lib/shells";
import AdvancedPage from "./pages/AdvancedPage";
import AuditPage from "./pages/AuditPage";
import BootstrapPage from "./pages/BootstrapPage";
import CodesPage from "./pages/CodesPage";
import DashboardPage from "./pages/DashboardPage";
import DeviceDetailPage from "./pages/DeviceDetailPage";
import DeployPage from "./pages/DeployPage";
import DevicesPage from "./pages/DevicesPage";
import FilePermissionsPage from "./pages/FilePermissionsPage";
import GroupsPage from "./pages/GroupsPage";
import LicensePage from "./pages/LicensePage";
import LocalUsersPage from "./pages/LocalUsersPage";
import LoginPage from "./pages/LoginPage";
import MfaPage from "./pages/MfaPage";
import RemoteTerminalPage from "./pages/RemoteTerminalPage";
import SettingsPage, { settingsSectionFromPath, type SettingsSection } from "./pages/SettingsPage";
import type { BootstrapStatus, HealthResponse, LicenseStatusResponse, SessionResponse, User, UserInterfacePreferencesResponse } from "./types";

type View = "loading" | "startup-error" | "bootstrap" | "login" | "mfa" | "dashboard";
type AppPage = "overview" | "devices" | "groups" | "file-permissions" | "device-detail" | "remote-terminal" | "codes" | "deploy" | "license" | "advanced" | "audit" | "settings" | "local-users";

interface AppRoute {
  page: AppPage;
  deviceId?: string;
  terminalShell?: ShellName;
  settingsSection?: SettingsSection;
}

const pageHashes: Record<Exclude<AppPage, "device-detail" | "remote-terminal">, string> = {
  overview: "#/",
  devices: "#/dispositivos",
  groups: "#/grupos",
  "file-permissions": "#/permissoes-arquivos",
  codes: "#/codigos",
  deploy: "#/implantacao",
  license: "#/licenciamento",
  advanced: "#/avancado",
  audit: "#/auditoria",
  settings: "#/configuracoes",
  "local-users": "#/usuarios",
};

function decodeHashComponent(value: string) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function routeFromHash(hash: string): AppRoute {
  const pathOnly = hash.split("?", 1)[0];
  const normalizedHash = pathOnly.length > 2 && pathOnly.endsWith("/") ? pathOnly.slice(0, -1) : pathOnly;
  const terminalPrefix = "#/terminal/";
  if (normalizedHash.startsWith(terminalPrefix)) {
    const parts = normalizedHash.slice(terminalPrefix.length).split("/");
    const encodedId = parts[0];
    const encodedShell = parts[1] || "powershell";
    const terminalShell = isShellName(encodedShell) ? encodedShell : "powershell";
    if (encodedId) {
      return { page: "remote-terminal", deviceId: decodeHashComponent(encodedId), terminalShell };
    }
  }
  const settingsPrefix = `${pageHashes.settings}/`;
  if (normalizedHash.startsWith(settingsPrefix)) {
    // Compatibilidade: a administração de usuários locais era uma seção das
    // configurações e virou página própria — o endereço antigo redireciona.
    if (normalizedHash.slice(settingsPrefix.length) === "usuarios") {
      return { page: "local-users" };
    }
    const settingsSection = settingsSectionFromPath(normalizedHash.slice(settingsPrefix.length));
    return { page: "settings", settingsSection };
  }
  const devicePrefix = `${pageHashes.devices}/`;
  if (normalizedHash.startsWith(devicePrefix)) {
    const encodedId = normalizedHash.slice(devicePrefix.length);
    if (encodedId) {
      return { page: "device-detail", deviceId: decodeHashComponent(encodedId) };
    }
  }
  switch (normalizedHash) {
    case pageHashes.devices:
      return { page: "devices" };
    case pageHashes.groups:
      return { page: "groups" };
    case pageHashes["file-permissions"]:
      return { page: "file-permissions" };
    case pageHashes.codes:
      return { page: "codes" };
    case pageHashes.deploy:
      return { page: "deploy" };
    case pageHashes.license:
      return { page: "license" };
    case pageHashes.advanced:
      return { page: "advanced" };
    case pageHashes.audit:
      return { page: "audit" };
    case pageHashes.settings:
      return { page: "settings" };
    case pageHashes["local-users"]:
      return { page: "local-users" };
    default:
      return { page: "overview" };
  }
}

function browserDefaultInterfacePreferences(): UserInterfacePreferences {
  return {
    ...defaultUserInterfacePreferences,
    language: window.navigator.language.toLowerCase().startsWith("en") ? "en" : "pt-BR",
  };
}

function messageFrom(cause: unknown, fallback: string) {
  return cause instanceof Error ? cause.message : fallback;
}

export default function App() {
  const [view, setView] = useState<View>("loading");
  const [user, setUser] = useState<User | null>(null);
  const [preferences, setPreferences] = useState<UserInterfacePreferences>(browserDefaultInterfacePreferences);
  const [notice, setNotice] = useState("");
  const [startupError, setStartupError] = useState("");
  const [serverVersion, setServerVersion] = useState("");
  const [currentRoute, setCurrentRoute] = useState<AppRoute>(() => routeFromHash(window.location.hash));
  const currentPage = currentRoute.page;

  useEffect(() => {
    function handleHashChange() {
      setCurrentRoute(routeFromHash(window.location.hash));
    }

    window.addEventListener("hashchange", handleHashChange);
    return () => window.removeEventListener("hashchange", handleHashChange);
  }, []);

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
      setStartupError(messageFrom(cause, translateDocumentLanguage("Não foi possível inicializar o console.")));
      setView("startup-error");
    }
  }, []);

  useEffect(() => {
    void initialize();
  }, [initialize]);

  useEffect(() => {
    if (!user || view !== "dashboard") {
      setPreferences(browserDefaultInterfacePreferences());
      return;
    }
    let cancelled = false;
    api<UserInterfacePreferencesResponse>("/users/me/preferences")
      .then((response) => {
        if (!cancelled) {
          setPreferences(response.preferences);
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [user, view]);

  useEffect(() => {
    document.documentElement.lang = preferences.language;
    const lightMedia = window.matchMedia("(prefers-color-scheme: light)");
    const applyTheme = () => {
      const resolvedTheme = preferences.theme === "system" ? (lightMedia.matches ? "light" : "dark") : preferences.theme;
      document.documentElement.dataset.theme = resolvedTheme;
      document.documentElement.dataset.themePreference = preferences.theme;
    };
    applyTheme();
    if (preferences.theme !== "system") {
      return;
    }
    lightMedia.addEventListener("change", applyTheme);
    return () => lightMedia.removeEventListener("change", applyTheme);
  }, [preferences]);

  const t = useCallback((message: string, replacements?: Record<string, string | number>) => {
    return translate(preferences.language, message, replacements);
  }, [preferences.language]);

  const preferencesValue = useMemo(() => ({ preferences, setPreferences, t }), [preferences, t]);

  function handleBootstrapComplete() {
    setNotice(translateDocumentLanguage("Administrador criado com sucesso. Faça login para continuar."));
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
    setNotice(translateDocumentLanguage("Sessão encerrada."));
    setView("login");
  }

  const isAdmin = user?.role === "admin";
  const hasFullAccess = isAdmin || user?.role === "manager";

  const [licensingManaged, setLicensingManaged] = useState(false);
  useEffect(() => {
    if (!hasFullAccess || view !== "dashboard") {
      return;
    }
    let cancelled = false;
    api<LicenseStatusResponse>("/license")
      .then((response) => {
        if (!cancelled) {
          setLicensingManaged(response.license_status?.status !== "unmanaged");
        }
      })
      .catch(() => {
        if (!cancelled) {
          setLicensingManaged(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [hasFullAccess, view]);

  const navigationGroups: NavigationGroup[] = view === "dashboard"
    ? [
        {
          id: "operations",
          label: t("Operações"),
          items: [
            { id: "overview", label: t("Visão geral"), href: pageHashes.overview, active: currentPage === "overview", icon: "dashboard" },
            { id: "devices", label: t("Dispositivos"), href: pageHashes.devices, active: currentPage === "devices" || currentPage === "device-detail", icon: "devices" },
            { id: "groups", label: t("Grupos"), href: pageHashes.groups, active: currentPage === "groups", icon: "groups" },
            ...(hasFullAccess ? [{ id: "file-permissions", label: t("Permissões de acesso"), href: pageHashes["file-permissions"], active: currentPage === "file-permissions", icon: "lock" as const }] : []),
          ],
        },
        ...(hasFullAccess ? [{
          id: "deployment",
          label: t("Implantação"),
          items: [
            { id: "deploy", label: t("Implantação remota"), href: pageHashes.deploy, active: currentPage === "deploy", icon: "key" as const },
            { id: "codes", label: t("Códigos de ativação"), href: pageHashes.codes, active: currentPage === "codes", icon: "key" as const },
          ],
        }] : []),
        {
          id: "system",
          label: t("Sistema"),
          items: [
            ...(hasFullAccess && licensingManaged ? [{ id: "license", label: t("Licenciamento"), href: pageHashes.license, active: currentPage === "license", icon: "license" as const }] : []),
            ...(hasFullAccess ? [
              { id: "audit", label: t("Auditoria"), href: pageHashes.audit, active: currentPage === "audit", icon: "audit" as const },
              { id: "advanced", label: t("Backup e restauração"), href: pageHashes.advanced, active: currentPage === "advanced", icon: "backup" as const },
            ] : []),
            ...(isAdmin ? [
              { id: "local-users", label: t("Usuários locais"), href: pageHashes["local-users"], active: currentPage === "local-users", icon: "groups" as const },
            ] : []),
            { id: "settings", label: t("Configurações"), href: pageHashes.settings, active: currentPage === "settings", icon: "settings" },
          ],
        },
        {
          id: "help",
          label: t("Ajuda"),
          items: [
            { id: "support", label: t("Suporte"), href: "https://portal.anducore.com/#/conta/suporte", active: false, icon: "help", external: true },
          ],
        },
      ]
    : [];

  let content;
  switch (view) {
    case "loading":
      content = (
        <Card className="p-8 text-center">
          <div className="text-lg font-medium">{t("Inicializando console...")}</div>
          <div className="mt-2 text-sm text-slate-400">{t("Verificando estado da instalação e sessão.")}</div>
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
            {t("Tentar novamente")}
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
    case "dashboard": {
      const fullAccessPage = currentPage === "codes" || currentPage === "deploy" || currentPage === "license" || currentPage === "advanced" || currentPage === "audit" || currentPage === "file-permissions";
      const blockedPage = (currentPage === "local-users" && !isAdmin) || (fullAccessPage && !hasFullAccess);
      content = user ? (
        blockedPage ? (
          <Alert variant="error">{t("Esta área operacional está disponível somente para administradores.")}</Alert>
        ) : currentPage === "device-detail" && currentRoute.deviceId ? (
          <DeviceDetailPage deviceId={currentRoute.deviceId} isAdmin={hasFullAccess} currentUserId={user.id} currentUserRole={user.role} />
        ) : currentPage === "remote-terminal" && currentRoute.deviceId ? (
          <RemoteTerminalPage deviceId={currentRoute.deviceId} shell={currentRoute.terminalShell ?? "powershell"} />
        ) : currentPage === "devices" ? (
          <DevicesPage isAdmin={hasFullAccess} />
        ) : currentPage === "groups" ? (
          <GroupsPage isAdmin={hasFullAccess} />
        ) : currentPage === "file-permissions" ? (
          <FilePermissionsPage />
        ) : currentPage === "codes" ? (
          <CodesPage />
        ) : currentPage === "deploy" ? (
          <DeployPage />
        ) : currentPage === "license" ? (
          <LicensePage />
        ) : currentPage === "advanced" ? (
          <AdvancedPage />
        ) : currentPage === "audit" ? (
          <AuditPage />
        ) : currentPage === "local-users" ? (
          <LocalUsersPage currentUserId={user.id} />
        ) : currentPage === "settings" ? (
          <SettingsPage isAdmin={hasFullAccess} currentUserId={user.id} section={currentRoute.settingsSection} />
        ) : (
          <DashboardPage user={user} licensingManaged={licensingManaged} />
        )
      ) : null;
      break;
    }
  }

  return (
    <PreferencesContext.Provider value={preferencesValue}>
      {view === "dashboard" && (currentPage === "remote-terminal" || currentPage === "device-detail") ? content : (
        <Shell user={user} onLogout={user ? handleLogout : undefined} serverVersion={serverVersion} navigation={navigationGroups}>
          {content}
        </Shell>
      )}
      {view === "dashboard" && hasFullAccess ? <ServerUpdateMonitor /> : null}
    </PreferencesContext.Provider>
  );
}
