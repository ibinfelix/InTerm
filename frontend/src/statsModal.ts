import { icon } from "./icons";
import type { AllDSAStats } from "./api";

/**
 * Live DSA Inspector Modal (FR-11):
 * Toggled via Ctrl+Shift+I or `:stats`. Renders the modal shell ONCE on open
 * and patches only the metric text nodes every 500ms so clicks, text selection,
 * and animations never flicker or reset.
 */
export class StatsModal {
  private container: HTMLDivElement;
  private fetchStats: () => Promise<AllDSAStats>;
  private onClose: () => void;
  private openState = false;
  private pollTimer: number | null = null;
  private fields = new Map<string, HTMLElement>();

  constructor(fetchStats: () => Promise<AllDSAStats>, onClose: () => void) {
    this.container = document.getElementById("stats-modal") as HTMLDivElement;
    this.fetchStats = fetchStats;
    this.onClose = onClose;

    this.container.addEventListener("click", (e) => {
      if (e.target === this.container) {
        this.close();
      }
    });
  }

  public isOpen(): boolean {
    return this.openState;
  }

  public toggle(): void {
    if (this.openState) {
      this.close();
    } else {
      this.open();
    }
  }

  public open(): void {
    if (this.openState) return;
    this.openState = true;
    this.mountShell();
    this.container.classList.remove("hidden");
    void this.refresh();
    this.pollTimer = window.setInterval(() => void this.refresh(), 500);
  }

  public close(): void {
    if (!this.openState) return;
    this.openState = false;
    if (this.pollTimer !== null) {
      window.clearInterval(this.pollTimer);
      this.pollTimer = null;
    }
    this.fields.clear();
    this.container.classList.add("hidden");
    this.container.innerHTML = "";
    this.onClose();
  }

  private mountShell(): void {
    this.container.innerHTML = `
      <div class="modal-card modal-entering" role="dialog" aria-label="DSA Inspector">
        <div class="modal-header">
          <span class="modal-title">DSA Inspector <span class="modal-subtitle">internal/dsa · live, read-only</span></span>
          <button id="stats-close-btn" class="icon-btn" title="Close (Esc)" aria-label="Close">${icon("x", 16)}</button>
        </div>
        <div class="modal-body">
          <div class="dsa-grid">
            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">ProcessStack</span>
                <span class="dsa-card-type">Doubly Linked List + Hash Map · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Active / Running</span><code data-stat="ps-active">…</code></div>
              <div class="dsa-kv wide"><span>Traversal Order</span><code data-stat="ps-order">…</code></div>
              <div class="dsa-kv"><span>Inserts / Deletes / Lookups</span><code data-stat="ps-ops">…</code></div>
              <div class="dsa-kv wide"><span>Agent pills · control pipe</span><code data-stat="ps-agent">…</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">AttentionQueue</span>
                <span class="dsa-card-type">Min-Heap · O(log n) / Peek O(1)</span>
              </div>
              <div class="dsa-kv"><span>Heap Size</span><code data-stat="aq-size">…</code></div>
              <div class="dsa-kv wide"><span>Top 3 by priority</span><code data-stat="aq-top">…</code></div>
              <div class="dsa-kv"><span>Total Heapifies</span><code data-stat="aq-heapifies">…</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">CommandTrie</span>
                <span class="dsa-card-type">Trie + Fuzzy Matcher · O(L) / O(N·L)</span>
              </div>
              <div class="dsa-kv"><span>Nodes / Entries</span><code data-stat="ct-counts">…</code></div>
              <div class="dsa-kv"><span>Last Mode / Steps</span><code data-stat="ct-mode">…</code></div>
              <div class="dsa-kv"><span>Prefix / Fuzzy Hits</span><code data-stat="ct-hits">…</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">RingBuffer</span>
                <span class="dsa-card-type">Circular Buffer (2,000 cap) · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Active Buffers</span><code data-stat="rb-count">…</code></div>
              <div class="dsa-kv wide"><span>Fill per pill</span><code data-stat="rb-fill">…</code></div>
              <div class="dsa-kv"><span>Total Evicted Lines</span><code data-stat="rb-evicted">…</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">CollisionGuard</span>
                <span class="dsa-card-type">Hash Map / Set · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Tracked Keys / Ports</span><code data-stat="cg-tracked">…</code></div>
              <div class="dsa-kv"><span>Total Checks</span><code data-stat="cg-checks">…</code></div>
              <div class="dsa-kv"><span>Prevented / Bypassed</span><code data-stat="cg-prevented">…</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">TaskDAG</span>
                <span class="dsa-card-type">Adjacency List + Topo Sort · O(V+E)</span>
              </div>
              <div class="dsa-kv"><span>Tasks (V) / Edges (E)</span><code data-stat="dag-ve">…</code></div>
              <div class="dsa-kv wide"><span>Last Sort Order</span><code data-stat="dag-order">…</code></div>
              <div class="dsa-kv"><span>Cycle Status</span><code data-stat="dag-status">…</code></div>
            </div>
          </div>
        </div>
      </div>
    `;

    const card = this.container.querySelector(".modal-card");
    card?.addEventListener("animationend", () => card.classList.remove("modal-entering"), { once: true });

    document.getElementById("stats-close-btn")?.addEventListener("click", () => this.close());

    this.fields.clear();
    this.container.querySelectorAll<HTMLElement>("[data-stat]").forEach((el) => {
      const key = el.dataset.stat;
      if (key) this.fields.set(key, el);
    });
  }

