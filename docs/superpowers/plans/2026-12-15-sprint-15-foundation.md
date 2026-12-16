# Sprint 15 — Foundation & Spikes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Stand up the Rust workspace and a Tauri 2 window that runs real commands in a PTY and shows them in the existing xterm.js UI on Windows, Linux and macOS. Settle the three risky unknowns: bundled ConPTY + OSC replies, window backdrop, and Unix PTY + shell contract.

**Architecture:**
- A Cargo workspace at the repo root with the eight member crates from SRS v2.3 §7.
- Only `interm-pty` (spike-level session API) and `interm-app` (Tauri shell + spike command bridge) get real code this sprint. The other crates are empty libraries.
- The frontend gets a runtime switch in `api.ts`, so the same bundle runs under Wails (the v1.1 Go app, still the reference) and under Tauri.

**Tech Stack:** Rust stable (edition 2024), Tauri 2, `portable-pty`, `window-vibrancy`, `windows-sys` (Windows FFI), `nix` (Unix signals), `base64`, `anyhow`; frontend `@tauri-apps/api` + `@tauri-apps/cli`; GitHub Actions.

**Spec:** [`docs/SRS_Interm_v2.3.md`](../../SRS_Interm_v2.3.md) §2, §7; [`docs/SPRINTS.md`](../../SPRINTS.md) Sprint 15; design [`docs/superpowers/specs/2026-12-15-rust-port-design.md`](../specs/2026-12-15-rust-port-design.md).

## Global Constraints

