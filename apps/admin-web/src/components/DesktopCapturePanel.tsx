import { useEffect, useMemo, useRef, useState } from "react";
import { api, downloadDesktopCaptureImage, saveBlobDownload } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { DesktopCapture, DesktopCaptureCapabilities, DesktopCaptureCapabilitiesResponse, DesktopCaptureResponse, DesktopCaptureToolInstall, DesktopCaptureToolInstallResponse, Device } from "../types";
import { versionAtLeast } from "./RemoteOperations";
import { Alert, Button, ConfirmDialog, StatusBadge } from "./ui";

type CaptureQuality = "65" | "75" | "85";
type CaptureSize = "1280" | "1920" | "2560";

const captureSizeDimensions: Record<CaptureSize, { width: number; height: number; label: string }> = {
  "1280": { width: 1280, height: 720, label: "1280×720" },
  "1920": { width: 1920, height: 1080, label: "1920×1080" },
  "2560": { width: 2560, height: 1440, label: "2560×1440" },
};

function captureStatusLabel(state: DesktopCapture["state"], t: (message: string) => string) {
  return {
    running: t("Capturando"),
    completed: t("Concluída"),
    failed: t("Falhou"),
    unsupported: t("Não suportada"),
  }[state];
}

function captureStatusTone(state: DesktopCapture["state"]) {
  return {
    running: "info",
    completed: "success",
    failed: "error",
    unsupported: "warning",
  }[state] as "info" | "success" | "error" | "warning";
}

function mechanismLabel(mechanism: string | undefined, t: (message: string) => string) {
  switch (mechanism) {
    case "windows_gdi_session_helper":
      return t("Windows GDI na sessão interativa");
    case "linux_imagemagick_import":
      return t("ImageMagick import em X11");
    case "linux_native_x11":
      return t("Captura nativa X11 (sem dependências)");
    case "linux_grim":
      return t("grim em Wayland/wlroots");
    case "linux_portal_xdg":
      return t("Portal XDG (Wayland)");
    case "linux_gnome_screenshot":
      return t("gnome-screenshot");
    case "linux_spectacle":
      return t("KDE Spectacle");
    default:
      return mechanism || "—";
  }
}

function captureMethodLabel(method: string, t: (message: string) => string) {
  switch (method) {
    case "native-x11":
      return t("Captura nativa X11 (sem dependências)");
    case "portal-xdg":
      return t("Portal XDG (Wayland)");
    case "imagemagick":
      return t("ImageMagick import");
    case "gnome-screenshot":
      return t("gnome-screenshot");
    case "grim":
      return t("grim");
    case "spectacle":
      return t("KDE Spectacle");
    default:
      return method;
  }
}

function formatBytes(bytes: number | undefined) {
  if (!bytes) {
    return "—";
  }
  if (bytes >= 1024 * 1024) {
    return `${(bytes / (1024 * 1024)).toFixed(1)} MiB`;
  }
  return `${Math.max(1, Math.round(bytes / 1024))} KiB`;
}

function captureDimensions(capture: DesktopCapture) {
  if (!capture.width || !capture.height) {
    return "—";
  }
  if (capture.source_width && capture.source_height && (capture.source_width !== capture.width || capture.source_height !== capture.height)) {
    return `${capture.width}×${capture.height} (${capture.source_width}×${capture.source_height} originais)`;
  }
  return `${capture.width}×${capture.height}`;
}

