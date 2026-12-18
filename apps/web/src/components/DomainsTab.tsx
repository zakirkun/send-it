"use client";

import { useCallback, useEffect, useState } from "react";
import {
  createDomain,
  deleteDomain,
  listDomains,
  sendDomainTestEmail,
  SendingDomain,
  submitDomainReview,
  verifyDomain,
} from "@/lib/api";

function onboardingStepIndex(dom: SendingDomain): number {
  switch (dom.onboarding_status) {
    case "approved_live":
      return 4;
    case "dns_verified_pending_admin":
      return 3;
    case "draft_dns_pending":
      return dom.checklist_progress_pct > 0 ? 2 : 1;
    default:
      return 2;
  }
}

export function DomainsTab({ apiKey }: { apiKey: string }) {
  const [domains, setDomains] = useState<SendingDomain[]>([]);

  const [newDomain, setNewDomain] = useState("");
  const [purpose, setPurpose] = useState("transactional");
  const [selector, setSelector] = useState("s1");
  const [useCase, setUseCase] = useState("");

  const [testToByDom, setTestToByDom] = useState<Record<string, string>>({});
  const [copiedHost, setCopiedHost] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await listDomains(apiKey);
      setDomains(res.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load domains");
    }
  }, [apiKey]);

  useEffect(() => {
    if (!apiKey.trim()) return;
    void load();
  }, [apiKey, load]);

  async function onAdd(e: React.FormEvent) {
    e.preventDefault();
    if (!newDomain.trim()) return;
    setBusy(true);
    setErr(null);
    setNotice(null);
    try {
      await createDomain(apiKey, {
        domain_name: newDomain.trim(),
        stream_purpose: purpose,
        use_case_notes: useCase.trim(),
        custom_selector: selector.trim() || "s1",
      });
      setNewDomain("");
      setUseCase("");
      setNotice("Domain registered! Publish the 6 DNS records below, then click Verify DNS.");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to add domain");
    } finally {
      setBusy(false);
    }
  }

  async function onVerify(id: string) {
    setBusy(true);
    setErr(null);
    setNotice(null);
    try {
      const updated = await verifyDomain(apiKey, id);
      setNotice(
        updated.is_verified
          ? `${updated.domain_name} DNS verified! Automatically queued for Admin approval.`
          : `Checked DNS for ${updated.domain_name} (${updated.checklist_progress_pct}% complete).`
      );
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Verification failed");
    } finally {
      setBusy(false);
    }
  }

  async function onSubmitReview(dom: SendingDomain) {
    setBusy(true);
    setErr(null);
    try {
      await submitDomainReview(apiKey, dom.id, dom.use_case_notes || "Production transactional/marketing mail");
      setNotice(`Submitted ${dom.domain_name} for Admin Trust & Safety review.`);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Review submission failed");
    } finally {
      setBusy(false);
    }
  }

  async function onTestSend(dom: SendingDomain) {
    const to = (testToByDom[dom.id] ?? "").trim();
    if (!to) {
      setErr("Enter a test recipient email first.");
      return;
    }
    setBusy(true);
    setErr(null);
    try {
      const res = await sendDomainTestEmail(apiKey, dom.id, to);
      setNotice(`Live test email queued from no-reply@${dom.domain_name} → ${to} (ID: ${String(res.id ?? "ok")})`);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Test send failed");
    } finally {
      setBusy(false);
    }
  }

  function copyValue(host: string, val: string) {
    void navigator.clipboard?.writeText(val);
    setCopiedHost(host);
    setTimeout(() => setCopiedHost(null), 1500);
  }

  return (
    <div className="space-y-6">
      <div className="rounded-xl border border-zinc-800 bg-zinc-900/70 px-4 py-3">
        <div className="text-sm font-semibold text-zinc-100">Custom Domain Onboarding Wizard</div>
        <div className="text-xs text-zinc-400">
          Register your sending domain, publish the required DNS records (TXT ownership, DKIM, SPF, DMARC), and submit for Trust &amp; Safety activation.
        </div>
      </div>

      <>
          {/* Step 1: User Domain Onboarding Registration Form */}
          <form
            onSubmit={onAdd}
            className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5"
          >
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Step 1 — Register Custom Sending Domain
            </h3>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-4">
              <label className="text-xs text-zinc-400 sm:col-span-2">
                Sending Domain (freemail blocked)
                <input
                  value={newDomain}
                  onChange={(e) => setNewDomain(e.target.value)}
                  placeholder="mail.acme.co.id"
                  className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                />
              </label>
              <label className="text-xs text-zinc-400">
                Stream Purpose
                <select
                  value={purpose}
                  onChange={(e) => setPurpose(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                >
                  <option value="transactional">Transactional (OTPs / Receipts)</option>
                  <option value="broadcast">Marketing / Broadcasts</option>
                  <option value="both">Both Streams</option>
                </select>
              </label>
              <label className="text-xs text-zinc-400">
                DKIM Selector
                <input
                  value={selector}
                  onChange={(e) => setSelector(e.target.value)}
                  placeholder="s1"
                  className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                />
              </label>
            </div>
            <div className="flex flex-wrap items-end gap-3">
              <label className="flex-1 text-xs text-zinc-400">
                Business Use-Case Notes (Reviewed by Trust &amp; Safety Admin)
                <input
                  value={useCase}
                  onChange={(e) => setUseCase(e.target.value)}
                  placeholder="e.g. PT Acme Indonesia e-commerce checkout OTPs & monthly invoices"
                  className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                />
              </label>
              <button
                type="submit"
                disabled={busy}
                className="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                Start Onboarding &amp; Generate DKIM
              </button>
            </div>
          </form>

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

          {domains.length === 0 ? (
            <div className="rounded-xl border border-dashed border-zinc-800 p-8 text-center text-xs text-zinc-500">
              No sending domains onboarded yet. Register your domain above to generate Ownership TXT and 2048-bit DKIM keys.
            </div>
          ) : (
            domains.map((dom) => {
              const step = onboardingStepIndex(dom);
              return (
                <div key={dom.id} className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
                  <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
                    <div>
                      <div className="flex flex-wrap items-center gap-2.5">
                        <h3 className="font-mono text-base font-semibold text-zinc-100">
                          {dom.domain_name}
                        </h3>
                        <span
                          className={`rounded px-2 py-0.5 font-mono text-[11px] ${
                            dom.onboarding_status === "approved_live"
                              ? "bg-emerald-500/20 text-emerald-300"
                              : dom.onboarding_status === "dns_verified_pending_admin"
                                ? "bg-amber-500/20 text-amber-300"
                                : dom.onboarding_status === "rejected" || dom.onboarding_status === "suspended"
                                  ? "bg-rose-500/20 text-rose-300"
                                  : "bg-zinc-800 text-zinc-300"
                          }`}
                        >
                          {dom.onboarding_status}
                        </span>
                        <span className="rounded bg-zinc-800 px-2 py-0.5 font-mono text-[11px] text-zinc-400">
                          Pool: {dom.assigned_pool}
                        </span>
                      </div>

                      {/* 4-Step Visual Progress Bar */}
                      <div className="mt-3 flex flex-wrap items-center gap-2 font-mono text-[11px]">
                        {[
                          [1, "1. Register"],
                          [2, "2. DNS Setup"],
                          [3, "3. Admin Review"],
                          [4, "4. Approved Live"],
                        ].map(([idx, label]) => (
                          <span
                            key={String(idx)}
                            className={`rounded-md px-2 py-0.5 ${
                              step >= Number(idx)
                                ? "bg-emerald-500/20 text-emerald-300"
                                : "bg-zinc-950 text-zinc-500"
                            }`}
                          >
                            {label}
                          </span>
                        ))}
                        <span className="ml-2 text-zinc-400">DNS Checklist: {dom.checklist_progress_pct}%</span>
                      </div>
                    </div>

                    <div className="flex flex-wrap gap-2">
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => onVerify(dom.id)}
                        className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-xs font-medium text-emerald-300 hover:bg-emerald-500/25"
                      >
                        Verify DNS Live
                      </button>
                      {(dom.onboarding_status === "draft_dns_pending" ||
                        dom.onboarding_status === "rejected") && (
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => onSubmitReview(dom)}
                          className="rounded-lg border border-amber-500/40 bg-amber-500/15 px-3 py-1.5 text-xs font-medium text-amber-300 hover:bg-amber-500/25"
                        >
                          {dom.onboarding_status === "rejected" ? "Resubmit for Review" : "Submit for Admin Review"}
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={busy}
                        onClick={async () => {
                          setBusy(true);
                          setErr(null);
                          try {
                            await deleteDomain(apiKey, dom.id);
                            await load();
                          } catch (ex) {
                            setErr(ex instanceof Error ? ex.message : "Failed to delete domain");
                          } finally {
                            setBusy(false);
                          }
                        }}
                        className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs text-zinc-400 hover:text-rose-300"
                      >
                        Delete
                      </button>
                    </div>
                  </div>

                  {dom.rejection_reason && (
                    <div className="mb-4 rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200">
                      <strong>Admin Feedback ({dom.onboarding_status}):</strong> {dom.rejection_reason}
                    </div>
                  )}

                  {/* Step 2: 6-Record DNS Setup Table with Copy */}
                  <div className="overflow-x-auto">
                    <table className="w-full text-left font-mono text-xs">
                      <thead className="border-b border-zinc-800 text-zinc-500">
                        <tr>
                          <th className="py-2 pr-3">Record</th>
                          <th className="py-2 pr-3">Type</th>
                          <th className="py-2 pr-3">Host</th>
                          <th className="py-2 pr-3">Value</th>
                          <th className="py-2 pr-3">Status</th>
                          <th className="py-2">Action</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-zinc-800/60">
                        {(dom.records ?? []).map((rec) => (
                          <tr key={`${rec.purpose}-${rec.host}`}>
                            <td className="py-2 pr-3 text-zinc-300">
                              {rec.purpose}
                              {rec.required && <span className="ml-1 text-amber-400">*</span>}
                            </td>
                            <td className="py-2 pr-3 text-emerald-400">{rec.type}</td>
                            <td className="py-2 pr-3 text-zinc-200">{rec.host}</td>
                            <td className="max-w-xs truncate py-2 pr-3 text-zinc-400" title={rec.value}>
                              {rec.value}
                            </td>
                            <td className="py-2 pr-3">
                              <span
                                className={`rounded px-2 py-0.5 text-[11px] ${
                                  rec.verified
                                    ? "bg-emerald-500/15 text-emerald-300"
                                    : "bg-zinc-800 text-zinc-400"
                                }`}
                              >
                                {rec.verified ? "verified" : "pending"}
                              </span>
                            </td>
                            <td className="py-2">
                              <button
                                type="button"
                                onClick={() => copyValue(rec.host, rec.value)}
                                className="rounded border border-zinc-700 px-2 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-800"
                              >
                                {copiedHost === rec.host ? "Copied!" : "Copy"}
                              </button>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>

                  {/* Step 4: Live Verification Test Send (Enabled once approved_live) */}
                  {dom.onboarding_status === "approved_live" && (
                    <div className="mt-4 flex flex-wrap items-center gap-2 border-t border-zinc-800 pt-3.5 text-xs">
                      <span className="font-semibold text-emerald-300">Step 4 — Send Live Test Email:</span>
                      <input
                        value={testToByDom[dom.id] ?? ""}
                        onChange={(e) => setTestToByDom((prev) => ({ ...prev, [dom.id]: e.target.value }))}
                        placeholder="you@gmail.com"
                        className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
                      />
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => onTestSend(dom)}
                        className="rounded-lg bg-zinc-100 px-3.5 py-1.5 font-medium text-zinc-950 hover:bg-white"
                      >
                        Send Test from no-reply@{dom.domain_name}
                      </button>
                    </div>
                  )}

                  {(dom.history ?? []).length > 0 && (
                    <div className="mt-4 border-t border-zinc-800 pt-3 font-mono text-[11px] text-zinc-400">
                      <div className="mb-1.5 font-semibold text-zinc-300">Onboarding Audit History</div>
                      <div className="space-y-1">
                        {(dom.history ?? []).slice(0, 6).map((ev, idx) => (
                          <div key={`${ev.timestamp}-${idx}`} className="flex flex-wrap justify-between gap-2 rounded bg-zinc-950 px-2.5 py-1">
                            <span>
                              <span className="text-emerald-400">{ev.action}</span> · {ev.actor}
                              {ev.note ? ` (${ev.note})` : ""}
                            </span>
                            <span className="text-zinc-500">{ev.timestamp}</span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              );
            })
          )}
      </>
    </div>
  );
}
