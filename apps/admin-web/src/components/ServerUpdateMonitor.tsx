import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../lib/api";
import { formatBytes } from "../lib/format";
import { usePreferences } from "../lib/preferences";
import type { HealthResponse, ServerUpdateResponse, ServerUpdateState } from "../types";
import { Icon } from "./icons";
import { Button } from "./ui";

type MonitorPhase = "idle" | "active" | "waiting" | "completed" | "failed";

const TARGET_STORAGE_KEY = "dmc.serverUpdateTarget";

type Translate = (message: string, replacements?: Record<string, string | number>) => string;

function readStoredTarget() {
  try {
    return window.localStorage.getItem(TARGET_STORAGE_KEY) ?? "";
  } catch {
    return "";
  }
}

function writeStoredTarget(version: string) {
  try {
    if (version) {
      window.localStorage.setItem(TARGET_STORAGE_KEY, version);
    } else {
      window.localStorage.removeItem(TARGET_STORAGE_KEY);
    }
  } catch {
  }
}

function stageText(state: ServerUpdateState | null, phase: MonitorPhase, t: Translate) {
  if (phase === "waiting") {
    if (state?.status === "installing" || state?.progress_stage === "install") {
      return t("Instalando a nova versão e reiniciando o serviço");
    }
    return t("Aguardando o servidor responder; a atualização pode estar em instalação ou reinício");
  }
  switch (state?.progress_stage) {
    case "download":
      return t("Baixando pacote assinado");
    case "verify":
      return t("Verificando assinatura e integridade");
    case "backup":
      return t("Criando backup de contingência");
    case "install":
      return t("Instalando a nova versão");
    default:
      return t("Preparando atualização");
  }
}

function downloadPercent(state: ServerUpdateState | null) {
  const total = state?.update?.size_bytes ?? 0;
  if (!state || state.progress_stage !== "download" || total <= 0) {
    return undefined;
  }
  const downloaded = Math.min(state.downloaded_bytes ?? 0, total);
  return Math.min(100, Math.floor((downloaded / total) * 100));
}

function ProgressBar({ percent }: { percent?: number }) {
  return (
    <div className="h-2.5 overflow-hidden rounded-full bg-slate-800" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}>
      {percent === undefined ? (
        <div className="h-full w-2/3 animate-pulse rounded-full bg-cyan-400" />
      ) : (
        <div className="h-full rounded-full bg-cyan-400 transition-all duration-500" style={{ width: `${percent}%` }} />
      )}
    </div>
  );
}

