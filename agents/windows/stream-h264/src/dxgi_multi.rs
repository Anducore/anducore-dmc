//! Compositor multi-output para o modo "todos os monitores": uma duplicação
//! DXGI por saída anexada ao desktop, compositada sobre o espaço virtual do
//! desktop em CPU, substituindo o BitBlt da área virtual inteira.
//!
//! Cada saída recebe uma thread de captura dedicada — a duplicação é por
//! saída e por adaptador, então outputs em GPUs diferentes ganham cada qual
//! seu dispositivo D3D11. O bloqueio de tela estática é preservado: cada
//! thread dorme no próprio AcquireNextFrame e o compositor dorme no canal de
//! notificações, mantendo CPU ~zero quando nada muda — a propriedade que o
//! polling GDI nunca teve.
//!
//! Custos comparados ao caminho GDI do modo all:
//! - o readback copia somente as linhas sujas de cada saída para o canvas,
//!   em vez de ~25-100MB de BitBlt+GetDIBits por quadro;
//! - cada quadro é atômico por saída, sem tearing dentro de cada monitor;
//! - dirty rects do compositor DWM limitam também a conversão NV12.
//!
//! Limites mantidos por decisão (mesma política do backend mono-output):
//! - saída rotacionada não é compositável sem rotação em GPU — a presença de
//!   qualquer saída rotacionada derruba o backend inteiro para GDI;
//! - desktop seguro (Winlogon/UAC) não é duplicável — o chamador só escolhe
//!   este backend no desktop "default";
//! - monitores sem output DXGI anexado (incluindo espelhamento/driver
//!   indireto) não entram no conjunto — quedas explícitas para GDI.

use std::collections::BTreeSet;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc;
use std::sync::{Arc, Mutex};
use std::thread::JoinHandle;
use std::time::{Duration, Instant};

use windows::core::Interface;
use windows::Win32::Graphics::Direct3D::D3D_DRIVER_TYPE_UNKNOWN;
use windows::Win32::Graphics::Direct3D11::{
    D3D11CreateDevice, ID3D11Device, ID3D11DeviceContext, ID3D11Texture2D, D3D11_CPU_ACCESS_READ,
    D3D11_MAP_READ, D3D11_SDK_VERSION, D3D11_TEXTURE2D_DESC, D3D11_USAGE_STAGING,
};
use windows::Win32::Graphics::Dxgi::Common::{DXGI_FORMAT_B8G8R8A8_UNORM, DXGI_MODE_ROTATION_IDENTITY};
use windows::Win32::Graphics::Dxgi::{
    CreateDXGIFactory1, IDXGIAdapter, IDXGIAdapter1, IDXGIFactory1, IDXGIOutput1,
    IDXGIOutputDuplication, IDXGIResource, DXGI_ERROR_ACCESS_LOST, DXGI_ERROR_WAIT_TIMEOUT,
    DXGI_OUTDUPL_FRAME_INFO, DXGI_OUTDUPL_MOVE_RECT,
};
use windows::Win32::UI::WindowsAndMessaging::{
    GetSystemMetrics, SM_CXVIRTUALSCREEN, SM_CYVIRTUALSCREEN, SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN,
};

use crate::dxgi::{decode_device_name, BlockingCapture, DxgiFrame};

/// Teto de rects consultados por quadro — mesmo critério do backend
/// mono-output: além dele a saída inteira é tratada como suja.
const MAX_DIRTY_RECTS: usize = 256;
/// Intervalo entre reenumerações de topologia: acrescenta/remove saídas sem
/// precisar de evento do sistema. Curto o bastante para convergir rápido em
/// hot-plug, longo o bastante para não custar nada ocioso.
const TOPOLOGY_CHECK_INTERVAL: Duration = Duration::from_secs(2);
/// Tentativas extras de reenumeração quando um worker morre e a assinatura
/// não mudou ainda: detach/attach de saída não é atômico e a enumeração pode
/// mostrar o estado antigo por uma fração do tempo de transição.
const TOPOLOGY_SETTLE_RETRIES: u32 = 10;
const TOPOLOGY_SETTLE_DELAY: Duration = Duration::from_millis(300);
/// Reconstruções por óbito com assinatura estável antes de condenar o
/// backend: cobre duplicações invalidadas por transição sem mudança na
/// enumeração (modo clone reanexa a mesma saída), mas estoura em falha real.
const MAX_DEAD_REBUILDS: u32 = 3;
/// Timeout do AcquireNextFrame dos workers: limita o tempo de reação ao
/// stop sem busy-loop — cada thread acorda a cada 500ms no máximo.
const WORKER_ACQUIRE_TIMEOUT_MS: u32 = 500;

