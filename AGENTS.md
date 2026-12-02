# AGENTS.md — InTerm Development Guidelines

## 1. Source of Truth
`docs/SRS_Interm_v2.1.md` is the authoritative specification for **InTerm**.
- **Read `docs/SRS_Interm_v2.1.md`, `docs/SPRINTS.md`, `CHANGELOG.md`, and `docs/DEVIATIONS.md` first** at the start of every session to align on requirements, sprint order, current progress, and any approved spec changes.
- **Do not invent features** outside the SRS, and do not silently drop or simplify any Functional Requirement (`FR-1` through `FR-17`).
- If a requirement in `docs/SRS_Interm_v2.1.md` is ambiguous, blocked by a Windows/Wails v3 constraint, or explicitly changed by the developer, pause to confirm the trade-off and **log the divergence in `docs/DEVIATIONS.md`**.

---

## 2. How to Execute `docs/SRS_Interm_v2.1.md`
Follow the **5 sequential milestones** defined in Section 7 of the SRS (broken into iterative sprints in `docs/SPRINTS.md`). Do not skip ahead to UI polish before backend data structures and ConPTY plumbing are verified.

1. **Milestone 1 — Pure Go DSA Core (`/internal/dsa/`)**
   - Implement all 6 structures from scratch in Go: `process_stack.go`, `attention_queue.go`, `command_trie.go` (including prefix + fuzzy matching), `ring_buffer.go`, `collision_guard.go`, and `task_dag.go`.
   - **Hard Rule:** Do not replace core DSA logic with ad-hoc slices or third-party data-structure libraries. Every structure must expose live operation counters for the `Ctrl+Shift+I` DSA Inspector (`FR-11`).
   - **Gate:** Write and pass `go test -v ./internal/dsa/...` before starting Milestone 2.
2. **Milestone 2 — Wails v3 Shell & ConPTY**
   - Configure Wails v3 for Windows (`Acrylic`/`Mica`/`Solid Dark` translucent backdrop, frameless window) with PowerShell (`pwsh` fallback to `powershell.exe`, `FR-1`) via ConPTY (16ms/4KB batched emitter) and `xterm.js`.
   - Implement the **Blended Pinned Command Dock** (`FR-2`: flush bottom dock with hairline divider, *not* a floating frosted-glass pill).
3. **Milestone 3 — Process Lifecycle, Liquid Glass Overlays & Safe Exit**
   - Wire up auto-stacking (`1500ms` timer, instant-stack keywords, `Ctrl+Enter`, `FR-3`), persistent `terminalPool.ts`, Top Process Stack Bar with Persistent / Auto-Dismiss Clean Exits modes (`FR-4`) and quick-controls (`FR-5`), Slide-Down Glass Drawer, Windows process-tree termination (`FR-9`), and the Safe Exit Confirmation Modal (`FR-10`).
4. **Milestone 4 — Intelligence, Guardrails & Inspector**
   - Connect `AttentionQueue` decision/port scanning + `Alt+D` (`FR-6`), `CollisionGuard` toast prompts (`FR-7`), `CommandTrie` ghost-text + fuzzy popover + `history.json` (`FR-8`), and the `Ctrl+Shift+I` Live DSA Inspector (`FR-11`).
5. **Milestone 5 — Workspace Detection, VS Code Tasks, Bookmarks & Options**
   - Wire up automatic workspace detection (`FR-12`), `task_dag.go` with `.vscode/tasks.json` (JSONC + `${workspaceFolder}`, `FR-13`), async Git status badge (`FR-14`), contextual quick-action chips (`code .`, `explorer .`, default task, `FR-15`), Saved Workspace Bookmarks (`FR-16`), and the Essential Options Menu (`FR-17`).

---

## 3. `CHANGELOG.md` Protocol
Maintain a `CHANGELOG.md` file in the repository root to track state across sessions and give the developer a clear audit trail.

### Rules
- **Create `CHANGELOG.md`** on the first task if it does not exist.
- **Update `CHANGELOG.md` immediately** after completing any Functional Requirement, Milestone, bug fix, or configuration change.
- **Always tag entries with their SRS ID** (e.g., `[FR-4]`, `[FR-8]`, `[M1]`) so progress maps 1:1 to `docs/SRS_Interm_v2.1.md`.
- **Keep entries factual and concise**—state what was built or fixed and which files were touched. Never log unverified or planned work as completed.

### Format (Keep a Changelog)
```markdown
# Changelog

## [Unreleased]

### Milestone 1 — Core Data Structures
#### Added
- [FR-3] Implemented `ProcessStack` (doubly linked list + hash map) with O(1) lookup/removal counters in `internal/dsa/process_stack.go`.
- [FR-8] Implemented `CommandTrie` with two-stage prefix + fuzzy search in `internal/dsa/command_trie.go`.

#### Fixed
- [FR-13] Handled trailing commas in `.vscode/tasks.json` JSONC parser (`internal/workspace/tasks.go`).
```
