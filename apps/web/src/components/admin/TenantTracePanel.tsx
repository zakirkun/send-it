"use client";

import { useCallback, useEffect, useState } from "react";
import {
  adminReplayWebhook,
  adminToggleWebhookEndpoint,
  adminUpdateTenantTrust,
  AdminWebhookDelivery,
  AdminWebhookEndpoint,
  fetchAdminMessageTrace,
  fetchAdminTenants,
  fetchAdminWebhookDLQ,
  GlobalMessageTraceItem,
  ImpersonationRecord,
  impersonateTenant,
  listImpersonations,
  StepUpMFARequiredError,
  Tenant360Summary,
} from "@/lib/adminApi";

export function TenantTracePanel({
  token,
  mode,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  mode: "tenants" | "trace";
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  // Tenant 360° & JIT Impersonation state
  const [tenantQuery, setTenantQuery] = useState("");
  const [tenants, setTenants] = useState<Tenant360Summary[]>([]);
  const [impersonations, setImpersonations] = useState<ImpersonationRecord[]>([]);
  const [impWS, setImpWS] = useState("ws_dev_default");
  const [impTicket, setImpTicket] = useState("ZD-2026-441");
  const [impReason, setImpReason] = useState("Investigate DMARC / SMTP delivery ticket");
  const [impReadOnly, setImpReadOnly] = useState(true);
  const [impResult, setImpResult] = useState<{ token: string; warning: string } | null>(null);

  // Global Message Trace & Webhook DLQ state
  const [traceQuery, setTraceQuery] = useState("");
  const [traceStatus, setTraceStatus] = useState("");
  const [messages, setMessages] = useState<GlobalMessageTraceItem[]>([]);
  const [totalStore, setTotalStore] = useState(0);
  const [endpoints, setEndpoints] = useState<AdminWebhookEndpoint[]>([]);
  const [deliveries, setDeliveries] = useState<AdminWebhookDelivery[]>([]);
  const [dlqFilter, setDlqFilter] = useState("all");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      if (mode === "tenants") {
        const [tRes, iRes] = await Promise.all([
          fetchAdminTenants(token, tenantQuery),
          listImpersonations(token),
        ]);
        setTenants(tRes.items ?? []);
        setImpersonations(iRes.items ?? []);
      } else {
        const [mRes, wRes] = await Promise.all([
          fetchAdminMessageTrace(token, traceQuery, traceStatus),
          fetchAdminWebhookDLQ(token, dlqFilter === "all" ? "" : dlqFilter),
        ]);
        setMessages(mRes.items ?? []);
        setTotalStore(mRes.total_store ?? 0);
        setEndpoints(wRes.endpoints ?? []);
        setDeliveries(wRes.deliveries ?? []);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load diagnostics");
    }
  }, [token, mode, tenantQuery, traceQuery, traceStatus, dlqFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Action failed");
  }

  async function onChangeTier(wsID: string, tier: string) {
    setErr(null);
    setNotice(null);
    try {
      await adminUpdateTenantTrust(token, wsID, {
        trust_tier: tier,
        reason: `Admin Trust Tier updated to ${tier}`,
      });
      setNotice(`Workspace ${wsID} updated to Trust Tier ${tier}.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onImpersonate(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      const res = await impersonateTenant(token, impWS, {
        ticket_ref: impTicket,
        reason: impReason,
        read_only: impReadOnly,
      });
      setImpResult({ token: res.temporary_api_key, warning: res.banner_warning });
      setNotice(`Issued 15m JIT impersonation key for ${impWS} (dual SHA-256 audited).`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onReplayDelivery(deliveryID: string) {
    setErr(null);
    setNotice(null);
    try {
      const res = await adminReplayWebhook(token, deliveryID);
      setNotice(`Replayed webhook ${deliveryID}: status=${res.status} (HTTP ${res.http_status_code}).`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  async function onToggleEndpoint(endpointID: string, isActive: boolean) {
    setErr(null);
    try {
      await adminToggleWebhookEndpoint(token, endpointID, isActive);
      setNotice(`Webhook endpoint ${endpointID} ${isActive ? "resumed" : "paused"}.`);
      await load();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {mode === "tenants" && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold text-zinc-100">Tenant 360° Directory &amp; JIT Impersonation</h2>
              <p className="text-xs text-zinc-400">
                Inspect workspace health, adjust Trust Tiers (T0–T4), and launch ticket-justified 15-minute ghosting sessions.
              </p>
            </div>
            <input
              value={tenantQuery}
              onChange={(e) => setTenantQuery(e.target.value)}
              placeholder="Search workspace ID or domain..."
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
            />
          </div>

          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Active Workspaces ({tenants.length})
            </h3>
            <div className="space-y-2 text-xs">
              {tenants.map((t) => (
                <div key={t.workspace_id} className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono">
                  <div>
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-zinc-100">{t.workspace_id}</span>
                      <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">
                        {t.trust.trust_tier} ({t.trust.trust_score}/100)
                      </span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">
                        {t.plan_code.toUpperCase()} · {t.currency} · {t.billing_status}
                      </span>
                      {t.trust.auto_frozen && (
                        <span className="rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] text-rose-300">FROZEN</span>
                      )}
                      {!t.google_yahoo_compliant && (
                        <span className="rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] text-rose-300">
                          COMPLAINT &gt;0.3%
                        </span>
                      )}
                    </div>
                    <div className="mt-1 text-[11px] text-zinc-500">
                      Domains: {t.approved_domains}/{t.domains_count} live · Msgs: {t.messages_count} · Quarantine: {t.pending_quarantine} · Webhooks: {t.webhook_endpoints} · Bounce {t.bounce_rate_pct.toFixed(2)}% / FBL {t.complaint_rate_pct.toFixed(2)}%
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-1.5 text-[11px]">
                    <select
                      value={t.trust.trust_tier}
                      onChange={(e) => void onChangeTier(t.workspace_id, e.target.value)}
                      className="rounded border border-zinc-700 bg-zinc-900 px-2 py-1 text-zinc-200"
                    >
                      {["T0", "T1", "T2", "T3", "T4"].map((tier) => (
                        <option key={tier} value={tier}>
                          Tier {tier}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      onClick={() => setImpWS(t.workspace_id)}
                      className="rounded border border-amber-500/40 px-2.5 py-1 text-amber-300 hover:bg-amber-500/10"
                    >
                      Select for Ghosting
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </section>

          {/* JIT Tenant Impersonation Launcher */}
          <section className="rounded-xl border border-amber-500/30 bg-amber-500/5 p-5">
            <h3 className="mb-2 text-sm font-semibold uppercase tracking-wider text-amber-300">
              Controlled JIT Tenant Impersonation (Step-Up MFA · 15m TTL)
            </h3>
            <form onSubmit={onImpersonate} className="grid gap-3 text-xs md:grid-cols-2">
              <input
                value={impWS}
                onChange={(e) => setImpWS(e.target.value)}
                placeholder="Target workspace_id"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={impTicket}
                onChange={(e) => setImpTicket(e.target.value)}
                placeholder="Support Ticket Ref (e.g. ZD-9042)"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <input
                value={impReason}
                onChange={(e) => setImpReason(e.target.value)}
                placeholder="Justification logged in dual SHA-256 audit chains"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 md:col-span-2"
              />
              <label className="flex items-center gap-2 text-zinc-300">
                <input type="checkbox" checked={impReadOnly} onChange={(e) => setImpReadOnly(e.target.checked)} />
                Read-Only Impersonation Scope (Recommended)
              </label>
              <div className="flex justify-end">
                <button
                  type="submit"
                  className="rounded-lg bg-amber-400 px-4 py-2 font-medium text-zinc-950 hover:bg-amber-300"
                >
                  Launch 15m Impersonation
                </button>
              </div>
            </form>

            {impResult && (
              <div className="mt-4 rounded-lg border border-amber-400/50 bg-zinc-950 p-3 font-mono text-[11px] text-amber-200">
                <div className="font-semibold text-amber-300">{impResult.warning}</div>
                <div className="mt-1 break-all text-emerald-300">Temporary API Key: {impResult.token}</div>
              </div>
            )}

            <div className="mt-4 space-y-1.5 font-mono text-[11px]">
              {impersonations.map((imp) => (
                <div key={imp.id} className="flex justify-between rounded bg-zinc-950 px-3 py-1.5 text-zinc-400">
                  <span>
                    {imp.admin_email} → <strong className="text-zinc-200">{imp.target_workspace_id}</strong> [{imp.ticket_ref}]
                  </span>
                  <span>{imp.read_only ? "READ-ONLY" : "WRITE"} · {imp.reason}</span>
                </div>
              ))}
            </div>
          </section>
        </>
      )}

      {mode === "trace" && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-lg font-semibold text-zinc-100">Global Message Trace &amp; Webhook DLQ Debugger</h2>
              <p className="text-xs text-zinc-400">
                Search any cross-tenant message by ID, recipient, sender, or subject ({totalStore} total records) and replay failed customer webhooks.
              </p>
            </div>
            <button
              type="button"
              onClick={() => void load()}
              className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-800"
            >
              Refresh Trace
            </button>
          </div>

          {/* Global Message Trace */}
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <div className="mb-3 flex flex-wrap gap-2 text-xs">
              <input
                value={traceQuery}
                onChange={(e) => setTraceQuery(e.target.value)}
                placeholder="Search Message-ID, recipient email, from, subject, or workspace..."
                className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              />
              <select
                value={traceStatus}
                onChange={(e) => setTraceStatus(e.target.value)}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
              >
                <option value="">All Statuses</option>
                <option value="queued">queued</option>
                <option value="quarantined">quarantined</option>
                <option value="blocked">blocked</option>
                <option value="suppressed">suppressed</option>
              </select>
            </div>

            <div className="space-y-2 font-mono text-[11px]">
              {messages.map((m) => (
                <div key={m.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-zinc-100">{m.id}</span>
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-zinc-300">{m.workspace_id}</span>
                      <span
                        className={`rounded px-1.5 py-0.5 ${
                          m.guard_verdict === "pass"
                            ? "bg-emerald-500/15 text-emerald-300"
                            : m.guard_verdict === "quarantine"
                              ? "bg-amber-500/15 text-amber-300"
                              : "bg-rose-500/15 text-rose-300"
                        }`}
                      >
                        Guard: {m.guard_verdict} ({m.status})
                      </span>
                      <span className="text-sky-300">MTA: {m.delivery_backend || "native"}</span>
                    </div>
                    <span className="text-zinc-500">
                      Spam {m.spam_score.toFixed(1)} · AI {(m.ai_phish_score * 100).toFixed(0)}%
                    </span>
                  </div>
                  <div className="mt-1 text-zinc-400">
                    {m.from} → {(m.to ?? []).join(", ")} · &ldquo;{m.subject}&rdquo;
                  </div>
                </div>
              ))}
              {messages.length === 0 && (
                <p className="text-xs text-zinc-500">No messages matched your trace filter.</p>
              )}
            </div>
          </section>

          {/* Global Webhook Endpoints & DLQ Replay */}
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Global Webhook Endpoints ({endpoints.length}) &amp; Delivery DLQ ({deliveries.length})
              </h3>
              <div className="flex gap-1.5 font-mono text-[11px]">
                {["all", "failed", "delivered", "pending"].map((f) => (
                  <button
                    key={f}
                    type="button"
                    onClick={() => setDlqFilter(f)}
                    className={`rounded border px-2 py-0.5 ${
                      dlqFilter === f
                        ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                        : "border-zinc-800 bg-zinc-950 text-zinc-400"
                    }`}
                  >
                    {f}
                  </button>
                ))}
              </div>
            </div>

            {endpoints.length > 0 && (
              <div className="mb-4 space-y-1.5 font-mono text-[11px]">
                {endpoints.map((ep) => (
                  <div key={ep.id} className="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-950 px-3 py-2">
                    <div>
                      <span className="text-zinc-200">{ep.url}</span>
                      <span className="ml-2 text-zinc-500">({ep.workspace_id} · {ep.id})</span>
                    </div>
                    <button
                      type="button"
                      onClick={() => void onToggleEndpoint(ep.id, !ep.is_active)}
                      className={`rounded border px-2.5 py-0.5 ${
                        ep.is_active
                          ? "border-amber-500/40 text-amber-300 hover:bg-amber-500/10"
                          : "border-emerald-500/40 text-emerald-300 hover:bg-emerald-500/10"
                      }`}
                    >
                      {ep.is_active ? "Pause Endpoint" : "Resume Endpoint"}
                    </button>
                  </div>
                ))}
              </div>
            )}

            <div className="space-y-1.5 font-mono text-[11px]">
              {deliveries.map((d) => (
                <div key={d.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                  <div>
                    <span className="font-semibold text-zinc-200">{d.event_type}</span>
                    <span className="ml-2 text-zinc-500">{d.workspace_id} · {d.endpoint_url}</span>
                    <div className="text-zinc-500">
                      ID: {d.id} · Attempts: {d.attempts} · HTTP {d.http_status_code || "-"}
                      {d.last_error ? ` · Err: ${d.last_error}` : ""}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <span
                      className={`rounded px-1.5 py-0.5 ${
                        d.status === "delivered"
                          ? "bg-emerald-500/15 text-emerald-300"
                          : d.status === "failed"
                            ? "bg-rose-500/20 text-rose-300"
                            : "bg-amber-500/15 text-amber-300"
                      }`}
                    >
                      {d.status}
                    </span>
                    <button
                      type="button"
                      onClick={() => void onReplayDelivery(d.id)}
                      className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300 hover:bg-sky-500/10"
                    >
                      Replay Now
                    </button>
                  </div>
                </div>
              ))}
              {deliveries.length === 0 && (
                <p className="text-xs text-zinc-500">No webhook deliveries recorded in this filter.</p>
              )}
            </div>
          </section>
        </>
      )}
    </div>
  );
}
