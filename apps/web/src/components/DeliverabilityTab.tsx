"use client";

import { useCallback, useEffect, useState } from "react";
import {
  advanceIPWarmup,
  checkRBL,
  DMARCSummary,
  drainIP,
  fetchReputation,
  ingestDMARCRUA,
  IPPoolEntry,
  listDMARCReports,
  listIPPools,
  provisionDedicatedIP,
  RBLReport,
  ReputationSnapshot,
} from "@/lib/api";

const SAMPLE_DMARC_XML = `<?xml version="1.0" encoding="UTF-8"?>
<feedback>
  <report_metadata><org_name>google.com</org_name><report_id>gmail-2026-12-17</report_id></report_metadata>
  <policy_published><domain>acme.co.id</domain><p>quarantine</p><adkim>r</adkim><aspf>r</aspf></policy_published>
  <record>
    <row><source_ip>198.51.100.10</source_ip><count>1840</count>
      <policy_evaluated><disposition>none</disposition><dkim>pass</dkim><spf>pass</spf></policy_evaluated>
    </row>
  </record>
  <record>
    <row><source_ip>203.0.113.99</source_ip><count>60</count>
      <policy_evaluated><disposition>quarantine</disposition><dkim>fail</dkim><spf>fail</spf></policy_evaluated>
    </row>
  </record>
</feedback>`;

