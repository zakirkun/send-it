import { API_BASE } from "@/lib/api";
import { safeFetchJSON } from "@/lib/httpClient";

async function dxReq<T>(path: string, authToken: string, init?: RequestInit): Promise<T> {
  return safeFetchJSON<T>(`${API_BASE}${path}`, {
    ...init,
    headers: {
      ...(authToken ? { Authorization: `Bearer ${authToken}` } : {}),
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
}

// --- Customer Auth, Onboarding & Workspace Team RBAC ---

export interface CustomerUserProfile {
  id: string;
  email: string;
  full_name: string;
  mfa_enabled: boolean;
  workspace_id: string;
  role: string;
  created_at: string;
}

export interface OnboardingChecklist {
  workspace_id: string;
  completed: number;
  total: number;
  progress_pct: number;
  steps: Array<{ key: string; label: string; done: boolean }>;
}

export interface TeamMemberItem {
  id: string;
  workspace_id: string;
  email: string;
  full_name: string;
  role: string;
  status: string;
  invited_by?: string;
  updated_at: string;
}

export const userRegister = (payload: {
  email: string;
  full_name: string;
  password: string;
  workspace_name: string;
}) =>
  dxReq<{ token: string; user: CustomerUserProfile; onboarding: OnboardingChecklist }>(
    "/v1/user/auth/register",
    "",
    { method: "POST", body: JSON.stringify(payload) }
  );

export const userLogin = (payload: { email: string; password: string; totp_code?: string }) =>
  dxReq<{ token: string; user: CustomerUserProfile; onboarding: OnboardingChecklist }>(
    "/v1/user/auth/login",
    "",
    { method: "POST", body: JSON.stringify(payload) }
  );

export const fetchCustomerMe = (token: string) =>
  dxReq<{ user: CustomerUserProfile; onboarding: OnboardingChecklist }>("/v1/user/auth/me", token);

export const userLogout = (token: string) =>
  dxReq<{ logged_out: boolean }>("/v1/user/auth/logout", token, { method: "POST" });

export const userEnableMFA = (token: string) =>
  dxReq<{
    mfa_enabled: boolean;
    pending_confirmation?: boolean;
    totp_secret: string;
    otpauth_uri: string;
  }>("/v1/user/auth/mfa/enable", token, { method: "POST" });

export const userConfirmMFA = (token: string, totp_code: string) =>
  dxReq<{ mfa_enabled: boolean }>("/v1/user/auth/mfa/confirm", token, {
    method: "POST",
    body: JSON.stringify({ totp_code }),
  });

export const fetchOnboarding = (token: string) =>
  dxReq<OnboardingChecklist>("/v1/user/onboarding", token);

export const fetchWorkspaceTeam = (token: string) =>
  dxReq<{
    workspace_id: string;
    count: number;
    items: TeamMemberItem[];
    role_scopes: Record<string, string[]>;
  }>("/v1/user/team", token);

export const inviteTeamMember = (
  token: string,
  payload: { email: string; full_name: string; role: string }
) =>
  dxReq<TeamMemberItem>("/v1/user/team/invite", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateTeamMemberRole = (token: string, id: string, role: string) =>
  dxReq<TeamMemberItem>(`/v1/user/team/${encodeURIComponent(id)}/role`, token, {
    method: "PUT",
    body: JSON.stringify({ role }),
  });

export const removeTeamMember = (token: string, id: string) =>
  dxReq<{ removed: boolean }>(`/v1/user/team/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

// --- Virtual Email Testing Sandbox / Catch-All Inbox ---

export interface SandboxMessageItem {
  id: string;
  workspace_id: string;
  stream: string;
  from: string;
  to: string[];
  subject: string;
  html_body: string;
  text_body: string;
  headers?: Record<string, string>;
  html_bytes: number;
  gmail_clipped: boolean;
  links: string[];
  guard_verdict: string;
  guard_grade: string;
  spam_score: number;
  ai_phish_score: number;
  created_at: string;
}

export const fetchSandboxMessages = (token: string, toFilter = "", q = "") => {
  const params = new URLSearchParams();
  if (toFilter) params.set("to", toFilter);
  if (q) params.set("q", q);
  const qs = params.toString();
  return dxReq<{ count: number; items: SandboxMessageItem[] }>(
    `/v1/sandbox/messages${qs ? `?${qs}` : ""}`,
    token
  );
};

export const clearSandboxInbox = (token: string) =>
  dxReq<{ cleared: number }>("/v1/sandbox/messages", token, { method: "DELETE" });

export const deleteSandboxMessage = (token: string, id: string) =>
  dxReq<{ deleted: boolean }>(`/v1/sandbox/messages/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

// --- Versioned Email Template Studio ---

export interface LocalizedContent {
  subject: string;
  html_body: string;
  text_body: string;
  rtl?: boolean;
}

export interface TemplateVersionItem {
  version: number;
  status: string;
  change_note: string;
  locales: Record<string, LocalizedContent>;
  sample_variables?: Record<string, unknown>;
  created_by: string;
  created_at: string;
}

export interface StudioTemplateItem {
  id: string;
  workspace_id: string;
  slug: string;
  name: string;
  category: string;
  default_locale: string;
  published_version: number;
  versions: TemplateVersionItem[];
  updated_at: string;
}

export interface RenderedTemplatePreview {
  template_id: string;
  slug: string;
  version: number;
  locale_used: string;
  subject: string;
  html_body: string;
  text_body: string;
  rtl: boolean;
  html_bytes: number;
  gmail_clipped: boolean;
  extracted_vars?: string[];
}

export const listStudioTemplates = (token: string) =>
  dxReq<{ count: number; items: StudioTemplateItem[] }>("/v1/template-studio", token);

export const createStudioTemplate = (
  token: string,
  payload: {
    slug: string;
    name: string;
    category: string;
    default_locale: string;
    locales: Record<string, LocalizedContent>;
    sample_variables?: Record<string, unknown>;
    publish: boolean;
  }
) =>
  dxReq<StudioTemplateItem>("/v1/template-studio", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const addTemplateVersion = (
  token: string,
  id: string,
  payload: {
    change_note: string;
    locales: Record<string, LocalizedContent>;
    sample_variables?: Record<string, unknown>;
    publish: boolean;
  }
) =>
  dxReq<StudioTemplateItem>(`/v1/template-studio/${encodeURIComponent(id)}/versions`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const rollbackTemplateVersion = (token: string, id: string, target_version: number) =>
  dxReq<StudioTemplateItem>(`/v1/template-studio/${encodeURIComponent(id)}/rollback`, token, {
    method: "POST",
    body: JSON.stringify({ target_version }),
  });

export const renderStudioTemplate = (
  token: string,
  id: string,
  payload: { locale: string; version?: number; variables: Record<string, unknown> }
) =>
  dxReq<RenderedTemplatePreview>(`/v1/template-studio/${encodeURIComponent(id)}/render`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

// --- Message Streams, Scheduled Sends & Rich Activity Timeline ---

export interface MessageStreamItem {
  slug: string;
  workspace_id: string;
  name: string;
  stream_type: string;
  track_opens: boolean;
  track_clicks: boolean;
  zero_body_retention: boolean;
  description: string;
}

export interface ScheduledEmailItem {
  id: string;
  workspace_id: string;
  stream: string;
  from: string;
  to: string[];
  subject: string;
  send_at: string;
  status: string;
  message_id?: string;
}

export interface MessageActivityDetail {
  message_id: string;
  workspace_id: string;
  stream: string;
  from: string;
  to: string[];
  subject: string;
  html_preview?: string;
  text_preview?: string;
  zero_body_retention: boolean;
  delivery_backend: string;
  guard_verdict: string;
  spam_score: number;
  status: string;
  timeline: Array<{ stage: string; detail: string; timestamp: string }>;
  created_at: string;
}

export const listMessageStreams = (token: string) =>
  dxReq<{ count: number; items: MessageStreamItem[] }>("/v1/streams", token);

export const saveMessageStream = (token: string, payload: Partial<MessageStreamItem>) =>
  dxReq<MessageStreamItem>("/v1/streams", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const listScheduledEmails = (token: string) =>
  dxReq<{ count: number; items: ScheduledEmailItem[] }>("/v1/emails/scheduled", token);

export const cancelScheduledEmail = (token: string, id: string) =>
  dxReq<ScheduledEmailItem>(`/v1/emails/scheduled/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

export const dispatchScheduledEmailNow = (token: string, id: string) =>
  dxReq<{ scheduled: ScheduledEmailItem; dispatch: Record<string, unknown> }>(
    `/v1/emails/scheduled/${encodeURIComponent(id)}/dispatch-now`,
    token,
    { method: "POST" }
  );

export const fetchMessageActivity = (token: string, messageId: string) =>
  dxReq<MessageActivityDetail>(`/v1/messages/${encodeURIComponent(messageId)}`, token);

export const resendMessageById = (token: string, messageId: string) =>
  dxReq<{ original_message_id: string; resend: Record<string, unknown> }>(
    `/v1/messages/${encodeURIComponent(messageId)}/resend`,
    token,
    { method: "POST" }
  );

export const sendAdvancedEmail = (
  token: string,
  payload: {
    stream: string;
    from: string;
    to: string[];
    subject?: string;
    html?: string;
    text?: string;
    template_id?: string;
    locale?: string;
    variables?: Record<string, unknown>;
    send_at?: string;
    options?: { sandbox?: boolean; zero_body_retention?: boolean };
  }
) =>
  dxReq<Record<string, unknown>>("/v1/emails", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });
