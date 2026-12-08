import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { AgentUpdateInfo, AuditEvent, AuditEventsResponse, CurrentAgentUpdateResponse, Device, DevicesResponse, EnrollmentCodeResponse, User } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";

interface DashboardPageProps {
  user: User;
}

function formatTimestamp(value?: number) {
  if (!value) {
    return "—";
  }
  return new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "medium" }).format(new Date(value));
}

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

export default function DashboardPage({ user }: DashboardPageProps) {
  const [devices, setDevices] = useState<Device[]>([]);
  const [agentUpdate, setAgentUpdate] = useState<AgentUpdateInfo | null>(null);
  const [auditEvents, setAuditEvents] = useState<AuditEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [label, setLabel] = useState("Instalação laboratório");
  const [expiresInMinutes, setExpiresInMinutes] = useState("60");
  const [maxUses, setMaxUses] = useState("1");
  const [creatingCode, setCreatingCode] = useState(false);
  const [enrollmentCode, setEnrollmentCode] = useState<EnrollmentCodeResponse | null>(null);
  const [actionDeviceID, setActionDeviceID] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [devicesResponse, auditResponse, updateResponse] = await Promise.all([
        api<DevicesResponse>("/devices"),
        api<AuditEventsResponse>("/audit-events"),
        api<CurrentAgentUpdateResponse>("/agent-updates/current"),
      ]);
      setDevices(devicesResponse.devices);
      setAuditEvents(auditResponse.audit_events);
      setAgentUpdate(updateResponse.update);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível carregar o painel.");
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

  async function createEnrollmentCode(event: React.FormEvent) {
    event.preventDefault();
    setCreatingCode(true);
    setError("");
    setNotice("");
    const expires = Number.parseInt(expiresInMinutes, 10);
    const uses = Number.parseInt(maxUses, 10);
    if (!Number.isFinite(expires) || expires < 5 || expires > 10080 || !Number.isFinite(uses) || uses < 1 || uses > 10000) {
      setError("Informe uma validade entre 5 e 10080 minutos e um número de usos entre 1 e 10000.");
      setCreatingCode(false);
      return;
    }
    try {
      const response = await api<EnrollmentCodeResponse>("/enrollment-codes", {
        method: "POST",
        body: { label, expires_in_minutes: expires, max_uses: uses },
      });
      setEnrollmentCode(response);
      setNotice(`Código criado para ${uses} uso(s). Ele será exibido apenas nesta tela.`);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível criar o código de ativação.");
    } finally {
      setCreatingCode(false);
    }
  }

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

  const onlineCount = devices.filter((device) => device.status === "online").length;
  const pendingCount = devices.filter((device) => device.status === "pending").length;

  return (
    <div className="space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Visão geral</p>
        <h1 className="mt-3 text-3xl font-semibold">Bem-vindo, {user.display_name}</h1>
        <p className="mt-2 text-slate-400">Cadastre agentes Windows, autorize dispositivos e acompanhe o estado da conexão.</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">Carregando dados do servidor...</Alert> : null}

      <div className="grid gap-4 md:grid-cols-3">
        <Card className="p-5">
          <div className="text-sm text-slate-400">Dispositivos registrados</div>
          <div className="mt-2 text-3xl font-semibold">{devices.length}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Online</div>
          <div className="mt-2 text-3xl font-semibold text-emerald-300">{onlineCount}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Aguardando autorização</div>
          <div className="mt-2 text-3xl font-semibold text-amber-300">{pendingCount}</div>
        </Card>
      </div>

      <Card className="p-6">
        <h2 className="text-lg font-semibold">Gerar código de ativação</h2>
        <p className="mt-1 text-sm text-slate-400">Use o código no instalador ou no comando de enrollment do agente. Para implantação em massa, gere um código reutilizável e distribua-o com o script/GPO.</p>
        <form className="mt-5 grid gap-4 md:grid-cols-[1fr_11rem_10rem_auto] md:items-end" onSubmit={createEnrollmentCode}>
          <TextField label="Identificação do código" value={label} onChange={(event) => setLabel(event.target.value)} maxLength={120} />
          <TextField label="Validade (minutos)" type="number" min={5} max={10080} inputMode="numeric" value={expiresInMinutes} onChange={(event) => setExpiresInMinutes(event.target.value)} hint="60 = 1h; 10080 = 7 dias" />
          <TextField label="Número de usos" type="number" min={1} max={10000} inputMode="numeric" value={maxUses} onChange={(event) => setMaxUses(event.target.value)} hint="1 a 10000" />
          <PrimaryButton loading={creatingCode} className="md:w-56" type="submit">Gerar código</PrimaryButton>
        </form>
        {enrollmentCode ? (
          <div className="mt-5 rounded-xl border border-cyan-500/30 bg-cyan-500/10 p-4">
            <div className="text-sm text-cyan-100">Código de ativação</div>
            <code className="mt-2 block break-all rounded bg-slate-950 px-3 py-2 text-lg text-cyan-200">{enrollmentCode.code}</code>
            <p className="mt-3 text-sm text-slate-300">Expira em {formatTimestamp(enrollmentCode.expires_at)} e pode ser usado em até {enrollmentCode.max_uses} dispositivo(s).</p>
            <p className="mt-2 text-xs text-slate-400">
              Exemplo manual: dmc-agent.exe enroll --server-url http://SERVIDOR:8080 --code {enrollmentCode.code} --allow-insecure-http
            </p>
          </div>
        ) : null}
      </Card>

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-6 py-4">
          <h2 className="text-lg font-semibold">Dispositivos</h2>
          <p className="mt-1 text-sm text-slate-400">Autorregistros silenciosos permanecem pendentes até aprovação e não contam como licença.</p>
        </div>
        {devices.length === 0 ? (
          <div className="px-6 py-10 text-center text-slate-400">Nenhum dispositivo registrado.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/70 text-xs uppercase tracking-wide text-slate-400">
                <tr>
                  <th className="px-6 py-3">Nome</th>
                  <th className="px-6 py-3">Status</th>
                  <th className="px-6 py-3">Hostname</th>
                  <th className="px-6 py-3">Sistema</th>
                  <th className="px-6 py-3">Agente</th>
                  <th className="px-6 py-3">Último contato</th>
                  <th className="px-6 py-3">Ações</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {devices.map((device) => (
                  <tr key={device.id}>
                    <td className="px-6 py-4 font-medium">{device.name}</td>
                    <td className="px-6 py-4">
                      <span className={`inline-flex rounded-full border px-2.5 py-1 text-xs ${statusClasses(device.status)}`}>{statusLabel(device.status)}</span>
                    </td>
                    <td className="px-6 py-4 text-slate-300">{device.hostname ?? "—"}</td>
                    <td className="px-6 py-4 text-slate-300">{[device.os_type, device.os_version].filter(Boolean).join(" ") || "—"}</td>
                    <td className="px-6 py-4 text-slate-300">{device.agent_version ?? "—"}</td>
                    <td className="px-6 py-4 text-slate-300">{formatTimestamp(device.last_seen_at)}</td>
                    <td className="px-6 py-4">
                      <div className="flex gap-2">
                        {device.status === "pending" ? (
                          <button className="rounded bg-emerald-600 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" disabled={actionDeviceID === device.id} onClick={() => void approveDevice(device)}>
                            Aprovar
                          </button>
                        ) : null}
                        {agentUpdateAvailable(device, agentUpdate) ? (
                          <button className="rounded bg-cyan-700 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" disabled={actionDeviceID === device.id} onClick={() => void updateAgent(device)}>
                            Atualizar para {agentUpdate?.version}
                          </button>
                        ) : null}
                        <button className="rounded bg-red-700/80 px-3 py-1.5 text-xs font-semibold text-white disabled:opacity-50" disabled={actionDeviceID === device.id} onClick={() => void removeDevice(device)}>
                          {device.status === "pending" ? "Rejeitar" : "Remover"}
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-6 py-4">
          <h2 className="text-lg font-semibold">Auditoria recente</h2>
        </div>
        {auditEvents.length === 0 ? (
          <div className="px-6 py-10 text-center text-slate-400">Nenhum evento registrado.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="bg-slate-950/70 text-xs uppercase tracking-wide text-slate-400">
                <tr>
                  <th className="px-6 py-3">Data/hora</th>
                  <th className="px-6 py-3">Ação</th>
                  <th className="px-6 py-3">Ator</th>
                  <th className="px-6 py-3">Alvo</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {auditEvents.map((event) => (
                  <tr key={event.id}>
                    <td className="whitespace-nowrap px-6 py-4 text-slate-300">{formatTimestamp(event.created_at)}</td>
                    <td className="px-6 py-4"><code className="rounded bg-slate-950 px-2 py-1 text-cyan-200">{event.action}</code></td>
                    <td className="px-6 py-4 text-slate-300">{event.actor_user_id ?? "—"}</td>
                    <td className="px-6 py-4 text-slate-300">{event.target_type ? `${event.target_type}:${event.target_id ?? ""}` : "—"}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
    </div>
  );
}
