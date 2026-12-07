// UI preview harness (S14 audit tooling; never shipped). Replaces "@wailsio/runtime" through the alias in
// vite.preview.config.ts, so the real frontend renders against fixture data without the Go backend.
// The URL picks what to show:  ?surface=<name>&theme=light|dark   (see SURFACES at the bottom).

type Handler = (ev: { data?: unknown }) => void;
const handlers = new Map<string, Handler[]>();

function emit(name: string, data: unknown): void {
  for (const h of handlers.get(name) ?? []) h({ data });
}

const params = new URLSearchParams(location.search);
const theme = params.get("theme") === "dark" ? "dark" : "light";
const surface = params.get("surface") ?? "main";

// Screenshots (?shot=1): headless Edge only produces frames while something animates on the main thread.
// The restyled UI is idle when nothing changes, so requestAnimationFrame would never fire; drive it by timer.
if (params.get("shot") === "1") {
  window.requestAnimationFrame = (cb: FrameRequestCallback): number => window.setTimeout(() => cb(performance.now()), 16);
  window.cancelAnimationFrame = (id: number): void => window.clearTimeout(id);
}

// Stand-in for the desktop that Acrylic would blur behind the window (headless Edge has no backdrop).
document.documentElement.style.background =
  theme === "dark"
    ? "linear-gradient(135deg, #1d2633 0%, #2a2238 55%, #13282a 100%)"
    : "linear-gradient(135deg, #dde5ef 0%, #ece3f1 55%, #dcece9 100%)";

const now = Date.now();
const ago = (s: number) => new Date(now - s * 1000).toISOString();
const cwd = "C:\\src\\acme-shop";

const settings = {
  exitPillMode: "persistent",
  autoStackTimeoutMs: 1500,
  instantStackKeywords: ["claude", "npm run dev", "dotnet watch", "vite"],
  windowBackdrop: "acrylic",
  theme,
  flashTaskbarOnAttention: true,
  attentionSound: true,
  attentionTone: "pure-tap",
  newPillView: "maximize",
  agentSetupPrompted: surface !== "agent-toast",
};

const pill = (id: string, label: string, command: string, extra: Record<string, unknown> = {}) => ({
  id,
  pid: 0,
  command,
  label,
  cwd,
  workspaceTag: "acme-shop",
  status: "RUNNING",
  exitCode: 0,
  startedAt: ago(600),
  ownerId: "",
  ...extra,
});

const processes = [
  { process: pill("proc-1", "npm run dev", "npm run dev", { port: 5173 }), urgency: "RUNNING" },
  { process: pill("proc-2", "dotnet watch", "dotnet watch run", { port: 5080 }), urgency: "RUNNING" },
  surface === "idle"
    ? { process: pill("proc-3", "claude", "claude"), urgency: "RUNNING" }
    : { process: pill("proc-3", "claude", "claude"), urgency: "AWAITING_DECISION", urgencyReason: "Claude Code needs your permission to use Bash" },
  { process: pill("proc-4", "go test ./...", "go test ./...", { status: "CRASHED", exitCode: 1, endedAt: ago(30) }), urgency: "ERROR", urgencyReason: "exited with code 1" },
  { process: pill("proc-5", "ping -t 127.0.0.1", "ping -t 127.0.0.1", { ownerId: "proc-3" }), urgency: "RUNNING" },
];

const workspace = {
  info: { cwd, root: cwd, name: "acme-shop", hasWorkspace: true, hasVSCode: true, hasTasksJson: true, isGitRepo: true, gitRoot: cwd, markers: ["package.json", ".vscode"] },
  git: { isRepo: true, branch: "feature/checkout", staged: 2, modified: 3, untracked: 1, ahead: 1, behind: 0 },
  tasks: [
    { label: "db", command: "docker compose up db", isBackground: true, isDefault: false },
    { label: "api", command: "dotnet watch run", dependsOn: ["db"], isBackground: true, isDefault: false },
    { label: "web", command: "npm run dev", dependsOn: ["api"], isBackground: true, isDefault: true },
  ],
  defaultTaskLabel: "web",
  bookmarks: [
    { name: "acme-shop", path: cwd, last_opened: ago(60) },
    { name: "InTerm", path: "C:\\src\\InTerm", last_opened: ago(3600) },
    { name: "thesis", path: "C:\\uni\\thesis", last_opened: ago(86400) },
  ],
};

