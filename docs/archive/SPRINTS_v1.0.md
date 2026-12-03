# InTerm — Iterative Sprint Implementation Plan

> **Authoritative Spec:** [`docs/SRS_Interm_v2.1.md`](./SRS_Interm_v2.1.md)  
> **Deviation Log:** [`docs/DEVIATIONS.md`](./DEVIATIONS.md)  
> **Change Audit Trail:** [`CHANGELOG.md`](../CHANGELOG.md)  
> **Agent Guidelines:** [`AGENTS.md`](../AGENTS.md)

This document operationalizes the 5 sequential milestones defined in Section 7 of `SRS_Interm_v2.1.md` into **9 self-contained, gate-verified sprints (`Sprint 0` – `Sprint 8`)** designed for iterative developer and coding-agent execution. Every Functional Requirement (`FR-1` – `FR-17`), all six `/internal/dsa/` modules, and all Section 6 Non-Functional Requirements are mapped 1:1 with explicit entry criteria, file deliverables, technical checkpoints, and exit gates.

---

## 1. Project Baseline & Environment Audit

### 1.1 Repository Snapshot (Current Verified State)
- **Git Branch:** `main` (`79564d6` `"Version 1.0"` includes Milestones `M1`–`M5` and Fix Stages `FS0`–`FS5`; `FS6` + Light Mode translucency tuning is verified in the working tree; `docs/` is ignored by `.gitignore`).
- **Implemented Source Code:** Full pure-Go DSA core (`internal/dsa/`), ConPTY + Job Object tree killer (`internal/pty/`), Workspace/JSONC/Git/Store (`internal/workspace/`), Process Manager + Path Completion + Decision Scanner (`internal/manager/`), Wails v3 frameless translucent Windows shell (`main.go`, `backdrop_windows.go`), and Vite/TypeScript/`xterm.js` Liquid Glass UI (`frontend/`).
- **Verification Baseline:** `38/38` Go `-race` tests PASS across `internal/dsa`, `internal/manager`, `internal/pty`, and `internal/workspace`; Vite/TypeScript production build clean; standalone `build/bin/InTerm.exe` (`13.35 MB`) compiled.

### 1.2 Local Windows Toolchain Readiness
Verified on **Windows 11 (`10.0.26200.0`)**:

| Component | Status | Observed State | Blocks |
| :--- | :--- | :--- | :--- |
| PowerShell 7+ (`pwsh`) | **Ready** | Installed on `PATH` (primary shell for `FR-1`) | — |
| Node.js / npm | **Ready** | `node v22.20.0`, `npm 10.9.3` (Vite + TypeScript + `xterm.js`) | — |
| Go Toolchain (`go`) | **Ready** | `go1.27.4 windows/amd64` (CGO enabled via MSYS2 `gcc`) | — |
| Wails v3 CLI (`wails3`) | **Ready** | `v3.1.0` (`wails3 doctor` passed) | — |
| WebView2 Runtime | **Ready** | `158.0.4370.45` (verified via `wails3 doctor`) | — |

---

## 2. Iterative Implementation Workflow

Every sprint follows the same closed-loop cycle. Do **not** start the next sprint until the current sprint's **Exit Gate** passes.

```mermaid
flowchart LR
    A["1. Pre-flight Read (SRS, SPRINTS, CHANGELOG, DEVIATIONS)"] --> B["2. Implement Sprint Slice (SRS paths & DSA rules)"]
    B --> C["3. Run Automated Tests & Manual QA Gate"]
    C --> D{"Exit Gate Passed?"}
    D -- "No" --> B
    D -- "Yes" --> E["4. Update CHANGELOG.md (and DEVIATIONS.md if needed)"]
    E --> F["5. Mark Sprint Done in SPRINTS.md & Commit"]
```

### Universal Definition of Done (Every Sprint)
1. **Spec Fidelity:** Zero invented features outside `SRS_Interm_v2.1.md`; zero silent drops or simplifications of `FR-1`–`FR-17`.
2. **Hard DSA Rule:** All core state structures live under `internal/dsa/` as clean, from-scratch Go implementations with live operation counters (no third-party DSA wrappers or ad-hoc slice replacements).
3. **Deviation Discipline:** Any Windows/ConPTY/Wails v3 constraint or approved spec trade-off is confirmed first and recorded as `DEV-XXX` in `docs/DEVIATIONS.md`.
4. **Verification Before Claim:** All automated tests and manual QA checks in the sprint's Exit Gate pass locally.
5. **Audit Trail:** `CHANGELOG.md` updated immediately with canonical SRS tags (`[FR-X]`, `[M1]`–`[M5]`), and the Sprint Progress Tracker in Section 6 of this file is updated.

---

## 3. Roadmap & Full SRS Traceability Matrix

### 3.1 Sprint Dependency Roadmap

```mermaid
flowchart TD
    S0["Sprint 0: Toolchain & Repo Bootstrap"] --> S1["Sprint 1 (M1A): ProcessStack, AttentionQueue, RingBuffer, CollisionGuard"]
    S1 --> S2["Sprint 2 (M1B): CommandTrie (Prefix+Fuzzy), TaskDAG & M1 Gate"]
    S2 --> S3["Sprint 3 (M2): Wails v3 Shell, ConPTY, xterm.js & Blended Dock"]
    S3 --> S4["Sprint 4 (M3A): Auto-Stack Engine, TerminalPool & Top Bar"]
    S4 --> S5["Sprint 5 (M3B): Slide-Down Drawer, Quick Controls, Exit Modes & Safe Exit"]
    S5 --> S6["Sprint 6 (M4A): Attention Scanner, Collision Toast & Fuzzy Autocomplete"]
    S6 --> S7["Sprint 7 (M4B): Live DSA Inspector & Keyboard/FPS Audit"]
    S7 --> S8["Sprint 8 (M5): Workspace Detector, TaskDAG Runner, Git Badge, Bookmarks & Options"]
```

### 3.2 Functional Requirements (`FR-1` – `FR-17`) Traceability

