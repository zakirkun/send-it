export const API_BASE = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

export interface GuardSymbol {
  layer: string;
  name: string;
  score: number;
  fix: string;
}

export interface GuardVerdict {
  verdict: "pass" | "quarantine" | "block" | "suppressed";
  effective_mode: string;
  trigger_layer?: string;
  deliverability_score: number;
  grade: string;
  spam_score: number;
  spam_threshold: number;
  ai_phish_score: number;
  ai_threat_category: string;
  malware_detected: boolean;
  threat_url_hits: number;
  triggered_symbols: GuardSymbol[];
  latency_ms: number;
}

export interface DNSAudit {
  domain: string;
  spf: string;
  dmarc: string;
  dmarc_policy: string;
  mx_valid: boolean;
  dkim_hint: string;
  lookup_status: string;
}

export interface GuardCheckResponse {
  deliverability_score: number;
  grade: string;
  predicted_verdict: string;
  guard: GuardVerdict;
  dns_audit?: DNSAudit;
}

export interface MessageLogItem {
  id: string;
  stream: string;
  from: string;
  to: string[];
  subject: string;
  status: string;
  guard_verdict: string;
  spam_score: number;
  ai_phish_score: number;
  ai_threat_category: string;
  delivery_backend: string;
  zero_body_retention: boolean;
  created_at: string;
}

export interface HealthResponse {
  service: string;
  phase?: string;
  status: string;
  guard_engine: string;
  mail_driver?: string;
  mta_relay: boolean;
}

export interface DNSRecord {
  purpose: string;
  type: string;
  host: string;
  value: string;
  verified: boolean;
}

export interface SendingDomain {
  id: string;
  domain_name: string;
  spf_status: string;
  dkim_status: string;
  dmarc_status: string;
  mx_valid: boolean;
  is_verified: boolean;
  records: DNSRecord[];
  last_dns_check_at?: string;
  created_at: string;
}

export interface QuarantineItem {
  id: string;
  message_id: string;
  stream: string;
  from: string;
  to: string[];
  subject: string;
  trigger_layer: string;
  spam_score: number;
  ai_phish_score: number;
  ai_threat_category: string;
  status: string;
  created_at: string;
}

export interface SuppressionEntry {
  email: string;
  reason: string;
  rfc_status?: string;
  created_at: string;
}

export interface TrustProfile {
  workspace_id: string;
  trust_score: number;
  trust_tier: string;
  hard_blocks_10m: number;
  auto_frozen: boolean;
  freeze_reason?: string;
}

export interface WebhookEndpoint {
  id: string;
  url: string;
  subscribed_events: string[];
  secret_prefix: string;
  is_active: boolean;
  created_at: string;
}

export interface WebhookDelivery {
  id: string;
  endpoint_url: string;
  event_type: string;
  status: string;
  http_status_code: number;
  attempts: number;
  last_error?: string;
  updated_at: string;
}

export interface APIKeyMeta {
  id: string;
  name: string;
  key_prefix: string;
  key_type: string;
  scopes: string[];
  ip_allowlist?: string[];
  revoked_at?: string;
  created_at: string;
}

async function reqJSON<T>(path: string, apiKey: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    cache: "no-store",
    headers: {
      Authorization: `Bearer ${apiKey}`,
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data?.error?.message ?? `HTTP ${res.status}`);
  }
  return data as T;
}

