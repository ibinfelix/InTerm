# InTerm 1.1.0 — User Tests

Manual tests for the v1.1.0 release gate (AGENTS.md §2: "regression smoke pass of all FRs and active DEVs"). They cover `FR-1`–`FR-22` (SRS v2.2), the active deviations `DEV-001` and `DEV-005`–`DEV-012`, the S14 design pass, and loading v1.0 data files.

**How to report:** tick each test that passes. For a failure, write the test ID and what you saw, then send me the list. Anything that blocks the release gets fixed in `FS7` before the cut. Cosmetic items can go to the backlog.

---

## 0. Setup (once)

The tests run in a **sandbox**: a throwaway workspace and a throwaway data profile. Your real `%APPDATA%\InTerm` (settings, history, bookmarks) is never read or written.

1. Build the dev exe from a plain PowerShell window or the stable InTerm, **not** from inside `InTerm.dev.exe`:
   `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 build`
2. Create the sandbox:
   `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\user-test.ps1 setup`
   It creates `%TEMP%\interm-usertest\` with:
   - `acme-shop\`: tasks `db` → `api` → `web` (servers on ports 8124/8125/8126, `web` is the default task), `build`, `where`, and the cycle `loop-a` ↔ `loop-b`; a git repo on `feature/checkout`, ahead 1, with 1 staged, 1 modified and 1 untracked file;
   - `second-ws\`: a second workspace (`go.mod`, no git);
   - `tools\`: the helper scripts used below;
   - `profile-fresh\` (empty) and `profile-v1\` (v1.0.0-format data files).
3. Launch a sandboxed InTerm (any number of times; each one is independent of your real InTerm):
   `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\user-test.ps1 launch -Profile fresh`
   Run `setup` again any time to reset everything (close the test InTerm first).

**Helper commands.** These short commands work only in the InTerm started by `user-test.ps1 launch`, which puts the sandbox `tools\` folder first on its PATH. If one isn't recognized, close InTerm and start it again with `launch`.

| Command | What it does |
| :--- | :--- |
| `server` | Web server on port 8123. Add `-Port N` for more servers, and `-Name X` to change its name. |
| `ask` | After 3 s, asks `Deploy to production? [y/N]`, then keeps printing for 2 min. |
| `crash` | Fails after 2 s with exit code 3. |
| `quick` | Succeeds after 3 s. |
| `spam` | Prints 5,000 lines, then idles. |
| `tree` | Starts a nested process tree: pwsh → pwsh → ping. |

--- | :--- |
| server | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\serve.ps1 -Port 8123` |
| prompt | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\ask.ps1` |
| crash | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\crash.ps1` |
| quick | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\quick.ps1` |
| spam | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\spam.ps1` |
| tree | `pwsh -NoProfile -File $env:TEMP\interm-usertest\tools\tree.ps1` |

---

## A. First launch and old data files

Profile: **fresh** for A1–A3, **v1** for A4.

- [X] **A1 · Shell (FR-1).** The banner reads `InTerm · Shell: pwsh (…)`, with "InTerm" in the accent color. `$PSVersionTable.PSVersion` shows 7.x. *(Optional: on a machine without PowerShell 7, the shell is Windows PowerShell 5.1 and the banner says so.)*
- [X] **A2 · Defaults (FR-17).** Options (`Ctrl+,`) shows: Finished pills = Keep, Auto-stack delay = 1500, New pills = Maximize, Theme = Light, Backdrop = Acrylic, Flash the taskbar = On, Sound when a pill needs you = Pure tap. The instant-stack list is `claude, npm run dev, pnpm dev, dotnet watch, vite, uvicorn`.
- [X] **A3 · Agent prompt (DEV-011).** If Claude Code or Antigravity is installed, a toast offers to connect them. Click **Not now**. Close and relaunch the same profile: the toast doesn't come back. *(Set up is tested in J.)*
- [X] **A4 · v1.0 files load (FR-17, release gate).** Launch with `-Profile v1`. The app opens in **dark** theme on **Mica**. Options shows Auto-stack delay = **2500** and the keywords `claude, npm run dev, dotnet watch, deploy`. New settings show their defaults (Maximize, Flash On, Sound = Pure tap). Saved workspaces lists `acme-shop` and `second-ws`. Typing `git s` in the dock suggests `git status` from the old history.
- [X] **A5 · Your real files.** Close every InTerm except your stable one. Start `build\bin\InTerm.exe` normally (no sandbox). Your own bookmarks, history and settings are all there.

## B. Command dock and history

