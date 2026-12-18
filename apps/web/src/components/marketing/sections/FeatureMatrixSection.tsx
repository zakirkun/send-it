"use client";

import { FEATURE_MATRIX_ROWS, PRICING_ADDONS } from "@/data/marketing/pricingData";
import { useI18n } from "@/lib/i18n";
import { SectionShell } from "@/components/marketing/ui/SectionShell";

export function FeatureMatrixSection() {
  const { lang, t } = useI18n();

  return (
    <>
      <SectionShell id="comparison" tone="white">
        <div className="max-w-2xl">
          <h2 className="text-balance text-2xl font-semibold tracking-[-0.025em] text-[#141413] sm:text-3xl">
            {t("Plan capability comparison", "Perbandingan kapabilitas paket")}
          </h2>
          <p className="mt-2 text-sm text-[#524F48]">
            {t(
              "Every tier includes 4-Layer Anti-Fraud Guard protection, REST & SMTP submission, and RFC 8058 unsubscribe compliance.",
              "Setiap paket menyertakan proteksi Guard Anti-Fraud 4-Lapis, pengiriman REST & SMTP, serta kepatuhan berhenti berlangganan RFC 8058."
            )}
          </p>
        </div>

        <div className="mt-8 overflow-x-auto rounded-xl border border-[#DAD4C8]">
          <table className="w-full min-w-[700px] text-left text-xs tabular-nums">
            <thead className="border-b border-[#DAD4C8] bg-[#EFECE4] font-mono text-[#141413]">
              <tr>
                <th className="px-4 py-3.5">{t("Capability", "Kapabilitas")}</th>
                <th className="px-4 py-3.5">Free</th>
                <th className="px-4 py-3.5">Starter</th>
                <th className="px-4 py-3.5 text-[#047857]">Growth</th>
                <th className="px-4 py-3.5">Scale</th>
                <th className="px-4 py-3.5">Enterprise</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#DAD4C8] bg-white">
              {FEATURE_MATRIX_ROWS.map((row) => (
                <tr key={row.feature.en} className="hover:bg-[#F7F5F0]/70">
                  <td className="px-4 py-3.5">
                    <div className="font-medium text-[#141413]">
                      {lang === "id" ? row.feature.id : row.feature.en}
                    </div>
                    <div className="mt-0.5 font-mono text-[10px] text-[#524F48]">
                      {lang === "id" ? row.category.id : row.category.en}
                    </div>
                  </td>
                  <td className="px-4 py-3.5 font-mono text-[#524F48]">{row.values.free}</td>
                  <td className="px-4 py-3.5 font-mono text-[#524F48]">{row.values.starter}</td>
                  <td className="px-4 py-3.5 font-mono font-semibold text-[#047857]">
                    {row.values.growth}
                  </td>
                  <td className="px-4 py-3.5 font-mono text-[#141413]">{row.values.scale}</td>
                  <td className="px-4 py-3.5 font-mono text-[#141413]">{row.values.enterprise}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </SectionShell>

      <SectionShell id="addons" tone="recessed">
        <div className="max-w-2xl">
          <h2 className="text-balance text-2xl font-semibold tracking-[-0.025em] text-[#141413] sm:text-3xl">
            {t(
              "Dedicated infrastructure & verification add-ons",
              "Add-on infrastruktur khusus & verifikasi"
            )}
          </h2>
          <p className="mt-2 text-sm text-[#524F48]">
            {t(
              "Attach dedicated IPv4 warmup pools, standalone Guard API quotas, or deep verification credit packs as traffic expands.",
              "Tambahkan pool warmup IPv4 khusus, kuota Guard API mandiri, atau paket kredit verifikasi mendalam sesuai pertumbuhan trafik."
            )}
          </p>
        </div>

        <div className="mt-8 overflow-x-auto rounded-xl border border-[#DAD4C8] bg-white">
          <table className="w-full min-w-[640px] text-left text-xs tabular-nums">
            <thead className="border-b border-[#DAD4C8] bg-[#F7F5F0] font-mono text-[#524F48]">
              <tr>
                <th className="px-4 py-3">{t("Add-On", "Tambahan")}</th>
                <th className="px-4 py-3">USD</th>
                <th className="px-4 py-3">IDR</th>
                <th className="px-4 py-3">{t("Availability", "Ketersediaan")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#DAD4C8]">
              {PRICING_ADDONS.map((addon) => (
                <tr key={addon.id}>
                  <td className="px-4 py-3.5 font-medium text-[#141413]">
                    {lang === "id" ? addon.name.id : addon.name.en}
                  </td>
                  <td className="px-4 py-3.5 font-mono text-[#141413]">{addon.usd}</td>
                  <td className="px-4 py-3.5 font-mono text-[#047857]">{addon.idr}</td>
                  <td className="px-4 py-3.5 text-[#524F48]">
                    {lang === "id" ? addon.availability.id : addon.availability.en}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </SectionShell>
    </>
  );
}
