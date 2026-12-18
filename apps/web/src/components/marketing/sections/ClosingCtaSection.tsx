"use client";

import { useI18n } from "@/lib/i18n";
import { ButtonLink } from "@/components/marketing/ui/ButtonLink";
import { SectionShell } from "@/components/marketing/ui/SectionShell";
import { ArrowRightIcon } from "@/components/marketing/ui/Icons";

export function ClosingCtaSection() {
  const { t } = useI18n();

  return (
    <SectionShell tone="ink" className="mk-instrument-grid">
      <div className="flex flex-col justify-between gap-8 lg:flex-row lg:items-center">
        <div className="max-w-2xl">
          <h2 className="text-balance text-3xl font-semibold tracking-[-0.03em] text-[#F4F2EC] sm:text-4xl">
            {t(
              "Send your first guarded email in under two minutes.",
              "Kirim email pertama yang terlindungi Guard dalam kurang dari dua menit."
            )}
          </h2>
          <p className="mt-3 max-w-[62ch] text-sm leading-relaxed text-[#A1A1AA] sm:text-base">
            {t(
              "Start on the Free tier (3,000 emails/mo) with Virtual Sandbox Inbox capture, live 4-Layer Guard scoring, and drop-in REST & SMTP credentials—no credit card required.",
              "Mulai di paket Free (3.000 email/bln) dengan tangkapan Sandbox Inbox Virtual, skor Guard 4-Lapis langsung, serta kredensial REST & SMTP—tanpa kartu kredit."
            )}
          </p>
        </div>

        <div className="flex flex-wrap gap-3">
          <ButtonLink href="/console" variant="inkPrimary" size="lg">
            {t("Open Workspace Console", "Buka Konsol Workspace")}
            <ArrowRightIcon className="h-4 w-4" />
          </ButtonLink>
          <ButtonLink href="/pricing" variant="inkSecondary" size="lg">
            {t("Compare IDR & USD Plans", "Bandingkan Paket IDR & USD")}
          </ButtonLink>
        </div>
      </div>
    </SectionShell>
  );
}
