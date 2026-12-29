#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

mod core_runner;
mod models;
mod updater;

use core_runner::{ConnStatus, CoreRunner};
use eframe::egui::{self, Align, Color32, FontId, Frame, Layout, Margin, Pos2, RichText, Rounding, Stroke, Vec2};
use models::{export_config_json, load_state, parse_config_input, save_state, AppStatePersist, AppTheme, DesktopMode, NavLayout, SavedProfile};
use std::collections::VecDeque;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

const ROSE: Color32 = Color32::from_rgb(239, 68, 68);
const AMBER: Color32 = Color32::from_rgb(245, 158, 11);

#[derive(Clone, Copy)]
struct ThemePalette {
    name: &'static str,
    bg: Color32,
    sidebar: Color32,
    topbar: Color32,
    card: Color32,
    inner: Color32,
    border: Color32,
    accent: Color32,
    accent_bright: Color32,
    ok: Color32,
    text: Color32,
    muted: Color32,
}

fn palette(t: AppTheme) -> ThemePalette {
    match t {
        AppTheme::CyberObsidian => ThemePalette {
            name: "Cyber Obsidian",
            bg: Color32::from_rgb(7, 11, 20),
            sidebar: Color32::from_rgb(10, 15, 28),
            topbar: Color32::from_rgb(11, 17, 30),
            card: Color32::from_rgb(15, 22, 37),
            inner: Color32::from_rgb(10, 15, 27),
            border: Color32::from_rgb(32, 46, 68),
            accent: Color32::from_rgb(6, 182, 212),
            accent_bright: Color32::from_rgb(56, 189, 248),
            ok: Color32::from_rgb(16, 185, 129),
            text: Color32::from_rgb(241, 245, 249),
            muted: Color32::from_rgb(148, 163, 184),
        },
        AppTheme::NordicSlate => ThemePalette {
            name: "Nordic Slate",
            bg: Color32::from_rgb(20, 26, 36),
            sidebar: Color32::from_rgb(24, 31, 43),
            topbar: Color32::from_rgb(24, 31, 43),
            card: Color32::from_rgb(30, 39, 54),
            inner: Color32::from_rgb(22, 28, 40),
            border: Color32::from_rgb(52, 66, 88),
            accent: Color32::from_rgb(125, 211, 252),
            accent_bright: Color32::from_rgb(186, 230, 253),
            ok: Color32::from_rgb(110, 231, 183),
            text: Color32::from_rgb(241, 245, 249),
            muted: Color32::from_rgb(148, 163, 184),
        },
        AppTheme::EmeraldMatrix => ThemePalette {
            name: "Emerald Matrix",
            bg: Color32::from_rgb(5, 14, 11),
            sidebar: Color32::from_rgb(7, 20, 16),
            topbar: Color32::from_rgb(8, 22, 17),
            card: Color32::from_rgb(11, 29, 23),
            inner: Color32::from_rgb(7, 19, 15),
            border: Color32::from_rgb(24, 62, 48),
            accent: Color32::from_rgb(16, 185, 129),
            accent_bright: Color32::from_rgb(52, 211, 153),
            ok: Color32::from_rgb(34, 211, 238),
            text: Color32::from_rgb(236, 253, 245),
            muted: Color32::from_rgb(134, 179, 160),
        },
        AppTheme::RoyalAmethyst => ThemePalette {
            name: "Royal Amethyst",
            bg: Color32::from_rgb(12, 9, 24),
            sidebar: Color32::from_rgb(16, 12, 32),
            topbar: Color32::from_rgb(18, 14, 36),
            card: Color32::from_rgb(24, 18, 46),
            inner: Color32::from_rgb(15, 11, 30),
            border: Color32::from_rgb(56, 42, 92),
            accent: Color32::from_rgb(168, 85, 247),
            accent_bright: Color32::from_rgb(192, 132, 252),
            ok: Color32::from_rgb(56, 189, 248),
            text: Color32::from_rgb(245, 243, 255),
            muted: Color32::from_rgb(167, 155, 198),
        },
    }
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum Tab {
    Tunnel,
    Profiles,
    Server,
    Settings,
    Logs,
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum LogFilter {
    All,
    Info,
    Warn,
    Error,
}

#[derive(Clone, Copy)]
struct Spring {
    x: f32,
    v: f32,
    t: f32,
    k: f32,
    c: f32,
}

impl Spring {
    fn new(x: f32, k: f32, c: f32) -> Self {
        Self { x, v: 0.0, t: x, k, c }
    }
    fn tune(&mut self, k: f32, c: f32) {
        self.k = k;
        self.c = c;
    }
    fn step(&mut self, dt: f32) {
        let a = -self.k * (self.x - self.t) - self.c * self.v;
        self.v += a * dt;
        self.x += self.v * dt;
    }
}

struct JellySliderState {
    x: Spring,
    dx: Spring,
    dy: Spring,
    ds: Spring,
    ps: Spring,
    dragging: bool,
    init: bool,
}

impl JellySliderState {
    fn new() -> Self {
        Self {
            x: Spring::new(0.0, 900.0, 50.0),
            dx: Spring::new(0.0, 260.0, 18.0),
            dy: Spring::new(0.0, 420.0, 22.0),
            ds: Spring::new(0.0, 420.0, 22.0),
            ps: Spring::new(1.0, 520.0, 16.0),
            dragging: false,
            init: false,
        }
    }
}

struct WrtcTunPcApp {
    state: AppStatePersist,
    runner: CoreRunner,
    tab: Tab,
    tab_changed_at: Instant,
    app_icon_tex: Option<egui::TextureHandle>,
    notice: Option<(String, Instant)>,
    new_prof_name: String,
    import_text: String,
    show_import_box: bool,
    show_tun_pass: bool,
    show_ssh_pass: bool,
    log_filter: LogFilter,
    log_search: String,
    hist_tx: VecDeque<f32>,
    hist_rx: VecDeque<f32>,
    last_sample: Instant,
    connected_since: Option<Instant>,
    last_frame: Instant,
    nav_a: Spring,
    nav_b: Spring,
    nav_cur: usize,
    nav_init: bool,
    mode_a: Spring,
    mode_b: Spring,
    mode_cur: usize,
    mode_init: bool,
    jelly: JellySliderState,
    proto_select_open: bool,
    proto_select_anim: Spring,
    proto_hl_a: Spring,
    proto_hl_b: Spring,
    proto_hl_cur: usize,
    theme_select_open: bool,
    theme_select_anim: Spring,
    theme_hl_a: Spring,
    theme_hl_b: Spring,
    theme_hl_cur: usize,
    sphere_burst: Spring,
    sphere_green: Spring,
    prev_conn_anim: bool,
    editing_profile_id: Option<String>,
    editing_draft: Option<SavedProfile>,
    edit_show_pass: bool,
    copied_profile: Option<(String, Instant)>,
    screenshot_path: Option<String>,
    screenshot_frames: u32,
    update_state: Arc<Mutex<updater::UpdateState>>,
    upd_banner_dismissed: bool,
    show_manual_add: bool,
    manual_name: String,
    manual_cfg: models::TunnelConfig,
    ssh_key_pick: Arc<Mutex<Option<Result<String, String>>>>,
    win_corners_applied: bool,
    initial_custom_frame: bool,
}

impl WrtcTunPcApp {
    fn apply_theme(ctx: &egui::Context, p: ThemePalette) {
        let mut style = (*ctx.style()).clone();
        style.visuals = egui::Visuals::dark();
        style.visuals.window_fill = Color32::TRANSPARENT;
        style.visuals.panel_fill = Color32::TRANSPARENT;
        style.visuals.extreme_bg_color = p.inner;
        style.visuals.widgets.inactive.bg_fill = p.inner;
        style.visuals.widgets.inactive.weak_bg_fill = p.inner;
        style.visuals.widgets.inactive.bg_stroke = Stroke::new(1.0_f32, p.border);
        style.visuals.widgets.inactive.rounding = Rounding::same(10.0_f32);
        style.visuals.widgets.hovered.bg_fill = p.card;
        style.visuals.widgets.hovered.bg_stroke = Stroke::new(1.0_f32, p.accent);
        style.visuals.widgets.hovered.rounding = Rounding::same(10.0_f32);
        style.visuals.widgets.active.bg_fill = p.accent.linear_multiply(0.35_f32);
        style.visuals.widgets.active.rounding = Rounding::same(10.0_f32);
        style.spacing.item_spacing = Vec2::new(8.0_f32, 8.0_f32);
        style.spacing.button_padding = Vec2::new(14.0_f32, 8.0_f32);
        style.spacing.text_edit_width = 220.0_f32;
        ctx.set_style(style);
    }

    fn new(cc: &eframe::CreationContext<'_>) -> Self {
        let mut st = load_state();
        if st.profiles.is_empty() {
            st.profiles.push(SavedProfile::default());
            st.active_profile_id = "default".into();
        }
        Self::apply_theme(&cc.egui_ctx, palette(st.theme));
        let app_icon_tex = load_app_icon().map(|ic| {
            let ci = egui::ColorImage::from_rgba_unmultiplied([ic.width as usize, ic.height as usize], &ic.rgba);
            cc.egui_ctx.load_texture("wrtctun_logo", ci, egui::TextureOptions::LINEAR)
        });
        let start_tab = match std::env::var("WRTCTUN_TAB").as_deref() {
            Ok("profiles") => Tab::Profiles,
            Ok("server") => Tab::Server,
            Ok("settings") => Tab::Settings,
            Ok("logs") => Tab::Logs,
            _ => Tab::Tunnel,
        };
        let update_state = Arc::new(Mutex::new(updater::UpdateState::default()));
        updater::check_for_update_async(Arc::clone(&update_state), false);
        Self {
            state: st,
            runner: CoreRunner::new(),
            tab: start_tab,
            tab_changed_at: Instant::now(),
            app_icon_tex,
            notice: None,
            new_prof_name: String::new(),
            import_text: String::new(),
            show_import_box: false,
            show_tun_pass: false,
            show_ssh_pass: false,
            log_filter: LogFilter::All,
            log_search: String::new(),
            hist_tx: VecDeque::from(vec![0.0_f32; 44]),
            hist_rx: VecDeque::from(vec![0.0_f32; 44]),
            last_sample: Instant::now(),
            connected_since: None,
            last_frame: Instant::now(),
            nav_a: Spring::new(0.0, 620.0, 40.0),
            nav_b: Spring::new(0.0, 170.0, 19.0),
            nav_cur: 0,
            nav_init: false,
            mode_a: Spring::new(0.0, 620.0, 40.0),
            mode_b: Spring::new(0.0, 170.0, 19.0),
            mode_cur: 0,
            mode_init: false,
            jelly: JellySliderState::new(),
            proto_select_open: false,
            proto_select_anim: Spring::new(0.0, 360.0, 24.0),
            proto_hl_a: Spring::new(0.0, 620.0, 34.0),
            proto_hl_b: Spring::new(0.0, 220.0, 21.0),
            proto_hl_cur: 0,
            theme_select_open: false,
            theme_select_anim: Spring::new(0.0, 360.0, 24.0),
            theme_hl_a: Spring::new(0.0, 620.0, 34.0),
            theme_hl_b: Spring::new(0.0, 220.0, 21.0),
            theme_hl_cur: 0,
            sphere_burst: Spring::new(0.0, 210.0, 14.0),
            sphere_green: Spring::new(0.0, 140.0, 22.0),
            prev_conn_anim: false,
            editing_profile_id: None,
            editing_draft: None,
            edit_show_pass: false,
            copied_profile: None,
            screenshot_path: std::env::var("WRTCTUN_SCREENSHOT").ok(),
            screenshot_frames: 0,
            update_state,
            upd_banner_dismissed: false,
            show_manual_add: false,
            manual_name: String::new(),
            manual_cfg: models::TunnelConfig::default(),
            ssh_key_pick: Arc::new(Mutex::new(None)),
            win_corners_applied: false,
            initial_custom_frame: models::load_state().custom_window_frame,
        }
    }

    fn set_theme(&mut self, ctx: &egui::Context, theme: AppTheme) {
        self.state.theme = theme;
        Self::apply_theme(ctx, palette(theme));
        save_state(&self.state);
        self.show_notice(format!("Тема: {}", palette(theme).name));
    }

    fn show_notice(&mut self, msg: impl Into<String>) {
        self.notice = Some((msg.into(), Instant::now()));
    }

    fn copy_to_clipboard(&mut self, text: &str, ok_msg: &str) {
        if let Ok(mut cb) = arboard::Clipboard::new() {
            if cb.set_text(text.to_string()).is_ok() {
                self.show_notice(ok_msg);
                return;
            }
        }
        self.show_notice("Не удалось скопировать в буфер обмена");
    }

    fn read_clipboard_text() -> String {
        if let Ok(mut cb) = arboard::Clipboard::new() {
            if let Ok(t) = cb.get_text() {
                if !t.trim().is_empty() {
                    return t;
                }
            }
        }
        #[cfg(windows)]
        {
            use std::os::windows::process::CommandExt;
            if let Ok(out) = std::process::Command::new("powershell")
                .args(["-NoProfile", "-Command", "Get-Clipboard -Raw"])
                .creation_flags(0x08000000)
                .output()
            {
                let s = String::from_utf8_lossy(&out.stdout).to_string();
                if !s.trim().is_empty() {
                    return s;
                }
            }
        }
        String::new()
    }

    fn fmt_bytes(b: u64) -> String {
        if b < 1024 {
            format!("{b} B")
        } else if b < 1024 * 1024 {
            format!("{:.1} KB", b as f64 / 1024.0)
        } else if b < 1024 * 1024 * 1024 {
            format!("{:.2} MB", b as f64 / (1024.0 * 1024.0))
        } else {
            format!("{:.2} GB", b as f64 / (1024.0 * 1024.0 * 1024.0))
        }
    }

    fn fmt_duration(d: Duration) -> String {
        let s = d.as_secs();
        format!("{:02}:{:02}:{:02}", s / 3600, (s % 3600) / 60, s % 60)
    }

    fn mode_label(m: &str) -> &'static str {
        match m {
            "turn_direct" => "TURN (DION)",
            "turn_postgres" => "TURN (Jitsi)",
            "media_video" => "Видео (Kontur.Talk)",
            "ws" => "WS",
            "ws_turbo" => "WS Турбо",
            "split_ws" => "Split WS",
            "auto" => "Авто (SFU + WS)",
            _ => "TURN (DION)",
        }
    }

    fn card_frame(p: ThemePalette) -> Frame {
        Frame::none()
            .fill(p.card)
            .stroke(Stroke::new(1.0_f32, p.border))
            .rounding(Rounding::same(16.0_f32))
            .inner_margin(Margin::same(16.0_f32))
    }

    fn accent_btn(label: &str, fill: Color32, text_col: Color32, w: f32) -> egui::Button<'_> {
        egui::Button::new(RichText::new(label).size(12.5_f32).strong().color(text_col))
            .fill(fill)
            .stroke(Stroke::NONE)
            .rounding(Rounding::same(10.0_f32))
            .min_size(Vec2::new(w, 34.0_f32))
    }

    fn draw_nav_icon(painter: &egui::Painter, tab: Tab, c: Pos2, col: Color32) {
        let s = Stroke::new(1.6_f32, col);
        match tab {
            Tab::Tunnel => {
                painter.line_segment([Pos2::new(c.x - 6.0, c.y - 3.0), Pos2::new(c.x + 6.0, c.y - 3.0)], s);
                painter.line_segment([Pos2::new(c.x + 3.0, c.y - 6.0), Pos2::new(c.x + 6.0, c.y - 3.0)], s);
                painter.line_segment([Pos2::new(c.x + 6.0, c.y + 3.0), Pos2::new(c.x - 6.0, c.y + 3.0)], s);
                painter.line_segment([Pos2::new(c.x - 3.0, c.y + 6.0), Pos2::new(c.x - 6.0, c.y + 3.0)], s);
            }
            Tab::Profiles => {
                painter.circle_stroke(Pos2::new(c.x, c.y - 3.0), 3.2_f32, s);
                let pts = vec![
                    Pos2::new(c.x - 6.0, c.y + 6.0),
                    Pos2::new(c.x - 4.0, c.y + 2.5),
                    Pos2::new(c.x + 4.0, c.y + 2.5),
                    Pos2::new(c.x + 6.0, c.y + 6.0),
                ];
                painter.add(egui::Shape::line(pts, s));
            }
            Tab::Server => {
                painter.rect_stroke(egui::Rect::from_center_size(Pos2::new(c.x, c.y - 3.5), Vec2::new(12.0, 5.0)), Rounding::same(1.5), s);
                painter.rect_stroke(egui::Rect::from_center_size(Pos2::new(c.x, c.y + 3.5), Vec2::new(12.0, 5.0)), Rounding::same(1.5), s);
            }
            Tab::Settings => {
                painter.circle_stroke(c, 5.2_f32, s);
                painter.circle_filled(c, 2.0_f32, col);
            }
            Tab::Logs => {
                painter.rect_stroke(egui::Rect::from_center_size(c, Vec2::new(11.0, 13.0)), Rounding::same(2.0), s);
                painter.line_segment([Pos2::new(c.x - 3.0, c.y - 2.5), Pos2::new(c.x + 3.0, c.y - 2.5)], s);
                painter.line_segment([Pos2::new(c.x - 3.0, c.y + 0.5), Pos2::new(c.x + 3.0, c.y + 0.5)], s);
                painter.line_segment([Pos2::new(c.x - 3.0, c.y + 3.5), Pos2::new(c.x + 1.5, c.y + 3.5)], s);
            }
        }
    }

    fn toggle_switch(ui: &mut egui::Ui, on: &mut bool, label: &str, p: ThemePalette) -> bool {
        let mut changed = false;
        ui.horizontal(|ui| {
            let desired = Vec2::new(40.0_f32, 22.0_f32);
            let (rect, resp) = ui.allocate_exact_size(desired, egui::Sense::click());
            if resp.hovered() {
                ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
            }
            if resp.clicked() {
                *on = !*on;
                changed = true;
            }
            let anim = ui.ctx().animate_bool(resp.id, *on);
            let track_col = if *on { p.accent } else { Color32::from_rgb(38, 50, 70) };
            ui.painter().rect_filled(rect, Rounding::same(11.0_f32), track_col);
            let knob_x = egui::lerp((rect.left() + 11.0_f32)..=(rect.right() - 11.0_f32), anim);
            ui.painter().circle_filled(Pos2::new(knob_x, rect.center().y), 8.0_f32, Color32::WHITE);
            ui.label(RichText::new(label).size(12.5_f32).color(p.text));
        });
        changed
    }

    fn sync_panel_from_tel(&mut self) {
        let mut changed = false;
        if let Ok(tel) = self.runner.telemetry.lock() {
            if !tel.parsed_panel_url.is_empty() && tel.parsed_panel_url != self.state.server.panel_url {
                self.state.server.panel_url = tel.parsed_panel_url.clone();
                changed = true;
            }
            if !tel.parsed_panel_user.is_empty() && tel.parsed_panel_user != self.state.server.panel_user {
                self.state.server.panel_user = tel.parsed_panel_user.clone();
                changed = true;
            }
            if !tel.parsed_panel_pass.is_empty() && tel.parsed_panel_pass != self.state.server.panel_pass {
                self.state.server.panel_pass = tel.parsed_panel_pass.clone();
                changed = true;
            }
        }
        if changed {
            save_state(&self.state);
        }
    }
}

