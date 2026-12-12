import { useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { formatBytes, formatPercent, formatRate, formatTimestamp, formatUptime } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceDetailResponse, DeviceMetrics } from "../types";
import { Alert, Card, StatusBadge } from "../components/ui";
import { RemoteCommandPanel, supportsRemoteOperations } from "../components/RemoteOperations";
import { defaultShellForOS, shellOptionsForOS, supportsRemoteOperationsOS, type ShellName } from "../lib/shells";

function numericValue(value?: number | string) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

function statusLabel(status: Device["status"], t: (message: string) => string) {
  return {
    pending: t("Aguardando autorização"),
    online: t("Online"),
    offline: t("Offline"),
    disabled: t("Desabilitado"),
  }[status];
}

function statusTone(status: Device["status"]) {
  return {
    pending: "warning",
    online: "success",
    offline: "neutral",
    disabled: "error",
  }[status] as "warning" | "success" | "neutral" | "error";
}

function UsageBar({ value }: { value?: number }) {
  const width = Math.max(0, Math.min(100, value ?? 0));
  return (
    <div className="h-2 overflow-hidden rounded-full bg-slate-800">
      <div className="h-full rounded-full bg-cyan-400 transition-all" style={{ width: `${width}%` }} />
    </div>
  );
}

function MetricChart({ label, metrics, selectValue, color }: {
  label: string;
  metrics: DeviceMetrics[];
  selectValue: (metric: DeviceMetrics) => number;
  color: string;
}) {
  const { t } = usePreferences();
  const samples = useMemo(() => [...metrics].reverse().slice(-60), [metrics]);
  const points = useMemo(() => {
    return samples.map((metric, index) => {
      const x = samples.length <= 1 ? 100 : (index / (samples.length - 1)) * 100;
      const value = Math.max(0, Math.min(100, selectValue(metric)));
      const y = 38 - (value / 100) * 34;
      return { x, y, value };
    });
  }, [samples, selectValue]);
  const latest = points.length > 0 ? points[points.length - 1].value : 0;
  const pointList = points.map((point) => `${point.x},${point.y}`).join(" ");
  return (
    <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-4">
      <div className="flex items-center justify-between gap-3">
        <h3 className="text-sm font-medium text-slate-300">{label}</h3>
        <span className="text-sm font-semibold text-slate-100">{formatPercent(latest)}</span>
      </div>
      {points.length === 0 ? (
        <div className="mt-3 flex h-24 items-center justify-center rounded-lg border border-dashed border-slate-800 text-sm text-slate-500">
          {t("Sem amostras de métricas ainda.")}
        </div>
      ) : (
        <svg className="mt-3 h-24 w-full" viewBox="0 0 100 40" preserveAspectRatio="none" style={{ color }} role="img" aria-label={label}>
          <line x1="0" x2="100" y1="38" y2="38" stroke="currentColor" strokeOpacity="0.15" strokeWidth="0.5" />
          {points.length > 1 ? <polyline fill="none" stroke="currentColor" strokeWidth="1.8" points={pointList} vectorEffect="non-scaling-stroke" /> : null}
          {points.map((point, index) => <circle key={index} cx={point.x} cy={point.y} r="1.2" fill="currentColor" vectorEffect="non-scaling-stroke" />)}
        </svg>
      )}
    </div>
  );
}

type DevicePanel = "monitor" | "command";
type ActionIconName = "monitor" | "terminal" | "command";

