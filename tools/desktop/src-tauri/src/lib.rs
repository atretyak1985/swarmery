//! The Tauri binding over `swarmery-desktop-core` (plan specs/097-desktop-app).
//!
//! Everything this file decides is delegated to `core`: where the daemon is,
//! which state the app is in, which URL the window may show, whether a bridge
//! message is valid, what the tray shows. This file only wires those answers
//! to the window, the tray, notifications and the bundled `ui/` screens.

use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::{Arc, Mutex, RwLock};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde::Serialize;
use swarmery_desktop_core as core;
use tauri::image::Image;
use tauri::ipc::CapabilityBuilder;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::webview::NewWindowResponse;
use tauri::{AppHandle, Emitter, Manager, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;

use core::bridge::{self, NotifyRequest};
use core::locale::{self, Locale};
use core::settings::Settings;
use core::state::{AppState, Event, Machine};
use core::target::{DaemonTarget, Runner, SystemRunner};
use core::tray::TrayTracker;
use core::unlock::{decide_navigation, GateNext, GateStart, NavDecision, UnlockGate, UnlockUrl};

const MAIN: &str = "main";
const TRAY_ID: &str = "swarmery";
/// The event the bundled screens listen to.
const UI_STATE_EVENT: &str = "swarmery://ui-state";

struct Inner {
    machine: Machine,
    target: Option<DaemonTarget>,
    settings: Settings,
    settings_path: PathBuf,
    system_locale: Option<String>,
    gate: UnlockGate,
    tray: TrayTracker,
    update: Option<core::update::UpdateInfo>,
    install_log: Vec<String>,
    /// Notification id → route its click opens.
    notification_routes: HashMap<i32, String>,
    keepalive: Option<std::process::Child>,
}

struct Shell {
    inner: Mutex<Inner>,
    /// The daemon origin the window may show; read by the navigation hook.
    origin: Arc<RwLock<String>>,
    runner: SystemRunner,
    http: core::http::UreqHttp,
    version: String,
    port: u16,
}

impl Shell {
    fn locale(&self) -> Locale {
        let inner = self.inner.lock().unwrap();
        locale::resolve(inner.settings.locale.as_deref(), inner.system_locale.as_deref())
    }

    fn state(&self) -> AppState {
        self.inner.lock().unwrap().machine.state().clone()
    }

    fn apply(&self, app: &AppHandle, event: Event) -> AppState {
        let next = {
            let mut inner = self.inner.lock().unwrap();
            let _ = inner.machine.on(event);
            inner.machine.state().clone()
        };
        if next.screen().is_some() {
            show_screen(app);
        }
        let _ = app.emit_to(MAIN, UI_STATE_EVENT, ());
        next
    }

    fn target(&self) -> Option<DaemonTarget> {
        self.inner.lock().unwrap().target.clone()
    }

    fn save_settings(&self) {
        let inner = self.inner.lock().unwrap();
        let _ = inner.settings.save(&inner.settings_path);
    }
}

fn now_secs() -> u64 {
    SystemTime::now().duration_since(UNIX_EPOCH).map(|d| d.as_secs()).unwrap_or(0)
}

fn shell(app: &AppHandle) -> tauri::State<'_, Shell> {
    app.state::<Shell>()
}

fn main_window(app: &AppHandle) -> Option<WebviewWindow> {
    app.get_webview_window(MAIN)
}

fn show_window(app: &AppHandle) {
    if let Some(w) = main_window(app) {
        let _ = w.unminimize();
        let _ = w.show();
        let _ = w.set_focus();
    }
}

/// Put the bundled status screen in the window (unless it is already there).
fn show_screen(app: &AppHandle) {
    let Some(w) = main_window(app) else { return };
    let on_app = w.url().map(|u| core::unlock::is_app_url(u.as_str())).unwrap_or(false);
    if !on_app {
        let url = if cfg!(windows) { "http://tauri.localhost/index.html" } else { "tauri://localhost/index.html" };
        if let Ok(u) = Url::parse(url) {
            let _ = w.navigate(u);
        }
    }
}

// ───────────────────────── start-up flow ─────────────────────────

