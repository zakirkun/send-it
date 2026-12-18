import { AdminDomainStats, API_BASE, SendingDomain } from "@/lib/api";
import { encodeSeg, HttpClientError, safeFetchJSON } from "@/lib/httpClient";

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
  try {
    return await safeFetchJSON<T>(`${API_BASE}${path}`, {
      ...init,
      headers: {
        ...(token ? { Authorization: `Bearer ${token}` } : {}),
        "Content-Type": "application/json",
        ...(init?.headers ?? {}),
      },
    });
  } catch (err) {
    if (err instanceof HttpClientError && err.status === 403 && err.code === "step_up_mfa_required") {
      throw new StepUpMFARequiredError(err.message || "Fresh Step-Up MFA required.");
    }
    throw err;
  }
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
    active_killswitches: number;
    pending_approvals: number;
    guard_shadow_hits: number;
    pending_kyc: number;
    active_breaches: number;
    active_incidents: number;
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
  adminReq<DynamicRole>(`/v1/admin/rbac/roles/${encodeSeg(roleId)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
export const deleteRBACRole = (token: string, roleId: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/rbac/roles/${encodeSeg(roleId)}`, token, { method: "DELETE" });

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
  adminReq<AdminUserProfile>(`/v1/admin/rbac/users/${encodeSeg(adminId)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

// Dynamic Menus (SDUI)
export const listAllAdminMenus = (token: string) =>
  adminReq<{ items: DynamicMenuItem[] }>("/v1/admin/menus", token);
export const upsertAdminMenu = (token: string, item: Partial<DynamicMenuItem>) =>
  adminReq<DynamicMenuItem>(item.id ? `/v1/admin/menus/${encodeSeg(item.id)}` : "/v1/admin/menus", token, {
    method: item.id ? "PUT" : "POST",
    body: JSON.stringify(item),
  });
export const deleteAdminMenu = (token: string, id: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/menus/${encodeSeg(id)}`, token, { method: "DELETE" });

// Security, Sessions, JIT Impersonation & Platform Audit
export const listAdminSessions = (token: string) =>
  adminReq<{ items: AdminSession[] }>("/v1/admin/security/sessions", token);
export const revokeAdminSession = (token: string, id: string) =>
  adminReq<{ revoked: boolean }>(`/v1/admin/security/sessions/${encodeSeg(id)}`, token, { method: "DELETE" });
export const verifyAdminAuditLogs = (token: string) =>
  adminReq<{ valid: boolean; entries: number; latest_hash?: string }>("/v1/admin/audit-logs/verify", token);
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

// --- Wave 2: Maker-Checker Approvals, Kill Switches, Feature Flags/Quotas & Guard Policy Studio ---

export interface FourEyesApproval {
  id: string;
  action_type: string;
  target_resource: string;
  summary: string;
  ticket_ref: string;
  reason: string;
  before_snapshot?: Record<string, unknown>;
  after_payload: Record<string, unknown>;
  maker_email: string;
  checker_email?: string;
  checker_note?: string;
  status: string;
  created_at: string;
  expires_at: string;
  resolved_at?: string;
}

export interface EmergencyKillSwitch {
  key: string;
  name: string;
  description: string;
  category: string;
  active: boolean;
  target_domains?: string[];
  require_four_eyes: boolean;
  reason?: string;
  ticket_ref?: string;
  updated_by?: string;
  updated_at: string;
}

export interface AdminFeatureFlag {
  key: string;
  name: string;
  description: string;
  enabled: boolean;
  global_rollout: boolean;
  target_workspaces?: string[];
  target_tiers?: string[];
  target_plans?: string[];
  prerequisite_key?: string;
  ticket_ref: string;
  updated_by?: string;
  updated_at: string;
  is_stale: boolean;
}

export interface AdminQuotaOverride {
  workspace_id: string;
  daily_send_cap: number;
  burst_per_second: number;
  max_batch_size: number;
  ticket_ref: string;
  reason: string;
  created_by: string;
  expires_at: string;
}

export interface GuardThresholds {
  quarantine_spam_score: number;
  block_spam_score: number;
  quarantine_ai_phish: number;
  block_ai_phish: number;
  updated_by?: string;
  updated_at: string;
}

export interface GuardPolicyRule {
  id: string;
  name: string;
  match_field: string;
  pattern: string;
  action: string;
  mode: string;
  score_boost: number;
  enabled: boolean;
  hit_count: number;
  shadow_hit_count: number;
  created_by: string;
  updated_at: string;
}

export interface GuardShadowHit {
  id: string;
  rule_id: string;
  rule_name: string;
  workspace_id: string;
  from: string;
  subject: string;
  would_action: string;
  recorded_at: string;
}

