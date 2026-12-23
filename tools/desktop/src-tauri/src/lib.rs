//! The Tauri binding over `swarmery-desktop-core` (plan specs/097-desktop-app).
//!
//! Everything this file decides is delegated to `core`: where the daemon is,
//! which state the app is in, which URL the window may show, whether a bridge
//! message is valid, what the tray shows. This file only wires those answers
//! to the window, the tray, notifications and the bundled `ui/` screens.

use std::collections::HashMap;
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex, RwLock};
use std::time::{Duration, SystemTime, UNIX_EPOCH};

use serde::Serialize;
use swarmery_desktop_core as core;
use tauri::image::Image;
use tauri::ipc::CapabilityBuilder;
use tauri::menu::{Menu, MenuItem, PredefinedMenuItem};
use tauri::tray::{MouseButton, MouseButtonState, TrayIconBuilder, TrayIconEvent};
use tauri::webview::{NewWindowResponse, PageLoadEvent};
use tauri::{AppHandle, Emitter, Manager, Url, WebviewUrl, WebviewWindow, WebviewWindowBuilder, WindowEvent};
use tauri_plugin_dialog::{DialogExt, MessageDialogButtons, MessageDialogKind};
use tauri_plugin_notification::NotificationExt;
use tauri_plugin_opener::OpenerExt;
use tauri_plugin_updater::UpdaterExt;

use core::bridge::{self, NotifyRequest};
use core::locale::{self, Locale};
use core::settings::Settings;
use core::state::{AppState, Event, Machine};
use core::target::{DaemonTarget, Runner, SystemRunner};
use core::tray::TrayTracker;
use core::unlock::{decide_navigation, GateNext, GateStart, NavDecision, UnlockGate, UnlockUrl};
use core::update::{AppAction, DaemonUpdateState, Part, Releases, UpdateCause, UpdateError, UpdateStatus};

mod commands;
#[cfg(target_os = "macos")]
mod window_buttons;
#[cfg(test)]
mod acl_tests;

const MAIN: &str = "main";
const TRAY_ID: &str = "swarmery";
/// The event the bundled screens listen to.
const UI_STATE_EVENT: &str = "swarmery://ui-state";
/// Tells the dashboard to read `update_status` again; carries no data.
const UPDATES_EVENT: &str = "swarmery://updates";
/// Upper bound for downloading one app update.
const DOWNLOAD_TIMEOUT: Duration = Duration::from_secs(30 * 60);

