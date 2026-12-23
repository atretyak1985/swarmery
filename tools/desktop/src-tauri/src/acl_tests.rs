//! Which page may call which command, asked of Tauri itself: the real
//! configuration and capabilities, a mock window, and a handler that answers
//! every command that gets past the access check.

use tauri::test::{get_ipc_response, mock_builder, MockRuntime, INVOKE_KEY};
use tauri::webview::InvokeRequest;
use tauri::{Manager, WebviewUrl, WebviewWindow, WebviewWindowBuilder};

use crate::{commands, context, dashboard_capability, opener_plugin, MAIN};

const ORIGIN: &str = "http://127.0.0.1:7777";
const DASHBOARD_PAGE: &str = "http://127.0.0.1:7777/settings/updates";
const LOCAL_PAGE: &str = if cfg!(windows) { "http://tauri.localhost" } else { "tauri://localhost" };

fn window() -> (tauri::App<MockRuntime>, WebviewWindow<MockRuntime>) {
    let app = mock_builder()
        .invoke_handler(|invoke| {
            invoke.resolver.resolve(());
            true
        })
        .build(context())
        .expect("the app builds");
    app.add_capability(dashboard_capability(ORIGIN)).expect("the dashboard capability is valid");
    let window = WebviewWindowBuilder::new(&app, MAIN, WebviewUrl::default()).build().expect("the window builds");
    (app, window)
}

fn allowed(window: &WebviewWindow<MockRuntime>, page: &str, command: &str) -> bool {
    let request = InvokeRequest {
        cmd: command.into(),
        callback: tauri::ipc::CallbackFn(0),
        error: tauri::ipc::CallbackFn(1),
        url: page.parse().expect("a page URL"),
        body: tauri::ipc::InvokeBody::default(),
        headers: Default::default(),
        invoke_key: INVOKE_KEY.to_string(),
    };
    get_ipc_response(window, request).is_ok()
}

fn refused<'a>(window: &WebviewWindow<MockRuntime>, page: &str, list: &[&'a str]) -> Vec<&'a str> {
    list.iter().copied().filter(|c| !allowed(window, page, c)).collect()
}

#[test]
fn the_dashboard_may_call_its_commands_and_no_others() {
    let (_app, window) = window();
    assert_eq!(refused(&window, DASHBOARD_PAGE, commands::DASHBOARD), Vec::<&str>::new());
    assert_eq!(refused(&window, DASHBOARD_PAGE, commands::SCREENS), commands::SCREENS);
}

#[test]
fn the_bundled_screens_may_call_their_commands_and_no_others() {
    let (_app, window) = window();
    assert_eq!(refused(&window, LOCAL_PAGE, commands::SCREENS), Vec::<&str>::new());
    assert_eq!(refused(&window, LOCAL_PAGE, commands::DASHBOARD), commands::DASHBOARD);
}

#[test]
fn another_origin_may_call_nothing() {
    let (_app, window) = window();
    for page in ["http://127.0.0.1:7778/", "http://localhost:7777/", "https://example.com/"] {
        assert_eq!(refused(&window, page, commands::DASHBOARD), commands::DASHBOARD, "{page}");
        assert_eq!(refused(&window, page, commands::SCREENS), commands::SCREENS, "{page}");
    }
}

/// The opener plugin's script would swallow every click on an external link:
/// it cancels the click, and its own command is refused to the dashboard.
#[test]
fn no_script_takes_over_the_clicks_on_links() {
    use tauri::plugin::Plugin;
    let (_app, window) = window();
    assert!(!allowed(&window, DASHBOARD_PAGE, "plugin:opener|open_url"));
    assert!(opener_plugin::<MockRuntime>().initialization_script_2().is_none());
}

/// A command added to the handler but not to commands.rs would be refused to
/// every page, and nothing would say so.
#[test]
fn every_handled_command_is_listed() {
    let source = include_str!("lib.rs");
    let list = source.split("tauri::generate_handler![").nth(1).and_then(|s| s.split(']').next()).expect("the handler list");
    let handled: Vec<&str> = list.split(',').map(str::trim).filter(|c| !c.is_empty()).collect();
    assert_eq!(handled, [commands::DASHBOARD, commands::SCREENS].concat());
}
