import { useMemo, useState } from "react";
import { usePreferences } from "../../../lib/preferences";
import type { DeviceInventory } from "../../../types";
import { DataTable, StatusBadge, TableHead, TableRow, Td, Th } from "../../ui";
import { DetailBlock, EmptyDetail } from "../shared";

function serviceStateLabel(state: string | undefined, t: (message: string, replacements?: Record<string, string | number>) => string) {
  switch (state) {
    case "running":
      return t("Em execução");
    case "stopped":
      return t("Parado");
    case "paused":
      return t("Pausado");
    case "starting":
      return t("Iniciando");
    case "stopping":
      return t("Parando");
    case "failed":
      return t("Com falha");
    case "exited":
      return t("Finalizado");
    default:
      return t("Desconhecido");
  }
}

function serviceStartTypeLabel(startType: string | undefined, t: (message: string, replacements?: Record<string, string | number>) => string) {
  switch (startType) {
    case "automatic":
      return t("Automática");
    case "manual":
      return t("Manual");
    case "disabled":
      return t("Desabilitado");
    case "system":
      return t("Sistema");
    default:
      return "—";
  }
}

export default function ServicesSection({ inventory }: { inventory: DeviceInventory | null }) {
  const { t } = usePreferences();
  const allServices = useMemo(() => inventory?.services ?? [], [inventory]);
  const [serviceFilter, setServiceFilter] = useState("");
  const filteredServices = useMemo(() => {
    const query = serviceFilter.trim().toLowerCase();
    if (!query) {
      return allServices;
    }
    return allServices.filter((service) =>
      (service.name ?? "").toLowerCase().includes(query) || (service.displayName ?? "").toLowerCase().includes(query)
    );
  }, [allServices, serviceFilter]);
  const runningServiceCount = useMemo(() => allServices.filter((service) => service.state === "running").length, [allServices]);

  return (
    <DetailBlock
      title={t("Serviços do sistema")}
      description={allServices.length > 0
        ? t("{running} em execução de {total} serviços reportados", { running: runningServiceCount, total: allServices.length })
        : t("Serviços reportados pelo agente no inventário periódico.")}
      actions={allServices.length > 0 ? (
        <input
          type="search"
          value={serviceFilter}
          onChange={(event) => setServiceFilter(event.target.value)}
          placeholder={t("Filtrar serviços...")}
          className="w-full rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-sm text-slate-200 placeholder-slate-500 focus:border-cyan-500 focus:outline-none sm:w-56"
        />
      ) : undefined}
    >
      {allServices.length === 0 ? (
        <EmptyDetail>{t("Nenhum serviço foi reportado ainda. Agentes mais antigos não coletam essa informação e sistemas Linux sem systemd não a expõem.")}</EmptyDetail>
      ) : (
        <div className="max-h-96 overflow-y-auto">
          <DataTable minWidth="40rem">
            <TableHead>
              <tr>
                <Th>{t("Serviço")}</Th>
                <Th>{t("Estado")}</Th>
                <Th>{t("Inicialização")}</Th>
              </tr>
            </TableHead>
            <tbody className="divide-y divide-slate-800">
              {filteredServices.slice(0, 200).map((service) => (
                <TableRow key={service.name}>
                  <Td className="break-words">
                    <span className="font-medium text-slate-100">{service.displayName || service.name}</span>
                    {service.displayName && service.displayName !== service.name ? <span className="block font-mono text-xs text-slate-500">{service.name}</span> : null}
                  </Td>
                  <Td><StatusBadge tone={service.state === "running" ? "success" : service.state === "failed" ? "error" : "neutral"}>{serviceStateLabel(service.state, t)}</StatusBadge></Td>
                  <Td className="whitespace-nowrap text-xs text-slate-400">{serviceStartTypeLabel(service.startType, t)}</Td>
                </TableRow>
              ))}
            </tbody>
          </DataTable>
          {filteredServices.length > 200 ? <p className="mt-2 text-xs text-slate-500">{t("Mostrando os primeiros 200 de {count} serviços filtrados.", { count: filteredServices.length })}</p> : null}
        </div>
      )}
    </DetailBlock>
  );
}
