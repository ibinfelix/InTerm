//! DEV-008 regression, ported from `TestBundledConptyPassesOSCReplies`: an OSC reply written to the
//! pseudo console's input must reach a raw-VT-input child. The Windows built-in ConPTY drops it, which is
//! why agent CLIs never saw InTerm's answer to their OSC 7501 probe.
#![cfg(windows)]

mod common;

use std::time::Duration;

use common::{Output, isolate_conpty_dir};
use interm_pty::{Session, SessionOptions};

#[test]
fn bundled_conpty_passes_osc_replies() {
    isolate_conpty_dir();
    let out = Output::default();
    let session = Session::spawn(
        SessionOptions {
            program: env!("CARGO_BIN_EXE_pty-test-helper").into(),
            args: vec!["vt-input-echo".into()],
            cwd: None,
            env: vec![],
            cols: 120,
            rows: 30,
        },
        out.sink(),
    )
    .expect("spawn helper");

    assert!(
        out.wait_for("\x1b]7501;?", Duration::from_secs(10)),
        "helper never sent the OSC 7501 probe; saw {:?}",
        out.text()
    );
    session.write(b"\x1b]7501;?\x1b\\").unwrap();
    std::thread::sleep(Duration::from_millis(200));
    session.write(b"MARK").unwrap();

    assert!(
        out.wait_for("HELPERDONE", Duration::from_secs(10)),
        "helper did not finish"
    );
    let text = out.text();
    assert!(
        !text.contains("MODEERR"),
        "helper could not enable VT input: {text:?}"
    );
    assert!(
        text.contains(r#"RECV "\u{1b}]7501;?\u{1b}\\""#),
        "OSC reply did not reach the child through ConPTY; child saw:\n{text}"
    );
}
