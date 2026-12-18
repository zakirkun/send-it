"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AdminBillingRow,
  adminGenerateEFaktur,
  adminOverrideSubscription,
  CoreTaxEFakturResult,
  fetchAdminBillingOverview,
  StepUpMFARequiredError,
} from "@/lib/adminApi";
import { formatCurrencyMinor } from "@/lib/httpClient";

function formatIDR(amount: number) {
  return `Rp ${amount.toLocaleString("id-ID")}`;
}

function formatUSD(cents: number) {
  return `$${(cents / 100).toLocaleString("en-US", { minimumFractionDigits: 2 })}`;
}

export function BillingOpsPanel({
  token,
  onStepUpRequired,
}: {
  token: string;
  onStepUpRequired: () => void;
}) {
  const [summary, setSummary] = useState({
    mrrIDR: 0,
    ppnIDR: 0,
    mrrUSDCents: 0,
    chargebacks: 0,
  });
  const [rows, setRows] = useState<AdminBillingRow[]>([]);

  // Plan Override Form
  const [ovWs, setOvWs] = useState("ws_dev_default");
  const [ovPlan, setOvPlan] = useState("growth");
  const [ovCurr, setOvCurr] = useState("IDR");
  const [ovGw, setOvGw] = useState("midtrans");
  const [ovStatus, setOvStatus] = useState("active");
  const [ovReason, setOvReason] = useState("Enterprise contract upgrade");

  // Indonesia Coretax e-Faktur Generator (PMK 131/2024)
  const [efWs, setEfWs] = useState("ws_dev_default");
  const [efInv, setEfInv] = useState("INV-2026-0001");
  const [efNPWP, setEfNPWP] = useState("0123456789012345");
  const [efName, setEfName] = useState("PT Nusantara Digital Indonesia");
  const [efHarga, setEfHarga] = useState(749000);
  const [efResult, setEfResult] = useState<CoreTaxEFakturResult | null>(null);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchAdminBillingOverview(token);
      setSummary({
        mrrIDR: res.total_mrr_idr ?? 0,
        ppnIDR: res.total_ppn_idr ?? 0,
        mrrUSDCents: res.total_mrr_usd_cents ?? 0,
        chargebacks: res.chargeback_frozen ?? 0,
      });
      setRows(res.workspaces ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Billing Ops");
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
    setErr(e instanceof Error ? e.message : "Billing action failed");
  }

  async function onOverride(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const res = await adminOverrideSubscription(token, ovWs, {
        plan_code: ovPlan,
        currency: ovCurr,
        gateway: ovGw,
        status: ovStatus,
        reason: ovReason,
      });
      setNotice(
        res.auto_frozen
          ? `Subscription updated to ${res.subscription.status} — workspace ${ovWs} AUTO-FROZEN due to chargeback hold.`
          : `Updated ${ovWs} to ${res.subscription.plan_code} (${res.subscription.currency}/${res.subscription.gateway}) [${res.subscription.status}].`
      );
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onGenerateEFaktur(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const res = await adminGenerateEFaktur(token, {
        workspace_id: efWs,
        invoice_number: efInv,
        buyer_npwp: efNPWP,
        buyer_name: efName,
        harga_jual_idr: Number(efHarga),
      });
      setEfResult(res);
      setNotice(`Generated Coretax e-Faktur ${res.invoice_number} (Kode 04 · 11% effective PPN = ${formatIDR(res.ppn_terutang_idr)}).`);
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Revenue, Dual-Currency Billing &amp; Indonesia Coretax e-Faktur</h2>
        <p className="text-xs text-zinc-400">
          IDR (Midtrans/Xendit + PMK 131/2024 11% effective PPN) &amp; USD (Stripe) oversight, chargeback auto-freeze, and PKP Faktur Pajak exports.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      <div className="grid grid-cols-2 gap-3 font-mono text-xs sm:grid-cols-4">
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Active IDR MRR</div>
          <div className="mt-1 text-lg font-bold text-emerald-300">{formatIDR(summary.mrrIDR)}</div>
        </div>
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">PPN 11% Effective</div>
          <div className="mt-1 text-lg font-bold text-zinc-100">{formatIDR(summary.ppnIDR)}</div>
        </div>
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Active USD MRR</div>
          <div className="mt-1 text-lg font-bold text-sky-300">{formatUSD(summary.mrrUSDCents)}</div>
        </div>
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
          <div className="text-zinc-500">Chargeback Holds</div>
          <div className="mt-1 text-lg font-bold text-rose-300">{summary.chargebacks}</div>
        </div>
      </div>

      {/* Workspace Billing Ledger */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Workspace Subscriptions &amp; Usage Meters ({rows.length})
        </h3>
        <div className="space-y-2 font-mono text-xs">
          {rows.map((r) => (
            <div key={r.workspace_id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <span className="font-semibold text-zinc-100">{r.workspace_id}</span>
                <span className="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-emerald-300">
                  {r.subscription.plan_code.toUpperCase()} · {r.subscription.currency} ({r.subscription.gateway})
                </span>
                <span
                  className={`ml-2 rounded px-1.5 py-0.5 text-[10px] ${
                    r.subscription.status === "active"
                      ? "bg-emerald-500/15 text-emerald-300"
                      : "bg-rose-500/20 text-rose-300"
                  }`}
                >
                  {r.subscription.status}
                </span>
                {r.auto_frozen && (
                  <span className="ml-2 rounded bg-rose-500/25 px-1.5 py-0.5 text-[10px] text-rose-200">
                    SENDING FROZEN
                  </span>
                )}
                <div className="mt-1 text-[11px] text-zinc-500">
                  Period {r.usage.period_month} · TX {r.usage.tx_emails_sent} · MKT {r.usage.mkt_emails_sent} · Verifies {r.usage.verifications_run}
                </div>
              </div>
              <div className="text-right">
                <div className="font-semibold text-zinc-100">
                  {r.invoice.currency === "IDR" ? formatIDR(r.invoice.total_minor) : formatUSD(r.invoice.total_minor)}
                </div>
                <div className="text-[10px] text-zinc-500">
                  Sub {formatCurrencyMinor(r.invoice.subtotal_minor, r.invoice.currency)}
                  {r.invoice.tax_minor > 0 ? ` + Tax ${formatCurrencyMinor(r.invoice.tax_minor, r.invoice.currency)}` : ""}
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Subscription & Chargeback Override */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Override Plan / Trigger Chargeback Freeze (Step-Up MFA)
          </h3>
          <form onSubmit={onOverride} className="space-y-3 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input
                value={ovWs}
                onChange={(e) => setOvWs(e.target.value)}
                placeholder="workspace_id"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <select
                value={ovPlan}
                onChange={(e) => setOvPlan(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="free">free (Sandbox)</option>
                <option value="starter">starter</option>
                <option value="growth">growth (Pro)</option>
                <option value="scale">scale</option>
              </select>
            </div>
            <div className="grid grid-cols-3 gap-2">
              <select
                value={ovCurr}
                onChange={(e) => setOvCurr(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="IDR">IDR</option>
                <option value="USD">USD</option>
              </select>
              <select
                value={ovGw}
                onChange={(e) => setOvGw(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="midtrans">midtrans</option>
                <option value="xendit">xendit</option>
                <option value="stripe">stripe</option>
              </select>
              <select
                value={ovStatus}
                onChange={(e) => setOvStatus(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="active">active</option>
                <option value="grace_period">grace_period</option>
                <option value="past_due">past_due</option>
                <option value="chargeback_frozen">chargeback_frozen (Auto-Freeze)</option>
              </select>
            </div>
            <input
              value={ovReason}
              onChange={(e) => setOvReason(e.target.value)}
              placeholder="Audit justification / ticket reference"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
            />
            <button
              type="submit"
              className="rounded-lg bg-amber-400 px-4 py-2 font-medium text-zinc-950 hover:bg-amber-300"
            >
              Apply Subscription Override (MFA)
            </button>
          </form>
        </section>

        {/* Indonesia Coretax e-Faktur Export */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Indonesia Coretax e-Faktur Export (PMK 131/2024 · MFA)
          </h3>
          <form onSubmit={onGenerateEFaktur} className="space-y-3 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input
                value={efWs}
                onChange={(e) => setEfWs(e.target.value)}
                placeholder="workspace_id"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={efInv}
                onChange={(e) => setEfInv(e.target.value)}
                placeholder="Invoice Number"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </div>
            <div className="grid grid-cols-2 gap-2">
              <input
                value={efNPWP}
                onChange={(e) => setEfNPWP(e.target.value)}
                placeholder="16-digit Buyer NPWP / NIK"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                type="number"
                value={efHarga}
                onChange={(e) => setEfHarga(Number(e.target.value))}
                placeholder="Harga Jual (IDR)"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
            </div>
            <input
              value={efName}
              onChange={(e) => setEfName(e.target.value)}
              placeholder="PKP Buyer Legal Name"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
            />
            <button
              type="submit"
              className="rounded-lg bg-emerald-500 px-4 py-2 font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Generate Coretax CSV (Kode 04 · 11% Effective)
            </button>
          </form>

          {efResult && (
            <div className="mt-4 rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 font-mono text-[11px] text-emerald-100">
              <div>Kode Transaksi: {efResult.kode_transaksi} · NPWP: {efResult.buyer_npwp_16}</div>
              <div>
                Harga Jual: {formatIDR(efResult.harga_jual_idr)} · DPP Nilai Lain (11/12): {formatIDR(efResult.dpp_nilai_lain_idr)}
              </div>
              <div>
                PPN 12% (11% eff): {formatIDR(efResult.ppn_terutang_idr)} · Grand Total: {formatIDR(efResult.grand_total_idr)}
              </div>
              <pre className="mt-2 overflow-auto rounded bg-zinc-950 p-2 text-emerald-300">{efResult.coretax_csv_row}</pre>
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
