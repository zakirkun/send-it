"use client";

import { useCallback, useEffect, useState } from "react";
import {
  adminAdvanceWarmup,
  adminCheckRBL,
  AdminIPAddress,
  adminProvisionIP,
  adminSetIPStatus,
  fetchAdminMTAOverview,
  RBLCheckReport,
  StepUpMFARequiredError,
} from "@/lib/adminApi";

export function MtaFleetPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [driver, setDriver] = useState("");
  const [ips, setIps] = useState<AdminIPAddress[]>([]);
  const [policy, setPolicy] = useState<Record<string, unknown> | null>(null);
  const [showLuaJson, setShowLuaJson] = useState(false);

  // Provision Dedicated IP Form
  const [wsId, setWsId] = useState("ws_dev_default");
  const [ipAddr, setIpAddr] = useState("203.0.113.45");
  const [ptrHost, setPtrHost] = useState("mta-ded01.send-it.io");
  const [autoOverflow, setAutoOverflow] = useState(true);

  // RBL Watchdog Form
  const [rblTarget, setRblTarget] = useState("198.51.100.10");
  const [rblAutoDrain, setRblAutoDrain] = useState(false);
  const [rblReport, setRblReport] = useState<RBLCheckReport | null>(null);
  const [rblLoading, setRblLoading] = useState(false);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchAdminMTAOverview(token);
      setDriver(res.mail_driver);
      setIps(res.ips ?? []);
      setPolicy(res.kumomta_policy ?? null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load MTA Fleet");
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
    setErr(e instanceof Error ? e.message : "MTA operation failed");
  }

  async function onProvision(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const created = await adminProvisionIP(token, {
        workspace_id: wsId,
        ip_address: ipAddr,
        ptr_hostname: ptrHost,
        auto_overflow: autoOverflow,
      });
      setNotice(`Provisioned dedicated IP ${created.ip_address} on 30-day KumoMTA warmup (Day 1).`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onAdvanceWarmup(ip: string) {
    setErr(null);
    try {
      const updated = await adminAdvanceWarmup(token, ip);
      setNotice(`Advanced ${ip} warmup to Day ${updated.warmup?.current_day ?? "Done"} (cap ${updated.warmup?.daily_cap_total ?? "unlimited"}/day).`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onStatusChange(ip: string, status: string) {
    setErr(null);
    try {
      await adminSetIPStatus(token, ip, status, `Admin MTA status set to ${status}`);
      setNotice(`IP ${ip} status updated to "${status}" (SES failover active for draining/blacklisted).`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onRunRBL(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setRblLoading(true);
    try {
      const res = await adminCheckRBL(token, rblTarget, rblAutoDrain);
      setRblReport(res.report);
      if (res.auto_drained) {
        setNotice(`RBL LISTED! Auto-drained ${res.report.target} to AWS SES failover.`);
        await load();
        onNavRefresh();
      }
    } catch (ex) {
      handleErr(ex);
    } finally {
      setRblLoading(false);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Native Linux MTA Fleet, IP Pools &amp; RBL Watchdog</h2>
          <p className="text-xs text-zinc-400">
            Active Native Driver: <span className="font-mono text-emerald-400">{driver || "loading..."}</span> · Manage KumoMTA pools, 30-day warmup schedules, instant AWS SES drain, and concurrent DNSBL scans.
          </p>
        </div>
        <button
          type="button"
          onClick={() => setShowLuaJson((v) => !v)}
          className="rounded-lg border border-zinc-700 px-3 py-1.5 font-mono text-xs text-zinc-200 hover:bg-zinc-800"
        >
          {showLuaJson ? "Hide KumoMTA Policy" : "Export KumoMTA Policy JSON"}
        </button>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {showLuaJson && policy && (
        <pre className="max-h-64 overflow-auto rounded-xl border border-emerald-500/30 bg-zinc-950 p-4 font-mono text-[11px] text-emerald-300">
          {JSON.stringify(policy, null, 2)}
        </pre>
      )}

      {/* IP Fleet Table */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Egress IPv4 Pools ({ips.length})
        </h3>
        <div className="space-y-2 text-xs">
          {ips.map((ip) => (
            <div key={ip.ip_address} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <div className="flex flex-wrap items-center gap-2 font-mono">
                  <span className="font-semibold text-zinc-100">{ip.ip_address}</span>
                  <span className="text-zinc-400">({ip.ptr_hostname})</span>
                  <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
                    {ip.pool_name} · {ip.pool_type}
                  </span>
                  <span
                    className={`rounded px-1.5 py-0.5 text-[10px] ${
                      ip.status === "warm"
                        ? "bg-emerald-500/15 text-emerald-300"
                        : ip.status === "warming"
                          ? "bg-sky-500/15 text-sky-300"
                          : "bg-rose-500/15 text-rose-300"
                    }`}
                  >
                    {ip.status}
                  </span>
                  <span className="text-[10px] text-zinc-400">
                    Rep {ip.reputation_score}/100 · SNDS {ip.snds_color.toUpperCase()}
                  </span>
                </div>
                {ip.warmup && (
                  <div className="mt-1 font-mono text-[11px] text-sky-300">
                    30-Day Warmup: Day {ip.warmup.current_day}/30 · Cap {ip.warmup.daily_cap_total.toLocaleString()}/day · Sent {ip.warmup.sent_today_total} · Overflow {ip.warmup.auto_overflow_enabled ? "ON" : "OFF"}
                  </div>
                )}
              </div>
              <div className="flex flex-wrap gap-1.5 font-mono text-[11px]">
                {ip.warmup && ip.warmup.status === "active" && (
                  <button
                    type="button"
                    onClick={() => void onAdvanceWarmup(ip.ip_address)}
                    className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300 hover:bg-sky-500/10"
                  >
                    +1 Warmup Day
                  </button>
                )}
                {ip.status !== "draining" && (
                  <button
                    type="button"
                    onClick={() => void onStatusChange(ip.ip_address, "draining")}
                    className="rounded border border-amber-500/40 px-2.5 py-1 text-amber-300 hover:bg-amber-500/10"
                  >
                    Drain → SES (MFA)
                  </button>
                )}
                {ip.status !== "warm" && (
                  <button
                    type="button"
                    onClick={() => void onStatusChange(ip.ip_address, "warm")}
                    className="rounded border border-emerald-500/40 px-2.5 py-1 text-emerald-300 hover:bg-emerald-500/10"
                  >
                    Mark Warm (MFA)
                  </button>
                )}
                {ip.status !== "blacklisted" && (
                  <button
                    type="button"
                    onClick={() => void onStatusChange(ip.ip_address, "blacklisted")}
                    className="rounded border border-rose-500/40 px-2.5 py-1 text-rose-300 hover:bg-rose-500/10"
                  >
                    Blacklist (MFA)
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Provision Dedicated IP */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Provision Dedicated IPv4 (Step-Up MFA)
          </h3>
          <form onSubmit={onProvision} className="space-y-3 text-xs">
            <input
              value={wsId}
              onChange={(e) => setWsId(e.target.value)}
              placeholder="Workspace ID"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <input
              value={ipAddr}
              onChange={(e) => setIpAddr(e.target.value)}
              placeholder="IPv4 Address (e.g. 203.0.113.45)"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <input
              value={ptrHost}
              onChange={(e) => setPtrHost(e.target.value)}
              placeholder="rDNS PTR Hostname"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <label className="flex items-center gap-2 text-zinc-300">
              <input type="checkbox" checked={autoOverflow} onChange={(e) => setAutoOverflow(e.target.checked)} />
              Enable automatic shared-pool overflow when daily warmup cap is reached
            </label>
            <button
              type="submit"
              className="rounded-lg bg-emerald-500 px-4 py-2 font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Provision IP &amp; Start 30-Day Warmup
            </button>
          </form>
        </section>

        {/* Live Concurrent RBL / DNSBL Watchdog */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Concurrent RBL / DNSBL Watchdog
          </h3>
          <form onSubmit={onRunRBL} className="space-y-3 text-xs">
            <div className="flex gap-2">
              <input
                value={rblTarget}
                onChange={(e) => setRblTarget(e.target.value)}
                placeholder="IPv4 or sending domain"
                className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <button
                type="submit"
                disabled={rblLoading}
                className="rounded-lg bg-sky-500 px-4 py-2 font-medium text-zinc-950 hover:bg-sky-400 disabled:opacity-50"
              >
                {rblLoading ? "Scanning..." : "Scan DNSBLs"}
              </button>
            </div>
            <label className="flex items-center gap-2 text-zinc-400">
              <input type="checkbox" checked={rblAutoDrain} onChange={(e) => setRblAutoDrain(e.target.checked)} />
              Auto-drain IPv4 to AWS SES immediately if listed
            </label>
          </form>

          {rblReport && (
            <div className="mt-4 rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px]">
              <div className="flex items-center justify-between">
                <span className="text-zinc-200">Target: {rblReport.target} ({rblReport.target_type})</span>
                <span className={rblReport.status === "clean" ? "text-emerald-400" : "text-rose-400"}>
                  {rblReport.status.toUpperCase()} ({rblReport.listed_count}/{rblReport.checked_lists} listed)
                </span>
              </div>
              <div className="mt-2 grid grid-cols-2 gap-1">
                {rblReport.hits.map((h) => (
                  <div key={h.provider} className={h.listed ? "text-rose-300" : "text-zinc-500"}>
                    {h.listed ? "✖" : "✓"} {h.provider} {h.return_code ? `(${h.return_code})` : ""}
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
