import { FormEvent, useCallback, useEffect, useState } from "react";
import { AccountThemeRoot } from "../components/AccountLayout";
import { AdminTicketsPanel } from "../components/AdminTicketsPanel";
import { BrandLockup } from "../components/Brand";
import { Alert, Badge, Button, Card, LoadingBlock, Panel, SelectField, TextField } from "../components/ui";
import { api, ApiError, errorMessage } from "../lib/api";
import { formatUnixMillis, formatUsdCents, installationStatusLabel, licensePlanLabel, licenseStatusLabel, billingCycleLabel, billingOrderStatusLabel, billingSubscriptionStatusLabel, shortFingerprint } from "../lib/format";
import { MFASetupPage, MFAVerifyPage, AuthShell } from "./AuthPages";
import type {
  AdminAccountDetailResponse,
  AdminAccountSearchResponse,
  AdminAccountSummary,
  AdminAuditEvent,
  AdminAbuseSignalsResponse,
  AdminBackupStatusResponse,
  AdminInstallationDetailResponse,
  AdminMetricsResponse,
  AdminPromoKeyCreateResponse,
  AdminPromoKeyListResponse,
  AdminInstallationInfo,
  AdminInstallationSearchResponse,
  AdminSupportNote,
  AdminSupportNotesResponse,
  AdminWebhookEvent,
  AdminWebhookEventsResponse,
  InstallationActionResponse,
  InternalAdminSessionResponse,
} from "../types";

type AdminAuthState = "loading" | "anonymous" | "mfa-setup" | "mfa-verify" | "authenticated";

type SelectedDetail =
  | { kind: "account"; id: string }
  | { kind: "installation"; id: string };

function adminAuthStateForSession(session: InternalAdminSessionResponse): AdminAuthState {
  if (session.mfa_setup_required) {
    return "mfa-setup";
  }
  if (!session.mfa_verified) {
    return "mfa-verify";
  }
  return "authenticated";
}

function roleLabel(role: string) {
  return role === "operator" ? "Operador" : "Consulta";
}

function metadataText(metadata: unknown) {
  if (metadata === undefined || metadata === null) {
    return "{}";
  }
  if (typeof metadata === "string") {
    return metadata;
  }
  try {
    return JSON.stringify(metadata);
  } catch {
    return "{}";
  }
}

function AdminLoginPage({ onAuthenticated }: { onAuthenticated: (session: InternalAdminSessionResponse) => void }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [totpRequired, setTotpRequired] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const body: Record<string, string> = { email, password };
      if (totpCode.trim()) {
        body.totp_code = totpCode.trim();
      }
      const session = await api<InternalAdminSessionResponse>("/admin/auth/login", { method: "POST", body });
      onAuthenticated(session);
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === "totp_required") {
        setTotpRequired(true);
        setError("Informe o código atual do aplicativo autenticador interno.");
      } else {
        setError(errorMessage(cause, "Não foi possível entrar na administração interna."));
      }
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title="Acesso restrito" subtitle="Autenticação separada da área do cliente, com MFA obrigatório e auditoria das ações administrativas." areaLabel="Administração interna">
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      <form className="space-y-4" onSubmit={handleSubmit}>
        <TextField label="E-mail interno" type="email" autoComplete="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
        <TextField label="Senha" type="password" autoComplete="current-password" required value={password} onChange={(event) => setPassword(event.target.value)} />
        {totpRequired ? (
          <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" placeholder="000000" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
        ) : null}
        <Button className="w-full" loading={loading} type="submit">Entrar no painel interno</Button>
      </form>
      <p className="mt-5 rounded-lg border border-amber-500/25 bg-amber-500/8 px-3 py-2.5 text-xs leading-5 text-amber-100/90">
        Área exclusiva da equipe Anducore. Não use credenciais de conta comercial de cliente nesta tela.
      </p>
    </AuthShell>
  );
}

function AuditEventList({ events }: { events: AdminAuditEvent[] }) {
  if (events.length === 0) {
    return <div className="rounded-xl border border-dashed border-slate-700 px-4 py-7 text-center text-sm text-slate-400">Nenhum evento relacionado encontrado.</div>;
  }
  return (
    <div className="overflow-hidden rounded-xl border border-slate-800">
      <div className="max-h-96 overflow-y-auto">
        {events.map((event) => (
          <article key={event.id} className="border-b border-slate-800 px-4 py-3 last:border-b-0">
            <div className="flex flex-wrap items-center gap-2">
              <code className="text-sm font-semibold text-cyan-200">{event.action}</code>
              {event.actor_internal_user_id ? <Badge tone="info">ator interno</Badge> : null}
              {event.actor_account_id ? <Badge tone="neutral">conta</Badge> : null}
            </div>
            <div className="mt-1.5 grid gap-1 text-xs leading-5 text-slate-400">
              <div>{formatUnixMillis(event.created_at)}{event.ip ? ` · ${event.ip}` : ""}</div>
              {event.target_type || event.target_id ? <div>Alvo: <span className="font-mono text-slate-300">{event.target_type || "—"}/{event.target_id || "—"}</span></div> : null}
              <div className="break-all font-mono text-slate-500">{metadataText(event.metadata)}</div>
            </div>
          </article>
        ))}
      </div>
    </div>
  );
}

function InstallationSummaryCard({ installation, onOpen }: { installation: AdminInstallationInfo; onOpen: () => void }) {
  return (
    <button className="w-full rounded-xl border border-slate-800 bg-slate-950/55 p-4 text-left transition hover:border-cyan-500/40 hover:bg-slate-900/75" type="button" onClick={onOpen}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-semibold text-slate-100">{installation.name}</span>
        <Badge tone={installation.status === "active" ? "success" : "danger"}>{installationStatusLabel(installation.status)}</Badge>
        <Badge tone="info">{licensePlanLabel(installation.plan)}</Badge>
      </div>
      <div className="mt-2 grid gap-1 text-xs leading-5 text-slate-400">
        <div>ID: <span className="font-mono text-slate-300">{installation.id}</span></div>
        <div>Fingerprint: <span className="font-mono text-slate-300">{shortFingerprint(installation.fingerprint)}</span></div>
        <div>Capacidade: {installation.unlimited ? "ilimitada" : `${installation.device_limit} dispositivos`} · servidor {installation.server_version || "—"}</div>
      </div>
    </button>
  );
}

