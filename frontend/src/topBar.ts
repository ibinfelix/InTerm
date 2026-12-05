import type { ProcessStatePayload } from "./api";
import { icon } from "./icons";

export interface TopBarCallbacks {
  onFocus: (processId: string) => void;
  onMaximize: (processId: string) => void; // double-click: open in the main pane (FR-20, DEV-009)
  onRestart: (processId: string) => void;
  onKillOrDismiss: (processId: string) => void;
  onReorder: (sourceId: string, targetId: string, after: boolean) => void;
  onAttentionStart?: (processId: string) => void; // a pill just started blinking (FR-6 bell, DEV-012)
}

/**
 * Top Process Stack Bar (Section 3.2, FR-3..FR-6, FS3):
 * - In-place DOM reconciliation (animations play ONLY when new pills enter)
 * - Right-click on any pill immediately kills/dismisses it (FS3); double-click opens it maximized (DEV-009)
 * - HTML5 drag-and-drop reordering synced to ProcessStack in O(1) (FS3)
 * - Smooth activity auto-promotion syncing when a background pill outputs data (FS3)
 * - Edge fades on overflow, only toward a side that has more pills to scroll to (§3.2, BL-002, S11)
 */
export class TopBar {
  private container: HTMLDivElement;
  private items = new Map<string, ProcessStatePayload>();
  private pillEls = new Map<string, HTMLDivElement>();
  private order: string[] = [];
  private activeId: string | null = null;
  private draggingId: string | null = null;
  private callbacks: TopBarCallbacks;
  private ticker: number;
  private sizeObserver: ResizeObserver;
  private fadeFrame = 0;
  private restoring = false; // setAll (startup / reload): pills already waiting don't ring

  constructor(callbacks: TopBarCallbacks) {
    this.callbacks = callbacks;
    this.container = document.getElementById("process-pills") as HTMLDivElement;
    this.ticker = window.setInterval(() => this.updateElapsedTimers(), 1000);

    // Pills change width (elapsed time, ports, enter/exit animations) without the track resizing, so the
    // observer watches the track and every pill; scrolling is the other input.
    this.sizeObserver = new ResizeObserver(() => this.scheduleEdgeFades());
    this.sizeObserver.observe(this.container);
    this.container.addEventListener("scroll", () => this.scheduleEdgeFades(), { passive: true });
  }

  private scheduleEdgeFades(): void {
    if (this.fadeFrame) return;
    this.fadeFrame = requestAnimationFrame(() => {
      this.fadeFrame = 0;
      this.updateEdgeFades();
    });
  }

