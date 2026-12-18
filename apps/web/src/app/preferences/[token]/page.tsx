"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import {
  fetchPublicPreferences,
  PreferenceCenterConfig,
  savePublicPreferences,
  SubscriberPreference,
} from "@/lib/engagementDeliverabilityApi";

export default function HostedPreferenceCenterPage() {
  const params = useParams<{ token: string }>();
  const token = typeof params?.token === "string" ? decodeURIComponent(params.token) : "";

  const [config, setConfig] = useState<PreferenceCenterConfig | null>(null);
  const [pref, setPref] = useState<SubscriberPreference | null>(null);
  const [topics, setTopics] = useState<Record<string, boolean>>({});
  const [frequency, setFrequency] = useState("all");
  const [lang, setLang] = useState<"en" | "id">("en");
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!token) return;
    setErr(null);
    try {
      const res = await fetchPublicPreferences(token);
      setConfig(res.config);
      setPref(res.preference);
      setTopics(res.preference.subscribed_topics ?? {});
      setFrequency(res.preference.frequency || "all");
      if (res.config.default_locale === "id") setLang("id");
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Invalid or expired preference link.");
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onSave(globalUnsub: boolean) {
    setBusy(true);
    setErr(null);
    setNotice(null);
    try {
      const saved = await savePublicPreferences(token, {
        subscribed_topics: topics,
        frequency,
        global_unsubscribed: globalUnsub,
      });
      setPref(saved);
      setTopics(saved.subscribed_topics ?? {});
      setNotice(
        globalUnsub
          ? lang === "id"
            ? "Anda telah berhenti berlangganan seluruh email pemasaran (tercatat pada UU PDP Consent Ledger)."
            : "You have been unsubscribed from all marketing emails (recorded in UU PDP / GDPR Consent Ledger)."
          : lang === "id"
            ? "Preferensi email Anda berhasil disimpan."
            : "Your email preferences have been saved."
      );
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to save preferences");
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col justify-center px-6 py-12">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/80 p-6 shadow-xl">
        <div className="mb-4 flex items-center justify-between border-b border-zinc-800 pb-4">
          <div>
            <h1 className="text-lg font-semibold text-zinc-100">
              {config?.brand_name ?? "Send-It Preference Center"}
            </h1>
            <p className="font-mono text-xs text-zinc-400">
              {pref ? pref.email : "Zero-Login Compliant Subscription Manager"}
            </p>
          </div>
          <div className="flex gap-1 font-mono text-[11px]">
            <button
              type="button"
              onClick={() => setLang("en")}
              className={`rounded border px-2 py-0.5 ${lang === "en" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}
            >
              EN
            </button>
            <button
              type="button"
              onClick={() => setLang("id")}
              className={`rounded border px-2 py-0.5 ${lang === "id" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}
            >
              ID
            </button>
          </div>
        </div>

        {err && <div className="mb-4 rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
        {notice && <div className="mb-4 rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

        {config && pref && (
          <div className="space-y-5 text-xs">
            <div>
              <div className="mb-2 font-semibold uppercase tracking-wider text-zinc-400">
                {lang === "id" ? "Pilih Topik Email" : "Choose Email Topics"}
              </div>
              <div className="space-y-2">
                {config.topics.map((t) => (
                  <label
                    key={t.key}
                    className="flex items-start gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-zinc-200"
                  >
                    <input
                      type="checkbox"
                      checked={Boolean(topics[t.key])}
                      onChange={(e) => setTopics({ ...topics, [t.key]: e.target.checked })}
                      className="mt-0.5"
                    />
                    <div>
                      <div className="font-medium text-zinc-100">{lang === "id" ? t.name_id : t.name_en}</div>
                      <div className="text-zinc-400">{t.description}</div>
                    </div>
                  </label>
                ))}
              </div>
            </div>

            <div>
              <div className="mb-2 font-semibold uppercase tracking-wider text-zinc-400">
                {lang === "id" ? "Frekuensi Pengiriman" : "Email Frequency"}
              </div>
              <div className="grid grid-cols-3 gap-2 font-mono text-[11px]">
                {[
                  { id: "all", en: "All Emails", idLabel: "Semua Email" },
                  { id: "weekly_digest", en: "Weekly Digest", idLabel: "Mingguan" },
                  { id: "paused_30d", en: "Pause 30 Days", idLabel: "Jeda 30 Hari" },
                ].map((opt) => (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => setFrequency(opt.id)}
                    className={`rounded-lg border py-2 ${
                      frequency === opt.id
                        ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                        : "border-zinc-800 bg-zinc-950 text-zinc-400"
                    }`}
                  >
                    {lang === "id" ? opt.idLabel : opt.en}
                  </button>
                ))}
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-800 pt-4">
              <button
                type="button"
                disabled={busy}
                onClick={() => void onSave(true)}
                className="rounded-lg border border-rose-500/40 px-3 py-2 text-rose-300 hover:bg-rose-500/10"
              >
                {lang === "id" ? "Berhenti Berlangganan Semua (RFC 8058)" : "Unsubscribe from All (RFC 8058)"}
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void onSave(false)}
                className="rounded-lg bg-emerald-500 px-5 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
              >
                {lang === "id" ? "Simpan Preferensi" : "Save Preferences"}
              </button>
            </div>

            <div className="flex items-center justify-between pt-2 font-mono text-[10px] text-zinc-500">
              <span>UU PDP (Law No. 27/2022) &amp; GDPR Compliant · Support: {config.support_email}</span>
              <Link href="/" className="text-emerald-400 hover:underline">Console →</Link>
            </div>
          </div>
        )}
      </div>
    </main>
  );
}
