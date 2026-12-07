# InTerm

### One Window, One Input, One Workflow...
**A terminal that keeps long-running processes out of your way, and in your sight.**

Dev servers, watchers, test runs and AI agents don't block your prompt in InTerm. Anything that keeps running moves into a **pill** in the Process Stack at the top of the window. There you can see its status, port and elapsed time, open its output in a drawer, and stop or restart it. When a pill needs you (a `[y/N]` prompt, or an agent waiting for an answer), it blinks and notifies you. You no longer need to babysit different terminals running all of your different tasks, switching between different tabs and windows, the Process Stack takes care of it for you. 

![InTerm in dark mode: a pill's output open in the drawer](docs/images/interm-dark.png)

## Features

- **Process Stack.** A command that runs longer than 1.5 s (or one started with `Ctrl+Enter`) leaves the prompt and becomes a pill. Pills show their status, port and running time. Drag to reorder them, right-click to close one, and the most recently active pill moves to the front.
- **Attention.** Prompts and waiting AI agents make their pill blink, flash the taskbar button and play one of six synthesized tones. `Ctrl+Shift+D` jumps to the pill that needs you.
- **Collision guard.** Starting a command or a port that's already running in a pill offers **Show it**, **Restart it** or **Run anyway**, instead of a second copy that fails.
- **Clean shutdowns.** Stopping a pill ends its whole process tree. Closing InTerm asks first when pills are still running.
- **Smart prompt.** Ghost-text completion and fuzzy suggestions from your history and VS Code tasks. `@1` / `@main` insert a pill's latest output, and paths complete with `Tab`.
- **Workspaces.** InTerm detects the project you're in, shows a live git badge, and runs `.vscode/tasks.json` tasks by name, including `dependsOn` chains. Save folders as bookmarks and switch between them.
- **AI agents.** Claude Code and Antigravity can use InTerm through its MCP server: they run servers and test suites in pills you can watch, instead of hidden background shells. See [AI agents](#ai-agents).
- **Light and dark themes**, Acrylic / Mica translucency, and a resizable drawer that can take over the main pane.
- **DSA Inspector** (`Ctrl+Shift+I`). Live counters for the data structures behind InTerm (see [How it works](#how-it-works)).

![InTerm in light mode: a pill maximized in the main pane](docs/images/interm-light.png)

## Install

Requires **Windows 10 (1809 or later) or Windows 11**, 64-bit.
> _Support for macOS and Linux is planned for future versions_

- **Installer:** download `InTerm-<version>-Setup.exe` from [Releases](https://github.com/ibinfelix/InTerm/releases) and run it. It installs for your user only (no admin rights) into `%LOCALAPPDATA%\Programs\InTerm`, and upgrades in place.
- **winget:** `winget install ibinfelix.InTerm` _(Package waiting for approval as of 07/12/2026)_.
- **Portable:** download `InTerm-<version>-portable.zip`, extract it anywhere and run `InTerm.exe`.

Checksums for every download are in `SHA256SUMS.txt` on the release page.

**Windows SmartScreen:** InTerm isn't code-signed yet, so Windows may show "Windows protected your PC" the first time. Click **More info**, then **Run anyway**.

**WebView2:** InTerm draws its window with the Microsoft Edge WebView2 Runtime. Windows 11 includes it. If it's missing on Windows 10, the installer offers to install it, or to open Microsoft's download page.

## AI agents

Open **Options → AI agents → Set up** (InTerm also offers it on first launch if an agent is installed). It does three things:

1. Registers the `interm` MCP server (`intermctl mcp`) with Claude Code and Antigravity.
2. Adds a Claude Code hook that makes the agent's pill blink when it waits for you.
3. Installs the `interm` skill, which teaches agents to run long work in pills.

Agents can then find pills (`search_pills`), start their own (`run_in_pill`), wait for them, read their output, and stop or restart the ones they started. Agents can read any pill but control only their own: a pill you started stays yours.

The same interface is available from any pill as a CLI: run `intermctl --help`.

## Keyboard shortcuts

| Keys | Action |
| :--- | :--- |
| `Ctrl+Enter` | Run in a new pill |
| `Ctrl+1`…`Ctrl+9` | Show pill |
| `Ctrl+Tab` | Next pill |
| `Shift+Esc` | Hide pill |
| `Ctrl+W` | Close pill |
| `Ctrl+Shift+R` | Restart pill |
| `Ctrl+Shift+D` | Pill that needs you |
| `Ctrl+,` | Options |
| `Ctrl+Shift+I` | DSA Inspector |

## Your data

Settings, command history and bookmarks are stored in `%APPDATA%\InTerm` as plain JSON config files. Uninstalling keeps them. InTerm makes no network connections of its own.

Uninstalling removes InTerm's registrations from Claude Code and Antigravity (the MCP server, hook and skill), and the ConPTY files it unpacked to `%LOCALAPPDATA%\InTerm\conpty`.

## How it works

InTerm is a Go application ([Wails v3](https://v3.wails.io/) with a WebView2 frontend and [xterm.js](https://xtermjs.org/)). Every process runs on Microsoft's ConPTY, and a newer ConPTY is bundled so agent status sequences get through. Its core state lives in six data structures, each written from scratch in [`internal/dsa/`](internal/dsa):

| Structure | Used for |
| :--- | :--- |
| Doubly linked list + hash map | The Process Stack: O(1) insert, remove, lookup and reorder |
| Min-heap | The attention queue: the pill that needs you most comes first |
| Trie + fuzzy matcher | History and task suggestions |
| Ring buffer | Bounded output per pill |
| Hash map / set | The collision guard (commands and ports) |
| DAG + topological sort | `dependsOn` task chains, with cycle detection |

The DSA Inspector shows their live counters.

## Build from source

Requires Go 1.27+, Node.js 20+ and the Wails v3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@latest`).

```powershell
Push-Location frontend; npm ci; npm run build; Pop-Location
go build -ldflags="-s -w -H windowsgui" -o build\bin\InTerm.exe .
go build -ldflags="-s -w" -o build\bin\intermctl.exe ./cmd/intermctl
go test -race ./internal/... ./cmd/...
```

`scripts\dev.ps1` runs a development build next to an installed InTerm. `scripts\release.ps1 -Version X.Y.Z` builds the installer, the zip and the checksums (it needs [Inno Setup 6](https://jrsoftware.org/isinfo.php)).

## Future Roadmap
- Refactor in rust
- Support for other operating systems (macOS, Linux)
- QoL and easy access to git functionalities 
- Support for more popular AI agents (Cursor, hermes, grok, ...)


## License

[MIT](LICENSE) © 2026 Sergio Abraham Felix. Third-party components and their licenses are listed in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
