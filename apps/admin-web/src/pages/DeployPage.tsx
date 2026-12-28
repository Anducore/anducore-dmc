import { useEffect, useRef, useState } from "react";
import { api } from "../lib/api";
import AgentDownloadsPanel from "../components/AgentDownloadsPanel";
import { usePreferences } from "../lib/preferences";
import { formatTimestamp } from "../lib/format";
import type {
  RemoteDeployment,
  RemoteDeploymentCapabilities,
  RemoteDeploymentDetailResponse,
  RemoteDeploymentsResponse,
  RemoteDeploymentTarget,
} from "../types";
import { Alert, Button, ConfirmDialog, DataTable, EmptyState, PageHeader, Panel, PrimaryButton, SelectField, StatusBadge, TableHead, TableRow, Td, TextField, Th } from "../components/ui";

interface TargetRow {
  key: number;
  host: string;
  os_type: "windows" | "linux";
  port: string;
  ssh_host_key_sha256: string;
  ssh_host_key_type: string;
  scan_error: string;
}

let nextRowKey = 1;

function newRow(osType: "windows" | "linux" = "windows"): TargetRow {
  return { key: nextRowKey++, host: "", os_type: osType, port: "", ssh_host_key_sha256: "", ssh_host_key_type: "", scan_error: "" };
}

function targetStatusBadge(target: RemoteDeploymentTarget, t: (message: string) => string) {
  switch (target.status) {
    case "succeeded":
      return <StatusBadge tone="success">{t("Concluído")}</StatusBadge>;
    case "failed":
      return <StatusBadge tone="error">{t("Falhou")}</StatusBadge>;
    case "interrupted":
      return <StatusBadge tone="warning">{t("Interrompido")}</StatusBadge>;
    case "canceled":
      return <StatusBadge tone="warning">{t("Cancelado")}</StatusBadge>;
    case "running":
      return <StatusBadge tone="info">{stageLabel(target.stage, t)}</StatusBadge>;
    default:
      return <StatusBadge tone="neutral">{t("Aguardando")}</StatusBadge>;
  }
}

function stageLabel(stage: string, t: (message: string) => string) {
  switch (stage) {
    case "connecting":
      return t("Conectando");
    case "copying":
      return t("Copiando pacote");
    case "installing":
      return t("Instalando");
    case "verifying":
      return t("Verificando");
    default:
      return t("Em andamento");
  }
}

function deploymentStatusBadge(deployment: RemoteDeployment, t: (message: string) => string) {
  switch (deployment.status) {
    case "succeeded":
      return <StatusBadge tone="success">{t("Concluído")}</StatusBadge>;
    case "partial":
      return <StatusBadge tone="warning">{t("Parcial")}</StatusBadge>;
    case "failed":
      return <StatusBadge tone="error">{t("Falhou")}</StatusBadge>;
    case "interrupted":
      return <StatusBadge tone="warning">{t("Interrompido")}</StatusBadge>;
    case "canceled":
      return <StatusBadge tone="warning">{t("Cancelado")}</StatusBadge>;
    case "running":
      return <StatusBadge tone="info">{t("Em andamento")}</StatusBadge>;
    default:
      return <StatusBadge tone="neutral">{t("Aguardando")}</StatusBadge>;
  }
}

