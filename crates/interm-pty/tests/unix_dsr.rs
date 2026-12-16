//! On Unix there is no conhost startup query, so a cursor-position request from the program itself must
//! reach the terminal untouched (prompt_toolkit apps send one before printing anything).
#![cfg(unix)]

mod common;

use std::time::Duration;

use common::Output;
use interm_pty::{Session, SessionOptions};

#[test]
fn program_cursor_query_is_passed_through() {
    let out = Output::default();
    let session = Session::spawn(
        SessionOptions {
            program: "/bin/sh".into(),
            args: vec![
                "-c".into(),
                r"printf '\033[6n'; sleep 0.2; echo done".into(),
            ],
            cwd: None,
            env: vec![],
            cols: 80,
            rows: 24,
        },
        out.sink(),
    )
    .expect("spawn");
    assert_eq!(session.wait_closed(Duration::from_secs(10)), Some(0));
    let text = out.text();
    assert!(
        text.contains("\x1b[6n"),
        "the program's cursor query was swallowed: {text:?}"
    );
    assert!(text.contains("done"), "saw {text:?}");
}
