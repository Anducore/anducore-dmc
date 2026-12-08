export function formatTimestamp(value?: number) {
  if (!value) {
    return "—";
  }
  const language = document.documentElement.lang || "pt-BR";
  return new Intl.DateTimeFormat(language, { dateStyle: "short", timeStyle: "medium" }).format(new Date(value));
}
