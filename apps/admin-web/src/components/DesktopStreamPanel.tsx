import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device } from "../types";
import { versionAtLeast } from "./RemoteOperations";
import { Alert, Button } from "./ui";

// Painel de visualização remota contínua (streaming MJPEG por tiles, ADR 0003).
// O navegador recebe frames binários pelo WebSocket do servidor — formato
// [u32 jsonlen][json][payloads JPEG concatenados] — decodifica cada tile com
// createImageBitmap e monta o quadro em canvas. Nenhuma imagem é persistida.

interface StreamSession {
  id: string;
  state: string;
  error?: string;
  mechanism?: string;
  fps: number;
  quality: number;
  width?: number;
  height?: number;
  frames_relayed?: number;
  frames_dropped?: number;
  bytes_received?: number;
}

interface FrameTileMeta {
  x: number;
  y: number;
  w: number;
  h: number;
  len: number;
}

interface FrameMeta {
  seq: number;
  width: number;
  height: number;
  keyframe?: boolean;
  tiles: FrameTileMeta[];
  capture_ms: number;
  encode_ms: number;
}

type StreamPhase = "idle" | "starting" | "started" | "ended" | "failed";

function streamMechanismLabel(mechanism: string | undefined, t: (message: string) => string) {
  switch (mechanism) {
    case "windows_gdi_stream_helper":
      return t("Windows GDI contínuo na sessão interativa");
    case "linux_x11_stream_helper":
      return t("X11 nativo contínuo (sem dependências)");
    case "linux_portal_stream_helper":
      return t("Portal XDG contínuo (Wayland, modo degradado)");
    default:
      return mechanism || "—";
  }
}

function formatKbps(bytesPerSecond: number) {
  if (bytesPerSecond >= 1024 * 1024) {
    return `${(bytesPerSecond / (1024 * 1024)).toFixed(1)} MiB/s`;
  }
  return `${(bytesPerSecond / 1024).toFixed(0)} KiB/s`;
}

