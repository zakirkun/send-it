"use client";

import { useCallback, useEffect, useState } from "react";
import {
  BrandCheckResult,
  checkBrandLookalike,
  decideKYCApplication,
  KYCApplicationItem,
  listKYCApplications,
  StepUpMFARequiredError,
  submitKYCApplication,
} from "@/lib/adminApi";

export function KycVettingPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [filter, setFilter] = useState("all");
  const [items, setItems] = useState<KYCApplicationItem[]>([]);
  const [reviewNote, setReviewNote] = useState("Verified corporate NIB/NPWP and domain ownership");

  // Live Brand Lookalike Tester
  const [brandDomain, setBrandDomain] = useState("mand1ri-verifikasi.co.id");
  const [brandResult, setBrandResult] = useState<BrandCheckResult | null>(null);

  // Simulate KYC Signup Scoring
  const [simWs, setSimWs] = useState("ws_merchant_id");
  const [simCompany, setSimCompany] = useState("PT Garudapay Teknologi");
  const [simEmail, setSimEmail] = useState("ops@garudapay.co.id");
  const [simDomain, setSimDomain] = useState("mail.garudapay.co.id");
  const [simTax, setSimTax] = useState("0987654321098765");
  const [simVPN, setSimVPN] = useState(false);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await listKYCApplications(token, filter === "all" ? "" : filter);
      setItems(res.items ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load KYC queue");
    }
  }, [token, filter]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "KYC action failed");
  }

  async function onDecide(id: string, decision: "approve" | "request_info" | "reject_ban", tier?: string) {
    setErr(null);
    setNotice(null);
    try {
      const updated = await decideKYCApplication(token, id, {
        decision,
        target_tier: tier,
        note: reviewNote,
      });
      setNotice(`KYC ${id} updated to ${updated.status}${updated.graduated_tier ? ` (Graduated → ${updated.graduated_tier})` : ""}.`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onBrandTest(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    try {
      const res = await checkBrandLookalike(token, brandDomain);
      setBrandResult(res);
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onSimulateKYC(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    try {
      const created = await submitKYCApplication(token, {
        workspace_id: simWs,
        company_name: simCompany,
        signup_email: simEmail,
        sending_domain: simDomain,
        country: "ID",
        payment_bin_country: "ID",
        tax_id_number: simTax,
        is_vpn_or_tor: simVPN,
        domain_age_days: 180,
        expected_monthly_volume: 100000,
        use_case: "transactional",
      });
      setNotice(`Scored KYC ${created.id}: Fraud Score ${created.fraud_score}/100 (${created.risk_level.toUpperCase()}).`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Tenant KYC, Signup Fraud Scoring &amp; Brand Lookalike Guard</h2>
        <p className="text-xs text-zinc-400">
          Proactive onboarding vetting (0–100 risk engine), Indonesian &amp; global brand homoglyph detection, T0→T2/T3 graduation, and fingerprint bans.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* KYC Vetting Queue */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex gap-1.5 font-mono text-[11px]">
            {["all", "pending_review", "approved_graduated", "more_info_requested", "rejected_banned"].map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setFilter(st)}
                className={`rounded border px-2 py-1 ${
                  filter === st ? "border-emerald-500 bg-emerald-500/15 text-emerald-300" : "border-zinc-800 bg-zinc-950 text-zinc-400"
                }`}
              >
                {st}
              </button>
            ))}
          </div>
          <input
            value={reviewNote}
            onChange={(e) => setReviewNote(e.target.value)}
            placeholder="Decision audit note..."
            className="w-72 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 text-xs text-zinc-100"
          />
        </div>

        <div className="space-y-3 text-xs">
          {items.map((k) => (
            <div key={k.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-4">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="flex flex-wrap items-center gap-2 font-mono">
                    <span className="font-semibold text-zinc-100">{k.company_name}</span>
                    <span className="text-zinc-400">({k.workspace_id})</span>
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-bold ${
                        k.fraud_score >= 70
                          ? "bg-rose-500/25 text-rose-300"
                          : k.fraud_score >= 30
                            ? "bg-amber-500/20 text-amber-300"
                            : "bg-emerald-500/20 text-emerald-300"
                      }`}
                    >
                      RISK {k.fraud_score}/100 ({k.risk_level.toUpperCase()})
                    </span>
                    {k.lookalike_brand && (
                      <span className="rounded bg-rose-500 px-1.5 py-0.5 text-[10px] font-bold text-zinc-950">
                        LOOKALIKE: {k.lookalike_brand.toUpperCase()}
                      </span>
                    )}
                    <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">{k.status}</span>
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-zinc-400">
                    Domain: <strong className="text-zinc-200">{k.sending_domain}</strong> · Email: {k.signup_email} · Tax ID: {k.tax_id_number || "MISSING"} · Country/BIN: {k.country}/{k.payment_bin_country}
                  </div>
                  {k.risk_signals && k.risk_signals.length > 0 && (
                    <ul className="mt-2 list-disc pl-5 font-mono text-[11px] text-amber-300">
                      {k.risk_signals.map((sig, i) => (
                        <li key={i}>{sig}</li>
                      ))}
                    </ul>
                  )}
                </div>

                <div className="flex flex-wrap gap-1.5 font-mono text-[11px]">
                  <button
                    type="button"
                    onClick={() => void onDecide(k.id, "approve", "T2")}
                    className="rounded bg-emerald-500 px-2.5 py-1.5 font-semibold text-zinc-950 hover:bg-emerald-400"
                  >
                    Approve → T2 (MFA)
                  </button>
                  <button
                    type="button"
                    onClick={() => void onDecide(k.id, "request_info")}
                    className="rounded border border-amber-500/40 px-2.5 py-1.5 text-amber-300 hover:bg-amber-500/10"
                  >
                    Request Info
                  </button>
                  <button
                    type="button"
                    onClick={() => void onDecide(k.id, "reject_ban")}
                    className="rounded bg-rose-500/90 px-2.5 py-1.5 font-semibold text-zinc-950 hover:bg-rose-400"
                  >
                    Reject &amp; Ban (MFA)
                  </button>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Brand Impersonation / Lookalike Tester */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Brand Impersonation &amp; Homoglyph Lookalike Scanner
          </h3>
          <form onSubmit={onBrandTest} className="flex gap-2 text-xs">
            <input
              value={brandDomain}
              onChange={(e) => setBrandDomain(e.target.value)}
              placeholder="e.g. g00gle-security.net or bca-verifikasi.xyz"
              className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <button type="submit" className="rounded-lg bg-sky-500 px-4 py-2 font-medium text-zinc-950">
              Scan Domain
            </button>
          </form>
          {brandResult && (
            <div
              className={`mt-3 rounded-lg border p-3 font-mono text-xs ${
                brandResult.is_lookalike
                  ? "border-rose-500/50 bg-rose-500/10 text-rose-200"
                  : "border-emerald-500/40 bg-emerald-500/10 text-emerald-200"
              }`}
            >
              <div className="font-semibold">
                {brandResult.is_lookalike
                  ? `ALERT: Lookalike of "${brandResult.matched_brand}" (+${brandResult.risk_score} risk)`
                  : "CLEAN: No brand impersonation detected"}
              </div>
              <div className="mt-1 text-[11px]">{brandResult.reason}</div>
            </div>
          )}
        </section>

        {/* Submit / Score New KYC Signup */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Score New Tenant Signup (Risk Engine)
          </h3>
          <form onSubmit={onSimulateKYC} className="grid grid-cols-2 gap-2 text-xs">
            <input value={simWs} onChange={(e) => setSimWs(e.target.value)} placeholder="workspace_id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={simCompany} onChange={(e) => setSimCompany(e.target.value)} placeholder="Company Name" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <input value={simEmail} onChange={(e) => setSimEmail(e.target.value)} placeholder="Signup Email" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={simDomain} onChange={(e) => setSimDomain(e.target.value)} placeholder="Sending Domain" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={simTax} onChange={(e) => setSimTax(e.target.value)} placeholder="NPWP / NIB / EIN" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <label className="flex items-center gap-2 text-zinc-400">
              <input type="checkbox" checked={simVPN} onChange={(e) => setSimVPN(e.target.checked)} />
              VPN / Tor IP Signal
            </label>
            <button type="submit" className="col-span-2 rounded-lg bg-emerald-500 py-2 font-medium text-zinc-950">
              Score &amp; Queue KYC Application
            </button>
          </form>
        </section>
      </div>
    </div>
  );
}
