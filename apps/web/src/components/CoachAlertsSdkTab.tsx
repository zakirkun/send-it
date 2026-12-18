"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { resolveConsoleRoute } from "@/components/console/consoleRoutes";
import { API_BASE } from "@/lib/api";
import {
  createWorkspaceAlert,
  deleteWorkspaceAlert,
  dispatchTestWorkspaceAlert,
  fetchDeliverabilityCoach,
  fetchWorkspaceAlerts,
  HealthCoachReport,
  updateWorkspaceAlert,
  WorkspaceAlertDelivery,
  WorkspaceAlertRule,
} from "@/lib/engagementDeliverabilityApi";
import { useI18n } from "@/lib/i18n";

type SDKLang = "curl" | "typescript" | "go" | "python" | "php" | "smtp";

export function CoachAlertsSdkTab({
  apiKey,
  onJumpTab,
}: {
  apiKey: string;
  onJumpTab?: (tab: string) => void;
}) {
  const { lang, t } = useI18n();
  const [coach, setCoach] = useState<HealthCoachReport | null>(null);
  const [rules, setRules] = useState<WorkspaceAlertRule[]>([]);
  const [deliveries, setDeliveries] = useState<WorkspaceAlertDelivery[]>([]);

  // New Alert Form
  const [alName, setAlName] = useState("Quota 80% Slack Warning");
  const [alTrigger, setAlTrigger] = useState("quota_threshold");
  const [alThreshold, setAlThreshold] = useState(80);
  const [alChannel, setAlChannel] = useState("slack");
  const [alDest, setAlDest] = useState("#email-ops");

  // Interactive Multi-Language SDK Generator
  const [sdkLang, setSdkLang] = useState<SDKLang>("typescript");
  const [sdkTemplate, setSdkTemplate] = useState("otp-login");
  const [sdkLocale, setSdkLocale] = useState("id");
  const [sdkStream, setSdkStream] = useState("tx-otp");
  const [copied, setCopied] = useState(false);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const [cRes, aRes] = await Promise.all([
        fetchDeliverabilityCoach(apiKey),
        fetchWorkspaceAlerts(apiKey),
      ]);
      setCoach(cRes);
      setRules(aRes.rules ?? []);
      setDeliveries(aRes.deliveries ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Health Coach & Alerts");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  const generatedSnippet = useMemo(() => {
    const keyHint =
      !apiKey || apiKey.startsWith("usrsess_") ? "sk_live_YOUR_API_KEY" : apiKey;
    const sdkBaseUrl =
      API_BASE ||
      (typeof window !== "undefined" ? window.location.origin : "https://api.send-it.io");
    switch (sdkLang) {
      case "curl":
        return `curl -X POST ${sdkBaseUrl}/v1/emails \\
  -H "Authorization: Bearer ${keyHint}" \\
  -H "Idempotency-Key: otp-$(date +%s)" \\
  -H "Content-Type: application/json" \\
  -d '{
    "stream": "${sdkStream}",
    "from": "Acme Security <no-reply@acme.co.id>",
    "to": ["budi@gmail.com"],
    "template_id": "${sdkTemplate}",
    "locale": "${sdkLocale}",
    "variables": { "name": "Budi", "otp_code": "492810", "expires_minutes": "5" }
  }'`;
      case "typescript":
        return `import { SendIt } from "@send-it/sdk";

const sendit = new SendIt("${keyHint}", { baseUrl: "${sdkBaseUrl}" });

const res = await sendit.emails.send(
  {
    stream: "${sdkStream}",
    from: "Acme Security <no-reply@acme.co.id>",
    to: ["budi@gmail.com"],
    template_id: "${sdkTemplate}",
    locale: "${sdkLocale}",
    variables: { name: "Budi", otp_code: "492810", expires_minutes: "5" },
  },
  { idempotencyKey: crypto.randomUUID() }
);
console.log(res.id, res.status);`;
      case "go":
        return `package main

import (
\t"context"
\t"fmt"
\tsendit "github.com/send-it/sendit-go"
)

func main() {
\tclient := sendit.NewClient("${keyHint}", sendit.WithBaseURL("${sdkBaseUrl}"))
\tres, err := client.SendEmail(context.Background(), &sendit.SendEmailRequest{
\t\tStream:     "${sdkStream}",
\t\tFrom:       "Acme Security <no-reply@acme.co.id>",
\t\tTo:         []string{"budi@gmail.com"},
\t\tTemplateID: "${sdkTemplate}",
\t\tLocale:     "${sdkLocale}",
\t\tVariables:  map[string]any{"name": "Budi", "otp_code": "492810"},
\t}, "otp-idem-001")
\tfmt.Println(res, err)
}`;
      case "python":
        return `import requests

resp = requests.post(
    "${sdkBaseUrl}/v1/emails",
    headers={
        "Authorization": "Bearer ${keyHint}",
        "Idempotency-Key": "otp-001",
    },
    json={
        "stream": "${sdkStream}",
        "from": "Acme Security <no-reply@acme.co.id>",
        "to": ["budi@gmail.com"],
        "template_id": "${sdkTemplate}",
        "locale": "${sdkLocale}",
        "variables": {"name": "Budi", "otp_code": "492810"},
    },
    timeout=10,
)
print(resp.json())`;
      case "php":
        return `Http::withToken('${keyHint}')
    ->withHeaders(['Idempotency-Key' => Str::uuid()->toString()])
    ->post('${sdkBaseUrl}/v1/emails', [
        'stream'      => '${sdkStream}',
        'from'        => 'Acme Security <no-reply@acme.co.id>',
        'to'          => ['budi@gmail.com'],
        'template_id' => '${sdkTemplate}',
        'locale'      => '${sdkLocale}',
        'variables'   => ['name' => 'Budi', 'otp_code' => '492810'],
    ]);`;
      case "smtp":
        return `// Nodemailer / Native Linux Postfix Relay (STARTTLS Port 587)
const transporter = nodemailer.createTransport({
  host: "smtp.send-it.io",
  port: 587,
  secure: false, // upgrades via STARTTLS
  auth: { user: "sendit", pass: "${keyHint}" },
});`;
    }
  }, [apiKey, sdkLang, sdkTemplate, sdkLocale, sdkStream]);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Deliverability Health Coach, Proactive Alerts &amp; SDK Generator</h2>
        <p className="text-xs text-zinc-400">
          Live 0–100 bilingual (EN/ID) Deliverability Advisor, Slack/Discord/Webhook/Email proactive alerting, and copy-paste SDK snippets.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Deliverability Health Coach */}
      {coach && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-4 flex flex-wrap items-center justify-between gap-4">
            <div>
              <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Deliverability Health Coach
              </h3>
              <p className="mt-1 text-xs text-zinc-400">
                Composite score across Domain Auth, Reputation Compliance, List Hygiene &amp; Proactive Alerts.
              </p>
            </div>
            <div className="flex items-center gap-3 font-mono">
              <div className="text-right">
                <div className="text-3xl font-bold text-emerald-300">{coach.score}/100</div>
                <div className="text-[11px] uppercase text-zinc-400">Grade {coach.grade} · {coach.status}</div>
              </div>
            </div>
          </div>

          <div className="mb-4 grid grid-cols-2 gap-2 font-mono text-[11px] sm:grid-cols-4">
            {Object.entries(coach.breakdown).map(([k, v]) => (
              <div key={k} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="text-zinc-500">{k.replace(/_/g, " ")}</div>
                <div className="mt-1 text-base font-bold text-zinc-100">{v} pts</div>
              </div>
            ))}
          </div>

          <div className="space-y-2 text-xs">
            {coach.actions.map((a, idx) => (
              <div key={idx} className="flex flex-wrap items-start justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3.5">
                <div>
                  <div className="flex items-center gap-2 font-mono">
                    <span
                      className={`rounded px-1.5 py-0.5 text-[10px] font-bold uppercase ${
                        a.severity === "critical"
                          ? "bg-rose-500/25 text-rose-300"
                          : a.severity === "warning"
                            ? "bg-amber-500/20 text-amber-300"
                            : "bg-sky-500/20 text-sky-300"
                      }`}
                    >
                      {a.severity} (+{a.impact_points} pts)
                    </span>
                    <span className="font-semibold text-zinc-100">
                      {lang === "id" ? a.title_id || a.title_en : a.title_en}
                    </span>
                  </div>
                  <div className="mt-1 text-zinc-300">
                    {lang === "id" ? a.fix_step_id || a.fix_step_en : a.fix_step_en}
                  </div>
                </div>
                <Link
                  href={resolveConsoleRoute(a.target_route || a.target_tab)}
                  onClick={() => onJumpTab?.(a.target_route || a.target_tab)}
                  className="shrink-0 rounded-lg border border-emerald-500/40 px-3 py-1.5 font-mono text-[11px] text-emerald-300 hover:bg-emerald-500/10"
                >
                  {t("Fix Now →", "Perbaiki Sekarang →")}
                </Link>
              </div>
            ))}
            {coach.actions.length === 0 && (
              <div className="rounded-lg border border-emerald-500/30 bg-emerald-500/10 p-3 text-emerald-300">
                Excellent! Zero deliverability action items detected. Your workspace is fully aligned for inbox placement.
              </div>
            )}
          </div>
        </section>
      )}

      {/* Proactive Workspace Alerts */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Proactive Workspace Alert Rules ({rules.length})
        </h3>
        <div className="mb-4 space-y-2 font-mono text-xs">
          {rules.map((r) => (
            <div key={r.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <span className="font-semibold text-zinc-100">{r.name}</span>
                <span className="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-amber-300">
                  {r.trigger_type} &gt;= {r.threshold_pct}%
                </span>
                <span className="ml-2 text-[11px] text-sky-300">{r.channel}: {r.destination}</span>
              </div>
              <div className="flex gap-1.5 text-[11px]">
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      const d = await dispatchTestWorkspaceAlert(apiKey, r.id);
                      setNotice(`Dispatched test alert to ${d.channel} (${d.destination}): status=${d.status}.`);
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Test alert failed");
                    }
                  }}
                  className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300"
                >
                  {t("Test Alert", "Uji Peringatan")}
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await updateWorkspaceAlert(apiKey, r.id, { enabled: !r.enabled });
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Toggle alert failed");
                    }
                  }}
                  className="rounded border border-zinc-700 px-2.5 py-1 text-zinc-300"
                >
                  {r.enabled ? t("Disable", "Nonaktifkan") : t("Enable", "Aktifkan")}
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await deleteWorkspaceAlert(apiKey, r.id);
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Delete alert failed");
                    }
                  }}
                  className="rounded border border-rose-500/40 px-2.5 py-1 text-rose-300"
                >
                  {t("Delete", "Hapus")}
                </button>
              </div>
            </div>
          ))}
        </div>

        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setErr(null);
            try {
              await createWorkspaceAlert(apiKey, {
                name: alName,
                trigger_type: alTrigger,
                threshold_pct: Number(alThreshold),
                channel: alChannel,
                destination: alDest,
              });
              setNotice(`Created alert rule "${alName}".`);
              await load();
            } catch (ex) {
              setErr(ex instanceof Error ? ex.message : "Failed to create alert rule");
            }
          }}
          className="grid gap-2 border-t border-zinc-800 pt-3 text-xs sm:grid-cols-6"
        >
          <input value={alName} onChange={(e) => setAlName(e.target.value)} placeholder="Rule Name" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100 sm:col-span-2" />
          <select value={alTrigger} onChange={(e) => setAlTrigger(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100">
            <option value="complaint_rate_warning">complaint_rate_warning</option>
            <option value="bounce_rate_spike">bounce_rate_spike</option>
            <option value="domain_dns_drift">domain_dns_drift</option>
            <option value="webhook_failure_streak">webhook_failure_streak</option>
            <option value="quota_threshold">quota_threshold</option>
            <option value="trust_circuit_breaker">trust_circuit_breaker</option>
          </select>
          <select value={alChannel} onChange={(e) => setAlChannel(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100">
            <option value="slack">slack</option>
            <option value="discord">discord</option>
            <option value="telegram">telegram</option>
            <option value="webhook">webhook (HTTP URL)</option>
            <option value="email">email</option>
          </select>
          <input value={alDest} onChange={(e) => setAlDest(e.target.value)} placeholder="#channel or https://..." className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <div className="flex gap-1.5">
            <input type="number" step="0.05" value={alThreshold} onChange={(e) => setAlThreshold(Number(e.target.value))} className="w-16 rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100" />
            <button type="submit" className="flex-1 rounded bg-emerald-500 font-medium text-zinc-950">Add</button>
          </div>
        </form>

        {deliveries.length > 0 && (
          <div className="mt-4 space-y-1 border-t border-zinc-800 pt-3 font-mono text-[11px]">
            <div className="text-zinc-500">Recent Alert Deliveries</div>
            {deliveries.slice(0, 5).map((d) => (
              <div key={d.id} className="flex justify-between rounded bg-zinc-950 px-3 py-1.5 text-zinc-300">
                <span>{d.summary}</span>
                <span className="text-emerald-400">{d.status}</span>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Live Multi-Language SDK Code Generator */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Interactive Multi-Language SDK &amp; SMTP Code Generator
          </h3>
          <div className="flex flex-wrap gap-1.5 font-mono text-[11px]">
            {(["curl", "typescript", "go", "python", "php", "smtp"] as SDKLang[]).map((l) => (
              <button
                key={l}
                type="button"
                onClick={() => setSdkLang(l)}
                className={`rounded border px-2.5 py-1 uppercase ${
                  sdkLang === l ? "border-emerald-500 bg-emerald-500/15 text-emerald-300" : "border-zinc-800 bg-zinc-950 text-zinc-400"
                }`}
              >
                {l}
              </button>
            ))}
          </div>
        </div>

        <div className="mb-3 grid grid-cols-3 gap-2 font-mono text-xs">
          <input value={sdkStream} onChange={(e) => setSdkStream(e.target.value)} placeholder="stream" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
          <input value={sdkTemplate} onChange={(e) => setSdkTemplate(e.target.value)} placeholder="template_id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
          <div className="flex gap-2">
            <select value={sdkLocale} onChange={(e) => setSdkLocale(e.target.value)} className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 text-zinc-100">
              <option value="id">Locale: ID</option>
              <option value="en">Locale: EN</option>
            </select>
            <button
              type="button"
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(generatedSnippet);
                  setCopied(true);
                  setTimeout(() => setCopied(false), 1800);
                } catch {
                  setErr("Clipboard blocked; select and copy the code snippet directly.");
                }
              }}
              className="rounded bg-emerald-500 px-3 font-medium text-zinc-950"
            >
              {copied ? "Copied!" : "Copy"}
            </button>
          </div>
        </div>

        <pre className="overflow-auto rounded-xl border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs text-emerald-300">
          {generatedSnippet}
        </pre>
      </section>
    </div>
  );
}
