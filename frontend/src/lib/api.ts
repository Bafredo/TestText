function resolveAPIBaseURL() {
  const configured = (import.meta.env.VITE_API_BASE_URL || "").trim();
  if (!configured || typeof window === "undefined") {
    return configured;
  }

  try {
    const url = new URL(configured, window.location.origin);
    const configuredIsLoopback = ["localhost", "127.0.0.1", "::1"].includes(url.hostname);
    const currentIsLoopback = ["localhost", "127.0.0.1", "::1"].includes(window.location.hostname);
    if (configuredIsLoopback && !currentIsLoopback) {
      return "";
    }
  } catch {
    return configured;
  }

  return configured;
}

export const API_BASE_URL = resolveAPIBaseURL();

function resolveDocsBaseURL() {
  const fallback = "https://devtext.site";

  if (API_BASE_URL) {
    if (typeof window === "undefined") {
      return API_BASE_URL.replace(/\/$/, "");
    }
    try {
      return new URL(API_BASE_URL, window.location.origin).toString().replace(/\/$/, "");
    } catch {
      return API_BASE_URL.replace(/\/$/, "");
    }
  }

  if (typeof window !== "undefined") {
    return window.location.origin.replace(/\/$/, "");
  }

  return fallback;
}

export const API_DOCS_BASE_URL = resolveDocsBaseURL();

type RequestOptions = {
  method?: string;
  token?: string | null;
  body?: unknown;
  apiKey?: string | null;
};

export class APIError extends Error {
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

export async function apiRequest<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const headers = new Headers();
  headers.set("Content-Type", "application/json");
  if (options.token) {
    headers.set("Authorization", `Bearer ${options.token}`);
  }
  if (options.apiKey) {
    headers.set("X-API-Key", options.apiKey);
  }

  const response = await fetch(`${API_BASE_URL}${path}`, {
    method: options.method ?? "GET",
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined
  });

  if (response.status === 204) {
    return undefined as T;
  }

  const text = await response.text();
  const payload = text ? JSON.parse(text) : {};
  if (!response.ok) {
    throw new APIError(payload.error ?? "Request failed", response.status);
  }
  return payload as T;
}
