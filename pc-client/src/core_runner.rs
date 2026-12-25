use crate::models::{DesktopMode, ServerConfig, TunnelConfig};
use std::io::{BufRead, BufReader, Write};
use std::path::PathBuf;
use std::process::{Child, Command, Stdio};
use std::sync::{Arc, Mutex};
use std::thread;

#[cfg(windows)]
use std::os::windows::process::CommandExt;

#[cfg(windows)]
const CREATE_NO_WINDOW: u32 = 0x08000000;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ConnStatus {
    Disconnected,
    Connecting,
    Connected,
    Error(String),
}

#[derive(Debug, Clone)]
pub struct CoreTelemetry {
    pub status: ConnStatus,
    pub tun_ip: String,
    pub mtu: i32,
    pub tx_bytes: u64,
    pub rx_bytes: u64,
    pub tx_bps: u64,
    pub rx_bps: u64,
    pub active_workers: u32,
    pub total_workers: u32,
    pub logs: Vec<String>,
    pub deploy_running: bool,
    pub deploy_status: String,
    pub deploy_logs: Vec<String>,
    pub parsed_panel_url: String,
    pub parsed_panel_user: String,
    pub parsed_panel_pass: String,
}

impl Default for CoreTelemetry {
    fn default() -> Self {
        Self {
            status: ConnStatus::Disconnected,
            tun_ip: String::new(),
            mtu: 0,
            tx_bytes: 0,
            rx_bytes: 0,
            tx_bps: 0,
            rx_bps: 0,
            active_workers: 0,
            total_workers: 0,
            logs: Vec::new(),
            deploy_running: false,
            deploy_status: String::new(),
            deploy_logs: Vec::new(),
            parsed_panel_url: String::new(),
            parsed_panel_user: String::new(),
            parsed_panel_pass: String::new(),
        }
    }
}

pub struct CoreRunner {
    pub telemetry: Arc<Mutex<CoreTelemetry>>,
    child: Arc<Mutex<Option<Child>>>,
    sys_proxy_active: Arc<Mutex<bool>>,
}

impl CoreRunner {
    pub fn new() -> Self {
        Self {
            telemetry: Arc::new(Mutex::new(CoreTelemetry::default())),
            child: Arc::new(Mutex::new(None)),
            sys_proxy_active: Arc::new(Mutex::new(false)),
        }
    }

    pub fn find_core_binary() -> Option<PathBuf> {
        if let Ok(exe) = std::env::current_exe() {
            if let Some(dir) = exe.parent() {
                let p = dir.join("wrtctun-core.exe");
                if p.exists() {
                    return Some(p);
                }
            }
        }
        let local = PathBuf::from("wrtctun-core.exe");
        if local.exists() {
            return Some(local);
        }
        let dev = PathBuf::from("pc-client/wrtctun-core.exe");
        if dev.exists() {
            return Some(dev);
        }
        None
    }

    fn push_log(tel: &Arc<Mutex<CoreTelemetry>>, line: String) {
        if let Ok(mut t) = tel.lock() {
            t.logs.push(line);
            if t.logs.len() > 300 {
                let drop_n = t.logs.len() - 300;
                t.logs.drain(0..drop_n);
            }
        }
    }

    pub fn set_windows_system_proxy(enable: bool, http_addr: &str) {
        #[cfg(windows)]
        {
            let key = r"HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings";
            if enable {
                let _ = Command::new("reg")
                    .args(["add", key, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "1", "/f"])
                    .creation_flags(CREATE_NO_WINDOW)
                    .output();
                let _ = Command::new("reg")
                    .args(["add", key, "/v", "ProxyServer", "/t", "REG_SZ", "/d", http_addr, "/f"])
                    .creation_flags(CREATE_NO_WINDOW)
                    .output();
            } else {
                let _ = Command::new("reg")
                    .args(["add", key, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "0", "/f"])
                    .creation_flags(CREATE_NO_WINDOW)
                    .output();
            }
        }
    }

