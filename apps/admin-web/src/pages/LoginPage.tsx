import { useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { SessionResponse } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";

interface LoginPageProps {
  notice?: string;
  onAuthenticated: (session: SessionResponse) => void;
}

export default function LoginPage({ notice, onAuthenticated }: LoginPageProps) {
  const { t } = usePreferences();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [trustBrowser, setTrustBrowser] = useState(false);
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setSubmitting(true);
    try {
      const session = await api<SessionResponse>("/auth/login", {
        method: "POST",
        body: {
          username: username.trim(),
          password,
          ...(totpCode.trim() ? { totp_code: totpCode.trim() } : {}),
          trust_browser: trustBrowser,
        },
      });
      onAuthenticated(session);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível autenticar."));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Card className="p-8">
      <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Acesso ao console")}</p>
      <h1 className="mt-4 text-3xl font-semibold">{t("Entrar")}</h1>
      <p className="mt-3 leading-7 text-slate-300">{t("Autentique-se para administrar esta instalação do DMC.")}</p>

      <form className="mt-8 space-y-5" onSubmit={handleSubmit}>
        {notice ? <Alert variant="success">{notice}</Alert> : null}
        {error ? <Alert variant="error">{error}</Alert> : null}
        <TextField label={t("Usuário")} value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" required autoFocus />
        <TextField label={t("Senha")} type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" required />
        <TextField label={t("Código MFA")} value={totpCode} onChange={(event) => setTotpCode(event.target.value)} inputMode="numeric" autoComplete="one-time-code" placeholder={t("Obrigatório se MFA estiver habilitado e este navegador não for confiável")} />
        <label className="flex cursor-pointer items-start gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4 transition hover:border-slate-700">
          <input
            type="checkbox"
            className="mt-1 h-4 w-4 rounded border-slate-600 bg-slate-950 accent-cyan-400"
            checked={trustBrowser}
            onChange={(event) => setTrustBrowser(event.target.checked)}
          />
          <span>
            <span className="block text-sm font-medium text-slate-200">{t("Confiar neste navegador por 30 dias")}</span>
            <span className="mt-1 block text-xs leading-5 text-slate-400">
              {t("Após confirmar um código MFA válido, o MFA não será solicitado novamente neste navegador durante esse período. Não use esta opção em dispositivos compartilhados.")}
            </span>
          </span>
        </label>
        <PrimaryButton loading={submitting} type="submit">{t("Entrar")}</PrimaryButton>
      </form>
    </Card>
  );
}
