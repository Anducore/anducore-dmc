//! Companion app desktop do console DMC (roadmap R2, controles avançados).
//!
//! O servidor self-hosted não serve TLS próprio (fica atrás de proxy), então a
//! confiança do companion vem da identidade Ed25519 da instalação exposta em
//! `/api/v1/installation/identity`: pin TOFU do fingerprint SHA-256 + prova de
//! posse da chave privada por assinatura de nonce a cada conexão.
//!
//! O console web carrega em janela nativa; um script de inicialização injeta
//! `window.__DMC_COMPANION__`, ponte já consumida pelo painel de desktop remoto
//! (abertura de `.rdp` no cliente local sem passar por downloads).

use base64::engine::general_purpose::URL_SAFE_NO_PAD;
use base64::Engine;
use ed25519_dalek::{Signature, VerifyingKey};
use rand::RngCore;
use serde::{Deserialize, Serialize};
use sha2::{Digest, Sha256};
use std::collections::BTreeMap;
use std::path::PathBuf;
use tauri::{WebviewUrl, WebviewWindowBuilder};

const PROOF_DOMAIN: &str = "dmc-installation-proof";

/// Ponte exposta ao console remoto. O painel chama
/// `__DMC_COMPANION__.openRdp(nome, conteudo)` antes de cair no download web.
const INIT_SCRIPT: &str = r#"
window.__DMC_COMPANION__ = {
  platform: 'dmc-companion',
  openRdp: function(name, content) {
    return window.__TAURI_INTERNALS__.invoke('dmc_open_rdp', { name: name, content: content });
  },
  installationIdentity: function() {
    return window.__TAURI_INTERNALS__.invoke('dmc_installation_identity', { serverUrl: location.origin });
  }
};
"#;

#[derive(Debug, Serialize, Deserialize, Clone)]
struct PinnedServer {
    fingerprint: String,
    public_key: String,
    pinned_at_ms: u64,
}

#[derive(Debug, Serialize, Deserialize, Default)]
struct PinStore {
    servers: BTreeMap<String, PinnedServer>,
}

#[derive(Debug, Serialize)]
struct IdentityInfo {
    server_url: String,
    public_key: String,
    fingerprint: String,
    server_version: Option<String>,
    proof_verified: bool,
    pinned: bool,
    pin_changed: bool,
}

fn store_path() -> Result<PathBuf, String> {
    let base = directories::ProjectDirs::from("com", "anducore", "dmc-companion")
        .ok_or("não foi possível resolver o diretório de configuração")?;
    let dir = base.config_dir().to_path_buf();
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    Ok(dir.join("servers.json"))
}

fn load_store() -> PinStore {
    store_path()
        .ok()
        .and_then(|p| std::fs::read_to_string(p).ok())
        .and_then(|s| serde_json::from_str(&s).ok())
        .unwrap_or_default()
}

fn save_store(store: &PinStore) -> Result<(), String> {
    let path = store_path()?;
    let data = serde_json::to_string_pretty(store).map_err(|e| e.to_string())?;
    std::fs::write(path, data).map_err(|e| e.to_string())
}

/// Normaliza a URL do servidor: exige http(s), remove barra final e path
/// residual para que o pin fique por origem.
fn normalize_server_url(raw: &str) -> Result<String, String> {
    let trimmed = raw.trim().trim_end_matches('/');
    if !trimmed.starts_with("http://") && !trimmed.starts_with("https://") {
        return Err("informe a URL completa do servidor, começando por http:// ou https://".into());
    }
    let parsed = reqwest::Url::parse(trimmed).map_err(|_| "URL inválida".to_string())?;
    let host = parsed
        .host_str()
        .ok_or_else(|| "URL sem host".to_string())?;
    let mut origin = format!("{}://{}", parsed.scheme(), host);
    if let Some(port) = parsed.port() {
        origin = format!("{origin}:{port}");
    }
    Ok(origin)
}

