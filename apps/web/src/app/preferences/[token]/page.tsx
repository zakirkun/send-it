"use client";

import { useParams } from "next/navigation";
import { useCallback, useEffect, useMemo, useState } from "react";
import {
  fetchPublicPreferences,
  PreferenceCenterConfig,
  savePublicPreferences,
  SubscriberPreference,
} from "@/lib/engagementDeliverabilityApi";

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;

function safeDecodeToken(raw: unknown): string {
  if (typeof raw !== "string") return "";
  try {
    return decodeURIComponent(raw);
  } catch {
    return "";
  }
}

export default function HostedPreferenceCenterPage() {
  const params = useParams<{ token: string }>();
  const token = useMemo(() => safeDecodeToken(params?.token), [params?.token]);

  const [config, setConfig] = useState<PreferenceCenterConfig | null>(null);
  const [pref, setPref] = useState<SubscriberPreference | null>(null);
  const [topics, setTopics] = useState<Record<string, boolean>>({});
  const [frequency, setFrequency] = useState("all");
  const [lang, setLang] = useState<"en" | "id">("en");
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    if (!token) {
      setErr(
        lang === "id"
          ? "Tautan preferensi tidak valid atau rusak."
          : "Invalid or malformed preference link."
      );
      return;
    }
    setErr(null);
    try {
      const res = await fetchPublicPreferences(token);
      setConfig(res.config);
      setPref(res.preference);
      setTopics(res.preference.subscribed_topics ?? {});
      setFrequency(res.preference.frequency || "all");
      if (res.config.default_locale === "id") setLang("id");
    } catch (e) {
      setErr(
        e instanceof Error
          ? e.message
          : lang === "id"
            ? "Tautan preferensi tidak valid atau sudah kedaluwarsa."
            : "Invalid or expired preference link."
      );
    }
  }, [token, lang]);

  useEffect(() => {
    void load();
  }, [load]);

  const accentHex =
    config?.accent_color && HEX_COLOR_RE.test(config.accent_color)
      ? config.accent_color
      : "#10b981";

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
            ? "Anda telah berhenti berlangganan seluruh email pemasaran (tercatat pada Buku Persetujuan UU PDP)."
            : "You have been unsubscribed from all marketing emails (recorded in UU PDP / GDPR Consent Ledger)."
          : lang === "id"
            ? "Preferensi email Anda berhasil disimpan."
            : "Your email preferences have been saved."
      );
    } catch (e) {
      setErr(
        e instanceof Error
          ? e.message
          : lang === "id"
            ? "Gagal menyimpan preferensi email."
            : "Failed to save preferences."
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="mx-auto flex min-h-screen max-w-xl flex-col justify-center px-6 py-12">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/80 p-6 shadow-xl">
        <div className="mb-4 flex items-center justify-between gap-3 border-b border-zinc-800 pb-4">
          <div className="min-w-0">
            <h1 className="truncate text-lg font-semibold text-zinc-100">
              {config?.brand_name ??
                (lang === "id" ? "Pusat Preferensi Email" : "Email Preference Center")}
            </h1>
            <p className="truncate font-mono text-xs text-zinc-400">
              {pref
                ? pref.email
                : lang === "id"
                  ? "Pengelola Langganan Tanpa Login (UU PDP & RFC 8058)"
                  : "Zero-Login Compliant Subscription Manager"}
            </p>
          </div>
          <div className="flex shrink-0 gap-1 font-mono text-[11px]">
            <button
              type="button"
              onClick={() => setLang("en")}
              className={`rounded border px-2 py-0.5 ${
                lang === "en" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"
              }`}
            >
              EN
            </button>
            <button
              type="button"
              onClick={() => setLang("id")}
              className={`rounded border px-2 py-0.5 ${
                lang === "id" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"
              }`}
            >
              ID
            </button>
          </div>
        </div>

        {err && (
          <div className="mb-4 rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
            {err}
          </div>
        )}
        {notice && (
          <div className="mb-4 rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">
            {notice}
          </div>
        )}

        {config && pref && (
          <div className="space-y-5 text-xs">
            <div>
              <div className="mb-2 font-semibold uppercase tracking-wider text-zinc-400">
                {lang === "id" ? "Pilih Topik Email" : "Choose Email Topics"}
              </div>
              <div className="space-y-2">
                {(config.topics ?? []).map((topic) => (
                  <label
                    key={topic.key}
                    className="flex items-start gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-zinc-200"
                  >
                    <input
                      type="checkbox"
                      checked={Boolean(topics[topic.key])}
                      onChange={(e) => setTopics({ ...topics, [topic.key]: e.target.checked })}
                      className="mt-0.5"
                      style={{ accentColor: accentHex }}
                    />
                    <div>
                      <div className="font-medium text-zinc-100">
                        {lang === "id" ? topic.name_id || topic.name_en : topic.name_en}
                      </div>
                      <div className="text-zinc-400">
                        {lang === "id"
                          ? (topic as { description_id?: string }).description_id || topic.description
                          : topic.description}
                      </div>
                    </div>
                  </label>
                ))}
              </div>
            </div>

            <div>
              <div className="mb-2 font-semibold uppercase tracking-wider text-zinc-400">
                {lang === "id" ? "Frekuensi Pengiriman" : "Email Frequency"}
              </div>
              <div className="grid grid-cols-1 gap-2 font-mono text-[11px] sm:grid-cols-3">
                {[
                  { id: "all", en: "All Emails", idLabel: "Semua Email" },
                  { id: "weekly_digest", en: "Weekly Digest", idLabel: "Ringkasan Mingguan" },
                  { id: "paused_30d", en: "Pause 30 Days", idLabel: "Jeda 30 Hari" },
                ].map((opt) => {
                  const active = frequency === opt.id;
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setFrequency(opt.id)}
                      style={active ? { borderColor: accentHex, color: accentHex } : undefined}
                      className={`rounded-lg border px-2 py-2 transition ${
                        active ? "bg-zinc-900 font-semibold" : "border-zinc-800 bg-zinc-950 text-zinc-400"
                      }`}
                    >
                      {lang === "id" ? opt.idLabel : opt.en}
                    </button>
                  );
                })}
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-zinc-800 pt-4">
              <button
                type="button"
                disabled={busy}
                onClick={() => void onSave(true)}
                className="rounded-lg border border-rose-500/40 px-3 py-2 text-rose-300 hover:bg-rose-500/10 disabled:opacity-50"
              >
                {lang === "id"
                  ? "Berhenti Berlangganan Semua (RFC 8058)"
                  : "Unsubscribe from All (RFC 8058)"}
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void onSave(false)}
                style={{ backgroundColor: accentHex }}
                className="rounded-lg px-5 py-2 font-semibold text-zinc-950 transition hover:opacity-90 disabled:opacity-50"
              >
                {lang === "id" ? "Simpan Preferensi" : "Save Preferences"}
              </button>
            </div>

            <div className="pt-2 font-mono text-[10px] text-zinc-500">
              {lang === "id"
                ? `Patuh UU PDP (UU No. 27/2022) & GDPR · Bantuan: ${config.support_email}`
                : `UU PDP (Law No. 27/2022) & GDPR Compliant · Support: ${config.support_email}`}
            </div>
          </div>
        )}
      </div>
    </main>
  );
}
