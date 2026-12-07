---
name: interm
description: Run long or never-ending commands in InTerm pills the user can see. Use whenever the interm MCP server is connected (tools named interm / mcp__interm__*, or the environment variable INTERM=1) and you are about to run anything that may take longer than about 30 seconds or never exits - dev servers, watchers, builds, full test suites, installs, benchmarks, release or packaging scripts, ping -t, tail -f. Use it instead of a background shell, Start-Process, Start-Job, "&", or a long foreground shell call.
metadata:
  installed-by: InTerm (Options -> AI agents -> Set up). Remove there; InTerm rewrites this file on setup.
---

# InTerm pills

You are running inside **InTerm**, a Windows terminal that shows long-running processes as **pills** in its Process Stack. The user sees every pill, its live output, its port and whether it passed or failed. A command you run in your own shell tool is invisible to them, and so is a background shell. Running long work in pills is the reason the user connected you to InTerm.

## When this applies

Check once per session: if `INTERM` is `1` in your environment, or tools from the `interm` MCP server are available, use pills. Otherwise ignore this skill.

**In Claude Code the interm tools are often deferred.** Load them before the first use, in one call:
`ToolSearch` with `select:mcp__interm__search_pills,mcp__interm__run_in_pill,mcp__interm__wait_for_pill,mcp__interm__read_pill_output,mcp__interm__pill_status,mcp__interm__kill_pill,mcp__interm__restart_pill,mcp__interm__send_pill_input,mcp__interm__list_pills`

## Decide: pill or shell?

| Use a **pill** | Use your normal **shell tool** |
| :--- | :--- |
| Dev servers, watchers (`npm run dev`, `vite`, `dotnet watch`, `go run .` servers) | `git status`, `ls`, `cat`, `grep`, reading files |
| Full test suites (`go test ./...`, `npm test`, `pytest`, `cargo test`) | One quick test (a few seconds) |
| Builds and packaging (`go build`, `npm run build` on a big app, `cargo build`, installers, release scripts) | Formatting, linting a single file, `go vet` on one package |
| Installs (`npm install`, `pip install -r`, `winget`) | Quick version checks (`node -v`) |
| Anything you would otherwise put in the background | Anything that finishes in under ~30 s |

If unsure, use a pill: the cost is one extra call, and the user can watch it.

## Recipes

**A server or watcher (never exits):**
1. `search_pills` with one keyword or the port (`{"query":"vite"}`, `{"port":5173}`). If a RUNNING pill matches, use it: `read_pill_output`. Never start a duplicate, even when the user started the existing one.
2. Otherwise `run_in_pill` with `command`, a short `label`, and `wait_until: "port"` (or `"pattern"` with `wait_pattern`, e.g. `ready in|Local:`). It returns when the server is ready, with the last output lines.

**A build, test run or script (finishes):**
1. `run_in_pill` with `command` and a short `label` (e.g. `"go test -race"`).
2. `wait_for_pill` with `until: "exit"` and `timeout_ms` sized to the job (max 600000). If it times out, call it again; the pill keeps running.
3. Right away, `read_pill_output` (`lines` 80–200) for the result or the failure; the exit code is in the `wait_for_pill` result. Do it in the same turn: InTerm can be set to dismiss finished pills after 3 s, and then the output is gone. For a log you need in full, or several jobs waited on in parallel, add `2>&1 | Tee-Object -FilePath <log>` to the command and read the file.
4. On success, `kill_pill` to clear the finished pill from the bar (if InTerm already dismissed it, "no pill with id" is fine). On failure, leave it so the user can read it, and say which pill failed.

**Typing into a pill you started** (a prompt, a dev-server shortcut): `send_pill_input` with `text` and `press_enter`.

## Rules

- You may read, search and wait on **any** pill. Only send input to, kill or restart pills **you** started. If one of those is denied, the pill belongs to the user: tell them and ask. Never work around it (Stop-Process, taskkill, killing the process on its port, editing files to crash it).
- Never start long work with a background shell, `Start-Process`, `Start-Job`, `&`, `nohup`, or your harness's "run in background" option while InTerm is connected.
- Don't run commands that close or restart InTerm itself (or the terminal you are running in) without asking the user: it ends their session and every pill.
- Stop pills you started once you no longer need them, unless the user wants them kept.
- Pill ids look like `proc-12`. Commands run in PowerShell.
