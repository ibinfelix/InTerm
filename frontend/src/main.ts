import "@xterm/xterm/css/xterm.css";
import "../styles/glass.css";

import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import {
  api,
  type CollisionDetectedPayload,
  type ConfirmExitPayload,
  type GitStatus,
  type OutputPayload,
  type ProcessStatePayload,
  type Settings,
  type WorkspaceBookmark,
  type WorkspaceState,
} from "./api";
import { CommandDock } from "./commandDock";
import { TerminalPool } from "./terminalPool";
import { TopBar } from "./topBar";
import { GlassDrawer } from "./drawer";
import { StatsModal } from "./statsModal";
import { WorkspaceBar } from "./workspaceBar";
import { OptionsMenu } from "./optionsMenu";

function isGlobalShortcut(e: KeyboardEvent): boolean {
  if (e.key === "Escape") return true;
  if (e.ctrlKey && e.key === "Tab") return true;
  if (e.ctrlKey && e.shiftKey && (e.key.toLowerCase() === "i" || e.key.toLowerCase() === "w")) {
    return true;
  }
  if (e.altKey) {
    const k = e.key.toLowerCase();
    if ((k >= "1" && k <= "9") || k === "d" || k === "r" || k === "k") {
      return true;
    }
  }
  return false;
}

function applyBackdropClass(mode: Settings["windowBackdrop"]): void {
  if (mode === "solid") {
    document.body.dataset.backdrop = "solid";
  } else {
    delete document.body.dataset.backdrop;
  }
}

