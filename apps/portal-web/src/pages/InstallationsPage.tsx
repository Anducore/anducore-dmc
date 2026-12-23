import { FormEvent, useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatUnixMillis, installationStatusLabel, licensePlanLabel, licenseStatusLabel, shortFingerprint } from "../lib/format";
import { usePortalLang } from "../lib/i18n";
import type { InstallationActionResponse, InstallationInfo, InstallationListResponse, MigrationCodeResponse } from "../types";
import { Alert, Badge, Button, LoadingBlock, Panel, TextField } from "../components/ui";

function licenseTone(status?: string) {
  if (status === "active") {
    return "success" as const;
  }
  if (status === "revoked") {
    return "danger" as const;
  }
  return "neutral" as const;
}

function InstallationActionForm({ installation, mode, onCancel, onCompleted }: {
  installation: InstallationInfo;
  mode: "revoke" | "migrate";
  onCancel: () => void;
  onCompleted: () => Promise<void>;
}) {
  const { t } = usePortalLang();
  // A confirmação textual é parte do protocolo de segurança do backend —
  // permanece em português mesmo na interface em inglês, e o rótulo
  // explicita o valor exigido.
  const expected = mode === "migrate" ? "MIGRAR" : "REVOGAR";
  const [confirmation, setConfirmation] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [reason, setReason] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [copyMessage, setCopyMessage] = useState("");
  const [migrationCode, setMigrationCode] = useState<MigrationCodeResponse | null>(null);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const response = await api<InstallationActionResponse>(`/installations/${installation.id}/${mode}`, {
        method: "POST",
        body: { confirmation: confirmation.trim(), totp_code: totpCode.trim(), reason: reason.trim() },
      });
      if (mode === "migrate" && response.migration_code) {
        setMigrationCode(response.migration_code);
      } else {
        onCancel();
      }
      await onCompleted();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível concluir a operação.")));
    } finally {
      setLoading(false);
    }
  }

  async function copyMigrationCode() {
    if (!migrationCode) {
      return;
    }
    try {
      await navigator.clipboard.writeText(migrationCode.code);
      setCopyMessage(t("Código copiado para a área de transferência."));
    } catch {
      setCopyMessage(t("Não foi possível copiar automaticamente; copie manualmente."));
    }
  }

  if (migrationCode) {
    return (
      <div className="mt-5 rounded-xl border border-emerald-500/35 bg-emerald-500/10 p-4">
        <div className="font-semibold text-emerald-100">{t("Migração preparada.")}</div>
        <p className="mt-2 text-sm leading-6 text-emerald-100/90">
          {t("A instalação anterior foi revogada. Use este código uma única vez na página Licenciamento do novo servidor ou do servidor restaurado. Ele não será exibido novamente.")}
        </p>
        <code className="mt-3 block break-all rounded-lg bg-slate-950/80 px-3 py-2 text-base text-cyan-200">{migrationCode.code}</code>
        <div className="mt-3 flex flex-wrap items-center gap-3">
          <Button size="sm" type="button" onClick={() => void copyMigrationCode()}>{t("Copiar código")}</Button>
          <span className="text-xs text-emerald-100/80">{t("Expira em {date}", { date: formatUnixMillis(migrationCode.expires_at) })}</span>
          <Button size="sm" type="button" variant="secondary" onClick={onCancel}>{t("Fechar")}</Button>
        </div>
        {copyMessage ? <div className="mt-2 text-xs text-emerald-100/80">{copyMessage}</div> : null}
      </div>
    );
  }

  return (
    <form className="mt-5 space-y-4 rounded-xl border border-amber-500/30 bg-amber-500/8 p-4" onSubmit={handleSubmit}>
      <div>
        <div className="font-semibold text-amber-100">{mode === "migrate" ? t("Migrar instalação") : t("Revogar instalação")}</div>
        <p className="mt-1 text-sm leading-6 text-amber-100/85">
          {mode === "migrate"
            ? t("A instalação atual será revogada e o portal gerará um código de migração de uso único. O servidor antigo não conseguirá renovar a licença.")
            : t("A instalação será revogada e não conseguirá renovar a licença. A operação é auditada e não pode ser desfeita automaticamente.")}
        </p>
      </div>
      {error ? <Alert variant="error">{error}</Alert> : null}
      <div className="grid gap-4 md:grid-cols-3">
        <TextField label={t("Digite {word}", { word: expected })} required value={confirmation} onChange={(event) => setConfirmation(event.target.value)} />
        <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
        <TextField label={t("Motivo")} maxLength={300} placeholder={t("opcional")} value={reason} onChange={(event) => setReason(event.target.value)} />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" variant="danger" loading={loading} type="submit">{mode === "migrate" ? t("Confirmar migração") : t("Confirmar revogação")}</Button>
        <Button size="sm" variant="secondary" type="button" onClick={onCancel}>{t("Cancelar")}</Button>
      </div>
    </form>
  );
}

