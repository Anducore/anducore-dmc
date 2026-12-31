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
//! Reescala na GPU: quando a saída é menor que a captura nativa (telas 4K+),
//! o quadro é reescalado no próprio dispositivo D3D11 por pixel shader com
//! filtragem bilinear — o readback passa a trafegar somente os pixels de saída
//! (em 4K→1080p, 4x menos) e a conversão posterior opera 1:1, sem reescala em
//! CPU. O custo do draw é irrisório para qualquer GPU com driver WDDM, e a
//! qualidade bilinear supera o nearest-neighbor que a conversão aplicava.
//!
//! A duplicação continua sendo por saída individual: monitores explícitos e o
//! primário usam este backend; o modo "todos os monitores" não é representável
//! por uma única saída DXGI e segue pelo fallback GDI do chamador. Quando a
//! duplicação não está disponível — sessão 0, secure desktop, plataforma sem
//! WDDM — o chamador também cai para GDI.

use crate::capture::CaptureSelection;

use std::time::Instant;

use windows::core::Interface;
use windows::Win32::Foundation::RECT;
use windows::Win32::Graphics::Direct3D::D3D_DRIVER_TYPE_HARDWARE;
use windows::Win32::Graphics::Direct3D::Fxc::D3DCompile;
use windows::Win32::Graphics::Direct3D::D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST;
use windows::Win32::Graphics::Direct3D11::{
    D3D11CreateDevice, ID3D11Device, ID3D11DeviceContext, ID3D11PixelShader, ID3D11RenderTargetView,
    ID3D11SamplerState, ID3D11Texture2D, ID3D11VertexShader, D3D11_BIND_RENDER_TARGET,
    D3D11_CPU_ACCESS_READ, D3D11_FILTER_MIN_MAG_LINEAR_MIP_POINT, D3D11_MAP_READ,
    D3D11_SAMPLER_DESC, D3D11_SDK_VERSION,
    D3D11_TEXTURE2D_DESC, D3D11_TEXTURE_ADDRESS_CLAMP, D3D11_USAGE_DEFAULT, D3D11_USAGE_STAGING,
    D3D11_VIEWPORT,
};
use windows::Win32::Graphics::Dxgi::Common::{DXGI_FORMAT_B8G8R8A8_UNORM, DXGI_MODE_ROTATION_IDENTITY};
use windows::Win32::Graphics::Dxgi::{
    CreateDXGIFactory1, DXGI_ERROR_ACCESS_LOST, DXGI_ERROR_WAIT_TIMEOUT, IDXGIAdapter1,
    IDXGIFactory1, IDXGIOutput1, IDXGIOutputDuplication, IDXGIResource, DXGI_OUTDUPL_FRAME_INFO,
    DXGI_OUTDUPL_MOVE_RECT,
};

/// Teto de rects consultados por quadro; além dele o quadro inteiro é
/// tratado como sujo — cenário raro e o fallback correto é conservador.
const MAX_DIRTY_RECTS: usize = 256;

/// Shaders da reescala: triângulo de tela cheia gerado por SV_VertexID, sem
/// vertex buffer, com amostragem bilinear — o mínimo necessário para escalar
/// com qualidade superior ao nearest-neighbor em CPU.
const RESCALE_HLSL: &[u8] = br##"
struct VSOut {
    float4 pos : SV_Position;
    float2 uv : TEXCOORD0;
};
VSOut VSMain(uint vid : SV_VertexID) {
    float2 uv = float2((vid << 1) & 2, vid & 2);
    VSOut o;
    o.pos = float4(uv.x * 2.0 - 1.0, 1.0 - uv.y * 2.0, 0.0, 1.0);
    o.uv = uv;
    return o;
}
Texture2D inputTex : register(t0);
SamplerState inputSamp : register(s0);
float4 PSMain(VSOut input) : SV_Target {
    return inputTex.Sample(inputSamp, input.uv);
}
"##;

