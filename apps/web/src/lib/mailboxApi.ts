import { API_BASE } from "@/lib/api";
import { safeFetchJSON } from "@/lib/httpClient";

export type MailboxFolder = "inbox" | "sent" | "drafts" | "spam" | "archive" | "trash";

export interface MailboxAttachment {
  filename: string;
  content_type: string;
  size_bytes: number;
}

export interface HostedMailbox {
  id: string;
  workspace_id: string;
  address: string;
  local_part: string;
  domain: string;
  display_name: string;
  status: "active" | "suspended";
  quota_mb: number;
  used_bytes: number;
  is_catch_all: boolean;
  auto_reply_enabled: boolean;
  auto_reply_subject?: string;
  auto_reply_body?: string;
  signature_html?: string;
  imap_username: string;
  maildir_path: string;
  created_at: string;
  updated_at: string;
}

export interface MailboxFolderCounts {
  inbox: number;
  unread_inbox: number;
  sent: number;
  drafts: number;
  spam: number;
  archive: number;
  trash: number;
  starred: number;
}

export interface MailboxClientSettings {
  imap_host: string;
  imap_port: number;
  imap_security: string;
  pop3_host: string;
  pop3_port: number;
  smtp_host: string;
  smtp_port: number;
  smtps_port: number;
  username: string;
  maildir_path: string;
}

export interface EnrichedMailbox {
  mailbox: HostedMailbox;
  counts: MailboxFolderCounts;
  client_settings: MailboxClientSettings;
}

export interface MailboxAlias {
  id: string;
  workspace_id: string;
  source_address: string;
  target_mailbox_id: string;
  target_address: string;
  enabled: boolean;
  created_at: string;
}

export interface MailboxMessage {
  id: string;
  workspace_id: string;
  mailbox_id: string;
  thread_id: string;
  message_id_header?: string;
  in_reply_to?: string;
  direction: "inbound" | "outbound";
  folder: MailboxFolder;
  from: string;
  to: string[];
  cc?: string[];
  bcc?: string[];
  subject: string;
  snippet: string;
  text_body: string;
  html_body?: string;
  attachments?: MailboxAttachment[];
  is_read: boolean;
  is_starred: boolean;
  labels?: string[];
  size_bytes: number;
  guard_verdict: string;
  hard_floor_locked?: boolean;
  guard_symbols?: string[];
  spam_score: number;
  ai_phish_score: number;
  received_at: string;
  updated_at: string;
}

export interface MailboxLinuxConfig {
  maildir_enabled: boolean;
  maildir_root: string;
  imap_endpoint: string;
  smtp_endpoint: string;
  dovecot_users_file: string;
  postfix_vmailbox_map: string;
  postfix_valias_map: string;
}

export interface AdminMailboxSummary {
  total_mailboxes: number;
  active_mailboxes: number;
  suspended_mailboxes: number;
  total_aliases: number;
  total_messages: number;
  spam_intercepted: number;
  total_used_bytes: number;
  maildir_enabled: boolean;
  maildir_root?: string;
}

async function mbReq<T>(path: string, token: string, init?: RequestInit): Promise<T> {
  return safeFetchJSON<T>(`${API_BASE}${path}`, {
    ...init,
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
  });
}

// --- Customer Provisioning & Linux Config ---

export const listMailboxes = (token: string) =>
  mbReq<{
    workspace_id: string;
    count: number;
    items: EnrichedMailbox[];
    aliases: MailboxAlias[];
    total_used_bytes: number;
    total_quota_mb: number;
  }>("/v1/mailboxes", token);

