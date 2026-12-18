"use client";

import Link from "next/link";
import React, { useState } from "react";
import { MailProvider, useMail } from "@/components/mail/MailContext";
import { IS_DEV_AUTH_ENABLED } from "@/lib/api";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";

function MailChrome({ children }: { children: React.ReactNode }) {
  const { t } = useI18n();
  const {
    apiKey,
    setApiKey,
    mailboxes,
    selectedMailbox,
    setSelectedMailboxId,
    refreshMailboxes,
  } = useMail();
  const [showImapModal, setShowImapModal] = useState(false);

  return (
    <div className="flex min-h-screen flex-col bg-zinc-950 text-zinc-100">
      {/* Persistent Webmail Top Bar */}
      <header className="sticky top-0 z-30 flex flex-wrap items-center justify-between gap-3 border-b border-zinc-800 bg-zinc-950/95 px-4 py-2.5 backdrop-blur">
        <div className="flex items-center gap-3">
          <Link href="/mail/inbox" className="flex items-center gap-2">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-xs font-bold text-emerald-400 ring-1 ring-emerald-500/30">
              SI
            </span>
            <span className="text-sm font-semibold tracking-tight text-zinc-100">
              Send-It Mail
            </span>
          </Link>

          {mailboxes.length > 0 && (
            <select
              aria-label={t("Active mailbox", "Mailbox aktif")}
              value={selectedMailbox?.mailbox.id ?? ""}
              onChange={(e) => setSelectedMailboxId(e.target.value)}
              className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 font-mono text-xs text-emerald-300 focus:border-emerald-500 focus:outline-none"
            >
              {mailboxes.map((item) => (
                <option key={item.mailbox.id} value={item.mailbox.id}>
                  {item.mailbox.address} ({item.counts.unread_inbox} unread)
                </option>
              ))}
            </select>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          {!IS_DEV_AUTH_ENABLED && !apiKey && (
            <input
              type="password"
              value={apiKey}
              onChange={(e) => setApiKey(e.target.value)}
              placeholder={t("Paste API key or sign in", "Tempel kunci API")}
              className="w-40 rounded-lg border border-zinc-700 bg-zinc-900 px-2.5 py-1 font-mono text-xs text-zinc-200"
            />
          )}
          {selectedMailbox && (
            <button
              type="button"
              onClick={() => setShowImapModal(true)}
              className="rounded-lg border border-zinc-800 bg-zinc-900 px-2.5 py-1.5 font-mono text-[11px] text-zinc-300 hover:border-zinc-600"
            >
              IMAP / SMTP
            </button>
          )}
          <button
            type="button"
            onClick={() => void refreshMailboxes()}
            className="rounded-lg border border-zinc-800 px-2.5 py-1.5 text-zinc-300 hover:bg-zinc-900"
          >
            {t("Sync", "Sinkron")}
          </button>
          <LanguageSwitcher compact />
          <Link
            href="/console/mailboxes"
            className="rounded-lg border border-zinc-800 px-2.5 py-1.5 text-zinc-300 hover:border-emerald-500/40 hover:text-emerald-300"
          >
            {t("Manage Mailboxes", "Kelola Mailbox")}
          </Link>
          <Link
            href="/console"
            className="hidden rounded-lg border border-zinc-800 px-2.5 py-1.5 text-zinc-400 hover:text-zinc-200 sm:inline-block"
          >
            {t("Console", "Konsol")}
          </Link>
        </div>
      </header>

      <div className="flex min-h-0 flex-1 flex-col">{children}</div>

      {/* IMAP / POP3 / SMTP Client Connection Modal */}
      {showImapModal && selectedMailbox && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4">
          <div className="w-full max-w-md rounded-2xl border border-zinc-800 bg-zinc-900 p-5 text-xs">
            <div className="flex items-center justify-between border-b border-zinc-800 pb-3">
              <h2 className="text-sm font-semibold text-zinc-100">
                {t("Desktop & Mobile Mail Client Setup", "Pengaturan Aplikasi Email Desktop & Seluler")}
              </h2>
              <button
                type="button"
                onClick={() => setShowImapModal(false)}
                className="text-zinc-400 hover:text-zinc-100"
              >
                {t("Close", "Tutup")}
              </button>
            </div>
            <dl className="mt-4 space-y-2.5 font-mono">
              <div className="flex justify-between rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                <dt className="text-zinc-500">Username</dt>
                <dd className="text-emerald-300">{selectedMailbox.client_settings.username}</dd>
              </div>
              <div className="flex justify-between rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                <dt className="text-zinc-500">IMAP (SSL/TLS)</dt>
                <dd className="text-zinc-200">
                  {selectedMailbox.client_settings.imap_host}:
                  {selectedMailbox.client_settings.imap_port}
                </dd>
              </div>
              <div className="flex justify-between rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                <dt className="text-zinc-500">POP3 (SSL/TLS)</dt>
                <dd className="text-zinc-200">
                  {selectedMailbox.client_settings.pop3_host}:
                  {selectedMailbox.client_settings.pop3_port}
                </dd>
              </div>
              <div className="flex justify-between rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                <dt className="text-zinc-500">SMTP (STARTTLS / SMTPS)</dt>
                <dd className="text-zinc-200">
                  {selectedMailbox.client_settings.smtp_host}:
                  {selectedMailbox.client_settings.smtp_port} /{" "}
                  {selectedMailbox.client_settings.smtps_port}
                </dd>
              </div>
              <div className="flex justify-between rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                <dt className="text-zinc-500">Linux Maildir++</dt>
                <dd className="truncate pl-4 text-zinc-400">
                  {selectedMailbox.client_settings.maildir_path}
                </dd>
              </div>
            </dl>
            <p className="mt-3 text-[11px] text-zinc-400">
              {t(
                "Need a fresh app password for Apple Mail, Thunderbird, or Outlook? Rotate credentials in Manage Mailboxes.",
                "Perlu kata sandi aplikasi baru untuk Apple Mail, Thunderbird, atau Outlook? Rotasi sandi di Kelola Mailbox."
              )}
            </p>
          </div>
        </div>
      )}
    </div>
  );
}

export default function MailLayout({ children }: { children: React.ReactNode }) {
  return (
    <MailProvider>
      <MailChrome>{children}</MailChrome>
    </MailProvider>
  );
}
