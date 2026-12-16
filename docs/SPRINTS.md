# InTerm — Release & Sprint Plan

> **Authoritative Spec:** latest `docs/SRS_Interm_v2.x.md`. The current file is [`SRS_Interm_v2.3.md`](./SRS_Interm_v2.3.md) (**draft**, v2.0, pending developer approval). [`SRS_Interm_v2.2.md`](./SRS_Interm_v2.2.md) (v1.1) and [`SRS_Interm_v2.1.md`](./SRS_Interm_v2.1.md) (v1.0) are frozen.
> **Backlog:** [`docs/BACKLOG.md`](./BACKLOG.md) · **Deviations:** [`docs/DEVIATIONS.md`](./DEVIATIONS.md) · **Audit Trail:** [`CHANGELOG.md`](../CHANGELOG.md) · **Agent Guidelines:** [`AGENTS.md`](../AGENTS.md)
> **Design:** [`docs/superpowers/specs/2026-12-15-rust-port-design.md`](./superpowers/specs/2026-12-15-rust-port-design.md) (approved 2026-12-15)
> **Frozen sprint plans:** [v1.0 (Sprint 0–8)](./archive/SPRINTS_v1.0.md) · [v1.1 (Sprint 9–14)](./archive/SPRINTS_v1.1.md)

---

## 1. Release Map

IDs are **global and never restart**. Each minor or major release maps to one milestone. A large release may be split into `MnA`/`MnB`.

| Release | Status | SRS Rev | Milestone(s) | Sprints | Fix Stages | New FRs | Git Tag |
| :---: | :---: | :---: | :---: | :---: | :---: | :---: | :---: |
| **1.0.0** | Released | v2.1 | M1–M5 | S0–S8 | FS0–FS5 | FR-1–FR-17 | `v1.0.0` (`79564d6`) |
| **1.1.0** | Released 2026-12-07 | v2.2 | M6 (A/B/C) | S9–S14 | FS6–FS7 | FR-18–FR-22 | `v1.1.0` |
| **2.0.0** | Planned | v2.3 *(draft)* | M7 | S15–S19 | — | none (parity port, `BL-015`) | — |
| **2.0.1 / 2.1.0** | Queued after 2.0 | v2.4 *(for `BL-020`)* | M8 | — | FS8 | FR-2/FR-8 revised (`BL-020`) | — |

### Versioning Rules (SemVer)
| Change | Bump |
| :--- | :--- |
| New FRs / user-visible features | **minor** (`1.1.0`, `2.1.0`) |
| Fix stages only (bugs, polish, no new FRs) | **patch** (`1.1.1`) |
| Breaking change to `%APPDATA%/InTerm/*.json` formats or SRS architecture | **major** (`2.0.0`) |

---

## 2. Release Workflow

```mermaid
flowchart LR
    A["Idea → BACKLOG.md (BL-xxx)"] --> B["Approve for release"]
    B --> C["SRS v2.x revision: add/revise FRs"]
    C --> D["Plan Milestone + Sprints here"]
    D --> E["Sprint loop (gate per sprint)"]
    E --> F["Release Gate"]
    F --> G["Cut: CHANGELOG [X.Y.Z] + version bump + git tag"]
```

1. **Plan:** Pick `BL-xxx` items, write them into the next SRS revision (with a Revision History row), then add the milestone and its sprints in §3 below.
2. **Branch:** The 2.0 port lives on `Refactor/Rust`. Per-sprint branches `s15-<slug>` may branch from it and merge when their exit gate passes. `main` stays on 1.1.x until the 2.0 cut, so `hotfix/1.1.x` remains possible.
3. **Sprint loop:** Pre-flight read (SRS, SPRINTS, CHANGELOG, DEVIATIONS, BACKLOG) → implement → exit gate → `CHANGELOG.md` → tracker (§4) → commit.
4. **Release Gate (2.0 onward):**
   - `cargo test --workspace` and `cargo clippy --workspace --all-targets -- -D warnings` pass on Windows, Linux and macOS (CI matrix).
   - `npm run build` is clean, and the release bundles build on each OS.
   - **Regression smoke pass** of `FR-1`–`FR-22` and all active `DEV-xxx` behaviors on each OS.
   - **Migration check:** `settings.json`, `history.json` and `workspaces.json` from the previous release load without loss.
   - **Efficiency check (Windows):** idle memory, idle CPU and heavy-output throughput are not worse than 1.1 (SRS v2.3 §6).
