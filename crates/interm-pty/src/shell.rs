//! Shell resolution and the shell-integration contract (SRS v2.3 FR-1), port of `internal/pty/shell.go`.

use std::path::PathBuf;

use serde::Serialize;

use crate::SessionOptions;

/// Printed by the wrapper once the shell has started, right before the user command. The FR-3
/// auto-stack timer starts here, so shell cold-start time never detaches short commands.
pub const START_SENTINEL: &str = "\x1b]777;INTERM_START\x07";

/// The shell InTerm runs commands in. Serializes like v1.1 (`path`, `kind`, `isFallback`).
#[derive(Debug, Clone, PartialEq, Eq, Serialize)]
#[serde(rename_all = "camelCase")]
pub struct ShellResolution {
    pub path: String,
    pub kind: String,
    pub is_fallback: bool,
}

/// Windows: `pwsh` (PowerShell 7+) on PATH, else Windows PowerShell. Unix: `$SHELL`, else `/bin/sh`.
pub fn resolve_shell() -> ShellResolution {
    #[cfg(windows)]
    {
        resolve_powershell()
    }
    #[cfg(unix)]
    {
        resolve_shell_from(std::env::var("SHELL").ok().as_deref())
    }
}

#[cfg(windows)]
fn resolve_powershell() -> ShellResolution {
    if let Ok(p) = which::which("pwsh") {
        return ShellResolution {
            path: p.display().to_string(),
            kind: "pwsh".into(),
            is_fallback: false,
        };
    }
    let fallback = which::which("powershell")
        .map(|p| p.display().to_string())
        .unwrap_or_else(|_| {
            let root = std::env::var("SystemRoot").unwrap_or_else(|_| r"C:\Windows".into());
            format!(r"{root}\System32\WindowsPowerShell\v1.0\powershell.exe")
        });
    ShellResolution {
        path: fallback,
        kind: "powershell".into(),
        is_fallback: true,
    }
}

/// Resolves the Unix shell from a `$SHELL` value. An unset value, or one that is not an executable
/// file, falls back to `/bin/sh`.
#[cfg(unix)]
pub fn resolve_shell_from(env_shell: Option<&str>) -> ShellResolution {
    use std::os::unix::fs::PermissionsExt;
    let usable = |p: &str| {
        std::fs::metadata(p).is_ok_and(|m| m.is_file() && m.permissions().mode() & 0o111 != 0)
    };
    match env_shell.filter(|p| !p.is_empty() && usable(p)) {
        Some(p) => ShellResolution {
            path: p.into(),
            kind: file_name(p),
            is_fallback: false,
        },
        None => ShellResolution {
            path: "/bin/sh".into(),
            kind: "sh".into(),
            is_fallback: true,
        },
    }
}

#[cfg(unix)]
fn file_name(p: &str) -> String {
    std::path::Path::new(p)
        .file_name()
        .map(|n| n.to_string_lossy().into_owned())
        .unwrap_or_default()
}

/// Builds the session that runs `command` under the contract: sentinel first, then the command, and
/// the command's own exit code as the session's exit code.
pub fn command_options(
    shell: &ShellResolution,
    command: &str,
    cwd: Option<PathBuf>,
    cols: u16,
    rows: u16,
) -> SessionOptions {
    SessionOptions {
        program: shell.path.clone(),
        args: wrapper_args(command),
        cwd,
        env: vec![],
        cols,
        rows,
    }
}

#[cfg(windows)]
fn wrapper_args(command: &str) -> Vec<String> {
    // Same script as v1.1 `BuildInteractiveCommandLine`: UTF-8 console, sentinel, exact exit code
    // from both native programs ($LASTEXITCODE) and cmdlets ($?).
    let script = format!(
        "$OutputEncoding = [Console]::InputEncoding = [Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false); \
         [Console]::Write([char]27 + ']777;INTERM_START' + [char]7); \
         $LASTEXITCODE = 0; \
         {command}; \
         $__ok = $?; \
         if ($LASTEXITCODE -ne 0) {{ exit $LASTEXITCODE }} elseif (-not $__ok) {{ exit 1 }} else {{ exit 0 }}"
    );
    vec![
        "-NoLogo".into(),
        "-NoProfile".into(),
        "-EncodedCommand".into(),
        encode_powershell(&script),
    ]
}

/// UTF-16LE + base64, the encoding `-EncodedCommand` expects. Avoids all command-line quoting issues.
#[cfg(windows)]
fn encode_powershell(script: &str) -> String {
    use base64::Engine;
    let bytes: Vec<u8> = script.encode_utf16().flat_map(u16::to_le_bytes).collect();
    base64::engine::general_purpose::STANDARD.encode(bytes)
}

#[cfg(unix)]
fn wrapper_args(command: &str) -> Vec<String> {
    // The shell's exit status is the last command's, so no extra handling is needed.
    vec![
        "-lc".into(),
        format!("printf '\\033]777;INTERM_START\\007'; {command}"),
    ]
}

#[cfg(all(test, windows))]
mod tests {
    use super::*;

    #[test]
    fn encodes_utf16le_base64_like_v1() {
        // v1.1 EncodePowerShellScript("echo hi") produced this value.
        assert_eq!(encode_powershell("echo hi"), "ZQBjAGgAbwAgAGgAaQA=");
    }
}
