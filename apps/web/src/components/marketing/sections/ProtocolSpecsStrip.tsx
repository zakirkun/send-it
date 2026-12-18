"use client";

import { ENGINEERING_SPECS } from "@/data/marketing/landingContent";
import { useI18n } from "@/lib/i18n";

export function ProtocolSpecsStrip() {
  const { lang } = useI18n();

  return (
    <section className="border-y border-[#DAD4C8] bg-white text-[#141413]">
      <div className="mx-auto max-w-7xl px-5 sm:px-8">
        <div className="grid grid-cols-1 divide-y divide-[#DAD4C8] sm:grid-cols-2 sm:divide-y-0 lg:grid-cols-4 lg:divide-x">
          {ENGINEERING_SPECS.map((spec, idx) => (
            <div
              key={spec.metric}
              className={`py-8 sm:px-6 ${idx === 0 ? "lg:pl-0" : ""} ${
                idx === ENGINEERING_SPECS.length - 1 ? "lg:pr-0" : ""
              } ${idx >= 2 ? "sm:border-t sm:border-[#DAD4C8] lg:border-t-0" : ""}`}
            >
              <div className="font-mono text-2xl font-semibold tracking-tight text-[#047857] tabular-nums">
                {spec.metric}
              </div>
              <p className="mt-2 text-sm font-semibold text-[#141413]">
                {lang === "id" ? spec.label.id : spec.label.en}
              </p>
              <p className="mt-1.5 text-xs leading-relaxed text-[#524F48]">
                {lang === "id" ? spec.detail.id : spec.detail.en}
              </p>
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