export function DesktopStreamPanel({ device }: { device: Device }) {
  const { t } = usePreferences();
  const supported = versionAtLeast(device.agent_version, 0, 4, 0);
  const [phase, setPhase] = useState<StreamPhase>("idle");
  const [streamError, setStreamError] = useState("");
  const [mechanism, setMechanism] = useState("");
  const [fpsTarget, setFpsTarget] = useState(5);
  const [quality, setQuality] = useState(75);
  const [stats, setStats] = useState({ fps: 0, kbps: 0, width: 0, height: 0, dropped: 0 });

  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const pcRef = useRef<RTCPeerConnection | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const codecRef = useRef<"jpeg-tiles" | "h264">("jpeg-tiles");
  const [codec, setCodec] = useState<"jpeg-tiles" | "h264">("jpeg-tiles");
  const streamRef = useRef<StreamSession | null>(null);
  const decodingRef = useRef(false);
  const pendingFrameRef = useRef<ArrayBuffer | null>(null);
  const statsRef = useRef({ frames: 0, bytes: 0, decodeMs: 0, decodeCount: 0, windowStart: 0 });

  const closeWebSocket = useCallback(() => {
    if (wsRef.current) {
      try {
        wsRef.current.close();
      } catch {
        // ignorado
      }
      wsRef.current = null;
    }
  }, []);

  const closePeerConnection = useCallback(() => {
    if (pcRef.current) {
      try {
        pcRef.current.close();
      } catch {
        // ignorado
      }
      pcRef.current = null;
    }
  }, []);

  const stopStream = useCallback(async () => {
    const stream = streamRef.current;
    closePeerConnection();
    closeWebSocket();
    if (stream) {
      try {
        await api(`/devices/${device.id}/desktop-streams/${stream.id}`, { method: "DELETE" });
      } catch {
        // a sessão pode já ter terminado; o estado visual reflete o fim de qualquer forma
      }
    }
    streamRef.current = null;
    setPhase((current) => (current === "starting" || current === "started" ? "ended" : current));
  }, [closePeerConnection, closeWebSocket, device.id]);

  // Encerramento da guia/recurso interrompe a sessão: captura contínua sem
  // observador não tem propósito nem autorização para continuar.
  useEffect(() => {
    return () => {
      const stream = streamRef.current;
      if (stream) {
        void api(`/devices/${device.id}/desktop-streams/${stream.id}`, { method: "DELETE" }).catch(() => undefined);
      }
      closeWebSocket();
      if (pcRef.current) {
        try {
          pcRef.current.close();
        } catch {
          // ignorado
        }
        pcRef.current = null;
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [device.id]);

  const renderFrame = useCallback(async (buffer: ArrayBuffer) => {
    const view = new DataView(buffer);
    if (buffer.byteLength < 4) {
      return;
    }
    const metaLength = view.getUint32(0, false);
    if (metaLength <= 0 || metaLength > 256 * 1024 || buffer.byteLength < 4 + metaLength) {
      return;
    }
    const meta: FrameMeta = JSON.parse(new TextDecoder().decode(new Uint8Array(buffer, 4, metaLength)));
    const canvas = canvasRef.current;
    if (!canvas) {
      return;
    }
    if (canvas.width !== meta.width || canvas.height !== meta.height) {
      canvas.width = meta.width;
      canvas.height = meta.height;
    }
    const context = canvas.getContext("2d");
    if (!context) {
      return;
    }
    const decodeStart = performance.now();
    let offset = 4 + metaLength;
    const tiles = meta.tiles.map((tile) => {
      const bytes = new Uint8Array(buffer, offset, tile.len);
      offset += tile.len;
      return { tile, bitmap: createImageBitmap(new Blob([bytes], { type: "image/jpeg" })) };
    });
    const decoded = await Promise.all(tiles.map((entry) => entry.bitmap));
    // O canvas pode ter sido dimensionado por frame mais novo enquanto
    // decodificava; descartar o desenho atrasado evita rasgo visual.
    if (canvas.width !== meta.width || canvas.height !== meta.height) {
      decoded.forEach((bitmap) => bitmap.close());
      return;
    }
    decoded.forEach((bitmap, index) => {
      const tile = tiles[index].tile;
      context.drawImage(bitmap, tile.x, tile.y, tile.w, tile.h);
      bitmap.close();
    });
    const decodeMs = performance.now() - decodeStart;
    const counters = statsRef.current;
    counters.frames += meta.tiles.length > 0 ? 1 : 0;
    counters.bytes += buffer.byteLength;
    counters.decodeMs += decodeMs;
    counters.decodeCount += 1;
    setStats((current) => ({ ...current, width: meta.width, height: meta.height }));
  }, []);

  const processFrameQueue = useCallback(async () => {
    if (decodingRef.current) {
      return;
    }
    decodingRef.current = true;
    try {
      while (pendingFrameRef.current) {
        const buffer = pendingFrameRef.current;
        pendingFrameRef.current = null;
        await renderFrame(buffer);
      }
    } finally {
      decodingRef.current = false;
    }
  }, [renderFrame]);

  // Janela de estatísticas de 5s: alimenta o painel e o controlador de
  // adaptação do servidor.
  useEffect(() => {
    if (phase !== "started") {
      return undefined;
    }
    const rtcBytesRef = { lastBytes: 0, lastAt: 0 };
    const interval = window.setInterval(() => {
      const now = performance.now();
      if (codecRef.current === "h264" && pcRef.current) {
        // No pipeline WebRTC as métricas reais do decode chegam pelo getStats
        // da própria RTCPeerConnection — mais fiéis que contagem de frames.
        const pc = pcRef.current;
        void pc.getStats().then((report) => {
          let measuredFPS = 0;
          let bytesReceived = 0;
          let width = 0;
          let height = 0;
          report.forEach((entry) => {
            if (entry.type === "inbound-rtp" && (entry as RTCInboundRtpStreamStats).kind === "video") {
              const inbound = entry as RTCInboundRtpStreamStats & { framesPerSecond?: number; frameWidth?: number; frameHeight?: number };
              measuredFPS = inbound.framesPerSecond || 0;
              bytesReceived = inbound.bytesReceived || 0;
              width = inbound.frameWidth || 0;
              height = inbound.frameHeight || 0;
            }
          });
          const elapsed = rtcBytesRef.lastAt > 0 ? (now - rtcBytesRef.lastAt) / 1000 : 5;
          const kbps = elapsed > 0 && bytesReceived >= rtcBytesRef.lastBytes
            ? (bytesReceived - rtcBytesRef.lastBytes) / elapsed
            : 0;
          rtcBytesRef.lastBytes = bytesReceived;
          rtcBytesRef.lastAt = now;
          setStats((current) => ({ ...current, fps: Math.round(measuredFPS * 10) / 10, kbps, width: width || current.width, height: height || current.height }));
          if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
            wsRef.current.send(JSON.stringify({ type: "stats", measured_fps: measuredFPS, decode_ms: 0 }));
          }
        }).catch(() => undefined);
        return;
      }
      const counters = statsRef.current;
      const elapsed = counters.windowStart > 0 ? (now - counters.windowStart) / 1000 : 5;
      const measuredFPS = elapsed > 0 ? counters.frames / elapsed : 0;
      const kbps = elapsed > 0 ? counters.bytes / elapsed : 0;
      const averageDecode = counters.decodeCount > 0 ? counters.decodeMs / counters.decodeCount : 0;
      setStats((current) => ({ ...current, fps: Math.round(measuredFPS * 10) / 10, kbps }));
      if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
        wsRef.current.send(JSON.stringify({ type: "stats", measured_fps: measuredFPS, decode_ms: averageDecode }));
      }
      statsRef.current = { frames: 0, bytes: 0, decodeMs: 0, decodeCount: 0, windowStart: now };
    }, 5000);
    statsRef.current.windowStart = performance.now();
    return () => window.clearInterval(interval);
  }, [phase]);

  const waitSocketOpen = useCallback((socket: WebSocket) => {
    return new Promise<void>((resolve, reject) => {
      if (socket.readyState === WebSocket.OPEN) {
        resolve();
        return;
      }
      socket.addEventListener("open", () => resolve(), { once: true });
      socket.addEventListener("error", () => reject(new Error("websocket")), { once: true });
    });
  }, []);

  // Anexo WebRTC: sinalização JSON pelo WebSocket dedicado do servidor, com
  // ICE trickle nas duas direções. A mídia chega por RTP/UDP direto do
  // servidor até o navegador, com decode por hardware.
  const attachRTCViewer = useCallback(async (stream: StreamSession) => {
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/devices/${device.id}/desktop-streams/${stream.id}/rtc`);
    wsRef.current = socket;

    const pc = new RTCPeerConnection({ iceServers: [] });
    pcRef.current = pc;

    pc.ontrack = (event) => {
      const video = videoRef.current;
      if (video) {
        video.srcObject = event.streams[0];
        void video.play().catch(() => undefined);
      }
    };
    pc.onicecandidate = (event) => {
      if (event.candidate && socket.readyState === WebSocket.OPEN) {
        socket.send(JSON.stringify({ type: "ice", candidate: event.candidate.toJSON() }));
      }
    };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === "failed") {
        setStreamError(t("A conexão de vídeo com o servidor falhou. Verifique se a porta UDP de WebRTC está acessível."));
        setPhase((current) => (current === "starting" || current === "started" ? "failed" : current));
      }
    };

    socket.onmessage = (event) => {
      if (typeof event.data !== "string") {
        return;
      }
      try {
        const message = JSON.parse(event.data);
        if (message.type === "answer" && message.sdp) {
          void pc.setRemoteDescription({ type: "answer", sdp: message.sdp }).catch(() => undefined);
        } else if (message.type === "ice" && message.candidate) {
          void pc.addIceCandidate(message.candidate).catch(() => undefined);
        } else if (message.type === "state") {
          if (message.mechanism) {
            setMechanism(message.mechanism);
          }
          if (message.state === "started") {
            setPhase("started");
          } else if (message.state === "ended" || message.state === "failed") {
            setPhase(message.state);
            setStreamError(message.error || "");
            closeWebSocket();
          }
        } else if (message.type === "error") {
          setPhase("failed");
          setStreamError(message.error || t("Falha na sessão de vídeo."));
        }
      } catch {
        // mensagem inválida é ignorada
      }
    };
    socket.onclose = () => {
      setPhase((current) => {
        if (current === "starting" || current === "started") {
          return "ended";
        }
        return current;
      });
    };
    socket.onerror = () => {
      setStreamError(t("Falha na conexão do visualizador com o servidor."));
    };

    await waitSocketOpen(socket);
    pc.addTransceiver("video", { direction: "recvonly" });
    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);
    socket.send(JSON.stringify({ type: "offer", sdp: pc.localDescription?.sdp || "" }));
  }, [closeWebSocket, device.id, t, waitSocketOpen]);

  const startStream = useCallback(async () => {
    setStreamError("");
    setPhase("starting");
    try {
      // Codec preferido: H.264/WebRTC em dispositivos Windows com agente
      // 0.5.0+, decodificado por hardware no navegador. Qualquer recusa cai
      // para o pipeline de tiles JPEG, que continua universal.
      const h264Capable = versionAtLeast(device.agent_version, 0, 5, 0)
        && /windows/i.test(device.os_type || "")
        && typeof RTCPeerConnection !== "undefined";
      const bitrateForQuality = (value: number) => (value >= 85 ? 4000 : value >= 70 ? 1500 : 600);

      let stream: StreamSession | null = null;
      let usedCodec: "jpeg-tiles" | "h264" = "jpeg-tiles";
      if (h264Capable) {
        try {
          const response = await api<{ stream: StreamSession }>(`/devices/${device.id}/desktop-streams`, {
            method: "POST",
            body: { fps: fpsTarget, quality, method: "auto", codec: "h264", bitrate_kbps: bitrateForQuality(quality) },
          });
          stream = response.stream;
          usedCodec = "h264";
        } catch {
          // recusa do servidor/agente cai no pipeline universal abaixo
        }
      }
      if (!stream) {
        const response = await api<{ stream: StreamSession }>(`/devices/${device.id}/desktop-streams`, {
          method: "POST",
          body: { fps: fpsTarget, quality, method: "auto" },
        });
        stream = response.stream;
      }
      streamRef.current = stream;
      codecRef.current = usedCodec;
      setCodec(usedCodec);

      if (usedCodec === "h264") {
        await attachRTCViewer(stream);
        return;
      }

      const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
      const socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/devices/${device.id}/desktop-streams/${stream.id}/ws`);
      socket.binaryType = "arraybuffer";
      wsRef.current = socket;

      socket.onmessage = (event) => {
        if (typeof event.data === "string") {
          try {
            const message = JSON.parse(event.data);
            if (message.type === "state") {
              if (message.mechanism) {
                setMechanism(message.mechanism);
              }
              if (message.state === "started") {
                setPhase("started");
              } else if (message.state === "ended" || message.state === "failed") {
                setPhase(message.state);
                setStreamError(message.error || "");
                closeWebSocket();
              }
            }
          } catch {
            // mensagem de controle inválida é ignorada
          }
          return;
        }
        // Frame binário: somente o mais recente interessa; frames antigos são
        // descartados se a decodificação anterior ainda estiver em curso.
        pendingFrameRef.current = event.data as ArrayBuffer;
        void processFrameQueue();
      };
      socket.onclose = () => {
        setPhase((current) => {
          if (current === "starting" || current === "started") {
            return "ended";
          }
          return current;
        });
      };
      socket.onerror = () => {
        setStreamError(t("Falha na conexão do visualizador com o servidor."));
      };
    } catch (error) {
      setPhase("failed");
      setStreamError(error instanceof Error ? error.message : t("Não foi possível iniciar a visualização remota."));
    }
  }, [attachRTCViewer, closeWebSocket, device.agent_version, device.id, device.os_type, fpsTarget, processFrameQueue, quality, t]);

  const adjustQuality = useCallback((newFPS: number, newQuality: number) => {
    setFpsTarget(newFPS);
    setQuality(newQuality);
    if (wsRef.current && wsRef.current.readyState === WebSocket.OPEN) {
      const message: Record<string, number | string> = { type: "set_params", fps: newFPS, quality: newQuality };
      if (codecRef.current === "h264") {
        // No H.264 a qualidade visual é função do bitrate do encoder, não de
        // um parâmetro JPEG — os presets são mapeados para kbps.
        message.bitrate_kbps = newQuality >= 85 ? 4000 : newQuality >= 70 ? 1500 : 600;
      }
      wsRef.current.send(JSON.stringify(message));
    }
  }, []);

  const enterFullscreen = useCallback(() => {
    if (containerRef.current) {
      void containerRef.current.requestFullscreen?.();
    }
  }, []);

  if (!supported) {
    return (
      <Alert variant="info">
        {t("A visualização remota contínua exige agente na versão 0.4.0 ou superior. Atualize o agente deste dispositivo para usar o recurso.")}
      </Alert>
    );
  }

  const active = phase === "starting" || phase === "started";

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 p-4">
      <div className="flex flex-wrap items-center gap-3">
        {active ? (
          <Button variant="danger" onClick={() => void stopStream()}>
            {t("Encerrar visualização")}
          </Button>
        ) : (
          <Button variant="primary" onClick={() => void startStream()}>
            {t("Iniciar visualização remota")}
          </Button>
        )}
        <label className="flex items-center gap-2 text-sm text-slate-300">
          {t("Taxa de quadros")}
          <select
            className="rounded border border-slate-700 bg-slate-900 px-2 py-1 text-sm"
            value={fpsTarget}
            onChange={(event) => adjustQuality(Number(event.target.value), quality)}
            disabled={false}
          >
            {(codec === "h264" ? [5, 10, 15, 24, 30] : [2, 5, 8, 12]).map((fps) => (
              <option key={fps} value={fps}>{fps} fps</option>
            ))}
          </select>
        </label>
        <label className="flex items-center gap-2 text-sm text-slate-300">
          {t("Qualidade")}
          <select
            className="rounded border border-slate-700 bg-slate-900 px-2 py-1 text-sm"
            value={quality}
            onChange={(event) => adjustQuality(fpsTarget, Number(event.target.value))}
          >
            <option value={55}>{t("Econômica")}</option>
            <option value={70}>{t("Equilibrada")}</option>
            <option value={85}>{t("Nítida")}</option>
          </select>
        </label>
        {phase === "started" ? (
          <Button variant="secondary" onClick={enterFullscreen}>
            {t("Tela cheia")}
          </Button>
        ) : null}
        <div className="ms-auto flex items-center gap-4 text-xs text-slate-400">
          {phase === "started" ? (
            <>
              <span>{stats.width}×{stats.height}</span>
              <span>{stats.fps} fps</span>
              <span>{formatKbps(stats.kbps)}</span>
              <span title={t("Mecanismo de captura")}>{streamMechanismLabel(mechanism, t)}</span>
            </>
          ) : null}
        </div>
      </div>

      {phase === "starting" ? (
        <Alert variant="info">{t("Iniciando a sessão de visualização remota. Dependendo da política de consentimento, o usuário local pode precisar autorizar no dispositivo.")}</Alert>
      ) : null}
      {phase === "failed" && streamError ? (
        <Alert variant="error">{streamError}</Alert>
      ) : null}
      {phase === "ended" ? (
        <Alert variant="info">{t("Sessão de visualização encerrada.")}</Alert>
      ) : null}

      <div
        ref={containerRef}
        className="flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-lg border border-slate-800 bg-black"
      >
        {active || phase === "ended" ? (
          codec === "h264" ? (
            <video ref={videoRef} className="max-h-full max-w-full object-contain" autoPlay playsInline muted />
          ) : (
            <canvas ref={canvasRef} className="max-h-full max-w-full object-contain" />
          )
        ) : (
          <div className="p-8 text-center text-sm text-slate-500">
            {t("A visualização remota exibe a área de trabalho do dispositivo em tempo real, somente leitura nesta etapa. Nenhuma imagem é gravada no servidor ou no navegador.")}
          </div>
        )}
      </div>
    </div>
  );
}
