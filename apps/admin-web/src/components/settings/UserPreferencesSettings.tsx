import { useState } from "react";
import { api } from "../../lib/api";
import type { InterfaceLanguage, InterfaceTheme, UserInterfacePreferences } from "../../lib/i18n";
import { usePreferences } from "../../lib/preferences";
import type { UserInterfacePreferencesResponse } from "../../types";
import { Alert, Panel, SelectField } from "../ui";

export default function UserPreferencesSettings() {
  const { preferences, setPreferences, t } = usePreferences();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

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

  function changeLanguage(language: InterfaceLanguage) {
    void savePreferences({ ...preferences, language });
  }

  function changeTheme(theme: InterfaceTheme) {
    void savePreferences({ ...preferences, theme });
  }

  return (
    <div className="space-y-4">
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
    </div>
  );
}
