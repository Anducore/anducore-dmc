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
    throw new ApiError(0, "network_error", "Não foi possível conectar ao servidor DMC.");
  }

  const text = await response.text();
  let data: unknown = {};
  if (text !== "") {
    try {
      data = JSON.parse(text);
    } catch {
      throw new ApiError(response.status, "invalid_response", "O servidor retornou uma resposta inválida.");
    }
  }

  if (!response.ok) {
    const error = typeof data === "object" && data !== null && "error" in data ? data.error : undefined;
    const code = typeof error === "object" && error !== null && "code" in error && typeof error.code === "string" ? error.code : "request_failed";
    const message = typeof error === "object" && error !== null && "message" in error && typeof error.message === "string" ? error.message : "A requisição falhou.";
    throw new ApiError(response.status, code, message);
  }

  return data as T;
}
