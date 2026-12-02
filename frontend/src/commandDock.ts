import type { CommandSuggestion, SearchResult } from "./api";

export interface CommandDockCallbacks {
  onSubmit: (command: string, forceStack: boolean) => void;
  onQueryAutocomplete: (query: string) => Promise<SearchResult>;
  onInterrupt?: () => void;
}

/**
 * Blended Pinned Command Dock (FR-2 & FR-8):
 * - Flush bottom dock with hairline divider and subtle tint shift
 * - Standard line editing + Up/Down history traversal
 * - Inline ghost-text for exact CommandTrie prefix matches (Tab / Right Arrow to accept)
 * - Compact upward-expanding fuzzy suggestion popover (up to 5 ranked matches,
 *   matched character highlights, navigable via Ctrl+N / Ctrl+P or Arrow keys)
 * - Enter (foreground with auto-stack timer) vs Ctrl+Enter (direct Top Bar stack)
 */
export class CommandDock {
  private inputEl: HTMLInputElement;
  private ghostEl: HTMLDivElement;
  private popoverEl: HTMLDivElement;
  private hintEl: HTMLSpanElement;

  private history: string[] = [];
  private historyIdx = -1;
  private draftBeforeHistory = "";
  private callbacks: CommandDockCallbacks;

  private currentGhost = "";
  private suggestions: CommandSuggestion[] = [];
  private selectedIdx = -1;
  private querySeq = 0;

