import { usePreferences } from "../../../lib/preferences";
import type { Device, DeviceDetailResponse, DeviceNetworkInterface } from "../../../types";
import SpeedTestPanel from "../../SpeedTestPanel";
import { StatusBadge } from "../../ui";
import { NetworkRateChart } from "../charts";
import { DetailBlock, EmptyDetail } from "../shared";

function inferAddressFamily(address: string): "ipv4" | "ipv6" | "other" {
  const ip = address.split("/")[0].split("%")[0].trim();
  if (/^(\d{1,3}\.){3}\d{1,3}$/.test(ip)) {
    return "ipv4";
  }
  if (ip.includes(":")) {
    return "ipv6";
  }
  return "other";
}

function networkAddressesByFamily(networkInterface: DeviceNetworkInterface) {
  const ipv4 = new Set(networkInterface.ipv4Addresses ?? []);
  const ipv6 = new Set(networkInterface.ipv6Addresses ?? []);
  for (const address of networkInterface.addresses ?? []) {
    const family = inferAddressFamily(address);
    if (family === "ipv4") {
      ipv4.add(address);
    } else if (family === "ipv6") {
      ipv6.add(address);
    }
  }
  return { ipv4: [...ipv4], ipv6: [...ipv6] };
}

export default function NetworkSection({ detail, isAdmin }: { detail: DeviceDetailResponse; isAdmin: boolean }) {
  const { t } = usePreferences();
  const inventory = detail.inventory ?? null;
  const device: Device = detail.device;

  return (
    <div className="space-y-4">
      <NetworkRateChart label={t("Tráfego de rede — amostras recentes")} metrics={detail.metrics ?? []} />

      <DetailBlock title={t("Interfaces de rede")}>
        {(inventory?.networkInterfaces?.length ?? 0) === 0 ? (
          <EmptyDetail>{t("Nenhuma interface de rede foi reportada ainda.")}</EmptyDetail>
        ) : (
          <div className="grid gap-3 xl:grid-cols-2">
            {inventory?.networkInterfaces?.map((networkInterface, index) => {
              const addresses = networkAddressesByFamily(networkInterface);
              return (
                <article key={`${networkInterface.name}-${index}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
                  <div className="flex items-start justify-between gap-3">
                    <div className="min-w-0">
                      <h4 className="break-words font-medium text-slate-100">{networkInterface.name ?? t("Interface")}</h4>
                      <p className="mt-1 break-all text-xs text-slate-500">{networkInterface.macAddress || "—"}</p>
                    </div>
                    <StatusBadge tone={networkInterface.isUp ? "success" : "neutral"}>{networkInterface.isUp ? t("Ativa") : t("Inativa")}</StatusBadge>
                  </div>
                  <dl className="mt-4 space-y-3 text-sm">
                    <div className="flex justify-between gap-4"><dt className="text-slate-500">MTU</dt><dd>{networkInterface.mtu ?? "—"}</dd></div>
                    <div>
                      <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">IPv4</dt>
                      <dd className="mt-1 space-y-1 break-words text-slate-300">
                        {addresses.ipv4.length ? addresses.ipv4.map((address) => <div key={address}>{address}</div>) : "—"}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-xs font-medium uppercase tracking-wide text-slate-500">IPv6</dt>
                      <dd className="mt-1 space-y-1 break-words text-slate-300">
                        {addresses.ipv6.length ? addresses.ipv6.map((address) => <div key={address}>{address}</div>) : "—"}
                      </dd>
                    </div>
                  </dl>
                </article>
              );
            })}
          </div>
        )}
      </DetailBlock>

      {isAdmin ? (
        <section className="rounded-lg border border-slate-800 bg-slate-950/35 p-4">
          <SpeedTestPanel device={device} isAdmin={isAdmin} embedded />
        </section>
      ) : null}
    </div>
  );
}
