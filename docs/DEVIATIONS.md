# Deviations from SRS_Interm_v2.1

All post-Milestone 5 fix stages are labeled consistently as **`FS0`–`FS6`** (distinct from implementation `Sprint 0`–`Sprint 8`). From v1.1 onward, IDs continue globally (`FS7+`, `DEV-008+`).

**Scope rule (v1.1+):** a `DEV-xxx` entry records a **genuine divergence from the current SRS revision**, such as a Windows/ConPTY/Wails constraint or an approved trade-off. **New features are not deviations.** They go through `docs/BACKLOG.md` (`BL-xxx`) and become `FR-18+` in the next SRS revision. When an SRS revision absorbs a deviation, set its Status to `Superseded by FR-xx (SRS v2.x)` and keep the entry for history.

### Entry Template
```markdown
## [DEV-0XX] — <Title>
- **Date:** YYYY-MM-DD
- **Status:** Active | Superseded by FR-xx (SRS v2.x) | Reverted (vX.Y.Z)
- **Release:** vX.Y.Z (Milestone / Fix Stage)
- **SRS Reference:** SRS v2.x, Section / FR
- **Type:** Architecture Change | Platform Constraint | Scope Reduction
- **Spec Requirement:** …
- **Actual Implementation:** …
- **Reason / Trade-off:** …
- **Impact:** …
```

## [DEV-001] — Universal `Ctrl`-Based Primary Hotkeys (Retaining `Alt` Aliases)
- **Date:** 2026-12-02
- **Status:** Active
- **SRS Reference:** Section 6 (Keyboard-First Shortcuts), FR-5, FR-6, FR-17
- **Type:** Architecture Change
- **Spec Requirement:** `SRS_Interm_v2.1.md` specifies `Alt+1..9` (focus pill), `Alt+D` (top attention item), `Alt+R` (restart), `Alt+K` (kill/dismiss), and `Ctrl+Shift+W` (Options menu).
- **Actual Implementation:** Promoted universal `Ctrl`-based primary shortcuts in `frontend/src/main.ts`, `frontend/src/topBar.ts`, `frontend/src/optionsMenu.ts`, and `frontend/index.html`: `Ctrl+1..9` (focus pill), `Ctrl+W` / `Ctrl+Shift+X` (kill/dismiss focused pill), `Ctrl+Shift+R` (restart), `Ctrl+Shift+D` (top attention item), and `Ctrl+,` (Options & Workspaces menu). All original SRS `Alt+` shortcuts and `Ctrl+Shift+W` remain active as backwards-compatible aliases.
- **Reason / Trade-off:** Requested in FS0 user testing because `Ctrl`-based shortcuts (`Ctrl+1..9`, `Ctrl+W`, `Ctrl+,`) match universal browser/IDE muscle memory and avoid awkward `Alt` chords on Windows.
- **Impact:** Improves ergonomics with zero breaking change to SRS keyboard compliance; no impact on `/internal/dsa/` or evaluation rubric.

## [DEV-002] — `@` Output Tagging, Path Autocomplete & Floating Workspaces Bubbles
- **Date:** 2026-12-02
- **Status:** Superseded by FR-18 (SRS v2.2, approved 2026-12-03)
- **SRS Reference:** FR-2, FR-8, FR-16, FR-17
- **Type:** Scope Addition
- **Spec Requirement:** `SRS_Interm_v2.1.md` places Saved Workspaces inside the Options Menu modal (`FR-16`/`FR-17`) and specifies `CommandTrie` command/task autocomplete (`FR-8`) without filesystem path completion or `@` output referencing.
- **Actual Implementation:** Added (1) a separate collapsible **Workspaces** button in the workspace strip that reveals floating liquid-glass bubbles per saved workspace (`frontend/src/workspaceBar.ts`, `frontend/index.html`) while keeping full management inside **Menu** (`optionsMenu.ts`), (2) `@` output tagging (`@main`, `@1..N`) inserting the latest ANSI-stripped `RingBuffer` output directly into the prompt (`internal/manager/manager.go`, `frontend/src/commandDock.ts`), and (3) filesystem path autocompletion (`cd`, `dir`, `tree`, executable paths) in `internal/manager/paths.go` and `frontend/src/commandDock.ts`.
- **Reason / Trade-off:** Explicitly requested by developer during FS1 interactive QA to improve daily terminal and AI-agent workflow speed.
- **Impact:** Builds directly on existing `RingBuffer` and `CommandDock` abstractions with zero impact on core `/internal/dsa/` compliance.

