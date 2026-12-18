export interface SendItConfig {
  baseUrl?: string;
  timeoutMs?: number;
  maxRetries?: number;
  fetch?: typeof fetch;
}

export interface AttachmentMeta {
  filename: string;
  content_type: string;
  size_bytes: number;
}

export interface SendEmailInput {
  stream?: string;
  from: string;
  to: string[];
  subject?: string;
  html?: string;
  text?: string;
  template_id?: string;
  template_version?: number;
  locale?: string;
  variables?: Record<string, unknown>;
  send_at?: string;
  headers?: Record<string, string>;
  tags?: Record<string, string>;
  attachments?: AttachmentMeta[];
  options?: {
    zero_body_retention?: boolean;
    guard_mode?: "strict" | "balanced" | "monitor_only";
    sandbox?: boolean;
  };
}

export interface GuardVerdict {
  verdict: "pass" | "quarantine" | "block" | string;
  grade?: string;
  deliverability_score?: number;
  spam_score?: number;
  ai_phish_score?: number;
  ai_threat_category?: string;
  reasons?: string[];
}

export interface SendEmailResponse {
  id: string;
  status: string;
  stream?: string;
  delivery_backend?: string;
  idempotent?: boolean;
  guard?: GuardVerdict;
  created_at?: string;
}

export interface BatchSendResponse {
  total: number;
  summary: Record<string, number>;
  results: Array<{
    index: number;
    http_status?: number;
    status: string;
    error?: string;
    result?: SendEmailResponse;
  }>;
}

export interface GuardCheckInput {
  stream_type?: "transactional" | "broadcast";
  from: string;
  to?: string;
  subject: string;
  html?: string;
  text?: string;
  headers?: Record<string, string>;
  attachments?: AttachmentMeta[];
  check_dns?: boolean;
}

export interface GuardCheckResponse {
  deliverability_score: number;
  grade: string;
  predicted_verdict: string;
  guard: GuardVerdict;
  dns_audit?: Record<string, unknown>;
}

export interface VerifyInput {
  email: string;
  smtp_probe?: boolean;
}

export interface VerifyResponse {
  email: string;
  verdict: "deliverable" | "risky" | "undeliverable" | string;
  risk_score: number;
  did_you_mean?: string;
  rfc_status_code?: string;
  is_disposable?: boolean;
  is_role_based?: boolean;
}

export interface DomainRecord {
  id: string;
  domain_name: string;
  status: string;
  dkim_selector?: string;
  spf_verified?: boolean;
  dkim_verified?: boolean;
  dmarc_verified?: boolean;
}

export interface CampaignInput {
  name: string;
  audience_id: string;
  from: string;
  subject: string;
  html_body?: string;
  text_body?: string;
  template_id?: string;
}

export interface WebhookInput {
  url: string;
  events: string[];
  description?: string;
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

const enc = (value: string): string => encodeURIComponent(value);

const RETRYABLE_STATUSES = new Set([429, 502, 503, 504]);

export class SendIt {
  private readonly apiKey: string;
  private readonly baseUrl: string;
  private readonly timeoutMs: number;
  private readonly maxRetries: number;
  private readonly fetchImpl: typeof fetch;

  constructor(apiKey: string, config?: SendItConfig) {
    const trimmed = (apiKey ?? "").trim();
    if (!trimmed) {
      throw new Error("SendIt API key is required");
    }
    this.apiKey = trimmed;
    this.baseUrl = (config?.baseUrl ?? "https://api.send-it.io").replace(/\/+$/, "");
    this.timeoutMs = config?.timeoutMs && config.timeoutMs > 0 ? config.timeoutMs : 15_000;
    this.maxRetries = config?.maxRetries !== undefined && config.maxRetries >= 0 ? config.maxRetries : 2;
    this.fetchImpl = config?.fetch ?? globalThis.fetch;
  }

