import { useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { formatBitrateFromBytes, formatBytes, formatRate, formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { Device, SpeedTest, SpeedTestResponse, SpeedTestsResponse } from "../types";
import { versionAtLeast } from "./RemoteOperations";
import { Alert, Button, ConfirmDialog, StatusBadge } from "./ui";

function speedTestActive(test?: SpeedTest | null) {
  return test?.state === "starting" || test?.state === "download" || test?.state === "upload" || test?.state === "cancelling";
}

function supportsSpeedTestOS(osType?: string) {
  const normalized = osType?.toLowerCase();
  return normalized === "windows" || normalized === "linux";
}

function speedTestStatusLabel(state: string | undefined, t: (message: string) => string) {
  switch (state) {
    case "starting":
      return t("Iniciando");
    case "download":
      return t("Medindo download");
    case "upload":
      return t("Medindo upload");
    case "cancelling":
      return t("Cancelando");
    case "completed":
      return t("Concluído");
    case "failed":
      return t("Com falha");
    case "cancelled":
      return t("Cancelado");
    default:
      return t("Desconhecido");
  }
}

function speedTestTone(test?: SpeedTest | null) {
  if (!test) return "neutral" as const;
  if (test.state === "completed") return "success" as const;
  if (test.state === "failed") return "error" as const;
  if (test.state === "cancelled") return "warning" as const;
  return "info" as const;
}

function formatMilliseconds(value?: number) {
  if (!value) return "—";
  if (value < 1000) return `${value} ms`;
  return `${(value / 1000).toLocaleString(document.documentElement.lang || "pt-BR", { maximumFractionDigits: 2 })} s`;
}

function phaseDescription(test: SpeedTest, t: (message: string, replacements?: Record<string, string | number>) => string) {
  if (test.state === "download") {
    return t("Recebendo dados sintéticos do servidor: {bytes} de até {max} nesta direção.", { bytes: formatBytes(test.download_bytes), max: formatBytes(test.max_direction_bytes) });
  }
  if (test.state === "upload") {
    return t("Enviando dados sintéticos ao servidor: {bytes} de até {max} nesta direção.", { bytes: formatBytes(test.upload_bytes), max: formatBytes(test.max_direction_bytes) });
  }
  if (test.state === "cancelling") {
    return t("Cancelamento solicitado; aguardando a interrupção cooperativa do agente.");
  }
  return t("Preparando o canal autenticado e medindo a latência inicial.");
}

export default function SpeedTestPanel({ device, isAdmin, embedded = false }: { device: Device; isAdmin: boolean; embedded?: boolean }) {
  const { t } = usePreferences();
  const [test, setTest] = useState<SpeedTest | null>(null);
  const [error, setError] = useState("");
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [startBusy, setStartBusy] = useState(false);
  const [cancelBusy, setCancelBusy] = useState(false);
  const [durationSeconds, setDurationSeconds] = useState(6);
  const [maxDirectionMebibytes, setMaxDirectionMebibytes] = useState(32);

  useEffect(() => {
    if (!isAdmin) {
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        const response = await api<SpeedTestsResponse>(`/devices/${encodeURIComponent(device.id)}/speed-tests`);
        if (!cancelled) {
          setTest(response.tests[0] ?? null);
          setError("");
        }
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o teste de velocidade."));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [device.id, isAdmin, t]);

  useEffect(() => {
    if (!isAdmin || !test || !speedTestActive(test)) {
      return;
    }
    const currentTest = test;
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const response = await api<SpeedTestResponse>(`/devices/${encodeURIComponent(device.id)}/speed-tests/${encodeURIComponent(currentTest.id)}`);
          setTest(response.test);
          setError("");
        } catch (cause) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar o teste de velocidade."));
        }
      })();
    }, 800);
    return () => window.clearTimeout(timer);
  }, [device.id, isAdmin, test]);

  const platformSupported = supportsSpeedTestOS(device.os_type);
  const supported = platformSupported && versionAtLeast(device.agent_version, 0, 2, 13);
  const active = speedTestActive(test);
  const canStart = isAdmin && device.status === "online" && supported && !active;
  const unavailableReason = device.status !== "online"
    ? t("O dispositivo precisa estar online para medir a velocidade do canal.")
    : !platformSupported
      ? t("O teste de velocidade está disponível apenas para agentes Windows e Linux.")
      : !supported
        ? t("Requer agente 0.2.13 ou superior. Atualize o agente para usar este diagnóstico.")
        : "";

  const resultRows = useMemo(() => {
    if (!test || test.state !== "completed") {
      return [];
    }
    return [
      { label: t("Latência estimada"), value: test.latency_ms === 0 ? "<1 ms" : `${test.latency_ms} ms` },
      { label: t("Download servidor → dispositivo"), value: test.download_bytes_per_sec ? `${formatBitrateFromBytes(test.download_bytes_per_sec)} (${formatRate(test.download_bytes_per_sec)})` : "—" },
      { label: t("Upload dispositivo → servidor"), value: test.upload_bytes_per_sec ? `${formatBitrateFromBytes(test.upload_bytes_per_sec)} (${formatRate(test.upload_bytes_per_sec)})` : "—" },
      { label: t("Dados medidos"), value: `${formatBytes(test.download_bytes)} ↓ / ${formatBytes(test.upload_bytes)} ↑` },
      { label: t("Duração das medições"), value: `${formatMilliseconds(test.download_duration_ms)} ↓ / ${formatMilliseconds(test.upload_duration_ms)} ↑` },
      { label: t("Concluído em"), value: formatTimestamp(test.completed_at) },
    ];
  }, [test, t]);

  async function startTest() {
    if (!canStart || startBusy) {
      return;
    }
    setStartBusy(true);
    try {
      const response = await api<SpeedTestResponse>(`/devices/${encodeURIComponent(device.id)}/speed-tests`, {
        method: "POST",
        body: {
          duration_seconds: durationSeconds,
          max_direction_bytes: maxDirectionMebibytes * 1024 * 1024,
          include_download: true,
          include_upload: true,
        },
      });
      setTest(response.test);
      setConfirmOpen(false);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível iniciar o teste de velocidade."));
    } finally {
      setStartBusy(false);
    }
  }

  async function cancelTest() {
    if (!active || cancelBusy || !test) {
      return;
    }
    setCancelBusy(true);
    try {
      const response = await api<SpeedTestResponse>(`/devices/${encodeURIComponent(device.id)}/speed-tests/${encodeURIComponent(test.id)}/cancel`, { method: "POST" });
      setTest(response.test);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível cancelar o teste de velocidade."));
    } finally {
      setCancelBusy(false);
    }
  }

  if (!isAdmin) {
    return null;
  }

  return (
    <div className={embedded ? "" : "rounded-lg border border-slate-800 bg-slate-900/70 p-5"}>
      <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Teste de velocidade dispositivo–servidor")}</h2>
          <p className="mt-1 text-sm text-slate-400">{t("Medição sob demanda do canal autenticado entre este agente e o servidor DMC, sem usar internet externa.")}</p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {test ? <StatusBadge tone={speedTestTone(test)}>{speedTestStatusLabel(test.state, t)}</StatusBadge> : null}
          {active ? (
            <Button size="sm" variant="secondary" type="button" loading={cancelBusy} onClick={() => void cancelTest()}>{t("Cancelar teste")}</Button>
          ) : (
            <Button size="sm" type="button" disabled={!canStart} onClick={() => setConfirmOpen(true)}>{t("Iniciar teste")}</Button>
          )}
        </div>
      </div>

      {unavailableReason ? <div className="mt-4"><Alert variant="info">{unavailableReason}</Alert></div> : null}
      {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
      {test?.error ? <div className="mt-4"><Alert variant={test.state === "cancelled" ? "info" : "error"}>{test.error}</Alert></div> : null}

      {active && test ? (
        <div className="mt-4 rounded-md border border-cyan-500/20 bg-cyan-500/5 px-4 py-3">
          <div className="flex items-center gap-3">
            <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-cyan-300" aria-hidden="true" />
            <div className="min-w-0 flex-1">
              <p className="text-sm text-cyan-100">{speedTestStatusLabel(test.state, t)}</p>
              <p className="mt-1 text-xs text-cyan-200/75">{phaseDescription(test, t)}</p>
            </div>
          </div>
          <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-slate-800">
            <div className="h-full w-1/3 animate-pulse rounded-full bg-cyan-400" />
          </div>
        </div>
      ) : null}

      {resultRows.length > 0 ? (
        <dl className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {resultRows.map((row) => (
            <div key={row.label} className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
              <dt className="text-xs uppercase tracking-wide text-slate-500">{row.label}</dt>
              <dd className="mt-1 break-words text-sm font-semibold text-slate-100">{row.value}</dd>
            </div>
          ))}
        </dl>
      ) : !active ? (
        <p className="mt-4 rounded-lg border border-dashed border-slate-800 px-4 py-4 text-sm text-slate-400">
          {test?.state === "failed" || test?.state === "cancelled"
            ? t("O último teste não foi concluído. Inicie uma nova medição quando o canal estiver estável.")
            : t("Nenhum teste foi executado nesta sessão do servidor. A medição é explícita, limitada e auditada.")}
        </p>
      ) : null}

      {confirmOpen ? (
        <ConfirmDialog
          title={t("Iniciar teste de velocidade?")}
          description={t("O teste transmitirá dados sintéticos por até {seconds} segundos em cada direção, com limite de {perDirection} por direção (até {total} no total). Isso pode consumir temporariamente a capacidade do link entre o dispositivo e o servidor DMC.", {
            seconds: durationSeconds,
            perDirection: formatBytes(maxDirectionMebibytes * 1024 * 1024),
            total: formatBytes(maxDirectionMebibytes * 2 * 1024 * 1024),
          })}
          confirmLabel={t("Iniciar medição")}
          busy={startBusy}
          onConfirm={() => void startTest()}
          onCancel={() => setConfirmOpen(false)}
        >
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <label className="block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Duração por direção")}</span>
              <select
                className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
                value={durationSeconds}
                onChange={(event) => setDurationSeconds(Number(event.target.value))}
              >
                <option value={4}>{t("4 segundos")}</option>
                <option value={6}>{t("6 segundos")}</option>
                <option value={10}>{t("10 segundos")}</option>
                <option value={15}>{t("15 segundos")}</option>
              </select>
            </label>
            <label className="block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Limite por direção")}</span>
              <select
                className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
                value={maxDirectionMebibytes}
                onChange={(event) => setMaxDirectionMebibytes(Number(event.target.value))}
              >
                <option value={16}>{formatBytes(16 * 1024 * 1024)}</option>
                <option value={32}>{formatBytes(32 * 1024 * 1024)}</option>
                <option value={64}>{formatBytes(64 * 1024 * 1024)}</option>
                <option value={128}>{formatBytes(128 * 1024 * 1024)}</option>
              </select>
            </label>
          </div>
        </ConfirmDialog>
      ) : null}
    </div>
  );
}