| SRS ID | Requirement | Milestone | Sprint | Primary Modules / Files |
| :--- | :--- | :---: | :---: | :--- |
| **FR-1** | Default Shell Resolution (`pwsh.exe` → `powershell.exe`) | M2 | S3 | `internal/pty/` |
| **FR-2** | Blended Pinned Command Dock (line edit, history, ghost-text/fuzzy UI, `Enter` vs `Ctrl+Enter`) | M2 / M4 | S3, S6 | `frontend/src/commandDock.ts`, `frontend/styles/glass.css` |
| **FR-3** | Auto-Detaching Process Stack (`1500ms`, Instant-Stack Keywords `0ms`, `Ctrl+Enter`) & Persistent `xterm.js` | M1 / M3 | S1, S4 | `internal/dsa/process_stack.go`, `internal/manager/`, `frontend/src/terminalPool.ts`, `frontend/src/topBar.ts` |
| **FR-4** | Exited & Crashed Process Pill Behavior (Persistent vs. Auto-Dismiss Clean Exits 3s) | M3 | S5 | `internal/manager/`, `frontend/src/topBar.ts` |
| **FR-5** | Process Pill Quick-Controls (Focus `Alt+1..9`, Restart `Alt+R`, Kill/Dismiss `Alt+K`/`×`) | M3 | S5 | `frontend/src/topBar.ts`, `frontend/src/drawer.ts`, `internal/manager/` |
| **FR-6** | Interactive AI Agent & Decision Detection (`RingBuffer` scan → `AttentionQueue` → pulse + `Alt+D`) | M1 / M4 | S1, S6 | `internal/dsa/attention_queue.go`, `internal/dsa/ring_buffer.go`, `internal/manager/`, `frontend/src/topBar.ts` |
| **FR-7** | Collision Guardrails (`(working_dir, command_signature)` + ports + frosted toast) | M1 / M4 | S1, S6 | `internal/dsa/collision_guard.go`, `internal/manager/`, `frontend/src/commandDock.ts` |
| **FR-8** | Unified History & Fuzzy Autocomplete (`CommandTrie`, `%APPDATA%/InTerm/history.json`, two-stage match) | M1 / M4 | S2, S6 | `internal/dsa/command_trie.go`, `internal/manager/`, `frontend/src/commandDock.ts` |
| **FR-9** | Clean Process-Tree Termination (Windows Job Objects / `taskkill /PID /T /F`) | M3 | S5 | `internal/pty/` |
| **FR-10** | Safe Exit Confirmation Modal (`[Kill All & Exit]` vs `[Cancel]`) | M3 | S5 | `main.go`, `internal/manager/`, `frontend/src/` |
| **FR-11** | Live DSA Inspector (`Ctrl+Shift+I` / `:stats` read-only modal for all 6 DSA modules) | M1 / M4 | S1, S2, S7 | `internal/dsa/*`, `internal/manager/`, `frontend/src/statsModal.ts` |
| **FR-12** | Automatic Workspace Detection (upward marker walk + in-memory cache) | M5 | S8 | `internal/workspace/` |
| **FR-13** | VS Code Task Runner by Name (JSONC + `${workspaceFolder}` + `TaskDAG` + `isBackground` + Trie indexing) | M1 / M5 | S2, S8 | `internal/dsa/task_dag.go`, `internal/workspace/`, `internal/manager/` |
| **FR-14** | Live Git Status Indicator (`git status --porcelain=v2 --branch` async badge) | M5 | S8 | `internal/workspace/`, `frontend/src/workspaceBar.ts` |
| **FR-15** | Contextual Workspace Quick-Actions (`code .`, `explorer .`, default task chips) | M5 | S8 | `frontend/src/workspaceBar.ts`, `internal/workspace/` |
| **FR-16** | Saved Workspace Bookmarks & Switching (`workspaces.json`, workspace pill tags, opt-in New Window) | M5 | S8 | `internal/workspace/`, `frontend/src/optionsMenu.ts`, `frontend/src/topBar.ts` |
| **FR-17** | Essential Options Menu (`Ctrl+Shift+W`, `settings.json`: workspaces, exit mode, timeout, keywords, backdrop) | M5 | S8 | `internal/workspace/`, `frontend/src/optionsMenu.ts`, `main.go` |

### 3.3 Non-Functional Requirements & Keyboard Shortcuts Matrix

| NFR / Shortcut | Specification | Target Sprint |
| :--- | :--- | :---: |
| **Batched PTY Streaming** | 16ms ticker or 4KB chunk threshold on Go backend before Wails event emit (60 FPS) | S3 (verified in S7) |
| **Bounded Memory** | Fixed-capacity `RingBuffer` per process (default 2,000 lines); zero unbounded log growth | S1, S4 (verified in S7) |
| **Local & Deterministic** | Zero cloud dependencies; persistence strictly under `%APPDATA%/InTerm/` | S6, S8 |
| `Ctrl+1..9` *(alias `Alt+1..9`)* | Focus / toggle stacked process by position in Top Bar (`DEV-001`) | S5, FS0, FS1 |
| `Ctrl+Shift+D` *(alias `Alt+D`)* | Slide down highest-priority process from `AttentionQueue` (`DEV-001`) | S6, FS0 |
| `Ctrl+Tab` | Cycle through stacked processes | S5 (audited S7) |
| `Ctrl+Shift+R` *(alias `Alt+R`)* | Restart currently focused stacked process (`DEV-001`) | S5, FS0 |
| `Ctrl+W` / `Ctrl+Shift+X` *(alias `Alt+K`)* | Kill/dismiss currently focused stacked process (`DEV-001`) | S5, FS0 |
| `Esc` / `Shift+Esc` | Plain `Esc` closes modals/popovers or passes through to focused pill TUIs; `Shift+Esc` hides drawer from anywhere (`DEV-005`) | S5, FS5 |
| `Shift+PageUp` / `Shift+PageDown` | Scroll main terminal history from anywhere (`DEV-007`) | FS6 |
| `Ctrl+Enter` | Launch command directly into Top Process Stack Bar | S4 (audited S7) |
| `Ctrl+N` / `Ctrl+P` | Cycle through fuzzy, path, or `@` tag suggestions | S6, FS1 |
| `Ctrl+,` *(alias `Ctrl+Shift+W`)* | Toggle Options & Settings Menu (`DEV-001`, `DEV-006`) | S8, FS0, FS2 |
| `Ctrl+Shift+I` | Toggle Live DSA Inspector modal (`:stats` alias; also inside Menu per `DEV-006`) | S7, FS2 |

