export function formatTimestamp(value?: number) {
  if (!value) {
    return "—";
  }
  return new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "medium" }).format(new Date(value));
}
