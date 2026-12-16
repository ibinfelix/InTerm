// Release builds are GUI-subsystem apps on Windows (no console window).
#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]

use interm_app::{backdrop, bridge};
use tauri::Manager;

fn main() {
    let cwd = std::env::current_dir().unwrap_or_else(|_| std::path::PathBuf::from("."));
    tauri::Builder::default()
        .manage(bridge::Bridge::new(cwd))
        .invoke_handler(tauri::generate_handler![
            bridge::get_init_state,
            bridge::execute_command,
            bridge::send_input,
            bridge::resize,
        ])
        .setup(|app| {
            if let Some(window) = app.get_webview_window("main") {
                // Spike: v1.1 defaults (acrylic, light). Settings drive this from S17.
                let applied = backdrop::apply(&window, "acrylic", false).unwrap_or_else(|e| {
                    eprintln!("backdrop: {e}");
                    "solid"
                });
                app.state::<bridge::Bridge>().set_backdrop(applied);
            }
            Ok(())
        })
        .run(tauri::generate_context!())
        .expect("error while running InTerm");
}
