import { useMemo, useState } from "react";
import type { DeviceHardwareComponent, DeviceHardwareInventory } from "../types";
import { formatBytes, formatTimestamp } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import { StatusBadge } from "./ui";

const categoryOrder = [
  "system",
  "chassis",
  "bios",
  "baseboard",
  "cpu",
  "memory_module",
  "gpu",
  "npu",
  "storage_device",
  "storage_controller",
  "network_adapter",
  "display",
  "usb_device",
  "input_device",
  "audio_device",
  "printer",
  "camera",
  "bluetooth_device",
  "biometric_device",
  "smartcard_reader",
  "modem",
  "optical_drive",
  "tape_drive",
  "battery",
  "sensor",
  "tpm",
  "firmware",
  "memory_controller",
  "system_device",
  "bridge",
  "processor",
  "communication_controller",
  "system_peripheral",
  "input_controller",
  "usb_controller",
  "serial_bus_controller",
  "wireless_controller",
  "other_hardware",
];

const categoryLabels: Record<string, string> = {
  system: "Sistema",
  chassis: "Chassi",
  bios: "BIOS/UEFI",
  baseboard: "Placa-mãe",
  cpu: "Processadores",
  memory_module: "Módulos de memória",
  gpu: "GPUs",
  npu: "NPUs e aceleradores",
  storage_device: "Dispositivos de armazenamento",
  storage_controller: "Controladores de armazenamento",
  network_adapter: "Adaptadores de rede",
  display: "Monitores e telas",
  usb_device: "Dispositivos USB",
  input_device: "Dispositivos de entrada",
  audio_device: "Áudio",
  printer: "Impressoras",
  camera: "Câmeras",
  bluetooth_device: "Bluetooth",
  biometric_device: "Biometria",
  smartcard_reader: "Leitores de smart card",
  modem: "Modems",
  optical_drive: "Unidades ópticas",
  tape_drive: "Unidades de fita",
  battery: "Baterias",
  sensor: "Sensores",
  tpm: "TPM e segurança",
  firmware: "Firmware",
  memory_controller: "Controladores de memória",
  system_device: "Dispositivos de sistema",
  bridge: "Pontes e barramentos",
  processor: "Processadores auxiliares",
  communication_controller: "Controladores de comunicação",
  system_peripheral: "Periféricos de sistema",
  input_controller: "Controladores de entrada",
  usb_controller: "Controladores USB",
  serial_bus_controller: "Controladores de barramento serial",
  wireless_controller: "Controladores sem fio",
  other_hardware: "Outro hardware",
};

const defaultOpenCategories = new Set(["system", "chassis", "bios", "baseboard", "cpu", "memory_module", "gpu", "npu", "storage_device", "network_adapter"]);

function numericValue(value?: number | string) {
  const parsed = Number(value ?? 0);
  return Number.isFinite(parsed) ? parsed : 0;
}

function categoryLabel(category: string | undefined, t: (message: string, replacements?: Record<string, string | number>) => string) {
  const key = category || "other_hardware";
  return t(categoryLabels[key] ?? key.replaceAll("_", " "));
}

function componentSearchText(component: DeviceHardwareComponent) {
  return [
    component.category,
    component.name,
    component.manufacturer,
    component.model,
    component.serialNumber,
    component.location,
    component.status,
    component.connection,
    ...Object.entries(component.properties ?? {}).flatMap(([key, value]) => [key, value]),
  ].filter(Boolean).join("\n").toLowerCase();
}

function formatPropertyKey(key: string) {
  return key.replaceAll("_", " ");
}

function formatPropertyValue(key: string, value: string, t: (message: string) => string) {
  const normalized = value.trim();
  if (!normalized) {
    return "—";
  }
  const lower = normalized.toLowerCase();
  if (lower === "true") {
    return t("sim");
  }
  if (lower === "false") {
    return t("não");
  }
  if ((key.endsWith("_bytes") || key === "capacity_bytes" || key === "size_bytes" || key === "video_memory_bytes" || key === "total_physical_memory_bytes") && /^\d+$/.test(normalized)) {
    return formatBytes(normalized);
  }
  if ((key.endsWith("_mt_s") || key.endsWith("_mhz") || key.endsWith("_mbps")) && /^\d+(?:\.\d+)?$/.test(normalized)) {
    const suffix = key.endsWith("_mt_s") ? "MT/s" : key.endsWith("_mhz") ? "MHz" : "Mb/s";
    return `${normalized} ${suffix}`;
  }
  if (key === "link_speed_bits_per_sec" && /^\d+$/.test(normalized)) {
    const speed = Number(normalized);
    if (speed >= 1_000_000_000) {
      return `${(speed / 1_000_000_000).toLocaleString(undefined, { maximumFractionDigits: 2 })} Gb/s`;
    }
    if (speed >= 1_000_000) {
      return `${(speed / 1_000_000).toLocaleString(undefined, { maximumFractionDigits: 0 })} Mb/s`;
    }
  }
  return normalized;
}

