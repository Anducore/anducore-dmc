import { createContext, useContext } from "react";
import { defaultUserInterfacePreferences, translate, type UserInterfacePreferences } from "./i18n";

interface PreferencesContextValue {
  preferences: UserInterfacePreferences;
  setPreferences: (preferences: UserInterfacePreferences) => void;
  t: (message: string, replacements?: Record<string, string | number>) => string;
}

export const PreferencesContext = createContext<PreferencesContextValue>({
  preferences: defaultUserInterfacePreferences,
  setPreferences: () => undefined,
  t: (message, replacements) => translate(defaultUserInterfacePreferences.language, message, replacements),
});

export function usePreferences() {
  return useContext(PreferencesContext);
}