  private async request<T>(
    method: string,
    path: string,
    body?: unknown,
    extraHeaders?: Record<string, string>,
    rawText = false
  ): Promise<T> {
    let attempt = 0;
    while (true) {
      attempt++;
      const signal =
        typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function"
          ? AbortSignal.timeout(this.timeoutMs)
          : undefined;

      let res: Response;
      try {
        res = await this.fetchImpl(`${this.baseUrl}${path}`, {
          method,
          headers: {
            Authorization: `Bearer ${this.apiKey}`,
            ...(body !== undefined ? { "Content-Type": "application/json" } : {}),
            Accept: rawText ? "text/plain, text/csv, application/x-ndjson, */*" : "application/json",
            ...extraHeaders,
          },
          body: body !== undefined ? JSON.stringify(body) : undefined,
          signal,
        });
      } catch (err) {
        if (attempt <= this.maxRetries) {
          await new Promise((r) => setTimeout(r, 150 * 2 ** (attempt - 1)));
          continue;
        }
        throw new SendItError(
          0,
          "network_error",
          err instanceof Error ? err.message : "Failed to reach Send-It API",
          err
        );
      }

      if (RETRYABLE_STATUSES.has(res.status) && attempt <= this.maxRetries) {
        await res.text().catch(() => "");
        await new Promise((r) => setTimeout(r, 200 * 2 ** (attempt - 1)));
        continue;
      }

      if (res.status === 204) {
        return undefined as T;
      }

      const text = await res.text();
      if (rawText && res.ok) {
        return text as T;
      }

      let parsed: unknown = undefined;
      if (text.trim() !== "") {
        try {
          parsed = JSON.parse(text);
        } catch {
          parsed = { raw_body: text.slice(0, 500) };
        }
      }

      if (!res.ok) {
        const obj = (parsed && typeof parsed === "object" ? parsed : {}) as Record<string, unknown>;
        const errObj = (obj.error && typeof obj.error === "object" ? obj.error : {}) as Record<string, unknown>;
        const code = typeof errObj.code === "string" ? errObj.code : "api_error";
        const message =
          typeof errObj.message === "string"
            ? errObj.message
            : `Send-It API returned HTTP ${res.status}`;
        throw new SendItError(res.status, code, message, parsed);
      }

      return parsed as T;
    }
  }

  public readonly emails = {
    send: (input: SendEmailInput, opts?: { idempotencyKey?: string }) =>
      this.request<SendEmailResponse>(
        "POST",
        "/v1/emails",
        input,
        opts?.idempotencyKey ? { "Idempotency-Key": opts.idempotencyKey } : undefined
      ),
    batch: (messages: SendEmailInput[]) =>
      this.request<BatchSendResponse>("POST", "/v1/emails/batch", { messages }),
    logs: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/logs"),
    getActivity: (messageId: string) =>
      this.request<Record<string, unknown>>("GET", `/v1/messages/${enc(messageId)}`),
    resend: (messageId: string) =>
      this.request<SendEmailResponse>("POST", `/v1/messages/${enc(messageId)}/resend`),
  };

  public readonly scheduled = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/emails/scheduled"),
    cancel: (scheduledId: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/emails/scheduled/${enc(scheduledId)}`),
    dispatchNow: (scheduledId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/emails/scheduled/${enc(scheduledId)}/dispatch-now`),
  };

  public readonly sandbox = {
    list: (filters?: { to?: string; q?: string }) => {
      const qs = new URLSearchParams();
      if (filters?.to) qs.set("to", filters.to);
      if (filters?.q) qs.set("q", filters.q);
      const suffix = qs.toString() ? `?${qs.toString()}` : "";
      return this.request<{ count: number; items: Record<string, unknown>[] }>(
        "GET",
        `/v1/sandbox/messages${suffix}`
      );
    },
    delete: (id: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/sandbox/messages/${enc(id)}`),
    clear: () => this.request<Record<string, unknown>>("DELETE", "/v1/sandbox/messages"),
  };

  public readonly templates = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/template-studio"),
    create: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/template-studio", input),
    addVersion: (templateId: string, input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", `/v1/template-studio/${enc(templateId)}/versions`, input),
    rollback: (templateId: string, version: number) =>
      this.request<Record<string, unknown>>("POST", `/v1/template-studio/${enc(templateId)}/rollback`, { version }),
    render: (templateId: string, input: { locale?: string; version?: number; variables?: Record<string, unknown> }) =>
      this.request<Record<string, unknown>>("POST", `/v1/template-studio/${enc(templateId)}/render`, input),
    listBroadcast: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/templates"),
    createBroadcast: (input: { name: string; subject: string; html_body: string; text_body?: string }) =>
      this.request<Record<string, unknown>>("POST", "/v1/templates", input),
  };

  public readonly streams = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/streams"),
    upsert: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/streams", input),
  };

  public readonly guard = {
    check: (input: GuardCheckInput) =>
      this.request<GuardCheckResponse>("POST", "/v1/guard/check", input),
    trust: () => this.request<Record<string, unknown>>("GET", "/v1/trust"),
    unfreeze: () => this.request<Record<string, unknown>>("POST", "/v1/trust/unfreeze"),
  };

  public readonly quarantine = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/quarantine"),
    adjudicate: (id: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/quarantine/${enc(id)}/adjudicate`),
    release: (id: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/quarantine/${enc(id)}/release`),
    block: (id: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/quarantine/${enc(id)}/block`),
  };

