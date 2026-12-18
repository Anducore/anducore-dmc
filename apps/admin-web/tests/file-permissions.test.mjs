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

async function withFilePermissionsPage(callback) {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const module = await vite.ssrLoadModule("/src/pages/FilePermissionsPage.tsx");
    return await callback(module.default, module);
  } finally {
    await vite.close();
  }
}

test("renderiza administração central de exceções RBAC de arquivos", async () => {
  await withFilePermissionsPage((FilePermissionsPage) => {
    const html = renderToStaticMarkup(createElement(FilePermissionsPage));

    assert.match(html, /Permissões de acesso/);
    assert.match(html, /Precedência: exceção por dispositivo individual/);
    assert.match(html, /política base por papel/);
    assert.match(html, /Nova exceção/);
    assert.match(html, /Usuário/);
    assert.match(html, /Escopo/);
    assert.match(html, /Grupo de dispositivos/);
    assert.match(html, /Exceções configuradas/);
    assert.match(html, /Terminal e comandos/);
  });
});


test("limita exceção de escrita herdada por viewer para leitura efetiva", async () => {
  await withFilePermissionsPage((_FilePermissionsPage, module) => {
    assert.equal(module.effectiveOverrideAccess({ user_role: "viewer", access: "write" }), "read");
    assert.equal(module.effectiveOverrideAccess({ user_role: "operator", access: "write" }), "write");
    assert.equal(module.effectiveOverrideAccess({ user_role: "viewer", access: "deny" }), "deny");
  });
});

test("possui traduções em inglês para exceções RBAC de arquivos", () => {
  for (const key of [
    "Permissões de acesso",
    "Leitura e escrita",
    "Somente leitura",
    "Negado",
    "Precedência: exceção por dispositivo individual prevalece sobre exceção por grupo, que prevalece sobre a política base por papel. Quando vários grupos com exceções contiverem o mesmo dispositivo, a mais restritiva vence: negado, depois leitura, depois escrita. Administradores sempre têm acesso completo; políticas de diretórios continuam sendo um limite independente para todos.",
    "A exceção substitui completamente as concessões base por papel para o usuário no escopo escolhido. Viewer pode receber no máximo leitura.",
    "Grupo de dispositivos",
    "Dispositivo individual",
    "Exceções configuradas",
    "Terminal e comandos",
    "Terminal remoto e comandos são permissões independentes e ações de controle. Administradores sempre têm acesso; operator começa sem acesso e pode receber concessão base por dispositivo ou exceção por grupo/dispositivo; viewer não pode receber essas permissões. A precedência é individual, depois grupo mais restritivo, depois política base.",
    "Remover exceção de {username}?",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
