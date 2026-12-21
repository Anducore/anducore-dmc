import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceUninstallProtectionResponse, RemoteUninstallOperation } from "../types";
import { Alert, Button, Card, PromptDialog } from "./ui";
import UninstallPasswordManager from "./UninstallPasswordManager";

function remoteUninstallStateLabel(state: string, t: (message: string) => string) {
  switch (state) {
    case "sent":
      return t("Comando enviado — aguardando confirmação do agente");
    case "started":
      return t("Desinstalação iniciada no dispositivo");
    case "failed":
      return t("Falha na desinstalação remota");
    default:
      return state;
  }
}

export default function DeviceUninstallProtectionPanel({ device }: { device: Device }) {
  const { t } = usePreferences();
  const [data, setData] = useState<DeviceUninstallProtectionResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");
  const [promptUninstall, setPromptUninstall] = useState(false);
  const [operation, setOperation] = useState<RemoteUninstallOperation | null>(null);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const load = useCallback(async () => {
    try {
      const response = await api<DeviceUninstallProtectionResponse>(`/devices/${encodeURIComponent(device.id)}/uninstall-protection`);
      setData(response);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a proteção de desinstalação."));
    } finally {
      setLoading(false);
    }
  }, [device.id, t]);

  useEffect(() => {
    setLoading(true);
    void load();
  }, [load]);

  useEffect(() => () => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
    }
  }, []);

  function watchOperation(current: RemoteUninstallOperation) {
    setOperation(current);
    if (pollRef.current) {
      clearInterval(pollRef.current);
    }
    pollRef.current = setInterval(async () => {
      try {
        const response = await api<{ operation: RemoteUninstallOperation }>(`/devices/${encodeURIComponent(device.id)}/remote-uninstall/${encodeURIComponent(current.id)}`);
        setOperation(response.operation);
        if (response.operation.state !== "sent" && pollRef.current) {
          clearInterval(pollRef.current);
          pollRef.current = null;
        }
      } catch {
        if (pollRef.current) {
          clearInterval(pollRef.current);
          pollRef.current = null;
        }
      }
    }, 2000);
  }

  async function setPassword(password: string) {
    setBusy(true);
    setFeedback("");
    try {
      await api<DeviceUninstallProtectionResponse>(`/devices/${encodeURIComponent(device.id)}/uninstall-password`, { method: "PUT", body: { password } });
      setFeedback(t("Senha de desinstalação do dispositivo atualizada. Agentes online recebem a nova configuração imediatamente; os demais na próxima conexão."));
      await load();
      return true;
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível definir a senha de desinstalação."));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function removePassword() {
    setBusy(true);
    setFeedback("");
    try {
      await api<DeviceUninstallProtectionResponse>(`/devices/${encodeURIComponent(device.id)}/uninstall-password`, { method: "DELETE" });
      setFeedback(t("Senha individual do dispositivo removida."));
      await load();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a senha de desinstalação."));
    } finally {
      setBusy(false);
    }
  }

  async function requestRemoteUninstall() {
    setBusy(true);
    setError("");
    try {
      const response = await api<{ operation: RemoteUninstallOperation }>(`/devices/${encodeURIComponent(device.id)}/remote-uninstall`, { method: "POST", body: { confirmation: "DESINSTALAR" } });
      watchOperation(response.operation);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível enviar a desinstalação remota."));
    } finally {
      setBusy(false);
    }
  }

  if (loading && !data) {
    return <div className="p-4"><Alert variant="info">{t("Carregando proteção de desinstalação...")}</Alert></div>;
  }

  const protection = data?.protection;
  const online = device.status === "online";

  return (
    <div className="min-h-0 flex-1 overflow-y-auto p-4">
      <div className="grid max-w-4xl gap-4">
        <Card className="p-5">
          <h2 className="text-base font-semibold text-slate-100">{t("Proteção contra desinstalação")}</h2>
          <p className="mt-2 text-sm leading-6 text-slate-400">
            {t("Quando protegido, o agente exige senha para ser desinstalado pelos fluxos normais da plataforma. A proteção efetiva é a união dos níveis: senha global do servidor, senhas dos grupos dos quais o dispositivo é membro e senha individual — qualquer uma delas autoriza a desinstalação. Agentes offline continuam aplicando a última configuração recebida. Administradores locais com conhecimento técnico ainda podem remover o software fora do fluxo normal; a proteção barre a desinstalação casual e o fluxo padrão.")}
          </p>

          {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
          {feedback ? <div className="mt-4"><Alert variant="success">{feedback}</Alert></div> : null}

          {protection ? (
            <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/60 p-3 text-sm text-slate-300">
              <div className="flex flex-wrap gap-x-6 gap-y-1">
                <span>
                  <span className="text-slate-500">{t("Vigente neste dispositivo")}: </span>
                  {protection.protected ? (
                    <span className="font-medium text-cyan-200">{t("Protegido — desinstalação local exige senha")}</span>
                  ) : (
                    <span className="font-medium text-slate-300">{t("Sem proteção — administrador local pode desinstalar")}</span>
                  )}
                </span>
              </div>
              {protection.protected ? (
                <div className="mt-2 text-xs text-slate-500">
                  {t("Senhas válidas")}: {[
                    protection.sources.global ? t("global") : null,
                    protection.sources.groups.length > 0 ? t("grupo(s) {names}", { names: protection.sources.groups.join(", ") }) : null,
                    protection.sources.device ? t("individual do dispositivo") : null,
                  ].filter(Boolean).join(" · ")}
                </div>
              ) : null}
            </div>
          ) : null}

          {protection ? (
            <div className="mt-5">
              <h3 className="text-sm font-medium text-slate-100">{t("Senha individual do dispositivo")}</h3>
              <div className="mt-3">
                <UninstallPasswordManager
                  view={protection.override ?? { active: false }}
                  busy={busy}
                  onSet={setPassword}
                  onRemove={removePassword}
                />
              </div>
            </div>
          ) : null}
        </Card>

        <Card className="border-red-900/50 p-5">
          <h2 className="text-base font-semibold text-red-200">{t("Desinstalação remota do agente")}</h2>
          <p className="mt-2 text-sm leading-6 text-slate-400">
            {t("Remove o agente deste dispositivo por decisão administrativa, sem exigir a senha local — a autorização é a do servidor. O agente precisa estar online na versão 0.7.0 ou superior. A operação é irreversível pelo console: para devolver o dispositivo à gestão será preciso reinstalar o agente na máquina. Os dados de identidade local são preservados conforme o comportamento padrão da plataforma, permitindo reinstalação futura.")}
          </p>

          {operation ? (
            <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/60 p-3 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-slate-500">{t("Última operação")}:</span>
                <span className={operation.state === "failed" ? "font-medium text-red-300" : "font-medium text-cyan-200"}>
                  {remoteUninstallStateLabel(operation.state, t)}
                </span>
              </div>
              {operation.error ? <div className="mt-1 text-xs text-red-300">{operation.error}</div> : null}
              {operation.state === "started" ? (
                <div className="mt-2 text-xs text-slate-500">{t("O dispositivo ficará offline permanentemente assim que o desinstalador concluir. O registro pode ser removido do servidor quando desejado.")}</div>
              ) : null}
            </div>
          ) : null}

          <div className="mt-4">
            <Button type="button" variant="danger" size="sm" loading={busy} disabled={busy || !online || (operation?.state === "sent")} onClick={() => setPromptUninstall(true)}>
              {t("Desinstalar agente remotamente")}
            </Button>
            {!online ? <span className="ml-3 text-xs text-slate-500">{t("Disponível somente com o agente online.")}</span> : null}
          </div>
        </Card>
      </div>

      {promptUninstall ? (
        <PromptDialog
          title={t("Confirmar desinstalação remota")}
          description={t("Esta ação remove definitivamente o agente de {name}. Digite DESINSTALAR para confirmar.", { name: device.name || device.hostname || device.id })}
          label={t("Confirmação")}
          inputType="text"
          destructive
          confirmLabel={t("Desinstalar agente")}
          validate={(value) => value === "DESINSTALAR" ? "" : t("Digite exatamente DESINSTALAR para confirmar.")}
          onCancel={() => setPromptUninstall(false)}
          onSubmit={() => {
            setPromptUninstall(false);
            void requestRemoteUninstall();
          }}
        />
      ) : null}
    </div>
  );
}
