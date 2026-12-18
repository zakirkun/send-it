"use client";

import Link from "next/link";
import { MARKETING_FOOTER_COLUMNS } from "@/data/marketing/navigation";
import { useI18n } from "@/lib/i18n";
import { BrandMark } from "@/components/marketing/ui/Icons";

export function MarketingFooter() {
  const { lang, t } = useI18n();

  return (
    <footer className="border-t border-[#DAD4C8] bg-[#EFECE4] text-[#141413]">
      <div className="mx-auto max-w-7xl px-5 py-14 sm:px-8">
        <div className="grid grid-cols-1 gap-10 lg:grid-cols-12">
          <div className="lg:col-span-4">
            <Link href="/" className="inline-flex items-center gap-2.5">
              <BrandMark className="h-7 w-7" />
              <span className="text-base font-semibold tracking-[-0.02em]">Send-It</span>
            </Link>
            <p className="mt-4 max-w-sm text-sm leading-relaxed text-[#524F48]">
              {t(
                "Trust-first Transactional and Broadcast Email SaaS powered by a 4-Layer Anti-Fraud Guard, Native Linux Hybrid KumoMTA delivery, and native Indonesia (IDR / UU PDP / PMK 131/2024) + Global USD infrastructure.",
                "SaaS Email Transaksional dan Siaran berbasis kepercayaan dengan Guard Anti-Fraud 4-Lapis, pengiriman Native Linux Hybrid KumoMTA, serta dukungan infrastruktur Indonesia (IDR / UU PDP / PMK 131/2024) dan Global USD."
              )}
            </p>
            <div className="mt-5 flex flex-wrap gap-2 font-mono text-[11px] text-[#524F48]">
              <span className="rounded border border-[#CFC8B9] bg-[#F7F5F0] px-2 py-1">
                SMTP :587 / :465 / :2525
              </span>
              <span className="rounded border border-[#CFC8B9] bg-[#F7F5F0] px-2 py-1">
                REST OpenAPI 3.1
              </span>
              <span className="rounded border border-[#CFC8B9] bg-[#F7F5F0] px-2 py-1">
                UU PDP · RFC 8058
              </span>
            </div>
          </div>

          <div className="grid grid-cols-2 gap-8 sm:grid-cols-4 lg:col-span-8">
            {MARKETING_FOOTER_COLUMNS.map((col) => (
              <div key={col.title.en}>
                <h2 className="text-xs font-semibold uppercase tracking-[0.06em] text-[#141413]">
                  {lang === "id" ? col.title.id : col.title.en}
                </h2>
                <ul className="mt-3.5 space-y-2.5 text-sm">
                  {col.links.map((item) => (
                    <li key={item.href}>
                      <Link
                        href={item.href}
                        className="text-[#524F48] transition-colors duration-150 hover:text-[#047857]"
                      >
                        {lang === "id" ? item.label.id : item.label.en}
                      </Link>
                    </li>
                  ))}
                </ul>
              </div>
            ))}
          </div>
        </div>

        <div className="mt-12 flex flex-col justify-between gap-4 border-t border-[#DAD4C8] pt-6 text-xs text-[#524F48] sm:flex-row sm:items-center">
          <p>
            {t(
              "Send-It Email Infrastructure · Bilingual English & Bahasa Indonesia parity across Console, Admin & Preference Center.",
              "Infrastruktur Email Send-It · Dukungan penuh Bahasa Inggris & Bahasa Indonesia di Konsol, Admin & Preference Center."
            )}
          </p>
          <p className="font-mono text-[11px] text-[#524F48]">
            {t(
              "IDR excl. 11% effective PPN (PMK 131/2024) · USD excl. local VAT/GST",
              "IDR belum termasuk PPN efektif 11% (PMK 131/2024) · USD belum termasuk VAT/GST"
            )}
          </p>
        </div>
      </div>
    </footer>
  );
}