---

## 4. Detailed Sprint Breakdown

---

### Sprint 0 — Toolchain Setup, Repository Hygiene & Bootstrap

- **Milestone:** Pre-M1 Foundation
- **Goal:** Unblock Go and Wails v3 compilation on Windows 11, initialize the Go module and repo hygiene files, and establish a clean initial Git commit.
- **Prerequisites:** None.

#### Ordered Deliverables
1. Install Go (1.23+ recommended) and verify `go version` on `PATH`.
2. Install Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`) and verify `wails3 doctor` confirms WebView2 Runtime + Go + Node/npm readiness.
3. Initialize Go module (`go.mod`, e.g., `module interm`) and directory skeleton matching SRS Section 7 (`internal/dsa`, `internal/pty`, `internal/workspace`, `internal/manager`, `frontend/src`, `frontend/styles`).
4. Add `.gitignore` covering Go binaries (`*.exe`), Wails build artifacts (`build/bin/`), `frontend/node_modules/`, `frontend/dist/`, and local OS/editor temp files.
5. Verify `CHANGELOG.md` exists at repo root and make the baseline Git commit (`docs/SRS_Interm_v2.1.md`, `docs/DEVIATIONS.md`, `docs/SPRINTS.md`, `AGENTS.md`, `CHANGELOG.md`, `.gitignore`, `go.mod`).

#### Exit Gate
- `go version`, `node -v`, `npm -v`, `pwsh --version`, and `wails3 doctor` all succeed cleanly.
- `git status` shows a clean working tree on `master` after baseline commit.

---

### Sprint 1 — Milestone 1A: Core Runtime Data Structures (`/internal/dsa/`)

- **Milestone:** Milestone 1 (Part 1 of 2)
- **SRS Coverage:** Core DSA (`process_stack.go`, `attention_queue.go`, `ring_buffer.go`, `collision_guard.go`) + Instrumentation foundation for `FR-3`, `FR-6`, `FR-7`, `FR-11`, Bounded Memory NFR.
- **Prerequisites:** Sprint 0 passed.

#### Ordered Deliverables
1. **`internal/dsa/process_stack.go` + `process_stack_test.go`**
   - Doubly Linked List + Hash Map (`ID -> *Node`) with $O(1)$ insert, delete, lookup by ID/PID, promotion/move-to-front, and ordered traversal (`List()`).
   - Live counters: active node count, total inserts, deletes, lookups, promotions, and traversal order snapshot.
2. **`internal/dsa/attention_queue.go` + `attention_queue_test.go`**
   - Binary Min-Heap with index map (for $O(\log n)$ priority updates/removals by process ID) ranking urgencies: `1: CONFLICT`, `2: AWAITING_DECISION`, `3: ERROR`, `4: RUNNING`.
   - `Push`, `Pop`, `Peek` ($O(1)$), `UpdatePriority`, `Remove`, and `TopN(3)` read-only snapshot.
   - Live counters: heap size, total pushes, pops, heapify/sift operations, top-3 priority items.
3. **`internal/dsa/ring_buffer.go` + `ring_buffer_test.go`**
   - Fixed-capacity Circular Ring Buffer (default `2000` lines) with $O(1)$ `Append` and `Read` / `Tail(n)` without unbounded slice reallocation.
   - Live counters: capacity, current len, fill percentage, total appended lines, total evicted lines.
4. **`internal/dsa/collision_guard.go` + `collision_guard_test.go`**
   - Hash Map / Set tracking active `(working_dir, command_signature)` composite keys and active listening ports with $O(1)$ `Check`, `Register`, and `Unregister`.
   - Live counters: active tracked keys, active tracked ports, total checks, prevented collisions count.

#### Technical Notes
- Ensure all 4 structures are thread-safe (or explicitly document concurrency ownership via mutexes inside each struct / manager) because ConPTY reader goroutines, timers, and Wails IPC handlers will access them concurrently in M3/M4.
- Include deterministic unit tests covering empty state, boundary/wrap-around behavior (e.g., 2,001st line eviction in `RingBuffer`), duplicate registration/cleanup in `CollisionGuard`, and priority tie-breaking/updates in `AttentionQueue`.

#### Exit Gate
- `go test -v -race ./internal/dsa/...` passes 100% for all 4 modules.
- Update `CHANGELOG.md` tagged with `[M1]`, `[FR-3]`, `[FR-6]`, `[FR-7]`, `[FR-11]`.

---

### Sprint 2 — Milestone 1B: Search & Graph Data Structures + M1 Gate

- **Milestone:** Milestone 1 (Part 2 of 2 — **Hard Gate before M2**)
- **SRS Coverage:** Core DSA (`command_trie.go`, `task_dag.go`) + complete instrumentation contract for `FR-8`, `FR-11`, `FR-13`.
- **Prerequisites:** Sprint 1 passed.

#### Ordered Deliverables
1. **`internal/dsa/command_trie.go` + `command_trie_test.go`**
   - Prefix Tree (Trie) storing commands with usage frequency and metadata (e.g., source: history vs. VS Code task).
   - **Stage 1 — Exact Prefix Match ($O(L)$):** Returns top prefix matches ranked by frequency/recency for inline ghost-text.
   - **Stage 2 — Fuzzy Match Fallback ($O(N \cdot L)$):** Combines **subsequence scoring** (e.g., `dnt wtch` → `dotnet watch`) and **bounded edit-distance** typo tolerance (e.g., `gti st` → `git status`), returning matched character indices for UI highlighting and ranking by `(match_score, usage_frequency)`.
   - Dynamic upsert/remove support so workspace VS Code tasks (`task <label>`) can be indexed and refreshed on workspace switches without polluting persistent history.
   - Live counters: node count, stored entries, last query mode (`prefix` vs. `fuzzy`), last lookup step count, total fuzzy fallback hits.
2. **`internal/dsa/task_dag.go` + `task_dag_test.go`**
   - Directed Acyclic Graph (Adjacency List) representing `.vscode/tasks.json` `dependsOn` relationships ($O(V + E)$).
   - Topological sort (Kahn's algorithm or DFS) returning execution order (and level/stage grouping to support `dependsOrder: "parallel"` vs. `"sequence"` in `FR-13`).
   - Explicit circular dependency detection returning the offending cycle path/error before execution.
   - Live counters: loaded task count (`V`), edge count (`E`), last topological sort order, cycle-check status (`OK` / `CYCLE_DETECTED`).
3. **Shared DSA Metrics Snapshot Types (`internal/dsa/stats.go` or per-module `Stats()` methods)**
   - JSON-serializable read-only stats structs matching every field required by `FR-11` so M4's DSA Inspector consumes them directly with zero translation hacks.

#### Technical Notes
- Write targeted tests for fuzzy edge cases: exact prefix takes precedence over fuzzy; `dnt wtch` matches `dotnet watch`; `gti st` matches `git status`; matched character indices are accurate and strictly increasing.
- Write `TaskDAG` tests for linear chains, diamond dependencies, disconnected subgraphs, self-loops (`A -> A`), and multi-node cycles (`A -> B -> C -> A`).

#### Exit Gate (**Milestone 1 Gate**)
- `go test -v -race -cover ./internal/dsa/...` passes 100% across all 6 modules with high branch coverage.
- All 6 modules verified to contain zero third-party DSA dependencies and expose all `FR-11` counters.
- Update `CHANGELOG.md` tagged with `[M1]`, `[FR-8]`, `[FR-11]`, `[FR-13]`.

---

### Sprint 3 — Milestone 2: Wails v3 Shell, ConPTY & Blended Pinned Command Dock

- **Milestone:** Milestone 2
- **SRS Coverage:** `FR-1`, `FR-2` (core input, line editing, history nav, `Enter` foreground dispatch), Section 2 (Wails v3 translucent frameless window), Section 3.1/3.2 (Liquid Glass tokens + Blended Pinned Command Dock), Section 6 NFR (16ms / 4KB batched PTY streaming).
- **Prerequisites:** **Milestone 1 Gate passed** (Sprint 2).

#### Ordered Deliverables
1. **Wails v3 Windows Bootstrap (`main.go` + `frontend/` Vite/TS scaffold)**
   - Configure Wails v3 application with `BackgroundType: application.BackgroundTypeTranslucent` (supporting `Acrylic`, `Mica`, and `Solid Dark`), `Frameless: true`, and custom top-bar drag region (`--wails-draggable: drag` / `app-region: drag`) plus minimal window controls (minimize/maximize/close).
   - Early verification of Wails v3 Windows backdrop switching and `WindowClosing` event hook (informs Sprint 5 & Sprint 8).
2. **Windows ConPTY & Batched Emitter (`internal/pty/`)**
   - Shell resolver (`FR-1`): probe `exec.LookPath("pwsh.exe")`, fall back cleanly to `powershell.exe`.
   - ConPTY session wrapper (e.g., `github.com/UserExistsError/conpty`) with spawn, write, resize (`cols`, `rows`), and clean shutdown.
   - **Batched PTY Streamer (NFR):** Accumulate `stdout`/`stderr` bytes and flush to the frontend via Wails events every **16ms** or immediately upon hitting **4KB**, preventing IPC flood during heavy output.
   - **Shell Integration Spike (Critical for S4/S8):** Inject lightweight PowerShell prompt hooks emitting OSC 133 (command start/end + exit code) and OSC 9;9 (current working directory) markers—or parse equivalent shell framing—so `manager` accurately detects foreground command completion, exit codes, and `cwd` changes.
3. **Transparent `xterm.js` Viewport & Design Tokens (`frontend/styles/glass.css`, `frontend/src/main.ts`)**
   - Define CSS custom properties for SRS Section 3.1 Liquid Glass tokens (`rgba(20, 22, 28, 0.55)`, `blur(20px) saturate(180%)`, specular border `rgba(255, 255, 255, 0.14)`, inner top highlight `inset 0 1px 0 rgba(255, 255, 255, 0.18)`, motion curve `cubic-bezier(0.22, 1, 0.36, 1)`).
   - Mount `@xterm/xterm` + `@xterm/addon-fit` with `allowTransparency: true` and transparent theme background; wire resize observer to ConPTY `Resize()`.
4. **Blended Pinned Command Dock (`frontend/src/commandDock.ts`)**
   - Flush bottom dock (strictly **not** a floating frosted-glass pill) with hairline top divider (`1px solid rgba(255, 255, 255, 0.08)`), tint shift (`rgba(255, 255, 255, 0.03)`), and highlighted prompt chevron (`❯`) with subtle focus accent (`FR-2`).
   - Full line editing, `Up`/`Down` history traversal, and `Enter` submission to the active ConPTY session.

#### Technical Notes
- If Wails v3 Windows translucency or PowerShell OSC prompt injection reveals an OS/framework constraint, document the trade-off and log `DEV-XXX` in `docs/DEVIATIONS.md` before working around it.

#### Exit Gate (**Milestone 2 Gate**)
- `wails3 dev` (or `wails3 build` + run `.exe`) launches a frameless, translucent Windows window with working drag region.
- `pwsh.exe` (or `powershell.exe` when `pwsh` is shadowed) spawns inside ConPTY and renders ANSI color output at 60 FPS inside transparent `xterm.js`.
- Typing commands in the Blended Pinned Command Dock executes them in PowerShell, displays output smoothly, and supports `Up`/`Down` history navigation.
- Update `CHANGELOG.md` tagged with `[M2]`, `[FR-1]`, `[FR-2]`.

---

### Sprint 4 — Milestone 3A: Auto-Stacking Engine, Persistent Terminal Pool & Top Bar

- **Milestone:** Milestone 3 (Part 1 of 2)
- **SRS Coverage:** `FR-3` (3 stacking triggers: `1500ms` timer, Instant-Stack Keywords `0ms`, `Ctrl+Enter`; dedicated ConPTY + persistent `xterm.js`), `ProcessStack` + `RingBuffer` backend integration.
- **Prerequisites:** Sprint 3 passed.

#### Ordered Deliverables
1. **Process Manager Orchestration (`internal/manager/`)**
   - Wire `dsa.ProcessStack` and per-process `dsa.RingBuffer` (2,000-line cap) into a central `Manager` service bound to Wails v3.
   - Implement the **three auto-stacking triggers** (`FR-3`):
     1. **Grace Period Timer:** Configurable timeout (default `1500ms`) promotes a still-running foreground command into a background stacked process and immediately frees the main prompt.
     2. **Instant-Stack Keywords (`0ms`):** Prefix match against configurable list (default: `claude`, `npm run dev`, `pnpm dev`, `dotnet watch`, `vite`, `uvicorn`) immediately spawns a dedicated stacked ConPTY and keeps the main prompt free.
     3. **Manual Backgrounding (`Ctrl+Enter`):** Launches command directly into the Top Process Stack Bar.
   - Track per-process metadata: `ID`, `PID`, `Command`, `Cwd`, `WorkspaceTag`, `Status` (`RUNNING` / `EXITED` / `CRASHED`), `ExitCode`, `StartedAt`, `EndedAt`, `Port`.
   - Stream each stacked process's batched output to both its `RingBuffer` and the frontend keyed by `processID`.
2. **Persistent `xterm.js` Instance Pool (`frontend/src/terminalPool.ts`)**
   - Maintain a `Map<string, TerminalEntry>` holding dedicated `xterm.js` + `FitAddon` instances per stacked process so scrollback, ANSI state, and TUI frames persist across drawer open/close cycles.
   - Provide clean `mount(processID, containerEl)` and `unmount(processID)` helpers using DOM re-parenting + `fitAddon.fit()` + backend ConPTY resize sync.
   - Dispose instances cleanly only when a process pill is permanently dismissed.
3. **Top Process Stack Bar (`frontend/src/topBar.ts`, `frontend/styles/glass.css`)**
   - Horizontal glass pill bar in the frameless top chrome (preserving drag region on empty space).
   - Each pill renders: status indicator dot, workspace tag (shown when >1 workspace is active), command/label, detected port badge (slot ready for S6), and live elapsed runtime ticker.
   - Smooth 60 FPS insertion/removal transitions using `cubic-bezier(0.22, 1, 0.36, 1)`.

#### Technical Notes
- Decide cleanly how foreground-to-stacked promotion works when the `1500ms` timer expires: either every foreground command runs inside a lightweight per-command ConPTY (making promotion zero-copy/seamless while preserving interactive stdin/TUI state!) and only shell built-ins like `cd`/`Set-Location` mutate the persistent session `cwd`, OR promote via dedicated ConPTY handoff. **Recommended:** verify during S3/S4 whether persistent main shell + per-command ConPTY for external/long-running commands gives the cleanest UX without losing mid-flight stdout when `1500ms` fires.

#### Exit Gate
- Running a short command (e.g., `dir`, `echo hi`) stays inline in the main viewport without creating a pill.
- Running `Start-Sleep 5` promotes automatically to a Top Bar pill after `1500ms` and frees the prompt.
- Running an instant-stack keyword (e.g., `vite` or `npm run dev`) or submitting any command with `Ctrl+Enter` immediately creates a Top Bar pill at `0ms`.
- Backend unit tests for `internal/manager/` verify stacking triggers, `ProcessStack` state, and `RingBuffer` line capping.
- Update `CHANGELOG.md` tagged with `[M3]`, `[FR-3]`.

---

### Sprint 5 — Milestone 3B: Slide-Down Glass Drawer, Quick Controls, Exit Modes & Safe Exit

- **Milestone:** Milestone 3 (Part 2 of 2)
- **SRS Coverage:** `FR-4`, `FR-5`, `FR-9`, `FR-10`, Keyboard shortcuts (`Alt+1..9`, `Ctrl+Tab`, `Alt+R`, `Alt+K`, `Esc`).
- **Prerequisites:** Sprint 4 passed.

#### Ordered Deliverables
1. **Slide-Down Glass Overlay Drawer (`frontend/src/drawer.ts`)**
   - Slides smoothly over the upper 70% of the viewport (`cubic-bezier(0.22, 1, 0.36, 1)`) using Liquid Glass tokens.
   - Re-parents the selected process's persistent `xterm.js` instance from `terminalPool.ts` for full interactive keyboard I/O (including AI agent TUIs and interactive prompts).
   - Dismisses on `Esc` without killing or resetting the process, returning focus immediately to the Blended Pinned Command Dock.
   - Shortcuts: `Alt+1..9` focuses pill by bar position; `Ctrl+Tab` cycles through stacked processes.
2. **Process Pill Quick-Controls & Exited Pill Modes (`frontend/src/topBar.ts`, `frontend/src/drawer.ts`, `internal/manager/`)**
   - Expose minimal, focused controls in pill hover/context menu and drawer header (`FR-5`):
     - **Focus Drawer** (`Alt+1..9` or click)
     - **Restart Process** (`Alt+R`) — terminates existing process tree and re-runs same command in original `cwd`
     - **Kill / Dismiss** (`Alt+K` or `×`) — terminates running process tree, or removes pill + disposes terminal if already exited
   - Implement both configurable exit pill modes (`FR-4`):
     - **Persistent Mode (Default):** Exit `0` pills turn muted; non-zero exit pills turn red; both stay inspectable until dismissed.
     - **Auto-Dismiss Clean Exits Mode:** Exit `0` pills fade out after 3 seconds; non-zero exit pills stay pinned in red.
3. **Clean Windows Process-Tree Termination (`internal/pty/killer_windows.go`)**
   - Implement `FR-9` using **Windows Job Objects** (`CreateJobObject` + `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` assigned to spawned ConPTY processes) paired with `taskkill /PID <pid> /T /F` fallback so child `node`, `dotnet`, or `python` processes never survive a kill or app exit.
4. **Safe Exit Confirmation Modal (`main.go`, `frontend/src/`)**
   - Intercept Wails v3 window close (`FR-10`): if `ProcessStack` has $\ge 1$ `RUNNING` processes, cancel close and display frosted-glass confirmation modal with **`[Kill All & Exit]`** vs. **`[Cancel]`**.
   - Confirming `[Kill All & Exit]` terminates every active Windows process tree cleanly before quitting.

#### Exit Gate (**Milestone 3 Gate**)
- Open drawer with `Alt+1`, send interactive keystrokes to a running process, close with `Esc`, reopen — scrollback is 100% preserved.
- `Alt+R` cleanly restarts a stacked server without leaving orphaned child processes in Windows Task Manager (`Get-Process`).
- `Alt+K` kills a running multi-child process tree (verify parent + child both terminate) and dismisses exited pills.
- Both Persistent and Auto-Dismiss Clean Exits (3s fade) modes behave per `FR-4`.
- Closing the window while a process is running triggers the Safe Exit Confirmation Modal; `[Cancel]` keeps running, `[Kill All & Exit]` kills all trees and exits cleanly.
- Update `CHANGELOG.md` tagged with `[M3]`, `[FR-4]`, `[FR-5]`, `[FR-9]`, `[FR-10]`.

---

### Sprint 6 — Milestone 4A: AI Decision Scanner, Collision Guardrails & Fuzzy Autocomplete

- **Milestone:** Milestone 4 (Part 1 of 2)
- **SRS Coverage:** `FR-6`, `FR-7`, `FR-8`, `FR-2` (ghost-text + fuzzy popover completion), shortcuts (`Alt+D`, `Ctrl+N`/`Ctrl+P`, `Tab`/`Right Arrow`).
- **Prerequisites:** **Milestone 3 Gate passed** (Sprint 5).

#### Ordered Deliverables
1. **Interactive AI Agent Decision & Port Scanner (`internal/manager/scanner.go`)**
   - Continuously scan each active process's `RingBuffer` tail (ANSI-stripped view) for:
     - **Decision patterns:** `[y/N]`, `(yes/no)`, `Approve`, `Allow`, `Press Enter`, plus idle-after-question heuristic (e.g., line ending in `?` followed by output idle interval).
     - **Listening port patterns:** `localhost:XXXX`, `127.0.0.1:XXXX`, `Listening on :XXXX`, `http://...:XXXX`.
     - **Error patterns:** Fatal/unhandled error cues or non-zero crash transitions.
   - Update process urgency in `dsa.AttentionQueue` (`CONFLICT` > `AWAITING_DECISION` > `ERROR` > `RUNNING`), register detected listening ports in `dsa.CollisionGuard`, and emit state deltas to frontend.
   - Frontend pill visuals (`topBar.ts`): display detected port badge and pulse **amber** for `AWAITING_DECISION` or **red** for `ERROR`/`CONFLICT`.
   - Wire **`Alt+D`**: peek highest-priority process from `AttentionQueue` and immediately slide down its Glass Overlay Drawer for live PTY response (`FR-6`).
