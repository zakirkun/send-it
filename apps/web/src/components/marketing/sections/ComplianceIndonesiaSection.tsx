"use client";

import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { ArrowRightIcon, CheckIcon, LockIcon } from "@/components/marketing/ui/Icons";

export function ComplianceIndonesiaSection({ showDetailLink = true }: { showDetailLink?: boolean }) {
  const { t } = useI18n();

  return (
    <SectionShell id="compliance" tone="recessed">
      <div className="grid grid-cols-1 gap-12 lg:grid-cols-12">
        <div className="lg:col-span-5">
          <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#141413] sm:text-4xl">
            {t(
              "Built for Indonesia UU PDP & Coretax e-Faktur—ready for global ISP rules.",
              "Dirancang untuk UU PDP & Coretax e-Faktur Indonesia—siap untuk standar ISP global."
            )}
          </h2>
          <p className="mt-4 max-w-[58ch] text-sm leading-relaxed text-[#524F48] sm:text-base">
            {t(
              "Compliance is wired directly into the delivery pipeline, billing engine, and subscriber preference pages rather than left as an external checklist.",
              "Kepatuhan tertanam langsung di pipeline pengiriman, mesin tagihan, dan halaman preferensi pelanggan—bukan sekadar daftar periksa terpisah."
            )}
          </p>

          <div className="mt-8 flex flex-wrap gap-3">
            {showDetailLink && (
              <ButtonLink href="/compliance" variant="primary" size="md">
                {t("Read Compliance Specification", "Baca Spesifikasi Kepatuhan")}
                <ArrowRightIcon className="h-4 w-4" />
              </ButtonLink>
            )}
            <ButtonLink href="/console/finops" variant="secondary" size="md">
              {t("Open FinOps & e-Faktur", "Buka FinOps & e-Faktur")}
            </ButtonLink>
          </div>
        </div>

        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:col-span-7">
          <div className="rounded-xl border border-[#DAD4C8] bg-white p-5">
            <div className="flex items-start justify-between gap-2">
              <h3 className="text-base font-semibold text-[#141413]">
                {t("Consent Ledgers & 3×24h Breach Workflow", "Buku Besar Izin & Alur Insiden 3×24 Jam")}
              </h3>
              <LockIcon className="mt-0.5 h-4 w-4 shrink-0 text-[#047857]" />
            </div>
            <div className="mt-1 font-mono text-[11px] text-[#047857]">UU PDP · Law No. 27/2022</div>
            <ul className="mt-3 space-y-2 text-xs text-[#524F48]">
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "Zero-login HMAC-signed Hosted Preference Center (/preferences/[token]) synced immediately to consent logs.",
                    "Hosted Preference Center bertanda tangan HMAC tanpa login yang langsung tersinkron ke log izin."
                  )}
                </span>
              </li>
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "DSAR erasure tooling with active PSE Komdigi legal-hold protection.",
                    "Perangkat penghapusan DSAR dengan proteksi penahanan hukum PSE Komdigi."
                  )}
                </span>
              </li>
            </ul>
          </div>

          <div className="rounded-xl border border-[#DAD4C8] bg-white p-5">
            <div className="flex items-start justify-between gap-2">
              <h3 className="text-base font-semibold text-[#141413]">
                {t("Dual-Currency IDR/USD & Self-Serve e-Faktur", "Tagihan IDR/USD & e-Faktur Mandiri")}
              </h3>
              <span className="shrink-0 font-mono text-[11px] font-semibold text-[#047857] tabular-nums">
                11% PPN
              </span>
            </div>
            <div className="mt-1 font-mono text-[11px] text-[#047857]">PMK 131/2024 · Coretax</div>
            <ul className="mt-3 space-y-2 text-xs text-[#524F48]">
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "IDR via Midtrans VA/QRIS & Xendit e-wallets; USD via Stripe with hard monthly spend caps.",
                    "IDR lewat Midtrans VA/QRIS & e-wallet Xendit; USD via Stripe lengkap dengan batas belanja keras."
                  )}
                </span>
              </li>
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "16-digit PKP NPWP profile and Coretax e-Faktur CSV export applying 12% × 11/12 DPP Nilai Lain.",
                    "Profil NPWP PKP 16-digit dan ekspor CSV e-Faktur Coretax menerapkan 12% × 11/12 DPP Nilai Lain."
                  )}
                </span>
              </li>
            </ul>
          </div>

          <div className="rounded-xl border border-[#DAD4C8] bg-white p-5">
            <h3 className="text-base font-semibold text-[#141413]">
              {t("Bulk Sender Enforcement Built In", "Aturan Pengirim Massal Bawaan")}
            </h3>
            <div className="mt-1 font-mono text-[11px] text-[#047857]">Google · Yahoo · Microsoft</div>
            <ul className="mt-3 space-y-2 text-xs text-[#524F48]">
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "Automatic RFC 8058 One-Click List-Unsubscribe-Post headers on all broadcast streams.",
                    "Header List-Unsubscribe-Post satu-klik RFC 8058 otomatis di seluruh stream siaran."
                  )}
                </span>
              </li>
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "Hard < 0.30% complaint ceiling guarded by automated circuit breakers and RBL/DMARC monitoring.",
                    "Batas komplain < 0,30% dijaga circuit breaker otomatis dan pemantauan RBL/DMARC."
                  )}
                </span>
              </li>
            </ul>
          </div>

          <div className="rounded-xl border border-[#DAD4C8] bg-white p-5">
            <h3 className="text-base font-semibold text-[#141413]">
              {t("Tamper-Evident Audit & Data Residency", "Audit Anti-Ubah & Residensi Data")}
            </h3>
            <div className="mt-1 font-mono text-[11px] text-[#047857]">SHA-256 · SIEM · Zero-Retention</div>
            <ul className="mt-3 space-y-2 text-xs text-[#524F48]">
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "Immutable hash-chained workspace audit logs exportable in CSV, NDJSON, and CEF for SIEMs.",
                    "Log audit workspace berantai hash yang dapat diekspor ke CSV, NDJSON, dan CEF untuk SIEM."
                  )}
                </span>
              </li>
              <li className="flex items-start gap-2">
                <CheckIcon className="mt-0.5 h-3.5 w-3.5 shrink-0 text-[#047857]" />
                <span>
                  {t(
                    "Jakarta & Singapore data residency selection plus Zero-Body-Retention streams for sensitive OTPs.",
                    "Pilihan residensi data Jakarta & Singapura serta stream Zero-Body-Retention untuk OTP sensitif."
                  )}
                </span>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </SectionShell>
  );
}
