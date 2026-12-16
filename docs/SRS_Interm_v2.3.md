# Software Requirements Specification (SRS): InTerm (Integrated Terminal)

**Version:** 2.3 (v2.0 Release Revision: Rust Parity Port) · **Status:** DRAFT, pending developer approval

**Target Platforms:** **[v2.3]** Windows 11, Linux (x86_64; GNOME/KDE, X11 and Wayland), macOS (Apple Silicon and Intel). Native compiled executables per platform.

**Architecture:** **[v2.3]** Rust (Cargo workspace of UI-independent crates) + Tauri 2 shell + `portable-pty` (ConPTY / Unix PTY) + `xterm.js`

### Revision History

| SRS Rev | App Release | Date | Changes |
| :---: | :---: | :---: | :--- |
| 2.1 | 1.0.0 | 2026-12-02 | Baseline: `FR-1`–`FR-17`, six `/internal/dsa/` modules, Milestones 1–5. |
| 2.2 | 1.1.0 | 2026-12-03 | **Added** `FR-18`–`FR-20` (promoted from `DEV-002`/`003`/`004`; `FR-20` revises drawer maximize per `BL-001`), `FR-21` New-Pill View (`BL-007`), `FR-22` Agent Control Interface (`BL-006`). **Revised** `FR-6` agent attention + taskbar flash (`BL-005`), `FR-17` new settings, §2 app icon + agent control channel (`BL-004`, `BL-006`), §3 stack-bar edge fades + design rework constraints (`BL-002`, `BL-003`), §6 NFRs, §7 structure + Milestone 6. |
| 2.3 | 2.0.0 | 2026-12-15 *(draft)* | **Parity port to Rust (`BL-015`), no new FRs.** **Revised** header + §1.2–1.3 (cross-platform, `crates/interm-dsa/`), §2 architecture (Rust + Tauri 2 + `portable-pty`, per-OS window and control channel), §4 module paths, `FR-1` shell per OS, `FR-6` OS attention request, `FR-8`/`FR-16`/`FR-17` per-OS data directory, `FR-9` process-tree termination per OS, `FR-15` per-OS file manager, `FR-20` OS dark-mode sync, `FR-22` transport and caller identity per OS, §6 NFRs, §7 structure + Milestone 7. Absorbs the platform parts of `DEV-008` and `DEV-010` into §2 / `FR-22`. |

> **Active deviations against this revision:** `DEV-001` (Ctrl-based primary hotkeys), `DEV-005` (TUI-safe `Esc` / `Shift+Esc`), `DEV-006` (Menu in Top Bar), `DEV-007` (main-pane scrollback sanitization), `DEV-008` (OSC 7501 agent status, bundled ConPTY on Windows), `DEV-009` (double-click opens a pill maximized), `DEV-010` (caller identity via process ancestry), `DEV-011` (InTerm offers agent setup), `DEV-012` (attention sound). `DEV-002`/`003`/`004` are **superseded** by `FR-18`/`19`/`20`. See `docs/DEVIATIONS.md`.
>
> **[v2.3] Parity rule:** every behavior specified by v2.2 and every active deviation must behave the same in 2.0 on Windows. On Linux and macOS it must behave the same unless this revision states a per-OS equivalent, or a `DEV-013+` entry records the gap.
>
> Text revised or added in v2.2 is marked **[v2.2]**. Text revised or added in v2.3 is marked **[v2.3]**.

## 1. Product Overview & Objective

### 1.1 Problem Statement

Integrated IDE terminals act as monolithic toggle boxes that force manual tab and split-pane juggling. Long-running local services (`node`, `dotnet`, build watchers) block the active command prompt, while interactive CLI AI agents (e.g., Claude Code, Cursor, Antigravity) frequently collide with already-running processes or bound ports without clear visibility or guardrails.

### 1.2 Solution

**InTerm** is a standalone, keyboard-first desktop terminal workstation for **[v2.3]** Windows, Linux and macOS. Short-lived commands execute in a unified prompt with shared history; long-running services and interactive CLI AI agents automatically detach into a **Top Process Stack Bar**, freeing the prompt while surfacing agent decision prompts, errors, and port conflicts by urgency.

**[v2.2]** AI agents running inside InTerm can also **operate InTerm directly** through a local Agent Control Interface (`FR-22`). They discover already-running services and launch their own long-running tasks as visible InTerm pills instead of hidden background shells.

### 1.3 Academic & Evaluation Constraint (Data Structures & Algorithms)

