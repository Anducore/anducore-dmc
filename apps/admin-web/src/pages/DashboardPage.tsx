import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { AuditEvent, AuditEventsResponse, Device, DevicesResponse, User } from "../types";
import { Alert, Card } from "../components/ui";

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
    pending: "Pendente",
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

export default function DashboardPage({ user }: DashboardPageProps) {
  const [devices, setDevices] = useState<Device[]>([]);
  const [auditEvents, setAuditEvents] = useState<AuditEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError("");

    Promise.all([api<DevicesResponse>("/devices"), api<AuditEventsResponse>("/audit-events")])
      .then(([devicesResponse, auditResponse]) => {
        if (!cancelled) {
          setDevices(devicesResponse.devices);
          setAuditEvents(auditResponse.audit_events);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : "Não foi possível carregar o painel.");
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, []);

  const onlineCount = devices.filter((device) => device.status === "online").length;
  const pendingCount = devices.filter((device) => device.status === "pending").length;

  return (
    <div className="space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Visão geral</p>
        <h1 className="mt-3 text-3xl font-semibold">Bem-vindo, {user.display_name}</h1>
        <p className="mt-2 text-slate-400">A base do console está operacional. O cadastro de agentes será implementado no próximo marco.</p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">Carregando dados do servidor...</Alert> : null}

      <div className="grid gap-4 md:grid-cols-3">
        <Card className="p-5">
          <div className="text-sm text-slate-400">Dispositivos cadastrados</div>
          <div className="mt-2 text-3xl font-semibold">{devices.length}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Online</div>
          <div className="mt-2 text-3xl font-semibold text-emerald-300">{onlineCount}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Pendentes</div>
          <div className="mt-2 text-3xl font-semibold text-amber-300">{pendingCount}</div>
        </Card>
      </div>

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-6 py-4">
          <h2 className="text-lg font-semibold">Dispositivos</h2>
          <p className="mt-1 text-sm text-slate-400">Nenhum agente foi cadastrado ainda. Enrollment e conexão WSS entram no próximo marco.</p>
        </div>
        {devices.length === 0 ? (
          <div className="px-6 py-10 text-center text-slate-400">Nenhum dispositivo cadastrado.</div>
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
