import { encodeSeg, safeFetchJSON } from "@/lib/httpClient";

const rawApiUrl = (process.env.NEXT_PUBLIC_API_URL ?? "").trim().replace(/\/+$/, "");
export const API_BASE =
  rawApiUrl.length > 0
    ? rawApiUrl
    : process.env.NODE_ENV === "production"
      ? ""
      : "http://localhost:8080";
export const IS_DEV_AUTH_ENABLED =
  process.env.NEXT_PUBLIC_ENABLE_DEV_AUTH === "true" || process.env.NODE_ENV !== "production";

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
  required: boolean;
  verified: boolean;
  hint?: string;
}

export interface DomainOnboardingEvent {
  action: string;
  actor: string;
  note?: string;
  timestamp: string;
}

export interface SendingDomain {
  id: string;
  workspace_id: string;
  domain_name: string;
  stream_purpose: string;
  use_case_notes?: string;
  dkim_selector: string;
  verification_token: string;
  ownership_verified: boolean;
  spf_status: string;
  dkim_status: string;
  dmarc_status: string;
  dmarc_policy?: string;
  mx_valid: boolean;
  is_verified: boolean;
  checklist_progress_pct: number;
  onboarding_status:
    | "draft_dns_pending"
    | "dns_verified_pending_admin"
    | "approved_live"
    | "rejected"
    | "suspended";
  assigned_pool: string;
  reviewed_by?: string;
  review_notes?: string;
  rejection_reason?: string;
  records: DNSRecord[];
  history?: DomainOnboardingEvent[];
  last_dns_check_at?: string;
  created_at: string;
}