function ActionIcon({ name }: { name: ActionIconName }) {
  const common = { fill: "none", stroke: "currentColor", strokeLinecap: "round" as const, strokeLinejoin: "round" as const, strokeWidth: 1.8 };
  if (name === "monitor") {
    return (
      <svg className="h-6 w-6" viewBox="0 0 24 24" aria-hidden="true" {...common}>
        <path d="M3 13h3l2-7 4 12 2-5h7" />
      </svg>
    );
  }
  if (name === "terminal") {
    return (
      <svg className="h-6 w-6" viewBox="0 0 24 24" aria-hidden="true" {...common}>
        <rect x="3" y="4" width="18" height="16" rx="2" />
        <path d="m7 9 3 3-3 3" />
        <path d="M12 15h5" />
      </svg>
    );
  }
  return (
    <svg className="h-6 w-6" viewBox="0 0 24 24" aria-hidden="true" {...common}>
      <path d="m8 6-5 6 5 6" />
      <path d="m16 6 5 6-5 6" />
      <path d="m13 4-2 16" />
    </svg>
  );
}

function DeviceActionButton({ icon, title, description, active, disabled, onClick }: {
  icon: ActionIconName;
  title: string;
  description: string;
  active?: boolean;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      className={`rounded-lg border p-4 text-left transition focus:outline-none focus:ring-2 focus:ring-cyan-300 focus:ring-offset-2 focus:ring-offset-slate-950 disabled:cursor-not-allowed disabled:opacity-55 ${
        active
          ? "border-cyan-400/70 bg-cyan-400/10 shadow-lg shadow-cyan-950/20"
          : "border-slate-800 bg-slate-900/80 hover:border-cyan-500/40 hover:bg-slate-900"
      }`}
      type="button"
      onClick={onClick}
      disabled={disabled}
    >
      <div className="flex items-start gap-3">
        <span className={`rounded-md border p-2 ${active ? "border-cyan-400/40 bg-cyan-400/10 text-cyan-200" : "border-slate-700 bg-slate-950 text-cyan-300"}`}>
          <ActionIcon name={icon} />
        </span>
        <span className="min-w-0">
          <span className="block font-semibold text-slate-100">{title}</span>
          <span className="mt-1 block text-sm leading-5 text-slate-400">{description}</span>
        </span>
      </div>
    </button>
  );
}

function Field({ label, value }: { label: string; value?: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs uppercase tracking-wide text-slate-500">{label}</dt>
      <dd className="mt-1 break-words text-sm text-slate-200">{value || "—"}</dd>
    </div>
  );
}

