import { useEffect, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { UserResponse } from "../types";
import { Alert, Button, Panel, PrimaryButton, TextField } from "./ui";

export default function ProfileSettingsPanel() {
  const { t } = usePreferences();
  const [loading, setLoading] = useState(true);
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [savingProfile, setSavingProfile] = useState(false);
  const [currentPassword, setCurrentPassword] = useState("");
  const [newPassword, setNewPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [changingPassword, setChangingPassword] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    let cancelled = false;
    api<UserResponse>("/users/me")
      .then((response) => {
        if (!cancelled) {
          setDisplayName(response.user.display_name);
          setEmail(response.user.email);
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o perfil."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [t]);

  async function saveProfile(event: FormEvent) {
    event.preventDefault();
    setSavingProfile(true);
    setError("");
    setNotice("");
    try {
      const response = await api<UserResponse>("/users/me/profile", {
        method: "PUT",
        body: { display_name: displayName.trim(), email: email.trim() },
      });
      setDisplayName(response.user.display_name);
      setEmail(response.user.email);
      setNotice(t("Perfil atualizado."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar o perfil."));
    } finally {
      setSavingProfile(false);
    }
  }

  async function changePassword(event: FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    if (newPassword !== confirmPassword) {
      setError(t("A confirmação de senha não confere."));
      return;
    }
    setChangingPassword(true);
    try {
      await api("/users/me/password", {
        method: "POST",
        body: { current_password: currentPassword, new_password: newPassword },
      });
      setCurrentPassword("");
      setNewPassword("");
      setConfirmPassword("");
      setNotice(t("Senha alterada. As demais sessões e navegadores confiáveis foram desconectados."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível alterar a senha."));
    } finally {
      setChangingPassword(false);
    }
  }

  return (
    <Panel title={t("Conta local")} description={t("Atualize os dados do usuário logado e altere a senha com confirmação da senha atual.")}>
      {loading ? <p className="text-sm text-slate-400">{t("Carregando perfil...")}</p> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      <div className="grid gap-6 xl:grid-cols-2">
        <form className="space-y-4" onSubmit={saveProfile}>
          <h3 className="text-sm font-medium text-slate-100">{t("Perfil")}</h3>
          <TextField label={t("Nome de exibição")} value={displayName} onChange={(event) => setDisplayName(event.target.value)} maxLength={120} required disabled={loading || savingProfile} />
          <TextField label={t("E-mail")} type="email" value={email} onChange={(event) => setEmail(event.target.value)} maxLength={254} disabled={loading || savingProfile} hint={t("Usado para recuperação de senha quando o envio de e-mail estiver configurado.")} />
          <Button type="submit" loading={savingProfile} disabled={loading}>{t("Salvar perfil")}</Button>
        </form>
        <form className="space-y-4" onSubmit={changePassword}>
          <h3 className="text-sm font-medium text-slate-100">{t("Alterar senha")}</h3>
          <TextField label={t("Senha atual")} type="password" value={currentPassword} onChange={(event) => setCurrentPassword(event.target.value)} autoComplete="current-password" required />
          <TextField label={t("Nova senha")} type="password" value={newPassword} onChange={(event) => setNewPassword(event.target.value)} autoComplete="new-password" required />
          <TextField label={t("Confirmar nova senha")} type="password" value={confirmPassword} onChange={(event) => setConfirmPassword(event.target.value)} autoComplete="new-password" required />
          <PrimaryButton type="submit" loading={changingPassword} className="sm:w-auto">{t("Alterar senha")}</PrimaryButton>
        </form>
      </div>
    </Panel>
  );
}