export async function fetchHealth(): Promise<HealthResponse> {
  const res = await fetch(`${API_BASE}/healthz`, { cache: "no-store" });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export function runGuardCheck(
  apiKey: string,
  payload: {
    stream_type: "transactional" | "broadcast";
    from: string;
    to: string;
    subject: string;
    html: string;
    text: string;
    check_dns: boolean;
    attachments?: Array<{ filename: string }>;
  }
) {
  return reqJSON<GuardCheckResponse>("/v1/guard/check", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export async function sendTestEmail(
  apiKey: string,
  idempotencyKey: string,
  payload: {
    stream: string;
    from: string;
    to: string[];
    subject: string;
    html: string;
    text: string;
    attachments?: Array<{ filename: string }>;
    options: { zero_body_retention: boolean; guard_mode: string };
  }
): Promise<{ statusCode: number; body: Record<string, unknown> }> {
  const headers: Record<string, string> = {
    Authorization: `Bearer ${apiKey}`,
    "Content-Type": "application/json",
  };
  if (idempotencyKey.trim()) headers["Idempotency-Key"] = idempotencyKey.trim();
  const res = await fetch(`${API_BASE}/v1/emails`, {
    method: "POST",
    headers,
    body: JSON.stringify(payload),
  });
  return { statusCode: res.status, body: await res.json() };
}

export function fetchLogs(apiKey: string) {
  return reqJSON<{
    workspace_id: string;
    trust_tier: string;
    trust_score: number;
    auto_frozen: boolean;
    items: MessageLogItem[];
  }>("/v1/logs", apiKey);
}

// Domains
export const listDomains = (apiKey: string) => reqJSON<{ items: SendingDomain[] }>("/v1/domains", apiKey);
export const createDomain = (apiKey: string, domainName: string) =>
  reqJSON<SendingDomain>("/v1/domains", apiKey, {
    method: "POST",
    body: JSON.stringify({ domain_name: domainName }),
  });
export const verifyDomain = (apiKey: string, id: string) =>
  reqJSON<SendingDomain>(`/v1/domains/${id}/verify`, apiKey, { method: "POST" });
export const deleteDomain = (apiKey: string, id: string) =>
  reqJSON<{ deleted: boolean }>(`/v1/domains/${id}`, apiKey, { method: "DELETE" });

// Trust, Quarantine & Suppressions
export const fetchTrust = (apiKey: string) =>
  reqJSON<{ profile: TrustProfile; per_minute_limit: number; burst_capacity: number }>("/v1/trust", apiKey);
export const unfreezeTrust = (apiKey: string) =>
  reqJSON<{ profile: TrustProfile }>("/v1/trust/unfreeze", apiKey, { method: "POST" });
export const listQuarantine = (apiKey: string) =>
  reqJSON<{ items: QuarantineItem[] }>("/v1/quarantine", apiKey);
export const releaseQuarantine = (apiKey: string, id: string) =>
  reqJSON<QuarantineItem>(`/v1/quarantine/${id}/release`, apiKey, { method: "POST" });
export const blockQuarantine = (apiKey: string, id: string) =>
  reqJSON<QuarantineItem>(`/v1/quarantine/${id}/block`, apiKey, { method: "POST" });
export const listSuppressions = (apiKey: string) =>
  reqJSON<{ items: SuppressionEntry[] }>("/v1/suppressions", apiKey);
export const addSuppression = (apiKey: string, email: string, reason: string) =>
  reqJSON<SuppressionEntry>("/v1/suppressions", apiKey, {
    method: "POST",
    body: JSON.stringify({ email, reason }),
  });
export const removeSuppression = (apiKey: string, email: string) =>
  reqJSON<{ removed: boolean }>(`/v1/suppressions/${encodeURIComponent(email)}`, apiKey, {
    method: "DELETE",
  });

// Webhooks & API Keys
export const listWebhooks = (apiKey: string) =>
  reqJSON<{ items: WebhookEndpoint[] }>("/v1/webhooks", apiKey);
export const createWebhook = (apiKey: string, url: string, events: string[]) =>
  reqJSON<{ endpoint: WebhookEndpoint; signing_secret: string }>("/v1/webhooks", apiKey, {
    method: "POST",
    body: JSON.stringify({ url, events }),
  });
export const deleteWebhook = (apiKey: string, id: string) =>
  reqJSON<{ deleted: boolean }>(`/v1/webhooks/${id}`, apiKey, { method: "DELETE" });
export const listWebhookDeliveries = (apiKey: string) =>
  reqJSON<{ items: WebhookDelivery[] }>("/v1/webhooks/deliveries", apiKey);
export const replayWebhookDelivery = (apiKey: string, id: string) =>
  reqJSON<WebhookDelivery>(`/v1/webhooks/deliveries/${id}/replay`, apiKey, { method: "POST" });

export const listAPIKeys = (apiKey: string) => reqJSON<{ items: APIKeyMeta[] }>("/v1/api-keys", apiKey);
export const createAPIKey = (
  apiKey: string,
  payload: { name: string; key_type: string; env: string; scopes: string[] }
) =>
  reqJSON<{ key: APIKeyMeta; plaintext: string }>("/v1/api-keys", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const revokeAPIKey = (apiKey: string, id: string) =>
  reqJSON<{ revoked: boolean }>(`/v1/api-keys/${id}`, apiKey, { method: "DELETE" });
