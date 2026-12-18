"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import {
  ContactEngagementItem,
  fetchEngagementContacts,
  fetchPreferenceConfig,
  mintPreferenceToken,
  PreferenceCenterConfig,
  recordEngagementEvent,
  runAutoSunsetSweep,
  SunsetPolicy,
  updatePreferenceConfig,
  updateSunsetPolicy,
} from "@/lib/engagementDeliverabilityApi";
import { useI18n } from "@/lib/i18n";

export function EngagementPrefsTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [contacts, setContacts] = useState<ContactEngagementItem[]>([]);
  const [selectedEmail, setSelectedEmail] = useState<string>("");
  const [tierFilter, setTierFilter] = useState("all");
  const [sunsetPolicy, setSunsetPolicy] = useState<SunsetPolicy | null>(null);
  const selected = contacts.find((c) => c.email === selectedEmail) ?? null;

  // Preference Center Branding & Token Generator
  const [prefCfg, setPrefCfg] = useState<PreferenceCenterConfig | null>(null);
  const [samplePath, setSamplePath] = useState("");
  const [mintEmail, setMintEmail] = useState("vip@nusantara.co.id");
  const [mintedPath, setMintedPath] = useState("");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const [cRes, pRes] = await Promise.all([
        fetchEngagementContacts(apiKey, tierFilter === "all" ? "" : tierFilter),
        fetchPreferenceConfig(apiKey),
      ]);
      setContacts(cRes.items ?? []);
      setSunsetPolicy(cRes.sunset_policy);
      setPrefCfg(pRes.config);
      setSamplePath(pRes.sample_path);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Engagement & Preferences");
    }
  }, [apiKey, tierFilter]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Contact 360°, Engagement Scoring, Auto-Sunset &amp; Preference Center</h2>
        <p className="text-xs text-zinc-400">
          Rank contacts (VIP / Engaged / Slipping / Cold), automatically sunset dormant subscribers to protect inbox placement, and host a zero-login bilingual Preference Center.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Contact 360° & Engagement Scoring */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Contact 360° Engagement Scoring ({contacts.length})
          </h3>
          <div className="flex gap-1.5 font-mono text-[11px]">
            {["all", "VIP", "Engaged", "Slipping", "Cold"].map((t) => (
              <button
                key={t}
                type="button"
                onClick={() => setTierFilter(t)}
                className={`rounded border px-2 py-0.5 ${
                  tierFilter === t ? "border-emerald-500 bg-emerald-500/15 text-emerald-300" : "border-zinc-800 bg-zinc-950 text-zinc-400"
                }`}
              >
                {t}
              </button>
            ))}
          </div>
        </div>

        <div className="grid gap-4 lg:grid-cols-12">
          <div className="space-y-2 font-mono text-xs lg:col-span-7">
            {contacts.map((c) => (
              <div
                key={c.email}
                onClick={() => setSelectedEmail(c.email)}
                className={`cursor-pointer rounded-lg border p-3 transition ${
                  selected?.email === c.email ? "border-emerald-500 bg-emerald-500/10" : "border-zinc-800 bg-zinc-950 hover:border-zinc-700"
                }`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <span className="font-semibold text-zinc-100">{c.email}</span>
                    {c.full_name && <span className="ml-2 text-zinc-500">({c.full_name})</span>}
                  </div>
                  <div className="flex items-center gap-1.5 text-[10px]">
                    <span
                      className={`rounded px-1.5 py-0.5 font-bold ${
                        c.tier === "VIP"
                          ? "bg-emerald-500/20 text-emerald-300"
                          : c.tier === "Engaged"
                            ? "bg-sky-500/20 text-sky-300"
                            : c.tier === "Slipping"
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-rose-500/20 text-rose-300"
                      }`}
                    >
                      {c.tier} ({c.score}/100)
                    </span>
                    {c.auto_sunsetted && (
                      <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-amber-300">SUNSETTED</span>
                    )}
                  </div>
                </div>
                <div className="mt-1 flex items-center justify-between text-[11px] text-zinc-500">
                  <span>Sent: {c.emails_sent} · Opened: {c.emails_opened} · Clicked: {c.emails_clicked}</span>
                  <button
                    type="button"
                    onClick={async (e) => {
                      e.stopPropagation();
                      setErr(null);
                      try {
                        await recordEngagementEvent(apiKey, {
                          email: c.email,
                          event_type: "clicked",
                          detail: "Simulated click in Contact 360°",
                        });
                        setNotice(`Recorded click event for ${c.email}; score recalculated.`);
                        await load();
                      } catch (ex) {
                        setErr(ex instanceof Error ? ex.message : "Failed to record click event");
                      }
                    }}
                    className="rounded border border-zinc-700 px-2 py-0.5 text-zinc-300 hover:border-emerald-500"
                  >
                    + Simulate Click
                  </button>
                </div>
              </div>
            ))}
          </div>

          <div className="rounded-xl border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs lg:col-span-5">
            {selected ? (
              <div className="space-y-3">
                <div className="border-b border-zinc-800 pb-2">
                  <div className="font-semibold text-zinc-100">{selected.email}</div>
                  <div className="text-[11px] text-emerald-300">
                    Tier: {selected.tier} · Score {selected.score}/100
                  </div>
                </div>
                <div className="text-[11px] text-zinc-400">Contact 360° Timeline ({selected.timeline.length})</div>
                <div className="space-y-2 text-[11px]">
                  {selected.timeline.map((ev, i) => (
                    <div key={i} className="rounded border border-zinc-800 bg-zinc-900/60 p-2">
                      <span className="font-semibold uppercase text-emerald-300">{ev.type}</span>
                      <div className="text-zinc-300">{ev.detail}</div>
                    </div>
                  ))}
                </div>
              </div>
            ) : (
              <div className="flex h-40 items-center justify-center text-zinc-500">
                Click any contact to open their 360° Engagement Timeline.
              </div>
            )}
          </div>
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Automated Sunset Policy */}
        {sunsetPolicy && (
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Automated Sunset Policy (Reputation Shield)
            </h3>
            <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
              <label className="flex items-center gap-2 text-zinc-300">
                <input
                  type="checkbox"
                  checked={Boolean(sunsetPolicy.enabled)}
                  onChange={(e) => setSunsetPolicy({ ...sunsetPolicy, enabled: e.target.checked })}
                />
                {t("Enable Automated Daily Sunset", "Aktifkan Sunset Otomatis Harian")}
              </label>
              <select
                value={sunsetPolicy.action || "suppress"}
                onChange={(e) => setSunsetPolicy({ ...sunsetPolicy, action: e.target.value })}
                className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-zinc-100"
              >
                <option value="suppress">suppress</option>
                <option value="tag_cold">tag_cold</option>
                <option value="reengagement_drip">reengagement_drip</option>
              </select>
            </div>
            <div className="grid grid-cols-2 gap-2">
              <label className="text-zinc-400">
                Inactive Days Threshold
                <input
                  type="number"
                  value={sunsetPolicy.inactive_days}
                  onChange={(e) => setSunsetPolicy({ ...sunsetPolicy, inactive_days: Number(e.target.value) })}
                  className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
                />
              </label>
              <label className="text-zinc-400">
                Min Sends Without Open
                <input
                  type="number"
                  value={sunsetPolicy.min_sends_without_open}
                  onChange={(e) => setSunsetPolicy({ ...sunsetPolicy, min_sends_without_open: Number(e.target.value) })}
                  className="mt-1 w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
                />
              </label>
            </div>
            <div className="mt-4 flex flex-wrap gap-2">
              <button
                type="button"
                onClick={async () => {
                  setErr(null);
                  try {
                    await updateSunsetPolicy(apiKey, sunsetPolicy);
                    setNotice("Updated Auto-Sunset policy settings.");
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Failed to save sunset policy");
                  }
                }}
                className="rounded-lg border border-zinc-700 px-3 py-1.5 text-zinc-200 hover:bg-zinc-800"
              >
                Save Policy
              </button>
              <button
                type="button"
                onClick={async () => {
                  setErr(null);
                  try {
                    const res = await runAutoSunsetSweep(apiKey);
                    setNotice(
                      res.sunsetted_count > 0
                        ? `Auto-Sunset suppressed ${res.sunsetted_count} Cold contact(s): ${(res.sunsetted_emails ?? []).join(", ")}`
                        : "Auto-Sunset sweep complete: 0 unengaged cold contacts matched."
                    );
                    await load();
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Auto-Sunset sweep failed");
                  }
                }}
                className="rounded-lg bg-amber-400 px-3.5 py-1.5 font-semibold text-zinc-950 hover:bg-amber-300"
              >
                Run Auto-Sunset Sweep Now
              </button>
            </div>
          </section>
        )}

        {/* Hosted Branded Preference Center Customizer */}
        {prefCfg && (
          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
            <div className="mb-3 flex items-center justify-between">
              <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Hosted Preference Center (/preferences/[token])
              </h3>
              {samplePath && (
                <Link
                  href={samplePath}
                  className="font-mono text-[11px] text-emerald-400 hover:underline"
                >
                  Open Live Preview →
                </Link>
              )}
            </div>
            <div className="grid grid-cols-2 gap-2">
              <input
                value={prefCfg.brand_name}
                onChange={(e) => setPrefCfg({ ...prefCfg, brand_name: e.target.value })}
                placeholder="Brand Name"
                className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100"
              />
              <input
                value={prefCfg.support_email}
                onChange={(e) => setPrefCfg({ ...prefCfg, support_email: e.target.value })}
                placeholder="Privacy Support Email"
                className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
              />
            </div>
            <button
              type="button"
              onClick={async () => {
                setErr(null);
                try {
                  await updatePreferenceConfig(apiKey, prefCfg);
                  setNotice("Saved Hosted Preference Center branding.");
                } catch (ex) {
                  setErr(ex instanceof Error ? ex.message : "Failed to save branding");
                }
              }}
              className="mt-2.5 rounded-lg bg-emerald-500 px-3.5 py-1.5 font-medium text-zinc-950"
            >
              Save Branding
            </button>

            <div className="mt-4 border-t border-zinc-800 pt-3">
              <div className="mb-1.5 text-zinc-400">Generate Zero-Login Subscriber Link (HMAC-SHA256)</div>
              <div className="flex gap-2">
                <input
                  value={mintEmail}
                  onChange={(e) => setMintEmail(e.target.value)}
                  placeholder="subscriber@email.com"
                  className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100"
                />
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      const res = await mintPreferenceToken(apiKey, mintEmail);
                      setMintedPath(res.path);
                      setNotice(`Generated signed preference link for ${res.email}.`);
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Failed to mint preference token");
                    }
                  }}
                  className="rounded border border-sky-500/40 px-3 py-1.5 text-sky-300"
                >
                  Mint Link
                </button>
              </div>
              {mintedPath && (
                <div className="mt-2 font-mono text-[11px]">
                  <Link href={mintedPath} className="break-all text-emerald-400 hover:underline">
                    Open Subscriber Page: {mintedPath} →
                  </Link>
                </div>
              )}
            </div>
          </section>
        )}
      </div>
    </div>
  );
}
