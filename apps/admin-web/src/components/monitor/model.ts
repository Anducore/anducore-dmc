import type { DeviceDetailResponse, DeviceInventory, DeviceMetrics, UInt64JSON } from "../../types";

export type DashboardTone = "success" | "warning" | "error" | "neutral" | "info";

const toneRank: Record<DashboardTone, number> = {
  neutral: 0,
  info: 1,
  success: 1,
  warning: 2,
  error: 3,
};

export function numericValue(value?: UInt64JSON) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

export function combineTones(...tones: Array<DashboardTone | undefined>): DashboardTone {
  return tones.reduce<DashboardTone>((highest, tone) => {
    if (!tone) {
      return highest;
    }
    return toneRank[tone] > toneRank[highest] ? tone : highest;
  }, "neutral");
}

export function percentTone(value: number | undefined, warningAt: number, errorAt: number): DashboardTone {
  if (value === undefined || !Number.isFinite(value)) {
    return "neutral";
  }
  if (value >= errorAt) {
    return "error";
  }
  if (value >= warningAt) {
    return "warning";
  }
  return "success";
}

function dataTone(hasData: boolean, healthTone: DashboardTone): DashboardTone {
  if (!hasData) {
    return "neutral";
  }
  return healthTone === "neutral" ? "success" : healthTone;
}

export interface StorageVolumeSummary {
  key: string;
  name?: string;
  mountPoint?: string;
  fileSystem?: string;
  totalBytes: number;
  freeBytes: number;
  usedPercent: number;
}

export function buildStorageVolumes(inventory?: DeviceInventory | null, latestMetrics?: DeviceMetrics | null): StorageVolumeSummary[] {
  const usageByMount = new Map<string, NonNullable<DeviceMetrics["disks"]>[number]>();
  for (const disk of latestMetrics?.disks ?? []) {
    if (disk.mountPoint) {
      usageByMount.set(disk.mountPoint, disk);
    }
  }

  const volumes: StorageVolumeSummary[] = [];
  const inventoryDisks = inventory?.disks ?? [];
  if (inventoryDisks.length > 0) {
    for (const disk of inventoryDisks) {
      const usage = disk.mountPoint ? usageByMount.get(disk.mountPoint) : undefined;
      const totalBytes = numericValue(usage?.totalBytes ?? disk.totalBytes);
      const freeBytes = numericValue(usage?.freeBytes ?? disk.freeBytes);
      const usedPercent = usage?.usedPercent ?? (totalBytes > 0 ? ((totalBytes - freeBytes) / totalBytes) * 100 : 0);
      volumes.push({
        key: disk.mountPoint ?? disk.name ?? `volume-${volumes.length}`,
        name: disk.name,
        mountPoint: disk.mountPoint,
        fileSystem: disk.fileSystem,
        totalBytes,
        freeBytes,
        usedPercent,
      });
    }
    return volumes;
  }

  for (const disk of latestMetrics?.disks ?? []) {
    const totalBytes = numericValue(disk.totalBytes);
    const freeBytes = numericValue(disk.freeBytes);
    const usedPercent = disk.usedPercent ?? (totalBytes > 0 ? ((totalBytes - freeBytes) / totalBytes) * 100 : 0);
    volumes.push({
      key: disk.mountPoint ?? `volume-${volumes.length}`,
      mountPoint: disk.mountPoint,
      totalBytes,
      freeBytes,
      usedPercent,
    });
  }
  return volumes;
}

export interface DeviceDashboardModel {
  metricsTimestampMs: number;
  metricsStale: boolean;
  performance: {
    cpuPercent?: number;
    memoryPercent?: number;
    gpuPercent?: number;
    gpuAvailable: boolean;
    tone: DashboardTone;
    cpuTone: DashboardTone;
    memoryTone: DashboardTone;
    gpuTone: DashboardTone;
  };
  storage: {
    volumes: StorageVolumeSummary[];
    volumeCount: number;
    totalBytes: number;
    freeBytes: number;
    criticalVolume?: StorageVolumeSummary;
    tone: DashboardTone;
  };
  network: {
    rxBytesPerSec: number;
    txBytesPerSec: number;
    interfaceCount: number;
    activeInterfaceCount: number;
    hasMetrics: boolean;
    tone: DashboardTone;
  };
  system: {
    uptimeSeconds: number;
    bootTimeMs: number;
    tone: DashboardTone;
  };
  hardware: {
    componentCount: number;
    collectionState?: string;
    missingSourceCount: number;
    tone: DashboardTone;
  };
  sessions: {
    total: number;
    active: number;
    disconnected: number;
    collectionState?: string;
    tone: DashboardTone;
  };
  services: {
    total: number;
    running: number;
    failed: number;
    tone: DashboardTone;
  };
}

