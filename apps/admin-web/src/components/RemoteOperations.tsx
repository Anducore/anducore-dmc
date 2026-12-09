import { useEffect, useMemo, useRef, useState } from "react";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { CommandExecutionAcceptedResponse, CommandExecutionResponse, Device } from "../types";
import { Alert, Card, PrimaryButton, TextField } from "./ui";

type ShellName = "powershell" | "cmd" | "pwsh";
type TerminalConnectionState = "disconnected" | "connecting" | "connected";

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

function windowsBuildNumber(osVersion?: string) {
  const match = osVersion?.match(/\(build\s+(\d+)\)/i);
  return match ? Number(match[1]) : undefined;
}

function bytesToBase64(bytes: Uint8Array) {
  let binary = "";
  const chunkSize = 0x8000;
  for (let offset = 0; offset < bytes.length; offset += chunkSize) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + chunkSize));
  }
  return window.btoa(binary);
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

function sendWebSocketJSON(socket: WebSocket | null, value: unknown) {
  if (socket?.readyState === WebSocket.OPEN) {
    socket.send(JSON.stringify(value));
  }
}

function terminalStatusLabel(state: TerminalConnectionState, t: (message: string) => string) {
  return {
    disconnected: t("Desconectado"),
    connecting: t("Conectando"),
    connected: t("Conectado"),
  }[state];
}

function terminalStatusClasses(state: TerminalConnectionState) {
  return {
    disconnected: "border-slate-500/40 bg-slate-500/10 text-slate-300",
    connecting: "border-amber-500/40 bg-amber-500/10 text-amber-200",
    connected: "border-emerald-500/40 bg-emerald-500/10 text-emerald-200",
  }[state];
}