impl eframe::App for WrtcTunPcApp {
    fn clear_color(&self, _visuals: &egui::Visuals) -> [f32; 4] {
        [0.0, 0.0, 0.0, 0.0]
    }

    fn on_exit(&mut self, _gl: Option<&eframe::glow::Context>) {
        self.runner.stop();
        save_state(&self.state);
    }

    fn update(&mut self, ctx: &egui::Context, _frame: &mut eframe::Frame) {
        let auto_heal_room = {
            let mut t = self.runner.telemetry.lock().unwrap();
            if t.auto_heal_reconnect {
                t.auto_heal_reconnect = false;
                t.healed_room_url.take()
            } else {
                None
            }
        };
        if let Some(new_room) = auto_heal_room {
            self.state.active_config.room_url = new_room;
            save_state(&self.state);
            self.runner.start_healed(&self.state.active_config);
        }

        let now = Instant::now();
        let dt = now.duration_since(self.last_frame).as_secs_f32().min(1.0_f32 / 30.0_f32);
        self.last_frame = now;
        for _ in 0..4 {
            let sdt = dt / 4.0_f32;
            self.nav_a.step(sdt);
            self.nav_b.step(sdt);
            self.mode_a.step(sdt);
            self.mode_b.step(sdt);
            self.jelly.dx.t = self.jelly.x.x;
            self.jelly.x.step(sdt);
            self.jelly.dx.step(sdt);
            self.jelly.dy.step(sdt);
            self.jelly.ds.step(sdt);
            self.jelly.ps.step(sdt);
            self.proto_select_anim.step(sdt);
            self.proto_hl_a.step(sdt);
            self.proto_hl_b.step(sdt);
            self.theme_select_anim.step(sdt);
            self.theme_hl_a.step(sdt);
            self.theme_hl_b.step(sdt);
            self.sphere_burst.step(sdt);
            self.sphere_green.step(sdt);
        }
        ctx.request_repaint_after(Duration::from_millis(16));
        if self.screenshot_path.is_some() {
            self.screenshot_frames += 1;
            if self.screenshot_frames == 25 {
                ctx.send_viewport_cmd(egui::ViewportCommand::Screenshot);
            }
            let captured = ctx.input(|i| {
                i.events.iter().find_map(|ev| {
                    if let egui::Event::Screenshot { image, .. } = ev {
                        Some(image.clone())
                    } else {
                        None
                    }
                })
            });
            if let Some(img) = captured {
                if let Some(path) = self.screenshot_path.take() {
                    let _ = image::save_buffer(
                        &path,
                        img.as_raw(),
                        img.width() as u32,
                        img.height() as u32,
                        image::ColorType::Rgba8,
                    );
                }
                ctx.send_viewport_cmd(egui::ViewportCommand::Close);
                return;
            }
        }
        self.sync_panel_from_tel();

        let picked_key = self.ssh_key_pick.lock().ok().and_then(|mut g| g.take());
        if let Some(res) = picked_key {
            match res {
                Ok(key_txt) => {
                    self.state.server.ssh_key = key_txt;
                    save_state(&self.state);
                    self.show_notice("SSH-ключ загружен из файла");
                }
                Err(err) => {
                    self.show_notice(format!("Ошибка чтения ключа: {err}"));
                }
            }
        }

        let p = palette(self.state.theme);
        let tel = self.runner.telemetry.lock().map(|g| g.clone()).unwrap_or_default();

        // Keyboard shortcuts (Esc to close popups/window, 1-5 / Left-Right for tabs, Space/Enter to toggle tunnel)
        let wants_kb = ctx.wants_keyboard_input();
        if ctx.input(|i| i.key_pressed(egui::Key::Escape)) {
            if self.proto_select_open || self.theme_select_open || self.show_import_box {
                self.proto_select_open = false;
                self.proto_select_anim.t = 0.0_f32;
                self.theme_select_open = false;
                self.theme_select_anim.t = 0.0_f32;
                self.show_import_box = false;
            } else if self.editing_profile_id.is_some() {
                self.editing_profile_id = None;
                self.editing_draft = None;
                self.edit_show_pass = false;
            } else {
                ctx.send_viewport_cmd(egui::ViewportCommand::Close);
            }
        }
        if ctx.input(|i| i.modifiers.ctrl && i.key_pressed(egui::Key::Q)) {
            ctx.send_viewport_cmd(egui::ViewportCommand::Close);
        }
        if !wants_kb {
            let tab_list = [Tab::Tunnel, Tab::Profiles, Tab::Server, Tab::Settings, Tab::Logs];
            let switch_tab = |app: &mut Self, next_idx: usize| {
                let next_tab = tab_list[next_idx];
                if app.tab != next_tab {
                    app.tab = next_tab;
                    app.tab_changed_at = Instant::now();
                    let dir = next_idx > app.nav_cur;
                    app.nav_cur = next_idx;
                    if dir {
                        app.nav_b.tune(640.0, 38.0);
                        app.nav_a.tune(150.0, 16.0);
                    } else {
                        app.nav_a.tune(640.0, 38.0);
                        app.nav_b.tune(150.0, 16.0);
                    }
                }
            };
            let key_tabs = [
                (egui::Key::Num1, 0),
                (egui::Key::Num2, 1),
                (egui::Key::Num3, 2),
                (egui::Key::Num4, 3),
                (egui::Key::Num5, 4),
            ];
            for (k, idx) in key_tabs {
                if ctx.input(|i| i.key_pressed(k)) {
                    switch_tab(self, idx);
                }
            }
            if ctx.input(|i| i.key_pressed(egui::Key::ArrowRight)) {
                let cur = tab_list.iter().position(|t| *t == self.tab).unwrap_or(0);
                switch_tab(self, (cur + 1) % tab_list.len());
            }
            if ctx.input(|i| i.key_pressed(egui::Key::ArrowLeft)) {
                let cur = tab_list.iter().position(|t| *t == self.tab).unwrap_or(0);
                switch_tab(self, (cur + tab_list.len() - 1) % tab_list.len());
            }
            if self.tab == Tab::Tunnel && ctx.input(|i| i.key_pressed(egui::Key::Space) || i.key_pressed(egui::Key::Enter)) {
                self.sphere_burst.v = 7.5_f32;
                let is_conn = matches!(tel.status, ConnStatus::Connected);
                let is_busy = matches!(tel.status, ConnStatus::Connecting);
                if is_conn || is_busy {
                    self.runner.stop();
                    self.show_notice("Туннель отключён");
                } else {
                    let cfg = &self.state.active_config;
                    if cfg.password.trim().is_empty() || ((cfg.wrtc_mode == "turn_direct" || cfg.wrtc_mode == "turn_postgres") && cfg.server_udp.trim().is_empty()) {
                        self.show_notice("Укажите IP:Порт, пароль или импортируйте конфиг во вкладке Профили");
                    } else {
                        self.runner.start_with_opts(cfg, self.state.auto_new_room_on_start, self.state.turn_flow_pin);
                    }
                }
            }
            if self.tab == Tab::Profiles && ctx.input(|i| i.modifiers.ctrl && i.key_pressed(egui::Key::V)) {
                let clip = Self::read_clipboard_text();
                if let Some((name, cfg)) = parse_config_input(&clip) {
                    let id = format!("imp_{}", self.state.profiles.len() + 1);
                    self.state.profiles.push(SavedProfile { id: id.clone(), name: name.clone(), config: cfg.clone() });
                    self.state.active_profile_id = id;
                    self.state.active_config = cfg;
                    save_state(&self.state);
                    self.show_notice(format!("Импортирован профиль: {name}"));
                } else {
                    self.show_notice("В буфере нет валидного конфига (JSON или wrtctun://)");
                }
            }
        }
        if matches!(tel.status, ConnStatus::Connected) {
            if self.connected_since.is_none() {
                self.connected_since = Some(Instant::now());
            }
        } else {
            self.connected_since = None;
        }

        if self.last_sample.elapsed() >= Duration::from_millis(750) {
            self.last_sample = Instant::now();
            self.hist_tx.pop_front();
            self.hist_tx.push_back(tel.tx_bps as f32 / 1024.0_f32);
            self.hist_rx.pop_front();
            self.hist_rx.push_back(tel.rx_bps as f32 / 1024.0_f32);
        }

        let custom_frame = self.initial_custom_frame;
        let is_max = ctx.input(|i| i.viewport().maximized.unwrap_or(false));
        if !self.win_corners_applied {
            self.win_corners_applied = true;
            #[cfg(windows)]
            apply_win_titlebar_theme(p.topbar, custom_frame);
        }

        // Paint window shell
        let screen_rect = ctx.screen_rect();
        let shell_round = if custom_frame && !is_max { Rounding::same(14.0_f32) } else { Rounding::ZERO };
        ctx.layer_painter(egui::LayerId::background()).rect(
            screen_rect,
            shell_round,
            p.bg,
            if custom_frame && !is_max { Stroke::new(1.0_f32, p.border) } else { Stroke::NONE },
        );

        // Frameless window edge/corner resize handling (only when custom_window_frame is enabled)
        if custom_frame && !is_max {
            if let Some(pos) = ctx.input(|i| i.pointer.hover_pos()) {
                let m = 6.0_f32;
                let left = (pos.x - screen_rect.left()).abs() <= m;
                let right = (screen_rect.right() - pos.x).abs() <= m;
                let top = (pos.y - screen_rect.top()).abs() <= m;
                let bottom = (screen_rect.bottom() - pos.y).abs() <= m;
                let resize_dir = match (left, right, top, bottom) {
                    (true, _, true, _) => Some(egui::ResizeDirection::NorthWest),
                    (_, true, true, _) => Some(egui::ResizeDirection::NorthEast),
                    (true, _, _, true) => Some(egui::ResizeDirection::SouthWest),
                    (_, true, _, true) => Some(egui::ResizeDirection::SouthEast),
                    (true, _, _, _) => Some(egui::ResizeDirection::West),
                    (_, true, _, _) => Some(egui::ResizeDirection::East),
                    (_, _, true, _) => Some(egui::ResizeDirection::North),
                    (_, _, _, true) => Some(egui::ResizeDirection::South),
                    _ => None,
                };
                if let Some(dir) = resize_dir {
                    let cur = match dir {
                        egui::ResizeDirection::North | egui::ResizeDirection::South => egui::CursorIcon::ResizeVertical,
                        egui::ResizeDirection::East | egui::ResizeDirection::West => egui::CursorIcon::ResizeHorizontal,
                        egui::ResizeDirection::NorthWest | egui::ResizeDirection::SouthEast => egui::CursorIcon::ResizeNwSe,
                        egui::ResizeDirection::NorthEast | egui::ResizeDirection::SouthWest => egui::CursorIcon::ResizeNeSw,
                    };
                    ctx.set_cursor_icon(cur);
                    if ctx.input(|i| i.pointer.primary_pressed()) {
                        ctx.send_viewport_cmd(egui::ViewportCommand::BeginResize(dir));
                    }
                }
            }
        }

        // Top Header Bar
        let top_round = if custom_frame && !is_max {
            Rounding { nw: 14.0_f32, ne: 14.0_f32, sw: 0.0_f32, se: 0.0_f32 }
        } else {
            Rounding::ZERO
        };
        let mut theme_trigger_pos = Pos2::new(screen_rect.right() - if custom_frame { 420.0_f32 } else { 240.0_f32 }, 54.0_f32);
        egui::TopBottomPanel::top("top_bar")
            .frame(
                Frame::none()
                    .fill(p.topbar)
                    .rounding(top_round)
                    .stroke(Stroke::new(1.0_f32, p.border))
                    .inner_margin(Margin::symmetric(16.0_f32, 10.0_f32)),
            )
            .show(ctx, |ui| {
                if custom_frame {
                    let drag_resp = ui.interact(ui.max_rect(), ui.id().with("win_drag"), egui::Sense::drag());
                    if drag_resp.drag_started() {
                        ctx.send_viewport_cmd(egui::ViewportCommand::StartDrag);
                    }
                }
                ui.horizontal(|ui| {
                    if let Some(tex) = &self.app_icon_tex {
                        let (r, _) = ui.allocate_exact_size(Vec2::splat(34.0_f32), egui::Sense::hover());
                        ui.painter().image(
                            tex.id(),
                            r,
                            egui::Rect::from_min_max(Pos2::ZERO, Pos2::new(1.0_f32, 1.0_f32)),
                            Color32::WHITE,
                        );
                    }
                    ui.vertical(|ui| {
                        ui.spacing_mut().item_spacing.y = 0.0_f32;
                        ui.label(RichText::new("WrtcTun PC").size(15.5_f32).strong().color(p.text));
                        ui.label(RichText::new(concat!("Rust UI • Go Core v", env!("CARGO_PKG_VERSION"))).size(10.5_f32).color(p.muted));
                    });

                    ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                        if custom_frame {
                            // Custom Close / Maximize / Minimize buttons
                            let (c_r, c_resp) = ui.allocate_exact_size(Vec2::splat(28.0_f32), egui::Sense::click());
                            let c_bg = if c_resp.hovered() { ROSE } else { p.inner };
                            ui.painter().rect_filled(c_r, Rounding::same(8.0_f32), c_bg);
                            let cc = c_r.center();
                            let c_col = if c_resp.hovered() { Color32::WHITE } else { p.muted };
                            ui.painter().line_segment([Pos2::new(cc.x - 4.0, cc.y - 4.0), Pos2::new(cc.x + 4.0, cc.y + 4.0)], Stroke::new(1.5_f32, c_col));
                            ui.painter().line_segment([Pos2::new(cc.x + 4.0, cc.y - 4.0), Pos2::new(cc.x - 4.0, cc.y + 4.0)], Stroke::new(1.5_f32, c_col));
                            if c_resp.hovered() { ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand); }
                            if c_resp.clicked() { ctx.send_viewport_cmd(egui::ViewportCommand::Close); }

                            let (m_r, m_resp) = ui.allocate_exact_size(Vec2::splat(28.0_f32), egui::Sense::click());
                            ui.painter().rect_filled(m_r, Rounding::same(8.0_f32), if m_resp.hovered() { p.card } else { p.inner });
                            ui.painter().rect_stroke(egui::Rect::from_center_size(m_r.center(), Vec2::splat(9.0_f32)), Rounding::same(1.5_f32), Stroke::new(1.4_f32, if m_resp.hovered() { p.text } else { p.muted }));
                            if m_resp.hovered() { ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand); }
                            if m_resp.clicked() { ctx.send_viewport_cmd(egui::ViewportCommand::Maximized(!is_max)); }

                            let (n_r, n_resp) = ui.allocate_exact_size(Vec2::splat(28.0_f32), egui::Sense::click());
                            ui.painter().rect_filled(n_r, Rounding::same(8.0_f32), if n_resp.hovered() { p.card } else { p.inner });
                            let nc = n_r.center();
                            ui.painter().line_segment([Pos2::new(nc.x - 4.5, nc.y + 2.0), Pos2::new(nc.x + 4.5, nc.y + 2.0)], Stroke::new(1.6_f32, if n_resp.hovered() { p.text } else { p.muted }));
                            if n_resp.hovered() { ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand); }
                            if n_resp.clicked() { ctx.send_viewport_cmd(egui::ViewportCommand::Minimized(true)); }

                            ui.add_space(6.0_f32);
                        }

                        let (st_txt, st_col) = match &tel.status {
                            ConnStatus::Connected => ("Подключено", p.ok),
                            ConnStatus::Connecting => ("Подключение...", AMBER),
                            ConnStatus::Error(_) => ("Ошибка", ROSE),
                            ConnStatus::Disconnected => ("Отключено", p.muted),
                        };
                        Frame::none()
                            .fill(p.inner)
                            .stroke(Stroke::new(1.0_f32, st_col.linear_multiply(0.55_f32)))
                            .rounding(Rounding::same(99.0_f32))
                            .inner_margin(Margin::symmetric(12.0_f32, 5.0_f32))
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    let (rect, _) = ui.allocate_exact_size(Vec2::splat(8.0_f32), egui::Sense::hover());
                                    ui.painter().circle_filled(rect.center(), 4.0_f32, st_col);
                                    ui.label(RichText::new(st_txt).size(12.0_f32).strong().color(st_col));
                                });
                            });

                        let mode_pill = if self.state.active_config.desktop_mode == DesktopMode::Proxy { "PROXY" } else { "TUN" };
                        Frame::none()
                            .fill(p.accent.linear_multiply(0.14_f32))
                            .stroke(Stroke::new(1.0_f32, p.border))
                            .rounding(Rounding::same(99.0_f32))
                            .inner_margin(Margin::symmetric(10.0_f32, 5.0_f32))
                            .show(ui, |ui| {
                                ui.label(RichText::new(mode_pill).size(11.0_f32).strong().color(p.accent_bright));
                            });

                        // Morph Select trigger for Theme
                        let (t_rect, t_resp) = ui.allocate_exact_size(Vec2::new(164.0_f32, 30.0_f32), egui::Sense::click());
                        theme_trigger_pos = Pos2::new(t_rect.left() - 6.0_f32, t_rect.bottom() + 8.0_f32);
                        if t_resp.hovered() {
                            ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                        }
                        if t_resp.clicked() {
                            self.theme_select_open = !self.theme_select_open;
                            self.theme_select_anim.t = if self.theme_select_open { 1.0_f32 } else { 0.0_f32 };
                        }
                        ui.painter().rect(t_rect, Rounding::same(99.0_f32), p.inner, Stroke::new(1.0_f32, p.border));
                        ui.painter().circle_filled(Pos2::new(t_rect.left() + 14.0_f32, t_rect.center().y), 4.5_f32, p.accent_bright);
                        ui.painter().text(
                            Pos2::new(t_rect.left() + 26.0_f32, t_rect.center().y),
                            egui::Align2::LEFT_CENTER,
                            p.name,
                            FontId::proportional(11.5_f32),
                            p.text,
                        );
                        let chev = if self.theme_select_open { "^" } else { "v" };
                        ui.painter().text(
                            Pos2::new(t_rect.right() - 14.0_f32, t_rect.center().y),
                            egui::Align2::CENTER_CENTER,
                            chev,
                            FontId::proportional(10.5_f32),
                            p.muted,
                        );
                    });
                });
            });

        // Morph Select Dropdown Popup for Theme
        if self.theme_select_anim.x > 0.04_f32 {
            let a = self.theme_select_anim.x.clamp(0.0_f32, 1.0_f32);
            egui::Area::new(egui::Id::new("theme_morph_select"))
                .order(egui::Order::Foreground)
                .fixed_pos(theme_trigger_pos)
                .show(ctx, |ui| {
                    let menu_h = 152.0_f32 * a;
                    let (m_rect, _) = ui.allocate_exact_size(Vec2::new(190.0_f32, menu_h), egui::Sense::hover());
                    ui.painter().rect(
                        m_rect,
                        Rounding::same(16.0_f32),
                        p.card.linear_multiply(0.98_f32),
                        Stroke::new(1.0_f32, p.border),
                    );
                    if a > 0.65_f32 {
                        let themes = [
                            AppTheme::CyberObsidian,
                            AppTheme::NordicSlate,
                            AppTheme::EmeraldMatrix,
                            AppTheme::RoyalAmethyst,
                        ];
                        let row_h = 34.0_f32;
                        let mut cur_hover = themes.iter().position(|t| *t == self.state.theme).unwrap_or(0);
                        let mut row_rects = Vec::with_capacity(4);
                        for (i, th) in themes.iter().enumerate() {
                            let rr = egui::Rect::from_min_size(
                                Pos2::new(m_rect.left() + 6.0_f32, m_rect.top() + 8.0_f32 + i as f32 * row_h),
                                Vec2::new(m_rect.width() - 12.0_f32, row_h - 2.0_f32),
                            );
                            row_rects.push(rr);
                            let resp = ui.interact(rr, ui.id().with(("th_row", i)), egui::Sense::click());
                            if resp.hovered() {
                                ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                                cur_hover = i;
                            }
                            if resp.clicked() {
                                self.set_theme(ctx, *th);
                                self.theme_select_open = false;
                                self.theme_select_anim.t = 0.0_f32;
                            }
                        }
                        let tr = row_rects[cur_hover];
                        if cur_hover != self.theme_hl_cur {
                            let dir = cur_hover > self.theme_hl_cur;
                            self.theme_hl_cur = cur_hover;
                            if dir {
                                self.theme_hl_b.tune(620.0, 34.0);
                                self.theme_hl_a.tune(200.0, 20.0);
                            } else {
                                self.theme_hl_a.tune(620.0, 34.0);
                                self.theme_hl_b.tune(200.0, 20.0);
                            }
                        }
                        self.theme_hl_a.t = tr.top();
                        self.theme_hl_b.t = tr.bottom();
                        let hl = egui::Rect::from_min_max(
                            Pos2::new(tr.left(), self.theme_hl_a.x.min(self.theme_hl_b.x)),
                            Pos2::new(tr.right(), self.theme_hl_a.x.max(self.theme_hl_b.x)),
                        );
                        ui.painter().rect_filled(hl, Rounding::same(10.0_f32), p.accent.linear_multiply(0.18_f32));
                        for (i, th) in themes.iter().enumerate() {
                            let tp = palette(*th);
                            let rr = row_rects[i];
                            ui.painter().circle_filled(Pos2::new(rr.left() + 14.0_f32, rr.center().y), 4.5_f32, tp.accent_bright);
                            ui.painter().text(
                                Pos2::new(rr.left() + 28.0_f32, rr.center().y),
                                egui::Align2::LEFT_CENTER,
                                tp.name,
                                FontId::proportional(12.5_f32),
                                p.text,
                            );
                            if self.state.theme == *th {
                                let ck = Pos2::new(rr.right() - 16.0_f32, rr.center().y);
                                ui.painter().line_segment([Pos2::new(ck.x - 4.0, ck.y), Pos2::new(ck.x - 1.0, ck.y + 3.0)], Stroke::new(1.8_f32, p.ok));
                                ui.painter().line_segment([Pos2::new(ck.x - 1.0, ck.y + 3.0), Pos2::new(ck.x + 4.5, ck.y - 3.5)], Stroke::new(1.8_f32, p.ok));
                            }
                        }
                    }
                });
        }

        if self.state.nav_layout == NavLayout::LeftSidebar {
            egui::SidePanel::left("sidebar")
                .exact_width(176.0_f32)
                .resizable(false)
                .frame(
                    Frame::none()
                        .fill(p.sidebar)
                        .stroke(Stroke::new(1.0_f32, p.border))
                        .rounding(Rounding::ZERO)
                        .inner_margin(Margin::symmetric(12.0_f32, 16.0_f32)),
                )
                .show(ctx, |ui| {
                    let items = [
                        (Tab::Tunnel, "Туннель"),
                        (Tab::Profiles, "Профили"),
                        (Tab::Server, "Сервер"),
                        (Tab::Settings, "Настройки"),
                        (Tab::Logs, "Логи"),
                    ];
                    let active_idx = items.iter().position(|(t, _)| *t == self.tab).unwrap_or(0);
                    let mut row_rects = Vec::with_capacity(items.len());
                    for (i, (t, _)) in items.iter().enumerate() {
                        let (row_rect, resp) = ui.allocate_exact_size(Vec2::new(ui.available_width(), 40.0_f32), egui::Sense::click());
                        row_rects.push(row_rect);
                        if resp.hovered() {
                            ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                            if self.tab != *t {
                                ui.painter().rect_filled(row_rect, Rounding::same(11.0_f32), p.card.linear_multiply(0.65_f32));
                            }
                        }
                        if resp.clicked() && self.tab != *t {
                            self.tab = *t;
                            self.tab_changed_at = Instant::now();
                            let dir = i > self.nav_cur;
                            self.nav_cur = i;
                            if dir {
                                self.nav_b.tune(620.0, 40.0);
                                self.nav_a.tune(170.0, 19.0);
                            } else {
                                self.nav_a.tune(620.0, 40.0);
                                self.nav_b.tune(170.0, 19.0);
                            }
                        }
                        ui.add_space(3.0_f32);
                    }
                    if let Some(target_r) = row_rects.get(active_idx) {
                        self.nav_a.t = target_r.top();
                        self.nav_b.t = target_r.bottom();
                        if !self.nav_init {
                            self.nav_a.x = self.nav_a.t;
                            self.nav_b.x = self.nav_b.t;
                            self.nav_cur = active_idx;
                            self.nav_init = true;
                        }
                        let pill_rect = egui::Rect::from_min_max(
                            Pos2::new(target_r.left(), self.nav_a.x.min(self.nav_b.x)),
                            Pos2::new(target_r.right(), self.nav_a.x.max(self.nav_b.x)),
                        );
                        ui.painter().rect(
                            pill_rect,
                            Rounding::same(11.0_f32),
                            p.accent.linear_multiply(0.20_f32),
                            Stroke::new(1.0_f32, p.accent.linear_multiply(0.75_f32)),
                        );
                        let bar = egui::Rect::from_min_size(
                            Pos2::new(pill_rect.left() + 6.0_f32, pill_rect.top() + 9.0_f32),
                            Vec2::new(3.0_f32, (pill_rect.height() - 18.0_f32).max(4.0_f32)),
                        );
                        ui.painter().rect_filled(bar, Rounding::same(1.5_f32), p.accent_bright);
                    }
                    for (i, (t, lbl)) in items.iter().enumerate() {
                        let row_rect = row_rects[i];
                        let active = self.tab == *t;
                        let icon_col = if active { p.accent_bright } else { p.muted };
                        Self::draw_nav_icon(ui.painter(), *t, Pos2::new(row_rect.left() + 24.0_f32, row_rect.center().y), icon_col);
                        ui.painter().text(
                            Pos2::new(row_rect.left() + 40.0_f32, row_rect.center().y),
                            egui::Align2::LEFT_CENTER,
                            *lbl,
                            FontId::proportional(13.5_f32),
                            if active { Color32::WHITE } else { p.muted },
                        );
                    }
                    ui.with_layout(Layout::bottom_up(Align::LEFT), |ui| {
                        let upd_snap = self.update_state.lock().map(|g| g.clone()).unwrap_or_default();
                        let has_upd = upd_snap.pending.is_some();
                        let dot_col = if has_upd {
                            p.accent_bright
                        } else if matches!(tel.status, ConnStatus::Connected) {
                            p.ok
                        } else {
                            p.accent
                        };
                        let lbl_text = if upd_snap.checking {
                            "Проверка обновлений...".to_string()
                        } else if let Some(ref info) = upd_snap.pending {
                            format!("Доступно v{}", info.version)
                        } else {
                            format!("v{} • Стабильно", env!("CARGO_PKG_VERSION"))
                        };
                        let resp = ui.horizontal(|ui| {
                            let (r, _) = ui.allocate_exact_size(Vec2::splat(8.0_f32), egui::Sense::hover());
                            ui.painter().circle_filled(r.center(), 3.5_f32, dot_col);
                            ui.add(
                                egui::Label::new(
                                    RichText::new(lbl_text)
                                        .size(11.0_f32)
                                        .color(if has_upd { p.accent_bright } else { p.muted }),
                                )
                                .sense(egui::Sense::click()),
                            )
                        }).inner;
                        if resp.hovered() {
                            ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                        }
                        if resp.clicked() {
                            if has_upd {
                                if let Ok(mut st) = self.update_state.lock() {
                                    st.show_modal = true;
                                }
                            } else {
                                updater::check_for_update_async(Arc::clone(&self.update_state), true);
                            }
                        }
                    });
                });
        }

        // Bottom Dock placed in TopBottomPanel BEFORE CentralPanel so it NEVER covers bottom inputs on smaller screens
        if self.state.nav_layout == NavLayout::BottomDock {
            egui::TopBottomPanel::bottom("bottom_dock_bar")
                .show_separator_line(false)
                .frame(Frame::none().fill(Color32::TRANSPARENT).inner_margin(Margin::symmetric(12.0_f32, 8.0_f32)))
                .show(ctx, |ui| {
                    ui.vertical_centered(|ui| {
                        let items = [
                            (Tab::Tunnel, "Туннель"),
                            (Tab::Profiles, "Профили"),
                            (Tab::Server, "Сервер"),
                            (Tab::Settings, "Настройки"),
                            (Tab::Logs, "Логи"),
                        ];
                        let dock_w = (ui.available_width() - 8.0_f32).clamp(340.0_f32, 520.0_f32);
                        let dock_h = 60.0_f32;
                        let (dock_rect, _) = ui.allocate_exact_size(Vec2::new(dock_w, dock_h), egui::Sense::hover());
                        ui.painter().rect(
                            dock_rect,
                            Rounding::same(30.0_f32),
                            Color32::from_rgba_unmultiplied(p.card.r(), p.card.g(), p.card.b(), 215),
                            Stroke::new(1.2_f32, p.border.linear_multiply(0.9_f32)),
                        );

                        let pad = 6.0_f32;
                        let cell_w = (dock_w - pad * 2.0_f32) / items.len() as f32;
                        let active_idx = items.iter().position(|(t, _)| *t == self.tab).unwrap_or(0);
                        let mut cell_rects = Vec::with_capacity(items.len());
                        for (i, (t, _)) in items.iter().enumerate() {
                            let cr = egui::Rect::from_min_size(
                                Pos2::new(dock_rect.left() + pad + i as f32 * cell_w, dock_rect.top() + pad),
                                Vec2::new(cell_w, dock_h - pad * 2.0_f32),
                            );
                            cell_rects.push(cr);
                            let resp = ui.interact(cr, ui.id().with(("dock_item", i)), egui::Sense::click());
                            if resp.hovered() {
                                ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                            }
                            if resp.clicked() && self.tab != *t {
                                self.tab = *t;
                                self.tab_changed_at = Instant::now();
                                let dir = i > self.nav_cur;
                                self.nav_cur = i;
                                if dir {
                                    self.nav_b.tune(640.0, 38.0);
                                    self.nav_a.tune(150.0, 16.0);
                                } else {
                                    self.nav_a.tune(640.0, 38.0);
                                    self.nav_b.tune(150.0, 16.0);
                                }
                            }
                        }

                        let tr = cell_rects[active_idx];
                        self.nav_a.t = tr.left();
                        self.nav_b.t = tr.right();
                        if !self.nav_init {
                            self.nav_a.x = self.nav_a.t;
                            self.nav_b.x = self.nav_b.t;
                            self.nav_cur = active_idx;
                            self.nav_init = true;
                        }
                        let pill_r = egui::Rect::from_min_max(
                            Pos2::new(self.nav_a.x.min(self.nav_b.x), tr.top()),
                            Pos2::new(self.nav_a.x.max(self.nav_b.x), tr.bottom()),
                        );
                        ui.painter().rect(
                            pill_r,
                            Rounding::same(24.0_f32),
                            Color32::from_rgba_unmultiplied(p.ok.r(), p.ok.g(), p.ok.b(), 28),
                            Stroke::new(1.0_f32, Color32::from_rgba_unmultiplied(p.ok.r(), p.ok.g(), p.ok.b(), 75)),
                        );

                        for (i, (t, lbl)) in items.iter().enumerate() {
                            let cr = cell_rects[i];
                            let active = self.tab == *t;
                            let col = if active { p.ok } else { p.muted };
                            Self::draw_nav_icon(ui.painter(), *t, Pos2::new(cr.center().x, cr.top() + 15.0_f32), col);
                            ui.painter().text(
                                Pos2::new(cr.center().x, cr.bottom() - 11.0_f32),
                                egui::Align2::CENTER_CENTER,
                                *lbl,
                                FontId::proportional(11.0_f32),
                                col,
                            );
                        }
                    });
                });
        }

        // Main Content with smooth tab transition slide-in
        let trans_t = (self.tab_changed_at.elapsed().as_secs_f32() / 0.22_f32).clamp(0.0_f32, 1.0_f32);
        let ease = 1.0_f32 - (1.0_f32 - trans_t).powi(3);
        let slide_top = (1.0_f32 - ease) * 14.0_f32;
        egui::CentralPanel::default()
            .frame(Frame::none().fill(Color32::TRANSPARENT).inner_margin(Margin::symmetric(18.0_f32, 10.0_f32)))
            .show(ctx, |ui| {
                if trans_t < 1.0_f32 {
                    ctx.request_repaint();
                }
                egui::ScrollArea::vertical().auto_shrink([false, false]).show(ui, |ui| {
                    ui.add_space(slide_top);
                    match self.tab {
                        Tab::Tunnel => self.ui_tunnel(ui, p, &tel),
                        Tab::Profiles => self.ui_profiles(ui, p),
                        Tab::Server => self.ui_server(ui, p, &tel),
                        Tab::Settings => self.ui_settings(ctx, ui, p),
                        Tab::Logs => self.ui_logs(ui, p, &tel),
                    }
                    ui.add_space(10.0_f32);
                });
            });

        // White animated bottom notice (matching Android AppNoticeOverlay)
        if let Some((msg, ts)) = &self.notice {
            let elapsed = ts.elapsed().as_secs_f32();
            if elapsed > 2.6_f32 {
                self.notice = None;
            } else {
                let alpha = if elapsed < 0.18_f32 {
                    elapsed / 0.18_f32
                } else if elapsed > 2.3_f32 {
                    ((2.6_f32 - elapsed) / 0.3_f32).clamp(0.0_f32, 1.0_f32)
                } else {
                    1.0_f32
                };
                let y_off = (1.0_f32 - alpha) * 18.0_f32;
                egui::Area::new(egui::Id::new("app_notice_overlay"))
                    .anchor(egui::Align2::RIGHT_BOTTOM, Vec2::new(-16.0_f32, -16.0_f32 + y_off))
                    .show(ctx, |ui| {
                        let a = (alpha * 246.0_f32) as u8;
                        Frame::none()
                            .fill(Color32::from_rgba_unmultiplied(248, 250, 252, a))
                            .stroke(Stroke::new(1.0_f32, Color32::from_rgba_unmultiplied(226, 232, 240, a)))
                            .rounding(Rounding::same(18.0_f32))
                            .inner_margin(Margin::symmetric(14.0_f32, 10.0_f32))
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    Frame::none()
                                        .fill(Color32::from_rgba_unmultiplied(15, 23, 42, (alpha * 24.0_f32) as u8))
                                        .rounding(Rounding::same(99.0_f32))
                                        .inner_margin(Margin::symmetric(8.0_f32, 2.0_f32))
                                        .show(ui, |ui| {
                                            ui.label(RichText::new("!").strong().size(13.0_f32).color(Color32::from_rgb(15, 23, 42)));
                                        });
                                    ui.label(RichText::new(msg).strong().size(13.0_f32).color(Color32::from_rgb(15, 23, 42)));
                                });
                            });
                    });
            }
        }

        // Auto-update notice & modal dialog
        let mut upd_notice_msg: Option<String> = None;
        let upd_snap = self.update_state.lock().map(|mut st| {
            if st.notice_up_to_date {
                st.notice_up_to_date = false;
                upd_notice_msg = Some(st.status.clone());
            }
            st.clone()
        }).unwrap_or_default();
        if let Some(nmsg) = upd_notice_msg {
            self.show_notice(nmsg);
        }

        if upd_snap.show_modal {
            if let Some(ref info) = upd_snap.pending {
                egui::Area::new(egui::Id::new("pc_update_modal_backdrop"))
                    .fixed_pos(Pos2::ZERO)
                    .show(ctx, |ui| {
                        let sr = ctx.screen_rect();
                        ui.painter().rect_filled(sr, Rounding::ZERO, Color32::from_rgba_unmultiplied(4, 8, 16, 175));
                    });
                egui::Window::new("pc_update_modal")
                    .title_bar(false)
                    .resizable(false)
                    .collapsible(false)
                    .anchor(egui::Align2::CENTER_CENTER, Vec2::ZERO)
                    .fixed_size(Vec2::new(430.0_f32, 260.0_f32))
                    .frame(
                        Frame::none()
                            .fill(p.card)
                            .stroke(Stroke::new(1.2_f32, p.accent))
                            .rounding(Rounding::same(16.0_f32))
                            .inner_margin(Margin::same(18.0_f32)),
                    )
                    .show(ctx, |ui| {
                        ui.label(RichText::new(format!("Доступно обновление v{}", info.version)).size(17.0_f32).strong().color(p.text));
                        ui.label(RichText::new(format!("Текущая версия: v{}", env!("CARGO_PKG_VERSION"))).size(12.0_f32).color(p.muted));
                        ui.add_space(6.0_f32);
                        Frame::none()
                            .fill(p.inner)
                            .stroke(Stroke::new(1.0_f32, p.border))
                            .rounding(Rounding::same(10.0_f32))
                            .inner_margin(Margin::same(10.0_f32))
                            .show(ui, |ui| {
                                egui::ScrollArea::vertical().max_height(130.0_f32).show(ui, |ui| {
                                    ui.set_min_width(ui.available_width());
                                    let txt = if info.notes.is_empty() { "Исправления и улучшения стабильности." } else { info.notes.as_str() };
                                    ui.label(RichText::new(txt).size(12.0_f32).color(p.text));
                                });
                            });
                        ui.add_space(8.0_f32);
                        if upd_snap.downloading || !upd_snap.status.is_empty() {
                            ui.label(RichText::new(&upd_snap.status).size(12.0_f32).color(p.accent_bright));
                            ui.add_space(4.0_f32);
                        }
                        ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                            if !upd_snap.downloading {
                                if ui.add(Self::accent_btn("Обновить сейчас", p.accent, Color32::from_rgb(5, 16, 24), 145.0_f32)).clicked() {
                                    self.runner.stop();
                                    updater::download_and_install_async(info.clone(), Arc::clone(&self.update_state));
                                }
                                if ui.add(Self::accent_btn("Позже", p.inner, p.text, 85.0_f32)).clicked() {
                                    if let Ok(mut st) = self.update_state.lock() {
                                        st.show_modal = false;
                                    }
                                }
                            } else {
                                ui.add_enabled(false, Self::accent_btn("Загрузка...", p.inner, p.muted, 130.0_f32));
                            }
                        });
                    });
            }
        } else if !self.upd_banner_dismissed {
            if let Some(ref info) = upd_snap.pending {
                egui::Area::new(egui::Id::new("pc_update_banner"))
                    .anchor(egui::Align2::RIGHT_TOP, Vec2::new(-18.0_f32, 54.0_f32))
                    .show(ctx, |ui| {
                        Frame::none()
                            .fill(p.card)
                            .stroke(Stroke::new(1.2_f32, p.accent))
                            .rounding(Rounding::same(14.0_f32))
                            .inner_margin(Margin::symmetric(14.0_f32, 10.0_f32))
                            .show(ui, |ui| {
                                ui.horizontal(|ui| {
                                    ui.label(RichText::new(format!("Доступна новая версия v{}", info.version)).size(12.5_f32).strong().color(p.text));
                                    ui.add_space(6.0_f32);
                                    if ui.add(Self::accent_btn("Обновить", p.accent, Color32::from_rgb(5, 16, 24), 96.0_f32)).clicked() {
                                        self.runner.stop();
                                        updater::download_and_install_async(info.clone(), Arc::clone(&self.update_state));
                                    }
                                    if ui.small_button("×").clicked() {
                                        self.upd_banner_dismissed = true;
                                    }
                                });
                            });
                    });
            }
        }
    }
}

