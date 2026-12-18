"use client";

import { useCallback, useEffect, useState } from "react";
import { ISPDeliverabilityGrid } from "@/components/charts/DeliverabilityCharts";
import {
  fetchQueuesAndRadar,
  ingestPostmasterMetric,
  ingestSNDSMetric,
  MTAQueueSnapshot,
  mutateKumoQueue,
  PostmasterMetric,
  SNDSMetric,
  StepUpMFARequiredError,
  TrafficShapingRule,
  upsertTrafficShaping,
} from "@/lib/adminApi";

export function KumoRadarPanel({
  token,
  onStepUpRequired,
}: {
  token: string;
  onStepUpRequired: () => void;
}) {
  const [queues, setQueues] = useState<MTAQueueSnapshot[]>([]);
  const [shaping, setShaping] = useState<TrafficShapingRule[]>([]);
  const [luaScript, setLuaScript] = useState("");
  const [showLua, setShowLua] = useState(false);
  const [postmaster, setPostmaster] = useState<PostmasterMetric[]>([]);
  const [snds, setSnds] = useState<SNDSMetric[]>([]);

  // Shaping Editor
  const [mxDom, setMxDom] = useState("outlook.com");
  const [mxRate, setMxRate] = useState("20/m");
  const [mxConc, setMxConc] = useState(8);
  const [mxPerConn, setMxPerConn] = useState(20);
  const [mxBackoff, setMxBackoff] = useState("20m");

  // Manual Telemetry Ingest (Postmaster v2 & Microsoft SNDS, S6-07)
  const [pmDomain, setPmDomain] = useState("acme.co.id");
  const [pmSpamPct, setPmSpamPct] = useState(0.08);
  const [sndsIP, setSndsIP] = useState("198.51.100.10");
  const [sndsColor, setSndsColor] = useState<"green" | "yellow" | "red">("green");
  const [sndsTraps, setSndsTraps] = useState(0);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchQueuesAndRadar(token);
      setQueues(res.queues ?? []);
      setShaping(res.traffic_shaping ?? []);
      setLuaScript(res.kumomta_lua ?? "");
      setPostmaster(res.postmaster ?? []);
      setSnds(res.snds ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load KumoMTA & Deliverability Radar");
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
    setErr(e instanceof Error ? e.message : "Queue/Shaping operation failed");
  }

  async function onQueueAction(qName: string, action: "suspend" | "resume" | "flush" | "drop") {
    setErr(null);
    setNotice(null);
    try {
      await mutateKumoQueue(token, action, qName, `Admin ${action} via KumoMTA Console`);
      setNotice(`Executed kcli ${action.toUpperCase()} on queue ${qName}.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onSaveShaping(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const res = await upsertTrafficShaping(token, {
        mx_domain: mxDom,
        max_connection_rate: mxRate,
        max_concurrent: Number(mxConc),
        max_deliveries_per_conn: Number(mxPerConn),
        retry_backoff: mxBackoff,
      });
      setLuaScript(res.kumomta_lua);
      setShowLua(true);
      setNotice(`Updated KumoMTA traffic shaping for ${res.rule.mx_domain} & regenerated Lua snippet.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">KumoMTA Live Queues, Traffic Shaping &amp; Postmaster/SNDS Radar</h2>
          <p className="text-xs text-zinc-400">
            Inspect campaign:tenant@mx queues, live-edit per-ISP Lua shaping limits, monitor Google Postmaster v2 (&lt;0.3% spam ceiling) &amp; Microsoft SNDS spam traps.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setShowLua((v) => !v)}
          className="rounded-lg border border-zinc-700 px-3 py-1.5 font-mono text-xs text-zinc-200 hover:bg-zinc-800"
        >
          {showLua ? "Hide KumoMTA Lua" : "View Generated Lua"}
        </button>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {showLua && (
        <pre className="max-h-60 overflow-auto rounded-xl border border-emerald-500/30 bg-zinc-950 p-4 font-mono text-[11px] text-emerald-300">
          {luaScript}
        </pre>
      )}

      {/* KumoMTA Dynamic Queues */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          KumoMTA Dynamic Queues ({queues.length})
        </h3>
        <div className="space-y-2 font-mono text-xs">
          {queues.map((q) => (
            <div key={q.queue_name} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold text-zinc-100">{q.queue_name}</span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] ${
                      q.state === "active" ? "bg-emerald-500/15 text-emerald-300" : "bg-rose-500/20 text-rose-300"
                    }`}
                  >
                    {q.state.toUpperCase()}
                  </span>
                  <span className="text-[11px] text-zinc-400">
                    Ready: {q.ready_count} · Sched: {q.scheduled_count} · Deferred:{" "}
                    <strong className={q.deferred_count > 0 ? "text-amber-300" : "text-zinc-300"}>{q.deferred_count}</strong>
                  </span>
                </div>
                <div className="mt-1 text-[11px] text-zinc-500">
                  Last MX Response: <span className="text-zinc-300">{q.last_smtp_code}</span> {q.last_smtp_message}
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5 text-[11px]">
                <button type="button" onClick={() => void onQueueAction(q.queue_name, "flush")} className="rounded border border-sky-500/40 px-2 py-1 text-sky-300 hover:bg-sky-500/10">
                  Flush (MFA)
                </button>
                {q.state === "active" ? (
                  <button type="button" onClick={() => void onQueueAction(q.queue_name, "suspend")} className="rounded border border-amber-500/40 px-2 py-1 text-amber-300 hover:bg-amber-500/10">
                    Suspend
                  </button>
                ) : (
                  <button type="button" onClick={() => void onQueueAction(q.queue_name, "resume")} className="rounded border border-emerald-500/40 px-2 py-1 text-emerald-300 hover:bg-emerald-500/10">
                    Resume
                  </button>
                )}
                <button type="button" onClick={() => void onQueueAction(q.queue_name, "drop")} className="rounded border border-rose-500/40 px-2 py-1 text-rose-300 hover:bg-rose-500/10">
                  Drop
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>

      {/* Google Postmaster Tools v2 & Microsoft SNDS Radar */}
      <div className="grid gap-6 lg:grid-cols-2">
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Google Postmaster Tools v2 Radar ({postmaster.length})
          </h3>
          <div className="space-y-2 font-mono text-xs">
            {postmaster.map((p) => (
              <div key={p.domain} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-zinc-100">{p.domain}</span>
                  <span className={`rounded px-1.5 py-0.5 text-[10px] ${p.google_compliant ? "bg-emerald-500/15 text-emerald-300" : "bg-rose-500/20 text-rose-300"}`}>
                    Rep: {p.domain_reputation} · Spam {p.spam_rate_pct.toFixed(2)}%
                  </span>
                </div>
                <div className="mt-1 text-[11px] text-zinc-500">
                  DKIM {p.dkim_pass_pct}% · SPF {p.spf_pass_pct}% · DMARC {p.dmarc_pass_pct}% · TLS {p.tls_encrypted_pct}% · FBL {p.feedback_id_complaints}
                </div>
              </div>
            ))}
          </div>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await ingestPostmasterMetric(token, {
                  domain: pmDomain,
                  workspace_id: "ws_dev_default",
                  domain_reputation: pmSpamPct >= 0.3 ? "LOW" : "HIGH",
                  ip_reputation: "HIGH",
                  spam_rate_pct: Number(pmSpamPct),
                  dkim_pass_pct: 99.4,
                  spf_pass_pct: 99.1,
                  dmarc_pass_pct: 98.8,
                  tls_encrypted_pct: 99.9,
                });
                setNotice(`Ingested Google Postmaster metric for ${pmDomain}.`);
                await load();
              } catch (ex) {
                handleErr(ex);
              }
            }}
            className="mt-3 flex flex-wrap gap-2 border-t border-zinc-800 pt-3 font-mono text-xs"
          >
            <input value={pmDomain} onChange={(e) => setPmDomain(e.target.value)} placeholder="domain" className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-100" />
            <input type="number" step="0.01" value={pmSpamPct} onChange={(e) => setPmSpamPct(Number(e.target.value))} className="w-20 rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-100" />
            <button type="submit" className="rounded border border-emerald-500/40 px-2.5 py-1 text-emerald-300">Ingest Postmaster</button>
          </form>
        </section>

        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Microsoft SNDS &amp; Spam Trap Monitor ({snds.length})
          </h3>
          <div className="space-y-2 font-mono text-xs">
            {snds.map((s) => (
              <div key={s.ip_address} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-zinc-100">{s.ip_address} <span className="text-zinc-500">({s.pool_name})</span></span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                      s.color === "green"
                        ? "bg-emerald-500/20 text-emerald-300"
                        : s.color === "yellow"
                          ? "bg-amber-500/20 text-amber-300"
                          : "bg-rose-500/25 text-rose-300"
                    }`}
                  >
                    SNDS {s.color.toUpperCase()}
                  </span>
                </div>
                <div className="mt-1 text-[11px] text-zinc-400">
                  Complaint {s.complaint_rate_pct.toFixed(2)}% · Spam Traps:{" "}
                  <strong className={s.spam_trap_hits > 0 ? "text-rose-400" : "text-emerald-400"}>{s.spam_trap_hits}</strong>{" "}
                  · {s.filter_result}
                </div>
              </div>
            ))}
          </div>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await ingestSNDSMetric(token, {
                  ip_address: sndsIP,
                  pool_name: "pool_shared_warm",
                  color: sndsColor,
                  complaint_rate_pct: sndsColor === "red" ? 0.45 : 0.04,
                  spam_trap_hits: Number(sndsTraps),
                  filter_result: sndsColor === "red" ? "Blocked (<10%)" : "Healthy (>90%)",
                  sample_volume: 12000,
                });
                setNotice(`Ingested Microsoft SNDS telemetry for ${sndsIP} (${sndsColor.toUpperCase()}).`);
                await load();
              } catch (ex) {
                handleErr(ex);
              }
            }}
            className="mt-3 flex flex-wrap gap-2 border-t border-zinc-800 pt-3 font-mono text-xs"
          >
            <input value={sndsIP} onChange={(e) => setSndsIP(e.target.value)} placeholder="IPv4" className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-100" />
            <select value={sndsColor} onChange={(e) => setSndsColor(e.target.value as "green" | "yellow" | "red")} className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-100">
              <option value="green">green</option>
              <option value="yellow">yellow</option>
              <option value="red">red (auto-drain)</option>
            </select>
            <input type="number" min={0} value={sndsTraps} onChange={(e) => setSndsTraps(Number(e.target.value))} className="w-16 rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-100" />
            <button type="submit" className="rounded border border-amber-500/40 px-2.5 py-1 text-amber-300">Ingest SNDS</button>
          </form>
        </section>
      </div>

      <ISPDeliverabilityGrid
        rows={[
          { isp: "Gmail (Postmaster v2)", region: "Global", delivered: 42000, bounceRatePct: 0.35, complaintRatePct: postmaster[0]?.spam_rate_pct ?? 0.04, reputation: (postmaster[0]?.domain_reputation as "HIGH" | "MEDIUM" | "LOW") ?? "HIGH", avgHandoffMs: 390 },
          { isp: "Outlook / M365 (SNDS)", region: "Global", delivered: 21500, bounceRatePct: 0.61, complaintRatePct: snds[0]?.complaint_rate_pct ?? 0.03, reputation: snds[0]?.color === "red" ? "LOW" : "HIGH", avgHandoffMs: 470 },
          { isp: "Yahoo / AOL", region: "Global", delivered: 11200, bounceRatePct: 0.58, complaintRatePct: 0.04, reputation: "MEDIUM", avgHandoffMs: 510 },
          { isp: "Apple iCloud Mail", region: "Global", delivered: 8400, bounceRatePct: 0.24, complaintRatePct: 0.01, reputation: "HIGH", avgHandoffMs: 410 },
          { isp: "Indonesia Corporate MX", region: "ID (Jakarta)", delivered: 19800, bounceRatePct: 0.72, complaintRatePct: 0.015, reputation: "HIGH", avgHandoffMs: 305 },
        ]}
      />

      {/* Per-MX Traffic Shaping Studio */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Per-MX KumoMTA Traffic Shaping Policies ({shaping.length})
        </h3>
        <div className="mb-4 grid gap-2 font-mono text-[11px] sm:grid-cols-2 lg:grid-cols-4">
          {shaping.map((r) => (
            <div key={r.mx_domain} className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
              <div className="font-semibold text-emerald-300">{r.mx_domain}</div>
              <div className="text-zinc-400">Rate {r.max_connection_rate} · Conc {r.max_concurrent}</div>
              <div className="text-zinc-500">Msg/Conn {r.max_deliveries_per_conn} · Backoff {r.retry_backoff}</div>
            </div>
          ))}
        </div>

        <form onSubmit={onSaveShaping} className="grid gap-2 border-t border-zinc-800 pt-3 text-xs sm:grid-cols-6">
          <input value={mxDom} onChange={(e) => setMxDom(e.target.value)} placeholder="mx domain" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <input value={mxRate} onChange={(e) => setMxRate(e.target.value)} placeholder="Rate (e.g. 20/m)" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <input type="number" value={mxConc} onChange={(e) => setMxConc(Number(e.target.value))} placeholder="Max Conc" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <input type="number" value={mxPerConn} onChange={(e) => setMxPerConn(Number(e.target.value))} placeholder="Msgs/Conn" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <input value={mxBackoff} onChange={(e) => setMxBackoff(e.target.value)} placeholder="Backoff (15m)" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <button type="submit" className="rounded bg-emerald-500 font-medium text-zinc-950">Update Lua (MFA)</button>
        </form>
      </section>
    </div>
  );
}
