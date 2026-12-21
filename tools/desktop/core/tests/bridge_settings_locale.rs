//! Phase 3: bridge message checks (SC-5, SC-7), the settings file and the
//! shell's own strings (SC-20).

use swarmery_desktop_core::bridge::*;
use swarmery_desktop_core::locale::{self, Locale};
use swarmery_desktop_core::settings::Settings;

#[test]
fn tag_rules() {
    assert!(valid_tag("approval:42"));
    assert!(valid_tag("session:9"));
    assert!(valid_tag(&"a".repeat(128)));
    assert!(!valid_tag(""));
    assert!(!valid_tag(&"a".repeat(129)));
    assert!(!valid_tag("has space"));
    assert!(!valid_tag("<script>"));
    assert!(!valid_tag("approval/42"));
}

#[test]
fn title_and_body_lengths_count_characters() {
    assert!(valid_title("Потрібне погодження"));
    assert!(valid_title(&"й".repeat(200)));
    assert!(!valid_title(&"й".repeat(201)));
    assert!(!valid_title(""));
    assert!(valid_body(""));
    assert!(valid_body(&"ї".repeat(500)));
    assert!(!valid_body(&"ї".repeat(501)));
}

#[test]
fn route_rules() {
    for ok in ["/", "/needs-you", "/needs-you?tab=approvals", "/sessions/12", "/plans/097?x=a:b"] {
        assert!(valid_route(ok), "{ok}");
    }
    for bad in [
        "",
        "needs-you",
        "//evil.example/x",
        "/\\evil.example",
        "https://evil.example",
        "/x://y",
        "/a\nb",
        "/a\\b",
        &format!("/{}", "a".repeat(512)),
    ] {
        assert!(!valid_route(bad), "{bad:?}");
    }
}

#[test]
fn locale_rule() {
    assert!(valid_locale("en"));
    assert!(valid_locale("uk"));
    assert!(!valid_locale("ru"));
    assert!(!valid_locale("EN"));
}

#[test]
fn notify_request_from_json() {
    let ok: NotifyRequest =
        serde_json::from_str(r#"{"tag":"approval:1","title":"t","body":"b","route":"/needs-you?tab=approvals"}"#).unwrap();
    assert!(ok.valid());
    let no_body: NotifyRequest = serde_json::from_str(r#"{"tag":"a","title":"t","route":"/"}"#).unwrap();
    assert!(no_body.valid());
    let bad: NotifyRequest = serde_json::from_str(r#"{"tag":"a","title":"t","route":"//x"}"#).unwrap();
    assert!(!bad.valid());
}

#[test]
fn navigate_payload_carries_no_secret() {
    let payload = serde_json::json!({ "route": "/sessions/9" }).to_string();
    assert!(!carries_secret(&payload));
    assert!(carries_secret(r#"{"route":"/#swarmery-unlock=x"}"#));
    assert!(carries_secret(r#"{"ticket":"x"}"#));
}

#[test]
fn settings_missing_file_gives_defaults() {
    let dir = std::env::temp_dir().join(format!("swd-settings-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    let s = Settings::load(&dir.join("settings.json"));
    assert_eq!(s, Settings::fresh());
}

#[test]
fn settings_round_trip_is_atomic_and_drops_unknown_fields() {
    let dir = std::env::temp_dir().join(format!("swd-settings-rt-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&dir);
    let path = dir.join("settings.json");
    std::fs::create_dir_all(&dir).unwrap();
    std::fs::write(&path, r#"{"schema":1,"locale":"uk","wslDistro":"Ubuntu","extra":"x"}"#).unwrap();
    let mut s = Settings::load(&path);
    assert_eq!(s.locale.as_deref(), Some("uk"));
    assert_eq!(s.wsl_distro.as_deref(), Some("Ubuntu"));
    s.last_update_check = Some("2026-12-19T10:00:00Z".into());
    s.save(&path).unwrap();
    let text = std::fs::read_to_string(&path).unwrap();
    assert!(!text.contains("extra"), "{text}");
    assert!(text.contains("\"lastUpdateCheck\""), "{text}");
    // No temp file left behind.
    let leftovers: Vec<_> = std::fs::read_dir(&dir).unwrap().filter_map(|e| e.ok()).collect();
    assert_eq!(leftovers.len(), 1);
    // Nothing secret ever goes in.
    for word in ["ticket", "session", "token", "http", "7777"] {
        assert!(!text.contains(word), "{word} in {text}");
    }
}

#[test]
fn settings_garbage_or_newer_schema_falls_back() {
    let dir = std::env::temp_dir().join(format!("swd-settings-bad-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("settings.json");
    std::fs::write(&path, "not json").unwrap();
    assert_eq!(Settings::load(&path), Settings::fresh());
    std::fs::write(&path, r#"{"schema":2,"locale":"uk"}"#).unwrap();
    assert_eq!(Settings::load(&path), Settings::fresh());
    std::fs::write(&path, r#"{"schema":1,"locale":"de"}"#).unwrap();
    assert_eq!(Settings::load(&path).locale, None);
}

#[test]
fn locale_saved_choice_wins_then_system() {
    assert_eq!(locale::resolve(Some("en"), Some("uk-UA")), Locale::En);
    assert_eq!(locale::resolve(None, Some("uk-UA")), Locale::Uk);
    assert_eq!(locale::resolve(None, Some("uk_UA.UTF-8")), Locale::Uk);
    assert_eq!(locale::resolve(None, Some("en-US")), Locale::En);
    assert_eq!(locale::resolve(None, Some("ru-RU")), Locale::En);
    assert_eq!(locale::resolve(None, None), Locale::En);
    assert_eq!(locale::resolve(Some("bogus"), Some("uk")), Locale::Uk);
}

#[test]
fn both_string_tables_have_the_same_keys_and_placeholders() {
    let en = locale::all(Locale::En);
    let uk = locale::all(Locale::Uk);
    let ek: Vec<_> = en.keys().collect();
    let uk_keys: Vec<_> = uk.keys().collect();
    assert_eq!(ek, uk_keys);
    let ph = |s: &str| {
        let mut v: Vec<String> = s.split('{').skip(1).filter_map(|p| p.split_once('}').map(|(a, _)| a.to_string())).collect();
        v.sort();
        v
    };
    for (k, v) in en {
        assert_eq!(ph(v), ph(&uk[k]), "placeholders of {k}");
        assert!(!uk[k].is_empty(), "{k}");
    }
}

#[test]
fn strings_follow_the_locale() {
    assert_eq!(locale::t(Locale::En, "tray.open"), "Open dashboard");
    assert_eq!(locale::t(Locale::Uk, "tray.open"), "Відкрити дашборд");
    assert_eq!(locale::tf(Locale::Uk, "tray.needsYou", &[("count", "3")]), "Потребує вас: 3");
    assert_eq!(locale::t(Locale::En, "no.such.key"), "no.such.key");
}

#[test]
fn every_state_screen_and_cause_has_strings() {
    for screen in ["starting", "daemon_missing", "installing", "install_failed", "daemon_down", "daemon_outdated", "wsl_missing", "distro_choice"] {
        let k = format!("screen.{screen}.title");
        assert_ne!(locale::t(Locale::En, &k), k);
    }
    for cause in ["rate_limited", "network", "checksum", "no_systemd", "service", "timeout"] {
        let k = format!("cause.{cause}");
        assert_ne!(locale::t(Locale::Uk, &k), k);
    }
}
