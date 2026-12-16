import test from "node:test";
import assert from "node:assert/strict";
import { englishTranslations } from "../src/lib/translations-en.ts";

test("possui traduções em inglês para a consulta remota de logs", () => {
  for (const key of [
    "Logs do sistema",
    "Consulta sob demanda de eventos do Windows ou journald do Linux. O conteúdo não é persistido no banco e expira poucos minutos após a consulta.",
    "Logs podem conter dados sensíveis. Este recurso é restrito a administradores e cada acesso é registrado em auditoria sem armazenar o conteúdo das mensagens.",
    "Consultar logs",
    "Período",
    "Canais",
    "Severidades",
    "Fonte contém",
    "Texto contém",
    "Resultado truncado",
    "Nenhum evento corresponde aos filtros no período examinado.",
    "Requer agente 0.2.18 ou superior. Atualize o agente para consultar logs remotamente.",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
