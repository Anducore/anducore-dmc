import { useEffect, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { PasswordResetStatusResponse, SessionResponse } from "../types";
import { Alert, Button, Card, PrimaryButton, TextField } from "../components/ui";

interface LoginPageProps {
  notice?: string;
  onAuthenticated: (session: SessionResponse) => void;
}

type LoginMode = "login" | "forgot" | "reset";

function resetTokenFromHash() {
  const hash = window.location.hash;
  if (!hash.startsWith("#/recuperar-senha")) {
    return "";
  }
  const query = hash.includes("?") ? hash.slice(hash.indexOf("?") + 1) : "";
  return new URLSearchParams(query).get("token") ?? "";
}

export default function LoginPage({ notice, onAuthenticated }: LoginPageProps) {
  const { t } = usePreferences();
  const [mode, setMode] = useState<LoginMode>(() => (resetTokenFromHash() ? "reset" : "login"));
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [trustBrowser, setTrustBrowser] = useState(false);
  const [email, setEmail] = useState("");
  const [resetToken, setResetToken] = useState(resetTokenFromHash);
  const [newPassword, setNewPassword] = useState("");
  const [confirmNewPassword, setConfirmNewPassword] = useState("");
  const [emailAvailable, setEmailAvailable] = useState(false);
  const [error, setError] = useState("");
  const [localNotice, setLocalNotice] = useState("");
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    function handleHashChange() {
      const token = resetTokenFromHash();
      setResetToken(token);
      if (token) {
        setMode("reset");
      }
    }
    window.addEventListener("hashchange", handleHashChange);
    return () => window.removeEventListener("hashchange", handleHashChange);
  }, []);

  useEffect(() => {
    api<PasswordResetStatusResponse>("/auth/password-reset/status")
      .then((response) => setEmailAvailable(response.email_available))
      .catch(() => setEmailAvailable(false));
  }, []);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLocalNotice("");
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

  async function handleForgotSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLocalNotice("");
    setSubmitting(true);
    try {
      await api("/auth/password-reset/request", {
        method: "POST",
        body: { email: email.trim() },
      });
      setLocalNotice(t("Se o e-mail estiver cadastrado, um link de recuperação será enviado."));
      setMode("login");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a recuperação."));
    } finally {
      setSubmitting(false);
    }
  }

  async function handleResetSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLocalNotice("");
    if (newPassword !== confirmNewPassword) {
      setError(t("A confirmação de senha não confere."));
      return;
    }
    setSubmitting(true);
    try {
      await api("/auth/password-reset/confirm", {
        method: "POST",
        body: { token: resetToken, new_password: newPassword },
      });
      window.location.hash = "#/";
      setMode("login");
      setPassword("");
      setNewPassword("");
      setConfirmNewPassword("");
      setLocalNotice(t("Senha redefinida. Entre com a nova senha."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível redefinir a senha."));
    } finally {
      setSubmitting(false);
    }
  }

  if (mode === "forgot") {
    return (
      <Card className="p-6 sm:p-7">
        <h1 className="text-lg font-semibold tracking-tight text-slate-50">{t("Recuperar senha")}</h1>
        <p className="mt-1 text-sm text-slate-400">{t("Informe o e-mail da conta local. Por segurança, a resposta não revela se a conta existe.")}</p>
        <form className="mt-6 space-y-4" onSubmit={handleForgotSubmit}>
          {error ? <Alert variant="error">{error}</Alert> : null}
          <TextField label={t("E-mail")} type="email" value={email} onChange={(event) => setEmail(event.target.value)} autoComplete="email" required autoFocus />
          <PrimaryButton loading={submitting} type="submit">{t("Enviar link de recuperação")}</PrimaryButton>
          <Button type="button" variant="ghost" className="w-full" onClick={() => { setMode("login"); setError(""); }}>{t("Voltar ao login")}</Button>
        </form>
      </Card>
    );
  }

  if (mode === "reset") {
    return (
      <Card className="p-6 sm:p-7">
        <h1 className="text-lg font-semibold tracking-tight text-slate-50">{t("Redefinir senha")}</h1>
        <p className="mt-1 text-sm text-slate-400">{t("Escolha uma nova senha para a conta local. O link é de uso único e todas as sessões serão encerradas.")}</p>
        <form className="mt-6 space-y-4" onSubmit={handleResetSubmit}>
          {error ? <Alert variant="error">{error}</Alert> : null}
          {!resetToken ? <Alert variant="error">{t("O link de recuperação está incompleto. Solicite um novo link.")}</Alert> : null}
          <TextField label={t("Nova senha")} type="password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} autoComplete="new-password" required autoFocus />
          <TextField label={t("Confirmar nova senha")} type="password" value={confirmNewPassword} onChange={(event) => setConfirmNewPassword(event.target.value)} autoComplete="new-password" required />
          <PrimaryButton loading={submitting} disabled={!resetToken} type="submit">{t("Redefinir senha")}</PrimaryButton>
          <Button type="button" variant="ghost" className="w-full" onClick={() => { window.location.hash = "#/"; setMode("login"); setError(""); }}>{t("Voltar ao login")}</Button>
        </form>
      </Card>
    );
  }

  return (
    <Card className="p-6 sm:p-7">
      <h1 className="text-lg font-semibold tracking-tight text-slate-50">{t("Acesso ao console")}</h1>
      <p className="mt-1 text-sm text-slate-400">{t("Autentique-se para administrar esta instalação do DMC.")}</p>

      <form className="mt-6 space-y-4" onSubmit={handleSubmit}>
        {notice ? <Alert variant="success">{notice}</Alert> : null}
        {localNotice ? <Alert variant="success">{localNotice}</Alert> : null}
        {error ? <Alert variant="error">{error}</Alert> : null}
        <TextField label={t("Usuário")} value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" required autoFocus />
        <TextField label={t("Senha")} type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" required />
        <TextField label={t("Código MFA")} value={totpCode} onChange={(event) => setTotpCode(event.target.value)} inputMode="numeric" autoComplete="one-time-code" placeholder={t("Obrigatório se MFA estiver habilitado e este navegador não for confiável")} />
        <label className="flex cursor-pointer items-start gap-3 rounded-md border border-slate-800 bg-slate-950/60 p-3.5 transition hover:border-slate-700">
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
        {emailAvailable ? (
          <div className="text-center">
            <button type="button" className="text-sm font-medium text-cyan-300 transition hover:text-cyan-200" onClick={() => { setMode("forgot"); setError(""); setLocalNotice(""); }}>
              {t("Esqueci minha senha")}
            </button>
          </div>
        ) : null}
      </form>
    </Card>
  );
}