/// Descrição de uma saída DXGI anexada ao desktop, na topologia corrente.
#[derive(Clone)]
struct OutputDesc {
    adapter: IDXGIAdapter1,
    output: IDXGIOutput1,
    name: String,
    /// Posição na área virtual do desktop, em coordenadas absolutas.
    x: i32,
    y: i32,
    width: u32,
    height: u32,
}

/// Assinatura estável da topologia para comparação barata: qualquer mudança
/// de conjunto, posição ou dimensão dispara reconstrução completa.
fn topology_signature(outputs: &[OutputDesc]) -> BTreeSet<(String, i32, i32, u32, u32)> {
    outputs
        .iter()
        .map(|o| (o.name.clone(), o.x, o.y, o.width, o.height))
        .collect()
}

/// Enumera todas as saídas DXGI anexadas ao desktop em todos os adaptadores.
/// Saídas rotacionadas são recusadas — o compositor não rotaciona pixels e o
/// fallback correto é o GDI, que já entrega a imagem girada pelo sistema.
fn enumerate_outputs() -> Result<Vec<OutputDesc>, String> {
    unsafe {
        let factory: IDXGIFactory1 =
            CreateDXGIFactory1().map_err(|e| format!("CreateDXGIFactory1: {e}"))?;
        let mut outputs = Vec::new();
        for adapter_index in 0..64 {
            let adapter: IDXGIAdapter1 = match factory.EnumAdapters1(adapter_index) {
                Ok(adapter) => adapter,
                Err(_) => break,
            };
            for output_index in 0..64 {
                let output = match adapter.EnumOutputs(output_index) {
                    Ok(output) => output,
                    Err(_) => break,
                };
                let desc = match output.GetDesc() {
                    Ok(desc) => desc,
                    Err(_) => continue,
                };
                if !desc.AttachedToDesktop.as_bool() {
                    continue;
                }
                if desc.Rotation != DXGI_MODE_ROTATION_IDENTITY {
                    return Err(format!(
                        "a saída {} está rotacionada; composição multi-output exige fallback GDI",
                        decode_device_name(&desc.DeviceName)
                    ));
                }
                let output1: IDXGIOutput1 = output.cast().map_err(|e| format!("IDXGIOutput1: {e}"))?;
                outputs.push(OutputDesc {
                    adapter: adapter.clone(),
                    output: output1,
                    name: decode_device_name(&desc.DeviceName),
                    x: desc.DesktopCoordinates.left,
                    y: desc.DesktopCoordinates.top,
                    width: (desc.DesktopCoordinates.right - desc.DesktopCoordinates.left) as u32,
                    height: (desc.DesktopCoordinates.bottom - desc.DesktopCoordinates.top) as u32,
                });
            }
        }
        if outputs.is_empty() {
            return Err("nenhuma saída DXGI anexada ao desktop".into());
        }
        Ok(outputs)
    }
}

/// Buffer acumulado de uma saída: imagem completa mais o mapa de linhas
/// sujas desde a última coleta do compositor.
struct OutputAccum {
    pixels: Vec<u8>,
    dirty_rows: Vec<bool>,
    /// El worker ya escribió al menos un frame en este accum — tras una
    /// reconstrucción el compositor espera esta señal antes de entregar el
    /// canvas para no publicar regiones en negro.
    produced: bool,
}

/// Estado compartilhado entre compositor e workers.
struct SharedState {
    /// Saídas cujo worker encerrou com falha. A morte de worker não condena
    /// o backend por si: uma saída desanexada derruba o AcquireNextFrame com
    /// INVALID_CALL (não ACCESS_LOST), e a reenumeração de topologia é quem
    /// decide — assinatura nova reconstrói; assinatura igual é falha genuína.
    dead: Mutex<Vec<String>>,
    stop: AtomicBool,
}

