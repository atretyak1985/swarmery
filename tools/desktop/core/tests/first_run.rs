//! Phase 4: the health probe, the first-run state machine and the one-click
//! install (SC-9, SC-10, SC-11, SC-12).

mod common;

use common::{FakeHttp, FakeRunner};
use std::time::Duration;
use swarmery_desktop_core::install::{self, classify_script_failure, run_install, InstallError, INSTALL_SH};
use swarmery_desktop_core::probe::{self, parse_health, DaemonProbe};
use swarmery_desktop_core::state::{decide, AppState, Event, InstallCause, Machine};
use swarmery_desktop_core::target::DaemonTarget;

const HEALTH_NEW: &str = r#"{"status":"ok","version":"0.2.0","build":"0.2.0-15-gabc","desktopBridge":1}"#;
const HEALTH_OLD: &str = r#"{"status":"ok","version":"0.2.2","build":"0.2.2"}"#;

fn p(installed: bool, reachable: bool, bridge: u32) -> DaemonProbe {
    DaemonProbe { installed, reachable, version: "0.2.0".into(), build: "b".into(), bridge }
}

#[test]
fn health_parse_reads_the_bridge_by_capability() {
    assert_eq!(parse_health(HEALTH_NEW), Some(("0.2.0".into(), "0.2.0-15-gabc".into(), 1)));
    assert_eq!(parse_health(HEALTH_OLD), Some(("0.2.2".into(), "0.2.2".into(), 0)));
    assert_eq!(parse_health("[]"), None);
    assert_eq!(parse_health("nope"), None);
}

#[test]
fn decide_covers_every_start_state() {
    assert_eq!(decide(&p(false, false, 0)), AppState::DaemonMissing);
    assert_eq!(decide(&p(true, false, 0)), AppState::DaemonDown { reason: "health".into() });
    assert_eq!(decide(&p(true, true, 0)), AppState::DaemonOutdated { version: "0.2.0".into(), build: "b".into() });
    assert_eq!(decide(&p(true, true, 1)), AppState::Unlocking);
    assert_eq!(decide(&p(true, true, 7)), AppState::Unlocking);
    // A reachable source-built daemon without the installed binary is used,
    // never replaced (US-2: "built from sources … nothing reinstalled").
    assert_eq!(decide(&p(false, true, 1)), AppState::Unlocking);
}

#[test]
fn installing_is_reachable_only_from_daemon_missing() {
    // SC-11 / FR-11: from no state where the daemon is installed.
    for probe in [p(true, false, 0), p(true, true, 0), p(true, true, 1)] {
        let mut m = Machine::default();
        m.on(Event::Probed(probe)).unwrap();
        assert!(m.on(Event::InstallRequested).is_err(), "{:?}", m.state());
    }
    let mut m = Machine::default();
    assert_eq!(m.on(Event::Probed(p(false, false, 0))).unwrap(), &AppState::DaemonMissing);
    assert_eq!(m.on(Event::InstallRequested).unwrap(), &AppState::Installing);
    assert_eq!(
        m.on(Event::InstallFailed(InstallCause::Network, "x".into())).unwrap(),
        &AppState::InstallFailed { cause: InstallCause::Network, detail: "x".into() }
    );
    assert_eq!(m.on(Event::InstallRequested).unwrap(), &AppState::Installing);
    assert_eq!(m.on(Event::InstallSucceeded).unwrap(), &AppState::Starting);
}

#[test]
fn unlock_and_relock_transitions() {
    let mut m = Machine::default();
    m.on(Event::Probed(p(true, true, 1))).unwrap();
    assert_eq!(m.on(Event::Unlocked).unwrap(), &AppState::Dashboard);
    assert_eq!(m.on(Event::Locked).unwrap(), &AppState::Dashboard);
    assert_eq!(m.on(Event::UnlockGaveUp("unlock".into())).unwrap(), &AppState::DaemonDown { reason: "unlock".into() });
    assert_eq!(m.on(Event::Retry).unwrap(), &AppState::Starting);
    m.on(Event::Probed(p(true, true, 1))).unwrap();
    assert_eq!(m.on(Event::UnlockFailed("no link token".into())).unwrap(), &AppState::DaemonDown { reason: "no link token".into() });
    assert_eq!(m.on(Event::Quit).unwrap(), &AppState::Quitting);
    assert!(m.on(Event::Retry).is_err());
}

#[test]
fn every_non_dashboard_state_has_a_screen() {
    assert_eq!(AppState::Dashboard.screen(), None);
    assert_eq!(AppState::DaemonMissing.screen(), Some("daemon_missing"));
    assert_eq!(AppState::InstallFailed { cause: InstallCause::Timeout, detail: String::new() }.screen(), Some("install_failed"));
    let json = serde_json::to_value(AppState::InstallFailed { cause: InstallCause::RateLimited, detail: "d".into() }).unwrap();
    assert_eq!(json["state"], "install_failed");
    assert_eq!(json["cause"], "rate_limited");
}

#[test]
fn embedded_install_script_is_the_repository_file() {
    // SC-10: the app runs only the script it was built with, and that is
    // scripts/install.sh byte for byte.
    use sha2::{Digest, Sha256};
    let repo = std::fs::read(concat!(env!("CARGO_MANIFEST_DIR"), "/../../../scripts/install.sh")).unwrap();
    assert_eq!(Sha256::digest(INSTALL_SH), Sha256::digest(&repo));
}

#[test]
fn embedded_install_script_has_unix_line_endings() {
    // It runs through `bash -s` inside WSL2; a CRLF checkout would break it.
    assert!(!INSTALL_SH.contains(&b'\r'), "scripts/install.sh has CR bytes (check .gitattributes)");
    assert!(INSTALL_SH.starts_with(b"#!/bin/bash"));
}

