import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type {
  Device,
  DeviceGroup,
  DeviceGroupsResponse,
  DevicesResponse,
  FileAccessOverride,
  FileAccessOverrideAccess,
  FileAccessOverrideResponse,
  FileAccessOverridesResponse,
  FileAccessOverrideScopeType,
  User,
  UsersResponse,
} from "../types";
import { Alert, Button, ConfirmDialog, DataTable, EmptyState, PageHeader, Panel, SelectField, StatusBadge, TableHead, TableRow, TextField } from "../components/ui";
import RemoteAccessPermissions from "../components/RemoteAccessPermissions";

interface OverrideDraft {
  userId: string;
  scopeType: FileAccessOverrideScopeType;
  scopeId: string;
  access: FileAccessOverrideAccess;
}

const emptyDraft: OverrideDraft = { userId: "", scopeType: "device_group", scopeId: "", access: "read" };

function accessLabel(access: FileAccessOverrideAccess, t: (message: string, replacements?: Record<string, string | number>) => string) {
  if (access === "write") {
    return t("Leitura e escrita");
  }
  if (access === "read") {
    return t("Somente leitura");
  }
  return t("Negado");
}

function accessTone(access: FileAccessOverrideAccess): "success" | "warning" | "error" {
  if (access === "write") {
    return "success";
  }
  if (access === "read") {
    return "warning";
  }
  return "error";
}

export function effectiveOverrideAccess(override: FileAccessOverride): FileAccessOverrideAccess {
  return override.user_role === "viewer" && override.access === "write" ? "read" : override.access;
}

function overrideMatchesSearch(override: FileAccessOverride, search: string) {
  const normalized = search.trim().toLowerCase();
  if (!normalized) {
    return true;
  }
  return [override.username, override.display_name, override.user_role, override.scope_name, override.scope_type, override.access]
    .join(" ")
    .toLowerCase()
    .includes(normalized);
}

