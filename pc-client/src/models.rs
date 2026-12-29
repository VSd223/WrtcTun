use base64::engine::general_purpose::{STANDARD, URL_SAFE, URL_SAFE_NO_PAD};
use base64::Engine;
use directories::ProjectDirs;
use serde::{Deserialize, Serialize};
use std::fs;
use std::path::PathBuf;

const PROTECTED_KEY: &[u8] = b"WrtcTun-2026-Secret-Key-V1!@#$%^";

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum DesktopMode {
    Proxy,
    Tun,
}

impl Default for DesktopMode {
    fn default() -> Self {
        DesktopMode::Tun
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum NavLayout {
    BottomDock,
    LeftSidebar,
}

impl Default for NavLayout {
    fn default() -> Self {
        NavLayout::BottomDock
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
pub enum AppTheme {
    CyberObsidian,
    NordicSlate,
    EmeraldMatrix,
    RoyalAmethyst,
}

impl Default for AppTheme {
    fn default() -> Self {
        AppTheme::CyberObsidian
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default)]
pub struct TunnelConfig {
    pub desktop_mode: DesktopMode,
    pub system_proxy: bool,
    pub socks_addr: String,
    pub http_addr: String,
    pub room_url: String,
    pub password: String,
    pub device_pass: String,
    pub wrtc_mode: String, // turn_direct | media_video | ws | ws_turbo | split_ws | auto
    pub profile: String,   // direct | warp
    pub workers: u32,
    pub server_udp: String,
    pub turn_proto: String, // auto | udp | tcp | both
    pub insecure_tls: bool,
    pub ad_block: bool,
    pub turn_balance: bool,
    pub dns: String,
}

impl Default for TunnelConfig {
    fn default() -> Self {
        Self {
            desktop_mode: DesktopMode::Tun,
            system_proxy: true,
            socks_addr: "127.0.0.1:10808".into(),
            http_addr: "127.0.0.1:10809".into(),
            room_url: String::new(),
            password: String::new(),
            device_pass: String::new(),
            wrtc_mode: "turn_direct".into(),
            profile: "direct".into(),
            workers: 4,
            server_udp: String::new(),
            turn_proto: "auto".into(),
            insecure_tls: true,
            ad_block: false,
            turn_balance: true,
            dns: "77.88.8.8,77.88.8.1".into(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default)]
pub struct SavedProfile {
    pub id: String,
    pub name: String,
    pub config: TunnelConfig,
}

impl Default for SavedProfile {
    fn default() -> Self {
        Self {
            id: "default".into(),
            name: "Основной профиль".into(),
            config: TunnelConfig::default(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
#[serde(default)]
pub struct ServerConfig {
    pub ssh_host: String,
    pub ssh_port: String,
    pub ssh_user: String,
    pub ssh_pass: String,
    pub ssh_key: String,
    pub room_url: String,
    pub tunnel_password: String,
    pub server_mode: String, // all | turn_direct | sfu
    pub deploy_panel: bool,
    pub panel_url: String,
    pub panel_user: String,
    pub panel_pass: String,
}

impl Default for ServerConfig {
    fn default() -> Self {
        Self {
            ssh_host: String::new(),
            ssh_port: "22".into(),
            ssh_user: "root".into(),
            ssh_pass: String::new(),
            ssh_key: String::new(),
            room_url: String::new(),
            tunnel_password: String::new(),
            server_mode: "all".into(),
            deploy_panel: true,
            panel_url: String::new(),
            panel_user: String::new(),
            panel_pass: String::new(),
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize, Default)]
#[serde(default)]
pub struct AppStatePersist {
    pub theme: AppTheme,
    pub nav_layout: NavLayout,
    pub custom_window_frame: bool,
    pub active_config: TunnelConfig,
    pub profiles: Vec<SavedProfile>,
    pub active_profile_id: String,
    pub server: ServerConfig,
    pub auto_new_room_on_start: bool,
    pub turn_flow_pin: bool,
}

fn state_path() -> PathBuf {
    if let Some(proj) = ProjectDirs::from("com", "wrtctun", "WrtcTunPC") {
        let dir = proj.config_dir();
        let _ = fs::create_dir_all(dir);
        return dir.join("state.json");
    }
    PathBuf::from("wrtctun_pc_state.json")
}

pub fn load_state() -> AppStatePersist {
    let p = state_path();
    if let Ok(raw) = fs::read_to_string(p) {
        if let Ok(st) = serde_json::from_str::<AppStatePersist>(&raw) {
            return st;
        }
    }
    AppStatePersist::default()
}

pub fn save_state(st: &AppStatePersist) {
    if let Ok(json) = serde_json::to_string_pretty(st) {
        let _ = fs::write(state_path(), json);
    }
}

fn decode_protected(b64: &str) -> Option<String> {
    let clean: String = b64.chars().filter(|c| !c.is_whitespace()).collect();
    let data = URL_SAFE
        .decode(&clean)
        .or_else(|_| URL_SAFE_NO_PAD.decode(&clean))
        .or_else(|_| STANDARD.decode(&clean))
        .ok()?;
    if data.len() <= 4 {
        return None;
    }
    let salt = &data[..4];
    let plain: Vec<u8> = data[4..]
        .iter()
        .enumerate()
        .map(|(i, &b)| {
            let k = PROTECTED_KEY[i % PROTECTED_KEY.len()]
                ^ salt[i % 4]
                ^ ((i.wrapping_mul(31) & 0xFF) as u8);
            b ^ k
        })
        .collect();
    String::from_utf8(plain).ok()
}

pub fn parse_config_input(raw: &str) -> Option<(String, TunnelConfig)> {
    let trimmed = raw.trim().trim_start_matches('\u{feff}').trim();
    if trimmed.is_empty() {
        return None;
    }
    let compact: String = trimmed.chars().filter(|c| !c.is_whitespace()).collect();
    let json_str = if let Some(idx) = compact.find("wtcfg1:") {
        let token = &compact[idx + "wtcfg1:".len()..];
        decode_protected(token)?
    } else if let Some(idx) = compact.find("wrtctun://") {
        let token = &compact[idx + "wrtctun://".len()..];
        let b = URL_SAFE
            .decode(token)
            .or_else(|_| URL_SAFE_NO_PAD.decode(token))
            .or_else(|_| STANDARD.decode(token))
            .ok()?;
        String::from_utf8(b).ok()?
    } else if let (Some(s), Some(e)) = (trimmed.find('{'), trimmed.rfind('}')) {
        if e > s {
            trimmed[s..=e].to_string()
        } else {
            return None;
        }
    } else {
        return None;
    };

    let v: serde_json::Value = serde_json::from_str(&json_str).ok()?;
    let mut cfg = TunnelConfig::default();
    let host = v.get("host").or_else(|| v.get("server")).or_else(|| v.get("ip")).and_then(|x| x.as_str()).unwrap_or("").trim().to_string();
    let udp = v.get("udp").and_then(|x| x.as_str()).unwrap_or("").trim().to_string();
    let mode_hint = v.get("mode").and_then(|x| x.as_str()).unwrap_or("").trim();
    let default_port = if mode_hint.eq_ignore_ascii_case("turn_postgres") { "51823" } else { "51821" };
    cfg.server_udp = if !udp.is_empty() {
        udp
    } else if !host.is_empty() {
        format!("{host}:{default_port}")
    } else {
        String::new()
    };
    cfg.room_url = v.get("room").or_else(|| v.get("room_url")).and_then(|x| x.as_str()).unwrap_or("").to_string();
    cfg.password = v.get("pass").or_else(|| v.get("password")).and_then(|x| x.as_str()).unwrap_or("").to_string();
    cfg.device_pass = v.get("device_pass").and_then(|x| x.as_str()).unwrap_or("").to_string();
    cfg.wrtc_mode = v
        .get("mode")
        .and_then(|x| x.as_str())
        .filter(|s| !s.is_empty())
        .unwrap_or("turn_direct")
        .to_string();
    cfg.profile = v
        .get("profile")
        .and_then(|x| x.as_str())
        .filter(|s| !s.is_empty())
        .unwrap_or("direct")
        .to_string();
    cfg.workers = v
        .get("workers")
        .and_then(|x| x.as_u64())
        .unwrap_or(4)
        .clamp(1, 36) as u32;
    cfg.turn_proto = v
        .get("tproto")
        .and_then(|x| x.as_str())
        .filter(|s| !s.is_empty())
        .unwrap_or("auto")
        .to_string();
    cfg.ad_block = v.get("ad_block").and_then(|x| x.as_bool()).unwrap_or(false);
    cfg.turn_balance = v.get("turn_bal").and_then(|x| x.as_bool()).unwrap_or(true);

    let name = v
        .get("name")
        .and_then(|x| x.as_str())
        .filter(|s| !s.trim().is_empty())
        .map(|s| s.to_string())
        .unwrap_or_else(|| {
            if !cfg.server_udp.is_empty() {
                cfg.server_udp.clone()
            } else {
                "Импорт".into()
            }
        });
    Some((name, cfg))
}

pub fn export_config_json(name: &str, cfg: &TunnelConfig) -> String {
    let obj = serde_json::json!({
        "v": 3,
        "name": name,
        "room": cfg.room_url,
        "pass": cfg.password,
        "mode": cfg.wrtc_mode,
        "profile": cfg.profile,
        "workers": cfg.workers,
        "tproto": cfg.turn_proto,
        "udp": cfg.server_udp,
        "insecure": cfg.insecure_tls,
        "ad_block": cfg.ad_block,
        "turn_bal": cfg.turn_balance,
    });
    serde_json::to_string_pretty(&obj).unwrap_or_default()
}
