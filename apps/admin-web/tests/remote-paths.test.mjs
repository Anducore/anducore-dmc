import test from "node:test";
import assert from "node:assert/strict";
import {
  fileNameOfPath,
  isSameOrDescendantRemotePath,
  joinRemotePath,
  normalizeRemotePath,
  osTypeForRemotePath,
  remoteParentPath,
  remotePathChain,
  resolveRemotePath,
  sameRemotePath,
} from "../src/lib/remote-paths.ts";

test("monta caminhos Linux respeitando raiz e separador", () => {
  assert.equal(joinRemotePath("/", "etc", "linux"), "/etc");
  assert.equal(joinRemotePath("/etc", "nginx", "linux"), "/etc/nginx");
  assert.equal(resolveRemotePath("nginx", "/etc", "linux"), "/etc/nginx");
  assert.equal(resolveRemotePath("/var/log", "/etc", "linux"), "/var/log");
});

test("monta caminhos Windows respeitando raiz e separador", () => {
  assert.equal(joinRemotePath("C:\\", "Users", "windows"), "C:\\Users");
  assert.equal(joinRemotePath("C:\\Users", "andre", "windows"), "C:\\Users\\andre");
  assert.equal(resolveRemotePath("Documentos", "C:\\Users\\andre", "windows"), "C:\\Users\\andre\\Documentos");
  assert.equal(resolveRemotePath("D:\\Arquivos", "C:\\Users", "windows"), "D:\\Arquivos");
});

test("calcula pasta pai em Linux", () => {
  assert.equal(remoteParentPath("/etc/nginx", "linux"), "/etc");
  assert.equal(remoteParentPath("/etc", "linux"), "/");
  assert.equal(remoteParentPath("/", "linux"), undefined);
});

test("calcula pasta pai em Windows sem quebrar raiz de unidade", () => {
  assert.equal(remoteParentPath("C:\\Users\\andre", "windows"), "C:\\Users");
  assert.equal(remoteParentPath("C:\\Users", "windows"), "C:\\");
  assert.equal(remoteParentPath("C:\\", "windows"), undefined);
  assert.equal(remoteParentPath("C:/Users/andre", "windows"), "C:\\Users");
});

test("normaliza comparações Windows e preserva sensibilidade Linux", () => {
  assert.equal(normalizeRemotePath("C:/Users/./andre", "windows"), "c:\\users\\andre");
  assert.equal(normalizeRemotePath("C:\\Users\\..\\Temp", "windows"), "c:\\temp");
  assert.equal(sameRemotePath("C:\\Users", "c:/users", "windows"), true);
  assert.equal(sameRemotePath("/A", "/a", "linux"), false);
});

test("identifica descendência apenas em fronteira de diretório", () => {
  assert.equal(isSameOrDescendantRemotePath("/tmp/pasta/arquivo", "/tmp/pasta", "linux"), true);
  assert.equal(isSameOrDescendantRemotePath("/tmp/pasta", "/tmp/pasta", "linux"), true);
  assert.equal(isSameOrDescendantRemotePath("/tmp/pasta-extra", "/tmp/pasta", "linux"), false);
});

test("gera cadeia hierárquica de pastas Linux e Windows", () => {
  assert.deepEqual(remotePathChain("/etc/nginx", "linux"), ["/", "/etc", "/etc/nginx"]);
  assert.deepEqual(remotePathChain("C:\\Users\\andre", "windows"), ["C:\\", "C:\\Users", "C:\\Users\\andre"]);
});

test("infere tipo de caminho e nome final", () => {
  assert.equal(osTypeForRemotePath("/etc"), "linux");
  assert.equal(osTypeForRemotePath("C:\\Users"), "windows");
  assert.equal(fileNameOfPath("C:\\Users\\andre\\arquivo.txt"), "arquivo.txt");
  assert.equal(fileNameOfPath("/var/log/syslog"), "syslog");
});
