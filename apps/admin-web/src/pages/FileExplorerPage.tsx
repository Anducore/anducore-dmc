import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from "react";
import { ApiError, api, downloadDeviceFile, saveBlobDownload, uploadDeviceFile } from "../lib/api";
import { applyFileSelectionClick, emptyFileSelection, type FileSelectionState } from "../lib/file-selection";
import { formatBytes, formatTimestamp } from "../lib/format";
import { defaultPathForOS, fileNameOfPath, isSameOrDescendantRemotePath, joinRemotePath, normalizeRemotePath, osTypeForRemotePath, remoteParentPath, remotePathChain, resolveRemotePath, sameRemotePath } from "../lib/remote-paths";
import { usePreferences } from "../lib/preferences";
import { versionAtLeast } from "../components/RemoteOperations";
import type {
  Device,
  DeviceDetailResponse,
  DeviceFileAccessGrant,
  DeviceFileAccessGrantAccess,
  DeviceFileAccessGrantRole,
  DeviceFileAccessGrantsResponse,
  DeviceFileEntry,
  DeviceFileListResponse,
  DeviceFileOperationResponse,
  DeviceFilePolicyMode,
  DiskScan,
  DiskScanResponse,
  DeviceFilePolicyResponse,
  DevicesResponse,
  FileCopyJob,
  FileCopyJobResponse,
  FileCopyJobsResponse,
  FileDeleteJob,
  FileDeleteJobResponse,
  FileDeleteJobsResponse,
  FileTransfer,
  FileTransferResponse,
  FileTransfersResponse,
} from "../types";
import { Alert, Button, Card, ConfirmDialog, DataTable, EmptyState, Panel, PromptDialog, StatusBadge, TableHead, TableRow, Td, Th } from "../components/ui";
import { DiskUsagePanel } from "../components/DiskUsagePanel";

type PaneSide = "left" | "right";

interface SelectedPaneEntry {
  path: string;
  name: string;
  isDir: boolean;
}

interface PaneState {
  deviceId: string;
  path: string;
  pathInput: string;
  parentPath?: string;
  entries: DeviceFileEntry[];
  selectedEntry?: SelectedPaneEntry;
  fileSelection: FileSelectionState;
  loading: boolean;
  operating: boolean;
  error: string;
  truncated: boolean;
}

interface DraggedEntryItem {
  path: string;
  name: string;
  isDir: boolean;
}

interface DraggedEntry extends DraggedEntryItem {
  sourceSide: PaneSide;
  entries?: DraggedEntryItem[];
}

interface BrowserTransferItem {
  id: string;
  direction: "download" | "upload";
  deviceId: string;
  deviceName: string;
  remotePath: string;
  fileName: string;
  sizeBytes: number;
  transferredBytes: number;
  state: "running" | "completed" | "failed" | "cancelled";
  cancelRequested: boolean;
  error?: string;
  createdAt: number;
}

type FileOperationDialogState =
  | { type: "mkdir"; side: PaneSide; initialValue: string }
  | { type: "rename"; side: PaneSide; initialValue: string; selectedPath: string }
  | { type: "delete"; side: PaneSide; selectedPath: string; selectedName: string; targetType: string; recursive: boolean }
  | { type: "delete-batch"; side: PaneSide; selectedPaths: string[]; selectedNames: string[] };

const emptyPane: PaneState = {
  deviceId: "",
  path: "",
  pathInput: "",
  entries: [],
  fileSelection: emptyFileSelection,
  loading: false,
  operating: false,
  error: "",
  truncated: false,
};

const dmcFileDragType = "application/x-dmc-file-entry";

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

