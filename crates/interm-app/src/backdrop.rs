//! Window translucency per OS (SRS v2.3 §FR-10 appearance, guardrail 1 successor).
//!
//! Windows: Acrylic or Mica through DWM system backdrops; the page and the xterm themes stay transparent
//! (`#00000000`) so the backdrop shows through. macOS: NSVisualEffectView vibrancy. Linux: solid, because
//! WebKitGTK transparency and compositor blur differ across desktops (see DEV-013 once approved).

use tauri::WebviewWindow;

/// Applies `backdrop` (`"acrylic"`, `"mica"` or `"solid"`, as in settings.json) and returns what was
/// actually applied: `"acrylic"`, `"mica"`, `"vibrancy"` or `"solid"`.
pub fn apply(window: &WebviewWindow, backdrop: &str, dark: bool) -> Result<&'static str, String> {
    let _ = window.set_theme(Some(if dark {
        tauri::Theme::Dark
    } else {
        tauri::Theme::Light
    }));
    platform::apply(window, backdrop, dark)
}

#[cfg(windows)]
mod platform {
    use window_vibrancy::{apply_acrylic, apply_mica, clear_acrylic, clear_mica};

    pub fn apply(
        window: &tauri::WebviewWindow,
        backdrop: &str,
        dark: bool,
    ) -> Result<&'static str, String> {
        let _ = clear_acrylic(window);
        let _ = clear_mica(window);
        match backdrop {
            "solid" => Ok("solid"),
            "mica" => apply_mica(window, Some(dark))
                .map(|_| "mica")
                .map_err(|e| e.to_string()),
            _ => apply_acrylic(window, None)
                .map(|_| "acrylic")
                .map_err(|e| e.to_string()),
        }
    }
}

#[cfg(target_os = "macos")]
mod platform {
    use window_vibrancy::{NSVisualEffectMaterial, apply_vibrancy};

    pub fn apply(
        window: &tauri::WebviewWindow,
        backdrop: &str,
        _dark: bool,
    ) -> Result<&'static str, String> {
        if backdrop == "solid" {
            return Ok("solid");
        }
        apply_vibrancy(window, NSVisualEffectMaterial::HudWindow, None, None)
            .map(|_| "vibrancy")
            .map_err(|e| e.to_string())
    }
}

#[cfg(not(any(windows, target_os = "macos")))]
mod platform {
    pub fn apply(
        _window: &tauri::WebviewWindow,
        _backdrop: &str,
        _dark: bool,
    ) -> Result<&'static str, String> {
        Ok("solid")
    }
}