- Every crate denies `unsafe_code` through `[workspace.lints]`. Only `interm-pty/src/os/windows.rs` (and later per-OS FFI modules) may `#[allow(unsafe_code)]`.
- The Go tree (`main.go`, `internal/`, `cmd/`) is not modified. `go test ./internal/... ./cmd/...` must still pass, and the Wails dev build must still load the frontend.
- The frontend changes only in `frontend/src/api.ts` plus `package.json` dependencies (SRS v2.3 §2: "All backend access goes through one adapter module").
- Start sentinel is byte-exact: `"\x1b]777;INTERM_START\x07"` (SRS v2.3 FR-1).
- Bundled ConPTY version string: `1.25.261109001`. Files: `conpty.dll`, `OpenConsole.exe` (from `internal/pty/conptydist/`, hashes in its README). `INTERM_CONPTY=inbox` forces the built-in ConPTY. `INTERM_CONPTY_DIR` overrides the unpack root, which is otherwise `%LOCALAPPDATA%\InTerm\conpty\<version>\` (DEV-008).
- Vite dev server stays on `127.0.0.1:5173` (strictPort).
- Never stop or overwrite a running stable `InTerm.exe` or `InTerm.dev.exe`. Rust builds go to `target/`.
- Long-running commands (builds, `cargo tauri dev`, full test runs) go in InTerm pills (`interm` skill), not hidden background shells.
- Commits have the developer as the only author and no AI attribution trailer.
- Pin crate versions with `cargo add` at Task 1 time. `Cargo.lock` is committed.

## Review Focus

1. **The child waits for a cursor-position reply.** `portable-pty` creates the ConPTY with `PSEUDOCONSOLE_INHERIT_CURSOR`, so conhost prints `ESC[6n` and blocks the child until the host answers. A command must finish even though no xterm.js is attached. → Task 2 test `startup_cursor_query_is_answered`.
2. **UTF-8 split across reads.** `❯`, emoji and box-drawing characters can be cut between two PTY reads. The frontend must receive valid text with no U+FFFD. → Task 4 test `utf8_carry_reassembles_split_codepoint`.
3. **Paths with spaces.** pwsh can live in `C:\Program Files\...`, and cwd may contain spaces. Spawning must still work. → Task 3 test `runs_in_cwd_with_spaces`.
4. **Exit codes.** A failing command (`exit 3`) must report 3 on pwsh and on POSIX shells, never 0. → Task 3 test `propagates_exit_code`.
5. **Forcing the inbox ConPTY.** With `INTERM_CONPTY=inbox`, commands still run (kernel32 fallback) and the reported backend says `inbox`. → Task 2 test `inbox_override_reports_inbox`.

---

### Task 1: Cargo workspace scaffold

**Files:**
- Create: `Cargo.toml` (workspace), `rust-toolchain.toml`, `crates/{interm-dsa,interm-pty,interm-core,interm-workspace,interm-control,interm-agentsetup}/Cargo.toml` + `src/lib.rs`, `crates/intermctl/Cargo.toml` + `src/main.rs`
- Modify: `.gitignore` (add `/target/`)

**Interfaces:**
- Produces: workspace members named exactly as above; `[workspace.package] version = "2.0.0-dev"`, `edition = "2024"`, `license = "MIT"`; `[workspace.lints.rust] unsafe_code = "deny"`; each member has `[lints] workspace = true`.

- [ ] **Step 1:** Write `Cargo.toml` with `resolver = "3"`, the members list (including `crates/interm-app`, added in Task 4, commented out until then), the package/lints sections above, and `[profile.release] lto = "thin", codegen-units = 1, strip = true`.
- [ ] **Step 2:** `rust-toolchain.toml`: `channel = "stable"`, `components = ["rustfmt", "clippy"]`.
- [ ] **Step 3:** Each library crate's `lib.rs` holds a one-line crate doc naming the v1.x package it replaces (from SRS v2.3 §2 table) and nothing else. `intermctl/src/main.rs` prints `intermctl 2.0.0-dev (Rust port in progress)` and exits 0.
- [ ] **Step 4:** Run `cargo build --workspace` and `cargo clippy --workspace --all-targets -- -D warnings`. Expected: both succeed with no warnings.
- [ ] **Step 5:** Commit `chore(m7): s15 cargo workspace scaffold`.

---

### Task 2: Bundled ConPTY on Windows (Spike A, part 1)

**Files:**
- Create: `crates/interm-pty/conptydist/{conpty.dll,OpenConsole.exe,README.md}` (copied byte-for-byte from `internal/pty/conptydist/`), `crates/interm-pty/src/os/mod.rs`, `crates/interm-pty/src/os/windows.rs`, `crates/interm-pty/src/conpty_dist.rs`, `crates/interm-pty/src/session.rs`, `crates/interm-pty/tests/conpty.rs`
- Modify: `crates/interm-pty/src/lib.rs`, `crates/interm-pty/Cargo.toml`

**Interfaces:**
- Produces (`interm_pty`):
  - `pub struct SessionOptions { pub program: String, pub args: Vec<String>, pub cwd: Option<PathBuf>, pub env: Vec<(String, String)>, pub cols: u16, pub rows: u16 }`
  - `pub struct Session` with:
    - `pub fn spawn(opts: SessionOptions, on_chunk: impl FnMut(&[u8]) + Send + 'static) -> anyhow::Result<Session>`
    - `pub fn write(&self, data: &[u8]) -> std::io::Result<()>`
    - `pub fn resize(&self, cols: u16, rows: u16) -> anyhow::Result<()>`
    - `pub fn pid(&self) -> Option<u32>`
    - `pub fn wait_timeout(&self, d: Duration) -> Option<i32>`
    - `pub fn kill(&self)`
  - `#[cfg(windows)] pub mod conpty_dist`:
    - `pub const BUNDLED_VERSION: &str = "1.25.261109001"`
    - `pub fn unpack(root: &Path) -> std::io::Result<PathBuf>` (returns the DLL path)
    - `pub fn backend() -> &'static str` (`"bundled 1.25.261109001"` or `"inbox"`)

- [ ] **Step 1: Write the failing tests** in `tests/conpty.rs` (Windows-only, `#![cfg(windows)]`). Each test sets `INTERM_CONPTY_DIR` to a temp dir before the first spawn.
  - `bundled_conpty_is_active`: after one spawn, `backend() == "bundled 1.25.261109001"`, and `<dir>/1.25.261109001/OpenConsole.exe` exists.
  - `unpack_is_idempotent`: two `unpack(root)` calls return the same path, and the DLL's mtime is unchanged (a running InTerm holds it open).
  - `startup_cursor_query_is_answered`: spawn `cmd.exe /c echo hi`, and collected output contains `hi` within 5 s, with `wait_timeout(5s) == Some(0)`.
  - `inbox_override_reports_inbox`: run in a separate test binary (`tests/conpty_inbox.rs`), because `CONPTY` is process-global. With `INTERM_CONPTY=inbox`, `echo hi` still prints `hi` and `backend() == "inbox"`.
- [ ] **Step 2:** Run `cargo test -p interm-pty --test conpty`. Expected: compile failure (no `Session`, no `conpty_dist`).
- [ ] **Step 3: Implement.**
  - `conpty_dist::unpack` embeds both files with `include_bytes!` and writes them to `<root>/<BUNDLED_VERSION>/`, skipping files with identical content.
  - `os::windows::prefer_dll_dir(dir: &Path)` calls `SetDllDirectoryW` (`#[allow(unsafe_code)]`, `windows-sys` feature `Win32_System_LibraryLoader`). It's called once, through a `std::sync::Once`, before the first `native_pty_system().openpty`, unless `INTERM_CONPTY=inbox`. This makes `portable-pty`'s `LoadLibrary("conpty.dll")` find the bundled DLL.
  - `Session::spawn`:
    - Creates the pair and spawns a reader thread that calls `on_chunk`.
    - The writer is kept for the session's life.
    - **Startup cursor query:** the reader answers the first `ESC[6n` seen before any other printable output by writing `ESC[1;1R`, and strips it from the chunk. Later `ESC[6n` pass through untouched.
- [ ] **Step 4:** Run `cargo test -p interm-pty --test conpty --test conpty_inbox`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(m7): s15 bundled conpty + startup cursor reply (spike A)`.

---

### Task 3: Shell contract on all OSes (Spike A part 2, Spike C)

**Files:**
- Create: `crates/interm-pty/src/shell.rs`, `crates/interm-pty/src/bin/pty-test-helper.rs`, `crates/interm-pty/tests/shell.rs`, `crates/interm-pty/tests/osc_passthrough.rs`, `crates/interm-pty/tests/unix_group.rs`
- Modify: `crates/interm-pty/src/lib.rs`, `Cargo.toml` of the crate (`base64`; `nix` with `signal,process` for `cfg(unix)`)

**Interfaces:**
- Consumes: `Session`, `SessionOptions` (Task 2).
- Produces:
  - `pub const START_SENTINEL: &str = "\x1b]777;INTERM_START\x07"`
  - `pub struct ShellResolution { pub path: String, pub kind: String, pub is_fallback: bool }` (serde field names `path`, `kind`, `isFallback`, matching `frontend/src/api.ts`)
  - `pub fn resolve_shell() -> ShellResolution`
  - `pub fn command_options(shell: &ShellResolution, command: &str, cwd: Option<PathBuf>, cols: u16, rows: u16) -> SessionOptions`

- [ ] **Step 1: Write the failing tests** (`tests/shell.rs`, all OSes):
  - `prints_sentinel_before_output`: running `echo hi`, the output after `START_SENTINEL` contains `hi`, and the sentinel appears before `hi`.
  - `propagates_exit_code`: `exit 3` waits to `Some(3)`.
  - `runs_in_cwd_with_spaces`: cwd is a temp dir named `dir with spaces`. The command prints the working directory (`pwd` on Unix, `(Get-Location).Path` on Windows), and the output contains `dir with spaces`.
  - `resolve_shell_kind`: on Windows `kind` is `pwsh` or `powershell`. On Unix it's the file name of `$SHELL`, or `sh` when `$SHELL` is unset or invalid (test via a helper fn `resolve_shell_from(env_shell: Option<&str>)`).
- [ ] **Step 2: Write the failing OSC test** `tests/osc_passthrough.rs` (Windows), porting `TestBundledConptyPassesOSCReplies` from `internal/pty/conpty_test.go`:
  - The helper binary `pty-test-helper vt-input-echo` (via `env!("CARGO_BIN_EXE_pty-test-helper")`) behaves like `runVTInputEchoHelper` in `internal/pty/main_test.go`. It turns off line input, echo input and processed input, turns on VT input, writes `ESC]7501;?BEL`, and prints `RECV "<debug-escaped>"` per stdin read until `MARK`.
  - After the probe appears, the test writes `ESC]7501;?ESC\`, then `MARK`.
  - Assert the output contains `RECV` with the escaped `\u{1b}]7501;?\u{1b}\\`, and no `MODEERR`.
- [ ] **Step 3: Write the failing Unix test** `tests/unix_group.rs` (`#![cfg(unix)]`), `kill_group_takes_down_grandchild`:
  - Spawn `/bin/sh -c 'sleep 30 & echo CHILD $!; wait'`, then parse the grandchild PID.
  - `nix::sys::signal::killpg(Pid::from_raw(session.pid()), SIGTERM)`.
  - Within 2 s, `kill(grandchild, None)` returns `ESRCH`.
