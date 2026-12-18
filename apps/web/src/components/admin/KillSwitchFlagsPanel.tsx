"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AdminFeatureFlag,
  AdminQuotaOverride,
  deleteQuotaOverride,
  EmergencyKillSwitch,
  evaluateFeatureFlag,
  fetchKillSwitchesAndFlags,
  setQuotaOverride,
  StepUpMFARequiredError,
  toggleKillSwitch,
  upsertFeatureFlag,
} from "@/lib/adminApi";

export function KillSwitchFlagsPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [switches, setSwitches] = useState<EmergencyKillSwitch[]>([]);
  const [flags, setFlags] = useState<AdminFeatureFlag[]>([]);
  const [quotas, setQuotas] = useState<AdminQuotaOverride[]>([]);

  const [ksReason, setKsReason] = useState("Incident mitigation / deliverability protection");
  const [ksTicket, setKsTicket] = useState("INC-2026-01");
  const [mxDomains, setMxDomains] = useState("outlook.com, hotmail.com");

  // Feature Flag Form
  const [flagKey, setFlagKey] = useState("smart_send_time_ai");
  const [flagName, setFlagName] = useState("AI Send-Time Optimization");
  const [flagTicket, setFlagTicket] = useState("OPS-410");
  const [flagGlobal, setFlagGlobal] = useState(false);
  const [flagWorkspaces, setFlagWorkspaces] = useState("ws_dev_default");
  const [evalRes, setEvalRes] = useState<string | null>(null);

  // Quota Override Form
  const [qWs, setQWs] = useState("ws_dev_default");
  const [qDaily, setQDaily] = useState(250000);
  const [qBurst, setQBurst] = useState(200);
  const [qTicket, setQTicket] = useState("ENT-2026-12");
  const [qReason, setQReason] = useState("Flash sale 72h burst override");
  const [qTTL, setQTTL] = useState(72);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchKillSwitchesAndFlags(token);
      setSwitches(res.killswitches ?? []);
      setFlags(res.feature_flags ?? []);
      setQuotas(res.quota_overrides ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load SRE controls");
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "SRE control action failed");
  }

  async function onToggleSwitch(ks: EmergencyKillSwitch) {
    setErr(null);
    setNotice(null);
    try {
      const targetList =
        ks.key === "pause_target_mx"
          ? mxDomains
              .split(",")
              .map((s) => s.trim())
              .filter(Boolean)
          : undefined;
      const res = await toggleKillSwitch(token, ks.key, {
        active: !ks.active,
        target_domains: targetList,
        reason: ksReason,
        ticket_ref: ksTicket,
      });
      if (res.status === "pending_four_eyes_approval" && res.approval) {
        setNotice(
          `Four-Eyes Guardrail Triggered: ${ks.key} queued as Approval ${res.approval.id}. Sign in as a second admin in "Four-Eyes Approvals" to execute.`
        );
      } else {
        setNotice(`Kill Switch "${ks.key}" set to ${!ks.active ? "ACTIVE" : "OFF"} immediately.`);
      }
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onSaveFlag(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      await upsertFeatureFlag(token, {
        key: flagKey,
        name: flagName,
        description: "Managed via Admin SRE Control Plane",
        enabled: true,
        global_rollout: flagGlobal,
        target_workspaces: flagWorkspaces
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean),
        ticket_ref: flagTicket,
      });
      setNotice(`Feature flag "${flagKey}" saved and live.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onToggleExistingFlag(f: AdminFeatureFlag) {
    setErr(null);
    try {
      await upsertFeatureFlag(token, { ...f, enabled: !f.enabled });
      setNotice(`Feature flag "${f.key}" ${!f.enabled ? "enabled" : "disabled"}.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onSaveQuota(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      await setQuotaOverride(token, {
        workspace_id: qWs,
        daily_send_cap: Number(qDaily),
        burst_per_second: Number(qBurst),
        max_batch_size: 500,
        ticket_ref: qTicket,
        reason: qReason,
        ttl_hours: Number(qTTL),
      });
      setNotice(`Applied time-boxed quota override for ${qWs} (${qTTL}h TTL).`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Emergency Kill Switches, Feature Flags &amp; Quota Overrides</h2>
        <p className="text-xs text-zinc-400">
          Sub-second traffic circuit breakers evaluated live on every outbound email. Global blast-radius switches enforce Four-Eyes Approval automatically.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Emergency Kill Switches */}
      <section className="rounded-xl border border-rose-500/30 bg-rose-500/5 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-rose-300">
            Emergency Operational Kill Switches (Step-Up MFA)
          </h3>
          <div className="flex flex-wrap gap-2 text-xs">
            <input
              value={ksTicket}
              onChange={(e) => setKsTicket(e.target.value)}
              placeholder="Incident Ticket"
              className="w-32 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-zinc-100"
            />
            <input
              value={ksReason}
              onChange={(e) => setKsReason(e.target.value)}
              placeholder="Mandatory reason"
              className="w-64 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-zinc-100"
            />
          </div>
        </div>

        <div className="grid gap-3 md:grid-cols-2">
          {switches.map((ks) => (
            <div
              key={ks.key}
              className={`rounded-xl border p-4 text-xs ${
                ks.active ? "border-rose-500 bg-rose-950/40" : "border-zinc-800 bg-zinc-950"
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-1.5 font-mono">
                    <span className="font-semibold text-zinc-100">{ks.name}</span>
                    {ks.require_four_eyes && (
                      <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-300">4-EYES</span>
                    )}
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] ${
                        ks.active ? "bg-rose-500 text-zinc-950 font-bold" : "bg-zinc-800 text-zinc-400"
                      }`}
                    >
                      {ks.active ? "ARMED / ACTIVE" : "STANDBY"}
                    </span>
                  </div>
                  <p className="mt-1 text-zinc-400">{ks.description}</p>
                  {ks.key === "pause_target_mx" && (
                    <input
                      value={mxDomains}
                      onChange={(e) => setMxDomains(e.target.value)}
                      placeholder="Target MX domains (comma-separated)"
                      className="mt-2 w-full rounded border border-zinc-800 bg-zinc-900 px-2.5 py-1 font-mono text-[11px] text-zinc-200"
                    />
                  )}
                  {ks.updated_by && (
                    <div className="mt-1.5 font-mono text-[10px] text-zinc-500">
                      Last updated by {ks.updated_by} {ks.ticket_ref ? `(${ks.ticket_ref})` : ""}
                    </div>
                  )}
                </div>
                <button
                  type="button"
                  onClick={() => void onToggleSwitch(ks)}
                  className={`shrink-0 rounded-lg px-3 py-1.5 font-mono text-[11px] font-semibold ${
                    ks.active
                      ? "bg-emerald-500 text-zinc-950 hover:bg-emerald-400"
                      : "bg-rose-500 text-zinc-950 hover:bg-rose-400"
                  }`}
                >
                  {ks.active ? "Disarm" : ks.require_four_eyes ? "Propose (4-Eyes)" : "Activate"}
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Feature Flags */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Feature Flags &amp; Progressive Rollout ({flags.length})
          </h3>
          <div className="mb-4 space-y-2 text-xs">
            {flags.map((f) => (
              <div key={f.key} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div className="font-mono">
                  <span className="font-semibold text-zinc-100">{f.key}</span>
                  <span className="ml-2 text-[10px] text-zinc-500">[{f.ticket_ref}]</span>
                  {f.is_stale && (
                    <span className="ml-2 rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-300">STALE &gt;90d</span>
                  )}
                  {f.prerequisite_key && (
                    <span className="ml-2 text-[10px] text-sky-400">req: {f.prerequisite_key}</span>
                  )}
                </div>
                <div className="flex gap-1.5 font-mono text-[11px]">
                  <button
                    type="button"
                    onClick={async () => {
                      setErr(null);
                      try {
                        const targetWs = flagWorkspaces.split(",")[0]?.trim() || "ws_dev_default";
                        const r = await evaluateFeatureFlag(token, f.key, targetWs);
                        setEvalRes(`${r.key} @ ${targetWs} → ${r.enabled ? "ENABLED" : "DISABLED"} (${r.reason})`);
                      } catch (ex) {
                        setErr(ex instanceof Error ? ex.message : "Flag evaluation failed");
                      }
                    }}
                    className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-300 hover:bg-zinc-800"
                  >
                    Test
                  </button>
                  <button
                    type="button"
                    onClick={() => void onToggleExistingFlag(f)}
                    className={`rounded px-2.5 py-0.5 font-medium ${
                      f.enabled ? "bg-emerald-500/20 text-emerald-300" : "bg-zinc-800 text-zinc-400"
                    }`}
                  >
                    {f.enabled ? "ON" : "OFF"}
                  </button>
                </div>
              </div>
            ))}
          </div>
          {evalRes && <div className="mb-3 rounded bg-sky-500/10 p-2 font-mono text-[11px] text-sky-300">{evalRes}</div>}

          <form onSubmit={onSaveFlag} className="space-y-2 border-t border-zinc-800 pt-3 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input value={flagKey} onChange={(e) => setFlagKey(e.target.value)} placeholder="flag_key" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
              <input value={flagTicket} onChange={(e) => setFlagTicket(e.target.value)} placeholder="Ticket Ref (required)" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            </div>
            <input value={flagName} onChange={(e) => setFlagName(e.target.value)} placeholder="Flag Name" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <input value={flagWorkspaces} onChange={(e) => setFlagWorkspaces(e.target.value)} placeholder="Target Workspaces (comma-separated)" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <div className="flex items-center justify-between">
              <label className="flex items-center gap-2 text-zinc-400">
                <input type="checkbox" checked={flagGlobal} onChange={(e) => setFlagGlobal(e.target.checked)} />
                Global 100% Rollout
              </label>
              <button type="submit" className="rounded bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950">Save Flag</button>
            </div>
          </form>
        </section>

        {/* Per-Tenant Time-Boxed Quota Overrides */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Per-Tenant Time-Boxed Quota Overrides ({quotas.length})
          </h3>
          <div className="mb-4 space-y-2 font-mono text-[11px]">
            {quotas.map((q) => (
              <div key={q.workspace_id} className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div>
                  <span className="font-semibold text-zinc-100">{q.workspace_id}</span>
                  <span className="ml-2 text-emerald-300">Cap {q.daily_send_cap.toLocaleString()}/d · {q.burst_per_second}/s</span>
                  <div className="text-zinc-500">Ticket {q.ticket_ref} · Expires {q.expires_at.slice(0, 16)}</div>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await deleteQuotaOverride(token, q.workspace_id);
                      setNotice(`Removed quota override for ${q.workspace_id}.`);
                      await load();
                    } catch (ex) {
                      handleErr(ex);
                    }
                  }}
                  className="rounded border border-rose-500/40 px-2 py-0.5 text-rose-300"
                >
                  Revert
                </button>
              </div>
            ))}
            {quotas.length === 0 && <p className="text-xs text-zinc-500">No active temporary quota overrides.</p>}
          </div>

          <form onSubmit={onSaveQuota} className="space-y-2 border-t border-zinc-800 pt-3 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input value={qWs} onChange={(e) => setQWs(e.target.value)} placeholder="workspace_id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
              <input value={qTicket} onChange={(e) => setQTicket(e.target.value)} placeholder="Ticket Ref" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            </div>
            <div className="grid grid-cols-3 gap-2">
              <input type="number" value={qDaily} onChange={(e) => setQDaily(Number(e.target.value))} placeholder="Daily Cap" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
              <input type="number" value={qBurst} onChange={(e) => setQBurst(Number(e.target.value))} placeholder="Burst/s" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
              <input type="number" value={qTTL} onChange={(e) => setQTTL(Number(e.target.value))} placeholder="TTL Hours" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            </div>
            <input value={qReason} onChange={(e) => setQReason(e.target.value)} placeholder="Override justification" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <button type="submit" className="rounded bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950">
              Apply Quota Override (MFA)
            </button>
          </form>
        </section>
      </div>
    </div>
  );
}
