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

export interface InitState {
  cwd: string;
  shell: ShellResolution;
  processes: ProcessInfo[];
  history: string[];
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

export function unwrapEvent<T>(ev: { data?: unknown }): T {
  const raw = ev?.data;
  if (Array.isArray(raw) && raw.length === 1) {
    return raw[0] as T;
  }
  return raw as T;
}

export const api = {
  getInitState: (): Promise<InitState> => Call.ByName(`${SVC}.GetInitState`),
  executeCommand: (command: string, forceStack = false): Promise<void> =>
    Call.ByName(`${SVC}.ExecuteCommand`, command, forceStack),
  sendInput: (targetId: string, data: string): Promise<void> =>
    Call.ByName(`${SVC}.SendInput`, targetId, data),
  resize: (targetId: string, cols: number, rows: number): Promise<void> =>
    Call.ByName(`${SVC}.Resize`, targetId, cols, rows),
  changeDirectory: (target: string): Promise<void> =>
    Call.ByName(`${SVC}.ChangeDirectory`, target),

  // Window controls for frameless chrome
  minimize: () => Window.Minimise(),
  toggleMaximize: () => Window.ToggleMaximise(),
  closeWindow: () => Window.Close(),

  // Event subscription helper
  on: <T>(eventName: string, handler: (payload: T) => void): (() => void) =>
    Events.On(eventName, (ev) => handler(unwrapEvent<T>(ev))),
};
