import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatUnixMillis } from "../lib/format";
import type {
  AdminSupportTicketStatsResponse,
  SupportTicket,
  SupportTicketDetailResponse,
  SupportTicketListResponse,
  SupportTicketMessage,
  SupportTicketMessageResponse,
  SupportTicketStatus,
} from "../types";
import { SupportComposer } from "./SupportComposer";
import { Alert, Badge, Button, Card, LoadingBlock, Panel, SelectField, TextField } from "./ui";

// Painel interno de tickets de suporte: fila priorizada com filtros, conversa
// completa (incluindo notas internas, que nunca vão ao cliente), triagem de
// status/prioridade/responsável e estatísticas da operação. Operações de
// escrita exigem papel operator (canOperate).

const ticketStatuses: SupportTicketStatus[] = ["open", "in_progress", "waiting_customer", "waiting_support", "resolved", "closed"];

function adminStatusLabel(status: string): string {
  switch (status) {
    case "open":
      return "Aberto";
    case "in_progress":
      return "Em análise";
    case "waiting_customer":
      return "Aguardando cliente";
    case "waiting_support":
      return "Aguardando resposta";
    case "resolved":
      return "Resolvido";
    case "closed":
      return "Encerrado";
    default:
      return status;
  }
}

function adminStatusTone(status: string): "success" | "warning" | "danger" | "neutral" | "info" {
  switch (status) {
    case "open":
    case "waiting_support":
      return "warning";
    case "in_progress":
    case "waiting_customer":
      return "info";
    case "resolved":
      return "success";
    default:
      return "neutral";
  }
}

function priorityLabel(priority?: number): string {
  if (!priority) {
    return "—";
  }
  return `P${priority}`;
}

function priorityHint(priority?: number): string {
  switch (priority) {
    case 1:
      return "Falha sem contorno que impede operação em processo crítico";
    case 2:
      return "Falha sem contorno que impede operação em processo não crítico";
    case 3:
      return "Falha sem contorno que não impede operação";
    case 4:
      return "Falha com contorno";
    case 5:
      return "Melhoria / crítica / sugestão";
    default:
      return "";
  }
}

function priorityTone(priority?: number): "success" | "warning" | "danger" | "neutral" | "info" {
  switch (priority) {
    case 1:
    case 2:
      return "danger";
    case 3:
    case 4:
      return "warning";
    default:
      return "neutral";
  }
}

function ticketTypeLabel(type: string): string {
  switch (type) {
    case "feature":
      return "Feature Request";
    case "beta-license":
      return "Chave beta";
    default:
      return "Bug Report";
  }
}

function formatDurationMs(ms: number): string {
  if (ms <= 0) {
    return "—";
  }
  const minutes = Math.round(ms / 60000);
  if (minutes < 60) {
    return `${minutes} min`;
  }
  const hours = minutes / 60;
  if (hours < 24) {
    return `${hours.toFixed(1)} h`;
  }
  return `${(hours / 24).toFixed(1)} d`;
}

function formatAgeSeconds(seconds: number): string {
  if (seconds <= 0) {
    return "—";
  }
  const hours = seconds / 3600;
  if (hours < 24) {
    return `${hours.toFixed(1)} h`;
  }
  return `${(hours / 24).toFixed(1)} d`;
}

