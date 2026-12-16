import { useEffect, useMemo, useState, type FormEvent } from "react";
import { api } from "../../../lib/api";
import { formatTimestamp } from "../../../lib/format";
import { usePreferences } from "../../../lib/preferences";
import type { Device, LogQueriesResponse, LogQuery, LogQueryEntry, LogQueryResponse } from "../../../types";
import { versionAtLeast } from "../../RemoteOperations";
import { Alert, Button, DataTable, SelectField, StatusBadge, TableHead, TableRow, Td, TextField, Th } from "../../ui";
import { DetailBlock, EmptyDetail } from "../shared";

const severityOptions = ["critical", "error", "warning", "information", "verbose"] as const;

type SeverityOption = typeof severityOptions[number];

function severityLabel(severity: string, t: (message: string) => string) {
  switch (severity) {
    case "critical": return t("Crítico");
    case "error": return t("Erro");
    case "warning": return t("Aviso");
    case "information": return t("Informação");
    case "verbose": return t("Detalhado");
    default: return severity || "—";
  }
}

function severityTone(severity: string): "error" | "warning" | "info" | "neutral" | "success" {
  if (severity === "critical" || severity === "error") return "error";
  if (severity === "warning") return "warning";
  if (severity === "information") return "info";
  return "neutral";
}

function stateLabel(state: string, t: (message: string) => string) {
  switch (state) {
    case "running": return t("Em execução");
    case "completed": return t("Concluída");
    case "failed": return t("Falhou");
    case "unsupported": return t("Não suportado");
    default: return state;
  }
}

function stateTone(state: string): "error" | "warning" | "info" | "neutral" | "success" {
  if (state === "completed") return "success";
  if (state === "running") return "info";
  if (state === "failed") return "error";
  return "neutral";
}

function firstMessageLine(message: string) {
  const first = message.split(/\r?\n/, 1)[0]?.trim();
  return first || message;
}

function EntryDetails({ entry, t }: { entry: LogQueryEntry; t: (message: string) => string }) {
  const metadata = [
    entry.event_id ? `${t("Evento")}: ${entry.event_id}` : "",
    entry.category ? `${t("Categoria")}: ${entry.category}` : "",
    entry.computer ? `${t("Computador")}: ${entry.computer}` : "",
    entry.record_id ? `${t("Registro")}: ${entry.record_id}` : "",
    entry.process_id ? `${t("Processo")}: ${entry.process_id}` : "",
  ].filter(Boolean).join(" • ");
  return (
    <details className="mt-1.5">
      <summary className="cursor-pointer text-xs font-medium text-cyan-300 hover:text-cyan-200">{t("Detalhes")}</summary>
      <div className="mt-2 rounded-md border border-slate-800 bg-slate-950/70 p-3">
        {metadata ? <p className="mb-2 break-words text-xs text-slate-500">{metadata}</p> : null}
        <pre className="max-h-72 overflow-auto whitespace-pre-wrap break-words font-mono text-xs leading-5 text-slate-300">{entry.message}</pre>
      </div>
    </details>
  );
}

