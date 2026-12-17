import { API_BASE } from "@/lib/api";

export interface PermissionDef {
  code: string;
  module: string;
  description: string;
  step_up_mfa: boolean;
}

export interface DynamicRole {
  id: string;
  slug: string;
  name: string;
  description: string;
  permissions: string[];
  is_system: boolean;
}

export interface DynamicMenuItem {
  id: string;
  key: string;
  label: string;
  group_label: string;
  icon: string;
  route: string;
  sort_order: number;
  required_permission: string;
  step_up_mfa: boolean;
  enabled: boolean;
  badge_count?: number;
}

export interface AdminUserProfile {
  id: string;
  email: string;
  full_name: string;
  role_ids: string[];
  deny_permissions?: string[];
  mfa_enabled: boolean;
  is_active: boolean;
  failed_logins: number;
  last_login_at?: string;
}

export interface AdminSession {
  id: string;
  admin_user_id: string;
  admin_email: string;
  ip_address: string;
  user_agent: string;
  mfa_verified: boolean;
  mfa_verified_at: string;
  created_at: string;
  expires_at: string;
  revoked: boolean;
}

export interface AdminSecurityPolicy {
  require_mfa_for_login: boolean;
  require_step_up_mfa: boolean;
  step_up_window_minutes: number;
  admin_ip_allowlist_cidrs: string[];
}

export interface ImpersonationRecord {
  id: string;
  admin_email: string;
  target_workspace_id: string;
  ticket_ref: string;
  reason: string;
  read_only: boolean;
  expires_at: string;
  created_at: string;
}

export class StepUpMFARequiredError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "StepUpMFARequiredError";
  }
}

async function adminReq<T>(path: string, token: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    ...init,
    cache: "no-store",
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
  const data = await res.json();
  if (!res.ok) {
    if (
      res.status === 403 &&
      (data?.error?.code === "step_up_mfa_required" ||
        res.headers.get("X-Auth-Required-Action") === "STEP_UP_MFA")
    ) {
      throw new StepUpMFARequiredError(data?.error?.message ?? "Fresh Step-Up MFA required.");
    }
    throw new Error(data?.error?.message ?? `HTTP ${res.status}`);
  }
  return data as T;
}

export const fetchDevTOTP = (email: string) =>
  adminReq<{ totp_code: string }>(`/v1/admin/auth/dev-totp?email=${encodeURIComponent(email)}`, "");

export const adminLogin = (email: string, password: string, totp_code: string) =>
  adminReq<{
    token: string;
    user: AdminUserProfile;
    session: AdminSession;
    permissions: string[];
    navigation: DynamicMenuItem[];
  }>("/v1/admin/auth/login", "", {
    method: "POST",
    body: JSON.stringify({ email, password, totp_code }),
  });

export const adminStepUpMFA = (token: string, totp_code: string) =>
  adminReq<{ status: string; session: AdminSession }>("/v1/admin/auth/step-up", token, {
    method: "POST",
    body: JSON.stringify({ totp_code }),
  });

export const adminLogout = (token: string) =>
  adminReq<{ logged_out: boolean }>("/v1/admin/auth/logout", token, { method: "POST" });

export const fetchAdminNavigation = (token: string) =>
  adminReq<{
    user: AdminUserProfile;
    session: AdminSession;
    step_up_fresh: boolean;
    permissions: string[];
    navigation: DynamicMenuItem[];
  }>("/v1/admin/me/navigation", token);

export const fetchAdminOverview = (token: string) =>
  adminReq<{
    domains: Record<string, number>;
    ip_pools_count: number;
    pending_quarantine: number;
    total_messages: number;
    failed_webhooks_dlq: number;
    tenants_count: number;
    roles_count: number;
    menus_count: number;
    admin_users: number;
    active_sessions: number;
    audit_chain: { valid: boolean; entries: number };
    mail_driver: string;
  }>("/v1/admin/overview", token);

// Dynamic RBAC
export const listRBACPermissions = (token: string) =>
  adminReq<{ items: PermissionDef[] }>("/v1/admin/rbac/permissions", token);
export const listRBACRoles = (token: string) =>
  adminReq<{ items: DynamicRole[] }>("/v1/admin/rbac/roles", token);
