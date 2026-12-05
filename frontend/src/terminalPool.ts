import { Terminal, type ITheme } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { copyToClipboard, readFromClipboard } from "./api";

export type UITheme = "light" | "dark";

export interface PoolTerminalOptions {
  onInput: (processId: string, data: string) => void;
  onResize: (processId: string, cols: number, rows: number) => void;
  isGlobalShortcut: (e: KeyboardEvent) => boolean;
}

interface PoolEntry {
  term: Terminal;
  fit: FitAddon;
  wrapper: HTMLDivElement;
  opened: boolean;
  pendingChunks: string[];
}

export const DARK_XTERM_THEME: ITheme = {
  background: "#00000000",
  foreground: "#eceff4",
  cursor: "#7b9fd4", // = --accent (dark), DESIGN_SYSTEM.md §3.4
  selectionBackground: "rgba(123, 159, 212, 0.3)",
  black: "#1e222a",
  red: "#f87171",
  green: "#34d399",
  yellow: "#fbbf24",
  blue: "#60a5fa",
  magenta: "#c084fc",
  cyan: "#6ee7ff",
  white: "#e2e8f0",
  brightBlack: "#64748b",
  brightRed: "#fca5a5",
  brightGreen: "#6ee7b7",
  brightYellow: "#fde68a",
  brightBlue: "#93c5fd",
  brightMagenta: "#d8b4fe",
  brightCyan: "#a5f3fc",
  brightWhite: "#ffffff",
};

// Authentic Tokyo Night Light (Tokyo Night Day) ANSI palette — muted contrast, vivid jewel inks (S6)
export const LIGHT_XTERM_THEME: ITheme = {
  background: "#00000000",
  foreground: "#343b58",
  cursor: "#2e7de9", // = --accent (light)
  cursorAccent: "#d5d6db",
  selectionBackground: "rgba(46, 125, 233, 0.24)",
  black: "#0f0f14",
  red: "#8c4351",
  green: "#485e30",
  yellow: "#8f5e15",
  blue: "#34548a",
  magenta: "#5a4a78",
  cyan: "#0f4b6e",
  white: "#343b58",
  brightBlack: "#565a6e",
  brightRed: "#c64343",
  brightGreen: "#33635c",
  brightYellow: "#965027",
  brightBlue: "#2e7de9",
  brightMagenta: "#7847bd",
  brightCyan: "#007197",
  brightWhite: "#1f2335",
};

export function getXtermTheme(theme: UITheme): ITheme {
  return theme === "light" ? LIGHT_XTERM_THEME : DARK_XTERM_THEME;
}

/**
 * Persistent xterm.js instance pool with DOM re-parenting (FR-3), copy/paste (FS1),
 * and live Light/Dark ANSI palette switching (S4).
 */
export class TerminalPool {
  private entries = new Map<string, PoolEntry>();
  private opts: PoolTerminalOptions;
  private currentTheme: UITheme = "light";
  private mountedId: string | null = null;
  private resizeObserver: ResizeObserver | null = null;
  private currentHost: HTMLElement | null = null;

  constructor(opts: PoolTerminalOptions) {
    this.opts = opts;
  }

  public setTheme(theme: UITheme): void {
    this.currentTheme = theme;
    const xtermTheme = getXtermTheme(theme);
    for (const entry of this.entries.values()) {
      entry.term.options.theme = xtermTheme;
    }
  }

