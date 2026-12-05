import { agentSetupDone, api, copyToClipboard, type AgentSetupStatus, type Settings, type WorkspaceBookmark } from "./api";

export interface OptionsMenuCallbacks {
  onSwitchWorkspace: (path: string) => Promise<void>;
  onOpenNewWindow: (path: string) => Promise<void>;
  onBookmarkCurrent: (name?: string) => Promise<WorkspaceBookmark[]>;
  onPickAndBookmark: () => Promise<WorkspaceBookmark[]>;
  onRenameWorkspace: (path: string, newName: string) => Promise<WorkspaceBookmark[]>;
  onRemoveWorkspace: (path: string) => Promise<WorkspaceBookmark[]>;
  onUpdateSettings: (next: Settings) => Promise<Settings>;
  onOpenDSAInspector: () => void;
  onClose: () => void;
}

/**
 * Essential Options & Saved Workspaces Menu (FR-16, FR-17):
 * Mounts the modal card ONCE on open and updates inner sections in place
 * so interacting with dropdowns, keywords, or bookmarks never replays entrance animations.
 */
export class OptionsMenu {
  private container: HTMLDivElement;
  private callbacks: OptionsMenuCallbacks;
  private settings: Settings;
  private bookmarks: WorkspaceBookmark[] = [];
  private currentCwd = "";
  private openState = false;
  private renamingPath: string | null = null;

  constructor(initialSettings: Settings, callbacks: OptionsMenuCallbacks) {
    this.container = document.getElementById("options-modal") as HTMLDivElement;
    this.settings = initialSettings;
    this.callbacks = callbacks;

    this.container.addEventListener("click", (e) => {
      if (e.target === this.container) {
        this.close();
      }
    });
  }

  public isOpen(): boolean {
    return this.openState;
  }

  public setState(settings: Settings, bookmarks: WorkspaceBookmark[], cwd: string): void {
    this.settings = settings;
    this.bookmarks = bookmarks;
    this.currentCwd = cwd;
    if (this.openState) this.syncSections();
  }

  public setBookmarks(bookmarks: WorkspaceBookmark[]): void {
    this.bookmarks = bookmarks;
    if (this.openState) this.renderBookmarksSection();
  }

  public setSettings(settings: Settings): void {
    this.settings = settings;
    if (this.openState) this.syncSettingsInputs();
  }

  public setCwd(cwd: string): void {
    this.currentCwd = cwd;
    const btn = document.getElementById("opt-bm-current");
    if (btn) btn.title = cwd;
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
    this.renamingPath = null;
    this.mountShell();
    this.syncSections();
    this.container.classList.remove("hidden");
  }

  public close(): void {
    if (!this.openState) return;
    this.openState = false;
    this.renamingPath = null;
    this.container.classList.add("hidden");
    this.container.innerHTML = "";
    this.callbacks.onClose();
  }

