import { useCallback, useEffect, useState } from "react";
import { api, errorMessage } from "../lib/api";
import { formatUnixMillis, installationStatusLabel, licenseStatusLabel, shortFingerprint } from "../lib/format";
import type { InstallationInfo, InstallationListResponse } from "../types";
import { Alert, Badge, Button, LoadingBlock, Panel } from "../components/ui";

function licenseTone(status?: string) {
  if (status === "active") {
    return "success" as const;
  }
  if (status === "revoked") {
    return "danger" as const;
  }
  return "neutral" as const;
}

export default function InstallationsPage() {
  const [installations, setInstallations] = useState<InstallationInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    setLoading(true);
    setError("");
    try {
      const response = await api<InstallationListResponse>("/installations");
      setInstallations(response.installations);
    } catch (cause) {
      setError(errorMessage(cause, "Não foi possível carregar as instalações."));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div className="space-y-6">
      {error ? <Alert variant="error">{error}</Alert> : null}
      <Panel
        title="Instalações self-hosted"
        description="Servidores DMC vinculados a esta conta, com o resumo da licença mais recente conhecida pelo portal."
        actions={<Button size="sm" variant="secondary" loading={loading} onClick={() => void load()}>Atualizar</Button>}
      >
        {loading ? (
          <LoadingBlock message="Carregando instalações..." />
        ) : installations.length === 0 ? (
          <div className="rounded-xl border border-dashed border-slate-700 px-4 py-10 text-center">
            <div className="font-medium text-slate-200">Nenhuma instalação ativada</div>
            <p className="mx-auto mt-2 max-w-xl text-sm leading-6 text-slate-400">
              Gere um código de ativação e informe-o na página Licenciamento do console administrativo do servidor DMC.
            </p>
            <Button className="mt-5" size="sm" onClick={() => { window.location.hash = "#/codigos"; }}>Gerar código de ativação</Button>
          </div>
        ) : (
          <div className="space-y-4">
            {installations.map((installation) => {
              const license = installation.latest_license;
              return (
                <article key={installation.id} className="rounded-xl border border-slate-800 bg-slate-950/50 p-5">
                  <div className="flex flex-col gap-4 lg:flex-row lg:items-start lg:justify-between">
                    <div className="min-w-0">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-lg font-semibold text-slate-100">{installation.name}</h3>
                        <Badge tone={installation.status === "active" ? "success" : "danger"}>{installationStatusLabel(installation.status)}</Badge>
                        <Badge tone="info">{installation.plan}</Badge>
                      </div>
                      <div className="mt-2 grid gap-1.5 text-sm text-slate-400">
                        <div>ID: <span className="font-mono text-slate-300">{installation.id}</span></div>
                        <div>Fingerprint: <span className="font-mono text-slate-300" title={installation.fingerprint}>{shortFingerprint(installation.fingerprint)}</span></div>
                        {installation.public_url ? <div>URL informada: <span className="text-slate-300">{installation.public_url}</span></div> : null}
                      </div>
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2 lg:min-w-[25rem]">
                      <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3.5">
                        <div className="text-xs uppercase tracking-wide text-slate-500">Limite licenciado</div>
                        <div className="mt-1 text-xl font-semibold text-slate-100">{installation.device_limit} dispositivos</div>
                      </div>
                      <div className="rounded-lg border border-slate-800 bg-slate-900/60 p-3.5">
                        <div className="text-xs uppercase tracking-wide text-slate-500">Servidor</div>
                        <div className="mt-1 text-xl font-semibold text-slate-100">{installation.server_version || "—"}</div>
                      </div>
                    </div>
                  </div>

                  <div className="mt-5 grid gap-3 border-t border-slate-800 pt-4 text-sm md:grid-cols-4">
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">Ativada em</div>
                      <div className="mt-1 text-slate-300">{formatUnixMillis(installation.activated_at)}</div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">Último contato</div>
                      <div className="mt-1 text-slate-300">{formatUnixMillis(installation.last_seen_at)}</div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">Licença</div>
                      <div className="mt-1 text-slate-300">
                        {license ? `versão ${license.license_version}` : "—"}{" "}
                        {license ? <Badge tone={licenseTone(license.status)}>{licenseStatusLabel(license.status)}</Badge> : null}
                      </div>
                    </div>
                    <div>
                      <div className="text-xs uppercase tracking-wide text-slate-500">Token expira</div>
                      <div className="mt-1 text-slate-300">{license ? formatUnixMillis(license.expires_at) : "—"}</div>
                    </div>
                  </div>
                </article>
              );
            })}
          </div>
        )}
      </Panel>
    </div>
  );
}