5. **Cut:** Rename `[Unreleased]` → `## [X.Y.Z] - YYYY-MM-DD`, bump the version (`frontend/package.json`, `Cargo.toml` workspace version, `tauri.conf.json`), commit `chore(release): vX.Y.Z`, and run `git tag -a vX.Y.Z`.
6. **Hotfix:** Branch `hotfix/X.Y.Z` from the tag → `FSn` → `[X.Y.Z]` changelog section → tag → merge back into `main`.

### Universal Definition of Done
1. **Spec Fidelity:** No feature without an `FR-xx` in the current SRS revision, and no silent drops of existing FRs.
2. **Hard DSA Rule:** Core state lives in `crates/interm-dsa/` (v1.x: `internal/dsa/`), built from scratch, with live `FR-11` counters.
3. **Deviation Discipline:** `DEV-013+` is reserved for genuine divergences from the current SRS. New features go through BACKLOG → SRS instead.
4. **Verification Before Claim:** The exit gate passes locally and in CI.
5. **Audit Trail:** `CHANGELOG.md` uses tag order `[Milestone|FS][Sprint][FR/DEV/BL]`, and the tracker in §4 is updated.
6. **Parity (M7):** Every ported module carries its v1.1 Go test cases as Rust tests. A module is done only when they all pass.

---

## 3. Active Milestone

### Milestone 7 — v2.0.0 "Rust Parity Port"

- **Release:** 2.0.0 (architecture change → major) · **SRS:** [v2.3](./SRS_Interm_v2.3.md) (draft)
- **Backlog:** `BL-015` (port). `BL-013` / `BL-014` follow in 2.1+ and are prepared only by the `ScreenModel` seam (S17).
- **Scope:** parity with `FR-1`–`FR-22` and the active deviations on **Windows 11, Linux and macOS**. No new features.
- **Approach:** UI-independent Rust crates plus a thin Tauri 2 shell that reuses the v1.1 xterm.js frontend unchanged except for `frontend/src/api.ts`. See the design doc.
- **Reference implementation:** the v1.1 Go code stays on the branch until the cut. When Go and Rust behavior differ, Go (as specified by SRS v2.2) wins unless SRS v2.3 says otherwise.
- **Batch intake:** As in [`BACKLOG.md` → Batch Intake](./BACKLOG.md). Feature requests that arrive during M7 are logged for 2.1, not added to M7.

#### SRS v2.3 Mapping
| SRS v2.3 item | Crate(s) | Sprint |
| :--- | :--- | :---: |
| §2 architecture, window, backdrop, app identity | `interm-app` | S15, S19 |
| §4 / `FR-11` six DSA modules + Inspector | `interm-dsa` | S16 |
| `FR-1` shell per OS + shell-integration contract, `FR-9` tree kill per OS, NFR batching | `interm-pty` | S16 |
| `FR-2`–`FR-8`, `FR-10`, `FR-18`–`FR-21` | `interm-core`, `interm-app`, `api.ts` | S17 |
| `FR-6` per-OS attention request | `interm-app` | S17 |
| `FR-12`–`FR-17` | `interm-workspace`, `interm-core` | S18 |
| `FR-22`, `DEV-010`, `DEV-011` | `interm-control`, `intermctl`, `interm-agentsetup` | S18 |
| Packaging (installer, `.dmg`, `.AppImage`/`.deb`), Release Gate | `scripts/`, `build/` | S19 |

```mermaid
flowchart LR
    S15["S15 Foundation + spikes"] --> S16["S16 DSA + PTY"] --> S17["S17 Core + UI bridge"]
    S17 --> S18["S18 Workspace + agent control"] --> S19["S19 Cross-platform hardening + packaging"] --> R["v2.0.0 Release Gate"]
```

---

### Sprint 15 — M7: Foundation & Spikes
- **SRS Coverage:** §2 (architecture, terminal emulation, window configuration)
- **Backlog Items:** `BL-015`
- **Why first:** the three riskiest unknowns (bundled ConPTY, OSC 7501 replies, translucency) decide deviations before anything is built on them.

