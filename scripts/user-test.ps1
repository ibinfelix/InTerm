<#
.SYNOPSIS
  Test kit for the v1.1.0 manual user tests (docs/USER_TESTS_1.1.0.md). Tooling only; never shipped.

.DESCRIPTION
  setup   Creates a sandbox under %TEMP%\interm-usertest:
            acme-shop\   workspace: .vscode\tasks.json (a dependsOn chain, a default task, a cycle),
                         package.json, a git repo with a remote (staged / modified / untracked / ahead 1)
            second-ws\   a second workspace (go.mod marker, no git)
            tools\       small PowerShell helpers: a web server, a y/N prompt, a crash, a quick
                         success, 5,000 lines of output, a nested process tree
            profile-fresh\  an empty data profile (first launch)
            profile-v1\     a v1.0.0-format settings.json / history.json / workspaces.json
          Running setup again recreates the sandbox from scratch.
  launch  Starts build\bin\InTerm.dev.exe (or -Exe) with APPDATA pointed at a sandbox profile, so your
          real %APPDATA%\InTerm is never read or written. -Profile fresh|v1 (default fresh).
  clean   Deletes the sandbox.

.EXAMPLE
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\user-test.ps1 setup
  powershell -NoProfile -ExecutionPolicy Bypass -File scripts\user-test.ps1 launch -Profile v1
