//! Captura por DXGI Desktop Duplication — o mesmo mecanismo que o DWService
//! e demais ferramentas modernas usam no Windows 8+.
//!
//! Vantagens decisivas sobre GDI BitBlt:
//! - cada quadro é uma cópia atômica da composição do DWM: tearing é
//!   estruturalmente impossível;
//! - a cópia acontece na GPU, sem o custo de CPU de 60-90ms/quadro do BitBlt;
//! - AcquireNextFrame bloqueia até haver atualização real: tela estática
//!   consome CPU zero em vez de capturar a mesma imagem repetidamente;
//! - os dirty rects do compositor delimitam exatamente o que mudou: a cópia
//!   de readback e a conversão posterior processam somente as linhas afetadas,
//!   o que reduz drasticamente o custo em desktops quase estáticos — o caso
//!   dominante do uso real.
//!
//! Limitação conhecida da primeira etapa: captura apenas o monitor primário
//! (a duplicação é por saída). Quando a duplicação não está disponível —
//! sessão 0, secure desktop, plataforma sem WDDM — o chamador cai para GDI.

use windows::core::Interface;
use windows::Win32::Foundation::RECT;
use windows::Win32::Graphics::Direct3D::D3D_DRIVER_TYPE_HARDWARE;
use windows::Win32::Graphics::Direct3D11::{
    D3D11CreateDevice, ID3D11Device, ID3D11DeviceContext, ID3D11Texture2D, D3D11_CPU_ACCESS_READ,
    D3D11_MAP_READ, D3D11_SDK_VERSION, D3D11_TEXTURE2D_DESC, D3D11_USAGE_STAGING,
};
use windows::Win32::Graphics::Dxgi::Common::DXGI_FORMAT_B8G8R8A8_UNORM;
use windows::Win32::Graphics::Dxgi::{
    CreateDXGIFactory1, DXGI_ERROR_ACCESS_LOST, DXGI_ERROR_WAIT_TIMEOUT, IDXGIAdapter1,
    IDXGIFactory1, IDXGIOutput1, IDXGIOutputDuplication, IDXGIResource, DXGI_OUTDUPL_FRAME_INFO,
    DXGI_OUTDUPL_MOVE_RECT,
};

/// Teto de rects consultados por quadro; além dele o quadro inteiro é
/// tratado como sujo — cenário raro e o fallback correto é conservador.
const MAX_DIRTY_RECTS: usize = 256;

pub struct DxgiCapture {
    device: ID3D11Device,
    context: ID3D11DeviceContext,
    duplication: Option<IDXGIOutputDuplication>,
    staging: Option<ID3D11Texture2D>,
    width: u32,
    height: u32,
    // Buffer contíguo persistente da imagem acumulada da tela: somente as
    // linhas sujas são copiadas do staging a cada quadro; as demais já estão
    // corretas de quadros anteriores. Persistente também para eliminar a
    // realocação de ~7MB por quadro.
    pixels: Vec<u8>,
    dirty_rects: Vec<RECT>,
    move_rects: Vec<DXGI_OUTDUPL_MOVE_RECT>,
}

pub struct DxgiFrame {
    /// Buffer contíguo da imagem acumulada — propriedade transferida ao
    /// chamador durante a conversão para contornar o empréstimo do capture,
    /// e devolvida pelo método `reclaim` para reutilização zero-alocação.
    pub pixels: Vec<u8>,
    pub width: usize,
    pub height: usize,
    /// Mapa de linhas sujas em coordenadas da imagem fonte, ou None quando o
    /// quadro inteiro deve ser tratado como sujo (primeiro quadro, troca de
    /// modo, erro/overflow na consulta). A granularidade por linha ignora o
    /// recorte horizontal dos rects — o custo de copiar algumas colunas a
    /// mais é irrisório frente à simplicidade dos spans contíguos.
    pub dirty_rows: Option<Vec<bool>>,
}

