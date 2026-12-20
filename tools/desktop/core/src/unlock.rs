//! The unlock URL and the window's navigation rule (AD-2, AD-3, AD-5).

use crate::bridge::valid_route;

/// The fragment key the SPA redeems (`dashboardSession.ts`).
pub const UNLOCK_FRAGMENT_KEY: &str = "swarmery-unlock";

/// The URL `swarmery open --print` printed. It lives in memory only: `Debug`
/// redacts it, it is never logged, stored or sent over the bridge.
#[derive(Clone, PartialEq, Eq)]
pub struct UnlockUrl {
    origin: String,
    fragment: String,
}

impl std::fmt::Debug for UnlockUrl {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        write!(f, "UnlockUrl({}/#<redacted>)", self.origin)
    }
}

impl UnlockUrl {
    /// Accept the command's stdout only when it is one URL that starts with
    /// `origin` + `/` and carries a `swarmery-unlock=` fragment.
    pub fn accept(stdout: &str, origin: &str) -> Option<UnlockUrl> {
        let line = stdout.trim();
        if line.is_empty() || line.contains('\n') || line.contains(char::is_whitespace) {
            return None;
        }
        let rest = line.strip_prefix(origin)?;
        if !rest.starts_with('/') {
            return None;
        }
        let (_, fragment) = rest.split_once('#')?;
        let ticket = fragment.strip_prefix(&format!("{UNLOCK_FRAGMENT_KEY}="))?;
        if ticket.is_empty() || ticket.starts_with('&') {
            return None;
        }
        Some(UnlockUrl { origin: origin.to_string(), fragment: fragment.to_string() })
    }

    /// The address to load: `route` (an in-app path, `/` when invalid) on the
    /// daemon origin, with the ticket fragment. Used at start-up (`/`) and for
    /// a re-unlock on the page's current path (AD-5).
    pub fn at(&self, route: &str) -> String {
        let route = if valid_route(route) { route } else { "/" };
        let route = route.split('#').next().unwrap_or("/");
        format!("{}{}#{}", self.origin, route, self.fragment)
    }
}

/// What the window does with a navigation request (AD-3).
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum NavDecision {
    /// The daemon's origin or the app's own bundled screens.
    Allow,
    /// An http(s) page elsewhere: cancel here, hand it to the system browser.
    OpenExternal,
    /// Anything else (file:, data:, javascript:, a custom scheme): cancel.
    Deny,
}

/// `(scheme, host, port)` of an absolute URL, lower-cased; port defaulted.
pub fn split_origin(url: &str) -> Option<(String, String, u16)> {
    let (scheme, rest) = url.split_once("://")?;
    let scheme = scheme.to_ascii_lowercase();
    let end = rest.find(['/', '?', '#']).unwrap_or(rest.len());
    let authority = &rest[..end];
    if authority.is_empty() || authority.contains('@') {
        return None;
    }
    let (host, port) = if let Some(stripped) = authority.strip_prefix('[') {
        let (h, tail) = stripped.split_once(']')?;
        let port = match tail.strip_prefix(':') {
            Some(p) => p.parse().ok()?,
            None if tail.is_empty() => default_port(&scheme)?,
            None => return None,
        };
        (format!("[{}]", h.to_ascii_lowercase()), port)
    } else {
        match authority.rsplit_once(':') {
            Some((h, p)) => (h.to_ascii_lowercase(), p.parse().ok()?),
            None => (authority.to_ascii_lowercase(), default_port(&scheme)?),
        }
    };
    Some((scheme, host, port))
}

fn default_port(scheme: &str) -> Option<u16> {
    match scheme {
        "http" => Some(80),
        "https" => Some(443),
        _ => Some(0),
    }
}

/// True iff `url` is on exactly `origin` (scheme, host and port).
pub fn same_origin(url: &str, origin: &str) -> bool {
    match (split_origin(url), split_origin(origin)) {
        (Some(a), Some(b)) => a == b,
        _ => false,
    }
}

/// The app's own bundled pages (first-run and status screens): `tauri://localhost`
/// on macOS, `http(s)://tauri.localhost` on Windows.
pub fn is_app_url(url: &str) -> bool {
    match split_origin(url) {
        Some((s, h, _)) => (s == "tauri" && h == "localhost") || ((s == "http" || s == "https") && h == "tauri.localhost"),
        None => false,
    }
}

/// The window's rule: the daemon's origin and the app's own pages stay in the
/// window; other http(s) pages go to the system browser; the rest is refused.
pub fn decide_navigation(url: &str, daemon_origin: &str) -> NavDecision {
    if same_origin(url, daemon_origin) || is_app_url(url) {
        return NavDecision::Allow;
    }
    match split_origin(url) {
        Some((s, _, _)) if s == "http" || s == "https" => NavDecision::OpenExternal,
        _ => NavDecision::Deny,
    }
}

/// The in-app route (path + query) of a daemon URL, for a re-unlock that keeps
/// the page where it is; `/` when the URL is not on the daemon origin.
pub fn route_of(url: &str, daemon_origin: &str) -> String {
    if !same_origin(url, daemon_origin) {
        return "/".into();
    }
    let rest = url.split_once("://").map(|(_, r)| r).unwrap_or("");
    let start = rest.find(['/', '?', '#']).unwrap_or(rest.len());
    let tail = &rest[start..];
    let tail = tail.split('#').next().unwrap_or("");
    let route = if tail.is_empty() {
        "/".to_string()
    } else if tail.starts_with('?') {
        format!("/{tail}")
    } else {
        tail.to_string()
    };
    if valid_route(&route) {
        route
    } else {
        "/".into()
    }
}

/// At most one unlock runs at a time; signals that arrive during it merge into
/// a single next attempt; three failures within 60 s give up (data-model.md).
#[derive(Debug, Default)]
pub struct UnlockGate {
    running: bool,
    pending: bool,
    failures: Vec<u64>,
}

/// What the caller does after reporting a `dashboard_locked` signal.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum GateStart {
    /// Run an unlock now.
    Run,
    /// One is running; this signal was merged into the next attempt.
    Merged,
}

/// What follows a finished attempt.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum GateNext {
    /// Done; nothing queued.
    Idle,
    /// A signal arrived meanwhile: run once more.
    RunAgain,
    /// Third failure inside 60 s: show the "daemon down" screen.
    GiveUp,
}

impl UnlockGate {
    pub const WINDOW_SECS: u64 = 60;
    pub const MAX_FAILURES: usize = 3;

    pub fn signal(&mut self) -> GateStart {
        if self.running {
            self.pending = true;
            GateStart::Merged
        } else {
            self.running = true;
            GateStart::Run
        }
    }

    pub fn finished(&mut self, ok: bool, now_secs: u64) -> GateNext {
        self.running = false;
        if ok {
            self.failures.clear();
        } else {
            self.failures.push(now_secs);
            self.failures.retain(|t| now_secs.saturating_sub(*t) < Self::WINDOW_SECS);
            if self.failures.len() >= Self::MAX_FAILURES {
                self.failures.clear();
                self.pending = false;
                return GateNext::GiveUp;
            }
        }
        if std::mem::take(&mut self.pending) {
            self.running = true;
            GateNext::RunAgain
        } else {
            GateNext::Idle
        }
    }
}
