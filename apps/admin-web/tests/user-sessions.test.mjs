import test from "node:test";
import assert from "node:assert/strict";
import {
  userSessionCollectionStateLabelKey,
  userSessionDisplayName,
  userSessionStateLabelKey,
  userSessionTypeLabel,
} from "../src/lib/user-sessions.ts";
import { englishTranslations } from "../src/lib/translations-en.ts";

test("formata usuário com domínio Windows e sem domínio", () => {
  assert.equal(userSessionDisplayName({ username: "andre", domain: "EMPRESA" }), "EMPRESA\\andre");
  assert.equal(userSessionDisplayName({ username: "ubuntu", domain: "" }), "ubuntu");
  assert.equal(userSessionDisplayName({ username: " ", domain: "" }), "—");
});

test("mapeia estados de sessão e coleta para chaves traduzíveis", () => {
  assert.equal(userSessionStateLabelKey("active"), "Sessão ativa");
  assert.equal(userSessionStateLabelKey("disconnected"), "Sessão desconectada");
  assert.equal(userSessionStateLabelKey("unexpected"), "Sessão desconhecida");
  assert.equal(userSessionCollectionStateLabelKey("ok"), "Coleta completa");
  assert.equal(userSessionCollectionStateLabelKey("partial"), "Coleta parcial");
  assert.equal(userSessionCollectionStateLabelKey("unsupported"), "Não suportado neste sistema");
  assert.equal(userSessionCollectionStateLabelKey(""), "Coleta indisponível");
});

test("normaliza tipos conhecidos preservando tipos específicos da plataforma", () => {
  assert.equal(userSessionTypeLabel("rdp"), "RDP");
  assert.equal(userSessionTypeLabel("tty"), "TTY");
  assert.equal(userSessionTypeLabel("x11"), "X11");
  assert.equal(userSessionTypeLabel("wayland"), "Wayland");
  assert.equal(userSessionTypeLabel("unknown"), "");
  assert.equal(userSessionTypeLabel(undefined), "");
});

test("possui traduções em inglês para a apresentação de sessões", () => {
  for (const key of [
    "Último usuário",
    "Usuários e sessões",
    "Último usuário conhecido",
    "Sessão ativa",
    "Sessão desconectada",
    "Coleta completa",
    "Coleta parcial",
    "Coleta indisponível",
    "Não suportado neste sistema",
  ]) {
    assert.ok(englishTranslations[key], `tradução ausente: ${key}`);
  }
});
