"use client";

import Link from "next/link";
import { useParams, usePathname, useRouter } from "next/navigation";
import { useEffect } from "react";
import { resolveAdminRoute, useAdminAuth } from "@/components/admin/AdminAuthContext";
import { useI18n } from "@/lib/i18n";

export default function AdminDynamicModulePage() {
  const params = useParams<{ slug?: string[] }>();
  const pathname = usePathname();
  const router = useRouter();
  const { navigation, hasPermission } = useAdminAuth();
  const { t } = useI18n();

  const slugParts = params?.slug ?? [];
  const rawSlug = slugParts.join("/");

  // Redirect legacy underscore URLs (e.g. /admin/guard_studio -> /admin/guard-studio)
  useEffect(() => {
    if (rawSlug === "guard_studio") {
      router.replace("/admin/guard-studio");
    } else if (rawSlug === "overview") {
      router.replace("/admin");
    }
  }, [rawSlug, router]);

  const matchedMenu = navigation.find(
    (m) =>
      resolveAdminRoute(m) === pathname ||
      m.key === rawSlug ||
      m.key.replace(/_/g, "-") === rawSlug
  );

  if (!matchedMenu) {
    return (
      <div className="mx-auto max-w-xl rounded-2xl border border-zinc-800 bg-zinc-900/70 p-6 text-xs">
        <div className="font-mono text-amber-300">404 · {pathname}</div>
        <h1 className="mt-2 text-lg font-semibold text-zinc-100">
          {t("Admin module not found or unauthorized", "Modul admin tidak ditemukan atau tidak diizinkan")}
        </h1>
        <p className="mt-2 text-zinc-400">
          {t(
            "This /admin route is either not registered in Dynamic Menu Builder or your role does not have permission to view it.",
            "Rute /admin ini belum terdaftar di Pembuat Menu Dinamis atau peran Anda tidak memiliki izin untuk mengaksesnya."
          )}
        </p>
        <div className="mt-5 flex gap-2">
          <Link
            href="/admin"
            className="rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            {t("Back to Executive Ops", "Kembali ke Ringkasan Eksekutif")}
          </Link>
          {hasPermission("admin:rbac:read") && (
            <Link
              href="/admin/menus"
              className="rounded-lg border border-zinc-700 px-4 py-2 text-zinc-200 hover:bg-zinc-800"
            >
              {t("Open Menu Builder", "Buka Menu Builder")}
            </Link>
          )}
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-6 text-xs">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h1 className="text-lg font-semibold text-zinc-100">{matchedMenu.label}</h1>
            <p className="mt-1 font-mono text-[11px] text-emerald-400">
              SDUI Route: {resolveAdminRoute(matchedMenu)} · Key: {matchedMenu.key} · Required:{" "}
              {matchedMenu.required_permission}
            </p>
          </div>
          {matchedMenu.step_up_mfa && (
            <span className="rounded border border-amber-500/40 bg-amber-500/10 px-2.5 py-1 font-mono text-[11px] text-amber-300">
              Step-Up MFA Required
            </span>
          )}
        </div>
        <p className="mt-4 text-zinc-400">
          {t(
            "This custom Server-Driven UI (SDUI) module was dynamically provisioned via /admin/menus and authorized live against your RBAC permission set.",
            "Modul Server-Driven UI (SDUI) kustom ini dibuat secara dinamis melalui /admin/menus dan diverifikasi langsung terhadap izin RBAC Anda."
          )}
        </p>
      </div>
    </div>
  );
}
