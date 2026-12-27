#![windows_subsystem = "windows"]

use eframe::egui::{self, Color32, FontId, Margin, Pos2, RichText, Rounding, Stroke, Vec2};
use flate2::read::GzDecoder;
use std::fs;
use std::io::Read;
use std::os::windows::process::CommandExt;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::sync::mpsc::{self, Receiver};
use std::thread;

const CREATE_NO_WINDOW: u32 = 0x08000000;

static PAYLOAD_PC: &[u8] = include_bytes!("../payload/wrtctun-pc.exe.gz");
static PAYLOAD_CORE: &[u8] = include_bytes!("../payload/wrtctun-core.exe.gz");
static PAYLOAD_WINTUN: &[u8] = include_bytes!("../payload/wintun.dll.gz");
static ICON_PNG: &[u8] = include_bytes!("../../assets/icon.png");

const BG: Color32 = Color32::from_rgb(9, 15, 26);
const CARD: Color32 = Color32::from_rgb(16, 25, 42);
const INNER: Color32 = Color32::from_rgb(11, 18, 32);
const BORDER: Color32 = Color32::from_rgb(38, 52, 78);
const ACCENT: Color32 = Color32::from_rgb(56, 189, 248);
const OK: Color32 = Color32::from_rgb(16, 185, 129);
const ROSE: Color32 = Color32::from_rgb(244, 63, 94);
const TEXT: Color32 = Color32::from_rgb(241, 245, 249);
const MUTED: Color32 = Color32::from_rgb(148, 163, 184);

enum InstallMsg {
    Progress(f32, String),
    Done(Result<PathBuf, String>),
}

struct SetupApp {
    install_dir: String,
    desktop_shortcut: bool,
    start_menu_shortcut: bool,
    launch_after: bool,
    installing: bool,
    progress: f32,
    status: String,
    finished: bool,
    error: Option<String>,
    rx: Option<Receiver<InstallMsg>>,
    icon_tex: Option<egui::TextureHandle>,
}

impl SetupApp {
    fn new(cc: &eframe::CreationContext<'_>) -> Self {
        let local_app = std::env::var("LOCALAPPDATA").unwrap_or_else(|_| "C:\\Users\\Public".into());
        let default_dir = PathBuf::from(local_app).join("WrtcTun").to_string_lossy().to_string();

        let icon_tex = image::load_from_memory(ICON_PNG).ok().map(|img| {
            let rgba = img.to_rgba8();
            let (w, h) = rgba.dimensions();
            let ci = egui::ColorImage::from_rgba_unmultiplied([w as usize, h as usize], &rgba);
            cc.egui_ctx.load_texture("setup_icon", ci, egui::TextureOptions::LINEAR)
        });

        let mut style = (*cc.egui_ctx.style()).clone();
        style.visuals = egui::Visuals::dark();
        style.visuals.window_fill = Color32::TRANSPARENT;
        style.visuals.panel_fill = Color32::TRANSPARENT;
        style.visuals.extreme_bg_color = INNER;
        style.visuals.widgets.inactive.bg_fill = INNER;
        style.visuals.widgets.inactive.bg_stroke = Stroke::new(1.0, BORDER);
        style.visuals.widgets.inactive.rounding = Rounding::same(10.0);
        cc.egui_ctx.set_style(style);

        Self {
            install_dir: default_dir,
            desktop_shortcut: true,
            start_menu_shortcut: true,
            launch_after: true,
            installing: false,
            progress: 0.0,
            status: "Готов к установке".into(),
            finished: false,
            error: None,
            rx: None,
            icon_tex,
        }
    }

    fn start_install(&mut self) {
        let dir = PathBuf::from(self.install_dir.trim());
        let desktop = self.desktop_shortcut;
        let start_menu = self.start_menu_shortcut;
        let (tx, rx) = mpsc::channel();
        self.rx = Some(rx);
        self.installing = true;
        self.error = None;
        self.progress = 0.05;
        self.status = "Подготовка папки...".into();

        thread::spawn(move || {
            let res = run_install(&dir, desktop, start_menu, &tx);
            let _ = tx.send(InstallMsg::Done(res));
        });
    }
}

