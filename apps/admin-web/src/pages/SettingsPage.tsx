import { useEffect, useState } from "react";
import { api } from "../lib/api";
import ProfileSettingsPanel from "../components/ProfileSettingsPanel";
import UserManagementPanel from "../components/UserManagementPanel";
import { formatTimestamp } from "../lib/format";
import type { InterfaceLanguage, InterfaceTheme, UserInterfacePreferences } from "../lib/i18n";
import { usePreferences } from "../lib/preferences";
import type { ServerSettings, ServerSettingsResponse, ServerUpdateResponse, ServerUpdateState, UserInterfacePreferencesResponse } from "../types";
import { Alert, Button, ConfirmDialog, PageHeader, Panel, SelectField, StatusBadge, TextField } from "../components/ui";
import GlobalUninstallProtectionSection from "../components/GlobalUninstallProtectionSection";

const serverChangelogUrl = "https://portal.anducore.com/#/evolucao";

function serverUpdatePlatformText(state: ServerUpdateState) {
  const osType = state.platform_os || state.update?.os_type || "";
  const arch = state.platform_arch || state.update?.arch || "";
  if (osType === "windows" && arch === "x64") {
    return "Windows x64";
  }
  if (osType === "linux" && (arch === "amd64" || arch === "arm64")) {
    return `Linux ${arch}`;
  }
  return [osType, arch].filter(Boolean).join(" ") || "plataforma desconhecida";
}

function updateStatusTone(status: ServerUpdateState["status"]) {
  switch (status) {
    case "available":
      return "warning" as const;
    case "downloading":
    case "installing":
      return "info" as const;
    case "failed":
    case "unsupported":
      return "error" as const;
    case "current":
      return "success" as const;
    default:
      return "neutral" as const;
  }
}

