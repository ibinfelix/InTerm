import type { ProcessStatePayload } from "./api";
import type { TerminalPool } from "./terminalPool";
import { formatElapsed } from "./topBar";

export interface DrawerCallbacks {
  onRestart: (processId: string) => void;
  onKillOrDismiss: (processId: string) => void;
  onClose: () => void;
}

/**
 * Slide-Down Glass Overlay Drawer (Section 3.2, FR-3, FR-5):
 * Smoothly slides down over the upper 70% of the viewport and mounts the
 * selected process's persistent xterm.js instance for direct interactive I/O.
 */
export class GlassDrawer {
  private drawerEl: HTMLElement;
  private hostEl: HTMLDivElement;
  private dotEl: HTMLSpanElement;
  private labelEl: HTMLSpanElement;
  private wsTagEl: HTMLSpanElement;
  private portEl: HTMLSpanElement;
  private elapsedEl: HTMLSpanElement;
  private killBtn: HTMLButtonElement;

  private pool: TerminalPool;
  private callbacks: DrawerCallbacks;
  private activePayload: ProcessStatePayload | null = null;
  private ticker: number;

  constructor(pool: TerminalPool, callbacks: DrawerCallbacks) {
    this.pool = pool;
    this.callbacks = callbacks;

    this.drawerEl = document.getElementById("glass-drawer") as HTMLElement;
    this.hostEl = document.getElementById("drawer-terminal-host") as HTMLDivElement;
    this.dotEl = document.getElementById("drawer-status-dot") as HTMLSpanElement;
    this.labelEl = document.getElementById("drawer-label") as HTMLSpanElement;
    this.wsTagEl = document.getElementById("drawer-workspace-tag") as HTMLSpanElement;
    this.portEl = document.getElementById("drawer-port-tag") as HTMLSpanElement;
    this.elapsedEl = document.getElementById("drawer-elapsed") as HTMLSpanElement;
    this.killBtn = document.getElementById("drawer-kill") as HTMLButtonElement;

    document.getElementById("drawer-restart")?.addEventListener("click", () => {
      if (this.activePayload) this.callbacks.onRestart(this.activePayload.process.id);
    });
    this.killBtn.addEventListener("click", () => {
      if (this.activePayload) this.callbacks.onKillOrDismiss(this.activePayload.process.id);
    });
    document.getElementById("drawer-close")?.addEventListener("click", () => {
      this.close();
    });

    this.ticker = window.setInterval(() => {
      if (this.activePayload && this.activePayload.process.status === "RUNNING") {
        this.elapsedEl.textContent = formatElapsed(
          this.activePayload.process.startedAt,
          this.activePayload.process.endedAt,
        );
      }
    }, 1000);
  }

  public isOpen(): boolean {
    return this.activePayload !== null && this.drawerEl.classList.contains("open");
  }

  public getActiveId(): string | null {
    return this.activePayload?.process.id ?? null;
  }

  public open(payload: ProcessStatePayload): void {
    this.activePayload = payload;
    this.updateHeader(payload);

    this.drawerEl.classList.remove("hidden");
    this.drawerEl.setAttribute("aria-hidden", "false");
    requestAnimationFrame(() => {
      this.drawerEl.classList.add("open");
      this.pool.mount(payload.process.id, this.hostEl);
    });
  }

  public sync(payload: ProcessStatePayload): void {
    if (this.activePayload?.process.id !== payload.process.id) return;
    this.activePayload = payload;
    this.updateHeader(payload);
  }

  public close(): void {
    if (!this.activePayload) return;
    this.activePayload = null;
    this.drawerEl.classList.remove("open");
    this.drawerEl.setAttribute("aria-hidden", "true");
    this.pool.unmountCurrent();
    this.callbacks.onClose();
  }

  public destroy(): void {
    window.clearInterval(this.ticker);
  }

  private updateHeader(payload: ProcessStatePayload): void {
    const p = payload.process;
    this.labelEl.textContent = p.label || p.command;
    this.elapsedEl.textContent = formatElapsed(p.startedAt, p.endedAt);

    if (p.workspaceTag) {
      this.wsTagEl.textContent = p.workspaceTag;
      this.wsTagEl.classList.remove("hidden");
    } else {
      this.wsTagEl.classList.add("hidden");
    }

    if (p.port) {
      this.portEl.textContent = `:${p.port}`;
      this.portEl.classList.remove("hidden");
    } else {
      this.portEl.classList.add("hidden");
    }

    this.dotEl.className =
      p.status === "CRASHED" || payload.urgency === "ERROR" || payload.urgency === "CONFLICT"
        ? "status-dot error"
        : p.status === "EXITED"
          ? "status-dot exited"
          : payload.urgency === "AWAITING_DECISION"
            ? "status-dot decision"
            : "status-dot";

    this.killBtn.textContent = p.status === "RUNNING" ? "✕ Kill" : "✕ Dismiss";
  }
}