impl DxgiCapture {
    pub fn new() -> Result<Self, String> {
        unsafe {
            let mut device = None;
            let mut context = None;
            D3D11CreateDevice(
                None,
                D3D_DRIVER_TYPE_HARDWARE,
                Default::default(),
                Default::default(),
                None,
                D3D11_SDK_VERSION,
                Some(&mut device),
                None,
                Some(&mut context),
            )
            .map_err(|e| format!("D3D11CreateDevice: {e}"))?;
            let device = device.ok_or("D3D11CreateDevice sem dispositivo")?;
            let context = context.ok_or("D3D11CreateDevice sem contexto")?;
            let mut capture = Self {
                device,
                context,
                duplication: None,
                staging: None,
                width: 0,
                height: 0,
                pixels: Vec::new(),
                dirty_rects: vec![RECT::default(); MAX_DIRTY_RECTS],
                move_rects: vec![DXGI_OUTDUPL_MOVE_RECT::default(); MAX_DIRTY_RECTS],
            };
            capture.create_duplication()?;
            Ok(capture)
        }
    }

    unsafe fn create_duplication(&mut self) -> Result<(), String> {
        let factory: IDXGIFactory1 =
            CreateDXGIFactory1().map_err(|e| format!("CreateDXGIFactory1: {e}"))?;
        let adapter: IDXGIAdapter1 = factory
            .EnumAdapters1(0)
            .map_err(|e| format!("EnumAdapters1: {e}"))?;
        let output = adapter
            .EnumOutputs(0)
            .map_err(|e| format!("EnumOutputs: {e}"))?;
        let output1: IDXGIOutput1 = output.cast().map_err(|e| format!("IDXGIOutput1: {e}"))?;
        let duplication = output1
            .DuplicateOutput(&self.device)
            .map_err(|e| format!("DuplicateOutput: {e}"))?;
        // DuplicateOutput (sem lista de formatos) entrega sempre B8G8R8A8.
        let desc = duplication.GetDesc();
        self.width = desc.ModeDesc.Width;
        self.height = desc.ModeDesc.Height;
        self.staging = None;
        self.duplication = Some(duplication);
        Ok(())
    }

