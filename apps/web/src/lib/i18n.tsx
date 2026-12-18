"use client";

import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";

export type Locale = "en" | "id";

interface I18nContextValue {
  lang: Locale;
  setLang: (next: Locale) => void;
  t: (en: string, id: string) => string;
}

const I18nContext = createContext<I18nContextValue>({
  lang: "en",
  setLang: () => {},
  t: (en) => en,
});

const STORAGE_KEY = "sendit_locale";

export function I18nProvider({ children }: { children: React.ReactNode }) {
  const [lang, setLangState] = useState<Locale>("en");

  useEffect(() => {
    try {
      const saved = window.localStorage.getItem(STORAGE_KEY);
      if (saved === "id" || saved === "en") {
        setLangState(saved);
        document.documentElement.lang = saved;
      }
    } catch {
      // localStorage unavailable
    }
  }, []);

  const setLang = useCallback((next: Locale) => {
    setLangState(next);
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
      document.documentElement.lang = next;
    } catch {
      // ignore storage errors
    }
  }, []);

  const t = useCallback((en: string, id: string) => (lang === "id" ? id : en), [lang]);

  const value = useMemo(() => ({ lang, setLang, t }), [lang, setLang, t]);

  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>;
}

export function useI18n(): I18nContextValue {
  return useContext(I18nContext);
}

export function LanguageSwitcher({ compact = false }: { compact?: boolean }) {
  const { lang, setLang } = useI18n();
  return (
    <div
      role="group"
      aria-label="Language selector"
      className="inline-flex items-center rounded-lg border border-zinc-800 bg-zinc-950 p-0.5 font-mono text-[11px]"
    >
      <button
        type="button"
        onClick={() => setLang("en")}
        className={`rounded-md px-2 py-1 transition ${
          lang === "en"
            ? "bg-emerald-500/20 font-semibold text-emerald-300"
            : "text-zinc-400 hover:text-zinc-200"
        }`}
      >
        {compact ? "EN" : "EN"}
      </button>
      <button
        type="button"
        onClick={() => setLang("id")}
        className={`rounded-md px-2 py-1 transition ${
          lang === "id"
            ? "bg-emerald-500/20 font-semibold text-emerald-300"
            : "text-zinc-400 hover:text-zinc-200"
        }`}
      >
        {compact ? "ID" : "ID"}
      </button>
    </div>
  );
}
