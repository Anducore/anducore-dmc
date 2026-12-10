const dateTimeFormatter = new Intl.DateTimeFormat("pt-BR", {
  dateStyle: "short",
  timeStyle: "short",
});

export function formatUnixMillis(value?: number) {
  if (!value) {
    return "—";
  }
  return dateTimeFormatter.format(new Date(value));
}

export function shortFingerprint(value: string) {
  if (value.length <= 18) {
    return value;
  }
  return `${value.slice(0, 10)}…${value.slice(-8)}`;
}

export function activationCodeState(code: { expires_at: number; max_uses: number; use_count: number; revoked_at?: number }) {
  if (code.revoked_at) {
    return { label: "Revogado", tone: "danger" as const };
  }
  if (code.use_count >= code.max_uses) {
    return { label: "Consumido", tone: "neutral" as const };
  }
  if (code.expires_at <= Date.now()) {
    return { label: "Expirado", tone: "warning" as const };
  }
  return { label: "Ativo", tone: "success" as const };
}

export function installationStatusLabel(status: string) {
  switch (status) {
    case "active":
      return "Ativa";
    case "revoked":
      return "Revogada";
    case "suspended":
      return "Suspensa";
    default:
      return status;
  }
}

export function licenseStatusLabel(status: string) {
  switch (status) {
    case "active":
      return "Ativa";
    case "revoked":
      return "Revogada";
    case "expired":
      return "Expirada";
    case "superseded":
      return "Substituída";
    default:
      return status;
  }
}
