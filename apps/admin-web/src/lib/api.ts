import { translateDocumentLanguage } from "./i18n";
import type { BrowserFileUploadResponse } from "../types";

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

interface ApiOptions {
  method?: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
  body?: unknown;
}

async function responseError(response: Response): Promise<ApiError> {
  const text = await response.text();
  let data: unknown = {};
  if (text !== "") {
    try {
      data = JSON.parse(text);
    } catch {
      return new ApiError(response.status, "invalid_response", translateDocumentLanguage("O servidor retornou uma resposta inválida."));
    }
  }
  const error = typeof data === "object" && data !== null && "error" in data ? data.error : undefined;
  const code = typeof error === "object" && error !== null && "code" in error && typeof error.code === "string" ? error.code : "request_failed";
  const message = typeof error === "object" && error !== null && "message" in error && typeof error.message === "string" ? error.message : translateDocumentLanguage("A requisição falhou.");
  return new ApiError(response.status, code, message);
}

export async function api<T>(path: string, options: ApiOptions = {}): Promise<T> {
  const method = options.method ?? "GET";
  const headers: Record<string, string> = {};

  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json";
  }
  if (method !== "GET") {
    headers["X-DMC-Requested-With"] = "XMLHttpRequest";
  }

  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, {
      method,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }

  if (!response.ok) {
    throw await responseError(response);
  }
  const text = await response.text();
  if (text === "") {
    return {} as T;
  }
  try {
    return JSON.parse(text) as T;
  } catch {
    throw new ApiError(response.status, "invalid_response", translateDocumentLanguage("O servidor retornou uma resposta inválida."));
  }
}

function downloadFilename(contentDisposition: string | null, fallback = "anducore-dmc-backup.dmcbackup") {
  const encoded = contentDisposition?.match(/filename\*=(?:UTF-8'')?([^;]+)/i)?.[1];
  if (encoded) {
    try {
      return decodeURIComponent(encoded);
    } catch {
    }
  }
  const match = contentDisposition?.match(/filename="?([^";]+)"?/i);
  return match?.[1] ?? fallback;
}

