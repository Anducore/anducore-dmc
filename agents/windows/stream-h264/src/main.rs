//! Helper nativo de streaming H.264 do Anducore DMC para Windows.
//!
//! Protocolo idêntico em espírito ao dos helpers Go do agente:
//! - stdin: fluxo de objetos JSON de controle concatenados
//!   {"fps":N, "bitrate_kbps":N, "max_width":N, "max_height":N, "keyframe":true, "stop":true}
//! - stdout: quadros em framing binário [u32 BE jsonlen][json meta][payload Annex-B]
//! - stderr: diagnóstico
//!
//! O agente orquestra este processo dentro da sessão interativa do usuário e
//! publica os access units como DesktopVideoFrame no canal protobuf.

mod capture;
mod convert;
mod desktop;
mod dxgi;
mod dxgi_multi;
mod encoder;
mod input;

use std::io::{Read, Write};
use std::sync::mpsc;
use std::time::{Duration, Instant};

use serde::Deserialize;

#[derive(Deserialize, Default, Clone)]
struct ControlMessage {
    fps: Option<u32>,
    bitrate_kbps: Option<u32>,
    max_width: Option<u32>,
    max_height: Option<u32>,
    keyframe: Option<bool>,
    stop: Option<bool>,
    input: Option<input::InputEvent>,
    monitor: Option<String>,
}

#[derive(Clone, Copy)]
struct Params {
    fps: u32,
    bitrate_kbps: u32,
    max_width: u32,
    max_height: u32,
}

impl Default for Params {
    fn default() -> Self {
        Self {
            fps: 15,
            bitrate_kbps: 1500,
            max_width: 1920,
            max_height: 1080,
        }
    }
}

fn main() {
    let code = run();
    std::process::exit(code);
}

fn run() -> i32 {
    // Relógio do processo: os marcos "init:" medem o tempo até o primeiro
    // quadro sair — o diagnóstico de campo para stalls intermitentes de
    // inicialização (driver ocupado, GPU acordando do repouso, DLLs frias)
    // que antes só apareciam como timeout mudo do lado do servidor.
    let t0 = Instant::now();
    // Per-monitor DPI awareness v2 é obrigatório para geometria multi-monitor:
    // posições, resoluções e o espaço virtual precisam estar em pixels reais,
    // não na métrica virtualizada do monitor primário. Mantém o fallback da
    // API clássica para Windows antigo sem a API moderna.
    unsafe {
        if windows::Win32::UI::HiDpi::SetProcessDpiAwarenessContext(
            windows::Win32::UI::HiDpi::DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2,
        )
        .is_err()
        {
            let _ = windows::Win32::UI::WindowsAndMessaging::SetProcessDPIAware();
        }
    }
    if let Err(e) = encoder::mf_startup() {
        eprintln!("{e}");
        return 1;
    }
    eprintln!("init: mf_startup +{}ms", t0.elapsed().as_millis());
    let result = stream_loop(t0);
    encoder::mf_shutdown();
    match result {
        Ok(()) => 0,
        Err(e) => {
            eprintln!("{e}");
            1
        }
    }
}

struct FrameRef<'a> {
    pixels: &'a [u8],
    width: usize,
    height: usize,
}

enum Backend {
    Dxgi(dxgi::DxgiCapture),
    DxgiAll(dxgi_multi::DxgiAllCapture),
    Gdi(capture::GdiCapture),
}

/// Limites do watchdog do primeiro quadro (ver stream_loop): DXGI é
/// condenado a GDI em 5s sem entrega; GDI persistente falha com erro
/// explícito em 25s, abaixo do watchdog de 30s do servidor.
const FIRST_FRAME_DXGI_LIMIT: Duration = Duration::from_secs(5);
const FIRST_FRAME_GDI_LIMIT: Duration = Duration::from_secs(25);

