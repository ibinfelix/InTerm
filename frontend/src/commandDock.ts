import type { PathCompletionResult, SearchResult } from "./api";

export interface TagTarget {
  id: string;
  tag: string;       // e.g. "@main", "@1", "@vite"
  label: string;     // Display label
  subtitle: string;  // e.g. "Main Terminal" or ":5173 · RUNNING"
}

export interface CommandDockCallbacks {
  onSubmit: (command: string, forceStack: boolean) => void;
  onQueryAutocomplete: (query: string) => Promise<SearchResult>;
  onQueryPath: (input: string) => Promise<PathCompletionResult>;
  onGetTagTargets: () => TagTarget[];
  onGetLastOutput: (targetId: string) => Promise<string>;
  onFocus?: () => void;
  onInterrupt?: () => void;
}

interface PopoverOption {
  kind: "command" | "path" | "tag";
  displayHtml: string;
  badgeText: string;
  badgeClass: string;
  metaRight: string;
  valueToApply: string;
  isPrefix: boolean;
  isDir?: boolean;
  tagTargetId?: string;
  tagTokenStart?: number;
  tagTokenEnd?: number;
}

/**
 * Blended Pinned Command Dock (FR-2, FR-8, FS1):
 * - Three-stage smart autocomplete:
 *   1. `@` output tagging: `@main`, `@1`, `@<pill>` inserts the target's last output inline
 *   2. Filesystem path autofill (`cd`, `dir`, `tree`, executable paths) with continuous Tab drill-down
 *   3. CommandTrie two-stage exact prefix ghost-text + fuzzy suggestion popover
 */
export class CommandDock {
  private inputEl: HTMLInputElement;
  private ghostEl: HTMLDivElement;
  private popoverEl: HTMLDivElement;
  private hintEl: HTMLSpanElement;
  private hintMode = "";
  private interactive = false;

  private history: string[] = [];
  private historyIdx = -1;
  private draftBeforeHistory = "";
  private callbacks: CommandDockCallbacks;

  private currentGhost = "";
  private options: PopoverOption[] = [];
  private selectedIdx = -1;
  private querySeq = 0;

  constructor(callbacks: CommandDockCallbacks) {
    this.callbacks = callbacks;
    this.inputEl = document.getElementById("dock-input") as HTMLInputElement;
    this.ghostEl = document.getElementById("dock-ghost") as HTMLDivElement;
    this.popoverEl = document.getElementById("fuzzy-popover") as HTMLDivElement;
    this.hintEl = document.getElementById("dock-hint") as HTMLSpanElement;
    this.setHint("idle");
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
    this.options = [];
    this.selectedIdx = -1;
    this.popoverEl.classList.add("hidden");
    this.popoverEl.classList.remove("popover-entering");
    this.popoverEl.innerHTML = "";
    this.setHint("idle");
  }

  public setValue(val: string): void {
    this.inputEl.value = val;
    this.clearAutocomplete();
  }

  public setInteractiveStatus(active: boolean): void {
    this.interactive = active;
    this.setHint(active ? "interactive" : "idle");
  }

