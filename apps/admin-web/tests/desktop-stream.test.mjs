import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "vite";
import { englishTranslations } from "../src/lib/translations-en.ts";

const testDirectory = path.dirname(fileURLToPath(import.meta.url));
const appRoot = path.resolve(testDirectory, "..");

async function loadPanel() {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/components/DesktopStreamPanel.tsx");
    return module.DesktopStreamPanel;
  } finally {
    await vite.close();
  }
}

function deviceFixture(overrides = {}) {
  return {
    id: "device-1",
    name: "Estação 01",
    status: "online",
    hostname: "estacao-01",
    os_type: "windows",
    os_version: "Windows 11",
    os_arch: "amd64",
    agent_version: "0.4.0",
    last_seen_at: 1_800_000_000_000,
    created_at: 1_800_000_000_000,
    ...overrides,
  };
}

test("renderiza controles de visualização remota com aviso de somente leitura", async () => {
  const Panel = await loadPanel();
  const markup = renderToStaticMarkup(createElement(Panel, { device: deviceFixture() }));
  assert.match(markup, /Iniciar visualização remota/);
  assert.match(markup, /somente leitura nesta etapa/);
  assert.match(markup, /Taxa de quadros/);
  assert.match(markup, /Qualidade/);
});

test("renderiza seleção de monitores para agente Windows compatível", async () => {
  const Panel = await loadPanel();
  const inventory = {
    displays: [
      { name: "Monitor esquerdo", deviceName: String.raw`\\.\DISPLAY1`, resolutionWidth: 1920, resolutionHeight: 1080, positionX: -1920, positionY: 0, scalePercent: 100 },
      { name: "Monitor principal", deviceName: String.raw`\\.\DISPLAY2`, resolutionWidth: 3840, resolutionHeight: 2160, positionX: 0, positionY: 0, scalePercent: 150, primary: true },
    ],
  };
  const markup = renderToStaticMarkup(createElement(Panel, { device: deviceFixture({ agent_version: "0.7.8" }), inventory }));
  assert.match(markup, />Monitor</);
  assert.match(markup, /Monitor primário/);
  assert.match(markup, /Monitor esquerdo/);
  assert.match(markup, /Todos os monitores/);
  assert.match(markup, /5760×2160/);
});

test("oculta seleção de monitores em agentes sem suporte", async () => {
  const Panel = await loadPanel();
  const markup = renderToStaticMarkup(createElement(Panel, { device: deviceFixture({ agent_version: "0.7.7" }) }));
  assert.doesNotMatch(markup, />Monitor</);
});

test("informa requisito de versão para agentes antigos", async () => {
  const Panel = await loadPanel();
  const markup = renderToStaticMarkup(createElement(Panel, { device: deviceFixture({ agent_version: "0.2.31" }) }));
  assert.match(markup, /0\.4\.0 ou superior/);
  assert.doesNotMatch(markup, /Iniciar visualização remota/);
});

test("possui traduções em inglês para visualização remota contínua", () => {
  const keys = [
    "Iniciar visualização remota",
    "Encerrar visualização",
    "Taxa de quadros",
    "Qualidade",
    "Tela cheia",
    "Sessão de visualização encerrada.",
    "A visualização remota exibe a área de trabalho do dispositivo em tempo real, somente leitura nesta etapa. Nenhuma imagem é gravada no servidor ou no navegador.",
    "A visualização remota contínua exige agente na versão 0.4.0 ou superior. Atualize o agente deste dispositivo para usar o recurso.",
    "X11 nativo contínuo (sem dependências)",
    "Portal XDG contínuo (Wayland, modo degradado)",
    "Windows GDI contínuo na sessão interativa",
    "Monitor",
    "Monitor primário",
    "Todos os monitores",
    "primário",
    "Encerre a visualização para selecionar outro monitor. A seleção não muda no meio de uma sessão ativa.",
    "Seleciona qual monitor remoto será visualizado e controlado nesta sessão.",
    "Monitor visualizado/controlado nesta sessão",
  ];
  for (const key of keys) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
