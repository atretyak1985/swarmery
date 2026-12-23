//! The system's close, minimise and zoom buttons (macOS).

use objc2_app_kit::{NSWindow, NSWindowButton};
use tauri::WebviewWindow;

/// Call on the main thread, as AppKit requires.
pub fn set_hidden(window: &WebviewWindow, hidden: bool) {
    let Ok(ptr) = window.ns_window() else { return };
    // SAFETY: Tauri returns the live NSWindow of a window it still holds, and this
    // runs on the main thread, so the pointer is valid for the calls below.
    let Some(ns_window) = (unsafe { ptr.cast::<NSWindow>().as_ref() }) else { return };
    for kind in [NSWindowButton::CloseButton, NSWindowButton::MiniaturizeButton, NSWindowButton::ZoomButton] {
        if let Some(button) = ns_window.standardWindowButton(kind) {
            button.setHidden(hidden);
        }
    }
}
