//! Shell-integration contract (SRS v2.3 FR-1): sentinel before output, real exit codes, any cwd.

mod common;

use std::time::Duration;

use common::Output;
use interm_pty::{START_SENTINEL, Session, command_options, resolve_shell};

fn run(command: &str, cwd: Option<std::path::PathBuf>) -> (Output, Option<i32>) {
    #[cfg(windows)]
    common::isolate_conpty_dir();
    let shell = resolve_shell();
    let out = Output::default();
    let session =
        Session::spawn(command_options(&shell, command, cwd, 120, 30), out.sink()).expect("spawn");
    let code = session.wait_timeout(Duration::from_secs(20));
    // Give the reader thread a moment to deliver the last chunk.
    std::thread::sleep(Duration::from_millis(150));
    (out, code)
}

#[test]
fn prints_sentinel_before_output() {
    let (out, code) = run("echo hi", None);
    let text = out.text();
    let s = text.find(START_SENTINEL).expect("sentinel missing");
    let h = text[s..].find("hi").expect("output missing after sentinel");
    assert!(h > 0);
    assert_eq!(code, Some(0));
}

#[test]
fn propagates_exit_code() {
    let (_, code) = run("exit 3", None);
    assert_eq!(code, Some(3));
}

#[test]
fn runs_in_cwd_with_spaces() {
    let base = tempfile::tempdir().unwrap();
    let dir = base.path().join("dir with spaces");
    std::fs::create_dir(&dir).unwrap();
    let print_cwd = if cfg!(windows) {
        "(Get-Location).Path"
    } else {
        "pwd"
    };
    let (out, code) = run(print_cwd, Some(dir));
    assert!(
        out.wait_for("dir with spaces", Duration::from_secs(2)),
        "saw {:?}",
        out.text()
    );
    assert_eq!(code, Some(0));
}

#[cfg(windows)]
#[test]
fn resolve_shell_kind() {
    let shell = resolve_shell();
    assert!(
        shell.kind == "pwsh" || shell.kind == "powershell",
        "{shell:?}"
    );
    assert_eq!(shell.is_fallback, shell.kind == "powershell");
}

#[cfg(unix)]
#[test]
fn resolve_shell_kind() {
    use interm_pty::resolve_shell_from;
    assert_eq!(resolve_shell_from(Some("/bin/sh")).kind, "sh");
    let bad = resolve_shell_from(Some("/definitely/not/a/shell"));
    assert_eq!(
        (bad.path.as_str(), bad.kind.as_str(), bad.is_fallback),
        ("/bin/sh", "sh", true)
    );
    assert_eq!(resolve_shell_from(None).path, "/bin/sh");
}

#[test]
fn shell_resolution_serializes_like_v1() {
    let shell = interm_pty::ShellResolution {
        path: "p".into(),
        kind: "k".into(),
        is_fallback: true,
    };
    let json = serde_json::to_string(&shell).unwrap();
    assert_eq!(json, r#"{"path":"p","kind":"k","isFallback":true}"#);
}
