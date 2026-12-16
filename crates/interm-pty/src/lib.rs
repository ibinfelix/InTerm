//! PTY sessions, output batching, shell resolution, process-tree termination and ancestry (replaces v1.x `internal/pty`).

#[cfg(windows)]
pub mod conpty_dist;
mod os;
mod session;

pub use session::{Session, SessionOptions};