function TicketStatsPanel({ stats }: { stats: AdminSupportTicketStatsResponse }) {
  const active = (stats.by_status["open"] ?? 0) + (stats.by_status["in_progress"] ?? 0) + (stats.by_status["waiting_customer"] ?? 0) + (stats.by_status["waiting_support"] ?? 0);
  const cards: { label: string; value: string; hint?: string }[] = [
    { label: "Chamados ativos", value: String(active), hint: `mais antigo: ${formatAgeSeconds(stats.oldest_active_seconds)}` },
    { label: "Aguardando resposta", value: String(stats.by_status["waiting_support"] ?? 0), hint: "precisam de retorno da equipe" },
    { label: "Aguardando cliente", value: String(stats.by_status["waiting_customer"] ?? 0) },
    { label: "Abertos / em análise", value: `${stats.by_status["open"] ?? 0} / ${stats.by_status["in_progress"] ?? 0}` },
    { label: "Abertos em 30d", value: String(stats.opened_30d), hint: `encerrados: ${stats.closed_30d}` },
    { label: "1ª resposta média", value: formatDurationMs(stats.avg_first_response_ms) },
  ];
  const priorities = [1, 2, 3, 4, 5].filter((p) => (stats.active_by_priority[String(p)] ?? 0) > 0);
  return (
    <Panel title="Operação de suporte" description="Visão da fila de chamados para priorizar o atendimento.">
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
        {cards.map((card) => (
          <div key={card.label} className="rounded-xl border border-slate-800 bg-slate-950/60 px-4 py-3">
            <div className="text-xs font-semibold uppercase tracking-[0.12em] text-slate-500">{card.label}</div>
            <div className="mt-1 text-2xl font-semibold text-slate-100">{card.value}</div>
            {card.hint ? <div className="mt-0.5 text-xs text-slate-500">{card.hint}</div> : null}
          </div>
        ))}
      </div>
      {priorities.length > 0 ? (
        <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-slate-400">
          <span className="font-semibold uppercase tracking-[0.12em] text-slate-500">Ativos por prioridade:</span>
          {priorities.map((p) => (
            <Badge key={p} tone={priorityTone(p)}>{`P${p}: ${stats.active_by_priority[String(p)]}`}</Badge>
          ))}
        </div>
      ) : null}
    </Panel>
  );
}

function AdminMessageBubble({ message }: { message: SupportTicketMessage }) {
  const isInternal = message.author_kind === "internal";
  const isSystem = message.author_kind === "system";
  if (isSystem) {
    return (
      <div className="py-1 text-center text-xs italic text-slate-500">
        {message.body} — {formatUnixMillis(message.created_at)}
      </div>
    );
  }
  const note = message.internal_only;
  const frame = note
    ? "border-amber-500/40 bg-amber-500/10"
    : isInternal
      ? "mr-auto border-slate-700 bg-slate-900/70"
      : "ml-auto border-cyan-500/30 bg-cyan-500/10";
  return (
    <article className={`max-w-[85%] rounded-2xl border px-4 py-3 ${frame}`}>
      <header className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
        <span className={`font-semibold ${note ? "text-amber-200" : isInternal ? "text-slate-200" : "text-cyan-200"}`}>
          {isInternal ? `${message.author_name ?? "Equipe"} (interno)` : message.author_name ?? "Cliente"}
        </span>
        {note ? <Badge tone="warning">nota interna</Badge> : null}
        <span>·</span>
        <span>{formatUnixMillis(message.created_at)}</span>
      </header>
      <p className="mt-2 whitespace-pre-wrap text-sm leading-6 text-slate-100">{message.body}</p>
      {message.attachments && message.attachments.length > 0 ? (
        <div className="mt-3 flex flex-wrap gap-2">
          {message.attachments.map((attachment) => (
            <a key={attachment.id} href={attachment.url} target="_blank" rel="noreferrer" className="block overflow-hidden rounded-lg border border-slate-700 transition hover:border-cyan-400/60">
              <img src={attachment.url} alt={attachment.file_name ?? "captura de tela anexada"} className="max-h-40 w-auto object-cover" loading="lazy" />
            </a>
          ))}
        </div>
      ) : null}
    </article>
  );
}

