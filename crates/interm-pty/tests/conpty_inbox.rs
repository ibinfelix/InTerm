//! `INTERM_CONPTY=inbox` forces the Windows built-in ConPTY (kernel32). Separate test binary because
//! the ConPTY choice is process-global.
#![cfg(windows)]
#![allow(unsafe_code)] // test-only: env::set_var before any session spawns

mod common;

use std::time::Duration;

use common::Output;
use interm_pty::{Session, SessionOptions, conpty_dist};

#[test]
fn inbox_override_reports_inbox() {
    // SAFETY of set_var: single test in this binary, set before any session exists.
    unsafe { std::env::set_var("INTERM_CONPTY", "inbox") };
    let out = Output::default();
    let session = Session::spawn(
        SessionOptions {
            program: "cmd.exe".into(),
            args: vec!["/c".into(), "echo hi".into()],
            cwd: None,
            env: vec![],
            cols: 120,
            rows: 30,
        },
        out.sink(),
    )
    .expect("spawn");
    assert!(
        out.wait_for("hi", Duration::from_secs(5)),
        "no output; saw {:?}",
        out.text()
    );
    assert_eq!(session.wait_timeout(Duration::from_secs(5)), Some(0));
    assert_eq!(conpty_dist::backend(), "inbox");
}
