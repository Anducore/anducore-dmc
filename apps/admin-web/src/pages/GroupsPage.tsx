import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceGroup, DeviceGroupResponse, DeviceGroupsResponse, DevicesResponse } from "../types";
import { Alert, Button, ConfirmDialog, EmptyState, PageHeader, Panel, TextField } from "../components/ui";
import { Icon } from "../components/icons";import GroupUninstallPasswordPanel from "../components/GroupUninstallPasswordPanel";
import GroupConsentPolicyPanel from "../components/GroupConsentPolicyPanel";

interface GroupDraft {
  name: string;
  description: string;
}

interface MembershipEditor {
  groupId: string;
  selectedDeviceIDs: Set<string>;
  search: string;
}

const emptyGroupDraft: GroupDraft = { name: "", description: "" };

function sortGroups(groups: DeviceGroup[]) {
  return [...groups].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true }));
}

function groupDevicesHref(groupID: string) {
  return `#/dispositivos?group=${encodeURIComponent(groupID)}`;
}

function deviceMatchesSearch(device: Device, search: string) {
  const normalized = search.trim().toLowerCase();
  if (!normalized) {
    return true;
  }
  return [device.name, device.hostname, device.os_type, device.os_version, device.status]
    .filter(Boolean)
    .join(" ")
    .toLowerCase()
    .includes(normalized);
}

