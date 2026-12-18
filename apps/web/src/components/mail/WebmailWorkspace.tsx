"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useMail } from "@/components/mail/MailContext";
import { useI18n } from "@/lib/i18n";
import {
  deleteMailboxMessage,
  emptyMailboxFolder,
  fetchMailboxThread,
  listMailboxMessages,
  MailboxFolder,
  MailboxFolderCounts,
  MailboxMessage,
  patchMailboxMessage,
  receiveMailboxMessage,
  saveMailboxDraft,
  sendFromMailbox,
} from "@/lib/mailboxApi";

export type WebmailFolderView = MailboxFolder | "starred";

const FOLDERS: Array<{ id: WebmailFolderView; labelEn: string; labelId: string }> = [
  { id: "inbox", labelEn: "Inbox", labelId: "Kotak Masuk" },
  { id: "starred", labelEn: "Starred", labelId: "Berbintang" },
  { id: "sent", labelEn: "Sent", labelId: "Terkirim" },
  { id: "drafts", labelEn: "Drafts", labelId: "Draf" },
  { id: "spam", labelEn: "Guard Spam", labelId: "Spam Guard" },
  { id: "archive", labelEn: "Archive", labelId: "Arsip" },
  { id: "trash", labelEn: "Trash", labelId: "Sampah" },
];

