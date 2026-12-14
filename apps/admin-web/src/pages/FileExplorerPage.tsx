import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from "react";
import { api } from "../lib/api";
import { formatBytes, formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import { versionAtLeast } from "../components/RemoteOperations";
import type {
  Device,
  DeviceFileEntry,
  DeviceFileListResponse,
  DeviceFileOperationResponse,
  DevicesResponse,
  FileCopyJob,
  FileCopyJobResponse,
  FileCopyJobsResponse,
  FileTransfer,
  FileTransferResponse,
  FileTransfersResponse,
} from "../types";
import { Alert, Button, Card, ConfirmDialog, DataTable, EmptyState, Panel, PromptDialog, StatusBadge, TableHead, TableRow, Td, Th } from "../components/ui";

type PaneSide = "left" | "right";

interface PaneState {
  deviceId: string;
  path: string;
  pathInput: string;
  parentPath?: string;
  entries: DeviceFileEntry[];
  selectedPath?: string;
  loading: boolean;
  operating: boolean;
  error: string;
  truncated: boolean;
}

interface DraggedEntry {
  sourceSide: PaneSide;
  path: string;
  name: string;
  isDir: boolean;
}

type FileOperationDialogState =
  | { type: "mkdir"; side: PaneSide; initialValue: string }
  | { type: "rename"; side: PaneSide; initialValue: string; selectedPath: string }
  | { type: "delete"; side: PaneSide; selectedPath: string; targetType: string };

const emptyPane: PaneState = {
  deviceId: "",
  path: "",
  pathInput: "",
  entries: [],
  loading: false,
  operating: false,
  error: "",
  truncated: false,
};

const dmcFileDragType = "application/x-dmc-file-entry";

function defaultPathForOS(osType?: string) {
  return osType?.toLowerCase() === "linux" ? "/" : "C:\\";
}

function pathSeparatorForOS(osType?: string) {
  return osType?.toLowerCase() === "linux" ? "/" : "\\";
}

function joinRemotePath(directory: string, name: string, osType?: string) {
  const separator = pathSeparatorForOS(osType);
  const trimmedDirectory = directory.trim();
  if (trimmedDirectory === "") {
    return name;
  }
  if (trimmedDirectory.endsWith("/") || trimmedDirectory.endsWith("\\")) {
    return trimmedDirectory + name;
  }
  return trimmedDirectory + separator + name;
}

function isAbsoluteRemotePath(path: string, osType?: string) {
  if (osType?.toLowerCase() === "linux") {
    return path.startsWith("/");
  }
  return /^[a-zA-Z]:[\\/]/.test(path) || path.startsWith("\\\\");
}

function resolveRemotePath(input: string, currentDirectory: string, osType?: string) {
  const trimmed = input.trim();
  if (isAbsoluteRemotePath(trimmed, osType)) {
    return trimmed;
  }
  return joinRemotePath(currentDirectory, trimmed, osType);
}

function cleanRemotePathSegments(input: string) {
  const absolute = input.startsWith("/");
  const parts: string[] = [];
  for (const part of input.split("/")) {
    if (!part || part === ".") {
      continue;
    }
    if (part === "..") {
      if (parts.length > 0 && parts[parts.length - 1] !== "..") {
        parts.pop();
      } else if (!absolute) {
        parts.push(part);
      }
      continue;
    }
    parts.push(part);
  }
  const joined = parts.join("/");
  if (absolute) {
    return joined ? `/${joined}` : "/";
  }
  return joined || ".";
}

function normalizeRemotePath(path: string, osType?: string) {
  const windows = osType?.toLowerCase() !== "linux";
  let normalized = path.trim().replace(/[\\/]+/g, "/");
  if (windows) {
    normalized = normalized.toLowerCase();
  }
  normalized = cleanRemotePathSegments(normalized);
  return windows ? normalized.split("/").join("\\") : normalized;
}

function sameRemotePath(left: string, right: string, osType?: string) {
  return normalizeRemotePath(left, osType) === normalizeRemotePath(right, osType);
}

function isSameOrDescendantRemotePath(path: string, ancestor: string, osType?: string) {
  const normalizedPath = normalizeRemotePath(path, osType);
  const normalizedAncestor = normalizeRemotePath(ancestor, osType);
  if (normalizedPath === normalizedAncestor) {
    return true;
  }
  const separator = pathSeparatorForOS(osType);
  const prefix = normalizedAncestor.endsWith(separator) ? normalizedAncestor : normalizedAncestor + separator;
  return normalizedPath.startsWith(prefix);
}

function fileNameOfPath(path: string) {
  const parts = path.split(/[\\/]/).filter(Boolean);
  return parts[parts.length - 1] ?? path;
}

function deviceLabel(device: Device) {
  return `${device.name}${device.hostname ? ` (${device.hostname})` : ""}`;
}

function transferTone(state: string) {
  if (state === "completed") return "success" as const;
  if (state === "failed" || state === "cancelled") return "error" as const;
  return "info" as const;
}

function transferActive(state: string) {
  return state === "queued" || state === "running";
}

function fileOperationCompatible(device?: Device) {
  return Boolean(device && versionAtLeast(device.agent_version, 0, 1, 39));
}

function draggedEntryFromEvent(event: DragEvent): DraggedEntry | null {
  const raw = event.dataTransfer.getData(dmcFileDragType);
  if (!raw) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw) as DraggedEntry;
    if ((parsed.sourceSide === "left" || parsed.sourceSide === "right") && parsed.path && parsed.name) {
      return parsed;
    }
  } catch {
    return null;
  }
  return null;
}

