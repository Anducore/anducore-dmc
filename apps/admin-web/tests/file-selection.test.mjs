import test from "node:test";
import assert from "node:assert/strict";
import { applyFileSelectionClick, emptyFileSelection } from "../src/lib/file-selection.ts";

const files = ["a.txt", "b.txt", "c.txt", "d.txt"];

test("clique simples seleciona somente o arquivo clicado e define âncora", () => {
  const result = applyFileSelectionClick(files, emptyFileSelection, "b.txt");
  assert.deepEqual(result, { paths: ["b.txt"], anchorPath: "b.txt", activePath: "b.txt" });
});

test("Ctrl alterna arquivos individuais preservando a ordem visual", () => {
  let selection = applyFileSelectionClick(files, emptyFileSelection, "c.txt");
  selection = applyFileSelectionClick(files, selection, "a.txt", { ctrlKey: true });
  assert.deepEqual(selection.paths, ["a.txt", "c.txt"]);
  assert.equal(selection.activePath, "a.txt");
  selection = applyFileSelectionClick(files, selection, "c.txt", { ctrlKey: true });
  assert.deepEqual(selection.paths, ["a.txt"]);
  assert.equal(selection.activePath, "a.txt");
});

test("Ctrl no último arquivo selecionado limpa a seleção mantendo a âncora", () => {
  const selected = applyFileSelectionClick(files, emptyFileSelection, "b.txt");
  const result = applyFileSelectionClick(files, selected, "b.txt", { ctrlKey: true });
  assert.deepEqual(result, { paths: [], anchorPath: "b.txt", activePath: undefined });
});

test("Shift seleciona intervalo em qualquer direção a partir da âncora", () => {
  let selection = applyFileSelectionClick(files, emptyFileSelection, "b.txt");
  selection = applyFileSelectionClick(files, selection, "d.txt", { shiftKey: true });
  assert.deepEqual(selection.paths, ["b.txt", "c.txt", "d.txt"]);
  assert.equal(selection.anchorPath, "b.txt");
  assert.equal(selection.activePath, "d.txt");
  selection = applyFileSelectionClick(files, selection, "a.txt", { shiftKey: true });
  assert.deepEqual(selection.paths, ["a.txt", "b.txt"]);
});

test("Ctrl+Shift amplia seleção existente com o intervalo", () => {
  let selection = applyFileSelectionClick(files, emptyFileSelection, "a.txt");
  selection = applyFileSelectionClick(files, selection, "c.txt", { ctrlKey: true });
  selection = applyFileSelectionClick(files, selection, "d.txt", { ctrlKey: true, shiftKey: true });
  assert.deepEqual(selection.paths, ["a.txt", "c.txt", "d.txt"]);
});