pub struct DxgiCapture {
    device: ID3D11Device,
    context: ID3D11DeviceContext,
    duplication: Option<IDXGIOutputDuplication>,
    staging: Option<ID3D11Texture2D>,
    width: u32,
    height: u32,
    origin_x: i32,
    origin_y: i32,
    selection: CaptureSelection,
    // Buffer contíguo persistente da imagem acumulada da tela: somente as
    // linhas sujas são copiadas do staging a cada quadro; as demais já estão
    // corretas de quadros anteriores. Persistente também para eliminar a
    // realocação de ~7MB por quadro.
    pixels: Vec<u8>,
    dirty_rects: Vec<RECT>,
    move_rects: Vec<DXGI_OUTDUPL_MOVE_RECT>,
    // Reescala na GPU: teto de saída configurável (0 = sem teto). O pipeline
    // de shaders é compilado uma única vez sob demanda; os recursos dependentes
    // de dimensão são recriados quando as dimensões de saída mudam.
    max_out: (u32, u32),
    shaders_ready: bool,
    vs: Option<ID3D11VertexShader>,
    ps: Option<ID3D11PixelShader>,
    sampler: Option<ID3D11SamplerState>,
    scaled_dims: (u32, u32),
    scaled_target: Option<ID3D11Texture2D>,
    scaled_rtv: Option<ID3D11RenderTargetView>,
    scaled_staging: Option<ID3D11Texture2D>,
}

pub struct DxgiFrame {
    /// Buffer contíguo da imagem acumulada — propriedade transferida ao
    /// chamador durante a conversão para contornar o empréstimo do capture,
    /// e devolvida pelo método `reclaim` para reutilização zero-alocação.
    pub pixels: Vec<u8>,
    pub width: usize,
    pub height: usize,
    /// Mapa de linhas sujas nas coordenadas da imagem entregue (já reescalada,
    /// quando é o caso), ou None quando o quadro inteiro deve ser tratado como
    /// sujo. A granularidade por linha ignora o recorte horizontal dos rects —
    /// o custo de copiar algumas colunas a mais é irrisório frente à
    /// simplicidade dos spans contíguos.
    pub dirty_rows: Option<Vec<bool>>,
}

