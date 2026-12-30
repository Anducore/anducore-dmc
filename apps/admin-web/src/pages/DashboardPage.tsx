import { useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DevicesResponse, EnrollmentCodesResponse, ServerUpdateResponse, ServerUpdateState, User, UserInterfacePreferencesResponse } from "../types";
import { Alert, Button, DialogFrame, EmptyState, PageHeader, Panel, StatCard, StatusBadge } from "../components/ui";
import { Icon, type IconName } from "../components/icons";

const serverChangelogUrl = "https://portal.anducore.com/#/evolucao";

interface DashboardPageProps {
  user: User;
  licensingManaged?: boolean;
}

function ShortcutCard({ href, icon, title, description }: { href: string; icon: IconName; title: string; description: string }) {
  return (
    <a
      href={href}
      className="group flex items-start gap-3 rounded-lg border border-slate-800 bg-slate-900/70 px-4 py-3.5 transition hover:border-slate-600 hover:bg-slate-900"
    >
      <span className="mt-0.5 flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-slate-700 bg-slate-950 text-cyan-300 transition group-hover:border-cyan-500/50">
        <Icon name={icon} size={16} />
      </span>
      <span className="min-w-0">
        <span className="block text-sm font-medium text-slate-100">{title}</span>
        <span className="mt-0.5 block text-xs leading-5 text-slate-500">{description}</span>
      </span>
    </a>
  );
}

interface ShortcutDefinition {
  id: string;
  href: string;
  icon: IconName;
  titleKey: string;
  descriptionKey: string;
  adminOnly: boolean;
}

// Catálogo de atalhos configuráveis do acesso rápido — os identificadores
// precisam corresponder à lista validada pelo servidor nas preferências do
// usuário (validDashboardShortcuts em user_preferences.go).
const shortcutCatalog: ShortcutDefinition[] = [
  { id: "devices", href: "#/dispositivos", icon: "devices", titleKey: "Dispositivos", descriptionKey: "Aprove autorregistros, remova dispositivos e atualize agentes compatíveis.", adminOnly: false },
  { id: "groups", href: "#/grupos", icon: "groups", titleKey: "Grupos", descriptionKey: "Organize dispositivos em grupos para permissões e políticas.", adminOnly: false },
  { id: "codes", href: "#/codigos", icon: "key", titleKey: "Códigos de ativação", descriptionKey: "Crie códigos para enrollment de agentes e gerencie validade e revogação.", adminOnly: true },
  { id: "deploy", href: "#/implantacao", icon: "key", titleKey: "Implantação remota", descriptionKey: "Instale o agente em massa em estações Windows e Linux alcançáveis.", adminOnly: true },
  { id: "audit", href: "#/auditoria", icon: "audit", titleKey: "Auditoria", descriptionKey: "Acompanhe os eventos administrativos registrados pelo servidor.", adminOnly: true },
  { id: "backup", href: "#/avancado", icon: "backup", titleKey: "Backup e restauração", descriptionKey: "Exporte backups criptografados, verifique integridade e restaure o banco do servidor.", adminOnly: true },
  { id: "license", href: "#/licenciamento", icon: "license", titleKey: "Licenciamento", descriptionKey: "Acompanhe a licença da instalação, capacidade e sincronização.", adminOnly: true },
  { id: "file-permissions", href: "#/permissoes-arquivos", icon: "lock", titleKey: "Permissões de acesso", descriptionKey: "Defina políticas de acesso a arquivos por usuário, grupo e dispositivo.", adminOnly: true },
  { id: "local-users", href: "#/usuarios", icon: "user", titleKey: "Usuários locais", descriptionKey: "Crie e administre contas locais, papéis, senhas e MFA.", adminOnly: true },
  { id: "settings", href: "#/configuracoes", icon: "settings", titleKey: "Configurações", descriptionKey: "Preferências, conta local e operação do servidor.", adminOnly: false },
];

