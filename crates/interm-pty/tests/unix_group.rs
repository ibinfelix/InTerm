//! Spike C (S15): each session is its own process group, so signalling the group also reaches
//! grandchildren (the basis of FR-9 on Linux/macOS).
#![cfg(unix)]

mod common;

use std::time::{Duration, Instant};

use common::Output;
use interm_pty::{Session, SessionOptions};
use nix::errno::Errno;
use nix::sys::signal::{Signal, kill, killpg};
use nix::unistd::Pid;

#[test]
fn kill_group_takes_down_grandchild() {
    let out = Output::default();
    let session = Session::spawn(
        SessionOptions {
            program: "/bin/sh".into(),
            args: vec!["-c".into(), "sleep 30 & echo CHILD $!; wait".into()],
            cwd: None,
            env: vec![],
            cols: 80,
            rows: 24,
        },
        out.sink(),
    )
    .expect("spawn");
    assert!(
        out.wait_for("CHILD ", Duration::from_secs(5)),
        "saw {:?}",
        out.text()
    );
    std::thread::sleep(Duration::from_millis(100));
    let text = out.text();
    let grandchild: i32 = text
        .split("CHILD ")
        .nth(1)
        .and_then(|s| s.split_whitespace().next())
        .and_then(|s| s.parse().ok())
        .expect("grandchild pid");

    let leader = Pid::from_raw(session.pid().expect("pid") as i32);
    killpg(leader, Signal::SIGTERM).expect("killpg");

    let start = Instant::now();
    loop {
        match kill(Pid::from_raw(grandchild), None) {
            Err(Errno::ESRCH) => break,
            _ if start.elapsed() > Duration::from_secs(2) => {
                panic!("grandchild {grandchild} survived")
            }
            _ => std::thread::sleep(Duration::from_millis(20)),
        }
    }
    // Reap the leader so the grandchild is not just a zombie of a live parent.
    assert!(session.wait_timeout(Duration::from_secs(2)).is_some());
}