All core state management must be implemented as clean, self-contained, unit-testable data structures inside **[v2.3]** the `crates/interm-dsa/` crate (avoiding ad-hoc collections or opaque third-party wrappers for core logic; standard `Vec` / `HashMap` may serve as storage, but each structure's algorithm is written from scratch). **[v2.3]** The crate uses no `unsafe` code. Every structure must track live operation counters and expose them via a built-in, read-only **DSA Inspector** (`Ctrl+Shift+I` or `:stats`) for practical evaluation.

## 2. Tech Stack & System Architecture **[v2.3 rewritten]**

* **Distribution:** Native executables with zero runtime interpreter dependencies, per platform:
  * **Windows 11:** `InTerm.exe` plus the console companion `intermctl.exe`, shipped as a per-user Inno Setup installer (winget `ibinfelix.InTerm`) and a portable zip.
  * **Linux:** `.AppImage` and `.deb`.
  * **macOS:** `.dmg` containing `InTerm.app`, with `intermctl` inside the bundle.

  `intermctl` is required only for AI agent integration (`FR-22`); InTerm runs fully without it.

* **Application Framework:** **Tauri 2** using the platform webview: WebView2 on Windows, WebKitGTK on Linux, WKWebView on macOS. The Rust core never depends on Tauri. The `interm-app` shell crate adapts core events and calls to Tauri, so a future native front end replaces only that crate and the frontend.

* **Core Crates (Cargo workspace, `crates/`):**

  | Crate | Responsibility |
  | :--- | :--- |
  | `interm-dsa` | The six §4 data structures + DSA Inspector counters (`FR-11`). |
  | `interm-pty` | PTY sessions, 16 ms / 4 KB batcher, shell resolution (`FR-1`), process-tree termination (`FR-9`), process ancestry. |
  | `interm-core` | Orchestration (the v1.x `manager`): auto-stack, scanners, agent status, history, settings, collision checks. Emits events through an `EventSink` trait. |
  | `interm-workspace` | Workspace detection, `tasks.json`, Git status, bookmark/settings stores. |
  | `interm-control` | Agent control server and client (`FR-22`). |
  | `interm-agentsetup` | Agent registration (`DEV-011`). |
  | `intermctl` | Console companion: MCP stdio server + CLI. |
  | `interm-app` | Tauri shell: window, backdrop, commands/events bridge, close interception (`FR-10`). |

  `unsafe` code is allowed only inside narrow per-OS FFI modules of `interm-pty`, `interm-control` and `interm-app`.

* **Window Configuration:**

  * Frameless window with a custom top-bar drag region.

  * **Backdrop** (configurable in Options as `Acrylic`, `Mica` or `Solid`):
    * **Windows:** DWM system backdrop (Acrylic/Mica) with immersive dark mode, as in v1.1.
    * **macOS:** `NSVisualEffectView` vibrancy. `Acrylic` and `Mica` both map to it.
    * **Linux:** `Solid` (see the Linux backdrop deviation recorded in Sprint 15).

  * **App Identity:** The InTerm `>` logo is the executable/bundle icon on every platform (Windows `.ico` resource, macOS `.icns`, Linux `.png` + `.desktop` entry) and the runtime window/taskbar/dock icon. The default executable icon must never appear.

* **Terminal Emulation:**

  * **Backend:** **`portable-pty`**.
    * **Windows:** ConPTY. InTerm keeps the bundled Microsoft ConPTY (`conpty.dll` + `OpenConsole.exe`, with an inbox fallback), because the inbox ConPTY drops OSC replies needed for OSC 7501 agent status (`DEV-008`).
    * **Linux and macOS:** Unix PTYs (`openpty`, new session per child).

  * **Frontend:** **`xterm.js`** (`@xterm/xterm` + `@xterm/addon-fit`) configured with `allowTransparency: true` and a transparent canvas background.

  * **Screen-model seam:** `interm-core` reads PTY output through a `ScreenModel` trait. In 2.0 its implementation is the v1.1 byte-stream logic, so behavior matches. `BL-013` (headless libghostty-vt) plugs in here later.

* **Frontend UI:** TypeScript + HTML + CSS (Vite) using GPU-accelerated CSS transitions. All backend access goes through one adapter module (`frontend/src/api.ts`).

* **Agent Control Channel (`FR-22`):**

  * **Transport:** line-delimited **JSON-RPC 2.0**, with no TCP/HTTP port. The connection is restricted to the current user:
    * **Windows:** named pipe `\\.\pipe\interm-<pid>` with a security descriptor that grants only the current user's SID and SYSTEM.
    * **Linux:** Unix domain socket `$XDG_RUNTIME_DIR/interm-<pid>.sock`, mode `0600`, in a directory only the user can access.
    * **macOS:** Unix domain socket `$TMPDIR/interm-<pid>.sock`, mode `0600`, in a directory only the user can access.

  * **Agent Surface:** `intermctl` runs as an **MCP server over stdio** (`intermctl mcp`, built with the official Rust MCP SDK `rmcp`) and as a plain CLI. It relays to the InTerm instance whose address it inherits from the environment.

## 3. UI/UX & Liquid Glass Design System

### 3.1 Liquid Glass Tokens (Elevated Surfaces)

Elevated UI surfaces—Top Process Stack Bar, Slide-Down Inspector Drawer, Workspace Options Menu, Decision/Collision Toasts, Exit Confirmation Modal, and DSA Inspector Modal—must use a consistent liquid glass aesthetic:

* **Surface Fill:** `rgba(20, 22, 28, 0.55)`

* **Backdrop Blur:** `backdrop-filter: blur(20px) saturate(180%)`

* **Specular Border:** `1px solid rgba(255, 255, 255, 0.14)`

* **Inner Top Highlight:** `box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.18)`

* **Motion Curve:** `cubic-bezier(0.22, 1, 0.36, 1)` at 60 FPS for pill insertion/removal, attention pulses, and drawer slide animations.

* **[v2.2] Themes:** Light (default) and Dark palettes per `FR-20`. The token values above are the Dark baseline.

* **[v2.2] Design Rework Constraint (Milestone 6C):** The v1.1 design rework may revise token values, spacing, typography and iconography. It must keep the lean Acrylic/Mica + liquid-glass identity, transparent terminal canvases, and every keyboard flow. The approved token set (spacing, radius and type scales, elevation levels, accent, icon set) replaces this section's values once signed off.

### 3.2 Workspace Layout

1. **Top Process Stack Bar:** Horizontal row of glass pills representing active background processes and AI agents. Each pill displays: status indicator dot, workspace tag (if multiple workspaces are active), command/label, detected listening port (if any), and elapsed runtime. **[v2.2]** When pills overflow the bar, the clipped edges **fade out** instead of hard-cutting, and only on a side that has more pills to scroll toward. No left fade at the scroll start, no right fade at the scroll end, no fades without overflow. Agent-owned pills (`FR-22`) carry an "agent" badge.

2. **Main Output Viewport:** Full-width persistent `xterm.js` canvas streaming foreground command output. **[v2.2]** While a pill is maximized (`FR-20`), that pill's terminal takes over this viewport.

3. **Workspace Status & Quick-Action Strip:** Compact subtle bar directly above the command dock showing the live Git status badge, the **Options / Workspaces Menu** trigger, and contextual quick-action chips (`code .`, `explorer .`, default VS Code task).

4. **Blended Pinned Command Dock:** Pinned flush at the bottom of the window. Rather than a floating frosted-glass box, it blends cleanly with the terminal log using a subtle hairline top divider (`1px solid rgba(255, 255, 255, 0.08)`), a slight background tint shift (`rgba(255, 255, 255, 0.03)`), and a highlighted prompt chevron (`❯`) with subtle focus accent—clearly separating the active prompt from scrollback logs while keeping the classic CLI feel.

5. **Slide-Down Glass Overlay Drawer:** Triggered via hotkey (`Alt+1..9`, `Alt+D`, or `Ctrl+Tab`), smoothly sliding down over the upper 70% of the viewport (default height; resizable per `FR-20`) to mount the selected process's persistent `xterm.js` instance for full direct interactive I/O. Pressing `Esc` dismisses the drawer without killing or resetting the process.

## 4. Core Data Structures & Algorithms (**[v2.3]** `crates/interm-dsa/src/`)

All six modules must include unit tests (**[v2.3]** `#[cfg(test)]` modules, porting every v1.1 Go test case) and expose live instrumentation metrics (node counts, lookups, heapifies, evictions, and cycle checks) for the DSA Inspector. **[v2.3]** Linked structures are index-based arenas (nodes in a `Vec`, links as indices) rather than pointers, keeping the crate free of `unsafe` while preserving the target complexities. The Inspector JSON shape stays identical to v1.1 (`GetDSAStats`).

| Module | Data Structure | Purpose in Application | Target Complexity |
| :--- | :--- | :--- | :--- |
| `process_stack.rs` | **Doubly Linked List + Hash Map** (`ID -> node index`) | Ordered top-bar process stack supporting instant lookup by ID/PID, clean removal on exit, ordered cycling/promotion, and **[v2.2]** relative repositioning for drag-reorder (`MoveRelative`, `FR-19`). | Insert / Delete / Lookup / Move: $O(1)$ |
| `attention_queue.rs` | **Min-Heap (Priority Queue)** | Ranks active processes by urgency so items needing user input surface first: `1: CONFLICT`, `2: AWAITING_DECISION`, `3: ERROR`, `4: RUNNING`. | Push / Pop: $O(\log n)$, Peek: $O(1)$ |
| `command_trie.rs` | **Trie (Prefix Tree) + Fuzzy Matcher** (Subsequence & Bounded Edit-Distance) | Unified command history and dynamic VS Code task autocomplete. Performs fast exact prefix lookups first, falling back to fuzzy subsequence/typo-tolerant matching ranked by match score and usage frequency. | Prefix: $O(L)$; Fuzzy Fallback: $O(N \cdot L)$ ($L$ = query length, $N$ = indexed commands) |
| `ring_buffer.rs` | **Circular Ring Buffer** | Fixed-capacity per-process log buffer (default: 2,000 lines) keeping memory strictly bounded while enabling fast tailing and regex scanning. | Append / Read: $O(1)$ |
| `collision_guard.rs` | **Hash Map / Set** | Tracks active `(working_dir, command_signature)` pairs and detected listening ports to flag conflicts before duplicate servers or agents collide. **[v2.2]** Also answers agent port lookups (`FR-22` `search`). | Check / Register: $O(1)$ |
| `task_dag.rs` | **Directed Acyclic Graph (Adjacency List) + Topological Sort** | Resolves `.vscode/tasks.json` `dependsOn` chains into a valid execution order (Kahn's algorithm / DFS) and detects circular dependencies before execution. | Build / Sort: $O(V + E)$ |

**[v2.2]** New core state introduced by `FR-22` (e.g., pill ownership) is stored as process metadata managed through `ProcessStack`, not in ad-hoc collections. Agent control activity is reported in the DSA Inspector (`FR-11`).

## 5. Functional Requirements

### Shell & Command Input

* **FR-1: Default Shell Resolution** **[v2.3 revised]**

  * **Windows:** Spawn **PowerShell** inside ConPTY by default. Resolve `pwsh.exe` (PowerShell 7+) on `PATH`, falling back cleanly to Windows `powershell.exe` if `pwsh` is not installed.

  * **[v2.3] Linux / macOS:** Spawn the user's login shell from `$SHELL` inside a Unix PTY. If `$SHELL` is unset or invalid, fall back to the passwd entry, then `/bin/sh`. Commands run through that shell (`-lc`), so user aliases, `PATH` and profile settings behave as in the user's own terminal.

  * **[v2.3] Shell-integration contract (all OSes):** Every command InTerm launches prints the start sentinel (`ESC ] 777 ; INTERM_START BEL`) once the shell has started, before the user command runs. It also reports the command's real exit code. The auto-stack timer (`FR-3`) starts at the sentinel, so shell cold-start latency never triggers auto-stacking.

* **FR-2: Blended Pinned Command Dock**

  * Capture user command input directly in the pinned bottom dock before dispatching to the PTY.

  * Support standard line editing, `Up`/`Down` history traversal, inline ghost-text autocomplete for exact prefix matches (`Tab` or `Right Arrow` to accept), and a compact upward-expanding fuzzy suggestion popover (up to 5 ranked matches, navigable via `Ctrl+N`/`Ctrl+P` or arrow keys) when fuzzy matches are active.

  * Support `Enter` (run foreground with auto-stack timer) vs. `Ctrl+Enter` (launch directly into Top Process Stack Bar).

  * Keep the active prompt visually distinct from the `xterm.js` log stream above it without heavy floating glass chrome.

### Process Stack & AI Agent Management

* **FR-3: Auto-Detaching Process Stack & Instant-Stack Keywords**

  * Promote a running command to a glass pill in the Top Process Stack Bar and immediately free the prompt under any of three triggers:

    1. **Grace Period Timer:** Command remains running past the configurable timeout (default `1500ms`).

    2. **Instant-Stack Keywords (`0ms`):** Command matches a configurable list of long-running/agent prefixes (default: `claude`, `npm run dev`, `pnpm dev`, `dotnet watch`, `vite`, `uvicorn`).

    3. **Manual Backgrounding:** User submits the command with `Ctrl+Enter`.

  * Each stacked process owns a dedicated PTY and a persistent `xterm.js` instance re-parented into the Slide-Down Glass Drawer on focus so scrollback is never lost.

* **FR-4: Exited & Crashed Process Pill Behavior**

  * Support two configurable modes (persisted in Options):

    * **Persistent Mode (Default):** Exited processes remain in the top bar as muted (exit code `0`) or red (non-zero exit) pills until manually dismissed (`Alt+K` or close icon), allowing post-mortem log inspection.

    * **Auto-Dismiss Clean Exits Mode:** Clean exits (`0`) automatically fade out after 3 seconds, while crashed/non-zero exit pills remain pinned in red until dismissed.

* **FR-5: Process Pill Quick-Controls**

  * Each pill's hover/context menu and the Slide-Down Drawer header expose minimal, focused controls:

    * **Focus Drawer** (`Alt+1..9` or click)

    * **Restart Process** (`Alt+R`) — terminates the existing tree and re-runs the same command in its original `cwd`.

    * **Kill / Dismiss** (`Alt+K` or `×`) — terminates the process tree if running, or removes the pill if already exited.

* **FR-6: Interactive AI Agent & Decision Detection** **[v2.2 revised]**

  * Continuously scan each active process's output for interactive prompt/decision patterns (e.g., `[y/N]`, `(yes/no)`, `Approve`, `Allow`, `Press Enter`, or idle-after-question heuristics) and listening port patterns (`localhost:XXXX`, `Listening on :XXXX`).

  * **[v2.2] Agent TUI support:** Detection must work for full-screen AI agent TUIs, at minimum **Claude Code** and **Antigravity CLI**, verified against recorded raw-output fixtures. It combines:
    1. **Terminal attention signals** in the raw stream: a standalone `BEL` (not an OSC terminator), `OSC 9` notifications, and `OSC 777;notify`.
    2. **Agent prompt patterns** (e.g., numbered choice menus, "Do you want to …") scanned over a rendered tail window wide enough to cover TUI footers.
    3. **Explicit signals** via the Agent Control Interface (`FR-22`, e.g., `intermctl attention` triggered by a Claude Code `Notification` hook), which take precedence over heuristics.

  * **[v2.2] Clearing:** `AWAITING_DECISION` clears once the user sends input to that pill, or once new non-prompt output follows. A stale prompt must not keep signaling.

  * When a decision or error is detected, update the process's priority in `AttentionQueue` and visually signal its top-bar pill. A decision makes the pill **blink amber** (status dot + pill border) until handled, whether or not a drawer is open. Errors and conflicts pulse red. Detection must produce **no false positives** on ordinary dev-server, build and test logs.

  * **[v2.2] Taskbar Flash** **[v2.3: per-OS attention request]:** When InTerm is not the foreground window and any pill enters `AWAITING_DECISION`, request the user's attention until InTerm is focused. Configurable in Options (`flashTaskbarOnAttention`, default **on**).
    * **Windows:** flash the taskbar button (`FlashWindowEx`, `FLASHW_TRAY | FLASHW_TIMERNOFG`).
    * **macOS:** bounce the Dock icon (critical attention request).
    * **Linux:** set the window urgency hint (X11 `_NET_WM_STATE_DEMANDS_ATTENTION` / Wayland activation request, as the compositor supports).

  * Pressing `Alt+D` immediately slides down the Glass Overlay Drawer for the highest-priority process in the Min-Heap so the user can read full context and type directly into the agent's live PTY.

* **FR-7: Collision Guardrails**

  * Before spawning a command, query `CollisionGuard` for matching active `(working_dir, command_signature)` keys or conflicting listening ports.

  * On conflict, display a frosted-glass decision toast with three actions: **\[Focus Existing\]**, **\[Restart Existing\]**, or **\[Run Anyway\]**. **[v2.2]** For commands issued through the Agent Control Interface, the conflict is returned to the agent (`FR-22`) instead of showing a toast.

* **FR-8: Unified History & Fuzzy Autocomplete**

  * Insert all executed commands into `CommandTrie` and persist history locally to `<data dir>/history.json` (**[v2.3]** see §6 "Local & Deterministic" for the per-OS data directory).

  * Dynamically index detected VS Code task labels (`task <label>`) into `CommandTrie`.

  * **Two-Stage Matching:**
    1. **Exact Prefix Match:** Query `CommandTrie` first and rank exact prefix matches highest (displayed as inline ghost-text).
    2. **Fuzzy Match Fallback:** When no exact prefix match is found—or to populate additional suggestions—run fuzzy matching combining **subsequence scoring** (e.g., `dnt wtch` $\rightarrow$ `dotnet watch`) and **bounded edit-distance** tolerance for typos (e.g., `gti st` $\rightarrow$ `git status`), highlighting matched characters in the suggestion popover and ranking results by `(match_score, usage_frequency)`.

* **FR-9: Clean Process-Tree Termination** **[v2.3 revised]**

  * Killing a pill (`Alt+K`) or exiting InTerm must terminate the pill's entire process tree so child `node`/`dotnet` servers do not remain orphaned. This includes InTerm itself exiting or crashing.

    * **Windows:** one Job Object per pill with `KILL_ON_JOB_CLOSE`, with `taskkill /PID <pid> /T /F` as the fallback.

    * **[v2.3] Linux / macOS:** each pill runs as a session and process-group leader. Kill sends `SIGTERM` to the group, then `SIGKILL` after a short grace period (≤ 2 s). On Linux InTerm also acts as a child subreaper (`PR_SET_CHILD_SUBREAPER`), so double-forked daemons are still reachable. On exit, InTerm kills every pill group before quitting. It also drops children that fully escaped the group (a new session) after recording their PIDs and start times, the same identity used by `FR-22` ancestry.

* **FR-10: Safe Exit Confirmation Modal**

  * If the user attempts to close the InTerm window while one or more managed processes are still `RUNNING`, intercept the close event and display a frosted-glass confirmation modal: **\[Kill All & Exit\]** vs. **\[Cancel\]**. **[v2.2]** Agent-owned pills (`FR-22`) are included and labeled as such.

### Evaluation & Diagnostics

* **FR-11: Live DSA Inspector (Read-Only Dashboard)**

  * Pressing `Ctrl+Shift+I` (or typing `:stats`) toggles a frosted-glass diagnostic modal displaying live read-only metrics from all six **[v2.3]** `interm-dsa` modules:

    * `ProcessStack`: active node count and traversal order.

    * `AttentionQueue`: top-3 priority items and total heapify operations.

    * `CommandTrie`: node count, stored entries, last query mode (`prefix` vs. `fuzzy`), last lookup step count, and total fuzzy fallback hits.

    * `RingBuffer`: fill percentage per process and total evicted lines.

    * `CollisionGuard`: active tracked keys/ports and prevented collisions.

    * `TaskDAG`: loaded workspace tasks, edge count, last topological sort order, and cycle-check status.

  * **[v2.2]** Agent Control: total control calls, denied calls, and active agent-owned pills.

### Workspace Intelligence & Bookmarks

* **FR-12: Automatic Workspace Detection**

  * On every `cwd` change in the main prompt, walk upward toward the filesystem root to detect workspace markers: `.vscode/tasks.json`, `.git`, `package.json`, `*.sln`/`*.csproj`, `go.mod`, or `pyproject.toml`.

  * Cache resolved workspace roots and project metadata in memory for instant prompt updates.

* **FR-13: VS Code Task Runner by Name**

  * Parse `.vscode/tasks.json` (supporting JSONC comments and `${workspaceFolder}` variable substitution).

  * Allow launching any task by name via `task <label>` (e.g., `task build`, `task dev`).

  * Resolve `dependsOn` chains using `TaskDAG`; reject execution with a clear cycle error if a circular dependency is found, otherwise execute prerequisites in topological order (`sequence` or `parallel` per `dependsOrder`).

  * Tasks marked `"isBackground": true` or running past the grace period automatically promote to the Top Process Stack Bar.

* **FR-14: Live Git Status Indicator**

  * Inside a `.git` repository, display a compact glass Git badge in the workspace strip showing: **current branch**, **staged/modified/untracked counts**, and **ahead/behind** remote counts.

  * Refresh asynchronously via non-blocking `git status --porcelain=v2 --branch` on `cwd` change and after foreground command completion.

* **FR-15: Contextual Workspace Quick-Actions**

  * Render a subtle, dismissible row of action chips in the workspace strip:

    * **Open in VS Code (`code .`)** — shown when a workspace root or `.vscode/` is detected.

    * **Open in File Manager** — always available for the active `cwd`. **[v2.3]** Uses `explorer .` on Windows, `open .` on macOS (Finder), and `xdg-open .` on Linux. The chip is labeled after the platform's file manager.

    * **Default Build / Dev Task** — shown when `.vscode/tasks.json` defines a `group.isDefault: true` task.

* **FR-16: Saved Workspace Bookmarks & Switching**

  * Allow users to bookmark the current `cwd` (or pick a folder via the **[v2.3]** native OS directory picker) as a named workspace, persisted to `<data dir>/workspaces.json` (`name`, `path`, `last_opened`).

  * Selecting a bookmarked workspace switches the main prompt's `cwd` to that directory and immediately refreshes workspace detection (FR-12), VS Code tasks (FR-13), and Git status (FR-14), while **keeping all currently running pills** in the Top Bar tagged with their originating workspace name.

  * Provide an opt-in **"Open in New Window"** action next to each bookmark that spawns a separate InTerm instance initialized at that directory.

* **FR-17: Essential Options Menu** **[v2.2 revised]**

  * Accessible via the workspace strip menu icon or `Ctrl+Shift+W`, rendered as a frosted-glass overlay containing:

    * **Saved Workspaces:** List of bookmarks with Open, Open in New Window, Bookmark Current Directory, Rename, and Remove actions.

    * **Auto-Exit Pill Mode:** Toggle between *Persistent (Default)* and *Auto-Dismiss Clean Exits*.

    * **Auto-Stack Timeout:** Numeric input in milliseconds (default `1500ms`).

    * **Instant-Stack Keywords:** Editable tag/list of command prefixes that stack at `0ms`.

    * **Window Backdrop:** Selector for `Acrylic`, `Mica`, or `Solid Dark`. **[v2.3]** Only the values the current OS supports are offered (§2 Window Configuration). An unsupported stored value falls back to the nearest supported one without being rewritten, so a shared `settings.json` stays valid across OSes.

    * **[v2.2] Theme:** Light (default) / Dark (`FR-20`).

    * **[v2.2] New-Pill View:** *Maximize (Default)* / *Minimized* (`FR-21`).

    * **[v2.2] Flash Taskbar on Attention:** on/off, default on (`FR-6`).

    * **[v2.2] AI Agents:** Copyable MCP registration commands and agent instruction snippet (`FR-22`).

  * Persist all settings to `<data dir>/settings.json`. **[v2.3]** The v1.1 file format is unchanged. **[v2.2]** New fields must have defaults, so a v1.0 `settings.json` loads without loss.

### Workflow Extensions **[v2.2: promoted from v2.1 deviations]**

* **FR-18: Output Tagging, Path Completion & Workspace Bubbles** *(was `DEV-002`)*

  * **`@` Output Tagging:** Typing `@main` or `@1..N` in the dock inserts the latest ANSI-stripped `RingBuffer` output of the main pane or of pill *N* into the prompt.

  * **Path Autocompletion:** Filesystem path completion for `cd`, `dir`, `tree` and executable paths, shown alongside `CommandTrie` suggestions.

  * **Floating Workspaces Bubbles:** A collapsible **Workspaces** button in the workspace strip reveals one floating glass bubble per saved workspace. Full management stays in the Options Menu (`FR-16`/`FR-17`).

* **FR-19: Pill Reordering, Quick Close & Activity Promotion** *(was `DEV-003`)*

  * **Drag-to-Reorder:** Pills can be reordered by drag-and-drop, backed by `ProcessStack.MoveRelative` ($O(1)$ relinking).

  * **Right-Click Close:** Right-clicking a pill kills or dismisses it (same semantics as `FR-5` Kill/Dismiss).

  * **Activity Promotion:** A pill that produces genuinely new output is promoted to the front of the stack (debounced). Repaints caused by drawer resizing or mounting must not trigger promotion.

* **FR-20: Themes, Drawer Resize & Maximize-to-Main-Pane** *(was `DEV-004`; maximize revised by `BL-001`)*

  * **Themes:** Light (default, Tokyo Night Light palette) and Dark, switchable live and persisted to `settings.json` (`theme`). Synced with the OS window chrome (**[v2.3]** Windows `DWMWA_USE_IMMERSIVE_DARK_MODE`, macOS window appearance, Linux GTK dark preference where available) and with matching `xterm.js` ANSI palettes. Terminal backgrounds stay fully transparent.

  * **Drawer Resize:** A bottom-edge drag handle resizes the drawer between 22% and 96% of the viewport height.

  * **[v2.2] Maximize = Main-Pane Takeover:** Maximizing a pill (drawer control or `FR-21`) re-parents that pill's persistent `xterm.js` instance **into the Main Output Viewport**. The pill's process owns the main frame, with a slim header showing its label, status and a Minimize control.
    * The main terminal is hidden but **never disposed**. It keeps receiving output and its scrollback is intact on return.
    * Minimizing (control, `Shift+Esc`, or clicking the pill) returns the pill to normal drawer behavior and restores the main terminal. Submitting a command from the dock also restores the main terminal first.
    * PTY sizes are re-synced on every transition, and transitions must not trigger `FR-19` activity promotion.

### Pill Presentation **[v2.2]**

* **FR-21: New-Pill View**

  * Setting `newPillView` (Options, persisted):

    * **Maximize (Default):** every new pill the user creates opens maximized (`FR-20`). This covers `Ctrl+Enter`, Instant-Stack Keywords, grace-period promotions (output stays visually in place), and single task launches.

    * **Minimized:** new pills stay in the Top Bar, **except** commands matching the user's **Instant-Stack Keywords** list, which still open maximized.

  * **Never auto-maximized (both modes):** pills restored at startup, the second and later pills of a single `TaskDAG` launch, and pills started by AI agents through `FR-22`. Agent-started pills appear in the Top Bar with a brief blink so they don't interrupt the user's current view.

  * A maximized pill receives keyboard focus. Clicking or typing in the dock returns focus to the main prompt.

### AI Agent Integration **[v2.2]**

* **FR-22: Agent Control Interface**

  * **Purpose:** Let AI agents running inside InTerm (at minimum Claude Code and Antigravity CLI) discover existing pills and run long-lived tasks as visible InTerm pills instead of hidden background shells.

  * **Discovery:** Every PTY InTerm spawns receives `INTERM=1`, `INTERM_PIPE=<control channel address>` (**[v2.3]** a pipe name on Windows, a socket path on Linux/macOS; the variable name is kept for compatibility), and `INTERM_PROCESS_ID=<pill id>` in its environment. `PATH` is prefixed with the directory holding `intermctl`.

  * **Caller Identity** **[v2.3 revised]:** For each connection, InTerm resolves the client process ID from the OS:
    * Windows: `GetNamedPipeClientProcessId`.
    * Linux: `SO_PEERCRED`.
    * macOS: `LOCAL_PEERPID`.

    It then identifies the calling pill by **pill membership**: the per-pill Job Object on Windows, the per-pill process group/session on Linux/macOS (`FR-9`). It falls back to **process ancestry** (PID + start time), as `DEV-010` introduced. Environment variables are only hints. Callers outside any InTerm pill get read-only access.

  * **Operations & Permissions:**

    | Operation | Allowed for | Behavior |
    | :--- | :--- | :--- |
    | `list`, `status` | any pill | Pill id, command, label, cwd, workspace, status, exit code, port, owner. |
    | `search` | any pill | Find pills by command, label, cwd, workspace, status or port (e.g., "is the dotnet API already running?"), via `ProcessStack` and `CollisionGuard`. |
    | `output` | any pill | ANSI-stripped `RingBuffer` tail of a pill. |
    | `wait` | any pill | Block until a pill exits, reports a port, or prints a pattern (with timeout). |
    | `run` | any pill | Start a new pill **owned by the caller**. A `CollisionGuard` conflict returns an error including the existing pill's id (`FR-7`). |
    | `input`, `kill`, `restart` | **owner only** | Type into, terminate (`FR-9` tree kill), or restart pills the caller created. Requests against any other pill are denied. |
    | `attention` | own pill | Mark or clear the caller's own pill as `AWAITING_DECISION` (`FR-6`). |

  * **Agent Surface:** `intermctl mcp` exposes these operations as MCP tools over stdio. Tool descriptions instruct agents to `search` before starting servers. `intermctl <operation>` provides the same operations as a CLI, with `--json` output. Outside InTerm, both report clearly that no InTerm instance is reachable.

  * **Ownership Lifecycle:** Agent-owned pills show an "agent" badge and their owner pill. If the owner pill exits, its pills keep running and ownership passes to the user.

  * **User Control:** InTerm never edits agent configurations or user repositories automatically. The Options Menu offers copyable registration commands (Claude Code: `claude mcp add --scope user interm -- intermctl mcp`; Antigravity CLI: `agy mcp add` / `mcp_config.json` entry) and an `AGENTS.md`/`CLAUDE.md` instruction snippet.

## 6. Non-Functional Requirements

* **Batched PTY Streaming:** Batch PTY output chunks on the **[v2.3]** Rust backend (16ms ticker or 4KB threshold) before emitting events to the frontend to maintain 60 FPS rendering under heavy AI agent output.

* **Bounded Memory:** Per-process `RingBuffer` capacity is strictly capped; no unbounded log accumulation.

* **Keyboard-First Shortcuts:**

  * `Alt+1..9` — Focus stacked process by position in Top Bar.

  * `Alt+D` — Slide down highest-priority process from `AttentionQueue`.

  * `Ctrl+Tab` — Cycle through stacked processes.

  * `Alt+R` — Restart currently focused stacked process.

  * `Alt+K` — Kill/dismiss currently focused stacked process.

  * `Esc` — Dismiss Slide-Down Overlay Drawer, Options Menu, or DSA Inspector.

  * `Ctrl+Enter` — Launch command directly into Top Process Stack Bar.

  * `Ctrl+N` / `Ctrl+P` — Cycle through fuzzy autocomplete suggestions.

  * `Ctrl+Shift+W` — Toggle Options / Saved Workspaces Menu.

  * `Ctrl+Shift+I` — Toggle Live DSA Inspector modal.

  * *(See `DEV-001`, `DEV-005` and `DEV-007` for the active `Ctrl`-based aliases, `Shift+Esc`, and `Shift+PageUp`/`Shift+PageDown`.)*

* **Local & Deterministic:** Zero external cloud dependencies; all state and configuration stored locally in the **data dir**. **[v2.3]** The data dir is `%APPDATA%/InTerm/` on Windows (unchanged from v1.x), `$XDG_CONFIG_HOME/InTerm/` (default `~/.config/InTerm/`) on Linux, and `~/Library/Application Support/InTerm/` on macOS.

* **[v2.3] Memory Safety:** `unsafe` Rust is confined to per-OS FFI modules (§2). Core crates (`interm-dsa`, `interm-core`, `interm-workspace`) contain none.

* **[v2.3] Efficiency:** On Windows, 2.0 must not regress against 1.1 in idle memory, idle CPU, or rendering throughput under heavy agent output. Each is measured with `scripts/ui-perf.ps1` or its successor at the Release Gate.

* **[v2.2] Agent Control Security:** The control channel accepts connections only from the current OS user, opens no network port, and enforces `FR-22` ownership rules server-side. Every control call is bounded (timeouts on `wait`, size caps on `output`).

* **[v2.2] Settings Compatibility:** Every release must load `settings.json`, `history.json` and `workspaces.json` written by the previous release without data loss. New fields default sensibly.

## 7. Project Structure & Implementation Milestones **[v2.3 revised]**

Target layout at the 2.0 cut. The v1.x Go tree (`main.go`, `internal/`, `cmd/`) stays on the port branch as the behavioral reference until the cut, then is removed.

```
interm/
├── Cargo.toml                    # [v2.3] Workspace manifest
├── crates/
│   ├── interm-dsa/src/           # Core Data Structures & Algorithms + unit tests (§4)
│   │   ├── process_stack.rs
│   │   ├── attention_queue.rs
│   │   ├── command_trie.rs
│   │   ├── ring_buffer.rs
│   │   ├── collision_guard.rs
│   │   ├── task_dag.rs
│   │   └── stats.rs
│   ├── interm-pty/               # portable-pty sessions, batcher, shell resolution, per-OS tree kill + ancestry
│   ├── interm-core/              # Orchestrator (v1.x manager): auto-stack, scanners, agent status, settings, history
│   ├── interm-workspace/         # Root detector, JSONC tasks.json parser, async Git status, JSON stores
│   ├── interm-control/           # Pipe/socket JSON-RPC server + client, caller identity, ownership rules (FR-22)
│   ├── interm-agentsetup/        # Agent registration (DEV-011)
│   ├── intermctl/                # Console companion: MCP stdio server + CLI (FR-22)
│   └── interm-app/               # Tauri 2 shell: window, backdrop, commands/events bridge, close intercept
├── build/                        # Icons (appicon.png, windows/icon.ico, macos/icon.icns), installer scripts
├── scripts/                      # dev.ps1 / dev.sh, release.ps1 (cargo-based)
└── frontend/                     # Unchanged UI; only src/api.ts adapts to Tauri invoke/listen
    ├── src/
    │   ├── api.ts                # Single backend adapter (Tauri)
    │   ├── terminalPool.ts       # Persistent xterm.js instance pool & DOM re-parenting
    │   ├── commandDock.ts        # Blended pinned command dock, ghost-text & fuzzy autocomplete popover, history nav
    │   ├── topBar.ts             # Liquid glass process stack pills, workspace tags, urgency badges, minimal controls
    │   ├── workspaceBar.ts       # Live Git badge, contextual quick-action chips, Options trigger
    │   ├── optionsMenu.ts        # Saved Workspaces (same/new window) & essential settings overlay
    │   ├── drawer.ts             # Slide-down glass overlay drawer + main-pane takeover (FR-20)
    │   └── statsModal.ts         # Read-only Live DSA Inspector modal (Ctrl+Shift+I)
    └── styles/
```

### Sequential Build Order for Coding Agent

1. **Milestone 1 (Core DSA):** Implement and unit-test all 6 modules in `/internal/dsa/` with live operation counters (including fuzzy subsequence/edit-distance fallback in `command_trie.go`).

2. **Milestone 2 (Core Terminal & Blended Dock):** Bootstrap Wails v3 with Windows translucent backdrop, frameless drag header, PowerShell ConPTY session, 16ms batched emitter, transparent `xterm.js` viewport, and the Blended Pinned Command Dock.

3. **Milestone 3 (Process Stack, Glass Drawer & Safe Exit):** Wire up the `1500ms` auto-stacking timer, Instant-Stack Keywords, `Ctrl+Enter`, `ProcessStack`, `RingBuffer`, `terminalPool.ts`, Top Process Stack Bar (with Persistent/Auto-Dismiss modes and Focus/Restart/Kill controls), Slide-Down Glass Drawer, clean Windows process-tree termination, and the Exit Confirmation Modal.

4. **Milestone 4 (AI Decisions, Collisions & Inspector):** Connect `AttentionQueue` (decision/port regex scanner + `Alt+D`), `CollisionGuard` (conflict toast), `CommandTrie` (exact prefix ghost-text + fuzzy suggestion popover + `history.json`), and the read-only `Ctrl+Shift+I` DSA Inspector modal.

5. **Milestone 5 (Workspace Intelligence, Bookmarks & Options):** Wire up `workspace/` (detector, `TaskDAG` `.vscode/tasks.json` runner + cycle detection, async Git status, `workspaces.json`, `settings.json`), dynamic task indexing into `CommandTrie`, the frosted-glass Options & Workspaces Menu (`Ctrl+Shift+W`, including opt-in New Window launch), and contextual quick-action chips (`code .`, `explorer .`, default task).

6. **[v2.2] Milestone 6 (v1.1: Pill Experience & Agent Integration):**
   * **6A:** dev build/relaunch tooling and app icon (§2); agent attention detection, blink and taskbar flash (`FR-6`); maximize-to-main-pane (`FR-20`), New-Pill View (`FR-21`) and stack-bar edge fades (§3.2).
   * **6B:** Agent Control Interface: named-pipe server, ownership rules, `intermctl` CLI, then the MCP server, registration UX and Claude Code attention hook (`FR-22`, `FR-6`).
   * **6C (always last):** design rework within the §3.1 constraints, after all 6A/6B features pass their gates.

7. **[v2.3] Milestone 7 (v2.0: Rust Parity Port, no new FRs):**
   * **S15:** Cargo workspace, Tauri 2 shell rendering one PTY on all three OSes, CI matrix, and three spikes: bundled ConPTY through `portable-pty`, OSC 7501 probe reply, window backdrop.
   * **S16:** `interm-dsa` (all six structures + counters, ported tests) and `interm-pty` (sessions, batcher, shell contract, tree kill, ancestry per OS).
   * **S17:** `interm-core` + frontend adapter: `FR-1`–`FR-11`, `FR-18`–`FR-21` on Windows, verified against the v1.1 fixtures.
   * **S18:** `interm-workspace`, `interm-control`, `intermctl` (CLI + MCP), `interm-agentsetup`: `FR-12`–`FR-17`, `FR-22`.
   * **S19:** Linux/macOS hardening of every FR, packaging (Inno Setup + zip, `.dmg`, `.AppImage`/`.deb`), Release Gate.
