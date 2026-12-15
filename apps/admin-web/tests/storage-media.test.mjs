import test from "node:test";
import assert from "node:assert/strict";
import { storageMediaTypeLabelKey } from "../src/lib/storage-media.ts";
import { englishTranslations } from "../src/lib/translations-en.ts";

test("mapeia tipos de mídia para chaves traduzíveis", () => {
  assert.equal(storageMediaTypeLabelKey("hdd"), "Disco rígido (HDD)");
  assert.equal(storageMediaTypeLabelKey("ssd"), "SSD");
  assert.equal(storageMediaTypeLabelKey("nvme"), "SSD NVMe");
  assert.equal(storageMediaTypeLabelKey("emmc"), "eMMC");
  assert.equal(storageMediaTypeLabelKey("other"), "Outro tipo");
  assert.equal(storageMediaTypeLabelKey("unknown"), "Desconhecido");
  assert.equal(storageMediaTypeLabelKey(undefined), "Desconhecido");
  assert.equal(storageMediaTypeLabelKey("exótico"), "Desconhecido");
});

test("todas as chaves de tipo de mídia possuem tradução em inglês", () => {
  for (const mediaType of ["hdd", "ssd", "nvme", "emmc", "other", "unknown"]) {
    const key = storageMediaTypeLabelKey(mediaType);
    assert.ok(englishTranslations[key], `tradução ausente para ${key}`);
  }
});