    pub fn start(&self, cfg: &TunnelConfig) {
        self.stop();
        let Some(bin) = Self::find_core_binary() else {
            if let Ok(mut t) = self.telemetry.lock() {
                t.status = ConnStatus::Error("Не найден wrtctun-core.exe".into());
            }
            return;
        };

        let mode_arg = match cfg.desktop_mode {
            DesktopMode::Proxy => "proxy",
            DesktopMode::Tun => "tun",
        };

        let mut cmd = Command::new(&bin);
        cmd.args([
            "-mode", mode_arg,
            "-wrtc-mode", cfg.wrtc_mode.trim(),
            "-profile", cfg.profile.trim(),
            "-password", cfg.password.trim(),
            "-workers", &cfg.workers.clamp(1, 36).to_string(),
            "-turn-proto", cfg.turn_proto.trim(),
            "-device-id", "wrtctun-pc",
        ]);
        if !cfg.room_url.trim().is_empty() {
            cmd.args(["-room", cfg.room_url.trim()]);
        }
        if !cfg.server_udp.trim().is_empty() {
            cmd.args(["-server-udp", cfg.server_udp.trim()]);
        }
        if cfg.insecure_tls {
            cmd.arg("-insecure-tls");
        }
        if cfg.ad_block {
            cmd.arg("-adblock");
        }
        if !cfg.turn_balance {
            cmd.arg("-turn-balance=false");
        }
        if cfg.desktop_mode == DesktopMode::Proxy {
            cmd.args(["-socks-listen", cfg.socks_addr.trim()]);
            cmd.args(["-http-listen", cfg.http_addr.trim()]);
        }

        cmd.stdin(Stdio::piped())
            .stdout(Stdio::piped())
            .stderr(Stdio::piped());

        #[cfg(windows)]
        cmd.creation_flags(CREATE_NO_WINDOW);

        if let Ok(mut t) = self.telemetry.lock() {
            t.status = ConnStatus::Connecting;
            t.tx_bytes = 0;
            t.rx_bytes = 0;
            t.tx_bps = 0;
            t.rx_bps = 0;
            t.active_workers = 0;
            t.total_workers = cfg.workers;
            t.logs.clear();
            t.logs.push(format!("[CORE] Запуск {} (-mode {})", bin.display(), mode_arg));
        }

        let Ok(mut child) = cmd.spawn() else {
            if let Ok(mut t) = self.telemetry.lock() {
                t.status = ConnStatus::Error("Не удалось запустить wrtctun-core.exe".into());
            }
            return;
        };

        if cfg.desktop_mode == DesktopMode::Proxy && cfg.system_proxy {
            Self::set_windows_system_proxy(true, cfg.http_addr.trim());
            if let Ok(mut sp) = self.sys_proxy_active.lock() {
                *sp = true;
            }
            Self::push_log(&self.telemetry, format!("[WIN] Системный прокси включён ({})", cfg.http_addr.trim()));
        }

        let stdout = child.stdout.take();
        let stderr = child.stderr.take();
        if let Ok(mut c) = self.child.lock() {
            *c = Some(child);
        }

        let tel_out = Arc::clone(&self.telemetry);
        let child_ref = Arc::clone(&self.child);
        let sp_ref = Arc::clone(&self.sys_proxy_active);
        if let Some(out) = stdout {
            thread::spawn(move || {
                let reader = BufReader::new(out);
                let mut prev_tx = 0u64;
                let mut prev_rx = 0u64;
                for line in reader.lines().map_while(Result::ok) {
                    if let Some(rest) = line.strip_prefix("STATE|") {
                        if let Ok(mut t) = tel_out.lock() {
                            if rest == "connecting" {
                                t.status = ConnStatus::Connecting;
                            } else if rest == "connected" {
                                t.status = ConnStatus::Connected;
                            } else if rest == "stopped" {
                                t.status = ConnStatus::Disconnected;
                            } else if let Some(err) = rest.strip_prefix("error|") {
                                t.status = ConnStatus::Error(err.to_string());
                            }
                        }
                    } else if let Some(rest) = line.strip_prefix("RAWCONF|") {
                        let parts: Vec<&str> = rest.split('|').collect();
                        if let Ok(mut t) = tel_out.lock() {
                            if let Some(ip) = parts.first() {
                                t.tun_ip = (*ip).to_string();
                            }
                            if let Some(m) = parts.get(2).and_then(|x| x.parse::<i32>().ok()) {
                                t.mtu = m;
                            }
                        }
                    } else if let Some(rest) = line.strip_prefix("STATS|") {
                        let parts: Vec<&str> = rest.split('|').collect();
                        let tx = parts.first().and_then(|x| x.parse::<u64>().ok()).unwrap_or(0);
                        let rx = parts.get(1).and_then(|x| x.parse::<u64>().ok()).unwrap_or(0);
                        let d_tx = tx.saturating_sub(prev_tx);
                        let d_rx = rx.saturating_sub(prev_rx);
                        prev_tx = tx;
                        prev_rx = rx;
                        if let Ok(mut t) = tel_out.lock() {
                            t.tx_bytes = tx;
                            t.rx_bytes = rx;
                            t.tx_bps = d_tx;
                            t.rx_bps = d_rx;
                        }
                    } else if let Some(rest) = line.strip_prefix("WORKERS|") {
                        if let Some(counts) = rest.split('|').next() {
                            let nums: Vec<&str> = counts.split('/').collect();
                            let act = nums.first().and_then(|x| x.parse::<u32>().ok()).unwrap_or(0);
                            let tot = nums.get(1).and_then(|x| x.parse::<u32>().ok()).unwrap_or(0);
                            if let Ok(mut t) = tel_out.lock() {
                                t.active_workers = act;
                                t.total_workers = tot;
                            }
                        }
                    } else {
                        Self::push_log(&tel_out, line);
                    }
                }
                // Process exited
                if let Ok(mut sp) = sp_ref.lock() {
                    if *sp {
                        Self::set_windows_system_proxy(false, "");
                        *sp = false;
                    }
                }
                if let Ok(mut c) = child_ref.lock() {
                    if let Some(mut ch) = c.take() {
                        let _ = ch.wait();
                    }
                }
                if let Ok(mut t) = tel_out.lock() {
                    if !matches!(t.status, ConnStatus::Error(_)) {
                        t.status = ConnStatus::Disconnected;
                    }
                    t.tx_bps = 0;
                    t.rx_bps = 0;
                    t.active_workers = 0;
                }
            });
        }

        let tel_err = Arc::clone(&self.telemetry);
        if let Some(err) = stderr {
            thread::spawn(move || {
                let reader = BufReader::new(err);
                for line in reader.lines().map_while(Result::ok) {
                    Self::push_log(&tel_err, line);
                }
            });
        }
    }

