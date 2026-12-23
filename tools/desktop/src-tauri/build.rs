#[path = "src/commands.rs"]
mod commands;

/// Tauri refuses a remote page every command it has no permission for, and the
/// dashboard is a remote page: naming the commands here creates the permissions
/// that lib.rs and capabilities/ui.json grant.
fn main() {
    println!("cargo:rerun-if-changed=src/commands.rs");
    let all: &'static [&'static str] = Box::leak([commands::DASHBOARD, commands::SCREENS].concat().into_boxed_slice());
    let manifest = tauri_build::AppManifest::new().commands(all);
    tauri_build::try_build(tauri_build::Attributes::new().app_manifest(manifest)).expect("tauri build script");
}
