"use client";

import { useCallback, useEffect, useState } from "react";
import {
  adminAdjudicateQuarantine,
  adminBlockQuarantine,
  adminFreezeWorkspace,
  adminReleaseQuarantine,
  adminUnfreezeWorkspace,
  AdminQuarantineItem,
  AdminSuppressionEntry,
  AdminTrustProfile,
  AIAdjudicationVerdict,
  fetchAdminAbuseOverview,
  StepUpMFARequiredError,
} from "@/lib/adminApi";

export function AbuseDeskPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [statusFilter, setStatusFilter] = useState("pending_review");
  const [items, setItems] = useState<AdminQuarantineItem[]>([]);
  const [trustProfiles, setTrustProfiles] = useState<AdminTrustProfile[]>([]);
  const [suppressions, setSuppressions] = useState<AdminSuppressionEntry[]>([]);
  const [stats, setStats] = useState({ pending: 0, total: 0, frozen: 0 });
  const [selected, setSelected] = useState<AdminQuarantineItem | null>(null);
  const [verdictMap, setVerdictMap] = useState<Record<string, AIAdjudicationVerdict>>({});
  const [freezeTarget, setFreezeTarget] = useState("ws_dev_default");
  const [freezeReason, setFreezeReason] = useState("Elevated spam complaints / phishing triage");
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchAdminAbuseOverview(token, statusFilter);
      setItems(res.quarantine_items ?? []);
      setTrustProfiles(res.trust_profiles ?? []);
      setSuppressions(res.suppressions ?? []);
      setStats({
        pending: res.pending_count ?? 0,
        total: res.total_quarantine ?? 0,
        frozen: res.frozen_workspaces ?? 0,
      });
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Abuse Desk");
    }
  }, [token, statusFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Abuse Desk action failed");
  }

  async function onAdjudicate(id: string) {
    setErr(null);
    setNotice(null);
    try {
      const verdict = await adminAdjudicateQuarantine(token, id);
      setVerdictMap((prev) => ({ ...prev, [id]: verdict }));
      setNotice(`AI Adjudicator verdict for ${id}: ${verdict.recommendation.toUpperCase()} (${verdict.provider}).`);
    } catch (e) {
      handleErr(e);
    }
  }

  async function onResolve(id: string, action: "release" | "block") {
    setErr(null);
    setNotice(null);
    try {
      if (action === "release") {
        await adminReleaseQuarantine(token, id);
        setNotice(`Quarantine ${id} released to Native Linux MTA.`);
      } else {
        await adminBlockQuarantine(token, id);
        setNotice(`Quarantine ${id} permanently blocked and audited.`);
      }
      setSelected(null);
      await load();
      onNavRefresh();
    } catch (e) {
      handleErr(e);
    }
  }

  async function onFreezeToggle(wsID: string, freeze: boolean) {
    setErr(null);
    setNotice(null);
    try {
      if (freeze) {
        await adminFreezeWorkspace(token, wsID, freezeReason);
        setNotice(`Workspace ${wsID} emergency-frozen by Trust & Safety.`);
      } else {
        await adminUnfreezeWorkspace(token, wsID, "Cleared after root-cause review");
        setNotice(`Workspace ${wsID} unfrozen and restored.`);
      }
      await load();
    } catch (e) {
      handleErr(e);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Abuse Desk, Quarantine &amp; AI Adjudicator</h2>
          <p className="text-xs text-zinc-400">
            Cross-tenant 4-Layer Guard quarantine forensics (zero-script sandboxed preview), bilingual ID/EN AI triage, and workspace circuit breakers.
          </p>
        </div>
        <button
          type="button"
          onClick={() => void load()}
          className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
        >
          Refresh Queue
        </button>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      <div className="grid grid-cols-3 gap-3 font-mono text-xs">
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Pending Review</div>
          <div className="mt-1 text-2xl font-bold text-amber-300">{stats.pending}</div>
        </div>
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Total Quarantined</div>
          <div className="mt-1 text-2xl font-bold text-zinc-100">{stats.total}</div>
        </div>
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Frozen Workspaces</div>
          <div className="mt-1 text-2xl font-bold text-rose-300">{stats.frozen}</div>
        </div>
      </div>

      {/* Global Quarantine Queue */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Global Quarantine Queue ({items.length})
          </h3>
          <div className="flex gap-1.5 font-mono text-[11px]">
            {["pending_review", "all", "released", "blocked"].map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatusFilter(st)}
                className={`rounded-md border px-2.5 py-1 ${
                  statusFilter === st
                    ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                    : "border-zinc-800 bg-zinc-950 text-zinc-400 hover:text-zinc-200"
                }`}
              >
                {st}
              </button>
            ))}
          </div>
        </div>

        <div className="space-y-2.5 text-xs">
          {items.map((q) => {
            const v = verdictMap[q.id];
            return (
              <div key={q.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3.5">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex flex-wrap items-center gap-2 font-mono">
                      <span className="font-semibold text-zinc-100">{q.subject || "(no subject)"}</span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
                        {q.workspace_id} ({q.trust_tier})
                      </span>
                      <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-300">
                        {q.trigger_layer} · Spam {q.spam_score.toFixed(1)} · AI {(q.ai_phish_score * 100).toFixed(0)}%
                      </span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-400">
                        {q.status}
                      </span>
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-zinc-400">
                      From: {q.from} → To: {(q.to ?? []).join(", ")} · ID: {q.id}
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    <button
                      type="button"
                      onClick={() => setSelected(selected?.id === q.id ? null : q)}
                      className="rounded border border-zinc-700 px-2.5 py-1 text-zinc-300 hover:bg-zinc-800"
                    >
                      {selected?.id === q.id ? "Hide Forensics" : "Inspect Safe"}
                    </button>
                    <button
                      type="button"
                      onClick={() => void onAdjudicate(q.id)}
                      className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300 hover:bg-sky-500/10"
                    >
                      AI Adjudicate
                    </button>
                    {q.status === "pending_review" && (
                      <>
                        <button
                          type="button"
                          onClick={() => void onResolve(q.id, "release")}
                          className="rounded bg-emerald-500 px-2.5 py-1 font-medium text-zinc-950"
                        >
                          Release
                        </button>
                        <button
                          type="button"
                          onClick={() => void onResolve(q.id, "block")}
                          className="rounded bg-rose-500/90 px-2.5 py-1 font-medium text-zinc-950"
                        >
                          Confirm Block
                        </button>
                      </>
                    )}
                  </div>
                </div>

                {v && (
                  <div className="mt-3 rounded-lg border border-sky-500/30 bg-sky-500/10 p-3 font-mono text-[11px] text-sky-100">
                    <div className="font-semibold text-sky-300">
                      AI Verdict: {v.recommendation.toUpperCase()} · Provider: {v.provider}
                    </div>
                    <div className="mt-1 text-zinc-200">EN: {v.explanation_en}</div>
                    <div className="mt-0.5 text-zinc-300">ID: {v.explanation_id}</div>
                  </div>
                )}

                {selected?.id === q.id && (
                  <div className="mt-3 grid gap-2 rounded-lg border border-zinc-800 bg-zinc-900/70 p-3 font-mono text-[11px] md:grid-cols-2">
                    <div>
                      <div className="mb-1 text-zinc-500">Sandboxed Plain Text (Zero Execution)</div>
                      <pre className="max-h-40 overflow-auto whitespace-pre-wrap rounded bg-zinc-950 p-2 text-zinc-300">
                        {q.text_body || "(empty text body)"}
                      </pre>
                    </div>
                    <div>
                      <div className="mb-1 text-zinc-500">Raw Escaped HTML Source (Pixels &amp; Scripts Blocked)</div>
                      <pre className="max-h-40 overflow-auto whitespace-pre-wrap rounded bg-zinc-950 p-2 text-amber-200/80">
                        {q.html_body || "(no html body)"}
                      </pre>
                    </div>
                  </div>
                )}
              </div>
            );
          })}
          {items.length === 0 && (
            <p className="text-zinc-500">
              No quarantined messages matching &ldquo;{statusFilter}&rdquo;. Suspicious emails intercepted by Send-It Guard appear here immediately.
            </p>
          )}
        </div>
      </section>

      {/* Workspace Circuit Breakers (Step-Up MFA) */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Workspace Trust Circuit Breakers (Step-Up MFA)
        </h3>
        <div className="mb-4 flex flex-wrap gap-2 text-xs">
          <input
            value={freezeTarget}
            onChange={(e) => setFreezeTarget(e.target.value)}
            placeholder="workspace_id"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
          />
          <input
            value={freezeReason}
            onChange={(e) => setFreezeReason(e.target.value)}
            placeholder="Mandatory freeze justification"
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
          />
          <button
            type="button"
            onClick={() => void onFreezeToggle(freezeTarget, true)}
            className="rounded-lg bg-rose-500 px-3.5 py-2 font-medium text-zinc-950 hover:bg-rose-400"
          >
            Emergency Freeze (MFA)
          </button>
        </div>

        <div className="space-y-1.5 font-mono text-xs">
          {trustProfiles.map((tp) => (
            <div
              key={tp.workspace_id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2"
            >
              <div>
                <span className="font-semibold text-zinc-100">{tp.workspace_id}</span>
                <span className="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-emerald-300">
                  {tp.trust_tier} · Score {tp.trust_score}/100
                </span>
                {tp.auto_frozen && (
                  <span className="ml-2 rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] text-rose-300">
                    FROZEN: {tp.freeze_reason}
                  </span>
                )}
              </div>
              {tp.auto_frozen ? (
                <button
                  type="button"
                  onClick={() => void onFreezeToggle(tp.workspace_id, false)}
                  className="rounded border border-emerald-500/40 px-2.5 py-1 text-emerald-300 hover:bg-emerald-500/10"
                >
                  Unfreeze (MFA)
                </button>
              ) : (
                <button
                  type="button"
                  onClick={() => void onFreezeToggle(tp.workspace_id, true)}
                  className="rounded border border-rose-500/40 px-2.5 py-1 text-rose-300 hover:bg-rose-500/10"
                >
                  Freeze (MFA)
                </button>
              )}
            </div>
          ))}
        </div>
      </section>

      {/* Global Suppression Registry Snapshot */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-2 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Global Suppression Registry ({suppressions.length})
        </h3>
        <div className="space-y-1 font-mono text-[11px]">
          {suppressions.map((s) => (
            <div key={`${s.workspace_id}:${s.email}`} className="flex justify-between rounded bg-zinc-950 px-3 py-1.5 text-zinc-300">
              <span>{s.email} <span className="text-zinc-500">({s.workspace_id})</span></span>
              <span className="text-amber-300">{s.reason} {s.rfc_status ? `· ${s.rfc_status}` : ""}</span>
            </div>
          ))}
          {suppressions.length === 0 && (
            <p className="text-xs text-zinc-500">No global suppressions recorded yet.</p>
          )}
        </div>
      </section>
    </div>
  );
}