#### Ordered Deliverables
0. **SRS v2.3 approval** (`docs/SRS_Interm_v2.3.md`): the developer reviews and approves the draft before Sprint 16 starts.
1. **Cargo workspace** at the repo root: `Cargo.toml` (workspace, shared `[workspace.package]` version `2.0.0-dev`, `[workspace.lints]` with `unsafe_code = "deny"` overridable per FFI module), empty member crates as listed in SRS v2.3 §7, `rust-toolchain.toml` (stable), `.gitignore` entries for `target/`.
2. **`interm-app` skeleton (Tauri 2):** frameless window, the existing `frontend/` as `frontendDist`/`devUrl` (Vite pinned to `127.0.0.1:5173`), app icons, and one hard-wired PTY streamed into the main xterm.js through a temporary `pty:output` event, to prove the bridge end to end.
3. **Spike A, bundled ConPTY:** confirm that `portable-pty` on Windows loads the bundled `conpty.dll` + `OpenConsole.exe` (as `internal/pty/conpty_dist.go` does) or define the minimal override. Pass: InTerm answers an `ESC]7501;?` probe and Claude Code reports OSC 7501 status through it (the S10 / `DEV-008` check).
4. **Spike B, backdrop:** `window-vibrancy` Acrylic/Mica on Windows with the v1.1 guardrails (transparent webview, dark-mode attribute, no `WS_SYSMENU` loss), `NSVisualEffectView` on macOS, and an assessment of Linux (KDE blur / GNOME) leading to a `DEV-013` entry if Linux falls back to solid.
5. **Spike C, Unix PTY + shell contract:** in WSL/VM and on the Mac, run a command through `$SHELL -lc` with the start sentinel and exit-code report. Confirm process-group kill takes down a `node` child.
6. **CI** (GitHub Actions): matrix `windows-latest`, `ubuntu-latest`, `macos-latest` running `cargo fmt --check`, `cargo clippy -D warnings`, `cargo test --workspace`, `npm ci && npm run build`. The Go test job stays alongside until the cut.
7. **Dev loop:** `scripts/dev.ps1` gains a Rust mode (`cargo tauri dev` / `cargo tauri build --debug`) that still never touches a running stable `InTerm.exe`. Add `scripts/dev.sh` for Linux/macOS.

#### Technical Notes
- Pin crate versions at sprint start (`tauri` 2.x, `portable-pty`, `window-vibrancy`, `interprocess`, `rmcp`, `sysinfo`, `serde`, `regex`, `clap`). None is a data-structure library, so the Hard DSA Rule is unaffected.
- Possible deviations: Linux translucency, Wayland attention requests, and macOS signing (decide unsigned vs notarized before S19).

#### Exit Gate
- The Tauri window shows a live PTY in xterm.js on Windows, Linux and macOS.
- Spikes A–C pass, or each failure has an approved `DEV-013+` entry.
- CI is green on all three OSes. `CHANGELOG.md` gets `[M7][S15][BL-015]`.

---

### Sprint 16 — M7: DSA & PTY Crates
- **SRS Coverage:** §4, `FR-11` (counters), `FR-1`, `FR-9`, NFR batching
- **Backlog Items:** `BL-015`

#### Ordered Deliverables
1. **`interm-dsa`**, one module per v1.1 file, each with its Go test cases ported first:
   - `process_stack.rs`: arena doubly linked list + ID map + PID index, including `MoveRelative`.
   - `attention_queue.rs`: binary min-heap + index map (CONFLICT=1 … RUNNING=4).
   - `command_trie.rs`: arena trie + fuzzy matcher (subsequence + bounded Damerau-Levenshtein).
   - `ring_buffer.rs`: 2,000-line circular buffer with eviction counters.
   - `collision_guard.rs`: key and port maps with prevented/bypassed counters.
   - `task_dag.rs`: adjacency list, Kahn's sort, DFS cycle path.
   - `stats.rs`: Inspector snapshot types with the same JSON field names as v1.1 `GetDSAStats`.