export const createRBACRole = (
  token: string,
  payload: { slug: string; name: string; description: string; permissions: string[] }
) =>
  adminReq<DynamicRole>("/v1/admin/rbac/roles", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const updateRBACRole = (
  token: string,
  roleId: string,
  payload: { name?: string; description?: string; permissions: string[] }
) =>
  adminReq<DynamicRole>(`/v1/admin/rbac/roles/${roleId}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
export const deleteRBACRole = (token: string, roleId: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/rbac/roles/${roleId}`, token, { method: "DELETE" });

export const listAdminUsers = (token: string) =>
  adminReq<{ items: AdminUserProfile[] }>("/v1/admin/rbac/users", token);
export const createAdminUser = (
  token: string,
  payload: {
    email: string;
    full_name: string;
    password: string;
    role_ids: string[];
    deny_permissions: string[];
  }
) =>
  adminReq<{ user: AdminUserProfile; totp_secret: string; otpauth_uri: string }>(
    "/v1/admin/rbac/users",
    token,
    { method: "POST", body: JSON.stringify(payload) }
  );
export const updateAdminUser = (
  token: string,
  adminId: string,
  payload: { role_ids?: string[]; deny_permissions?: string[]; is_active?: boolean }
) =>
  adminReq<AdminUserProfile>(`/v1/admin/rbac/users/${adminId}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

// Dynamic Menus (SDUI)
export const listAllAdminMenus = (token: string) =>
  adminReq<{ items: DynamicMenuItem[] }>("/v1/admin/menus", token);
export const upsertAdminMenu = (token: string, item: Partial<DynamicMenuItem>) =>
  adminReq<DynamicMenuItem>(item.id ? `/v1/admin/menus/${item.id}` : "/v1/admin/menus", token, {
    method: item.id ? "PUT" : "POST",
    body: JSON.stringify(item),
  });
export const deleteAdminMenu = (token: string, id: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/menus/${id}`, token, { method: "DELETE" });

// Security, Sessions, JIT Impersonation & Platform Audit
export const listAdminSessions = (token: string) =>
  adminReq<{ items: AdminSession[] }>("/v1/admin/security/sessions", token);
export const revokeAdminSession = (token: string, id: string) =>
  adminReq<{ revoked: boolean }>(`/v1/admin/security/sessions/${id}`, token, { method: "DELETE" });
export const getAdminSecurityPolicy = (token: string) =>
  adminReq<AdminSecurityPolicy>("/v1/admin/security/policy", token);
export const updateAdminSecurityPolicy = (token: string, policy: AdminSecurityPolicy) =>
  adminReq<AdminSecurityPolicy>("/v1/admin/security/policy", token, {
    method: "PUT",
    body: JSON.stringify(policy),
  });
export const impersonateTenant = (
  token: string,
  workspaceId: string,
  payload: { ticket_ref: string; reason: string; read_only: boolean }
) =>
  adminReq<{
    impersonation: ImpersonationRecord;
    temporary_api_key: string;
    banner_warning: string;
  }>(`/v1/admin/tenants/${encodeURIComponent(workspaceId)}/impersonate`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });
export const listImpersonations = (token: string) =>
  adminReq<{ items: ImpersonationRecord[] }>("/v1/admin/tenants/impersonations", token);

export const fetchPlatformAuditLogs = (token: string) =>
  adminReq<{
    chain_valid: boolean;
    count: number;
    items: Array<{
      sequence: number;
      actor: string;
      action: string;
      resource: string;
      detail: string;
      entry_hash: string;
      timestamp: string;
    }>;
  }>("/v1/admin/audit-logs", token);

// --- Wave 1: Abuse Desk, Quarantine & AI Adjudicator ---

export interface AdminQuarantineItem {
  id: string;
  message_id: string;
  workspace_id: string;
  stream: string;
  trust_tier: string;
  from: string;
  to: string[];
  subject: string;
  html_body?: string;
  text_body?: string;
  trigger_layer: string;
  spam_score: number;
  ai_phish_score: number;
  ai_threat_category: string;
  status: string;
  created_at: string;
  resolved_at?: string;
}

export interface AdminTrustProfile {
  workspace_id: string;
  trust_score: number;
  trust_tier: string;
  hard_blocks_10m: number;
  auto_frozen: boolean;
  freeze_reason?: string;
  updated_at: string;
}

export interface AdminSuppressionEntry {
  workspace_id: string;
  email: string;
  reason: string;
  rfc_status?: string;
  created_at: string;
}

export interface AIAdjudicationVerdict {
  quarantine_id: string;
  workspace_id?: string;
  recommendation: string;
  confidence?: number;
  provider: string;
  explanation_en: string;
  explanation_id: string;
}

