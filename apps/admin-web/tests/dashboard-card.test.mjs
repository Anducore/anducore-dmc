import test from "node:test";
import assert from "node:assert/strict";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { createServer } from "vite";

const testDirectory = path.dirname(fileURLToPath(import.meta.url));
const appRoot = path.resolve(testDirectory, "..");

async function withDashboardCard(callback) {
  const vite = await createServer({
    root: appRoot,
    logLevel: "silent",
    appType: "custom",
    server: { middlewareMode: true },
  });
  try {
    const { default: DashboardCard } = await vite.ssrLoadModule("/src/components/monitor/DashboardCard.tsx");
    return await callback(DashboardCard);
  } finally {
    await vite.close();
  }
}

function renderCard(DashboardCard, expanded) {
  return renderToStaticMarkup(createElement(
    DashboardCard,
    {
      id: "device-test",
      title: "Desempenho",
      icon: "activity",
      tone: "neutral",
      summary: createElement("div", null, "Resumo do teste"),
      expanded,
      onToggle: () => undefined,
    },
    createElement("div", null, "Detalhe do teste"),
  ));
}

test("mantém o resumo acessível quando o cartão está recolhido", async () => {
  await withDashboardCard((DashboardCard) => {
    const html = renderCard(DashboardCard, false);

    assert.match(html, /Resumo do teste/);
    assert.match(html, /aria-describedby="device-test-summary"/);
    assert.match(html, /grid-rows-\[1fr\]/);
    assert.doesNotMatch(html, /id="device-test-summary"[^>]*aria-hidden="true"/);
  });
});

test("oculta o resumo visual e semanticamente quando o cartão está expandido", async () => {
  await withDashboardCard((DashboardCard) => {
    const html = renderCard(DashboardCard, true);

    assert.match(html, /Detalhe do teste/);
    assert.match(html, /id="device-test-summary"[^>]*aria-hidden="true"/);
    assert.match(html, /grid-rows-\[0fr\]/);
    assert.doesNotMatch(html, /aria-describedby="device-test-summary"/);
  });
});
