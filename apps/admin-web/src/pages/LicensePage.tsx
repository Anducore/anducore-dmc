import { useCallback, useEffect, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { LicenseStatus, LicenseStatusResponse } from "../types";
import { Alert, Button, PageHeader, Panel, StatCard, StatusBadge, TextField } from "../components/ui";

function statusTone(status?: LicenseStatus["status"]) {
  switch (status) {
    case "valid":
      return "success" as const;
    case "grace":
      return "warning" as const;
    case "expired":
    case "revoked":
      return "error" as const;
    default:
      return "neutral" as const;
  }
}

function statusLabel(status: LicenseStatus["status"] | undefined, t: (message: string) => string) {
  switch (status) {
    case "valid":
      return t("Válida");
    case "grace":
      return t("Tolerância offline");
    case "expired":
      return t("Vencida");
    case "revoked":
      return t("Revogada");
    case "unmanaged":
      return t("Sem licenciamento");
    default:
      return t("Não ativada");
  }
}

function formatDurationSeconds(seconds?: number) {
  if (!seconds || seconds <= 0) {
    return "—";
  }
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  if (days > 0) {
    return `${days}d ${hours}h`;
  }
  const minutes = Math.floor((seconds % 3600) / 60);
  if (hours > 0) {
    return `${hours}h ${minutes}min`;
  }
  return `${minutes}min`;
}

export default function LicensePage() {
  const { t } = usePreferences();
  const [license, setLicense] = useState<LicenseStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [activationCode, setActivationCode] = useState("");
  const [activating, setActivating] = useState(false);
  const [renewing, setRenewing] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  const load = useCallback(async (showLoading = false) => {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const response = await api<LicenseStatusResponse>("/license");
      setLicense(response.license_status);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o estado da licença."));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void load(true);
    const interval = window.setInterval(() => void load(false), 30000);
    return () => window.clearInterval(interval);
  }, [load]);

  async function activate(event: FormEvent) {
    event.preventDefault();
    setActivating(true);
    setError("");
    setNotice("");
    try {
      const response = await api<LicenseStatusResponse>("/license/activate", {
        method: "POST",
        body: { activation_code: activationCode.trim() },
      });
      setLicense(response.license_status);
      setActivationCode("");
      setNotice("Licença ativada com sucesso.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível ativar a licença."));
    } finally {
      setActivating(false);
    }
  }

  async function renew() {
    setRenewing(true);
    setError("");
    setNotice("");
    try {
      const response = await api<LicenseStatusResponse>("/license/renew", { method: "POST" });
      setLicense(response.license_status);
      setNotice("Licença atualizada com sucesso.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível baixar a licença atualizada."));
      await load(false);
    } finally {
      setRenewing(false);
    }
  }

  const capacityPercent = license && license.device_limit > 0
    ? Math.min(100, Math.max(0, (license.devices_used / license.device_limit) * 100))
    : 0;

  const subscriptionEndsAt = license?.subscription_ends_at ?? 0;
  const secondsUntilSubscriptionEnd = subscriptionEndsAt > 0
    ? Math.floor((subscriptionEndsAt - Date.now()) / 1000)
    : 0;
  const subscriptionEndHint = !subscriptionEndsAt
    ? license?.plan === "free" || !license?.plan
      ? t("Licença gratuita sem data de término")
      : t("Término não informado pelo token atual")
    : secondsUntilSubscriptionEnd > 0
      ? `${t("Término em")}: ${formatDurationSeconds(secondsUntilSubscriptionEnd)}`
      : t("Período pago encerrado");
  const subscriptionEndTone = !subscriptionEndsAt
    ? undefined
    : secondsUntilSubscriptionEnd <= 0
      ? "error" as const
      : secondsUntilSubscriptionEnd <= 7 * 86400
        ? "warning" as const
        : "success" as const;

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Licenciamento")}
        description={t("Ative esta instalação no portal comercial e acompanhe validade, renovação e capacidade licenciada.")}
        actions={license && !license.activation_required ? (
          <Button variant="secondary" loading={renewing} onClick={() => void renew()}>
            {t("Baixar licença atualizada")}
          </Button>
        ) : undefined}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{t(notice)}</Alert> : null}

      {loading && !license ? (
        <Panel title={t("Licença da instalação")}>
          <p className="text-sm text-slate-400">{t("Carregando estado da licença...")}</p>
        </Panel>
      ) : license?.status === "unmanaged" ? (
        <Panel title={t("Licenciamento comercial desativado")}>
          <p className="text-sm text-slate-400">
            {t("Esta instalação opera sem licenciamento comercial: não há ativação obrigatória nem limite de capacidade licenciada.")}
          </p>
          <p className="mt-2 text-sm text-slate-400">
            {t("Dispositivos administrados em uso")}: {license.devices_used}
          </p>
        </Panel>
      ) : license?.activation_required ? (
        <Panel
          title={t("Ativação obrigatória")}
          description={t("Esta instalação ainda não foi ativada. Dispositivos autorregistrados não podem ser aprovados antes da ativação.")}
        >
          {!license.public_key_configured ? (
            <div className="mb-4">
              <Alert variant="error">
                {t("A chave pública do portal de licenciamento não está configurada no servidor. Defina license_public_key ou DMC_LICENSE_PUBLIC_KEY antes de ativar.")}
              </Alert>
            </div>
          ) : null}
          <form className="max-w-xl space-y-4" onSubmit={activate}>
            <TextField
              label={t("Código de ativação da licença")}
              value={activationCode}
              onChange={(event) => setActivationCode(event.target.value)}
              placeholder={t("Cole o código gerado na sua conta comercial")}
              hint={t("Este código é diferente dos códigos de enrollment de agentes e deve ser gerado no portal comercial.")}
              autoComplete="off"
              required
            />
            <div className="flex flex-wrap items-center gap-3">
              <Button type="submit" loading={activating} disabled={!license.public_key_configured || activationCode.trim() === ""}>
                {t("Ativar instalação")}
              </Button>
              <span className="break-all text-xs leading-5 text-slate-500">{t("Portal: {url}").replace("{url}", license.portal_url)}</span>
            </div>
          </form>
        </Panel>
      ) : license ? (
        <>
          {license.status === "grace" ? (
            <Alert variant="info">
              {t("A licença está em tolerância offline. Renove a conexão com o portal antes de {date}.")
                .replace("{date}", formatTimestamp(license.grace_ends_at))}
            </Alert>
          ) : null}
          {license.status === "expired" || license.status === "revoked" ? (
            <Alert variant="error">
              {t("A licença não está operacional. Aprovações de novos dispositivos estão bloqueadas até uma renovação ou reativação válida.")}
            </Alert>
          ) : null}
          {license.renewal_due && license.status === "valid" ? (
            <Alert variant="info">{t("A atualização periódica da licença está pendente. O servidor tentará baixar a licença atualizada automaticamente; você também pode baixá-la agora.")}</Alert>
          ) : null}
          {license.last_error ? <Alert variant="error">{license.last_error}</Alert> : null}

          <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <StatCard
              label={t("Estado da licença")}
              value={<StatusBadge tone={statusTone(license.status)}>{statusLabel(license.status, t)}</StatusBadge>}
              hint={license.renewal_due ? t("Atualização pendente") : t("Atualização em dia")}
              tone={statusTone(license.status)}
            />
            <StatCard
              label={t("Dispositivos licenciados")}
              value={license.plan === "unlimited" ? `${license.devices_used}/∞` : `${license.devices_used}/${license.device_limit}`}
              hint={license.plan === "unlimited" ? t("Capacidade ilimitada") : t("{count} posição(ões) disponível(is)").replace("{count}", String(license.devices_available))}
              tone={license.plan === "unlimited" ? "success" : license.devices_available === 0 ? "warning" : "success"}
            />
            <StatCard
              label={t("Plano")}
              value={license.plan === "free" ? "Free" : license.plan === "commercial" ? "Commercial" : license.plan === "unlimited" ? "Unlimited" : license.plan || "—"}
              hint={t("Versão da licença {version}").replace("{version}", String(license.license_version))}
            />
            <StatCard
              label={t("Fim da licença")}
              value={subscriptionEndsAt > 0 ? formatTimestamp(subscriptionEndsAt) : "—"}
              hint={subscriptionEndHint}
              tone={subscriptionEndTone}
            />
          </div>

          <Panel
            title={t("Capacidade licenciada")}
            description={t("Dispositivos aprovados como administrados consomem capacidade, estando online ou offline. Autorregistros pendentes não consomem licença.")}
          >
            {license.free_device_limit !== undefined || license.paid_device_limit !== undefined ? (
              <div className="mb-3 text-sm text-slate-400">
                {license.plan === "unlimited"
                  ? t("Capacidade ilimitada de dispositivos concedida pela assinatura ativa.")
                  : t("Composição: {free} gratuitos + {paid} pagos = {total} dispositivos")
                    .replace("{free}", String(license.free_device_limit ?? 0))
                    .replace("{paid}", String(license.paid_device_limit ?? 0))
                    .replace("{total}", String(license.device_limit))}
              </div>
            ) : null}
            {license.plan !== "unlimited" ? (
              <>
                <div className="h-2.5 overflow-hidden rounded-full bg-slate-800">
                  <div className={`h-full rounded-full ${capacityPercent >= 100 ? "bg-red-400" : capacityPercent >= 80 ? "bg-amber-400" : "bg-cyan-400"}`} style={{ width: `${capacityPercent}%` }} />
                </div>
                <div className="mt-2 flex justify-between text-xs text-slate-500">
                  <span>{license.devices_used} {t("em uso")}</span>
                  <span>{license.devices_available} {t("disponíveis")}</span>
                </div>
              </>
            ) : (
              <div className="text-xs text-slate-500">{license.devices_used} {t("dispositivos em uso, sem limite prático de capacidade")}</div>
            )}
          </Panel>

          <Panel
            title={t("Detalhes da licença")}
            description={t("Informações do último token validado e da comunicação com o portal comercial.")}
          >
            <dl className="grid gap-x-8 gap-y-3 text-sm md:grid-cols-2">
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Instalação")}</dt><dd className="mt-1 break-all text-slate-200">{license.installation_id || "—"}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Conta comercial")}</dt><dd className="mt-1 break-all text-slate-200">{license.account_id || "—"}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Licença")}</dt><dd className="mt-1 break-all text-slate-200">{license.license_id || "—"}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Portal")}</dt><dd className="mt-1 break-all text-slate-200">{license.portal_url}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Emitida em")}</dt><dd className="mt-1 text-slate-200">{formatTimestamp(license.issued_at)}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Expiração do token")}</dt><dd className="mt-1 text-slate-200">{formatTimestamp(license.expires_at)}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Última validação online")}</dt><dd className="mt-1 text-slate-200">{formatTimestamp(license.last_validated_at)}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Última renovação")}</dt><dd className="mt-1 text-slate-200">{formatTimestamp(license.last_renewal_at)}</dd></div>
              <div><dt className="text-xs uppercase tracking-wide text-slate-500">{t("Fim da tolerância")}</dt><dd className="mt-1 text-slate-200">{formatTimestamp(license.grace_ends_at)}</dd></div>
            </dl>
          </Panel>
        </>
      ) : null}
    </div>
  );
}
