"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import {
  adminLogin,
  adminLogout,
  adminStepUpMFA,
  AdminUserProfile,
  DynamicMenuItem,
  fetchAdminNavigation,
} from "@/lib/adminApi";

const ADMIN_TOKEN_STORAGE_KEY = "sendit_admin_session_token";

/**
 * Resolves a backend DynamicMenuItem route into a canonical Next.js App Router path.
 * Backwards-compatible with older persisted "/admin#key" snapshots.
 */
export function resolveAdminRoute(item: Pick<DynamicMenuItem, "key" | "route">): string {
  const raw = (item.route ?? "").trim();
  if (raw.startsWith("/admin#")) {
    const frag = raw.slice("/admin#".length);
    if (!frag || frag === "overview") return "/admin";
    return `/admin/${frag.replace(/_/g, "-")}`;
  }
  if (raw === "/admin" || raw.startsWith("/admin/")) {
    return raw;
  }
  if (!item.key || item.key === "overview") return "/admin";
  return `/admin/${item.key.replace(/_/g, "-")}`;
}

export function permissionMatches(granted: string[], required: string): boolean {
  if (!required) return true;
  if (granted.includes("*") || granted.includes(required)) return true;
  return granted.some((g) => g.endsWith(":*") && required.startsWith(g.slice(0, -1)));
}

interface AdminAuthContextValue {
  token: string;
  user: AdminUserProfile | null;
  permissions: string[];
  navigation: DynamicMenuItem[];
  hydrating: boolean;
  showStepUpModal: boolean;
  login: (email: string, password: string, totpCode: string) => Promise<DynamicMenuItem[]>;
  logout: () => Promise<void>;
  syncNavigation: () => Promise<void>;
  openStepUpModal: () => void;
  closeStepUpModal: () => void;
  verifyStepUp: (totpCode: string) => Promise<void>;
  hasPermission: (required: string) => boolean;
}

const AdminAuthContext = createContext<AdminAuthContextValue | null>(null);

export function AdminAuthProvider({ children }: { children: React.ReactNode }) {
  const [token, setToken] = useState<string>("");
  const [user, setUser] = useState<AdminUserProfile | null>(null);
  const [permissions, setPermissions] = useState<string[]>([]);
  const [navigation, setNavigation] = useState<DynamicMenuItem[]>([]);
  const [hydrating, setHydrating] = useState<boolean>(true);
  const [showStepUpModal, setShowStepUpModal] = useState<boolean>(false);

  const clearSession = useCallback(() => {
    setToken("");
    setUser(null);
    setPermissions([]);
    setNavigation([]);
    try {
      window.sessionStorage.removeItem(ADMIN_TOKEN_STORAGE_KEY);
    } catch {
      // sessionStorage unavailable
    }
  }, []);

  const syncWithToken = useCallback(
    async (activeToken: string) => {
      if (!activeToken) return;
      try {
        const navRes = await fetchAdminNavigation(activeToken);
        setToken(activeToken);
        setUser(navRes.user);
        setPermissions(navRes.permissions ?? []);
        setNavigation(navRes.navigation ?? []);
      } catch {
        clearSession();
      }
    },
    [clearSession]
  );

  // Restore session seamlessly across hard refreshes & deep links (/admin/billing, /admin/domains, etc.)
  useEffect(() => {
    let active = true;
    async function hydrate() {
      let saved = "";
      try {
        saved = window.sessionStorage.getItem(ADMIN_TOKEN_STORAGE_KEY) ?? "";
      } catch {
        saved = "";
      }
      if (saved) {
        await syncWithToken(saved);
      }
      if (active) setHydrating(false);
    }
    void hydrate();
    return () => {
      active = false;
    };
  }, [syncWithToken]);

  const login = useCallback(async (email: string, password: string, totpCode: string) => {
    const res = await adminLogin(email.trim(), password, totpCode.trim());
    setToken(res.token);
    setUser(res.user);
    setPermissions(res.permissions ?? []);
    setNavigation(res.navigation ?? []);
    try {
      window.sessionStorage.setItem(ADMIN_TOKEN_STORAGE_KEY, res.token);
    } catch {
      // ignore storage failure
    }
    return res.navigation ?? [];
  }, []);

  const logout = useCallback(async () => {
    try {
      if (token) {
        await adminLogout(token);
      }
    } catch {
      // Ignore expired remote token on sign out
    } finally {
      clearSession();
    }
  }, [token, clearSession]);

  const syncNavigation = useCallback(async () => {
    if (!token) return;
    await syncWithToken(token);
  }, [token, syncWithToken]);

  const verifyStepUp = useCallback(
    async (totpCode: string) => {
      await adminStepUpMFA(token, totpCode.trim());
      setShowStepUpModal(false);
      await syncWithToken(token);
    },
    [token, syncWithToken]
  );

  const hasPermission = useCallback(
    (required: string) => permissionMatches(permissions, required),
    [permissions]
  );

  const value = useMemo<AdminAuthContextValue>(
    () => ({
      token,
      user,
      permissions,
      navigation,
      hydrating,
      showStepUpModal,
      login,
      logout,
      syncNavigation,
      openStepUpModal: () => setShowStepUpModal(true),
      closeStepUpModal: () => setShowStepUpModal(false),
      verifyStepUp,
      hasPermission,
    }),
    [
      token,
      user,
      permissions,
      navigation,
      hydrating,
      showStepUpModal,
      login,
      logout,
      syncNavigation,
      verifyStepUp,
      hasPermission,
    ]
  );

  return <AdminAuthContext.Provider value={value}>{children}</AdminAuthContext.Provider>;
}

export function useAdminAuth(): AdminAuthContextValue {
  const ctx = useContext(AdminAuthContext);
  if (!ctx) {
    throw new Error("useAdminAuth must be used inside /admin layout");
  }
  return ctx;
}
