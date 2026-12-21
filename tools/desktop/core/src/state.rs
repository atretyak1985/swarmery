//! The first-run state machine (data-model.md, AppState; AD-7).
//!
//! `decide` maps what is known about the target to the next state; `Machine`
//! holds the current state and refuses transitions the model does not have —
//! above all, `Installing` is reachable only from `DaemonMissing` (FR-11).

use crate::probe::DaemonProbe;
use serde::Serialize;

/// Why an install failed (data-model.md, InstallFailed.cause).
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum InstallCause {
    RateLimited,
    Network,
    Checksum,
    NoSystemd,
    Service,
    Timeout,
}

impl InstallCause {
    pub fn key(self) -> &'static str {
        match self {
            InstallCause::RateLimited => "rate_limited",
            InstallCause::Network => "network",
            InstallCause::Checksum => "checksum",
            InstallCause::NoSystemd => "no_systemd",
            InstallCause::Service => "service",
            InstallCause::Timeout => "timeout",
        }
    }
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(tag = "state", rename_all = "snake_case")]
pub enum AppState {
    Starting,
    WslMissing,
    DistroChoice { distros: Vec<String> },
    DaemonMissing,
    Installing,
    InstallFailed { cause: InstallCause, detail: String },
    DaemonDown { reason: String },
    DaemonOutdated { version: String, build: String },
    Unlocking,
    Dashboard,
    Quitting,
}

impl AppState {
    /// The `ui/` screen for this state; `None` when the window shows the SPA.
    pub fn screen(&self) -> Option<&'static str> {
        Some(match self {
            AppState::Starting | AppState::Unlocking => "starting",
            AppState::WslMissing => "wsl_missing",
            AppState::DistroChoice { .. } => "distro_choice",
            AppState::DaemonMissing => "daemon_missing",
            AppState::Installing => "installing",
            AppState::InstallFailed { .. } => "install_failed",
            AppState::DaemonDown { .. } => "daemon_down",
            AppState::DaemonOutdated { .. } => "daemon_outdated",
            AppState::Quitting => "quitting",
            AppState::Dashboard => return None,
        })
    }
}

/// From a probe of a known target: missing, down, outdated or ready to unlock.
pub fn decide(probe: &DaemonProbe) -> AppState {
    if !probe.installed {
        // A reachable daemon without the installed binary (`make dev`, a
        // foreground `swarmery serve`) is still connected to, never replaced.
        if probe.reachable {
            return after_reachable(probe);
        }
        return AppState::DaemonMissing;
    }
    if !probe.reachable {
        return AppState::DaemonDown { reason: "health".into() };
    }
    after_reachable(probe)
}

fn after_reachable(probe: &DaemonProbe) -> AppState {
    if probe.compatible() {
        AppState::Unlocking
    } else {
        AppState::DaemonOutdated { version: probe.version.clone(), build: probe.build.clone() }
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Event {
    /// Re-check from scratch ("try again", "check again", a distro change).
    Retry,
    WslMissing,
    DistroUndetermined(Vec<String>),
    DistroChosen,
    Probed(DaemonProbe),
    InstallRequested,
    InstallSucceeded,
    InstallFailed(InstallCause, String),
    Unlocked,
    UnlockFailed(String),
    /// `dashboard_locked` from the page: stays on the dashboard (AD-5).
    Locked,
    /// Three failed re-unlocks within 60 s.
    UnlockGaveUp(String),
    Quit,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Refused {
    pub from: AppState,
    pub event: Event,
}

#[derive(Debug, Clone)]
pub struct Machine {
    state: AppState,
}

impl Default for Machine {
    fn default() -> Self {
        Machine { state: AppState::Starting }
    }
}

impl Machine {
    pub fn state(&self) -> &AppState {
        &self.state
    }

    /// Apply `event`; returns the new state, or `Refused` (state unchanged).
    pub fn on(&mut self, event: Event) -> Result<&AppState, Refused> {
        use AppState as S;
        use Event as E;
        let next = match (&self.state, event) {
            (_, E::Quit) => S::Quitting,
            (S::Quitting, e) => return Err(Refused { from: S::Quitting, event: e }),
            (
                S::WslMissing | S::DistroChoice { .. } | S::DaemonDown { .. } | S::DaemonOutdated { .. } | S::Starting,
                E::Retry,
            ) => S::Starting,
            (S::Dashboard, E::Retry) => S::Starting,
            (S::DistroChoice { .. }, E::DistroChosen) => S::Starting,
            (_, E::DistroChosen) if !matches!(self.state, S::Installing) => S::Starting,
            (S::Starting, E::WslMissing) => S::WslMissing,
            (S::Starting, E::DistroUndetermined(d)) => S::DistroChoice { distros: d },
            (S::Starting, E::Probed(p)) => decide(&p),
            (S::DaemonMissing, E::InstallRequested) => S::Installing,
            (S::InstallFailed { .. }, E::InstallRequested) => S::Installing,
            (S::Installing, E::InstallSucceeded) => S::Starting,
            (S::Installing, E::InstallFailed(cause, detail)) => S::InstallFailed { cause, detail },
            (S::Unlocking, E::Unlocked) => S::Dashboard,
            (S::Unlocking, E::UnlockFailed(r)) => S::DaemonDown { reason: r },
            (S::Dashboard, E::Locked) => S::Dashboard,
            (S::Dashboard, E::Unlocked) => S::Dashboard,
            (S::Dashboard, E::UnlockGaveUp(r)) => S::DaemonDown { reason: r },
            (from, e) => return Err(Refused { from: from.clone(), event: e }),
        };
        self.state = next;
        Ok(&self.state)
    }
}
