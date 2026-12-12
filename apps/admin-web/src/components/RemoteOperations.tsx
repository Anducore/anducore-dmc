import { useEffect, useMemo, useRef, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { CommandExecutionAcceptedResponse, CommandExecutionResponse, Device } from "../types";
import { Alert, PrimaryButton, TextField } from "./ui";
import { defaultShellForOS, shellOptionsForOS, supportsRemoteOperationsOS, type ShellName } from "../lib/shells";

function parseVersion(value?: string) {
  const match = value?.trim().replace(/^v/i, "").match(/^(\d+)\.(\d+)(?:\.(\d+))?/);
  if (!match) {
    return null;
  }
  return [Number(match[1]), Number(match[2]), Number(match[3] ?? 0)] as const;
}

function versionAtLeast(value: string | undefined, major: number, minor: number, patch: number) {
  const parsed = parseVersion(value);
  if (!parsed) {
    return false;
  }
  const wanted = [major, minor, patch] as const;
  for (let index = 0; index < 3; index += 1) {
    if (parsed[index] > wanted[index]) return true;
    if (parsed[index] < wanted[index]) return false;
  }
  return true;
}

function base64ToBytes(value: string) {
  const binary = window.atob(value || "");
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

function decodeBase64Text(value?: string) {
  if (!value) {
    return "";
  }
  return new TextDecoder("utf-8", { fatal: false }).decode(base64ToBytes(value));
}




export function RemoteCommandPanel({ device, supported }: { device: Device; supported: boolean }) {
  const { t } = usePreferences();
  const [shell, setShell] = useState<ShellName>(() => defaultShellForOS(device.os_type));
  const [command, setCommand] = useState("");
  const [timeoutSeconds, setTimeoutSeconds] = useState(30);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<CommandExecutionResponse | null>(null);
  const executionGenerationRef = useRef(0);
  const shellOptions = useMemo(() => shellOptionsForOS(device.os_type), [device.os_type]);

  useEffect(() => {
    setShell((current) => shellOptions.some((option) => option.value === current) ? current : defaultShellForOS(device.os_type));
  }, [device.os_type, shellOptions]);

  useEffect(() => () => {
    executionGenerationRef.current += 1;
  }, []);

  async function executeCommand(event: React.FormEvent) {
    event.preventDefault();
    if (!supported || device.status !== "online" || running || command.trim() === "") {
      return;
    }
    const generation = executionGenerationRef.current + 1;
    executionGenerationRef.current = generation;
    setRunning(true);
    setError("");
    setResult(null);
    try {
      const accepted = await api<CommandExecutionAcceptedResponse>(`/devices/${encodeURIComponent(device.id)}/commands`, {
        method: "POST",
        body: { shell, command, timeout_seconds: timeoutSeconds },
      });
      for (;;) {
        await new Promise((resolve) => window.setTimeout(resolve, 800));
        if (executionGenerationRef.current !== generation) {
          return;
        }
        const current = await api<CommandExecutionResponse>(`/devices/${encodeURIComponent(device.id)}/commands/${encodeURIComponent(accepted.command_id)}`);
        if (current.status !== "running") {
          setResult(current);
          break;
        }
      }
    } catch (cause) {
      if (executionGenerationRef.current === generation) {
        setError(cause instanceof Error ? cause.message : t("Não foi possível executar o comando."));
      }
    } finally {
      if (executionGenerationRef.current === generation) {
        setRunning(false);
      }
    }
  }

  const stdout = useMemo(() => decodeBase64Text(result?.stdout_base64), [result?.stdout_base64]);
  const stderr = useMemo(() => decodeBase64Text(result?.stderr_base64), [result?.stderr_base64]);
  const unavailableReason = device.status !== "online"
    ? t("O dispositivo precisa estar online para executar comandos.")
    : !supported
      ? t("Este agente não suporta execução remota. Atualize para a versão 0.1.14 ou superior.")
      : "";

  return (
    <div>
      <h2 className="text-lg font-semibold">{t("Execução remota de comandos")}</h2>
      <p className="mt-1 text-sm text-slate-400">
        {t("Execute comandos não interativos com captura de saída, timeout e encerramento da árvore de processos em caso de expiração.")}
      </p>
      {unavailableReason ? <div className="mt-4"><Alert variant="info">{unavailableReason}</Alert></div> : null}
      {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}

      <form className="mt-5 space-y-4" onSubmit={executeCommand}>
        <div className="grid gap-4 md:grid-cols-[12rem_10rem]">
          <label className="block">
            <span className="mb-2 block text-sm font-medium text-slate-200">Shell</span>
            <select
              className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={shell}
              onChange={(event) => setShell(event.target.value as ShellName)}
              disabled={running}
            >
              {shellOptions.map((option) => <option key={option.value} value={option.value}>{option.label}</option>)}
            </select>
          </label>
          <TextField
            label={t("Timeout (segundos)")}
            type="number"
            min={1}
            max={300}
            value={timeoutSeconds}
            onChange={(event) => setTimeoutSeconds(Math.max(1, Math.min(300, Number(event.target.value) || 30)))}
            disabled={running}
          />
        </div>
        <label className="block">
          <span className="mb-2 block text-sm font-medium text-slate-200">{t("Comando")}</span>
          <textarea
            className="min-h-24 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60"
            value={command}
            onChange={(event) => setCommand(event.target.value)}
            placeholder={device.os_type === "linux" ? "uname -a && df -h" : shell === "cmd" ? "ipconfig /all" : "Get-ComputerInfo | Select-Object OsName, OsVersion"}
            disabled={running || !supported || device.status !== "online"}
            spellCheck={false}
          />
          <span className="mt-1.5 block text-xs text-slate-400">
            {t("Comandos são executados com os privilégios do serviço do agente e ficam registrados em auditoria.")}
          </span>
        </label>
        <div className="w-full sm:w-56">
          <PrimaryButton type="submit" loading={running} disabled={!supported || device.status !== "online" || command.trim() === ""}>
            {running ? t("Executando...") : t("Executar comando")}
          </PrimaryButton>
        </div>
      </form>

      {running ? <div className="mt-4"><Alert variant="info">{t("Comando em execução. Aguardando resultado do agente...")}</Alert></div> : null}
      {result ? (
        <div className="mt-5 rounded-md border border-slate-800 bg-slate-950/60 p-4">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
            <span className={`inline-flex rounded-full border px-3 py-1 ${result.status === "completed" && result.exit_code === 0 ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-200" : "border-amber-500/40 bg-amber-500/10 text-amber-200"}`}>
              {result.status}
            </span>
            <span className="text-slate-400">{t("Código de saída")}: <strong className="text-slate-200">{result.exit_code ?? "—"}</strong></span>
            <span className="text-slate-400">{t("Duração")}: <strong className="text-slate-200">{result.duration_ms ?? 0} ms</strong></span>
          </div>
          {result.error ? <div className="mt-3 text-sm text-amber-200">{result.error}</div> : null}
          {stdout ? (
            <div className="mt-4">
              <h3 className="text-sm font-medium text-slate-300">stdout{result.stdout_truncated ? ` (${t("truncado")})` : ""}</h3>
              <pre className="mt-2 max-h-96 overflow-auto rounded-lg border border-slate-800 bg-black/40 p-3 font-mono text-xs leading-5 text-slate-200">{stdout}</pre>
            </div>
          ) : null}
          {stderr ? (
            <div className="mt-4">
              <h3 className="text-sm font-medium text-red-200">stderr{result.stderr_truncated ? ` (${t("truncado")})` : ""}</h3>
              <pre className="mt-2 max-h-96 overflow-auto rounded-lg border border-red-900/40 bg-black/40 p-3 font-mono text-xs leading-5 text-red-100">{stderr}</pre>
            </div>
          ) : null}
          {!stdout && !stderr && !result.error ? <p className="mt-4 text-sm text-slate-400">{t("O comando foi concluído sem saída.")}</p> : null}
        </div>
      ) : null}
    </div>
  );
}

export function supportsRemoteOperations(device: Device) {
  return supportsRemoteOperationsOS(device.os_type) && versionAtLeast(device.agent_version, 0, 1, 14);
}

export { versionAtLeast };