/// Escolhe o backend de captura para o desktop de input informado. DXGI só
/// entra quando os requisitos valem juntos: desktop de trabalho "default"
/// (DXGI não duplica o desktop seguro) e nenhuma falha DXGI registrada no
/// desktop default desta sessão. Monitor individual usa a duplicação de
/// saída única; o modo all usa o compositor multi-output (uma duplicação
/// por saída, composição em CPU sobre o espaço virtual). Marca dxgi_failed
/// quando o construtor DXGI falha no desktop normal — falha genuína de
/// driver/GPU ou topologia não compositável (saída rotacionada).
/// Resultado de uma tentativa de aquisição num backend bloqueante (DXGI):
/// quadro devido, repouso (tela estática ou quadro precoce demais para o
/// fps-alvo) ou falha que condena o backend.
enum Acquire {
    Frame(dxgi::DxgiFrame),
    Skip,
    Error(String),
}

/// Uma iteração da máquina de estados de aquisição dos backends DXGI —
/// saída única e compositor multi-output compartilham o mesmo contrato.
fn acquire_blocking<C: dxgi::BlockingCapture>(
    c: &mut C,
    frame_budget: Duration,
    last_encode_at: Option<Instant>,
) -> Acquire {
    let timeout = frame_budget.as_millis().max(1) as u32;
    match c.capture(timeout) {
        Ok(Some(f)) => {
            let due = last_encode_at
                .map(|t| t.elapsed() >= frame_budget.mul_f64(0.85))
                .unwrap_or(true);
            if due {
                Acquire::Frame(f)
            } else {
                Acquire::Skip
            }
        }
        Ok(None) => Acquire::Skip,
        Err(e) => Acquire::Error(e),
    }
}

fn build_backend(
    selection: &capture::CaptureSelection,
    input_desktop: &str,
    dxgi_failed: &mut bool,
) -> Backend {
    if desktop::is_default_desktop(input_desktop) && !*dxgi_failed {
        if *selection == capture::CaptureSelection::All {
            match dxgi_multi::DxgiAllCapture::new() {
                Ok(c) => {
                    eprintln!("captura: compositor DXGI multi-output da área virtual completa");
                    return Backend::DxgiAll(c);
                }
                Err(e) => {
                    eprintln!("compositor DXGI indisponível ({e}) — fallback GDI da área virtual");
                    *dxgi_failed = true;
                    return Backend::Gdi(capture::GdiCapture::new(selection.clone()));
                }
            }
        }
        match dxgi::DxgiCapture::new(selection.clone()) {
            Ok(c) => {
                eprintln!("captura: DXGI Desktop Duplication do monitor selecionado");
                return Backend::Dxgi(c);
            }
            Err(e) => {
                eprintln!("DXGI indisponível ({e}) — fallback GDI da região selecionada");
                *dxgi_failed = true;
                return Backend::Gdi(capture::GdiCapture::new(selection.clone()));
            }
        }
    }
    if desktop::is_default_desktop(input_desktop) {
        if *selection == capture::CaptureSelection::All {
            eprintln!("captura: GDI da área virtual completa (modo todos os monitores)");
        } else {
            eprintln!("captura: GDI da região selecionada");
        }
    } else {
        eprintln!("captura: GDI no desktop de input {input_desktop} (DXGI não opera sobre desktop seguro)");
    }
    Backend::Gdi(capture::GdiCapture::new(selection.clone()))
}

// rebuild_backend solta o backend antigo antes de construir o novo: abrir
// uma segunda duplicação DXGI sobre a mesma saída enquanto a anterior ainda
// está viva falha no Windows (DuplicateOutput 0x80070057) e condenaria o
// backend novo a GDI permanente — observado na troca de monitor em sessão.
fn rebuild_backend(
    backend: &mut Backend,
    selection: &capture::CaptureSelection,
    input_desktop: &str,
    dxgi_failed: &mut bool,
) {
    *backend = Backend::Gdi(capture::GdiCapture::new(selection.clone()));
    *backend = build_backend(selection, input_desktop, dxgi_failed);
}

