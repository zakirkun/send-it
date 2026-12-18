"use client";

import { useCallback, useEffect, useState } from "react";
import {
  clearSandboxInbox,
  deleteSandboxMessage,
  fetchSandboxMessages,
  SandboxMessageItem,
  sendAdvancedEmail,
} from "@/lib/customerPortalApi";
import { buildSafePreviewSrcDoc } from "@/lib/httpClient";
import { useI18n } from "@/lib/i18n";

export function SandboxInboxTab({
  apiKey,
  onActivityChange,
}: {
  apiKey: string;
  onActivityChange?: () => void;
}) {
  const { t } = useI18n();
  const [messages, setMessages] = useState<SandboxMessageItem[]>([]);
  const [selectedId, setSelectedId] = useState<string>("");
  const [viewMode, setViewMode] = useState<"desktop" | "mobile" | "text" | "raw">("desktop");
  const [filterTo, setFilterTo] = useState("");
  const [searchQ, setSearchQ] = useState("");
  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const selected = messages.find((m) => m.id === selectedId) ?? messages[0] ?? null;

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchSandboxMessages(apiKey, filterTo, searchQ);
      const list = res.items ?? [];
      setMessages(list);
      setSelectedId((prev) => (list.some((m) => m.id === prev) ? prev : list[0]?.id ?? ""));
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Virtual Sandbox Inbox");
    }
  }, [apiKey, filterTo, searchQ]);

  useEffect(() => {
    void load();
  }, [load]);

  async function sendSampleToSandbox(locale: "en" | "id") {
    setErr(null);
    setNotice(null);
    try {
      await sendAdvancedEmail(apiKey, {
        stream: "tx-default",
        from: "Acme Security <no-reply@acme.co.id>",
        to: ["qa-dev@acme.co.id"],
        template_id: "otp-login",
        locale,
        variables: {
          name: locale === "id" ? "Budi" : "Alice",
          otp_code: String(Math.floor(100000 + Math.random() * 900000)),
          expires_minutes: "5",
        },
        options: { sandbox: true },
      });
      setNotice(`Captured localized (${locale.toUpperCase()}) test OTP safely in Virtual Sandbox — zero real emails sent.`);
      await load();
      onActivityChange?.();
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to send sandbox test email");
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Virtual Email Testing Sandbox (Catch-All Inbox)</h2>
          <p className="text-xs text-zinc-400">
            Send with <code className="text-emerald-300">options.sandbox: true</code> or stream <code className="text-emerald-300">sandbox-*</code> to safely inspect HTML/Mobile rendering, Gmail 102KB clipping, extracted links, and Guard score.
          </p>
        </div>
        <div className="flex flex-wrap gap-2 text-xs">
          <button
            type="button"
            onClick={() => void sendSampleToSandbox("id")}
            className="rounded-lg bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
          >
            + Test OTP (ID)
          </button>
          <button
            type="button"
            onClick={() => void sendSampleToSandbox("en")}
            className="rounded-lg border border-emerald-500/40 px-3 py-1.5 text-emerald-300 hover:bg-emerald-500/10"
          >
            + Test OTP (EN)
          </button>
          <button
            type="button"
            onClick={async () => {
              setErr(null);
              try {
                await clearSandboxInbox(apiKey);
                setNotice(t("Cleared Virtual Sandbox Inbox.", "Kotak Masuk Sandbox dibersihkan."));
                await load();
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Failed to clear sandbox");
              }
            }}
            className="rounded-lg border border-rose-500/40 px-3 py-1.5 text-rose-300 hover:bg-rose-500/10"
          >
            {t("Clear Inbox", "Bersihkan Inbox")}
          </button>
        </div>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      <div className="grid gap-4 lg:grid-cols-12">
        {/* Left Message List */}
        <div className="space-y-2 rounded-xl border border-zinc-800 bg-zinc-900/60 p-3 lg:col-span-4">
          <input
            value={filterTo}
            onChange={(e) => setFilterTo(e.target.value)}
            placeholder={t("Filter by recipient (to=)...", "Filter penerima (to=)...")}
            className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <input
            value={searchQ}
            onChange={(e) => setSearchQ(e.target.value)}
            placeholder={t("Search subject/body (q=)...", "Cari subjek/isi (q=)...")}
            className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <div className="max-h-[480px] space-y-1.5 overflow-y-auto">
            {messages.map((m) => (
              <button
                key={m.id}
                type="button"
                onClick={() => setSelectedId(m.id)}
                className={`w-full rounded-lg border p-3 text-left text-xs transition ${
                  selected?.id === m.id
                    ? "border-emerald-500 bg-emerald-500/10"
                    : "border-zinc-800 bg-zinc-950 hover:border-zinc-700"
                }`}
              >
                <div className="flex items-center justify-between gap-2 font-mono">
                  <span className="truncate font-semibold text-zinc-100">{m.subject}</span>
                  <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] text-emerald-300">
                    {m.guard_grade || "A"}
                  </span>
                </div>
                <div className="mt-1 truncate font-mono text-[11px] text-zinc-400">
                  To: {(m.to ?? []).join(", ")}
                </div>
                <div className="mt-1 flex items-center justify-between font-mono text-[10px] text-zinc-500">
                  <span>{(m.html_bytes / 1024).toFixed(1)} KB</span>
                  {m.gmail_clipped && <span className="text-amber-400">CLIPPED &gt;102KB</span>}
                </div>
              </button>
            ))}
            {messages.length === 0 && (
              <p className="p-4 text-center text-xs text-zinc-500">
                Sandbox Inbox is empty. Click &ldquo;+ Test OTP (ID)&rdquo; above to capture your first safe test email.
              </p>
            )}
          </div>
        </div>

        {/* Right Preview & QA Inspector */}
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 lg:col-span-8">
          {selected ? (
            <div className="space-y-3">
              <div className="flex flex-wrap items-start justify-between gap-2 border-b border-zinc-800 pb-3">
                <div>
                  <h3 className="text-base font-semibold text-zinc-100">{selected.subject}</h3>
                  <div className="mt-1 font-mono text-[11px] text-zinc-400">
                    From: {selected.from} → To: {(selected.to ?? []).join(", ")} · Stream: {selected.stream}
                  </div>
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await deleteSandboxMessage(apiKey, selected.id);
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Delete failed");
                    }
                  }}
                  className="rounded border border-zinc-700 px-2.5 py-1 text-xs text-zinc-400 hover:text-rose-300"
                >
                  {t("Delete", "Hapus")}
                </button>
              </div>

              {/* QA Diagnostics Bar */}
              <div className="flex flex-wrap items-center justify-between gap-2 font-mono text-[11px]">
                <div className="flex flex-wrap gap-2">
                  <span className="rounded bg-emerald-500/15 px-2 py-0.5 text-emerald-300">
                    Guard: {selected.guard_verdict} (Grade {selected.guard_grade} · Spam {selected.spam_score.toFixed(1)})
                  </span>
                  <span
                    className={`rounded px-2 py-0.5 ${
                      selected.gmail_clipped ? "bg-rose-500/20 text-rose-300" : "bg-zinc-800 text-zinc-300"
                    }`}
                  >
                    HTML {(selected.html_bytes / 1024).toFixed(1)} KB {selected.gmail_clipped ? "(Gmail Clips >102KB!)" : "(OK)"}
                  </span>
                  <span className="rounded bg-zinc-800 px-2 py-0.5 text-zinc-300">
                    Links: {(selected.links ?? []).length}
                  </span>
                </div>
                <div className="flex gap-1">
                  {(["desktop", "mobile", "text", "raw"] as const).map((m) => (
                    <button
                      key={m}
                      type="button"
                      onClick={() => setViewMode(m)}
                      className={`rounded border px-2 py-0.5 uppercase ${
                        viewMode === m ? "border-emerald-500 bg-emerald-500/15 text-emerald-300" : "border-zinc-800 text-zinc-400"
                      }`}
                    >
                      {m}
                    </button>
                  ))}
                </div>
              </div>

              {(viewMode === "desktop" || viewMode === "mobile") && (
                <div className="flex justify-center overflow-x-auto rounded-xl border border-zinc-800 bg-zinc-950 p-4">
                  <iframe
                    title="Sandbox HTML Preview"
                    sandbox=""
                    srcDoc={buildSafePreviewSrcDoc(selected.html_body, selected.text_body)}
                    className={`h-80 max-w-full rounded bg-white transition-all ${viewMode === "mobile" ? "w-[375px]" : "w-full"}`}
                  />
                </div>
              )}

              {viewMode === "text" && (
                <pre className="h-80 overflow-auto whitespace-pre-wrap rounded-xl border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs text-zinc-200">
                  {selected.text_body || "(no plain-text body)"}
                </pre>
              )}

              {viewMode === "raw" && (
                <div className="space-y-2 font-mono text-[11px]">
                  <div className="rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-zinc-300">
                    <div className="mb-1 text-zinc-500">Extracted Links ({(selected.links ?? []).length})</div>
                    {(selected.links ?? []).length > 0 ? (
                      selected.links.map((l) => <div key={l} className="text-sky-300">{l}</div>)
                    ) : (
                      <div className="text-zinc-500">No URLs detected</div>
                    )}
                  </div>
                  <pre className="max-h-60 overflow-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3 text-amber-200/80">
                    {selected.html_body || "(empty HTML)"}
                  </pre>
                </div>
              )}
            </div>
          ) : (
            <div className="flex h-80 items-center justify-center text-xs text-zinc-500">
              Select a captured sandbox message to inspect Desktop/Mobile rendering &amp; Guard diagnostics.
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
