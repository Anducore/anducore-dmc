//! Captura da área de trabalho por GDI — mesmo mecanismo do helper JPEG do
//! agente Go. DXGI Desktop Duplication ficou fora desta primeira etapa: o GDI
//! atende às taxas-alvo (15–30fps) com complexidade muito menor, e a evolução
//! é independente do pipeline de encode.

use windows::Win32::Foundation::HWND;
use windows::Win32::Graphics::Gdi::{
    BitBlt, CreateCompatibleBitmap, CreateCompatibleDC, DeleteDC, DeleteObject, GetDC,
    GetDIBits, ReleaseDC, SelectObject, BITMAPINFO, BITMAPINFOHEADER,
    BI_RGB, CAPTUREBLT, DIB_RGB_COLORS, SRCCOPY,
};
use windows::Win32::UI::WindowsAndMessaging::{GetSystemMetrics, SM_CXVIRTUALSCREEN, SM_CYVIRTUALSCREEN, SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN};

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
}

impl GdiCapture {
    pub fn new() -> Self {
        Self {
            screen_dc: Default::default(),
            memory_dc: Default::default(),
            bitmap: Default::default(),
            width: 0,
            height: 0,
            origin_x: 0,
            origin_y: 0,
        }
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

    /// Captura a área virtual completa (todos os monitores).
    pub fn capture(&mut self) -> Result<CapturedFrame, String> {
        unsafe {
            let width = GetSystemMetrics(SM_CXVIRTUALSCREEN);
            let height = GetSystemMetrics(SM_CYVIRTUALSCREEN);
            let origin_x = GetSystemMetrics(SM_XVIRTUALSCREEN);
            let origin_y = GetSystemMetrics(SM_YVIRTUALSCREEN);
            if width <= 0 || height <= 0 {
                return Err("dimensões da área virtual indisponíveis".into());
            }
            // Teto de segurança contra dimensões patológicas, mesmo do helper Go.
            if width > 16384 || height > 16384 || width as i64 * height as i64 > 33_177_600 {
                return Err(format!("dimensões {}x{} excedem o limite seguro", width, height));
            }
            if self.width != width || self.height != height {
                self.release();
                self.allocate(width, height)?;
                self.width = width;
                self.height = height;
                self.origin_x = origin_x;
                self.origin_y = origin_y;
            }

            if BitBlt(
                self.memory_dc,
                0,
                0,
                width,
                height,
                Some(self.screen_dc),
                origin_x,
                origin_y,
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
