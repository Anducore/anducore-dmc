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
      return new ApiError(response.status, "invalid_response", "O portal retornou uma resposta inválida.");
    }
  }
  if (typeof data === "object" && data !== null) {
    const record = data as Record<string, unknown>;
    if (typeof record.error === "string" && typeof record.message === "string") {
      return new ApiError(response.status, record.error, record.message);
    }
    if (typeof record.error === "object" && record.error !== null) {
      const nested = record.error as Record<string, unknown>;
      const code = typeof nested.code === "string" ? nested.code : "request_failed";
      const message = typeof nested.message === "string" ? nested.message : "A requisição falhou.";
      return new ApiError(response.status, code, message);
    }
  }
  return new ApiError(response.status, "request_failed", "A requisição falhou.");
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
    throw new ApiError(0, "network_error", "Não foi possível conectar ao portal.");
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
    throw new ApiError(response.status, "invalid_response", "O portal retornou uma resposta inválida.");
  }
}

export function errorMessage(cause: unknown, fallback = "Não foi possível concluir a operação.") {
  return cause instanceof Error ? cause.message : fallback;
}
