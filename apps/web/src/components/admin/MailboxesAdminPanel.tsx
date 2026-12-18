"use client";

import { useCallback, useEffect, useState } from "react";
import { useI18n } from "@/lib/i18n";
import {
  AdminMailboxSummary,
  adminUpdateMailbox,
  fetchAdminMailboxes,
  HostedMailbox,
} from "@/lib/mailboxApi";

function formatBytes(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function MailboxesAdminPanel({
  token,
  canManage,
  onRequireStepUp,
}: {
  token: string;
  canManage: boolean;
  onRequireStepUp: () => void;
}) {
  const { t } = useI18n();
  const [summary, setSummary] = useState<AdminMailboxSummary | null>(null);
  const [items, setItems] = useState<HostedMailbox[]>([]);
  const [search, setSearch] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchAdminMailboxes(token);
      setSummary(res.summary);
      setItems(res.items ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load hosted mailboxes");
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onToggleStatus(mb: HostedMailbox) {
    setErr(null);
    setNotice(null);
    const nextStatus = mb.status === "active" ? "suspended" : "active";
    try {
      await adminUpdateMailbox(token, mb.id, { status: nextStatus });
      setNotice(`Updated ${mb.address} status to ${nextStatus}.`);
      await load();
    } catch (ex) {
      const msg = ex instanceof Error ? ex.message : "Update failed";
      if (msg.toLowerCase().includes("step-up") || msg.toLowerCase().includes("step_up")) {
        onRequireStepUp();
      }
      setErr(msg);
    }
  }

  async function onBumpQuota(mb: HostedMailbox) {
    setErr(null);
    setNotice(null);
    const nextQuota = mb.quota_mb + 5120;
    try {
      await adminUpdateMailbox(token, mb.id, { quota_mb: nextQuota });
      setNotice(`Expanded ${mb.address} quota to ${nextQuota} MB.`);
      await load();
    } catch (ex) {
      const msg = ex instanceof Error ? ex.message : "Quota update failed";
      if (msg.toLowerCase().includes("step-up") || msg.toLowerCase().includes("step_up")) {
        onRequireStepUp();
      }
      setErr(msg);
    }
  }

  const filtered = items.filter((mb) => {
    const q = search.trim().toLowerCase();
    if (!q) return true;
    return (
      mb.address.toLowerCase().includes(q) ||
      mb.workspace_id.toLowerCase().includes(q) ||
      mb.domain.toLowerCase().includes(q)
    );
  });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">
            {t("Hosted Mailboxes & Native Linux Maildir Oversight", "Pengawasan Mailbox & Maildir Linux")}
          </h2>
          <p className="text-xs text-zinc-400">
            {t(
              "Inspect tenant custom-domain mailboxes, storage utilization, inbound Guard spam interception, and enforce Step-Up MFA suspensions.",
              "Tinjau mailbox domain khusus tenant, pemakaian kuota, intersepsi spam Guard, serta suspensi berproteksi Step-Up MFA."
            )}
          </p>
        </div>
        <button
          type="button"
          onClick={() => void load()}
          className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
        >
          {t("Refresh", "Muat Ulang")}
        </button>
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

      {summary && (
        <div className="grid grid-cols-2 gap-3 font-mono text-xs tabular-nums sm:grid-cols-5">
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
            <div className="text-zinc-500">Total Mailboxes</div>
            <div className="mt-1 text-xl font-bold text-zinc-100">{summary.total_mailboxes}</div>
          </div>
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
            <div className="text-zinc-500">Active / Suspended</div>
            <div className="mt-1 text-xl font-bold text-emerald-300">
              {summary.active_mailboxes} /{" "}
              <span className="text-rose-300">{summary.suspended_mailboxes}</span>
            </div>
          </div>
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
            <div className="text-zinc-500">Messages Stored</div>
            <div className="mt-1 text-xl font-bold text-zinc-100">{summary.total_messages}</div>
          </div>
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
            <div className="text-zinc-500">Guard Spam Caught</div>
            <div className="mt-1 text-xl font-bold text-amber-300">{summary.spam_intercepted}</div>
          </div>
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
            <div className="text-zinc-500">Total Storage</div>
            <div className="mt-1 text-xl font-bold text-sky-300">
              {formatBytes(summary.total_used_bytes)}
            </div>
          </div>
        </div>
      )}

      <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
          <input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t("Filter by address, domain, or workspace...", "Saring alamat, domain, atau workspace...")}
            className="w-full max-w-sm rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-xs text-zinc-100"
          />
          <span className="font-mono text-[11px] text-zinc-500">
            {filtered.length} mailbox(es)
          </span>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left font-mono text-xs tabular-nums">
            <thead className="border-b border-zinc-800 text-zinc-500">
              <tr>
                <th className="py-2 pr-4">Address</th>
                <th className="py-2 pr-4">Workspace</th>
                <th className="py-2 pr-4">Status</th>
                <th className="py-2 pr-4">Storage / Quota</th>
                <th className="py-2 pr-4">Maildir Path</th>
                {canManage && <th className="py-2 text-right">Actions (Step-Up MFA)</th>}
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-800/70">
              {filtered.map((mb) => (
                <tr key={mb.id}>
                  <td className="py-3 pr-4 font-semibold text-zinc-100">
                    {mb.address}
                    {mb.is_catch_all && (
                      <span className="ml-2 rounded bg-sky-500/15 px-1.5 py-0.5 text-[10px] text-sky-300">
                        catch-all
                      </span>
                    )}
                  </td>
                  <td className="py-3 pr-4 text-zinc-400">{mb.workspace_id}</td>
                  <td className="py-3 pr-4">
                    <span
                      className={`rounded px-2 py-0.5 text-[10px] uppercase ${
                        mb.status === "active"
                          ? "bg-emerald-500/15 text-emerald-300"
                          : "bg-rose-500/15 text-rose-300"
                      }`}
                    >
                      {mb.status}
                    </span>
                  </td>
                  <td className="py-3 pr-4 text-zinc-300">
                    {formatBytes(mb.used_bytes)} / {mb.quota_mb} MB
                  </td>
                  <td className="py-3 pr-4 text-zinc-500">{mb.maildir_path}</td>
                  {canManage && (
                    <td className="py-3 text-right">
                      <div className="inline-flex gap-1.5">
                        <button
                          type="button"
                          onClick={() => void onBumpQuota(mb)}
                          className="rounded border border-sky-500/40 px-2 py-1 text-[11px] text-sky-300 hover:bg-sky-500/10"
                        >
                          +5 GB
                        </button>
                        <button
                          type="button"
                          onClick={() => void onToggleStatus(mb)}
                          className={`rounded border px-2 py-1 text-[11px] ${
                            mb.status === "active"
                              ? "border-rose-500/40 text-rose-300 hover:bg-rose-500/10"
                              : "border-emerald-500/40 text-emerald-300 hover:bg-emerald-500/10"
                          }`}
                        >
                          {mb.status === "active" ? "Suspend" : "Reactivate"}
                        </button>
                      </div>
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
