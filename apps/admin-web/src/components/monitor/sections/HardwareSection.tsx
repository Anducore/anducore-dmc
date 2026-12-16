import { useMemo } from "react";
import { usePreferences } from "../../../lib/preferences";
import type { DeviceInventory } from "../../../types";
import HardwareInventoryPanel from "../../HardwareInventoryPanel";
import { numericValue } from "../model";
import { DetailBlock, EmptyDetail } from "../shared";

export default function HardwareSection({ inventory }: { inventory: DeviceInventory | null }) {
  const { t } = usePreferences();
  const displays = useMemo(() => inventory?.displays ?? [], [inventory]);

  return (
    <div className="space-y-4">
      <HardwareInventoryPanel hardware={inventory?.hardware ?? null} embedded />

      <DetailBlock title={t("Telas conectadas")}>
        {displays.length === 0 ? (
          <EmptyDetail>{t("Nenhuma tela foi reportada ainda. Agentes mais antigos não coletam essa informação e sistemas sem monitor físico não a expõem.")}</EmptyDetail>
        ) : (
          <div className="grid gap-3 xl:grid-cols-2">
            {displays.map((display, index) => (
              <div key={`${display.name ?? "display"}-${index}`} className="flex items-center justify-between gap-3 rounded-md border border-slate-800 bg-slate-950/50 px-4 py-3">
                <div className="min-w-0">
                  <h4 className="break-words text-sm font-medium text-slate-100">
                    {display.name || t("Tela desconhecida")}
                    {display.primary ? <span className="ml-2 text-xs text-cyan-300">{t("principal")}</span> : null}
                  </h4>
                </div>
                <div className="text-right text-sm text-slate-300">
                  <span className="whitespace-nowrap">
                    {display.resolutionWidth && display.resolutionHeight ? `${display.resolutionWidth}×${display.resolutionHeight}` : t("Resolução desconhecida")}
                  </span>
                  <span className="block text-xs text-slate-500">
                    {display.refreshRateMillihertz ? `${(numericValue(display.refreshRateMillihertz) / 1000).toLocaleString(undefined, { maximumFractionDigits: 2 })} Hz` : t("Taxa de atualização indisponível")}
                  </span>
                </div>
              </div>
            ))}
          </div>
        )}
      </DetailBlock>
    </div>
  );
}
