import { formatBytes, formatOperatingSystem, formatTimestamp, formatUptime } from "../../../lib/format";
import { usePreferences } from "../../../lib/preferences";
import type { DeviceDetailResponse } from "../../../types";
import { buildDeviceDashboardModel } from "../model";
import { DetailBlock, Field } from "../shared";

export default function SystemSection({ detail }: { detail: DeviceDetailResponse }) {
  const { t } = usePreferences();
  const device = detail.device;
  const inventory = detail.inventory ?? null;
  const model = buildDeviceDashboardModel(detail);

  return (
    <DetailBlock title={t("Sistema e inventário")} description={t("Identidade do sistema operacional, agente e tempo de atividade reportados pelo dispositivo.")}>
      <dl className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        <Field label={t("Hostname")} value={device.hostname} />
        <Field label={t("Sistema operacional")} value={formatOperatingSystem(device.os_type, device.os_version)} />
        <Field label={t("Arquitetura")} value={device.os_arch ?? inventory?.architecture} />
        <Field label={t("Versão do agente")} value={device.agent_version} />
        <Field label={t("Processador")} value={inventory?.cpuModel} />
        <Field label={t("Núcleos lógicos")} value={inventory?.cpuLogicalCores ? String(inventory.cpuLogicalCores) : undefined} />
        <Field label={t("Memória total")} value={inventory ? formatBytes(inventory.memoryTotalBytes) : undefined} />
        <Field label={t("Tempo ligado")} value={inventory ? formatUptime(inventory.uptimeSeconds) : undefined} />
        <Field label={t("Ligado desde")} value={model.system.bootTimeMs > 0 ? formatTimestamp(model.system.bootTimeMs) : undefined} />
        <Field label={t("Último contato")} value={formatTimestamp(device.last_seen_at)} />
      </dl>
    </DetailBlock>
  );
}
