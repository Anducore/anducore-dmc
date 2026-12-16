import { useMemo, useState } from "react";
import { formatBytes, formatOperatingSystem, formatPercent, formatRate, formatTimestamp, formatUptime } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import { userSessionCollectionStateLabelKey, userSessionDisplayName, userSessionStateLabelKey, userSessionTypeLabel } from "../lib/user-sessions";
import { storageMediaTypeLabelKey } from "../lib/storage-media";
import type { DeviceDetailResponse, DeviceMetrics, DeviceNetworkInterface, DeviceUserSession } from "../types";
import HardwareInventoryPanel from "./HardwareInventoryPanel";
import SpeedTestPanel from "./SpeedTestPanel";
import { Card, DataTable, StatusBadge, TableHead, TableRow, Td, Th } from "./ui";

function numericValue(value?: number | string) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

function inferAddressFamily(address: string): "ipv4" | "ipv6" | "other" {
  const ip = address.split("/")[0].split("%")[0].trim();
  if (/^(\d{1,3}\.){3}\d{1,3}$/.test(ip)) {
    return "ipv4";
  }
  if (ip.includes(":")) {
    return "ipv6";
  }
  return "other";
}

function networkAddressesByFamily(networkInterface: DeviceNetworkInterface) {
  const ipv4 = new Set(networkInterface.ipv4Addresses ?? []);
  const ipv6 = new Set(networkInterface.ipv6Addresses ?? []);
  for (const address of networkInterface.addresses ?? []) {
    const family = inferAddressFamily(address);
    if (family === "ipv4") {
      ipv4.add(address);
    } else if (family === "ipv6") {
      ipv6.add(address);
    }
  }
  return { ipv4: [...ipv4], ipv6: [...ipv6] };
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

function Field({ label, value }: { label: string; value?: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs uppercase tracking-wide text-slate-500">{label}</dt>
      <dd className="mt-1 break-words text-sm text-slate-200">{value || "—"}</dd>
    </div>
  );
}

function sessionStateTone(state: DeviceUserSession["state"]) {
  return {
    active: "success",
    disconnected: "warning",
    other: "neutral",
    unknown: "neutral",
  }[state ?? "unknown"] as "success" | "warning" | "neutral";
}

export default function DeviceMonitorPanel({ detail, isAdmin = false }: { detail: DeviceDetailResponse; isAdmin?: boolean }) {
  const { t } = usePreferences();
  const device = detail.device;
  const inventory = detail.inventory ?? null;
  const latestMetrics = detail.latest_metrics ?? null;
  const metrics = detail.metrics ?? [];
  const userSessions = detail.user_sessions ?? null;
  const sessions = userSessions?.sessions ?? [];
  const activeSessionCount = sessions.filter((session) => session.state === "active").length;
  const disconnectedSessionCount = sessions.filter((session) => session.state === "disconnected").length;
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
  const storageTypeByMount = useMemo(() => {
    const values = new Map<string, string>();
    for (const device of inventory?.storageDevices ?? []) {
      for (const mountPoint of device.mountPoints ?? []) {
        if (mountPoint && !values.has(mountPoint)) {
          values.set(mountPoint, device.mediaType ?? "unknown");
        }
      }
    }
    return values;
  }, [inventory]);
  const bootTimeMs = useMemo(() => {
    if (!inventory) {
      return 0;
    }
    const timestamp = numericValue(inventory.timestampMs);
    const uptime = numericValue(inventory.uptimeSeconds);
    if (timestamp <= 0 || uptime <= 0) {
      return 0;
    }
    return timestamp - uptime * 1000;
  }, [inventory]);
  const gpus = useMemo(() => latestMetrics?.gpus ?? [], [latestMetrics]);
  const gpuUtilizationSelect = useMemo(() => {
    return (metric: DeviceMetrics) => {
      const supported = (metric.gpus ?? []).filter((gpu) => gpu.deviceType !== "npu" && gpu.utilizationSupported);
      if (supported.length === 0) {
        return 0;
      }
      return Math.max(...supported.map((gpu) => gpu.utilizationPercent ?? 0));
    };
  }, []);
  const topProcesses = useMemo(() => latestMetrics?.topProcesses ?? [], [latestMetrics]);
  const thermalZones = useMemo(() => latestMetrics?.thermalZones ?? [], [latestMetrics]);
  const displays = useMemo(() => inventory?.displays ?? [], [inventory]);
  const allServices = useMemo(() => inventory?.services ?? [], [inventory]);
  const [serviceFilter, setServiceFilter] = useState("");
  const filteredServices = useMemo(() => {
    const query = serviceFilter.trim().toLowerCase();
    if (!query) {
      return allServices;
    }
    return allServices.filter((service) =>
      (service.name ?? "").toLowerCase().includes(query) || (service.displayName ?? "").toLowerCase().includes(query)
    );
  }, [allServices, serviceFilter]);
  const runningServiceCount = useMemo(() => allServices.filter((service) => service.state === "running").length, [allServices]);

  return (
    <div className="space-y-4 p-4 sm:p-5">
      <Card className="p-5">
        <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Sistema e inventário")}</h2>
        <dl className="mt-5 grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <Field label={t("Hostname")} value={device.hostname} />
          <Field label={t("Sistema operacional")} value={formatOperatingSystem(device.os_type, device.os_version)} />
          <Field label={t("Arquitetura")} value={device.os_arch ?? inventory?.architecture} />
          <Field label={t("Versão do agente")} value={device.agent_version} />
          <Field label={t("Processador")} value={inventory?.cpuModel} />
          <Field label={t("Núcleos lógicos")} value={inventory?.cpuLogicalCores ? String(inventory.cpuLogicalCores) : undefined} />
          <Field label={t("Memória total")} value={inventory ? formatBytes(inventory.memoryTotalBytes) : undefined} />
          <Field label={t("Tempo ligado")} value={inventory ? formatUptime(inventory.uptimeSeconds) : undefined} />
          <Field label={t("Ligado desde")} value={bootTimeMs > 0 ? formatTimestamp(bootTimeMs) : undefined} />
          <Field label={t("Último contato")} value={formatTimestamp(device.last_seen_at)} />
        </dl>
      </Card>

      <HardwareInventoryPanel hardware={inventory?.hardware ?? null} />

      <div className="grid gap-4 xl:grid-cols-3">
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

      <SpeedTestPanel device={device} isAdmin={isAdmin} />

      <div className="grid gap-4 xl:grid-cols-2">
        <MetricChart label={t("Uso de CPU — amostras recentes")} metrics={metrics} selectValue={cpuSelect} color="#22d3ee" />
        <MetricChart label={t("Uso de memória — amostras recentes")} metrics={metrics} selectValue={memorySelect} color="#a78bfa" />
      </div>

      <Card className="p-5">
        <div className="flex flex-col gap-1 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("GPUs e aceleradores")}</h2>
            <p className="mt-1 text-sm text-slate-400">{t("Utilização e memória de vídeo reportadas pelo agente, quando a plataforma as expõe.")}</p>
          </div>
          {latestMetrics?.timestampMs ? <p className="text-xs text-slate-500">{t("Métricas em {time}", { time: formatTimestamp(numericValue(latestMetrics.timestampMs)) })}</p> : null}
        </div>
        {gpus.length === 0 ? (
          <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhuma GPU ou acelerador foi reportado ainda. Agentes mais antigos não coletam essas informações.")}</p>
        ) : (
          <div className="mt-5 grid gap-3 xl:grid-cols-2">
            {gpus.map((gpu, index) => {
              const memoryTotal = numericValue(gpu.memoryTotalBytes);
              const memoryUsed = numericValue(gpu.memoryUsedBytes);
              const memoryPercent = memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : undefined;
              return (
                <article key={`${gpu.name ?? "gpu"}-${index}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h3 className="break-words font-medium text-slate-100">{gpu.name || t("Adaptador desconhecido")}</h3>
                      <p className="mt-1 text-xs text-slate-500">{[gpu.vendor, gpu.deviceType === "npu" ? t("NPU/acelerador") : "GPU"].filter(Boolean).join(" • ") || "—"}</p>
                    </div>
                    {gpu.utilizationSupported ? (
                      <span className="text-sm font-semibold text-slate-100">{formatPercent(gpu.utilizationPercent)}</span>
                    ) : (
                      <StatusBadge tone="neutral">{t("Utilização indisponível")}</StatusBadge>
                    )}
                  </div>
                  {gpu.utilizationSupported ? <div className="mt-3"><UsageBar value={gpu.utilizationPercent} /></div> : null}
                  <dl className="mt-3 space-y-2 text-sm">
                    <div className="flex justify-between gap-4">
                      <dt className="text-slate-500">{t("Memória de vídeo")}</dt>
                      <dd className="text-slate-300">
                        {gpu.memorySupported
                          ? memoryTotal > 0
                            ? `${formatBytes(memoryUsed)} / ${formatBytes(memoryTotal)}${memoryPercent !== undefined ? ` • ${formatPercent(memoryPercent)}` : ""}`
                            : t("{size} usados (total não exposto)", { size: formatBytes(memoryUsed) })
                          : t("Indisponível nesta plataforma")}
                      </dd>
                    </div>
                  </dl>
                </article>
              );
            })}
          </div>
        )}
        {gpus.some((gpu) => gpu.deviceType !== "npu" && gpu.utilizationSupported) ? (
          <div className="mt-4">
            <MetricChart label={t("Uso de GPU — amostras recentes")} metrics={metrics} selectValue={gpuUtilizationSelect} color="#34d399" />
          </div>
        ) : null}
      </Card>

      <div className="grid gap-4 xl:grid-cols-2">
        <Card className="p-5">
          <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Telas conectadas")}</h2>
          {displays.length === 0 ? (
            <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhuma tela foi reportada ainda. Agentes mais antigos não coletam essa informação e sistemas sem monitor físico não a expõem.")}</p>
          ) : (
            <div className="mt-4 space-y-3">
              {displays.map((display, index) => (
                <div key={`${display.name ?? "display"}-${index}`} className="flex items-center justify-between gap-3 rounded-md border border-slate-800 bg-slate-950/50 px-4 py-3">
                  <div className="min-w-0">
                    <h3 className="break-words text-sm font-medium text-slate-100">
                      {display.name || t("Tela desconhecida")}
                      {display.primary ? <span className="ml-2 text-xs text-cyan-300">{t("principal")}</span> : null}
                    </h3>
                  </div>
                  <div className="text-right text-sm text-slate-300">
                    <span className="whitespace-nowrap">
                      {display.resolutionWidth && display.resolutionHeight ? `${display.resolutionWidth}×${display.resolutionHeight}` : t("Resolução desconhecida")}
                    </span>
                    <span className="block text-xs text-slate-500">
                      {display.refreshRateMillihertz ? `${(numericValue(display.refreshRateMillihertz) / 1000).toLocaleString(undefined, { maximumFractionDigits: 2 })} Hz` : t("Taxa de atualização indisponível")}
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>

        <Card className="p-5">
          <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Temperaturas")}</h2>
          {thermalZones.length === 0 ? (
            <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhum sensor de temperatura foi reportado. O Windows não expõe sensores de forma confiável sem drivers do fabricante; no Linux a leitura depende do hwmon.")}</p>
          ) : (
            <dl className="mt-4 grid gap-3 sm:grid-cols-2">
              {thermalZones.map((zone, index) => (
                <div key={`${zone.name ?? "zone"}-${index}`} className="flex items-center justify-between gap-3 rounded-md border border-slate-800 bg-slate-950/50 px-4 py-3">
                  <dt className="break-words text-sm text-slate-400">{zone.name || t("Sensor desconhecido")}</dt>
                  <dd className="whitespace-nowrap text-sm font-semibold text-slate-100">{(numericValue(zone.temperatureMillicelsius) / 1000).toLocaleString(undefined, { maximumFractionDigits: 1 })} °C</dd>
                </div>
              ))}
            </dl>
          )}
        </Card>
      </div>

      <Card className="p-5">
        <div className="flex flex-col gap-1 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Processos")}</h2>
            <p className="mt-1 text-sm text-slate-400">{t("Maiores consumidores de CPU e memória no intervalo mais recente.")}</p>
          </div>
          {latestMetrics?.timestampMs ? <p className="text-xs text-slate-500">{t("Métricas em {time}", { time: formatTimestamp(numericValue(latestMetrics.timestampMs)) })}</p> : null}
        </div>
        {topProcesses.length === 0 ? (
          <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhum processo foi reportado ainda. Agentes mais antigos não coletam essa informação.")}</p>
        ) : (
          <div className="mt-5">
            <DataTable minWidth="40rem">
              <TableHead>
                <tr>
                  <Th>{t("Processo")}</Th>
                  <Th>PID</Th>
                  <Th>{t("CPU")}</Th>
                  <Th>{t("Memória")}</Th>
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800">
                {topProcesses.map((process) => (
                  <TableRow key={process.pid}>
                    <Td className="break-words font-medium text-slate-100">{process.name || "—"}</Td>
                    <Td className="font-mono text-xs text-slate-400">{process.pid}</Td>
                    <Td className="whitespace-nowrap text-slate-300">
                      <span className="mr-2 inline-block w-16 align-middle"><UsageBar value={process.cpuPercent} /></span>
                      {formatPercent(process.cpuPercent)}
                    </Td>
                    <Td className="whitespace-nowrap text-slate-300">{formatBytes(process.memoryBytes)}</Td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
          </div>
        )}
      </Card>

      <Card className="p-5">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Serviços do sistema")}</h2>
            <p className="mt-1 text-sm text-slate-400">
              {allServices.length > 0
                ? t("{running} em execução de {total} serviços reportados", { running: runningServiceCount, total: allServices.length })
                : t("Serviços reportados pelo agente no inventário periódico.")}
            </p>
          </div>
          {allServices.length > 0 ? (
            <input
              type="search"
              value={serviceFilter}
              onChange={(event) => setServiceFilter(event.target.value)}
              placeholder={t("Filtrar serviços...")}
              className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-slate-200 placeholder-slate-500 focus:border-cyan-500 focus:outline-none sm:w-56"
            />
          ) : null}
        </div>
        {allServices.length === 0 ? (
          <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhum serviço foi reportado ainda. Agentes mais antigos não coletam essa informação e sistemas Linux sem systemd não a expõem.")}</p>
        ) : (
          <div className="mt-5 max-h-96 overflow-y-auto">
            <DataTable minWidth="40rem">
              <TableHead>
                <tr>
                  <Th>{t("Serviço")}</Th>
                  <Th>{t("Estado")}</Th>
                  <Th>{t("Inicialização")}</Th>
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800">
                {filteredServices.slice(0, 200).map((service) => (
                  <TableRow key={service.name}>
                    <Td className="break-words">
                      <span className="font-medium text-slate-100">{service.displayName || service.name}</span>
                      {service.displayName && service.displayName !== service.name ? <span className="block font-mono text-xs text-slate-500">{service.name}</span> : null}
                    </Td>
                    <Td><StatusBadge tone={service.state === "running" ? "success" : service.state === "failed" ? "error" : "neutral"}>{serviceStateLabel(service.state, t)}</StatusBadge></Td>
                    <Td className="whitespace-nowrap text-xs text-slate-400">{serviceStartTypeLabel(service.startType, t)}</Td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
            {filteredServices.length > 200 ? <p className="mt-2 text-xs text-slate-500">{t("Mostrando os primeiros 200 de {count} serviços filtrados.", { count: filteredServices.length })}</p> : null}
          </div>
        )}
      </Card>

      <Card className="p-5">
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Usuários e sessões")}</h2>
            <p className="mt-1 text-sm text-slate-400">
              {userSessions
                ? t("{active} ativa(s) • {disconnected} desconectada(s)", { active: activeSessionCount, disconnected: disconnectedSessionCount })
                : t("Sessões interativas reportadas pelo agente.")}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
            {userSessions ? <StatusBadge tone={userSessions.collectionState === "ok" ? "success" : userSessions.collectionState === "partial" ? "warning" : "neutral"}>{t(userSessionCollectionStateLabelKey(userSessions.collectionState))}</StatusBadge> : null}
            {userSessions?.timestampMs ? <span>{t("Atualizado em {time}", { time: formatTimestamp(numericValue(userSessions.timestampMs)) })}</span> : null}
          </div>
        </div>
        <dl className="mt-4 grid gap-3 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Último usuário conhecido")}</dt>
            <dd className="mt-1 break-words text-slate-200">{userSessions?.lastLoggedInUser || device.last_logged_in_user || "—"}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Sessões desconectadas")}</dt>
            <dd className="mt-1 text-slate-200">
              {userSessions ? (userSessions.supportsDisconnectedSessions ? t("Suportadas neste sistema") : t("Não expostas por este sistema")) : "—"}
            </dd>
          </div>
        </dl>
        {!userSessions ? (
          <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhuma informação de sessão foi reportada ainda.")}</p>
        ) : sessions.length === 0 ? (
          <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhuma sessão de usuário está ativa ou registrada no retrato atual.")}</p>
        ) : (
          <div className="mt-5">
            {userSessions.collectionState !== "ok" ? (
              <p className="mb-3 rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                {t("A coleta de sessões está parcial ou indisponível; os dados abaixo podem estar incompletos.")}
              </p>
            ) : null}
            <DataTable minWidth="42rem">
              <TableHead>
                <tr>
                  <Th>{t("Usuário")}</Th>
                  <Th>{t("Sessão")}</Th>
                  <Th>{t("Estado")}</Th>
                  <Th>{t("Tipo")}</Th>
                  <Th>{t("Logon")}</Th>
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800">
                {sessions.map((session, index) => (
                  <TableRow key={`${session.sessionId ?? "session"}-${index}`}>
                    <Td className="break-words font-medium text-slate-100">{userSessionDisplayName(session)}</Td>
                    <Td className="font-mono text-xs text-slate-300">{session.sessionId || "—"}</Td>
                    <Td><StatusBadge tone={sessionStateTone(session.state)}>{t(userSessionStateLabelKey(session.state))}</StatusBadge></Td>
                    <Td className="text-slate-300">{userSessionTypeLabel(session.sessionType) || t("Desconhecido")}</Td>
                    <Td className="whitespace-nowrap text-xs text-slate-400">{numericValue(session.logonTimeMs) > 0 ? formatTimestamp(numericValue(session.logonTimeMs)) : "—"}</Td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
          </div>
        )}
      </Card>

      <Card className="p-5">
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
              const mediaType = disk.mountPoint ? storageTypeByMount.get(disk.mountPoint) : undefined;
              return (
                <div key={disk.mountPoint ?? disk.name} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                    <div>
                      <h3 className="font-medium text-slate-100">{disk.mountPoint ?? disk.name ?? t("Volume")}</h3>
                      <p className="text-xs text-slate-500">
                        {[disk.name, disk.fileSystem, mediaType ? t(storageMediaTypeLabelKey(mediaType)) : undefined].filter(Boolean).join(" • ") || "—"}
                      </p>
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
        {(inventory?.storageDevices?.length ?? 0) > 0 ? (
          <div className="mt-6">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">{t("Dispositivos físicos")}</h3>
            <div className="mt-3">
              <DataTable minWidth="40rem">
                <TableHead>
                  <tr>
                    <Th>{t("Dispositivo")}</Th>
                    <Th>{t("Tipo")}</Th>
                    <Th>{t("Barramento")}</Th>
                    <Th>{t("Capacidade")}</Th>
                    <Th>{t("Volumes")}</Th>
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800">
                  {inventory?.storageDevices?.map((storageDevice, index) => (
                    <TableRow key={`${storageDevice.devicePath ?? "device"}-${index}`}>
                      <Td className="break-words font-medium text-slate-100">
                        {storageDevice.name || t("Dispositivo desconhecido")}
                        <span className="block font-mono text-xs font-normal text-slate-500">{storageDevice.devicePath || "—"}</span>
                      </Td>
                      <Td className="whitespace-nowrap text-slate-300">{t(storageMediaTypeLabelKey(storageDevice.mediaType))}</Td>
                      <Td className="whitespace-nowrap uppercase text-xs text-slate-400">{storageDevice.busType && storageDevice.busType !== "unknown" ? storageDevice.busType : "—"}</Td>
                      <Td className="whitespace-nowrap text-slate-300">{numericValue(storageDevice.sizeBytes) > 0 ? formatBytes(storageDevice.sizeBytes) : "—"}</Td>
                      <Td className="break-words text-xs text-slate-400">{(storageDevice.mountPoints ?? []).length > 0 ? storageDevice.mountPoints?.join(", ") : "—"}</Td>
                    </TableRow>
                  ))}
                </tbody>
              </DataTable>
            </div>
          </div>
        ) : null}
      </Card>

      <Card className="p-5">
        <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Interfaces de rede")}</h2>
        {(inventory?.networkInterfaces?.length ?? 0) === 0 ? (
          <p className="mt-5 text-sm text-slate-400">{t("Nenhuma interface de rede foi reportada ainda.")}</p>
        ) : (
          <div className="mt-5 grid gap-3 xl:grid-cols-2">
            {inventory?.networkInterfaces?.map((networkInterface, index) => {
              const addresses = networkAddressesByFamily(networkInterface);
              return (
                <article key={`${networkInterface.name}-${index}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h3 className="break-words font-medium text-slate-100">{networkInterface.name ?? t("Interface")}</h3>
                      <p className="mt-1 break-all text-xs text-slate-500">{networkInterface.macAddress || "—"}</p>
                    </div>
                    <StatusBadge tone={networkInterface.isUp ? "success" : "neutral"}>{networkInterface.isUp ? t("Ativa") : t("Inativa")}</StatusBadge>
                  </div>
                  <dl className="mt-4 space-y-3 text-sm">
                    <div className="flex justify-between gap-4"><dt className="text-slate-500">MTU</dt><dd>{networkInterface.mtu ?? "—"}</dd></div>
                    <div>
                      <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">IPv4</dt>
                      <dd className="mt-1 space-y-1 break-words text-slate-300">
                        {addresses.ipv4.length ? addresses.ipv4.map((address) => <div key={address}>{address}</div>) : "—"}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">IPv6</dt>
                      <dd className="mt-1 space-y-1 break-words text-slate-300">
                        {addresses.ipv6.length ? addresses.ipv6.map((address) => <div key={address}>{address}</div>) : "—"}
                      </dd>
                    </div>
                  </dl>
                </article>
              );
            })}
          </div>
        )}
      </Card>
    </div>
  );
}

function serviceStateLabel(state: string | undefined, t: (message: string, replacements?: Record<string, string | number>) => string) {
  switch (state) {
    case "running":
      return t("Em execução");
    case "stopped":
      return t("Parado");
    case "paused":
      return t("Pausado");
    case "starting":
      return t("Iniciando");
    case "stopping":
      return t("Parando");
    case "failed":
      return t("Com falha");
    case "exited":
      return t("Finalizado");
    default:
      return t("Desconhecido");
  }
}

function serviceStartTypeLabel(startType: string | undefined, t: (message: string, replacements?: Record<string, string | number>) => string) {
  switch (startType) {
    case "automatic":
      return t("Automática");
    case "manual":
      return t("Manual");
    case "disabled":
      return t("Desabilitado");
    case "system":
      return t("Sistema");
    default:
      return "—";
  }
}
