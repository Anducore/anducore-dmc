import { useEffect, useState } from "react";
import { api } from "../../../lib/api";
import { usePreferences } from "../../../lib/preferences";
import type { Device, DeviceLockOperation, DeviceLockOperationResponse } from "../../../types";
import { versionAtLeast } from "../../RemoteOperations";
import { Alert, Button, ConfirmDialog, StatusBadge } from "../../ui";
import { DetailBlock, Field } from "../shared";

interface PendingAction {
  action: "lock" | "unlock";
}

function operationStateLabel(state: string, t: (message: string) => string) {
  switch (state) {
    case "running": return t("Em execução");
    case "completed": return t("Concluída");
    case "partial": return t("Parcial");
    case "failed": return t("Falhou");
    case "unsupported": return t("Não suportada");
    default: return state;
  }
}

function operationStateTone(state: string): "error" | "warning" | "info" | "neutral" | "success" {
  if (state === "completed") return "success";
  if (state === "partial") return "warning";
  if (state === "running") return "info";
  if (state === "failed") return "error";
  return "neutral";
}

function formatTimestamp(timestamp: number | undefined) {
  if (!timestamp) return "—";
  return new Date(timestamp).toLocaleString();
}

export default function DeviceLockSection({ device }: { device: Device }) {
  const { t } = usePreferences();
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(null);
  const [activeOperationId, setActiveOperationId] = useState("");
  const [operation, setOperation] = useState<DeviceLockOperation | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");

  useEffect(() => {
    setPendingAction(null);
    setActiveOperationId("");
    setOperation(null);
    setBusy(false);
    setError("");
    setNotice("");
  }, [device.id]);

  useEffect(() => {
    if (!activeOperationId) {
      return;
    }
    let cancelled = false;
    let timer = 0;
    async function poll() {
      try {
        const response = await api<DeviceLockOperationResponse>(`/devices/${encodeURIComponent(device.id)}/lock-operations/${encodeURIComponent(activeOperationId)}`);
        if (cancelled) {
          return;
        }
        setOperation(response.operation);
        if (response.operation.state === "running") {
          timer = window.setTimeout(() => void poll(), 550);
          return;
        }
        setActiveOperationId("");
        if (response.operation.state === "completed") {
          setNotice(response.operation.action === "lock" ? t("Bloqueio remoto concluído.") : t("Desbloqueio remoto concluído."));
          setError("");
        } else if (response.operation.state === "partial") {
          setNotice(t("A operação foi concluída parcialmente. Revise os detalhes antes de repetir."));
          setError("");
        } else {
          setError(response.operation.error || t("A operação de bloqueio/desbloqueio falhou."));
          setNotice("");
        }
      } catch (cause) {
        if (!cancelled) {
          setActiveOperationId("");
          setError(cause instanceof Error ? cause.message : t("Não foi possível consultar a operação no servidor."));
        }
      }
    }
    timer = window.setTimeout(() => void poll(), 400);
    return () => {
      cancelled = true;
      window.clearTimeout(timer);
    };
  }, [activeOperationId, device.id, t]);

  const osType = device.os_type?.toLowerCase() ?? "";
  const platformSupported = osType === "windows" || osType === "linux";
  const agentSupported = versionAtLeast(device.agent_version, 0, 2, 19);
  const running = Boolean(activeOperationId) || operation?.state === "running";
  const canOperate = platformSupported && agentSupported && device.status === "online" && !running && !busy;
  const unlockSupported = osType === "linux";

  let supportMessage = "";
  if (!platformSupported) {
    supportMessage = t("O bloqueio remoto básico está disponível apenas para agentes Windows e Linux nesta etapa.");
  } else if (!agentSupported) {
    supportMessage = t("Requer agente 0.2.19 ou superior. Atualize o agente para usar bloqueio remoto básico.");
  } else if (device.status !== "online") {
    supportMessage = t("O dispositivo precisa estar online para receber uma operação de bloqueio ou desbloqueio.");
  }

  async function submitAction() {
    if (!pendingAction || !canOperate) {
      return;
    }
    const action = pendingAction.action;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      const response = await api<DeviceLockOperationResponse>(`/devices/${encodeURIComponent(device.id)}/lock-operations`, {
        method: "POST",
        body: { action },
      });
      setOperation(response.operation);
      setActiveOperationId(response.operation.id);
      setNotice(action === "lock" ? t("Comando de bloqueio enviado ao agente. Aguardando confirmação...") : t("Comando de desbloqueio enviado ao agente. Aguardando confirmação..."));
      setPendingAction(null);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : t("Não foi possível enviar a operação ao servidor."));
    } finally {
      setBusy(false);
    }
  }

  const lockDescription = osType === "windows"
    ? t("As sessões interativas ativas do Windows receberão o comando legítimo de bloqueio de estação de trabalho. Aplicativos e trabalho não salvo não serão encerrados; o usuário poderá desbloquear localmente com suas credenciais. O Windows não oferece desbloqueio remoto legítimo sem credenciais, portanto esta ação não pode ser revertida pelo console.")
    : t("O agente pedirá ao logind que sinalize bloqueio para as sessões gráficas compatíveis. Aplicativos e trabalho não salvo não serão encerrados. A efetividade depende do ambiente de área de trabalho e do gerenciador de tela de bloqueio instalados.");
  const unlockDescription = t("O agente pedirá ao logind que sinalize desbloqueio para as sessões gráficas compatíveis. Nenhuma credencial é digitada ou contornada; a efetividade depende do ambiente de área de trabalho e do gerenciador de tela de bloqueio. Use somente com autorização explícita do usuário ou da organização.");

  return (
    <DetailBlock
      title={t("Bloqueio remoto básico")}
      description={t("Ação sob demanda e auditada para solicitar bloqueio ou desbloqueio de sessões gráficas, sem persistir estado de bloqueio no servidor.")}
      actions={(
        <div className="flex flex-wrap gap-2">
          <Button type="button" variant="danger" disabled={!canOperate} loading={busy && pendingAction?.action === "lock"} onClick={() => setPendingAction({ action: "lock" })}>
            {t("Bloquear agora")}
          </Button>
          <Button type="button" variant="secondary" disabled={!canOperate || !unlockSupported} title={!unlockSupported ? t("Disponível somente em Linux nesta etapa.") : undefined} onClick={() => setPendingAction({ action: "unlock" })}>
            {t("Desbloquear")}
          </Button>
        </div>
      )}
    >
      <div className="mb-4">
        <Alert variant="info">{t("Este recurso não é anti-roubo, não contorna credenciais e não garante bloqueio contínuo. Ele apenas envia o mecanismo legítimo da plataforma uma vez e registra a ação em auditoria.")}</Alert>
      </div>
      {supportMessage ? <div className="mb-4"><Alert variant="info">{supportMessage}</Alert></div> : null}
      {!unlockSupported && osType === "windows" ? <div className="mb-4"><Alert variant="info">{t("No Windows, o desbloqueio precisa ser feito localmente pelo usuário. O botão de desbloqueio fica indisponível porque não existe mecanismo legítimo equivalente sem credenciais.")}</Alert></div> : null}
      {error ? <div className="mb-4"><Alert variant="error">{error}</Alert></div> : null}
      {notice ? <div className="mb-4"><Alert variant={running ? "info" : operation?.state === "partial" ? "info" : "success"}>{notice}</Alert></div> : null}

      {operation ? (
        <div className="rounded-lg border border-slate-800 bg-slate-950/45 p-3.5"
>
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <StatusBadge tone={operationStateTone(operation.state)}>{operationStateLabel(operation.state, t)}</StatusBadge>
            <span className="text-xs uppercase tracking-wide text-slate-500">{operation.action === "lock" ? t("Bloqueio") : t("Desbloqueio")}</span>
          </div>
          <dl className="grid gap-2 sm:grid-cols-2 xl:grid-cols-4">
            <Field label={t("Mecanismo")} value={operation.mechanism || "—"} />
            <Field label={t("Sessões alvo")} value={String(operation.targeted_sessions ?? 0)} />
            <Field label={t("Sessões afetadas")} value={String(operation.affected_sessions ?? 0)} />
            <Field label={t("Concluída em")} value={formatTimestamp(operation.completed_at)} />
          </dl>
          {operation.detail ? <p className="mt-3 break-words text-sm text-slate-300">{operation.detail}</p> : null}
          {operation.error ? <p className="mt-3 break-words text-sm text-red-200">{operation.error}</p> : null}
          <p className="mt-3 text-xs text-slate-500">{t("Operações ficam disponíveis no servidor por até dez minutos e depois expiram da memória.")}</p>
        </div>
      ) : (
        <p className="rounded-lg border border-dashed border-slate-800 px-4 py-5 text-sm text-slate-400">{t("Nenhuma operação foi solicitada nesta visualização. O resultado aparecerá aqui após o envio.")}</p>
      )}

      {pendingAction ? (
        <ConfirmDialog
          title={pendingAction.action === "lock" ? t("Bloquear sessões gráficas agora?") : t("Desbloquear sessões gráficas agora?")}
          description={pendingAction.action === "lock" ? lockDescription : unlockDescription}
          confirmLabel={pendingAction.action === "lock" ? t("Bloquear agora") : t("Desbloquear")}
          destructive={pendingAction.action === "lock"}
          busy={busy}
          onConfirm={() => void submitAction()}
          onCancel={() => setPendingAction(null)}
        >
          <div className="mt-4 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2.5 text-sm text-amber-100">
            {pendingAction.action === "lock"
              ? t("A tela do usuário poderá ser bloqueada imediatamente. Confirme que esta ação é necessária e autorizada antes de continuar.")
              : t("O desbloqueio depende do ambiente gráfico e pode exigir interação adicional do usuário. Confirme que esta ação é autorizada antes de continuar.")}
          </div>
        </ConfirmDialog>
      ) : null}
    </DetailBlock>
  );
}
