//! Acompanhamento do desktop de input ativo da sessão interativa.
//!
//! Porte direto do `followInputDesktop` do helper Go (gdi_windows.go):
//! captura e injeção só funcionam quando a thread está anexada ao mesmo
//! desktop que o usuário/operador está vendo — "Default" na área de trabalho,
//! "Winlogon" na tela de logon e no prompt de UAC. Duas regras medidas em
//! laboratório (problemas-e-solucoes.md, 0.7.x):
//!
//! - a máscara de acesso do OpenInputDesktop precisa incluir
//!   DESKTOP_JOURNALPLAYBACK: o SendInput usa internamente journal playback e
//!   é negado (ERROR_ACCESS_DENIED) por threads anexadas sem esse direito;
//! - a decisão de troca compara o desktop REAL da thread (GetThreadDesktop),
//!   nunca um cache: SetThreadDesktop redundante — anexar ao desktop em que a
//!   thread já está — corrompe permanentemente a capacidade de injeção.
//!
//! O vínculo é por thread de sistema operacional: o loop de captura e o leitor
//! de stdin (que executa input::inject) chamam follow_input_desktop cada um na
//! própria thread — não há equivalente do runtime.LockOSThread do Go porque
//! threads Rust não migram como goroutines.

use windows::Win32::Foundation::HANDLE;
use windows::Win32::System::StationsAndDesktops::{
    CloseDesktop, GetThreadDesktop, GetUserObjectInformationW, OpenInputDesktop, SetThreadDesktop,
    DESKTOP_ACCESS_FLAGS, DESKTOP_CONTROL_FLAGS, DESKTOP_CREATEMENU, DESKTOP_CREATEWINDOW,
    DESKTOP_ENUMERATE, DESKTOP_HOOKCONTROL, DESKTOP_JOURNALPLAYBACK, DESKTOP_JOURNALRECORD,
    DESKTOP_READOBJECTS, DESKTOP_SWITCHDESKTOP, DESKTOP_WRITEOBJECTS, HDESK, UOI_NAME,
};
use windows::Win32::System::Threading::GetCurrentThreadId;

/// Máscara completa de interação com o desktop — mesma combinação do helper
/// Go, espelhada do getInputDesktop do DW Service. DESKTOP_JOURNALPLAYBACK é
/// a peça crítica para o SendInput ser aceito após a anexação.
const ACCESS_ALL: DESKTOP_ACCESS_FLAGS = DESKTOP_ACCESS_FLAGS(
    DESKTOP_READOBJECTS.0
        | DESKTOP_CREATEWINDOW.0
        | DESKTOP_CREATEMENU.0
        | DESKTOP_HOOKCONTROL.0
        | DESKTOP_JOURNALRECORD.0
        | DESKTOP_JOURNALPLAYBACK.0
        | DESKTOP_ENUMERATE.0
        | DESKTOP_WRITEOBJECTS.0
        | DESKTOP_SWITCHDESKTOP.0,
);

/// Anexa a thread corrente ao desktop de input ativo e devolve o nome dele.
/// A troca só acontece quando o input desktop difere do desktop real da
/// thread. Sem privilégio SYSTEM a anexação ao desktop seguro falha — o erro
/// sobe explícito, mesmo comportamento do helper Go.
pub fn follow_input_desktop() -> Result<String, String> {
    unsafe {
        let desktop = OpenInputDesktop(DESKTOP_CONTROL_FLAGS(0), false, ACCESS_ALL)
            .map_err(|e| format!("não foi possível inspecionar o desktop interativo: {e}"))?;
        let result = attach_if_needed(desktop);
        let _ = CloseDesktop(desktop);
        result
    }
}

fn attach_if_needed(desktop: HDESK) -> Result<String, String> {
    unsafe {
        let name = user_object_name(desktop)
            .ok_or_else(|| "não foi possível identificar o desktop interativo".to_string())?;
        if name.eq_ignore_ascii_case(&current_thread_desktop_name()) {
            return Ok(name);
        }
        SetThreadDesktop(desktop).map_err(|e| {
            format!("sem permissão para acompanhar o desktop {name} (controle completo exige o agente como serviço): {e}")
        })?;
        Ok(name)
    }
}

/// Nome do desktop ao qual a thread corrente está anexada — a referência real
/// para decidir se a troca é necessária. O handle devolvido por
/// GetThreadDesktop é emprestado e não se fecha.
fn current_thread_desktop_name() -> String {
    unsafe {
        match GetThreadDesktop(GetCurrentThreadId()) {
            Ok(desktop) => user_object_name(desktop).unwrap_or_default(),
            Err(_) => String::new(),
        }
    }
}

fn user_object_name(desktop: HDESK) -> Option<String> {
    unsafe {
        let mut buffer = [0u16; 256];
        let mut needed = 0u32;
        GetUserObjectInformationW(
            HANDLE(desktop.0),
            UOI_NAME,
            Some(buffer.as_mut_ptr() as *mut _),
            (buffer.len() * 2) as u32,
            Some(&mut needed),
        )
        .ok()?;
        let end = buffer.iter().position(|&c| c == 0).unwrap_or(buffer.len());
        Some(String::from_utf16_lossy(&buffer[..end]).trim().to_string())
    }
}

/// Verdadeiro quando o nome indica o desktop de trabalho normal da sessão —
/// o único em que DXGI Desktop Duplication opera. "Winlogon" (logon, SAS,
/// UAC) e qualquer outro desktop exigem o backend GDI.
pub fn is_default_desktop(name: &str) -> bool {
    name.eq_ignore_ascii_case("default")
}