- [ ] **Step 4:** Run `cargo test -p interm-pty`. Expected: the new tests FAIL to compile.
- [ ] **Step 5: Implement `shell.rs`.**
  - **Windows:** a port of `ResolvePowerShell` and `BuildInteractiveCommandLine` (`internal/pty/shell.go`), including the UTF-8 console setup, the sentinel write, `$LASTEXITCODE` handling, `-NoLogo -NoProfile -EncodedCommand <base64 UTF-16LE>`.
  - **Unix:** `$SHELL` is validated as an existing executable, falling back to `/bin/sh`. Run as `[$SHELL, "-lc", "printf '\\033]777;INTERM_START\\007'; <command>"]`. The shell's own exit status is the command's.
  - The helper binary uses `windows-sys` console APIs under `#[allow(unsafe_code)]` in that bin only, and is a no-op on Unix.
- [ ] **Step 6:** Run `cargo test -p interm-pty` on Windows, then in WSL (`wsl -- cargo test -p interm-pty` from a Linux checkout or the mounted path). Expected: PASS on both. The developer runs the same on the Mac.
- [ ] **Step 7:** Commit `feat(m7): s15 shell contract, OSC 7501 passthrough, unix group kill (spikes A, C)`.

---

### Task 4: Spike command bridge (Rust side)