## [DEV-003] — Right-Click Pill Close, Drag-to-Reorder & Output Activity Auto-Promotion
- **Date:** 2026-12-02
- **Status:** Superseded by FR-19 (SRS v2.2, approved 2026-12-03)
- **SRS Reference:** FR-3, FR-5, Section 4 (`ProcessStack`)
- **Type:** Scope Addition
- **Spec Requirement:** `SRS_Interm_v2.1.md` defines `ProcessStack` ordered pill display and quick-controls (Focus, Restart, Kill/Dismiss via button/hotkey) without right-click dismiss, drag-and-drop reordering, or automatic move-to-front on terminal output activity.
- **Actual Implementation:** Added `ProcessStack.MoveRelative` ($O(1)$ doubly-linked-list relinking) and `HeadID` in `internal/dsa/process_stack.go`, `Manager.ReorderProcess` and debounced `promoteOnActivity` (`ProcessStack.Promote`) in `internal/manager/manager.go`, and right-click close + HTML5 drag-and-drop reordering + `"process:reordered"` glow syncing in `frontend/src/topBar.ts`.
- **Reason / Trade-off:** Requested in FS3 user testing to make multi-process juggling faster and showcase live `ProcessStack` $O(1)$ pointer operations.
- **Impact:** Directly leverages the Doubly Linked List `ProcessStack` DSA and surfaces live promotion/reorder counts in the `Ctrl+Shift+I` DSA Inspector.

## [DEV-004] — Light/Dark Theme Toggle (Tokyo Night Light), Drawer Maximize & Bottom-Edge Resize
- **Date:** 2026-12-02 (refined in FS6 on 2026-12-02)
- **Status:** Superseded by FR-20 (SRS v2.2, approved 2026-12-03)
- **SRS Reference:** Section 3.1, Section 3.2, FR-17
- **Type:** Scope Addition
- **Spec Requirement:** `SRS_Interm_v2.1.md` specifies a dark Liquid Glass aesthetic and a fixed 70% height Slide-Down Glass Overlay Drawer.
- **Actual Implementation:** Added a Light Mode (default) with live Light/Dark switching in Menu (`settings.json` `theme` field, Windows DWM `DWMWA_USE_IMMERSIVE_DARK_MODE` toggle in `backdrop_windows.go`, and dynamic Light/Dark `xterm.js` ANSI palettes in `terminalPool.ts`), refined in FS6 to an authentic **Tokyo Night Light (Tokyo Night Day)** color scheme (`#343b58` ink, vivid jewel ANSI accents, Acrylic `0.14` / Mica `0.06` translucent glass in `frontend/styles/glass.css`). Also added a `⤢ Maximize` / `⤡ Minimize` drawer toggle (expanding a pill into 100% of the main viewport) and a bottom-edge drag resize handle (`22%`–`96%` height) in `frontend/src/drawer.ts`.
- **Reason / Trade-off:** Requested in FS4 and refined in FS6 to match the developer's intended bright-mode design with strong contrast and full-screen inspection of long-running pill terminals.
- **Impact:** Pure UI/UX enhancement; zero impact on `/internal/dsa/` or SRS functional compliance.

## [DEV-005] — TUI-Safe `Esc` Passthrough & Help/Read-Only Wordbank with Main Focus Handoff
- **Date:** 2026-12-02
- **Status:** Active
- **SRS Reference:** Section 6 (`Esc` shortcut), FR-3 (Auto-Detaching Process Stack)
- **Type:** Architecture Change
- **Spec Requirement:** `SRS_Interm_v2.1.md` binds plain `Esc` to dismiss the Slide-Down Overlay Drawer and auto-stacks any command still running past `1500ms`.
- **Actual Implementation:** (1) When focus is inside a pill's live `xterm.js` terminal, plain `Esc` passes directly through to the ConPTY (`\x1b`) so CLI tools and AI agents (e.g., Claude Code `/usage` & `/context`, `vim`, `less`) can handle `Esc` natively; `Shift+Esc` (or clicking the pill / `Ctrl+1..9` toggle / using the main dock) hides the drawer (`frontend/src/main.ts`). (2) Expanded `isInlineOnlyCommand` with a help/read-only wordbank (`man`, `help`, `get-help`, `less`, `more`, `rg`, `grep`, `--help`, `-h`, `-?`, `/?`) so help/doc commands stay in the main pane (unless `Ctrl+Enter` is pressed), paired with automatic `mainTerm` focus handoff (`pty:fg_started` / `pty:command_done`) so pager controls (`Up`/`Down`/`Space`/`Enter`/`q`/`Ctrl+C`) work directly and return focus to the dock on exit.
- **Reason / Trade-off:** Reported in FS5 QA because intercepting plain `Esc` broke nested TUI views in Claude Code and auto-stacking `man` disrupted inline reading.
- **Impact:** Greatly improves compatibility with interactive AI agent TUIs and help pagers; zero impact on `/internal/dsa/`.

