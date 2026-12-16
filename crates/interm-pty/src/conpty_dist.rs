//! Bundled Microsoft ConPTY (`conpty.dll` + `OpenConsole.exe`), port of `internal/pty/conpty_dist.go`.
//!
//! The Windows built-in ConPTY drops OSC replies written to its input, so agent CLIs never see InTerm's
//! answer to their OSC 7501 probe (DEV-008). The bundled copy passes them through.

use std::path::{Path, PathBuf};
use std::sync::Once;

use crate::os::windows;

/// Version of the bundled ConPTY files in `conptydist/` (hashes in its README).
pub const BUNDLED_VERSION: &str = "1.25.261109001";

/// Set to `inbox` to force the Windows built-in ConPTY.
pub const BACKEND_ENV: &str = "INTERM_CONPTY";
/// Overrides the unpack root (tests). Default: `%LOCALAPPDATA%\InTerm\conpty`.
pub const DIR_ENV: &str = "INTERM_CONPTY_DIR";

static CONPTY_DLL: &[u8] = include_bytes!("../conptydist/conpty.dll");
static OPEN_CONSOLE: &[u8] = include_bytes!("../conptydist/OpenConsole.exe");

/// Writes `conpty.dll` and `OpenConsole.exe` into `<root>/<BUNDLED_VERSION>/` and returns the DLL
/// path. conpty.dll looks for OpenConsole.exe beside itself. Files whose content already matches are
/// left untouched, because a running InTerm keeps them open.
pub fn unpack(root: &Path) -> std::io::Result<PathBuf> {
    let dir = root.join(BUNDLED_VERSION);
    std::fs::create_dir_all(&dir)?;
    for (name, bytes) in [
        ("OpenConsole.exe", OPEN_CONSOLE),
        ("conpty.dll", CONPTY_DLL),
    ] {
        let path = dir.join(name);
        if std::fs::read(&path).map(|b| b == bytes).unwrap_or(false) {
            continue;
        }
        let tmp = dir.join(format!("{name}.tmp"));
        std::fs::write(&tmp, bytes)?;
        std::fs::rename(&tmp, &path)?;
    }
    Ok(dir.join("conpty.dll"))
}

fn default_root() -> Option<PathBuf> {
    if let Some(dir) = std::env::var_os(DIR_ENV) {
        return Some(PathBuf::from(dir));
    }
    std::env::var_os("LOCALAPPDATA").map(|d| PathBuf::from(d).join("InTerm").join("conpty"))
}

/// Prepares the bundled ConPTY once per process, before the first pseudo console is created.
/// On any failure InTerm silently keeps the built-in ConPTY.
pub(crate) fn activate() {
    static ONCE: Once = Once::new();
    ONCE.call_once(|| {
        // Never let a conpty.dll from PATH (another terminal's copy) be picked up, in either mode.
        windows::restrict_dll_search();
        if std::env::var(BACKEND_ENV).is_ok_and(|v| v.eq_ignore_ascii_case("inbox")) {
            return;
        }
        let Some(root) = default_root() else { return };
        if let Ok(dll) = unpack(&root)
            && let Some(dir) = dll.parent()
        {
            windows::add_dll_dir(dir);
        }
    });
}

/// Which ConPTY this process is using: `"bundled 1.25.261109001"` or `"inbox"`. Reflects what is
/// actually loaded, so it is only meaningful after the first session spawned.
pub fn backend() -> &'static str {
    if windows::conpty_dll_loaded() {
        concat!("bundled ", "1.25.261109001")
    } else {
        "inbox"
    }
}
