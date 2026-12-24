// Pré-renderiza as páginas públicas do portal em HTML estático após o build
// Vite (dist/index.html). Cada página vira dist/<path>/index.html e o Caddy
// a serve diretamente — conteúdo legível sem JavaScript e indexável.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { guideMeta, guideSlugs, renderPage } from "../dist-ssr/ssr-entry.js";

const appDir = dirname(dirname(fileURLToPath(import.meta.url)));
const distDir = join(appDir, "dist");
const origin = process.env.PORTAL_ORIGIN ?? "https://portal.anducore.com";

const brand = "Anducore DMC";
const defaultTitle = `${brand} — Device Management Center`;

const pages = [
  {
    path: "/",
    title: defaultTitle,
    description:
      "Anducore DMC: plataforma self-hosted para administração, operação remota, licenciamento e distribuição segura de agentes e servidores.",
  },
  {
    path: "/sobre",
    title: `Sobre — ${brand}`,
    description: "Quem está por trás do Anducore DMC: trajetória, motivação e o modelo self-hosted que mantém seus dados sob seu controle.",
  },
  {
    path: "/planos",
    title: `Planos — ${brand}`,
    description: "Licenciamento self-hosted do Anducore DMC: franquia gratuita de 5 dispositivos por instalação e planos comerciais por dispositivo.",
  },
  {
    path: "/seguranca",
    title: `Segurança e privacidade — ${brand}`,
    description: "Modelo de segurança do Anducore DMC: dados operacionais na sua infraestrutura, telemetria mínima de licenciamento e conformidade LGPD.",
  },
  {
    path: "/evolucao",
    title: `Evolução do produto — ${brand}`,
    description: "Registro público de evolução do Anducore DMC: o que muda em cada versão do servidor, agentes e portal.",
  },
  {
    path: "/suporte",
    title: `Suporte — ${brand}`,
    description: "Canais de suporte do Anducore DMC: categorias de atendimento, checklist de diagnóstico e contato direto.",
  },
  {
    path: "/suporte/solicitacao",
    title: `Solicitação de suporte — ${brand}`,
    description: "Abra uma solicitação de suporte do Anducore DMC ou peça uma chave de ativação adicional para avaliação.",
  },
  {
    path: "/guias",
    title: `Guias — ${brand}`,
    description: "Central de guias do Anducore DMC: instalação, ativação, licenciamento e operação do servidor self-hosted.",
  },
  {
    path: "/ajuda",
    title: `Ajuda — ${brand}`,
    description: "Central de ajuda do Anducore DMC: guias de instalação, ativação, licenciamento e operação do servidor self-hosted.",
  },
  {
    path: "/contrato",
    title: `Contrato (EULA) — ${brand}`,
    description: "Termos contratuais do Anducore DMC: versão vigente do EULA e histórico de versões publicadas.",
  },
  // Página de convite do beta: pública por link direto, mas fora da navegação,
  // do sitemap e do índice de buscadores (noindex).
  {
    path: "/convite",
    title: `Convite — Beta fechado — ${brand}`,
    description: "Você foi convidado para o beta fechado do Anducore DMC: franquia gratuita de 5 dispositivos, console completo e suporte direto com o desenvolvedor.",
    noindex: true,
  },
];

for (const slug of guideSlugs) {
  const meta = guideMeta[slug] ?? {};
  pages.push({
    path: `/guias/${slug}`,
    title: `${meta.title ?? "Guia"} — ${brand}`,
    description: meta.summary ?? "Guia do Anducore DMC.",
  });
}

function escapeHtml(value) {
  return String(value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

async function fetchContract() {
  try {
    const indexResponse = await fetch(`${origin}/api/v1/contracts/eula`);
    if (!indexResponse.ok) {
      throw new Error(`índice contratual HTTP ${indexResponse.status}`);
    }
    const index = await indexResponse.json();
    const target = index.current_version || index.versions?.[0]?.version;
    if (!target) {
      return null;
    }
    const versionResponse = await fetch(`${origin}/api/v1/contracts/eula/versions/${encodeURIComponent(target)}?lang=pt-BR`);
    if (!versionResponse.ok) {
      throw new Error(`versão contratual HTTP ${versionResponse.status}`);
    }
    const result = await versionResponse.json();
    return { index, document: result.document, currentVersion: result.current_version };
  } catch (cause) {
    console.warn(`[prerender] contrato não pré-renderizado (${cause?.message ?? cause}); página segue dinâmica`);
    return null;
  }
}

const template = readFileSync(join(distDir, "index.html"), "utf8");
// O shell original (raiz vazia) fica em app.html: o Caddy o usa como fallback
// para rotas não pré-renderizadas, evitando exibir o HTML da home em paths
// que o SPA resolve client-side (ex.: /entrar, /conta).
writeFileSync(join(distDir, "app.html"), template);
const contract = await fetchContract();
const urls = [];

for (const page of pages) {
  const body = renderPage(page.path, contract);
  const canonical = `${origin}${page.path === "/" ? "/" : page.path}`;
  let html = template.replace('<div id="root"></div>', `<div id="root">${body}</div>`);
  html = html.replace(/<title>[^<]*<\/title>/, `<title>${escapeHtml(page.title)}</title>`);
  html = html.replace(
    /<meta name="description" content="[^"]*" \/>/,
    `<meta name="description" content="${escapeHtml(page.description)}" />`,
  );
  html = html.replace(
    "</head>",
    `    <link rel="canonical" href="${canonical}" />\n` +
      (page.noindex ? `    <meta name="robots" content="noindex, nofollow" />\n` : "") +
      `    <meta property="og:type" content="website" />\n` +
      `    <meta property="og:site_name" content="Anducore DMC" />\n` +
      `    <meta property="og:title" content="${escapeHtml(page.title)}" />\n` +
      `    <meta property="og:description" content="${escapeHtml(page.description)}" />\n` +
      `    <meta property="og:url" content="${canonical}" />\n` +
      `    <meta property="og:image" content="${origin}/showcase/console-dispositivos.jpg" />\n` +
      `  </head>`,
  );

  const outFile = page.path === "/" ? join(distDir, "index.html") : join(distDir, page.path, "index.html");
  mkdirSync(dirname(outFile), { recursive: true });
  writeFileSync(outFile, html);
  if (!page.noindex) {
    urls.push(page.path);
  }
  console.log(`[prerender] ${page.path}`);
}

const lastmod = new Date().toISOString().slice(0, 10);
const sitemap =
  `<?xml version="1.0" encoding="UTF-8"?>\n` +
  `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n` +
  urls.map((path) => `  <url><loc>${origin}${path}</loc><lastmod>${lastmod}</lastmod></url>`).join("\n") +
  `\n</urlset>\n`;
writeFileSync(join(distDir, "sitemap.xml"), sitemap);
console.log(`[prerender] sitemap.xml com ${urls.length} URLs`);
