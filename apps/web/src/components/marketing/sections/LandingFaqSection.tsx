"use client";

import { LANDING_FAQS } from "@/data/marketing/landingContent";
import { useI18n } from "@/lib/i18n";
import { Accordion } from "@/components/marketing/ui/Accordion";
import { SectionShell } from "@/components/marketing/ui/SectionShell";

export function LandingFaqSection() {
  const { lang, t } = useI18n();

  const entries = LANDING_FAQS.map((faq) => ({
    id: faq.id,
    title: lang === "id" ? faq.question.id : faq.question.en,
    content: lang === "id" ? faq.answer.id : faq.answer.en,
  }));

  return (
    <SectionShell id="faq" tone="white">
      <div className="grid grid-cols-1 gap-10 lg:grid-cols-12">
        <div className="lg:col-span-4">
          <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#141413]">
            {t("Architecture & billing questions", "Pertanyaan arsitektur & tagihan")}
          </h2>
          <p className="mt-3 text-sm leading-relaxed text-[#524F48]">
            {t(
              "Direct technical answers on Linux KumoMTA delivery, unbypassable safety floors, Zero-Body-Retention OTPs, and Indonesian tax compliance.",
              "Jawaban teknis langsung seputar pengiriman KumoMTA Linux, lantai keamanan mutlak, OTP Zero-Body-Retention, dan kepatuhan pajak Indonesia."
            )}
          </p>
        </div>

        <div className="lg:col-span-8">
          <Accordion items={entries} defaultOpenId="native-linux-mta" />
        </div>
      </div>
    </SectionShell>
  );
}
