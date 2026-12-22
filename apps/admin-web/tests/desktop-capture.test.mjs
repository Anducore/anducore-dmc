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

async function loadButton() {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/components/DesktopCaptureButton.tsx");
    return module.default;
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
    agent_version: "0.2.26",
    last_seen_at: 1_800_000_000_000,
    created_at: 1_800_000_000_000,
    ...overrides,
  };
}

test("renderiza botão de captura com promessa de download direto sem exibição na página", async () => {
  const DesktopCaptureButton = await loadButton();
  const html = renderToStaticMarkup(createElement(DesktopCaptureButton, { device: deviceFixture() }));

  assert.match(html, /Capturar tela/);
  assert.match(html, /baixa o arquivo JPEG diretamente neste computador, sem exibição na página/);
  assert.match(html, /política de consentimento local/);
});

test("não renderiza botão para agente sem suporte à captura", async () => {
  const DesktopCaptureButton = await loadButton();
  const html = renderToStaticMarkup(createElement(DesktopCaptureButton, { device: deviceFixture({ agent_version: "0.2.25" }) }));

  assert.equal(html, "");
});

test("não renderiza botão para plataforma sem suporte à captura", async () => {
  const DesktopCaptureButton = await loadButton();
  const html = renderToStaticMarkup(createElement(DesktopCaptureButton, { device: deviceFixture({ os_type: "darwin" }) }));

  assert.equal(html, "");
});

test("botão de captura fica desabilitado com dispositivo offline", async () => {
  const DesktopCaptureButton = await loadButton();
  const html = renderToStaticMarkup(createElement(DesktopCaptureButton, { device: deviceFixture({ status: "offline" }) }));

  assert.match(html, /Capturar tela/);
  assert.match(html, /disabled/);
});

test("possui traduções em inglês para captura de desktop", () => {
  for (const key of [
    "Capturar tela",
    "Capturando...",
    "Captura baixada",
    "Captura a área de trabalho agora e baixa o arquivo JPEG diretamente neste computador, sem exibição na página. Segue a política de consentimento local e é auditado.",
    "Disponível com o dispositivo online e agente 0.2.26 ou superior.",
    "A captura não pôde ser concluída neste dispositivo.",
    "Não foi possível solicitar a captura de desktop.",
    "Instalar gnome-screenshot",
    "Instalar gnome-screenshot no dispositivo",
    "Em sessões GNOME/Wayland sem ferramenta de captura, o agente pode instalar o pacote gnome-screenshot pelo apt. A instalação altera o sistema do dispositivo e é auditada.",
    "gnome-screenshot instalado. Tente a captura novamente.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
