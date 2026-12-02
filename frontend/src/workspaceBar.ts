import type { GitStatus, WorkspaceState } from "./api";

export interface WorkspaceBarCallbacks {
  onOpenVSCode: () => void;
  onOpenExplorer: () => void;
  onRunDefaultTask: (label: string) => void;
  onToggleOptions: () => void;
}

/**
 * Workspace Status & Quick-Action Strip (Section 3.2, FR-14, FR-15):
 * Displays active CWD, async live Git status badge (branch, staged/modified/untracked,
 * ahead/behind), contextual dismissible quick-action chips (`code .`, `explorer .`,
 * default VS Code task), and the Options / Workspaces menu trigger.
 */
export class WorkspaceBar {
  private cwdEl: HTMLSpanElement;
  private gitEl: HTMLSpanElement;
  private chipsEl: HTMLDivElement;
  private callbacks: WorkspaceBarCallbacks;

  private state: WorkspaceState | null = null;
  private chipsDismissed = false;

  constructor(callbacks: WorkspaceBarCallbacks) {
    this.callbacks = callbacks;
    this.cwdEl = document.getElementById("cwd-badge") as HTMLSpanElement;
    this.gitEl = document.getElementById("git-badge") as HTMLSpanElement;
    this.chipsEl = document.getElementById("quick-actions") as HTMLDivElement;

    document.getElementById("btn-options")?.addEventListener("click", () => {
      this.callbacks.onToggleOptions();
    });
  }

  public setCwd(cwd: string): void {
    this.cwdEl.textContent = cwd;
    this.cwdEl.title = cwd;
  }

  public setWorkspace(state: WorkspaceState): void {
    this.state = state;
    if (state?.info?.cwd) {
      this.setCwd(state.info.cwd);
    }
    this.setGitStatus(state?.git);
    this.renderChips();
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

  private renderChips(): void {
    if (this.chipsDismissed) {
      this.chipsEl.innerHTML = `<button id="chip-restore" class="quick-chip" title="Show Quick Actions">⋯</button>`;
      document.getElementById("chip-restore")?.addEventListener("click", () => {
        this.chipsDismissed = false;
        this.renderChips();
      });
      return;
    }

    const info = this.state?.info;
    const defaultTask = this.state?.defaultTaskLabel;
    const chips: string[] = [];

    if (defaultTask) {
      chips.push(
        `<button id="chip-default-task" class="quick-chip default-task" title="Run default VS Code task: ${escapeHTML(defaultTask)}">▶ ${escapeHTML(defaultTask)}</button>`,
      );
    }
    if (info?.hasWorkspace || info?.hasVSCode) {
      chips.push(`<button id="chip-vscode" class="quick-chip" title="Open workspace in VS Code">code .</button>`);
    }
    chips.push(`<button id="chip-explorer" class="quick-chip" title="Open current directory in File Explorer">explorer .</button>`);
    chips.push(`<button id="chip-dismiss" class="quick-chip" title="Dismiss Quick-Action Chips">×</button>`);

    this.chipsEl.innerHTML = chips.join("");

    document.getElementById("chip-default-task")?.addEventListener("click", () => {
      if (defaultTask) this.callbacks.onRunDefaultTask(defaultTask);
    });
    document.getElementById("chip-vscode")?.addEventListener("click", () => {
      this.callbacks.onOpenVSCode();
    });
    document.getElementById("chip-explorer")?.addEventListener("click", () => {
      this.callbacks.onOpenExplorer();
    });
    document.getElementById("chip-dismiss")?.addEventListener("click", () => {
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
