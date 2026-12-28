import { FormEvent, ReactNode, useEffect, useState } from "react";
import QRCode from "react-qr-code";
import { api, ApiError, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import type { MFASetupResponse, PortalSessionResponse } from "../types";
import { BrandMark } from "../components/Brand";
import { Alert, Button, Card, TextField } from "../components/ui";

export function AuthShell({ title, subtitle, areaLabel, children }: { title: string; subtitle: string; areaLabel?: string; children: ReactNode }) {
  const { t } = usePortalLang();
  return (
    <main className="auth-stage">
      <div className="auth-stage-inner">
        <div className="w-full max-w-md">
          <div className="mb-8 text-center">
            <div className="mx-auto mb-4 w-fit"><BrandMark size="lg" /></div>
            <div className="text-xs font-semibold uppercase tracking-[0.28em] text-cyan-300">Anducore</div>
            <h1 className="mt-2 text-3xl font-semibold tracking-tight text-slate-50">{areaLabel ?? t("Portal do cliente")}</h1>
          </div>
          <Card className="p-6 sm:p-7">
            <div className="mb-6">
              <h2 className="text-xl font-semibold text-slate-100">{title}</h2>
              <p className="mt-1.5 text-sm leading-6 text-slate-400">{subtitle}</p>
            </div>
            {children}
          </Card>
        </div>
      </div>
    </main>
  );
}

export function LoginPage({ notice, initialEmail = "", onAuthenticated, onShowSignup, onForgotPassword }: {
  notice?: string;
  initialEmail?: string;
  onAuthenticated: (session: PortalSessionResponse) => void;
  onShowSignup: () => void;
  onForgotPassword: () => void;
}) {
  const { t } = usePortalLang();
  const [email, setEmail] = useState(initialEmail);
  const [password, setPassword] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [totpRequired, setTotpRequired] = useState(false);
  const [trustBrowser, setTrustBrowser] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    setEmail(initialEmail);
  }, [initialEmail]);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      const body: Record<string, string | boolean> = { email, password };
      if (totpCode.trim()) {
        body.totp_code = totpCode.trim();
      }
      if (trustBrowser) {
        body.trust_browser = true;
      }
      const session = await api<PortalSessionResponse>("/auth/login", { method: "POST", body });
      onAuthenticated(session);
    } catch (cause) {
      if (cause instanceof ApiError && cause.code === "totp_required") {
        setTotpRequired(true);
        setError(t("Esta conta exige MFA. Informe o código atual do seu aplicativo autenticador."));
      } else {
        setError(errorMessage(cause, t("Não foi possível entrar.")));
      }
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title={t("Entrar")} subtitle={t("Acesse sua conta comercial para gerenciar códigos de ativação e instalações do DMC.")}>
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      <form className="space-y-4" onSubmit={handleSubmit}>
        <TextField label={t("E-mail")} type="email" autoComplete="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
        <TextField label={t("Senha")} type="password" autoComplete="current-password" required value={password} onChange={(event) => setPassword(event.target.value)} />
        {totpRequired ? (
          <>
            <TextField
              label={t("Código MFA")}
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="000000"
              required
              value={totpCode}
              onChange={(event) => setTotpCode(event.target.value)}
              hint={t("Abra seu aplicativo autenticador e informe o código de seis dígitos.")}
            />
            <label className="flex items-start gap-2 text-sm text-slate-300">
              <input
                type="checkbox"
                className="mt-0.5 accent-cyan-400"
                checked={trustBrowser}
                onChange={(event) => setTrustBrowser(event.target.checked)}
              />
              <span>
                {t("Não pedir código MFA neste dispositivo por 30 dias.")}{" "}
                <span className="text-slate-400">
                  {t("Ative apenas se este dispositivo for pessoal e seguro, e somente você tiver acesso a ele.")}
                </span>
              </span>
            </label>
          </>
        ) : null}
        <Button className="w-full" loading={loading} type="submit">{t("Entrar")}</Button>
      </form>
      <div className="mt-4 text-center text-sm">
        <button className="text-cyan-300 transition hover:text-cyan-200" type="button" onClick={onForgotPassword}>
          {t("Esqueci minha senha")}
        </button>
      </div>
      <div className="mt-6 border-t border-slate-800 pt-5 text-center text-sm text-slate-400">
        {t("Ainda não tem conta?")}{" "}
        <button className="font-medium text-cyan-300 transition hover:text-cyan-200" type="button" onClick={onShowSignup}>
          {t("Criar conta")}
        </button>
      </div>
    </AuthShell>
  );
}

