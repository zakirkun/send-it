export default function LoadingPage() {
  return (
    <main className="mx-auto flex min-h-screen max-w-6xl flex-col gap-4 px-6 py-10">
      <div className="h-10 w-64 animate-pulse rounded-lg bg-zinc-900" />
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <div className="h-32 animate-pulse rounded-xl border border-zinc-800 bg-zinc-900/60" />
        <div className="h-32 animate-pulse rounded-xl border border-zinc-800 bg-zinc-900/60" />
        <div className="h-32 animate-pulse rounded-xl border border-zinc-800 bg-zinc-900/60" />
      </div>
      <div className="h-64 animate-pulse rounded-xl border border-zinc-800 bg-zinc-900/60" />
    </main>
  );
}
