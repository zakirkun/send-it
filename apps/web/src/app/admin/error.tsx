"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";

export default function AdminRouteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="mx-auto max-w-xl rounded-2xl border border-rose-500/30 bg-zinc-900/80 p-6 text-xs">
      <h2 className="text-base font-semibold text-rose-300">
        {t("Admin module encountered an error", "Terjadi kesalahan pada modul admin")}
      </h2>
      <p className="mt-2 text-zinc-400">{error.message}</p>
      <div className="mt-4 flex gap-2">
        <button
          type="button"
          onClick={reset}
          className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-semibold text-zinc-950 hover:bg-emerald-400"
        >
          {t("Retry Module", "Coba Lagi")}
        </button>
        <Link
          href="/admin"
          className="rounded-lg border border-zinc-700 px-3.5 py-1.5 text-zinc-200 hover:bg-zinc-800"
        >
          {t("Executive Ops", "Ringkasan Eksekutif")}
        </Link>
      </div>
    </div>
  );
}
