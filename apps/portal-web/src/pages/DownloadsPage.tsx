import { useCallback, useEffect, useState } from "react";
import { Alert, Badge, Button, Card, LoadingBlock, Panel } from "../components/ui";
import { api, errorMessage } from "../lib/api";
import { usePortalLang } from "../lib/i18n";
import type { DownloadArtifact, DownloadArtifactListResponse } from "../types";

function formatBytes(value: number) {
  if (!Number.isFinite(value) || value <= 0) {
    return "—";
  }
  const units = ["B", "KiB", "MiB", "GiB"];
  let size = value;
  let unit = 0;
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024;
    unit += 1;
  }
  return `${size.toFixed(size >= 10 || unit === 0 ? 0 : 1)} ${units[unit]}`;
}

function formatDate(value?: string) {
  if (!value) {
    return "—";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return "—";
  }
  const lang = document.documentElement.lang === "en" ? "en-US" : "pt-BR";
  return new Intl.DateTimeFormat(lang, { dateStyle: "short", timeStyle: "short" }).format(date);
}

function compareVersionsDescending(left: string, right: string) {
  const a = left.split(".").map((part) => Number.parseInt(part, 10) || 0);
  const b = right.split(".").map((part) => Number.parseInt(part, 10) || 0);
  for (let index = 0; index < Math.max(a.length, b.length); index += 1) {
    const difference = (b[index] ?? 0) - (a[index] ?? 0);
    if (difference !== 0) {
      return difference;
    }
  }
  return 0;
}

function productOrder(product: string) {
  switch (product) {
    case "server":
      return 0;
    case "agent":
      return 1;
    default:
      return 2;
  }
}

async function copyText(value: string) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value);
    return;
  }
  const element = document.createElement("textarea");
  element.value = value;
  element.setAttribute("readonly", "");
  element.style.position = "fixed";
  element.style.opacity = "0";
  document.body.appendChild(element);
  element.select();
  try {
    document.execCommand("copy");
  } finally {
    element.remove();
  }
}

function artifactDownloadURL(artifact: DownloadArtifact) {
  return `/api/v1/downloads/${encodeURIComponent(artifact.id)}/file`;
}

function osLabel(os: string) {
  switch (os) {
    case "windows":
      return "Windows";
    case "linux":
      return "Linux";
    default:
      return os;
  }
}

function ArtifactCard({ artifact, copied, onCopyHash, onCopyCommand }: { artifact: DownloadArtifact; copied: string; onCopyHash: (artifact: DownloadArtifact) => void; onCopyCommand: (artifact: DownloadArtifact) => void }) {
  const { t } = usePortalLang();
  const primary = artifact.product === "server";
  return (
    <Card className="flex h-full flex-col p-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <div className="text-xs font-semibold uppercase tracking-[0.16em] text-slate-500">{osLabel(artifact.os)} {artifact.arch}</div>
          <h3 className="mt-2 text-lg font-semibold text-slate-100">{artifact.name}</h3>
        </div>
        <div className="flex flex-wrap justify-end gap-2">
          <Badge tone={artifact.channel === "stable" ? "success" : "info"}>{artifact.channel}</Badge>
          <Badge tone={primary ? "info" : "neutral"}>v{artifact.version}</Badge>
        </div>
      </div>
      <p className="mt-3 text-sm leading-6 text-slate-400">{artifact.description}</p>

      <dl className="mt-5 grid gap-3 rounded-xl border border-slate-800 bg-slate-950/45 p-4 text-sm sm:grid-cols-2">
        <div>
          <dt className="text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Arquivo")}</dt>
          <dd className="mt-1 break-all font-medium text-slate-200">{artifact.file_name}</dd>
        </div>
        <div>
          <dt className="text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Tamanho")}</dt>
          <dd className="mt-1 text-slate-200">{formatBytes(artifact.size_bytes)}</dd>
        </div>
        <div>
          <dt className="text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Publicado em")}</dt>
          <dd className="mt-1 text-slate-200">{formatDate(artifact.released_at)}</dd>
        </div>
        <div>
          <dt className="text-xs font-semibold uppercase tracking-[0.14em] text-slate-500">{t("Tipo")}</dt>
          <dd className="mt-1 text-slate-200">{artifact.content_type}</dd>
        </div>
      </dl>

      <div className="mt-4 rounded-xl border border-cyan-500/20 bg-cyan-500/8 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="text-xs font-semibold uppercase tracking-[0.14em] text-cyan-300">SHA-256</div>
          <button className="text-xs font-semibold text-cyan-300 transition hover:text-cyan-200" type="button" onClick={() => onCopyHash(artifact)}>
            {copied === `hash:${artifact.id}` ? t("Copiado") : t("Copiar hash")}
          </button>
        </div>
        <code className="mt-2 block break-all font-mono text-xs leading-5 text-cyan-100">{artifact.sha256}</code>
      </div>

      <div className="mt-auto pt-5">
        <div className="flex flex-wrap gap-2">
          <a className="inline-flex items-center justify-center gap-2 rounded-lg bg-cyan-400 px-4 py-2.5 text-sm font-semibold text-slate-950 shadow-lg shadow-cyan-950/30 transition hover:bg-cyan-300 focus:outline-none focus:ring-4 focus:ring-cyan-300/20" href={artifactDownloadURL(artifact)}>
            {t("Baixar instalador")}
          </a>
          <Button variant="secondary" type="button" onClick={() => onCopyCommand(artifact)}>
            {copied === `command:${artifact.id}` ? t("Comando copiado") : t("Copiar verificação")}
          </Button>
        </div>
        <p className="mt-3 text-xs leading-5 text-slate-500">
          {artifact.os === "linux"
            ? t("Após baixar, compare o hash antes de instalar o pacote DEB com dpkg/apt. Copie o arquivo para um disco local do sistema Linux de destino.")
            : t("Após baixar, compare o hash antes de executar o instalador. Em compartilhamentos ou unidades mapeadas, copie o MSI para um disco local antes da instalação.")}
        </p>
      </div>
    </Card>
  );
}

