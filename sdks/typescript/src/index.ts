import crypto from "node:crypto";

export interface SendItConfig {
  baseUrl?: string;
}

export interface SendEmailInput {
  stream?: string;
  from: string;
  to: string[];
  subject: string;
  html?: string;
  text?: string;
  headers?: Record<string, string>;
  tags?: Record<string, string>;
  options?: {
    zero_body_retention?: boolean;
    guard_mode?: "strict" | "balanced" | "monitor_only";
  };
}

export interface GuardCheckInput {
  stream_type?: "transactional" | "broadcast";
  from: string;
  to?: string;
  subject: string;
  html?: string;
  text?: string;
  check_dns?: boolean;
}

export interface VerifyInput {
  email: string;
  smtp_probe?: boolean;
}

export class SendItError extends Error {
  public readonly statusCode: number;
  public readonly code: string;
  public readonly raw?: unknown;

  constructor(statusCode: number, code: string, message: string, raw?: unknown) {
    super(message);
    this.name = "SendItError";
    this.statusCode = statusCode;
    this.code = code;
    this.raw = raw;
  }
}

export class SendIt {
  private readonly apiKey: string;
  private readonly baseUrl: string;

  constructor(apiKey: string, config?: SendItConfig) {
    if (!apiKey) throw new Error("SendIt API key is required");
    this.apiKey = apiKey;
    this.baseUrl = (config?.baseUrl ?? "https://api.send-it.io").replace(/\/+$/, "");
  }

  private async request<T>(
    method: string,
    path: string,
    body?: unknown,
    extraHeaders?: Record<string, string>
  ): Promise<T> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      method,
      headers: {
        Authorization: `Bearer ${this.apiKey}`,
        "Content-Type": "application/json",
        ...extraHeaders,
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
    const data = (await res.json()) as Record<string, unknown>;
    if (!res.ok) {
      const errObj = (data?.error ?? {}) as Record<string, string>;
      throw new SendItError(
        res.status,
        errObj.code ?? "api_error",
        errObj.message ?? `Send-It API returned HTTP ${res.status}`,
        data
      );
    }
    return data as T;
  }

  public readonly emails = {
    send: (input: SendEmailInput, opts?: { idempotencyKey?: string }) =>
      this.request<Record<string, unknown>>(
        "POST",
        "/v1/emails",
        input,
        opts?.idempotencyKey ? { "Idempotency-Key": opts.idempotencyKey } : undefined
      ),
    batch: (messages: SendEmailInput[]) =>
      this.request<Record<string, unknown>>("POST", "/v1/emails/batch", { messages }),
  };

  public readonly guard = {
    check: (input: GuardCheckInput) =>
      this.request<Record<string, unknown>>("POST", "/v1/guard/check", input),
    trust: () => this.request<Record<string, unknown>>("GET", "/v1/trust"),
  };

  public readonly verify = {
    single: (input: VerifyInput) =>
      this.request<Record<string, unknown>>("POST", "/v1/verify", input),
    bulk: (emails: string[], smtpProbe = false) =>
      this.request<Record<string, unknown>>("POST", "/v1/verify/bulk", {
        emails,
        smtp_probe: smtpProbe,
      }),
  };

  public readonly domains = {
    list: () => this.request<Record<string, unknown>>("GET", "/v1/domains"),
    create: (domainName: string) =>
      this.request<Record<string, unknown>>("POST", "/v1/domains", { domain_name: domainName }),
    verify: (domainId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/domains/${domainId}/verify`),
  };

  public readonly campaigns = {
    create: (input: {
      name: string;
      audience_id: string;
      from: string;
      subject: string;
      html_body?: string;
      text_body?: string;
    }) => this.request<Record<string, unknown>>("POST", "/v1/campaigns", input),
    preflight: (campaignId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${campaignId}/preflight`),
    send: (campaignId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${campaignId}/send`),
  };
}

/**
 * Verifies a Send-It HMAC-SHA256 webhook signature (X-SendIt-Timestamp + X-SendIt-Signature)
 * with 5-minute replay protection and constant-time comparison.
 */
export function verifySendItWebhook(
  rawBody: string,
  timestamp: string,
  signatureHeader: string,
  secret: string
): boolean {
  const ts = Number(timestamp);
  if (!Number.isFinite(ts)) return false;
  const ageSec = Math.abs(Math.floor(Date.now() / 1000) - ts);
  if (ageSec > 300) return false;

  const expected =
    "v1=" + crypto.createHmac("sha256", secret).update(`${timestamp}.${rawBody}`).digest("hex");
  const sigBuf = Buffer.from(signatureHeader);
  const expBuf = Buffer.from(expected);
  return sigBuf.length === expBuf.length && crypto.timingSafeEqual(sigBuf, expBuf);
}
