"use client";

import Link from "next/link";
import React from "react";
import { resolveAdminRoute, useAdminAuth } from "@/components/admin/AdminAuthContext";
import { useI18n } from "@/lib/i18n";

export function AdminPageFrame({
  requiredPermission,
  titleEn,
  titleId,
  children,
}: {
  requiredPermission: string;
  titleEn: string;
  titleId: string;
  children: React.ReactNode;
}) {
  const { hasPermission, navigation } = useAdminAuth();
  const { t } = useI18n();

  if (!hasPermission(requiredPermission)) {
    const firstAllowed = navigation[0] ? resolveAdminRoute(navigation[0]) : "/admin";
    return (
      <div className="mx-auto max-w-xl rounded-2xl border border-rose-500/30 bg-zinc-900/70 p-6 text-xs">
        <div className="font-mono text-xs font-semibold uppercase text-rose-400">
          403 · {t("RBAC Access Denied", "Akses RBAC Ditolak")}
        </div>
        <h2 className="mt-2 text-lg font-semibold text-zinc-100">{t(titleEn, titleId)}</h2>
        <p className="mt-2 text-zinc-400">
          {t(
            `Your current internal staff role does not hold the required permission (${requiredPermission}), or an explicit Deny override is active.`,
            `Peran staf internal Anda saat ini tidak memiliki izin yang diperlukan (${requiredPermission}), atau pembatasan Deny eksplisit sedang aktif.`
          )}
        </p>
        <div className="mt-5">
          <Link
            href={firstAllowed}
            className="inline-block rounded-lg bg-emerald-500 px-4 py-2 font-semibold text-zinc-950 hover:bg-emerald-400"
          >
            {t("Go to Authorized Module", "Buka Modul yang Diizinkan")}
          </Link>
        </div>
      </div>
    );
  }

  return <>{children}</>;
}
