import { invoke } from "@tauri-apps/api/core";
import { listen } from "@tauri-apps/api/event";
import { getCurrentWindow } from "@tauri-apps/api/window";

// v2.0 (M7): the same frontend runs on the Wails v1.1 backend and the Tauri 2 shell. Every call goes
// through call()/api.on so the rest of the UI never knows which runtime it is on.
export const isTauri = "__TAURI_INTERNALS__" in window;

const SVC = "interm/internal/manager.Manager";

type WailsRuntime = typeof import("@wailsio/runtime");
// Loaded only under Wails: importing it also installs the Wails drag and window handlers.
const wails: Promise<WailsRuntime> | null = isTauri ? null : import("@wailsio/runtime");

function snake(method: string): string {
  // GetDSAStats -> get_dsa_stats, GetHighestPriorityProcessID -> get_highest_priority_process_id
  return method
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/([A-Z]+)([A-Z][a-z])/g, "$1_$2")
    .toLowerCase();
}

/**
 * Calls a backend method by its Go name. Wails passes arguments by position, so `args` must list
 * them in the Go parameter order; Tauri passes them by name (camelCase keys map to snake_case).
 */
export async function call<T>(method: string, args: Record<string, unknown> = {}): Promise<T> {
  if (isTauri) return invoke<T>(snake(method), args);
  const rt = await wails!;
  return rt.Call.ByName(`${SVC}.${method}`, ...Object.values(args)) as Promise<T>;
}

function subscribe<T>(eventName: string, handler: (payload: T) => void): () => void {
  let off: (() => void) | null = null;
  let cancelled = false;
  const ready: Promise<() => void> = isTauri
    ? listen<T>(eventName, (ev) => handler(ev.payload))
    : wails!.then((rt) => rt.Events.On(eventName, (ev) => handler(unwrapEvent<T>(ev))));
  void ready.then((fn) => {
    if (cancelled) fn();
    else off = fn;
  });
  return () => {
    cancelled = true;
    off?.();
  };
}

// Tauri has no CSS drag regions on every platform: start a native drag from any element marked
// draggable in shell.css, and maximize on double-click. It reads the --wails-draggable custom property,
// not app-region: WebKit (macOS, Linux) drops app-region, but every engine keeps custom properties.
if (isTauri) {
  const draggable = (el: Element | null): boolean => {
    for (let e = el; e; e = e.parentElement) {
      const r = getComputedStyle(e).getPropertyValue("--wails-draggable").trim();
      if (r === "no-drag") return false;
      if (r === "drag") return true;
    }
    return false;
  };
  document.addEventListener("mousedown", (ev) => {
    if (ev.button !== 0 || !draggable(ev.target as Element)) return;
    ev.preventDefault();
    const win = getCurrentWindow();
    void (ev.detail === 2 ? win.toggleMaximize() : win.startDragging());
  });
}

export interface ShellResolution {
  path: string;
  kind: string;
  isFallback: boolean;
}

export interface ProcessInfo {
  id: string;
  pid: number;
  command: string;
  label: string;
  cwd: string;
  workspaceTag: string;
  status: "RUNNING" | "EXITED" | "CRASHED";
  exitCode: number;
  port?: number;
  startedAt: string;
  endedAt?: string;
  ownerId?: string; // FR-22: the pill whose agent started this one ("" / absent = the user)
}

export interface ProcessStatePayload {
  process: ProcessInfo;
  urgency: "RUNNING" | "ERROR" | "AWAITING_DECISION" | "CONFLICT" | string;
  urgencyReason?: string;
  initialReplay?: string;
  autoDismissSec?: number;
  promotedFromMain?: boolean;
  openView?: "maximize"; // FR-21: open this new pill in the main pane
}

export interface Settings {
  exitPillMode: "persistent" | "auto-dismiss-clean";
  autoStackTimeoutMs: number;
  instantStackKeywords: string[];
  windowBackdrop: "acrylic" | "mica" | "solid";
  theme: "light" | "dark";
  flashTaskbarOnAttention: boolean;
  attentionSound: boolean; // FR-6 / DEV-012
  attentionTone: string; // DEV-012 / FS7: a tone ID from sound.ts
  newPillView: "maximize" | "minimized"; // FR-21
  agentSetupPrompted: boolean; // DEV-011
}

// DEV-011 (S13): agent connection status from internal/agentsetup.
export interface AgentStatus {
  installed: boolean;
  mcp: boolean;
  hook: boolean;
  skill: boolean; // the current "interm" skill is installed (S14)
  error?: string;
}

export interface AgentSetupStatus {
  claude: AgentStatus;
  antigravity: AgentStatus;
}

export function agentSetupDone(st: AgentSetupStatus): boolean {
  const c = !st.claude.installed || (st.claude.mcp && st.claude.hook && st.claude.skill);
  const a = !st.antigravity.installed || (st.antigravity.mcp && st.antigravity.skill);
  return c && a;
}

