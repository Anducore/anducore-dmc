import { FormEvent, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { Alert, Button, TextField } from "../components/ui";
import { AuthShell } from "./AuthPages";

export function PasswordResetRequestPage({ onShowLogin }: { onShowLogin: () => void }) {
  const [email, setEmail] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [sent, setSent] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api("/accounts/password-resets", { method: "POST", body: { email } });
      setSent(true);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível solicitar a recuperação."));
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title="Recuperar senha" subtitle="Informe o e-mail da conta. Se ele estiver cadastrado, enviaremos um link de recuperação com validade curta.">
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {sent ? (
        <Alert variant="success">Se o e-mail estiver cadastrado, um link de recuperação será enviado. Verifique também a caixa de spam.</Alert>
      ) : (
        <form className="space-y-4" onSubmit={handleSubmit}>
          <TextField label="E-mail" type="email" autoComplete="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
          <Button className="w-full" loading={loading} type="submit">Enviar link</Button>
        </form>
      )}
      <div className="mt-6 text-center text-sm">
        <button className="text-cyan-300 transition hover:text-cyan-200" type="button" onClick={onShowLogin}>Voltar ao login</button>
      </div>
    </AuthShell>
  );
}

export function PasswordResetConfirmPage({ initialToken, onCompleted, onShowLogin }: { initialToken: string; onCompleted: () => void; onShowLogin: () => void }) {
  const [token, setToken] = useState(initialToken);
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (password !== confirmation) {
      setError("A confirmação de senha não confere.");
      return;
    }
    setLoading(true);
    try {
      await api("/accounts/password-resets/confirm", { method: "POST", body: { token: token.trim(), password } });
      onCompleted();
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível redefinir a senha."));
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title="Definir nova senha" subtitle="O link de recuperação é de uso único. Ao concluir, sessões antigas da conta serão invalidadas.">
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      <form className="space-y-4" onSubmit={handleSubmit}>
        <TextField label="Token do link" required value={token} onChange={(event) => setToken(event.target.value)} hint="Normalmente ele já é preenchido automaticamente pelo link recebido." />
        <TextField label="Nova senha" type="password" autoComplete="new-password" required minLength={12} value={password} onChange={(event) => setPassword(event.target.value)} />
        <TextField label="Confirmar nova senha" type="password" autoComplete="new-password" required minLength={12} value={confirmation} onChange={(event) => setConfirmation(event.target.value)} />
        <Button className="w-full" loading={loading} type="submit">Redefinir senha</Button>
      </form>
      <div className="mt-6 text-center text-sm">
        <button className="text-cyan-300 transition hover:text-cyan-200" type="button" onClick={onShowLogin}>Voltar ao login</button>
      </div>
    </AuthShell>
  );
}

export function EmailConfirmationPage({ initialToken, onShowLogin }: { initialToken: string; onShowLogin: () => void }) {
  const [status, setStatus] = useState<"loading" | "success" | "error">("loading");
  const [message, setMessage] = useState("Confirmando o e-mail da conta...");

  useEffect(() => {
    let cancelled = false;
    if (!initialToken) {
      setStatus("error");
      setMessage("O link de confirmação não contém um token válido.");
      return;
    }
    api("/accounts/email-verifications/confirm", { method: "POST", body: { token: initialToken } })
      .then(() => {
        if (!cancelled) {
          setStatus("success");
          setMessage("E-mail confirmado com sucesso. Agora você pode emitir códigos de ativação e administrar instalações.");
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setStatus("error");
          setMessage(errorMessage(cause, "Não foi possível confirmar o e-mail."));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [initialToken]);

  return (
    <AuthShell title="Confirmação de e-mail" subtitle="Esta etapa protege a conta comercial e habilita operações de licenciamento.">
      {status === "loading" ? <Alert variant="info">{message}</Alert> : null}
      {status === "success" ? <Alert variant="success">{message}</Alert> : null}
      {status === "error" ? <Alert variant="error">{message}</Alert> : null}
      <Button className="mt-6 w-full" type="button" onClick={onShowLogin}>Ir para login</Button>
    </AuthShell>
  );
}