2. **Collision Guardrails & Conflict Toast (`internal/manager/`, `frontend/src/`)**
   - Before spawning any command, query `dsa.CollisionGuard` for matching active `(working_dir, command_signature)` or conflicting listening ports (`FR-7`).
   - On conflict, surface a frosted-glass decision toast offering:
     - **`[Focus Existing]`** — slides down the conflicting process's drawer
     - **`[Restart Existing]`** — kills and restarts the existing process tree
     - **`[Run Anyway]`** — bypasses guard and launches new process
3. **Unified History & Two-Stage Fuzzy Autocomplete (`internal/manager/history.go`, `frontend/src/commandDock.ts`)**
   - Persist executed commands to `%APPDATA%/InTerm/history.json` and load into `dsa.CommandTrie` on startup (`FR-8`).
   - Query `CommandTrie` on dock input:
     - **Stage 1 (Exact Prefix):** Display top exact prefix match as inline ghost-text in `commandDock.ts` (`Tab` or `Right Arrow` to accept).
     - **Stage 2 (Fuzzy Fallback):** Display compact upward-expanding frosted popover (up to **5 ranked matches**), highlighting matched characters and navigable via `Ctrl+N`/`Ctrl+P` or arrow keys.

#### Exit Gate
- Simulated AI prompt printing `Allow file edit? [y/N]` triggers amber pill pulse, rises to top of `AttentionQueue`, and opens directly on `Alt+D`.
- Starting a process printing `Listening on :3000` displays `:3000` on its pill and registers port `3000` in `CollisionGuard`.
- Re-running the same dev server in the same directory triggers the 3-action frosted collision toast; all 3 actions work as specified.
- Typing `git st` shows inline ghost-text (`Tab` accepts); typing `dnt wtch` or `gti st` opens the 5-item upward fuzzy popover with highlighted matches; history persists across app restarts in `%APPDATA%/InTerm/history.json`.
- Update `CHANGELOG.md` tagged with `[M4]`, `[FR-6]`, `[FR-7]`, `[FR-8]`, `[FR-2]`.