fn decompress_to(gz_bytes: &[u8], dest: &Path) -> Result<(), String> {
    let mut dec = GzDecoder::new(gz_bytes);
    let mut buf = Vec::new();
    dec.read_to_end(&mut buf).map_err(|e| format!("Ошибка распаковки: {e}"))?;
    fs::write(dest, &buf).map_err(|e| format!("Не удалось записать {}: {e}", dest.display()))?;
    Ok(())
}

fn create_shortcut(lnk_path: &Path, target: &Path, work_dir: &Path, args: &str) {
    if let Some(parent) = lnk_path.parent() {
        let _ = fs::create_dir_all(parent);
    }
    let script = format!(
        "$s=(New-Object -ComObject WScript.Shell).CreateShortcut('{}');$s.TargetPath='{}';$s.WorkingDirectory='{}';$s.Arguments='{}';$s.IconLocation='{},0';$s.Save()",
        lnk_path.to_string_lossy().replace('\'', "''"),
        target.to_string_lossy().replace('\'', "''"),
        work_dir.to_string_lossy().replace('\'', "''"),
        args.replace('\'', "''"),
        target.to_string_lossy().replace('\'', "''"),
    );
    let _ = Command::new("powershell")
        .args(["-NoProfile", "-WindowStyle", "Hidden", "-Command", &script])
        .creation_flags(CREATE_NO_WINDOW)
        .output();
}

fn run_install(
    dir: &Path,
    desktop: bool,
    start_menu: bool,
    tx: &mpsc::Sender<InstallMsg>,
) -> Result<PathBuf, String> {
    let _ = Command::new("taskkill")
        .args(["/F", "/IM", "wrtctun-pc.exe"])
        .creation_flags(CREATE_NO_WINDOW)
        .output();
    let _ = Command::new("taskkill")
        .args(["/F", "/IM", "wrtctun-core.exe"])
        .creation_flags(CREATE_NO_WINDOW)
        .output();
    thread::sleep(std::time::Duration::from_millis(250));

    fs::create_dir_all(dir).map_err(|e| format!("Не удалось создать папку: {e}"))?;

    let _ = tx.send(InstallMsg::Progress(0.20, "Распаковка WrtcTun PC UI...".into()));
    let pc_exe = dir.join("wrtctun-pc.exe");
    decompress_to(PAYLOAD_PC, &pc_exe)?;

    let _ = tx.send(InstallMsg::Progress(0.55, "Распаковка Go-ядра (TUN/Proxy)...".into()));
    decompress_to(PAYLOAD_CORE, &dir.join("wrtctun-core.exe"))?;

    let _ = tx.send(InstallMsg::Progress(0.75, "Распаковка драйвера Wintun (TUN)...".into()));
    decompress_to(PAYLOAD_WINTUN, &dir.join("wintun.dll"))?;

    if let Ok(cur_exe) = std::env::current_exe() {
        let _ = fs::copy(&cur_exe, dir.join("uninstall.exe"));
    }

    let _ = tx.send(InstallMsg::Progress(0.88, "Создание ярлыков...".into()));
    if desktop {
        if let Ok(up) = std::env::var("USERPROFILE") {
            let _ = fs::remove_file(PathBuf::from(&up).join("Desktop").join("WrtcTun PC.lnk"));
            let lnk = PathBuf::from(&up).join("Desktop").join("WrtcTun.lnk");
            create_shortcut(&lnk, &pc_exe, dir, "");
        }
    }
    if start_menu {
        if let Ok(appdata) = std::env::var("APPDATA") {
            let sm_dir = PathBuf::from(appdata).join("Microsoft\\Windows\\Start Menu\\Programs\\WrtcTun");
            create_shortcut(&sm_dir.join("WrtcTun.lnk"), &pc_exe, dir, "");
            create_shortcut(
                &sm_dir.join("Удалить WrtcTun.lnk"),
                &dir.join("uninstall.exe"),
                dir,
                &format!("--uninstall \"{}\"", dir.display()),
            );
        }
    }

    let _ = tx.send(InstallMsg::Progress(0.95, "Регистрация в Windows...".into()));
    let reg_key = r"HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\WrtcTun";
    let uninst_cmd = format!("\"{}\" --uninstall \"{}\"", dir.join("uninstall.exe").display(), dir.display());
    for (name, val) in [
        ("DisplayName", "WrtcTun"),
        ("DisplayVersion", "1.0.0"),
        ("Publisher", "VSd223 (WrtcTun Project)"),
        ("InstallLocation", &dir.to_string_lossy()),
        ("DisplayIcon", &pc_exe.to_string_lossy()),
        ("UninstallString", &uninst_cmd),
    ] {
        let _ = Command::new("reg")
            .args(["add", reg_key, "/v", name, "/t", "REG_SZ", "/d", val, "/f"])
            .creation_flags(CREATE_NO_WINDOW)
            .output();
    }

    let _ = tx.send(InstallMsg::Progress(1.0, "Установка завершена!".into()));
    Ok(pc_exe)
}

