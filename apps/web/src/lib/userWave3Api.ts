import { API_BASE } from "@/lib/api";

async function w3Req<T>(path: string, authToken: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    cache: "no-store",
    headers: {
      ...(authToken ? { Authorization: `Bearer ${authToken}` } : {}),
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

export interface EmailBlock {
  id: string;
  type: "header" | "hero" | "text" | "cta_button" | "invoice_summary" | "divider" | "compliance_footer";
  heading?: string;
  body?: string;
  button_label?: string;
  button_url?: string;
  accent_color?: string;
  meta?: Record<string, string>;
}

export interface CompiledEmailDesign {
  html: string;
  text: string;
  html_bytes: number;
  gmail_clipped: boolean;
  block_count: number;
}

export interface STOPlanResponse {
  timezone: string;
  total_recipients: number;
  expected_open_lift_pct: number;
  window_hours: number;
  slots: Array<{
    email: string;
    recommended_local_hour: number;
    scheduled_at_utc: string;
    confidence_pct: number;
    rationale: string;
  }>;
}

export interface TaxProfile {
  workspace_id: string;
  company_legal_name: string;
  npwp_16: string;
  tax_address: string;
  is_pkp: boolean;
  billing_email: string;
}

export interface SpendCapPolicy {
  workspace_id: string;
  enabled: boolean;
  currency: string;
  hard_cap_minor: number;
  alert_at_pct: number;
  pause_broadcasts_on_cap: boolean;
}

export interface BillingForecast {
  plan_code: string;
  currency: string;
  period_month: string;
  day_of_month: number;
  current_emails: number;
  included_emails: number;
  projected_total_emails: number;
  projected_overage_emails: number;
  projected_subtotal_minor: number;
  projected_overage_minor: number;
  projected_tax_minor: number;
  projected_total_minor: number;
  spend_cap_utilization_pct: number;
  cap_warning: boolean;
  cap_exceeded: boolean;
}

export const compileVisualBlocks = (
  token: string,
  payload: { brand_name: string; accent_color: string; locale: string; blocks: EmailBlock[] }
) =>
  w3Req<CompiledEmailDesign>("/v1/builder/compile", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const saveVisualBuilderTemplate = (
  token: string,
  payload: {
    slug: string;
    name: string;
    subject: string;
    brand_name: string;
    accent_color: string;
    locale: string;
    blocks: EmailBlock[];
    publish: boolean;
  }
) =>
  w3Req<{ template: { id: string; slug: string }; compiled: CompiledEmailDesign }>(
    "/v1/builder/save-template",
    token,
    { method: "POST", body: JSON.stringify(payload) }
  );

export const computeSTOPlan = (token: string, payload: { recipients: string[]; timezone: string }) =>
  w3Req<STOPlanResponse>("/v1/sto/plan", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const fetchBillingSelfServe = (token: string) =>
  w3Req<{
    forecast: BillingForecast;
    spend_cap: SpendCapPolicy;
    tax_profile: TaxProfile;
  }>("/v1/billing/self-serve", token);

export const saveTaxProfile = (token: string, payload: Partial<TaxProfile>) =>
  w3Req<TaxProfile>("/v1/billing/tax-profile", token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const saveSpendCap = (token: string, payload: Partial<SpendCapPolicy>) =>
  w3Req<SpendCapPolicy>("/v1/billing/spend-cap", token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const generateSelfServeEFaktur = (token: string) =>
  w3Req<{
    invoice_number: string;
    buyer_npwp_16: string;
    buyer_name: string;
    kode_transaksi: string;
    harga_jual_idr: number;
    dpp_nilai_lain_idr: number;
    ppn_terutang_idr: number;
    grand_total_idr: number;
    coretax_csv_row: string;
  }>("/v1/billing/self-serve/efaktur", token, { method: "POST" });

export async function exportSIEMAuditText(token: string, format: "csv" | "ndjson" | "cef"): Promise<string> {
  const res = await fetch(`${API_BASE}/v1/enterprise/audit-logs/export?format=${format}`, {
    cache: "no-store",
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!res.ok) {
    throw new Error(`SIEM export failed (HTTP ${res.status})`);
  }
  return res.text();
}

export const fetchMCPManifest = (token: string) =>
  w3Req<Record<string, unknown>>("/v1/developer/mcp-manifest", token);
