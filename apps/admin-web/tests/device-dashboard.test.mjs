import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "vite";
import { buildDeviceDashboardModel, percentTone } from "../src/components/monitor/model.ts";
import { englishTranslations } from "../src/lib/translations-en.ts";

const testDirectory = path.dirname(fileURLToPath(import.meta.url));
const appRoot = path.resolve(testDirectory, "..");

async function withChartModule(callback) {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/components/monitor/charts.tsx");
    return await callback(module);
  } finally {
    await vite.close();
  }
}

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

test("calcula a janela temporal real das amostras exibidas", async () => {
  await withChartModule(({ buildMetricsTimeScale, formatCompactDuration }) => {
    const start = 1_800_000_000_000;
    const samples = Array.from({ length: 60 }, (_, index) => ({ timestampMs: start + index * 60_000 }));
    const scale = buildMetricsTimeScale(samples);

    assert.equal(scale.sampleCount, 60);
    assert.equal(scale.timestampedSampleCount, 60);
    assert.equal(scale.durationMs, 59 * 60_000);
    assert.equal(formatCompactDuration(scale.durationMs), "59 min");
  });
});

test("renderiza contagem, duração e extremos da escala temporal no gráfico", async () => {
  await withChartModule(({ TrendChart }) => {
    const start = 1_800_000_000_000;
    const oldestFirst = Array.from({ length: 60 }, (_, index) => ({
      timestampMs: start + index * 60_000,
      cpuUsagePercent: 10 + index,
    }));
    const metricsNewestFirst = [...oldestFirst].reverse();
    const originalDocument = globalThis.document;
    globalThis.document = { documentElement: { lang: "pt-BR" } };
    let html = "";
    try {
      html = renderToStaticMarkup(createElement(TrendChart, {
        label: "Uso de CPU — amostras recentes",
        metrics: metricsNewestFirst,
        series: [{ label: "CPU", color: "#00ffff", selectValue: (metric) => metric.cpuUsagePercent }],
      }));
    } finally {
      globalThis.document = originalDocument;
    }

    const endpointFormat = new Intl.DateTimeFormat("pt-BR", { hour: "2-digit", minute: "2-digit" });
    assert.ok(html.includes(endpointFormat.format(new Date(start))), html);
    assert.ok(html.includes(endpointFormat.format(new Date(start + 59 * 60_000))), html);
    assert.ok(html.includes("60 amostras • 59 min"), html);
    assert.match(html, /polyline/);
  });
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
    "{count} amostras • {duration}",
    "{count} amostras",
    "Escala temporal indisponível",
    "Ver novidades da versão",
    "Nenhum serviço com falha reportado",
    "Resumo atual",
    "Valores mais recentes reportados pelo agente.",
    "Memória usada não informada",
    "{count} com falha",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
