//! S15 spike bridge: just enough of the v1.1 Manager surface for the existing frontend to run commands
//! in a PTY. Event names and payloads match v1.1 (`internal/manager/types.go`). Replaced by
//! `interm-core` in S17.

use std::path::PathBuf;
use std::sync::atomic::{AtomicU64, Ordering};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use interm_pty::{Session, ShellResolution, command_options, resolve_shell};
use serde::Serialize;
use serde_json::{Value, json};
use tauri::{AppHandle, Emitter, State};

use crate::output::CommandOutput;

/// Shared state for the spike: the shell, the cwd and the foreground session.
pub struct Bridge {
    cwd: PathBuf,
    shell: ShellResolution,
    active: Mutex<Option<Arc<Session>>>,
    size: Mutex<(u16, u16)>,
    next_id: AtomicU64,
    /// What `backdrop::apply` actually applied (`"solid"` on Linux).
    backdrop: Mutex<&'static str>,
}

impl Bridge {
    pub fn new(cwd: PathBuf) -> Self {
        Bridge {
            cwd,
            shell: resolve_shell(),
            active: Mutex::new(None),
            size: Mutex::new((120, 30)),
            next_id: AtomicU64::new(1),
            backdrop: Mutex::new("acrylic"),
        }
    }

    /// Records the backdrop the window really got, so the frontend styles itself to match.
    pub fn set_backdrop(&self, applied: &'static str) {
        *self.backdrop.lock().unwrap() = applied;
    }
}

#[derive(Serialize, Clone)]
#[serde(rename_all = "camelCase")]
struct OutputPayload<'a> {
    target_id: &'a str,
    source_id: &'a str,
    data: String,
}

#[derive(Serialize, Clone)]
#[serde(rename_all = "camelCase")]
struct CommandDonePayload {
    command: String,
    exit_code: i32,
    duration_ms: u128,
}

#[derive(Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ExecuteResult {
    started: bool,
    stacked: bool,
    #[serde(skip_serializing_if = "Option::is_none")]
    error: Option<String>,
}

/// v1.1 `DefaultSettings()` (`internal/manager/types.go`), with `windowBackdrop` set to what the window
/// actually got: `"solid"` when nothing was applied (Linux), `"acrylic"` for macOS vibrancy.
fn settings_with_backdrop(applied: &str) -> Value {
    let backdrop = match applied {
        "solid" => "solid",
        "mica" => "mica",
        _ => "acrylic",
    };
    json!({
        "exitPillMode": "persistent",
        "autoStackTimeoutMs": 1500,
        "instantStackKeywords": ["claude", "npm run dev", "pnpm dev", "dotnet watch", "vite", "uvicorn"],
        "windowBackdrop": backdrop,
        "theme": "light",
        "flashTaskbarOnAttention": true,
        "attentionSound": true,
        "attentionTone": "pure-tap",
        "newPillView": "maximize",
        // Spike: never show the agent-setup toast (agent setup arrives in S18).
        "agentSetupPrompted": true,
    })
}

#[tauri::command]
pub fn get_init_state(bridge: State<'_, Bridge>) -> Value {
    json!({
        "version": env!("CARGO_PKG_VERSION"),
        "cwd": bridge.cwd.display().to_string(),
        "shell": bridge.shell,
        "processes": [],
        "history": [],
        "settings": settings_with_backdrop(*bridge.backdrop.lock().unwrap()),
        "workspace": null,
    })
}

#[tauri::command]
pub fn execute_command(
    app: AppHandle,
    bridge: State<'_, Bridge>,
    command: String,
    force_stack: bool,
) -> ExecuteResult {
    let _ = force_stack; // pills arrive with interm-core (S17)
    let command = command.trim().to_string();
    if command.is_empty() {
        return ExecuteResult {
            started: false,
            stacked: false,
            error: None,
        };
    }
    let id = format!("proc-{}", bridge.next_id.fetch_add(1, Ordering::Relaxed));
    let _ = app.emit(
        "pty:output",
        OutputPayload {
            target_id: "main",
            source_id: &id,
            data: format!("\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m{command}\x1b[0m\r\n"),
        },
    );

    let (cols, rows) = *bridge.size.lock().unwrap();
    let opts = command_options(
        &bridge.shell,
        &command,
        Some(bridge.cwd.clone()),
        cols,
        rows,
    );
    let mut filter = CommandOutput::default();
    let emit_app = app.clone();
    let emit_id = id.clone();
    let session = match Session::spawn(opts, move |chunk| {
        let data = filter.push(chunk);
        if !data.is_empty() {
            let _ = emit_app.emit(
                "pty:output",
                OutputPayload {
                    target_id: "main",
                    source_id: &emit_id,
                    data,
                },
            );
        }
    }) {
        Ok(s) => Arc::new(s),
        Err(e) => {
            let msg = format!("{e:#}");
            let _ = app.emit(
                "pty:output",
                OutputPayload {
                    target_id: "main",
                    source_id: &id,
                    data: format!("\x1b[31m{msg}\x1b[0m\r\n"),
                },
            );
            return ExecuteResult {
                started: false,
                stacked: false,
                error: Some(msg),
            };
        }
    };
    *bridge.active.lock().unwrap() = Some(session.clone());

    let started = Instant::now();
    std::thread::spawn(move || {
        // Exit, close the pseudo console, then drain the reader, so every chunk is emitted before
        // pty:command_done.
        let code = loop {
            if let Some(code) = session.wait_closed(Duration::from_secs(3600)) {
                break code;
            }
        };
        let _ = app.emit(
            "pty:command_done",
            CommandDonePayload {
                command,
                exit_code: code,
                duration_ms: started.elapsed().as_millis(),
            },
        );
    });
    ExecuteResult {
        started: true,
        stacked: false,
        error: None,
    }
}

#[tauri::command]
pub fn send_input(bridge: State<'_, Bridge>, target_id: String, data: String) {
    let _ = target_id; // only the main pane exists in the spike
    if let Some(s) = bridge.active.lock().unwrap().as_ref() {
        let _ = s.write(data.as_bytes());
    }
}

#[tauri::command]
pub fn resize(bridge: State<'_, Bridge>, target_id: String, cols: u16, rows: u16) {
    let _ = target_id;
    *bridge.size.lock().unwrap() = (cols, rows);
    if let Some(s) = bridge.active.lock().unwrap().as_ref() {
        let _ = s.resize(cols, rows);
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn settings_report_the_backdrop_actually_applied() {
        // Linux applies nothing: the frontend must paint its opaque "solid" background.
        assert_eq!(settings_with_backdrop("solid")["windowBackdrop"], "solid");
        assert_eq!(settings_with_backdrop("mica")["windowBackdrop"], "mica");
        assert_eq!(
            settings_with_backdrop("acrylic")["windowBackdrop"],
            "acrylic"
        );
        // macOS vibrancy uses the translucent glass styling, same as acrylic.
        assert_eq!(
            settings_with_backdrop("vibrancy")["windowBackdrop"],
            "acrylic"
        );
    }
}