function BillingSummary({ subscriptions, orders }: { subscriptions: AdminAccountDetailResponse["subscriptions"]; orders: AdminAccountDetailResponse["orders"] }) {
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <div className="rounded-xl border border-slate-800 bg-slate-950/45 p-4">
        <h3 className="font-semibold text-slate-100">Assinaturas</h3>
        {subscriptions.length === 0 ? <div className="mt-3 text-sm text-slate-500">Nenhuma assinatura.</div> : (
          <div className="mt-3 space-y-3">
            {subscriptions.map((subscription) => (
              <div key={subscription.id} className="rounded-lg bg-slate-900/65 px-3 py-2.5 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-slate-100">{subscription.product_code}</span>
                  <Badge tone={subscription.contributes_capacity ? "success" : "neutral"}>{billingSubscriptionStatusLabel(subscription.status)}</Badge>
                </div>
                <div className="mt-1 text-xs leading-5 text-slate-400">
                  {subscription.quantity} × {subscription.unit_capacity} · {billingCycleLabel(subscription.billing_cycle)} · capacidade {subscription.capacity}
                  {subscription.current_period_end ? ` · fim do período ${formatUnixMillis(subscription.current_period_end)}` : ""}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
      <div className="rounded-xl border border-slate-800 bg-slate-950/45 p-4">
        <h3 className="font-semibold text-slate-100">Pedidos</h3>
        {orders.length === 0 ? <div className="mt-3 text-sm text-slate-500">Nenhum pedido.</div> : (
          <div className="mt-3 space-y-3">
            {orders.map((order) => (
              <div key={order.id} className="rounded-lg bg-slate-900/65 px-3 py-2.5 text-sm">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-slate-100">{order.product_code}</span>
                  <Badge tone={order.status === "paid" || order.status === "completed" ? "success" : "neutral"}>{billingOrderStatusLabel(order.status)}</Badge>
                </div>
                <div className="mt-1 text-xs leading-5 text-slate-400">
                  {formatUsdCents(order.amount_cents)} · {billingCycleLabel(order.billing_cycle)} · {formatUnixMillis(order.created_at)}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function AccountDetail({ detail, canOperate, onOpenInstallation }: { detail: AdminAccountDetailResponse; canOperate: boolean; onOpenInstallation: (id: string) => void }) {
  const account = detail.account;
  return (
    <div className="space-y-5">
      <Panel title="Conta comercial" description="Dados cadastrais, instalações, billing e eventos relevantes da conta.">
        <div className="grid gap-4 lg:grid-cols-4">
          <div className="lg:col-span-2">
            <div className="text-lg font-semibold text-slate-100">{account.display_name}</div>
            <div className="mt-1 text-sm text-cyan-200">{account.email}</div>
            <div className="mt-2 font-mono text-xs text-slate-500">{account.id}</div>
          </div>
          <div className="rounded-lg border border-slate-800 bg-slate-950/60 p-3 text-sm">
            <div className="text-xs uppercase tracking-wide text-slate-500">E-mail</div>
            <div className="mt-1">{account.email_verified ? <Badge tone="success">confirmado</Badge> : <Badge tone="warning">pendente</Badge>}</div>
          </div>
          <div className="rounded-lg border border-slate-800 bg-slate-950/60 p-3 text-sm">
            <div className="text-xs uppercase tracking-wide text-slate-500">Conta</div>
            <div className="mt-1">{account.is_active ? <Badge tone="success">ativa</Badge> : <Badge tone="danger">inativa</Badge>}</div>
          </div>
        </div>
        <div className="mt-4 text-xs text-slate-500">Criada em {formatUnixMillis(account.created_at)} · atualizada em {formatUnixMillis(account.updated_at)}</div>
      </Panel>

      <Panel title="Instalações" description="Clique em uma instalação para ver licenças, eventos e ações operacionais.">
        {detail.installations.length === 0 ? <div className="text-sm text-slate-500">Nenhuma instalação vinculada.</div> : (
          <div className="grid gap-3">
            {detail.installations.map((installation) => <InstallationSummaryCard key={installation.id} installation={installation} onOpen={() => onOpenInstallation(installation.id)} />)}
          </div>
        )}
      </Panel>

      <Panel title="Billing" description="Assinaturas e pedidos conhecidos pelo portal.">
        <BillingSummary subscriptions={detail.subscriptions} orders={detail.orders} />
      </Panel>

      <SupportNotesPanel accountID={detail.account.id} installations={detail.installations} canOperate={canOperate} />

      <Panel title="Auditoria comercial" description="Eventos mais recentes relacionados à conta e às instalações dela.">
        <AuditEventList events={detail.audit_events} />
      </Panel>
    </div>
  );
}

function RevokeInstallationForm({ installation, onCancel, onCompleted }: { installation: AdminInstallationInfo; onCancel: () => void; onCompleted: () => Promise<void> }) {
  const [confirmation, setConfirmation] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [reason, setReason] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api<InstallationActionResponse>(`/admin/installations/${installation.id}/revoke`, {
        method: "POST",
        body: { confirmation: confirmation.trim(), totp_code: totpCode.trim(), reason: reason.trim() },
      });
      await onCompleted();
      onCancel();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível revogar a instalação."));
    } finally {
      setLoading(false);
    }
  }

  return (
    <form className="space-y-4 rounded-xl border border-red-500/30 bg-red-500/8 p-4" onSubmit={handleSubmit}>
      <div>
        <div className="font-semibold text-red-100">Revogação administrativa interna</div>
        <p className="mt-1 text-sm leading-6 text-red-100/85">
          A instalação deixará de renovar licenças imediatamente. Informe um motivo objetivo; ele ficará na auditoria e será enviado ao cliente por e-mail.
        </p>
      </div>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="grid gap-4 lg:grid-cols-3">
        <TextField label="Digite REVOGAR" required value={confirmation} onChange={(event) => setConfirmation(event.target.value)} />
        <TextField label="Código MFA atual" inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
        <TextField label="Motivo obrigatório" required minLength={3} maxLength={300} value={reason} onChange={(event) => setReason(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="danger" loading={loading} type="submit">Confirmar revogação</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>Cancelar</Button>
      </div>
    </form>
  );
}

function InstallationDetail({ detail, canRevoke, onOpenAccount, onReload }: { detail: AdminInstallationDetailResponse; canRevoke: boolean; onOpenAccount: (id: string) => void; onReload: () => Promise<void> }) {
  const [showRevoke, setShowRevoke] = useState(false);
  const installation = detail.installation;
  const active = installation.status === "active" && !installation.revoked_at;
  return (
    <div className="space-y-5">
      <Panel
        title="Instalação self-hosted"
        description="Estado operacional, capacidade efetiva, licença mais recente e dados de contato do servidor."
        actions={active && canRevoke ? <Button size="sm" variant="danger" onClick={() => setShowRevoke(true)}>Revogar instalação</Button> : undefined}
      >
        <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h3 className="text-xl font-semibold text-slate-100">{installation.name}</h3>
              <Badge tone={active ? "success" : "danger"}>{installationStatusLabel(installation.status)}</Badge>
              <Badge tone="info">{licensePlanLabel(installation.plan)}</Badge>
            </div>
            <div className="mt-3 grid gap-1.5 text-sm text-slate-400">
              <div>ID: <span className="font-mono text-slate-300">{installation.id}</span></div>
              <div>Fingerprint: <span className="break-all font-mono text-slate-300">{installation.fingerprint}</span></div>
              {installation.public_url ? <div>URL informada: <span className="text-slate-300">{installation.public_url}</span></div> : null}
            </div>
          </div>
          <div className="grid gap-3 sm:grid-cols-3 lg:min-w-[32rem]">
            <div className="rounded-lg border border-slate-800 bg-slate-950/60 p-3.5">
              <div className="text-xs uppercase tracking-wide text-slate-500">Capacidade</div>
              <div className="mt-1 text-xl font-semibold text-slate-100">{installation.unlimited ? "Ilimitada" : installation.device_limit}</div>
            </div>
            <div className="rounded-lg border border-slate-800 bg-slate-950/60 p-3.5">
              <div className="text-xs uppercase tracking-wide text-slate-500">Gratuita / paga</div>
              <div className="mt-1 text-xl font-semibold text-slate-100">{installation.free_capacity} / {installation.commercial_capacity}</div>
            </div>
            <div className="rounded-lg border border-slate-800 bg-slate-950/60 p-3.5">
              <div className="text-xs uppercase tracking-wide text-slate-500">Servidor</div>
              <div className="mt-1 text-xl font-semibold text-slate-100">{installation.server_version || "—"}</div>
            </div>
          </div>
        </div>
        <div className="mt-5 grid gap-3 border-t border-slate-800 pt-4 text-sm md:grid-cols-4">
          <div><div className="text-xs uppercase tracking-wide text-slate-500">Ativada em</div><div className="mt-1 text-slate-300">{formatUnixMillis(installation.activated_at)}</div></div>
          <div><div className="text-xs uppercase tracking-wide text-slate-500">Último contato</div><div className="mt-1 text-slate-300">{formatUnixMillis(installation.last_seen_at)}</div></div>
          <div><div className="text-xs uppercase tracking-wide text-slate-500">Licença atual</div><div className="mt-1 text-slate-300">{installation.latest_license ? `versão ${installation.latest_license.license_version}` : "—"}</div></div>
          <div><div className="text-xs uppercase tracking-wide text-slate-500">Token expira</div><div className="mt-1 text-slate-300">{installation.latest_license ? formatUnixMillis(installation.latest_license.expires_at) : "—"}</div></div>
        </div>
        {active && !canRevoke ? <div className="mt-4"><Alert variant="info">Seu papel interno permite consulta, mas não revogação.</Alert></div> : null}
        {showRevoke ? <div className="mt-5"><RevokeInstallationForm installation={installation} onCancel={() => setShowRevoke(false)} onCompleted={onReload} /></div> : null}
      </Panel>

      <Panel title="Conta proprietária" description="Conta comercial à qual esta instalação está vinculada.">
        <button className="w-full rounded-xl border border-slate-800 bg-slate-950/55 p-4 text-left transition hover:border-cyan-500/40" type="button" onClick={() => onOpenAccount(detail.account.id)}>
          <div className="font-semibold text-slate-100">{detail.account.display_name}</div>
          <div className="mt-1 text-sm text-cyan-200">{detail.account.email}</div>
          <div className="mt-2 font-mono text-xs text-slate-500">{detail.account.id}</div>
        </button>
      </Panel>

      <Panel title="Histórico de licenças" description="Versões emitidas, validade técnica e estado de cada licença.">
        {detail.licenses.length === 0 ? <div className="text-sm text-slate-500">Nenhuma licença registrada.</div> : (
          <div className="overflow-x-auto rounded-xl border border-slate-800">
            <table className="min-w-full divide-y divide-slate-800 text-sm">
              <thead className="bg-slate-950/70 text-left text-xs uppercase tracking-wide text-slate-500">
                <tr><th className="px-3 py-2">Versão</th><th className="px-3 py-2">Plano</th><th className="px-3 py-2">Capacidade</th><th className="px-3 py-2">Status</th><th className="px-3 py-2">Emitida</th><th className="px-3 py-2">Expira</th></tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {detail.licenses.map((license) => (
                  <tr key={license.id}>
                    <td className="px-3 py-2 font-mono text-slate-200">{license.license_version}</td>
                    <td className="px-3 py-2">{licensePlanLabel(license.plan)}</td>
                    <td className="px-3 py-2">{license.device_limit}</td>
                    <td className="px-3 py-2"><Badge tone={license.status === "active" ? "success" : "neutral"}>{licenseStatusLabel(license.status)}</Badge></td>
                    <td className="px-3 py-2">{formatUnixMillis(license.issued_at)}</td>
                    <td className="px-3 py-2">{formatUnixMillis(license.expires_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>

      <Panel title="Billing da instalação" description="Assinaturas e pedidos vinculados especificamente a esta instalação.">
        <BillingSummary subscriptions={detail.subscriptions} orders={detail.orders} />
      </Panel>

      <Panel title="Auditoria da instalação" description="Eventos mais recentes relacionados à instalação, licenças e billing associado.">
        <AuditEventList events={detail.audit_events} />
      </Panel>
    </div>
  );
}

function formatBackupSize(bytes: number) {
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
  }
  if (bytes >= 1024) {
    return `${(bytes / 1024).toFixed(1)} KB`;
  }
  return `${bytes} B`;
}

function BackupPanel({ canOperate }: { canOperate: boolean }) {
  const [status, setStatus] = useState<AdminBackupStatusResponse | null>(null);
  const [error, setError] = useState("");
  const [running, setRunning] = useState(false);
  const [notice, setNotice] = useState("");
  const [showRunForm, setShowRunForm] = useState(false);
  const [reason, setReason] = useState("");
  const [totpCode, setTotpCode] = useState("");

  const reload = useCallback(async () => {
    try {
      setStatus(await api<AdminBackupStatusResponse>("/admin/backup/status"));
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível consultar o estado do backup."));
    }
  }, []);

  useEffect(() => {
    void reload();
  }, [reload]);

  // Enquanto houver execução manual pendente, acompanha até o serviço consumir
  // o gatilho e publicar o novo last-backup.json.
  useEffect(() => {
    if (!status?.manual_pending) {
      return undefined;
    }
    const interval = window.setInterval(() => void reload(), 10000);
    return () => window.clearInterval(interval);
  }, [status?.manual_pending, reload]);

  async function runBackup(event: FormEvent) {
    event.preventDefault();
    setRunning(true);
    setError("");
    setNotice("");
    try {
      await api("/admin/backup/run", { method: "POST", body: { reason, totp_code: totpCode } });
      setNotice("Backup manual solicitado — a execução completa inicia em instantes e segue a política diária (incluindo cópia externa).");
      setShowRunForm(false);
      setReason("");
      setTotpCode("");
      await reload();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível solicitar o backup manual."));
    } finally {
      setRunning(false);
    }
  }

  if (status && !status.configured) {
    return (
      <Panel title="Backup do portal" description="Rotina automatizada horária/diária cifrada e cópia externa do PostgreSQL.">
        <Alert variant="info">A execução manual não está configurada neste ambiente (PORTAL_BACKUP_STATUS_DIR ausente).</Alert>
      </Panel>
    );
  }

  const last = status?.last_backup;
  return (
    <Panel
      title="Backup do portal"
      description="Rotina automatizada horária/diária cifrada com cópia externa. A execução manual gera um backup completo imediato seguindo a política diária."
      actions={status?.manual_pending ? <Badge tone="warning">execução pendente</Badge> : undefined}
    >
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      {last ? (
        <dl className="grid grid-cols-1 gap-3 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-xs uppercase tracking-[0.14em] text-slate-500">Último backup</dt>
            <dd className="mt-1 text-slate-200">{last.timestamp === "-" ? "—" : last.timestamp.replace("T", " ").replace("Z", " UTC")}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-[0.14em] text-slate-500">Resultado</dt>
            <dd className="mt-1"><Badge tone={last.result === "success" ? "success" : "danger"}>{last.result === "success" ? "sucesso" : "falha"}</Badge></dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-[0.14em] text-slate-500">Arquivo</dt>
            <dd className="mt-1 break-all font-mono text-xs text-slate-300">{last.file === "-" ? "—" : `${last.file} (${formatBackupSize(last.bytes)})`}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-[0.14em] text-slate-500">Origem</dt>
            <dd className="mt-1 text-slate-200">
              {last.trigger === "manual" ? `manual${last.requested_by ? ` — ${last.requested_by}` : ""}` : "agendada"}
              {last.daily_copy === 1 ? " · cópia externa" : ""}
            </dd>
          </div>
          {last.error && last.error !== "-" ? (
            <div className="sm:col-span-2">
              <dt className="text-xs uppercase tracking-[0.14em] text-slate-500">Erro registrado</dt>
              <dd className="mt-1 break-all text-xs text-red-200">{last.error}</dd>
            </div>
          ) : null}
        </dl>
      ) : (
        <p className="text-sm text-slate-500">Nenhuma execução registrada ainda.</p>
      )}
      {showRunForm ? (
        <form className="mt-4 space-y-3 rounded-xl border border-cyan-500/25 bg-cyan-500/6 p-4" onSubmit={runBackup}>
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_10rem]">
            <TextField label="Motivo (obrigatório)" required minLength={3} maxLength={300} value={reason} onChange={(event) => setReason(event.target.value)} />
            <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" type="submit" loading={running}>Confirmar execução</Button>
            <Button size="sm" variant="ghost" type="button" onClick={() => setShowRunForm(false)}>Cancelar</Button>
          </div>
        </form>
      ) : (
        <div className="mt-4 flex items-center gap-3">
          <Button size="sm" disabled={status?.manual_pending || !canOperate} title={canOperate ? undefined : "Exige papel operator"} onClick={() => setShowRunForm(true)}>
            Executar backup completo agora
          </Button>
          <Button size="sm" variant="ghost" onClick={() => void reload()}>Atualizar estado</Button>
        </div>
      )}
    </Panel>
  );
}

const promoProductOptions = [
  { code: "device", label: "Licença individual (1 dispositivo)" },
  { code: "pack10", label: "Pacote 10 (10 dispositivos)" },
  { code: "pack50", label: "Pacote 50 (50 dispositivos)" },
  { code: "pack100", label: "Pacote 100 (100 dispositivos)" },
  { code: "unlimited", label: "Ilimitado" },
];

const promoProductNames = new Map(promoProductOptions.map((option) => [option.code, option.label]));

function promoKeyTone(status: string) {
  if (status === "active") {
    return "success" as const;
  }
  if (status === "redeemed") {
    return "info" as const;
  }
  if (status === "revoked") {
    return "danger" as const;
  }
  return "neutral" as const;
}

function promoKeyStatusLabel(status: string) {
  switch (status) {
    case "active": return "Ativa";
    case "redeemed": return "Resgatada";
    case "revoked": return "Revogada";
    default: return "Expirada";
  }
}

function PromoKeysPanel({ canOperate }: { canOperate: boolean }) {
  const [keys, setKeys] = useState<AdminPromoKeyListResponse["keys"]>([]);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");
  const [created, setCreated] = useState<AdminPromoKeyCreateResponse | null>(null);
  const [copyMessage, setCopyMessage] = useState("");
  const [showForm, setShowForm] = useState(false);
  const [productCode, setProductCode] = useState("pack10");
  const [unitQuantity, setUnitQuantity] = useState("1");
  const [grantDays, setGrantDays] = useState("90");
  const [redeemInDays, setRedeemInDays] = useState("30");
  const [count, setCount] = useState("1");
  const [label, setLabel] = useState("");
  const [reason, setReason] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [revokeTarget, setRevokeTarget] = useState<string | null>(null);
  const [revokeReason, setRevokeReason] = useState("");
  const [revokeTotp, setRevokeTotp] = useState("");
  const [revoking, setRevoking] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<AdminPromoKeyListResponse>("/admin/promo-keys");
      setKeys(response.keys);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar as chaves promocionais."));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleCreate(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    setCreated(null);
    setCopyMessage("");
    try {
      const response = await api<AdminPromoKeyCreateResponse>("/admin/promo-keys", {
        method: "POST",
        body: {
          product_code: productCode,
          unit_quantity: Number(unitQuantity),
          grant_days: Number(grantDays),
          redeem_in_days: Number(redeemInDays),
          count: Number(count),
          label,
          reason,
          totp_code: totpCode,
        },
      });
      setCreated(response);
      setTotpCode("");
      setLabel("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível criar as chaves promocionais."));
    } finally {
      setCreating(false);
    }
  }

  async function handleRevoke(event: FormEvent) {
    event.preventDefault();
    if (!revokeTarget) {
      return;
    }
    setRevoking(true);
    setError("");
    try {
      await api(`/admin/promo-keys/${revokeTarget}/revoke`, {
        method: "POST",
        body: { reason: revokeReason, totp_code: revokeTotp },
      });
      setRevokeTarget(null);
      setRevokeReason("");
      setRevokeTotp("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível revogar a chave."));
    } finally {
      setRevoking(false);
    }
  }

  async function copyCodes() {
    if (!created) {
      return;
    }
    try {
      await navigator.clipboard.writeText(created.codes.join("\n"));
      setCopyMessage("Chaves copiadas — não são exibidas novamente.");
    } catch {
      setCopyMessage("Não foi possível copiar automaticamente; selecione e copie o texto.");
    }
  }

  return (
    <Panel
      title="Concessões promocionais"
      description="Chaves de capacidade temporária resgatadas pelo cliente na conta comercial. Criação e revogação exigem papel operator, motivo e step-up MFA."
      actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>Atualizar</Button>}
    >
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}

      {created ? (
        <div className="mb-4 rounded-xl border border-emerald-500/30 bg-emerald-500/8 p-4">
          <div className="text-sm font-semibold text-emerald-100">Lote gerado — {created.codes.length} chave(s)</div>
          <p className="mt-1 text-xs leading-5 text-emerald-100/80">
            Este é o único momento em que as chaves são exibidas; o portal registra somente o hash. Entregue-as pelo canal seguro combinado com o cliente.
          </p>
          <pre className="mt-3 max-h-40 overflow-y-auto rounded-lg bg-slate-950 p-3 font-mono text-xs leading-6 text-cyan-100">{created.codes.join("\n")}</pre>
          <div className="mt-3 flex items-center gap-3">
            <Button size="sm" variant="secondary" onClick={() => void copyCodes()}>Copiar chaves</Button>
            {copyMessage ? <span className="text-xs text-slate-400">{copyMessage}</span> : null}
          </div>
        </div>
      ) : null}

      {!showForm ? (
        <Button size="sm" disabled={!canOperate} onClick={() => setShowForm(true)} title={canOperate ? undefined : "Exige papel operator"}>
          Gerar chaves promocionais
        </Button>
      ) : (
        <form className="mb-4 space-y-3 rounded-xl border border-cyan-500/25 bg-cyan-500/6 p-4" onSubmit={handleCreate}>
          <div className="grid gap-3 sm:grid-cols-2">
            <SelectField label="Tipo de capacidade" value={productCode} onChange={(event) => setProductCode(event.target.value)}>
              {promoProductOptions.map((option) => (
                <option key={option.code} value={option.code}>{option.label}</option>
              ))}
            </SelectField>
            {productCode !== "unlimited" ? (
              <TextField label="Unidades por resgate" type="number" min="1" required value={unitQuantity} onChange={(event) => setUnitQuantity(event.target.value)} />
            ) : null}
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <TextField label="Validade após resgate (dias)" type="number" min="1" max="1825" required value={grantDays} onChange={(event) => setGrantDays(event.target.value)} />
            <TextField label="Prazo para resgate (dias)" type="number" min="1" max="365" required value={redeemInDays} onChange={(event) => setRedeemInDays(event.target.value)} />
            <TextField label="Chaves no lote" type="number" min="1" max="100" required value={count} onChange={(event) => setCount(event.target.value)} />
          </div>
          <TextField label="Rótulo interno (opcional)" maxLength={120} value={label} onChange={(event) => setLabel(event.target.value)} placeholder="campanha, ticket, cliente..." />
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_10rem]">
            <TextField label="Motivo (obrigatório)" required minLength={3} maxLength={300} value={reason} onChange={(event) => setReason(event.target.value)} />
            <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" type="submit" loading={creating}>Gerar lote</Button>
            <Button size="sm" variant="ghost" type="button" onClick={() => setShowForm(false)}>Cancelar</Button>
          </div>
        </form>
      )}

      {revokeTarget ? (
        <form className="mb-4 space-y-3 rounded-xl border border-red-500/30 bg-red-500/8 p-4" onSubmit={handleRevoke}>
          <div className="text-sm font-semibold text-red-100">Revogar chave {revokeTarget}</div>
          <p className="text-xs leading-5 text-red-100/80">A revogação só é válida antes do resgate — concessões já resgatadas seguem até a expiração.</p>
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_10rem]">
            <TextField label="Motivo (obrigatório)" required minLength={3} maxLength={300} value={revokeReason} onChange={(event) => setRevokeReason(event.target.value)} />
            <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" required value={revokeTotp} onChange={(event) => setRevokeTotp(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="danger" type="submit" loading={revoking}>Confirmar revogação</Button>
            <Button size="sm" variant="ghost" type="button" onClick={() => setRevokeTarget(null)}>Voltar</Button>
          </div>
        </form>
      ) : null}

      {!loading && keys.length === 0 ? (
        <div className="mt-4 rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">Nenhuma chave promocional emitida.</div>
      ) : null}
      {keys.length > 0 ? (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[46rem] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-slate-500">
              <tr>
                <th className="pb-3 pr-4">Tipo</th>
                <th className="pb-3 pr-4">Qtd.</th>
                <th className="pb-3 pr-4">Resgatar até</th>
                <th className="pb-3 pr-4">Validade</th>
                <th className="pb-3 pr-4">Rótulo</th>
                <th className="pb-3 pr-4">Estado</th>
                <th className="pb-3">Ação</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {keys.map((key) => (
                <tr key={key.id}>
                  <td className="py-3 pr-4 text-slate-200">{promoProductNames.get(key.product_code) ?? key.product_code}</td>
                  <td className="py-3 pr-4 text-slate-300">{key.product_code === "unlimited" ? "—" : `×${key.unit_quantity}`}</td>
                  <td className="py-3 pr-4 text-slate-300">{formatUnixMillis(key.redeem_by)}</td>
                  <td className="py-3 pr-4 text-slate-300">{key.grant_days}d</td>
                  <td className="py-3 pr-4 text-slate-400">{key.label || "—"}</td>
                  <td className="py-3 pr-4"><Badge tone={promoKeyTone(key.status)}>{promoKeyStatusLabel(key.status)}</Badge></td>
                  <td className="py-3">
                    {key.status === "active" && canOperate ? (
                      <button type="button" className="text-sm font-medium text-red-300 hover:text-red-200" onClick={() => { setRevokeTarget(key.id); setRevokeReason(""); setRevokeTotp(""); }}>Revogar</button>
                    ) : <span className="text-slate-600">—</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </Panel>
  );
}

function MetricsPanel() {
  const [metrics, setMetrics] = useState<AdminMetricsResponse | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      setMetrics(await api<AdminMetricsResponse>("/admin/metrics"));
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar as métricas comerciais."));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const items = metrics ? [
    { label: "Contas", value: metrics.accounts_total, detail: `${metrics.accounts_verified} verificadas · ${metrics.accounts_new_30d} em 30d` },
    { label: "Instalações", value: metrics.installations_active, detail: `${metrics.installations_total} no total` },
    { label: "Assinaturas ativas", value: metrics.subscriptions_active, detail: `${metrics.subscriptions_past_due} past_due · ${metrics.subscriptions_canceling} cancelando` },
    { label: "MRR estimado", value: formatUsdCents(metrics.mrr_cents_estimate), detail: `${metrics.currency} · estimativa pelo catálogo interno` },
    { label: "Receita em 30d", value: formatUsdCents(metrics.revenue_completed_30d_cents), detail: `${metrics.orders_completed_30d} pedidos concluídos` },
    { label: "Outros", value: metrics.deletions_pending, detail: `exclusões na fila de retenção · ${metrics.promo_grants_active} concessões ativas · capacidade ${metrics.capacity_commercial}` },
  ] : [];

  return (
    <Panel title="Métricas comerciais" description="Agregados do portal — receita fiscal real permanece no Paddle." actions={<Button size="sm" variant="secondary" onClick={() => void load()}>Atualizar</Button>}>
      {error ? <Alert variant="error">{error}</Alert> : null}
      {metrics ? (
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {items.map((item) => (
            <div key={item.label} className="rounded-lg border border-slate-800 bg-slate-950/60 p-3.5">
              <div className="text-xs uppercase tracking-wide text-slate-500">{item.label}</div>
              <div className="mt-1 text-xl font-semibold text-slate-100">{item.value}</div>
              <div className="mt-1 text-xs leading-4 text-slate-500">{item.detail}</div>
            </div>
          ))}
        </div>
      ) : !error ? <LoadingBlock message="Carregando métricas..." /> : null}
    </Panel>
  );
}

const abuseSignalLabels: Record<string, string> = {
  past_due: "inadimplência",
  promo_redemption_burst: "rajada de resgates promocionais",
  denied_operation_burst: "rajada de operações negadas",
  multiple_revoked_installations: "múltiplas instalações revogadas",
  unusual_installation_count: "volume incomum de instalações",
};

function AbuseSignalsPanel({ onOpenAccount }: { onOpenAccount: (id: string) => void }) {
  const [data, setData] = useState<AdminAbuseSignalsResponse | null>(null);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    try {
      setData(await api<AdminAbuseSignalsResponse>("/admin/abuse-signals"));
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar os sinais de abuso."));
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <Panel title="Sinais de abuso" description="Triagem heurística para revisão humana — não bloqueia nada automaticamente." actions={<Button size="sm" variant="secondary" onClick={() => void load()}>Atualizar</Button>}>
      {error ? <Alert variant="error">{error}</Alert> : null}
      {data ? (
        data.items.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-7 text-center text-sm text-slate-400">Nenhum sinal ativo — {data.accounts_scanned} conta(s) analisadas.</div>
        ) : (
          <div className="space-y-2">
            <div className="text-xs text-slate-500">{data.accounts_flagged} de {data.accounts_scanned} conta(s) sinalizadas.</div>
            {data.items.map((item) => (
              <button key={item.account_id} className="w-full rounded-xl border border-slate-800 bg-slate-950/55 p-4 text-left transition hover:border-amber-500/40" type="button" onClick={() => onOpenAccount(item.account_id)}>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-sm font-medium text-cyan-200">{item.email ?? item.account_id}</span>
                  {item.signals.map((signal) => <Badge key={signal} tone="warning">{abuseSignalLabels[signal] ?? signal}</Badge>)}
                </div>
                <div className="mt-2 text-xs text-slate-500">
                  {item.installations_active} ativa(s) · {item.installations_revoked} revogada(s) · {item.past_due_subs} past_due · {item.promo_redemptions_30d} resgates/30d · {item.audit_denied_30d} negadas/30d
                </div>
              </button>
            ))}
          </div>
        )
      ) : !error ? <LoadingBlock message="Analisando sinais..." /> : null}
    </Panel>
  );
}

function WebhooksPanel({ canOperate }: { canOperate: boolean }) {
  const [events, setEvents] = useState<AdminWebhookEvent[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [reprocessID, setReprocessID] = useState("");
  const [reason, setReason] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [processing, setProcessing] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<AdminWebhookEventsResponse>("/admin/webhooks?unprocessed=1");
      setEvents(response.events);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar a fila de webhooks."));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleReprocess(event: FormEvent) {
    event.preventDefault();
    setProcessing(true);
    setError("");
    setNotice("");
    try {
      await api(`/admin/webhooks/${reprocessID}/reprocess`, { method: "POST", body: { reason: reason.trim(), totp_code: totpCode.trim() } });
      setNotice(`Evento ${reprocessID} reprocessado com sucesso.`);
      setReprocessID("");
      setReason("");
      setTotpCode("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, "O reprocessamento falhou."));
    } finally {
      setProcessing(false);
    }
  }

  return (
    <Panel title="Fila de webhooks" description="Eventos Paddle pendentes ou com falha de processamento. O reprocessamento é idempotente." actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>Atualizar</Button>}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      {reprocessID ? (
        <form className="mb-4 space-y-3 rounded-xl border border-cyan-500/25 bg-cyan-500/6 p-4" onSubmit={handleReprocess}>
          <div className="text-sm font-semibold text-cyan-100">Reprocessar {reprocessID}</div>
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_10rem]">
            <TextField label="Motivo (obrigatório)" required minLength={3} maxLength={300} value={reason} onChange={(event) => setReason(event.target.value)} />
            <TextField label="Código MFA" inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" type="submit" loading={processing}>Confirmar reprocessamento</Button>
            <Button size="sm" variant="ghost" type="button" onClick={() => setReprocessID("")}>Voltar</Button>
          </div>
        </form>
      ) : null}
      {!loading && events.length === 0 ? (
        <div className="rounded-xl border border-dashed border-slate-700 px-4 py-7 text-center text-sm text-slate-400">Fila vazia — nenhum evento pendente ou falho.</div>
      ) : null}
      {events.length > 0 ? (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[40rem] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-slate-500">
              <tr>
                <th className="pb-3 pr-4">Evento</th>
                <th className="pb-3 pr-4">Tipo</th>
                <th className="pb-3 pr-4">Estado</th>
                <th className="pb-3">Ação</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800">
              {events.map((event) => (
                <tr key={event.event_id}>
                  <td className="py-3 pr-4">
                    <div className="font-mono text-xs text-slate-300">{event.event_id}</div>
                    <div className="mt-1 text-xs text-slate-500">{event.occurred_at ? formatUnixMillis(event.occurred_at) : formatUnixMillis(event.created_at)}</div>
                  </td>
                  <td className="py-3 pr-4 text-slate-300">{event.event_type}</td>
                  <td className="py-3 pr-4">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={event.processing_error ? "danger" : "warning"}>{event.processing_error ? "falhou" : "pendente"}</Badge>
                      {event.processing_error ? <span className="text-xs text-red-200">{event.processing_error}</span> : null}
                    </div>
                  </td>
                  <td className="py-3">
                    {canOperate ? (
                      <button type="button" className="text-sm font-medium text-cyan-300 hover:text-cyan-200" onClick={() => { setReprocessID(event.event_id); setReason(""); setTotpCode(""); }}>Reprocessar</button>
                    ) : <span className="text-slate-600">—</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </Panel>
  );
}

function SupportNotesPanel({ accountID, installations, canOperate }: { accountID: string; installations: AdminInstallationInfo[]; canOperate: boolean }) {
  const [notes, setNotes] = useState<AdminSupportNote[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [installationID, setInstallationID] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<AdminSupportNotesResponse>(`/admin/accounts/${accountID}/notes`);
      setNotes(response.notes);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar as notas de suporte."));
    } finally {
      setLoading(false);
    }
  }, [accountID]);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleCreate(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError("");
    try {
      await api(`/admin/accounts/${accountID}/notes`, {
        method: "POST",
        body: { note: note.trim(), installation_id: installationID || undefined },
      });
      setNote("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível registrar a nota."));
    } finally {
      setSaving(false);
    }
  }

  const installationNames = new Map(installations.map((installation) => [installation.id, installation.name]));

  return (
    <Panel title="Notas de suporte" description="Histórico interno de atendimento — visível apenas à equipe, nunca ao cliente." actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>Atualizar</Button>}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {canOperate ? (
        <form className="mb-4 space-y-3" onSubmit={handleCreate}>
          <div className="grid gap-3 sm:grid-cols-[minmax(0,1fr)_16rem]">
            <TextField label="Nova nota" required maxLength={4000} value={note} onChange={(event) => setNote(event.target.value)} placeholder="resumo do atendimento, combinação, contexto..." />
            <SelectField label="Instalação (opcional)" value={installationID} onChange={(event) => setInstallationID(event.target.value)}>
              <option value="">nenhuma</option>
              {installations.map((installation) => <option key={installation.id} value={installation.id}>{installation.name}</option>)}
            </SelectField>
          </div>
          <Button size="sm" type="submit" loading={saving} disabled={note.trim() === ""}>Registrar nota</Button>
        </form>
      ) : null}
      {!loading && notes.length === 0 ? (
        <div className="rounded-xl border border-dashed border-slate-700 px-4 py-7 text-center text-sm text-slate-400">Nenhuma nota registrada para esta conta.</div>
      ) : null}
      {notes.length > 0 ? (
        <div className="space-y-3">
          {notes.map((item) => (
            <article key={item.id} className="rounded-xl border border-slate-800 bg-slate-950/55 px-4 py-3">
              <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
                <span className="text-cyan-200">{item.author_email ?? item.internal_user_id}</span>
                <span>·</span>
                <span>{formatUnixMillis(item.created_at)}</span>
                {item.installation_id ? <><span>·</span><span className="text-slate-400">{installationNames.get(item.installation_id) ?? item.installation_id}</span></> : null}
              </div>
              <p className="mt-2 whitespace-pre-wrap text-sm leading-6 text-slate-200">{item.note}</p>
            </article>
          ))}
        </div>
      ) : null}
    </Panel>
  );
}

type AdminView = "overview" | "tickets" | "accounts" | "installations" | "promo" | "backup";

const adminNavItems: { key: AdminView; label: string; description: string }[] = [
  { key: "overview", label: "Visão geral", description: "Métricas, sinais de abuso e webhooks" },
  { key: "tickets", label: "Suporte", description: "Fila de chamados e notas internas" },
  { key: "accounts", label: "Contas", description: "Clientes e licenças" },
  { key: "installations", label: "Instalações", description: "Servidores ativados" },
  { key: "promo", label: "Chaves promocionais", description: "Lotes e resgates" },
  { key: "backup", label: "Backup", description: "Rotinas e restauração" },
];

function AdminDashboard({ session, onLogout }: { session: InternalAdminSessionResponse; onLogout: () => void }) {
  const [view, setView] = useState<AdminView>("overview");
  const [accountQuery, setAccountQuery] = useState("");
  const [installationQuery, setInstallationQuery] = useState("");
  const [installationStatus, setInstallationStatus] = useState("all");
  const [accountsActiveOnly, setAccountsActiveOnly] = useState(false);
  const [accounts, setAccounts] = useState<AdminAccountSummary[] | null>(null);
  const [installations, setInstallations] = useState<AdminInstallationInfo[] | null>(null);
  const [searching, setSearching] = useState(false);
  const [error, setError] = useState("");
  const [selected, setSelected] = useState<SelectedDetail | null>(null);
  const [accountDetail, setAccountDetail] = useState<AdminAccountDetailResponse | null>(null);
  const [installationDetail, setInstallationDetail] = useState<AdminInstallationDetailResponse | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const searchAccounts = useCallback(async (term = accountQuery) => {
    setSearching(true);
    setError("");
    try {
      const encoded = encodeURIComponent(term.trim());
      const activeParam = accountsActiveOnly ? "&active=1" : "";
      const response = await api<AdminAccountSearchResponse>(`/admin/accounts?query=${encoded}${activeParam}`);
      setAccounts(response.accounts);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível pesquisar contas."));
    } finally {
      setSearching(false);
    }
  }, [accountQuery, accountsActiveOnly]);

  useEffect(() => {
    if (view === "accounts" && accounts !== null) void searchAccounts();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [accountsActiveOnly]);

  const searchInstallations = useCallback(async (term = installationQuery) => {
    setSearching(true);
    setError("");
    try {
      const encoded = encodeURIComponent(term.trim());
      const response = await api<AdminInstallationSearchResponse>(`/admin/installations?query=${encoded}`);
      setInstallations(response.installations);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível pesquisar instalações."));
    } finally {
      setSearching(false);
    }
  }, [installationQuery]);

  function switchView(next: AdminView) {
    setView(next);
    setError("");
    setSelected(null);
    setAccountDetail(null);
    setInstallationDetail(null);
    if (next === "accounts" && accounts === null) {
      void searchAccounts("");
    }
    if (next === "installations" && installations === null) {
      void searchInstallations("");
    }
  }

  const openDetail = useCallback(async (next: SelectedDetail) => {
    setSelected(next);
    setDetailLoading(true);
    setError("");
    setAccountDetail(null);
    setInstallationDetail(null);
    try {
      if (next.kind === "account") {
        setAccountDetail(await api<AdminAccountDetailResponse>(`/admin/accounts/${next.id}`));
      } else {
        setInstallationDetail(await api<AdminInstallationDetailResponse>(`/admin/installations/${next.id}`));
      }
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar os detalhes."));
    } finally {
      setDetailLoading(false);
    }
  }, []);

  function openAccount(id: string) {
    setView("accounts");
    void openDetail({ kind: "account", id });
  }

  function openInstallation(id: string) {
    setView("installations");
    void openDetail({ kind: "installation", id });
  }

  function closeDetail() {
    setSelected(null);
    setAccountDetail(null);
    setInstallationDetail(null);
  }

  async function reloadSelected() {
    if (!selected) {
      return;
    }
    await openDetail(selected);
    if (selected.kind === "account") {
      await searchAccounts();
    } else {
      await searchInstallations();
    }
  }

  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-20 border-b border-slate-800 bg-slate-950/88 backdrop-blur">
        <div className="mx-auto flex max-w-[1800px] flex-col gap-3 px-4 py-4 sm:px-6 lg:flex-row lg:items-center lg:justify-between lg:px-8">
          <div className="flex items-center gap-4">
            <BrandLockup subtitle="administração interna" compact />
            <Badge tone="warning">uso restrito</Badge>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <div className="text-right">
              <div className="text-sm font-medium text-slate-200">{session.internal_user.display_name}</div>
              <div className="text-xs text-slate-500">{session.internal_user.email} · {roleLabel(session.internal_user.role)}</div>
            </div>
            <Button size="sm" variant="secondary" onClick={onLogout}>Sair</Button>
          </div>
        </div>
      </header>

      <main className="mx-auto grid max-w-[1800px] gap-6 px-4 py-6 sm:px-6 lg:grid-cols-[15rem_minmax(0,1fr)] lg:px-8">
        <nav aria-label="Seções da administração" className="flex gap-2 overflow-x-auto lg:flex-col lg:overflow-visible">
          {adminNavItems.map((item) => (
            <button key={item.key} type="button" onClick={() => switchView(item.key)} className={`min-w-44 rounded-xl border px-4 py-3 text-left transition lg:min-w-0 ${view === item.key ? "border-cyan-400/60 bg-cyan-400/10" : "border-slate-800 bg-slate-950/55 hover:border-slate-600"}`}>
              <div className={`text-sm font-semibold ${view === item.key ? "text-cyan-100" : "text-slate-200"}`}>{item.label}</div>
              <div className="mt-0.5 text-xs text-slate-500">{item.description}</div>
            </button>
          ))}
        </nav>

        <div className="min-w-0">
          {error ? <div className="mb-5"><Alert variant="error">{error}</Alert></div> : null}
          {detailLoading ? <Card className="p-5"><LoadingBlock message="Carregando detalhes operacionais..." /></Card> : null}
          {!detailLoading && (accountDetail || installationDetail) ? (
            <button type="button" onClick={closeDetail} className="mb-4 inline-flex items-center gap-1.5 text-sm font-medium text-cyan-300 transition hover:text-cyan-200">
              ← Voltar para {selected?.kind === "account" ? "contas" : "instalações"}
            </button>
          ) : null}
          {!detailLoading && accountDetail ? <AccountDetail detail={accountDetail} canOperate={session.internal_user.can_revoke} onOpenInstallation={openInstallation} /> : null}
          {!detailLoading && installationDetail ? <InstallationDetail detail={installationDetail} canRevoke={session.internal_user.can_revoke} onOpenAccount={openAccount} onReload={reloadSelected} /> : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "overview" ? (
            <div className="space-y-5">
              <MetricsPanel />
              <AbuseSignalsPanel onOpenAccount={openAccount} />
              <WebhooksPanel canOperate={session.internal_user.can_revoke} />
            </div>
          ) : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "tickets" ? (
            <AdminTicketsPanel canOperate={session.internal_user.can_revoke} currentUserID={session.internal_user.id} onOpenAccount={openAccount} />
          ) : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "accounts" ? (
            <Panel title="Contas" description="Busca por e-mail, nome ou ID de conta. Clique em uma linha para abrir licenças, instalações, notas de suporte e auditoria." flush actions={<Button size="sm" variant="secondary" loading={searching} onClick={() => void searchAccounts()}>Atualizar</Button>}>
              <form className="flex flex-col gap-3 border-b border-slate-800 p-4 sm:flex-row sm:items-end" onSubmit={(event) => { event.preventDefault(); void searchAccounts(); }}>
                <div className="flex-1">
                  <TextField label="Termo de pesquisa" value={accountQuery} onChange={(event) => setAccountQuery(event.target.value)} placeholder="cliente@example.com, nome, acc_..." />
                </div>
                <label className="flex cursor-pointer items-center gap-2 pb-2 text-sm text-slate-300" title="Contas com pelo menos uma instalação ativa que contatou o portal nos últimos 12 meses">
                  <input type="checkbox" checked={accountsActiveOnly} onChange={(event) => setAccountsActiveOnly(event.target.checked)} className="h-4 w-4 rounded border-slate-600 bg-slate-900 accent-cyan-500" />
                  Somente ativas
                </label>
                <Button size="sm" type="submit" loading={searching}>Pesquisar</Button>
              </form>
              {accounts === null ? <div className="p-5"><LoadingBlock message="Carregando contas..." /></div> : accounts.length === 0 ? (
                <div className="p-5 text-sm text-slate-500">Nenhuma conta encontrada.</div>
              ) : (
                <>
                  <div className="overflow-x-auto">
                    <table className="w-full min-w-[46rem] text-left text-sm">
                      <thead>
                        <tr className="border-b border-slate-800 text-xs uppercase tracking-[0.14em] text-slate-500">
                          <th className="px-5 py-3 font-medium">Conta</th>
                          <th className="px-4 py-3 font-medium">E-mail</th>
                          <th className="px-4 py-3 font-medium">Instalações</th>
                          <th className="px-4 py-3 font-medium">Criada em</th>
                        </tr>
                      </thead>
                      <tbody>
                        {accounts.map((account) => (
                          <tr key={account.id} onClick={() => openAccount(account.id)} className={`cursor-pointer border-b border-slate-800/60 transition hover:bg-slate-800/30 ${selected?.kind === "account" && selected.id === account.id ? "bg-cyan-400/5" : ""}`}>
                            <td className="px-5 py-3 font-medium text-slate-100">{account.display_name}</td>
                            <td className="px-4 py-3">
                              <div className="flex flex-wrap items-center gap-2">
                                <span className="text-cyan-200">{account.email}</span>
                                {account.email_verified ? <Badge tone="success">verificada</Badge> : <Badge tone="warning">pendente</Badge>}
                                {!account.is_active ? <Badge tone="danger">inativa</Badge> : null}
                              </div>
                            </td>
                            <td className="px-4 py-3 text-slate-300">{account.active_installation_count ?? 0} ativa(s) de {account.installation_count ?? 0}</td>
                            <td className="px-4 py-3 text-slate-400">{formatUnixMillis(account.created_at)}</td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                  <div className="px-5 py-3 text-xs text-slate-500">Exibindo até 25 resultados mais recentes — refine a pesquisa para localizar registros antigos.</div>
                </>
              )}
            </Panel>
          ) : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "installations" ? (
            <Panel title="Instalações" description="Busca por nome, e-mail da conta, fingerprint ou URL pública. Clique em uma linha para abrir licença, capacidade e auditoria." flush actions={<Button size="sm" variant="secondary" loading={searching} onClick={() => void searchInstallations()}>Atualizar</Button>}>
              <form className="grid gap-3 border-b border-slate-800 p-4 sm:grid-cols-[minmax(0,1fr)_11rem_auto] sm:items-end" onSubmit={(event) => { event.preventDefault(); void searchInstallations(); }}>
                <TextField label="Termo de pesquisa" value={installationQuery} onChange={(event) => setInstallationQuery(event.target.value)} placeholder="nome, e-mail, fingerprint, URL..." />
                <SelectField label="Status" value={installationStatus} onChange={(event) => setInstallationStatus(event.target.value)}>
                  <option value="all">Todos</option>
                  <option value="active">Ativas</option>
                  <option value="suspended">Suspensas</option>
                  <option value="revoked">Revogadas</option>
                </SelectField>
                <Button size="sm" type="submit" loading={searching}>Pesquisar</Button>
              </form>
              {(() => {
                const filtered = (installations ?? []).filter((installation) => installationStatus === "all" || installation.status === installationStatus);
                if (installations === null) {
                  return <div className="p-5"><LoadingBlock message="Carregando instalações..." /></div>;
                }
                if (filtered.length === 0) {
                  return <div className="p-5 text-sm text-slate-500">Nenhuma instalação encontrada.</div>;
                }
                return (
                  <>
                    <div className="overflow-x-auto">
                      <table className="w-full min-w-[64rem] text-left text-sm">
                        <thead>
                          <tr className="border-b border-slate-800 text-xs uppercase tracking-[0.14em] text-slate-500">
                            <th className="px-5 py-3 font-medium">Instalação</th>
                            <th className="px-4 py-3 font-medium">Status</th>
                            <th className="px-4 py-3 font-medium">Conta</th>
                            <th className="px-4 py-3 font-medium" title="Capacidade licenciada — o portal não coleta a contagem real de dispositivos dos servidores">Capacidade</th>
                            <th className="px-4 py-3 font-medium">Licença</th>
                            <th className="px-4 py-3 font-medium">Fingerprint</th>
                            <th className="px-4 py-3 font-medium">Último contato</th>
                          </tr>
                        </thead>
                        <tbody>
                          {filtered.map((installation) => (
                            <tr key={installation.id} onClick={() => openInstallation(installation.id)} className={`cursor-pointer border-b border-slate-800/60 transition hover:bg-slate-800/30 ${selected?.kind === "installation" && selected.id === installation.id ? "bg-cyan-400/5" : ""}`}>
                              <td className="px-5 py-3">
                                <div className="font-medium text-slate-100">{installation.public_url || "—"}</div>
                                <div className="font-mono text-xs text-slate-500">{installation.id}</div>
                              </td>
                              <td className="px-4 py-3"><Badge tone={installation.status === "active" ? "success" : "danger"}>{installationStatusLabel(installation.status)}</Badge></td>
                              <td className="px-4 py-3">
                                <div className="text-cyan-200">{installation.account_email || installation.account_id}</div>
                                {installation.account_display_name ? <div className="text-xs text-slate-500">{installation.account_display_name}</div> : null}
                              </td>
                              <td className="px-4 py-3">
                                <div className="text-slate-300">
                                  {installation.reported_device_count !== undefined ? `${installation.reported_device_count} em uso de ` : ""}
                                  {installation.unlimited ? "ilimitada" : `${installation.device_limit} disp.`}
                                </div>
                                {installation.commercial_capacity > 0 ? <div className="text-xs text-slate-500">{installation.free_capacity} grátis + {installation.commercial_capacity} comercial</div> : null}
                                {installation.reported_device_count === undefined ? <div className="text-xs text-slate-500">uso não reportado</div> : null}
                              </td>
                              <td className="px-4 py-3">
                                <div className="text-slate-300">{licensePlanLabel(installation.plan)}</div>
                                {installation.latest_license ? (
                                  <div className={`text-xs ${installation.latest_license.expires_at < Date.now() ? "text-red-400" : "text-slate-500"}`}>
                                    {installation.latest_license.expires_at < Date.now() ? "expirada em " : "até "}{formatUnixMillis(installation.latest_license.expires_at)}
                                  </div>
                                ) : <div className="text-xs text-slate-500">—</div>}
                              </td>
                              <td className="px-4 py-3 font-mono text-slate-400">{shortFingerprint(installation.fingerprint)}</td>
                              <td className="px-4 py-3 text-slate-400">{formatUnixMillis(installation.last_seen_at)}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                    <div className="px-5 py-3 text-xs text-slate-500">Exibindo até 25 resultados mais recentes — refine a pesquisa para localizar registros antigos.</div>
                  </>
                );
              })()}
            </Panel>
          ) : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "promo" ? <PromoKeysPanel canOperate={session.internal_user.can_revoke} /> : null}
          {!detailLoading && !accountDetail && !installationDetail && view === "backup" ? <BackupPanel canOperate={session.internal_user.can_revoke} /> : null}
        </div>
      </main>
    </div>
  );
}

export default function AdminPage() {
  const [session, setSession] = useState<InternalAdminSessionResponse | null>(null);
  const [authState, setAuthState] = useState<AdminAuthState>("loading");
  const [startupError, setStartupError] = useState("");

  const initialize = useCallback(async () => {
    setStartupError("");
    try {
      const current = await api<InternalAdminSessionResponse>("/admin/auth/session");
      setSession(current);
      setAuthState(adminAuthStateForSession(current));
    } catch (cause) {
      if (cause instanceof ApiError && (cause.status === 401 || cause.status === 403)) {
        setSession(null);
        setAuthState("anonymous");
        return;
      }
      setStartupError(errorMessage(cause, "Não foi possível inicializar a administração interna."));
      setAuthState("loading");
    }
  }, []);

  useEffect(() => {
    void initialize();
  }, [initialize]);

  function handleAuthenticated(current: InternalAdminSessionResponse) {
    setSession(current);
    setAuthState(adminAuthStateForSession(current));
  }

  async function handleLogout() {
    await api("/admin/auth/logout", { method: "POST" }).catch(() => undefined);
    setSession(null);
    setAuthState("anonymous");
  }

  return (
    <AccountThemeRoot>
      {authState === "loading" ? (
        <main className="flex min-h-screen items-center justify-center px-4">
          <Card className="w-full max-w-md p-8 text-center">
            {startupError ? (
              <>
                <div className="text-lg font-semibold text-red-100">Não foi possível inicializar o painel interno</div>
                <p className="mt-2 text-sm leading-6 text-slate-400">{startupError}</p>
                <Button className="mt-6" variant="secondary" onClick={() => void initialize()}>Tentar novamente</Button>
              </>
            ) : <LoadingBlock message="Verificando sessão administrativa..." />}
          </Card>
        </main>
      ) : null}
      {authState === "anonymous" ? <AdminLoginPage onAuthenticated={handleAuthenticated} /> : null}
      {authState === "mfa-setup" && session ? <MFASetupPage accountEmail={session.internal_user.email} endpointPrefix="/admin" areaLabel="Administração interna" onComplete={() => void initialize()} onLogout={() => void handleLogout()} /> : null}
      {authState === "mfa-verify" ? <MFAVerifyPage endpointPrefix="/admin" areaLabel="Administração interna" onComplete={() => void initialize()} onLogout={() => void handleLogout()} /> : null}
      {authState === "authenticated" && session ? <AdminDashboard session={session} onLogout={() => void handleLogout()} /> : null}
    </AccountThemeRoot>
  );
}
