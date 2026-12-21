//! Injeção de input remoto na sessão gráfica via SendInput.
//!
//! Coordenadas chegam normalizadas em [0,1] relativas à imagem de vídeo
//! entregue — a fração é independente da reescala aplicada na captura. A
//! conversão para pixels de desktop usa as dimensões reais da região
//! capturada, compartilhadas pelo loop de captura; a origem da captura no
//! espaço virtual também entra na conta porque SendInput absoluto mapeia
//! sobre o desktop virtual inteiro quando MOUSEEVENTF_VIRTUALDESK está
//! presente — exigência correta mesmo em monitor único, e a base do
//! multi-monitor posterior.
//!
//! Botões do mouse seguem a semântica lógica do operador: quando o sistema
//! remoto tem a troca de botões ativa (canhoto, SM_SWAPBUTTON), a injeção
//! compensa invertendo físico esquerdo/direito, de modo que o clique
//! principal do operador produza sempre o clique principal remoto.
//!
//! Teclado usa scan codes PS/2 set 1, que representam posição física da
//! tecla — independente do layout de teclado de origem e de destino, a
//! semântica correta para acesso remoto (o que conta é a tecla que o
//! operador pressionou fisicamente, traduzida pelo layout remoto).

use std::sync::{Arc, Mutex};

use serde::Deserialize;
use windows::Win32::UI::Input::KeyboardAndMouse::{
    SendInput, INPUT, INPUT_KEYBOARD, INPUT_MOUSE, KEYBDINPUT, KEYEVENTF_EXTENDEDKEY,
    KEYEVENTF_KEYUP, KEYEVENTF_SCANCODE, MOUSEEVENTF_ABSOLUTE, MOUSEEVENTF_HWHEEL, MOUSEEVENTF_MOVE,
    MOUSEEVENTF_LEFTDOWN, MOUSEEVENTF_LEFTUP, MOUSEEVENTF_MIDDLEDOWN, MOUSEEVENTF_MIDDLEUP,
    MOUSEEVENTF_RIGHTDOWN, MOUSEEVENTF_RIGHTUP, MOUSEEVENTF_VIRTUALDESK, MOUSEEVENTF_WHEEL,
    MOUSEINPUT,
};
use windows::Win32::UI::WindowsAndMessaging::{
    GetSystemMetrics, SM_SWAPBUTTON, SM_CXVIRTUALSCREEN, SM_CYVIRTUALSCREEN,
    SM_XVIRTUALSCREEN, SM_YVIRTUALSCREEN,
};

#[derive(Deserialize, Clone, Debug)]
pub struct InputEvent {
    #[serde(rename = "type")]
    pub kind: String,
    #[serde(default)]
    pub x: f64,
    #[serde(default)]
    pub y: f64,
    #[serde(default)]
    pub button: u32,
    #[serde(default)]
    pub pressed: bool,
    #[serde(default)]
    pub wheel_delta: i32,
    #[serde(default)]
    pub scan_code: u32,
    #[serde(default)]
    pub extended_key: bool,
}

/// Geometria da região capturada no espaço virtual do desktop, compartilhada
/// pelo loop de captura com o injetor. origem é o canto superior esquerdo da
/// região em coordenadas virtuais — (0,0) no monitor primário atual, outra
/// quando a seleção de monitor/multi-monitor chegar.
#[derive(Clone, Copy, Default)]
pub struct CaptureGeometry {
    pub width: u32,
    pub height: u32,
    pub origin_x: i32,
    pub origin_y: i32,
}

pub type SharedGeometry = Arc<Mutex<CaptureGeometry>>;

pub fn new_shared_geometry() -> SharedGeometry {
    Arc::new(Mutex::new(CaptureGeometry::default()))
}

/// Geometria do desktop virtual completo — usada pelo backend GDI, que
/// captura a área virtual inteira.
pub fn virtual_screen_geometry() -> CaptureGeometry {
    let (vx, vy, vw, vh) = virtual_screen();
    CaptureGeometry {
        width: vw.max(0) as u32,
        height: vh.max(0) as u32,
        origin_x: vx,
        origin_y: vy,
    }
}

/// Atualiza a geometria compartilhada — chamado pelo loop de captura quando
/// as dimensões de captura são (re)conhecidas.
pub fn publish_geometry(shared: &SharedGeometry, width: u32, height: u32, origin_x: i32, origin_y: i32) {
    if let Ok(mut g) = shared.lock() {
        *g = CaptureGeometry { width, height, origin_x, origin_y };
    }
}

fn virtual_screen() -> (i32, i32, i32, i32) {
    unsafe {
        (
            GetSystemMetrics(SM_XVIRTUALSCREEN),
            GetSystemMetrics(SM_YVIRTUALSCREEN),
            GetSystemMetrics(SM_CXVIRTUALSCREEN),
            GetSystemMetrics(SM_CYVIRTUALSCREEN),
        )
    }
}

fn buttons_swapped() -> bool {
    unsafe { GetSystemMetrics(SM_SWAPBUTTON) != 0 }
}

