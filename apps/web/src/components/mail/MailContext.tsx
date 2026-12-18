"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import { IS_DEV_AUTH_ENABLED } from "@/lib/api";
import { EnrichedMailbox, listMailboxes } from "@/lib/mailboxApi";

const CONSOLE_TOKEN_STORAGE_KEY = "sendit_console_auth_token";
const DEFAULT_DEV_KEY = IS_DEV_AUTH_ENABLED ? "sk_test_dev_sendit_001" : "";

interface MailContextValue {
  apiKey: string;
  setApiKey: (next: string) => void;
  mailboxes: EnrichedMailbox[];
  selectedMailboxId: string;
  setSelectedMailboxId: (id: string) => void;
  selectedMailbox: EnrichedMailbox | null;
  loading: boolean;
  error: string | null;
  refreshMailboxes: () => Promise<void>;
}

const MailContext = createContext<MailContextValue | null>(null);

export function MailProvider({ children }: { children: React.ReactNode }) {
  const [apiKey, setApiKeyState] = useState<string>(DEFAULT_DEV_KEY);
  const [hydrated, setHydrated] = useState(false);
  const [mailboxes, setMailboxes] = useState<EnrichedMailbox[]>([]);
  const [selectedMailboxId, setSelectedMailboxId] = useState<string>("");
  const [loading, setLoading] = useState<boolean>(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    try {
      const saved = window.sessionStorage.getItem(CONSOLE_TOKEN_STORAGE_KEY);
      if (saved && saved.trim()) {
        setApiKeyState(saved.trim());
      }
      const params = new URLSearchParams(window.location.search);
      const qMbx = params.get("mailbox");
      if (qMbx) {
        setSelectedMailboxId(qMbx);
      }
    } catch {
      // ignore storage errors
    } finally {
      setHydrated(true);
    }
  }, []);

  const setApiKey = useCallback((next: string) => {
    setApiKeyState(next);
    try {
      if (next.trim()) {
        window.sessionStorage.setItem(CONSOLE_TOKEN_STORAGE_KEY, next.trim());
      } else {
        window.sessionStorage.removeItem(CONSOLE_TOKEN_STORAGE_KEY);
      }
    } catch {
      // ignore
    }
  }, []);

  const refreshMailboxes = useCallback(async () => {
    if (!apiKey.trim()) {
      setMailboxes([]);
      setLoading(false);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const res = await listMailboxes(apiKey);
      const items = res.items ?? [];
      setMailboxes(items);
      setSelectedMailboxId((prev) => {
        if (prev && items.some((it) => it.mailbox.id === prev)) return prev;
        return items[0]?.mailbox.id ?? "";
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : "Failed to load mailboxes");
    } finally {
      setLoading(false);
    }
  }, [apiKey]);

  useEffect(() => {
    if (hydrated) {
      void refreshMailboxes();
    }
  }, [hydrated, refreshMailboxes]);

  const selectedMailbox = useMemo(
    () => mailboxes.find((m) => m.mailbox.id === selectedMailboxId) ?? mailboxes[0] ?? null,
    [mailboxes, selectedMailboxId]
  );

  const value = useMemo<MailContextValue>(
    () => ({
      apiKey,
      setApiKey,
      mailboxes,
      selectedMailboxId: selectedMailbox?.mailbox.id ?? "",
      setSelectedMailboxId,
      selectedMailbox,
      loading,
      error,
      refreshMailboxes,
    }),
    [apiKey, setApiKey, mailboxes, selectedMailbox, loading, error, refreshMailboxes]
  );

  return <MailContext.Provider value={value}>{children}</MailContext.Provider>;
}

export function useMail(): MailContextValue {
  const ctx = useContext(MailContext);
  if (!ctx) {
    throw new Error("useMail must be used inside /mail layout");
  }
  return ctx;
}