**Files:**
- Create: `crates/interm-app/Cargo.toml` (deps: `tauri` 2, `serde`, `serde_json`, `interm-pty`; `tauri-build` build-dep), `crates/interm-app/src/lib.rs` (declares `bridge`, `utf8`), `crates/interm-app/src/bridge.rs`, `crates/interm-app/src/utf8.rs`
- Modify: `Cargo.toml` (enable the `crates/interm-app` member)

**Interfaces:**
- Consumes: `Session`, `resolve_shell`, `command_options`, `START_SENTINEL`, `ShellResolution`.
- Produces:
  - `pub struct Utf8Carry` with `pub fn push(&mut self, bytes: &[u8]) -> String`. It returns the longest valid prefix and keeps an incomplete trailing sequence (at most 3 bytes) for the next call. Invalid bytes become U+FFFD.
  - Tauri commands (snake_case; Tauri maps camelCase JS keys):
    - `get_init_state() -> InitStateStub`, which serializes to `{ version: "2.0.0-dev", cwd, shell: ShellResolution, processes: [], history: [], settings: <v1.1 defaults>, workspace: null }`.
    - `execute_command(command: String, force_stack: bool) -> ExecuteResultStub { started, stacked: false }`.
    - `send_input(target_id: String, data: String)`.
    - `resize(target_id: String, cols: u16, rows: u16)`.
  - Events: `pty:output` `{ targetId: "main", sourceId, data }`, and `pty:command_done` `{ command, exitCode, durationMs }`. Same names and payloads as v1.1 (`internal/manager/types.go`).

- [ ] **Step 1: Write the failing tests** (unit tests in `utf8.rs`):
  - `utf8_carry_reassembles_split_codepoint`: push `"❯"`'s first 2 bytes → `""`, then the last byte → `"❯"`.
  - `utf8_carry_passes_ascii_through`.
  - `utf8_carry_replaces_invalid_byte`: `[0xff, b'a']` → `"\u{fffd}a"`.
- [ ] **Step 2:** Run `cargo test -p interm-app utf8`. Expected: FAIL.
- [ ] **Step 3: Implement `Utf8Carry`, then `bridge.rs`.**
  - `execute_command` emits the v1.1 echo line `"\r\n\x1b[38;5;81m❯\x1b[0m \x1b[1m{cmd}\x1b[0m\r\n"`.
  - It spawns one session per command in the app's cwd, drops output up to and including `START_SENTINEL`, streams the rest through `Utf8Carry` as `pty:output`, and emits `pty:command_done` on exit.
  - It keeps the active session for `send_input` / `resize`.
  - The default settings values are copied from `internal/manager/types.go` (`DefaultSettings`).