  private mountShell(): void {
    this.container.innerHTML = `
      <div class="modal-card modal-entering glass-surface" role="dialog" aria-label="Options and Saved Workspaces">
        <div class="modal-header">
          <span class="modal-title">Workspaces &amp; Essential Options</span>
          <button id="opt-close-btn" class="glass-btn">Esc</button>
        </div>
        <div class="modal-body">
          <!-- FR-16: Saved Workspaces -->
          <div class="opt-section">
            <div style="display:flex; align-items:center; justify-content:space-between; gap:8px;">
              <span class="opt-section-title">Saved Workspaces</span>
              <div style="display:flex; gap:6px;">
                <button id="opt-bm-current" class="glass-btn glass-btn-primary" title="${escapeHTML(this.currentCwd)}">+ Bookmark Current</button>
                <button id="opt-bm-pick" class="glass-btn">Pick Folder…</button>
              </div>
            </div>
            <div id="opt-workspaces-list" class="workspace-list"></div>
          </div>

          <!-- FR-17: Essential Settings -->
          <div class="opt-section">
            <span class="opt-section-title">Terminal &amp; Appearance Settings</span>

            <div class="opt-row">
              <div>
                <div>Auto-Exit Pill Mode</div>
                <div style="font-size:11px; color:var(--text-muted);">Behavior of Top Bar pills on clean exit (exit code 0)</div>
              </div>
              <select id="opt-exit-mode" class="opt-select">
                <option value="persistent">Persistent (Default)</option>
                <option value="auto-dismiss-clean">Auto-Dismiss Clean Exits (3s)</option>
              </select>
            </div>

            <div class="opt-row">
              <div>
                <div>Auto-Stack Timeout (ms)</div>
                <div style="font-size:11px; color:var(--text-muted);">Grace period before promoting long-running commands to Top Bar</div>
              </div>
              <input id="opt-timeout" class="opt-input" type="number" min="200" max="60000" step="100" style="width:110px;" />
            </div>

            <div class="opt-row">
              <div>
                <div>Color Theme</div>
                <div style="font-size:11px; color:var(--text-muted);">Switch between bright Light Mode and Dark Mode</div>
              </div>
              <select id="opt-theme" class="opt-select">
                <option value="light">Light (Tokyo Night Light)</option>
                <option value="dark">Dark</option>
              </select>
            </div>

            <div class="opt-row">
              <div>
                <div>Window Backdrop</div>
                <div style="font-size:11px; color:var(--text-muted);">Native Windows 11 translucent material or opaque dark mode</div>
              </div>
              <select id="opt-backdrop" class="opt-select">
                <option value="acrylic">Acrylic</option>
                <option value="mica">Mica</option>
                <option value="solid">Solid Dark</option>
              </select>
            </div>

            <div class="opt-row">
              <div>
                <div>Flash Taskbar on Attention</div>
                <div style="font-size:11px; color:var(--text-muted);">Flash the taskbar button when a pill is waiting for you and InTerm isn't focused</div>
              </div>
              <select id="opt-flash-taskbar" class="opt-select">
                <option value="on">On (Default)</option>
                <option value="off">Off</option>
              </select>
            </div>

            <div class="opt-row">
              <div>
                <div>New-Pill View</div>
                <div style="font-size:11px; color:var(--text-muted);">Open new pills in the main pane, or keep them in the Top Bar (Instant-Stack Keywords still open)</div>
              </div>
              <select id="opt-new-pill-view" class="opt-select">
                <option value="maximize">Maximize (Default)</option>
                <option value="minimized">Minimized</option>
              </select>
            </div>

            <div class="opt-row" style="flex-direction:column; align-items:stretch; gap:8px;">
              <div style="display:flex; align-items:center; justify-content:space-between; gap:8px;">
                <div>
                  <div>Instant-Stack Keywords (0ms)</div>
                  <div style="font-size:11px; color:var(--text-muted);">Command prefixes that immediately detach into Top Bar</div>
                </div>
                <div style="display:flex; gap:6px;">
                  <input id="opt-kw-input" class="opt-input" placeholder="e.g. cargo watch" style="width:165px;" />
                  <button id="opt-kw-add" class="glass-btn">Add</button>
                </div>
              </div>
              <div id="opt-keywords-tags" class="keyword-tags"></div>
            </div>
          </div>

          <div class="opt-section">
            <span class="opt-section-title">AI Agents</span>
            <div style="font-size:11px; color:var(--text-muted);">
              Let Claude Code and Antigravity run dev servers as pills you can see, and make their pills blink when they need you. Set up adds the InTerm MCP server to each installed agent and a Notification hook to Claude Code (settings.json is backed up first). InTerm never edits your repos.
            </div>
            <div class="opt-row">
              <div>
                <div>Connection</div>
                <div id="opt-agent-status" class="agent-status">Checking…</div>
              </div>
              <div class="agent-setup-actions">
                <button id="opt-agent-remove" class="glass-btn hidden">Remove</button>
                <button id="opt-agent-setup" class="glass-btn glass-btn-primary" disabled>Set up</button>
              </div>
            </div>
            <details class="agent-manual">
              <summary>Manual setup and agent instructions</summary>
              <div id="opt-agent-snippets" class="agent-snippets"></div>
            </details>
          </div>

          <div class="opt-section">
            <span class="opt-section-title">Diagnostics &amp; Evaluation</span>
            <div class="opt-row">
              <div>
                <div>Live DSA Inspector</div>
                <div style="font-size:11px; color:var(--text-muted);">View real-time operation counters across all 6 /internal/dsa/ modules (Ctrl+Shift+I or :stats)</div>
              </div>
              <button id="opt-open-dsa" class="glass-btn glass-btn-primary">
                <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M3 3v18h18"/><path d="M7 16l4-6 4 3 5-7"/>
                </svg>
                <span>Open DSA Inspector</span>
              </button>
            </div>
          </div>

          <div class="opt-section">
            <span class="opt-section-title">Keyboard Shortcuts</span>
            <div class="opt-row" style="font-family:var(--font-mono); font-size:11.5px; color:var(--text-secondary); flex-wrap:wrap; gap:8px;">
              <span><strong>Ctrl+Enter</strong> Stack cmd</span>
              <span><strong>Ctrl+1..9</strong> Toggle pill</span>
              <span><strong>Shift+Esc</strong> Hide pill</span>
              <span><strong>Ctrl+Tab</strong> Cycle pills</span>
              <span><strong>Ctrl+W</strong> Close/Kill pill</span>
              <span><strong>Ctrl+Shift+R</strong> Restart</span>
              <span><strong>Ctrl+Shift+D</strong> Top alert</span>
              <span><strong>Ctrl+,</strong> Menu</span>
              <span><strong>Ctrl+Shift+I</strong> DSA</span>
            </div>
          </div>
        </div>
      </div>
    `;

    const card = this.container.querySelector(".modal-card");
    card?.addEventListener("animationend", () => card.classList.remove("modal-entering"), { once: true });

    this.renderAgentSnippets();
    void this.refreshAgentStatus();
    this.bindStaticEvents();
  }

