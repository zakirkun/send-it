"use client";

import { useState } from "react";
import { GUARD_SIMULATIONS } from "@/data/marketing/landingContent";
import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { AlertIcon, ArrowRightIcon, CheckIcon, ShieldIcon } from "@/components/marketing/ui/Icons";

export function GuardPipelineSection({ showDeepDiveLink = true }: { showDeepDiveLink?: boolean }) {
  const { lang, t } = useI18n();
  const [selectedId, setSelectedId] = useState<"otp" | "promo" | "phish">("phish");

  const sim = GUARD_SIMULATIONS.find((s) => s.id === selectedId) ?? GUARD_SIMULATIONS[2];

  return (
    <SectionShell id="guard-pipeline" tone="ink" className="mk-instrument-grid">
      <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
        <div className="max-w-2xl">
          <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#F4F2EC] sm:text-4xl">
            {t(
              "Explain every decision in milliseconds. Never silently suspend a workspace.",
              "Jelaskan setiap keputusan dalam milidetik. Tanpa pemblokiran diam-diam."
            )}
          </h2>
          <p className="mt-4 max-w-[66ch] text-sm leading-relaxed text-[#A1A1AA] sm:text-base">
            {t(
              "Every message submitted via REST API or SMTP traverses four deterministic & AI inspection layers before reaching egress IPs. Select a sample payload below to trace each layer's score and remediation advice.",
              "Setiap pesan yang dikirim melalui REST API atau SMTP melewati empat lapisan inspeksi deterministik & AI sebelum mencapai IP egress. Pilih sampel payload di bawah untuk menelusuri skor dan saran perbaikan tiap lapis."
            )}
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          {GUARD_SIMULATIONS.map((item) => {
            const active = item.id === selectedId;
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => setSelectedId(item.id)}
                className={`mk-pressable rounded-lg border px-3.5 py-2 text-xs font-medium ${
                  active
                    ? "border-[#10B981] bg-[#10B981]/15 text-[#6EE7B7]"
                    : "border-[#2D333D] bg-[#171A1E] text-[#D4D4D8] hover:border-[#4B5563]"
                }`}
              >
                {lang === "id" ? item.label.id : item.label.en}
              </button>
            );
          })}
        </div>
      </div>

      <div className="mt-10 grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Left: 4-Layer Sequential Execution Trace */}
        <div className="space-y-3 lg:col-span-7">
          {sim.layerChecks.map((chk) => (
            <div
              key={chk.layer}
              className="flex flex-col justify-between gap-3 rounded-xl border border-[#282D35] bg-[#16191E] p-4 sm:flex-row sm:items-center"
            >
              <div className="flex items-start gap-3.5">
                <span
                  className={`mt-0.5 inline-flex h-8 w-8 shrink-0 items-center justify-center rounded-lg font-mono text-xs font-bold ${
                    chk.status === "pass"
                      ? "bg-[#10B981]/15 text-[#6EE7B7]"
                      : chk.status === "warn"
                        ? "bg-[#F59E0B]/15 text-[#FCD34D]"
                        : "bg-[#EF4444]/15 text-[#FCA5A5]"
                  }`}
                >
                  {chk.layer}
                </span>
                <div>
                  <div className="text-sm font-medium text-[#F4F2EC]">
                    {lang === "id" ? chk.name.id : chk.name.en}
                  </div>
                  <p className="mt-1 text-xs leading-relaxed text-[#A1A1AA]">
                    {lang === "id" ? chk.detail.id : chk.detail.en}
                  </p>
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-2 font-mono text-xs tabular-nums">
                <span className="text-[#71717A]">{chk.latencyMs}ms</span>
                <span
                  className={`rounded-md px-2 py-0.5 text-[11px] font-semibold uppercase ${
                    chk.status === "pass"
                      ? "bg-[#10B981]/15 text-[#6EE7B7]"
                      : chk.status === "warn"
                        ? "bg-[#F59E0B]/15 text-[#FCD34D]"
                        : "bg-[#EF4444]/15 text-[#FCA5A5]"
                  }`}
                >
                  {chk.status}
                </span>
              </div>
            </div>
          ))}

          {/* Unbypassable Hard Safety Floor Disclosure */}
          <div className="flex items-start gap-3 rounded-xl border border-[#3B2626] bg-[#1C1415] p-4 text-xs text-[#E4E4E7]">
            <AlertIcon className="mt-0.5 h-4 w-4 shrink-0 text-[#FCA5A5]" />
            <div>
              <strong className="font-semibold text-[#FCA5A5]">
                {t("Unbypassable Hard Safety Floor:", "Lantai Keamanan Mutlak:")}
              </strong>{" "}
              {t(
                "Even in workspace monitor_only mode, executable malware (.apk, .exe, .scr), active threat URLs, spam scores >= 12.0, and AI phishing >= 0.92 are unconditionally blocked before touching shared or dedicated egress IPs.",
                "Bahkan pada mode monitor_only workspace, malware eksekusi (.apk, .exe, .scr), URL ancaman aktif, skor spam >= 12.0, dan phishing AI >= 0.92 selalu diblokir sebelum menyentuh IP egress."
              )}
            </div>
          </div>
        </div>

        {/* Right: Structured Diagnostic Verdict Panel */}
        <div className="flex flex-col justify-between rounded-xl border border-[#282D35] bg-[#16191E] p-5 lg:col-span-5">
          <div>
            <div className="flex items-center justify-between border-b border-[#262B33] pb-4">
              <div className="flex items-center gap-2">
                <ShieldIcon className="h-4 w-4 text-[#34D399]" />
                <span className="font-mono text-xs uppercase text-[#A1A1AA]">
                  POST /v1/guard/check
                </span>
              </div>
              <span className="font-mono text-xs text-[#9CA3AF] tabular-nums">
                {t("Simulated", "Simulasi")} · {sim.latencyMs}ms
              </span>
            </div>

            <div className="mt-4 flex items-baseline justify-between tabular-nums">
              <div>
                <div className="text-xs text-[#A1A1AA]">
                  {t("Deliverability Grade", "Nilai Deliverability")}
                </div>
                <div className="mt-1 font-mono text-3xl font-bold text-[#F4F2EC]">
                  {sim.deliverabilityScore}
                  <span className="text-base font-normal text-[#71717A]">/100</span>
                </div>
              </div>
              <span
                className={`rounded-lg px-3 py-1.5 font-mono text-sm font-bold uppercase ${
                  sim.verdict === "pass"
                    ? "bg-[#10B981]/20 text-[#6EE7B7]"
                    : sim.verdict === "quarantine"
                      ? "bg-[#F59E0B]/20 text-[#FCD34D]"
                      : "bg-[#EF4444]/20 text-[#FCA5A5]"
                }`}
              >
                {sim.verdict} (Grade {sim.grade})
              </span>
            </div>

            <div className="mt-4 grid grid-cols-2 gap-3 font-mono text-xs tabular-nums">
              <div className="rounded-lg border border-[#262B33] bg-[#0F1114] p-3">
                <div className="text-[#71717A]">L3 Rspamd</div>
                <div className="mt-1 text-sm text-[#F4F2EC]">
                  {sim.spamScore} / {sim.spamThreshold}
                </div>
              </div>
              <div className="rounded-lg border border-[#262B33] bg-[#0F1114] p-3">
                <div className="text-[#71717A]">L4 AI Phish</div>
                <div className="mt-1 text-sm text-[#F4F2EC]">
                  {sim.aiPhishScore} ({sim.threatCategory})
                </div>
              </div>
            </div>

            {sim.triggeredSymbols.length > 0 ? (
              <div className="mt-4 space-y-2">
                <div className="font-mono text-[11px] uppercase text-[#9CA3AF]">
                  {t("Actionable Remediation Symbols", "Simbol Perbaikan Aksi")}
                </div>
                {sim.triggeredSymbols.map((sym) => (
                  <div
                    key={sym.code}
                    className="rounded-lg border border-[#262B33] bg-[#0F1114] p-3 text-xs"
                  >
                    <div className="flex items-center justify-between font-mono">
                      <span className="text-[#FCD34D]">{sym.code}</span>
                      <span className="text-[#9CA3AF]">
                        {sym.layer} ({sym.score})
                      </span>
                    </div>
                    <p className="mt-1 text-[#D4D4D8]">
                      {lang === "id" ? sym.fix.id : sym.fix.en}
                    </p>
                  </div>
                ))}
              </div>
            ) : (
              <div className="mt-4 flex items-center gap-2 rounded-lg border border-[#10B981]/30 bg-[#10B981]/10 p-3 text-xs text-[#6EE7B7]">
                <CheckIcon className="h-4 w-4 shrink-0" />
                <span>
                  {t(
                    "Zero spam or phishing symbols triggered. Cleared for immediate MTA handoff.",
                    "Tidak ada simbol spam atau phishing terpicu. Siap diteruskan ke MTA."
                  )}
                </span>
              </div>
            )}
          </div>

          <div className="mt-6 flex flex-wrap gap-2.5 border-t border-[#262B33] pt-4">
            <ButtonLink href="/console" variant="inkPrimary" size="sm">
              {t("Run Live Check in Console", "Jalankan Cek di Konsol")}
              <ArrowRightIcon className="h-3.5 w-3.5" />
            </ButtonLink>
            {showDeepDiveLink && (
              <ButtonLink href="/guard-engine" variant="inkSecondary" size="sm">
                {t("Guard Architecture", "Arsitektur Guard")}
              </ButtonLink>
            )}
          </div>
        </div>
      </div>
    </SectionShell>
  );
}
