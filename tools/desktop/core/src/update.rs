//! What can be updated: the app itself (`desktop-v*` releases) and the daemon
//! (`swarmery-v*` releases). The shell reads the public releases list at
//! start-up, once a day and when asked; nothing is downloaded or installed
//! until the person confirms it in a native dialog (src-tauri/src/lib.rs).
//!
//! A daemon built from a source checkout is never offered a release: replacing
//! it could roll the machine back to older code.

use crate::http::Http;
use crate::probe::DaemonProbe;
use crate::state::InstallCause;
use serde::Serialize;
use std::time::Duration;

/// Once a day.
pub const CHECK_INTERVAL_SECS: u64 = 24 * 60 * 60;

pub fn releases_url() -> String {
    format!("https://api.github.com/repos/{}/releases?per_page=100", crate::REPO_SLUG)
}

#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord)]
pub struct Semver(pub u64, pub u64, pub u64);

/// `X.Y.Z` (an optional leading `v`; no pre-release suffix accepted).
pub fn parse_semver(s: &str) -> Option<Semver> {
    let s = s.strip_prefix('v').unwrap_or(s);
    let mut it = s.split('.');
    let a = it.next()?.parse().ok()?;
    let b = it.next()?.parse().ok()?;
    let c = it.next()?.parse().ok()?;
    if it.next().is_some() {
        return None;
    }
    Some(Semver(a, b, c))
}

/// The updater manifest a desktop release carries once every platform is
/// uploaded (.github/workflows/desktop-release.yml, job `manifest`).
pub const MANIFEST_ASSET: &str = "latest.json";

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct UpdateInfo {
    pub latest: String,
    /// The release page.
    pub url: String,
    /// The download URL of `latest.json`; `None` while the release has none,
    /// and then the app can only open the release page.
    pub manifest: Option<String>,
}

/// The newest release of each tool.
#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct Releases {
    pub desktop: Option<UpdateInfo>,
    pub daemon: Option<UpdateInfo>,
}

/// The highest `desktop-vX.Y.Z` (see `latest_with_prefix`).
pub fn latest_desktop(body: &str) -> Option<UpdateInfo> {
    latest_with_prefix(body, "desktop-v")
}

/// The highest `swarmery-vX.Y.Z` (see `latest_with_prefix`).
pub fn latest_daemon(body: &str) -> Option<UpdateInfo> {
    latest_with_prefix(body, "swarmery-v")
}

fn manifest_url(release: &serde_json::Value) -> Option<String> {
    let base = format!("https://github.com/{}/releases/download/", crate::REPO_SLUG);
    release
        .get("assets")?
        .as_array()?
        .iter()
        .find(|a| a.get("name").and_then(|n| n.as_str()) == Some(MANIFEST_ASSET))?
        .get("browser_download_url")?
        .as_str()
        .filter(|u| u.starts_with(&base))
        .map(str::to_string)
}

/// The highest `<prefix>X.Y.Z` among releases that are neither drafts nor
/// pre-releases; `None` for anything unreadable.
fn latest_with_prefix(body: &str, prefix: &str) -> Option<UpdateInfo> {
    let v: serde_json::Value = serde_json::from_str(body).ok()?;
    let mut best: Option<(Semver, UpdateInfo)> = None;
    for rel in v.as_array()? {
        if rel.get("draft").and_then(|x| x.as_bool()).unwrap_or(false)
            || rel.get("prerelease").and_then(|x| x.as_bool()).unwrap_or(false)
        {
            continue;
        }
        let Some(tag) = rel.get("tag_name").and_then(|x| x.as_str()) else { continue };
        let Some(ver) = tag.strip_prefix(prefix) else { continue };
        let Some(sv) = parse_semver(ver) else { continue };
        let url = rel.get("html_url").and_then(|x| x.as_str()).unwrap_or("").to_string();
        if !url.starts_with("https://github.com/") {
            continue;
        }
        if best.as_ref().is_none_or(|(b, _)| sv > *b) {
            best = Some((sv, UpdateInfo { latest: ver.to_string(), url, manifest: manifest_url(rel) }));
        }
    }
    best.map(|(_, info)| info)
}

/// The hint to show: `Some` only when `latest` is newer than `current`.
pub fn hint(current: &str, info: Option<UpdateInfo>) -> Option<UpdateInfo> {
    let cur = parse_semver(current)?;
    let info = info?;
    (parse_semver(&info.latest)? > cur).then_some(info)
}

/// Whether a check is due: never checked, unreadable stamp, or ≥ 24 h ago.
pub fn check_due(last_check_rfc3339: Option<&str>, now_secs: u64) -> bool {
    match last_check_rfc3339.and_then(crate::time::parse_rfc3339) {
        Some(last) => now_secs.saturating_sub(last) >= CHECK_INTERVAL_SECS,
        None => true,
    }
}