- [ ] **Step 4:** Run `cargo test -p interm-app`. Expected: PASS.
- [ ] **Step 5:** Commit `feat(m7): s15 spike command bridge + utf8 carry`.

---

### Task 5: Tauri shell window + frontend runtime switch

**Files:**
- Create: `crates/interm-app/{build.rs,tauri.conf.json,capabilities/default.json,src/main.rs,src/backdrop.rs}`, `crates/interm-app/icons/*` (generated by `tauri icon build/appicon.png`)
- Modify: `crates/interm-app/Cargo.toml`, `frontend/src/api.ts`, `frontend/package.json` (+ lock)

**Interfaces:**
- Consumes: the Task 4 commands and events.
- Produces (`api.ts`):
  - `const isTauri = "__TAURI_INTERNALS__" in window`
  - `call<T>(method: string, args: Record<string, unknown>): Promise<T>`. Wails path: `Call.ByName(\`${SVC}.${method}\`, ...Object.values(args))`. Tauri path: `invoke(snake(method), args)`.
  - `api.on`. Wails path: `Events.On` + `unwrapEvent`. Tauri path: `listen()` with `payload` passed straight through. Returns an unsubscribe function synchronously, keeping a pending-unlisten wrapper.
  - The Wails runtime is loaded with `await import("@wailsio/runtime")` only when `!isTauri`. Window controls and clipboard map to `@tauri-apps/api/window` and the web clipboard API under Tauri.
  - Every existing `api.*` method keeps its name, parameters and return type.

- [ ] **Step 1:** Set up `tauri.conf.json`:
  - `productName "InTerm"`, `identifier "io.github.ibinfelix.interm"`, `version` read from the workspace (`"../../Cargo.toml"` is not supported, so set `"2.0.0-dev"`).
  - `build.frontendDist "../../frontend/dist"`, `build.devUrl "http://127.0.0.1:5173"`, `beforeDevCommand` / `beforeBuildCommand` running `npm run dev` / `npm run build` with `cwd` set to `../../frontend`.
  - One window `main`: `decorations: false`, `transparent: true`, 1100×720, title `InTerm`.
  - `capabilities/default.json` grants `core:default`, `core:window:allow-minimize`, `allow-toggle-maximize`, `allow-is-maximized`, `allow-close`, `allow-start-dragging`.