- [X] **B1 · Foreground run (FR-2).** `git status` runs in the main pane. The prompt stays at the bottom, and the hint on the right reads "Enter run · Ctrl Enter stack · @ tag".
- [X] **B2 · History (FR-2, FR-8).** `Up` / `Down` walk through earlier commands. After relaunching, `Up` still finds them.
- [X] **B3 · Ghost text (FR-2).** Type `git st`: the ghost text completes `atus`, and `Tab` or `Right` accepts it.
- [X] **B4 · Fuzzy matches (FR-8).** `dnt wtch` suggests `dotnet watch …` and `gti st` suggests `git status`, with the matched letters highlighted. Up to 5 suggestions show. `Ctrl+N` / `Ctrl+P` and the arrow keys move through them.
- [X] **B5 · Tasks in history (FR-8).** Typing `task ` suggests `task db`, `task api`, `task web`, `task build`.
- [X] **B6 · Output tags (FR-18).** Start the `server` (it becomes pill 1). In the dock, type `@`: suggestions list `@main`, `@1`, …. Pick `@1` (`Tab`): the server's latest output is inserted into the prompt. `@main` inserts the main pane's last output.
- [X] **B7 · Path completion (FR-18).** `cd ..\se` suggests `second-ws`, and `Tab` accepts it.
- [X] **B8 · Pagers stay in the main pane (DEV-005, DEV-007).** `git log` opens in the main pane. `q` quits, and the earlier output is still there when you scroll up.
- [X] **B9 · Main scrollback (DEV-007).** Run `git status` three times, then `quick`. Scrolling up shows every earlier result without leftover fragments.

## C. Process Stack and pills

Set **New pills = Stay in the bar** in Options for C1–C9. C10 switches it back.

- [X] **C1 · Grace timer (FR-3).** Run `server` with Enter. After about 1.5 s it moves into a pill and the prompt is free again.
- [X] **C2 · Ctrl+Enter (FR-3).** `quick` with `Ctrl+Enter` goes straight into a pill.
- [X] **C3 · Instant-stack keyword (FR-3).** Add `crash` to the keyword list in Options. `crash` then stacks at once. Remove the keyword afterwards.
- [X] **C4 · Pill contents (§3.2, FR-4).** The server pill shows its status dot, number, label, `:8123` and elapsed time. On hover, the time swaps for restart / close buttons.
- [X] **C5 · Finished pills (FR-4).** `quick` finishes: its pill turns muted and stays. `crash` (exit 3) turns red and stays. Set Finished pills = **Dismiss after 3 s** and run `quick` again: it fades out after 3 s. `crash` stays red.
- [X] **C6 · Quick controls (FR-5).** Click a pill: its drawer opens. `Ctrl+1`…`Ctrl+9` show pills by number, and `Ctrl+Tab` cycles through them. In the drawer: Restart (`Ctrl+Shift+R`) restarts the server in the same folder, Stop (`Ctrl+W`) stops it, and Dismiss removes a finished pill.
- [X] **C7 · Right-click and reorder (FR-19).** Right-clicking a pill stops or dismisses it. Dragging a pill onto another reorders them, and the drop indicator shows where it will land.
- [X] **C8 · Activity promotion (FR-19).** With several pills, open `http://localhost:8123/` in a browser. The server prints a GET line and its pill moves to the front. Resizing the drawer or opening a pill does **not** move it. With two busy pills (an agent and `ping -t localhost`), the front pill keeps its place for at least 3 s, and while it keeps printing it stays in front for up to 12 s: they never swap several times a second. *(FS7)*
- [X] **C9 · Edge fades (§3.2).** Start 8+ pills (`quick` with Ctrl+Enter, or `server -Port 8130`, `8131`, …). The bar fades only on the side that has more pills to scroll to. No fades when everything fits.
- [X] **C10 · New-pill view (FR-21).** Set New pills = **Maximize**. `Ctrl+Enter` on `server -Port 8140` opens the pill maximized in the main pane, with keyboard focus in it. Clicking the dock returns focus to the prompt.
- [X] **C11 · Process tree (FR-9).** Run `tree` in a pill. In Task Manager → Details, a `PING.EXE` appears. Stop the pill: `PING.EXE` and both `pwsh` children are gone.
- [X] **C12 · Esc reaches TUIs (DEV-005).** In a pill running `claude` (or `less`), plain `Esc` goes to the program. `Shift+Esc` hides the drawer.
- [X] **C13 · Main pane untouched (DEV-007).** After a few pills were stacked from the main pane, the main pane shows no leftovers of their output.

## D. Attention: blink, bell, taskbar

