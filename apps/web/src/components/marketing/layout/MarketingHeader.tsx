"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useState } from "react";
import { MARKETING_NAV_LINKS } from "@/data/marketing/navigation";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { ArrowRightIcon, BrandMark, CloseIcon, MenuIcon } from "@/components/marketing/ui/Icons";

export function MarketingHeader() {
  const pathname = usePathname();
  const { lang, t } = useI18n();
  const [mobileOpen, setMobileOpen] = useState(false);

  return (
    <header className="sticky top-0 z-40 border-b border-[#DAD4C8] bg-[#F7F5F0]/95 backdrop-blur-sm">
      <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-5 py-3.5 sm:px-8">
        <div className="flex items-center gap-8">
          <Link
            href="/"
            className="flex items-center gap-2.5 text-[#141413] transition-opacity duration-150 hover:opacity-85"
          >
            <BrandMark className="h-7 w-7 shrink-0" />
            <span className="text-base font-semibold tracking-[-0.02em]">Send-It</span>
          </Link>

          <nav
            aria-label={t("Primary navigation", "Navigasi utama")}
            className="hidden items-center gap-1 md:flex"
          >
            {MARKETING_NAV_LINKS.map((item) => {
              const active = item.href === "/" ? pathname === "/" : pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={`rounded-md px-3 py-1.5 text-sm transition-colors duration-150 ${
                    active
                      ? "bg-[#EFECE4] font-medium text-[#141413]"
                      : "text-[#524F48] hover:bg-[#EFECE4]/60 hover:text-[#141413]"
                  }`}
                >
                  {lang === "id" ? item.label.id : item.label.en}
                </Link>
              );
            })}
          </nav>
        </div>

        <div className="hidden items-center gap-2.5 md:flex">
          <LanguageSwitcher variant="light" compact />
          <ButtonLink href="/console" variant="secondary" size="sm">
            {t("Open Console", "Buka Konsol")}
          </ButtonLink>
          <ButtonLink href="/console/team" variant="primary" size="sm">
            {t("Start Free", "Mulai Gratis")}
            <ArrowRightIcon className="h-3.5 w-3.5" />
          </ButtonLink>
        </div>

        <div className="flex items-center gap-2 md:hidden">
          <LanguageSwitcher variant="light" compact />
          <button
            type="button"
            aria-label={mobileOpen ? t("Close menu", "Tutup menu") : t("Open menu", "Buka menu")}
            aria-expanded={mobileOpen}
            onClick={() => setMobileOpen((v) => !v)}
            className="mk-pressable inline-flex h-9 w-9 items-center justify-center rounded-lg border border-[#DAD4C8] bg-white text-[#141413]"
          >
            {mobileOpen ? <CloseIcon className="h-4 w-4" /> : <MenuIcon className="h-4 w-4" />}
          </button>
        </div>
      </div>

      {/* Mobile Navigation Drawer */}
      {mobileOpen && (
        <div className="border-t border-[#DAD4C8] bg-[#F7F5F0] px-5 py-4 md:hidden">
          <nav className="flex flex-col gap-1" aria-label={t("Mobile navigation", "Navigasi seluler")}>
            {MARKETING_NAV_LINKS.map((item) => {
              const active = item.href === "/" ? pathname === "/" : pathname === item.href;
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  onClick={() => setMobileOpen(false)}
                  className={`rounded-lg px-3 py-2.5 text-sm ${
                    active
                      ? "bg-[#EFECE4] font-semibold text-[#141413]"
                      : "text-[#524F48] hover:bg-[#EFECE4]/70 hover:text-[#141413]"
                  }`}
                >
                  {lang === "id" ? item.label.id : item.label.en}
                </Link>
              );
            })}
          </nav>
          <div className="mt-4 grid grid-cols-2 gap-2 border-t border-[#DAD4C8] pt-4">
            <ButtonLink href="/console" variant="secondary" size="sm" className="w-full">
              {t("Open Console", "Buka Konsol")}
            </ButtonLink>
            <ButtonLink href="/console/team" variant="primary" size="sm" className="w-full">
              {t("Start Free", "Mulai Gratis")}
            </ButtonLink>
          </div>
        </div>
      )}
    </header>
  );
}
