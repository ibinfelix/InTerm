//! Test-only child process for interm-pty integration tests (not shipped).
//!
//! `vt-input-echo` behaves like an agent CLI in raw mode, porting `runVTInputEchoHelper` from
//! `internal/pty/main_test.go`. It turns VT input on, sends the OSC 7501 probe, and prints every stdin
//! read as `RECV "<debug-escaped>"` until it sees `MARK` or 5 s pass.
#![allow(unsafe_code)]

fn main() {
    match std::env::args().nth(1).as_deref() {
        Some("vt-input-echo") => vt_input_echo(),
        other => {
            eprintln!("pty-test-helper: unknown mode {other:?}");
            std::process::exit(2);
        }
    }
}

#[cfg(windows)]
fn enable_vt_input() -> Result<(), String> {
    use windows_sys::Win32::System::Console::{
        ENABLE_ECHO_INPUT, ENABLE_LINE_INPUT, ENABLE_PROCESSED_INPUT,
        ENABLE_VIRTUAL_TERMINAL_INPUT, GetConsoleMode, GetStdHandle, STD_INPUT_HANDLE,
        SetConsoleMode,
    };
    // SAFETY: standard console API calls on this process's own stdin handle.
    unsafe {
        let h = GetStdHandle(STD_INPUT_HANDLE);
        let mut mode = 0u32;
        GetConsoleMode(h, &mut mode);
        mode = (mode & !(ENABLE_LINE_INPUT | ENABLE_ECHO_INPUT | ENABLE_PROCESSED_INPUT))
            | ENABLE_VIRTUAL_TERMINAL_INPUT;
        if SetConsoleMode(h, mode) == 0 {
            return Err(std::io::Error::last_os_error().to_string());
        }
    }
    Ok(())
}

#[cfg(not(windows))]
fn enable_vt_input() -> Result<(), String> {
    Ok(())
}

fn vt_input_echo() {
    use std::io::{Read, Write};
    use std::sync::mpsc;
    use std::time::{Duration, Instant};

    if let Err(e) = enable_vt_input() {
        print!("MODEERR {e}\r\n");
    }
    let (tx, rx) = mpsc::channel::<String>();
    std::thread::spawn(move || {
        let mut buf = [0u8; 256];
        let mut stdin = std::io::stdin();
        while let Ok(n) = stdin.read(&mut buf) {
            if n == 0
                || tx
                    .send(String::from_utf8_lossy(&buf[..n]).into_owned())
                    .is_err()
            {
                return;
            }
        }
    });
    let mut out = std::io::stdout();
    let _ = out.write_all(b"\x1b]7501;?\x07");
    let _ = out.flush();

    let deadline = Instant::now() + Duration::from_secs(5);
    let mut acc = String::new();
    while let Some(left) = deadline.checked_duration_since(Instant::now()) {
        match rx.recv_timeout(left) {
            Ok(s) => {
                print!("RECV {s:?}\r\n");
                acc.push_str(&s);
                if acc.ends_with("MARK") {
                    break;
                }
            }
            Err(_) => break,
        }
    }
    print!("HELPERDONE\r\n");
    let _ = out.flush();
}
