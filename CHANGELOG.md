# Changelog

All notable changes to **InTerm** are documented in this file following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and tagged against [`docs/SRS_Interm_v2.1.md`](./docs/SRS_Interm_v2.1.md) and [`docs/DEVIATIONS.md`](./docs/DEVIATIONS.md).

**Versioning (from v1.1 onward):** [SemVer](https://semver.org/). Minor releases add FRs (`FR-18+`), patch releases contain fix stages only. Every release is git-tagged `vX.Y.Z`. IDs continue globally: Milestones `M6+` (one per minor release), `Sprint 9+`, Fix Stages `FS7+`, Deviations `DEV-008+`, Backlog `BL-001+`. Entry tag order is `[Milestone|FS][Sprint][FR/DEV/BL]`, e.g. `- [M6][S9][FR-18] …`. `[Unreleased]` holds only verified, untagged work. On release it is renamed to `## [X.Y.Z] - YYYY-MM-DD`.

## [Unreleased]

### Milestone 7 — v2.0.0 Rust Parity Port
#### Added
- [M7][S15][BL-015] Cargo workspace (`Cargo.toml`, `rust-toolchain.toml`, edition 2024, `unsafe_code = "deny"` outside per-OS FFI modules) with stub crates `interm-dsa`, `interm-pty`, `interm-core`, `interm-workspace`, `interm-control`, `interm-agentsetup`, `intermctl` and the Tauri 2 shell `interm-app`.
- [M7][S15][DEV-008] Spike A, verified on Windows: `interm-pty` runs sessions through `portable-pty` on the bundled ConPTY 1.25.261109001 (`conpty_dist`, unpacked to `%LOCALAPPDATA%\InTerm\conpty\<ver>\`, `INTERM_CONPTY=inbox` opt-out). DLL search is restricted with `SetDefaultDllDirectories` + `AddDllDirectory`, because a `conpty.dll` on `PATH` (for example WezTerm's) was otherwise loaded instead. The reader answers the startup `ESC[6n` that `PSEUDOCONSOLE_INHERIT_CURSOR` sends. The OSC 7501 reply test passes on the bundled ConPTY and fails on the built-in one (`tests/osc_passthrough.rs`).
- [M7][S15][FR-1] Spike C: shell contract in `interm-pty/src/shell.rs`. Windows: pwsh → powershell with the v1.1 `-EncodedCommand` wrapper. Unix: `$SHELL -lc`, falling back to `/bin/sh`. Both print the start sentinel and keep exit codes; paths with spaces are tested. A Unix process-group kill test is in `tests/unix_group.rs` (Linux/macOS results pending).
- [M7][S15][BL-015] Spike bridge in `interm-app`: `get_init_state`, `execute_command`, `send_input` and `resize` with the v1.1 `pty:output` / `pty:command_done` payloads. Output before the sentinel is dropped (`output.rs`), and UTF-8 split across reads is reassembled (`utf8.rs`). `frontend/src/api.ts` now runs on both Wails and Tauri: `call()` / `api.on`, with window drag taken from the existing `app-region` CSS.
- [M7][S15][BL-015] Spike B: `interm-app/src/backdrop.rs` applies Acrylic/Mica on Windows and vibrancy on macOS. Linux applies none and reports `solid`, so the frontend paints its opaque background. Linux and macOS visuals are still to be checked.
- [M7][S15][BL-015] CI: `.github/workflows/ci.yml` (fmt, clippy and tests on Windows/Ubuntu/macOS, plus the Go reference suite). New `scripts\dev.ps1 rust-build` / `rust-run` actions and `scripts/dev.sh`.

### Milestone 7 — v2.0.0 Rust Parity Port (planning)
#### Added
- [M7][BL-015] Planned the 2.0 Rust parity port: `docs/SRS_Interm_v2.3.md` (draft, pending approval; revises §2, §4, §6, §7 and FR-1/6/8/9/15/16/17/20/22 for Windows, Linux and macOS, with no new FRs), Milestone 7 / Sprint 15–19 in `docs/SPRINTS.md`, and the design doc `docs/superpowers/specs/2026-12-15-rust-port-design.md` (approach: core crates + Tauri 2 shell; libghostty evaluation).
- [FS8][BL-016][BL-017][BL-018][BL-019][BL-020] Logged the dock and main-pane issues reported on 2026-12-15 (blank lines between commands, Enter running an unchosen fuzzy suggestion, scattered fuzzy matches, popover overflow, removing suggestions) with root causes. They're queued after 2.0 in `docs/SPRINTS.md` (FS8, M8).
- [M7][BL-013][BL-014] Backlog entries for a headless libghostty-vt screen model per pill (2.1) and a native GPUI front end.
#### Changed
- [M7] Archived the Milestone 6 sprint plan to `docs/archive/SPRINTS_v1.1.md`. `AGENTS.md` now shows the v2.0 status and the next IDs (`M8`, `S20`, `BL-016`, SRS `v2.4`). `docs/DEVIATIONS.md` gains a v2.0 section (`DEV-013+`).

## [1.1.0] - 2026-12-07

> Milestone 6 (SRS v2.2: FR-18 to FR-22), Fix Stages FS6 and FS7, release packaging (BL-009).

### Fix Stage 7 — v1.1.0 user-test findings
#### Fixed
- [FS7][FR-7] A server asking for a port that a pill already holds is now caught before it spawns. Previously it failed to bind and crashed, so no "That port is already in use" toast appeared (user test E2). `commandPort` (`internal/manager/scanner.go`) reads the port from the command's arguments (`-Port 8123`, `--port=5173`, `-p 3000`, `PORT=8080`, `localhost:8000`), and `ExecuteCommand` checks it against `CollisionGuard` after the command check, as SRS §FR-7 specifies.
- [FS7][FR-6][DEV-012] Answering a prompt (`Deploy to production? [y/N]` → `y` + Enter) no longer rings again. The answered line stayed among the last 4 lines the scanner checks, and the next output raised it again. `SendInput` now records the output position (`managedProc.answeredLine`), and `ScanProcessTail` skips decision lines from before it. A new prompt is still detected.
- [FS7][FR-19] Activity promotion is now sticky: two busy pills (an agent and `ping -t`) used to trade the front several times a second. The front pill keeps its place for 3 s. After that, it yields to a busy pill once it has been quiet for 1.5 s, or after 12 s at most. Previously each pill had its own 400 ms debounce (`promoteOnActivity`, `internal/manager/manager.go`).
#### Changed
- [FS7][FR-6][DEV-012] The attention sound is now a choice of six synthesized tones, approved after five listening rounds: Pure tap (default), Marimba roll, Small bell, Falling third, Descending trio and Doorbell. They replace the struck bell. Depth comes from separately decaying partials, bar/tube spectra, beating doublets, an FM tine and mallet noise. They play dry and close: a narrow stereo image, a short room at 15 %, volume 50 %. Options → "Sound when a pill needs you" is now *Off + the six tones*, and picking one plays it. New setting `attentionTone` (`internal/manager/types.go`, normalized on load and save; missing or unknown → `pure-tap`), with `attentionSound` kept as the on/off switch. Touched: `frontend/src/sound.ts`, `optionsMenu.ts`, `main.ts`, `api.ts`. Test: `TestOldSettingsJSONKeepsNewDefaults` extended.
- [Tooling] `scripts/user-test.ps1`: the helpers are real commands in the test InTerm (`server`, `ask`, `crash`, `quick`, `spam`, `tree`; `.cmd` shims put first on its PATH). `setup` and `clean` refuse to run while `InTerm.dev.exe` is open, instead of half-deleting the sandbox.
#### Verified
- [FS7] On 2026-12-07: `go vet` clean, `go test -race -count=1 ./internal/... ./cmd/...` all packages pass, and `npm run build` is clean. New tests: `TestCommandPortFromArguments`, `TestCollisionGuardPreSpawnPort`, `TestAnsweredPromptDoesNotRaiseAgain`, `TestAnsweringAPromptDoesNotRaiseItAgain`, `TestActivityPromotionKeepsTheFrontSticky`.

### Milestone 6 — Sprint 14: UI Design Rework (M6C)
#### Added
- [M6][S14][BL-003] Added the design system `docs/DESIGN_SYSTEM.md`, approved 2026-12-05: principles; tokens (spacing, radius, type, color roles per theme, two elevations, motion); one Lucide icon set; component rules; efficiency budgets. Implemented as `frontend/styles/tokens.css`, `shell.css` and `modals.css`, plus `frontend/src/icons.ts` (inline SVG, no font or package). `glass.css` shrank from 2,026 to 278 lines.
- [M6][S14][FR-6][DEV-012] Added a bell when a pill starts waiting for the user. It is synthesized with Web Audio (`frontend/src/sound.ts`; no files, nothing runs between bells) and rings once per transition, not for pills already waiting at startup. New setting `attentionSound` (Options → Window, default on; an older `settings.json` loads it as on).
- [M6][S14][FR-22][DEV-011] Agent setup now also installs the embedded `interm` skill (`internal/agentsetup/skill/SKILL.md`) into `~/.claude/skills/interm/` and `~/.gemini/config/skills/interm/`. The skill teaches agents when to run work in pills and how: load the deferred tools, search, run, wait, read the output, clear the pill. An outdated copy is rewritten; Remove deletes only a copy that carries InTerm's marker. Options and the first-launch toast show the skill state (`agentsetup.go`, `optionsMenu.ts`, `main.ts`, `api.ts`).
- [M6][S14][BL-003] Added a UI preview and audit harness that never ships: `frontend/preview/` (Wails runtime mock with fixtures, 13 surfaces), `frontend/vite.preview.config.ts`, `scripts/ui-shots.ps1` (headless Edge screenshots in both themes) and `scripts/ui-perf.ps1` (CPU and private memory against an empty-page baseline).
#### Changed
- [M6][S14][BL-003] Process Stack: a 64 px bar with 42 px glass-bubble pills. Elapsed time and actions swap in the pill's tail on hover. A single `::after` ring drives the activity, arrival and attention blinks. Empty bar space drags the window (`--wails-draggable`).
- [M6][S14][BL-003] The window controls (Options, minimize, maximize, close) float in a squared frosted-glass capsule. It hides the caption glyphs DWM still paints in the extended frame (guardrail 1 untouched). Caption glyphs come from Segoe Fluent Icons, and the maximize glyph follows the window state (`api.isMaximized`).
- [M6][S14][BL-003] Restyled every remaining surface on the tokens:
  - workspace strip and git badge;
  - dock: 60 px, with context hints as `kbd`;
  - the saved-workspaces stack;
  - Options: grouped sections, no inline styles;
  - drawer and maximized-pill headers: icon buttons, Stop/Dismiss;
  - tasks popover;
  - collision and agent toasts: plain-language titles, no ⚠ glyph or `(COMMAND)` enum;
  - DSA Inspector: long values wrap one item per line instead of being cut off;
  - Safe Exit: "Close InTerm?" and "Stop all and close".

  Modals no longer blur their backdrop.
- [M6][S14][BL-003] The accent is `#7B9FD4` in dark mode (the cyan clashed) and `#2E7DE9` in light mode (the original, matching the app icon). The terminal cursor, selection and the startup banner use it (`terminalPool.ts`, `main.ts`).
- [BL-008] `scripts/dev.ps1`: `promote` and the dev `intermctl` build swap the exe by rename, because a running `intermctl mcp` can be renamed but not overwritten. Dev builds of `intermctl` are version-stamped (`internal/version`).
#### Verified
- [M6][S14] Exit gate, automated checks on 2026-12-05: `go vet ./...` clean, `go test -race ./internal/... ./cmd/...` 96/96, `npm run build` clean. Screenshot audit of every surface in both themes (`build/ui-shots/round-1` … `round-9`, `s14-final`). Idle UI cost is ≈1% of one core above an empty headless page; it was ≈25% before S14. The developer signed off every surface in the real app on 2026-12-05 (Rounds 1–9 and the final round): translucency, drag, caption capsule, accents, bell, drawer, tasks, toasts, Inspector, Safe Exit.

### Milestone 6 — Release 1.1.0 gate
#### Added
- [M6][Release][BL-009] Release packaging (Tooling). `scripts/release.ps1 -Version X.Y.Z` runs pre-flight (on `main`, CHANGELOG section, tools), stamps the version, runs the checks (`go vet`, `go test -race`, `npm run build`), and builds `dist\InTerm-X.Y.Z\`. It then produces `InTerm-X.Y.Z-portable.zip`, `InTerm-X.Y.Z-Setup.exe` and `SHA256SUMS.txt`. It never tags or publishes.
- [M6][Release][BL-009] Inno Setup installer `build/windows/installer/InTerm.iss`: per-user with no admin rights (`%LOCALAPPDATA%\Programs\InTerm`), a stable AppId, in-place upgrades that close a running InTerm, Windows 10 1809+ x64. If WebView2 is missing, a choice page offers to run Microsoft's signed bootstrapper (bundled, signature-checked at build time) or to open the download page. The uninstaller keeps `%APPDATA%\InTerm`, removes the unpacked ConPTY and runs `intermctl agents remove`. Before installing over an existing copy and before uninstalling, it finds InTerm and `intermctl` processes started from the install folder only (never a dev build elsewhere). It asks, warning that running pills will stop, then closes them. Found in the smoke test: uninstall left InTerm windows open and `InTerm.exe` on disk. Uninstall also removes the then-empty install folder (retried after those processes exit), and reinstalling into an existing InTerm folder no longer shows the "folder already exists" alert (`DirExistsWarning=no`).
- [M6][Release][BL-009][FR-17] Version stamping: both exes carry `-X interm/internal/version.Version` and a Windows version resource (`build/windows/info.json`, `intermctl.info.json`, a new `intermctl.exe.manifest`; regenerated `.syso` files, InTerm's DPI manifest unchanged). The Options footer shows "InTerm v1.1.0" (`InitState.version`).
- [M6][Release][FR-22][DEV-011] `intermctl agents remove` unregisters InTerm from Claude Code and Antigravity (MCP server, hook, skill), for the uninstaller (`cmd/intermctl/main.go`, test `TestAgentsRemove`). With `--reset-prompt` (used by the uninstaller) it also clears `agentSetupPrompted` in `settings.json`, keeping every other key. A reinstall then offers agent setup again; the smoke test found that the toast never returned after uninstall + reinstall (test `TestAgentsRemoveResetPrompt`). Options -> AI agents -> Remove doesn't reset it.
- [M6][Release][BL-009] Public-repo documents: `README.md` (features, install, SmartScreen and WebView2 notes, AI agents, shortcuts, data, architecture, build), `THIRD_PARTY_NOTICES.md` (every linked Go module and frontend package, the bundled ConPTY and Lucide, with full license texts) and `SECURITY.md` (private reporting, the named-pipe and pill-ownership trust model). Screenshots in `docs/images/`.
- [M6][Release] Backlog: BL-009 Release packaging (Done), BL-010 Code signing and BL-011 "Process finished" sound (Proposed).
- [M6][Release] Added the manual user-test plan `docs/USER_TESTS_1.1.0.md`. It covers FR-1–FR-22, the active DEVs, the S14 design and v1.0 data-file loading. Added `scripts/user-test.ps1` (`setup` / `launch -Profile fresh|v1` / `clean`). It builds a sandbox with a task chain and a cycle, a git repo with a remote, helper servers, prompts and crashes, and a v1.0.0-format data profile, then launches the dev build with `APPDATA` pointed at the sandbox, so the developer's real `%APPDATA%\InTerm` is never touched.

#### Verified
- [M6][Release][FS7] Manual user tests `docs/USER_TESTS_1.1.0.md` passed in full on 2026-12-07 (developer). They covered FR-1–FR-22, the active DEVs, the S14 design, v1.0 data files, and retests of C8, D1, D2, D6 and E2 after the FS7 fixes.

### Milestone 6 — Sprint 13: Agent Adoption (MCP, Agent Setup, Attention Hook)
#### Added
- [M6][S13][BL-006][FR-22] Added the MCP stdio server `intermctl mcp` (`internal/control/mcp.go`, official Go SDK `github.com/modelcontextprotocol/go-sdk` v1.9.0). Nine tools: `list_pills`, `search_pills`, `pill_status`, `read_pill_output`, `wait_for_pill` (annotated read-only), `run_in_pill`, `send_pill_input`, `kill_pill`, `restart_pill`. Each call opens its own pipe connection, so caller identity (DEV-010) is checked per call. Server instructions tell the agent when to use pills (anything that keeps running) versus its own shell (quick commands), to search before starting, and never to work around a denial. `run_in_pill` takes `wait_until` (`port` / `pattern`) to start a pill and wait for it in one call, returning readiness and the last output lines. Failures (not inside InTerm, denied, collision, timeout) are readable tool errors, not protocol errors.
- [M6][S13][BL-005][FR-6] Added `attention`: `intermctl attention [--clear] [--reason TEXT]` marks the caller's own pill `AWAITING_DECISION` immediately. `--hook` reads a Claude Code Notification hook's JSON from stdin (its `message` becomes the reason) and always exits 0. Hook attention clears on `--clear`, on the user's input, or when the agent reports `working`; it survives the agent's OSC 7501 `idle` report, because `idle_prompt` fires while idle (`SetPillAttention`, `hookAttnSource` in `internal/manager/control_ops.go`, `manager.go`; `MethodAttend` in `internal/control/`).
- [M6][S13][FR-22][DEV-011] Added agent setup (`internal/agentsetup/`). On first launch, if Claude Code or Antigravity is installed and not connected, a toast offers to connect them (Set up / Not now; `Settings.agentSetupPrompted`, one-way). Options → AI Agents shows per-agent state with Set up / Remove, plus manual copy buttons (registration commands, AGENTS.md / CLAUDE.md snippet, hook JSON). Set up runs `claude mcp add --scope user interm -- intermctl mcp` and `agy mcp add interm intermctl mcp`, and merges the `Notification` hook (`permission_prompt|idle_prompt` → `intermctl attention --hook`) into `~/.claude/settings.json` after a backup. Invalid JSON is never rewritten; Remove deletes only InTerm's entries (`agent_setup.go`, `main.ts`, `optionsMenu.ts`, `index.html`, `glass.css`, `api.ts`).
- [M6][S13][FR-22][FR-10] When an agent's pill exits, the pills it started keep running and pass to the user (`releaseOwnedPills` in `control_ops.go`, called from `handleExit`). Safe Exit marks agent pills with `agent · <owner>` and counts them (`main.ts`).

#### Changed
- [M6][S13][FR-22] Reads (`list`, `search`, `status`, `wait`) return a pill's Windows PID only to the agent that owns it. Denials now tell the agent to ask the user and not to stop the process another way (Stop-Process, taskkill, killing its port). Found at the S13 gate, where an agent suggested `Stop-Process` after a denied kill. This is a speed bump, not a security boundary: same-user processes can still enumerate processes (`redact` in `internal/control/server.go`).

#### Fixed
- [M6][S13][FR-7][FR-22] Agent pills now key CollisionGuard on the command, not the label. A labelled agent run (`intermctl run "npm run dev" --label web`) bypassed duplicate detection, because labels key VS Code tasks (`executeCommandInternal` and pill registration in `manager.go`). Found by `TestMCPToolsDriveRealPills`.

#### Verified
- [M6][S13] Exit gate passed on 2026-12-05. Developer manual checks with Claude Code and Antigravity CLI, each inside an InTerm pill: found the developer's running Vite server instead of starting a duplicate; started `ping -t` as a non-intrusive agent pill, read its output, typed into it and stopped it; denied when killing the developer's pill (Antigravity searched through MCP and was refused); the Claude Code Notification hook blinked the pill at a permission prompt; closing an agent pill left its pills running, owned by the user; the first-launch setup toast connected the agents. Tests: `internal/control/mcp_test.go` (real MCP client over in-memory transports against a real pipe and real pills), `server_test.go` (`attention`, PID redaction), `internal/manager/hook_test.go`, `internal/agentsetup/agentsetup_test.go` (fake CLIs, temp profile). Smoke-tested `intermctl.exe mcp` over real stdio. `go vet ./...` clean, `go test -race ./internal/... ./cmd/...` 94/94, `npm run build` clean.

### Milestone 6 — Sprint 12: Agent Control Interface (Core)
#### Added
- [M6][S12][BL-006][FR-22] Added the agent control server (`internal/control/`). It listens on the named pipe `\\.\pipe\interm-<pid>` (`github.com/Microsoft/go-winio`) and speaks line-delimited JSON-RPC 2.0. The DACL allows only the current user and SYSTEM, denies network logons, and remote clients are rejected. Methods: `list`, `status`, `search`, `output`, `wait` (exit / port / pattern, 30 s default, 10 min max) for any caller; `run` only from inside a pill; `input`, `kill`, `restart` only on pills the caller started (D4). Errors use JSON-RPC codes (permission denied, not found, collision with the existing pill's id, timeout). Started in `main.go` before any command runs and closed on shutdown.
- [M6][S12][BL-006][FR-22] Added pill ownership: `OwnerID` on `dsa.ProcessInfo`, `AgentOwnedCount` in `ProcessStackStats`, and `ControlStats` (listening, connections, calls, denied) in `AllDSAStats`, shown in the Inspector's ProcessStack card (`statsModal.ts`). `Manager.RunForAgent` starts caller-owned pills: always stacked, never maximized (`originAgent`), cwd relative to the agent's pill, and a CollisionGuard conflict returned to the agent instead of a toast. Restart keeps the owner (`internal/manager/control_ops.go`, `manager.go`, `workspace_ops.go`).
- [M6][S12][BL-006][FR-22] Added discovery: every spawned ConPTY gets `INTERM=1`, `INTERM_PIPE` and `INTERM_PROCESS_ID`. Values inherited from a parent InTerm are replaced, and the folder with `intermctl.exe` goes first on `PATH` (`pillEnvWith`).
- [M6][S12][BL-006][FR-22][DEV-010] Added caller identity. The server reads the client PID (`GetNamedPipeClientProcessId`) and matches it to a pill by FR-9 Job Object membership (`JobGuard.Contains`, `Session.ContainsPID`). Otherwise it follows the client's process ancestry to a pill's root process by PID + creation time (`pty.ProcessAncestry`, `Session.IsRoot`), because PowerShell 7.7 starts native commands outside the pill's job.
- [M6][S12][BL-006][FR-22] Added the `intermctl` console CLI (`cmd/intermctl/`): `list|search|status|output|wait|run|input|kill|restart`, flags anywhere, `--json`, exit codes 0/1/2/3 (not in InTerm)/4 (wait not reached). `scripts/dev.ps1` builds it next to `InTerm.dev.exe`.
- [M6][S12][BL-006][FR-22] Agent-owned pills show an `agent · <owner>` badge and blink cyan on arrival without taking over the screen (`topBar.ts`, `glass.css`, `api.ts`).

#### Fixed
- [M6][S12][FR-4][FR-22] Agent pills no longer claim ports they only display. FR-4 scans pill output for URLs, so Claude's pill was credited with Vite's `:5173` after reading Vite's output through `intermctl output`. `search --port 5173` then found the agent instead of the server, and the port stuck after Vite stopped. Pills that report OSC 7501 status now skip port detection and release any port claimed before their first report (`scanAndNotify` in `manager.go`; `CollisionGuard.ReleasePorts` in `internal/dsa/collision_guard.go`). Found by an agent test run; tests `TestAgentPillNeverClaimsEchoedPorts`, `TestCollisionGuardReleasePortsKeepsCommand`.
- [M6][S12][FR-22] `wait` results now include `until`/`pattern`, and `intermctl wait` says which condition was reached ("is listening on port N", "printed /pattern/", "exited with …"). `ownerId` is always serialized (`""` = the user) so `--json` callers see user ownership explicitly (`server.go`, `cmd/intermctl/main.go`, `dsa.ProcessInfo`; test `TestResultsSpellOutOwnerAndWaitGoal`).

#### Verified
- [M6][S12] Exit gate passed on 2026-12-03. Developer manual checks 1–6 passed: an agent-owned pill started from a pwsh pill with badge and blink and no takeover; `search`, `wait --until port`, `output` and collision errors; `kill` denied on a user pill and on another pill's pill; owner `input`/`restart`/`kill`; read-only access from outside InTerm; Inspector counters. Tests: `internal/control/server_test.go` (permissions, collision, wait/output, timeout, protocol errors, pipe DACL, and an end-to-end run inside a real pill with real identity), `internal/pty/job_test.go`, `internal/manager/control_ops_test.go`, `cmd/intermctl/main_test.go`. `go vet ./...` clean, `go test -race ./internal/... ./cmd/...` 84/84 (identity and pipe tests 3 consecutive runs), `npm run build` clean. An agent run (Claude Code inside a pill, 13 `intermctl` steps) passed except for the issues fixed above.

### Milestone 6 — Sprint 11: Pill Presentation
#### Added
- [M6][S11][BL-007][FR-21] Added the New-Pill View setting `newPillView` (`maximize` default / `minimized`; Options → "New-Pill View"). Old or unknown values load as `maximize` (`types.go`, `restoreSettings`/`UpdateSettings` in `manager.go`, `api.ts`, `optionsMenu.ts`, `main.ts`). Every pill now carries an origin (`originUser`, `originTaskFirst`, `originTaskChild`, `originRestart`, reserved `originAgent` for FR-22). `openViewFor` maximizes user pills, and only Instant-Stack Keyword pills in `minimized` mode. It never maximizes restarts, the second and later pills of a `TaskDAG` launch (`taskBatch` in `workspace_ops.go`), or agent pills. `process:added` carries `openView`, and the frontend opens those pills in the main pane, including grace-period promotions (`manager.go`, `main.ts`). Tests in `internal/manager/pillview_test.go`.
- [M6][S11][FR-20][DEV-009] Double-clicking a pill opens it maximized in the main pane. The second click of the double-click no longer toggles the drawer closed, and the pill's ↻ / × buttons are excluded (`topBar.ts` `onMaximize`, `main.ts`). Verified by the developer on 2026-12-03.
- [M6][S11][BL-002] Added stack-bar edge fades. A `mask-image` gradient on `.process-pills` fades a side only when there are more pills to scroll toward on it, with no fades without overflow. It updates on scroll, on track and pill resizes (`ResizeObserver`), and when pills are added, removed or reordered (`topBar.ts`, `glass.css`).

#### Changed
- [M6][S11][BL-001][FR-20] Maximize is now a main-pane takeover. The pill's persistent xterm moves into the Main Output Viewport (`#pill-takeover`, with a slim header: label, status, port, elapsed, Minimize). The main terminal is only hidden (`visibility`, so its size and PTY don't change) and keeps receiving output and scrollback. Minimize, `Shift+Esc`, clicking the pill, and focusing or submitting from the dock restore it. Switching pills while maximized keeps the takeover. Restarting a maximized pill reopens it maximized, and closing a modal or popover refocuses the maximized pill instead of the dock (`drawer.ts`, `main.ts`, `terminalPool.ts` `focusMounted`, `index.html`, `glass.css`; the old 100%-tall drawer `maximized` styles were removed). PTY sizes resync on every transition, and the backend's resize suppression keeps them from counting as FR-19 activity.

#### Verified
- [M6][S11] Exit gate passed on 2026-12-03. Developer manual checks 1–6 passed: `Ctrl+Enter` and grace-period promotions open maximized with full I/O and no false promotions; Minimize, `Shift+Esc` and pill click restore the main terminal with its scrollback; `minimized` mode maximizes only keyword commands and persists; only the first task pill maximizes and a restarted maximized pill returns maximized; no fades with one pill, overflow fades only the side with more pills, drag-reorder works. `go vet ./...` clean, `go test -race ./internal/...` 68/68, `npm run build` clean, dev `.exe` builds.

### Milestone 6 — Sprint 10: AI Agent Attention Signals
#### Added
- [M6][S10][BL-005][FR-6] Added a debug-only raw PTY recorder for building agent-detection fixtures. When `INTERM_CAPTURE_DIR` is set, every process's raw ConPTY chunks are appended, unfiltered and with millisecond timestamps, to `<dir>/<time>_<id>_<label>.jsonl`. When unset, it's fully disabled (`internal/manager/capture.go`, hooked into `handleChunk`/`handleExit` in `internal/manager/manager.go`). Tests in `internal/manager/capture_test.go`. Added `scripts/dev.ps1 capture` and the task `InTerm: Capture Dev (record pill output)`, which records into `build\bin\captures\`. Recordings also log terminal size (`resize`), bytes InTerm writes back (`in`), and the length (never the content) of user input (`key`).
- [M6][S10][BL-005][FR-6][DEV-008] Added OSC 7501 Program Status support for agent CLIs. InTerm answers the `OSC 7501 ; ?` probe and turns `state=blocked` reports into `AWAITING_DECISION`, with reasons like "Claude Code needs permission: …". Any other state clears it. A byte-level scanner that survives chunk boundaries also recognizes standalone `BEL`, `OSC 9` (excluding `9;4` progress) and `OSC 777;notify` for other tools (`internal/manager/programstatus.go`, `applyTermSignals` in `manager.go`). Pills get `AGY_CLI_OSC7501=on` unless the user set it. Tests: `programstatus_test.go` and `attention_test.go`.
- [M6][S10][FR-6][DEV-008] Bundled Microsoft ConPTY `1.25.261109001` (`conpty.dll` + `OpenConsole.exe`, MIT, signed) embedded in the exe and unpacked to `%LOCALAPPDATA%\InTerm\conpty\<version>\`, falling back to the Windows built-in ConPTY (`INTERM_CONPTY=inbox` forces it). The built-in ConPTY drops OSC replies, so agents never received InTerm's answer. Replaced `github.com/UserExistsError/conpty` with an adapted in-house host (`internal/pty/conpty_windows.go`, `conpty_dist.go`, `conptydist/README.md`). `TestBundledConptyPassesOSCReplies` passes on the bundled ConPTY and fails on the built-in one. `.gitignore` now allows the two vendored binaries.
- [M6][S10][BL-005][FR-6][FR-17] Added the amber blink for pills awaiting a decision (border, tint and status dot; static amber under reduced motion), replacing the soft ring pulse (`frontend/styles/glass.css`). Added the taskbar flash (`FlashWindowEx` `FLASHW_TRAY|FLASHW_TIMERNOFG`, skipped while InTerm is focused, stopped once no pill waits) in `taskbar_windows.go` / `main.go`, with the setting `flashTaskbarOnAttention` (default on, Options → "Flash Taskbar on Attention"; `types.go`, `api.ts`, `optionsMenu.ts`, `main.ts`).

#### Changed
- [M6][S10][FR-6] `AWAITING_DECISION` raised by patterns or signals now clears on any keystroke (not only Enter) and on new non-prompt output. Pills reporting OSC 7501 follow the agent's own state instead, and pattern heuristics are off for them (DEV-008).
- [M6][S10][FR-17] `settings.json` now loads on top of the defaults, so keys missing from an older file keep their default values (`restoreSettings` in `manager.go`).
- [M6][S10][FR-6][DEV-008] OSC 7501 `blocked` raises attention only once it has lasted 400 ms (`kind=auth`: 3 s, which absorbs Antigravity 1.5's sign-in blip at every startup). An agent that is already blocked when its pill reaches the stack blinks immediately. A terminal bell within 1 s of input to the same pill is ignored as a reaction to a keystroke (e.g. `less` at end of file); OSC 9/777 always count. Attention timers run on a schedulable clock (`Manager.after`/`now`).

#### Fixed
- [M6][S10] Manager tests no longer depend on the developer's `%APPDATA%\InTerm\settings.json` (attention tests use defaults), and no longer write recordings when the suite runs inside a capturing InTerm (`main_test.go` clears `INTERM_CAPTURE_DIR`).

#### Verified
- [M6][S10][FR-6] Exit gate passed on 2026-12-03. Replay tests over 10 real recordings (`internal/manager/testdata/agents/`, personal data scrubbed, see its README): Claude Code and Antigravity each produce exactly one attention period per question, then clear, with one taskbar flash. `npm run dev` (Vite), `go test` (pass and failure), `dir`, `git pull`, the `git log` pager and the `node` REPL produce none (`fixtures_test.go`). Developer manual checks 1–6 passed: blink, taskbar flash, `Ctrl+Shift+D`, no false positives, the flash setting, and the DEV-008 regression pass of main pane, pager, instant-stack, kill/restart and exit confirmation on the bundled ConPTY. `go test -race ./internal/...` 64/64 (3 consecutive runs), `npm run build` clean, release `.exe` builds.

#### Fixed
- [M6][S10][BL-008] Fixed dev tasks run from inside `InTerm.dev.exe` (its own Tasks popover) closing the window without rebuilding. The stop step killed the dev window, whose job object (FR-9) also killed the running script. `scripts/dev.ps1` now detects when it's running under `InTerm.dev.exe` and hands `build`/`run`/`capture` to a detached helper created through WMI (outside the job), logging to `build\bin\dev-handoff.log`. `hot` refuses with a clear message. Verified with a simulated dev host: the helper rebuilt and relaunched in about 4 s.

### Milestone 6 — Sprint 9: Dev Loop & App Identity
#### Added
- [M6][S9][BL-008] Added the dev build-and-relaunch loop: `scripts/dev.ps1` (`stop` / `build` / `run` / `hot`) and the `.vscode/tasks.json` tasks `InTerm: Stop Dev`, `InTerm: Build Dev` (default build task), `InTerm: Run Dev` and `InTerm: Dev (Hot UI)`. They only ever stop or replace `build\bin\InTerm.dev.exe`, never a running `InTerm.exe`. Hot mode starts Vite, waits for it over HTTP (Vite binds IPv6 `::1`), launches the dev exe with `FRONTEND_DEVSERVER_URL`, and frees port 5173 on exit. Documented in `AGENTS.md` §4.
- [M6][S9][BL-004] Added the InTerm app icon (`❯_` prompt on a dark glass tile): `build/appicon.svg` source, `build/appicon.png` (1024²), multi-size `build/windows/icon.ico` (16–256), and the embedded Windows resource `rsrc_windows_amd64.syso` (generated with `wails3 generate syso` and a deliberately minimal `build/windows/InTerm.exe.manifest`). The PNG is also embedded as the `application.Options.Icon` fallback in `main.go`. Verified that the exe icon and the live window icon (`WM_GETICON`) both show the logo.
- [M6][S9][BL-008] Added `launch` mode to `scripts/dev.ps1` and the tasks `InTerm: Launch Dev` and `InTerm: Restart Dev (Stop > Build > Launch)`, which run Stop → Build → Launch in `sequence` (`.vscode/tasks.json`).

#### Fixed
- [M6][S9][BL-004] Fixed blurry text and controls introduced by the embedded manifest. A manifest without DPI entries made Wails skip its runtime DPI setup, so the window ran DPI-unaware (96 DPI, bitmap-stretched at 125%). `build/windows/InTerm.exe.manifest` now declares `permonitorv2,permonitor`, the same per-monitor V2 mode v1.0 got at runtime (verified 120 DPI, per-monitor). Added as `AGENTS.md` guardrail 5.
- [M6][S9][BL-008] Fixed `InTerm: Dev (Hot UI)` showing a WebView2 error page. Dev builds load `http://wails.localhost:5173`, which WebView2 resolves to IPv4 `127.0.0.1`, while Vite listened only on IPv6 `::1`. Pinned Vite to `127.0.0.1` (`frontend/vite.config.ts`) and updated `scripts/dev.ps1` and the manual hot-reload steps in `AGENTS.md`.

#### Verified
- [M6][S9] Exit gate passed with the developer's manual checks: window/taskbar icon, sharp text at 125% scaling, translucency, `Dev (Hot UI)` live CSS reload, and `Restart Dev` sequence. Also verified `go vet ./...` and `go test -race -count=1 ./internal/...` (all packages PASS), plus dev-loop `stop`/`build`/`run`/`hot` runs with a stable `InTerm.exe` left untouched.

### Docs — v1.x Release Governance
#### Added
- [Docs] Established the v1.x release lifecycle: SemVer releases, global IDs (`M6+`, `Sprint 9+`, `FS7+`, `FR-18+`, `DEV-008+`, `BL-001+`), a Backlog → SRS revision → Sprint feature intake pipeline, and a per-release regression/migration gate (`AGENTS.md`, `docs/SPRINTS.md`, new `docs/BACKLOG.md`). Archived the v1.0 sprint plan to `docs/archive/SPRINTS_v1.0.md` and tagged `v1.0.0` → `79564d6`.

- [M6][Docs][FR-18]–[FR-22] Approved **SRS v2.2** (`docs/SRS_Interm_v2.2.md`) for v1.1. It adds `FR-18`–`FR-22`, revises `FR-6`, `FR-7`, `FR-10`, `FR-11`, `FR-17`, §2, §3, §6 and §7, and adds Milestone 6. Planned `BL-001`–`BL-008` into Sprints 9–14 (`docs/BACKLOG.md`, `docs/SPRINTS.md`).

#### Changed
- [M6][Docs] Marked `DEV-002`/`003`/`004` as superseded by `FR-18`/`19`/`20` (`docs/DEVIATIONS.md`).
- [Docs] Added a `Status` field and an entry template to `docs/DEVIATIONS.md`, and restricted `DEV-xxx` to genuine SRS divergences. `DEV-002`/`003`/`004` are marked for promotion to FRs in SRS v2.2.

### Fix Stage FS6 — Tokyo Night Light, Responsive Strip, Detached Cleanup & Main Scrollback
#### Changed
- [FS6][DEV-004][FR-17] Restyled Light Mode to a muted, high-contrast **Tokyo Night Light (Tokyo Night Day)** palette (`#343b58` ink, `#2e7de9`/`#387068`/`#8f5e15`/`#c64343`/`#7847bd` ANSI & accents) and lowered Light Mode translucency to match Dark Mode (Acrylic `0.14`, Mica `0.06`, `--glass-fill` `0.42`, `--dock-tint` `0.50`) in `frontend/styles/glass.css`, `frontend/src/terminalPool.ts`, and `frontend/src/optionsMenu.ts`.

#### Fixed
- [FS6][FR-15][FR-16] Prevented narrow-window overlap of `Explorer`, `Code`, `×`/`⋯`, and `Workspaces` buttons via flexible `.workspace-left` truncation, `flex-shrink: 0` right controls, and responsive breakpoints (`≤1080px` icon-only `Code`/`Explorer`, `≤920px` compact `Workspaces` + hidden dock hint) in `frontend/styles/glass.css`.
- [FS6][DEV-007][FR-3] Tagged foreground `"main"` `pty:output` chunks (including the `❯ <cmd>` echo) with `sourceId` and timer-promoted `process:added` events with `promotedFromMain: true` so commands promoted to their own Top Bar pill roll back and clear their warmup output from the main terminal without losing earlier history (`internal/manager/types.go`, `internal/manager/manager.go`, `frontend/src/api.ts`, `frontend/src/main.ts`).
- [FS6][DEV-007][FR-2] Restored full main-terminal scrollback history (`10,000` lines + `Shift+PageUp`/`Shift+PageDown` scrolling from anywhere) by buffering/discarding pre-`StartSentinel` Windows ConPTY screen-clear bootstrap noise and sanitizing non-interactive ConPTY display erases & absolute cursor jumps via `sanitizeMainPaneChunk` (`internal/manager/manager.go`, `internal/manager/manager_test.go`, `frontend/src/main.ts`).
- [FS6] Verified Vite/TypeScript build, `go test -v -race -count=1 ./internal/...` (38/38 tests PASS), and standalone `build/bin/InTerm.exe` (13.35 MB).

---

## [1.0.0] - 2026-12-02

### Fix Stage FS5 — TUI Escape Passthrough, Help Wordbank & Glass Polish
#### Added
- [FS5][DEV-005][FR-3] Expanded `isInlineOnlyCommand` with a universal help/read-only wordbank (`man`, `help`, `get-help`, `less`, `more`, `rg`, `grep`, `--help`, `-h`, `-?`, `/?`) paired with automatic `mainTerm` keyboard focus handoff (`pty:fg_started` / `pty:command_done`) so interactive pagers accept navigation keys (`Up`/`Down`/`Space`/`Enter`/`q`/`Ctrl+C`) directly and return focus to the dock on exit (`internal/manager/manager.go`, `frontend/src/main.ts`, `frontend/src/commandDock.ts`).
- [FS5][FR-16] Added cascading close animation downward into the `Workspaces` button for floating workspace bubbles (`frontend/src/workspaceBar.ts`, `frontend/styles/glass.css`).

#### Changed
- [FS5][FR-17] Enhanced Liquid Glass specular borders and highlights across process pills, Menu, and frameless window controls (`frontend/styles/glass.css`).

#### Fixed
- [FS5][DEV-005][FR-5] Passed plain `Esc` straight through to focused pill terminals so interactive CLI/AI agent TUIs (e.g., Claude Code `/usage` and `/context`, `vim`, `less`) handle `Esc` natively without closing the pill; bound `Shift+Esc` to hide the drawer (`frontend/src/main.ts`, `frontend/index.html`).
- [FS5][FR-2][FR-5] Focusing or submitting a foreground command from the main Command Dock now hides any open or maximized pill drawer (`frontend/src/main.ts`, `frontend/src/commandDock.ts`).
- [FS5][FR-14] Prevented the workspace directory and Git status strip from overlapping main terminal output (`frontend/styles/glass.css`).

### Fix Stage FS4 — Light Mode, Maximizable/Resizable Drawer & Strict Task Dependencies
#### Added
- [FS4][DEV-004][FR-17] Added Light/Dark theme switching persisted to `settings.json` (`theme` field), synced with Windows DWM `DWMWA_USE_IMMERSIVE_DARK_MODE` (`backdrop_windows.go`) and dynamic Light/Dark `xterm.js` ANSI themes (`internal/manager/types.go`, `frontend/src/terminalPool.ts`, `frontend/src/optionsMenu.ts`, `frontend/styles/glass.css`).
- [FS4][DEV-004][FR-5] Added `⤢ Maximize` / `⤡ Minimize` drawer toggle (expanding a pill terminal to 100% of the main viewport) and a bottom-edge drag resize handle (`22%`–`96%` height) in `frontend/src/drawer.ts`, `frontend/index.html`, and `frontend/styles/glass.css`.

#### Fixed
- [FS4][FR-13] Replaced wave-only prerequisite launching with per-dependency `TaskDAG` barriers waiting on clean exit or background readiness cues (listening port / ready log signals) so dependent tasks never race prerequisite services (`internal/manager/workspace_ops.go`, `internal/manager/workspace_ops_test.go`).
- [FS4][FR-3] Prevented opening a pill drawer (and resulting ConPTY resize repaints) from falsely promoting pills to the front of `ProcessStack` via `suppressPromoteUntil` and genuine `newLinesAppended` checks (`internal/manager/manager.go`).
- [FS4][FR-16] Removed drop shadows from floating Workspaces bubbles (`frontend/styles/glass.css`).

### Fix Stage FS3 — Native Windows 11 Translucency, Right-Click Close, Drag Reorder & Activity Promote
#### Added
- [FS3][DEV-003][FR-3][FR-5] Added `ProcessStack.MoveRelative` ($O(1)$ doubly-linked-list relinking) and `HeadID` (`internal/dsa/process_stack.go`, `internal/dsa/process_stack_test.go`), right-click pill kill/dismiss, HTML5 drag-and-drop pill reordering (`Manager.ReorderProcess`), and debounced output-activity auto-promotion (`promoteOnActivity` + `"process:reordered"` glow) in `internal/manager/manager.go` and `frontend/src/topBar.ts`.

#### Fixed
- [FS3][FR-17] Fixed Windows 11 Acrylic/Mica translucency on Wails v3 `WS_EX_NOREDIRECTIONBITMAP` DirectComposition windows using `DwmExtendFrameIntoClientArea(-1)`, `DWMWA_SYSTEMBACKDROP_TYPE`, `DisableFramelessWindowDecorations: true`, and `uxtheme.dll!SetWindowThemeAttribute(WTA_NONCLIENT)` while keeping `WS_SYSMENU` intact (`backdrop_windows.go`, `main.go`).
- [FS3] Isolated test `wsStore` and `historyStore` to `t.TempDir()` in `internal/manager/manager_test.go` and `internal/manager/scanner_test.go` so automated tests never mutate `%APPDATA%\InTerm\settings.json`.

### Fix Stage FS2 — Parallel VS Code Tasks, Top-Bar Menu & Unified Glass Color
#### Changed
- [FS2][DEV-006][FR-11][FR-17] Moved the **Menu** button into the Top Bar (replacing the standalone `DSA` button) and placed the **Live DSA Inspector** launcher inside Menu (`frontend/index.html`, `frontend/src/optionsMenu.ts`).
- [FS2][FR-16] Unified the floating Workspaces menu color with the rest of the Liquid Glass UI (`frontend/styles/glass.css`).

#### Fixed
- [FS2][FR-13][FR-7] Fixed composite parallel `.vscode/tasks.json` tasks (`dependsOrder` defaulting to `"parallel"` per VS Code specification) so parallel child tasks launch into separate Top Bar pills instead of running inline on the main pane, and keyed `CollisionGuard` by task label so distinct tasks never false-collide (`internal/workspace/tasks.go`, `internal/manager/workspace_ops.go`, `internal/manager/manager.go`, `internal/manager/workspace_ops_test.go`).

### Fix Stage FS1 — Output Copy, `@` Output Tagging, Path Autofill & Floating Workspaces
#### Added
- [FS1][DEV-002][FR-2][FR-8] Added terminal text selection copy/paste (`Ctrl+C` with selection, `Ctrl+Shift+C`, right-click copy, `Ctrl+Shift+V`), `@` output tagging (`@main`, `@1..N` inserting the last ANSI-stripped `RingBuffer` output into the prompt), and filesystem path autocompletion (`cd`, `dir`, `tree`, executable paths) in `internal/manager/paths.go`, `internal/manager/paths_test.go`, `internal/manager/manager.go`, `frontend/src/commandDock.ts`, `frontend/src/terminalPool.ts`, and `frontend/src/main.ts`.
- [FS1][DEV-002][FR-16] Separated Saved Workspaces into a collapsible floating bubbles stack above the workspace strip (`frontend/src/workspaceBar.ts`, `frontend/index.html`, `frontend/styles/glass.css`).

#### Changed
- [FS1][FR-3][FR-5] Made clicking an active Top Bar pill toggle its drawer closed (`frontend/src/main.ts`); enlarged Top Bar (`64px`), pills (`42px`), and the Blended Pinned Command Dock (`frontend/styles/glass.css`).

#### Fixed
- [FS1][FR-2][FR-3] Eliminated faint native Windows caption buttons bleeding behind custom frameless controls (`backdrop_windows.go`, `main.go`) and stopped auto-stacked commands from scrolling the main viewport downward (`internal/manager/manager.go`, `frontend/src/main.ts`).

### Fix Stage FS0 — Post-M5 Stabilization, Hotkeys & Ergonomics
#### Added
- [FS0][FR-3] Added invisible post-boot `StartSentinel` (`\x1b]777;INTERM_START\x07`) in `internal/pty/shell.go` and `isInlineOnlyCommand` in `internal/manager/manager.go` so PowerShell cold-start latency and fast listing commands (`dir`, `tree`, `git branch`) never falsely spawn pills.
- [FS0][FR-13][FR-15] Added `Tasks (N)` popover listing all detected `.vscode/tasks.json` tasks and replaced plain `code .` / `explorer .` labels with iconized quick-action buttons (`frontend/src/workspaceBar.ts`, `frontend/styles/glass.css`).
- [FS0][DEV-001] Promoted universal `Ctrl`-based primary shortcuts (`Ctrl+1..9`, `Ctrl+W`/`Ctrl+Shift+X`, `Ctrl+Shift+R`, `Ctrl+Shift+D`, `Ctrl+,`) while keeping all original `Alt+` shortcuts and `Ctrl+Shift+W` as aliases (`frontend/src/main.ts`, `frontend/src/topBar.ts`, `frontend/src/optionsMenu.ts`).

#### Fixed
- [FS0][FR-11] Converted Live DSA Inspector and Top Bar updates to in-place DOM patching with one-shot `.pill-entering`/`.modal-entering` classes so 500ms polling never blocks clicks or re-triggers animations on unrelated clicks (`frontend/src/statsModal.ts`, `frontend/src/topBar.ts`, `frontend/styles/glass.css`).
- [FS0] Hidden default Windows scrollbars and enlarged toolbar controls and the Command Dock (`frontend/styles/glass.css`).

---

### Milestone 5 — Workspace Intelligence, VS Code Tasks, Bookmarks & Options Menu
#### Added
- [M5][FR-12] Implemented upward workspace marker detector (`.vscode/tasks.json`, `.git`, `package.json`, `*.sln`/`*.csproj`, `go.mod`, `pyproject.toml`) with in-memory cache in `internal/workspace/detector.go`.
- [M5][FR-13] Implemented JSONC `.vscode/tasks.json` parser (`//`, `/* */`, trailing commas, `${workspaceFolder}` substitution) in `internal/workspace/tasks.go`, wired to `TaskDAG` topological wave execution (`sequence`/`parallel`), cycle rejection, `isBackground` auto-stacking, and dynamic `CommandTrie` `task <label>` indexing in `internal/manager/workspace_ops.go`.
- [M5][FR-14][FR-15] Implemented non-blocking `git status --porcelain=v2 --branch` watcher (`internal/workspace/git.go`) and `frontend/src/workspaceBar.ts` displaying the live glass Git badge and dismissible contextual quick-action chips (`code .`, `explorer .`, default VS Code task).
- [M5][FR-16][FR-17] Implemented `%APPDATA%/InTerm/workspaces.json` and `settings.json` persistence (`internal/workspace/store.go`), native Windows folder picker (`app.Dialog.OpenFile()`), opt-in **Open in New Window** (`--cwd`), live Windows 11 DWM backdrop switching (`Acrylic`/`Mica`/`Solid Dark` via `backdrop_windows.go`), and the frosted-glass Options & Workspaces Menu (`Ctrl+Shift+W`, `frontend/src/optionsMenu.ts`).
- [M5] Passed Milestone 5 / Release Gate: Vite/TypeScript build, `go test -v -race -count=1 ./internal/...` (32/32 tests PASS across `dsa`, `pty`, `manager`, `workspace`), and standalone GUI release build `build/bin/InTerm.exe` (13.26 MB).

### Milestone 4 — AI Decisions, Collision Guardrails, Fuzzy Autocomplete & Live DSA Inspector
#### Added
- [M4][FR-6] Implemented ANSI-stripped `RingBuffer` tail scanner for interactive AI decision prompts (`[y/N]`, `(yes/no)`, `Approve`, `Allow`, `Press Enter`, idle-after-question heuristic), error cues, and listening ports (`localhost:XXXX`, `Listening on :XXXX`) wired to `AttentionQueue`, Top Bar amber/red pulses, and `Alt+D` drawer focus in `internal/manager/scanner.go`, `internal/manager/manager.go`, and `frontend/src/main.ts`.
- [M4][FR-7] Wired `CollisionGuard` pre-spawn command & listening-port checks to a frosted-glass decision toast (`[Focus Existing]`, `[Restart Existing]`, `[Run Anyway]`) in `internal/manager/manager.go` and `frontend/src/main.ts`.
- [M4][FR-8][FR-2] Added `%APPDATA%/InTerm/history.json` persistence (`internal/manager/history.go`) and upgraded `frontend/src/commandDock.ts` with inline exact-prefix ghost-text (`Tab` / `Right Arrow`) and a 5-item upward-expanding fuzzy suggestion popover with matched-character highlighting (`Ctrl+N` / `Ctrl+P`).
- [M4][FR-11] Built read-only Live DSA Inspector modal (`Ctrl+Shift+I`, `:stats`, or top-bar `DSA` button) displaying live 500ms metrics from all six `/internal/dsa/` modules in `frontend/src/statsModal.ts`.
- [M4] Passed Milestone 4 Gate: Vite/TypeScript build, `go test -v -race -count=1 ./internal/...` (26/26 tests PASS), and `build/bin/InTerm.exe` build.

### Milestone 3 — Process Stack, Glass Drawer & Safe Exit
#### Added
- [M3][FR-3] Implemented 3-trigger auto-stacking (`1500ms` configurable grace timer, `0ms` instant-stack keywords, `Ctrl+Enter` manual stack), per-process `RingBuffer` line ingestion, `terminalPool.ts` persistent `xterm.js` DOM re-parenting, and `topBar.ts` liquid glass pills in `internal/manager/manager.go`, `internal/manager/types.go`, `internal/manager/manager_test.go`, `frontend/src/terminalPool.ts`, and `frontend/src/topBar.ts`.
- [M3][FR-4][FR-5][FR-9][FR-10] Implemented Slide-Down Glass Drawer (`frontend/src/drawer.ts`), pill/drawer quick-controls (`Alt+1..9`, `Ctrl+Tab`, `Alt+R`, `Alt+K`, `Esc`), Persistent vs. Auto-Dismiss Clean Exits (3s fade) modes, Windows process-tree termination on kill/exit, and the Safe Exit Confirmation Modal (`main.go`, `frontend/src/main.ts`).
- [M3] Passed Milestone 3 Gate: Vite/TypeScript build, `go test -v -race ./internal/...` (all 23 tests PASS), and `build/bin/InTerm.exe` build.

### Milestone 2 — Wails v3 Shell, ConPTY & Blended Command Dock
#### Added
- [M2][FR-1] Implemented PowerShell resolution (`pwsh.exe` with clean `powershell.exe` fallback), UTF-16LE `-EncodedCommand` ConPTY wrapper, 16ms/4KB batched output emitter, and Windows Job Object + `taskkill /T /F` process-tree killer foundation in `internal/pty/shell.go`, `internal/pty/batcher.go`, `internal/pty/killer_windows.go`, `internal/pty/session.go`, and `internal/pty/pty_test.go`.
- [M2][FR-2] Bootstrapped Wails v3 (`v3.1.0`) frameless translucent Windows window (`Acrylic` backdrop, native drag region) in `main.go`, `internal/manager/manager.go`, `frontend/styles/glass.css`, `frontend/src/api.ts`, `frontend/src/commandDock.ts`, and `frontend/src/main.ts` with transparent `xterm.js` + `@xterm/addon-fit` and the Blended Pinned Command Dock.
- [M2] Passed Milestone 2 Gate: Vite/TypeScript build, `go test -v -race ./internal/...`, and standalone `build/bin/InTerm.exe` compilation.

### Milestone 1 — Core Data Structures (`/internal/dsa/`)
#### Added
- [M1][FR-3][FR-11] Implemented `ProcessStack` (doubly linked list + ID/PID hash maps) with O(1) insert/delete/lookup/promote and live counters in `internal/dsa/process_stack.go` and `internal/dsa/process_stack_test.go`.
- [M1][FR-6][FR-11] Implemented `AttentionQueue` (scratch-built binary min-heap + index map) ranking `CONFLICT` > `AWAITING_DECISION` > `ERROR` > `RUNNING` with heapify counters in `internal/dsa/attention_queue.go` and `internal/dsa/attention_queue_test.go`.
- [M1][FR-3][FR-6][FR-11] Implemented fixed-capacity `RingBuffer` (default 2,000 lines) with O(1) append/read and eviction counters in `internal/dsa/ring_buffer.go` and `internal/dsa/ring_buffer_test.go`.
- [M1][FR-7][FR-11] Implemented `CollisionGuard` (normalized `(working_dir, command_signature)` + port hash maps) with prevented/bypassed collision telemetry in `internal/dsa/collision_guard.go` and `internal/dsa/collision_guard_test.go`.
- [M1][FR-8][FR-11] Implemented `CommandTrie` (prefix tree + Stage-2 subsequence & bounded Damerau-Levenshtein fuzzy matcher, dynamic task replacement, branch pruning, and lookup counters) in `internal/dsa/command_trie.go` and `internal/dsa/command_trie_test.go`.
- [M1][FR-13][FR-11] Implemented `TaskDAG` (adjacency-list DAG with Kahn's topological sort, parallel execution waves, and DFS cycle detection) plus unified `AllDSAStats` snapshot in `internal/dsa/task_dag.go`, `internal/dsa/task_dag_test.go`, and `internal/dsa/stats.go`.
- [M1] Passed Milestone 1 Gate: `go test -v -race -cover ./internal/dsa/...` (17/17 tests PASS, 86.8% coverage).

### Sprint 0 — Toolchain & Repository Bootstrap
#### Added
- [Docs] Authored iterative sprint implementation plan (`Sprint 0` – `Sprint 8`) mapping Milestones `M1`–`M5`, `FR-1`–`FR-17`, all 6 `/internal/dsa/` modules, and Section 6 NFRs in `docs/SPRINTS.md`.
- [Docs] Initialized `CHANGELOG.md` per `AGENTS.md` audit trail protocol.
- [S0] Initialized Go module (`go.mod` for `interm`), `.gitignore`, and SRS Section 7 directory layout; verified `go1.27.4`, `wails3 v3.1.0`, `WebView2 158.0.4370.45`, `node v22.20.0`, and `pwsh`.

#### Fixed
- [Docs] Reconciled `AGENTS.md` Functional Requirement IDs (`FR-1`–`FR-17`), Milestone 3/4 alignment, and `docs/` relative paths to match `docs/SRS_Interm_v2.1.md` 1:1.