  // DEV-011 (S13): one-click connect / remove, with the per-agent state.
  private showAgentStatus(st: AgentSetupStatus | null, busy = false): void {
    const label = document.getElementById("opt-agent-status");
    const setup = document.getElementById("opt-agent-setup") as HTMLButtonElement | null;
    const remove = document.getElementById("opt-agent-remove") as HTMLButtonElement | null;
    if (!label || !setup || !remove) return;
    if (!st) {
      label.textContent = busy ? "Working…" : "Checking…";
      setup.disabled = true;
      remove.disabled = true;
      return;
    }
    const line = (name: string, a: AgentSetupStatus["claude"], withHook: boolean) => {
      if (!a.installed) return `${name}: not installed`;
      const parts = [a.mcp ? "✓ MCP" : "✗ MCP"];
      if (withHook) parts.push(a.hook ? "✓ hook" : "✗ hook");
      return `${name}: ${parts.join(", ")}${a.error ? ` (${a.error})` : ""}`;
    };
    label.textContent = `${line("Claude Code", st.claude, true)} · ${line("Antigravity", st.antigravity, false)}`;
    const any = st.claude.installed || st.antigravity.installed;
    const done = agentSetupDone(st);
    setup.disabled = !any || done;
    setup.textContent = done && any ? "Connected" : "Set up";
    const connected = st.claude.mcp || st.claude.hook || st.antigravity.mcp;
    remove.classList.toggle("hidden", !connected);
    remove.disabled = false;
  }

  private async refreshAgentStatus(): Promise<void> {
    this.showAgentStatus(null);
    try {
      this.showAgentStatus(await api.agentSetupStatus());
    } catch {
      const label = document.getElementById("opt-agent-status");
      if (label) label.textContent = "Could not check the agents.";
    }
  }