## [DEV-006] — Top-Bar Menu Consolidation & Live DSA Inspector Inside Menu
- **Date:** 2026-12-02
- **Status:** Active
- **SRS Reference:** Section 3.2, FR-11, FR-17
- **Type:** Architecture Change
- **Spec Requirement:** `SRS_Interm_v2.1.md` places an Options Menu icon in the workspace strip (`FR-17`) and exposes the Live DSA Inspector via `Ctrl+Shift+I` or `:stats` (`FR-11`).
- **Actual Implementation:** Moved the **Menu** button into the frameless Top Bar (where the standalone `DSA` button had been placed) and added a **Live DSA Inspector** launcher button inside the Options Menu (`frontend/index.html`, `frontend/src/optionsMenu.ts`). All original triggers (`Ctrl+Shift+I`, `:stats`, `Ctrl+,`, `Ctrl+Shift+W`) remain active.
- **Reason / Trade-off:** Requested in FS2 to declutter the workspace strip and keep diagnostic tooling tucked inside Menu while remaining one shortcut away.
- **Impact:** Cleaner top/bottom chrome with zero loss of `FR-11` or `FR-17` functionality.

## [DEV-007] — Main-Pane ConPTY Scrollback Sanitization & Detached Command Output Rollback
- **Date:** 2026-12-02
- **Status:** Active
- **SRS Reference:** FR-2, FR-3, Section 2 (ConPTY Architecture)
- **Type:** Architecture Change
- **Spec Requirement:** `SRS_Interm_v2.1.md` routes foreground command streams to the main `xterm.js` viewport and promotes commands still running past `1500ms` into a Top Bar pill without specifying ConPTY screen-clear filtering or retroactive main-pane cleanup.
- **Actual Implementation:** (1) Because each foreground command spawns a fresh Windows ConPTY (which emits display erases `\x1b[2J`/`\x1b[3J` and absolute cursor jumps `\x1b[H`/`\x1b[r;cH` that wipe or overwrite prior main-pane history), buffered and discarded pre-`StartSentinel` ConPTY bootstrap bytes and added row-aware `sanitizeMainPaneChunk` for non-interactive foreground output (`internal/manager/manager.go`), paired with `scrollback: 10000` and `Shift+PageUp`/`Shift+PageDown` scrolling (`frontend/src/main.ts`). (2) Tagged `"main"` `pty:output` chunks with `sourceId` and timer-promoted `process:added` events with `promotedFromMain: true` (`internal/manager/types.go`, `frontend/src/api.ts`) so any command promoted to its own pill cleanly rolls back and removes its warmup echo/output from the main terminal while preserving earlier history (`frontend/src/main.ts`).
- **Reason / Trade-off:** Requested in FS6 so users can scroll back through prior foreground queries on the main pane and keep the main pane free of leftover fragments from commands that detached into pills.
- **Impact:** Preserves full raw ANSI/TUI fidelity inside stacked pills and interactive main pagers (`man`, `less`, `git log`) while making main-pane history cleanly scrollable.

