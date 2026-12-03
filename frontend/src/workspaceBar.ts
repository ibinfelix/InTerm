import type { GitStatus, TaskNode, WorkspaceBookmark, WorkspaceState } from "./api";

export interface WorkspaceBarCallbacks {
  onOpenVSCode: () => void;
  onOpenExplorer: () => void;
  onRunTask: (label: string, forceStack: boolean) => void;
  onToggleOptions: () => void;
  onSwitchWorkspace: (path: string) => Promise<void>;
  onOpenNewWindow: (path: string) => Promise<void>;
  onBookmarkCurrent: () => Promise<WorkspaceBookmark[]>;
  onPickAndBookmark: () => Promise<WorkspaceBookmark[]>;
}

const ICON_VSCODE = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>`;
const ICON_EXPLORER = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`;
const ICON_PLAY = `<svg width="13" height="13" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><polygon points="6 4 20 12 6 20 6 4"/></svg>`;
const ICON_TASKS = `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><line x1="8" y1="6" x2="21" y2="6"/><line x1="8" y1="12" x2="21" y2="12"/><line x1="8" y1="18" x2="21" y2="18"/><line x1="3" y1="6" x2="3.01" y2="6"/><line x1="3" y1="12" x2="3.01" y2="12"/><line x1="3" y1="18" x2="3.01" y2="18"/></svg>`;

/**
 * Workspace Status & Quick-Action Strip (Section 3.2, FR-13..FR-16, FS1):
 * - Active CWD + async live Git status badge
 * - Iconized Code, Explorer, Default Task, and Tasks (N) popover listing ALL detected tasks
 * - Separate collapsible Workspaces button revealing floating glass bubbles for each saved workspace
 * - Separate Menu button for Settings / Options
 */
export class WorkspaceBar {
  private cwdEl: HTMLSpanElement;
  private gitEl: HTMLSpanElement;
  private chipsEl: HTMLDivElement;
  private tasksPopoverEl: HTMLDivElement;
  private wsBtnEl: HTMLButtonElement;
  private wsCountEl: HTMLSpanElement;
  private wsBubblesEl: HTMLDivElement;
  private callbacks: WorkspaceBarCallbacks;

  private state: WorkspaceState | null = null;
  private bookmarks: WorkspaceBookmark[] = [];
  private currentCwd = "";
  private chipsDismissed = false;
  private tasksOpen = false;
  private wsOpen = false;
  private wsCloseTimer: number | null = null;

  constructor(callbacks: WorkspaceBarCallbacks) {
    this.callbacks = callbacks;
    this.cwdEl = document.getElementById("cwd-badge") as HTMLSpanElement;
    this.gitEl = document.getElementById("git-badge") as HTMLSpanElement;
    this.chipsEl = document.getElementById("quick-actions") as HTMLDivElement;
    this.tasksPopoverEl = document.getElementById("tasks-popover") as HTMLDivElement;
    this.wsBtnEl = document.getElementById("btn-workspaces") as HTMLButtonElement;
    this.wsCountEl = document.getElementById("ws-count-badge") as HTMLSpanElement;
    this.wsBubblesEl = document.getElementById("workspaces-bubbles") as HTMLDivElement;

    this.wsBtnEl.addEventListener("click", () => {
      this.closeTasksPopover();
      this.toggleWorkspacesBubbles();
    });

    document.getElementById("btn-options")?.addEventListener("click", () => {
      this.closeAllPopovers();
      this.callbacks.onToggleOptions();
    });

    // Close popovers on outside click
    document.addEventListener("mousedown", (e) => {
      const target = e.target as HTMLElement;
      if (this.tasksOpen && !target.closest("#tasks-popover") && !target.closest("#chip-all-tasks")) {
        this.closeTasksPopover();
      }
      if (this.wsOpen && !target.closest("#workspaces-bubbles") && !target.closest("#btn-workspaces")) {
        this.closeWorkspacesBubbles();
      }
    });
  }

  public isAnyPopoverOpen(): boolean {
    return this.tasksOpen || this.wsOpen;
  }

  public closeAllPopovers(): void {
    this.closeTasksPopover();
    this.closeWorkspacesBubbles();
  }

  public closeTasksPopover(): void {
    if (!this.tasksOpen) return;
    this.tasksOpen = false;
    this.tasksPopoverEl.classList.add("hidden");
    this.tasksPopoverEl.classList.remove("popover-entering");
    this.tasksPopoverEl.innerHTML = "";
  }

