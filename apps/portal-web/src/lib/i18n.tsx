import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

import { englishTranslations } from "./translations-en";

// Idiomas públicos do site comercial. pt-BR é o idioma juridicamente
// prevalente do contrato e o padrão; "en" traduz a interface pública.
export type PortalLanguage = "pt-BR" | "en";

const storageKey = "anducore-portal-lang";

export function detectPortalLanguage(): PortalLanguage {
  if (typeof window === "undefined") {
    // SSR/prerender: a versão pública padrão é pt-BR.
    return "pt-BR";
  }
  try {
    const saved = window.localStorage.getItem(storageKey);
    if (saved === "pt-BR" || saved === "en") {
      return saved;
    }
  } catch {
    // localStorage indisponível — segue para detecção pelo navegador
  }
  return window.navigator.language.toLowerCase().startsWith("en") ? "en" : "pt-BR";
}

export function translatePortal(language: PortalLanguage, message: string, replacements: Record<string, string | number> = {}) {
  let translated = language === "en" ? englishTranslations[message] ?? message : message;
  for (const [key, value] of Object.entries(replacements)) {
    translated = translated.replaceAll(`{${key}}`, String(value));
  }
  return translated;
}

interface PortalLangContextValue {
  lang: PortalLanguage;
  setLang: (lang: PortalLanguage) => void;
  t: (message: string, replacements?: Record<string, string | number>) => string;
}

export const PortalLangContext = createContext<PortalLangContextValue>({
  lang: "pt-BR",
  setLang: () => undefined,
  t: (message, replacements) => translatePortal("pt-BR", message, replacements),
});

export function PortalLangProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<PortalLanguage>(() => detectPortalLanguage());

  useEffect(() => {
    document.documentElement.lang = lang;
    try {
      window.localStorage.setItem(storageKey, lang);
    } catch {
      // persistência opcional — a sessão mantém a escolha em memória
    }
  }, [lang]);

  const setLang = useCallback((next: PortalLanguage) => setLangState(next), []);
  const t = useCallback(
    (message: string, replacements?: Record<string, string | number>) => translatePortal(lang, message, replacements),
    [lang],
  );
  const value = useMemo(() => ({ lang, setLang, t }), [lang, setLang, t]);

  return <PortalLangContext.Provider value={value}>{children}</PortalLangContext.Provider>;
}

export function usePortalLang() {
  return useContext(PortalLangContext);
}
