<#
.SYNOPSIS
  S14 efficiency check: CPU and memory cost of rendering the InTerm UI (preview harness, headless Edge).

.DESCRIPTION
  Renders one preview surface (default "main": five pills, one waiting for the user, so the attention
  animation is running) in headless Microsoft Edge, lets it settle, then measures the CPU time and
  private memory of that Edge instance's processes over -Seconds. The same fixture is used every run, so
  numbers are comparable between design rounds (DESIGN_SYSTEM.md §6.1). Absolute values differ from the
  real WebView2 window; compare runs on the same machine only.

    powershell -NoProfile -ExecutionPolicy Bypass -File scripts\ui-perf.ps1 -Label before
#>
param(
  [string]$Label = (Get-Date -Format "yyyyMMdd-HHmmss"),
  [string]$Surface = "main",
  [string]$Theme = "dark",
  [int]$Seconds = 20,
  [int]$Runs = 3,
  [switch]$Blank   # control run: an empty page, i.e. the cost of headless Edge itself
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$Url = if ($Blank) { "about:blank" } else { "http://127.0.0.1:5174/?surface=$Surface&theme=$Theme" }
if ($Blank) { $Surface = "blank" }
$Edge = @(
  "${env:ProgramFiles(x86)}\Microsoft\Edge\Application\msedge.exe",
  "$env:ProgramFiles\Microsoft\Edge\Application\msedge.exe"
) | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $Edge) { throw "Microsoft Edge was not found." }
$OutFile = Join-Path $Root "build\ui-shots\perf.csv"
New-Item -ItemType Directory -Force -Path (Split-Path $OutFile) | Out-Null

function Get-ProfileProcesses([string]$ProfileDir) {
  Get-CimInstance Win32_Process -Filter "Name='msedge.exe'" |
    Where-Object { $_.CommandLine -and $_.CommandLine.Contains($ProfileDir) } |
    ForEach-Object { Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue }
}

Write-Host "[perf] Starting the preview server" -ForegroundColor Cyan
$vite = Start-Process -FilePath "cmd.exe" -ArgumentList "/c", "npx vite --config vite.preview.config.ts" `
  -WorkingDirectory (Join-Path $Root "frontend") -WindowStyle Hidden -PassThru
$results = @()
try {
  $deadline = (Get-Date).AddSeconds(60)
  while ($true) {
    try { Invoke-WebRequest -Uri "http://127.0.0.1:5174" -UseBasicParsing -TimeoutSec 2 | Out-Null; break } catch {
      if ((Get-Date) -gt $deadline) { throw "The preview server did not start within 60 s." }
      Start-Sleep -Milliseconds 300
    }
  }
  for ($run = 1; $run -le $Runs; $run++) {
    $profileDir = Join-Path $env:TEMP "interm-ui-perf-$PID-$run"
    $edgeArgs = @("--headless=new", "--no-first-run", "--hide-scrollbars", "--window-size=1400,860",
      "--remote-debugging-port=0", "--user-data-dir=`"$profileDir`"", "`"$Url`"")
    Start-Process -FilePath $Edge -ArgumentList $edgeArgs -WindowStyle Hidden | Out-Null
    try {
      Start-Sleep -Seconds 6   # load, fixtures, surface driver, first animations
      $before = Get-ProfileProcesses $profileDir
      $cpu0 = ($before | ForEach-Object { $_.TotalProcessorTime.TotalMilliseconds } | Measure-Object -Sum).Sum
      $t0 = Get-Date
      Start-Sleep -Seconds $Seconds
      $after = Get-ProfileProcesses $profileDir
      $elapsed = ((Get-Date) - $t0).TotalMilliseconds
      $cpu1 = ($after | ForEach-Object { $_.TotalProcessorTime.TotalMilliseconds } | Measure-Object -Sum).Sum
      $mem = ($after | ForEach-Object { $_.PrivateMemorySize64 } | Measure-Object -Sum).Sum
      $cores = [Environment]::ProcessorCount
      $r = [pscustomobject]@{
        label         = $Label
        surface       = $Surface
        theme         = $Theme
        run           = $run
        cpuPercentOneCore = [math]::Round(100 * ($cpu1 - $cpu0) / $elapsed, 2)
        cpuPercentAll = [math]::Round(100 * ($cpu1 - $cpu0) / $elapsed / $cores, 2)
        privateMB     = [math]::Round($mem / 1MB, 1)
        processes     = @($after).Count
      }
      $results += $r
      Write-Host ("[perf] run {0}: {1}% of one core, {2} MB private, {3} processes" -f $run, $r.cpuPercentOneCore, $r.privateMB, $r.processes)
    } finally {
      Get-ProfileProcesses $profileDir | Stop-Process -Force -ErrorAction SilentlyContinue
      Start-Sleep -Milliseconds 500
      Remove-Item -Recurse -Force $profileDir -ErrorAction SilentlyContinue
    }
  }
} finally {
  & taskkill.exe /PID $vite.Id /T /F 2>$null | Out-Null
}
$results | Export-Csv -Path $OutFile -NoTypeInformation -Append
$avgCpu = [math]::Round(($results | Measure-Object -Property cpuPercentOneCore -Average).Average, 2)
$avgMem = [math]::Round(($results | Measure-Object -Property privateMB -Average).Average, 1)
Write-Host "[perf] $Label ${Surface}/${Theme}: avg $avgCpu% of one core, $avgMem MB private (appended to $OutFile)" -ForegroundColor Cyan