/// Find the target (Windows: the WSL distro), probe it and move on to the
/// dashboard or a status screen. Runs off the main thread.
fn start(app: AppHandle) {
    std::thread::spawn(move || {
        let sh = shell(&app);
        let _ = sh.apply(&app, Event::Retry);
        if sh.target().is_none() && !resolve_target(&app) {
            return;
        }
        let Some(target) = sh.target() else { return };
        let probe = core::probe::probe(&target, &sh.runner, &sh.http);
        if let AppState::Unlocking = sh.apply(&app, Event::Probed(probe)) {
            unlock(&app, "/", true);
        }
    });
}

#[cfg(not(windows))]
fn resolve_target(app: &AppHandle) -> bool {
    let sh = shell(app);
    let home = app.path().home_dir().unwrap_or_else(|_| PathBuf::from("."));
    sh.inner.lock().unwrap().target = Some(DaemonTarget::local(home, sh.port));
    true
}

#[cfg(windows)]
fn resolve_target(app: &AppHandle) -> bool {
    use core::wsl::{choose, lookup, DistroPick, WslLookup};
    let sh = shell(app);
    let usable = match lookup(&sh.runner) {
        WslLookup::Missing => {
            sh.apply(app, Event::WslMissing);
            return false;
        }
        WslLookup::Found(names) => names,
    };
    let with_daemon: Vec<String> = usable
        .iter()
        .filter(|d| core::probe::is_installed(&DaemonTarget::wsl(d.as_str(), sh.port), &sh.runner))
        .cloned()
        .collect();
    let saved = sh.inner.lock().unwrap().settings.wsl_distro.clone();
    match choose(saved.as_deref(), &usable, &with_daemon) {
        DistroPick::Use(name) => {
            set_distro(app, &name);
            true
        }
        DistroPick::Ask(list) => {
            sh.apply(app, Event::DistroUndetermined(list));
            false
        }
    }
}

/// Remember `name`, point the target at it and (re)start the keep-alive child.
#[allow(dead_code)]
fn set_distro(app: &AppHandle, name: &str) {
    let sh = shell(app);
    let target = DaemonTarget::wsl(name, sh.port);
    let child = target.keepalive_cmd().and_then(|c| SystemRunner::spawn_detached(&c).ok());
    {
        let mut inner = sh.inner.lock().unwrap();
        if let Some(mut old) = inner.keepalive.take() {
            let _ = old.kill();
            let _ = old.wait();
        }
        inner.keepalive = child;
        inner.target = Some(target);
        inner.settings.wsl_distro = Some(name.to_string());
    }
    sh.save_settings();
}

/// Ask the daemon for an unlock URL and load `route` with it (AD-2, AD-5).
/// `first` is the start-up unlock; otherwise a re-unlock of an open window.
/// Returns whether the window got a fresh unlock URL.
fn unlock(app: &AppHandle, route: &str, first: bool) -> bool {
    let sh = shell(app);
    let Some(target) = sh.target() else { return false };
    let out = sh.runner.run(&target.open_print_cmd());
    let accepted = if out.ok() { UnlockUrl::accept(&out.stdout, &target.origin()) } else { None };
    let reason = core::install::tail(&out.stderr, 1);
    drop(out);
    match accepted {
        Some(url) => {
            *sh.origin.write().unwrap() = target.origin();
            let _ = app.add_capability(dashboard_capability(&target.origin()));
            let loaded = match (main_window(app), Url::parse(&url.at(route))) {
                (Some(w), Ok(u)) => w.navigate(u).is_ok(),
                _ => false,
            };
            if loaded {
                let _ = sh.apply(app, Event::Unlocked);
            }
            loaded
        }
        None => {
            if first {
                let _ = sh.apply(app, Event::UnlockFailed(reason));
            }
            false
        }
    }
}

/// The capability that lets exactly the daemon's origin use the bridge (AD-4).
fn dashboard_capability(origin: &str) -> CapabilityBuilder {
    CapabilityBuilder::new("dashboard")
        .remote(format!("{origin}/*"))
        .window(MAIN)
        .permission("core:event:allow-listen")
        .permission("core:event:allow-unlisten")
        // The page's own title-bar strip (data-tauri-drag-region) moves the
        // window and zooms it on a double click.
        .permission("core:window:allow-start-dragging")
        .permission("core:window:allow-internal-toggle-maximize")
}