export default function DesktopCapturePanel({ device, isAdmin = false }: { device: Device; isAdmin?: boolean }) {
  const { t } = usePreferences();
  const [capture, setCapture] = useState<DesktopCapture | null>(null);
  const [capabilities, setCapabilities] = useState<DesktopCaptureCapabilities | null>(null);
  const [capabilitiesError, setCapabilitiesError] = useState("");
  const [loadingCapabilities, setLoadingCapabilities] = useState(false);
  const [method, setMethod] = useState("auto");
  const [install, setInstall] = useState<DesktopCaptureToolInstall | null>(null);
  const [installConfirmOpen, setInstallConfirmOpen] = useState(false);
  const [installStarting, setInstallStarting] = useState(false);
  const [installError, setInstallError] = useState("");
  const [imageURL, setImageURL] = useState("");
  const [imageBlob, setImageBlob] = useState<Blob | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const [starting, setStarting] = useState(false);
  const [loadingImage, setLoadingImage] = useState(false);
  const [error, setError] = useState("");
  const [imageError, setImageError] = useState("");
  const [size, setSize] = useState<CaptureSize>("1920");
  const [quality, setQuality] = useState<CaptureQuality>("75");
  const imageAttemptedFor = useRef("");
  const osType = device.os_type?.toLowerCase() ?? "";
  const platformSupported = osType === "windows" || osType === "linux";
  const agentSupported = versionAtLeast(device.agent_version, 0, 2, 26);
  const extrasSupported = versionAtLeast(device.agent_version, 0, 2, 27);
  const isLinux = osType === "linux";
  const canProbeCapabilities = extrasSupported && device.status === "online" && platformSupported;
  const offerInstall = isAdmin && isLinux && capabilities?.state === "ok" && capabilities.can_install_gnome_screenshot && !capabilities.gnome_screenshot_installed;
  const selectableMethods = capabilities?.state === "ok" && capabilities.available_methods?.length ? capabilities.available_methods : [];
  const canCapture = device.status === "online" && platformSupported && agentSupported && capture?.state !== "running";

  const unavailableReason = useMemo(() => {
    if (!platformSupported) {
      return t("Captura de desktop está disponível inicialmente apenas para agentes Windows e Linux.");
    }
    if (!agentSupported) {
      return t("Captura de desktop exige agente 0.2.26 ou superior. Atualize o agente antes de usar este recurso.");
    }
    if (device.status !== "online") {
      return t("O dispositivo precisa estar online para capturar a área de trabalho.");
    }
    return "";
  }, [agentSupported, device.status, platformSupported, t]);

  useEffect(() => {
    return () => {
      if (imageURL) {
        URL.revokeObjectURL(imageURL);
      }
    };
  }, [imageURL]);

  async function loadCapabilities() {
    if (!canProbeCapabilities || loadingCapabilities) {
      return;
    }
    setLoadingCapabilities(true);
    setCapabilitiesError("");
    try {
      const response = await api<DesktopCaptureCapabilitiesResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-capabilities`);
      setCapabilities(response.capabilities);
    } catch (cause) {
      setCapabilitiesError(cause instanceof Error ? cause.message : t("Não foi possível sondar as capacidades de captura."));
    } finally {
      setLoadingCapabilities(false);
    }
  }

  useEffect(() => {
    setCapabilities(null);
    setCapabilitiesError("");
    setMethod("auto");
    if (canProbeCapabilities) {
      void loadCapabilities();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [device.id, device.status, device.agent_version]);

  async function loadImage(captureID: string) {
    if (imageAttemptedFor.current === captureID) {
      return;
    }
    imageAttemptedFor.current = captureID;
    setLoadingImage(true);
    setImageError("");
    try {
      const blob = await downloadDesktopCaptureImage(device.id, captureID);
      const nextURL = URL.createObjectURL(blob);
      setImageURL((current) => {
        if (current) {
          URL.revokeObjectURL(current);
        }
        return nextURL;
      });
      setImageBlob(blob);
    } catch (cause) {
      setImageError(cause instanceof Error ? cause.message : t("Não foi possível carregar a imagem capturada."));
    } finally {
      setLoadingImage(false);
    }
  }

  useEffect(() => {
    if (!capture || capture.state !== "running") {
      return;
    }
    let cancelled = false;
    const interval = window.setInterval(() => {
      void (async () => {
        try {
          const response = await api<DesktopCaptureResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-captures/${encodeURIComponent(capture.id)}`);
          if (!cancelled) {
            setCapture(response.capture);
          }
        } catch (cause) {
          if (!cancelled) {
            setError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar a captura."));
          }
        }
      })();
    }, 700);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [capture, device.id, t]);

  useEffect(() => {
    if (capture?.state === "completed") {
      void loadImage(capture.id);
    }
  }, [capture?.id, capture?.state]);

  async function startCapture() {
    if (!canCapture || starting) {
      return;
    }
    setStarting(true);
    setError("");
    setImageError("");
    imageAttemptedFor.current = "";
    setImageBlob(null);
    setImageURL((current) => {
      if (current) {
        URL.revokeObjectURL(current);
      }
      return "";
    });
    try {
      const dimensions = captureSizeDimensions[size];
      const response = await api<DesktopCaptureResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-captures`, {
        method: "POST",
        body: {
          max_width: dimensions.width,
          max_height: dimensions.height,
          jpeg_quality: Number(quality),
          method,
        },
      });
      setCapture(response.capture);
      setConfirmOpen(false);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a captura de desktop."));
    } finally {
      setStarting(false);
    }
  }

  async function startInstall() {
    if (installStarting) {
      return;
    }
    setInstallStarting(true);
    setInstallError("");
    try {
      const response = await api<DesktopCaptureToolInstallResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-tool-installs`, {
        method: "POST",
        body: { tool: "gnome-screenshot" },
      });
      setInstall(response.install);
      setInstallConfirmOpen(false);
    } catch (cause) {
      setInstallError(cause instanceof Error ? cause.message : t("Não foi possível solicitar a instalação da ferramenta."));
    } finally {
      setInstallStarting(false);
    }
  }

  useEffect(() => {
    if (!install || install.state !== "running") {
      return;
    }
    let cancelled = false;
    const interval = window.setInterval(() => {
      void (async () => {
        try {
          const response = await api<DesktopCaptureToolInstallResponse>(`/devices/${encodeURIComponent(device.id)}/desktop-capture-tool-installs/${encodeURIComponent(install.id)}`);
          if (!cancelled) {
            setInstall(response.install);
          }
        } catch (cause) {
          if (!cancelled) {
            setInstallError(cause instanceof Error ? cause.message : t("Não foi possível acompanhar a instalação."));
          }
        }
      })();
    }, 2000);
    return () => {
      cancelled = true;
      window.clearInterval(interval);
    };
  }, [install, device.id, t]);

  useEffect(() => {
    if (install?.state === "ok") {
      void loadCapabilities();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [install?.state]);

  function downloadImage() {
    if (!imageBlob || !capture) {
      return;
    }
    saveBlobDownload(imageBlob, `captura-${device.name || device.hostname || device.id}-${capture.id}.jpg`);
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col overflow-y-auto p-3 sm:p-4">
      <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-4 sm:p-5">
        <div className="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
          <div className="min-w-0">
            <h2 className="text-sm font-semibold tracking-wide text-slate-100">{t("Visualização remota da área de trabalho")}</h2>
            <p className="mt-1 max-w-3xl text-sm leading-6 text-slate-400">
              {t("Captura estática e sob demanda da sessão gráfica ativa. Nesta primeira etapa não há streaming contínuo nem controle de mouse/teclado; cada imagem exige ação explícita do operador, segue a política de indicação/consentimento local e permanece somente em memória por poucos minutos.")}
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {capture ? <StatusBadge tone={captureStatusTone(capture.state)}>{captureStatusLabel(capture.state, t)}</StatusBadge> : null}
            <Button type="button" size="sm" disabled={!canCapture} onClick={() => setConfirmOpen(true)}>
              {capture?.state === "running" ? t("Captura em andamento") : t("Capturar tela agora")}
            </Button>
          </div>
        </div>

        {unavailableReason ? <div className="mt-4"><Alert variant="info">{unavailableReason}</Alert></div> : null}
        {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
        {capture?.error ? <div className="mt-4"><Alert variant={capture.state === "unsupported" ? "info" : "error"}>{capture.error}</Alert></div> : null}

        {canProbeCapabilities ? (
          <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/50 px-3.5 py-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs font-medium uppercase tracking-wide text-slate-400">{t("Capacidades de captura do dispositivo")}</p>
              <Button type="button" size="sm" variant="secondary" disabled={loadingCapabilities} onClick={() => void loadCapabilities()}>
                {loadingCapabilities ? t("Sondando...") : t("Sondar novamente")}
              </Button>
            </div>
            {capabilitiesError ? <div className="mt-2"><Alert variant="error">{capabilitiesError}</Alert></div> : null}
            {capabilities ? (
              <div className="mt-2 text-sm leading-6 text-slate-300">
                {capabilities.state !== "ok" ? (
                  <Alert variant="info">{capabilities.error || t("Sondagem de capacidades indisponível neste agente.")}</Alert>
                ) : (
                  <>
                    <p>
                      {t("Sessão")}: <span className="font-semibold text-slate-100">{capabilities.session_type || "—"}</span>
                      {capabilities.session_username ? <> {t("de")} <span className="font-semibold text-slate-100">{capabilities.session_username}</span></> : null}
                      {capabilities.desktop_environment ? <> · {capabilities.desktop_environment.toUpperCase()}</> : null}
                      {capabilities.distro_id ? <> · {capabilities.distro_id}</> : null}
                    </p>
                    <p className="mt-1">
                      {t("Métodos disponíveis")}:{" "}
                      <span className="font-semibold text-slate-100">
                        {capabilities.available_methods?.length ? capabilities.available_methods.join(", ") : t("nenhum método utilizável no momento")}
                      </span>
                    </p>
                    {isLinux && capabilities.gnome_screenshot_installed ? (
                      <p className="mt-1 text-xs text-slate-500">{t("gnome-screenshot instalado e utilizável como método alternativo.")}</p>
                    ) : null}
                  </>
                )}
              </div>
            ) : loadingCapabilities ? (
              <p className="mt-2 text-sm text-slate-400">{t("Sondando os mecanismos de captura do agente...")}</p>
            ) : null}
          </div>
        ) : null}

        {offerInstall || install ? (
          <div className="mt-4 rounded-md border border-slate-800 bg-slate-950/50 px-3.5 py-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="min-w-0">
                <p className="text-xs font-medium uppercase tracking-wide text-slate-400">{t("Instalação opcional do gnome-screenshot")}</p>
                <p className="mt-1 text-sm leading-6 text-slate-400">
                  {t("Em sessões GNOME/Wayland sem ferramenta de captura, o agente pode instalar o pacote gnome-screenshot pelo apt. A instalação altera o sistema do dispositivo e é auditada.")}
                </p>
              </div>
              {offerInstall && (!install || install.state === "failed" || install.state === "unsupported") ? (
                <Button type="button" size="sm" variant="secondary" onClick={() => setInstallConfirmOpen(true)}>
                  {t("Instalar gnome-screenshot")}
                </Button>
              ) : null}
            </div>
            {installError ? <div className="mt-2"><Alert variant="error">{installError}</Alert></div> : null}
            {install ? (
              <div className="mt-2 text-sm leading-6">
                {install.state === "running" ? (
                  <div className="flex items-center gap-3 text-cyan-100">
                    <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-cyan-300" aria-hidden="true" />
                    <span>{t("Instalando gnome-screenshot no dispositivo; isso pode levar alguns minutos...")}</span>
                  </div>
                ) : null}
                {install.state === "ok" ? (
                  <Alert variant="success">{t("gnome-screenshot instalado e confirmado pelo agente. O método já pode ser selecionado para captura.")}</Alert>
                ) : null}
                {install.state === "failed" || install.state === "unsupported" ? (
                  <Alert variant="error">{install.error || t("A instalação não foi concluída.")}</Alert>
                ) : null}
                {install.output_tail ? (
                  <details className="mt-2">
                    <summary className="cursor-pointer text-xs text-slate-500 transition hover:text-slate-300">{t("Saída do gerenciador de pacotes")}</summary>
                    <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap rounded border border-slate-800 bg-slate-950 p-2 text-xs text-slate-400">{install.output_tail}</pre>
                  </details>
                ) : null}
              </div>
            ) : null}
          </div>
        ) : null}

        {capture?.state === "running" ? (
          <div className="mt-4 rounded-md border border-cyan-500/20 bg-cyan-500/5 px-4 py-3">
            <div className="flex items-center gap-3">
              <span className="h-2.5 w-2.5 animate-pulse rounded-full bg-cyan-300" aria-hidden="true" />
              <div>
                <p className="text-sm text-cyan-100">{t("Aguardando consentimento/indicação local e captura pelo agente...")}</p>
                <p className="mt-1 text-xs text-cyan-200/75">{t("Se a sessão estiver bloqueada, em tela segura ou sem ferramenta gráfica compatível, a operação falhará explicitamente.")}</p>
              </div>
            </div>
          </div>
        ) : null}

        {capture ? (
          <dl className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
            <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
              <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Dimensões")}</dt>
              <dd className="mt-1 text-sm font-semibold text-slate-100">{captureDimensions(capture)}</dd>
            </div>
            <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
              <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Mecanismo")}</dt>
              <dd className="mt-1 text-sm font-semibold text-slate-100">{mechanismLabel(capture.mechanism, t)}</dd>
            </div>
            <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
              <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Tamanho JPEG")}</dt>
              <dd className="mt-1 text-sm font-semibold text-slate-100">{formatBytes(capture.image_bytes)}</dd>
            </div>
            <div className="rounded-md border border-slate-800 bg-slate-950/50 px-3 py-2.5">
              <dt className="text-xs uppercase tracking-wide text-slate-500">{t("Captura/codificação")}</dt>
              <dd className="mt-1 text-sm font-semibold text-slate-100">{capture.capture_duration_ms ?? "—"} ms / {capture.encode_duration_ms ?? "—"} ms</dd>
            </div>
          </dl>
        ) : null}

        {capture?.warnings?.length ? (
          <div className="mt-4 rounded-md border border-amber-500/30 bg-amber-500/10 px-3.5 py-2.5 text-sm text-amber-100">
            <p className="font-medium">{t("Avisos da captura")}</p>
            <ul className="mt-1 list-inside list-disc space-y-1 text-amber-100/85">
              {capture.warnings.map((warning) => <li key={warning}>{warning}</li>)}
            </ul>
          </div>
        ) : null}

        <div className="mt-4 min-h-48 rounded-lg border border-slate-800 bg-slate-950/80 p-3">
          {capture && imageURL ? (
            <div>
              <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                <p className="text-xs text-slate-500">{t("Imagem temporária carregada somente nesta sessão do navegador.")}</p>
                <div className="flex items-center gap-2">
                  <span className="max-w-72 text-right text-[11px] leading-4 text-slate-500">{t("Baixar cria uma cópia persistente no computador do operador.")}</span>
                  <a className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1.5 text-xs text-slate-200 transition hover:border-cyan-500/40" href={`/api/v1/devices/${encodeURIComponent(device.id)}/desktop-captures/${encodeURIComponent(capture.id)}/image`} target="_blank" rel="noopener noreferrer">{t("Abrir em nova guia")}</a>
                  <Button type="button" size="sm" variant="secondary" onClick={downloadImage}>{t("Baixar JPEG")}</Button>
                </div>
              </div>
              <img src={imageURL} alt={t("Captura da área de trabalho do dispositivo")} className="mx-auto max-h-[72dvh] w-auto max-w-full rounded border border-slate-800 object-contain shadow-2xl" />
            </div>
          ) : loadingImage ? (
            <div className="flex h-48 items-center justify-center text-sm text-slate-400">{t("Carregando imagem capturada...")}</div>
          ) : imageError ? (
            <div className="flex h-48 items-center justify-center p-4 text-center text-sm text-red-200">{imageError}</div>
          ) : (
            <div className="flex h-48 items-center justify-center p-6 text-center">
              <div className="max-w-xl">
                <p className="text-sm font-medium text-slate-300">{t("Nenhuma captura disponível")}</p>
                <p className="mt-2 text-sm leading-6 text-slate-500">{t("Use “Capturar tela agora” para solicitar uma imagem única. O resultado não é gravado no banco de dados nem em disco pelo servidor.")}</p>
              </div>
            </div>
          )}
        </div>
      </div>

      {confirmOpen ? (
        <ConfirmDialog
          title={t("Capturar área de trabalho agora?")}
          description={t("A captura pode revelar documentos, credenciais visíveis, notificações e outras informações confidenciais exibidas na tela do usuário. Confirme que esta visualização é necessária e autorizada. Dependendo da política do servidor, o usuário local será notificado ou precisará autorizar explicitamente.")}
          confirmLabel={t("Capturar tela")}
          busy={starting}
          onConfirm={() => void startCapture()}
          onCancel={() => setConfirmOpen(false)}
        >
          <div className="mt-4 grid gap-3 sm:grid-cols-2">
            <label className="block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Dimensão máxima")}</span>
              <select className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20" value={size} onChange={(event) => setSize(event.target.value as CaptureSize)}>
                <option value="1280">{captureSizeDimensions["1280"].label}</option>
                <option value="1920">{captureSizeDimensions["1920"].label}</option>
                <option value="2560">{captureSizeDimensions["2560"].label}</option>
              </select>
            </label>
            <label className="block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Qualidade JPEG")}</span>
              <select className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20" value={quality} onChange={(event) => setQuality(event.target.value as CaptureQuality)}>
                <option value="65">{t("Menor banda (65)")}</option>
                <option value="75">{t("Equilibrada (75)")}</option>
                <option value="85">{t("Maior nitidez (85)")}</option>
              </select>
            </label>
          </div>
          {selectableMethods.length > 0 ? (
            <label className="mt-3 block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Método de captura")}</span>
              <select className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20" value={method} onChange={(event) => setMethod(event.target.value)}>
                <option value="auto">{t("Automático (recomendado)")}</option>
                {selectableMethods.map((available) => (
                  <option key={available} value={available}>{captureMethodLabel(available, t)}</option>
                ))}
              </select>
            </label>
          ) : null}
          <p className="mt-3 text-xs leading-5 text-slate-500">{t("Telas múltiplas são capturadas como a área virtual completa nesta etapa e reduzidas proporcionalmente para caber na dimensão escolhida, preservando monitores em orientação retrato ou paisagem.")}</p>
        </ConfirmDialog>
      ) : null}

      {installConfirmOpen ? (
        <ConfirmDialog
          title={t("Instalar gnome-screenshot no dispositivo?")}
          description={t("O agente executará a instalação do pacote gnome-screenshot usando o gerenciador de pacotes apt do sistema, com privilégios de administrador no dispositivo. Somente este pacote específico pode ser instalado por este recurso. A operação é auditada e pode levar alguns minutos.")}
          confirmLabel={t("Instalar ferramenta")}
          busy={installStarting}
          onConfirm={() => void startInstall()}
          onCancel={() => setInstallConfirmOpen(false)}
        />
      ) : null}
    </div>
  );
}