---

### Sprint 7 — Milestone 4B: Live DSA Inspector & Keyboard/Performance Audit

- **Milestone:** Milestone 4 (Part 2 of 2 — **Hard Gate before M5**)
- **SRS Coverage:** `FR-11` (Read-only Live DSA Inspector), Section 6 NFR verification (all keyboard shortcuts, batched streaming 60 FPS, bounded memory).
- **Prerequisites:** Sprint 6 passed.

#### Ordered Deliverables
1. **Backend DSA Telemetry Binding (`internal/manager/stats.go`)**
   - Expose read-only `GetDSAStats()` Wails binding aggregating live snapshots from all six `/internal/dsa/` modules:
     - `ProcessStack`: active node count & traversal order.
     - `AttentionQueue`: top-3 priority items & total heapify operations.
     - `CommandTrie`: node count, stored entries, last query mode (`prefix` vs. `fuzzy`), last lookup step count, total fuzzy fallback hits.
     - `RingBuffer`: fill percentage per active process & total evicted lines.
     - `CollisionGuard`: active tracked keys/ports & prevented collisions.
     - `TaskDAG`: loaded workspace tasks, edge count, last topological sort order, cycle-check status (shows empty/ready state prior to M5, then live workspace data in S8).
2. **Live DSA Inspector Modal (`frontend/src/statsModal.ts`)**
   - Toggle via `Ctrl+Shift+I` or typing `:stats` in the Command Dock; dismiss via `Esc`.
   - Frosted-glass read-only diagnostic dashboard refreshing live while open without interfering with running PTYs.