struct Inner {
    machine: Machine,
    target: Option<DaemonTarget>,
    settings: Settings,
    settings_path: PathBuf,
    system_locale: Option<String>,
    gate: UnlockGate,
    tray: TrayTracker,
    /// The newest releases, from the last check that succeeded.
    releases: Releases,
    check_failed: bool,
    /// The last probe of the daemon: which build runs.
    probe: core::probe::DaemonProbe,
    /// The update in progress (its confirmation dialog included).
    busy: Option<Part>,
    progress: Option<u8>,
    update_error: Option<UpdateError>,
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
    /// This build can replace itself (`can_self_update`).
    self_update: bool,
    port: u16,
    /// The page draws the window buttons and the system's are hidden (macOS).
    own_buttons: AtomicBool,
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
        sh.inner.lock().unwrap().probe = probe.clone();
        refresh_tray(&app);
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
            if let Err(e) = app.add_capability(dashboard_capability(&target.origin())) {
                eprintln!("swarmery-desktop: the dashboard cannot reach the app: {e}");
            }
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
    let capability = CapabilityBuilder::new("dashboard")
        .local(false)
        .remote(format!("{origin}/*"))
        .window(MAIN)
        .permission("core:event:allow-listen")
        .permission("core:event:allow-unlisten")
        // The page's own title-bar strip (data-tauri-drag-region) moves the
        // window and zooms it on a double click.
        .permission("core:window:allow-start-dragging")
        .permission("core:window:allow-internal-toggle-maximize");
    commands::DASHBOARD.iter().fold(capability, |c, command| c.permission(commands::permission(command)))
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

/// The versions and what can be updated; asks the daemon which build it is.
#[tauri::command(async)]
fn update_status(webview: tauri::Webview, app: AppHandle) -> Option<UpdateStatus> {
    let sh = shell(&app);
    if !from_daemon(&webview, &sh) {
        return None;
    }
    probe_daemon(&app);
    Some(current_status(&sh))
}

/// Read the releases list now.
#[tauri::command(async)]
fn update_check(webview: tauri::Webview, app: AppHandle) -> Option<UpdateStatus> {
    let sh = shell(&app);
    if !from_daemon(&webview, &sh) {
        return None;
    }
    check_releases(&app);
    probe_daemon(&app);
    Some(current_status(&sh))
}

/// Ask for an update. The page only asks: the native dialog decides.
#[tauri::command]
fn update_app(webview: tauri::Webview, app: AppHandle) {
    if from_daemon(&webview, &shell(&app)) {
        start_app_update(app);
    }
}

#[tauri::command]
fn update_daemon(webview: tauri::Webview, app: AppHandle) {
    if from_daemon(&webview, &shell(&app)) {
        start_daemon_update(app);
    }
}

// ───────────────────────── updates ─────────────────────────

/// Only a release build with the updater's public key can replace itself
/// (tauri.conf.json, plugins.updater.pubkey; README.md, "Updates").
fn can_self_update(app: &AppHandle) -> bool {
    let key = app.config().plugins.0.get("updater").and_then(|u| u.get("pubkey")).and_then(|k| k.as_str());
    !cfg!(debug_assertions) && key.is_some_and(|k| !k.trim().is_empty())
}

fn current_status(sh: &Shell) -> UpdateStatus {
    let inner = sh.inner.lock().unwrap();
    UpdateStatus {
        app: core::update::app_side(&sh.version, inner.releases.desktop.as_ref(), sh.self_update),
        daemon: core::update::daemon_side(&inner.probe, inner.releases.daemon.as_ref()),
        checked_at: inner.settings.last_update_check.clone(),
        check_failed: inner.check_failed,
        busy: inner.busy,
        progress: inner.progress,
        error: inner.update_error.clone(),
    }
}

/// Refresh which build of the daemon runs.
fn probe_daemon(app: &AppHandle) {
    let sh = shell(app);
    let Some(target) = sh.target() else { return };
    let probe = core::probe::probe(&target, &sh.runner, &sh.http);
    let changed = std::mem::replace(&mut sh.inner.lock().unwrap().probe, probe.clone()) != probe;
    if changed {
        refresh_tray(app);
    }
}

fn check_releases(app: &AppHandle) {
    let sh = shell(app);
    let found = core::update::fetch(&sh.http);
    {
        let mut inner = sh.inner.lock().unwrap();
        inner.check_failed = found.is_none();
        if let Some(releases) = found {
            inner.releases = releases;
            inner.settings.last_update_check = Some(core::time::format_rfc3339(now_secs()));
        }
    }
    sh.save_settings();
    updates_changed(app);
    refresh_tray(app);
}

fn updates_changed(app: &AppHandle) {
    let _ = app.emit_to(MAIN, UPDATES_EVENT, ());
    let _ = app.emit_to(MAIN, UI_STATE_EVENT, ());
}

/// One update at a time, its dialog included.
fn begin_update(app: &AppHandle, part: Part) -> bool {
    {
        let sh = shell(app);
        let mut inner = sh.inner.lock().unwrap();
        if inner.busy.is_some() {
            return false;
        }
        inner.busy = Some(part);
        inner.progress = None;
        inner.update_error = None;
    }
    updates_changed(app);
    true
}

fn end_update(app: &AppHandle, error: Option<UpdateError>) {
    {
        let sh = shell(app);
        let mut inner = sh.inner.lock().unwrap();
        inner.busy = None;
        inner.progress = None;
        inner.update_error = error;
    }
    updates_changed(app);
}

fn confirm_update(app: &AppHandle, title: String, body: String) -> bool {
    let loc = shell(app).locale();
    show_window(app);
    app.dialog()
        .message(body)
        .title(title)
        .buttons(MessageDialogButtons::OkCancelCustom(
            locale::t(loc, "update.confirm"),
            locale::t(loc, "update.cancel"),
        ))
        .blocking_show()
}

fn update_failed(app: &AppHandle, part: Part, cause: UpdateCause, detail: &str) {
    end_update(app, Some(UpdateError { part, cause }));
    let loc = shell(app).locale();
    let mut body = locale::t(loc, cause.string_key());
    if !detail.is_empty() {
        body.push_str("\n\n");
        body.push_str(detail);
    }
    app.dialog()
        .message(body)
        .title(locale::t(loc, "update.failed.title"))
        .kind(MessageDialogKind::Error)
        .blocking_show();
}

/// Update the app, or open the release page when this build or that release
/// cannot self-update. Off the main thread: the dialogs block.
fn start_app_update(app: AppHandle) {
    std::thread::spawn(move || {
        let sh = shell(&app);
        let side = current_status(&sh).app;
        let Some(info) = sh.inner.lock().unwrap().releases.desktop.clone() else { return };
        let manifest = match (side.action, info.manifest) {
            (AppAction::Install, Some(m)) => m,
            (AppAction::Open, _) => {
                let _ = app.opener().open_url(info.url, None::<&str>);
                return;
            }
            _ => return,
        };
        if !begin_update(&app, Part::App) {
            return;
        }
        let loc = sh.locale();
        let body = if cfg!(windows) { "update.app.body.windows" } else { "update.app.body" };
        let title = locale::tf(loc, "update.app.title", &[("version", &info.latest)]);
        if !confirm_update(&app, title, locale::t(loc, body)) {
            end_update(&app, None);
            return;
        }
        match tauri::async_runtime::block_on(install_app_update(&app, &manifest)) {
            Ok(()) => app.restart(),
            Err(e) => update_failed(&app, Part::App, update_cause(&e), &e.to_string()),
        }
    });
}

/// Download, verify the signature against the built-in key, replace the app.
/// On Windows the installer takes over and this process ends inside `install`.
async fn install_app_update(app: &AppHandle, manifest: &str) -> Result<(), tauri_plugin_updater::Error> {
    let on_exit = app.clone();
    let updater = app
        .updater_builder()
        .endpoints(vec![Url::parse(manifest)?])?
        .timeout(Duration::from_secs(30))
        .on_before_exit(move || {
            stop_keepalive(&on_exit);
            on_exit.cleanup_before_exit();
        })
        .build()?;
    let mut update = updater.check().await?.ok_or(tauri_plugin_updater::Error::ReleaseNotFound)?;
    update.timeout = Some(DOWNLOAD_TIMEOUT);
    let mut received: u64 = 0;
    let bytes = update
        .download(
            |chunk, total| {
                received += chunk as u64;
                let percent = total.filter(|t| *t > 0).map(|t| (received * 100 / t).min(100) as u8);
                let changed = {
                    let sh = shell(app);
                    let mut inner = sh.inner.lock().unwrap();
                    std::mem::replace(&mut inner.progress, percent) != percent
                };
                if changed {
                    updates_changed(app);
                }
            },
            || {},
        )
        .await?;
    update.install(bytes)
}

fn update_cause(e: &tauri_plugin_updater::Error) -> UpdateCause {
    use tauri_plugin_updater::Error as E;
    match e {
        E::Minisign(_) | E::Base64(_) | E::SignatureUtf8(_) | E::SignedVersionMismatch { .. } | E::MissingSignedVersion => {
            UpdateCause::Verification
        }
        E::Reqwest(_)
        | E::Network(_)
        | E::ReleaseNotFound
        | E::Serialization(_)
        | E::TargetNotFound(_)
        | E::TargetsNotFound(_) => UpdateCause::Network,
        _ => UpdateCause::Replace,
    }
}

/// Replace a release build of the daemon with the latest release, then load
/// the dashboard again: the new daemon serves a new page.
fn start_daemon_update(app: AppHandle) {
    std::thread::spawn(move || {
        probe_daemon(&app);
        let sh = shell(&app);
        let side = current_status(&sh).daemon;
        let (DaemonUpdateState::Available, Some(version), Some(target)) = (side.state, side.latest, sh.target()) else {
            return;
        };
        if !begin_update(&app, Part::Daemon) {
            return;
        }
        let loc = sh.locale();
        let title = locale::tf(loc, "update.daemon.title", &[("version", &version)]);
        if !confirm_update(&app, title, locale::t(loc, "update.daemon.body")) {
            end_update(&app, None);
            return;
        }
        let result = core::install::run_daemon_update(
            &target,
            &sh.runner,
            &sh.http,
            &version,
            &mut |_| {},
            core::install::HEALTH_WAIT,
        );
        match result {
            Ok(()) => {
                end_update(&app, None);
                start(app.clone());
            }
            Err(core::install::InstallError::Failed(cause, detail)) => {
                update_failed(&app, Part::Daemon, cause.into(), &detail);
                probe_daemon(&app);
                if !sh.inner.lock().unwrap().probe.reachable {
                    start(app.clone());
                }
            }
            Err(core::install::InstallError::AlreadyInstalled) => end_update(&app, None),
        }
    });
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

/// Hides the system's window buttons while the page draws its own, or brings
/// them back. Returns whether the page's buttons are the ones in use.
fn set_own_buttons(app: &AppHandle, own: bool) -> bool {
    let own = own && cfg!(target_os = "macos");
    shell(app).own_buttons.store(own, Ordering::Relaxed);
    #[cfg(target_os = "macos")]
    if let Some(window) = main_window(app) {
        let _ = app.run_on_main_thread(move || window_buttons::set_hidden(&window, own));
    }
    own
}

/// The dashboard draws the window buttons itself (macOS only): the system greys
/// its own out only while the window is inactive, the page's are grey until the
/// pointer is over them.
#[tauri::command]
fn own_window_buttons(webview: tauri::Webview, app: AppHandle, own: bool) -> bool {
    from_daemon(&webview, &shell(&app)) && set_own_buttons(&app, own)
}

#[derive(serde::Deserialize)]
#[serde(rename_all = "lowercase")]
enum WindowAction {
    Close,
    Minimize,
    Fullscreen,
}

/// A click on one of the page's window buttons.
#[tauri::command]
fn window_action(webview: tauri::Webview, app: AppHandle, action: WindowAction) {
    if !from_daemon(&webview, &shell(&app)) {
        return;
    }
    let Some(w) = main_window(&app) else { return };
    let _ = match action {
        // Goes through CloseRequested, as the system's button does.
        WindowAction::Close => w.close(),
        WindowAction::Minimize => w.minimize(),
        WindowAction::Fullscreen => w.set_fullscreen(!w.is_fullscreen().unwrap_or(false)),
    };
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
    /// The daemon release the "too old" screen can install.
    daemon_update: Option<String>,
    updating: bool,
}

#[tauri::command]
fn ui_state(webview: tauri::Webview, app: AppHandle) -> Option<UiState> {
    if !from_app(&webview) {
        return None;
    }
    let sh = shell(&app);
    let loc = sh.locale();
    let updates = current_status(&sh);
    let inner = sh.inner.lock().unwrap();
    let state = inner.machine.state().clone();
    Some(UiState {
        screen: state.screen(),
        state,
        locale: loc,
        strings: locale::all(loc),
        log: inner.install_log.clone(),
        origin: format!("http://127.0.0.1:{}", sh.port),
        daemon_update: updates.daemon.latest,
        updating: updates.busy == Some(Part::Daemon),
    })
}

#[tauri::command]
fn ui_update_daemon(webview: tauri::Webview, app: AppHandle) {
    if from_app(&webview) {
        start_daemon_update(app);
    }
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
    let state = sh.inner.lock().unwrap().tray.state().clone();
    let updates = current_status(&sh);
    let status = match state.daemon {
        core::tray::DaemonHealth::Down => locale::t(loc, "tray.daemonDown"),
        _ if state.count == 0 => locale::t(loc, "tray.needsYouNone"),
        _ => locale::tf(loc, "tray.needsYou", &[("count", &state.count.to_string())]),
    };
    let menu = Menu::new(app)?;
    menu.append(&MenuItem::with_id(app, "status", status, true, None::<&str>)?)?;
    menu.append(&MenuItem::with_id(app, "open", locale::t(loc, "tray.open"), true, None::<&str>)?)?;
    if let Some(version) = updates.app.latest {
        let text = locale::tf(loc, "tray.update", &[("version", &version)]);
        menu.append(&MenuItem::with_id(app, "update", text, true, None::<&str>)?)?;
    }
    if let Some(version) = updates.daemon.latest {
        let text = locale::tf(loc, "tray.updateDaemon", &[("version", &version)]);
        menu.append(&MenuItem::with_id(app, "update_daemon", text, true, None::<&str>)?)?;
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
    stop_keepalive(app);
    app.exit(0);
}

fn stop_keepalive(app: &AppHandle) {
    let child = shell(app).inner.lock().unwrap().keepalive.take();
    if let Some(mut child) = child {
        let _ = child.kill();
        let _ = child.wait();
    }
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
            "update" => start_app_update(app.clone()),
            "update_daemon" => start_daemon_update(app.clone()),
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
                check_releases(&app);
            }
            first = false;
            std::thread::sleep(Duration::from_secs(3600));
        }
    }
}

