import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatUnixMillis, licensePlanLabel } from "../lib/format";
import type { Account, ActivationCodeInfo, ActivationCodeListResponse, InstallationInfo, InstallationListResponse } from "../types";
import { Alert, Badge, Button, Card, LoadingBlock, Panel } from "../components/ui";

export default function OverviewPage({ account }: { account: Account }) {
  const [installations, setInstallations] = useState<InstallationInfo[]>([]);
  const [codes, setCodes] = useState<ActivationCodeInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [verificationMessage, setVerificationMessage] = useState("");
  const [sendingVerification, setSendingVerification] = useState(false);

  async function resendVerification() {
    setVerificationMessage("");
    setSendingVerification(true);
    try {
      await api("/auth/email-verifications", { method: "POST" });
      setVerificationMessage("Se a entrega de e-mail estiver configurada, um novo link de confirmação será enviado.");
    } catch (cause) {
      setVerificationMessage(errorMessage(cause, "Não foi possível reenviar a confirmação."));
    } finally {
      setSendingVerification(false);
    }
  }

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const [installationResponse, codeResponse] = await Promise.all([
        api<InstallationListResponse>("/installations"),
        api<ActivationCodeListResponse>("/activation-codes"),
      ]);
      setInstallations(installationResponse.installations);
      setCodes(codeResponse.activation_codes);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar a visão geral."));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading) {
    return <LoadingBlock message="Carregando visão geral..." />;
  }

  const activeInstallations = installations.filter((installation) => installation.status === "active");
  const latestLicense = activeInstallations[0]?.latest_license;
  const activeCodes = codes.filter((code) => !code.revoked_at && code.use_count < code.max_uses && code.expires_at > Date.now());

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {!account.email_verified ? (
        <Alert variant="warning">
          <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
            <div>
              <div className="font-semibold">E-mail ainda não confirmado</div>
              <div className="mt-1">Confirme o e-mail antes de emitir códigos de ativação, revogar ou migrar instalações.</div>
              {verificationMessage ? <div className="mt-1 text-xs">{verificationMessage}</div> : null}
            </div>
            <Button size="sm" variant="secondary" loading={sendingVerification} onClick={() => void resendVerification()}>Reenviar confirmação</Button>
          </div>
        </Alert>
      ) : null}
      <div className="grid gap-4 md:grid-cols-3">
        <Card className="p-5">
          <div className="text-sm text-slate-400">Instalações ativas</div>
          <div className="mt-2 text-3xl font-semibold text-slate-50">{activeInstallations.length}</div>
          <div className="mt-2 text-xs text-slate-500">{installations.length} registrada(s) no total</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Licença atual</div>
          <div className="mt-2 flex items-center gap-2">
            <span className="text-3xl font-semibold text-slate-50">{latestLicense ? (latestLicense.plan === "unlimited" ? "Ilimitado" : latestLicense.device_limit) : 0}</span>
            {latestLicense?.plan === "unlimited" ? null : <span className="text-sm text-slate-400">dispositivos</span>}
          </div>
          <div className="mt-2 text-xs text-slate-500">{latestLicense ? `Plano ${licensePlanLabel(latestLicense.plan)}, versão ${latestLicense.license_version}` : "Nenhuma licença emitida"}</div>
        </Card>
        <Card className="p-5">
          <div className="text-sm text-slate-400">Códigos utilizáveis</div>
          <div className="mt-2 text-3xl font-semibold text-slate-50">{activeCodes.length}</div>
          <div className="mt-2 text-xs text-slate-500">Códigos ativos, não consumidos e não expirados</div>
        </Card>
      </div>

      <Panel
        title="Primeiros passos"
        description="Fluxo mínimo para ativar um servidor DMC self-hosted."
        actions={<Button size="sm" variant="secondary" onClick={() => { window.location.hash = "#/conta/codigos"; }}>Gerar código</Button>}
      >
        <ol className="grid gap-3 text-sm leading-6 text-slate-300 md:grid-cols-3">
          <li className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="mb-2 font-semibold text-cyan-300">1. Gere um código</div>
            Crie um código de ativação neste portal. Ele é exibido apenas uma vez.
          </li>
          <li className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="mb-2 font-semibold text-cyan-300">2. Ative o servidor</div>
            No console administrativo do servidor DMC, abra Licenciamento e cole o código.
          </li>
          <li className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="mb-2 font-semibold text-cyan-300">3. Acompanhe a licença</div>
            A instalação aparecerá neste portal com plano, limite e validade da licença.
          </li>
        </ol>
      </Panel>

      <Panel title="Instalações recentes" description="Resumo das instalações associadas à conta." actions={<Button size="sm" variant="secondary" onClick={() => { window.location.hash = "#/conta/instalacoes"; }}>Ver todas</Button>}>
        {activeInstallations.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">
            Nenhuma instalação ativa ainda. Gere um código e ative o primeiro servidor DMC.
          </div>
        ) : (
          <div className="space-y-3">
            {activeInstallations.slice(0, 3).map((installation) => (
              <div key={installation.id} className="flex flex-col gap-3 rounded-xl border border-slate-800 bg-slate-950/50 px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
                <div>
                  <div className="font-medium text-slate-100">{installation.name}</div>
                  <div className="mt-1 text-xs text-slate-500">Último contato: {formatUnixMillis(installation.last_seen_at)}</div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="info">{licensePlanLabel(installation.plan)}</Badge>
                  <Badge tone="neutral">{installation.device_limit} dispositivos</Badge>
                  {installation.latest_license ? <Badge tone="success">licença v{installation.latest_license.license_version}</Badge> : null}
                </div>
              </div>
            ))}
          </div>
        )}
      </Panel>

      <Card className="p-5 text-sm leading-6 text-slate-400">
        Conta autenticada como <span className="font-medium text-slate-200">{account.display_name}</span> ({account.email}). Use a página Assinaturas para comprar capacidade adicional, acompanhar cobranças ou cancelar renovações. Recuperação de MFA por suporte ainda não está disponível nesta etapa.
      </Card>
    </div>
  );
}