export const createMailbox = (
  token: string,
  payload: {
    local_part: string;
    domain: string;
    display_name: string;
    quota_mb?: number;
    is_catch_all?: boolean;
  }
) =>
  mbReq<{
    mailbox: HostedMailbox;
    app_password: string;
    client_settings: MailboxClientSettings;
  }>("/v1/mailboxes", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const updateMailbox = (
  token: string,
  id: string,
  payload: {
    display_name?: string;
    quota_mb?: number;
    is_catch_all?: boolean;
    auto_reply_enabled?: boolean;
    auto_reply_subject?: string;
    auto_reply_body?: string;
    signature_html?: string;
    status?: "active" | "suspended";
  }
) =>
  mbReq<{ mailbox: HostedMailbox; client_settings: MailboxClientSettings }>(
    `/v1/mailboxes/${encodeURIComponent(id)}`,
    token,
    { method: "PUT", body: JSON.stringify(payload) }
  );

export const deleteMailbox = (token: string, id: string) =>
  mbReq<{ deleted: boolean; id: string }>(`/v1/mailboxes/${encodeURIComponent(id)}`, token, {
    method: "DELETE",
  });

export const rotateMailboxPassword = (token: string, id: string) =>
  mbReq<{
    mailbox: HostedMailbox;
    app_password: string;
    client_settings: MailboxClientSettings;
  }>(`/v1/mailboxes/${encodeURIComponent(id)}/rotate-password`, token, { method: "POST" });

export const createMailboxAlias = (
  token: string,
  payload: { source_address: string; target_mailbox_id: string }
) =>
  mbReq<MailboxAlias>("/v1/mailboxes/aliases", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const deleteMailboxAlias = (token: string, id: string) =>
  mbReq<{ deleted: boolean; id: string }>(
    `/v1/mailboxes/aliases/${encodeURIComponent(id)}`,
    token,
    { method: "DELETE" }
  );

export const fetchMailboxLinuxConfig = (token: string) =>
  mbReq<MailboxLinuxConfig>("/v1/mailboxes/linux-config", token);

// --- Webmail Client Operations ---

export const listMailboxMessages = (
  token: string,
  mailboxId: string,
  opts?: { folder?: string; q?: string; starred?: boolean; unread?: boolean; label?: string }
) => {
  const params = new URLSearchParams();
  if (opts?.folder) params.set("folder", opts.folder);
  if (opts?.q) params.set("q", opts.q);
  if (opts?.starred) params.set("starred", "true");
  if (opts?.unread) params.set("unread", "true");
  if (opts?.label) params.set("label", opts.label);
  const qs = params.toString();
  return mbReq<{ count: number; items: MailboxMessage[]; counts: MailboxFolderCounts }>(
    `/v1/mailboxes/${encodeURIComponent(mailboxId)}/messages${qs ? `?${qs}` : ""}`,
    token
  );
};

export const fetchMailboxThread = (token: string, mailboxId: string, threadId: string) =>
  mbReq<{ thread_id: string; count: number; messages: MailboxMessage[] }>(
    `/v1/mailboxes/${encodeURIComponent(mailboxId)}/threads/${encodeURIComponent(threadId)}`,
    token
  );

export const sendFromMailbox = (
  token: string,
  mailboxId: string,
  payload: {
    to: string[];
    cc?: string[];
    bcc?: string[];
    subject: string;
    text_body: string;
    html_body?: string;
    attachments?: Array<{ filename: string; content_type?: string; size_bytes?: number }>;
    in_reply_to?: string;
    thread_id?: string;
    draft_id?: string;
  }
) =>
  mbReq<{
    status?: string;
    quarantine_id?: string;
    reason?: string;
    message?: MailboxMessage;
    dispatch?: Record<string, unknown>;
    local_delivered_count?: number;
  }>(`/v1/mailboxes/${encodeURIComponent(mailboxId)}/send`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const saveMailboxDraft = (
  token: string,
  mailboxId: string,
  payload: {
    draft_id?: string;
    to: string[];
    cc?: string[];
    subject: string;
    text_body: string;
    html_body?: string;
    in_reply_to?: string;
    thread_id?: string;
  }
) =>
  mbReq<MailboxMessage>(`/v1/mailboxes/${encodeURIComponent(mailboxId)}/drafts`, token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

export const patchMailboxMessage = (
  token: string,
  mailboxId: string,
  msgId: string,
  payload: {
    is_read?: boolean;
    is_starred?: boolean;
    folder?: MailboxFolder;
    labels?: string[];
    set_labels?: boolean;
  }
) =>
  mbReq<MailboxMessage>(
    `/v1/mailboxes/${encodeURIComponent(mailboxId)}/messages/${encodeURIComponent(msgId)}`,
    token,
    { method: "PATCH", body: JSON.stringify(payload) }
  );

export const deleteMailboxMessage = (
  token: string,
  mailboxId: string,
  msgId: string,
  permanent = false
) =>
  mbReq<{ deleted: boolean; action: string }>(
    `/v1/mailboxes/${encodeURIComponent(mailboxId)}/messages/${encodeURIComponent(msgId)}${
      permanent ? "?permanent=true" : ""
    }`,
    token,
    { method: "DELETE" }
  );

export const emptyMailboxFolder = (token: string, mailboxId: string, folder: "trash" | "spam") =>
  mbReq<{ emptied: number; folder: string }>(
    `/v1/mailboxes/${encodeURIComponent(mailboxId)}/empty-folder`,
    token,
    { method: "POST", body: JSON.stringify({ folder }) }
  );

export const receiveMailboxMessage = (
  token: string,
  payload: {
    raw_mime?: string;
    from?: string;
    to?: string[];
    subject?: string;
    text_body?: string;
    html_body?: string;
    in_reply_to?: string;
    attachment?: string;
  }
) =>
  mbReq<{ delivered_count: number; messages: MailboxMessage[] }>("/v1/mailboxes/receive", token, {
    method: "POST",
    body: JSON.stringify(payload),
  });

// --- Internal Admin Oversight ---

export const fetchAdminMailboxes = (adminToken: string) =>
  mbReq<{ summary: AdminMailboxSummary; count: number; items: HostedMailbox[] }>(
    "/v1/admin/mailboxes",
    adminToken
  );

export const adminUpdateMailbox = (
  adminToken: string,
  id: string,
  payload: { status?: "active" | "suspended"; quota_mb?: number }
) =>
  mbReq<HostedMailbox>(`/v1/admin/mailboxes/${encodeURIComponent(id)}`, adminToken, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
