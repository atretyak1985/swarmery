//! GUI-free core of the swarmery desktop shell (plan specs/097-desktop-app, AD-1).
//!
//! Everything the shell decides lives here, so it builds and is tested on any
//! OS without a webview: where the daemon is and how to run its commands
//! (`target`), what `/api/health` said (`probe`), the first-run state machine
//! (`state`), the unlock URL and the window's navigation rule (`unlock`), the
//! checks on every bridge message (`bridge`), the tray badge (`tray`), the
//! new-release hint (`update`), the settings file (`settings`), the shell's own
//! strings (`locale`), the one-click install (`install`) and WSL2 (`wsl`).
//! `src-tauri/` is a thin binding over this crate.

pub mod bridge;
pub mod http;
pub mod install;
pub mod locale;
pub mod probe;
pub mod settings;
pub mod state;
pub mod target;
pub mod time;
pub mod tray;
pub mod unlock;
pub mod update;
pub mod wsl;

/// The bridge version this shell needs the daemon to announce as
/// `desktopBridge` in `/api/health` (contracts/desktop-bridge.md).
pub const REQUIRED_BRIDGE: u32 = 1;

/// The GitHub repository the releases (daemon and app) come from.
pub const REPO_SLUG: &str = "atretyak1985/swarmery";

/// The app's bundle identifier; the settings directory is named after it.
pub const APP_IDENTIFIER: &str = "com.swarmery.desktop";