const stats = {
  processStack: { activeCount: 5, runningCount: 4, traversalOrder: processes.map((p) => p.process.id), totalInserts: 12, totalDeletes: 7, totalLookups: 341, totalPromotions: 3, agentOwnedCount: 1 },
  control: { listening: true, connections: 1, calls: 48, denied: 2 },
  attentionQueue: {
    size: 5,
    topItems: [
      { processId: "proc-3", label: "claude", priority: 2, state: "AWAITING_DECISION", reason: "Claude Code needs your permission to use Bash" },
      { processId: "proc-4", label: "go test ./...", priority: 3, state: "ERROR", reason: "exited with code 1" },
      { processId: "proc-1", label: "npm run dev", priority: 4, state: "RUNNING" },
    ],
    totalPushes: 40, totalPops: 6, totalUpdates: 22, totalHeapifies: 61,
  },
  commandTrie: { nodeCount: 1840, entryCount: 212, lastQueryMode: "prefix", lastLookupSteps: 4, totalQueries: 530, totalPrefixHits: 402, totalFuzzyHits: 77 },
  ringBuffers: Object.fromEntries(processes.map((p, i) => [p.process.id, { capacity: 2000, length: 300 * (i + 1), fillPercent: 15 * (i + 1), totalAppended: 900 * (i + 1), totalEvicted: 0, totalReads: 14 }])),
  totalRingBufferEvicted: 0,
  collisionGuard: { activeKeys: 4, activePorts: 2, trackedKeys: ["npm run dev", "dotnet watch run"], trackedPorts: [5173, 5080], totalChecks: 58, preventedCollisions: 3, bypassedCollisions: 1 },
  taskDag: { taskCount: 3, edgeCount: 2, lastSortOrder: ["db", "api", "web"], cycleStatus: "acyclic", totalCycleChecks: 4 },
};

const notConnected = { claude: { installed: true, mcp: false, hook: false, skill: false }, antigravity: { installed: true, mcp: false, hook: false, skill: false } };
const connected = { claude: { installed: true, mcp: true, hook: true, skill: true }, antigravity: { installed: true, mcp: true, hook: false, skill: true } };

const calls: Record<string, (...args: unknown[]) => unknown> = {
  GetInitState: () => ({ cwd, shell: { path: "C:\\Program Files\\PowerShell\\7\\pwsh.exe", kind: "pwsh", isFallback: false }, processes, history: ["git status", "npm run dev", "npm test", "dotnet watch run", "git push"], settings, workspace }),
  GetSettings: () => settings,
  UpdateSettings: (s) => s,
  AppVersion: () => "v1.1.0",
  AgentSetupStatus: () => (surface === "agent-toast" ? notConnected : connected),
  SetUpAgents: () => connected,
  RemoveAgentSetup: () => notConnected,
  GetDSAStats: () => stats,
  GetWorkspaceState: () => workspace,
  SearchCommands: (q) => ({
    mode: "prefix",
    ghostText: "pm run dev",
    steps: 4,
    suggestions: ["npm run dev", "npm run build", "npm test"].map((c, i) => ({ command: c, source: i === 0 ? "task" : "history", frequency: 9 - i, score: 1, isPrefix: true, matchedIndices: [0, 1] })).filter((s) => s.command.startsWith(String(q))),
  }),
  CompletePath: () => ({ active: false, ghostText: "", suggestions: [] }),
  GetLastOutput: () => "",
  GetHighestPriorityProcessID: () => "proc-3",
};

export const Call = {
  ByName: async (name: string, ...args: unknown[]) => calls[name.split(".").pop() ?? ""]?.(...args) ?? null,
};

export const Events = {
  On: (name: string, h: Handler) => {
    handlers.set(name, [...(handlers.get(name) ?? []), h]);
    return () => undefined;
  },
};

export const Clipboard = { SetText: async () => undefined, Text: async () => "" };
export const Window = {
  Minimise: async () => undefined,
  ToggleMaximise: async () => undefined,
  IsMaximised: async () => false,
  Close: async () => undefined,
};

