# Changelog

All notable changes to **InTerm** are documented in this file following [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and tagged against [`docs/SRS_Interm_v2.1.md`](./docs/SRS_Interm_v2.1.md).

## [Unreleased]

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
