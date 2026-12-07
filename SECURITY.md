# Security

## Reporting a vulnerability

Please report security issues privately through GitHub: **Security → Report a vulnerability** on [this repository](https://github.com/ibinfelix/InTerm/security/advisories/new). Don't open a public issue for them. You'll get an answer as soon as possible; InTerm is maintained by one person, so please allow a few days.

Only the latest release receives fixes.

## Trust model

InTerm runs commands you type, with your user rights, like any terminal. A few parts deserve a closer look:

**The control interface (`intermctl`, the MCP server).** AI agents and scripts control pills through a named pipe that InTerm opens for the current Windows user only. Other users and network logons can't connect to it.
- InTerm identifies the calling pill from the process tree, not from anything the client claims.
- Any client may list, search, read and wait on all pills. A client that isn't running inside a pill gets only this read-only access.
- A pill may type into, stop or restart only the pills **it started**. Pills you start yourself can't be controlled by an agent, and every denial is counted in the DSA Inspector.
- This keeps an agent from stopping your work by mistake. It is **not** a sandbox: an agent running in a pill already has your user rights and can do anything your account can. Run only agents you trust, with their own permission settings.

**Agent setup.** Options → AI agents → Set up edits your agent configuration only when you click it: Claude Code's MCP list, hooks in `~/.claude/settings.json`, and the `interm` skill in `~/.claude/skills/` and `~/.gemini/config/skills/`. Remove (or uninstalling InTerm) undoes those changes.

**Bundled binaries.** `InTerm.exe` embeds Microsoft's ConPTY (`conpty.dll`, `OpenConsole.exe`, Authenticode-signed by Microsoft) and unpacks it to `%LOCALAPPDATA%\InTerm\conpty`. The installer may run Microsoft's signed WebView2 bootstrapper.

**Network.** InTerm itself makes no network connections. Release downloads come with SHA-256 checksums (`SHA256SUMS.txt`). Release builds are not code-signed yet.