export default function FilePermissionsPage() {
  const { t } = usePreferences();
  const [users, setUsers] = useState<User[]>([]);
  const [groups, setGroups] = useState<DeviceGroup[]>([]);
  const [devices, setDevices] = useState<Device[]>([]);
  const [overrides, setOverrides] = useState<FileAccessOverride[]>([]);
  const [draft, setDraft] = useState<OverrideDraft>(emptyDraft);
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [pendingDelete, setPendingDelete] = useState<FileAccessOverride | null>(null);

  const loadData = useCallback(async (showLoading = false) => {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [usersResponse, groupsResponse, devicesResponse, overridesResponse] = await Promise.all([
        api<UsersResponse>("/users"),
        api<DeviceGroupsResponse>("/device-groups"),
        api<DevicesResponse>("/devices?limit=500"),
        api<FileAccessOverridesResponse>("/file-access-overrides"),
      ]);
      setUsers(usersResponse.users);
      setGroups(groupsResponse.groups);
      setDevices(devicesResponse.devices);
      setOverrides(overridesResponse.overrides);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar as permissões de arquivos."));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void loadData(true);
  }, [loadData]);

  const eligibleUsers = useMemo(() => users.filter((user) => user.role === "operator" || user.role === "viewer"), [users]);
  const selectedUser = eligibleUsers.find((user) => user.id === draft.userId) ?? eligibleUsers[0] ?? null;
  const selectedUserId = selectedUser?.id ?? "";
  const sortedGroups = useMemo(() => [...groups].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true })), [groups]);
  const sortedDevices = useMemo(() => [...devices].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true })), [devices]);
  const scopeOptions = draft.scopeType === "device_group" ? sortedGroups : sortedDevices;
  const selectedScopeId = scopeOptions.some((scope) => scope.id === draft.scopeId) ? draft.scopeId : scopeOptions[0]?.id ?? "";
  const selectedAccess = selectedUser?.role === "viewer" && draft.access === "write" ? "read" : draft.access;
  const existingOverride = overrides.find((override) => override.user_id === selectedUserId && override.scope_type === draft.scopeType && override.scope_id === selectedScopeId) ?? null;
  const visibleOverrides = useMemo(() => overrides.filter((override) => overrideMatchesSearch(override, search)), [overrides, search]);

  function updateDraft(patch: Partial<OverrideDraft>) {
    setError("");
    setNotice("");
    setDraft((current) => ({ ...current, ...patch }));
  }

  async function saveOverride(event: FormEvent) {
    event.preventDefault();
    if (!selectedUserId || !selectedScopeId) {
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const response = await api<FileAccessOverrideResponse>("/file-access-overrides", {
        method: "PUT",
        body: {
          user_id: selectedUserId,
          scope_type: draft.scopeType,
          scope_id: selectedScopeId,
          access: selectedAccess,
        },
      });
      setOverrides((current) => {
        const withoutCurrent = current.filter((override) => override.id !== response.override.id);
        return [...withoutCurrent, response.override].sort((left, right) => left.username.localeCompare(right.username) || left.scope_name.localeCompare(right.scope_name));
      });
      setNotice(existingOverride ? t("Exceção de acesso atualizada.") : t("Exceção de acesso criada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a exceção de acesso."));
    } finally {
      setBusy(false);
    }
  }

  async function deleteOverride(override: FileAccessOverride) {
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api(`/file-access-overrides/${encodeURIComponent(override.id)}`, { method: "DELETE" });
      setOverrides((current) => current.filter((item) => item.id !== override.id));
      setPendingDelete(null);
      setNotice(t("Exceção de acesso removida."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a exceção de acesso."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Permissões de acesso")}
        description={t("Configure a matriz granular de arquivos, terminal remoto, comandos e área de trabalho por papel, grupo de dispositivos e dispositivo individual.")}
        actions={<span className="text-xs text-slate-500">{t("{count} exceção(ões)", { count: overrides.length })}</span>}
      />

      <Alert variant="info">
        {t("Precedência: exceção por dispositivo individual prevalece sobre exceção por grupo, que prevalece sobre a política base por papel. Quando vários grupos com exceções contiverem o mesmo dispositivo, a mais restritiva vence: negado, depois leitura, depois escrita. Administradores sempre têm acesso completo; políticas de diretórios continuam sendo um limite independente para todos.")}
      </Alert>
      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando permissões...")}</Alert> : null}

      <Panel
        title={t(existingOverride ? "Atualizar exceção" : "Nova exceção")}
        description={t("A exceção substitui completamente as concessões base por papel para o usuário no escopo escolhido. Viewer pode receber no máximo leitura.")}
      >
        <form className="grid gap-3 xl:grid-cols-[1.1fr_11rem_1.3fr_11rem_auto] xl:items-end" onSubmit={saveOverride}>
          <SelectField label={t("Usuário")} value={selectedUserId} disabled={loading || busy || eligibleUsers.length === 0} onChange={(event) => updateDraft({ userId: event.target.value })}>
            {eligibleUsers.map((user) => (
              <option key={user.id} value={user.id}>{user.username} ({user.role})</option>
            ))}
          </SelectField>
          <SelectField label={t("Escopo")} value={draft.scopeType} disabled={loading || busy} onChange={(event) => updateDraft({ scopeType: event.target.value as FileAccessOverrideScopeType, scopeId: "" })}>
            <option value="device_group">{t("Grupo")}</option>
            <option value="device">{t("Dispositivo")}</option>
          </SelectField>
          <SelectField label={draft.scopeType === "device_group" ? t("Grupo de dispositivos") : t("Dispositivo individual")} value={selectedScopeId} disabled={loading || busy || scopeOptions.length === 0} onChange={(event) => updateDraft({ scopeId: event.target.value })}>
            {draft.scopeType === "device_group"
              ? sortedGroups.map((group) => <option key={group.id} value={group.id}>{group.name}</option>)
              : sortedDevices.map((device) => <option key={device.id} value={device.id}>{device.name}</option>)}
          </SelectField>
          <SelectField label={t("Acesso")} value={selectedAccess} disabled={loading || busy || !selectedUser} onChange={(event) => updateDraft({ access: event.target.value as FileAccessOverrideAccess })}>
            <option value="deny">{t("Negado")}</option>
            <option value="read">{t("Somente leitura")}</option>
            <option value="write" disabled={selectedUser?.role === "viewer"}>{t("Leitura e escrita")}</option>
          </SelectField>
          <Button type="submit" loading={busy} disabled={loading || !selectedUserId || !selectedScopeId}>{existingOverride ? t("Atualizar") : t("Adicionar")}</Button>
        </form>
        {eligibleUsers.length === 0 && !loading ? <p className="mt-3 text-xs text-slate-500">{t("Cadastre um usuário operator ou viewer antes de criar exceções.")}</p> : null}
        {scopeOptions.length === 0 && !loading ? <p className="mt-3 text-xs text-slate-500">{draft.scopeType === "device_group" ? t("Crie um grupo de dispositivos antes de configurar uma exceção por grupo.") : t("Nenhum dispositivo está disponível para exceção individual.")}</p> : null}
        {existingOverride ? <p className="mt-3 text-xs text-cyan-200">{t("Já existe uma exceção para este usuário e escopo; salvar substituirá o acesso atual de {access}.", { access: accessLabel(existingOverride.access, t) })}</p> : null}
      </Panel>

      <Panel
        title={t("Exceções configuradas")}
        description={t("Remover uma exceção restaura a herança do nível imediatamente inferior. As alterações são auditadas e valem para operações novas e trabalhos persistentes revalidados.")}
        actions={<div className="w-full sm:w-72"><TextField label={t("Buscar")} type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t("Usuário, escopo ou acesso")} /></div>}
      >
        {!loading && visibleOverrides.length === 0 ? (
          <EmptyState
            title={overrides.length === 0 ? t("Nenhuma exceção configurada") : t("Nenhuma exceção corresponde à busca")}
            description={overrides.length === 0 ? t("Sem exceções, operator e viewer continuam dependentes das concessões base por papel/dispositivo/caminho.") : undefined}
          />
        ) : null}
        {visibleOverrides.length > 0 ? (
          <DataTable minWidth="58rem">
            <TableHead>
              <tr>
                <th className="px-3 py-2.5">{t("Usuário")}</th>
                <th className="px-3 py-2.5">{t("Escopo")}</th>
                <th className="px-3 py-2.5">{t("Acesso")}</th>
                <th className="px-3 py-2.5">{t("Atualizado")}</th>
                <th className="px-3 py-2.5 text-right">{t("Ações")}</th>
              </tr>
            </TableHead>
            <tbody className="divide-y divide-slate-800/80">
              {visibleOverrides.map((override) => (
                <TableRow key={override.id}>
                  <td className="px-3 py-3">
                    <div className="font-medium text-slate-100">{override.username}</div>
                    <div className="mt-0.5 text-xs text-slate-500">{override.display_name} • {override.user_role}</div>
                  </td>
                  <td className="px-3 py-3">
                    <div className="font-medium text-slate-100">{override.scope_name}</div>
                    <div className="mt-0.5 text-xs text-slate-500">{override.scope_type === "device_group" ? t("Grupo de dispositivos") : t("Dispositivo individual")}</div>
                  </td>
                  <td className="px-3 py-3">
                    <StatusBadge tone={accessTone(effectiveOverrideAccess(override))}>{accessLabel(effectiveOverrideAccess(override), t)}</StatusBadge>
                    {effectiveOverrideAccess(override) !== override.access ? <div className="mt-1 text-xs text-slate-500">{t("Configurada como {access}; limitada pelo papel viewer.", { access: accessLabel(override.access, t) })}</div> : null}
                  </td>
                  <td className="px-3 py-3 text-xs text-slate-400">{formatTimestamp(override.updated_at)}</td>
                  <td className="px-3 py-3 text-right">
                    <Button type="button" size="sm" variant="danger" disabled={busy} onClick={() => setPendingDelete(override)}>{t("Remover")}</Button>
                  </td>
                </TableRow>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </Panel>

      <div className="border-t border-slate-800 pt-5">
        <h2 className="text-lg font-semibold text-slate-100">{t("Terminal, comandos e área de trabalho")}</h2>
        <p className="mt-1 text-sm text-slate-400">{t("Controle quem pode executar ações remotas de controle ou visualizar a área de trabalho em cada computador.")}</p>
        <div className="mt-4 space-y-5">
          <RemoteAccessPermissions users={users} groups={groups} devices={devices} />
        </div>
      </div>

      {pendingDelete ? (
        <ConfirmDialog
          title={t("Remover exceção de {username}?", { username: pendingDelete.username })}
          description={t("O escopo {scope} deixará de usar a exceção {access}; a autorização voltará a ser herdada do nível inferior. Esta alteração será auditada.", { scope: pendingDelete.scope_name, access: accessLabel(pendingDelete.access, t) })}
          confirmLabel={t("Remover exceção")}
          destructive
          busy={busy}
          onConfirm={() => void deleteOverride(pendingDelete)}
          onCancel={() => setPendingDelete(null)}
        />
      ) : null}
    </div>
  );
}