2. **`interm-pty`:**
   - `Session` (spawn, write, resize, kill, `contains_pid`).
   - `Batcher` (16 ms / 4 KB).
   - `shell` module (Windows: pwsh → powershell, `-EncodedCommand`; Unix: `$SHELL -lc` with the sentinel contract).
   - Per-OS `tree_kill` (Windows: Job Object + `taskkill` fallback; Unix: process group, SIGTERM → SIGKILL, Linux subreaper).
   - `ancestry` (PID + start time via `sysinfo`).
   - Port `internal/pty` tests and add Unix-only tests behind `#[cfg(unix)]`.

#### Technical Notes
- The public API of `interm-dsa` is fixed at the start of the sprint (types, method signatures, counters), so `interm-core` work in S17 can proceed against it.
- `unsafe` is allowed only in `interm-pty/src/os/{windows,unix}.rs`.

#### Exit Gate
- All ported `internal/dsa` and `internal/pty` test cases pass in `cargo test` on all three OSes. Inspector JSON matches a v1.1 snapshot fixture.
- Killing a pill-equivalent session leaves no orphaned `node` child on any OS.
- `CHANGELOG.md` gets `[M7][S16][BL-015][FR-11]` and `[M7][S16][BL-015][FR-9]`.

---

### Sprint 17 — M7: Core Orchestrator & UI Bridge
- **SRS Coverage:** `FR-1`–`FR-11`, `FR-18`–`FR-21`, `DEV-001`, `DEV-005`–`DEV-009`, `DEV-012`
- **Backlog Items:** `BL-015`

#### Ordered Deliverables
1. **`interm-core`:**
   - Manager and process lifecycle, auto-stack timer + Instant-Stack Keywords.
   - `scanner.rs` (decision, port and command-port regexes).
   - `program_status.rs` (OSC 7501 / BEL / OSC 9 / OSC 777 + probe reply, `AGY_CLI_OSC7501=on`).
   - Main-pane sanitization (`DEV-007`), history, settings (v1.1 JSON format, defaults on load), capture (`INTERM_CAPTURE_DIR`).
   - Collision checks and activity promotion.
   - Events go out through the `EventSink` trait; PTY output is read through the `ScreenModel` trait (v1.1 byte-stream behavior).
2. **`interm-app` bridge:**
   - The 35 Tauri commands that mirror the v1.1 Manager methods, and the 17 events with identical names and payloads.
   - Close interception (`FR-10`), per-OS attention request (`FR-6`), clipboard and window controls.
3. **`frontend/src/api.ts`:** `Call.ByName` → `invoke`, `Events.On` → `listen`, Wails window/clipboard → Tauri APIs; drag-region CSS. No other frontend file changes.
4. **Port the `internal/manager` tests**, including the `testdata/agents/*.jsonl` replays and the store-isolation rule (temporary directories, never the real data dir).

#### Exit Gate
- All ported manager tests pass. Agent fixture replays produce the same attention states as v1.1.
- Windows manual smoke against v1.1 side by side: auto-stack, pills, drawer, maximize, collision toast, history and fuzzy autocomplete, DSA Inspector, Safe Exit, attention blink and taskbar flash for Claude Code and Antigravity.
- `CHANGELOG.md` gets `[M7][S17][BL-015]` entries per FR group.

---

### Sprint 18 — M7: Workspace & Agent Control
- **SRS Coverage:** `FR-12`–`FR-17`, `FR-22`, `DEV-010`, `DEV-011`
- **Backlog Items:** `BL-015`

#### Ordered Deliverables
1. **`interm-workspace`:**
   - Detector, `tasks.json` (JSONC, `${workspaceFolder}`, `windows`/`linux`/`osx` overrides), Git status (`git status --porcelain=v2 --branch`).
   - Atomic JSON stores (`settings.json`, `history.json`, `workspaces.json`) in the per-OS data dir.
   - Quick actions per OS (`code .`, file manager), native folder picker, Open in New Window.
2. **`interm-control`:**
   - Line-delimited JSON-RPC 2.0 server and client with the same methods and error codes as v1.1.
   - Transport: named pipe with the v1.1 security descriptor on Windows, `0600` Unix socket on Linux/macOS.
   - Caller identity per OS, ownership rules, PID hiding for non-owners, bounded `wait`/`output`.