/// A `dashboard_locked` signal: one re-unlock at a time, extra signals merged,
/// three failures in 60 s → "daemon down" (data-model.md).
fn relock(app: AppHandle) {
    std::thread::spawn(move || {
        let sh = shell(&app);
        if sh.inner.lock().unwrap().gate.signal() == GateStart::Merged {
            return;
        }
        loop {
            let origin = sh.origin.read().unwrap().clone();
            let route = main_window(&app)
                .and_then(|w| w.url().ok())
                .map(|u| core::unlock::route_of(u.as_str(), &origin))
                .unwrap_or_else(|| "/".into());
            let ok = unlock(&app, &route, false);
            let next = sh.inner.lock().unwrap().gate.finished(ok, now_secs());
            match next {
                GateNext::Idle => return,
                GateNext::RunAgain => continue,
                GateNext::GiveUp => {
                    let _ = sh.apply(&app, Event::UnlockGaveUp("unlock".into()));
                    return;
                }
            }
        }
    });
}

// ───────────────────────── commands from the page ─────────────────────────

fn from_daemon(webview: &tauri::Webview, sh: &Shell) -> bool {
    let origin = sh.origin.read().unwrap().clone();
    webview.url().map(|u| !origin.is_empty() && core::unlock::same_origin(u.as_str(), &origin)).unwrap_or(false)
}

fn from_app(webview: &tauri::Webview) -> bool {
    webview.url().map(|u| core::unlock::is_app_url(u.as_str())).unwrap_or(false)
}

/// Stable positive id for a notification tag (a repeated tag replaces).
fn notification_id(tag: &str) -> i32 {
    let mut h: u32 = 2_166_136_261;
    for b in tag.bytes() {
        h = (h ^ u32::from(b)).wrapping_mul(16_777_619);
    }
    (h & 0x7fff_ffff) as i32
}

#[tauri::command]
fn notify(webview: tauri::Webview, app: AppHandle, tag: String, title: String, body: Option<String>, route: String) {
    let sh = shell(&app);
    let req = NotifyRequest { tag, title, body: body.unwrap_or_default(), route };
    if !from_daemon(&webview, &sh) || !req.valid() {
        return;
    }
    // FR-17: only while the window is hidden.
    if let Some(w) = main_window(&app) {
        let visible = w.is_visible().unwrap_or(false) && !w.is_minimized().unwrap_or(false);
        if visible && w.is_focused().unwrap_or(false) {
            return;
        }
    }
    let id = notification_id(&req.tag);
    sh.inner.lock().unwrap().notification_routes.insert(id, req.route.clone());
    let _ = app.notification().builder().id(id).title(&req.title).body(&req.body).show();
}

#[tauri::command]
fn close_notification(webview: tauri::Webview, app: AppHandle, tag: String) {
    let sh = shell(&app);
    if !from_daemon(&webview, &sh) || !bridge::valid_tag(&tag) {
        return;
    }
    let id = notification_id(&tag);
    sh.inner.lock().unwrap().notification_routes.remove(&id);
    let _ = app.notification().remove_active(vec![id]);
}

#[tauri::command]
fn dashboard_locked(webview: tauri::Webview, app: AppHandle) {
    let sh = shell(&app);
    if from_daemon(&webview, &sh) && matches!(sh.state(), AppState::Dashboard) {
        relock(app.clone());
    }
}

#[tauri::command]
fn set_locale(webview: tauri::Webview, app: AppHandle, locale: String) {
    let sh = shell(&app);
    if !from_daemon(&webview, &sh) || !bridge::valid_locale(&locale) {
        return;
    }
    sh.inner.lock().unwrap().settings.locale = Some(locale);
    sh.save_settings();
    refresh_tray(&app);
}

/// The page draws its own background up to the window's top edge and leaves room
/// for the traffic lights: let it under the title bar. Asked for by the page, so
/// a dashboard that does not know this command keeps the system title bar.
/// Returns whether the title bar is now an overlay (macOS only).
#[tauri::command]
fn overlay_titlebar(webview: tauri::Webview, app: AppHandle) -> bool {
    if !cfg!(target_os = "macos") || !from_daemon(&webview, &shell(&app)) {
        return false;
    }
    main_window(&app).is_some_and(|w| w.set_title_bar_style(tauri::TitleBarStyle::Overlay).is_ok())
}

// ───────────────────────── commands from the bundled screens ─────────────────────────

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
struct UiState {
    screen: Option<&'static str>,
    state: AppState,
    locale: Locale,
    strings: &'static std::collections::BTreeMap<String, String>,
    log: Vec<String>,
    origin: String,
}