export interface WorkspaceInfo {
  cwd: string;
  root: string;
  name: string;
  hasWorkspace: boolean;
  hasVSCode: boolean;
  hasTasksJson: boolean;
  tasksJsonPath?: string;
  isGitRepo: boolean;
  gitRoot?: string;
  markers: string[];
}

export interface GitStatus {
  isRepo: boolean;
  branch: string;
  staged: number;
  modified: number;
  untracked: number;
  ahead: number;
  behind: number;
}

export interface TaskNode {
  label: string;
  command: string;
  args?: string[];
  dependsOn?: string[];
  dependsOrder?: string;
  isBackground: boolean;
  isDefault: boolean;
  cwd?: string;
}

export interface WorkspaceBookmark {
  name: string;
  path: string;
  last_opened: string;
}

export interface WorkspaceState {
  info: WorkspaceInfo;
  git: GitStatus;
  tasks: TaskNode[];
  defaultTaskLabel?: string;
  taskError?: string;
  bookmarks: WorkspaceBookmark[];
}

export interface CollisionMatch {
  kind: "COMMAND" | "PORT";
  existingProcessId: string;
  key?: string;
  port?: number;
}

export interface CollisionDetectedPayload {
  command: string;
  forceStack: boolean;
  match: CollisionMatch;
  existingLabel: string;
}

export interface ExecuteResult {
  started: boolean;
  stacked: boolean;
  processId?: string;
  collision?: CollisionMatch;
  error?: string;
}

export interface CommandSuggestion {
  command: string;
  source: "history" | "task";
  frequency: number;
  score: number;
  isPrefix: boolean;
  matchedIndices: number[];
}

export interface SearchResult {
  mode: "none" | "prefix" | "fuzzy";
  ghostText: string;
  suggestions: CommandSuggestion[];
  steps: number;
}

export interface PathSuggestion {
  fullCommand: string;
  displayName: string;
  isDir: boolean;
  isPrefix: boolean;
}

export interface PathCompletionResult {
  active: boolean;
  ghostText: string;
  suggestions: PathSuggestion[];
}

export interface AllDSAStats {
  processStack: {
    activeCount: number;
    runningCount: number;
    traversalOrder: string[];
    totalInserts: number;
    totalDeletes: number;
    totalLookups: number;
    totalPromotions: number;
    agentOwnedCount: number;
  };
  control: {
    listening: boolean;
    connections: number;
    calls: number;
    denied: number;
  };
  attentionQueue: {
    size: number;
    topItems: Array<{
      processId: string;
      label: string;
      priority: number;
      state: string;
      reason?: string;
    }>;
    totalPushes: number;
    totalPops: number;
    totalUpdates: number;
    totalHeapifies: number;
  };
  commandTrie: {
    nodeCount: number;
    entryCount: number;
    lastQueryMode: string;
    lastLookupSteps: number;
    totalQueries: number;
    totalPrefixHits: number;
    totalFuzzyHits: number;
  };
  ringBuffers: Record<
    string,
    {
      capacity: number;
      length: number;
      fillPercent: number;
      totalAppended: number;
      totalEvicted: number;
      totalReads: number;
    }
  >;
  totalRingBufferEvicted: number;
  collisionGuard: {
    activeKeys: number;
    activePorts: number;
    trackedKeys: string[];
    trackedPorts: number[];
    totalChecks: number;
    preventedCollisions: number;
    bypassedCollisions: number;
  };
  taskDag: {
    taskCount: number;
    edgeCount: number;
    lastSortOrder: string[];
    cycleStatus: string;
    cyclePath?: string[];
    totalCycleChecks: number;
  };
}

export interface InitState {
  version?: string; // "v1.1.0", or "dev" (BL-009)
  cwd: string;
  shell: ShellResolution;
  processes: ProcessStatePayload[];
  history: string[];
  settings: Settings;
  workspace: WorkspaceState;
}

export interface OutputPayload {
  targetId: string;
  sourceId?: string;
  data: string;
}

export interface CommandDonePayload {
  command: string;
  exitCode: number;
  durationMs: number;
}

export interface ConfirmExitPayload {
  runningCount: number;
  processes?: ProcessInfo[];
}

export function unwrapEvent<T>(ev: { data?: unknown }): T {
  const raw = ev?.data;
  if (Array.isArray(raw) && raw.length === 1) {
    return raw[0] as T;
  }
  return raw as T;
}

export async function copyToClipboard(text: string): Promise<void> {
  if (!text) return;
  try {
    if (wails) {
      await (await wails).Clipboard.SetText(text);
      return;
    }
  } catch {
    // Fall back to Web Clipboard API
  }
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    // Ignore clipboard permission errors
  }
}

