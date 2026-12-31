import { useEffect, useRef, useState } from "react";
import { api, downloadDesktopCaptureImage, saveBlobDownload } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DesktopCaptureCapabilities, DesktopCaptureCapabilitiesResponse, DesktopCaptureResponse, DesktopCaptureToolInstallResponse, Device } from "../types";
import { versionAtLeast } from "./RemoteOperations";
import { Icon } from "./icons";
import { Button, ConfirmDialog } from "./ui";

type CapturePhase = "idle" | "capturing" | "done" | "error";

// Botão compacto de captura estática da área de trabalho: um clique inicia a
// captura no agente, acompanha a conclusão e baixa o JPEG diretamente para o
// computador do navegador, sem exibir a imagem na página. Substitui o painel
// de captura que ocupava a faixa inferior da guia de desktop remoto — a
// visualização contínua por streaming já mostra a tela, e a captura estática
// serve para registro/evidência em arquivo. A política de indicação/
// consentimento local continua aplicada pelo agente e a operação é auditada
// no servidor exatamente como antes.
//
// A oferta de instalação do gnome-screenshot (necessária em sessões Linux
// GNOME/Wayland sem ferramenta de captura) é sondada preguiçosamente somente
// quando uma captura falha em dispositivo Linux administrado — em vez de
// ocupar espaço permanente na página.
export default function DesktopCaptureButton({ device, isAdmin = false, iconOnly = false }: { device: Device; isAdmin?: boolean; iconOnly?: boolean }) {
  const { t } = usePreferences();
  const [phase, setPhase] = useState<CapturePhase>("idle");
  const [error, setError] = useState("");
  const [installOffer, setInstallOffer] = useState(false);
  const [installConfirmOpen, setInstallConfirmOpen] = useState(false);
  const [installState, setInstallState] = useState("");
  const [installBusy, setInstallBusy] = useState(false);
  const polling = useRef(0);
  const osType = device.os_type?.toLowerCase() ?? "";
  const platformSupported = osType === "windows" || osType === "linux";
  const agentSupported = versionAtLeast(device.agent_version, 0, 2, 26);
  const isLinux = osType === "linux";
  const available = device.status === "online" && platformSupported && agentSupported;

  useEffect(() => {
    setPhase("idle");
    setError("");
    setInstallOffer(false);
    setInstallState("");
  }, [device.id]);

  if (!platformSupported || !agentSupported) {
    return null;
  }

  async function pollCapture(captureID: string, attempt: number) {
    try {
      const response = await api<DesktopCaptureResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-captures/${encodeURIComponent(captureID)}`);
      const capture = response.capture;
      if (capture.state === "running") {
        polling.current = window.setTimeout(() => void pollCapture(captureID, attempt + 1), 700);
        return;
      }
      if (capture.state === "completed") {
        const blob = await downloadDesktopCaptureImage(device.id, captureID);
        saveBlobDownload(blob, `captura-${device.name || device.hostname || device.id}-${captureID}.jpg`);
        setPhase("done");
        window.setTimeout(() => setPhase((current) => current === "done" ? "idle" : current), 4000);
        return;
      }
      setError(capture.error || t("A captura não pôde ser concluída neste dispositivo."));
      setPhase("error");
      void probeInstallOffer();
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar a captura."));
      setPhase("error");
    }
  }

  async function capture() {
    if (!available || phase === "capturing") {
      return;
    }
    window.clearTimeout(polling.current);
    setPhase("capturing");
    setError("");
    setInstallOffer(false);
    try {
      const response = await api<DesktopCaptureResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-captures`, {
        method: "POST",
        body: { max_width: 1920, max_height: 1080, jpeg_quality: 75, method: "auto" },
      });
      void pollCapture(response.capture.id, 0);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a captura de desktop."));
      setPhase("error");
    }
  }

  async function probeInstallOffer() {
    if (!isAdmin || !isLinux) {
      return;
    }
    try {
      const response = await api<DesktopCaptureCapabilitiesResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-capabilities`);
      const capabilities: DesktopCaptureCapabilities = response.capabilities;
      setInstallOffer(capabilities.state === "ok" && Boolean(capabilities.can_install_gnome_screenshot) && !capabilities.gnome_screenshot_installed);
    } catch {
      // Sondagem de diagnóstico em melhor esforço — a falha da captura já foi exibida.
    }
  }

  async function startInstall() {
    setInstallBusy(true);
    setInstallState(t("Instalando gnome-screenshot no dispositivo..."));
    try {
      const response = await api<DesktopCaptureToolInstallResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-tool-installs`, {
        method: "POST",
        body: { tool: "gnome-screenshot" },
      });
      pollInstall(response.install.id);
    } catch (cause) {
      setInstallState(cause instanceof Error ? cause.message : t("Não foi possível solicitar a instalação da ferramenta."));
      setInstallBusy(false);
    }
  }

  function pollInstall(installID: string) {
    window.setTimeout(async () => {
      try {
        const response = await api<DesktopCaptureToolInstallResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-tool-installs/${encodeURIComponent(installID)}`);
        if (response.install.state === "running") {
          pollInstall(installID);
          return;
        }
        setInstallBusy(false);
        if (response.install.state === "ok") {
          setInstallOffer(false);
          setInstallState(t("gnome-screenshot instalado. Tente a captura novamente."));
        } else {
          setInstallState(response.install.error || t("A instalação da ferramenta não pôde ser concluída."));
        }
      } catch {
        setInstallBusy(false);
        setInstallState(t("Não foi possível acompanhar a instalação."));
      }
    }, 1500);
  }

  return (
    <span className="inline-flex flex-wrap items-center gap-2">
      <Button
        type="button"
        size="sm"
        variant="secondary"
        disabled={!available || phase === "capturing"}
        loading={!iconOnly && phase === "capturing"}
        aria-label={t("Capturar tela")}
        title={available
          ? t("Captura a área de trabalho agora e baixa o arquivo JPEG diretamente neste computador, sem exibição na página. Segue a política de consentimento local e é auditado.")
          : t("Disponível com o dispositivo online e agente 0.2.26 ou superior.")}
        onClick={() => void capture()}
      >
        {iconOnly ? (
          phase === "capturing" ? <Icon name="loader" size={14} className="animate-spin" /> : <Icon name="camera" size={14} />
        ) : (
          phase === "capturing" ? t("Capturando...") : phase === "done" ? t("Captura baixada") : t("Capturar tela")
        )}
      </Button>
      {phase === "error" && error ? (
        <span className="max-w-md truncate text-xs text-red-300" title={error}>{error}</span>
      ) : null}
      {phase === "error" && installOffer && !installBusy ? (
        <Button type="button" size="sm" variant="ghost" className="text-cyan-300" onClick={() => setInstallConfirmOpen(true)}>
          {t("Instalar gnome-screenshot")}
        </Button>
      ) : null}
      {installState ? (
        <span className="max-w-md truncate text-xs text-slate-400" title={installState}>{installState}</span>
      ) : null}
      {installConfirmOpen ? (
        <ConfirmDialog
          title={t("Instalar gnome-screenshot no dispositivo")}
          description={t("Em sessões GNOME/Wayland sem ferramenta de captura, o agente pode instalar o pacote gnome-screenshot pelo apt. A instalação altera o sistema do dispositivo e é auditada.")}
          confirmLabel={t("Instalar")}
          busy={installBusy}
          onCancel={() => setInstallConfirmOpen(false)}
          onConfirm={() => {
            setInstallConfirmOpen(false);
            void startInstall();
          }}
        />
      ) : null}
    </span>
  );
}