fn fetch_identity(server_url: &str) -> Result<IdentityInfo, String> {
    let mut nonce = [0u8; 16];
    rand::thread_rng().fill_bytes(&mut nonce);
    let nonce_hex: String = nonce.iter().map(|b| format!("{b:02x}")).collect();

    let endpoint = format!("{server_url}/api/v1/installation/identity?nonce={nonce_hex}");
    let client = reqwest::blocking::Client::builder()
        .timeout(std::time::Duration::from_secs(10))
        .danger_accept_invalid_certs(false)
        .build()
        .map_err(|e| e.to_string())?;
    let body: serde_json::Value = client
        .get(&endpoint)
        .send()
        .and_then(|r| r.error_for_status())
        .map_err(|e| format!("falha ao consultar identidade do servidor: {e}"))?
        .json()
        .map_err(|e| format!("resposta de identidade inválida: {e}"))?;

    let public_key = body["public_key"].as_str().unwrap_or_default().to_string();
    let fingerprint = body["fingerprint"].as_str().unwrap_or_default().to_string();
    let proof = body["proof"].as_str().unwrap_or_default().to_string();
    let server_version = body["server_version"].as_str().map(|v| v.to_string());
    if public_key.is_empty() || fingerprint.is_empty() {
        return Err("o servidor não expõe identidade de instalação (versão antiga?)".into());
    }

    // Verificação 1: fingerprint deve ser o SHA-256 da chave pública.
    let pubkey_bytes = URL_SAFE_NO_PAD
        .decode(&public_key)
        .map_err(|_| "chave pública inválida".to_string())?;
    let computed: String = Sha256::digest(&pubkey_bytes)
        .iter()
        .map(|b| format!("{b:02x}"))
        .collect();
    let fingerprint_matches = computed.eq_ignore_ascii_case(&fingerprint);

    // Verificação 2: prova de posse — assinatura Ed25519 do nonce enviado.
    let proof_verified = fingerprint_matches
        && !proof.is_empty()
        && pubkey_bytes.len() == 32
        && (|| -> Option<bool> {
            let mut key_bytes = [0u8; 32];
            key_bytes.copy_from_slice(&pubkey_bytes);
            let key = VerifyingKey::from_bytes(&key_bytes).ok()?;
            let sig_bytes = URL_SAFE_NO_PAD.decode(&proof).ok()?;
            let signature = Signature::from_slice(&sig_bytes).ok()?;
            let message = format!("{PROOF_DOMAIN}|{fingerprint}|{nonce_hex}");
            Some(key.verify_strict(message.as_bytes(), &signature).is_ok())
        })()
        .unwrap_or(false);

    let store = load_store();
    let pinned = store.servers.get(server_url);
    Ok(IdentityInfo {
        server_url: server_url.to_string(),
        public_key,
        fingerprint: fingerprint.clone(),
        server_version,
        proof_verified,
        pinned: pinned.is_some(),
        pin_changed: pinned
            .map(|p| !p.fingerprint.eq_ignore_ascii_case(&fingerprint))
            .unwrap_or(false),
    })
}

#[tauri::command]
fn dmc_installation_identity(server_url: String) -> Result<IdentityInfo, String> {
    let origin = normalize_server_url(&server_url)?;
    fetch_identity(&origin)
}

#[tauri::command]
fn dmc_pin_server(server_url: String) -> Result<IdentityInfo, String> {
    let origin = normalize_server_url(&server_url)?;
    let info = fetch_identity(&origin)?;
    if !info.proof_verified {
        return Err("o servidor não provou a posse da identidade — recusando o pin".into());
    }
    let mut store = load_store();
    store.servers.insert(
        origin.clone(),
        PinnedServer {
            fingerprint: info.fingerprint.clone(),
            public_key: info.public_key.clone(),
            pinned_at_ms: std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .map(|d| d.as_millis() as u64)
                .unwrap_or_default(),
        },
    );
    save_store(&store)?;
    fetch_identity(&origin)
}

#[tauri::command]
fn dmc_forget_server(server_url: String) -> Result<(), String> {
    let origin = normalize_server_url(&server_url)?;
    let mut store = load_store();
    store.servers.remove(&origin);
    save_store(&store)
}

#[tauri::command]
fn dmc_pinned_servers() -> Result<Vec<serde_json::Value>, String> {
    let store = load_store();
    Ok(store
        .servers
        .iter()
        .map(|(url, pin)| {
            serde_json::json!({
                "server_url": url,
                "fingerprint": pin.fingerprint,
                "pinned_at_ms": pin.pinned_at_ms,
            })
        })
        .collect())
}

#[tauri::command]
fn dmc_open_rdp(name: String, content: String) -> Result<bool, String> {
    // Nome sanitizado em arquivo temporário — nunca grava fora do temp dir.
    let safe: String = name
        .chars()
        .filter(|c| c.is_ascii_alphanumeric() || *c == '-' || *c == '_' || *c == '.')
        .collect();
    let safe = if safe.is_empty() { "dmc-remote.rdp".into() } else { safe };
    let safe = if safe.to_lowercase().ends_with(".rdp") { safe } else { format!("{safe}.rdp") };

    let dir = std::env::temp_dir().join("dmc-companion");
    std::fs::create_dir_all(&dir).map_err(|e| e.to_string())?;
    let path = dir.join(safe);
    std::fs::write(&path, content).map_err(|e| e.to_string())?;

    #[cfg(target_os = "windows")]
    {
        std::process::Command::new("mstsc.exe")
            .arg(&path)
            .spawn()
            .map_err(|e| format!("não foi possível abrir o cliente RDP local: {e}"))?;
    }
    #[cfg(target_os = "macos")]
    {
        std::process::Command::new("open")
            .arg(&path)
            .spawn()
            .map_err(|e| e.to_string())?;
    }
    #[cfg(all(unix, not(target_os = "macos")))]
    {
        // xfreerdp entende .rdp via /v + parsing limitado; xdg-open delega ao
        // cliente registrado para o MIME quando houver (ex.: Remmina).
        std::process::Command::new("xdg-open")
            .arg(&path)
            .spawn()
            .map_err(|e| e.to_string())?;
    }
    Ok(true)
}

pub fn run() {
    tauri::Builder::default()
        .invoke_handler(tauri::generate_handler![
            dmc_installation_identity,
            dmc_pin_server,
            dmc_forget_server,
            dmc_pinned_servers,
            dmc_open_rdp,
        ])
        .setup(|app| {
            WebviewWindowBuilder::new(app, "main", WebviewUrl::App("index.html".into()))
                .title("Anducore DMC Companion")
                .inner_size(1440.0, 900.0)
                .min_inner_size(900.0, 600.0)
                .initialization_script(INIT_SCRIPT)
                .build()?;
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("erro ao executar o companion app");
}
