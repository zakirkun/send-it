"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import React, { useMemo, useState } from "react";
import {
  AdminAuthProvider,
  resolveAdminRoute,
  useAdminAuth,
} from "@/components/admin/AdminAuthContext";
import { DynamicMenuItem, fetchDevTOTP } from "@/lib/adminApi";
import { IS_DEV_AUTH_ENABLED } from "@/lib/api";
import { LanguageSwitcher, useI18n } from "@/lib/i18n";

const DEMO_ADMINS = IS_DEV_AUTH_ENABLED
  ? [
      { label: "Super Admin (*)", email: "superadmin@send-it.io", pass: "SendItAdmin#2026" },
      { label: "Trust & Safety Lead", email: "trust@send-it.io", pass: "SendItTrust#2026" },
      { label: "Deliverability Ops", email: "deliverability@send-it.io", pass: "SendItMta#2026" },
      { label: "DPO / Legal (UU PDP)", email: "dpo@send-it.io", pass: "SendItDpo#2026" },
      { label: "Support (Read-Only)", email: "support@send-it.io", pass: "SendItSupport#2026" },
    ]
  : [];

function AdminShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const { t } = useI18n();
  const {
    token,
    user,
    permissions,
    navigation,
    hydrating,
    showStepUpModal,
    login,
    logout,
    closeStepUpModal,
    verifyStepUp,
  } = useAdminAuth();

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  // Login form state
  const [email, setEmail] = useState(IS_DEV_AUTH_ENABLED ? (DEMO_ADMINS[0]?.email ?? "") : "");
  const [password, setPassword] = useState(IS_DEV_AUTH_ENABLED ? (DEMO_ADMINS[0]?.pass ?? "") : "");
  const [totp, setTotp] = useState("");
  const [loginErr, setLoginErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  // Step-Up MFA modal state
  const [stepUpCode, setStepUpCode] = useState("");
  const [stepUpErr, setStepUpErr] = useState<string | null>(null);

  const groupedMenus = useMemo(() => {
    const groups: Record<string, DynamicMenuItem[]> = {};
    for (const item of navigation) {
      if (!groups[item.group_label]) groups[item.group_label] = [];
      groups[item.group_label].push(item);
    }
    return groups;
  }, [navigation]);

  const activeMenuItem = useMemo(
    () => navigation.find((item) => resolveAdminRoute(item) === pathname),
    [navigation, pathname]
  );

  async function fillDevTOTP(targetEmail: string) {
    try {
      const res = await fetchDevTOTP(targetEmail);
      setTotp(res.totp_code);
    } catch (e) {
      setLoginErr(e instanceof Error ? e.message : "Could not fetch dev TOTP");
    }
  }

  async function onLogin(e: React.FormEvent) {
    e.preventDefault();
    const code = totp.trim();
    if (!code) {
      setLoginErr(
        t(
          "Enter your 6-digit RFC 6238 TOTP authenticator code to sign in.",
          "Masukkan kode TOTP RFC 6238 6-digit Anda untuk masuk."
        )
      );
      return;
    }
    setBusy(true);
    setLoginErr(null);
    try {
      const nav = await login(email, password, code);
      // If user landed on a path not in their authorized SDUI nav, steer to their first allowed page
      const allowedRoutes = nav.map((m) => resolveAdminRoute(m));
      if (allowedRoutes.length > 0 && !allowedRoutes.includes(pathname)) {
        router.replace(allowedRoutes[0]);
      }
    } catch (ex) {
      setLoginErr(ex instanceof Error ? ex.message : "Admin login failed");
    } finally {
      setBusy(false);
    }
  }

  async function onVerifyStepUp(e: React.FormEvent) {
    e.preventDefault();
    setStepUpErr(null);
    try {
      await verifyStepUp(stepUpCode);
      setStepUpCode("");
    } catch (ex) {
      setStepUpErr(ex instanceof Error ? ex.message : "Invalid TOTP code");
    }
  }

  if (hydrating) {
    return (
      <main className="mx-auto flex min-h-screen max-w-md flex-col justify-center px-6 py-12">
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-center font-mono text-xs text-zinc-400">
          {t("Verifying Zero-Trust admin session...", "Memverifikasi sesi admin Zero-Trust...")}
        </div>
      </main>
    );
  }

  if (!token || !user) {
    return (
      <main className="mx-auto flex min-h-screen max-w-md flex-col justify-center px-6 py-12">
        <div className="rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 shadow-xl">
          <div className="mb-4 flex items-center justify-between gap-2">
            <div>
              <h1 className="text-lg font-semibold text-zinc-100">
                {t("Send-It Internal Admin", "Admin Internal Send-It")}
              </h1>
              <p className="text-xs text-zinc-400">
                {t(
                  "Zero-Trust Staff Portal · Dynamic RBAC + RFC 6238 TOTP MFA",
                  "Portal Staf Zero-Trust · RBAC Dinamis + MFA TOTP RFC 6238"
                )}
              </p>
            </div>
            <div className="flex items-center gap-2">
              <LanguageSwitcher compact />
              <Link href="/console" className="text-xs text-emerald-400 hover:underline">
                ← {t("Console", "Konsol")}
              </Link>
            </div>
          </div>

          {IS_DEV_AUTH_ENABLED && DEMO_ADMINS.length > 0 && (
            <div className="mb-4">
              <div className="mb-1.5 text-[11px] font-medium uppercase tracking-wider text-zinc-500">
                {t(
                  "Dev-Only Staff Persona Selector (Compare Dynamic Menus)",
                  "Pemilih Persona Staf Dev (Bandingkan Menu Dinamis)"
                )}
              </div>
              <div className="grid grid-cols-2 gap-1.5">
                {DEMO_ADMINS.map((adm) => (
                  <button
                    key={adm.email}
                    type="button"
                    onClick={() => {
                      setEmail(adm.email);
                      setPassword(adm.pass);
                      void fillDevTOTP(adm.email);
                    }}
                    className={`rounded-md border px-2 py-1.5 text-left text-xs transition ${
                      email === adm.email
                        ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                        : "border-zinc-800 bg-zinc-950 text-zinc-400 hover:text-zinc-200"
                    }`}
                  >
                    {adm.label}
                  </button>
                ))}
              </div>
            </div>
          )}

          <form onSubmit={onLogin} className="space-y-3 text-xs">
            <label className="block text-zinc-400">
              {t("Staff Email", "Email Staf")}
              <input
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
              />
            </label>
            <label className="block text-zinc-400">
              {t("Password (PBKDF2-HMAC-SHA256)", "Kata Sandi (PBKDF2-HMAC-SHA256)")}
              <input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
              />
            </label>
            <label className="block text-zinc-400">
              {t("6-Digit TOTP MFA Code", "Kode MFA TOTP 6-Digit")}
              <div className="mt-1 flex gap-2">
                <input
                  value={totp}
                  onChange={(e) => setTotp(e.target.value)}
                  placeholder="123456"
                  maxLength={6}
                  className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm tracking-widest text-zinc-100"
                />
                {IS_DEV_AUTH_ENABLED && (
                  <button
                    type="button"
                    onClick={() => void fillDevTOTP(email)}
                    className="rounded-lg border border-zinc-700 px-3 text-xs text-zinc-300 hover:bg-zinc-800"
                  >
                    {t("Dev Code", "Kode Dev")}
                  </button>
                )}
              </div>
            </label>
            {loginErr && (
              <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-2.5 text-rose-300">
                {loginErr}
              </div>
            )}
            <button
              type="submit"
              disabled={busy}
              className="w-full rounded-lg bg-emerald-500 py-2.5 text-sm font-semibold text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              {t("Sign In with TOTP MFA", "Masuk dengan MFA TOTP")}
            </button>
          </form>
        </div>
      </main>
    );
  }

  return (
    <div className="flex min-h-screen flex-col bg-zinc-950 text-zinc-100 md:flex-row">
      {/* Mobile Top Bar */}
      <div className="flex items-center justify-between border-b border-zinc-800 bg-zinc-950 px-4 py-3 md:hidden">
        <div className="min-w-0">
          <div className="truncate text-sm font-semibold text-zinc-100">Send-It Admin</div>
          <div className="truncate font-mono text-[10px] text-emerald-400">
            {activeMenuItem?.label ?? pathname}
          </div>
        </div>
        <div className="flex items-center gap-2">
          <LanguageSwitcher compact />
          <button
            type="button"
            onClick={() => setMobileMenuOpen((v) => !v)}
            className="rounded-lg border border-zinc-800 px-3 py-1.5 text-xs text-zinc-200 hover:bg-zinc-900"
          >
            {mobileMenuOpen ? t("Close", "Tutup") : t("Menu", "Menu")}
          </button>
        </div>
      </div>

      {/* Persistent Server-Driven Dynamic Multi-Page Sidebar (Real Next.js <Link> Routes) */}
      <aside
        className={`${
          mobileMenuOpen ? "block" : "hidden"
        } w-full shrink-0 border-b border-zinc-800 bg-zinc-950 p-4 md:sticky md:top-0 md:block md:h-screen md:w-64 md:overflow-y-auto md:border-b-0 md:border-r`}
      >
        <div className="mb-5 hidden items-center justify-between gap-2 border-b border-zinc-800 pb-4 md:flex">
          <div>
            <Link href="/admin" className="font-semibold text-zinc-100 hover:text-emerald-300">
              Send-It Admin
            </Link>
            <div className="font-mono text-[11px] text-emerald-400">
              SDUI ({navigation.length}) · {permissions.length} {t("perms", "izin")}
            </div>
          </div>
          <div className="flex items-center gap-2">
            <LanguageSwitcher compact />
            <Link href="/console" className="text-xs text-zinc-400 hover:text-zinc-200">
              {t("Console", "Konsol")}
            </Link>
          </div>
        </div>

        <nav className="space-y-4" aria-label={t("Admin modules", "Modul admin")}>
          {Object.entries(groupedMenus).map(([group, items]) => (
            <div key={group}>
              <div className="mb-1.5 px-2 font-mono text-[10px] uppercase tracking-wider text-zinc-500">
                {group}
              </div>
              <div className="space-y-1">
                {items.map((item) => {
                  const href = resolveAdminRoute(item);
                  const isActive = pathname === href;
                  return (
                    <Link
                      key={item.id}
                      href={href}
                      onClick={() => setMobileMenuOpen(false)}
                      className={`flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs transition ${
                        isActive
                          ? "bg-emerald-500/15 font-medium text-emerald-300"
                          : "text-zinc-400 hover:bg-zinc-900 hover:text-zinc-200"
                      }`}
                    >
                      <span className="truncate">{item.label}</span>
                      <span className="flex shrink-0 items-center gap-1.5 font-mono text-[10px]">
                        {item.step_up_mfa && <span className="text-amber-400">MFA</span>}
                        {item.badge_count ? (
                          <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-amber-300 tabular-nums">
                            {item.badge_count}
                          </span>
                        ) : null}
                      </span>
                    </Link>
                  );
                })}
              </div>
            </div>
          ))}
        </nav>

        <div className="mt-6 border-t border-zinc-800 pt-4 text-xs">
          <div className="truncate font-medium text-zinc-200">{user.full_name}</div>
          <div className="truncate font-mono text-[11px] text-zinc-500">{user.email}</div>
          <button
            type="button"
            onClick={() => void logout()}
            className="mt-3 w-full rounded-lg border border-zinc-800 py-1.5 text-zinc-400 hover:border-rose-500/40 hover:text-rose-300"
          >
            {t("Sign Out & Revoke Session", "Keluar & Cabut Sesi")}
          </button>
        </div>
      </aside>

      {/* Main Routed Admin Page Viewport */}
      <div className="min-w-0 flex-1">
        <header className="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-800/80 bg-zinc-950/70 px-6 py-3 font-mono text-xs">
          <div className="flex items-center gap-2 text-zinc-400">
            <Link href="/admin" className="hover:text-zinc-100">
              /admin
            </Link>
            {pathname !== "/admin" && (
              <>
                <span className="text-zinc-600">/</span>
                <span className="text-emerald-300">
                  {pathname.replace(/^\/admin\//, "")}
                </span>
              </>
            )}
          </div>
          <div className="flex items-center gap-3 text-[11px] text-zinc-500">
            <span>{activeMenuItem?.group_label ?? "Internal Admin"}</span>
            {activeMenuItem?.step_up_mfa && (
              <span className="rounded border border-amber-500/30 bg-amber-500/10 px-2 py-0.5 text-amber-300">
                Step-Up MFA Protected
              </span>
            )}
          </div>
        </header>

        <main className="p-6">{children}</main>
      </div>

      {/* Global Step-Up MFA Verification Modal */}
      {showStepUpModal && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/75 p-4">
          <div className="w-full max-w-sm rounded-2xl border border-amber-500/40 bg-zinc-900 p-5">
            <h3 className="text-base font-semibold text-amber-300">
              {t("Step-Up MFA Required", "Diperlukan Step-Up MFA")}
            </h3>
            <p className="mt-1 text-xs text-zinc-400">
              {t(
                "This sensitive admin mutation requires a fresh 6-digit RFC 6238 TOTP code.",
                "Aksi sensitif admin ini membutuhkan kode TOTP RFC 6238 6-digit terbaru."
              )}
            </p>
            <form onSubmit={onVerifyStepUp} className="mt-4 space-y-3">
              <div className="flex gap-2">
                <input
                  value={stepUpCode}
                  onChange={(e) => setStepUpCode(e.target.value)}
                  placeholder="6-digit TOTP"
                  maxLength={6}
                  className="flex-1 rounded-lg border border-zinc-700 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
                />
                {IS_DEV_AUTH_ENABLED && (
                  <button
                    type="button"
                    onClick={async () => {
                      setStepUpErr(null);
                      try {
                        const r = await fetchDevTOTP(user.email);
                        setStepUpCode(r.totp_code);
                      } catch (ex) {
                        setStepUpErr(ex instanceof Error ? ex.message : "Could not fetch dev TOTP");
                      }
                    }}
                    className="rounded-lg border border-zinc-700 px-3 text-xs text-zinc-300"
                  >
                    {t("Dev Code", "Kode Dev")}
                  </button>
                )}
              </div>
              {stepUpErr && <div className="text-xs text-rose-300">{stepUpErr}</div>}
              <div className="flex justify-end gap-2 text-xs">
                <button
                  type="button"
                  onClick={closeStepUpModal}
                  className="rounded-lg border border-zinc-700 px-3 py-1.5 text-zinc-400"
                >
                  {t("Cancel", "Batal")}
                </button>
                <button
                  type="submit"
                  className="rounded-lg bg-amber-400 px-4 py-1.5 font-medium text-zinc-950"
                >
                  {t("Verify & Continue", "Verifikasi & Lanjutkan")}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}

export default function AdminLayout({ children }: { children: React.ReactNode }) {
  return (
    <AdminAuthProvider>
      <AdminShell>{children}</AdminShell>
    </AdminAuthProvider>
  );
}