export function DeliverabilityTab({ apiKey }: { apiKey: string }) {
  const [pools, setPools] = useState<IPPoolEntry[]>([]);
  const [dmarcList, setDmarcList] = useState<DMARCSummary[]>([]);
  const [rep, setRep] = useState<ReputationSnapshot | null>(null);

  const [newIP, setNewIP] = useState("203.0.113.45");
  const [newPTR, setNewPTR] = useState("mail.acme.co.id");
  const [rblTarget, setRblTarget] = useState("198.51.100.10");
  const [rblReport, setRblReport] = useState<RBLReport | null>(null);
  const [dmarcXml, setDmarcXml] = useState(SAMPLE_DMARC_XML);
  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [pRes, dRes, rRes] = await Promise.all([
        listIPPools(apiKey),
        listDMARCReports(apiKey),
        fetchReputation(apiKey),
      ]);
      setPools(pRes.items ?? []);
      setDmarcList(dRes.items ?? []);
      setRep(rRes);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load deliverability telemetry");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onProvisionIP(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setErr(null);
    try {
      await provisionDedicatedIP(apiKey, newIP, newPTR);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "IP provisioning failed");
    } finally {
      setBusy(false);
    }
  }

  async function onRBLScan(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await checkRBL(apiKey, rblTarget);
      setRblReport(res);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "RBL check failed");
    } finally {
      setBusy(false);
    }
  }

  async function onIngestDMARC(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      await ingestDMARCRUA(apiKey, dmarcXml);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "DMARC XML parse failed");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      {/* Reputation & Google/Yahoo 0.3% Compliance Strip */}
      {rep && (
        <section className="grid grid-cols-2 gap-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 font-mono text-xs sm:grid-cols-4">
          <div>
            <div className="text-zinc-500">Complaint Rate</div>
            <div className="mt-1 text-lg text-zinc-100">{rep.complaint_rate_pct.toFixed(3)}%</div>
          </div>
          <div>
            <div className="text-zinc-500">Hard Bounce Rate</div>
            <div className="mt-1 text-lg text-zinc-100">{rep.bounce_rate_pct.toFixed(2)}%</div>
          </div>
          <div>
            <div className="text-zinc-500">Google / Yahoo (&lt;0.3%)</div>
            <div className={`mt-1 text-sm font-bold ${rep.google_yahoo_compliant ? "text-emerald-400" : "text-rose-400"}`}>
              {rep.google_yahoo_compliant ? "COMPLIANT" : "NON-COMPLIANT"}
            </div>
          </div>
          <div>
            <div className="text-zinc-500">FBL Circuit Breaker</div>
            <div className={`mt-1 text-sm font-bold ${rep.circuit_breaker_tripped ? "text-rose-400" : "text-emerald-400"}`}>
              {rep.circuit_breaker_tripped ? "TRIPPED" : "NOMINAL"}
            </div>
          </div>
        </section>
      )}

      {/* Dedicated IP Pools & 30-Day Automated Warmup */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Hybrid KumoMTA IP Pools &amp; Automated 30-Day IP Warmup
        </h3>
        <form onSubmit={onProvisionIP} className="mb-4 flex flex-wrap gap-2">
          <input
            value={newIP}
            onChange={(e) => setNewIP(e.target.value)}
            placeholder="Dedicated IPv4 (e.g. 203.0.113.45)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <input
            value={newPTR}
            onChange={(e) => setNewPTR(e.target.value)}
            placeholder="rDNS / PTR Hostname"
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <button
            type="submit"
            disabled={busy}
            className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Provision Dedicated IP
          </button>
        </form>

        <div className="space-y-3 font-mono text-xs">
          {pools.map((ip) => (
            <div
              key={ip.ip_address}
              className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3.5"
            >
              <div>
                <div className="text-zinc-100">
                  {ip.ip_address}{" "}
                  <span className="text-zinc-500">({ip.ptr_hostname})</span>{" "}
                  <span className="ml-2 rounded bg-zinc-800 px-2 py-0.5 text-[11px] text-zinc-300">
                    {ip.pool_name}
                  </span>
                </div>
                <div className="mt-1 text-zinc-400">
                  Status: <span className="text-emerald-300">{ip.status}</span> · Rep: {ip.reputation_score}/100 ·
                  SNDS: {ip.snds_color}
                  {ip.warmup && (
                    <>
                      {" "}
                      · Warmup Day {ip.warmup.current_day}/30 (Cap: {ip.warmup.daily_cap_total.toLocaleString()}/day —
                      Gmail {ip.warmup.isp_daily_caps.google}, MS {ip.warmup.isp_daily_caps.microsoft})
                    </>
                  )}
                </div>
              </div>
              <div className="flex gap-2">
                {ip.warmup && ip.warmup.status === "active" && (
                  <button
                    type="button"
                    onClick={async () => {
                      await advanceIPWarmup(apiKey, ip.ip_address);
                      await load();
                    }}
                    className="rounded border border-emerald-500/40 bg-emerald-500/15 px-2.5 py-1 text-emerald-300 hover:bg-emerald-500/25"
                  >
                    Advance Warmup Day
                  </button>
                )}
                <button
                  type="button"
                  onClick={async () => {
                    await drainIP(apiKey, ip.ip_address);
                    await load();
                  }}
                  className="rounded border border-zinc-700 px-2.5 py-1 text-zinc-400 hover:text-amber-300"
                >
                  Drain to SES
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* RBL Watchdog */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            RBL Blacklist Watchdog (DNSBL / DBL)
          </h3>
          <form onSubmit={onRBLScan} className="mb-3 flex gap-2">
            <input
              value={rblTarget}
              onChange={(e) => setRblTarget(e.target.value)}
              placeholder="IPv4 or Domain"
              className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
            />
            <button
              type="submit"
              disabled={busy}
              className="rounded-lg bg-zinc-100 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
            >
              Scan RBLs
            </button>
          </form>
          {rblReport && (
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs">
              <div className="mb-2 flex justify-between">
                <span className="text-zinc-200">{rblReport.target}</span>
                <span className={rblReport.listed_count === 0 ? "text-emerald-400" : "text-rose-400"}>
                  {rblReport.status.toUpperCase()} ({rblReport.listed_count}/{rblReport.checked_lists})
                </span>
              </div>
              <div className="space-y-1 text-[11px] text-zinc-400">
                {rblReport.hits.map((h) => (
                  <div key={h.provider} className="flex justify-between">
                    <span>{h.provider}</span>
                    <span className={h.listed ? "text-rose-400" : "text-emerald-500"}>
                      {h.listed ? `LISTED (${h.return_code})` : "clean"}
                    </span>
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        {/* DMARC RUA XML Analyzer */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-7">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            DMARC RUA XML Analyzer (RFC 7489)
          </h3>
          <form onSubmit={onIngestDMARC} className="space-y-2.5">
            <textarea
              rows={5}
              value={dmarcXml}
              onChange={(e) => setDmarcXml(e.target.value)}
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-[11px] text-zinc-200"
            />
            <button
              type="submit"
              disabled={busy}
              className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Parse DMARC RUA XML
            </button>
          </form>

          {dmarcList.length > 0 && (
            <div className="mt-4 space-y-2 font-mono text-xs">
              {dmarcList.map((d) => (
                <div key={d.report_id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                  <div className="flex justify-between text-zinc-100">
                    <span>
                      {d.domain} <span className="text-zinc-500">via {d.reporter_org}</span>
                    </span>
                    <span className="text-emerald-400">
                      {d.aligned_pass_rate_pct.toFixed(1)}% Aligned ({d.total_messages} msgs · p={d.policy})
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
