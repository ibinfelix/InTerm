# Vendored Microsoft ConPTY (DEV-008)

These two files are embedded into `InTerm.exe` and unpacked on first use to
`%LOCALAPPDATA%\InTerm\conpty\<version>\` (see `internal/pty/conpty_dist.go`).

| File | Size | SHA-256 |
| :--- | ---: | :--- |
| `conpty.dll` | 119,608 | `e971856f89748dc3b458125e9afdd79b5e9574a7c937676116d3cbbd3b71f492` |
| `OpenConsole.exe` | 1,089,336 | `b17e48b07ef153b420f0a6e178bacd31fb4c3390e21ae746586213fc0719a775` |

- **Source:** NuGet package `Microsoft.Windows.Console.ConPTY` **1.25.261109001** (stable), x64 runtime
  (`runtimes/win-x64/native/conpty.dll`, `build/native/runtimes/x64/OpenConsole.exe`).
- **Publisher:** Microsoft Corporation (both files carry valid Authenticode signatures).
- **License:** MIT, from <https://github.com/microsoft/terminal> (`LICENSE` in that repository).

**Why:** the ConPTY built into Windows drops OSC sequences written to its *input*. Agent CLIs (Claude Code,
Antigravity) only emit OSC 7501 program status after the terminal answers their `OSC 7501 ; ?` probe, so with
the inbox ConPTY they never report `working`/`blocked`/`idle`. This newer ConPTY passes the answer through.

**Updating:** replace both files from the same package version, update the table and `bundledConptyVersion`
in `conpty_dist.go`, then rerun `go test -race ./internal/pty/` and the FR-6 / FR-9 regression checks.
Set `INTERM_CONPTY=inbox` to force the Windows built-in ConPTY when comparing behavior.
