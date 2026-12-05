<#
.SYNOPSIS
  S14 UI audit tooling: screenshot every InTerm surface in light and dark mode, without the Go backend.

.DESCRIPTION
  Starts the preview harness (frontend/vite.preview.config.ts: the real frontend against a mocked Wails
  runtime with fixture data) and captures each surface with headless Microsoft Edge into
  build\ui-shots\<Label>\<surface>-<theme>.png. Headless Edge has no Acrylic, so a stand-in gradient plays
  the desktop behind the glass; check translucency in the real app.

    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\ui-shots.ps1 -Label before
#>
param(
  [string]$Label = (Get-Date -Format "yyyyMMdd-HHmmss"),
  [string[]]$Surfaces = @("main", "drawer", "takeover", "dock", "workspaces", "options", "options-agents",
    "inspector", "exit", "collision", "agent-toast"),
  [string[]]$Themes = @("light", "dark"),
  [int]$Width = 1400,
  [int]$Height = 860
)

$ErrorActionPreference = "Stop"
# "-File" passes "a,b" as one string: split it
$Surfaces = @($Surfaces | ForEach-Object { $_ -split "," } | Where-Object { $_ })
$Themes = @($Themes | ForEach-Object { $_ -split "," } | Where-Object { $_ })
$Root = Split-Path -Parent $PSScriptRoot
$OutDir = Join-Path $Root "build\ui-shots\$Label"
$Url = "http://127.0.0.1:5174"
$Edge = @(
  "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe",
  "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $Edge) { throw "Microsoft Edge was not found." }

New-Item -ItemType Directory -Force -Path $OutDir | Out-Null
$profileDir = Join-Path $env:TEMP "interm-ui-shots-profile"

Write-Host "[shots] Starting the preview server ($Url)" -ForegroundColor Cyan
$vite = Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "npx vite --config vite.preview.config.ts" `
  -WorkingDirectory (Join-Path $Root "frontend") -WindowStyle Hidden -PassThru
try {
  $deadline = (Get-Date).AddSeconds(60)
  while ($true) {
    try { Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 2 | Out-Null; break } catch {
      if ((Get-Date) -gt $deadline) { throw "The preview server did not start within 60 s." }
      Start-Sleep -Milliseconds 300
    }
  }
  foreach ($theme in $Themes) {
    foreach ($surface in $Surfaces) {
      $file = Join-Path $OutDir "$surface-$theme.png"
      $edgeArgs = @("--headless=new", "--disable-gpu", "--hide-scrollbars", "--no-first-run",
        "--user-data-dir=`"$profileDir`"", "--window-size=$Width,$Height", "--virtual-time-budget=6000",
        "--screenshot=`"$file`"", "`"$Url/?surface=$surface&theme=$theme&shot=1`"")
      # Edge reports "bytes written" on stderr, which Windows PowerShell would turn into an error
      Start-Process -FilePath $Edge -ArgumentList $edgeArgs -WindowStyle Hidden -Wait
      if (Test-Path $file) { Write-Host "[shots] $surface-$theme.png" } else { Write-Warning "No screenshot for $surface ($theme)" }
    }
  }
} finally {
  & taskkill.exe /PID $vite.Id /T /F 2>$null | Out-Null
}
Write-Host "[shots] Saved to $OutDir" -ForegroundColor Cyan
