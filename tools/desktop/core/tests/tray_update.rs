//! Phase 5: the tray badge and the new-release hint (SC-14, SC-15, SC-16, SC-21).

mod common;

use common::FakeHttp;
use swarmery_desktop_core::tray::*;
use swarmery_desktop_core::update::*;

const QUEUE: &str = r#"{"items":[{"kind":"approval","id":1},{"kind":"phase"},{"kind":"failed"}],"generatedAt":"x"}"#;

#[test]
fn needs_you_kinds_are_read() {
    assert_eq!(parse_needs_you(QUEUE), Some(vec!["approval".into(), "phase".into(), "failed".into()]));
    assert_eq!(parse_needs_you(r#"{"items":[]}"#), Some(vec![]));
    assert_eq!(parse_needs_you(r#"{"nope":1}"#), None);
    assert_eq!(parse_needs_you("garbage"), None);
}

#[test]
fn count_equals_the_queue_and_urgent_means_approval_or_question() {
    let mut t = TrayTracker::default();
    let s = t.observe(Some(vec!["approval".into(), "phase".into(), "failed".into()])).clone();
    assert_eq!((s.count, s.urgent, s.daemon), (3, true, DaemonHealth::Up));
    let s = t.observe(Some(vec!["question".into()])).clone();
    assert!(s.urgent && s.count == 1);
    for kinds in [vec!["phase"], vec!["stalled_phase", "awaiting_reply", "failed", "worktree_cleanup", "prod_deploy_local"], vec!["brand_new_kind"]] {
        let s = t.observe(Some(kinds.iter().map(|k| k.to_string()).collect())).clone();
        assert!(!s.urgent, "{kinds:?}");
        assert_eq!(s.count, kinds.len());
    }
}

#[test]
fn down_after_two_failed_polls_and_back_on_answer() {
    let mut t = TrayTracker::default();
    t.observe(Some(vec!["phase".into()]));
    assert_eq!(t.observe(None).daemon, DaemonHealth::Up);
    assert_eq!(t.observe(None).daemon, DaemonHealth::Down);
    assert_eq!(icon_base(t.state()), IconBase::Down);
    let s = t.observe(Some(vec![])).clone();
    assert_eq!(s.daemon, DaemonHealth::Up);
    assert_eq!(icon_base(&s), IconBase::Normal);
}

#[test]
fn poll_hits_needs_you_on_the_origin() {
    let http = FakeHttp::default().on("/api/needs-you", Ok((200, QUEUE)));
    assert_eq!(poll("http://127.0.0.1:7777", &http).map(|k| k.len()), Some(3));
    assert_eq!(http.urls.lock().unwrap()[0], "http://127.0.0.1:7777/api/needs-you");
    let down = FakeHttp::default().on("/api/needs-you", Ok((502, "")));
    assert_eq!(poll("http://127.0.0.1:7777", &down), None);
    assert!(POLL_INTERVAL.as_secs() <= 5);
}

#[test]
fn badge_text_rules() {
    assert_eq!(badge_text(0), None);
    assert_eq!(badge_text(1).as_deref(), Some("1"));
    assert_eq!(badge_text(9).as_deref(), Some("9"));
    assert_eq!(badge_text(10).as_deref(), Some("9+"));
    assert_eq!(badge_text(250).as_deref(), Some("9+"));
}

fn px(img: &[u8], size: u32, x: u32, y: u32) -> [u8; 4] {
    let i = ((y * size + x) * 4) as usize;
    [img[i], img[i + 1], img[i + 2], img[i + 3]]
}

fn has_rgb(img: &[u8], rgb: [u8; 3]) -> bool {
    img.chunks(4).any(|p| p[3] == 0xff && p[..3] == rgb)
}

#[test]
fn icon_is_painted_from_the_state() {
    let size = 32;
    let normal = TrayState { count: 0, urgent: false, daemon: DaemonHealth::Up, update: None };
    let img = render_icon(&normal, size);
    assert_eq!(img.len(), (size * size * 4) as usize);
    assert_eq!(px(&img, size, 16, 16)[..3], NORMAL_RGB);
    assert!(!has_rgb(&img, DIGIT_RGB), "zero draws no digits");
    assert_eq!(px(&img, size, 0, 0)[3], 0, "corners are transparent");

    let urgent = TrayState { count: 3, urgent: true, ..normal.clone() };
    let img = render_icon(&urgent, size);
    assert!(has_rgb(&img, URGENT_RGB) && has_rgb(&img, DIGIT_RGB));

    let down = TrayState { count: 3, urgent: true, daemon: DaemonHealth::Down, update: None };
    let img = render_icon(&down, size);
    assert!(has_rgb(&img, DOWN_RGB));
    assert!(!has_rgb(&img, URGENT_RGB) && !has_rgb(&img, DIGIT_RGB), "down wins over everything");
    assert_eq!(px(&img, size, 16, 16)[3], 0, "down is a hollow ring");

    // Different counts paint different icons.
    let a = render_icon(&TrayState { count: 1, ..normal.clone() }, size);
    let b = render_icon(&TrayState { count: 7, ..normal.clone() }, size);
    let c = render_icon(&TrayState { count: 12, ..normal }, size);
    assert_ne!(a, b);
    assert_ne!(b, c);
}

const RELEASES: &str = r#"[
  {"tag_name":"desktop-v0.3.0","html_url":"https://github.com/o/r/releases/tag/desktop-v0.3.0","draft":true,"prerelease":false},
  {"tag_name":"desktop-v0.2.1","html_url":"https://github.com/o/r/releases/tag/desktop-v0.2.1","draft":false,"prerelease":true},
  {"tag_name":"swarmery-v9.9.9","html_url":"https://github.com/o/r/releases/tag/swarmery-v9.9.9","draft":false,"prerelease":false},
  {"tag_name":"desktop-v0.1.10","html_url":"https://github.com/o/r/releases/tag/desktop-v0.1.10","draft":false,"prerelease":false},
  {"tag_name":"desktop-v0.1.9","html_url":"https://github.com/o/r/releases/tag/desktop-v0.1.9","draft":false,"prerelease":false},
  {"tag_name":"notch-v1.0.0","html_url":"https://github.com/o/r/releases/tag/notch-v1.0.0","draft":false,"prerelease":false}
]"#;

#[test]
fn latest_desktop_release_skips_drafts_prereleases_and_other_tools() {
    let info = latest_desktop(RELEASES).unwrap();
    assert_eq!(info.latest, "0.1.10");
    assert!(info.url.ends_with("desktop-v0.1.10"));
    assert_eq!(latest_desktop("not json"), None);
    assert_eq!(latest_desktop("[]"), None);
}

#[test]
fn hint_only_for_a_newer_release() {
    assert!(hint("0.1.0", latest_desktop(RELEASES)).is_some());
    assert!(hint("0.1.10", latest_desktop(RELEASES)).is_none());
    assert!(hint("0.2.0", latest_desktop(RELEASES)).is_none());
    assert_eq!(parse_semver("1.2.3"), Some(Semver(1, 2, 3)));
    assert_eq!(parse_semver("v1.2.3"), Some(Semver(1, 2, 3)));
    assert_eq!(parse_semver("1.2"), None);
    assert_eq!(parse_semver("1.2.3-rc1"), None);
}

#[test]
fn check_is_silent_on_errors_and_reads_only_the_releases_list() {
    let http = FakeHttp::default().on("releases?per_page=100", Ok((200, RELEASES)));
    let found = fetch(&http).unwrap();
    assert_eq!(found.desktop.map(|i| i.latest), Some("0.1.10".into()));
    assert_eq!(found.daemon.map(|i| i.latest), Some("9.9.9".into()));
    assert_eq!(http.urls.lock().unwrap().as_slice(), [releases_url()]);
    assert!(releases_url().starts_with("https://api.github.com/repos/"));
    for answer in [Ok((403, "rate limited")), Ok((200, "{}")), Err("offline")] {
        let http = FakeHttp::default().on("releases?per_page=100", answer);
        assert_eq!(fetch(&http), None);
    }
}

#[test]
fn daily_check_due() {
    let now = swarmery_desktop_core::time::parse_rfc3339("2026-12-20T10:00:00Z").unwrap();
    assert!(check_due(None, now));
    assert!(check_due(Some("garbage"), now));
    assert!(!check_due(Some("2026-12-20T09:00:00Z"), now));
    assert!(check_due(Some("2026-12-19T09:59:59Z"), now));
    assert_eq!(swarmery_desktop_core::time::format_rfc3339(now), "2026-12-20T10:00:00Z");
    assert_eq!(swarmery_desktop_core::time::parse_rfc3339("2026-12-20T10:00:00.123Z"), Some(now));
    assert_eq!(swarmery_desktop_core::time::format_rfc3339(0), "1970-01-01T00:00:00Z");
}