function RemoteTerminalSection({ device, supported }: { device: Device; supported: boolean }) {
  const { t } = usePreferences();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const terminalRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const socketRef = useRef<WebSocket | null>(null);
  const intentionallyClosedRef = useRef(false);
  const encoderRef = useRef(new TextEncoder());
  const [shell, setShell] = useState<ShellName>("powershell");
  const [connectionState, setConnectionState] = useState<TerminalConnectionState>("disconnected");
  const [error, setError] = useState("");
  const buildNumber = useMemo(() => windowsBuildNumber(device.os_version), [device.os_version]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) {
      return;
    }
    const terminal = new Terminal({
      cursorBlink: true,
      cursorStyle: "block",
      fontFamily: 'Cascadia Mono, Consolas, "Courier New", monospace',
      fontSize: 14,
      lineHeight: 1.15,
      scrollback: 10000,
      convertEol: false,
      disableStdin: false,
      drawBoldTextInBrightColors: true,
      fastScrollModifier: "alt",
      rightClickSelectsWord: true,
      windowsPty: { backend: "conpty", buildNumber },
      theme: {
        background: "#020617",
        foreground: "#e2e8f0",
        cursor: "#22d3ee",
        cursorAccent: "#020617",
        selectionBackground: "#164e63",
        black: "#0f172a",
        brightBlack: "#475569",
      },
    });
    const fit = new FitAddon();
    terminal.loadAddon(fit);
    terminal.open(container);
    terminalRef.current = terminal;
    fitRef.current = fit;
    window.setTimeout(() => {
      try {
        fit.fit();
      } catch {
        // O contêiner pode estar temporariamente sem dimensões durante transições responsivas.
      }
    }, 0);

    let resizeTimer: number | undefined;
    const dataDisposable = terminal.onData((data) => {
      const bytes = encoderRef.current.encode(data);
      sendWebSocketJSON(socketRef.current, { type: "input", data: bytesToBase64(bytes) });
    });
    const resizeDisposable = terminal.onResize(({ cols, rows }) => {
      window.clearTimeout(resizeTimer);
      resizeTimer = window.setTimeout(() => {
        sendWebSocketJSON(socketRef.current, { type: "resize", cols, rows });
      }, 80);
    });
    const resizeObserver = new ResizeObserver(() => {
      try {
        fit.fit();
      } catch {
        // Ignora medições inválidas enquanto o navegador recalcula o layout.
      }
    });
    resizeObserver.observe(container);

    return () => {
      window.clearTimeout(resizeTimer);
      resizeObserver.disconnect();
      dataDisposable.dispose();
      resizeDisposable.dispose();
      socketRef.current?.close();
      socketRef.current = null;
      terminal.dispose();
      terminalRef.current = null;
      fitRef.current = null;
    };
  }, [buildNumber]);

  function writeSystemLine(message: string) {
    terminalRef.current?.write(`\x1b[90m${message}\x1b[0m\r\n`);
  }

  function connect() {
    const terminal = terminalRef.current;
    const fit = fitRef.current;
    if (!terminal || !fit || !supported || connectionState !== "disconnected") {
      return;
    }
    setError("");
    intentionallyClosedRef.current = false;
    try {
      fit.fit();
    } catch {
      // Mantém as dimensões atuais se o layout ainda não estiver pronto.
    }
    terminal.reset();
    writeSystemLine(t("[DMC] Abrindo canal seguro com o agente..."));
    const params = new URLSearchParams({
      shell,
      cols: String(Math.max(20, terminal.cols)),
      rows: String(Math.max(5, terminal.rows)),
    });
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/devices/${encodeURIComponent(device.id)}/terminal?${params.toString()}`);
    socketRef.current = socket;
    setConnectionState("connecting");
    let finalStateNotified = false;
    const keepAlive = window.setInterval(() => {
      sendWebSocketJSON(socket, { type: "ping" });
    }, 25000);

    socket.onopen = () => {
      terminal.focus();
    };
    socket.onmessage = (event) => {
      let message: { type?: string; data?: string; state?: string; message?: string };
      try {
        message = JSON.parse(String(event.data));
      } catch {
        return;
      }
      if (message.type === "output" && message.data) {
        terminal.write(base64ToBytes(message.data));
        return;
      }
      if (message.type === "opening") {
        writeSystemLine(t("[DMC] Solicitando shell interativo ao agente..."));
        return;
      }
      if (message.type === "state") {
        if (message.state === "open") {
          setConnectionState("connected");
          terminal.focus();
          return;
        }
        if (message.state === "exited" || message.state === "failed" || message.state === "closed" || message.state === "unsupported") {
          finalStateNotified = true;
          writeSystemLine(t("[DMC] Terminal encerrado: {message}", { message: message.message || message.state || t("motivo não informado") }));
          setConnectionState("disconnected");
        }
        return;
      }
      if (message.type === "error" && message.message) {
        finalStateNotified = true;
        writeSystemLine(t("[DMC] Erro: {message}", { message: message.message }));
      }
    };
    socket.onerror = () => {
      setError(t("Falha na conexão WebSocket do terminal."));
    };
    socket.onclose = () => {
      window.clearInterval(keepAlive);
      if (socketRef.current === socket) {
        socketRef.current = null;
      }
      setConnectionState("disconnected");
      if (!intentionallyClosedRef.current && !finalStateNotified) {
        writeSystemLine(t("[DMC] Conexão com o terminal encerrada."));
      }
    };
  }

  function disconnect() {
    intentionallyClosedRef.current = true;
    sendWebSocketJSON(socketRef.current, { type: "close", reason: "operator_closed" });
    socketRef.current?.close();
    socketRef.current = null;
    setConnectionState("disconnected");
  }

  const unavailableReason = device.status !== "online"
    ? t("O dispositivo precisa estar online para abrir o terminal.")
    : !supported
      ? t("Este agente não suporta terminal remoto. Atualize para a versão 0.1.14 ou superior.")
      : "";

  return (
    <div>
      <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <h2 className="text-lg font-semibold">{t("Terminal remoto")}</h2>
          <p className="mt-1 text-sm text-slate-400">
            {t("Shell interativo Windows por ConPTY, com entrada, saída ANSI/VT e redimensionamento transmitidos em tempo real.")}
          </p>
        </div>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-end">
          <label className="block">
            <span className="mb-2 block text-sm font-medium text-slate-200">Shell</span>
            <select
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 sm:w-44"
              value={shell}
              onChange={(event) => setShell(event.target.value as ShellName)}
              disabled={connectionState !== "disconnected"}
            >
              <option value="powershell">Windows PowerShell</option>
              <option value="cmd">CMD</option>
              <option value="pwsh">PowerShell 7 (pwsh)</option>
            </select>
          </label>
          {connectionState === "disconnected" ? (
            <button
              className="rounded-lg bg-cyan-500 px-4 py-2.5 font-semibold text-[#020617] transition hover:bg-cyan-400 disabled:cursor-not-allowed disabled:opacity-60"
              type="button"
              onClick={connect}
              disabled={!supported || device.status !== "online"}
            >
              {t("Abrir terminal")}
            </button>
          ) : (
            <button
              className="rounded-lg border border-red-500/40 bg-red-500/10 px-4 py-2.5 font-semibold text-red-200 transition hover:bg-red-500/20"
              type="button"
              onClick={disconnect}
            >
              {t("Encerrar terminal")}
            </button>
          )}
        </div>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-3">
        <span className={`inline-flex rounded-full border px-3 py-1 text-sm ${terminalStatusClasses(connectionState)}`}>{terminalStatusLabel(connectionState, t)}</span>
        <span className="text-xs text-slate-500">
          {t("O terminal executa no contexto do serviço do agente (LocalSystem no Windows) e é registrado em auditoria.")}
        </span>
      </div>
      {error ? <div className="mt-4"><Alert variant="error">{error}</Alert></div> : null}
      {unavailableReason ? <div className="mt-4"><Alert variant="info">{unavailableReason}</Alert></div> : null}

      <div
        ref={containerRef}
        className="mt-4 h-[420px] min-h-[280px] overflow-hidden rounded-xl border border-slate-800 bg-[#020617] p-1 shadow-inner"
        onClick={() => terminalRef.current?.focus()}
      />
      <p className="mt-2 text-xs text-slate-500">
        {t("Clique no terminal para digitar. Seleção, cópia, colagem, aplicativos de tela cheia e redimensionamento seguem o comportamento de um terminal ConPTY local.")}
      </p>
    </div>
  );
}

function CommandExecutionSection({ device, supported }: { device: Device; supported: boolean }) {
  const { t } = usePreferences();
  const [shell, setShell] = useState<ShellName>("powershell");
  const [command, setCommand] = useState("");
  const [timeoutSeconds, setTimeoutSeconds] = useState(30);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<CommandExecutionResponse | null>(null);
  const executionGenerationRef = useRef(0);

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
    <div className="border-t border-slate-800 pt-6">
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
              className="w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 text-slate-100 outline-none transition focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20"
              value={shell}
              onChange={(event) => setShell(event.target.value as ShellName)}
              disabled={running}
            >
              <option value="powershell">Windows PowerShell</option>
              <option value="cmd">CMD</option>
              <option value="pwsh">PowerShell 7 (pwsh)</option>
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
            className="min-h-24 w-full rounded-lg border border-slate-700 bg-slate-950 px-3 py-2.5 font-mono text-sm text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60"
            value={command}
            onChange={(event) => setCommand(event.target.value)}
            placeholder={shell === "cmd" ? "ipconfig /all" : "Get-ComputerInfo | Select-Object OsName, OsVersion"}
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
        <div className="mt-5 rounded-xl border border-slate-800 bg-slate-950/60 p-4">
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

export default function RemoteOperationsCard({ device }: { device: Device }) {
  const { t } = usePreferences();
  const supported = device.os_type === "windows" && versionAtLeast(device.agent_version, 0, 1, 14);
  return (
    <Card className="p-5 sm:p-6">
      <div className="space-y-6">
        <RemoteTerminalSection device={device} supported={supported} />
        <CommandExecutionSection device={device} supported={supported} />
      </div>
      {!supported && device.os_type === "windows" ? (
        <p className="mt-4 text-xs text-slate-500">{t("Terminal e comandos remotos exigem agente Windows 0.1.14 ou superior.")}</p>
      ) : null}
    </Card>
  );
}
