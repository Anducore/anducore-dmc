import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { AgentUpdateInfo, CurrentAgentUpdateResponse, Device, DeviceGroup, DeviceGroupsResponse, DevicesResponse, UserInterfacePreferencesResponse } from "../types";
import { Alert, Button, ConfirmDialog, DataTable, DialogFrame, EmptyState, PageHeader, Panel, PromptDialog, StatusBadge, TableHead, TableRow, Td, Th } from "../components/ui";
import { versionAtLeast } from "../components/RemoteOperations";
import { captureDesktopAndDownload } from "../lib/desktopCapture";
import { Icon } from "../components/icons";
import { formatOperatingSystem, formatTimestamp } from "../lib/format";

type DeviceStatusFilter = Device["status"] | "all";
type DeviceSortKey = "name" | "status" | "hostname" | "system" | "agent" | "last_user" | "last_seen";

function statusFilterFromHash(): DeviceStatusFilter {
  const queryIndex = window.location.hash.indexOf("?");
  if (queryIndex < 0) {
    return "all";
  }
  const status = new URLSearchParams(window.location.hash.slice(queryIndex + 1)).get("status");
  return status === "pending" || status === "online" || status === "offline" || status === "disabled" ? status : "all";
}

function groupFilterFromHash() {
  const queryIndex = window.location.hash.indexOf("?");
  if (queryIndex < 0) {
    return "all";
  }
  return new URLSearchParams(window.location.hash.slice(queryIndex + 1)).get("group") || "all";
}

type SortDirection = "asc" | "desc";

type DeviceConfirmation =
  | { type: "update"; device: Device; version: string }
  | { type: "remove"; device: Device };

function compareText(left: string, right: string) {
  return left.localeCompare(right, undefined, { sensitivity: "base", numeric: true });
}

function compareVersions(left: string, right: string) {
  const leftParts = parseVersion(left);
  const rightParts = parseVersion(right);
  for (let index = 0; index < 3; index += 1) {
    const a = leftParts[index] ?? 0;
    const b = rightParts[index] ?? 0;
    if (a !== b) {
      return a - b;
    }
  }
  return compareText(left, right);
}

function statusLabel(status: Device["status"], t: (message: string) => string) {
  return {
    pending: t("Aguardando autorização"),
    online: t("Online"),
    offline: t("Offline"),
    disabled: t("Desabilitado"),
  }[status];
}

function statusTone(status: Device["status"]) {
  return {
    pending: "warning",
    online: "success",
    offline: "neutral",
    disabled: "error",
  }[status] as "warning" | "success" | "neutral" | "error";
}

function parseVersion(value: string) {
  return value.replace(/^v/, "").split(".").map((part) => Number.parseInt(part, 10) || 0);
}

function isNewerVersion(candidate: string, current?: string) {
  if (!current) {
    return false;
  }
  const left = parseVersion(candidate);
  const right = parseVersion(current);
  for (let index = 0; index < 3; index += 1) {
    const a = left[index] ?? 0;
    const b = right[index] ?? 0;
    if (a > b) {
      return true;
    }
    if (a < b) {
      return false;
    }
  }
  return false;
}

function normalizedAgentArch(osType: string | undefined, arch: string | undefined) {
  const normalizedOS = osType?.trim().toLowerCase() ?? "";
  const normalizedArch = arch?.trim().toLowerCase() ?? "";
  if (normalizedOS === "windows") {
    return normalizedArch === "" || normalizedArch === "amd64" || normalizedArch === "x86_64" ? "x64" : normalizedArch;
  }
  if (normalizedOS === "linux") {
    if (normalizedArch === "x86_64" || normalizedArch === "x64") {
      return "amd64";
    }
    if (normalizedArch === "aarch64") {
      return "arm64";
    }
  }
  return normalizedArch;
}

function agentUpdateForDevice(device: Device, updates: AgentUpdateInfo[]) {
  const osType = device.os_type?.trim().toLowerCase();
  const arch = normalizedAgentArch(device.os_type, device.os_arch);
  const update = updates.find((candidate) => candidate.os_type === osType && candidate.arch === arch) ?? null;
  return update &&
    device.status === "online" &&
    !isNewerVersion(update.minimum_agent_version, device.agent_version) &&
    isNewerVersion(update.version, device.agent_version)
    ? update
    : null;
}