export default function DownloadsPage() {
  const { t } = usePortalLang();
  const [artifacts, setArtifacts] = useState<DownloadArtifact[]>([]);
  const [generatedAt, setGeneratedAt] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [copied, setCopied] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<DownloadArtifactListResponse>("/downloads");
      const sorted = [...(response.artifacts ?? [])].sort((left, right) => {
        const productDifference = productOrder(left.product) - productOrder(right.product);
        if (productDifference !== 0) {
          return productDifference;
        }
        return compareVersionsDescending(left.version, right.version);
      });
      setArtifacts(sorted);
      setGeneratedAt(response.generated_at ?? "");
    } catch (cause) {
      setError(errorMessage(cause, t("Não foi possível carregar o catálogo de downloads.")));
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  async function copyValue(key: string, value: string) {
    try {
      await copyText(value);
      setCopied(key);
      window.setTimeout(() => setCopied((current) => current === key ? "" : current), 2200);
    } catch {
      setError(t("Não foi possível copiar para a área de transferência."));
    }
  }

  function copyHash(artifact: DownloadArtifact) {
    void copyValue(`hash:${artifact.id}`, artifact.sha256);
  }

  function copyVerificationCommand(artifact: DownloadArtifact) {
    const command = artifact.os === "linux"
      ? `sha256sum './${artifact.file_name}'`
      : `(Get-FileHash '.\\${artifact.file_name}' -Algorithm SHA256).Hash.ToLowerInvariant()`;
    void copyValue(`command:${artifact.id}`, `${command}\n# ${t("esperado:")} ${artifact.sha256}`);
  }

  return (
    <div className="space-y-6">
      <Alert variant="info">
        <div className="font-semibold">{t("Distribuição autenticada do produto")}</div>
        <div className="mt-1">{t("Os artefatos listados aqui são publicados pelo canal operacional da Anducore e exigem sessão com MFA. Verifique o SHA-256 antes da instalação e use a central de ajuda para o procedimento de implantação.")}</div>
      </Alert>

      {error ? <Alert variant="error">{error}</Alert> : null}
      {loading ? <LoadingBlock message={t("Carregando catálogo de downloads...")} /> : null}

      {!loading && !error && artifacts.length === 0 ? (
        <Alert variant="warning">
          <div className="font-semibold">{t("Nenhum artefato publicado")}</div>
          <div className="mt-1">{t("O catálogo está íntegro, mas ainda não há instaladores disponibilizados para esta implantação do portal. A publicação operacional precisa ser executada antes do download.")}</div>
        </Alert>
      ) : null}

      {!loading && artifacts.length > 0 ? (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="text-sm text-slate-400">
              {t("{count} artefato(s) publicado(s)", { count: artifacts.length })}{generatedAt ? ` · ${t("catálogo gerado em {date}", { date: formatDate(generatedAt) })}` : ""}
            </div>
            <Button variant="secondary" size="sm" type="button" onClick={() => void load()}>{t("Atualizar catálogo")}</Button>
          </div>
          <div className="grid gap-5 xl:grid-cols-2">
            {artifacts.map((artifact) => (
              <ArtifactCard key={artifact.id} artifact={artifact} copied={copied} onCopyHash={copyHash} onCopyCommand={copyVerificationCommand} />
            ))}
          </div>
        </>
      ) : null}

      <Panel title={t("Verificação e instalação segura")} description={t("Procedimento recomendado antes de executar qualquer artefato baixado.")}>
        <div className="grid gap-4 md:grid-cols-3">
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">{t("1. Verifique a integridade")}</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">{t("No Windows, execute {cmd1}; no Linux, execute {cmd2}. Compare o resultado com o SHA-256 exibido no cartão do artefato.", { cmd1: "Get-FileHash", cmd2: "sha256sum" })}</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">{t("2. Instale localmente")}</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">{t("Copie o MSI ou DEB para um disco local do servidor ou estação antes de executar. Não instale diretamente de unidade mapeada, compartilhamento de rede ou diretório temporário compartilhado.")}</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">{t("3. Ative a instalação")}</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">{t("Após instalar o servidor, gere um código em")} <a className="font-semibold text-cyan-300 hover:text-cyan-200" href="#/conta/codigos">{t("Códigos de ativação")}</a> {t("e use-o na página Licenciamento do console DMC. Consulte a")} <a className="font-semibold text-cyan-300 hover:text-cyan-200" href="#/ajuda">{t("central de ajuda")}</a>.</p>
          </div>
        </div>
      </Panel>

      <Panel title={t("Compatibilidade e canais")} description={t("Orientações iniciais para escolha dos artefatos.")}>
        <div className="grid gap-4 lg:grid-cols-2">
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-slate-100">{t("Servidor antes dos agentes")}</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">{t("Instale ou atualize primeiro o servidor DMC. O pacote do servidor já carrega os artefatos de atualização compatíveis dos agentes Windows e Linux para a mesma versão.")}</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-slate-100">{t("Canais adicionais em evolução")}</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">{t("A estrutura já admite canal, sistema operacional, arquitetura e múltiplas versões. O catálogo pode listar MSIs Windows e pacotes DEB Linux conforme cada versão for publicada; histórico ampliado e canais beta/stable separados continuam em evolução.")}</p>
          </div>
        </div>
      </Panel>
    </div>
  );
}
