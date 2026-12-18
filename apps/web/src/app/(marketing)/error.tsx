"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";

export default function MarketingRouteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="mx-auto max-w-xl px-6 py-24">
      <div className="rounded-xl border border-[#DAD4C8] bg-white p-8">
        <h1 className="text-xl font-semibold text-[#141413]">
          {t("This page hit an unexpected error", "Halaman ini mengalami kesalahan tak terduga")}
        </h1>
        <p className="mt-2 text-sm text-[#524F48]">{error.message}</p>
        <div className="mt-6 flex flex-wrap gap-3 text-sm">
          <button
            type="button"
            onClick={reset}
            className="mk-pressable rounded-lg bg-[#141413] px-4 py-2 font-medium text-[#F7F5F0]"
          >
            {t("Retry", "Coba Lagi")}
          </button>
          <Link
            href="/console"
            className="mk-pressable rounded-lg border border-[#BFB8A8] bg-white px-4 py-2 font-medium text-[#141413]"
          >
            {t("Open Console", "Buka Konsol")}
          </Link>
        </div>
      </div>
    </div>
  );
}