impl WrtcTunPcApp {
    fn draw_wave_chart(&self, ui: &mut egui::Ui, p: ThemePalette) {
        let desired = Vec2::new(ui.available_width(), 72.0_f32);
        let (rect, _) = ui.allocate_exact_size(desired, egui::Sense::hover());
        let painter = ui.painter();
        painter.rect(rect, Rounding::same(12.0_f32), p.inner, Stroke::new(1.0_f32, p.border));

        let inner = rect.shrink2(Vec2::new(8.0_f32, 8.0_f32));
        let chart_painter = painter.with_clip_rect(inner);
        for f in [0.25_f32, 0.5_f32, 0.75_f32] {
            let y = inner.top() + inner.height() * f;
            chart_painter.line_segment([Pos2::new(inner.left(), y), Pos2::new(inner.right(), y)], Stroke::new(1.0_f32, p.border.linear_multiply(0.45_f32)));
        }

        let max_v = self
            .hist_tx
            .iter()
            .chain(self.hist_rx.iter())
            .copied()
            .fold(12.0_f32, f32::max);

        let draw_series = |vals: &VecDeque<f32>, stroke_col: Color32, fill_col: Color32| {
            let n = vals.len().max(2);
            let pts: Vec<Pos2> = vals
                .iter()
                .enumerate()
                .map(|(i, v)| {
                    let x = inner.left() + (i as f32 / (n - 1) as f32) * inner.width();
                    let y = inner.bottom() - (v / max_v).clamp(0.0_f32, 1.0_f32) * inner.height();
                    Pos2::new(x, y)
                })
                .collect();
            for w in pts.windows(2) {
                let quad = vec![
                    w[0],
                    w[1],
                    Pos2::new(w[1].x, inner.bottom()),
                    Pos2::new(w[0].x, inner.bottom()),
                ];
                chart_painter.add(egui::Shape::convex_polygon(quad, fill_col, Stroke::NONE));
            }
            chart_painter.add(egui::Shape::line(pts, Stroke::new(2.0_f32, stroke_col)));
        };

        draw_series(&self.hist_tx, p.accent_bright, p.accent.linear_multiply(0.16_f32));
        draw_series(&self.hist_rx, p.ok, p.ok.linear_multiply(0.20_f32));
    }