  public closeWorkspacesBubbles(): void {
    if (!this.wsOpen) return;
    this.wsOpen = false;
    this.wsBtnEl.classList.remove("open");

    const bubbleEls = Array.from(this.wsBubblesEl.querySelectorAll<HTMLElement>(".ws-bubble"));
    if (bubbleEls.length === 0) {
      this.wsBubblesEl.classList.add("hidden");
      this.wsBubblesEl.innerHTML = "";
      return;
    }

    // Smooth cascading close animation downward into the Workspaces button (S5)
    bubbleEls.forEach((el, idx) => {
      el.classList.remove("bubble-entering");
      el.style.animationDelay = `${Math.min(100, idx * 20)}ms`;
      el.classList.add("bubble-leaving");
    });

    if (this.wsCloseTimer !== null) {
      window.clearTimeout(this.wsCloseTimer);
    }
    this.wsCloseTimer = window.setTimeout(() => {
      this.wsCloseTimer = null;
      if (!this.wsOpen) {
        this.wsBubblesEl.classList.add("hidden");
        this.wsBubblesEl.innerHTML = "";
      }
    }, 200);
  }

  public setCwd(cwd: string): void {
    this.currentCwd = cwd;
    this.cwdEl.textContent = cwd;
    this.cwdEl.title = cwd;
    if (this.wsOpen) {
      this.renderWorkspacesBubbles(false);
    }
  }

  public setBookmarks(bookmarks: WorkspaceBookmark[]): void {
    this.bookmarks = bookmarks ?? [];
    if (this.bookmarks.length > 0) {
      this.wsCountEl.textContent = String(this.bookmarks.length);
      this.wsCountEl.classList.remove("hidden");
    } else {
      this.wsCountEl.classList.add("hidden");
    }
    if (this.wsOpen) {
      this.renderWorkspacesBubbles(false);
    }
  }

  public setWorkspace(state: WorkspaceState): void {
    this.state = state;
    if (state?.info?.cwd) {
      this.setCwd(state.info.cwd);
    }
    this.setBookmarks(state?.bookmarks ?? []);
    this.setGitStatus(state?.git);
    this.renderChips();
    if (this.tasksOpen) {
      this.renderTasksPopover(false);
    }
  }

  public setGitStatus(git: GitStatus | undefined): void {
    if (!git || !git.isRepo) {
      this.gitEl.classList.add("hidden");
      this.gitEl.innerHTML = "";
      return;
    }

    const parts: string[] = [`<span>⎇ ${escapeHTML(git.branch || "HEAD")}</span>`];
    if (git.staged > 0) parts.push(`<span class="git-count-staged" title="Staged">+${git.staged}</span>`);
    if (git.modified > 0) parts.push(`<span class="git-count-mod" title="Modified">~${git.modified}</span>`);
    if (git.untracked > 0) parts.push(`<span class="git-count-untracked" title="Untracked">?${git.untracked}</span>`);
    if (git.ahead > 0) parts.push(`<span class="git-count-sync" title="Ahead">↑${git.ahead}</span>`);
    if (git.behind > 0) parts.push(`<span class="git-count-sync" title="Behind">↓${git.behind}</span>`);

    this.gitEl.innerHTML = parts.join("");
    this.gitEl.classList.remove("hidden");
  }

  private toggleWorkspacesBubbles(): void {
    if (this.wsOpen) {
      this.closeWorkspacesBubbles();
    } else {
      if (this.wsCloseTimer !== null) {
        window.clearTimeout(this.wsCloseTimer);
        this.wsCloseTimer = null;
      }
      this.wsOpen = true;
      this.wsBtnEl.classList.add("open");
      this.renderWorkspacesBubbles(true);
    }
  }