function newBrowserTransferID() {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `browser-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function fileOperationCompatible(device?: Device) {
  return Boolean(device && versionAtLeast(device.agent_version, 0, 1, 39));
}

function recursiveFileDeleteCompatible(device?: Device) {
  return Boolean(device && versionAtLeast(device.agent_version, 0, 2, 4));
}

function diskScanCompatible(device?: Device) {
  return Boolean(device && versionAtLeast(device.agent_version, 0, 2, 6));
}

function selectedFileEntries(pane: PaneState): SelectedPaneEntry[] {
  const entriesByPath = new Map<string, SelectedPaneEntry>(
    pane.entries
      .filter((entry) => !entry.is_dir)
      .map((entry) => [entry.path, { path: entry.path, name: entry.name, isDir: false }]),
  );
  return pane.fileSelection.paths.flatMap((path) => {
    const entry = entriesByPath.get(path);
    return entry ? [entry] : [];
  });
}

function draggedEntryFromEvent(event: DragEvent): DraggedEntry | null {
  const raw = event.dataTransfer.getData(dmcFileDragType);
  if (!raw) {
    return null;
  }
  try {
    const parsed = JSON.parse(raw) as DraggedEntry;
    if ((parsed.sourceSide === "left" || parsed.sourceSide === "right") && parsed.path && parsed.name) {
      const entries = Array.isArray(parsed.entries)
        ? parsed.entries.filter((entry) => entry && entry.path && entry.name).map((entry) => ({ path: entry.path, name: entry.name, isDir: Boolean(entry.isDir) }))
        : undefined;
      return { ...parsed, isDir: Boolean(parsed.isDir), entries };
    }
  } catch {
    return null;
  }
  return null;
}

function hasInternalFileDrag(event: DragEvent) {
  return event.dataTransfer.types.includes(dmcFileDragType);
}

function allowInternalDrop(event: DragEvent) {
  if (hasInternalFileDrag(event)) {
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
  }
}

interface FolderTreeNodeState {
  path: string;
  children: DeviceFileEntry[];
  expanded: boolean;
  loaded: boolean;
  loading: boolean;
  error: string;
}

interface FolderTreeProps {
  side: PaneSide;
  device: Device;
  currentPath: string;
  currentEntries: DeviceFileEntry[];
  currentListingReady: boolean;
  refreshToken: number;
  onNavigate: (path: string, selection?: SelectedPaneEntry) => void;
  onSelectDirectory: (selection: SelectedPaneEntry) => void;
  onDropToDirectory: (targetPath: string, event: DragEvent) => void;
}

function FolderTree({ side, device, currentPath, currentEntries, currentListingReady, refreshToken, onNavigate, onSelectDirectory, onDropToDirectory }: FolderTreeProps) {
  const { t } = usePreferences();
  const rootPath = defaultPathForOS(device.os_type);
  const [nodes, setNodes] = useState<Record<string, FolderTreeNodeState>>({});
  const nodesRef = useRef(nodes);
  const loadingKeysRef = useRef(new Set<string>());
  const currentPathRef = useRef(currentPath);
  currentPathRef.current = currentPath;

  useEffect(() => {
    nodesRef.current = nodes;
  }, [nodes]);

  useEffect(() => {
    if (!currentListingReady || !currentPath) {
      return;
    }
    const key = normalizeRemotePath(currentPath, device.os_type);
    const directories = currentEntries.filter((entry) => entry.is_dir);
    setNodes((current) => {
      const previous = current[key];
      return {
        ...current,
        [key]: {
          path: currentPath,
          children: directories,
          expanded: previous?.expanded ?? true,
          loaded: true,
          loading: false,
          error: "",
        },
      };
    });
  }, [currentEntries, currentListingReady, currentPath, device.os_type]);

  const loadFolder = useCallback(async (path: string, force = false) => {
    const key = normalizeRemotePath(path, device.os_type);
    if (loadingKeysRef.current.has(key)) {
      return;
    }
    if (!force && nodesRef.current[key]?.loaded) {
      return;
    }
    loadingKeysRef.current.add(key);
    setNodes((current) => {
      const previous = current[key];
      return {
        ...current,
        [key]: {
          path,
          children: previous?.children ?? [],
          expanded: previous?.expanded ?? false,
          loaded: false,
          loading: true,
          error: "",
        },
      };
    });
    try {
      const result = await api<DeviceFileListResponse>(`/devices/${encodeURIComponent(device.id)}/files?path=${encodeURIComponent(path)}`);
      if (result.state !== "ok") {
        throw new Error(result.error || t("O agente não conseguiu listar o diretório."));
      }
      const directories = result.entries.filter((entry) => entry.is_dir);
      setNodes((current) => {
        const previous = current[key];
        return {
          ...current,
          [key]: {
            path: result.path || path,
            children: directories,
            expanded: previous?.expanded ?? false,
            loaded: true,
            loading: false,
            error: "",
          },
        };
      });
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : t("Não foi possível carregar as subpastas.");
      setNodes((current) => {
        const previous = current[key];
        return {
          ...current,
          [key]: {
            path,
            children: previous?.children ?? [],
            expanded: previous?.expanded ?? false,
            loaded: false,
            loading: false,
            error: message,
          },
        };
      });
    } finally {
      loadingKeysRef.current.delete(key);
    }
  }, [device.id, device.os_type, t]);

  useEffect(() => {
    if (refreshToken === 0) {
      return;
    }
    let cancelled = false;
    const refreshCurrentPath = currentPathRef.current;
    const paths = Object.values(nodesRef.current)
      .filter((node) => node.loaded && !sameRemotePath(node.path, refreshCurrentPath, device.os_type))
      .map((node) => node.path);
    if (!paths.some((path) => sameRemotePath(path, rootPath, device.os_type)) && !sameRemotePath(refreshCurrentPath, rootPath, device.os_type)) {
      paths.push(rootPath);
    }
    async function refreshLoadedFolders() {
      for (const path of Array.from(new Set(paths))) {
        if (cancelled) {
          return;
        }
        await loadFolder(path, true);
      }
    }
    void refreshLoadedFolders();
    return () => {
      cancelled = true;
    };
  }, [refreshToken, rootPath, device.os_type, loadFolder]);

  useEffect(() => {
    const chain = remotePathChain(currentPath || rootPath, device.os_type);
    if (chain.length === 0) {
      return;
    }
    setNodes((current) => {
      const next = { ...current };
      for (const path of chain) {
        const key = normalizeRemotePath(path, device.os_type);
        const previous = next[key];
        next[key] = {
          path,
          children: previous?.children ?? [],
          expanded: true,
          loaded: previous?.loaded ?? false,
          loading: previous?.loading ?? false,
          error: previous?.error ?? "",
        };
      }
      return next;
    });
    let cancelled = false;
    async function loadChain() {
      for (const path of chain) {
        if (cancelled) {
          return;
        }
        if (!sameRemotePath(path, currentPath, device.os_type)) {
          await loadFolder(path);
        }
      }
    }
    void loadChain();
    return () => {
      cancelled = true;
    };
  }, [currentPath, rootPath, device.os_type, loadFolder]);

  function toggleFolder(path: string) {
    const key = normalizeRemotePath(path, device.os_type);
    const expanded = !(nodesRef.current[key]?.expanded ?? false);
    setNodes((current) => {
      const previous = current[key];
      return {
        ...current,
        [key]: {
          path,
          children: previous?.children ?? [],
          expanded,
          loaded: previous?.loaded ?? false,
          loading: previous?.loading ?? false,
          error: previous?.error ?? "",
        },
      };
    });
    if (expanded) {
      void loadFolder(path);
    }
  }

  function renderFolder(path: string, depth: number, ancestors: Set<string>, rootPaths: string[]) {
    const key = normalizeRemotePath(path, device.os_type);
    if (ancestors.has(key)) {
      return (
        <div key={`${key}-cycle`} className="px-2 py-1 text-[11px] text-slate-500" style={{ paddingLeft: `${0.5 + depth * 0.75}rem` }}>
          {t("Referência circular ignorada.")}
        </div>
      );
    }
    const node = nodes[key];
    const children = node?.children ?? [];
    const expanded = node?.expanded ?? false;
    const loading = node?.loading ?? false;
    const isRoot = rootPaths.some((treeRoot) => sameRemotePath(path, treeRoot, device.os_type));
    const isCurrent = currentPath ? sameRemotePath(currentPath, path, device.os_type) : false;
    const canExpand = loading || !node?.loaded || children.length > 0;
    const nextAncestors = new Set(ancestors);
    nextAncestors.add(key);
    const displayName = isRoot ? path : fileNameOfPath(path);
    const selection: SelectedPaneEntry = { path, name: displayName, isDir: true };
    return (
      <div key={key} className="min-w-0">
        <div className="flex min-w-0 items-center gap-1" style={{ paddingLeft: `${depth * 0.75}rem` }}>
          {canExpand ? (
            <button
              type="button"
              className="flex h-6 w-5 shrink-0 items-center justify-center rounded text-slate-500 transition hover:bg-slate-800 hover:text-slate-200"
              aria-label={expanded ? t("Recolher pasta {path}", { path: path }) : t("Expandir pasta {path}", { path: path })}
              aria-expanded={expanded}
              onClick={() => toggleFolder(path)}
            >
              {loading ? "…" : expanded ? "▾" : "▸"}
            </button>
          ) : <span className="h-6 w-5 shrink-0" aria-hidden="true" />}
          <button
            type="button"
            title={path}
            draggable={!isRoot}
            className={`flex min-w-0 flex-1 items-center gap-2 rounded px-2 py-1.5 text-left text-xs transition ${isCurrent ? "bg-cyan-500/10 text-cyan-200" : "text-cyan-100/90 hover:bg-slate-800/70"}`}
            onClick={() => {
              if (!isRoot) {
                onSelectDirectory(selection);
              }
              onNavigate(path, isRoot ? undefined : selection);
            }}
            onDragStart={isRoot ? undefined : (event) => {
              onSelectDirectory(selection);
              event.dataTransfer.setData(dmcFileDragType, JSON.stringify({ sourceSide: side, path, name: displayName, isDir: true }));
              event.dataTransfer.effectAllowed = "copy";
            }}
            onDragOver={allowInternalDrop}
            onDrop={(event) => onDropToDirectory(path, event)}
          >
            <span aria-hidden="true" className="shrink-0 text-cyan-300">▣</span>
            <span className="truncate">{isRoot ? t("Raiz ({path})", { path: displayName }) : displayName}</span>
          </button>
        </div>
        {expanded && node?.error ? <div className="px-2 py-1 text-[11px] text-red-300" style={{ paddingLeft: `${1.75 + depth * 0.75}rem` }}>{node.error}</div> : null}
        {expanded && depth < 32 ? children.map((child) => renderFolder(child.path, depth + 1, nextAncestors, rootPaths)) : null}
        {expanded && depth >= 32 ? <div className="px-2 py-1 text-[11px] text-slate-500">{t("Profundidade máxima da árvore atingida.")}</div> : null}
      </div>
    );
  }

  const currentChain = remotePathChain(currentPath || rootPath, device.os_type);
  const currentRoot = currentChain[0] ?? rootPath;
  const treeRoots = sameRemotePath(currentRoot, rootPath, device.os_type) ? [rootPath] : [rootPath, currentRoot];
  const rootNode = nodes[normalizeRemotePath(rootPath, device.os_type)];

  return (
    <div className="min-w-0">
      {treeRoots.map((treeRoot) => renderFolder(treeRoot, 0, new Set(), treeRoots))}
      {rootNode?.loaded && rootNode.children.length === 0 ? (
        <p className="px-2 py-3 text-xs text-slate-500">{t("Sem subpastas neste diretório.")}</p>
      ) : null}
    </div>
  );
}

interface FileAccessGrantDraft {
  role: DeviceFileAccessGrantRole;
  access: DeviceFileAccessGrantAccess;
  rootsText: string;
}

interface FilePolicyEditorDraft {
  readMode: DeviceFilePolicyMode;
  readRootsText: string;
  writeMode: DeviceFilePolicyMode;
  writeRootsText: string;
}

function filePolicyRootsFromText(value: string) {
  return value.split(/\r?\n/).map((line) => line.trim()).filter((line) => line !== "");
}

function DeviceFilePolicyEditor({ device, onClose }: { device: Device; onClose: () => void }) {
  const { t } = usePreferences();
  const [draft, setDraft] = useState<FilePolicyEditorDraft>({ readMode: "unrestricted", readRootsText: "", writeMode: "unrestricted", writeRootsText: "" });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [resetting, setResetting] = useState(false);
  const [confirmingReset, setConfirmingReset] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [grants, setGrants] = useState<DeviceFileAccessGrant[]>([]);
  const [grantDraft, setGrantDraft] = useState<FileAccessGrantDraft>({ role: "operator", access: "read", rootsText: "" });
  const [grantBusy, setGrantBusy] = useState(false);
  const [confirmingGrantDelete, setConfirmingGrantDelete] = useState<DeviceFileAccessGrant | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function loadPolicy() {
      setLoading(true);
      setError("");
      try {
        const devicePath = `/devices/${encodeURIComponent(device.id)}`;
        const [response, grantsResponse] = await Promise.all([
          api<DeviceFilePolicyResponse>(`${devicePath}/file-policy`),
          api<DeviceFileAccessGrantsResponse>(`${devicePath}/file-access-grants`),
        ]);
        if (cancelled) {
          return;
        }
        setDraft({
          readMode: response.policy.read.mode,
          readRootsText: response.policy.read.roots.join("\n"),
          writeMode: response.policy.write.mode,
          writeRootsText: response.policy.write.roots.join("\n"),
        });
        setGrants(grantsResponse.grants);
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar a política de arquivos."));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }
    void loadPolicy();
    return () => {
      cancelled = true;
    };
  }, [device.id, t]);

  function updateDraft(patch: Partial<FilePolicyEditorDraft>) {
    setNotice("");
    setError("");
    setDraft((current) => ({ ...current, ...patch }));
  }

  function policyBody() {
    return {
      read: {
        mode: draft.readMode,
        roots: draft.readMode === "unrestricted" ? [] : filePolicyRootsFromText(draft.readRootsText),
      },
      write: {
        mode: draft.writeMode,
        roots: draft.writeMode === "unrestricted" ? [] : filePolicyRootsFromText(draft.writeRootsText),
      },
    };
  }

  async function savePolicy() {
    setSaving(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceFilePolicyResponse>(`/devices/${encodeURIComponent(device.id)}/file-policy`, { method: "PUT", body: policyBody() });
      setDraft({
        readMode: response.policy.read.mode,
        readRootsText: response.policy.read.roots.join("\n"),
        writeMode: response.policy.write.mode,
        writeRootsText: response.policy.write.roots.join("\n"),
      });
      setNotice(t("Política de arquivos salva."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível salvar a política de arquivos."));
    } finally {
      setSaving(false);
    }
  }

  async function resetPolicy() {
    setConfirmingReset(false);
    setResetting(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceFilePolicyResponse>(`/devices/${encodeURIComponent(device.id)}/file-policy`, { method: "DELETE" });
      setDraft({
        readMode: response.policy.read.mode,
        readRootsText: response.policy.read.roots.join("\n"),
        writeMode: response.policy.write.mode,
        writeRootsText: response.policy.write.roots.join("\n"),
      });
      setNotice(t("Restrições removidas; o dispositivo voltou ao acesso irrestrito."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível redefinir a política de arquivos."));
    } finally {
      setResetting(false);
    }
  }

  function updateGrantDraft(patch: Partial<FileAccessGrantDraft>) {
    setNotice("");
    setError("");
    setGrantDraft((current) => {
      const next = { ...current, ...patch };
      if (next.role === "viewer" && next.access === "write") {
        next.access = "read";
      }
      return next;
    });
  }

  async function createGrant() {
    setGrantBusy(true);
    setError("");
    setNotice("");
    try {
      const response = await api<{ grant: DeviceFileAccessGrant }>(`/devices/${encodeURIComponent(device.id)}/file-access-grants`, {
        method: "POST",
        body: {
          role: grantDraft.role,
          access: grantDraft.access,
          roots: filePolicyRootsFromText(grantDraft.rootsText),
        },
      });
      setGrants((current) => [...current, response.grant]);
      setGrantDraft({ role: grantDraft.role, access: grantDraft.access, rootsText: "" });
      setNotice(t("Concessão de acesso criada."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível criar a concessão de acesso."));
    } finally {
      setGrantBusy(false);
    }
  }

  async function deleteGrant(grant: DeviceFileAccessGrant) {
    setConfirmingGrantDelete(null);
    setGrantBusy(true);
    setError("");
    setNotice("");
    try {
      await api(`/file-access-grants/${encodeURIComponent(grant.id)}`, { method: "DELETE" });
      setGrants((current) => current.filter((item) => item.id !== grant.id));
      setNotice(t("Concessão de acesso removida."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível remover a concessão de acesso."));
    } finally {
      setGrantBusy(false);
    }
  }

  function renderRuleEditor(kind: "read" | "write") {
    const mode = kind === "read" ? draft.readMode : draft.writeMode;
    const rootsText = kind === "read" ? draft.readRootsText : draft.writeRootsText;
    const title = kind === "read" ? t("Leitura e download") : t("Escrita, upload e exclusão");
    const hint = mode === "allowlist"
      ? t("Somente caminhos dentro das raízes abaixo serão permitidos. Uma lista vazia bloqueia todo o acesso deste tipo.")
      : mode === "denylist"
        ? t("Caminhos dentro das raízes abaixo serão bloqueados; os demais permanecem permitidos.")
        : t("Sem restrição de diretórios para este tipo de acesso.");
    return (
      <div className="rounded-lg border border-slate-800 bg-slate-950/50 p-3">
        <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_15rem]">
          <div>
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-300">{title}</h3>
            <p className="mt-1 text-xs leading-5 text-slate-500">{hint}</p>
          </div>
          <label className="block">
            <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Modo")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
              value={mode}
              disabled={loading || saving || resetting}
              onChange={(event) => updateDraft(kind === "read" ? { readMode: event.target.value as DeviceFilePolicyMode } : { writeMode: event.target.value as DeviceFilePolicyMode })}
            >
              <option value="unrestricted">{t("Irrestrito")}</option>
              <option value="allowlist">{t("Permitir somente raízes")}</option>
              <option value="denylist">{t("Bloquear raízes")}</option>
            </select>
          </label>
        </div>
        <label className="mt-3 block">
          <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Raízes de diretório, uma por linha")}</span>
          <textarea
            className="min-h-24 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
            value={rootsText}
            disabled={loading || saving || resetting || mode === "unrestricted"}
            placeholder={device.os_type?.toLowerCase() === "linux" ? "/home/usuario\n/var/backups" : "C:\\Users\\Public\nD:\\Dados"}
            spellCheck={false}
            onChange={(event) => updateDraft(kind === "read" ? { readRootsText: event.target.value } : { writeRootsText: event.target.value })}
          />
        </label>
      </div>
    );
  }

  function renderGrantManager() {
    return (
      <div className="rounded-lg border border-slate-800 bg-slate-950/50 p-3">
        <div className="flex flex-col gap-2 lg:flex-row lg:items-start lg:justify-between">
          <div>
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-300">{t("Concessões por papel")}</h3>
            <p className="mt-1 max-w-3xl text-xs leading-5 text-slate-500">
              {t("Administradores sempre têm acesso. Estas concessões são a política base por papel: operator e viewer só as usam quando não houver exceção individual ou de grupo para o usuário; escrita também concede leitura. Raízes vazias significam o dispositivo inteiro.")}
            </p>
          </div>
          <Button type="button" size="sm" onClick={() => void createGrant()} disabled={loading || saving || resetting || grantBusy} loading={grantBusy}>{t("Adicionar concessão")}</Button>
        </div>
        <div className="mt-3 grid gap-3 xl:grid-cols-[10rem_10rem_minmax(0,1fr)]">
          <label className="block">
            <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Papel")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
              value={grantDraft.role}
              disabled={loading || saving || resetting || grantBusy}
              onChange={(event) => updateGrantDraft({ role: event.target.value as DeviceFileAccessGrantRole })}
            >
              <option value="operator">operator</option>
              <option value="viewer">viewer</option>
            </select>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Acesso")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
              value={grantDraft.access}
              disabled={loading || saving || resetting || grantBusy}
              onChange={(event) => updateGrantDraft({ access: event.target.value as DeviceFileAccessGrantAccess })}
            >
              <option value="read">{t("Leitura")}</option>
              <option value="write" disabled={grantDraft.role === "viewer"}>{t("Escrita")}</option>
            </select>
          </label>
          <label className="block">
            <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Raízes permitidas, uma por linha; vazio = dispositivo inteiro")}</span>
            <textarea
              className="min-h-20 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
              value={grantDraft.rootsText}
              disabled={loading || saving || resetting || grantBusy}
              placeholder={device.os_type?.toLowerCase() === "linux" ? "/home/usuario" : "C:\Users\Public"}
              spellCheck={false}
              onChange={(event) => updateGrantDraft({ rootsText: event.target.value })}
            />
          </label>
        </div>
        <div className="mt-3 space-y-2">
          {grants.length === 0 ? <p className="text-xs text-slate-500">{t("Nenhuma concessão base configurada; operator e viewer não terão acesso ao módulo de arquivos deste dispositivo a menos que recebam uma exceção por grupo ou dispositivo individual.")}</p> : null}
          {grants.map((grant) => (
            <div key={grant.id} className="flex flex-col gap-2 rounded-md border border-slate-800 bg-slate-900/60 px-3 py-2 sm:flex-row sm:items-center sm:justify-between">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-xs">
                  <span className="rounded bg-cyan-500/15 px-2 py-0.5 font-medium text-cyan-200">{grant.role}</span>
                  <span className="rounded bg-slate-800 px-2 py-0.5 font-medium text-slate-200">{grant.access === "write" ? t("Escrita + leitura") : t("Leitura")}</span>
                </div>
                <p className="mt-1 whitespace-pre-line break-all font-mono text-[11px] text-slate-400">{grant.roots.length === 0 ? t("Dispositivo inteiro") : grant.roots.join("\n")}</p>
              </div>
              <Button type="button" size="sm" variant="danger" onClick={() => setConfirmingGrantDelete(grant)} disabled={grantBusy}>{t("Remover")}</Button>
            </div>
          ))}
        </div>
      </div>
    );
  }

  return (
    <section className="rounded-lg border border-cyan-500/25 bg-cyan-500/5 p-3">
      <div className="flex flex-col gap-2 sm:flex-row sm:items-start sm:justify-between">
        <div>
          <h3 className="text-sm font-semibold text-slate-100">{t("Política de diretórios do dispositivo")}</h3>
          <p className="mt-1 text-xs leading-5 text-slate-400">
            {t("Restrinja listagem/download e operações de escrita por dispositivo. As regras são aplicadas pelo servidor antes de enviar qualquer operação ao agente.")}
          </p>
        </div>
        <Button type="button" size="sm" variant="secondary" onClick={onClose}>{t("Fechar")}</Button>
      </div>
      {loading ? <p className="mt-3 text-xs text-slate-400">{t("Carregando política...")}</p> : null}
      {error ? <div className="mt-3"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mt-3"><Alert variant="success">{notice}</Alert></div> : null}
      <div className="mt-3">
        {renderGrantManager()}
      </div>
      <div className="mt-3 grid gap-3 xl:grid-cols-2">
        {renderRuleEditor("read")}
        {renderRuleEditor("write")}
      </div>
      <div className="mt-3 flex flex-col-reverse gap-2 sm:flex-row sm:justify-end">
        <Button type="button" variant="secondary" size="sm" onClick={() => setConfirmingReset(true)} disabled={loading || saving || resetting} loading={resetting}>{t("Remover restrições")}</Button>
        <Button type="button" size="sm" onClick={() => void savePolicy()} disabled={loading || saving || resetting} loading={saving}>{t("Salvar política")}</Button>
      </div>
      {confirmingReset ? (
        <ConfirmDialog
          title={t("Remover restrições de diretórios?")}
          description={t("O dispositivo voltará a permitir leitura e escrita irrestritas pelo módulo de arquivos. A alteração será auditada.")}
          confirmLabel={t("Remover restrições")}
          destructive
          busy={resetting}
          onConfirm={() => void resetPolicy()}
          onCancel={() => setConfirmingReset(false)}
        />
      ) : null}
      {confirmingGrantDelete ? (
        <ConfirmDialog
          title={t("Remover concessão de acesso?")}
          description={t("O papel {role} perderá esta concessão de {access} neste dispositivo. A alteração será auditada.", { role: confirmingGrantDelete.role, access: confirmingGrantDelete.access })}
          confirmLabel={t("Remover concessão")}
          destructive
          busy={grantBusy}
          onConfirm={() => void deleteGrant(confirmingGrantDelete)}
          onCancel={() => setConfirmingGrantDelete(null)}
        />
      ) : null}
    </section>
  );
}

export default function FileExplorerPage({ initialDeviceId, canManageFileAccess = false }: { initialDeviceId?: string; canManageFileAccess?: boolean }) {
  const { t } = usePreferences();
  const [devices, setDevices] = useState<Device[]>([]);
  const [devicesError, setDevicesError] = useState("");
  const [panes, setPanes] = useState<Record<PaneSide, PaneState>>({ left: emptyPane, right: emptyPane });
  const [refreshTokens, setRefreshTokens] = useState<Record<PaneSide, number>>({ left: 0, right: 0 });
  const [treeRefreshTokens, setTreeRefreshTokens] = useState<Record<PaneSide, number>>({ left: 0, right: 0 });
  const [transfers, setTransfers] = useState<FileTransfer[]>([]);
  const [copyJobs, setCopyJobs] = useState<FileCopyJob[]>([]);
  const [deleteJobs, setDeleteJobs] = useState<FileDeleteJob[]>([]);
  const [transferError, setTransferError] = useState("");
  const [collisionStrategy, setCollisionStrategy] = useState<"fail" | "overwrite" | "rename">("fail");
  const [incompatibleNameStrategy, setIncompatibleNameStrategy] = useState<"skip" | "rename">("skip");
  const overwrite = collisionStrategy === "overwrite";
  const [fileOperationDialog, setFileOperationDialog] = useState<FileOperationDialogState | null>(null);
  const [browserTransfers, setBrowserTransfers] = useState<BrowserTransferItem[]>([]);
  const [diskScanSession, setDiskScanSession] = useState<{ device: Device; scan: DiskScan; requestedPath: string } | null>(null);
  const [policyEditorOpen, setPolicyEditorOpen] = useState<Record<PaneSide, boolean>>({ left: false, right: false });
  const [driveOptionsByDevice, setDriveOptionsByDevice] = useState<Record<string, string[]>>({});
  const driveFetchRef = useRef(new Set<string>());
  const initializedRef = useRef(false);
  const panesRef = useRef(panes);
  const deleteJobStatesRef = useRef(new Map<string, string>());
  const browserTransferCancelsRef = useRef(new Map<string, () => void>());
  const uploadInputRef = useRef<HTMLInputElement | null>(null);
  const uploadSideRef = useRef<PaneSide>("left");

  const deviceById = useMemo(() => new Map(devices.map((device) => [device.id, device])), [devices]);
  const onlineDevices = useMemo(() => devices.filter((device) => device.status === "online"), [devices]);
  const visibleTransfers = useMemo(() => initialDeviceId
    ? transfers.filter((transfer) => transfer.source_device_id === initialDeviceId || transfer.target_device_id === initialDeviceId)
    : transfers, [transfers, initialDeviceId]);
  const visibleCopyJobs = useMemo(() => initialDeviceId
    ? copyJobs.filter((job) => job.source_device_id === initialDeviceId || job.target_device_id === initialDeviceId)
    : copyJobs, [copyJobs, initialDeviceId]);
  const visibleDeleteJobs = useMemo(() => initialDeviceId
    ? deleteJobs.filter((job) => job.device_id === initialDeviceId)
    : deleteJobs, [deleteJobs, initialDeviceId]);

  const updatePane = useCallback((side: PaneSide, patch: Partial<PaneState>) => {
    setPanes((current) => ({ ...current, [side]: { ...current[side], ...patch } }));
  }, []);

  const loadPane = useCallback(async (side: PaneSide, deviceId: string, path: string, selection?: SelectedPaneEntry) => {
    if (!deviceId || !path) {
      return;
    }
    updatePane(side, { loading: true, error: "" });
    try {
      const result = await api<DeviceFileListResponse>(`/devices/${encodeURIComponent(deviceId)}/files?path=${encodeURIComponent(path)}`);
      if (result.state !== "ok") {
        updatePane(side, { loading: false, error: result.error || t("O agente não conseguiu listar o diretório."), entries: [], selectedEntry: undefined, fileSelection: emptyFileSelection });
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
        selectedEntry: selection && sameRemotePath(selection.path, result.path, osTypeForRemotePath(result.path)) ? selection : undefined,
        fileSelection: emptyFileSelection,
      });
    } catch (cause) {
      updatePane(side, {
        loading: false,
        error: cause instanceof Error ? cause.message : t("Não foi possível listar os arquivos."),
        entries: [],
        selectedEntry: undefined,
        fileSelection: emptyFileSelection,
      });
    }
  }, [t, updatePane]);

  const ensureDriveOptions = useCallback((deviceId: string, osType?: string) => {
    if (!deviceId || osType?.toLowerCase() === "linux" || driveFetchRef.current.has(deviceId)) {
      return;
    }
    driveFetchRef.current.add(deviceId);
    void api<DeviceDetailResponse>(`/devices/${encodeURIComponent(deviceId)}`).then((response) => {
      const letters = new Set<string>();
      for (const disk of response.inventory?.disks ?? []) {
        const match = /^([A-Za-z]):[\\/]?$/.exec((disk.mountPoint ?? "").trim());
        if (match) {
          letters.add(`${match[1].toUpperCase()}:\\`);
        }
      }
      if (letters.size > 0) {
        setDriveOptionsByDevice((current) => ({ ...current, [deviceId]: [...letters].sort() }));
      }
    }).catch(() => undefined);
  }, []);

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
            ensureDriveOptions(initial.id, initial.os_type);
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
  }, [initialDeviceId, loadPane, ensureDriveOptions, t]);

  useEffect(() => {
    panesRef.current = panes;
  }, [panes]);

  useEffect(() => {
    const cancels = browserTransferCancelsRef.current;
    return () => {
      for (const cancel of cancels.values()) {
        cancel();
      }
      cancels.clear();
    };
  }, []);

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

  useEffect(() => {
    let cancelled = false;
    const previousStates = deleteJobStatesRef.current;
    async function pollDeleteJobs() {
      try {
        const response = await api<FileDeleteJobsResponse>("/file-delete-jobs");
        if (cancelled) {
          return;
        }
        const ordered = [...response.delete_jobs].sort((a, b) => b.created_at - a.created_at);
        let shouldRefresh = false;
        const panesToLeaveDeletedPath = new Map<PaneSide, string>();
        for (const job of ordered) {
          const previousState = previousStates.get(job.id);
          if (previousState && transferActive(previousState) && !transferActive(job.state)) {
            shouldRefresh = true;
            const jobOS = osTypeForRemotePath(job.path);
            for (const side of ["left", "right"] as const) {
              const pane = panesRef.current[side];
              if (pane.deviceId === job.device_id && pane.path && isSameOrDescendantRemotePath(pane.path, job.path, jobOS)) {
                panesToLeaveDeletedPath.set(side, remoteParentPath(job.path, jobOS) || defaultPathForOS(jobOS));
              }
            }
          }
          previousStates.set(job.id, job.state);
        }
        setDeleteJobs(ordered);
        if (shouldRefresh) {
          setRefreshTokens((current) => ({
            left: current.left + (panesToLeaveDeletedPath.has("left") ? 0 : 1),
            right: current.right + (panesToLeaveDeletedPath.has("right") ? 0 : 1),
          }));
          setTreeRefreshTokens((current) => ({ left: current.left + 1, right: current.right + 1 }));
          for (const [side, path] of panesToLeaveDeletedPath) {
            const pane = panesRef.current[side];
            if (pane.deviceId) {
              void loadPane(side, pane.deviceId, path);
            }
          }
        }
      } catch (cause) {
        if (!cancelled) {
          setTransferError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar as exclusões de pastas."));
        }
      }
    }
    void pollDeleteJobs();
    const interval = window.setInterval(() => void pollDeleteJobs(), 1800);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [t, loadPane]);

  function selectDevice(side: PaneSide, deviceId: string) {
    if (!deviceId) {
      updatePane(side, { ...emptyPane });
      return;
    }
    const device = deviceById.get(deviceId);
    const path = defaultPathForOS(device?.os_type);
    updatePane(side, { deviceId, path, pathInput: path, entries: [], selectedEntry: undefined, fileSelection: emptyFileSelection, error: "", parentPath: undefined });
    setPolicyEditorOpen((current) => ({ ...current, [side]: false }));
    ensureDriveOptions(deviceId, device?.os_type);
    void loadPane(side, deviceId, path);
  }

  function navigateTo(side: PaneSide, path: string, selection?: SelectedPaneEntry) {
    const pane = panes[side];
    if (!pane.deviceId || pane.loading) {
      return;
    }
    if (selection) {
      updatePane(side, { selectedEntry: selection, fileSelection: emptyFileSelection });
    }
    void loadPane(side, pane.deviceId, path, selection);
  }

  function selectDirectory(side: PaneSide, selection: SelectedPaneEntry) {
    updatePane(side, { selectedEntry: selection, fileSelection: emptyFileSelection, error: "" });
  }

  function selectFile(side: PaneSide, selection: SelectedPaneEntry, modifiers: { ctrlKey?: boolean; metaKey?: boolean; shiftKey?: boolean } = {}) {
    const pane = panesRef.current[side];
    const orderedPaths = pane.entries.filter((entry) => !entry.is_dir).map((entry) => entry.path);
    const fileSelection = applyFileSelectionClick(orderedPaths, pane.fileSelection, selection.path, modifiers);
    const entriesByPath = new Map(pane.entries.map((entry) => [entry.path, entry]));
    const activeEntry = fileSelection.activePath ? entriesByPath.get(fileSelection.activePath) : undefined;
    updatePane(side, {
      fileSelection,
      selectedEntry: activeEntry ? { path: activeEntry.path, name: activeEntry.name, isDir: false } : undefined,
      error: "",
    });
  }

  function requestFileOperation(side: PaneSide, operation: "mkdir" | "rename" | "delete") {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    const selected = pane.selectedEntry;
    if (!device || pane.operating) {
      return;
    }
    if (operation === "mkdir") {
      setFileOperationDialog({ type: "mkdir", side, initialValue: joinRemotePath(pane.path, t("Nova pasta"), device.os_type) });
      return;
    }
    const selectedFiles = selectedFileEntries(pane);
    if (!selected) {
      updatePane(side, { error: t("Selecione um arquivo ou pasta primeiro.") });
      return;
    }
    if (operation === "rename") {
      if (selectedFiles.length > 1) {
        updatePane(side, { error: t("A renomeação em lote ainda não está disponível; selecione apenas um item.") });
        return;
      }
      setFileOperationDialog({ type: "rename", side, initialValue: selected.name, selectedPath: selected.path });
      return;
    }
    if (selectedFiles.length > 1) {
      setFileOperationDialog({ type: "delete-batch", side, selectedPaths: selectedFiles.map((entry) => entry.path), selectedNames: selectedFiles.map((entry) => entry.name) });
      return;
    }
    if (selected.isDir && recursiveFileDeleteCompatible(device)) {
      setFileOperationDialog({ type: "delete", side, selectedPath: selected.path, selectedName: selected.name, targetType: t("a pasta"), recursive: true });
      return;
    }
    if (selected.isDir) {
      setFileOperationDialog({ type: "delete", side, selectedPath: selected.path, selectedName: selected.name, targetType: t("a pasta vazia"), recursive: false });
      return;
    }
    setFileOperationDialog({ type: "delete", side, selectedPath: selected.path, selectedName: selected.name, targetType: t("o arquivo"), recursive: false });
  }

  async function performFileOperation(side: PaneSide, operation: "mkdir" | "rename" | "delete", path: string, newPath = "", recursive = false) {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || pane.operating) {
      return;
    }
    updatePane(side, { operating: true, error: "" });
    try {
      if (operation === "delete" && recursive) {
        const result = await api<FileDeleteJobResponse>(`/devices/${encodeURIComponent(device.id)}/files/operations`, {
          method: "POST",
          body: { operation, path, new_path: newPath, recursive },
        });
        setDeleteJobs((current) => [result.delete_job, ...current.filter((job) => job.id !== result.delete_job.id)]);
        updatePane(side, { operating: false });
        setTransferError("");
        return;
      }
      const result = await api<DeviceFileOperationResponse>(`/devices/${encodeURIComponent(device.id)}/files/operations`, {
        method: "POST",
        body: { operation, path, new_path: newPath, recursive },
      });
      if (result.state !== "ok") {
        updatePane(side, { operating: false, error: result.error || t("A operação de arquivo falhou.") });
        return;
      }
      updatePane(side, { operating: false });
      let refreshPath = pane.path;
      if (operation === "rename" && sameRemotePath(path, pane.path, device.os_type)) {
        refreshPath = newPath;
      } else if (operation === "delete" && isSameOrDescendantRemotePath(pane.path, path, device.os_type)) {
        refreshPath = remoteParentPath(path, device.os_type) || pane.parentPath || defaultPathForOS(device.os_type);
      }
      setTreeRefreshTokens((current) => ({ ...current, [side]: current[side] + 1 }));
      void loadPane(side, device.id, refreshPath);
    } catch (cause) {
      updatePane(side, { operating: false, error: cause instanceof Error ? cause.message : t("Não foi possível executar a operação de arquivo.") });
    }
  }

  async function performBatchFileDelete(side: PaneSide, paths: string[]) {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || pane.operating || paths.length === 0) {
      return;
    }
    updatePane(side, { operating: true, error: "" });
    const failures: string[] = [];
    let succeeded = 0;
    for (const path of paths) {
      try {
        const result = await api<DeviceFileOperationResponse>(`/devices/${encodeURIComponent(device.id)}/files/operations`, {
          method: "POST",
          body: { operation: "delete", path, new_path: "", recursive: false },
        });
        if (result.state === "ok") {
          succeeded += 1;
        } else {
          failures.push(`${path}: ${result.error || t("A operação de arquivo falhou.")}`);
        }
      } catch (cause) {
        failures.push(`${path}: ${cause instanceof Error ? cause.message : t("Não foi possível executar a operação de arquivo.")}`);
      }
    }
    updatePane(side, {
      operating: false,
      error: failures.length > 0
        ? t("{failed} de {total} arquivos não puderam ser excluídos. Primeiro erro: {error}", { failed: failures.length, total: paths.length, error: failures[0] })
        : "",
    });
    if (succeeded > 0) {
      setTreeRefreshTokens((current) => ({ ...current, [side]: current[side] + 1 }));
      void loadPane(side, device.id, pane.path);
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
      const parentPath = remoteParentPath(dialog.selectedPath, device.os_type) ?? pane.path;
      const newPath = resolveRemotePath(input, parentPath, device.os_type);
      void performFileOperation(dialog.side, "rename", dialog.selectedPath, newPath);
      return;
    }
    if (dialog.type === "delete-batch") {
      void performBatchFileDelete(dialog.side, dialog.selectedPaths);
      return;
    }
    void performFileOperation(dialog.side, "delete", dialog.selectedPath, "", dialog.recursive);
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
        collision_strategy: collisionStrategy,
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
        collision_strategy: collisionStrategy,
        incompatible_name_strategy: incompatibleNameStrategy,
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
    const draggedEntries = dragged.entries && dragged.entries.length > 0
      ? dragged.entries
      : [{ path: dragged.path, name: dragged.name, isDir: dragged.isDir }];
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

    const failures: string[] = [];
    const requests: Array<{ entry: DraggedEntryItem; targetPath: string }> = [];
    for (const entry of draggedEntries) {
      const targetPath = joinRemotePath(targetDirectory, entry.name, targetDevice.os_type);
      if (sourceDevice.id === targetDevice.id && sameRemotePath(entry.path, targetPath, sourceDevice.os_type)) {
        failures.push(`${entry.path}: ${t("Origem e destino são o mesmo item.")}`);
        continue;
      }
      if (entry.isDir && sourceDevice.id === targetDevice.id && isSameOrDescendantRemotePath(targetPath, entry.path, sourceDevice.os_type)) {
        failures.push(`${entry.path}: ${t("Não é possível copiar uma pasta para dentro dela mesma.")}`);
        continue;
      }
      requests.push({ entry, targetPath });
    }

    void Promise.all(requests.map(async ({ entry, targetPath }) => {
      try {
        if (entry.isDir) {
          await startFileCopyJob(sourceDevice, entry.path, targetDevice, targetPath);
        } else {
          await startFileTransfer(sourceDevice, entry.path, targetDevice, targetPath);
        }
        return "";
      } catch (cause) {
        return `${entry.path}: ${cause instanceof Error ? cause.message : entry.isDir ? t("Não foi possível iniciar a cópia recursiva persistente.") : t("Não foi possível iniciar a transferência.")}`;
      }
    })).then((requestFailures) => {
      const allFailures = [...failures, ...requestFailures.filter(Boolean)];
      if (allFailures.length > 0) {
        setTransferError(t("{failed} de {total} itens não puderam ser copiados. Primeiro erro: {error}", { failed: allFailures.length, total: draggedEntries.length, error: allFailures[0] }));
      }
    });
  }

  function copySelection(sourceSide: PaneSide) {
    const targetSide: PaneSide = sourceSide === "left" ? "right" : "left";
    const source = panes[sourceSide];
    const target = panes[targetSide];
    const selected = source.selectedEntry;
    if (!selected) {
      setTransferError(t("Selecione um arquivo ou pasta no painel de origem."));
      return;
    }
    const selectedFiles = selectedFileEntries(source);
    const entries = selectedFiles.length > 0 ? selectedFiles : [{ path: selected.path, name: selected.name, isDir: selected.isDir }];
    copyEntryToDirectory({ sourceSide, path: selected.path, name: selected.name, isDir: selected.isDir, entries }, targetSide, target.path);
  }

  function handlePaneDrop(targetSide: PaneSide, event: DragEvent) {
    event.preventDefault();
    const dragged = draggedEntryFromEvent(event);
    if (!dragged) {
      return;
    }
    copyEntryToDirectory(dragged, targetSide, panes[targetSide].path);
  }

  function handleTreeDirectoryDrop(targetSide: PaneSide, targetPath: string, event: DragEvent) {
    event.preventDefault();
    event.stopPropagation();
    const dragged = draggedEntryFromEvent(event);
    if (!dragged) {
      return;
    }
    copyEntryToDirectory(dragged, targetSide, targetPath);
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

  async function cancelDeleteJob(job: FileDeleteJob) {
    try {
      await api(`/file-delete-jobs/${encodeURIComponent(job.id)}`, { method: "DELETE" });
    } catch (cause) {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a exclusão de pasta."));
    }
  }

  function updateBrowserTransfer(id: string, patch: Partial<BrowserTransferItem>) {
    setBrowserTransfers((current) => current.map((transfer) => transfer.id === id ? { ...transfer, ...patch } : transfer));
  }

  function addBrowserTransfer(item: BrowserTransferItem) {
    setBrowserTransfers((current) => [item, ...current].slice(0, 12));
  }

  function chooseBrowserUpload(side: PaneSide) {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || !fileOperationCompatible(device) || !pane.path) {
      updatePane(side, { error: t("Selecione um dispositivo compatível e abra a pasta de destino antes de enviar um arquivo.") });
      return;
    }
    uploadSideRef.current = side;
    if (uploadInputRef.current) {
      uploadInputRef.current.value = "";
      uploadInputRef.current.click();
    }
  }

  function startBrowserUpload(side: PaneSide, file: File) {
    const pane = panesRef.current[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || !fileOperationCompatible(device) || !pane.path) {
      updatePane(side, { error: t("Selecione um dispositivo compatível e abra a pasta de destino antes de enviar um arquivo.") });
      return;
    }
    if (!file.name || file.name.includes("/") || file.name.includes("\\")) {
      updatePane(side, { error: t("O nome do arquivo local não é válido para o destino remoto.") });
      return;
    }
    const remotePath = joinRemotePath(pane.path, file.name, device.os_type);
    if (remotePath.length > 4096) {
      updatePane(side, { error: t("O caminho remoto de destino excede o limite de 4096 bytes.") });
      return;
    }
    const id = newBrowserTransferID();
    addBrowserTransfer({
      id, direction: "upload", deviceId: device.id, deviceName: deviceLabel(device), remotePath, fileName: file.name,
      sizeBytes: file.size, transferredBytes: 0, state: "running", cancelRequested: false, createdAt: Date.now(),
    });
    const request = uploadDeviceFile(device.id, remotePath, file, collisionStrategy, ({ loaded, total }) => {
      updateBrowserTransfer(id, { transferredBytes: loaded, sizeBytes: total || file.size });
    });
    browserTransferCancelsRef.current.set(id, request.cancel);
    request.promise
      .then((result) => {
        updateBrowserTransfer(id, { state: "completed", transferredBytes: result.size_bytes, sizeBytes: result.size_bytes, remotePath: result.path || remotePath, error: undefined });
        const currentPane = panesRef.current[side];
        if (currentPane.deviceId === device.id && sameRemotePath(currentPane.path, pane.path, device.os_type)) {
          void loadPane(side, device.id, currentPane.path);
        }
      })
      .catch((cause) => {
        const cancelled = cause instanceof ApiError && cause.code === "browser_transfer_cancelled";
        updateBrowserTransfer(id, {
          state: cancelled ? "cancelled" : "failed",
          error: cause instanceof Error ? cause.message : t("Não foi possível enviar o arquivo."),
        });
      })
      .finally(() => browserTransferCancelsRef.current.delete(id));
  }

  function handleBrowserUploadInput(files: FileList | null) {
    const file = files?.[0];
    if (file) {
      startBrowserUpload(uploadSideRef.current, file);
    }
  }

  function startBrowserDownload(side: PaneSide) {
    const pane = panesRef.current[side];
    const device = deviceById.get(pane.deviceId);
    const selected = pane.selectedEntry;
    const selectedFiles = selectedFileEntries(pane);
    if (!device || !fileOperationCompatible(device) || !selected || selected.isDir || selectedFiles.length !== 1) {
      updatePane(side, { error: t("Selecione exatamente um arquivo para baixar.") });
      return;
    }
    const id = newBrowserTransferID();
    addBrowserTransfer({
      id, direction: "download", deviceId: device.id, deviceName: deviceLabel(device), remotePath: selected.path, fileName: selected.name,
      sizeBytes: 0, transferredBytes: 0, state: "running", cancelRequested: false, createdAt: Date.now(),
    });
    const request = downloadDeviceFile(device.id, selected.path, ({ loaded, total }) => {
      updateBrowserTransfer(id, { transferredBytes: loaded, sizeBytes: total });
    });
    browserTransferCancelsRef.current.set(id, request.cancel);
    request.promise
      .then((result) => {
        saveBlobDownload(result.blob, result.filename || selected.name);
        updateBrowserTransfer(id, { state: "completed", transferredBytes: result.blob.size, sizeBytes: result.blob.size, error: undefined });
      })
      .catch((cause) => {
        const cancelled = cause instanceof ApiError && cause.code === "browser_transfer_cancelled";
        updateBrowserTransfer(id, {
          state: cancelled ? "cancelled" : "failed",
          error: cause instanceof Error ? cause.message : t("Não foi possível baixar o arquivo."),
        });
      })
      .finally(() => browserTransferCancelsRef.current.delete(id));
  }

  function cancelBrowserTransfer(transfer: BrowserTransferItem) {
    updateBrowserTransfer(transfer.id, { cancelRequested: true });
    browserTransferCancelsRef.current.get(transfer.id)?.();
  }

  async function openDiskScan(side: PaneSide) {
    const pane = panesRef.current[side];
    const device = deviceById.get(pane.deviceId);
    if (!device || !pane.path || !diskScanCompatible(device)) {
      return;
    }
    updatePane(side, { operating: true, error: "" });
    try {
      const response = await api<DiskScanResponse>(`/devices/${encodeURIComponent(device.id)}/disk-scans`, {
        method: "POST",
        body: { path: pane.path },
      });
      setDiskScanSession({ device, scan: response.scan, requestedPath: pane.path });
    } catch (cause) {
      updatePane(side, { error: cause instanceof Error ? cause.message : t("Não foi possível iniciar a análise de uso de disco.") });
    } finally {
      updatePane(side, { operating: false });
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
    const diskCompatible = diskScanCompatible(device);
    const selected = pane.selectedEntry;
    const selectedFiles = selectedFileEntries(pane);
    const listingEntries = [...pane.entries].sort((left, right) => Number(right.is_dir) - Number(left.is_dir));
    const rootPath = defaultPathForOS(device?.os_type);
    const paneDeviceOptions = deviceOptionsForPane(pane);
    const isWindowsDevice = Boolean(device && device.os_type?.toLowerCase() !== "linux");
    const currentDriveMatch = /^([A-Za-z]):/.exec(pane.path.trim());
    const currentDrive = currentDriveMatch ? `${currentDriveMatch[1].toUpperCase()}:\\` : "";
    const driveLetters = new Set<string>();
    if (isWindowsDevice && device) {
      driveLetters.add("C:\\");
      for (const letter of driveOptionsByDevice[device.id] ?? []) {
        driveLetters.add(letter);
      }
      if (currentDrive) {
        driveLetters.add(currentDrive);
      }
    }
    const driveOptions = [...driveLetters].sort();
    return (
      <Panel
        title={title}
        description={device ? deviceLabel(device) : t("Selecione um dispositivo online para abrir este painel.")}
        actions={(
          <>
            {canManageFileAccess ? <Button size="sm" variant="secondary" type="button" onClick={() => setPolicyEditorOpen((current) => ({ ...current, [side]: !current[side] }))} disabled={!device}>{t("Acesso")}</Button> : null}
            <Button size="sm" variant="secondary" type="button" onClick={() => requestFileOperation(side, "mkdir")} disabled={!compatible || pane.loading || pane.operating}>{t("Nova pasta")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => requestFileOperation(side, "rename")} disabled={!compatible || !selected || selectedFiles.length > 1 || pane.loading || pane.operating}>{t("Renomear")}</Button>
            <Button size="sm" variant="danger" type="button" onClick={() => requestFileOperation(side, "delete")} disabled={!compatible || !selected || pane.loading || pane.operating}>{t("Excluir")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => startBrowserDownload(side)} disabled={!compatible || !selected || selected.isDir || selectedFiles.length !== 1 || pane.loading || pane.operating}>{t("Baixar")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => chooseBrowserUpload(side)} disabled={!compatible || !pane.path || pane.loading || pane.operating}>{t("Enviar arquivo")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => void openDiskScan(side)} disabled={!diskCompatible || !pane.path || pane.loading || pane.operating} title={diskCompatible ? t("Analisar visualmente o uso de disco da pasta atual") : t("A análise de uso de disco requer agente 0.2.6 ou superior")}>{t("Uso de disco")}</Button>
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
          className="flex flex-wrap items-center gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            navigateTo(side, pane.pathInput);
          }}
        >
          {driveOptions.length > 0 ? (
            <select
              aria-label={t("Unidade")}
              title={t("Unidade a ser acessada")}
              className="shrink-0 rounded-md border border-slate-700 bg-slate-950 px-2 py-1.5 font-mono text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
              value={currentDrive}
              disabled={!pane.deviceId || pane.loading}
              onChange={(event) => {
                if (event.target.value) {
                  navigateTo(side, event.target.value);
                }
              }}
            >
              {currentDrive === "" ? <option value="">{t("Unidade")}</option> : null}
              {driveOptions.map((drive) => <option key={drive} value={drive}>{drive}</option>)}
            </select>
          ) : null}
          <Button type="button" variant="secondary" size="sm" onClick={() => pane.parentPath && navigateTo(side, pane.parentPath)} disabled={!pane.parentPath || pane.loading}>
            {t("Subir")}
          </Button>
          <input
            className="min-w-0 flex-1 basis-44 rounded-md border border-slate-700 bg-slate-950 px-3 py-1.5 font-mono text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60"
            value={pane.pathInput}
            onChange={(event) => updatePane(side, { pathInput: event.target.value })}
            disabled={!pane.deviceId || pane.loading}
            spellCheck={false}
            aria-label={t("Caminho")}
          />
          <Button type="submit" size="sm" disabled={!pane.deviceId || pane.loading || pane.pathInput.trim() === ""}>{t("Ir")}</Button>
          <Button type="button" variant="secondary" size="sm" onClick={() => navigateTo(side, pane.path)} disabled={!pane.deviceId || pane.loading}>{t("Atualizar")}</Button>
        </form>

        {pane.error ? <Alert variant="error">{pane.error}</Alert> : null}
        {pane.truncated ? <Alert variant="info">{t("O diretório possui muitas entradas; somente as primeiras 5000 foram exibidas.")}</Alert> : null}
        {device && !compatible ? <Alert variant="info">{t("Este agente precisa ser atualizado para a versão 0.1.39 ou superior para usar o explorador de arquivos.")}</Alert> : null}
        {device && policyEditorOpen[side] ? <DeviceFilePolicyEditor device={device} onClose={() => setPolicyEditorOpen((current) => ({ ...current, [side]: false }))} /> : null}
        {selectedFiles.length > 1 ? <p className="text-xs text-cyan-200">{t("{count} arquivos selecionados. Use Ctrl para alternar itens e Shift para selecionar um intervalo.", { count: selectedFiles.length })}</p> : null}

        {!device ? (
          <EmptyState title={t("Painel aguardando seleção")} description={t("Escolha outro dispositivo online para comparar, arrastar e copiar arquivos ou pastas.")} />
        ) : (
          <div className="grid gap-3 lg:grid-cols-[15rem_minmax(0,1fr)]" onDragOver={allowInternalDrop} onDrop={(event) => handlePaneDrop(side, event)}>
            <aside className="overflow-hidden rounded-md border border-slate-800 bg-slate-950/50 lg:min-h-40">
              <div className="border-b border-slate-800 px-3 py-2 text-[11px] font-semibold uppercase tracking-wider text-slate-500">{t("Pastas")}</div>
              <div className="max-h-52 overflow-auto p-1.5 lg:max-h-[31rem]">
                <FolderTree
                  key={`${side}-${device.id}-${device.os_type ?? "unknown"}`}
                  side={side}
                  device={device}
                  currentPath={pane.path || rootPath}
                  currentEntries={pane.entries}
                  currentListingReady={!pane.loading && !pane.error && Boolean(pane.path)}
                  refreshToken={refreshTokens[side] + treeRefreshTokens[side]}
                  onNavigate={(path, selection) => navigateTo(side, path, selection)}
                  onSelectDirectory={(selection) => selectDirectory(side, selection)}
                  onDropToDirectory={(targetPath, event) => handleTreeDirectoryDrop(side, targetPath, event)}
                />
              </div>
            </aside>

            <div className="max-h-[31rem] overflow-auto rounded-md border border-slate-800">
              <div className="divide-y divide-slate-800/70 md:hidden">
                {listingEntries.map((entry) => {
                  const selection: SelectedPaneEntry = { path: entry.path, name: entry.name, isDir: entry.is_dir };
                  const isSelected = entry.is_dir
                    ? Boolean(pane.selectedEntry?.isDir && sameRemotePath(pane.selectedEntry.path, entry.path, device?.os_type))
                    : pane.fileSelection.paths.includes(entry.path);
                  return (
                    <div key={entry.path} className={`flex items-center gap-2 px-3 py-2 ${isSelected ? "bg-cyan-500/10" : ""}`}>
                      <button
                        type="button"
                        title={entry.path}
                        className="flex min-w-0 flex-1 select-none items-center gap-2.5 rounded py-1 text-left"
                        onClick={(event) => entry.is_dir ? navigateTo(side, entry.path, selection) : selectFile(side, selection, event)}
                      >
                        {entry.is_dir ? (
                          <span className="flex h-4 w-4 shrink-0 items-center justify-center text-cyan-300" aria-hidden="true">▣</span>
                        ) : (
                          <span
                            className={`flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded border text-[10px] leading-none transition-colors ${isSelected ? "border-cyan-400 bg-cyan-400/20 text-cyan-300" : "border-slate-600 text-transparent hover:border-cyan-500/60"}`}
                            title={t("Alternar seleção")}
                            aria-hidden="true"
                            onClick={(event) => {
                              event.stopPropagation();
                              selectFile(side, selection, { ctrlKey: true });
                            }}
                          >
                            ✓
                          </span>
                        )}
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm text-slate-200">{entry.name}</span>
                          <span className="mt-0.5 block text-[11px] text-slate-500">
                            {entry.is_dir ? t("Pasta") : formatBytes(entry.size_bytes)} • {formatTimestamp(entry.modified_at_ms)}
                          </span>
                        </span>
                        {entry.is_symlink ? <span className="rounded border border-amber-500/30 px-1 text-[10px] text-amber-300">link</span> : null}
                      </button>
                    </div>
                  );
                })}
              </div>
              <div className="hidden md:block">
              <DataTable minWidth="34rem" tableClassName="table-fixed">
                <TableHead>
                  <tr>
                    <Th>{t("Nome")}</Th>
                    <Th className="w-32">{t("Tamanho")}</Th>
                    <Th className="w-44">{t("Modificado")}</Th>
                  </tr>
                </TableHead>
                <tbody className="divide-y divide-slate-800/70">
                  {listingEntries.map((entry) => {
                    const selection: SelectedPaneEntry = { path: entry.path, name: entry.name, isDir: entry.is_dir };
                    const isSelected = entry.is_dir
                      ? Boolean(pane.selectedEntry?.isDir && sameRemotePath(pane.selectedEntry.path, entry.path, device?.os_type))
                      : pane.fileSelection.paths.includes(entry.path);
                    return (
                      <TableRow
                        key={entry.path}
                        className={`cursor-pointer select-none focus:outline-none focus-visible:bg-slate-800/60 ${isSelected ? "bg-cyan-500/10 hover:bg-cyan-500/15" : ""}`}
                        draggable
                        tabIndex={0}
                        aria-selected={isSelected}
                        onClick={(event) => entry.is_dir ? selectDirectory(side, selection) : selectFile(side, selection, event)}
                        onDoubleClick={() => {
                          if (entry.is_dir) {
                            navigateTo(side, entry.path, selection);
                          }
                        }}
                        onKeyDown={(event) => {
                          if (event.key === "Enter" || event.key === " ") {
                            event.preventDefault();
                            if (entry.is_dir) {
                              if (event.key === "Enter") {
                                navigateTo(side, entry.path, selection);
                              } else {
                                selectDirectory(side, selection);
                              }
                            } else {
                              selectFile(side, selection, event);
                            }
                          }
                        }}
                        onDragStart={(event) => {
                          if (entry.is_dir) {
                            selectDirectory(side, selection);
                            event.dataTransfer.setData(dmcFileDragType, JSON.stringify({ sourceSide: side, path: entry.path, name: entry.name, isDir: true }));
                            event.dataTransfer.effectAllowed = "copy";
                            return;
                          }
                          const currentPane = panesRef.current[side];
                          const currentSelection = selectedFileEntries(currentPane);
                          const isPartOfSelection = currentSelection.some((item) => item.path === entry.path);
                          const entries = isPartOfSelection && currentSelection.length > 1 ? currentSelection : [selection];
                          if (!isPartOfSelection) {
                            selectFile(side, selection);
                          }
                          event.dataTransfer.setData(dmcFileDragType, JSON.stringify({ sourceSide: side, path: entry.path, name: entry.name, isDir: false, entries }));
                          event.dataTransfer.effectAllowed = "copy";
                        }}
                        onDragOver={entry.is_dir ? allowInternalDrop : undefined}
                        onDrop={entry.is_dir ? (event) => handleTreeDirectoryDrop(side, entry.path, event) : undefined}
                      >
                        <Td>
                          <div className="flex min-w-0 items-center gap-2.5">
                            {entry.is_dir ? (
                              <span className="flex h-4 w-4 shrink-0 items-center justify-center text-cyan-300" aria-hidden="true">▣</span>
                            ) : (
                              <span
                                role="checkbox"
                                aria-checked={isSelected}
                                className={`flex h-4 w-4 shrink-0 cursor-pointer items-center justify-center rounded border text-[10px] leading-none transition-colors ${isSelected ? "border-cyan-400 bg-cyan-400/20 text-cyan-300" : "border-slate-600 text-transparent hover:border-cyan-500/60"}`}
                                title={t("Alternar seleção")}
                                onClick={(event) => {
                                  event.stopPropagation();
                                  selectFile(side, selection, { ctrlKey: true });
                                }}
                              >
                                ✓
                              </span>
                            )}
                            <span className="min-w-0 truncate text-slate-200" title={entry.path}>{entry.name}</span>
                            {entry.is_symlink ? <span className="rounded border border-amber-500/30 px-1 text-[10px] text-amber-300">link</span> : null}
                          </div>
                        </Td>
                        <Td className="text-slate-400">{entry.is_dir ? "—" : formatBytes(entry.size_bytes)}</Td>
                        <Td className="text-xs text-slate-500">{formatTimestamp(entry.modified_at_ms)}</Td>
                      </TableRow>
                    );
                  })}
                </tbody>
              </DataTable>
              </div>
              {!pane.loading && listingEntries.length === 0 && pane.deviceId && compatible && !pane.error ? (
                <EmptyState title={t("Nenhum item nesta pasta")} description={t("A pasta selecionada não contém arquivos ou pastas visíveis.")} />
              ) : null}
              {pane.loading ? <div className="px-4 py-8 text-center text-sm text-slate-400">{t("Carregando diretório...")}</div> : null}
            </div>
          </div>
        )}
      </Panel>
    );
  }

  const leftSelected = panes.left.selectedEntry;
  const rightSelected = panes.right.selectedEntry;

  return (
    <div className="space-y-4 p-3 sm:p-5">
      <input ref={uploadInputRef} type="file" className="hidden" onChange={(event) => handleBrowserUploadInput(event.target.files)} aria-label={t("Arquivo para enviar ao dispositivo")} />
      {devicesError ? <Alert variant="error">{devicesError}</Alert> : null}
      {onlineDevices.length === 0 && !devicesError ? <Alert variant="info">{t("Nenhum dispositivo online está disponível para exploração de arquivos.")}</Alert> : null}

      <div className="flex flex-wrap items-end gap-3 rounded-lg border border-slate-800 bg-slate-900/50 px-3 py-2">
        <label className="w-52 shrink-0 text-xs text-slate-400" title={t("Define o que acontece quando já existe um arquivo com o mesmo nome no destino.")}>
            <span className="mb-1 block">{t("Colisões")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={collisionStrategy}
              onChange={(event) => setCollisionStrategy(event.target.value as "fail" | "overwrite" | "rename")}
            >
              <option value="fail">{t("Falhar se existir")}</option>
              <option value="overwrite">{t("Substituir existente")}</option>
              <option value="rename">{t("Manter ambos")}</option>
            </select>
          </label>
        <label className="w-52 shrink-0 text-xs text-slate-400" title={t("Em cópias de pastas para Windows, nomes inválidos podem ser ignorados ou renomeados automaticamente.")}>
            <span className="mb-1 block">{t("Nomes inválidos")}</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-2 py-1.5 text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={incompatibleNameStrategy}
              onChange={(event) => setIncompatibleNameStrategy(event.target.value as "skip" | "rename")}
            >
              <option value="skip">{t("Ignorar")}</option>
              <option value="rename">{t("Renomear")}</option>
            </select>
          </label>
      </div>

      <div className="grid gap-4 2xl:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        {renderPane("left", t("Dispositivo atual"))}
        <div className="flex flex-row items-center justify-center gap-3 2xl:flex-col 2xl:pt-40">
          <Button type="button" onClick={() => copySelection("left")} disabled={!leftSelected} title={t("Copiar seleção do painel esquerdo para o diretório atual do painel direito")}>
            →
          </Button>
          <Button type="button" onClick={() => copySelection("right")} disabled={!rightSelected} title={t("Copiar seleção do painel direito para o diretório atual do painel esquerdo")}>
            ←
          </Button>
        </div>
        {renderPane("right", t("Outro dispositivo"))}
      </div>

      {diskScanSession ? (
        <DiskUsagePanel
          key={`${diskScanSession.device.id}-${diskScanSession.scan.id}`}
          device={diskScanSession.device}
          initialScan={diskScanSession.scan}
          requestedPath={diskScanSession.requestedPath}
          onClose={() => setDiskScanSession(null)}
        />
      ) : null}

      {browserTransfers.length > 0 ? (
        <Card className="p-5">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Transferências com este navegador")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("Uploads e downloads são transmitidos pelo servidor entre o navegador e o agente. Fechar esta página ou cancelar no navegador interrompe a transferência.")}</p>
          </div>
          <div className="mt-5 space-y-3">
            {browserTransfers.map((transfer) => {
              const percent = transfer.state === "completed" ? 100 : transfer.sizeBytes > 0 ? Math.min(100, (transfer.transferredBytes / transfer.sizeBytes) * 100) : 0;
              return (
                <article key={transfer.id} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusBadge tone={transferTone(transfer.state)}>{transfer.state}</StatusBadge>
                        <span className="text-xs text-cyan-200">{transfer.direction === "upload" ? t("Upload para o agente") : t("Download do agente")}</span>
                        <span className="text-xs text-slate-500">{formatTimestamp(transfer.createdAt)}</span>
                        {transfer.cancelRequested && transfer.state === "running" ? <span className="text-xs text-amber-300">{t("cancelamento solicitado")}</span> : null}
                      </div>
                      <div className="mt-2 break-all font-mono text-xs text-slate-300">
                        {transfer.deviceName}: {transfer.remotePath}
                      </div>
                      {transfer.error ? <div className="mt-2 text-sm text-red-300">{transfer.error}</div> : null}
                    </div>
                    <div className="w-full shrink-0 lg:w-64">
                      <div className="flex justify-between text-xs text-slate-400">
                        <span>{formatBytes(transfer.transferredBytes)} / {transfer.sizeBytes > 0 ? formatBytes(transfer.sizeBytes) : "—"}</span>
                        <span>{percent.toFixed(1)}%</span>
                      </div>
                      <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
                        <div className={`h-full rounded-full transition-all ${transfer.state === "failed" ? "bg-red-400" : transfer.state === "completed" ? "bg-emerald-400" : "bg-cyan-400"}`} style={{ width: `${percent}%` }} />
                      </div>
                      {transfer.state === "running" ? (
                        <div className="mt-3 text-right">
                          <Button type="button" size="sm" variant="secondary" disabled={transfer.cancelRequested} onClick={() => cancelBrowserTransfer(transfer)}>{transfer.cancelRequested ? t("Cancelando...") : t("Cancelar")}</Button>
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

      {visibleDeleteJobs.length > 0 ? (
        <Card className="p-5">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Exclusões de pastas")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("Exclusões recursivas continuam no agente com acompanhamento persistente no servidor. O cancelamento é cooperativo: entradas já removidas não podem ser recuperadas.")}</p>
          </div>
          <div className="mt-5 space-y-3">
            {visibleDeleteJobs.map((job) => {
              const percent = job.state === "completed" ? 100 : job.entries_discovered > 0 ? Math.min(100, (job.entries_processed / job.entries_discovered) * 100) : 0;
              const device = deviceById.get(job.device_id);
              return (
                <article key={job.id} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-3 xl:flex-row xl:items-start xl:justify-between">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <StatusBadge tone={transferTone(job.state)}>{job.state}</StatusBadge>
                        <span className="text-xs text-slate-500">{job.stage}</span>
                        <span className="text-xs text-slate-500">{formatTimestamp(job.created_at)}</span>
                        {job.cancel_requested && transferActive(job.state) ? <span className="text-xs text-amber-300">{t("cancelamento solicitado")}</span> : null}
                      </div>
                      <div className="mt-2 break-all font-mono text-xs text-slate-300">
                        {device?.name ?? job.device_id}: {job.path}
                      </div>
                      <div className="mt-3 flex flex-wrap gap-x-4 gap-y-1 text-xs text-slate-400">
                        <span>{t("Entradas")}: {job.entries_processed}/{job.entries_discovered}</span>
                      </div>
                      {job.current_path && transferActive(job.state) ? <div className="mt-2 break-all font-mono text-[11px] text-slate-500">{t("Processando")}: {job.current_path}</div> : null}
                      {job.error ? <div className="mt-2 text-sm text-red-300">{job.error}</div> : null}
                    </div>
                    <div className="w-full shrink-0 xl:w-72">
                      <div className="flex justify-between text-xs text-slate-400">
                        <span>{job.entries_processed} / {job.entries_discovered}</span>
                        <span>{percent.toFixed(1)}%</span>
                      </div>
                      <div className="mt-2 h-2 overflow-hidden rounded-full bg-slate-800">
                        <div className={`h-full rounded-full transition-all ${job.state === "failed" ? "bg-red-400" : job.state === "completed" ? "bg-emerald-400" : "bg-cyan-400"}`} style={{ width: `${percent}%` }} />
                      </div>
                      {transferActive(job.state) ? (
                        <div className="mt-3 text-right">
                          <Button type="button" size="sm" variant="secondary" disabled={job.cancel_requested} onClick={() => void cancelDeleteJob(job)}>{job.cancel_requested ? t("Cancelando...") : t("Cancelar exclusão")}</Button>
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

      {visibleCopyJobs.length > 0 ? (
        <Card className="p-5">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Cópias de pastas")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("A expansão recursiva, a fila e o acompanhamento agora ficam no servidor; a página pode ser fechada sem interromper a cópia.")}</p>
          </div>
          <div className="mt-5 space-y-3">
            {visibleCopyJobs.map((job) => {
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
        {visibleTransfers.length === 0 ? (
          <p className="mt-5 text-sm text-slate-400">{t("Nenhuma transferência registrada.")}</p>
        ) : (
          <div className="mt-5 space-y-3">
            {visibleTransfers.map((transfer) => {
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
      {fileOperationDialog?.type === "delete-batch" ? (
        <ConfirmDialog
          title={t("Excluir arquivos selecionados")}
          description={(
            <>
              <p>{t("Excluir permanentemente {count} arquivos selecionados? Esta operação não é recursiva e não pode ser desfeita.", { count: fileOperationDialog.selectedPaths.length })}</p>
              <ul className="mt-3 max-h-32 list-disc space-y-1 overflow-auto pl-5 text-xs text-slate-400">
                {fileOperationDialog.selectedNames.slice(0, 6).map((name, index) => <li key={`${index}-${name}`} className="break-all">{name}</li>)}
              </ul>
              {fileOperationDialog.selectedNames.length > 6 ? <p className="mt-2 text-xs text-slate-500">{t("e mais {count} arquivos", { count: fileOperationDialog.selectedNames.length - 6 })}</p> : null}
            </>
          )}
          confirmLabel={t("Excluir arquivos")}
          destructive
          onConfirm={() => submitFileOperationDialog()}
          onCancel={() => setFileOperationDialog(null)}
        />
      ) : null}
      {fileOperationDialog?.type === "delete" ? (
        fileOperationDialog.recursive ? (
          <PromptDialog
            title={t("Excluir pasta e conteúdo")}
            description={(
              <>
                <p>{t("Excluir permanentemente {target} {path}? Todo o conteúdo desta pasta, incluindo arquivos e subpastas, será removido. Você poderá solicitar cancelamento durante a execução, mas entradas já removidas não poderão ser recuperadas.", { target: fileOperationDialog.targetType, path: fileOperationDialog.selectedPath })}</p>
                <p className="mt-3 font-semibold">{t("Digite o nome exato da pasta para confirmar a exclusão recursiva.")}</p>
              </>
            )}
            label={t("Nome da pasta")}
            confirmLabel={t("Excluir permanentemente")}
            destructive
            validate={(value) => (value === fileOperationDialog.selectedName ? "" : t("O nome digitado não corresponde ao nome da pasta."))}
            onSubmit={() => submitFileOperationDialog()}
            onCancel={() => setFileOperationDialog(null)}
          />
        ) : (
          <ConfirmDialog
            title={t("Excluir arquivo ou pasta")}
            description={t("Excluir permanentemente {target} {path}? Esta operação não é recursiva e não pode ser desfeita.", { target: fileOperationDialog.targetType, path: fileOperationDialog.selectedPath })}
            confirmLabel={t("Excluir")}
            destructive
            onConfirm={() => submitFileOperationDialog()}
            onCancel={() => setFileOperationDialog(null)}
          />
        )
      ) : null}
    </div>
  );
}
