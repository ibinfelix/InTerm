# InTerm — Release & Sprint Plan, v1.1.0 (frozen)

> **Frozen 2026-12-15.** Milestone 6 (Sprint 9–14) as planned and delivered for v1.1.0. Active planning continues in [../SPRINTS.md](../SPRINTS.md).

> **Authoritative Spec:** latest `docs/SRS_Interm_v2.x.md`. The current file is [`SRS_Interm_v2.2.md`](../SRS_Interm_v2.2.md) (approved 2026-12-03, v1.1). [`SRS_Interm_v2.1.md`](../SRS_Interm_v2.1.md) is the frozen v1.0 baseline.
> **Backlog:** [`docs/BACKLOG.md`](../BACKLOG.md) · **Deviations:** [`docs/DEVIATIONS.md`](../DEVIATIONS.md) · **Audit Trail:** [`CHANGELOG.md`](../../CHANGELOG.md) · **Agent Guidelines:** [`AGENTS.md`](../../AGENTS.md)
> **v1.0 detailed sprint plan (Sprint 0–8, frozen):** [`docs/archive/SPRINTS_v1.0.md`](./SPRINTS_v1.0.md)

---

## 1. Release Map

IDs are **global and never restart**. Each minor release maps to one milestone. A large release may be split into `MnA`/`MnB`.

| Release | Status | SRS Rev | Milestone(s) | Sprints | Fix Stages | New FRs | Git Tag |
| :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **1.0.0** | Released | v2.1 | M1–M5 | S0–S8 | FS0–FS5 | FR-1–FR-17 | `v1.0.0` (`79564d6`) |
| **1.1.0** | Released 2026-12-07 *(user tests: `docs/USER_TESTS_1.1.0.md`)* | v2.2 *(approved)* | M6 (A/B/C) | S9–S14 | FS6 *(carried over)*, FS7+ | FR-18–FR-22 | — |

### Versioning Rules (SemVer)
| Change | Bump |
| :--- | :--- |
| New FRs / user-visible features | **minor** (`1.1.0`, `1.2.0`) |
| Fix stages only (bugs, polish, no new FRs) | **patch** (`1.1.1`) |
| Breaking change to `%APPDATA%/InTerm/*.json` formats or SRS architecture | **major** (`2.0.0`) |

---

## 2. v1.x Release Workflow

```mermaid
flowchart LR
    A["Idea → BACKLOG.md (BL-xxx)"] --> B["Approve for release"]
    B --> C["SRS v2.x revision: add FR-xx"]
    C --> D["Plan Milestone + Sprints here"]
    D --> E["Sprint loop (gate per sprint)"]
    E --> F["Release Gate"]
    F --> G["Cut: CHANGELOG [X.Y.Z] + version bump + git tag"]
```

1. **Plan:** Pick `BL-xxx` items, write them into the next SRS revision as `FR-18+` (with a Revision History row), then add the milestone and its sprints in §3 below.
2. **Branch (optional, solo dev):** Use `release/1.1` off `main`, with per-sprint branches `s9-<slug>` merged when their exit gate passes.
3. **Sprint loop:** Pre-flight read (SRS, SPRINTS, CHANGELOG, DEVIATIONS, BACKLOG) → implement → exit gate → `CHANGELOG.md` → tracker (§4) → commit.
4. **Release Gate (every release):**
   - `go test -v -race -count=1 ./internal/...` passes 100%.
   - `npm run build` is clean, and the release `.exe` builds.
   - **Regression smoke pass** of `FR-1`–`FR-17`, all FRs added since, and all active `DEV-xxx` behaviors.
   - **Migration check:** `settings.json`, `history.json` and `workspaces.json` from the previous release load without loss.
5. **Cut:** Rename `[Unreleased]` → `## [X.Y.Z] - YYYY-MM-DD`, bump the version (`frontend/package.json`), commit `chore(release): vX.Y.Z`, and run `git tag -a vX.Y.Z`.
6. **Hotfix:** Branch `hotfix/X.Y.Z` from the tag → `FSn` → `[X.Y.Z]` changelog section → tag → merge back into `main`.