fn stream_loop(t0: Instant) -> Result<(), String> {
    let stdin = std::io::stdin();
    let (control_tx, control_rx) = mpsc::channel::<ControlMessage>();
    // Geometria da região capturada compartilhada com o injetor de input:
    // publicada pelo loop de captura, lida pela thread de controle.
    let geometry = input::new_shared_geometry();
    let geometry_reader = geometry.clone();
    std::thread::spawn(move || {
        let mut input = stdin.lock();
        // Mensagens JSON concatenadas, mesmo desenho do helper Go. O canal
        // fecha no EOF — a morte do processo pai encerra o stdin.
        let mut buffer = Vec::new();
        let mut chunk = [0u8; 4096];
        loop {
            match input.read(&mut chunk) {
                Ok(0) | Err(_) => break,
                Ok(n) => {
                    buffer.extend_from_slice(&chunk[..n]);
                    loop {
                        // Desserializador de stream: consome exatamente um
                        // valor do buffer e reporta quantos bytes usou. Um
                        // from_slice inteiro falharia com trailing data
                        // quando o pipe coalesce várias mensagens num mesmo
                        // read — e o resync byte-a-byte destruiria todas as
                        // anteriores à última, perdendo cliques e teclas.
                        let mut de = serde_json::Deserializer::from_slice(&buffer).into_iter::<serde_json::Value>();
                        match de.next() {
                            Some(Ok(value)) => {
                                let consumed = de.byte_offset();
                                if let Ok(message) = serde_json::from_value::<ControlMessage>(value) {
                                    if let Some(event) = &message.input {
                                        // SendInput exige a thread anexada
                                        // ao desktop visível — o acompanhamento
                                        // por evento cobre trocas que chegaram
                                        // entre quadros (mesmo critério do
                                        // input_windows.go do helper Go).
                                        let _ = desktop::follow_input_desktop();
                                        input::inject(event, &geometry_reader);
                                    }
                                    if control_tx.send(message).is_err() {
                                        return;
                                    }
                                }
                                buffer.drain(..consumed);
                            }
                            Some(Err(e)) if e.is_eof() => break,
                            Some(Err(_)) => {
                                // JSON irrecuperável: descarta um byte para
                                // tentar ressincronizar, mesmo critério do
                                // pipeline de tolerância a ruído.
                                if !buffer.is_empty() {
                                    buffer.remove(0);
                                }
                            }
                            None => break,
                        }
                    }
                }
            }
        }
        // EOF: fecha o canal descartando o transmissor.
        drop(control_tx);
    });

    let mut params = Params::default();
    // O agente envia a configuração inicial imediatamente após o spawn. Ela
    // precisa ser consumida antes da criação do backend porque a seleção de
    // monitor define a saída DXGI/região GDI autorizada. Um timeout curto
    // preserva execução manual/depuração com o padrão primary.
    let mut monitor_value: Option<String> = None;
    let initial_wait = Instant::now();
    while initial_wait.elapsed() < Duration::from_millis(1500) {
        match control_rx.recv_timeout(Duration::from_millis(100)) {
            Ok(message) => {
                if let Some(fps) = message.fps {
                    if fps > 0 && fps <= 60 {
                        params.fps = fps;
                    }
                }
                if let Some(bitrate) = message.bitrate_kbps {
                    if (200..=20000).contains(&bitrate) {
                        params.bitrate_kbps = bitrate;
                    }
                }
                if let Some(width) = message.max_width {
                    if width > 0 {
                        params.max_width = width;
                    }
                }
                if let Some(height) = message.max_height {
                    if height > 0 {
                        params.max_height = height;
                    }
                }
                monitor_value = message.monitor;
                break;
            }
            Err(mpsc::RecvTimeoutError::Timeout) => continue,
            Err(mpsc::RecvTimeoutError::Disconnected) => return Err("canal de controle encerrado antes da configuração inicial".into()),
        }
    }
    let mut selection = match capture::CaptureSelection::parse(monitor_value.as_deref()) {
        Ok(selection) => selection,
        Err(e) => return Err(e),
    };
    if std::env::var_os("DMC_DXGI_DEBUG").is_some() {
        eprintln!("debug: monitor={monitor_value:?} selection={selection:?}");
    }
    // Valida a seleção antes de produzir qualquer frame. Erro aqui encerra o
    // helper e chega ao operador como falha explícita da sessão.
    if let Err(e) = selection.resolve() {
        return Err(e);
    }
    eprintln!("init: config e seleção +{}ms", t0.elapsed().as_millis());

    // DXGI Desktop Duplication é o backend primário para monitores
    // individuais no desktop de trabalho: captura atômica sem tearing, custo
    // de CPU muito menor que BitBlt e repouso real em tela estática. O modo
    // all não é representável por uma única saída DXGI; ele usa GDI
    // deliberadamente nesta etapa (ver ADR 0006), o que também cobre
    // topologias distribuídas entre adaptadores. DXGI não opera sobre o
    // desktop seguro (logon/SAS/UAC) — fora do "default" o backend é sempre
    // GDI BitBlt, e a transição recria a captura por inteiro porque os
    // objetos pertencem ao desktop em que foram criados (mesma lição do
    // streamhelper_windows.go: sem realocar, a captura lê o desktop
    // abandonado para sempre).
    let mut dxgi_failed = false;
    let mut active_desktop = desktop::follow_input_desktop().unwrap_or_else(|e| {
        eprintln!("desktop: {e} — assumindo default");
        "default".to_string()
    });
    let mut backend = build_backend(&selection, &active_desktop, &mut dxgi_failed);
    eprintln!("init: backend pronto +{}ms", t0.elapsed().as_millis());
    // Watchdog do primeiro quadro: o AcquireNextFrame inicial deveria
    // entregar a imagem acumulada de imediato — timeouts contínuos aqui
    // indicam duplicação doente (driver ocupado, GPU acordando do repouso,
    // compositor parado), não tela estática. Antes o helper ficava mudo até
    // o watchdog de 30s do servidor matar a sessão, e o console ainda
    // pagava o ciclo inteiro de fallback ICE→jpeg-tiles. Sem quadro em 5s
    // o DXGI é condenado e a captura cai para GDI, que sempre entrega; se
    // nem o GDI produzir, o erro explícito chega ao operador carregando o
    // stderr de diagnóstico em vez do encerramento mudo. O deadline zera a
    // cada recriação de backend — transição de desktop merece janela nova.
    let mut first_frame_deadline = Instant::now();
    let mut first_frame_emitted = false;
    let mut first_capture_logged = false;
    let mut last_encode_at: Option<Instant> = None;
    let mut encoder: Option<encoder::H264Encoder> = None;
    let mut sequence: u64 = 0;
    // Relógio monotônico de referência do stream: o instante de captura de
    // cada quadro é emitido nos metadados para que o servidor monte timestamps
    // RTP pelo tempo real de captura, e não pelo espaçamento de chegada dos
    // quadros — o encoder é assíncrono e entrega saída em rajadas, o que
    // corromperia o pacing se medido no transporte.
    let stream_t0 = Instant::now();
    // Buffer NV12 persistente: a conversão dirty-aware recomputa somente as
    // linhas alteradas sobre o conteúdo acumulado — em desktop quase estático
    // o custo de conversão cai para perto de zero.
    let mut nv12_persistent: Vec<u8> = Vec::new();
    let stdout = std::io::stdout();
    let mut output = stdout.lock();

    'stream: loop {
        // Drena todo o controle pendente antes de cada quadro.
        let mut stop = false;
        let mut disconnected = false;
        let mut keyframe_requested = false;
        let mut pending_monitor: Option<String> = None;
        loop {
            match control_rx.try_recv() {
                Ok(message) => {
                    if message.stop == Some(true) {
                        stop = true;
                    }
                    if let Some(fps) = message.fps {
                        if fps > 0 && fps <= 60 {
                            params.fps = fps;
                        }
                    }
                    if let Some(bitrate) = message.bitrate_kbps {
                        if (200..=20000).contains(&bitrate) {
                            params.bitrate_kbps = bitrate;
                        }
                    }
                    if let Some(width) = message.max_width {
                        if width > 0 {
                            params.max_width = width;
                        }
                    }
                    if let Some(height) = message.max_height {
                        if height > 0 {
                            params.max_height = height;
                        }
                    }
                    if message.keyframe == Some(true) {
                        keyframe_requested = true;
                    }
                    if let Some(mon) = message.monitor {
                        pending_monitor = Some(mon);
                    }
                }
                Err(mpsc::TryRecvError::Empty) => break,
                Err(mpsc::TryRecvError::Disconnected) => {
                    disconnected = true;
                    break;
                }
            }
        }
        if stop || disconnected {
            return Ok(());
        }

        // Troca de monitor en vivo: la nueva selección recrea el backend
        // completo (DXGI mono, compositor multi-output o GDI) y fuerza
        // keyframe en el próximo quadro — el stream continúa sin cortes.
        if let Some(mon) = pending_monitor.take() {
            match capture::CaptureSelection::parse(Some(mon.as_str())) {
                Ok(new_sel) if new_sel != selection => {
                    match new_sel.resolve() {
                        Ok(_) => {
                            eprintln!("monitor → {mon} — recriando backend");
                            selection = new_sel;
                            dxgi_failed = false;
                            input::clear_geometry(&geometry);
                            encoder = None;
                            keyframe_requested = true;
                            rebuild_backend(&mut backend, &selection, &active_desktop, &mut dxgi_failed);
                            first_frame_deadline = Instant::now();
                        }
                        Err(e) => eprintln!("monitor '{mon}' não resolve: {e}"),
                    }
                }
                Ok(_) => {}
                Err(e) => eprintln!("monitor '{mon}' inválido: {e}"),
            }
        }

        // Reconcilia o desktop de input antes de cada aquisição: a anexação
        // da thread segue o desktop visível e a troca de desktop recria o
        // backend — objetos GDI/DXGI criados num desktop leem o desktop
        // errado após a mudança. Voltando ao "default", o DXGI é tentado de
        // novo mesmo após falha anterior: o dxgi_failed zera a cada retorno
        // para não condenar o backend por um erro causado pela própria
        // transição para o desktop seguro.
        match desktop::follow_input_desktop() {
            Ok(name) if name != active_desktop => {
                eprintln!("desktop de input: {active_desktop} → {name} — recriando captura");
                if desktop::is_default_desktop(&name) {
                    dxgi_failed = false;
                }
                active_desktop = name;
                input::clear_geometry(&geometry);
                rebuild_backend(&mut backend, &selection, &active_desktop, &mut dxgi_failed);
                first_frame_deadline = Instant::now();
                // IDR no primeiro quadro do novo desktop: o conteúdo muda por
                // completo e o decodificador recebe referência válida de
                // imediato em vez de deltas sobre o quadro do desktop anterior.
                keyframe_requested = true;
            }
            Ok(_) => {}
            Err(e) => {
                // Falha transitória de inspeção/anexação (meio de uma troca de
                // desktop, sessão desconectada): mesmo critério das falhas de
                // captura — sem geometria válida, input permanece bloqueado.
                input::clear_geometry(&geometry);
                eprintln!("desktop: {e}");
                std::thread::sleep(Duration::from_millis(500));
                continue 'stream;
            }
        }

        // Verificação do watchdog do primeiro quadro — declaração e
        // justificativa no topo da função. Só corre enquanto nenhum quadro
        // foi emitido: depois disso, silêncio prolongado do DXGI é repouso
        // legítimo de tela estática, não backend doente.
        if !first_frame_emitted {
            let gdi_backend = matches!(&backend, Backend::Gdi(_));
            let limit = if gdi_backend { FIRST_FRAME_GDI_LIMIT } else { FIRST_FRAME_DXGI_LIMIT };
            if first_frame_deadline.elapsed() >= limit {
                if gdi_backend {
                    return Err(format!(
                        "captura não produziu o primeiro quadro em {}s",
                        first_frame_deadline.elapsed().as_secs()
                    ));
                }
                eprintln!("captura: DXGI não entregou o primeiro quadro em {}s — fallback GDI", limit.as_secs());
                dxgi_failed = true;
                rebuild_backend(&mut backend, &selection, &active_desktop, &mut dxgi_failed);
                first_frame_deadline = Instant::now();
                continue 'stream;
            }
        }

        let frame_start = Instant::now();
        let frame_budget = Duration::from_secs_f64(1.0 / params.fps as f64);
        // Aquisição depende do backend: no DXGI, o timeout do
        // AcquireNextFrame é o próprio repouso — tela estática bloqueia sem
        // consumir CPU e nenhum quadro é produzido (nada mudou, nada a
        // mostrar). Quadros que chegam antes de 85% do orçamento são
        // descartados sem custo algum: cada aquisição carrega a imagem
        // completa e cumulativa da tela, então esperar a próxima nunca
        // perde conteúdo — é o mecanismo que limita a taxa efetiva ao fps
        // configurado mesmo com a tela atualizando mais rápido.
        // Reescala na GPU: o teto de saída é propagado ao backend DXGI a
        // cada iteração — telas acima de 1080p já chegam reescaladas ao
        // readback, e a conversão posterior opera 1:1.
        use dxgi::BlockingCapture;
        if let Backend::Dxgi(c) = &mut backend {
            c.set_max_output(params.max_width, params.max_height);
        }
        let (pixels, width, height, capture_ms, dirty_rows) = 'acquire: loop {
            let outcome = match &mut backend {
                Backend::Dxgi(c) => acquire_blocking(c, frame_budget, last_encode_at),
                Backend::DxgiAll(c) => acquire_blocking(c, frame_budget, last_encode_at),
                Backend::Gdi(c) => match c.capture() {
                    Ok(f) => Acquire::Frame(dxgi::DxgiFrame {
                        pixels: f.pixels,
                        width: f.width,
                        height: f.height,
                        dirty_rows: None,
                    }),
                    Err(e) => {
                        // Falhas transitórias (troca de sessão, bloqueio de
                        // tela) não derrubam o stream — mesmo critério do
                        // helper Go. Enquanto não há prova de geometria
                        // atualizada, input fica bloqueado por segurança.
                        input::clear_geometry(&geometry);
                        eprintln!("captura: {e}");
                        std::thread::sleep(Duration::from_millis(500));
                        continue 'stream;
                    }
                },
            };
            match outcome {
                Acquire::Frame(f) => {
                    if !first_capture_logged {
                        eprintln!("init: primeiro quadro capturado +{}ms", t0.elapsed().as_millis());
                        first_capture_logged = true;
                    }
                    break 'acquire (
                        f.pixels,
                        f.width,
                        f.height,
                        frame_start.elapsed().as_millis() as u64,
                        f.dirty_rows,
                    )
                }
                // Skip cobre os dois repousos do DXGI: timeout sem mudança
                // de tela e quadro cedo demais para o fps-alvo. Em ambos o
                // retorno ao topo processa stop/updates de controle, e o
                // repouso continua sendo o bloqueio do AcquireNextFrame.
                Acquire::Skip => continue 'stream,
                Acquire::Error(e) => {
                    eprintln!("dxgi: {e} — fallback GDI");
                    input::clear_geometry(&geometry);
                    // Falha DXGI só marca o backend como quebrado se o
                    // desktop de input ainda é o default: um erro causado
                    // pela transição para o desktop seguro não pode
                    // condenar o DXGI na volta.
                    let now = desktop::follow_input_desktop().unwrap_or_else(|_| active_desktop.clone());
                    if now != active_desktop {
                        eprintln!("desktop de input: {active_desktop} → {now}");
                        active_desktop = now;
                    } else if desktop::is_default_desktop(&now) {
                        dxgi_failed = true;
                    }
                    rebuild_backend(&mut backend, &selection, &active_desktop, &mut dxgi_failed);
                    first_frame_deadline = Instant::now();
                    continue 'stream;
                }
            }
        };
        // Publica a geometria real de captura para o injetor de input: as
        // dimensões são as nativas da região capturada (não as reescaladas
        // de saída) e a origem no espaço virtual — incluindo origens
        // negativas de monitores à esquerda/acima do primário.
        match &backend {
            Backend::Dxgi(c) => input::publish_geometry(&geometry, c.width(), c.height(), c.origin_x(), c.origin_y()),
            Backend::DxgiAll(c) => input::publish_geometry(&geometry, c.width(), c.height(), c.origin_x(), c.origin_y()),
            Backend::Gdi(c) => {
                let g = c.region();
                input::publish_geometry(&geometry, g.width as u32, g.height as u32, g.origin_x, g.origin_y);
            }
        }
        let capture_ts = stream_t0.elapsed().as_millis() as u64;
        let frame = FrameRef { pixels: &pixels, width, height };
        last_encode_at = Some(Instant::now());
        // pixels volta ao capture DXGI para reutilização zero-alocação assim
        // que a conversão terminar de ler — posicionado após a conversão.

        let encode_start = Instant::now();
        // Mudança de dimensões de saída invalida o conteúdo preservado —
        // o próprio conversor detecta pelo tamanho e converte tudo.
        let (width, height) = convert::bgra_to_nv12_into(
            frame.pixels,
            frame.width,
            frame.height,
            params.max_width as usize,
            params.max_height as usize,
            dirty_rows.as_deref(),
            &mut nv12_persistent,
        );
        let nv12 = &nv12_persistent;
        // O buffer de pixels volta ao capture DXGI para reuso zero-alocação —
        // a conversão é a única leitora e já terminou.
        match &mut backend {
            Backend::Dxgi(c) => c.reclaim(pixels),
            Backend::DxgiAll(c) => c.reclaim(pixels),
            Backend::Gdi(_) => {}
        }

        let needs_new_encoder = match &encoder {
            None => true,
            Some(enc) => enc.width() != width as u32 || enc.height() != height as u32,
        };
        if needs_new_encoder {
            let enc_start = Instant::now();
            match encoder::H264Encoder::create(width as u32, height as u32, params.fps, params.bitrate_kbps) {
                Ok(enc) => {
                    eprintln!("init: encoder {}x{} em {}ms", width, height, enc_start.elapsed().as_millis());
                    encoder = Some(enc);
                }
                Err(e) => {
                    return Err(format!("encoder: {e}"));
                }
            }
        }
        let enc = encoder.as_mut().unwrap();
        if enc.bitrate_kbps() != params.bitrate_kbps {
            enc.set_bitrate_kbps(params.bitrate_kbps);
        }
        if keyframe_requested {
            enc.request_keyframe();
        }

        let units = match enc.encode(&nv12) {
            Ok(units) => units,
            Err(e) => {
                eprintln!("encode: {e} — recriando encoder");
                encoder = None;
                continue;
            }
        };
        if std::env::var_os("DMC_DXGI_DEBUG").is_some() {
            eprintln!("debug: encode {}x{} => {} units", width, height, units.len());
        }
        let encode_ms = encode_start.elapsed().as_millis() as u64;

        for unit in units {
            sequence += 1;
            let meta = serde_json::json!({
                "seq": sequence,
                "width": width,
                "height": height,
                "keyframe": unit.keyframe,
                "capture_ms": capture_ms,
                "encode_ms": encode_ms,
                "ts": capture_ts,
                "len": unit.data.len(),
            });
            let meta_bytes = meta.to_string().into_bytes();
            let len = (meta_bytes.len() as u32).to_be_bytes();
            if output.write_all(&len).is_err()
                || output.write_all(&meta_bytes).is_err()
                || output.write_all(&unit.data).is_err()
                || output.flush().is_err()
            {
                return Ok(()); // stdout fechado: o pai morreu
            }
        }
        if !first_frame_emitted && sequence > 0 {
            eprintln!("init: primeiro access unit emitido +{}ms", t0.elapsed().as_millis());
            first_frame_emitted = true;
        }

        // Ritmo alvo: compensa o tempo já gasto no quadro. No backend DXGI o
        // próprio AcquireNextFrame já absorve a maior parte do pacing; esta
        // compensação cobre o backend GDI e sobras residuais.
        let elapsed = frame_start.elapsed();
        if elapsed < frame_budget {
            std::thread::sleep(frame_budget - elapsed);
        }
    }
}
