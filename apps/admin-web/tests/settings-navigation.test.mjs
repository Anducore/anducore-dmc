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

async function withSettingsPage(callback) {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/pages/SettingsPage.tsx");
    return await callback(module);
  } finally {
    await vite.close();
  }
}

test("exibe o hub com as quatro áreas de configuração para administradores", async () => {
  await withSettingsPage(({ default: SettingsPage }) => {
    const html = renderToStaticMarkup(createElement(SettingsPage, { isAdmin: true, currentUserId: "user-1" }));

    for (const path of ["preferencias", "conta", "servidor", "atualizacoes"]) {
      assert.match(html, new RegExp(`href="#/configuracoes/${path}"`));
    }
    // Usuários locais deixou de ser área das configurações — virou página
    // independente no menu lateral.
    assert.doesNotMatch(html, /href="#\/configuracoes\/usuarios"/);
    assert.match(html, /Escolha uma área de configuração/);
    assert.doesNotMatch(html, /Senha atual/);
  });
});

test("oculta áreas administrativas no hub de usuários sem papel admin", async () => {
  await withSettingsPage(({ default: SettingsPage }) => {
    const html = renderToStaticMarkup(createElement(SettingsPage, { isAdmin: false, currentUserId: "user-1" }));

    assert.match(html, /href="#\/configuracoes\/preferencias"/);
    assert.match(html, /href="#\/configuracoes\/conta"/);
    assert.doesNotMatch(html, /href="#\/configuracoes\/usuarios"/);
    assert.doesNotMatch(html, /href="#\/configuracoes\/servidor"/);
    assert.doesNotMatch(html, /href="#\/configuracoes\/atualizacoes"/);
  });
});

test("página independente de usuários locais renderiza o painel de administração", async () => {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/pages/LocalUsersPage.tsx");
    const html = renderToStaticMarkup(createElement(module.default, { currentUserId: "user-1" }));
    assert.match(html, /Usuários locais/);
  } finally {
    await vite.close();
  }
});

test("renderiza uma área específica com botão para voltar ao hub", async () => {
  await withSettingsPage(({ default: SettingsPage }) => {
    const html = renderToStaticMarkup(createElement(SettingsPage, { isAdmin: true, currentUserId: "user-1", section: "account" }));

    assert.match(html, /href="#\/configuracoes"/);
    assert.match(html, /Voltar para configurações/);
    assert.match(html, /Conta local/);
    assert.doesNotMatch(html, /Escolha uma área de configuração/);
  });
});

test("reconhece somente caminhos válidos de áreas", async () => {
  await withSettingsPage(({ settingsSectionFromPath }) => {
    assert.equal(settingsSectionFromPath("preferencias"), "preferences");
    assert.equal(settingsSectionFromPath("atualizacoes"), "updates");
    assert.equal(settingsSectionFromPath("inexistente"), undefined);
  });
});

test("possui traduções em inglês para a navegação das configurações", () => {
  for (const key of [
    "Atualizações",
    "Voltar para configurações",
    "Escolha uma área de configuração para ver somente as opções relacionadas.",
    "Esta área de configuração está disponível somente para administradores.",
    "Controle a atualização automática dos agentes e acompanhe novas versões do servidor.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
