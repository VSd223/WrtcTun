use std::process::Command;
use std::sync::{Arc, Mutex};
use std::thread;

#[cfg(windows)]
use std::os::windows::process::CommandExt;

const LATEST_API: &str = "https://api.github.com/repos/VSd223/WrtcTun/releases/latest";
const CREATE_NO_WINDOW: u32 = 0x08000000;

#[derive(Clone, Debug)]
pub struct AppUpdateInfo {
    pub version: String,
    pub notes: String,
    pub setup_url: String,
}

#[derive(Default, Clone)]
pub struct UpdateState {
    pub checking: bool,
    pub downloading: bool,
    pub show_modal: bool,
    pub status: String,
    pub notice_up_to_date: bool,
    pub pending: Option<AppUpdateInfo>,
}

fn parse_ver(s: &str) -> (u32, u32, u32) {
    let clean = s.trim().trim_start_matches(['v', 'V']);
    let mut parts = clean.split('.');
    let major = parts.next().and_then(|x| x.parse::<u32>().ok()).unwrap_or(0);
    let minor = parts.next().and_then(|x| x.parse::<u32>().ok()).unwrap_or(0);
    let patch = parts
        .next()
        .and_then(|x| x.split('-').next())
        .and_then(|x| x.parse::<u32>().ok())
        .unwrap_or(0);
    (major, minor, patch)
}

fn is_newer(remote: &str, local: &str) -> bool {
    parse_ver(remote) > parse_ver(local)
}

pub fn check_for_update_async(state: Arc<Mutex<UpdateState>>, manual: bool) {
    {
        if let Ok(mut st) = state.lock() {
            if st.checking || st.downloading {
                return;
            }
            st.checking = true;
            st.notice_up_to_date = false;
            if manual {
                st.status = "Проверка обновлений...".into();
            }
        }
    }

    thread::spawn(move || {
        let res = fetch_latest_release();
        if let Ok(mut st) = state.lock() {
            st.checking = false;
            match res {
                Ok(Some(info)) => {
                    st.status = format!("Доступно обновление v{}", info.version);
                    st.pending = Some(info);
                    st.show_modal = true;
                }
                Ok(None) => {
                    st.pending = None;
                    if manual {
                        st.status = format!("У вас последняя версия v{}", env!("CARGO_PKG_VERSION"));
                        st.notice_up_to_date = true;
                    } else {
                        st.status.clear();
                    }
                }
                Err(err) => {
                    if manual {
                        st.status = format!("Ошибка проверки: {err}");
                    }
                }
            }
        }
    });
}

fn fetch_latest_release() -> Result<Option<AppUpdateInfo>, String> {
    let mut cmd = Command::new("curl.exe");
    cmd.args([
        "-fsSL",
        "--connect-timeout",
        "6",
        "--max-time",
        "12",
        "-H",
        "Accept: application/vnd.github+json",
        "-A",
        "WrtcTun-PC",
        LATEST_API,
    ]);
    #[cfg(windows)]
    cmd.creation_flags(CREATE_NO_WINDOW);

    let out = cmd.output().map_err(|e| format!("curl: {e}"))?;
    if !out.status.success() {
        return Err(format!("HTTP/curl exit {}", out.status));
    }
    let body = String::from_utf8_lossy(&out.stdout);
    let val: serde_json::Value = serde_json::from_str(&body).map_err(|e| format!("json: {e}"))?;

    let tag = val.get("tag_name").and_then(|v| v.as_str()).unwrap_or("").trim();
    if tag.is_empty() || !is_newer(tag, env!("CARGO_PKG_VERSION")) {
        return Ok(None);
    }

    let notes = val
        .get("body")
        .and_then(|v| v.as_str())
        .unwrap_or("")
        .trim()
        .to_string();

    let mut setup_url = String::new();
    if let Some(assets) = val.get("assets").and_then(|v| v.as_array()) {
        for a in assets {
            let name = a.get("name").and_then(|v| v.as_str()).unwrap_or("");
            let dl = a.get("browser_download_url").and_then(|v| v.as_str()).unwrap_or("");
            if name.eq_ignore_ascii_case("WrtcTun-PC-Setup-x64.exe") && !dl.is_empty() {
                setup_url = dl.to_string();
                break;
            }
        }
    }
    if setup_url.is_empty() {
        return Err("В релизе не найден WrtcTun-PC-Setup-x64.exe".into());
    }

    Ok(Some(AppUpdateInfo {
        version: tag.trim_start_matches(['v', 'V']).to_string(),
        notes,
        setup_url,
    }))
}

pub fn download_and_install_async(info: AppUpdateInfo, state: Arc<Mutex<UpdateState>>) {
    {
        if let Ok(mut st) = state.lock() {
            if st.downloading {
                return;
            }
            st.downloading = true;
            st.status = format!("Скачивание v{}...", info.version);
        }
    }

    thread::spawn(move || {
        let tmp_setup = std::env::temp_dir().join("WrtcTun-PC-Setup-x64.exe");
        let _ = std::fs::remove_file(&tmp_setup);

        let mut cmd = Command::new("curl.exe");
        cmd.args([
            "-fSL",
            "--connect-timeout",
            "10",
            "--max-time",
            "180",
            "-A",
            "WrtcTun-PC",
            "-o",
            &tmp_setup.to_string_lossy(),
            &info.setup_url,
        ]);
        #[cfg(windows)]
        cmd.creation_flags(CREATE_NO_WINDOW);

        let ok = cmd
            .output()
            .map(|o| o.status.success() && tmp_setup.exists())
            .unwrap_or(false);

        if !ok {
            if let Ok(mut st) = state.lock() {
                st.downloading = false;
                st.status = "Ошибка скачивания обновления с GitHub".into();
            }
            return;
        }

        let install_dir = std::env::current_exe()
            .ok()
            .and_then(|p| p.parent().map(|d| d.to_path_buf()))
            .unwrap_or_else(|| std::path::PathBuf::from("."));

        if let Ok(mut st) = state.lock() {
            st.status = "Установка обновления поверх текущей версии...".into();
        }

        let mut up = Command::new(&tmp_setup);
        up.args(["--update", &install_dir.to_string_lossy()]);
        if up.spawn().is_ok() {
            std::process::exit(0);
        } else if let Ok(mut st) = state.lock() {
            st.downloading = false;
            st.status = "Не удалось запустить установщик обновления".into();
        }
    });
}
