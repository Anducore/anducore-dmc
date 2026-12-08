import { useEffect, useState, type FormEvent } from "react";
import QRCode from "react-qr-code";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { MFASetupStartResponse, User } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";

interface MfaPageProps {
  user: User;
  onComplete: (user: User) => void;
}

export default function MfaPage({ user, onComplete }: MfaPageProps) {
  const { t } = usePreferences();
  const setupRequired = !user.totp_enabled;
  const [setup, setSetup] = useState<MFASetupStartResponse | null>(null);
  const [loadingSetup, setLoadingSetup] = useState(setupRequired);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (!setupRequired) {
      return;
    }

    let cancelled = false;
    setLoadingSetup(true);
    setError("");

    api<MFASetupStartResponse>("/auth/mfa/setup/start", { method: "POST" })
      .then((response) => {
        if (!cancelled) {
          setSetup(response);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a configuração de MFA."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingSetup(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [setupRequired]);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      await api(setupRequired ? "/auth/mfa/setup/verify" : "/auth/mfa/verify", {
        method: "POST",
        body: { code: code.replace(/\s/g, "") },
      });
      onComplete({ ...user, totp_enabled: true });
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível verificar o código MFA."));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Card className="p-8">
      <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Autenticação multifator")}</p>
      <h1 className="mt-4 text-3xl font-semibold">{setupRequired ? t("Configurar MFA") : t("Verificar MFA")}</h1>
      <p className="mt-3 leading-7 text-slate-300">
        {setupRequired
          ? t("Escaneie o QR code com seu aplicativo autenticador ou cadastre o segredo manualmente. Depois informe o código gerado.")
          : t("Esta sessão ainda não foi verificada. Informe o código atual do seu aplicativo autenticador.")}
      </p>

      <div className="mt-8 space-y-6">
        {error ? <Alert variant="error">{error}</Alert> : null}

        {setupRequired ? (
          loadingSetup ? (
            <Alert variant="info">{t("Gerando configuração segura de MFA...")}</Alert>
          ) : setup ? (
            <div className="rounded-xl border border-slate-800 bg-slate-950 p-5">
              <div className="flex justify-center rounded-lg bg-white p-4">
                <QRCode value={setup.otpauth_url} size={180} />
              </div>
              <div className="mt-5">
                <div className="text-sm font-medium text-slate-200">{t("Segredo manual")}</div>
                <code className="mt-2 block break-all rounded-lg bg-slate-900 px-3 py-2 text-sm text-cyan-200">{setup.secret}</code>
              </div>
            </div>
          ) : null
        ) : null}

        <form className="space-y-5" onSubmit={handleSubmit}>
          <TextField
            label={t("Código de verificação")}
            value={code}
            onChange={(event) => setCode(event.target.value)}
            inputMode="numeric"
            autoComplete="one-time-code"
            placeholder="000000"
            required
            autoFocus
          />
          <p className="-mt-3 text-sm text-slate-400">
            {t("Digite apenas os números exibidos pelo autenticador; espaços são ignorados automaticamente.")}
          </p>
          <PrimaryButton loading={submitting} type="submit" disabled={setupRequired && loadingSetup}>
            {t("Confirmar MFA")}
          </PrimaryButton>
        </form>
      </div>
    </Card>
  );
}
