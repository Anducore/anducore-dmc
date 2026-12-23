const dateTimeFormatters = new Map<string, Intl.DateTimeFormat>();

// O provider i18n mantém document.documentElement.lang sincronizado com o
// idioma da interface; datas seguem o mesmo idioma sem acoplar format.ts ao React.
export function formatUnixMillis(value?: number) {
  if (!value) {
    return "—";
  }
  const lang = typeof document !== "undefined" && document.documentElement.lang === "en" ? "en-US" : "pt-BR";
  let formatter = dateTimeFormatters.get(lang);
  if (!formatter) {
    formatter = new Intl.DateTimeFormat(lang, { dateStyle: "short", timeStyle: "short" });
    dateTimeFormatters.set(lang, formatter);
  }
  return formatter.format(new Date(value));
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

export function licensePlanLabel(plan: string) {
  switch (plan) {
    case "free":
      return "Free";
    case "commercial":
      return "Commercial";
    case "unlimited":
      return "Unlimited";
    default:
      return plan;
  }
}

export function formatUsdCents(value: number) {
  const lang = typeof document !== "undefined" && document.documentElement.lang === "en" ? "en-US" : "pt-BR";
  return new Intl.NumberFormat(lang, { style: "currency", currency: "USD" }).format(value / 100);
}

export function billingCycleLabel(cycle: string) {
  return cycle === "annual" ? "anual" : "mensal";
}

export function billingSubscriptionStatusLabel(status: string) {
  switch (status) {
    case "active": return "Ativa";
    case "trialing": return "Em avaliação";
    case "past_due": return "Pagamento pendente";
    case "paused": return "Pausada";
    case "canceled": return "Cancelada";
    default: return status;
  }
}

export function billingOrderStatusLabel(status: string) {
  switch (status) {
    case "pending_provider": return "Iniciando";
    case "checkout_created": return "Aguardando pagamento";
    case "checkout_failed": return "Falha no checkout";
    case "paid": return "Pago";
    case "completed": return "Concluído";
    case "payment_failed": return "Pagamento falhou";
    case "canceled": return "Cancelado";
    default: return status;
  }
}