  public ensure(processId: string, initialReplay?: string): void {
    if (this.entries.has(processId)) {
      if (initialReplay) {
        this.write(processId, initialReplay);
      }
      return;
    }

    const wrapper = document.createElement("div");
    wrapper.style.width = "100%";
    wrapper.style.height = "100%";

    const term = new Terminal({
      allowTransparency: true,
      cursorBlink: true,
      fontFamily: '"Cascadia Code", "JetBrains Mono", Consolas, monospace',
      fontSize: 13.5,
      lineHeight: 1.25,
      scrollback: 5000,
      theme: getXtermTheme(this.currentTheme),
    });

    const fit = new FitAddon();
    term.loadAddon(fit);

    term.attachCustomKeyEventHandler((ev: KeyboardEvent) => {
      if (ev.type === "keydown") {
        const k = ev.key.toLowerCase();
        if (ev.ctrlKey && !ev.altKey && k === "c" && (ev.shiftKey || term.hasSelection())) {
          const sel = term.getSelection();
          if (sel) {
            ev.preventDefault();
            void copyToClipboard(sel);
            term.clearSelection();
            return false;
          }
        }
        if (ev.ctrlKey && !ev.altKey && k === "v") {
          ev.preventDefault();
          void readFromClipboard().then((text) => {
            if (text) this.opts.onInput(processId, text);
          });
          return false;
        }
      }

      if (this.opts.isGlobalShortcut(ev)) {
        return false;
      }
      return true;
    });

    wrapper.addEventListener("contextmenu", (ev) => {
      if (term.hasSelection()) {
        ev.preventDefault();
        void copyToClipboard(term.getSelection());
        term.clearSelection();
      }
    });

    term.onData((data) => {
      this.opts.onInput(processId, data);
    });

    const entry: PoolEntry = {
      term,
      fit,
      wrapper,
      opened: false,
      pendingChunks: initialReplay ? [initialReplay] : [],
    };
    this.entries.set(processId, entry);
  }

  public write(processId: string, data: string): void {
    if (!data) return;
    let entry = this.entries.get(processId);
    if (!entry) {
      this.ensure(processId);
      entry = this.entries.get(processId)!;
    }
    if (!entry.opened) {
      entry.pendingChunks.push(data);
      if (entry.pendingChunks.length > 512) {
        entry.pendingChunks.splice(0, entry.pendingChunks.length - 512);
      }
      return;
    }
    entry.term.write(data);
  }

  public mount(processId: string, host: HTMLElement): void {
    this.ensure(processId);
    const entry = this.entries.get(processId)!;

    if (this.mountedId && this.mountedId !== processId) {
      this.unmountCurrent();
    }

    host.innerHTML = "";
    host.appendChild(entry.wrapper);
    this.mountedId = processId;
    this.currentHost = host;

    if (!entry.opened) {
      entry.term.open(entry.wrapper);
      entry.opened = true;
      if (entry.pendingChunks.length > 0) {
        entry.term.write(entry.pendingChunks.join(""));
        entry.pendingChunks = [];
      }
    }

    this.resizeObserver?.disconnect();
    this.resizeObserver = new ResizeObserver(() => {
      this.fitMounted();
    });
    this.resizeObserver.observe(host);

    requestAnimationFrame(() => {
      this.fitMounted();
      entry.term.focus();
    });
  }

  public unmountCurrent(): void {
    if (!this.mountedId) return;
    const entry = this.entries.get(this.mountedId);
    if (entry && entry.wrapper.parentElement) {
      entry.wrapper.parentElement.removeChild(entry.wrapper);
    }
    this.resizeObserver?.disconnect();
    this.resizeObserver = null;
    this.mountedId = null;
    this.currentHost = null;
  }

  public fitMounted(): void {
    if (!this.mountedId || !this.currentHost) return;
    const entry = this.entries.get(this.mountedId);
    if (!entry || !entry.opened) return;
    try {
      entry.fit.fit();
      this.opts.onResize(this.mountedId, entry.term.cols, entry.term.rows);
    } catch {
      // Ignore transient fit while hidden
    }
  }

  public focusMounted(): void {
    if (!this.mountedId) return;
    this.entries.get(this.mountedId)?.term.focus();
  }

  public dispose(processId: string): void {
    if (this.mountedId === processId) {
      this.unmountCurrent();
    }
    const entry = this.entries.get(processId);
    if (!entry) return;
    entry.term.dispose();
    entry.wrapper.remove();
    this.entries.delete(processId);
  }
}
