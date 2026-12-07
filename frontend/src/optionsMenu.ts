import { icon } from "./icons";
import { playAttentionBell, isAttentionTone, TONES, DEFAULT_TONE } from "./sound";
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

  /** Options footer: "InTerm v1.1.0" (BL-009). */
  public setVersion(version: string | undefined): void {
    const el = document.getElementById("opt-version");
    if (el) el.textContent = version && version !== "dev" ? `InTerm ${version}` : "InTerm · development build";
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
      <div class="modal-card modal-entering opt-card" role="dialog" aria-label="Options">
        <div class="modal-header">
          <span class="modal-title">Options <span id="opt-app-version" class="opt-app-version"></span></span>
          <button id="opt-close-btn" class="icon-btn modal-close" title="Close (Esc)" aria-label="Close">${icon("x")}</button>
        </div>
        <div class="modal-body">
          <!-- FR-16: Saved Workspaces -->
          <section class="opt-section">
            <div class="opt-section-head">
              <h3 class="opt-section-title">Saved workspaces</h3>
              <div class="opt-section-actions">
                <button id="opt-bm-current" class="glass-btn" title="${escapeHTML(this.currentCwd)}">${icon("plus", 14)}<span>Bookmark current</span></button>
                <button id="opt-bm-pick" class="glass-btn">${icon("folder", 14)}<span>Add folder…</span></button>
              </div>
            </div>
            <div id="opt-workspaces-list" class="opt-group"></div>
          </section>

          <!-- FR-17: Essential Settings -->
          <section class="opt-section">
            <h3 class="opt-section-title">Terminal</h3>
            <div class="opt-group">
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Finished pills</div>
                  <div class="opt-row-desc">What happens to a pill whose command exits cleanly</div>
                </div>
                <select id="opt-exit-mode" class="opt-select">
                  <option value="persistent">Keep</option>
                  <option value="auto-dismiss-clean">Dismiss after 3 s</option>
                </select>
              </div>
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Auto-stack delay</div>
                  <div class="opt-row-desc">Milliseconds before a long-running command moves to the Process Stack</div>
                </div>
                <input id="opt-timeout" class="opt-input opt-input-num" type="number" min="200" max="60000" step="100" />
              </div>
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">New pills</div>
                  <div class="opt-row-desc">Open new pills in the main pane, or keep them in the bar</div>
                </div>
                <select id="opt-new-pill-view" class="opt-select">
                  <option value="maximize">Maximize</option>
                  <option value="minimized">Stay in the bar</option>
                </select>
              </div>
              <div class="opt-row opt-row-stack">
                <div class="opt-row-main">
                  <div class="opt-row-text">
                    <div class="opt-row-label">Instant-stack commands</div>
                    <div class="opt-row-desc">Commands starting with these go straight to the Process Stack</div>
                  </div>
                  <div class="opt-inline">
                    <input id="opt-kw-input" class="opt-input" placeholder="e.g. cargo watch" />
                    <button id="opt-kw-add" class="glass-btn">Add</button>
                  </div>
                </div>
                <div id="opt-keywords-tags" class="keyword-tags"></div>
              </div>
            </div>
          </section>

          <section class="opt-section">
            <h3 class="opt-section-title">Window</h3>
            <div class="opt-group">
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Theme</div>
                  <div class="opt-row-desc">Light or dark colors for the whole window</div>
                </div>
                <select id="opt-theme" class="opt-select">
                  <option value="light">Light</option>
                  <option value="dark">Dark</option>
                </select>
              </div>
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Backdrop</div>
                  <div class="opt-row-desc">The Windows material behind the window</div>
                </div>
                <select id="opt-backdrop" class="opt-select">
                  <option value="acrylic">Acrylic</option>
                  <option value="mica">Mica</option>
                  <option value="solid">Solid</option>
                </select>
              </div>
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Flash the taskbar</div>
                  <div class="opt-row-desc">When a pill is waiting for you and InTerm is in the background</div>
                </div>
                <select id="opt-flash-taskbar" class="opt-select">
                  <option value="on">On</option>
                  <option value="off">Off</option>
                </select>
              </div>
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">Sound when a pill needs you</div>
                  <div class="opt-row-desc">A short tone when a pill starts blinking, so an agent never sits idle while you look away. Picking one plays it.</div>
                </div>
                <select id="opt-attention-sound" class="opt-select">
                  ${TONES.map((t) => `<option value="${t.id}">${t.label}</option>`).join("")}
                  <option value="off">Off</option>
                </select>
              </div>
            </div>
          </section>

          <section class="opt-section">
            <h3 class="opt-section-title">AI agents</h3>
            <p class="opt-section-desc">Claude Code and Antigravity run dev servers as pills you can see, and their pills blink when they need you. Set up adds InTerm's MCP server and the <code>interm</code> skill (when to use pills) to each installed agent, and a notification hook to Claude Code, after backing up its settings. InTerm never edits your repos.</p>
            <div class="opt-group">
              <div class="opt-row">
                <div id="opt-agent-status" class="agent-status">Checking…</div>
                <div class="opt-inline">
                  <button id="opt-agent-remove" class="glass-btn glass-btn-danger hidden">Remove</button>
                  <button id="opt-agent-setup" class="glass-btn glass-btn-primary" disabled>Set up</button>
                </div>
              </div>
              <details class="agent-manual">
                <summary>${icon("chevron-right", 14)}<span>Manual setup and agent instructions</span></summary>
                <div id="opt-agent-snippets" class="agent-snippets"></div>
              </details>
            </div>
          </section>

          <section class="opt-section">
            <h3 class="opt-section-title">Diagnostics</h3>
            <div class="opt-group">
              <div class="opt-row">
                <div class="opt-row-text">
                  <div class="opt-row-label">DSA Inspector</div>
                  <div class="opt-row-desc">Live operation counters for the six /internal/dsa/ structures</div>
                </div>
                <button id="opt-open-dsa" class="glass-btn">${icon("activity", 14)}<span>Open</span></button>
              </div>
            </div>
          </section>

          <section class="opt-section">
            <h3 class="opt-section-title">Keyboard shortcuts</h3>
            <div class="opt-group opt-shortcuts">
              ${SHORTCUTS.map(([keys, what]) => `<div class="opt-shortcut"><span class="opt-keys">${keys.map((k) => `<kbd>${k}</kbd>`).join("")}</span><span>${what}</span></div>`).join("")}
            </div>
          </section>
          <div class="opt-footer" id="opt-version">InTerm</div>
        </div>
      </div>
    `;

    const card = this.container.querySelector(".modal-card");
    card?.addEventListener("animationend", () => card.classList.remove("modal-entering"), { once: true });

    this.renderAgentSnippets();
    void this.refreshAgentStatus();
    void api.appVersion().then((v) => {
      const el = document.getElementById("opt-app-version");
      if (el) el.textContent = `InTerm ${v}`;
    }).catch(() => undefined);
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
    const chip = (name: string, a: AgentSetupStatus["claude"], withHook: boolean): string => {
      if (!a.installed) return `<span class="agent-chip off"><span class="agent-dot"></span>${name}: not installed</span>`;
      const ok = a.mcp && a.skill && (!withHook || a.hook);
      const parts = [a.mcp ? "MCP" : "no MCP"];
      if (withHook) parts.push(a.hook ? "hook" : "no hook");
      parts.push(a.skill ? "skill" : "no skill");
      const err = a.error ? ` (${escapeHTML(a.error)})` : "";
      return `<span class="agent-chip ${ok ? "ok" : "todo"}"><span class="agent-dot"></span>${name}: ${parts.join(", ")}${err}</span>`;
    };
    label.innerHTML = chip("Claude Code", st.claude, true) + chip("Antigravity", st.antigravity, false);
    const any = st.claude.installed || st.antigravity.installed;
    const done = agentSetupDone(st);
    setup.disabled = !any || done;
    setup.textContent = done && any ? "Connected" : "Set up";
    const connected = st.claude.mcp || st.claude.hook || st.claude.skill || st.antigravity.mcp || st.antigravity.skill;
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
    (document.getElementById("opt-attention-sound") as HTMLSelectElement | null)?.addEventListener("change", (e) => {
      const val = (e.target as HTMLSelectElement).value;
      if (isAttentionTone(val)) {
        playAttentionBell(val, true); // preview the tone
        void saveNext({ attentionSound: true, attentionTone: val });
      } else {
        void saveNext({ attentionSound: false });
      }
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
      listEl.innerHTML = `<div class="opt-empty">No saved workspaces yet. Bookmark the current folder or add one.</div>`;
      return;
    }

    listEl.innerHTML = this.bookmarks
      .map((b, idx) => {
        const isRenaming = this.renamingPath === b.path;
        const nameCell = isRenaming
          ? `<div class="opt-inline">
               <input class="opt-input" id="bm-rename-input" value="${escapeHTML(b.name)}" />
               <button class="glass-btn glass-btn-primary" data-bm-save-rename="${idx}">Save</button>
             </div>`
          : `<div class="opt-row-label">${escapeHTML(b.name)}</div>`;

        return `
          <div class="opt-row workspace-item">
            <div class="opt-row-text">
              ${nameCell}
              <div class="opt-row-desc opt-path" title="${escapeHTML(b.path)}">${escapeHTML(b.path)}</div>
            </div>
            <div class="opt-inline">
              <span class="row-actions">
                <button class="icon-btn icon-btn-sm" data-bm-newwin="${idx}" title="Open in a new window" aria-label="Open in a new window">${icon("external-link", 14)}</button>
                <button class="icon-btn icon-btn-sm" data-bm-rename="${idx}" title="Rename" aria-label="Rename">${icon("pencil", 14)}</button>
                <button class="icon-btn icon-btn-sm danger" data-bm-remove="${idx}" title="Remove" aria-label="Remove">${icon("trash", 14)}</button>
              </span>
              <button class="glass-btn" data-bm-open="${idx}" title="Switch the prompt to this workspace">Open</button>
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
    const soundSel = document.getElementById("opt-attention-sound") as HTMLSelectElement | null;
    if (soundSel) {
      const tone = this.settings.attentionTone;
      soundSel.value = this.settings.attentionSound === false ? "off" : isAttentionTone(tone) ? tone : DEFAULT_TONE;
    }
    const viewSel = document.getElementById("opt-new-pill-view") as HTMLSelectElement | null;
    if (viewSel) viewSel.value = this.settings.newPillView === "minimized" ? "minimized" : "maximize";

    const tagsEl = document.getElementById("opt-keywords-tags");
    if (!tagsEl) return;

    tagsEl.innerHTML = (this.settings.instantStackKeywords ?? [])
      .map(
        (kw, idx) =>
          `<span class="keyword-tag">${escapeHTML(kw)}<button data-kw-remove="${idx}" title="Remove" aria-label="Remove ${escapeHTML(kw)}">${icon("x", 12)}</button></span>`,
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

const SHORTCUTS: [string[], string][] = [
  [["Ctrl", "Enter"], "Run in a new pill"],
  [["Ctrl", "1–9"], "Show pill"],
  [["Ctrl", "Tab"], "Next pill"],
  [["Shift", "Esc"], "Hide pill"],
  [["Ctrl", "W"], "Close pill"],
  [["Ctrl", "Shift", "R"], "Restart pill"],
  [["Ctrl", "Shift", "D"], "Pill that needs you"],
  [["Ctrl", ","], "Options"],
  [["Ctrl", "Shift", "I"], "DSA Inspector"],
];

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