  private renderWorkspacesBubbles(animate: boolean): void {
    const normCurrent = this.currentCwd.toLowerCase().replace(/[\\/]+$/, "");
    const bubbles: string[] = [];

    // Action bubble at top of floating stack for quick bookmarking
    bubbles.push(`
      <div class="ws-bubble ws-bubble-action${animate ? " bubble-entering" : ""}" style="${animate ? "animation-delay: 80ms;" : ""}" data-ws-action="bookmark-current" title="Bookmark ${escapeHTML(this.currentCwd)}">
        <span>+ Bookmark Current</span>
      </div>
      <div class="ws-bubble ws-bubble-action${animate ? " bubble-entering" : ""}" style="${animate ? "animation-delay: 45ms;" : ""}" data-ws-action="pick-folder" title="Pick a folder to bookmark">
        <span>📁 Pick Folder…</span>
      </div>
    `);

    if (this.bookmarks.length === 0) {
      bubbles.push(`
        <div class="ws-bubble${animate ? " bubble-entering" : ""}" style="cursor:default; opacity:0.78;">
          <span style="font-size:12px; color:var(--text-secondary);">No saved workspaces yet</span>
        </div>
      `);
    } else {
      this.bookmarks.forEach((b, idx) => {
        const isCurrent = b.path.toLowerCase().replace(/[\\/]+$/, "") === normCurrent;
        const delayMs = animate ? Math.min(180, (this.bookmarks.length - idx) * 28) : 0;
        bubbles.push(`
          <div class="ws-bubble${isCurrent ? " active-ws" : ""}${animate ? " bubble-entering" : ""}"
               style="${animate ? `animation-delay:${delayMs}ms;` : ""}"
               data-ws-idx="${idx}"
               title="Switch to ${escapeHTML(b.name)} (${escapeHTML(b.path)})">
            <span class="status-dot${isCurrent ? "" : " exited"}"></span>
            <div class="ws-bubble-text">
              <span class="ws-bubble-name">${escapeHTML(b.name)}</span>
              <span class="ws-bubble-path">${escapeHTML(b.path)}</span>
            </div>
            <button class="ws-bubble-newwin" data-ws-newwin="${idx}" title="Open in New Window">↗</button>
          </div>
        `);
      });
    }

    this.wsBubblesEl.innerHTML = bubbles.join("");
    this.wsBubblesEl.classList.remove("hidden");

    if (animate) {
      this.wsBubblesEl.querySelectorAll<HTMLElement>(".bubble-entering").forEach((el) => {
        el.addEventListener("animationend", () => el.classList.remove("bubble-entering"), { once: true });
      });
    }

    this.wsBubblesEl.querySelector<HTMLElement>('[data-ws-action="bookmark-current"]')?.addEventListener("click", async () => {
      const updated = await this.callbacks.onBookmarkCurrent();
      this.setBookmarks(updated);
    });

    this.wsBubblesEl.querySelector<HTMLElement>('[data-ws-action="pick-folder"]')?.addEventListener("click", async () => {
      try {
        const updated = await this.callbacks.onPickAndBookmark();
        this.setBookmarks(updated);
      } catch {
        // User cancelled directory picker
      }
    });

    this.wsBubblesEl.querySelectorAll<HTMLElement>("[data-ws-idx]").forEach((el) => {
      el.addEventListener("click", async (ev) => {
        const target = ev.target as HTMLElement;
        const newWinBtn = target.closest<HTMLButtonElement>("[data-ws-newwin]");
        const idx = Number(el.dataset.wsIdx);
        const bm = this.bookmarks[idx];
        if (!bm) return;

        if (newWinBtn) {
          ev.stopPropagation();
          await this.callbacks.onOpenNewWindow(bm.path);
          return;
        }

        this.closeWorkspacesBubbles();
        await this.callbacks.onSwitchWorkspace(bm.path);
      });
    });
  }

  private toggleTasksPopover(): void {
    if (this.tasksOpen) {
      this.closeTasksPopover();
    } else {
      this.closeWorkspacesBubbles();
      this.tasksOpen = true;
      this.renderTasksPopover(true);
    }
  }