### Universal Definition of Done (unchanged from v1.0, extended)
1. **Spec Fidelity:** No feature without an `FR-xx` in the current SRS revision, and no silent drops of existing FRs.
2. **Hard DSA Rule:** Core state lives in `internal/dsa/`, built from scratch, with live `FR-11` counters.
3. **Deviation Discipline:** `DEV-008+` is reserved for genuine divergences from the current SRS. New features go through BACKLOG → SRS instead.
4. **Verification Before Claim:** The exit gate passes locally.
5. **Audit Trail:** `CHANGELOG.md` uses tag order `[Milestone|FS][Sprint][FR/DEV/BL]`, and the tracker in §4 is updated.

---

## 3. Active Milestone

### Milestone 6 — v1.1.0 "Pill Experience & Agent Integration"

- **Release:** 1.1.0 · **SRS:** [v2.2](../SRS_Interm_v2.2.md) (approved 2026-12-03)
- **Backlog:** `BL-001`–`BL-008` ([`BACKLOG.md`](../BACKLOG.md)) · **Carried over:** `FS6`
- **Parts:** `M6A` Foundations & pill UX (S9–S11) · `M6B` Agent integration (S12–S13) · `M6C` Design rework (S14, always last)
- **Batch intake:** New bugs, fixes or features that arrive between sprints follow [`BACKLOG.md` → Batch Intake](../BACKLOG.md). Unstarted sprints may be renumbered or re-scoped at a sprint boundary. Started or finished sprints never are.

#### SRS v2.2 Mapping (approved)
| SRS v2.2 item | Source | Sprint |
| :--- | :--- | :---: |
| **FR-18** `@` output tagging, path completion, floating Workspaces bubbles | `DEV-002` promoted (no code change) | — |
| **FR-19** Pill drag-reorder, right-click close, activity auto-promotion | `DEV-003` promoted (no code change) | — |
| **FR-20** Light/Dark themes, drawer resize, **maximize = main-pane takeover** | `DEV-004` promoted + `BL-001` revision | S11 |
| **FR-21** New-pill auto-maximize (setting, default on) | `BL-007` | S11 |
| **FR-22** Agent Control Interface (agents run tasks as InTerm pills) | `BL-006` | S12–S13 |
| **FR-6** *(revised)* Agent-TUI attention detection + blinking pill | `BL-005` | S10 |
| **§2** *(revised)* App/taskbar icon | `BL-004` | S9 |
| **§3.1–3.2** *(revised)* Stack-bar edge fades, reworked design tokens | `BL-002`, `BL-003` | S11, S14 |
| *(no SRS entry: Tooling)* Dev build & relaunch tasks | `BL-008` | S9 |

```mermaid
flowchart LR
    S9["S9 Dev loop + Icon"] --> S10["S10 Agent attention"] --> S11["S11 Pill presentation"]
    S11 --> S12["S12 Agent control core"] --> S13["S13 Agent adoption (MCP)"] --> S14["S14 UI rework (last)"] --> R["v1.1.0 Release Gate"]
```

---

### Sprint 9 — M6A: Dev Loop & App Identity
- **SRS Coverage:** §2 (revised, icon) · Tooling
- **Backlog Items:** `BL-008`, `BL-004`
- **Why first:** A one-key rebuild/relaunch loop speeds up every later sprint, and AI agents can use it too.

#### Ordered Deliverables
0. **SRS v2.2 draft** (`docs/SRS_Interm_v2.2.md`, **done: approved 2026-12-03**): copy v2.1, add a Revision History table, and add the FR-18–FR-22 / revised items from the mapping above. The developer approves it before Sprint 10 starts.
1. **`.vscode/tasks.json`** (`BL-008`), with every step in PowerShell:
   - `InTerm: Stop Dev`: `Stop-Process -Name InTerm.dev -Force -ErrorAction SilentlyContinue`. It touches **only** `InTerm.dev.exe` and never the stable `InTerm.exe`.
   - `InTerm: Build Frontend`: `npm run build` in `frontend/`.
   - `InTerm: Build Dev` (default build task): `dependsOn` *Stop Dev → Build Frontend* (`dependsOrder: "sequence"`), then `go build -ldflags="-H windowsgui" -o build\bin\InTerm.dev.exe .` (with `C:\Program Files\Go\bin` on PATH).
   - `InTerm: Run Dev`: `dependsOn` *Build Dev*, then `Start-Process build\bin\InTerm.dev.exe -ArgumentList '--cwd','${workspaceFolder}'` (detached, so the task finishes).
   - `InTerm: Dev (Hot UI)`: background `npm run dev`, then launch `InTerm.dev.exe` with `FRONTEND_DEVSERVER_URL=http://localhost:5173` for CSS/TS hot reload without rebuilding.
   - Add a short "Dev loop" note to `AGENTS.md` §4 so agents use `InTerm: Run Dev` after code changes.
