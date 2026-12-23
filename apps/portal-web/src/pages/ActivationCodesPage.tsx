import { FormEvent, useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { activationCodeState, formatUnixMillis } from "../lib/format";
import { usePortalLang } from "../lib/i18n";
import type { ActivationCodeInfo, ActivationCodeListResponse, CreatedActivationCode } from "../types";
import { Alert, Badge, Button, LoadingBlock, Panel, SelectField, TextField } from "../components/ui";

export default function ActivationCodesPage() {
  const { t } = usePortalLang();
  const [codes, setCodes] = useState<ActivationCodeInfo[]>([]);
  const [created, setCreated] = useState<CreatedActivationCode | null>(null);
  const [label, setLabel] = useState("");
  const [expiresInMinutes, setExpiresInMinutes] = useState("60");
  const [maxUses, setMaxUses] = useState("1");
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [error, setError] = useState("");
  const [copyMessage, setCopyMessage] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<ActivationCodeListResponse>("/activation-codes");
      setCodes(response.activation_codes);
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar os códigos.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function handleCreate(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    setCopyMessage("");
    try {
      const response = await api<CreatedActivationCode>("/activation-codes", {
        method: "POST",
        body: {
          label,
          expires_in_minutes: Number(expiresInMinutes),
          max_uses: Number(maxUses),
        },
      });
      setCreated(response);
      setLabel("");
      await load();
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível criar o código.")));
    } finally {
      setCreating(false);
    }
  }

  async function copyCreatedCode() {
    if (!created) {
      return;
    }
    try {
      await navigator.clipboard.writeText(created.code);
      setCopyMessage(t("Código copiado para a área de transferência."));
    } catch {
      setCopyMessage(t("Não foi possível copiar automaticamente; selecione e copie o código manualmente."));
    }
  }

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {created ? (
        <Alert variant="success">
          <div className="flex flex-col gap-3">
            <div>
              <div className="font-semibold">{t("Código criado com sucesso.")}</div>
              <div className="mt-1">{t("Copie agora. Por segurança, o valor completo não será exibido novamente neste portal.")}</div>
            </div>
            <code className="break-all rounded-lg bg-slate-950/80 px-3 py-2 text-base text-cyan-200">{created.code}</code>
            <div className="flex flex-wrap items-center gap-3">
              <Button size="sm" type="button" onClick={() => void copyCreatedCode()}>{t("Copiar código")}</Button>
              <span className="text-xs opacity-85">{t("Validade:")} {formatUnixMillis(created.expires_at)} · {t("usos máximos:")} {created.max_uses}</span>
            </div>
            {copyMessage ? <div className="text-xs">{copyMessage}</div> : null}
          </div>
        </Alert>
      ) : null}

      <Panel title={t("Gerar código de ativação")} description={t("O código permite que um servidor DMC vincule a instalação a esta conta. Use um código por instalação, salvo necessidade controlada de reuso.")}>
        <form className="grid gap-4 lg:grid-cols-[1fr_180px_150px_auto]" onSubmit={handleCreate}>
          <TextField label={t("Rótulo")} maxLength={120} placeholder={t("Ex.: servidor principal")} value={label} onChange={(event) => setLabel(event.target.value)} />
          <SelectField label={t("Validade")} value={expiresInMinutes} onChange={(event) => setExpiresInMinutes(event.target.value)}>
            <option value="60">{t("1 hora")}</option>
            <option value="360">{t("6 horas")}</option>
            <option value="1440">{t("24 horas")}</option>
            <option value="10080">{t("7 dias")}</option>
          </SelectField>
          <SelectField label={t("Usos")} value={maxUses} onChange={(event) => setMaxUses(event.target.value)}>
            <option value="1">{t("1 uso")}</option>
            <option value="2">{t("2 usos")}</option>
            <option value="5">{t("5 usos")}</option>
            <option value="10">{t("10 usos")}</option>
          </SelectField>
          <div className="flex items-end">
            <Button className="w-full lg:w-auto" loading={creating} type="submit">{t("Gerar")}</Button>
          </div>
        </form>
      </Panel>

      <Panel title={t("Códigos emitidos")} description={t("Apenas metadados são exibidos; o portal não recupera o valor secreto de códigos antigos.")} flush>
        {loading ? (
          <div className="p-5"><LoadingBlock message={t("Carregando códigos...")} /></div>
        ) : codes.length === 0 ? (
          <div className="m-5 rounded-xl border border-dashed border-slate-700 px-4 py-8 text-center text-sm text-slate-400">
            {t("Nenhum código emitido ainda.")}
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="min-w-full divide-y divide-slate-800 text-sm">
              <thead className="bg-slate-950/50 text-left text-xs uppercase tracking-wide text-slate-500">
                <tr>
                  <th className="px-5 py-3 font-medium">{t("Rótulo")}</th>
                  <th className="px-5 py-3 font-medium">{t("Estado")}</th>
                  <th className="px-5 py-3 font-medium">{t("Usos")}</th>
                  <th className="px-5 py-3 font-medium">{t("Expira")}</th>
                  <th className="px-5 py-3 font-medium">{t("Criado")}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-800">
                {codes.map((code) => {
                  const state = activationCodeState(code);
                  return (
                    <tr key={code.id} className="text-slate-300">
                      <td className="px-5 py-3.5">
                        <div className="font-medium text-slate-100">{code.label || t("Sem rótulo")}</div>
                        <div className="mt-0.5 text-xs text-slate-500">{code.id}</div>
                      </td>
                      <td className="px-5 py-3.5"><Badge tone={state.tone}>{t(state.label)}</Badge></td>
                      <td className="px-5 py-3.5">{code.use_count}/{code.max_uses}</td>
                      <td className="px-5 py-3.5">{formatUnixMillis(code.expires_at)}</td>
                      <td className="px-5 py-3.5 text-slate-400">{formatUnixMillis(code.created_at)}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
    </div>
  );
}