export default function SettingsPage({ isAdmin, currentUserId }: { isAdmin: boolean; currentUserId: string }) {
  const { preferences, setPreferences, t } = usePreferences();
  const [saving, setSaving] = useState(false);
  const [serverSettings, setServerSettings] = useState<ServerSettings | null>(null);
  const [loadingServerSettings, setLoadingServerSettings] = useState(isAdmin);
  const [savingServerSettings, setSavingServerSettings] = useState(false);
  const [serverUpdate, setServerUpdate] = useState<ServerUpdateState | null>(null);
  const [loadingServerUpdate, setLoadingServerUpdate] = useState(isAdmin);
  const [checkingServerUpdate, setCheckingServerUpdate] = useState(false);
  const [applyingServerUpdate, setApplyingServerUpdate] = useState(false);
  const [confirmingServerUpdate, setConfirmingServerUpdate] = useState(false);
  const [confirmingRestart, setConfirmingRestart] = useState(false);
  const [restartingServer, setRestartingServer] = useState(false);
  const [restartWaiting, setRestartWaiting] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function loadServerUpdate() {
    const response = await api<ServerUpdateResponse>("/server-update");
    setServerUpdate(response.server_update);
  }

  useEffect(() => {
    if (!isAdmin) {
      return;
    }
    let cancelled = false;
    setLoadingServerSettings(true);
    setLoadingServerUpdate(true);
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
    api<ServerUpdateResponse>("/server-update")
      .then((response) => {
        if (!cancelled) {
          setServerUpdate(response.server_update);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o estado de atualização do servidor."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingServerUpdate(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [isAdmin, t]);

  useEffect(() => {
    if (!isAdmin || !serverUpdate || (serverUpdate.status !== "downloading" && serverUpdate.status !== "installing")) {
      return;
    }
    const interval = window.setInterval(() => {
      void loadServerUpdate().catch(() => undefined);
    }, 4000);
    return () => window.clearInterval(interval);
  }, [isAdmin, serverUpdate?.status]);

  async function savePreferences(nextPreferences: UserInterfacePreferences) {
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const response = await api<UserInterfacePreferencesResponse>("/users/me/preferences", {
        method: "PUT",
        body: nextPreferences,
      });
      setPreferences(response.preferences);
      setNotice("Preferências salvas.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar as preferências."));
    } finally {
      setSaving(false);
    }
  }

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

  async function checkServerUpdate() {
    setCheckingServerUpdate(true);
    setError("");
    setNotice("");
    try {
      const response = await api<ServerUpdateResponse>("/server-update/check", { method: "POST", body: {} });
      setServerUpdate(response.server_update);
      setNotice(response.server_update.status === "available" ? "Nova versão do servidor encontrada." : "Verificação de atualização concluída.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível verificar atualizações do servidor."));
      await loadServerUpdate().catch(() => undefined);
    } finally {
      setCheckingServerUpdate(false);
    }
  }

  async function applyServerUpdate() {
    if (!serverUpdate?.update) {
      return;
    }
    const targetVersion = serverUpdate.update.version;
    setApplyingServerUpdate(true);
    setError("");
    setNotice("");
    try {
      const response = await api<ServerUpdateResponse>("/server-update/apply", {
        method: "POST",
        body: { version: targetVersion },
      });
      setServerUpdate(response.server_update);
      window.dispatchEvent(new Event("dmc:server-update-started"));
      setNotice("Atualização iniciada. Acompanhe o progresso na interface; ao final será necessário recarregar a página.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a atualização do servidor."));
      await loadServerUpdate().catch(() => undefined);
    } finally {
      setApplyingServerUpdate(false);
    }
  }

  function changeLanguage(language: InterfaceLanguage) {
    void savePreferences({ ...preferences, language });
  }

  function changeTheme(theme: InterfaceTheme) {
    void savePreferences({ ...preferences, theme });
  }

  function changeAgentAutoUpdate(enabled: boolean) {
    if (!serverSettings) {
      return;
    }
    void saveServerSettings({ ...serverSettings, agent_auto_update: enabled });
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

  function serverUpdateStatusText(status: ServerUpdateState["status"]) {
    switch (status) {
      case "available":
        return t("Atualização disponível");
      case "downloading":
        return t("Baixando atualização");
      case "installing":
        return t("Instalando atualização");
      case "failed":
        return t("Falha na atualização");
      case "unsupported":
        return t("Plataforma não suportada");
      case "current":
        return t("Servidor atualizado");
      default:
        return t("Ainda não verificado");
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Configurações")}
        description={t("Gerencie preferências do usuário logado e configurações gerais da instalação.")}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{t(notice)}</Alert> : null}

      <Panel
        title={t("Preferências do usuário")}
        description={t("Estas opções são salvas na conta do usuário logado e aplicadas à interface administrativa.")}
      >
        <div className="grid gap-4 md:grid-cols-2">
          <SelectField
            label={t("Idioma da interface")}
            value={preferences.language}
            disabled={saving}
            onChange={(event) => changeLanguage(event.target.value as InterfaceLanguage)}
          >
            <option value="pt-BR">Português (Brasil)</option>
            <option value="en">English</option>
          </SelectField>
          <SelectField
            label={t("Tema")}
            value={preferences.theme}
            disabled={saving}
            onChange={(event) => changeTheme(event.target.value as InterfaceTheme)}
          >
            <option value="dark">{t("Escuro")}</option>
            <option value="light">{t("Claro")}</option>
            <option value="system">{t("Sistema")}</option>
          </SelectField>
        </div>
      </Panel>

      <ProfileSettingsPanel />

      {isAdmin ? <UserManagementPanel currentUserId={currentUserId} /> : null}

      <Panel
        title={t("Configurações do servidor")}
        description={t("Esta configuração se aplica a toda a instalação, não apenas ao usuário logado.")}
      >
        {!isAdmin ? (
          <Alert variant="info">{t("Apenas administradores podem ver e alterar configurações gerais do servidor.")}</Alert>
        ) : loadingServerSettings ? (
          <p className="text-sm text-slate-400">{t("Carregando configurações do servidor...")}</p>
        ) : (
          <div className="divide-y divide-slate-800">
            <label className="flex cursor-pointer items-start gap-3 py-1 transition">
              <input
                type="checkbox"
                className="mt-0.5 h-4 w-4 rounded border-slate-600 bg-slate-950 accent-cyan-400 disabled:cursor-not-allowed disabled:opacity-60"
                checked={serverSettings?.agent_auto_update ?? false}
                disabled={savingServerSettings || !serverSettings}
                onChange={(event) => changeAgentAutoUpdate(event.target.checked)}
              />
              <span>
                <span className="block text-sm font-medium text-slate-100">{t("Atualização automática dos agentes")}</span>
                <span className="mt-1 block text-xs leading-5 text-slate-400">
                  {t("Quando ativada, agentes Windows aprovados e compatíveis são atualizados automaticamente ao se conectarem, ou ao serem aprovados enquanto já estiverem conectados, se houver uma versão mais recente disponível no servidor.")}
                </span>
                <span className="mt-1 block text-[11px] text-slate-500">{t("Esta opção fica desativada por padrão em novas instalações.")}</span>
              </span>
            </label>

            <section className="py-4">
              <h3 className="text-sm font-medium text-slate-100">{t("Indicação e consentimento local")}</h3>
              <p className="mt-1 max-w-3xl text-xs leading-5 text-slate-400">
                {t("Controla se terminal remoto e execução de comandos são apenas sinalizados na sessão gráfica local ou exigem autorização explícita de um usuário presente no dispositivo. Em modo de consentimento, ausência de resposta, recusa, ausência de sessão gráfica ou indisponibilidade do mecanismo local negam a operação.")}
              </p>
              <div className="mt-4 grid gap-4 md:grid-cols-2">
                <SelectField
                  label={t("Política para terminal e comandos")}
                  value={serverSettings?.remote_access_consent_mode ?? "disabled"}
                  disabled={savingServerSettings || !serverSettings}
                  onChange={(event) => changeRemoteAccessConsentMode(event.target.value as ServerSettings["remote_access_consent_mode"])}
                  hint={t("A política exige agente 0.2.24 ou superior; agentes mais antigos são bloqueados enquanto ela estiver ativa para evitar contorno silencioso.")}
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

            <section className="py-4">
              <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
                <div>
                  <h3 className="text-sm font-medium text-slate-100">{t("Atualização do servidor")}</h3>
                  <p className="mt-1 max-w-2xl text-xs leading-5 text-slate-400">
                    {t("O servidor consulta periodicamente o portal comercial usando a credencial da instalação. Novos pacotes são aceitos somente quando assinados com Ed25519 e confirmados por SHA-256 e tamanho antes da instalação.")}
                  </p>
                </div>
                {serverUpdate ? <StatusBadge tone={updateStatusTone(serverUpdate.status)}>{serverUpdateStatusText(serverUpdate.status)}</StatusBadge> : null}
              </div>

              {loadingServerUpdate ? <p className="mt-3 text-sm text-slate-400">{t("Carregando estado de atualização...")}</p> : null}

              {serverUpdate ? (
                <div className="mt-4 space-y-3">
                  <dl className="grid gap-3 text-sm sm:grid-cols-3">
                    <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
                      <dt className="text-[11px] uppercase tracking-wide text-slate-500">{t("Versão atual")}</dt>
                      <dd className="mt-1 font-medium text-slate-100">{serverUpdate.current_version}</dd>
                    </div>
                    <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
                      <dt className="text-[11px] uppercase tracking-wide text-slate-500">{t("Última verificação")}</dt>
                      <dd className="mt-1 font-medium text-slate-100">{serverUpdate.last_checked_at ? formatTimestamp(serverUpdate.last_checked_at) : t("Nunca")}</dd>
                    </div>
                    <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
                      <dt className="text-[11px] uppercase tracking-wide text-slate-500">{t("Canal")}</dt>
                      <dd className="mt-1 font-medium text-slate-100">stable • {serverUpdatePlatformText(serverUpdate)}</dd>
                    </div>
                  </dl>

                  {serverUpdate.status === "available" && serverUpdate.update ? (
                    <Alert variant="info">
                      {t("A versão {version} está disponível. Ao confirmar, o servidor baixará o pacote assinado, criará um backup local criptografado de contingência, executará o instalador e reiniciará o serviço automaticamente.", { version: serverUpdate.update.version })}
                    </Alert>
                  ) : null}
                  {serverUpdate.status === "downloading" || serverUpdate.status === "installing" ? (
                    <Alert variant="info">
                      {t("A atualização está em andamento. A interface pode ficar temporariamente indisponível enquanto o serviço é substituído e reiniciado.")}
                    </Alert>
                  ) : null}
                  {(serverUpdate.status === "failed" || serverUpdate.status === "available") && serverUpdate.last_error ? <Alert variant="error">{serverUpdate.last_error}</Alert> : null}
                  {serverUpdate.status === "unsupported" ? <Alert variant="info">{serverUpdate.last_error || t("A autoatualização do servidor não é suportada nesta plataforma.")}</Alert> : null}
                  {serverUpdate.last_completed_version ? (
                    <p className="text-xs text-emerald-300">
                      {t("Última atualização concluída: {version} em {date}.", { version: serverUpdate.last_completed_version, date: serverUpdate.last_completed_at ? formatTimestamp(serverUpdate.last_completed_at) : t("data desconhecida") })}
                    </p>
                  ) : null}

                  <div className="flex flex-wrap items-center gap-2">
                    <Button type="button" variant="secondary" size="sm" loading={checkingServerUpdate} disabled={applyingServerUpdate || serverUpdate.status === "downloading" || serverUpdate.status === "installing"} onClick={() => void checkServerUpdate()}>
                      {t("Verificar agora")}
                    </Button>
                    {serverUpdate.status === "available" && serverUpdate.update ? (
                      <>
                        <Button type="button" size="sm" loading={applyingServerUpdate} disabled={checkingServerUpdate} onClick={() => setConfirmingServerUpdate(true)}>
                          {t("Atualizar para {version}", { version: serverUpdate.update.version })}
                        </Button>
                        <a
                          className="inline-flex min-h-10 items-center justify-center gap-1.5 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 text-xs font-medium text-slate-200 transition hover:border-slate-500 hover:bg-slate-800 focus:outline-none focus:ring-2 focus:ring-cyan-300/60 sm:min-h-8 sm:px-2.5 sm:py-1.5"
                          href={serverChangelogUrl}
                          target="_blank"
                          rel="noreferrer"
                        >
                          {t("Ver novidades da versão")}
                        </a>
                      </>
                    ) : null}
                  </div>
                </div>
              ) : null}
            </section>

            <section className="py-4">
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

      {confirmingServerUpdate && serverUpdate?.update ? (
        <ConfirmDialog
          title={t("Atualizar servidor")}
          description={t("Atualizar este servidor DMC da versão {current} para {target}? O serviço será reiniciado e a interface ficará indisponível por alguns instantes.", { current: serverUpdate.current_version, target: serverUpdate.update.version })}
          confirmLabel={t("Atualizar servidor")}
          onConfirm={() => {
            setConfirmingServerUpdate(false);
            void applyServerUpdate();
          }}
          onCancel={() => setConfirmingServerUpdate(false)}
        />
      ) : null}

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
