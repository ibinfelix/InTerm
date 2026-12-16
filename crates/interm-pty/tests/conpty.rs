//! Spike A (S15): the bundled Microsoft ConPTY is used, and a child waiting for the startup cursor
//! report still runs. Ported from `internal/pty/conpty_test.go` (DEV-008).
#![cfg(windows)]

mod common;

use std::time::Duration;

use common::{Output, isolate_conpty_dir};
use interm_pty::{Session, SessionOptions, conpty_dist};

fn cmd_echo_hi() -> SessionOptions {
    SessionOptions {
        program: "cmd.exe".into(),
        args: vec!["/c".into(), "echo hi".into()],
        cwd: None,
        env: vec![],
        cols: 120,
        rows: 30,
    }
}

#[test]
fn bundled_conpty_is_active() {
    let dir = isolate_conpty_dir();
    let out = Output::default();
    let session = Session::spawn(cmd_echo_hi(), out.sink()).expect("spawn");
    session.wait_timeout(Duration::from_secs(10));

    assert_eq!(conpty_dist::backend(), "bundled 1.25.261109001");
    assert!(
        dir.join(conpty_dist::BUNDLED_VERSION)
            .join("OpenConsole.exe")
            .exists(),
        "OpenConsole.exe must be unpacked beside conpty.dll"
    );
}

#[test]
fn unpack_is_idempotent() {
    let root = tempfile::tempdir().unwrap();
    let dll1 = conpty_dist::unpack(root.path()).unwrap();
    let m1 = std::fs::metadata(&dll1).unwrap().modified().unwrap();
    std::thread::sleep(Duration::from_millis(30));
    let dll2 = conpty_dist::unpack(root.path()).unwrap();
    let m2 = std::fs::metadata(&dll2).unwrap().modified().unwrap();
    assert_eq!(dll1, dll2);
    assert_eq!(
        m1, m2,
        "identical files must not be rewritten (a running InTerm holds them open)"
    );
}

#[test]
fn startup_cursor_query_is_answered() {
    isolate_conpty_dir();
    let out = Output::default();
    let session = Session::spawn(cmd_echo_hi(), out.sink()).expect("spawn");
    assert!(
        out.wait_for("hi", Duration::from_secs(5)),
        "no output; saw {:?}",
        out.text()
    );
    assert_eq!(session.wait_timeout(Duration::from_secs(5)), Some(0));
    assert!(
        !out.text().contains("\x1b[6n"),
        "the startup cursor query must be consumed"
    );
}

#[test]
fn wait_closed_delivers_all_output_before_returning() {
    isolate_conpty_dir();
    let out = Output::default();
    let session = Session::spawn(
        SessionOptions {
            program: "cmd.exe".into(),
            args: vec!["/c".into(), "for /L %i in (1,1,300) do @echo line%i".into()],
            cwd: None,
            env: vec![],
            cols: 120,
            rows: 30,
        },
        out.sink(),
    )
    .expect("spawn");
    assert_eq!(session.wait_closed(Duration::from_secs(20)), Some(0));
    // No sleep: once wait_closed returns, the reader has delivered everything.
    assert!(
        out.text().contains("line300"),
        "tail missing: {:?}",
        &out.text()[out.text().len().saturating_sub(200)..]
    );
}
