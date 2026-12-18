"use client";

import { useState } from "react";
import {
  BillingCycle,
  CurrencyCode,
  estimateVolumePricing,
  formatCurrencyAmount,
  getPlanDisplayPrice,
  PRICING_PLANS,
  VOLUME_STEPS,
} from "@/data/marketing/pricingData";
import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { ArrowRightIcon, CheckIcon } from "@/components/marketing/ui/Icons";

export function PricingCalculatorSection({
  showCalculator = true,
  compactHeading = false,
}: {
  showCalculator?: boolean;
  compactHeading?: boolean;
}) {
  const { lang, t } = useI18n();
  const [currency, setCurrency] = useState<CurrencyCode>("IDR");
  const [cycle, setCycle] = useState<BillingCycle>("monthly");
  const [stepIndex, setStepIndex] = useState<number>(4); // 200,000 emails/mo default

  const selectedVolume = VOLUME_STEPS[stepIndex] ?? 200_000;
  const estimate = estimateVolumePricing(selectedVolume, currency, cycle);

  return (
    <SectionShell id="pricing" tone="paper">
      <div className="flex flex-col justify-between gap-6 lg:flex-row lg:items-end">
        <div className="max-w-2xl">
          {compactHeading ? (
            <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#141413] sm:text-4xl">
              {t("Transparent dual-currency pricing.", "Harga transparan dalam IDR dan USD.")}
            </h2>
          ) : (
            <h1 className="text-balance text-4xl font-semibold tracking-[-0.035em] text-[#141413] sm:text-5xl">
              {t(
                "Predictable IDR & USD pricing built for scale.",
                "Harga IDR & USD terukur untuk setiap skala pengiriman."
              )}
            </h1>
          )}
          <p className="mt-3 max-w-[64ch] text-sm leading-relaxed text-[#524F48] sm:text-base">
            {t(
              "Pay in Indonesian Rupiah (Midtrans VA/QRIS, Xendit) or US Dollars (Stripe). Annual billing saves 20% across all paid tiers.",
              "Bayar dalam Rupiah Indonesia (Midtrans VA/QRIS, Xendit) atau Dolar AS (Stripe). Pembayaran tahunan hemat 20% di seluruh paket berbayar."
            )}
          </p>
        </div>

        {/* Currency & Billing Cycle Controls */}
        <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
          <div
            role="group"
            aria-label={t("Currency", "Mata uang")}
            className="inline-flex rounded-lg border border-[#DAD4C8] bg-[#EFECE4] p-1"
          >
            {(["IDR", "USD"] as CurrencyCode[]).map((cur) => (
              <button
                key={cur}
                type="button"
                aria-pressed={currency === cur}
                onClick={() => setCurrency(cur)}
                className={`mk-pressable rounded-md px-3 py-1.5 ${
                  currency === cur
                    ? "bg-[#141413] font-semibold text-[#F7F5F0]"
                    : "text-[#524F48] hover:text-[#141413]"
                }`}
              >
                {cur}
              </button>
            ))}
          </div>

          <div
            role="group"
            aria-label={t("Billing cycle", "Siklus tagihan")}
            className="inline-flex rounded-lg border border-[#DAD4C8] bg-[#EFECE4] p-1"
          >
            <button
              type="button"
              aria-pressed={cycle === "monthly"}
              onClick={() => setCycle("monthly")}
              className={`mk-pressable rounded-md px-3 py-1.5 ${
                cycle === "monthly"
                  ? "bg-white font-semibold text-[#141413] shadow-xs"
                  : "text-[#524F48] hover:text-[#141413]"
              }`}
            >
              {t("Monthly", "Bulanan")}
            </button>
            <button
              type="button"
              aria-pressed={cycle === "annual"}
              onClick={() => setCycle("annual")}
              className={`mk-pressable rounded-md px-3 py-1.5 ${
                cycle === "annual"
                  ? "bg-[#047857] font-semibold text-white"
                  : "text-[#524F48] hover:text-[#141413]"
              }`}
            >
              {t("Annual (−20%)", "Tahunan (−20%)")}
            </button>
          </div>
        </div>
      </div>

      {/* Interactive Volume & PMK 131/2024 PPN Estimator */}
      {showCalculator && (
        <div className="mt-10 rounded-2xl border border-[#282D35] bg-[#111315] p-6 text-[#F4F2EC]">
          <div className="grid grid-cols-1 items-center gap-8 lg:grid-cols-12">
            <div className="lg:col-span-7">
              <div className="flex flex-wrap items-baseline justify-between gap-2">
                <label
                  htmlFor="volume-slider"
                  className="text-sm font-medium text-[#E4E4E7]"
                >
                  {t("Estimated monthly email volume", "Estimasi volume email bulanan")}
                </label>
                <span className="font-mono text-2xl font-bold text-[#6EE7B7] tabular-nums">
                  {selectedVolume >= 3_000_000
                    ? "3,000,000+"
                    : selectedVolume.toLocaleString(lang === "id" ? "id-ID" : "en-US")}{" "}
                  <span className="text-xs font-normal text-[#9CA3AF]">
                    {t("emails / mo", "email / bln")}
                  </span>
                </span>
              </div>

              <input
                id="volume-slider"
                type="range"
                min={0}
                max={VOLUME_STEPS.length - 1}
                step={1}
                value={stepIndex}
                onChange={(e) => setStepIndex(Number(e.target.value))}
                className="mt-4 h-2 w-full cursor-pointer appearance-none rounded-lg bg-[#262B33] accent-[#10B981]"
              />

              <div className="mt-2 flex justify-between font-mono text-[10px] text-[#9CA3AF] tabular-nums">
                <span>3k</span>
                <span>50k</span>
                <span>200k</span>
                <span>1M</span>
                <span>3M+</span>
              </div>
            </div>

            <div className="rounded-xl border border-[#262B33] bg-[#171A1E] p-4 lg:col-span-5">
              <div className="flex items-center justify-between border-b border-[#262B33] pb-3">
                <div>
                  <div className="font-mono text-[11px] text-[#9CA3AF]">
                    {t("Recommended Tier", "Paket Disarankan")}
                  </div>
                  <div className="text-lg font-semibold text-[#F4F2EC]">
                    {estimate.plan.name}
                  </div>
                </div>
                <ButtonLink href={estimate.plan.ctaHref} variant="inkPrimary" size="sm">
                  {lang === "id" ? estimate.plan.cta.id : estimate.plan.cta.en}
                </ButtonLink>
              </div>

              {estimate.subtotal === null ? (
                <div className="mt-3 text-xs text-[#D4D4D8]">
                  {t(
                    "Custom Enterprise cluster pricing starting at $499+/mo or Rp 7,9 jt+/mo with BYOIP, dedicated pools, and 99.99% SLA.",
                    "Harga klaster Enterprise kustom mulai Rp 7,9 jt+/bln atau $499+/bln dengan BYOIP, pool khusus, dan SLA 99,99%."
                  )}
                </div>
              ) : (
                <dl className="mt-3 space-y-1.5 font-mono text-xs tabular-nums">
                  <div className="flex justify-between text-[#D4D4D8]">
                    <dt>{t("Base subscription", "Langganan dasar")}</dt>
                    <dd>{formatCurrencyAmount(estimate.baseCost ?? 0, currency, lang)}</dd>
                  </div>
                  {estimate.overageEmails > 0 && (
                    <div className="flex justify-between text-[#A1A1AA]">
                      <dt>
                        {t("Est. overage", "Est. kelebihan")} (
                        {estimate.overageEmails.toLocaleString(lang === "id" ? "id-ID" : "en-US")})
                      </dt>
                      <dd>{formatCurrencyAmount(estimate.overageCost, currency, lang)}</dd>
                    </div>
                  )}
                  {currency === "IDR" && estimate.ppn11 !== null && estimate.subtotal > 0 && (
                    <div className="flex justify-between text-[#9CA3AF]">
                      <dt>PPN 11% (PMK 131/2024)</dt>
                      <dd>{formatCurrencyAmount(estimate.ppn11, "IDR", lang)}</dd>
                    </div>
                  )}
                  <div className="flex justify-between border-t border-[#262B33] pt-2 text-sm font-semibold text-[#6EE7B7]">
                    <dt>
                      {currency === "IDR" && estimate.subtotal > 0
                        ? t("Est. monthly total (incl. PPN)", "Est. total bulanan (termasuk PPN)")
                        : t("Est. monthly total", "Est. total bulanan")}
                    </dt>
                    <dd>
                      {formatCurrencyAmount(estimate.totalWithTax ?? 0, currency, lang)}
                    </dd>
                  </div>
                </dl>
              )}
            </div>
          </div>
        </div>
      )}

      {/* 5-Tier Plan Grid */}
      <div className="mt-10 grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-5">
        {PRICING_PLANS.map((plan) => {
          const isRecommended = showCalculator && estimate.plan.code === plan.code;
          const emphasized = isRecommended || (!showCalculator && plan.highlighted);

          return (
            <div
              key={plan.code}
              className={`flex flex-col justify-between rounded-2xl border p-5 transition-colors duration-150 ${
                emphasized
                  ? "border-[#047857] bg-white shadow-[0_12px_32px_-16px_rgba(4,120,87,0.28)]"
                  : "border-[#DAD4C8] bg-white/80"
              }`}
            >
              <div>
                <div className="flex items-center justify-between gap-2">
                  <h3 className="text-base font-semibold text-[#141413]">{plan.name}</h3>
                  {emphasized && (
                    <span className="rounded-md bg-[#E6F4EF] px-2 py-0.5 font-mono text-[10px] font-semibold text-[#047857]">
                      {isRecommended ? t("Best Fit", "Paling Pas") : t("Popular", "Populer")}
                    </span>
                  )}
                </div>

                <p className="mt-2 min-h-[3.5rem] text-xs leading-relaxed text-[#524F48]">
                  {lang === "id" ? plan.tagline.id : plan.tagline.en}
                </p>

                <div className="mt-4 border-t border-[#DAD4C8] pt-4">
                  <div className="font-mono text-2xl font-bold text-[#141413] tabular-nums">
                    {getPlanDisplayPrice(plan, currency, cycle, lang)}
                    {plan.monthlyUSD !== null && (
                      <span className="text-xs font-normal text-[#524F48]">
                        {t(" / mo", " / bln")}
                      </span>
                    )}
                  </div>
                  <div className="mt-1 font-mono text-[11px] text-[#524F48]">
                    {lang === "id" ? plan.overageNote.id : plan.overageNote.en}
                  </div>
                </div>

                <ul className="mt-4 space-y-2.5 text-xs text-[#141413]">
                  {plan.specs.map((spec) => (
                    <li key={spec.en} className="flex items-start gap-2">
                      <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                      <span>{lang === "id" ? spec.id : spec.en}</span>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="mt-6">
                <ButtonLink
                  href={plan.ctaHref}
                  variant={emphasized ? "primary" : "secondary"}
                  size="sm"
                  className="w-full"
                >
                  {lang === "id" ? plan.cta.id : plan.cta.en}
                  <ArrowRightIcon className="h-3.5 w-3.5" />
                </ButtonLink>
              </div>
            </div>
          );
        })}
      </div>

      <p className="mt-5 text-xs text-[#524F48]">
        {t(
          "Tax note: Displayed IDR tier rates exclude 11% effective PPN (PMK 131/2024: 12% × 11/12 DPP Nilai Lain). USD rates exclude applicable local VAT/GST.",
          "Catatan pajak: Tarif IDR di atas belum termasuk PPN efektif 11% (PMK 131/2024: 12% × 11/12 DPP Nilai Lain). Tarif USD belum termasuk VAT/GST lokal."
        )}
      </p>
    </SectionShell>
  );
}