#[tauri::command]
fn ui_state(webview: tauri::Webview, app: AppHandle) -> Option<UiState> {
    if !from_app(&webview) {
        return None;
    }
    let sh = shell(&app);
    let loc = sh.locale();
    let inner = sh.inner.lock().unwrap();
    let state = inner.machine.state().clone();
    Some(UiState {
        screen: state.screen(),
        state,
        locale: loc,
        strings: locale::all(loc),
        log: inner.install_log.clone(),
        origin: format!("http://127.0.0.1:{}", sh.port),
    })
}

#[tauri::command]
fn ui_retry(webview: tauri::Webview, app: AppHandle) {
    if from_app(&webview) {
        start(app);
    }
}

#[tauri::command]
fn ui_install(webview: tauri::Webview, app: AppHandle) {
    if !from_app(&webview) {
        return;
    }
    let sh = shell(&app);
    if !matches!(sh.state(), AppState::DaemonMissing | AppState::InstallFailed { .. }) {
        return;
    }
    let _ = sh.apply(&app, Event::InstallRequested);
    sh.inner.lock().unwrap().install_log.clear();
    std::thread::spawn(move || {
        let sh = shell(&app);
        let Some(target) = sh.target() else { return };
        let app2 = app.clone();
        let mut on_line = |line: &str| {
            let sh = shell(&app2);
            let mut inner = sh.inner.lock().unwrap();
            inner.install_log.push(line.to_string());
            let n = inner.install_log.len();
            if n > 400 {
                inner.install_log.drain(..n - 400);
            }
            drop(inner);
            let _ = app2.emit_to(MAIN, UI_STATE_EVENT, ());
        };
        let result = core::install::run_install(&target, &sh.runner, &sh.http, &mut on_line, core::install::HEALTH_WAIT);
        match result {
            Ok(()) => {
                let _ = sh.apply(&app, Event::InstallSucceeded);
                start(app.clone());
            }
            Err(core::install::InstallError::AlreadyInstalled) => {
                let _ = sh.apply(&app, Event::InstallSucceeded);
                start(app.clone());
            }
            Err(core::install::InstallError::Failed(cause, detail)) => {
                let _ = sh.apply(&app, Event::InstallFailed(cause, detail));
            }
        }
    });
}

#[tauri::command]
fn ui_choose_distro(webview: tauri::Webview, app: AppHandle, name: String) {
    if !from_app(&webview) {
        return;
    }
    let sh = shell(&app);
    let offered = match sh.state() {
        AppState::DistroChoice { distros } => distros.contains(&name),
        _ => false,
    };
    if !offered {
        return;
    }
    set_distro(&app, &name);
    let _ = sh.apply(&app, Event::DistroChosen);
    start(app.clone());
}

// ───────────────────────── tray ─────────────────────────

fn tray_menu(app: &AppHandle) -> tauri::Result<Menu<tauri::Wry>> {
    let sh = shell(app);
    let loc = sh.locale();
    let (state, update) = {
        let inner = sh.inner.lock().unwrap();
        (inner.tray.state().clone(), inner.update.clone())
    };
    let status = match state.daemon {
        core::tray::DaemonHealth::Down => locale::t(loc, "tray.daemonDown"),
        _ if state.count == 0 => locale::t(loc, "tray.needsYouNone"),
        _ => locale::tf(loc, "tray.needsYou", &[("count", &state.count.to_string())]),
    };
    let menu = Menu::new(app)?;
    menu.append(&MenuItem::with_id(app, "status", status, true, None::<&str>)?)?;
    menu.append(&MenuItem::with_id(app, "open", locale::t(loc, "tray.open"), true, None::<&str>)?)?;
    if let Some(info) = update {
        let text = locale::tf(loc, "tray.update", &[("version", &info.latest)]);
        menu.append(&MenuItem::with_id(app, "update", text, true, None::<&str>)?)?;
    }
    if cfg!(windows) {
        menu.append(&MenuItem::with_id(app, "distro", locale::t(loc, "tray.chooseDistro"), true, None::<&str>)?)?;
    }
    menu.append(&PredefinedMenuItem::separator(app)?)?;
    menu.append(&MenuItem::with_id(app, "quit", locale::t(loc, "tray.quit"), true, None::<&str>)?)?;
    Ok(menu)
}

