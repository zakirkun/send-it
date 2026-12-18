"use client";

import Link from "next/link";
import { useState } from "react";
import { useConsole } from "@/components/console/ConsoleContext";
import {
  GuardCheckResponse,
  runGuardCheck,
  sendBatchEmails,
  sendTestEmail,
} from "@/lib/api";
import { useI18n } from "@/lib/i18n";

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

const QUICK_ROUTES = [
  { href: "/console/sandbox-inbox", labelEn: "Virtual Sandbox Inbox", labelId: "Kotak Masuk Sandbox" },
  { href: "/console/domains", labelEn: "Domains & DKIM", labelId: "Domain & DKIM" },
  { href: "/console/templates", labelEn: "Template Studio", labelId: "Studio Templat" },
  { href: "/console/deliverability", labelEn: "Deliverability & IP Pools", labelId: "Deliverability & Pool IP" },
  { href: "/console/coach", labelEn: "Health Coach & SDK", labelId: "Pelatih Kesehatan & SDK" },
  { href: "/console/team", labelEn: "Team & Security", labelId: "Tim & Keamanan" },
];

export default function ConsoleSandboxPage() {
  const { lang, t } = useI18n();
  const { apiKey, logs, refreshStatus } = useConsole();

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
  const [sendResult, setSendResult] = useState<{
    statusCode: number;
    body: Record<string, unknown>;
  } | null>(null);
  const [actionErr, setActionErr] = useState<string | null>(null);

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
      setActionErr(
        e instanceof Error ? e.message : t("Batch send failed", "Pengiriman batch gagal")
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      {/* Quick-Jump Workspace Modules */}
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
        {QUICK_ROUTES.map((qr) => (
          <Link
            key={qr.href}
            href={qr.href}
            className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-900/50 px-3 py-2 text-xs text-zinc-300 transition hover:border-emerald-500/40 hover:bg-zinc-900 hover:text-emerald-300"
          >
            <span className="truncate">{lang === "id" ? qr.labelId : qr.labelEn}</span>
            <span className="ml-1 font-mono text-[10px] text-zinc-500">→</span>
          </Link>
        ))}
      </div>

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
              <input
                type="checkbox"
                checked={checkDns}
                onChange={(e) => setCheckDns(e.target.checked)}
              />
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

      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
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
                    {t(
                      "No messages sent yet in this session.",
                      "Belum ada pesan terkirim pada sesi ini."
                    )}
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
    </div>
  );
}
