//! Captura da área de trabalho por GDI e geometria de seleção de monitores.
//!
//! O backend GDI é usado para o desktop virtual completo e como fallback
//! quando DXGI Desktop Duplication não está disponível. A seleção é resolvida
//! novamente a cada captura: mudança de resolução/posição atualiza a geometria
//! e desaparecimento do monitor produz erro explícito em vez de continuar
//! capturando/injetando por uma geometria abandonada.

use windows::core::PCWSTR;
use windows::Win32::Graphics::Gdi::{
    BitBlt, CreateCompatibleBitmap, CreateCompatibleDC, DeleteDC, DeleteObject, EnumDisplaySettingsW,
    GetDC, GetDIBits, ReleaseDC, SelectObject, BITMAPINFO, BITMAPINFOHEADER, BI_RGB, CAPTUREBLT,
    DEVMODEW, DIB_RGB_COLORS, ENUM_CURRENT_SETTINGS, SRCCOPY,
};
use windows::Win32::UI::WindowsAndMessaging::{
    GetSystemMetrics, SM_CXSCREEN, SM_CYSCREEN, SM_CXVIRTUALSCREEN, SM_CYVIRTUALSCREEN,
    SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN,
};

/// Seleção de região autorizada de captura/input.
#[derive(Clone, Debug, PartialEq, Eq)]
pub enum CaptureSelection {
    Primary,
    All,
    Device(String),
}

impl CaptureSelection {
    pub fn parse(value: Option<&str>) -> Result<Self, String> {
        let value = value.unwrap_or("").trim();
        if value.is_empty() || value.eq_ignore_ascii_case("primary") {
            return Ok(Self::Primary);
        }
        if value.eq_ignore_ascii_case("all") {
            return Ok(Self::All);
        }
        if value.len() > 128 || value.chars().any(|c| c == '\0') {
            return Err("seleção de monitor inválida".into());
        }
        Ok(Self::Device(value.to_string()))
    }
}

/// Retângulo em pixels reais do desktop virtual do Windows.
#[derive(Clone, Copy, Debug, Default)]
pub struct CaptureRegion {
    pub origin_x: i32,
    pub origin_y: i32,
    pub width: i32,
    pub height: i32,
}

impl CaptureSelection {
    pub fn resolve(&self) -> Result<CaptureRegion, String> {
        unsafe {
            match self {
                Self::Primary => {
                    let width = GetSystemMetrics(SM_CXSCREEN);
                    let height = GetSystemMetrics(SM_CYSCREEN);
                    if width <= 0 || height <= 0 {
                        return Err("dimensões do monitor primário indisponíveis".into());
                    }
                    Ok(CaptureRegion { origin_x: 0, origin_y: 0, width, height })
                }
                Self::All => {
                    let width = GetSystemMetrics(SM_CXVIRTUALSCREEN);
                    let height = GetSystemMetrics(SM_CYVIRTUALSCREEN);
                    let origin_x = GetSystemMetrics(SM_XVIRTUALSCREEN);
                    let origin_y = GetSystemMetrics(SM_YVIRTUALSCREEN);
                    if width <= 0 || height <= 0 {
                        return Err("dimensões da área virtual indisponíveis".into());
                    }
                    Ok(CaptureRegion { origin_x, origin_y, width, height })
                }
                Self::Device(device_name) => display_device_region(device_name),
            }
        }
    }
}

fn display_device_region(device_name: &str) -> Result<CaptureRegion, String> {
    let mut wide: Vec<u16> = device_name.encode_utf16().collect();
    wide.push(0);
    let mut mode = DEVMODEW::default();
    mode.dmSize = std::mem::size_of::<DEVMODEW>() as u16;
    unsafe {
        if !EnumDisplaySettingsW(PCWSTR(wide.as_ptr()), ENUM_CURRENT_SETTINGS, &mut mode).as_bool() {
            return Err(format!("o monitor {device_name} não existe ou não está ativo na topologia atual"));
        }
        let position = mode.Anonymous1.Anonymous2.dmPosition;
        let width = mode.dmPelsWidth as i32;
        let height = mode.dmPelsHeight as i32;
        if width <= 0 || height <= 0 {
            return Err(format!("o monitor {device_name} não expôs dimensões válidas"));
        }
        Ok(CaptureRegion { origin_x: position.x, origin_y: position.y, width, height })
    }
}

/// Quadro capturado em BGRA contínuo, linhas de cima para baixo.
pub struct CapturedFrame {
    pub width: usize,
    pub height: usize,
    /// BGRA, 4 bytes por pixel.
    pub pixels: Vec<u8>,
}

pub struct GdiCapture {
    screen_dc: windows::Win32::Graphics::Gdi::HDC,
    memory_dc: windows::Win32::Graphics::Gdi::HDC,
    bitmap: windows::Win32::Graphics::Gdi::HBITMAP,
    width: i32,
    height: i32,
    origin_x: i32,
    origin_y: i32,
    selection: CaptureSelection,
    region: CaptureRegion,
}