/// Metadados por saída acessíveis ao compositor.
struct OutputSlot {
    /// Origem da saída no canvas (coordenadas relativas ao canto superior
    /// esquerdo da área virtual — sempre >= 0).
    canvas_x: i32,
    canvas_y: i32,
    width: u32,
    accum: Arc<Mutex<OutputAccum>>,
}

/// Compositor DXGI do desktop virtual completo.
pub struct DxgiAllCapture {
    slots: Vec<OutputSlot>,
    /// Canal de "saída produziu frame": o compositor dorme nele como o
    /// backend mono-output dorme no AcquireNextFrame.
    notify_rx: mpsc::Receiver<usize>,
    notify_tx: mpsc::Sender<usize>,
    workers: Vec<JoinHandle<()>>,
    shared: Arc<SharedState>,
    /// Canvas entregue ao chamador — acumula todas as saídas; somente as
    /// linhas sujas reportadas são recopiadas a cada quadro.
    pixels: Vec<u8>,
    spare: Vec<u8>,
    dirty_rows: Vec<bool>,
    width: u32,
    height: u32,
    origin_x: i32,
    origin_y: i32,
    signature: BTreeSet<(String, i32, i32, u32, u32)>,
    last_topology_check: Instant,
    /// Reconstruções por óbito sem mudança de topologia desde a última
    /// entrega de frame — estoura a cota só em falha persistente real.
    dead_rebuilds: u32,
}

impl DxgiAllCapture {
    pub fn new() -> Result<Self, String> {
        let outputs = enumerate_outputs()?;
        let (origin_x, origin_y, width, height) = virtual_screen_rect();
        let (notify_tx, notify_rx) = mpsc::channel();
        let mut capture = Self {
            slots: Vec::new(),
            notify_rx,
            notify_tx,
            workers: Vec::new(),
            shared: Arc::new(SharedState { dead: Mutex::new(Vec::new()), stop: AtomicBool::new(false) }),
            pixels: Vec::new(),
            spare: Vec::new(),
            dirty_rows: Vec::new(),
            width: width as u32,
            height: height as u32,
            origin_x,
            origin_y,
            signature: BTreeSet::new(),
            last_topology_check: Instant::now(),
            dead_rebuilds: 0,
        };
        capture.build_workers(outputs, origin_x, origin_y)?;
        Ok(capture)
    }

    fn build_workers(&mut self, outputs: Vec<OutputDesc>, origin_x: i32, origin_y: i32) -> Result<(), String> {
        self.signature = topology_signature(&outputs);
        self.slots.clear();
        self.workers.clear();
        self.dirty_rows = vec![true; self.height as usize];
        for (index, desc) in outputs.iter().enumerate() {
            let accum = Arc::new(Mutex::new(OutputAccum {
                pixels: vec![0u8; (desc.width * desc.height * 4) as usize],
                dirty_rows: vec![true; desc.height as usize],
                produced: false,
            }));
            self.slots.push(OutputSlot {
                canvas_x: desc.x - origin_x,
                canvas_y: desc.y - origin_y,
                width: desc.width,
                accum: accum.clone(),
            });
            let shared = self.shared.clone();
            let notify = self.notify_tx.clone();
            let desc = desc.clone();
            let handle = std::thread::Builder::new()
                .name(format!("dmc-dxgi-out{index}"))
                .spawn(move || output_worker(index, desc, accum, shared, notify))
                .map_err(|e| format!("spawn do worker DXGI {index}: {e}"))?;
            self.workers.push(handle);
        }
        self.pixels = vec![0u8; (self.width * self.height * 4) as usize];
        Ok(())
    }

    /// Para todos os workers e drena o estado para reconstrução.
    fn stop_workers(&mut self) {
        self.shared.stop.store(true, Ordering::SeqCst);
        for handle in self.workers.drain(..) {
            let _ = handle.join();
        }
        self.shared.stop.store(false, Ordering::SeqCst);
        // Tokens pendentes referenciam workers mortos: drena o canal e a
        // lista de óbitos — qualquer falha registrada até aqui pertence à
        // topologia antiga e não pode condenar a nova.
        while self.notify_rx.try_recv().is_ok() {}
        if let Ok(mut dead) = self.shared.dead.lock() {
            dead.clear();
        }
    }

