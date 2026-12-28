import { useEffect, useMemo, useRef, useState, type MutableRefObject } from "react";
import { FitAddon } from "@xterm/addon-fit";
import { Terminal } from "@xterm/xterm";
import "@xterm/xterm/css/xterm.css";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceDetailResponse, DeviceRemoteAccessResponse } from "../types";
import { Alert } from "../components/ui";
import { defaultShellForOS, shellOptionsForOS, supportsRemoteOperationsOS, type ShellName } from "../lib/shells";

type TerminalContextMode = "system" | "user";
type TerminalConnectionState = "disconnected" | "connecting" | "connected";

export interface TerminalWorkspaceHandlers {
  close: () => void;
  connect: () => void;
}

interface TerminalWorkspaceProps {
  device: Device;
  shell: ShellName;
  supported: boolean;
  platformSupported?: boolean;
  handlersRef: MutableRefObject<TerminalWorkspaceHandlers | null>;
  onStateChange: (state: TerminalConnectionState) => void;
  onContextChange: (context: { mode: TerminalContextMode; username: string }) => void;
}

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

const terminalInputClass = "w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2.5 text-base text-slate-100 outline-none transition placeholder:text-slate-500 focus:border-cyan-400 focus:ring-2 focus:ring-cyan-400/20 disabled:cursor-not-allowed disabled:opacity-60 sm:py-2 sm:text-sm";

