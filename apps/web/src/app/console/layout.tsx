"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import React, { useMemo, useState } from "react";
import { ConsoleProvider, useConsole } from "@/components/console/ConsoleContext";
import { CONSOLE_NAV_GROUPS, findConsoleNavByPath } from "@/components/console/consoleRoutes";
import { API_BASE, IS_DEV_AUTH_ENABLED } from "@/lib/api";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";

function ConsoleShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const { lang, t } = useI18n();
  const {
    apiKey,
    currentUser,
    health,
    healthErr,
    trustTier,
    trustScore,
    statusBanners,
    setApiKey,
    logoutCustomer,
  } = useConsole();

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});

  const activeNav = useMemo(() => findConsoleNavByPath(pathname), [pathname]);

  return (
    <div className="flex min-h-screen flex-col bg-zinc-950 text-zinc-100 lg:flex-row">
      {/* Mobile Header Toggle */}
      <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-950 px-4 py-3 lg:hidden">
        <Link href="/console" className="flex min-w-0 items-center gap-2.5">
          <span className="inline-flex h-7 w-7 shrink-0 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-xs font-bold text-emerald-400 ring-1 ring-emerald-500/30">
            SI
          </span>
          <div className="min-w-0">
            <div className="truncate text-sm font-semibold text-zinc-100">Send-It Console</div>
            {activeNav && (
              <div className="truncate font-mono text-[10px] text-emerald-400">
                {lang === "id" ? activeNav.item.labelId : activeNav.item.labelEn}
              </div>
            )}
          </div>
        </Link>
        <div className="flex items-center gap-2">
          <LanguageSwitcher compact />
          <button
            type="button"
            onClick={() => setMobileNavOpen((v) => !v)}
            className="rounded-lg border border-zinc-800 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-900"
          >
            {mobileNavOpen ? t("Close", "Tutup") : t("Menu", "Menu")}
          </button>
        </div>
      </div>

      {/* Persistent Multi-Page Grouped Sidebar (Real Next.js <Link> Routes) */}
      <aside
        className={`${
          mobileNavOpen ? "block" : "hidden"
        } w-full shrink-0 border-b border-zinc-800 bg-zinc-950 p-4 lg:sticky lg:top-0 lg:block lg:h-screen lg:w-64 lg:overflow-y-auto lg:border-b-0 lg:border-r`}
      >
        <div className="mb-5 hidden items-center justify-between border-b border-zinc-800 pb-4 lg:flex">
          <Link href="/console" className="flex items-center gap-2.5 hover:opacity-90">
            <span className="inline-flex h-8 w-8 items-center justify-center rounded-lg bg-emerald-500/15 font-mono text-sm font-bold text-emerald-400 ring-1 ring-emerald-500/30">
              SI
            </span>
            <div>
              <div className="text-sm font-semibold tracking-tight text-zinc-100">Send-It</div>
              <div className="font-mono text-[10px] text-emerald-400">v1.0 Enterprise</div>
            </div>
          </Link>
          <LanguageSwitcher compact />
        </div>

        <nav className="space-y-4" aria-label={t("Console navigation", "Navigasi konsol")}>
          {CONSOLE_NAV_GROUPS.map((grp) => {
            const isCollapsed = Boolean(collapsedGroups[grp.id]);
            return (
              <div key={grp.id}>
                <button
                  type="button"
                  onClick={() =>
                    setCollapsedGroups((prev) => ({ ...prev, [grp.id]: !prev[grp.id] }))
                  }
                  className="mb-1.5 flex w-full items-center justify-between px-2 font-mono text-[10px] uppercase tracking-wider text-zinc-500 hover:text-zinc-300"
                >
                  <span>{lang === "id" ? grp.labelId : grp.labelEn}</span>
                  <span>{isCollapsed ? "+" : "−"}</span>
                </button>
                {!isCollapsed && (
                  <div className="space-y-0.5">
                    {grp.items.map((item) => {
                      const isActive =
                        item.href === "/console"
                          ? pathname === "/console"
                          : pathname === item.href;
                      return (
                        <Link
                          key={item.id}
                          href={item.href}
                          onClick={() => setMobileNavOpen(false)}
                          className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs leading-snug transition ${
                            isActive
                              ? "bg-emerald-500/15 font-medium text-emerald-300"
                              : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                          }`}
                        >
                          <span className="truncate">
                            {lang === "id" ? item.labelId : item.labelEn}
                          </span>
                        </Link>
                      );
                    })}
                  </div>
                )}
              </div>
            );
          })}
        </nav>

        <div className="mt-6 space-y-2 border-t border-zinc-800 pt-4 text-xs">
          <Link
            href="/mail/inbox"
            onClick={() => setMobileNavOpen(false)}
            className="block rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-2 text-center font-semibold text-emerald-300 transition hover:bg-emerald-500/25"
          >
            {t("Open Webmail Client (/mail) →", "Buka Webmail (/mail) →")}
          </Link>
          <Link
            href="/"
            onClick={() => setMobileNavOpen(false)}
            className="block rounded-lg border border-zinc-800 px-3 py-2 text-center text-zinc-300 transition hover:border-emerald-500/40 hover:text-emerald-300"
          >
            {t("← Back to Landing Home", "← Kembali ke Beranda")}
          </Link>
          <Link
            href="/pricing"
            onClick={() => setMobileNavOpen(false)}
            className="block rounded-lg border border-zinc-800 px-3 py-2 text-center text-zinc-300 transition hover:border-emerald-500/40 hover:text-emerald-300"
          >
            {t("Plans & IDR/USD Pricing", "Paket & Harga IDR/USD")}
          </Link>
          <Link
            href="/admin"
            onClick={() => setMobileNavOpen(false)}
            className="block rounded-lg border border-zinc-800/80 px-3 py-1.5 text-center font-mono text-[11px] text-zinc-500 transition hover:border-zinc-700 hover:text-zinc-300"
          >
            {t("Internal Admin Portal →", "Portal Admin Internal →")}
          </Link>
        </div>
      </aside>

      {/* Main Routed Page Viewport */}
      <div className="min-w-0 flex-1">
        {/* Route Breadcrumb Strip */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800/80 bg-zinc-950/70 px-4 py-2.5 font-mono text-xs sm:px-6 lg:px-8">
          <div className="flex items-center gap-2 text-zinc-400">
            <Link href="/console" className="hover:text-zinc-100">
              /console
            </Link>
            {pathname !== "/console" && (
              <>
                <span className="text-zinc-600">/</span>
                <span className="text-emerald-300">{pathname.replace(/^\/console\//, "")}</span>
              </>
            )}
          </div>
          <div className="text-[11px] text-zinc-500">
            {activeNav
              ? lang === "id"
                ? activeNav.group.labelId
                : activeNav.group.labelEn
              : t("Workspace Console", "Konsol Workspace")}
          </div>
        </div>

        <main className="px-4 py-6 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-6xl">
            {statusBanners.length > 0 && (
              <div className="mb-4 space-y-2">
                {statusBanners.map((b) => (
                  <div
                    key={b.id}
                    className={`rounded-xl border px-4 py-2.5 text-xs ${
                      b.severity === "major_outage"
                        ? "border-rose-500/50 bg-rose-500/15 text-rose-200"
                        : "border-amber-500/40 bg-amber-500/10 text-amber-200"
                    }`}
                  >
                    <strong className="font-mono uppercase">
                      [{b.severity}] {b.title}:
                    </strong>{" "}
                    {b.message}
                  </div>
                ))}
              </div>
            )}

            {/* Persistent Top Status & Workspace Header */}
            <header className="mb-6 flex flex-col justify-between gap-4 border-b border-zinc-800 pb-5 md:flex-row md:items-center">
              <div className="min-w-0">
                <h1 className="text-xl font-semibold tracking-tight text-zinc-100">
                  {activeNav
                    ? lang === "id"
                      ? activeNav.item.labelId
                      : activeNav.item.labelEn
                    : t("Send-It Workspace Console", "Konsol Workspace Send-It")}
                </h1>
                <p className="mt-1 text-xs text-zinc-400">
                  {activeNav
                    ? lang === "id"
                      ? activeNav.item.descId
                      : activeNav.item.descEn
                    : t(
                        "Trust-First Transactional & Broadcast Email API · Native Linux MTA · 4-Layer Anti-Fraud Guard",
                        "API Email Transaksional & Siaran · Native Linux MTA · Guard Anti-Fraud 4-Lapis"
                      )}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
                <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 tabular-nums">
                  <span className="text-zinc-500">API: </span>
                  <span className={health ? "text-emerald-400" : "text-rose-400"}>
                    {health
                      ? `ONLINE (${health.mail_driver ?? "noop"})`
                      : `OFFLINE (${healthErr ?? API_BASE})`}
                  </span>
                </div>
                <div className="rounded-lg border border-zinc-800 bg-zinc-900 px-3 py-1.5 tabular-nums">
                  <span className="text-zinc-500">{t("Trust:", "Kepercayaan:")} </span>
                  <span className="text-emerald-300">
                    {trustTier}
                    {trustScore !== null ? ` (${trustScore})` : ""}
                  </span>
                </div>

                {currentUser ? (
                  <div className="flex items-center gap-2">
                    <Link
                      href="/console/team"
                      className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 px-3 py-1.5 text-emerald-300 hover:bg-emerald-500/20"
                    >
                      {currentUser.email} ({currentUser.role})
                    </Link>
                    <button
                      type="button"
                      onClick={() => void logoutCustomer()}
                      className="rounded-lg border border-zinc-700 px-2.5 py-1.5 text-zinc-300 hover:border-rose-500/40 hover:text-rose-300"
                    >
                      {t("Sign Out", "Keluar")}
                    </button>
                  </div>
                ) : IS_DEV_AUTH_ENABLED ? (
                  <select
                    value={apiKey}
                    onChange={(e) => setApiKey(e.target.value)}
                    className="rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-zinc-200 focus:border-emerald-500 focus:outline-none"
                  >
                    <option value="sk_test_dev_sendit_001">Workspace T2 (Dev)</option>
                    <option value="sk_live_dev_sendit_t0">Workspace T0 (Dev Sandbox)</option>
                  </select>
                ) : (
                  <div className="flex items-center gap-2">
                    <input
                      type="password"
                      value={apiKey}
                      onChange={(e) => setApiKey(e.target.value)}
                      placeholder={t(
                        "Paste sk_live_... API key",
                        "Tempel kunci API sk_live_..."
                      )}
                      className="w-44 rounded-lg border border-zinc-700 bg-zinc-900 px-3 py-1.5 text-zinc-200 focus:border-emerald-500 focus:outline-none"
                    />
                    <Link
                      href="/console/team"
                      className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-emerald-300 hover:bg-emerald-500/25"
                    >
                      {t("Sign In", "Masuk")}
                    </Link>
                  </div>
                )}
              </div>
            </header>

            {children}
          </div>
        </main>
      </div>
    </div>
  );
}

export default function ConsoleLayout({ children }: { children: React.ReactNode }) {
  return (
    <ConsoleProvider>
      <ConsoleShell>{children}</ConsoleShell>
    </ConsoleProvider>
  );
}
