//! The new-release hint (FR-20, contracts/release-artifacts.md). The shell
//! reads the public releases list at start-up and once a day; it never
//! downloads or installs anything.

use crate::http::Http;
use std::time::Duration;

/// Once a day.
pub const CHECK_INTERVAL_SECS: u64 = 24 * 60 * 60;

pub fn releases_url() -> String {
    format!("https://api.github.com/repos/{}/releases?per_page=30", crate::REPO_SLUG)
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

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct UpdateInfo {
    pub latest: String,
    pub url: String,
}

/// The highest `desktop-vX.Y.Z` among releases that are neither drafts nor
/// pre-releases; `None` for anything unreadable.
pub fn latest_desktop(body: &str) -> Option<UpdateInfo> {
    let v: serde_json::Value = serde_json::from_str(body).ok()?;
    let mut best: Option<(Semver, UpdateInfo)> = None;
    for rel in v.as_array()? {
        if rel.get("draft").and_then(|x| x.as_bool()).unwrap_or(false)
            || rel.get("prerelease").and_then(|x| x.as_bool()).unwrap_or(false)
        {
            continue;
        }
        let Some(tag) = rel.get("tag_name").and_then(|x| x.as_str()) else { continue };
        let Some(ver) = tag.strip_prefix("desktop-v") else { continue };
        let Some(sv) = parse_semver(ver) else { continue };
        let url = rel.get("html_url").and_then(|x| x.as_str()).unwrap_or("").to_string();
        if !url.starts_with("https://github.com/") {
            continue;
        }
        if best.as_ref().is_none_or(|(b, _)| sv > *b) {
            best = Some((sv, UpdateInfo { latest: ver.to_string(), url }));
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

/// Fetch and compute the hint; any failure means no hint and no error.
pub fn check(current: &str, http: &dyn Http) -> Option<UpdateInfo> {
    match http.get(&releases_url(), Duration::from_secs(10)) {
        Ok((200, body)) => hint(current, latest_desktop(&body)),
        _ => None,
    }
}