    /// Aguarda o próximo quadro de qualquer saída até `timeout_ms` e devolve
    /// o canvas acumulado com as linhas sujas. `Ok(None)` = tela estática,
    /// mesmo contrato do backend mono-output.
    fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String> {
        // Worker morto é suspeita de mudança de topologia ainda não refletida
        // na enumeração periódica: força a reenumeração imediata. Saída que
        // aparece/desaparece sem derrubar worker é coberta pelo intervalo.
        let dead = self.take_dead();
        if !dead.is_empty() || self.last_topology_check.elapsed() >= TOPOLOGY_CHECK_INTERVAL {
            self.last_topology_check = Instant::now();
            // Worker morto com assinatura inalterada pode ser uma transição
            // em andamento (o attach da saída nova demora a refletir na
            // enumeração): aguarda a topologia assentar antes de condenar.
            for attempt in 0..=TOPOLOGY_SETTLE_RETRIES {
                match enumerate_outputs() {
                    Ok(outputs) => {
                        if topology_signature(&outputs) != self.signature {
                            let (ox, oy, w, h) = virtual_screen_rect();
                            eprintln!("dxgi-all: topologia mudou — reconstruindo compositor");
                            self.stop_workers();
                            self.width = w as u32;
                            self.height = h as u32;
                            self.origin_x = ox;
                            self.origin_y = oy;
                            self.build_workers(outputs, ox, oy)?;
                            self.dead_rebuilds = 0;
                            break;
                        }
                        if dead.is_empty() {
                            break;
                        }
                        if attempt == TOPOLOGY_SETTLE_RETRIES {
                            // Assinatura estável e a saída morreu: a duplicação
                            // foi invalidada pela transição sem o anexo sumir
                            // (ex.: modo clone) — reconstrói os workers em vez
                            // de condenar. Óbitos recorrentes estouram a cota
                            // e aí sim condenam o backend.
                            self.dead_rebuilds += 1;
                            if self.dead_rebuilds > MAX_DEAD_REBUILDS {
                                return Err(dead.into_iter().next().unwrap());
                            }
                            eprintln!("dxgi-all: saída morta com topologia estável — reconstruindo workers");
                            let (ox, oy, w, h) = virtual_screen_rect();
                            self.stop_workers();
                            self.width = w as u32;
                            self.height = h as u32;
                            self.origin_x = ox;
                            self.origin_y = oy;
                            self.build_workers(outputs, ox, oy)?;
                            break;
                        }
                    }
                    Err(e) => {
                        if dead.is_empty() || attempt == TOPOLOGY_SETTLE_RETRIES {
                            return Err(format!("dxgi-all: reenumeração de topologia: {e}"));
                        }
                    }
                }
                std::thread::sleep(TOPOLOGY_SETTLE_DELAY);
            }
        }
        match self.notify_rx.recv_timeout(Duration::from_millis(timeout_ms.max(1) as u64)) {
            Err(mpsc::RecvTimeoutError::Timeout) => return Ok(None),
            Err(mpsc::RecvTimeoutError::Disconnected) => {
                return Err("dxgi-all: todos os workers encerraram".into())
            }
            Ok(_) => {}
        }
        // Garante o canvas: um quadro que saiu sem reclaim deixa self.pixels
        // vazio e a fusão abaixo seria descartada pelos limites de cópia.
        let need = (self.width * self.height * 4) as usize;
        if self.pixels.len() != need {
            self.pixels = vec![0u8; need];
        }
        if self.dirty_rows.len() != self.height as usize {
            self.dirty_rows = vec![true; self.height as usize];
        }
        // Drena todas as saídas que produziram até agora y funde as linhas
        // sujas de cada accum no canvas entregue.
        self.merge_notified();
        // Tras una reconstrucción, una salida aún no compuesta entregaría su
        // región en negro: espera (acotado) la primera aportación de cada
        // slot antes de entregar el canvas.
        let mut extra_ms = (timeout_ms as u64).max(50);
        while !self.all_produced() && extra_ms > 0 {
            match self.notify_rx.recv_timeout(Duration::from_millis(100)) {
                Ok(_) => self.merge_notified(),
                Err(mpsc::RecvTimeoutError::Timeout) => {}
                Err(mpsc::RecvTimeoutError::Disconnected) => break,
            }
            extra_ms = extra_ms.saturating_sub(100);
        }
        let pixels = std::mem::replace(&mut self.pixels, std::mem::take(&mut self.spare));
        let dirty = std::mem::replace(&mut self.dirty_rows, vec![false; self.height as usize]);
        // Frame entregue: as reconstruções por óbito estão saudáveis.
        self.dead_rebuilds = 0;
        Ok(Some(DxgiFrame {
            pixels,
            width: self.width as usize,
            height: self.height as usize,
            dirty_rows: Some(dirty),
        }))
    }

