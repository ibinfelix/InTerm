//! PTY sessions, output batching, shell resolution, process-tree termination and ancestry (replaces v1.x `internal/pty`).

#[cfg(windows)]
pub mod conpty_dist;
mod os;
mod session;
mod shell;

pub use session::{Session, SessionOptions};
#[cfg(unix)]
pub use shell::resolve_shell_from;
pub use shell::{START_SENTINEL, ShellResolution, command_options, resolve_shell};
