import { useCallback, useMemo, useState, type ReactNode } from "react";
import { formatBytes, formatOperatingSystem, formatPercent, formatRate, formatTimestamp, formatUptime } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { DeviceDetailResponse, DeviceMetrics } from "../types";
import DashboardCard from "./monitor/DashboardCard";
import DeviceLockSection from "./monitor/sections/DeviceLockSection";
import { Sparkline, UsageBar } from "./monitor/charts";
import { buildDeviceDashboardModel, type DashboardTone } from "./monitor/model";
import HardwareSection from "./monitor/sections/HardwareSection";
import NetworkSection from "./monitor/sections/NetworkSection";
import PerformanceSection from "./monitor/sections/PerformanceSection";
import ServicesSection from "./monitor/sections/ServicesSection";
import SessionsSection from "./monitor/sections/SessionsSection";
import LogsSection from "./monitor/sections/LogsSection";
import StartupProgramsSection from "./monitor/sections/StartupProgramsSection";
import StorageSection from "./monitor/sections/StorageSection";
import SystemSection from "./monitor/sections/SystemSection";

type DashboardSectionId = "performance" | "storage" | "network" | "system" | "hardware" | "sessions" | "services" | "startup" | "logs" | "lock";

function SummaryMetric({ label, value, tone = "neutral" }: { label: string; value: string; tone?: DashboardTone }) {
  const toneClass = {
    success: "text-emerald-300",
    warning: "text-amber-300",
    error: "text-red-300",
    neutral: "text-slate-100",
    info: "text-cyan-300",
  }[tone];
  return (
    <div className="min-w-0 rounded-lg border border-slate-800/80 bg-slate-950/45 px-2.5 py-2">
      <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{label}</div>
      <div className={`mt-1 truncate text-lg font-semibold tabular-nums ${toneClass}`}>{value}</div>
    </div>
  );
}

function EmptySummary({ children }: { children: ReactNode }) {
  return <p className="rounded-lg border border-dashed border-slate-800 px-3 py-3 text-sm text-slate-500">{children}</p>;
}

function severityStatus(tone: DashboardTone, stale: boolean, t: (message: string, replacements?: Record<string, string | number>) => string) {
  if (stale) {
    return t("Dados desatualizados");
  }
  if (tone === "error") {
    return t("Crítico");
  }
  if (tone === "warning") {
    return t("Atenção");
  }
  return undefined;
}