3. **NFR & Keyboard Shortcut Regression Audit**
   - Verify high-throughput output stress test (e.g., dumping 10,000 lines rapidly) maintains smooth 60 FPS UI and `RingBuffer` caps memory strictly at 2,000 lines with incrementing eviction counter.
   - Verify all currently active shortcuts (`Alt+1..9`, `Alt+D`, `Ctrl+Tab`, `Alt+R`, `Alt+K`, `Esc`, `Ctrl+Enter`, `Ctrl+N`/`Ctrl+P`, `Ctrl+Shift+I`) have zero keybinding conflicts with `xterm.js` or Windows WebView2 defaults.

#### Exit Gate (**Milestone 4 Gate**)
- `Ctrl+Shift+I` and `:stats` open the frosted-glass DSA Inspector showing live updating counters across all 6 DSA modules; `Esc` closes it cleanly.
- High-output stress test confirms bounded `RingBuffer` evictions and responsive UI.
- `go test -v -race ./...` passes across `internal/dsa`, `internal/pty`, and `internal/manager`.
- Update `CHANGELOG.md` tagged with `[M4]`, `[FR-11]`.

---

### Sprint 8 — Milestone 5: Workspace Intelligence, VS Code Tasks, Bookmarks & Options Menu

- **Milestone:** Milestone 5 (Final Release Milestone)
- **SRS Coverage:** `FR-12`, `FR-13`, `FR-14`, `FR-15`, `FR-16`, `FR-17`, Shortcut `Ctrl+Shift+W`, final standalone `.exe` packaging.
- **Prerequisites:** **Milestone 4 Gate passed** (Sprint 7).