function componentSummary(component: DeviceHardwareComponent) {
  return [component.manufacturer, component.model, component.location, component.connection].filter((value, index, values) => value && values.indexOf(value) === index).join(" • ");
}

function hardwareStateTone(state?: string) {
  if (state === "ok") {
    return "success" as const;
  }
  if (state === "partial") {
    return "warning" as const;
  }
  return "neutral" as const;
}

function hardwareStateLabel(state: string | undefined, t: (message: string) => string) {
  switch (state) {
    case "ok":
      return t("completo");
    case "partial":
      return t("parcial");
    case "unsupported":
      return t("não suportado");
    case "unavailable":
      return t("indisponível");
    default:
      return t("desconhecido");
  }
}

export default function HardwareInventoryPanel({ hardware, embedded = false }: { hardware?: DeviceHardwareInventory | null; embedded?: boolean }) {
  const { t } = usePreferences();
  const containerClass = embedded
    ? "rounded-lg border border-slate-800 bg-slate-950/35 p-4"
    : "rounded-lg border border-slate-800 bg-slate-900/70 p-5";
  const [query, setQuery] = useState("");
  const [openCategories, setOpenCategories] = useState<Set<string>>(() => new Set(defaultOpenCategories));
  const [showAllCategories, setShowAllCategories] = useState<Set<string>>(() => new Set());
  const components = useMemo(() => hardware?.components ?? [], [hardware]);
  const normalizedQuery = query.trim().toLowerCase();
  const filteredComponents = useMemo(() => {
    if (!normalizedQuery) {
      return components;
    }
    return components.filter((component) => componentSearchText(component).includes(normalizedQuery));
  }, [components, normalizedQuery]);
  const groups = useMemo(() => {
    const grouped = new Map<string, DeviceHardwareComponent[]>();
    for (const component of filteredComponents) {
      const category = component.category || "other_hardware";
      const existing = grouped.get(category) ?? [];
      existing.push(component);
      grouped.set(category, existing);
    }
    return [...grouped.entries()].sort((left, right) => {
      const leftIndex = categoryOrder.indexOf(left[0]);
      const rightIndex = categoryOrder.indexOf(right[0]);
      const normalizedLeft = leftIndex >= 0 ? leftIndex : categoryOrder.length;
      const normalizedRight = rightIndex >= 0 ? rightIndex : categoryOrder.length;
      if (normalizedLeft !== normalizedRight) {
        return normalizedLeft - normalizedRight;
      }
      return categoryLabel(left[0], t).localeCompare(categoryLabel(right[0], t));
    });
  }, [filteredComponents, t]);

  function toggleCategory(category: string) {
    setOpenCategories((current) => {
      const next = new Set(current);
      if (next.has(category)) {
        next.delete(category);
      } else {
        next.add(category);
      }
      return next;
    });
  }

  function toggleShowAll(category: string) {
    setShowAllCategories((current) => {
      const next = new Set(current);
      if (next.has(category)) {
        next.delete(category);
      } else {
        next.add(category);
      }
      return next;
    });
  }

  if (!hardware) {
    return (
      <div className={containerClass}>
        <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Inventário de hardware")}</h2>
        <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">
          {t("Nenhum inventário ampliado de hardware foi reportado ainda. Agentes mais antigos não coletam essas informações.")}
        </p>
      </div>
    );
  }

  const missingSources = hardware.missingSources ?? [];
  return (
    <div className={containerClass}>
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Inventário de hardware")}</h2>
            <StatusBadge tone={hardwareStateTone(hardware.collectionState)}>{hardwareStateLabel(hardware.collectionState, t)}</StatusBadge>
          </div>
          <p className="mt-1 text-sm text-slate-400">
            {t("Componentes internos e externos reportados pelo agente; atributos não expostos pelo hardware ou sistema operacional não são simulados.")}
          </p>
          <p className="mt-1 text-xs text-slate-500">
            {hardware.collectedAtMs ? t("Coletado em {time}", { time: formatTimestamp(numericValue(hardware.collectedAtMs)) }) : t("Horário de coleta desconhecido")}
            {components.length > 0 ? ` • ${t("{count} componentes", { count: components.length })}` : ""}
          </p>
        </div>
        {components.length > 0 ? (
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder={t("Filtrar hardware...")}
            className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-2 text-sm text-slate-200 placeholder-slate-500 focus:border-cyan-500 focus:outline-none lg:w-72"
          />
        ) : null}
      </div>

      {missingSources.length > 0 ? (
        <details className="mt-4 rounded-md border border-amber-500/20 bg-amber-500/5 px-4 py-3 text-sm text-amber-100">
          <summary className="cursor-pointer select-none font-medium">{t("Fontes indisponíveis ou incompletas ({count})", { count: missingSources.length })}</summary>
          <ul className="mt-2 list-inside list-disc space-y-1 text-xs text-amber-100/80">
            {missingSources.map((source) => <li key={source} className="break-words font-mono">{source}</li>)}
          </ul>
        </details>
      ) : null}

      {components.length === 0 ? (
        <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">
          {hardware.collectionState === "unavailable"
            ? t("O agente não conseguiu coletar componentes de hardware nesta plataforma.")
            : t("Nenhum componente de hardware foi reportado neste inventário.")}
        </p>
      ) : filteredComponents.length === 0 ? (
        <p className="mt-5 rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhum componente corresponde ao filtro informado.")}</p>
      ) : (
        <div className="mt-5 space-y-3">
          {groups.map(([category, items]) => {
            const isOpen = normalizedQuery ? true : openCategories.has(category);
            const showAll = normalizedQuery ? true : showAllCategories.has(category);
            const visibleItems = showAll ? items : items.slice(0, 24);
            return (
              <details key={category} open={isOpen} className="overflow-hidden rounded-md border border-slate-800 bg-slate-950/40">
                <summary
                  className="flex cursor-pointer select-none items-center justify-between gap-3 px-4 py-3 hover:bg-slate-900/70"
                  onClick={(event) => {
                    event.preventDefault();
                    toggleCategory(category);
                  }}
                >
                  <span className="min-w-0 text-sm font-medium text-slate-100">
                    <span className="mr-2 inline-block w-4 text-slate-500">{isOpen ? "▾" : "▸"}</span>
                    {categoryLabel(category, t)}
                  </span>
                  <span className="shrink-0 rounded-full border border-slate-700 px-2 py-0.5 text-xs text-slate-400">{items.length}</span>
                </summary>
                <div className="divide-y divide-slate-800/80 border-t border-slate-800">
                  {visibleItems.map((component, index) => {
                    const properties = Object.entries(component.properties ?? {}).filter(([, value]) => value?.trim());
                    return (
                      <article key={`${component.category}-${component.name}-${component.serialNumber}-${index}`} className="px-4 py-3">
                        <div className="flex flex-col gap-2 md:flex-row md:items-start md:justify-between">
                          <div className="min-w-0">
                            <h3 className="break-words text-sm font-medium text-slate-100">{component.name || component.model || t("Componente sem nome")}</h3>
                            {componentSummary(component) ? <p className="mt-1 break-words text-xs text-slate-500">{componentSummary(component)}</p> : null}
                          </div>
                          <div className="flex shrink-0 flex-wrap items-center gap-2 text-xs text-slate-500">
                            {component.status ? <StatusBadge tone={/ok|connected|enabled|running|present|true/i.test(component.status) ? "success" : "neutral"}>{component.status}</StatusBadge> : null}
                            {component.serialNumber ? <span className="break-all font-mono">SN {component.serialNumber}</span> : null}
                          </div>
                        </div>

                        {properties.length > 0 ? (
                          <details className="mt-2 rounded border border-slate-800/80 bg-slate-900/30 px-3 py-2">
                            <summary className="cursor-pointer select-none text-xs font-medium text-slate-400">{t("Detalhes técnicos ({count})", { count: properties.length })}</summary>
                            <dl className="mt-2 grid gap-x-5 gap-y-2 text-xs sm:grid-cols-2 xl:grid-cols-3">
                              {properties.map(([key, value]) => (
                                <div key={key} className="min-w-0">
                                  <dt className="break-words text-slate-500">{formatPropertyKey(key)}</dt>
                                  <dd className="mt-0.5 break-words font-mono text-slate-300">{formatPropertyValue(key, value, t)}</dd>
                                </div>
                              ))}
                            </dl>
                          </details>
                        ) : null}
                      </article>
                    );
                  })}
                  {items.length > visibleItems.length ? (
                    <button type="button" onClick={() => toggleShowAll(category)} className="w-full px-4 py-2.5 text-left text-xs font-medium text-cyan-300 hover:bg-slate-900/70">
                      {t("Mostrar todos os {count} componentes", { count: items.length })}
                    </button>
                  ) : null}
                </div>
              </details>
            );
          })}
        </div>
      )}
    </div>
  );
}