function AdminTicketDetail({ ticketID, currentUserID, canOperate, onBack, onOpenAccount }: { ticketID: string; currentUserID: string; canOperate: boolean; onBack: () => void; onOpenAccount?: (accountID: string) => void }) {
  const [detail, setDetail] = useState<SupportTicketDetailResponse | null>(null);
  const [error, setError] = useState("");
  const [sending, setSending] = useState(false);
  const [internalOnly, setInternalOnly] = useState(false);
  const [status, setStatus] = useState<SupportTicketStatus>("open");
  const [priority, setPriority] = useState(3);
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState("");

  const load = useCallback(async () => {
    setError("");
    try {
      const response = await api<SupportTicketDetailResponse>(`/admin/support/tickets/${encodeURIComponent(ticketID)}`);
      setDetail(response);
      setStatus(response.ticket.status);
      setPriority(response.ticket.priority ?? 3);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar o ticket."));
    }
  }, [ticketID]);

  useEffect(() => {
    void load();
  }, [load]);

  async function sendReply(body: string, attachmentIDs: string[]): Promise<boolean> {
    setSending(true);
    try {
      await api<SupportTicketMessageResponse>(`/admin/support/tickets/${encodeURIComponent(ticketID)}/messages`, {
        method: "POST",
        body: { body, internal_only: internalOnly, attachment_ids: attachmentIDs },
      });
      await load();
      return true;
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível registrar a mensagem."));
      return false;
    } finally {
      setSending(false);
    }
  }

  async function applyTriage(assignedOverride?: string) {
    if (!detail || saving) {
      return;
    }
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const body: Record<string, unknown> = {};
      if (status !== detail.ticket.status) {
        body.status = status;
      }
      if (priority !== detail.ticket.priority) {
        body.priority = priority;
      }
      if (assignedOverride !== undefined) {
        body.assigned_to = assignedOverride;
      }
      if (Object.keys(body).length === 0) {
        return;
      }
      await api(`/admin/support/tickets/${encodeURIComponent(ticketID)}`, { method: "PATCH", body });
      await load();
      setNotice("Triagem atualizada.");
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível atualizar o ticket."));
    } finally {
      setSaving(false);
    }
  }

  if (!detail && error === "") {
    return <LoadingBlock message="Carregando ticket..." />;
  }

  const ticket = detail?.ticket;
  const assigneeEmail = ticket?.assigned_to_email;
  const selfAssigned = ticket?.assigned_to === currentUserID;
  return (
    <div className="space-y-5">
      <button type="button" onClick={onBack} className="inline-flex items-center gap-1.5 text-sm font-medium text-cyan-300 transition hover:text-cyan-200">
        ← Voltar para a fila
      </button>
      {error !== "" ? <Alert variant="error">{error}</Alert> : null}
      {notice !== "" ? <Alert variant="success">{notice}</Alert> : null}
      {ticket ? (
        <Panel
          title={`#${ticket.number} — ${ticket.subject}`}
          description={`${ticketTypeLabel(ticket.type)} · aberto em ${formatUnixMillis(ticket.created_at)} · última atividade ${formatUnixMillis(ticket.last_activity_at)}`}
          actions={<Badge tone={adminStatusTone(ticket.status)}>{adminStatusLabel(ticket.status)}</Badge>}
        >
          <div className="mb-5 grid gap-3 rounded-xl border border-slate-800 bg-slate-950/55 p-4 sm:grid-cols-2 xl:grid-cols-4">
            <div>
              <div className="text-xs font-semibold uppercase tracking-[0.12em] text-slate-500">Solicitante</div>
              <div className="mt-1 text-sm text-slate-200">
                {detail?.account ? (
                  <button type="button" className="text-cyan-300 underline-offset-2 hover:underline" onClick={() => detail.account && onOpenAccount?.(detail.account.id)}>
                    {detail.account.display_name} · {detail.account.email}
                  </button>
                ) : (
                  <span>{ticket.contact_email ?? "anônimo"}{ticket.anonymized ? " (anonimizado)" : ""}</span>
                )}
              </div>
            </div>
            <SelectField label="Status" value={status} onChange={(event) => setStatus(event.target.value as SupportTicketStatus)} disabled={!canOperate}>
              {ticketStatuses.map((item) => (
                <option key={item} value={item}>{adminStatusLabel(item)}</option>
              ))}
            </SelectField>
            <SelectField label="Prioridade" value={String(priority)} onChange={(event) => setPriority(Number(event.target.value))} disabled={!canOperate} hint={priorityHint(priority)}>
              {[1, 2, 3, 4, 5].map((p) => (
                <option key={p} value={p}>P{p} — {priorityHint(p)}</option>
              ))}
            </SelectField>
            <div>
              <div className="text-xs font-semibold uppercase tracking-[0.12em] text-slate-500">Responsável</div>
              <div className="mt-1 flex flex-wrap items-center gap-2 text-sm text-slate-200">
                <span>{assigneeEmail ?? "não atribuído"}</span>
                {canOperate ? (
                  selfAssigned || !assigneeEmail ? (
                    <Button size="sm" variant="ghost" loading={saving} onClick={() => void applyTriage(assigneeEmail ? "" : currentUserID)}>
                      {selfAssigned || assigneeEmail ? "Remover responsável" : "Assumir"}
                    </Button>
                  ) : (
                    <Button size="sm" variant="ghost" loading={saving} onClick={() => void applyTriage(currentUserID)}>Assumir</Button>
                  )
                ) : null}
              </div>
            </div>
          </div>

          {canOperate ? (
            <div className="mb-5 flex justify-end">
              <Button size="sm" variant="secondary" loading={saving} disabled={status === ticket.status && priority === (ticket.priority ?? 3)} onClick={() => void applyTriage()}>
                Aplicar triagem
              </Button>
            </div>
          ) : null}

          <div className="space-y-3">
            {detail?.messages.map((message) => <AdminMessageBubble key={message.id} message={message} />)}
          </div>

          {canOperate ? (
            ticket.status === "closed" ? (
              <div className="mt-5 rounded-xl border border-slate-700 bg-slate-900/60 px-4 py-3 text-sm leading-6 text-slate-400">
                Ticket encerrado. Reabra-o pela triagem acima antes de responder ao cliente.
              </div>
            ) : (
              <div className="mt-5 border-t border-slate-800 pt-5">
                <SupportComposer
                  sending={sending}
                  placeholder={internalOnly ? "Nota técnica interna — o cliente não vê este conteúdo..." : "Resposta ao cliente — enviada por e-mail e registrada na conversa..."}
                  submitLabel={internalOnly ? "Registrar nota interna" : "Enviar resposta ao cliente"}
                  showInternalToggle
                  internalOnly={internalOnly}
                  onInternalOnlyChange={setInternalOnly}
                  onSubmit={sendReply}
                />
              </div>
            )
          ) : (
            <div className="mt-5 rounded-xl border border-slate-700 bg-slate-900/60 px-4 py-3 text-sm leading-6 text-slate-400">
              Papel de consulta: você pode visualizar a conversa, mas responder e triar exige o papel operator.
            </div>
          )}
        </Panel>
      ) : null}
    </div>
  );
}

