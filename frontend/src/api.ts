import { Call, Events, Window } from "@wailsio/runtime";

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
}

export interface ProcessStatePayload {
  process: ProcessInfo;
  urgency: "RUNNING" | "ERROR" | "AWAITING_DECISION" | "CONFLICT" | string;
  urgencyReason?: string;
  initialReplay?: string;
  autoDismissSec?: number;
}

export interface Settings {
  exitPillMode: "persistent" | "auto-dismiss-clean";
  autoStackTimeoutMs: number;
  instantStackKeywords: string[];
  windowBackdrop: "acrylic" | "mica" | "solid";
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

export interface AllDSAStats {
  processStack: {
    activeCount: number;
    runningCount: number;
    traversalOrder: string[];
    totalInserts: number;
    totalDeletes: number;
    totalLookups: number;
    totalPromotions: number;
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
  cwd: string;
  shell: ShellResolution;
  processes: ProcessStatePayload[];
  history: string[];
  settings: Settings;
}

export interface OutputPayload {
  targetId: string;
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

export const api = {
  getInitState: (): Promise<InitState> => Call.ByName(`${SVC}.GetInitState`),
  executeCommand: (command: string, forceStack = false): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.ExecuteCommand`, command, forceStack),
  executeCommandBypassCollision: (command: string, forceStack = false): Promise<ExecuteResult> =>
    Call.ByName(`${SVC}.ExecuteCommandBypassCollision`, command, forceStack),
  searchCommands: (query: string, limit = 5): Promise<SearchResult> =>
    Call.ByName(`${SVC}.SearchCommands`, query, limit),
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
  killAllAndExit: (): Promise<void> => Call.ByName(`${SVC}.KillAllAndExit`),
  getSettings: (): Promise<Settings> => Call.ByName(`${SVC}.GetSettings`),
  updateSettings: (next: Settings): Promise<Settings> =>
    Call.ByName(`${SVC}.UpdateSettings`, next),

  // Window controls for frameless chrome
  minimize: () => Window.Minimise(),
  toggleMaximize: () => Window.ToggleMaximise(),
  closeWindow: () => Window.Close(),

  // Event subscription helper
  on: <T>(eventName: string, handler: (payload: T) => void): (() => void) =>
    Events.On(eventName, (ev) => handler(unwrapEvent<T>(ev))),
};