    pub fn stop(&self) {
        if let Ok(mut sp) = self.sys_proxy_active.lock() {
            if *sp {
                Self::set_windows_system_proxy(false, "");
                *sp = false;
            }
        }
        if let Ok(mut c) = self.child.lock() {
            if let Some(mut ch) = c.take() {
                if let Some(mut stdin) = ch.stdin.take() {
                    let _ = writeln!(stdin, "STOP");
                    let _ = stdin.flush();
                }
                let _ = ch.kill();
                let _ = ch.wait();
            }
        }
        if let Ok(mut t) = self.telemetry.lock() {
            t.status = ConnStatus::Disconnected;
            t.tx_bps = 0;
            t.rx_bps = 0;
            t.active_workers = 0;
        }
    }

    pub fn run_server_action(&self, srv: &ServerConfig, action: &str) {
        let Some(bin) = Self::find_core_binary() else {
            if let Ok(mut t) = self.telemetry.lock() {
                t.deploy_status = "Ошибка: не найден wrtctun-core.exe".into();
            }
            return;
        };
        {
            let Ok(mut t) = self.telemetry.lock() else { return };
            if t.deploy_running {
                return;
            }
            t.deploy_running = true;
            t.deploy_status = format!("Выполнение {action} на {}...", srv.ssh_host.trim());
            if action == "deploy" {
                t.deploy_logs.clear();
            }
        }

        let srv = srv.clone();
        let act = action.to_string();
        let tel = Arc::clone(&self.telemetry);
        thread::spawn(move || {
            let mut cmd = Command::new(&bin);
            let mode = if act == "deploy" { "deploy".into() } else { format!("srv-{act}") };
            cmd.args([
                "-mode", &mode,
                "-ssh-host", srv.ssh_host.trim(),
                "-ssh-port", if srv.ssh_port.trim().is_empty() { "22" } else { srv.ssh_port.trim() },
                "-ssh-user", if srv.ssh_user.trim().is_empty() { "root" } else { srv.ssh_user.trim() },
                "-ssh-pass", &srv.ssh_pass,
            ]);
            if !srv.ssh_key.trim().is_empty() {
                let key_path = std::env::temp_dir().join("wrtctun_pc_ssh_key.pem");
                let _ = std::fs::write(&key_path, srv.ssh_key.trim());
                cmd.args(["-ssh-key", &key_path.to_string_lossy()]);
            }
            if act == "deploy" {
                let srv_bin = bin.parent().unwrap_or(std::path::Path::new(".")).join("wrtctun-server-linux-amd64");
                cmd.args([
                    "-srv-bin", &srv_bin.to_string_lossy(),
                    "-room", srv.room_url.trim(),
                    "-password", &srv.tunnel_password,
                    "-srv-mode", srv.server_mode.trim(),
                    &format!("-panel={}", srv.deploy_panel),
                ]);
            }
            cmd.stdout(Stdio::piped()).stderr(Stdio::piped());
            #[cfg(windows)]
            cmd.creation_flags(CREATE_NO_WINDOW);

            match cmd.spawn() {
                Ok(mut ch) => {
                    if let Some(out) = ch.stdout.take() {
                        for line in BufReader::new(out).lines().map_while(Result::ok) {
                            let clean = line.strip_prefix("DEPLOY_LOG|").unwrap_or(&line).to_string();
                            if let Ok(mut t) = tel.lock() {
                                if let Some(ok_msg) = line.strip_prefix("DEPLOY|ok|") {
                                    t.deploy_status = format!("Успех: {ok_msg}");
                                } else if let Some(err_msg) = line.strip_prefix("DEPLOY|error|") {
                                    t.deploy_status = format!("Ошибка: {err_msg}");
                                    t.deploy_logs.push(format!("[ОШИБКА] {err_msg}"));
                                } else {
                                    t.deploy_logs.push(clean.clone());
                                    if let Some(u) = clean.split("Веб-панель:").nth(1) {
                                        let url = u.trim().to_string();
                                        if url.starts_with("http") {
                                            t.parsed_panel_url = url;
                                        }
                                    }
                                    if clean.contains("Логин:") && clean.contains("Пароль:") {
                                        if let Some(after_u) = clean.split("Логин:").nth(1) {
                                            let parts: Vec<&str> = after_u.split('|').collect();
                                            if let Some(u) = parts.first() {
                                                t.parsed_panel_user = u.trim().to_string();
                                            }
                                            if let Some(after_p) = parts.get(1).and_then(|s| s.split("Пароль:").nth(1)) {
                                                if let Some(pw) = after_p.split_whitespace().next() {
                                                    t.parsed_panel_pass = pw.trim().to_string();
                                                }
                                            }
                                        }
                                    }
                                    if clean.contains("[UNINSTALL]") {
                                        t.parsed_panel_url.clear();
                                        t.parsed_panel_user.clear();
                                        t.parsed_panel_pass.clear();
                                    }
                                }
                            }
                        }
                    }
                    let _ = ch.wait();
                }
                Err(e) => {
                    if let Ok(mut t) = tel.lock() {
                        t.deploy_status = format!("Ошибка запуска: {e}");
                    }
                }
            }
            if let Ok(mut t) = tel.lock() {
                t.deploy_running = false;
            }
        });
    }
}
