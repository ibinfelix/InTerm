import type { ProcessStatePayload } from "./api";

export interface TopBarCallbacks {
  onFocus: (processId: string) => void;
  onRestart: (processId: string) => void;
  onKillOrDismiss: (processId: string) => void;
}

/**
 * Top Process Stack Bar (Section 3.2, FR-3, FR-4, FR-5, FR-6):
 * Displays liquid glass pills for active & exited background processes
 * with status dot, workspace tag (when multi-workspace), command label,
 * listening port badge, live elapsed timer, urgency pulse, and quick controls.
 */
export class TopBar {
  private container: HTMLDivElement;
  private items = new Map<string, ProcessStatePayload>();
  private order: string[] = [];
  private activeId: string | null = null;
  private callbacks: TopBarCallbacks;
  private ticker: number;

  constructor(callbacks: TopBarCallbacks) {
    this.callbacks = callbacks;
    this.container = document.getElementById("process-pills") as HTMLDivElement;
    this.ticker = window.setInterval(() => this.updateElapsedTimers(), 1000);
  }

  public setAll(list: ProcessStatePayload[]): void {
    this.items.clear();
    this.order = [];
    for (const item of list) {
      this.items.set(item.process.id, item);
      this.order.push(item.process.id);
    }
    this.render();
  }

  public upsert(payload: ProcessStatePayload): void {
    const id = payload.process.id;
    if (!this.items.has(id)) {
      this.order.push(id);
    }
    this.items.set(id, payload);
    this.render();

    if (payload.autoDismissSec && payload.autoDismissSec > 0) {
      window.setTimeout(() => {
        const el = this.container.querySelector(`[data-proc-id="${id}"]`);
        el?.classList.add("fading-out");
      }, Math.max(200, (payload.autoDismissSec - 0.35) * 1000));
    }
  }

  public remove(processId: string): void {
    this.items.delete(processId);
    this.order = this.order.filter((id) => id !== processId);
    if (this.activeId === processId) {
      this.activeId = null;
    }
    this.render();
  }

  public setActive(processId: string | null): void {
    this.activeId = processId;
    this.render();
  }

  public get(processId: string): ProcessStatePayload | undefined {
    return this.items.get(processId);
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

  private render(): void {
    const uniqueWorkspaces = new Set<string>();
    for (const id of this.order) {
      const ws = this.items.get(id)?.process.workspaceTag;
      if (ws) uniqueWorkspaces.add(ws);
    }
    const showWorkspaceTags = uniqueWorkspaces.size > 1;

    this.container.innerHTML = "";

    this.order.forEach((id, idx) => {
      const payload = this.items.get(id);
      if (!payload) return;
      const p = payload.process;

      const pill = document.createElement("div");
      pill.className = "process-pill";
      pill.dataset.procId = id;
      pill.title = `${p.command}\nCWD: ${p.cwd}\nStatus: ${p.status}${payload.urgencyReason ? `\nAttention: ${payload.urgencyReason}` : ""}`;

      if (this.activeId === id) pill.classList.add("active");
      if (p.status === "EXITED") pill.classList.add("exited");
      if (p.status === "CRASHED") pill.classList.add("crashed");
      if (p.status === "RUNNING" && payload.urgency === "AWAITING_DECISION") {
        pill.classList.add("pulse-decision");
      } else if (payload.urgency === "ERROR" || payload.urgency === "CONFLICT") {
        pill.classList.add("pulse-error");
      }

      const dotClass =
        p.status === "CRASHED" || payload.urgency === "ERROR" || payload.urgency === "CONFLICT"
          ? "status-dot error"
          : p.status === "EXITED"
            ? "status-dot exited"
            : payload.urgency === "AWAITING_DECISION"
              ? "status-dot decision"
              : "status-dot";

      const parts: string[] = [
        `<span class="${dotClass}"></span>`,
        idx < 9 ? `<span class="pill-idx">${idx + 1}</span>` : "",
        showWorkspaceTags && p.workspaceTag ? `<span class="pill-tag">${escapeHTML(p.workspaceTag)}</span>` : "",
        `<span class="pill-label">${escapeHTML(p.label || p.command)}</span>`,
        p.port ? `<span class="pill-port">:${p.port}</span>` : "",
        `<span class="pill-elapsed" data-elapsed-id="${id}">${formatElapsed(p.startedAt, p.endedAt)}</span>`,
        `<span class="pill-quick-actions">
          <button class="pill-action-btn" data-action="restart" title="Restart (Alt+R)">↻</button>
          <button class="pill-action-btn danger" data-action="kill" title="${p.status === "RUNNING" ? "Kill (Alt+K)" : "Dismiss (Alt+K)"}">×</button>
        </span>`,
      ];
      pill.innerHTML = parts.join("");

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
        this.callbacks.onFocus(id);
      });

      this.container.appendChild(pill);
    });
  }

  private updateElapsedTimers(): void {
    for (const id of this.order) {
      const payload = this.items.get(id);
      if (!payload || payload.process.status !== "RUNNING") continue;
      const el = this.container.querySelector<HTMLElement>(`[data-elapsed-id="${id}"]`);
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

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
