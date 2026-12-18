"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import {
  API_BASE,
  fetchHealth,
  fetchLogs,
  HealthResponse,
  IS_DEV_AUTH_ENABLED,
  MessageLogItem,
} from "@/lib/api";
import { CustomerUserProfile, fetchCustomerMe, userLogout } from "@/lib/customerPortalApi";

const CONSOLE_TOKEN_STORAGE_KEY = "sendit_console_auth_token";
const DEFAULT_DEV_KEY = IS_DEV_AUTH_ENABLED ? "sk_test_dev_sendit_001" : "";

export interface StatusIncidentBanner {
  id: string;
  title: string;
  message: string;
  severity: string;
}

interface ConsoleContextValue {
  apiKey: string;
  currentUser: CustomerUserProfile | null;
  hydrating: boolean;
  health: HealthResponse | null;
  healthErr: string | null;
  logs: MessageLogItem[];
  trustTier: string;
  trustScore: number | null;
  statusBanners: StatusIncidentBanner[];
  setApiKey: (nextKey: string) => void;
  setCustomerSession: (token: string, user: CustomerUserProfile | null) => void;
  logoutCustomer: () => Promise<void>;
  refreshStatus: () => Promise<void>;
}

const ConsoleContext = createContext<ConsoleContextValue | null>(null);

export function ConsoleProvider({ children }: { children: React.ReactNode }) {
  const [apiKey, setApiKeyState] = useState<string>(DEFAULT_DEV_KEY);
  const [currentUser, setCurrentUser] = useState<CustomerUserProfile | null>(null);
  const [hydrating, setHydrating] = useState<boolean>(true);
  const [health, setHealth] = useState<HealthResponse | null>(null);
  const [healthErr, setHealthErr] = useState<string | null>(null);
  const [logs, setLogs] = useState<MessageLogItem[]>([]);
  const [trustTier, setTrustTier] = useState<string>("T2");
  const [trustScore, setTrustScore] = useState<number | null>(null);
  const [statusBanners, setStatusBanners] = useState<StatusIncidentBanner[]>([]);

  const persistToken = useCallback((value: string) => {
    try {
      if (value.trim()) {
        window.sessionStorage.setItem(CONSOLE_TOKEN_STORAGE_KEY, value.trim());
      } else {
        window.sessionStorage.removeItem(CONSOLE_TOKEN_STORAGE_KEY);
      }
    } catch {
      // sessionStorage unavailable
    }
  }, []);

  const setApiKey = useCallback(
    (nextKey: string) => {
      setApiKeyState(nextKey);
      if (!nextKey.startsWith("usrsess_")) {
        setCurrentUser(null);
      }
      persistToken(nextKey);
    },
    [persistToken]
  );

  const setCustomerSession = useCallback(
    (token: string, user: CustomerUserProfile | null) => {
      setApiKeyState(token);
      setCurrentUser(user);
      persistToken(token);
    },
    [persistToken]
  );

  const logoutCustomer = useCallback(async () => {
    try {
      if (apiKey.startsWith("usrsess_")) {
        await userLogout(apiKey);
      }
    } catch {
      // Clear local session regardless of remote expiry
    } finally {
      setCurrentUser(null);
      setApiKeyState(DEFAULT_DEV_KEY);
      persistToken(DEFAULT_DEV_KEY);
    }
  }, [apiKey, persistToken]);

  // Restore stored API key or customer session seamlessly across hard refreshes & deep links
  useEffect(() => {
    let active = true;
    async function hydrate() {
      let saved = "";
      try {
        saved = window.sessionStorage.getItem(CONSOLE_TOKEN_STORAGE_KEY) ?? "";
      } catch {
        saved = "";
      }
      if (saved) {
        if (saved.startsWith("usrsess_")) {
          try {
            const me = await fetchCustomerMe(saved);
            if (active) {
              setApiKeyState(saved);
              setCurrentUser(me.user);
            }
          } catch {
            // Session expired or backend restarted -> revert cleanly
            if (active) {
              setCurrentUser(null);
              setApiKeyState(DEFAULT_DEV_KEY);
              persistToken(DEFAULT_DEV_KEY);
            }
          }
        } else if (active) {
          setApiKeyState(saved);
        }
      }
      if (active) setHydrating(false);
    }
    void hydrate();
    return () => {
      active = false;
    };
  }, [persistToken]);

  const refreshStatus = useCallback(async () => {
    try {
      const h = await fetchHealth();
      setHealth(h);
      setHealthErr(null);
    } catch (e) {
      setHealth(null);
      setHealthErr(e instanceof Error ? e.message : "offline");
    }

    if (apiKey.trim()) {
      try {
        const logResp = await fetchLogs(apiKey);
        setLogs(logResp.items ?? []);
        setTrustTier(logResp.trust_tier ?? "T2");
        setTrustScore(logResp.trust_score ?? null);
      } catch {
        // API unreachable or unauthenticated
      }
    }

    try {
      const stRes = await fetch(`${API_BASE}/v1/status`, { cache: "no-store" });
      if (stRes.ok) {
        const stData = (await stRes.json()) as {
          active_incidents?: StatusIncidentBanner[];
        };
        setStatusBanners(stData.active_incidents ?? []);
      }
    } catch {
      // Status unreachable
    }
  }, [apiKey]);

  useEffect(() => {
    if (!hydrating) {
      void refreshStatus();
    }
  }, [hydrating, refreshStatus]);

  const value = useMemo<ConsoleContextValue>(
    () => ({
      apiKey,
      currentUser,
      hydrating,
      health,
      healthErr,
      logs,
      trustTier,
      trustScore,
      statusBanners,
      setApiKey,
      setCustomerSession,
      logoutCustomer,
      refreshStatus,
    }),
    [
      apiKey,
      currentUser,
      hydrating,
      health,
      healthErr,
      logs,
      trustTier,
      trustScore,
      statusBanners,
      setApiKey,
      setCustomerSession,
      logoutCustomer,
      refreshStatus,
    ]
  );

  return <ConsoleContext.Provider value={value}>{children}</ConsoleContext.Provider>;
}

export function useConsole(): ConsoleContextValue {
  const ctx = useContext(ConsoleContext);
  if (!ctx) {
    throw new Error("useConsole must be used inside the customer console layout");
  }
  return ctx;
}