impl eframe::App for SetupApp {
    fn clear_color(&self, _visuals: &egui::Visuals) -> [f32; 4] {
        [0.0, 0.0, 0.0, 0.0]
    }

    fn update(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        if let Some(rx) = &self.rx {
            while let Ok(msg) = rx.try_recv() {
                match msg {
                    InstallMsg::Progress(p, s) => {
                        self.progress = p;
                        self.status = s;
                    }
                    InstallMsg::Done(res) => {
                        self.installing = false;
                        match res {
                            Ok(pc_exe) => {
                                self.finished = true;
                                self.progress = 1.0;
                                self.status = "WrtcTun PC успешно установлен!".into();
                                if self.launch_after {
                                    let _ = Command::new(&pc_exe).current_dir(pc_exe.parent().unwrap_or(Path::new("."))).spawn();
                                    ctx.send_viewport_cmd(egui::ViewportCommand::Close);
                                }
                            }
                            Err(e) => {
                                self.error = Some(e);
                            }
                        }
                    }
                }
            }
        }
        if self.installing {
            ctx.request_repaint_after(std::time::Duration::from_millis(30));
        }

        let screen = ctx.screen_rect();
        ctx.layer_painter(egui::LayerId::background()).rect(screen, Rounding::same(16.0), BG, Stroke::new(1.0, BORDER));

        egui::CentralPanel::default()
            .frame(egui::Frame::none().inner_margin(Margin::same(18.0)))
            .show(ctx, |ui| {
                // Header + Close
                let drag = ui.interact(egui::Rect::from_min_size(screen.min, Vec2::new(screen.width() - 40.0, 44.0)), ui.id().with("drag"), egui::Sense::drag());
                if drag.drag_started() {
                    ctx.send_viewport_cmd(egui::ViewportCommand::StartDrag);
                }

                ui.horizontal(|ui| {
                    if let Some(tex) = &self.icon_tex {
                        let (r, _) = ui.allocate_exact_size(Vec2::splat(36.0), egui::Sense::hover());
                        ui.painter().image(tex.id(), r, egui::Rect::from_min_max(Pos2::ZERO, Pos2::new(1.0, 1.0)), Color32::WHITE);
                    }
                    ui.vertical(|ui| {
                        ui.label(RichText::new("Установщик WrtcTun PC").size(16.0).strong().color(TEXT));
                        ui.label(RichText::new("v1.0.0 • Windows x64 (TUN + Proxy)").size(11.0).color(MUTED));
                    });
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        let (cr, cresp) = ui.allocate_exact_size(Vec2::splat(28.0), egui::Sense::click());
                        ui.painter().rect_filled(cr, Rounding::same(8.0), if cresp.hovered() { ROSE } else { CARD });
                        let cc = cr.center();
                        let col = if cresp.hovered() { Color32::WHITE } else { MUTED };
                        ui.painter().line_segment([Pos2::new(cc.x - 4.0, cc.y - 4.0), Pos2::new(cc.x + 4.0, cc.y + 4.0)], Stroke::new(1.5, col));
                        ui.painter().line_segment([Pos2::new(cc.x + 4.0, cc.y - 4.0), Pos2::new(cc.x - 4.0, cc.y + 4.0)], Stroke::new(1.5, col));
                        if cresp.clicked() {
                            ctx.send_viewport_cmd(egui::ViewportCommand::Close);
                        }
                    });
                });

                ui.add_space(12.0);
                egui::Frame::none()
                    .fill(CARD)
                    .stroke(Stroke::new(1.0, BORDER))
                    .rounding(Rounding::same(14.0))
                    .inner_margin(Margin::same(14.0))
                    .show(ui, |ui| {
                        ui.label(RichText::new("Папка установки").size(11.5).color(MUTED));
                        ui.add_space(4.0);
                        ui.add_enabled(!self.installing && !self.finished, egui::TextEdit::singleline(&mut self.install_dir).margin(Margin::symmetric(10.0, 8.0)).desired_width(ui.available_width()));
                        ui.add_space(10.0);
                        ui.add_enabled(!self.installing && !self.finished, egui::Checkbox::new(&mut self.desktop_shortcut, "Создать ярлык на рабочем столе"));
                        ui.add_enabled(!self.installing && !self.finished, egui::Checkbox::new(&mut self.start_menu_shortcut, "Добавить в меню «Пуск»"));
                        ui.add_enabled(!self.installing && !self.finished, egui::Checkbox::new(&mut self.launch_after, "Запустить WrtcTun PC после установки"));
                    });

                ui.add_space(10.0);
                ui.with_layout(egui::Layout::bottom_up(egui::Align::RIGHT), |ui| {
                    ui.horizontal(|ui| {
                        if self.finished {
                            let btn = egui::Button::new(RichText::new("Готово").size(13.0).strong().color(Color32::from_rgb(5, 16, 24)))
                                .fill(OK)
                                .rounding(Rounding::same(10.0))
                                .min_size(Vec2::new(124.0, 36.0));
                            if ui.add(btn).clicked() {
                                ctx.send_viewport_cmd(egui::ViewportCommand::Close);
                            }
                        } else {
                            let btn = egui::Button::new(RichText::new(if self.installing { "Установка..." } else { "Установить" }).size(13.0).strong().color(Color32::from_rgb(5, 16, 24)))
                                .fill(ACCENT)
                                .rounding(Rounding::same(10.0))
                                .min_size(Vec2::new(140.0, 36.0));
                            if ui.add_enabled(!self.installing, btn).clicked() {
                                self.start_install();
                            }
                        }
                    });
                    ui.add_space(10.0);

                    ui.with_layout(egui::Layout::top_down(egui::Align::LEFT), |ui| {
                        ui.label(RichText::new(&self.status).size(12.0).color(if self.error.is_some() { ROSE } else if self.finished { OK } else { TEXT }));
                        if let Some(err) = &self.error {
                            ui.add_space(2.0);
                            egui::ScrollArea::vertical().max_height(46.0).show(ui, |ui| {
                                ui.label(RichText::new(err).size(11.0).color(ROSE));
                            });
                        }
                        ui.add_space(6.0);
                        let (bar_r, _) = ui.allocate_exact_size(Vec2::new(ui.available_width(), 8.0), egui::Sense::hover());
                        ui.painter().rect_filled(bar_r, Rounding::same(99.0), INNER);
                        let fill_w = (bar_r.width() * self.progress.clamp(0.0, 1.0)).max(0.0);
                        if fill_w > 1.0 {
                            let fill_r = egui::Rect::from_min_size(bar_r.min, Vec2::new(fill_w, bar_r.height()));
                            ui.painter().rect_filled(fill_r, Rounding::same(99.0), if self.finished { OK } else { ACCENT });
                        }
                    });
                });
            });
    }
}

