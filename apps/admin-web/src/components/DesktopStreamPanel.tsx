import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, ApiError, downloadDeviceRdpFile, saveBlobDownload } from "../lib/api";
import { usePreferences } from "../lib/preferences";
import type { Device, DeviceDisplay, DeviceInventory, DeviceUserSessionsReport } from "../types";
import DesktopCaptureButton from "./DesktopCaptureButton";
import { versionAtLeast } from "./RemoteOperations";
import { Icon } from "./icons";
import { Alert, Button, Menu, MenuItem, MenuSeparator } from "./ui";

// Painel de visualização remota contínua (streaming MJPEG por tiles, ADR 0003).
// O navegador recebe frames binários pelo WebSocket do servidor — formato
// [u32 jsonlen][json][payloads JPEG concatenados] — decodifica cada tile com
// createImageBitmap e monta o quadro em canvas. Nenhuma imagem é persistida.

interface StreamSession {
  id: string;
  state: string;
  error?: string;
  mechanism?: string;
  codec?: string;
  fps: number;
  quality: number;
  width?: number;
  height?: number;
  frames_relayed?: number;
  frames_dropped?: number;
  bytes_received?: number;
  monitor_selection?: string;
  session_selection?: string;
  viewers_count?: number;
  owner_name?: string;
  control_mode?: string;
  controller_name?: string;
  mine?: boolean;
}

