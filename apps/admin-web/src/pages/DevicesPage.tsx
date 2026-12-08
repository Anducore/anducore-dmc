import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { AgentUpdateInfo, CurrentAgentUpdateResponse, Device, DevicesResponse } from "../types";
import { Alert, Card } from "../components/ui";
import { formatTimestamp } from "../lib/format";

function statusLabel(status: Device["status"]) {
  return {
    pending: "Aguardando autorização",
    online: "Online",
    offline: "Offline",
    disabled: "Desabilitado",
  }[status];
}

function statusClasses(status: Device["status"]) {
  return {
    pending: "border-amber-500/40 bg-amber-500/10 text-amber-200",
    online: "border-emerald-500/40 bg-emerald-500/10 text-emerald-200",
    offline: "border-slate-500/40 bg-slate-500/10 text-slate-300",
    disabled: "border-red-500/40 bg-red-500/10 text-red-200",
  }[status];
}

function parseVersion(value: string) {
  return value.replace(/^v/, "").split(".").map((part) => Number.parseInt(part, 10) || 0);
}

function isNewerVersion(candidate: string, current?: string) {
  if (!current) {
    return false;
  }
  const left = parseVersion(candidate);
  const right = parseVersion(current);
  for (let index = 0; index < 3; index += 1) {
    const a = left[index] ?? 0;
    const b = right[index] ?? 0;
    if (a > b) {
      return true;
    }
    if (a < b) {
      return false;
    }
  }
  return false;
}

function agentUpdateAvailable(device: Device, update: AgentUpdateInfo | null) {
  return Boolean(
    update &&
      device.status === "online" &&
      device.os_type?.toLowerCase() === "windows" &&
      update.os_type === "windows" &&
      update.arch === "x64" &&
      !isNewerVersion(update.minimum_agent_version, device.agent_version) &&
      isNewerVersion(update.version, device.agent_version),
  );
}