fn do_uninstall(dir: &Path) {
    let _ = Command::new("taskkill").args(["/F", "/IM", "wrtctun-core.exe"]).creation_flags(CREATE_NO_WINDOW).output();
    let _ = Command::new("taskkill").args(["/F", "/IM", "wrtctun-pc.exe"]).creation_flags(CREATE_NO_WINDOW).output();
    thread::sleep(std::time::Duration::from_millis(300));
    let _ = Command::new("route").args(["delete", "0.0.0.0", "mask", "128.0.0.0"]).creation_flags(CREATE_NO_WINDOW).output();
    let _ = Command::new("route").args(["delete", "128.0.0.0", "mask", "128.0.0.0"]).creation_flags(CREATE_NO_WINDOW).output();
    if let Ok(up) = std::env::var("USERPROFILE") {
        let _ = fs::remove_file(PathBuf::from(&up).join("Desktop").join("WrtcTun.lnk"));
        let _ = fs::remove_file(PathBuf::from(&up).join("Desktop").join("WrtcTun PC.lnk"));
    }
    if let Ok(appdata) = std::env::var("APPDATA") {
        let _ = fs::remove_dir_all(PathBuf::from(appdata).join("Microsoft\\Windows\\Start Menu\\Programs\\WrtcTun"));
    }
    let _ = Command::new("reg").args(["delete", r"HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\WrtcTun", "/f"]).creation_flags(CREATE_NO_WINDOW).output();
    for f in ["wrtctun-pc.exe", "wrtctun-core.exe", "wintun.dll"] {
        let _ = fs::remove_file(dir.join(f));
    }
    let cmd = format!("ping 127.0.0.1 -n 2 > nul & rmdir /S /Q \"{}\"", dir.display());
    let _ = Command::new("cmd").args(["/C", &cmd]).creation_flags(CREATE_NO_WINDOW).spawn();
}

