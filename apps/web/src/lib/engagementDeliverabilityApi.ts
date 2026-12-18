import { API_BASE } from "@/lib/api";

async function w2Req<T>(path: string, authToken: string, init?: RequestInit): Promise<T> {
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

// --- Hosted Preference Center ---

export interface PreferenceTopic {
  key: string;
  name_en: string;
  name_id: string;
  description: string;
  default_on: boolean;
}

export interface PreferenceCenterConfig {
  workspace_id: string;
  brand_name: string;
  accent_color: string;
  support_email: string;
  default_locale: string;
  topics: PreferenceTopic[];
}

export interface SubscriberPreference {
  workspace_id: string;
  email: string;
  subscribed_topics: Record<string, boolean>;
  frequency: string;
  paused_until?: string;
  global_unsubscribed: boolean;
  history: Array<{ action: string; detail: string; recorded_at: string }>;
  updated_at: string;
}

export const fetchPreferenceConfig = (token: string) =>
  w2Req<{ config: PreferenceCenterConfig; sample_token: string; sample_path: string }>(
    "/v1/preferences-config",
    token
  );

export const updatePreferenceConfig = (token: string, cfg: PreferenceCenterConfig) =>
  w2Req<PreferenceCenterConfig>("/v1/preferences-config", token, {
    method: "PUT",
    body: JSON.stringify(cfg),
  });

export const mintPreferenceToken = (token: string, email: string) =>
  w2Req<{ email: string; token: string; path: string }>("/v1/preferences/token", token, {
    method: "POST",
    body: JSON.stringify({ email }),
  });

export const fetchPublicPreferences = (signedToken: string) =>
  w2Req<{ config: PreferenceCenterConfig; preference: SubscriberPreference }>(
    `/v1/preferences/${encodeURIComponent(signedToken)}`,
    ""
  );

export const savePublicPreferences = (
  signedToken: string,
  payload: {
    subscribed_topics?: Record<string, boolean>;
    frequency?: string;
    global_unsubscribed: boolean;
  }
) =>
  w2Req<SubscriberPreference>(`/v1/preferences/${encodeURIComponent(signedToken)}`, "", {
    method: "PUT",
    body: JSON.stringify(payload),
  });

// --- Contact 360°, Engagement Scoring & Auto-Sunset ---

export interface ContactEngagementItem {
  workspace_id: string;
  email: string;
  full_name?: string;
  emails_sent: number;
  emails_opened: number;
  emails_clicked: number;
  score: number;
  tier: string;
  auto_sunsetted: boolean;
  last_sent_at?: string;
  last_opened_at?: string;
  timeline: Array<{ type: string; detail: string; recorded_at: string }>;
}

export interface SunsetPolicy {
  workspace_id: string;
  enabled: boolean;
  inactive_days: number;
  min_sends_without_open: number;
  action: string;
}

export const fetchEngagementContacts = (token: string, tier = "") =>
  w2Req<{
    count: number;
    active_cold_count: number;
    sunset_policy: SunsetPolicy;
    items: ContactEngagementItem[];
  }>(`/v1/engagement/contacts${tier ? `?tier=${encodeURIComponent(tier)}` : ""}`, token);

export const recordEngagementEvent = (
  token: string,
  payload: { email: string; full_name?: string; event_type: "sent" | "opened" | "clicked"; detail: string }
) =>
  w2Req<ContactEngagementItem>("/v1/engagement/events", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateSunsetPolicy = (token: string, policy: Partial<SunsetPolicy>) =>
  w2Req<SunsetPolicy>("/v1/engagement/sunset-policy", token, {
    method: "PUT",
    body: JSON.stringify(policy),
  });

export const runAutoSunsetSweep = (token: string) =>
  w2Req<{ sunsetted_count: number; sunsetted_emails: string[]; policy: SunsetPolicy }>(
    "/v1/engagement/sunset-run",
    token,
    { method: "POST" }
  );

// --- Proactive Workspace Alerts ---

export interface WorkspaceAlertRule {
  id: string;
  workspace_id: string;
  name: string;
  trigger_type: string;
  threshold_pct: number;
  channel: string;
  destination: string;
  enabled: boolean;
  last_triggered_at?: string;
}

export interface WorkspaceAlertDelivery {
  id: string;
  rule_id: string;
  trigger_type: string;
  channel: string;
  destination: string;
  summary: string;
  status: string;
  http_status?: number;
  created_at: string;
}

export const fetchWorkspaceAlerts = (token: string) =>
  w2Req<{ rules_count: number; rules: WorkspaceAlertRule[]; deliveries: WorkspaceAlertDelivery[] }>(
    "/v1/alerts",
    token
  );

export const createWorkspaceAlert = (
  token: string,
  payload: {
    name: string;
    trigger_type: string;
    threshold_pct: number;
    channel: string;
    destination: string;
  }
) =>
  w2Req<WorkspaceAlertRule>("/v1/alerts", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateWorkspaceAlert = (
  token: string,
  id: string,
  payload: { enabled?: boolean; threshold_pct?: number }
) =>
  w2Req<WorkspaceAlertRule>(`/v1/alerts/${encodeURIComponent(id)}`, token, {
    method: "PUT",
    body: JSON.stringify(payload),
  });

export const deleteWorkspaceAlert = (token: string, id: string) =>
  w2Req<{ deleted: boolean }>(`/v1/alerts/${encodeURIComponent(id)}`, token, { method: "DELETE" });

export const dispatchTestWorkspaceAlert = (token: string, id: string) =>
  w2Req<WorkspaceAlertDelivery>(`/v1/alerts/${encodeURIComponent(id)}/test`, token, { method: "POST" });

// --- Deliverability Health Coach ---

export interface HealthCoachReport {
  workspace_id: string;
  score: number;
  grade: string;
  status: string;
  breakdown: Record<string, number>;
  actions: Array<{
    severity: string;
    impact_points: number;
    title_en: string;
    title_id: string;
    fix_step_en: string;
    fix_step_id: string;
    target_tab: string;
  }>;
  evaluated_at: string;
}

export const fetchDeliverabilityCoach = (token: string) =>
  w2Req<HealthCoachReport>("/v1/deliverability/coach", token);
