# AGENTS.md — InTerm Development Guidelines
> For both Claude Code and Antigravity which are used together on this project

## 1. Source of Truth
The **latest SRS revision** in `docs/` (`docs/SRS_Interm_v2.x.md`, currently **`v2.2`**, approved 2026-12-03) is the authoritative specification for **InTerm**. **`v2.3`** (the v2.0 Rust parity port) is a **draft** pending developer approval. It becomes authoritative for the `Refactor/Rust` branch once approved (Sprint 15, deliverable 0). Older revisions are frozen history.
- **Read the latest SRS, `docs/SPRINTS.md`, `CHANGELOG.md`, `docs/DEVIATIONS.md`, and `docs/BACKLOG.md` first** at the start of every session to align on requirements, the active milestone, current progress, approved spec changes, and pending ideas.
- **Do not invent features** outside the current SRS revision, and do not silently drop or simplify any Functional Requirement (`FR-1` through the highest FR in the current revision).
- If a requirement is ambiguous, blocked by a Windows/Wails v3 constraint, or explicitly changed by the developer, pause to confirm the trade-off and **log the divergence in `docs/DEVIATIONS.md`** (`DEV-013+`).
- **New feature ideas are not deviations.** Add them to `docs/BACKLOG.md` as `BL-xxx` and follow the intake pipeline in §2.

---

## 2. Release Lifecycle (v1.x)

### Completed: v1.0.0 (tag `v1.0.0` → `79564d6`)
Milestones `M1`–`M5` (`Sprint 0`–`Sprint 8`) delivered `FR-1`–`FR-17` per SRS v2.1 Section 7. Fix stages `FS0`–`FS5` followed. The full sprint breakdown is frozen in `docs/archive/SPRINTS_v1.0.md`.

