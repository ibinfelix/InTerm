import type { AllDSAStats } from "./api";

/**
 * Live DSA Inspector Modal (FR-11):
 * Toggled via Ctrl+Shift+I or `:stats`, renders read-only live instrumentation
 * metrics across all six /internal/dsa/ modules at 500ms refresh intervals.
 */
export class StatsModal {
  private container: HTMLDivElement;
  private fetchStats: () => Promise<AllDSAStats>;
  private onClose: () => void;
  private openState = false;
  private pollTimer: number | null = null;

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
    this.openState = true;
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
    this.container.classList.add("hidden");
    this.container.innerHTML = "";
    this.onClose();
  }

  private async refresh(): Promise<void> {
    if (!this.openState) return;
    try {
      const s = await this.fetchStats();
      this.render(s);
    } catch {
      // Ignore transient poll errors
    }
  }

  private render(s: AllDSAStats): void {
    const topAttention =
      (s.attentionQueue.topItems ?? [])
        .map((item) => `[P${item.priority} ${item.state}] ${item.label}`)
        .join(" · ") || "empty";

    const rbEntries = Object.entries(s.ringBuffers ?? {});
    const rbSummary =
      rbEntries.length > 0
        ? rbEntries
            .map(([id, rb]) => `${id}: ${rb.fillPercent.toFixed(1)}% (${rb.length}/${rb.capacity})`)
            .join(", ")
        : "no active buffers";

    const traversal = (s.processStack.traversalOrder ?? []).join(" → ") || "empty";
    const dagOrder = (s.taskDag.lastSortOrder ?? []).join(" → ") || "none";
    const trackedPorts = (s.collisionGuard.trackedPorts ?? []).map((p) => `:${p}`).join(", ") || "none";

    this.container.innerHTML = `
      <div class="modal-card glass-surface" role="dialog" aria-label="Live DSA Inspector">
        <div class="modal-header">
          <span class="modal-title">Live DSA Inspector · /internal/dsa/ (Read-Only)</span>
          <button id="stats-close-btn" class="glass-btn">Esc</button>
        </div>
        <div class="modal-body">
          <div class="dsa-grid">
            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">ProcessStack</span>
                <span class="dsa-card-type">Doubly Linked List + Hash Map · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Active / Running</span><code>${s.processStack.activeCount} / ${s.processStack.runningCount}</code></div>
              <div class="dsa-kv"><span>Traversal Order</span><code title="${escapeHTML(traversal)}">${escapeHTML(traversal)}</code></div>
              <div class="dsa-kv"><span>Inserts / Deletes / Lookups</span><code>${s.processStack.totalInserts} / ${s.processStack.totalDeletes} / ${s.processStack.totalLookups}</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">AttentionQueue</span>
                <span class="dsa-card-type">Min-Heap · O(log n) / Peek O(1)</span>
              </div>
              <div class="dsa-kv"><span>Heap Size</span><code>${s.attentionQueue.size}</code></div>
              <div class="dsa-kv"><span>Top-3 Priority</span><code title="${escapeHTML(topAttention)}">${escapeHTML(topAttention)}</code></div>
              <div class="dsa-kv"><span>Total Heapifies</span><code>${s.attentionQueue.totalHeapifies}</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">CommandTrie</span>
                <span class="dsa-card-type">Trie + Fuzzy Matcher · O(L) / O(N·L)</span>
              </div>
              <div class="dsa-kv"><span>Nodes / Entries</span><code>${s.commandTrie.nodeCount} / ${s.commandTrie.entryCount}</code></div>
              <div class="dsa-kv"><span>Last Mode / Steps</span><code>${escapeHTML(s.commandTrie.lastQueryMode)} (${s.commandTrie.lastLookupSteps} steps)</code></div>
              <div class="dsa-kv"><span>Prefix / Fuzzy Hits</span><code>${s.commandTrie.totalPrefixHits} / ${s.commandTrie.totalFuzzyHits}</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">RingBuffer</span>
                <span class="dsa-card-type">Circular Buffer (2,000 cap) · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Active Buffers</span><code>${rbEntries.length}</code></div>
              <div class="dsa-kv"><span>Per-Process Fill %</span><code title="${escapeHTML(rbSummary)}">${escapeHTML(rbSummary)}</code></div>
              <div class="dsa-kv"><span>Total Evicted Lines</span><code>${s.totalRingBufferEvicted}</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">CollisionGuard</span>
                <span class="dsa-card-type">Hash Map / Set · O(1)</span>
              </div>
              <div class="dsa-kv"><span>Tracked Keys / Ports</span><code>${s.collisionGuard.activeKeys} keys · ${escapeHTML(trackedPorts)}</code></div>
              <div class="dsa-kv"><span>Total Checks</span><code>${s.collisionGuard.totalChecks}</code></div>
              <div class="dsa-kv"><span>Prevented / Bypassed</span><code>${s.collisionGuard.preventedCollisions} / ${s.collisionGuard.bypassedCollisions}</code></div>
            </div>

            <div class="dsa-card">
              <div class="dsa-card-head">
                <span class="dsa-card-title">TaskDAG</span>
                <span class="dsa-card-type">Adjacency List + Topo Sort · O(V+E)</span>
              </div>
              <div class="dsa-kv"><span>Tasks (V) / Edges (E)</span><code>${s.taskDag.taskCount} / ${s.taskDag.edgeCount}</code></div>
              <div class="dsa-kv"><span>Last Sort Order</span><code title="${escapeHTML(dagOrder)}">${escapeHTML(dagOrder)}</code></div>
              <div class="dsa-kv"><span>Cycle Status</span><code>${escapeHTML(s.taskDag.cycleStatus)} (${s.taskDag.totalCycleChecks} checks)</code></div>
            </div>
          </div>
        </div>
      </div>
    `;

    document.getElementById("stats-close-btn")?.addEventListener("click", () => this.close());
  }
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}