fn tray_icon_image(state: &core::tray::TrayState) -> Image<'static> {
    const SIZE: u32 = 32;
    Image::new_owned(core::tray::render_icon(state, SIZE), SIZE, SIZE)
}

fn refresh_tray(app: &AppHandle) {
    let Some(tray) = app.tray_by_id(TRAY_ID) else { return };
    let state = shell(app).inner.lock().unwrap().tray.state().clone();
    let _ = tray.set_icon(Some(tray_icon_image(&state)));
    if let Ok(menu) = tray_menu(app) {
        let _ = tray.set_menu(Some(menu));
    }
    let loc = shell(app).locale();
    let _ = tray.set_tooltip(Some(format!("{} — {}", locale::t(loc, "app.title"), state.count)));
}

/// Open the window on `route` (the dashboard is shown; else just the window).
fn open_route(app: &AppHandle, route: &str) {
    show_window(app);
    if !bridge::valid_route(route) {
        return;
    }
    if matches!(shell(app).state(), AppState::Dashboard) {
        let payload = serde_json::json!({ "route": route });
        debug_assert!(!bridge::carries_secret(&payload.to_string()));
        let _ = app.emit_to(MAIN, bridge::NAVIGATE_EVENT, payload);
    }
}

fn quit(app: &AppHandle) {
    let sh = shell(app);
    if cfg!(windows) {
        let loc = sh.locale();
        let confirmed = app
            .dialog()
            .message(locale::t(loc, "quit.windows.body"))
            .title(locale::t(loc, "quit.windows.title"))
            .buttons(MessageDialogButtons::OkCancelCustom(
                locale::t(loc, "quit.windows.confirm"),
                locale::t(loc, "quit.windows.cancel"),
            ))
            .blocking_show();
        if !confirmed {
            return;
        }
    }
    let _ = sh.apply(app, Event::Quit);
    if let Some(mut child) = sh.inner.lock().unwrap().keepalive.take() {
        let _ = child.kill();
        let _ = child.wait();
    }
    app.exit(0);
}

fn build_tray(app: &AppHandle) -> tauri::Result<()> {
    let state = shell(app).inner.lock().unwrap().tray.state().clone();
    TrayIconBuilder::with_id(TRAY_ID)
        .icon(tray_icon_image(&state))
        .menu(&tray_menu(app)?)
        .show_menu_on_left_click(false)
        .on_menu_event(|app, event| match event.id().as_ref() {
            "open" => open_route(app, "/"),
            "status" => open_route(app, "/needs-you"),
            "update" => {
                let url = shell(app).inner.lock().unwrap().update.as_ref().map(|u| u.url.clone());
                if let Some(url) = url {
                    let _ = app.opener().open_url(url, None::<&str>);
                }
            }
            "distro" => {
                let app = app.clone();
                std::thread::spawn(move || {
                    let sh = shell(&app);
                    sh.inner.lock().unwrap().settings.wsl_distro = None;
                    sh.inner.lock().unwrap().target = None;
                    sh.save_settings();
                    show_window(&app);
                    let _ = sh.apply(&app, Event::DistroChosen);
                    start(app.clone());
                });
            }
            "quit" => {
                let app = app.clone();
                std::thread::spawn(move || quit(&app));
            }
            _ => {}
        })
        .on_tray_icon_event(|tray, event| {
            if let TrayIconEvent::Click { button: MouseButton::Left, button_state: MouseButtonState::Up, .. } = event {
                open_route(tray.app_handle(), "/needs-you");
            }
        })
        .build(app)?;
    Ok(())
}

/// Poll `/api/needs-you` every 5 s; check for a new release at start and daily.
fn background(app: AppHandle) {
    std::thread::spawn(move_update_checker(app.clone()));
    std::thread::spawn(move || loop {
        let sh = shell(&app);
        if let Some(target) = sh.target() {
            let snap = core::tray::poll(&target.origin(), &sh.http);
            let changed = {
                let mut inner = sh.inner.lock().unwrap();
                let before = inner.tray.state().clone();
                inner.tray.observe(snap);
                *inner.tray.state() != before
            };
            if changed {
                refresh_tray(&app);
            }
        }
        std::thread::sleep(core::tray::POLL_INTERVAL);
    });
}

