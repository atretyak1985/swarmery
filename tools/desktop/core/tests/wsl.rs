//! Phase 7: WSL2 transport and distro choice (SC-24, SC-25), plus the Windows
//! command lines of phase 8 (SC-26, SC-27).

mod common;

use common::{line, FakeRunner};
use swarmery_desktop_core::install::{run_install, InstallError, INSTALL_SH};
use swarmery_desktop_core::probe;
use swarmery_desktop_core::state::InstallCause;
use swarmery_desktop_core::target::DaemonTarget;
use swarmery_desktop_core::wsl::*;

const LIST: &str = "  NAME                   STATE           VERSION\r\n* Ubuntu                 Running         2\r\n  docker-desktop         Stopped         2\r\n  Debian                 Stopped         2\r\n  Legacy                 Stopped         1\r\n";

fn utf16(s: &str, bom: bool) -> Vec<u8> {
    let mut v = if bom { vec![0xFF, 0xFE] } else { vec![] };
    for u in s.encode_utf16() {
        v.extend_from_slice(&u.to_le_bytes());
    }
    v
}

#[test]
fn decodes_utf16le_with_or_without_bom_and_utf8() {
    assert_eq!(decode_output(&utf16(LIST, true)), LIST);
    assert_eq!(decode_output(&utf16(LIST, false)), LIST);
    assert_eq!(decode_output(LIST.as_bytes()), LIST);
}

#[test]
fn parses_the_verbose_list() {
    let d = parse_list_verbose(LIST);
    assert_eq!(d.len(), 4);
    assert_eq!(d[0], Distro { name: "Ubuntu".into(), running: true, version: 2, default: true });
    assert_eq!(d[3].version, 1);
    assert!(parse_list_verbose("Windows Subsystem for Linux has no installed distributions.").is_empty());
}

#[test]
fn usable_drops_wsl1_and_service_distros_default_first() {
    let d = parse_list_verbose("  NAME STATE VERSION\n  Debian Stopped 2\n* Ubuntu-22.04 Running 2\n  rancher-desktop Stopped 2\n  podman-machine-default Running 2\n");
    assert_eq!(usable(&d), vec!["Ubuntu-22.04".to_string(), "Debian".to_string()]);
    assert_eq!(usable(&parse_list_verbose(LIST)), vec!["Ubuntu".to_string(), "Debian".to_string()]);
}

fn names(v: &[&str]) -> Vec<String> {
    v.iter().map(|s| s.to_string()).collect()
}

#[test]
fn choose_follows_d12() {
    let all = names(&["Ubuntu", "Debian"]);
    // One distro with the daemon: no question.
    assert_eq!(choose(None, &all, &names(&["Debian"])), DistroPick::Use("Debian".into()));
    // Several: ask among those that have it.
    assert_eq!(choose(None, &all, &all), DistroPick::Ask(all.clone()));
    // A saved choice that still exists: no question after a restart.
    assert_eq!(choose(Some("Ubuntu"), &all, &all), DistroPick::Use("Ubuntu".into()));
    // A saved choice that is gone: choose again.
    assert_eq!(choose(Some("Gone"), &all, &all), DistroPick::Ask(all.clone()));
    // None has it: the only distro (first run follows), or ask.
    assert_eq!(choose(None, &names(&["Ubuntu"]), &[]), DistroPick::Use("Ubuntu".into()));
    assert_eq!(choose(None, &all, &[]), DistroPick::Ask(all));
}

#[test]
fn lookup_reports_missing_wsl() {
    // wsl.exe absent or failing → WslMissing (SC-25).
    assert_eq!(lookup(&FakeRunner::default()), WslLookup::Missing);
    let r = FakeRunner::default().on("wsl.exe -l -v", 1, "", "WSL is not installed");
    assert_eq!(lookup(&r), WslLookup::Missing);
    let r = FakeRunner::default().on("wsl.exe -l -v", 0, "  NAME STATE VERSION\n  Old Stopped 1\n", "");
    assert_eq!(lookup(&r), WslLookup::Missing);
    let r = FakeRunner::default().on("wsl.exe -l -v", 0, LIST, "");
    assert_eq!(lookup(&r), WslLookup::Found(names(&["Ubuntu", "Debian"])));
}

#[test]
fn wsl_commands_run_inside_the_distro() {
    let t = DaemonTarget::wsl("Ubuntu", 7777);
    assert_eq!(t.origin(), "http://127.0.0.1:7777");
    assert!(line(&t.installed_check_cmd().unwrap()).starts_with("wsl.exe -d Ubuntu --exec sh -c test -x"));
    assert_eq!(line(&t.keepalive_cmd().unwrap()), "wsl.exe -d Ubuntu --exec sleep infinity");
    let install = t.install_script_cmd(INSTALL_SH);
    assert_eq!(line(&install), "wsl.exe -d Ubuntu --exec bash -s");
    assert_eq!(install.stdin.as_deref(), Some(INSTALL_SH));
    assert!(line(&t.service_install_cmd()).contains(r#""$HOME/.local/bin/swarmery" install"#));
    assert!(line(&t.systemd_check_cmd().unwrap()).contains("/proc/1/comm"));
    // A local target has none of the WSL-only commands.
    let l = DaemonTarget::local("/h", 7777);
    assert!(l.keepalive_cmd().is_none() && l.systemd_check_cmd().is_none() && l.installed_check_cmd().is_none());
}

#[test]
fn installed_check_goes_through_wsl() {
    let t = DaemonTarget::wsl("Ubuntu", 7777);
    let yes = FakeRunner::default().on("test -x", 0, "", "");
    assert!(probe::is_installed(&t, &yes));
    let no = FakeRunner::default().on("test -x", 1, "", "");
    assert!(!probe::is_installed(&t, &no));
}

#[test]
fn wsl_install_without_systemd_stops_before_the_service() {
    let t = DaemonTarget::wsl("Ubuntu", 7777);
    let http = common::FakeHttp::default();
    let r = FakeRunner::default()
        .on("test -x", 1, "", "")
        .on("--exec bash -s", 0, "✓ installed", "")
        .on("/proc/1/comm", 1, "", "");
    let res = run_install(&t, &r, &http, &mut |_| {}, std::time::Duration::from_millis(10));
    assert_eq!(res, Err(InstallError::Failed(InstallCause::NoSystemd, String::new())));
    assert!(!r.lines().iter().any(|l| l.contains("swarmery\" install")), "{:?}", r.lines());
}

#[test]
fn wsl_install_refuses_when_already_installed() {
    let t = DaemonTarget::wsl("Ubuntu", 7777);
    let r = FakeRunner::default().on("test -x", 0, "", "");
    let res = run_install(&t, &r, &common::FakeHttp::default(), &mut |_| {}, std::time::Duration::from_millis(10));
    assert_eq!(res, Err(InstallError::AlreadyInstalled));
    assert_eq!(r.lines().len(), 1);
}

#[test]
fn decodes_a_utf16_stream_a_line_reader_split() {
    // What a UTF-8 line reader makes of UTF-16LE output: the '\n' byte is
    // dropped and its NUL partner starts the next line.
    let raw = utf16(LIST, false);
    let text = String::from_utf8_lossy(&raw).into_owned();
    let rejoined: String = text.lines().map(|l| format!("{l}\n")).collect();
    let d = parse_list_verbose(&decode_output(rejoined.as_bytes()));
    assert_eq!(usable(&d), names(&["Ubuntu", "Debian"]));
}
