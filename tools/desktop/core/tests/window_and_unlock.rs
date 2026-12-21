//! Phase 1-2: the daemon target, the unlock URL, the window's navigation rule
//! and the re-unlock gate (SC-1, SC-4, SC-5, SC-6, SC-7).

mod common;

use common::{line, FakeRunner};
use swarmery_desktop_core::target::{port_from_env, DaemonTarget, Runner};
use swarmery_desktop_core::unlock::*;

#[test]
fn port_defaults_to_7777() {
    assert_eq!(port_from_env(None), 7777);
    assert_eq!(port_from_env(Some("")), 7777);
    assert_eq!(port_from_env(Some("abc")), 7777);
    assert_eq!(port_from_env(Some("0")), 7777);
    assert_eq!(port_from_env(Some(" 8123 ")), 8123);
}

#[test]
fn origin_is_the_ip_literal_never_localhost() {
    let t = DaemonTarget::local("/Users/op", 7777);
    assert_eq!(t.origin(), "http://127.0.0.1:7777");
    assert_eq!(DaemonTarget::wsl("Ubuntu", 9000).origin(), "http://127.0.0.1:9000");
}

#[test]
fn open_print_runs_the_installed_daemon() {
    let t = DaemonTarget::local("/Users/op", 7777);
    let cmd = t.open_print_cmd();
    assert!(std::path::Path::new(&cmd.program).ends_with(".swarmery/bin/swarmery"), "{cmd:?}");
    assert!(std::path::Path::new(&cmd.program).starts_with("/Users/op"), "{cmd:?}");
    assert_eq!(cmd.args, ["open", "--print", "--port", "7777"]);
    let w = DaemonTarget::wsl("Ubuntu", 7777);
    let l = line(&w.open_print_cmd());
    assert!(l.starts_with("wsl.exe -d Ubuntu --exec sh -c"), "{l}");
    assert!(l.ends_with("open --print --port 7777"), "{l}");
    assert!(l.contains(r#""$HOME/.swarmery/bin/swarmery" "$@""#), "{l}");
}

const URL: &str = "http://127.0.0.1:7777/#swarmery-unlock=abc.def";

#[test]
fn unlock_url_is_accepted_only_on_the_daemon_origin() {
    let origin = "http://127.0.0.1:7777";
    assert!(UnlockUrl::accept(&format!("{URL}\n"), origin).is_some());
    assert!(UnlockUrl::accept("http://127.0.0.1:7778/#swarmery-unlock=x", origin).is_none());
    assert!(UnlockUrl::accept("http://localhost:7777/#swarmery-unlock=x", origin).is_none());
    assert!(UnlockUrl::accept("http://127.0.0.1:7777.evil/#swarmery-unlock=x", origin).is_none());
    assert!(UnlockUrl::accept("http://127.0.0.1:7777/", origin).is_none());
    assert!(UnlockUrl::accept("http://127.0.0.1:7777/#swarmery-unlock=", origin).is_none());
    assert!(UnlockUrl::accept("http://127.0.0.1:7777/#other=x", origin).is_none());
    assert!(UnlockUrl::accept(&format!("{URL}\n{URL}"), origin).is_none());
    assert!(UnlockUrl::accept("", origin).is_none());
}

#[test]
fn unlock_url_keeps_the_route_and_swaps_the_fragment() {
    let u = UnlockUrl::accept(URL, "http://127.0.0.1:7777").unwrap();
    assert_eq!(u.at("/"), URL);
    assert_eq!(u.at("/needs-you?tab=approvals"), "http://127.0.0.1:7777/needs-you?tab=approvals#swarmery-unlock=abc.def");
    // An invalid route falls back to the root, never to another host.
    assert_eq!(u.at("//evil.example/x"), URL);
    assert_eq!(u.at("https://evil.example"), URL);
}

#[test]
fn unlock_url_never_prints_its_ticket() {
    // SC-7: the ticket must not reach a log through Debug.
    let u = UnlockUrl::accept(URL, "http://127.0.0.1:7777").unwrap();
    let dbg = format!("{u:?}");
    assert!(!dbg.contains("abc.def"), "{dbg}");
    let out = swarmery_desktop_core::target::RunOutput { code: Some(0), stdout: URL.into(), stderr: String::new() };
    assert!(!format!("{out:?}").contains("abc.def"));
}

#[test]
fn navigation_stays_on_the_daemon_origin() {
    let o = "http://127.0.0.1:7777";
    assert_eq!(decide_navigation("http://127.0.0.1:7777/sessions/4", o), NavDecision::Allow);
    assert_eq!(decide_navigation("http://127.0.0.1:7777", o), NavDecision::Allow);
    assert_eq!(decide_navigation("tauri://localhost/index.html", o), NavDecision::Allow);
    assert_eq!(decide_navigation("http://tauri.localhost/index.html", o), NavDecision::Allow);
    // SC-4: another site goes to the system browser.
    assert_eq!(decide_navigation("https://github.com/x", o), NavDecision::OpenExternal);
    assert_eq!(decide_navigation("http://127.0.0.1:8080/", o), NavDecision::OpenExternal);
    assert_eq!(decide_navigation("http://localhost:7777/", o), NavDecision::OpenExternal);
    assert_eq!(decide_navigation("http://user@127.0.0.1:7777/", o), NavDecision::Deny);
    // SC-5: anything else is refused.
    assert_eq!(decide_navigation("file:///etc/passwd", o), NavDecision::Deny);
    assert_eq!(decide_navigation("javascript:alert(1)", o), NavDecision::Deny);
    assert_eq!(decide_navigation("data:text/html,hi", o), NavDecision::Deny);
    // Before the first unlock nothing remote is allowed.
    assert_eq!(decide_navigation("http://127.0.0.1:7777/", ""), NavDecision::OpenExternal);
}

#[test]
fn same_origin_compares_scheme_host_and_port() {
    assert!(same_origin("http://127.0.0.1:7777/a?b#c", "http://127.0.0.1:7777"));
    assert!(same_origin("HTTP://127.0.0.1:7777/", "http://127.0.0.1:7777"));
    assert!(!same_origin("https://127.0.0.1:7777/", "http://127.0.0.1:7777"));
    assert!(!same_origin("http://127.0.0.2:7777/", "http://127.0.0.1:7777"));
    assert!(same_origin("http://[::1]:7777/", "http://[::1]:7777"));
}

#[test]
fn route_of_keeps_path_and_query_but_drops_the_fragment() {
    let o = "http://127.0.0.1:7777";
    assert_eq!(route_of("http://127.0.0.1:7777/plans/7?tab=x#swarmery-unlock=old", o), "/plans/7?tab=x");
    assert_eq!(route_of("http://127.0.0.1:7777", o), "/");
    assert_eq!(route_of("http://127.0.0.1:7777?x=1", o), "/?x=1");
    assert_eq!(route_of("https://github.com/x", o), "/");
}

#[test]
fn one_unlock_at_a_time_and_signals_merge() {
    let mut g = UnlockGate::default();
    assert_eq!(g.signal(), GateStart::Run);
    assert_eq!(g.signal(), GateStart::Merged);
    assert_eq!(g.signal(), GateStart::Merged);
    // The two merged signals give exactly one more attempt.
    assert_eq!(g.finished(true, 100), GateNext::RunAgain);
    assert_eq!(g.finished(true, 101), GateNext::Idle);
    assert_eq!(g.signal(), GateStart::Run);
}

#[test]
fn three_failures_inside_a_minute_give_up() {
    let mut g = UnlockGate::default();
    for (i, t) in [0u64, 20, 40].iter().enumerate() {
        g.signal();
        let next = g.finished(false, *t);
        if i < 2 {
            assert_eq!(next, GateNext::Idle);
        } else {
            assert_eq!(next, GateNext::GiveUp);
        }
    }
    // Spread over more than a minute: no give-up.
    let mut g = UnlockGate::default();
    for t in [0u64, 50, 120] {
        g.signal();
        assert_eq!(g.finished(false, t), GateNext::Idle);
    }
}

#[test]
fn fake_runner_records_calls() {
    let r = FakeRunner::default().on("open --print", 0, URL, "");
    let out = r.run(&DaemonTarget::local("/h", 7777).open_print_cmd());
    assert!(out.ok());
    assert_eq!(r.lines().len(), 1);
}
