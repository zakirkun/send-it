"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { ArrowRightIcon } from "@/components/marketing/ui/Icons";

const ENGINEERING_ITEMS = [
  {
    href: "/console/sandbox-inbox",
    titleEn: "Virtual Sandbox Inbox for CI/CD",
    titleId: "Kotak Masuk Sandbox Virtual untuk CI/CD",
    descEn: "Catch-all test delivery with Gmail 102 KB clipping checks, extracted links, and OTP query assertions.",
    descId: "Tangkapan uji catch-all dengan deteksi pemotongan Gmail 102 KB, ekstraksi tautan, dan verifikasi OTP.",
  },
  {
    href: "/console/webhooks",
    titleEn: "Idempotency, Scoped Keys & HMAC Webhooks",
    titleId: "Idempotensi, Kunci Berskop & Webhook HMAC",
    descEn: "Prevent duplicate invoice sends with Idempotency-Key and verify every delivery webhook with HMAC-SHA256.",
    descId: "Cegah pengiriman ganda dengan Idempotency-Key dan verifikasi setiap webhook dengan HMAC-SHA256.",
  },
  {
    href: "/console/domains",
    titleEn: "Automated 2048-bit DKIM & DNS Verification",
    titleId: "Otomasi DKIM 2048-bit & Verifikasi DNS",
    descEn: "Generate RSA-2048 selectors, validate SPF/DKIM/DMARC alignment live, and rotate keys without downtime.",
    descId: "Buat selektor RSA-2048, validasi alignment SPF/DKIM/DMARC langsung, dan rotasi kunci tanpa henti.",
  },
  {
    href: "/console/finops",
    titleEn: "SIEM Audit Export & MCP AI Manifest",
    titleId: "Ekspor Audit SIEM & Manifes AI MCP",
    descEn: "Stream immutable SHA-256 hash-chained events in CSV, NDJSON, or CEF and connect agent tooling via MCP.",
    descId: "Ekspor log audit berantai hash SHA-256 dalam CSV, NDJSON, atau CEF serta integrasi agen lewat MCP.",
  },
];

const GROWTH_ITEMS = [
  {
    href: "/console/visual-builder",
    titleEn: "Visual Block Builder & AI Send-Time Optimization",
    titleId: "Editor Blok Visual & Optimasi Waktu Kirim AI",
    descEn: "Compose responsive campaigns with brand kits, dark-mode preview, and per-recipient send-hour windows.",
    descId: "Susun kampanye responsif dengan brand kit, pratinjau mode gelap, dan jadwal kirim optimal per penerima.",
  },
  {
    href: "/console/templates",
    titleEn: "Versioned Multi-Locale Template Studio",
    titleId: "Studio Templat Multi-Bahasa Berversi",
    descEn: "Author EN, ID, and MS variants side-by-side with live variable rendering, publishing, and 1-click rollback.",
    descId: "Kelola varian EN, ID, dan MS berdampingan dengan pratinjau variabel, publikasi, dan rollback 1-klik.",
  },
  {
    href: "/console/contacts",
    titleEn: "Contacts 360, Auto-Sunset & Preference Center",
    titleId: "Kontak 360, Auto-Sunset & Preference Center",
    descEn: "Score engagement tiers automatically, suppress dormant cold contacts, and let users opt down instead of marking spam.",
    descId: "Skor keterlibatan otomatis, supresi kontak dingin, dan beri opsi frekuensi daripada laporan spam.",
  },
  {
    href: "/console/coach",
    titleEn: "Bilingual 0–100 Deliverability Health Coach",
    titleId: "Pelatih Kesehatan Deliverability 0–100 Dwi-Bahasa",
    descEn: "Surface concrete DNS, bounce, and complaint remediation actions with proactive Slack, Telegram, and webhook alerts.",
    descId: "Tampilkan langkah perbaikan DNS, bounce, dan komplain konkret lengkap dengan peringatan Slack, Telegram & webhook.",
  },
];

export function DualAudienceSection() {
  const { lang, t } = useI18n();

  return (
    <SectionShell tone="white">
      <div className="max-w-2xl">
        <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#141413] sm:text-4xl">
          {t(
            "One trust ledger for backend engineers and growth teams.",
            "Satu fondasi reputasi untuk engineer backend dan tim growth."
          )}
        </h2>
        <p className="mt-4 max-w-[66ch] text-sm leading-relaxed text-[#524F48] sm:text-base">
          {t(
            "Stop stitching together a transactional relay, a separate campaign tool, a CSV cleaner, and a DMARC checker. Every workspace module shares the same domain auth, suppression list, and Guard verdicts.",
            "Berhenti menggabungkan relay transaksional, alat kampanye terpisah, pembersih CSV, dan pemeriksa DMARC. Semua modul workspace berbagi autentikasi domain, supresi, dan putusan Guard yang sama."
          )}
        </p>
      </div>

      <div className="mt-12 grid grid-cols-1 gap-10 lg:grid-cols-2 lg:gap-12">
        {/* Column 1: Backend & Platform Engineering */}
        <div>
          <div className="border-b-2 border-[#141413] pb-3">
            <h3 className="text-base font-semibold text-[#141413]">
              {t("Backend & Platform Engineering", "Backend & Platform Engineering")}
            </h3>
          </div>
          <ul className="divide-y divide-[#DAD4C8]">
            {ENGINEERING_ITEMS.map((item) => (
              <li key={item.href} className="py-5">
                <Link
                  href={item.href}
                  className="group flex items-start justify-between gap-4"
                >
                  <div>
                    <div className="text-sm font-semibold text-[#141413] transition-colors duration-150 group-hover:text-[#047857]">
                      {lang === "id" ? item.titleId : item.titleEn}
                    </div>
                    <p className="mt-1 text-xs leading-relaxed text-[#524F48]">
                      {lang === "id" ? item.descId : item.descEn}
                    </p>
                  </div>
                  <ArrowRightIcon className="mt-1 h-4 w-4 shrink-0 text-[#524F48] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[#047857]" />
                </Link>
              </li>
            ))}
          </ul>
        </div>

        {/* Column 2: Growth, Lifecycle & Deliverability */}
        <div>
          <div className="border-b-2 border-[#047857] pb-3">
            <h3 className="text-base font-semibold text-[#141413]">
              {t("Growth, Lifecycle & Deliverability", "Growth, Lifecycle & Deliverability")}
            </h3>
          </div>
          <ul className="divide-y divide-[#DAD4C8]">
            {GROWTH_ITEMS.map((item) => (
              <li key={item.href} className="py-5">
                <Link
                  href={item.href}
                  className="group flex items-start justify-between gap-4"
                >
                  <div>
                    <div className="text-sm font-semibold text-[#141413] transition-colors duration-150 group-hover:text-[#047857]">
                      {lang === "id" ? item.titleId : item.titleEn}
                    </div>
                    <p className="mt-1 text-xs leading-relaxed text-[#524F48]">
                      {lang === "id" ? item.descId : item.descEn}
                    </p>
                  </div>
                  <ArrowRightIcon className="mt-1 h-4 w-4 shrink-0 text-[#524F48] transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-[#047857]" />
                </Link>
              </li>
            ))}
          </ul>
        </div>
      </div>
    </SectionShell>
  );
}
