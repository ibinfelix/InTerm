# Software Requirements Specification (SRS): InTerm (Integrated Terminal)

**Version:** 2.2 (v1.1 Release Revision) · **Status:** APPROVED BY DEVELOPER

**Target Platform:** Windows 10 / 11 (Standalone Compiled Executable)

**Architecture:** Go + Wails v3 + Windows ConPTY + `xterm.js`

### Revision History

| SRS Rev | App Release | Date | Changes |
| :---: | :---: | :---: | :--- |
| 2.1 | 1.0.0 | 2026-12-02 | Baseline: `FR-1`–`FR-17`, six `/internal/dsa/` modules, Milestones 1–5. |
| 2.2 | 1.1.0 | 2026-12-03 | **Added** `FR-18`–`FR-20` (promoted from `DEV-002`/`003`/`004`; `FR-20` revises drawer maximize per `BL-001`), `FR-21` New-Pill View (`BL-007`), `FR-22` Agent Control Interface (`BL-006`). **Revised** `FR-6` agent attention + taskbar flash (`BL-005`), `FR-17` new settings, §2 app icon + agent control channel (`BL-004`, `BL-006`), §3 stack-bar edge fades + design rework constraints (`BL-002`, `BL-003`), §6 NFRs, §7 structure + Milestone 6. |

> **Active deviations against this revision:** `DEV-001` (Ctrl-based primary hotkeys), `DEV-005` (TUI-safe `Esc` / `Shift+Esc`), `DEV-006` (Menu in Top Bar), `DEV-007` (main-pane scrollback sanitization). `DEV-002`/`003`/`004` are **superseded** by `FR-18`/`19`/`20`. See `docs/DEVIATIONS.md`.
>
> Text revised or added in v2.2 is marked **[v2.2]**.

## 1. Product Overview & Objective

### 1.1 Problem Statement

Integrated IDE terminals act as monolithic toggle boxes that force manual tab and split-pane juggling. Long-running local services (`node`, `dotnet`, build watchers) block the active command prompt, while interactive CLI AI agents (e.g., Claude Code, Cursor, Antigravity) frequently collide with already-running processes or bound ports without clear visibility or guardrails.

### 1.2 Solution

**InTerm** is a standalone, keyboard-first Windows desktop terminal workstation. Short-lived commands execute in a unified prompt with shared history; long-running services and interactive CLI AI agents automatically detach into a **Top Process Stack Bar**, freeing the prompt while surfacing agent decision prompts, errors, and port conflicts by urgency.

**[v2.2]** AI agents running inside InTerm can also **operate InTerm directly** through a local Agent Control Interface (`FR-22`). They discover already-running services and launch their own long-running tasks as visible InTerm pills instead of hidden background shells.

### 1.3 Academic & Evaluation Constraint (Data Structures & Algorithms)

All core state management must be implemented as clean, self-contained, unit-testable data structures inside `/internal/dsa/` (avoiding ad-hoc slices or opaque third-party wrappers for core logic). Every structure must track live operation counters and expose them via a built-in, read-only **DSA Inspector** (`Ctrl+Shift+I` or `:stats`) for practical evaluation.

## 2. Tech Stack & System Architecture

* **Distribution:** Standalone Windows `.exe` with zero runtime interpreter dependencies. **[v2.2]** It ships with a companion console executable, `intermctl.exe` (`FR-22`). It is required only for AI agent integration, and InTerm runs fully without it.

* **Application Framework:** **Go + Wails v3** using native Windows WebView2 (low RAM footprint, native OS translucency, hardware-accelerated CSS).

