import { Call, Clipboard, Events, Window } from "@wailsio/runtime";

const SVC = "interm/internal/manager.Manager";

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
    await Clipboard.SetText(text);
    return;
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
    const t = await Clipboard.Text();
    if (typeof t === "string") return t;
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
  getInitState: (): Promise<InitState> => Call.ByName(`${SVC}.GetInitState`),
  executeCommand: (command: string, forceStack = false): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.ExecuteCommand`, command, forceStack),
  executeCommandBypassCollision: (command: string, forceStack = false): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.ExecuteCommandBypassCollision`, command, forceStack),
  searchCommands: (query: string, limit = 5): Promise<SearchResult> =>
    Call.ByName(`${SVC}.SearchCommands`, query, limit),
  completePath: (input: string, limit = 6): Promise<PathCompletionResult> =>
    Call.ByName(`${SVC}.CompletePath`, input, limit),
  getLastOutput: (targetId: string, maxLines = 15): Promise<string> =>
    Call.ByName(`${SVC}.GetLastOutput`, targetId, maxLines),
  getHighestPriorityProcessID: (): Promise<string> =>
    Call.ByName(`${SVC}.GetHighestPriorityProcessID`),
  getDSAStats: (): Promise<AllDSAStats> => Call.ByName(`${SVC}.GetDSAStats`),
  sendInput: (targetId: string, data: string): Promise<void> =>
    Call.ByName(`${SVC}.SendInput`, targetId, data),
  resize: (targetId: string, cols: number, rows: number): Promise<void> =>
    Call.ByName(`${SVC}.Resize`, targetId, cols, rows),
  changeDirectory: (target: string): Promise<void> =>
    Call.ByName(`${SVC}.ChangeDirectory`, target),
  restartProcess: (processId: string): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.RestartProcess`, processId),
  killOrDismissProcess: (processId: string): Promise<boolean> =>
    Call.ByName(`${SVC}.KillOrDismissProcess`, processId),
  dismissProcess: (processId: string): Promise<boolean> =>
    Call.ByName(`${SVC}.DismissProcess`, processId),
  reorderProcess: (sourceId: string, targetId: string, after: boolean): Promise<string[]> =>
    Call.ByName(`${SVC}.ReorderProcess`, sourceId, targetId, after),
  killAllAndExit: (): Promise<void> => Call.ByName(`${SVC}.KillAllAndExit`),
  getSettings: (): Promise<Settings> => Call.ByName(`${SVC}.GetSettings`),
  appVersion: (): Promise<string> => Call.ByName(`${SVC}.AppVersion`),
  agentSetupStatus: (): Promise<AgentSetupStatus> => Call.ByName(`${SVC}.AgentSetupStatus`),
  setUpAgents: (): Promise<AgentSetupStatus> => Call.ByName(`${SVC}.SetUpAgents`),
  removeAgentSetup: (): Promise<AgentSetupStatus> => Call.ByName(`${SVC}.RemoveAgentSetup`),
  updateSettings: (next: Settings): Promise<Settings> =>
    Call.ByName(`${SVC}.UpdateSettings`, next),

  // Milestone 5: Workspace intelligence, VS Code tasks, quick-actions & bookmarks
  getWorkspaceState: (): Promise<WorkspaceState> => Call.ByName(`${SVC}.GetWorkspaceState`),
  runVSCodeTask: (label: string, forceStack = false): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.RunVSCodeTask`, label, forceStack),
  openInVSCode: (): Promise<void> => Call.ByName(`${SVC}.OpenInVSCode`),
  openInExplorer: (): Promise<void> => Call.ByName(`${SVC}.OpenInExplorer`),
  bookmarkCurrentWorkspace: (customName = ""): Promise<WorkspaceBookmark[]> =>
    Call.ByName(`${SVC}.BookmarkCurrentWorkspace`, customName),
  pickAndBookmarkWorkspace: (): Promise<WorkspaceBookmark[]> =>
    Call.ByName(`${SVC}.PickAndBookmarkWorkspace`),
  renameWorkspace: (path: string, newName: string): Promise<WorkspaceBookmark[]> =>
    Call.ByName(`${SVC}.RenameWorkspace`, path, newName),
  removeWorkspace: (path: string): Promise<WorkspaceBookmark[]> =>
    Call.ByName(`${SVC}.RemoveWorkspace`, path),
  switchWorkspace: (path: string): Promise<void> =>
    Call.ByName(`${SVC}.SwitchWorkspace`, path),
  openWorkspaceInNewWindow: (path: string): Promise<void> =>
    Call.ByName(`${SVC}.OpenWorkspaceInNewWindow`, path),

  // Window controls for the frameless window
  minimize: () => Window.Minimise(),
  toggleMaximize: () => Window.ToggleMaximise(),
  isMaximized: (): Promise<boolean> => Window.IsMaximised(),
  closeWindow: () => Window.Close(),

  // Event subscription helper
  on: <T>(eventName: string, handler: (payload: T) => void): (() => void) =>
    Events.On(eventName, (ev) => handler(unwrapEvent<T>(ev))),
};
