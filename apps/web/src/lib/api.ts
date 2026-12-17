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
  status: string;
  guard_engine: string;
  mta_relay: boolean;
}

export async function fetchHealth(): Promise<HealthResponse> {
  const res = await fetch(`${API_BASE}/healthz`, { cache: "no-store" });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

export async function runGuardCheck(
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
): Promise<GuardCheckResponse> {
  const res = await fetch(`${API_BASE}/v1/guard/check`, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${apiKey}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify(payload),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data?.error?.message ?? `HTTP ${res.status}`);
  return data;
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
  if (idempotencyKey.trim()) {
    headers["Idempotency-Key"] = idempotencyKey.trim();
  }
  const res = await fetch(`${API_BASE}/v1/emails`, {
    method: "POST",
    headers,
    body: JSON.stringify(payload),
  });
  const body = await res.json();
  return { statusCode: res.status, body };
}

export async function fetchLogs(apiKey: string): Promise<{
  workspace_id: string;
  trust_tier: string;
  items: MessageLogItem[];
}> {
  const res = await fetch(`${API_BASE}/v1/logs`, {
    headers: { Authorization: `Bearer ${apiKey}` },
    cache: "no-store",
  });
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}