  private setField(key: string, value: string, withTitle = false): void {
    const el = this.fields.get(key);
    if (!el) return;
    if (el.textContent !== value) {
      el.textContent = value;
    }
    if (withTitle && el.title !== value) {
      el.title = value;
    }
  }

  private async refresh(): Promise<void> {
    if (!this.openState) return;
    try {
      const s = await this.fetchStats();
      if (!this.openState) return;
      this.patchValues(s);
    } catch {
      // Ignore transient poll errors
    }
  }

  private patchValues(s: AllDSAStats): void {
    const topAttention =
      (s.attentionQueue.topItems ?? [])
        .map((item) => `P${item.priority} ${item.state.toLowerCase().replace(/_/g, " ")} · ${item.label}`)
        .join("\n") || "empty";

    const rbEntries = Object.entries(s.ringBuffers ?? {});
    const rbSummary =
      rbEntries.length > 0
        ? rbEntries
            .map(([id, rb]) => `${id}  ${rb.fillPercent.toFixed(1)}%  (${rb.length}/${rb.capacity})`)
            .join("\n")
        : "no active buffers";

    const traversal = (s.processStack.traversalOrder ?? []).join(" → ") || "empty";
    const dagOrder = (s.taskDag.lastSortOrder ?? []).join(" → ") || "none";
    const trackedPorts = (s.collisionGuard.trackedPorts ?? []).map((p) => `:${p}`).join(", ") || "none";

    this.setField("ps-active", `${s.processStack.activeCount} / ${s.processStack.runningCount}`);
    this.setField("ps-order", traversal, true);
    this.setField("ps-ops", `${s.processStack.totalInserts} / ${s.processStack.totalDeletes} / ${s.processStack.totalLookups}`);
    const ctl = s.control;
    const agentN = s.processStack.agentOwnedCount ?? 0;
    const agentPills = `${agentN} agent pill${agentN === 1 ? "" : "s"}`;
    this.setField(
      "ps-agent",
      ctl?.listening
        ? `${agentPills} · ${ctl.calls} calls · ${ctl.denied} denied · ${ctl.connections} connected`
        : `${agentPills} · pipe offline`,
    );

    this.setField("aq-size", String(s.attentionQueue.size));
    this.setField("aq-top", topAttention, true);
    this.setField("aq-heapifies", String(s.attentionQueue.totalHeapifies));

    this.setField("ct-counts", `${s.commandTrie.nodeCount} / ${s.commandTrie.entryCount}`);
    this.setField("ct-mode", `${s.commandTrie.lastQueryMode} (${s.commandTrie.lastLookupSteps} steps)`);
    this.setField("ct-hits", `${s.commandTrie.totalPrefixHits} / ${s.commandTrie.totalFuzzyHits}`);

    this.setField("rb-count", String(rbEntries.length));
    this.setField("rb-fill", rbSummary, true);
    this.setField("rb-evicted", String(s.totalRingBufferEvicted));

    this.setField("cg-tracked", `${s.collisionGuard.activeKeys} keys · ${trackedPorts}`, true);
    this.setField("cg-checks", String(s.collisionGuard.totalChecks));
    this.setField("cg-prevented", `${s.collisionGuard.preventedCollisions} / ${s.collisionGuard.bypassedCollisions}`);

    this.setField("dag-ve", `${s.taskDag.taskCount} / ${s.taskDag.edgeCount}`);
    this.setField("dag-order", dagOrder, true);
    this.setField("dag-status", `${s.taskDag.cycleStatus} (${s.taskDag.totalCycleChecks} checks)`);
  }
}
