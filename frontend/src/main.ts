import "@xterm/xterm/css/xterm.css";
import "../styles/glass.css";

import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { api, type OutputPayload } from "./api";
import { CommandDock } from "./commandDock";

async function bootstrap(): Promise<void> {
  const hostEl = document.getElementById("main-terminal-host") as HTMLDivElement;
  const cwdBadge = document.getElementById("cwd-badge") as HTMLSpanElement;

  // Transparent xterm.js viewport (SRS Section 2)
  const mainTerm = new Terminal({
    allowTransparency: true,
    cursorBlink: true,
    fontFamily: '"Cascadia Code", "JetBrains Mono", Consolas, monospace',
    fontSize: 13.5,
    lineHeight: 1.25,
    scrollback: 5000,
    theme: {
      background: "#00000000",
      foreground: "#eceff4",
      cursor: "#6ee7ff",
      selectionBackground: "rgba(110, 231, 255, 0.25)",
      black: "#1e222a",
      red: "#f87171",
      green: "#34d399",
      yellow: "#fbbf24",
      blue: "#60a5fa",
      magenta: "#c084fc",
      cyan: "#6ee7ff",
      white: "#e2e8f0",
    },
  });

  const fitAddon = new FitAddon();
  mainTerm.loadAddon(fitAddon);
  mainTerm.open(hostEl);

  const syncResize = () => {
    fitAddon.fit();
    void api.resize("main", mainTerm.cols, mainTerm.rows);
  };

  requestAnimationFrame(syncResize);
  const ro = new ResizeObserver(() => requestAnimationFrame(syncResize));
  ro.observe(hostEl);

  // Forward interactive keystrokes in main viewport to foreground ConPTY
  mainTerm.onData((data) => {
    void api.sendInput("main", data);
  });

  // Blended Pinned Command Dock (FR-2)
  const dock = new CommandDock({
    onSubmit: (command, forceStack) => {
      void api.executeCommand(command, forceStack);
    },
    onInterrupt: () => {
      void api.sendInput("main", "\x03");
    },
  });

  // Wire frameless window controls
  document.getElementById("btn-min")?.addEventListener("click", () => void api.minimize());
  document.getElementById("btn-max")?.addEventListener("click", () => void api.toggleMaximize());
  document.getElementById("btn-close")?.addEventListener("click", () => void api.closeWindow());

  // Subscribe to batched PTY stream events
  api.on<OutputPayload>("pty:output", (payload) => {
    if (payload && payload.targetId === "main") {
      mainTerm.write(payload.data);
    }
  });

  api.on<{ targetId: string }>("pty:clear", (payload) => {
    if (payload && payload.targetId === "main") {
      mainTerm.clear();
    }
  });

  api.on<{ cwd: string }>("pty:cwd", (payload) => {
    if (payload?.cwd) {
      cwdBadge.textContent = payload.cwd;
    }
  });

  // Load initial backend state
  try {
    const state = await api.getInitState();
    cwdBadge.textContent = state.cwd;
    dock.setHistory(state.history ?? []);
    mainTerm.writeln(
      `\x1b[38;5;81mInTerm\x1b[0m · Shell: \x1b[32m${state.shell.kind}\x1b[0m (${state.shell.path})`,
    );
    mainTerm.writeln(`\x1b[90mWorking Directory: ${state.cwd}\x1b[0m`);
  } catch (err) {
    mainTerm.writeln(`\x1b[31mFailed to initialize InTerm backend: ${String(err)}\x1b[0m`);
  }

  dock.focus();
}

void bootstrap();
