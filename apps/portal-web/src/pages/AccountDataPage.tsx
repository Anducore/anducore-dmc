import { FormEvent, useState } from "react";
import { api, ApiError, errorMessage } from "../lib/api";
import { formatUnixMillis } from "../lib/format";
import { usePortalLang } from "../lib/i18n";
import type { Account, AccountDeletionResponse } from "../types";
import { Alert, Button, Panel, TextField } from "../components/ui";

function ExportDataPanel() {
  const { t } = usePortalLang();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function handleExport() {
    setLoading(true);
    setError("");
    setDone(false);
    try {
      // O arquivo é binário (ZIP) — o helper api() espera JSON, então a
      // requisição é feita diretamente com as mesmas credenciais de sessão.
      const response = await fetch("/api/v1/accounts/me/export", { credentials: "same-origin" });
      if (!response.ok) {
        const text = await response.text();
        let message = t("A exportação não pôde ser gerada.");
        try {
          const parsed = JSON.parse(text) as { message?: string };
          if (parsed.message) {
            message = parsed.message;
          }
        } catch {
          // mantém a mensagem genérica
        }
        throw new ApiError(response.status, "export_failed", message);
      }
      const blob = await response.blob();
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `anducore-conta-dados-${new Date().toISOString().slice(0, 10)}.zip`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      URL.revokeObjectURL(url);
      setDone(true);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível exportar os dados da conta.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <Panel title={t("Exportar dados")} description={t("Baixa um arquivo ZIP com os dados da conta em JSON: perfil, instalações, pedidos, assinaturas, concessões, códigos de ativação e eventos de auditoria. Dados fiscais e de pagamento são mantidos pelo provedor Paddle e não fazem parte desta exportação.")}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {done ? <div className="mb-4"><Alert variant="success">{t("Exportação gerada — verifique os downloads do navegador.")}</Alert></div> : null}
      <Button size="sm" variant="secondary" loading={loading} onClick={() => void handleExport()}>{t("Baixar exportação (ZIP)")}</Button>
    </Panel>
  );
}

function TrustedDevicesPanel() {
  const { t } = usePortalLang();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState(false);

  async function handleRevoke() {
    setLoading(true);
    setError("");
    setDone(false);
    try {
      await api("/accounts/me/trusted-browsers/revoke", { method: "POST" });
      setDone(true);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível revogar os dispositivos confiáveis.")));
    } finally {
      setLoading(false);
    }
  }

  return (
    <Panel title={t("Dispositivos confiáveis")} description={t("Ao entrar, você pode marcar um dispositivo como confiável para não informar o código MFA por 30 dias. Revogar esquece todos os dispositivos confiáveis — inclusive este — e o próximo login voltará a pedir o código do autenticador. Use se perder um dispositivo ou tiver marcado a opção em uma máquina compartilhada.")}>
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {done ? <div className="mb-4"><Alert variant="success">{t("Dispositivos confiáveis revogados — o próximo login pedirá o código MFA.")}</Alert></div> : null}
      <Button size="sm" variant="secondary" loading={loading} onClick={() => void handleRevoke()}>{t("Revogar todos os dispositivos confiáveis")}</Button>
    </Panel>
  );
}

function DeleteAccountPanel({ account, onDeleted }: { account: Account; onDeleted: () => void }) {
  const { t } = usePortalLang();
  const [showForm, setShowForm] = useState(false);
  const [confirmation, setConfirmation] = useState("");
  const [totpCode, setTotpCode] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  async function handleSubmit(event: FormEvent) {
    event.preventDefault();
    setError("");
    setLoading(true);
    try {
      await api<AccountDeletionResponse>("/accounts/me/deletion", {
        method: "POST",
        body: { confirmation: confirmation.trim(), totp_code: totpCode.trim() },
      });
      onDeleted();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível concluir o encerramento da conta.")));
      setLoading(false);
    }
  }

  return (
    <Panel title={t("Encerrar a conta")} description={t("Operação irreversível: assinaturas ativas são canceladas no fim do período já pago, sessões são revogadas e a conta é anonimizada imediatamente. Registros fiscais e operacionais exigidos por lei são retidos por 1 ano e depois apagados definitivamente.")}>
      {showForm ? (
        <form className="space-y-4 rounded-xl border border-red-500/30 bg-red-500/8 p-4" onSubmit={handleSubmit}>
          <div className="text-sm font-semibold text-red-100">{t("Confirmação de encerramento")}</div>
          <p className="text-sm leading-6 text-red-100/85">
            {t("A capacidade paga permanece até o fim do período vigente. Para continuar, digite o e-mail da conta ({email}) e o código MFA atual.", { email: account.email })}
          </p>
          {error ? <Alert variant="error">{error}</Alert> : null}
          <div className="grid gap-4 sm:grid-cols-[minmax(0,1fr)_12rem]">
            <TextField label={t("Digite o e-mail da conta")} type="email" autoComplete="off" required value={confirmation} onChange={(event) => setConfirmation(event.target.value)} />
            <TextField label={t("Código MFA")} inputMode="numeric" autoComplete="one-time-code" required value={totpCode} onChange={(event) => setTotpCode(event.target.value)} />
          </div>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" variant="danger" loading={loading} type="submit">{t("Encerrar conta definitivamente")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => setShowForm(false)}>{t("Voltar")}</Button>
          </div>
        </form>
      ) : (
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <p className="text-sm leading-6 text-slate-400">{t("Exporte os dados antes de encerrar, se quiser manter uma cópia.")}</p>
          <Button size="sm" variant="danger" onClick={() => setShowForm(true)}>{t("Solicitar encerramento")}</Button>
        </div>
      )}
    </Panel>
  );
}

export default function AccountDataPage({ account, onDeleted }: { account: Account; onDeleted: () => void }) {
  const { t } = usePortalLang();
  return (
    <div className="space-y-6">
      <Panel title={t("Dados da conta")} description={t("Privacidade por desenho: o portal mantém somente o necessário para operar a conta e o licenciamento.")}>
        <dl className="grid gap-4 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-500">{t("E-mail")}</dt>
            <dd className="mt-1 text-slate-200">{account.email}</dd>
          </div>
          <div>
            <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Conta criada em")}</dt>
            <dd className="mt-1 text-slate-200">{formatUnixMillis(account.created_at)}</dd>
          </div>
        </dl>
      </Panel>
      <ExportDataPanel />
      <TrustedDevicesPanel />
      <DeleteAccountPanel account={account} onDeleted={onDeleted} />
    </div>
  );
}