3. **`intermctl`:**
   - The CLI layer (all v1.1 commands and `--json`).
   - `mcp` mode built on `rmcp` with the same 9 tools and instructions text.
   - Ships next to the app (inside the bundle on macOS).
4. **`interm-agentsetup`:** Claude Code and Antigravity registration, Notification hook, skill files with the `installed-by: InTerm` marker, per-OS paths.
5. **Port the `internal/workspace`, `internal/control`, `internal/agentsetup` and `cmd/intermctl` tests.**

#### Exit Gate
- All ported tests pass on all three OSes.
- On each OS, Claude Code running inside an InTerm pill:
  - finds an existing dev server through `search_pills`
  - starts one with `run_in_pill` + `wait_until`
  - reads its output and stops it
  - is **denied** on a user-created pill
- The Notification hook makes the pill blink.
- `CHANGELOG.md` gets `[M7][S18][BL-015][FR-22]` and workspace entries.

---

### Sprint 19 — M7: Cross-Platform Hardening & Packaging
- **SRS Coverage:** all FRs (regression), §2 Distribution, §6 NFRs
- **Backlog Items:** `BL-015`

#### Ordered Deliverables
1. **Linux and macOS smoke** of `FR-1`–`FR-22` and the active DEVs. Fix in place, or log `DEV-0xx` for genuine platform gaps.
2. **Packaging:**
   - Windows: `scripts/release.ps1` moves to cargo with the same Inno Setup installer, winget ID and uninstall cleanup (`intermctl agents remove --reset-prompt`) as before, plus the portable zip.
   - macOS: Tauri bundler `.dmg` (signing decision from S15).
   - Linux: Tauri bundler `.AppImage` + `.deb`.
   - `SHA256SUMS.txt` covers every artifact.
3. **Efficiency check** against 1.1 on Windows (SRS v2.3 §6).
4. **Go removal plan:** the Go tree is deleted in the release commit, and AGENTS.md §4 guardrails are rewritten for the Rust layout.

#### Exit Gate
- The full Release Gate in §2 passes, including the migration check with real 1.1 data files.
- `CHANGELOG.md` gets `[M7][S19][BL-015]`. Ready for the developer to request the `v2.0.0` cut.

---

### Queued After 2.0 (not part of M7)

Reported 2026-12-15 against v1.1.0 and **deliberately deferred until after the 2.0 cut** (developer decision). M7 ports today's behavior unchanged, including these bugs, so parity with 1.1 can still be checked. The fixes then land once in the Rust code instead of twice.

#### Fix Stage 8 — Command dock & main-pane polish (first stage after 2.0.0)
| Item | Type | Fix (root cause in [`BACKLOG.md`](./BACKLOG.md)) | Touches |
| :---: | :---: | :--- | :--- |
| `BL-017` | Bug | Enter runs exactly what was typed; suggestions apply only when explicitly chosen. | `frontend/src/commandDock.ts` |
| `BL-018` | Bug | Minimum match quality in the fuzzy matcher; `clear`/`cls` recorded in history. | `crates/interm-dsa/src/command_trie.rs`, `interm-core` |
| `BL-019` | Bug | Ellipsis + tooltip for long suggestions. | `frontend/styles/shell.css`, `commandDock.ts` |
| `BL-016` | Bug | Extra blank lines between main-pane commands. Root cause first (needs a capture of an affected command). | `interm-core` main-pane sanitizer / frontend |

**Exit Gate:** a failing test for each bug before its fix. Typing `clear` + Enter with a long `$env:PATH = …` entry in history runs `clear`. No row overflows with a 200-character history entry. A captured blank-line case renders with a single separator line. `CHANGELOG.md` gets `[FS8][BL-0xx][FR-x]`.

#### Milestone 8 candidate (2.1.0, SRS v2.4)
- `BL-020` Remove a command from suggestions (FR-2/FR-8 revision, `CommandTrie` delete + Inspector counter).
- `BL-013` Headless libghostty-vt screen model (may also resolve `BL-016` if the cause is screen repaints).

