import test from "node:test";
import assert from "node:assert/strict";
import { englishTranslations } from "../src/lib/translations-en.ts";

test("possui traduções em inglês para o inventário ampliado de hardware", () => {
  for (const key of [
    "Inventário de hardware",
    "Componentes internos e externos reportados pelo agente; atributos não expostos pelo hardware ou sistema operacional não são simulados.",
    "Filtrar hardware...",
    "Fontes indisponíveis ou incompletas ({count})",
    "Detalhes técnicos ({count})",
    "Mostrar todos os {count} componentes",
    "Placa-mãe",
    "Módulos de memória",
    "NPUs e aceleradores",
    "Dispositivos de armazenamento",
    "Adaptadores de rede",
    "Dispositivos USB",
    "Dispositivos de entrada",
    "Leitores de smart card",
    "Unidades ópticas",
    "Sensores",
    "TPM e segurança",
    "Outro hardware",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