2. **Logo assets** (`BL-004`): a `>` chevron mark that matches the dock's `❯` prompt. Save it as `build/appicon.png` (1024²) and a multi-size `build/windows/icon.ico` (16/24/32/48/64/256). Show the developer a preview before committing to the design.
3. **Exe icon resource:** generate a Windows resource `.syso` at the repo root (`wails3 generate syso`, or `go-winres` if the Wails CLI lacks it) so Explorer, pinned taskbar entries and shortcuts show the logo.
4. **Runtime window/taskbar icon:** embed the PNG/ICO and pass it through the Wails v3 application/window icon option (check the exact v3.1 field name). Don't touch the `backdrop_windows.go` guardrails.

#### Technical Notes
- InTerm parses `.vscode/tasks.json` itself (FR-13), so these tasks also appear in InTerm's `Tasks (N)` popover, which makes a useful dogfood check. Running `InTerm: Run Dev` **from inside `InTerm.dev.exe`** would kill its own host, so run it from VS Code or the stable `InTerm.exe`.
- `*.exe` and `build/bin/` are already git-ignored. The generated `.syso` **is** committed.

#### Exit Gate
- `InTerm: Run Dev` closes a running `InTerm.dev.exe`, rebuilds, and relaunches it while a stable `InTerm.exe` keeps running untouched.
- The hot UI task reflects a CSS edit live.
- The logo shows in the taskbar, Alt+Tab, Explorer, and when pinned. Acrylic/Mica translucency is unchanged.
- `go test -v -race -count=1 ./internal/...` passes. `CHANGELOG.md` gets `[M6][S9][BL-008]` and `[M6][S9][BL-004]` entries.

---

### Sprint 10 — M6A: AI Agent Attention Signals
- **SRS Coverage:** FR-6 (revised)
- **Backlog Items:** `BL-005`
- **Current state:** `internal/manager/scanner.go` matches `decisionRegex` against the **last 4 non-empty ANSI-stripped `RingBuffer` lines**, plus an idle-after-`?` heuristic. `topBar.ts` applies `.pulse-decision` (amber, `glass.css`) only while `RUNNING` + `AWAITING_DECISION`.
- **Likely root cause (to confirm):** Claude Code and Antigravity are full-screen TUI renderers that redraw with cursor movement. The ring lines are fragments, and the last 4 lines are footer/status text (e.g. "esc to cancel"), not the question. Their prompts are numbered menus (`❯ 1. Yes`), not `[y/N]`.

- **Findings (2026-12-03, recorded captures):** neither agent emits BEL/OSC 9/OSC 777 in InTerm. Both implement **OSC 7501 Program Status** but only report after the terminal answers their `OSC 7501 ; ?` probe, and the Windows built-in ConPTY drops OSC replies on input. Resolved by `DEV-008` (approved by the developer): OSC 7501 as the primary signal, a bundled Microsoft ConPTY with inbox fallback, and `AGY_CLI_OSC7501=on`. The rendered-TUI-tail pattern layer below is dropped in favor of OSC 7501 (approved by the developer at the S10 gate, 2026-12-03). The manual gate checks 1–6 passed on 2026-12-03.

