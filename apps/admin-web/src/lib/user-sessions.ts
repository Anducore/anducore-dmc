export interface UserSessionIdentity {
  username?: string;
  domain?: string;
}

export function userSessionDisplayName(session: UserSessionIdentity) {
  const username = session.username?.trim() || "—";
  const domain = session.domain?.trim();
  return domain ? domain + "\\" + username : username;
}

export function userSessionStateLabelKey(state?: string) {
  switch (state) {
    case "active":
      return "Sessão ativa";
    case "disconnected":
      return "Sessão desconectada";
    case "other":
      return "Outra sessão";
    default:
      return "Sessão desconhecida";
  }
}

export function userSessionCollectionStateLabelKey(state?: string) {
  switch (state) {
    case "ok":
      return "Coleta completa";
    case "partial":
      return "Coleta parcial";
    case "unsupported":
      return "Não suportado neste sistema";
    default:
      return "Coleta indisponível";
  }
}

export function userSessionTypeLabel(type?: string) {
  const normalized = (type ?? "").trim().toLowerCase();
  if (!normalized || normalized === "unknown") {
    return "";
  }
  if (normalized === "rdp") {
    return "RDP";
  }
  if (normalized === "tty") {
    return "TTY";
  }
  if (normalized === "x11") {
    return "X11";
  }
  return normalized.charAt(0).toUpperCase() + normalized.slice(1);
}