impl DxgiCapture {
    pub fn new(selection: CaptureSelection) -> Result<Self, String> {
        // Marcos de tempo separando a criação do dispositivo da construção
        // da duplicação: são as duas chamadas que podem travar por segundos
        // quando o driver está ocupado ou a GPU acorda do repouso — caso
        // intermitente investigado em campo. Sem as marcas, o stall só era
        // visível como timeout mudo do lado do servidor.
        let init = Instant::now();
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
            eprintln!("dxgi: dispositivo D3D11 em {}ms", init.elapsed().as_millis());
            let device = device.ok_or("D3D11CreateDevice sem dispositivo")?;
            let context = context.ok_or("D3D11CreateDevice sem contexto")?;
            let mut capture = Self {
                device,
                context,
                duplication: None,
                staging: None,
                width: 0,
                height: 0,
                origin_x: 0,
                origin_y: 0,
                selection,
                pixels: Vec::new(),
                dirty_rects: vec![RECT::default(); MAX_DIRTY_RECTS],
                move_rects: vec![DXGI_OUTDUPL_MOVE_RECT::default(); MAX_DIRTY_RECTS],
                max_out: (0, 0),
                shaders_ready: false,
                vs: None,
                ps: None,
                sampler: None,
                scaled_dims: (0, 0),
                scaled_target: None,
                scaled_rtv: None,
                scaled_staging: None,
            };
            capture.create_duplication()?;
            eprintln!("dxgi: duplicação de saída em {}ms", init.elapsed().as_millis());
            Ok(capture)
        }
    }

    /// Configura o teto de dimensões de saída. Quando a captura nativa excede
    /// o teto, o quadro é reescalado na GPU antes do readback. (0, 0) desativa.
    fn set_max_output(&mut self, max_width: u32, max_height: u32) {
        self.max_out = (max_width, max_height);
    }

    unsafe fn create_duplication(&mut self) -> Result<(), String> {
        let factory: IDXGIFactory1 =
            CreateDXGIFactory1().map_err(|e| format!("CreateDXGIFactory1: {e}"))?;
        let mut selected = None;
        'adapters: for adapter_index in 0..64 {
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
                let matches = match &self.selection {
                    // O monitor primário é sempre a origem (0,0) do desktop
                    // virtual. Essa invariante evita depender de ordem de
                    // enumeração de adaptadores/saídas.
                    CaptureSelection::Primary => desc.DesktopCoordinates.left == 0 && desc.DesktopCoordinates.top == 0,
                    CaptureSelection::Device(device) => decode_device_name(&desc.DeviceName).eq_ignore_ascii_case(device),
                    CaptureSelection::All => false,
                };
                if matches {
                    selected = Some((output, desc));
                    break 'adapters;
                }
            }
        }
        let (output, output_desc) = match selected {
            Some(value) => value,
            None => {
                return Err(match &self.selection {
                    CaptureSelection::Primary => "nenhuma saída DXGI primária anexada ao desktop".into(),
                    CaptureSelection::Device(device) => format!("o monitor {device} não existe como saída DXGI ativa"),
                    CaptureSelection::All => "o modo todos os monitores não é capturável por uma única saída DXGI".into(),
                });
            }
        };
        if output_desc.Rotation != DXGI_MODE_ROTATION_IDENTITY {
            return Err("saída DXGI rotacionada; usando fallback GDI para preservar o mapeamento correto".into());
        }
        let output1: IDXGIOutput1 = output.cast().map_err(|e| format!("IDXGIOutput1: {e}"))?;
        let duplication = output1
            .DuplicateOutput(&self.device)
            .map_err(|e| format!("DuplicateOutput: {e}"))?;
        // DuplicateOutput (sem lista de formatos) entrega sempre B8G8R8A8.
        let desc = duplication.GetDesc();
        self.width = desc.ModeDesc.Width;
        self.height = desc.ModeDesc.Height;
        self.origin_x = output_desc.DesktopCoordinates.left;
        self.origin_y = output_desc.DesktopCoordinates.top;
        self.staging = None;
        self.duplication = Some(duplication);
        Ok(())
    }

    /// Dimensões de saída efetivas para as dimensões de captura atuais:
    /// reduz preservando proporção quando excede o teto configurado, com
    /// dimensões pares (exigência do chroma subsamplado do NV12 posterior).
    /// Mesma regra de ajuste da conversão para que os caminhos concordem.
    fn effective_output_dims(&self) -> (u32, u32) {
        let (max_w, max_h) = self.max_out;
        if max_w == 0 || max_h == 0 || (self.width <= max_w && self.height <= max_h) {
            return (self.width, self.height);
        }
        let scale = (max_w as f64 / self.width as f64).min(max_h as f64 / self.height as f64);
        let mut w = ((self.width as f64 * scale) as u32).max(2);
        let mut h = ((self.height as f64 * scale) as u32).max(2);
        w &= !1;
        h &= !1;
        (w.max(2), h.max(2))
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

    unsafe fn ensure_shaders(&mut self) -> Result<(), String> {
        if self.shaders_ready {
            return Ok(());
        }
        let compile = |entry: &str, target: &str| -> Result<Vec<u8>, String> {
            let mut code = None;
            let mut errors = None;
            let entry_c = std::ffi::CString::new(entry).unwrap();
            let target_c = std::ffi::CString::new(target).unwrap();
            let result = D3DCompile(
                RESCALE_HLSL.as_ptr() as *const _,
                RESCALE_HLSL.len(),
                windows::core::PCSTR::null(),
                None,
                None,
                windows::core::PCSTR(entry_c.as_ptr() as *const u8),
                windows::core::PCSTR(target_c.as_ptr() as *const u8),
                0,
                0,
                &mut code,
                Some(&mut errors),
            );
            if let Err(e) = result {
                let detail = errors.map(|blob| {
                    let ptr = blob.GetBufferPointer() as *const u8;
                    let len = blob.GetBufferSize();
                    let bytes = std::slice::from_raw_parts(ptr, len);
                    String::from_utf8_lossy(bytes).into_owned()
                });
                return Err(format!("D3DCompile {entry}: {e}{}", detail.map(|d| format!(" — {d}")).unwrap_or_default()));
            }
            let blob = code.ok_or("D3DCompile sem blob")?;
            let ptr = blob.GetBufferPointer() as *const u8;
            let len = blob.GetBufferSize();
            Ok(std::slice::from_raw_parts(ptr, len).to_vec())
        };
        let vs_code = compile("VSMain", "vs_4_0")?;
        let ps_code = compile("PSMain", "ps_4_0")?;

        let mut vs = None;
        self.device
            .CreateVertexShader(&vs_code, None, Some(&mut vs))
            .map_err(|e| format!("CreateVertexShader: {e}"))?;
        let mut ps = None;
        self.device
            .CreatePixelShader(&ps_code, None, Some(&mut ps))
            .map_err(|e| format!("CreatePixelShader: {e}"))?;
        let sampler_desc = D3D11_SAMPLER_DESC {
            Filter: D3D11_FILTER_MIN_MAG_LINEAR_MIP_POINT,
            AddressU: D3D11_TEXTURE_ADDRESS_CLAMP,
            AddressV: D3D11_TEXTURE_ADDRESS_CLAMP,
            AddressW: D3D11_TEXTURE_ADDRESS_CLAMP,
            ..Default::default()
        };
        let mut sampler = None;
        self.device
            .CreateSamplerState(&sampler_desc, Some(&mut sampler))
            .map_err(|e| format!("CreateSamplerState: {e}"))?;
        self.vs = vs;
        self.ps = ps;
        self.sampler = sampler;
        self.shaders_ready = true;
        Ok(())
    }

    /// Garante os recursos de reescala nas dimensões de saída efetivas:
    /// textura de render target (GPU), sua view e a staging de readback.
    unsafe fn ensure_scaled_resources(&mut self, out_w: u32, out_h: u32) -> Result<(), String> {
        if self.scaled_dims == (out_w, out_h) && self.scaled_target.is_some() {
            return Ok(());
        }
        self.scaled_target = None;
        self.scaled_rtv = None;
        self.scaled_staging = None;
        let target_desc = D3D11_TEXTURE2D_DESC {
            Width: out_w,
            Height: out_h,
            MipLevels: 1,
            ArraySize: 1,
            Format: DXGI_FORMAT_B8G8R8A8_UNORM,
            SampleDesc: windows::Win32::Graphics::Dxgi::Common::DXGI_SAMPLE_DESC {
                Count: 1,
                Quality: 0,
            },
            Usage: D3D11_USAGE_DEFAULT,
            BindFlags: D3D11_BIND_RENDER_TARGET.0 as u32,
            CPUAccessFlags: 0,
            MiscFlags: Default::default(),
        };
        let mut target = None;
        self.device
            .CreateTexture2D(&target_desc, None, Some(&mut target))
            .map_err(|e| format!("CreateTexture2D target: {e}"))?;
        let target = target.ok_or("render target não criada")?;
        let mut rtv = None;
        self.device
            .CreateRenderTargetView(&target, None, Some(&mut rtv))
            .map_err(|e| format!("CreateRenderTargetView: {e}"))?;
        let mut staging_desc = target_desc;
        staging_desc.Usage = D3D11_USAGE_STAGING;
        staging_desc.BindFlags = Default::default();
        staging_desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ.0 as u32;
        let mut staging = None;
        self.device
            .CreateTexture2D(&staging_desc, None, Some(&mut staging))
            .map_err(|e| format!("CreateTexture2D staging scaled: {e}"))?;
        self.scaled_target = Some(target);
        self.scaled_rtv = rtv;
        self.scaled_staging = staging;
        self.scaled_dims = (out_w, out_h);
        Ok(())
    }

    /// Executa o draw de reescala da textura fonte para o render target nas
    /// dimensões de saída. Pressupõe recursos garantidos.
    unsafe fn draw_rescale(&mut self, source: &ID3D11Texture2D, out_w: u32, out_h: u32) -> Result<(), String> {
        let mut srv = None;
        self.device
            .CreateShaderResourceView(source, None, Some(&mut srv))
            .map_err(|e| format!("CreateShaderResourceView: {e}"))?;
        let srv = srv.ok_or("SRV não criada")?;
        let rtv = self.scaled_rtv.as_ref().unwrap().clone();
        let vs = self.vs.as_ref().unwrap().clone();
        let ps = self.ps.as_ref().unwrap().clone();
        let sampler = self.sampler.as_ref().unwrap().clone();

        let viewport = D3D11_VIEWPORT {
            TopLeftX: 0.0,
            TopLeftY: 0.0,
            Width: out_w as f32,
            Height: out_h as f32,
            MinDepth: 0.0,
            MaxDepth: 1.0,
        };
        self.context.RSSetViewports(Some(&[viewport]));
        self.context.OMSetRenderTargets(Some(&[Some(rtv)]), None);
        self.context.VSSetShader(&vs, None);
        self.context.PSSetShader(&ps, None);
        self.context.PSSetShaderResources(0, Some(&[Some(srv)]));
        self.context.PSSetSamplers(0, Some(&[Some(sampler)]));
        self.context.IASetInputLayout(None);
        self.context.IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
        self.context.Draw(3, 0);
        // Desvincula o render target e a SRV para não bloquear usos futuros.
        self.context.OMSetRenderTargets(Some(&[None]), None);
        self.context.PSSetShaderResources(0, Some(&[None]));
        Ok(())
    }

    /// Aguarda a próxima atualização de tela até `timeout_ms` e devolve a
    /// imagem acumulada em BGRA contíguo com o mapa de linhas sujas.
    /// `Ok(None)` significa timeout sem nenhuma mudança — tela estática não
    /// gera trabalho.
    fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String> {
        unsafe {
            let duplication = match &self.duplication {
                Some(d) => d.clone(),
                None => return Err("duplicação não inicializada".into()),
            };
            let mut info = DXGI_OUTDUPL_FRAME_INFO::default();
            let mut resource: Option<IDXGIResource> = None;
            let result = duplication.AcquireNextFrame(timeout_ms, &mut info, &mut resource);
            if std::env::var_os("DMC_DXGI_DEBUG").is_some() {
                eprintln!(
                    "dxgi: acquire => {:?} resource={} accum={} present={:?}",
                    result.as_ref().map(|_| "ok").map_err(|e| e.code()),
                    resource.is_some(),
                    info.AccumulatedFrames,
                    info.LastPresentTime
                );
            }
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
                self.scaled_dims = (0, 0);
                full_dirty = true;
            }

            // Reescala ativa quando a saída efetiva é menor que a captura.
            let (out_w, out_h) = self.effective_output_dims();
            let rescaling = out_w != self.width || out_h != self.height;
            let (read_w, read_h) = if rescaling { (out_w, out_h) } else { (self.width, self.height) };
            let width = read_w as usize;
            let height = read_h as usize;

            if rescaling {
                if let Err(e) = self
                    .ensure_shaders()
                    .and_then(|()| self.ensure_scaled_resources(out_w, out_h))
                    .and_then(|()| self.draw_rescale(&texture, out_w, out_h))
                {
                    let _ = duplication.ReleaseFrame();
                    return Err(format!("reescala gpu: {e}"));
                }
            } else if let Err(e) = self.ensure_staging() {
                let _ = duplication.ReleaseFrame();
                return Err(e);
            }

            let mut pixels = std::mem::take(&mut self.pixels);
            if pixels.len() != width * height * 4 {
                pixels = vec![0u8; width * height * 4];
                full_dirty = true;
            }

            // Dirty rects do compositor, em coordenadas locais da saída
            // duplicada. Move rects não constam dos dirty rects segundo a
            // MSDN: origem e destino alteram pixels e entram no mesmo mapa
            // de linhas, como na implementação de referência do WebRTC.
            let mut dirty_rows = vec![false; height];
            let mut degraded = false;
            // Fator de mapeamento desktop→readback: 1.0 sem reescala.
            let y_map = height as f64 / self.height as f64;
            let mark_rows = |top: i32, bottom: i32, dirty_rows: &mut Vec<bool>| {
                let top_out = ((top.max(0) as f64) * y_map).floor() as usize;
                let bottom_out = (((bottom.max(0) as f64) * y_map).ceil() as usize).min(height);
                for row in dirty_rows.iter_mut().take(bottom_out).skip(top_out) {
                    *row = true;
                }
            };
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
                        mark_rows(rect.top, rect.bottom, &mut dirty_rows);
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
                if count > MAX_DIRTY_RECTS {
                    degraded = true;
                } else {
                    for mv in self.move_rects.iter().take(count) {
                        // Move rects "unmoved" não alteram pixel algum; para
                        // os demais, tanto a área de origem quanto a de
                        // destino precisam ser recopiadas da imagem atual.
                        if mv.SourcePoint.x == mv.DestinationRect.left && mv.SourcePoint.y == mv.DestinationRect.top {
                            continue;
                        }
                        let move_height = mv.DestinationRect.bottom - mv.DestinationRect.top;
                        mark_rows(mv.SourcePoint.y, mv.SourcePoint.y.saturating_add(move_height), &mut dirty_rows);
                        mark_rows(mv.DestinationRect.top, mv.DestinationRect.bottom, &mut dirty_rows);
                    }
                }
            } else {
                degraded = true;
            }

            let staging = if rescaling {
                self.scaled_staging.as_ref().unwrap().clone()
            } else {
                self.staging.as_ref().unwrap().clone()
            };
            if rescaling {
                let target = self.scaled_target.as_ref().unwrap().clone();
                self.context.CopyResource(&staging, &target);
            } else {
                self.context.CopyResource(&staging, &texture);
            }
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
    fn reclaim(&mut self, pixels: Vec<u8>) {
        if self.pixels.is_empty() {
            self.pixels = pixels;
        }
    }
}