#[test]
fn failure_markers_exist_in_the_real_script() {
    // The classifier keys on lines the script really prints.
    let script = String::from_utf8_lossy(INSTALL_SH);
    for marker in ["rate-limited", "checksum mismatch", "is not listed in SHA256SUMS", "could not read"] {
        assert!(script.contains(marker), "install.sh no longer prints {marker:?}");
    }
    assert_eq!(classify_script_failure("✗ GitHub API rate-limited. Pin a release and retry:"), InstallCause::RateLimited);
    assert_eq!(classify_script_failure("✗ checksum mismatch — the download was NOT installed"), InstallCause::Checksum);
    assert_eq!(classify_script_failure("✗ swarmery-v1-darwin-arm64 is not listed in SHA256SUMS for x"), InstallCause::Checksum);
    assert_eq!(classify_script_failure("✗ could not read https://api.github.com/... (HTTP 000)"), InstallCause::Network);
    assert_eq!(classify_script_failure("curl: (6) Could not resolve host: github.com"), InstallCause::Network);
}

fn local(home: &std::path::Path) -> DaemonTarget {
    DaemonTarget::local(home, 7777)
}

fn temp_home(tag: &str) -> std::path::PathBuf {
    let d = std::env::temp_dir().join(format!("swd-home-{tag}-{}", std::process::id()));
    let _ = std::fs::remove_dir_all(&d);
    std::fs::create_dir_all(&d).unwrap();
    d
}

#[test]
fn install_refuses_when_the_daemon_is_installed() {
    let home = temp_home("installed");
    let bin = DaemonTarget::local_bin(&home);
    std::fs::create_dir_all(bin.parent().unwrap()).unwrap();
    std::fs::write(&bin, b"original").unwrap();
    let runner = FakeRunner::default();
    let http = FakeHttp::default();
    let r = run_install(&local(&home), &runner, &http, &mut |_| {}, Duration::from_millis(10));
    assert_eq!(r, Err(InstallError::AlreadyInstalled));
    assert!(runner.lines().is_empty(), "ran {:?}", runner.lines());
    assert_eq!(std::fs::read(&bin).unwrap(), b"original");
}

#[test]
fn install_runs_the_embedded_script_then_registers_and_waits() {
    let home = temp_home("fresh");
    let runner = FakeRunner::default()
        .on("/bin/bash -s", 0, "• downloading swarmery-v0.2.2-darwin-arm64\n✓ sha256 verified\n", "")
        .on("swarmery install", 0, "✓ service registered\n", "");
    let http = FakeHttp::default().on("/api/health", Err("refused")).on("/api/health", Ok((200, HEALTH_NEW)));
    let mut lines = Vec::new();
    let r = run_install(&local(&home), &runner, &http, &mut |l| lines.push(l.to_string()), Duration::from_secs(5));
    assert_eq!(r, Ok(()));
    let calls = runner.calls.lock().unwrap();
    assert_eq!(calls.len(), 2);
    assert_eq!(calls[0].stdin.as_deref(), Some(INSTALL_SH));
    assert!(calls[0].args == ["-s"]);
    assert!(std::path::Path::new(&calls[1].program).ends_with(".local/bin/swarmery") && calls[1].args == ["install"]);
    assert!(lines.iter().any(|l| l.contains("sha256 verified")), "{lines:?}");
    // Nothing was downloaded by the app itself except health checks.
    assert!(http.urls.lock().unwrap().iter().all(|u| u.ends_with("/api/health")));
}

#[test]
fn install_failures_name_their_cause() {
    let home = temp_home("fail");
    let t = local(&home);
    let http = FakeHttp::default().on("/api/health", Err("refused"));
    let cases = [
        ("✗ GitHub API rate-limited. Pin a release and retry:", InstallCause::RateLimited),
        ("✗ checksum mismatch — the download was NOT installed", InstallCause::Checksum),
        ("✗ could not read https://api.github.com/repos/x/releases (HTTP 000)", InstallCause::Network),
    ];
    for (stderr, cause) in cases {
        let runner = FakeRunner::default().on("/bin/bash -s", 1, "", stderr);
        match run_install(&t, &runner, &http, &mut |_| {}, Duration::from_millis(10)) {
            Err(InstallError::Failed(c, detail)) => {
                assert_eq!(c, cause);
                assert!(detail.contains(stderr.trim_start_matches("✗ ")), "{detail}");
            }
            other => panic!("{other:?}"),
        }
    }
    let runner = FakeRunner::default().on("/bin/bash -s", 0, "", "").on("swarmery install", 1, "", "launchctl: boom");
    assert!(matches!(
        run_install(&t, &runner, &http, &mut |_| {}, Duration::from_millis(10)),
        Err(InstallError::Failed(InstallCause::Service, d)) if d.contains("boom")
    ));
    let runner = FakeRunner::default().on("/bin/bash -s", 0, "", "").on("swarmery install", 0, "", "");
    assert!(matches!(
        run_install(&t, &runner, &http, &mut |_| {}, Duration::from_millis(50)),
        Err(InstallError::Failed(InstallCause::Timeout, _))
    ));
}

#[test]
fn probe_reads_install_and_health() {
    let home = temp_home("probe");
    let http = FakeHttp::default().on("/api/health", Ok((200, HEALTH_OLD)));
    let pr = probe::probe(&local(&home), &FakeRunner::default(), &http);
    assert!(!pr.installed && pr.reachable && pr.bridge == 0);
    assert!(!pr.compatible());
    let _ = install::tail("a\n\nb\nc", 2);
    assert_eq!(install::tail("a\n\nb\nc", 2), "b\nc");
}