fn move_update_checker(app: AppHandle) -> impl FnOnce() + Send + 'static {
    move || {
        let mut first = true;
        loop {
            let sh = shell(&app);
            let due = first || {
                let inner = sh.inner.lock().unwrap();
                core::update::check_due(inner.settings.last_update_check.as_deref(), now_secs())
            };
            if due {
                let hint = core::update::check(&sh.version, &sh.http);
                {
                    let mut inner = sh.inner.lock().unwrap();
                    inner.update = hint;
                    inner.settings.last_update_check = Some(core::time::format_rfc3339(now_secs()));
                }
                sh.save_settings();
                refresh_tray(&app);
            }
            first = false;
            std::thread::sleep(Duration::from_secs(3600));
        }
    }
}

// ───────────────────────── entry point ─────────────────────────

pub fn run() {
    let port = core::target::port_from_env(std::env::var("SWARMERY_PORT").ok().as_deref());
    tauri::Builder::default()
        .plugin(tauri_plugin_notification::init())
        .plugin(tauri_plugin_opener::init())
        .plugin(tauri_plugin_dialog::init())
        .invoke_handler(tauri::generate_handler![
            notify,
            close_notification,
            dashboard_locked,
            set_locale,
            overlay_titlebar,
            ui_state,
            ui_retry,
            ui_install,
            ui_choose_distro
        ])
        .setup(move |app| {
            let handle = app.handle().clone();
            let settings_path = app
                .path()
                .app_config_dir()
                .unwrap_or_else(|_| PathBuf::from("."))
                .join(core::settings::FILE_NAME);
            let settings = Settings::load(&settings_path);
            let version = app.package_info().version.to_string();
            let origin = Arc::new(RwLock::new(String::new()));
            app.manage(Shell {
                inner: Mutex::new(Inner {
                    machine: Machine::default(),
                    target: None,
                    settings,
                    settings_path,
                    system_locale: sys_locale::get_locale(),
                    gate: UnlockGate::default(),
                    tray: TrayTracker::default(),
                    update: None,
                    install_log: Vec::new(),
                    notification_routes: HashMap::new(),
                    keepalive: None,
                }),
                origin: origin.clone(),
                runner: SystemRunner,
                http: core::http::UreqHttp::new(&version),
                version,
                port,
            });

            let nav_origin = origin.clone();
            let nav_app = handle.clone();
            let popup_app = handle.clone();
            let window = WebviewWindowBuilder::new(app, MAIN, WebviewUrl::App("index.html".into()));
            // The title would be drawn over the page once the bar is an overlay.
            #[cfg(target_os = "macos")]
            let window = window.hidden_title(true);
            window
                .title("Swarmery")
                .inner_size(1360.0, 880.0)
                .min_inner_size(900.0, 600.0)
                .on_navigation(move |url| {
                    let origin = nav_origin.read().unwrap().clone();
                    match decide_navigation(url.as_str(), &origin) {
                        NavDecision::Allow => true,
                        NavDecision::OpenExternal => {
                            let _ = nav_app.opener().open_url(url.as_str(), None::<&str>);
                            false
                        }
                        NavDecision::Deny => false,
                    }
                })
                .on_new_window(move |url, _features| {
                    // window.open / target=_blank: never a second window here.
                    if let NavDecision::OpenExternal | NavDecision::Allow = decide_navigation(url.as_str(), "") {
                        if url.scheme() == "http" || url.scheme() == "https" {
                            let _ = popup_app.opener().open_url(url.as_str(), None::<&str>);
                        }
                    }
                    NewWindowResponse::Deny
                })
                .build()?;

            // A click on a notification opens the window on its route (FR-18).
            let action_app = handle.clone();
            let _ = app.notification().on_action(move |performed| {
                let id = performed.notification().map(|n| n.id());
                let route = id
                    .and_then(|id| shell(&action_app).inner.lock().unwrap().notification_routes.get(&id).cloned())
                    .unwrap_or_else(|| "/needs-you".into());
                open_route(&action_app, &route);
            });

            build_tray(&handle)?;
            background(handle.clone());
            start(handle);
            Ok(())
        })
        .on_window_event(|window, event| {
            // Closing the window keeps the app (and the daemon) in the tray.
            if let WindowEvent::CloseRequested { api, .. } = event {
                api.prevent_close();
                let _ = window.hide();
            }
        })
        .build(tauri::generate_context!())
        .expect("error while building the swarmery desktop app")
        .run(|_app, event| {
            if let tauri::RunEvent::ExitRequested { code: None, api, .. } = event {
                api.prevent_exit();
            }
        });
}
