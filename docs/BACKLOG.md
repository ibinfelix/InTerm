# InTerm — Feature Backlog (`BL-xxx`)

> Bugs, fixes and ideas that are **not yet part of the SRS**. An item only becomes buildable after it is approved for a release and specified in the next SRS revision: a new `FR-xx`, or a revised existing FR/section (see [`AGENTS.md`](../AGENTS.md) §2 "Feature Intake Pipeline"). **Exception:** `Tooling` items (developer workflow that does not ship in the app) need no SRS entry.

## Lifecycle
`Proposed` → `Approved (vX.Y)` → `Specified (FR-xx in SRS v2.x)` → `Scheduled (Sprint N)` → `Done (Sprint N)` → `Shipped (vX.Y.Z)` · Rejected items are deleted from the table.

## Field Guide
- **Type:** `Bug` (spec'd behavior doesn't work) · `Change` (revise existing FR/section) · `Feature` (new FR) · `Tooling` (dev workflow, no SRS entry)
- **Priority:** `P1` (next release) · `P2` (soon) · `P3` (someday)
- **Size:** `S` (≤1 sprint slice) · `M` (1 sprint) · `L` (multi-sprint / own milestone)
- **Touches DSA?:** `Yes` if it adds or changes a `/internal/dsa/` structure (it must then expose `FR-11` Inspector counters)

## Batch Intake (items arriving between sprints)
New items get the next `BL-xxx` as `Proposed` and are triaged **at the next sprint boundary**, never mid-sprint. The one exception is a bug that blocks the current sprint's exit gate. Approved items go into an unstarted sprint or a new sprint. The UI rework sprint (`BL-003`) always stays last in the milestone.

## Backlog