  private renderTasksPopover(animate: boolean): void {
    const tasks: TaskNode[] = this.state?.tasks ?? [];
    const rows =
      tasks.length === 0
        ? `<div style="padding:8px; color:var(--text-muted); font-size:12px;">No tasks found in .vscode/tasks.json</div>`
        : tasks
            .map((t, idx) => {
              const cmdLine = [t.command, ...(t.args ?? [])].filter(Boolean).join(" ");
              const badges: string[] = [];
              if (t.isDefault) badges.push(`<span class="fuzzy-badge task">default</span>`);
              if (t.isBackground) badges.push(`<span class="fuzzy-badge">bg</span>`);
              if (t.dependsOn && t.dependsOn.length > 0) {
                badges.push(`<span class="fuzzy-badge">deps: ${escapeHTML(t.dependsOn.join(", "))}</span>`);
              }
              return `
                <div class="task-row" data-task-run="${idx}" title="Click to run · Click Stack to force into Top Bar">
                  <div class="task-row-info">
                    <div class="task-row-title">
                      <span>${escapeHTML(t.label)}</span>
                      ${badges.join("")}
                    </div>
                    <div class="task-row-cmd">${escapeHTML(cmdLine || "(composite task)")}</div>
                  </div>
                  <button class="glass-btn" data-task-stack="${idx}" title="Launch directly in Top Process Stack Bar">Stack</button>
                </div>
              `;
            })
            .join("");

    this.tasksPopoverEl.innerHTML = `
      <div class="tasks-popover-head">
        <span>VS Code Workspace Tasks (${tasks.length})</span>
        <span style="color:var(--text-muted); font-weight:400;">Click to run</span>
      </div>
      ${rows}
    `;

    this.tasksPopoverEl.classList.remove("hidden");
    if (animate) {
      this.tasksPopoverEl.classList.add("popover-entering");
      this.tasksPopoverEl.addEventListener(
        "animationend",
        () => this.tasksPopoverEl.classList.remove("popover-entering"),
        { once: true },
      );
    }

    this.tasksPopoverEl.querySelectorAll<HTMLElement>("[data-task-run]").forEach((row) => {
      row.addEventListener("click", (ev) => {
        const target = ev.target as HTMLElement;
        const stackBtn = target.closest<HTMLButtonElement>("[data-task-stack]");
        const idx = Number(row.dataset.taskRun);
        const task = tasks[idx];
        if (!task) return;
        this.closeTasksPopover();
        this.callbacks.onRunTask(task.label, Boolean(stackBtn));
      });
    });
  }

  private renderChips(): void {
    if (this.chipsDismissed) {
      this.chipsEl.innerHTML = `<button id="chip-restore" class="quick-chip icon-only" title="Show Quick Actions">⋯</button>`;
      document.getElementById("chip-restore")?.addEventListener("click", () => {
        this.chipsDismissed = false;
        this.renderChips();
      });
      return;
    }

    const info = this.state?.info;
    const tasks = this.state?.tasks ?? [];
    const defaultTask = this.state?.defaultTaskLabel;
    const chips: string[] = [];

    if (defaultTask) {
      chips.push(
        `<button id="chip-default-task" class="quick-chip default-task" title="Run default VS Code task: ${escapeHTML(defaultTask)}">${ICON_PLAY}<span>${escapeHTML(defaultTask)}</span></button>`,
      );
    }
    if (tasks.length > 0) {
      chips.push(
        `<button id="chip-all-tasks" class="quick-chip tasks-btn" title="Browse & run all ${tasks.length} detected VS Code tasks">${ICON_TASKS}<span>Tasks (${tasks.length})</span></button>`,
      );
    }
    if (info?.hasWorkspace || info?.hasVSCode) {
      chips.push(
        `<button id="chip-vscode" class="quick-chip" title="Open workspace in VS Code (code .)">${ICON_VSCODE}<span>Code</span></button>`,
      );
    }
    chips.push(
      `<button id="chip-explorer" class="quick-chip" title="Open current directory in File Explorer (explorer .)">${ICON_EXPLORER}<span>Explorer</span></button>`,
    );
    chips.push(`<button id="chip-dismiss" class="quick-chip icon-only" title="Hide Quick-Action Chips">×</button>`);

    this.chipsEl.innerHTML = chips.join("");

    document.getElementById("chip-default-task")?.addEventListener("click", () => {
      if (defaultTask) this.callbacks.onRunTask(defaultTask, false);
    });
    document.getElementById("chip-all-tasks")?.addEventListener("click", () => {
      this.toggleTasksPopover();
    });
    document.getElementById("chip-vscode")?.addEventListener("click", () => {
      this.callbacks.onOpenVSCode();
    });
    document.getElementById("chip-explorer")?.addEventListener("click", () => {
      this.callbacks.onOpenExplorer();
    });
    document.getElementById("chip-dismiss")?.addEventListener("click", () => {
      this.closeTasksPopover();
      this.chipsDismissed = true;
      this.renderChips();
    });
  }
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