export function AdminTicketsPanel({ canOperate, currentUserID, onOpenAccount }: { canOperate: boolean; currentUserID: string; onOpenAccount?: (accountID: string) => void }) {
  const [tickets, setTickets] = useState<SupportTicket[] | null>(null);
  const [stats, setStats] = useState<AdminSupportTicketStatsResponse | null>(null);
  const [statusFilter, setStatusFilter] = useState("open");
  const [priorityFilter, setPriorityFilter] = useState("all");
  const [query, setQuery] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [selectedID, setSelectedID] = useState("");

  const loadQueue = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const params = new URLSearchParams();
      params.set("status", statusFilter);
      if (priorityFilter !== "all") {
        params.set("priority", priorityFilter);
      }
      if (query.trim() !== "") {
        params.set("query", query.trim());
      }
      const response = await api<SupportTicketListResponse>(`/admin/support/tickets?${params.toString()}`);
      setTickets(response.tickets);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar a fila de chamados."));
    } finally {
      setLoading(false);
    }
  }, [statusFilter, priorityFilter, query]);

  const loadStats = useCallback(async () => {
    try {
      setStats(await api<AdminSupportTicketStatsResponse>("/admin/support/stats"));
    } catch {
      // estatísticas são complementares — não bloqueiam a fila
    }
  }, []);

  useEffect(() => {
    void loadQueue();
    void loadStats();
  }, [loadQueue, loadStats]);

  if (selectedID !== "") {
    return (
      <AdminTicketDetail
        ticketID={selectedID}
        currentUserID={currentUserID}
        canOperate={canOperate}
        onBack={() => {
          setSelectedID("");
          void loadQueue();
          void loadStats();
        }}
        onOpenAccount={onOpenAccount}
      />
    );
  }

  return (
    <div className="space-y-5">
      {stats ? <TicketStatsPanel stats={stats} /> : null}
      {error !== "" ? <Alert variant="error">{error}</Alert> : null}
      <Panel
        title="Fila de chamados"
        description="Tickets de suporte ordenados por prioridade e atividade. Abra um item para responder, triar e registrar notas internas."
        flush
        actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => { void loadQueue(); void loadStats(); }}>Atualizar</Button>}
      >
        <form className="grid gap-3 border-b border-slate-800 p-4 sm:grid-cols-[11rem_11rem_minmax(0,1fr)_auto] sm:items-end" onSubmit={(event) => { event.preventDefault(); void loadQueue(); }}>
          <SelectField label="Status" value={statusFilter} onChange={(event) => setStatusFilter(event.target.value)}>
            <option value="all">Todos</option>
            {ticketStatuses.map((item) => (
              <option key={item} value={item}>{adminStatusLabel(item)}</option>
            ))}
          </SelectField>
          <SelectField label="Prioridade" value={priorityFilter} onChange={(event) => setPriorityFilter(event.target.value)}>
            <option value="all">Todas</option>
            {[1, 2, 3, 4, 5].map((p) => (
              <option key={p} value={p}>P{p}</option>
            ))}
          </SelectField>
          <TextField label="Busca" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="resumo, e-mail, #número..." />
          <Button size="sm" type="submit" loading={loading}>Filtrar</Button>
        </form>
        {tickets === null ? (
          <div className="p-5"><LoadingBlock message="Carregando fila..." /></div>
        ) : tickets.length === 0 ? (
          <div className="p-5 text-sm text-slate-500">Nenhum chamado encontrado para os filtros.</div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[56rem] text-left text-sm">
              <thead>
                <tr className="border-b border-slate-800 text-xs uppercase tracking-[0.14em] text-slate-500">
                  <th className="px-5 py-3 font-medium">#</th>
                  <th className="px-4 py-3 font-medium">Chamado</th>
                  <th className="px-4 py-3 font-medium">Solicitante</th>
                  <th className="px-4 py-3 font-medium">Status</th>
                  <th className="px-4 py-3 font-medium">Prioridade</th>
                  <th className="px-4 py-3 font-medium">Responsável</th>
                  <th className="px-4 py-3 font-medium">Última atividade</th>
                </tr>
              </thead>
              <tbody>
                {tickets.map((ticket) => (
                  <tr key={ticket.id} onClick={() => setSelectedID(ticket.id)} className="cursor-pointer border-b border-slate-800/60 transition hover:bg-slate-800/30">
                    <td className="px-5 py-3 font-mono text-cyan-200">{ticket.number}</td>
                    <td className="max-w-72 truncate px-4 py-3 font-medium text-slate-100" title={ticket.subject}>{ticket.subject}</td>
                    <td className="max-w-48 truncate px-4 py-3 text-slate-300" title={ticket.account_email ?? ticket.contact_email}>{ticket.account_email ?? ticket.contact_email ?? "—"}</td>
                    <td className="px-4 py-3"><Badge tone={adminStatusTone(ticket.status)}>{adminStatusLabel(ticket.status)}</Badge></td>
                    <td className="px-4 py-3"><Badge tone={priorityTone(ticket.priority)}>{priorityLabel(ticket.priority)}</Badge></td>
                    <td className="max-w-40 truncate px-4 py-3 text-slate-400">{ticket.assigned_to_email ?? "—"}</td>
                    <td className="px-4 py-3 text-slate-400">{formatUnixMillis(ticket.last_activity_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </div>
  );
}
