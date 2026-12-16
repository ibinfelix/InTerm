# InTerm 2.0 — Rust Parity Port (design)

> Approved by the developer 2026-12-15. Normative requirements live in [`docs/SRS_Interm_v2.3.md`](../../SRS_Interm_v2.3.md); sprints in [`docs/SPRINTS.md`](../../SPRINTS.md) (Milestone 7).

## Context
InTerm 1.1 (Go + Wails v3, Windows only) works and is in daily use. Every planned feature (remote workspaces as real workspaces, floating/split pills, Git UI, more agent CLIs) depends on a cross-platform, memory-safe core that can later take a native GPUI front end. 2.0 is that foundation: **a parity port, nothing new**. The roadmap features start in 2.1+.

**Decided by the developer**
- Scope: parity with FR-1–FR-22 (SRS v2.2), plus active DEVs. No new features in 2.0.
- Platforms: Windows 11, Linux, macOS (dev has a WSL/Linux VM and a real Mac).
- Approach A: UI-independent Rust core crates + thin Tauri 2 shell that reuses the existing xterm.js frontend. GPUI later replaces only the shell and the frontend.

**Approaches considered**
- A (chosen): core crates + Tauri shell. Fastest parity, reuses 4.2k lines of TS and the S14 design, Go tests become the spec. Cost: still a webview in 2.0.
- B: GPUI now. Native, but terminal rendering (`alacritty_terminal`) and all UI must be rebuilt, GPUI on Windows/Linux is immature, parity takes several times longer.
- C (dropped): port Go 1:1 into a single `src-tauri` crate. Slightly faster now, but turns the GPUI move into a re-architecture.

## Goals / non-goals / anti-goals
- Goals: every FR behaves as in 1.1 on Windows; the same FRs work on Linux and macOS (with logged deviations where an OS can't do something); `settings.json` / `history.json` / `workspaces.json` from 1.1 load unchanged; the Hard DSA Rule and FR-11 counters remain.
- Non-goals: BL-010–012, new features, GPUI, changing the UI design.
- Anti-goals: a Windows regression vs 1.1 (agent attention, auto-stack, translucency, ownership checks); core crates depending on Tauri; `unsafe` outside narrow OS FFI modules.

## Architecture (Cargo workspace at repo root, Go tree kept on the branch until 2.0 cuts, then removed)
| Crate | Replaces | Notes |
|---|---|---|
| `interm-dsa` | `internal/dsa` (6 structures + stats) | Built from scratch. Linked list / heap / trie as index-based arenas (`Vec` + indices) so no `unsafe`. Same counters and JSON shape as `GetDSAStats`. |
| `interm-pty` | `internal/pty` | `portable-pty` for spawn/resize. OS modules: Windows job objects + bundled `conpty.dll`/`OpenConsole.exe` (needed for OSC 7501 passthrough); Unix process group + `killpg` SIGTERM→SIGKILL (Linux adds `PR_SET_CHILD_SUBREAPER`). Ancestry through `sysinfo` (PID + start time). Batcher 16 ms / 4 KB. |
| `interm-shell` (module of pty) | `shell.go` | Windows: pwsh → powershell, `-EncodedCommand`, unchanged. Unix: user's `$SHELL` (or pwsh if configured), `-lc`, with `printf '\e]777;INTERM_START\a'` sentinel and exit-code propagation. |
| `interm-workspace` | `internal/workspace` | Detector, git porcelain v2, JSONC `tasks.json` with `windows`/`linux`/`osx` overrides, atomic JSON store. Paths: `%APPDATA%\InTerm` on Windows (unchanged), `dirs::config_dir()/InTerm` elsewhere. |
| `interm-control` | `internal/control` | Same line-delimited JSON-RPC 2.0 methods/error codes. Transport via `interprocess`: named pipe + same SDDL on Windows; `0600` Unix socket in `$XDG_RUNTIME_DIR` / `$TMPDIR` on Unix. Peer PID: `GetNamedPipeClientProcessId` / `SO_PEERCRED` / `LOCAL_PEERPID`. Ownership rules unchanged (job/pgid membership, then ancestry per DEV-010). |
| `interm-agentsetup` | `internal/agentsetup` | Same files and `installed-by: InTerm` marker; per-OS paths. |
| `interm-core` | `internal/manager` | Manager, scanner, programstatus (OSC 7501/9/777 + probe reply), history, collision, settings, capture. Emits events through a trait (`EventSink`) so it never imports Tauri. |
| `intermctl` (bin) | `cmd/intermctl` | Same CLI; MCP stdio via the official `rmcp` crate, same 9 tools + instructions text. |
| `interm-app` (Tauri bin) | `main.go`, `backdrop_windows.go`, `taskbar_windows.go` | 35 Tauri commands = the current Manager methods; 17 events with identical names and payloads. `window-vibrancy` (Acrylic/Mica on Windows, NSVisualEffect on macOS); `request_user_attention` for taskbar flash; close-request interception for FR-10. |

Frontend: only `frontend/src/api.ts` changes (`Call.ByName` → `invoke`, `Events.On` → `listen`, clipboard/window calls → Tauri plugins), plus the drag-region CSS. Keep `background: #00000000` in the xterm themes.

