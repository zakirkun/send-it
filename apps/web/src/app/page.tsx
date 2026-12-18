"use client";

import Link from "next/link";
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
  sendBatchEmails,
  sendTestEmail,
} from "@/lib/api";
import { CustomerUserProfile, userLogout } from "@/lib/customerPortalApi";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";

const PRESETS = {
  cleanOtp: {
    labelEn: "Clean Transactional OTP",
    labelId: "OTP Transaksional Bersih",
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
    labelEn: "Risky Marketing Blast",
    labelId: "Promo Berisiko Spam",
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
    labelEn: "ID Bank / APK Phishing",
    labelId: "Phishing Bank ID / APK",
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

interface NavGroup {
  id: string;
  labelEn: string;
  labelId: string;
  items: Array<{ id: TabKey; labelEn: string; labelId: string }>;
}

const NAV_GROUPS: NavGroup[] = [
  {
    id: "sending",
    labelEn: "Core Sending & API",
    labelId: "Pengiriman & API Inti",
    items: [
      { id: "sandbox", labelEn: "Guard & Send Sandbox", labelId: "Sandbox Guard & Kirim" },
      { id: "sandbox_inbox", labelEn: "Virtual Sandbox Inbox", labelId: "Kotak Masuk Sandbox" },
      { id: "streams_activity", labelEn: "Streams & Schedule", labelId: "Stream & Jadwal Kirim" },
      { id: "webhooks_keys", labelEn: "Webhooks & API Keys", labelId: "Webhook & Kunci API" },
    ],
  },
  {
    id: "content",
    labelEn: "Content & Broadcasts",
    labelId: "Konten & Siaran",
    items: [
      { id: "templates", labelEn: "Template Studio", labelId: "Studio Templat" },
      { id: "visual_builder_sto", labelEn: "Visual Builder & STO", labelId: "Editor Visual & STO" },
      { id: "broadcasts", labelEn: "Broadcasts & Audiences", labelId: "Siaran & Audiens" },
      { id: "engagement_prefs", labelEn: "Contacts 360 & Prefs", labelId: "Kontak 360 & Preferensi" },
    ],
  },
  {
    id: "trust",
    labelEn: "Trust & Deliverability",
    labelId: "Kepercayaan & Deliverability",
    items: [
      { id: "domains", labelEn: "Domains & DKIM", labelId: "Domain & DKIM" },
      { id: "guard_ops", labelEn: "Quarantine & Guard Ops", labelId: "Karantina & Guard" },
      { id: "deliverability", labelEn: "Deliverability & IP Pools", labelId: "Deliverability & Pool IP" },
      { id: "coach_alerts", labelEn: "Health Coach & SDK", labelId: "Pelatih Kesehatan & SDK" },
    ],
  },
  {
    id: "workspace",
    labelEn: "Billing, FinOps & Workspace",
    labelId: "Tagihan, FinOps & Workspace",
    items: [
      { id: "verifier_billing", labelEn: "Verifier & Billing Plans", labelId: "Verifier & Paket Tagihan" },
      { id: "finops_siem_mcp", labelEn: "FinOps, e-Faktur & MCP", labelId: "FinOps, e-Faktur & MCP" },
      { id: "agency_inbound", labelEn: "Agency & Inbound Parse", labelId: "Agensi & Inbound Parse" },
      { id: "enterprise", labelEn: "Automations & Enterprise", labelId: "Otomasi & Enterprise" },
      { id: "team_onboarding", labelEn: "Team & Account Security", labelId: "Tim & Keamanan Akun" },
    ],
  },
];

export default function ConsolePage() {
  const { lang, t } = useI18n();
  const [activeTab, setActiveTab] = useState<TabKey>("sandbox");
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});
  const [apiKey, setApiKey] = useState(IS_DEV_AUTH_ENABLED ? "sk_test_dev_sendit_001" : "");
  const [currentUser, setCurrentUser] = useState<CustomerUserProfile | null>(null);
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
  const [statusBanners, setStatusBanners] = useState<
    Array<{ id: string; title: string; message: string; severity: string }>
  >([]);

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
      setActionErr(e instanceof Error ? e.message : t("Guard check failed", "Pemeriksaan Guard gagal"));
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
      setActionErr(e instanceof Error ? e.message : t("Send failed", "Pengiriman gagal"));
    } finally {
      setBusy(false);
    }
  }

  async function onSendBatchSample() {
    setBusy(true);
    setActionErr(null);
    try {
      const recipients = to.split(",").map((s) => s.trim()).filter(Boolean);
      const batch = (recipients.length > 0 ? recipients : ["budi@gmail.com"]).map((rcpt) => ({
        stream,
        from,
        to: [rcpt],
        subject,
        html,
        text,
        options: { zero_body_retention: zeroRetention, guard_mode: "balanced" },
      }));
      const res = await sendBatchEmails(apiKey, batch);
      setSendResult({ statusCode: 202, body: res as unknown as Record<string, unknown> });
      await refreshStatus();
    } catch (e) {
      setActionErr(e instanceof Error ? e.message : t("Batch send failed", "Pengiriman batch gagal"));
    } finally {
      setBusy(false);
    }
  }

  async function onLogoutCustomer() {
    setActionErr(null);
    try {
      if (apiKey.startsWith("usrsess_")) {
        await userLogout(apiKey);
      }
    } catch {
      // Clear local session regardless of remote expiry
    } finally {
      setCurrentUser(null);
      setApiKey(IS_DEV_AUTH_ENABLED ? "sk_test_dev_sendit_001" : "");
    }
  }

  function selectTab(id: TabKey) {
    setActiveTab(id);
    setMobileNavOpen(false);
  }

  return (
    <div className="flex min-h-screen flex-col bg-zinc-950 text-zinc-100 lg:flex-row">
      {/* Mobile Header Toggle */}
      <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-950 px-4 py-3 lg:hidden">
        <div className="flex items-center gap-2.5">
          <span className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-xs font-bold text-emerald-400 ring-1 ring-emerald-500/30">
            SI
          </span>
          <span className="text-sm font-semibold text-zinc-100">Send-It Console</span>
        </div>
        <div className="flex items-center gap-2">
          <LanguageSwitcher compact />
          <button
            type="button"
            onClick={() => setMobileNavOpen((v) => !v)}
            className="rounded-lg border border-zinc-800 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-900"
          >
            {mobileNavOpen ? t("Close", "Tutup") : t("Menu", "Menu")}
          </button>
        </div>
      </div>

      {/* Grouped Collapsible Responsive Sidebar (S6-16) */}
      <aside
        className={`${
          mobileNavOpen ? "block" : "hidden"
        } w-full shrink-0 border-b border-zinc-800 bg-zinc-950 p-4 lg:sticky lg:top-0 lg:block lg:h-screen lg:w-64 lg:overflow-y-auto lg:border-b-0 lg:border-r`}
      >
        <div className="mb-5 hidden items-center justify-between border-b border-zinc-800 pb-4 lg:flex">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-sm font-bold text-emerald-400 ring-1 ring-emerald-500/30">
              SI
            </span>
            <div>
              <div className="text-sm font-semibold tracking-tight text-zinc-100">Send-It</div>
              <div className="font-mono text-[10px] text-emerald-400">v1.0 Enterprise</div>
            </div>
          </div>
          <LanguageSwitcher compact />
        </div>

        <nav className="space-y-4" aria-label={t("Console navigation", "Navigasi konsol")}>
          {NAV_GROUPS.map((grp) => {
            const isCollapsed = Boolean(collapsedGroups[grp.id]);
            return (
              <div key={grp.id}>
                <button
                  type="button"
                  onClick={() =>
                    setCollapsedGroups((prev) => ({ ...prev, [grp.id]: !prev[grp.id] }))
                  }
                  className="mb-1.5 flex w-full items-center justify-between px-2 font-mono text-[10px] uppercase tracking-wider text-zinc-500 hover:text-zinc-300"
                >
                  <span>{lang === "id" ? grp.labelId : grp.labelEn}</span>
                  <span>{isCollapsed ? "+" : "−"}</span>
                </button>
                {!isCollapsed && (
                  <div className="space-y-0.5">
                    {grp.items.map((item) => (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => selectTab(item.id)}
                        className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs leading-snug transition ${
                          activeTab === item.id
                            ? "bg-emerald-500/15 font-medium text-emerald-300"
                            : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                        }`}
                      >
                        <span>{lang === "id" ? item.labelId : item.labelEn}</span>
                      </button>
                    ))}
                  </div>
                )}
              </div>
            );
          })}
        </nav>

        <div className="mt-6 border-t border-zinc-800 pt-4 text-xs">
          <Link
            href="/pricing"
            className="block rounded-lg border border-zinc-800 px-3 py-2 text-center text-zinc-300 transition hover:border-emerald-500/40 hover:text-emerald-300"
          >
            {t("Plans & IDR/USD Pricing", "Paket & Harga IDR/USD")}
          </Link>
        </div>
      </aside>

      {/* Main Content Area */}
      <main className="min-w-0 flex-1 px-4 py-6 sm:px-6 lg:px-8">
        <div className="mx-auto max-w-6xl">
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
                  <strong className="font-mono uppercase">
                    [{b.severity}] {b.title}:
                  </strong>{" "}
                  {b.message}
                </div>
              ))}
            </div>
          )}

          {/* Top Status & Workspace Header */}
          <header className="mb-6 flex flex-col justify-between gap-4 border-b border-zinc-800 pb-5 md:flex-row md:items-center">
            <div className="min-w-0">
              <h1 className="text-xl font-semibold tracking-tight text-zinc-100">
                {t("Send-It Workspace Console", "Konsol Workspace Send-It")}
              </h1>
              <p className="mt-1 text-xs text-zinc-400">
                {t(
                  "Trust-First Transactional & Broadcast Email API · Native Linux MTA · 4-Layer Anti-Fraud Guard",
                  "API Email Transaksional & Siaran · Native Linux MTA · Guard Anti-Fraud 4-Lapis"
                )}
              </p>
            </div>

            <div className="flex flex-wrap items-center gap-2 text-xs font-mono">
              <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 tabular-nums">
                <span className="text-zinc-500">API: </span>
                <span className={health ? "text-emerald-400" : "text-rose-400"}>
                  {health ? `ONLINE (${health.mail_driver ?? "noop"})` : `OFFLINE (${healthErr ?? API_BASE})`}
                </span>
              </div>
              <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 tabular-nums">
                <span className="text-zinc-500">{t("Trust:", "Kepercayaan:")} </span>
                <span className="text-emerald-300">
                  {trustTier}
                  {trustScore !== null ? ` (${trustScore})` : ""}
                </span>
              </div>

              {currentUser ? (
                <div className="flex items-center gap-2">
                  <span className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-emerald-300">
                    {currentUser.email} ({currentUser.role})
                  </span>
                  <button
                    type="button"
                    onClick={() => void onLogoutCustomer()}
                    className="rounded-lg border border-zinc-700 px-2.5 py-1.5 text-zinc-300 hover:border-rose-500/40 hover:text-rose-300"
                  >
                    {t("Sign Out", "Keluar")}
                  </button>
                </div>
              ) : IS_DEV_AUTH_ENABLED ? (
                <select
                  value={apiKey}
                  onChange={(e) => setApiKey(e.target.value)}
                  className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-zinc-200 focus:border-emerald-500 focus:outline-none"
                >
                  <option value="sk_test_dev_sendit_001">Workspace T2 (Dev)</option>
                  <option value="sk_live_dev_sendit_t0">Workspace T0 (Dev Sandbox)</option>
                </select>
              ) : (
                <div className="flex items-center gap-2">
                  <input
                    type="password"
                    value={apiKey}
                    onChange={(e) => setApiKey(e.target.value)}
                    placeholder={t("Paste sk_live_... API key", "Tempel kunci API sk_live_...")}
                    className="w-44 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-zinc-200 focus:border-emerald-500 focus:outline-none"
                  />
                  <button
                    type="button"
                    onClick={() => selectTab("team_onboarding")}
                    className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-emerald-300 hover:bg-emerald-500/25"
                  >
                    {t("Sign In", "Masuk")}
                  </button>
                </div>
              )}
            </div>
          </header>

          {activeTab === "sandbox_inbox" && (
            <SandboxInboxTab apiKey={apiKey} onActivityChange={() => void refreshStatus()} />
          )}
          {activeTab === "templates" && <TemplatesTab apiKey={apiKey} />}
          {activeTab === "visual_builder_sto" && <VisualBuilderStoTab apiKey={apiKey} />}
          {activeTab === "streams_activity" && <StreamsActivityTab apiKey={apiKey} />}
          {activeTab === "engagement_prefs" && <EngagementPrefsTab apiKey={apiKey} />}
          {activeTab === "coach_alerts" && (
            <CoachAlertsSdkTab apiKey={apiKey} onJumpTab={(tab) => selectTab(tab as TabKey)} />
          )}
          {activeTab === "finops_siem_mcp" && <FinOpsSiemMcpTab apiKey={apiKey} />}
          {activeTab === "team_onboarding" && (
            <TeamOnboardingTab
              apiKey={apiKey}
              currentUser={currentUser}
              onSessionTokenChange={(tok, usr) => {
                setApiKey(tok);
                setCurrentUser(usr);
              }}
              onLogout={() => void onLogoutCustomer()}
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
                      {t("Payload & Guard Sandbox", "Payload & Sandbox Guard")}
                    </h2>
                    <div className="flex flex-wrap gap-2">
                      {(Object.keys(PRESETS) as Array<keyof typeof PRESETS>).map((k) => (
                        <button
                          key={k}
                          type="button"
                          onClick={() => applyPreset(k)}
                          className="rounded-md border border-zinc-700 bg-zinc-800/80 px-2.5 py-1 text-xs text-zinc-200 transition hover:border-zinc-500 hover:bg-zinc-800"
                        >
                          {lang === "id" ? PRESETS[k].labelId : PRESETS[k].labelEn}
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <label className="block text-xs text-zinc-400">
                      {t("Stream Type", "Jenis Stream")}
                      <select
                        value={streamType}
                        onChange={(e) => {
                          const v = e.target.value as "transactional" | "broadcast";
                          setStreamType(v);
                          setStream(v === "broadcast" ? "mkt-default" : "tx-default");
                        }}
                        className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                      >
                        <option value="transactional">
                          {t("Transactional (tx-default)", "Transaksional (tx-default)")}
                        </option>
                        <option value="broadcast">
                          {t("Broadcast / Marketing (mkt-default)", "Siaran / Pemasaran (mkt-default)")}
                        </option>
                      </select>
                    </label>
                    <label className="block text-xs text-zinc-400">
                      {t("Idempotency-Key (optional)", "Idempotency-Key (opsional)")}
                      <input
                        value={idempotencyKey}
                        onChange={(e) => setIdempotencyKey(e.target.value)}
                        placeholder="otp-user-88412"
                        className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                      />
                    </label>
                    <label className="block text-xs text-zinc-400">
                      {t("From", "Pengirim (From)")}
                      <input
                        value={from}
                        onChange={(e) => setFrom(e.target.value)}
                        className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                      />
                    </label>
                    <label className="block text-xs text-zinc-400">
                      {t("To (comma-separated)", "Penerima (pisahkan koma)")}
                      <input
                        value={to}
                        onChange={(e) => setTo(e.target.value)}
                        className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                      />
                    </label>
                  </div>

                  <label className="mt-3 block text-xs text-zinc-400">
                    {t("Subject", "Subjek")}
                    <input
                      value={subject}
                      onChange={(e) => setSubject(e.target.value)}
                      className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-sm text-zinc-100"
                    />
                  </label>

                  <div className="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <label className="block text-xs text-zinc-400">
                      {t("HTML Body", "Isi HTML")}
                      <textarea
                        rows={4}
                        value={html}
                        onChange={(e) => setHtml(e.target.value)}
                        className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-xs text-zinc-100"
                      />
                    </label>
                    <label className="block text-xs text-zinc-400">
                      {t("Plain-Text Body", "Isi Teks Polos")}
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
                      {t("Simulated Attachment:", "Lampiran Simulasi:")}
                      <input
                        value={attachment}
                        onChange={(e) => setAttachment(e.target.value)}
                        placeholder="invoice.pdf / malware.apk"
                        className="rounded-md border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-xs text-zinc-100"
                      />
                    </label>
                    <label className="flex items-center gap-1.5">
                      <input type="checkbox" checked={checkDns} onChange={(e) => setCheckDns(e.target.checked)} />
                      {t("Live DNS Audit", "Audit DNS Langsung")}
                    </label>
                    <label className="flex items-center gap-1.5">
                      <input
                        type="checkbox"
                        checked={zeroRetention}
                        onChange={(e) => setZeroRetention(e.target.checked)}
                      />
                      {t("Zero Body Retention (OTP)", "Tanpa Simpan Isi (OTP)")}
                    </label>
                  </div>

                  <div className="mt-5 flex flex-wrap gap-2.5">
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void onGuardCheck()}
                      className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-4 py-2 text-xs font-medium text-emerald-300 transition hover:bg-emerald-500/25 disabled:opacity-50"
                    >
                      {t("Run Pre-Send Guard Check", "Jalankan Cek Guard Pra-Kirim")}
                    </button>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void onSendEmail()}
                      className="rounded-lg bg-zinc-100 px-4 py-2 text-xs font-semibold text-zinc-950 transition hover:bg-white disabled:opacity-50"
                    >
                      {t("Send Single (POST /v1/emails)", "Kirim Tunggal (/v1/emails)")}
                    </button>
                    <button
                      type="button"
                      disabled={busy}
                      onClick={() => void onSendBatchSample()}
                      className="rounded-lg border border-zinc-700 bg-zinc-900 px-3.5 py-2 text-xs font-medium text-zinc-200 transition hover:border-zinc-500 disabled:opacity-50"
                    >
                      {t("Send Batch (/v1/emails/batch)", "Kirim Batch (/v1/emails/batch)")}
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
                    {t("4-Layer Guard Verdict", "Putusan Guard 4-Lapis")}
                  </h2>

                  {!checkResult && !sendResult && (
                    <p className="rounded-lg border border-dashed border-zinc-800 p-6 text-center text-xs text-zinc-500">
                      {t(
                        "Pick a preset and run a Pre-Send Guard Check or live send to inspect L1–L4 verdicts.",
                        "Pilih contoh payload dan jalankan Cek Guard atau pengiriman langsung untuk meninjau hasil L1–L4."
                      )}
                    </p>
                  )}

                  {checkResult && (
                    <div className="space-y-4">
                      <div className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950 p-4">
                        <div>
                          <div className="text-xs text-zinc-400">
                            {t("Deliverability Score", "Skor Deliverability")}
                          </div>
                          <div className="mt-0.5 text-3xl font-bold text-zinc-100 tabular-nums">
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
                            {t("Grade", "Nilai")} {checkResult.grade}
                          </span>
                          <div className="mt-1 font-mono text-xs uppercase text-zinc-400 tabular-nums">
                            {checkResult.predicted_verdict} ({checkResult.guard.latency_ms}ms)
                          </div>
                        </div>
                      </div>

                      <div className="grid grid-cols-2 gap-3 font-mono text-xs tabular-nums">
                        <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                          <div className="text-zinc-500">{t("L3 Spam Score", "Skor Spam L3")}</div>
                          <div className="mt-1 text-base text-zinc-100">
                            {checkResult.guard.spam_score} / {checkResult.guard.spam_threshold}
                          </div>
                        </div>
                        <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                          <div className="text-zinc-500">{t("L4 AI Phish Score", "Skor Phishing AI L4")}</div>
                          <div className="mt-1 text-base text-zinc-100">
                            {checkResult.guard.ai_phish_score} ({checkResult.guard.ai_threat_category})
                          </div>
                        </div>
                      </div>

                      {checkResult.dns_audit && (
                        <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-xs">
                          <div className="mb-1.5 font-semibold text-zinc-300">
                            {t("DNS Audit", "Audit DNS")} ({checkResult.dns_audit.domain})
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

                      {(checkResult.guard.triggered_symbols ?? []).length > 0 && (
                        <div className="space-y-2">
                          <div className="text-xs font-semibold text-zinc-400">
                            {t("Triggered Guard Symbols", "Simbol Guard Terpicu")}
                          </div>
                          {(checkResult.guard.triggered_symbols ?? []).map((sym, idx) => (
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
                        <span className="text-zinc-400">{t("API Response", "Respons API")}</span>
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
                    {t("Recent Delivery & Guard Audit Log", "Log Pengiriman & Audit Guard Terbaru")}
                  </h2>
                  <button
                    type="button"
                    onClick={() => void refreshStatus()}
                    className="rounded-md border border-zinc-700 px-2.5 py-1 text-xs text-zinc-300 hover:bg-zinc-800"
                  >
                    {t("Refresh", "Muat Ulang")}
                  </button>
                </div>

                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs tabular-nums">
                    <thead className="border-b border-zinc-800 font-mono text-zinc-500">
                      <tr>
                        <th className="py-2 pr-4">{t("Message ID", "ID Pesan")}</th>
                        <th className="py-2 pr-4">{t("Stream / Backend", "Stream / Backend")}</th>
                        <th className="py-2 pr-4">{t("Recipient", "Penerima")}</th>
                        <th className="py-2 pr-4">{t("Subject", "Subjek")}</th>
                        <th className="py-2 pr-4">{t("Verdict / Status", "Putusan / Status")}</th>
                        <th className="py-2">{t("Scores (Spam / AI)", "Skor (Spam / AI)")}</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-zinc-800/70">
                      {logs.length === 0 ? (
                        <tr>
                          <td colSpan={6} className="py-6 text-center text-zinc-500">
                            {t("No messages sent yet in this session.", "Belum ada pesan terkirim pada sesi ini.")}
                          </td>
                        </tr>
                      ) : (
                        logs.map((row) => (
                          <tr key={row.id} className="font-mono">
                            <td className="py-2.5 pr-4 text-zinc-400">{row.id}</td>
                            <td className="py-2.5 pr-4 text-zinc-300">
                              {row.stream} / <span className="text-zinc-500">{row.delivery_backend}</span>
                            </td>
                            <td className="py-2.5 pr-4 text-zinc-200">{(row.to ?? []).join(", ")}</td>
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
        </div>
      </main>
    </div>
  );
}
