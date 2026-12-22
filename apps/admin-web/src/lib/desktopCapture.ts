import { api, downloadDesktopCaptureImage, saveBlobDownload } from "./api";
import type { DesktopCaptureResponse } from "../types";

export interface DesktopCaptureDownloadResult {
  ok: boolean;
  error?: string;
  // Indica que a captura falhou no dispositivo (não na comunicação com o
  // servidor) — usado para decidir se vale sondar a oferta de instalação do
  // gnome-screenshot.
  captureFailed?: boolean;
}

// Fluxo compartilhado de captura estática com download direto: solicita a
// captura ao agente pelo servidor, acompanha a conclusão e baixa o JPEG para
// o computador do navegador. Usado tanto pelo botão da guia de desktop remoto
// quanto pelo menu de ações rápidas da lista de dispositivos. A política de
// consentimento local é aplicada pelo agente e a operação é auditada no
// servidor em qualquer um dos caminhos.
export async function captureDesktopAndDownload(
  deviceId: string,
  deviceDisplayName: string,
  genericError: string,
  pollIntervalMs = 700,
  maxAttempts = 90,
): Promise<DesktopCaptureDownloadResult> {
  let captureID: string;
  try {
    const response = await api<DesktopCaptureResponse>(`/devices/${encodeURIComponent(deviceId)}/desktop-captures`, {
      method: "POST",
      body: { max_width: 1920, max_height: 1080, jpeg_quality: 75, method: "auto" },
    });
    captureID = response.capture.id;
  } catch (cause) {
    return { ok: false, error: cause instanceof Error ? cause.message : genericError };
  }

  for (let attempt = 0; attempt < maxAttempts; attempt += 1) {
    await new Promise((resolve) => window.setTimeout(resolve, pollIntervalMs));
    let capture: DesktopCaptureResponse["capture"];
    try {
      const response = await api<DesktopCaptureResponse>(
        `/devices/${encodeURIComponent(deviceId)}/desktop-captures/${encodeURIComponent(captureID)}`,
      );
      capture = response.capture;
    } catch (cause) {
      return { ok: false, error: cause instanceof Error ? cause.message : genericError };
    }
    if (capture.state === "running") {
      continue;
    }
    if (capture.state === "completed") {
      try {
        const blob = await downloadDesktopCaptureImage(deviceId, captureID);
        saveBlobDownload(blob, `captura-${deviceDisplayName || deviceId}-${captureID}.jpg`);
        return { ok: true };
      } catch (cause) {
        return { ok: false, error: cause instanceof Error ? cause.message : genericError };
      }
    }
    return { ok: false, error: capture.error || genericError, captureFailed: true };
  }
  return { ok: false, error: genericError, captureFailed: true };
}
