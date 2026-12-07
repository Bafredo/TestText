export declare const DEFAULT_BASE_URL = "https://devtext.site";

export type SendSMSParams = {
  to: string;
  message: string;
  correlationId?: string;
};

export type SendSMSResponse = {
  messageId: string;
  status: string;
  to: string;
  message: string;
  correlationId?: string;
  providerReference?: string;
  createdAt?: string;
  updatedAt?: string;
};

export type DevSMSClientOptions = {
  baseUrl?: string;
  fetch?: typeof fetch;
};

export declare class DevSMSError extends Error {
  statusCode: number;
  details: unknown;
  constructor(
    message: string,
    options?: {
      statusCode?: number;
      details?: unknown;
    },
  );
}

export declare class DevSMSClient {
  constructor(apiKey: string, options?: DevSMSClientOptions);
  send(params: SendSMSParams): Promise<SendSMSResponse>;
}

export declare function createClient(
  apiKey: string,
  options?: DevSMSClientOptions,
): DevSMSClient;