    /// Drena los índices notificados y funde las líneas sucias de cada
    /// accum en el canvas — la única copia por frame es proporcional al
    /// área alterada, no al área total.
    fn merge_notified(&mut self) {
        let mut notified: Vec<usize> = Vec::with_capacity(4);
        while let Ok(index) = self.notify_rx.try_recv() {
            notified.push(index);
        }
        let canvas_row = self.width as usize * 4;
        for index in notified {
            if index >= self.slots.len() {
                continue;
            }
            let slot = &self.slots[index];
            let mut accum = match slot.accum.lock() {
                Ok(a) => a,
                Err(_) => continue,
            };
            let start_row = slot.canvas_y.max(0) as usize;
            let span_len = (slot.width as usize) * 4;
            let OutputAccum { pixels: acc_pixels, dirty_rows: acc_dirty, .. } = &mut *accum;
            for (row, dirty) in acc_dirty.iter_mut().enumerate() {
                if !*dirty {
                    continue;
                }
                *dirty = false;
                let canvas_y = start_row + row;
                if canvas_y >= self.height as usize {
                    break;
                }
                let src_off = row * span_len;
                let dst_off = canvas_y * canvas_row + (slot.canvas_x.max(0) as usize) * 4;
                if src_off + span_len <= acc_pixels.len() && dst_off + span_len <= self.pixels.len() {
                    self.pixels[dst_off..dst_off + span_len]
                        .copy_from_slice(&acc_pixels[src_off..src_off + span_len]);
                    if canvas_y < self.dirty_rows.len() {
                        self.dirty_rows[canvas_y] = true;
                    }
                }
            }
        }
    }

    /// True cuando todos los slots ya aportaron al menos un frame desde la
    /// última construcción — el canvas entonces no tiene regiones en negro.
    fn all_produced(&self) -> bool {
        self.slots.iter().all(|s| {
            s.accum.lock().map(|a| a.produced).unwrap_or(true)
        })
    }

    /// Consome a lista de workers mortos desde a última verificação.
    fn take_dead(&self) -> Vec<String> {
        self.shared
            .dead
            .lock()
            .ok()
            .map(|mut d| std::mem::take(&mut *d))
            .unwrap_or_default()
    }

    /// Recebe o buffer devolvido pelo chamador para reutilização.
    fn reclaim(&mut self, pixels: Vec<u8>) {
        self.spare = pixels;
    }
}

impl BlockingCapture for DxgiAllCapture {
    fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String> {
        DxgiAllCapture::capture(self, timeout_ms)
    }
    fn reclaim(&mut self, pixels: Vec<u8>) {
        DxgiAllCapture::reclaim(self, pixels);
    }
    fn width(&self) -> u32 {
        self.width
    }
    fn height(&self) -> u32 {
        self.height
    }
    fn origin_x(&self) -> i32 {
        self.origin_x
    }
    fn origin_y(&self) -> i32 {
        self.origin_y
    }
}

impl Drop for DxgiAllCapture {
    fn drop(&mut self) {
        self.shared.stop.store(true, Ordering::SeqCst);
        for handle in self.workers.drain(..) {
            let _ = handle.join();
        }
    }
}

fn virtual_screen_rect() -> (i32, i32, i32, i32) {
    unsafe {
        (
            GetSystemMetrics(SM_XVIRTUALSCREEN),
            GetSystemMetrics(SM_YVIRTUALSCREEN),
            GetSystemMetrics(SM_CXVIRTUALSCREEN),
            GetSystemMetrics(SM_CYVIRTUALSCREEN),
        )
    }
}