export default function InstallationsPage() {
  const { t } = usePortalLang();
  const [installations, setInstallations] = useState<InstallationInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [action, setAction] = useState<{ id: string; mode: "revoke" | "migrate" } | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<InstallationListResponse>("/installations");
      setInstallations(response.installations);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar as instalações.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      <Panel
        title={t("Instalações self-hosted")}
        description={t("Servidores DMC vinculados a esta conta, com o resumo da licença mais recente conhecida pelo portal.")}
        actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>{t("Atualizar")}</Button>}
      >
        {loading && installations.length === 0 ? (
          <LoadingBlock message={t("Carregando instalações...")} />
        ) : installations.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-10 text-center">
            <div className="font-medium text-slate-200">{t("Nenhuma instalação ativada")}</div>
            <p className="mx-auto mt-2 max-w-xl text-sm leading-6 text-slate-400">
              {t("Gere um código de ativação e informe-o na página Licenciamento do console administrativo do servidor DMC.")}
            </p>
            <Button className="mt-5" size="sm" onClick={() => { window.location.hash = "#/conta/codigos"; }}>{t("Gerar código de ativação")}</Button>
          </div>
        ) : (
          <div className="space-y-4">
            {installations.map((installation) => {
              const license = installation.latest_license;
              const active = installation.status === "active" && !installation.revoked_at;
              return (
                <article key={installation.id} className="rounded-xl border border-slate-800 bg-slate-950/50 p-5">
                  <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-lg font-semibold text-slate-100">{installation.name}</h3>
                        <Badge tone={installation.status === "active" ? "success" : "danger"}>{t(installationStatusLabel(installation.status))}</Badge>
                        <Badge tone="info">{t(licensePlanLabel(installation.plan))}</Badge>
                      </div>
                      <div className="mt-2 grid gap-1.5 text-sm text-slate-400">
                        <div>ID: <span className="font-mono text-slate-300">{installation.id}</span></div>
                        <div>Fingerprint: <span className="font-mono text-slate-300" title={installation.fingerprint}>{shortFingerprint(installation.fingerprint)}</span></div>
                        {installation.public_url ? <div>{t("URL informada:")} <span className="text-slate-300">{installation.public_url}</span></div> : null}
                      </div>
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2 lg:min-w-[25rem]">
                      <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3.5">
                        <div className="text-xs uppercase tracking-wide text-slate-500">{t("Limite licenciado")}</div>
                        <div className="mt-1 text-xl font-semibold text-slate-100">{t("{count} dispositivos", { count: installation.device_limit })}</div>
                      </div>
                      <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3.5">
                        <div className="text-xs uppercase tracking-wide text-slate-500">{t("Servidor")}</div>
                        <div className="mt-1 text-xl font-semibold text-slate-100">{installation.server_version || "—"}</div>
                      </div>
                    </div>
                  </div>

                  <div className="mt-5 grid gap-3 border-t border-slate-800 pt-4 text-sm md:grid-cols-4">
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">{t("Ativada em")}</div>
                      <div className="mt-1 text-slate-300">{formatUnixMillis(installation.activated_at)}</div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">{t("Último contato")}</div>
                      <div className="mt-1 text-slate-300">{formatUnixMillis(installation.last_seen_at)}</div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">{t("Licença")}</div>
                      <div className="mt-1 text-slate-300">
                        {license ? t("versão {version}", { version: license.license_version }) : "—"}{" "}
                        {license ? <Badge tone={licenseTone(license.status)}>{t(licenseStatusLabel(license.status))}</Badge> : null}
                      </div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">{t("Token expira")}</div>
                      <div className="mt-1 text-slate-300">{license ? formatUnixMillis(license.expires_at) : "—"}</div>
                    </div>
                  </div>

                  {active ? (
                    <div className="mt-5 flex flex-wrap gap-2 border-t border-slate-800 pt-4">
                      <Button size="sm" variant="secondary" type="button" onClick={() => setAction({ id: installation.id, mode: "migrate" })}>{t("Migrar instalação")}</Button>
                      <Button size="sm" variant="danger" type="button" onClick={() => setAction({ id: installation.id, mode: "revoke" })}>{t("Revogar")}</Button>
                    </div>
                  ) : null}
                  {action?.id === installation.id ? (
                    <InstallationActionForm
                      installation={installation}
                      mode={action.mode}
                      onCancel={() => setAction(null)}
                      onCompleted={load}
                    />
                  ) : null}
                </article>
              );
            })}
          </div>
        )}
      </Panel>
    </div>
  );
}