impl GdiCapture {
    pub fn new(selection: CaptureSelection) -> Self {
        Self {
            screen_dc: Default::default(),
            memory_dc: Default::default(),
            bitmap: Default::default(),
            width: 0,
            height: 0,
            origin_x: 0,
            origin_y: 0,
            selection,
            region: CaptureRegion::default(),
        }
    }

    pub fn region(&self) -> CaptureRegion {
        self.region
    }

    fn release(&mut self) {
        unsafe {
            if !self.bitmap.is_invalid() {
                let _ = DeleteObject(self.bitmap.into());
            }
            self.bitmap = Default::default();
            if !self.memory_dc.is_invalid() {
                let _ = DeleteDC(self.memory_dc);
            }
            self.memory_dc = Default::default();
            if !self.screen_dc.is_invalid() {
                let _ = ReleaseDC(None, self.screen_dc);
            }
            self.screen_dc = Default::default();
        }
    }

    fn allocate(&mut self, width: i32, height: i32) -> Result<(), String> {
        unsafe {
            let screen = GetDC(None);
            if screen.is_invalid() {
                return Err("GetDC falhou".into());
            }
            let memory = CreateCompatibleDC(Some(screen));
            if memory.is_invalid() {
                let _ = ReleaseDC(None, screen);
                return Err("CreateCompatibleDC falhou".into());
            }
            let bitmap = CreateCompatibleBitmap(screen, width, height);
            if bitmap.is_invalid() {
                let _ = DeleteDC(memory);
                let _ = ReleaseDC(None, screen);
                return Err("CreateCompatibleBitmap falhou".into());
            }
            SelectObject(memory, bitmap.into());
            self.screen_dc = screen;
            self.memory_dc = memory;
            self.bitmap = bitmap;
            Ok(())
        }
    }

    /// Captura a região selecionada: monitor primário, monitor explícito ou
    /// desktop virtual completo. A posição de origem pode ser negativa.
    pub fn capture(&mut self) -> Result<CapturedFrame, String> {
        unsafe {
            let region = self.selection.resolve()?;
            let width = region.width;
            let height = region.height;
            // Teto de segurança contra dimensões patológicas, mesmo do helper Go.
            if width > 16384 || height > 16384 || width as i64 * height as i64 > 33_177_600 {
                self.region = CaptureRegion::default();
                return Err(format!("dimensões {}x{} excedem o limite seguro", width, height));
            }
            if self.width != width || self.height != height || self.origin_x != region.origin_x || self.origin_y != region.origin_y {
                self.release();
                self.allocate(width, height)?;
                self.width = width;
                self.height = height;
                self.origin_x = region.origin_x;
                self.origin_y = region.origin_y;
            }
            self.region = region;

            if BitBlt(
                self.memory_dc,
                0,
                0,
                width,
                height,
                Some(self.screen_dc),
                region.origin_x,
                region.origin_y,
                SRCCOPY | CAPTUREBLT,
            )
            .is_err()
            {
                return Err("BitBlt falhou".into());
            }

            let pixel_count = (width * height) as usize;
            let mut pixels = vec![0u8; pixel_count * 4];
            let mut info = BITMAPINFO::default();
            info.bmiHeader = BITMAPINFOHEADER {
                biSize: std::mem::size_of::<BITMAPINFOHEADER>() as u32,
                biWidth: width,
                // Altura negativa: linhas de cima para baixo.
                biHeight: -height,
                biPlanes: 1,
                biBitCount: 32,
                biCompression: BI_RGB.0,
                ..Default::default()
            };
            let lines = GetDIBits(
                self.memory_dc,
                self.bitmap,
                0,
                height as u32,
                Some(pixels.as_mut_ptr() as *mut _),
                &mut info,
                DIB_RGB_COLORS,
            );
            if lines == 0 {
                return Err("GetDIBits falhou".into());
            }
            Ok(CapturedFrame {
                width: width as usize,
                height: height as usize,
                pixels,
            })
        }
    }
}

impl Drop for GdiCapture {
    fn drop(&mut self) {
        self.release();
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn parse_monitor_selection() {
        assert_eq!(CaptureSelection::parse(None).unwrap(), CaptureSelection::Primary);
        assert_eq!(CaptureSelection::parse(Some("")).unwrap(), CaptureSelection::Primary);
        assert_eq!(CaptureSelection::parse(Some("primary")).unwrap(), CaptureSelection::Primary);
        assert_eq!(CaptureSelection::parse(Some("all")).unwrap(), CaptureSelection::All);
        assert_eq!(
            CaptureSelection::parse(Some(r"\\.\DISPLAY2")).unwrap(),
            CaptureSelection::Device(r"\\.\DISPLAY2".into())
        );
        assert!(CaptureSelection::parse(Some(&"x".repeat(129))).is_err());
    }
}