  public readonly suppressions = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/suppressions"),
    add: (input: { email: string; reason?: string; rfc_status?: string }) =>
      this.request<Record<string, unknown>>("POST", "/v1/suppressions", input),
    remove: (email: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/suppressions/${enc(email)}`),
  };

  public readonly verify = {
    single: (input: VerifyInput) =>
      this.request<VerifyResponse>("POST", "/v1/verify", input),
    bulk: (emails: string[], smtpProbe = false) =>
      this.request<{ total: number; results: VerifyResponse[] }>("POST", "/v1/verify/bulk", {
        emails,
        smtp_probe: smtpProbe,
      }),
  };

  public readonly domains = {
    list: () => this.request<{ count: number; items: DomainRecord[] }>("GET", "/v1/domains"),
    create: (domainName: string) =>
      this.request<DomainRecord>("POST", "/v1/domains", { domain_name: domainName }),
    verify: (domainId: string) =>
      this.request<DomainRecord>("POST", `/v1/domains/${enc(domainId)}/verify`),
    delete: (domainId: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/domains/${enc(domainId)}`),
  };

  public readonly audiences = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/audiences"),
    create: (input: { name: string; description?: string; physical_address: string; double_opt_in?: boolean }) =>
      this.request<Record<string, unknown>>("POST", "/v1/audiences", input),
    listContacts: (audienceId: string) =>
      this.request<{ count: number; items: Record<string, unknown>[] }>("GET", `/v1/audiences/${enc(audienceId)}/contacts`),
    addContact: (audienceId: string, contact: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", `/v1/audiences/${enc(audienceId)}/contacts`, contact),
    importCSV: (audienceId: string, csvText: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/audiences/${enc(audienceId)}/import`, { csv: csvText }),
    evaluateSegment: (audienceId: string, input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", `/v1/audiences/${enc(audienceId)}/segments/evaluate`, input),
  };

  public readonly campaigns = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/campaigns"),
    create: (input: CampaignInput) =>
      this.request<Record<string, unknown>>("POST", "/v1/campaigns", input),
    preflight: (campaignId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${enc(campaignId)}/preflight`),
    configureAB: (campaignId: string, input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${enc(campaignId)}/ab-setup`, input),
    pickABWinner: (campaignId: string, input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${enc(campaignId)}/ab-winner`, input),
    send: (campaignId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/campaigns/${enc(campaignId)}/send`),
  };

  public readonly automations = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/automations"),
    create: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/automations", input),
    trigger: (eventName: string, recipient: string, properties?: Record<string, string>) =>
      this.request<Record<string, unknown>>("POST", "/v1/automations/events", {
        event_name: eventName,
        recipient,
        properties: properties ?? {},
      }),
    runs: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/automations/runs"),
  };

  public readonly webhooks = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/webhooks"),
    create: (input: WebhookInput) =>
      this.request<Record<string, unknown>>("POST", "/v1/webhooks", input),
    delete: (id: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/webhooks/${enc(id)}`),
    deliveries: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/webhooks/deliveries"),
    replay: (deliveryId: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/webhooks/deliveries/${enc(deliveryId)}/replay`),
  };

  public readonly apiKeys = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/api-keys"),
    create: (input: { name: string; scopes: string[]; expires_in_days?: number }) =>
      this.request<Record<string, unknown>>("POST", "/v1/api-keys", input),
    revoke: (id: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/api-keys/${enc(id)}`),
  };

  public readonly ipPools = {
    list: () => this.request<{ count: number; items: Record<string, unknown>[] }>("GET", "/v1/ip-pools"),
    kumoConfig: () => this.request<Record<string, unknown>>("GET", "/v1/ip-pools/kumomta-config"),
  };

  public readonly deliverability = {
    reputation: () => this.request<Record<string, unknown>>("GET", "/v1/deliverability/reputation"),
    coach: () => this.request<Record<string, unknown>>("GET", "/v1/deliverability/coach"),
    recordFeedback: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/deliverability/feedback", input),
  };

  public readonly preferences = {
    getConfig: () => this.request<Record<string, unknown>>("GET", "/v1/preferences-config"),
    updateConfig: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", "/v1/preferences-config", input),
    mintToken: (email: string) =>
      this.request<Record<string, unknown>>("POST", "/v1/preferences/token", { email }),
  };

  public readonly engagement = {
    contacts: (tier?: string) =>
      this.request<Record<string, unknown>>("GET", tier ? `/v1/engagement/contacts?tier=${enc(tier)}` : "/v1/engagement/contacts"),
    recordEvent: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/engagement/events", input),
    updateSunsetPolicy: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", "/v1/engagement/sunset-policy", input),
    runSunset: () => this.request<Record<string, unknown>>("POST", "/v1/engagement/sunset-run"),
  };

  public readonly alerts = {
    list: () => this.request<Record<string, unknown>>("GET", "/v1/alerts"),
    create: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/alerts", input),
    update: (id: string, input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", `/v1/alerts/${enc(id)}`, input),
    delete: (id: string) =>
      this.request<Record<string, unknown>>("DELETE", `/v1/alerts/${enc(id)}`),
    test: (id: string) =>
      this.request<Record<string, unknown>>("POST", `/v1/alerts/${enc(id)}/test`),
  };

  public readonly billing = {
    summary: () => this.request<Record<string, unknown>>("GET", "/v1/billing/summary"),
    setSubscription: (input: { plan_code: string; currency: "IDR" | "USD"; gateway: "midtrans" | "xendit" | "stripe" }) =>
      this.request<Record<string, unknown>>("PUT", "/v1/billing/subscription", input),
    selfServe: () => this.request<Record<string, unknown>>("GET", "/v1/billing/self-serve"),
    saveTaxProfile: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", "/v1/billing/tax-profile", input),
    saveSpendCap: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", "/v1/billing/spend-cap", input),
    generateEFaktur: () =>
      this.request<Record<string, unknown>>("POST", "/v1/billing/self-serve/efaktur"),
  };

  public readonly workspaces = {
    list: () => this.request<Record<string, unknown>>("GET", "/v1/workspaces"),
    create: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("POST", "/v1/workspaces", input),
  };

  public readonly enterprise = {
    getSSO: () => this.request<Record<string, unknown>>("GET", "/v1/enterprise/sso"),
    saveSSO: (input: Record<string, unknown>) =>
      this.request<Record<string, unknown>>("PUT", "/v1/enterprise/sso", input),
    auditLogs: () => this.request<Record<string, unknown>>("GET", "/v1/enterprise/audit-logs"),
    verifyAuditLogs: () => this.request<Record<string, unknown>>("GET", "/v1/enterprise/audit-logs/verify"),
    exportAuditLogs: (format: "csv" | "ndjson" | "cef" = "csv") =>
      this.request<string>("GET", `/v1/enterprise/audit-logs/export?format=${enc(format)}`, undefined, undefined, true),
  };

  public readonly status = {
    get: () => this.request<Record<string, unknown>>("GET", "/v1/status"),
  };
}