function formatDeviceSystem(device: Device) {
  return formatOperatingSystem(device.os_type, device.os_version, device.os_arch);
}

export function deviceMatchesGroupFilter(device: Device, groupFilter: string) {
  if (groupFilter === "ungrouped") {
    return (device.groups?.length ?? 0) === 0;
  }
  if (groupFilter !== "all") {
    return device.groups?.some((group) => group.id === groupFilter) ?? false;
  }
  return true;
}

function DeviceGroupBadges({ device, emptyLabel }: { device: Device; emptyLabel: string }) {
  if (!device.groups?.length) {
    return <span className="text-[11px] text-slate-600">{emptyLabel}</span>;
  }
  return (
    <span className="flex flex-wrap gap-1">
      {device.groups.map((group) => (
        <span key={group.id} className="rounded-full border border-slate-700 bg-slate-900 px-1.5 py-0.5 text-[10px] text-slate-400">
          {group.name}
        </span>
      ))}
    </span>
  );
}

const filterSelectClasses =
  "w-full min-w-0 rounded-md border border-slate-700 bg-slate-950 px-2.5 py-2 text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 sm:w-36 sm:py-1.5";

export default function DevicesPage({ isAdmin = false }: { isAdmin?: boolean }) {
  const { preferences, setPreferences, t } = usePreferences();
  const openInNewTab = preferences.open_devices_in_new_tab ?? true;
  const [devices, setDevices] = useState<Device[]>([]);
  const [groups, setGroups] = useState<DeviceGroup[]>([]);
  const [agentUpdates, setAgentUpdates] = useState<AgentUpdateInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [actionDeviceID, setActionDeviceID] = useState("");
  const [searchTerm, setSearchTerm] = useState("");
  const [statusFilter, setStatusFilter] = useState<DeviceStatusFilter>(() => statusFilterFromHash());
  const [groupFilter, setGroupFilter] = useState(() => groupFilterFromHash());
  const [osFilter, setOSFilter] = useState("all");
  const [sortKey, setSortKey] = useState<DeviceSortKey>("name");
  const [sortDirection, setSortDirection] = useState<SortDirection>("asc");
  const [confirmation, setConfirmation] = useState<DeviceConfirmation | null>(null);
  const [menuState, setMenuState] = useState<{ deviceID: string; top: number; left: number } | null>(null);
  const menuRef = useRef<HTMLDivElement | null>(null);
  const menuDeviceID = menuState?.deviceID ?? "";
  const [capturingDeviceID, setCapturingDeviceID] = useState("");
  const [renameTarget, setRenameTarget] = useState<Device | null>(null);
  const [groupTarget, setGroupTarget] = useState<Device | null>(null);
  const [groupSelection, setGroupSelection] = useState<string[]>([]);
  const [groupBusy, setGroupBusy] = useState(false);

  // Fecha o menu de ações rápidas ao clicar fora dele ou pressionar Escape.
  useEffect(() => {
    if (!menuDeviceID) {
      return;
    }
    function handlePointerDown(event: MouseEvent) {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuState(null);
      }
    }
    function handleKeyDown(event: KeyboardEvent) {
      if (event.key === "Escape") {
        setMenuState(null);
      }
    }
    function handleScroll() {
      setMenuState(null);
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
  }, [menuDeviceID]);

  const osOptions = useMemo(() => {
    const options = new Map<string, string>();
    for (const device of devices) {
      const osType = device.os_type?.trim();
      if (osType) {
        options.set(osType.toLowerCase(), osType);
      }
    }
    if (osFilter !== "all") {
      options.set(osFilter.toLowerCase(), osFilter);
    }
    return [...options.values()].sort((a, b) => a.localeCompare(b));
  }, [devices, osFilter]);

  const filteredDevices = useMemo(() => {
    const normalizedSearch = searchTerm.trim().toLowerCase();
    const filtered = devices.filter((device) => {
      if (statusFilter !== "all" && device.status !== statusFilter) {
        return false;
      }
      if (osFilter !== "all" && device.os_type?.trim().toLowerCase() !== osFilter.toLowerCase()) {
        return false;
      }
      if (!deviceMatchesGroupFilter(device, groupFilter)) {
        return false;
      }
      if (!normalizedSearch) {
        return true;
      }
      const searchableText = [
        device.name,
        device.hostname,
        device.os_type,
        device.os_version,
        device.os_arch,
        device.agent_version,
        device.last_logged_in_user,
        device.groups?.map((group) => group.name).join(" "),
        statusLabel(device.status, t),
      ].filter(Boolean).join(" ").toLowerCase();
      return searchableText.includes(normalizedSearch);
    });

    const direction = sortDirection === "asc" ? 1 : -1;
    return [...filtered].sort((left, right) => {
      let result = 0;
      if (sortKey === "name") {
        result = compareText(left.name ?? "", right.name ?? "");
      } else if (sortKey === "status") {
        result = compareText(statusLabel(left.status, t), statusLabel(right.status, t));
      } else if (sortKey === "hostname") {
        result = compareText(left.hostname ?? "", right.hostname ?? "");
      } else if (sortKey === "system") {
        result = compareText(formatDeviceSystem(left), formatDeviceSystem(right));
      } else if (sortKey === "agent") {
        result = compareVersions(left.agent_version ?? "", right.agent_version ?? "");
      } else if (sortKey === "last_user") {
        result = compareText(left.last_logged_in_user ?? "", right.last_logged_in_user ?? "");
      } else {
        result = (left.last_seen_at ?? 0) - (right.last_seen_at ?? 0);
      }
      if (result === 0) {
        result = compareText(left.name ?? "", right.name ?? "");
      }
      return result * direction;
    });
  }, [devices, groupFilter, osFilter, searchTerm, sortDirection, sortKey, statusFilter, t]);

  function toggleSort(key: DeviceSortKey) {
    if (sortKey === key) {
      setSortDirection((current) => current === "asc" ? "desc" : "asc");
      return;
    }
    setSortKey(key);
    setSortDirection("asc");
  }

  function SortableTh({ column, label, className = "" }: { column: DeviceSortKey; label: string; className?: string }) {
    const active = sortKey === column;
    return (
      <Th className={className}>
        <button
          type="button"
          className={`inline-flex items-center gap-1 font-semibold uppercase tracking-wider transition hover:text-slate-300 ${active ? "text-cyan-300" : ""}`}
          onClick={() => toggleSort(column)}
          title={t("Ordenar por {column}", { column: label })}
        >
          <span>{label}</span>
          <span aria-hidden="true" className="text-[10px]">{active ? (sortDirection === "asc" ? "▲" : "▼") : "↕"}</span>
        </button>
      </Th>
    );
  }

  function clearFilters() {
    setSearchTerm("");
    setStatusFilter("all");
    setGroupFilter("all");
    setOSFilter("all");
  }

  function deviceLinkProps(device: Device) {
    const base = `#/dispositivos/${encodeURIComponent(device.id)}`;
    if (openInNewTab) {
      return { href: `${base}?nt=1`, target: "_blank" as const, rel: "noopener noreferrer" };
    }
    return { href: base };
  }

  async function toggleOpenInNewTab(checked: boolean) {
    const next = { ...preferences, open_devices_in_new_tab: checked };
    setPreferences(next);
    try {
      const response = await api<UserInterfacePreferencesResponse>("/users/me/preferences", { method: "PUT", body: next });
      setPreferences(response.preferences);
    } catch {
      setPreferences(preferences);
    }
  }

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const devicesRequest = api<DevicesResponse>("/devices");
      const groupsRequest = api<DeviceGroupsResponse>("/device-groups");
      const updatesRequest = isAdmin ? api<CurrentAgentUpdateResponse>("/agent-updates/current") : Promise.resolve<CurrentAgentUpdateResponse | null>(null);
      const [devicesResponse, groupsResponse, updateResponse] = await Promise.all([devicesRequest, groupsRequest, updatesRequest]);
      setDevices(devicesResponse.devices);
      setGroups(groupsResponse.groups);
      setAgentUpdates(updateResponse ? updateResponse.updates ?? (updateResponse.update ? [updateResponse.update] : []) : []);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os dispositivos."));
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
    const interval = window.setInterval(() => {
      if (!cancelled) {
        void loadData(false);
      }
    }, 5000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, []);

  useEffect(() => {
    function handleHashChange() {
      setStatusFilter(statusFilterFromHash());
      setGroupFilter(groupFilterFromHash());
    }
    window.addEventListener("hashchange", handleHashChange);
    return () => window.removeEventListener("hashchange", handleHashChange);
  }, []);

  async function approveDevice(device: Device) {
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}/approve`, { method: "POST" });
      setNotice(t("Dispositivo {name} aprovado.", { name: device.name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível aprovar o dispositivo."));
    } finally {
      setActionDeviceID("");
    }
  }

  function updateAgent(device: Device) {
    const agentUpdate = agentUpdateForDevice(device, agentUpdates);
    if (!agentUpdate) {
      return;
    }
    setConfirmation({ type: "update", device, version: agentUpdate.version });
  }

  async function performUpdateAgent(device: Device, version: string) {
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}/update-agent`, { method: "POST" });
      setNotice(t("Atualização do agente de {name} solicitada para a versão {version}.", { name: device.name, version }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a atualização do agente."));
    } finally {
      setActionDeviceID("");
    }
  }

  function removeDevice(device: Device) {
    setConfirmation({ type: "remove", device });
  }

  async function performRemoveDevice(device: Device) {
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${device.id}`, { method: "DELETE" });
      setNotice(t("Dispositivo {name} removido.", { name: device.name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover o dispositivo."));
    } finally {
      setActionDeviceID("");
    }
  }

  function confirmDeviceAction() {
    if (!confirmation) {
      return;
    }
    const action = confirmation;
    setConfirmation(null);
    if (action.type === "update") {
      void performUpdateAgent(action.device, action.version);
    } else {
      void performRemoveDevice(action.device);
    }
  }

  function openQuickActionsMenu(device: Device, anchor: HTMLElement) {
    if (menuDeviceID === device.id) {
      setMenuState(null);
      return;
    }
    const rect = anchor.getBoundingClientRect();
    const menuWidth = 224;
    const left = Math.max(8, Math.min(rect.right - menuWidth, window.innerWidth - menuWidth - 8));
    setMenuState({ deviceID: device.id, top: rect.bottom + 4, left });
  }

  function captureSupported(device: Device) {
    const osType = device.os_type?.toLowerCase() ?? "";
    return (osType === "windows" || osType === "linux") && versionAtLeast(device.agent_version, 0, 2, 26);
  }

  async function captureDeviceScreen(device: Device) {
    if (capturingDeviceID) {
      return;
    }
    setCapturingDeviceID(device.id);
    setError("");
    setNotice(t("Capturando a tela de {name} — o arquivo será baixado neste computador.", { name: device.name }));
    const result = await captureDesktopAndDownload(
      device.id,
      device.name || device.hostname || "",
      t("Não foi possível concluir a captura neste dispositivo."),
    );
    setCapturingDeviceID("");
    if (result.ok) {
      setNotice(t("Captura de {name} baixada neste computador.", { name: device.name }));
    } else {
      setNotice("");
      setError(result.error || t("Não foi possível concluir a captura neste dispositivo."));
    }
  }

  async function performRename(device: Device, rawName: string) {
    const name = rawName.trim();
    setRenameTarget(null);
    if (!name || name === device.name) {
      return;
    }
    setActionDeviceID(device.id);
    setError("");
    try {
      await api(`/devices/${encodeURIComponent(device.id)}`, { method: "PATCH", body: { name } });
      setNotice(t("Dispositivo renomeado para {name}.", { name }));
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível renomear o dispositivo."));
    } finally {
      setActionDeviceID("");
    }
  }

  function openGroupEditor(device: Device) {
    setGroupTarget(device);
    setGroupSelection(device.groups?.map((group) => group.id) ?? []);
  }

  function toggleGroupSelection(groupID: string) {
    setGroupSelection((current) => current.includes(groupID) ? current.filter((id) => id !== groupID) : [...current, groupID]);
  }

  async function saveGroupSelection() {
    if (!groupTarget) {
      return;
    }
    const device = groupTarget;
    const before = new Set(device.groups?.map((group) => group.id) ?? []);
    const after = new Set(groupSelection);
    const added = [...after].filter((id) => !before.has(id));
    const removed = [...before].filter((id) => !after.has(id));
    setGroupBusy(true);
    setError("");
    try {
      for (const groupID of added) {
        await api(`/device-groups/${encodeURIComponent(groupID)}/members/${encodeURIComponent(device.id)}`, { method: "POST" });
      }
      for (const groupID of removed) {
        await api(`/device-groups/${encodeURIComponent(groupID)}/members/${encodeURIComponent(device.id)}`, { method: "DELETE" });
      }
      if (added.length === 0 && removed.length === 0) {
        setGroupTarget(null);
        return;
      }
      setNotice(t("Grupos de {name} atualizados.", { name: device.name }));
      setGroupTarget(null);
      await loadData(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar os grupos do dispositivo."));
    } finally {
      setGroupBusy(false);
    }
  }

  function renderDeviceActions(device: Device) {
    if (!isAdmin) {
      return null;
    }
    const agentUpdate = agentUpdateForDevice(device, agentUpdates);
    return (
      <div className="flex flex-wrap items-center gap-1.5">
        {device.status === "pending" ? (
          <Button size="sm" variant="secondary" className="border-emerald-600/60 text-emerald-300 hover:border-emerald-500" disabled={actionDeviceID === device.id} onClick={() => void approveDevice(device)}>
            {t("Aprovar")}
          </Button>
        ) : null}
        {agentUpdate ? (
          <Button size="sm" variant="secondary" disabled={actionDeviceID === device.id} onClick={() => void updateAgent(device)}>
            {t("Atualizar para {version}", { version: agentUpdate.version })}
          </Button>
        ) : null}
        <Button
          size="sm"
          variant="ghost"
          className="px-2"
          disabled={actionDeviceID === device.id}
          onClick={(event) => openQuickActionsMenu(device, event.currentTarget)}
          title={t("Ações rápidas")}
          aria-label={t("Ações rápidas")}
          aria-expanded={menuDeviceID === device.id}
        >
          <Icon name="menu" size={15} />
        </Button>
      </div>
    );
  }

  const hasActiveFilters = searchTerm.trim() !== "" || statusFilter !== "all" || groupFilter !== "all" || osFilter !== "all";

  return (
    <div className="space-y-5">
      <PageHeader
        title={t("Dispositivos")}
        description={isAdmin ? t("Aprove autorregistros, acompanhe o estado da conexão e gerencie os agentes administrados.") : t("Acompanhe o estado da conexão e abra os agentes administrados.")}
        actions={<span className="text-xs text-slate-500">{t("Exibindo {shown} de {total} dispositivo(s)", { shown: filteredDevices.length, total: devices.length })}</span>}
      />

      {error ? <Alert variant="error">{error}</Alert> : null}
      {notice ? <Alert variant="success">{notice}</Alert> : null}
      {loading ? <Alert variant="info">{t("Carregando dispositivos...")}</Alert> : null}

      <Panel
        title={t("Inventário de dispositivos")}
        description={isAdmin ? t("Autorregistros silenciosos permanecem pendentes até aprovação e não contam como licença.") : t("Dispositivos aprovados aparecem nesta lista com estado de conexão e inventário resumido.")}
        flush
      >
        {/* Toolbar de filtros */}
        <div className="flex flex-col gap-2 border-b border-slate-800 px-4 py-3 sm:px-5 lg:flex-row lg:items-center">
          <div className="relative min-w-0 flex-1">
            <Icon name="search" size={14} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-slate-500" />
            <input
              type="search"
              aria-label={t("Buscar")}
              placeholder={t("Nome, hostname, sistema, agente ou status")}
              className="w-full rounded-md border border-slate-700 bg-slate-950 py-1.5 pl-8 pr-3 text-xs text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={searchTerm}
              onChange={(event) => setSearchTerm(event.target.value)}
            />
          </div>
          <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center">
            <div className="grid grid-cols-[minmax(0,1fr)_auto] gap-2 sm:contents">
              <select aria-label={t("Ordenar por")} className={filterSelectClasses} value={sortKey} onChange={(event) => { setSortKey(event.target.value as DeviceSortKey); setSortDirection("asc"); }}>
                <option value="name">{t("Ordenar: nome")}</option>
                <option value="status">{t("Ordenar: status")}</option>
                <option value="hostname">{t("Ordenar: hostname")}</option>
                <option value="system">{t("Ordenar: sistema")}</option>
                <option value="agent">{t("Ordenar: agente")}</option>
                <option value="last_user">{t("Ordenar: último usuário")}</option>
                <option value="last_seen">{t("Ordenar: último contato")}</option>
              </select>
              <Button size="sm" variant="secondary" type="button" className="w-10 sm:w-auto" onClick={() => setSortDirection((current) => current === "asc" ? "desc" : "asc")} title={t("Alternar direção da ordenação")}>
                {sortDirection === "asc" ? "↑" : "↓"}
              </Button>
            </div>
            <div className="grid grid-cols-3 gap-2 sm:contents">
              <select aria-label={t("Status")} className={filterSelectClasses} value={statusFilter} onChange={(event) => setStatusFilter(event.target.value as DeviceStatusFilter)}>
                <option value="all">{t("Status: todos")}</option>
                <option value="pending">{t("Aguardando autorização")}</option>
                <option value="online">{t("Online")}</option>
                <option value="offline">{t("Offline")}</option>
                <option value="disabled">{t("Desabilitado")}</option>
              </select>
              <select aria-label={t("Grupo")} className={filterSelectClasses} value={groupFilter} onChange={(event) => setGroupFilter(event.target.value)}>
                <option value="all">{t("Grupo: todos")}</option>
                <option value="ungrouped">{t("Sem grupo")}</option>
                {groups.map((group) => (
                  <option key={group.id} value={group.id}>{group.name}</option>
                ))}
              </select>
              <select aria-label={t("Sistema")} className={filterSelectClasses} value={osFilter} onChange={(event) => setOSFilter(event.target.value)}>
                <option value="all">{t("Sistema: todos")}</option>
                {osOptions.map((osType) => (
                  <option key={osType} value={osType}>{osType}</option>
                ))}
              </select>
            </div>
            {hasActiveFilters ? (
              <Button size="sm" variant="ghost" type="button" className="self-start sm:self-auto" onClick={clearFilters}>
                {t("Limpar filtros")}
              </Button>
            ) : null}
            <label className="flex items-center gap-1.5 self-start text-xs text-slate-400 sm:self-auto" title={t("Quando marcado, as páginas dos dispositivos abrem em uma nova guia do navegador.")}>
              <input
                type="checkbox"
                className="h-3.5 w-3.5 rounded border-slate-600 bg-slate-950 accent-cyan-400"
                checked={openInNewTab}
                onChange={(event) => void toggleOpenInNewTab(event.target.checked)}
              />
              {t("Abrir em nova guia")}
            </label>
          </div>
        </div>

        {devices.length === 0 ? (
          <EmptyState
            title={t("Nenhum dispositivo registrado")}
            description={isAdmin ? t("Gere um código de ativação na página de códigos para registrar o primeiro agente.") : t("Nenhum dispositivo está registrado nesta instalação.")}
            action={isAdmin ? (
              <a href="#/codigos" className="inline-flex items-center gap-1.5 rounded-md bg-cyan-500 px-3 py-1.5 text-xs font-semibold text-slate-950 transition hover:bg-cyan-400">
                <Icon name="key" size={13} />
                {t("Gerar código de ativação")}
              </a>
            ) : undefined}
          />
        ) : filteredDevices.length === 0 ? (
          <EmptyState title={t("Nenhum dispositivo corresponde aos filtros selecionados.")} />
        ) : (
          <>
            <div className="divide-y divide-slate-800 md:hidden">
              {filteredDevices.map((device) => (
                <article key={device.id} className="space-y-2.5 px-4 py-3">
                  <div className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1.5">
                    <h3 className="min-w-0 flex-1 basis-32 truncate text-sm font-medium text-slate-100">
                      <a className="transition hover:text-cyan-300" {...deviceLinkProps(device)}>{device.name}</a>
                    </h3>
                    <StatusBadge tone={statusTone(device.status)}>{statusLabel(device.status, t)}</StatusBadge>
                  </div>
                  <dl className="grid gap-1 text-xs">
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Último contato")}</dt>
                      <dd className="text-right text-slate-300">{formatTimestamp(device.last_seen_at)}</dd>
                    </div>
                    <div className="flex items-start justify-between gap-4">
                      <dt className="text-slate-500">{t("Último usuário")}</dt>
                      <dd className="break-all text-right text-slate-300">{device.last_logged_in_user ?? "—"}</dd>
                    </div>
                  </dl>
                  {renderDeviceActions(device)}
                </article>
              ))}
            </div>
            <div className="hidden md:block">
              <DataTable minWidth="62rem">
                <TableHead>
                  <tr>
                    <SortableTh column="name" label={t("Nome")} />
                    <SortableTh column="status" label={t("Status")} />
                    <SortableTh column="hostname" label={t("Hostname")} />
                    <SortableTh column="system" label={t("Sistema")} />
                    <SortableTh column="agent" label={t("Agente")} />
                    <SortableTh column="last_user" label={t("Último usuário")} />
                    <SortableTh column="last_seen" label={t("Último contato")} />
                    {isAdmin ? <Th className="text-right">{t("Ações")}</Th> : null}
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800">
                  {filteredDevices.map((device) => (
                    <TableRow key={device.id}>
                      <Td className="font-medium">
                        <a className="text-slate-100 transition hover:text-cyan-300" {...deviceLinkProps(device)}>{device.name}</a>
                        <div className="mt-1"><DeviceGroupBadges device={device} emptyLabel={t("Sem grupo")} /></div>
                      </Td>
                      <Td>
                        <StatusBadge tone={statusTone(device.status)}>{statusLabel(device.status, t)}</StatusBadge>
                      </Td>
                      <Td className="font-mono text-xs text-slate-300">{device.hostname ?? "—"}</Td>
                      <Td className="text-slate-300">{formatDeviceSystem(device) || "—"}</Td>
                      <Td className="font-mono text-xs text-slate-300">{device.agent_version ?? "—"}</Td>
                      <Td className="break-words text-xs text-slate-300">{device.last_logged_in_user ?? "—"}</Td>
                      <Td className="whitespace-nowrap text-xs text-slate-400">{formatTimestamp(device.last_seen_at)}</Td>
                      {isAdmin ? (
                        <Td>
                          <div className="flex justify-end">{renderDeviceActions(device)}</div>
                        </Td>
                      ) : null}
                    </TableRow>
                  ))}
                </tbody>
              </DataTable>
            </div>
          </>
        )}
      </Panel>

      {confirmation?.type === "update" ? (
        <ConfirmDialog
          title={t("Atualizar agente")}
          description={t("Atualizar o agente de {name} para a versão {version}? O dispositivo ficará offline por alguns instantes.", { name: confirmation.device.name, version: confirmation.version })}
          confirmLabel={t("Atualizar")}
          onConfirm={confirmDeviceAction}
          onCancel={() => setConfirmation(null)}
        />
      ) : null}
      {confirmation?.type === "remove" ? (
        <ConfirmDialog
          title={confirmation.device.status === "pending" ? t("Rejeitar dispositivo") : t("Remover dispositivo")}
          description={t("Remover/rejeitar o dispositivo {name}?", { name: confirmation.device.name })}
          confirmLabel={confirmation.device.status === "pending" ? t("Rejeitar") : t("Remover")}
          destructive
          onConfirm={confirmDeviceAction}
          onCancel={() => setConfirmation(null)}
        />
      ) : null}

      {menuState ? (() => {
        const menuDevice = devices.find((device) => device.id === menuState.deviceID);
        if (!menuDevice) {
          return null;
        }
        const captureEnabled = menuDevice.status === "online" && captureSupported(menuDevice) && !capturingDeviceID;
        const captureReason = !captureSupported(menuDevice)
          ? t("Disponível com agente 0.2.26 ou superior em Windows/Linux.")
          : menuDevice.status !== "online"
            ? t("Disponível com o dispositivo online.")
            : "";
        const itemClasses = "flex w-full items-center gap-2 px-3 py-2 text-left text-xs text-slate-200 transition hover:bg-slate-800 disabled:cursor-not-allowed disabled:text-slate-600 disabled:hover:bg-transparent";
        return (
          <div
            ref={menuRef}
            role="menu"
            className="fixed z-50 w-56 overflow-hidden rounded-md border border-slate-700 bg-slate-900 py-1 shadow-xl"
            style={{ top: menuState.top, left: menuState.left }}
          >
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              disabled={!captureEnabled}
              title={captureReason}
              onClick={() => {
                setMenuState(null);
                void captureDeviceScreen(menuDevice);
              }}
            >
              <Icon name="monitor" size={14} className="shrink-0 text-slate-400" />
              {capturingDeviceID === menuDevice.id ? t("Capturando...") : t("Capturar tela")}
            </button>
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              onClick={() => {
                setMenuState(null);
                setRenameTarget(menuDevice);
              }}
            >
              <Icon name="devices" size={14} className="shrink-0 text-slate-400" />
              {t("Renomear")}
            </button>
            <button
              type="button"
              role="menuitem"
              className={itemClasses}
              disabled={groups.length === 0}
              title={groups.length === 0 ? t("Nenhum grupo criado — crie grupos na página de grupos.") : ""}
              onClick={() => {
                setMenuState(null);
                openGroupEditor(menuDevice);
              }}
            >
              <Icon name="groups" size={14} className="shrink-0 text-slate-400" />
              {(menuDevice.groups?.length ?? 0) === 0 ? t("Adicionar ao grupo") : t("Mover para grupo")}
            </button>
            <div className="my-1 border-t border-slate-800" />
            <button
              type="button"
              role="menuitem"
              className={`${itemClasses} text-red-300 hover:bg-red-500/10`}
              onClick={() => {
                setMenuState(null);
                void removeDevice(menuDevice);
              }}
            >
              <Icon name="x" size={14} className="shrink-0 text-red-400" />
              {menuDevice.status === "pending" ? t("Rejeitar") : t("Remover")}
            </button>
          </div>
        );
      })() : null}

      {renameTarget ? (
        <PromptDialog
          title={t("Renomear dispositivo")}
          description={t("O nome identifica o dispositivo no console e não altera o hostname do sistema operacional.")}
          label={t("Nome do dispositivo")}
          initialValue={renameTarget.name}
          confirmLabel={t("Renomear")}
          validate={(value) => {
            const name = value.trim();
            if (!name) {
              return t("O nome do dispositivo não pode estar vazio.");
            }
            if ([...name].length > 120) {
              return t("O nome do dispositivo excede o limite de 120 caracteres.");
            }
            return "";
          }}
          onSubmit={(value) => void performRename(renameTarget, value)}
          onCancel={() => setRenameTarget(null)}
        />
      ) : null}

      {groupTarget ? (
        <DialogFrame
          title={(groupTarget.groups?.length ?? 0) === 0 ? t("Adicionar ao grupo") : t("Mover para grupo")}
          description={t("Marque os grupos dos quais {name} deve participar. Um dispositivo pode participar de mais de um grupo.", { name: groupTarget.name })}
          onClose={() => setGroupTarget(null)}
        >
          <div className="mt-4 max-h-64 space-y-1 overflow-y-auto rounded-md border border-slate-800 bg-slate-950 p-2">
            {groups.map((group) => (
              <label key={group.id} className="flex cursor-pointer items-center gap-2.5 rounded px-2 py-1.5 text-sm text-slate-200 transition hover:bg-slate-800/60">
                <input
                  type="checkbox"
                  className="h-4 w-4 rounded border-slate-600 bg-slate-950 accent-cyan-400"
                  checked={groupSelection.includes(group.id)}
                  onChange={() => toggleGroupSelection(group.id)}
                />
                <span className="min-w-0 flex-1 truncate">{group.name}</span>
              </label>
            ))}
          </div>
          <div className="mt-5 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
            <Button type="button" variant="secondary" className="w-full sm:w-auto" onClick={() => setGroupTarget(null)}>
              {t("Cancelar")}
            </Button>
            <Button type="button" className="w-full sm:w-auto" loading={groupBusy} onClick={() => void saveGroupSelection()}>
              {t("Salvar grupos")}
            </Button>
          </div>
        </DialogFrame>
      ) : null}
    </div>
  );
}
