"use client";

export default function GlobalError({
  error,
  reset,
}: {
  error: Error & { digest?: string };
  reset: () => void;
}) {
  return (
    <html lang="en">
      <body className="flex min-h-screen items-center justify-center bg-zinc-950 px-6 text-zinc-100">
        <div className="w-full max-w-md rounded-2xl border border-rose-500/30 bg-zinc-900 p-6">
          <h1 className="text-lg font-semibold">Application Error / Kesalahan Aplikasi</h1>
          <p className="mt-2 text-sm text-zinc-400">
            {error.message || "Unexpected fatal error. Click retry to recover."}
          </p>
          <button
            type="button"
            onClick={reset}
            className="mt-5 rounded-lg bg-emerald-500 px-4 py-2 text-xs font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            Reload / Muat Ulang
          </button>
        </div>
      </body>
    </html>
  );
}