export default function DeviceDetailPage({ deviceId }: { deviceId: string }) {
  const { t } = usePreferences();
  const [detail, setDetail] = useState<DeviceDetailResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [activePanel, setActivePanel] = useState<DevicePanel | null>(null);
  const [terminalShell, setTerminalShell] = useState<ShellName>("powershell");
  const [terminalOpenError, setTerminalOpenError] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const response = await api<DeviceDetailResponse>(`/devices/${encodeURIComponent(deviceId)}`);
      setDetail(response);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o dispositivo."));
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
  }, [deviceId]);

  useEffect(() => {
    setActivePanel(null);
    setTerminalOpenError("");
  }, [deviceId]);

  function openTerminalWindow() {
    if (!device) {
      return;
    }
    setTerminalOpenError("");
    const url = `${window.location.origin}${window.location.pathname}#/terminal/${encodeURIComponent(device.id)}/${terminalShell}`;
    const terminalWindow = window.open(url, "_blank", "popup=yes,width=1280,height=800");
    if (!terminalWindow) {
      setTerminalOpenError(t("O navegador bloqueou a nova janela do terminal. Permita pop-ups para este servidor e tente novamente."));
      return;
    }
    terminalWindow.focus();
  }

  const device = detail?.device;
  const terminalShellOptions = useMemo(() => shellOptionsForOS(device?.os_type), [device?.os_type]);

  useEffect(() => {
    setTerminalShell((current) => terminalShellOptions.some((option) => option.value === current) ? current : defaultShellForOS(device?.os_type));
  }, [device?.os_type, terminalShellOptions]);

  const inventory = detail?.inventory ?? null;
  const latestMetrics = detail?.latest_metrics ?? null;
  const metrics = detail?.metrics ?? [];
  const cpuSelect = useMemo(() => (metric: DeviceMetrics) => metric.cpuUsagePercent ?? 0, []);
  const memorySelect = useMemo(() => (metric: DeviceMetrics) => metric.memoryUsedPercent ?? 0, []);
  const diskUsageByMount = useMemo(() => {
    const values = new Map<string, NonNullable<DeviceMetrics["disks"]>[number]>();
    for (const disk of latestMetrics?.disks ?? []) {
      if (disk.mountPoint) {
        values.set(disk.mountPoint, disk);
      }
    }
    return values;
  }, [latestMetrics]);

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <a className="inline-flex items-center gap-1 text-xs font-medium text-slate-400 transition hover:text-cyan-300" href="#/dispositivos">
          ← {t("Voltar para dispositivos")}
        </a>
        <div className="mt-3 flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div className="min-w-0">
            <h1 className="break-words text-xl font-semibold tracking-tight text-slate-50">{device?.name ?? t("Carregando dispositivo...")}</h1>
            {device?.hostname ? <p className="mt-0.5 font-mono text-xs text-slate-500">{device.hostname}</p> : null}
          </div>
          {device ? <StatusBadge tone={statusTone(device.status)}>{statusLabel(device.status, t)}</StatusBadge> : null}
        </div>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando detalhes do dispositivo...")}</Alert> : null}
      {device?.status === "pending" ? <Alert variant="info">{t("Este dispositivo está aguardando autorização. Inventário e métricas serão coletados somente após a aprovação.")}</Alert> : null}
      {device && device.status !== "pending" && !inventory ? <Alert variant="info">{t("O inventário ainda não foi recebido deste agente. Dispositivos com agentes antigos precisam ser atualizados para enviar estas informações.")}</Alert> : null}

      {device ? (
        <>
          {terminalOpenError ? <Alert variant="error">{terminalOpenError}</Alert> : null}

          <Card className="p-5 sm:p-6">
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Sistema e inventário")}</h2>
            <dl className="mt-5 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
              <Field label={t("Hostname")} value={device.hostname} />
              <Field label={t("Sistema operacional")} value={[device.os_type, device.os_version].filter(Boolean).join(" ")} />
              <Field label={t("Arquitetura")} value={inventory?.architecture} />
              <Field label={t("Versão do agente")} value={device.agent_version} />
              <Field label={t("Processador")} value={inventory?.cpuModel} />
              <Field label={t("Núcleos lógicos")} value={inventory?.cpuLogicalCores ? String(inventory.cpuLogicalCores) : undefined} />
              <Field label={t("Memória total")} value={inventory ? formatBytes(inventory.memoryTotalBytes) : undefined} />
              <Field label={t("Último contato")} value={formatTimestamp(device.last_seen_at)} />
            </dl>
          </Card>

          {device.status !== "pending" ? (
            <div className="grid gap-3 md:grid-cols-3">
              <DeviceActionButton
                icon="monitor"
                title={t("Monitor de recursos")}
                description={t("Exibir CPU, memória, rede, discos e amostras recentes do agente.")}
                active={activePanel === "monitor"}
                onClick={() => setActivePanel(activePanel === "monitor" ? null : "monitor")}
              />
              {supportsRemoteOperationsOS(device.os_type) ? (
                <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-4 transition hover:border-cyan-500/40">
                  <div className="flex items-start gap-3">
                    <span className="rounded-md border border-slate-700 bg-slate-950 p-2 text-cyan-300"><ActionIcon name="terminal" /></span>
                    <div className="min-w-0 flex-1">
                      <div className="font-semibold text-slate-100">{t("Terminal remoto")}</div>
                      <p className="mt-1 text-sm leading-5 text-slate-400">{t("Abrir um shell interativo em uma janela dedicada.")}</p>
                      <div className="mt-3 grid gap-2">
                        <select
                          className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60"
                          value={terminalShell}
                          onChange={(event) => setTerminalShell(event.target.value as ShellName)}
                          disabled={!supportsRemoteOperations(device) || device.status !== "online"}
                          aria-label={t("Shell do terminal remoto")}
                        >
                          {terminalShellOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
                        </select>
                        <button
                          className="rounded-lg bg-cyan-500 px-3 py-2 text-sm font-semibold text-[#020617] transition hover:bg-cyan-400 disabled:cursor-not-allowed disabled:opacity-55"
                          type="button"
                          onClick={openTerminalWindow}
                          disabled={!supportsRemoteOperations(device) || device.status !== "online"}
                        >
                          {t("Abrir em nova janela")}
                        </button>
                      </div>
                      {!supportsRemoteOperations(device) ? <p className="mt-2 text-xs text-amber-200/80">{t("Requer agente Windows ou Linux 0.1.14 ou superior.")}</p> : null}
                    </div>
                  </div>
                </div>
              ) : null}
              {supportsRemoteOperationsOS(device.os_type) ? (
                <DeviceActionButton
                  icon="command"
                  title={t("Comando remoto")}
                  description={t("Executar um comando não interativo e visualizar stdout, stderr e código de saída.")}
                  active={activePanel === "command"}
                  disabled={!supportsRemoteOperations(device)}
                  onClick={() => setActivePanel(activePanel === "command" ? null : "command")}
                />
              ) : null}
            </div>
          ) : null}

          {activePanel === "command" && supportsRemoteOperationsOS(device.os_type) ? (
            <Card className="p-5 sm:p-6">
              <RemoteCommandPanel device={device} supported={supportsRemoteOperations(device)} />
            </Card>
          ) : null}

          {activePanel === "monitor" ? (
            <>
          <div className="grid gap-4 lg:grid-cols-3">
            <Card className="p-5">
              <div className="flex items-center justify-between gap-3">
                <h2 className="font-semibold">{t("CPU")}</h2>
                <span className="text-lg font-semibold">{latestMetrics ? formatPercent(latestMetrics.cpuUsagePercent) : "—"}</span>
              </div>
              <div className="mt-4"><UsageBar value={latestMetrics?.cpuUsagePercent} /></div>
              <p className="mt-3 text-sm text-slate-400">{inventory?.cpuModel ?? t("Processador não informado")}</p>
            </Card>
            <Card className="p-5">
              <div className="flex items-center justify-between gap-3">
                <h2 className="font-semibold">{t("Memória")}</h2>
                <span className="text-lg font-semibold">{latestMetrics ? formatPercent(latestMetrics.memoryUsedPercent) : "—"}</span>
              </div>
              <div className="mt-4"><UsageBar value={latestMetrics?.memoryUsedPercent} /></div>
              <p className="mt-3 text-sm text-slate-400">
                {latestMetrics ? `${formatBytes(latestMetrics.memoryUsedBytes)} / ${formatBytes(latestMetrics.memoryTotalBytes)}` : inventory ? formatBytes(inventory.memoryTotalBytes) : "—"}
              </p>
            </Card>
            <Card className="p-5">
              <h2 className="font-semibold">{t("Rede")}</h2>
              <dl className="mt-4 space-y-3 text-sm">
                <div className="flex justify-between gap-4"><dt className="text-slate-400">{t("Recepção")}</dt><dd>{latestMetrics ? formatRate(latestMetrics.networkRxBytesPerSec) : "—"}</dd></div>
                <div className="flex justify-between gap-4"><dt className="text-slate-400">{t("Transmissão")}</dt><dd>{latestMetrics ? formatRate(latestMetrics.networkTxBytesPerSec) : "—"}</dd></div>
                <div className="flex justify-between gap-4"><dt className="text-slate-400">{t("Tempo de atividade")}</dt><dd>{inventory ? formatUptime(inventory.uptimeSeconds) : "—"}</dd></div>
              </dl>
            </Card>
          </div>

          <div className="grid gap-4 lg:grid-cols-2">
            <MetricChart label={t("Uso de CPU — amostras recentes")} metrics={metrics} selectValue={cpuSelect} color="#22d3ee" />
            <MetricChart label={t("Uso de memória — amostras recentes")} metrics={metrics} selectValue={memorySelect} color="#a78bfa" />
          </div>

          <Card className="p-5 sm:p-6">
            <div className="flex flex-col gap-1 sm:flex-row sm:items-end sm:justify-between">
              <div>
                <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Discos")}</h2>
                <p className="mt-1 text-sm text-slate-400">{t("Capacidade e uso dos volumes fixos reportados pelo agente.")}</p>
              </div>
              {latestMetrics?.timestampMs ? <p className="text-xs text-slate-500">{t("Métricas em {time}", { time: formatTimestamp(numericValue(latestMetrics.timestampMs)) })}</p> : null}
            </div>
            {(inventory?.disks?.length ?? 0) === 0 ? (
              <p className="mt-5 text-sm text-slate-400">{t("Nenhum disco foi reportado ainda.")}</p>
            ) : (
              <div className="mt-5 grid gap-3">
                {inventory?.disks?.map((disk) => {
                  const usage = disk.mountPoint ? diskUsageByMount.get(disk.mountPoint) : undefined;
                  const total = numericValue(usage?.totalBytes ?? disk.totalBytes);
                  const free = numericValue(usage?.freeBytes ?? disk.freeBytes);
                  const usedPercent = usage?.usedPercent ?? (total > 0 ? ((total - free) / total) * 100 : 0);
                  return (
                    <div key={disk.mountPoint ?? disk.name} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                        <div>
                          <h3 className="font-medium text-slate-100">{disk.mountPoint ?? disk.name ?? t("Volume")}</h3>
                          <p className="text-xs text-slate-500">{[disk.name, disk.fileSystem].filter(Boolean).join(" • ") || "—"}</p>
                        </div>
                        <span className="text-sm text-slate-300">{formatBytes(total - free)} / {formatBytes(total)} • {formatPercent(usedPercent)}</span>
                      </div>
                      <div className="mt-3"><UsageBar value={usedPercent} /></div>
                      <p className="mt-2 text-xs text-slate-500">{t("Livre: {size}", { size: formatBytes(free) })}</p>
                    </div>
                  );
                })}
              </div>
            )}
          </Card>

          <Card className="p-5 sm:p-6">
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Interfaces de rede")}</h2>
            {(inventory?.networkInterfaces?.length ?? 0) === 0 ? (
              <p className="mt-5 text-sm text-slate-400">{t("Nenhuma interface de rede foi reportada ainda.")}</p>
            ) : (
              <div className="mt-5 grid gap-3 lg:grid-cols-2">
                {inventory?.networkInterfaces?.map((networkInterface, index) => (
                  <article key={`${networkInterface.name}-${index}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <h3 className="break-words font-medium text-slate-100">{networkInterface.name ?? t("Interface")}</h3>
                        <p className="mt-1 break-all text-xs text-slate-500">{networkInterface.macAddress || "—"}</p>
                      </div>
                      <StatusBadge tone={networkInterface.isUp ? "success" : "neutral"}>{networkInterface.isUp ? t("Ativa") : t("Inativa")}</StatusBadge>
                    </div>
                    <dl className="mt-4 space-y-2 text-sm">
                      <div className="flex justify-between gap-4"><dt className="text-slate-500">MTU</dt><dd>{networkInterface.mtu ?? "—"}</dd></div>
                      <div>
                        <dt className="text-slate-500">{t("Endereços")}</dt>
                        <dd className="mt-1 break-words text-slate-300">{networkInterface.addresses?.length ? networkInterface.addresses.join(", ") : "—"}</dd>
                      </div>
                    </dl>
                  </article>
                ))}
              </div>
            )}
          </Card>
            </>
          ) : null}
        </>
      ) : null}
    </div>
  );
}