  /** DESIGN_SYSTEM.md §4.5: one small keycap hint that follows what the dock is doing. */
  private setHint(mode: "idle" | "ctrl" | "suggest" | "interactive"): void {
    if (this.interactive && mode !== "interactive") mode = "interactive";
    if (mode === this.hintMode) return;
    this.hintMode = mode;
    this.hintEl.innerHTML = HINTS[mode];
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

  private detectActiveAtTag(): { query: string; start: number; end: number } | null {
    const val = this.inputEl.value;
    const cursor = this.inputEl.selectionStart ?? val.length;
    const before = val.slice(0, cursor);
    const match = /(^|\s)@([^\s]*)$/.exec(before);
    if (!match) return null;
    const query = match[2];
    const start = cursor - query.length - 1; // index of '@'
    return { query, start, end: cursor };
  }

  private async refreshAutocomplete(): Promise<void> {
    const typed = this.inputEl.value;
    if (!typed.trim()) {
      this.clearAutocomplete();
      return;
    }

    const seq = ++this.querySeq;

    // 1. `@` Tagging Mode: tag a pill or main terminal to insert its last output
    const atTag = this.detectActiveAtTag();
    if (atTag) {
      this.setGhost("");
      const q = atTag.query.toLowerCase();
      const targets = this.callbacks.onGetTagTargets().filter((t) => {
        if (!q) return true;
        return (
          t.tag.toLowerCase().includes(q) ||
          t.label.toLowerCase().includes(q) ||
          t.subtitle.toLowerCase().includes(q)
        );
      });

      const opts: PopoverOption[] = targets.slice(0, 6).map((t) => ({
        kind: "tag",
        displayHtml: `<span class="fuzzy-match-char">${escapeHTML(t.tag)}</span> · ${escapeHTML(t.label)}`,
        badgeText: "insert output",
        badgeClass: "tag",
        metaRight: t.subtitle,
        valueToApply: t.tag,
        isPrefix: false,
        tagTargetId: t.id,
        tagTokenStart: atTag.start,
        tagTokenEnd: atTag.end,
      }));

      if (opts.length > 0) {
        const wasHidden = !this.isPopoverOpen();
        this.options = opts;
        this.selectedIdx = 0;
        this.renderPopover(wasHidden);
      } else {
        this.closePopover();
      }
      return;
    }

    // 2. Filesystem Path Autofill Mode (`cd`, `dir`, `tree`, `.\path\to\exe`, etc.)
    try {
      const pathRes = await this.callbacks.onQueryPath(typed);
      if (seq !== this.querySeq) return;

      if (pathRes?.active) {
        this.setGhost(pathRes.ghostText || "");
        const items = (pathRes.suggestions ?? []).slice(0, 6);
        if (items.length > 0) {
          const wasHidden = !this.isPopoverOpen();
          this.options = items.map((s) => ({
            kind: "path",
            displayHtml: escapeHTML(s.displayName),
            badgeText: s.isDir ? "dir" : "file",
            badgeClass: s.isDir ? "dir" : "",
            metaRight: "",
            valueToApply: s.fullCommand,
            isPrefix: s.isPrefix,
            isDir: s.isDir,
          }));
          this.selectedIdx = 0;
          this.renderPopover(wasHidden);
        } else {
          this.closePopover();
        }
        return;
      }
    } catch {
      // Fall through to CommandTrie search
    }

    // 3. CommandTrie Two-Stage Exact Prefix + Fuzzy History/Tasks Mode (FR-8)
    try {
      const res = await this.callbacks.onQueryAutocomplete(typed);
      if (seq !== this.querySeq) return;

      this.setGhost(res.ghostText || "");

      const items = (res.suggestions ?? []).slice(0, 5);
      const hasFuzzy = res.mode === "fuzzy" || items.some((s) => !s.isPrefix);
      const shouldShowPopover =
        items.length > 0 &&
        (hasFuzzy || items.length > 1 || items[0].command.toLowerCase() !== typed.trim().toLowerCase());

      if (shouldShowPopover) {
        const wasHidden = !this.isPopoverOpen();
        this.options = items.map((s) => ({
          kind: "command",
          displayHtml: highlightMatchedChars(s.command, s.matchedIndices ?? []),
          badgeText: s.source === "task" ? "task" : s.isPrefix ? "prefix" : "fuzzy",
          badgeClass: s.source === "task" ? "task" : "",
          metaRight: `×${s.frequency}`,
          valueToApply: s.command,
          isPrefix: s.isPrefix,
        }));
        this.selectedIdx = hasFuzzy ? 0 : -1;
        this.renderPopover(wasHidden);
      } else {
        this.closePopover();
      }
    } catch {
      this.clearAutocomplete();
    }
  }

  private renderPopover(animateOpen: boolean): void {
    if (this.options.length === 0) {
      this.closePopover();
      return;
    }

    this.popoverEl.innerHTML = this.options
      .map((opt, i) => {
        const selectedClass = i === this.selectedIdx ? " selected" : "";
        const badgeCls = opt.badgeClass ? `fuzzy-badge ${opt.badgeClass}` : "fuzzy-badge";
        return `
          <div class="fuzzy-item${selectedClass}" data-idx="${i}" role="option" aria-selected="${i === this.selectedIdx}">
            <span class="fuzzy-cmd">${opt.displayHtml}</span>
            <span class="fuzzy-meta">
              <span class="${badgeCls}">${escapeHTML(opt.badgeText)}</span>
              ${opt.metaRight ? `<span>${escapeHTML(opt.metaRight)}</span>` : ""}
            </span>
          </div>
        `;
      })
      .join("");

    this.popoverEl.classList.remove("hidden");
    this.setHint("suggest");
    if (animateOpen) {
      this.popoverEl.classList.add("popover-entering");
      this.popoverEl.addEventListener(
        "animationend",
        () => this.popoverEl.classList.remove("popover-entering"),
        { once: true },
      );
    }

    this.popoverEl.querySelectorAll<HTMLElement>(".fuzzy-item").forEach((el) => {
      el.addEventListener("mousedown", (ev) => {
        ev.preventDefault();
        const idx = Number(el.dataset.idx);
        const picked = this.options[idx];
        if (picked) {
          void this.applyOption(picked);
        }
      });
    });
  }

  private async applyOption(opt: PopoverOption): Promise<void> {
    if (opt.kind === "tag" && opt.tagTargetId !== undefined) {
      const start = opt.tagTokenStart ?? 0;
      const end = opt.tagTokenEnd ?? this.inputEl.value.length;
      const rawOut = await this.callbacks.onGetLastOutput(opt.tagTargetId);
      const inlineText = formatOutputForPrompt(rawOut);

      const cur = this.inputEl.value;
      const replacement = inlineText || `[no output from ${opt.valueToApply}]`;
      const nextVal = cur.slice(0, start) + replacement + cur.slice(end);
      const nextCursor = start + replacement.length;

      this.inputEl.value = nextVal;
      this.inputEl.setSelectionRange(nextCursor, nextCursor);
      this.clearAutocomplete();
      this.inputEl.focus();
      return;
    }

    this.inputEl.value = opt.valueToApply;
    this.inputEl.setSelectionRange(opt.valueToApply.length, opt.valueToApply.length);
    this.inputEl.focus();

    // When completing a directory path, immediately query next level for smooth Tab drill-down
    if (opt.kind === "path" && opt.isDir) {
      this.currentGhost = "";
      this.ghostEl.textContent = "";
      void this.refreshAutocomplete();
      return;
    }

    this.clearAutocomplete();
  }

  private cyclePopover(delta: number): void {
    if (this.options.length === 0) return;
    if (this.selectedIdx < 0) {
      this.selectedIdx = delta > 0 ? 0 : this.options.length - 1;
    } else {
      this.selectedIdx = (this.selectedIdx + delta + this.options.length) % this.options.length;
    }
    this.renderPopover(false);
  }

  private bindEvents(): void {
    this.inputEl.addEventListener("focus", () => {
      this.callbacks.onFocus?.();
    });

    this.inputEl.addEventListener("input", () => {
      void this.refreshAutocomplete();
    });

    this.inputEl.addEventListener("keydown", (e: KeyboardEvent) => {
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

      if (e.key === "Tab") {
        if (this.isPopoverOpen() && this.selectedIdx >= 0 && this.options[this.selectedIdx]) {
          e.preventDefault();
          void this.applyOption(this.options[this.selectedIdx]);
          return;
        }
        if (this.currentGhost) {
          e.preventDefault();
          this.inputEl.value = this.currentGhost;
          this.inputEl.setSelectionRange(this.currentGhost.length, this.currentGhost.length);
          this.clearAutocomplete();
          return;
        }
        if (this.isPopoverOpen() && this.options.length > 0) {
          e.preventDefault();
          void this.applyOption(this.options[0]);
          return;
        }
      }

      if (
        e.key === "ArrowRight" &&
        this.currentGhost &&
        this.inputEl.selectionStart === this.inputEl.value.length &&
        this.inputEl.selectionEnd === this.inputEl.value.length
      ) {
        e.preventDefault();
        this.inputEl.value = this.currentGhost;
        this.inputEl.setSelectionRange(this.currentGhost.length, this.currentGhost.length);
        this.clearAutocomplete();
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
        // If `@` tag popover is open, Enter inserts the selected tag's output instead of submitting raw `@...`
        if (this.isPopoverOpen() && this.selectedIdx >= 0 && this.options[this.selectedIdx]?.kind === "tag") {
          void this.applyOption(this.options[this.selectedIdx]);
          return;
        }

        let cmd = this.inputEl.value.trim();
        if (
          this.isPopoverOpen() &&
          this.selectedIdx >= 0 &&
          this.options[this.selectedIdx]?.kind === "command" &&
          !this.options[this.selectedIdx].isPrefix &&
          cmd.toLowerCase() !== this.options[this.selectedIdx].valueToApply.toLowerCase()
        ) {
          cmd = this.options[this.selectedIdx].valueToApply;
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

      if (e.ctrlKey) this.setHint("ctrl");
    });

    this.inputEl.addEventListener("keyup", (e: KeyboardEvent) => {
      if (!e.ctrlKey) this.setHint(this.popoverEl.classList.contains("hidden") ? "idle" : "suggest");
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

function formatOutputForPrompt(raw: string): string {
  const cleaned = raw
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter(Boolean)
    .join(" | ");
  if (cleaned.length > 600) {
    return cleaned.slice(cleaned.length - 600);
  }
  return cleaned;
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

const kbd = (k: string): string => `<kbd>${k}</kbd>`;
const HINTS: Record<string, string> = {
  idle: `${kbd("Enter")} run ${kbd("Ctrl")}${kbd("Enter")} stack ${kbd("@")} tag`,
  ctrl: `${kbd("Ctrl")}${kbd("Enter")} stack now`,
  suggest: `${kbd("Tab")} accept ${kbd("↑")}${kbd("↓")} choose`,
  interactive: `${kbd("q")} or ${kbd("Ctrl")}${kbd("C")} exit`,
};