#### Ordered Deliverables
1. **Automatic Workspace Detector (`internal/workspace/detector.go` + tests)**
   - On every main-prompt `cwd` change, walk upward toward filesystem root detecting: `.vscode/tasks.json`, `.git`, `package.json`, `*.sln`/`*.csproj`, `go.mod`, `pyproject.toml` (`FR-12`).
   - Cache resolved workspace roots and project metadata in memory for instant prompt switches.
2. **JSONC `.vscode/tasks.json` Parser & `TaskDAG` Runner (`internal/workspace/tasks.go` + tests)**
   - Parse `.vscode/tasks.json` supporting JSONC (`//`, `/* */` comments, trailing commas) and `${workspaceFolder}` variable substitution (`FR-13`).
   - Load tasks and `dependsOn` edges into `dsa.TaskDAG`; dynamically index `task <label>` entries into `dsa.CommandTrie` (`FR-8`, `FR-13`).
   - Support `task <label>` command execution in `manager`:
     - Run `TaskDAG` cycle check first; abort with clear cycle error if circular dependency detected.
     - Execute prerequisites in topological order honoring `dependsOrder` (`sequence` or `parallel`).
     - Auto-promote tasks with `"isBackground": true` (or exceeding grace period) to the Top Process Stack Bar.
3. **Async Live Git Status (`internal/workspace/git.go` + `frontend/src/workspaceBar.ts`)**
   - Run non-blocking `git status --porcelain=v2 --branch` inside `.git` repos on `cwd` change and after foreground command completion (`FR-14`).
   - Render compact glass Git badge in `workspaceBar.ts`: current branch, staged/modified/untracked counts, ahead/behind remote counts.
4. **Contextual Workspace Quick-Action Chips (`frontend/src/workspaceBar.ts`)**
   - Render subtle, dismissible chips in the workspace strip above the Command Dock (`FR-15`):
     - **Open in VS Code (`code .`)** — when workspace root or `.vscode/` detected.
     - **Open in File Explorer (`explorer .`)** — always available for active `cwd`.
     - **Default Build / Dev Task** — when `.vscode/tasks.json` defines `group.isDefault: true`.
5. **Saved Workspaces, Settings Store & Options Menu (`internal/workspace/store.go`, `frontend/src/optionsMenu.ts`)**
   - Persist bookmarks to `%APPDATA%/InTerm/workspaces.json` (`name`, `path`, `last_opened`) (`FR-16`) and settings to `%APPDATA%/InTerm/settings.json` (`FR-17`).
   - Render frosted-glass **Options & Saved Workspaces Menu** triggered by workspace strip icon or `Ctrl+Shift+W` (`Esc` to close):
     - **Saved Workspaces:** Open (switches main prompt `cwd` & refreshes `FR-12`/`FR-13`/`FR-14` while keeping existing Top Bar pills tagged with their originating workspace), **Open in New Window** (spawns standalone InTerm executable with `--cwd <path>`), Bookmark Current Directory (or native Windows directory picker), Rename, Remove.
     - **Auto-Exit Pill Mode:** Toggle *Persistent (Default)* vs. *Auto-Dismiss Clean Exits*.
     - **Auto-Stack Timeout:** Numeric ms input (default `1500ms`).
     - **Instant-Stack Keywords:** Editable tag/list of `0ms` command prefixes.
     - **Window Backdrop:** Live selector for `Acrylic`, `Mica`, or `Solid Dark`.
6. **End-to-End Packaging & Release Verification**
   - Build standalone Windows executable (`wails3 build`) with zero external runtime interpreter dependencies (SRS Section 2).

#### Exit Gate (**Milestone 5 / Release Gate**)
- `go test -v -race ./...` passes across all packages (`internal/dsa`, `internal/pty`, `internal/manager`, `internal/workspace`).
- Switching between two bookmarked workspaces updates Git badge, quick-action chips, `TaskDAG` metrics in `Ctrl+Shift+I`, and `CommandTrie` `task <label>` autocomplete while keeping running pills tagged with their original workspace name.
- Circular `dependsOn` in a test `.vscode/tasks.json` is cleanly rejected with cycle details and reflected in `TaskDAG` DSA Inspector status.
- "Open in New Window" launches an independent InTerm instance initialized at the bookmarked directory.
- Settings (`settings.json`), bookmarks (`workspaces.json`), and history (`history.json`) persist cleanly across restarts under `%APPDATA%/InTerm/`.
- Standalone Windows `.exe` builds cleanly and passes a full end-to-end smoke walkthrough of `FR-1` through `FR-17`.
- Update `CHANGELOG.md` tagged with `[M5]`, `[FR-12]`–`[FR-17]`.

---

## 5. Technical Risk Register & Deviation Triggers