export default function LogsSection({ device }: { device: Device }) {
  const { t } = usePreferences();
  const [periodHours, setPeriodHours] = useState("24");
  const [channelsInput, setChannelsInput] = useState("");
  const [selectedSeverities, setSelectedSeverities] = useState<SeverityOption[]>([]);
  const [sourceFilter, setSourceFilter] = useState("");
  const [textFilter, setTextFilter] = useState("");
  const [maxEntries, setMaxEntries] = useState("100");
  const [query, setQuery] = useState<LogQuery | null>(null);
  const [activeQueryId, setActiveQueryId] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    setPeriodHours("24");
    setChannelsInput("");
    setSelectedSeverities([]);
    setSourceFilter("");
    setTextFilter("");
    setMaxEntries("100");
    setQuery(null);
    setActiveQueryId("");
    setBusy(false);
    setError("");
    setNotice("");
  }, [device.id]);

  useEffect(() => {
    let cancelled = false;
    async function loadLatestQuery() {
      try {
        const list = await api<LogQueriesResponse>(`/devices/${encodeURIComponent(device.id)}/log-queries`);
        const latest = list.queries?.[0];
        if (!latest || cancelled) {
          return;
        }
        const response = await api<LogQueryResponse>(`/devices/${encodeURIComponent(device.id)}/log-queries/${encodeURIComponent(latest.id)}`);
        if (cancelled) {
          return;
        }
        setQuery(response.query);
        if (response.query.state === "running") {
          setActiveQueryId(response.query.id);
        }
      } catch {
        // A ausência de consultas recentes não é um erro de interface.
      }
    }
    void loadLatestQuery();
    return () => {
      cancelled = true;
    };
  }, [device.id]);

  useEffect(() => {
    if (!activeQueryId) {
      return;
    }
    let cancelled = false;
    let timer = 0;
    async function poll() {
      try {
        const response = await api<LogQueryResponse>(`/devices/${encodeURIComponent(device.id)}/log-queries/${encodeURIComponent(activeQueryId)}`);
        if (cancelled) {
          return;
        }
        setQuery(response.query);
        if (response.query.state === "running") {
          timer = window.setTimeout(() => void poll(), 700);
        } else {
          setActiveQueryId("");
          if (response.query.state === "completed") {
            setNotice(t("Consulta de logs concluída."));
            setError("");
          } else {
            setError(response.query.error || t("A consulta de logs falhou."));
            setNotice("");
          }
        }
      } catch (cause) {
        if (!cancelled) {
          setActiveQueryId("");
          setError(cause instanceof Error ? cause.message : t("Não foi possível consultar o resultado no servidor."));
        }
      }
    }
    timer = window.setTimeout(() => void poll(), 500);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [activeQueryId, device.id, t]);

  const platformSupported = device.os_type?.toLowerCase() === "windows" || device.os_type?.toLowerCase() === "linux";
  const agentSupported = versionAtLeast(device.agent_version, 0, 2, 18);
  const canQuery = platformSupported && agentSupported && device.status === "online" && !activeQueryId;
  const entries = useMemo(() => query?.entries ?? [], [query]);
  const running = Boolean(activeQueryId) || query?.state === "running";

  let supportMessage = "";
  if (!platformSupported) {
    supportMessage = t("A consulta remota de logs está disponível apenas para agentes Windows e Linux nesta etapa.");
  } else if (!agentSupported) {
    supportMessage = t("Requer agente 0.2.18 ou superior. Atualize o agente para consultar logs remotamente.");
  } else if (device.status !== "online") {
    supportMessage = t("O dispositivo precisa estar online para executar uma nova consulta de logs.");
  }

  function toggleSeverity(severity: SeverityOption) {
    setSelectedSeverities((current) => current.includes(severity)
      ? current.filter((item) => item !== severity)
      : [...current, severity]);
  }

  async function submitQuery(event: FormEvent) {
    event.preventDefault();
    if (!canQuery || busy) {
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const until = Date.now();
      const since = until - Number(periodHours) * 60 * 60 * 1000;
      const channels = channelsInput.split(",").map((channel) => channel.trim()).filter(Boolean).slice(0, 8);
      const response = await api<LogQueryResponse>(`/devices/${encodeURIComponent(device.id)}/log-queries`, {
        method: "POST",
        body: {
          since_ms: since,
          until_ms: until,
          channels,
          severities: selectedSeverities,
          source: sourceFilter.trim(),
          text: textFilter.trim(),
          max_entries: Number(maxEntries),
        },
      });
      setQuery(response.query);
      setActiveQueryId(response.query.id);
      setNotice(t("Consulta enviada ao agente. Aguardando resultado..."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível enviar a consulta de logs."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <DetailBlock
      title={t("Logs do sistema")}
      description={t("Consulta sob demanda de eventos do Windows ou journald do Linux. O conteúdo não é persistido no banco e expira poucos minutos após a consulta.")}
    >
      <div className="mb-4">
        <Alert variant="info">{t("Logs podem conter dados sensíveis. Este recurso é restrito a administradores e cada acesso é registrado em auditoria sem armazenar o conteúdo das mensagens.")}</Alert>
      </div>
      {supportMessage ? <div className="mb-4"><Alert variant="info">{supportMessage}</Alert></div> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant={running ? "info" : "success"}>{notice}</Alert></div> : null}

      <form className="mb-5 rounded-lg border border-slate-800 bg-slate-950/45 p-3.5" onSubmit={(event) => void submitQuery(event)}>
        <div className="grid gap-3 md:grid-cols-3">
          <SelectField label={t("Período")} value={periodHours} onChange={(event) => setPeriodHours(event.target.value)} disabled={!canQuery || busy}>
            <option value="1">{t("Última hora")}</option>
            <option value="6">{t("Últimas 6 horas")}</option>
            <option value="24">{t("Últimas 24 horas")}</option>
            <option value="72">{t("Últimos 3 dias")}</option>
            <option value="168">{t("Últimos 7 dias")}</option>
          </SelectField>
          <TextField
            label={t("Canais")}
            value={channelsInput}
            onChange={(event) => setChannelsInput(event.target.value)}
            placeholder={device.os_type?.toLowerCase() === "linux" ? "journal" : "Application, System"}
            hint={t("Separe por vírgulas; vazio usa os canais padrão.")}
            disabled={!canQuery || busy}
          />
          <SelectField label={t("Máximo de entradas")} value={maxEntries} onChange={(event) => setMaxEntries(event.target.value)} disabled={!canQuery || busy}>
            <option value="25">25</option>
            <option value="50">50</option>
            <option value="100">100</option>
            <option value="200">200</option>
          </SelectField>
          <TextField label={t("Fonte contém")} value={sourceFilter} onChange={(event) => setSourceFilter(event.target.value)} maxLength={200} disabled={!canQuery || busy} />
          <TextField label={t("Texto contém")} value={textFilter} onChange={(event) => setTextFilter(event.target.value)} maxLength={300} disabled={!canQuery || busy} />
          <fieldset className="min-w-0">
            <legend className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Severidades")}</legend>
            <div className="flex min-h-10 flex-wrap items-center gap-x-3 gap-y-2 rounded-md border border-slate-700 bg-slate-950 px-3 py-2">
              {severityOptions.map((severity) => (
                <label key={severity} className="inline-flex cursor-pointer items-center gap-1.5 text-xs text-slate-300">
                  <input
                    type="checkbox"
                    className="h-3.5 w-3.5 rounded border-slate-600 bg-slate-900 accent-cyan-400"
                    checked={selectedSeverities.includes(severity)}
                    onChange={() => toggleSeverity(severity)}
                    disabled={!canQuery || busy}
                  />
                  {severityLabel(severity, t)}
                </label>
              ))}
            </div>
          </fieldset>
        </div>
        <div className="mt-3 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-xs text-slate-500">{t("No Windows, Security e canais personalizados devem ser informados explicitamente.")}</p>
          <Button type="submit" disabled={!canQuery} loading={busy || running} className="w-full sm:w-auto">
            {running ? t("Consultando...") : t("Consultar logs")}
          </Button>
        </div>
      </form>

      {query ? (
        <div className="mb-4 flex flex-wrap items-center gap-2 text-xs text-slate-400">
          <StatusBadge tone={stateTone(query.state)}>{stateLabel(query.state, t)}</StatusBadge>
          <span>{t("Criada em {time}", { time: formatTimestamp(query.created_at) })}</span>
          <span>•</span>
          <span>{t("{count} entradas retornadas", { count: entries.length })}</span>
          <span>•</span>
          <span>{t("{count} eventos examinados", { count: query.scanned_entries })}</span>
          {query.truncated ? <StatusBadge tone="warning">{t("Resultado truncado")}</StatusBadge> : null}
        </div>
      ) : null}

      {query?.warnings?.length ? (
        <div className="mb-4 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-sm text-amber-100">
          <p className="font-medium">{t("Avisos da coleta")}</p>
          <ul className="mt-1 list-disc space-y-1 pl-5 text-xs">
            {query.warnings.map((warning, index) => <li key={`${index}-${warning}`}>{warning}</li>)}
          </ul>
        </div>
      ) : null}

      {!query ? (
        <EmptyDetail>{t("Nenhuma consulta recente está disponível. Execute uma consulta para visualizar eventos sem copiá-los permanentemente para o servidor.")}</EmptyDetail>
      ) : entries.length === 0 && query.state === "completed" ? (
        <EmptyDetail>{t("Nenhum evento corresponde aos filtros no período examinado.")}</EmptyDetail>
      ) : entries.length > 0 ? (
        <div className="max-h-[34rem] overflow-y-auto">
          <DataTable minWidth="68rem">
            <TableHead>
              <tr>
                <Th>{t("Data/hora")}</Th>
                <Th>{t("Severidade")}</Th>
                <Th>{t("Canal")}</Th>
                <Th>{t("Fonte")}</Th>
                <Th>{t("Mensagem")}</Th>
              </tr>
            </TableHead>
            <tbody className="divide-y divide-slate-800">
              {entries.map((entry, index) => (
                <TableRow key={`${entry.channel}-${entry.record_id || entry.timestamp_ms}-${index}`}>
                  <Td className="whitespace-nowrap text-xs tabular-nums text-slate-400">{formatTimestamp(entry.timestamp_ms)}</Td>
                  <Td><StatusBadge tone={severityTone(entry.severity)}>{severityLabel(entry.severity, t)}</StatusBadge></Td>
                  <Td className="max-w-44 break-words text-xs text-slate-400">{entry.channel || "—"}</Td>
                  <Td className="max-w-52 break-words text-xs text-slate-300">{entry.source || "—"}</Td>
                  <Td className="max-w-xl break-words text-sm text-slate-200">
                    <span className="line-clamp-2">{firstMessageLine(entry.message)}</span>
                    <EntryDetails entry={entry} t={t} />
                  </Td>
                </TableRow>
              ))}
            </tbody>
          </DataTable>
        </div>
      ) : (
        <EmptyDetail>{t("A consulta está em execução no agente.")}</EmptyDetail>
      )}
    </DetailBlock>
  );
}