## [DEV-008] — OSC 7501 Agent Status & Bundled Microsoft ConPTY
- **Date:** 2026-12-03
- **Status:** Active
- **Release:** v1.1.0 (Milestone 6, Sprint 10)
- **SRS Reference:** SRS v2.2, FR-6 (Agent TUI support, Clearing); §2 Architecture (ConPTY); FR-9 (process lifecycle)
- **Type:** Architecture Change
- **Spec Requirement:** FR-6 detects agent attention through (1) `BEL` / `OSC 9` / `OSC 777;notify`, (2) agent prompt patterns scanned over a rendered TUI tail, and (3) explicit `FR-22` signals. `AWAITING_DECISION` clears on any user input to the pill or on new non-prompt output. Pills run on the Windows built-in ConPTY (`kernel32!CreatePseudoConsole`).
- **Actual Implementation:**
  1. **OSC 7501 Program Status (rev 0.4) is the primary agent signal.** InTerm answers the `OSC 7501 ; ?` probe and parses `state=` / `kind=` / `msg=` reports from each pill's raw stream (`internal/manager/programstatus.go`). Root-record `blocked` sets `AWAITING_DECISION` with a reason such as "Claude Code needs permission: …"; any other state, or `clear`, clears it. Child records (`id=…`, e.g. a background dev server) are ignored.
  2. **For pills that report OSC 7501, the agent's state is authoritative.** Pattern heuristics are off for that pill, and input does not clear its attention: arrow keys in a picker keep the blink until the agent reports it moved on. Other pills keep FR-6 behavior, now with clearing on *any* keystroke (not only Enter) and on new non-prompt output.
  3. **The rendered-TUI-tail pattern layer (FR-6 item 2) is not implemented.** Claude Code and Antigravity CLI, the two agents FR-6 names, both report OSC 7501, which is exact where TUI scraping is a heuristic. The existing line-based patterns remain for non-agent tools. Dropping it was approved by the developer on 2026-12-03 (S10 gate).
  4. **Bundled Microsoft ConPTY.** The inbox ConPTY drops OSC sequences written to its input, so agents never received the probe answer (verified with a raw-VT-input probe: CSI replies arrive, OSC replies don't). InTerm now embeds `conpty.dll` + `OpenConsole.exe` from `Microsoft.Windows.Console.ConPTY` **1.25.261109001** (stable, MIT, Microsoft-signed; `internal/pty/conptydist/`), unpacks them to `%LOCALAPPDATA%\InTerm\conpty\<version>\`, and falls back to the inbox ConPTY if unpacking or loading fails. `INTERM_CONPTY=inbox` forces the inbox ConPTY. The `UserExistsError/conpty` dependency is replaced by an adapted in-house host (`internal/pty/conpty_windows.go`) that can load either implementation.
  5. **`AGY_CLI_OSC7501=on`** is added to every pill's environment (unless the user set it), because Antigravity only reports after a probe answer or with this switch. Claude Code has no such switch.
- **Reason / Trade-off:** Without OSC 7501, Claude Code and Antigravity emit no BEL/OSC 9/OSC 777 in InTerm, and their full-screen redraws defeat line-based scanning (recorded captures, S10). OSC 7501 is an open standard both agents already implement. The cost is ~1.2 MB of vendored, signed binaries and a different console host for every pill; the fallback keeps InTerm working if the bundle can't load.
- **Impact:** Verified end to end in S10: with the bundled ConPTY, Claude Code reports `state=idle:app=claude-code` right after its probe, and Antigravity reports with the env switch; on the inbox ConPTY both stay silent. Regression test `TestBundledConptyPassesOSCReplies` fails on the inbox ConPTY and passes on the bundled one. Needs the FR-1–FR-22 regression pass (especially Guardrail 2: StartSentinel, pre-sentinel wipe handling, main-pane sanitization) at the S10 gate and the 1.1.0 Release Gate. No change to `%APPDATA%\InTerm\*.json` formats; `flashTaskbarOnAttention` is additive and defaults to on for older `settings.json`.

## [DEV-009] — Double-Click a Pill to Open It Maximized
- **Date:** 2026-12-03
- **Status:** Active
- **Release:** v1.1.0 (Milestone 6, Sprint 11)
- **SRS Reference:** SRS v2.2, FR-20 (Maximize = Main-Pane Takeover); §3.2 Top Process Stack Bar
- **Type:** UX Addition (requested by the developer)
- **Spec Requirement:** FR-20 maximizes a pill from the drawer control or through FR-21. A single click on a pill opens or closes its drawer.
- **Actual Implementation:** Double-clicking a pill opens it maximized in the main pane (`dblclick` in `frontend/src/topBar.ts` → `focusProcess(id, false, true)` in `main.ts`). The second click of the double-click is ignored (`ev.detail >= 2`), so it no longer toggles the drawer closed. Double-clicking the pill's ↻ / × buttons does nothing extra. Single click, right-click and drag-reorder are unchanged.
- **Reason / Trade-off:** Quick access to the main-pane takeover without opening the drawer first. A double-click on an already-maximized pill closes it on the first click and reopens it maximized, so it stays maximized.
- **Impact:** Frontend only, with no settings or JSON format change. To be folded into FR-20 in the next SRS revision.

## [DEV-010] — FR-22 Caller Identity: Job Membership, Then Process Ancestry
- **Date:** 2026-12-03
- **Status:** Active (S12 gate passed with this behavior on 2026-12-03)
- **Release:** v1.1.0 (Milestone 6, Sprint 12)
- **SRS Reference:** SRS v2.2, FR-22 (Caller Identity); FR-9 (per-pill Job Objects)
- **Type:** Platform Constraint
- **Spec Requirement:** For each pipe connection, InTerm resolves the client PID and identifies the calling pill by **Job Object membership** (the per-pill job from FR-9).
- **Actual Implementation:** `Manager.PillForPID` (`internal/manager/control_ops.go`) checks job membership first (`JobGuard.Contains`, kernel32 `IsProcessInJob`). If no job matches, it walks the client's process ancestry (`pty.ProcessAncestry`, Toolhelp snapshot) up to 32 levels and matches a pill's **root process by PID and creation time** (`Session.IsRoot`). A parent link counts only if the parent is still running and was created before its child, so a reused PID can't forge a link. Environment variables are still never trusted.
- **Reason / Trade-off:** Measured on 2026-12-03: PowerShell 7.7 (`pwsh.exe`, InTerm's default shell here) starts native commands **outside** the pill's job. Its children are in another job of their own, while Windows PowerShell 5.1 and `cmd.exe` keep children in the pill's job. Agents and `intermctl` are launched from that shell, so job membership alone identified no caller. The ancestry check is as strong against other users and unrelated processes (they don't descend from a pill). A same-user process that spoofs its parent (`PROC_THREAD_ATTRIBUTE_PARENT_PROCESS`) could claim a pill, but a same-user process can already control that pill's processes directly, so it gains nothing. FR-9 is unaffected: killing a pwsh pill still ends its grandchildren (verified).
- **Impact:** Tests `TestAncestryReachesRootUnderPowerShell`, `TestSessionContainsPIDFollowsJob` (`internal/pty/job_test.go`), and `TestEndToEndCallerIdentityFromRealPill` (`internal/control/server_test.go`: the test binary runs inside a real pwsh pill, is identified as that pill, owns what it starts, and is denied on a user pill). No JSON format change.

## [DEV-011] — FR-22 Agent Setup: First-Launch Prompt and One-Click Connect
- **Date:** 2026-12-03
- **Status:** Active (S13 gate passed with this behavior on 2026-12-05)
- **Release:** v1.1.0 (Milestone 6, Sprint 13)
- **SRS Reference:** SRS v2.2, FR-22 (MCP registration), FR-6 (attention hook), FR-17 (Options Menu)
- **Type:** Developer-Requested Change
- **Spec Requirement:** S13 deliverable 3: the Options Menu "AI Agents" section offers **copy buttons** for the registration commands and the hook; InTerm never edits the user's agent configs by itself.
- **Actual Implementation:** `internal/agentsetup` registers `intermctl mcp` with each installed agent (`claude mcp add --scope user interm -- intermctl mcp`, `agy mcp add interm intermctl mcp`) and merges the Claude Code `Notification` hook (`permission_prompt|idle_prompt` → `intermctl attention --hook`) into `~/.claude/settings.json`, after backing it up to `settings.json.interm-backup`. It runs only when the user asks:
  - On first launch, if Claude Code or Antigravity is installed and not yet connected, a toast asks "Connect … to InTerm?" (Set up / Not now). Answering, dismissing or ignoring it for 45 s sets `Settings.agentSetupPrompted` (one-way), so it never shows again.
  - Options → AI Agents shows the per-agent state (MCP / hook) with **Set up** and **Remove** buttons. The copy buttons stay under "Manual setup and agent instructions".
  - A `settings.json` that isn't valid JSON is never rewritten; the hook entry is left out and the error is shown. Remove deletes only InTerm's own hook entry.
  - InTerm still never edits the user's repos (AGENTS.md / CLAUDE.md stays a copy button).
  - **S14 addition (2026-12-05):** Set up also installs the `interm` skill (`internal/agentsetup/skill/SKILL.md`, embedded in the exe) into `~/.claude/skills/interm/` and `~/.gemini/config/skills/interm/`. It tells agents when to use pills instead of background shells, and how. An outdated copy counts as missing and is rewritten. Remove deletes it only if it carries InTerm's `installed-by` marker. Options and the first-launch toast show the skill state. Reason: in practice, agents connected through MCP alone still ran long builds and tests in their own shells.
- **Reason / Trade-off:** The developer asked that installing InTerm also set up the MCP server and hooks, so agents use pills without manual steps. There is no installer, so a first-launch prompt plus a menu button gives the same result while keeping the user's consent for changes to their agent configs.
- **Impact:** New package `internal/agentsetup` (tests use a fake CLI and a temp profile, never the real `~/.claude`); Manager bindings `AgentSetupStatus` / `SetUpAgents` / `RemoveAgentSetup`; new setting `agentSetupPrompted` (missing from older `settings.json` = false, so no format break).
- **BL-009 addendum (2026-12-07, v1.1.0 release):** New CLI command `intermctl agents remove` runs the same removal as Options → AI agents → Remove (MCP server, Claude hook, `interm` skill). The installers uninstaller calls it, so uninstalling InTerm doesnt leave agents with a registration pointing at a deleted `intermctl.exe`. `cmd/intermctl/main.go`, test `TestAgentsRemove`. The uninstaller passes `--reset-prompt`, which also clears `agentSetupPrompted`, so the first launch after a reinstall offers setup again (`TestAgentsRemoveResetPrompt`).

---

## [DEV-012] — FR-6 Attention Sound
- **Date:** 2026-12-05
- **Status:** Active (developer-requested in S14)
- **Release:** v1.1.0 (Milestone 6, Sprint 14)
- **SRS Reference:** SRS v2.2, FR-6 (attention signals), FR-17 (Options Menu)
- **Type:** Developer-Requested Change
- **SRS requirement:** FR-6 signals a pill that needs the user visually (pill blink, taskbar flash). It has no sound.
- **Deviation:**
  - When a pill starts waiting for a decision (`AWAITING_DECISION`, the pill starts blinking), InTerm plays a short bell.
  - It rings only on the transition into waiting. Pills that are already waiting at startup or reload don't ring. Several pills that start waiting within 1.5 s ring once.
  - New setting `attentionSound` (Options → Window → "Sound when a pill needs you"), default on. Choosing On plays the bell as a preview.
- **Reason / Trade-off:** The developer wants to hear when an agent is idle and waiting while not looking at the screen. The bell is synthesized with Web Audio (`frontend/src/sound.ts`): no sound files and no dependencies. Each bell opens its own `AudioContext` and closes it after about 1.8 s, so no audio thread runs between bells.
- **Impact:** `frontend/src/sound.ts` (new), `topBar.ts` (`onAttentionStart` callback), `main.ts`, `optionsMenu.ts`, `api.ts`; `internal/manager/types.go` gains `AttentionSound` (missing from an older `settings.json` = on, so no format break, covered by `TestOldSettingsJSONKeepsNewDefaults`).
- **FS7 addendum (2026-12-07, v1.1.0 user tests):** The developer rejected the struck bell ("laundry machine noises", "too big"). After five listening rounds the sound became a choice of **six tones**: Pure tap (default), Marimba roll, Small bell, Falling third, Descending trio and Doorbell. Falling intervals read as "finished", the others as "needs you". Each tone is still synthesized in `sound.ts` with no files. Depth comes from partials that decay separately, bar/tube spectra, slow beating doublets, an FM tine and mallet noise. It plays dry and close: a narrow stereo image, a 0.45 s room at 15 %, volume 50 %, and a long final note. The Options select is now *Off + the six tones*, and picking one plays it. New setting `attentionTone` (default `pure-tap`; missing or unknown → default). `attentionSound` stays the on/off switch, so a v1.0/S14 `settings.json` loads unchanged.

---

## v2.0.0 (Milestone 7, against SRS v2.3)

> SRS v2.3 absorbs the platform parts of `DEV-008` (bundled ConPTY on Windows, §2) and `DEV-010` (ancestry fallback, `FR-22`). Their behavior continues unchanged, and both entries stay Active for the Windows specifics they describe. New 2.0 entries start at `DEV-013`. Candidates to resolve in Sprint 15: Linux window translucency, Wayland attention requests, macOS signing.

*(No entries yet.)*
