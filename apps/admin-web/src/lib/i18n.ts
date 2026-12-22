import { englishTranslations } from "./translations-en";

export type InterfaceLanguage = "pt-BR" | "en";
export type InterfaceTheme = "dark" | "light" | "system";

export interface UserInterfacePreferences {
  language: InterfaceLanguage;
  theme: InterfaceTheme;
  open_devices_in_new_tab?: boolean;
  // Atalhos do painel de acesso rápido da visão geral. Ausente/indefinido
  // significa o padrão (os quatro atalhos originais); uma lista vazia significa
  // que o usuário optou explicitamente por não exibir nenhum.
  dashboard_shortcuts?: string[];
}

export const defaultUserInterfacePreferences: UserInterfacePreferences = {
  language: "pt-BR",
  theme: "dark",
  open_devices_in_new_tab: true,
};

export function translate(language: InterfaceLanguage, message: string, replacements: Record<string, string | number> = {}) {
  let translated = language === "en" ? englishTranslations[message] ?? message : message;
  for (const [key, value] of Object.entries(replacements)) {
    translated = translated.replaceAll(`{${key}}`, String(value));
  }
  return translated;
}

export function translateDocumentLanguage(message: string, replacements: Record<string, string | number> = {}) {
  const language = document.documentElement.lang === "en" ? "en" : "pt-BR";
  return translate(language, message, replacements);
}