function hasInternalFileDrag(event: DragEvent) {
  return event.dataTransfer.types.includes(dmcFileDragType);
}

export default function FileExplorerPage({ initialDeviceId }: { initialDeviceId?: string }) {
  const { t } = usePreferences();
  const [devices, setDevices] = useState<Device[]>([]);
  const [devicesError, setDevicesError] = useState("");
  const [panes, setPanes] = useState<Record<PaneSide, PaneState>>({ left: emptyPane, right: emptyPane });
  const [refreshTokens, setRefreshTokens] = useState<Record<PaneSide, number>>({ left: 0, right: 0 });
  const [transfers, setTransfers] = useState<FileTransfer[]>([]);
  const [copyJobs, setCopyJobs] = useState<FileCopyJob[]>([]);
  const [transferError, setTransferError] = useState("");
  const [overwrite, setOverwrite] = useState(false);
  const [fileOperationDialog, setFileOperationDialog] = useState<FileOperationDialogState | null>(null);
  const initializedRef = useRef(false);
  const panesRef = useRef(panes);

  const deviceById = useMemo(() => new Map(devices.map((device) => [device.id, device])), [devices]);
  const onlineDevices = useMemo(() => devices.filter((device) => device.status === "online"), [devices]);

  const updatePane = useCallback((side: PaneSide, patch: Partial<PaneState>) => {
    setPanes((current) => ({ ...current, [side]: { ...current[side], ...patch } }));
  }, []);

  const loadPane = useCallback(async (side: PaneSide, deviceId: string, path: string) => {
    if (!deviceId || !path) {
      return;
    }
    updatePane(side, { loading: true, error: "" });
    try {
      const result = await api<DeviceFileListResponse>(`/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(path)}`);
      if (result.state !== "ok") {
        updatePane(side, { loading: false, error: result.error || t("O agente não conseguiu listar o diretório."), entries: [], selectedPath: undefined });
        return;
      }
      updatePane(side, {
        loading: false,
        error: "",
        path: result.path,
        pathInput: result.path,
        parentPath: result.parent_path || undefined,
        entries: result.entries,
        truncated: Boolean(result.truncated),
        selectedPath: undefined,
      });
    } catch (cause) {
      updatePane(side, {
        loading: false,
        error: cause instanceof Error ? cause.message : t("Não foi possível listar os arquivos."),
        entries: [],
        selectedPath: undefined,
      });
    }
  }, [t, updatePane]);

  useEffect(() => {
    let cancelled = false;
    async function loadDevices() {
      try {
        const response = await api<DevicesResponse>("/devices");
        if (cancelled) {
          return;
        }
        setDevices(response.devices);
        setDevicesError("");
        if (!initializedRef.current) {
          initializedRef.current = true;
          const initial = response.devices.find((device) => device.id === initialDeviceId && device.status === "online");
          if (initial) {
            const initialPath = defaultPathForOS(initial.os_type);
            setPanes((current) => ({
              ...current,
              left: { ...current.left, deviceId: initial.id, path: initialPath, pathInput: initialPath },
            }));
            void loadPane("left", initial.id, initialPath);
          }
        }
      } catch (cause) {
        if (!cancelled) {
          setDevicesError(cause instanceof Error ? cause.message : t("Não foi possível carregar os dispositivos."));
        }
      }
    }
    void loadDevices();
    return () => {
      cancelled = true;
    };
  }, [initialDeviceId, loadPane, t]);

  useEffect(() => {
    panesRef.current = panes;
  }, [panes]);

  useEffect(() => {
    for (const side of ["left", "right"] as const) {
      const pane = panesRef.current[side];
      if (pane.deviceId && pane.path && refreshTokens[side] > 0) {
        void loadPane(side, pane.deviceId, pane.path);
      }
    }
  }, [refreshTokens.left, refreshTokens.right, loadPane]);

  useEffect(() => {
    let cancelled = false;
    const previousStates = new Map<string, string>();
    async function pollTransfers() {
      try {
        const response = await api<FileTransfersResponse>("/file-transfers");
        if (cancelled) {
          return;
        }
        const ordered = [...response.transfers].sort((a, b) => b.created_at - a.created_at);
        let shouldRefresh = false;
        for (const transfer of ordered) {
          const previousState = previousStates.get(transfer.id);
          if (previousState && transferActive(previousState) && !transferActive(transfer.state)) {
            shouldRefresh = true;
          }
          previousStates.set(transfer.id, transfer.state);
        }
        setTransfers(ordered);
        if (shouldRefresh) {
          setRefreshTokens((current) => ({ left: current.left + 1, right: current.right + 1 }));
        }
      } catch (cause) {
        if (!cancelled) {
          setTransferError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar as transferências."));
        }
      }
    }
    void pollTransfers();
    const interval = window.setInterval(() => void pollTransfers(), 1800);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [t]);

  useEffect(() => {
    let cancelled = false;
    const previousStates = new Map<string, string>();
    async function pollCopyJobs() {
      try {
        const response = await api<FileCopyJobsResponse>("/file-copy-jobs");
        if (cancelled) {
          return;
        }
        const ordered = [...response.copy_jobs].sort((a, b) => b.created_at - a.created_at);
        let shouldRefresh = false;
        for (const job of ordered) {
          const previousState = previousStates.get(job.id);
          if (previousState && transferActive(previousState) && !transferActive(job.state)) {
            shouldRefresh = true;
          }
          previousStates.set(job.id, job.state);
        }
        setCopyJobs(ordered);
        if (shouldRefresh) {
          setRefreshTokens((current) => ({ left: current.left + 1, right: current.right + 1 }));
        }
      } catch (cause) {
        if (!cancelled) {
          setTransferError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar as cópias de pastas."));
        }
      }
    }
    void pollCopyJobs();
    const interval = window.setInterval(() => void pollCopyJobs(), 1800);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [t]);

  function selectDevice(side: PaneSide, deviceId: string) {
    if (!deviceId) {
      updatePane(side, { ...emptyPane });
      return;
    }
    const device = deviceById.get(deviceId);
    const path = defaultPathForOS(device?.os_type);
    updatePane(side, { deviceId, path, pathInput: path, entries: [], selectedPath: undefined, error: "", parentPath: undefined });
    void loadPane(side, deviceId, path);
  }

  function navigateTo(side: PaneSide, path: string) {
    const pane = panes[side];
    if (!pane.deviceId || pane.loading) {
      return;
    }
    void loadPane(side, pane.deviceId, path);
  }

  function requestFileOperation(side: PaneSide, operation: "mkdir" | "rename" | "delete") {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    const selected = pane.entries.find((entry) => entry.path === pane.selectedPath);
    if (!device || pane.operating) {
      return;
    }
    if (operation === "mkdir") {
      setFileOperationDialog({ type: "mkdir", side, initialValue: joinRemotePath(pane.path, t("Nova pasta"), device.os_type) });
      return;
    }
    if (!selected) {
      updatePane(side, { error: t("Selecione um arquivo ou pasta primeiro.") });
      return;
    }
    if (operation === "rename") {
      setFileOperationDialog({ type: "rename", side, initialValue: selected.name, selectedPath: selected.path });
      return;
    }
    setFileOperationDialog({ type: "delete", side, selectedPath: selected.path, targetType: selected.is_dir ? t("a pasta vazia") : t("o arquivo") });
  }

  async function performFileOperation(side: PaneSide, operation: "mkdir" | "rename" | "delete", path: string, newPath = "") {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || pane.operating) {
      return;
    }
    updatePane(side, { operating: true, error: "" });
    try {
      const result = await api<DeviceFileOperationResponse>(`/devices/${encodeURIComponent(device.id)}/files/operations`, {
        method: "POST",
        body: { operation, path, new_path: newPath },
      });
      if (result.state !== "ok") {
        updatePane(side, { operating: false, error: result.error || t("A operação de arquivo falhou.") });
        return;
      }
      updatePane(side, { operating: false });
      void loadPane(side, device.id, pane.path);
    } catch (cause) {
      updatePane(side, { operating: false, error: cause instanceof Error ? cause.message : t("Não foi possível executar a operação de arquivo.") });
    }
  }

  function submitFileOperationDialog(value?: string) {
    const dialog = fileOperationDialog;
    if (!dialog) {
      return;
    }
    const pane = panes[dialog.side];
    const device = deviceById.get(pane.deviceId);
    setFileOperationDialog(null);
    if (!device) {
      return;
    }
    if (dialog.type === "mkdir") {
      const path = resolveRemotePath(value || "", pane.path, device.os_type);
      void performFileOperation(dialog.side, "mkdir", path);
      return;
    }
    if (dialog.type === "rename") {
      const input = (value || "").trim();
      if (!input || input === dialog.initialValue) {
        return;
      }
      const newPath = resolveRemotePath(input, pane.path, device.os_type);
      void performFileOperation(dialog.side, "rename", dialog.selectedPath, newPath);
      return;
    }
    void performFileOperation(dialog.side, "delete", dialog.selectedPath);
  }

  async function startFileTransfer(sourceDevice: Device, sourcePath: string, targetDevice: Device, targetPath: string) {
    const response = await api<FileTransferResponse>("/file-transfers", {
      method: "POST",
      body: {
        source_device_id: sourceDevice.id,
        source_path: sourcePath,
        target_device_id: targetDevice.id,
        target_path: targetPath,
        overwrite,
      },
    });
    return response.transfer;
  }

  async function startFileCopyJob(sourceDevice: Device, sourcePath: string, targetDevice: Device, targetPath: string) {
    const response = await api<FileCopyJobResponse>("/file-copy-jobs", {
      method: "POST",
      body: {
        source_device_id: sourceDevice.id,
        source_path: sourcePath,
        target_device_id: targetDevice.id,
        target_path: targetPath,
        overwrite,
      },
    });
    setCopyJobs((current) => [response.copy_job, ...current.filter((job) => job.id !== response.copy_job.id)]);
    return response.copy_job;
  }

  function copyEntryToDirectory(dragged: DraggedEntry, targetSide: PaneSide, targetDirectory: string) {
    const source = panes[dragged.sourceSide];
    const target = panes[targetSide];
    const sourceDevice = deviceById.get(source.deviceId);
    const targetDevice = deviceById.get(target.deviceId);
    setTransferError("");
    if (!sourceDevice || !targetDevice) {
      setTransferError(t("Selecione um dispositivo de destino antes de arrastar arquivos ou pastas."));
      return;
    }
    if (!fileOperationCompatible(sourceDevice) || !fileOperationCompatible(targetDevice)) {
      setTransferError(t("Origem e destino precisam usar agente 0.1.39 ou superior."));
      return;
    }
    if (!targetDirectory) {
      setTransferError(t("Abra um diretório de destino antes de copiar."));
      return;
    }
    const targetPath = joinRemotePath(targetDirectory, dragged.name, targetDevice.os_type);
    if (sourceDevice.id === targetDevice.id && sameRemotePath(dragged.path, targetPath, sourceDevice.os_type)) {
      setTransferError(t("Origem e destino são o mesmo item."));
      return;
    }
    if (dragged.isDir && sourceDevice.id === targetDevice.id && isSameOrDescendantRemotePath(targetPath, dragged.path, sourceDevice.os_type)) {
      setTransferError(t("Não é possível copiar uma pasta para dentro dela mesma."));
      return;
    }

    if (!dragged.isDir) {
      void startFileTransfer(sourceDevice, dragged.path, targetDevice, targetPath).catch((cause) => {
        setTransferError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a transferência."));
      });
      return;
    }

    void startFileCopyJob(sourceDevice, dragged.path, targetDevice, targetPath).catch((cause) => {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a cópia recursiva persistente."));
    });
  }

  function copySelection(sourceSide: PaneSide) {
    const targetSide: PaneSide = sourceSide === "left" ? "right" : "left";
    const source = panes[sourceSide];
    const target = panes[targetSide];
    const selected = source.entries.find((entry) => entry.path === source.selectedPath);
    if (!selected) {
      setTransferError(t("Selecione um arquivo ou pasta no painel de origem."));
      return;
    }
    copyEntryToDirectory({ sourceSide, path: selected.path, name: selected.name, isDir: selected.is_dir }, targetSide, target.path);
  }

  function handlePaneDrop(targetSide: PaneSide, event: DragEvent) {
    event.preventDefault();
    const dragged = draggedEntryFromEvent(event);
    if (!dragged) {
      return;
    }
    copyEntryToDirectory(dragged, targetSide, panes[targetSide].path);
  }

  function handleDirectoryDrop(targetSide: PaneSide, targetEntry: DeviceFileEntry, event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
    const dragged = draggedEntryFromEvent(event);
    if (!dragged || !targetEntry.is_dir) {
      return;
    }
    copyEntryToDirectory(dragged, targetSide, targetEntry.path);
  }

  function allowInternalDrop(event: DragEvent) {
    if (hasInternalFileDrag(event)) {
      event.preventDefault();
      event.dataTransfer.dropEffect = "copy";
    }
  }

  async function cancelTransfer(transfer: FileTransfer) {
    try {
      await api(`/file-transfers/${encodeURIComponent(transfer.id)}`, { method: "DELETE" });
    } catch (cause) {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a transferência."));
    }
  }

  async function cancelCopyJob(job: FileCopyJob) {
    try {
      await api(`/file-copy-jobs/${encodeURIComponent(job.id)}`, { method: "DELETE" });
    } catch (cause) {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a cópia de pasta."));
    }
  }

  function deviceOptionsForPane(pane: PaneState) {
    const current = deviceById.get(pane.deviceId);
    if (current && !onlineDevices.some((device) => device.id === current.id)) {
      return [current, ...onlineDevices];
    }
    return onlineDevices;
  }

  function renderPane(side: PaneSide, title: string) {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    const compatible = fileOperationCompatible(device);
    const selected = pane.entries.find((entry) => entry.path === pane.selectedPath);
    const directories = pane.entries.filter((entry) => entry.is_dir);
    const rootPath = defaultPathForOS(device?.os_type);
    const paneDeviceOptions = deviceOptionsForPane(pane);
    return (
      <Panel
        title={title}
        description={device ? deviceLabel(device) : t("Selecione um dispositivo online para abrir este painel.")}
        actions={(
          <>
            <Button size="sm" variant="secondary" type="button" onClick={() => requestFileOperation(side, "mkdir")} disabled={!compatible || pane.loading || pane.operating}>{t("Nova pasta")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => requestFileOperation(side, "rename")} disabled={!compatible || !selected || pane.loading || pane.operating}>{t("Renomear")}</Button>
            <Button size="sm" variant="danger" type="button" onClick={() => requestFileOperation(side, "delete")} disabled={!compatible || !selected || pane.loading || pane.operating}>{t("Excluir")}</Button>
          </>
        )}
        className="min-w-0"
        bodyClassName="space-y-4"
      >
        <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_auto]">
          <label className="block">
            <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Dispositivo")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={pane.deviceId}
              onChange={(event) => selectDevice(side, event.target.value)}
            >
              <option value="">{t("Selecione...")}</option>
              {paneDeviceOptions.map((item) => <option key={item.id} value={item.id}>{deviceLabel(item)}{item.status !== "online" ? ` • ${item.status}` : ""}</option>)}
            </select>
          </label>
          {device ? (
            <div className="flex items-end pb-1">
              <StatusBadge tone={compatible ? "success" : "warning"}>
                {compatible ? `${device.os_type ?? "—"} • ${device.agent_version ?? "—"}` : t("Requer agente 0.1.39+")}
              </StatusBadge>
            </div>
          ) : null}
        </div>

        <form
          className="grid grid-cols-[auto_minmax(0,1fr)_auto] gap-2 md:grid-cols-[auto_minmax(0,1fr)_auto_auto]"
          onSubmit={(event) => {
            event.preventDefault();
            navigateTo(side, pane.pathInput);
          }}
        >
          <Button type="button" variant="secondary" size="sm" onClick={() => pane.parentPath && navigateTo(side, pane.parentPath)} disabled={!pane.parentPath || pane.loading}>
            {t("Subir")}
          </Button>
          <input
            className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-1.5 font-mono text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
            value={pane.pathInput}
            onChange={(event) => updatePane(side, { pathInput: event.target.value })}
            disabled={!pane.deviceId || pane.loading}
            spellCheck={false}
            aria-label={t("Caminho")}
          />
          <Button type="submit" size="sm" disabled={!pane.deviceId || pane.loading || pane.pathInput.trim() === ""}>{t("Ir")}</Button>
          <Button type="button" variant="secondary" size="sm" className="col-span-3 md:col-span-1" onClick={() => navigateTo(side, pane.path)} disabled={!pane.deviceId || pane.loading}>{t("Atualizar")}</Button>
        </form>

        {pane.error ? <Alert variant="error">{pane.error}</Alert> : null}
        {pane.truncated ? <Alert variant="info">{t("O diretório possui muitas entradas; somente as primeiras 5000 foram exibidas.")}</Alert> : null}
        {device && !compatible ? <Alert variant="info">{t("Este agente precisa ser atualizado para a versão 0.1.39 ou superior para usar o explorador de arquivos.")}</Alert> : null}

        {!device ? (
          <EmptyState title={t("Painel aguardando seleção")} description={t("Escolha outro dispositivo online para comparar, arrastar e copiar arquivos ou pastas.")} />
        ) : (
          <div className="grid gap-3 lg:grid-cols-[13rem_minmax(0,1fr)]" onDragOver={allowInternalDrop} onDrop={(event) => handlePaneDrop(side, event)}>
            <aside className="overflow-hidden rounded-md border border-slate-800 bg-slate-950/50 lg:min-h-40">
              <div className="border-b border-slate-800 px-3 py-2 text-[11px] font-semibold uppercase tracking-wider text-slate-500">{t("Pastas")}</div>
              <div className="flex gap-1 overflow-x-auto p-1.5 lg:block lg:max-h-[31rem] lg:gap-0 lg:overflow-y-auto">
                <button
                  type="button"
                  className={`flex shrink-0 items-center gap-2 rounded px-2.5 py-2 text-left text-xs transition lg:w-full lg:py-1.5 ${sameRemotePath(pane.path || rootPath, rootPath, device.os_type) ? "bg-cyan-500/10 text-cyan-200" : "text-slate-300 hover:bg-slate-800/70"}`}
                  onClick={() => navigateTo(side, rootPath)}
                >
                  <span aria-hidden="true">▣</span>
                  <span className="truncate">{t("Raiz ({path})", { path: rootPath })}</span>
                </button>
                {pane.parentPath && !sameRemotePath(pane.parentPath, rootPath, device.os_type) ? (
                  <button
                    type="button"
                    className="flex shrink-0 items-center gap-2 rounded px-2.5 py-2 text-left text-xs text-slate-300 transition hover:bg-slate-800/70 lg:mt-1 lg:w-full lg:py-1.5"
                    onClick={() => navigateTo(side, pane.parentPath!)}
                  >
                    <span aria-hidden="true">↰</span>
                    <span className="truncate">{t("Pasta superior")}</span>
                  </button>
                ) : null}
                {directories.length === 0 ? (
                  <p className="px-2 py-3 text-xs text-slate-500">{t("Sem subpastas neste diretório.")}</p>
                ) : directories.map((entry) => (
                  <button
                    key={entry.path}
                    type="button"
                    title={entry.path}
                    className="flex shrink-0 items-center gap-2 rounded px-2.5 py-2 text-left text-xs text-cyan-100/90 transition hover:bg-slate-800/70 lg:mt-1 lg:w-full lg:py-1.5"
                    onClick={() => navigateTo(side, entry.path)}
                  >
                    <span aria-hidden="true">▣</span>
                    <span className="truncate">{entry.name}</span>
                  </button>
                ))}
              </div>
            </aside>

            <div className="max-h-[31rem] overflow-auto rounded-md border border-slate-800">
              <div className="divide-y divide-slate-800/70 md:hidden">
                {pane.parentPath ? (
                  <button
                    type="button"
                    className="flex w-full items-center gap-2 px-3 py-2.5 text-left text-sm text-cyan-300 transition hover:bg-slate-800/50"
                    onClick={() => navigateTo(side, pane.parentPath!)}
                  >
                    <span aria-hidden="true">↰</span> ..
                  </button>
                ) : null}
                {pane.entries.map((entry) => {
                  const isSelected = pane.selectedPath === entry.path;
                  return (
                    <div key={entry.path} className={`flex items-center gap-2 px-3 py-2 ${isSelected ? "bg-cyan-500/10" : ""}`}>
                      <button
                        type="button"
                        title={entry.path}
                        className="flex min-w-0 flex-1 items-center gap-2.5 rounded py-1 text-left"
                        onClick={() => updatePane(side, { selectedPath: entry.path })}
                      >
                        <span className={`shrink-0 ${entry.is_dir ? "text-cyan-300" : "text-slate-500"}`} aria-hidden="true">{entry.is_dir ? "▣" : "□"}</span>
                        <span className="min-w-0 flex-1">
                          <span className={`block truncate text-sm ${entry.is_dir ? "font-medium text-cyan-200" : "text-slate-200"}`}>{entry.name}</span>
                          <span className="mt-0.5 block text-[11px] text-slate-500">
                            {entry.is_dir ? formatTimestamp(entry.modified_at_ms) : `${formatBytes(entry.size_bytes)} • ${formatTimestamp(entry.modified_at_ms)}`}
                          </span>
                        </span>
                        {entry.is_symlink ? <span className="rounded border border-amber-500/30 px-1 text-[10px] text-amber-300">link</span> : null}
                      </button>
                      {entry.is_dir ? (
                        <Button type="button" size="sm" variant="ghost" onClick={() => navigateTo(side, entry.path)}>
                          {t("Abrir")}
                        </Button>
                      ) : null}
                    </div>
                  );
                })}
              </div>
              <div className="hidden md:block">
              <DataTable minWidth="38rem">
                <TableHead>
                  <tr>
                    <Th>{t("Nome")}</Th>
                    <Th className="w-32">{t("Tamanho")}</Th>
                    <Th className="w-44">{t("Modificado")}</Th>
                    <Th className="w-20">{t("Ação")}</Th>
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800/70">
                  {pane.parentPath ? (
                    <TableRow className="cursor-pointer">
                      <Td colSpan={4} className="py-2">
                        <button className="flex items-center gap-2 text-cyan-300 hover:text-cyan-200" type="button" onClick={() => navigateTo(side, pane.parentPath!)}>
                          <span aria-hidden="true">↰</span> ..
                        </button>
                      </Td>
                    </TableRow>
                  ) : null}
                  {pane.entries.map((entry) => {
                    const isSelected = pane.selectedPath === entry.path;
                    return (
                      <TableRow
                        key={entry.path}
                        className={`cursor-pointer ${isSelected ? "bg-cyan-500/10 hover:bg-cyan-500/15" : ""}`}
                        draggable
                        onDragStart={(event) => {
                          updatePane(side, { selectedPath: entry.path });
                          event.dataTransfer.setData(dmcFileDragType, JSON.stringify({ sourceSide: side, path: entry.path, name: entry.name, isDir: entry.is_dir }));
                          event.dataTransfer.effectAllowed = "copy";
                        }}
                        onDoubleClick={() => entry.is_dir ? navigateTo(side, entry.path) : undefined}
                        onDragOver={entry.is_dir ? allowInternalDrop : undefined}
                        onDrop={entry.is_dir ? (event) => handleDirectoryDrop(side, entry, event) : undefined}
                      >
                        <Td onClick={() => updatePane(side, { selectedPath: entry.path })}>
                          <div className="flex min-w-0 items-center gap-2.5">
                            <span className={`shrink-0 ${entry.is_dir ? "text-cyan-300" : "text-slate-500"}`} aria-hidden="true">{entry.is_dir ? "▣" : "□"}</span>
                            <span className={`min-w-0 truncate ${entry.is_dir ? "font-medium text-cyan-200" : "text-slate-200"}`} title={entry.path}>{entry.name}</span>
                            {entry.is_symlink ? <span className="rounded border border-amber-500/30 px-1 text-[10px] text-amber-300">link</span> : null}
                          </div>
                        </Td>
                        <Td className="text-slate-400" onClick={() => updatePane(side, { selectedPath: entry.path })}>{entry.is_dir ? "—" : formatBytes(entry.size_bytes)}</Td>
                        <Td className="text-xs text-slate-500" onClick={() => updatePane(side, { selectedPath: entry.path })}>{formatTimestamp(entry.modified_at_ms)}</Td>
                        <Td className="py-2 text-right">
                          {entry.is_dir ? (
                            <Button type="button" size="sm" variant="ghost" onClick={() => navigateTo(side, entry.path)}>
                              {t("Abrir")}
                            </Button>
                          ) : null}
                        </Td>
                      </TableRow>
                    );
                  })}
                </tbody>
              </DataTable>
              </div>
              {!pane.loading && pane.entries.length === 0 && pane.deviceId && compatible && !pane.error ? (
                <EmptyState title={t("Nenhum arquivo encontrado")} description={t("O diretório está vazio ou não possui itens visíveis para o serviço do agente.")} />
              ) : null}
              {pane.loading ? <div className="px-4 py-8 text-center text-sm text-slate-400">{t("Carregando diretório...")}</div> : null}
            </div>
          </div>
        )}
      </Panel>
    );
  }

  const leftSelected = panes.left.entries.find((entry) => entry.path === panes.left.selectedPath);
  const rightSelected = panes.right.entries.find((entry) => entry.path === panes.right.selectedPath);

  return (
    <div className="space-y-4 p-3 sm:p-5">
      {devicesError ? <Alert variant="error">{devicesError}</Alert> : null}
      {onlineDevices.length === 0 && !devicesError ? <Alert variant="info">{t("Nenhum dispositivo online está disponível para exploração de arquivos.")}</Alert> : null}

      <div className="grid gap-4 2xl:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        {renderPane("left", t("Dispositivo atual"))}
        <div className="flex flex-row items-center justify-center gap-3 2xl:flex-col 2xl:pt-40">
          <Button type="button" onClick={() => copySelection("left")} disabled={!leftSelected} title={t("Copiar seleção do painel esquerdo para o diretório atual do painel direito")}>
            →
          </Button>
          <Button type="button" onClick={() => copySelection("right")} disabled={!rightSelected} title={t("Copiar seleção do painel direito para o diretório atual do painel esquerdo")}>
            ←
          </Button>
          <label className="flex items-center gap-2 whitespace-nowrap text-xs text-slate-400">
            <input type="checkbox" className="h-3.5 w-3.5 accent-cyan-500" checked={overwrite} onChange={(event) => setOverwrite(event.target.checked)} />
            {t("Substituir existente")}
          </label>
        </div>
        {renderPane("right", t("Outro dispositivo"))}
      </div>

      {copyJobs.length > 0 ? (
        <Card className="p-5">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Cópias de pastas")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("A expansão recursiva, a fila e o acompanhamento agora ficam no servidor; a página pode ser fechada sem interromper a cópia.")}</p>
          </div>
          <div className="mt-5 space-y-3">
            {copyJobs.map((job) => {
              const percent = job.total_bytes > 0 ? Math.min(100, (job.transferred_bytes / job.total_bytes) * 100) : job.state === "completed" ? 100 : 0;
              const sourceDevice = deviceById.get(job.source_device_id);
              const targetDevice = deviceById.get(job.target_device_id);
              return (
                <article key={job.id} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-3 xl:flex-row xl:items-start xl:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusBadge tone={transferTone(job.state)}>{job.state}</StatusBadge>
                        <span className="text-xs text-slate-500">{job.stage}</span>
                        <span className="text-xs text-slate-500">{formatTimestamp(job.created_at)}</span>
                      </div>
                      <div className="mt-2 break-all font-mono text-xs text-slate-300">
                        {sourceDevice?.name ?? job.source_device_id}: {job.source_path}
                      </div>
                      <div className="mt-1 break-all font-mono text-xs text-slate-500">
                        → {targetDevice?.name ?? job.target_device_id}: {job.target_path}
                      </div>
                      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-400">
                        <span>{t("Arquivos")}: {job.completed_files}/{job.total_files}{job.active_files > 0 ? ` (${job.active_files} ${t("ativos")})` : ""}</span>
                        <span>{t("Pastas")}: {job.completed_directories}/{job.total_directories}</span>
                        {job.failed_files + job.failed_directories > 0 ? <span className="text-red-300">{t("Falhas")}: {job.failed_files + job.failed_directories}</span> : null}
                        {job.cancelled_files > 0 ? <span>{t("Cancelados")}: {job.cancelled_files}</span> : null}
                        {job.skipped_entries > 0 ? <span>{t("Ignorados")}: {job.skipped_entries}</span> : null}
                      </div>
                      {job.error ? <div className="mt-2 text-sm text-red-300">{job.error}</div> : null}
                    </div>
                    <div className="w-full shrink-0 xl:w-72">
                      <div className="flex justify-between text-xs text-slate-400">
                        <span>{formatBytes(job.transferred_bytes)} / {formatBytes(job.total_bytes)}</span>
                        <span>{percent.toFixed(1)}%</span>
                      </div>
                      <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
                        <div className={`h-full rounded-full transition-all ${job.state === "failed" ? "bg-red-400" : job.state === "completed" ? "bg-emerald-400" : "bg-cyan-400"}`} style={{ width: `${percent}%` }} />
                      </div>
                      {transferActive(job.state) ? (
                        <div className="mt-3 text-right">
                          <Button type="button" size="sm" variant="secondary" onClick={() => void cancelCopyJob(job)}>{t("Cancelar cópia")}</Button>
                        </div>
                      ) : null}
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        </Card>
      ) : null}

      <Card className="p-5">
        <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Transferências")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("Arraste arquivos ou pastas entre os painéis ou use as setas. Transferências entram em uma fila persistente do servidor e o histórico permanece disponível após a conclusão.")}</p>
          </div>
        </div>
        {transferError ? <div className="mt-4"><Alert variant="error">{transferError}</Alert></div> : null}
        {transfers.length === 0 ? (
          <p className="mt-5 text-sm text-slate-400">{t("Nenhuma transferência registrada.")}</p>
        ) : (
          <div className="mt-5 space-y-3">
            {transfers.map((transfer) => {
              const percent = transfer.size_bytes > 0 ? Math.min(100, (transfer.transferred_bytes / transfer.size_bytes) * 100) : transfer.state === "completed" ? 100 : 0;
              const sourceDevice = deviceById.get(transfer.source_device_id);
              const targetDevice = deviceById.get(transfer.target_device_id);
              return (
                <article key={transfer.id} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusBadge tone={transferTone(transfer.state)}>{transfer.state}</StatusBadge>
                        <span className="text-xs text-slate-500">{transfer.stage}</span>
                        <span className="text-xs text-slate-500">{formatTimestamp(transfer.created_at)}</span>
                      </div>
                      <div className="mt-2 break-all font-mono text-xs text-slate-300">
                        {sourceDevice?.name ?? transfer.source_device_id}: {transfer.source_path}
                      </div>
                      <div className="mt-1 break-all font-mono text-xs text-slate-500">
                        → {targetDevice?.name ?? transfer.target_device_id}: {transfer.target_path}
                      </div>
                      {transfer.error ? <div className="mt-2 text-sm text-red-300">{transfer.error}</div> : null}
                    </div>
                    <div className="w-full shrink-0 lg:w-64">
                      <div className="flex justify-between text-xs text-slate-400">
                        <span>{formatBytes(transfer.transferred_bytes)} / {formatBytes(transfer.size_bytes)}</span>
                        <span>{percent.toFixed(1)}%</span>
                      </div>
                      <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
                        <div className={`h-full rounded-full transition-all ${transfer.state === "failed" ? "bg-red-400" : transfer.state === "completed" ? "bg-emerald-400" : "bg-cyan-400"}`} style={{ width: `${percent}%` }} />
                      </div>
                      {transferActive(transfer.state) ? (
                        <div className="mt-3 text-right">
                          <Button type="button" size="sm" variant="secondary" onClick={() => void cancelTransfer(transfer)}>{t("Cancelar")}</Button>
                        </div>
                      ) : null}
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </Card>

      {fileOperationDialog?.type === "mkdir" ? (
        <PromptDialog
          title={t("Nova pasta")}
          label={t("Nome ou caminho da nova pasta")}
          initialValue={fileOperationDialog.initialValue}
          confirmLabel={t("Criar pasta")}
          validate={(value) => (value.trim() ? "" : t("Informe um nome ou caminho válido."))}
          onSubmit={(value) => submitFileOperationDialog(value)}
          onCancel={() => setFileOperationDialog(null)}
        />
      ) : null}
      {fileOperationDialog?.type === "rename" ? (
        <PromptDialog
          title={t("Renomear")}
          label={t("Novo nome ou caminho completo")}
          initialValue={fileOperationDialog.initialValue}
          confirmLabel={t("Renomear")}
          validate={(value) => (value.trim() ? "" : t("Informe um nome ou caminho válido."))}
          onSubmit={(value) => submitFileOperationDialog(value)}
          onCancel={() => setFileOperationDialog(null)}
        />
      ) : null}
      {fileOperationDialog?.type === "delete" ? (
        <ConfirmDialog
          title={t("Excluir arquivo ou pasta")}
          description={t("Excluir permanentemente {target} {path}? Esta operação não é recursiva e não pode ser desfeita.", { target: fileOperationDialog.targetType, path: fileOperationDialog.selectedPath })}
          confirmLabel={t("Excluir")}
          destructive
          onConfirm={() => submitFileOperationDialog()}
          onCancel={() => setFileOperationDialog(null)}
        />
      ) : null}
    </div>
  );
}
