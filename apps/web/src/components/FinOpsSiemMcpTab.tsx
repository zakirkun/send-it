"use client";

import { useCallback, useEffect, useState } from "react";
import { formatCurrencyMinor } from "@/lib/httpClient";
import { useI18n } from "@/lib/i18n";
import {
  BillingForecast,
  exportSIEMAuditText,
  fetchBillingSelfServe,
  fetchMCPManifest,
  generateSelfServeEFaktur,
  saveSpendCap,
  saveTaxProfile,
  SpendCapPolicy,
  TaxProfile,
} from "@/lib/studioFinopsApi";

function fmtIDR(v: number) {
  return formatCurrencyMinor(v, "IDR");
}

export function FinOpsSiemMcpTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [forecast, setForecast] = useState<BillingForecast | null>(null);
  const [spendCap, setSpendCap] = useState<SpendCapPolicy | null>(null);
  const [taxProfile, setTaxProfile] = useState<TaxProfile | null>(null);
  const [efakturCSV, setEfakturCSV] = useState<string | null>(null);

  // SIEM Audit Export
  const [siemFormat, setSiemFormat] = useState<"csv" | "ndjson" | "cef">("cef");
  const [siemPreview, setSiemPreview] = useState<string>("");

  // MCP AI-Agent Manifest
  const [mcpManifest, setMcpManifest] = useState<Record<string, unknown> | null>(null);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const [finRes, mcpRes] = await Promise.all([
        fetchBillingSelfServe(apiKey),
        fetchMCPManifest(apiKey),
      ]);
      setForecast(finRes.forecast);
      setSpendCap(finRes.spend_cap);
      setTaxProfile(finRes.tax_profile);
      setMcpManifest(mcpRes);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load FinOps, SIEM & MCP");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onExportSIEM(fmt: "csv" | "ndjson" | "cef") {
    setErr(null);
    setSiemFormat(fmt);
    try {
      const raw = await exportSIEMAuditText(apiKey, fmt);
      setSiemPreview(raw || `(No workspace audit entries yet for ${fmt.toUpperCase()})`);
      setNotice(`Generated SIEM audit export (${fmt.toUpperCase()}).`);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "SIEM export failed");
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Self-Serve FinOps Forecast, PKP NPWP, SIEM Audit Export &amp; MCP AI Tools</h2>
        <p className="text-xs text-zinc-400">
          Project month-end IDR/USD bills with hard spend caps, manage your Indonesian 16-digit PKP NPWP for Coretax e-Faktur, export SIEM logs, and wire AI agents via MCP.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Billing Forecast KPIs */}
      {forecast && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              End-of-Month Usage &amp; Spend Forecast ({forecast.period_month} · Day {forecast.day_of_month}/30)
            </h3>
            <span className="font-mono text-xs text-emerald-300">
              Plan: {forecast.plan_code.toUpperCase()} ({forecast.currency})
            </span>
          </div>
          <div className="grid grid-cols-2 gap-3 font-mono text-xs sm:grid-cols-4">
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Projected Volume</div>
              <div className="mt-1 text-lg font-bold text-zinc-100">
                {forecast.projected_total_emails.toLocaleString()} / {forecast.included_emails.toLocaleString()}
              </div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Projected Total (incl. PPN)</div>
              <div className="mt-1 text-lg font-bold text-emerald-300">
                {forecast.currency === "IDR"
                  ? fmtIDR(forecast.projected_total_minor)
                  : `$${(forecast.projected_total_minor / 100).toFixed(2)}`}
              </div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 tabular-nums">
              <div className="text-zinc-500">
                {forecast.currency === "IDR" ? t("Projected PPN 11% Eff", "Estimasi PPN 11% Efektif") : t("Projected Tax (USD)", "Estimasi Pajak (USD)")}
              </div>
              <div className="mt-1 text-lg font-bold text-zinc-200">
                {formatCurrencyMinor(forecast.projected_tax_minor, forecast.currency)}
              </div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Spend Cap Utilization</div>
              <div className={`mt-1 text-lg font-bold ${forecast.cap_exceeded ? "text-rose-400" : forecast.cap_warning ? "text-amber-300" : "text-sky-300"}`}>
                {forecast.spend_cap_utilization_pct.toFixed(1)}%
              </div>
            </div>
          </div>
        </section>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Hard Monthly Spend Cap */}
        {spendCap && (
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Hard Monthly Spend Cap (Anti-Bill-Shock Guardrail)
            </h3>
            <div className="space-y-3">
              <label className="flex items-center gap-2 text-zinc-300">
                <input type="checkbox" checked={spendCap.enabled} onChange={(e) => setSpendCap({ ...spendCap, enabled: e.target.checked })} />
                Enable Hard Monthly Spend Cap
              </label>
              <div className="grid grid-cols-2 gap-2">
                <label className="text-zinc-400">
                  {spendCap.currency === "USD" ? "Hard Cap (USD $)" : "Hard Cap (IDR Rp)"}
                  <input
                    type="number"
                    step={spendCap.currency === "USD" ? "0.01" : "1000"}
                    value={spendCap.currency === "USD" ? Number((spendCap.hard_cap_minor / 100).toFixed(2)) : spendCap.hard_cap_minor}
                    onChange={(e) => {
                      const raw = Number(e.target.value) || 0;
                      setSpendCap({
                        ...spendCap,
                        hard_cap_minor: spendCap.currency === "USD" ? Math.round(raw * 100) : Math.round(raw),
                      });
                    }}
                    className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
                  />
                </label>
                <label className="text-zinc-400">
                  Alert Warning %
                  <input
                    type="number"
                    value={spendCap.alert_at_pct}
                    onChange={(e) => setSpendCap({ ...spendCap, alert_at_pct: Number(e.target.value) })}
                    className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
                  />
                </label>
              </div>
              <label className="flex items-center gap-2 text-zinc-400">
                <input type="checkbox" checked={spendCap.pause_broadcasts_on_cap} onChange={(e) => setSpendCap({ ...spendCap, pause_broadcasts_on_cap: e.target.checked })} />
                Auto-pause Broadcasts if cap reached (keeps Transactional OTPs live)
              </label>
              <button
                type="button"
                onClick={async () => {
                  setErr(null);
                  try {
                    await saveSpendCap(apiKey, spendCap);
                    setNotice("Saved Hard Monthly Spend Cap policy.");
                    await load();
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Failed to save spend cap");
                  }
                }}
                className="rounded-lg bg-emerald-500 px-4 py-1.5 font-medium text-zinc-950"
              >
                Save Spend Cap
              </button>
            </div>
          </section>
        )}

        {/* Indonesian PKP NPWP Tax Profile & Self-Serve Coretax e-Faktur */}
        {taxProfile && (
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Indonesian PKP NPWP Tax Profile &amp; Self-Serve Coretax e-Faktur
            </h3>
            <div className="space-y-2">
              <input value={taxProfile.company_legal_name} onChange={(e) => setTaxProfile({ ...taxProfile, company_legal_name: e.target.value })} placeholder="PT / CV Legal Name" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
              <div className="grid grid-cols-2 gap-2">
                <input value={taxProfile.npwp_16} onChange={(e) => setTaxProfile({ ...taxProfile, npwp_16: e.target.value })} placeholder="16-digit NPWP / NIK" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
                <input value={taxProfile.billing_email} onChange={(e) => setTaxProfile({ ...taxProfile, billing_email: e.target.value })} placeholder="finance@company.co.id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
              </div>
              <input value={taxProfile.tax_address} onChange={(e) => setTaxProfile({ ...taxProfile, tax_address: e.target.value })} placeholder="Registered Tax Address" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
              <label className="flex items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={Boolean(taxProfile.is_pkp)}
                  onChange={(e) => setTaxProfile({ ...taxProfile, is_pkp: e.target.checked })}
                />
                {t("Registered Indonesian PKP Entity (requires 15/16-digit NPWP)", "Pengusaha Kena Pajak / PKP (wajib NPWP 15/16 digit)")}
              </label>
              <div className="flex flex-wrap gap-2 pt-1">
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await saveTaxProfile(apiKey, taxProfile);
                      setNotice("Saved PKP NPWP Tax Profile.");
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Invalid NPWP");
                    }
                  }}
                  className="rounded-lg border border-zinc-700 px-3 py-1.5 text-zinc-200 hover:bg-zinc-800"
                >
                  Save PKP Profile
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      const ef = await generateSelfServeEFaktur(apiKey);
                      setEfakturCSV(ef.coretax_csv_row);
                      setNotice(`Exported Self-Serve Coretax e-Faktur ${ef.invoice_number} (Kode 04 · PPN ${fmtIDR(ef.ppn_terutang_idr)}).`);
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "e-Faktur export failed");
                    }
                  }}
                  className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-medium text-zinc-950"
                >
                  Export Coretax e-Faktur CSV
                </button>
              </div>
              {efakturCSV && (
                <pre className="mt-2 overflow-auto rounded bg-zinc-950 p-2 font-mono text-[11px] text-emerald-300">
                  {efakturCSV}
                </pre>
              )}
            </div>
          </section>
        )}
      </div>

      {/* SIEM Audit Log Exporter & MCP AI-Agent Tooling */}
      <div className="grid gap-6 lg:grid-cols-2">
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              SIEM Audit Log Exporter (SHA-256 Chain)
            </h3>
            <div className="flex gap-1.5 font-mono text-[11px]">
              {(["cef", "ndjson", "csv"] as const).map((fmt) => (
                <button
                  key={fmt}
                  type="button"
                  onClick={() => void onExportSIEM(fmt)}
                  className={`rounded border px-2.5 py-1 uppercase ${
                    siemFormat === fmt && siemPreview ? "border-emerald-500 bg-emerald-500/15 text-emerald-300" : "border-zinc-700 text-zinc-300"
                  }`}
                >
                  Export {fmt}
                </button>
              ))}
            </div>
          </div>
          <pre className="h-52 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] text-zinc-300">
            {siemPreview || "Click Export CEF (Splunk/QRadar), NDJSON (Datadog/Elastic), or CSV to generate your SHA-256 hash-chained SIEM export."}
          </pre>
        </section>

        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              MCP / AI-Agent Email Integration Manifest
            </h3>
            {mcpManifest && (
              <button
                type="button"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(JSON.stringify(mcpManifest, null, 2));
                    setNotice("Copied MCP AI-Agent JSON manifest to clipboard.");
                  } catch {
                    setErr("Clipboard permission denied; copy manually from preview box.");
                  }
                }}
                className="rounded border border-sky-500/40 px-2.5 py-1 font-mono text-[11px] text-sky-300"
              >
                Copy MCP JSON
              </button>
            )}
          </div>
          <pre className="h-52 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] text-sky-200">
            {mcpManifest ? JSON.stringify(mcpManifest, null, 2) : "Loading MCP tool manifest..."}
          </pre>
        </section>
      </div>
    </div>
  );
}