/// Loop de captura de uma saída: adquire frames, copia linhas sujas para o
/// accum próprio e notifica o compositor. O dispositivo D3D11 é criado sobre
/// o adaptador da saída — outputs em GPUs diferentes nunca compartilham
/// recursos. Falhas registram a saída na lista de mortos do estado
/// compartilhado; o compositor decide se é mudança de topologia (reconstrói
/// os workers) ou falha genuína (condena o backend para o fallback GDI).
fn output_worker(
    index: usize,
    desc: OutputDesc,
    accum: Arc<Mutex<OutputAccum>>,
    shared: Arc<SharedState>,
    notify: mpsc::Sender<usize>,
) {
    if let Err(e) = output_worker_run(&desc, &accum, &shared, &notify, index) {
        if !shared.stop.load(Ordering::SeqCst) {
            if let Ok(mut dead) = shared.dead.lock() {
                dead.push(format!("{}: {e}", desc.name));
            }
        }
    }
    // Notificação final garante que o compositor desperte e veja o óbito.
    let _ = notify.send(usize::MAX);
}

fn output_worker_run(
    desc: &OutputDesc,
    accum: &Arc<Mutex<OutputAccum>>,
    shared: &Arc<SharedState>,
    notify: &mpsc::Sender<usize>,
    index: usize,
) -> Result<(), String> {
    unsafe {
        let mut device = None;
        let mut context = None;
        let adapter_base: IDXGIAdapter =
            desc.adapter.cast().map_err(|e| format!("IDXGIAdapter: {e}"))?;
        // pAdapter explícito exige DriverType UNKNOWN — HARDWARE é só para
        // o caso padrão (adapter nulo) e retorna E_INVALIDARG aqui.
        D3D11CreateDevice(
            Some(&adapter_base),
            D3D_DRIVER_TYPE_UNKNOWN,
            Default::default(),
            Default::default(),
            None,
            D3D11_SDK_VERSION,
            Some(&mut device),
            None,
            Some(&mut context),
        )
        .map_err(|e| format!("D3D11CreateDevice: {e}"))?;
        let device: ID3D11Device = device.ok_or("D3D11CreateDevice sem dispositivo")?;
        let context: ID3D11DeviceContext = context.ok_or("D3D11CreateDevice sem contexto")?;

        let mut duplication: Option<IDXGIOutputDuplication> = None;
        let mut staging: Option<ID3D11Texture2D> = None;
        let mut staging_w = 0u32;
        let mut staging_h = 0u32;
        let mut dirty_rects = vec![windows::Win32::Foundation::RECT::default(); MAX_DIRTY_RECTS];
        let mut move_rects = vec![DXGI_OUTDUPL_MOVE_RECT::default(); MAX_DIRTY_RECTS];
        let mut need_full = true;

        'worker: loop {
            if shared.stop.load(Ordering::SeqCst) {
                return Ok(());
            }
            if duplication.is_none() {
                duplication = Some(
                    desc.output
                        .DuplicateOutput(&device)
                        .map_err(|e| format!("DuplicateOutput: {e}"))?,
                );
                // Nova duplicação: o primeiro frame entrega a imagem íntegra.
                need_full = true;
            }
            let dup = duplication.clone().unwrap();
            let mut info = DXGI_OUTDUPL_FRAME_INFO::default();
            let mut resource: Option<IDXGIResource> = None;
            let acquired = dup.AcquireNextFrame(WORKER_ACQUIRE_TIMEOUT_MS, &mut info, &mut resource);
            if let Err(e) = acquired {
                if e.code() == DXGI_ERROR_WAIT_TIMEOUT {
                    continue 'worker;
                }
                if e.code() == DXGI_ERROR_ACCESS_LOST {
                    // Troca de modo/sessão nesta saída: recria a duplicação.
                    duplication = None;
                    continue 'worker;
                }
                return Err(format!("AcquireNextFrame: {e}"));
            }
            let resource = match resource {
                Some(r) => r,
                None => {
                    let _ = dup.ReleaseFrame();
                    continue 'worker;
                }
            };
            let texture: ID3D11Texture2D = match resource.cast() {
                Ok(t) => t,
                Err(e) => {
                    let _ = dup.ReleaseFrame();
                    return Err(format!("texture do frame: {e}"));
                }
            };
            let tex_desc = {
                let mut d = D3D11_TEXTURE2D_DESC::default();
                texture.GetDesc(&mut d);
                d
            };
            if tex_desc.Width != staging_w || tex_desc.Height != staging_h || staging.is_none() {
                let staging_desc = D3D11_TEXTURE2D_DESC {
                    Width: tex_desc.Width,
                    Height: tex_desc.Height,
                    MipLevels: 1,
                    ArraySize: 1,
                    Format: DXGI_FORMAT_B8G8R8A8_UNORM,
                    SampleDesc: windows::Win32::Graphics::Dxgi::Common::DXGI_SAMPLE_DESC {
                        Count: 1,
                        Quality: 0,
                    },
                    Usage: D3D11_USAGE_STAGING,
                    BindFlags: Default::default(),
                    CPUAccessFlags: D3D11_CPU_ACCESS_READ.0 as u32,
                    MiscFlags: Default::default(),
                };
                let mut texture_out = None;
                if let Err(e) = device.CreateTexture2D(&staging_desc, None, Some(&mut texture_out)) {
                    let _ = dup.ReleaseFrame();
                    return Err(format!("CreateTexture2D staging: {e}"));
                }
                staging = texture_out;
                staging_w = tex_desc.Width;
                staging_h = tex_desc.Height;
                need_full = true;
            }
            // Dimensões fora do esperado pela topologia (modo trocado sem
            // ACCESS_LOST): realoca o accum e marca a saída inteira suja.
            {
                let mut acc = match accum.lock() {
                    Ok(a) => a,
                    Err(_) => {
                        let _ = dup.ReleaseFrame();
                        return Ok(());
                    }
                };
                let want_len = (staging_w * staging_h * 4) as usize;
                if acc.pixels.len() != want_len {
                    acc.pixels = vec![0u8; want_len];
                    acc.dirty_rows = vec![true; staging_h as usize];
                }
            }

            // Linhas sujas locais: dirty rects + move rects (origem e
            // destino) — mesmo mapeamento de linhas do backend mono-output.
            let mut local_dirty = vec![false; staging_h as usize];
            let mut degraded = need_full;
            let mark = |top: i32, bottom: i32, rows: &mut Vec<bool>| {
                let t = top.max(0) as usize;
                let b = (bottom.max(0) as usize).min(rows.len());
                for row in rows.iter_mut().take(b).skip(t) {
                    *row = true;
                }
            };
            if !degraded {
                let mut required: u32 = 0;
                if dup
                    .GetFrameDirtyRects(
                        (MAX_DIRTY_RECTS * std::mem::size_of::<windows::Win32::Foundation::RECT>()) as u32,
                        dirty_rects.as_mut_ptr(),
                        &mut required,
                    )
                    .is_ok()
                {
                    let count = required as usize / std::mem::size_of::<windows::Win32::Foundation::RECT>();
                    if count > MAX_DIRTY_RECTS {
                        degraded = true;
                    } else {
                        for rect in dirty_rects.iter().take(count) {
                            mark(rect.top, rect.bottom, &mut local_dirty);
                        }
                    }
                } else {
                    degraded = true;
                }
                let mut move_required: u32 = 0;
                if !degraded
                    && dup
                        .GetFrameMoveRects(
                            (MAX_DIRTY_RECTS * std::mem::size_of::<DXGI_OUTDUPL_MOVE_RECT>()) as u32,
                            move_rects.as_mut_ptr(),
                            &mut move_required,
                        )
                        .is_ok()
                {
                    let count = move_required as usize / std::mem::size_of::<DXGI_OUTDUPL_MOVE_RECT>();
                    if count > MAX_DIRTY_RECTS {
                        degraded = true;
                    } else {
                        for mv in move_rects.iter().take(count) {
                            if mv.SourcePoint.x == mv.DestinationRect.left
                                && mv.SourcePoint.y == mv.DestinationRect.top
                            {
                                continue;
                            }
                            let move_height = mv.DestinationRect.bottom - mv.DestinationRect.top;
                            mark(mv.SourcePoint.y, mv.SourcePoint.y.saturating_add(move_height), &mut local_dirty);
                            mark(mv.DestinationRect.top, mv.DestinationRect.bottom, &mut local_dirty);
                        }
                    }
                }
            }
            if degraded {
                for row in local_dirty.iter_mut() {
                    *row = true;
                }
            }

            let staging_tex = staging.clone().unwrap();
            context.CopyResource(&staging_tex, &texture);
            let mut mapped = Default::default();
            if let Err(e) = context.Map(&staging_tex, 0, D3D11_MAP_READ, 0, Some(&mut mapped)) {
                let _ = dup.ReleaseFrame();
                return Err(format!("Map staging: {e}"));
            }
            if !mapped.pData.is_null() {
                let src = mapped.pData as *const u8;
                let pitch = mapped.RowPitch as usize;
                let row_bytes = (staging_w * 4) as usize;
                if std::env::var_os("DMC_DXGI_DEBUG").is_some() {
                    let mut nz = 0usize;
                    for i in 0..(pitch * staging_h as usize).min(4_000_000) {
                        if *src.add(i) != 0 {
                            nz += 1;
                        }
                    }
                    eprintln!(
                        "dxgi-all[{}] {} tex={}x{} fmt={} pitch={} dirty_spans={} staging_nz={}",
                        desc.name, index, staging_w, staging_h, tex_desc.Format.0, pitch,
                        local_dirty.iter().filter(|d| **d).count(), nz
                    );
                }
                let mut acc = match accum.lock() {
                    Ok(a) => a,
                    Err(_) => {
                        context.Unmap(&staging_tex, 0);
                        let _ = dup.ReleaseFrame();
                        return Ok(());
                    }
                };
                // Spans contíguos de linhas sujas — um memcpy por span.
                let mut y = 0usize;
                let height = staging_h as usize;
                while y < height {
                    if !local_dirty[y] {
                        y += 1;
                        continue;
                    }
                    let start = y;
                    while y < height && local_dirty[y] {
                        y += 1;
                    }
                    let span = y - start;
                    let src_off = start * pitch;
                    let dst_off = start * row_bytes;
                    if src_off + row_bytes * span <= (height * pitch) && dst_off + row_bytes * span <= acc.pixels.len() {
                        std::ptr::copy_nonoverlapping(
                            src.add(src_off),
                            acc.pixels.as_mut_ptr().add(dst_off),
                            row_bytes * span,
                        );
                        for row in acc.dirty_rows.iter_mut().take(y).skip(start) {
                            *row = true;
                        }
                    }
                }
                acc.produced = true;
            }
            context.Unmap(&staging_tex, 0);
            let _ = dup.ReleaseFrame();
            need_full = false;
            if notify.send(index).is_err() {
                return Ok(()); // compositor morreu
            }
        }
    }
}


