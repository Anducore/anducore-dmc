import { useEffect, useMemo, useRef, useState, type MutableRefObject } from "react";
import { DesktopStreamPanel } from "../components/DesktopStreamPanel";
import DeviceConsentPolicyPanel from "../components/DeviceConsentPolicyPanel";
import DeviceUninstallProtectionPanel from "../components/DeviceUninstallProtectionPanel";
import DeviceMonitorPanel from "../components/DeviceMonitorPanel";
import DeviceNotesPanel from "../components/DeviceNotesPanel";
import { RemoteCommandPanel, supportsRemoteOperations, versionAtLeast } from "../components/RemoteOperations";
import { Icon } from "../components/icons";
import { Alert, Card, StatusBadge } from "../components/ui";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import { defaultShellForOS, shellOptionsForOS, supportsRemoteOperationsOS, type ShellName } from "../lib/shells";
import type { DesktopCaptureCapabilitiesResponse, Device, DeviceDetailResponse, DeviceRemoteAccessResponse, User } from "../types";
import FileExplorerPage from "./FileExplorerPage";
import { TerminalWorkspace, type TerminalWorkspaceHandlers } from "./RemoteTerminalPage";

type DeviceResource = "monitor" | "terminal" | "files" | "notes" | "remote-control" | "command" | "consent" | "uninstall";
type OpenableDeviceResource = DeviceResource;
type TerminalConnectionState = "disconnected" | "connecting" | "connected";

interface ResourceDefinition {
  id: DeviceResource;
  label: string;
  description: string;
  icon: "monitor" | "terminal" | "files" | "notes" | "screen" | "command" | "shield";
  disabled: boolean;
  disabledReason?: string;
  planned?: boolean;
}

function statusLabel(status: Device["status"], t: (message: string) => string) {
  return {
    pending: t("Aguardando autorização"),
    online: t("Online"),
    offline: t("Offline"),
    disabled: t("Desabilitado"),
  }[status];
}

function statusTone(status: Device["status"]) {
  return {
    pending: "warning",
    online: "success",
    offline: "neutral",
    disabled: "error",
  }[status] as "warning" | "success" | "neutral" | "error";
}

function ResourceIcon({ name, className = "h-4 w-4" }: { name: ResourceDefinition["icon"]; className?: string }) {
  const common = { fill: "none", stroke: "currentColor", strokeLinecap: "round" as const, strokeLinejoin: "round" as const, strokeWidth: 1.8 };
  if (name === "monitor") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><path d="M3 13h3l2-7 4 12 2-5h7" /></svg>;
  }
  if (name === "terminal") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><rect x="3" y="4" width="18" height="16" rx="2" /><path d="m7 9 3 3-3 3" /><path d="M12 15h5" /></svg>;
  }
  if (name === "files") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" /></svg>;
  }
  if (name === "notes") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><path d="M6 3h9l4 4v14H6Z" /><path d="M14 3v5h5" /><path d="M9 12h7" /><path d="M9 16h7" /></svg>;
  }
  if (name === "screen") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><rect x="3" y="4" width="18" height="12" rx="2" /><path d="M8 20h8" /><path d="M12 16v4" /></svg>;
  }
  if (name === "shield") {
    return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><path d="M12 3 5 6v5c0 4.5 3 8.5 7 10 4-1.5 7-5.5 7-10V6Z" /><path d="m9 12 2 2 4-4" /></svg>;
  }
  return <svg className={className} viewBox="0 0 24 24" aria-hidden="true" {...common}><path d="m8 6-5 6 5 6" /><path d="m16 6 5 6-5 6" /><path d="m13 4-2 16" /></svg>;
}

function terminalStateLabel(state: TerminalConnectionState, t: (message: string) => string) {
  return {
    disconnected: t("Desconectado"),
    connecting: t("Conectando"),
    connected: t("Conectado"),
  }[state];
}

