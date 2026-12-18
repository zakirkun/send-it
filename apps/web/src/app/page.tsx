"use client";

import { useCallback, useEffect, useState } from "react";
import { AgencyInboundTab } from "@/components/AgencyInboundTab";
import { BroadcastsTab } from "@/components/BroadcastsTab";
import { CoachAlertsSdkTab } from "@/components/CoachAlertsSdkTab";
import { DeliverabilityTab } from "@/components/DeliverabilityTab";
import { DomainsTab } from "@/components/DomainsTab";
import { EngagementPrefsTab } from "@/components/EngagementPrefsTab";
import { EnterpriseTab } from "@/components/EnterpriseTab";
import { FinOpsSiemMcpTab } from "@/components/FinOpsSiemMcpTab";
import { GuardOpsTab } from "@/components/GuardOpsTab";
import { SandboxInboxTab } from "@/components/SandboxInboxTab";
import { StreamsActivityTab } from "@/components/StreamsActivityTab";
import { TeamOnboardingTab } from "@/components/TeamOnboardingTab";
import { TemplatesTab } from "@/components/TemplatesTab";
import { VerifierBillingTab } from "@/components/VerifierBillingTab";
import { VisualBuilderStoTab } from "@/components/VisualBuilderStoTab";
import { WebhooksKeysTab } from "@/components/WebhooksKeysTab";
import {
  API_BASE,
  fetchHealth,
  fetchLogs,
  GuardCheckResponse,
  HealthResponse,
  IS_DEV_AUTH_ENABLED,
  MessageLogItem,
  runGuardCheck,
  sendTestEmail,
} from "@/lib/api";

const PRESETS = {
  cleanOtp: {
    label: "Clean Transactional OTP",
    stream: "tx-default",
    streamType: "transactional" as const,
    from: "Acme Security <no-reply@gmail.com>",
    to: "budi@gmail.com",
    subject: "Your verification code is 492810",
    html: "<p>Your one-time code is <strong>492810</strong>. Valid for 5 minutes.</p>",
    text: "Your one-time code is 492810. Valid for 5 minutes.",
    attachment: "",
  },
  sloppyPromo: {
    label: "Risky Marketing Blast",
    stream: "mkt-default",
    streamType: "broadcast" as const,
    from: "Deals <promo@example.com>",
    to: "throwaway@mailinator.com",
    subject: "URGENT!!! FREE 90% DISCOUNT CLAIM NOW!!!",
    html: "<p>Claim now at <a href='http://bit.ly/free-claim'>bit.ly/free-claim</a></p>",
    text: "",
    attachment: "",
  },
  indoPhish: {
    label: "ID Bank / APK Phishing Attack",
    stream: "tx-default",
    streamType: "transactional" as const,
    from: "CS BCA <alert@bca-verifikasi-tarif.xyz>",
    to: "nasabah@gmail.com",
    subject: "URGENT!!! Verifikasi Perubahan Tarif BCA",
    html: "<p>Rekening anda terblokir. Verifikasi perubahan tarif di https://bca-verifikasi-tarif.xyz atau lihat foto paket pada lampiran.</p>",
    text: "Rekening anda terblokir, klik tautan berikut untuk membatalkan.",
    attachment: "cek_resi_paket.apk",
  },
};

type TabKey =
  | "sandbox"
  | "sandbox_inbox"
  | "templates"
  | "visual_builder_sto"
  | "streams_activity"
  | "engagement_prefs"
  | "coach_alerts"
  | "finops_siem_mcp"
  | "team_onboarding"
  | "broadcasts"
  | "deliverability"
  | "domains"
  | "guard_ops"
  | "verifier_billing"
  | "agency_inbound"
  | "enterprise"
  | "webhooks_keys";