| ID | Type | Title | Summary / Motivation | Priority | Size | Touches DSA? | Target | Status | FR / Sprint |
| :---: | :---: | :--- | :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| BL-001 | Change | Maximize = main-pane takeover | Maximizing a pill's drawer should render that pill's terminal **in the main terminal pane** (not just a 100%-tall overlay). The pill owns the main frame until minimized, then normal pill-drawer behavior returns. | P1 | M | No | 1.1.0 | Done (S11) | FR-20 (DEV-004 promoted) / S11 |
| BL-002 | Bug | Stack bar edge fades | The `.process-pills` track hard-clips pills at its edges. Fade the edges instead, **only on sides with more content to scroll toward** (no left fade at scroll start, no right fade at scroll end). | P1 | S | No | 1.1.0 | Done (S11) | SRS §3.2 / S11 |
| BL-003 | Change | UI design rework | **MAJOR REWORK, final sprint.** Remove the "AI-generated" look and make the UI more tasteful while keeping the lean, modern Acrylic + Liquid Glass theme. Runs only after every other v1.1 item is gated and tested. | P1 | L | No | 1.1.0 | Done (S14) | SRS §3.1–3.2, DEV-012 / S14 |
| BL-004 | Bug | App & taskbar icon | The exe and taskbar show the default executable icon. Add an app icon based on the `>` logo (exe resource + runtime window/taskbar icon). | P1 | S | No | 1.1.0 | Done (S9) | SRS §2 / S9 |
| BL-005 | Bug | AI agent attention blink | When AI agents (Claude Code, Antigravity CLI) wait for a decision or input, the user can't tell until they open the drawer. FR-6 detection evidently misses these TUIs. Make detection work for them and make the pill **blink** until the user responds, plus flash the taskbar when InTerm is unfocused (D1). An exact Claude Code `Notification` hook signal follows in S13. | P1 | M | No | 1.1.0 | Done (S10, S13) | FR-6 (Changed), DEV-008 / S10, S13 |
| BL-006 | Feature | AI ↔ InTerm integration | **MAJOR FEATURE.** Let AI agents control InTerm directly, so they run long-lived tasks as **InTerm pills** instead of in their own hidden background shells. MCP over stdio (`intermctl mcp`) relaying to InTerm over a current-user named pipe (D3/D5). Agents may read, search and wait on any pill, but only type into, kill or restart pills they created (D4). | P1 | L | No | 1.1.0 | Done (S12, S13) | FR-22, DEV-010, DEV-011 / S12–S13 |
| BL-007 | Feature | Auto-maximize new pills | Creating a pill gives the user little sense of what happened. By default, every new pill opens **maximized** (see BL-001). The alternative `minimized` setting still maximizes Instant-Stack Keyword commands. Pills started by AI agents never take over the screen (D2). | P1 | S | No | 1.1.0 | Done (S11) | FR-21 / S11 |
| BL-008 | Tooling | Dev build & relaunch task | `.vscode/tasks.json` task that closes any running `InTerm.dev.exe`, rebuilds the frontend and Go binary into `build\bin\InTerm.dev.exe`, and relaunches it. Usable by AI agents for fast iteration, plus a hot-reload variant. | P1 | S | No | 1.1.0 | Done (S9) | — (Tooling) / S9 |
| BL-009 | Tooling | Release packaging | Version-stamped exes (`internal/version`, Windows version resources), `scripts/release.ps1` (checks, build, portable zip, Inno Setup per-user installer with a WebView2 choice page, SHA-256 checksums), README, THIRD_PARTY_NOTICES, SECURITY. winget ID `ibinfelix.InTerm`. The uninstaller runs `intermctl agents remove` (DEV-011 addendum). | P1 | M | No | 1.1.0 | Done (Release) | — (Tooling), DEV-011 / Release 1.1.0 |
| BL-010 | Tooling | Code signing | Sign `InTerm.exe`, `intermctl.exe` and the installer (e.g. Azure Trusted Signing or an OV certificate) so SmartScreen stops warning and winget installs are trusted. | P3 | S | No | — | Proposed | — |
| BL-011 | Feature | "Process finished" sound | A second, optional tone when a pill **finishes** (success or failure), separate from the "needs you" tone. The developer noted the falling tones (Falling third, Doorbell, Descending trio) read as "finished" (FS7 listening rounds). Would need an FR-4/FR-6 revision. | P3 | S | No | 1.2.0? | Proposed | — |
| BL-012 | Bug | Refresh PATH for new commands | Tools installed while InTerm runs (e.g. `winget install GitHub.cli`) are "not recognized" in InTerm until it restarts, because every shell inherits InTerm's startup environment. Re-read the user and machine `Path` (and other changed variables) from the registry when spawning a pill or a new shell, as Windows Terminal does for new tabs. Found on release day (2026-12-07). | P2 | S | No | 1.1.x | Proposed | — |
| BL-013 | Change | Headless terminal screen per pill (libghostty-vt) | Agent TUIs redraw the screen in place, so regexes over the raw byte stream (FR-6 detection, port scan), `sanitizeMainPaneChunk` and line ring buffers (`GetLastOutput`, MCP `read_pill_output`) see fragments. Feed each pill's output into a headless `libghostty-vt` terminal (stable 1.0 C ABI, safe Rust crate) behind the `ScreenModel` seam, so detection matches what is on screen and agents read clean rendered text. Costs a Zig build dependency. Evaluated 2026-12-15 (design doc). | P2 | M | No | 2.1.0? | Proposed | — |
| BL-014 | Change | Native GPUI front end | Replace the Tauri webview shell and TS frontend with a native GPUI UI (an objective of the Rust move: no browser engine). It would use libghostty-vt (BL-013) as the emulation core plus a GPUI renderer, and keep the `interm-*` core crates unchanged. | P3 | L | No | — | Proposed | — |
| BL-015 | Change | Rust parity port (v2.0) | Rewrite InTerm in Rust as UI-independent crates + a thin Tauri 2 shell reusing the xterm.js frontend, for Windows 11, Linux and macOS (`portable-pty`). It is the foundation for cross-platform support, remote workspaces, pill overlays, Git UI and more agent CLIs. Parity only, no new features (D6–D8). | P1 | L | No | 2.0.0 | Specified (SRS v2.3 draft) | SRS v2.3 / S15–S19 |

<!-- Template row:
| BL-0XX | Bug | <title> | <what & why> | P2 | M | No | — | Proposed | — |
-->