export function SignupPage({ onRegistered, onShowLogin }: {
  onRegistered: (email: string) => void;
  onShowLogin: () => void;
}) {
  const { t } = usePortalLang();
  const [email, setEmail] = useState("");
  const [displayName, setDisplayName] = useState("");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    if (password !== confirmation) {
      setError(t("A confirmação de senha não confere."));
      return;
    }
    setLoading(true);
    try {
      await api("/accounts/signup", { method: "POST", body: { email, display_name: displayName, password } });
      onRegistered(email);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível criar a conta.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title={t("Criar conta")} subtitle={t("Cadastre a conta comercial usada para ativar e administrar instalações self-hosted.")}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      <form className="space-y-4" onSubmit={handleSubmit}>
        <TextField label={t("Nome de exibição")} autoComplete="name" required maxLength={120} value={displayName} onChange={(event) => setDisplayName(event.target.value)} />
        <TextField label={t("E-mail")} type="email" autoComplete="email" required value={email} onChange={(event) => setEmail(event.target.value)} />
        <TextField label={t("Senha")} type="password" autoComplete="new-password" required minLength={12} value={password} onChange={(event) => setPassword(event.target.value)} hint={t("Use pelo menos 12 caracteres.")} />
        <TextField label={t("Confirmar senha")} type="password" autoComplete="new-password" required minLength={12} value={confirmation} onChange={(event) => setConfirmation(event.target.value)} />
        <Button className="w-full" loading={loading} type="submit">{t("Criar conta")}</Button>
      </form>
      <div className="mt-6 border-t border-slate-800 pt-5 text-center text-sm text-slate-400">
        {t("Já tem conta?")}{" "}
        <button className="font-medium text-cyan-300 transition hover:text-cyan-200" type="button" onClick={onShowLogin}>
          {t("Entrar")}
        </button>
      </div>
    </AuthShell>
  );
}

export function MFASetupPage({ accountEmail, endpointPrefix = "", areaLabel, onComplete, onLogout }: {
  accountEmail: string;
  endpointPrefix?: string;
  areaLabel?: string;
  onComplete: () => void;
  onLogout: () => void;
}) {
  const { t } = usePortalLang();
  const [setup, setSetup] = useState<MFASetupResponse | null>(null);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [starting, setStarting] = useState(true);

  useEffect(() => {
    let cancelled = false;
    api<MFASetupResponse>(`${endpointPrefix}/auth/mfa/setup/start`, { method: "POST" })
      .then((response) => {
        if (!cancelled) {
          setSetup(response);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(errorMessage(cause, "Não foi possível iniciar a configuração de MFA."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setStarting(false);
        }
      });
    return () => {
      cancelled = true;
    };
    // A mensagem de erro usa o idioma vigente na montagem — o setup roda uma vez.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [endpointPrefix]);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api(`${endpointPrefix}/auth/mfa/setup/verify`, { method: "POST", body: { code: code.trim() } });
      onComplete();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível verificar o código.")));
    } finally {
      setLoading(false);
    }
  }

  const issuer = "Anducore DMC";
  const fallbackURL = setup
    ? `otpauth://totp/${encodeURIComponent(issuer)}:${encodeURIComponent(accountEmail)}?secret=${encodeURIComponent(setup.secret)}&issuer=${encodeURIComponent(issuer)}&algorithm=SHA1&digits=6&period=30`
    : "";
  const otpauthURL = setup?.otpauth_url || fallbackURL;

  return (
    <AuthShell title={t("Configurar MFA")} subtitle={t("A autenticação multifator é obrigatória antes de operações sensíveis no portal.")} areaLabel={areaLabel}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {starting ? (
        <div className="py-8 text-center text-sm text-slate-400">{t("Gerando segredo MFA...")}</div>
      ) : setup ? (
        <div className="space-y-5">
          <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-4 text-center">
            <div className="mx-auto inline-block rounded-lg bg-white p-3">
              <QRCode size={164} value={otpauthURL} />
            </div>
            <div className="mt-4 text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Ou cadastre manualmente")}</div>
            <code className="mt-2 block break-all rounded-lg bg-slate-900 px-3 py-2 text-sm text-cyan-200">{setup.secret}</code>
          </div>
          <form className="space-y-4" onSubmit={handleSubmit}>
            <TextField label={t("Código de verificação")} inputMode="numeric" autoComplete="one-time-code" placeholder="000000" required value={code} onChange={(event) => setCode(event.target.value)} />
            <Button className="w-full" loading={loading} type="submit">{t("Habilitar MFA")}</Button>
          </form>
        </div>
      ) : null}
      <div className="mt-5 text-center">
        <button className="text-sm text-slate-400 transition hover:text-slate-200" type="button" onClick={onLogout}>{t("Sair")}</button>
      </div>
    </AuthShell>
  );
}

export function MFAVerifyPage({ endpointPrefix = "", areaLabel, onComplete, onLogout }: { endpointPrefix?: string; areaLabel?: string; onComplete: () => void; onLogout: () => void }) {
  const { t } = usePortalLang();
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api(`${endpointPrefix}/auth/mfa/verify`, { method: "POST", body: { code: code.trim() } });
      onComplete();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível verificar o código.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <AuthShell title={t("Verificação MFA")} subtitle={t("Confirme o código do aplicativo autenticador para continuar.")} areaLabel={areaLabel}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      <form className="space-y-4" onSubmit={handleSubmit}>
        <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" placeholder="000000" required value={code} onChange={(event) => setCode(event.target.value)} />
        <Button className="w-full" loading={loading} type="submit">{t("Verificar")}</Button>
      </form>
      <div className="mt-5 text-center">
        <button className="text-sm text-slate-400 transition hover:text-slate-200" type="button" onClick={onLogout}>{t("Sair")}</button>
      </div>
    </AuthShell>
  );
}