const TIMESTAMP_RE = /^\d{9,13}$/;

function constantTimeEqualHex(a: string, b: string): boolean {
  if (a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) {
    diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  }
  return diff === 0;
}

/**
 * Verifies a Send-It HMAC-SHA256 webhook signature (X-SendIt-Timestamp + X-SendIt-Signature)
 * using standard Web Crypto (works across Node.js 20+, Cloudflare Workers, Deno, Bun, and Browsers)
 * with 5-minute replay protection and constant-time comparison.
 */
export async function verifySendItWebhook(
  rawBody: string,
  timestamp: string,
  signatureHeader: string,
  secret: string
): Promise<boolean> {
  if (!secret || !signatureHeader || !signatureHeader.startsWith("v1=")) {
    return false;
  }
  if (!TIMESTAMP_RE.test(timestamp)) {
    return false;
  }
  const ts = Number.parseInt(timestamp, 10);
  if (!Number.isSafeInteger(ts)) {
    return false;
  }
  const ageSec = Math.abs(Math.floor(Date.now() / 1000) - ts);
  if (ageSec > 300) {
    return false;
  }

  const encUtf8 = new TextEncoder();
  const key = await globalThis.crypto.subtle.importKey(
    "raw",
    encUtf8.encode(secret),
    { name: "HMAC", hash: "SHA-256" },
    false,
    ["sign"]
  );
  const sigBytes = new Uint8Array(
    await globalThis.crypto.subtle.sign("HMAC", key, encUtf8.encode(`${timestamp}.${rawBody}`))
  );
  let hex = "";
  for (let i = 0; i < sigBytes.length; i++) {
    hex += sigBytes[i].toString(16).padStart(2, "0");
  }
  return constantTimeEqualHex(signatureHeader, `v1=${hex}`);
}
