import { useMemo } from "react";
import { formatBytes, formatPercent, formatTimestamp } from "../../../lib/format";
import { usePreferences } from "../../../lib/preferences";
import type { DeviceMetrics } from "../../../types";
import { DataTable, StatusBadge, TableHead, TableRow, Td, Th } from "../../ui";
import { MetricChart, UsageBar } from "../charts";
import { numericValue, percentTone } from "../model";
import { DetailBlock, EmptyDetail } from "../shared";

export default function PerformanceSection({ metrics, latestMetrics }: {
  metrics: DeviceMetrics[];
  latestMetrics: DeviceMetrics | null;
}) {
  const { t } = usePreferences();
  const cpuSelect = useMemo(() => (metric: DeviceMetrics) => metric.cpuUsagePercent ?? 0, []);
  const memorySelect = useMemo(() => (metric: DeviceMetrics) => metric.memoryUsedPercent ?? 0, []);
  const gpuUtilizationSelect = useMemo(() => {
    return (metric: DeviceMetrics) => {
      const supported = (metric.gpus ?? []).filter((gpu) => gpu.deviceType !== "npu" && gpu.utilizationSupported);
      if (supported.length === 0) {
        return 0;
      }
      return Math.max(...supported.map((gpu) => gpu.utilizationPercent ?? 0));
    };
  }, []);
  const gpus = useMemo(() => latestMetrics?.gpus ?? [], [latestMetrics]);
  const topProcesses = useMemo(() => latestMetrics?.topProcesses ?? [], [latestMetrics]);
  const thermalZones = useMemo(() => latestMetrics?.thermalZones ?? [], [latestMetrics]);
  const hasGpuChart = gpus.some((gpu) => gpu.deviceType !== "npu" && gpu.utilizationSupported);
  const memoryTotalBytes = numericValue(latestMetrics?.memoryTotalBytes);
  const memoryUsedBytes = numericValue(latestMetrics?.memoryUsedBytes);
  const latestGpuPercent = latestMetrics ? gpuUtilizationSelect(latestMetrics) : undefined;

  return (
    <div className="space-y-4">
      <DetailBlock title={t("Resumo atual")} description={t("Valores mais recentes reportados pelo agente.")}>
        <dl className="grid gap-3 sm:grid-cols-3">
          <div className="rounded-md border border-slate-800 bg-slate-950/45 px-3 py-2.5">
            <dt className="text-xs uppercase tracking-wide text-slate-500">CPU</dt>
            <dd className="mt-1 text-lg font-semibold text-slate-100">{latestMetrics ? formatPercent(latestMetrics.cpuUsagePercent) : "—"}</dd>
          </div>
          <div className="rounded-md border border-slate-800 bg-slate-950/45 px-3 py-2.5">
            <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Memória")}</dt>
            <dd className="mt-1 text-lg font-semibold text-slate-100">{latestMetrics ? formatPercent(latestMetrics.memoryUsedPercent) : "—"}</dd>
            <dd className="mt-1 text-xs text-slate-500">{latestMetrics && memoryTotalBytes > 0 ? `${formatBytes(memoryUsedBytes)} / ${formatBytes(memoryTotalBytes)}` : t("Memória usada não informada")}</dd>
          </div>
          <div className="rounded-md border border-slate-800 bg-slate-950/45 px-3 py-2.5">
            <dt className="text-xs uppercase tracking-wide text-slate-500">GPU</dt>
            <dd className="mt-1 text-lg font-semibold text-slate-100">{hasGpuChart ? formatPercent(latestGpuPercent) : "—"}</dd>
            {!hasGpuChart ? <dd className="mt-1 text-xs text-slate-500">{t("Utilização indisponível")}</dd> : null}
          </div>
        </dl>
      </DetailBlock>

      <div className={`grid gap-4 ${hasGpuChart ? "xl:grid-cols-3" : "xl:grid-cols-2"}`}>
        <MetricChart label={t("Uso de CPU — amostras recentes")} metrics={metrics} selectValue={cpuSelect} color="var(--color-cyan-400)" />
        <MetricChart label={t("Uso de memória — amostras recentes")} metrics={metrics} selectValue={memorySelect} color="var(--color-violet-400)" />
        {hasGpuChart ? <MetricChart label={t("Uso de GPU — amostras recentes")} metrics={metrics} selectValue={gpuUtilizationSelect} color="var(--color-emerald-400)" /> : null}
      </div>

      <DetailBlock
        title={t("GPUs e aceleradores")}
        description={t("Utilização e memória de vídeo reportadas pelo agente, quando a plataforma as expõe.")}
        actions={latestMetrics?.timestampMs ? <p className="text-xs text-slate-500">{t("Métricas em {time}", { time: formatTimestamp(numericValue(latestMetrics.timestampMs)) })}</p> : undefined}
      >
        {gpus.length === 0 ? (
          <EmptyDetail>{t("Nenhuma GPU ou acelerador foi reportado ainda. Agentes mais antigos não coletam essas informações.")}</EmptyDetail>
        ) : (
          <div className="grid gap-3 xl:grid-cols-2">
            {gpus.map((gpu, index) => {
              const memoryTotal = numericValue(gpu.memoryTotalBytes);
              const memoryUsed = numericValue(gpu.memoryUsedBytes);
              const memoryPercent = memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : undefined;
              return (
                <article key={`${gpu.name ?? "gpu"}-${index}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h4 className="break-words font-medium text-slate-100">{gpu.name || t("Adaptador desconhecido")}</h4>
                      <p className="mt-1 text-xs text-slate-500">{[gpu.vendor, gpu.deviceType === "npu" ? t("NPU/acelerador") : "GPU"].filter(Boolean).join(" • ") || "—"}</p>
                    </div>
                    {gpu.utilizationSupported ? (
                      <span className="text-sm font-semibold text-slate-100">{formatPercent(gpu.utilizationPercent)}</span>
                    ) : (
                      <StatusBadge tone="neutral">{t("Utilização indisponível")}</StatusBadge>
                    )}
                  </div>
                  {gpu.utilizationSupported ? <div className="mt-3"><UsageBar value={gpu.utilizationPercent} tone={percentTone(gpu.utilizationPercent, 75, 90)} /></div> : null}
                  <dl className="mt-3 space-y-2 text-sm">
                    <div className="flex justify-between gap-4">
                      <dt className="text-slate-500">{t("Memória de vídeo")}</dt>
                      <dd className="text-right text-slate-300">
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
      </DetailBlock>

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1.5fr)_minmax(18rem,1fr)]">
        <DetailBlock
          title={t("Processos")}
          description={t("Maiores consumidores de CPU e memória no intervalo mais recente.")}
        >
          {topProcesses.length === 0 ? (
            <EmptyDetail>{t("Nenhum processo foi reportado ainda. Agentes mais antigos não coletam essa informação.")}</EmptyDetail>
          ) : (
            <DataTable minWidth="38rem">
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
                      <span className="mr-2 inline-block w-16 align-middle"><UsageBar value={process.cpuPercent} tone={percentTone(process.cpuPercent, 75, 90)} /></span>
                      {formatPercent(process.cpuPercent)}
                    </Td>
                    <Td className="whitespace-nowrap text-slate-300">{formatBytes(process.memoryBytes)}</Td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
          )}
        </DetailBlock>

        <DetailBlock title={t("Temperaturas")}>
          {thermalZones.length === 0 ? (
            <EmptyDetail>{t("Nenhum sensor de temperatura foi reportado. O Windows não expõe sensores de forma confiável sem drivers do fabricante; no Linux a leitura depende do hwmon.")}</EmptyDetail>
          ) : (
            <dl className="grid gap-3">
              {thermalZones.map((zone, index) => (
                <div key={`${zone.name ?? "zone"}-${index}`} className="flex items-center justify-between gap-3 rounded-md border border-slate-800 bg-slate-950/50 px-4 py-3">
                  <dt className="break-words text-sm text-slate-400">{zone.name || t("Sensor desconhecido")}</dt>
                  <dd className="whitespace-nowrap text-sm font-semibold text-slate-100">{(numericValue(zone.temperatureMillicelsius) / 1000).toLocaleString(undefined, { maximumFractionDigits: 1 })} °C</dd>
                </div>
              ))}
            </dl>
          )}
        </DetailBlock>
      </div>
    </div>
  );
}
