<#
.SYNOPSIS
  InTerm dev loop (BL-008): stop / build / run / hot-reload build\bin\InTerm.dev.exe.

.DESCRIPTION
  Only ever touches InTerm.dev.exe. A stable InTerm.exe keeps running.
  Used by the "InTerm: ..." tasks in .vscode/tasks.json. AI agents can call it directly:
    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\dev.ps1 run

  Modes:
    stop   Close every running InTerm.dev.exe.
    build  stop + frontend build (npm run build) + go build -> build\bin\InTerm.dev.exe.
    launch Launch the already-built InTerm.dev.exe (detached) at the repo root, without rebuilding.
    run    build + launch.
    hot    stop + go build (skips the frontend bundle) + Vite dev server + launch InTerm.dev.exe
           pointed at it, so CSS/TS edits reload live. Runs until Vite is stopped.
    capture  stop + build + launch with raw PTY capture on (INTERM_CAPTURE_DIR = build\bin\captures),
             for recording AI agent output as scanner test fixtures (S10, BL-005).

  Running from inside InTerm.dev.exe (e.g. its own Tasks popover) is supported for build/run/capture.
  Closing the dev window kills every process it started (FR-9 job objects), including this script, so
  the script hands the work to a detached helper created through WMI, outside that job. The helper
  logs to build\bin\dev-handoff.log. "hot" can't run detached (Vite needs a visible console), so run it
  from VS Code or the stable InTerm.exe.