#### Ordered Deliverables
1. **Capture real fixtures:** add a debug-only env var (`INTERM_CAPTURE_DIR`) that dumps raw per-pill PTY bytes. Record Claude Code and Antigravity at a permission prompt, a free-text question, and idle-after-reply, and save them to `internal/manager/testdata/agents/*.raw`.
2. **Layered detection in `scanner.go`:**
   - **Terminal notification signals** in the raw stream: a standalone `BEL` (`\x07` that isn't an OSC terminator), `OSC 9` (`\x1b]9;…\x07`) and `OSC 777;notify`. Agents emit these when they want attention (e.g. Claude Code's terminal-bell notification channel). This is the most generic signal.
   - **Agent prompt patterns** derived from the fixtures (numbered choice menus, "Do you want to …", "Allow … ?"), scanned over a wider rendered tail window instead of 4 lines.
   - **Clearing:** drop `AWAITING_DECISION` once the user writes to that pill's PTY, or once new non-prompt output follows. This prevents stale blinking.
3. **Blink UI** (`topBar.ts`, `glass.css`): a distinct, stronger blink for `AWAITING_DECISION` (status dot + pill border), visible whether or not the drawer is open on another pill. It stops when the user focuses that pill and sends input. Patch in place (guardrail 4).
4. **Taskbar flash (D1):** when InTerm is unfocused and any pill enters `AWAITING_DECISION`, flash the taskbar button (`user32!FlashWindowEx`, `FLASHW_TRAY | FLASHW_TIMERNOFG`, so it stops when InTerm is focused). Controlled by a new `settings.json` field `flashTaskbarOnAttention` (default `true`) with an Options Menu toggle.

#### Exit Gate
- Fixture-driven table tests pass for both agents, with **no false positives** on `npm run dev` / `vite` / `go test` log fixtures. *(S10/DEV-008: agent fixtures are recorded on the bundled-ConPTY build at the gate; synthetic OSC 7501 / BEL / OSC 9 / OSC 777 tables already cover the scanner.)*
- `DEV-008` regression: pills, auto-stacking, instant-stack keywords, main-pane scrollback and pager behavior (Guardrail 2) and FR-9 kill/restart behave as before on the bundled ConPTY.
- Manually: Claude Code and Antigravity, each in a pill with the drawer closed, blink at a permission prompt. With InTerm unfocused, the taskbar button flashes. `Ctrl+Shift+D` opens the blinking pill. Answering stops the blink.
- `CHANGELOG.md` gets `[M6][S10][BL-005][FR-6]`.

---

### Sprint 11 — M6A: Pill Presentation
- **SRS Coverage:** FR-20, FR-21, §3.2
- **Backlog Items:** `BL-001` → `BL-007` (depends on BL-001), `BL-002`
- **Current state:** `drawer.ts` `setMaximized()` toggles `.glass-drawer.maximized`, which only stretches the overlay to 100% height. `main.ts` handles `process:added` (rollback, then `pool.ensure`, then `topBar.upsert`). `.process-pills` is a `flex` + `overflow-x: auto` track.

#### Ordered Deliverables
1. **Maximize = main-pane takeover** (`BL-001`; `drawer.ts`, `terminalPool.ts`, `main.ts`, `index.html`, `glass.css`):
   - Maximize re-parents the pill's persistent xterm into the main terminal container (`terminalPool` mount), using the existing `fitAddon.fit()` + PTY resize sync. The main xterm is hidden but **not disposed** and keeps receiving output.
   - A slim takeover header (pill label, status, Minimize) replaces the drawer chrome.
   - Minimize / `Shift+Esc` / clicking the pill moves the xterm back to the drawer and restores the main terminal. Submitting from the dock restores main first, which keeps the FS5 behavior.
   - Keep `suppressPromoteUntil` so the resize repaints don't falsely promote the pill.
2. **New-pill view (`BL-007`, D2):** a new `settings.json` field `newPillView` with an Options Menu selector:
   - **`maximize` (default):** every new pill the user creates opens maximized in the main pane. This covers `Ctrl+Enter`, instant-stack keywords, `promotedFromMain` timer promotions (output stays visually in place), and single task launches.
   - **`minimized`:** new pills stay in the stack bar, **except** commands matching the user's Instant-Stack Keywords list (e.g. `claude`, `npm run dev`). Those still open maximized.
   - **Never auto-maximized, in either mode:** pills restored at startup, extra children of a `TaskDAG` batch (only the first pill of the batch maximizes), and **pills started by AI agents** through FR-22. Agent pills appear in the stack bar with a brief blink so the user's view of the agent isn't interrupted.
   - **Focus (confirmed 2026-12-03):** the maximized pill takes keyboard focus because it owns the main frame. Clicking or typing in the dock restores the main terminal. Closing a modal or popover (Options, Inspector, exit dialog, collision toast) returns focus to the maximized pill instead of the dock.
   - **Minimize (confirmed 2026-12-03):** the Minimize control, `Shift+Esc` and clicking the pill all do the same thing: hide the pill and restore the main terminal. Switching pills (`Ctrl+Tab`, `Ctrl+1..9`) while maximized keeps the main-pane view.
   - **Agent-pill blink (confirmed 2026-12-03):** deferred to Sprint 12 with FR-22. S11 already reserves an agent origin that never auto-maximizes.