export async function readFromClipboard(): Promise<string> {
  try {
    if (wails) {
      const t = await (await wails).Clipboard.Text();
      if (typeof t === "string") return t;
    }
  } catch {
    // Fall back to Web Clipboard API
  }
  try {
    return await navigator.clipboard.readText();
  } catch {
    return "";
  }
}

export const api = {
  getInitState: (): Promise<InitState> => call("GetInitState"),
  executeCommand: (command: string, forceStack = false): Promise<ExecuteResult> =>
    call("ExecuteCommand", { command, forceStack }),
  executeCommandBypassCollision: (command: string, forceStack = false): Promise<ExecuteResult> =>
    call("ExecuteCommandBypassCollision", { command, forceStack }),
  searchCommands: (query: string, limit = 5): Promise<SearchResult> =>
    call("SearchCommands", { query, limit }),
  completePath: (input: string, limit = 6): Promise<PathCompletionResult> =>
    call("CompletePath", { input, limit }),
  getLastOutput: (targetId: string, maxLines = 15): Promise<string> =>
    call("GetLastOutput", { targetId, maxLines }),
  getHighestPriorityProcessID: (): Promise<string> =>
    call("GetHighestPriorityProcessID"),
  getDSAStats: (): Promise<AllDSAStats> => call("GetDSAStats"),
  sendInput: (targetId: string, data: string): Promise<void> =>
    call("SendInput", { targetId, data }),
  resize: (targetId: string, cols: number, rows: number): Promise<void> =>
    call("Resize", { targetId, cols, rows }),
  changeDirectory: (target: string): Promise<void> =>
    call("ChangeDirectory", { target }),
  restartProcess: (processId: string): Promise<ExecuteResult> =>
    call("RestartProcess", { processId }),
  killOrDismissProcess: (processId: string): Promise<boolean> =>
    call("KillOrDismissProcess", { processId }),
  dismissProcess: (processId: string): Promise<boolean> =>
    call("DismissProcess", { processId }),
  reorderProcess: (sourceId: string, targetId: string, after: boolean): Promise<string[]> =>
    call("ReorderProcess", { sourceId, targetId, after }),
  killAllAndExit: (): Promise<void> => call("KillAllAndExit"),
  getSettings: (): Promise<Settings> => call("GetSettings"),
  appVersion: (): Promise<string> => call("AppVersion"),
  agentSetupStatus: (): Promise<AgentSetupStatus> => call("AgentSetupStatus"),
  setUpAgents: (): Promise<AgentSetupStatus> => call("SetUpAgents"),
  removeAgentSetup: (): Promise<AgentSetupStatus> => call("RemoveAgentSetup"),
  updateSettings: (next: Settings): Promise<Settings> =>
    call("UpdateSettings", { next }),

  // Milestone 5: Workspace intelligence, VS Code tasks, quick-actions & bookmarks
  getWorkspaceState: (): Promise<WorkspaceState> => call("GetWorkspaceState"),
  runVSCodeTask: (label: string, forceStack = false): Promise<ExecuteResult> =>
    call("RunVSCodeTask", { label, forceStack }),
  openInVSCode: (): Promise<void> => call("OpenInVSCode"),
  openInExplorer: (): Promise<void> => call("OpenInExplorer"),
  bookmarkCurrentWorkspace: (customName = ""): Promise<WorkspaceBookmark[]> =>
    call("BookmarkCurrentWorkspace", { customName }),
  pickAndBookmarkWorkspace: (): Promise<WorkspaceBookmark[]> =>
    call("PickAndBookmarkWorkspace"),
  renameWorkspace: (path: string, newName: string): Promise<WorkspaceBookmark[]> =>
    call("RenameWorkspace", { path, newName }),
  removeWorkspace: (path: string): Promise<WorkspaceBookmark[]> =>
    call("RemoveWorkspace", { path }),
  switchWorkspace: (path: string): Promise<void> =>
    call("SwitchWorkspace", { path }),
  openWorkspaceInNewWindow: (path: string): Promise<void> =>
    call("OpenWorkspaceInNewWindow", { path }),

  // Window controls for the frameless window
  minimize: async () =>
    isTauri ? getCurrentWindow().minimize() : (await wails!).Window.Minimise(),
  toggleMaximize: async () =>
    isTauri ? getCurrentWindow().toggleMaximize() : (await wails!).Window.ToggleMaximise(),
  isMaximized: async (): Promise<boolean> =>
    isTauri ? getCurrentWindow().isMaximized() : (await wails!).Window.IsMaximised(),
  closeWindow: async () =>
    isTauri ? getCurrentWindow().close() : (await wails!).Window.Close(),

  // Event subscription helper
  on: <T>(eventName: string, handler: (payload: T) => void): (() => void) =>
    subscribe(eventName, handler),
};