- [ ] **Step 2:** In `main.rs`, run the builder with the Task 4 commands and call `backdrop::apply(&window)` in `setup` (Task 6 fills it; until then it's a no-op).
- [ ] **Step 3:** Rewrite the `api.ts` call sites onto `call()`. Argument object keys must keep the Go parameter order, because the Wails path is positional.
- [ ] **Step 4:** Run `npm run build` (in `frontend/`). Expected: clean `tsc` + Vite build.
- [ ] **Step 5:** From the repo root, in a pill, run `frontend/node_modules/.bin/tauri dev`. Expected on Windows:
  - The window opens and the banner shows `Shell: pwsh`.
  - Typing `git status` in the dock shows the echo line and colored output, and `exit 3` is handled.
  - The `❯` glyph renders correctly.
- [ ] **Step 6:** Regression check of the reference app: `scripts\dev.ps1 build` then `launch` (Wails), and the dev build runs commands as before.
- [ ] **Step 7:** Commit `feat(m7): s15 tauri shell + api.ts runtime switch`.

---

### Task 6: Window backdrop (Spike B)

**Files:**
- Modify: `crates/interm-app/src/backdrop.rs`, `crates/interm-app/Cargo.toml` (`window-vibrancy`)
- Create (only if needed): `docs/DEVIATIONS.md` entry `DEV-013`

**Interfaces:**
- Produces: `pub fn apply(window: &tauri::WebviewWindow, backdrop: &str, dark: bool) -> Result<&'static str, String>`. It returns the backdrop actually applied (`"acrylic"`, `"mica"`, `"vibrancy"` or `"solid"`).

- [ ] **Step 1:** Implement per OS:
  - **Windows:** `apply_acrylic` / `apply_mica(dark)`, plus dark-mode chrome. The webview background stays transparent, and the xterm themes keep `#00000000`.
  - **macOS:** `apply_vibrancy(NSVisualEffectMaterial::HudWindow)`. Both `acrylic` and `mica` map to it.
  - **Linux:** always `"solid"` (no-op).
- [ ] **Step 2:** Manual check on Windows, side by side with v1.1:
  - translucency is visible in light and dark
  - text is crisp at 125 % and 150 % scaling
  - Alt+Tab shows the InTerm icon
  - minimize, maximize and close work
  - the window drags from the top bar
- [ ] **Step 3:** The developer checks macOS (vibrancy visible) and Linux (solid, readable).
- [ ] **Step 4:** If Linux stays solid, add `DEV-013 — Linux window backdrop is solid` using the DEVIATIONS template:
  - Type: Platform Constraint.
  - Reason: WebKitGTK transparency and compositor blur are inconsistent across GNOME/KDE and X11/Wayland.
  - Get developer approval before committing it.
- [ ] **Step 5:** Commit `feat(m7): s15 window backdrop per OS (spike B)`.

---

### Task 7: CI matrix and dev loop

**Files:**
- Create: `.github/workflows/ci.yml`, `scripts/dev.sh`
- Modify: `scripts/dev.ps1` (add `rust-run`, `rust-build` actions; existing actions untouched)

- [ ] **Step 1: Write `ci.yml`.**
  - Triggers: `push` and `pull_request`.
  - Job `rust`: matrix `windows-latest`, `ubuntu-latest`, `macos-latest`.
  - Steps: checkout, `dtolnay/rust-toolchain@stable` with `rustfmt, clippy`, `Swatinem/rust-cache`, Node 24 + `npm ci` + `npm run build` in `frontend/`.
  - Ubuntu also installs `libwebkit2gtk-4.1-dev libgtk-3-dev libayatana-appindicator3-dev librsvg2-dev patchelf`.
  - Then `cargo fmt --all --check`, `cargo clippy --workspace --all-targets -- -D warnings`, `cargo test --workspace`.
  - Job `go` (windows-latest): `go vet ./...` and `go test -race -count=1 ./internal/... ./cmd/...`, until the cut.
- [ ] **Step 2: Add the `dev.ps1` actions.**
  - `rust-build` runs `npm run build` + `cargo build -p interm-app` (output `target\debug\interm-app.exe`, never `build\bin\InTerm*.exe`).
  - `rust-run` runs `frontend\node_modules\.bin\tauri dev`.
  - Both refuse to run from inside `InTerm.dev.exe`, the same way the existing handoff check does.
  - `dev.sh` offers `build` / `run` with the same commands.
- [ ] **Step 3:** Push the branch. Expected: CI is green on all three OSes. If the Windows runner can't run the ConPTY tests (no console session), mark only those tests `#[ignore]` with a reason, run them locally, and note it in the gate.
- [ ] **Step 4:** Commit `ci(m7): s15 three-os matrix + rust dev loop`.

---

### Task 8: Exit gate and records

**Files:**
- Modify: `CHANGELOG.md`, `docs/SPRINTS.md` (§4 tracker), `docs/DEVIATIONS.md` (if Task 6 added DEV-013), `AGENTS.md` §4 (Rust build commands)

- [ ] **Step 1:** Run the gate on Windows:
  - `cargo test --workspace`, `cargo clippy --workspace --all-targets -- -D warnings`, `npm run build` and `go test -race -count=1 ./internal/... ./cmd/...` all pass.
  - `tauri dev` runs commands with correct output.
- [ ] **Step 2:** The developer runs `cargo test -p interm-pty` and `scripts/dev.sh run` on the Mac and in the Linux VM, and confirms the window shows live PTY output.
- [ ] **Step 3:** Add `CHANGELOG.md` `[Unreleased]` entries `[M7][S15][BL-015]` for the workspace, Spike A (bundled ConPTY via `SetDllDirectoryW`, startup cursor reply, OSC 7501 passthrough test), Spike B (backdrop result per OS), Spike C (shell contract, group kill), and CI. Add the AGENTS.md Rust commands (`cargo test --workspace`, `scripts\dev.ps1 rust-run`).
- [ ] **Step 4:** Mark Sprint 15 `Done` with the date in the SPRINTS.md tracker.
- [ ] **Step 5:** Commit `docs(m7): s15 exit gate`.
