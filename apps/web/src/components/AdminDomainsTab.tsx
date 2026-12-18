"use client";

import { useCallback, useEffect, useState } from "react";
import {
  adminApproveDomain,
  adminListDomains,
  adminOverrideDNS,
  adminRejectDomain,
  adminSuspendDomain,
  StepUpMFARequiredError,
} from "@/lib/adminApi";
import { AdminDomainStats, SendingDomain } from "@/lib/api";

const STATUS_BADGES: Record<string, string> = {
  draft_dns_pending: "bg-zinc-800 text-zinc-300",
  dns_verified_pending_admin: "bg-amber-500/20 text-amber-300",
  approved_live: "bg-emerald-500/20 text-emerald-300",
  rejected: "bg-rose-500/20 text-rose-300",
  suspended: "bg-rose-600/30 text-rose-200",
};

export function AdminDomainsTab({
  token,
  onStepUpRequired,
  onNavRefresh,
}: {
  token: string;
  onStepUpRequired: () => void;
  onNavRefresh?: () => void;
}) {
  const [filter, setFilter] = useState("all");
  const [stats, setStats] = useState<AdminDomainStats | null>(null);
  const [items, setItems] = useState<SendingDomain[]>([]);
  const [poolByDom, setPoolByDom] = useState<Record<string, string>>({});
  const [noteByDom, setNoteByDom] = useState<Record<string, string>>({});
  const [promoteT1, setPromoteT1] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await adminListDomains(token, filter);
      setStats(res.stats);
      setItems(res.items ?? []);
      setErr(null);
    } catch (e) {
      if (e instanceof StepUpMFARequiredError) {
        onStepUpRequired();
        setErr(e.message);
        return;
      }
      setErr(e instanceof Error ? e.message : "Admin domain queue access failed (requires admin:domains scope)");
    }
  }, [token, filter, onStepUpRequired]);

  useEffect(() => {
    void load();
  }, [load]);

  async function runAction(id: string, fn: () => Promise<void>, successMsg: string) {
    setBusyId(id);
    setErr(null);
    setNotice(null);
    try {
      await fn();
      setNotice(successMsg);
      await load();
      onNavRefresh?.();
    } catch (ex) {
      if (ex instanceof StepUpMFARequiredError) {
        onStepUpRequired();
        setErr(ex.message);
      } else {
        setErr(ex instanceof Error ? ex.message : "Admin action failed");
      }
    } finally {
      setBusyId(null);
    }
  }

  return (
    <div className="space-y-5">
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

      {/* Admin KPI Cards */}
      {stats && (
        <div className="grid grid-cols-2 gap-3 font-mono text-xs sm:grid-cols-5">
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-3.5">
            <div className="text-zinc-500">Total Domains</div>
            <div className="mt-1 text-xl font-bold text-zinc-100">{stats.total}</div>
          </div>
          <div className="rounded-xl border border-amber-500/30 bg-amber-500/10 p-3.5">
            <div className="text-amber-300">Pending Review</div>
            <div className="mt-1 text-xl font-bold text-amber-200">{stats.dns_verified_pending_admin}</div>
          </div>
          <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-3.5">
            <div className="text-zinc-500">Waiting DNS</div>
            <div className="mt-1 text-xl font-bold text-zinc-200">{stats.draft_dns_pending}</div>
          </div>
          <div className="rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-3.5">
            <div className="text-emerald-300">Approved Live</div>
            <div className="mt-1 text-xl font-bold text-emerald-200">{stats.approved_live}</div>
          </div>
          <div className="rounded-xl border border-rose-500/30 bg-rose-500/10 p-3.5">
            <div className="text-rose-300">Rejected / Susp.</div>
            <div className="mt-1 text-xl font-bold text-rose-200">{stats.rejected + stats.suspended}</div>
          </div>
        </div>
      )}

      {/* Status Filter & Global Option */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap gap-2 text-xs">
          {[
            ["all", "All Domains"],
            ["dns_verified_pending_admin", "Pending Admin Review"],
            ["draft_dns_pending", "Waiting DNS"],
            ["approved_live", "Approved Live"],
            ["rejected", "Rejected"],
            ["suspended", "Suspended"],
          ].map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setFilter(key)}
              className={`rounded-md border px-2.5 py-1 ${
                filter === key
                  ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                  : "border-zinc-800 bg-zinc-900 text-zinc-400 hover:text-zinc-200"
              }`}
            >
              {label}
            </button>
          ))}
        </div>
        <label className="flex items-center gap-2 text-xs text-zinc-300">
          <input type="checkbox" checked={promoteT1} onChange={(e) => setPromoteT1(e.target.checked)} />
          Auto-promote T0 → T1 on Approve
        </label>
      </div>

      {/* Cross-Workspace Admin Domain Review List */}
      {items.length === 0 ? (
        <div className="rounded-xl border border-dashed border-zinc-800 p-8 text-center text-xs text-zinc-500">
          No customer domains match the selected filter.
        </div>
      ) : (
        <div className="space-y-4">
          {items.map((dom) => {
            const selectedPool =
              poolByDom[dom.id] ??
              (dom.stream_purpose === "broadcast" ? "pool_mkt_shared_warm" : "pool_tx_shared_warm");
            const noteVal = noteByDom[dom.id] ?? "";
            const isBusy = busyId === dom.id;

            return (
              <div key={dom.id} className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex flex-wrap items-center gap-2.5">
                      <span className="font-mono text-base font-semibold text-zinc-100">
                        {dom.domain_name}
                      </span>
                      <span
                        className={`rounded px-2 py-0.5 font-mono text-[11px] ${
                          STATUS_BADGES[dom.onboarding_status] ?? "bg-zinc-800 text-zinc-300"
                        }`}
                      >
                        {dom.onboarding_status}
                      </span>
                      <span className="rounded bg-zinc-800 px-2 py-0.5 font-mono text-[11px] text-zinc-400">
                        ws: {dom.workspace_id}
                      </span>
                      <span className="rounded bg-zinc-800 px-2 py-0.5 font-mono text-[11px] text-emerald-300">
                        {dom.stream_purpose}
                      </span>
                    </div>
                    {dom.use_case_notes && (
                      <p className="mt-1.5 text-xs text-zinc-300">Use Case: {dom.use_case_notes}</p>
                    )}
                    <div className="mt-1.5 flex flex-wrap gap-3 font-mono text-[11px] text-zinc-400">
                      <span>DNS Progress: {dom.checklist_progress_pct}%</span>
                      <span>Ownership: {dom.ownership_verified ? "OK" : "pending"}</span>
                      <span>DKIM: {dom.dkim_status}</span>
                      <span>SPF: {dom.spf_status}</span>
                      <span>DMARC: {dom.dmarc_status}</span>
                      <span>Pool: {dom.assigned_pool}</span>
                    </div>
                  </div>
                </div>

                {/* Admin Decision Bar */}
                <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-zinc-800 pt-3.5 text-xs">
                  <select
                    value={selectedPool}
                    onChange={(e) => setPoolByDom((prev) => ({ ...prev, [dom.id]: e.target.value }))}
                    className="rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-200"
                  >
                    <option value="pool_tx_shared_warm">pool_tx_shared_warm (KumoMTA TX)</option>
                    <option value="pool_mkt_shared_warm">pool_mkt_shared_warm (KumoMTA MKT)</option>
                    <option value="pool_probation_ses">pool_probation_ses (AWS SES)</option>
                    <option value={`pool_dedicated_${dom.workspace_id}`}>Dedicated IP Pool</option>
                  </select>
                  <input
                    value={noteVal}
                    onChange={(e) => setNoteByDom((prev) => ({ ...prev, [dom.id]: e.target.value }))}
                    placeholder="Admin review note / rejection or suspension reason..."
                    className="min-w-[220px] flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
                  />
                  {!dom.is_verified && (
                    <button
                      type="button"
                      disabled={isBusy}
                      onClick={() =>
                        runAction(
                          dom.id,
                          async () => {
                            await adminOverrideDNS(token, dom.id, noteVal || "Admin staging DNS override");
                          },
                          `DNS marked verified for ${dom.domain_name}`
                        )
                      }
                      className="rounded-lg border border-zinc-700 px-3 py-1.5 text-zinc-300 hover:bg-zinc-800"
                    >
                      Override DNS
                    </button>
                  )}
                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() =>
                      runAction(
                        dom.id,
                        async () => {
                          await adminApproveDomain(token, dom.id, {
                            assigned_pool: selectedPool,
                            review_notes: noteVal || "Approved by Trust & Safety",
                            promote_trust_to_t1: promoteT1,
                          });
                        },
                        `Approved ${dom.domain_name} on ${selectedPool}`
                      )
                    }
                    className="rounded-lg bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
                  >
                    Approve Live
                  </button>
                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() =>
                      runAction(
                        dom.id,
                        async () => {
                          await adminRejectDomain(
                            token,
                            dom.id,
                            noteVal || "Rejected: incomplete business verification or suspicious domain"
                          );
                        },
                        `Rejected ${dom.domain_name}`
                      )
                    }
                    className="rounded-lg border border-amber-500/40 bg-amber-500/15 px-3 py-1.5 text-amber-300 hover:bg-amber-500/25"
                  >
                    Reject
                  </button>
                  <button
                    type="button"
                    disabled={isBusy}
                    onClick={() =>
                      runAction(
                        dom.id,
                        async () => {
                          await adminSuspendDomain(
                            token,
                            dom.id,
                            noteVal || "Suspended by Admin Trust & Safety"
                          );
                        },
                        `Suspended ${dom.domain_name} (outbound sending blocked)`
                      )
                    }
                    className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-1.5 text-rose-300 hover:bg-rose-500/25"
                  >
                    Suspend
                  </button>
                </div>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