function EmbeddedTerminalResource({ device, platformSupported = true }: { device: Device; platformSupported?: boolean }) {
  const { t } = usePreferences();
  const shellOptions = useMemo(() => shellOptionsForOS(device.os_type), [device.os_type]);
  const [shell, setShell] = useState<ShellName>(() => defaultShellForOS(device.os_type));
  const [connectionState, setConnectionState] = useState<TerminalConnectionState>("disconnected");
  const [terminalContext, setTerminalContext] = useState<{ mode: "system" | "user"; username: string }>({ mode: "system", username: "" });
  const handlersRef: MutableRefObject<TerminalWorkspaceHandlers | null> = useRef(null);
  const supported = supportsRemoteOperations(device) && platformSupported;
  const connectedOrConnecting = connectionState !== "disconnected";

  useEffect(() => {
    setShell((current) => shellOptions.some((option) => option.value === current) ? current : defaultShellForOS(device.os_type));
  }, [device.os_type, shellOptions]);

  return (
    <div className="flex min-h-0 flex-1 flex-col p-3 sm:p-4">
      <div className="mb-3 flex flex-wrap items-center gap-2 rounded-lg border border-slate-800 bg-slate-900/70 px-2.5 py-2 sm:px-3">
        <label className="flex min-w-36 flex-1 items-center gap-2 text-xs text-slate-400 sm:flex-none">
          <span>{t("Shell")}</span>
          <select
            className="min-w-0 flex-1 rounded-md border border-slate-700 bg-slate-950 px-2.5 py-2 text-xs text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:opacity-60 sm:py-1.5"
            value={shell}
            onChange={(event) => setShell(event.target.value as ShellName)}
            disabled={connectedOrConnecting || !supported || device.status !== "online"}
          >
            {shellOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
        </label>
        <span className="rounded-full border border-slate-700 px-2.5 py-1 text-xs text-slate-300">
          {terminalContext.mode === "user" ? `${t("usuário")}: ${terminalContext.username || "—"}` : device.os_type?.toLowerCase() === "linux" ? t("serviço") : "SYSTEM"}
        </span>
        <span className="text-xs text-slate-400">{terminalStateLabel(connectionState, t)}</span>
        <div className="flex w-full items-center gap-2 sm:ms-auto sm:w-auto">
          {supported && device.status === "online" ? (
            <a
              className="flex-1 rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-center text-xs font-medium text-slate-200 transition hover:border-cyan-500/40 hover:bg-slate-900 sm:flex-none sm:py-1.5"
              target="_blank"
              rel="noopener noreferrer"
              href={`#/terminal/${encodeURIComponent(device.id)}/${encodeURIComponent(shell)}`}
            >
              {t("Abrir em nova janela")}
            </a>
          ) : null}
          <button
            className={`flex-1 rounded-md px-3 py-2 text-xs font-semibold transition disabled:cursor-not-allowed disabled:opacity-55 sm:flex-none sm:py-1.5 ${connectedOrConnecting ? "border border-red-500/40 bg-red-500/10 text-red-200 hover:bg-red-500/20" : "bg-cyan-500 text-slate-950 hover:bg-cyan-400"}`}
            type="button"
            onClick={() => connectedOrConnecting ? handlersRef.current?.close() : handlersRef.current?.connect()}
            disabled={!supported || device.status !== "online"}
          >
            {connectedOrConnecting ? t("Encerrar terminal") : t("Iniciar terminal")}
          </button>
        </div>
      </div>
      <TerminalWorkspace
        device={device}
        shell={shell}
        supported={supported}
        platformSupported={platformSupported}
        handlersRef={handlersRef}
        onStateChange={setConnectionState}
        onContextChange={setTerminalContext}
      />
    </div>
  );
}

function openedInNewTab() {
  const queryIndex = window.location.hash.indexOf("?");
  if (queryIndex < 0) {
    return false;
  }
  return new URLSearchParams(window.location.hash.slice(queryIndex + 1)).get("nt") === "1";
}

export default function DeviceDetailPage({ deviceId, isAdmin = false, currentUserId, currentUserRole }: { deviceId: string; isAdmin?: boolean; currentUserId: string; currentUserRole: User["role"] }) {
  const { t } = usePreferences();
  const hideBackButton = openedInNewTab();
  const [detail, setDetail] = useState<DeviceDetailResponse | null>(null);
  const [remoteAccess, setRemoteAccess] = useState<DeviceRemoteAccessResponse["access"] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [openTabs, setOpenTabs] = useState<OpenableDeviceResource[]>(["monitor"]);
  const [activeTab, setActiveTab] = useState<OpenableDeviceResource | undefined>("monitor");
  const [desktopHeadless, setDesktopHeadless] = useState(false);

  async function loadData(showLoading = false) {
    if (showLoading) {
      setLoading(true);
    }
    try {
      const [response, accessResponse] = await Promise.all([
        api<DeviceDetailResponse>(`/devices/${encodeURIComponent(deviceId)}`),
        api<DeviceRemoteAccessResponse>(`/devices/${encodeURIComponent(deviceId)}/remote-access`).catch(() => null),
      ]);
      setDetail(response);
      setRemoteAccess(accessResponse?.access ?? null);
      setError("");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o dispositivo."));
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    let cancelled = false;
    async function initialLoad() {
      if (!cancelled) {
        await loadData(true);
      }
    }
    void initialLoad();
    const interval = window.setInterval(() => {
      if (!cancelled) {
        void loadData(false);
      }
    }, 5000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [deviceId]);

  const device = detail?.device ?? null;
  const originalTitleRef = useRef(document.title);

  useEffect(() => () => {
    document.title = originalTitleRef.current;
  }, []);

  useEffect(() => {
    document.title = device?.name ? `${device.name} - Anducore DMC` : "Dispositivo - Anducore DMC";
  }, [device?.name]);

  // Sondagem periódica das capacidades de captura: quando o agente confirma
  // ausência de sessão gráfica (session_type "none", típico de servidores
  // headless), o recurso de área de trabalho remota some da página em vez de
  // oferecer uma ação fadada a falhar. Sondagens indisponíveis — agente
  // anterior a 0.2.27, offline ou falha do probe — mantêm o recurso visível,
  // preservando o comportamento anterior.
  const desktopProbeEligible = Boolean(
    device && device.status === "online" &&
    supportsRemoteOperationsOS(device.os_type) &&
    remoteAccess?.desktop.allowed,
  );

  useEffect(() => {
    if (!device || !desktopProbeEligible) {
      setDesktopHeadless(false);
      return;
    }
    const deviceID = device.id;
    let cancelled = false;
    async function probe() {
      try {
        const response = await api<DesktopCaptureCapabilitiesResponse>(`/devices/${encodeURIComponent(deviceID)}/desktop-capture-capabilities`);
        if (!cancelled) {
          setDesktopHeadless(response.capabilities.state === "ok" && response.capabilities.session_type === "none");
        }
      } catch {
        // Melhor esforço — sem resposta confiável o recurso permanece visível.
      }
    }
    void probe();
    const interval = window.setInterval(() => void probe(), 15000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [device?.id, desktopProbeEligible]);

  useEffect(() => {
    if (!desktopHeadless || !openTabs.includes("remote-control")) {
      return;
    }
    const next = openTabs.filter((tab) => tab !== "remote-control");
    setOpenTabs(next);
    if (activeTab === "remote-control") {
      setActiveTab(next[next.length - 1]);
    }
  }, [desktopHeadless, openTabs, activeTab]);

  const resources = useMemo<ResourceDefinition[]>(() => {
    const remoteOperationsSupported = device ? supportsRemoteOperations(device) : false;
    const remoteOperationsPlatform = device ? supportsRemoteOperationsOS(device.os_type) : false;
    const online = device?.status === "online";
    const filesSupported = Boolean(device && remoteOperationsPlatform && versionAtLeast(device.agent_version, 0, 1, 39));
    const terminalAllowed = Boolean(remoteAccess?.terminal.allowed) && remoteAccess?.terminal.supported !== false;
    const commandAllowed = Boolean(remoteAccess?.command.allowed);
    const desktopAllowed = Boolean(remoteAccess?.desktop.allowed) && !desktopHeadless;
    const desktopSupported = Boolean(device && remoteOperationsPlatform && versionAtLeast(device.agent_version, 0, 2, 26));
    return [
      {
        id: "monitor",
        label: t("Monitor de recursos"),
        description: t("CPU, memória, discos e rede"),
        icon: "monitor",
        disabled: !device || device.status === "pending",
        disabledReason: t("Disponível após aprovação do dispositivo."),
      },
      ...(terminalAllowed ? [{
        id: "terminal" as const,
        label: t("Terminal remoto"),
        description: t("Shell interativo"),
        icon: "terminal" as const,
        disabled: !device || !online || !remoteOperationsSupported,
        disabledReason: !remoteOperationsPlatform ? t("Plataforma não suportada.") : t("Requer agente 0.1.14+ online."),
      }] : []),
      {
        id: "files",
        label: t("Explorador de arquivos"),
        description: t("Dois painéis e arrastar/soltar"),
        icon: "files",
        disabled: !device || !online || !filesSupported,
        disabledReason: !remoteOperationsPlatform ? t("Plataforma não suportada.") : t("Requer agente 0.1.39+ online."),
      },
      {
        id: "notes",
        label: t("Anotações"),
        description: t("Registros operacionais no servidor"),
        icon: "notes",
        disabled: !device,
        disabledReason: t("Disponível quando o dispositivo estiver carregado."),
      },
      ...(desktopAllowed ? [{
        id: "remote-control" as const,
        label: t("Área de trabalho remota"),
        description: t("Captura estática sob demanda"),
        icon: "screen" as const,
        disabled: !device || !online || !desktopSupported,
        disabledReason: !remoteOperationsPlatform ? t("Plataforma não suportada.") : t("Requer agente 0.2.26+ online."),
      }] : []),
      ...(commandAllowed ? [{
        id: "command" as const,
        label: t("Comando remoto"),
        description: t("Execução não interativa"),
        icon: "command" as const,
        disabled: !device || !online || !remoteOperationsSupported,
        disabledReason: !remoteOperationsPlatform ? t("Plataforma não suportada.") : t("Requer agente 0.1.14+ online."),
      }] : []),
      ...(isAdmin ? [{
        id: "consent" as const,
        label: t("Consentimento local"),
        description: t("Política de consentimento por dispositivo"),
        icon: "shield" as const,
        disabled: !device,
        disabledReason: t("Disponível quando o dispositivo estiver carregado."),
      }, {
        id: "uninstall" as const,
        label: t("Desinstalação"),
        description: t("Proteção por senha e remoção remota"),
        icon: "shield" as const,
        disabled: !device,
        disabledReason: t("Disponível quando o dispositivo estiver carregado."),
      }] : []),
    ];
  }, [device, remoteAccess, isAdmin, desktopHeadless, t]);

  function openResource(resource: ResourceDefinition) {
    if (resource.disabled) {
      return;
    }
    const id = resource.id;
    setOpenTabs((current) => current.includes(id) ? current : [...current, id]);
    setActiveTab(id);
  }

  function closeResource(id: OpenableDeviceResource) {
    const next = openTabs.filter((item) => item !== id);
    setOpenTabs(next);
    if (activeTab === id) {
      setActiveTab(next[next.length - 1]);
    }
  }

  const resourceById = useMemo(() => new Map(resources.map((resource) => [resource.id, resource])), [resources]);
  const visibleTabs = openTabs;

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-slate-950 text-slate-100">
      <header className="flex shrink-0 flex-col border-b border-slate-800 bg-slate-900/80 lg:flex-row">
        <div className="flex min-w-0 items-center justify-between gap-2 border-b border-slate-800 px-3 py-1.5 sm:px-4 lg:w-80 lg:border-b-0 lg:border-e">
          <div className="flex min-w-0 flex-1 items-center gap-2.5">
            {!hideBackButton ? (
              <a
                href="#/dispositivos"
                aria-label={t("Dispositivos")}
                title={t("Dispositivos")}
                className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md border border-slate-700 bg-slate-950/70 text-slate-300 transition hover:border-cyan-500/40 hover:text-cyan-200"
              >
                <Icon name="chevron-left" size={17} />
              </a>
            ) : null}
            <div className="min-w-0">
              <h1 className="truncate text-sm font-semibold text-slate-50 sm:text-base" title={device?.name ?? ""}>{device?.name ?? t("Carregando dispositivo...")}</h1>
              {device?.hostname ? <p className="truncate font-mono text-xs text-slate-500">{device.hostname}</p> : null}
              {device?.groups?.length ? (
                <div className="mt-1 flex flex-wrap gap-1" aria-label={t("Grupos")}>
                  {device.groups.map((group) => (
                    <a
                      key={group.id}
                      href={`#/dispositivos?group=${encodeURIComponent(group.id)}`}
                      title={group.name}
                      className="max-w-36 truncate rounded-full border border-slate-700 bg-slate-950 px-1.5 py-0.5 text-[10px] text-slate-400 transition hover:border-cyan-500/40 hover:text-cyan-200"
                    >
                      {group.name}
                    </a>
                  ))}
                </div>
              ) : null}
            </div>
          </div>
          {device ? <StatusBadge tone={statusTone(device.status)}>{statusLabel(device.status, t)}</StatusBadge> : null}
        </div>
        <div className="flex min-w-0 flex-1 items-center gap-1.5 overflow-x-auto px-2 py-1.5 sm:px-3" aria-label={t("Recursos remotos")}>
          {resources.map((resource) => {
            const isOpen = openTabs.includes(resource.id);
            return (
              <button
                key={resource.id}
                type="button"
                title={resource.disabled ? resource.disabledReason : resource.description}
                disabled={resource.disabled}
                onClick={() => openResource(resource)}
                aria-label={resource.label}
                className={`flex min-h-8 min-w-max items-center gap-1.5 rounded-md border px-2 py-1 text-left text-xs font-medium transition focus:outline-none focus:ring-2 focus:ring-cyan-300/60 disabled:cursor-not-allowed disabled:opacity-50 ${
                  isOpen
                    ? "border-cyan-400/60 bg-cyan-400/10 text-cyan-100"
                    : "border-slate-700 bg-slate-950/70 text-slate-200 hover:border-cyan-500/40 hover:bg-slate-900"
                }`}
              >
                <ResourceIcon name={resource.icon} />
                <span className="hidden xl:inline">{resource.label}</span>
                {resource.planned ? <span className="rounded border border-slate-600 px-1 text-[10px] text-slate-400">{t("futuro")}</span> : null}
              </button>
            );
          })}
        </div>
      </header>

      <div className="flex shrink-0 items-center overflow-x-auto border-b border-slate-800 bg-slate-900/55 px-2 pt-1" role="tablist" aria-label={t("Recursos abertos")}>
        {visibleTabs.length === 0 ? (
          <div className="px-3 py-2 text-xs text-slate-500">{t("Nenhum recurso aberto.")}</div>
        ) : visibleTabs.map((tab) => {
          const resource = resourceById.get(tab);
          const active = activeTab === tab;
          return (
            <div
              key={tab}
              className={`me-1 flex min-w-max items-center rounded-t-md border border-b-0 text-xs ${
                active ? "border-slate-700 bg-slate-950 text-cyan-200" : "border-slate-800 bg-slate-900/80 text-slate-400 hover:text-slate-200"
              }`}
            >
              <button
                type="button"
                role="tab"
                aria-selected={active}
                aria-label={resource?.label ?? tab}
                title={resource?.label ?? tab}
                className="flex items-center gap-1.5 px-2.5 py-1.5"
                onClick={() => setActiveTab(tab)}
              >
                {resource ? <ResourceIcon name={resource.icon} className="h-3.5 w-3.5" /> : null}
                <span className="hidden xl:inline">{resource?.label ?? tab}</span>
              </button>
              <button
                type="button"
                className="me-0.5 flex h-6 w-6 items-center justify-center rounded text-slate-500 transition hover:bg-slate-800 hover:text-slate-100"
                aria-label={t("Fechar {resource}", { resource: resource?.label ?? tab })}
                onClick={() => closeResource(tab)}
              >
                ×
              </button>
            </div>
          );
        })}
      </div>

      {error ? <div className="shrink-0 px-4 pt-3"><Alert variant="error">{error}</Alert></div> : null}
      {device?.status === "pending" ? <div className="shrink-0 px-4 pt-3"><Alert variant="info">{t("Este dispositivo está aguardando autorização. Os recursos remotos ficam disponíveis após a aprovação.")}</Alert></div> : null}
      {device && detail && device.status !== "pending" && !detail.inventory ? <div className="shrink-0 px-4 pt-3"><Alert variant="info">{t("O inventário ainda não foi recebido deste agente. Dispositivos com agentes antigos precisam ser atualizados para enviar estas informações.")}</Alert></div> : null}

      <main className="flex min-h-0 flex-1 flex-col overflow-hidden">
        {loading && !device ? (
          <div className="p-4"><Alert variant="info">{t("Carregando detalhes do dispositivo...")}</Alert></div>
        ) : null}
        {!loading && !device ? (
          <div className="p-4"><Alert variant="error">{t("Dispositivo não encontrado ou indisponível.")}</Alert></div>
        ) : null}
        {device && detail ? (
          <>
            {openTabs.includes("monitor") ? (
              <section className={activeTab === "monitor" ? "min-h-0 flex-1 overflow-y-auto" : "hidden"} role="tabpanel">
                <DeviceMonitorPanel detail={detail} isAdmin={isAdmin} />
              </section>
            ) : null}
            {openTabs.includes("terminal") ? (
              <section className={activeTab === "terminal" ? "flex min-h-0 flex-1 flex-col" : "hidden"} role="tabpanel">
                <EmbeddedTerminalResource device={device} platformSupported={remoteAccess?.terminal.supported !== false} />
              </section>
            ) : null}
            {openTabs.includes("files") ? (
              <section className={activeTab === "files" ? "flex min-h-0 flex-1 flex-col overflow-y-auto" : "hidden"} role="tabpanel">
                <FileExplorerPage initialDeviceId={device.id} canManageFileAccess={isAdmin} />
              </section>
            ) : null}
            {openTabs.includes("notes") ? (
              <section className={activeTab === "notes" ? "flex min-h-0 flex-1 flex-col" : "hidden"} role="tabpanel">
                <DeviceNotesPanel device={device} currentUserId={currentUserId} currentUserRole={currentUserRole} />
              </section>
            ) : null}
            {openTabs.includes("remote-control") ? (
              <section className={activeTab === "remote-control" ? "flex min-h-0 flex-1 flex-col" : "hidden"} role="tabpanel">
                <DesktopStreamPanel device={device} isAdmin={isAdmin} inventory={detail?.inventory ?? null} userSessions={detail?.user_sessions ?? null} />
              </section>
            ) : null}
            {openTabs.includes("command") ? (
              <section className={activeTab === "command" ? "min-h-0 flex-1 overflow-y-auto p-4" : "hidden"} role="tabpanel">
                <Card className="p-5">
                  <RemoteCommandPanel device={device} supported={supportsRemoteOperations(device)} />
                </Card>
              </section>
            ) : null}
            {openTabs.includes("consent") && isAdmin ? (
              <section className={activeTab === "consent" ? "flex min-h-0 flex-1 flex-col" : "hidden"} role="tabpanel">
                <DeviceConsentPolicyPanel device={device} />
              </section>
            ) : null}
            {openTabs.includes("uninstall") && isAdmin ? (
              <section className={activeTab === "uninstall" ? "flex min-h-0 flex-1 flex-col" : "hidden"} role="tabpanel">
                <DeviceUninstallProtectionPanel device={device} />
              </section>
            ) : null}
            {visibleTabs.length === 0 ? (
              <div className="flex flex-1 items-center justify-center p-8 text-center">
                <div className="max-w-md rounded-lg border border-dashed border-slate-800 p-8">
                  <h2 className="text-lg font-semibold text-slate-100">{t("Nenhum recurso aberto")}</h2>
                  <p className="mt-2 text-sm text-slate-400">{t("Use os botões superiores para abrir monitoramento, terminal, arquivos, área de trabalho ou comandos deste dispositivo.")}</p>
                </div>
              </div>
            ) : null}
          </>
        ) : null}
      </main>
    </div>
  );
}
