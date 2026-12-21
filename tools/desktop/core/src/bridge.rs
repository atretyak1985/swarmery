//! Checks on every message the page sends the shell (contracts/desktop-bridge.md).
//! A message that fails a check is dropped without any effect.

use serde::Deserialize;

fn count(s: &str) -> usize {
    s.chars().count()
}

/// 1…128 characters of `[A-Za-z0-9:_-]`.
pub fn valid_tag(tag: &str) -> bool {
    (1..=128).contains(&count(tag)) && tag.chars().all(|c| c.is_ascii_alphanumeric() || matches!(c, ':' | '_' | '-'))
}

/// 1…200 characters.
pub fn valid_title(title: &str) -> bool {
    (1..=200).contains(&count(title))
}

/// 0…500 characters.
pub fn valid_body(body: &str) -> bool {
    count(body) <= 500
}

/// An in-app path: one leading `/`, the second character neither `/` nor `\`,
/// no scheme or host, no control characters, at most 512 characters.
pub fn valid_route(route: &str) -> bool {
    let n = count(route);
    if n == 0 || n > 512 || !route.starts_with('/') {
        return false;
    }
    if matches!(route.chars().nth(1), Some('/') | Some('\\')) {
        return false;
    }
    if route.chars().any(|c| c.is_control() || c == '\\') {
        return false;
    }
    // A scheme can only appear before the first `/`, and the route starts with
    // one, so "/x:y" is a path; refuse an embedded "://" anyway.
    !route.contains("://")
}

/// `en` or `uk`.
pub fn valid_locale(locale: &str) -> bool {
    matches!(locale, "en" | "uk")
}

#[derive(Debug, Clone, PartialEq, Eq, Deserialize)]
pub struct NotifyRequest {
    pub tag: String,
    pub title: String,
    #[serde(default)]
    pub body: String,
    pub route: String,
}

impl NotifyRequest {
    pub fn valid(&self) -> bool {
        valid_tag(&self.tag) && valid_title(&self.title) && valid_body(&self.body) && valid_route(&self.route)
    }
}

/// The event the shell sends the page: `navigate` with a checked route.
pub const NAVIGATE_EVENT: &str = "swarmery://navigate";

/// Words that must never appear in a bridge payload (SC-7). The shell asserts
/// this on every outgoing event in debug builds, and the tests on fixtures.
pub fn carries_secret(payload: &str) -> bool {
    let p = payload.to_ascii_lowercase();
    p.contains("swarmery-unlock") || p.contains("ticket") || p.contains("session") && p.contains("token")
}