If any item below forces a change from `docs/SRS_Interm_v2.1.md`, **pause, confirm the trade-off, and record a `DEV-XXX` entry in `docs/DEVIATIONS.md`** before proceeding.

| Risk Area | Affected FRs | Resolution in Production | Deviation Reference |
| :--- | :--- | :--- | :--- |
| **ConPTY `cwd` & foreground completion tracking** | `FR-2`, `FR-3`, `FR-12`, `FR-14` | Solved via per-command ConPTY sessions + built-in `cd` handling + post-boot `StartSentinel` (`\x1b]777;INTERM_START\x07`) + `sanitizeMainPaneChunk` for scrollback preservation. | `DEV-005`, `DEV-007` |
| **Wails v3 Windows backdrop switching at runtime** | `FR-17`, §2 | Solved via `DwmExtendFrameIntoClientArea(-1)`, `DWMWA_SYSTEMBACKDROP_TYPE`, `DWMWA_USE_IMMERSIVE_DARK_MODE`, `DisableFramelessWindowDecorations: true`, `SetWindowThemeAttribute(WTA_NONCLIENT)`, and intact `WS_SYSMENU` (`backdrop_windows.go`, `main.go`). | `DEV-004` |
| **Windows Job Objects + ConPTY handle ownership** | `FR-9`, `FR-10` | Solved via `AttachJobObject` (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) immediately on spawn plus deterministic `taskkill /PID <pid> /T /F` fallback (`internal/pty/killer_windows.go`). | — |
| **`xterm.js` DOM re-parenting resize glitches** | `FR-3`, `FR-5` | Solved via persistent `terminalPool.ts` DOM re-parenting + `requestAnimationFrame` `fitAddon.fit()` + PTY resize sync + `suppressPromoteUntil` to avoid false activity promotion. | — |
| **WebView2 / `xterm.js` shortcut interception** | §6 (`Ctrl+Tab`, `Ctrl+Shift+I`, `Esc`) | Solved via capture-phase window keydown listener + `attachCustomKeyEventHandler()` + TUI-safe plain `Esc` passthrough with `Shift+Esc` drawer hide. | `DEV-001`, `DEV-005` |

---

## 6. Living Sprint Progress Tracker

Update this table at the end of every sprint immediately after its Exit Gate passes.

| Sprint | Milestone | Scope Summary | Status | Exit Gate Verified | Commit |
| :---: | :---: | :--- | :---: | :---: | :---: |
| **Sprint 0** | Pre-M1 | Toolchain (`go`, `wails3`), `go.mod`, `.gitignore`, baseline commit | `Done` | [x] | `b3a7ace` |
| **Sprint 1** | M1A | `ProcessStack`, `AttentionQueue`, `RingBuffer`, `CollisionGuard` + tests | `Done` | [x] | `032ecc9` |
| **Sprint 2** | M1B | `CommandTrie` (prefix+fuzzy), `TaskDAG` + **M1 Gate** | `Done` | [x] | `e4935d7` |
| **Sprint 3** | M2 | Wails v3 shell, ConPTY (`pwsh`/fallback), 16ms batcher, `xterm.js`, Blended Dock | `Done` | [x] | `4f28108` |
| **Sprint 4** | M3A | Auto-stack (`1500ms`/keywords/`Ctrl+Enter`), `terminalPool.ts`, Top Bar pills | `Done` | [x] | `e1c2057` |
| **Sprint 5** | M3B | Slide-down drawer, Quick controls, Exit modes, Tree killer, Safe Exit modal | `Done` | [x] | `e1c2057` |
| **Sprint 6** | M4A | Decision/port scanner (`Alt+D`), Collision toast, Trie ghost-text & fuzzy popover | `Done` | [x] | `a4e8824` |
| **Sprint 7** | M4B | Live DSA Inspector (`Ctrl+Shift+I` / `:stats`) + NFR/Shortcut audit | `Done` | [x] | `a4e8824` |
| **Sprint 8** | M5 | Workspace detector, JSONC `TaskDAG` runner, Git badge, Bookmarks, Options, `.exe` | `Done` | [x] | `096d42f` |

### Post-Milestone 5 QA & Polish Fix Stages (`FS0` – `FS6`)

| Fix Stage | Scope Summary | Deviations | Verified | Commit |
| :---: | :--- | :---: | :---: | :---: |
| **FS0** | Post-boot `StartSentinel`, inline-only listing commands, full `Tasks (N)` popover, iconized chips, universal `Ctrl` hotkeys, in-place DSA Inspector / animation fixes, hidden scrollbars | `DEV-001` | [x] | `79564d6` |
| **FS1** | Terminal copy/paste, `@` output tagging, filesystem path autofill, collapsible floating Workspaces bubbles, pill click toggle, larger top bar/dock, no phantom caption buttons | `DEV-002` | [x] | `79564d6` |
| **FS2** | Parallel `.vscode/tasks.json` child pills (`dependsOrder` default `"parallel"` + task-label `CollisionGuard`), Menu moved to Top Bar with DSA Inspector inside, unified Workspaces color | `DEV-006` | [x] | `79564d6` |
| **FS3** | Native Windows 11 DWM Acrylic/Mica translucency fix (`backdrop_windows.go`), right-click pill close, drag-and-drop pill reorder, output activity auto-promotion, isolated test stores | `DEV-003` | [x] | `79564d6` |
| **FS4** | Light/Dark mode toggle, maximizable + bottom-edge resizable glass drawer, strict per-dependency `TaskDAG` readiness barriers, fixed drawer-open false promotion, shadowless workspace bubbles | `DEV-004` | [x] | `79564d6` |
| **FS5** | TUI-safe `Esc` passthrough (`Shift+Esc` hides drawer), help/read-only wordbank + `mainTerm` focus handoff, main dock auto-hides maximized pill, glassier pills/controls, cascading workspace close animation | `DEV-005` | [x] | `79564d6` |
| **FS6** | Responsive narrow-window workspace strip, Tokyo Night Light theme + deep Light Mode translucency, detached-command main-pane output rollback, full main terminal scrollback (`10,000` lines + `sanitizeMainPaneChunk` + `Shift+PageUp`/`PageDown`) | `DEV-004`, `DEV-007` | [x] | Working tree (`38/38` tests) |
