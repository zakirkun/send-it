"use client";

import { ClosingCtaSection } from "@/components/marketing/sections/ClosingCtaSection";
import { ComplianceIndonesiaSection } from "@/components/marketing/sections/ComplianceIndonesiaSection";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { ArrowRightIcon, CheckIcon } from "@/components/marketing/ui/Icons";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { useI18n } from "@/lib/i18n";

const COMPLIANCE_CONTROLS = [
  {
    regime: "Google / Yahoo / Microsoft",
    requirementEn: "Bulk Sender Authentication & < 0.30% Complaint Ceiling",
    requirementId: "Autentikasi Pengirim Massal & Batas Komplain < 0,30%",
    enforcementEn:
      "2048-bit RSA DKIM, live SPF/DMARC alignment verification, automatic RFC 8058 One-Click List-Unsubscribe-Post headers, and circuit breakers triggered before complaint rates reach 0.30%.",
    enforcementId:
      "DKIM RSA 2048-bit, verifikasi alignment SPF/DMARC langsung, header List-Unsubscribe-Post RFC 8058 otomatis, dan circuit breaker aktif sebelum tingkat komplain menyentuh 0,30%.",
  },
  {
    regime: "Indonesia UU PDP (Law No. 27/2022)",
    requirementEn: "Consent Ledgers, DSAR Erasure & 3×24h Breach Tracking",
    requirementId: "Buku Besar Izin, Penghapusan DSAR & Pelacakan Insiden 3×24 Jam",
    enforcementEn:
      "Every preference toggle and opt-out on /preferences/[token] writes an immutable consent record; internal DPO operators manage DSAR workflows, 72-hour breach deadlines, and PSE Komdigi legal holds.",
    enforcementId:
      "Setiap perubahan preferensi dan opt-out di /preferences/[token] mencatat izin permanen; operator DPO mengelola DSAR, tenggat pelaporan insiden 3×24 jam, dan penahanan hukum PSE Komdigi.",
  },
  {
    regime: "PMK 131/2024 · Coretax e-Faktur",
    requirementEn: "11% Effective PPN & Self-Serve PKP Tax Invoicing",
    requirementId: "PPN Efektif 11% & Faktur Pajak PKP Mandiri",
    enforcementEn:
      "IDR subscriptions apply 12% × (11/12) DPP Nilai Lain = 11% effective PPN. Workspaces store 16-digit PKP NPWP profiles and download Coretax-compatible e-Faktur CSV files directly from FinOps.",
    enforcementId:
      "Langganan IDR menerapkan 12% × (11/12) DPP Nilai Lain = PPN efektif 11%. Workspace menyimpan profil NPWP PKP 16-digit dan mengunduh CSV e-Faktur kompatibel Coretax langsung dari FinOps.",
  },
  {
    regime: "Security & Privacy Floor",
    requirementEn: "Zero-Body-Retention OTPs & Immutable SHA-256 Audit Logs",
    requirementId: "OTP Zero-Body-Retention & Log Audit SHA-256 Anti-Ubah",
    enforcementEn:
      "Zero-Body-Retention streams purge HTML/text bodies after handoff and disallow 1-click resend (HTTP 422). Workspace audit logs are hash-chained with SHA-256 and exportable as CSV, NDJSON, or CEF.",
    enforcementId:
      "Stream Zero-Body-Retention menghapus isi HTML/teks setelah dikirim dan memblokir kirim ulang 1-klik (HTTP 422). Log audit workspace berantai hash SHA-256 dan dapat diekspor sebagai CSV, NDJSON, atau CEF.",
  },
];

export default function CompliancePage() {
  const { lang, t } = useI18n();

  return (
    <>
      <SectionShell tone="paper" bordered={false}>
        <div className="max-w-3xl">
          <h1 className="text-balance text-4xl font-semibold tracking-[-0.035em] text-[#141413] sm:text-5xl sm:leading-[1.06]">
            {t(
              "Deliverability, Privacy & Indonesian Tax Compliance by Default",
              "Kepatuhan Deliverability, Privasi & Pajak Indonesia Secara Bawaan"
            )}
          </h1>
          <p className="mt-5 max-w-[66ch] text-base leading-relaxed text-[#524F48]">
            {t(
              "Send-It enforces global ISP deliverability standards, Indonesia UU PDP Law No. 27/2022, and PMK 131/2024 Coretax tax billing natively inside the platform—backed by immutable audit evidence.",
              "Send-It menegakkan standar deliverability ISP global, UU PDP Indonesia No. 27/2022, serta perpajakan Coretax PMK 131/2024 secara langsung di dalam platform—didukung bukti audit permanen."
            )}
          </p>
          <div className="mt-8 flex flex-wrap gap-3">
            <ButtonLink href="/console/finops" variant="primary" size="lg">
              {t("Inspect FinOps & SIEM in Console", "Tinjau FinOps & SIEM di Konsol")}
              <ArrowRightIcon className="h-4 w-4" />
            </ButtonLink>
            <ButtonLink href="/pricing" variant="secondary" size="lg">
              {t("View IDR / USD Plans", "Lihat Paket IDR / USD")}
            </ButtonLink>
          </div>
        </div>
      </SectionShell>

      <ComplianceIndonesiaSection showDetailLink={false} />

      <SectionShell tone="white">
        <div className="max-w-2xl">
          <h2 className="text-balance text-2xl font-semibold tracking-[-0.025em] text-[#141413] sm:text-3xl">
            {t("Enforced technical controls", "Kontrol teknis yang ditegakkan")}
          </h2>
          <p className="mt-2 text-sm text-[#524F48]">
            {t(
              "Every control below maps directly to working code paths in Send-It's Go core, Customer Console, Hosted Preference Center, and Internal Admin Panel.",
              "Setiap kontrol di bawah terhubung langsung ke alur kerja nyata di Go Core, Konsol Pelanggan, Hosted Preference Center, dan Panel Admin Internal Send-It."
            )}
          </p>
        </div>

        <div className="mt-8 divide-y divide-[#DAD4C8] border-y border-[#DAD4C8]">
          {COMPLIANCE_CONTROLS.map((ctrl) => (
            <div
              key={ctrl.regime}
              className="grid grid-cols-1 gap-4 py-6 lg:grid-cols-12 lg:gap-8"
            >
              <div className="lg:col-span-4">
                <h3 className="text-base font-semibold text-[#141413]">
                  {lang === "id" ? ctrl.requirementId : ctrl.requirementEn}
                </h3>
                <div className="mt-1 font-mono text-[11px] font-medium text-[#047857]">
                  {ctrl.regime}
                </div>
              </div>
              <div className="flex items-start gap-2.5 text-sm leading-relaxed text-[#524F48] lg:col-span-8">
                <CheckIcon className="mt-1 h-4 w-4 shrink-0 text-[#047857]" />
                <p>{lang === "id" ? ctrl.enforcementId : ctrl.enforcementEn}</p>
              </div>
            </div>
          ))}
        </div>
      </SectionShell>

      <ClosingCtaSection />
    </>
  );
}