    fn ui_tunnel(&mut self, ui: &mut egui::Ui, p: ThemePalette, tel: &core_runner::CoreTelemetry) {
        let is_conn = matches!(tel.status, ConnStatus::Connected);
        let is_busy = matches!(tel.status, ConnStatus::Connecting);

        ui.label(RichText::new("Туннель").size(22.0_f32).strong().color(p.text));
        ui.add_space(2.0_f32);

        // Mode Switcher Card
        Self::card_frame(p).show(ui, |ui| {
            ui.horizontal(|ui| {
                ui.label(RichText::new("РЕЖИМ ПОДКЛЮЧЕНИЯ").size(11.0_f32).strong().color(p.accent_bright));
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    if self.state.active_config.desktop_mode == DesktopMode::Proxy {
                        if ui.small_button(format!("HTTP {}", self.state.active_config.http_addr)).clicked() {
                            let a = self.state.active_config.http_addr.clone();
                            self.copy_to_clipboard(&a, "HTTP прокси адрес скопирован");
                        }
                        if ui.small_button(format!("SOCKS5 {}", self.state.active_config.socks_addr)).clicked() {
                            let a = self.state.active_config.socks_addr.clone();
                            self.copy_to_clipboard(&a, "SOCKS5 адрес скопирован");
                        }
                    }
                });
            });

            Frame::none()
                .fill(p.inner)
                .stroke(Stroke::new(1.0_f32, p.border))
                .rounding(Rounding::same(13.0_f32))
                .inner_margin(Margin::same(4.0_f32))
                .show(ui, |ui| {
                    let full_w = ui.available_width();
                    let half_w = (full_w - 4.0_f32) * 0.5_f32;
                    let (bar_rect, _) = ui.allocate_exact_size(Vec2::new(full_w, 36.0_f32), egui::Sense::hover());
                    let r0 = egui::Rect::from_min_size(bar_rect.min, Vec2::new(half_w, 36.0_f32));
                    let r1 = egui::Rect::from_min_size(Pos2::new(bar_rect.min.x + half_w + 4.0_f32, bar_rect.min.y), Vec2::new(half_w, 36.0_f32));
                    let resp0 = ui.interact(r0, ui.id().with("mode_p"), egui::Sense::click());
                    let resp1 = ui.interact(r1, ui.id().with("mode_t"), egui::Sense::click());
                    if (resp0.hovered() || resp1.hovered()) && !is_conn && !is_busy {
                        ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                    }
                    if resp0.clicked() && !is_conn && !is_busy && self.state.active_config.desktop_mode != DesktopMode::Proxy {
                        self.state.active_config.desktop_mode = DesktopMode::Proxy;
                        save_state(&self.state);
                    }
                    if resp1.clicked() && !is_conn && !is_busy && self.state.active_config.desktop_mode != DesktopMode::Tun {
                        self.state.active_config.desktop_mode = DesktopMode::Tun;
                        save_state(&self.state);
                    }
                    let idx = if self.state.active_config.desktop_mode == DesktopMode::Proxy { 0 } else { 1 };
                    let target = if idx == 0 { r0 } else { r1 };
                    if !self.mode_init {
                        self.mode_a.x = target.left();
                        self.mode_b.x = target.right();
                        self.mode_a.t = target.left();
                        self.mode_b.t = target.right();
                        self.mode_cur = idx;
                        self.mode_init = true;
                    } else if idx != self.mode_cur {
                        let dir = idx > self.mode_cur;
                        self.mode_cur = idx;
                        self.mode_a.t = target.left();
                        self.mode_b.t = target.right();
                        if dir {
                            self.mode_b.tune(620.0, 40.0);
                            self.mode_a.tune(170.0, 19.0);
                        } else {
                            self.mode_a.tune(620.0, 40.0);
                            self.mode_b.tune(170.0, 19.0);
                        }
                    } else {
                        self.mode_a.t = target.left();
                        self.mode_b.t = target.right();
                    }
                    let pill_col = if idx == 0 { p.accent } else { p.ok };
                    let pill_r = egui::Rect::from_min_max(
                        Pos2::new(self.mode_a.x.min(self.mode_b.x), bar_rect.top()),
                        Pos2::new(self.mode_a.x.max(self.mode_b.x), bar_rect.bottom()),
                    );
                    ui.painter().rect_filled(pill_r, Rounding::same(10.0_f32), pill_col);
                    ui.painter().text(
                        r0.center(),
                        egui::Align2::CENTER_CENTER,
                        "Прокси режим (SOCKS5 / HTTP)",
                        FontId::proportional(12.5_f32),
                        if idx == 0 { Color32::from_rgb(5, 16, 24) } else { p.muted },
                    );
                    ui.painter().text(
                        r1.center(),
                        egui::Align2::CENTER_CENTER,
                        "TUN режим (Весь трафик)",
                        FontId::proportional(12.5_f32),
                        if idx == 1 { Color32::from_rgb(5, 16, 24) } else { p.muted },
                    );
                });

            if self.state.active_config.desktop_mode == DesktopMode::Proxy {
                if Self::toggle_switch(ui, &mut self.state.active_config.system_proxy, "Автоматически включать системный прокси Windows (без прав администратора)", p) {
                    save_state(&self.state);
                }
            } else {
                ui.label(
                    RichText::new("Для работы TUN (Wintun) запустите wrtctun-pc.exe от имени администратора.")
                        .size(11.5_f32)
                        .color(p.muted),
                );
            }
        });

        ui.add_space(2.0_f32);

        // Hero Power Card + Wave Chart + 4 Telemetry Cards
        Self::card_frame(p).show(ui, |ui| {
            ui.columns(3, |cols| {
                cols[0].vertical_centered(|ui| {
                    ui.add_space(54.0_f32);
                    ui.label(RichText::new("ВОРКЕРЫ").size(10.5_f32).color(p.muted));
                    ui.label(
                        RichText::new(format!("{}/{}", tel.active_workers, tel.total_workers.max(self.state.active_config.workers)))
                            .size(18.0_f32)
                            .strong()
                            .color(if is_conn { p.ok } else { p.text }),
                    );
                });

                cols[1].vertical_centered(|ui| {
                    let btn_size = Vec2::splat(168.0_f32);
                    let (rect, resp) = ui.allocate_exact_size(btn_size, egui::Sense::click());
                    let center = rect.center();
                    let t = ui.input(|i| i.time) as f32;

                    // Organic 3D Fibonacci Particle Sphere (fine dots, zero hard circle border)
                    let n_pts = 720_usize;
                    let golden = std::f32::consts::PI * (3.0_f32 - 5.0_f32.sqrt());
                    let base_r = 56.0_f32;
                    let rot_speed = if is_busy { 1.7_f32 } else if is_conn { 0.8_f32 } else { 0.42_f32 };
                    let ry = t * rot_speed;
                    let rx = (t * 0.38_f32).sin() * 0.32_f32 + 0.22_f32;
                    let (sy, cy) = ry.sin_cos();
                    let (sx, cx) = rx.sin_cos();

                    if is_conn != self.prev_conn_anim {
                        self.prev_conn_anim = is_conn;
                        self.sphere_burst.v = if is_conn { 8.5_f32 } else { 5.5_f32 };
                    }
                    self.sphere_green.t = if is_conn { 1.0_f32 } else { 0.0_f32 };
                    let lerp_col = |a: Color32, b: Color32, f: f32| -> Color32 {
                        let f = f.clamp(0.0_f32, 1.0_f32);
                        Color32::from_rgb(
                            (a.r() as f32 + (b.r() as f32 - a.r() as f32) * f) as u8,
                            (a.g() as f32 + (b.g() as f32 - a.g() as f32) * f) as u8,
                            (a.b() as f32 + (b.b() as f32 - a.b() as f32) * f) as u8,
                        )
                    };
                    let idle_col = if is_busy {
                        p.accent_bright
                    } else if resp.hovered() {
                        p.accent_bright
                    } else {
                        Color32::from_rgb(228, 234, 244)
                    };
                    let base_col = lerp_col(idle_col, p.ok, self.sphere_green.x);

                    let hover_boost = if resp.hovered() { 1.06_f32 } else { 1.0_f32 };
                    let wobble_amp = if is_busy { 0.26_f32 } else if is_conn { 0.22_f32 } else { 0.20_f32 };
                    let burst_amt = self.sphere_burst.x.abs();

                    let mut pts_3d: Vec<(f32, f32, f32)> = Vec::with_capacity(n_pts);
                    for i in 0..n_pts {
                        let fi = i as f32 + 0.5_f32;
                        let py0 = 1.0_f32 - 2.0_f32 * fi / n_pts as f32;
                        let rr = (1.0_f32 - py0 * py0).max(0.0_f32).sqrt();
                        let theta = golden * fi;
                        let px0 = theta.cos() * rr;
                        let pz0 = theta.sin() * rr;

                        // Smooth organic blob deformation + burst scatter on click
                        let w1 = (px0 * 2.2_f32 + t * 1.4_f32).sin() * (py0 * 2.0_f32 - t * 1.1_f32).cos();
                        let w2 = (pz0 * 2.5_f32 - t * 1.2_f32).sin() * (px0 * 1.8_f32 + py0 * 2.1_f32 + t * 0.9_f32).cos();
                        let jitter = 1.0_f32 + ((i as f32 * 1.73_f32).sin() * 0.5_f32 + 0.5_f32) * burst_amt * 1.6_f32;
                        let disp = (1.0_f32 + wobble_amp * (w1 * 0.6_f32 + w2 * 0.4_f32)) * hover_boost * jitter;
                        let x1 = px0 * disp;
                        let y1 = py0 * disp;
                        let z1 = pz0 * disp;

                        let x2 = x1 * cy + z1 * sy;
                        let z2 = -x1 * sy + z1 * cy;
                        let y3 = y1 * cx - z2 * sx;
                        let z3 = y1 * sx + z2 * cx;
                        pts_3d.push((x2, y3, z3));
                    }
                    pts_3d.sort_by(|a, b| a.2.partial_cmp(&b.2).unwrap_or(std::cmp::Ordering::Equal));

                    for (x, y, z) in pts_3d {
                        let depth = ((z + 1.25_f32) / 2.5_f32).clamp(0.0_f32, 1.0_f32);
                        let persp = 1.0_f32 / (1.0_f32 - z * 0.22_f32);
                        let sx_pos = center.x + x * base_r * persp;
                        let sy_pos = center.y + y * base_r * persp;
                        let dot_r = 0.55_f32 + depth * 0.72_f32;
                        let alpha = (0.10_f32 + depth * 0.90_f32).clamp(0.0_f32, 1.0_f32);
                        ui.painter().circle_filled(
                            Pos2::new(sx_pos, sy_pos),
                            dot_r,
                            base_col.linear_multiply(alpha),
                        );
                    }

                    let sub_lbl = if is_conn {
                        "ПОДКЛЮЧЕНО • НАЖМИТЕ ЧТОБЫ ОТКЛЮЧИТЬ"
                    } else if is_busy {
                        "ПОДКЛЮЧЕНИЕ..."
                    } else {
                        "НАЖМИТЕ ЧТОБЫ ПОДКЛЮЧИТЬ"
                    };
                    ui.label(RichText::new(sub_lbl).size(10.5_f32).strong().color(if is_conn { p.ok } else if is_busy { AMBER } else { p.muted }));

                    if resp.hovered() {
                        ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                    }
                    if resp.clicked() {
                        self.sphere_burst.v = 7.5_f32;
                        if is_conn || is_busy {
                            self.runner.stop();
                            self.show_notice("Туннель отключён");
                        } else {
                            let cfg = &self.state.active_config;
                            if cfg.password.trim().is_empty() || ((cfg.wrtc_mode == "turn_direct" || cfg.wrtc_mode == "turn_postgres") && cfg.server_udp.trim().is_empty()) {
                                self.show_notice("Укажите IP:Порт, пароль или импортируйте конфиг во вкладке Профили");
                            } else {
                                self.runner.start_with_opts(cfg, self.state.auto_new_room_on_start, self.state.turn_flow_pin);
                            }
                        }
                    }
                });

                cols[2].vertical_centered(|ui| {
                    ui.add_space(54.0_f32);
                    ui.label(RichText::new("ВРЕМЯ").size(10.5_f32).color(p.muted));
                    let dur = self.connected_since.map(|s| Self::fmt_duration(s.elapsed())).unwrap_or_else(|| "00:00:00".into());
                    ui.label(RichText::new(dur).size(18.0_f32).strong().color(p.text));
                });
            });

            if let ConnStatus::Error(err) = &tel.status {
                ui.vertical_centered(|ui| {
                    ui.label(RichText::new(err).size(12.0_f32).color(ROSE));
                });
            }

            ui.add_space(6.0_f32);
            self.draw_wave_chart(ui, p);
            ui.add_space(6.0_f32);

            ui.columns(4, |cols| {
                let tiles = [
                    ("TX (Отдано)", Self::fmt_bytes(tel.tx_bytes), format!("{:.1} KB/s", tel.tx_bps as f64 / 1024.0), p.accent_bright),
                    ("RX (Принято)", Self::fmt_bytes(tel.rx_bytes), format!("{:.1} KB/s", tel.rx_bps as f64 / 1024.0), p.ok),
                    ("Протокол", Self::mode_label(&self.state.active_config.wrtc_mode).to_string(), format!("{} ворк.", self.state.active_config.workers), p.text),
                    ("TUN IP", if tel.tun_ip.is_empty() { "—".into() } else { tel.tun_ip.clone() }, if is_conn { "Стабильно".into() } else { "Ожидание".into() }, p.text),
                ];
                for (i, (k, v, sub, col)) in tiles.iter().enumerate() {
                    Frame::none()
                        .fill(p.inner)
                        .stroke(Stroke::new(1.0_f32, p.border))
                        .rounding(Rounding::same(12.0_f32))
                        .inner_margin(Margin::same(10.0_f32))
                        .show(&mut cols[i], |ui| {
                            ui.label(RichText::new(*k).size(10.5_f32).color(p.muted));
                            ui.label(RichText::new(v).size(14.5_f32).strong().color(*col));
                            ui.label(RichText::new(sub).size(10.5_f32).color(p.muted));
                        });
                }
            });
        });

        ui.add_space(2.0_f32);

        // Protocol & Quick Parameters
        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("ПРОТОКОЛ И ПАРАМЕТРЫ").size(11.0_f32).strong().color(p.accent_bright));
            // Morph Select for Protocol (auto-filtered by room URL)
            let low_room = self.state.active_config.room_url.to_lowercase();
            let has_dion = low_room.contains("dion.vc");
            let has_jitsi = low_room.contains("postgrespro.ru");
            let has_ktalk = low_room.contains("ktalk.ru");
            if has_dion && !has_jitsi && !has_ktalk && self.state.active_config.wrtc_mode != "turn_direct" {
                self.state.active_config.wrtc_mode = "turn_direct".into();
                save_state(&self.state);
            } else if has_jitsi && !has_dion && !has_ktalk && self.state.active_config.wrtc_mode != "turn_postgres" {
                self.state.active_config.wrtc_mode = "turn_postgres".into();
                save_state(&self.state);
            }
            let all_protos = [
                ("turn_direct", "TURN (DION)", p.accent_bright),
                ("turn_postgres", "TURN (Jitsi)", Color32::from_rgb(56, 189, 248)),
                ("media_video", "Видео (Kontur.Talk)", p.ok),
                ("ws", "WS", Color32::from_rgb(129, 140, 248)),
                ("ws_turbo", "WS Турбо", AMBER),
                ("split_ws", "Split WS", Color32::from_rgb(244, 114, 182)),
                ("auto", "Авто (SFU + WS)", Color32::from_rgb(52, 211, 153)),
            ];
            let protos: Vec<(&str, &str, Color32)> = if has_dion && !has_jitsi && !has_ktalk {
                all_protos.iter().filter(|(k, _, _)| *k == "turn_direct").copied().collect()
            } else if has_jitsi && !has_dion && !has_ktalk {
                all_protos.iter().filter(|(k, _, _)| *k == "turn_postgres").copied().collect()
            } else if has_ktalk && !has_dion && !has_jitsi {
                all_protos.iter().filter(|(k, _, _)| *k != "turn_direct" && *k != "turn_postgres").copied().collect()
            } else {
                all_protos.to_vec()
            };
            let cur_idx = protos.iter().position(|(k, _, _)| *k == self.state.active_config.wrtc_mode).unwrap_or(0);
            let (_, cur_lbl, cur_dot) = protos[cur_idx];
            let (trig_rect, trig_resp) = ui.allocate_exact_size(Vec2::new(260.0_f32, 36.0_f32), egui::Sense::click());
            if trig_resp.hovered() {
                ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
            }
            if trig_resp.clicked() {
                self.proto_select_open = !self.proto_select_open;
                self.proto_select_anim.t = if self.proto_select_open { 1.0_f32 } else { 0.0_f32 };
            }
            ui.painter().rect(
                trig_rect,
                Rounding::same(12.0_f32),
                p.inner,
                Stroke::new(1.0_f32, if self.proto_select_open { p.accent } else { p.border }),
            );
            ui.painter().circle_filled(Pos2::new(trig_rect.left() + 16.0_f32, trig_rect.center().y), 4.5_f32, cur_dot);
            ui.painter().text(
                Pos2::new(trig_rect.left() + 30.0_f32, trig_rect.center().y),
                egui::Align2::LEFT_CENTER,
                cur_lbl,
                FontId::proportional(13.0_f32),
                p.text,
            );
            ui.painter().text(
                Pos2::new(trig_rect.right() - 16.0_f32, trig_rect.center().y),
                egui::Align2::CENTER_CENTER,
                if self.proto_select_open { "^" } else { "v" },
                FontId::proportional(11.0_f32),
                p.muted,
            );

            if self.proto_select_anim.x > 0.04_f32 {
                let a = self.proto_select_anim.x.clamp(0.0_f32, 1.0_f32);
                let row_h = 34.0_f32;
                let menu_h = (protos.len() as f32 * row_h + 12.0_f32) * a;
                let (m_rect, _) = ui.allocate_exact_size(Vec2::new(260.0_f32, menu_h), egui::Sense::hover());
                ui.painter().rect(
                    m_rect,
                    Rounding::same(16.0_f32),
                    p.inner,
                    Stroke::new(1.0_f32, p.border),
                );
                if a > 0.65_f32 {
                    let mut cur_hover = cur_idx;
                    let mut row_rects = Vec::with_capacity(protos.len());
                    for (i, (k, _, _)) in protos.iter().enumerate() {
                        let rr = egui::Rect::from_min_size(
                            Pos2::new(m_rect.left() + 6.0_f32, m_rect.top() + 6.0_f32 + i as f32 * row_h),
                            Vec2::new(m_rect.width() - 12.0_f32, row_h - 2.0_f32),
                        );
                        row_rects.push(rr);
                        let resp = ui.interact(rr, ui.id().with(("proto_m_row", i)), egui::Sense::click());
                        if resp.hovered() {
                            ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                            cur_hover = i;
                        }
                        if resp.clicked() {
                            self.state.active_config.wrtc_mode = (*k).into();
                            save_state(&self.state);
                            self.proto_select_open = false;
                            self.proto_select_anim.t = 0.0_f32;
                        }
                    }
                    let tr = row_rects[cur_hover];
                    if cur_hover != self.proto_hl_cur {
                        let dir = cur_hover > self.proto_hl_cur;
                        self.proto_hl_cur = cur_hover;
                        if dir {
                            self.proto_hl_b.tune(620.0, 34.0);
                            self.proto_hl_a.tune(200.0, 20.0);
                        } else {
                            self.proto_hl_a.tune(620.0, 34.0);
                            self.proto_hl_b.tune(200.0, 20.0);
                        }
                    }
                    self.proto_hl_a.t = tr.top();
                    self.proto_hl_b.t = tr.bottom();
                    let hl = egui::Rect::from_min_max(
                        Pos2::new(tr.left(), self.proto_hl_a.x.min(self.proto_hl_b.x)),
                        Pos2::new(tr.right(), self.proto_hl_a.x.max(self.proto_hl_b.x)),
                    );
                    ui.painter().rect_filled(hl, Rounding::same(10.0_f32), Color32::from_rgba_unmultiplied(255, 255, 255, 18));
                    for (i, (_, lbl, dot_c)) in protos.iter().enumerate() {
                        let rr = row_rects[i];
                        ui.painter().circle_filled(Pos2::new(rr.left() + 14.0_f32, rr.center().y), 4.5_f32, *dot_c);
                        ui.painter().text(
                            Pos2::new(rr.left() + 28.0_f32, rr.center().y),
                            egui::Align2::LEFT_CENTER,
                            *lbl,
                            FontId::proportional(12.5_f32),
                            p.text,
                        );
                        if i == cur_idx {
                            let ck = Pos2::new(rr.right() - 16.0_f32, rr.center().y);
                            ui.painter().line_segment([Pos2::new(ck.x - 4.0, ck.y), Pos2::new(ck.x - 1.0, ck.y + 3.0)], Stroke::new(1.8_f32, p.ok));
                            ui.painter().line_segment([Pos2::new(ck.x - 1.0, ck.y + 3.0), Pos2::new(ck.x + 4.5, ck.y - 3.5)], Stroke::new(1.8_f32, p.ok));
                        }
                    }
                }
            }

            let col_w = ((ui.available_width() - 12.0_f32) / 2.0_f32).max(140.0_f32);
            ui.horizontal(|ui| {
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("Сервер UDP (IP:51821)").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.server_udp).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32).hint_text("1.2.3.4:51821")).changed() {
                            save_state(&self.state);
                        }
                    });
                });
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("Пароль туннеля").size(11.0_f32).color(p.muted));
                        ui.horizontal(|ui| {
                            if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.password).password(!self.show_tun_pass).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 46.0_f32)).changed() {
                                save_state(&self.state);
                            }
                            if Self::draw_profile_icon_btn(
                                ui,
                                ui.id().with("tun_pass_eye"),
                                if self.show_tun_pass { 5 } else { 6 },
                                p.inner,
                                p.card,
                                if self.show_tun_pass { p.accent_bright } else { p.muted },
                                p.border,
                                if self.show_tun_pass { "Скрыть пароль" } else { "Показать пароль" },
                            ).clicked() {
                                self.show_tun_pass = !self.show_tun_pass;
                            }
                        });
                    });
                });
            });

            // Apply discovered DION rooms if ready
            let (dion_gen_running, dion_gen_status) = {
                let mut t = self.runner.telemetry.lock().unwrap();
                if t.dion_gen_ready {
                    t.dion_gen_ready = false;
                    if !t.dion_gen_rooms.is_empty() {
                        self.state.active_config.room_url = t.dion_gen_rooms.join(",");
                        self.state.active_config.wrtc_mode = "turn_direct".into();
                        save_state(&self.state);
                    }
                }
                (t.dion_gen_running, t.dion_gen_status.clone())
            };

            let low_cur = self.state.active_config.room_url.to_lowercase();
            let is_dion_cfg = self.state.active_config.wrtc_mode == "turn_direct" || low_cur.contains("dion.vc");
            let is_jitsi_cfg = self.state.active_config.wrtc_mode == "turn_postgres" || low_cur.contains("postgrespro.ru");
            let show_dion_btn = is_dion_cfg || (!is_jitsi_cfg && low_cur.trim().is_empty());
            let show_jitsi_btn = is_jitsi_cfg || (!is_dion_cfg && low_cur.trim().is_empty());

            ui.vertical(|ui| {
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Комнаты / Ссылки").size(11.0_f32).color(p.muted));
                    ui.with_layout(egui::Layout::right_to_left(egui::Align::Center), |ui| {
                        if show_dion_btn {
                            let btn_label = if dion_gen_running { "⏳ Подбор..." } else { "🎲 DION" };
                            if ui.add_enabled(
                                !dion_gen_running,
                                egui::Button::new(RichText::new(btn_label).size(11.0_f32).color(p.accent_bright))
                                    .fill(p.inner)
                                    .rounding(8.0),
                            ).clicked() {
                                self.runner.discover_dion_rooms(1);
                            }
                        }
                        if show_jitsi_btn {
                            if ui.add(
                                egui::Button::new(RichText::new("🎲 Jitsi").size(11.0_f32).color(p.accent))
                                    .fill(p.inner)
                                    .rounding(8.0),
                            ).clicked() {
                                let ms = std::time::SystemTime::now()
                                    .duration_since(std::time::UNIX_EPOCH)
                                    .map(|d| d.as_millis())
                                    .unwrap_or(123456);
                                let code = (ms % 900000) + 100000;
                                self.state.active_config.room_url = format!("wrtc://jitsi.postgrespro.ru/wt{code},wrtc://meet.pesochnitsa.net/wt{code},wrtc://jitsi.4lapy.ru/wt{code},wrtc://jitsi.crpt.ru/wt{code}");
                                self.state.active_config.wrtc_mode = "turn_postgres".into();
                                save_state(&self.state);
                            }
                        }
                        if !dion_gen_status.is_empty() && show_dion_btn {
                            ui.label(RichText::new(&dion_gen_status).size(10.5_f32).color(p.muted));
                        }
                    });
                });
                if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.room_url).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(ui.available_width() - 4.0_f32).hint_text("https://dion.vc/... или wrtc://jitsi.postgrespro.ru/...")).changed() {
                    let low_r = self.state.active_config.room_url.to_lowercase();
                    if low_r.contains("postgrespro.ru") {
                        self.state.active_config.wrtc_mode = "turn_postgres".into();
                    } else if low_r.contains("dion.vc") {
                        self.state.active_config.wrtc_mode = "turn_direct".into();
                    } else if low_r.contains("ktalk.ru") && (self.state.active_config.wrtc_mode == "turn_direct" || self.state.active_config.wrtc_mode == "turn_postgres") {
                        self.state.active_config.wrtc_mode = "media_video".into();
                    }
                    save_state(&self.state);
                }
            });

            // Jelly Slider for Workers (1..36)
            ui.vertical(|ui| {
                ui.horizontal(|ui| {
                    ui.label(RichText::new("Воркеры:").size(12.0_f32).color(p.muted));
                    ui.label(RichText::new(format!("{} шт.", self.state.active_config.workers)).size(12.0_f32).strong().color(p.accent_bright));
                });
                let full_w = ui.available_width();
                let (rail, resp) = ui.allocate_exact_size(Vec2::new(full_w, 54.0_f32), egui::Sense::click_and_drag());
                let r_thumb = 11.0_f32;
                let span = (rail.width() - 2.0_f32 * r_thumb).max(1.0_f32);
                let val_to_x = |v: u32| rail.left() + r_thumb + ((v.clamp(1, 36) - 1) as f32 / 35.0_f32) * span;
                let x_to_val = |x: f32| -> u32 {
                    let ratio = ((x - (rail.left() + r_thumb)) / span).clamp(0.0_f32, 1.0_f32);
                    (1.0_f32 + ratio * 35.0_f32).round() as u32
                };

                if !self.jelly.init {
                    let x0 = val_to_x(self.state.active_config.workers);
                    self.jelly.x = Spring::new(x0, 900.0, 50.0);
                    self.jelly.dx = Spring::new(x0, 260.0, 18.0);
                    self.jelly.dy = Spring::new(rail.center().y, 420.0, 22.0);
                    self.jelly.ds = Spring::new(0.0, 420.0, 22.0);
                    self.jelly.ps = Spring::new(1.0, 520.0, 16.0);
                    self.jelly.init = true;
                }

                if resp.hovered() {
                    ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
                }
                if resp.drag_started() || resp.clicked() {
                    self.jelly.dragging = true;
                    self.jelly.x.tune(900.0, 50.0);
                }
                if self.jelly.dragging {
                    if let Some(pos) = resp.interact_pointer_pos() {
                        let min_x = rail.left() + r_thumb;
                        let max_x = rail.right() - r_thumb;
                        // Rubber over-drag feel
                        let raw_x = pos.x;
                        let target_x = if raw_x < min_x {
                            min_x - (1.0_f32 - 1.0_f32 / ((min_x - raw_x) * 0.03_f32 + 1.0_f32)) * 12.0_f32
                        } else if raw_x > max_x {
                            max_x + (1.0_f32 - 1.0_f32 / ((raw_x - max_x) * 0.03_f32 + 1.0_f32)) * 12.0_f32
                        } else {
                            raw_x
                        };
                        self.jelly.x.t = target_x;
                        let nv = x_to_val(target_x);
                        if nv != self.state.active_config.workers {
                            self.state.active_config.workers = nv;
                            save_state(&self.state);
                        }
                    }
                }
                if resp.drag_stopped() || (self.jelly.dragging && !ui.input(|i| i.pointer.primary_down())) {
                    self.jelly.dragging = false;
                    self.jelly.x.tune(300.0, 14.0);
                    self.jelly.x.t = val_to_x(self.state.active_config.workers);
                }
                if !self.jelly.dragging {
                    self.jelly.x.t = val_to_x(self.state.active_config.workers);
                }

                let up = self.jelly.dragging || resp.hovered();
                self.jelly.dy.t = if up { rail.center().y - 30.0_f32 } else { rail.center().y };
                self.jelly.ds.t = if up { 1.0_f32 } else { 0.0_f32 };
                self.jelly.ps.t = if self.jelly.dragging { 1.18_f32 } else if resp.hovered() { 1.08_f32 } else { 1.0_f32 };

                let cy = rail.center().y;
                let track = egui::Rect::from_min_max(
                    Pos2::new(rail.left(), cy - 3.0_f32),
                    Pos2::new(rail.right(), cy + 3.0_f32),
                );
                ui.painter().rect_filled(track, Rounding::same(3.0_f32), p.inner);
                let fill_r = egui::Rect::from_min_max(
                    Pos2::new(rail.left(), cy - 3.0_f32),
                    Pos2::new(self.jelly.x.x.clamp(rail.left(), rail.right()), cy + 3.0_f32),
                );
                ui.painter().rect_filled(fill_r, Rounding::same(3.0_f32), p.accent);

                // Tick marks and numbers below track
                for tick in [1_u32, 9, 18, 27, 36] {
                    let tx = val_to_x(tick);
                    let lit = tick <= self.state.active_config.workers;
                    ui.painter().line_segment(
                        [Pos2::new(tx, cy + 8.0_f32), Pos2::new(tx, cy + 14.0_f32)],
                        Stroke::new(1.5_f32, if lit { p.accent_bright } else { p.border }),
                    );
                    ui.painter().text(
                        Pos2::new(tx, cy + 23.0_f32),
                        egui::Align2::CENTER_CENTER,
                        format!("{tick}"),
                        FontId::proportional(10.5_f32),
                        if lit { p.text } else { p.muted },
                    );
                }

                // Velocity-stretched Jelly Thumb
                let stretch = 1.0_f32 + (self.jelly.x.v.abs() / 2200.0_f32).min(0.42_f32);
                let rx = r_thumb * stretch * self.jelly.ps.x;
                let ry = r_thumb * (self.jelly.ps.x / stretch);
                let thumb_rect = egui::Rect::from_center_size(Pos2::new(self.jelly.x.x, cy), Vec2::new(rx * 2.0_f32, ry * 2.0_f32));
                ui.painter().rect_filled(thumb_rect, Rounding::same(ry), Color32::WHITE);

                // Rising Liquid Value Bubble
                if self.jelly.ds.x > 0.12_f32 {
                    let drop_r = 15.0_f32 * self.jelly.ds.x;
                    let drop_c = Pos2::new(self.jelly.dx.x, self.jelly.dy.x);
                    // Liquid neck bridge when rising
                    if self.jelly.ds.x < 0.92_f32 {
                        ui.painter().line_segment([Pos2::new(self.jelly.x.x, cy), drop_c], Stroke::new(8.0_f32 * self.jelly.ds.x, Color32::WHITE));
                    }
                    ui.painter().circle_filled(drop_c, drop_r, Color32::WHITE);
                    if self.jelly.ds.x > 0.55_f32 {
                        ui.painter().text(
                            drop_c,
                            egui::Align2::CENTER_CENTER,
                            format!("{}", self.state.active_config.workers),
                            FontId::proportional(11.5_f32 * self.jelly.ds.x),
                            Color32::from_rgb(10, 15, 28),
                        );
                    }
                }
            });
        });
    }

    fn draw_profile_icon_btn(
        ui: &mut egui::Ui,
        id: egui::Id,
        kind: u8, // 0=Select, 1=Edit, 2=Copy, 3=Copied, 4=Delete
        bg: Color32,
        hover_bg: Color32,
        fg: Color32,
        border_col: Color32,
        tooltip: &str,
    ) -> egui::Response {
        let size = Vec2::splat(34.0_f32);
        let (rect, resp) = ui.allocate_exact_size(size, egui::Sense::click());
        if resp.hovered() {
            ui.ctx().set_cursor_icon(egui::CursorIcon::PointingHand);
        }
        let hov = ui.ctx().animate_bool_with_time(id.with("hov"), resp.hovered(), 0.14_f32);
        let down = if resp.is_pointer_button_down_on() { 0.08_f32 } else { 0.0_f32 };
        let scale = 1.0_f32 + 0.08_f32 * hov - down;
        let r = egui::Rect::from_center_size(rect.center(), size * scale);
        let fill = bg.lerp_to_gamma(hover_bg, hov);
        let stroke_col = border_col.lerp_to_gamma(fg, hov * 0.55_f32);
        let painter = ui.painter();
        painter.rect_filled(r, Rounding::same(10.0_f32), fill);
        painter.rect_stroke(r, Rounding::same(10.0_f32), Stroke::new(1.0_f32, stroke_col));

        let c = r.center();
        let s = scale;
        let st = Stroke::new(1.7_f32 * s, fg);
        match kind {
            0 => {
                // Checkmark (Select)
                painter.line_segment([Pos2::new(c.x - 5.5 * s, c.y + 0.5 * s), Pos2::new(c.x - 1.5 * s, c.y + 4.5 * s)], st);
                painter.line_segment([Pos2::new(c.x - 1.5 * s, c.y + 4.5 * s), Pos2::new(c.x + 6.0 * s, c.y - 4.0 * s)], st);
            }
            1 => {
                // Pencil (Edit) - clean 5-point silhouette + eraser band
                let pts = vec![
                    Pos2::new(c.x - 5.2 * s, c.y + 5.2 * s),
                    Pos2::new(c.x - 3.6 * s, c.y + 0.6 * s),
                    Pos2::new(c.x + 2.2 * s, c.y - 5.2 * s),
                    Pos2::new(c.x + 5.2 * s, c.y - 2.2 * s),
                    Pos2::new(c.x - 0.6 * s, c.y + 3.6 * s),
                ];
                painter.add(egui::Shape::convex_polygon(pts.clone(), fg.linear_multiply(0.16_f32), Stroke::NONE));
                painter.add(egui::Shape::closed_line(pts, Stroke::new(1.5 * s, fg)));
                painter.line_segment(
                    [Pos2::new(c.x + 0.6 * s, c.y - 3.6 * s), Pos2::new(c.x + 3.6 * s, c.y - 0.6 * s)],
                    Stroke::new(1.4 * s, fg),
                );
            }
            2 => {
                // Copy (two overlapping rects)
                let back = egui::Rect::from_center_size(Pos2::new(c.x - 2.0 * s, c.y - 2.0 * s), Vec2::new(8.5 * s, 9.5 * s));
                let front = egui::Rect::from_center_size(Pos2::new(c.x + 2.2 * s, c.y + 2.2 * s), Vec2::new(8.5 * s, 9.5 * s));
                painter.rect_stroke(back, Rounding::same(2.0 * s), Stroke::new(1.4 * s, fg.linear_multiply(0.75)));
                painter.rect_filled(front, Rounding::same(2.0 * s), fill);
                painter.rect_stroke(front, Rounding::same(2.0 * s), Stroke::new(1.5 * s, fg));
            }
            3 => {
                // Copied (double check / bright check)
                painter.line_segment([Pos2::new(c.x - 5.5 * s, c.y + 0.5 * s), Pos2::new(c.x - 1.5 * s, c.y + 4.5 * s)], Stroke::new(2.0 * s, fg));
                painter.line_segment([Pos2::new(c.x - 1.5 * s, c.y + 4.5 * s), Pos2::new(c.x + 6.0 * s, c.y - 4.0 * s)], Stroke::new(2.0 * s, fg));
            }
            5 | 6 => {
                // Eye icon (5 = open, 6 = hidden/slashed)
                let pts_top = [
                    Pos2::new(c.x - 6.5 * s, c.y),
                    Pos2::new(c.x - 2.5 * s, c.y - 4.0 * s),
                    Pos2::new(c.x + 2.5 * s, c.y - 4.0 * s),
                    Pos2::new(c.x + 6.5 * s, c.y),
                ];
                let pts_bot = [
                    Pos2::new(c.x + 6.5 * s, c.y),
                    Pos2::new(c.x + 2.5 * s, c.y + 4.0 * s),
                    Pos2::new(c.x - 2.5 * s, c.y + 4.0 * s),
                    Pos2::new(c.x - 6.5 * s, c.y),
                ];
                painter.add(egui::Shape::line(pts_top.to_vec(), st));
                painter.add(egui::Shape::line(pts_bot.to_vec(), st));
                painter.circle_filled(c, 2.0 * s, fg);
                if kind == 6 {
                    painter.line_segment([Pos2::new(c.x - 5.5 * s, c.y + 5.0 * s), Pos2::new(c.x + 5.5 * s, c.y - 5.0 * s)], Stroke::new(1.8 * s, fg));
                }
            }
            _ => {
                // Trash bin (Delete)
                painter.line_segment([Pos2::new(c.x - 5.5 * s, c.y - 3.5 * s), Pos2::new(c.x + 5.5 * s, c.y - 3.5 * s)], st);
                painter.line_segment([Pos2::new(c.x - 2.2 * s, c.y - 5.5 * s), Pos2::new(c.x + 2.2 * s, c.y - 5.5 * s)], st);
                let body = egui::Rect::from_min_max(
                    Pos2::new(c.x - 4.2 * s, c.y - 2.5 * s),
                    Pos2::new(c.x + 4.2 * s, c.y + 5.5 * s),
                );
                painter.rect_stroke(body, Rounding::same(1.5 * s), Stroke::new(1.5 * s, fg));
                painter.line_segment([Pos2::new(c.x - 1.6 * s, c.y - 0.5 * s), Pos2::new(c.x - 1.6 * s, c.y + 3.5 * s)], Stroke::new(1.3 * s, fg));
                painter.line_segment([Pos2::new(c.x + 1.6 * s, c.y - 0.5 * s), Pos2::new(c.x + 1.6 * s, c.y + 3.5 * s)], Stroke::new(1.3 * s, fg));
            }
        }
        resp.on_hover_text(tooltip)
    }

    fn ui_profiles(&mut self, ui: &mut egui::Ui, p: ThemePalette) {
        ui.label(RichText::new("Профили").size(22.0_f32).strong().color(p.text));
        ui.add_space(2.0_f32);

        Self::card_frame(p).show(ui, |ui| {
            ui.horizontal(|ui| {
                ui.label(RichText::new("ПРОФИЛИ ПОДКЛЮЧЕНИЙ").size(12.0_f32).strong().color(p.accent_bright));
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    if ui.add(Self::accent_btn("Импорт из буфера", p.accent, Color32::from_rgb(5, 16, 24), 144.0_f32)).clicked() {
                        let clip = Self::read_clipboard_text();
                        if let Some((name, cfg)) = parse_config_input(&clip) {
                            let id = format!("imp_{}", self.state.profiles.len() + 1);
                            self.state.profiles.push(SavedProfile { id: id.clone(), name: name.clone(), config: cfg.clone() });
                            self.state.active_profile_id = id;
                            self.state.active_config = cfg;
                            save_state(&self.state);
                            self.show_notice(format!("Импортирован профиль: {name}"));
                        } else {
                            self.show_notice("В буфере нет валидного конфига (JSON или wrtctun://)");
                        }
                    }
                    if ui.add(Self::accent_btn("Вставить текстом", p.inner, p.text, 128.0_f32)).clicked() {
                        self.show_import_box = !self.show_import_box;
                        if self.show_import_box {
                            self.show_manual_add = false;
                        }
                    }
                    if ui.add(Self::accent_btn("+ Добавить вручную", p.inner, p.accent_bright, 148.0_f32)).clicked() {
                        self.show_manual_add = !self.show_manual_add;
                        if self.show_manual_add {
                            self.show_import_box = false;
                        }
                    }
                });
            });

            if self.show_manual_add {
                Frame::none()
                    .fill(p.inner)
                    .stroke(Stroke::new(1.0_f32, p.accent.linear_multiply(0.55_f32)))
                    .rounding(Rounding::same(12.0_f32))
                    .inner_margin(Margin::same(12.0_f32))
                    .show(ui, |ui| {
                        ui.label(RichText::new("НОВЫЙ ПРОФИЛЬ ВРУЧНУЮ").size(11.5_f32).strong().color(p.accent_bright));
                        let cw = ((ui.available_width() - 12.0_f32) / 2.0_f32).max(140.0_f32);
                        ui.horizontal(|ui| {
                            ui.allocate_ui(Vec2::new(cw, 54.0_f32), |ui| {
                                ui.vertical(|ui| {
                                    ui.label(RichText::new("Название").size(11.0_f32).color(p.muted));
                                    ui.add(egui::TextEdit::singleline(&mut self.manual_name).margin(Margin::symmetric(10.0_f32, 8.0_f32)).hint_text("Например: Мой VPS").desired_width(cw - 4.0_f32));
                                });
                            });
                            ui.allocate_ui(Vec2::new(cw, 54.0_f32), |ui| {
                                ui.vertical(|ui| {
                                    ui.label(RichText::new("Сервер (IP:порт или host)").size(11.0_f32).color(p.muted));
                                    ui.add(egui::TextEdit::singleline(&mut self.manual_cfg.server_udp).margin(Margin::symmetric(10.0_f32, 8.0_f32)).hint_text("31.42.124.236:51821").desired_width(cw - 4.0_f32));
                                });
                            });
                        });
                        ui.horizontal(|ui| {
                            ui.allocate_ui(Vec2::new(cw, 54.0_f32), |ui| {
                                ui.vertical(|ui| {
                                    ui.label(RichText::new("Пароль туннеля").size(11.0_f32).color(p.muted));
                                    ui.add(egui::TextEdit::singleline(&mut self.manual_cfg.password).margin(Margin::symmetric(10.0_f32, 8.0_f32)).desired_width(cw - 4.0_f32));
                                });
                            });
                            ui.allocate_ui(Vec2::new(cw, 54.0_f32), |ui| {
                                ui.vertical(|ui| {
                                    ui.label(RichText::new("Комната (для TURN можно пусто)").size(11.0_f32).color(p.muted));
                                    ui.add(egui::TextEdit::singleline(&mut self.manual_cfg.room_url).margin(Margin::symmetric(10.0_f32, 8.0_f32)).hint_text("https://...").desired_width(cw - 4.0_f32));
                                });
                            });
                        });
                        ui.horizontal_wrapped(|ui| {
                            ui.label(RichText::new("Протокол:").size(11.5_f32).color(p.muted));
                            for (val, lbl) in [
                                ("turn_direct", "TURN (DION)"),
                                ("turn_postgres", "TURN (Jitsi)"),
                                ("ws", "SFU (WS)"),
                                ("media_video", "SFU (Video)"),
                                ("auto", "Auto"),
                            ] {
                                let sel = self.manual_cfg.wrtc_mode == val;
                                if ui.selectable_label(sel, RichText::new(lbl).size(11.5_f32).color(if sel { p.accent_bright } else { p.text })).clicked() {
                                    self.manual_cfg.wrtc_mode = val.into();
                                }
                            }
                        });
                        ui.horizontal(|ui| {
                            ui.label(RichText::new(format!("Воркеры: {}", self.manual_cfg.workers)).size(11.5_f32).color(p.muted));
                            let mut w = self.manual_cfg.workers as i32;
                            if ui.add(egui::Slider::new(&mut w, 1..=36).show_value(false)).changed() {
                                self.manual_cfg.workers = w as u32;
                            }
                            ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                                if ui.add(Self::accent_btn("Создать профиль", p.ok, Color32::from_rgb(5, 16, 24), 140.0_f32)).clicked() {
                                    let name = if self.manual_name.trim().is_empty() {
                                        format!("Профиль {}", self.state.profiles.len() + 1)
                                    } else {
                                        self.manual_name.trim().to_string()
                                    };
                                    let id = format!("man_{}", self.state.profiles.len() + 1);
                                    let cfg = self.manual_cfg.clone();
                                    self.state.profiles.push(SavedProfile { id: id.clone(), name: name.clone(), config: cfg.clone() });
                                    self.state.active_profile_id = id;
                                    self.state.active_config = cfg;
                                    self.manual_name.clear();
                                    self.show_manual_add = false;
                                    save_state(&self.state);
                                    self.show_notice(format!("Профиль «{name}» создан"));
                                }
                                if ui.add(Self::accent_btn("Отмена", p.card, p.text, 84.0_f32)).clicked() {
                                    self.show_manual_add = false;
                                }
                            });
                        });
                    });
            }

            if self.show_import_box {
                ui.add(egui::TextEdit::multiline(&mut self.import_text).margin(Margin::symmetric(12.0_f32, 10.0_f32)).hint_text("Вставьте wrtctun://... или JSON, например:\n{\"name\":\"PC\",\"udp\":\"1.2.3.4:51823\",\"pass\":\"пароль\",\"mode\":\"turn_postgres\",\"workers\":4}").desired_rows(5).desired_width(ui.available_width() - 4.0_f32));
                ui.horizontal(|ui| {
                    if ui.add(Self::accent_btn("Применить импорт", p.ok, Color32::from_rgb(5, 16, 24), 150.0_f32)).clicked() {
                    if let Some((name, cfg)) = parse_config_input(&self.import_text) {
                        let id = format!("imp_{}", self.state.profiles.len() + 1);
                        self.state.profiles.push(SavedProfile { id: id.clone(), name: name.clone(), config: cfg.clone() });
                        self.state.active_profile_id = id;
                        self.state.active_config = cfg;
                        self.import_text.clear();
                        self.show_import_box = false;
                        save_state(&self.state);
                        self.show_notice(format!("Профиль «{name}» импортирован"));
                    } else {
                        self.show_notice("Не удалось распознать конфиг (проверьте JSON или wrtctun://)");
                    }
                    }
                    if ui.add(Self::accent_btn("Вставить пример JSON", p.inner, p.text, 165.0_f32)).clicked() {
                        self.import_text = "{\n  \"name\": \"My-PC\",\n  \"host\": \"185.240.121.28\",\n  \"udp\": \"185.240.121.28:51823\",\n  \"pass\": \"ваш_пароль\",\n  \"mode\": \"turn_postgres\",\n  \"room\": \"wrtc://jitsi.postgrespro.ru/wt-123456\",\n  \"workers\": 4\n}".to_string();
                    }
                });
            }

            ui.horizontal(|ui| {
                ui.add(egui::TextEdit::singleline(&mut self.new_prof_name).margin(Margin::symmetric(12.0_f32, 9.0_f32)).hint_text("Название нового профиля...").desired_width(ui.available_width() - 172.0_f32));
                if ui.add(Self::accent_btn("+ Сохранить текущий", p.ok, Color32::from_rgb(5, 16, 24), 160.0_f32)).clicked() {
                    let name = if self.new_prof_name.trim().is_empty() {
                        format!("Профиль {}", self.state.profiles.len() + 1)
                    } else {
                        self.new_prof_name.trim().to_string()
                    };
                    let id = format!("p_{}", self.state.profiles.len() + 1);
                    self.state.profiles.push(SavedProfile {
                        id: id.clone(),
                        name: name.clone(),
                        config: self.state.active_config.clone(),
                    });
                    self.state.active_profile_id = id;
                    self.new_prof_name.clear();
                    save_state(&self.state);
                    self.show_notice(format!("Профиль «{name}» сохранён"));
                }
            });
        });

        ui.add_space(2.0_f32);
        let mut to_select: Option<SavedProfile> = None;
        let mut to_copy: Option<(String, String, models::TunnelConfig)> = None;
        let mut to_delete: Option<String> = None;
        let mut to_edit: Option<SavedProfile> = None;
        let mut save_edit: Option<SavedProfile> = None;
        let mut cancel_edit = false;

        if self.state.profiles.is_empty() {
            Self::card_frame(p).show(ui, |ui| {
                ui.vertical_centered(|ui| {
                    ui.add_space(12.0_f32);
                    ui.label(RichText::new("Нет сохранённых профилей").size(15.0_f32).strong().color(p.text));
                    ui.label(RichText::new("Нажмите «Импорт из буфера» или заполните поля во вкладке Туннель и сохраните профиль.").size(12.0_f32).color(p.muted));
                    ui.add_space(12.0_f32);
                });
            });
        }

        let copied_id_active = self.copied_profile.as_ref().and_then(|(id, t)| {
            if t.elapsed().as_secs_f32() < 1.6_f32 { Some(id.clone()) } else { None }
        });
        if copied_id_active.is_some() {
            ui.ctx().request_repaint();
        }

        for prof in &self.state.profiles {
            let active = prof.id == self.state.active_profile_id;
            let is_editing = self.editing_profile_id.as_deref() == Some(&prof.id);
            let just_copied = copied_id_active.as_deref() == Some(&prof.id);

            let card_anim = ui.ctx().animate_bool_with_time(
                ui.id().with(("prof_card", &prof.id)),
                active || is_editing,
                0.18_f32,
            );
            let stroke_col = p.border.lerp_to_gamma(p.accent, card_anim);

            Frame::none()
                .fill(p.card)
                .stroke(Stroke::new(1.2_f32, stroke_col))
                .rounding(Rounding::same(16.0_f32))
                .inner_margin(Margin::same(14.0_f32))
                .show(ui, |ui| {
                    ui.horizontal(|ui| {
                        let max_text_w = (ui.available_width() - 180.0_f32).max(120.0_f32);
                        ui.allocate_ui(Vec2::new(max_text_w, 0.0_f32), |ui| {
                            ui.set_max_width(max_text_w);
                            ui.vertical(|ui| {
                                ui.horizontal(|ui| {
                                    let name_max = if active { (max_text_w - 72.0_f32).max(60.0_f32) } else { max_text_w };
                                    ui.add_sized(
                                        Vec2::new(name_max, 20.0_f32),
                                        egui::Label::new(
                                            RichText::new(&prof.name)
                                                .size(15.0_f32)
                                                .strong()
                                                .color(if active { p.accent_bright } else { p.text })
                                        ).truncate(),
                                    );
                                    if active {
                                        Frame::none()
                                            .fill(p.ok.linear_multiply(0.18_f32))
                                            .rounding(Rounding::same(99.0_f32))
                                            .inner_margin(Margin::symmetric(8.0_f32, 2.0_f32))
                                            .show(ui, |ui| {
                                                ui.label(RichText::new("АКТИВЕН").size(10.0_f32).strong().color(p.ok));
                                            });
                                    }
                                });
                                let mode_tag = if prof.config.desktop_mode == DesktopMode::Tun { "TUN" } else { "Proxy" };
                                ui.add(
                                    egui::Label::new(
                                        RichText::new(format!(
                                            "{} • {} • {} ворк. • {}",
                                            Self::mode_label(&prof.config.wrtc_mode),
                                            if prof.config.server_udp.is_empty() { "без UDP" } else { &prof.config.server_udp },
                                            prof.config.workers,
                                            mode_tag,
                                        ))
                                        .size(11.5_f32)
                                        .color(p.muted),
                                    ).truncate(),
                                );
                            });
                        });
                        ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                            if Self::draw_profile_icon_btn(
                                ui,
                                ui.id().with(("del", &prof.id)),
                                4,
                                Color32::from_rgba_unmultiplied(239, 68, 68, 28),
                                Color32::from_rgba_unmultiplied(239, 68, 68, 70),
                                ROSE,
                                Color32::from_rgba_unmultiplied(239, 68, 68, 75),
                                "Удалить профиль",
                            ).clicked() {
                                to_delete = Some(prof.id.clone());
                            }

                            if Self::draw_profile_icon_btn(
                                ui,
                                ui.id().with(("copy", &prof.id)),
                                if just_copied { 3 } else { 2 },
                                if just_copied { p.ok.linear_multiply(0.20_f32) } else { p.inner },
                                if just_copied { p.ok.linear_multiply(0.30_f32) } else { p.border },
                                if just_copied { p.ok } else { p.text },
                                if just_copied { p.ok } else { p.border },
                                if just_copied { "Скопировано!" } else { "Копировать конфиг" },
                            ).clicked() {
                                to_copy = Some((prof.id.clone(), prof.name.clone(), prof.config.clone()));
                            }

                            if Self::draw_profile_icon_btn(
                                ui,
                                ui.id().with(("edit", &prof.id)),
                                1,
                                if is_editing { p.accent.linear_multiply(0.26_f32) } else { p.inner },
                                p.accent.linear_multiply(0.34_f32),
                                if is_editing { p.accent_bright } else { p.text },
                                if is_editing { p.accent } else { p.border },
                                if is_editing { "Закрыть редактор" } else { "Редактировать профиль" },
                            ).clicked() {
                                if is_editing {
                                    cancel_edit = true;
                                } else {
                                    to_edit = Some(prof.clone());
                                }
                            }

                            if !active {
                                if Self::draw_profile_icon_btn(
                                    ui,
                                    ui.id().with(("sel", &prof.id)),
                                    0,
                                    p.accent.linear_multiply(0.22_f32),
                                    p.accent,
                                    p.accent_bright,
                                    p.accent,
                                    "Активировать профиль",
                                ).clicked() {
                                    to_select = Some(prof.clone());
                                }
                            }
                        });
                    });

                    let edit_t = ui.ctx().animate_bool_with_time(
                        ui.id().with(("prof_edit_anim", &prof.id)),
                        is_editing,
                        0.18_f32,
                    );
                    if is_editing && edit_t > 0.02_f32 {
                        if let Some(draft) = &mut self.editing_draft {
                            ui.add_space(10.0_f32 * edit_t);
                            Frame::none()
                                .fill(p.inner)
                                .stroke(Stroke::new(1.0_f32, p.border))
                                .rounding(Rounding::same(12.0_f32))
                                .inner_margin(Margin::same(12.0_f32))
                                .show(ui, |ui| {
                                    ui.horizontal(|ui| {
                                        ui.label(RichText::new("РЕДАКТИРОВАНИЕ ПРОФИЛЯ").size(11.0_f32).strong().color(p.accent_bright));
                                    });
                                    ui.add_space(6.0_f32);

                                    ui.horizontal(|ui| {
                                        ui.label(RichText::new("Имя:").size(12.0_f32).color(p.muted));
                                        ui.add(egui::TextEdit::singleline(&mut draft.name).margin(Margin::symmetric(10.0_f32, 7.0_f32)).desired_width(220.0_f32));
                                        ui.add_space(8.0_f32);
                                        ui.label(RichText::new("Режим:").size(12.0_f32).color(p.muted));
                                        let tun_on = draft.config.desktop_mode == DesktopMode::Tun;
                                        if ui.selectable_label(tun_on, RichText::new("TUN").size(12.0_f32).strong()).clicked() {
                                            draft.config.desktop_mode = DesktopMode::Tun;
                                        }
                                        if ui.selectable_label(!tun_on, RichText::new("Proxy").size(12.0_f32).strong()).clicked() {
                                            draft.config.desktop_mode = DesktopMode::Proxy;
                                        }
                                    });
                                    ui.add_space(6.0_f32);

                                    ui.horizontal_wrapped(|ui| {
                                        ui.label(RichText::new("Протокол:").size(12.0_f32).color(p.muted));
                                        for (code, label) in [
                                            ("turn_direct", "TURN (DION)"),
                                            ("turn_postgres", "TURN-Москва"),
                                            ("media_video", "Видео (SFU)"),
                                            ("ws", "WS"),
                                            ("ws_turbo", "WS Турбо"),
                                            ("split_ws", "Split WS"),
                                            ("auto", "Авто"),
                                        ] {
                                            let sel = draft.config.wrtc_mode == code;
                                            if ui.selectable_label(sel, RichText::new(label).size(11.5_f32)).clicked() {
                                                draft.config.wrtc_mode = code.to_string();
                                            }
                                        }
                                    });
                                    ui.add_space(6.0_f32);

                                    ui.horizontal(|ui| {
                                        ui.label(RichText::new("UDP / IP:Порт:").size(12.0_f32).color(p.muted));
                                        ui.add(egui::TextEdit::singleline(&mut draft.config.server_udp).margin(Margin::symmetric(10.0_f32, 7.0_f32)).desired_width(180.0_f32));
                                        ui.add_space(8.0_f32);
                                        ui.label(RichText::new("Воркеры:").size(12.0_f32).color(p.muted));
                                        if ui.small_button("−").clicked() && draft.config.workers > 1 {
                                            draft.config.workers -= 1;
                                        }
                                        ui.label(RichText::new(format!("{}", draft.config.workers)).size(12.5_f32).strong().color(p.text));
                                        if ui.small_button("+").clicked() && draft.config.workers < 36 {
                                            draft.config.workers += 1;
                                        }
                                    });
                                    ui.add_space(6.0_f32);

                                    ui.horizontal(|ui| {
                                        ui.label(RichText::new("Комната / URL:").size(12.0_f32).color(p.muted));
                                        ui.add(egui::TextEdit::singleline(&mut draft.config.room_url).margin(Margin::symmetric(10.0_f32, 7.0_f32)).desired_width(210.0_f32));
                                        ui.add_space(8.0_f32);
                                        ui.label(RichText::new("Пароль:").size(12.0_f32).color(p.muted));
                                        ui.add(
                                            egui::TextEdit::singleline(&mut draft.config.password)
                                                .password(!self.edit_show_pass)
                                                .margin(Margin::symmetric(10.0_f32, 7.0_f32))
                                                .desired_width(130.0_f32),
                                        );
                                        if Self::draw_profile_icon_btn(
                                            ui,
                                            ui.id().with(("edit_pass_eye", &prof.id)),
                                            if self.edit_show_pass { 5 } else { 6 },
                                            p.card,
                                            p.inner,
                                            if self.edit_show_pass { p.accent_bright } else { p.muted },
                                            p.border,
                                            if self.edit_show_pass { "Скрыть пароль" } else { "Показать пароль" },
                                        ).clicked() {
                                            self.edit_show_pass = !self.edit_show_pass;
                                        }
                                    });
                                    ui.add_space(6.0_f32);

                                    ui.horizontal(|ui| {
                                        ui.label(RichText::new("DNS:").size(12.0_f32).color(p.muted));
                                        ui.add(egui::TextEdit::singleline(&mut draft.config.dns).margin(Margin::symmetric(10.0_f32, 7.0_f32)).desired_width(170.0_f32));
                                        ui.add_space(8.0_f32);
                                        ui.checkbox(&mut draft.config.ad_block, "Блок рекламы");
                                        ui.checkbox(&mut draft.config.turn_balance, "Балансировка");
                                    });
                                    ui.add_space(10.0_f32);

                                    ui.horizontal(|ui| {
                                        if ui.add(Self::accent_btn("Сохранить", p.ok, Color32::from_rgb(5, 16, 24), 120.0_f32)).clicked() {
                                            save_edit = Some(draft.clone());
                                        }
                                        if ui.add(Self::accent_btn("Отмена", p.card, p.text, 100.0_f32)).clicked() {
                                            cancel_edit = true;
                                        }
                                    });
                                });
                        }
                    }
                });
        }

        if let Some(prof) = to_edit {
            self.editing_profile_id = Some(prof.id.clone());
            self.editing_draft = Some(prof);
            self.edit_show_pass = false;
        }
        if let Some(updated) = save_edit {
            if let Some(slot) = self.state.profiles.iter_mut().find(|x| x.id == updated.id) {
                *slot = updated.clone();
            }
            if self.state.active_profile_id == updated.id {
                self.state.active_config = updated.config.clone();
            }
            self.editing_profile_id = None;
            self.editing_draft = None;
            self.edit_show_pass = false;
            save_state(&self.state);
            self.show_notice(format!("Профиль «{}» обновлён", updated.name));
        } else if cancel_edit {
            self.editing_profile_id = None;
            self.editing_draft = None;
            self.edit_show_pass = false;
        }

        if let Some(prof) = to_select {
            self.state.active_profile_id = prof.id;
            self.state.active_config = prof.config;
            save_state(&self.state);
            self.show_notice(format!("Активирован: {}", prof.name));
        }
        if let Some((id, name, cfg)) = to_copy {
            let json = export_config_json(&name, &cfg);
            self.copy_to_clipboard(&json, "Конфиг скопирован в буфер");
            self.copied_profile = Some((id, Instant::now()));
        }
        if let Some(id) = to_delete {
            if self.editing_profile_id.as_deref() == Some(&id) {
                self.editing_profile_id = None;
                self.editing_draft = None;
                self.edit_show_pass = false;
            }
            self.state.profiles.retain(|x| x.id != id);
            if self.state.active_profile_id == id {
                self.state.active_profile_id = self.state.profiles.first().map(|x| x.id.clone()).unwrap_or_default();
                if let Some(first) = self.state.profiles.first() {
                    self.state.active_config = first.config.clone();
                }
            }
            save_state(&self.state);
            self.show_notice("Профиль удалён");
        }
    }

    fn ui_server(&mut self, ui: &mut egui::Ui, p: ThemePalette, tel: &core_runner::CoreTelemetry) {
        ui.label(RichText::new("Сервер (VPS)").size(22.0_f32).strong().color(p.text));
        ui.add_space(2.0_f32);

        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("УСТАНОВКА И УПРАВЛЕНИЕ СЕРВЕРОМ").size(12.0_f32).strong().color(p.accent_bright));
            ui.label(RichText::new("Режим / сервис на сервере").size(11.0_f32).color(p.muted));
            ui.horizontal_wrapped(|ui| {
                for (mode_id, mode_lbl) in [
                    ("all", "Всё сразу (DION + Jitsi + SFU)"),
                    ("turn_direct", "TURN (DION :51821)"),
                    ("turn_postgres", "TURN (Jitsi :51823)"),
                    ("sfu", "SFU (Контур.Толк / Jitsi)"),
                ] {
                    let sel = self.state.server.server_mode == mode_id;
                    let btn = egui::Button::new(
                        RichText::new(mode_lbl)
                            .size(11.5_f32)
                            .strong()
                            .color(if sel { Color32::from_rgb(5, 16, 24) } else { p.text }),
                    )
                    .fill(if sel { p.accent } else { p.inner })
                    .stroke(Stroke::new(1.0_f32, if sel { p.accent } else { p.border }))
                    .rounding(Rounding::same(9.0_f32));
                    if ui.add(btn).clicked() {
                        self.state.server.server_mode = mode_id.into();
                        save_state(&self.state);
                    }
                }
            });
            ui.add_space(4.0_f32);
            let col_w = ((ui.available_width() - 12.0_f32) / 2.0_f32).max(140.0_f32);
            ui.horizontal(|ui| {
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("IP / Хост VPS").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.server.ssh_host).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("SSH Порт").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.server.ssh_port).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
            });
            ui.horizontal(|ui| {
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("SSH Логин").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.server.ssh_user).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("Пароль SSH").size(11.0_f32).color(p.muted));
                        ui.horizontal(|ui| {
                            if ui.add(egui::TextEdit::singleline(&mut self.state.server.ssh_pass).password(!self.show_ssh_pass).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 46.0_f32)).changed() {
                                save_state(&self.state);
                            }
                            if Self::draw_profile_icon_btn(
                                ui,
                                ui.id().with("ssh_pass_eye"),
                                if self.show_ssh_pass { 5 } else { 6 },
                                p.inner,
                                p.card,
                                if self.show_ssh_pass { p.accent_bright } else { p.muted },
                                p.border,
                                if self.show_ssh_pass { "Скрыть пароль" } else { "Показать пароль" },
                            ).clicked() {
                                self.show_ssh_pass = !self.show_ssh_pass;
                            }
                        });
                    });
                });
            });
            ui.horizontal(|ui| {
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("Пароль туннеля").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.server.tunnel_password).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        let is_turn_only = self.state.server.server_mode == "turn_direct" || self.state.server.server_mode == "turn_postgres";
                        let room_lbl = if is_turn_only { "Комнаты (для TURN не требуется)" } else { "Комнаты (для SFU)" };
                        ui.label(RichText::new(room_lbl).size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.server.room_url).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
            });
            ui.vertical(|ui| {
                ui.horizontal(|ui| {
                    ui.label(RichText::new("SSH-ключ (PEM, опционально вместо пароля)").size(11.0_f32).color(p.muted));
                    ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                        if ui.small_button("Очистить ключ").clicked() && !self.state.server.ssh_key.is_empty() {
                            self.state.server.ssh_key.clear();
                            save_state(&self.state);
                            self.show_notice("SSH-ключ очищен");
                        }
                        if ui.small_button("Выбрать файл...").clicked() {
                            let sink = Arc::clone(&self.ssh_key_pick);
                            std::thread::spawn(move || {
                                use std::os::windows::process::CommandExt;
                                let ps = "Add-Type -AssemblyName System.Windows.Forms; $d = New-Object System.Windows.Forms.OpenFileDialog; $d.Title = 'Выберите файл SSH-ключа'; $d.Filter = 'SSH Keys (*.pem;*.key;*.ppk;id_*)|*.pem;*.key;*.ppk;id_*|All files (*.*)|*.*'; if ($d.ShowDialog() -eq 'OK') { [Console]::Out.Write($d.FileName) }";
                                let out = std::process::Command::new("powershell")
                                    .args(["-NoProfile", "-STA", "-Command", ps])
                                    .creation_flags(0x08000000)
                                    .output();
                                if let Ok(o) = out {
                                    let path = String::from_utf8_lossy(&o.stdout).trim().to_string();
                                    if !path.is_empty() {
                                        let res = std::fs::read_to_string(&path).map_err(|e| e.to_string());
                                        if let Ok(mut g) = sink.lock() {
                                            *g = Some(res);
                                        }
                                    }
                                }
                            });
                        }
                        if ui.small_button("Вставить ключ из буфера").clicked() {
                            let clip = Self::read_clipboard_text();
                            if clip.contains("PRIVATE KEY") {
                                self.state.server.ssh_key = clip;
                                save_state(&self.state);
                                self.show_notice("SSH-ключ вставлен");
                            } else {
                                self.show_notice("В буфере не найден приватный ключ (-----BEGIN ... PRIVATE KEY-----)");
                            }
                        }
                    });
                });
                if ui.add(egui::TextEdit::multiline(&mut self.state.server.ssh_key).margin(Margin::symmetric(12.0_f32, 8.0_f32)).desired_rows(2).desired_width(ui.available_width() - 4.0_f32).hint_text("-----BEGIN OPENSSH PRIVATE KEY----- ...")).changed() {
                    save_state(&self.state);
                }
            });

            if Self::toggle_switch(ui, &mut self.state.server.deploy_panel, "Установить веб-панель 3x-UI (:8088 с секретным путём)", p) {
                save_state(&self.state);
            }
            ui.horizontal_wrapped(|ui| {
                ui.add_enabled_ui(!tel.deploy_running, |ui| {
                    if ui.add(Self::accent_btn("Установить на VPS", p.ok, Color32::from_rgb(5, 16, 24), 145.0_f32)).clicked() {
                        save_state(&self.state);
                        self.runner.run_server_action(&self.state.server, "deploy");
                    }
                    if ui.add(Self::accent_btn("Статус", p.inner, p.text, 82.0_f32)).clicked() {
                        self.runner.run_server_action(&self.state.server, "status");
                    }
                    if ui.add(Self::accent_btn("Рестарт", p.inner, p.text, 86.0_f32)).clicked() {
                        self.runner.run_server_action(&self.state.server, "restart");
                    }
                    if ui.add(Self::accent_btn("Стоп", p.inner, p.text, 72.0_f32)).clicked() {
                        self.runner.run_server_action(&self.state.server, "stop");
                    }
                    if ui.add(Self::accent_btn("Удалить с VPS", ROSE, Color32::WHITE, 120.0_f32)).clicked() {
                        self.runner.run_server_action(&self.state.server, "uninstall");
                    }
                });
            });
            let st_text = if tel.deploy_status.is_empty() {
                "Статус сервера: Не настроен • VPS готов к подключению"
            } else {
                tel.deploy_status.as_str()
            };
            Frame::none()
                .fill(p.inner)
                .stroke(Stroke::new(1.0_f32, p.border))
                .rounding(Rounding::same(12.0_f32))
                .inner_margin(Margin::symmetric(12.0_f32, 9.0_f32))
                .show(ui, |ui| {
                    ui.label(RichText::new(st_text).size(12.0_f32).color(p.accent_bright));
                });
        });

        if !self.state.server.panel_url.is_empty() {
            ui.add_space(2.0_f32);
            Self::card_frame(p).show(ui, |ui| {
                ui.label(RichText::new("ДАННЫЕ ВЕБ-ПАНЕЛИ (СОХРАНЕНЫ)").size(12.0_f32).strong().color(p.accent_bright));
                ui.label(RichText::new(format!("URL: {}", self.state.server.panel_url)).monospace().size(12.0_f32).color(p.text));
                ui.label(RichText::new(format!("Логин: {}  |  Пароль: {}", self.state.server.panel_user, self.state.server.panel_pass)).monospace().size(12.0_f32).color(p.muted));
                ui.horizontal(|ui| {
                    if ui.add(Self::accent_btn("Открыть в браузере", p.accent, Color32::from_rgb(5, 16, 24), 160.0_f32)).clicked() {
                        let _ = open::that(&self.state.server.panel_url);
                    }
                    if ui.add(Self::accent_btn("Скопировать всё", p.inner, p.text, 140.0_f32)).clicked() {
                        let all = format!(
                            "URL: {}\nЛогин: {}\nПароль: {}",
                            self.state.server.panel_url, self.state.server.panel_user, self.state.server.panel_pass
                        );
                        self.copy_to_clipboard(&all, "Данные панели скопированы");
                    }
                });
            });
        }

        ui.add_space(2.0_f32);
        Self::card_frame(p).show(ui, |ui| {
            ui.horizontal(|ui| {
                ui.label(RichText::new("ЛОГ УСТАНОВКИ И СЕРВЕРА").size(11.0_f32).strong().color(p.muted));
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    if !tel.deploy_logs.is_empty() && ui.small_button("Скопировать лог").clicked() {
                        let txt = tel.deploy_logs.join("\n");
                        self.copy_to_clipboard(&txt, "Лог установки скопирован");
                    }
                });
            });
            egui::ScrollArea::vertical().max_height(210.0_f32).stick_to_bottom(true).show(ui, |ui| {
                ui.set_min_width(ui.available_width());
                if tel.deploy_logs.is_empty() {
                    ui.label(RichText::new("Логи появятся здесь после нажатия «Установить на VPS» или «Статус».").monospace().size(11.0_f32).color(p.muted));
                } else {
                    for l in &tel.deploy_logs {
                        ui.label(RichText::new(l).monospace().size(11.0_f32).color(p.text));
                    }
                }
            });
        });
    }

    fn ui_settings(&mut self, ctx: &egui::Context, ui: &mut egui::Ui, p: ThemePalette) {
        ui.label(RichText::new("Настройки").size(22.0_f32).strong().color(p.text));
        ui.add_space(2.0_f32);

        // Themes Selector Card
        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("ТЕМА ОФОРМЛЕНИЯ").size(12.0_f32).strong().color(p.accent_bright));
            ui.columns(4, |cols| {
                let themes = [
                    AppTheme::CyberObsidian,
                    AppTheme::NordicSlate,
                    AppTheme::EmeraldMatrix,
                    AppTheme::RoyalAmethyst,
                ];
                for (i, th) in themes.iter().enumerate() {
                    let tp = palette(*th);
                    let active = self.state.theme == *th;
                    Frame::none()
                        .fill(tp.card)
                        .stroke(Stroke::new(if active { 2.0_f32 } else { 1.0_f32 }, if active { tp.accent } else { p.border }))
                        .rounding(Rounding::same(12.0_f32))
                        .inner_margin(Margin::same(10.0_f32))
                        .show(&mut cols[i], |ui| {
                            ui.vertical_centered(|ui| {
                                ui.horizontal(|ui| {
                                    let (r1, _) = ui.allocate_exact_size(Vec2::splat(12.0_f32), egui::Sense::hover());
                                    ui.painter().circle_filled(r1.center(), 6.0_f32, tp.accent);
                                    let (r2, _) = ui.allocate_exact_size(Vec2::splat(12.0_f32), egui::Sense::hover());
                                    ui.painter().circle_filled(r2.center(), 6.0_f32, tp.ok);
                                });
                                ui.label(RichText::new(tp.name).size(11.5_f32).strong().color(tp.text));
                                if ui.small_button(if active { "Выбрана" } else { "Применить" }).clicked() {
                                    self.set_theme(ctx, *th);
                                }
                            });
                        });
                }
            });
        });

        ui.add_space(2.0_f32);
        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("ВИД НАВИГАЦИИ").size(12.0_f32).strong().color(p.accent_bright));
            ui.columns(2, |cols| {
                let d_active = self.state.nav_layout == NavLayout::BottomDock;
                if cols[0]
                    .add(Self::accent_btn(
                        "Нижняя панель (Rubber Dock)",
                        if d_active { p.accent } else { p.inner },
                        if d_active { Color32::from_rgb(5, 16, 24) } else { p.text },
                        cols[0].available_width(),
                    ))
                    .clicked()
                    && !d_active
                {
                    self.state.nav_layout = NavLayout::BottomDock;
                    self.nav_init = false;
                    save_state(&self.state);
                    self.show_notice("Включена нижняя панель (Rubber Dock)");
                }
                let s_active = self.state.nav_layout == NavLayout::LeftSidebar;
                if cols[1]
                    .add(Self::accent_btn(
                        "Боковое меню (Sidebar)",
                        if s_active { p.accent } else { p.inner },
                        if s_active { Color32::from_rgb(5, 16, 24) } else { p.text },
                        cols[1].available_width(),
                    ))
                    .clicked()
                    && !s_active
                {
                    self.state.nav_layout = NavLayout::LeftSidebar;
                    self.nav_init = false;
                    save_state(&self.state);
                    self.show_notice("Включено боковое меню");
                }
            });
            ui.add_space(8.0_f32);
            ui.label(RichText::new("РАМКА ОКНА (WINDOWS)").size(11.0_f32).strong().color(p.muted));
            ui.columns(2, |cols| {
                let nat_active = !self.state.custom_window_frame;
                if cols[0]
                    .add(Self::accent_btn(
                        "Системная рамка (рекомендуется)",
                        if nat_active { p.accent } else { p.inner },
                        if nat_active { Color32::from_rgb(5, 16, 24) } else { p.text },
                        cols[0].available_width(),
                    ))
                    .clicked()
                    && !nat_active
                {
                    self.state.custom_window_frame = false;
                    save_state(&self.state);
                    self.show_notice("Системная рамка включена — перезапустите приложение");
                }
                let cus_active = self.state.custom_window_frame;
                if cols[1]
                    .add(Self::accent_btn(
                        "Кастомная рамка (скруглённая)",
                        if cus_active { p.accent } else { p.inner },
                        if cus_active { Color32::from_rgb(5, 16, 24) } else { p.text },
                        cols[1].available_width(),
                    ))
                    .clicked()
                    && !cus_active
                {
                    self.state.custom_window_frame = true;
                    save_state(&self.state);
                    self.show_notice("Кастомная рамка включена — перезапустите приложение");
                }
            });
            ui.label(RichText::new("Смена рамки окна применяется после перезапуска приложения.").size(10.5_f32).color(p.muted));
        });

        ui.add_space(2.0_f32);
        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("НАСТРОЙКИ ПРОКСИ И СЕТИ").size(12.0_f32).strong().color(p.accent_bright));
            let col_w = ((ui.available_width() - 12.0_f32) / 2.0_f32).max(140.0_f32);
            ui.horizontal(|ui| {
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("SOCKS5 адрес").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.socks_addr).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
                ui.allocate_ui(Vec2::new(col_w, 58.0_f32), |ui| {
                    ui.vertical(|ui| {
                        ui.label(RichText::new("HTTP адрес").size(11.0_f32).color(p.muted));
                        if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.http_addr).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(col_w - 4.0_f32)).changed() {
                            save_state(&self.state);
                        }
                    });
                });
            });
            ui.vertical(|ui| {
                ui.label(RichText::new("DNS серверы").size(11.0_f32).color(p.muted));
                if ui.add(egui::TextEdit::singleline(&mut self.state.active_config.dns).margin(Margin::symmetric(12.0_f32, 10.0_f32)).desired_width(ui.available_width() - 4.0_f32)).changed() {
                    save_state(&self.state);
                }
            });
            if Self::toggle_switch(ui, &mut self.state.active_config.ad_block, "Блокировка рекламы (DNS AdBlock)", p) {
                save_state(&self.state);
            }
            if Self::toggle_switch(ui, &mut self.state.active_config.turn_balance, "Балансировка воркеров по TURN-релеям", p) {
                save_state(&self.state);
            }
            if Self::toggle_switch(ui, &mut self.state.auto_new_room_on_start, "Новый звонок при каждом запуске (тест)", p) {
                save_state(&self.state);
            }
            if Self::toggle_switch(ui, &mut self.state.turn_flow_pin, "Умная привязка потоков TURN (тест)", p) {
                save_state(&self.state);
            }
            if Self::toggle_switch(ui, &mut self.state.active_config.insecure_tls, "Игнорировать TLS-ошибки", p) {
                save_state(&self.state);
            }
        });

        ui.add_space(2.0_f32);
        Self::card_frame(p).show(ui, |ui| {
            ui.label(RichText::new("О ПРОЕКТЕ (ПК-ВЕРСИЯ)").size(12.0_f32).strong().color(p.accent_bright));
            ui.label(RichText::new(concat!("WrtcTun PC v", env!("CARGO_PKG_VERSION"))).size(14.5_f32).strong().color(p.text));
            ui.label(
                RichText::new("Интерфейс на Rust (eframe/egui) + Go-ядро (wrtctun-core.exe)\nАвтор: VSd223 (WrtcTun Project) • Лицензия: GNU GPLv3")
                    .size(11.5_f32)
                    .color(p.muted),
            );
            ui.horizontal(|ui| {
                if ui.add(Self::accent_btn("GitHub", p.inner, p.text, 88.0_f32)).clicked() {
                    let _ = open::that("https://github.com/VSd223/WrtcTun");
                }
                if ui.add(Self::accent_btn("Releases", p.inner, p.text, 92.0_f32)).clicked() {
                    let _ = open::that("https://github.com/VSd223/WrtcTun/releases");
                }
                let upd_snap = self.update_state.lock().map(|g| g.clone()).unwrap_or_default();
                let btn_lbl = if upd_snap.checking {
                    "Проверка..."
                } else if upd_snap.pending.is_some() {
                    "Обновить"
                } else {
                    "Проверить обновления"
                };
                let btn_col = if upd_snap.pending.is_some() { p.accent } else { p.inner };
                let txt_col = if upd_snap.pending.is_some() { Color32::from_rgb(5, 16, 24) } else { p.text };
                if ui.add(Self::accent_btn(btn_lbl, btn_col, txt_col, 165.0_f32)).clicked() && !upd_snap.checking {
                    if upd_snap.pending.is_some() {
                        if let Ok(mut st) = self.update_state.lock() {
                            st.show_modal = true;
                        }
                    } else {
                        updater::check_for_update_async(Arc::clone(&self.update_state), true);
                    }
                }
            });
        });
    }

    fn ui_logs(&mut self, ui: &mut egui::Ui, p: ThemePalette, tel: &core_runner::CoreTelemetry) {
        ui.label(RichText::new("Логи ядра").size(22.0_f32).strong().color(p.text));
        ui.add_space(2.0_f32);

        Self::card_frame(p).show(ui, |ui| {
            ui.horizontal(|ui| {
                for (f, lbl, col) in [
                    (LogFilter::All, "ВСЕ", p.text),
                    (LogFilter::Info, "INFO", p.accent_bright),
                    (LogFilter::Warn, "WARN", AMBER),
                    (LogFilter::Error, "ERROR", ROSE),
                ] {
                    let sel = self.log_filter == f;
                    let b = egui::Button::new(RichText::new(lbl).size(11.5_f32).strong().color(if sel { Color32::from_rgb(5, 16, 24) } else { col }))
                        .fill(if sel { col } else { p.inner })
                        .stroke(Stroke::new(1.0_f32, if sel { col } else { p.border }))
                        .rounding(Rounding::same(8.0_f32));
                    if ui.add(b).clicked() {
                        self.log_filter = f;
                    }
                }
                ui.with_layout(Layout::right_to_left(Align::Center), |ui| {
                    if ui.add(Self::accent_btn("Скопировать", p.accent, Color32::from_rgb(5, 16, 24), 106.0_f32)).clicked() {
                        let txt = tel.logs.join("\n");
                        self.copy_to_clipboard(&txt, "Логи скопированы");
                    }
                    if ui.add(Self::accent_btn("Очистить", p.inner, p.text, 88.0_f32)).clicked() {
                        if let Ok(mut t) = self.runner.telemetry.lock() {
                            t.logs.clear();
                        }
                        self.show_notice("Логи очищены");
                    }
                });
            });

            ui.add(egui::TextEdit::singleline(&mut self.log_search).margin(Margin::symmetric(12.0_f32, 9.0_f32)).hint_text("Поиск по логам...").desired_width(ui.available_width() - 4.0_f32));

            let q = self.log_search.trim().to_lowercase();
            let filtered: Vec<(usize, &String)> = tel
                .logs
                .iter()
                .enumerate()
                .filter(|(_, l)| {
                    let upper = l.to_uppercase();
                    let ok_lvl = match self.log_filter {
                        LogFilter::All => true,
                        LogFilter::Info => !upper.contains("WARN") && !upper.contains("ERR") && !upper.contains("ОШИБКА"),
                        LogFilter::Warn => upper.contains("WARN"),
                        LogFilter::Error => upper.contains("ERR") || upper.contains("ОШИБКА"),
                    };
                    ok_lvl && (q.is_empty() || l.to_lowercase().contains(&q))
                })
                .collect();

            Frame::none()
                .fill(p.inner)
                .stroke(Stroke::new(1.0_f32, p.border))
                .rounding(Rounding::same(12.0_f32))
                .inner_margin(Margin::same(12.0_f32))
                .show(ui, |ui| {
                    ui.set_min_size(Vec2::new(ui.available_width(), 380.0_f32));
                    egui::ScrollArea::vertical().min_scrolled_height(380.0_f32).max_height(430.0_f32).stick_to_bottom(true).show(ui, |ui| {
                        ui.set_min_width(ui.available_width());
                        if filtered.is_empty() {
                            ui.label(RichText::new("Логов пока нет — подключите туннель для просмотра событий ядра.").monospace().size(12.0_f32).color(p.muted));
                        } else {
                            for (idx, l) in filtered {
                                let upper = l.to_uppercase();
                                let col = if l.contains("[AUTO-HEAL]") || l.contains("Ссылка не валидна") {
                                    p.muted
                                } else if upper.contains("ERR") || upper.contains("ОШИБКА") {
                                    ROSE
                                } else if upper.contains("WARN") {
                                    AMBER
                                } else if upper.contains("[PROXY]") || upper.contains("[CORE]") {
                                    p.accent_bright
                                } else {
                                    p.text
                                };
                                ui.horizontal(|ui| {
                                    ui.label(RichText::new(format!("{:>3}", idx + 1)).monospace().size(11.5_f32).color(p.muted));
                                    ui.label(RichText::new(l).monospace().size(11.5_f32).color(col));
                                });
                            }
                        }
                    });
                });
        });
    }
}

