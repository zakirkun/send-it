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
