"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";

export default function RouteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const { t } = useI18n();
  return (
    <main className="mx-auto flex min-h-screen max-w-lg flex-col justify-center px-6 py-16">
      <div className="rounded-2xl border border-rose-500/30 bg-zinc-900/80 p-6 shadow-xl">
        <h1 className="text-lg font-semibold text-zinc-100">
          {t("Something interrupted this view", "Terjadi gangguan pada tampilan ini")}
        </h1>
        <p className="mt-2 text-sm text-zinc-400">
          {error.message ||
            t(
              "An unexpected rendering error occurred. Your session and data remain safe.",
              "Terjadi kesalahan tampilan tak terduga. Sesi dan data Anda tetap aman."
            )}
        </p>
        {error.digest && (
          <div className="mt-3 font-mono text-xs text-zinc-500">Ref: {error.digest}</div>
        )}
        <div className="mt-6 flex flex-wrap gap-3 text-xs">
          <button
            type="button"
            onClick={reset}
            className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            {t("Retry View", "Muat Ulang Tampilan")}
          </button>
          <Link
            href="/console"
            className="rounded-lg border border-zinc-700 px-4 py-2 text-zinc-300 hover:bg-zinc-800"
          >
            {t("Back to Console", "Kembali ke Konsol")}
          </Link>
          <Link
            href="/"
            className="rounded-lg border border-zinc-800 px-4 py-2 text-zinc-400 hover:text-zinc-200"
          >
            {t("Home", "Beranda")}
          </Link>
        </div>
      </div>
    </main>
  );
}
