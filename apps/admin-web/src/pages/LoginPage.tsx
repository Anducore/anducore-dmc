import { useState, type FormEvent } from "react";
import { api } from "../lib/api";
import type { SessionResponse } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "../components/ui";

interface LoginPageProps {
  notice?: string;
  onAuthenticated: (session: SessionResponse) => void;
}

export default function LoginPage({ notice, onAuthenticated }: LoginPageProps) {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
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
        },
      });
      onAuthenticated(session);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Não foi possível autenticar.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <Card className="p-8">
      <p className="text-sm font-medium uppercase tracking-[0.3em] text-cyan-400">Acesso ao console</p>
      <h1 className="mt-4 text-3xl font-semibold">Entrar</h1>
      <p className="mt-3 leading-7 text-slate-300">Autentique-se para administrar esta instalação do DMC.</p>

      <form className="mt-8 space-y-5" onSubmit={handleSubmit}>
        {notice ? <Alert variant="success">{notice}</Alert> : null}
        {error ? <Alert variant="error">{error}</Alert> : null}
        <TextField label="Usuário" value={username} onChange={(event) => setUsername(event.target.value)} autoComplete="username" required autoFocus />
        <TextField label="Senha" type="password" value={password} onChange={(event) => setPassword(event.target.value)} autoComplete="current-password" required />
        <TextField label="Código MFA" value={totpCode} onChange={(event) => setTotpCode(event.target.value)} inputMode="numeric" autoComplete="one-time-code" placeholder="Obrigatório se MFA estiver habilitado" />
        <PrimaryButton loading={submitting} type="submit">Entrar</PrimaryButton>
      </form>
    </Card>
  );
}
