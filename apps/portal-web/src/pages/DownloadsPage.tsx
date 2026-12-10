import { Alert, Badge, Button, Card, Panel } from "../components/ui";

function DownloadCard({ title, platform, description, status, primary = false }: { title: string; platform: string; description: string; status: string; primary?: boolean }) {
  return (
    <Card className="flex h-full flex-col p-5">
      <div className="flex items-start justify-between gap-3">
        <div>
          <div className="text-xs font-semibold uppercase tracking-[0.16em] text-slate-500">{platform}</div>
          <h3 className="mt-2 text-lg font-semibold text-slate-100">{title}</h3>
        </div>
        <Badge tone={primary ? "info" : "neutral"}>{status}</Badge>
      </div>
      <p className="mt-3 flex-1 text-sm leading-6 text-slate-400">{description}</p>
      <div className="mt-5 rounded-xl border border-dashed border-slate-700 bg-slate-950/45 px-4 py-4 text-sm leading-6 text-slate-400">
        A publicação de artefatos será conectada a esta área quando o canal de distribuição comercial estiver habilitado.
      </div>
      <Button className="mt-4" variant={primary ? "primary" : "secondary"} disabled type="button">Download em preparação</Button>
    </Card>
  );
}

export default function DownloadsPage() {
  return (
    <div className="space-y-6">
      <Alert variant="info">
        <div className="font-semibold">Área de downloads estruturada</div>
        <div className="mt-1">Esta página já reserva o destino autenticado para instaladores, agentes, metadados de versão e instruções de verificação. Os botões serão ativados quando a distribuição pelo portal estiver implementada.</div>
      </Alert>

      <div className="grid gap-5 xl:grid-cols-3">
        <DownloadCard
          primary
          title="Servidor DMC"
          platform="Windows x64"
          status="canal principal"
          description="Instalador do servidor self-hosted, incluindo console administrativo, serviço do sistema e pacote de atualização compatível de agentes."
        />
        <DownloadCard
          title="Agente Windows"
          platform="Windows x64"
          status="estruturado"
          description="Agente para estações e servidores Windows, com suporte a instalação interativa, silenciosa e autorregistro pendente de aprovação."
        />
        <DownloadCard
          title="Agente Linux"
          platform="DEB/systemd"
          status="planejado"
          description="Entrada reservada para pacotes Linux e instruções de repositório/assinatura quando a distribuição correspondente estiver disponível."
        />
      </div>

      <Panel title="Verificação e distribuição segura" description="Estrutura editorial e operacional que acompanhará os artefatos publicados.">
        <div className="grid gap-4 md:grid-cols-3">
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">Hashes e assinaturas</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">Espaço para SHA-256, chaves públicas, instruções de verificação e assinatura de pacotes de atualização.</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">Canais de versão</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">Preparado para stable/beta, histórico de versões, notas públicas e compatibilidade mínima entre servidor e agentes.</p>
          </div>
          <div className="rounded-xl border border-slate-800 bg-slate-950/50 p-4">
            <div className="font-semibold text-cyan-300">Instalação orientada</div>
            <p className="mt-2 text-sm leading-6 text-slate-400">Links para a central de ajuda, parâmetros de instalação silenciosa e procedimento de ativação da licença.</p>
          </div>
        </div>
      </Panel>
    </div>
  );
}