### Feature Intake Pipeline
`Idea → docs/BACKLOG.md (BL-xxx) → developer approves for a release → next SRS revision adds FR-18+ (with Revision History row) → milestone/sprints planned in docs/SPRINTS.md → implemented & gated → CHANGELOG.md`
- Never implement a `BL-xxx` item before it is specified in the current SRS revision, either as a new `FR-xx` or as a revised FR/section. **Exception:** `Tooling` items (developer workflow that doesn't ship in the app) need no SRS entry.
- New items that arrive between sprints are triaged at the next sprint boundary (see `docs/BACKLOG.md` → Batch Intake).
- Changes to existing behavior keep the existing FR ID (revise that FR in the new SRS revision and log it under `Changed`).

### Naming & Versioning (IDs are global and never restart)
| Kind | Next ID | Rule |
| :--- | :--- | :--- |
| Release | `1.1.1` / `2.0.0` | SemVer: new FRs → minor; fix stages only → patch; breaking `%APPDATA%/InTerm/*.json` or architecture change → major. Git tag `vX.Y.Z`. The Rust port is `2.0.0`. |
| SRS revision | `v2.4` | One revision per release that adds or changes FRs (`v2.3` = 2.0.0 draft). |
| Milestone | `M8` | One per minor or major release (`M6` = v1.1, `M7` = v2.0). Split as `M6A`/`M6B` if large. |
| Sprint | `Sprint 20` (`S20`) | 1–5 per milestone, each with an Exit Gate (`S15`–`S19` are planned for M7). |
| Fix stage | `FS8` | Bug/polish batches. Ship in a patch, or ride along in the next minor. |
| Requirement | `FR-23` | Added only via an SRS revision. |
| Deviation | `DEV-013` | Only for genuine divergences from the current SRS. |
| Backlog | `BL-021` | Unscheduled ideas (`docs/BACKLOG.md`). |

### Release Workflow
1. **Plan:** Choose `BL-xxx` items → write the SRS revision → add the milestone and sprints to `docs/SPRINTS.md` §3.
2. **Sprint loop:** Pre-flight read → implement → Exit Gate → `CHANGELOG.md` → `docs/SPRINTS.md` tracker → commit. Do not start the next sprint until the gate passes. The Hard DSA Rule still applies: new core state goes in `internal/dsa/`, built from scratch, with `FR-11` Inspector counters.
3. **Release Gate:** `go test -v -race -count=1 ./internal/...` passes, `npm run build` is clean, and the release `.exe` builds. Also do a **regression smoke pass of all FRs and active DEVs**, and confirm the previous release's `settings.json` / `history.json` / `workspaces.json` still load.
4. **Cut:** Rename `[Unreleased]` → `## [X.Y.Z] - YYYY-MM-DD`, sync the version (`frontend/package.json`), commit `chore(release): vX.Y.Z`, then `git tag -a vX.Y.Z` (only when the developer asks).
5. **Hotfix:** Branch `hotfix/X.Y.Z` from the release tag → `FSn` → `[X.Y.Z]` section → tag → merge back into `main`.

---

## 3. `CHANGELOG.md` Protocol
Maintain `CHANGELOG.md` in the repository root as the cross-session audit trail.

### Rules
- **Update `CHANGELOG.md` immediately** after completing any Functional Requirement, sprint, fix, or configuration change.
- **Tag order:** `[Milestone|FS][Sprint][FR/DEV/BL]`, e.g. `[M6][S9][FR-18]` or `[FS7][FR-3]`. Every entry carries at least one SRS ID.
- **Structure:** newest release first. Within a release, group by milestone or fix stage, then by `Added` / `Changed` / `Fixed` / `Deprecated` / `Removed`.
- `[Unreleased]` holds only **verified** work that isn't tagged yet. Never log unverified or planned work as completed.
- **Keep entries factual and concise.** Say what was built or fixed and which files were touched.

### Format (Keep a Changelog)
```markdown
## [Unreleased]

## [1.1.0] - 2027-01-15
### Milestone 6 — <Theme>
#### Added
- [M6][S9][FR-18] Implemented … in `internal/…`.
#### Changed
- [M6][S10][FR-8] Extended `CommandTrie` … (FR-8 revised in SRS v2.2).
#### Fixed
- [FS7][FR-3] …

## [1.0.0] - 2026-12-02
```

---

## 4. Current Project State, Build Workflow & Architectural Guardrails

### Current Status
- **v1.0.0 released** (tag `v1.0.0` → `79564d6`): Milestones `M1`–`M5` (`FR-1`–`FR-17`) and Fix Stages `FS0`–`FS5`.
- **v1.1.0 released 2026-12-07** (Milestone `M6`, SRS v2.2; tag `v1.1.0`; built with `scripts/release.ps1`: installer + portable zip; winget ID `ibinfelix.InTerm`). `Sprint 9`–`Sprint 13` are done. `Sprint 14` (M6C: UI design rework, `BL-003`, per `docs/DESIGN_SYSTEM.md`) is done. The release gate passed on 2026-12-07 (user tests in `docs/USER_TESTS_1.1.0.md`, fixes in `FS7`). Release packaging (`BL-009`) is done. Next: triage `BL-010`–`BL-012` for a 1.1.x patch or v1.2. `FS6` ships with 1.1.0. `96/96` Go `-race` tests pass across `internal/agentsetup`, `internal/control`, `internal/dsa`, `internal/manager`, `internal/pty`, `internal/workspace` and `cmd/intermctl`.
- **v2.0.0 planned (Milestone `M7`, SRS v2.3 draft, `BL-015`, branch `Refactor/Rust`):** a Rust parity port of `FR-1`–`FR-22` for Windows 11, Linux and macOS. It uses UI-independent crates in `crates/` plus a thin Tauri 2 shell that reuses the xterm.js frontend. Sprints `S15`–`S19` are in `docs/SPRINTS.md`; the design is in `docs/superpowers/specs/2026-12-15-rust-port-design.md`. The v1.1 frozen sprint plan is in `docs/archive/SPRINTS_v1.1.md`. Until the 2.0 cut, the Go tree is the behavioral reference and the Go guardrails below still apply to it. Rust guardrails replace them at the cut.
- Deviations `DEV-001`–`DEV-012` are in `docs/DEVIATIONS.md` (`DEV-012`: FR-6 attention bell, `attentionSound` setting, S14; `DEV-008`: OSC 7501 agent status + bundled Microsoft ConPTY in `internal/pty/conptydist/`, S10; `DEV-009`: double-click a pill to open it maximized, S11; `DEV-010`: FR-22 caller identity falls back to process ancestry because pwsh 7 starts native commands outside the pill's job, S12; `DEV-011`: InTerm offers to register its MCP server and Claude hook with installed agents, first-launch toast + Options button, S13). `DEV-002`/`003`/`004` are superseded by `FR-18`/`19`/`20` in SRS v2.2. `docs/` (SRS, sprint plan, backlog, deviations) is versioned in git.

### Build, Test & Hot-Reload Commands (Windows PowerShell 5.1)
If `go` is not on `PATH` in a fresh shell session:
```powershell
$env:PATH = "C:\Program Files\Go\bin;$env:USERPROFILE\go\bin;$env:PATH"
```

- **v2.0 Rust port (`Refactor/Rust`, M7):** never touches `build\bin\InTerm*.exe`; the app builds to `target\debug\interm.exe`.
  ```powershell
  cargo test --workspace; cargo clippy --workspace --all-targets -- -D warnings
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 rust-run    # tauri dev (Vite + live Rust rebuild)
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 rust-build  # npm run build + cargo build -p interm-app
  ```
  Linux/macOS: `scripts/dev.sh run` / `scripts/dev.sh build`. `INTERM_CONPTY=inbox` forces the Windows built-in ConPTY.
- **Build frontend (`frontend/dist`, embedded into Go via `//go:embed all:frontend/dist`):**
  ```powershell
  Push-Location frontend; npm run build; Pop-Location
  ```
- **Run full Go race test suite:**
  ```powershell
  go test -v -race -count=1 ./internal/... ./cmd/...
  ```
- **Compile standalone Windows binary (close any running `InTerm.exe` first):**
  ```powershell
  go build -ldflags="-s -w -H windowsgui" -o build\bin\InTerm.exe .
  go build -ldflags="-s -w" -o build\bin\intermctl.exe ./cmd/intermctl   # FR-22 CLI; ships next to InTerm.exe (console subsystem)
  ```
- **Dev loop (preferred for iteration, `BL-008`):** `scripts/dev.ps1` builds and relaunches a separate `build\bin\InTerm.dev.exe`. It never touches a running stable `InTerm.exe`. Use it after code changes, from VS Code (`InTerm: …` tasks in `.vscode/tasks.json`) or directly:
  ```powershell
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 run   # stop + build frontend + build Go + relaunch
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 build # stop + build only
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 hot   # Vite dev server + InTerm.dev.exe with live CSS/TS reload
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 launch # start the last build without rebuilding
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 stop
  ```
  `build`/`run`/`capture` also work from inside `InTerm.dev.exe` itself (e.g. its own Tasks popover). The script detects this and hands off to a detached WMI-created helper, because closing the dev window kills its own children (FR-9 job objects). The helper logs to `build\bin\dev-handoff.log`. `hot` must run from VS Code or the stable `InTerm.exe`. `capture` launches the dev build with `INTERM_CAPTURE_DIR=build\bin\captures` (raw pill output recorder, S10).
- **Release build (`BL-009`):** `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\release.ps1 -Version X.Y.Z` runs after the CHANGELOG cut. It stamps the version files, runs the checks, and produces `dist\` (installer, portable zip, `SHA256SUMS.txt`). It needs Inno Setup 6. Commit the stamped files in `chore(release): vX.Y.Z`. Never add AI attribution to commits.
- **Live CSS/UI hot-reload, manual alternative (no `wails3 dev` scaffold required):**
  - Terminal 1: `cd frontend; npm run dev` (`http://127.0.0.1:5173`)
  - Terminal 2: `$env:FRONTEND_DEVSERVER_URL = "http://127.0.0.1:5173"; .\build\bin\InTerm.exe`
  - Vite is pinned to `127.0.0.1` in `frontend/vite.config.ts`. Dev builds load `http://wails.localhost:5173`, which WebView2 resolves to IPv4 only.

### Non-Negotiable Architectural Guardrails (Lessons from `FS0`–`FS6` and `S9`)
1. **Windows 11 Translucency (`backdrop_windows.go`, `main.go`):** Wails v3 translucent windows use `WS_EX_NOREDIRECTIONBITMAP` (DirectComposition). Always keep `DwmExtendFrameIntoClientArea(-1)`, `DWMWA_SYSTEMBACKDROP_TYPE`, `DWMWA_USE_IMMERSIVE_DARK_MODE`, `DisableFramelessWindowDecorations: true`, `WS_SYSMENU` intact, and `uxtheme.dll!SetWindowThemeAttribute(WTA_NONCLIENT)`. **Never** strip `WS_SYSMENU` or switch back to `SetWindowCompositionAttribute`. Keep `background: "#00000000"` in both `xterm.js` themes (`frontend/src/terminalPool.ts`).
2. **ConPTY Auto-Stacking & Main Scrollback (`internal/pty/shell.go`, `internal/manager/manager.go`):** Keep `StartSentinel` (`\x1b]777;INTERM_START\x07`) so PowerShell cold-start latency never triggers the `1500ms` timer and pre-sentinel ConPTY screen wipes are discarded. Keep `sanitizeMainPaneChunk` for non-interactive main-pane output (preserving raw ANSI for stacked pills and interactive main pagers like `man`/`less`/`git log`).
3. **Test Store Isolation:** Any Go test creating a `Manager` and modifying settings, history, or bookmarks must point `mgr.wsStore` and `mgr.historyStore` to `t.TempDir()` so `%APPDATA%\InTerm\` is never mutated.
4. **In-Place DOM Patching:** Keep polling UIs (`frontend/src/statsModal.ts`, `frontend/src/topBar.ts`) patching existing DOM nodes in place with one-shot animation classes rather than replacing `innerHTML` on timer ticks.
5. **App Manifest DPI (`build/windows/InTerm.exe.manifest`, `rsrc_windows_amd64.syso`):** Keep `dpiAwareness` `permonitorv2,permonitor` (plus `dpiAware` `true/pm`) in the manifest. Once the exe carries a manifest, Wails skips its runtime DPI setup, and without these entries the window renders DPI-unaware and blurry. After editing the icon or manifest, regenerate the resource:
   `wails3 generate syso -arch amd64 -icon build\windows\icon.ico -manifest build\windows\InTerm.exe.manifest -out rsrc_windows_amd64.syso`

