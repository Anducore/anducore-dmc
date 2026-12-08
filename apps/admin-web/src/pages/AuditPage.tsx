import { useEffect, useState } from "react";
import { Alert, Card } from "../components/ui";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import type { AuditEvent, AuditEventsResponse } from "../types";

function targetLabel(event: AuditEvent) {
  return event.target_type ? `${event.target_type}:${event.target_id ?? ""}` : "—";
}

export default function AuditPage() {
  const [auditEvents, setAuditEvents] = useState<AuditEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;

    async function loadAuditEvents(showLoading = false) {
      if (showLoading) {
        setLoading(true);
      }
      try {
        const response = await api<AuditEventsResponse>("/audit-events?limit=200");
        if (cancelled) {
          return;
        }
        setAuditEvents(response.audit_events);
        setError("");
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : "Não foi possível carregar a auditoria.");
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }

    void loadAuditEvents(true);
    const interval = window.setInterval(() => {
      void loadAuditEvents(false);
    }, 10000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, []);

  return (
    <div className="space-y-6 sm:space-y-8">
      <div>
        <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Auditoria</p>
        <h1 className="mt-3 text-2xl font-semibold sm:text-3xl">Eventos de auditoria</h1>
        <p className="mt-2 max-w-3xl text-sm text-slate-400 sm:text-base">
          Consulte os eventos administrativos mais recentes registrados pelo servidor. A lista é atualizada automaticamente.
        </p>
      </div>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">Carregando eventos de auditoria...</Alert> : null}

      <Card className="overflow-hidden">
        <div className="border-b border-slate-800 px-4 py-4 sm:px-6">
          <h2 className="text-lg font-semibold">Eventos recentes</h2>
          <p className="mt-1 text-sm text-slate-400">Exibindo até 200 eventos mais recentes.</p>
        </div>
        {auditEvents.length === 0 && !loading ? (
          <div className="px-4 py-10 text-center text-slate-400 sm:px-6">Nenhum evento registrado.</div>
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {auditEvents.map((event) => (
                <article key={event.id} className="space-y-3 px-4 py-4">
                  <div>
                    <div className="text-xs text-slate-500">{formatTimestamp(event.created_at)}</div>
                    <code className="mt-2 inline-block break-all rounded bg-slate-950 px-2 py-1 text-sm text-cyan-200">{event.action}</code>
                  </div>
                  <dl className="grid gap-2 text-sm">
                    <div className="grid gap-1">
                      <dt className="text-slate-500">Ator</dt>
                      <dd className="break-all text-slate-300">{event.actor_user_id ?? "—"}</dd>
                    </div>
                    <div className="grid gap-1">
                      <dt className="text-slate-500">Alvo</dt>
                      <dd className="break-all text-slate-300">{targetLabel(event)}</dd>
                    </div>
                  </dl>
                </article>
              ))}
            </div>
            <div className="hidden overflow-x-auto md:block">
              <table className="w-full min-w-[44rem] text-left text-sm">
                <thead className="bg-slate-950/70 text-xs uppercase tracking-wide text-slate-400">
                  <tr>
                    <th className="px-4 py-3 sm:px-6">Data/hora</th>
                    <th className="px-4 py-3 sm:px-6">Ação</th>
                    <th className="px-4 py-3 sm:px-6">Ator</th>
                    <th className="px-4 py-3 sm:px-6">Alvo</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800">
                  {auditEvents.map((event) => (
                    <tr key={event.id}>
                      <td className="whitespace-nowrap px-4 py-4 text-slate-300 sm:px-6">{formatTimestamp(event.created_at)}</td>
                      <td className="px-4 py-4 sm:px-6"><code className="rounded bg-slate-950 px-2 py-1 text-cyan-200">{event.action}</code></td>
                      <td className="px-4 py-4 text-slate-300 sm:px-6">{event.actor_user_id ?? "—"}</td>
                      <td className="px-4 py-4 text-slate-300 sm:px-6">{targetLabel(event)}</td>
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