#>
param(
  [Parameter(Position = 0)][ValidateSet("setup", "launch", "clean")][string]$Action = "setup",
  [ValidateSet("fresh", "v1")][string]$Profile = "fresh",
  [string]$Exe = ""
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Sandbox = Join-Path $env:TEMP "interm-usertest"
$Acme = Join-Path $Sandbox "acme-shop"
$Second = Join-Path $Sandbox "second-ws"
$Tools = Join-Path $Sandbox "tools"
$Utf8 = New-Object System.Text.UTF8Encoding($false) # Go's JSON decoder rejects a BOM

function Write-File([string]$Path, [string]$Text) {
  New-Item -ItemType Directory -Force (Split-Path -Parent $Path) | Out-Null
  [IO.File]::WriteAllText($Path, $Text.Replace("`r`n", "`n"), $Utf8)
}

function Invoke-Git {
  # PowerShell 5.1 turns any native stderr line (git's hints and warnings) into an error under "Stop"
  $old = $ErrorActionPreference
  $ErrorActionPreference = "Continue"
  try {
    $out = & git -c core.autocrlf=false -c advice.detachedHead=false @args 2>&1
    $code = $LASTEXITCODE
  } finally { $ErrorActionPreference = $old }
  if ($code -ne 0) { throw "git $($args -join ' ') failed: $out" }
}

function Assert-NotRunning {
  # A running test InTerm holds acme-shop as its working folder; deleting would half-wipe the sandbox.
  if (Get-Process InTerm.dev -ErrorAction SilentlyContinue) {
    throw "Close InTerm.dev.exe first (the test InTerm keeps the sandbox folders open), then run this again."
  }
}

function Initialize-Sandbox {
  Assert-NotRunning
  if (Test-Path $Sandbox) { Remove-Item -Recurse -Force $Sandbox }
  New-Item -ItemType Directory -Force $Acme, $Second, $Tools, (Join-Path $Sandbox "profile-fresh") | Out-Null

  # ---- helpers (run inside pills with pwsh) ----
  Write-File (Join-Path $Tools "serve.ps1") @'
param([int]$Port = 8123, [string]$Name = "server")
$l = [System.Net.HttpListener]::new()
$l.Prefixes.Add("http://localhost:$Port/")
$l.Start()
Write-Host "$Name ready"
Write-Host "Listening on http://localhost:$Port"
while ($l.IsListening) {
  $ctx = $l.GetContext()
  $b = [Text.Encoding]::UTF8.GetBytes("hello from $Name`n")
  $ctx.Response.OutputStream.Write($b, 0, $b.Length)
  $ctx.Response.Close()
  Write-Host "$(Get-Date -Format HH:mm:ss) GET $($ctx.Request.Url.AbsolutePath)"
}
'@
  Write-File (Join-Path $Tools "ask.ps1") @'
Write-Host "Preparing the release..."
Start-Sleep -Seconds 3
$answer = Read-Host "Deploy to production? [y/N]"
Write-Host "You answered: $answer"
foreach ($i in 1..60) { Write-Host "deploying... $i"; Start-Sleep -Seconds 2 }
'@
  Write-File (Join-Path $Tools "crash.ps1") @'
Write-Host "Running checks..."
Start-Sleep -Seconds 2
Write-Host "FAIL: TestCheckoutTotals (total = 19.98, want 21.98)"
exit 3
'@
  Write-File (Join-Path $Tools "quick.ps1") @'
Write-Host "Building..."
Start-Sleep -Seconds 3
Write-Host "Build succeeded"
exit 0
'@
  Write-File (Join-Path $Tools "spam.ps1") @'
foreach ($i in 1..5000) { Write-Host "log line $i of 5000" }
Write-Host "done"
Start-Sleep -Seconds 600
'@
  Write-File (Join-Path $Tools "tree.ps1") @'
Write-Host "Starting a nested process tree: pwsh -> pwsh -> ping"
pwsh -NoProfile -Command "ping -t 127.0.0.1"
'@

  # Short command names (server, ask, crash, quick, spam, tree). Only the sandboxed InTerm has
  # tools\ on PATH (see launch), ahead of System32 so "tree" isn't Windows' tree.com.
  $shims = @{ server = "serve.ps1"; ask = "ask.ps1"; crash = "crash.ps1"; quick = "quick.ps1"; spam = "spam.ps1"; tree = "tree.ps1" }
  foreach ($name in $shims.Keys) {
    [IO.File]::WriteAllText((Join-Path $Tools "$name.cmd"), "@pwsh -NoProfile -File `"%~dp0$($shims[$name])`" %*`r`n", [Text.Encoding]::ASCII)
  }

  # ---- acme-shop workspace ----
  $tool = ($Tools -replace "\\", "/")
  Write-File (Join-Path $Acme ".vscode\tasks.json") @"
// JSONC: comments and `${workspaceFolder} are allowed (FR-13)
{
  "version": "2.0.0",
  "tasks": [
    { "label": "db",  "type": "shell", "command": "pwsh -NoProfile -File $tool/serve.ps1 -Port 8124 -Name db",  "isBackground": true },
    { "label": "api", "type": "shell", "command": "pwsh -NoProfile -File $tool/serve.ps1 -Port 8125 -Name api", "isBackground": true, "dependsOn": ["db"] },
    { "label": "web", "type": "shell", "command": "pwsh -NoProfile -File $tool/serve.ps1 -Port 8126 -Name web", "isBackground": true, "dependsOn": ["api"],
      "group": { "kind": "build", "isDefault": true } },
    { "label": "build", "type": "shell", "command": "pwsh -NoProfile -File $tool/quick.ps1" },
    { "label": "where", "type": "shell", "command": "Write-Host 'workspaceFolder = `${workspaceFolder}'" },
    { "label": "loop-a", "type": "shell", "command": "Write-Host a", "dependsOn": ["loop-b"] },
    { "label": "loop-b", "type": "shell", "command": "Write-Host b", "dependsOn": ["loop-a"] }
  ]
}
"@
  Write-File (Join-Path $Acme "package.json") '{ "name": "acme-shop", "private": true }'
  Write-File (Join-Path $Acme "README.md") "# acme-shop`n"

  $remote = Join-Path $Sandbox "acme-remote.git"
  Push-Location $Sandbox
  try { Invoke-Git init --bare -q $remote } finally { Pop-Location }
  Push-Location $Acme
  try {
    Invoke-Git init -q -b main
    Invoke-Git config user.name "InTerm Tester"
    Invoke-Git config user.email "tester@example.invalid"
    Invoke-Git add -A
    Invoke-Git commit -q -m "initial"
    Invoke-Git remote add origin $remote
    Invoke-Git push -q -u origin main
    Invoke-Git checkout -q -b feature/checkout
    Invoke-Git push -q -u origin feature/checkout
    Write-File (Join-Path $Acme "src\cart.ts") "export const total = 21.98;`n"
    Invoke-Git add -A
    Invoke-Git commit -q -m "cart"                                         # ahead 1
    Write-File (Join-Path $Acme "src\checkout.ts") "export {};`n"
    Invoke-Git add src/checkout.ts                                           # staged 1
    Add-Content (Join-Path $Acme "README.md") "Work in progress."            # modified 1
    Write-File (Join-Path $Acme "notes.txt") "untracked`n"                   # untracked 1
  } finally { Pop-Location }

  # ---- second workspace ----
  Write-File (Join-Path $Second "go.mod") "module example.com/second`n`ngo 1.22`n"

  # ---- v1.0.0-format data profile (FR-17: must load without loss) ----
  $p1 = Join-Path $Sandbox "profile-v1\InTerm"
  $acmeJson = $Acme -replace "\\", "\\"
  $secondJson = $Second -replace "\\", "\\"
  Write-File (Join-Path $p1 "settings.json") @'
{
  "exitPillMode": "persistent",
  "autoStackTimeoutMs": 2500,
  "instantStackKeywords": ["claude", "npm run dev", "dotnet watch", "deploy"],
  "windowBackdrop": "mica",
  "theme": "dark"
}
'@
  Write-File (Join-Path $p1 "workspaces.json") @"
[
  { "name": "acme-shop", "path": "$acmeJson", "last_opened": "2026-12-01T10:00:00Z" },
  { "name": "second-ws", "path": "$secondJson", "last_opened": "2026-11-28T09:00:00Z" }
]
"@
  Write-File (Join-Path $p1 "history.json") @'
[
  { "command": "git status", "source": "history", "frequency": 9, "lastUsed": "2026-12-01T10:05:00Z" },
  { "command": "dotnet watch run", "source": "history", "frequency": 4, "lastUsed": "2026-12-01T10:04:00Z" },
  { "command": "npm run build", "source": "history", "frequency": 3, "lastUsed": "2026-12-01T10:03:00Z" },
  { "command": "git push", "source": "history", "frequency": 2, "lastUsed": "2026-12-01T10:02:00Z" }
]
'@

  Write-Host "[user-test] Sandbox ready: $Sandbox"
  Write-Host "[user-test] Workspaces: $Acme  |  $Second"
  Write-Host "[user-test] Next: scripts\user-test.ps1 launch -Profile fresh   (or -Profile v1)"
}

function Start-Sandboxed {
  if (-not (Test-Path $Acme)) { throw "Run 'user-test.ps1 setup' first." }
  $target = if ($Exe) { $Exe } else { Join-Path $Root "build\bin\InTerm.dev.exe" }
  if (-not (Test-Path $target)) { throw "Not found: $target (build it with scripts\dev.ps1 build)" }
  $appData = Join-Path $Sandbox "profile-$Profile"
  # Only the child sees the sandbox profile; this shell keeps the real APPDATA.
  $psi = New-Object System.Diagnostics.ProcessStartInfo
  $psi.FileName = $target
  $psi.Arguments = "--cwd `"$Acme`""
  $psi.WorkingDirectory = $Acme
  $psi.UseShellExecute = $false
  $psi.EnvironmentVariables["APPDATA"] = $appData
  $psi.EnvironmentVariables["PATH"] = "$Tools;" + $psi.EnvironmentVariables["PATH"]
  [void][System.Diagnostics.Process]::Start($psi)
  Write-Host "[user-test] Launched $(Split-Path -Leaf $target) with APPDATA=$appData"
  Write-Host "[user-test] Helper commands in that InTerm: server [-Port N] [-Name X], ask, crash, quick, spam, tree"
}

switch ($Action) {
  "setup" { Initialize-Sandbox }
  "launch" { Start-Sandboxed }
  "clean" {
    Assert-NotRunning
    if (Test-Path $Sandbox) { Remove-Item -Recurse -Force $Sandbox }
    Write-Host "[user-test] Removed $Sandbox"
  }
}
