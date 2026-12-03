import type { ProcessStatePayload } from "./api";
import type { TerminalPool } from "./terminalPool";
import { formatElapsed } from "./topBar";

export interface DrawerCallbacks {
  onRestart: (processId: string) => void;
  onKillOrDismiss: (processId: string) => void;
  onClose: () => void;
}

/**
 * Slide-Down Glass Overlay Drawer (Section 3.2, FR-3, FR-5, S4):
 * - Smoothly slides down over the viewport (default 70%, drag-resizable from bottom edge)
 * - Supports Maximize/Restore to expand a pill process into the full main terminal area
 * - Mounts the process's persistent xterm.js instance for direct interactive I/O
 */
export class GlassDrawer {
  private stageEl: HTMLElement;
  private drawerEl: HTMLElement;
  private headerEl: HTMLElement;
  private hostEl: HTMLDivElement;
  private resizeHandleEl: HTMLDivElement;
  private dotEl: HTMLSpanElement;
  private labelEl: HTMLSpanElement;
  private wsTagEl: HTMLSpanElement;
  private portEl: HTMLSpanElement;
  private elapsedEl: HTMLSpanElement;
  private maxBtn: HTMLButtonElement;
  private killBtn: HTMLButtonElement;

  private pool: TerminalPool;
  private callbacks: DrawerCallbacks;
  private activePayload: ProcessStatePayload | null = null;
  private maximized = false;
  private customHeightPct = 70;
  private ticker: number;

  constructor(pool: TerminalPool, callbacks: DrawerCallbacks) {
    this.pool = pool;
    this.callbacks = callbacks;

    this.stageEl = document.getElementById("viewport-stage") as HTMLElement;
    this.drawerEl = document.getElementById("glass-drawer") as HTMLElement;
    this.headerEl = this.drawerEl.querySelector(".drawer-header") as HTMLElement;
    this.hostEl = document.getElementById("drawer-terminal-mount") as HTMLDivElement;
    this.resizeHandleEl = document.getElementById("drawer-resize-handle") as HTMLDivElement;
    this.dotEl = document.getElementById("drawer-status-dot") as HTMLSpanElement;
    this.labelEl = document.getElementById("drawer-label") as HTMLSpanElement;
    this.wsTagEl = document.getElementById("drawer-workspace-tag") as HTMLSpanElement;
    this.portEl = document.getElementById("drawer-port-tag") as HTMLSpanElement;
    this.elapsedEl = document.getElementById("drawer-elapsed") as HTMLSpanElement;
    this.maxBtn = document.getElementById("drawer-maximize") as HTMLButtonElement;
    this.killBtn = document.getElementById("drawer-kill") as HTMLButtonElement;

    this.maxBtn.addEventListener("click", () => this.toggleMaximize());
    this.headerEl.addEventListener("dblclick", (ev) => {
      if ((ev.target as HTMLElement).closest("button")) return;
      this.toggleMaximize();
    });

    document.getElementById("drawer-restart")?.addEventListener("click", () => {
      if (this.activePayload) this.callbacks.onRestart(this.activePayload.process.id);
    });
    this.killBtn.addEventListener("click", () => {
      if (this.activePayload) this.callbacks.onKillOrDismiss(this.activePayload.process.id);
    });
    document.getElementById("drawer-close")?.addEventListener("click", () => {
      this.close();
    });

    this.bindBottomDragResize();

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

  public isMaximized(): boolean {
    return this.maximized;
  }

  public getActiveId(): string | null {
    return this.activePayload?.process.id ?? null;
  }

  public toggleMaximize(): void {
    this.setMaximized(!this.maximized);
  }

  public setMaximized(max: boolean): void {
    this.maximized = max;
    this.drawerEl.classList.toggle("maximized", max);
    if (!max) {
      this.drawerEl.style.height = `${this.customHeightPct}%`;
    }
    this.maxBtn.textContent = max ? "⤡ Minimize" : "⤢ Maximize";
    this.maxBtn.title = max ? "Restore drawer size" : "Maximize into Main Terminal";

    window.setTimeout(() => this.pool.fitMounted(), 220);
  }

  public open(payload: ProcessStatePayload): void {
    this.activePayload = payload;
    this.updateHeader(payload);

    if (!this.maximized) {
      this.drawerEl.style.height = `${this.customHeightPct}%`;
    }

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
    if (this.maximized) {
      this.maximized = false;
      this.drawerEl.classList.remove("maximized");
      this.maxBtn.textContent = "⤢ Maximize";
    }
    this.drawerEl.classList.remove("open");
    this.drawerEl.setAttribute("aria-hidden", "true");
    this.pool.unmountCurrent();
    this.callbacks.onClose();
  }

  public destroy(): void {
    window.clearInterval(this.ticker);
  }

  private bindBottomDragResize(): void {
    let dragging = false;

    const onPointerMove = (ev: PointerEvent) => {
      if (!dragging) return;
      const stageRect = this.stageEl.getBoundingClientRect();
      if (stageRect.height <= 0) return;

      const relY = ev.clientY - stageRect.top;
      const pct = Math.max(22, Math.min(96, (relY / stageRect.height) * 100));
      this.customHeightPct = Math.round(pct * 10) / 10;
      this.drawerEl.style.height = `${this.customHeightPct}%`;
    };

    const onPointerUp = () => {
      if (!dragging) return;
      dragging = false;
      this.drawerEl.classList.remove("resizing");
      document.body.style.cursor = "";
      window.removeEventListener("pointermove", onPointerMove);
      window.removeEventListener("pointerup", onPointerUp);
      this.pool.fitMounted();
    };

    this.resizeHandleEl.addEventListener("pointerdown", (ev: PointerEvent) => {
      ev.preventDefault();
      if (this.maximized) {
        this.setMaximized(false);
      }
      dragging = true;
      this.drawerEl.classList.add("resizing");
      document.body.style.cursor = "ns-resize";
      window.addEventListener("pointermove", onPointerMove);
      window.addEventListener("pointerup", onPointerUp);
    });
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