function DeploymentDetail({ deploymentId, onFinished, onRetried }: { deploymentId: string; onFinished?: () => void; onRetried?: (newDeploymentId: string) => void }) {
  const { t } = usePreferences();
  const [detail, setDetail] = useState<RemoteDeploymentDetailResponse | null>(null);
  const [error, setError] = useState("");
  const [confirmingCancel, setConfirmingCancel] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [confirmingRetry, setConfirmingRetry] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const [retryError, setRetryError] = useState("");
  const [confirmingResume, setConfirmingResume] = useState(false);
  const [resuming, setResuming] = useState(false);
  const [resumeError, setResumeError] = useState("");
  const [refreshNonce, setRefreshNonce] = useState(0);
  const [retryWinPassword, setRetryWinPassword] = useState("");
  const [retryLinPassword, setRetryLinPassword] = useState("");
  const [retryLinPrivateKey, setRetryLinPrivateKey] = useState("");
  const [retryLinPassphrase, setRetryLinPassphrase] = useState("");
  const finishedRef = useRef(false);

  useEffect(() => {
    finishedRef.current = false;
    let cancelled = false;
    let timer: number | undefined;
    async function poll() {
      try {
        const response = await api<RemoteDeploymentDetailResponse>(`/remote-deployments/${deploymentId}`);
        if (cancelled) {
          return;
        }
        setDetail(response);
        setError("");
        const active = response.deployment.status === "pending" || response.deployment.status === "running";
        if (active) {
          timer = window.setTimeout(() => void poll(), 2000);
        } else if (!finishedRef.current) {
          finishedRef.current = true;
          onFinished?.();
        }
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a implantação."));
        }
      }
    }
    void poll();
    return () => {
      cancelled = true;
      if (timer !== undefined) {
        window.clearTimeout(timer);
      }
    };
  }, [deploymentId, refreshNonce]);

  async function cancelDeployment() {
    setCancelling(true);
    setError("");
    try {
      await api(`/remote-deployments/${deploymentId}/cancel`, { method: "POST", body: {} });
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a implantação."));
    } finally {
      setCancelling(false);
    }
  }

  async function retryDeployment() {
    setRetrying(true);
    setRetryError("");
    try {
      const response = await api<{ id: string }>(`/remote-deployments/${deploymentId}/retry`, {
        method: "POST",
        body: {
          windows_password: retryWinPassword,
          linux_password: retryLinPassword,
          linux_private_key: retryLinPrivateKey,
          linux_passphrase: retryLinPassphrase,
        },
      });
      setConfirmingRetry(false);
      setRetryWinPassword("");
      setRetryLinPassword("");
      setRetryLinPrivateKey("");
      setRetryLinPassphrase("");
      onRetried?.(response.id);
    } catch (cause) {
      setRetryError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a retentativa."));
    } finally {
      setRetrying(false);
    }
  }

  async function resumeDeployment() {
    setResuming(true);
    setResumeError("");
    try {
      await api(`/remote-deployments/${deploymentId}/resume`, {
        method: "POST",
        body: {
          windows_password: retryWinPassword,
          linux_password: retryLinPassword,
          linux_private_key: retryLinPrivateKey,
          linux_passphrase: retryLinPassphrase,
        },
      });
      setConfirmingResume(false);
      setRetryWinPassword("");
      setRetryLinPassword("");
      setRetryLinPrivateKey("");
      setRetryLinPassphrase("");
      setRefreshNonce((current) => current + 1);
    } catch (cause) {
      setResumeError(cause instanceof Error ? cause.message : t("Não foi possível retomar o lote."));
    } finally {
      setResuming(false);
    }
  }

  if (!detail) {
    if (error) {
      return <Alert variant="error">{error}</Alert>;
    }
    return <div className="text-sm text-slate-400">{t("Carregando acompanhamento...")}</div>;
  }

  const active = detail.deployment.status === "pending" || detail.deployment.status === "running";
  const interruptedTargets = detail.targets.filter((target) => target.status === "interrupted");
  const retryableTargets = detail.targets.filter((target) => target.status === "failed" || target.status === "interrupted" || target.status === "canceled");
  const credentialTargets = confirmingResume ? interruptedTargets : retryableTargets;
  const retryNeedsWindows = credentialTargets.some((target) => target.os_type === "windows");
  const retryNeedsLinuxPassword = credentialTargets.some((target) => target.os_type === "linux" && target.auth_method !== "key");
  const retryNeedsLinuxKey = credentialTargets.some((target) => target.os_type === "linux" && target.auth_method === "key");

  return (
    <div className="space-y-3">
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="flex flex-wrap items-center gap-3 text-sm">
        {deploymentStatusBadge(detail.deployment, t)}
        <span className="text-slate-400">
          {t("{succeeded} de {total} concluídos, {failed} com falha", {
            succeeded: detail.deployment.succeeded_targets,
            total: detail.deployment.total_targets,
            failed: detail.deployment.failed_targets,
          })}
        </span>
        {active ? (
          <Button type="button" variant="danger" size="sm" loading={cancelling} onClick={() => setConfirmingCancel(true)}>
            {t("Cancelar lote")}
          </Button>
        ) : null}
        {detail.deployment.status === "interrupted" && interruptedTargets.length > 0 ? (
          <Button type="button" size="sm" onClick={() => { setResumeError(""); setConfirmingResume(true); }}>
            {t("Retomar lote ({count})", { count: interruptedTargets.length })}
          </Button>
        ) : null}
        {!active && retryableTargets.length > 0 ? (
          <Button type="button" variant="secondary" size="sm" onClick={() => { setRetryError(""); setConfirmingRetry(true); }}>
            {t("Tentar novamente ({count})", { count: retryableTargets.length })}
          </Button>
        ) : null}
      </div>
      <div className="space-y-2 md:hidden">
        {detail.targets.map((target) => (
          <article key={target.id} className="rounded-md border border-slate-800 bg-slate-950/50 p-3">
            <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
              <div className="min-w-0 flex-1 basis-44">
                <h3 className="break-all text-sm font-medium text-slate-100">{target.host}:{target.port}</h3>
                <p className="mt-0.5 text-xs text-slate-500">{target.os_type === "windows" ? "Windows" : "Linux"} • {target.username}</p>
              </div>
              {targetStatusBadge(target, t)}
            </div>
            {target.detail ? <p className="mt-2 break-words text-xs leading-5 text-slate-400">{target.detail}</p> : null}
          </article>
        ))}
      </div>
      <div className="hidden md:block">
      <DataTable>
        <TableHead>
          <tr>
            <Th>{t("Dispositivo")}</Th>
            <Th>{t("Sistema")}</Th>
            <Th>{t("Usuário")}</Th>
            <Th>{t("Status")}</Th>
            <Th>{t("Detalhes")}</Th>
          </tr>
        </TableHead>
        <tbody>
          {detail.targets.map((target) => (
            <TableRow key={target.id}>
              <Td className="font-medium text-slate-100">{target.host}:{target.port}</Td>
              <Td>{target.os_type === "windows" ? "Windows" : "Linux"}</Td>
              <Td>{target.username}</Td>
              <Td>{targetStatusBadge(target, t)}</Td>
              <Td className="max-w-md"><span className="break-words text-xs text-slate-400">{target.detail || "—"}</span></Td>
            </TableRow>
          ))}
        </tbody>
      </DataTable>
      </div>
      {(detail.deployment.status === "succeeded" || detail.deployment.status === "partial") && (
        <Alert variant="info">
          {t("Os agentes instalados executam o autorregistro em segundo plano. Aprove os novos dispositivos na página Dispositivos para que passem a ser administrados.")}
        </Alert>
      )}
      {confirmingResume ? (
        <ConfirmDialog
          title={t("Retomar lote interrompido")}
          description={t("A retomada continua este mesmo lote executando somente os {count} dispositivos que estavam pendentes ou em andamento quando o servidor reiniciou. Sucessos, falhas e cancelamentos já conhecidos não são repetidos. As credenciais são efêmeras e não ficam gravadas no servidor — informe-as novamente.", { count: interruptedTargets.length })}
          confirmLabel={t("Retomar lote")}
          busy={resuming}
          onConfirm={() => void resumeDeployment()}
          onCancel={() => setConfirmingResume(false)}
        >
          <div className="space-y-3 text-left">
            {resumeError ? <Alert variant="error">{resumeError}</Alert> : null}
            {retryNeedsWindows ? (
              <TextField label={t("Senha Windows")} type="password" value={retryWinPassword} onChange={(event) => setRetryWinPassword(event.target.value)} autoComplete="new-password" />
            ) : null}
            {retryNeedsLinuxPassword ? (
              <TextField label={t("Senha SSH (Linux)")} type="password" value={retryLinPassword} onChange={(event) => setRetryLinPassword(event.target.value)} autoComplete="new-password" hint={t("Também usada no sudo quando necessário")} />
            ) : null}
            {retryNeedsLinuxKey ? (
              <>
                <div>
                  <label className="mb-1 block text-sm text-slate-300">{t("Chave privada OpenSSH/PEM (Linux)")}</label>
                  <textarea
                    className="h-24 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-slate-100"
                    value={retryLinPrivateKey}
                    onChange={(event) => setRetryLinPrivateKey(event.target.value)}
                    placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  />
                </div>
                <TextField label={t("Senha da chave (opcional)")} type="password" value={retryLinPassphrase} onChange={(event) => setRetryLinPassphrase(event.target.value)} autoComplete="new-password" />
              </>
            ) : null}
          </div>
        </ConfirmDialog>
      ) : null}
      {confirmingRetry ? (
        <ConfirmDialog
          title={t("Tentar novamente as instalações sem sucesso")}
          description={t("Um novo lote será criado somente com os {count} dispositivos que falharam, foram interrompidos ou cancelados, reutilizando endereços, portas, usuários e métodos de conexão originais. Dispositivos instalados com sucesso nunca são repetidos. As credenciais são efêmeras e não ficam gravadas no servidor — informe-as novamente.", { count: retryableTargets.length })}
          confirmLabel={t("Iniciar retentativa")}
          busy={retrying}
          onConfirm={() => void retryDeployment()}
          onCancel={() => setConfirmingRetry(false)}
        >
          <div className="space-y-3 text-left">
            {retryError ? <Alert variant="error">{retryError}</Alert> : null}
            {retryNeedsWindows ? (
              <TextField label={t("Senha Windows")} type="password" value={retryWinPassword} onChange={(event) => setRetryWinPassword(event.target.value)} autoComplete="new-password" />
            ) : null}
            {retryNeedsLinuxPassword ? (
              <TextField label={t("Senha SSH (Linux)")} type="password" value={retryLinPassword} onChange={(event) => setRetryLinPassword(event.target.value)} autoComplete="new-password" hint={t("Também usada no sudo quando necessário")} />
            ) : null}
            {retryNeedsLinuxKey ? (
              <>
                <div>
                  <label className="mb-1 block text-sm text-slate-300">{t("Chave privada OpenSSH/PEM (Linux)")}</label>
                  <textarea
                    className="h-24 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-slate-100"
                    value={retryLinPrivateKey}
                    onChange={(event) => setRetryLinPrivateKey(event.target.value)}
                    placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  />
                </div>
                <TextField label={t("Senha da chave (opcional)")} type="password" value={retryLinPassphrase} onChange={(event) => setRetryLinPassphrase(event.target.value)} autoComplete="new-password" />
              </>
            ) : null}
          </div>
        </ConfirmDialog>
      ) : null}
      {confirmingCancel ? (
        <ConfirmDialog
          title={t("Cancelar lote de implantação")}
          description={t("Cancelar a implantação remota em andamento? Dispositivos ainda não iniciados não serão instalados. Se algum instalador já estiver em execução no destino, ele poderá concluir mesmo assim — o estado desses dispositivos ficará incerto e poderá exigir verificação manual.")}
          confirmLabel={t("Cancelar lote")}
          destructive
          busy={cancelling}
          onConfirm={() => {
            setConfirmingCancel(false);
            void cancelDeployment();
          }}
          onCancel={() => setConfirmingCancel(false)}
        />
      ) : null}
    </div>
  );
}