    unsafe fn ensure_staging(&mut self) -> Result<(), String> {
        if self.staging.is_some() {
            return Ok(());
        }
        let desc = D3D11_TEXTURE2D_DESC {
            Width: self.width,
            Height: self.height,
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
        let mut texture = None;
        self.device
            .CreateTexture2D(&desc, None, Some(&mut texture))
            .map_err(|e| format!("CreateTexture2D staging: {e}"))?;
        self.staging = texture;
        if self.staging.is_none() {
            return Err("staging não criada".into());
        }
        Ok(())
    }

    /// Aguarda a próxima atualização de tela até `timeout_ms` e devolve a
    /// imagem acumulada em BGRA contíguo com o mapa de linhas sujas.
    /// `Ok(None)` significa timeout sem nenhuma mudança — tela estática não
    /// gera trabalho.
    pub fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String> {
        unsafe {
            let duplication = match &self.duplication {
                Some(d) => d.clone(),
                None => return Err("duplicação não inicializada".into()),
            };
            let mut info = DXGI_OUTDUPL_FRAME_INFO::default();
            let mut resource: Option<IDXGIResource> = None;
            let result = duplication.AcquireNextFrame(timeout_ms, &mut info, &mut resource);
            if let Err(e) = &result {
                if e.code() == DXGI_ERROR_WAIT_TIMEOUT {
                    return Ok(None);
                }
                if e.code() == DXGI_ERROR_ACCESS_LOST {
                    // Troca de modo/sessão: a duplicação morre e precisa ser
                    // recriada — situação transitória normal.
                    self.duplication = None;
                    self.create_duplication()?;
                    return Ok(None);
                }
                return Err(format!("AcquireNextFrame: {e}"));
            }
            let resource = match resource {
                Some(r) => r,
                None => return Ok(None),
            };

            let texture: ID3D11Texture2D = match resource.cast() {
                Ok(t) => t,
                Err(e) => {
                    let _ = duplication.ReleaseFrame();
                    return Err(format!("texture do frame: {e}"));
                }
            };
            // Mudança de resolução: a staging é recriada nas dimensões do
            // próprio frame entregue pela duplicação.
            let tex_desc = {
                let mut d = D3D11_TEXTURE2D_DESC::default();
                texture.GetDesc(&mut d);
                d
            };
            let mut full_dirty = false;
            if tex_desc.Width != self.width || tex_desc.Height != self.height {
                self.width = tex_desc.Width;
                self.height = tex_desc.Height;
                self.staging = None;
                full_dirty = true;
            }
            if let Err(e) = self.ensure_staging() {
                let _ = duplication.ReleaseFrame();
                return Err(e);
            }
            let width = self.width as usize;
            let height = self.height as usize;
            let mut pixels = std::mem::take(&mut self.pixels);
            if pixels.len() != width * height * 4 {
                pixels = vec![0u8; width * height * 4];
                full_dirty = true;
            }

            // Dirty rects do compositor. Move rects não constam dos dirty
            // rects segundo a MSDN: seus destinos também alteram pixels e
            // entram no mesmo mapa de linhas.
            let mut dirty_rows = vec![false; height];
            let mut degraded = false;
            let mut required: u32 = 0;
            if duplication
                .GetFrameDirtyRects(
                    (MAX_DIRTY_RECTS * std::mem::size_of::<RECT>()) as u32,
                    self.dirty_rects.as_mut_ptr(),
                    &mut required,
                )
                .is_ok()
            {
                let count = required as usize / std::mem::size_of::<RECT>();
                if count > MAX_DIRTY_RECTS {
                    degraded = true;
                } else {
                    for rect in self.dirty_rects.iter().take(count) {
                        let top = rect.top.max(0) as usize;
                        let bottom = (rect.bottom.max(0) as usize).min(height);
                        for row in dirty_rows.iter_mut().take(bottom).skip(top) {
                            *row = true;
                        }
                    }
                }
            } else {
                degraded = true;
            }
            let mut move_required: u32 = 0;
            if duplication
                .GetFrameMoveRects(
                    (MAX_DIRTY_RECTS * std::mem::size_of::<DXGI_OUTDUPL_MOVE_RECT>()) as u32,
                    self.move_rects.as_mut_ptr(),
                    &mut move_required,
                )
                .is_ok()
            {
                let count = move_required as usize / std::mem::size_of::<DXGI_OUTDUPL_MOVE_RECT>();
                for mv in self.move_rects.iter().take(count.min(MAX_DIRTY_RECTS)) {
                    let top = mv.DestinationRect.top.max(0) as usize;
                    let bottom = (mv.DestinationRect.bottom.max(0) as usize).min(height);
                    for row in dirty_rows.iter_mut().take(bottom).skip(top) {
                        *row = true;
                    }
                }
            }

            let staging = self.staging.as_ref().unwrap().clone();
            self.context.CopyResource(&staging, &texture);
            let mut mapped = Default::default();
            let map_result = self
                .context
                .Map(&staging, 0, D3D11_MAP_READ, 0, Some(&mut mapped));
            if let Err(e) = map_result {
                let _ = duplication.ReleaseFrame();
                return Err(format!("Map staging: {e}"));
            }
            let row_bytes = width * 4;
            if !mapped.pData.is_null() {
                let src = mapped.pData as *const u8;
                let pitch = mapped.RowPitch as usize;
                if full_dirty || degraded {
                    for y in 0..height {
                        let src_row = src.add(y * pitch);
                        let dst_row = pixels.as_mut_ptr().add(y * row_bytes);
                        std::ptr::copy_nonoverlapping(src_row, dst_row, row_bytes);
                    }
                    full_dirty = true;
                } else {
                    // Copia em spans contíguos de linhas sujas — um memcpy por
                    // span em vez de um por linha.
                    let mut y = 0;
                    while y < height {
                        if !dirty_rows[y] {
                            y += 1;
                            continue;
                        }
                        let start = y;
                        while y < height && dirty_rows[y] {
                            y += 1;
                        }
                        let span = y - start;
                        let src_span = src.add(start * pitch);
                        let dst_span = pixels.as_mut_ptr().add(start * row_bytes);
                        std::ptr::copy_nonoverlapping(src_span, dst_span, row_bytes * span);
                    }
                }
            }
            self.context.Unmap(&staging, 0);
            let _ = duplication.ReleaseFrame();

            Ok(Some(DxgiFrame {
                pixels,
                width,
                height,
                dirty_rows: if full_dirty { None } else { Some(dirty_rows) },
            }))
        }
    }

    /// Recebe de volta o buffer de pixels após a conversão. Se o chamador
    /// não devolver (saída de erro), a próxima captura simplesmente realoca.
    pub fn reclaim(&mut self, pixels: Vec<u8>) {
        if self.pixels.is_empty() {
            self.pixels = pixels;
        }
    }

    pub fn width(&self) -> u32 {
        self.width
    }
    pub fn height(&self) -> u32 {
        self.height
    }
}
