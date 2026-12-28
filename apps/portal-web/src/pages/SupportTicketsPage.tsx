import { useCallback, useEffect, useState } from "react";
import { SupportComposer } from "../components/SupportComposer";
import { Alert, Badge, Button, Card, LoadingBlock, Panel, SelectField, TextField } from "../components/ui";
import { api, errorMessage } from "../lib/api";
import { formatUnixMillis } from "../lib/format";
import { usePortalLang } from "../lib/i18n";
import type {
  SupportTicket,
  SupportTicketCreateResponse,
  SupportTicketDetailResponse,
  SupportTicketListResponse,
  SupportTicketMessage,
  SupportTicketMessageResponse,
  SupportTicketStatus,
} from "../types";

// Área de tickets do cliente: lista os chamados da conta, abre a conversa
// completa e permite responder, anexar capturas de tela e encerrar. As
// notas internas da equipe nunca chegam a esta API.

export function ticketStatusLabel(status: SupportTicketStatus, t: (m: string) => string): string {
  switch (status) {
    case "open":
      return t("Aberto");
    case "in_progress":
      return t("Em análise");
    case "waiting_customer":
      return t("Aguardando você");
    case "waiting_support":
      return t("Aguardando suporte");
    case "resolved":
      return t("Resolvido");
    case "closed":
      return t("Encerrado");
  }
}

export function ticketStatusTone(status: SupportTicketStatus): "success" | "warning" | "danger" | "neutral" | "info" {
  switch (status) {
    case "waiting_support":
      return "info";
    case "waiting_customer":
      return "warning";
    case "in_progress":
      return "info";
    case "resolved":
      return "success";
    case "closed":
      return "neutral";
    default:
      return "warning";
  }
}

export function ticketTypeLabel(type: string, t: (m: string) => string): string {
  switch (type) {
    case "feature":
      return t("Feature Request");
    case "beta-license":
      return t("Chave beta");
    default:
      return t("Bug Report");
  }
}

type NewTicketType = "bug" | "feature" | "beta-license";

function NewTicketForm({ onCreated, onCancel }: { onCreated: (ticket: SupportTicket) => void; onCancel: () => void }) {
  const { t, lang } = usePortalLang();
  const [type, setType] = useState<NewTicketType>("bug");
  const [summary, setSummary] = useState("");
  const [message, setMessage] = useState("");
  const [attachments, setAttachments] = useState<string[]>([]);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState("");

  async function submit(text: string, attachmentIDs: string[]): Promise<boolean> {
    setSending(true);
    setError("");
    try {
      const response = await api<SupportTicketCreateResponse>("/support/tickets", {
        method: "POST",
        body: { type, summary: summary.trim(), message: text, locale: lang, attachment_ids: attachmentIDs },
      });
      onCreated(response.ticket);
      return true;
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível abrir o chamado agora.")));
      return false;
    } finally {
      setSending(false);
    }
  }

  // O composer devolve (body, ids) — a mensagem inicial usa o mesmo canal de
  // anexos das respostas; o resumo fica no campo próprio.
  return (
    <Card className="mb-5 p-5">
      <h3 className="text-base font-semibold text-slate-100">{t("Novo chamado de suporte")}</h3>
      <p className="mt-1 text-sm leading-6 text-slate-400">
        {t("O chamado fica registrado no portal — você acompanha a conversa aqui e recebe avisos por e-mail a cada resposta da equipe.")}
      </p>
      <div className="mt-4 grid gap-4">
        <div className="grid gap-3 sm:grid-cols-[14rem_minmax(0,1fr)]">
          <SelectField label={t("Tipo")} value={type} onChange={(event) => setType(event.target.value as NewTicketType)}>
            <option value="bug">Bug Report</option>
            <option value="feature">Feature Request</option>
            <option value="beta-license">{t("Chave beta (avaliação)")}</option>
          </SelectField>
          <TextField label={t("Resumo")} required maxLength={160} value={summary} onChange={(event) => setSummary(event.target.value)} placeholder={t("Ex.: Falha ao atualizar agente Windows para a versão mais recente")} />
        </div>
        {error !== "" ? <Alert variant="error">{error}</Alert> : null}
        <SupportComposer
          sending={sending}
          placeholder={t("Descreva o problema, pedido ou contexto. Você pode colar uma captura de tela. Não inclua senhas, códigos TOTP, chaves privadas ou códigos de ativação.")}
          submitLabel={t("Abrir chamado")}
          onSubmit={async (text, ids) => {
            if (summary.trim().length < 5) {
              setError(t("Informe um resumo com pelo menos 5 caracteres."));
              return false;
            }
            setAttachments(ids);
            return submit(text, ids);
          }}
        />
        <div className="flex justify-end">
          <Button size="sm" variant="ghost" type="button" onClick={onCancel}>{t("Cancelar")}</Button>
        </div>
      </div>
    </Card>
  );
}

