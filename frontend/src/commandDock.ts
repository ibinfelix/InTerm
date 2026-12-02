export interface CommandDockCallbacks {
  onSubmit: (command: string, forceStack: boolean) => void;
  onInterrupt?: () => void;
}

/**
 * Blended Pinned Command Dock (FR-2):
 * Flush bottom dock with standard line editing, Up/Down history traversal,
 * and Enter (foreground) vs Ctrl+Enter (direct stack) dispatch.
 * Ghost-text and fuzzy suggestion popover hooks are prepared for Sprint 6 (FR-8).
 */
export class CommandDock {
  private inputEl: HTMLInputElement;
  private ghostEl: HTMLDivElement;
  private hintEl: HTMLSpanElement;
  private history: string[] = [];
  private historyIdx = -1;
  private draftBeforeHistory = "";
  private callbacks: CommandDockCallbacks;

  constructor(callbacks: CommandDockCallbacks) {
    this.callbacks = callbacks;
    this.inputEl = document.getElementById("dock-input") as HTMLInputElement;
    this.ghostEl = document.getElementById("dock-ghost") as HTMLDivElement;
    this.hintEl = document.getElementById("dock-hint") as HTMLSpanElement;
    this.bindEvents();
  }

  public setHistory(items: string[]): void {
    this.history = [...items];
    this.historyIdx = this.history.length;
  }

  public focus(): void {
    this.inputEl.focus();
  }

  public setValue(val: string): void {
    this.inputEl.value = val;
    this.clearGhost();
  }

  public setGhost(fullSuggestion: string): void {
    const typed = this.inputEl.value;
    if (!typed || !fullSuggestion || !fullSuggestion.toLowerCase().startsWith(typed.toLowerCase())) {
      this.clearGhost();
      return;
    }
    const suffix = fullSuggestion.slice(typed.length);
    this.ghostEl.innerHTML = `<span class="ghost-typed">${escapeHTML(typed)}</span>${escapeHTML(suffix)}`;
  }

  public clearGhost(): void {
    this.ghostEl.textContent = "";
  }

  private bindEvents(): void {
    this.inputEl.addEventListener("keydown", (e: KeyboardEvent) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const cmd = this.inputEl.value.trim();
        if (!cmd) return;
        const forceStack = e.ctrlKey;
        this.pushHistory(cmd);
        this.inputEl.value = "";
        this.clearGhost();
        this.callbacks.onSubmit(cmd, forceStack);
        return;
      }

      if (e.key === "ArrowUp") {
        e.preventDefault();
        this.navigateHistory(-1);
        return;
      }

      if (e.key === "ArrowDown") {
        e.preventDefault();
        this.navigateHistory(1);
        return;
      }

      if (e.ctrlKey && e.key.toLowerCase() === "c" && this.inputEl.value === "") {
        e.preventDefault();
        this.callbacks.onInterrupt?.();
        return;
      }

      if (e.ctrlKey) {
        this.hintEl.textContent = "Ctrl+Enter: Stack";
      }
    });

    this.inputEl.addEventListener("keyup", (e: KeyboardEvent) => {
      if (!e.ctrlKey) {
        this.hintEl.textContent = "Enter";
      }
    });
  }

  private pushHistory(cmd: string): void {
    if (this.history.length === 0 || this.history[this.history.length - 1] !== cmd) {
      this.history.push(cmd);
    }
    this.historyIdx = this.history.length;
    this.draftBeforeHistory = "";
  }

  private navigateHistory(delta: number): void {
    if (this.history.length === 0) return;

    if (this.historyIdx === this.history.length && delta < 0) {
      this.draftBeforeHistory = this.inputEl.value;
    }

    const nextIdx = Math.max(0, Math.min(this.history.length, this.historyIdx + delta));
    this.historyIdx = nextIdx;

    if (this.historyIdx === this.history.length) {
      this.inputEl.value = this.draftBeforeHistory;
    } else {
      this.inputEl.value = this.history[this.historyIdx];
    }

    const len = this.inputEl.value.length;
    this.inputEl.setSelectionRange(len, len);
    this.clearGhost();
  }
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}
