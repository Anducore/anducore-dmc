import { useEffect, useState } from "react";
import { api } from "../../lib/api";
import { usePreferences } from "../../lib/preferences";
import type { ServerSettings, ServerSettingsResponse } from "../../types";
import GlobalUninstallProtectionSection from "../GlobalUninstallProtectionSection";
import { Alert, Button, ConfirmDialog, Panel, SelectField, TextField } from "../ui";

export default function ServerGeneralSettingsPanel() {
  const { t } = usePreferences();
  const [serverSettings, setServerSettings] = useState<ServerSettings | null>(null);
  const [loadingServerSettings, setLoadingServerSettings] = useState(true);
  const [savingServerSettings, setSavingServerSettings] = useState(false);
  const [confirmingRestart, setConfirmingRestart] = useState(false);
  const [restartingServer, setRestartingServer] = useState(false);
  const [restartWaiting, setRestartWaiting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let cancelled = false;
    setLoadingServerSettings(true);
    api<ServerSettingsResponse>("/server-settings")
      .then((response) => {
        if (!cancelled) {
          setServerSettings(response.settings);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar as configurações do servidor."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingServerSettings(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [t]);

  async function saveServerSettings(nextSettings: ServerSettings) {
    const previousSettings = serverSettings;
    setSavingServerSettings(true);
    setError("");
    setNotice("");
    setServerSettings(nextSettings);
    try {
      const response = await api<ServerSettingsResponse>("/server-settings", {
        method: "PUT",
        body: nextSettings,
      });
      setServerSettings(response.settings);
      setNotice("Configurações do servidor salvas.");
    } catch (cause) {
      setServerSettings(previousSettings);
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar as configurações do servidor."));
    } finally {
      setSavingServerSettings(false);
    }
  }

  function changeRemoteAccessConsentMode(mode: ServerSettings["remote_access_consent_mode"]) {
    if (!serverSettings) {
      return;
    }
    void saveServerSettings({ ...serverSettings, remote_access_consent_mode: mode });
  }

  function changeRemoteAccessConsentTimeout(value: string) {
    if (!serverSettings) {
      return;
    }
    const timeout = Number(value);
    if (!Number.isInteger(timeout) || timeout < 15 || timeout > 120) {
      return;
    }
    void saveServerSettings({ ...serverSettings, remote_access_consent_timeout_seconds: timeout });
  }

  async function restartServer() {
    setRestartingServer(true);
    setError("");
    setNotice("");
    try {
      await api("/server/restart", { method: "POST", body: {} });
      setRestartWaiting(true);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível reiniciar o servidor."));
      setRestartingServer(false);
    }
  }

  useEffect(() => {
    if (!restartWaiting) {
      return;
    }
    let sawDown = false;
    let attempts = 0;
    const interval = window.setInterval(() => {
      attempts += 1;
      void (async () => {
        try {
          const response = await fetch("/api/v1/health", { credentials: "same-origin", cache: "no-store" });
          if (!response.ok) {
            throw new Error("servidor indisponível");
          }
          if (sawDown) {
            window.location.reload();
          }
        } catch {
          sawDown = true;
        }
        if (attempts >= 90) {
          window.clearInterval(interval);
          setRestartWaiting(false);
          setRestartingServer(false);
          setError(t("O servidor não retornou dentro do tempo esperado. Verifique o estado do serviço manualmente no sistema operacional."));
        }
      })();
    }, 2000);
    return () => window.clearInterval(interval);
  }, [restartWaiting, t]);

  return (
    <div className="space-y-4">
      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{t(notice)}</Alert> : null}

      <Panel
        title={t("Configurações do servidor")}
        description={t("Estas configurações se aplicam a toda a instalação, não apenas ao usuário logado.")}
      >
        {loadingServerSettings ? (
          <p className="text-sm text-slate-400">{t("Carregando configurações do servidor...")}</p>
        ) : (
          <div className="divide-y divide-slate-800">
            <section className="py-4 first:pt-1">
              <h3 className="text-sm font-medium text-slate-100">{t("Indicação e consentimento local")}</h3>
              <p className="mt-1 max-w-3xl text-xs leading-5 text-slate-400">
                {t("Política global: controla se terminal remoto, execução de comandos e acesso à área de trabalho são apenas sinalizados na sessão gráfica local ou exigem autorização explícita de um usuário presente no dispositivo. É o nível mais amplo da cadeia — a política por grupo de dispositivos prevalece sobre ela e a exceção individual do dispositivo prevalece sobre ambas. Em modo de consentimento, ausência de resposta, recusa, ausência de sessão gráfica ou indisponibilidade do mecanismo local negam a operação.")}
              </p>
              <div className="mt-4 grid gap-4 md:grid-cols-2">
                <SelectField
                  label={t("Política global de consentimento")}
                  value={serverSettings?.remote_access_consent_mode ?? "disabled"}
                  disabled={savingServerSettings || !serverSettings}
                  onChange={(event) => changeRemoteAccessConsentMode(event.target.value as ServerSettings["remote_access_consent_mode"])}
                  hint={t("Indicar ou exigir consentimento exige agente 0.2.24 ou superior; agentes mais antigos são bloqueados enquanto esses modos estiverem vigentes para evitar contorno silencioso. Já a visualização de área de trabalho sem nenhuma indicação local (modo Desativada) exige agente 0.8.4 ou superior e a permissão Acesso não supervisionado por operador.")}
                >
                  <option value="disabled">{t("Desativada — acesso unattended sem aviso local")}</option>
                  <option value="notify">{t("Indicar localmente sem bloquear")}</option>
                  <option value="consent">{t("Exigir consentimento local")}</option>
                </SelectField>
                <TextField
                  label={t("Tempo limite do consentimento")}
                  type="number"
                  min={15}
                  max={120}
                  value={String(serverSettings?.remote_access_consent_timeout_seconds ?? 60)}
                  disabled={savingServerSettings || !serverSettings || serverSettings.remote_access_consent_mode !== "consent"}
                  onChange={(event) => changeRemoteAccessConsentTimeout(event.target.value)}
                  hint={t("Entre 15 e 120 segundos. O conteúdo do comando não é exibido localmente porque pode conter segredos.")}
                />
              </div>
            </section>

            <GlobalUninstallProtectionSection />

            <section className="py-4 last:pb-1">
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div>
                  <h3 className="text-sm font-medium text-slate-100">{t("Reiniciar o serviço do servidor")}</h3>
                  <p className="mt-1 max-w-2xl text-xs leading-5 text-slate-400">
                    {t("Reinicia o processo do servidor DMC usando o gerenciador de serviços do sistema operacional (serviço do Windows ou systemd no Linux). Tarefas em andamento, como lotes de implantação e transferências de arquivos, serão interrompidas e reconciliadas na volta. A interface ficará indisponível por alguns instantes e será recarregada automaticamente.")}
                  </p>
                </div>
                <Button type="button" variant="secondary" size="sm" loading={restartingServer && !restartWaiting} disabled={restartWaiting} onClick={() => setConfirmingRestart(true)}>
                  {t("Reiniciar servidor")}
                </Button>
              </div>
              {restartWaiting ? (
                <div className="mt-3">
                  <Alert variant="info">{t("O servidor está reiniciando. A página será recarregada automaticamente quando o serviço retornar.")}</Alert>
                </div>
              ) : null}
            </section>
          </div>
        )}
      </Panel>

      {confirmingRestart ? (
        <ConfirmDialog
          title={t("Reiniciar servidor")}
          description={t("Reiniciar agora o serviço do servidor DMC? Tarefas em andamento serão interrompidas e a interface ficará indisponível por alguns instantes.")}
          confirmLabel={t("Reiniciar servidor")}
          destructive
          onConfirm={() => {
            setConfirmingRestart(false);
            void restartServer();
          }}
          onCancel={() => setConfirmingRestart(false)}
        />
      ) : null}
    </div>
  );
}
