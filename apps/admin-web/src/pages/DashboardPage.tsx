import { useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DevicesResponse, EnrollmentCodesResponse, ServerUpdateResponse, ServerUpdateState, User } from "../types";
import { Alert, EmptyState, PageHeader, Panel, StatCard, StatusBadge } from "../components/ui";
import { Icon, type IconName } from "../components/icons";

const serverChangelogUrl = "https://portal.anducore.com/#/evolucao";

interface DashboardPageProps {
  user: User;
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

export default function DashboardPage({ user }: DashboardPageProps) {
  const { t } = usePreferences();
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
    if (user.role !== "admin") {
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
        <Panel title={t("Acesso rápido")} description={t("Principais áreas operacionais do console.")} flush>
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
          ) : (
            <div className="grid gap-3 p-4 sm:grid-cols-2 sm:p-5">
              <ShortcutCard href="#/dispositivos" icon="devices" title={t("Dispositivos")} description={t("Aprove autorregistros, remova dispositivos e atualize agentes compatíveis.")} />
              <ShortcutCard href="#/codigos" icon="key" title={t("Códigos de ativação")} description={t("Crie códigos para enrollment de agentes e gerencie validade e revogação.")} />
              <ShortcutCard href="#/auditoria" icon="audit" title={t("Auditoria")} description={t("Acompanhe os eventos administrativos registrados pelo servidor.")} />
              <ShortcutCard href="#/avancado" icon="backup" title={t("Backup e restauração")} description={t("Exporte backups criptografados, verifique integridade e restaure o banco do servidor.")} />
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
    </div>
  );
}
