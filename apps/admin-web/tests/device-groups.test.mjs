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

async function withViteModule(modulePath, callback) {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule(modulePath);
    return await callback(module);
  } finally {
    await vite.close();
  }
}

test("renderiza gestão de grupos com formulário administrativo", async () => {
  await withViteModule("/src/pages/GroupsPage.tsx", (module) => {
    const GroupsPage = module.default;
    const html = renderToStaticMarkup(createElement(GroupsPage, { isAdmin: true }));

    assert.match(html, /Grupos de dispositivos/);
    assert.match(html, /Novo grupo/);
    assert.match(html, /Criar grupo/);
    assert.match(html, /Grupos configurados/);
    assert.match(html, /Carregando grupos/);
    assert.match(html, /exceções por grupo configuradas em Permissões de arquivos/);
  });
});

test("renderiza grupos em modo somente leitura para usuário operacional", async () => {
  await withViteModule("/src/pages/GroupsPage.tsx", (module) => {
    const GroupsPage = module.default;
    const html = renderToStaticMarkup(createElement(GroupsPage, { isAdmin: false }));

    assert.match(html, /Somente administradores podem criar, alterar ou excluir grupos/);
    assert.doesNotMatch(html, /Novo grupo/);
    assert.doesNotMatch(html, /Criar grupo/);
  });
});

test("aplica filtro many-to-many por grupo e dispositivos sem grupo", async () => {
  await withViteModule("/src/pages/DevicesPage.tsx", (module) => {
    const { deviceMatchesGroupFilter } = module;
    const device = {
      id: "device-1",
      name: "Estação 01",
      status: "online",
      created_at: 1,
      groups: [{ id: "grp-a", name: "Matriz" }, { id: "grp-b", name: "Suporte" }],
    };
    const ungrouped = { ...device, id: "device-2", groups: [] };

    assert.equal(deviceMatchesGroupFilter(device, "all"), true);
    assert.equal(deviceMatchesGroupFilter(device, "grp-a"), true);
    assert.equal(deviceMatchesGroupFilter(device, "grp-b"), true);
    assert.equal(deviceMatchesGroupFilter(device, "grp-c"), false);
    assert.equal(deviceMatchesGroupFilter(device, "ungrouped"), false);
    assert.equal(deviceMatchesGroupFilter(ungrouped, "ungrouped"), true);
    assert.equal(deviceMatchesGroupFilter(ungrouped, "grp-a"), false);
  });
});

test("possui traduções em inglês para grupos de dispositivos", () => {
  for (const key of [
    "Grupos de dispositivos",
    "Grupos",
    "Organize dispositivos em grupos manuais usados como escopo das exceções de acesso por grupo.",
    "As associações são manuais e many-to-many. Elas definem quais dispositivos recebem as exceções por grupo configuradas em Permissões de arquivos.",
    "Novo grupo",
    "Nome do grupo",
    "Descrição",
    "Criar grupo",
    "Grupos configurados",
    "Gerenciar membros",
    "Ver membros",
    "Salvar associações",
    "Excluir grupo {name}?",
    "Sem grupo",
    "Grupo: todos",
    "{count} dispositivo(s)",
    "Somente administradores podem criar, alterar ou excluir grupos e associações.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
