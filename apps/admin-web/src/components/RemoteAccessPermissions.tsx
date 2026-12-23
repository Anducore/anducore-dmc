import { useCallback, useEffect, useMemo, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type {
  Device,
  DeviceGroup,
  FileAccessOverrideScopeType,
  RemoteAccessGrant,
  RemoteAccessGrantResponse,
  RemoteAccessGrantsResponse,
  RemoteAccessOverride,
  RemoteAccessOverrideAccess,
  RemoteAccessOverrideResponse,
  RemoteAccessOverridesResponse,
  RemoteAccessPermission,
  User,
} from "../types";
import { Alert, Button, ConfirmDialog, DataTable, EmptyState, Panel, SelectField, StatusBadge, TableHead, TableRow, TextField } from "./ui";

interface GrantDraft {
  deviceId: string;
  permission: RemoteAccessPermission;
}

interface OverrideDraft {
  userId: string;
  scopeType: FileAccessOverrideScopeType;
  scopeId: string;
  permission: RemoteAccessPermission;
  access: RemoteAccessOverrideAccess;
}

const emptyGrantDraft: GrantDraft = { deviceId: "", permission: "terminal" };
const emptyOverrideDraft: OverrideDraft = { userId: "", scopeType: "device_group", scopeId: "", permission: "terminal", access: "allow" };

function permissionLabel(permission: RemoteAccessPermission, t: (message: string, replacements?: Record<string, string | number>) => string) {
  if (permission === "terminal") {
    return t("Terminal remoto");
  }
  if (permission === "desktop") {
    return t("Área de trabalho remota");
  }
  if (permission === "unattended") {
    return t("Acesso não supervisionado");
  }
  return t("Comando remoto");
}

function overrideAccessLabel(access: RemoteAccessOverrideAccess, t: (message: string) => string) {
  return access === "allow" ? t("Permitido") : t("Negado");
}

export default function RemoteAccessPermissions({ users, groups, devices }: { users: User[]; groups: DeviceGroup[]; devices: Device[] }) {
  const { t } = usePreferences();
  const [grants, setGrants] = useState<RemoteAccessGrant[]>([]);
  const [overrides, setOverrides] = useState<RemoteAccessOverride[]>([]);
  const [grantDraft, setGrantDraft] = useState<GrantDraft>(emptyGrantDraft);
  const [overrideDraft, setOverrideDraft] = useState<OverrideDraft>(emptyOverrideDraft);
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [pendingDelete, setPendingDelete] = useState<{ kind: "grant" | "override"; id: string; label: string } | null>(null);

  const loadData = useCallback(async (showLoading = false) => {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [grantsResponse, overridesResponse] = await Promise.all([
        api<RemoteAccessGrantsResponse>("/remote-access-grants"),
        api<RemoteAccessOverridesResponse>("/remote-access-overrides"),
      ]);
      setGrants(grantsResponse.grants);
      setOverrides(overridesResponse.overrides);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar as permissões de terminal, comandos e desktop."));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void loadData(true);
  }, [loadData]);

  const eligibleUsers = useMemo(() => users.filter((user) => user.role === "operator"), [users]);
  const sortedGroups = useMemo(() => [...groups].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true })), [groups]);
  const sortedDevices = useMemo(() => [...devices].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true })), [devices]);
  const selectedGrantDeviceId = sortedDevices.some((device) => device.id === grantDraft.deviceId) ? grantDraft.deviceId : sortedDevices[0]?.id ?? "";
  const selectedUser = eligibleUsers.find((user) => user.id === overrideDraft.userId) ?? eligibleUsers[0] ?? null;
  const selectedUserId = selectedUser?.id ?? "";
  const scopeOptions = overrideDraft.scopeType === "device_group" ? sortedGroups : sortedDevices;
  const selectedScopeId = scopeOptions.some((scope) => scope.id === overrideDraft.scopeId) ? overrideDraft.scopeId : scopeOptions[0]?.id ?? "";
  const existingOverride = overrides.find((override) => override.user_id === selectedUserId && override.scope_type === overrideDraft.scopeType && override.scope_id === selectedScopeId && override.permission === overrideDraft.permission) ?? null;
  const visibleOverrides = useMemo(() => {
    const normalized = search.trim().toLowerCase();
    if (!normalized) {
      return overrides;
    }
    return overrides.filter((override) => [override.username, override.display_name, override.scope_name, override.permission, override.access].join(" ").toLowerCase().includes(normalized));
  }, [overrides, search]);

  function updateGrantDraft(patch: Partial<GrantDraft>) {
    setError("");
    setNotice("");
    setGrantDraft((current) => ({ ...current, ...patch }));
  }

  function updateOverrideDraft(patch: Partial<OverrideDraft>) {
    setError("");
    setNotice("");
    setOverrideDraft((current) => ({ ...current, ...patch }));
  }

  async function saveGrant(event: FormEvent) {
    event.preventDefault();
    if (!selectedGrantDeviceId) {
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const response = await api<RemoteAccessGrantResponse>(`/devices/${encodeURIComponent(selectedGrantDeviceId)}/remote-access-grants`, {
        method: "PUT",
        body: { role: "operator", permission: grantDraft.permission },
      });
      setGrants((current) => [...current.filter((grant) => grant.id !== response.grant.id), response.grant].sort((left, right) => left.device_name.localeCompare(right.device_name) || left.permission.localeCompare(right.permission)));
      setNotice(t("Concessão base registrada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a concessão base."));
    } finally {
      setBusy(false);
    }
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
      const response = await api<RemoteAccessOverrideResponse>("/remote-access-overrides", {
        method: "PUT",
        body: {
          user_id: selectedUserId,
          scope_type: overrideDraft.scopeType,
          scope_id: selectedScopeId,
          permission: overrideDraft.permission,
          access: overrideDraft.access,
        },
      });
      setOverrides((current) => [...current.filter((override) => override.id !== response.override.id), response.override].sort((left, right) => left.username.localeCompare(right.username) || left.scope_name.localeCompare(right.scope_name)));
      setNotice(existingOverride ? t("Exceção de acesso remoto atualizada.") : t("Exceção de acesso remoto criada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a exceção de acesso remoto."));
    } finally {
      setBusy(false);
    }
  }

  async function deletePending() {
    if (!pendingDelete) {
      return;
    }
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const path = pendingDelete.kind === "grant" ? `/remote-access-grants/${encodeURIComponent(pendingDelete.id)}` : `/remote-access-overrides/${encodeURIComponent(pendingDelete.id)}`;
      await api(path, { method: "DELETE" });
      if (pendingDelete.kind === "grant") {
        setGrants((current) => current.filter((grant) => grant.id !== pendingDelete.id));
      } else {
        setOverrides((current) => current.filter((override) => override.id !== pendingDelete.id));
      }
      setPendingDelete(null);
      setNotice(t("Permissão removida."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a permissão."));
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <Alert variant="info">
        {t("Terminal remoto, comandos e visualização da área de trabalho são permissões independentes. Administradores sempre têm acesso; operator começa sem acesso e pode receber concessão base por dispositivo ou exceção por grupo/dispositivo. Nesta primeira etapa, viewer não pode receber essas permissões nem por exceção por se tratarem de controle remoto ou visualização potencialmente sensível. A precedência é individual, depois grupo mais restritivo, depois política base.")}
      </Alert>
      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando permissões de terminal, comandos e desktop...")}</Alert> : null}

      <Panel
        title={t("Concessões base de acesso remoto")}
        description={t("Concede um recurso ao papel operator em um dispositivo específico. Sem concessão ou exceção, operator não pode abrir terminal, executar comandos nem visualizar a área de trabalho.")}
      >
        <form className="grid gap-3 xl:grid-cols-[1.5fr_1fr_auto] xl:items-end" onSubmit={saveGrant}>
          <SelectField label={t("Dispositivo")} value={selectedGrantDeviceId} disabled={loading || busy || sortedDevices.length === 0} onChange={(event) => updateGrantDraft({ deviceId: event.target.value })}>
            {sortedDevices.map((device) => <option key={device.id} value={device.id}>{device.name}</option>)}
          </SelectField>
          <SelectField label={t("Recurso")} value={grantDraft.permission} disabled={loading || busy} onChange={(event) => updateGrantDraft({ permission: event.target.value as RemoteAccessPermission })}>
            <option value="terminal">{t("Terminal remoto")}</option>
            <option value="command">{t("Comando remoto")}</option>
            <option value="desktop">{t("Área de trabalho remota")}</option>
            <option value="unattended">{t("Acesso não supervisionado")}</option>
          </SelectField>
          <Button type="submit" loading={busy} disabled={loading || !selectedGrantDeviceId}>{t("Conceder a operator")}</Button>
        </form>
        {grants.length > 0 ? (
          <div className="mt-4">
            <DataTable minWidth="42rem">
              <TableHead>
                <tr>
                  <th className="px-3 py-2.5">{t("Dispositivo")}</th>
                  <th className="px-3 py-2.5">{t("Recurso")}</th>
                  <th className="px-3 py-2.5">{t("Atualizado")}</th>
                  <th className="px-3 py-2.5 text-right">{t("Ações")}</th>
                </tr>
              </TableHead>
              <tbody className="divide-y divide-slate-800/80">
                {grants.map((grant) => (
                  <TableRow key={grant.id}>
                    <td className="px-3 py-3 font-medium text-slate-100">{grant.device_name}</td>
                    <td className="px-3 py-3"><StatusBadge tone="success">{permissionLabel(grant.permission, t)}</StatusBadge></td>
                    <td className="px-3 py-3 text-xs text-slate-400">{formatTimestamp(grant.updated_at)}</td>
                    <td className="px-3 py-3 text-right"><Button type="button" size="sm" variant="danger" disabled={busy} onClick={() => setPendingDelete({ kind: "grant", id: grant.id, label: `${grant.device_name} • ${permissionLabel(grant.permission, t)}` })}>{t("Remover")}</Button></td>
                  </TableRow>
                ))}
              </tbody>
            </DataTable>
          </div>
        ) : !loading ? <p className="mt-3 text-xs text-slate-500">{t("Nenhuma concessão base configurada.")}</p> : null}
      </Panel>

      <Panel
        title={t("Exceções de acesso remoto por usuário")}
        description={t("Exceções individuais prevalecem sobre grupos; entre grupos, negação vence permissão. Cada exceção vale para um único recurso: terminal, comando ou área de trabalho.")}
        actions={<div className="w-full sm:w-72"><TextField label={t("Buscar")} type="search" value={search} onChange={(event) => setSearch(event.target.value)} placeholder={t("Usuário, escopo ou recurso")} /></div>}
      >
        <form className="mb-5 grid gap-3 xl:grid-cols-[1fr_9rem_1.2fr_11rem_9rem_auto] xl:items-end" onSubmit={saveOverride}>
          <SelectField label={t("Usuário")} value={selectedUserId} disabled={loading || busy || eligibleUsers.length === 0} onChange={(event) => updateOverrideDraft({ userId: event.target.value })}>
            {eligibleUsers.map((user) => <option key={user.id} value={user.id}>{user.username}</option>)}
          </SelectField>
          <SelectField label={t("Escopo")} value={overrideDraft.scopeType} disabled={loading || busy} onChange={(event) => updateOverrideDraft({ scopeType: event.target.value as FileAccessOverrideScopeType, scopeId: "" })}>
            <option value="device_group">{t("Grupo")}</option>
            <option value="device">{t("Dispositivo")}</option>
          </SelectField>
          <SelectField label={overrideDraft.scopeType === "device_group" ? t("Grupo de dispositivos") : t("Dispositivo individual")} value={selectedScopeId} disabled={loading || busy || scopeOptions.length === 0} onChange={(event) => updateOverrideDraft({ scopeId: event.target.value })}>
            {overrideDraft.scopeType === "device_group"
              ? sortedGroups.map((group) => <option key={group.id} value={group.id}>{group.name}</option>)
              : sortedDevices.map((device) => <option key={device.id} value={device.id}>{device.name}</option>)}
          </SelectField>
          <SelectField label={t("Recurso")} value={overrideDraft.permission} disabled={loading || busy} onChange={(event) => updateOverrideDraft({ permission: event.target.value as RemoteAccessPermission })}>
            <option value="terminal">{t("Terminal remoto")}</option>
            <option value="command">{t("Comando remoto")}</option>
            <option value="desktop">{t("Área de trabalho remota")}</option>
            <option value="unattended">{t("Acesso não supervisionado")}</option>
          </SelectField>
          <SelectField label={t("Acesso")} value={overrideDraft.access} disabled={loading || busy} onChange={(event) => updateOverrideDraft({ access: event.target.value as RemoteAccessOverrideAccess })}>
            <option value="allow">{t("Permitido")}</option>
            <option value="deny">{t("Negado")}</option>
          </SelectField>
          <Button type="submit" loading={busy} disabled={loading || !selectedUserId || !selectedScopeId}>{existingOverride ? t("Atualizar") : t("Adicionar")}</Button>
        </form>
        {eligibleUsers.length === 0 && !loading ? <Alert variant="info">{t("Cadastre um usuário operator antes de criar exceções de acesso remoto.")}</Alert> : null}
        {!loading && visibleOverrides.length === 0 ? (
          <EmptyState title={overrides.length === 0 ? t("Nenhuma exceção remota configurada") : t("Nenhuma exceção corresponde à busca")} />
        ) : null}
        {visibleOverrides.length > 0 ? (
          <DataTable minWidth="62rem">
            <TableHead>
              <tr>
                <th className="px-3 py-2.5">{t("Usuário")}</th>
                <th className="px-3 py-2.5">{t("Escopo")}</th>
                <th className="px-3 py-2.5">{t("Recurso")}</th>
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
                    <div className="mt-0.5 text-xs text-slate-500">{override.display_name}</div>
                  </td>
                  <td className="px-3 py-3">
                    <div className="font-medium text-slate-100">{override.scope_name}</div>
                    <div className="mt-0.5 text-xs text-slate-500">{override.scope_type === "device_group" ? t("Grupo de dispositivos") : t("Dispositivo individual")}</div>
                  </td>
                  <td className="px-3 py-3">{permissionLabel(override.permission, t)}</td>
                  <td className="px-3 py-3"><StatusBadge tone={override.access === "allow" ? "success" : "error"}>{overrideAccessLabel(override.access, t)}</StatusBadge></td>
                  <td className="px-3 py-3 text-xs text-slate-400">{formatTimestamp(override.updated_at)}</td>
                  <td className="px-3 py-3 text-right"><Button type="button" size="sm" variant="danger" disabled={busy} onClick={() => setPendingDelete({ kind: "override", id: override.id, label: `${override.username} • ${permissionLabel(override.permission, t)}` })}>{t("Remover")}</Button></td>
                </TableRow>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </Panel>

      {pendingDelete ? (
        <ConfirmDialog
          title={t("Remover permissão remota")}
          description={t("Remover {permission}? A alteração vale imediatamente para novas operações remotas.", { permission: pendingDelete.label })}
          confirmLabel={t("Remover")}
          destructive
          busy={busy}
          onConfirm={() => void deletePending()}
          onCancel={() => setPendingDelete(null)}
        />
      ) : null}
    </>
  );
}