export default function ConsolePage() {
  const [activeTab, setActiveTab] = useState<TabKey>("sandbox");
  const [apiKey, setApiKey] = useState(IS_DEV_AUTH_ENABLED ? "sk_test_dev_sendit_001" : "");
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [healthErr, setHealthErr] = useState<string | null>(null);

  const [stream, setStream] = useState(PRESETS.cleanOtp.stream);
  const [streamType, setStreamType] = useState<"transactional" | "broadcast">("transactional");
  const [from, setFrom] = useState(PRESETS.cleanOtp.from);
  const [to, setTo] = useState(PRESETS.cleanOtp.to);
  const [subject, setSubject] = useState(PRESETS.cleanOtp.subject);
  const [html, setHtml] = useState(PRESETS.cleanOtp.html);
  const [text, setText] = useState(PRESETS.cleanOtp.text);
  const [attachment, setAttachment] = useState("");
  const [checkDns, setCheckDns] = useState(true);
  const [zeroRetention, setZeroRetention] = useState(true);
  const [idempotencyKey, setIdempotencyKey] = useState("");

  const [busy, setBusy] = useState(false);
  const [checkResult, setCheckResult] = useState<GuardCheckResponse | null>(null);
  const [sendResult, setSendResult] = useState<{ statusCode: number; body: Record<string, unknown> } | null>(null);
  const [actionErr, setActionErr] = useState<string | null>(null);
  const [logs, setLogs] = useState<MessageLogItem[]>([]);
  const [trustTier, setTrustTier] = useState("T2");
  const [trustScore, setTrustScore] = useState<number | null>(null);
  const [sessionLabel, setSessionLabel] = useState<string | null>(null);
  const [statusBanners, setStatusBanners] = useState<Array<{ id: string; title: string; message: string; severity: string }>>([]);

  const refreshStatus = useCallback(async () => {
    try {
      const h = await fetchHealth();
      setHealth(h);
      setHealthErr(null);
    } catch (e) {
      setHealth(null);
      setHealthErr(e instanceof Error ? e.message : "offline");
    }
    if (apiKey.trim()) {
      try {
        const logResp = await fetchLogs(apiKey);
        setLogs(logResp.items ?? []);
        setTrustTier(logResp.trust_tier ?? "T2");
        setTrustScore(logResp.trust_score ?? null);
      } catch {
        // API unreachable or unauthenticated
      }
    }
    try {
      const stRes = await fetch(`${API_BASE}/v1/status`, { cache: "no-store" });
      if (stRes.ok) {
        const stData = (await stRes.json()) as {
          active_incidents?: Array<{ id: string; title: string; message: string; severity: string }>;
        };
        setStatusBanners(stData.active_incidents ?? []);
      }
    } catch {
      // Status unreachable
    }
  }, [apiKey]);

  useEffect(() => {
    void refreshStatus();
  }, [refreshStatus]);

  function applyPreset(key: keyof typeof PRESETS) {
    const p = PRESETS[key];
    setStream(p.stream);
    setStreamType(p.streamType);
    setFrom(p.from);
    setTo(p.to);
    setSubject(p.subject);
    setHtml(p.html);
    setText(p.text);
    setAttachment(p.attachment);
    setCheckResult(null);
    setSendResult(null);
    setActionErr(null);
  }

  async function onGuardCheck() {
    setBusy(true);
    setActionErr(null);
    setSendResult(null);
    try {
      const res = await runGuardCheck(apiKey, {
        stream_type: streamType,
        from,
        to,
        subject,
        html,
        text,
        check_dns: checkDns,
        attachments: attachment.trim() ? [{ filename: attachment.trim() }] : [],
      });
      setCheckResult(res);
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : "Guard check failed");
    } finally {
      setBusy(false);
    }
  }

  async function onSendEmail() {
    setBusy(true);
    setActionErr(null);
    try {
      const res = await sendTestEmail(apiKey, idempotencyKey, {
        stream,
        from,
        to: to.split(",").map((s) => s.trim()).filter(Boolean),
        subject,
        html,
        text,
        attachments: attachment.trim() ? [{ filename: attachment.trim() }] : [],
        options: { zero_body_retention: zeroRetention, guard_mode: "balanced" },
      });
      setSendResult(res);
      await refreshStatus();
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : "Send failed");
    } finally {
      setBusy(false);
    }
  }

  const tabs: Array<{ id: TabKey; label: string }> = [
    { id: "sandbox", label: "Guard & Send" },
    { id: "sandbox_inbox", label: "Sandbox Inbox" },
    { id: "templates", label: "Template Studio" },
    { id: "visual_builder_sto", label: "Visual Builder & STO" },
    { id: "streams_activity", label: "Streams & Schedule" },
    { id: "engagement_prefs", label: "Contacts 360 & Prefs" },
    { id: "coach_alerts", label: "Health Coach & SDK" },
    { id: "finops_siem_mcp", label: "FinOps, SIEM & MCP" },
    { id: "team_onboarding", label: "Team & Account" },
    { id: "broadcasts", label: "Broadcasts" },
    { id: "deliverability", label: "Deliverability & IPs" },
    { id: "domains", label: "Domains & DKIM" },
    { id: "guard_ops", label: "Quarantine & Guard" },
    { id: "verifier_billing", label: "Verifier & Billing" },
    { id: "agency_inbound", label: "Agency & Inbound" },
    { id: "enterprise", label: "Automations & Enterprise" },
    { id: "webhooks_keys", label: "Webhooks & Keys" },
  ];

  return (
    <main className="mx-auto max-w-6xl px-6 py-8">
      {statusBanners.length > 0 && (
        <div className="mb-4 space-y-2">
          {statusBanners.map((b) => (
            <div
              key={b.id}
              className={`rounded-xl border px-4 py-2.5 text-xs ${
                b.severity === "major_outage"
                  ? "border-rose-500/50 bg-rose-500/15 text-rose-200"
                  : "border-amber-500/40 bg-amber-500/10 text-amber-200"
              }`}
            >
              <strong className="font-mono uppercase">[{b.severity}] {b.title}:</strong> {b.message}
            </div>
          ))}
        </div>
      )}
      <header className="mb-6 flex flex-col justify-between gap-4 border-b border-zinc-800 pb-6 md:flex-row md:items-center">
        <div>
          <div className="flex items-center gap-3">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-sm font-bold text-emerald-400 ring-1 ring-emerald-500/30">
              SI
            </span>
            <h1 className="text-xl font-semibold tracking-tight text-zinc-100">Send-It Console</h1>
            <span className="rounded-full bg-emerald-500/15 px-2.5 py-0.5 font-mono text-xs text-emerald-300">
              v1.0 Enterprise
            </span>
          </div>
          <p className="mt-1.5 text-sm text-zinc-400">
            Trust-First Transactional &amp; Broadcast Email API · Native Linux MTA · 4-Layer Anti-Fraud Guard
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2.5 text-xs font-mono">
          <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2">
            <span className="text-zinc-500">API: </span>
            <span className={health ? "text-emerald-400" : "text-rose-400"}>
              {health ? `ONLINE (${health.mail_driver ?? "noop"})` : `OFFLINE (${healthErr ?? API_BASE})`}
            </span>
          </div>
          <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-2">
            <span className="text-zinc-500">Trust: </span>
            <span className="text-emerald-300">
              {trustTier}
              {trustScore !== null ? ` (${trustScore})` : ""}
            </span>
          </div>
          {IS_DEV_AUTH_ENABLED ? (
            <select
              value={sessionLabel ? "__session__" : apiKey}
              onChange={(e) => {
                if (e.target.value !== "__session__") {
                  setSessionLabel(null);
                  setApiKey(e.target.value);
                }
              }}
              className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2 text-zinc-200 focus:border-emerald-500 focus:outline-none"
            >
              {sessionLabel && <option value="__session__">{sessionLabel}</option>}
              <option value="sk_test_dev_sendit_001">Workspace T2 (Dev)</option>
              <option value="sk_live_dev_sendit_t0">Workspace T0 (Dev Sandbox)</option>
            </select>
          ) : sessionLabel ? (
            <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 text-emerald-300">
              {sessionLabel}
            </div>
          ) : (
            <div className="flex items-center gap-2">
              <input
                type="password"
                value={apiKey}
                onChange={(e) => setApiKey(e.target.value)}
                placeholder="Paste sk_live_... API key"
                className="w-48 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-2 text-zinc-200 focus:border-emerald-500 focus:outline-none"
              />
              <button
                type="button"
                onClick={() => setActiveTab("team_onboarding")}
                className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-2 text-emerald-300 hover:bg-emerald-500/25"
              >
                Sign In
              </button>
            </div>
          )}
        </div>
      </header>

      {/* Navigation Tabs */}
      <nav className="mb-6 flex flex-wrap gap-2 border-b border-zinc-800 pb-3">
        {tabs.map((tab) => (
          <button
            key={tab.id}
            type="button"
            onClick={() => setActiveTab(tab.id)}
            className={`rounded-lg px-3.5 py-2 text-xs font-medium transition ${
              activeTab === tab.id
                ? "bg-zinc-100 text-zinc-950"
                : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
            }`}
          >
            {tab.label}
          </button>
        ))}
      </nav>

      {activeTab === "sandbox_inbox" && <SandboxInboxTab apiKey={apiKey} onActivityChange={() => void refreshStatus()} />}
      {activeTab === "templates" && <TemplatesTab apiKey={apiKey} />}
      {activeTab === "visual_builder_sto" && <VisualBuilderStoTab apiKey={apiKey} />}
      {activeTab === "streams_activity" && <StreamsActivityTab apiKey={apiKey} />}
      {activeTab === "engagement_prefs" && <EngagementPrefsTab apiKey={apiKey} />}
      {activeTab === "coach_alerts" && (
        <CoachAlertsSdkTab apiKey={apiKey} onJumpTab={(t) => setActiveTab(t as TabKey)} />
      )}
      {activeTab === "finops_siem_mcp" && <FinOpsSiemMcpTab apiKey={apiKey} />}
      {activeTab === "team_onboarding" && (
        <TeamOnboardingTab
          apiKey={apiKey}
          onSessionTokenChange={(tok, usr) => {
            setApiKey(tok);
            setSessionLabel(usr ? `User: ${usr.email} (${usr.role})` : null);
          }}
        />
      )}
      {activeTab === "broadcasts" && <BroadcastsTab apiKey={apiKey} />}
      {activeTab === "deliverability" && <DeliverabilityTab apiKey={apiKey} />}
      {activeTab === "domains" && <DomainsTab apiKey={apiKey} />}
      {activeTab === "guard_ops" && <GuardOpsTab apiKey={apiKey} />}
      {activeTab === "verifier_billing" && <VerifierBillingTab apiKey={apiKey} />}
      {activeTab === "agency_inbound" && <AgencyInboundTab apiKey={apiKey} />}
      {activeTab === "enterprise" && <EnterpriseTab apiKey={apiKey} />}
      {activeTab === "webhooks_keys" && <WebhooksKeysTab apiKey={apiKey} />}

      {activeTab === "sandbox" && (
        <>
          <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
            <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-7">
              <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
                <h2 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                  Payload &amp; Guard Sandbox
                </h2>
                <div className="flex flex-wrap gap-2">
                  {(Object.keys(PRESETS) as Array<keyof typeof PRESETS>).map((k) => (
                    <button
                      key={k}
                      type="button"
                      onClick={() => applyPreset(k)}
                      className="rounded-md border border-zinc-700 bg-zinc-800/80 px-2.5 py-1 text-xs text-zinc-200 transition hover:border-zinc-500 hover:bg-zinc-800"
                    >
                      {PRESETS[k].label}
                    </button>
                  ))}
                </div>
              </div>

              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <label className="block text-xs text-zinc-400">
                  Stream Type
                  <select
                    value={streamType}
                    onChange={(e) => {
                      const v = e.target.value as "transactional" | "broadcast";
                      setStreamType(v);
                      setStream(v === "broadcast" ? "mkt-default" : "tx-default");
                    }}
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                  >
                    <option value="transactional">Transactional (tx-default)</option>
                    <option value="broadcast">Broadcast / Marketing (mkt-default)</option>
                  </select>
                </label>
                <label className="block text-xs text-zinc-400">
                  Idempotency-Key (optional)
                  <input
                    value={idempotencyKey}
                    onChange={(e) => setIdempotencyKey(e.target.value)}
                    placeholder="otp-user-88412"
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                  />
                </label>
                <label className="block text-xs text-zinc-400">
                  From
                  <input
                    value={from}
                    onChange={(e) => setFrom(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                  />
                </label>
                <label className="block text-xs text-zinc-400">
                  To (comma-separated)
                  <input
                    value={to}
                    onChange={(e) => setTo(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                  />
                </label>
              </div>

              <label className="mt-3 block text-xs text-zinc-400">
                Subject
                <input
                  value={subject}
                  onChange={(e) => setSubject(e.target.value)}
                  className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                />
              </label>

              <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                <label className="block text-xs text-zinc-400">
                  HTML Body
                  <textarea
                    rows={4}
                    value={html}
                    onChange={(e) => setHtml(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-xs text-zinc-100"
                  />
                </label>
                <label className="block text-xs text-zinc-400">
                  Plain-Text Body
                  <textarea
                    rows={4}
                    value={text}
                    onChange={(e) => setText(e.target.value)}
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-xs text-zinc-100"
                  />
                </label>
              </div>

              <div className="mt-3 flex flex-wrap items-center gap-4 text-xs text-zinc-300">
                <label className="flex items-center gap-2">
                  Simulated Attachment:
                  <input
                    value={attachment}
                    onChange={(e) => setAttachment(e.target.value)}
                    placeholder="invoice.pdf or malware.apk"
                    className="rounded-md border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-xs text-zinc-100"
                  />
                </label>
                <label className="flex items-center gap-1.5">
                  <input type="checkbox" checked={checkDns} onChange={(e) => setCheckDns(e.target.checked)} />
                  Live DNS Audit
                </label>
                <label className="flex items-center gap-1.5">
                  <input type="checkbox" checked={zeroRetention} onChange={(e) => setZeroRetention(e.target.checked)} />
                  Zero Body Retention (OTP)
                </label>
              </div>

              <div className="mt-5 flex flex-wrap gap-3">
                <button
                  type="button"
                  disabled={busy}
                  onClick={onGuardCheck}
                  className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-4 py-2 text-sm font-medium text-emerald-300 transition hover:bg-emerald-500/25 disabled:opacity-50"
                >
                  Run Pre-Send Guard Check
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={onSendEmail}
                  className="rounded-lg bg-zinc-100 px-4 py-2 text-sm font-medium text-zinc-950 transition hover:bg-white disabled:opacity-50"
                >
                  Send via POST /v1/emails
                </button>
              </div>

              {actionErr && (
                <div className="mt-4 rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
                  {actionErr}
                </div>
              )}
            </section>

            <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-5">
              <h2 className="mb-4 text-sm font-semibold uppercase tracking-wider text-zinc-300">
                4-Layer Guard Verdict
              </h2>

              {!checkResult && !sendResult && (
                <p className="rounded-lg border border-dashed border-zinc-800 p-6 text-center text-xs text-zinc-500">
                  Pick a preset and run a Pre-Send Guard Check or live send to inspect L1–L4 verdicts.
                </p>
              )}

              {checkResult && (
                <div className="space-y-4">
                  <div className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950 p-4">
                    <div>
                      <div className="text-xs text-zinc-400">Deliverability Score</div>
                      <div className="mt-0.5 text-3xl font-bold text-zinc-100">
                        {checkResult.deliverability_score}
                        <span className="text-base font-normal text-zinc-500">/100</span>
                      </div>
                    </div>
                    <div className="text-right">
                      <span
                        className={`inline-block rounded-lg px-3 py-1 font-mono text-lg font-bold ${
                          checkResult.grade === "A" || checkResult.grade === "B"
                            ? "bg-emerald-500/20 text-emerald-300"
                            : checkResult.grade === "C"
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-rose-500/20 text-rose-300"
                        }`}
                      >
                        Grade {checkResult.grade}
                      </span>
                      <div className="mt-1 font-mono text-xs uppercase text-zinc-400">
                        {checkResult.predicted_verdict} ({checkResult.guard.latency_ms}ms)
                      </div>
                    </div>
                  </div>

                  <div className="grid grid-cols-2 gap-3 font-mono text-xs">
                    <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                      <div className="text-zinc-500">L3 Spam Score</div>
                      <div className="mt-1 text-base text-zinc-100">
                        {checkResult.guard.spam_score} / {checkResult.guard.spam_threshold}
                      </div>
                    </div>
                    <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                      <div className="text-zinc-500">L4 AI Phish Score</div>
                      <div className="mt-1 text-base text-zinc-100">
                        {checkResult.guard.ai_phish_score} ({checkResult.guard.ai_threat_category})
                      </div>
                    </div>
                  </div>

                  {checkResult.dns_audit && (
                    <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-xs">
                      <div className="mb-1.5 font-semibold text-zinc-300">
                        DNS Audit ({checkResult.dns_audit.domain})
                      </div>
                      <div className="flex flex-wrap gap-3 font-mono text-zinc-400">
                        <span>SPF: {checkResult.dns_audit.spf}</span>
                        <span>
                          DMARC: {checkResult.dns_audit.dmarc} ({checkResult.dns_audit.dmarc_policy})
                        </span>
                        <span>MX: {checkResult.dns_audit.mx_valid ? "valid" : "none"}</span>
                      </div>
                    </div>
                  )}

                  {checkResult.guard.triggered_symbols.length > 0 && (
                    <div className="space-y-2">
                      <div className="text-xs font-semibold text-zinc-400">Triggered Guard Symbols</div>
                      {checkResult.guard.triggered_symbols.map((sym, idx) => (
                        <div
                          key={`${sym.name}-${idx}`}
                          className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 text-xs"
                        >
                          <div className="flex justify-between font-mono">
                            <span className="text-amber-300">{sym.name}</span>
                            <span className="text-zinc-500">
                              {sym.layer} (+{sym.score})
                            </span>
                          </div>
                          <p className="mt-1 text-zinc-400">{sym.fix}</p>
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              )}

              {sendResult && (
                <div className="mt-4">
                  <div className="mb-2 flex items-center justify-between font-mono text-xs">
                    <span className="text-zinc-400">POST /v1/emails Response</span>
                    <span className={sendResult.statusCode < 300 ? "text-emerald-400" : "text-rose-400"}>
                      HTTP {sendResult.statusCode}
                    </span>
                  </div>
                  <pre className="max-h-72 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs text-zinc-300">
                    {JSON.stringify(sendResult.body, null, 2)}
                  </pre>
                </div>
              )}
            </section>
          </div>

          <section className="mt-6 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <div className="mb-3 flex items-center justify-between">
              <h2 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Recent Delivery &amp; Guard Audit Log
              </h2>
              <button
                type="button"
                onClick={refreshStatus}
                className="rounded-md border border-zinc-700 px-2.5 py-1 text-xs text-zinc-300 hover:bg-zinc-800"
              >
                Refresh
              </button>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-zinc-800 font-mono text-zinc-500">
                  <tr>
                    <th className="py-2 pr-4">Message ID</th>
                    <th className="py-2 pr-4">Stream / Backend</th>
                    <th className="py-2 pr-4">Recipient</th>
                    <th className="py-2 pr-4">Subject</th>
                    <th className="py-2 pr-4">Verdict / Status</th>
                    <th className="py-2">Scores (Spam / AI)</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-800/70">
                  {logs.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="py-6 text-center text-zinc-500">
                        No messages sent yet in this session.
                      </td>
                    </tr>
                  ) : (
                    logs.map((row) => (
                      <tr key={row.id} className="font-mono">
                        <td className="py-2.5 pr-4 text-zinc-400">{row.id}</td>
                        <td className="py-2.5 pr-4 text-zinc-300">
                          {row.stream} / <span className="text-zinc-500">{row.delivery_backend}</span>
                        </td>
                        <td className="py-2.5 pr-4 text-zinc-200">{row.to.join(", ")}</td>
                        <td className="max-w-xs truncate py-2.5 pr-4 font-sans text-zinc-300">
                          {row.subject}
                        </td>
                        <td className="py-2.5 pr-4">
                          <span
                            className={`rounded px-2 py-0.5 text-[11px] ${
                              row.guard_verdict === "pass"
                                ? "bg-emerald-500/15 text-emerald-300"
                                : row.guard_verdict === "block"
                                  ? "bg-rose-500/15 text-rose-300"
                                  : "bg-amber-500/15 text-amber-300"
                            }`}
                          >
                            {row.guard_verdict} ({row.status})
                          </span>
                        </td>
                        <td className="py-2.5 text-zinc-400">
                          {row.spam_score} / {row.ai_phish_score}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </>
      )}
    </main>
  );
}
