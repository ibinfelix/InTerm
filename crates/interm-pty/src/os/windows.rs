//! Windows FFI used to steer `portable-pty` to the bundled ConPTY (DEV-008).
#![allow(unsafe_code)]

use std::ffi::OsStr;
use std::os::windows::ffi::OsStrExt;
use std::path::Path;

use windows_sys::Win32::System::LibraryLoader::{
    AddDllDirectory, GetModuleHandleW, LOAD_LIBRARY_SEARCH_DEFAULT_DIRS, SetDefaultDllDirectories,
};

fn wide(s: &OsStr) -> Vec<u16> {
    s.encode_wide().chain(std::iter::once(0)).collect()
}

/// Limits this process's DLL search for bare names to the application directory, System32 and
/// directories added with [`add_dll_dir`]. Without it, `LoadLibrary("conpty.dll")` falls back to `PATH`
/// and picks up whatever conpty.dll another program put there (found in S15: WezTerm's).
pub(crate) fn restrict_dll_search() -> bool {
    // SAFETY: plain flag argument; affects only later LoadLibrary calls in this process.
    unsafe { SetDefaultDllDirectories(LOAD_LIBRARY_SEARCH_DEFAULT_DIRS) != 0 }
}

/// Adds `dir` to the restricted DLL search path, so `portable-pty` finds the bundled conpty.dll.
pub(crate) fn add_dll_dir(dir: &Path) -> bool {
    let w = wide(dir.as_os_str());
    // SAFETY: `w` is a NUL-terminated UTF-16 path that outlives the call. The returned cookie is
    // deliberately kept for the life of the process.
    unsafe { !AddDllDirectory(w.as_ptr()).is_null() }
}

/// True once a module named `conpty.dll` is loaded in this process.
pub(crate) fn conpty_dll_loaded() -> bool {
    let w = wide(OsStr::new("conpty.dll"));
    // SAFETY: `w` is NUL-terminated; GetModuleHandleW does not take ownership or increment refcounts.
    unsafe { !GetModuleHandleW(w.as_ptr()).is_null() }
}
