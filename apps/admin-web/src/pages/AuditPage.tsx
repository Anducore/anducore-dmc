import { useEffect, useState } from "react";
import { Alert, DataTable, EmptyState, PageHeader, Panel, TableHead, TableRow, Td, Th } from "../components/ui";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { AuditEvent, AuditEventsResponse } from "../types";

function targetLabel(event: AuditEvent) {
  return event.target_type ? `${event.target_type}:${event.target_id ?? ""}` : "—";
}

export default function AuditPage() {
  const { t } = usePreferences();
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
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a auditoria."));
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
    <div className="space-y-5">
      <PageHeader
        title={t("Auditoria")}
        description={t("Consulte os eventos administrativos mais recentes registrados pelo servidor. A lista é atualizada automaticamente.")}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando eventos de auditoria...")}</Alert> : null}

      <Panel title={t("Eventos recentes")} description={t("Exibindo até 200 eventos mais recentes.")} flush>
        {auditEvents.length === 0 && !loading ? (
          <EmptyState title={t("Nenhum evento registrado.")} />
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {auditEvents.map((event) => (
                <article key={event.id} className="space-y-2.5 px-4 py-3.5">
                  <div>
                    <div className="text-[11px] text-slate-500">{formatTimestamp(event.created_at)}</div>
                    <code className="mt-1.5 inline-block break-all rounded border border-slate-800 bg-slate-950 px-1.5 py-0.5 font-mono text-xs text-cyan-200">{event.action}</code>
                  </div>
                  <dl className="grid gap-1.5 text-xs">
                    <div className="grid gap-0.5">
                      <dt className="text-slate-500">{t("Ator")}</dt>
                      <dd className="break-all font-mono text-slate-300">{event.actor_user_id ?? "—"}</dd>
                    </div>
                    <div className="grid gap-0.5">
                      <dt className="text-slate-500">{t("Alvo")}</dt>
                      <dd className="break-all font-mono text-slate-300">{targetLabel(event)}</dd>
                    </div>
                  </dl>
                </article>
              ))}
            </div>
            <div className="hidden md:block">
              <DataTable minWidth="44rem">
                <TableHead>
                  <tr>
                    <Th>{t("Data/hora")}</Th>
                    <Th>{t("Ação")}</Th>
                    <Th>{t("Ator")}</Th>
                    <Th>{t("Alvo")}</Th>
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800">
                  {auditEvents.map((event) => (
                    <TableRow key={event.id}>
                      <Td className="whitespace-nowrap text-xs text-slate-400">{formatTimestamp(event.created_at)}</Td>
                      <Td><code className="rounded border border-slate-800 bg-slate-950 px-1.5 py-0.5 font-mono text-xs text-cyan-200">{event.action}</code></Td>
                      <Td className="font-mono text-xs text-slate-300">{event.actor_user_id ?? "—"}</Td>
                      <Td className="font-mono text-xs text-slate-300">{targetLabel(event)}</Td>
                    </TableRow>
                  ))}
                </tbody>
              </DataTable>
            </div>
          </>
        )}
      </Panel>
    </div>
  );
}