export function TerminalWorkspace({ device, shell, supported, platformSupported = true, handlersRef, onStateChange, onContextChange }: TerminalWorkspaceProps) {
  const { t } = usePreferences();
  const containerRef = useRef<HTMLDivElement | null>(null);
  const terminalRef = useRef<Terminal | null>(null);
  const fitRef = useRef<FitAddon | null>(null);
  const socketRef = useRef<WebSocket | null>(null);
  const intentionallyClosedRef = useRef(false);
  const encoderRef = useRef(new TextEncoder());
  const [connectionState, setConnectionState] = useState<TerminalConnectionState>("disconnected");
  const [contextMode, setContextMode] = useState<TerminalContextMode>("system");
  const [username, setUsername] = useState("");
  const [domain, setDomain] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const buildNumber = useMemo(() => windowsBuildNumber(device.os_version), [device.os_version]);
  const windowsDevice = device.os_type?.toLowerCase() === "windows";
  const userContextSupported = windowsDevice && versionAtLeast(device.agent_version, 0, 1, 17);

  useEffect(() => {
    onContextChange({ mode: contextMode, username: username.trim() });
  }, [contextMode, username, onContextChange]);

  useEffect(() => {
    if (!windowsDevice && contextMode !== "system") {
      setContextMode("system");
    }
  }, [windowsDevice, contextMode]);

  useEffect(() => {
    const container = containerRef.current;
    if (!container) {
      return;
    }
    const terminal = new Terminal({
      cursorBlink: true,
      cursorStyle: "block",
      fontFamily: 'Cascadia Mono, Consolas, "Courier New", monospace',
      fontSize: window.innerWidth < 640 ? 12 : 14,
      lineHeight: 1.15,
      scrollback: 10000,
      convertEol: false,
      disableStdin: false,
      drawBoldTextInBrightColors: true,
      fastScrollModifier: "alt",
      rightClickSelectsWord: true,
      ...(windowsDevice ? { windowsPty: { backend: "conpty" as const, buildNumber } } : {}),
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
    const initialConnectTimer = window.setTimeout(() => {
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
      window.clearTimeout(initialConnectTimer);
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
  }, [buildNumber, windowsDevice]);

  function writeSystemLine(message: string) {
    terminalRef.current?.write(`\x1b[90m${message}\x1b[0m\r\n`);
  }

  function connect() {
    const terminal = terminalRef.current;
    const fit = fitRef.current;
    if (!terminal || !fit || !supported || connectionState !== "disconnected") {
      return;
    }
    if (contextMode === "user") {
      if (!userContextSupported) {
        setError(t("Terminal como usuário exige agente na versão 0.1.17 ou superior."));
        return;
      }
      if (username.trim() === "" || password === "") {
        setError(t("Informe usuário e senha para abrir o terminal neste contexto."));
        return;
      }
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
    if (contextMode === "user") {
      setPassword("");
    }
    let finalStateNotified = false;
    const keepAlive = window.setInterval(() => {
      sendWebSocketJSON(socket, { type: "ping" });
    }, 25000);

    socket.onopen = () => {
      sendWebSocketJSON(socket, {
        type: "open",
        shell,
        context: contextMode,
        username: contextMode === "user" ? username.trim() : "",
        domain: contextMode === "user" ? domain.trim() : "",
        password: contextMode === "user" ? password : "",
        cols: Math.max(20, terminal.cols),
        rows: Math.max(5, terminal.rows),
      });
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

  useEffect(() => {
    handlersRef.current = { close: disconnect, connect };
  });

  useEffect(() => {
    onStateChange(connectionState);
  }, [connectionState, onStateChange]);

  const unavailableReason = device.status !== "online"
    ? t("O dispositivo precisa estar online para abrir o terminal.")
    : !platformSupported
      ? t("O agente deste dispositivo não oferece terminal remoto nesta plataforma.")
      : !supported
        ? t("Este agente não suporta terminal remoto. Atualize para a versão 0.1.14 ou superior.")
        : "";

  const credentialsReady = contextMode === "system" || (username.trim() !== "" && password !== "" && userContextSupported);
  const canConnect = supported && device.status === "online" && credentialsReady;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {error ? <div className="mb-3"><Alert variant="error">{error}</Alert></div> : null}
      {unavailableReason ? <div className="mb-3"><Alert variant="info">{unavailableReason}</Alert></div> : null}
      {connectionState === "disconnected" && !unavailableReason ? (
        <div className="mb-3 rounded-xl border border-slate-800 bg-slate-900/70 p-4">
          <div className="flex flex-col gap-1">
            <h2 className="text-sm font-semibold text-slate-100">{t("Iniciar sessão de terminal")}</h2>
            <p className="text-xs leading-5 text-slate-400">
              {windowsDevice
                ? t("Escolha SYSTEM para administrar o Windows com os privilégios do serviço do agente, ou informe credenciais para executar o shell no contexto de uma conta de usuário.")
                : t("O terminal Linux será executado com os privilégios do serviço do agente.")}
            </p>
          </div>
          <form className="mt-4 grid gap-3 lg:grid-cols-[13rem_1fr_1fr_1fr_auto] lg:items-end" onSubmit={(event) => { event.preventDefault(); connect(); }}>
            <label className="block">
              <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Contexto")}</span>
              <select className={terminalInputClass} value={contextMode} onChange={(event) => setContextMode(event.target.value as TerminalContextMode)}>
                <option value="system">{windowsDevice ? "SYSTEM" : t("Serviço do agente")}</option>
                {windowsDevice ? <option value="user">{t("Usuário informado")}</option> : null}
              </select>
            </label>
            {contextMode === "user" ? (
              <>
                <label className="block">
                  <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Usuário")}</span>
                  <input
                    className={terminalInputClass}
                    value={username}
                    onChange={(event) => setUsername(event.target.value)}
                    placeholder={t("DOMÍNIO\u005Cusuário ou usuário@dominio")}
                    autoComplete="username"
                    spellCheck={false}
                  />
                </label>
                <label className="block">
                  <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Domínio (opcional)")}</span>
                  <input
                    className={terminalInputClass}
                    value={domain}
                    onChange={(event) => setDomain(event.target.value)}
                    placeholder={t("opcional")}
                    autoComplete="off"
                    spellCheck={false}
                  />
                </label>
                <label className="block">
                  <span className="mb-1.5 block text-xs font-medium uppercase tracking-wide text-slate-400">{t("Senha")}</span>
                  <input
                    className={terminalInputClass}
                    type="password"
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                    autoComplete="new-password"
                    spellCheck={false}
                  />
                </label>
              </>
            ) : (
              <div className="rounded-md border border-slate-800 bg-slate-950/60 px-3 py-2 text-xs leading-5 text-slate-400 lg:col-span-3">
                {windowsDevice
                  ? t("O terminal SYSTEM é adequado para tarefas administrativas do sistema, mas não carrega perfil, PATH nem aplicativos instalados exclusivamente para um usuário interativo.")
                  : t("O terminal executa como o serviço do agente Linux, normalmente com privilégios administrativos. Revise comandos com cuidado.")}
              </div>
            )}
            <button
              className="min-h-11 rounded-md bg-cyan-500 px-4 py-2.5 text-sm font-semibold text-slate-950 transition hover:bg-cyan-400 disabled:cursor-not-allowed disabled:opacity-50 sm:min-h-9 sm:py-2"
              type="submit"
              disabled={!canConnect}
            >
              {t("Conectar")}
            </button>
          </form>
          {contextMode === "user" ? (
            <div className="mt-3 space-y-2 text-xs leading-5 text-slate-400">
              {!userContextSupported ? <Alert variant="info">{t("Terminal como usuário exige agente na versão 0.1.17 ou superior. O modo SYSTEM continua disponível neste agente.")}</Alert> : null}
              <p>{t("A senha é usada apenas para iniciar esta sessão, não é salva pelo servidor ou pelo agente e precisa ser informada novamente em cada conexão.")}</p>
              {window.location.protocol !== "https:" ? (
                <p className="text-amber-200">{t("Atenção: esta interface está sem HTTPS; as credenciais podem ser expostas se a rede entre navegador, servidor e agente não for confiável.")}</p>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : null}
      <div
        ref={containerRef}
        className="min-h-0 flex-1 overflow-hidden rounded-xl border border-slate-800 bg-[#020617] p-1 shadow-inner"
        onClick={() => terminalRef.current?.focus()}
      />
    </div>
  );
}

export default function RemoteTerminalPage({ deviceId, shell }: { deviceId: string; shell: ShellName }) {
  const { t } = usePreferences();
  const [device, setDevice] = useState<Device | null>(null);
  const [terminalSupported, setTerminalSupported] = useState<boolean | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [connectionState, setConnectionState] = useState<TerminalConnectionState>("disconnected");
  const [terminalContext, setTerminalContext] = useState<{ mode: TerminalContextMode; username: string }>({ mode: "system", username: "" });
  const handlersRef = useRef<TerminalWorkspaceHandlers | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function loadDevice() {
      try {
        const [response, accessResponse] = await Promise.all([
          api<DeviceDetailResponse>(`/devices/${encodeURIComponent(deviceId)}`),
          api<DeviceRemoteAccessResponse>(`/devices/${encodeURIComponent(deviceId)}/remote-access`).catch(() => null),
        ]);
        if (!cancelled) {
          setDevice(response.device);
          setTerminalSupported(accessResponse?.access?.terminal?.supported ?? null);
          setError("");
        }
      } catch (cause) {
        if (!cancelled) {
          setError(cause instanceof Error ? cause.message : t("Não foi possível carregar o dispositivo."));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    }
    void loadDevice();
    return () => {
      cancelled = true;
    };
  }, [deviceId, t]);

  const originalTitleRef = useRef(document.title);

  useEffect(() => () => {
    document.title = originalTitleRef.current;
  }, []);

  useEffect(() => {
    document.title = device?.name ? `Terminal remoto - ${device.name} - Anducore DMC` : "Terminal remoto - Anducore DMC";
  }, [device?.name]);

  const supported = supportsRemoteOperationsOS(device?.os_type) && versionAtLeast(device?.agent_version, 0, 1, 14) && terminalSupported !== false;
  const effectiveShell = device && shellOptionsForOS(device.os_type).some((option) => option.value === shell) ? shell : defaultShellForOS(device?.os_type);
  const connectedOrConnecting = connectionState !== "disconnected";

  return (
    <div className="flex h-dvh flex-col overflow-hidden bg-slate-950 text-slate-100">
      <header className="flex shrink-0 flex-col gap-2.5 border-b border-slate-800 bg-slate-950/95 px-3 py-2.5 sm:flex-row sm:items-center sm:justify-between sm:px-5 sm:py-3">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
            <span className="text-sm font-semibold tracking-wide">Anducore DMC</span>
            <span className="text-xs uppercase tracking-[0.25em] text-slate-500">{t("Terminal remoto")}</span>
          </div>
          <div className="mt-1 truncate text-lg font-semibold">
            {device?.name ?? (loading ? t("Carregando dispositivo...") : t("Dispositivo remoto"))}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2 sm:gap-3">
          <span className="rounded-full border border-slate-700 px-3 py-1 text-xs text-slate-300">{effectiveShell}</span>
          <span className="max-w-64 truncate rounded-full border border-slate-700 px-3 py-1 text-xs text-slate-300">
            {terminalContext.mode === "user" ? `${t("usuário")}: ${terminalContext.username || "—"}` : device?.os_type?.toLowerCase() === "linux" ? t("serviço") : "SYSTEM"}
          </span>
          <span className={`inline-flex rounded-full border px-3 py-1 text-xs ${terminalStatusClasses(connectionState)}`}>{terminalStatusLabel(connectionState, t)}</span>
          <button
            className={`min-h-10 flex-1 basis-full rounded-lg px-4 py-2 text-sm font-semibold transition sm:flex-none sm:basis-auto ${connectedOrConnecting ? "border border-red-500/40 bg-red-500/10 text-red-200 hover:bg-red-500/20" : "bg-cyan-500 text-[#020617] hover:bg-cyan-400"}`}
            type="button"
            onClick={() => connectedOrConnecting ? handlersRef.current?.close() : handlersRef.current?.connect()}
            disabled={!device || !supported || device.status !== "online"}
          >
            {connectedOrConnecting ? t("Encerrar terminal") : t("Iniciar terminal")}
          </button>
        </div>
      </header>
      <main className="flex min-h-0 flex-1 flex-col p-3 sm:p-4">
        {error ? <div className="mb-3"><Alert variant="error">{error}</Alert></div> : null}
        {loading ? <div className="mb-3"><Alert variant="info">{t("Carregando detalhes do dispositivo...")}</Alert></div> : null}
        {device ? (
          <TerminalWorkspace
            device={device}
            shell={effectiveShell}
            supported={supported}
            platformSupported={terminalSupported !== false}
            handlersRef={handlersRef}
            onStateChange={setConnectionState}
            onContextChange={setTerminalContext}
          />
        ) : null}
      </main>
    </div>
  );
}