export const listApprovals = (token: string, status = "") =>
  adminReq<{ pending_count: number; count: number; items: FourEyesApproval[] }>(
    `/v1/admin/approvals${status ? `?status=${encodeURIComponent(status)}` : ""}`,
    token
  );

export const createApprovalRequest = (
  token: string,
  payload: {
    action_type: string;
    target_resource: string;
    summary: string;
    ticket_ref: string;
    reason: string;
    after_payload: Record<string, unknown>;
  }
) =>
  adminReq<FourEyesApproval>("/v1/admin/approvals", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const approveFourEyesRequest = (token: string, id: string, note: string) =>
  adminReq<{ approval: FourEyesApproval; execution_result: string }>(
    `/v1/admin/approvals/${encodeURIComponent(id)}/approve`,
    token,
    { method: "POST", body: JSON.stringify({ note }) }
  );

export const rejectFourEyesRequest = (token: string, id: string, note: string) =>
  adminReq<FourEyesApproval>(`/v1/admin/approvals/${encodeURIComponent(id)}/reject`, token, {
    method: "POST",
    body: JSON.stringify({ note }),
  });

export const fetchKillSwitchesAndFlags = (token: string) =>
  adminReq<{
    active_killswitches: number;
    killswitches: EmergencyKillSwitch[];
    feature_flags: AdminFeatureFlag[];
    quota_overrides: AdminQuotaOverride[];
  }>("/v1/admin/killswitches", token);

export const toggleKillSwitch = (
  token: string,
  key: string,
  payload: { active: boolean; target_domains?: string[]; reason: string; ticket_ref: string }
) =>
  adminReq<{
    status: string;
    message?: string;
    killswitch?: EmergencyKillSwitch;
    approval?: FourEyesApproval;
  }>(`/v1/admin/killswitches/${encodeURIComponent(key)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const upsertFeatureFlag = (token: string, payload: Partial<AdminFeatureFlag>) =>
  adminReq<AdminFeatureFlag>("/v1/admin/flags", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const evaluateFeatureFlag = (token: string, key: string, workspace_id: string) =>
  adminReq<{ key: string; enabled: boolean; reason: string; trust_tier: string; plan_code: string }>(
    `/v1/admin/flags/evaluate?key=${encodeURIComponent(key)}&workspace_id=${encodeURIComponent(workspace_id)}`,
    token
  );

export const setQuotaOverride = (
  token: string,
  payload: {
    workspace_id: string;
    daily_send_cap: number;
    burst_per_second: number;
    max_batch_size: number;
    ticket_ref: string;
    reason: string;
    ttl_hours: number;
  }
) =>
  adminReq<AdminQuotaOverride>("/v1/admin/quotas", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const deleteQuotaOverride = (token: string, workspaceId: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/quotas/${encodeURIComponent(workspaceId)}`, token, {
    method: "DELETE",
  });

export const fetchGuardStudio = (token: string, suppressionQuery = "") =>
  adminReq<{
    thresholds: GuardThresholds;
    rules: GuardPolicyRule[];
    shadow_hits: GuardShadowHit[];
    suppressions: AdminSuppressionEntry[];
  }>(
    `/v1/admin/guard-studio${suppressionQuery ? `?suppression_q=${encodeURIComponent(suppressionQuery)}` : ""}`,
    token
  );

export const updateGuardThresholds = (token: string, payload: Partial<GuardThresholds>) =>
  adminReq<GuardThresholds>("/v1/admin/guard-studio/thresholds", token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const createGuardRule = (
  token: string,
  payload: {
    name: string;
    match_field: string;
    pattern: string;
    action: string;
    mode: string;
    score_boost: number;
    enabled: boolean;
  }
) =>
  adminReq<GuardPolicyRule>("/v1/admin/guard-studio/rules", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateGuardRule = (token: string, id: string, payload: { mode?: string; enabled?: boolean }) =>
  adminReq<GuardPolicyRule>(`/v1/admin/guard-studio/rules/${encodeURIComponent(id)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const deleteGuardRule = (token: string, id: string) =>
  adminReq<{ deleted: boolean }>(`/v1/admin/guard-studio/rules/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

export const addGlobalSuppression = (
  token: string,
  payload: { workspace_id: string; email: string; reason: string; rfc_status: string }
) =>
  adminReq<AdminSuppressionEntry>("/v1/admin/suppressions", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const delistGlobalSuppression = (
  token: string,
  payload: { workspace_id: string; email: string; reason: string }
) =>
  adminReq<{ delisted: boolean }>("/v1/admin/suppressions/delist", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

// --- Wave 3: KYC Vetting, KumoMTA/Postmaster/SNDS Radar, UU PDP/DSAR/Legal Hold, Status & Passkeys ---

export interface KYCApplicationItem {
  id: string;
  workspace_id: string;
  company_name: string;
  signup_email: string;
  sending_domain: string;
  country: string;
  payment_bin_country: string;
  tax_id_number: string;
  signup_ip: string;
  is_vpn_or_tor: boolean;
  domain_age_days: number;
  expected_monthly_volume: number;
  use_case: string;
  fraud_score: number;
  risk_level: string;
  risk_signals: string[];
  lookalike_brand?: string;
  status: string;
  graduated_tier?: string;
  reviewed_by?: string;
  review_note?: string;
}

export interface BrandCheckResult {
  domain: string;
  is_lookalike: boolean;
  matched_brand?: string;
  reason: string;
  risk_score: number;
}

export interface MTAQueueSnapshot {
  queue_name: string;
  workspace_id: string;
  routing_domain: string;
  ready_count: number;
  scheduled_count: number;
  deferred_count: number;
  last_smtp_code: string;
  last_smtp_message: string;
  state: string;
  updated_at: string;
}

export interface TrafficShapingRule {
  mx_domain: string;
  max_connection_rate: string;
  max_concurrent: number;
  max_deliveries_per_conn: number;
  retry_backoff: string;
  updated_by?: string;
}

export interface PostmasterMetric {
  domain: string;
  workspace_id: string;
  domain_reputation: string;
  ip_reputation: string;
  spam_rate_pct: number;
  dkim_pass_pct: number;
  spf_pass_pct: number;
  dmarc_pass_pct: number;
  tls_encrypted_pct: number;
  feedback_id_complaints: number;
  google_compliant: boolean;
  date: string;
}

export interface SNDSMetric {
  ip_address: string;
  pool_name: string;
  color: string;
  complaint_rate_pct: number;
  spam_trap_hits: number;
  filter_result: string;
  sample_volume: number;
  trap_alarm: boolean;
  date: string;
}

export interface UUPDPBreachIncident {
  id: string;
  title: string;
  severity: string;
  affected_workspaces: string[];
  exposed_data_types: string[];
  summary: string;
  mitigation_steps: string;
  discovered_at: string;
  statutory_deadline: string;
  notified_subjects: boolean;
  notified_komdigi: boolean;
  notified_bssn: boolean;
  status: string;
  declared_by: string;
  notice_data_subject_id: string;
  notice_regulator_id: string;
  notice_controller_en: string;
}

export interface DSARRequestItem {
  id: string;
  workspace_id: string;
  subject_email: string;
  request_type: string;
  regime: string;
  status: string;
  certificate_id?: string;
  erasure_proof_sha256?: string;
  fulfilled_by?: string;
  created_at: string;
}

export interface LegalHoldItem {
  id: string;
  workspace_id: string;
  authority: string;
  reference_code: string;
  reason: string;
  active: boolean;
  placed_by: string;
  lifted_by?: string;
  created_at: string;
}

export interface StatusIncidentItem {
  id: string;
  title: string;
  message: string;
  severity: string;
  affected_components: string[];
  active: boolean;
  published_by: string;
  created_at: string;
}

export interface PasskeyCredentialItem {
  id: string;
  admin_email: string;
  label: string;
  aaguid: string;
  transports: string[];
  public_key_fingerprint: string;
  revoked: boolean;
  created_at: string;
}

export const listKYCApplications = (token: string, status = "") =>
  adminReq<{ pending_count: number; count: number; items: KYCApplicationItem[] }>(
    `/v1/admin/kyc${status ? `?status=${encodeURIComponent(status)}` : ""}`,
    token
  );

export const submitKYCApplication = (token: string, payload: Partial<KYCApplicationItem>) =>
  adminReq<KYCApplicationItem>("/v1/admin/kyc", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const decideKYCApplication = (
  token: string,
  id: string,
  payload: { decision: "approve" | "request_info" | "reject_ban"; target_tier?: string; note: string }
) =>
  adminReq<KYCApplicationItem>(`/v1/admin/kyc/${encodeURIComponent(id)}/decide`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const checkBrandLookalike = (token: string, domain: string) =>
  adminReq<BrandCheckResult>(`/v1/admin/kyc/brand-check?domain=${encodeURIComponent(domain)}`, token);

export const fetchQueuesAndRadar = (token: string) =>
  adminReq<{
    mail_driver: string;
    queues: MTAQueueSnapshot[];
    traffic_shaping: TrafficShapingRule[];
    kumomta_lua: string;
    postmaster: PostmasterMetric[];
    snds: SNDSMetric[];
  }>("/v1/admin/queues", token);

export const mutateKumoQueue = (
  token: string,
  action: "suspend" | "resume" | "flush" | "drop",
  queue_name: string,
  reason: string
) =>
  adminReq<MTAQueueSnapshot>(`/v1/admin/queues/${action}`, token, {
    method: "POST",
    body: JSON.stringify({ queue_name, reason }),
  });

export const upsertTrafficShaping = (token: string, rule: TrafficShapingRule) =>
  adminReq<{ rule: TrafficShapingRule; kumomta_lua: string }>("/v1/admin/queues/shaping", token, {
    method: "PUT",
    body: JSON.stringify(rule),
  });

export const ingestPostmasterMetric = (token: string, payload: Partial<PostmasterMetric>) =>
  adminReq<PostmasterMetric>("/v1/admin/deliverability/postmaster", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const ingestSNDSMetric = (token: string, payload: Partial<SNDSMetric>) =>
  adminReq<SNDSMetric>("/v1/admin/deliverability/snds", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const fetchPrivacyOverview = (token: string) =>
  adminReq<{
    active_breaches: number;
    breaches: UUPDPBreachIncident[];
    dsar_requests: DSARRequestItem[];
    legal_holds: LegalHoldItem[];
    incidents: StatusIncidentItem[];
  }>("/v1/admin/privacy/overview", token);

export const declareUUPDPBreach = (
  token: string,
  payload: {
    title: string;
    severity: string;
    affected_workspaces: string[];
    exposed_data_types: string[];
    summary: string;
    mitigation_steps: string;
  }
) =>
  adminReq<UUPDPBreachIncident>("/v1/admin/privacy/breaches", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateBreachMilestones = (
  token: string,
  id: string,
  payload: { notified_subjects: boolean; notified_komdigi: boolean; notified_bssn: boolean; status?: string }
) =>
  adminReq<UUPDPBreachIncident>(`/v1/admin/privacy/breaches/${encodeURIComponent(id)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const createDSARRequest = (
  token: string,
  payload: { workspace_id: string; subject_email: string; request_type: string; regime: string }
) =>
  adminReq<DSARRequestItem>("/v1/admin/privacy/dsar", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const fulfillDSARRequest = (token: string, id: string) =>
  adminReq<DSARRequestItem>(`/v1/admin/privacy/dsar/${encodeURIComponent(id)}/fulfill`, token, {
    method: "POST",
  });

export const createLegalHold = (
  token: string,
  payload: { workspace_id: string; authority: string; reference_code: string; reason: string }
) =>
  adminReq<LegalHoldItem>("/v1/admin/privacy/legal-holds", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const liftLegalHold = (token: string, id: string) =>
  adminReq<LegalHoldItem>(`/v1/admin/privacy/legal-holds/${encodeURIComponent(id)}/lift`, token, {
    method: "POST",
  });

export const publishStatusIncident = (
  token: string,
  payload: { title: string; message: string; severity: string; affected_components: string[] }
) =>
  adminReq<StatusIncidentItem>("/v1/admin/incidents", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const resolveStatusIncident = (token: string, id: string) =>
  adminReq<StatusIncidentItem>(`/v1/admin/incidents/${encodeURIComponent(id)}/resolve`, token, {
    method: "POST",
  });

export const listAdminPasskeys = (token: string) =>
  adminReq<{ count: number; items: PasskeyCredentialItem[] }>("/v1/admin/security/passkeys", token);

export const registerAdminPasskey = (
  token: string,
  payload: { admin_email?: string; label: string; transports: string[] }
) =>
  adminReq<PasskeyCredentialItem>("/v1/admin/security/passkeys", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const revokeAdminPasskey = (token: string, id: string) =>
  adminReq<{ revoked: boolean }>(`/v1/admin/security/passkeys/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

// --- Admin Domain Review & Trust Onboarding ---

export const adminListDomains = (token: string, statusFilter = "all") =>
  adminReq<{ stats: AdminDomainStats; items: SendingDomain[] }>(
    `/v1/admin/domains?status=${encodeURIComponent(statusFilter)}`,
    token
  );

export const adminOverrideDNS = (token: string, id: string, note: string) =>
  adminReq<SendingDomain>(`/v1/admin/domains/${encodeURIComponent(id)}/override-dns`, token, {
    method: "POST",
    body: JSON.stringify({ note }),
  });

export const adminApproveDomain = (
  token: string,
  id: string,
  payload: { assigned_pool: string; review_notes: string; promote_trust_to_t1: boolean }
) =>
  adminReq<{ domain: SendingDomain }>(`/v1/admin/domains/${encodeURIComponent(id)}/approve`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const adminRejectDomain = (token: string, id: string, reason: string) =>
  adminReq<SendingDomain>(`/v1/admin/domains/${encodeURIComponent(id)}/reject`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });

export const adminSuspendDomain = (token: string, id: string, reason: string) =>
  adminReq<SendingDomain>(`/v1/admin/domains/${encodeURIComponent(id)}/suspend`, token, {
    method: "POST",
    body: JSON.stringify({ reason }),
  });
