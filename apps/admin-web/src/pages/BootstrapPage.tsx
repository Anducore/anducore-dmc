import { useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";

interface BootstrapPageProps {
  onComplete: () => void;
}

export default function BootstrapPage({ onComplete }: BootstrapPageProps) {
  const { t } = usePreferences();
  const [username, setUsername] = useState("admin");
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState("");
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");

    if (password !== confirmPassword) {
      setError(t("A confirmação de senha não confere."));
      return;
    }
    if (Array.from(password).length < 12) {
      setError(t("A senha deve ter pelo menos 12 caracteres."));
      return;
    }

    setSubmitting(true);
    try {
      await api("/bootstrap/admin", {
        method: "POST",
        body: {
          username: username.trim(),
          email: email.trim(),
          display_name: displayName.trim(),
          password,
        },
      });
      onComplete();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar o administrador inicial."));
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Card className="p-8">
      <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">{t("Primeiro acesso")}</p>
      <h1 className="mt-4 text-3xl font-semibold">{t("Criar administrador inicial")}</h1>
      <p className="mt-3 leading-7 text-slate-300">
        {t("Esta instalação ainda não foi configurada. Crie a conta administrativa inicial do servidor DMC.")}
      </p>

      <form className="mt-8 space-y-5" onSubmit={handleSubmit}>
        {error ? <Alert variant="error">{error}</Alert> : null}
        <TextField label={t("Usuário")} value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" required minLength={3} maxLength={64} />
        <TextField label={t("E-mail")} type="email" value={email} onChange={(event) => setEmail(event.target.value)} autoComplete="email" required />
        <TextField label={t("Nome de exibição")} value={displayName} onChange={(event) => setDisplayName(event.target.value)} autoComplete="name" required maxLength={120} />
        <TextField label={t("Senha")} type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="new-password" required minLength={12} maxLength={128} hint={t("Use pelo menos 12 caracteres.")} />
        <TextField label={t("Confirmar senha")} type="password" value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} autoComplete="new-password" required minLength={12} maxLength={128} />
        <PrimaryButton loading={submitting} type="submit">{t("Criar administrador")}</PrimaryButton>
      </form>
    </Card>
  );
}