export default function DeviceMonitorPanel({ detail, isAdmin = false }: { detail: DeviceDetailResponse; isAdmin?: boolean }) {
  const { t } = usePreferences();
  const device = detail.device;
  const inventory = detail.inventory ?? null;
  const latestMetrics = detail.latest_metrics ?? null;
  const metrics = detail.metrics ?? [];
  const model = useMemo(() => buildDeviceDashboardModel(detail), [detail]);
  const [expandedSection, setExpandedSection] = useState<DashboardSectionId | null>(null);
  const toggleSection = useCallback((section: DashboardSectionId) => {
    setExpandedSection((current) => current === section ? null : section);
  }, []);

  const cpuSelect = useMemo(() => (metric: DeviceMetrics) => metric.cpuUsagePercent ?? 0, []);
  const memorySelect = useMemo(() => (metric: DeviceMetrics) => metric.memoryUsedPercent ?? 0, []);
  const performanceSeries = useMemo(() => [
    { label: "CPU", color: "var(--color-cyan-400)", selectValue: cpuSelect },
    { label: t("Memória"), color: "var(--color-violet-400)", selectValue: memorySelect },
  ], [cpuSelect, memorySelect, t]);

  const criticalVolume = model.storage.criticalVolume;
  const metricsTime = model.metricsTimestampMs > 0 ? formatTimestamp(model.metricsTimestampMs) : "—";
  const operatingSystem = formatOperatingSystem(device.os_type, device.os_version, device.os_arch ?? inventory?.architecture) || t("Sistema desconhecido");
  const performanceStatus = severityStatus(model.performance.tone, model.metricsStale, t);
  const storageStatus = severityStatus(model.storage.tone, model.metricsStale, t);
  const networkStatus = model.metricsStale ? t("Dados desatualizados") : undefined;
  const hardwareStatus = model.hardware.collectionState === "partial" ? t("Coleta parcial") : undefined;
  const sessionsStatus = model.sessions.collectionState === "partial" ? t("Coleta parcial") : undefined;
  const servicesStatus = model.services.failed > 0 ? t("{count} com falha", { count: model.services.failed }) : undefined;
  const startupItems = inventory?.startupPrograms?.items ?? [];
  const startupEnabledCount = startupItems.filter((item) => item.enabled).length;
  const startupStatus = inventory?.startupPrograms?.collectionState === "partial" ? t("Coleta parcial") : undefined;

  return (
    <div className="space-y-4 p-4 sm:p-5">
      <section className="overflow-hidden rounded-xl border border-slate-800 bg-gradient-to-br from-slate-900 via-slate-900/95 to-cyan-950/20 p-4 shadow-sm sm:p-5">
        <div className="flex flex-col gap-4 xl:flex-row xl:items-center xl:justify-between">
          <div className="min-w-0">
            <p className="text-[11px] font-semibold uppercase tracking-[0.2em] text-cyan-300/90">{t("Visão geral do dispositivo")}</p>
            <h2 className="mt-1.5 truncate text-xl font-semibold tracking-tight text-slate-50">{operatingSystem}</h2>
            <p className="mt-1 truncate text-sm text-slate-400">
              {[device.hostname, inventory?.cpuModel].filter(Boolean).join(" • ") || t("Inventário ainda não reportado")}
            </p>
          </div>
          <dl className="grid grid-cols-2 gap-2 sm:grid-cols-4 xl:min-w-[34rem]">
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-3 py-2">
              <dt className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Tempo ligado")}</dt>
              <dd className="mt-1 text-sm font-semibold text-slate-100">{inventory ? formatUptime(inventory.uptimeSeconds) : "—"}</dd>
            </div>
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-3 py-2">
              <dt className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Agente")}</dt>
              <dd className="mt-1 truncate text-sm font-semibold text-slate-100">{device.agent_version || "—"}</dd>
            </div>
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-3 py-2">
              <dt className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Último contato")}</dt>
              <dd className="mt-1 truncate text-sm font-semibold text-slate-100">{formatTimestamp(device.last_seen_at)}</dd>
            </div>
            <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-3 py-2">
              <dt className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Última métrica")}</dt>
              <dd className={`mt-1 truncate text-sm font-semibold ${model.metricsStale ? "text-amber-300" : "text-slate-100"}`}>{metricsTime}</dd>
            </div>
          </dl>
        </div>
      </section>

      <div className="grid grid-cols-1 items-start gap-4 md:grid-cols-2 xl:grid-cols-4">
        <DashboardCard
          id="device-performance"
          title={t("Desempenho")}
          icon="activity"
          tone={model.performance.tone}
          status={performanceStatus}
          summary={latestMetrics ? (
            <>
              <div className="grid grid-cols-3 gap-2">
                <SummaryMetric label="CPU" value={formatPercent(model.performance.cpuPercent)} tone={model.performance.cpuTone} />
                <SummaryMetric label={t("Memória")} value={formatPercent(model.performance.memoryPercent)} tone={model.performance.memoryTone} />
                <SummaryMetric label="GPU" value={model.performance.gpuAvailable ? formatPercent(model.performance.gpuPercent) : "—"} tone={model.performance.gpuTone} />
              </div>
              <div className="mt-3 rounded-lg border border-slate-800/70 bg-slate-950/35 px-2 py-1">
                <Sparkline metrics={metrics} series={performanceSeries} />
              </div>
            </>
          ) : <EmptySummary>{t("Sem dados de métricas ainda.")}</EmptySummary>}
          expanded={expandedSection === "performance"}
          featured
          onToggle={() => toggleSection("performance")}
        >
          <PerformanceSection metrics={metrics} latestMetrics={latestMetrics} />
        </DashboardCard>

        <DashboardCard
          id="device-storage"
          title={t("Armazenamento")}
          icon="hard-drive"
          tone={model.storage.tone}
          status={storageStatus}
          summary={criticalVolume ? (
            <>
              <div className="flex items-end justify-between gap-3">
                <div className="min-w-0">
                  <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Volume mais crítico")}</div>
                  <div className="mt-1 truncate text-sm font-medium text-slate-200">{criticalVolume.mountPoint ?? criticalVolume.name ?? t("Volume")}</div>
                </div>
                <div className={`text-2xl font-semibold tabular-nums ${model.storage.tone === "error" ? "text-red-300" : model.storage.tone === "warning" ? "text-amber-300" : "text-slate-100"}`}>
                  {formatPercent(criticalVolume.usedPercent)}
                </div>
              </div>
              <UsageBar className="mt-3" value={criticalVolume.usedPercent} tone={model.storage.tone} />
              <p className="mt-2 text-xs text-slate-500">
                {t("{count} volumes", { count: model.storage.volumeCount })} • {formatBytes(model.storage.totalBytes - model.storage.freeBytes)} / {formatBytes(model.storage.totalBytes)}
              </p>
            </>
          ) : <EmptySummary>{t("Nenhum disco foi reportado ainda.")}</EmptySummary>}
          expanded={expandedSection === "storage"}
          onToggle={() => toggleSection("storage")}
        >
          <StorageSection detail={detail} />
        </DashboardCard>

        <DashboardCard
          id="device-network"
          title={t("Rede")}
          icon="network"
          tone={model.network.tone}
          status={networkStatus}
          summary={model.network.hasMetrics ? (
            <>
              <div className="grid grid-cols-2 gap-2">
                <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-2.5 py-2">
                  <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Recepção")}</div>
                  <div className="mt-1 truncate text-lg font-semibold tabular-nums text-cyan-300">{formatRate(model.network.rxBytesPerSec)}</div>
                </div>
                <div className="rounded-lg border border-slate-800/80 bg-slate-950/45 px-2.5 py-2">
                  <div className="text-[10px] font-semibold uppercase tracking-wider text-slate-500">{t("Transmissão")}</div>
                  <div className="mt-1 truncate text-lg font-semibold tabular-nums text-violet-400">{formatRate(model.network.txBytesPerSec)}</div>
                </div>
              </div>
              <p className="mt-2 text-xs text-slate-500">
                {model.network.interfaceCount > 0
                  ? t("{active}/{total} interfaces ativas", { active: model.network.activeInterfaceCount, total: model.network.interfaceCount })
                  : t("Nenhuma interface de rede foi reportada ainda.")}
              </p>
            </>
          ) : <EmptySummary>{t("Sem dados de métricas ainda.")}</EmptySummary>}
          expanded={expandedSection === "network"}
          onToggle={() => toggleSection("network")}
        >
          <NetworkSection detail={detail} isAdmin={isAdmin} />
        </DashboardCard>

        <DashboardCard
          id="device-system"
          title={t("Sistema")}
          icon="server"
          tone={model.system.tone}
          summary={inventory ? (
            <>
              <div className="text-2xl font-semibold tabular-nums text-slate-100">{formatUptime(inventory.uptimeSeconds)}</div>
              <p className="mt-1 truncate text-sm text-slate-300">{operatingSystem}</p>
              <p className="mt-2 text-xs text-slate-500">
                {t("Agente {version}", { version: device.agent_version || "—" })}
                {model.system.bootTimeMs > 0 ? ` • ${t("ligado desde {time}", { time: formatTimestamp(model.system.bootTimeMs) })}` : ""}
              </p>
            </>
          ) : <EmptySummary>{t("O inventário ainda não foi recebido deste agente.")}</EmptySummary>}
          expanded={expandedSection === "system"}
          onToggle={() => toggleSection("system")}
        >
          <SystemSection detail={detail} />
        </DashboardCard>

        <DashboardCard
          id="device-hardware"
          title={t("Hardware e periféricos")}
          icon="devices"
          tone={model.hardware.tone}
          status={hardwareStatus}
          summary={inventory?.hardware ? (
            <>
              <div className="flex items-end gap-2">
                <span className="text-2xl font-semibold tabular-nums text-slate-100">{model.hardware.componentCount}</span>
                <span className="pb-1 text-xs text-slate-500">{t("componentes")}</span>
              </div>
              <p className="mt-2 line-clamp-2 text-xs leading-5 text-slate-500">
                {[inventory.cpuModel, inventory.memoryTotalBytes ? formatBytes(inventory.memoryTotalBytes) : undefined].filter(Boolean).join(" • ") || t("Inventário de hardware disponível")}
              </p>
              {model.hardware.missingSourceCount > 0 ? <p className="mt-1 text-xs text-cyan-300/90">{t("{count} fontes incompletas", { count: model.hardware.missingSourceCount })}</p> : null}
            </>
          ) : <EmptySummary>{t("Nenhum inventário ampliado de hardware foi reportado ainda.")}</EmptySummary>}
          expanded={expandedSection === "hardware"}
          onToggle={() => toggleSection("hardware")}
        >
          <HardwareSection inventory={inventory} />
        </DashboardCard>

        <DashboardCard
          id="device-sessions"
          title={t("Usuários e sessões")}
          icon="user"
          tone={model.sessions.tone}
          status={sessionsStatus}
          summary={detail.user_sessions ? (
            <>
              <div className="flex items-end gap-2">
                <span className="text-2xl font-semibold tabular-nums text-slate-100">{model.sessions.active}</span>
                <span className="pb-1 text-xs text-slate-500">{t("ativas")}</span>
              </div>
              <p className="mt-2 text-xs text-slate-500">{t("{count} desconectada(s)", { count: model.sessions.disconnected })}</p>
              <p className="mt-2 truncate text-xs text-slate-400">{detail.user_sessions.lastLoggedInUser || device.last_logged_in_user || t("Nenhum usuário conhecido")}</p>
            </>
          ) : <EmptySummary>{t("Nenhuma informação de sessão foi reportada ainda.")}</EmptySummary>}
          expanded={expandedSection === "sessions"}
          onToggle={() => toggleSection("sessions")}
        >
          <SessionsSection detail={detail} />
        </DashboardCard>

        <DashboardCard
          id="device-services"
          title={t("Serviços")}
          icon="settings"
          tone={model.services.tone}
          status={servicesStatus}
          summary={model.services.total > 0 ? (
            <>
              <div className="flex items-end gap-2">
                <span className="text-2xl font-semibold tabular-nums text-slate-100">{model.services.running}</span>
                <span className="pb-1 text-xs text-slate-500">{t("de {total} em execução", { total: model.services.total })}</span>
              </div>
              <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-slate-800">
                <div className="h-full rounded-full bg-emerald-400 transition-all duration-500" style={{ width: `${Math.min(100, (model.services.running / Math.max(1, model.services.total)) * 100)}%` }} />
              </div>
              <p className={`mt-2 text-xs ${model.services.failed > 0 ? "text-amber-300" : "text-slate-500"}`}>
                {model.services.failed > 0 ? t("{count} com falha", { count: model.services.failed }) : t("Nenhum serviço com falha reportado")}
              </p>
            </>
          ) : <EmptySummary>{t("Nenhum serviço foi reportado ainda.")}</EmptySummary>}
          expanded={expandedSection === "services"}
          onToggle={() => toggleSection("services")}
        >
          <ServicesSection inventory={inventory} />
        </DashboardCard>

        <DashboardCard
          id="device-startup-programs"
          title={t("Inicialização")}
          icon="command"
          tone={inventory?.startupPrograms?.collectionState === "partial" ? "warning" : "neutral"}
          status={startupStatus}
          summary={inventory?.startupPrograms ? (
            <>
              <div className="flex items-end gap-2">
                <span className="text-2xl font-semibold tabular-nums text-slate-100">{startupEnabledCount}</span>
                <span className="pb-1 text-xs text-slate-500">{t("de {total} habilitados", { total: startupItems.length })}</span>
              </div>
              <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-slate-800">
                <div className="h-full rounded-full bg-cyan-400 transition-all duration-500" style={{ width: `${Math.min(100, (startupEnabledCount / Math.max(1, startupItems.length)) * 100)}%` }} />
              </div>
              <p className="mt-2 text-xs text-slate-500">{t("Alterações reversíveis exigem administrador e agente 0.2.16+")}</p>
            </>
          ) : <EmptySummary>{t("Nenhum inventário de inicialização foi reportado ainda.")}</EmptySummary>}
          expanded={expandedSection === "startup"}
          onToggle={() => toggleSection("startup")}
        >
          <StartupProgramsSection device={device} inventory={inventory} isAdmin={isAdmin} />
        </DashboardCard>

        {isAdmin ? (
          <DashboardCard
            id="device-lock"
            title={t("Bloqueio remoto")}
            icon="lock"
            tone="neutral"
            summary={(
              <>
                <div className="text-2xl font-semibold text-slate-100">{t("Ação controlada")}</div>
                <p className="mt-2 text-xs leading-5 text-slate-500">{t("Solicite bloqueio ou desbloqueio legítimo de sessões gráficas, com confirmação e auditoria. Requer agente 0.2.19+.")}</p>
              </>
            )}
            expanded={expandedSection === "lock"}
            onToggle={() => toggleSection("lock")}
          >
            <DeviceLockSection device={device} />
          </DashboardCard>
        ) : null}

        {isAdmin ? (
          <DashboardCard
            id="device-logs"
            title={t("Logs do sistema")}
            icon="audit"
            tone="neutral"
            summary={(
              <>
                <div className="text-2xl font-semibold text-slate-100">{t("Sob demanda")}</div>
                <p className="mt-2 text-xs leading-5 text-slate-500">{t("Consulte Event Viewer ou journald com filtros, sem persistir o conteúdo no banco. Requer agente 0.2.18+.")}</p>
              </>
            )}
            expanded={expandedSection === "logs"}
            onToggle={() => toggleSection("logs")}
          >
            <LogsSection device={device} />
          </DashboardCard>
        ) : null}
      </div>
    </div>
  );
}