## Spec process (per AGENTS.md)
- Release `2.0.0` (architecture change = major). Milestone `M7`. Sprints `S15`+.
- SRS `v2.3`: rewrite the architecture/platform sections; revise FR-1 (shell per OS), FR-9 (process tree per OS), FR-10/FR-6 (taskbar flash → OS attention), FR-22 (transport); keep FR IDs; Revision History row.
- Expected DEVs (013+): Linux translucency falls back to solid; OS-specific attention behavior; anything else found in S15.
- Rust guardrails replace AGENTS.md §4 Go/Wails guardrails at the cut (translucency rules move to `interm-app`).

## Sprint plan (each with an Exit Gate)
1. **S15 Foundation + spikes:** workspace scaffold; Tauri shell renders one PTY in xterm.js on all three OSes; spike `conpty.dll` override + OSC 7501 probe through `portable-pty`; spike vibrancy; CI matrix (windows/ubuntu/macos: `cargo test`, `clippy`, `npm run build`). Gate: spikes pass or deviations logged.
2. **S16 DSA + PTY:** `interm-dsa` with ported tests and counters; `interm-pty` session/batcher/kill-tree/ancestry/shell per OS. Gate: ported dsa + pty tests green on all 3 OSes.
3. **S17 Core:** `interm-core` + `api.ts` adapter. FR-1–11, 18–21 working on Windows. Gate: ported manager tests (incl. `testdata/agents/*.jsonl` replays), Windows smoke vs 1.1.
4. **S18 Workspace + control:** FR-12–17 and FR-22 (control server, `intermctl`, MCP, agentsetup). Gate: ported control/workspace tests; Claude Code drives pills via MCP on all 3 OSes.
5. **S19 Hardening + packaging:** Linux/macOS smoke of every FR; Windows keeps Inno Setup + winget `ibinfelix.InTerm` (portable zip too); Tauri bundler for `.dmg` and `.AppImage`/`.deb`; `scripts/release.ps1` → cargo. Release Gate: all tests, a regression smoke of all FRs + DEVs, 1.1 JSON files load.

## libghostty evaluation
**What it is:** `libghostty-vt` reached 1.0 on 2026-11-06, with a stable C ABI on Windows, Linux, macOS and wasm. A safe Rust crate is available (`libghostty-vt`). It handles terminal **emulation** only: VT parsing, screen and scrollback state, and input encoding. It does no PTY work and no rendering. The library is not thread-safe, so each pill needs one instance owned by one task. Building it from source requires a Zig toolchain. In practice it is already used this way: Paneflow (Rust + GPUI, an agent-terminal multiplexer that also uses OSC 7501) replaced `alacritty_terminal` with it on Linux and on Windows/ConPTY in 2026.

**In 2.0, as the renderer: no.** xterm.js already does emulation and rendering inside the webview. Putting libghostty in the backend would parse every byte twice and wouldn't speed up rendering.

**In 2.x, as a backend screen model: yes, worth doing for solidity.** The backend currently reads the raw byte stream with:
- regexes (FR-6 prompt and attention detection, port scanning)
- `sanitizeMainPaneChunk`
- line ring buffers that feed `GetLastOutput` and MCP `read_pill_output`

Agent TUIs redraw the screen in place, which is why detection has been fragile and needed raw capture files in S10. A headless libghostty screen per pill would give:
- detection that matches against what is actually on screen
- clean rendered text for agents through MCP
- removal of the sanitizer hacks

The performance cost is small: libghostty parses with SIMD and uses about one screen grid per pill.

**In the GPUI era: the clear choice for the emulation core.** It's more complete than `alacritty_terminal` (Kitty graphics/keyboard protocols, a stable ABI), and Paneflow shows the same stack working.

**Recommendation:**
- Keep 2.0 strictly a parity port, with the byte-stream parsing ported as-is so behavior can be compared against 1.1.
- Put a `ScreenModel` trait seam into `interm-core` now.
- Add two backlog items:
  - **BL-013 (2.1):** a libghostty-vt headless screen per pill, used by detection, MCP and the main pane.  - **BL-014 (the GPUI front end):** libghostty-vt plus a GPUI renderer.
- Adding it in 2.0 would bring a Zig build dependency into three-OS CI during the riskiest phase, and it would change detection behavior while we're trying to prove parity.

## Calls I made (correct any)
- Port the ~106 Go tests to Rust first in each sprint, as the parity spec.
- Unix default shell = `$SHELL`, not pwsh.
- Keep Inno Setup on Windows for upgrade/uninstall continuity.
- Remove the Go code only at the 2.0 cut, so 1.1.x hotfixes stay possible from `main`.
- To decide before S19: macOS signing/notarization (Apple developer account) or unsigned dmg.

## Verification
- `cargo test --workspace` and `cargo clippy -- -D warnings` on the CI matrix; `npm run build` clean.
- Per-sprint manual smoke on Windows (dev loop rewritten as `scripts/dev.ps1` → `cargo tauri dev`), WSL/VM Linux, real Mac.
- MCP check: run Claude Code inside the new InTerm and use `run_in_pill`/`wait_for_pill`/ownership denial.
- Copy real 1.1 `%APPDATA%\InTerm\*.json` into the new build and confirm they load.

## Next steps
1. Docs: SRS v2.3 draft, M7 in `docs/SPRINTS.md`, BL-013–BL-015 in `docs/BACKLOG.md`, AGENTS.md status.
2. Detailed Sprint 15 implementation plan, then Sprint 15.
