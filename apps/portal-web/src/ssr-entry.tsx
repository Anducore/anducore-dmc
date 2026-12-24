import { renderToString } from "react-dom/server";

import App from "./App";
import { PortalLangProvider } from "./lib/i18n";
import type { ContractInitialData } from "./pages/ContractPage";
import { guides } from "./pages/guides-data";

// Entrada SSR usada pelo build para pré-renderizar as páginas públicas do
// site em HTML estático (dist/<path>/index.html), tornando-as legíveis sem
// JavaScript e indexáveis por buscadores. Renderiza sempre em pt-BR, o
// idioma padrão público do portal.
export function renderPage(pathname: string, contract?: ContractInitialData): string {
  return renderToString(
    <PortalLangProvider>
      <App ssrPath={pathname} ssrContract={contract} />
    </PortalLangProvider>,
  );
}

export const guideSlugs = guides.map((guide) => guide.slug);
export const guideMeta = Object.fromEntries(guides.map((guide) => [guide.slug, { title: guide.pt.title, summary: guide.pt.summary }]));