3. **Stack-bar edge fades** (`BL-002`; `topBar.ts`, `glass.css`): a `mask-image` linear gradient on `.process-pills`, driven by `.fade-left` / `.fade-right` classes. Recompute on `scroll`, `ResizeObserver`, pill add/remove and reorder:
   - left fade when `scrollLeft > 0`
   - right fade when `scrollLeft + clientWidth < scrollWidth - 1`
   - no fades when nothing overflows

   Drag-reorder must keep working.

#### Exit Gate
- Maximizing a pill shows its terminal in the main pane with full interactive I/O. Minimizing restores the main terminal with its scrollback intact. No false pill promotions.
- New pills open maximized by default. In `minimized` mode only instant-stack keyword commands maximize, and the setting persists. Agent-started pills and task batches never take over the screen.
- With 1 pill there are no fades. With overflow, scrolling fades only the side that has more pills.
- `CHANGELOG.md` gets `[M6][S11][BL-001][FR-20]`, `[M6][S11][BL-007][FR-21]` and `[M6][S11][BL-002]`.

---

### Sprint 12 — M6B: Agent Control Interface (Core)
- **SRS Coverage:** FR-22
- **Backlog Items:** `BL-006` (part 1)

#### Architecture (researched D3/D5 proposal, see "Agent Integration Research" below)
```
Claude Code / Antigravity CLI (running inside an InTerm pill)
   │ MCP over stdio (agent spawns `intermctl mcp` itself)
   ▼
intermctl.exe  (small console exe; inherits INTERM_PIPE + INTERM_PROCESS_ID from the pill)
   │ JSON-RPC 2.0, line-delimited, over a Windows named pipe (current-user DACL)
   ▼
InTerm.exe  internal/control/ server → Manager (ProcessStack, RingBuffer, CollisionGuard)
```

#### Ordered Deliverables
1. **Control server** (`internal/control/`): listens on the named pipe `\\.\pipe\interm-<pid>` via `github.com/Microsoft/go-winio` `ListenPipe`. The security descriptor grants access **only to the current user's SID** (and SYSTEM). It speaks line-delimited JSON-RPC 2.0. No TCP port is opened.
2. **Discovery:** inject `INTERM=1`, `INTERM_PIPE` and `INTERM_PROCESS_ID=<pill id>` into the environment of every ConPTY InTerm spawns (`pty.Options.Env`).
3. **Caller identity:** each connection resolves the client PID (`GetNamedPipeClientProcessId`) and checks which pill's **Job Object** contains it (`IsProcessInJob`). Every pill already has one from FR-9. This identifies the calling pill reliably, so ownership can't be faked by setting env vars. `INTERM_PROCESS_ID` is only a hint.
4. **Methods and permissions (D4):**
   | Method | Who may call it | Purpose |
   | :--- | :--- | :--- |
   | `list`, `status {id}` | any pill | Pills with command, label, cwd, workspace, status, exit code, port, owner |
   | `search {query, status?, port?, cwd?}` | any pill | Find existing pills by command/label/cwd/workspace/port (e.g. "is the dotnet API already running?"). Uses `ProcessStack` traversal and `CollisionGuard` port lookups. |
   | `output {id, lines}` | any pill | ANSI-stripped `RingBuffer` tail |
   | `wait {id, until: exit\|port\|pattern, timeoutMs}` | any pill | Block until ready or finished |
   | `run {command, cwd?, label?}` | any pill | Start a pill **owned by the caller**. A `CollisionGuard` conflict comes back as an error that includes the existing pill's id, rather than showing a toast. |
   | `input {id, text}`, `kill {id}`, `restart {id}` | **owner only** | Type into, terminate (FR-9 tree kill), or restart pills the caller created |