async function bootstrap(): Promise<void> {
  const hostEl = document.getElementById("main-terminal-host") as HTMLDivElement;
  const exitModal = document.getElementById("exit-modal") as HTMLDivElement;
  const collisionToast = document.getElementById("collision-toast") as HTMLDivElement;

  // Transparent xterm.js main viewport (SRS Section 2)
  const mainTerm = new Terminal({
    allowTransparency: true,
    cursorBlink: true,
    fontFamily: '"Cascadia Code", "JetBrains Mono", Consolas, monospace',
    fontSize: 13.5,
    lineHeight: 1.25,
    scrollback: 5000,
    theme: {
      background: "#00000000",
      foreground: "#eceff4",
      cursor: "#6ee7ff",
      selectionBackground: "rgba(110, 231, 255, 0.25)",
      black: "#1e222a",
      red: "#f87171",
      green: "#34d399",
      yellow: "#fbbf24",
      blue: "#60a5fa",
      magenta: "#c084fc",
      cyan: "#6ee7ff",
      white: "#e2e8f0",
    },
  });

  mainTerm.attachCustomKeyEventHandler((ev) => !isGlobalShortcut(ev));

  const fitAddon = new FitAddon();
  mainTerm.loadAddon(fitAddon);
  mainTerm.open(hostEl);

  const syncResize = () => {
    fitAddon.fit();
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
    isGlobalShortcut,
  });

  let drawer: GlassDrawer;
  let topBar: TopBar;

  const focusProcess = (processId: string) => {
    const payload = topBar.get(processId);
    if (!payload) return;
    topBar.setActive(processId);
    drawer.open(payload);
  };

  const restartProcess = async (processId: string) => {
    const wasOpen = drawer.getActiveId() === processId;
    const res = await api.restartProcess(processId);
    if (wasOpen && res?.processId) {
      window.setTimeout(() => focusProcess(res.processId!), 80);
    }
  };

  const killOrDismissProcess = async (processId: string) => {
    if (drawer.getActiveId() === processId) {
      drawer.close();
    }
    await api.killOrDismissProcess(processId);
  };

  // Blended Pinned Command Dock with CommandTrie ghost-text & fuzzy popover (FR-2, FR-8)
  const dock = new CommandDock({
    onSubmit: (command, forceStack) => {
      void api.executeCommand(command, forceStack);
    },
    onQueryAutocomplete: (query) => api.searchCommands(query, 5),
    onInterrupt: () => {
      void api.sendInput("main", "\x03");
    },
  });

  topBar = new TopBar({
    onFocus: focusProcess,
    onRestart: (id) => void restartProcess(id),
    onKillOrDismiss: (id) => void killOrDismissProcess(id),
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
    () => dock.focus(),
  );

  // Essential Options & Saved Workspaces Menu (FR-16, FR-17: Ctrl+Shift+W)
  const optionsMenu = new OptionsMenu(
    {
      exitPillMode: "persistent",
      autoStackTimeoutMs: 1500,
      instantStackKeywords: ["claude", "npm run dev", "pnpm dev", "dotnet watch", "vite", "uvicorn"],
      windowBackdrop: "acrylic",
    },
    {
      onSwitchWorkspace: (path) => api.switchWorkspace(path),
      onOpenNewWindow: (path) => api.openWorkspaceInNewWindow(path),
      onBookmarkCurrent: (name) => api.bookmarkCurrentWorkspace(name),
      onPickAndBookmark: () => api.pickAndBookmarkWorkspace(),
      onRenameWorkspace: (path, newName) => api.renameWorkspace(path, newName),
      onRemoveWorkspace: (path) => api.removeWorkspace(path),
      onUpdateSettings: (next) => api.updateSettings(next),
      onClose: () => dock.focus(),
    },
  );

  // Workspace Status & Quick-Action Strip (FR-14, FR-15)
  const workspaceBar = new WorkspaceBar({
    onOpenVSCode: () => void api.openInVSCode(),
    onOpenExplorer: () => void api.openInExplorer(),
    onRunDefaultTask: (label) => void api.runVSCodeTask(label, false),
    onToggleOptions: () => optionsMenu.toggle(),
  });

  // Collision Guard Frosted Decision Toast (FR-7)
  const hideCollisionToast = () => {
    collisionToast.classList.add("hidden");
    collisionToast.innerHTML = "";
  };

  const showCollisionToast = (payload: CollisionDetectedPayload) => {
    collisionToast.innerHTML = `
      <div class="toast-title">⚠ Collision Detected (${escapeHTML(payload.match.kind)})</div>
      <div class="toast-body">
        Already active: <strong>${escapeHTML(payload.existingLabel || payload.command)}</strong>
      </div>
      <div class="toast-actions">
        <button id="col-focus" class="glass-btn glass-btn-primary">Focus Existing</button>
        <button id="col-restart" class="glass-btn">Restart Existing</button>
        <button id="col-run" class="glass-btn glass-btn-danger">Run Anyway</button>
      </div>
    `;
    collisionToast.classList.remove("hidden");

    document.getElementById("col-focus")?.addEventListener("click", () => {
      hideCollisionToast();
      focusProcess(payload.match.existingProcessId);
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
    const listHtml = running
      .map((p) => `<li><code>${escapeHTML(p.label || p.command)}</code></li>`)
      .join("");
    exitModal.innerHTML = `
      <div class="modal-card compact glass-surface" role="alertdialog">
        <div class="modal-header">
          <span class="modal-title">Active Background Processes (${payload.runningCount})</span>
        </div>
        <div class="modal-body">
          <div style="color: var(--text-secondary); font-size: 12.5px;">
            ${payload.runningCount} managed process${payload.runningCount === 1 ? " is" : "es are"} still running.
            Closing InTerm will terminate their entire Windows process trees.
          </div>
          ${listHtml ? `<ul style="margin:0; padding-left:18px; color:var(--text-primary); font-size:12px;">${listHtml}</ul>` : ""}
        </div>
        <div class="modal-footer">
          <button id="exit-cancel" class="glass-btn">Cancel</button>
          <button id="exit-kill-all" class="glass-btn glass-btn-danger">Kill All &amp; Exit</button>
        </div>
      </div>
    `;
    exitModal.classList.remove("hidden");

    document.getElementById("exit-cancel")?.addEventListener("click", () => {
      exitModal.classList.add("hidden");
      dock.focus();
    });
    document.getElementById("exit-kill-all")?.addEventListener("click", () => {
      void api.killAllAndExit();
    });
  };

  // Global keyboard-first shortcuts (SRS Section 6 — all 10 shortcuts)
  window.addEventListener(
    "keydown",
    (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        if (!exitModal.classList.contains("hidden")) {
          e.preventDefault();
          exitModal.classList.add("hidden");
          dock.focus();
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
        if (!collisionToast.classList.contains("hidden")) {
          e.preventDefault();
          hideCollisionToast();
          dock.focus();
          return;
        }
        if (drawer.isOpen()) {
          e.preventDefault();
          drawer.close();
          return;
        }
      }

      // Ctrl+Shift+W: Toggle Options / Saved Workspaces Menu (FR-17)
      if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === "w") {
        e.preventDefault();
        if (statsModal.isOpen()) statsModal.close();
        optionsMenu.toggle();
        return;
      }

      // Ctrl+Shift+I: Toggle Live DSA Inspector (FR-11)
      if (e.ctrlKey && e.shiftKey && e.key.toLowerCase() === "i") {
        e.preventDefault();
        if (optionsMenu.isOpen()) optionsMenu.close();
        statsModal.toggle();
        return;
      }

      if (e.ctrlKey && e.key === "Tab") {
        e.preventDefault();
        const nextId = topBar.getNextId(drawer.getActiveId());
        if (nextId) focusProcess(nextId);
        return;
      }

      if (e.altKey) {
        const key = e.key.toLowerCase();
        // Alt+D: Slide down highest-priority process from AttentionQueue (FR-6)
        if (key === "d") {
          e.preventDefault();
          void api.getHighestPriorityProcessID().then((topId) => {
            if (topId) focusProcess(topId);
          });
          return;
        }
        if (key >= "1" && key <= "9") {
          e.preventDefault();
          const item = topBar.getByPosition(Number(key));
          if (item) focusProcess(item.process.id);
          return;
        }
        if (key === "r") {
          const activeId = drawer.getActiveId();
          if (activeId) {
            e.preventDefault();
            void restartProcess(activeId);
          }
          return;
        }
        if (key === "k") {
          const activeId = drawer.getActiveId();
          if (activeId) {
            e.preventDefault();
            void killOrDismissProcess(activeId);
          }
          return;
        }
      }
    },
    true,
  );

  // Top bar & frameless window controls
  document.getElementById("btn-stats")?.addEventListener("click", () => {
    if (optionsMenu.isOpen()) optionsMenu.close();
    statsModal.toggle();
  });
  document.getElementById("btn-min")?.addEventListener("click", () => void api.minimize());
  document.getElementById("btn-max")?.addEventListener("click", () => void api.toggleMaximize());
  document.getElementById("btn-close")?.addEventListener("click", () => void api.closeWindow());

  // Subscribe to backend events
  api.on<OutputPayload>("pty:output", (payload) => {
    if (!payload) return;
    if (payload.targetId === "main") {
      mainTerm.write(payload.data);
    } else {
      pool.write(payload.targetId, payload.data);
    }
  });

  api.on<{ targetId: string }>("pty:clear", (payload) => {
    if (payload?.targetId === "main") {
      mainTerm.clear();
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
      optionsMenu.setBookmarks(bms);
    }
  });

  api.on<Settings>("settings:updated", (settings) => {
    if (!settings) return;
    applyBackdropClass(settings.windowBackdrop);
    optionsMenu.setSettings(settings);
  });

  api.on<ProcessStatePayload>("process:added", (payload) => {
    if (!payload?.process) return;
    pool.ensure(payload.process.id, payload.initialReplay);
    topBar.upsert(payload);
  });

  api.on<ProcessStatePayload>("process:updated", (payload) => {
    if (!payload?.process) return;
    topBar.upsert(payload);
    drawer.sync(payload);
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
    if (optionsMenu.isOpen()) optionsMenu.close();
    statsModal.toggle();
  });

  api.on<ConfirmExitPayload>("app:confirm_exit", (payload) => {
    if (payload) showExitModal(payload);
  });

  // Load initial backend state
  try {
    const state = await api.getInitState();
    dock.setHistory(state.history ?? []);
    if (state.settings) {
      applyBackdropClass(state.settings.windowBackdrop);
      optionsMenu.setState(state.settings, state.workspace?.bookmarks ?? [], state.cwd);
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

    mainTerm.writeln(
      `\x1b[38;5;81mInTerm\x1b[0m · Shell: \x1b[32m${state.shell.kind}\x1b[0m (${state.shell.path})`,
    );
    mainTerm.writeln(`\x1b[90mWorking Directory: ${state.cwd}\x1b[0m`);
    if (state.workspace?.tasks?.length) {
      mainTerm.writeln(
        `\x1b[90mWorkspace Tasks (${state.workspace.tasks.length}): ${state.workspace.tasks.map((t) => t.label).join(", ")}\x1b[0m`,
      );
    }
  } catch (err) {
    mainTerm.writeln(`\x1b[31mFailed to initialize InTerm backend: ${String(err)}\x1b[0m`);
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
