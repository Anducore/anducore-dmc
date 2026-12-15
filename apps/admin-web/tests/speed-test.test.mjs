import test from "node:test";
import assert from "node:assert/strict";
import { englishTranslations } from "../src/lib/translations-en.ts";

test("possui traduções em inglês para o teste de velocidade dispositivo–servidor", () => {
  for (const key of [
    "Teste de velocidade dispositivo–servidor",
    "Medição sob demanda do canal autenticado entre este agente e o servidor DMC, sem usar internet externa.",
    "Iniciar teste",
    "Cancelar teste",
    "Medindo download",
    "Medindo upload",
    "Latência estimada",
    "Download servidor → dispositivo",
    "Upload dispositivo → servidor",
    "Duração por direção",
    "Limite por direção",
    "O teste de velocidade está disponível apenas para agentes Windows e Linux.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