5. **Ownership state:** add an `OwnerID` field to the process metadata. Inspector counters cover control calls, denied calls, and agent-owned pills (FR-11).
6. **`intermctl.exe`** (`cmd/intermctl/`, console subsystem, because the GUI exe can't use stdout): `intermctl list|search|status|output|wait|run|input|kill|restart`, with JSON output via `--json`. Built next to `InTerm.exe`.
7. **UI:** agent-owned pills show an "agent" badge and their owner pill. Per D2, they **never take over the screen**. They appear in the stack bar with a brief blink.

#### Exit Gate
- From a `pwsh` pill: `intermctl run "dotnet watch"` creates an agent-owned pill, and `intermctl search dotnet` finds it. `intermctl wait --until port`, `output` and `kill` work.
- `input`, `kill` and `restart` against a pill the caller didn't create are **denied**.
- A process outside InTerm's job objects, or another Windows user, can't control pills.
- Manager/control tests use `t.TempDir()` stores (guardrail 3). `CHANGELOG.md` gets `[M6][S12][BL-006][FR-22]`.

---

### Sprint 13 — M6B: Agent Adoption (MCP, Instructions, Attention Hook)
- **SRS Coverage:** FR-22, FR-6 (revised)
- **Backlog Items:** `BL-006` (part 2), `BL-005` (enhancement)

#### Ordered Deliverables
1. **MCP stdio server `intermctl mcp`**, built with the official Go MCP SDK (`github.com/modelcontextprotocol/go-sdk`). It exposes the S12 methods as tools: `list_pills`, `search_pills`, `pill_status`, `read_pill_output`, `wait_for_pill`, `run_in_pill`, `send_pill_input`, `kill_pill`, `restart_pill`. Tool descriptions tell the agent to **search before starting** a server.
2. **Registration** (one-time, user-level, so it works in every repo):
   - Claude Code: `claude mcp add --scope user interm -- intermctl mcp`
   - Antigravity CLI: `agy mcp add …`, or an entry in its `mcp_config.json`
   - The static command works in every InTerm instance because the pipe address comes from the inherited env vars. Outside InTerm, the tools answer "not running inside InTerm".
3. **Options Menu → "AI Agents" section:** copy buttons for both registration commands and for an `AGENTS.md` / `CLAUDE.md` snippet ("for dev servers, watchers and long test runs, use the InTerm tools instead of background shells; search first"). InTerm **never edits the user's repos or agent configs by itself**.
4. **Attention hook (BL-005 enhancement):** `intermctl attention [--clear]` marks the calling pill `AWAITING_DECISION` directly. Offer a copyable Claude Code `Notification` hook (`permission_prompt` / `idle_prompt` matchers → `intermctl attention`). This gives an exact signal instead of the S10 screen heuristics, which stay as the fallback for agents without hooks.
5. **Edge cases:** if the agent's pill exits, its pills stay (ownership falls back to the user). If InTerm isn't reachable, return a clear error. Safe Exit (FR-10) lists agent-owned pills.

#### Exit Gate
- Claude Code and Antigravity, each inside an InTerm pill:
  - find an already-running dev server instead of starting a duplicate
  - start a new one as a non-intrusive pill
  - read its output, type into it, and stop it
  - are denied when they target a user-created pill
- The Claude Code Notification hook makes the agent's pill blink immediately at a permission prompt.
- `CHANGELOG.md` gets `[M6][S13][BL-006][FR-22]` and `[M6][S13][BL-005][FR-6]`.

#### Outcome (gate passed 2026-12-05)
- **Deliverable 3 changed (`DEV-011`, developer request):** InTerm offers to connect the agents itself, through a first-launch toast and Options → AI Agents → Set up / Remove. Copy buttons remain as the manual path. Repos are still never edited.
- **Gate finding:** after a denied kill, an agent suggested `Stop-Process`. Reads now hide PIDs of pills the caller didn't start, and denials and instructions tell the agent to ask the user instead.
- **Additions from gate feedback:** `run_in_pill` `wait_until` (start and wait in one call); instructions say when to use pills versus the agent's own shell.

---

### Sprint 14 — M6C: UI Design Rework (always last)
- **SRS Coverage:** §3.1–3.2 (revised)
- **Backlog Items:** `BL-003`
- **Prerequisites:** S9–S13 gated **and** a full manual smoke test of v1.1 features, because the rework restyles surfaces that must already be functionally final.

#### Ordered Deliverables
1. **Audit:** screenshot every surface in light and dark mode: top bar and pills, drawer and takeover, dock and popovers, workspace strip and bubbles, Options Menu, modals, toasts, DSA Inspector. List the "AI-slop" tells: unicode glyphs used as icons (`⤢`, `×`, `⋯`), glow and gradient overuse, inconsistent radii and spacing, decorative pulses, verbose labels, inline `style=` attributes (e.g. in `optionsMenu.ts`).
2. **Design tokens** (`glass.css :root`): a spacing scale, radius scale, type scale, two elevation levels, one accent, and a consistent SVG icon set. Agree on these with the developer before applying them.
3. **Restyle surface by surface**, keeping the Acrylic + glass identity and every translucency guardrail (`#00000000` xterm backgrounds, backdrop code untouched) and in-place DOM patching. Use the `ui-taste` / `frontend-design` skills during execution. Split into S14a (tokens + chrome) and S14b (overlays) if it gets large.

#### Exit Gate
- Before/after screenshots for every surface, and **developer sign-off** (the gate is subjective by nature).
- Keyboard flows for FR-1–FR-22 are unchanged, in a full regression smoke pass.
- `CHANGELOG.md` gets `[M6][S14][BL-003]`.

---

### Decisions (resolved 2026-12-03)
| # | Sprint | Decision |
| :---: | :---: | :--- |
| D1 | S10 | **Yes:** flash the taskbar button when an agent needs input and InTerm is unfocused (setting, default on). |
| D2 | S11 | **Maximize all new pills by default.** The alternative `minimized` mode still maximizes Instant-Stack Keyword commands. Agent-started pills never take over the screen. |
| D3 | S12 | **Windows named pipe** (current-user DACL) carrying JSON-RPC 2.0, with caller identity verified through pill Job Objects. See research below. |
| D4 | S12 | **Read, search and wait on any pill. Type into, kill and restart only pills the caller created.** |
| D5 | S13 | **MCP over stdio** via `intermctl mcp` (primary, works in Claude Code and Antigravity CLI), plus the `intermctl` CLI (fallback and scripts), plus an optional Claude Code Notification hook for attention. |

### Agent Integration Research (basis for D3/D5)
- **Agent surface: MCP over stdio.** Both target agents support MCP: Claude Code via `claude mcp add` with `local`/`user`/`project` scopes, and Antigravity CLI via `agy mcp add` / `mcp_config.json`. MCP has two transports, stdio and Streamable HTTP (SSE is deprecated). **Stdio is preferred** for three reasons:
  - the registration is one static command (`intermctl mcp`) that never changes between InTerm launches
  - InTerm opens no network port, so it needs no auth tokens and has no localhost/DNS-rebinding exposure
  - the agent spawns the relay as its own child, which inherits the pill's environment, so it automatically finds the right InTerm instance
  An HTTP MCP endpoint would need a per-launch port and token written into every agent's config.
- **Relay transport: named pipe.** Named pipes are the Windows-native local IPC for this pattern (Docker and BuildKit use go-winio pipes with SDDL ACLs), and they can be locked to a single user SID. Localhost TCP is reachable by any local process and by browsers, so it would need tokens. AF_UNIX sockets work on modern Windows but have less established ACL tooling in Go.
- **Precedent:** terminals already expose remote control this way. kitty exports a socket address through `KITTY_LISTEN_ON` with scoped permissions, which is the same "env var points to a local control socket" pattern used here.
- **Attention signal:** Claude Code's `Notification` hook exposes `permission_prompt` and `idle_prompt` matchers. That's an exact attention signal, used in S13 on top of the S10 heuristics.
- **Dependencies to add (S12–S13):** `github.com/Microsoft/go-winio` (pipe) and `github.com/modelcontextprotocol/go-sdk` (MCP). Neither is a data-structure library, so the Hard DSA Rule is unaffected. Pin versions at sprint start.

<!-- Sprint template — copy per sprint:
### Sprint N — Milestone 6X: <Title>
- **Milestone:** M6 (Part X of Y)
- **SRS Coverage:** FR-xx, FR-yy
- **Backlog Items:** BL-xxx
- **Prerequisites:** Sprint N-1 passed.

#### Ordered Deliverables
1. **<file/module>** — <what>

#### Technical Notes
- <risks / DEV triggers>

#### Exit Gate
- <observable checks>
- `go test -v -race -count=1 ./internal/...` passes.
- Update `CHANGELOG.md` tagged `[M6][SN][FR-xx]`.
-->

---

## 4. Living Progress Tracker

### v1.1.0

| Item | Milestone | Scope Summary | Status | Gate Verified | Commit |
| :---: | :---: | :--- | :---: | :---: | :---: |
| **FS6** | — (carried over) | Responsive strip, Tokyo Night Light, detached-command rollback, main scrollback | `Done` | [x] | Working tree (`38/38` tests) |
| **Docs** | — | v1.x release governance (`AGENTS.md`, `SPRINTS.md`, `BACKLOG.md`, `DEVIATIONS.md`, `v1.0.0` tag) | `Done` | [x] | Working tree |
| **Sprint 9** | M6A | Dev build/relaunch tasks (`BL-008`), app & taskbar icon (`BL-004`) | `Done` | [x] | Working tree |
| **Sprint 10** | M6A | Agent attention detection + blinking pill (`BL-005`, FR-6, `DEV-008`) | `Done` | [x] | 2026-12-03 |
| **Sprint 11** | M6A | Maximize → main pane (`BL-001`), auto-maximize (`BL-007`), stack-bar fades (`BL-002`) | `Done` | [x] | 2026-12-03 |
| **Sprint 12** | M6B | Named-pipe control server, ownership rules, `intermctl` (`BL-006`, FR-22, `DEV-010`) | `Done` | [x] | 2026-12-03 |
| **Sprint 13** | M6B | MCP server, agent instructions, Claude Code attention hook, one-click agent setup (`BL-006`, `BL-005`, FR-22, `DEV-011`) | `Done` | [x] | 2026-12-05 |
| **Sprint 14** | M6C | UI design rework (`BL-003`), attention bell (`DEV-012`), agent skill (`DEV-011`) | `Done` | [x] | 2026-12-05 |

<details>
<summary><b>v1.0.0 — Sprint 0–8 & FS0–FS5 (released, tag <code>v1.0.0</code>)</b></summary>

| Sprint / Stage | Milestone | Scope Summary | Commit |
| :---: | :---: | :--- | :---: |
| Sprint 0 | Pre-M1 | Toolchain, `go.mod`, `.gitignore`, baseline commit | `b3a7ace` |
| Sprint 1 | M1A | `ProcessStack`, `AttentionQueue`, `RingBuffer`, `CollisionGuard` | `032ecc9` |
| Sprint 2 | M1B | `CommandTrie`, `TaskDAG` + M1 Gate | `e4935d7` |
| Sprint 3 | M2 | Wails v3 shell, ConPTY, batcher, `xterm.js`, Blended Dock | `4f28108` |
| Sprint 4 | M3A | Auto-stack, `terminalPool.ts`, Top Bar pills | `e1c2057` |
| Sprint 5 | M3B | Drawer, quick controls, exit modes, tree killer, Safe Exit | `e1c2057` |
| Sprint 6 | M4A | Decision/port scanner, collision toast, fuzzy autocomplete | `a4e8824` |
| Sprint 7 | M4B | Live DSA Inspector + NFR audit | `a4e8824` |
| Sprint 8 | M5 | Workspaces, `TaskDAG` runner, Git badge, Bookmarks, Options | `096d42f` |
| FS0–FS5 | — | Post-M5 QA & polish (`DEV-001`–`DEV-006`) | `79564d6` |

Full deliverables and exit gates are in [`archive/SPRINTS_v1.0.md`](./SPRINTS_v1.0.md).
</details>