  private async runAgentSetup(remove: boolean): Promise<void> {
    this.showAgentStatus(null, true);
    const st = remove ? await api.removeAgentSetup() : await api.setUpAgents();
    this.showAgentStatus(st);
  }

  // FR-22 / FR-6 (S13): copyable agent setup. Nothing is written to the user's agent configs or repos.
  private renderAgentSnippets(): void {
    const host = document.getElementById("opt-agent-snippets");
    if (!host) return;
    host.replaceChildren();
    for (const s of AGENT_SNIPPETS) {
      const row = document.createElement("div");
      row.className = "agent-snippet";
      const head = document.createElement("div");
      head.className = "agent-snippet-head";
      const text = document.createElement("div");
      const title = document.createElement("div");
      title.textContent = s.title;
      const hint = document.createElement("div");
      hint.className = "agent-snippet-hint";
      hint.textContent = s.hint;
      text.append(title, hint);
      const btn = document.createElement("button");
      btn.className = "glass-btn";
      btn.textContent = "Copy";
      btn.addEventListener("click", async () => {
        await copyToClipboard(s.text);
        btn.textContent = "Copied";
        window.setTimeout(() => (btn.textContent = "Copy"), 1400);
      });
      head.append(text, btn);
      const code = document.createElement("pre");
      code.className = "agent-snippet-code";
      code.textContent = s.text;
      row.append(head, code);
      host.append(row);
    }
  }

  private bindStaticEvents(): void {
    document.getElementById("opt-close-btn")?.addEventListener("click", () => this.close());
    document.getElementById("opt-agent-setup")?.addEventListener("click", () => void this.runAgentSetup(false));
    document.getElementById("opt-agent-remove")?.addEventListener("click", () => void this.runAgentSetup(true));
    document.getElementById("opt-open-dsa")?.addEventListener("click", () => {
      this.close();
      this.callbacks.onOpenDSAInspector();
    });

    document.getElementById("opt-bm-current")?.addEventListener("click", async () => {
      this.bookmarks = await this.callbacks.onBookmarkCurrent();
      this.renderBookmarksSection();
    });

    document.getElementById("opt-bm-pick")?.addEventListener("click", async () => {
      try {
        this.bookmarks = await this.callbacks.onPickAndBookmark();
        this.renderBookmarksSection();
      } catch {
        // User cancelled native folder picker
      }
    });

    const saveNext = async (patch: Partial<Settings>) => {
      const next: Settings = { ...this.settings, ...patch };
      this.settings = await this.callbacks.onUpdateSettings(next);
      this.syncSettingsInputs();
    };

    (document.getElementById("opt-exit-mode") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      const val = (e.target as HTMLSelectElement).value as Settings["exitPillMode"];
      void saveNext({ exitPillMode: val });
    });

    (document.getElementById("opt-timeout") as HTMLInputElement | null)?.addEventListener("change", (e) => {
      const ms = Number((e.target as HTMLInputElement).value);
      if (Number.isFinite(ms) && ms >= 200) {
        void saveNext({ autoStackTimeoutMs: Math.round(ms) });
      }
    });

