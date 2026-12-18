"use client";

import { useCallback, useEffect, useState } from "react";
import {
  approveFourEyesRequest,
  createApprovalRequest,
  FourEyesApproval,
  listApprovals,
  rejectFourEyesRequest,
  StepUpMFARequiredError,
} from "@/lib/adminApi";

export function ApprovalsPanel({
  token,
  currentAdminEmail,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  currentAdminEmail: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [statusFilter, setStatusFilter] = useState("pending_approval");
  const [items, setItems] = useState<FourEyesApproval[]>([]);
  const [pendingCount, setPendingCount] = useState(0);
  const [checkerNote, setCheckerNote] = useState("Verified operational diff & ticket reference");

  // Manual Four-Eyes Proposal Form
  const [actionType, setActionType] = useState("workspace.unfreeze");
  const [targetRes, setTargetRes] = useState("ws_dev_default");
  const [summary, setSummary] = useState("Unfreeze workspace after compromised key rotation");
  const [ticketRef, setTicketRef] = useState("SEC-2026-112");
  const [reason, setReason] = useState("Customer rotated API keys and cleaned bounce list");
  const [ovPlan, setOvPlan] = useState("growth");
  const [ovCurrency, setOvCurrency] = useState("IDR");
  const [ovGateway, setOvGateway] = useState("midtrans");
  const [ksActive, setKsActive] = useState(true);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await listApprovals(token, statusFilter);
      setItems(res.items ?? []);
      setPendingCount(res.pending_count ?? 0);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Four-Eyes approvals");
    }
  }, [token, statusFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Approval action failed");
  }

  async function onSubmitProposal(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const afterPayload: Record<string, unknown> =
        actionType === "guard_rule.enforce"
          ? { mode: "enforce" }
          : actionType === "killswitch.toggle"
            ? { active: ksActive }
            : actionType === "billing.override"
              ? { plan_code: ovPlan, currency: ovCurrency, gateway: ovGateway }
              : { requested: true };

      const created = await createApprovalRequest(token, {
        action_type: actionType,
        target_resource: targetRes,
        summary,
        ticket_ref: ticketRef,
        reason,
        after_payload: afterPayload,
      });
      setNotice(
        `Queued Four-Eyes request ${created.id} (Maker: ${created.maker_email}). A DIFFERENT authorized admin must approve within 24h.`
      );
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onApprove(id: string) {
    setErr(null);
    setNotice(null);
    try {
      const res = await approveFourEyesRequest(token, id, checkerNote);
      setNotice(`Approved & Executed ${id}: ${res.execution_result}`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onReject(id: string) {
    setErr(null);
    setNotice(null);
    try {
      await rejectFourEyesRequest(token, id, checkerNote || "Rejected by Checker");
      setNotice(`Rejected approval request ${id}.`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Maker-Checker (Four-Eyes Approval Queue)</h2>
          <p className="text-xs text-zinc-400">
            Strict Segregation of Duties (Checker ≠ Maker), 24-hour auto-expiry TTL, side-by-side diff review, and Step-Up MFA execution.
          </p>
        </div>
        <span className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-1.5 font-mono text-xs text-amber-300">
          Pending Queue: {pendingCount}
        </span>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Approval Queue */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div className="flex gap-1.5 font-mono text-[11px]">
            {["pending_approval", "all", "approved_executed", "rejected", "expired"].map((st) => (
              <button
                key={st}
                type="button"
                onClick={() => setStatusFilter(st)}
                className={`rounded border px-2.5 py-1 ${
                  statusFilter === st
                    ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                    : "border-zinc-800 bg-zinc-950 text-zinc-400"
                }`}
              >
                {st}
              </button>
            ))}
          </div>
          <input
            value={checkerNote}
            onChange={(e) => setCheckerNote(e.target.value)}
            placeholder="Checker review note..."
            className="w-64 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1 text-xs text-zinc-100"
          />
        </div>

        <div className="space-y-3 text-xs">
          {items.map((a) => {
            const isSelf = a.maker_email.toLowerCase() === currentAdminEmail.toLowerCase();
            return (
              <div key={a.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-4">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <div className="flex flex-wrap items-center gap-2 font-mono">
                      <span className="font-semibold text-zinc-100">{a.summary || a.action_type}</span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-sky-300">
                        {a.action_type} → {a.target_resource}
                      </span>
                      <span
                        className={`rounded px-1.5 py-0.5 text-[10px] ${
                          a.status === "approved_executed"
                            ? "bg-emerald-500/15 text-emerald-300"
                            : a.status === "pending_approval"
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-rose-500/20 text-rose-300"
                        }`}
                      >
                        {a.status}
                      </span>
                    </div>
                    <div className="mt-1 font-mono text-[11px] text-zinc-400">
                      ID: {a.id} · Maker: <strong className="text-zinc-200">{a.maker_email}</strong>
                      {a.ticket_ref ? ` · Ticket: ${a.ticket_ref}` : ""}
                      {a.checker_email ? ` · Checker: ${a.checker_email}` : ""}
                    </div>
                    <div className="mt-1 text-zinc-300">Reason: {a.reason}</div>
                  </div>

                  {a.status === "pending_approval" && (
                    <div className="flex flex-col items-end gap-1.5">
                      <div className="flex gap-2">
                        <button
                          type="button"
                          disabled={isSelf}
                          title={isSelf ? "Segregation of Duties: Sign in as a different admin to approve" : "Approve and execute atomically"}
                          onClick={() => void onApprove(a.id)}
                          className="rounded bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400 disabled:cursor-not-allowed disabled:opacity-40"
                        >
                          Approve &amp; Execute (MFA)
                        </button>
                        <button
                          type="button"
                          onClick={() => void onReject(a.id)}
                          className="rounded border border-rose-500/40 px-3 py-1.5 text-rose-300 hover:bg-rose-500/10"
                        >
                          Reject
                        </button>
                      </div>
                      {isSelf && (
                        <span className="font-mono text-[10px] text-amber-400">
                          Self-approval blocked (Checker ≠ Maker)
                        </span>
                      )}
                    </div>
                  )}
                </div>

                <div className="mt-3 grid gap-2 font-mono text-[11px] md:grid-cols-2">
                  <div className="rounded border border-zinc-800 bg-zinc-900/60 p-2">
                    <div className="text-zinc-500">Before Snapshot</div>
                    <pre className="mt-1 overflow-auto text-zinc-400">
                      {JSON.stringify(a.before_snapshot ?? {}, null, 2)}
                    </pre>
                  </div>
                  <div className="rounded border border-emerald-500/20 bg-emerald-500/5 p-2">
                    <div className="text-emerald-400">Proposed After Payload</div>
                    <pre className="mt-1 overflow-auto text-emerald-200">
                      {JSON.stringify(a.after_payload ?? {}, null, 2)}
                    </pre>
                  </div>
                </div>
              </div>
            );
          })}
          {items.length === 0 && (
            <p className="text-zinc-500">
              No approval requests in &ldquo;{statusFilter}&rdquo;. Global Four-Eyes kill switches and manual high-risk proposals queue here automatically.
            </p>
          )}
        </div>
      </section>

      {/* Propose Four-Eyes Request */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Submit New Four-Eyes Approval Proposal (Step-Up MFA)
        </h3>
        <form onSubmit={onSubmitProposal} className="grid gap-3 text-xs md:grid-cols-2">
          <select
            value={actionType}
            onChange={(e) => setActionType(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
          >
            <option value="workspace.unfreeze">workspace.unfreeze</option>
            <option value="killswitch.toggle">killswitch.toggle</option>
            <option value="guard_rule.enforce">guard_rule.enforce</option>
            <option value="billing.override">billing.override</option>
          </select>
          <input
            value={targetRes}
            onChange={(e) => setTargetRes(e.target.value)}
            placeholder="Target Resource (workspace_id, switch key, or rule_id)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
          />
          <input
            value={summary}
            onChange={(e) => setSummary(e.target.value)}
            placeholder="Change summary"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100"
          />
          <input
            value={ticketRef}
            onChange={(e) => setTicketRef(e.target.value)}
            placeholder="Ticket Ref (e.g. SEC-2026-112)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
          />
          <input
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder="Mandatory justification for second approver"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 md:col-span-2"
          />
          {actionType === "billing.override" && (
            <div className="grid grid-cols-3 gap-2 md:col-span-2">
              <select
                value={ovPlan}
                onChange={(e) => setOvPlan(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="free">plan: free</option>
                <option value="starter">plan: starter</option>
                <option value="growth">plan: growth</option>
                <option value="scale">plan: scale</option>
              </select>
              <select
                value={ovCurrency}
                onChange={(e) => setOvCurrency(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="IDR">IDR</option>
                <option value="USD">USD</option>
              </select>
              <select
                value={ovGateway}
                onChange={(e) => setOvGateway(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="midtrans">midtrans</option>
                <option value="xendit">xendit</option>
                <option value="stripe">stripe</option>
              </select>
            </div>
          )}
          {actionType === "killswitch.toggle" && (
            <label className="flex items-center gap-2 text-zinc-300 md:col-span-2">
              <input type="checkbox" checked={ksActive} onChange={(e) => setKsActive(e.target.checked)} />
              Activate Kill Switch (uncheck to deactivate)
            </label>
          )}
          <div className="md:col-span-2">
            <button
              type="submit"
              className="rounded-lg bg-amber-400 px-4 py-2 font-medium text-zinc-950 hover:bg-amber-300"
            >
              Queue for Second Approver (24h TTL)
            </button>
          </div>
        </form>
      </section>
    </div>
  );
}