#[cfg(windows)]
fn apply_win_titlebar_theme(topbar: Color32, custom_frame: bool) {
    #[link(name = "user32")]
    extern "system" {
        fn GetActiveWindow() -> isize;
        fn GetForegroundWindow() -> isize;
    }
    #[link(name = "dwmapi")]
    extern "system" {
        fn DwmSetWindowAttribute(hwnd: isize, dw_attribute: u32, pv_attribute: *const u32, cb_attribute: u32) -> i32;
    }
    unsafe {
        let mut hwnd = GetActiveWindow();
        if hwnd == 0 {
            hwnd = GetForegroundWindow();
        }
        if hwnd != 0 {
            if custom_frame {
                let pref: u32 = 2; // DWMWCP_ROUND
                let _ = DwmSetWindowAttribute(hwnd, 33, &pref as *const u32, 4);
            } else {
                let dark: u32 = 1; // DWMWA_USE_IMMERSIVE_DARK_MODE
                let _ = DwmSetWindowAttribute(hwnd, 20, &dark as *const u32, 4);
                let colorref: u32 = ((topbar.b() as u32) << 16) | ((topbar.g() as u32) << 8) | (topbar.r() as u32);
                let _ = DwmSetWindowAttribute(hwnd, 35, &colorref as *const u32, 4); // DWMWA_CAPTION_COLOR
            }
        }
    }
}

