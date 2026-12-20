//! Captura por DXGI Desktop Duplication — o mesmo mecanismo que o DWService
//! e demais ferramentas modernas usam no Windows 8+.
//!
//! Vantagens decisivas sobre GDI BitBlt:
//! - cada quadro é uma cópia atômica da composição do DWM: tearing é
//!   estruturalmente impossível;
//! - a cópia acontece na GPU, sem o custo de CPU de 60-90ms/quadro do BitBlt;
//! - AcquireNextFrame bloqueia até haver atualização real: tela estática
//!   consome CPU zero em vez de capturar a mesma imagem repetidamente.
//!
//! Limitação conhecida da primeira etapa: captura apenas o monitor primário
//! (a duplicação é por saída). Quando a duplicação não está disponível —
//! sessão 0, secure desktop, plataforma sem WDDM — o chamador cai para GDI.

use windows::Win32::Graphics::Direct3D::D3D_DRIVER_TYPE_HARDWARE;
use windows::core::Interface;
use windows::Win32::Graphics::Direct3D11::{
    D3D11CreateDevice, ID3D11Device, ID3D11DeviceContext, ID3D11Texture2D, D3D11_CPU_ACCESS_READ,
    D3D11_MAP_READ, D3D11_SDK_VERSION, D3D11_TEXTURE2D_DESC, D3D11_USAGE_STAGING,
};
use windows::Win32::Graphics::Dxgi::Common::DXGI_FORMAT_B8G8R8A8_UNORM;
use windows::Win32::Graphics::Dxgi::{
    CreateDXGIFactory1, IDXGIAdapter1, IDXGIFactory1, IDXGIOutput1, IDXGIOutputDuplication,
    IDXGIResource, DXGI_ERROR_ACCESS_LOST, DXGI_ERROR_WAIT_TIMEOUT, DXGI_OUTDUPL_FRAME_INFO,
};

pub struct DxgiCapture {
    device: ID3D11Device,
    context: ID3D11DeviceContext,
    duplication: Option<IDXGIOutputDuplication>,
    staging: Option<ID3D11Texture2D>,
    width: u32,
    height: u32,
}

pub struct DxgiFrame {
    pub pixels: Vec<u8>,
    pub width: usize,
    pub height: usize,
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
    /// imagem completa em BGRA contíguo. `Ok(None)` significa timeout sem
    /// nenhuma mudança — tela estática não gera trabalho.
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
            let outcome = (|| -> Result<Option<DxgiFrame>, String> {
                let texture: ID3D11Texture2D =
                    resource.cast().map_err(|e| format!("texture do frame: {e}"))?;
                // Mudança de resolução: a staging é recriada nas dimensões do
                // próprio frame entregue pela duplicação.
                let tex_desc = {
                    let mut d = D3D11_TEXTURE2D_DESC::default();
                    texture.GetDesc(&mut d);
                    d
                };
                if tex_desc.Width != self.width || tex_desc.Height != self.height {
                    self.width = tex_desc.Width;
                    self.height = tex_desc.Height;
                    self.staging = None;
                }
                self.ensure_staging()?;
                let staging = self.staging.as_ref().unwrap().clone();
                self.context.CopyResource(&staging, &texture);
                let mut mapped = Default::default();
                self.context
                    .Map(&staging, 0, D3D11_MAP_READ, 0, Some(&mut mapped))
                    .map_err(|e| format!("Map staging: {e}"))?;
                let width = self.width as usize;
                let height = self.height as usize;
                let mut pixels = vec![0u8; width * height * 4];
                if !mapped.pData.is_null() {
                    let src = mapped.pData as *const u8;
                    let pitch = mapped.RowPitch as usize;
                    let row_bytes = width * 4;
                    for y in 0..height {
                        let src_row = src.add(y * pitch);
                        let dst_row = pixels.as_mut_ptr().add(y * row_bytes);
                        std::ptr::copy_nonoverlapping(src_row, dst_row, row_bytes);
                    }
                }
                self.context.Unmap(&staging, 0);
                Ok(Some(DxgiFrame {
                    pixels,
                    width,
                    height,
                }))
            })();
            let _ = duplication.ReleaseFrame();
            outcome
        }
    }

    pub fn width(&self) -> u32 {
        self.width
    }
    pub fn height(&self) -> u32 {
        self.height
    }
}
