"use client";

import { useCallback, useEffect, useState } from "react";
import {
  addSuppression,
  blockQuarantine,
  fetchTrust,
  listQuarantine,
  listSuppressions,
  QuarantineItem,
  releaseQuarantine,
  removeSuppression,
  SuppressionEntry,
  TrustProfile,
  unfreezeTrust,
} from "@/lib/api";

export function GuardOpsTab({ apiKey }: { apiKey: string }) {
  const [trust, setTrust] = useState<TrustProfile | null>(null);
  const [rateInfo, setRateInfo] = useState<{ limit: number; burst: number } | null>(null);
  const [quarantine, setQuarantine] = useState<QuarantineItem[]>([]);
  const [suppressions, setSuppressions] = useState<SuppressionEntry[]>([]);
  const [newEmail, setNewEmail] = useState("");
  const [newReason, setNewReason] = useState("manual");
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [tRes, qRes, sRes] = await Promise.all([
        fetchTrust(apiKey),
        listQuarantine(apiKey),
        listSuppressions(apiKey),
      ]);
      setTrust(tRes.profile);
      setRateInfo({ limit: tRes.per_minute_limit, burst: tRes.burst_capacity });
      setQuarantine(qRes.items ?? []);
      setSuppressions(sRes.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Guard Ops state");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onAddSuppression(e: React.FormEvent) {
    e.preventDefault();
    if (!newEmail.trim()) return;
    try {
      await addSuppression(apiKey, newEmail.trim(), newReason);
      setNewEmail("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to add suppression");
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      {/* Trust Profile & Circuit Breaker */}
      {trust && (
        <section className="flex flex-wrap items-center justify-between gap-4 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="flex flex-wrap items-center gap-6">
            <div>
              <div className="text-xs text-zinc-500">Dynamic Trust Score</div>
              <div className="mt-1 font-mono text-2xl font-bold text-zinc-100">
                {trust.trust_score}/100{" "}
                <span className="ml-1 rounded bg-emerald-500/15 px-2 py-0.5 text-sm text-emerald-300">
                  {trust.trust_tier}
                </span>
              </div>
            </div>
            <div className="font-mono text-xs text-zinc-400">
              <div>Hard Blocks (10m window): {trust.hard_blocks_10m} / 3</div>
              {rateInfo && (
                <div>
                  GCRA Limit: {rateInfo.limit}/min (burst {rateInfo.burst})
                </div>
              )}
            </div>
          </div>

          {trust.auto_frozen ? (
            <div className="flex items-center gap-3">
              <span className="rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-1.5 font-mono text-xs text-rose-300">
                CIRCUIT BREAKER FROZEN
              </span>
              <button
                type="button"
                onClick={async () => {
                  await unfreezeTrust(apiKey);
                  await load();
                }}
                className="rounded-lg bg-zinc-100 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
              >
                Unfreeze Workspace
              </button>
            </div>
          ) : (
            <span className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 font-mono text-xs text-emerald-300">
              CIRCUIT BREAKER HEALTHY
            </span>
          )}
        </section>
      )}

      {/* Quarantine Queue */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Quarantine Review Queue ({quarantine.length})
        </h3>
        {quarantine.length === 0 ? (
          <p className="text-xs text-zinc-500">No messages held in quarantine.</p>
        ) : (
          <div className="space-y-3">
            {quarantine.map((q) => (
              <div
                key={q.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3.5 text-xs"
              >
                <div>
                  <div className="font-medium text-zinc-100">{q.subject}</div>
                  <div className="mt-1 font-mono text-zinc-400">
                    To: {q.to.join(", ")} · Layer: {q.trigger_layer} · Spam: {q.spam_score} · AI:{" "}
                    {q.ai_phish_score} ({q.ai_threat_category})
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {q.status === "pending_review" ? (
                    <>
                      <button
                        type="button"
                        onClick={async () => {
                          await releaseQuarantine(apiKey, q.id);
                          await load();
                        }}
                        className="rounded-md bg-emerald-500/20 px-3 py-1 text-emerald-300 hover:bg-emerald-500/30"
                      >
                        Release &amp; Send
                      </button>
                      <button
                        type="button"
                        onClick={async () => {
                          await blockQuarantine(apiKey, q.id);
                          await load();
                        }}
                        className="rounded-md bg-rose-500/20 px-3 py-1 text-rose-300 hover:bg-rose-500/30"
                      >
                        Confirm Block
                      </button>
                    </>
                  ) : (
                    <span className="rounded bg-zinc-800 px-2.5 py-1 font-mono text-zinc-400">
                      {q.status}
                    </span>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Suppression List */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Workspace Suppression List (Synced Live to Rust Guard Engine)
        </h3>
        <form onSubmit={onAddSuppression} className="mb-4 flex flex-wrap gap-2">
          <input
            value={newEmail}
            onChange={(e) => setNewEmail(e.target.value)}
            placeholder="bounced-user@example.com"
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <select
            value={newReason}
            onChange={(e) => setNewReason(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-200"
          >
            <option value="manual">manual</option>
            <option value="hard_bounce">hard_bounce</option>
            <option value="spam_complaint">spam_complaint</option>
            <option value="unsubscribe">unsubscribe</option>
          </select>
          <button
            type="submit"
            className="rounded-lg bg-zinc-100 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
          >
            Add Suppression
          </button>
        </form>

        {suppressions.length === 0 ? (
          <p className="text-xs text-zinc-500">No workspace-specific suppressions recorded yet.</p>
        ) : (
          <div className="divide-y divide-zinc-800/70 font-mono text-xs">
            {suppressions.map((s) => (
              <div key={s.email} className="flex items-center justify-between py-2">
                <div>
                  <span className="text-zinc-200">{s.email}</span>
                  <span className="ml-3 rounded bg-zinc-800 px-2 py-0.5 text-zinc-400">
                    {s.reason}
                  </span>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    await removeSuppression(apiKey, s.email);
                    await load();
                  }}
                  className="text-zinc-500 hover:text-rose-300"
                >
                  Remove
                </button>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
