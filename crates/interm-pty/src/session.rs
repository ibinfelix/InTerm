//! One child process in its own pseudo terminal (spike-level API, extended in S16).

use std::io::{Read, Write};
use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use anyhow::Context;
use portable_pty::{Child, CommandBuilder, MasterPty, PtySize, native_pty_system};

/// What to run and how big the terminal is.
#[derive(Debug, Clone)]
pub struct SessionOptions {
    pub program: String,
    pub args: Vec<String>,
    pub cwd: Option<PathBuf>,
    pub env: Vec<(String, String)>,
    pub cols: u16,
    pub rows: u16,
}

type SharedWriter = Arc<Mutex<Box<dyn Write + Send>>>;

/// A running PTY session. Output is delivered on a reader thread through the `on_chunk` callback.
pub struct Session {
    master: Mutex<Box<dyn MasterPty + Send>>,
    writer: SharedWriter,
    child: Mutex<Box<dyn Child + Send + Sync>>,
    pid: Option<u32>,
}

/// Cursor position request. With `PSEUDOCONSOLE_INHERIT_CURSOR` (always set by portable-pty) conhost
/// sends one at startup and holds the child until the host answers.
const DSR: &[u8] = b"\x1b[6n";
const CPR_REPLY: &[u8] = b"\x1b[1;1R";

impl Session {
    pub fn spawn(
        opts: SessionOptions,
        mut on_chunk: impl FnMut(&[u8]) + Send + 'static,
    ) -> anyhow::Result<Session> {
        #[cfg(windows)]
        crate::conpty_dist::activate();

        let pair = native_pty_system()
            .openpty(PtySize {
                rows: opts.rows.max(1),
                cols: opts.cols.max(1),
                pixel_width: 0,
                pixel_height: 0,
            })
            .context("open pty")?;

        let mut cmd = CommandBuilder::new(&opts.program);
        cmd.args(&opts.args);
        if let Some(cwd) = &opts.cwd {
            cmd.cwd(cwd);
        }
        for (k, v) in &opts.env {
            cmd.env(k, v);
        }
        let child = pair.slave.spawn_command(cmd).context("spawn child")?;
        drop(pair.slave);
        let pid = child.process_id();

        let writer: SharedWriter =
            Arc::new(Mutex::new(pair.master.take_writer().context("pty writer")?));
        let mut reader = pair.master.try_clone_reader().context("pty reader")?;

        let reply_writer = writer.clone();
        std::thread::Builder::new()
            .name("interm-pty-reader".into())
            .spawn(move || {
                let mut buf = [0u8; 8192];
                let mut startup_answered = false;
                loop {
                    let n = match reader.read(&mut buf) {
                        Ok(0) | Err(_) => break,
                        Ok(n) => n,
                    };
                    let chunk = &buf[..n];
                    let filtered;
                    let out: &[u8] =
                        match (!startup_answered).then(|| startup_dsr_at(chunk)).flatten() {
                            Some(at) => {
                                startup_answered = true;
                                if let Ok(mut w) = reply_writer.lock() {
                                    let _ = w.write_all(CPR_REPLY);
                                    let _ = w.flush();
                                }
                                filtered = [&chunk[..at], &chunk[at + DSR.len()..]].concat();
                                &filtered
                            }
                            None => {
                                // Once real output starts, later cursor queries belong to the app.
                                startup_answered |= has_printable(chunk);
                                chunk
                            }
                        };
                    if !out.is_empty() {
                        on_chunk(out);
                    }
                }
            })
            .context("reader thread")?;

        Ok(Session {
            master: Mutex::new(pair.master),
            writer,
            child: Mutex::new(child),
            pid,
        })
    }

    pub fn write(&self, data: &[u8]) -> std::io::Result<()> {
        let mut w = self
            .writer
            .lock()
            .map_err(|_| std::io::Error::other("writer poisoned"))?;
        w.write_all(data)?;
        w.flush()
    }

    pub fn resize(&self, cols: u16, rows: u16) -> anyhow::Result<()> {
        self.master
            .lock()
            .map_err(|_| anyhow::anyhow!("master poisoned"))?
            .resize(PtySize {
                rows: rows.max(1),
                cols: cols.max(1),
                pixel_width: 0,
                pixel_height: 0,
            })
    }

    pub fn pid(&self) -> Option<u32> {
        self.pid
    }

    /// Waits up to `d` for the child to exit and returns its exit code.
    pub fn wait_timeout(&self, d: Duration) -> Option<i32> {
        let deadline = Instant::now() + d;
        loop {
            if let Ok(mut child) = self.child.lock()
                && let Ok(Some(status)) = child.try_wait()
            {
                return Some(status.exit_code() as i32);
            }
            if Instant::now() >= deadline {
                return None;
            }
            std::thread::sleep(Duration::from_millis(15));
        }
    }

    pub fn kill(&self) {
        if let Ok(mut child) = self.child.lock() {
            let _ = child.kill();
        }
    }
}

/// Position of the startup cursor request if nothing printable precedes it.
fn startup_dsr_at(chunk: &[u8]) -> Option<usize> {
    let at = chunk.windows(DSR.len()).position(|w| w == DSR)?;
    (!has_printable(&chunk[..at])).then_some(at)
}

/// True if `bytes` contain text outside escape sequences (CSI and OSC).
fn has_printable(bytes: &[u8]) -> bool {
    let mut i = 0;
    while i < bytes.len() {
        match bytes[i] {
            0x1b if bytes.get(i + 1) == Some(&b'[') => {
                i += 2;
                while i < bytes.len() && !(0x40..=0x7e).contains(&bytes[i]) {
                    i += 1;
                }
                i += 1;
            }
            0x1b if bytes.get(i + 1) == Some(&b']') => {
                i += 2;
                while i < bytes.len()
                    && bytes[i] != 0x07
                    && !(bytes[i] == 0x1b && bytes.get(i + 1) == Some(&b'\\'))
                {
                    i += 1;
                }
                i += 1;
            }
            0x1b => i += 2,
            b if b.is_ascii_whitespace() || b < 0x20 => i += 1,
            _ => return true,
        }
    }
    false
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn startup_dsr_found_only_before_text() {
        assert_eq!(startup_dsr_at(b"\x1b[?25l\x1b[6n"), Some(6));
        assert_eq!(startup_dsr_at(b"hello\x1b[6n"), None);
    }
}