- [X] **D1 · Prompt detection (FR-6).** Run `ask`. After about 3 s it asks `Deploy to production? [y/N]`: the pill blinks amber (dot and border) and **you hear a short notification sound** (DEV-012).
- [X] **D2 · Clearing (FR-6).** Open the pill and answer `y`: the blinking stops as soon as you type and stays off while it prints `deploying…`. The sound does not play again after you press Enter. *(FS7)*
- [X] **D3 · No false alarms (FR-6).** `server`, `spam` and `quick` never blink.
- [X] **D4 · Jump to it (FR-6).** Run `ask` again and click into the main pane. `Ctrl+Shift+D` opens the blinking pill.
- [X] **D5 · Taskbar flash (FR-6).** Run `ask`, then switch to another window within 3 s. The InTerm taskbar button flashes until you return. With Flash the taskbar = Off, it doesn't.
- [X] **D6 · Sound setting (DEV-012).** "Sound when a pill needs you" lists Pure tap (default), Marimba roll, Small bell, Falling third, Descending trio, Doorbell and Off. Picking a tone plays it, and the next prompt uses it. *(FS7)* With it Off, D1 is silent. Two prompts that start at the same moment ring once.
- [X] **D7 · Errors (FR-6).** `crash` turns its pill red; it doesn't blink amber.

## E. Collision guard (FR-7)

- [X] **E1 · Same command.** With `server` running, run the same command again: a toast says "Already running" with **Show it**, **Restart it** and **Run anyway**. Each one does what it says. *(Run anyway starts a second pill, which fails to bind the port. That is expected.)*
- [X] **E2 · Same port.** With `server -Port 8123` running, run `server -Port 8123 -Name other`. The toast reads "That port is already in use", and no second pill starts. *(FS7)*

## F. Drawer, maximize, themes, window

- [X] **F1 · Drawer resize (FR-20).** Drag the drawer's bottom grip. It resizes between about a quarter and almost the full height.
- [X] **F2 · Maximize (FR-20).** Drawer → Maximize: the pill fills the main pane under a slim header with Minimize. Minimize (or `Shift+Esc`, or clicking the pill) restores the main terminal with its scrollback. Submitting a command from the dock also restores it first. The output doesn't jump or wrap oddly after either change.
- [X] **F3 · Double-click (DEV-009).** Double-clicking a pill opens it maximized.
- [X] **F4 · Themes (FR-20).** Switch Light ↔ Dark in Options: everything changes live, including the terminal colors and the title-bar shade. The terminal background stays see-through.
- [X] **F5 · Backdrops.** Acrylic, Mica and Solid all look right in both themes. On Acrylic and Mica the desktop shows through the bars.
- [X] **F6 · Window controls (S14).** Minimize, maximize/restore (the glyph changes) and close work. No ghost of the Windows buttons shows behind the capsule, normal or maximized.
- [X] **F7 · Drag and snap (S14).** Dragging empty Process Stack space moves the window, while dragging a pill still reorders. Dragging the window to a screen edge and Win+Arrow both snap it.
- [X] **F8 · Sharp at any scale (guardrail 5).** On a display at 125% or 150% scaling, text and icons stay sharp.

## G. Workspaces

- [X] **G1 · Detection (FR-12, FR-15).** In `acme-shop`, the strip shows the path, a git badge, and the chips `web` (the default task), Tasks with a count, Code and Explorer. `cd ..\second-ws`: the git badge and Code chip disappear, Explorer stays.
- [X] **G2 · Git badge (FR-14).** In `acme-shop` the badge reads `feature/checkout +1 ~1 ?1 ↑1` (staged, modified, untracked, ahead). Run `git add -A`: the counts update after the command finishes.
- [X] **G3 · Tasks (FR-13).** `task build` runs. `task where` prints the real `acme-shop` folder (`${workspaceFolder}` is substituted). `task web` starts `db`, then `api`, then `web`, in order, as pills, and only the first one opens maximized (FR-21). `task loop-a` refuses with a clear cycle error.
- [X] **G4 · Tasks popover (FR-13, S14).** Tasks opens the list: clicking a row runs it, and **Stack** runs it straight into a pill.
- [X] **G5 · Quick actions (FR-15).** Code opens VS Code in the folder; Explorer opens the folder. The eye button hides the chip row, and the `…` button brings it back.
- [X] **G6 · Bookmarks (FR-16).** Options → Bookmark current, then Add folder… (pick `second-ws`). Rename one and remove one. Relaunch: the list is kept.
- [X] **G7 · Switching (FR-16).** With pills running in `acme-shop`, open `second-ws` from the Workspaces stack. The prompt moves there, the strip refreshes, and the running pills stay, now tagged `acme-shop`.
- [X] **G8 · New window (FR-16).** The open-in-new-window button on a bookmark starts a second InTerm in that folder.
- [X] **G9 · Workspaces stack (FR-18, S14).** The Workspaces button raises the bubble column. The current workspace is marked, and "open in a new window" appears on hover.