export const fetchAdminAbuseOverview = (token: string, status = "") =>
  adminReq<{
    pending_count: number;
    total_quarantine: number;
    frozen_workspaces: number;
    quarantine_items: AdminQuarantineItem[];
    trust_profiles: AdminTrustProfile[];
    suppressions_count: number;
    suppressions: AdminSuppressionEntry[];
  }>(`/v1/admin/abuse/quarantine${status ? `?status=${encodeURIComponent(status)}` : ""}`, token);

export const adminAdjudicateQuarantine = (token: string, id: string) =>
  adminReq<AIAdjudicationVerdict>(`/v1/admin/abuse/quarantine/${encodeURIComponent(id)}/adjudicate`, token, {
    method: "POST",
  });

export const adminReleaseQuarantine = (token: string, id: string) =>
  adminReq<AdminQuarantineItem>(`/v1/admin/abuse/quarantine/${encodeURIComponent(id)}/release`, token, {
    method: "POST",
  });

export const adminBlockQuarantine = (token: string, id: string) =>
  adminReq<AdminQuarantineItem>(`/v1/admin/abuse/quarantine/${encodeURIComponent(id)}/block`, token, {
    method: "POST",
  });

export const adminFreezeWorkspace = (token: string, workspaceId: string, reason: string) =>
  adminReq<AdminTrustProfile>(`/v1/admin/abuse/workspaces/${encodeURIComponent(workspaceId)}/freeze`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });

export const adminUnfreezeWorkspace = (token: string, workspaceId: string, reason: string) =>
  adminReq<AdminTrustProfile>(`/v1/admin/abuse/workspaces/${encodeURIComponent(workspaceId)}/unfreeze`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });

// --- Wave 1: MTA Fleet, IP Pools, 30-Day Warmup & RBL Watchdog ---

export interface AdminIPAddress {
  id: string;
  workspace_id?: string;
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
    sent_today_total: number;
    auto_overflow_enabled: boolean;
    status: string;
  };
  updated_at: string;
}

export interface RBLCheckReport {
  target: string;
  target_type: string;
  checked_lists: number;
  listed_count: number;
  status: string;
  hits: Array<{ provider: string; listed: boolean; return_code?: string }>;
  checked_at: string;
}

export const fetchAdminMTAOverview = (token: string) =>
  adminReq<{
    mail_driver: string;
    ips_count: number;
    ips: AdminIPAddress[];
    kumomta_policy: Record<string, unknown>;
    reputations: Array<{
      workspace_id: string;
      total_delivered: number;
      hard_bounces: number;
      spam_complaints: number;
      bounce_rate_pct: number;
      complaint_rate_pct: number;
      google_yahoo_compliant: boolean;
      circuit_breaker_tripped: boolean;
    }>;
    dmarc_reports: Array<{
      workspace_id: string;
      reporter_org: string;
      domain: string;
      policy: string;
      total_messages: number;
      aligned_pass_rate_pct: number;
    }>;
  }>("/v1/admin/mta/overview", token);

