"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { useI18n } from "@/lib/i18n";
import {
  createMailbox,
  createMailboxAlias,
  deleteMailbox,
  deleteMailboxAlias,
  EnrichedMailbox,
  fetchMailboxLinuxConfig,
  HostedMailbox,
  listMailboxes,
  MailboxAlias,
  MailboxClientSettings,
  MailboxLinuxConfig,
  rotateMailboxPassword,
  updateMailbox,
} from "@/lib/mailboxApi";

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(2)} GB`;
}

export function MailboxesTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [items, setItems] = useState<EnrichedMailbox[]>([]);
  const [aliases, setAliases] = useState<MailboxAlias[]>([]);
  const [totalUsed, setTotalUsed] = useState(0);
  const [totalQuotaMB, setTotalQuotaMB] = useState(0);
  const [linuxCfg, setLinuxCfg] = useState<MailboxLinuxConfig | null>(null);
  const [showLinuxPanel, setShowLinuxPanel] = useState(false);

  // Create mailbox form
  const [localPart, setLocalPart] = useState("");
  const [domain, setDomain] = useState("acme.co.id");
  const [displayName, setDisplayName] = useState("");
  const [quotaMB, setQuotaMB] = useState(5120);
  const [isCatchAll, setIsCatchAll] = useState(false);

  // One-time credential banner
  const [revealedCred, setRevealedCred] = useState<{
    address: string;
    password: string;
    settings: MailboxClientSettings;
  } | null>(null);

  // Inline settings editor
  const [editing, setEditing] = useState<HostedMailbox | null>(null);
  const [editDisplay, setEditDisplay] = useState("");
  const [editQuota, setEditQuota] = useState(5120);
  const [editCatchAll, setEditCatchAll] = useState(false);
  const [editAutoReply, setEditAutoReply] = useState(false);
  const [editAutoSubj, setEditAutoSubj] = useState("");
  const [editAutoBody, setEditAutoBody] = useState("");
  const [editSig, setEditSig] = useState("");

  // Alias form
  const [aliasSource, setAliasSource] = useState("");
  const [aliasTargetId, setAliasTargetId] = useState("");

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!apiKey.trim()) return;
    setErr(null);
    try {
      const res = await listMailboxes(apiKey);
      setItems(res.items ?? []);
      setAliases(res.aliases ?? []);
      setTotalUsed(res.total_used_bytes ?? 0);
      setTotalQuotaMB(res.total_quota_mb ?? 0);
      if (!aliasTargetId && (res.items ?? []).length > 0) {
        setAliasTargetId(res.items[0].mailbox.id);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load hosted mailboxes");
    }
  }, [apiKey, aliasTargetId]);

  useEffect(() => {
    void load();
  }, [load]);

  function openEditor(mb: HostedMailbox) {
    setEditing(mb);
    setEditDisplay(mb.display_name);
    setEditQuota(mb.quota_mb);
    setEditCatchAll(mb.is_catch_all);
    setEditAutoReply(mb.auto_reply_enabled);
    setEditAutoSubj(mb.auto_reply_subject ?? "");
    setEditAutoBody(mb.auto_reply_body ?? "");
    setEditSig(mb.signature_html ?? "");
  }

  async function onCreateMailbox(e: React.FormEvent) {
    e.preventDefault();
    if (!localPart.trim() || !domain.trim()) return;
    setBusy(true);
    setErr(null);
    setNotice(null);
    try {
      const res = await createMailbox(apiKey, {
        local_part: localPart.trim(),
        domain: domain.trim(),
        display_name: displayName.trim() || localPart.trim(),
        quota_mb: Number(quotaMB) || 5120,
        is_catch_all: isCatchAll,
      });
      setRevealedCred({
        address: res.mailbox.address,
        password: res.app_password,
        settings: res.client_settings,
      });
      setLocalPart("");
      setDisplayName("");
      setIsCatchAll(false);
      setNotice(
        t(
          `Provisioned mailbox ${res.mailbox.address}. Copy the one-time IMAP/SMTP app password below.`,
          `Mailbox ${res.mailbox.address} berhasil dibuat. Salin kata sandi aplikasi IMAP/SMTP di bawah.`
        )
      );
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to create mailbox");
    } finally {
      setBusy(false);
    }
  }

  async function onSaveEdit(e: React.FormEvent) {
    e.preventDefault();
    if (!editing) return;
    setBusy(true);
    setErr(null);
    try {
      await updateMailbox(apiKey, editing.id, {
        display_name: editDisplay,
        quota_mb: Number(editQuota),
        is_catch_all: editCatchAll,
        auto_reply_enabled: editAutoReply,
        auto_reply_subject: editAutoSubj,
        auto_reply_body: editAutoBody,
        signature_html: editSig,
      });
      setNotice(t(`Updated settings for ${editing.address}.`, `Pengaturan ${editing.address} diperbarui.`));
      setEditing(null);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to update mailbox");
    } finally {
      setBusy(false);
    }
  }

  async function onCreateAlias(e: React.FormEvent) {
    e.preventDefault();
    if (!aliasSource.trim() || !aliasTargetId) return;
    setBusy(true);
    setErr(null);
    try {
      const al = await createMailboxAlias(apiKey, {
        source_address: aliasSource.trim(),
        target_mailbox_id: aliasTargetId,
      });
      setAliasSource("");
      setNotice(t(`Alias ${al.source_address} → ${al.target_address} created.`, `Alias ${al.source_address} → ${al.target_address} dibuat.`));
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to create alias");
    } finally {
      setBusy(false);
    }
  }

  async function onLoadLinuxConfig() {
    setErr(null);
    try {
      const cfg = await fetchMailboxLinuxConfig(apiKey);
      setLinuxCfg(cfg);
      setShowLinuxPanel(true);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to export Native Linux config");
    }
  }

  return (
    <div className="space-y-6">
      {/* Top Action Strip & KPIs */}
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
        <div className="grid grid-cols-3 gap-6 font-mono text-xs tabular-nums">
          <div>
            <div className="text-zinc-500">{t("Hosted Mailboxes", "Mailbox Aktif")}</div>
            <div className="mt-0.5 text-lg font-bold text-zinc-100">{items.length}</div>
          </div>
          <div>
            <div className="text-zinc-500">{t("Aliases", "Alias Email")}</div>
            <div className="mt-0.5 text-lg font-bold text-zinc-100">{aliases.length}</div>
          </div>
          <div>
            <div className="text-zinc-500">{t("Storage Used", "Penyimpanan")}</div>
            <div className="mt-0.5 text-lg font-bold text-emerald-300">
              {formatBytes(totalUsed)}{" "}
              <span className="text-xs font-normal text-zinc-500">
                / {(totalQuotaMB / 1024).toFixed(1)} GB
              </span>
            </div>
          </div>
        </div>

        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => void onLoadLinuxConfig()}
            className="rounded-lg border border-zinc-700 bg-zinc-950 px-3.5 py-2 text-xs text-zinc-200 hover:border-zinc-500"
          >
            {t("Native Linux Dovecot / Postfix Maps", "Ekspor Peta Dovecot / Postfix Linux")}
          </button>
          <Link
            href="/mail/inbox"
            className="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            {t("Open Full-Screen Webmail →", "Buka Webmail Layar Penuh →")}
          </Link>
        </div>
      </div>

      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}
      {notice && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">
          {notice}
        </div>
      )}

      {/* One-Time App Password & Client Setup Card */}
      {revealedCred && (
        <section className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-4 text-xs">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h3 className="font-semibold text-amber-200">
              {t(
                `One-Time IMAP / POP3 / SMTP Credentials for ${revealedCred.address}`,
                `Kredensial Sekali-Lihat IMAP / POP3 / SMTP untuk ${revealedCred.address}`
              )}
            </h3>
            <button
              type="button"
              onClick={() => setRevealedCred(null)}
              className="text-zinc-400 hover:text-zinc-100"
            >
              {t("Dismiss", "Tutup")}
            </button>
          </div>
          <div className="mt-3 grid grid-cols-1 gap-3 font-mono sm:grid-cols-2 lg:grid-cols-4">
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
              <div className="text-[10px] text-zinc-500">App Password (shown once)</div>
              <div className="mt-1 select-all font-bold text-amber-300">{revealedCred.password}</div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
              <div className="text-[10px] text-zinc-500">IMAP (SSL/TLS)</div>
              <div className="mt-1 text-zinc-200">
                {revealedCred.settings.imap_host}:{revealedCred.settings.imap_port}
              </div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
              <div className="text-[10px] text-zinc-500">SMTP (STARTTLS / SMTPS)</div>
              <div className="mt-1 text-zinc-200">
                {revealedCred.settings.smtp_host}:{revealedCred.settings.smtp_port} /{" "}
                {revealedCred.settings.smtps_port}
              </div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
              <div className="text-[10px] text-zinc-500">Linux Maildir++ Path</div>
              <div className="mt-1 truncate text-emerald-300">{revealedCred.settings.maildir_path}</div>
            </div>
          </div>
        </section>
      )}

      {/* Provision New Mailbox & Aliases Grid */}
      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-7">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            {t("Provision Custom-Domain Mailbox", "Buat Mailbox Domain Khusus")}
          </h3>
          <form onSubmit={onCreateMailbox} className="grid grid-cols-1 gap-3 text-xs sm:grid-cols-2">
            <label className="block text-zinc-400">
              {t("Local Part", "Nama Alamat")}
              <input
                value={localPart}
                onChange={(e) => setLocalPart(e.target.value)}
                placeholder="billing"
                required
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </label>
            <label className="block text-zinc-400">
              {t("Domain", "Domain")}
              <input
                value={domain}
                onChange={(e) => setDomain(e.target.value)}
                placeholder="acme.co.id"
                required
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </label>
            <label className="block text-zinc-400">
              {t("Display Name", "Nama Tampilan")}
              <input
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="Acme Billing Desk"
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
              />
            </label>
            <label className="block text-zinc-400">
              {t("Storage Quota (MB)", "Kuota Penyimpanan (MB)")}
              <input
                type="number"
                min={100}
                max={102400}
                value={quotaMB}
                onChange={(e) => setQuotaMB(Number(e.target.value))}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </label>
            <div className="flex items-center justify-between sm:col-span-2">
              <label className="flex items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={isCatchAll}
                  onChange={(e) => setIsCatchAll(e.target.checked)}
                />
                {t("Set as domain catch-all mailbox", "Jadikan mailbox catch-all domain")}
              </label>
              <button
                type="submit"
                disabled={busy}
                className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {t("Create Mailbox", "Buat Mailbox")}
              </button>
            </div>
          </form>
        </section>

        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            {t(`Email Aliases (${aliases.length})`, `Alias Email (${aliases.length})`)}
          </h3>
          <form onSubmit={onCreateAlias} className="space-y-2.5 text-xs">
            <input
              value={aliasSource}
              onChange={(e) => setAliasSource(e.target.value)}
              placeholder="hello@acme.co.id"
              required
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <div className="flex gap-2">
              <select
                value={aliasTargetId}
                onChange={(e) => setAliasTargetId(e.target.value)}
                className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-2 font-mono text-zinc-100"
              >
                {items.map((it) => (
                  <option key={it.mailbox.id} value={it.mailbox.id}>
                    → {it.mailbox.address}
                  </option>
                ))}
              </select>
              <button
                type="submit"
                disabled={busy || items.length === 0}
                className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-2 font-medium text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-50"
              >
                {t("Add Alias", "Tambah")}
              </button>
            </div>
          </form>

          <div className="mt-4 max-h-36 space-y-1.5 overflow-y-auto font-mono text-[11px]">
            {aliases.length === 0 ? (
              <div className="text-zinc-500">
                {t("No aliases configured yet.", "Belum ada alias dikonfigurasi.")}
              </div>
            ) : (
              aliases.map((al) => (
                <div
                  key={al.id}
                  className="flex items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2"
                >
                  <span className="truncate text-zinc-200">
                    {al.source_address} <span className="text-zinc-500">→</span>{" "}
                    <span className="text-emerald-300">{al.target_address}</span>
                  </span>
                  <button
                    type="button"
                    onClick={async () => {
                      await deleteMailboxAlias(apiKey, al.id);
                      await load();
                    }}
                    className="text-rose-400 hover:underline"
                  >
                    {t("Delete", "Hapus")}
                  </button>
                </div>
              ))
            )}
          </div>
        </section>
      </div>

      {/* Hosted Mailbox Inventory */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-4 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          {t("Workspace Mailboxes & IMAP/SMTP Access", "Daftar Mailbox & Akses IMAP/SMTP")}
        </h3>

        <div className="space-y-3">
          {items.length === 0 ? (
            <div className="rounded-lg border border-dashed border-zinc-800 p-6 text-center text-xs text-zinc-500">
              {t(
                "No hosted mailboxes provisioned yet. Create your first address above.",
                "Belum ada mailbox dibuat. Buat alamat email pertama Anda di atas."
              )}
            </div>
          ) : (
            items.map(({ mailbox: mb, counts, client_settings: cs }) => {
              const quotaBytes = mb.quota_mb * 1024 * 1024;
              const pct = quotaBytes > 0 ? Math.min(100, (mb.used_bytes / quotaBytes) * 100) : 0;
              return (
                <div
                  key={mb.id}
                  className="rounded-xl border border-zinc-800 bg-zinc-950 p-4 text-xs"
                >
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-sm font-semibold text-zinc-100">
                          {mb.address}
                        </span>
                        <span
                          className={`rounded px-2 py-0.5 font-mono text-[10px] uppercase ${
                            mb.status === "active"
                              ? "bg-emerald-500/15 text-emerald-300"
                              : "bg-rose-500/15 text-rose-300"
                          }`}
                        >
                          {mb.status}
                        </span>
                        {mb.is_catch_all && (
                          <span className="rounded bg-sky-500/15 px-2 py-0.5 font-mono text-[10px] text-sky-300">
                            catch-all
                          </span>
                        )}
                        {mb.auto_reply_enabled && (
                          <span className="rounded bg-amber-500/15 px-2 py-0.5 font-mono text-[10px] text-amber-300">
                            auto-reply
                          </span>
                        )}
                      </div>
                      <div className="mt-1 text-zinc-400">
                        {mb.display_name} ·{" "}
                        <span className="font-mono text-zinc-500">
                          IMAP {cs.imap_host}:{cs.imap_port} · SMTP {cs.smtp_host}:{cs.smtp_port}
                        </span>
                      </div>
                      <div className="mt-1.5 flex flex-wrap gap-3 font-mono text-[11px] text-zinc-400 tabular-nums">
                        <span>
                          Inbox: <strong className="text-zinc-200">{counts.inbox}</strong> (
                          {counts.unread_inbox} unread)
                        </span>
                        <span>Sent: {counts.sent}</span>
                        <span>
                          Guard Spam: <strong className="text-amber-300">{counts.spam}</strong>
                        </span>
                        <span>
                          Storage: {formatBytes(mb.used_bytes)} / {mb.quota_mb} MB ({pct.toFixed(2)}%)
                        </span>
                      </div>
                    </div>

                    <div className="flex flex-wrap gap-1.5 font-mono text-[11px]">
                      <Link
                        href={`/mail/inbox?mailbox=${encodeURIComponent(mb.id)}`}
                        className="rounded border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1 text-emerald-300 hover:bg-emerald-500/25"
                      >
                        {t("Webmail →", "Webmail →")}
                      </Link>
                      <button
                        type="button"
                        onClick={() => openEditor(mb)}
                        className="rounded border border-zinc-700 px-2.5 py-1 text-zinc-200 hover:bg-zinc-800"
                      >
                        {t("Settings", "Pengaturan")}
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          setErr(null);
                          try {
                            const r = await rotateMailboxPassword(apiKey, mb.id);
                            setRevealedCred({
                              address: r.mailbox.address,
                              password: r.app_password,
                              settings: r.client_settings,
                            });
                            setNotice(`Rotated IMAP/SMTP app password for ${mb.address}.`);
                          } catch (ex) {
                            setErr(ex instanceof Error ? ex.message : "Rotate password failed");
                          }
                        }}
                        className="rounded border border-amber-500/40 px-2.5 py-1 text-amber-300 hover:bg-amber-500/10"
                      >
                        {t("Rotate Password", "Rotasi Sandi")}
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          await deleteMailbox(apiKey, mb.id);
                          await load();
                        }}
                        className="rounded border border-rose-500/40 px-2.5 py-1 text-rose-300 hover:bg-rose-500/10"
                      >
                        {t("Delete", "Hapus")}
                      </button>
                    </div>
                  </div>
                </div>
              );
            })
          )}
        </div>
      </section>

      {/* Inline Settings Editor */}
      {editing && (
        <section className="rounded-xl border border-emerald-500/40 bg-zinc-900/80 p-5 text-xs">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="font-semibold text-emerald-300">
              {t(`Mailbox Settings: ${editing.address}`, `Pengaturan Mailbox: ${editing.address}`)}
            </h3>
            <button
              type="button"
              onClick={() => setEditing(null)}
              className="text-zinc-400 hover:text-zinc-100"
            >
              {t("Cancel", "Batal")}
            </button>
          </div>
          <form onSubmit={onSaveEdit} className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <label className="text-zinc-400">
              {t("Display Name", "Nama Tampilan")}
              <input
                value={editDisplay}
                onChange={(e) => setEditDisplay(e.target.value)}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
              />
            </label>
            <label className="text-zinc-400">
              {t("Quota (MB)", "Kuota (MB)")}
              <input
                type="number"
                value={editQuota}
                onChange={(e) => setEditQuota(Number(e.target.value))}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </label>
            <label className="text-zinc-400 sm:col-span-2">
              {t("HTML Signature", "Tanda Tangan HTML")}
              <textarea
                rows={2}
                value={editSig}
                onChange={(e) => setEditSig(e.target.value)}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2 font-mono text-zinc-100"
              />
            </label>
            <div className="flex flex-wrap gap-4 sm:col-span-2">
              <label className="flex items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={editCatchAll}
                  onChange={(e) => setEditCatchAll(e.target.checked)}
                />
                {t("Domain Catch-All", "Catch-All Domain")}
              </label>
              <label className="flex items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={editAutoReply}
                  onChange={(e) => setEditAutoReply(e.target.checked)}
                />
                {t("Enable Vacation Auto-Reply", "Aktifkan Balasan Otomatis")}
              </label>
            </div>
            {editAutoReply && (
              <>
                <input
                  value={editAutoSubj}
                  onChange={(e) => setEditAutoSubj(e.target.value)}
                  placeholder="Out of office subject"
                  className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 sm:col-span-2"
                />
                <textarea
                  rows={2}
                  value={editAutoBody}
                  onChange={(e) => setEditAutoBody(e.target.value)}
                  placeholder="Auto-reply message body"
                  className="rounded-lg border border-zinc-800 bg-zinc-950 p-2 text-zinc-100 sm:col-span-2"
                />
              </>
            )}
            <div className="flex justify-end sm:col-span-2">
              <button
                type="submit"
                disabled={busy}
                className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
              >
                {t("Save Changes", "Simpan Perubahan")}
              </button>
            </div>
          </form>
        </section>
      )}

      {/* Native Linux Dovecot / Postfix Export Panel */}
      {showLinuxPanel && linuxCfg && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="font-semibold uppercase tracking-wider text-zinc-300">
              {t("Native Linux Dovecot & Postfix Virtual Mailbox Maps", "Peta Virtual Mailbox Dovecot & Postfix Linux")}
            </h3>
            <button
              type="button"
              onClick={() => setShowLinuxPanel(false)}
              className="text-zinc-400 hover:text-zinc-100"
            >
              {t("Close", "Tutup")}
            </button>
          </div>
          <div className="mb-3 flex flex-wrap gap-4 font-mono text-[11px] text-zinc-400">
            <span>IMAP: {linuxCfg.imap_endpoint}</span>
            <span>SMTP: {linuxCfg.smtp_endpoint}</span>
            <span>
              Maildir++ Sync:{" "}
              <strong className={linuxCfg.maildir_enabled ? "text-emerald-400" : "text-amber-300"}>
                {linuxCfg.maildir_enabled ? `ACTIVE (${linuxCfg.maildir_root})` : "DB/Snapshot Only (set SENDIT_MAILDIR_ROOT)"}
              </strong>
            </span>
          </div>
          <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
            <div>
              <div className="mb-1 font-mono text-[11px] text-zinc-400">
                /etc/dovecot/sendit-users
              </div>
              <pre className="max-h-48 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] text-emerald-300">
                {linuxCfg.dovecot_users_file || "# No active mailboxes"}
              </pre>
            </div>
            <div>
              <div className="mb-1 font-mono text-[11px] text-zinc-400">
                /etc/postfix/sendit_vmailbox &amp; sendit_valias
              </div>
              <pre className="max-h-48 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] text-sky-300">
                {`# sendit_vmailbox\n${linuxCfg.postfix_vmailbox_map || "# none"}\n\n# sendit_valias\n${linuxCfg.postfix_valias_map || "# none"}`}
              </pre>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
