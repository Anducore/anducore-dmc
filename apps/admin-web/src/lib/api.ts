import { translateDocumentLanguage } from "./i18n";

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