export function buildDeviceDashboardModel(detail: DeviceDetailResponse, nowMs = Date.now()): DeviceDashboardModel {
  const latestMetrics = detail.latest_metrics ?? null;
  const inventory = detail.inventory ?? null;
  const metricsTimestampMs = numericValue(latestMetrics?.timestampMs);
  const metricsStale = metricsTimestampMs > 0 && nowMs - metricsTimestampMs > 180_000;
  const staleTone: DashboardTone = metricsStale ? "warning" : "neutral";

  const cpuPercent = latestMetrics?.cpuUsagePercent;
  const memoryTotal = numericValue(latestMetrics?.memoryTotalBytes ?? inventory?.memoryTotalBytes);
  const memoryUsed = numericValue(latestMetrics?.memoryUsedBytes);
  const memoryPercent = latestMetrics?.memoryUsedPercent ?? (latestMetrics && memoryTotal > 0 ? (memoryUsed / memoryTotal) * 100 : undefined);
  const supportedGpus = (latestMetrics?.gpus ?? []).filter((gpu) => gpu.deviceType !== "npu" && gpu.utilizationSupported);
  const gpuPercent = supportedGpus.length > 0 ? Math.max(...supportedGpus.map((gpu) => gpu.utilizationPercent ?? 0)) : undefined;
  const cpuTone = percentTone(cpuPercent, 75, 90);
  const memoryTone = percentTone(memoryPercent, 80, 90);
  const gpuTone = percentTone(gpuPercent, 75, 90);
  const performanceHealth = combineTones(cpuTone, memoryTone, gpuTone);

  const volumes = buildStorageVolumes(inventory, latestMetrics);
  const criticalVolume = volumes.reduce<StorageVolumeSummary | undefined>((critical, volume) => {
    return volume.usedPercent > (critical?.usedPercent ?? -1) ? volume : critical;
  }, undefined);
  const storageHealth = percentTone(criticalVolume?.usedPercent, 85, 95);
  const storageTotalBytes = volumes.reduce((sum, volume) => sum + volume.totalBytes, 0);
  const storageFreeBytes = volumes.reduce((sum, volume) => sum + volume.freeBytes, 0);

  const networkInterfaces = inventory?.networkInterfaces ?? [];
  const activeInterfaceCount = networkInterfaces.filter((networkInterface) => networkInterface.isUp).length;
  const hasNetworkMetrics = Boolean(latestMetrics && (numericValue(latestMetrics.networkRxBytesPerSec) > 0 || numericValue(latestMetrics.networkTxBytesPerSec) > 0 || metricsTimestampMs > 0));

  const timestampMs = numericValue(inventory?.timestampMs);
  const uptimeSeconds = numericValue(inventory?.uptimeSeconds);
  const bootTimeMs = timestampMs > 0 && uptimeSeconds > 0 ? timestampMs - uptimeSeconds * 1000 : 0;

  const hardwareComponents = inventory?.hardware?.components ?? [];
  const hardwareState = inventory?.hardware?.collectionState;
  const hardwareHealth: DashboardTone = hardwareState === "partial" ? "info" : "neutral";

  const sessions = detail.user_sessions?.sessions ?? [];
  const activeSessions = sessions.filter((session) => session.state === "active").length;
  const disconnectedSessions = sessions.filter((session) => session.state === "disconnected").length;
  const sessionsState = detail.user_sessions?.collectionState;
  const sessionsHealth: DashboardTone = sessionsState === "partial" ? "info" : "neutral";

  const services = inventory?.services ?? [];
  const runningServices = services.filter((service) => service.state === "running").length;
  const failedServices = services.filter((service) => service.state === "failed").length;
  const servicesHealth: DashboardTone = failedServices > 0 ? "warning" : "neutral";

  return {
    metricsTimestampMs,
    metricsStale,
    performance: {
      cpuPercent,
      memoryPercent,
      gpuPercent,
      gpuAvailable: gpuPercent !== undefined,
      tone: dataTone(Boolean(latestMetrics), combineTones(performanceHealth, staleTone)),
      cpuTone,
      memoryTone,
      gpuTone,
    },
    storage: {
      volumes,
      volumeCount: volumes.length,
      totalBytes: storageTotalBytes,
      freeBytes: storageFreeBytes,
      criticalVolume,
      tone: dataTone(volumes.length > 0, combineTones(storageHealth, staleTone)),
    },
    network: {
      rxBytesPerSec: numericValue(latestMetrics?.networkRxBytesPerSec),
      txBytesPerSec: numericValue(latestMetrics?.networkTxBytesPerSec),
      interfaceCount: networkInterfaces.length,
      activeInterfaceCount,
      hasMetrics: hasNetworkMetrics,
      tone: dataTone(hasNetworkMetrics || networkInterfaces.length > 0, staleTone),
    },
    system: {
      uptimeSeconds,
      bootTimeMs,
      tone: detail.device.status === "online" ? "success" : detail.device.status === "pending" ? "warning" : detail.device.status === "disabled" ? "error" : "neutral",
    },
    hardware: {
      componentCount: hardwareComponents.length,
      collectionState: hardwareState,
      missingSourceCount: inventory?.hardware?.missingSources?.length ?? 0,
      tone: dataTone(Boolean(inventory?.hardware), hardwareHealth),
    },
    sessions: {
      total: sessions.length,
      active: activeSessions,
      disconnected: disconnectedSessions,
      collectionState: sessionsState,
      tone: dataTone(Boolean(detail.user_sessions), sessionsHealth),
    },
    services: {
      total: services.length,
      running: runningServices,
      failed: failedServices,
      tone: dataTone(services.length > 0, servicesHealth),
    },
  };
}