export default function DevicesPage() {
  const [devices, setDevices] = useState<Device[]>([]);
  const [agentUpdate, setAgentUpdate] = useState<AgentUpdateInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [actionDeviceID, setActionDeviceID] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [devicesResponse, updateResponse] = await Promise.all([
        api<DevicesResponse>("/devices"),
        api<CurrentAgentUpdateResponse>("/agent-updates/current"),
      ]);
      setDevices(devicesResponse.devices);
      setAgentUpdate(updateResponse.update);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível carregar os dispositivos.");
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

  async function approveDevice(device: Device) {
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}/approve`, { method: "POST" });
      setNotice(`Dispositivo ${device.name} aprovado.`);
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível aprovar o dispositivo.");
    } finally {
      setActionDeviceID("");
    }
  }

  async function updateAgent(device: Device) {
    if (!agentUpdate || !window.confirm(`Atualizar o agente de ${device.name} para a versão ${agentUpdate.version}? O dispositivo ficará offline por alguns instantes.`)) {
      return;
    }
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}/update-agent`, { method: "POST" });
      setNotice(`Atualização do agente de ${device.name} solicitada para a versão ${agentUpdate.version}.`);
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível solicitar a atualização do agente.");
    } finally {
      setActionDeviceID("");
    }
  }

  async function removeDevice(device: Device) {
    if (!window.confirm(`Remover/rejeitar o dispositivo ${device.name}?`)) {
      return;
    }
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}`, { method: "DELETE" });
      setNotice(`Dispositivo ${device.name} removido.`);
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível remover o dispositivo.");
    } finally {
      setActionDeviceID("");
    }
  }

  function renderDeviceActions(device: Device) {
    return (
      <>
        {device.status === "pending" ? (
          <button className="inline-flex min-h-11 items-center rounded bg-emerald-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void approveDevice(device)}>
            Aprovar
          </button>
        ) : null}
        {agentUpdateAvailable(device, agentUpdate) ? (
          <button className="inline-flex min-h-11 items-center rounded bg-cyan-700 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void updateAgent(device)}>
            Atualizar para {agentUpdate?.version}
          </button>
        ) : null}
        <button className="inline-flex min-h-11 items-center rounded bg-red-700/80 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void removeDevice(device)}>
          {device.status === "pending" ? "Rejeitar" : "Remover"}
        </button>
      </>
    );
  }

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Dispositivos</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">Gerenciamento de dispositivos</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">Aprove autorregistros, acompanhe o estado da conexão e gerencie os agentes administrados.</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">Carregando dispositivos...</Alert> : null}

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-4 sm:px-6 py-4">
          <h2 className="text-lg font-semibold">Dispositivos</h2>
          <p className="mt-1 text-sm text-slate-400">Autorregistros silenciosos permanecem pendentes até aprovação e não contam como licença.</p>
        </div>
        {devices.length === 0 ? (
          <div className="px-4 sm:px-6 py-10 text-center text-slate-400">Nenhum dispositivo registrado. Gere um código de ativação na página de códigos para registrar o primeiro agente.</div>
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {devices.map((device) => (
                <article key={device.id} className="space-y-4 px-4 py-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h3 className="truncate font-medium text-slate-100">{device.name}</h3>
                      <p className="mt-1 truncate text-xs text-slate-500">{device.hostname ?? "Hostname não informado"}</p>
                    </div>
                    <span className={`shrink-0 rounded-full border px-2.5 py-1 text-xs ${statusClasses(device.status)}`}>{statusLabel(device.status)}</span>
                  </div>
                  <dl className="grid gap-2 text-sm">
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">Sistema</dt>
                      <dd className="text-right text-slate-300">{[device.os_type, device.os_version].filter(Boolean).join(" ") || "—"}</dd>
                    </div>
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">Agente</dt>
                      <dd className="text-right text-slate-300">{device.agent_version ?? "—"}</dd>
                    </div>
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">Último contato</dt>
                      <dd className="text-right text-slate-300">{formatTimestamp(device.last_seen_at)}</dd>
                    </div>
                  </dl>
                  <div className="flex flex-wrap gap-2">{renderDeviceActions(device)}</div>
                </article>
              ))}
            </div>
            <div className="hidden overflow-x-auto md:block">
              <table className="w-full min-w-[54rem] text-left text-sm">
              <thead className="bg-slate-950/70 text-xs uppercase tracking-wide text-slate-400">
                <tr>
                  <th className="px-4 sm:px-6 py-3">Nome</th>
                  <th className="px-4 sm:px-6 py-3">Status</th>
                  <th className="px-4 sm:px-6 py-3">Hostname</th>
                  <th className="px-4 sm:px-6 py-3">Sistema</th>
                  <th className="px-4 sm:px-6 py-3">Agente</th>
                  <th className="px-4 sm:px-6 py-3">Último contato</th>
                  <th className="px-4 sm:px-6 py-3">Ações</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {devices.map((device) => (
                  <tr key={device.id}>
                    <td className="px-4 sm:px-6 py-4 font-medium">{device.name}</td>
                    <td className="px-4 sm:px-6 py-4">
                      <span className={`inline-flex rounded-full border px-2.5 py-1 text-xs ${statusClasses(device.status)}`}>{statusLabel(device.status)}</span>
                    </td>
                    <td className="px-4 sm:px-6 py-4 text-slate-300">{device.hostname ?? "—"}</td>
                    <td className="px-4 sm:px-6 py-4 text-slate-300">{[device.os_type, device.os_version].filter(Boolean).join(" ") || "—"}</td>
                    <td className="px-4 sm:px-6 py-4 text-slate-300">{device.agent_version ?? "—"}</td>
                    <td className="px-4 sm:px-6 py-4 text-slate-300">{formatTimestamp(device.last_seen_at)}</td>
                    <td className="px-4 sm:px-6 py-4">
                      <div className="flex flex-wrap gap-2">{renderDeviceActions(device)}</div>
                    </td>
                  </tr>
                ))}
              </tbody>
              </table>
            </div>
          </>
        )}
      </Card>
    </div>
  );
}