#[cfg(test)]
mod tests {
    /// Teste de integração manual (requer sessão gráfica com desktop):
    /// compõe a área virtual completa e grava o canvas BGRA em PPM para
    /// inspeção visual. `cargo test -- --ignored dxgi_all_dump`.
    #[test]
    #[ignore]
    fn dxgi_all_dump_canvas() {
        let mut cap = super::DxgiAllCapture::new().expect("compositor deve construir");
        // O primeiro quadro de cada duplicação pode chegar vazio (o DWM ainda
        // não compôs): aguarda até ~10 aquisições para ter conteúdo real.
        let mut frame = None;
        for i in 0..40 {
            if let Ok(Some(f)) = cap.capture(250) {
                let nz = f.pixels.iter().filter(|b| **b != 0).count();
                eprintln!("quadro {i}: {}x{} nonzero={}", f.width, f.height, nz);
                frame = Some(f);
                if nz > 0 && i >= 1 {
                    break;
                }
            }
        }
        let f = frame.expect("compositor deve produzir frame");
        let path = std::env::temp_dir().join("dmc-dxgi-all.ppm");
        let mut out = format!("P6\n{} {}\n255\n", f.width, f.height).into_bytes();
        for px in f.pixels.chunks_exact(4) {
            out.extend_from_slice(&[px[2], px[1], px[0]]); // BGRA→RGB
        }
        std::fs::write(&path, &out).unwrap();
        eprintln!("canvas {}x{} gravado em {}", f.width, f.height, path.display());
    }
}