export default function ServerUpdateMonitor() {
  const { t } = usePreferences();
  const [targetVersion, setTargetVersion] = useState(readStoredTarget);
  const [phase, setPhase] = useState<MonitorPhase>(targetVersion ? "waiting" : "idle");
  const [updateState, setUpdateState] = useState<ServerUpdateState | null>(null);
  const [failureMessage, setFailureMessage] = useState("");
  const targetRef = useRef(targetVersion);
  const phaseRef = useRef<MonitorPhase>(targetVersion ? "waiting" : "idle");
  const pollingRef = useRef(false);

  const movePhase = useCallback((next: MonitorPhase) => {
    phaseRef.current = next;
    setPhase(next);
  }, []);

  const trackTarget = useCallback((version: string) => {
    targetRef.current = version;
    writeStoredTarget(version);
    setTargetVersion(version);
  }, []);

  const poll = useCallback(async () => {
    if (phaseRef.current === "completed" || pollingRef.current) {
      return;
    }
    pollingRef.current = true;
    try {
      try {
        const response = await api<ServerUpdateResponse>("/server-update");
        const state = response.server_update;
        const inProgressVersion = state.status === "downloading" || state.status === "installing" ? state.update?.version : undefined;
        if (inProgressVersion) {
          setUpdateState(state);
          trackTarget(inProgressVersion);
          setFailureMessage("");
          movePhase(state.status === "installing" ? "waiting" : "active");
          return;
        }

        const target = targetRef.current;
        if (!target) {
          setUpdateState(null);
          movePhase("idle");
          return;
        }
        setUpdateState(state);
        if (state.current_version === target || (state.status === "current" && state.last_completed_version === target)) {
          writeStoredTarget("");
          movePhase("completed");
          return;
        }
        setFailureMessage(state.last_error || t("O acompanhamento foi interrompido antes da confirmação de conclusão. Verifique a versão do servidor, a auditoria e os logs antes de tentar novamente."));
        movePhase("failed");
        return;
      } catch {
        const target = targetRef.current;
        if (!target) {
          movePhase("idle");
          return;
        }
        movePhase("waiting");
        try {
          const health = await api<HealthResponse>("/health");
          if (health.version === target) {
            writeStoredTarget("");
            movePhase("completed");
          }
        } catch {
        }
      }
    } finally {
      pollingRef.current = false;
    }
  }, [movePhase, t, trackTarget]);

  useEffect(() => {
    function handleUpdateStarted() {
      void poll();
    }
    window.addEventListener("dmc:server-update-started", handleUpdateStarted);
    return () => window.removeEventListener("dmc:server-update-started", handleUpdateStarted);
  }, [poll]);

  useEffect(() => {
    void poll();
    const delay = targetVersion && phase !== "failed" && phase !== "completed" ? 1000 : 5000;
    const interval = window.setInterval(() => {
      void poll();
    }, delay);
    return () => window.clearInterval(interval);
  }, [poll, phase, targetVersion]);

  function clearTarget() {
    targetRef.current = "";
    writeStoredTarget("");
    setTargetVersion("");
  }

  function dismissFailure() {
    clearTarget();
    setUpdateState(null);
    setFailureMessage("");
    movePhase("idle");
  }

  if (phase === "idle") {
    return null;
  }

  const target = targetVersion || updateState?.update?.version || "";
  const total = updateState?.update?.size_bytes ?? 0;
  const downloaded = Math.min(updateState?.downloaded_bytes ?? 0, total || updateState?.downloaded_bytes || 0);
  const percent = downloadPercent(updateState);
  const currentStage = stageText(updateState, phase, t);

  if (phase === "completed") {
    return (
      <div className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/92 px-4 backdrop-blur-sm" role="dialog" aria-modal="true" aria-labelledby="server-update-complete-title">
        <section className="w-full max-w-md rounded-xl border border-emerald-500/35 bg-slate-900 p-6 shadow-2xl">
          <div className="flex h-11 w-11 items-center justify-center rounded-full border border-emerald-400/30 bg-emerald-500/10 text-emerald-300">
            <Icon name="check" size={22} />
          </div>
          <h2 id="server-update-complete-title" className="mt-4 text-lg font-semibold text-slate-50">
            {t("Servidor atualizado para {version}", { version: target })}
          </h2>
          <p className="mt-2 text-sm leading-6 text-slate-400">
            {t("A nova versão está online. Para carregar os arquivos atualizados da interface e continuar operando com segurança, recarregue esta página agora.")}
          </p>
          <Button
            type="button"
            className="mt-5 w-full"
            onClick={() => {
              writeStoredTarget("");
              window.location.reload();
            }}
          >
            {t("Recarregar interface agora")}
          </Button>
        </section>
      </div>
    );
  }

  if (phase === "failed") {
    return (
      <div className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/88 px-4 backdrop-blur-sm" role="dialog" aria-modal="true" aria-labelledby="server-update-failed-title">
        <section className="w-full max-w-md rounded-xl border border-red-500/35 bg-slate-900 p-6 shadow-2xl">
          <div className="flex h-11 w-11 items-center justify-center rounded-full border border-red-400/30 bg-red-500/10 text-red-300">
            <Icon name="warning" size={22} />
          </div>
          <h2 id="server-update-failed-title" className="mt-4 text-lg font-semibold text-slate-50">
            {t("A atualização para {version} falhou", { version: target })}
          </h2>
          <p className="mt-2 text-sm leading-6 text-red-100">{failureMessage}</p>
          <p className="mt-3 text-xs leading-5 text-slate-400">
            {updateState?.platform_os === "linux"
              ? t("Revise o erro em Configurações antes de tentar novamente. Se a falha ocorreu durante a instalação, verifique o log do helper systemd de atualização e o backup local de contingência.")
              : t("Revise o erro em Configurações antes de tentar novamente. Se a falha ocorreu durante a instalação, verifique o log do Windows Installer e o backup local de contingência.")}
          </p>
          <Button type="button" variant="secondary" className="mt-5 w-full" onClick={dismissFailure}>
            {t("Fechar aviso")}
          </Button>
        </section>
      </div>
    );
  }

  const progressDetails = total > 0
    ? updateState?.progress_stage === "download"
      ? `${formatBytes(downloaded)} / ${formatBytes(total)}${percent !== undefined ? ` • ${percent}%` : ""}`
      : `${formatBytes(total)} • ${t("download concluído")}`
    : "";

  if (phase === "active") {
    return (
      <aside className="fixed bottom-4 right-4 z-[90] w-[min(28rem,calc(100vw-2rem))] rounded-xl border border-cyan-500/35 bg-slate-900/95 p-4 shadow-2xl backdrop-blur" role="status" aria-live="polite">
        <div className="flex items-start gap-3">
          <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-cyan-400/25 bg-cyan-500/10 text-cyan-300">
            <Icon name="server" size={18} />
          </div>
          <div className="min-w-0 flex-1">
            <h2 className="text-sm font-semibold text-slate-50">{t("Atualizando servidor para {version}", { version: target })}</h2>
            <p className="mt-1 text-xs text-slate-400">{currentStage}</p>
            <div className="mt-3">
              <ProgressBar percent={percent} />
            </div>
            {progressDetails ? <p className="mt-2 text-[11px] text-slate-500">{progressDetails}</p> : null}
          </div>
        </div>
      </aside>
    );
  }

  return (
    <div className="fixed inset-0 z-[100] flex items-center justify-center bg-slate-950/92 px-4 backdrop-blur-sm" role="dialog" aria-modal="true" aria-labelledby="server-update-waiting-title">
      <section className="w-full max-w-lg rounded-xl border border-cyan-500/30 bg-slate-900 p-6 shadow-2xl">
        <div className="flex h-11 w-11 items-center justify-center rounded-full border border-cyan-400/30 bg-cyan-500/10 text-cyan-300">
          <Icon name="server" size={22} />
        </div>
        <h2 id="server-update-waiting-title" className="mt-4 text-lg font-semibold text-slate-50">
          {t("Atualizando servidor para {version}", { version: target })}
        </h2>
        <p className="mt-2 text-sm leading-6 text-slate-400">{currentStage}</p>
        <div className="mt-5">
          <ProgressBar percent={percent} />
        </div>
        {progressDetails ? <p className="mt-2 text-xs text-slate-500">{progressDetails}</p> : null}
        <p className="mt-5 text-xs leading-5 text-slate-500">
          {t("Não feche esta aba. A interface pode perder a conexão durante o reinício; continuamos monitorando e avisaremos quando a nova versão estiver online.")}
        </p>
      </section>
    </div>
  );
}