// Sem preferência gravada, o painel mostra os quatro atalhos originais.
const defaultShortcutIDs = ["devices", "codes", "audit", "backup"];

export default function DashboardPage({ user, licensingManaged = true }: DashboardPageProps) {
  const { preferences, setPreferences, t } = usePreferences();
  const [shortcutsEditorOpen, setShortcutsEditorOpen] = useState(false);
  const [shortcutSelection, setShortcutSelection] = useState<string[]>([]);
  const [shortcutSaving, setShortcutSaving] = useState(false);
  const [shortcutError, setShortcutError] = useState("");
  const [deviceCount, setDeviceCount] = useState(0);
  const [onlineCount, setOnlineCount] = useState(0);
  const [offlineCount, setOfflineCount] = useState(0);
  const [pendingCount, setPendingCount] = useState(0);
  const [activeCodeCount, setActiveCodeCount] = useState(0);
  const [serverUpdate, setServerUpdate] = useState<ServerUpdateState | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [devicesResponse, codesResponse] = await Promise.all([
        api<DevicesResponse>("/devices"),
        api<EnrollmentCodesResponse>("/enrollment-codes"),
      ]);
      const now = Date.now();
      setDeviceCount(devicesResponse.devices.length);
      setOnlineCount(devicesResponse.devices.filter((device) => device.status === "online").length);
      setOfflineCount(devicesResponse.devices.filter((device) => device.status === "offline").length);
      setPendingCount(devicesResponse.devices.filter((device) => device.status === "pending").length);
      setActiveCodeCount(codesResponse.enrollment_codes.filter((code) => !code.revoked_at && code.expires_at > now && code.use_count < code.max_uses).length);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o painel."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    let cancelled = false;
    async function initialLoad() {
      if (!cancelled) {
        await loadData(true);
      }
    }
    void initialLoad();
    const interval = window.setInterval(() => {
      if (!cancelled) {
        void loadData(false);
      }
    }, 5000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, []);

  useEffect(() => {
    if (user.role !== "admin" && user.role !== "manager") {
      return;
    }
    let cancelled = false;
    async function loadServerUpdate() {
      try {
        const response = await api<ServerUpdateResponse>("/server-update");
        if (!cancelled) {
          setServerUpdate(response.server_update);
        }
      } catch {
        if (!cancelled) {
          setServerUpdate(null);
        }
      }
    }
    void loadServerUpdate();
    const interval = window.setInterval(loadServerUpdate, 30000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [user.role]);

  const managedCount = deviceCount - pendingCount;

  const isAdmin = user.role === "admin";
  const hasFullAccess = isAdmin || user.role === "manager";
  const visibleCatalog = useMemo(
    () => shortcutCatalog.filter((entry) => (!entry.adminOnly || hasFullAccess) && (entry.id !== "local-users" || isAdmin) && (entry.id !== "license" || licensingManaged)),
    [hasFullAccess, isAdmin, licensingManaged],
  );
  const activeShortcutIDs = useMemo(() => {
    const configured = preferences.dashboard_shortcuts;
    const ids = configured ?? defaultShortcutIDs;
    const known = new Set(visibleCatalog.map((entry) => entry.id));
    return ids.filter((id) => known.has(id)).slice(0, 4);
  }, [preferences.dashboard_shortcuts, visibleCatalog]);

  function openShortcutsEditor() {
    setShortcutSelection(activeShortcutIDs);
    setShortcutError("");
    setShortcutsEditorOpen(true);
  }

  function toggleShortcut(id: string) {
    setShortcutSelection((current) => {
      if (current.includes(id)) {
        return current.filter((entry) => entry !== id);
      }
      if (current.length >= 4) {
        return current;
      }
      return [...current, id];
    });
  }

  async function saveShortcuts() {
    if (shortcutSaving) {
      return;
    }
    setShortcutSaving(true);
    setShortcutError("");
    const next = { ...preferences, dashboard_shortcuts: shortcutSelection };
    try {
      const response = await api<UserInterfacePreferencesResponse>("/users/me/preferences", { method: "PUT", body: next });
      setPreferences(response.preferences);
      setShortcutsEditorOpen(false);
    } catch (cause) {
      setShortcutError(cause instanceof Error ? cause.message : t("Não foi possível salvar os atalhos."));
    } finally {
      setShortcutSaving(false);
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Visão geral")}
        description={t("Bem-vindo, {name}. Resumo operacional desta instalação do DMC.", { name: user.display_name })}
        actions={<StatusBadge tone={offlineCount > 0 ? "warning" : "success"}>{onlineCount > 0 ? t("{count} online", { count: onlineCount }) : t("Nenhum agente online")}</StatusBadge>}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando dados do servidor...")}</Alert> : null}

      <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <StatCard label={t("Dispositivos registrados")} value={deviceCount} hint={t("{count} administrado(s)", { count: managedCount })} href="#/dispositivos" />
        <StatCard label={t("Online")} value={onlineCount} tone="success" hint={t("Agentes conectados agora")} href="#/dispositivos?status=online" />
        <StatCard label={t("Aguardando autorização")} value={pendingCount} tone={pendingCount > 0 ? "warning" : undefined} hint={t("Não consomem licença")} href="#/dispositivos?status=pending" />
        <StatCard label={t("Códigos de ativação ativos")} value={activeCodeCount} tone="info" href="#/codigos" />
      </div>

      {serverUpdate?.status === "available" && serverUpdate.update ? (
        <Alert variant="info">
          {t("Uma nova versão do servidor DMC está disponível: {version}.", { version: serverUpdate.update.version })}{" "}
          <span className="inline-flex flex-wrap gap-x-3 gap-y-1">
            <a className="font-semibold underline underline-offset-2 hover:text-cyan-200" href="#/configuracoes">
              {t("Revisar e atualizar em Configurações")}
            </a>
            <a className="font-semibold underline underline-offset-2 hover:text-cyan-200" href={serverChangelogUrl} target="_blank" rel="noreferrer">
              {t("Ver novidades da versão")}
            </a>
          </span>
        </Alert>
      ) : null}
      {serverUpdate?.status === "downloading" || serverUpdate?.status === "installing" ? (
        <Alert variant="info">{t("Uma atualização do servidor está em andamento; a interface pode ficar indisponível por alguns instantes.")}</Alert>
      ) : null}

      {pendingCount > 0 ? (
        <Alert variant="info">
          {t("Há {count} dispositivo(s) aguardando autorização.", { count: pendingCount })}{" "}
          <a className="font-semibold underline underline-offset-2 hover:text-cyan-200" href="#/dispositivos">
            {t("Abrir gerenciamento de dispositivos")}
          </a>
        </Alert>
      ) : null}

      <div className="grid gap-4 xl:grid-cols-2">
        <Panel
          title={t("Acesso rápido")}
          description={t("Até 4 áreas do console escolhidas por você, salvas na sua conta.")}
          flush
          actions={
            <button
              type="button"
              className="inline-flex items-center gap-1 rounded-md border border-slate-700 bg-slate-900 px-2 py-1 text-[11px] font-medium text-slate-300 transition hover:border-slate-500 hover:bg-slate-800"
              onClick={openShortcutsEditor}
              title={t("Escolher atalhos exibidos")}
            >
              <Icon name="settings" size={12} />
              {t("Personalizar")}
            </button>
          }
        >
          {deviceCount === 0 ? (
            <EmptyState
              title={t("Nenhum dispositivo registrado ainda")}
              description={t("Gere um código de ativação e instale o agente no primeiro dispositivo para começar.")}
              action={
                <a href="#/codigos" className="inline-flex items-center gap-1.5 rounded-md bg-cyan-500 px-3 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-cyan-400">
                  <Icon name="key" size={13} />
                  {t("Gerar código de ativação")}
                </a>
              }
            />
          ) : activeShortcutIDs.length === 0 ? (
            <EmptyState
              title={t("Nenhum atalho selecionado")}
              description={t("Use Personalizar para escolher até 4 áreas do console exibidas aqui.")}
            />
          ) : (
            <div className="grid gap-3 p-4 sm:grid-cols-2 sm:p-5">
              {activeShortcutIDs.map((id) => {
                const entry = visibleCatalog.find((candidate) => candidate.id === id);
                if (!entry) {
                  return null;
                }
                return <ShortcutCard key={id} href={entry.href} icon={entry.icon} title={t(entry.titleKey)} description={t(entry.descriptionKey)} />;
              })}
            </div>
          )}
        </Panel>

        <Panel title={t("Estado da frota")} description={t("Distribuição dos dispositivos por situação de conexão.")}>
          <dl className="space-y-3">
            {[
              { label: t("Online"), count: onlineCount, tone: "success" as const },
              { label: t("Offline"), count: offlineCount, tone: "neutral" as const },
              { label: t("Aguardando autorização"), count: pendingCount, tone: "warning" as const },
            ].map((row) => {
              const percent = deviceCount > 0 ? (row.count / deviceCount) * 100 : 0;
              return (
                <div key={row.label}>
                  <div className="flex items-center justify-between gap-3 text-sm">
                    <StatusBadge tone={row.tone}>{row.label}</StatusBadge>
                    <span className="font-medium tabular-nums text-slate-200">{row.count}</span>
                  </div>
                  <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-slate-800">
                    <div
                      className={`h-full rounded-full transition-all ${row.tone === "success" ? "bg-emerald-400" : row.tone === "warning" ? "bg-amber-400" : "bg-slate-500"}`}
                      style={{ width: `${percent}%` }}
                    />
                  </div>
                </div>
              );
            })}
          </dl>
          <p className="mt-4 border-t border-slate-800 pt-3 text-xs text-slate-500">
            {t("Atualizado automaticamente a cada 5 segundos.")}
          </p>
        </Panel>
      </div>
      {shortcutsEditorOpen ? (
        <DialogFrame
          title={t("Personalizar acesso rápido")}
          description={t("Escolha de 0 a 4 áreas exibidas no painel de acesso rápido. A escolha é salva na sua conta de usuário.")}
          onClose={() => setShortcutsEditorOpen(false)}
        >
          <div className="mt-4 max-h-72 space-y-1 overflow-y-auto rounded-md border border-slate-800 bg-slate-950 p-2">
            {visibleCatalog.map((entry) => {
              const checked = shortcutSelection.includes(entry.id);
              const disabled = !checked && shortcutSelection.length >= 4;
              return (
                <label key={entry.id} className={`flex items-center gap-2.5 rounded px-2 py-1.5 text-sm transition ${disabled ? "cursor-not-allowed text-slate-600" : "cursor-pointer text-slate-200 hover:bg-slate-800/60"}`}>
                  <input
                    type="checkbox"
                    className="h-4 w-4 rounded border-slate-600 bg-slate-950 accent-cyan-400"
                    checked={checked}
                    disabled={disabled}
                    onChange={() => toggleShortcut(entry.id)}
                  />
                  <Icon name={entry.icon} size={14} className="shrink-0 text-slate-400" />
                  <span className="min-w-0 flex-1 truncate">{t(entry.titleKey)}</span>
                </label>
              );
            })}
          </div>
          <p className="mt-2 text-xs text-slate-500">{t("{count} de 4 selecionados", { count: shortcutSelection.length })}</p>
          {shortcutError ? <p className="mt-2 text-xs text-red-300">{shortcutError}</p> : null}
          <div className="mt-4 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button type="button" variant="secondary" className="w-full sm:w-auto" onClick={() => setShortcutsEditorOpen(false)}>
              {t("Cancelar")}
            </Button>
            <Button type="button" className="w-full sm:w-auto" loading={shortcutSaving} onClick={() => void saveShortcuts()}>
              {t("Salvar atalhos")}
            </Button>
          </div>
        </DialogFrame>
      ) : null}
    </div>
  );
}