function formatShortTime(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function WebmailWorkspace({ folder }: { folder: WebmailFolderView }) {
  const { lang, t } = useI18n();
  const { apiKey, selectedMailbox, loading: loadingMailboxes, refreshMailboxes } = useMail();

  const [messages, setMessages] = useState<MailboxMessage[]>([]);
  const [counts, setCounts] = useState<MailboxFolderCounts>({
    inbox: 0,
    unread_inbox: 0,
    sent: 0,
    drafts: 0,
    spam: 0,
    archive: 0,
    trash: 0,
    starred: 0,
  });
  const [searchQuery, setSearchQuery] = useState("");
  const [unreadOnly, setUnreadOnly] = useState(false);

  const [selectedMsg, setSelectedMsg] = useState<MailboxMessage | null>(null);
  const [threadMessages, setThreadMessages] = useState<MailboxMessage[]>([]);
  const [renderHtml, setRenderHtml] = useState(false);

  // Quick reply state
  const [replyText, setReplyText] = useState("");
  const [replyBusy, setReplyBusy] = useState(false);

  // Compose modal state
  const [composeOpen, setComposeOpen] = useState(false);
  const [composeDraftId, setComposeDraftId] = useState("");
  const [composeTo, setComposeTo] = useState("");
  const [composeCc, setComposeCc] = useState("");
  const [composeSubject, setComposeSubject] = useState("");
  const [composeBody, setComposeBody] = useState("");
  const [composeInReplyTo, setComposeInReplyTo] = useState("");
  const [composeThreadId, setComposeThreadId] = useState("");
  const [composeBusy, setComposeBusy] = useState(false);

  // Simulate inbound state
  const [simOpen, setSimOpen] = useState(false);
  const [simFrom, setSimFrom] = useState("Nadia Partner <nadia@vendor.co.id>");
  const [simSubject, setSimSubject] = useState("Q4 Integration Review & API Keys");
  const [simBody, setSimBody] = useState("Hi team, our webhook verification succeeded on staging. Ready to cut over production!");
  const [simAttachment, setSimAttachment] = useState("");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const mailboxId = selectedMailbox?.mailbox.id ?? "";

  const loadMessages = useCallback(async () => {
    if (!apiKey.trim() || !mailboxId) return;
    setErr(null);
    try {
      const res = await listMailboxMessages(apiKey, mailboxId, {
        folder: folder === "starred" ? undefined : folder,
        starred: folder === "starred",
        q: searchQuery.trim() || undefined,
        unread: unreadOnly,
      });
      setMessages(res.items ?? []);
      if (res.counts) setCounts(res.counts);
      setSelectedMsg((prev) => {
        if (!prev) return res.items?.[0] ?? null;
        return res.items.find((m) => m.id === prev.id) ?? res.items?.[0] ?? null;
      });
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load folder messages");
    }
  }, [apiKey, mailboxId, folder, searchQuery, unreadOnly]);

  useEffect(() => {
    void loadMessages();
  }, [loadMessages]);

  useEffect(() => {
    if (!apiKey.trim() || !mailboxId || !selectedMsg) {
      setThreadMessages([]);
      return;
    }
    let active = true;
    async function loadThread() {
      try {
        const res = await fetchMailboxThread(apiKey, mailboxId, selectedMsg!.thread_id);
        if (active) setThreadMessages(res.messages ?? [selectedMsg!]);
      } catch {
        if (active) setThreadMessages([selectedMsg!]);
      }
    }
    void loadThread();
    return () => {
      active = false;
    };
  }, [apiKey, mailboxId, selectedMsg]);

  async function onSelectMessage(msg: MailboxMessage) {
    if (msg.folder === "drafts") {
      setComposeDraftId(msg.id);
      setComposeTo((msg.to ?? []).join(", "));
      setComposeCc((msg.cc ?? []).join(", "));
      setComposeSubject(msg.subject);
      setComposeBody(msg.text_body);
      setComposeInReplyTo(msg.in_reply_to ?? "");
      setComposeThreadId(msg.thread_id);
      setComposeOpen(true);
      return;
    }
    setSelectedMsg(msg);
    setRenderHtml(false);
    if (!msg.is_read && mailboxId) {
      try {
        await patchMailboxMessage(apiKey, mailboxId, msg.id, { is_read: true });
        await loadMessages();
      } catch {
        // non-blocking read update
      }
    }
  }

  function openNewCompose(preset?: {
    to?: string;
    subject?: string;
    body?: string;
    inReplyTo?: string;
    threadId?: string;
  }) {
    setComposeDraftId("");
    setComposeTo(preset?.to ?? "");
    setComposeCc("");
    setComposeSubject(preset?.subject ?? "");
    setComposeBody(preset?.body ?? "");
    setComposeInReplyTo(preset?.inReplyTo ?? "");
    setComposeThreadId(preset?.threadId ?? "");
    setComposeOpen(true);
  }

  async function onSendCompose(e: React.FormEvent) {
    e.preventDefault();
    if (!mailboxId) return;
    const toList = composeTo
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    const ccList = composeCc
      .split(",")
      .map((s) => s.trim())
      .filter(Boolean);
    if (toList.length === 0) {
      setErr(t("Enter at least one recipient email address.", "Masukkan minimal satu alamat penerima."));
      return;
    }
    setComposeBusy(true);
    setErr(null);
    setNotice(null);
    try {
      const res = await sendFromMailbox(apiKey, mailboxId, {
        to: toList,
        cc: ccList.length > 0 ? ccList : undefined,
        subject: composeSubject.trim() || "(no subject)",
        text_body: composeBody,
        in_reply_to: composeInReplyTo || undefined,
        thread_id: composeThreadId || undefined,
        draft_id: composeDraftId || undefined,
      });
      setComposeOpen(false);
      if (res.status === "quarantined") {
        setNotice(
          t(
            `Held in Guard Quarantine (${res.quarantine_id ?? "pending"}) before touching egress IPs.`,
            `Ditahan di Karantina Guard (${res.quarantine_id ?? "pending"}) sebelum menyentuh IP egress.`
          )
        );
      } else if (res.status === "suppressed") {
        setNotice(
          t(
            `Skipped delivery: recipient is on the workspace suppression list (${res.reason ?? "suppressed"}).`,
            `Pengiriman dilewati: penerima berada pada daftar supresi (${res.reason ?? "suppressed"}).`
          )
        );
      } else {
        const verdictLabel = res.message?.guard_verdict ?? "pass";
        const localCount = res.local_delivered_count ?? 0;
        setNotice(
          t(
            `Message sent through Send-It 4-Layer Guard (${verdictLabel}).${
              localCount > 0
                ? ` Delivered locally to ${localCount} hosted mailbox(es).`
                : ""
            }`,
            `Pesan terkirim melalui Guard 4-Lapis (${verdictLabel}).${
              localCount > 0 ? ` Terkirim lokal ke ${localCount} mailbox.` : ""
            }`
          )
        );
      }
      await Promise.all([loadMessages(), refreshMailboxes()]);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to send message");
    } finally {
      setComposeBusy(false);
    }
  }

  async function onSaveDraft() {
    if (!mailboxId) return;
    setComposeBusy(true);
    setErr(null);
    try {
      const saved = await saveMailboxDraft(apiKey, mailboxId, {
        draft_id: composeDraftId || undefined,
        to: composeTo
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        cc: composeCc
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        subject: composeSubject.trim() || "(draft)",
        text_body: composeBody,
        in_reply_to: composeInReplyTo || undefined,
        thread_id: composeThreadId || undefined,
      });
      setComposeDraftId(saved.id);
      setNotice(t("Draft saved.", "Draf tersimpan."));
      await loadMessages();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to save draft");
    } finally {
      setComposeBusy(false);
    }
  }

  async function onSendQuickReply(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedMsg || !mailboxId || !replyText.trim()) return;
    setReplyBusy(true);
    setErr(null);
    try {
      const targetTo =
        selectedMsg.direction === "inbound" ? [selectedMsg.from] : selectedMsg.to;
      const subj = selectedMsg.subject.toLowerCase().startsWith("re:")
        ? selectedMsg.subject
        : `Re: ${selectedMsg.subject}`;
      await sendFromMailbox(apiKey, mailboxId, {
        to: targetTo,
        subject: subj,
        text_body: replyText.trim(),
        in_reply_to: selectedMsg.message_id_header,
        thread_id: selectedMsg.thread_id,
      });
      setReplyText("");
      setNotice(t("Reply sent and recorded in thread.", "Balasan terkirim dan dicatat di utas."));
      await Promise.all([loadMessages(), refreshMailboxes()]);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Reply failed");
    } finally {
      setReplyBusy(false);
    }
  }

  async function onSimulateInbound(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedMailbox) return;
    setErr(null);
    try {
      const res = await receiveMailboxMessage(apiKey, {
        from: simFrom.trim(),
        to: [selectedMailbox.mailbox.address],
        subject: simSubject.trim(),
        text_body: simBody,
        attachment: simAttachment.trim() || undefined,
      });
      const destFolder = res.messages[0]?.folder ?? "inbox";
      setSimOpen(false);
      setNotice(
        t(
          `Inbound email evaluated by 4-Layer Guard and delivered to ${destFolder.toUpperCase()}.`,
          `Email masuk dievaluasi Guard 4-Lapis dan dikirim ke folder ${destFolder.toUpperCase()}.`
        )
      );
      await Promise.all([loadMessages(), refreshMailboxes()]);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Inbound simulation failed");
    }
  }

  function folderBadge(id: WebmailFolderView): number {
    switch (id) {
      case "inbox":
        return counts.unread_inbox;
      case "starred":
        return counts.starred;
      case "sent":
        return counts.sent;
      case "drafts":
        return counts.drafts;
      case "spam":
        return counts.spam;
      case "archive":
        return counts.archive;
      case "trash":
        return counts.trash;
    }
  }

  if (loadingMailboxes && !selectedMailbox) {
    return (
      <div className="flex flex-1 items-center justify-center p-12 font-mono text-xs text-zinc-500">
        {t("Loading hosted mailboxes...", "Memuat mailbox...")}
      </div>
    );
  }

  if (!selectedMailbox) {
    return (
      <div className="mx-auto my-20 max-w-md rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-center text-xs">
        <h1 className="text-base font-semibold text-zinc-100">
          {t("No Hosted Mailbox Provisioned Yet", "Belum Ada Mailbox Dibuat")}
        </h1>
        <p className="mt-2 text-zinc-400">
          {t(
            "Create your first custom-domain mailbox in the Console to start sending and receiving email.",
            "Buat mailbox domain khusus pertama Anda di Konsol untuk mulai mengirim dan menerima email."
          )}
        </p>
        <Link
          href="/console/mailboxes"
          className="mt-5 inline-block rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
        >
          {t("Provision Mailbox →", "Buat Mailbox →")}
        </Link>
      </div>
    );
  }

  const quotaBytes = selectedMailbox.mailbox.quota_mb * 1024 * 1024;
  const usedPct = quotaBytes > 0 ? Math.min(100, (selectedMailbox.mailbox.used_bytes / quotaBytes) * 100) : 0;

  return (
    <div className="flex min-h-0 flex-1 flex-col lg:flex-row">
      {/* Left Rail: Compose + Folders + Storage Meter */}
      <aside className="w-full shrink-0 border-b border-zinc-800 bg-zinc-950 p-3 lg:w-56 lg:border-b-0 lg:border-r">
        <button
          type="button"
          onClick={() => openNewCompose()}
          className="w-full rounded-lg bg-emerald-500 px-3 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-emerald-400"
        >
          {t("+ Compose Email", "+ Tulis Email")}
        </button>

        <button
          type="button"
          onClick={() => setSimOpen(true)}
          className="mt-2 w-full rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 font-mono text-[11px] text-zinc-300 hover:border-emerald-500/40 hover:text-emerald-300"
        >
          {t("Simulate Inbound Mail", "Simulasi Email Masuk")}
        </button>

        <nav className="mt-4 space-y-0.5" aria-label={t("Mailbox folders", "Folder mailbox")}>
          {FOLDERS.map((f) => {
            const active = folder === f.id;
            const badge = folderBadge(f.id);
            return (
              <Link
                key={f.id}
                href={`/mail/${f.id}`}
                className={`flex items-center justify-between rounded-lg px-2.5 py-2 text-xs transition ${
                  active
                    ? "bg-emerald-500/15 font-medium text-emerald-300"
                    : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                }`}
              >
                <span>{lang === "id" ? f.labelId : f.labelEn}</span>
                {badge > 0 && (
                  <span
                    className={`rounded px-1.5 py-0.5 font-mono text-[10px] tabular-nums ${
                      f.id === "spam"
                        ? "bg-amber-500/20 text-amber-300"
                        : active
                          ? "bg-emerald-500/25 text-emerald-200"
                          : "bg-zinc-800 text-zinc-300"
                    }`}
                  >
                    {badge}
                  </span>
                )}
              </Link>
            );
          })}
        </nav>

        {(folder === "trash" || folder === "spam") && messages.length > 0 && (
          <button
            type="button"
            onClick={async () => {
              await emptyMailboxFolder(apiKey, mailboxId, folder);
              setSelectedMsg(null);
              await Promise.all([loadMessages(), refreshMailboxes()]);
            }}
            className="mt-4 w-full rounded-lg border border-rose-500/40 bg-rose-500/10 py-1.5 text-[11px] text-rose-300 hover:bg-rose-500/20"
          >
            {folder === "trash"
              ? t("Empty Trash", "Kosongkan Sampah")
              : t("Empty Spam", "Kosongkan Spam")}
          </button>
        )}

        <div className="mt-6 border-t border-zinc-800 pt-3 font-mono text-[11px] text-zinc-400">
          <div className="flex justify-between">
            <span>{t("Storage", "Penyimpanan")}</span>
            <span className="tabular-nums">{usedPct.toFixed(1)}%</span>
          </div>
          <div className="mt-1.5 h-1.5 w-full overflow-hidden rounded-full bg-zinc-800">
            <div className="h-full bg-emerald-400" style={{ width: `${Math.max(2, usedPct)}%` }} />
          </div>
          <div className="mt-1 text-[10px] text-zinc-500 tabular-nums">
            {formatBytes(selectedMailbox.mailbox.used_bytes)} / {selectedMailbox.mailbox.quota_mb} MB
          </div>
        </div>
      </aside>

      {/* Middle Pane: Search + Message List */}
      <section className="flex w-full shrink-0 flex-col border-b border-zinc-800 bg-zinc-950/60 lg:w-96 lg:border-b-0 lg:border-r">
        <div className="border-b border-zinc-800 p-3">
          <div className="flex gap-2">
            <input
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder={t("Search subject, sender, body...", "Cari subjek, pengirim, isi...")}
              className="flex-1 rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-emerald-500 focus:outline-none"
            />
            <button
              type="button"
              onClick={() => setUnreadOnly((v) => !v)}
              className={`rounded-lg border px-2.5 py-1.5 font-mono text-[11px] ${
                unreadOnly
                  ? "border-emerald-500/50 bg-emerald-500/15 text-emerald-300"
                  : "border-zinc-800 bg-zinc-900 text-zinc-400"
              }`}
            >
              {t("Unread", "Baru")}
            </button>
          </div>
          {err && <div className="mt-2 text-[11px] text-rose-300">{err}</div>}
          {notice && <div className="mt-2 text-[11px] text-emerald-300">{notice}</div>}
        </div>

        <div className="flex-1 divide-y divide-zinc-800/70 overflow-y-auto">
          {messages.length === 0 ? (
            <div className="p-8 text-center text-xs text-zinc-500">
              {t("No messages in this folder.", "Tidak ada pesan di folder ini.")}
            </div>
          ) : (
            messages.map((msg) => {
              const active = selectedMsg?.id === msg.id;
              return (
                <div
                  key={msg.id}
                  onClick={() => void onSelectMessage(msg)}
                  role="button"
                  tabIndex={0}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" || e.key === " ") {
                      e.preventDefault();
                      void onSelectMessage(msg);
                    }
                  }}
                  className={`cursor-pointer p-3.5 text-xs transition ${
                    active
                      ? "bg-emerald-500/10"
                      : "hover:bg-zinc-900/80"
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      {!msg.is_read && (
                        <span className="h-2 w-2 shrink-0 rounded-full bg-emerald-400" />
                      )}
                      <span
                        className={`truncate ${
                          msg.is_read ? "text-zinc-300" : "font-semibold text-zinc-50"
                        }`}
                      >
                        {msg.direction === "outbound"
                          ? `To: ${(msg.to ?? []).join(", ")}`
                          : msg.from}
                      </span>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <span className="font-mono text-[10px] text-zinc-500 tabular-nums">
                        {formatShortTime(msg.received_at)}
                      </span>
                      <button
                        type="button"
                        aria-label={msg.is_starred ? "Unstar" : "Star"}
                        onClick={async (e) => {
                          e.stopPropagation();
                          await patchMailboxMessage(apiKey, mailboxId, msg.id, {
                            is_starred: !msg.is_starred,
                          });
                          await loadMessages();
                        }}
                        className="text-zinc-500 hover:text-amber-300"
                      >
                        <svg
                          viewBox="0 0 16 16"
                          className={`h-3.5 w-3.5 ${
                            msg.is_starred ? "fill-amber-400 text-amber-400" : "fill-none"
                          }`}
                          stroke="currentColor"
                          strokeWidth="1.4"
                        >
                          <path d="M8 2.2l1.8 3.65 4.03.58-2.92 2.84.69 4.02L8 11.4l-3.6 1.89.69-4.02L2.17 6.43l4.03-.58L8 2.2z" />
                        </svg>
                      </button>
                    </div>
                  </div>

                  <div
                    className={`mt-1 truncate ${
                      msg.is_read ? "text-zinc-300" : "font-semibold text-zinc-100"
                    }`}
                  >
                    {msg.subject}
                  </div>
                  <div className="mt-0.5 line-clamp-1 text-[11px] text-zinc-500">{msg.snippet}</div>

                  <div className="mt-2 flex flex-wrap items-center gap-1.5 font-mono text-[10px]">
                    <span
                      className={`rounded px-1.5 py-0.5 uppercase ${
                        msg.guard_verdict === "pass"
                          ? "bg-emerald-500/10 text-emerald-400"
                          : msg.guard_verdict === "block"
                            ? "bg-rose-500/15 text-rose-300"
                            : "bg-amber-500/15 text-amber-300"
                      }`}
                    >
                      guard:{msg.guard_verdict}
                    </span>
                    {(msg.attachments?.length ?? 0) > 0 && (
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-zinc-300">
                        {msg.attachments!.length} file
                      </span>
                    )}
                    {(msg.labels ?? []).map((lb) => (
                      <span key={lb} className="rounded bg-zinc-800 px-1.5 py-0.5 text-zinc-400">
                        {lb}
                      </span>
                    ))}
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>

      {/* Right Pane: Threaded Conversation Reader + Quick Reply */}
      <main className="flex min-w-0 flex-1 flex-col bg-zinc-950">
        {!selectedMsg ? (
          <div className="flex flex-1 items-center justify-center p-12 text-xs text-zinc-500">
            {t("Select a conversation to read or compose a new email.", "Pilih percakapan untuk dibaca atau tulis email baru.")}
          </div>
        ) : (
          <>
            {/* Message Action Bar */}
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800 px-5 py-3 text-xs">
              <div className="flex flex-wrap gap-1.5">
                <button
                  type="button"
                  onClick={() =>
                    openNewCompose({
                      to:
                        selectedMsg.direction === "inbound"
                          ? selectedMsg.from
                          : (selectedMsg.to ?? []).join(", "),
                      subject: selectedMsg.subject.toLowerCase().startsWith("re:")
                        ? selectedMsg.subject
                        : `Re: ${selectedMsg.subject}`,
                      inReplyTo: selectedMsg.message_id_header,
                      threadId: selectedMsg.thread_id,
                    })
                  }
                  className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-zinc-200 hover:border-emerald-500/50"
                >
                  {t("Reply", "Balas")}
                </button>
                <button
                  type="button"
                  onClick={() =>
                    openNewCompose({
                      subject: `Fwd: ${selectedMsg.subject}`,
                      body: `\n\n--- Forwarded message ---\nFrom: ${selectedMsg.from}\nSubject: ${selectedMsg.subject}\n\n${selectedMsg.text_body}`,
                    })
                  }
                  className="rounded-lg border border-zinc-800 px-3 py-1.5 text-zinc-300 hover:bg-zinc-900"
                >
                  {t("Forward", "Teruskan")}
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    const target: MailboxFolder =
                      selectedMsg.folder === "archive" ? "inbox" : "archive";
                    await patchMailboxMessage(apiKey, mailboxId, selectedMsg.id, { folder: target });
                    await loadMessages();
                  }}
                  className="rounded-lg border border-zinc-800 px-3 py-1.5 text-zinc-300 hover:bg-zinc-900"
                >
                  {selectedMsg.folder === "archive"
                    ? t("Move to Inbox", "Pindah ke Inbox")
                    : t("Archive", "Arsipkan")}
                </button>
                <button
                  type="button"
                  disabled={Boolean(selectedMsg.hard_floor_locked && selectedMsg.folder === "spam")}
                  onClick={async () => {
                    setErr(null);
                    try {
                      const target: MailboxFolder =
                        selectedMsg.folder === "spam" ? "inbox" : "spam";
                      await patchMailboxMessage(apiKey, mailboxId, selectedMsg.id, { folder: target });
                      await loadMessages();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Move failed");
                    }
                  }}
                  className="rounded-lg border border-amber-500/40 px-3 py-1.5 text-amber-300 hover:bg-amber-500/10 disabled:cursor-not-allowed disabled:opacity-40"
                >
                  {selectedMsg.folder === "spam"
                    ? selectedMsg.hard_floor_locked
                      ? t("Locked by Guard Floor", "Terkunci Lantai Guard")
                      : t("Not Spam → Inbox", "Bukan Spam → Inbox")
                    : t("Report Spam", "Laporkan Spam")}
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    await deleteMailboxMessage(
                      apiKey,
                      mailboxId,
                      selectedMsg.id,
                      selectedMsg.folder === "trash"
                    );
                    setSelectedMsg(null);
                    await Promise.all([loadMessages(), refreshMailboxes()]);
                  }}
                  className="rounded-lg border border-rose-500/40 px-3 py-1.5 text-rose-300 hover:bg-rose-500/10"
                >
                  {selectedMsg.folder === "trash"
                    ? t("Delete Forever", "Hapus Permanen")
                    : t("Delete", "Hapus")}
                </button>
              </div>

              {selectedMsg.html_body && !selectedMsg.hard_floor_locked && (
                <button
                  type="button"
                  onClick={() => setRenderHtml((v) => !v)}
                  className="rounded-lg border border-zinc-800 px-2.5 py-1 font-mono text-[11px] text-zinc-400 hover:text-zinc-200"
                >
                  {renderHtml ? t("View Plain Text", "Lihat Teks Polos") : t("Sandboxed HTML View", "Pratinjau HTML Aman")}
                </button>
              )}
            </div>

            {/* Guard Safety Protection Banner for Hard-Floor Blocked or Quarantined Mail */}
            {(selectedMsg.hard_floor_locked || selectedMsg.guard_verdict === "quarantine") && (
              <div
                className={`border-b px-5 py-3 text-xs ${
                  selectedMsg.hard_floor_locked
                    ? "border-rose-500/40 bg-rose-500/15 text-rose-200"
                    : "border-amber-500/40 bg-amber-500/10 text-amber-200"
                }`}
              >
                <div className="font-semibold">
                  {selectedMsg.hard_floor_locked
                    ? t(
                        "Protected by Send-It Guard Hard Safety Floor — Locked in Spam",
                        "Dilindungi Lantai Keamanan Mutlak Guard Send-It — Terkunci di Spam"
                      )
                    : t(
                        "Held by Send-It 4-Layer Guard — Review Before Trusting",
                        "Ditahan oleh Guard 4-Lapis Send-It — Tinjau Sebelum Mempercayai"
                      )}
                </div>
                <p className="mt-0.5 text-[11px] opacity-90">
                  {selectedMsg.hard_floor_locked
                    ? t(
                        "Malware attachment, active script payload, or high-confidence phishing detected. HTML rendering and moving to Inbox are disabled; delete safely.",
                        "Lampiran berbahaya, skrip aktif, atau phishing terdeteksi. Pratinjau HTML dan pemindahan ke Inbox dinonaktifkan; hapus dengan aman."
                      )
                    : t(
                        "Flagged for elevated spam score or fail-safe Guard check. Verify sender before moving to Inbox.",
                        "Ditandai karena skor spam tinggi atau pemeriksaan fail-safe Guard. Verifikasi pengirim sebelum memindahkan ke Inbox."
                      )}
                </p>
                {(selectedMsg.guard_symbols?.length ?? 0) > 0 && (
                  <div className="mt-1.5 flex flex-wrap gap-1.5 font-mono text-[10px]">
                    {selectedMsg.guard_symbols!.map((sym) => (
                      <span key={sym} className="rounded bg-black/30 px-1.5 py-0.5">
                        {sym}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            )}

            {/* Conversation Thread Messages */}
            <div className="flex-1 space-y-4 overflow-y-auto p-5">
              <div>
                <h1 className="text-lg font-semibold text-zinc-100">{selectedMsg.subject}</h1>
                <div className="mt-1 font-mono text-[11px] text-zinc-500">
                  Thread {selectedMsg.thread_id} · {threadMessages.length}{" "}
                  {t("message(s)", "pesan")}
                </div>
              </div>

              {threadMessages.map((tm) => (
                <article
                  key={tm.id}
                  className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2 border-b border-zinc-800 pb-3">
                    <div>
                      <div className="font-semibold text-zinc-100">{tm.from}</div>
                      <div className="mt-0.5 font-mono text-[11px] text-zinc-400">
                        To: {(tm.to ?? []).join(", ")}
                        {tm.cc && tm.cc.length > 0 ? ` · CC: ${tm.cc.join(", ")}` : ""}
                      </div>
                    </div>
                    <div className="text-right font-mono text-[11px]">
                      <div className="text-zinc-400">{formatShortTime(tm.received_at)}</div>
                      <div className="mt-0.5 text-zinc-500 tabular-nums">
                        Guard: {tm.guard_verdict} · L3={tm.spam_score} · L4={tm.ai_phish_score}
                      </div>
                    </div>
                  </div>

                  {tm.attachments && tm.attachments.length > 0 && (
                    <div className="mt-3 flex flex-wrap gap-2">
                      {tm.attachments.map((att, idx) => (
                        <span
                          key={`${att.filename}-${idx}`}
                          className="rounded-md border border-zinc-700 bg-zinc-950 px-2.5 py-1 font-mono text-[11px] text-amber-300"
                        >
                          {att.filename} ({formatBytes(att.size_bytes)})
                        </span>
                      ))}
                    </div>
                  )}

                  {renderHtml && tm.html_body && !tm.hard_floor_locked ? (
                    <iframe
                      title={`Email ${tm.id}`}
                      sandbox=""
                      srcDoc={tm.html_body}
                      className="mt-3 h-56 w-full rounded-lg border border-zinc-800 bg-white"
                    />
                  ) : (
                    <div className="mt-3 whitespace-pre-wrap text-sm leading-relaxed text-zinc-200">
                      {tm.text_body || tm.snippet}
                    </div>
                  )}
                </article>
              ))}
            </div>

            {/* Inline Quick Reply Bar */}
            <form
              onSubmit={onSendQuickReply}
              className="border-t border-zinc-800 bg-zinc-900/40 p-4"
            >
              <textarea
                rows={2}
                value={replyText}
                onChange={(e) => setReplyText(e.target.value)}
                placeholder={t(
                  `Quick reply as ${selectedMailbox.mailbox.address}...`,
                  `Balas cepat sebagai ${selectedMailbox.mailbox.address}...`
                )}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 text-xs text-zinc-100 placeholder:text-zinc-500 focus:border-emerald-500 focus:outline-none"
              />
              <div className="mt-2 flex items-center justify-between text-[11px]">
                <span className="font-mono text-zinc-500">
                  {t(
                    "Sent via 4-Layer Guard + 2048-bit DKIM + Native Linux MTA",
                    "Dikirim via Guard 4-Lapis + DKIM 2048-bit + Native Linux MTA"
                  )}
                </span>
                <button
                  type="submit"
                  disabled={replyBusy || !replyText.trim()}
                  className="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-semibold text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
                >
                  {replyBusy ? t("Sending...", "Mengirim...") : t("Send Reply", "Kirim Balasan")}
                </button>
              </div>
            </form>
          </>
        )}
      </main>

      {/* Compose / Edit Draft Modal */}
      {composeOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4">
          <form
            onSubmit={onSendCompose}
            className="w-full max-w-xl rounded-2xl border border-zinc-800 bg-zinc-900 p-5 text-xs shadow-2xl"
          >
            <div className="mb-3 flex items-center justify-between border-b border-zinc-800 pb-3">
              <div>
                <h2 className="text-sm font-semibold text-zinc-100">
                  {composeDraftId ? t("Edit Draft", "Ubah Draf") : t("New Message", "Pesan Baru")}
                </h2>
                <div className="font-mono text-[11px] text-emerald-400">
                  From: {selectedMailbox.mailbox.display_name} &lt;{selectedMailbox.mailbox.address}&gt;
                </div>
              </div>
              <button
                type="button"
                onClick={() => setComposeOpen(false)}
                className="text-zinc-400 hover:text-zinc-100"
              >
                {t("Close", "Tutup")}
              </button>
            </div>

            <div className="space-y-2.5">
              <input
                value={composeTo}
                onChange={(e) => setComposeTo(e.target.value)}
                placeholder="To (comma-separated, e.g. founder@acme.co.id)"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={composeCc}
                onChange={(e) => setComposeCc(e.target.value)}
                placeholder="CC (optional)"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={composeSubject}
                onChange={(e) => setComposeSubject(e.target.value)}
                placeholder={t("Subject", "Subjek")}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
              />
              <textarea
                rows={7}
                value={composeBody}
                onChange={(e) => setComposeBody(e.target.value)}
                placeholder={t("Write your message...", "Tulis pesan Anda...")}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-zinc-100"
              />
            </div>

            <div className="mt-4 flex flex-wrap items-center justify-between gap-2">
              <button
                type="button"
                disabled={composeBusy}
                onClick={() => void onSaveDraft()}
                className="rounded-lg border border-zinc-700 px-3.5 py-2 text-zinc-200 hover:bg-zinc-800"
              >
                {t("Save Draft", "Simpan Draf")}
              </button>
              <button
                type="submit"
                disabled={composeBusy}
                className="rounded-lg bg-emerald-500 px-5 py-2 font-semibold text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {composeBusy ? t("Sending...", "Mengirim...") : t("Send via Guard & MTA", "Kirim via Guard & MTA")}
              </button>
            </div>
          </form>
        </div>
      )}

      {/* Simulate Inbound Email Modal */}
      {simOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4">
          <form
            onSubmit={onSimulateInbound}
            className="w-full max-w-lg rounded-2xl border border-zinc-800 bg-zinc-900 p-5 text-xs"
          >
            <div className="mb-3 flex items-center justify-between border-b border-zinc-800 pb-3">
              <h2 className="text-sm font-semibold text-zinc-100">
                {t("Simulate Inbound Email to Mailbox", "Simulasi Email Masuk ke Mailbox")}
              </h2>
              <button
                type="button"
                onClick={() => setSimOpen(false)}
                className="text-zinc-400 hover:text-zinc-100"
              >
                {t("Close", "Tutup")}
              </button>
            </div>

            <div className="mb-3 flex gap-2">
              <button
                type="button"
                onClick={() => {
                  setSimFrom("Nadia Partner <nadia@vendor.co.id>");
                  setSimSubject("Q4 Integration Review & API Keys");
                  setSimBody("Hi team, our webhook verification succeeded on staging.");
                  setSimAttachment("");
                }}
                className="rounded border border-emerald-500/40 bg-emerald-500/10 px-2.5 py-1 text-emerald-300"
              >
                {t("Preset: Clean Email", "Contoh: Email Bersih")}
              </button>
              <button
                type="button"
                onClick={() => {
                  setSimFrom("CS BCA <alert@bca-tarif-baru.xyz>");
                  setSimSubject("URGENT!!! Verifikasi Perubahan Tarif BCA");
                  setSimBody("Buka lampiran APK segera untuk membatalkan biaya bulanan.");
                  setSimAttachment("verifikasi_tarif.apk");
                }}
                className="rounded border border-rose-500/40 bg-rose-500/10 px-2.5 py-1 text-rose-300"
              >
                {t("Preset: ID Bank APK Phish", "Contoh: Phishing APK Bank")}
              </button>
            </div>

            <div className="space-y-2.5">
              <div className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-400">
                To: <span className="text-emerald-300">{selectedMailbox.mailbox.address}</span>
              </div>
              <input
                value={simFrom}
                onChange={(e) => setSimFrom(e.target.value)}
                placeholder="From"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={simSubject}
                onChange={(e) => setSimSubject(e.target.value)}
                placeholder="Subject"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
              />
              <textarea
                rows={4}
                value={simBody}
                onChange={(e) => setSimBody(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 text-zinc-100"
              />
              <input
                value={simAttachment}
                onChange={(e) => setSimAttachment(e.target.value)}
                placeholder="Optional attachment filename (e.g. verifikasi_tarif.apk)"
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </div>

            <div className="mt-4 flex justify-end gap-2">
              <button
                type="submit"
                className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
              >
                {t("Deliver via 4-Layer Guard", "Antar via Guard 4-Lapis")}
              </button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