// Observador listado no roster multi-visualizador distribuído pelo
// servidor — uma entrada por usuário (abas repetidas são agregadas).
interface ViewerRosterEntry {
  name: string;
  controlling: boolean;
  self: boolean;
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

// Monitor vivo reportado pelo agente no estado started da sessão — permite
// oferecer seleção individual mesmo quando o inventário do dispositivo está
// desatualizado (campos device_name/position chegaram só na 0.7.8).
interface StreamMonitorInfo {
  device_name?: string;
  name?: string;
  x?: number;
  y?: number;
  width?: number;
  height?: number;
  primary?: boolean;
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

interface MonitorOption {
  value: string;
  label: string;
  description?: string;
}

function displayDimensions(display: DeviceDisplay) {
  return display.resolutionWidth && display.resolutionHeight ? `${display.resolutionWidth}×${display.resolutionHeight}` : "";
}

function displayScale(display: DeviceDisplay) {
  return display.scalePercent ? `${display.scalePercent}%` : "";
}

function displayOptionLabel(display: DeviceDisplay, index: number, t: (message: string) => string) {
  const parts = [
    `${index + 1}. ${display.name || display.deviceName || t("Monitor")}`,
    displayDimensions(display),
    displayScale(display),
    display.primary ? t("primário") : "",
  ].filter(Boolean);
  return parts.join(" · ");
}

function monitorInventoryBounds(displays: DeviceDisplay[]) {
  if (!displays.length) {
    return null;
  }
  const minX = Math.min(...displays.map((display) => display.positionX ?? 0));
  const minY = Math.min(...displays.map((display) => display.positionY ?? 0));
  const maxX = Math.max(...displays.map((display) => (display.positionX ?? 0) + (display.resolutionWidth ?? 0)));
  const maxY = Math.max(...displays.map((display) => (display.positionY ?? 0) + (display.resolutionHeight ?? 0)));
  if (maxX <= minX || maxY <= minY) {
    return null;
  }
  return { width: maxX - minX, height: maxY - minY };
}

// Formas vetoriais do cursor sobrepostas ao vídeo. O contorno branco com
// preenchimento escuro garante contraste sobre qualquer conteúdo, mesmo
// critério dos cursores nativos do Windows.
const CURSOR_SHAPES: Record<string, { svg: string; hotspot: [number, number] }> = {
  arrow: {
    svg: '<svg viewBox="0 0 16 24" width="100%" height="100%"><path d="M1 1 L1 18.5 L5.2 14.8 L7.8 21.5 L10.5 20.3 L7.9 13.7 L13 13.5 Z" fill="#111" stroke="#fff" stroke-width="1.2"/></svg>',
    hotspot: [0, 0],
  },
  ibeam: {
    svg: '<svg viewBox="0 0 8 20" width="100%" height="100%"><path d="M1.5 1.5 L6.5 1.5 M4 1.5 L4 18.5 M1.5 18.5 L6.5 18.5" stroke="#fff" stroke-width="2.6" fill="none"/><path d="M1.5 1.5 L6.5 1.5 M4 1.5 L4 18.5 M1.5 18.5 L6.5 18.5" stroke="#111" stroke-width="1.2" fill="none"/></svg>',
    hotspot: [4, 10],
  },
  hand: {
    svg: '<svg viewBox="0 0 16 20" width="100%" height="100%"><path d="M6 1.5 C6 0.5 8 0.5 8 1.5 L8 8 L9 6.5 L10 8.5 L11 7 L12 9 L13 8.5 L13.5 13 C13.5 17 11 19 8 19 C5 19 3.5 17 2.5 14 L1.5 10.5 C1 9 3 8.5 3.6 9.7 L4.5 11.5 L4.5 1.5 Z" fill="#111" stroke="#fff" stroke-width="1" transform="translate(1,0)"/></svg>',
    hotspot: [6, 1],
  },
  wait: {
    svg: '<svg viewBox="0 0 16 20" width="100%" height="100%"><circle cx="8" cy="10" r="6.5" fill="none" stroke="#fff" stroke-width="2.8"/><circle cx="8" cy="10" r="6.5" fill="none" stroke="#111" stroke-width="1.4" stroke-dasharray="10 6"/></svg>',
    hotspot: [8, 10],
  },
  cross: {
    svg: '<svg viewBox="0 0 20 20" width="100%" height="100%"><path d="M10 1 L10 19 M1 10 L19 10" stroke="#fff" stroke-width="3" /><path d="M10 1 L10 19 M1 10 L19 10" stroke="#111" stroke-width="1.4"/></svg>',
    hotspot: [10, 10],
  },
  no: {
    svg: '<svg viewBox="0 0 20 20" width="100%" height="100%"><circle cx="10" cy="10" r="7" fill="none" stroke="#fff" stroke-width="3.4"/><circle cx="10" cy="10" r="7" fill="none" stroke="#111" stroke-width="1.8"/><path d="M5 5 L15 15" stroke="#fff" stroke-width="3.4"/><path d="M5 5 L15 15" stroke="#111" stroke-width="1.8"/></svg>',
    hotspot: [10, 10],
  },
};
CURSOR_SHAPES.size_we = CURSOR_SHAPES.arrow;
CURSOR_SHAPES.size_ns = CURSOR_SHAPES.arrow;
CURSOR_SHAPES.size_nwse = CURSOR_SHAPES.arrow;
CURSOR_SHAPES.size_nesw = CURSOR_SHAPES.arrow;
CURSOR_SHAPES.size_all = CURSOR_SHAPES.arrow;
CURSOR_SHAPES.wait_app = CURSOR_SHAPES.wait;
CURSOR_SHAPES.help = CURSOR_SHAPES.arrow;

// Cache de formas reais de cursor rasterizadas no agente, indexado por
// shape_id. Os pixels RGBA chegam uma única vez por sessão (base64) e viram
// data URL reutilizável; posições seguintes carregam só o identificador.
interface CursorImageEntry {
  url: string;
  width: number;
  height: number;
  hotX: number;
  hotY: number;
}
const cursorImageCache = new Map<string, CursorImageEntry>();

function rasterizeCursorImage(
  shapeId: string,
  rgbaBase64: string,
  width: number,
  height: number,
  hotX: number,
  hotY: number,
) {
  if (cursorImageCache.has(shapeId) || width <= 0 || height <= 0) {
    return;
  }
  try {
    const binary = atob(rgbaBase64);
    const bytes = new Uint8ClampedArray(binary.length);
    for (let i = 0; i < binary.length; i++) {
      bytes[i] = binary.charCodeAt(i);
    }
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      return;
    }
    ctx.putImageData(new ImageData(bytes, width, height), 0, 0);
    cursorImageCache.set(shapeId, { url: canvas.toDataURL(), width, height, hotX, hotY });
  } catch {
    // forma inválida simplesmente cai no fallback vetorial
  }
}

// updateCursorOverlay posiciona o cursor remoto sobre o vídeo com a matemática
// do object-fit: contain — manipulação direta de DOM porque as atualizações
// chegam a ~30Hz e não devem passar pelo ciclo de render do React.
function updateCursorOverlay(
  video: HTMLElement | null,
  intrinsicW: number,
  intrinsicH: number,
  cursorEl: HTMLDivElement | null,
  message: {
    x?: number; y?: number; visible?: boolean; shape?: string;
    shapeId?: string; shapeRgba?: string; shapeWidth?: number; shapeHeight?: number;
    hotspotX?: number; hotspotY?: number; desktopWidth?: number; desktopHeight?: number;
  },
) {
  if (!video || !cursorEl) {
    return;
  }
  if (!message.visible) {
    cursorEl.style.display = "none";
    return;
  }
  const vw = intrinsicW;
  const vh = intrinsicH;
  const cw = video.clientWidth;
  const ch = video.clientHeight;
  if (!vw || !vh || !cw || !ch) {
    return;
  }
  const scale = Math.min(cw / vw, ch / vh);
  const drawnW = vw * scale;
  const drawnH = vh * scale;
  // offsetLeft/offsetTop posicionam o elemento de vídeo dentro do wrapper
  // relativo; a matemática do object-fit adiciona o letterboxing interno.
  const offX = video.offsetLeft + (cw - drawnW) / 2;
  const offY = video.offsetTop + (ch - drawnH) / 2;

  if (message.shapeId && message.shapeRgba) {
    rasterizeCursorImage(
      message.shapeId, message.shapeRgba,
      message.shapeWidth || 0, message.shapeHeight || 0,
      message.hotspotX || 0, message.hotspotY || 0,
    );
  }
  const entry = message.shapeId ? cursorImageCache.get(message.shapeId) : undefined;

  // Escala total: coordenadas do cursor vêm em pixels do desktop virtual; a
  // captura pode ser reescalada para a resolução do vídeo, que por sua vez é
  // reescalada para o tamanho CSS do elemento.
  const desktopW = message.desktopWidth || vw;
  const totalScale = scale * (vw / desktopW);

  if (entry) {
    const key = `img:${message.shapeId}`;
    if (cursorEl.dataset.shape !== key) {
      cursorEl.innerHTML = `<img src="${entry.url}" width="100%" height="100%" style="display:block;image-rendering:auto" alt=""/>`;
      cursorEl.dataset.shape = key;
    }
    const w = Math.max(4, entry.width * totalScale);
    const h = Math.max(4, entry.height * totalScale);
    cursorEl.style.width = `${w}px`;
    cursorEl.style.height = `${h}px`;
    const px = offX + (message.x || 0) * totalScale - entry.hotX * totalScale;
    const py = offY + (message.y || 0) * totalScale - entry.hotY * totalScale;
    cursorEl.style.transform = `translate(${px}px, ${py}px)`;
    cursorEl.style.display = "block";
    return;
  }

  // Fallback vetorial para quando a imagem real ainda não chegou ou falhou.
  const shape = CURSOR_SHAPES[message.shape || "arrow"] || CURSOR_SHAPES.arrow;
  if (cursorEl.dataset.shape !== (message.shape || "arrow")) {
    cursorEl.innerHTML = shape.svg;
    cursorEl.dataset.shape = message.shape || "arrow";
  }
  const size = Math.max(16, 24 * scale);
  cursorEl.style.width = `${size}px`;
  cursorEl.style.height = `${size * 1.4}px`;
  const px = offX + (message.x || 0) * totalScale - shape.hotspot[0] * (size / 16) * 0.5;
  const py = offY + (message.y || 0) * totalScale - shape.hotspot[1] * (size / 16) * 0.5;
  cursorEl.style.transform = `translate(${px}px, ${py}px)`;
  cursorEl.style.display = "block";
}

// Mapeamento de teclas do navegador (e.code, posição física) para scan codes
// PS/2 set 1 — a representação correta para input remoto: independente do
// layout de teclado de origem e destino, a tecla física pressionada pelo
// operador é interpretada pelo layout da máquina remota. extended marca os
// códigos com prefixo E0 (setas, modificadores direitos, teclas de navegação).
const SCAN_CODES: Record<string, { code: number; extended: boolean }> = (() => {
  const table: Record<string, { code: number; extended: boolean }> = {};
  const plain: Record<string, number> = {
    Escape: 1, Digit1: 2, Digit2: 3, Digit3: 4, Digit4: 5, Digit5: 6, Digit6: 7, Digit7: 8,
    Digit8: 9, Digit9: 10, Digit0: 11, Minus: 12, Equal: 13, Backspace: 14,
    Tab: 15, KeyQ: 16, KeyW: 17, KeyE: 18, KeyR: 19, KeyT: 20, KeyY: 21, KeyU: 22, KeyI: 23,
    KeyO: 24, KeyP: 25, BracketLeft: 26, BracketRight: 27, Enter: 28,
    ControlLeft: 29, KeyA: 30, KeyS: 31, KeyD: 32, KeyF: 33, KeyG: 34, KeyH: 35, KeyJ: 36,
    KeyK: 37, KeyL: 38, Semicolon: 39, Quote: 40, Backquote: 41,
    ShiftLeft: 42, Backslash: 43, KeyZ: 44, KeyX: 45, KeyC: 46, KeyV: 47, KeyB: 48, KeyN: 49,
    KeyM: 50, Comma: 51, Period: 52, Slash: 53, ShiftRight: 54, NumpadMultiply: 55,
    AltLeft: 56, Space: 57, CapsLock: 58,
    F1: 59, F2: 60, F3: 61, F4: 62, F5: 63, F6: 64, F7: 65, F8: 66, F9: 67, F10: 68,
    NumLock: 69, ScrollLock: 70,
    Numpad7: 71, Numpad8: 72, Numpad9: 73, NumpadSubtract: 74,
    Numpad4: 75, Numpad5: 76, Numpad6: 77, NumpadAdd: 78,
    Numpad1: 79, Numpad2: 80, Numpad3: 81, Numpad0: 82, NumpadDecimal: 83,
    IntlBackslash: 86, F11: 87, F12: 88,
    PrintScreen: 55, Pause: 69,
  };
  for (const [key, code] of Object.entries(plain)) {
    table[key] = { code, extended: false };
  }
  const extended: Record<string, number> = {
    ControlRight: 29, AltRight: 56, NumpadEnter: 28, NumpadDivide: 53,
    ArrowUp: 72, ArrowDown: 80, ArrowLeft: 75, ArrowRight: 77,
    Home: 71, End: 79, PageUp: 73, PageDown: 81, Insert: 82, Delete: 83,
    MetaLeft: 91, MetaRight: 92, ContextMenu: 93,
  };
  for (const [key, code] of Object.entries(extended)) {
    table[key] = { code, extended: true };
  }
  return table;
})();

// videoFraction converte coordenadas de cliente em fração [0,1] da imagem de
// vídeo entregue, invertendo a matemática do object-fit: contain — o inverso
// exato do que o overlay de cursor usa na direção oposta. Retorna null fora
// da área desenhada (letterbox não é pixel remoto).
function containFraction(el: HTMLElement, vw: number, vh: number, clientX: number, clientY: number): { x: number; y: number } | null {
  const cw = el.clientWidth;
  const ch = el.clientHeight;
  if (!vw || !vh || !cw || !ch) {
    return null;
  }
  const rect = el.getBoundingClientRect();
  const scale = Math.min(cw / vw, ch / vh);
  const drawnW = vw * scale;
  const drawnH = vh * scale;
  const offX = rect.left + (cw - drawnW) / 2;
  const offY = rect.top + (ch - drawnH) / 2;
  const x = (clientX - offX) / drawnW;
  const y = (clientY - offY) / drawnH;
  if (x < 0 || x > 1 || y < 0 || y > 1) {
    return null;
  }
  return { x, y };
}

export function DesktopStreamPanel({ device, isAdmin = false, inventory = null, userSessions = null }: { device: Device; isAdmin?: boolean; inventory?: DeviceInventory | null; userSessions?: DeviceUserSessionsReport | null }) {
  const { t } = usePreferences();
  const supported = versionAtLeast(device.agent_version, 0, 4, 0);
  const [phase, setPhase] = useState<StreamPhase>("idle");
  // Etapa do estabelecimento exibida no indicador de carregamento: primeiro
  // a sessão é pedida ao agente (espera de consentimento inclusa), depois o
  // canal de vídeo é negociado (WebRTC ou WebSocket de tiles).
  const [connectStep, setConnectStep] = useState<"session" | "channel">("session");
  const [streamError, setStreamError] = useState("");
  const [mechanism, setMechanism] = useState("");
  const [fpsTarget, setFpsTarget] = useState(15);
  const [quality, setQuality] = useState(75);
  const [stats, setStats] = useState({ fps: 0, kbps: 0, width: 0, height: 0, dropped: 0 });
  // Controle remoto de mouse/teclado: desabilitado por padrão em toda sessão
  // nova — o operador habilita conscientemente e a transição é auditada no
  // servidor. O ref espelha o estado para uso em handlers de eventos sem
  // re-registrar listeners a cada transição.
  const [controlEnabled, setControlEnabled] = useState(false);
  // Controles avançados de sessão (agente 0.9.1+): bloqueio de input local,
  // cortina de privacidade e áudio do sistema opt-in — cada transição é
  // auditada no servidor e tem failsafe de timeout no dispositivo.
  const [inputBlocked, setInputBlocked] = useState(false);
  const [blockUntilMs, setBlockUntilMs] = useState(0);
  const [blockTimeoutSel, setBlockTimeoutSel] = useState(300);
  const [privacyCurtain, setPrivacyCurtain] = useState(false);
  const [audioOn, setAudioOn] = useState(false);
  const audioCtxRef = useRef<AudioContext | null>(null);
  const audioNextRef = useRef(0);
  const [monitorSelection, setMonitorSelection] = useState("primary");
  const monitorSelectionRef = useRef("primary");
  const [sessionSelection, setSessionSelection] = useState("");
  const sessionSelectionRef = useRef("");
  // Multi-visualizador e arbitragem de controle (0.9.2+): sessões vivas do
  // dispositivo para entrar como observador, modo de controle escolhido na
  // criação, roster distribuído pelo servidor e os dois estados da cessão —
  // o meu pedido aguardando resposta e o pedido que eu devo responder.
  const [existingStreams, setExistingStreams] = useState<StreamSession[]>([]);
  const [controlMode, setControlMode] = useState<"shared" | "exclusive">("shared");
  const [sessionControlMode, setSessionControlMode] = useState("shared");
  const [controllerName, setControllerName] = useState("");
  const [viewers, setViewers] = useState<ViewerRosterEntry[]>([]);
  const [pendingController, setPendingController] = useState("");
  const pendingControllerRef = useRef("");
  const [incomingRequest, setIncomingRequest] = useState("");
  const [streamMine, setStreamMine] = useState(true);

  const windowsDevice = /windows/i.test(device.os_type || "");
  const linuxDevice = /linux/i.test(device.os_type || "");
  // Controle X11/XTEST e seleção de monitor RandR existem no agente Linux
  // 0.8.5+; sessões Wayland sequer produzem streaming nesta etapa.
  const linuxControlCapable = linuxDevice && versionAtLeast(device.agent_version, 0, 8, 5);
  const monitorCapable = (windowsDevice && versionAtLeast(device.agent_version, 0, 7, 8)) || linuxControlCapable;
  // Seleção explícita de sessão WTS (hosts multi-sessão/RDS): o agente honra
  // session_selection a partir da 0.8.9; abaixo dela abriria a sessão
  // automática ignorando a escolha — o servidor também recusa com 409.
  const sessionCapable = windowsDevice && versionAtLeast(device.agent_version, 0, 8, 9);
  // Controles de sessão (bloqueio de input local, cortina, áudio): agente
  // 0.9.1+; no Linux o servidor ainda exige mecanismo X11 no backend.
  const sessionControlsCapable = versionAtLeast(device.agent_version, 0, 9, 1) && (windowsDevice || linuxDevice);
  const [liveMonitors, setLiveMonitors] = useState<DeviceDisplay[]>([]);
  const inventoriedDisplays = useMemo(() => {
    const displays = (inventory?.displays || []).filter((display) => display.deviceName);
    return [...displays].sort((left, right) => {
      const y = (left.positionY ?? 0) - (right.positionY ?? 0);
      return y !== 0 ? y : (left.positionX ?? 0) - (right.positionX ?? 0);
    });
  }, [inventory?.displays]);
  // Topologia conhecida: inventário cacheado enriquecido com a lista viva
  // que o agente publica no estado started da sessão (0.8.10+). O merge por
  // deviceName cobre dispositivos cujo inventário é antigo ou está vazio.
  const knownDisplays = useMemo(() => {
    if (!liveMonitors.length) {
      return inventoriedDisplays;
    }
    const merged = new Map<string, DeviceDisplay>();
    inventoriedDisplays.forEach((display) => {
      if (display.deviceName) {
        merged.set(display.deviceName, display);
      }
    });
    liveMonitors.forEach((display) => {
      if (display.deviceName) {
        merged.set(display.deviceName, display);
      }
    });
    return [...merged.values()].sort((left, right) => {
      const y = (left.positionY ?? 0) - (right.positionY ?? 0);
      if (y !== 0) {
        return y;
      }
      const x = (left.positionX ?? 0) - (right.positionX ?? 0);
      return x !== 0 ? x : (left.deviceName ?? "").localeCompare(right.deviceName ?? "");
    });
  }, [inventoriedDisplays, liveMonitors]);
  const applyLiveMonitors = useCallback((monitors: unknown) => {
    if (!Array.isArray(monitors)) {
      return;
    }
    const mapped = monitors
      .map((monitor): DeviceDisplay | null => {
        const row = monitor as StreamMonitorInfo;
        if (!row?.device_name) {
          return null;
        }
        return {
          deviceName: row.device_name, name: row.name,
          positionX: row.x ?? 0, positionY: row.y ?? 0,
          resolutionWidth: row.width ?? 0, resolutionHeight: row.height ?? 0,
          primary: !!row.primary, state: "connected",
        };
      })
      .filter((display): display is DeviceDisplay => display !== null);
    if (mapped.length) {
      setLiveMonitors(mapped);
    }
  }, []);
  const monitorOptions = useMemo<MonitorOption[]>(() => {
    const primary = knownDisplays.find((display) => display.primary);
    const primaryDetails = primary ? [displayDimensions(primary), displayScale(primary)].filter(Boolean).join(" · ") : "";
    const options: MonitorOption[] = [{
      value: "primary",
      label: primaryDetails ? `${t("Monitor primário")} · ${primaryDetails}` : t("Monitor primário"),
      description: primary?.deviceName,
    }];
    knownDisplays.forEach((display, index) => {
      if (!display.deviceName) {
        return;
      }
      options.push({
        value: display.deviceName,
        label: displayOptionLabel(display, index, t),
        description: display.deviceName,
      });
    });
    // O modo all não depende do inventário detalhado: a área virtual é
    // resolvida pelo próprio agente. Ele continua oferecido quando o
    // inventário ainda não chegou ou veio de antes da atualização do agente.
    if (knownDisplays.length !== 1) {
      const bounds = monitorInventoryBounds(knownDisplays);
      options.push({
        value: "all",
        label: bounds ? `${t("Todos os monitores")} · ${bounds.width}×${bounds.height}` : t("Todos os monitores"),
      });
    }
    return options;
  }, [knownDisplays, t]);

  const sessionOptions = useMemo<MonitorOption[]>(() => {
    const options: MonitorOption[] = [{ value: "", label: t("Automática (console)") }];
    (userSessions?.sessions ?? []).forEach((session) => {
      if (session.state !== "active" || !session.sessionId) {
        return;
      }
      const principal = [session.domain, session.username].filter(Boolean).join("\\");
      const kind = session.sessionType === "console" ? t("console")
        : session.sessionType === "rdp" ? t("RDP")
        : session.sessionType || "";
      options.push({
        value: session.sessionId,
        label: `${principal || t("Sessão")} · ${t("sessão")} ${session.sessionId}${kind ? ` · ${kind}` : ""}`,
      });
    });
    // Criação de sessão nova: o mecanismo legítimo em hosts multi-sessão é o
    // próprio logon RDP — a opção dispara o arquivo de conexão e a sessão
    // recém-criada aparece neste mesmo seletor após a autenticação.
    options.push({ value: "__rdp_new", label: t("Nova sessão via RDP…") });
    return options;
  }, [userSessions?.sessions, t]);

  const selectMonitor = useCallback((value: string) => {
    monitorSelectionRef.current = value;
    setMonitorSelection(value);
  }, []);

  const requestRdpConnection = useCallback(async () => {
    try {
      const file = await downloadDeviceRdpFile(device.id);
      const content = await file.blob.text();
      // No companion app o arquivo abre direto no cliente RDP local, sem
      // passar pela pasta de downloads do navegador.
      const companion = (window as Window & { __DMC_COMPANION__?: { openRdp?: (name: string, content: string) => Promise<boolean> } }).__DMC_COMPANION__;
      if (companion?.openRdp && await companion.openRdp(file.filename, content)) {
        setStreamNotice(t("Conexão RDP aberta no cliente local. As credenciais são pedidas no seu computador e não passam pelo servidor."));
        return;
      }
      saveBlobDownload(file.blob, file.filename);
      setStreamNotice(t("Arquivo de conexão RDP gerado para ") + file.address + t(" — abra-o para iniciar o cliente RDP local. As credenciais são pedidas no seu computador e não passam pelo servidor. Em hosts multi-sessão o logon cria uma sessão nova que aparece no seletor Sessão; em estações de trabalho o Windows pode desconectar a sessão do console."));
    } catch (error) {
      setStreamError(error instanceof Error ? error.message : t("Não foi possível gerar o arquivo de conexão RDP."));
    }
  }, [device.id, t]);

  const selectSession = useCallback((value: string) => {
    if (value === "__rdp_new") {
      void requestRdpConnection();
      return;
    }
    sessionSelectionRef.current = value;
    setSessionSelection(value);
  }, [requestRdpConnection]);

  useEffect(() => {
    if (sessionSelection && !sessionOptions.some((option) => option.value === sessionSelection)) {
      selectSession("");
    }
  }, [sessionOptions, sessionSelection, selectSession]);

  useEffect(() => {
    if (!knownDisplays.length || monitorSelection === "primary" || monitorSelection === "all") {
      return;
    }
    if (!monitorOptions.some((option) => option.value === monitorSelection)) {
      selectMonitor("primary");
    }
  }, [knownDisplays.length, monitorOptions, monitorSelection, selectMonitor]);

  const canvasRef = useRef<HTMLCanvasElement | null>(null);
  const videoRef = useRef<HTMLVideoElement | null>(null);
  const cursorRef = useRef<HTMLDivElement | null>(null);
  const pcRef = useRef<RTCPeerConnection | null>(null);
  const containerRef = useRef<HTMLDivElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const codecRef = useRef<"jpeg-tiles" | "h264">("jpeg-tiles");
  const [codec, setCodec] = useState<"jpeg-tiles" | "h264">("jpeg-tiles");
  // Troca de monitor em sessão viva: o helper h264 recria o backend a
  // partir da 0.8.10; no codec jpeg-tiles a troca segue exigindo reinício.
  const liveMonitorCapable = windowsDevice
    && versionAtLeast(device.agent_version, 0, 8, 10)
    && codec === "h264";
  const selectMonitorLive = useCallback((value: string) => {
    selectMonitor(value);
    if (liveMonitorCapable && wsRef.current?.readyState === WebSocket.OPEN) {
      wsRef.current.send(JSON.stringify({ type: "monitor", monitor_selection: value }));
    }
  }, [liveMonitorCapable, selectMonitor]);
  const streamRef = useRef<StreamSession | null>(null);
  // Tela cheia com captura de teclas especiais: requestFullscreen dá a área
  // inteira e a Keyboard Lock API (Chromium) desvia para a página as teclas
  // que o navegador/SO interceptariam (Win, Alt+Tab etc.). A API exige
  // fullscreen ativo; fora dele o estado volta a "off" pelo listener de
  // fullscreenchange. Firefox/Safari não a implementam — a limitação é
  // exibida no lugar de simular a captura.
  const [isFullscreen, setIsFullscreen] = useState(false);
  const [keyboardLock, setKeyboardLock] = useState<"unsupported" | "off" | "on">(
    typeof navigator !== "undefined" && typeof (navigator as Navigator & { keyboard?: { lock?: unknown } }).keyboard?.lock === "function"
      ? "off" : "unsupported",
  );
  const decodingRef = useRef(false);
  const pendingFrameRef = useRef<ArrayBuffer | null>(null);
  const lastKeyframeRequestRef = useRef(0);
  const statsRef = useRef({ frames: 0, bytes: 0, decodeMs: 0, decodeCount: 0, windowStart: 0 });
  const controlEnabledRef = useRef(false);
  const inputSeqRef = useRef(0);
  const lastMouseMoveRef = useRef<{ x: number; y: number } | null>(null);
  const mouseMoveScheduledRef = useRef(false);
  // Fallback ICE→jpeg-tiles: quando a conectividade UDP falha (NAT, redes
  // filtradas, firewall), a sessão h264 é desfeita e reiniciada no pipeline
  // universal TCP. Os refs evitam laço de fallback e guardam o temporizador
  // de estabelecimento da conexão.
  const iceFallbackUsedRef = useRef(false);
  const iceTimerRef = useRef<number | null>(null);
  const startStreamRef = useRef<((forceJpeg?: boolean) => Promise<void>) | null>(null);
  const [streamNotice, setStreamNotice] = useState("");

  // O aviso de modo de compatibilidade é um toast com autodesligamento: some
  // sozinho após alguns segundos (a barra de progresso no rodapé do toast usa
  // a mesma duração) e o usuário pode fechar antes pelo X.
  useEffect(() => {
    if (!streamNotice) {
      return;
    }
    const timer = window.setTimeout(() => setStreamNotice(""), 10000);
    return () => window.clearTimeout(timer);
  }, [streamNotice]);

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
    if (iceTimerRef.current !== null) {
      window.clearTimeout(iceTimerRef.current);
      iceTimerRef.current = null;
    }
    if (pcRef.current) {
      try {
        pcRef.current.close();
      } catch {
        // ignorado
      }
      pcRef.current = null;
    }
  }, []);

  // Reseta o controle ao encerrar/iniciar sessão — nova sessão sempre começa
  // somente visualização, por especificação de segurança operacional.
  const resetControl = useCallback(() => {
    controlEnabledRef.current = false;
    setControlEnabled(false);
    inputSeqRef.current = 0;
    setInputBlocked(false);
    setBlockUntilMs(0);
    setPrivacyCurtain(false);
    setAudioOn(false);
    setViewers([]);
    setSessionControlMode("shared");
    setControllerName("");
    pendingControllerRef.current = "";
    setPendingController("");
    setIncomingRequest("");
    setStreamMine(true);
    if (audioCtxRef.current) {
      void audioCtxRef.current.close().catch(() => undefined);
      audioCtxRef.current = null;
      audioNextRef.current = 0;
    }
  }, []);

  // playPcmChunk toca um bloco PCM s16le mono no WebAudio com jitter buffer
  // mínimo (~60ms) — chunks chegam a ~40ms e são agendados em sequência.
  const playPcmChunk = useCallback((pcm: ArrayBuffer, sampleRate: number) => {
    try {
      if (!audioCtxRef.current) {
        audioCtxRef.current = new AudioContext({ sampleRate });
        audioNextRef.current = 0;
      }
      const ctx = audioCtxRef.current;
      const int16 = new Int16Array(pcm);
      const float32 = new Float32Array(int16.length);
      for (let i = 0; i < int16.length; i += 1) {
        float32[i] = int16[i] / 32768;
      }
      const buffer = ctx.createBuffer(1, float32.length, sampleRate);
      buffer.copyToChannel(float32, 0);
      const source = ctx.createBufferSource();
      source.buffer = buffer;
      source.connect(ctx.destination);
      const now = ctx.currentTime;
      if (audioNextRef.current < now + 0.06) {
        audioNextRef.current = now + 0.06;
      }
      source.start(audioNextRef.current);
      audioNextRef.current += buffer.duration;
      // Se o atraso acumulado passar de 1s, ressincroniza — melhor pular que atrasar.
      if (audioNextRef.current - now > 1) {
        audioNextRef.current = now + 0.06;
      }
    } catch {
      // falha de playback não afeta o vídeo
    }
  }, []);

  // feedBinaryMessage decide se um frame binário é vídeo (tiles) ou áudio
  // (meta.type === "audio") — o áudio viaja no mesmo envelope binário do WS.
  const feedBinaryMessage = useCallback((data: ArrayBuffer): boolean => {
    if (data.byteLength < 4) {
      return false;
    }
    const view = new DataView(data);
    const metaLength = view.getUint32(0, false);
    if (metaLength <= 0 || metaLength > 64 * 1024 || data.byteLength < 4 + metaLength) {
      return false;
    }
    try {
      const meta = JSON.parse(new TextDecoder().decode(new Uint8Array(data, 4, metaLength)));
      if (meta && meta.type === "audio") {
        playPcmChunk(data.slice(4 + metaLength), meta.sample_rate || 24000);
        return true;
      }
    } catch {
      // não é JSON — frame de vídeo segue o fluxo normal
    }
    return false;
  }, [playPcmChunk]);

  // sendSessionControl dispara os toggles de sessão — o servidor valida
  // permissão/versão e audita cada transição.
  const sendSessionControl = useCallback((message: Record<string, unknown>) => {
    const socket = wsRef.current;
    if (socket && socket.readyState === WebSocket.OPEN) {
      socket.send(JSON.stringify(message));
    }
  }, []);

  // Mensagens de controle/arbitragem multi-visualizador (0.9.2+): mesmo
  // protocolo nos dois canais do visualizador (WS de tiles e sinalização
  // RTC), por isso o tratamento é compartilhado. Retorna true quando a
  // mensagem foi consumida.
  const handleViewerControlMessage = useCallback((message: Record<string, unknown>): boolean => {
    switch (message.type) {
      case "control":
        controlEnabledRef.current = !!message.enabled;
        setControlEnabled(!!message.enabled);
        if (message.enabled) {
          pendingControllerRef.current = "";
          setPendingController("");
          setIncomingRequest("");
        }
        if (typeof message.controller_name === "string") {
          setControllerName(message.controller_name);
        }
        return true;
      case "viewers":
        setViewers(
          Array.isArray(message.viewers)
            ? (message.viewers as ViewerRosterEntry[]).map((viewer) => ({
              name: String(viewer.name || ""),
              controlling: !!viewer.controlling,
              self: !!viewer.self,
            }))
            : [],
        );
        if (typeof message.mode === "string") {
          setSessionControlMode(message.mode);
        }
        if (typeof message.controller_name === "string") {
          setControllerName(message.controller_name);
        }
        return true;
      case "control_pending":
        pendingControllerRef.current = String(message.controller_name || "");
        setPendingController(pendingControllerRef.current);
        return true;
      case "control_denied":
        pendingControllerRef.current = "";
        setPendingController("");
        setStreamNotice(String(message.error || t("O pedido de controle foi recusado pelo controlador da sessão.")));
        return true;
      case "control_request":
        setIncomingRequest(String(message.requester_name || ""));
        return true;
      case "control_request_cancelled":
        setIncomingRequest("");
        return true;
      case "monitor":
        // Troca de monitor pedida por outro visualizador da mesma sessão —
        // os seletores locais ficam sincronizados com o alvo vigente.
        if (typeof message.monitor_selection === "string" && message.monitor_selection) {
          selectMonitor(message.monitor_selection);
        }
        return true;
      default:
        return false;
    }
  }, [selectMonitor, t]);

  // Lista as sessões de visualização vivas do dispositivo — quando o
  // dispositivo já tem uma sessão aberta por outro operador, ela aparece
  // como opção de "acompanhar" em vez de criar uma captura concorrente.
  const refreshExistingStreams = useCallback(async () => {
    try {
      const response = await api<{ streams: StreamSession[] }>(`/devices/${device.id}/desktop-streams`);
      setExistingStreams((response.streams || []).filter((stream) => stream.state === "starting" || stream.state === "started"));
    } catch {
      setExistingStreams([]);
    }
  }, [device.id]);

  useEffect(() => {
    if (phase === "idle" || phase === "ended" || phase === "failed") {
      void refreshExistingStreams();
    }
  }, [phase, refreshExistingStreams]);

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
    resetControl();
    setPhase((current) => (current === "starting" || current === "started" ? "ended" : current));
  }, [closePeerConnection, closeWebSocket, device.id, resetControl]);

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
    const handleIceFailure = () => {
      // UDP inalcançável (NAT sem STUN/TURN, filtragem corporativa, firewall):
      // em vez de terminar em erro, desfaz a sessão h264 e reinicia no
      // pipeline universal jpeg-tiles, que trafega pelo mesmo TCP do console.
      // O aviso informa o operador sem alarme — o vídeo continua funcionando.
      if (iceFallbackUsedRef.current) {
        setStreamError(t("A conexão de vídeo com o servidor falhou. Verifique se a porta UDP de WebRTC está acessível."));
        setPhase((current) => (current === "starting" || current === "started" ? "failed" : current));
        return;
      }
      if (streamRef.current?.id !== stream.id) {
        // O operador encerrou ou a sessão foi substituída durante a janela do
        // ICE — o fallback não deve ressuscitar uma visualização abandonada.
        return;
      }
      iceFallbackUsedRef.current = true;
      closePeerConnection();
      closeWebSocket();
      void api(`/devices/${device.id}/desktop-streams/${stream.id}`, { method: "DELETE" }).catch(() => undefined);
      streamRef.current = null;
      setStreamNotice(t("Conexão direta de vídeo indisponível nesta rede; usando o modo de compatibilidade (TCP), com menor fluidez."));
      if (startStreamRef.current) {
        void startStreamRef.current(true);
      }
    };
    pc.onconnectionstatechange = () => {
      if (pc.connectionState === "connected" && iceTimerRef.current !== null) {
        window.clearTimeout(iceTimerRef.current);
        iceTimerRef.current = null;
      }
      if (pc.connectionState === "failed") {
        handleIceFailure();
      }
    };

    socket.onmessage = (event) => {
      if (wsRef.current !== socket) {
        // Evento de socket substituído (fallback ICE→jpeg): pela internet o
        // close/mensagem tardia do socket antigo chega depois da nova sessão
        // estar no ar e não deve interferir nela.
        return;
      }
      if (typeof event.data !== "string") {
        // No canal RTC o vídeo vem pelo WebRTC — mensagem binária no WS de
        // sinalização é chunk de áudio (meta.type==="audio").
        feedBinaryMessage(event.data as ArrayBuffer);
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
          if (message.monitors) {
            applyLiveMonitors(message.monitors);
          }
          if (message.state === "started") {
            setPhase("started");
          } else if (message.state === "ended" || message.state === "failed") {
            setPhase(message.state);
            setStreamError(message.error || "");
            closeWebSocket();
          }
        } else if (message.type === "cursor") {
          const video = videoRef.current;
          updateCursorOverlay(video, video?.videoWidth || 0, video?.videoHeight || 0, cursorRef.current, message);
        } else if (handleViewerControlMessage(message)) {
          // controle, roster, cessão e avisos de sessão — tratamento comum
        } else if (message.type === "input_block") {
          setInputBlocked(!!message.enabled);
          setBlockUntilMs(message.until_ms || 0);
        } else if (message.type === "privacy_curtain") {
          setPrivacyCurtain(!!message.enabled);
        } else if (message.type === "audio") {
          setAudioOn(!!message.enabled);
          if (!message.enabled && audioCtxRef.current) {
            void audioCtxRef.current.close().catch(() => undefined);
            audioCtxRef.current = null;
            audioNextRef.current = 0;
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
      if (wsRef.current !== socket) {
        return;
      }
      setPhase((current) => {
        if (current === "starting" || current === "started") {
          return "ended";
        }
        return current;
      });
    };
    socket.onerror = () => {
      if (wsRef.current !== socket) {
        return;
      }
      setStreamError(t("Falha na conexão do visualizador com o servidor."));
    };

    await waitSocketOpen(socket);
    pc.addTransceiver("video", { direction: "recvonly" });
    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);
    socket.send(JSON.stringify({ type: "offer", sdp: pc.localDescription?.sdp || "" }));
    // Guarda de estabelecimento: o estado "failed" do ICE pode demorar
    // dezenas de segundos dependendo do navegador. Dez segundos sem chegar a
    // "connected" já caracteriza UDP inalcançável na prática — host
    // candidates em LAN respondem em milissegundos.
    iceTimerRef.current = window.setTimeout(() => {
      iceTimerRef.current = null;
      if (pcRef.current && pcRef.current.connectionState !== "connected") {
        handleIceFailure();
      }
    }, 10000);
  }, [closePeerConnection, closeWebSocket, device.id, feedBinaryMessage, handleViewerControlMessage, t, waitSocketOpen]);

  // Anexo jpeg-tiles: frames/cursor chegam binários pelo próprio WebSocket
  // de visualizador; o JSON de sinalização compartilha o mesmo tratamento
  // de controle/arbitragem do canal RTC.
  const attachTilesViewer = useCallback((stream: StreamSession) => {
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    const socket = new WebSocket(`${protocol}//${window.location.host}/api/v1/devices/${device.id}/desktop-streams/${stream.id}/ws`);
    socket.binaryType = "arraybuffer";
    wsRef.current = socket;

    socket.onmessage = (event) => {
      if (wsRef.current !== socket) {
        return;
      }
      if (typeof event.data === "string") {
        try {
          const message = JSON.parse(event.data);
          if (message.type === "state") {
            if (message.mechanism) {
              setMechanism(message.mechanism);
            }
            if (message.monitors) {
              applyLiveMonitors(message.monitors);
            }
            if (message.state === "started") {
              setPhase("started");
            } else if (message.state === "ended" || message.state === "failed") {
              setPhase(message.state);
              setStreamError(message.error || "");
              closeWebSocket();
            }
          } else if (message.type === "cursor") {
            const canvas = canvasRef.current;
            updateCursorOverlay(canvas, canvas?.width || 0, canvas?.height || 0, cursorRef.current, message);
          } else if (handleViewerControlMessage(message)) {
            // controle, roster, cessão e avisos de sessão — tratamento comum
          } else if (message.type === "input_block") {
            setInputBlocked(!!message.enabled);
            setBlockUntilMs(message.until_ms || 0);
          } else if (message.type === "privacy_curtain") {
            setPrivacyCurtain(!!message.enabled);
          } else if (message.type === "audio") {
            setAudioOn(!!message.enabled);
            if (!message.enabled && audioCtxRef.current) {
              void audioCtxRef.current.close().catch(() => undefined);
              audioCtxRef.current = null;
              audioNextRef.current = 0;
            }
          } else if (message.type === "error") {
            setStreamError(message.error || t("Falha na sessão de vídeo."));
          }
        } catch {
          // mensagem de controle inválida é ignorada
        }
        return;
      }
      // Chunk de áudio viaja no mesmo envelope binário dos frames de tiles
      // (meta.type==="audio") — é desviado para o player antes do decode.
      if (feedBinaryMessage(event.data as ArrayBuffer)) {
        return;
      }
      // Frame binário: somente o mais recente interessa; frames antigos são
      // descartados se a decodificação anterior ainda estiver em curso.
      // Cada descarte dessincroniza a corrente de diferenças (tiles do frame
      // perdido nunca chegam) — o servidor não enxerga este descarte porque
      // ele é client-side, então o próprio visualizador pede o keyframe de
      // reparo, limitado a um pedido a cada 2s. Foi a causa raiz da tela
      // preta definitiva na saída do desktop seguro: a tempestade de frames
      // gigantes da transição saturava a decodificação, os descartes se
      // acumulavam e os buracos nunca cicatrizavam.
      if (pendingFrameRef.current) {
        const now = performance.now();
        if (now - lastKeyframeRequestRef.current > 2000) {
          lastKeyframeRequestRef.current = now;
          try {
            socket.send(JSON.stringify({ type: "keyframe" }));
          } catch {
            // socket fechando — o encerramento resolve o estado
          }
        }
      }
      pendingFrameRef.current = event.data as ArrayBuffer;
      void processFrameQueue();
    };
    socket.onclose = () => {
      if (wsRef.current !== socket) {
        return;
      }
      setPhase((current) => {
        if (current === "starting" || current === "started") {
          return "ended";
        }
        return current;
      });
    };
    socket.onerror = () => {
      if (wsRef.current !== socket) {
        return;
      }
      setStreamError(t("Falha na conexão do visualizador com o servidor."));
    };
  }, [applyLiveMonitors, closeWebSocket, device.id, feedBinaryMessage, handleViewerControlMessage, processFrameQueue, t]);

  // Entrada em sessão já aberta por outro operador: nenhuma captura nova é
  // pedida ao agente — o servidor passa a retransmitir a sessão existente
  // para este visualizador também.
  const joinStream = useCallback(async (stream: StreamSession) => {
    setStreamError("");
    resetControl();
    setExistingStreams([]);
    setPhase("starting");
    setConnectStep("channel");
    streamRef.current = stream;
    setStreamMine(stream.mine !== false);
    const usedCodec = stream.codec === "h264" ? "h264" : "jpeg-tiles";
    codecRef.current = usedCodec;
    setCodec(usedCodec);
    setSessionControlMode(stream.control_mode === "exclusive" ? "exclusive" : "shared");
    setControllerName(stream.controller_name || "");
    if (stream.monitor_selection) {
      selectMonitor(stream.monitor_selection);
    }
    try {
      if (usedCodec === "h264") {
        await attachRTCViewer(stream);
      } else {
        attachTilesViewer(stream);
      }
    } catch {
      setPhase("failed");
      setStreamError(t("Não foi possível conectar à sessão de visualização."));
    }
  }, [attachRTCViewer, attachTilesViewer, resetControl, selectMonitor, t]);

  const startStream = useCallback(async (forceJpeg?: boolean) => {
    setStreamError("");
    if (!forceJpeg) {
      iceFallbackUsedRef.current = false;
      setStreamNotice("");
      setLiveMonitors([]);
    }
    resetControl();
    setPhase("starting");
    setConnectStep("session");
    try {
      // Codec preferido: H.264/WebRTC em dispositivos Windows com agente
      // 0.5.0+, decodificado por hardware no navegador. Qualquer recusa cai
      // para o pipeline de tiles JPEG, que continua universal — inclusive
      // quando a conectividade UDP falha depois da sessão criada (fallback
      // automático acionado pelo temporizador do ICE).
      const h264Capable = !forceJpeg
        && versionAtLeast(device.agent_version, 0, 5, 0)
        && /windows/i.test(device.os_type || "")
        && typeof RTCPeerConnection !== "undefined";
      const bitrateForQuality = (value: number) => (value >= 85 ? 4000 : value >= 70 ? 1500 : 600);
      const monitorPayload = monitorCapable ? { monitor_selection: monitorSelectionRef.current } : {};
      const sessionPayload = sessionCapable && sessionSelectionRef.current ? { session_selection: sessionSelectionRef.current } : {};
      // Resolución entregada: el lienzo "todos los monitores" y cada monitor
      // individual se piden en su dimensión nativa (hasta 4096 por eje) en
      // vez del default 1920×1080 — un virtual de 4480×1440 comprimido a
      // 1920×618 dejaba ~1100px por monitor. El bitrate escala con el área.
      const pickedDisplay = knownDisplays.find((display) => display.deviceName === monitorSelectionRef.current);
      const outBounds = monitorSelectionRef.current === "all"
        ? monitorInventoryBounds(knownDisplays)
        : pickedDisplay?.resolutionWidth && pickedDisplay?.resolutionHeight
          ? { width: pickedDisplay.resolutionWidth, height: pickedDisplay.resolutionHeight }
          : null;
      const resPayload = outBounds
        ? { max_width: Math.min(outBounds.width, 4096), max_height: Math.min(outBounds.height, 4096) }
        : {};
      const bitrateScale = outBounds
        ? Math.min(3, Math.max(1, (outBounds.width * outBounds.height) / (1920 * 1080)))
        : 1;
      const bitrateKbps = Math.min(12000, Math.round(bitrateForQuality(quality) * bitrateScale));

      let stream: StreamSession | null = null;
      let usedCodec: "jpeg-tiles" | "h264" = "jpeg-tiles";
      if (h264Capable) {
        try {
          const response = await api<{ stream: StreamSession }>(`/devices/${device.id}/desktop-streams`, {
            method: "POST",
            body: { fps: fpsTarget, quality, method: "auto", codec: "h264", bitrate_kbps: bitrateKbps, control_mode: controlMode, ...monitorPayload, ...sessionPayload, ...resPayload },
          });
          stream = response.stream;
          usedCodec = "h264";
        } catch {
          // recusa do servidor/agente cai no pipeline universal abaixo
        }
      }
      if (!stream) {
        // Retentativa no conflito de sessão ativa: no fallback ICE→jpeg a
        // sessão h264 recém-encerrada pode ainda constar como ativa por
        // alguns segundos no servidor (o stop ao agente é assíncrono) —
        // instalações 0.6.1 não têm o deslocamento de órfãs do servidor.
        // Três tentativas espaçadas cobrem a janela de encerramento.
        let lastError: unknown = null;
        for (let attempt = 0; attempt < 4 && !stream; attempt += 1) {
          if (attempt > 0) {
            await new Promise((resolve) => window.setTimeout(resolve, 1500));
          }
          try {
            const response = await api<{ stream: StreamSession }>(`/devices/${device.id}/desktop-streams`, {
              method: "POST",
              body: { fps: fpsTarget, quality, method: "auto", control_mode: controlMode, ...monitorPayload, ...sessionPayload, ...resPayload },
            });
            stream = response.stream;
          } catch (error) {
            lastError = error;
            if (error instanceof ApiError && error.code === "desktop_stream_exists") {
              // Alvo duplicado: outro operador já tem sessão aberta com
              // este monitor/sessão — em vez de falhar, entramos como
              // observador nela.
              try {
                const listed = await api<{ streams: StreamSession[] }>(`/devices/${device.id}/desktop-streams`);
                const target = (listed.streams || []).find((candidate) =>
                  (candidate.state === "starting" || candidate.state === "started")
                  && candidate.monitor_selection === monitorSelectionRef.current
                  && (candidate.session_selection || "") === sessionSelectionRef.current)
                  || (listed.streams || []).find((candidate) => candidate.state === "starting" || candidate.state === "started");
                if (target) {
                  stream = target;
                  setStreamMine(target.mine !== false);
                  break;
                }
              } catch {
                // listagem falhou — o erro original decide o destino
              }
              break;
            }
            if (!(error instanceof Error) || !error.message.includes("já existe uma sessão")) {
              throw error;
            }
          }
        }
        if (!stream) {
          throw lastError instanceof Error ? lastError : new Error(t("Não foi possível iniciar a visualização remota."));
        }
      }
      streamRef.current = stream;
      codecRef.current = usedCodec;
      setCodec(usedCodec);
      setStreamMine(stream.mine !== false);
      setSessionControlMode(stream.control_mode === "exclusive" ? "exclusive" : "shared");
      setControllerName(stream.controller_name || "");
      // A sessão foi aceita pelo agente — a espera seguinte é a negociação
      // do canal de vídeo (ICE/WebRTC ou abertura do WebSocket de tiles).
      setConnectStep("channel");

      if (usedCodec === "h264") {
        await attachRTCViewer(stream);
      } else {
        attachTilesViewer(stream);
      }
    } catch (error) {
      setPhase("failed");
      setStreamError(error instanceof Error ? error.message : t("Não foi possível iniciar a visualização remota."));
    }
  }, [attachRTCViewer, attachTilesViewer, controlMode, device.agent_version, device.id, device.os_type, fpsTarget, monitorCapable, quality, resetControl, sessionCapable, t]);
  startStreamRef.current = startStream;

  // sendInput serializa um evento de input remoto no canal de sinalização —
  // o servidor só retransmite ao agente quando o controle está habilitado,
  // então o envio aqui é barato mesmo quando filtrado.
  const sendInput = useCallback((event: Record<string, unknown>) => {
    if (!controlEnabledRef.current) {
      return;
    }
    const socket = wsRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN) {
      return;
    }
    inputSeqRef.current += 1;
    socket.send(JSON.stringify({ type: "input", input: event }));
  }, []);

  const toggleControl = useCallback(() => {
    const socket = wsRef.current;
    if (!socket || socket.readyState !== WebSocket.OPEN) {
      return;
    }
    // Pedido de cessão pendente em modo exclusivo conta como "quer
    // controlar": clicar de novo cancela o pedido — o servidor o remove e
    // o controlador recebe o aviso de cancelamento.
    const enabled = !(controlEnabledRef.current || pendingControllerRef.current);
    socket.send(JSON.stringify({ type: "set_control", enabled }));
  }, []);

  // Superfície de renderização conforme o codec: <video> no H.264/WebRTC,
  // <canvas> no modo compatibilidade jpeg-tiles. O controle remoto existe nos
  // dois modos — as coordenadas normalizadas são calculadas sobre o elemento
  // vigente com a mesma matemática de object-fit: contain.
  const surfaceFractionAt = useCallback((clientX: number, clientY: number) => {
    if (codecRef.current === "h264") {
      const video = videoRef.current;
      if (!video) {
        return null;
      }
      return containFraction(video, video.videoWidth, video.videoHeight, clientX, clientY);
    }
    const canvas = canvasRef.current;
    if (!canvas) {
      return null;
    }
    return containFraction(canvas, canvas.width, canvas.height, clientX, clientY);
  }, []);

  // Handlers de mouse no container do vídeo. Movimento é coalescido por
  // requestAnimationFrame — a taxa de eventos do navegador supera qualquer
  // benefício perceptível e inundaria o canal; cliques e rolagem nunca são
  // coalescidos porque cada transição importa.
  const handleRemoteMouseMove = useCallback((event: React.MouseEvent) => {
    if (!controlEnabledRef.current) {
      return;
    }
    const frac = surfaceFractionAt(event.clientX, event.clientY);
    lastMouseMoveRef.current = frac;
    if (!frac || mouseMoveScheduledRef.current) {
      return;
    }
    mouseMoveScheduledRef.current = true;
    requestAnimationFrame(() => {
      mouseMoveScheduledRef.current = false;
      const pending = lastMouseMoveRef.current;
      if (pending) {
        sendInput({ kind: "mouse_move", x: pending.x, y: pending.y });
      }
    });
  }, [sendInput, surfaceFractionAt]);

  const handleRemoteMouseButton = useCallback((event: React.MouseEvent, pressed: boolean) => {
    if (!controlEnabledRef.current) {
      return;
    }
    const frac = surfaceFractionAt(event.clientX, event.clientY);
    if (!frac) {
      return;
    }
    event.preventDefault();
    sendInput({ kind: "mouse_button", x: frac.x, y: frac.y, button: event.button, pressed });
  }, [sendInput, surfaceFractionAt]);

  const handleRemoteWheel = useCallback((event: React.WheelEvent) => {
    if (!controlEnabledRef.current) {
      return;
    }
    const frac = surfaceFractionAt(event.clientX, event.clientY);
    if (!frac) {
      return;
    }
    event.preventDefault();
    // Normaliza para unidades de roda do Windows (120 por dente): o
    // navegador reporta pixels (~100 por dente em modo linha).
    const notches = Math.max(1, Math.round(Math.abs(event.deltaY) / 100));
    const delta = -Math.sign(event.deltaY) * 120 * notches;
    if (delta !== 0) {
      sendInput({ kind: "mouse_wheel", x: frac.x, y: frac.y, wheel_delta: delta });
    }
  }, [sendInput, surfaceFractionAt]);

  const handleRemoteKey = useCallback((event: React.KeyboardEvent, pressed: boolean) => {
    if (!controlEnabledRef.current) {
      return;
    }
    const scan = SCAN_CODES[event.code];
    if (!scan) {
      return;
    }
    // Todas as teclas mapeadas são engolidas quando o controle está ativo —
    // o foco está no container do stream e a intenção do operador é a
    // máquina remota, não o navegador local.
    event.preventDefault();
    event.stopPropagation();
    sendInput({ kind: "key", scan_code: scan.code, extended_key: scan.extended, pressed });
  }, [sendInput]);

  // Combinações especiais que o navegador não deixa chegar ao handler de
  // teclado (Alt+Tab troca de janela local, Win abre o menu local) ou que
  // nem existem como tecla única no DOM: são enviadas como sequências de
  // eventos key down/up com os mesmos scan codes do caminho normal.
  const sendSpecialCombo = useCallback((combo: string) => {
    const key = (code: string, pressed: boolean) => {
      const scan = SCAN_CODES[code];
      if (scan) {
        sendInput({ kind: "key", scan_code: scan.code, extended_key: scan.extended, pressed });
      }
    };
    switch (combo) {
      case "alt_tab":
        key("AltLeft", true);
        key("Tab", true);
        key("Tab", false);
        key("AltLeft", false);
        break;
      case "ctrl_esc":
        key("ControlLeft", true);
        key("Escape", true);
        key("Escape", false);
        key("ControlLeft", false);
        break;
      case "meta":
        key("MetaLeft", true);
        key("MetaLeft", false);
        break;
      case "ctrl_alt_del":
        sendInput({ kind: "ctrl_alt_del" });
        break;
    }
  }, [sendInput]);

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

  // O lock é pedido após o fullscreen entrar em vigor — a API rejeita o pedido
  // fora da tela cheia. lock() sem argumentos captura todas as teclas; a
  // versão com lista existe em implementações mais antigas, por isso o
  // fallback para a lista explícita de teclas especiais.
  useEffect(() => {
    const onFullscreenChange = () => {
      const active = document.fullscreenElement === containerRef.current;
      setIsFullscreen(active);
      if (!active) {
        setKeyboardLock((current) => (current === "unsupported" ? current : "off"));
        return;
      }
      const keyboard = (navigator as Navigator & { keyboard?: { lock?: (codes?: string[]) => Promise<void>; unlock?: () => void } }).keyboard;
      if (typeof keyboard?.lock !== "function") {
        return;
      }
      void keyboard.lock()
        .catch(() => keyboard.lock?.(["AltLeft", "AltRight", "MetaLeft", "MetaRight", "OSLeft", "OSRight", "Tab", "ContextMenu"]))
        .then(() => setKeyboardLock("on"))
        .catch(() => setKeyboardLock("off"));
    };
    document.addEventListener("fullscreenchange", onFullscreenChange);
    return () => document.removeEventListener("fullscreenchange", onFullscreenChange);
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
    <div className="flex min-h-0 flex-1 flex-col gap-2 p-2 sm:p-3">
      <div className="flex flex-wrap items-center gap-2">
        {active ? (
          <Button size="sm" variant="danger" onClick={() => void stopStream()}>
            {streamMine ? t("Encerrar visualização") : t("Sair da sessão")}
          </Button>
        ) : (
          <Button size="sm" variant="primary" onClick={() => void startStream()}>
            {t("Iniciar visualização remota")}
          </Button>
        )}
        {windowsDevice ? (
          <Button
            size="sm"
            variant="secondary"
            onClick={() => void requestRdpConnection()}
            title={t("Gera um arquivo .rdp para conectar com o cliente RDP local — método alternativo à visualização integrada. Nenhuma credencial passa pelo servidor.")}
          >
            {t("Conectar via RDP")}
          </Button>
        ) : null}
        {active && ((versionAtLeast(device.agent_version, 0, 6, 0) && windowsDevice
          && (codec !== "jpeg-tiles" || versionAtLeast(device.agent_version, 0, 6, 5)))
          || (linuxControlCapable && codec === "jpeg-tiles")) ? (
          <Button
            size="sm"
            variant={controlEnabled ? "danger" : "secondary"}
            onClick={toggleControl}
            title={pendingController
              ? t("Seu pedido de controle aguarda a autorização do controlador atual — clique para cancelar.")
              : sessionControlMode === "exclusive" && controllerName
                ? t("O modo exclusivo desta sessão permite um controlador por vez. Pedir o controle envia uma solicitação de cessão a quem está operando.")
                : t("Quando habilitado, seus eventos de mouse e teclado sobre o vídeo são injetados na área de trabalho remota. A transição é registrada em auditoria.")}
          >
            {pendingController
              ? `${t("Aguardando cessão de")} ${pendingController} — ${t("cancelar")}`
              : controlEnabled
                ? t("Controle ativo — desativar")
                : sessionControlMode === "exclusive" && controllerName
                  ? t("Solicitar controle")
                  : t("Habilitar controle")}
          </Button>
        ) : null}
        {active && controlEnabled ? (
          // Sequências de teclas que o navegador não entrega ao remoto ficam
          // agrupadas num menu — antes eram um botão (Ctrl+Alt+Del) e um
          // seletor separados na barra.
          <Menu
            icon="keyboard"
            label={t("Teclas")}
            title={t("Sequências de teclas que o navegador não entrega ao remoto — enviadas como eventos sintéticos. Em tela cheia com captura de teclas ativa, Alt+Tab e a tecla Windows chegam direto pelo teclado.")}
          >
            {versionAtLeast(device.agent_version, 0, 6, 6) && windowsDevice ? (
              <MenuItem
                onSelect={() => sendInput({ kind: "ctrl_alt_del" })}
                description={t("Envia Ctrl+Alt+Del de verdade à estação remota — necessário para desbloquear, fazer logon ou abrir o menu de segurança. Exige agente 0.6.6 ou superior.")}
              >
                Ctrl+Alt+Del
              </MenuItem>
            ) : null}
            <MenuItem onSelect={() => sendSpecialCombo("alt_tab")}>Alt+Tab</MenuItem>
            <MenuItem onSelect={() => sendSpecialCombo("ctrl_esc")}>{t("Menu Iniciar")} (Ctrl+Esc)</MenuItem>
            <MenuItem onSelect={() => sendSpecialCombo("meta")}>{t("Tecla Windows")}</MenuItem>
          </Menu>
        ) : null}
        {active && sessionControlsCapable ? (
          // Controles que afetam o lado do dispositivo (input local, cortina
          // e áudio) agrupados; o ponto no gatilho marca função ligada.
          <Menu
            icon="shield"
            label={t("Dispositivo")}
            active={inputBlocked || privacyCurtain || audioOn}
            title={t("Ações que afetam o usuário local do dispositivo — bloqueio de teclado/mouse, cortina de privacidade e áudio. Cada transição é auditada.")}
          >
            <MenuItem
              checked={inputBlocked}
              keepOpen
              onSelect={() => sendSessionControl({ type: "set_input_block", enabled: !inputBlocked, timeout_seconds: blockTimeoutSel })}
              description={t("Bloqueia teclado e mouse físicos do usuário local por tempo limitado. O input remoto do operador continua funcionando; a liberação é automática no fim do prazo e cada transição é auditada.")}
            >
              {inputBlocked ? t("Desbloquear input local") : t("Bloquear input local")}
            </MenuItem>
            <div
              className="flex items-center justify-between gap-2 px-3 py-1.5"
              title={t("Tempo máximo do bloqueio de teclado/mouse físicos no dispositivo — libera automaticamente no fim do prazo (failsafe).")}
            >
              <span className="text-xs text-slate-400">{t("Liberação automática")}</span>
              <select
                className="rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300"
                value={blockTimeoutSel}
                onChange={(event) => setBlockTimeoutSel(Number(event.target.value))}
                disabled={inputBlocked}
              >
                <option value={60}>1 min</option>
                <option value={300}>5 min</option>
                <option value={600}>10 min</option>
              </select>
            </div>
            {inputBlocked && blockUntilMs > 0 ? (
              <p className="px-3 pb-1.5 text-xs text-amber-400">
                {t("libera às")} {new Date(blockUntilMs).toLocaleTimeString()}
              </p>
            ) : null}
            <MenuSeparator />
            <MenuItem
              checked={privacyCurtain}
              keepOpen
              onSelect={() => sendSessionControl({ type: "set_privacy_curtain", enabled: !privacyCurtain })}
              description={t("Cobre a tela local do dispositivo com uma cortina opaca durante a manipulação. No Windows o feed do operador continua limpo; no Linux X11 a cortina também aparece no vídeo.")}
            >
              {t("Cortina de privacidade")}
            </MenuItem>
            <MenuItem
              icon="volume"
              checked={audioOn}
              keepOpen
              onSelect={() => sendSessionControl({ type: "set_audio", enabled: !audioOn })}
              description={t("Reproduz o som do sistema do dispositivo (saída de áudio — nunca microfone). Opcional e auditado.")}
            >
              {t("Áudio do dispositivo")}
            </MenuItem>
          </Menu>
        ) : null}
        {/* Parâmetros da transmissão (monitor, sessão, fps e qualidade)
            agrupados num único menu — antes cada um era um seletor solto na
            barra e a linha quebrava em telas estreitas. */}
        <Menu
          icon="monitor"
          label={t("Exibição")}
          title={t("Monitor, sessão interativa e qualidade da transmissão.")}
        >
          {monitorCapable ? (
            <div
              className="px-3 py-2"
              title={active && !liveMonitorCapable
                ? t("Encerre a visualização para selecionar outro monitor. A seleção não muda no meio de uma sessão ativa.")
                : t("Seleciona qual monitor remoto será visualizado e controlado nesta sessão.")}
            >
              <span className="mb-1 block text-[11px] font-medium uppercase tracking-wide text-slate-500">{t("Monitor")}</span>
              <select
                className="w-full rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300 disabled:opacity-60"
                value={monitorSelection}
                onChange={(event) => selectMonitorLive(event.target.value)}
                disabled={active && !liveMonitorCapable}
              >
                {monitorOptions.map((option) => (
                  <option key={option.value} value={option.value} title={option.description || option.label}>
                    {option.label}
                  </option>
                ))}
              </select>
            </div>
          ) : null}
          {sessionCapable ? (
            <div
              className="px-3 py-2"
              title={active
                ? t("Encerre a visualização para selecionar outra sessão. A seleção não muda no meio de uma sessão ativa.")
                : t("Seleciona qual sessão interativa do Windows será visualizada e controlada nesta sessão.")}
            >
              <span className="mb-1 block text-[11px] font-medium uppercase tracking-wide text-slate-500">{t("Sessão")}</span>
              <select
                className="w-full rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300 disabled:opacity-60"
                value={sessionSelection}
                onChange={(event) => selectSession(event.target.value)}
                disabled={active}
              >
                {sessionOptions.map((option) => (
                  <option key={option.value || "auto"} value={option.value} title={option.label}>
                    {option.label}
                  </option>
                ))}
              </select>
            </div>
          ) : null}
          <div
            className="px-3 py-2"
            title={active
              ? t("O modo de controle é definido na criação da sessão e não muda no meio dela.")
              : t("Define como o controle remoto é arbitrado quando mais de um observador participa da sessão.")}
          >
            <span className="mb-1 block text-[11px] font-medium uppercase tracking-wide text-slate-500">{t("Modo de controle")}</span>
            <select
              className="w-full rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300 disabled:opacity-60"
              value={controlMode}
              onChange={(event) => setControlMode(event.target.value === "exclusive" ? "exclusive" : "shared")}
              disabled={active}
            >
              <option value="shared">{t("Compartilhado — todos podem controlar")}</option>
              <option value="exclusive">{t("Exclusivo — um controlador, cessão por consentimento")}</option>
            </select>
          </div>
          {monitorCapable || sessionCapable ? <MenuSeparator /> : null}
          <div className="flex items-center justify-between gap-2 px-3 py-1.5">
            <span className="text-xs text-slate-400">{t("Taxa de quadros")}</span>
            <select
              className="rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300"
              value={fpsTarget}
              onChange={(event) => adjustQuality(Number(event.target.value), quality)}
            >
              {[2, 5, 10, 15].map((fps) => (
                <option key={fps} value={fps}>{fps} fps</option>
              ))}
            </select>
          </div>
          <div className="flex items-center justify-between gap-2 px-3 py-1.5">
            <span className="text-xs text-slate-400">{t("Qualidade")}</span>
            <select
              className="rounded border border-slate-700 bg-slate-950 px-1.5 py-1 text-xs text-slate-300"
              value={quality}
              onChange={(event) => adjustQuality(fpsTarget, Number(event.target.value))}
            >
              <option value={55}>{t("Econômica")}</option>
              <option value={70}>{t("Equilibrada")}</option>
              <option value={85}>{t("Nítida")}</option>
            </select>
          </div>
        </Menu>
        {phase === "started" ? (
          <Button
            size="sm"
            variant="secondary"
            className="px-2 sm:px-2"
            onClick={() => {
              if (isFullscreen) {
                void document.exitFullscreen?.();
              } else {
                enterFullscreen();
              }
            }}
            aria-label={isFullscreen ? t("Sair da tela cheia") : t("Tela cheia")}
            title={isFullscreen
              ? t("Sai da tela cheia (Esc também sai).")
              : t("Ocupa a tela inteira e tenta capturar as teclas especiais para o remoto (Win, Alt+Tab etc.) — suporte do navegador varia.")}
          >
            <Icon name={isFullscreen ? "minimize" : "maximize"} size={14} />
          </Button>
        ) : null}
        {isFullscreen ? (
          <span
            className={`text-xs ${keyboardLock === "on" ? "text-emerald-400" : "text-amber-400"}`}
            title={keyboardLock === "on"
              ? t("As teclas especiais estão sendo entregues ao remoto; Esc continua saindo da tela cheia.")
              : t("Este navegador não captura teclas especiais — Win/Alt+Tab seguem no sistema local. Use o menu Teclas para enviá-las como eventos; Esc sai da tela cheia.")}
          >
            {keyboardLock === "on" ? t("teclas especiais → remoto") : t("teclas especiais limitadas")}
          </span>
        ) : null}
        <DesktopCaptureButton device={device} isAdmin={isAdmin} iconOnly />
        <div className="ms-auto flex items-center gap-4 text-xs text-slate-400">
          {phase === "started" ? (
            <>
              <span>{stats.width}×{stats.height}</span>
              <span>{stats.fps} fps</span>
              <span>{formatKbps(stats.kbps)}</span>
              {viewers.length > 0 ? (
                // Roster da sessão: nomes dos observadores com o marcador
                // de quem controla (modo exclusivo) — lista completa no
                // tooltip para não ocupar a barra.
                <span
                  className="cursor-default text-cyan-300"
                  title={viewers.map((viewer) =>
                    `${viewer.name}${viewer.controlling ? ` (${t("no controle")})` : ""}${viewer.self ? ` (${t("você")})` : ""}`).join("\n")}
                >
                  {viewers.length} {viewers.length === 1 ? t("observador") : t("observadores")}
                </span>
              ) : null}
              {sessionControlMode === "exclusive" && controllerName ? (
                <span title={t("Quem detém o controle nesta sessão de modo exclusivo")}>
                  {controllerName} {t("no controle")}
                </span>
              ) : null}
              <span title={t("Mecanismo de captura")}>{streamMechanismLabel(mechanism, t)}</span>
              {monitorCapable ? (
                <span title={t("Monitor visualizado/controlado nesta sessão")}>
                  {monitorOptions.find((option) => option.value === monitorSelection)?.label || monitorSelection}
                </span>
              ) : null}
              {sessionCapable && sessionSelection ? (
                <span title={t("Sessão interativa visualizada/controlada nesta sessão")}>
                  {sessionOptions.find((option) => option.value === sessionSelection)?.label || sessionSelection}
                </span>
              ) : null}
            </>
          ) : null}
        </div>
      </div>

      {!active && existingStreams.length > 0 ? (
        // Sessões de visualização já abertas neste dispositivo por outros
        // operadores — entrar reutiliza a captura em vez de abrir outra.
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-slate-700/60 bg-slate-900/40 px-3 py-2">
          <span className="text-xs font-medium text-slate-300">{t("Sessões em andamento:")}</span>
          {existingStreams.map((stream) => (
            <button
              key={stream.id}
              type="button"
              className="rounded-md border border-cyan-500/40 bg-cyan-500/10 px-2.5 py-1 text-xs text-cyan-100 transition-colors hover:bg-cyan-500/20"
              onClick={() => void joinStream(stream)}
              title={t("Entra como observador da sessão existente — a captura do agente é compartilhada entre os observadores.")}
            >
              {t("Acompanhar")}
              {stream.owner_name ? ` · ${stream.owner_name}` : ""}
              {stream.codec === "h264" ? " · H.264" : ""}
              {typeof stream.viewers_count === "number" && stream.viewers_count > 0
                ? ` · ${stream.viewers_count} ${stream.viewers_count === 1 ? t("observador") : t("observadores")}`
                : ""}
            </button>
          ))}
        </div>
      ) : null}
      {incomingRequest ? (
        // Pedido de cessão de controle dirigido a este operador (modo
        // exclusivo): aceitar transfere o controle na hora; recusar avisa
        // o solicitante e mantém a posse.
        <div className="flex flex-wrap items-center gap-2 rounded-md border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-100">
          <span className="font-medium">{incomingRequest} {t("solicita o controle desta sessão.")}</span>
          <Button size="sm" variant="secondary" onClick={() => sendSessionControl({ type: "control_handoff", accept: true })}>
            {t("Ceder controle")}
          </Button>
          <Button size="sm" variant="secondary" onClick={() => sendSessionControl({ type: "control_handoff", accept: false })}>
            {t("Recusar")}
          </Button>
        </div>
      ) : null}
      {phase === "failed" && streamError ? (
        <Alert variant="error">{streamError}</Alert>
      ) : null}
      {phase === "ended" ? (
        <Alert variant="info">{t("Sessão de visualização encerrada.")}</Alert>
      ) : null}

      <div
        ref={containerRef}
        className="relative flex min-h-0 flex-1 items-center justify-center overflow-hidden rounded-lg border border-slate-800 bg-black"
      >
        {active || phase === "ended" ? (
          codec === "h264" ? (
            // O vídeo preenche exatamente o container e o object-contain faz o
            // letterboxing interno: sem essa estrutura o elemento dimensiona
            // pela largura e transborda a altura disponível, cortando a parte
            // inferior da imagem (a barra de tarefas some).
            <div
              className="absolute inset-0 outline-none"
              tabIndex={0}
              onMouseMove={handleRemoteMouseMove}
              onMouseDown={(event) => handleRemoteMouseButton(event, true)}
              onMouseUp={(event) => handleRemoteMouseButton(event, false)}
              onWheel={handleRemoteWheel}
              onKeyDown={(event) => handleRemoteKey(event, true)}
              onKeyUp={(event) => handleRemoteKey(event, false)}
              onContextMenu={(event) => {
                if (controlEnabledRef.current) {
                  event.preventDefault();
                }
              }}
              onMouseDownCapture={() => {
                // O foco no container é o que habilita a captura de teclado —
                // clicar no vídeo com controle ativo foca aqui, não no desktop remoto.
                if (controlEnabledRef.current) {
                  containerRef.current?.querySelector<HTMLElement>("[tabindex]")?.focus();
                }
              }}
            >
              <video ref={videoRef} className="h-full w-full object-contain" autoPlay playsInline muted />
              <div
                ref={cursorRef}
                className="pointer-events-none absolute left-0 top-0 z-10"
                style={{ display: "none" }}
              />
            </div>
          ) : (
            // Modo compatibilidade jpeg-tiles: o canvas recebe o mesmo
            // wrapper interativo do vídeo — foco para captura de teclado,
            // handlers de mouse/roda e overlay do cursor remoto. Sem ele o
            // controle não existia neste modo.
            <div
              className="absolute inset-0 outline-none"
              tabIndex={0}
              onMouseMove={handleRemoteMouseMove}
              onMouseDown={(event) => handleRemoteMouseButton(event, true)}
              onMouseUp={(event) => handleRemoteMouseButton(event, false)}
              onWheel={handleRemoteWheel}
              onKeyDown={(event) => handleRemoteKey(event, true)}
              onKeyUp={(event) => handleRemoteKey(event, false)}
              onContextMenu={(event) => {
                if (controlEnabledRef.current) {
                  event.preventDefault();
                }
              }}
              onMouseDownCapture={() => {
                if (controlEnabledRef.current) {
                  containerRef.current?.querySelector<HTMLElement>("[tabindex]")?.focus();
                }
              }}
            >
              <canvas ref={canvasRef} className="h-full w-full object-contain" />
              <div
                ref={cursorRef}
                className="pointer-events-none absolute left-0 top-0 z-10"
                style={{ display: "none" }}
              />
            </div>
          )
        ) : (
          <div className="p-8 text-center text-sm text-slate-500">
            {t("A visualização remota exibe a área de trabalho do dispositivo em tempo real, somente leitura nesta etapa. Nenhuma imagem é gravada no servidor ou no navegador.")}
          </div>
        )}
        {phase === "starting" ? (
          // Indicador de carregamento sobre a área preta: spinner + etapa
          // real do estabelecimento, para não parecer travado enquanto a
          // sessão é pedida e o canal é negociado. Some por conta própria
          // quando a transmissão começa, sem ocupar espaço de layout.
          <div className="pointer-events-none absolute inset-0 z-20 flex items-center justify-center p-8">
            <div role="status" aria-live="polite" className="flex max-w-md flex-col items-center gap-3 text-center">
              <span className="h-10 w-10 animate-spin rounded-full border-[3px] border-slate-700 border-t-cyan-400" aria-hidden="true" />
              <p className="text-sm font-medium text-slate-200">
                {connectStep === "session"
                  ? t("Solicitando a sessão ao agente do dispositivo…")
                  : t("Estabelecendo o canal de vídeo…")}
              </p>
              <p className="text-xs leading-relaxed text-slate-400">
                {t("Dependendo da política de consentimento, o usuário local pode precisar autorizar no dispositivo.")}
              </p>
            </div>
          </div>
        ) : null}
        {streamNotice && phase !== "failed" ? (
          // Toast de modo de compatibilidade: canto superior direito, some
          // sozinho ao fim da barra de progresso ou pelo X.
          <div className="absolute right-3 top-3 z-30 w-72 overflow-hidden rounded-md border border-cyan-500/40 bg-slate-950/90 text-cyan-100 shadow-lg backdrop-blur-sm">
            <div className="flex items-start gap-2 px-3 pb-1.5 pt-2.5">
              <p className="flex-1 text-xs leading-relaxed">{streamNotice}</p>
              <button
                type="button"
                className="shrink-0 rounded p-0.5 text-cyan-200/70 transition-colors hover:bg-cyan-500/20 hover:text-cyan-100"
                onClick={() => setStreamNotice("")}
                aria-label={t("Fechar aviso")}
                title={t("Fechar aviso")}
              >
                <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round">
                  <path d="M2 2l10 10M12 2L2 12" />
                </svg>
              </button>
            </div>
            <div className="h-0.5 w-full bg-cyan-500/15">
              <div
                key={streamNotice}
                className="h-full bg-cyan-400/70"
                style={{ animation: "toast-progress 10s linear forwards" }}
              />
            </div>
          </div>
        ) : null}
      </div>
    </div>
  );
}