function MessageBubble({ message, ticketID }: { message: SupportTicketMessage; ticketID: string }) {
  const { t } = usePortalLang();
  const isCustomer = message.author_kind === "customer";
  const isSystem = message.author_kind === "system";
  if (isSystem) {
    return (
      <div className="py-1 text-center text-xs italic text-slate-500">
        {message.body} — {formatUnixMillis(message.created_at)}
      </div>
    );
  }
  return (
    <article className={`max-w-[85%] rounded-2xl border px-4 py-3 ${isCustomer ? "ml-auto border-cyan-500/30 bg-cyan-500/10" : "mr-auto border-slate-700 bg-slate-900/70"}`}>
      <header className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
        <span className={`font-semibold ${isCustomer ? "text-cyan-200" : "text-slate-200"}`}>
          {isCustomer ? t("Você") : (message.author_name ?? t("Equipe Anducore"))}
        </span>
        <span>·</span>
        <span>{formatUnixMillis(message.created_at)}</span>
      </header>
      <p className="mt-2 whitespace-pre-wrap text-sm leading-6 text-slate-100">{message.body}</p>
      {message.attachments && message.attachments.length > 0 ? (
        <div className="mt-3 flex flex-wrap gap-2">
          {message.attachments.map((attachment) => (
            <a key={attachment.id} href={attachment.url} target="_blank" rel="noreferrer" className="block overflow-hidden rounded-lg border border-slate-700 transition hover:border-cyan-400/60">
              <img src={attachment.url} alt={attachment.file_name ?? t("captura de tela anexada")} className="max-h-40 w-auto object-cover" loading="lazy" />
            </a>
          ))}
        </div>
      ) : null}
    </article>
  );
}

function TicketDetail({ ticketID, onBack }: { ticketID: string; onBack: () => void }) {
  const { t } = usePortalLang();
  const [detail, setDetail] = useState<SupportTicketDetailResponse | null>(null);
  const [error, setError] = useState("");
  const [sending, setSending] = useState(false);
  const [closing, setClosing] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      setDetail(await api<SupportTicketDetailResponse>(`/support/tickets/${encodeURIComponent(ticketID)}`));
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar o chamado.")));
    }
  }, [ticketID, t]);

  useEffect(() => {
    void load();
  }, [load]);

  async function sendReply(body: string, attachmentIDs: string[]): Promise<boolean> {
    setSending(true);
    try {
      await api<SupportTicketMessageResponse>(`/support/tickets/${encodeURIComponent(ticketID)}/messages`, {
        method: "POST",
        body: { body, attachment_ids: attachmentIDs },
      });
      await load();
      return true;
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível enviar a resposta.")));
      return false;
    } finally {
      setSending(false);
    }
  }

  async function closeTicket() {
    if (!detail || closing) {
      return;
    }
    setClosing(true);
    try {
      await api(`/support/tickets/${encodeURIComponent(ticketID)}/close`, { method: "POST" });
      await load();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível encerrar o chamado.")));
    } finally {
      setClosing(false);
    }
  }

  if (!detail && error === "") {
    return <LoadingBlock message={t("Carregando chamado...")} />;
  }

  const ticket = detail?.ticket;
  return (
    <div className="space-y-5">
      <button type="button" onClick={onBack} className="inline-flex items-center gap-1.5 text-sm font-medium text-cyan-300 transition hover:text-cyan-200">
        {t("← Voltar para meus chamados")}
      </button>
      {error !== "" ? <Alert variant="error">{error}</Alert> : null}
      {ticket ? (
        <Panel
          title={`#${ticket.number} — ${ticket.subject}`}
          description={`${ticketTypeLabel(ticket.type, t)} · ${t("aberto em")} ${formatUnixMillis(ticket.created_at)}${ticket.closed_at ? ` · ${t("encerrado em")} ${formatUnixMillis(ticket.closed_at)}` : ""}`}
          actions={
            <>
              <Badge tone={ticketStatusTone(ticket.status)}>{ticketStatusLabel(ticket.status, t)}</Badge>
              {ticket.status !== "closed" ? (
                <Button size="sm" variant="secondary" loading={closing} onClick={() => void closeTicket()}>{t("Encerrar chamado")}</Button>
              ) : null}
            </>
          }
        >
          <div className="space-y-3">
            {detail?.messages.map((message) => <MessageBubble key={message.id} message={message} ticketID={ticketID} />)}
          </div>
          {ticket.status === "closed" ? (
            <div className="mt-5 rounded-xl border border-slate-700 bg-slate-900/60 px-4 py-3 text-sm leading-6 text-slate-400">
              {t("Este chamado está encerrado. Se o problema voltar, abra um novo chamado mencionando o número")} #{ticket.number}.
            </div>
          ) : (
            <div className="mt-5 border-t border-slate-800 pt-5">
              <SupportComposer
                sending={sending}
                placeholder={ticket.status === "resolved" ? t("Se o problema persistir, responda para reabrir o chamado...") : t("Escreva sua resposta — você pode colar uma captura de tela...")}
                submitLabel={t("Enviar resposta")}
                onSubmit={sendReply}
              />
            </div>
          )}
        </Panel>
      ) : null}
    </div>
  );
}