// ───────────────────────── entry point ─────────────────────────

/// Links are opened by the window's own rules (`on_navigation`, `on_new_window`).
/// The plugin's click script would cancel a `target=_blank` click and call a
/// command the dashboard, a remote page, has no permission for: nothing opened.
fn opener_plugin<R: tauri::Runtime>() -> impl tauri::plugin::Plugin<R> {
    tauri_plugin_opener::Builder::new().open_js_links_on_click(false).build()
}

/// The one expansion of the app's configuration, for `run` and for the tests.
fn context<R: tauri::Runtime>() -> tauri::Context<R> {
    tauri::generate_context!()
}

pub fn run() {
    let port = core::target::port_from_env(std::env::var("SWARMERY_PORT").ok().as_deref());
    tauri::Builder::default()
        .plugin(tauri_plugin_notification::init())
        .plugin(opener_plugin())
        .plugin(tauri_plugin_dialog::init())
        .plugin(tauri_plugin_updater::Builder::new().build())
        .invoke_handler(tauri::generate_handler![
            notify,
            close_notification,
            dashboard_locked,
            set_locale,
            update_status,
            update_check,
            update_app,
            update_daemon,
            overlay_titlebar,
            own_window_buttons,
            window_action,
            ui_state,
            ui_retry,
            ui_install,
            ui_update_daemon,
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
                    releases: Releases::default(),
                    check_failed: false,
                    probe: core::probe::DaemonProbe::default(),
                    busy: None,
                    progress: None,
                    update_error: None,
                    install_log: Vec::new(),
                    notification_routes: HashMap::new(),
                    keepalive: None,
                }),
                origin: origin.clone(),
                runner: SystemRunner,
                http: core::http::UreqHttp::new(&version),
                version,
                self_update: can_self_update(&handle),
                port,
                own_buttons: AtomicBool::new(false),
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
                // Every page starts with the system's buttons, so one that draws
                // none (a bundled screen, a failed load) can still be closed.
                .on_page_load(|window, load| {
                    if matches!(load.event(), PageLoadEvent::Started) {
                        set_own_buttons(window.app_handle(), false);
                    }
                })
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
            // Going in and out of full screen can bring the system's buttons back.
            if let WindowEvent::Resized(_) = event {
                let app = window.app_handle();
                if shell(app).own_buttons.load(Ordering::Relaxed) {
                    set_own_buttons(app, true);
                }
            }
        })
        .build(context())
        .expect("error while building the swarmery desktop app")
        .run(|_app, event| {
            if let tauri::RunEvent::ExitRequested { code: None, api, .. } = event {
                api.prevent_exit();
            }
        });
}
