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

async function loadSection() {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/components/monitor/sections/DeviceLockSection.tsx");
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
    agent_version: "0.2.19",
    last_seen_at: 1_800_000_000_000,
    created_at: 1_800_000_000_000,
    ...overrides,
  };
}

test("renderiza bloqueio básico e desabilita desbloqueio no Windows", async () => {
  const DeviceLockSection = await loadSection();
  const html = renderToStaticMarkup(createElement(DeviceLockSection, { device: deviceFixture() }));

  assert.match(html, /Bloqueio remoto básico/);
  assert.match(html, /Bloquear agora/);
  assert.match(html, /Desbloquear/);
  assert.match(html, /não é anti-roubo/);
  assert.match(html, /não existe mecanismo legítimo equivalente sem credenciais/);
  assert.match(html, /Desbloquear<\/button>/);
  assert.match(html, /<button[^>]*disabled=""[^>]*title="Disponível somente em Linux nesta etapa\."/);
});

test("mantém desbloqueio disponível para Linux compatível", async () => {
  const DeviceLockSection = await loadSection();
  const html = renderToStaticMarkup(createElement(DeviceLockSection, { device: deviceFixture({ os_type: "linux", os_version: "Ubuntu 24.04" }) }));

  const unlockButton = html.match(/<button[^>]*>Desbloquear<\/button>/)?.[0] ?? "";
  assert.ok(unlockButton);
  assert.doesNotMatch(unlockButton, /disabled=""/);
  assert.doesNotMatch(html, /title="Disponível somente em Linux nesta etapa\."/);
});

test("informa requisito de versão para agentes antigos", async () => {
  const DeviceLockSection = await loadSection();
  const html = renderToStaticMarkup(createElement(DeviceLockSection, { device: deviceFixture({ agent_version: "0.2.18" }) }));

  assert.match(html, /Requer agente 0\.2\.19 ou superior/);
});

test("possui traduções em inglês para bloqueio remoto básico", () => {
  for (const key of [
    "Bloqueio remoto",
    "Bloqueio remoto básico",
    "Ação controlada",
    "Solicite bloqueio ou desbloqueio legítimo de sessões gráficas, com confirmação e auditoria. Requer agente 0.2.19+.",
    "Este recurso não é anti-roubo, não contorna credenciais e não garante bloqueio contínuo. Ele apenas envia o mecanismo legítimo da plataforma uma vez e registra a ação em auditoria.",
    "Bloquear agora",
    "Desbloquear",
    "Bloquear sessões gráficas agora?",
    "Desbloquear sessões gráficas agora?",
    "Requer agente 0.2.19 ou superior. Atualize o agente para usar bloqueio remoto básico.",
    "No Windows, o desbloqueio precisa ser feito localmente pelo usuário. O botão de desbloqueio fica indisponível porque não existe mecanismo legítimo equivalente sem credenciais.",
    "Sessões afetadas",
    "Operações ficam disponíveis no servidor por até dez minutos e depois expiram da memória.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