export default function DeployPage() {
  const { t } = usePreferences();
  const [capabilities, setCapabilities] = useState<RemoteDeploymentCapabilities | null>(null);
  const [deployments, setDeployments] = useState<RemoteDeployment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const [label, setLabel] = useState("");
  const [serverUrl, setServerUrl] = useState(() => window.location.origin);
  const [allowInsecure, setAllowInsecure] = useState(() => window.location.protocol === "http:");
  const [rows, setRows] = useState<TargetRow[]>([newRow()]);

  const [winProtocol, setWinProtocol] = useState("winrm");
  const [winUsername, setWinUsername] = useState("");
  const [winPassword, setWinPassword] = useState("");
  const [winAuthMethod, setWinAuthMethod] = useState("ntlm");
  const [winUseTLS, setWinUseTLS] = useState(false);
  const [winInsecureSkipVerify, setWinInsecureSkipVerify] = useState(false);

  const [linUsername, setLinUsername] = useState("root");
  const [linAuthMethod, setLinAuthMethod] = useState("password");
  const [linPassword, setLinPassword] = useState("");
  const [linPrivateKey, setLinPrivateKey] = useState("");
  const [linPassphrase, setLinPassphrase] = useState("");

  const [submitting, setSubmitting] = useState(false);
  const [scanningHostKeyFor, setScanningHostKeyFor] = useState(0);
  const [selectedDeploymentId, setSelectedDeploymentId] = useState("");

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [capabilitiesResponse, deploymentsResponse] = await Promise.all([
        api<RemoteDeploymentCapabilities>("/remote-deployments/capabilities"),
        api<RemoteDeploymentsResponse>("/remote-deployments"),
      ]);
      setCapabilities(capabilitiesResponse);
      setDeployments(deploymentsResponse.deployments);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os dados de implantação."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void loadData(true);
  }, []);

  const usesWindows = rows.some((row) => row.os_type === "windows" && row.host.trim() !== "");
  const usesLinux = rows.some((row) => row.os_type === "linux" && row.host.trim() !== "");

  function updateRow(key: number, patch: Partial<TargetRow>) {
    setRows((current) => current.map((row) => (row.key === key ? { ...row, ...patch } : row)));
  }

  async function scanLinuxHostKey(row: TargetRow) {
    const host = row.host.trim();
    if (!host || scanningHostKeyFor !== 0) {
      return;
    }
    setError("");
    setScanningHostKeyFor(row.key);
    updateRow(row.key, { scan_error: "" });
    try {
      const response = await api<{ fingerprint_sha256: string; key_type: string }>("/remote-deployments/ssh-host-key-scan", {
        method: "POST",
        body: { host, port: row.port.trim() === "" ? 0 : Number.parseInt(row.port, 10) },
      });
      updateRow(row.key, { ssh_host_key_sha256: response.fingerprint_sha256, ssh_host_key_type: response.key_type, scan_error: "" });
    } catch (cause) {
      updateRow(row.key, { scan_error: cause instanceof Error ? cause.message : t("Não foi possível descobrir a host key SSH.") });
    } finally {
      setScanningHostKeyFor(0);
    }
  }

  function removeRow(key: number) {
    setRows((current) => (current.length > 1 ? current.filter((row) => row.key !== key) : current));
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    const validRows = rows.filter((row) => row.host.trim() !== "");
    if (validRows.length === 0) {
      setError(t("Informe ao menos um dispositivo de destino."));
      return;
    }
    if (!/^https?:\/\//.test(serverUrl.trim())) {
      setError(t("Informe o endereço do servidor começando com http:// ou https://."));
      return;
    }
    const targets = validRows.map((row) => {
      if (row.os_type === "windows") {
        return {
          host: row.host.trim(),
          os_type: "windows",
          port: row.port.trim() === "" ? 0 : Number.parseInt(row.port, 10),
          username: winUsername.trim(),
          auth_method: winAuthMethod,
          password: winPassword,
          use_tls: winUseTLS,
          insecure_skip_verify: winInsecureSkipVerify,
          protocol: winProtocol,
        };
      }
      return {
        host: row.host.trim(),
        os_type: "linux",
        port: row.port.trim() === "" ? 0 : Number.parseInt(row.port, 10),
        username: linUsername.trim(),
        auth_method: linAuthMethod,
        password: linPassword,
        private_key: linPrivateKey,
        passphrase: linPassphrase,
        ssh_host_key_sha256: row.ssh_host_key_sha256.trim(),
      };
    });
    for (const target of targets) {
      if (!target.username) {
        setError(t("Informe o usuário das credenciais de {system}.", { system: target.os_type === "windows" ? "Windows" : "Linux" }));
        return;
      }
      if (target.os_type === "linux" && !target.ssh_host_key_sha256) {
        setError(t("Descubra e confira a host key SSH de {host} antes de implantar.", { host: target.host }));
        return;
      }
    }
    setSubmitting(true);
    try {
      const response = await api<{ id: string }>("/remote-deployments", {
        method: "POST",
        body: {
          label: label.trim(),
          server_url: serverUrl.trim(),
          allow_insecure_http: allowInsecure,
          targets,
        },
      });
      setNotice(t("Implantação iniciada. As credenciais não são armazenadas e já existem apenas durante a execução."));
      setSelectedDeploymentId(response.id);
      setWinPassword("");
      setLinPassword("");
      setLinPrivateKey("");
      setLinPassphrase("");
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a implantação remota."));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("Implantação remota de agentes")}
        description={t("Instale o agente em dispositivos Windows (WinRM) e Linux (SSH) informando hosts e credenciais com permissão de instalação. As credenciais são efêmeras: nunca são gravadas no servidor.")}
      />
      {error && <Alert variant="error">{error}</Alert>}
      {notice && <Alert variant="success">{notice}</Alert>}

      <AgentDownloadsPanel />

      {capabilities && (!capabilities.windows_msi_available || Object.keys(capabilities.linux_deb_available).length === 0) && (
        <Alert variant="info">
          {!capabilities.windows_msi_available && <div>{t("O pacote MSI do agente Windows não está disponível neste servidor; implantações Windows falharão.")}</div>}
          {Object.keys(capabilities.linux_deb_available).length === 0 && (
            <div>
              {t("Nenhum pacote DEB Linux encontrado. Copie os artefatos oficiais verificados para {path} (subpastas linux/amd64 e linux/arm64) antes de implantar em Linux.", { path: capabilities.update_root })}
            </div>
          )}
        </Alert>
      )}
      {capabilities && Object.keys(capabilities.linux_deb_available).length > 0 && (
        <div className="text-xs text-slate-500">
          {t("Pacotes Linux disponíveis: {arches}", { arches: Object.keys(capabilities.linux_deb_available).join(", ") })}
        </div>
      )}

      <Panel title={t("Novo lote de implantação")} description={t("Um lote instala o agente em todos os dispositivos listados, em paralelo. Para instalar em apenas um dispositivo, use um lote com uma única linha.")} collapsible defaultCollapsed>
        <form className="space-y-5" onSubmit={submit}>
          <div className="grid gap-4 md:grid-cols-3">
            <TextField label={t("Rótulo (opcional)")} value={label} onChange={(event) => setLabel(event.target.value)} placeholder={t("Implantação filial norte")} />
            <TextField label={t("Endereço do servidor para os agentes")} value={serverUrl} onChange={(event) => setServerUrl(event.target.value)} hint={t("Como os dispositivos de destino alcançarão este servidor DMC")} required />
            <div className="flex items-end pb-2">
              <label className="flex items-center gap-2 text-sm text-slate-300">
                <input type="checkbox" checked={allowInsecure} onChange={(event) => setAllowInsecure(event.target.checked)} className="h-4 w-4 rounded border-slate-600" />
                {t("Permitir HTTP sem TLS (apenas redes controladas)")}
              </label>
            </div>
          </div>

          <div>
            <div className="mb-2 flex items-center justify-between">
              <span className="text-sm font-medium text-slate-200">{t("Dispositivos de destino")}</span>
              <Button type="button" variant="secondary" size="sm" onClick={() => setRows((current) => [...current, newRow()])}>
                {t("Adicionar dispositivo")}
              </Button>
            </div>
            <div className="space-y-2">
              {rows.map((row) => (
                <div key={row.key} className="rounded-md border border-slate-800 p-2 sm:rounded-none sm:border-0 sm:p-0">
                  <div className="grid grid-cols-[minmax(0,1fr)_auto] gap-2 sm:flex sm:flex-wrap sm:items-center">
                    <input
                      className="w-full min-w-0 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 sm:w-64"
                      placeholder={t("nome ou IP do dispositivo")}
                      value={row.host}
                      onChange={(event) => updateRow(row.key, { host: event.target.value, ssh_host_key_sha256: "", ssh_host_key_type: "", scan_error: "" })}
                    />
                    <select
                      className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100"
                      value={row.os_type}
                      onChange={(event) => updateRow(row.key, { os_type: event.target.value as "windows" | "linux", ssh_host_key_sha256: "", ssh_host_key_type: "", scan_error: "" })}
                    >
                      <option value="windows">Windows</option>
                      <option value="linux">Linux</option>
                    </select>
                    <input
                      className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-100 sm:w-24"
                      placeholder={row.os_type === "windows" ? "5985" : "22"}
                      value={row.port}
                      onChange={(event) => updateRow(row.key, { port: event.target.value.replace(/[^0-9]/g, ""), ssh_host_key_sha256: "", ssh_host_key_type: "", scan_error: "" })}
                      title={t("Porta (vazio = padrão)")}
                    />
                    <button type="button" className="min-h-10 justify-self-end rounded px-2 text-xs text-slate-500 hover:text-slate-300 sm:min-h-0" onClick={() => removeRow(row.key)}>
                      {t("remover")}
                    </button>
                  </div>
                  {row.os_type === "linux" ? (
                    <div className="mt-2 space-y-1.5">
                      <div className="flex flex-col gap-2 lg:flex-row lg:items-center">
                        <input
                          className="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-slate-100"
                          placeholder="SHA256:..."
                          value={row.ssh_host_key_sha256}
                          onChange={(event) => updateRow(row.key, { ssh_host_key_sha256: event.target.value, scan_error: "" })}
                          title={t("Fingerprint SHA-256 da host key SSH")}
                        />
                        <Button type="button" variant="secondary" size="sm" loading={scanningHostKeyFor === row.key} disabled={scanningHostKeyFor !== 0 || row.host.trim() === ""} onClick={() => void scanLinuxHostKey(row)}>
                          {row.ssh_host_key_sha256 ? t("Redescobrir host key") : t("Descobrir host key")}
                        </Button>
                      </div>
                      {row.ssh_host_key_sha256 ? <p className="text-xs text-emerald-300">{t("Host key aprovada para este alvo ({type}). Confira o fingerprint por um canal confiável antes de implantar.", { type: row.ssh_host_key_type || "SSH" })}</p> : <p className="text-xs text-amber-300">{t("A instalação SSH exige aprovação explícita da host key; não há aceitação automática.")}</p>}
                      {row.scan_error ? <p className="text-xs text-red-300">{row.scan_error}</p> : null}
                    </div>
                  ) : null}
                </div>
              ))}
            </div>
          </div>

          {usesWindows && (
            <div className="rounded-xl border border-slate-800 p-4">
              <div className="mb-3 text-sm font-medium text-slate-200">{t("Credenciais Windows (aplicadas a todos os alvos Windows do lote)")}</div>
              <div className="grid gap-4 md:grid-cols-3">
                <SelectField label={t("Método de acesso")} value={winProtocol} onChange={(event) => setWinProtocol(event.target.value)}>
                  <option value="winrm">WinRM</option>
                  <option value="smb_rpc">{t("SMB/RPC (sem WinRM)")}</option>
                </SelectField>
                <TextField label={t("Usuário")} value={winUsername} onChange={(event) => setWinUsername(event.target.value)} placeholder="DOMINIO\Administrador" autoComplete="off" />
                <TextField label={t("Senha")} type="password" value={winPassword} onChange={(event) => setWinPassword(event.target.value)} autoComplete="new-password" />
                {winProtocol === "winrm" && (
                  <SelectField label={t("Autenticação WinRM")} value={winAuthMethod} onChange={(event) => setWinAuthMethod(event.target.value)}>
                    <option value="ntlm">NTLM</option>
                    <option value="basic">Basic</option>
                  </SelectField>
                )}
              </div>
              {winProtocol === "winrm" ? (
                <div className="mt-3 flex flex-wrap gap-5 text-sm text-slate-300">
                  <label className="flex items-center gap-2">
                    <input type="checkbox" checked={winUseTLS} onChange={(event) => setWinUseTLS(event.target.checked)} className="h-4 w-4 rounded border-slate-600" />
                    {t("Usar HTTPS (porta 5986)")}
                  </label>
                  {winUseTLS && (
                    <label className="flex items-center gap-2">
                      <input type="checkbox" checked={winInsecureSkipVerify} onChange={(event) => setWinInsecureSkipVerify(event.target.checked)} className="h-4 w-4 rounded border-slate-600" />
                      {t("Não validar certificado do destino")}
                    </label>
                  )}
                  {winAuthMethod === "basic" && !winUseTLS && (
                    <span className="text-amber-400">{t("Autenticação Basic exige HTTPS.")}</span>
                  )}
                </div>
              ) : (
                <div className="mt-3 text-xs text-slate-500">
                  {t("SMB/RPC copia o pacote pelo compartilhamento administrativo C$ (porta 445) e executa a instalação por serviço remoto criado via RPC. Exige conta de administrador local ou de domínio no destino e está disponível apenas quando o servidor DMC executa em Windows.")}
                </div>
              )}
            </div>
          )}

          {usesLinux && (
            <div className="rounded-xl border border-slate-800 p-4">
              <div className="mb-3 text-sm font-medium text-slate-200">{t("Credenciais Linux (aplicadas a todos os alvos Linux do lote)")}</div>
              <div className="grid gap-4 md:grid-cols-3">
                <TextField label={t("Usuário SSH")} value={linUsername} onChange={(event) => setLinUsername(event.target.value)} autoComplete="off" hint={t("root, ou usuário com sudo")} />
                <SelectField label={t("Autenticação SSH")} value={linAuthMethod} onChange={(event) => setLinAuthMethod(event.target.value)}>
                  <option value="password">{t("Senha")}</option>
                  <option value="key">{t("Chave privada")}</option>
                </SelectField>
                {linAuthMethod === "password" ? (
                  <TextField label={t("Senha")} type="password" value={linPassword} onChange={(event) => setLinPassword(event.target.value)} autoComplete="new-password" hint={t("Também usada no sudo quando necessário")} />
                ) : (
                  <TextField label={t("Senha da chave (opcional)")} type="password" value={linPassphrase} onChange={(event) => setLinPassphrase(event.target.value)} autoComplete="new-password" />
                )}
              </div>
              {linAuthMethod === "key" && (
                <div className="mt-3">
                  <label className="mb-1 block text-sm text-slate-300">{t("Chave privada OpenSSH/PEM")}</label>
                  <textarea
                    className="h-28 w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-xs text-slate-100"
                    value={linPrivateKey}
                    onChange={(event) => setLinPrivateKey(event.target.value)}
                    placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
                  />
                </div>
              )}
            </div>
          )}

          <div className="flex flex-col gap-3 sm:flex-row sm:items-center">
            <PrimaryButton type="submit" className="sm:w-auto" loading={submitting} disabled={submitting}>
              {t("Iniciar implantação remota")}
            </PrimaryButton>
            <span className="text-xs leading-5 text-slate-500">{t("Dispositivos instalados continuam exigindo aprovação manual antes de serem administrados.")}</span>
          </div>
        </form>
      </Panel>

      {selectedDeploymentId && (
        <Panel title={t("Acompanhamento do lote em execução")} description={t("Status e detalhes por dispositivo do lote selecionado.")} collapsible>
          <DeploymentDetail
            deploymentId={selectedDeploymentId}
            onFinished={() => void loadData(false)}
            onRetried={(newDeploymentId) => {
              setSelectedDeploymentId(newDeploymentId);
              void loadData(false);
            }}
          />
        </Panel>
      )}

      <Panel title={t("Histórico de implantações")} description={t("Lotes de instalação remota executados neste servidor.")} collapsible defaultCollapsed flush>
        {loading ? (
          <div className="p-6 text-sm text-slate-400">{t("Carregando...")}</div>
        ) : deployments.length === 0 ? (
          <EmptyState title={t("Nenhuma implantação remota executada")} description={t("Os lotes de instalação remota aparecerão aqui.")} />
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {deployments.map((deployment) => (
                <article key={deployment.id} className="space-y-3 px-4 py-3.5">
                  <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-2">
                    <div className="min-w-0 flex-1 basis-40">
                      <h3 className="truncate text-sm font-medium text-slate-100">{deployment.label || "—"}</h3>
                      <p className="mt-0.5 text-[11px] text-slate-500">{formatTimestamp(deployment.created_at)}</p>
                    </div>
                    {deploymentStatusBadge(deployment, t)}
                  </div>
                  <dl className="grid gap-1.5 text-xs">
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Resultado")}</dt>
                      <dd className="text-right text-slate-300">{t("{succeeded}/{total} concluídos", { succeeded: deployment.succeeded_targets, total: deployment.total_targets })}</dd>
                    </div>
                    <div className="grid gap-0.5">
                      <dt className="text-slate-500">{t("Servidor informado")}</dt>
                      <dd className="break-all text-slate-300">{deployment.server_url}</dd>
                    </div>
                  </dl>
                  <Button type="button" size="sm" variant="secondary" onClick={() => setSelectedDeploymentId(deployment.id)}>
                    {t("detalhes")}
                  </Button>
                </article>
              ))}
            </div>
            <div className="hidden md:block">
          <DataTable>
            <TableHead>
              <tr>
                <Th>{t("Criado em")}</Th>
                <Th>{t("Rótulo")}</Th>
                <Th>{t("Status")}</Th>
                <Th>{t("Resultado")}</Th>
                <Th>{t("Servidor informado")}</Th>
                <Th></Th>
              </tr>
            </TableHead>
            <tbody>
              {deployments.map((deployment) => (
                <TableRow key={deployment.id}>
                  <Td>{formatTimestamp(deployment.created_at)}</Td>
                  <Td className="font-medium text-slate-100">{deployment.label || "—"}</Td>
                  <Td>{deploymentStatusBadge(deployment, t)}</Td>
                  <Td>{t("{succeeded}/{total} concluídos", { succeeded: deployment.succeeded_targets, total: deployment.total_targets })}</Td>
                  <Td className="text-xs text-slate-400">{deployment.server_url}</Td>
                  <Td>
                    <button type="button" className="text-sm text-sky-400 hover:text-sky-300" onClick={() => setSelectedDeploymentId(deployment.id)}>
                      {t("detalhes")}
                    </button>
                  </Td>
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
