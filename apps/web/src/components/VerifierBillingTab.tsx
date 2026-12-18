"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import {
  BillingSummary,
  fetchBillingSummary,
  updateSubscription,
  verifyBulkEmails,
  verifyEmail,
  VerifyEmailResult,
} from "@/lib/api";
import { formatCurrencyMinor } from "@/lib/httpClient";
import { useI18n } from "@/lib/i18n";

export function VerifierBillingTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [emailInput, setEmailInput] = useState("budi.santoso@gmial.com");
  const [bulkInput, setBulkInput] = useState("budi@gmail.com\nthrowaway@mailinator.com\nadmin@acme.co.id");
  const [smtpProbe, setSmtpProbe] = useState(false);
  const [verifyRes, setVerifyRes] = useState<VerifyEmailResult | null>(null);
  const [bulkRes, setBulkRes] = useState<VerifyEmailResult[]>([]);
  const [billing, setBilling] = useState<BillingSummary | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const loadBilling = useCallback(async () => {
    try {
      const b = await fetchBillingSummary(apiKey);
      setBilling(b);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load billing summary");
    }
  }, [apiKey]);

  useEffect(() => {
    void loadBilling();
  }, [loadBilling]);

  async function onVerify(e: React.FormEvent) {
    e.preventDefault();
    if (!emailInput.trim()) return;
    setBusy(true);
    setErr(null);
    try {
      const res = await verifyEmail(apiKey, emailInput.trim(), smtpProbe);
      setVerifyRes(res);
      await loadBilling();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Verification failed");
    } finally {
      setBusy(false);
    }
  }

  function formatMoney(currency: string, minor: number) {
    return formatCurrencyMinor(minor, currency);
  }

  async function onVerifyBulk() {
    const emails = bulkInput
      .split(/[\n,;]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (emails.length === 0) return;
    setBusy(true);
    setErr(null);
    try {
      const res = await verifyBulkEmails(apiKey, emails, smtpProbe);
      setBulkRes(res.results ?? []);
      setNotice(t(`Verified ${res.total} mailboxes.`, `Berhasil memverifikasi ${res.total} alamat email.`));
      await loadBilling();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Bulk verification failed");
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
      {notice && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">
          {notice}
        </div>
      )}

      {/* Deep Email Verifier */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Deep Email Verifier (Syntax · Typo · DEA · Role · MX · Optional SMTP RCPT-TO &amp; Catch-All)
        </h3>
        <form onSubmit={onVerify} className="flex flex-wrap items-center gap-3">
          <input
            value={emailInput}
            onChange={(e) => setEmailInput(e.target.value)}
            placeholder="test@example.com"
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
          />
          <label className="flex items-center gap-1.5 text-xs text-zinc-300">
            <input
              type="checkbox"
              checked={smtpProbe}
              onChange={(e) => setSmtpProbe(e.target.checked)}
            />
            Live Port-25 SMTP Probe
          </label>
          <button
            type="submit"
            disabled={busy}
            className="rounded-lg bg-emerald-500 px-4 py-2 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Verify Mailbox
          </button>
        </form>

        {verifyRes && (
          <div className="mt-4 rounded-lg border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-sm text-zinc-100">{verifyRes.email}</span>
              <span
                className={`rounded px-2.5 py-1 uppercase ${
                  verifyRes.verdict === "deliverable"
                    ? "bg-emerald-500/20 text-emerald-300"
                    : verifyRes.verdict === "risky"
                      ? "bg-amber-500/20 text-amber-300"
                      : "bg-rose-500/20 text-rose-300"
                }`}
              >
                {verifyRes.verdict} (Risk {verifyRes.risk_score}/100 · RFC {verifyRes.rfc_status_code})
              </span>
            </div>
            {verifyRes.did_you_mean && (
              <div className="mt-2 text-amber-300">Did you mean: {verifyRes.did_you_mean}?</div>
            )}
            <div className="mt-3 flex flex-wrap gap-3 text-zinc-400">
              <span>Syntax: {String(verifyRes.checks.syntax_valid)}</span>
              <span>MX: {String(verifyRes.checks.mx_valid)} {verifyRes.mx_host ? `(${verifyRes.mx_host})` : ""}</span>
              <span>Disposable: {String(verifyRes.checks.is_disposable)}</span>
              <span>Role: {String(verifyRes.checks.is_role_account)}</span>
              <span>Catch-All: {String(verifyRes.checks.is_catch_all)}</span>
            </div>
          </div>
        )}

        {/* Bulk Verification (/v1/verify/bulk) */}
        <div className="mt-4 border-t border-zinc-800 pt-4">
          <div className="mb-2 flex items-center justify-between text-xs">
            <span className="font-medium text-zinc-300">
              {t("Bulk Mailbox Verification (POST /v1/verify/bulk)", "Verifikasi Email Massal (POST /v1/verify/bulk)")}
            </span>
            <button
              type="button"
              disabled={busy}
              onClick={() => void onVerifyBulk()}
              className="rounded-md border border-emerald-500/40 bg-emerald-500/15 px-3 py-1 text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-50"
            >
              {t("Verify List", "Verifikasi Daftar")}
            </button>
          </div>
          <textarea
            rows={3}
            value={bulkInput}
            onChange={(e) => setBulkInput(e.target.value)}
            className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-xs text-zinc-100"
          />
          {bulkRes.length > 0 && (
            <div className="mt-2 divide-y divide-zinc-800/70 rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs">
              {bulkRes.map((r, i) => (
                <div key={`${r.email}-${i}`} className="flex items-center justify-between py-1.5">
                  <span className="text-zinc-200">{r.email}</span>
                  <span
                    className={
                      r.verdict === "deliverable"
                        ? "text-emerald-300"
                        : r.verdict === "risky"
                          ? "text-amber-300"
                          : "text-rose-300"
                    }
                  >
                    {r.verdict} (Risk {r.risk_score})
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      </section>

      {/* Dual-Currency Billing & Usage Metering */}
      {billing && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <div>
              <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Dual-Currency Billing &amp; Real-Time Usage ({billing.usage.period_month})
              </h3>
              <p className="mt-1 text-xs text-zinc-400">
                Active Plan: <strong className="uppercase text-zinc-200">{billing.subscription.plan_code}</strong> ·
                Gateway: <strong className="uppercase text-emerald-300">{billing.subscription.gateway}</strong> ({billing.subscription.currency})
              </p>
            </div>
            <div className="flex flex-wrap gap-2 text-xs">
              {(["free", "starter", "growth", "scale"] as const).map((p) => (
                <button
                  key={p}
                  type="button"
                  disabled={busy}
                  onClick={async () => {
                    setBusy(true);
                    setErr(null);
                    try {
                      await updateSubscription(apiKey, p, billing.subscription.currency, billing.subscription.gateway);
                      setNotice(`Switched plan to ${p.toUpperCase()}.`);
                      await loadBilling();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Failed to update subscription");
                    } finally {
                      setBusy(false);
                    }
                  }}
                  className={`rounded-md border px-2.5 py-1 capitalize ${
                    billing.subscription.plan_code === p
                      ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                      : "border-zinc-700 text-zinc-400"
                  }`}
                >
                  {p}
                </button>
              ))}
              <Link
                href="/pricing"
                className="rounded-md border border-zinc-700 px-2.5 py-1 text-zinc-300 hover:border-emerald-500/40 hover:text-emerald-300"
              >
                {t("Enterprise & Full Pricing", "Enterprise & Daftar Harga")}
              </Link>
              {(["midtrans", "xendit", "stripe"] as const).map((gw) => {
                const cur = gw === "stripe" ? "USD" : "IDR";
                const active = billing.subscription.gateway === gw && billing.subscription.currency === cur;
                return (
                  <button
                    key={gw}
                    type="button"
                    disabled={busy}
                    onClick={async () => {
                      setBusy(true);
                      setErr(null);
                      try {
                        await updateSubscription(apiKey, billing.subscription.plan_code, cur, gw);
                        setNotice(`Switched billing gateway to ${gw.toUpperCase()} (${cur}).`);
                        await loadBilling();
                      } catch (ex) {
                        setErr(ex instanceof Error ? ex.message : "Failed to switch gateway");
                      } finally {
                        setBusy(false);
                      }
                    }}
                    className={`rounded-md border px-2.5 py-1 font-mono uppercase ${
                      active
                        ? "border-emerald-500 bg-emerald-500/20 text-emerald-300"
                        : "border-zinc-700 text-zinc-300 hover:bg-zinc-800"
                    }`}
                  >
                    {gw} ({cur})
                  </button>
                );
              })}
            </div>
          </div>

          <div className="grid grid-cols-2 gap-3 font-mono text-xs sm:grid-cols-4">
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Transactional Sent</div>
              <div className="mt-1 text-lg text-zinc-100">{billing.usage.tx_emails_sent}</div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Broadcast Sent</div>
              <div className="mt-1 text-lg text-zinc-100">{billing.usage.mkt_emails_sent}</div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Guard Pre-Checks</div>
              <div className="mt-1 text-lg text-zinc-100">{billing.usage.guard_checks_run}</div>
            </div>
            <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div className="text-zinc-500">Mailbox Verifications</div>
              <div className="mt-1 text-lg text-zinc-100">{billing.usage.verifications_run}</div>
            </div>
          </div>

          <div className="mt-4 rounded-lg border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs">
            <div className="flex justify-between py-1 text-zinc-400">
              <span>Plan Subtotal ({billing.invoice_preview.plan_code})</span>
              <span>{formatMoney(billing.invoice_preview.currency, billing.invoice_preview.subtotal_minor)}</span>
            </div>
            <div className="flex justify-between py-1 text-zinc-400">
              <span>Overage ({billing.invoice_preview.overage_emails} emails)</span>
              <span>{formatMoney(billing.invoice_preview.currency, billing.invoice_preview.overage_minor)}</span>
            </div>
            <div className="flex justify-between py-1 text-zinc-400">
              <span>{billing.invoice_preview.tax_label}</span>
              <span>{formatMoney(billing.invoice_preview.currency, billing.invoice_preview.tax_minor)}</span>
            </div>
            <div className="mt-2 flex justify-between border-t border-zinc-800 pt-2 text-sm font-bold text-emerald-300">
              <span>Estimated Cycle Total</span>
              <span>{formatMoney(billing.invoice_preview.currency, billing.invoice_preview.total_minor)}</span>
            </div>
          </div>
        </section>
      )}
    </div>
  );
}