// ---- surface drivers ---------------------------------------------------------------------------------

const wait = (ms: number) => new Promise((r) => setTimeout(r, ms));
const key = (k: string, mods: KeyboardEventInit = {}) =>
  window.dispatchEvent(new KeyboardEvent("keydown", { key: k, bubbles: true, ...mods }));
const pillEl = (i: number) => document.querySelectorAll<HTMLElement>(".process-pill")[i];

function writeOutput(): void {
  const main = [
    "\x1b[1;38;2;123;159;212mInTerm\x1b[0m · Shell: \x1b[32mpwsh\x1b[0m",
    "\x1b[90mPS C:\\src\\acme-shop>\x1b[0m git status",
    "On branch feature/checkout",
    "Changes to be committed:",
    "  \x1b[32mmodified:   src/cart.ts\x1b[0m",
    "  \x1b[32mnew file:   src/checkout.ts\x1b[0m",
    "Changes not staged for commit:",
    "  \x1b[31mmodified:   README.md\x1b[0m",
  ];
  emit("pty:output", { targetId: "main", data: main.join("\r\n") + "\r\n" });
}

// Pill output goes out after the surface opens: a pill's terminal only exists once it's shown.
function writePillOutput(): void {
  emit("pty:output", { targetId: "proc-1", data: "\r\n  \x1b[32mVITE v6.4.6\x1b[0m  ready in 412 ms\r\n\r\n  ➜  Local:   \x1b[36mhttp://127.0.0.1:5173/\x1b[0m\r\n" });
  emit("pty:output", { targetId: "proc-4", data: "--- FAIL: TestCheckoutTotals (0.01s)\r\n    cart_test.go:42: total = 19.98, want 21.98\r\nFAIL\r\n" });
}

const SURFACES: Record<string, () => Promise<void> | void> = {
  main: () => undefined,
  idle: () => undefined, // like main, but no pill is waiting: nothing should animate (efficiency check)
  drawer: () => pillEl(0)?.click(),
  takeover: () => pillEl(0)?.dispatchEvent(new MouseEvent("dblclick", { bubbles: true, detail: 2 })),
  options: () => key(",", { ctrlKey: true }),
  "options-agents": async () => {
    key(",", { ctrlKey: true });
    await wait(300);
    document.querySelector(".agent-manual")?.setAttribute("open", "");
    document.getElementById("opt-agent-status")?.scrollIntoView();
  },
  inspector: () => key("I", { ctrlKey: true, shiftKey: true }),
  exit: () => emit("app:confirm_exit", { runningCount: 4, processes: processes.map((p) => p.process) }),
  collision: () => emit("collision:detected", { command: "npm run dev", forceStack: false, existingLabel: "npm run dev", match: { kind: "COMMAND", existingProcessId: "proc-1", key: "npm run dev" } }),
  "agent-toast": () => undefined, // shown by main.ts because agentSetupPrompted is false
  workspaces: () => document.getElementById("btn-workspaces")?.click(),
  tasks: () => document.getElementById("chip-all-tasks")?.click(),
  dock: () => {
    const input = document.getElementById("dock-input") as HTMLInputElement | null;
    if (!input) return;
    input.focus();
    input.value = "npm";
    input.dispatchEvent(new Event("input", { bubbles: true }));
  },
};

window.addEventListener("load", async () => {
  await wait(500);
  writeOutput();
  await wait(200);
  await SURFACES[surface]?.();
  await wait(150);
  writePillOutput();
  if (params.get("shot") === "1") {
    await wait(400);
    settleAnimations();
  }
  document.body.dataset.previewReady = "1";
});

// Screenshots (?shot=1): headless Edge's virtual clock does not advance compositor-only animations, so
// finish every transition and one-shot animation, and hold infinite ones (the attention blink) at their
// first keyframe, which is the "on" state.
function settleAnimations(): void {
  for (const a of document.getAnimations()) {
    const iterations = a.effect?.getTiming().iterations;
    if (iterations === Infinity) {
      a.pause();
      a.currentTime = 0;
    } else {
      a.finish();
    }
  }
}
