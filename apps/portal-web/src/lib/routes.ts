export type MarketingPageKey = "home" | "security" | "changelog" | "support" | "supportRequest" | "about" | "help" | "pricing" | "contract" | "invite";
export type AccountPage = "overview" | "codes" | "installations" | "downloads" | "billing" | "support" | "account";
export type AuthRouteView = "login" | "signup" | "forgot-password" | "reset-password" | "confirm-email";

export type PortalRoute =
  | { kind: "marketing"; page: MarketingPageKey; version?: string; lang?: string; guide?: string }
  | { kind: "auth"; view: AuthRouteView; token: string }
  | { kind: "account"; page: AccountPage; ticketID?: string }
  | { kind: "admin" };

export function parsePortalRoute(hash: string): PortalRoute {
  const [path, query = ""] = hash.split("?");
  const params = new URLSearchParams(query);
  const token = params.get("token") ?? "";
  const lang = params.get("lang") ?? "";

  if (path.startsWith("#/guias/")) {
    return { kind: "marketing", page: "help", guide: decodeURIComponent(path.slice("#/guias/".length)) };
  }

  if (path.startsWith("#/conta/suporte/")) {
    return { kind: "account", page: "support", ticketID: decodeURIComponent(path.slice("#/conta/suporte/".length)) };
  }

  if (path.startsWith("#/contrato/v/")) {
    return { kind: "marketing", page: "contract", version: decodeURIComponent(path.slice("#/contrato/v/".length)), lang: lang || undefined };
  }

  switch (path) {
    case "#/admin":
      return { kind: "admin" };
    case "#/seguranca":
      return { kind: "marketing", page: "security" };
    case "#/evolucao":
      return { kind: "marketing", page: "changelog" };
    case "#/suporte/solicitacao":
      return { kind: "marketing", page: "supportRequest" };
    case "#/suporte":
      return { kind: "marketing", page: "support" };
    case "#/sobre":
      return { kind: "marketing", page: "about" };
    case "#/convite":
      return { kind: "marketing", page: "invite" };
    case "#/contrato":
      return { kind: "marketing", page: "contract", lang: lang || undefined };
    case "#/guias":
    case "#/ajuda":
      return { kind: "marketing", page: "help" };
    case "#/planos":
      return { kind: "marketing", page: "pricing" };
    case "#/entrar":
      return { kind: "auth", view: "login", token };
    case "#/criar-conta":
      return { kind: "auth", view: "signup", token };
    case "#/solicitar-recuperacao":
      return { kind: "auth", view: "forgot-password", token };
    case "#/recuperar-senha":
      return { kind: "auth", view: "reset-password", token };
    case "#/confirmar-email":
      return { kind: "auth", view: "confirm-email", token };
    case "#/conta/codigos":
    case "#/codigos":
      return { kind: "account", page: "codes" };
    case "#/conta/suporte":
      return { kind: "account", page: "support" };
    case "#/conta/instalacoes":
    case "#/instalacoes":
      return { kind: "account", page: "installations" };
    case "#/conta/downloads":
      return { kind: "account", page: "downloads" };
    case "#/conta/assinaturas":
      return { kind: "account", page: "billing" };
    case "#/conta/dados":
      return { kind: "account", page: "account" };
    case "#/conta":
    case "#/visao-geral":
      return { kind: "account", page: "overview" };
    default:
      return { kind: "marketing", page: "home" };
  }
}

// As rotas públicas usam os mesmos slugs com e sem hash (`/planos` ≡
// `#/planos`). O parser de pathname converte o caminho real em um hash
// equivalente e delega ao parser único, preservando compatibilidade com
// links antigos e com os tokens enviados por e-mail em query string.
export function parsePathnameRoute(pathname: string, search = ""): PortalRoute {
  const normalized = pathname.length > 1 ? pathname.replace(/\/+$/, "") : "/";
  return parsePortalRoute(`#${normalized}${search}`);
}

export function accountPageHash(page: AccountPage): string {
  switch (page) {
    case "codes":
      return "#/conta/codigos";
    case "installations":
      return "#/conta/instalacoes";
    case "downloads":
      return "#/conta/downloads";
    case "billing":
      return "#/conta/assinaturas";
    case "support":
      return "#/conta/suporte";
    case "account":
      return "#/conta/dados";
    default:
      return "#/conta";
  }
}

export function canonicalHashForRoute(route: PortalRoute): string {
  const tokenSuffix = route.kind === "auth" && route.token ? `?token=${encodeURIComponent(route.token)}` : "";
  if (route.kind === "marketing") {
    switch (route.page) {
      case "security": return "#/seguranca";
      case "changelog": return "#/evolucao";
      case "support": return "#/suporte";
      case "supportRequest": return "#/suporte/solicitacao";
      case "about": return "#/sobre";
      case "invite": return "#/convite";
      case "contract": {
        const langSuffix = route.lang ? `?lang=${encodeURIComponent(route.lang)}` : "";
        return route.version ? `#/contrato/v/${encodeURIComponent(route.version)}${langSuffix}` : `#/contrato${langSuffix}`;
      }
      case "help": return route.guide ? `#/guias/${encodeURIComponent(route.guide)}` : "#/guias";
      case "pricing": return "#/planos";
      default: return "#/";
    }
  }
  if (route.kind === "auth") {
    switch (route.view) {
      case "signup": return "#/criar-conta" + tokenSuffix;
      case "forgot-password": return "#/solicitar-recuperacao" + tokenSuffix;
      case "reset-password": return "#/recuperar-senha" + tokenSuffix;
      case "confirm-email": return "#/confirmar-email" + tokenSuffix;
      default: return "#/entrar" + tokenSuffix;
    }
  }
  if (route.kind === "admin") {
    return "#/admin";
  }
  if (route.page === "support" && route.ticketID) {
    return `#/conta/suporte/${encodeURIComponent(route.ticketID)}`;
  }
  return accountPageHash(route.page);
}

export const routeFromHash = parsePortalRoute;
