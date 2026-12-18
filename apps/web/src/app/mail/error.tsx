"use client";

import Link from "next/link";
import { useI18n } from "@/lib/i18n";

export default function MailRouteError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="mx-auto my-20 max-w-lg rounded-2xl border border-rose-500/30 bg-zinc-900 p-6 text-xs">
      <h2 className="text-base font-semibold text-rose-300">
        {t("Webmail encountered an error", "Webmail mengalami kesalahan")}
      </h2>
      <p className="mt-2 text-zinc-400">{error.message}</p>
      <div className="mt-4 flex gap-2">
        <button
          type="button"
          onClick={reset}
          className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-semibold text-zinc-950"
        >
          {t("Retry", "Coba Lagi")}
        </button>
        <Link
          href="/console/mailboxes"
          className="rounded-lg border border-zinc-700 px-3.5 py-1.5 text-zinc-200"
        >
          {t("Manage Mailboxes", "Kelola Mailbox")}
        </Link>
      </div>
    </div>
  );
}