## H. Options (FR-17, DEV-006)

- [X] **H1 · Shortcuts.** `Ctrl+,` and `Ctrl+Shift+W` both open Options, and `Esc` closes it. The keyboard section lists every shortcut.
- [X] **H2 · Everything persists.** Change each setting, close, relaunch the same profile: every value is kept.
- [X] **H3 · Inspector button (DEV-006).** Options → Diagnostics → Open shows the DSA Inspector.

## I. DSA Inspector (FR-11)

- [X] **I1 · Opening.** `Ctrl+Shift+I` and typing `:stats` both toggle it.
- [X] **I2 · Live values.** With a few pills, the cards show live numbers that change on their own:
  - ProcessStack: traversal order;
  - AttentionQueue: top 3;
  - CommandTrie: last mode prefix/fuzzy and steps;
  - RingBuffer: fill per pill;
  - CollisionGuard: prevented collisions after E1;
  - TaskDAG: `db → api → web` after G3, cycle status after `loop-a`.

  Long values wrap instead of being cut off.
- [X] **I3 · Ring buffer eviction.** After `spam`, RingBuffer → Total evicted lines is above 0, and the spam pill's fill is 100%.
- [X] **I4 · Agent counters (FR-22).** After J, the ProcessStack card shows agent pills, control calls and denied calls.

## J. AI agents (FR-22, DEV-008, DEV-010, DEV-011)

Use a sandboxed InTerm. Agents keep their own config in your user profile, so Set up affects your real Claude Code / Antigravity setup. It is the same setup you already have.

- [X] **J1 · Set up (DEV-011).** Options → AI agents → **Set up**. Each installed agent shows "MCP, hook, skill" (Claude Code) or "MCP, skill" (Antigravity) in green, and the button reads Connected.
- [X] **J2 · Agent uses pills.** Start `server -Port 8123` yourself. Then run `claude` in a pill and ask it to *"make sure the acme-shop dev server is running on port 8123, and run the build task"*. It finds your server instead of starting another, and runs the build in **its own pill**, marked `agent · claude` with a brief blink, not maximized (FR-21). It does not use a background shell.
- [X] **J3 · Ownership.** Ask the agent to stop *your* server pill: it is refused and tells you to stop it yourself. Ask it to stop its own pill: that works.
- [X] **J4 · Permission blink.** When Claude asks for permission (e.g. to run a command), its pill blinks and the bell rings (FR-6 hook).
- [X] **J5 · Owner exits.** Have the agent start `ping -t 127.0.0.1` in a pill, then quit `claude`. The ping pill keeps running and loses its agent badge.
- [X] **J6 · Antigravity (optional).** Repeat J2–J3 with `agy`.
- [X] **J7 · CLI.** In a pill: `intermctl list` shows the pills, and `intermctl --version` prints `v1.1.0-…`. Outside InTerm (a plain Windows Terminal window), `intermctl list` says no InTerm instance is reachable.
- [X] **J8 · Remove.** Options → AI agents → **Remove**, and the chips turn grey. Then Set up again, so you keep your setup.

## K. Safe Exit (FR-10)

- [X] **K1 · Close with pills running.** Close the window with 2+ pills running. "Close InTerm?" lists them, with the agent tag if one was started by an agent. **Cancel** keeps everything.
- [X] **K2 · Stop all and close.** "Stop all and close" closes InTerm, and Task Manager shows no leftover `pwsh` / `PING.EXE` from its pills (FR-9).
- [X] **K3 · Nothing running.** With no running pills, the window closes at once.

## L. Efficiency (SRS §6, S14)

- [X] **L1 · Idle.** With 5 pills idle and InTerm in the background for a minute, Task Manager shows InTerm plus its WebView2 processes near 0% CPU.
- [X] **L2 · Memory.** Compare InTerm + WebView2 memory with what you measured earlier (about 150 MB with the old and dev builds together). Note anything far above that.

---

## After the tests

- Send me the failed IDs with notes. Blockers become `FS7` fixes, and I'll rerun the affected tests with you.
- Clean up: `powershell -NoProfile -ExecutionPolicy Bypass -File scripts\user-test.ps1 clean`
- Close any sandboxed InTerm before running `clean`.