export default function GroupsPage({ isAdmin = false }: { isAdmin?: boolean }) {
  const { t } = usePreferences();
  const [groups, setGroups] = useState<DeviceGroup[]>([]);
  const [devices, setDevices] = useState<Device[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [createDraft, setCreateDraft] = useState<GroupDraft>(emptyGroupDraft);
  const [creating, setCreating] = useState(false);
  const [editingGroupID, setEditingGroupID] = useState("");
  const [passwordEditorGroupID, setPasswordEditorGroupID] = useState("");
  const [consentEditorGroupID, setConsentEditorGroupID] = useState("");
  const [editDraft, setEditDraft] = useState<GroupDraft>(emptyGroupDraft);
  const [busyGroupID, setBusyGroupID] = useState("");
  const [membershipEditor, setMembershipEditor] = useState<MembershipEditor | null>(null);
  const [savingMembers, setSavingMembers] = useState(false);
  const [groupPendingDeletion, setGroupPendingDeletion] = useState<DeviceGroup | null>(null);
  const [groupMenuState, setGroupMenuState] = useState<{ groupID: string; top: number; left: number } | null>(null);
  const groupMenuRef = useRef<HTMLDivElement | null>(null);
  const menuGroupID = groupMenuState?.groupID ?? "";

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [groupsResponse, devicesResponse] = await Promise.all([
        api<DeviceGroupsResponse>("/device-groups"),
        api<DevicesResponse>("/devices"),
      ]);
      setGroups(sortGroups(groupsResponse.groups));
      setDevices(devicesResponse.devices);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os grupos de dispositivos."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    let cancelled = false;
    async function initialLoad() {
      if (!cancelled) {
        await loadData(true);
      }
    }
    void initialLoad();
    return () => {
      cancelled = true;
    };
  }, []);

  // Fecha o menu de ações rápidas ao clicar fora dele ou pressionar Escape.
  useEffect(() => {
    if (!menuGroupID) {
      return;
    }
    function handlePointerDown(event: MouseEvent) {
      if (groupMenuRef.current && !groupMenuRef.current.contains(event.target as Node)) {
        setGroupMenuState(null);
      }
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setGroupMenuState(null);
      }
    }
    function handleScroll() {
      setGroupMenuState(null);
    }
    document.addEventListener("mousedown", handlePointerDown);
    document.addEventListener("keydown", handleKeyDown);
    window.addEventListener("scroll", handleScroll, true);
    window.addEventListener("resize", handleScroll);
    return () => {
      document.removeEventListener("mousedown", handlePointerDown);
      document.removeEventListener("keydown", handleKeyDown);
      window.removeEventListener("scroll", handleScroll, true);
      window.removeEventListener("resize", handleScroll);
    };
  }, [menuGroupID]);

  const membershipGroup = membershipEditor ? groups.find((group) => group.id === membershipEditor.groupId) ?? null : null;
  const sortedDevices = useMemo(() => {
    return [...devices].sort((left, right) => left.name.localeCompare(right.name, undefined, { sensitivity: "base", numeric: true }));
  }, [devices]);
  const visibleMembershipDevices = useMemo(() => {
    if (!membershipEditor) {
      return [];
    }
    return sortedDevices.filter((device) => deviceMatchesSearch(device, membershipEditor.search));
  }, [membershipEditor, sortedDevices]);
  const ungroupedDevices = useMemo(() => devices.filter((device) => (device.groups?.length ?? 0) === 0), [devices]);
  const ungroupedNames = ungroupedDevices.map((device) => device.name).slice(0, 4).join(", ");

  function updateCreateDraft(patch: Partial<GroupDraft>) {
    setError("");
    setNotice("");
    setCreateDraft((current) => ({ ...current, ...patch }));
  }

  async function createGroup(event: FormEvent) {
    event.preventDefault();
    setCreating(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceGroupResponse>("/device-groups", {
        method: "POST",
        body: { name: createDraft.name, description: createDraft.description },
      });
      setGroups((current) => sortGroups([...current, response.group]));
      setCreateDraft(emptyGroupDraft);
      setNotice(t("Grupo {name} criado.", { name: response.group.name }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar o grupo."));
    } finally {
      setCreating(false);
    }
  }

  function startEditing(group: DeviceGroup) {
    setEditingGroupID(group.id);
    setEditDraft({ name: group.name, description: group.description });
    setError("");
    setNotice("");
  }

  function cancelEditing() {
    setEditingGroupID("");
    setEditDraft(emptyGroupDraft);
  }

  async function saveGroup(group: DeviceGroup) {
    setBusyGroupID(group.id);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceGroupResponse>(`/device-groups/${encodeURIComponent(group.id)}`, {
        method: "PATCH",
        body: { name: editDraft.name, description: editDraft.description },
      });
      setGroups((current) => sortGroups(current.map((item) => item.id === group.id ? response.group : item)));
      cancelEditing();
      setNotice(t("Grupo {name} atualizado.", { name: response.group.name }));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar o grupo."));
    } finally {
      setBusyGroupID("");
    }
  }

  function openMembershipEditor(group: DeviceGroup) {
    setMembershipEditor({ groupId: group.id, selectedDeviceIDs: new Set(group.device_ids), search: "" });
    setError("");
    setNotice("");
  }

  function toggleMembership(deviceID: string) {
    setMembershipEditor((current) => {
      if (!current) {
        return current;
      }
      const selectedDeviceIDs = new Set(current.selectedDeviceIDs);
      if (selectedDeviceIDs.has(deviceID)) {
        selectedDeviceIDs.delete(deviceID);
      } else {
        selectedDeviceIDs.add(deviceID);
      }
      return { ...current, selectedDeviceIDs };
    });
  }

  async function saveMemberships() {
    if (!membershipEditor) {
      return;
    }
    setSavingMembers(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceGroupResponse>(`/device-groups/${encodeURIComponent(membershipEditor.groupId)}/members`, {
        method: "PUT",
        body: { device_ids: [...membershipEditor.selectedDeviceIDs] },
      });
      setGroups((current) => sortGroups(current.map((item) => item.id === response.group.id ? response.group : item)));
      setNotice(t("Associações do grupo {name} atualizadas.", { name: response.group.name }));
      setMembershipEditor(null);
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar as associações do grupo."));
    } finally {
      setSavingMembers(false);
    }
  }

  async function deleteGroup(group: DeviceGroup) {
    setBusyGroupID(group.id);
    setError("");
    setNotice("");
    try {
      await api(`/device-groups/${encodeURIComponent(group.id)}`, { method: "DELETE" });
      setGroups((current) => current.filter((item) => item.id !== group.id));
      if (membershipEditor?.groupId === group.id) {
        setMembershipEditor(null);
      }
      setGroupPendingDeletion(null);
      setNotice(t("Grupo {name} excluído. Os dispositivos não foram removidos.", { name: group.name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível excluir o grupo."));
    } finally {
      setBusyGroupID("");
    }
  }

  function openGroupActionsMenu(group: DeviceGroup, anchor: HTMLElement) {
    if (menuGroupID === group.id) {
      setGroupMenuState(null);
      return;
    }
    const rect = anchor.getBoundingClientRect();
    const menuWidth = 224;
    const left = Math.max(8, Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 8));
    setGroupMenuState({ groupID: group.id, top: rect.bottom + 4, left });
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Grupos de dispositivos")}
        description={isAdmin ? t("Organize dispositivos em grupos manuais usados como escopo das exceções de acesso por grupo.") : t("Consulte os grupos manuais usados como escopo organizacional dos dispositivos.")}
        actions={<span className="text-xs text-slate-500">{t("{count} grupo(s)", { count: groups.length })}</span>}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando grupos...")}</Alert> : null}
      {!isAdmin ? <Alert variant="info">{t("Somente administradores podem criar, alterar ou excluir grupos e associações.")}</Alert> : null}

      {isAdmin ? (
        <Panel title={t("Novo grupo")} description={t("Nomes são únicos sem distinção de maiúsculas e minúsculas. Um dispositivo pode participar de vários grupos.")}>
          <form className="grid gap-3 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_auto] lg:items-end" onSubmit={createGroup}>
            <TextField label={t("Nome do grupo")} value={createDraft.name} onChange={(event) => updateCreateDraft({ name: event.target.value })} required maxLength={80} autoComplete="off" />
            <TextField label={t("Descrição")} value={createDraft.description} onChange={(event) => updateCreateDraft({ description: event.target.value })} maxLength={240} autoComplete="off" />
            <Button type="submit" loading={creating}>{t("Criar grupo")}</Button>
          </form>
        </Panel>
      ) : null}

      <Panel
        title={t("Grupos configurados")}
        description={t("As associações são manuais e many-to-many. Elas definem quais dispositivos recebem as exceções por grupo configuradas em Permissões de arquivos.")}
      >
        {!loading && groups.length === 0 ? (
          <EmptyState
            title={t("Nenhum grupo configurado")}
            description={isAdmin ? t("Crie o primeiro grupo para organizar dispositivos e configurar exceções de acesso por escopo.") : t("Nenhum grupo foi configurado nesta instalação.")}
          />
        ) : null}
        <div className="grid gap-3 xl:grid-cols-2">
          <article
            className="cursor-pointer rounded-lg border border-dashed border-slate-700 bg-slate-950/40 p-4 transition hover:border-slate-500"
            title={t("Ver dispositivos sem grupo")}
            onClick={(event) => {
              if ((event.target as HTMLElement).closest("button, a, input, select, textarea, label")) {
                return;
              }
              window.location.hash = groupDevicesHref("ungrouped");
            }}
          >
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0">
                <h3 className="truncate text-base font-semibold text-slate-100">
                  <a href={groupDevicesHref("ungrouped")} className="transition hover:text-cyan-300">{t("Sem grupo")}</a>
                </h3>
                <p className="mt-1 text-sm text-slate-400">{t("Dispositivos que não participam de nenhum grupo.")}</p>
              </div>
              <span className="rounded-full border border-slate-600/60 bg-slate-800/60 px-2.5 py-1 text-xs font-medium text-slate-300">
                {t("{count} dispositivo(s)", { count: ungroupedDevices.length })}
              </span>
            </div>
            <div className="mt-3 truncate text-xs text-slate-500" title={ungroupedNames}>
              {ungroupedNames || t("Nenhum dispositivo sem grupo")}
            </div>
          </article>
          {groups.map((group) => {
            const editing = editingGroupID === group.id;
            const busy = busyGroupID === group.id;
            return (
              <article
                key={group.id}
                className={`rounded-lg border border-slate-800 bg-slate-950/40 p-4${editing ? "" : " cursor-pointer transition hover:border-slate-600"}`}
                title={editing ? undefined : t("Ver dispositivos do grupo")}
                onClick={editing ? undefined : (event) => {
                  if ((event.target as HTMLElement).closest("button, a, input, select, textarea, label")) {
                    return;
                  }
                  window.location.hash = groupDevicesHref(group.id);
                }}
              >
                {editing ? (
                  <div className="space-y-3">
                    <TextField label={t("Nome do grupo")} value={editDraft.name} onChange={(event) => setEditDraft((current) => ({ ...current, name: event.target.value }))} required maxLength={80} autoComplete="off" />
                    <TextField label={t("Descrição")} value={editDraft.description} onChange={(event) => setEditDraft((current) => ({ ...current, description: event.target.value }))} maxLength={240} autoComplete="off" />
                    <div className="flex flex-wrap gap-2">
                      <Button type="button" size="sm" loading={busy} onClick={() => void saveGroup(group)}>{t("Salvar grupo")}</Button>
                      <Button type="button" size="sm" variant="secondary" disabled={busy} onClick={cancelEditing}>{t("Cancelar")}</Button>
                    </div>
                  </div>
                ) : (
                  <>
                    <div className="flex flex-wrap items-start justify-between gap-3">
                      <div className="min-w-0">
                        <h3 className="truncate text-base font-semibold text-slate-100">
                          <a href={groupDevicesHref(group.id)} className="transition hover:text-cyan-300">{group.name}</a>
                        </h3>
                        <p className="mt-1 text-sm text-slate-400">{group.description || t("Sem descrição")}</p>
                      </div>
                      <span className="rounded-full border border-cyan-500/30 bg-cyan-500/10 px-2.5 py-1 text-xs font-medium text-cyan-200">
                        {t("{count} dispositivo(s)", { count: group.member_count })}
                      </span>
                    </div>
                    <div className="mt-4 flex flex-wrap gap-2">
                      {isAdmin ? (
                        <Button
                          type="button"
                          size="sm"
                          variant="secondary"
                          disabled={busy}
                          onClick={(event) => {
                            event.stopPropagation();
                            openGroupActionsMenu(group, event.currentTarget);
                          }}
                          title={t("Ações rápidas")}
                          aria-label={t("Ações rápidas")}
                          aria-expanded={menuGroupID === group.id}
                        >
                          <Icon name="menu" size={14} className="mr-1.5" />
                          {t("Ações")}
                        </Button>
                      ) : (
                        <Button type="button" size="sm" variant="secondary" onClick={() => openMembershipEditor(group)}>
                          {t("Ver membros")}
                        </Button>
                      )}
                    </div>
                    {isAdmin && passwordEditorGroupID === group.id ? (
                      <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/50 p-4">
                        <h4 className="text-sm font-medium text-slate-100">{t("Senha de desinstalação do grupo")}</h4>
                        <p className="mt-1 text-xs leading-5 text-slate-400">
                          {t("Válida para todos os dispositivos membros deste grupo, além das senhas global e individuais. Pode ser entregue ao responsável pelo conjunto sem expor a chave-mestra global.")}
                        </p>
                        <div className="mt-3">
                          <GroupUninstallPasswordPanel groupId={group.id} />
                        </div>
                      </div>
                    ) : null}
                    {isAdmin && consentEditorGroupID === group.id ? (
                      <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/50 p-4">
                        <h4 className="text-sm font-medium text-slate-100">{t("Política de consentimento local do grupo")}</h4>
                        <p className="mt-1 text-xs leading-5 text-slate-400">
                          {t("Define se operações remotas nos dispositivos membros exigem autorização local, são apenas indicadas ou ocorrem sem aviso. Aplica-se a terminal, comandos, captura e visualização de área de trabalho; a exceção individual de cada dispositivo continua prevalecendo.")}
                        </p>
                        <div className="mt-3">
                          <GroupConsentPolicyPanel groupId={group.id} />
                        </div>
                      </div>
                    ) : null}
                  </>
                )}
              </article>
            );
          })}
        </div>
      </Panel>

      {membershipEditor && membershipGroup ? (
        <Panel
          title={t("Membros de {name}", { name: membershipGroup.name })}
          description={isAdmin ? t("Selecione o conjunto final de dispositivos associados e salve para aplicar a mudança atomicamente.") : t("Associações atuais do grupo. A alteração é restrita a administradores.")}
        >
          <div className="mb-4 flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
            <div className="relative min-w-0 flex-1">
              <Icon name="search" size={14} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500" />
              <input
                type="search"
                aria-label={t("Buscar dispositivo")}
                placeholder={t("Nome, hostname, sistema ou status")}
                className="w-full rounded-md border border-slate-700 bg-slate-950 py-2 pl-8 pr-3 text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
                value={membershipEditor.search}
                onChange={(event) => setMembershipEditor((current) => current ? { ...current, search: event.target.value } : current)}
              />
            </div>
            <span className="text-xs text-slate-500">{t("{count} selecionado(s)", { count: membershipEditor.selectedDeviceIDs.size })}</span>
          </div>

          {visibleMembershipDevices.length === 0 ? (
            <EmptyState title={t("Nenhum dispositivo corresponde à busca.")} />
          ) : (
            <div className="max-h-96 space-y-2 overflow-y-auto pr-1">
              {visibleMembershipDevices.map((device) => {
                const checked = membershipEditor.selectedDeviceIDs.has(device.id);
                return (
                  <label key={device.id} className={`flex cursor-pointer items-start gap-3 rounded-md border px-3 py-2.5 transition ${checked ? "border-cyan-500/50 bg-cyan-500/10" : "border-slate-800 bg-slate-950/50 hover:border-slate-700"}`}>
                    <input
                      type="checkbox"
                      className="mt-1 h-4 w-4 rounded border-slate-600 bg-slate-950 text-cyan-500"
                      checked={checked}
                      disabled={!isAdmin || savingMembers}
                      onChange={() => toggleMembership(device.id)}
                    />
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-medium text-slate-100">{device.name}</span>
                      <span className="mt-0.5 block truncate text-xs text-slate-500">
                        {[device.hostname, device.os_type, device.status].filter(Boolean).join(" • ") || device.id}
                      </span>
                    </span>
                  </label>
                );
              })}
            </div>
          )}

          {isAdmin ? (
            <div className="mt-5 flex flex-wrap gap-2">
              <Button type="button" loading={savingMembers} onClick={() => void saveMemberships()}>{t("Salvar associações")}</Button>
              <Button type="button" variant="secondary" disabled={savingMembers} onClick={() => setMembershipEditor(null)}>{t("Fechar sem salvar")}</Button>
            </div>
          ) : (
            <div className="mt-5">
              <Button type="button" variant="secondary" onClick={() => setMembershipEditor(null)}>{t("Fechar")}</Button>
            </div>
          )}
        </Panel>
      ) : null}

      {groupPendingDeletion ? (
        <ConfirmDialog
          title={t("Excluir grupo {name}?", { name: groupPendingDeletion.name })}
          description={t("As associações e as exceções de acesso a arquivos/terminal/comandos/área de trabalho deste grupo serão removidas, mas os {count} dispositivo(s) continuarão cadastrados. Esta ação é auditada.", { count: groupPendingDeletion.member_count })}
          confirmLabel={t("Excluir grupo")}
          destructive
          busy={busyGroupID === groupPendingDeletion.id}
          onConfirm={() => void deleteGroup(groupPendingDeletion)}
          onCancel={() => setGroupPendingDeletion(null)}
        />
      ) : null}

      {groupMenuState ? (() => {
        const menuGroup = groups.find((group) => group.id === groupMenuState.groupID);
        if (!menuGroup) {
          return null;
        }
        const itemClasses = "flex w-full items-center gap-2 px-3 py-2 text-left text-xs text-slate-200 transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:text-slate-600 disabled:hover:bg-transparent";
        return (
          <div
            ref={groupMenuRef}
            role="menu"
            className="fixed z-50 w-56 overflow-hidden rounded-md border border-slate-700 bg-slate-900 py-1 shadow-xl"
            style={{ top: groupMenuState.top, left: groupMenuState.left }}
          >
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              onClick={() => {
                setGroupMenuState(null);
                openMembershipEditor(menuGroup);
              }}
            >
              <Icon name="groups" size={14} className="shrink-0 text-slate-400" />
              {t("Gerenciar membros")}
            </button>
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              onClick={() => {
                setGroupMenuState(null);
                startEditing(menuGroup);
              }}
            >
              <Icon name="settings" size={14} className="shrink-0 text-slate-400" />
              {t("Editar")}
            </button>
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              onClick={() => {
                setGroupMenuState(null);
                setPasswordEditorGroupID((current) => current === menuGroup.id ? "" : menuGroup.id);
              }}
            >
              <Icon name="key" size={14} className="shrink-0 text-slate-400" />
              {passwordEditorGroupID === menuGroup.id ? t("Ocultar senha de desinstalação") : t("Senha de desinstalação")}
            </button>
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              onClick={() => {
                setGroupMenuState(null);
                setConsentEditorGroupID((current) => current === menuGroup.id ? "" : menuGroup.id);
              }}
            >
              <Icon name="check" size={14} className="shrink-0 text-slate-400" />
              {consentEditorGroupID === menuGroup.id ? t("Ocultar política de consentimento") : t("Consentimento local")}
            </button>
            <div className="my-1 border-t border-slate-800" />
            <button
              type="button"
              role="menuitem"
              className={`${itemClasses} text-red-300 hover:bg-red-500/10`}
              onClick={() => {
                setGroupMenuState(null);
                setGroupPendingDeletion(menuGroup);
              }}
            >
              <Icon name="x" size={14} className="shrink-0 text-red-400" />
              {t("Excluir")}
            </button>
          </div>
        );
      })() : null}
    </div>
  );
}
