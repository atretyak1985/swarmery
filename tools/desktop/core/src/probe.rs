//! What the daemon answered (data-model.md, DaemonProbe).

use crate::http::{Http, DAEMON_TIMEOUT};
use crate::target::{DaemonTarget, Runner, TargetKind};

#[derive(Debug, Clone, PartialEq, Eq, Default)]
pub struct DaemonProbe {
    /// `~/.swarmery/bin/swarmery` exists in the target's home.
    pub installed: bool,
    /// `GET /api/health` answered 200 within 3 s.
    pub reachable: bool,
    /// Shown on the status screen only.
    pub version: String,
    pub build: String,
    /// `desktopBridge` from `/api/health`; 0 when the field is absent (AD-6).
    pub bridge: u32,
}

impl DaemonProbe {
    /// Compatible means the daemon's SPA speaks the bridge this shell needs —
    /// by capability, not by semver (AD-6).
    pub fn compatible(&self) -> bool {
        self.bridge >= crate::REQUIRED_BRIDGE
    }
}

/// `(version, build, desktopBridge)` from a `/api/health` body; `None` when it
/// is not a JSON object.
pub fn parse_health(body: &str) -> Option<(String, String, u32)> {
    let v: serde_json::Value = serde_json::from_str(body).ok()?;
    let obj = v.as_object()?;
    let s = |k: &str| obj.get(k).and_then(|x| x.as_str()).unwrap_or("").to_string();
    let bridge = obj
        .get("desktopBridge")
        .and_then(|x| x.as_u64())
        .map(|n| n.min(u32::MAX as u64) as u32)
        .unwrap_or(0);
    Some((s("version"), s("build"), bridge))
}

/// Whether the daemon binary is installed on `target`.
pub fn is_installed(target: &DaemonTarget, runner: &dyn Runner) -> bool {
    match (&target.kind, target.installed_check_cmd()) {
        (TargetKind::Local { home }, _) => DaemonTarget::local_bin(home).is_file(),
        (_, Some(cmd)) => runner.run(&cmd).ok(),
        (_, None) => false,
    }
}

/// Probe health only (no install check).
pub fn probe_health(target: &DaemonTarget, http: &dyn Http) -> (bool, String, String, u32) {
    match http.get(&format!("{}/api/health", target.origin()), DAEMON_TIMEOUT) {
        Ok((200, body)) => match parse_health(&body) {
            Some((v, b, br)) => (true, v, b, br),
            None => (true, String::new(), String::new(), 0),
        },
        _ => (false, String::new(), String::new(), 0),
    }
}

/// The full probe: install check, then health.
pub fn probe(target: &DaemonTarget, runner: &dyn Runner, http: &dyn Http) -> DaemonProbe {
    let installed = is_installed(target, runner);
    let (reachable, version, build, bridge) = probe_health(target, http);
    DaemonProbe { installed, reachable, version, build, bridge }
}