fn load_app_icon() -> Option<egui::IconData> {
    let bytes = include_bytes!("../assets/icon.png");
    let img = image::load_from_memory(bytes).ok()?.into_rgba8();
    let (width, height) = img.dimensions();
    let mut rgba = img.into_raw();
    let w = width as f32;
    let h = height as f32;
    let cx = w * 0.5_f32;
    let cy = h * 0.5_f32;
    let rad = (w.min(h) * 0.5_f32) - 4.0_f32;
    for py in 0..height {
        for px in 0..width {
            let dx = px as f32 + 0.5_f32 - cx;
            let dy = py as f32 + 0.5_f32 - cy;
            let dist = (dx * dx + dy * dy).sqrt();
            let idx = ((py * width + px) * 4) as usize;
            if dist > rad {
                let fade = (1.0_f32 - (dist - rad) / 4.0_f32).clamp(0.0_f32, 1.0_f32);
                rgba[idx + 3] = (rgba[idx + 3] as f32 * fade) as u8;
            }
        }
    }
    Some(egui::IconData { rgba, width, height })
}

fn main() -> eframe::Result<()> {
    let custom_frame = models::load_state().custom_window_frame;
    let mut viewport = egui::ViewportBuilder::default()
        .with_inner_size([880.0_f32, 660.0_f32])
        .with_min_inner_size([620.0_f32, 460.0_f32])
        .with_resizable(true)
        .with_decorations(!custom_frame)
        .with_transparent(custom_frame);
    if let Some(icon) = load_app_icon() {
        viewport = viewport.with_icon(std::sync::Arc::new(icon));
    }
    let options = eframe::NativeOptions {
        viewport,
        multisampling: 4,
        ..Default::default()
    };
    eframe::run_native(
        "WrtcTun",
        options,
        Box::new(|cc| Ok(Box::new(WrtcTunPcApp::new(cc)))),
    )
}
