import test from "node:test";
import assert from "node:assert/strict";

import { englishTranslations } from "../src/lib/translations-en.ts";

test("possui traduções em inglês para política de consentimento por dispositivo", () => {
  for (const key of [
    "Consentimento local",
    "Política de consentimento por dispositivo",
    "Política de consentimento local do dispositivo",
    "Política global do servidor",
    "Vigente neste dispositivo",
    "Política deste dispositivo",
    "Herdar a política global do servidor",
    "Tempo limite do consentimento deste dispositivo",
    "Remover exceção e herdar global",
    "Salvar política do dispositivo",
    "Voltar a herdar a política global",
    "Exceção removida. O dispositivo voltou a herdar a política global do servidor.",
    "Política de consentimento do dispositivo atualizada.",
    "Carregando política de consentimento...",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
