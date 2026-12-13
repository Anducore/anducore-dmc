import { useCallback, useEffect, useMemo, useRef, useState } from "react";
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
  FileTransfer,
  FileTransferResponse,
  FileTransfersResponse,
} from "../types";
import { Alert, Button, Card, DataTable, EmptyState, PageHeader, Panel, StatusBadge, TableHead, TableRow, Td, Th } from "../components/ui";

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

export default function FileExplorerPage() {
  const { t } = usePreferences();
  const [devices, setDevices] = useState<Device[]>([]);
  const [devicesError, setDevicesError] = useState("");
  const [panes, setPanes] = useState<Record<PaneSide, PaneState>>({ left: emptyPane, right: emptyPane });
  const [refreshTokens, setRefreshTokens] = useState<Record<PaneSide, number>>({ left: 0, right: 0 });
  const [transfers, setTransfers] = useState<FileTransfer[]>([]);
  const [transferError, setTransferError] = useState("");
  const [overwrite, setOverwrite] = useState(false);
  const initializedRef = useRef(false);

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
          const candidates = response.devices.filter((device) => device.status === "online");
          const first = candidates[0];
          const second = candidates[1] ?? first;
          if (first) {
            const firstPath = defaultPathForOS(first.os_type);
            setPanes((current) => ({
              ...current,
              left: { ...current.left, deviceId: first.id, path: firstPath, pathInput: firstPath },
            }));
            void loadPane("left", first.id, firstPath);
          }
          if (second) {
            const secondPath = defaultPathForOS(second.os_type);
            setPanes((current) => ({
              ...current,
              right: { ...current.right, deviceId: second.id, path: secondPath, pathInput: secondPath },
            }));
            void loadPane("right", second.id, secondPath);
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
  }, [loadPane, t]);

  useEffect(() => {
    for (const side of ["left", "right"] as const) {
      const pane = panes[side];
      if (pane.deviceId && pane.path && refreshTokens[side] > 0) {
        void loadPane(side, pane.deviceId, pane.path);
      }
    }
    // O token é a única fonte intencional desta atualização; o caminho corrente é lido no momento do refresh.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshTokens.left, refreshTokens.right]);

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
          if (previousStates.get(transfer.id) === "running" && transfer.state !== "running") {
            shouldRefresh = true;
          }
          previousStates.set(transfer.id, transfer.state);
        }
        setTransfers(ordered);
        setTransferError("");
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

  function selectDevice(side: PaneSide, deviceId: string) {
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

  async function performFileOperation(side: PaneSide, operation: "mkdir" | "rename" | "delete") {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    const selected = pane.entries.find((entry) => entry.path === pane.selectedPath);
    if (!device || pane.operating) {
      return;
    }
    let path = "";
    let newPath = "";
    if (operation === "mkdir") {
      const input = window.prompt(t("Nome ou caminho da nova pasta"), joinRemotePath(pane.path, t("Nova pasta"), device.os_type));
      if (!input) return;
      path = resolveRemotePath(input, pane.path, device.os_type);
    } else {
      if (!selected) {
        updatePane(side, { error: t("Selecione um arquivo ou pasta primeiro.") });
        return;
      }
      path = selected.path;
      if (operation === "rename") {
        const input = window.prompt(t("Novo nome ou caminho completo"), selected.name);
        if (!input || input.trim() === "" || input === selected.name) return;
        newPath = resolveRemotePath(input, pane.path, device.os_type);
      }
      if (operation === "delete") {
        const targetType = selected.is_dir ? t("a pasta vazia") : t("o arquivo");
        if (!window.confirm(t("Excluir permanentemente {target} {path}? Esta operação não é recursiva e não pode ser desfeita.", { target: targetType, path: selected.path }))) {
          return;
        }
      }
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

  async function copySelection(sourceSide: PaneSide) {
    const targetSide: PaneSide = sourceSide === "left" ? "right" : "left";
    const source = panes[sourceSide];
    const target = panes[targetSide];
    const sourceDevice = deviceById.get(source.deviceId);
    const targetDevice = deviceById.get(target.deviceId);
    const selected = source.entries.find((entry) => entry.path === source.selectedPath);
    setTransferError("");
    if (!sourceDevice || !targetDevice || !selected || selected.is_dir) {
      setTransferError(t("Selecione um arquivo regular no painel de origem. Transferência recursiva de diretórios ainda não está disponível."));
      return;
    }
    const targetPath = joinRemotePath(target.path, selected.name, targetDevice.os_type);
    try {
      await api<FileTransferResponse>("/file-transfers", {
        method: "POST",
        body: {
          source_device_id: sourceDevice.id,
          source_path: selected.path,
          target_device_id: targetDevice.id,
          target_path: targetPath,
          overwrite,
        },
      });
    } catch (cause) {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a transferência."));
    }
  }

  async function cancelTransfer(transfer: FileTransfer) {
    try {
      await api(`/file-transfers/${encodeURIComponent(transfer.id)}`, { method: "DELETE" });
    } catch (cause) {
      setTransferError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a transferência."));
    }
  }

  function renderPane(side: PaneSide, title: string) {
    const pane = panes[side];
    const device = deviceById.get(pane.deviceId);
    const compatible = device ? versionAtLeast(device.agent_version, 0, 1, 39) : false;
    const selected = pane.entries.find((entry) => entry.path === pane.selectedPath);
    return (
      <Panel
        title={title}
        description={device ? deviceLabel(device) : t("Selecione um dispositivo online.")}
        actions={(
          <>
            <Button size="sm" variant="secondary" type="button" onClick={() => performFileOperation(side, "mkdir")} disabled={!compatible || pane.loading || pane.operating}>{t("Nova pasta")}</Button>
            <Button size="sm" variant="secondary" type="button" onClick={() => performFileOperation(side, "rename")} disabled={!compatible || !selected || pane.loading || pane.operating}>{t("Renomear")}</Button>
            <Button size="sm" variant="danger" type="button" onClick={() => performFileOperation(side, "delete")} disabled={!compatible || !selected || pane.loading || pane.operating}>{t("Excluir")}</Button>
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
              {onlineDevices.map((item) => <option key={item.id} value={item.id}>{deviceLabel(item)}</option>)}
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
          className="grid gap-2 md:grid-cols-[auto_minmax(0,1fr)_auto_auto]"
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
          <Button type="button" variant="secondary" size="sm" onClick={() => navigateTo(side, pane.path)} disabled={!pane.deviceId || pane.loading}>{t("Atualizar")}</Button>
        </form>

        {pane.error ? <Alert variant="error">{pane.error}</Alert> : null}
        {pane.truncated ? <Alert variant="info">{t("O diretório possui muitas entradas; somente as primeiras 5000 foram exibidas.")}</Alert> : null}
        {device && !compatible ? <Alert variant="info">{t("Este agente precisa ser atualizado para a versão 0.1.39 ou superior para usar o explorador de arquivos.")}</Alert> : null}

        <div className="max-h-[31rem] overflow-auto rounded-md border border-slate-800">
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
                <TableRow className="cursor-pointer" >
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
          {!pane.loading && pane.entries.length === 0 && pane.deviceId && compatible && !pane.error ? (
            <EmptyState title={t("Nenhum arquivo encontrado")} description={t("O diretório está vazio ou não possui itens visíveis para o serviço do agente.")} />
          ) : null}
          {pane.loading ? <div className="px-4 py-8 text-center text-sm text-slate-400">{t("Carregando diretório...")}</div> : null}
        </div>
      </Panel>
    );
  }

  const leftSelected = panes.left.entries.find((entry) => entry.path === panes.left.selectedPath);
  const rightSelected = panes.right.entries.find((entry) => entry.path === panes.right.selectedPath);

  return (
    <div className="space-y-6">
      <PageHeader
        title={t("Explorador de arquivos")}
        description={t("Explore dois dispositivos lado a lado e copie arquivos individuais pelo servidor com chunks verificados, escrita temporária e validação SHA-256.")}
      />
      {devicesError ? <Alert variant="error">{devicesError}</Alert> : null}
      {onlineDevices.length === 0 && !devicesError ? <Alert variant="info">{t("Nenhum dispositivo online está disponível para exploração de arquivos.")}</Alert> : null}

      <div className="grid gap-4 xl:grid-cols-[minmax(0,1fr)_auto_minmax(0,1fr)]">
        {renderPane("left", t("Painel esquerdo"))}
        <div className="flex flex-row items-center justify-center gap-3 xl:flex-col xl:pt-40">
          <Button type="button" onClick={() => copySelection("left")} disabled={!leftSelected || leftSelected.is_dir} title={t("Copiar arquivo do painel esquerdo para o diretório atual do painel direito")}>
            →
          </Button>
          <Button type="button" onClick={() => copySelection("right")} disabled={!rightSelected || rightSelected.is_dir} title={t("Copiar arquivo do painel direito para o diretório atual do painel esquerdo")}>
            ←
          </Button>
          <label className="flex items-center gap-2 whitespace-nowrap text-xs text-slate-400">
            <input type="checkbox" className="h-3.5 w-3.5 accent-cyan-500" checked={overwrite} onChange={(event) => setOverwrite(event.target.checked)} />
            {t("Substituir existente")}
          </label>
        </div>
        {renderPane("right", t("Painel direito"))}
      </div>

      <Card className="p-5">
        <div className="flex flex-col gap-1 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Transferências")}</h2>
            <p className="mt-1 text-xs text-slate-500">{t("O progresso é atualizado chunk a chunk. Cancelar remove o arquivo temporário no destino.")}</p>
          </div>
        </div>
        {transferError ? <div className="mt-4"><Alert variant="error">{transferError}</Alert></div> : null}
        {transfers.length === 0 ? (
          <p className="mt-5 text-sm text-slate-400">{t("Nenhuma transferência recente.")}</p>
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
                      {transfer.state === "running" ? (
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
    </div>
  );
}
