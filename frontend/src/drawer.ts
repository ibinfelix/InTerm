import { icon } from "./icons";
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
 * - Maximize = main-pane takeover (FR-20, S11): the pill's persistent xterm.js moves into the Main Output
 *   Viewport under a slim header; the main terminal is only hidden (never disposed) and keeps its output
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
  private takeoverEl: HTMLElement;
  private takeoverHostEl: HTMLDivElement;
  private takeoverDotEl: HTMLSpanElement;
  private takeoverLabelEl: HTMLSpanElement;
  private takeoverPortEl: HTMLSpanElement;
  private takeoverElapsedEl: HTMLSpanElement;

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
    this.takeoverEl = document.getElementById("pill-takeover") as HTMLElement;
    this.takeoverHostEl = document.getElementById("takeover-terminal-mount") as HTMLDivElement;
    this.takeoverDotEl = document.getElementById("takeover-status-dot") as HTMLSpanElement;
    this.takeoverLabelEl = document.getElementById("takeover-label") as HTMLSpanElement;
    this.takeoverPortEl = document.getElementById("takeover-port-tag") as HTMLSpanElement;
    this.takeoverElapsedEl = document.getElementById("takeover-elapsed") as HTMLSpanElement;

    this.maxBtn.addEventListener("click", () => this.toggleMaximize());
    document.getElementById("takeover-minimize")?.addEventListener("click", () => this.close());
    // DESIGN_SYSTEM.md §3.7: Lucide icons in the header buttons (no unicode glyphs)
    const withIcon = (id: string, name: Parameters<typeof icon>[0], text: string) => {
      const b = document.getElementById(id);
      if (b) b.innerHTML = text ? `${icon(name, 14)}<span>${text}</span>` : icon(name, 16);
    };
    withIcon("takeover-minimize", "minimize-2", "Minimize");
    withIcon("drawer-maximize", "maximize-2", "Maximize");
    withIcon("drawer-restart", "rotate-cw", "Restart");
    withIcon("drawer-close", "chevron-up", "");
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
        const elapsed = formatElapsed(this.activePayload.process.startedAt, this.activePayload.process.endedAt);
        this.elapsedEl.textContent = elapsed;
        this.takeoverElapsedEl.textContent = elapsed;
      }
    }, 1000);
  }

  public isOpen(): boolean {
    return this.activePayload !== null && (this.maximized || this.drawerEl.classList.contains("open"));
  }

  /** True while the active pill owns the Main Output Viewport (FR-20). */
  public isMaximized(): boolean {
    return this.maximized;
  }

  public getActiveId(): string | null {
    return this.activePayload?.process.id ?? null;
  }

  public toggleMaximize(): void {
    this.setMaximized(!this.maximized);
  }

  /** Maximize moves the open pill into the main pane; un-maximizing restores the main terminal (FR-20). */
  public setMaximized(max: boolean): void {
    if (!this.activePayload) return;
    if (max && !this.maximized) {
      this.open(this.activePayload, true);
    } else if (!max && this.maximized) {
      this.close();
    }
  }

  /**
   * Shows a pill. `maximize` picks the main-pane takeover (FR-20/FR-21) or the slide-down drawer; by default a
   * pill switch (Ctrl+Tab, Ctrl+1..9) keeps the current presentation.
   */
  public open(payload: ProcessStatePayload, maximize = this.maximized): void {
    this.activePayload = payload;
    this.updateHeader(payload);

    if (maximize) {
      this.showTakeover(payload.process.id);
      return;
    }
    this.hideTakeover();

    this.drawerEl.style.height = `${this.customHeightPct}%`;
    this.drawerEl.classList.remove("hidden");
    this.drawerEl.setAttribute("aria-hidden", "false");
    requestAnimationFrame(() => {
      if (this.activePayload?.process.id !== payload.process.id || this.maximized) return;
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
    this.hideTakeover();
    this.drawerEl.classList.remove("open");
    this.drawerEl.setAttribute("aria-hidden", "true");
    this.pool.unmountCurrent();
    this.callbacks.onClose();
  }

  private showTakeover(processId: string): void {
    this.maximized = true;
    this.drawerEl.classList.remove("open");
    this.drawerEl.setAttribute("aria-hidden", "true");
    this.stageEl.classList.add("takeover");
    this.takeoverEl.classList.remove("hidden");
    this.takeoverEl.setAttribute("aria-hidden", "false");
    // Re-parent the persistent xterm into the main pane; mount() refits it and syncs the PTY size, and the
    // backend's resize suppression keeps that repaint from counting as FR-19 activity.
    this.pool.mount(processId, this.takeoverHostEl);
  }

  private hideTakeover(): void {
    if (!this.maximized) return;
    this.maximized = false;
    this.stageEl.classList.remove("takeover");
    this.takeoverEl.classList.add("hidden");
    this.takeoverEl.setAttribute("aria-hidden", "true");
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
    this.takeoverLabelEl.textContent = p.label || p.command;
    this.elapsedEl.textContent = formatElapsed(p.startedAt, p.endedAt);
    this.takeoverElapsedEl.textContent = this.elapsedEl.textContent;

    if (p.workspaceTag) {
      this.wsTagEl.textContent = p.workspaceTag;
      this.wsTagEl.classList.remove("hidden");
    } else {
      this.wsTagEl.classList.add("hidden");
    }

    for (const el of [this.portEl, this.takeoverPortEl]) {
      el.textContent = p.port ? `:${p.port}` : "";
      el.classList.toggle("hidden", !p.port);
    }

    this.dotEl.className =
      p.status === "CRASHED" || payload.urgency === "ERROR" || payload.urgency === "CONFLICT"
        ? "status-dot error"
        : p.status === "EXITED"
          ? "status-dot exited"
          : payload.urgency === "AWAITING_DECISION"
            ? "status-dot decision"
            : "status-dot";
    this.takeoverDotEl.className = this.dotEl.className;

    const killMode = p.status === "RUNNING" ? "stop" : "dismiss";
    if (this.killBtn.dataset.mode !== killMode) {
      this.killBtn.dataset.mode = killMode;
      this.killBtn.innerHTML =
        killMode === "stop" ? `${icon("square", 14)}<span>Stop</span>` : `${icon("x", 14)}<span>Dismiss</span>`;
    }
  }
}