  constructor(callbacks: CommandDockCallbacks) {
    this.callbacks = callbacks;
    this.inputEl = document.getElementById("dock-input") as HTMLInputElement;
    this.ghostEl = document.getElementById("dock-ghost") as HTMLDivElement;
    this.popoverEl = document.getElementById("fuzzy-popover") as HTMLDivElement;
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

  public isPopoverOpen(): boolean {
    return !this.popoverEl.classList.contains("hidden");
  }

  public closePopover(): void {
    this.suggestions = [];
    this.selectedIdx = -1;
    this.popoverEl.classList.add("hidden");
    this.popoverEl.innerHTML = "";
  }

  public setValue(val: string): void {
    this.inputEl.value = val;
    this.clearAutocomplete();
  }

  private clearAutocomplete(): void {
    this.currentGhost = "";
    this.ghostEl.textContent = "";
    this.closePopover();
  }

  private setGhost(fullSuggestion: string): void {
    const typed = this.inputEl.value;
    if (!typed || !fullSuggestion || !fullSuggestion.toLowerCase().startsWith(typed.toLowerCase())) {
      this.currentGhost = "";
      this.ghostEl.textContent = "";
      return;
    }
    this.currentGhost = fullSuggestion;
    const suffix = fullSuggestion.slice(typed.length);
    this.ghostEl.innerHTML = `<span class="ghost-typed">${escapeHTML(typed)}</span>${escapeHTML(suffix)}`;
  }

  private async refreshAutocomplete(): Promise<void> {
    const typed = this.inputEl.value;
    if (!typed.trim()) {
      this.clearAutocomplete();
      return;
    }
    const seq = ++this.querySeq;
    try {
      const res = await this.callbacks.onQueryAutocomplete(typed);
      if (seq !== this.querySeq) return; // Discard stale response

      this.setGhost(res.ghostText || "");

      const items = (res.suggestions ?? []).slice(0, 5);
      // Show upward popover whenever fuzzy matches are active or multiple completions exist
      const hasFuzzy = res.mode === "fuzzy" || items.some((s) => !s.isPrefix);
      const shouldShowPopover =
        items.length > 0 &&
        (hasFuzzy || items.length > 1 || items[0].command.toLowerCase() !== typed.trim().toLowerCase());

      if (shouldShowPopover) {
        this.suggestions = items;
        this.selectedIdx = hasFuzzy ? 0 : -1;
        this.renderPopover();
      } else {
        this.closePopover();
      }
    } catch {
      this.clearAutocomplete();
    }
  }

  private renderPopover(): void {
    if (this.suggestions.length === 0) {
      this.closePopover();
      return;
    }

    this.popoverEl.innerHTML = this.suggestions
      .map((s, i) => {
        const selectedClass = i === this.selectedIdx ? " selected" : "";
        const highlighted = highlightMatchedChars(s.command, s.matchedIndices ?? []);
        const badge =
          s.source === "task"
            ? `<span class="fuzzy-badge task">task</span>`
            : `<span class="fuzzy-badge">${s.isPrefix ? "prefix" : "fuzzy"}</span>`;
        return `
          <div class="fuzzy-item${selectedClass}" data-idx="${i}" role="option" aria-selected="${i === this.selectedIdx}">
            <span class="fuzzy-cmd">${highlighted}</span>
            <span class="fuzzy-meta">${badge}<span>×${s.frequency}</span></span>
          </div>
        `;
      })
      .join("");

    this.popoverEl.classList.remove("hidden");

    this.popoverEl.querySelectorAll<HTMLElement>(".fuzzy-item").forEach((el) => {
      el.addEventListener("mousedown", (ev) => {
        ev.preventDefault();
        const idx = Number(el.dataset.idx);
        const picked = this.suggestions[idx];
        if (picked) {
          this.acceptSuggestion(picked.command);
        }
      });
    });
  }

  private acceptSuggestion(command: string): void {
    this.inputEl.value = command;
    this.inputEl.setSelectionRange(command.length, command.length);
    this.clearAutocomplete();
    this.inputEl.focus();
  }

  private cyclePopover(delta: number): void {
    if (this.suggestions.length === 0) return;
    if (this.selectedIdx < 0) {
      this.selectedIdx = delta > 0 ? 0 : this.suggestions.length - 1;
    } else {
      this.selectedIdx = (this.selectedIdx + delta + this.suggestions.length) % this.suggestions.length;
    }
    this.renderPopover();
  }

  private bindEvents(): void {
    this.inputEl.addEventListener("input", () => {
      void this.refreshAutocomplete();
    });

    this.inputEl.addEventListener("keydown", (e: KeyboardEvent) => {
      // Ctrl+N / Ctrl+P cycle through fuzzy autocomplete suggestions (SRS Section 6)
      if (e.ctrlKey && !e.shiftKey && !e.altKey) {
        const k = e.key.toLowerCase();
        if (k === "n" && this.isPopoverOpen()) {
          e.preventDefault();
          this.cyclePopover(1);
          return;
        }
        if (k === "p" && this.isPopoverOpen()) {
          e.preventDefault();
          this.cyclePopover(-1);
          return;
        }
      }

      // Tab accepts active popover item or inline ghost-text (FR-2)
      if (e.key === "Tab") {
        if (this.isPopoverOpen() && this.selectedIdx >= 0 && this.suggestions[this.selectedIdx]) {
          e.preventDefault();
          this.acceptSuggestion(this.suggestions[this.selectedIdx].command);
          return;
        }
        if (this.currentGhost) {
          e.preventDefault();
          this.acceptSuggestion(this.currentGhost);
          return;
        }
        if (this.isPopoverOpen() && this.suggestions.length > 0) {
          e.preventDefault();
          this.acceptSuggestion(this.suggestions[0].command);
          return;
        }
      }

      // Right Arrow at end of input accepts inline ghost-text (FR-2)
      if (
        e.key === "ArrowRight" &&
        this.currentGhost &&
        this.inputEl.selectionStart === this.inputEl.value.length &&
        this.inputEl.selectionEnd === this.inputEl.value.length
      ) {
        e.preventDefault();
        this.acceptSuggestion(this.currentGhost);
        return;
      }

      if (e.key === "Escape" && this.isPopoverOpen()) {
        e.preventDefault();
        e.stopPropagation();
        this.closePopover();
        return;
      }

      if (e.key === "Enter") {
        e.preventDefault();
        // If user explicitly navigated a fuzzy popover item, accept & run it
        let cmd = this.inputEl.value.trim();
        if (
          this.isPopoverOpen() &&
          this.selectedIdx >= 0 &&
          this.suggestions[this.selectedIdx] &&
          !this.suggestions[this.selectedIdx].isPrefix &&
          cmd.toLowerCase() !== this.suggestions[this.selectedIdx].command.toLowerCase()
        ) {
          cmd = this.suggestions[this.selectedIdx].command;
        }
        if (!cmd) return;
        const forceStack = e.ctrlKey;
        this.pushHistory(cmd);
        this.inputEl.value = "";
        this.clearAutocomplete();
        this.callbacks.onSubmit(cmd, forceStack);
        return;
      }

      if (e.key === "ArrowUp") {
        e.preventDefault();
        if (this.isPopoverOpen()) {
          this.cyclePopover(-1);
        } else {
          this.navigateHistory(-1);
        }
        return;
      }

      if (e.key === "ArrowDown") {
        e.preventDefault();
        if (this.isPopoverOpen()) {
          this.cyclePopover(1);
        } else {
          this.navigateHistory(1);
        }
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
    this.clearAutocomplete();
  }
}

function highlightMatchedChars(command: string, indices: number[]): string {
  const matchSet = new Set(indices);
  const chars = Array.from(command);
  return chars
    .map((ch, idx) =>
      matchSet.has(idx) ? `<span class="fuzzy-match-char">${escapeHTML(ch)}</span>` : escapeHTML(ch),
    )
    .join("");
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}