  /** §3.2: fade a clipped edge only if there are more pills beyond it; no fades without overflow. */
  private updateEdgeFades(): void {
    const el = this.container;
    const overflow = el.scrollWidth > el.clientWidth + 1;
    this.container.classList.toggle("fade-left", overflow && el.scrollLeft > 0);
    this.container.classList.toggle("fade-right", overflow && el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
  }

  public setAll(list: ProcessStatePayload[]): void {
    this.items.clear();
    for (const el of this.pillEls.values()) this.sizeObserver.unobserve(el);
    this.pillEls.clear();
    this.order = [];
    this.container.innerHTML = "";
    for (const item of list) {
      this.items.set(item.process.id, item);
      this.order.push(item.process.id);
    }
    this.restoring = true;
    try {
      this.reconcile(false);
    } finally {
      this.restoring = false;
    }
  }

  public upsert(payload: ProcessStatePayload): void {
    const id = payload.process.id;
    const isNew = !this.items.has(id);
    if (isNew) {
      this.order.push(id);
    }
    this.items.set(id, payload);
    this.reconcile(isNew);

    // FR-21/FR-22: agent-started pills never take over the screen; they announce themselves with a blink
    if (isNew && payload.process.ownerId) {
      const el = this.pillEls.get(id);
      if (el) {
        window.setTimeout(() => el.classList.add("pill-agent-arrived"), 240); // after the 220 ms enter animation
        window.setTimeout(() => el.classList.remove("pill-agent-arrived"), 240 + 1300);
      }
    }

    if (payload.autoDismissSec && payload.autoDismissSec > 0) {
      window.setTimeout(() => {
        this.pillEls.get(id)?.classList.add("fading-out");
      }, Math.max(200, (payload.autoDismissSec - 0.35) * 1000));
    }
  }

  public applyOrder(nextOrder: string[], promotedId?: string): void {
    if (!Array.isArray(nextOrder) || nextOrder.length === 0) return;

    // Keep only IDs we currently know about, preserving backend canonical order
    const valid = nextOrder.filter((id) => this.items.has(id));
    for (const id of this.order) {
      if (!valid.includes(id) && this.items.has(id)) {
        valid.push(id);
      }
    }
    this.order = valid;

    // Reposition existing pill DOM elements cleanly without recreating them
    for (const id of this.order) {
      const el = this.pillEls.get(id);
      if (el) {
        this.container.appendChild(el);
      }
    }
    this.reconcile(false);

    if (promotedId) {
      const el = this.pillEls.get(promotedId);
      if (el) {
        el.classList.remove("pill-activity");
        void el.offsetWidth; // Force reflow so brief flash triggers cleanly
        el.classList.add("pill-activity");
        el.addEventListener("animationend", () => el.classList.remove("pill-activity"), { once: true });
      }
    }
  }

  public remove(processId: string): void {
    this.items.delete(processId);
    this.order = this.order.filter((id) => id !== processId);
    const el = this.pillEls.get(processId);
    if (el) {
      this.sizeObserver.unobserve(el);
      el.remove();
      this.pillEls.delete(processId);
    }
    if (this.activeId === processId) {
      this.activeId = null;
    }
    this.reconcile(false);
  }

  public setActive(processId: string | null): void {
    this.activeId = processId;
    for (const [id, el] of this.pillEls.entries()) {
      el.classList.toggle("active", id === this.activeId);
    }
  }

  public get(processId: string): ProcessStatePayload | undefined {
    return this.items.get(processId);
  }

  public listAll(): ProcessStatePayload[] {
    return this.order
      .map((id) => this.items.get(id))
      .filter((p): p is ProcessStatePayload => Boolean(p));
  }

  public getByPosition(oneBasedIndex: number): ProcessStatePayload | undefined {
    const id = this.order[oneBasedIndex - 1];
    return id ? this.items.get(id) : undefined;
  }

  public getNextId(currentId: string | null): string | null {
    if (this.order.length === 0) return null;
    if (!currentId) return this.order[0];
    const idx = this.order.indexOf(currentId);
    if (idx === -1 || idx + 1 >= this.order.length) {
      return this.order[0];
    }
    return this.order[idx + 1];
  }

  public getRunningCount(): number {
    let count = 0;
    for (const item of this.items.values()) {
      if (item.process.status === "RUNNING") count++;
    }
    return count;
  }

  public destroy(): void {
    window.clearInterval(this.ticker);
  }

  private reconcile(animateNew: boolean): void {
    const uniqueWorkspaces = new Set<string>();
    for (const id of this.order) {
      const ws = this.items.get(id)?.process.workspaceTag;
      if (ws) uniqueWorkspaces.add(ws);
    }
    const showWorkspaceTags = uniqueWorkspaces.size > 1;

    this.order.forEach((id, idx) => {
      const payload = this.items.get(id);
      if (!payload) return;

      let pill = this.pillEls.get(id);
      if (!pill) {
        pill = this.createPillElement(id, animateNew);
        this.pillEls.set(id, pill);
        this.container.appendChild(pill);
      }

      this.patchPillElement(pill, payload, idx, showWorkspaceTags);
    });
    this.scheduleEdgeFades(); // pills added, removed or reordered
  }

  private clearDropIndicators(): void {
    for (const el of this.pillEls.values()) {
      el.classList.remove("drag-over-left", "drag-over-right");
    }
  }

  private createPillElement(id: string, animate: boolean): HTMLDivElement {
    const pill = document.createElement("div");
    pill.className = animate ? "process-pill pill-entering" : "process-pill";
    pill.dataset.procId = id;
    pill.draggable = true;
    this.sizeObserver.observe(pill);

    if (animate) {
      pill.addEventListener("animationend", () => pill.classList.remove("pill-entering"), { once: true });
    }

    pill.innerHTML = `
      <span class="status-dot" data-role="dot"></span>
      <span class="pill-idx" data-role="idx"></span>
      <span class="pill-tag hidden" data-role="ws"></span>
      <span class="pill-label" data-role="label"></span>
      <span class="pill-port hidden" data-role="port"></span>
      <span class="pill-agent hidden" data-role="agent">agent</span>
      <span class="pill-tail">
        <span class="pill-elapsed" data-role="elapsed"></span>
        <span class="pill-quick-actions">
          <button class="pill-action-btn" data-action="restart" title="Restart (Ctrl+Shift+R)" aria-label="Restart">${icon("rotate-cw", 14)}</button>
          <button class="pill-action-btn danger" data-action="kill" title="Close (Ctrl+W or right-click)" aria-label="Close">${icon("x", 14)}</button>
        </span>
      </span>
    `;

    // Left click: toggle focus drawer or quick-control button
    pill.addEventListener("click", (ev) => {
      const target = ev.target as HTMLElement;
      const btn = target.closest<HTMLButtonElement>("[data-action]");
      if (btn) {
        ev.stopPropagation();
        if (btn.dataset.action === "restart") {
          this.callbacks.onRestart(id);
        } else if (btn.dataset.action === "kill") {
          this.callbacks.onKillOrDismiss(id);
        }
        return;
      }
      // The second click of a double-click must not toggle the drawer closed again; dblclick handles it.
      if (ev.detail >= 2) return;
      this.callbacks.onFocus(id);
    });

    // Double click: quick maximize into the main pane (FR-20, DEV-009)
    pill.addEventListener("dblclick", (ev) => {
      if ((ev.target as HTMLElement).closest("[data-action]")) return;
      this.callbacks.onMaximize(id);
    });

    // Right click: immediately kill/dismiss pill (FS3)
    pill.addEventListener("contextmenu", (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      this.callbacks.onKillOrDismiss(id);
    });

    // Drag-and-drop pill reordering (FS3)
    pill.addEventListener("dragstart", (ev) => {
      this.draggingId = id;
      pill.classList.add("dragging");
      if (ev.dataTransfer) {
        ev.dataTransfer.effectAllowed = "move";
        ev.dataTransfer.setData("text/plain", id);
      }
    });

    pill.addEventListener("dragover", (ev) => {
      if (!this.draggingId || this.draggingId === id) return;
      ev.preventDefault();
      if (ev.dataTransfer) {
        ev.dataTransfer.dropEffect = "move";
      }
      const rect = pill.getBoundingClientRect();
      const after = ev.clientX > rect.left + rect.width / 2;
      this.clearDropIndicators();
      pill.classList.add(after ? "drag-over-right" : "drag-over-left");
    });

    pill.addEventListener("dragleave", () => {
      pill.classList.remove("drag-over-left", "drag-over-right");
    });

    pill.addEventListener("drop", (ev) => {
      ev.preventDefault();
      const sourceId = this.draggingId || ev.dataTransfer?.getData("text/plain");
      this.clearDropIndicators();
      if (!sourceId || sourceId === id) return;

      const rect = pill.getBoundingClientRect();
      const after = ev.clientX > rect.left + rect.width / 2;

      // Update local order immediately for zero-latency feel, then persist to ProcessStack
      const without = this.order.filter((item) => item !== sourceId);
      const targetIdx = without.indexOf(id);
      if (targetIdx !== -1) {
        without.splice(after ? targetIdx + 1 : targetIdx, 0, sourceId);
        this.applyOrder(without);
        this.callbacks.onReorder(sourceId, id, after);
      }
    });

    pill.addEventListener("dragend", () => {
      this.draggingId = null;
      pill.classList.remove("dragging");
      this.clearDropIndicators();
    });

    return pill;
  }

  private patchPillElement(
    pill: HTMLDivElement,
    payload: ProcessStatePayload,
    idx: number,
    showWorkspaceTags: boolean,
  ): void {
    const p = payload.process;

    pill.title = `${p.command}\n${p.cwd}${payload.urgencyReason ? `\n${payload.urgencyReason}` : ""}\nClick: show · Double-click: maximize · Right-click: close · Drag: reorder`;

    pill.classList.toggle("active", this.activeId === p.id);
    pill.classList.toggle("exited", p.status === "EXITED");
    pill.classList.toggle("crashed", p.status === "CRASHED");
    const waiting = p.status === "RUNNING" && payload.urgency === "AWAITING_DECISION";
    if (waiting && !pill.classList.contains("pulse-decision") && !this.restoring) {
      this.callbacks.onAttentionStart?.(p.id);
    }
    pill.classList.toggle("pulse-decision", waiting);
    pill.classList.toggle("pulse-error", payload.urgency === "ERROR" || payload.urgency === "CONFLICT");

    const dot = pill.querySelector<HTMLElement>('[data-role="dot"]');
    if (dot) {
      dot.className =
        p.status === "CRASHED" || payload.urgency === "ERROR" || payload.urgency === "CONFLICT"
          ? "status-dot error"
          : p.status === "EXITED"
            ? "status-dot exited"
            : payload.urgency === "AWAITING_DECISION"
              ? "status-dot decision"
              : "status-dot";
    }

    const idxEl = pill.querySelector<HTMLElement>('[data-role="idx"]');
    if (idxEl) {
      idxEl.textContent = idx < 9 ? String(idx + 1) : "";
      idxEl.classList.toggle("hidden", idx >= 9);
    }

    const wsEl = pill.querySelector<HTMLElement>('[data-role="ws"]');
    if (wsEl) {
      wsEl.textContent = p.workspaceTag || "";
      wsEl.classList.toggle("hidden", !(showWorkspaceTags && p.workspaceTag));
    }

    const labelEl = pill.querySelector<HTMLElement>('[data-role="label"]');
    if (labelEl) {
      labelEl.textContent = p.label || p.command;
    }

    const portEl = pill.querySelector<HTMLElement>('[data-role="port"]');
    if (portEl) {
      portEl.textContent = p.port ? `:${p.port}` : "";
      portEl.classList.toggle("hidden", !p.port);
    }

    const elapsedEl = pill.querySelector<HTMLElement>('[data-role="elapsed"]');
    if (elapsedEl) {
      elapsedEl.textContent = formatElapsed(p.startedAt, p.endedAt);
    }

    // FR-22: agent-owned pills carry an "agent" badge naming the pill whose agent started them
    const agentEl = pill.querySelector<HTMLElement>('[data-role="agent"]');
    if (agentEl) {
      agentEl.classList.toggle("hidden", !p.ownerId);
      if (p.ownerId) {
        const owner = this.items.get(p.ownerId)?.process;
        const ownerName = owner ? `${owner.label || owner.command} (${p.ownerId})` : p.ownerId;
        agentEl.title = `Started by the agent in ${ownerName}`;
        agentEl.textContent = owner ? `agent · ${owner.label || owner.command}` : "agent";
      }
    }

    const killBtn = pill.querySelector<HTMLButtonElement>('[data-action="kill"]');
    if (killBtn) {
      killBtn.title = p.status === "RUNNING" ? "Stop (Ctrl+W or right-click)" : "Dismiss (Ctrl+W or right-click)";
    }
  }

  private updateElapsedTimers(): void {
    for (const id of this.order) {
      const payload = this.items.get(id);
      if (!payload || payload.process.status !== "RUNNING") continue;
      const el = this.pillEls.get(id)?.querySelector<HTMLElement>('[data-role="elapsed"]');
      if (el) {
        el.textContent = formatElapsed(payload.process.startedAt, payload.process.endedAt);
      }
    }
  }
}

export function formatElapsed(startedAt: string, endedAt?: string): string {
  const startMs = Date.parse(startedAt);
  if (Number.isNaN(startMs)) return "0s";
  const endMs = endedAt ? Date.parse(endedAt) : Date.now();
  const sec = Math.max(0, Math.floor((endMs - startMs) / 1000));
  if (sec < 60) return `${sec}s`;
  const min = Math.floor(sec / 60);
  const rem = sec % 60;
  if (min < 60) return `${min}m${rem < 10 ? "0" : ""}${rem}s`;
  const hrs = Math.floor(min / 60);
  return `${hrs}h${min % 60}m`;
}
