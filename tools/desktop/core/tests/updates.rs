//! Updating the app and the daemon: what is offered, and that a daemon update
//! waits for the new build instead of the old one still answering.

mod common;

use common::{FakeHttp, FakeRunner};
use std::time::Duration;
use swarmery_desktop_core::install::{run_daemon_update, InstallError, INSTALL_SH};
use swarmery_desktop_core::locale::{t, Locale};
use swarmery_desktop_core::probe::DaemonProbe;
use swarmery_desktop_core::state::InstallCause;
use swarmery_desktop_core::target::DaemonTarget;
use swarmery_desktop_core::update::*;

const MANIFEST: &str = "https://github.com/atretyak1985/swarmery/releases/download/desktop-v0.2.0/latest.json";

fn info(latest: &str, manifest: Option<&str>) -> UpdateInfo {
    UpdateInfo { latest: latest.into(), url: "https://github.com/x".into(), manifest: manifest.map(Into::into) }
}

fn daemon(build: &str) -> DaemonProbe {
    DaemonProbe { installed: true, reachable: true, version: "0.2.3".into(), build: build.into(), bridge: 1 }
}

fn release(asset_url: &str) -> String {
    format!(
        r#"[{{"tag_name":"desktop-v0.2.0","html_url":"https://github.com/o/r","assets":[
            {{"name":"SHA256SUMS","browser_download_url":"https://github.com/o/r/SHA256SUMS"}},
            {{"name":"latest.json","browser_download_url":"{asset_url}"}}]}}]"#
    )
}

#[test]
fn the_manifest_must_come_from_this_repository() {
    assert_eq!(latest_desktop(&release(MANIFEST)).unwrap().manifest.as_deref(), Some(MANIFEST));
    assert_eq!(latest_desktop(&release("https://evil.example/latest.json")).unwrap().manifest, None);
}

#[test]
fn the_app_installs_only_what_it_can_verify() {
    let ready = info("0.2.0", Some(MANIFEST));
    assert_eq!(app_side("0.1.0", Some(&ready), true).action, AppAction::Install);
    // No public key in this build, or the release has no manifest (yet).
    assert_eq!(app_side("0.1.0", Some(&ready), false).action, AppAction::Open);
    assert_eq!(app_side("0.1.0", Some(&info("0.2.0", None)), true).action, AppAction::Open);
    for current in ["0.2.0", "0.3.0"] {
        let side = app_side(current, Some(&ready), true);
        assert_eq!((side.action, side.latest), (AppAction::None, None));
    }
    assert_eq!(app_side("0.1.0", None, true).action, AppAction::None);
}

#[test]
fn a_source_built_daemon_is_never_offered_a_release() {
    let latest = info("9.0.0", None);
    for build in ["0.2.3-5-g41157a8", "0.2.3-dirty", "0.2.0+41157a8-dirty", ""] {
        let side = daemon_side(&daemon(build), Some(&latest));
        assert_eq!((side.state, side.latest), (DaemonUpdateState::Source, None), "{build}");
    }
    let foreground = DaemonProbe { installed: false, ..daemon("0.2.3") };
    assert_eq!(daemon_side(&foreground, Some(&latest)).state, DaemonUpdateState::Source);
}

#[test]
fn a_release_daemon_is_compared_with_the_newest_release() {
    let side = daemon_side(&daemon("0.2.3"), Some(&info("0.2.10", None)));
    assert_eq!((side.state, side.latest.as_deref()), (DaemonUpdateState::Available, Some("0.2.10")));
    assert_eq!(daemon_side(&daemon("0.2.3"), Some(&info("0.2.3", None))).state, DaemonUpdateState::UpToDate);
    assert_eq!(daemon_side(&daemon("0.2.3"), None).state, DaemonUpdateState::Unknown);
    assert_eq!(daemon_side(&DaemonProbe::default(), Some(&info("0.2.3", None))).state, DaemonUpdateState::Unknown);
}

fn health(build: &str) -> String {
    format!(r#"{{"version":"x","build":"{build}","desktopBridge":1}}"#)
}

fn target() -> DaemonTarget {
    DaemonTarget::local("/nonexistent-home", 7777)
}

#[test]
fn a_daemon_update_waits_for_the_new_build() {
    let runner = FakeRunner::default().on("/bin/bash -s", 0, "", "").on("swarmery install", 0, "", "");
    let http = FakeHttp::default()
        .on("/api/health", Ok((200, &health("0.2.3"))))
        .on("/api/health", Err("restarting"))
        .on("/api/health", Ok((200, &health("0.2.4"))));
    let r = run_daemon_update(&target(), &runner, &http, "0.2.4", &mut |_| {}, Duration::from_secs(10));
    assert_eq!(r, Ok(()));
    assert_eq!(http.urls.lock().unwrap().len(), 3);
    assert_eq!(runner.calls.lock().unwrap()[0].stdin.as_deref(), Some(INSTALL_SH));
}

#[test]
fn an_old_daemon_that_keeps_answering_is_a_timeout() {
    let runner = FakeRunner::default().on("/bin/bash -s", 0, "", "").on("swarmery install", 0, "", "");
    let http = FakeHttp::default().on("/api/health", Ok((200, &health("0.2.3"))));
    let r = run_daemon_update(&target(), &runner, &http, "0.2.4", &mut |_| {}, Duration::from_millis(20));
    assert_eq!(r, Err(InstallError::Failed(InstallCause::Timeout, String::new())));
}

#[test]
fn a_bad_download_never_reaches_the_service() {
    let runner = FakeRunner::default().on("/bin/bash -s", 1, "", "✗ checksum mismatch — the download was NOT installed");
    let r = run_daemon_update(&target(), &runner, &FakeHttp::default(), "0.2.4", &mut |_| {}, Duration::ZERO);
    assert!(matches!(r, Err(InstallError::Failed(InstallCause::Checksum, _))));
    assert_eq!(runner.calls.lock().unwrap().len(), 1);
}

#[test]
fn every_cause_has_text_in_both_languages() {
    use UpdateCause::*;
    for cause in [Network, RateLimited, Verification, NoSystemd, Service, Timeout, Replace] {
        for loc in [Locale::En, Locale::Uk] {
            assert_ne!(t(loc, cause.string_key()), cause.string_key());
        }
    }
}

#[test]
fn the_status_has_the_shape_the_dashboard_reads() {
    // tools/swarmery/web/src/lib/desktopBridge.ts, DesktopUpdateStatus.
    let status = UpdateStatus {
        app: app_side("0.1.0", Some(&info("0.2.0", Some(MANIFEST))), true),
        daemon: daemon_side(&daemon("0.2.3"), Some(&info("0.2.3", None))),
        checked_at: Some("2026-12-22T10:00:00Z".into()),
        check_failed: false,
        busy: Some(Part::App),
        progress: Some(40),
        error: Some(UpdateError { part: Part::Daemon, cause: UpdateCause::RateLimited }),
    };
    assert_eq!(
        serde_json::to_value(status).unwrap(),
        serde_json::json!({
            "app": {"version": "0.1.0", "latest": "0.2.0", "action": "install"},
            "daemon": {"version": "0.2.3", "latest": null, "state": "up_to_date"},
            "checkedAt": "2026-12-22T10:00:00Z",
            "checkFailed": false,
            "busy": "app",
            "progress": 40,
            "error": {"part": "daemon", "cause": "rate_limited"}
        })
    );
}