### Decisions (resolved 2026-12-15)
| # | Decision |
| :---: | :--- |
| D6 | **2.0 is a parity port.** No new features; remote workspaces, pill overlays, Git UI and more agent CLIs start in 2.1+. |
| D7 | **Platforms:** Windows 11, Linux, macOS. The developer has a WSL/Linux VM and a real Mac for manual testing. |
| D8 | **Approach A:** UI-independent core crates + thin Tauri 2 shell reusing the xterm.js frontend. GPUI later replaces only the shell and the frontend. |
| D9 | **libghostty:** not in 2.0. A `ScreenModel` seam is added in S17; a headless libghostty-vt screen per pill is `BL-013` (2.1), and it is the planned emulation core for the GPUI front end (`BL-014`). |
| D10 | **Dock and main-pane bugs reported 2026-12-15 (`BL-016`–`BL-020`) wait until after 2.0.** They're not fixed in 1.1.x or during M7: the bugs go in FS8, and suggestion removal goes in M8 / SRS v2.4. |

<!-- Sprint template — copy per sprint:
### Sprint N — Milestone 7: <Title>
- **SRS Coverage:** FR-xx, FR-yy
- **Backlog Items:** BL-xxx
- **Prerequisites:** Sprint N-1 passed.

#### Ordered Deliverables
1. **<crate/module>** — <what>

#### Technical Notes
- <risks / DEV triggers>

#### Exit Gate
- <observable checks>
- `cargo test --workspace` passes on the CI matrix.
- Update `CHANGELOG.md` tagged `[M7][SN][FR-xx]`.
-->

---

## 4. Living Progress Tracker

### v2.0.0

| Item | Milestone | Scope Summary | Status | Gate Verified | Commit |
| :---: | :---: | :--- | :---: | :---: | :---: |
| **Docs** | M7 | SRS v2.3 draft, M7 sprint plan, BL-013–BL-015, design doc | `Done` | [ ] *(SRS approval pending)* | — |
| **Sprint 15** | M7 | Cargo workspace, Tauri shell, CI matrix, ConPTY / backdrop / Unix PTY spikes | `In Progress` (Windows gate passed 2026-12-15; Linux/macOS runs and CI pending) | [ ] | — |
| **Sprint 16** | M7 | `interm-dsa`, `interm-pty` | `Planned` | [ ] | — |
| **Sprint 17** | M7 | `interm-core`, Tauri bridge, `api.ts` | `Planned` | [ ] | — |
| **Sprint 18** | M7 | `interm-workspace`, `interm-control`, `intermctl`, `interm-agentsetup` | `Planned` | [ ] | — |
| **Sprint 19** | M7 | Linux/macOS hardening, packaging, Release Gate | `Planned` | [ ] | — |

<details>
<summary><b>v1.1.0 — Sprint 9–14 & FS6–FS7 (released, tag <code>v1.1.0</code>)</b></summary>

| Item | Milestone | Scope Summary |
| :---: | :---: | :--- |
| FS6 | — | Responsive strip, Tokyo Night Light, detached-command rollback, main scrollback |
| Sprint 9 | M6A | Dev build/relaunch tasks (`BL-008`), app & taskbar icon (`BL-004`) |
| Sprint 10 | M6A | Agent attention detection + blinking pill (`BL-005`, FR-6, `DEV-008`) |
| Sprint 11 | M6A | Maximize → main pane (`BL-001`), auto-maximize (`BL-007`), stack-bar fades (`BL-002`) |
| Sprint 12 | M6B | Named-pipe control server, ownership rules, `intermctl` (`BL-006`, FR-22, `DEV-010`) |
| Sprint 13 | M6B | MCP server, agent instructions, attention hook, agent setup (`BL-006`, `BL-005`, FR-22, `DEV-011`) |
| Sprint 14 | M6C | UI design rework (`BL-003`), attention bell (`DEV-012`), agent skill |
| FS7 | — | v1.1.0 user-test fixes |

Full deliverables and exit gates are in [`archive/SPRINTS_v1.1.md`](./archive/SPRINTS_v1.1.md).
</details>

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

Full deliverables and exit gates are in [`archive/SPRINTS_v1.0.md`](./archive/SPRINTS_v1.0.md).
</details>
