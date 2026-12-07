import { icon } from "./icons";
import { playAttentionBell, isAttentionTone, type AttentionTone } from "./sound";
import "@xterm/xterm/css/xterm.css";
import "../styles/glass.css";
import "../styles/tokens.css";
import "../styles/shell.css";
import "../styles/modals.css";

import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import {
  api,
  copyToClipboard,
  readFromClipboard,
  type CollisionDetectedPayload,
  type ConfirmExitPayload,
  type AgentSetupStatus,
  agentSetupDone,
  type GitStatus,
  type OutputPayload,
  type ProcessStatePayload,
  type Settings,
  type WorkspaceBookmark,
  type WorkspaceState,
} from "./api";
import { CommandDock, type TagTarget } from "./commandDock";
import { TerminalPool, getXtermTheme } from "./terminalPool";
import { TopBar } from "./topBar";
import { GlassDrawer } from "./drawer";
import { StatsModal } from "./statsModal";
import { WorkspaceBar } from "./workspaceBar";
import { OptionsMenu } from "./optionsMenu";

/**
 * Universal Ctrl-based shortcuts (DEV-001) + legacy Alt aliases + TUI-safe Escape (S5):
 * - Plain `Esc` inside a focused terminal goes straight to the running CLI/AI agent (e.g. Claude, vim, man).
 * - `Shift+Esc` dismisses the Slide-Down Drawer from anywhere (including inside TUIs).
 */
function isGlobalShortcut(e: KeyboardEvent, fromTerminal = false): boolean {
  if (e.key === "Escape") {
    // Let plain Esc reach interactive TUIs/agents (claude, vim, man); Shift+Esc hides the drawer.
    return fromTerminal ? e.shiftKey : true;
  }
  if (e.shiftKey && !e.ctrlKey && !e.altKey && (e.key === "PageUp" || e.key === "PageDown")) {
    return true;
  }
  if (e.ctrlKey && e.key === "Tab") return true;

  const k = e.key.toLowerCase();
  if (e.ctrlKey && !e.altKey) {
    if (!e.shiftKey && ((k >= "1" && k <= "9") || k === "w" || k === ",")) {
      return true;
    }
    if (e.shiftKey && (k === "i" || k === "w" || k === "d" || k === "r" || k === "x")) {
      return true;
    }
  }
  if (e.altKey && !e.ctrlKey) {
    if ((k >= "1" && k <= "9") || k === "d" || k === "r" || k === "k") {
      return true;
    }
  }
  return false;
}

function applyAppearance(
  settings: Pick<Settings, "windowBackdrop" | "theme">,
  mainTerm?: Terminal,
  pool?: TerminalPool,
): void {
  const theme = settings.theme === "dark" ? "dark" : "light";
  document.body.dataset.backdrop = settings.windowBackdrop || "acrylic";
  document.body.dataset.theme = theme;
  if (mainTerm) {
    mainTerm.options.theme = getXtermTheme(theme);
  }
  if (pool) {
    pool.setTheme(theme);
  }
}

// The banner's "InTerm" in the theme accent (--accent), as a 24-bit SGR sequence (was a fixed cyan).
function accentSgr(): string {
  const hex = getComputedStyle(document.body).getPropertyValue("--accent").trim();
  const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex);
  if (!m) return "\x1b[1m";
  return `\x1b[1;38;2;${parseInt(m[1], 16)};${parseInt(m[2], 16)};${parseInt(m[3], 16)}m`;
}

// FR-6 / DEV-012: bell when a pill starts waiting (Options → Window → "Sound when a pill needs you")
let attentionTone: AttentionTone | null = "pure-tap"; // null = sound off (FR-6 / DEV-012)
function toneOf(s: Pick<Settings, "attentionSound" | "attentionTone">): AttentionTone | null {
  if (s.attentionSound === false) return null;
  return isAttentionTone(s.attentionTone) ? s.attentionTone : "pure-tap";
}