export default function SupportTicketsPage({ ticketID }: { ticketID?: string }) {
  const { t } = usePortalLang();
  const [tickets, setTickets] = useState<SupportTicket[] | null>(null);
  const [error, setError] = useState("");
  const [showNew, setShowNew] = useState(false);

  const load = useCallback(async () => {
    setError("");
    try {
      const response = await api<SupportTicketListResponse>("/support/tickets");
      setTickets(response.tickets);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar seus chamados.")));
    }
  }, [t]);

  useEffect(() => {
    if (!ticketID) {
      void load();
    }
  }, [load, ticketID]);

  if (ticketID) {
    return <TicketDetail ticketID={ticketID} onBack={() => { window.location.hash = "#/conta/suporte"; }} />;
  }

  return (
    <div className="space-y-5">
      {showNew ? (
        <NewTicketForm
          onCancel={() => setShowNew(false)}
          onCreated={(ticket) => {
            setShowNew(false);
            window.location.hash = `#/conta/suporte/${encodeURIComponent(ticket.id)}`;
          }}
        />
      ) : null}
      {error !== "" ? <Alert variant="error">{error}</Alert> : null}
      <Panel
        title={t("Meus chamados")}
        description={t("Acompanhe o andamento e responda às solicitações de suporte da sua conta. Respostas da equipe também chegam por e-mail.")}
        actions={!showNew ? <Button size="sm" onClick={() => setShowNew(true)}>{t("Novo chamado")}</Button> : undefined}
      >
        {tickets === null ? (
          <LoadingBlock message={t("Carregando chamados...")} />
        ) : tickets.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm leading-6 text-slate-400">
            {t("Nenhum chamado aberto ainda. Use o botão Novo chamado para falar com a equipe Anducore.")}
          </div>
        ) : (
          <div className="space-y-3">
            {tickets.map((ticket) => (
              <a
                key={ticket.id}
                href={`#/conta/suporte/${encodeURIComponent(ticket.id)}`}
                className="block rounded-xl border border-slate-800 bg-slate-950/55 px-4 py-3.5 transition hover:border-cyan-500/40 hover:bg-slate-900/70"
              >
                <div className="flex flex-wrap items-center gap-2.5">
                  <span className="font-mono text-sm font-semibold text-cyan-200">#{ticket.number}</span>
                  <span className="font-medium text-slate-100">{ticket.subject}</span>
                  <Badge tone={ticketStatusTone(ticket.status)}>{ticketStatusLabel(ticket.status, t)}</Badge>
                  <Badge tone="neutral">{ticketTypeLabel(ticket.type, t)}</Badge>
                </div>
                <div className="mt-1.5 text-xs text-slate-500">
                  {t("última atividade em")} {formatUnixMillis(ticket.last_activity_at)}
                  {ticket.closed_at ? ` · ${t("encerrado em")} ${formatUnixMillis(ticket.closed_at)}` : ""}
                </div>
              </a>
            ))}
          </div>
        )}
      </Panel>
    </div>
  );
}