export interface AdminDomainStats {
  total: number;
  draft_dns_pending: number;
  dns_verified_pending_admin: number;
  approved_live: number;
  rejected: number;
  suspended: number;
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
  return safeFetchJSON<T>(`${API_BASE}${path}`, {
    ...init,
    headers: {
      Authorization: `Bearer ${apiKey}`,
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
}

export async function fetchHealth(): Promise<HealthResponse> {
  return safeFetchJSON<HealthResponse>(`${API_BASE}/healthz`, { timeoutMs: 8000 });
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
    signal: typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function" ? AbortSignal.timeout(15000) : undefined,
  });
  const txt = await res.text();
  let parsed: Record<string, unknown> = {};
  try {
    parsed = txt ? (JSON.parse(txt) as Record<string, unknown>) : {};
  } catch {
    parsed = { error: { message: txt.slice(0, 240) || `HTTP ${res.status}` } };
  }
  return { statusCode: res.status, body: parsed };
}

export function sendBatchEmails(
  apiKey: string,
  messages: Array<{
    stream?: string;
    from: string;
    to: string[];
    subject?: string;
    html?: string;
    text?: string;
    template_id?: string;
    locale?: string;
    options?: { zero_body_retention?: boolean; guard_mode?: string; sandbox?: boolean };
  }>
) {
  return reqJSON<{
    total: number;
    summary: Record<string, number>;
    results: Array<{ index: number; status: string; http_status?: number; error?: string }>;
  }>("/v1/emails/batch", apiKey, {
    method: "POST",
    body: JSON.stringify({ messages }),
  });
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

// Domains & User/Admin Onboarding
export const listDomains = (apiKey: string) => reqJSON<{ items: SendingDomain[] }>("/v1/domains", apiKey);
export const createDomain = (
  apiKey: string,
  payload: {
    domain_name: string;
    stream_purpose: string;
    use_case_notes: string;
    custom_selector?: string;
  }
) =>
  reqJSON<SendingDomain>("/v1/domains", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const verifyDomain = (apiKey: string, id: string) =>
  reqJSON<SendingDomain>(`/v1/domains/${encodeSeg(id)}/verify`, apiKey, { method: "POST" });
export const submitDomainReview = (apiKey: string, id: string, useCaseNotes: string) =>
  reqJSON<SendingDomain>(`/v1/domains/${encodeSeg(id)}/submit-review`, apiKey, {
    method: "POST",
    body: JSON.stringify({ use_case_notes: useCaseNotes }),
  });
export const sendDomainTestEmail = (apiKey: string, id: string, to: string) =>
  reqJSON<Record<string, unknown>>(`/v1/domains/${encodeSeg(id)}/test-send`, apiKey, {
    method: "POST",
    body: JSON.stringify({ to }),
  });
export const deleteDomain = (apiKey: string, id: string) =>
  reqJSON<{ deleted: boolean }>(`/v1/domains/${encodeSeg(id)}`, apiKey, { method: "DELETE" });

// Trust, Quarantine & Suppressions
export const fetchTrust = (apiKey: string) =>
  reqJSON<{ profile: TrustProfile; per_minute_limit: number; burst_capacity: number }>("/v1/trust", apiKey);
export const unfreezeTrust = (apiKey: string) =>
  reqJSON<{ profile: TrustProfile }>("/v1/trust/unfreeze", apiKey, { method: "POST" });
export const listQuarantine = (apiKey: string) =>
  reqJSON<{ items: QuarantineItem[] }>("/v1/quarantine", apiKey);
export const adjudicateQuarantine = (apiKey: string, id: string) =>
  reqJSON<{
    quarantine_id: string;
    recommendation: string;
    confidence: number;
    provider: string;
    explanation_en: string;
    explanation_id: string;
    risk_factors?: string[];
  }>(`/v1/quarantine/${encodeSeg(id)}/adjudicate`, apiKey, { method: "POST" });
export const releaseQuarantine = (apiKey: string, id: string) =>
  reqJSON<QuarantineItem>(`/v1/quarantine/${encodeSeg(id)}/release`, apiKey, { method: "POST" });
export const blockQuarantine = (apiKey: string, id: string) =>
  reqJSON<QuarantineItem>(`/v1/quarantine/${encodeSeg(id)}/block`, apiKey, { method: "POST" });
export const listSuppressions = (apiKey: string) =>
  reqJSON<{ items: SuppressionEntry[] }>("/v1/suppressions", apiKey);
export const addSuppression = (apiKey: string, email: string, reason: string) =>
  reqJSON<SuppressionEntry>("/v1/suppressions", apiKey, {
    method: "POST",
    body: JSON.stringify({ email, reason }),
  });
export const removeSuppression = (apiKey: string, email: string) =>
  reqJSON<{ removed: boolean }>(`/v1/suppressions/${encodeSeg(email)}`, apiKey, {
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
  reqJSON<{ deleted: boolean }>(`/v1/webhooks/${encodeSeg(id)}`, apiKey, { method: "DELETE" });
export const listWebhookDeliveries = (apiKey: string) =>
  reqJSON<{ items: WebhookDelivery[] }>("/v1/webhooks/deliveries", apiKey);
export const replayWebhookDelivery = (apiKey: string, id: string) =>
  reqJSON<WebhookDelivery>(`/v1/webhooks/deliveries/${encodeSeg(id)}/replay`, apiKey, { method: "POST" });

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
  reqJSON<{ revoked: boolean }>(`/v1/api-keys/${encodeSeg(id)}`, apiKey, { method: "DELETE" });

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
export const verifyBulkEmails = (apiKey: string, emails: string[], smtpProbe: boolean) =>
  reqJSON<{ total: number; results: VerifyEmailResult[] }>("/v1/verify/bulk", apiKey, {
    method: "POST",
    body: JSON.stringify({ emails, smtp_probe: smtpProbe }),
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
  reqJSON<{ items: Contact[] }>(`/v1/audiences/${encodeSeg(audienceId)}/contacts`, apiKey);
export const upsertContact = (
  apiKey: string,
  audienceId: string,
  email: string,
  firstName: string
) =>
  reqJSON<Contact>(`/v1/audiences/${encodeSeg(audienceId)}/contacts`, apiKey, {
    method: "POST",
    body: JSON.stringify({
      email,
      first_name: firstName,
      consent_basis: "explicit_opt_in",
      source: "console",
    }),
  });
export const importAudienceCSV = (apiKey: string, audienceId: string, csvText: string) =>
  reqJSON<{ imported: number; quarantined_risky: number; skipped: number }>(
    `/v1/audiences/${encodeSeg(audienceId)}/import`,
    apiKey,
    {
      method: "POST",
      body: JSON.stringify({ csv: csvText }),
    }
  );
export const evaluateAudienceSegment = (
  apiKey: string,
  audienceId: string,
  payload: { match: "all" | "any"; rules: Array<{ field: string; operator: string; value: string }> }
) =>
  reqJSON<{ matched_count: number; contacts: Contact[] }>(
    `/v1/audiences/${encodeSeg(audienceId)}/segments/evaluate`,
    apiKey,
    {
      method: "POST",
      body: JSON.stringify(payload),
    }
  );
export const eraseContactDSAR = (apiKey: string, contactId: string) =>
  reqJSON<{ status: string; contact: Contact }>(`/v1/contacts/${encodeSeg(contactId)}/erase`, apiKey, {
    method: "DELETE",
  });

export interface BroadcastTemplate {
  id: string;
  name: string;
  subject: string;
  html_body: string;
  text_body: string;
}

export const listBroadcastTemplates = (apiKey: string) =>
  reqJSON<{ items: BroadcastTemplate[] }>("/v1/templates", apiKey);
export const createBroadcastTemplate = (
  apiKey: string,
  payload: { name: string; subject: string; html_body: string; text_body: string }
) =>
  reqJSON<BroadcastTemplate>("/v1/templates", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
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
    template_id?: string;
  }
) =>
  reqJSON<Campaign>("/v1/campaigns", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const preflightCampaign = (apiKey: string, id: string) =>
  reqJSON<{ passed: boolean; campaign: Campaign }>(`/v1/campaigns/${encodeSeg(id)}/preflight`, apiKey, {
    method: "POST",
  });
export const configureCampaignAB = (
  apiKey: string,
  id: string,
  payload: {
    winning_metric: "open_rate" | "click_rate";
    variant_a_subject: string;
    variant_b_subject: string;
    split_a_pct: number;
  }
) =>
  reqJSON<Record<string, unknown>>(`/v1/campaigns/${encodeSeg(id)}/ab-setup`, apiKey, {
    method: "POST",
    body: JSON.stringify({
      winning_metric: payload.winning_metric,
      variant_a: { subject: payload.variant_a_subject, split_percentage: payload.split_a_pct },
      variant_b: { subject: payload.variant_b_subject, split_percentage: 100 - payload.split_a_pct },
    }),
  });
export const pickCampaignABWinner = (
  apiKey: string,
  id: string,
  payload: { sent_a: number; opens_a: number; clicks_a: number; sent_b: number; opens_b: number; clicks_b: number }
) =>
  reqJSON<Record<string, unknown>>(`/v1/campaigns/${encodeSeg(id)}/ab-winner`, apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const sendCampaign = (apiKey: string, id: string) =>
  reqJSON<{ campaign: Campaign; sample_track_token: string }>(`/v1/campaigns/${encodeSeg(id)}/send`, apiKey, {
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
  catalog?: Record<
    string,
    {
      code: string;
      name: string;
      price_usd_cents: number;
      price_idr: number;
      included_emails: number;
      included_contacts: number;
      included_verifies: number;
      dedicated_ips: number;
    }
  >;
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

// Phase 3: Dedicated IPs & 30-Day Warmup
export interface IPPoolEntry {
  id: string;
  pool_name: string;
  pool_type: string;
  delivery_backend: string;
  ip_address: string;
  ptr_hostname: string;
  status: string;
  reputation_score: number;
  snds_color: string;
  warmup?: {
    current_day: number;
    daily_cap_total: number;
    isp_daily_caps: Record<string, number>;
    sent_today_total: number;
    auto_overflow_enabled: boolean;
    status: string;
  };
}

export interface RBLReport {
  target: string;
  target_type: string;
  checked_lists: number;
  listed_count: number;
  status: string;
  hits: Array<{ provider: string; listed: boolean; return_code?: string }>;
}

export interface DMARCSummary {
  reporter_org: string;
  report_id: string;
  domain: string;
  policy: string;
  total_messages: number;
  aligned_pass_rate_pct: number;
  sources: Array<{ source_ip: string; count: number; disposition: string; dkim: string; spf: string }>;
}

export interface ReputationSnapshot {
  total_delivered: number;
  hard_bounces: number;
  spam_complaints: number;
  bounce_rate_pct: number;
  complaint_rate_pct: number;
  google_yahoo_compliant: boolean;
  circuit_breaker_tripped: boolean;
}

export interface SubAccount {
  id: string;
  name: string;
  env: string;
  data_region: string;
  daily_quota_cap: number;
  status: string;
}

export interface InboundMessage {
  id: string;
  from: string;
  to: string[];
  subject: string;
  text_body: string;
  attachments?: Array<{ filename: string; content_type: string; size_bytes: number }>;
  guard_verdict: string;
  spam_score: number;
  ai_phish_score: number;
  received_at: string;
}

export const listIPPools = (apiKey: string) => reqJSON<{ items: IPPoolEntry[] }>("/v1/ip-pools", apiKey);
export const provisionDedicatedIP = (apiKey: string, ipAddress: string, ptrHostname: string) =>
  reqJSON<IPPoolEntry>("/v1/ip-pools/dedicated", apiKey, {
    method: "POST",
    body: JSON.stringify({ ip_address: ipAddress, ptr_hostname: ptrHostname, auto_overflow: true }),
  });
export const advanceIPWarmup = (apiKey: string, ip: string) =>
  reqJSON<IPPoolEntry>(`/v1/ip-pools/${encodeURIComponent(ip)}/warmup/advance`, apiKey, { method: "POST" });
export const drainIP = (apiKey: string, ip: string) =>
  reqJSON<IPPoolEntry>(`/v1/ip-pools/${encodeSeg(ip)}/drain`, apiKey, { method: "POST" });
export const fetchKumoMTAConfig = (apiKey: string) =>
  reqJSON<{ kumomta_lua: string }>("/v1/ip-pools/kumomta-config", apiKey);

export const checkRBL = (apiKey: string, target: string) =>
  reqJSON<RBLReport>("/v1/deliverability/rbl-check", apiKey, {
    method: "POST",
    body: JSON.stringify({ target }),
  });
export const listDMARCReports = (apiKey: string) =>
  reqJSON<{ items: DMARCSummary[] }>("/v1/deliverability/dmarc-rua", apiKey);
export const ingestDMARCRUA = (apiKey: string, xml: string) =>
  reqJSON<DMARCSummary>("/v1/deliverability/dmarc-rua", apiKey, {
    method: "POST",
    body: JSON.stringify({ xml }),
  });
export const fetchReputation = (apiKey: string) =>
  reqJSON<ReputationSnapshot>("/v1/deliverability/reputation", apiKey);
export const recordDeliverabilityFeedback = (
  apiKey: string,
  payload: { email: string; event_type: "hard_bounce" | "soft_bounce" | "complaint"; smtp_code: string; diagnostic: string }
) =>
  reqJSON<Record<string, unknown>>("/v1/deliverability/feedback", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const listSubAccounts = (apiKey: string) =>
  reqJSON<{ items: SubAccount[] }>("/v1/workspaces", apiKey);
export const createSubAccount = (apiKey: string, name: string, region: string, dailyQuotaCap: number) =>
  reqJSON<SubAccount>("/v1/workspaces", apiKey, {
    method: "POST",
    body: JSON.stringify({ name, env: "client", data_region: region, daily_quota_cap: dailyQuotaCap }),
  });
export const issueSubAccountKey = (apiKey: string, workspaceId: string) =>
  reqJSON<{ workspace: SubAccount; plaintext: string }>(`/v1/workspaces/${encodeSeg(workspaceId)}/issue-key`, apiKey, {
    method: "POST",
  });

export const listInboundMessages = (apiKey: string) =>
  reqJSON<{ items: InboundMessage[] }>("/v1/inbound/messages", apiKey);
export const parseInboundMIME = (apiKey: string, rawMime: string) =>
  reqJSON<InboundMessage>("/v1/inbound/parse", apiKey, {
    method: "POST",
    body: JSON.stringify({ raw_mime: rawMime }),
  });

// Phase 4: Drip Automations & Enterprise Compliance
export interface AutomationWorkflow {
  id: string;
  name: string;
  trigger_event: string;
  active: boolean;
  run_count: number;
  steps: Array<{ order: number; type: string; delay_minutes?: number; subject?: string }>;
}

export interface AuditEntry {
  sequence: number;
  actor: string;
  action: string;
  resource: string;
  detail: string;
  entry_hash: string;
  timestamp: string;
}

export interface ResidencyConfig {
  primary_region: string;
  compliance_regime: string;
  zero_retention_otps: boolean;
  byoip_prefixes: Array<{ id: string; cidr: string; asn: number; region: string; rpki_status: string }>;
}

export interface CoreTaxEFaktur {
  invoice_number: string;
  buyer_npwp_16: string;
  buyer_name: string;
  kode_transaksi: string;
  harga_jual_idr: number;
  dpp_nilai_lain_idr: number;
  tarif_ppn_pct: number;
  ppn_terutang_idr: number;
  grand_total_idr: number;
  coretax_csv_row: string;
}

export const listAutomations = (apiKey: string) =>
  reqJSON<{ items: AutomationWorkflow[] }>("/v1/automations", apiKey);
export const createAutomation = (
  apiKey: string,
  payload: {
    name: string;
    trigger_event: string;
    steps: Array<{ type: string; delay_minutes?: number; from?: string; subject?: string; text_body?: string }>;
  }
) =>
  reqJSON<AutomationWorkflow>("/v1/automations", apiKey, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const triggerAutomationEvent = (
  apiKey: string,
  event: string,
  recipient: string,
  properties: Record<string, string>
) =>
  reqJSON<{ triggered_runs: number }>("/v1/automations/events", apiKey, {
    method: "POST",
    body: JSON.stringify({ event, recipient, properties }),
  });
export interface AutomationRunItem {
  id: string;
  workflow_name: string;
  trigger_event: string;
  recipient: string;
  started_at: string;
  steps: Array<{ step_order: number; type: string; status: string; detail: string; scheduled_at?: string }>;
}
export const listAutomationRuns = (apiKey: string) =>
  reqJSON<{ count: number; items: AutomationRunItem[] }>("/v1/automations/runs", apiKey);

export const fetchAuditLogs = (apiKey: string) =>
  reqJSON<{ chain_valid: boolean; count: number; items: AuditEntry[] }>("/v1/enterprise/audit-logs", apiKey);
export const verifyEnterpriseAuditLogs = (apiKey: string) =>
  reqJSON<{ valid: boolean; entries: number; latest_hash?: string }>("/v1/enterprise/audit-logs/verify", apiKey);
export const fetchEnterpriseSSO = (apiKey: string) =>
  reqJSON<{
    configured: boolean;
    sso?: { provider: string; entity_id: string; sso_url: string; enforce_sso: boolean; scim_enabled: boolean };
  }>("/v1/enterprise/sso", apiKey);
export const configureSSO = (
  apiKey: string,
  payload: { provider: string; entity_id: string; sso_url: string; enforce_sso: boolean; scim_enabled: boolean }
) =>
  reqJSON<{ sso: Record<string, unknown>; scim_token: string }>("/v1/enterprise/sso", apiKey, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
export const fetchResidency = (apiKey: string) =>
  reqJSON<ResidencyConfig>("/v1/enterprise/residency", apiKey);
export const updateResidency = (apiKey: string, primaryRegion: string, zeroRetentionOTPs: boolean) =>
  reqJSON<ResidencyConfig>("/v1/enterprise/residency", apiKey, {
    method: "PUT",
    body: JSON.stringify({ primary_region: primaryRegion, zero_retention_otps: zeroRetentionOTPs }),
  });
export const registerBYOIP = (apiKey: string, cidr: string, asn: number, region: string) =>
  reqJSON<Record<string, unknown>>("/v1/enterprise/byoip", apiKey, {
    method: "POST",
    body: JSON.stringify({ cidr, asn, region }),
  });
export const generateEFaktur = (
  apiKey: string,
  buyerNPWP: string,
  buyerName: string,
  hargaJualIDR: number
) =>
  reqJSON<CoreTaxEFaktur>("/v1/billing/efaktur", apiKey, {
    method: "POST",
    body: JSON.stringify({
      buyer_npwp: buyerNPWP,
      buyer_name: buyerName,
      harga_jual_idr: hargaJualIDR,
    }),
  });
