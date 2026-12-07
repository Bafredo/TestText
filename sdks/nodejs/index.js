export const DEFAULT_BASE_URL = "https://devtext.site";

export class DevSMSError extends Error {
  constructor(message, { statusCode = 0, details = null } = {}) {
    super(message);
    this.name = "DevSMSError";
    this.statusCode = statusCode;
    this.details = details;
  }
}

function trimTrailingSlash(value) {
  return String(value || DEFAULT_BASE_URL).replace(/\/+$/, "");
}

function mapSendResponse(payload) {
  return {
    messageId: payload.id ?? "",
    status: payload.status ?? "",
    to: payload.to_number ?? "",
    message: payload.message ?? "",
    correlationId: payload.correlation_id ?? undefined,
    providerReference: payload.provider_reference ?? undefined,
    createdAt: payload.created_at ?? undefined,
    updatedAt: payload.updated_at ?? undefined
  };
}

export class DevSMSClient {
  constructor(apiKey, options = {}) {
    if (!String(apiKey || "").trim()) {
      throw new DevSMSError("apiKey is required");
    }

    const fetchImpl = options.fetch ?? globalThis.fetch?.bind(globalThis);
    if (!fetchImpl) {
      throw new DevSMSError(
        "fetch is not available in this runtime; pass options.fetch explicitly",
      );
    }

    this.apiKey = String(apiKey).trim();
    this.baseUrl = trimTrailingSlash(options.baseUrl);
    this.fetchImpl = fetchImpl;
  }

  async send({ to, message, correlationId } = {}) {
    if (!String(to || "").trim()) {
      throw new DevSMSError("to is required");
    }
    if (!String(message || "").trim()) {
      throw new DevSMSError("message is required");
    }

    const response = await this.fetchImpl(`${this.baseUrl}/v1/sms/send`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-API-Key": this.apiKey
      },
      body: JSON.stringify({
        to: String(to).trim(),
        message: String(message).trim(),
        ...(String(correlationId || "").trim()
          ? { correlation_id: String(correlationId).trim() }
          : {})
      })
    });

    const text = await response.text();
    let payload = {};
    if (text) {
      try {
        payload = JSON.parse(text);
      } catch {
        payload = { raw: text };
      }
    }

    if (!response.ok) {
      throw new DevSMSError(
        payload.error ?? `DevSMS request failed with status ${response.status}`,
        {
          statusCode: response.status,
          details: payload
        },
      );
    }

    return mapSendResponse(payload);
  }
}

export function createClient(apiKey, options = {}) {
  return new DevSMSClient(apiKey, options);
}