/// Converte fração da imagem de vídeo em coordenada absoluta normalizada de
/// SendInput (0–65535 sobre o desktop virtual). Fora da região capturada o
/// resultado é saturado para a borda mais próxima.
fn to_absolute(fx: f64, fy: f64, geo: CaptureGeometry) -> Option<(i32, i32)> {
    if geo.width == 0 || geo.height == 0 {
        return None;
    }
    let (vx, vy, vw, vh) = virtual_screen();
    if vw <= 0 || vh <= 0 {
        return None;
    }
    let dx = geo.origin_x as f64 + fx.clamp(0.0, 1.0) * (geo.width.saturating_sub(1)) as f64;
    let dy = geo.origin_y as f64 + fy.clamp(0.0, 1.0) * (geo.height.saturating_sub(1)) as f64;
    // MSDN: a coordenada absoluta normaliza sobre o espaço virtual —
    // (pixel - origem) * 65535 / (dimensão - 1), com ajuste fino de meio
    // pixel recomendado para precisão de centro.
    let nx = (((dx - vx as f64) * 65535.0) / ((vw - 1).max(1)) as f64).round() as i32;
    let ny = (((dy - vy as f64) * 65535.0) / ((vh - 1).max(1)) as f64).round() as i32;
    Some((nx.clamp(0, 65535), ny.clamp(0, 65535)))
}

fn send(inputs: &mut [INPUT]) {
    unsafe {
        let sent = SendInput(inputs, std::mem::size_of::<INPUT>() as i32);
        if sent as usize != inputs.len() {
            eprintln!("input: SendInput enviou {sent}/{} eventos", inputs.len());
        }
    }
}

fn mouse_input(dx: i32, dy: i32, flags: windows::Win32::UI::Input::KeyboardAndMouse::MOUSE_EVENT_FLAGS, data: i32) -> INPUT {
    INPUT {
        r#type: INPUT_MOUSE,
        Anonymous: windows::Win32::UI::Input::KeyboardAndMouse::INPUT_0 {
            mi: MOUSEINPUT {
                dx,
                dy,
                mouseData: data as u32,
                dwFlags: flags,
                time: 0,
                dwExtraInfo: 0,
            },
        },
    }
}

/// Executa um evento de input. Erros não derrubam o helper — input remoto é
/// melhor esforço por natureza e falhas transitórias (troca de desktop,
/// tela bloqueada) são ignoradas pelo próprio SendInput.
pub fn inject(event: &InputEvent, shared: &SharedGeometry) {
    let geo = match shared.lock() {
        Ok(g) => *g,
        Err(_) => return,
    };
    match event.kind.as_str() {
        "mouse_move" => {
            if let Some((nx, ny)) = to_absolute(event.x, event.y, geo) {
                let mut inputs = [mouse_input(nx, ny, MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK, 0)];
                send(&mut inputs);
            }
        }
        "mouse_button" => {
            // Move e pressiona atomicamente: a posição exata do clique viaja
            // junto ao evento, imune a perda/ordenação de mouse_move.
            if let Some((nx, ny)) = to_absolute(event.x, event.y, geo) {
                let swapped = buttons_swapped();
                // Botão lógico do operador → físico a injetar: com troca
                // ativa, o físico esquerdo produz efeito de secundário, então
                // o principal lógico exige o físico direito.
                let (down, up) = match (event.button, swapped) {
                    (0, false) => (MOUSEEVENTF_LEFTDOWN, MOUSEEVENTF_LEFTUP),
                    (0, true) => (MOUSEEVENTF_RIGHTDOWN, MOUSEEVENTF_RIGHTUP),
                    (2, false) => (MOUSEEVENTF_RIGHTDOWN, MOUSEEVENTF_RIGHTUP),
                    (2, true) => (MOUSEEVENTF_LEFTDOWN, MOUSEEVENTF_LEFTUP),
                    (1, _) => (MOUSEEVENTF_MIDDLEDOWN, MOUSEEVENTF_MIDDLEUP),
                    _ => return,
                };
                let flag = if event.pressed { down } else { up };
                let mut inputs = [
                    mouse_input(nx, ny, MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK, 0),
                    mouse_input(nx, ny, flag, 0),
                ];
                send(&mut inputs);
            }
        }
        "mouse_wheel" | "mouse_hwheel" => {
            // A rolagem usa unidades de 120 (WHEEL_DELTA); o navegador envia
            // linhas/pixels normalizados pelo console — aqui entra o delta já
            // em centésimos de unidade de roda.
            if let Some((nx, ny)) = to_absolute(event.x, event.y, geo) {
                let flag = if event.kind == "mouse_wheel" { MOUSEEVENTF_WHEEL } else { MOUSEEVENTF_HWHEEL };
                let mut inputs = [
                    mouse_input(nx, ny, MOUSEEVENTF_MOVE | MOUSEEVENTF_ABSOLUTE | MOUSEEVENTF_VIRTUALDESK, 0),
                    mouse_input(nx, ny, flag, event.wheel_delta),
                ];
                send(&mut inputs);
            }
        }
        "key" => {
            if event.scan_code == 0 || event.scan_code > 0xFF {
                return;
            }
            let mut flags = KEYEVENTF_SCANCODE;
            if event.extended_key {
                flags |= KEYEVENTF_EXTENDEDKEY;
            }
            if !event.pressed {
                flags |= KEYEVENTF_KEYUP;
            }
            let mut inputs = [INPUT {
                r#type: INPUT_KEYBOARD,
                Anonymous: windows::Win32::UI::Input::KeyboardAndMouse::INPUT_0 {
                    ki: KEYBDINPUT {
                        wVk: windows::Win32::UI::Input::KeyboardAndMouse::VIRTUAL_KEY(0),
                        wScan: event.scan_code as u16,
                        dwFlags: flags,
                        time: 0,
                        dwExtraInfo: 0,
                    },
                },
            }];
            send(&mut inputs);
        }
        _ => {}
    }
}
