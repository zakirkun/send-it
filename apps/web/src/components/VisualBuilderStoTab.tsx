"use client";

import { useCallback, useEffect, useState } from "react";
import { sendAdvancedEmail } from "@/lib/customerPortalApi";
import { buildSafePreviewSrcDoc } from "@/lib/httpClient";
import { useI18n } from "@/lib/i18n";
import {
  CompiledEmailDesign,
  compileVisualBlocks,
  computeSTOPlan,
  EmailBlock,
  saveVisualBuilderTemplate,
  STOPlanResponse,
} from "@/lib/studioFinopsApi";

const INITIAL_BLOCKS: EmailBlock[] = [
  { id: "blk_1", type: "header", heading: "Acme Nusantara" },
  { id: "blk_2", type: "hero", heading: "Promo Akhir Tahun — Hemat 35%", body: "Upgrade infrastruktur email transaksional & broadcast Anda dengan Send-It Guard 4-Layer." },
  { id: "blk_3", type: "invoice_summary", meta: { invoice_no: "INV-2026-1201", amount: "Rp 831.390", tax_note: "PPN 11% Efektif (PMK 131/2024)" } },
  { id: "blk_4", type: "cta_button", button_label: "Aktifkan Paket Growth", button_url: "https://send-it.io/pricing" },
  { id: "blk_5", type: "compliance_footer", body: "PT Acme Teknologi Nusantara · Jakarta Selatan" },
];

