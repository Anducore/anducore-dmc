import { useEffect, useState } from "react";
import { api } from "../lib/api";
import type { InterfaceLanguage, InterfaceTheme, UserInterfacePreferences } from "../lib/i18n";
import { usePreferences } from "../lib/preferences";
import type { ServerSettings, ServerSettingsResponse, UserInterfacePreferencesResponse } from "../types";
import { Alert, PageHeader, Panel, SelectField } from "../components/ui";

export default function SettingsPage({ isAdmin }: { isAdmin: boolean }) {
  const { preferences, setPreferences, t } = usePreferences();
  const [saving, setSaving] = useState(false);
  const [serverSettings, setServerSettings] = useState<ServerSettings | null>(null);
  const [loadingServerSettings, setLoadingServerSettings] = useState(isAdmin);
  const [savingServerSettings, setSavingServerSettings] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    if (!isAdmin) {
      return;
    }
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
  }, [isAdmin, t]);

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
          </div>
        )}
      </Panel>
    </div>
  );
}
