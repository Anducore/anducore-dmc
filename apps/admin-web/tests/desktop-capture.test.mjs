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
    const module = await vite.ssrLoadModule("/src/components/DesktopCapturePanel.tsx");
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

test("renderiza captura estática com aviso de privacidade e sem promessa de controle", async () => {
  const DesktopCapturePanel = await loadPanel();
  const html = renderToStaticMarkup(createElement(DesktopCapturePanel, { device: deviceFixture() }));

  assert.match(html, /Visualização remota da área de trabalho/);
  assert.match(html, /Capturar tela agora/);
  assert.match(html, /não há streaming contínuo nem controle de mouse\/teclado/);
  assert.match(html, /somente em memória por poucos minutos/);
  assert.match(html, /Nenhuma captura disponível/);
});

test("informa requisito de versão para captura de desktop", async () => {
  const DesktopCapturePanel = await loadPanel();
  const html = renderToStaticMarkup(createElement(DesktopCapturePanel, { device: deviceFixture({ agent_version: "0.2.25" }) }));

  assert.match(html, /exige agente 0\.2\.26 ou superior/);
});

test("possui traduções em inglês para captura de desktop", () => {
  for (const key of [
    "Visualização remota da área de trabalho",
    "Captura estática sob demanda",
    "Capturar tela agora",
    "Capturar área de trabalho agora?",
    "Dimensão máxima",
    "Qualidade JPEG",
    "A captura pode revelar documentos, credenciais visíveis, notificações e outras informações confidenciais exibidas na tela do usuário. Confirme que esta visualização é necessária e autorizada. Dependendo da política do servidor, o usuário local será notificado ou precisará autorizar explicitamente.",
    "Captura de desktop exige agente 0.2.26 ou superior. Atualize o agente antes de usar este recurso.",
    "Nenhuma captura disponível",
    "Área de trabalho remota",
    "Capacidades de captura do dispositivo",
    "Método de captura",
    "Automático (recomendado)",
    "Instalar gnome-screenshot",
    "Instalar gnome-screenshot no dispositivo?",
    "Captura nativa X11 (sem dependências)",
    "Sondar novamente",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