export const adminProvisionIP = (
  token: string,
  payload: { workspace_id: string; ip_address: string; ptr_hostname: string; auto_overflow: boolean }
) =>
  adminReq<AdminIPAddress>("/v1/admin/mta/ips", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const adminAdvanceWarmup = (token: string, ipAddress: string) =>
  adminReq<AdminIPAddress>(`/v1/admin/mta/ips/${encodeURIComponent(ipAddress)}/advance-warmup`, token, {
    method: "POST",
  });

export const adminSetIPStatus = (token: string, ipAddress: string, status: string, reason: string) =>
  adminReq<AdminIPAddress>(`/v1/admin/mta/ips/${encodeURIComponent(ipAddress)}/status`, token, {
    method: "POST",
    body: JSON.stringify({ status, reason }),
  });

export const adminCheckRBL = (token: string, target: string, auto_drain: boolean) =>
  adminReq<{ report: RBLCheckReport; auto_drained: boolean }>("/v1/admin/mta/rbl/check", token, {
    method: "POST",
    body: JSON.stringify({ target, auto_drain }),
  });

// --- Wave 1: Revenue, Dual-Currency Billing & Coretax e-Faktur ---

export interface AdminBillingRow {
  workspace_id: string;
  subscription: {
    workspace_id: string;
    plan_code: string;
    currency: string;
    gateway: string;
    status: string;
    updated_at: string;
  };
  usage: {
    period_month: string;
    tx_emails_sent: number;
    mkt_emails_sent: number;
    guard_checks_run: number;
    verifications_run: number;
  };
  invoice: {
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
  auto_frozen: boolean;
}

export interface CoreTaxEFakturResult {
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
  generated_at: string;
}

export const fetchAdminBillingOverview = (token: string) =>
  adminReq<{
    total_mrr_idr: number;
    total_ppn_idr: number;
    total_mrr_usd_cents: number;
    chargeback_frozen: number;
    workspaces_count: number;
    workspaces: AdminBillingRow[];
  }>("/v1/admin/billing/overview", token);

export const adminOverrideSubscription = (
  token: string,
  workspaceId: string,
  payload: { plan_code: string; currency: string; gateway: string; status: string; reason: string }
) =>
  adminReq<{ subscription: AdminBillingRow["subscription"]; auto_frozen: boolean }>(
    `/v1/admin/billing/workspaces/${encodeURIComponent(workspaceId)}/subscription`,
    token,
    { method: "PUT", body: JSON.stringify(payload) }
  );

export const adminGenerateEFaktur = (
  token: string,
  payload: {
    workspace_id: string;
    invoice_number: string;
    buyer_npwp: string;
    buyer_name: string;
    harga_jual_idr: number;
  }
) =>
  adminReq<CoreTaxEFakturResult>("/v1/admin/billing/efaktur", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

// --- Wave 1: Tenant 360°, Global Message Trace & Webhook DLQ ---

export interface Tenant360Summary {
  workspace_id: string;
  trust: AdminTrustProfile;
  plan_code: string;
  currency: string;
  billing_status: string;
  domains_count: number;
  approved_domains: number;
  messages_count: number;
  pending_quarantine: number;
  webhook_endpoints: number;
  bounce_rate_pct: number;
  complaint_rate_pct: number;
  google_yahoo_compliant: boolean;
}

export interface GlobalMessageTraceItem {
  id: string;
  workspace_id: string;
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
  created_at: string;
}

export interface AdminWebhookEndpoint {
  id: string;
  workspace_id: string;
  url: string;
  subscribed_events: string[];
  secret_prefix: string;
  is_active: boolean;
  created_at: string;
}

export interface AdminWebhookDelivery {
  id: string;
  endpoint_id: string;
  endpoint_url: string;
  workspace_id: string;
  event_type: string;
  payload_json: string;
  status: string;
  http_status_code: number;
  attempts: number;
  last_error?: string;
  created_at: string;
}

export const fetchAdminTenants = (token: string, query = "") =>
  adminReq<{ count: number; items: Tenant360Summary[] }>(
    `/v1/admin/tenants${query ? `?q=${encodeURIComponent(query)}` : ""}`,
    token
  );

export const adminUpdateTenantTrust = (
  token: string,
  workspaceId: string,
  payload: { trust_tier?: string; auto_frozen?: boolean; reason: string }
) =>
  adminReq<AdminTrustProfile>(`/v1/admin/tenants/${encodeURIComponent(workspaceId)}/trust`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const fetchAdminMessageTrace = (token: string, q = "", status = "") => {
  const params = new URLSearchParams();
  if (q) params.set("q", q);
  if (status) params.set("status", status);
  const qs = params.toString();
  return adminReq<{
    count: number;
    total_store: number;
    mail_driver: string;
    items: GlobalMessageTraceItem[];
  }>(`/v1/admin/trace/messages${qs ? `?${qs}` : ""}`, token);
};

export const fetchAdminWebhookDLQ = (token: string, status = "") =>
  adminReq<{
    endpoints_count: number;
    failed_dlq_count: number;
    endpoints: AdminWebhookEndpoint[];
    deliveries: AdminWebhookDelivery[];
  }>(`/v1/admin/webhooks/dlq${status ? `?status=${encodeURIComponent(status)}` : ""}`, token);

export const adminReplayWebhook = (token: string, deliveryId: string) =>
  adminReq<AdminWebhookDelivery>(`/v1/admin/webhooks/deliveries/${encodeURIComponent(deliveryId)}/replay`, token, {
    method: "POST",
  });

export const adminToggleWebhookEndpoint = (token: string, endpointId: string, is_active: boolean) =>
  adminReq<AdminWebhookEndpoint>(`/v1/admin/webhooks/endpoints/${encodeURIComponent(endpointId)}/toggle`, token, {
    method: "POST",
    body: JSON.stringify({ is_active }),
  });
