"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";

export default function NotFoundPage() {
  const { t } = useI18n();
  return (
    <main className="mx-auto flex min-h-screen max-w-lg flex-col justify-center px-6 py-16">
      <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-8">
        <div className="font-mono text-3xl font-bold text-emerald-400 tabular-nums">404</div>
        <h1 className="mt-2 text-xl font-semibold text-zinc-100">
          {t("Route not found", "Halaman tidak ditemukan")}
        </h1>
        <p className="mt-2 text-sm text-zinc-400">
          {t(
            "The Send-It page or preference link you requested does not exist or has expired.",
            "Halaman Send-It atau tautan preferensi yang Anda buka tidak ditemukan atau telah kedaluwarsa."
          )}
        </p>
        <div className="mt-6 flex flex-wrap gap-3 text-xs">
          <Link
            href="/"
            className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            {t("Landing Home", "Beranda")}
          </Link>
          <Link
            href="/console"
            className="rounded-lg border border-zinc-700 px-4 py-2 text-zinc-200 hover:bg-zinc-800"
          >
            {t("Open Console", "Buka Konsol")}
          </Link>
          <Link
            href="/pricing"
            className="rounded-lg border border-zinc-800 px-4 py-2 text-zinc-400 hover:text-zinc-200"
          >
            {t("View Pricing", "Lihat Harga")}
          </Link>
        </div>
      </div>
    </main>
  );
}
