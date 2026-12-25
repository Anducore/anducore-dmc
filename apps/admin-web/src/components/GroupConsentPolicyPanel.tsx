import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DeviceGroupConsentPolicyResponse } from "../types";
import { Alert, Button, SelectField, TextField } from "./ui";

type ConsentMode = "disabled" | "notify" | "consent";
type PolicySelection = "inherit" | ConsentMode;

function consentModeLabel(mode: ConsentMode, t: (message: string) => string) {
  return {
    disabled: t("Desativada — acesso unattended sem aviso local"),
    notify: t("Indicar localmente sem bloquear"),
    consent: t("Exigir consentimento local"),
  }[mode];
}

// Política de consentimento local de um grupo de dispositivos: prevalece sobre
// a política global para todos os membros e perde somente para a exceção
// individual de cada dispositivo. Em dispositivos pertencentes a vários grupos
// com política, vale o modo mais protetivo do usuário local e, em empate, o
// menor tempo limite definido.
export default function GroupConsentPolicyPanel({ groupId }: { groupId: string }) {
  const { t } = usePreferences();
  const [data, setData] = useState<DeviceGroupConsentPolicyResponse | null>(null);
  const [selection, setSelection] = useState<PolicySelection>("inherit");
  const [customTimeout, setCustomTimeout] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");

  const load = useCallback(async () => {
    try {
      const response = await api<DeviceGroupConsentPolicyResponse>(`/device-groups/${encodeURIComponent(groupId)}/consent-policy`);
      setData(response);
      setSelection(response.policy.inherited ? "inherit" : response.policy.override?.consent_mode ?? "inherit");
      const overrideTimeout = response.policy.override?.consent_timeout_seconds;
      setCustomTimeout(overrideTimeout != null ? String(overrideTimeout) : "");
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a política de consentimento do grupo."));
    } finally {
      setLoading(false);
    }
  }, [groupId, t]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  async function save() {
    setSaving(true);
    setFeedback("");
    try {
      if (selection === "inherit") {
        await api<DeviceGroupConsentPolicyResponse>(`/device-groups/${encodeURIComponent(groupId)}/consent-policy`, { method: "DELETE" });
        setFeedback(t("Exceção removida. Os membros do grupo voltaram a herdar a política global do servidor."));
      } else {
        const body: { consent_mode: ConsentMode; consent_timeout_seconds?: number } = { consent_mode: selection };
        if (selection === "consent" && customTimeout.trim() !== "") {
          body.consent_timeout_seconds = Number(customTimeout);
        }
        await api<DeviceGroupConsentPolicyResponse>(`/device-groups/${encodeURIComponent(groupId)}/consent-policy`, { method: "PUT", body });
        setFeedback(t("Política de consentimento do grupo atualizada."));
      }
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a política de consentimento do grupo."));
    } finally {
      setSaving(false);
    }
  }

  if (loading && !data) {
    return <p className="text-sm text-slate-400">{t("Carregando política de consentimento do grupo...")}</p>;
  }

  const dirty = data ? (selection !== (data.policy.inherited ? "inherit" : data.policy.override?.consent_mode ?? "inherit") || (selection === "consent" && customTimeout !== (data.policy.override?.consent_timeout_seconds != null ? String(data.policy.override.consent_timeout_seconds) : ""))) : false;

  return (
    <div className="space-y-3">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {feedback ? <Alert variant="success">{feedback}</Alert> : null}
      {data ? (
        <div className="rounded-md border border-slate-800 bg-slate-950/60 p-3 text-sm text-slate-300">
          <div className="flex flex-wrap gap-x-6 gap-y-1">
            <span>
              <span className="text-slate-500">{t("Política global do servidor")}: </span>
              {consentModeLabel(data.global.consent_mode, t)}
              {data.global.consent_mode === "consent" ? ` — ${data.global.consent_timeout_seconds}s` : ""}
            </span>
            <span>
              <span className="text-slate-500">{t("Política deste grupo")}: </span>
              <span className="font-medium text-cyan-200">
                {consentModeLabel(data.policy.override?.consent_mode ?? data.global.consent_mode, t)}
                {(data.policy.override?.consent_mode ?? data.global.consent_mode) === "consent" ? ` — ${data.policy.override?.consent_timeout_seconds ?? data.global.consent_timeout_seconds}s` : ""}
              </span>
              {data.policy.inherited ? <span className="text-slate-500"> ({t("herdada")})</span> : <span className="text-amber-300"> ({t("exceção própria")})</span>}
            </span>
          </div>
        </div>
      ) : null}
      <div className="grid gap-4 md:grid-cols-2">
        <SelectField
          label={t("Política de consentimento do grupo")}
          value={selection}
          disabled={saving}
          onChange={(event) => setSelection(event.target.value as PolicySelection)}
          hint={t("A exceção por grupo prevalece sobre a política global e perde somente para a exceção individual do dispositivo; toda alteração é auditada. Em dispositivos de vários grupos com política, vale o modo mais protetivo do usuário local. Agentes anteriores a 0.2.24 não suportam indicação/consentimento e são bloqueados enquanto esses modos estiverem vigentes.")}
        >
          <option value="inherit">{t("Herdar a política global do servidor")}</option>
          <option value="disabled">{t("Desativada — acesso unattended sem aviso local")}</option>
          <option value="notify">{t("Indicar localmente sem bloquear")}</option>
          <option value="consent">{t("Exigir consentimento local")}</option>
        </SelectField>
        <TextField
          label={t("Tempo limite do consentimento do grupo")}
          type="number"
          min={15}
          max={120}
          value={customTimeout}
          disabled={saving || selection !== "consent"}
          placeholder={data ? String(data.global.consent_timeout_seconds) : "60"}
          onChange={(event) => setCustomTimeout(event.target.value)}
          hint={t("Em branco herda o tempo limite global. Entre 15 e 120 segundos quando preenchido.")}
        />
      </div>
      <div className="flex items-center gap-3">
        <Button type="button" loading={saving} disabled={saving || !dirty} onClick={() => void save()}>
          {selection === "inherit" && data && !data.policy.inherited ? t("Remover exceção e herdar global") : t("Salvar política do grupo")}
        </Button>
        {data && !data.policy.inherited && selection !== "inherit" ? (
          <button
            type="button"
            className="text-xs text-slate-400 underline decoration-slate-600 underline-offset-2 transition hover:text-slate-200"
            disabled={saving}
            onClick={() => setSelection("inherit")}
          >
            {t("Voltar a herdar a política global")}
          </button>
        ) : null}
      </div>
    </div>
  );
}
