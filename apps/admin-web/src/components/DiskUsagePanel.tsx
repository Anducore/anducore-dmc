import { useEffect, useMemo, useState } from "react";
import { api } from "../lib/api";
import { formatBytes, formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { Device, DiskScan, DiskScanNode, DiskScanResponse } from "../types";
import { Alert, Button, Card, EmptyState, StatusBadge } from "./ui";

function scanActive(scan: DiskScan) {
  return scan.state === "queued" || scan.state === "running" || scan.state === "cancelling";
}

function scanTone(scan: DiskScan) {
  if (scan.state === "completed") return "success" as const;
  if (scan.state === "failed" || scan.state === "cancelled") return "error" as const;
  return "info" as const;
}

function scanStatusLabel(scan: DiskScan, t: (message: string, replacements?: Record<string, string | number>) => string) {
  switch (scan.state) {
    case "queued": return t("Em fila");
    case "running": return t("Executando");
    case "cancelling": return t("Cancelando");
    case "completed": return t("Concluída");
    case "failed": return t("Falhou");
    case "cancelled": return t("Cancelada");
    default: return scan.state;
  }
}

function findDiskScanNode(node: DiskScanNode | undefined, path: string): DiskScanNode | undefined {
  if (!node) return undefined;
  if (node.path === path) return node;
  for (const child of node.children ?? []) {
    const found = findDiskScanNode(child, path);
    if (found) return found;
  }
  return undefined;
}

function nodeOtherItem(node: DiskScanNode): DiskScanNode | undefined {
  if (!node.other_size_bytes && !node.other_file_count && !node.other_dir_count) {
    return undefined;
  }
  return {
    name: "…",
    path: `${node.path}#other`,
    is_dir: true,
    size_bytes: node.other_size_bytes ?? 0,
    file_count: node.other_file_count ?? 0,
    dir_count: node.other_dir_count ?? 0,
    error_count: node.other_error_count ?? 0,
  };
}

function treemapItems(node: DiskScanNode) {
  const items = [...(node.children ?? [])].sort((a, b) => b.size_bytes - a.size_bytes);
  const other = nodeOtherItem(node);
  if (other) {
    items.push(other);
  }
  return items.filter((item) => item.size_bytes > 0);
}

interface TreemapBox {
  node: DiskScanNode;
  x: number;
  y: number;
  width: number;
  height: number;
  depth: number;
  synthetic: boolean;
}

function layoutTreemap(node: DiskScanNode, x: number, y: number, width: number, height: number, depth: number, boxes: TreemapBox[]) {
  if (width <= 0.2 || height <= 0.2) {
    return;
  }
  const items = treemapItems(node);
  const total = items.reduce((sum, item) => sum + item.size_bytes, 0);
  if (total <= 0) {
    return;
  }
  const horizontal = width >= height;
  let offset = 0;
  items.forEach((item, index) => {
    const remainingRatio = Math.max(0, 1 - offset);
    const ratio = index === items.length - 1 ? remainingRatio : Math.min(remainingRatio, item.size_bytes / total);
    offset += ratio;
    const box: TreemapBox = horizontal
      ? { node: item, x: x + width * (offset - ratio), y, width: width * ratio, height, depth, synthetic: item.path.endsWith("#other") }
      : { node: item, x, y: y + height * (offset - ratio), width, height: height * ratio, depth, synthetic: item.path.endsWith("#other") };
    boxes.push(box);
    if (item.is_dir && !box.synthetic && treemapItems(item).length > 0 && depth < 7) {
      const insetX = Math.min(0.35, box.width * 0.12);
      const insetTop = Math.min(2.1, Math.max(0.35, box.height * 0.14));
      const insetBottom = Math.min(0.35, box.height * 0.08);
      layoutTreemap(
        item,
        box.x + insetX,
        box.y + insetTop,
        Math.max(0, box.width - insetX * 2),
        Math.max(0, box.height - insetTop - insetBottom),
        depth + 1,
        boxes,
      );
    }
  });
}

function colorForBox(box: TreemapBox) {
  if (box.synthetic) {
    return "hsl(215 18% 24% / 0.92)";
  }
  let hash = 0;
  for (const character of box.node.path) {
    hash = (hash * 31 + character.charCodeAt(0)) >>> 0;
  }
  const hue = box.node.is_dir ? 178 + (hash % 72) : 200 + (hash % 105);
  const lightness = Math.min(44, 23 + box.depth * 3);
  return `hsl(${hue} 48% ${lightness}% / 0.92)`;
}

function directChildren(node: DiskScanNode) {
  return [...(node.children ?? [])].sort((a, b) => b.size_bytes - a.size_bytes);
}

interface DiskUsagePanelProps {
  device: Device;
  initialScan: DiskScan;
  initialError?: string;
  requestedPath: string;
  onClose: () => void;
}

export function DiskUsagePanel({ device, initialScan, initialError = "", requestedPath, onClose }: DiskUsagePanelProps) {
  const { t } = usePreferences();
  const [scan, setScan] = useState(initialScan);
  const [error, setError] = useState(initialError);
  const [cancelBusy, setCancelBusy] = useState(false);
  const [drillBusyPath, setDrillBusyPath] = useState("");
  const [selectedPath, setSelectedPath] = useState(initialScan.root?.path ?? initialScan.path);

  useEffect(() => {
    if (!scanActive(scan)) {
      return;
    }
    const timer = window.setTimeout(() => {
      void (async () => {
        try {
          const response = await api<DiskScanResponse>(`/devices/${encodeURIComponent(device.id)}/disk-scans/${encodeURIComponent(scan.id)}`);
          setScan(response.scan);
          setError("");
        } catch (cause) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível atualizar a análise de disco."));
        }
      })();
    }, 800);
    return () => window.clearTimeout(timer);
  }, [device.id, scan, t]);

  useEffect(() => {
    if (scan.root) {
      setSelectedPath((current) => findDiskScanNode(scan.root, current) ? current : scan.root?.path ?? scan.path);
    }
  }, [scan.path, scan.root]);

  const selectedNode = useMemo(() => findDiskScanNode(scan.root, selectedPath) ?? scan.root, [scan.root, selectedPath]);
  const boxes = useMemo(() => {
    if (!selectedNode || scan.state !== "completed") {
      return [] as TreemapBox[];
    }
    const result: TreemapBox[] = [];
    layoutTreemap(selectedNode, 0, 0, 100, 100, 0, result);
    return result;
  }, [scan.state, selectedNode]);

  async function cancelScan() {
    if (!scanActive(scan) || cancelBusy) {
      return;
    }
    setCancelBusy(true);
    try {
      const response = await api<DiskScanResponse>(`/devices/${encodeURIComponent(device.id)}/disk-scans/${encodeURIComponent(scan.id)}/cancel`, { method: "POST" });
      setScan(response.scan);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível cancelar a análise."));
    } finally {
      setCancelBusy(false);
    }
  }

  async function scanChild(path: string) {
    if (scanActive(scan) || drillBusyPath) {
      return;
    }
    setDrillBusyPath(path);
    try {
      const response = await api<DiskScanResponse>(`/devices/${encodeURIComponent(device.id)}/disk-scans`, {
        method: "POST",
        body: { path },
      });
      setScan(response.scan);
      setSelectedPath(response.scan.path);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível iniciar a análise da pasta."));
    } finally {
      setDrillBusyPath("");
    }
  }

  function closePanel() {
    if (scanActive(scan)) {
      void cancelScan();
    }
    onClose();
  }

  const children = selectedNode ? directChildren(selectedNode) : [];
  const other = selectedNode ? nodeOtherItem(selectedNode) : undefined;
  const running = scanActive(scan);

  return (
    <Card className="p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Análise visual de uso de disco")}</h2>
          <p className="mt-1 break-all font-mono text-xs text-slate-500" title={scan.path}>{device.name} • {scan.path || requestedPath}</p>
        </div>
        <div className="flex items-center gap-2">
          <StatusBadge tone={scanTone(scan)}>{scanStatusLabel(scan, t)}</StatusBadge>
          {running ? <Button size="sm" variant="secondary" type="button" loading={cancelBusy} onClick={() => void cancelScan()}>{t("Cancelar análise")}</Button> : null}
          <Button size="sm" variant="secondary" type="button" onClick={closePanel}>{running ? t("Fechar e interromper") : t("Fechar")}</Button>
        </div>
      </div>

      {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
      {scan.error ? <div className="mt-4"><Alert variant="error">{scan.error}</Alert></div> : null}
      {scan.truncated ? <div className="mt-4"><Alert variant="info">{t("A visualização foi limitada pelos guardrails de profundidade, quantidade de entradas e filhos por pasta. Partes menores ou profundas foram agregadas nos blocos de reticências.")}</Alert></div> : null}
      {scan.scan_errors > 0 ? <div className="mt-4"><Alert variant="info">{t("Algumas entradas não puderam ser lidas por permissão, bloqueio ou erro do sistema; elas foram contabilizadas parcialmente.")}</Alert></div> : null}

      <div className="mt-4 grid gap-3 text-xs text-slate-400 sm:grid-cols-2 xl:grid-cols-5">
        <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2"><span className="block text-slate-500">{t("Tamanho")}</span><span className="mt-1 block text-sm font-semibold text-slate-100">{formatBytes(scan.state === "completed" ? scan.total_size_bytes : scan.bytes_scanned)}</span></div>
        <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2"><span className="block text-slate-500">{t("Arquivos")}</span><span className="mt-1 block text-sm font-semibold text-slate-100">{scan.total_files.toLocaleString()}</span></div>
        <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2"><span className="block text-slate-500">{t("Pastas")}</span><span className="mt-1 block text-sm font-semibold text-slate-100">{scan.total_dirs.toLocaleString()}</span></div>
        <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2"><span className="block text-slate-500">{t("Entradas lidas")}</span><span className="mt-1 block text-sm font-semibold text-slate-100">{scan.entries_scanned.toLocaleString()}</span></div>
        <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2"><span className="block text-slate-500">{t("Erros de leitura")}</span><span className="mt-1 block text-sm font-semibold text-slate-100">{scan.scan_errors.toLocaleString()}</span></div>
      </div>

      {running ? (
        <div className="mt-4 rounded-md border border-cyan-500/20 bg-cyan-500/5 px-4 py-3">
          <div className="flex items-center gap-3">
            <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-cyan-300" aria-hidden="true" />
            <div className="min-w-0 flex-1">
              <p className="text-sm text-cyan-100">{t("Analisando estrutura e tamanhos...")}</p>
              <p className="mt-1 truncate font-mono text-xs text-cyan-200/70" title={scan.current_path}>{scan.current_path || scan.path}</p>
            </div>
          </div>
          <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-slate-800">
            <div className="h-full w-1/3 animate-pulse rounded-full bg-cyan-400" />
          </div>
        </div>
      ) : null}

      {scan.state === "completed" && selectedNode ? (
        <div className="mt-4 grid gap-4 xl:grid-cols-[minmax(0,1fr)_22rem]">
          <div className="min-w-0">
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <div className="min-w-0">
                <p className="text-xs uppercase tracking-wide text-slate-500">{t("Visualização proporcional")}</p>
                <p className="truncate font-mono text-xs text-slate-400" title={selectedNode.path}>{selectedNode.path}</p>
              </div>
              {scan.root && selectedNode.path !== scan.root.path ? <Button size="sm" variant="secondary" type="button" onClick={() => setSelectedPath(scan.root?.path ?? scan.path)}>{t("Voltar à raiz da análise")}</Button> : null}
            </div>
            <div className="relative h-96 overflow-hidden rounded-md border border-slate-800 bg-slate-950" aria-label={t("Mapa proporcional de uso de disco")}>
              {boxes.length === 0 ? <EmptyState title={t("Sem tamanho mensurável")} description={t("A pasta analisada não contém arquivos com tamanho significativo.")} /> : null}
              {boxes.map((box) => {
                const area = box.width * box.height;
                const showLabel = area > 1.15 && box.width > 4 && box.height > 4;
                const canDrill = box.node.is_dir && !box.synthetic && Boolean(box.node.children?.length);
                return (
                  <div
                    key={`${box.node.path}-${box.depth}`}
                    role={canDrill ? "button" : undefined}
                    tabIndex={canDrill ? 0 : undefined}
                    title={`${box.node.path}\n${formatBytes(box.node.size_bytes)}${box.node.error_count ? `\n${box.node.error_count} erro(s)` : ""}`}
                    className={`absolute overflow-hidden border border-slate-950/70 text-left ${canDrill ? "cursor-pointer focus:outline-none focus-visible:ring-2 focus-visible:ring-cyan-300" : ""}`}
                    style={{ left: `${box.x}%`, top: `${box.y}%`, width: `${box.width}%`, height: `${box.height}%`, backgroundColor: colorForBox(box), zIndex: box.depth + 1 }}
                    onClick={() => canDrill ? setSelectedPath(box.node.path) : undefined}
                    onKeyDown={(event) => {
                      if (canDrill && (event.key === "Enter" || event.key === " ")) {
                        event.preventDefault();
                        setSelectedPath(box.node.path);
                      }
                    }}
                  >
                    {showLabel ? (
                      <span className="block truncate px-1.5 py-1 text-[11px] font-medium text-slate-100 [text-shadow:0_1px_2px_rgba(0,0,0,0.9)]">
                        {box.synthetic ? t("Outros") : box.node.name} <span className="font-normal text-slate-300">{formatBytes(box.node.size_bytes)}</span>
                      </span>
                    ) : null}
                  </div>
                );
              })}
            </div>
            <p className="mt-2 text-xs text-slate-500">{t("Clique em uma pasta para ampliar a visualização dentro do resultado já coletado. O bloco de reticências agrega itens omitidos pelos limites de visualização.")}</p>
          </div>

          <div className="min-w-0 overflow-hidden rounded-md border border-slate-800">
            <div className="border-b border-slate-800 bg-slate-950/70 px-3 py-2 text-[11px] font-semibold uppercase tracking-wider text-slate-500">{t("Maiores itens")}</div>
            <div className="max-h-96 divide-y divide-slate-800/70 overflow-auto">
              {children.map((child) => (
                <div key={child.path} className="flex items-center gap-2 px-3 py-2">
                  <button type="button" className={`min-w-0 flex-1 text-left ${child.is_dir && child.children?.length ? "hover:text-cyan-200" : ""}`} onClick={() => child.is_dir && child.children?.length ? setSelectedPath(child.path) : undefined}>
                    <span className="block truncate text-sm text-slate-200" title={child.path}>{child.is_dir ? "▸ " : ""}{child.name}</span>
                    <span className="mt-0.5 block text-[11px] text-slate-500">{formatBytes(child.size_bytes)} • {t("{files} arquivos", { files: child.file_count })}{child.error_count ? ` • ${t("{errors} erros", { errors: child.error_count })}` : ""}</span>
                  </button>
                  {child.is_dir ? (
                    <Button size="sm" variant="secondary" type="button" loading={drillBusyPath === child.path} onClick={() => void scanChild(child.path)} disabled={running || Boolean(drillBusyPath)}>
                      {t("Analisar")}
                    </Button>
                  ) : null}
                </div>
              ))}
              {other ? (
                <div className="px-3 py-2">
                  <span className="block text-sm text-slate-300">… {t("Outros agregados")}</span>
                  <span className="mt-0.5 block text-[11px] text-slate-500">{formatBytes(other.size_bytes)} • {t("{files} arquivos", { files: other.file_count })}{other.error_count ? ` • ${t("{errors} erros", { errors: other.error_count })}` : ""}</span>
                </div>
              ) : null}
              {children.length === 0 && !other ? <EmptyState title={t("Nenhum item visível")} description={t("Esta pasta não possui filhos representados no resultado.")} /> : null}
            </div>
          </div>
        </div>
      ) : null}

      {scan.completed_at ? <p className="mt-3 text-xs text-slate-500">{t("Concluída em {time}", { time: formatTimestamp(scan.completed_at) })}</p> : null}
    </Card>
  );
}
