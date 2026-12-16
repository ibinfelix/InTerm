//! Per-OS FFI. The only place in this crate allowed to use `unsafe` (SRS v2.3 §6).

#[cfg(windows)]
pub(crate) mod windows;