    (document.getElementById("opt-theme") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      const val = (e.target as HTMLSelectElement).value as Settings["theme"];
      void saveNext({ theme: val });
    });

    (document.getElementById("opt-backdrop") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      const val = (e.target as HTMLSelectElement).value as Settings["windowBackdrop"];
      void saveNext({ windowBackdrop: val });
    });

    (document.getElementById("opt-flash-taskbar") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      void saveNext({ flashTaskbarOnAttention: (e.target as HTMLSelectElement).value === "on" });
    });
    (document.getElementById("opt-new-pill-view") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      void saveNext({ newPillView: (e.target as HTMLSelectElement).value === "minimized" ? "minimized" : "maximize" });
    });

    const addKeyword = () => {
      const input = document.getElementById("opt-kw-input") as HTMLInputElement | null;
      const val = input?.value.trim();
      if (!val || !input) return;
      const list = [...(this.settings.instantStackKeywords ?? [])];
      if (!list.some((k) => k.toLowerCase() === val.toLowerCase())) {
        list.push(val);
        input.value = "";
        void saveNext({ instantStackKeywords: list });
      }
    };

    document.getElementById("opt-kw-add")?.addEventListener("click", addKeyword);
    document.getElementById("opt-kw-input")?.addEventListener("keydown", (e) => {
      if ((e as KeyboardEvent).key === "Enter") {
        e.preventDefault();
        addKeyword();
      }
    });
  }

  private syncSections(): void {
    this.renderBookmarksSection();
    this.syncSettingsInputs();
  }

  private renderBookmarksSection(): void {
    const listEl = document.getElementById("opt-workspaces-list");
    if (!listEl) return;

    if (this.bookmarks.length === 0) {
      listEl.innerHTML = `<div style="color: var(--text-muted); font-size: 12px; padding: 6px 2px;">No saved workspaces yet. Bookmark the current directory or pick a folder above.</div>`;
      return;
    }

    listEl.innerHTML = this.bookmarks
      .map((b, idx) => {
        const isRenaming = this.renamingPath === b.path;
        const nameCell = isRenaming
          ? `<div style="display:flex; gap:6px; align-items:center;">
               <input class="opt-input" id="bm-rename-input" value="${escapeHTML(b.name)}" style="width:180px;" />
               <button class="glass-btn glass-btn-primary" data-bm-save-rename="${idx}">Save</button>
             </div>`
          : `<div class="workspace-item-name">${escapeHTML(b.name)}</div>`;

        return `
          <div class="workspace-item">
            <div class="workspace-item-info">
              ${nameCell}
              <div class="workspace-item-path" title="${escapeHTML(b.path)}">${escapeHTML(b.path)}</div>
            </div>
            <div class="workspace-item-actions">
              <button class="glass-btn glass-btn-primary" data-bm-open="${idx}" title="Switch prompt to this workspace">Open</button>
              <button class="glass-btn" data-bm-newwin="${idx}" title="Open in New Window">↗ New Window</button>
              <button class="glass-btn" data-bm-rename="${idx}" title="Rename bookmark">Rename</button>
              <button class="glass-btn glass-btn-danger" data-bm-remove="${idx}" title="Remove bookmark">×</button>
            </div>
          </div>
        `;
      })
      .join("");

    listEl.querySelectorAll<HTMLButtonElement>("[data-bm-open]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const bm = this.bookmarks[Number(btn.dataset.bmOpen)];
        if (!bm) return;
        await this.callbacks.onSwitchWorkspace(bm.path);
        this.close();
      });
    });

    listEl.querySelectorAll<HTMLButtonElement>("[data-bm-newwin]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const bm = this.bookmarks[Number(btn.dataset.bmNewwin)];
        if (!bm) return;
        await this.callbacks.onOpenNewWindow(bm.path);
      });
    });

    listEl.querySelectorAll<HTMLButtonElement>("[data-bm-rename]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const bm = this.bookmarks[Number(btn.dataset.bmRename)];
        if (!bm) return;
        this.renamingPath = bm.path;
        this.renderBookmarksSection();
        const input = document.getElementById("bm-rename-input") as HTMLInputElement | null;
        input?.focus();
        input?.select();
      });
    });

    listEl.querySelectorAll<HTMLButtonElement>("[data-bm-save-rename]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const bm = this.bookmarks[Number(btn.dataset.bmSaveRename)];
        const input = document.getElementById("bm-rename-input") as HTMLInputElement | null;
        if (!bm || !input) return;
        this.bookmarks = await this.callbacks.onRenameWorkspace(bm.path, input.value);
        this.renamingPath = null;
        this.renderBookmarksSection();
      });
    });

    listEl.querySelectorAll<HTMLButtonElement>("[data-bm-remove]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const bm = this.bookmarks[Number(btn.dataset.bmRemove)];
        if (!bm) return;
        this.bookmarks = await this.callbacks.onRemoveWorkspace(bm.path);
        this.renderBookmarksSection();
      });
    });
  }

  private syncSettingsInputs(): void {
    const exitSel = document.getElementById("opt-exit-mode") as HTMLSelectElement | null;
    if (exitSel) exitSel.value = this.settings.exitPillMode;

    const timeoutEl = document.getElementById("opt-timeout") as HTMLInputElement | null;
    if (timeoutEl) timeoutEl.value = String(this.settings.autoStackTimeoutMs);

    const themeSel = document.getElementById("opt-theme") as HTMLSelectElement | null;
    if (themeSel) themeSel.value = this.settings.theme || "light";

    const backdropSel = document.getElementById("opt-backdrop") as HTMLSelectElement | null;
    if (backdropSel) backdropSel.value = this.settings.windowBackdrop;

    const flashSel = document.getElementById("opt-flash-taskbar") as HTMLSelectElement | null;
    if (flashSel) flashSel.value = this.settings.flashTaskbarOnAttention === false ? "off" : "on";
    const viewSel = document.getElementById("opt-new-pill-view") as HTMLSelectElement | null;
    if (viewSel) viewSel.value = this.settings.newPillView === "minimized" ? "minimized" : "maximize";

    const tagsEl = document.getElementById("opt-keywords-tags");
    if (!tagsEl) return;

    tagsEl.innerHTML = (this.settings.instantStackKeywords ?? [])
      .map(
        (kw, idx) =>
          `<span class="keyword-tag">${escapeHTML(kw)}<button data-kw-remove="${idx}" title="Remove">×</button></span>`,
      )
      .join("");

    tagsEl.querySelectorAll<HTMLButtonElement>("[data-kw-remove]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const idx = Number(btn.dataset.kwRemove);
        const list = (this.settings.instantStackKeywords ?? []).filter((_, i) => i !== idx);
        this.settings = await this.callbacks.onUpdateSettings({
          ...this.settings,
          instantStackKeywords: list,
        });
        this.syncSettingsInputs();
      });
    });
  }
}

