"use client";

import { useCallback, useEffect, useState } from "react";
import {
  addGlobalSuppression,
  AdminSuppressionEntry,
  createGuardRule,
  deleteGuardRule,
  delistGlobalSuppression,
  fetchGuardStudio,
  GuardPolicyRule,
  GuardShadowHit,
  GuardThresholds,
  StepUpMFARequiredError,
  updateGuardRule,
  updateGuardThresholds,
} from "@/lib/adminApi";

export function GuardStudioPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [thresholds, setThresholds] = useState<GuardThresholds | null>(null);
  const [rules, setRules] = useState<GuardPolicyRule[]>([]);
  const [shadowHits, setShadowHits] = useState<GuardShadowHit[]>([]);
  const [suppressions, setSuppressions] = useState<AdminSuppressionEntry[]>([]);
  const [supSearch, setSupSearch] = useState("");

  // New Rule Form
  const [ruleName, setRuleName] = useState("Fake Invoice Wire Transfer Lure");
  const [ruleField, setRuleField] = useState("any");
  const [rulePattern, setRulePattern] = useState("(?i)(urgent\\s+wire\\s+transfer|rekening\\s+baru\\s+invoice)");
  const [ruleAction, setRuleAction] = useState("quarantine");
  const [ruleMode, setRuleMode] = useState("shadow");
  const [ruleBoost, setRuleBoost] = useState(3.5);

  // Add Suppression Form
  const [supWs, setSupWs] = useState("ws_dev_default");
  const [supEmail, setSupEmail] = useState("trap@honeypot.example");
  const [supReason, setSupReason] = useState("spam_trap");
  const [delistNote, setDelistNote] = useState("Customer verified mailbox restored per support ticket");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchGuardStudio(token, supSearch);
      setThresholds(res.thresholds);
      setRules(res.rules ?? []);
      setShadowHits(res.shadow_hits ?? []);
      setSuppressions(res.suppressions ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Guard Policy Studio");
    }
  }, [token, supSearch]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Guard Policy action failed");
  }

  async function onSaveThresholds(e: React.FormEvent) {
    e.preventDefault();
    if (!thresholds) return;
    setErr(null);
    setNotice(null);
    try {
      await updateGuardThresholds(token, thresholds);
      setNotice("Global Send-It Guard score thresholds updated live.");
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onCreateRule(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const created = await createGuardRule(token, {
        name: ruleName,
        match_field: ruleField,
        pattern: rulePattern,
        action: ruleAction,
        mode: ruleMode,
        score_boost: Number(ruleBoost),
        enabled: true,
      });
      setNotice(`Rule "${created.name}" created in ${created.mode.toUpperCase()} mode.`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onFlipMode(r: GuardPolicyRule) {
    setErr(null);
    setNotice(null);
    const nextMode = r.mode === "shadow" ? "enforce" : "shadow";
    try {
      await updateGuardRule(token, r.id, { mode: nextMode, enabled: r.enabled });
      setNotice(`Rule "${r.name}" switched to ${nextMode.toUpperCase()} mode.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onAddSuppression(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      await addGlobalSuppression(token, {
        workspace_id: supWs,
        email: supEmail,
        reason: supReason,
        rfc_status: supReason === "spam_trap" ? "5.7.1" : "5.1.1",
      });
      setNotice(`Added ${supEmail} (${supReason}) to Global Suppression Registry.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onDelist(s: AdminSuppressionEntry) {
    setErr(null);
    setNotice(null);
    try {
      await delistGlobalSuppression(token, {
        workspace_id: s.workspace_id,
        email: s.email,
        reason: delistNote,
      });
      setNotice(`Audited delist completed for ${s.email} (${s.workspace_id}).`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Send-It Guard Policy Studio &amp; Global Suppression Registry</h2>
        <p className="text-xs text-zinc-400">
          Live-tune anti-spam thresholds and regex rules in safe <strong>SHADOW (Dry-Run)</strong> mode before flipping to <strong>ENFORCE</strong>. Verified <code>spam_trap</code> suppressions are permanently protected from delisting.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Score Thresholds */}
      {thresholds && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Global Guard Score Thresholds (Step-Up MFA)
          </h3>
          <form onSubmit={onSaveThresholds} className="grid grid-cols-2 gap-3 text-xs sm:grid-cols-5">
            <label className="text-zinc-400">
              Quarantine Spam
              <input
                type="number"
                step="0.1"
                value={thresholds.quarantine_spam_score}
                onChange={(e) => setThresholds({ ...thresholds, quarantine_spam_score: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </label>
            <label className="text-zinc-400">
              Block Spam
              <input
                type="number"
                step="0.1"
                value={thresholds.block_spam_score}
                onChange={(e) => setThresholds({ ...thresholds, block_spam_score: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </label>
            <label className="text-zinc-400">
              Quarantine AI Phish
              <input
                type="number"
                step="0.05"
                value={thresholds.quarantine_ai_phish}
                onChange={(e) => setThresholds({ ...thresholds, quarantine_ai_phish: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </label>
            <label className="text-zinc-400">
              Block AI Phish
              <input
                type="number"
                step="0.05"
                value={thresholds.block_ai_phish}
                onChange={(e) => setThresholds({ ...thresholds, block_ai_phish: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </label>
            <div className="flex items-end">
              <button
                type="submit"
                className="w-full rounded-lg bg-emerald-500 py-2 font-medium text-zinc-950 hover:bg-emerald-400"
              >
                Save Thresholds
              </button>
            </div>
          </form>
        </section>
      )}

      {/* Custom Regex Rules + Shadow Mode */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Live Guard Policy Rules ({rules.length})
        </h3>
        <div className="mb-4 space-y-2 font-mono text-xs">
          {rules.map((r) => (
            <div key={r.id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold text-zinc-100">{r.name}</span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                      r.mode === "enforce" ? "bg-rose-500/20 text-rose-300" : "bg-sky-500/20 text-sky-300"
                    }`}
                  >
                    {r.mode.toUpperCase()}
                  </span>
                  <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-amber-300">
                    {r.match_field} → {r.action} (+{r.score_boost})
                  </span>
                  <span className="text-[10px] text-zinc-400">
                    Enforce Hits: {r.hit_count} · Shadow Hits: {r.shadow_hit_count}
                  </span>
                </div>
                <div className="mt-1 break-all text-[11px] text-zinc-500">{r.pattern}</div>
              </div>
              <div className="flex gap-1.5 text-[11px]">
                <button
                  type="button"
                  onClick={() => void onFlipMode(r)}
                  className="rounded border border-amber-500/40 px-2.5 py-1 text-amber-300 hover:bg-amber-500/10"
                >
                  Flip → {r.mode === "shadow" ? "ENFORCE" : "SHADOW"}
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await deleteGuardRule(token, r.id);
                      setNotice(`Deleted rule ${r.id}.`);
                      await load();
                    } catch (ex) {
                      handleErr(ex);
                    }
                  }}
                  className="rounded border border-rose-500/40 px-2.5 py-1 text-rose-300 hover:bg-rose-500/10"
                >
                  Delete
                </button>
              </div>
            </div>
          ))}
        </div>

        <form onSubmit={onCreateRule} className="grid gap-2 border-t border-zinc-800 pt-4 text-xs md:grid-cols-3">
          <input value={ruleName} onChange={(e) => setRuleName(e.target.value)} placeholder="Rule Name" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100" />
          <input value={rulePattern} onChange={(e) => setRulePattern(e.target.value)} placeholder="Go RE2 Regex Pattern" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100 md:col-span-2" />
          <select value={ruleField} onChange={(e) => setRuleField(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100">
            <option value="any">Match: any</option>
            <option value="subject">Match: subject</option>
            <option value="body">Match: body</option>
            <option value="from_domain">Match: from_domain</option>
          </select>
          <select value={ruleAction} onChange={(e) => setRuleAction(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100">
            <option value="quarantine">Action: quarantine</option>
            <option value="block">Action: block</option>
          </select>
          <div className="flex gap-2">
            <select value={ruleMode} onChange={(e) => setRuleMode(e.target.value)} className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 py-2 font-mono text-zinc-100">
              <option value="shadow">shadow (Safe Dry-Run)</option>
              <option value="enforce">enforce (Live)</option>
            </select>
            <input type="number" step="0.5" value={ruleBoost} onChange={(e) => setRuleBoost(Number(e.target.value))} className="w-16 rounded border border-zinc-800 bg-zinc-950 px-2 py-2 font-mono text-zinc-100" />
          </div>
          <div className="md:col-span-3">
            <button type="submit" className="rounded-lg bg-emerald-500 px-4 py-2 font-medium text-zinc-950 hover:bg-emerald-400">
              Deploy Live Rule (Step-Up MFA)
            </button>
          </div>
        </form>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Shadow Dry-Run Hit Stream */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-sky-300">
            Shadow Mode Dry-Run Hit Stream ({shadowHits.length})
          </h3>
          <div className="space-y-1.5 font-mono text-[11px]">
            {shadowHits.map((h) => (
              <div key={h.id} className="rounded bg-zinc-950 p-2.5 text-zinc-300">
                <span className="text-sky-300">{h.rule_name}</span> → would <span className="text-amber-300">{h.would_action}</span>
                <div className="text-zinc-500">
                  {h.workspace_id} · {h.from} · &ldquo;{h.subject}&rdquo;
                </div>
              </div>
            ))}
            {shadowHits.length === 0 && (
              <p className="text-xs text-zinc-500">No shadow hits yet. Emails matching shadow rules log here without affecting delivery.</p>
            )}
          </div>
        </section>

        {/* Global Suppression Registry Manager */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Global Suppression Manager ({suppressions.length})
            </h3>
            <input
              value={supSearch}
              onChange={(e) => setSupSearch(e.target.value)}
              placeholder="Search email..."
              className="w-40 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-xs text-zinc-100"
            />
          </div>

          <form onSubmit={onAddSuppression} className="mb-3 grid grid-cols-3 gap-1.5 text-xs">
            <input value={supWs} onChange={(e) => setSupWs(e.target.value)} placeholder="workspace" className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100" />
            <input value={supEmail} onChange={(e) => setSupEmail(e.target.value)} placeholder="recipient@domain" className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100" />
            <div className="flex gap-1">
              <select value={supReason} onChange={(e) => setSupReason(e.target.value)} className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-1.5 py-1.5 font-mono text-zinc-100">
                <option value="spam_trap">spam_trap</option>
                <option value="hard_bounce">hard_bounce</option>
                <option value="spam_complaint">spam_complaint</option>
                <option value="manual">manual</option>
              </select>
              <button type="submit" className="rounded bg-amber-400 px-2.5 font-medium text-zinc-950">Add</button>
            </div>
          </form>

          <input
            value={delistNote}
            onChange={(e) => setDelistNote(e.target.value)}
            placeholder="Mandatory audit justification for delisting..."
            className="mb-3 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-xs text-zinc-300"
          />

          <div className="space-y-1.5 font-mono text-[11px]">
            {suppressions.map((s) => (
              <div key={`${s.workspace_id}:${s.email}`} className="flex items-center justify-between rounded bg-zinc-950 px-2.5 py-2">
                <div>
                  <span className="text-zinc-200">{s.email}</span>
                  <span className="ml-2 text-zinc-500">({s.workspace_id})</span>
                  <span
                    className={`ml-2 rounded px-1.5 py-0.5 text-[10px] ${
                      s.reason === "spam_trap" ? "bg-rose-500/25 text-rose-300" : "bg-amber-500/15 text-amber-300"
                    }`}
                  >
                    {s.reason}
                  </span>
                </div>
                <button
                  type="button"
                  disabled={s.reason === "spam_trap"}
                  onClick={() => void onDelist(s)}
                  className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-300 hover:border-rose-500/40 hover:text-rose-300 disabled:cursor-not-allowed disabled:opacity-40"
                >
                  {s.reason === "spam_trap" ? "Locked Trap" : "Delist (MFA)"}
                </button>
              </div>
            ))}
          </div>
        </section>
      </div>
    </div>
  );
}
