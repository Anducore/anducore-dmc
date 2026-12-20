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
  ];
  for (const key of keys) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
