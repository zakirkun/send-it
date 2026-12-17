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

// Phase 2: Email Verifier
export interface VerifyEmailResult {
  email: string;
  verdict: "deliverable" | "risky" | "undeliverable" | "unknown";
  risk_score: number;
  did_you_mean?: string;
  mx_host?: string;
  rfc_status_code: string;
  checks: {
    syntax_valid: boolean;
    mx_valid: boolean;
    smtp_deliverable: boolean;
    is_disposable: boolean;
    is_role_account: boolean;
    is_catch_all: boolean;
  };
}

export const verifyEmail = (apiKey: string, email: string, smtpProbe: boolean) =>
  reqJSON<VerifyEmailResult>("/v1/verify", apiKey, {
    method: "POST",
    body: JSON.stringify({ email, smtp_probe: smtpProbe }),
  });

// Phase 2: Audiences, Contacts & UU PDP DSAR
export interface Audience {
  id: string;
  name: string;
  physical_address: string;
  contact_count: number;
}

export interface Contact {
  id: string;
  audience_id: string;
  email: string;
  first_name?: string;
  consent_status: string;
  consent_basis: string;
  erased_at?: string;
}

export interface Campaign {
  id: string;
  name: string;
  audience_id: string;
  from: string;
  subject: string;
  status: string;
  preflight_spam_score: number;
  preflight_grade?: string;
  stats: {
    total_targeted: number;
    queued: number;
    skipped_suppressed: number;
    blocked: number;
    opens: number;
    clicks: number;
    unsubscribes: number;
  };
}

export const listAudiences = (apiKey: string) => reqJSON<{ items: Audience[] }>("/v1/audiences", apiKey);
export const createAudience = (apiKey: string, name: string, physicalAddress: string) =>
  reqJSON<Audience>("/v1/audiences", apiKey, {
    method: "POST",
    body: JSON.stringify({ name, physical_address: physicalAddress }),
  });
export const listContacts = (apiKey: string, audienceId: string) =>
  reqJSON<{ items: Contact[] }>(`/v1/audiences/${audienceId}/contacts`, apiKey);
export const upsertContact = (
  apiKey: string,
  audienceId: string,
  email: string,
  firstName: string
) =>
  reqJSON<Contact>(`/v1/audiences/${audienceId}/contacts`, apiKey, {
    method: "POST",
    body: JSON.stringify({
      email,
      first_name: firstName,
      consent_basis: "explicit_opt_in",
      source: "console",
    }),
  });
export const eraseContactDSAR = (apiKey: string, contactId: string) =>
  reqJSON<{ status: string; contact: Contact }>(`/v1/contacts/${contactId}/erase`, apiKey, {
    method: "DELETE",
  });

export const listCampaigns = (apiKey: string) => reqJSON<{ items: Campaign[] }>("/v1/campaigns", apiKey);
export const createCampaign = (
  apiKey: string,
  payload: {
    name: string;
    audience_id: string;
    from: string;
    subject: string;
    html_body: string;
    text_body: string;
  }
) =>
  reqJSON<Campaign>("/v1/campaigns", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const preflightCampaign = (apiKey: string, id: string) =>
  reqJSON<{ passed: boolean; campaign: Campaign }>(`/v1/campaigns/${id}/preflight`, apiKey, {
    method: "POST",
  });
export const sendCampaign = (apiKey: string, id: string) =>
  reqJSON<{ campaign: Campaign; sample_track_token: string }>(`/v1/campaigns/${id}/send`, apiKey, {
    method: "POST",
  });

// Phase 2: Dual-Currency Billing (IDR / USD)
export interface BillingSummary {
  subscription: {
    plan_code: string;
    currency: string;
    gateway: string;
    status: string;
  };
  usage: {
    period_month: string;
    tx_emails_sent: number;
    mkt_emails_sent: number;
    guard_checks_run: number;
    verifications_run: number;
  };
  invoice_preview: {
    plan_code: string;
    currency: string;
    gateway: string;
    subtotal_minor: number;
    overage_minor: number;
    tax_label: string;
    tax_minor: number;
    total_minor: number;
    overage_emails: number;
  };
}

export const fetchBillingSummary = (apiKey: string) =>
  reqJSON<BillingSummary>("/v1/billing/summary", apiKey);
export const updateSubscription = (
  apiKey: string,
  planCode: string,
  currency: string,
  gateway: string
) =>
  reqJSON<{ subscription: BillingSummary["subscription"]; invoice_preview: BillingSummary["invoice_preview"] }>(
    "/v1/billing/subscription",
    apiKey,
    {
      method: "POST",
      body: JSON.stringify({ plan_code: planCode, currency, gateway }),
    }
  );
