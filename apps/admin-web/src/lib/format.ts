export function formatTimestamp(value?: number) {
  if (!value) {
    return "—";
  }
  const language = document.documentElement.lang || "pt-BR";
  return new Intl.DateTimeFormat(language, { dateStyle: "short", timeStyle: "medium" }).format(new Date(value));
}

function numericValue(value?: number | string) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

export function formatBytes(value?: number | string) {
  const bytes = numericValue(value);
  const language = document.documentElement.lang || "pt-BR";
  if (bytes < 1024) {
    return `${new Intl.NumberFormat(language, { maximumFractionDigits: 0 }).format(bytes)} B`;
  }
  const units = ["KiB", "MiB", "GiB", "TiB"];
  let amount = bytes;
  let unitIndex = -1;
  while (amount >= 1024 && unitIndex < units.length - 1) {
    amount /= 1024;
    unitIndex += 1;
  }
  const unit = units[unitIndex];
  return `${new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(amount)} ${unit}`;
}

export function formatPercent(value?: number) {
  const language = document.documentElement.lang || "pt-BR";
  return `${new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(value ?? 0)}%`;
}

export function formatUptime(value?: number | string) {
  const totalSeconds = Math.max(0, Math.floor(numericValue(value)));
  const days = Math.floor(totalSeconds / 86400);
  const hours = Math.floor((totalSeconds % 86400) / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  if (days > 0) {
    return `${days}d ${hours}h`;
  }
  if (hours > 0) {
    return `${hours}h ${minutes}min`;
  }
  return `${minutes}min`;
}

export function formatRate(value?: number | string) {
  return `${formatBytes(value)}/s`;
}

export function formatBitrateFromBytes(value?: number | string) {
  const bitsPerSecond = numericValue(value) * 8;
  const language = document.documentElement.lang || "pt-BR";
  const units = ["bit/s", "Kbit/s", "Mbit/s", "Gbit/s"];
  let amount = bitsPerSecond;
  let unitIndex = 0;
  while (amount >= 1000 && unitIndex < units.length - 1) {
    amount /= 1000;
    unitIndex += 1;
  }
  return `${new Intl.NumberFormat(language, { maximumFractionDigits: amount >= 100 ? 0 : 1 }).format(amount)} ${units[unitIndex]}`;
}

export function formatOperatingSystem(osType?: string, osVersion?: string, osArch?: string) {
  const type = osType?.trim() ?? "";
  const normalizedType = type.toLowerCase();
  const canonicalType = normalizedType === "windows" ? "Windows" : normalizedType === "linux" ? "Linux" : type;
  let system = osVersion?.trim() ?? "";
  if (type && system.toLowerCase().startsWith(`${normalizedType} `)) {
    system = `${canonicalType}${system.slice(type.length)}`.trim();
  }
  if (!system || system.toLowerCase() === normalizedType) {
    system = canonicalType;
  }
  return system && osArch ? `${system} (${osArch})` : system;
}