async function bootstrap(): Promise<void> {
  const hostEl = document.getElementById("main-terminal-mount") as HTMLDivElement;
  const exitModal = document.getElementById("exit-modal") as HTMLDivElement;
  const collisionToast = document.getElementById("collision-toast") as HTMLDivElement;

  // Transparent xterm.js main viewport (SRS Section 2) with copy/paste & deep scrollback (FS1, S6)
  const mainTerm = new Terminal({
    allowTransparency: true,
    cursorBlink: true,
    fontFamily: '"Cascadia Code", "JetBrains Mono", Consolas, monospace',
    fontSize: 13.5,
    lineHeight: 1.25,
    scrollback: 10000,
    theme: getXtermTheme("light"),
  });

  // Bounded chunk log tagged by sourceId so a foreground command promoted to its own pill
  // can have its warmup echo/output cleanly erased from the main terminal without losing prior history (S6).
  const MAX_MAIN_HISTORY_BYTES = 512 * 1024;
  let mainHistoryChunks: Array<{ sourceId: string | null; data: string }> = [];
  let mainHistoryBytes = 0;
  const promotedProcIds = new Set<string>();

  const writeMain = (data: string, sourceId: string | null = null): void => {
    if (!data) return;
    if (sourceId && promotedProcIds.has(sourceId)) return;
    mainHistoryChunks.push({ sourceId, data });
    mainHistoryBytes += data.length;
    while (mainHistoryBytes > MAX_MAIN_HISTORY_BYTES && mainHistoryChunks.length > 1) {
      const dropped = mainHistoryChunks.shift();
      if (dropped) mainHistoryBytes -= dropped.data.length;
    }
    mainTerm.write(data);
  };

  const writelnMain = (line: string): void => {
    writeMain(`${line}\r\n`, null);
  };

  const rollbackMainSource = (sourceId: string): void => {
    promotedProcIds.add(sourceId);
    let removed = false;
    const kept: Array<{ sourceId: string | null; data: string }> = [];
    let bytes = 0;
    for (const chunk of mainHistoryChunks) {
      if (chunk.sourceId === sourceId) {
        removed = true;
        continue;
      }
      kept.push(chunk);
      bytes += chunk.data.length;
    }
    if (!removed) return;

    mainHistoryChunks = kept;
    mainHistoryBytes = bytes;

    const buf = mainTerm.buffer.active;
    const wasAtBottom = buf.viewportY >= buf.baseY;
    const prevY = buf.viewportY;
    mainTerm.reset();

    const replay = kept.map((c) => c.data).join("");
    if (replay) {
      mainTerm.write(replay, () => {
        if (!wasAtBottom) {
          mainTerm.scrollToLine(Math.min(prevY, mainTerm.buffer.active.baseY));
        }
      });
    }
  };

  mainTerm.attachCustomKeyEventHandler((ev: KeyboardEvent) => {
    if (ev.type === "keydown") {
      const k = ev.key.toLowerCase();
      // Copy selected text with Ctrl+C (when text is selected) or Ctrl+Shift+C
      if (ev.ctrlKey && !ev.altKey && k === "c" && (ev.shiftKey || mainTerm.hasSelection())) {
        const sel = mainTerm.getSelection();
        if (sel) {
          ev.preventDefault();
          void copyToClipboard(sel);
          mainTerm.clearSelection();
          return false;
        }
      }
      // Paste into active foreground session with Ctrl+Shift+V
      if (ev.ctrlKey && ev.shiftKey && !ev.altKey && k === "v") {
        ev.preventDefault();
        void readFromClipboard().then((text) => {
          if (text) void api.sendInput("main", text);
        });
        return false;
      }
    }
    return !isGlobalShortcut(ev, true);
  });

  // Right-click copies selected output text in main viewport
  hostEl.addEventListener("contextmenu", (ev) => {
    if (mainTerm.hasSelection()) {
      ev.preventDefault();
      void copyToClipboard(mainTerm.getSelection());
      mainTerm.clearSelection();
    }
  });

  const fitAddon = new FitAddon();
  mainTerm.loadAddon(fitAddon);
  mainTerm.open(hostEl);

  const syncResize = () => {
    const buf = mainTerm.buffer.active;
    const wasAtBottom = buf.viewportY >= buf.baseY;
    const prevY = buf.viewportY;
    fitAddon.fit();
    if (!wasAtBottom) {
      mainTerm.scrollToLine(prevY);
    }
    void api.resize("main", mainTerm.cols, mainTerm.rows);
  };
  requestAnimationFrame(syncResize);
  new ResizeObserver(() => requestAnimationFrame(syncResize)).observe(hostEl);

  mainTerm.onData((data) => {
    void api.sendInput("main", data);
  });

  // Persistent xterm.js pool for stacked processes (FR-3)
  const pool = new TerminalPool({
    onInput: (processId, data) => void api.sendInput(processId, data),
    onResize: (processId, cols, rows) => void api.resize(processId, cols, rows),
    isGlobalShortcut: (ev) => isGlobalShortcut(ev, true),
  });

  let drawer: GlassDrawer;
  let topBar: TopBar;

  // Clicking an already-open pill toggles the drawer (or its main-pane takeover) closed (FS1, FR-20)
  const focusProcess = (processId: string, allowToggle = true, maximize?: boolean) => {
    if (allowToggle && drawer.isOpen() && drawer.getActiveId() === processId) {
      drawer.close();
      return;
    }
    const payload = topBar.get(processId);
    if (!payload) return;
    topBar.setActive(processId);
    drawer.open(payload, maximize);
  };

  const restartProcess = async (processId: string) => {
    const wasOpen = drawer.getActiveId() === processId;
    const wasMaximized = wasOpen && drawer.isMaximized();
    const res = await api.restartProcess(processId);
    if (wasOpen && res?.processId) {
      window.setTimeout(() => focusProcess(res.processId!, false, wasMaximized), 80);
    }
  };

  const killOrDismissProcess = async (processId: string) => {
    if (drawer.getActiveId() === processId) {
      drawer.close();
    }
    await api.killOrDismissProcess(processId);
  };

  // Closing a modal/popover returns focus to whatever owns the main pane: focusing the dock would end a
  // pill's main-pane takeover (FR-20), so a maximized pill gets its terminal focus back instead.
  const refocusAfterOverlay = () => {
    if (drawer.isMaximized()) {
      pool.focusMounted();
    } else {
      dock.focus();
    }
  };

  // Blended Pinned Command Dock with `@` output tagging, path autofill, and CommandTrie (FR-2, FR-8, FS1, S5)
  const dock = new CommandDock({
    onFocus: () => {
      // S5/FR-20: focusing the main prompt dock while a pill owns the main pane restores the main terminal
      if (drawer.isOpen() && drawer.isMaximized()) {
        drawer.close();
      }
    },
    onSubmit: (command, forceStack) => {
      // S5: Running a foreground command in the main dock hides any open pill drawer
      if (!forceStack && drawer.isOpen()) {
        drawer.close();
      }
      void api.executeCommand(command, forceStack);
    },
    onQueryAutocomplete: (query) => api.searchCommands(query, 5),
    onQueryPath: (input) => api.completePath(input, 6),
    onGetTagTargets: (): TagTarget[] => {
      const targets: TagTarget[] = [
        {
          id: "main",
          tag: "@main",
          label: "Main Terminal",
          subtitle: "last foreground output",
        },
      ];
      topBar.listAll().forEach((item, idx) => {
        const p = item.process;
        const portPart = p.port ? `:${p.port} · ` : "";
        targets.push({
          id: p.id,
          tag: `@${idx + 1}`,
          label: p.label || p.command,
          subtitle: `${portPart}${p.status}`,
        });
      });
      return targets;
    },
    onGetLastOutput: (targetId) => api.getLastOutput(targetId, 15),
    onInterrupt: () => {
      void api.sendInput("main", "\x03");
    },
  });

  topBar = new TopBar({
    onFocus: (id) => focusProcess(id, true),
    onMaximize: (id) => focusProcess(id, false, true),
    onRestart: (id) => void restartProcess(id),
    onKillOrDismiss: (id) => void killOrDismissProcess(id),
    onReorder: (sourceId, targetId, after) => void api.reorderProcess(sourceId, targetId, after),
    onAttentionStart: () => {
      if (attentionTone) playAttentionBell(attentionTone); // FR-6 / DEV-012
    },
  });

  drawer = new GlassDrawer(pool, {
    onRestart: (id) => void restartProcess(id),
    onKillOrDismiss: (id) => void killOrDismissProcess(id),
    onClose: () => {
      topBar.setActive(null);
      dock.focus();
    },
  });

  // Live DSA Inspector Modal (FR-11: Ctrl+Shift+I or :stats)
  const statsModal = new StatsModal(
    () => api.getDSAStats(),
    () => refocusAfterOverlay(),
  );

  // Essential Options & Settings Menu (FR-17: Ctrl+, or Ctrl+Shift+W)
  const optionsMenu = new OptionsMenu(
    {
      exitPillMode: "persistent",
      autoStackTimeoutMs: 1500,
      instantStackKeywords: ["claude", "npm run dev", "pnpm dev", "dotnet watch", "vite", "uvicorn"],
      windowBackdrop: "acrylic",
      theme: "light",
      flashTaskbarOnAttention: true,
      attentionSound: true,
      attentionTone: "pure-tap",
      newPillView: "maximize",
      agentSetupPrompted: false,
    },
    {
      onSwitchWorkspace: (path) => api.switchWorkspace(path),
      onOpenNewWindow: (path) => api.openWorkspaceInNewWindow(path),
      onBookmarkCurrent: (name) => api.bookmarkCurrentWorkspace(name),
      onPickAndBookmark: () => api.pickAndBookmarkWorkspace(),
      onRenameWorkspace: (path, newName) => api.renameWorkspace(path, newName),
      onRemoveWorkspace: (path) => api.removeWorkspace(path),
      onUpdateSettings: (next) => api.updateSettings(next),
      onOpenDSAInspector: () => statsModal.open(),
      onClose: () => refocusAfterOverlay(),
    },
  );

  // Workspace Status, Quick-Actions, Tasks Popover & Floating Workspaces Bubbles (FR-13..FR-16, FS1)
  const workspaceBar = new WorkspaceBar({
    onOpenVSCode: () => void api.openInVSCode(),
    onOpenExplorer: () => void api.openInExplorer(),
    onRunTask: (label, forceStack) => void api.runVSCodeTask(label, forceStack),
    onToggleOptions: () => optionsMenu.toggle(),
    onSwitchWorkspace: (path) => api.switchWorkspace(path),
    onOpenNewWindow: (path) => api.openWorkspaceInNewWindow(path),
    onBookmarkCurrent: () => api.bookmarkCurrentWorkspace(""),
    onPickAndBookmark: () => api.pickAndBookmarkWorkspace(),
  });

  // Collision Guard Frosted Decision Toast (FR-7)
  const hideCollisionToast = () => {
    collisionToast.classList.add("hidden");
    collisionToast.innerHTML = "";
  };

  const showCollisionToast = (payload: CollisionDetectedPayload) => {
    collisionToast.innerHTML = `
      <div class="toast-title">${icon("triangle-alert", 16)}<span>${
        payload.match.kind === "PORT" ? "That port is already in use" : "Already running"
      }</span></div>
      <div class="toast-body">
        <code>${escapeHTML(payload.existingLabel || payload.command)}</code> ${
          payload.match.kind === "PORT" ? "already listens on that port." : "is already running in a pill."
        }
      </div>
      <div class="toast-actions">
        <button id="col-focus" class="glass-btn glass-btn-primary">Show it</button>
        <button id="col-restart" class="glass-btn">${icon("rotate-cw", 14)}<span>Restart it</span></button>
        <button id="col-run" class="glass-btn glass-btn-danger">Run anyway</button>
      </div>
    `;
    collisionToast.classList.remove("hidden");

    document.getElementById("col-focus")?.addEventListener("click", () => {
      hideCollisionToast();
      focusProcess(payload.match.existingProcessId, false);
    });
    document.getElementById("col-restart")?.addEventListener("click", () => {
      hideCollisionToast();
      void restartProcess(payload.match.existingProcessId);
    });
    document.getElementById("col-run")?.addEventListener("click", () => {
      hideCollisionToast();
      void api.executeCommandBypassCollision(payload.command, payload.forceStack);
    });
  };

  // Safe Exit Confirmation Modal (FR-10)
  const showExitModal = (payload: ConfirmExitPayload) => {
    const running = (payload.processes ?? []).filter((p) => p.status === "RUNNING");
    // FR-22 (S13): name agent-owned pills and the pill that started them
    const all = payload.processes ?? [];
    const ownerName = (id: string) => {
      const o = all.find((x) => x.id === id);
      return o ? o.label || o.command : id;
    };
    const agentCount = running.filter((p) => p.ownerId).length;
    const listHtml = running
      .map((p) => {
        const agent = p.ownerId
          ? ` <span class="pill-agent exit-agent-tag" title="Started by an AI agent">agent · ${escapeHTML(ownerName(p.ownerId))}</span>`
          : "";
        return `<li><span class="status-dot"></span><code>${escapeHTML(p.label || p.command)}</code>${agent}</li>`;
      })
      .join("");
    exitModal.innerHTML = `
      <div class="modal-card modal-entering compact" role="alertdialog">
        <div class="modal-header">
          <span class="modal-title">Close InTerm?</span>
        </div>
        <div class="modal-body">
          <p class="exit-summary">
            ${payload.runningCount} pill${payload.runningCount === 1 ? " is" : "s are"} still running. Closing InTerm stops
            ${payload.runningCount === 1 ? "it" : "them"} and every process ${payload.runningCount === 1 ? "it" : "they"} started.
            ${agentCount ? `${agentCount} ${agentCount === 1 ? "was" : "were"} started by an AI agent.` : ""}
          </p>
          ${listHtml ? `<ul class="exit-list">${listHtml}</ul>` : ""}
        </div>
        <div class="modal-footer">
          <button id="exit-cancel" class="glass-btn">Cancel</button>
          <button id="exit-kill-all" class="glass-btn glass-btn-danger">Stop all and close</button>
        </div>
      </div>
    `;
    exitModal.classList.remove("hidden");

    const card = exitModal.querySelector(".modal-card");
    card?.addEventListener("animationend", () => card.classList.remove("modal-entering"), { once: true });

    document.getElementById("exit-cancel")?.addEventListener("click", () => {
      exitModal.classList.add("hidden");
      refocusAfterOverlay();
    });
    document.getElementById("exit-kill-all")?.addEventListener("click", () => {
      void api.killAllAndExit();
    });
  };

  // Global keyboard-first shortcuts (Universal Ctrl-based + legacy Alt aliases)
  window.addEventListener(
    "keydown",
    (e: KeyboardEvent) => {
      const key = e.key.toLowerCase();

      if (e.key === "Escape") {
        if (!exitModal.classList.contains("hidden")) {
          e.preventDefault();
          exitModal.classList.add("hidden");
          refocusAfterOverlay();
          return;
        }
        if (optionsMenu.isOpen()) {
          e.preventDefault();
          optionsMenu.close();
          return;
        }
        if (statsModal.isOpen()) {
          e.preventDefault();
          statsModal.close();
          return;
        }
        if (workspaceBar.isAnyPopoverOpen()) {
          e.preventDefault();
          workspaceBar.closeAllPopovers();
          refocusAfterOverlay();
          return;
        }
        if (!collisionToast.classList.contains("hidden")) {
          e.preventDefault();
          hideCollisionToast();
          refocusAfterOverlay();
          return;
        }
        if (drawer.isOpen()) {
          // S5: If focus is inside the pill's interactive xterm.js terminal, let plain `Esc` pass
          // straight through to the CLI / AI agent (e.g. Claude, vim). Use `Shift+Esc` to hide drawer.
          const activeEl = document.activeElement as HTMLElement | null;
          const focusedInsideDrawerTerm = Boolean(activeEl?.closest("#drawer-terminal-host, #takeover-terminal-host"));
          if (focusedInsideDrawerTerm && !e.shiftKey) {
            return;
          }
          e.preventDefault();
          drawer.close();
          return;
        }
      }

      // Shift+PageUp / Shift+PageDown: Scroll main terminal history from anywhere (S6)
      if (
        e.shiftKey &&
        !e.ctrlKey &&
        !e.altKey &&
        (e.key === "PageUp" || e.key === "PageDown") &&
        !drawer.isOpen() &&
        !optionsMenu.isOpen() &&
        !statsModal.isOpen() &&
        exitModal.classList.contains("hidden")
      ) {
        e.preventDefault();
        mainTerm.scrollPages(e.key === "PageUp" ? -1 : 1);
        return;
      }

      // Ctrl+, or Ctrl+Shift+W: Toggle Settings & Options Menu (FR-17)
      if ((e.ctrlKey && !e.shiftKey && !e.altKey && key === ",") || (e.ctrlKey && e.shiftKey && key === "w")) {
        e.preventDefault();
        workspaceBar.closeAllPopovers();
        if (statsModal.isOpen()) statsModal.close();
        optionsMenu.toggle();
        return;
      }

      // Ctrl+Shift+I: Toggle Live DSA Inspector (FR-11)
      if (e.ctrlKey && e.shiftKey && key === "i") {
        e.preventDefault();
        workspaceBar.closeAllPopovers();
        if (optionsMenu.isOpen()) optionsMenu.close();
        statsModal.toggle();
        return;
      }

      // Ctrl+Tab: Cycle through stacked processes
      if (e.ctrlKey && e.key === "Tab") {
        e.preventDefault();
        const nextId = topBar.getNextId(drawer.getActiveId());
        if (nextId) focusProcess(nextId, false);
        return;
      }

      // Ctrl+1..9 (or Alt+1..9): Toggle/focus stacked process by Top Bar position
      if (((e.ctrlKey && !e.shiftKey && !e.altKey) || (e.altKey && !e.ctrlKey)) && key >= "1" && key <= "9") {
        e.preventDefault();
        const item = topBar.getByPosition(Number(key));
        if (item) focusProcess(item.process.id, true);
        return;
      }

      // Ctrl+Shift+D (or Alt+D): Focus highest-priority process from AttentionQueue (FR-6)
      if ((e.ctrlKey && e.shiftKey && key === "d") || (e.altKey && !e.ctrlKey && key === "d")) {
        e.preventDefault();
        void api.getHighestPriorityProcessID().then((topId) => {
          if (topId) focusProcess(topId, false);
        });
        return;
      }

      // Ctrl+Shift+R (or Alt+R): Restart focused stacked process (FR-5)
      if ((e.ctrlKey && e.shiftKey && key === "r") || (e.altKey && !e.ctrlKey && key === "r")) {
        const activeId = drawer.getActiveId();
        if (activeId) {
          e.preventDefault();
          void restartProcess(activeId);
        }
        return;
      }

      // Ctrl+W / Ctrl+Shift+X (or Alt+K): Kill/Dismiss focused stacked process (FR-5, FR-9)
      if (
        (e.ctrlKey && !e.shiftKey && !e.altKey && key === "w") ||
        (e.ctrlKey && e.shiftKey && key === "x") ||
        (e.altKey && !e.ctrlKey && key === "k")
      ) {
        const activeId = drawer.getActiveId();
        if (activeId) {
          e.preventDefault();
          void killOrDismissProcess(activeId);
        }
        return;
      }
    },
    true,
  );

  // Top bar: options button and Windows caption buttons (DESIGN_SYSTEM.md §4.3)
  document.getElementById("btn-min")?.addEventListener("click", () => void api.minimize());
  document.getElementById("btn-max")?.addEventListener("click", () => void api.toggleMaximize());
  // Windows caption glyphs: Maximize (E922) becomes Restore (E923) while maximized. Checked on resize only.
  const btnMax = document.getElementById("btn-max");
  const syncMaxGlyph = async (): Promise<void> => {
    const max = await api.isMaximized().catch(() => false);
    if (!btnMax) return;
    btnMax.textContent = max ? "" : "";
    btnMax.title = max ? "Restore" : "Maximize";
    btnMax.setAttribute("aria-label", btnMax.title);
  };
  let maxGlyphTimer = 0;
  window.addEventListener("resize", () => {
    window.clearTimeout(maxGlyphTimer);
    maxGlyphTimer = window.setTimeout(() => void syncMaxGlyph(), 120);
  });
  void syncMaxGlyph();
  document.getElementById("btn-close")?.addEventListener("click", () => void api.closeWindow());

  // Subscribe to backend events
  api.on<OutputPayload>("pty:output", (payload) => {
    if (!payload) return;
    if (payload.targetId === "main") {
      writeMain(payload.data, payload.sourceId ?? null);
    } else {
      pool.write(payload.targetId, payload.data);
    }
  });

  api.on<{ targetId: string }>("pty:clear", (payload) => {
    if (payload?.targetId === "main") {
      mainHistoryChunks = [];
      mainHistoryBytes = 0;
      mainTerm.clear();
    }
  });

  // S5: Seamless interactive focus handoff for read-only/pager commands (`man`, `less`, `more`, `git log`)
  api.on<{ command: string; interactive: boolean }>("pty:fg_started", (payload) => {
    if (payload?.interactive) {
      dock.setInteractiveStatus(true);
      requestAnimationFrame(() => mainTerm.focus());
    }
  });

  api.on<{ command: string; exitCode: number }>("pty:command_done", () => {
    dock.setInteractiveStatus(false);
    if (!drawer.isOpen() && !optionsMenu.isOpen() && !statsModal.isOpen()) {
      dock.focus();
    }
  });

  api.on<{ cwd: string }>("pty:cwd", (payload) => {
    if (payload?.cwd) {
      workspaceBar.setCwd(payload.cwd);
      optionsMenu.setCwd(payload.cwd);
    }
  });

  api.on<WorkspaceState>("workspace:updated", (ws) => {
    if (!ws) return;
    workspaceBar.setWorkspace(ws);
    optionsMenu.setBookmarks(ws.bookmarks ?? []);
  });

  api.on<GitStatus>("workspace:git", (git) => {
    workspaceBar.setGitStatus(git);
  });

  api.on<WorkspaceBookmark[]>("workspace:bookmarks", (bms) => {
    if (Array.isArray(bms)) {
      workspaceBar.setBookmarks(bms);
      optionsMenu.setBookmarks(bms);
    }
  });

  api.on<Settings>("settings:updated", (settings) => {
    if (!settings) return;
    applyAppearance(settings, mainTerm, pool);
    optionsMenu.setSettings(settings);
    attentionTone = toneOf(settings);
  });

  api.on<ProcessStatePayload>("process:added", (payload) => {
    if (!payload?.process) return;
    if (payload.promotedFromMain) {
      rollbackMainSource(payload.process.id);
    }
    pool.ensure(payload.process.id, payload.initialReplay);
    topBar.upsert(payload);
    // FR-21 New-Pill View: the backend decides which new pills open in the main pane (never restored,
    // later task-batch or agent pills). A promoted foreground command keeps its output visually in place.
    if (payload.openView === "maximize") {
      const added = topBar.get(payload.process.id);
      if (added) {
        topBar.setActive(payload.process.id);
        drawer.open(added, true);
      }
    }
  });

  api.on<ProcessStatePayload>("process:updated", (payload) => {
    if (!payload?.process) return;
    topBar.upsert(payload);
    drawer.sync(payload);
  });

  api.on<{ order: string[]; promotedId?: string }>("process:reordered", (payload) => {
    if (payload?.order) {
      topBar.applyOrder(payload.order, payload.promotedId);
    }
  });

  api.on<{ id: string }>("process:removed", (payload) => {
    if (!payload?.id) return;
    if (drawer.getActiveId() === payload.id) {
      drawer.close();
    }
    topBar.remove(payload.id);
    pool.dispose(payload.id);
  });

  api.on<CollisionDetectedPayload>("collision:detected", (payload) => {
    if (payload?.match) showCollisionToast(payload);
  });

  api.on<{ toggle: boolean }>("ui:toggle_stats", () => {
    workspaceBar.closeAllPopovers();
    if (optionsMenu.isOpen()) optionsMenu.close();
    statsModal.toggle();
  });

  api.on<ConfirmExitPayload>("app:confirm_exit", (payload) => {
    if (payload) showExitModal(payload);
  });

  // DEV-011 (S13): first-launch offer to connect installed AI agents (MCP server + Claude hook). Answering,
  // dismissing or ignoring it records the prompt; Options -> AI Agents keeps the one-click button.
  const agentToast = document.getElementById("agent-toast") as HTMLDivElement;
  const markAgentPrompted = async () => {
    const cur = await api.getSettings();
    if (!cur.agentSetupPrompted) await api.updateSettings({ ...cur, agentSetupPrompted: true });
  };
  const promptAgentSetup = async () => {
    let st: AgentSetupStatus;
    try {
      st = await api.agentSetupStatus();
    } catch {
      return;
    }
    const found = [st.claude.installed && "Claude Code", st.antigravity.installed && "Antigravity"].filter(Boolean) as string[];
    if (!found.length) return; // no agent yet: ask again on a later launch
    if (agentSetupDone(st)) {
      void markAgentPrompted();
      return;
    }
    agentToast.innerHTML = `
      <div class="toast-title">${icon("bot", 16)}<span>Connect ${escapeHTML(found.join(" and "))} to InTerm?</span></div>
      <div class="toast-body agent-toast-body">
        Agents will run dev servers as pills you can see, and pills blink when an agent needs your permission.
        Adds the InTerm MCP server and its skill${st.claude.installed ? ", plus a Claude Code notification hook" : ""}. You can remove it in Options → AI Agents.
      </div>
      <div class="toast-actions">
        <button id="agent-setup-yes" class="glass-btn glass-btn-primary">Set up</button>
        <button id="agent-setup-no" class="glass-btn">Not now</button>
      </div>
    `;
    agentToast.classList.remove("hidden");
    const close = () => {
      window.clearTimeout(autoHide);
      agentToast.classList.add("hidden");
      agentToast.innerHTML = "";
      void markAgentPrompted();
    };
    const autoHide = window.setTimeout(close, 45_000);
    document.getElementById("agent-setup-no")?.addEventListener("click", close);
    document.getElementById("agent-setup-yes")?.addEventListener("click", async (ev) => {
      const btn = ev.currentTarget as HTMLButtonElement;
      btn.disabled = true;
      btn.textContent = "Setting up…";
      window.clearTimeout(autoHide);
      const after = await api.setUpAgents();
      const err = after.claude.error || after.antigravity.error;
      const body = agentToast.querySelector(".toast-body");
      if (body) {
        body.textContent = err
          ? `Setup finished with a problem: ${err}. See Options → AI Agents.`
          : "Done. Restart any agent that is already running to load the InTerm tools.";
      }
      agentToast.querySelector(".toast-actions")?.remove();
      window.setTimeout(close, err ? 12_000 : 5_000);
    });
  };

  // Load initial backend state
  try {
    const state = await api.getInitState();
    dock.setHistory(state.history ?? []);
    if (state.settings) {
      applyAppearance(state.settings, mainTerm, pool);
      attentionTone = toneOf(state.settings);
      optionsMenu.setState(state.settings, state.workspace?.bookmarks ?? [], state.cwd);
      optionsMenu.setVersion(state.version);
    }
    if (state.workspace) {
      workspaceBar.setWorkspace(state.workspace);
    } else {
      workspaceBar.setCwd(state.cwd);
    }

    for (const proc of state.processes ?? []) {
      pool.ensure(proc.process.id);
    }
    topBar.setAll(state.processes ?? []);
    if (state.settings && !state.settings.agentSetupPrompted) void promptAgentSetup();

    writelnMain(
      `${accentSgr()}InTerm\x1b[0m · Shell: \x1b[32m${state.shell.kind}\x1b[0m (${state.shell.path})`,
    );
    writelnMain(`\x1b[90mWorking Directory: ${state.cwd}\x1b[0m`);
    if (state.workspace?.tasks?.length) {
      writelnMain(
        `\x1b[90mWorkspace Tasks (${state.workspace.tasks.length}): ${state.workspace.tasks.map((t) => t.label).join(", ")}\x1b[0m`,
      );
    }
  } catch (err) {
    writelnMain(`\x1b[31mFailed to initialize InTerm backend: ${String(err)}\x1b[0m`);
  }

  dock.focus();
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

void bootstrap();
