import { useEffect, useState, type FormEvent } from "react";
import { api, downloadWindowsInstallerCMD, saveBlobDownload } from "../lib/api";
import { formatBytes } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { AgentUpdateInfo, CurrentAgentUpdateResponse } from "../types";
import { Alert, Button, Panel, TextField } from "./ui";

function packageLabel(update: AgentUpdateInfo) {
  if (update.os_type === "windows") {
    if (update.arch.endsWith("-legacy")) {
      return `Windows ${update.arch.replace(/-legacy$/, "")} legado (MSI)`;
    }
    return `Windows ${update.arch} (MSI)`;
  }
  return `Linux ${update.arch} (DEB)`;
}

export default function AgentDownloadsPanel() {
  const { t } = usePreferences();
  const [updates, setUpdates] = useState<AgentUpdateInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [serverUrl, setServerUrl] = useState(() => window.location.origin);
  const [allowInsecure, setAllowInsecure] = useState(() => window.location.protocol === "http:");
  const [expiresInMinutes, setExpiresInMinutes] = useState("60");
  const [maxUses, setMaxUses] = useState("1");
  const [generating, setGenerating] = useState(false);

  useEffect(() => {
    let cancelled = false;
    api<CurrentAgentUpdateResponse>("/agent-updates/current")
      .then((response) => {
        if (!cancelled) {
          setUpdates(response.updates ?? (response.update ? [response.update] : []));
        }
      })
      .catch((cause) => {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar os pacotes de agentes."));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, [t]);

  const windowsUpdate = updates.find((update) => update.os_type === "windows" && update.arch === "x64");

  async function generateWindowsCMD(event: FormEvent) {
    event.preventDefault();
    setError("");
    setNotice("");
    const expires = Number.parseInt(expiresInMinutes, 10);
    const uses = Number.parseInt(maxUses, 10);
    if (!Number.isFinite(expires) || expires < 5 || expires > 10080 || !Number.isFinite(uses) || uses < 1 || uses > 10000) {
      setError(t("Informe uma validade entre 5 e 10080 minutos e um número de usos entre 1 e 10000."));
      return;
    }
    setGenerating(true);
    try {
      const download = await downloadWindowsInstallerCMD({
        server_url: serverUrl.trim(),
        allow_insecure_http: allowInsecure,
        expires_in_minutes: expires,
        max_uses: uses,
        label: t("CMD de instalação Windows"),
      });
      saveBlobDownload(download.blob, download.filename);
      setNotice(t("CMD gerado e baixado. Ele contém um código de ativação; distribua apenas por canal autorizado e não o armazene em repositório."));
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível gerar o CMD de instalação."));
    } finally {
      setGenerating(false);
    }
  }

  return (
    <Panel title={t("Downloads locais de agentes")} description={t("Baixe pacotes assinados já publicados neste servidor ou gere um CMD Windows pré-configurado com código de ativação de uso controlado.")} collapsible defaultCollapsed>
      {loading ? <Alert variant="info">{t("Carregando pacotes de agentes...")}</Alert> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant="success">{notice}</Alert></div> : null}
      {!loading && updates.length === 0 ? <Alert variant="info">{t("Nenhum pacote de agente está disponível neste servidor.")}</Alert> : null}

      {updates.length > 0 ? (
        <div className="grid gap-3 lg:grid-cols-3">
          {updates.map((update) => (
            <article key={`${update.os_type}-${update.arch}`} className="rounded-md border border-slate-800 bg-slate-950/50 p-4">
              <div className="flex items-start justify-between gap-3">
                <div>
                  <h3 className="text-sm font-medium text-slate-100">{packageLabel(update)}</h3>
                  <p className="mt-1 text-xs text-slate-400">{t("Versão {version} • {size}", { version: update.version, size: formatBytes(update.size_bytes) })}</p>
                </div>
                <Button size="sm" variant="secondary" onClick={() => { window.location.href = `/api/v1/agent-downloads/${update.os_type}/${update.arch}`; }}>
                  {t("Baixar")}
                </Button>
              </div>
              <p className="mt-3 break-all font-mono text-[11px] text-slate-500">SHA-256: {update.sha256}</p>
            </article>
          ))}
        </div>
      ) : null}

      <form className="mt-5 border-t border-slate-800 pt-5" onSubmit={generateWindowsCMD}>
        <h3 className="text-sm font-medium text-slate-100">{t("CMD pré-configurado para Windows")}</h3>
        <p className="mt-1 max-w-3xl text-xs leading-5 text-slate-400">
          {t("O arquivo baixa o MSI do próprio servidor, confere SHA-256 e executa a instalação silenciosa com autorregistro. Geração e uso são auditados.")}
        </p>
        {!windowsUpdate ? <div className="mt-3"><Alert variant="info">{t("O pacote MSI Windows precisa estar disponível para gerar o CMD.")}</Alert></div> : null}
        <div className="mt-4 grid gap-4 md:grid-cols-[1fr_9rem_9rem_auto] md:items-end">
          <TextField label={t("Endereço do servidor para os agentes")} value={serverUrl} onChange={(event) => setServerUrl(event.target.value)} required />
          <TextField label={t("Validade (minutos)")} type="number" min={5} max={10080} value={expiresInMinutes} onChange={(event) => setExpiresInMinutes(event.target.value)} />
          <TextField label={t("Número de usos")} type="number" min={1} max={10000} value={maxUses} onChange={(event) => setMaxUses(event.target.value)} />
          <Button type="submit" className="w-full md:w-auto" loading={generating} disabled={!windowsUpdate}>{t("Gerar CMD")}</Button>
        </div>
        <label className="mt-3 flex items-center gap-2 text-sm text-slate-300">
          <input type="checkbox" checked={allowInsecure} onChange={(event) => setAllowInsecure(event.target.checked)} className="h-4 w-4 rounded border-slate-600" />
          {t("Permitir HTTP sem TLS (apenas redes controladas)")}
        </label>
      </form>
    </Panel>
  );
}
