//! The app's own commands, by the page that may call them. build.rs reads this
//! file too: Tauri then knows each command as the permission `allow-<name>`
//! and refuses it to a page without that permission.

/// For the dashboard, a remote page to Tauri: granted at run time to exactly
/// the daemon's origin (lib.rs, `dashboard_capability`).
pub const DASHBOARD: &[&str] = &[
    "notify",
    "close_notification",
    "dashboard_locked",
    "set_locale",
    "update_status",
    "update_check",
    "update_app",
    "update_daemon",
    "overlay_titlebar",
    "own_window_buttons",
    "window_action",
];

/// For the bundled first-run and status screens: granted in
/// capabilities/ui.json, to local pages only.
#[allow(dead_code)] // read by build.rs and the tests
pub const SCREENS: &[&str] = &["ui_state", "ui_retry", "ui_install", "ui_update_daemon", "ui_choose_distro"];

/// The permission Tauri generates for a command.
#[allow(dead_code)] // build.rs includes this file for the lists only
pub fn permission(command: &str) -> String {
    format!("allow-{}", command.replace('_', "-"))
}
