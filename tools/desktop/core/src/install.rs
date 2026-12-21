//! The one-click install (FR-9…FR-12, AD-7). The script is `scripts/install.sh`
//! compiled into the app straight from the repository — there is no copy in
//! this tree, so the build always embeds the repository's file as it is at
//! build time (FR-10), and nothing is downloaded but the daemon release itself.

use crate::http::Http;
use crate::probe::{is_installed, probe_health};
use crate::state::InstallCause;
use crate::target::{DaemonTarget, Runner};
use std::time::{Duration, Instant};

/// `scripts/install.sh`, byte for byte (a test compares the SHA256 of these
/// bytes with the file).
pub const INSTALL_SH: &[u8] = include_bytes!("../../../../scripts/install.sh");

/// How long to wait for `/api/health` after `swarmery install`.
pub const HEALTH_WAIT: Duration = Duration::from_secs(60);

/// The cause of a failed `install.sh` run, from its stderr lines (the exact
/// marker lines are pinned by a test against the script's real text).
pub fn classify_script_failure(stderr: &str) -> InstallCause {
    if stderr.contains("rate-limited") {
        InstallCause::RateLimited
    } else if stderr.contains("checksum mismatch")
        || stderr.contains("is not listed in SHA256SUMS")
        || stderr.contains("refusing to install unverified")
    {
        InstallCause::Checksum
    } else {
        // "could not read …/releases", curl's own errors, DNS failures, a 404
        // half-way through a download: all of them are "the release did not
        // arrive".
        InstallCause::Network
    }
}

/// The last few stderr lines, shown on the failure screen.
pub fn tail(text: &str, lines: usize) -> String {
    let all: Vec<&str> = text.lines().filter(|l| !l.trim().is_empty()).collect();
    all[all.len().saturating_sub(lines)..].join("\n")
}

/// Why the install did not run or did not finish.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum InstallError {
    /// The daemon is already installed: the app never replaces it (FR-11).
    AlreadyInstalled,
    Failed(InstallCause, String),
}

/// Run the install on `target`: refuse if installed; `install.sh` via
/// `bash -s`; on WSL check systemd; `swarmery install`; wait for health.
/// `on_line` receives every output line (the progress on screen).
pub fn run_install(
    target: &DaemonTarget,
    runner: &dyn Runner,
    http: &dyn Http,
    on_line: &mut dyn FnMut(&str),
    health_wait: Duration,
) -> Result<(), InstallError> {
    if is_installed(target, runner) {
        return Err(InstallError::AlreadyInstalled);
    }
    let script = runner.run_streaming(&target.install_script_cmd(INSTALL_SH), on_line);
    if !script.ok() {
        return Err(InstallError::Failed(classify_script_failure(&script.stderr), tail(&script.stderr, 6)));
    }
    if let Some(check) = target.systemd_check_cmd() {
        if !runner.run(&check).ok() {
            return Err(InstallError::Failed(InstallCause::NoSystemd, String::new()));
        }
    }
    let service = runner.run_streaming(&target.service_install_cmd(), on_line);
    if !service.ok() {
        return Err(InstallError::Failed(InstallCause::Service, tail(&service.stderr, 6)));
    }
    let deadline = Instant::now() + health_wait;
    loop {
        if probe_health(target, http).0 {
            return Ok(());
        }
        if Instant::now() >= deadline {
            return Err(InstallError::Failed(InstallCause::Timeout, String::new()));
        }
        std::thread::sleep(Duration::from_millis(500).min(health_wait));
    }
}
