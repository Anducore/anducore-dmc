import { useEffect, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { User, UserResponse, UsersResponse } from "../types";
import { Alert, Button, ConfirmDialog, Panel, PromptDialog, SelectField, TextField } from "./ui";

interface UserEditDraft {
  email: string;
  displayName: string;
  role: User["role"];
  isActive: boolean;
}

interface CreateUserDraft {
  username: string;
  email: string;
  displayName: string;
  password: string;
  role: User["role"];
}

const emptyCreateDraft: CreateUserDraft = {
  username: "",
  email: "",
  displayName: "",
  password: "",
  role: "operator",
};

function draftsFromUsers(users: User[]) {
  return Object.fromEntries(users.map((user) => [user.id, {
    email: user.email,
    displayName: user.display_name,
    role: user.role,
    isActive: user.is_active,
  }]));
}

export default function UserManagementPanel({ currentUserId }: { currentUserId: string }) {
  const { t } = usePreferences();
  const [users, setUsers] = useState<User[]>([]);
  const [drafts, setDrafts] = useState<Record<string, UserEditDraft>>({});
  const [createDraft, setCreateDraft] = useState<CreateUserDraft>(emptyCreateDraft);
  const [loading, setLoading] = useState(true);
  const [creating, setCreating] = useState(false);
  const [busyUserId, setBusyUserId] = useState("");
  const [passwordResetUser, setPasswordResetUser] = useState<User | null>(null);
  const [mfaResetUser, setMfaResetUser] = useState<User | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  async function loadUsers() {
    const response = await api<UsersResponse>("/users");
    setUsers(response.users);
    setDrafts(draftsFromUsers(response.users));
  }

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    loadUsers()
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os usuários."));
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

  function updateCreateDraft(patch: Partial<CreateUserDraft>) {
    setError("");
    setNotice("");
    setCreateDraft((current) => ({ ...current, ...patch }));
  }

  function updateDraft(userId: string, patch: Partial<UserEditDraft>) {
    setError("");
    setNotice("");
    setDrafts((current) => ({ ...current, [userId]: { ...current[userId], ...patch } }));
  }

  async function createUser(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    setNotice("");
    try {
      const response = await api<UserResponse>("/users", {
        method: "POST",
        body: {
          username: createDraft.username.trim(),
          email: createDraft.email.trim(),
          display_name: createDraft.displayName.trim(),
          password: createDraft.password,
          role: createDraft.role,
        },
      });
      setUsers((current) => [...current, response.user].sort((a, b) => a.username.localeCompare(b.username)));
      setDrafts((current) => ({ ...current, [response.user.id]: draftsFromUsers([response.user])[response.user.id] }));
      setCreateDraft(emptyCreateDraft);
      setNotice(t("Usuário criado. No primeiro login ele deverá configurar o MFA."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar o usuário."));
    } finally {
      setCreating(false);
    }
  }

  async function saveUser(user: User) {
    const draft = drafts[user.id];
    if (!draft) {
      return;
    }
    setBusyUserId(user.id);
    setError("");
    setNotice("");
    try {
      const response = await api<UserResponse>(`/users/${encodeURIComponent(user.id)}`, {
        method: "PATCH",
        body: {
          email: draft.email.trim(),
          display_name: draft.displayName.trim(),
          role: draft.role,
          is_active: draft.isActive,
        },
      });
      setUsers((current) => current.map((item) => item.id === user.id ? response.user : item));
      setDrafts((current) => ({ ...current, [user.id]: draftsFromUsers([response.user])[response.user.id] }));
      setNotice(t("Usuário atualizado."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar o usuário."));
    } finally {
      setBusyUserId("");
    }
  }

  async function resetPassword(user: User, newPassword: string) {
    setBusyUserId(user.id);
    setError("");
    setNotice("");
    try {
      await api(`/users/${encodeURIComponent(user.id)}/password`, { method: "POST", body: { new_password: newPassword } });
      setPasswordResetUser(null);
      setNotice(t("Senha redefinida. Sessões e navegadores confiáveis do usuário foram encerrados."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível redefinir a senha."));
    } finally {
      setBusyUserId("");
    }
  }

  async function resetMfa(user: User) {
    setBusyUserId(user.id);
    setError("");
    setNotice("");
    try {
      await api(`/users/${encodeURIComponent(user.id)}/mfa/reset`, { method: "POST", body: {} });
      setMfaResetUser(null);
      setUsers((current) => current.map((item) => item.id === user.id ? { ...item, totp_enabled: false } : item));
      setNotice(t("MFA redefinido. O usuário precisará configurá-lo novamente no próximo login."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível redefinir o MFA."));
    } finally {
      setBusyUserId("");
    }
  }

  return (
    <Panel
      title={t("Usuários locais")}
      description={t("Crie contas operator/viewer/manager/admin e gerencie papel, ativação, senha e MFA. O papel manager tem acesso completo a dispositivos e à instalação, mas não administra usuários locais. Exceções por usuário são configuradas em Permissões de arquivos; concessões base por papel/caminho ficam no explorador de arquivos.")}
    >
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}

      <form className="mb-6 grid gap-3 lg:grid-cols-[1fr_1fr_1fr_1fr_10rem_auto] lg:items-end" onSubmit={createUser}>
        <TextField label={t("Usuário")} value={createDraft.username} onChange={(event) => updateCreateDraft({ username: event.target.value })} required minLength={3} maxLength={64} autoComplete="off" />
        <TextField label={t("E-mail")} type="email" value={createDraft.email} onChange={(event) => updateCreateDraft({ email: event.target.value })} maxLength={254} autoComplete="off" />
        <TextField label={t("Nome de exibição")} value={createDraft.displayName} onChange={(event) => updateCreateDraft({ displayName: event.target.value })} required maxLength={120} autoComplete="off" />
        <TextField label={t("Senha inicial")} type="password" value={createDraft.password} onChange={(event) => updateCreateDraft({ password: event.target.value })} required minLength={12} autoComplete="new-password" />
        <SelectField label={t("Papel")} value={createDraft.role} onChange={(event) => updateCreateDraft({ role: event.target.value as User["role"] })}>
          <option value="operator">operator</option>
          <option value="viewer">viewer</option>
          <option value="manager">manager</option>
          <option value="admin">admin</option>
        </SelectField>
        <Button type="submit" loading={creating}>{t("Criar usuário")}</Button>
      </form>

      {loading ? <p className="text-sm text-slate-400">{t("Carregando usuários...")}</p> : null}
      {!loading ? (
        <div className="space-y-3">
          {users.map((user) => {
            const draft = drafts[user.id];
            const isSelf = user.id === currentUserId;
            const busy = busyUserId === user.id;
            if (!draft) {
              return null;
            }
            return (
              <div key={user.id} className="rounded-lg border border-slate-800 bg-slate-950/40 p-3">
                <div className="flex flex-col gap-2 xl:flex-row xl:items-center xl:justify-between">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-medium text-slate-100">{user.username}</span>
                      {isSelf ? <span className="rounded bg-cyan-500/15 px-2 py-0.5 text-xs text-cyan-200">{t("você")}</span> : null}
                      <span className={`rounded px-2 py-0.5 text-xs ${user.is_active ? "bg-emerald-500/15 text-emerald-200" : "bg-red-500/15 text-red-200"}`}>{user.is_active ? t("ativo") : t("desativado")}</span>
                      <span className="rounded bg-slate-800 px-2 py-0.5 text-xs text-slate-300">{user.totp_enabled ? t("MFA ativo") : t("MFA pendente")}</span>
                    </div>
                    <p className="mt-1 text-xs text-slate-500">{t("Último login")}: {user.last_login_at ? formatTimestamp(user.last_login_at) : t("nunca")}</p>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <Button type="button" size="sm" variant="secondary" disabled={busy || isSelf} onClick={() => setPasswordResetUser(user)}>{t("Redefinir senha")}</Button>
                    <Button type="button" size="sm" variant="secondary" disabled={busy || isSelf || !user.totp_enabled} onClick={() => setMfaResetUser(user)}>{t("Redefinir MFA")}</Button>
                    <Button type="button" size="sm" disabled={busy} loading={busy} onClick={() => void saveUser(user)}>{t("Salvar usuário")}</Button>
                  </div>
                </div>
                <div className="mt-3 grid gap-3 xl:grid-cols-[1.2fr_1fr_10rem_8rem] xl:items-end">
                  <TextField label={t("Nome de exibição")} value={draft.displayName} onChange={(event) => updateDraft(user.id, { displayName: event.target.value })} maxLength={120} />
                  <TextField label={t("E-mail")} type="email" value={draft.email} onChange={(event) => updateDraft(user.id, { email: event.target.value })} maxLength={254} />
                  <SelectField label={t("Papel")} value={draft.role} disabled={isSelf} onChange={(event) => updateDraft(user.id, { role: event.target.value as User["role"] })}>
                    <option value="admin">admin</option>
                    <option value="manager">manager</option>
                    <option value="operator">operator</option>
                    <option value="viewer">viewer</option>
                  </SelectField>
                  <label className="flex min-h-10 items-center gap-2 text-sm text-slate-200">
                    <input type="checkbox" className="h-4 w-4 rounded border-slate-600 bg-slate-950 text-cyan-500" checked={draft.isActive} disabled={isSelf} onChange={(event) => updateDraft(user.id, { isActive: event.target.checked })} />
                    {t("Conta ativa")}
                  </label>
                </div>
              </div>
            );
          })}
        </div>
      ) : null}

      {passwordResetUser ? (
        <PromptDialog
          title={t("Redefinir senha de {username}", { username: passwordResetUser.username })}
          description={t("A nova senha entrará em vigor imediatamente e todas as sessões atuais do usuário serão encerradas.")}
          label={t("Nova senha")}
          inputType="password"
          confirmLabel={t("Redefinir senha")}
          validate={(value) => value.length >= 12 ? "" : t("A senha deve ter pelo menos 12 caracteres.")}
          onSubmit={(value) => void resetPassword(passwordResetUser, value)}
          onCancel={() => setPasswordResetUser(null)}
        />
      ) : null}
      {mfaResetUser ? (
        <ConfirmDialog
          title={t("Redefinir MFA de {username}?", { username: mfaResetUser.username })}
          description={t("As sessões e navegadores confiáveis serão encerrados, e o usuário precisará configurar um novo MFA no próximo login.")}
          confirmLabel={t("Redefinir MFA")}
          destructive
          busy={busyUserId === mfaResetUser.id}
          onConfirm={() => void resetMfa(mfaResetUser)}
          onCancel={() => setMfaResetUser(null)}
        />
      ) : null}
    </Panel>
  );
}
