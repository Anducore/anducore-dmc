import { useCallback, useEffect, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceConsentPolicyResponse } from "../types";
import { Alert, Button, Card, SelectField, TextField } from "./ui";

type ConsentMode = "disabled" | "notify" | "consent";
type PolicySelection = "inherit" | ConsentMode;

function consentModeLabel(mode: ConsentMode, t: (message: string) => string) {
  return {
    disabled: t("Desativada — acesso unattended sem aviso local"),
    notify: t("Indicar localmente sem bloquear"),
    consent: t("Exigir consentimento local"),
  }[mode];
}

export default function DeviceConsentPolicyPanel({ device }: { device: Device }) {
  const { t } = usePreferences();
  const [data, setData] = useState<DeviceConsentPolicyResponse | null>(null);
  const [selection, setSelection] = useState<PolicySelection>("inherit");
  const [customTimeout, setCustomTimeout] = useState("");
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");

  const load = useCallback(async () => {
    try {
      const response = await api<DeviceConsentPolicyResponse>(`/devices/${encodeURIComponent(device.id)}/consent-policy`);
      setData(response);
      setSelection(response.policy.inherited ? "inherit" : response.policy.override?.consent_mode ?? "inherit");
      const overrideTimeout = response.policy.override?.consent_timeout_seconds;
      setCustomTimeout(overrideTimeout != null ? String(overrideTimeout) : "");
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a política de consentimento."));
    } finally {
      setLoading(false);
    }
  }, [device.id, t]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  async function save() {
    setSaving(true);
    setFeedback("");
    try {
      if (selection === "inherit") {
        await api<DeviceConsentPolicyResponse>(`/devices/${encodeURIComponent(device.id)}/consent-policy`, { method: "DELETE" });
        setFeedback(t("Exceção removida. O dispositivo voltou a herdar a política do grupo ou a global."));
      } else {
        const body: { consent_mode: ConsentMode; consent_timeout_seconds?: number } = { consent_mode: selection };
        if (selection === "consent" && customTimeout.trim() !== "") {
          body.consent_timeout_seconds = Number(customTimeout);
        }
        await api<DeviceConsentPolicyResponse>(`/devices/${encodeURIComponent(device.id)}/consent-policy`, { method: "PUT", body });
        setFeedback(t("Política de consentimento do dispositivo atualizada."));
      }
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a política de consentimento."));
    } finally {
      setSaving(false);
    }
  }

  if (loading && !data) {
    return <div className="p-4"><Alert variant="info">{t("Carregando política de consentimento...")}</Alert></div>;
  }

  const dirty = data ? (selection !== (data.policy.inherited ? "inherit" : data.policy.override?.consent_mode ?? "inherit") || (selection === "consent" && customTimeout !== (data.policy.override?.consent_timeout_seconds != null ? String(data.policy.override.consent_timeout_seconds) : ""))) : false;

  return (
    <div className="min-h-0 flex-1 overflow-y-auto p-4">
      <Card className="max-w-3xl p-5">
        <h2 className="text-base font-semibold text-slate-100">{t("Política de consentimento local do dispositivo")}</h2>
        <p className="mt-2 text-sm leading-6 text-slate-400">
          {t("Define se terminal remoto, execução de comandos, captura e visualização de área de trabalho exigem autorização de um usuário presente neste dispositivo, são apenas indicados localmente ou ocorrem sem aviso. Servidores não supervisionados e terminais de monitoração em locais inacessíveis não têm quem consinta; use a exceção por dispositivo para esses casos sem abrir mão da proteção no restante do parque. A exceção do dispositivo prevalece sobre a do grupo e esta sobre a política global.")}
        </p>

        {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
        {feedback ? <div className="mt-4"><Alert variant="success">{feedback}</Alert></div> : null}

        {data ? (
          <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/60 p-3 text-sm text-slate-300">
            <div className="flex flex-wrap gap-x-6 gap-y-1">
              <span>
                <span className="text-slate-500">{t("Política global do servidor")}: </span>
                {consentModeLabel(data.global.consent_mode, t)}
                {data.global.consent_mode === "consent" ? ` — ${data.global.consent_timeout_seconds}s` : ""}
              </span>
              {data.policy.group ? (
                <span>
                  <span className="text-slate-500">{t("Grupo {name}", { name: data.policy.group.group_name })}: </span>
                  {consentModeLabel(data.policy.group.consent_mode, t)}
                  {data.policy.group.consent_mode === "consent" ? ` — ${data.policy.group.consent_timeout_seconds ?? data.global.consent_timeout_seconds}s` : ""}
                </span>
              ) : null}
              <span>
                <span className="text-slate-500">{t("Vigente neste dispositivo")}: </span>
                <span className="font-medium text-cyan-200">
                  {consentModeLabel(data.policy.effective.consent_mode, t)}
                  {data.policy.effective.consent_mode === "consent" ? ` — ${data.policy.effective.consent_timeout_seconds}s` : ""}
                </span>
                {data.policy.source === "device" ? (
                  <span className="text-amber-300"> ({t("exceção própria")})</span>
                ) : data.policy.source === "group" ? (
                  <span className="text-slate-500"> ({t("herdada do grupo")})</span>
                ) : (
                  <span className="text-slate-500"> ({t("herdada da política global")})</span>
                )}
              </span>
            </div>
          </div>
        ) : null}

        <div className="mt-4 grid gap-4 md:grid-cols-2">
          <SelectField
            label={t("Política deste dispositivo")}
            value={selection}
            disabled={saving}
            onChange={(event) => setSelection(event.target.value as PolicySelection)}
            hint={t("A exceção por dispositivo prevalece sobre a política do grupo e a global, e é registrada em auditoria. Agentes anteriores a 0.2.24 não suportam indicação/consentimento e são bloqueados enquanto esses modos estiverem vigentes. No modo Desativada (unattended) cada operador ainda precisa da permissão Acesso não supervisionado, e a visualização de área de trabalho sem nenhuma indicação local exige agente 0.8.4 ou superior.")}
          >
            <option value="inherit">{t("Herdar a política do grupo ou a global")}</option>
            <option value="disabled">{t("Desativada — acesso unattended sem aviso local")}</option>
            <option value="notify">{t("Indicar localmente sem bloquear")}</option>
            <option value="consent">{t("Exigir consentimento local")}</option>
          </SelectField>
          <TextField
            label={t("Tempo limite do consentimento deste dispositivo")}
            type="number"
            min={15}
            max={120}
            value={customTimeout}
            disabled={saving || selection !== "consent"}
            placeholder={data ? String(data.policy.group?.consent_timeout_seconds ?? data.global.consent_timeout_seconds) : "60"}
            onChange={(event) => setCustomTimeout(event.target.value)}
            hint={t("Em branco herda o tempo limite do grupo ou da política global. Entre 15 e 120 segundos quando preenchido.")}
          />
        </div>

        <div className="mt-5 flex items-center gap-3">
          <Button type="button" loading={saving} disabled={saving || !dirty} onClick={() => void save()}>
            {selection === "inherit" && data && !data.policy.inherited ? t("Remover exceção e herdar") : t("Salvar política do dispositivo")}
          </Button>
          {data && !data.policy.inherited && selection !== "inherit" ? (
            <button
              type="button"
              className="text-xs text-slate-400 underline decoration-slate-600 underline-offset-2 transition hover:text-slate-200"
              disabled={saving}
              onClick={() => setSelection("inherit")}
            >
              {t("Voltar a herdar a política do grupo ou a global")}
            </button>
          ) : null}
        </div>
      </Card>
    </div>
  );
}
