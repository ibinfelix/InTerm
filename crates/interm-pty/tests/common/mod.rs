//! Shared helpers for interm-pty integration tests.
#![allow(dead_code)]
#![allow(unsafe_code)] // test-only: env::set_var before any session spawns

use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

/// Collects every chunk a session emits so a test can poll it.
#[derive(Clone, Default)]
pub struct Output(Arc<Mutex<Vec<u8>>>);

impl Output {
    pub fn sink(&self) -> impl FnMut(&[u8]) + Send + 'static {
        let inner = self.0.clone();
        move |chunk: &[u8]| inner.lock().unwrap().extend_from_slice(chunk)
    }

    pub fn text(&self) -> String {
        String::from_utf8_lossy(&self.0.lock().unwrap()).into_owned()
    }

    /// Polls until `needle` appears or `timeout` passes.
    pub fn wait_for(&self, needle: &str, timeout: Duration) -> bool {
        let start = Instant::now();
        while start.elapsed() < timeout {
            if self.text().contains(needle) {
                return true;
            }
            std::thread::sleep(Duration::from_millis(20));
        }
        self.text().contains(needle)
    }
}

/// Points the bundled-ConPTY unpack root at a per-process temp dir, so tests never write to
/// `%LOCALAPPDATA%\InTerm`. Must run before the first spawn in the test binary.
#[cfg(windows)]
pub fn isolate_conpty_dir() -> std::path::PathBuf {
    use std::sync::OnceLock;
    static DIR: OnceLock<std::path::PathBuf> = OnceLock::new();
    DIR.get_or_init(|| {
        let dir = std::env::temp_dir().join(format!("interm-conpty-test-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        // SAFETY of set_var: called once, before any test thread spawns a session.
        unsafe { std::env::set_var("INTERM_CONPTY_DIR", &dir) };
        dir
    })
    .clone()
}