export async function downloadBackupExport(passphrase: string) {
  let response: Response;
  try {
    response = await fetch("/api/v1/backups/export", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-DMC-Requested-With": "XMLHttpRequest",
      },
      body: JSON.stringify({ passphrase }),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  return {
    blob: await response.blob(),
    filename: downloadFilename(response.headers.get("Content-Disposition")),
  };
}

async function uploadBackupFile<T>(path: string, passphrase: string, file: File, fields: Record<string, string> = {}): Promise<T> {
  const formData = new FormData();
  formData.append("passphrase", passphrase);
  for (const [name, value] of Object.entries(fields)) {
    formData.append(name, value);
  }
  formData.append("backup", file);
  let response: Response;
  try {
    response = await fetch(path, {
      method: "POST",
      headers: { "X-DMC-Requested-With": "XMLHttpRequest" },
      body: formData,
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  try {
    return (await response.json()) as T;
  } catch {
    throw new ApiError(response.status, "invalid_response", translateDocumentLanguage("O servidor retornou uma resposta inválida."));
  }
}

export async function verifyBackupFile<T>(passphrase: string, file: File): Promise<T> {
  return uploadBackupFile<T>("/api/v1/backups/verify", passphrase, file);
}

export async function importBackupFile<T>(passphrase: string, file: File, confirmation: string): Promise<T> {
  return uploadBackupFile<T>("/api/v1/backups/import", passphrase, file, { confirmation });
}

export interface WindowsInstallerCMDOptions {
  server_url: string;
  allow_insecure_http: boolean;
  expires_in_minutes: number;
  max_uses: number;
  label?: string;
}

export async function downloadWindowsInstallerCMD(options: WindowsInstallerCMDOptions) {
  let response: Response;
  try {
    response = await fetch("/api/v1/agent-downloads/windows-installer-cmd", {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-DMC-Requested-With": "XMLHttpRequest",
      },
      body: JSON.stringify(options),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  return {
    blob: await response.blob(),
    filename: downloadFilename(response.headers.get("Content-Disposition"), "anducore-dmc-agent-windows-install.cmd"),
  };
}

function errorFromResponseBody(status: number, text: string): ApiError {
  try {
    const data = JSON.parse(text) as { error?: { code?: string; message?: string } };
    return new ApiError(status, data.error?.code || "request_failed", data.error?.message || translateDocumentLanguage("A requisição falhou."));
  } catch {
    return new ApiError(status, "request_failed", text || translateDocumentLanguage("A requisição falhou."));
  }
}

export interface BrowserFileTransferProgress {
  loaded: number;
  total: number;
}

export function uploadDeviceFile(deviceId: string, remotePath: string, file: File, collisionStrategy: "fail" | "overwrite" | "rename", onProgress?: (progress: BrowserFileTransferProgress) => void) {
  const xhr = new XMLHttpRequest();
  const query = new URLSearchParams({
    path: remotePath,
    size_bytes: String(file.size),
    overwrite: collisionStrategy === "overwrite" ? "true" : "false",
    collision_strategy: collisionStrategy,
    modified_at_ms: Number.isFinite(file.lastModified) ? String(Math.max(0, Math.floor(file.lastModified))) : "0",
  });
  const promise = new Promise<BrowserFileUploadResponse>((resolve, reject) => {
    xhr.upload.onprogress = (event) => {
      onProgress?.({ loaded: event.loaded, total: event.total || file.size });
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(JSON.parse(xhr.responseText));
        } catch {
          reject(new ApiError(xhr.status, "invalid_response", translateDocumentLanguage("O servidor retornou uma resposta inválida.")));
        }
        return;
      }
      reject(errorFromResponseBody(xhr.status, xhr.responseText));
    };
    xhr.onerror = () => reject(new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC.")));
    xhr.onabort = () => reject(new ApiError(0, "browser_transfer_cancelled", translateDocumentLanguage("Transferência cancelada.")));
    xhr.open("POST", `/api/v1/devices/${encodeURIComponent(deviceId)}/files/upload?${query.toString()}`);
    xhr.setRequestHeader("Content-Type", "application/octet-stream");
    xhr.setRequestHeader("X-DMC-Requested-With", "XMLHttpRequest");
    xhr.withCredentials = true;
    xhr.send(file);
  });
  return { promise, cancel: () => xhr.abort() };
}

export function downloadDeviceFile(deviceId: string, remotePath: string, onProgress?: (progress: BrowserFileTransferProgress) => void) {
  const controller = new AbortController();
  const query = new URLSearchParams({ path: remotePath });
  const promise = (async () => {
    let response: Response;
    try {
      response = await fetch(`/api/v1/devices/${encodeURIComponent(deviceId)}/files/download?${query.toString()}`, {
        credentials: "same-origin",
        headers: { "X-DMC-Requested-With": "XMLHttpRequest" },
        signal: controller.signal,
      });
    } catch (cause) {
      if (controller.signal.aborted) {
        throw new ApiError(0, "browser_transfer_cancelled", translateDocumentLanguage("Transferência cancelada."));
      }
      throw cause instanceof ApiError ? cause : new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
    }
    if (!response.ok) {
      throw await responseError(response);
    }
    const total = Number(response.headers.get("Content-Length") || 0);
    const filename = downloadFilename(response.headers.get("Content-Disposition"), "arquivo-remoto.bin");
    if (!response.body) {
      const blob = await response.blob();
      onProgress?.({ loaded: blob.size, total: total || blob.size });
      return { blob, filename };
    }
    const reader = response.body.getReader();
    const chunks: Uint8Array[] = [];
    let loaded = 0;
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) {
          break;
        }
        if (value) {
          chunks.push(value);
          loaded += value.byteLength;
          onProgress?.({ loaded, total });
        }
      }
    } catch (cause) {
      if (controller.signal.aborted) {
        throw new ApiError(0, "browser_transfer_cancelled", translateDocumentLanguage("Transferência cancelada."));
      }
      throw cause;
    }
    return { blob: new Blob(chunks as BlobPart[], { type: "application/octet-stream" }), filename };
  })();
  return { promise, cancel: () => controller.abort() };
}


// downloadDeviceRdpFile pede ao servidor o arquivo .rdp de conexão direta ao
// dispositivo. O endereço resolvido volta no cabeçalho X-DMC-RDP-Address para
// que a interface mostre para onde a conexão aponta; address opcional permite
// ao operador forçar host/IP manualmente.
export async function downloadDeviceRdpFile(deviceId: string, address?: string) {
  let response: Response;
  try {
    response = await fetch(`/api/v1/devices/${encodeURIComponent(deviceId)}/rdp-file`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-DMC-Requested-With": "XMLHttpRequest",
      },
      body: JSON.stringify(address ? { address } : {}),
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  return {
    blob: await response.blob(),
    filename: downloadFilename(response.headers.get("Content-Disposition"), "anducore-dmc.rdp"),
    address: response.headers.get("X-DMC-RDP-Address") || "",
  };
}

export async function downloadDesktopCaptureImage(deviceId: string, captureId: string): Promise<Blob> {
  let response: Response;
  try {
    response = await fetch(`/api/v1/devices/${encodeURIComponent(deviceId)}/desktop-captures/${encodeURIComponent(captureId)}/image`, {
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError(0, "network_error", translateDocumentLanguage("Não foi possível conectar ao servidor DMC."));
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  return response.blob();
}

export function saveBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  URL.revokeObjectURL(url);
}