#>
param(
  [Parameter(Position = 0)]
  [ValidateSet("stop", "build", "launch", "run", "hot", "capture")]
  [string]$Mode = "run"
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Exe = Join-Path $Root "build\bin\InTerm.dev.exe"
$DevServerUrl = "http://127.0.0.1:5173"
$HandoffLog = Join-Path $Root "build\bin\dev-handoff.log"

function Write-Step([string]$Message) {
  Write-Host "[dev] $Message" -ForegroundColor Cyan
}

# True when this script is a descendant of a running InTerm.dev.exe, i.e. inside the job object that
# Stop-DevInstance would tear down.
function Test-InsideDevInstance {
  $seen = @{}
  $id = $PID
  while ($id -and -not $seen.ContainsKey($id)) {
    $seen[$id] = $true
    $p = Get-CimInstance Win32_Process -Filter "ProcessId=$id" -ErrorAction SilentlyContinue
    if (-not $p) { return $false }
    if ($p.Name -ieq "InTerm.dev.exe") { return $true }
    $id = [int]$p.ParentProcessId
  }
  return $false
}

if ($Mode -in @("build", "run", "capture", "hot") -and (Test-InsideDevInstance)) {
  if ($Mode -eq "hot") {
    throw "'hot' can't run from inside InTerm.dev.exe (it would close its own host). Run 'InTerm: Dev (Hot UI)' from VS Code or the stable InTerm.exe."
  }
  New-Item -ItemType Directory -Force -Path (Split-Path $HandoffLog) | Out-Null
  $script = Join-Path $PSScriptRoot "dev.ps1"
  # Processes created by WMI are parented to the WMI host, so they are not in InTerm.dev.exe's job object.
  $cmd = "powershell.exe -NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -Command `"& '$script' $Mode *> '$HandoffLog'`""
  $r = Invoke-CimMethod -ClassName Win32_Process -MethodName Create -Arguments @{ CommandLine = $cmd; CurrentDirectory = $Root }
  if ($r.ReturnValue -ne 0) { throw "Failed to start the detached helper (Win32_Process.Create returned $($r.ReturnValue))." }
  Write-Step "Running inside InTerm.dev.exe: handed '$Mode' to a detached helper (PID $($r.ProcessId))."
  Write-Step "This window will close, rebuild and reopen in a few seconds. Log: $HandoffLog"
  exit 0
}

function Stop-DevInstance {
  $procs = Get-Process -Name "InTerm.dev" -ErrorAction SilentlyContinue
  if (-not $procs) {
    Write-Step "No running InTerm.dev.exe"
    return
  }
  Write-Step "Stopping $(@($procs).Count) InTerm.dev.exe instance(s)"
  $procs | Stop-Process -Force
  $procs | Wait-Process -Timeout 10 -ErrorAction SilentlyContinue
}

function Initialize-GoPath {
  if (Get-Command go -ErrorAction SilentlyContinue) { return }
  $candidates = @("C:\Program Files\Go\bin", (Join-Path $env:USERPROFILE "go\bin"))
  $env:PATH = (($candidates | Where-Object { Test-Path $_ }) -join ";") + ";" + $env:PATH
  if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw "go was not found on PATH (looked in: $($candidates -join ', '))."
  }
}

function Invoke-Native([string]$What, [scriptblock]$Command) {
  & $Command
  if ($LASTEXITCODE -ne 0) { throw "$What failed (exit code $LASTEXITCODE)." }
}

function Build-Frontend {
  Write-Step "Building frontend (npm run build)"
  Push-Location (Join-Path $Root "frontend")
  try { Invoke-Native "Frontend build" { npm run build } } finally { Pop-Location }
}

function Build-Go {
  Initialize-GoPath
  Write-Step "Building $Exe"
  Push-Location $Root
  try {
    Invoke-Native "Go build" { go build -ldflags="-H windowsgui" -o $Exe . }
    # FR-22: intermctl.exe next to the exe; InTerm puts this folder on every pill's PATH
    $Ctl = Join-Path (Split-Path $Exe) "intermctl.exe"
    Write-Step "Building $Ctl"
    Invoke-Native "intermctl build" { go build -o $Ctl ./cmd/intermctl }
  } finally { Pop-Location }
}

function Start-DevInstance {
  Write-Step "Launching InTerm.dev.exe"
  Start-Process -FilePath $Exe -ArgumentList @("--cwd", "`"$Root`"") -WorkingDirectory $Root | Out-Null
}

function Wait-DevServer([int]$TimeoutSeconds = 60) {
  $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
  while ((Get-Date) -lt $deadline) {
    try {
      # Vite listens on 127.0.0.1 (see frontend/vite.config.ts), which is what the Wails WebView loads
      # (http://wails.localhost:5173).
      Invoke-WebRequest -Uri $DevServerUrl -UseBasicParsing -TimeoutSec 2 | Out-Null
      return
    } catch {
      Start-Sleep -Milliseconds 250
    }
  }
  throw "Vite dev server did not start on port 5173 within $TimeoutSeconds s."
}

switch ($Mode) {
  "stop" {
    Stop-DevInstance
  }
  "build" {
    Stop-DevInstance
    Build-Frontend
    Build-Go
  }
  "launch" {
    if (-not (Test-Path $Exe)) { throw "$Exe not found. Run the build step first." }
    Remove-Item Env:FRONTEND_DEVSERVER_URL -ErrorAction SilentlyContinue
    Start-DevInstance
  }
  "run" {
    Stop-DevInstance
    Build-Frontend
    Build-Go
    Remove-Item Env:FRONTEND_DEVSERVER_URL -ErrorAction SilentlyContinue
    Start-DevInstance
  }
  "capture" {
    Stop-DevInstance
    Build-Frontend
    Build-Go
    Remove-Item Env:FRONTEND_DEVSERVER_URL -ErrorAction SilentlyContinue
    $env:INTERM_CAPTURE_DIR = Join-Path $Root "build\bin\captures"
    Write-Step "Capturing raw pill output to $env:INTERM_CAPTURE_DIR"
    Start-DevInstance
  }
  "hot" {
    Stop-DevInstance
    if (-not (Test-Path (Join-Path $Root "frontend\dist\index.html"))) {
      # go:embed needs a frontend/dist folder even when the dev server serves the UI.
      Build-Frontend
    }
    Build-Go
    Write-Step "Starting Vite dev server ($DevServerUrl)"
    $vite = Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "npm run dev" `
      -WorkingDirectory (Join-Path $Root "frontend") -NoNewWindow -PassThru
    try {
      Wait-DevServer
      $env:FRONTEND_DEVSERVER_URL = $DevServerUrl
      Start-DevInstance
      Write-Step "Hot UI running. Edit frontend/ files to reload; stop this task to end."
      Wait-Process -Id $vite.Id
    } finally {
      if (-not $vite.HasExited) {
        # Kill the whole npm -> node tree so port 5173 is released.
        & taskkill.exe /PID $vite.Id /T /F | Out-Null
      }
    }
  }
}