export function VisualBuilderStoTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [brandName, setBrandName] = useState("Acme Nusantara");
  const [accentColor, setAccentColor] = useState("#10b981");
  const [locale, setLocale] = useState("id");
  const [blocks, setBlocks] = useState<EmailBlock[]>(INITIAL_BLOCKS);
  const [compiled, setCompiled] = useState<CompiledEmailDesign | null>(null);
  const [viewport, setViewport] = useState<"desktop" | "mobile">("desktop");
  const [tplSlug, setTplSlug] = useState("promo-visual-2026");
  const [tplSubject, setTplSubject] = useState("Promo Akhir Tahun — Hemat 35%");

  // AI Send-Time Optimization (STO)
  const [stoRecipients, setStoRecipients] = useState("vip@nusantara.co.id\nengaged@acme.co.id\nbuyer@jakarta.id\nfounder@startup.sg");
  const [stoTimezone, setStoTimezone] = useState("Asia/Jakarta");
  const [stoPlan, setStoPlan] = useState<STOPlanResponse | null>(null);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const recompile = useCallback(async (nextBlocks: EmailBlock[], bName: string, color: string, loc: string) => {
    try {
      const res = await compileVisualBlocks(apiKey, {
        brand_name: bName,
        accent_color: color,
        locale: loc,
        blocks: nextBlocks,
      });
      setCompiled(res);
    } catch {
      // ignore transient errors
    }
  }, [apiKey]);

  useEffect(() => {
    const timer = setTimeout(() => {
      void recompile(blocks, brandName, accentColor, locale);
    }, 300);
    return () => clearTimeout(timer);
  }, [blocks, brandName, accentColor, locale, recompile]);

  function addBlock(type: EmailBlock["type"]) {
    const id = `blk_${Date.now()}`;
    const defaults: Record<EmailBlock["type"], EmailBlock> = {
      header: { id, type: "header", heading: brandName },
      hero: { id, type: "hero", heading: "Headline Announcement", body: "Write your main value proposition here." },
      text: { id, type: "text", body: "Additional paragraph details for your subscribers." },
      cta_button: { id, type: "cta_button", button_label: "Take Action", button_url: "https://send-it.io" },
      invoice_summary: { id, type: "invoice_summary", meta: { invoice_no: "INV-2026-01", amount: "Rp 254.190" } },
      divider: { id, type: "divider" },
      compliance_footer: { id, type: "compliance_footer", body: `${brandName} · UU PDP Compliant` },
    };
    setBlocks((prev) => [...prev, defaults[type]]);
  }

  function moveBlock(idx: number, dir: -1 | 1) {
    setBlocks((prev) => {
      const next = [...prev];
      const swap = idx + dir;
      if (swap < 0 || swap >= next.length) return prev;
      [next[idx], next[swap]] = [next[swap], next[idx]];
      return next;
    });
  }

  function updateBlock(idx: number, patch: Partial<EmailBlock>) {
    setBlocks((prev) => prev.map((b, i) => (i === idx ? { ...b, ...patch } : b)));
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Visual Block Email Builder &amp; AI Send-Time Optimization (STO)</h2>
          <p className="text-xs text-zinc-400">
            Assemble Outlook/Gmail-safe responsive table HTML visually without coding, save directly to Template Studio, or optimize broadcast timing over 24h windows.
          </p>
        </div>
        <div className="flex gap-2 text-xs">
          <button
            type="button"
            onClick={async () => {
              if (!compiled) return;
              setErr(null);
              try {
                await sendAdvancedEmail(apiKey, {
                  stream: "mkt-default",
                  from: `${brandName} <no-reply@acme.co.id>`,
                  to: ["builder-preview@acme.co.id"],
                  subject: tplSubject,
                  html: compiled.html,
                  text: compiled.text,
                  options: { sandbox: true },
                });
                setNotice("Sent compiled visual email safely into your Virtual Sandbox Inbox!");
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Sandbox test failed");
              }
            }}
            className="rounded-lg border border-emerald-500/40 px-3 py-1.5 text-emerald-300 hover:bg-emerald-500/10"
          >
            Test in Sandbox
          </button>
          <button
            type="button"
            onClick={async () => {
              setErr(null);
              try {
                const res = await saveVisualBuilderTemplate(apiKey, {
                  slug: tplSlug,
                  name: tplSubject,
                  subject: tplSubject,
                  brand_name: brandName,
                  accent_color: accentColor,
                  locale,
                  blocks,
                  publish: true,
                });
                setNotice(`Compiled & published visual template "${res.template.slug}" into Template Studio!`);
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Save template failed");
              }
            }}
            className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Publish to Template Studio
          </button>
        </div>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Visual Block Builder Split Canvas */}
      <div className="grid gap-5 lg:grid-cols-12">
        <div className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs lg:col-span-6">
          <div className="grid grid-cols-3 gap-2">
            <input value={brandName} onChange={(e) => setBrandName(e.target.value)} placeholder="Brand Name" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <input value={tplSlug} onChange={(e) => setTplSlug(e.target.value)} placeholder="template-slug" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <div className="flex gap-1.5">
              <input type="color" value={accentColor} onChange={(e) => setAccentColor(e.target.value)} className="h-8 w-10 rounded border border-zinc-800 bg-zinc-950" />
              <select value={locale} onChange={(e) => setLocale(e.target.value)} className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 font-mono text-zinc-100">
                <option value="id">ID</option>
                <option value="en">EN</option>
              </select>
            </div>
          </div>
          <input value={tplSubject} onChange={(e) => setTplSubject(e.target.value)} placeholder="Email Subject" className="w-full rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />

          <div className="flex flex-wrap gap-1.5 border-y border-zinc-800 py-2 font-mono text-[10px]">
            {(["header", "hero", "text", "cta_button", "invoice_summary", "divider", "compliance_footer"] as const).map((t) => (
              <button key={t} type="button" onClick={() => addBlock(t)} className="rounded border border-zinc-700 bg-zinc-950 px-2 py-1 text-zinc-300 hover:border-emerald-500">
                + {t}
              </button>
            ))}
          </div>

          <div className="max-h-96 space-y-2 overflow-y-auto">
            {blocks.map((blk, i) => (
              <div key={blk.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div className="mb-1.5 flex items-center justify-between font-mono text-[10px]">
                  <span className="font-semibold uppercase text-emerald-400">{i + 1}. {blk.type}</span>
                  <div className="flex gap-1">
                    <button type="button" onClick={() => moveBlock(i, -1)} className="rounded border border-zinc-800 px-1.5 text-zinc-400">↑</button>
                    <button type="button" onClick={() => moveBlock(i, 1)} className="rounded border border-zinc-800 px-1.5 text-zinc-400">↓</button>
                    <button type="button" onClick={() => setBlocks((p) => p.filter((_, idx) => idx !== i))} className="rounded border border-rose-500/40 px-1.5 text-rose-300">✕</button>
                  </div>
                </div>
                {(blk.type === "header" || blk.type === "hero") && (
                  <input value={blk.heading ?? ""} onChange={(e) => updateBlock(i, { heading: e.target.value })} placeholder="Heading" className="mb-1.5 w-full rounded border border-zinc-800 bg-zinc-900 px-2 py-1 text-zinc-100" />
                )}
                {(blk.type === "hero" || blk.type === "text" || blk.type === "compliance_footer") && (
                  <textarea rows={2} value={blk.body ?? ""} onChange={(e) => updateBlock(i, { body: e.target.value })} placeholder="Body copy" className="w-full rounded border border-zinc-800 bg-zinc-900 px-2 py-1 text-zinc-200" />
                )}
                {blk.type === "cta_button" && (
                  <div className="grid grid-cols-2 gap-1.5">
                    <input value={blk.button_label ?? ""} onChange={(e) => updateBlock(i, { button_label: e.target.value })} placeholder="Button Label" className="rounded border border-zinc-800 bg-zinc-900 px-2 py-1 text-zinc-100" />
                    <input value={blk.button_url ?? ""} onChange={(e) => updateBlock(i, { button_url: e.target.value })} placeholder="https://..." className="rounded border border-zinc-800 bg-zinc-900 px-2 py-1 font-mono text-zinc-200" />
                  </div>
                )}
                {blk.type === "invoice_summary" && (
                  <div className="grid grid-cols-1 gap-1.5 sm:grid-cols-3">
                    <input
                      value={blk.meta?.invoice_no ?? ""}
                      onChange={(e) => updateBlock(i, { meta: { ...(blk.meta ?? {}), invoice_no: e.target.value } })}
                      placeholder="Invoice No"
                      className="rounded border border-zinc-800 bg-zinc-900 px-2 py-1 font-mono text-zinc-100"
                    />
                    <input
                      value={blk.meta?.amount ?? ""}
                      onChange={(e) => updateBlock(i, { meta: { ...(blk.meta ?? {}), amount: e.target.value } })}
                      placeholder="Rp 831.390"
                      className="rounded border border-zinc-800 bg-zinc-900 px-2 py-1 font-mono text-zinc-100"
                    />
                    <input
                      value={blk.meta?.tax_note ?? ""}
                      onChange={(e) => updateBlock(i, { meta: { ...(blk.meta ?? {}), tax_note: e.target.value } })}
                      placeholder="PPN 11% Efektif"
                      className="rounded border border-zinc-800 bg-zinc-900 px-2 py-1 text-zinc-200"
                    />
                  </div>
                )}
              </div>
            ))}
          </div>
        </div>

        {/* Live Responsive Preview */}
        <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 lg:col-span-6">
          <div className="mb-2 flex items-center justify-between font-mono text-[11px]">
            <span className="text-zinc-300">
              Compiled Table HTML: {((compiled?.html_bytes ?? 0) / 1024).toFixed(1)} KB ({compiled?.block_count ?? 0} blocks)
            </span>
            <div className="flex gap-1">
              <button type="button" onClick={() => setViewport("desktop")} className={`rounded border px-2 py-0.5 ${viewport === "desktop" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Desktop</button>
              <button type="button" onClick={() => setViewport("mobile")} className={`rounded border px-2 py-0.5 ${viewport === "mobile" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Mobile</button>
            </div>
          </div>
          <div className="flex justify-center overflow-x-auto rounded-xl border border-zinc-800 bg-zinc-950 p-3">
            <iframe
              title="Visual Builder Live Preview"
              sandbox=""
              srcDoc={buildSafePreviewSrcDoc(compiled?.html ?? "", compiled?.text ?? "")}
              className={`h-[460px] max-w-full rounded bg-white transition-all ${viewport === "mobile" ? "w-[360px]" : "w-full"}`}
            />
          </div>
        </div>
      </div>

      {/* AI Send-Time Optimization (STO) 24-Hour Planner */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 text-xs">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
            AI Send-Time Optimization (STO) — 24h Individualized Delivery Windows
          </h3>
          <div className="flex gap-2">
            <select value={stoTimezone} onChange={(e) => setStoTimezone(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1 font-mono text-zinc-100">
              <option value="Asia/Jakarta">Asia/Jakarta (WIB UTC+7)</option>
              <option value="Asia/Makassar">Asia/Makassar (WITA UTC+8)</option>
              <option value="Asia/Singapore">Asia/Singapore (SGT UTC+8)</option>
              <option value="UTC">UTC</option>
            </select>
            <button
              type="button"
              onClick={async () => {
                setErr(null);
                try {
                  const list = stoRecipients.split(/[\n,]+/).map((s) => s.trim()).filter(Boolean);
                  const res = await computeSTOPlan(apiKey, { recipients: list, timezone: stoTimezone });
                  setStoPlan(res);
                  setNotice(`Computed 24h STO delivery slots for ${res.total_recipients} recipients (+${res.expected_open_lift_pct}% projected open lift).`);
                } catch (ex) {
                  setErr(ex instanceof Error ? ex.message : "STO calculation failed");
                }
              }}
              className="rounded-lg bg-sky-500 px-3.5 py-1.5 font-semibold text-zinc-950 hover:bg-sky-400"
            >
              Compute Optimal 24h Schedule
            </button>
          </div>
        </div>

        <textarea
          rows={3}
          value={stoRecipients}
          onChange={(e) => setStoRecipients(e.target.value)}
          placeholder="One email per line..."
          className="mb-3 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-zinc-200"
        />

        {stoPlan && (
          <div className="space-y-2 font-mono text-[11px]">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-emerald-300">
                Expected Open-Rate Lift: +{stoPlan.expected_open_lift_pct}% across {stoPlan.window_hours}h staggered window ({stoPlan.timezone})
              </span>
              <button
                type="button"
                onClick={async () => {
                  setErr(null);
                  try {
                    let scheduled = 0;
                    for (const slot of stoPlan.slots) {
                      await sendAdvancedEmail(apiKey, {
                        stream: "mkt-default",
                        from: `${brandName} <no-reply@acme.co.id>`,
                        to: [slot.email],
                        subject: tplSubject,
                        html: compiled?.html || "<p>Scheduled via STO</p>",
                        text: compiled?.text || "Scheduled via STO",
                        send_at: slot.scheduled_at_utc,
                      });
                      scheduled++;
                    }
                    setNotice(
                      t(
                        `Queued ${scheduled} STO-optimized scheduled emails.`,
                        `Menjadwalkan ${scheduled} email teroptimasi STO.`
                      )
                    );
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Failed to schedule STO slots");
                  }
                }}
                className="rounded-md bg-emerald-500 px-3 py-1 font-sans text-xs font-semibold text-zinc-950 hover:bg-emerald-400"
              >
                {t("Schedule All STO Slots", "Jadwalkan Semua Slot STO")}
              </button>
            </div>
            {stoPlan.slots.map((s) => (
              <div key={s.email} className="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-950 px-3 py-2">
                <div>
                  <span className="font-semibold text-zinc-100">{s.email}</span>
                  <span className="ml-2 text-sky-300">Peak {String(s.recommended_local_hour).padStart(2, "0")}:00 Local ({s.confidence_pct}% conf)</span>
                </div>
                <span className="text-zinc-400">{s.rationale}</span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