function escapeHTML(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

const AGENT_SNIPPETS: { title: string; hint: string; text: string }[] = [
  {
    title: "Claude Code: add the InTerm MCP server",
    hint: "Once, for every repo (user scope). Claude then gets the pill tools natively.",
    text: "claude mcp add --scope user interm -- intermctl mcp",
  },
  {
    title: "Antigravity CLI: add the InTerm MCP server",
    hint: "Once, for every repo.",
    text: "agy mcp add interm intermctl mcp",
  },
  {
    title: "Instructions for AGENTS.md / CLAUDE.md",
    hint: "Paste into a repo's agent instructions so the agent prefers pills.",
    text: [
      "## Long-running processes (InTerm)",
      "When the INTERM environment variable is set, you are running inside InTerm and have the `interm` MCP tools.",
      "- Anything that keeps running (dev servers, watchers, `ping -t`, long builds or test runs): use the InTerm tools, never background shells, so the user can see it.",
      "- Quick commands that finish (git status, ls, short builds): use your normal shell.",
      "- First `search_pills` with one keyword; if it is already running (even started by the user), use that pill.",
      "- Otherwise `run_in_pill` with `wait_until: \"port\"` (servers) to start it and wait in one call.",
      "- You may only type into, kill or restart pills you started. If InTerm denies an action, ask the user; never work around it with Stop-Process, taskkill or by killing the port.",
    ].join("\n"),
  },
  {
    title: "Claude Code: blink the pill at permission prompts",
    hint: "Add to ~/.claude/settings.json. Outside InTerm the hook does nothing.",
    text: JSON.stringify(
      {
        hooks: {
          Notification: [
            {
              matcher: "permission_prompt|idle_prompt",
              hooks: [{ type: "command", command: "intermctl attention --hook" }],
            },
          ],
        },
      },
      null,
      2,
    ),
  },
];