* **Window Configuration (Windows):**

  * `BackgroundType: application.BackgroundTypeTranslucent` (configurable in Options between Windows `Acrylic`, `Mica`, and `Solid Dark`).

  * `Frameless: true` with custom top-bar drag region (`app-region: drag`).

  * **[v2.2] App Identity:** The InTerm logo (a `>` chevron mark matching the dock's `❯` prompt) is embedded as a Windows icon resource in the `.exe`, so Explorer, shortcuts and pinned taskbar entries show it. It is also set as the runtime window/taskbar icon, so the taskbar and `Alt+Tab` show it. The default executable icon must never appear.

* **Terminal Emulation:**

  * **Backend:** Windows **ConPTY** (e.g., `github.com/UserExistsError/conpty`) for full interactive CLI support, ANSI/VT100 escape sequences, and AI agent TUIs.

  * **Frontend:** **`xterm.js`** (`@xterm/xterm` + `@xterm/addon-fit`) configured with `allowTransparency: true` and a transparent canvas background.

* **Frontend UI:** TypeScript + HTML + CSS (Vite/Wails template) using GPU-accelerated CSS transitions.

* **[v2.2] Agent Control Channel (`FR-22`):**

  * **Transport:** A Windows **named pipe** (`\\.\pipe\interm-<pid>`) created via `github.com/Microsoft/go-winio`. Its security descriptor grants access **only to the current user's SID** (and SYSTEM). Messages are line-delimited **JSON-RPC 2.0**. No TCP/HTTP port is opened.

  * **Agent Surface:** `intermctl.exe` runs as an **MCP server over stdio** (`intermctl mcp`, built with the official `github.com/modelcontextprotocol/go-sdk`) and as a plain CLI. It relays to the InTerm instance whose pipe address it inherits from the environment.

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

## 4. Core Data Structures & Algorithms (`/internal/dsa/`)

All six modules must include unit tests (`*_test.go`) and expose live instrumentation metrics (node counts, lookups, heapifies, evictions, and cycle checks) for the DSA Inspector.

| Module | Data Structure | Purpose in Application | Target Complexity |
| :--- | :--- | :--- | :--- |
| `process_stack.go` | **Doubly Linked List + Hash Map** (`ID -> *Node`) | Ordered top-bar process stack supporting instant lookup by ID/PID, clean removal on exit, ordered cycling/promotion, and **[v2.2]** relative repositioning for drag-reorder (`MoveRelative`, `FR-19`). | Insert / Delete / Lookup / Move: $O(1)$ |
| `attention_queue.go` | **Min-Heap (Priority Queue)** | Ranks active processes by urgency so items needing user input surface first: `1: CONFLICT`, `2: AWAITING_DECISION`, `3: ERROR`, `4: RUNNING`. | Push / Pop: $O(\log n)$, Peek: $O(1)$ |
| `command_trie.go` | **Trie (Prefix Tree) + Fuzzy Matcher** (Subsequence & Bounded Edit-Distance) | Unified command history and dynamic VS Code task autocomplete. Performs fast exact prefix lookups first, falling back to fuzzy subsequence/typo-tolerant matching ranked by match score and usage frequency. | Prefix: $O(L)$; Fuzzy Fallback: $O(N \cdot L)$ ($L$ = query length, $N$ = indexed commands) |
| `ring_buffer.go` | **Circular Ring Buffer** | Fixed-capacity per-process log buffer (default: 2,000 lines) keeping memory strictly bounded while enabling fast tailing and regex scanning. | Append / Read: $O(1)$ |
| `collision_guard.go` | **Hash Map / Set** | Tracks active `(working_dir, command_signature)` pairs and detected listening ports to flag conflicts before duplicate servers or agents collide. **[v2.2]** Also answers agent port lookups (`FR-22` `search`). | Check / Register: $O(1)$ |
| `task_dag.go` | **Directed Acyclic Graph (Adjacency List) + Topological Sort** | Resolves `.vscode/tasks.json` `dependsOn` chains into a valid execution order (Kahn's algorithm / DFS) and detects circular dependencies before execution. | Build / Sort: $O(V + E)$ |

**[v2.2]** New core state introduced by `FR-22` (e.g., pill ownership) is stored as process metadata managed through `ProcessStack`, not in ad-hoc collections. Agent control activity is reported in the DSA Inspector (`FR-11`).

## 5. Functional Requirements

### Shell & Command Input

* **FR-1: Default Shell Resolution**

  * Spawn **PowerShell** inside ConPTY by default: resolve `pwsh.exe` (PowerShell 7+) on `PATH`, falling back cleanly to Windows `powershell.exe` if `pwsh` is not installed.

* **FR-2: Blended Pinned Command Dock**

  * Capture user command input directly in the pinned bottom dock before dispatching to ConPTY.

  * Support standard line editing, `Up`/`Down` history traversal, inline ghost-text autocomplete for exact prefix matches (`Tab` or `Right Arrow` to accept), and a compact upward-expanding fuzzy suggestion popover (up to 5 ranked matches, navigable via `Ctrl+N`/`Ctrl+P` or arrow keys) when fuzzy matches are active.

  * Support `Enter` (run foreground with auto-stack timer) vs. `Ctrl+Enter` (launch directly into Top Process Stack Bar).

  * Keep the active prompt visually distinct from the `xterm.js` log stream above it without heavy floating glass chrome.

### Process Stack & AI Agent Management

* **FR-3: Auto-Detaching Process Stack & Instant-Stack Keywords**

  * Promote a running command to a glass pill in the Top Process Stack Bar and immediately free the prompt under any of three triggers:

    1. **Grace Period Timer:** Command remains running past the configurable timeout (default `1500ms`).

    2. **Instant-Stack Keywords (`0ms`):** Command matches a configurable list of long-running/agent prefixes (default: `claude`, `npm run dev`, `pnpm dev`, `dotnet watch`, `vite`, `uvicorn`).

    3. **Manual Backgrounding:** User submits the command with `Ctrl+Enter`.

  * Each stacked process owns a dedicated ConPTY and a persistent `xterm.js` instance re-parented into the Slide-Down Glass Drawer on focus so scrollback is never lost.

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

  * **[v2.2] Taskbar Flash:** When InTerm is not the foreground window and any pill enters `AWAITING_DECISION`, flash the InTerm taskbar button until InTerm is focused (`FlashWindowEx`, `FLASHW_TRAY | FLASHW_TIMERNOFG`). Configurable in Options (`flashTaskbarOnAttention`, default **on**).

  * Pressing `Alt+D` immediately slides down the Glass Overlay Drawer for the highest-priority process in the Min-Heap so the user can read full context and type directly into the agent's live PTY.

* **FR-7: Collision Guardrails**

  * Before spawning a command, query `CollisionGuard` for matching active `(working_dir, command_signature)` keys or conflicting listening ports.

  * On conflict, display a frosted-glass decision toast with three actions: **\[Focus Existing\]**, **\[Restart Existing\]**, or **\[Run Anyway\]**. **[v2.2]** For commands issued through the Agent Control Interface, the conflict is returned to the agent (`FR-22`) instead of showing a toast.

* **FR-8: Unified History & Fuzzy Autocomplete**

  * Insert all executed commands into `CommandTrie` and persist history locally to `%APPDATA%/InTerm/history.json`.

  * Dynamically index detected VS Code task labels (`task <label>`) into `CommandTrie`.

  * **Two-Stage Matching:**
    1. **Exact Prefix Match:** Query `CommandTrie` first and rank exact prefix matches highest (displayed as inline ghost-text).
    2. **Fuzzy Match Fallback:** When no exact prefix match is found—or to populate additional suggestions—run fuzzy matching combining **subsequence scoring** (e.g., `dnt wtch` $\rightarrow$ `dotnet watch`) and **bounded edit-distance** tolerance for typos (e.g., `gti st` $\rightarrow$ `git status`), highlighting matched characters in the suggestion popover and ranking results by `(match_score, usage_frequency)`.

* **FR-9: Clean Process-Tree Termination**

  * Killing a pill (`Alt+K`) or exiting InTerm must terminate the entire Windows process tree (via Windows Job Objects or `taskkill /PID <pid> /T /F`) so child `node`/`dotnet` servers do not remain orphaned.

* **FR-10: Safe Exit Confirmation Modal**

  * If the user attempts to close the InTerm window while one or more managed processes are still `RUNNING`, intercept the close event and display a frosted-glass confirmation modal: **\[Kill All & Exit\]** vs. **\[Cancel\]**. **[v2.2]** Agent-owned pills (`FR-22`) are included and labeled as such.

### Evaluation & Diagnostics

* **FR-11: Live DSA Inspector (Read-Only Dashboard)**

  * Pressing `Ctrl+Shift+I` (or typing `:stats`) toggles a frosted-glass diagnostic modal displaying live read-only metrics from all six `/internal/dsa/` modules:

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

    * **Open in File Explorer (`explorer .`)** — always available for the active `cwd`.

    * **Default Build / Dev Task** — shown when `.vscode/tasks.json` defines a `group.isDefault: true` task.

* **FR-16: Saved Workspace Bookmarks & Switching**

  * Allow users to bookmark the current `cwd` (or pick a folder via native Windows directory picker) as a named workspace, persisted to `%APPDATA%/InTerm/workspaces.json` (`name`, `path`, `last_opened`).

  * Selecting a bookmarked workspace switches the main prompt's `cwd` to that directory and immediately refreshes workspace detection (FR-12), VS Code tasks (FR-13), and Git status (FR-14), while **keeping all currently running pills** in the Top Bar tagged with their originating workspace name.

  * Provide an opt-in **"Open in New Window"** action next to each bookmark that spawns a separate InTerm instance initialized at that directory.

* **FR-17: Essential Options Menu** **[v2.2 revised]**

  * Accessible via the workspace strip menu icon or `Ctrl+Shift+W`, rendered as a frosted-glass overlay containing:

    * **Saved Workspaces:** List of bookmarks with Open, Open in New Window, Bookmark Current Directory, Rename, and Remove actions.

    * **Auto-Exit Pill Mode:** Toggle between *Persistent (Default)* and *Auto-Dismiss Clean Exits*.

    * **Auto-Stack Timeout:** Numeric input in milliseconds (default `1500ms`).

    * **Instant-Stack Keywords:** Editable tag/list of command prefixes that stack at `0ms`.

    * **Window Backdrop:** Selector for `Acrylic`, `Mica`, or `Solid Dark`.

    * **[v2.2] Theme:** Light (default) / Dark (`FR-20`).

    * **[v2.2] New-Pill View:** *Maximize (Default)* / *Minimized* (`FR-21`).

    * **[v2.2] Flash Taskbar on Attention:** on/off, default on (`FR-6`).

    * **[v2.2] AI Agents:** Copyable MCP registration commands and agent instruction snippet (`FR-22`).

  * Persist all settings to `%APPDATA%/InTerm/settings.json`. **[v2.2]** New fields must have defaults, so a v1.0 `settings.json` loads without loss.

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

  * **Themes:** Light (default, Tokyo Night Light palette) and Dark, switchable live and persisted to `settings.json` (`theme`). Synced with Windows `DWMWA_USE_IMMERSIVE_DARK_MODE` and with matching `xterm.js` ANSI palettes. Terminal backgrounds stay fully transparent.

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

  * **Discovery:** Every ConPTY InTerm spawns receives `INTERM=1`, `INTERM_PIPE=<pipe address>`, and `INTERM_PROCESS_ID=<pill id>` in its environment.

  * **Caller Identity:** For each pipe connection, InTerm resolves the client process ID and identifies the calling pill by **Job Object membership** (the per-pill job from `FR-9`). Environment variables are only hints. Callers outside any InTerm pill get read-only access.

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

* **Batched PTY Streaming:** Batch ConPTY `stdout`/`stderr` chunks on the Go backend (16ms ticker or 4KB threshold) before emitting Wails events to the frontend to maintain 60 FPS rendering under heavy AI agent output.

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

* **Local & Deterministic:** Zero external cloud dependencies; all state and configuration stored locally under `%APPDATA%/InTerm/`.

* **[v2.2] Agent Control Security:** The control channel accepts connections only from the current Windows user, opens no network port, and enforces `FR-22` ownership rules server-side. Every control call is bounded (timeouts on `wait`, size caps on `output`).

* **[v2.2] Settings Compatibility:** Every release must load `settings.json`, `history.json` and `workspaces.json` written by the previous release without data loss. New fields default sensibly.

## 7. Project Structure & Implementation Milestones

```
interm/
├── main.go                       # Wails v3 bootstrap + Windows translucent frameless window + close intercept
├── rsrc_windows_amd64.syso       # [v2.2] Embedded Windows icon resource (generated)
├── build/                        # [v2.2] appicon.png + windows/icon.ico (logo sources)
├── .vscode/tasks.json            # [v2.2] Dev build & relaunch tasks (InTerm.dev.exe), tooling only
├── cmd/
│   └── intermctl/                # [v2.2] Console companion: MCP stdio server + CLI (FR-22)
├── internal/
│   ├── dsa/                      # Core Data Structures & Algorithms + unit tests
│   │   ├── process_stack.go
│   │   ├── attention_queue.go
│   │   ├── command_trie.go
│   │   ├── ring_buffer.go
│   │   ├── collision_guard.go
│   │   └── task_dag.go
│   ├── pty/                      # Windows ConPTY wrapper (pwsh/powershell), 16ms batched emitter, process-tree killer
│   ├── workspace/                # Root detector, JSONC tasks.json parser, async Git status, bookmarks & settings store
│   ├── control/                  # [v2.2] Named-pipe JSON-RPC server, caller identity, ownership rules (FR-22)
│   └── manager/                  # Orchestrates DSA modules, auto-stack timer, instant-stack keywords, decision/port scanner
└── frontend/
    ├── src/
    │   ├── terminalPool.ts       # Persistent xterm.js instance pool & DOM re-parenting
    │   ├── commandDock.ts        # Blended pinned command dock, ghost-text & fuzzy autocomplete popover, history nav
    │   ├── topBar.ts             # Liquid glass process stack pills, workspace tags, urgency badges, minimal controls
    │   ├── workspaceBar.ts       # Live Git badge, contextual quick-action chips, Options trigger
    │   ├── optionsMenu.ts        # Saved Workspaces (same/new window) & essential settings overlay
    │   ├── drawer.ts             # Slide-down glass overlay drawer + main-pane takeover (FR-20)
    │   └── statsModal.ts         # Read-only Live DSA Inspector modal (Ctrl+Shift+I)
    └── styles/
        └── glass.css             # Liquid glass tokens, blended dock styles, backdrop blur layers, 60 FPS animations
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
