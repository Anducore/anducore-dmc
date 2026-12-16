import test from "node:test";
import assert from "node:assert/strict";
import { buildDeviceDashboardModel, percentTone } from "../src/components/monitor/model.ts";
import { englishTranslations } from "../src/lib/translations-en.ts";

function detailFixture(now) {
  return {
    device: {
      id: "device-1",
      name: "Estação 01",
      status: "online",
      hostname: "estacao-01",
      os_type: "windows",
      os_version: "Windows 11",
      os_arch: "amd64",
      agent_version: "0.2.14",
      last_seen_at: now,
      created_at: now,
    },
    inventory: {
      timestampMs: now,
      architecture: "amd64",
      cpuModel: "CPU de teste",
      cpuLogicalCores: 8,
      memoryTotalBytes: 16 * 1024 ** 3,
      uptimeSeconds: 3600,
      disks: [
        { name: "Disco 0", mountPoint: "C:", fileSystem: "NTFS", totalBytes: 100, freeBytes: 2 },
        { name: "Disco 1", mountPoint: "D:", fileSystem: "NTFS", totalBytes: 100, freeBytes: 60 },
      ],
      networkInterfaces: [
        { name: "Ethernet", isUp: true },
        { name: "VPN", isUp: false },
      ],
      services: [
        { name: "svc-ok", state: "running" },
        { name: "svc-failed", state: "failed" },
      ],
      hardware: {
        collectionState: "partial",
        missingSources: ["fonte-x"],
        components: [{ category: "cpu", name: "CPU de teste" }],
      },
    },
    latest_metrics: {
      timestampMs: now - 30_000,
      cpuUsagePercent: 95,
      memoryTotalBytes: 100,
      memoryUsedBytes: 85,
      memoryUsedPercent: 85,
      disks: [
        { mountPoint: "C:", totalBytes: 100, freeBytes: 2, usedPercent: 98 },
        { mountPoint: "D:", totalBytes: 100, freeBytes: 60, usedPercent: 40 },
      ],
      networkRxBytesPerSec: 2048,
      networkTxBytesPerSec: 1024,
      gpus: [{ name: "GPU de teste", deviceType: "gpu", utilizationSupported: true, utilizationPercent: 50 }],
    },
    metrics: [],
    user_sessions: {
      collectionState: "partial",
      sessions: [
        { username: "ana", state: "active" },
        { username: "bruno", state: "disconnected" },
      ],
    },
  };
}

test("resume corretamente saúde, capacidade e contagens do dashboard do dispositivo", () => {
  const now = 1_800_000_000_000;
  const model = buildDeviceDashboardModel(detailFixture(now), now);

  assert.equal(model.performance.cpuPercent, 95);
  assert.equal(model.performance.tone, "error");
  assert.equal(model.storage.volumeCount, 2);
  assert.equal(model.storage.criticalVolume.mountPoint, "C:");
  assert.equal(model.storage.criticalVolume.usedPercent, 98);
  assert.equal(model.storage.tone, "error");
  assert.equal(model.storage.totalBytes, 200);
  assert.equal(model.storage.freeBytes, 62);
  assert.equal(model.network.activeInterfaceCount, 1);
  assert.equal(model.network.interfaceCount, 2);
  assert.equal(model.hardware.componentCount, 1);
  assert.equal(model.hardware.tone, "info");
  assert.equal(model.sessions.active, 1);
  assert.equal(model.sessions.disconnected, 1);
  assert.equal(model.sessions.tone, "info");
  assert.equal(model.services.running, 1);
  assert.equal(model.services.failed, 1);
  assert.equal(model.services.tone, "warning");
});

test("marca métricas antigas como atenção sem esconder dados operacionais", () => {
  const now = 1_800_000_000_000;
  const detail = detailFixture(now);
  detail.latest_metrics.timestampMs = now - 240_000;
  detail.latest_metrics.cpuUsagePercent = 20;
  detail.latest_metrics.memoryUsedPercent = 40;
  detail.latest_metrics.disks = [{ mountPoint: "C:", totalBytes: 100, freeBytes: 60, usedPercent: 40 }];
  const model = buildDeviceDashboardModel(detail, now);

  assert.equal(model.metricsStale, true);
  assert.equal(model.performance.tone, "warning");
  assert.equal(model.storage.tone, "warning");
  assert.equal(model.network.tone, "warning");
});

test("usa volumes das métricas quando o inventário de discos ainda não existe", () => {
  const now = 1_800_000_000_000;
  const detail = detailFixture(now);
  detail.inventory.disks = [];
  const model = buildDeviceDashboardModel(detail, now);

  assert.equal(model.storage.volumeCount, 2);
  assert.equal(model.storage.criticalVolume.mountPoint, "C:");
  assert.equal(model.storage.criticalVolume.usedPercent, 98);
});

test("classifica percentuais operacionais por severidade", () => {
  assert.equal(percentTone(undefined, 80, 90), "neutral");
  assert.equal(percentTone(50, 80, 90), "success");
  assert.equal(percentTone(85, 80, 90), "warning");
  assert.equal(percentTone(95, 80, 90), "error");
});

test("possui traduções em inglês para o dashboard expansível do dispositivo", () => {
  for (const key of [
    "Visão geral do dispositivo",
    "Desempenho",
    "Armazenamento",
    "Rede",
    "Sistema",
    "Hardware e periféricos",
    "Usuários e sessões",
    "Serviços",
    "Inicialização",
    "Programas de inicialização",
    "Volume mais crítico",
    "{count} volumes",
    "{active}/{total} interfaces ativas",
    "Tráfego de rede — amostras recentes",
    "Dados desatualizados",
    "Crítico",
    "Atenção",
    "Expandir",
    "Recolher",
    "Última métrica",
    "Sem dados de métricas ainda.",
    "Nenhum serviço com falha reportado",
    "Resumo atual",
    "Valores mais recentes reportados pelo agente.",
    "Memória usada não informada",
    "{count} com falha",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