/// Fetch the releases list; `None` when GitHub did not answer with a list
/// (offline, rate-limited, unreadable).
pub fn fetch(http: &dyn Http) -> Option<Releases> {
    match http.get(&releases_url(), Duration::from_secs(10)) {
        Ok((200, body)) => {
            serde_json::from_str::<serde_json::Value>(&body).ok()?.as_array()?;
            Some(Releases { desktop: latest_desktop(&body), daemon: latest_daemon(&body) })
        }
        _ => None,
    }
}

// ───────────────────────── what the dashboard and the tray show ─────────────────────────

/// Which of the two is being updated.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum Part {
    App,
    Daemon,
}

/// What the update button of the app does.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum AppAction {
    None,
    /// Download, verify the signature, replace the app, restart it.
    Install,
    /// This build or that release cannot self-update: open the release page.
    Open,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum DaemonUpdateState {
    /// The daemon does not answer, or the releases list was never read.
    Unknown,
    /// Not a release build under `~/.swarmery/bin`: updated from its checkout.
    Source,
    UpToDate,
    Available,
}

/// Why an update did not finish.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum UpdateCause {
    Network,
    RateLimited,
    /// The checksum or the signature did not match.
    Verification,
    NoSystemd,
    Service,
    Timeout,
    /// The new version could not be put in place.
    Replace,
}

impl UpdateCause {
    /// The key in strings/*.json.
    pub fn string_key(self) -> &'static str {
        match self {
            UpdateCause::Network => "cause.network",
            UpdateCause::RateLimited => "cause.rate_limited",
            UpdateCause::Verification => "cause.checksum",
            UpdateCause::NoSystemd => "cause.no_systemd",
            UpdateCause::Service => "cause.service",
            UpdateCause::Timeout => "cause.timeout",
            UpdateCause::Replace => "cause.replace",
        }
    }
}

impl From<InstallCause> for UpdateCause {
    fn from(c: InstallCause) -> Self {
        match c {
            InstallCause::RateLimited => UpdateCause::RateLimited,
            InstallCause::Network => UpdateCause::Network,
            InstallCause::Checksum => UpdateCause::Verification,
            InstallCause::NoSystemd => UpdateCause::NoSystemd,
            InstallCause::Service => UpdateCause::Service,
            InstallCause::Timeout => UpdateCause::Timeout,
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct UpdateError {
    pub part: Part,
    pub cause: UpdateCause,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct AppSide {
    pub version: String,
    /// Set only when newer than `version`.
    pub latest: Option<String>,
    pub action: AppAction,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
pub struct DaemonSide {
    /// The build the daemon reports; empty when it does not answer.
    pub version: String,
    /// Set only when `state` is `available`.
    pub latest: Option<String>,
    pub state: DaemonUpdateState,
}

/// The answer to `update_status` (README.md, "Updates").
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct UpdateStatus {
    pub app: AppSide,
    pub daemon: DaemonSide,
    pub checked_at: Option<String>,
    pub check_failed: bool,
    pub busy: Option<Part>,
    /// Download percentage of the app update.
    pub progress: Option<u8>,
    pub error: Option<UpdateError>,
}

/// `can_self_update`: this build carries the updater's public key and is a
/// release build.
pub fn app_side(current: &str, latest: Option<&UpdateInfo>, can_self_update: bool) -> AppSide {
    let newer = hint(current, latest.cloned());
    let action = match &newer {
        None => AppAction::None,
        Some(i) if can_self_update && i.manifest.is_some() => AppAction::Install,
        Some(_) => AppAction::Open,
    };
    AppSide { version: current.to_string(), latest: newer.map(|i| i.latest), action }
}

/// A release build reports exactly `X.Y.Z`; a source build adds the commit
/// (`0.2.3-5-gabc1234`, `0.2.3+abc1234-dirty`; internal/version/version.go).
pub fn is_release_build(build: &str) -> bool {
    parse_semver(build).is_some()
}

pub fn daemon_side(probe: &DaemonProbe, latest: Option<&UpdateInfo>) -> DaemonSide {
    let side = |state, latest| DaemonSide { version: probe.build.clone(), latest, state };
    if !probe.reachable {
        return side(DaemonUpdateState::Unknown, None);
    }
    if !probe.installed || !is_release_build(&probe.build) {
        return side(DaemonUpdateState::Source, None);
    }
    match latest {
        None => side(DaemonUpdateState::Unknown, None),
        Some(info) => match hint(&probe.build, Some(info.clone())) {
            Some(newer) => side(DaemonUpdateState::Available, Some(newer.latest)),
            None => side(DaemonUpdateState::UpToDate, None),
        },
    }
}
