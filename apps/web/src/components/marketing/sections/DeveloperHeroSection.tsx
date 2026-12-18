"use client";

import { useState } from "react";
import {
  GUARD_SIMULATIONS,
  SDK_SNIPPETS,
  SdkLanguageId,
} from "@/data/marketing/landingContent";
import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import {
  ArrowRightIcon,
  CheckIcon,
  CopyIcon,
  ShieldIcon,
  TerminalIcon,
} from "@/components/marketing/ui/Icons";

type WorkbenchMode = "sdk" | "guard";

export function DeveloperHeroSection() {
  const { lang, t } = useI18n();
  const [mode, setMode] = useState<WorkbenchMode>("sdk");
  const [sdkLang, setSdkLang] = useState<SdkLanguageId>("typescript");
  const [simId, setSimId] = useState<"otp" | "promo" | "phish">("otp");
  const [copied, setCopied] = useState(false);

  const activeSnippet = SDK_SNIPPETS.find((s) => s.id === sdkLang) ?? SDK_SNIPPETS[0];
  const activeSim = GUARD_SIMULATIONS.find((s) => s.id === simId) ?? GUARD_SIMULATIONS[0];

  async function onCopyCode() {
    try {
      await navigator.clipboard.writeText(activeSnippet.code);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      // Clipboard blocked in restricted browser contexts
    }
  }

  return (
    <section className="bg-[#F7F5F0] text-[#141413]">
      <div className="mx-auto max-w-7xl px-5 pb-16 pt-12 sm:px-8 sm:pb-24 sm:pt-16 lg:pt-20">
        <div className="grid grid-cols-1 items-start gap-12 lg:grid-cols-12 lg:gap-10">
          {/* Left Column: Editorial Developer Thesis */}
          <div className="mk-reveal lg:col-span-5 lg:pt-2">
            <h1 className="text-balance text-4xl font-semibold tracking-[-0.035em] text-[#141413] sm:text-5xl sm:leading-[1.06]">
              {t(
                "Email infrastructure that guards every message before it touches an IP.",
                "Infrastruktur email yang memeriksa setiap pesan sebelum menyentuh IP."
              )}
            </h1>

            <p className="mt-6 max-w-[56ch] text-base leading-relaxed text-[#524F48]">
              {t(
                "Send-It pairs a unified REST & Linux SMTP submission layer with a 4-Layer Anti-Fraud Guard, strict KumoMTA stream isolation, and native Indonesia (IDR / e-Faktur / UU PDP) + global USD billing.",
                "Send-It memadukan lapisan kirim REST & SMTP Linux terpadu dengan Guard Anti-Fraud 4-Lapis, isolasi stream KumoMTA yang ketat, serta dukungan tagihan Indonesia (IDR / e-Faktur / UU PDP) dan USD global."
              )}
            </p>

            <div className="mt-8 flex flex-wrap items-center gap-3">
              <ButtonLink href="/console" variant="primary" size="lg">
                {t("Launch Console — 3,000 free/mo", "Buka Konsol — 3.000 gratis/bln")}
                <ArrowRightIcon className="h-4 w-4" />
              </ButtonLink>
              <ButtonLink href="/guard-engine" variant="secondary" size="lg">
                {t("Explore Guard & KumoMTA", "Pelajari Guard & KumoMTA")}
              </ButtonLink>
            </div>

            <dl className="mt-10 grid grid-cols-2 gap-x-6 gap-y-4 border-t border-[#DAD4C8] pt-6 text-xs">
              <div>
                <dt className="font-mono text-[#524F48]">
                  {t("Submission Interfaces", "Antarmuka Pengiriman")}
                </dt>
                <dd className="mt-1 font-medium text-[#141413]">
                  REST OpenAPI 3.1 · SMTP 587 / 465 / 2525
                </dd>
              </div>
              <div>
                <dt className="font-mono text-[#524F48]">
                  {t("Native Linux Delivery", "Pengiriman Native Linux")}
                </dt>
                <dd className="mt-1 font-medium text-[#141413]">
                  KumoMTA · Postfix · Direct-MX + SES Failover
                </dd>
              </div>
              <div>
                <dt className="font-mono text-[#524F48]">
                  {t("Security & Privacy", "Keamanan & Privasi")}
                </dt>
                <dd className="mt-1 font-medium text-[#141413]">
                  2048-bit DKIM · Zero-Body-Retention OTP
                </dd>
              </div>
              <div>
                <dt className="font-mono text-[#524F48]">
                  {t("Dual-Market Compliance", "Kepatuhan Dua Pasar")}
                </dt>
                <dd className="mt-1 font-medium text-[#141413]">
                  RFC 8058 · UU PDP · PMK 131/2024 e-Faktur
                </dd>
              </div>
            </dl>
          </div>

          {/* Right Column: Embedded Dark Live Instrument */}
          <div className="lg:col-span-7">
            <div className="mk-instrument-grid overflow-hidden rounded-2xl border border-[#282D35] bg-[#111315] text-[#F4F2EC] shadow-[0_24px_60px_-24px_rgba(20,20,19,0.4)]">
              {/* Instrument Top Control Bar */}
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#262B33] bg-[#16191D] px-4 py-3">
                <div className="inline-flex rounded-lg border border-[#2A303A] bg-[#0E1012] p-0.5 text-xs">
                  <button
                    type="button"
                    onClick={() => setMode("sdk")}
                    aria-pressed={mode === "sdk"}
                    className={`mk-pressable inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 font-medium ${
                      mode === "sdk"
                        ? "bg-[#222730] text-[#F4F2EC]"
                        : "text-[#9CA3AF] hover:text-[#F4F2EC]"
                    }`}
                  >
                    <TerminalIcon className="h-3.5 w-3.5 text-[#34D399]" />
                    {t("SDK & SMTP", "SDK & SMTP")}
                  </button>
                  <button
                    type="button"
                    onClick={() => setMode("guard")}
                    aria-pressed={mode === "guard"}
                    className={`mk-pressable inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 font-medium ${
                      mode === "guard"
                        ? "bg-[#222730] text-[#F4F2EC]"
                        : "text-[#9CA3AF] hover:text-[#F4F2EC]"
                    }`}
                  >
                    <ShieldIcon className="h-3.5 w-3.5 text-[#34D399]" />
                    {t("4-Layer Guard Dry-Run", "Simulasi Guard 4-Lapis")}
                  </button>
                </div>

                <span className="font-mono text-[11px] text-[#9CA3AF]">
                  {mode === "sdk"
                    ? activeSnippet.filename
                    : t("Interactive Simulator · L1–L4", "Simulator Interaktif · L1–L4")}
                </span>
              </div>

              {mode === "sdk" ? (
                <div>
                  {/* Language Selector Row */}
                  <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#222730] px-4 py-2.5">
                    <div className="flex flex-wrap gap-1.5 font-mono text-xs">
                      {SDK_SNIPPETS.map((tab) => (
                        <button
                          key={tab.id}
                          type="button"
                          onClick={() => {
                            setSdkLang(tab.id);
                            setCopied(false);
                          }}
                          className={`mk-pressable rounded-md border px-2.5 py-1 ${
                            sdkLang === tab.id
                              ? "border-[#10B981]/60 bg-[#10B981]/15 text-[#6EE7B7]"
                              : "border-[#282D35] bg-[#16191D] text-[#A1A1AA] hover:border-[#3F4652] hover:text-[#F4F2EC]"
                          }`}
                        >
                          {tab.label}
                        </button>
                      ))}
                    </div>

                    <button
                      type="button"
                      onClick={() => void onCopyCode()}
                      className="mk-pressable inline-flex items-center gap-1.5 rounded-md border border-[#2D333D] bg-[#171A1F] px-2.5 py-1 font-mono text-[11px] text-[#D4D4D8] hover:border-[#4B5563] hover:text-white"
                    >
                      {copied ? (
                        <>
                          <CheckIcon className="h-3.5 w-3.5 text-[#34D399]" />
                          {t("Copied", "Disalin")}
                        </>
                      ) : (
                        <>
                          <CopyIcon className="h-3.5 w-3.5" />
                          {t("Copy", "Salin")}
                        </>
                      )}
                    </button>
                  </div>

                  {/* Code Surface */}
                  <pre className="min-h-[296px] overflow-x-auto p-5 font-mono text-[12.5px] leading-relaxed text-[#E4E4E7]">
                    <code>{activeSnippet.code}</code>
                  </pre>

                  {/* Instrument Status Footer */}
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[#222730] bg-[#15181C] px-4 py-3 font-mono text-[11px]">
                    <span className="text-[#9CA3AF]">
                      {lang === "id"
                        ? activeSnippet.protocolNote.id
                        : activeSnippet.protocolNote.en}
                    </span>
                    <ButtonLink href="/console/coach" variant="inkSecondary" size="sm">
                      {t("Full SDK Generator →", "Generator SDK Lengkap →")}
                    </ButtonLink>
                  </div>
                </div>
              ) : (
                <div className="p-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap gap-1.5">
                      {GUARD_SIMULATIONS.map((sim) => (
                        <button
                          key={sim.id}
                          type="button"
                          onClick={() => setSimId(sim.id)}
                          className={`mk-pressable rounded-md border px-2.5 py-1.5 text-xs ${
                            simId === sim.id
                              ? "border-[#10B981]/60 bg-[#10B981]/15 font-medium text-[#6EE7B7]"
                              : "border-[#282D35] bg-[#16191D] text-[#A1A1AA] hover:border-[#3F4652] hover:text-white"
                          }`}
                        >
                          {lang === "id" ? sim.label.id : sim.label.en}
                        </button>
                      ))}
                    </div>
                    <span className="font-mono text-[11px] text-[#9CA3AF] tabular-nums">
                      {activeSim.latencyMs}ms · {activeSim.stream}
                    </span>
                  </div>

                  {/* Simulated Payload Header */}
                  <div className="mt-4 rounded-xl border border-[#262B33] bg-[#0D0F11] p-3.5 font-mono text-xs text-[#D4D4D8]">
                    <div className="flex flex-wrap justify-between gap-2">
                      <span className="truncate">
                        <span className="text-[#71717A]">From:</span> {activeSim.from}
                      </span>
                      <span className="truncate">
                        <span className="text-[#71717A]">To:</span> {activeSim.to}
                      </span>
                    </div>
                    <div className="mt-1 truncate">
                      <span className="text-[#71717A]">Subject:</span> {activeSim.subject}
                    </div>
                    {activeSim.attachment && (
                      <div className="mt-1 text-[#FCA5A5]">
                        <span className="text-[#71717A]">Attachment:</span> {activeSim.attachment}
                      </div>
                    )}
                  </div>

                  {/* Verdict Summary */}
                  <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#262B33] bg-[#16191D] p-4 tabular-nums">
                    <div>
                      <div className="font-mono text-[11px] text-[#9CA3AF]">
                        {t("Deliverability Score", "Skor Deliverability")}
                      </div>
                      <div className="mt-0.5 font-mono text-2xl font-bold text-[#F4F2EC]">
                        {activeSim.deliverabilityScore}
                        <span className="text-sm font-normal text-[#71717A]">/100</span>
                      </div>
                    </div>

                    <div className="flex items-center gap-3 font-mono text-xs">
                      <div className="text-right">
                        <div className="text-[#9CA3AF]">
                          L3: {activeSim.spamScore}/{activeSim.spamThreshold}
                        </div>
                        <div className="text-[#9CA3AF]">L4 AI: {activeSim.aiPhishScore}</div>
                      </div>
                      <span
                        className={`rounded-lg px-3 py-1.5 text-sm font-bold uppercase ${
                          activeSim.verdict === "pass"
                            ? "bg-[#10B981]/20 text-[#6EE7B7]"
                            : activeSim.verdict === "quarantine"
                              ? "bg-[#F59E0B]/20 text-[#FCD34D]"
                              : "bg-[#EF4444]/20 text-[#FCA5A5]"
                        }`}
                      >
                        {activeSim.verdict} · {activeSim.grade}
                      </span>
                    </div>
                  </div>

                  <p className="mt-3 text-xs leading-relaxed text-[#D4D4D8]">
                    {lang === "id" ? activeSim.summary.id : activeSim.summary.en}
                  </p>

                  <div className="mt-4 flex flex-wrap items-center justify-between gap-2 border-t border-[#222730] pt-3">
                    <span className="font-mono text-[11px] text-[#71717A]">
                      {t(
                        "Illustrative payload · Run live checks against your own HTML in Console",
                        "Payload ilustratif · Uji langsung HTML Anda di Konsol"
                      )}
                    </span>
                    <ButtonLink href="/console" variant="inkPrimary" size="sm">
                      {t("Test Custom Payload →", "Uji Payload Kustom →")}
                    </ButtonLink>
                  </div>
                </div>
              )}
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}
