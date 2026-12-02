import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";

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

const SHARED_THEME = {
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
};

/**
 * Persistent xterm.js instance pool with DOM re-parenting (FR-3).
 * Stacked processes never lose scrollback or ANSI state when the Slide-Down
 * Glass Drawer opens, switches processes, or closes.
 */
export class TerminalPool {
  private entries = new Map<string, PoolEntry>();
  private opts: PoolTerminalOptions;
  private mountedId: string | null = null;
  private resizeObserver: ResizeObserver | null = null;
  private currentHost: HTMLElement | null = null;

  constructor(opts: PoolTerminalOptions) {
    this.opts = opts;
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
      theme: SHARED_THEME,
    });

    const fit = new FitAddon();
    term.loadAddon(fit);

    term.attachCustomKeyEventHandler((ev: KeyboardEvent) => {
      if (this.opts.isGlobalShortcut(ev)) {
        return false; // Let window-level InTerm shortcut handler consume it
      }
      return true;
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
      // Keep buffered pre-mount chunks bounded to ~512KB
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
