import { useMemo } from "react";
import { formatBytes, formatPercent, formatTimestamp } from "../../../lib/format";
import { usePreferences } from "../../../lib/preferences";
import { storageMediaTypeLabelKey } from "../../../lib/storage-media";
import type { DeviceDetailResponse } from "../../../types";
import { DataTable, TableHead, TableRow, Td, Th } from "../../ui";
import { UsageBar } from "../charts";
import { buildStorageVolumes, numericValue, percentTone } from "../model";
import { DetailBlock, EmptyDetail } from "../shared";

export default function StorageSection({ detail }: { detail: DeviceDetailResponse }) {
  const { t } = usePreferences();
  const inventory = detail.inventory ?? null;
  const latestMetrics = detail.latest_metrics ?? null;
  const volumes = useMemo(() => buildStorageVolumes(inventory, latestMetrics), [inventory, latestMetrics]);
  const storageTypeByMount = useMemo(() => {
    const values = new Map<string, string>();
    for (const device of inventory?.storageDevices ?? []) {
      for (const mountPoint of device.mountPoints ?? []) {
        if (mountPoint && !values.has(mountPoint)) {
          values.set(mountPoint, device.mediaType ?? "unknown");
        }
      }
    }
    return values;
  }, [inventory]);

  return (
    <div className="space-y-4">
      <DetailBlock
        title={t("Volumes")}
        description={t("Capacidade e uso dos volumes fixos reportados pelo agente.")}
        actions={latestMetrics?.timestampMs ? <p className="text-xs text-slate-500">{t("Métricas em {time}", { time: formatTimestamp(numericValue(latestMetrics.timestampMs)) })}</p> : undefined}
      >
        {volumes.length === 0 ? (
          <EmptyDetail>{t("Nenhum disco foi reportado ainda.")}</EmptyDetail>
        ) : (
          <div className="grid gap-3 xl:grid-cols-2">
            {volumes.map((volume) => {
              const mediaType = volume.mountPoint ? storageTypeByMount.get(volume.mountPoint) : undefined;
              return (
                <div key={volume.key} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                    <div className="min-w-0">
                      <h4 className="break-words font-medium text-slate-100">{volume.mountPoint ?? volume.name ?? t("Volume")}</h4>
                      <p className="break-words text-xs text-slate-500">
                        {[volume.name, volume.fileSystem, mediaType ? t(storageMediaTypeLabelKey(mediaType)) : undefined].filter(Boolean).join(" • ") || "—"}
                      </p>
                    </div>
                    <span className="whitespace-nowrap text-sm text-slate-300">{formatBytes(volume.totalBytes - volume.freeBytes)} / {formatBytes(volume.totalBytes)} • {formatPercent(volume.usedPercent)}</span>
                  </div>
                  <div className="mt-3"><UsageBar value={volume.usedPercent} tone={percentTone(volume.usedPercent, 85, 95)} /></div>
                  <p className="mt-2 text-xs text-slate-500">{t("Livre: {size}", { size: formatBytes(volume.freeBytes) })}</p>
                </div>
              );
            })}
          </div>
        )}
      </DetailBlock>

      {(inventory?.storageDevices?.length ?? 0) > 0 ? (
        <DetailBlock title={t("Dispositivos físicos")}>
          <DataTable minWidth="40rem">
            <TableHead>
              <tr>
                <Th>{t("Dispositivo")}</Th>
                <Th>{t("Tipo")}</Th>
                <Th>{t("Barramento")}</Th>
                <Th>{t("Capacidade")}</Th>
                <Th>{t("Volumes")}</Th>
              </tr>
            </TableHead>
            <tbody className="divide-y divide-slate-800">
              {inventory?.storageDevices?.map((storageDevice, index) => (
                <TableRow key={`${storageDevice.devicePath ?? "device"}-${index}`}>
                  <Td className="break-words font-medium text-slate-100">
                    {storageDevice.name || t("Dispositivo desconhecido")}
                    <span className="block font-mono text-xs font-normal text-slate-500">{storageDevice.devicePath || "—"}</span>
                  </Td>
                  <Td className="whitespace-nowrap text-slate-300">{t(storageMediaTypeLabelKey(storageDevice.mediaType))}</Td>
                  <Td className="whitespace-nowrap uppercase text-xs text-slate-400">{storageDevice.busType && storageDevice.busType !== "unknown" ? storageDevice.busType : "—"}</Td>
                  <Td className="whitespace-nowrap text-slate-300">{numericValue(storageDevice.sizeBytes) > 0 ? formatBytes(storageDevice.sizeBytes) : "—"}</Td>
                  <Td className="break-words text-xs text-slate-400">{(storageDevice.mountPoints ?? []).length > 0 ? storageDevice.mountPoints?.join(", ") : "—"}</Td>
                </TableRow>
              ))}
            </tbody>
          </DataTable>
        </DetailBlock>
      ) : null}
    </div>
  );
}
