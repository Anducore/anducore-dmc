import { useEffect, useState } from "react";

export type ThemePreference = "light" | "dark" | "system";
export type ResolvedTheme = "light" | "dark";

const storageKey = "anducore.portal.theme";
const themeChangeEvent = "anducore.portal.theme-change";

function readPreference(): ThemePreference {
  const value = typeof window !== "undefined" ? window.localStorage.getItem(storageKey) : null;
  return value === "light" || value === "dark" || value === "system" ? value : "system";
}

export function useInterfaceTheme() {
  const [preference, setPreferenceState] = useState<ThemePreference>(readPreference);
  const [systemTheme, setSystemTheme] = useState<ResolvedTheme>(() => (typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark"));

  useEffect(() => {
    const syncPreference = () => setPreferenceState(readPreference());
    window.addEventListener(themeChangeEvent, syncPreference);
    window.addEventListener("storage", syncPreference);
    return () => {
      window.removeEventListener(themeChangeEvent, syncPreference);
      window.removeEventListener("storage", syncPreference);
    };
  }, []);

  useEffect(() => {
    const media = window.matchMedia("(prefers-color-scheme: light)");
    const update = () => setSystemTheme(media.matches ? "light" : "dark");
    update();
    media.addEventListener("change", update);
    return () => media.removeEventListener("change", update);
  }, []);

  function setPreference(next: ThemePreference) {
    window.localStorage.setItem(storageKey, next);
    setPreferenceState(next);
    window.dispatchEvent(new Event(themeChangeEvent));
  }

  return {
    preference,
    setPreference,
    resolvedTheme: preference === "system" ? systemTheme : preference,
  };
}