/// Contrato comum dos backends de captura bloqueante por evento de tela: a
/// duplicação de saída única e o compositor multi-output. O loop de
/// streaming trata os dois com a mesma máquina de estados.
pub(crate) trait BlockingCapture {
    fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String>;
    fn reclaim(&mut self, pixels: Vec<u8>);
    /// Teto de dimensões de saída — no-op por padrão (o compositor entrega
    /// sempre o canvas nativo; a reescala ocorre na conversão CPU).
    fn set_max_output(&mut self, _max_width: u32, _max_height: u32) {}
    fn width(&self) -> u32;
    fn height(&self) -> u32;
    fn origin_x(&self) -> i32;
    fn origin_y(&self) -> i32;
}

impl BlockingCapture for DxgiCapture {
    fn capture(&mut self, timeout_ms: u32) -> Result<Option<DxgiFrame>, String> {
        DxgiCapture::capture(self, timeout_ms)
    }
    fn reclaim(&mut self, pixels: Vec<u8>) {
        DxgiCapture::reclaim(self, pixels);
    }
    fn set_max_output(&mut self, max_width: u32, max_height: u32) {
        DxgiCapture::set_max_output(self, max_width, max_height);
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

pub(crate) fn decode_device_name(raw: &[u16]) -> String {
    let end = raw.iter().position(|c| *c == 0).unwrap_or(raw.len());
    String::from_utf16_lossy(&raw[..end])
}
