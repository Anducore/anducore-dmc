import { useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { AgentUpdateInfo, CurrentAgentUpdateResponse, Device, DevicesResponse } from "../types";
import { Alert, Card, TextField } from "../components/ui";
import { formatTimestamp } from "../lib/format";

type DeviceStatusFilter = Device["status"] | "all";

function statusLabel(status: Device["status"], t: (message: string) => string) {
  return {
    pending: t("Aguardando autorização"),
    online: t("Online"),
    offline: t("Offline"),
    disabled: t("Desabilitado"),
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
  const { t } = usePreferences();
  const [devices, setDevices] = useState<Device[]>([]);
  const [agentUpdate, setAgentUpdate] = useState<AgentUpdateInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [actionDeviceID, setActionDeviceID] = useState("");
  const [searchTerm, setSearchTerm] = useState("");
  const [statusFilter, setStatusFilter] = useState<DeviceStatusFilter>("all");
  const [osFilter, setOSFilter] = useState("all");

  const osOptions = useMemo(() => {
    const options = new Map<string, string>();
    for (const device of devices) {
      const osType = device.os_type?.trim();
      if (osType) {
        options.set(osType.toLowerCase(), osType);
      }
    }
    if (osFilter !== "all") {
      options.set(osFilter.toLowerCase(), osFilter);
    }
    return [...options.values()].sort((a, b) => a.localeCompare(b));
  }, [devices, osFilter]);

  const filteredDevices = useMemo(() => {
    const normalizedSearch = searchTerm.trim().toLowerCase();
    return devices.filter((device) => {
      if (statusFilter !== "all" && device.status !== statusFilter) {
        return false;
      }
      if (osFilter !== "all" && device.os_type?.trim().toLowerCase() !== osFilter.toLowerCase()) {
        return false;
      }
      if (!normalizedSearch) {
        return true;
      }
      const searchableText = [
        device.name,
        device.hostname,
        device.os_type,
        device.os_version,
        device.agent_version,
        statusLabel(device.status, t),
      ].filter(Boolean).join(" ").toLowerCase();
      return searchableText.includes(normalizedSearch);
    });
  }, [devices, osFilter, searchTerm, statusFilter, t]);

  function clearFilters() {
    setSearchTerm("");
    setStatusFilter("all");
    setOSFilter("all");
  }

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
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os dispositivos."));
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
      setNotice(t("Dispositivo {name} aprovado.", { name: device.name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível aprovar o dispositivo."));
    } finally {
      setActionDeviceID("");
    }
  }

  async function updateAgent(device: Device) {
    if (!agentUpdate || !window.confirm(t("Atualizar o agente de {name} para a versão {version}? O dispositivo ficará offline por alguns instantes.", { name: device.name, version: agentUpdate.version }))) {
      return;
    }
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}/update-agent`, { method: "POST" });
      setNotice(t("Atualização do agente de {name} solicitada para a versão {version}.", { name: device.name, version: agentUpdate.version }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a atualização do agente."));
    } finally {
      setActionDeviceID("");
    }
  }

  async function removeDevice(device: Device) {
    if (!window.confirm(t("Remover/rejeitar o dispositivo {name}?", { name: device.name }))) {
      return;
    }
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}`, { method: "DELETE" });
      setNotice(t("Dispositivo {name} removido.", { name: device.name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover o dispositivo."));
    } finally {
      setActionDeviceID("");
    }
  }

  function renderDeviceActions(device: Device) {
    return (
      <>
        {device.status === "pending" ? (
          <button className="inline-flex min-h-11 items-center rounded bg-emerald-600 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void approveDevice(device)}>
            {t("Aprovar")}
          </button>
        ) : null}
        {agentUpdateAvailable(device, agentUpdate) ? (
          <button className="inline-flex min-h-11 items-center rounded bg-cyan-700 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void updateAgent(device)}>
            {t("Atualizar para {version}", { version: agentUpdate?.version ?? "" })}
          </button>
        ) : null}
        <button className="inline-flex min-h-11 items-center rounded bg-red-700/80 px-3 py-2 text-xs font-semibold text-white disabled:opacity-50 md:min-h-9" disabled={actionDeviceID === device.id} onClick={() => void removeDevice(device)}>
          {device.status === "pending" ? t("Rejeitar") : t("Remover")}
        </button>
      </>
    );
  }

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Dispositivos")}</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">{t("Gerenciamento de dispositivos")}</h1>
        <p className="mt-2 text-sm text-slate-400 sm:text-base">{t("Aprove autorregistros, acompanhe o estado da conexão e gerencie os agentes administrados.")}</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando dispositivos...")}</Alert> : null}

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-4 py-4 sm:px-6">
          <div className="flex flex-col gap-2 lg:flex-row lg:items-end lg:justify-between">
            <div>
              <h2 className="text-lg font-semibold">{t("Dispositivos")}</h2>
              <p className="mt-1 text-sm text-slate-400">{t("Autorregistros silenciosos permanecem pendentes até aprovação e não contam como licença.")}</p>
            </div>
            <p className="text-sm text-slate-400">{t("Exibindo {shown} de {total} dispositivo(s)", { shown: filteredDevices.length, total: devices.length })}</p>
          </div>
          <div className="mt-4 grid gap-3 lg:grid-cols-[1fr_12rem_12rem_auto] lg:items-end">
            <TextField
              label={t("Buscar")}
              placeholder={t("Nome, hostname, sistema, agente ou status")}
              value={searchTerm}
              onChange={(event) => setSearchTerm(event.target.value)}
            />
            <label className="block">
              <span className="mb-2 block text-sm font-medium text-slate-200">{t("Status")}</span>
              <select
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
                value={statusFilter}
                onChange={(event) => setStatusFilter(event.target.value as DeviceStatusFilter)}
              >
                <option value="all">{t("Todos")}</option>
                <option value="pending">{t("Aguardando autorização")}</option>
                <option value="online">{t("Online")}</option>
                <option value="offline">{t("Offline")}</option>
                <option value="disabled">{t("Desabilitado")}</option>
              </select>
            </label>
            <label className="block">
              <span className="mb-2 block text-sm font-medium text-slate-200">{t("Sistema")}</span>
              <select
                className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
                value={osFilter}
                onChange={(event) => setOSFilter(event.target.value)}
              >
                <option value="all">{t("Todos")}</option>
                {osOptions.map((osType) => (
                  <option key={osType} value={osType}>{osType}</option>
                ))}
              </select>
            </label>
            <button
              className="inline-flex min-h-11 items-center justify-center rounded-lg border border-slate-700 px-4 py-2.5 text-sm font-semibold text-slate-200 transition hover:border-slate-500 hover:bg-slate-800 md:min-h-10"
              type="button"
              onClick={clearFilters}
            >
              {t("Limpar filtros")}
            </button>
          </div>
        </div>
        {devices.length === 0 ? (
          <div className="px-4 sm:px-6 py-10 text-center text-slate-400">{t("Nenhum dispositivo registrado. Gere um código de ativação na página de códigos para registrar o primeiro agente.")}</div>
        ) : filteredDevices.length === 0 ? (
          <div className="px-4 sm:px-6 py-10 text-center text-slate-400">{t("Nenhum dispositivo corresponde aos filtros selecionados.")}</div>
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {filteredDevices.map((device) => (
                <article key={device.id} className="space-y-4 px-4 py-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h3 className="truncate font-medium text-slate-100"><a className="transition hover:text-cyan-300" href={`#/dispositivos/${encodeURIComponent(device.id)}`}>{device.name}</a></h3>
                      <p className="mt-1 truncate text-xs text-slate-500">{device.hostname ?? t("Hostname não informado")}</p>
                    </div>
                    <span className={`shrink-0 rounded-full border px-2.5 py-1 text-xs ${statusClasses(device.status)}`}>{statusLabel(device.status, t)}</span>
                  </div>
                  <dl className="grid gap-2 text-sm">
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Sistema")}</dt>
                      <dd className="text-right text-slate-300">{[device.os_type, device.os_version].filter(Boolean).join(" ") || "—"}</dd>
                    </div>
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Agente")}</dt>
                      <dd className="text-right text-slate-300">{device.agent_version ?? "—"}</dd>
                    </div>
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Último contato")}</dt>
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
                  <th className="px-4 sm:px-6 py-3">{t("Nome")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Status")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Hostname")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Sistema")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Agente")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Último contato")}</th>
                  <th className="px-4 sm:px-6 py-3">{t("Ações")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {filteredDevices.map((device) => (
                  <tr key={device.id}>
                    <td className="px-4 sm:px-6 py-4 font-medium"><a className="transition hover:text-cyan-300" href={`#/dispositivos/${encodeURIComponent(device.id)}`}>{device.name}</a></td>
                    <td className="px-4 sm:px-6 py-4">
                      <span className={`inline-flex rounded-full border px-2.5 py-1 text-xs ${statusClasses(device.status)}`}>{statusLabel(device.status, t)}</span>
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