fn do_update(dir: &Path) {
    thread::sleep(std::time::Duration::from_millis(450));
    let _ = Command::new("taskkill").args(["/F", "/IM", "wrtctun-core.exe"]).creation_flags(CREATE_NO_WINDOW).output();
    let _ = Command::new("taskkill").args(["/F", "/IM", "wrtctun-pc.exe"]).creation_flags(CREATE_NO_WINDOW).output();
    thread::sleep(std::time::Duration::from_millis(350));

    let _ = fs::create_dir_all(dir);
    let pc_exe = dir.join("wrtctun-pc.exe");
    let _ = decompress_to(PAYLOAD_PC, &pc_exe);
    let _ = decompress_to(PAYLOAD_CORE, &dir.join("wrtctun-core.exe"));
    let _ = decompress_to(PAYLOAD_WINTUN, &dir.join("wintun.dll"));

    let uninst = dir.join("uninstall.exe");
    if uninst.exists() {
        if let Ok(cur_exe) = std::env::current_exe() {
            let _ = fs::copy(&cur_exe, &uninst);
        }
    }
    let _ = Command::new(&pc_exe).current_dir(dir).spawn();
}

fn main() -> eframe::Result<()> {
    let args: Vec<String> = std::env::args().collect();
    if let Some(pos) = args.iter().position(|a| a == "--update") {
        if let Some(dir) = args.get(pos + 1) {
            do_update(Path::new(dir));
        }
        return Ok(());
    }
    if let Some(pos) = args.iter().position(|a| a == "--uninstall") {
        if let Some(dir) = args.get(pos + 1) {
            do_uninstall(Path::new(dir));
        }
        return Ok(());
    }

    let mut vp = egui::ViewportBuilder::default()
        .with_inner_size([490.0, 430.0])
        .with_resizable(false)
        .with_decorations(false)
        .with_transparent(true);
    if let Ok(img) = image::load_from_memory(ICON_PNG) {
        let rgba = img.to_rgba8();
        let (w, h) = rgba.dimensions();
        vp = vp.with_icon(egui::IconData { rgba: rgba.into_raw(), width: w, height: h });
    }
    let options = eframe::NativeOptions { viewport: vp, ..Default::default() };
    eframe::run_native("Установка WrtcTun PC", options, Box::new(|cc| Ok(Box::new(SetupApp::new(cc)))))
}
